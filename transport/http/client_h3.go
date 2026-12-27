//go:build with_quic

package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/congestion"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-quic"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"
)

func init() {
	NewHTTP3Client = newHTTP3Client
}

type http3ClientImpl struct {
	dialer N.Dialer
	// connDialer, when set, replaces candidate SELECTION. See HTTP3ConnDialer. nil means
	// connect one candidate and use it, which is the previous behaviour.
	connDialer HTTP3ConnDialer
	// connectCandidate builds one candidate at a chosen address, and is the ONLY place the
	// UDP dial, the QUIC start and the congestion-control installation happen. It is handed
	// to the hook so a caller racing candidates cannot get that ordering wrong.
	connectCandidate HTTP3CandidateConnector
	tlsConfig        aTLS.Config
	server           M.Socksaddr
	authority        string
	// http3Authority is the authority this connection is authenticated for. It is what
	// the generic request path validates against; see Client.validateSameOrigin.
	http3Authority string
	headers        http.Header
	authorization  string
	quicConfig     *quic.Config
	// congestionControl is resolved once in newHTTP3Client. nil means "keep
	// quic-go's default sender", which is what an unset option selects.
	congestionControl func(conn *quic.Conn) congestion.CongestionControl
	transport         *http3.Transport
	access            sync.Mutex
	conn              *http3.ClientConn
	rawConn           net.Conn
	// retiredConns holds connections that received GOAWAY and were removed from the
	// new-request pool. They are deliberately NOT closed: streams already accepted on
	// them must run to completion. Each entry is closed when its connection ends (see
	// closeRetiredWhenDone), and Close/ResetConnection tear down any that are left.
	// Guarded by access.
	retiredConns map[*http3.ClientConn]net.Conn
	// activeStreams counts the request streams this client has reserved on each connection:
	// from just before OpenRequestStream (or an existing-connection RoundTrip) until that
	// stream's owner is finished with it (Close of the returned stream, or the response body
	// of RoundTripExistingHTTP3). A connection retired by its own tunnel window is closed as
	// soon as this count reaches zero; QUIC keepalive must not pin it forever. Guarded by access.
	activeStreams map[*http3.ClientConn]int
	// retiredCloseOnEmpty marks a connection retired by its tunnel window that still has an
	// active stream when it leaves the pool. releaseStream closes it when the last stream ends.
	// GOAWAY retirement is NOT in this map: it keeps its existing idle-only trim. Guarded by access.
	retiredCloseOnEmpty map[*http3.ClientConn]bool
	// dialGateAccess protects dialGate, the per-generation single flight that serialises dials
	// without holding access; see acquire.
	dialGateAccess sync.Mutex
	dialGate       *http3DialGate
	// closed stops this client from installing a connection dialled after Close.
	closed atomic.Bool
	// generation increments every time a NEW ClientConn is installed or the connection is
	// retired (reset/close). It exists so lifecycle tracing can say "old 3 -> new 4" instead of
	// pointing at two opaque pointers, which is what makes a redial visible in a log without an
	// operator having to correlate addresses, and it is what retires an in-flight dial.
	generation atomic.Uint64
	// lifecycleLogger is a copy of the owning Client's. nil is allowed and means "do not
	// trace", which is what every construction site that does not set it gets.
	//
	// loggerAccess publishes it: traceLifecycle may run while access is held (publishConn), so the
	// logger cannot be read under the pool lock, and SetLifecycleLogger can be called while a
	// request is tracing. The mutex is separate from access so logging never extends the critical
	// section that protects the connection.
	loggerAccess    sync.Mutex
	lifecycleLogger logger.ContextLogger
	// onTunnelGeometryFailure is the outer Client's hook into the same H3 failure verdict used
	// for handshake/CONNECT failures. Guarded by access.
	onTunnelGeometryFailure func()
}

// QUICConfig reports the configuration this client hands to quic-go for its one shared
// connection.
//
// It is a QUERY, not a setter: the caller gets a clone, so nothing outside this file can change
// what the connection dials with. It exists because the outer packet-size ceiling is a fact a test
// (and a diagnostic) has to read from the object the REAL constructor produced - asserting on a
// configuration struct that was never passed down is exactly how a ceiling can look applied while
// the library reads another field. See HTTP3QUICConfig for the exported form.
func (c *http3ClientImpl) QUICConfig() *quic.Config {
	if c == nil || c.quicConfig == nil {
		return nil
	}
	return c.quicConfig.Clone()
}

// HTTP3QUICConfig reports the quic.Config the HTTP/3 connection of this client will be dialled
// with, and false when this client is not configured for HTTP/3.
//
// # Why the transport exposes this
//
// The outer QUIC packet size of a MASQUE tunnel is decided by the endpoint constructor and then
// travels through HTTP3Options -> this client -> quic-go. Every link is in a different package, so
// the only place the chain can be asserted end to end is here, where the quic.Config exists. A
// test that re-derived the value from the options would pass while a dropped assignment left the
// library on its default; that is the failure this accessor prevents.
func (c *Client) HTTP3QUICConfig() (*quic.Config, bool) {
	if c == nil || c.http3 == nil {
		return nil, false
	}
	provider, isProvider := c.http3.(interface{ QUICConfig() *quic.Config })
	if !isProvider {
		return nil, false
	}
	config := provider.QUICConfig()
	if config == nil {
		return nil, false
	}
	return config, true
}

func newHTTP3Client(options ClientOptions, authorization string) (http3Client, error) {
	if options.TLSConfig == nil {
		return nil, E.New("HTTP/3 requires TLS")
	}
	dialer := options.RawDialer
	if dialer == nil {
		dialer = N.SystemDialer
	}
	quicConfig := httpclient.NewQUICConfigWithWindows(options.HTTP3Options, options.quicWindows, options.hasQUICWindows)
	quicConfig.EnableDatagrams = true
	// Resolve the client congestion control ONCE, at construction, so an
	// unrecognised value is a configuration error reported at load rather than a
	// failure on the first packet. An unset option resolves to CUBIC explicitly
	// (see NewClientCongestionControl), so check and run agree on the algorithm.
	congestionControl, err := httpclient.NewClientCongestionControl(options.HTTP3Options.CongestionControl)
	if err != nil {
		return nil, err
	}
	headers := options.Headers.Clone()
	authority := options.Server.String()
	if options.Authority != "" {
		authority = options.Authority
	}
	if headers != nil {
		if host := headers.Get("Host"); host != "" {
			authority = host
		}
		headers.Del("Host")
	}
	impl := &http3ClientImpl{
		dialer:            dialer,
		tlsConfig:         options.TLSConfig,
		server:            options.Server,
		authority:         authority,
		headers:           headers,
		authorization:     authorization,
		quicConfig:        quicConfig,
		congestionControl: congestionControl,
		connDialer:        options.HTTP3ConnDialer,
		transport:         &http3.Transport{EnableDatagrams: true, DisableCompression: true},
	}
	// Bound after construction so it closes over the fully built value.
	impl.connectCandidate = impl.connectCandidateAt
	return impl, nil
}

