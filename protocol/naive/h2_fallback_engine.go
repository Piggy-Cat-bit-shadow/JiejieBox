//go:build with_naive_outbound

package naive

import (
	"context"
	"errors"
	"net"
	"sync"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
)

// errH2FallbackClosed is a TERMINATING error: the owner is shutting down, so the
// retry must stop. It is deliberately distinct from a creation failure, which is
// a soft condition the flow may survive on the primary engine.
var errH2FallbackClosed = E.New("naive H2 fallback client is closed")

// naiveH2Client is the surface the H2 retry needs from the fallback engine. It
// exists so the creation/reuse/close lifecycle can be tested without a native
// library; *cronet.NaiveClient satisfies it exactly.
type naiveH2Client interface {
	naiveDialerClient
	Close() error
	CloseAllConnections()
}

// h2FallbackClient owns the optional engine-level HTTP/2-only client.
//
// # Why a second engine is the only hard guarantee
//
// The pinned Cronet exposes QUIC enable/disable at ENGINE level only
// (EngineParams.SetEnableQuic); UrlRequestParams has no per-request switch. An
// H3-first engine therefore cannot be told "for this request, do not use QUIC":
// Chromium may still follow a cached Alt-Svc and speak QUIC again. A client built
// with QUIC:false has its OWN engine with QUIC disabled and HTTP/2 enabled, which
// is the only construction that guarantees the retry is HTTP/2.
//
// # Single flight that the waiter can leave
//
// The creation runs OUTSIDE the lock, and a concurrent fallback waits on a
// channel that is closed when creation finishes: it selects on its own context,
// so a cancelled CONNECT leaves the wait instead of queueing behind a native
// engine start it no longer needs. Only one creation flies at a time.
//
// # Closing while creating
//
// Close is final: a result that finishes after Close is a RETIRED result. It is
// never published and its engine is closed exactly once (the late resource is
// released here). Every waiter, and every later caller, gets
// errH2FallbackClosed, which the dial path treats as terminating - it must not
// dispatch a CONNECT on the primary engine after shutdown.
//
// # Failure is soft
//
// A creation failure is not cached: the next fallback tries again. For the flow
// whose creation failed, the dial path falls back to the primary engine's
// per-request H2 choice - the previous behaviour - which can still follow a
// cached Alt-Svc. That branch is a BEST-EFFORT fallback, not the engine-level
// guarantee.
//
// # Use and idle release
//
// A fallback engine is only worth its threads while a flow is riding it. The idle walk that releases
// the primary engine (Outbound.CloseIdleConnections) releases this one too, through detachIdle, and
// the next fallback builds a new generation. The safety rule is the same as the primary slot's, but
// enforced here because this engine is owned by this type: a release refuses while a start is in
// flight or while any dial that acquired the engine has not released it. dialNaiveH2 holds that
// admission for the whole life of the tunnel it opens, so the last CONNECT to finish is what makes
// the engine releasable - not a count sampled once, which would let a new fallback slip in between
// the sample and the close.
type h2FallbackClient struct {
	access   sync.Mutex
	client   naiveH2Client
	closed   bool
	creating chan struct{}
	create   func() (naiveH2Client, error)
	// admitted counts dials that acquired the engine and have not released it. It is the admission
	// side of detachIdle: the check and the detach happen under one lock.
	admitted int
	// inFlight counts native calls running on the resident client (see CloseAllConnections). The
	// pinned cronet binding does not guard Engine.CloseAllConnections against Engine.Destroy, so a
	// close that lands inside such a call frees the handle under it.
	inFlight int
	// retire is a client whose Close was requested while a native call was still running; the last
	// caller to leave CloseAllConnections performs it.
	retire naiveH2Client
	// counters is the observable history, used by tests and by the residency/diagnostic story.
	counters engineLifecycleCounters
	// reportCloseError preserves a native teardown failure that no caller can receive directly.
	reportCloseError engineCloseErrorReporter
}

func newH2FallbackClient(create func() (naiveH2Client, error)) *h2FallbackClient {
	return &h2FallbackClient{create: create}
}

type h2FallbackStarter interface {
	Start() error
	Close() error
}

