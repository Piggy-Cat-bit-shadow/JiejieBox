//go:build with_naive_outbound

package naive

import (
	"context"
	"net"
	"sync"

	"github.com/sagernet/cronet-go"
)

// The primary engine's lifecycle: started on demand, released when idle, closed for good at teardown.
//
// # What cronet.NaiveClient.Start actually costs
//
// cronet.NewNaiveClient is a description until Start: it validates the reserved headers, loads the
// pinned native library and stores options (cronet-go naive_client.go:163-256). Start is where the
// network stack appears: it builds `engineCount` Chromium engines (naive_client.go:447-461,
// `1` unless `insecure_concurrency > 1` and the single-engine switch is off), each with its own
// network-service threads, socket pool, HTTP/2 session cache and, when QUIC is on, QUIC session
// state. This outbound used to call Start from adapter.StartStateStart, so every configured Naive
// node paid for a running engine whether or not anything ever selected it. A node is now a
// description until the first CONNECT needs it, and the existing idle walk
// (adapter.IdleConnectionReleaser) turns it back into one.
//
// # The four properties this file exists to keep
//
//   - One start under concurrent first demands. The first demand starts the engine; every other
//     demand waits on that start (or leaves on its own context) instead of starting a second.
//   - A failed start is retried, not cached. cronet's Start is terminal on failure: it stores
//     clientStateClosed and closes the started channel (naive_client.go:283-312), so the client that
//     failed can never start again. The retry therefore builds a NEW client, and only this holder
//     owns that decision.
//   - Close is final and a start that finishes after it is RETIRED: it is closed exactly once, never
//     published, and every later demand gets net.ErrClosed rather than resurrecting an engine.
//   - A release only happens when nothing is using the engine. The "is anything using it" decision
//     and the detach live in the same critical section as dial admission (Outbound.useAccess), so
//     "checked zero, then closed" cannot interleave with a new dial. This holder's own lock only
//     serializes the start itself and its counters.
//
// # What is deliberately not here
//
// No timer. The release is driven by the idle walk the process already runs (DEEP_IDLE, the memory
// trim, the reuse boundary and teardown all reach adapter.IdleConnectionReleaser); a private timer
// would be a second reclaim cadence that could fire while a flow is live and would have to be
// reconciled with the first one.

// naiveEngine is the started-client surface the lifecycle owns. *cronet.NaiveClient satisfies it
// exactly; the interface exists so the lifecycle can be exercised without the native archive (the
// engine kind is the only platform-specific part, and it is precisely what a unit test must not
// need).
//
// Engine() is NOT part of the interface. Reading a version string is a call into the loaded native
// library, so it is only meaningful while a real client is resident; a lifecycle fake that has no
// library must not have to provide it. engineVersionReporter is asked for it when it is available.
type naiveEngine interface {
	naiveDialerClient
	Start() error
	Close() error
	CloseAllConnections()
}

// engineVersionReporter is the optional version surface of a real client.
type engineVersionReporter interface {
	Engine() cronet.Engine
}

// engineVersionOf reports the native engine version when the client can tell us, and "" otherwise.
func engineVersionOf(client naiveEngine) string {
	reporter, isReporter := client.(engineVersionReporter)
	if !isReporter {
		return ""
	}
	return reporter.Engine().Version()
}

// engineLifecycleCounters is the monotonic history of one engine slot.
//
// Starts counts every attempt, including the ones that failed or finished after Close (lateRetired).
// Generations counts only published engines, so a test can assert "one engine for N concurrent first
// dials" and "no new generation while the resident one is in use" without trusting a log line.
type engineLifecycleCounters struct {
	starts      uint64
	failures    uint64
	generations uint64
	releases    uint64
	lateRetired uint64
	resident    bool
	version     string
}

// engineHolder owns one lazily started engine slot.
//
// The zero value is unusable: create must be set before the first acquire. A nil create is a
// programming error, not a runtime condition, so acquire does not guard against it.
type engineHolder struct {
	access sync.Mutex
	// create builds and STARTS one client. It is called with no lock held (the native start is slow
	// and must not serialize peek, Close or another waiter's cancellation) and at most once at a
	// time (see creating).
	create func() (naiveEngine, error)
	client naiveEngine
	// creating is non-nil exactly while a start is in flight. It is closed when the start finishes,
	// which wakes every waiter to re-examine the state instead of starting a second engine.
	creating chan struct{}
	closed   bool
	counters engineLifecycleCounters
}

func newEngineHolder(create func() (naiveEngine, error)) *engineHolder {
	return &engineHolder{create: create}
}