// existingConn returns the live, memoized ClientConn WITHOUT dialing.
//
// It shares the liveness test with acquire() -- the connection must exist and its context must
// not be done -- so the two agree about what "usable" means. The difference is only what
// happens when there is none: acquire() dials, this reports failure.
func (c *http3ClientImpl) existingConn() (*http3.ClientConn, bool) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.conn != nil && c.conn.Context().Err() == nil {
		return c.conn, true
	}
	return nil, false
}

// HTTP3ConnectionAuthority implements http3ExistingConnectionRoundTripper.
func (c *http3ClientImpl) HTTP3ConnectionAuthority() (string, bool) {
	if _, live := c.existingConn(); !live {
		return "", false
	}
	return c.authority, true
}

// cachedConn returns the live, memoized connection and reports WHY a cached one was rejected.
func (c *http3ClientImpl) cachedConn(ctx context.Context) (*http3.ClientConn, bool) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.conn != nil && c.conn.Context().Err() == nil {
		return c.conn, true
	}
	// Report WHY the cached connection was rejected, which is the difference between "there was
	// never one" and "there was one and it is dead" -- the distinction the 1.84s/30s investigation
	// could not make from the logs it had.
	if c.conn != nil {
		c.traceLifecycle(ctx, "http3 cached connection rejected", c.generation.Load(), 0, c.conn,
			"cached_error", c.conn.Context().Err())
	} else {
		c.traceLifecycle(ctx, "http3 connection cache empty", c.generation.Load(), 0, nil)
	}
	if c.rawConn != nil {
		c.rawConn.Close()
		c.rawConn = nil
	}
	return nil, false
}

// acquire returns a live HTTP/3 connection, dialing one if the cache is empty.
//
// # Ownership: no long I/O under the pool lock
//
// The dial and the QUIC handshake used to run while holding c.access, so ResetConnection (a network
// change) waited for a handshake that belonged to the network being left - up to the handshake
// timeout. The dial now runs outside the lock, serialised by a per-generation gate, and the result
// is only installed if the generation it was made on is still current; a late dial closes its
// connection instead of resurrecting the old network.
//
// # Why a retired gate does not hold the new generation
//
// A dial from a retired generation is being abandoned anyway. The new generation takes the slot
// over and dials immediately, because waiting would spend the caller's budget on a handshake that
// belongs to the network being left - and on a transition that is exactly when the user is waiting
// for the first packet. The retired dial's release only clears the slot when it is still its own
// (see acquireDialSlot), and its result is discarded by publishConn's generation check.
func (c *http3ClientImpl) acquire(ctx context.Context) (*http3.ClientConn, error) {
	for {
		if clientConn, live := c.cachedConn(ctx); live {
			c.traceLifecycle(ctx, "http3 connection accepted from cache", c.generation.Load(), 0, clientConn)
			return clientConn, nil
		}
		generation := c.generation.Load()
		releaseSlot, err := c.acquireDialSlot(ctx, generation)
		if err != nil {
			return nil, err
		}
		// Another setup may have published while this one waited for the slot.
		if clientConn, live := c.cachedConn(ctx); live {
			releaseSlot()
			c.traceLifecycle(ctx, "http3 connection accepted from cache", c.generation.Load(), 0, clientConn)
			return clientConn, nil
		}
		if c.generation.Load() != generation {
			// The network moved while this call waited; retry against the new generation.
			releaseSlot()
			continue
		}
		rawConn, quicConn, dialErr := c.createConn(ctx, generation)
		if dialErr != nil {
			releaseSlot()
			return nil, dialErr
		}
		clientConn, published := c.publishConn(ctx, generation, rawConn, quicConn)
		releaseSlot()
		if !published {
			c.traceLifecycle(ctx, "http3 dial finished on a retired generation", c.generation.Load(), generation, nil)
			return nil, errHTTP3DialSuperseded
		}
		return clientConn, nil
	}
}

// dialConn performs one connection attempt. It runs WITHOUT the pool lock; see acquire.
func (c *http3ClientImpl) dialConn(ctx context.Context, generation uint64) (net.Conn, *quic.Conn, error) {
	// One connector, used by BOTH paths, so a raced candidate and a plain one are built the
	// same way. That is what keeps the congestion-control ordering identical whether or not a
	// hook is installed: the connector is the only place it happens.
	//
	// The UDP dial happens INSIDE the connector rather than before the branch, because dialing
	// first would create a socket that a hook choosing its own candidate never uses -- it would
	// be overwritten and leak. An earlier version did exactly that, and the regression test
	// caught it by asserting this client's dialer is not called when a hook is set.
	var (
		rawConn  net.Conn
		quicConn *quic.Conn
		err      error
	)
	// The reserve is applied at the PUBLIC entry (DialContext / OpenTunnel), where the caller's own budget is still
	// intact; by the time this function runs the context already carries the establish window, and halving that would
	// halve the window a second time.
	dialCtx := ctx
	if c.connDialer != nil {
		// The caller owns candidate SELECTION and returns only a connection whose QUIC
		// handshake has COMPLETED, so this path's winner is the racer's winner. Everything
		// after this point is unchanged, which keeps the memoization and the wrapping
		// identical to the default path.
		rawConn, quicConn, err = c.connDialer(dialCtx, c.server, c.candidateConnector())
	} else {
		rawConn, quicConn, err = c.candidateConnector()(dialCtx, c.server.Addr)
	}
	if err != nil {
		c.traceLifecycle(ctx, "http3 dial failed", c.generation.Load(), 0, nil, "error", err)
		if c.generation.Load() != generation {
			return nil, nil, errHTTP3DialSuperseded
		}
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if httpclient.IsH3IdentityFailure(err) {
			// A certificate/hostname/trust failure is a verdict about the PEER, not about the
			// availability of HTTP/3: the same endpoint over TCP would reject us identically.
			// Returning it unwrapped keeps it out of the broken ladder (so the next legitimate
			// H3 attempt is not postponed) and out of the fallback decision (so a downgrade
			// cannot paper over an authentication failure).
			// The connector already names the destination, so the error is returned as it is.
			return nil, nil, err
		}
		return nil, nil, E.Cause1(ErrHTTP3Unavailable, err)
	}
	return rawConn, quicConn, nil
}

