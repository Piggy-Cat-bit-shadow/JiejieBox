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
//   - A native call and the close of the engine it runs on are never concurrent. The pinned cronet
//     binding has no guard between Engine.CloseAllConnections and Engine.Destroy
//     (cronet-go engine_purego.go:201 and :70 call straight into the library), so a network-change
//     CloseAllConnections racing an idle release would free the handle under the syscall. Every such
//     call goes through withEngine, which counts callers; a close requested while one is in flight is
//     RETIRED and performed by the last caller to leave (see leaveEngine).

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
//
// It is a variable, not a function, so a test can prove WHERE it is called: this is a native call on
// the engine pointer, and the only place it may run is inside the publish critical section of
// acquireWithVersion. Calling it again after acquire returns is the teardown race R4-NAIVE-02 named.
var engineVersionOf = func(client naiveEngine) string {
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

// engineCloseErrorReporter is installed before the holder is used. It receives failures from
// native closes whose result cannot be returned to a caller (late retirement or a deferred close).
type engineCloseErrorReporter func(operation string, err error)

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
	// inFlight counts native calls currently running on the resident client (see withEngine).
	inFlight int
	// retire is a client whose Close was requested while a native call was still running on it. The
	// last caller to leave withEngine closes it; destroying the handle earlier would free it under
	// that call, which the pinned binding does not survive.
	retire   naiveEngine
	counters engineLifecycleCounters
	// reportCloseError preserves a native teardown failure that no caller can receive directly.
	reportCloseError engineCloseErrorReporter
}

func newEngineHolder(create func() (naiveEngine, error)) *engineHolder {
	return &engineHolder{create: create}
}

func (h *engineHolder) reportCloseFailure(operation string, err error) {
	if err != nil && h.reportCloseError != nil {
		h.reportCloseError(operation, err)
	}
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
	client, generation, _, err := h.acquireWithVersion(ctx)
	return client, generation, err
}