// acquire returns the resident engine, starting one if none exists. The second result is non-zero
// exactly when this call published a NEW generation, so the caller can log the first start (or a
// rebuild after an idle release) once, without reading a counter it might race with.
//
// A caller that gets a client must not hold the engine forever: the caller's demand is what
// Outbound.useAccess protects, and every successful acquire happens inside one (see
// Outbound.dialTunnelObserved). The holder itself deliberately does not track demand counts - the
// admission gate has to be shared with the secondary engine and with the connection lifetime, which
// is a property of the Outbound, not of one slot.
func (h *engineHolder) acquire(ctx context.Context) (naiveEngine, uint64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		h.access.Lock()
		if h.closed {
			h.access.Unlock()
			return nil, 0, net.ErrClosed
		}
		if h.client != nil {
			client := h.client
			h.access.Unlock()
			return client, 0, nil
		}
		if h.creating != nil {
			creating := h.creating
			h.access.Unlock()
			select {
			case <-creating:
				// The start finished, failed or was retired. Re-examine: the state is authoritative.
				continue
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			}
		}
		creating := make(chan struct{})
		h.creating = creating
		h.counters.starts++
		h.access.Unlock()

		client, err := h.create()

		h.access.Lock()
		h.creating = nil
		closed := h.closed
		generation := uint64(0)
		switch {
		case err != nil:
			h.counters.failures++
		case closed:
			// A start that finishes after Close is a retired result. It is released here, exactly
			// once, and never published.
			h.counters.lateRetired++
		default:
			h.client = client
			h.counters.generations++
			h.counters.resident = true
			h.counters.version = engineVersionOf(client)
			generation = h.counters.generations
		}
		close(creating)
		h.access.Unlock()

		if closed {
			if client != nil {
				_ = client.Close()
			}
			return nil, 0, net.ErrClosed
		}
		if err != nil {
			return nil, 0, err
		}
		return client, generation, nil
	}
}

// current returns the resident engine, or nil. It never starts one: capability queries and
// diagnostics must not defeat the point of the lazy start.
func (h *engineHolder) current() naiveEngine {
	h.access.Lock()
	defer h.access.Unlock()
	return h.client
}

// detachIdle removes the resident engine from the slot so the caller can close it OUTSIDE every
// lock, and reports it. It refuses while a start is in flight, because the engine it would return is
// about to be published and closed by that start's own caller.
//
// It does NOT check whether a flow is using the engine: that question belongs to Outbound, whose
// admission counter covers both engine slots and the connection lifetime. The caller must hold that
// gate (Outbound.useAccess) across the detach.
func (h *engineHolder) detachIdle() naiveEngine {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed || h.client == nil || h.creating != nil {
		return nil
	}
	client := h.client
	h.client = nil
	h.counters.releases++
	h.counters.resident = false
	h.counters.version = ""
	return client
}

// releaseIdle is detachIdle plus the close, for callers that are themselves the admission owner
// (tests and the secondary engine). Returns whether an engine was released.
func (h *engineHolder) releaseIdle() bool {
	client := h.detachIdle()
	if client == nil {
		return false
	}
	_ = client.Close()
	return true
}

// close is the terminal teardown. A start in flight will see closed and release its late engine; the
// call itself does not wait for that start (the dial that started it owns the wait, and blocking
// teardown on a hung native start is the failure mode this shape avoids).
func (h *engineHolder) close() error {
	h.access.Lock()
	if h.closed {
		h.access.Unlock()
		return nil
	}
	h.closed = true
	client := h.client
	h.client = nil
	h.counters.resident = false
	h.counters.version = ""
	h.access.Unlock()
	if client != nil {
		return client.Close()
	}
	return nil
}

// CloseAllConnections drops the engine's pooled transport connections without touching its
// lifecycle. It is the network-change action (a new interface really does strand every socket), not
// an idle/reclaim action: this pin's pool close terminates the CONNECT streams on it.
func (h *engineHolder) CloseAllConnections() {
	if client := h.current(); client != nil {
		client.CloseAllConnections()
	}
}

// stats is one consistent snapshot.
func (h *engineHolder) stats() engineLifecycleCounters {
	h.access.Lock()
	defer h.access.Unlock()
	counters := h.counters
	counters.resident = h.client != nil
	return counters
}

// trackedTunnelConn closes the admission it was created under exactly once, after the underlying
// connection is closed.
//
// # Why a wrapper instead of a counter in the dial path
//
// "Is a flow using this engine" is not the same question as "did DialContext return". A CONNECT can
// live for hours after the dial returns, and a tunnel that is still carrying bytes must keep its
// engine. The counter is therefore released by the connection's own Close, which is the only event
// that means the flow is over. The methods below mirror the upstream streamConn in cronet-go's
// caller (and this outbound's own upstream shape) so the wrapper is transparent to the data path:
// Upstream lets the relay chain find the real connection, and the two Replaceable answers keep the
// buffered fast paths available.
type trackedTunnelConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *trackedTunnelConn) Close() error {
	// The deferred release runs after the socket's own Close has returned, so the engine cannot be
	// released while this connection is still unwinding. It also runs when Close panics, which is
	// what keeps an admission from leaking on a bug in the underlying Close.
	defer c.once.Do(c.release)
	return c.Conn.Close()
}

func (c *trackedTunnelConn) Upstream() any { return c.Conn }

func (c *trackedTunnelConn) ReaderReplaceable() bool { return true }

func (c *trackedTunnelConn) WriterReplaceable() bool { return true }