// createConn runs ONE physical H3 connection creation under the process admission policy.
//
// # Why this is the creation seam
//
// acquire() is the only place this client ever creates a connection; every later use comes from
// cachedConn. The permit therefore covers exactly a creation and is released when the creation
// returns, so a reused pooled connection never reaches it - the same rule common/httpclient and
// transport/v2rayxhttp carry for their own H3 clients. MASQUE's tunnel reaches this seam through
// NewClientWithTLS (protocol/masque) and OpenTunnelWithInfo (transport/masque), which is why the
// HTTP/3 branch had no creation bound while its HTTP/2 sibling was charged through common/tls.
//
// # Why the candidate race is one creation, not one permit per candidate
//
// With an HTTP3ConnDialer the transport may build SEVERAL candidate connections and keep the first
// whose handshake completes; the losers are closed before the hook returns. That whole race is one
// logical connection creation, so it is admitted once, before the first candidate. Charging each
// candidate would multiply one creation by the number of resolved addresses, and under a tight
// budget the speculative attempts could hold the slots the winner of the same race needs.
//
// # Why the guard is read from the DIAL context, not captured at construction
//
// A Box constructs endpoints BEFORE the oomkiller service that registers the guard (box.go builds
// endpoints, then services), and the service registry is a shared mutable value. A guard captured
// in NewClientWithTLS would therefore be nil for the MASQUE endpoint - exactly the caller this
// admission exists for - while an HTTP client built after the service (outbounds) would see it.
// Reading the guard from the dial context sees the guard that exists when the connection is
// created, for every caller, and costs one registry lookup per connection (not per request).
//
// # Why admission outcomes are separated from the H3 classification
//
// dialConn() labels a failed creation ErrHTTP3Unavailable, which advances the H3 verdict and
// fallback ladder. An admission refusal or wait is this process's own backpressure: the peer was
// never contacted and the HTTP/2 sibling draws on the SAME gate, so recording it as a path failure
// would let one memory-pressure episode demote a healthy authority. A refusal is therefore returned
// as the guard's own error (see resourceguard.IsLocalRejection), and a wait that outlived the
// attempt window is marked errHTTP3AdmissionDeferred so the two upper-level classifiers cannot
// mistake it for the QUIC timeout it also is. Using the context error alone was the M06 defect: the
// window's DeadlineExceeded and a handshake's DeadlineExceeded were the same value, so both were
// charged to the peer.
//
// Failure, cancellation and close all leave through AdmitCreation's deferred release, and a
// superseded dial (network change) releases its permit when the creation returns before acquire's
// generation check discards the result.
func (c *http3ClientImpl) createConn(ctx context.Context, generation uint64) (net.Conn, *quic.Conn, error) {
	guard := resourceguard.FromContext(ctx)
	if guard == nil {
		return c.dialConn(ctx, generation)
	}
	var (
		rawConn  net.Conn
		quicConn *quic.Conn
		// started records whether the gate let the creation run. It is what separates a local
		// admission outcome from a creation that ran and failed: AdmitCreation returns the
		// constructor's error unchanged on the admitted path, so the error ALONE cannot tell
		// the two apart, and a real QUIC handshake timeout is also a context.DeadlineExceeded.
		started bool
	)
	create := func(admitCtx context.Context) error {
		started = true
		var dialErr error
		rawConn, quicConn, dialErr = c.dialConn(admitCtx, generation)
		return dialErr
	}
	// The key is the destination, not just the seam: the fast-fail window it arms must be scoped
	// to the server that failed, or a storm against one node would slow every other node's H3.
	if err := guard.AdmitCreation(ctx, "http/h3/"+c.server.String(), create); err != nil {
		if started {
			// The creation ran and failed; dialConn already classified it.
			return nil, nil, err
		}
		// The creation never started: the gate was still making it wait when this attempt's
		// own window expired. The gate reports the context's error, and that context IS the
		// attempt window, so the result is a bare context.DeadlineExceeded - the same value a
		// QUIC handshake timeout returns. Without a marker the two upper-level classifiers
		// (client.go, tunnel_client.go) would record a peer they never contacted as unavailable
		// and fall back for a creation this process itself refused.
		//
		// ErrWaitTimeout is the guard's own name for "a waiter did not receive a slot inside
		// its budget"; mapping to it keeps the outcome a local rejection at the route layer
		// (route.admissionBackpressure) instead of path evidence.
		if errors.Is(err, context.DeadlineExceeded) {
			err = E.Cause1(resourceguard.ErrWaitTimeout, err)
		}
		return nil, nil, E.Cause1(errHTTP3AdmissionDeferred, err)
	}
	return rawConn, quicConn, nil
}

// publishConn installs a freshly dialled connection, unless the generation it belongs to has been
// retired (reset or close) in the meantime.
func (c *http3ClientImpl) publishConn(ctx context.Context, generation uint64, rawConn net.Conn, quicConn *quic.Conn) (*http3.ClientConn, bool) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.closed.Load() || c.generation.Load() != generation {
		if quicConn != nil {
			quicConn.CloseWithError(0, "")
		}
		if rawConn != nil {
			rawConn.Close()
		}
		return nil, false
	}
	previousGeneration := c.generation.Load()
	c.conn = c.transport.NewClientConn(quicConn)
	c.rawConn = rawConn
	generation = c.generation.Add(1)
	c.traceLifecycle(ctx, "http3 dial succeeded", generation, previousGeneration, c.conn)
	return c.conn, true
}

