//go:build with_quic

package httpclient

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/congestion"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	congestion_meta1 "github.com/sagernet/sing-quic/congestion_meta1"
	congestion_meta2 "github.com/sagernet/sing-quic/congestion_meta2"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type http3Transport struct {
	h3Transport *http3.Transport
}

type http3BrokenEntry struct {
	until   time.Time
	backoff time.Duration
	// outcome is the highest attempt id whose outcome was claimed FOR THIS AUTHORITY, and
	// updatedAt is when it last changed (the ladder/prune clock).
	//
	// The ordering state is per authority on purpose: attempt ids come from one global sequence so
	// they stay comparable, but a success on authority B says nothing about authority A. A shared
	// outcome counter made B's newer success refuse A's older failure, so A's verdict silently
	// disappeared.
	outcome   uint64
	updatedAt time.Time
	// probedAt is when the last RECOVERY PROBE for this authority was claimed, and probing marks
	// the one probe in flight. They are what makes the verification opportunity BOUNDED: a live
	// verdict no longer means "HTTP/3 until the window expires", but it also must not mean "every
	// request after the first failure pays a failed HTTP/3 attempt".
	probedAt time.Time
	probing  bool
}

// h3EstablishBudget bounds how long ONE cold HTTP/3 attempt may spend becoming usable. It is the
// same 3 s window transport/http gives a CONNECT-IP setup, for the same reason: a UDP dial plus a
// handshake plus one round trip, bounded so the fallback keeps a usable share of the caller's
// budget. A var rather than a const so a test can shrink it instead of sleeping for it.
var h3EstablishBudget = 3 * time.Second

// h3FallbackReserveCap caps the share of the caller's budget the fallback is guaranteed.
//
// Without a per-request reservation, h3EstablishBudget is a bound on the HTTP/3 attempt but NOT on
// what the attempt costs the caller: a caller with a one-second deadline still paid the full three
// seconds of establishment before the fallback was allowed to start, so the fallback began after
// the budget was already gone. The non-idempotent POST with a short deadline failed instead of
// being served by the healthy HTTP/2 path that was available the whole time.
var h3FallbackReserveCap = time.Second

// h3FallbackReserve is the share of the caller's remaining budget the fallback gets.
//
// Half is the split that matters: it is proportional, so a caller with a large budget still gives
// HTTP/3 the full establishment window (the cap stops the reservation from growing without bound),
// while a caller with a short one cannot have its whole budget spent on a version that may not
// answer.
func h3FallbackReserve(remaining time.Duration) time.Duration {
	reserve := remaining / 2
	if reserve > h3FallbackReserveCap {
		reserve = h3FallbackReserveCap
	}
	return reserve
}

// h3AttemptEstablishBudget is how long ONE cold HTTP/3 attempt may spend for THIS request.
//
// It is h3EstablishBudget, reduced so that the fallback keeps h3FallbackReserve of whatever the
// caller has left. The caller's own budget is the only deadline this can be derived from, and a
// request without one keeps the full window.
func h3AttemptEstablishBudget(ctx context.Context) time.Duration {
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		return h3EstablishBudget
	}
	remaining := time.Until(deadline)
	budget := remaining - h3FallbackReserve(remaining)
	if budget > h3EstablishBudget {
		budget = h3EstablishBudget
	}
	if budget < 0 {
		budget = 0
	}
	return budget
}

// h3ProbeInterval is how often ONE request may be spent verifying an authority that is currently
// marked broken.
//
// # Why a live verdict must not be a closed door
//
// The verdict is a long window (five minutes, doubling to 48 hours). While it is live every request
// goes straight to HTTP/2, which is right for the first failure and wrong for the recovery: the
// network comes back, and HTTP/3 stays demoted - for up to two days - because the only thing that
// could have disproved the verdict was a request for HTTP/3, and no request was allowed to make
// one. The old code relied on the window expiring, so "the network is back" and "the authority is
// allowed to notice" were two different moments separated by the whole window.
//
// A cadence, not a coincidence: one probe per interval per authority, and only one in flight. The
// cost of being wrong is bounded to one failed HTTP/3 attempt per interval instead of one per
// request, and the request that pays it is still served - the probe falls back to HTTP/2 when
// nothing was sent.
var h3ProbeInterval = 30 * time.Second

// h3ProbeBudget bounds one recovery probe. It is much shorter than h3EstablishBudget because a
// probe asks one question - does this path work again? - and a path that works answers in well
// under a round trip; a path that does not is better abandoned fast while the request it borrowed
// is still inside its own budget.
var h3ProbeBudget = time.Second

// h3ProbeMinRemaining is the smallest caller budget a probe may be charged to. A caller with less
// than this keeps all of it: the probe is not urgent enough to spend a request that cannot afford
// it, and the next request with room will take the slot (the window expiry remains the floor).
var h3ProbeMinRemaining = 200 * time.Millisecond

// h3ProbeEstablishBudget is how long a recovery probe may spend establishing for this request.
func h3ProbeEstablishBudget(ctx context.Context) (time.Duration, bool) {
	budget := h3ProbeBudget
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		return budget, true
	}
	remaining := time.Until(deadline)
	if remaining < h3ProbeMinRemaining {
		return 0, false
	}
	room := remaining - h3FallbackReserve(remaining)
	if room < budget {
		budget = room
	}
	if budget <= 0 {
		return 0, false
	}
	return budget, true
}

type http3FallbackTransport struct {
	h3Transport   *http3.Transport
	h2Fallback    innerTransport
	fallbackDelay time.Duration
	// verdictAccess makes the attempt sequence number, the per-authority outcome and the memory
	// one state, so a claim and its effect cannot interleave with each other.
	verdictAccess sync.Mutex
	broken        map[string]http3BrokenEntry
	// attempt issues the sequence number stamped on each attempt. It is global so ids stay
	// comparable across authorities; the ORDERING state lives per authority (see
	// http3BrokenEntry.outcome), because an outcome for one authority says nothing about another.
	attempt uint64
	// closed is set by Close. A shutdown is not a verdict about the path, so an attempt that is
	// interrupted by it must not be turned into an HTTP/2 leg: doing that spends a TCP dial and, when
	// the fallback answered, reports success for a transport the caller already closed. Measured as
	// the open half of R1-02 (`tcp.calls=1` after Close).
	closed atomic.Bool
}

// errTransportClosed is the shutdown cause of an attempt that was interrupted by Close. It is a
// local sentinel because the caller-visible contract is "this transport is gone", not a path verdict.
var errTransportClosed = E.New("common/httpclient: the transport was closed")

func newHTTP3RoundTripper(
	rawDialer N.Dialer,
	baseTLSConfig tls.Config,
	options option.QUICOptions,
	windows quicpolicy.ReceiveWindows,
	hasWindows bool,
	admission creationAdmission,
) *http3.Transport {
	var handshakeTimeout time.Duration
	if baseTLSConfig != nil {
		handshakeTimeout = baseTLSConfig.HandshakeTimeout()
	}
	quicConfig := NewQUICConfigWithWindows(options, windows, hasWindows)
	if handshakeTimeout > 0 {
		quicConfig.HandshakeIdleTimeout = handshakeTimeout
	}
	h3Transport := &http3.Transport{
		TLSClientConfig: &stdTLS.Config{},
		QUICConfig:      quicConfig,
		Dial:            newHTTP3DialFunc(rawDialer, baseTLSConfig, handshakeTimeout, admission),
	}
	return h3Transport
}