// acquireWithVersion is acquire plus the engine-version snapshot taken INSIDE the publish critical
// section, so a caller can log the version without touching the native client afterwards.
//
// The snapshot is the whole point: after acquire returns, a concurrent Close may retire this client
// and (once the pin accounting allows it) destroy the native engine. Re-querying Engine().Version()
// at that moment dereferences a freed handle - cronet-go's Engine() returns an empty handle after
// close (naive_client.go:541) and Version() goes through the engine pointer
// (engine_purego.go:125). Every log line that names the engine therefore prints THIS string.
func (h *engineHolder) acquireWithVersion(ctx context.Context) (naiveEngine, uint64, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		h.access.Lock()
		if h.closed {
			h.access.Unlock()
			return nil, 0, "", net.ErrClosed
		}
		if h.client != nil {
			client := h.client
			version := h.counters.version
			h.access.Unlock()
			return client, 0, version, nil
		}
		if h.creating != nil {
			creating := h.creating
			h.access.Unlock()
			select {
			case <-creating:
				// The start finished, failed or was retired. Re-examine: the state is authoritative.
				continue
			case <-ctx.Done():
				return nil, 0, "", ctx.Err()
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
		version := ""
		switch {
		case err != nil:
			h.counters.failures++
		case closed:
			// A start that finishes after Close is a retired result. It is released here, exactly
			// once, and never published.
			h.counters.lateRetired++
		default:
			// The version is read while the client is still unpublished to every other caller, so
			// this native call cannot race a teardown: Close needs this lock to detach, and a start
			// that finishes after Close is retired instead of published (the `closed` case above).
			version = engineVersionOf(client)
			h.client = client
			h.counters.generations++
			h.counters.resident = true
			h.counters.version = version
			generation = h.counters.generations
		}
		close(creating)
		h.access.Unlock()

		if closed {
			if client != nil {
				h.reportCloseFailure("late start retirement", client.Close())
			}
			return nil, 0, "", net.ErrClosed
		}
		if err != nil {
			return nil, 0, "", err
		}
		return client, generation, version, nil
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
// about to be published and closed by that start's own caller; it also refuses while a native call
// is running on that engine (withEngine), because closing it there frees the handle mid-call.
//
// It does NOT check whether a flow is using the engine: that question belongs to Outbound, whose
// admission counter covers both engine slots and the connection lifetime. The caller must hold that
// gate (Outbound.useAccess) across the detach.
func (h *engineHolder) detachIdle() naiveEngine {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed || h.client == nil || h.creating != nil || h.inFlight > 0 {
		return nil
	}
	client := h.client
	h.client = nil
	h.counters.releases++
	h.counters.resident = false
	h.counters.version = ""
	return client
}

// withEngine runs one native call against the resident engine and reports whether one existed.
//
// Every call that reaches into the loaded library goes through here, so "close the engine" can be
// ordered after it instead of racing it. The call runs with no lock held (a native call must not
// serialize a start or another caller's cancellation), and leaving it performs a close that was
// requested meanwhile.
func (h *engineHolder) withEngine(call func(naiveEngine)) bool {
	h.access.Lock()
	client := h.client
	if client == nil {
		h.access.Unlock()
		return false
	}
	h.inFlight++
	h.access.Unlock()

	defer h.leaveEngine(client)
	call(client)
	return true
}

// leaveEngine ends one withEngine call and performs a deferred close when it was the last one.
func (h *engineHolder) leaveEngine(client naiveEngine) {
	h.access.Lock()
	h.inFlight--
	var retire naiveEngine
	if h.inFlight == 0 && h.retire == client {
		retire = h.retire
		h.retire = nil
	}
	h.access.Unlock()
	if retire != nil {
		h.reportCloseFailure("deferred close after native call", retire.Close())
	}
}

// holdResident pins the resident engine for a caller that must use it OUTSIDE one call, and returns
// the release that ends the pin. It reports nil when no engine is resident.
//
// This is the difference between "give me the engine" and "give me the engine and keep it alive":
// current()/Client() hand out a pointer that a close may destroy immediately afterwards, while a pin
// makes that close RETIRE (the engine is detached and destroyed by the release, not under the
// caller). Idle release also refuses while a pin is held, so the walk cannot take the engine away
// between the caller's own steps.
func (h *engineHolder) holdResident() (naiveEngine, func()) {
	h.access.Lock()
	client := h.client
	if client == nil {
		h.access.Unlock()
		return nil, nil
	}
	h.inFlight++
	h.access.Unlock()

	var once sync.Once
	return client, func() {
		once.Do(func() { h.leaveEngine(client) })
	}
}

// releaseIdle is detachIdle plus the close, for callers that are themselves the admission owner
// (tests and the secondary engine). Returns whether an engine was released.
func (h *engineHolder) releaseIdle() bool {
	client := h.detachIdle()
	if client == nil {
		return false
	}
	h.reportCloseFailure("idle release", client.Close())
	return true
}

// close is the terminal teardown. A start in flight will see closed and release its late engine; the
// call itself does not wait for that start (the dial that started it owns the wait, and blocking
// teardown on a hung native start is the failure mode this shape avoids).
//
// When a native call is running on the resident engine, the close is RETIRED: the handle is detached
// here so no new call can reach it, and the last caller to leave withEngine performs the actual
// Close. Returning nil means "this outbound will not use the engine again", not "the native close has
// already returned".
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
	if client == nil {
		h.access.Unlock()
		return nil
	}
	if h.inFlight > 0 {
		h.retire = client
		h.access.Unlock()
		return nil
	}
	h.access.Unlock()
	return client.Close()
}

// CloseAllConnections drops the engine's pooled transport connections without touching its
// lifecycle. It is the network-change action (a new interface really does strand every socket), not
// an idle/reclaim action: this pin's pool close terminates the CONNECT streams on it.
//
// It goes through withEngine because the pinned binding has no mutex between
// Engine.CloseAllConnections and Engine.Destroy: a close that landed between the detach and the call
// would free the engine handle this call is about to hand to the library.
func (h *engineHolder) CloseAllConnections() {
	h.withEngine(func(client naiveEngine) {
		client.CloseAllConnections()
	})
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