// retireConn removes a connection that received GOAWAY from the new-request pool
// WITHOUT closing it.
//
// RFC 9114 §5.2 forbids opening new request streams on a connection after
// GOAWAY, but the streams the peer already accepted keep running. So the
// connection must leave the pool (otherwise every later request keeps reusing a
// connection that can only refuse) while its existing streams finish normally.
// quic-go closes the connection itself once its streams are empty; that is also
// when the UDP socket is released, so a watcher goroutine ties the two together.
//
// The comparison is on the pointer: if another request already retired this
// connection and a replacement has been published, the replacement is left
// alone.
func (c *http3ClientImpl) retireConn(ctx context.Context, clientConn *http3.ClientConn) bool {
	if clientConn == nil {
		return false
	}
	c.access.Lock()
	if c.conn != clientConn {
		c.access.Unlock()
		return false
	}
	rawConn := c.rawConn
	c.conn = nil
	c.rawConn = nil
	if c.retiredConns == nil {
		c.retiredConns = make(map[*http3.ClientConn]net.Conn)
	}
	c.retiredConns[clientConn] = rawConn
	generation := c.generation.Load()
	c.access.Unlock()
	c.traceLifecycle(ctx, "http3 connection retired after GOAWAY", generation, 0, clientConn)
	go c.closeRetiredWhenDone(clientConn)
	return true
}

// reserveStream records that a request stream is about to be opened on clientConn. The count is
// what lets a connection retired by its tunnel window wait for the streams that were already
// accepted on it instead of closing them, while still closing promptly when the last one ends.
func (c *http3ClientImpl) reserveStream(clientConn *http3.ClientConn) {
	c.access.Lock()
	if c.activeStreams == nil {
		c.activeStreams = make(map[*http3.ClientConn]int)
	}
	c.activeStreams[clientConn]++
	c.access.Unlock()
}

// releaseStream ends one reservation. If this was the last active stream on a connection retired
// by its own tunnel window, the connection is closed now: a non-GOAWAY retired HTTP/3 connection
// has no close-at-streams-empty of its own, and with QUIC keepalive it would otherwise outlive
// its idle timeout and pin its UDP socket and goroutines until ResetConnection or Close.
func (c *http3ClientImpl) releaseStream(clientConn *http3.ClientConn) {
	closeNow := false
	c.access.Lock()
	if active := c.activeStreams[clientConn]; active > 1 {
		c.activeStreams[clientConn] = active - 1
	} else {
		delete(c.activeStreams, clientConn)
		if c.retiredCloseOnEmpty[clientConn] {
			delete(c.retiredCloseOnEmpty, clientConn)
			closeNow = true
		}
	}
	c.access.Unlock()
	if closeNow {
		_ = clientConn.CloseWithError(quic.ApplicationErrorCode(http3.ErrCodeNoError), "")
	}
}

// retireConnOnWindow removes from the new-request pool a connection whose tunnel attempt window
// has just expired. Unlike a GOAWAY retirement (retireConn), this connection was not refused by
// the peer: quic-go will not close it merely because its streams end. If streams already exist on
// it they keep running; the last releaseStream closes the connection, and closeRetiredWhenDone
// then clears the tracking and the UDP socket. With no active stream the close is immediate.
func (c *http3ClientImpl) retireConnOnWindow(ctx context.Context, clientConn *http3.ClientConn) bool {
	if clientConn == nil {
		return false
	}
	c.access.Lock()
	if c.conn != clientConn {
		c.access.Unlock()
		return false
	}
	rawConn := c.rawConn
	c.conn = nil
	c.rawConn = nil
	if c.retiredConns == nil {
		c.retiredConns = make(map[*http3.ClientConn]net.Conn)
	}
	c.retiredConns[clientConn] = rawConn
	closeNow := c.activeStreams[clientConn] == 0
	if !closeNow {
		if c.retiredCloseOnEmpty == nil {
			c.retiredCloseOnEmpty = make(map[*http3.ClientConn]bool)
		}
		c.retiredCloseOnEmpty[clientConn] = true
	}
	generation := c.generation.Load()
	c.access.Unlock()
	c.traceLifecycle(ctx, "http3 connection retired after its tunnel window expired", generation, 0, clientConn)
	go c.closeRetiredWhenDone(clientConn)
	if closeNow {
		_ = clientConn.CloseWithError(quic.ApplicationErrorCode(http3.ErrCodeNoError), "")
	}
	return true
}

// closeRetiredWhenDone waits for a retired connection to end and releases the UDP
// socket quic-go does not own.
func (c *http3ClientImpl) closeRetiredWhenDone(clientConn *http3.ClientConn) {
	<-clientConn.Context().Done()
	c.access.Lock()
	rawConn, loaded := c.retiredConns[clientConn]
	delete(c.retiredConns, clientConn)
	delete(c.retiredCloseOnEmpty, clientConn)
	c.access.Unlock()
	if loaded && rawConn != nil {
		_ = rawConn.Close()
	}
}

// closeRetiredLocked tears down retired connections and their sockets. The caller
// holds access.
func (c *http3ClientImpl) closeRetiredLocked() {
	for clientConn, rawConn := range c.retiredConns {
		clientConn.CloseWithError(0, "")
		if rawConn != nil {
			_ = rawConn.Close()
		}
		delete(c.retiredConns, clientConn)
	}
	// ResetConnection and Close have closed every connection this client held, current and
	// retired, so no stream reservation can end on a live connection any more.
	clear(c.retiredCloseOnEmpty)
	clear(c.activeStreams)
}

// http3DialGate is the per-generation single flight that serialises HTTP/3 dials.
type http3DialGate struct {
	generation uint64
	done       chan struct{}
}