// newHTTP3DialFunc builds the Dial callback of the pooled H3 transport.
//
// It is a named function so the admission seam can be driven directly by a test: the real http3
// transport reaches it only through a full handshake, while the property that matters here - the
// constructor is not entered when the gate refuses - is visible at this boundary.
func newHTTP3DialFunc(rawDialer N.Dialer, baseTLSConfig tls.Config, handshakeTimeout time.Duration, admission creationAdmission) func(ctx context.Context, addr string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
	return func(ctx context.Context, addr string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
		if handshakeTimeout > 0 && quicConfig.HandshakeIdleTimeout == 0 {
			quicConfig = quicConfig.Clone()
			quicConfig.HandshakeIdleTimeout = handshakeTimeout
		}
		var err error
		if baseTLSConfig != nil {
			tlsConfig, err = buildSTDTLSConfig(baseTLSConfig, M.ParseSocksaddr(addr), []string{http3.NextProtoH3})
			if err != nil {
				return nil, err
			}
		} else {
			tlsConfig = tlsConfig.Clone()
			tlsConfig.NextProtos = []string{http3.NextProtoH3}
		}
		var (
			packetConn net.Conn
			quicConn   *quic.Conn
		)
		create := func(dialCtx context.Context) error {
			conn, dialErr := rawDialer.DialContext(dialCtx, N.NetworkUDP, M.ParseSocksaddr(addr))
			if dialErr != nil {
				return dialErr
			}
			created, handshakeErr := quic.DialEarlyConn(dialCtx, conn, tlsConfig, quicConfig)
			if handshakeErr != nil {
				conn.Close()
				return handshakeErr
			}
			packetConn = conn
			quicConn = created
			return nil
		}
		// On a COLD-START connection DialEarlyConn blocks until the QUIC handshake completes or
		// times out on the pinned quic-go fork (measured in h3_zero_rtt_test.go), so this admission
		// covers that handshake, not only the socket. The 0-RTT resume path is NOT_VERIFIED: no
		// session ticket is installed there, and a resumed DialEarlyConn may return earlier.
		if admission != nil {
			err = admission(ctx, create)
		} else {
			err = create(ctx)
		}
		if err != nil {
			return nil, err
		}
		// quic-go does not own the socket it was given: close it when the connection ends.
		go func() {
			<-quicConn.Context().Done()
			packetConn.Close()
		}()
		return quicConn, nil
	}
}

func newHTTP3Transport(
	rawDialer N.Dialer,
	baseTLSConfig tls.Config,
	options option.QUICOptions,
	windows quicpolicy.ReceiveWindows,
	hasWindows bool,
	admission creationAdmission,
) (innerTransport, error) {
	return &http3Transport{
		h3Transport: newHTTP3RoundTripper(rawDialer, baseTLSConfig, options, windows, hasWindows, admission),
	}, nil
}

func newHTTP3FallbackTransport(
	rawDialer N.Dialer,
	baseTLSConfig tls.Config,
	h2Fallback innerTransport,
	options option.QUICOptions,
	windows quicpolicy.ReceiveWindows,
	hasWindows bool,
	fallbackDelay time.Duration,
	admission creationAdmission,
) (innerTransport, error) {
	return &http3FallbackTransport{
		h3Transport:   newHTTP3RoundTripper(rawDialer, baseTLSConfig, options, windows, hasWindows, admission),
		h2Fallback:    h2Fallback,
		fallbackDelay: fallbackDelay,
		broken:        make(map[string]http3BrokenEntry),
	}, nil
}

func (t *http3Transport) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTripHTTP3(t.h3Transport, request)
}

func roundTripHTTP3(transport *http3.Transport, request *http.Request) (*http.Response, error) {
	response, err := transport.RoundTrip(request)
	if !errors.Is(err, http3.ErrNoMoreStreams) || !requestReplayable(request) {
		return response, err
	}
	request, err = cloneRequestForRetry(request)
	if err != nil {
		return nil, err
	}
	return transport.RoundTrip(request)
}

func (t *http3Transport) CloseIdleConnections() {
	t.h3Transport.CloseIdleConnections()
}

func (t *http3Transport) Close() error {
	t.CloseIdleConnections()
	return t.h3Transport.Close()
}

func (t *http3FallbackTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if t.closed.Load() {
		// New work after Close: the caller's body is ours to release, because no transport saw it.
		closeRequestBody(request)
		return nil, errTransportClosed
	}
	if request.URL.Scheme != "https" || requestRequiresHTTP1(request) {
		// This branch never attempts HTTP/3 and never reaches the choke point below. A request that
		// arrives AFTER Close is already refused at the top of this function; this guard covers the
		// narrow window where Close lands between that check and this branch, which cannot be driven
		// deterministically from a test - so it is defence in depth, not a pinned behaviour.
		if t.closed.Load() {
			closeRequestBody(request)
			return nil, errTransportClosed
		}
		return t.h2Fallback.RoundTrip(request)
	}
	return t.roundTripHTTP3(request)
}