// startH2FallbackClient preserves the original start failure while reporting a failed cleanup.
// Start has already made the client unusable, so both errors matter to the caller and operator.
func startH2FallbackClient(client h2FallbackStarter, log logger.ContextLogger) error {
	if startErr := client.Start(); startErr != nil {
		if closeErr := client.Close(); closeErr != nil {
			reportEngineCloseError(log, "h2 fallback", "failed start cleanup", closeErr)
		}
		return startErr
	}
	return nil
}

func (c *h2FallbackClient) reportCloseFailure(operation string, err error) {
	if err != nil && c.reportCloseError != nil {
		c.reportCloseError(operation, err)
	}
}

// get waits without a caller context. It exists for component callers and tests;
// the dial path uses acquire.
func (c *h2FallbackClient) get() (naiveH2Client, error) {
	return c.getContext(context.Background())
}

// getContext returns the resident client, creating it on first use and releasing the admission
// immediately. It is the component-level accessor: a caller that keeps a tunnel open must use
// acquire (that is what dialNaiveH2 does), because only the held admission keeps detachIdle from
// releasing the engine under the flow.
func (c *h2FallbackClient) getContext(ctx context.Context) (naiveH2Client, error) {
	client, release, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	release()
	return client, nil
}

// acquire returns the created client and holds one admission until release is called. The wait for
// another caller's creation honours ctx, so a cancelled CONNECT leaves instead of queueing behind a
// native engine start it no longer needs.
func (c *h2FallbackClient) acquire(ctx context.Context) (naiveH2Client, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		c.access.Lock()
		if c.closed {
			c.access.Unlock()
			return nil, nil, errH2FallbackClosed
		}
		if c.client != nil {
			client := c.client
			c.admitted++
			c.access.Unlock()
			return client, c.releaseAdmission, nil
		}
		if c.creating != nil {
			creating := c.creating
			c.access.Unlock()
			select {
			case <-creating:
				// Create finished, failed or was retired: re-examine the state.
				continue
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}
		creating := make(chan struct{})
		c.creating = creating
		c.counters.starts++
		// The creating demand holds the engine it is about to publish: a detach that ran while the
		// native start was in flight would otherwise release an engine whose first flow is this
		// very dial.
		c.admitted++
		c.access.Unlock()

		// The native engine start is slow and must not hold the lock: otherwise a
		// cancelled waiter (and Close, and peek) queue behind it.
		client, err := c.create()

		c.access.Lock()
		retired := c.closed
		if err == nil {
			if retired {
				c.counters.lateRetired++
			} else {
				c.client = client
				c.counters.generations++
				c.counters.resident = true
			}
		} else {
			c.counters.failures++
		}
		c.creating = nil
		close(creating)
		if err != nil || retired {
			if c.admitted > 0 {
				c.admitted--
			}
		}
		c.access.Unlock()

		if err != nil {
			// Soft failure, not cached: the next fallback tries again.
			return nil, nil, err
		}
		if retired {
			// Late resource: released here, exactly once, and never published.
			if client != nil {
				c.reportCloseFailure("late start retirement", client.Close())
			}
			return nil, nil, errH2FallbackClosed
		}
		return client, c.releaseAdmission, nil
	}
}

// releaseAdmission ends one held use of the engine.
func (c *h2FallbackClient) releaseAdmission() {
	c.access.Lock()
	if c.admitted > 0 {
		c.admitted--
	}
	c.access.Unlock()
}

// detachIdle removes the resident engine so the caller can close it outside every lock, and reports
// it. It refuses while a start is in flight or while any acquired tunnel has not been released -
// both are resources that are still being used, so closing them here would be the very race an
// idle-release action must not have.
func (c *h2FallbackClient) detachIdle() naiveH2Client {
	c.access.Lock()
	defer c.access.Unlock()
	if c.closed || c.client == nil || c.creating != nil || c.admitted > 0 || c.inFlight > 0 {
		return nil
	}
	client := c.client
	c.client = nil
	c.counters.releases++
	c.counters.resident = false
	return client
}

// releaseIdle is detachIdle plus the close. Returns whether an engine was released.
func (c *h2FallbackClient) releaseIdle() bool {
	client := c.detachIdle()
	if client == nil {
		return false
	}
	c.reportCloseFailure("idle release", client.Close())
	return true
}

// CloseAllConnections drops the fallback engine's pooled transport connections without touching its
// lifecycle. Used on a network change; it is a no-op when no engine exists.
//
// The call is counted (inFlight) so a Close that arrives meanwhile retires the client instead of
// destroying the handle this call is running on.
func (c *h2FallbackClient) CloseAllConnections() {
	c.access.Lock()
	client := c.client
	if client == nil {
		c.access.Unlock()
		return
	}
	c.inFlight++
	c.access.Unlock()

	defer c.leaveEngine(client)
	client.CloseAllConnections()
}