// acquireDialSlot takes the dial slot for this generation.
//
// A slot left behind by an OLDER generation never blocks this call: the older dial is being
// abandoned, so this generation replaces the slot and dials now. A slot from a NEWER generation
// means this call is the stale one and it reports superseded (its caller retries or falls back).
// Each release only clears the slot while it is still its own, so the retired dial cannot clear
// the new generation's slot when it finally returns.
func (c *http3ClientImpl) acquireDialSlot(ctx context.Context, generation uint64) (func(), error) {
	newSlot := func() func() {
		gate := &http3DialGate{generation: generation, done: make(chan struct{})}
		c.dialGate = gate
		return func() {
			c.dialGateAccess.Lock()
			if c.dialGate == gate {
				c.dialGate = nil
			}
			close(gate.done)
			c.dialGateAccess.Unlock()
		}
	}
	for {
		c.dialGateAccess.Lock()
		gate := c.dialGate
		if gate == nil {
			release := newSlot()
			c.dialGateAccess.Unlock()
			return release, nil
		}
		if gate.generation != generation {
			if gate.generation > generation {
				c.dialGateAccess.Unlock()
				return nil, errHTTP3DialSuperseded
			}
			// The pool still carries a dial for a retired generation. Take the slot over: the
			// retired dial's release is a no-op for this slot and its result will be discarded.
			release := newSlot()
			c.dialGateAccess.Unlock()
			return release, nil
		}
		waiting := gate.done
		c.dialGateAccess.Unlock()
		select {
		case <-waiting:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// traceLifecycle emits a connection-lifecycle event at TRACE level.
//
// # Rules for this function
//
//   - TRACE only. The success path must never produce INFO/WARN/ERROR noise; an operator who has
//     not asked for trace output must see nothing.
//   - No secrets. Never pass Authorization, Proxy-Authorization, a password, a token, or a full
//     destination URL (which can carry credentials or identifying query parameters). Callers pass
//     an authority host at most, which is already visible in every connection log.
//   - No new logging framework: this uses the logger the client was already given.
//   - It NEVER changes control flow. It is a pure observer, so it cannot affect connection
//     lifetime.
//
// traceLifecycle emits a connection-lifecycle event at TRACE level.
//
// conn is an explicit snapshot supplied by the caller: the connection whose liveness this event
// describes, or nil when the event is not about one. Reading the c.conn FIELD here was a data race
// against ResetConnection (which nils it under the pool lock) because this function is called both
// under that lock (publishConn) and outside it (acquire's fast path), and a logger must not extend
// the critical section that protects the connection. The logger itself is published under
// loggerAccess for the same reason.
func (c *http3ClientImpl) traceLifecycle(ctx context.Context, message string, generation uint64, previousGeneration uint64, conn *http3.ClientConn, keyValues ...any) {
	c.loggerAccess.Lock()
	lifecycleLogger := c.lifecycleLogger
	c.loggerAccess.Unlock()
	if lifecycleLogger == nil {
		return
	}
	fields := make([]any, 0, len(keyValues)+6)
	fields = append(fields, "protocol", "h3", "generation", generation)
	if previousGeneration != 0 {
		fields = append(fields, "previous_generation", previousGeneration)
	}
	// The connection's own view of its liveness, which is what the cache keys on. The object is
	// immutable enough to query without the pool lock; the FIELD was the racy part.
	if conn != nil {
		fields = append(fields, "conn_context_error", conn.Context().Err())
	}
	fields = append(fields, keyValues...)
	// The logger takes variadic key/value args, so the slice is spread. Passing it as a single
	// argument would log one opaque slice and lose every field -- which is the bug this
	// observability exists to prevent, in miniature.
	lifecycleLogger.TraceContext(ctx, append([]any{message}, fields...)...)
}

// http3LifecycleTracer lives in client_h3_tracer.go, WITHOUT a build constraint: the untagged
// constructor in client.go asserts against it.

// SetLifecycleLogger installs the logger used for TRACE-level connection-lifecycle events.
func (c *http3ClientImpl) SetLifecycleLogger(lifecycleLogger logger.ContextLogger) {
	c.loggerAccess.Lock()
	defer c.loggerAccess.Unlock()
	c.lifecycleLogger = lifecycleLogger
}

// candidateConnector returns the connector, binding it on first use if construction did not.
//
// Binding in the constructor is the normal path. The lazy fallback exists because a zero-value
// http3ClientImpl is constructible (tests do it), and a nil connector would otherwise panic
// inside acquire rather than dialing. That was a real crash, not a hypothetical one.
func (c *http3ClientImpl) candidateConnector() HTTP3CandidateConnector {
	if c.connectCandidate != nil {
		return c.connectCandidate
	}
	return c.connectCandidateAt
}

// connectCandidateAt establishes ONE HTTP/3 candidate at the given address.
//
// It is the single definition of how a candidate is built, and it performs the three steps in
// the order that matters:
//
//	UDP dial -> qtls.DialEarly -> ApplyClientCongestionControl
//
// The congestion control is installed here, BEFORE the handshake has been waited for, because it
// is not a post-connection option: the first flight sets the initial window and the pacing
// behaviour. A racer that built candidates itself could only apply it after HandshakeComplete,
// which is the defect this closure exists to make impossible.
//
// A per-address connector is used rather than a fixed destination so a caller can race several
// addresses, each getting its own socket and its own QUIC connection.
func (c *http3ClientImpl) connectCandidateAt(ctx context.Context, address netip.Addr) (net.Conn, *quic.Conn, error) {
	destination := c.server
	if address.IsValid() {
		destination = M.SocksaddrFrom(address, c.server.Port)
	}
	rawConn, err := c.dialer.DialContext(ctx, N.NetworkUDP, destination)
	if err != nil {
		return nil, nil, E.Cause(err, "dial UDP to ", destination)
	}
	quicConn, err := qtls.DialEarly(ctx, rawConn, c.tlsConfig, c.quicConfig)
	if err != nil {
		_ = rawConn.Close()
		return nil, nil, E.Cause(err, "QUIC dial to ", destination)
	}
	httpclient.ApplyClientCongestionControl(quicConn, c.congestionControl)
	return rawConn, quicConn, nil
}

// openStream establishes a CONNECT tunnel: one HTTP/3 stream carrying payload in both directions
// for as long as the tunnel lives.
//
// # This is not a request, and must not be treated as one
//
// Every step here -- acquire a connection, open a stream, send a CONNECT header, read the response
// -- looks like the start of an ordinary request, and that resemblance is the hazard. For an
// ordinary request the response is the END: the write side is finished once the request has been
// sent and closing it is correct cleanup. For a CONNECT the 200 is the BEGINNING, and closing the
// write side there leaves a stream that can be read but never written, so the first proxy write
// fails with "write on closed stream".
//
// The two therefore do not share an implementation. openConnectStream owns the CONNECT lifecycle
// and returns the stream LIVE; ordinary requests go through ClientConn.RoundTrip, which manages its
// own. What they DO share is the connection, how it is acquired, and the same-origin policy.
func (c *http3ClientImpl) openStream(ctx context.Context, request *http.Request) (*http3.RequestStream, *http3.ClientConn, error) {
	stream, clientConn, err := c.openConnectStream(ctx, request)
	if err != nil {
		if peerResponded(err) {
			// The peer answered. The setup context expiring afterwards does not change the answer,
			// and rewriting it to the caller's expiry would lose the status the caller needs.
			return nil, nil, E.Cause(err, "HTTP/3 CONNECT")
		}
		if ctx.Err() != nil {
			// Preserve the markers that say what the attempt proved: "nothing was written" and "the
			// peer explicitly did not process it" are retryable on another version, "the header may
			// have been written" is not, and an ANSWERED request keeps its answer. Rewriting any of
			// these to the caller's expiry would erase what the peer told us. The admission marker
			// is here for the same reason: the attempt's window expiring while the creation waited
			// is local backpressure, and collapsing it into ctx.Err() would make it look like a
			// handshake timeout to the classifier above.
			if errors.Is(err, errHTTP3ResponsePending) || errors.Is(err, errHTTP3PreSend) ||
				errors.Is(err, errHTTP3RequestRejected) || errors.Is(err, errHTTP3GracefulShutdown) ||
				errors.Is(err, errHTTP3AdmissionDeferred) {
				return nil, nil, err
			}
			return nil, nil, ctx.Err()
		}
		return nil, nil, E.Cause(err, "HTTP/3 CONNECT")
	}
	return stream, clientConn, nil
}

func (c *http3ClientImpl) DialContext(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
	stream, clientConn, err := c.openStream(ctx, &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: destination.String()},
		Host:   destination.String(),
		Header: buildRequestHeader(c.headers, c.authorization, false),
	})
	if err != nil {
		return nil, err
	}
	return &http3StreamConn{
		stream:     stream,
		remoteAddr: destination,
		release:    func() { c.releaseStream(clientConn) },
	}, nil
}

func (c *http3ClientImpl) OpenTunnel(ctx context.Context, request tunnelRequest) (DatagramStream, error) {
	requestURL := *request.url
	requestURL.Scheme = "https"
	requestURL.Host = c.authority
	header := buildRequestHeader(c.headers, c.authorization, request.originAuthorization)
	header.Set("Capsule-Protocol", "?1")
	stream, clientConn, err := c.openStream(ctx, &http.Request{
		Method: http.MethodConnect,
		Proto:  request.protocol,
		URL:    &requestURL,
		Host:   c.authority,
		Header: header,
	})
	if err != nil {
		return nil, err
	}
	return &http3RequestDatagramStream{
		stream:                 stream,
		datagramsEnabled:       clientConn.Settings().EnableDatagrams,
		reportDataPlaneFailure: func() { c.reportTunnelGeometryFailure(clientConn) },
		release:                func() { c.releaseStream(clientConn) },
		maxDatagramPayload:     h3DatagramPayloadBudget(c.quicConfig),
	}, nil
}

// h3DatagramOuterOverhead is every byte an HTTP/3 DATAGRAM can take in the outer QUIC packet
// besides the payload Stream.SendDatagram receives: 1 short-header byte, the largest connection
// ID a peer may choose (20), the largest packet number RFC 9000 allows (4), the 16-byte AEAD
// tag, the DATAGRAM frame type (1; the last frame omits its length) and the largest
// quarter-stream-ID varint HTTP/3 can prepend (8). quic-go's validateDatagramSize estimate
// subtracts only 1 + 20 + 16: it omits the packet number and the frame type, so a payload it
// accepts can still fail to fit and be dropped silently. This accounting closes that gap.
const h3DatagramOuterOverhead = 1 + 20 + 4 + 16 + 1 + 8

// h3DatagramPayloadBudget returns the largest payload the HTTP/3 datagram path may carry
// (its Context ID plus the inner IP packet) for the ACTUAL outer packet size the connection
// starts with. It mirrors quic-go's InitialPacketSize resolution: zero means quic-go's default
// 1280, the minimum is 1200, the maximum is the 1452-byte UDP payload, and
// InitialPacketSizeCeiling lowers it. Path MTU discovery only grows the packet from this
// starting size, so the starting size is a ceiling valid for the whole connection.
func h3DatagramPayloadBudget(config *quic.Config) int {
	if config == nil {
		return 0
	}
	const (
		maxPacketBufferSize = 1452
		defaultInitialSize  = 1280
		minInitialSize      = 1200
	)
	outer := maxPacketBufferSize
	initial := int(config.InitialPacketSize)
	if initial == 0 {
		initial = defaultInitialSize
	}
	if initial < minInitialSize {
		initial = minInitialSize
	}
	if initial < outer {
		outer = initial
	}
	if ceiling := int(config.InitialPacketSizeCeiling); ceiling > 0 && ceiling < outer {
		outer = ceiling
	}
	if outer <= h3DatagramOuterOverhead {
		return 0
	}
	return outer - h3DatagramOuterOverhead
}

// reportTunnelGeometryFailure forwards a data-plane geometry failure only while conn is still the
// current, live H3 connection. A late report from a stream on a connection that ResetConnection (or
// a replacement dial) has already retired must not arm the verdict for the network the client has
// moved to.
func (c *http3ClientImpl) reportTunnelGeometryFailure(conn *http3.ClientConn) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.conn != conn || c.closed.Load() || conn == nil || conn.Context().Err() != nil {
		return
	}
	// The verdict callback must run INSIDE this critical section. ResetConnections takes this
	// same lock for the old connection before it clears the H3 verdict for the new network epoch;
	// releasing the lock first would let a late report from the retired connection wake up after
	// the reset, take a fresh attempt number, and arm broken/backoff on the new epoch (a real
	// interleaving covered by review_q02 geometry-generation tests). Holding the lock makes
	// "current connection" and "record the failure against its verdict" one transaction. The
	// callback only takes the outer Client's verdict mutex; ResetConnections releases this lock
	// before it takes that mutex, so the order is acyclic.
	if c.onTunnelGeometryFailure != nil {
		c.onTunnelGeometryFailure()
	}
}