// roundTripHTTP3 is the decision point: what may this request do over HTTP/3, and what may be
// re-sent when HTTP/3 does not deliver it?
//
// # The two facts that decide a retry
//
//	sent         an HTTP/3 connection was obtained for this attempt. Only then can a request
//	             header, or any body byte, have reached the peer. A connection that was never
//	             obtained is the ONLY proof this client can have that the peer saw nothing.
//	repeatable   the operation may be performed twice without changing its effect: RFC 9110
//	             搂9.2.2's idempotent methods, or an explicit Idempotency-Key (see
//	             requestIdempotent).
//
// Re-sending additionally requires a body that can be produced again (GetBody). The three are
// independent questions and the old code answered only the last one: every request whose body had
// a GetBody was cloned and raced, so a POST whose HTTP/3 leg was merely SLOWER than the fallback
// delay was executed by both legs. "The body can be rebuilt" never implied "the operation may be
// repeated".
//
// The proof of "not sent" is what keeps the fallback usable for non-idempotent requests: when the
// UDP path is dead, the QUIC dial fails before a stream exists, so a POST still reaches HTTP/2
// exactly once instead of failing on an unavailable version.
func (t *http3FallbackTransport) roundTripHTTP3(request *http.Request) (*http.Response, error) {
	authority := requestAuthority(request)
	establishBudget := h3AttemptEstablishBudget(request.Context())
	recovering := false
	if t.h3Broken(authority) {
		// The verdict is live, so this request is not allowed to spend itself on HTTP/3 - unless
		// it is the one probe of the current interval. Either way it is served: the probe falls
		// back to HTTP/2 when the HTTP/3 attempt got no connection.
		//
		// Only a request that MAY BE REPEATED can be a probe. A probe is bounded, so it can end
		// after the request reached the peer; for a request the operation may not repeat and whose
		// body cannot be rebuilt, that end is a failure the caller cannot recover from, and the peer
		// may already have executed it. Such a request goes straight to the fallback, which was
		// always the safe answer, and a later replayable request claims the probe instead.
		if !requestIdempotent(request) || !requestReplayable(request) {
			if t.closed.Load() {
				// The choke point refuses without touching the body: this path never reached a
				// transport, so the body is ours to release.
				closeRequestBody(request)
				return nil, errTransportClosed
			}
			return t.h2FallbackRoundTrip(request)
		}
		probeBudget, claimed := t.claimH3Probe(authority, request.Context())
		if !claimed {
			if t.closed.Load() {
				closeRequestBody(request)
				return nil, errTransportClosed
			}
			return t.h2FallbackRoundTrip(request)
		}
		// The slot is released on EVERY return path, including a caller cancellation: an
		// abandoned probe must leave the authority's broken window exactly as it found it and must
		// not keep the authority from being probed again.
		defer t.finishH3Probe(authority)
		establishBudget = probeBudget
		recovering = true
	}
	attempt := t.beginH3Attempt()
	if recovering {
		// A probe asks whether the path works NOW, so it is allowed to establish. Its cache probe
		// would be answered by somebody else's in-flight dial, and when that dial is the CANCELLED
		// one the previous probe left behind, the answer is "timed out" - which consumes this
		// interval's one opportunity without learning anything about the path. The cold path joins
		// an in-flight dial too, so nothing is dialled twice.
		//
		// It also does NOT race. The race answers "which version is faster", and the fallback delay
		// that decides it is not the probe's budget: with a fallback delay shorter than a real
		// HTTP/3 establishment, the healthy leg would be cancelled by hot HTTP/2 on every interval
		// and the authority would never recover, and with a longer one a dead path would spend more
		// than the probe budget. A probe is a single bounded attempt; see round-07 review P1-1.
		return t.roundTripHTTP3Cold(request, authority, attempt, establishBudget, true)
	}
	// Ask the pool first and DO NOT dial. A miss returns ErrNoCachedConn before any connection,
	// stream or body read exists, so nothing was sent and the request can continue unchanged.
	probe := t.issueH3(request, true)
	switch {
	case probe.err == nil:
		t.clearH3Broken(authority, attempt)
		return probe.response, nil
	case probe.cacheProbeTimedOut:
		// The pool had an entry, but it was still DIALING and did not become usable inside this
		// request's probe window. Waiting longer would spend this request's budget on another
		// request's handshake. Nothing was sent by this one, so the fallback is safe and the
		// still-running dial is left alone.
		if t.closed.Load() {
			closeRequestBody(request)
			return nil, errTransportClosed
		}
		return t.h2FallbackRoundTrip(request)
	case errors.Is(probe.err, http3.ErrNoCachedConn):
		if probe.sent {
			// The request reached a connection and only THEN did the cache entry disappear (the
			// dependency's own retry can end on this sentinel). The original body may already be
			// consumed, so this is not an initial miss: do not retry cold with that body.
			return nil, E.Cause(probe.err, "the HTTP/3 cache entry disappeared after the request was dispatched")
		}
		return t.roundTripHTTP3Cold(request, authority, attempt, establishBudget, false)
	default:
		// The pool had an entry and the attempt failed on it - but "on it" is not the same as
		// "after sending". The dependency keeps a cancelled dial's error in its per-host entry
		// (quic-go http3/transport.go getClient caches cl.dialErr), so a cold dial that THIS or an
		// EARLIER request cancelled is handed to the next request as a failure of its own. In that
		// case probe.sent is false - nothing was written - and the same proof the cold path uses
		// applies: no connection means the peer saw nothing, so re-issuing over HTTP/2 cannot
		// duplicate business whatever the method or body.
		//
		// Without this split a non-idempotent POST was simply failed (retryOverH2AfterSentAttempt
		// refuses to replay it), with zero executions on both ends, and the error was the previous
		// request's context cancellation. Measured in the round-07 audit, finding A-05.
		if IsH3IdentityFailure(probe.err) {
			// Terminal: no fallback, because the peer would refuse the fallback leg too, and no
			// ladder, because this is not a transport verdict. The request body is ours to release:
			// it never reached a transport, so nothing else will close it. A one-shot body left
			// behind here is a leaked file handle and a producer blocked in Read forever.
			closeRequestBody(request)
			return nil, probe.err
		}
		t.recordH3AttemptFailure(request, authority, attempt, probe.err)
		if t.closed.Load() {
			// A shutdown is not a path verdict: neither leg may be dispatched, and the body is
			// released only when this attempt never reached a transport.
			if !probe.sent {
				closeRequestBody(request)
			}
			return nil, errTransportClosed
		}
		if !probe.sent {
			return t.h2FallbackRoundTrip(request)
		}
		return t.retryOverH2AfterSentAttempt(request, probe.err)
	}
}

// roundTripHTTP3Cold continues an attempt that found an empty pool.
func (t *http3FallbackTransport) roundTripHTTP3Cold(request *http.Request, authority string, attempt uint64, establishBudget time.Duration, probe bool) (*http.Response, error) {
	// A request that may be repeated and whose body may be rebuilt keeps the historical
	// behaviour: both versions are tried, so a dead UDP path does not cost the caller a full
	// handshake timeout. The clones are built BEFORE either goroutine starts, so a GetBody
	// failure is an ordinary error rather than a panic inside a race leg.
	if !probe && requestIdempotent(request) && requestReplayable(request) {
		h3Request, h2Request, cloneErr := cloneRequestForRace(request)
		if cloneErr == nil {
			if request.Body != nil && request.Body != http.NoBody {
				// Both legs carry rebuilt bodies; the caller's original body is never read, and
				// closing it is the transport's normal duty.
				request.Body.Close()
			}
			return t.roundTripHTTP3Race(request, authority, attempt, h3Request, h2Request)
		}
		// The body cannot be rebuilt. Fall through to a single attempt, which needs only the
		// original body - still untouched, because nothing has read it.
	}
	cold := t.issueH3WithBudget(request, false, establishBudget, probe)
	if cold.err == nil {
		t.clearH3Broken(authority, attempt)
		return cold.response, nil
	}
	if IsH3IdentityFailure(cold.err) {
		// Same ownership rule as the probe path: nothing read this body, so closing it is ours.
		closeRequestBody(request)
		return nil, cold.err
	}
	t.recordH3AttemptFailure(request, authority, attempt, cold.err)
	if t.closed.Load() {
		if !cold.sent {
			closeRequestBody(request)
		}
		return nil, errTransportClosed
	}
	if !cold.sent {
		// No connection was obtained, so no byte of this request could have reached the peer:
		// safe to re-send over HTTP/2 whatever the method or body. issueH3 left the body
		// untouched for exactly this case.
		return t.h2FallbackRoundTrip(request)
	}
	return t.retryOverH2AfterSentAttempt(request, cold.err)
}