// leaveEngine ends one CloseAllConnections call and performs a deferred close when it was the last.
func (c *h2FallbackClient) leaveEngine(client naiveH2Client) {
	c.access.Lock()
	c.inFlight--
	var retire naiveH2Client
	if c.inFlight == 0 && c.retire == client {
		retire = c.retire
		c.retire = nil
	}
	c.access.Unlock()
	if retire != nil {
		c.reportCloseFailure("deferred close after native call", retire.Close())
	}
}

// stats is one consistent snapshot of the fallback engine slot.
func (c *h2FallbackClient) stats() engineLifecycleCounters {
	c.access.Lock()
	defer c.access.Unlock()
	counters := c.counters
	counters.resident = c.client != nil
	return counters
}

// peek returns the created client, if any, without creating one.
func (c *h2FallbackClient) peek() naiveH2Client {
	c.access.Lock()
	defer c.access.Unlock()
	return c.client
}

// Close is the terminal teardown. A creation in flight will see `closed` and release its late
// engine; a tunnel still holding an admission is closed with the client, which is what shutdown
// means.
//
// The native close runs with no lock held, and when a CloseAllConnections call is running on the
// engine the close is RETIRED: the slot is emptied here and the last caller to leave that call
// performs it.
func (c *h2FallbackClient) Close() error {
	c.access.Lock()
	if c.closed {
		c.access.Unlock()
		return nil
	}
	c.closed = true
	c.counters.resident = false
	client := c.client
	c.client = nil
	if client == nil {
		// A creation in flight will see `closed` and release its late engine.
		c.access.Unlock()
		return nil
	}
	if c.inFlight > 0 {
		c.retire = client
		c.access.Unlock()
		return nil
	}
	c.access.Unlock()
	return client.Close()
}

// dialNaiveH2 performs one HTTP/2 CONNECT attempt for the opt-in fallback.
//
//   - engine-level client available  -> use it (the hard guarantee), holding its admission for the
//     life of the tunnel so an idle release cannot close the engine under the flow;
//   - owner closed                   -> terminating error, NO primary dispatch;
//   - caller cancelled               -> its own error, NO primary dispatch;
//   - creation failed                -> BEST-EFFORT: the primary engine's
//     per-request H2 choice (previous behaviour; may follow Alt-Svc).
func dialNaiveH2(ctx context.Context, primary naiveDialerClient, h2 *h2FallbackClient, l logger.ContextLogger, destination M.Socksaddr) (net.Conn, error) {
	if h2 != nil {
		client, release, err := h2.acquire(ctx)
		switch {
		case err == nil:
			conn, dialErr := dialNaiveTunnel(ctx, client, destination)
			if dialErr != nil {
				release()
				return nil, dialErr
			}
			// The release runs when the CONNECT closes: that is the event after which nobody is
			// using this engine, and the only safe moment for an idle release to take it.
			return &trackedTunnelConn{Conn: conn, release: release}, nil
		case errors.Is(err, errH2FallbackClosed):
			return nil, err
		case ctx.Err() != nil:
			return nil, ctx.Err()
		default:
			// The hard guarantee is gone at this point: the engine that is pinned QUIC-off could
			// not be created, and the surviving path is the PRIMARY engine with -force-quic merely
			// removed. The pinned Cronet documents that a QUIC-enabled engine can still negotiate
			// QUIC through a cached Alt-Svc, so this attempt is best-effort HTTP/2 at most - and
			// calling it "HTTP/2" in the logs is how a fallback that did not happen looks like one
			// that did (round-07 audit, finding D2).
			if primary == nil {
				// There is no primary to continue on: this call exists because the primary could
				// not start. Dialling with a nil client would panic inside the tunnel path, so the
				// creation failure is the answer.
				return nil, err
			}
			l.WarnContext(ctx, "naive H2 fallback engine unavailable (", err,
				"); continuing on the primary engine, which is NOT guaranteed to use HTTP/2: ",
				"it may still negotiate QUIC via a cached Alt-Svc")
		}
	}
	return dialNaiveTunnelWithQUIC(ctx, primary, destination, false)
}