// setTunnelGeometryFailureHandler installs the outer Client's verdict callback. It is called once,
// before the client is returned to its owner and before any tunnel stream can exist.
func (c *http3ClientImpl) setTunnelGeometryFailureHandler(handler func()) {
	c.access.Lock()
	c.onTunnelGeometryFailure = handler
	c.access.Unlock()
}

// ReportDatagramGeometryFailure reports that this stream's DATAGRAM carrier cannot carry the
// CONNECT-IP minimum link MTU after a successful CONNECT. Callers that need it use an interface
// assertion; streams without ownership of an H3 carrier verdict (H2, H1, capsules) do not implement
// this method.
func (s *http3RequestDatagramStream) ReportDatagramGeometryFailure() {
	if s.reportDataPlaneFailure != nil {
		s.reportDataPlaneFailure()
	}
}

func (c *http3ClientImpl) ResetConnection() {
	c.access.Lock()
	defer c.access.Unlock()
	// Retire any dial that is in flight: its result belongs to the network being left.
	c.generation.Add(1)
	if c.conn != nil {
		c.conn.CloseWithError(0, "")
		c.conn = nil
	}
	if c.rawConn != nil {
		c.rawConn.Close()
		c.rawConn = nil
	}
	// A GOAWAY-retired connection still carrying streams belongs to the network
	// being left as well; nothing may keep using it after the transition.
	c.closeRetiredLocked()
}