// retryOverH2AfterSentAttempt re-sends a request whose HTTP/3 leg obtained a connection and then
// failed.
//
// Both facts are required: repeating the operation must be harmless AND the body must be
// rebuildable. When either is missing the caller gets the HTTP/3 error, because a duplicated side
// effect cannot be undone and a half-read body would be a different request.
func (t *http3FallbackTransport) retryOverH2AfterSentAttempt(request *http.Request, h3Err error) (*http.Response, error) {
	if t.closed.Load() {
		// A shutdown is not a path verdict: the retry must not be dispatched. The original body is
		// NOT closed here - this attempt reached a transport, which owns it.
		return nil, E.Errors(h3Err, errTransportClosed)
	}
	if !requestReplayable(request) {
		return nil, h3Err
	}
	// RFC 9114: an explicitly UNPROCESSED request may be retried regardless of method - it
	// cannot duplicate an effect - while every other failed attempt keeps the idempotency rule.
	if !isH3RequestRejected(h3Err) && !requestIdempotent(request) {
		return nil, h3Err
	}
	cloned, err := cloneRequestForRetry(request)
	if err != nil {
		return nil, E.Errors(h3Err, err)
	}
	return t.h2FallbackRoundTrip(cloned)
}

// issueH3 performs exactly one HTTP/3 attempt and reports whether a connection was obtained.
//
// # Why the body is shielded
//
// quic-go's RoundTripOpt closes req.Body on EVERY error, including the OnlyCachedConn miss where
// no connection exists, no stream was opened, nothing was read and nothing was sent. Forwarding
// that Close destroys a one-shot body (an io.Pipe, an upload reader) before the fallback can use
// it, which turned "UDP is blocked, use HTTP/2" into a second failure on a closed body. The shield
// makes this client the owner of the body's lifetime: it is closed here only when this attempt can
// no longer be re-sent.
// h3Issue is the outcome of one HTTP/3 attempt.
type h3Issue struct {
	response *http.Response
	err      error
	// sent reports that the transport obtained a connection for THIS request, so request bytes
	// may have reached the peer.
	sent bool
	// cacheProbeTimedOut reports that the pool entry this request joined was still DIALING when
	// the probe window expired. Nothing was sent by this request; the entry was simply not
	// usable yet.
	cacheProbeTimedOut bool
}

// cacheProbeWindow is how long a request may wait for a pool entry that is still dialing before
// it uses the fallback instead.
//
// It is the same window the race path uses to decide that HTTP/3 has had its chance, because it
// answers the same question: how long may HTTP/3 spend before the fallback starts? A ready cached
// connection answers immediately, so this window is only ever paid when the entry belongs to
// another request's in-flight dial.
//
// It is ALSO bounded by what this request can afford. Joining another request's dial is not this
// request's attempt, and the window used to be the configured fallback delay whatever the caller's
// deadline was: with a one-second budget and a one-second fallback delay, the first one-shot POST
// spent its whole budget waiting and the healthy fallback never ran - the same failure the cold
// path's budget was fixed for, on the branch that waits instead of dialling. See round-07 P1-2.
func (t *http3FallbackTransport) cacheProbeWindow(ctx context.Context) time.Duration {
	window := t.fallbackDelay
	if window <= 0 {
		window = 300 * time.Millisecond
	}
	if affordable := h3AttemptEstablishBudget(ctx); affordable < window {
		window = affordable
	}
	return window
}

// errH3CacheProbeWindow marks a probe that was still waiting for another request's dial when its
// window expired.
var errH3CacheProbeWindow = E.New("HTTP/3 cache probe exceeded its window while the pool entry was still dialing")

// cancelAttemptOnCloseBody releases the attempt context when the response body is closed. The H3
// attempt has its own establishment context; once the timer is stopped on success, nothing else
// cancels it, so without this the child context stays registered on a long-lived parent after the
// response is done. Closing the body is the natural end of the attempt's lifetime.
type cancelAttemptOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	once   sync.Once
}

func (b *cancelAttemptOnCloseBody) Close() error {
	b.once.Do(b.cancel)
	return b.ReadCloser.Close()
}

func (t *http3FallbackTransport) issueH3(request *http.Request, onlyCached bool) h3Issue {
	return t.issueH3WithBudget(request, onlyCached, h3AttemptEstablishBudget(request.Context()), false)
}

// issueH3WithBudget performs one HTTP/3 attempt whose establishment may spend at most
// establishBudget. The budget is a parameter because a RECOVERY probe is bounded by its own, much
// shorter window than a first attempt: see claimH3Probe.
func (t *http3FallbackTransport) issueH3WithBudget(request *http.Request, onlyCached bool, establishBudget time.Duration, hardBudget bool) h3Issue {
	hasBody := request.Body != nil && request.Body != http.NoBody
	attemptRequest := request
	var owner *requestBodyOwner
	var upload *uploadBody
	if hasBody {
		owner = &requestBodyOwner{body: request.Body}
		upload = &uploadBody{ReadCloser: request.Body, owner: owner}
		attemptRequest = request.Clone(request.Context())
		attemptRequest.Body = upload
	}
	var issue h3Issue
	var attemptCancel context.CancelFunc
	if onlyCached {
		var (
			established atomic.Bool
			timedOut    atomic.Bool
		)
		probeCtx, cancelProbe := context.WithCancel(attemptRequest.Context())
		attemptCancel = cancelProbe
		timer := time.AfterFunc(t.cacheProbeWindow(attemptRequest.Context()), func() {
			if !established.Load() {
				timedOut.Store(true)
				cancelProbe()
			}
		})
		defer timer.Stop()
		attemptRequest = attemptRequest.WithContext(httptrace.WithClientTrace(probeCtx, &httptrace.ClientTrace{
			GotConn: func(httptrace.GotConnInfo) { established.Store(true) },
		}))
		// The probe must not let the dependency perform its own retry: on a peer rejection it
		// removes the cached client, rebuilds the request through GetBody, re-enters with the same
		// OnlyCachedConn option and finally reports ErrNoCachedConn - the rejection is gone and the
		// rebuilt body has been consumed. Hiding GetBody makes that retry stop with an error that
		// still carries the rejection (*http3.Error in the chain), so the evidence reaches this
		// layer. The caller's own GetBody stays on the original request for the cross-version retry.
		attemptRequest.GetBody = nil
		issue.response, issue.err = t.h3Transport.RoundTripOpt(attemptRequest, http3.RoundTripOpt{OnlyCachedConn: true})
		// GotConn is the proof that this request reached a connection. ErrNoCachedConn alone is
		// NOT that proof: the dependency can end on the sentinel AFTER dispatching (its internal
		// retry loses the cache entry), and treating that as an initial miss reused a body the
		// transport had already consumed and closed.
		issue.sent = established.Load() || issue.err == nil
		if timedOut.Load() && !established.Load() {
			// The probe was a WAIT on somebody else's dial, not an attempt of this request.
			issue.cacheProbeTimedOut = true
			issue.sent = false
			issue.err = E.Errors(errH3CacheProbeWindow, context.Canceled)
		}
	} else {
		var established atomic.Bool
		attemptCtx, cancelAttempt := context.WithCancel(attemptRequest.Context())
		attemptCancel = cancelAttempt
		var gaveUp atomic.Bool
		// The attempt gets its own establishment bound.
		//
		// # Why a bound of its own is ownership, not impatience
		//
		// A cold attempt can spend the CALLER's whole budget inside the HTTP/3 transport: the
		// pool serialises dials per host, so this request can be waiting for a dial that belongs
		// to another request, and the fallback then has nothing left to spend. Observed shape:
		// request A opened a dial; request B joined it with a short budget; B timed out without
		// ever starting its own HTTP/2 attempt, on a healthy HTTP/2 path.
		//
		// The bound covers ESTABLISHMENT only. Once the transport reports a connection
		// (httptrace.GotConn) the timer does nothing, because from that point the request is
		// running under the caller's own context and its own deadline.
		//
		// hardBudget makes the bound cover the WHOLE attempt, not only its establishment. That is
		// what a recovery probe needs: a probe exists to answer "does HTTP/3 work now", its budget is
		// the only thing that may be spent on that answer, and a probe whose handshake succeeded but
		// whose response headers never arrive would otherwise run until the CALLER's deadline - the
		// hot HTTP/2 path would be reached with nothing left to spend. A normal request keeps the
		// establishment-only bound: after GotConn it runs under its own deadline.
		//
		// The bound is also the CALLER's, not only the package's: establishBudget arrives from
		// h3AttemptEstablishBudget (or, for a recovery probe, from claimH3Probe) and leaves the
		// fallback h3FallbackReserve of whatever the caller had left. A fixed window meant the
		// fallback started after the caller's deadline had already passed, so a one-shot POST with
		// a one-second budget failed on a healthy HTTP/2 path. Measured in round 07, finding A-06.
		timer := time.AfterFunc(establishBudget, func() {
			if hardBudget || !established.Load() {
				gaveUp.Store(true)
				cancelAttempt()
			}
		})
		defer timer.Stop()
		attemptRequest = attemptRequest.WithContext(httptrace.WithClientTrace(attemptCtx, &httptrace.ClientTrace{
			GotConn: func(httptrace.GotConnInfo) { established.Store(true) },
		}))
		issue.response, issue.err = t.h3Transport.RoundTrip(attemptRequest)
		// GotConn is reported after the connection (and its handshake) exists and before any
		// stream does. A dial that failed never reaches it, which is the proof used above.
		issue.sent = established.Load()
		if gaveUp.Load() && issue.err != nil {
			// Name the cause: the transport's own error is a context cancellation that this
			// package produced, and the caller must not read it as its own deadline.
			issue.err = E.Cause(issue.err, "HTTP/3 attempt exceeded ", establishBudget)
		}
	}
	if issue.err != nil && isH3RequestRejected(issue.err) {
		// Name the explicit non-processing answer, so every layer above can tell it apart from a
		// transport failure and from a possibly-sent attempt.
		issue.err = E.Cause(errH3RequestRejected, issue.err)
	}
	if owner != nil {
		switch {
		case issue.err == nil:
			// The upload may still be running after the response headers: quic-go closes the body
			// when its send goroutine reaches EOF (sendRequestBody defers body.Close), which is the
			// upload's own end, so nothing is closed here. allowClose covers the case where that
			// close arrives through an abort after this point.
			//
			// The caller can also ABANDON the response: closing the response body or cancelling the
			// request must release the body, because quic-go's send goroutine may be blocked inside
			// the caller's Read and no amount of QUIC-stream cancellation wakes a blocked Reader.
			upload.allowClose.Store(true)
			stopAfter := context.AfterFunc(request.Context(), owner.Close)
			issue.response.Body = &responseBodyWithOwner{
				ReadCloser: issue.response.Body,
				owner:      owner,
				stop:       stopAfter,
			}
		case issue.sent:
			// The body may have been consumed by the failed attempt, so it cannot carry a retry.
			upload.allowClose.Store(true)
			owner.Close()
		}
		// !sent: no byte was read, so the transport's error-path Close was suppressed and the body
		// is still owned by the request, which the fallback will hand to HTTP/2.
	}
	if attemptCancel != nil {
		if issue.err != nil || issue.response == nil || issue.response.Body == nil {
			attemptCancel()
		} else {
			issue.response.Body = &cancelAttemptOnCloseBody{ReadCloser: issue.response.Body, cancel: attemptCancel}
		}
	}
	return issue
}

// requestBodyOwner owns one request body and closes it exactly once.
//
// # Why an owner object instead of a direct Close
//
// The same body can be reached from two directions - the transport that read it and the race that
// keeps one copy per leg - and "closed exactly once" must be a property of the object rather than
// of every caller remembering the rule.
type requestBodyOwner struct {
	body io.ReadCloser
	once sync.Once
}

func (o *requestBodyOwner) Close() {
	o.once.Do(func() {
		_ = o.body.Close()
	})
}

// uploadBody is the request body handed to ONE HTTP/3 or HTTP/2 attempt.
//
// # Why the close is gated on a read
//
// quic-go closes a request body in two very different situations: after its send goroutine
// finishes (success, or an abort mid-upload) and from RoundTripOpt when the request failed before a
// stream existed. The second one must NOT destroy the caller's body, because the fallback re-sends
// it. The transport reads the body exactly when it actually starts sending, so "a read happened"
// is the proof that a Close now describes this attempt's lifecycle rather than a rejected retry.
//
// # Why the close is not tied to the response
//
// A server may answer 200 and only then read the upload. Closing at response-header time truncated
// exactly that upload (the review's probe wrote to an io.Pipe after the headers and got
// "read/write on closed pipe"); quic-go's own deferred Close fires at the upload's end, which is
// the only correct moment.
type uploadBody struct {
	io.ReadCloser
	owner   *requestBodyOwner
	started atomic.Bool
	// allowClose is set once the attempt has been decided (sent, successful, or a cancelled race
	// leg), so a transport Close that arrives afterwards is authoritative.
	allowClose atomic.Bool
}

func (b *uploadBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	// ANY read - including the 0, err one - means the transport started on this body, so a Close
	// that arrives afterwards describes this attempt's lifecycle and must be forwarded. Gating
	// only on n > 0 or EOF left the body unclosed when the very first read failed.
	b.started.Store(true)
	return n, err
}

func (b *uploadBody) Close() error {
	if b.started.Load() || b.allowClose.Load() {
		b.owner.Close()
	}
	return nil
}