func (c *http3ClientImpl) Close() error {
	c.closed.Store(true)
	c.access.Lock()
	c.generation.Add(1)
	if c.conn != nil {
		c.conn.CloseWithError(0, "")
		c.conn = nil
	}
	if c.rawConn != nil {
		c.rawConn.Close()
		c.rawConn = nil
	}
	c.closeRetiredLocked()
	c.access.Unlock()
	return c.transport.Close()
}

type http3StreamConn struct {
	stream      *http3.RequestStream
	remoteAddr  net.Addr
	writeAccess sync.Mutex
	closed      atomic.Bool
	release     func()
}

func (c *http3StreamConn) Read(p []byte) (int, error) {
	n, err := c.stream.Read(p)
	return n, c.wrapError(err)
}

func (c *http3StreamConn) Write(p []byte) (int, error) {
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	n, err := c.stream.Write(p)
	return n, c.wrapError(err)
}

func (c *http3StreamConn) wrapError(err error) error {
	if err == nil {
		return nil
	}
	if c.closed.Load() {
		return net.ErrClosed
	}
	// The wrapped error is normalised HERE, at the tunnel's own error boundary, rather than
	// left to qtls.WrapError alone.
	//
	// qtls.WrapError's contract cannot express "closed" precisely: every quic-go error type
	// implements Unwrap() returning net.ErrClosed whatever its code is, so a real fault such
	// as PROTOCOL_VIOLATION satisfies errors.Is(err, net.ErrClosed). The wrapper's own typed
	// switch never gets to run, because its first line delegates to errors.Is on the raw
	// error, and even if it did not, errors.Is would still traverse Unwrap().
	//
	// route/conn.go decides the log level with exactly that test:
	//
	//	if !E.IsClosedOrCanceled(err) {
	//	    m.logger.ErrorContext(ctx, "connection upload closed: ", err)
	//	}
	//
	// so without this the fault disappears. normalizeStreamError applies typed QUIC/HTTP3
	// classification FIRST and only then the generic closed/canceled tests, and returns a
	// visibleFault for anything that is genuinely a fault.
	return normalizeStreamError(qtls.WrapError(err))
}

func (c *http3StreamConn) CloseWrite() error {
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	return c.stream.Close()
}

func (c *http3StreamConn) Close() error {
	// Idempotent: a second Close must not CancelRead and FIN a stream that is already gone. close is called from the
	// caller's defer and from the error path, so a double close is the normal case, not an exceptional one - and the
	// second one would turn an orderly FIN into a reset.
	if c.closed.Swap(true) {
		return nil
	}
	c.stream.SetWriteDeadline(time.Now())
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	c.stream.CancelRead(0)
	err := c.stream.Close()
	if c.release != nil {
		c.release()
	}
	return err
}

func (c *http3StreamConn) LocalAddr() net.Addr {
	return M.Socksaddr{}
}

func (c *http3StreamConn) RemoteAddr() net.Addr {
	return c.remoteAddr
}

func (c *http3StreamConn) SetDeadline(t time.Time) error {
	return c.stream.SetDeadline(t)
}

func (c *http3StreamConn) SetReadDeadline(t time.Time) error {
	return c.stream.SetReadDeadline(t)
}

func (c *http3StreamConn) SetWriteDeadline(t time.Time) error {
	return c.stream.SetWriteDeadline(t)
}

func (c *http3StreamConn) NeedAdditionalReadDeadline() bool {
	return true
}

type http3RequestDatagramStream struct {
	stream           *http3.RequestStream
	datagramsEnabled bool
	// maxDatagramPayload is the largest payload SendDatagram may receive (Context ID plus
	// the inner IP packet) after the whole outer QUIC packet is accounted for; 0 = unknown.
	maxDatagramPayload int
	// reportDataPlaneFailure, when set, feeds a post-CONNECT geometry failure of THIS stream
	// back to the H3 carrier verdict. It is bound to the exact ClientConn the stream was opened
	// on, so a report from an old connection cannot poison a replacement connection's verdict.
	reportDataPlaneFailure func()
	// closed makes Close idempotent, for the same reason http3StreamConn needs it: the capsule path defers Close and
	// the error paths call it too, and a second CancelRead/Close would reset a stream that is already finished.
	closed atomic.Bool
	// writeAccess serializes Write against Close, for the same reason
	// http3StreamConn.writeAccess does.
	//
	// quic-go's http3.Stream keeps the DATA frame being written in plain fields
	// (frameHeader, bytesUnwrittenInFrame): Write mutates them, and Stream.Close
	// READS them to decide between a clean FIN and a reset (hasUnfinishedFrame).
	// Close is therefore not safe while a Write is in flight, and this wrapper is
	// exactly the place that has to make sure it never happens: the capsule path
	// writes from one goroutine and http3PacketConn.closeWithError calls Close from
	// another, and a Write parked on the stream's flow-control window is released by
	// the SetWriteDeadline below, so the two really do overlap.
	//
	// The order matters: set the deadline FIRST, so a parked Write returns, and only
	// then wait for it. Taking the lock before the deadline would wait for a write
	// that cannot finish until the connection's idle timeout.
	writeAccess sync.Mutex
	release     func()
}

func (s *http3RequestDatagramStream) Read(p []byte) (int, error) {
	return s.stream.Read(p)
}

func (s *http3RequestDatagramStream) Write(p []byte) (int, error) {
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	return s.stream.Write(p)
}