func (t *http3FallbackTransport) roundTripHTTP3Race(request *http.Request, authority string, attempt uint64, h3Request *http.Request, h2Request *http.Request) (*http.Response, error) {
	type result struct {
		response *http.Response
		err      error
		h3       bool
	}
	var (
		results  = make(chan result, 2)
		cancels  []context.CancelFunc
		received int
	)
	// Each leg owns its own request-body copy and hands its transport an uploadBody. The winning
	// leg's body must stay readable after the response headers (a server can answer 200 first and
	// read the body after), so the race does NOT close it: quic-go's send goroutine closes it at
	// EOF, and allowClose lets an abort reach it too. A copy that never reached a transport has
	// nobody else to release it, and a cancelled loser is released here.
	type legState struct {
		owner   *requestBodyOwner
		upload  *uploadBody
		started bool
	}
	var legs [2]legState
	legRequest := func(index int, base *http.Request) *http.Request {
		if base.Body == nil || base.Body == http.NoBody {
			return base
		}
		owner := &requestBodyOwner{body: base.Body}
		upload := &uploadBody{ReadCloser: base.Body, owner: owner}
		legs[index] = legState{owner: owner, upload: upload}
		clone := base.Clone(base.Context())
		clone.Body = upload
		return clone
	}
	h3Leg := legRequest(0, h3Request)
	h2Leg := legRequest(1, h2Request)
	startRoundTrip := func(index int, useH3 bool, base *http.Request) {
		legs[index].started = true
		ctx, cancel := context.WithCancel(request.Context())
		cancels = append(cancels, cancel)
		raceRequest := base.WithContext(ctx)
		go func() {
			var (
				response *http.Response
				err      error
			)
			if useH3 {
				response, err = t.h3Transport.RoundTrip(raceRequest)
			} else {
				response, err = t.h2FallbackRoundTrip(raceRequest)
			}
			results <- result{response: response, err: err, h3: useH3}
		}()
	}
	finish := func(winner int) {
		for index, cancel := range cancels {
			if index != winner {
				cancel()
			}
		}
		for index := range legs {
			if legs[index].owner == nil {
				continue
			}
			// Let a transport Close that arrives later reach the body: after this point the leg
			// has either won (its upload may still be streaming) or been cancelled.
			legs[index].upload.allowClose.Store(true)
			if index != winner || !legs[index].started {
				// The cancelled loser's upload is being aborted, and a copy that never reached a
				// transport has nobody else to close it.
				legs[index].owner.Close()
			}
		}
		for range len(cancels) - received {
			go func() {
				loser := <-results
				if loser.response != nil {
					loser.response.Body.Close()
				}
			}()
		}
	}
	startRoundTrip(0, true, h3Leg)
	timer := time.NewTimer(t.fallbackDelay)
	defer timer.Stop()
	var (
		h3Err       error
		fallbackErr error
	)
	for {
		select {
		case <-timer.C:
			if t.closed.Load() {
				// The HTTP/2 leg would spend a TCP dial for a transport the caller has closed.
				finish(-1)
				return nil, errTransportClosed
			}
			if len(cancels) == 1 {
				startRoundTrip(1, false, h2Leg)
			}
		case raceResult := <-results:
			received++
			if raceResult.err == nil {
				winner := 1
				if raceResult.h3 {
					winner = 0
					t.clearH3Broken(authority, attempt)
				}
				finish(winner)
				// The winner's upload may still be running, and it may be blocked inside the
				// caller's Read (an io.Pipe, a slow producer). quic-go cannot wake that Read by
				// cancelling the stream, so the two ways a caller gives up - closing the response
				// and cancelling the request - both release the body. Normal completion still
				// closes it at EOF, and the owner makes all three paths close it exactly once.
				releaseWinner := func() {
					if legs[winner].owner != nil {
						legs[winner].owner.Close()
					}
				}
				stopAfter := context.AfterFunc(request.Context(), releaseWinner)
				raceResult.response.Body = &cancelOnCloseBody{
					ReadCloser: raceResult.response.Body,
					cancel:     cancels[winner],
					release:    releaseWinner,
					stop:       stopAfter,
				}
				return raceResult.response, nil
			}
			if raceResult.h3 {
				if IsH3IdentityFailure(raceResult.err) && len(cancels) == 1 {
					// finish(-1) releases both legs' body owners; the caller's original body is
					// released here, since this return bypasses the HTTP/2 leg that would have
					// taken it.
					// The H3 leg was refused on identity grounds and HTTP/2 has not been
					// dispatched yet: do not dispatch it. The same peer would refuse that leg for
					// the same reason, so the only thing a second attempt would produce is a
					// confusing error on top of the real one.
					finish(-1)
					return nil, raceResult.err
				}
				// recordH3AttemptFailure itself refuses an identity verdict, so the ladder is
				// protected here without a special case: nothing to arm, and the race keeps its
				// normal convergence (the other leg may still answer, which serves the business).
				t.recordH3AttemptFailure(request, authority, attempt, raceResult.err)
				h3Err = raceResult.err
				if t.closed.Load() {
					finish(-1)
					return nil, errTransportClosed
				}
				if len(cancels) == 1 {
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					startRoundTrip(1, false, h2Leg)
				}
			} else {
				fallbackErr = raceResult.err
			}
			if received < len(cancels) {
				continue
			}
			finish(-1)
			switch {
			case h3Err != nil && fallbackErr != nil:
				return nil, E.Errors(h3Err, fallbackErr)
			case fallbackErr != nil:
				return nil, fallbackErr
			default:
				return nil, h3Err
			}
		}
	}
}

type cancelOnCloseBody struct {
	io.ReadCloser
	cancel  context.CancelFunc
	release func()
	stop    func() bool
}

func (b *cancelOnCloseBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	if b.release != nil {
		b.release()
	}
	if b.stop != nil {
		b.stop()
	}
	return err
}

// responseBodyWithOwner releases the request body when the caller releases the response: closing
// the response is an abandonment of a still-running upload, and quic-go's send goroutine may be
// blocked inside the caller's Read.
type responseBodyWithOwner struct {
	io.ReadCloser
	owner *requestBodyOwner
	stop  func() bool
	once  sync.Once
}

func (b *responseBodyWithOwner) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() {
		b.owner.Close()
		if b.stop != nil {
			b.stop()
		}
	})
	return err
}

func (t *http3FallbackTransport) h2FallbackRoundTrip(request *http.Request) (*http.Response, error) {
	// Every HTTP/2 leg passes through here, including the ones that are reached without an HTTP/3
	// attempt having failed (a live verdict sends the request straight here, and a retry after a sent
	// attempt clones and calls this). A shutdown therefore has to be refused at THIS point: the
	// per-branch guards cover the branches they sit in, and a new branch added later would silently
	// inherit the old behaviour. Body ownership stays with the callers, which know whether the
	// attempt reached a transport at all.
	//
	// KNOWN, RECORDED BOUNDED RACE: a Close that lands after a caller's own `closed` check and before
	// this one leaves that caller's untouched body unreleased, because this function has no body
	// argument and cannot know whether the attempt reached a transport. The window is a couple of
	// instructions wide and cannot be driven deterministically; it is recorded as a bounded race
	// rather than closed by threading body ownership through every call site, which would be a larger
	// refactor of the fallback signature for a leak that only a shutdown can produce.
	if t.closed.Load() {
		return nil, errTransportClosed
	}
	if fallback, isFallback := t.h2Fallback.(*http2FallbackTransport); isFallback {
		return fallback.roundTrip(request, true)
	}
	return t.h2Fallback.RoundTrip(request)
}

func (t *http3FallbackTransport) CloseIdleConnections() {
	t.h3Transport.CloseIdleConnections()
	t.h2Fallback.CloseIdleConnections()
}

func (t *http3FallbackTransport) Close() error {
	// Set before anything is torn down: an attempt that is unblocked by the close below must see
	// the shutdown, not a transport error it would fall back from.
	t.closed.Store(true)
	t.CloseIdleConnections()
	// Closing only idle HTTP/2 connections left the fallback able to DIAL: a request that raced the
	// close still had a live transport underneath and spent a TCP leg (the review's finding). The
	// fallback is closed as well where it supports it, so the refusal is not only this layer's state.
	var fallbackErr error
	if closer, ok := t.h2Fallback.(io.Closer); ok {
		fallbackErr = closer.Close()
	}
	return E.Errors(t.h3Transport.Close(), fallbackErr)
}