// SetWriteDeadline arms the QUIC stream deadline so an owner cancellation can release a Write
// parked on flow-control credit before Close waits for that Write. Without it, the MASQUE
// session's abortStreamWrite type assertion silently skips this wrapper and the cancellation
// close is stuck behind the blocked write.
func (s *http3RequestDatagramStream) SetWriteDeadline(t time.Time) error {
	return s.stream.SetWriteDeadline(t)
}

func (s *http3RequestDatagramStream) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	s.stream.SetWriteDeadline(time.Now())
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	s.stream.CancelRead(0)
	err := s.stream.Close()
	if s.release != nil {
		s.release()
	}
	return err
}

// DatagramsEnabled reports whether the peer negotiated HTTP Datagrams.
func (s *http3RequestDatagramStream) DatagramsEnabled() bool {
	return s.datagramsEnabled
}

// DatagramMaxPayloadSize reports the largest payload SendDatagram may receive for the actual
// outer packet size of this connection, in the same units as DatagramTooLargeError.MaxPayloadSize.
func (s *http3RequestDatagramStream) DatagramMaxPayloadSize() int {
	return s.maxDatagramPayload
}

func (s *http3RequestDatagramStream) SendDatagram(payload []byte) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	err := s.stream.SendDatagram(payload)
	if err == nil {
		return nil
	}
	var tooLarge *quic.DatagramTooLargeError
	if errors.As(err, &tooLarge) {
		return &DatagramTooLargeError{MaxPayloadSize: int(tooLarge.MaxDatagramPayloadSize) - VarintLen(uint64(s.stream.StreamID()/4))}
	}
	return err
}

// SendDatagramOwned is the ownership-transferring counterpart of SendDatagram.
//
// # The error translation must stay identical
//
// The MTU a caller learns from a too-large error is used to build an ICMP Packet Too Big, and the
// subtraction below accounts for the framing the QUIC layer measured but the caller did not send
// (the quarter stream ID, and the context ID the caller prepended). Reporting a different ceiling
// here than SendDatagram reports would make the same packet produce two different PTBs depending on
// which path happened to be used.
//
// # Ownership on each branch
//
//	unsupported  -> payload untouched, still the caller's
//	too large    -> payload rolled back by the HTTP/3 layer, still the caller's
//	success      -> payload owned by the transport, released exactly once after serialization
//
// The rollback is what makes the first two branches useful: the caller trims the buffer and builds
// the PTB, or hands it to the capsule fallback, from the very payload that failed.
func (s *http3RequestDatagramStream) SendDatagramOwned(payload http3.OwnedDatagramPayload) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	err := s.stream.SendDatagramOwned(payload)
	if err == nil {
		return nil
	}
	var tooLarge *quic.DatagramTooLargeError
	if errors.As(err, &tooLarge) {
		return &DatagramTooLargeError{MaxPayloadSize: int(tooLarge.MaxDatagramPayloadSize) - VarintLen(uint64(s.stream.StreamID()/4))}
	}
	return err
}

// SendDatagramsOwned is the batched counterpart of SendDatagramOwned.
//
// # All-or-nothing, for the same reason as the queue
//
// Either every payload is accepted (nil return, and the transport owns all of them) or none is and
// the caller still owns all of them. The caller cannot act on a partial result: it would not know
// which of its buffers were taken.
//
// # Error translation is identical to the single-packet path
//
// A batch fails on its first rejected payload, and reports it with exactly the same error the
// single-packet path would have produced for that payload -- including the too-large ceiling
// adjustment, so a PTB built from a batch failure matches one built from an individual failure.
func (s *http3RequestDatagramStream) SendDatagramsOwned(payloads []http3.OwnedDatagramPayload) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	err := s.stream.SendDatagramsOwned(payloads)
	if err == nil {
		return nil
	}
	var tooLarge *quic.DatagramTooLargeError
	if errors.As(err, &tooLarge) {
		return &DatagramTooLargeError{MaxPayloadSize: int(tooLarge.MaxDatagramPayloadSize) - VarintLen(uint64(s.stream.StreamID()/4))}
	}
	return err
}

func (s *http3RequestDatagramStream) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	return s.stream.ReceiveDatagram(ctx)
}

var (
	_ net.Conn       = (*http3StreamConn)(nil)
	_ N.WriteCloser  = (*http3StreamConn)(nil)
	_ DatagramStream = (*http3RequestDatagramStream)(nil)
)

// DialHTTP3Candidate establishes ONE HTTP/3 candidate and installs congestion control on it
// before waiting for the handshake to complete.
//
// # Why this exists
//
// The default path in acquire() is, in order:
//
//	UDP dial -> DialEarly -> ApplyClientCongestionControl -> wait -> NewClientConn
//
// A racer that calls DialEarly itself and only returns after HandshakeComplete leaves the
// congestion control to be installed later, by acquire(), which means the handshake exchanged
// packets under the DEFAULT controller. Congestion control is not a post-connection option:
// the first flight sets the initial window and the pacing behaviour, so installing it after the
// handshake is a real behavioural difference, not a bookkeeping one.
//
// This primitive gives the racer the middle three steps without duplicating any of them.
// protocol/masque supplies only candidate ordering, the stagger and the winner decision; the
// UDP dial, the TLS/QUIC construction and the congestion-control choice all stay here, where
// the transport already owns them.
//
// It does NOT touch the memoized connection: the caller (the racer) owns the returned pair
// until it hands the winner back through the hook, at which point acquire() wraps it exactly as
// before. So the memoization, the ordering and the default path are all unchanged.
func (c *http3ClientImpl) DialHTTP3Candidate(ctx context.Context, server M.Socksaddr, address netip.Addr) (net.Conn, *quic.Conn, error) {
	destination := M.SocksaddrFrom(address, server.Port)
	rawConn, err := c.dialer.DialContext(ctx, N.NetworkUDP, destination)
	if err != nil {
		return nil, nil, E.Cause(err, "dial UDP to ", address)
	}
	quicConn, err := qtls.DialEarly(ctx, rawConn, c.tlsConfig, c.quicConfig)
	if err != nil {
		_ = rawConn.Close()
		return nil, nil, E.Cause(err, "QUIC dial to ", address)
	}
	// THE point of this function: the configured congestion control is installed on the
	// connection BEFORE it has completed its handshake, so the handshake itself runs under it --
	// exactly as on the default path.
	httpclient.ApplyClientCongestionControl(quicConn, c.congestionControl)
	return rawConn, quicConn, nil
}