// claimH3Probe decides whether THIS request is the authority's one recovery probe for the current
// interval, and returns the establishment budget the probe may spend.
//
// It is one decision under the verdict lock, because both halves have to hold together: the
// interval has elapsed AND no other probe is in flight. A check followed by a separate claim would
// let a burst of requests pass the check and then each start an HTTP/3 attempt against a path that
// is still broken.
func (t *http3FallbackTransport) claimH3Probe(authority string, ctx context.Context) (time.Duration, bool) {
	if authority == "" {
		return 0, false
	}
	budget, allowed := h3ProbeEstablishBudget(ctx)
	if !allowed {
		return 0, false
	}
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	entry, found := t.broken[authority]
	if !found || entry.probing {
		return 0, false
	}
	now := time.Now()
	if !entry.probedAt.IsZero() && now.Sub(entry.probedAt) < h3ProbeInterval {
		return 0, false
	}
	entry.probedAt = now
	entry.probing = true
	t.broken[authority] = entry
	return budget, true
}

// finishH3Probe releases the in-flight flag. It deliberately does NOT touch probedAt: the interval
// is measured from the moment the probe STARTED, so a probe that hung until its own budget expired
// cannot immediately trigger the next one.
func (t *http3FallbackTransport) finishH3Probe(authority string) {
	if authority == "" {
		return
	}
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	entry, found := t.broken[authority]
	if !found || !entry.probing {
		return
	}
	entry.probing = false
	t.broken[authority] = entry
}

// h3Broken reports whether the authority's HTTP/3 verdict is currently live.
func (t *http3FallbackTransport) h3Broken(authority string) bool {
	if authority == "" {
		return false
	}
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	entry, found := t.broken[authority]
	if !found {
		return false
	}
	if entry.until.IsZero() || !time.Now().Before(entry.until) {
		// The window is over, so HTTP/3 may be tried again. The entry is NOT deleted: it carries
		// the ladder rung and the outcome ordering, and deleting it here restarted the ladder at
		// five minutes on every probe and let an older failure re-arm a newer success's authority.
		return false
	}
	return true
}

// beginH3Attempt issues the sequence number that stamps one HTTP/3 attempt. It is called BEFORE
// the attempt, so "newer" means "started later" rather than "reported later".
func (t *http3FallbackTransport) beginH3Attempt() uint64 {
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	t.attempt++
	return t.attempt
}

// clearH3Broken records a successful attempt for the authority and disarms its window.
//
// The entry is KEPT, with the success's attempt id as its outcome: a failure from an older attempt
// that reports afterwards must be refused, and deleting the entry would forget that this authority
// has already been observed at that sequence number.
func (t *http3FallbackTransport) clearH3Broken(authority string, attempt uint64) {
	if authority == "" {
		return
	}
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	now := time.Now()
	entry := t.broken[authority]
	if attempt <= entry.outcome {
		return
	}
	entry.outcome = attempt
	entry.until = time.Time{}
	entry.backoff = 0
	entry.updatedAt = now
	// The success is the latest HTTP/3 evidence for this authority, so the next probe interval
	// starts here. The recovery is confirmed either way; this only keeps a probe from firing in the
	// same instant the path was proved healthy.
	entry.probedAt = now
	t.broken[authority] = entry
}

// recordH3AttemptFailure arms the per-authority verdict for an attempt that failed, and does
// nothing for an attempt that was never allowed to conclude.
//
// # Why a failed attempt is not automatically evidence
//
// The verdict this arms is long-lived and expensive to be wrong about: while it is live every
// later request for the authority goes straight to the H2 fallback, so a wrong entry costs an
// H3-capable server its H3 for the length of the window. That makes "what does this attempt
// prove?" the whole question, and the answer for a request the CALLER ended is: nothing. The
// caller's context is cancelled by a closed client, an abandoned DNS query, a refresh that lost
// its consumer, a shutdown or a caller-side deadline - none of which is a fact about the server,
// and all of which used to reach `markH3Broken` and move the authority onto HTTP/2.
//
// # Why the rule is the request's context and not only the error
//
// Reading the error alone would miss the shapes where the cancellation is laundered: a transport
// whose dial is aborted can report the underlying transport error rather than
// `context.Canceled`, and in the race path the two legs can finish in either order. The caller's
// own context is the fact that cannot be laundered - if it is done, the attempt was cut short by
// the caller, whatever error surfaced. `context.Canceled` is checked as well for the case where a
// cancellation reaches the transport without the request context being the parent that stopped.
//
// # What is deliberately still evidence
//
// Everything else, including a caller-side deadline that has NOT yet expired and any error the
// transport produced on its own - a QUIC handshake timeout, a stateless reset, a version
// negotiation failure. Those are the half-dead peers this fallback exists for, and the sibling
// implementation (`transport/v2rayxhttp`, SPEC 094) takes the same position while keeping
// `context.DeadlineExceeded` a failure on purpose. A GOAWAY is excluded above through the shared
// IsH3GracefulShutdown predicate: it is the peer's planned shutdown, and transport/http already
// classifies it as "fall back but do not advance the ladder".
func (t *http3FallbackTransport) recordH3AttemptFailure(request *http.Request, authority string, attempt uint64, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, http3.ErrNoCachedConn) {
		// Not an attempt at all: the cache was empty, so nothing was tried.
		return
	}
	if request != nil && request.Context().Err() != nil {
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	if isH3RequestRejected(err) {
		// The peer explicitly did not process the request: a retry may be safe, but the
		// transport itself is not known to be broken.
		return
	}
	if IsH3GracefulShutdown(err) {
		// The peer sent GOAWAY: it is winding the connection down and refused a new request
		// stream before anything was written. That is a planned lifecycle event, not evidence
		// about the path. transport/http deliberately keeps the same event off its own ladder
		// (errHTTP3GracefulShutdown), and charging it here pinned every H3-capable authority to
		// HTTP/2 for the first window after a server restart - the exact outcome the QP2-05 fix
		// was written to prevent. The failure still falls back to HTTP/2 for THIS request; only
		// the memory of the authority is left alone.
		return
	}
	if IsH3IdentityFailure(err) {
		// A certificate/hostname/trust verdict says nothing about whether HTTP/3 works on this
		// path: the same peer over TCP would reject us identically. Charging it to the ladder both
		// hides the cause and postpones the next legitimate attempt.
		return
	}
	if resourceguard.IsLocalRejection(err) {
		// THIS PROCESS refused (or ran out of budget for) the creation: the gate's queue was full,
		// the wait expired, the rate window was armed, or the caller's context ended. The peer was
		// never involved, so the authority learned nothing and must not advance the HTTP/3 broken
		// ladder - otherwise one memory-pressure episode would demote a healthy authority to HTTP/2
		// for five minutes and count as an H3 failure in the next diagnosis.
		return
	}
	t.markH3Broken(authority, attempt)
}

// markH3Broken records one failed HTTP/3 episode and advances the ladder by one rung.
//
// # One episode, one rung
//
// A failure that arrives while the window it opened is still live belongs to the SAME episode. A
// burst of parallel requests on a dead path joins one dial inside the HTTP/3 transport, so they
// all report the same failure; charging each of them multiplied the ladder by 2^N in one instant
// (eleven results took the 5s first rung to the 5m ceiling, which reads as "HTTP/3 has been down
// for minutes" after one blip). The open window already covers them, so the rung is only advanced
// when the previous window has actually expired - which is also what makes the ladder mean
// something: 5s, 10s, 20s ... is a record of episodes, not of goroutines. The two rungs are the
// shared policy in h3_backoff.go, the same one transport/http uses.
//
// `attempt` orders the outcome against the other attempts FOR THIS AUTHORITY. Attempt ids come
// from one global sequence (that is what makes them globally comparable), but the ordering state
// is per authority: authority B's newer success must not suppress authority A's older failure.
func (t *http3FallbackTransport) markH3Broken(authority string, attempt uint64) {
	if authority == "" {
		return
	}
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	now := time.Now()
	entry := t.broken[authority]
	if attempt <= entry.outcome {
		// A newer observation for this authority has already been recorded.
		return
	}
	entry.outcome = attempt
	entry.updatedAt = now
	entry.probedAt = now
	if !entry.until.IsZero() && now.Before(entry.until) {
		t.broken[authority] = entry
		return
	}
	next := H3BackoffInitial
	if entry.backoff > 0 {
		next = min(entry.backoff*2, H3BackoffMax)
	}
	entry.backoff = next
	entry.until = now.Add(next)
	t.broken[authority] = entry
	if len(t.broken) > 64 {
		t.pruneH3BrokenLocked(now)
	}
}

// h3BrokenPruneAge is how long an entry is kept after its last update. The entry has to outlive
// its own window (that is the ladder memory), but not forever: an authority that has been silent
// for a day starts again at the first rung.
const h3BrokenPruneAge = 24 * time.Hour

func (t *http3FallbackTransport) pruneH3BrokenLocked(now time.Time) {
	for authority, entry := range t.broken {
		if now.Sub(entry.updatedAt) > h3BrokenPruneAge {
			delete(t.broken, authority)
		}
	}
}

func NewQUICConfig(options option.QUICOptions) *quic.Config {
	return NewQUICConfigWithWindows(options, quicpolicy.ReceiveWindows{}, false)
}

// NewQUICConfigWithWindows is NewQUICConfig plus the Box's receive-window policy.
//
// # Why the policy is applied here
//
// The HTTP/3 transport is the second family of QUIC construction point in this tree: it builds a
// quic.Config from the sing-box option set instead of going through sing-quic's QUICOptions, so the
// policy has to be applied one level lower. Keeping it in the same function that builds the config
// is what makes "every HTTP/3 consumer reads the policy" one statement rather than one per caller:
// transport/http (and through it MASQUE and the http outbound) and common/httpclient both end here.
//
// hasWindows distinguishes "the Box installed no policy" from "a policy that says nothing"; the
// second still runs the legacy-window precedence, which is a no-op for the zero value but is the
// documented contract, not a special case to skip.
func NewQUICConfigWithWindows(options option.QUICOptions, windows quicpolicy.ReceiveWindows, hasWindows bool) *quic.Config {
	quicConfig := &quic.Config{
		InitialStreamReceiveWindow:     options.StreamReceiveWindow.Value(),
		MaxStreamReceiveWindow:         options.StreamReceiveWindow.Value(),
		InitialConnectionReceiveWindow: options.ConnectionReceiveWindow.Value(),
		MaxConnectionReceiveWindow:     options.ConnectionReceiveWindow.Value(),
		KeepAlivePeriod:                time.Duration(options.KeepAlivePeriod),
		MaxIdleTimeout:                 time.Duration(options.IdleTimeout),
		DisablePathMTUDiscovery:        options.DisablePathMTUDiscovery,
	}
	if options.InitialPacketSize > 0 {
		quicConfig.InitialPacketSize = uint16(options.InitialPacketSize)
	}
	if options.InitialPacketSizeCeiling > 0 {
		quicConfig.InitialPacketSizeCeiling = uint16(options.InitialPacketSizeCeiling)
	}
	if options.MaxConcurrentStreams > 0 {
		quicConfig.MaxIncomingStreams = int64(options.MaxConcurrentStreams)
	}
	if hasWindows {
		windows.ApplyToQUICConfig(quicConfig,
			options.StreamReceiveWindow != nil,
			options.ConnectionReceiveWindow != nil)
	}
	return quicConfig
}

// NewClientCongestionControl resolves `quic_congestion_control` to a sender
// factory for a CLIENT HTTP/3 connection.
//
// Unset and the explicit "default" both select CUBIC, and they select it
// EXPLICITLY. Leaving quic-go's sender in place would mean Reno: this fork's
// quic-go builds its default sender with `use Reno = true`
// (internal/ackhandler/sent_packet_handler.go). An earlier revision of this
// function returned nil for unset and documented the library default as CUBIC,
// which was wrong for the pinned fork. Selecting the sender here is what makes
// "unset" mean the same algorithm as the naive and trusttunnel paths.
//
// It is a separate function from the option parsing so the VALUE VALIDATION can be
// tested without opening a QUIC connection: a test that wanted to check "bogus is
// refused" through a dial would need a live server.
//
// Matching is exact, with no trimming and no case folding: an unrecognised value is
// a configuration error the operator should see, and silently accepting "BBR" or
// " bbr" would make a typo look like it worked.
func NewClientCongestionControl(name string) (func(conn *quic.Conn) congestion.CongestionControl, error) {
	switch name {
	case "", "default", "cubic":
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta1.NewCubicSender(
				congestion_meta1.DefaultClock{},
				conn.InitialPacketSize(),
				false,
			)
		}, nil
	case "bbr":
		// The congestion_meta2 BBR profile, the same implementation the HTTP/3
		// server selects through bbr_profile, so a client and server that both
		// name BBR get the same sender rather than two different BBRs.
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta2.NewBbrSenderWithProfile(conn.InitialPacketSize(), congestion_meta2.ProfileStandard)
		}, nil
	case "reno":
		// congestion_meta1's CubicSender with `reno=true` IS the Reno
		// implementation; there is no separate constructor, and this mirrors how
		// protocol/naive/quic resolves the same option name.
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta1.NewCubicSender(
				congestion_meta1.DefaultClock{},
				conn.InitialPacketSize(),
				true,
			)
		}, nil
	default:
		return nil, E.New("unknown quic congestion control: ", name)
	}
}

// ApplyClientCongestionControl installs the configured congestion control on a
// freshly dialled client QUIC connection.
//
// The resolver now returns a factory for every accepted value, so nil no longer
// occurs in production. The guard stays because this is the function that runs on
// every dial: a future caller passing nil must be a no-op, not a panic.
func ApplyClientCongestionControl(conn *quic.Conn, factory func(conn *quic.Conn) congestion.CongestionControl) {
	if factory == nil {
		return
	}
	conn.SetCongestionControl(factory(conn))
}
