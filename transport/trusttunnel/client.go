package trusttunnel

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"
)

const (
	ProtocolHTTP2 = "h2"
	ProtocolHTTP3 = "h3"
)

const (
	// DefaultStaleWindow is how long a session may stay silent before the next
	// CONNECT on it is treated as a probe, when no idle timeout is set.
	DefaultStaleWindow = 5 * time.Minute

	// staleConnectBudget bounds a CONNECT on a stale session, so that a session
	// whose path died while idle (NAT expiry, sleep) costs seconds, not the
	// caller's whole deadline, before it is rebuilt.
	staleConnectBudget = 3 * time.Second

	// connectEstablishBudget bounds the wait for a CONNECT answer on a session that is NOT known to
	// be stale. Without it, a carrier that still looks alive (QUIC's Context is open) but no longer
	// delivers anything leaves every new CONNECT waiting for as long as the caller's own deadline -
	// or forever when the caller has none.
	//
	// The figure matches the stack's existing request-phase bound (constant.TCPTimeout, 15 s)
	// instead of inventing a shorter one. That keeps a genuinely slow target - one that takes more
	// than the ten seconds an earlier draft used - compatible, while a dead carrier is still bounded
	// at the same scale as every other request timeout in the core. It bounds the ESTABLISHMENT only;
	// an accepted stream is not touched by it.
	connectEstablishBudget = 15 * time.Second

	// sessionCreationBudget bounds one shared session creation from admission to publication, so a
	// dial, TLS handshake or HTTP/2 initialisation that stops making progress cannot hold the
	// single-flight offer (and its admission permit) forever. It covers the HTTP/3 leg's own
	// h3FallbackBudget with room for the HTTP/2 leg behind it.
	sessionCreationBudget = 15 * time.Second

	// healthCheckThrottle is the silence after which a dial sends _check first;
	// it is also the minimum distance between two checks.
	healthCheckThrottle = 30 * time.Second

	// healthCheckTimeout is the response deadline of _check.
	healthCheckTimeout = 7 * time.Second

	// h3FallbackBudget bounds ONE HTTP/3 session attempt when quic_fallback_to_h2 is enabled, so a
	// UDP path that swallows QUIC pays seconds before HTTP/2 starts instead of the QUIC idle
	// timeout. The figure matches staleConnectBudget for the same reason: it covers a working
	// handshake several times over (4-5 round trips at 300-600 ms) while staying far below what a
	// black hole would cost. The caller's own deadline still wins when it is shorter.
	h3FallbackBudget = 3 * time.Second

	// h3FallbackCooldown is how long a failed HTTP/3 attempt keeps NEW sessions off UDP. It is a
	// provisional verdict, not a permanent one: it matches healthCheckThrottle's scale because both
	// answer "how long may silence stand for absence", and it expires by the clock so the next real
	// demand probes HTTP/3 again without any timer or periodic dialer.
	h3FallbackCooldown = 30 * time.Second

	defaultAppName = "unknown"
)

// ErrQUICNotIncluded is returned for HTTP/3 in a build without with_quic.
var ErrQUICNotIncluded = E.New("trusttunnel: HTTP/3 requires the with_quic build tag")

// QUICOptions configures the HTTP/3 transport.
type QUICOptions struct {
	// CongestionControl is "cubic" (default), "bbr" or "new_reno" ("reno" is
	// accepted as an alias). An unset value selects CUBIC explicitly; the
	// algorithm does not follow a library default.
	CongestionControl string
}

type ClientOptions struct {
	Context context.Context
	Logger  logger.ContextLogger
	// Dialer opens the TCP connection for HTTP/2 and the UDP socket for HTTP/3.
	Dialer N.Dialer
	// QUICDialHook, when set, observes every attempt to open the HTTP/3
	// session: the UDP dial, the conn before the handshake, the handshake
	// result. It may ask for another attempt.
	QUICDialHook QUICDialHook
	Server       M.Socksaddr
	// TLSConfig is the client TLS configuration. Its ALPN, when set, must contain
	// the protocol in use; when empty it is set to it. HTTP/3 needs a
	// configuration that yields a standard *tls.Config.
	TLSConfig aTLS.Config
	// Protocol is ProtocolHTTP2 (default) or ProtocolHTTP3.
	Protocol string
	// QUICFallback makes one HTTP/3 session creation fall back to HTTP/2 when the HTTP/3 attempt
	// fails on its transport or exhausts its own bounded budget. It requires ProtocolHTTP3; every
	// CONNECT still runs on the session that was published, so authentication, TLS verification and
	// the target verdict are unchanged by the fallback.
	QUICFallback bool
	QUIC         *QUICOptions
	Username     string
	Password     string
	// AppName is the application string sent in the user agent and in every UDP
	// frame; "unknown" when empty.
	AppName string
	// HealthCheck enables CONNECT _check before a dial on a session that has
	// been silent for longer than 30 s. It is never sent on a timer.
	HealthCheck bool
	// AdmitCreation, when non-nil, bounds one shared session creation. It runs
	// once before the dial and returns the context the dial runs with, plus a
	// finish called with the dial result. The returned context carries the
	// caller's values (including any acquisition marker of a nested seam); a
	// nil hook admits everything and is the path of every process without a
	// creation budget.
	AdmitCreation func(ctx context.Context) (context.Context, func(error), error)
	// IdleTimeout closes the session locally after this long without activity
	// and without open streams; zero keeps it until the server or the network
	// ends it.
	IdleTimeout time.Duration
}

// QUICDialHook observes the attempts to open the HTTP/3 session.
type QUICDialHook interface {
	// Begin starts an attempt; the UDP socket is dialled with the attempt's
	// Context.
	Begin(ctx context.Context) QUICDialAttempt
}

// QUICDialAttempt is one attempt to open the HTTP/3 session.
type QUICDialAttempt interface {
	// Context is the context the UDP dial runs with.
	Context() context.Context
	// Dialed is called with the UDP conn before the QUIC handshake starts.
	Dialed(conn net.Conn)
	// Done is called with the handshake result; redo asks for another attempt
	// right away.
	Done(err error) (redo bool)
}

// Client is a TrustTunnel client: one lazily opened session to the server,
// carrying every CONNECT stream.
type Client struct {
	ctx            context.Context
	logger         logger.ContextLogger
	dialer         N.Dialer
	server         M.Socksaddr
	tlsConfig      aTLS.Config
	protocol       string
	congestion     string
	authorization  string
	appName        string
	userAgent      string
	userAgentUDP   string
	userAgentCheck string
	healthCheck    bool
	idleTimeout    time.Duration
	staleWindow    time.Duration
	quicDialHook   QUICDialHook
	admitCreation  func(ctx context.Context) (context.Context, func(error), error)

	// quicFallback enables the HTTP/3 -> HTTP/2 recovery inside connectSession; tlsConfigH2 is the
	// same TLS configuration with the ALPN of the HTTP/2 leg, because one config cannot legitimately
	// offer the other leg's protocol (and mutating the shared config would race both legs).
	quicFallback bool
	tlsConfigH2  aTLS.Config
	// h3CordonUntil is the provisional HTTP/3 verdict per client (= one node) and per network
	// generation: Reset clears it because the outbound calls Reset on a network change, and a verdict
	// about UDP reachability belongs to the network it was observed on.
	h3CordonUntil atomic.Int64
	// generation counts network changes (Reset). A verdict may only be written or cleared by a
	// creation that belongs to the generation it observed: the check and the write happen under
	// serviceAccess, which is the same lock Reset takes when it bumps this counter.
	generation uint64
	// h3Budget and h3Cooldown are the constants above, as fields so tests do not wait them out.
	h3Budget   time.Duration
	h3Cooldown time.Duration
	// connectBudget and creationBudget are connectEstablishBudget and sessionCreationBudget as
	// fields, for the same reason: a test can shrink them to seconds without changing the product.
	connectBudget  time.Duration
	creationBudget time.Duration
	// nextSessionID names sessions in diagnostics. It is a display identity only.
	nextSessionID atomic.Uint64
	// now is the clock the cooldown reads, replaceable in tests.
	now func() time.Time
	// cordonHook, when non-nil, runs at the start of cordonForGeneration. Tests use it to pause the
	// old failure between its ctx.Err() check and the generation check; production leaves it nil.
	cordonHook func()
	// trialRefuseHook, when non-nil, runs at the start of refuseTrial before it takes access. Tests
	// use it to interleave Reset and a new-generation session between a refusal result and its
	// cleanup; production leaves it nil.
	trialRefuseHook func()
	// connectH3 and connectH2 are the two legs of one creation; tests replace them to hold an attempt
	// open or fail it without a handshake. Production always points them at connectQUIC/connectHTTP2.
	connectH3 func(ctx context.Context) (sessionConn, error)
	connectH2 func(ctx context.Context) (sessionConn, error)

	access  sync.Mutex
	session *clientSession
	// pending is the shared session creation in flight, or nil. It is set and
	// cleared under access; the offer goroutine owns the result and publishes it
	// under the same lock, so the client is the one that accepts a late success
	// or closes it exactly once.
	pending *clientOffer
	// trial is the one established HTTP/3 recovery candidate that has not yet carried a real
	// CONNECT. A completed QUIC handshake and the peer's HTTP/3 SETTINGS are preconditions, not
	// proof that the candidate can replace the healthy fallback HTTP/2 session: c.session stays
	// the carrier and keeps serving new demands until a CONNECT on this candidate is answered
	// (promoteTrial). At most one candidate exists; its failure is returned/closed without
	// touching the healthy HTTP/2 session.
	trial  *clientTrial
	closed bool
	// dialSession is the constructor a pending offer runs. NewClient points it
	// at connectSession; tests replace it to hold a dial open and decide its
	// result without a real handshake. Production never reads it from outside
	// this package.
	dialSession func(ctx context.Context) (sessionConn, error)
	// residency is the session-identity ledger (audit Q15). See residency.go.
	residency clientResidency
}

// clientOffer is one shared session creation in flight. Every demand that
// arrives while it runs waits on the same result instead of dialing a second
// session; each waiter keeps its own cancellation, so a short deadline stops
// this caller's wait without cancelling a dial that other callers (or a later
// request) can still use.
type clientOffer struct {
	done      chan struct{}
	session   *clientSession
	err       error
	discarded bool
	cause     error
	cancel    func(error)
	trace     *ClientTrace
	traceCtx  context.Context
	// previous is the healthy HTTP/2 session an HTTP/3 verification candidate is keeping. It stays
	// the client's session while the candidate runs and keeps serving; the candidate is installed
	// only as an unverified trial, and only a real answered CONNECT promotes it and retires this
	// session (promoteTrial). A failed candidate leaves the fallback carrier untouched. Nil for
	// every ordinary creation.
	previous *clientSession
	// waiters counts the demands currently waiting on this creation. The count is maintained under
	// the client lock that publishes/clears `pending`, so "the last waiter left" and "a new demand
	// joined" cannot both win: see abandonOffer.
	waiters atomic.Int32
}

// clientTrial is the single unverified HTTP/3 recovery candidate. session is a real established
// session (QUIC handshake + HTTP/3 SETTINGS) that is NOT the carrier yet; previous is the healthy
// fallback HTTP/2 session it is competing with. claimed is guarded by Client.access and says one
// demand is currently proving the candidate with a real CONNECT; other demands keep riding
// previous meanwhile.
type clientTrial struct {
	session  *clientSession
	previous *clientSession
	claimed  bool
}

// wait waits for the shared result or for THIS waiter's own cancellation. Both
// can be ready at once; either answer is truthful - a caller that cancelled
// while the offer succeeded has no claim on the session, and the client keeps it.
func (o *clientOffer) wait(ctx context.Context) (*clientSession, error) {
	select {
	case <-o.done:
		return o.session, o.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func NewClient(options ClientOptions) (*Client, error) {
	if options.Dialer == nil {
		return nil, E.New("trusttunnel: missing dialer")
	}
	if !options.Server.IsValid() {
		return nil, E.New("trusttunnel: missing server address")
	}
	if options.TLSConfig == nil {
		return nil, E.New("trusttunnel: TLS is required")
	}
	if options.Username == "" {
		return nil, E.New("trusttunnel: missing username")
	}
	appName := options.AppName
	if appName == "" {
		appName = defaultAppName
	}
	if len(appName) > MaxAppNameSize {
		return nil, E.New("trusttunnel: application name longer than ", MaxAppNameSize, " bytes")
	}
	protocol := options.Protocol
	if protocol == "" {
		protocol = ProtocolHTTP2
	}
	var congestion string
	switch protocol {
	case ProtocolHTTP2:
	case ProtocolHTTP3:
		if !quicIncluded {
			return nil, ErrQUICNotIncluded
		}
		if options.QUIC != nil {
			congestion = options.QUIC.CongestionControl
		}
		err := validateCongestionControl(congestion)
		if err != nil {
			return nil, err
		}
	default:
		return nil, E.New("trusttunnel: unknown protocol: ", protocol)
	}
	if options.QUICFallback && protocol != ProtocolHTTP3 {
		return nil, E.New("trusttunnel: quic_fallback_to_h2 requires the HTTP/3 protocol")
	}
	tlsConfig := options.TLSConfig.Clone()
	if nextProtos := tlsConfig.NextProtos(); len(nextProtos) == 0 {
		if options.QUICFallback {
			tlsConfig.SetNextProtos([]string{ProtocolHTTP3, ProtocolHTTP2})
		} else {
			tlsConfig.SetNextProtos([]string{protocol})
		}
	} else if !common.Contains(nextProtos, protocol) {
		return nil, E.New("trusttunnel: TLS ALPN must contain ", protocol)
	}
	var tlsConfigH2 aTLS.Config
	if options.QUICFallback {
		// The HTTP/2 leg is a real HTTP/2 connection: it must offer h2 and nothing else. Sharing the
		// HTTP/3 leg's config would offer h3 as well (the server may pick it and the ALPN check below
		// would fail), and mutating it per attempt would race the two legs.
		if nextProtos := tlsConfig.NextProtos(); !common.Contains(nextProtos, ProtocolHTTP2) {
			return nil, E.New("trusttunnel: TLS ALPN must contain ", ProtocolHTTP2, " for quic_fallback_to_h2")
		}
		tlsConfigH2 = tlsConfig.Clone()
		tlsConfigH2.SetNextProtos([]string{ProtocolHTTP2})
	}
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	contextLogger := options.Logger
	if contextLogger == nil {
		contextLogger = logger.NOP()
	}
	staleWindow := options.IdleTimeout
	if staleWindow <= 0 {
		staleWindow = DefaultStaleWindow
	}
	client := &Client{
		ctx:            ctx,
		logger:         contextLogger,
		dialer:         options.Dialer,
		quicDialHook:   options.QUICDialHook,
		server:         options.Server,
		tlsConfig:      tlsConfig,
		protocol:       protocol,
		congestion:     congestion,
		authorization:  BasicAuthorization(options.Username, options.Password),
		appName:        appName,
		userAgent:      UserAgent(appName),
		userAgentUDP:   UserAgentUDP(),
		userAgentCheck: UserAgentCheck(),
		healthCheck:    options.HealthCheck,
		idleTimeout:    max(options.IdleTimeout, 0),
		staleWindow:    staleWindow,
		admitCreation:  options.AdmitCreation,
		quicFallback:   options.QUICFallback,
		tlsConfigH2:    tlsConfigH2,
		h3Budget:       h3FallbackBudget,
		h3Cooldown:     h3FallbackCooldown,
		connectBudget:  connectEstablishBudget,
		creationBudget: sessionCreationBudget,
		now:            time.Now,
	}
	client.dialSession = client.connectSession
	client.connectH3 = client.connectQUIC
	client.connectH2 = client.connectHTTP2
	return client, nil
}

// connectSession opens one session: the configured protocol, or - with quic_fallback_to_h2 - a
// bounded HTTP/3 attempt followed by an HTTP/2 session when that attempt is genuinely unusable.
//
// # Why this boundary
//
// The session creation is the only place where a fallback cannot repeat business work: nothing has
// been sent to the target yet, so choosing another transport here can never produce a second CONNECT
// to the same destination. Authentication, TLS verification and the server's answer to CONNECT stay
// where they were, on whichever session was published; a fallback therefore cannot turn "the server
// refused me" into "UDP is blocked".
//
// # What a failure means here
//
// Every error from the HTTP/3 leg at this point is a transport-level establishment failure - the UDP
// dial, the QUIC handshake, the negotiated ALPN - because no HTTP request exists yet. Those are the
// only errors this fallback acts on. A creation whose own context ended is not a statement about the
// node at all, so it neither falls back nor arms the cooldown.
func (c *Client) connectSession(ctx context.Context) (sessionConn, error) {
	if !c.quicFallback || c.protocol != ProtocolHTTP3 {
		if c.protocol == ProtocolHTTP3 {
			return c.connectH3(ctx)
		}
		return c.connectH2(ctx)
	}
	// The verdict this creation may write or clear belongs to the network it observes. Reset bumps the
	// generation under serviceAccess; the helpers below re-check it under the same lock, so a failure
	// that was already past its ctx.Err() check when the network changed cannot re-arm the verdict the
	// new generation cleared.
	generation := c.currentGeneration()
	if c.h3Cordoned() {
		c.logger.DebugContext(c.ctx, "trusttunnel: HTTP/3 is cordoned for ", c.server, " after a failed attempt, opening HTTP/2")
		return c.connectFallbackHTTP2(ctx)
	}
	attemptCtx, cancel := c.h3AttemptContext(ctx)
	if attemptCtx == nil {
		// The caller's deadline has already passed; there is no attempt to make and nothing to learn.
		return nil, ctx.Err()
	}
	conn, err := c.connectH3(attemptCtx)
	cancel()
	if err == nil {
		if ctx.Err() != nil {
			// The creation was aborted while the attempt was in flight (Close, or the Reset a network
			// change performs). The connection belongs to the old generation: it is closed here rather
			// than published, and it must NOT clear a verdict the new generation owns - a late success
			// from the old network is not evidence about the new one.
			conn.close()
			return nil, ctx.Err()
		}
		if c.h3Cordoned() {
			// A runtime verdict was armed WHILE this attempt was in flight. A completed handshake is
			// not proof that the carrier now answers CONNECTs (the failure that armed the verdict may
			// be response-header starvation, which handshakes fine). Leave the verdict armed; the
			// published session is retired by the post-creation guard and this demand goes to
			// HTTP/2. A later attempt that starts with the verdict expired may clear it.
			c.logger.DebugContext(c.ctx, "trusttunnel: HTTP/3 attempt to ", c.server,
				" completed after the HTTP/2 verdict was armed; keeping the verdict")
		} else {
			c.clearCordonForGeneration(generation)
		}
		return conn, nil
	}
	if ctx.Err() != nil {
		return nil, err
	}
	if errors.Is(err, boxTLS.ErrECHOverQUIC) {
		// A configuration-level refusal, not a network one: HTTP/2 presents the same ClientHello
		// over TLS and can carry ECH, so fall back there. The verdict is not armed (cordon) because
		// it says nothing about the node's UDP path, and the HTTP/2 session is not marked as a
		// fallback because every future HTTP/3 attempt would be refused identically.
		c.logger.WarnContext(c.ctx, "trusttunnel: ECH is configured and cannot be carried over HTTP/3 to ", c.server,
			"; using HTTP/2, which supports it")
		fallbackConn, fallbackErr := c.connectH2(ctx)
		if fallbackErr != nil {
			// Keep both reasons: the ECH refusal explains why HTTP/2 was tried, and the HTTP/2 error
			// is what the caller's session actually failed with. The fallback leg owns the chain -
			// see fallbackFailure.
			return nil, fallbackFailure(err, fallbackErr)
		}
		// Labelled, not marked: this session runs on HTTP/2, but it must NOT become eligible for a
		// later HTTP/3 verification candidate (an ECH refusal says nothing about the UDP path).
		return echHTTP2Session{conn: fallbackConn}, nil
	}
	if !fallbackEligible(err) {
		return nil, err
	}
	// keeping reports whether this creation is the HTTP/3 verification candidate that keeps a healthy
	// HTTP/2 session. It decides the log line and the fallback below; the session itself is retired
	// only if a real CONNECT on this candidate is answered.
	keeping := c.keptHTTP2Session() != nil
	if c.cordonForGeneration(generation) {
		// The first failure inside a cooldown window is a statement about the node and the network, not
		// a transient blip: it is worth a warn so a deterministic ALPN or UDP-path failure is visible at
		// the default log level. Repeats stay at debug so a flapping path cannot flood the log.
		if keeping {
			c.logger.WarnContext(c.ctx, "trusttunnel: HTTP/3 attempt to ", c.server, " failed (", err,
				"); keeping the existing HTTP/2 session and using HTTP/2 for the next ", c.h3Cooldown)
		} else {
			c.logger.WarnContext(c.ctx, "trusttunnel: HTTP/3 attempt to ", c.server, " failed (", err,
				"); using HTTP/2 for the next ", c.h3Cooldown, " (further failures are logged at debug)")
		}
	} else if keeping {
		c.logger.DebugContext(c.ctx, "trusttunnel: HTTP/3 attempt to ", c.server, " failed (", err,
			"), keeping the existing HTTP/2 session")
	} else {
		c.logger.DebugContext(c.ctx, "trusttunnel: HTTP/3 attempt to ", c.server, " failed (", err, "), opening HTTP/2 for this session")
	}
	fallbackConn, fallbackErr := c.connectFallbackHTTP2(ctx)
	if fallbackErr != nil {
		if errors.Is(fallbackErr, errKeepHTTP2Session) {
			return nil, fallbackErr
		}
		// Keep both reasons: the HTTP/3 failure explains why HTTP/2 was tried, and the HTTP/2 error is
		// what the caller's session actually failed with - as the CHAIN, so the failure facts and the
		// errno table read the leg the flow would have been carried on. See fallbackFailure.
		return nil, fallbackFailure(err, fallbackErr)
	}
	return fallbackConn, nil
}

// fallbackFailure reports "the HTTP/3 attempt failed AND the HTTP/2 fallback after it failed",
// keeping both reasons while letting only the HTTP/2 leg own the error chain.
//
// # Why this is not E.Errors any more
//
// E.Errors builds a multi-error, and adapter.FailureFactsOf / errors.Is walk its branches in order:
// the HTTP/3 branch first. That order is what made a single-sided UDP failure able to speak for the
// node. Two readers were exposed:
//
//	FailureFactsOf     a fact attached to the HTTP/3 leg (Path, from a refused UDP endpoint) would be
//	                   found before the HTTP/2 leg's real answer - a Target warning or a refused
//	                   credential - and PenalizeMemberGlobally would demote the member for it.
//	dialer.ErroredWith the raw UDP errno (ECONNREFUSED from the connected UDP socket) would be found
//	                   by the group's errno table even when the HTTP/2 leg proved something else, or
//	                   proved nothing and the table fell through to it.
//
// The HTTP/3 leg of a fallback is the transport that is EXPECTED to fail without the member being
// broken - that is why the fallback exists - so it may contribute its reason but not its verdict.
// This is the same rule protocol/naive applies by structure in naiveH3FallbackFailure, and it keeps
// the message in the order the attempt happened: HTTP/3 first, then the leg that decided the flow.
func fallbackFailure(h3Err error, fallbackErr error) error {
	if fallbackErr == nil {
		return nil
	}
	if h3Err == nil {
		return fallbackErr
	}
	return E.Cause(fallbackErr, "trusttunnel: the HTTP/3 attempt failed (", h3Err, "), and the HTTP/2 fallback after it")
}

// echHTTP2Session marks an HTTP/2 session opened by the ECH branch.
//
// The carrier and the fallback marker answer different questions. The marker says "a later
// HTTP/3 verification candidate may open on this session"; the ECH branch must not claim that,
// because an ECH configuration-level refusal says nothing about the node's UDP path. The
// carrier says what the session actually runs on, and this session runs on HTTP/2 - deriving it
// from the marker alone reported a live HTTP/2 session as h3.
type echHTTP2Session struct {
	conn sessionConn
}

func (s echHTTP2Session) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	return s.conn.roundTrip(ctx, authority, header, withBody)
}

func (s echHTTP2Session) alive() bool  { return s.conn.alive() }
func (s echHTTP2Session) close() error { return s.conn.close() }
func (s echHTTP2Session) gracefullyClosing() bool {
	return gracefullyClosingSession(s.conn)
}

// carrierOfConn is the one place a session's carrier is decided.
func (c *Client) carrierOfConn(conn sessionConn) string {
	if usedFallback(conn) {
		return ProtocolHTTP2
	}
	if labelled, ok := conn.(echHTTP2Session); ok {
		_ = labelled
		return ProtocolHTTP2
	}
	return c.protocol
}

// connectFallbackHTTP2 opens the HTTP/2 leg of a fallback and marks it. The marker is what lets a
// later demand open a verification candidate on a session the fallback produced, whether that session
// was opened by the attempt that failed or by a later one that skipped HTTP/3 because of the cooldown.
//
// A healthy HTTP/2 session the client still holds means this creation IS the verification candidate:
// its failure is the candidate's answer, not a reason to pay for a second HTTP/2 session, so it is
// reported as errKeepHTTP2Session and the candidate's waiter continues on the kept session.
func (c *Client) connectFallbackHTTP2(ctx context.Context) (sessionConn, error) {
	if c.keptHTTP2Session() != nil {
		return nil, errKeepHTTP2Session
	}
	conn, err := c.connectH2(ctx)
	if err != nil {
		return nil, err
	}
	return fallbackHTTP2Session{conn: conn}, nil
}

// errKeepHTTP2Session reports a failed HTTP/3 verification candidate whose HTTP/2 session was kept.
// It is not a caller-visible failure: getSession hands the kept session to the demand that opened the
// candidate, and any other waiter re-examines the client (the candidate armed the cooldown).
var errKeepHTTP2Session = E.New("trusttunnel: HTTP/3 verification candidate failed, keeping the HTTP/2 session")

// h3AttemptContext bounds one HTTP/3 attempt. The budget is this client's own cap and the caller's
// remaining time is used when it is shorter - never extended, so a short caller deadline stays short.
// A nil context means the caller's deadline had already passed.
func (c *Client) h3AttemptContext(ctx context.Context) (context.Context, context.CancelFunc) {
	budget := c.h3Budget
	if budget <= 0 {
		budget = h3FallbackBudget
	}
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, nil
		}
		budget = min(budget, remaining)
	}
	return context.WithTimeout(ctx, budget)
}

// fallbackEligible reports whether a failed HTTP/3 attempt is evidence that this node's UDP path is
// unusable right now.
//
// Eligible: the UDP dial, the QUIC handshake, a transport reset, the attempt's own budget expiring
// while the creation is alive, a negotiated ALPN that is not h3 (a server that answers h2 on the
// same endpoint is exactly the case the fallback exists for), and - on the QUIC path - a
// CONNECTION_CLOSE in the CRYPTO_ERROR range whose alert code is not an identity verdict.
// handshake_failure, protocol_version, no_application_protocol and the extension alerts can all be
// specific to this handshake or to HTTP/3, and HTTP/2 may well succeed; quicTLSLayerError in
// errors.go is what draws that line, and client_fallback_quic_test.go pins it.
//
// Not eligible: a cancelled attempt, a build without HTTP/3, an authentication refusal, the
// certificate/name alerts (bad_certificate, unknown_ca, expired/revoked certificate,
// unrecognized_name and their relatives), and EVERY standard-library tls.AlertError. Those last two
// are statements about the peer's identity or about this handshake. The HTTP/2 leg presents the same
// certificate to the same name over the same TLS stack, so retrying there repeats the refusal;
// remembering one as "HTTP/3 is down" would keep a node off UDP for a reason HTTP/2 does not share.
//
// The tls.AlertError branch is deliberately the whole type, not a code filter: a REMOTE alert never
// arrives here as tls.AlertError - the QUIC stack reports it as a CRYPTO_ERROR code and
// quicTLSLayerError classifies it, including the non-identity ones that stay eligible. A
// tls.AlertError at this point was produced by this process's own TLS stack, and the h2 leg runs the
// same one. TestFallbackEligibilityTreatsEveryAlertAsARefusal pins that reading for every code.
func fallbackEligible(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, ErrQUICNotIncluded) {
		return false
	}
	// A certificate/name verdict: the HTTP/2 leg presents the same certificate to the same name
	// over the same TLS stack, so retrying there repeats the refusal. isPeerIdentityVerdict is the
	// one definition of that verdict - dialFailureFacts uses the same one to attribute it to the
	// endpoint - so the two cannot drift apart.
	if isPeerIdentityVerdict(err) {
		return false
	}
	var alertError tls.AlertError
	if errors.As(err, &alertError) {
		return false
	}
	// An authentication refusal: not evidence about the UDP path, and retrying it over TCP repeats
	// the refusal.
	if quicAuthenticationError != nil && quicAuthenticationError(err) {
		return false
	}
	return true
}

// clock is the client's time source: the cooldown is the only thing that reads it, and tests replace
// it so a cooldown can expire without waiting.
func (c *Client) clock() time.Time {
	if c.now == nil {
		return time.Now()
	}
	return c.now()
}

// h3Cordoned reports whether the provisional HTTP/3 verdict is still open.
func (c *Client) h3Cordoned() bool {
	until := c.h3CordonUntil.Load()
	if until == 0 {
		return false
	}
	return c.clock().Before(time.Unix(0, until))
}

// currentGeneration reads the network generation this client is on. A creation captures it before it
// attempts HTTP/3, so its verdict can be tied to the network it observed.
func (c *Client) currentGeneration() uint64 {
	c.access.Lock()
	defer c.access.Unlock()
	return c.generation
}

// cordonForGeneration arms the provisional verdict for h3Cooldown, but only while the creating
// request still belongs to the current network generation.
//
// It reports whether this call armed a NEW window. A failure that repeats while the window is already
// open is not new evidence about the node, so the caller logs the first one at warn and the repeats at
// debug. The window is still extended on every failure, exactly as before; only the return value is
// new.
//
// # Why the clock is read outside the lock and the check inside it
//
// The verdict is a statement about the network, and Reset replaces the network. Checking
// `ctx.Err()` and then storing the atomic is two steps with a window between them: a Reset that lands
// in that window used to leave the new network carrying the old network's verdict. The generation
// check and the store therefore happen under `serviceAccess`, the same lock Reset holds when it bumps
// the generation, so the two operations cannot interleave. The clock read stays outside the lock
// because it is the caller's seam, not state this client owns.
func (c *Client) cordonForGeneration(generation uint64) (armed bool) {
	if c.cordonHook != nil {
		c.cordonHook()
	}
	now := c.clock()
	until := now.Add(c.h3Cooldown).UnixNano()
	c.access.Lock()
	defer c.access.Unlock()
	if c.generation != generation {
		return false
	}
	if existing := c.h3CordonUntil.Load(); existing == 0 || !now.Before(time.Unix(0, existing)) {
		armed = true
	}
	c.h3CordonUntil.Store(until)
	return armed
}

// cordonNow arms the HTTP/3 verdict for the network generation the client is on NOW. It is the
// runtime-failure entry point: a session that answered while it was built and then stopped carrying
// new CONNECTs is evidence about the current network, not about the one the session was created on.
// The generation check inside cordonForGeneration still refuses a verdict that races a Reset.
func (c *Client) cordonNow(reason string) {
	c.cordonGeneration(c.currentGeneration(), reason)
}

// cordonGeneration arms the verdict for a specific generation. The generation check inside
// cordonForGeneration is what makes this safe against a Reset that lands between the caller's
// comparison and this call: a verdict for a generation that is no longer current is refused.
func (c *Client) cordonGeneration(generation uint64, reason string) {
	if c.cordonForGeneration(generation) {
		c.logger.WarnContext(c.ctx, "trusttunnel: HTTP/3 session to ", c.server,
			" stopped carrying new CONNECTs (", reason, "); using HTTP/2 for the next ", c.h3Cooldown)
		return
	}
	c.logger.DebugContext(c.ctx, "trusttunnel: HTTP/3 carrier is still suspect to ", c.server,
		" (", reason, ")")
}

// testHookAfterPendingSessionWait runs after a waiter has received the shared creation's session
// and before rejectPublishedSession judges it. Tests use it to advance the client generation in that
// exact window; production leaves it nil.
var testHookAfterPendingSessionWait func(*clientSession)

// testHookSessionHandedOff runs after getSession has handed a session to its caller and dropped the
// client lock, and before that caller sends its CONNECT. It is exactly the window a trim or a reuse
// boundary used to win: tests run CloseIdleConnections or RetireSuspect there. Production leaves it
// nil.
var testHookSessionHandedOff func(*clientSession)

// callSessionHandedOffHook is the nil-checked call site of testHookSessionHandedOff.
func callSessionHandedOffHook(session *clientSession) {
	if testHookSessionHandedOff != nil {
		testHookSessionHandedOff(session)
	}
}

// rejectPublishedSession reports whether a session that just came out of a shared creation must not
// be handed to the waiting demand. A creation can publish after another demand armed the HTTP/2
// verdict; a waiter that joined before the verdict would otherwise receive that HTTP/3 session
// directly, bypassing the reuse guard in the normal path. The session is retired (its streams, if
// any, finish) and the demand creates under the verdict instead.
func (c *Client) rejectPublishedSession(session *clientSession) bool {
	if session.generation != c.currentGeneration() {
		// The share was created for a generation Reset has since left. Its connection belongs to the
		// old network (or to a period before the transition); handing it to this demand would make the
		// new generation borrow it, and the listener's reset would have already missed it.
		c.retireSession(session, "session published for a previous generation")
		return true
	}
	if !session.conn.alive() {
		c.teardown(session)
		return true
	}
	if c.quicFallback && session.carrier == ProtocolHTTP3 && c.h3Cordoned() {
		c.retireSession(session, "HTTP/3 session published while the HTTP/2 verdict was open")
		return true
	}
	return false
}

// cordonSessionFailure arms the HTTP/3 verdict for a failure observed on session, but only if that
// session belongs to the CURRENT network generation. A session from the previous network can still
// be draining (or a late request can still fail on it) after Reset; that failure says nothing about
// the new network and must not keep its HTTP/3 off for 30 seconds.
func (c *Client) cordonSessionFailure(session *clientSession, reason string) {
	if !c.quicFallback || session.carrier != ProtocolHTTP3 {
		return
	}
	current := c.currentGeneration()
	if session.generation != current {
		c.logger.DebugContext(c.ctx, "trusttunnel: ignoring HTTP/3 failure from session ", session.id,
			" of generation ", session.generation, " on generation ", current, " (", reason, ")")
		return
	}
	// Pass the SESSION's generation, not a re-read of the client's: cordonForGeneration refuses the
	// write if Reset moved the client on between the comparison above and this call.
	c.cordonGeneration(session.generation, reason)
}

// clearCordonForGeneration drops the verdict, but only for the generation that proved HTTP/3 works:
// a late success from the old network must not erase the new network's verdict either.
func (c *Client) clearCordonForGeneration(generation uint64) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.generation != generation {
		return
	}
	c.h3CordonUntil.Store(0)
}

// clearCordonLocked clears the verdict; the caller holds serviceAccess.
func (c *Client) clearCordonLocked() {
	c.h3CordonUntil.Store(0)
}

// recoverableFallbackSession reports whether a live session should open the demand's HTTP/3
// verification candidate: the session came from the fallback, its carrier is healthy, and the
// cooldown has expired. Retiring is NOT part of this decision: the session keeps serving while the
// candidate runs, and a failed candidate hands it back to its demand. Only a candidate that carries
// an answered CONNECT is promoted and retires this session (promoteTrial), which is the same
// boundary RetireSuspect uses: no new stream attaches and the streams already on it finish.
func (c *Client) recoverableFallbackSession(session *clientSession) bool {
	return c.quicFallback && session.fallbackH2 && !c.h3Cordoned()
}

// keptHTTP2Session returns the healthy HTTP/2 session the fallback produced, if the client still
// holds one. It is what a failed HTTP/3 verification candidate must keep instead of paying for a
// second HTTP/2 session; it is nil in every other state, so every ordinary creation dials normally.
func (c *Client) keptHTTP2Session() *clientSession {
	c.access.Lock()
	defer c.access.Unlock()
	session := c.session
	if session == nil || !session.fallbackH2 || session.retiring.Load() || !session.conn.alive() {
		return nil
	}
	return session
}

// handOffKeptHTTP2 hands a demand the HTTP/2 session a failed HTTP/3 verification candidate kept. The
// session is still the client's current one and was never retired, so this is the ordinary reuse
// hand-off: mark it used and reserve the caller's stream slot under the lock. It reports false when
// the session is no longer the client's to lend (a trim, Reset, a teardown or a reuse boundary won the
// race), and the caller must then create normally.
func (c *Client) handOffKeptHTTP2(ctx context.Context, trace *ClientTrace) (*clientSession, bool) {
	c.access.Lock()
	session := c.session
	if session == nil || !session.fallbackH2 || session.retiring.Load() || !session.conn.alive() {
		c.access.Unlock()
		return nil, false
	}
	session.markActivity()
	session.streams.Add(1)
	c.access.Unlock()
	trace.sessionReused(ctx, session.carrier, c.server, session.opened)
	callSessionHandedOffHook(session)
	return session, true
}

// claimPublishedTrial turns an established recovery candidate into the reservation of this demand:
// it marks the candidate claimed (one demand at a time proves it) and reserves the caller's stream
// slot. It reports false when another demand already claimed the candidate, or when the candidate
// stopped being usable (dead, old generation, or the HTTP/3 verdict was armed): every caller then
// re-reads the client, which either reuses the healthy HTTP/2 carrier or discards the candidate.
func (c *Client) claimPublishedTrial(session *clientSession) (*clientTrial, bool) {
	c.access.Lock()
	defer c.access.Unlock()
	trial := c.trial
	if trial == nil || trial.session != session || trial.claimed ||
		session.generation != c.generation || !session.conn.alive() || c.h3Cordoned() {
		return nil, false
	}
	trial.claimed = true
	session.markActivity()
	session.streams.Add(1)
	return trial, true
}

// sessionIsTrialCandidate reports whether session is the client's current unverified recovery
// candidate. A waiter that wakes on the candidate but cannot claim it (another demand is already
// proving it, or it was rejected) re-examines the client instead of treating it as a carrier.
func (c *Client) sessionIsTrialCandidate(session *clientSession) bool {
	c.access.Lock()
	defer c.access.Unlock()
	return c.trial != nil && c.trial.session == session
}

// trialIs reports whether trial is still the client's unverified recovery candidate. It is false
// once the candidate was promoted, adopted after the old carrier died, or discarded.
func (c *Client) trialIs(trial *clientTrial) bool {
	c.access.Lock()
	defer c.access.Unlock()
	return c.trial == trial
}

// sessionIs reports whether session is the client's current carrier.
func (c *Client) sessionIs(session *clientSession) bool {
	c.access.Lock()
	defer c.access.Unlock()
	return c.session == session
}

// unclaimTrial releases a claim without discarding the candidate: an outcome that says nothing
// about the carrier (caller cancellation, a stream-level failure, a refused-before-processing
// CONNECT) keeps the one established candidate for a later demand instead of paying for another
// handshake.
func (c *Client) unclaimTrial(trial *clientTrial) {
	c.access.Lock()
	if c.trial == trial {
		trial.claimed = false
	}
	c.access.Unlock()
}

// discardTrial retires a candidate that failed at the carrier boundary. The healthy fallback
// HTTP/2 session is untouched: it never stops taking new streams for a candidate that has not
// carried a CONNECT. If the fallback HTTP/2 died meanwhile and the candidate was adopted as the
// current carrier, the same failure retires that session from reuse instead. The candidate is
// closed exactly once (clientSession.close is once-guarded).
func (c *Client) discardTrial(trial *clientTrial, session *clientSession, reason string) {
	c.access.Lock()
	if c.trial == trial {
		c.trial = nil
		trial.claimed = false
	}
	// The fallback HTTP/2 may have died while the candidate was claimed; getSession then adopted
	// the candidate as the current carrier. A carrier failure observed by the claimed CONNECT is
	// still that session's failure, so retire it from reuse (its other streams, if any, drain).
	if c.session == session && c.detachLocked(session) {
		c.access.Unlock()
		c.logger.DebugContext(c.ctx, "trusttunnel: retiring ", session.carrier, " session ", session.id,
			" to ", c.server, " after its candidate CONNECT failed (", reason, ")")
		session.drainIfUnused()
		return
	}
	c.access.Unlock()
	c.logger.DebugContext(c.ctx, "trusttunnel: discarding ", session.carrier, " recovery candidate ",
		session.id, " to ", c.server, " (", reason, ")")
	session.close()
}

// refuseTrial applies the protocol's authentication-refusal semantics to a candidate: the
// credentials were refused, so the candidate and the fallback session it was keeping are dropped.
// It is not a carrier verdict: no HTTP/3 cooldown is armed. Ownership is checked under access: a
// Reset may have replaced the old carrier with a new-generation session while a refusal was in
// flight, and that unrelated session must never be cleared or closed by this old receipt.
func (c *Client) refuseTrial(trial *clientTrial, session *clientSession) {
	if c.trialRefuseHook != nil {
		c.trialRefuseHook()
	}
	c.access.Lock()
	if c.trial == trial {
		c.trial = nil
		trial.claimed = false
	}
	var carriers []*clientSession
	if previous := c.session; previous != nil && (previous == trial.previous || previous == session) {
		c.session = nil
		carriers = append(carriers, previous)
	}
	c.access.Unlock()
	session.close()
	for _, carrier := range carriers {
		if carrier != session {
			carrier.close()
		}
	}
}

// promoteTrial makes a recovery candidate the carrier after it actually carried a CONNECT (or an
// answered _check). The healthy fallback HTTP/2 session it kept is detached at this point, not
// earlier: its existing streams keep their owner and it closes when the last one returns.
func (c *Client) promoteTrial(trial *clientTrial, session *clientSession) {
	var retired *clientSession
	promoted := false
	c.access.Lock()
	if c.trial == trial && trial.session == session && c.generation == session.generation &&
		session.conn.alive() {
		c.trial = nil
		if previous := trial.previous; previous != nil && c.session == previous {
			if c.detachLocked(previous) {
				retired = previous
			}
		}
		c.session = session
		promoted = true
	}
	c.access.Unlock()
	if retired != nil {
		c.logger.DebugContext(c.ctx, "trusttunnel: retiring HTTP/2 session ", retired.id,
			" to ", c.server, " after the HTTP/3 recovery candidate carried a CONNECT (streams=",
			retired.streams.Load(), ")")
		retired.drainIfUnused()
	}
	if promoted {
		c.logger.DebugContext(c.ctx, "trusttunnel: ", session.carrier, " session to ", c.server,
			" opened (id ", session.id, ", generation ", session.generation,
			", after its recovery CONNECT was answered)")
		c.watchIdle(session)
	}
}

// finishCheckTrial classifies an explicit _check probe on the recovery candidate. A successful
// _check is a real protocol answer and promotes the candidate; an authentication/status refusal
// keeps its existing session-dropping meaning; any other probe failure discards only the candidate
// (check itself armed the HTTP/3 cooldown) and the healthy HTTP/2 carrier keeps serving.
func (c *Client) finishCheckTrial(ctx context.Context, trial *clientTrial, session *clientSession, err error) {
	if err == nil {
		c.promoteTrial(trial, session)
		return
	}
	if ctx.Err() != nil {
		c.unclaimTrial(trial)
		return
	}
	if !c.trialIs(trial) {
		// The candidate was adopted as the carrier while the probe ran; check applied the ordinary
		// session-failure rules already.
		return
	}
	var statusError *StatusError
	if IsAuthenticationRequired(err) || (errors.As(err, &statusError) && statusError.refusesSession()) {
		// A credential/session refusal keeps its existing meaning: drop the candidate and the
		// fallback session it was keeping. Any other non-200 status (e.g. a bare 503) is not an
		// authentication verdict and must not close the healthy HTTP/2 carrier.
		c.refuseTrial(trial, session)
		return
	}
	c.discardTrial(trial, session, "health check failed")
}

// detachLocked removes session from reuse and counts the retirement. The caller holds access; it is
// the one place that writes c.session = nil for a retirement, so the ledger cannot be counted twice.
func (c *Client) detachLocked(session *clientSession) bool {
	if c.session != session {
		return false
	}
	c.session = nil
	session.retiring.Store(true)
	c.residency.noteRetired()
	return true
}

// retireSession removes a session from reuse without closing the streams it already carries. It is
// the local-recovery boundary: a session that is confirmed unusable stops taking new work, an
// established flow that is still healthy is not cut, and the session closes itself when the last
// stream returns. It reports whether THIS call detached the session (a second caller racing the same
// failure gets false and must not count the retirement twice).
func (c *Client) retireSession(session *clientSession, reason string) bool {
	c.access.Lock()
	detached := c.detachLocked(session)
	c.access.Unlock()
	if !detached {
		return false
	}
	c.logger.DebugContext(c.ctx, "trusttunnel: retiring ", session.carrier, " session ", session.id,
		" to ", c.server, " (", reason, ", streams=", session.streams.Load(), ")")
	session.drainIfUnused()
	return true
}

// retireOnFailure is the error boundary for an established session: a failure that is not a caller
// cancellation must stop the session from taking new CONNECTs. A session whose transport is already
// closed is closed here (nothing can be carried on it); one that still reports itself alive is
// RETIRED, so a stream-level failure cannot cut the other streams sharing the carrier. Local context
// cancellation and an authentication refusal keep their existing meanings and are decided by the
// caller.
func (c *Client) retireOnFailure(session *clientSession, reason string) {
	if !session.conn.alive() && !gracefullyClosingSession(session.conn) {
		c.teardown(session)
		return
	}
	c.retireSession(session, reason)
}

// gracefullyClosingSession reports whether conn has stopped accepting new streams but can still
// carry the streams it already accepted: an HTTP/2 GOAWAY without a connection error (RFC 9113
// §6.8) sets ClientConnState.Closing while leaving established streams running. Such a carrier
// must be taken out of reuse, never closed underneath its live streams. A dead connection (its
// state Closed, or an HTTP/3 connection whose context ended) is not a graceful close.
func gracefullyClosingSession(conn sessionConn) bool {
	graceful, ok := conn.(interface{ gracefullyClosing() bool })
	return ok && graceful.gracefullyClosing()
}

// noteEstablishedFailure carries a failure observed on an already accepted CONNECT stream back to
// the client that owns the session. A CONNECTION-level QUIC failure is a verdict about the
// carrier: the connection is gone, so the session is torn down and the HTTP/3 recovery verdict is
// armed for its network generation. Everything else - a stream-level reset, a target's clean EOF,
// a caller's deadline, a local close - says nothing about the carrier and leaves it untouched.
//
// The session must still be the client's current carrier. A late error from a session that was
// already retired or replaced (by RetireSuspect, Reset, a recovery switch, ...) says nothing about
// the carrier that replaced it, and may not arm a verdict for the generation now in use.
func (c *Client) noteEstablishedFailure(session *clientSession, err error) {
	if err == nil || session.ctx.Err() != nil {
		// The client closed this session (Close, Reset, teardown): the error is its own doing.
		return
	}
	if !c.quicFallback || session.carrier != ProtocolHTTP3 {
		return
	}
	if quicStreamError != nil && quicStreamError(err) {
		// Stream-level cancellation: the connection is still expected to carry its other streams.
		return
	}
	if quicConnectionError == nil || !quicConnectionError(err) {
		return
	}
	c.access.Lock()
	owned := c.session == session && c.generation == session.generation
	c.access.Unlock()
	if !owned {
		return
	}
	c.teardown(session)
	c.cordonSessionFailure(session, "HTTP/3 stream failed: "+err.Error())
}

// errConnectEstablishTimeout reports a CONNECT that the carrier accepted but did not answer inside
// the establishment budget. It is deliberately NOT a StatusError and NOT a context error: the
// request may be retried on a fresh session, and the failure is evidence about the carrier only when
// the session also received nothing during the attempt.
var errConnectEstablishTimeout = E.New("trusttunnel: CONNECT establishment timed out")

// errCarrierRetired accompanies errConnectEstablishTimeout when the timeout was corroborated and the
// session was actually retired (or the HTTP/3 verdict armed). It is what tells openStream that a
// retry goes to a DIFFERENT carrier; a timeout that left the session in place only proved that this
// one target is slow, and retrying the same target on the same session would just pay the budget
// twice.
var errCarrierRetired = E.New("trusttunnel: carrier retired after a stalled CONNECT")

// errSessionCreationBudget is the cause of a shared creation that outlived its budget.
var errSessionCreationBudget = E.New("trusttunnel: session creation exceeded its budget")

// errOfferAbandoned is the cause of a shared creation whose last waiter left. No caller can consume
// the result, so keeping the dial, its socket and its admission permit alive has no owner.
var errOfferAbandoned = E.New("trusttunnel: session creation abandoned by its last waiter")

// fallbackHTTP2Session marks a session that the HTTP/2 leg of a fallback produced. The marker is what
// lets a later demand open the HTTP/3 verification trial while this session keeps serving; a plain
// HTTP/2 configuration must never be treated that way.
type fallbackHTTP2Session struct {
	conn sessionConn
}

func (s fallbackHTTP2Session) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	return s.conn.roundTrip(ctx, authority, header, withBody)
}

func (s fallbackHTTP2Session) alive() bool { return s.conn.alive() }

func (s fallbackHTTP2Session) close() error { return s.conn.close() }

func (s fallbackHTTP2Session) gracefullyClosing() bool {
	return gracefullyClosingSession(s.conn)
}

func usedFallback(conn sessionConn) bool {
	_, isFallback := conn.(fallbackHTTP2Session)
	return isFallback
}

// DialContext opens CONNECT host:port and returns after the server's answer: a
// connection on 200, a *StatusError otherwise. A domain destination is sent
// unresolved; the server resolves it.
func (c *Client) DialContext(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
	if !destination.IsValid() || destination.Port == 0 {
		return nil, E.New("trusttunnel: invalid destination: ", destination)
	}
	session, stream, err := c.openStream(ctx, ContextClientTrace(ctx), destination.String(), c.userAgent, true)
	if err != nil {
		return nil, err
	}
	return newStreamConn(session, stream, c.server, destination), nil
}

// ListenPacket opens one _udp2 stream for this PacketConn. Datagrams on it may target any IP
// destination and are multiplexed by the frame 4-tuple, but a second PacketConn (a second
// ListenPacket call) opens its own _udp2 stream: this client multiplexes per PacketConn, not one
// process-wide UDP stream. All those streams share the session's stream limit (1000 on HTTP/2,
// 4096 on QUIC) and the server's service-wide UDP association budget; closing a PacketConn
// closes its stream and returns that stream's associations. The caller resolves domains.
func (c *Client) ListenPacket(ctx context.Context) (*PacketConn, error) {
	session, stream, err := c.openStream(ctx, ContextClientTrace(ctx), AuthorityUDP, c.userAgentUDP, true)
	if err != nil {
		return nil, err
	}
	return newPacketConn(newStreamConn(session, stream, c.server, c.server), c.appName, c.server), nil
}

// Check sends CONNECT _check on the session, opening it if needed. A failed
// check tears the session down.
func (c *Client) Check(ctx context.Context) error {
	trace := ContextClientTrace(ctx)
	for attempt := 0; ; attempt++ {
		session, _, trial, err := c.getSession(ctx, trace)
		if err != nil {
			return err
		}
		err = c.check(ctx, trace, session)
		// _check carries no stream, so the slot getSession reserved for it goes back as soon as the
		// probe has its answer: the carrier must be trimmable again after a check.
		releaseSessionReservation(session)
		if trial != nil {
			c.finishCheckTrial(ctx, trial, session, err)
		}
		if errors.Is(err, errSessionRetired) && attempt < 3 {
			continue
		}
		return err
	}
}

// Reset aborts the current session and any creation in flight, but keeps the
// client usable: the next request opens a fresh session. Meant for network
// changes: QUIC migration is off on the official endpoint, and an HTTP/2
// session on the old network is dead anyway.
func (c *Client) Reset() {
	c.access.Lock()
	session := c.session
	c.session = nil
	trial := c.trial
	c.trial = nil
	pending := c.discardPendingLocked()
	// The verdict belongs to the network it was observed on, and the outbound calls Reset on a network
	// change. Bumping the generation and clearing under this lock is what makes a late write from the
	// previous network fail its check in cordonForGeneration instead of re-arming the verdict.
	c.generation++
	c.clearCordonLocked()
	c.access.Unlock()
	if pending != nil && pending.cancel != nil {
		pending.cancel(net.ErrClosed)
	}
	if session != nil {
		session.close()
	}
	if trial != nil {
		trial.session.close()
	}
}

// Close ends the client: the session and any creation in flight are discarded.
// It does not wait for an in-flight dial; the offer goroutine closes a late
// success exactly once (see completeOffer).
func (c *Client) Close() error {
	c.access.Lock()
	if c.closed {
		c.access.Unlock()
		return nil
	}
	c.closed = true
	session := c.session
	c.session = nil
	trial := c.trial
	c.trial = nil
	pending := c.discardPendingLocked()
	c.access.Unlock()
	if pending != nil && pending.cancel != nil {
		pending.cancel(net.ErrClosed)
	}
	if session != nil {
		session.close()
	}
	if trial != nil {
		trial.session.close()
	}
	return nil
}

// discardPendingLocked marks the creation in flight as discarded and hands it
// back, so the caller can cancel its dial; the offer goroutine still owns the
// result and closes a late success. The caller holds access.
func (c *Client) discardPendingLocked() *clientOffer {
	pending := c.pending
	if pending == nil {
		return nil
	}
	pending.discarded = true
	if pending.cause == nil {
		pending.cause = net.ErrClosed
	}
	c.pending = nil
	return pending
}

// CloseIdleConnections drops the session when no stream is using it. It is the
// TRIM action of the resource contract: it never dials and it cannot terminate
// a stream that is carrying traffic. "Using it" includes a demand that has been
// handed the session but has not sent its CONNECT yet: getSession reserves that
// slot before it drops the lock, so a session that has an owner is never idle
// here.
func (c *Client) CloseIdleConnections() {
	c.access.Lock()
	session := c.session
	var toClose *clientSession
	if session != nil && session.streams.Load() == 0 {
		c.session = nil
		toClose = session
	}
	var trial *clientSession
	if c.trial != nil && !c.trial.claimed && c.trial.session.streams.Load() == 0 {
		trial = c.trial.session
		c.trial = nil
	}
	c.access.Unlock()
	if trial != nil {
		trial.close()
	}
	if toClose != nil {
		toClose.close()
	}
}

// RetireSuspect is the reuse boundary: no new stream attaches to the session
// held now, while streams already on it finish. A session with no stream is
// closed here; one with streams closes itself when the last stream returns.
func (c *Client) RetireSuspect() {
	c.access.Lock()
	session := c.session
	c.access.Unlock()
	if session != nil {
		c.retireSession(session, "reuse boundary")
	}
}

// reserveSessionSlot takes the stream slot of a caller that is about to be handed a session a shared
// creation just published. The client lock is what makes it safe: it is the same lock
// CloseIdleConnections, retireSession, Reset and Close hold while they detach the session, so the
// reservation and the detach cannot interleave. It reports false when the session is no longer the
// client's to lend - a trim, a reuse boundary, a teardown or Close got there first - and the caller
// must then look at the current session instead of using this one.
func (c *Client) reserveSessionSlot(session *clientSession) bool {
	c.access.Lock()
	defer c.access.Unlock()
	if c.session != session || session.retiring.Load() || !session.conn.alive() {
		return false
	}
	session.streams.Add(1)
	return true
}

// releaseSessionReservation gives back one stream slot that getSession reserved for a caller which
// did not turn it into a stream. Closing a draining session is part of the same call on purpose: the
// slot is the only thing that keeps a retiring session open, so returning the slot is what lets it
// close instead of waiting for an owner that no longer exists.
func releaseSessionReservation(session *clientSession) {
	session.streams.Add(-1)
	session.drainIfUnused()
}

// streamReservation is the one stream slot getSession hands to its caller. Ownership is explicit so
// that the slot can never be counted twice or leaked: the holder either passes it to roundTrip, which
// turns it into the stream or gives it back on failure, or releases it here.
type streamReservation struct {
	session *clientSession
}

func (r *streamReservation) release() {
	if r.session != nil {
		releaseSessionReservation(r.session)
		r.session = nil
	}
}

// consume transfers the slot to roundTrip, which owns it from then on.
func (r *streamReservation) consume() *clientSession {
	session := r.session
	r.session = nil
	return session
}

func (c *Client) openStream(ctx context.Context, trace *ClientTrace, authority string, userAgent string, withBody bool) (*clientSession, *rawStream, error) {
	for attempt := 0; ; attempt++ {
		session, stream, err, retry := c.openStreamAttempt(ctx, trace, authority, userAgent, withBody, attempt)
		if retry {
			continue
		}
		// The fact is attached once, here, where the whole attempt is known: session creation
		// (including the HTTP/3 -> HTTP/2 fallback aggregate) and the CONNECT answer both end in
		// this error. See failure_facts.go for the proven rows and for how the two legs compete.
		return session, stream, attachDialFailureFacts(err)
	}
}

// openStreamAttempt runs one attempt and reports whether the caller must start over because a
// lifecycle action won the race. getSession hands it one reserved stream slot; the attempt either
// passes that slot to roundTrip - which turns it into the stream or gives it back on failure - or
// releases it before returning. That single rule is what keeps a session that has been lent to a
// caller from being judged idle and closed underneath it.
func (c *Client) openStreamAttempt(ctx context.Context, trace *ClientTrace, authority string, userAgent string, withBody bool, attempt int) (session *clientSession, stream *rawStream, err error, retry bool) {
	retriesLeft := 1
	for {
		var fresh bool
		var trial *clientTrial
		session, fresh, trial, err = c.getSession(ctx, trace)
		if err != nil {
			return nil, nil, err, false
		}
		reservation := &streamReservation{session: session}
		if trial != nil {
			// A trial candidate is a freshly created session, but it is NOT the carrier yet: the
			// answer to this real CONNECT decides whether it may replace the healthy fallback
			// HTTP/2 session it is keeping. The caller's slot is held on the candidate meanwhile.
			stream, err = c.roundTrip(ctx, trace, reservation.consume(), authority, userAgent, withBody, false)
			if err == nil {
				c.promoteTrial(trial, session)
				return session, stream, nil, false
			}
			if ctx.Err() != nil {
				// The caller stopped waiting; that says nothing about the candidate. Leave the one
				// established candidate available to a later demand instead of handshaking again.
				c.unclaimTrial(trial)
				return session, nil, err, false
			}
			if !c.trialIs(trial) {
				// The fallback HTTP/2 died while this CONNECT ran and the candidate was adopted as
				// the current carrier, or a lifecycle action discarded the candidate. In the
				// adopted case roundTrip already applied the ordinary session-failure rules.
				switch {
				case c.sessionIs(session):
					fresh = true
				case errors.Is(err, errCarrierRetired):
					// A concurrent liveness check or Reset discarded the candidate; the error is
					// still a carrier-level one, so retry through the current state.
					fresh = true
				case ctx.Err() == nil && retryable(err) && c.keptHTTP2Session() != nil:
					// The candidate disappeared while the CONNECT ran (a concurrent failure armed the
					// cooldown, or Trim discarded it). The kept HTTP/2 carrier is still healthy and
					// can carry the retry.
					fresh = false
				default:
					return session, nil, err, false
				}
			} else {
				var statusError *StatusError
				switch {
				case IsAuthenticationRequired(err) || (errors.As(err, &statusError) && statusError.refusesSession()):
					// Credentials were refused: the protocol drops the session. The verdict is the
					// credentials, not the UDP path, so HTTP/3 is not cordoned; the candidate and the
					// HTTP/2 session the same credentials cannot use are both dropped.
					c.refuseTrial(trial, session)
					return session, nil, err, false
				case errors.As(err, &statusError):
					if isTargetSideStatus(err) {
						// A response positively attributed to the destination (the proven
						// X-Warning 301/310/311 rows) proves the candidate carried a real CONNECT.
						// The target verdict is returned unchanged; it is not an HTTP/3 failure.
						c.promoteTrial(trial, session)
						return session, nil, err, false
					}
					// A bare/unknown status (502 without a proven warning, 503, ...) does not prove
					// the candidate may replace HTTP/2. It also does not prove the carrier failed:
					// leave the one trial unclaimed for a later demand, return the status unchanged,
					// and never retire/cordon the healthy HTTP/2 carrier.
					c.unclaimTrial(trial)
					return session, nil, err, false
				case errors.Is(err, errCarrierRetired):
					// Corroborated carrier failure (establishment timeout, connection-level QUIC
					// error): the cooldown was armed by the path that observed it. Close the failed
					// candidate and retry on the untouched HTTP/2 carrier.
					c.discardTrial(trial, session, "CONNECT failed on recovery candidate")
					fresh = true
				case errors.Is(err, errConnectEstablishTimeout):
					// Uncorroborated timeout: the candidate is still alive, this demand simply got
					// no answer. Keep it for another demand and report the timeout.
					c.unclaimTrial(trial)
					return session, nil, err, false
				case quicStreamError != nil && quicStreamError(err):
					// Stream-level failure: one CONNECT failed, the connection did not. Keep the
					// candidate for a later demand instead of retiring healthy HTTP/2 or cordoning.
					c.unclaimTrial(trial)
					return session, nil, err, false
				case refusedStreamError(err) || errors.Is(err, errSessionRetired):
					// The peer guaranteed the CONNECT was not processed: retry it on the same
					// candidate by handing the trial back to the next attempt.
					c.unclaimTrial(trial)
					if attempt < 3 {
						return nil, nil, err, true
					}
					return session, nil, err, false
				default:
					// The candidate failed a real CONNECT without an explicit carrier verdict. It
					// has not proven usable: close it and arm the existing bounded HTTP/3 verdict so
					// every new demand does not pay another handshake for the same unexplained
					// failure. This only applies to an unproven trial; an already established
					// HTTP/3 carrier never reaches this branch and is not cordoned by it.
					c.discardTrial(trial, session, "CONNECT failed on recovery candidate")
					c.cordonSessionFailure(session, "recovery candidate CONNECT failed: "+err.Error())
					return session, nil, err, false
				}
			}
		} else {
			if session.retiring.Load() {
				// RetireSuspect removed the session between getSession and here;
				// the next demand must open a fresh one.
				reservation.release()
				if attempt < 3 {
					return nil, nil, errSessionRetired, true
				}
				return nil, nil, errSessionRetired, false
			}
			if !fresh && c.healthCheck && session.checkDue() {
				checkErr := c.check(ctx, trace, session)
				if checkErr != nil && errors.Is(checkErr, errSessionRetired) && attempt < 3 {
					reservation.release()
					return nil, nil, checkErr, true
				}
				if checkErr != nil {
					if ctx.Err() != nil || !retryable(checkErr) {
						reservation.release()
						return nil, nil, checkErr, false
					}
					c.logger.DebugContext(ctx, "trusttunnel: health check of session to ", c.server, " failed, reconnecting: ", checkErr)
					reservation.release()
					var nextTrial *clientTrial
					session, fresh, nextTrial, err = c.getSession(ctx, trace)
					if err != nil {
						return nil, nil, err, false
					}
					reservation.session = session
					if nextTrial != nil {
						// The check removed the old carrier and getSession handed out the recovery
						// candidate. Re-run this attempt through the trial path rather than sending
						// its CONNECT without the trial verdict.
						reservation.release()
						if attempt < 3 {
							return nil, nil, checkErr, true
						}
						return nil, nil, checkErr, false
					}
				}
			}
			stream, err = c.roundTrip(ctx, trace, reservation.consume(), authority, userAgent, withBody, !fresh)
		}
		if errors.Is(err, errSessionRetired) && attempt < 3 {
			reservation.release()
			return nil, nil, err, true
		}
		// A fresh session whose CONNECT expired on the establishment budget is retried only when the
		// timeout was corroborated and the session was retired: the retry then goes to a DIFFERENT
		// carrier (HTTP/2 or a fresh session), and no business byte has been sent yet - only the
		// CONNECT, which the caller has not received. An uncorroborated timeout is one slow target
		// and is reported as such instead of paying the budget a second time.
		if errors.Is(err, errConnectEstablishTimeout) && !errors.Is(err, errCarrierRetired) {
			return session, stream, err, false
		}
		if err == nil || (fresh && !errors.Is(err, errCarrierRetired)) || ctx.Err() != nil || !retryable(err) {
			return session, stream, err, false
		}
		if retriesLeft == 0 {
			return session, stream, err, false
		}
		retriesLeft--
		c.logger.DebugContext(ctx, "trusttunnel: CONNECT on session to ", c.server, " failed, reconnecting: ", err)
		// The next iteration re-reads the client: it may hand the retry to the healthy kept HTTP/2
		// session or to the remaining recovery candidate, without repeating the failed CONNECT on a
		// carrier that was just retired.
	}
}

// errSessionRetired reports a CONNECT that lost the race with RetireSuspect: the
// session is draining, so the caller opens a fresh one instead of attaching.
var errSessionRetired = E.New("trusttunnel: session retired")

// roundTrip sends one CONNECT on the session and checks the answer. The
// establishment wait is ALWAYS bounded: staleConnectBudget on a session that has
// been silent past the stale window, connectEstablishBudget otherwise. A transport
// failure or an authentication refusal removes the session from reuse; a
// timeout that arrives with nothing received is evidence that the carrier
// stopped carrying, and retires it so the next demand can use the recovery path.
func (c *Client) roundTrip(ctx context.Context, trace *ClientTrace, session *clientSession, authority string, userAgent string, withBody bool, mayBeStale bool) (_ *rawStream, err error) {
	if session.retiring.Load() {
		// The reuse boundary retired the session after getSession reserved its slot: this CONNECT is
		// not sent, so the slot goes back and a draining session is allowed to close.
		releaseSessionReservation(session)
		return nil, errSessionRetired
	}
	// The caller's stream slot was reserved by getSession before the client lock was dropped, not
	// here: a trim or a reuse boundary that ran between the hand-off and this call must already have
	// seen the CONNECT as owed to the caller. Every failure path gives the slot back and lets a
	// retiring session close; success hands it to the stream, whose Close returns it.
	defer func() {
		if err != nil {
			releaseSessionReservation(session)
		}
	}()
	var status int
	done := trace.connect(ctx, authority)
	defer func() { done(status, err) }()
	// attemptStart is the receive watermark this request starts from: bytes that arrive AFTER it are
	// proof that the carrier is still delivering, even if this particular target is slow.
	attemptStart := session.received.Load()
	session.pending.Add(1)
	defer session.pending.Add(-1)

	budget := c.connectBudget
	if budget <= 0 {
		budget = connectEstablishBudget
	}
	staleAttempt := mayBeStale && session.silentFor() > c.staleWindow
	if staleAttempt {
		budget = min(budget, staleConnectBudget)
	}
	attemptCtx := ctx
	cancel := func() {}
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, ctx.Err()
		}
		if budget >= remaining {
			// The caller's own deadline is already the tighter bound. Deriving a child timer from a
			// near-equal "remaining" would make OUR budget (and therefore the carrier verdict) fire a
			// few microseconds BEFORE the caller's deadline, misclassifying a caller cancellation as
			// carrier silence. The parent context is the bound in this case.
			budget = 0
		}
	}
	if budget > 0 {
		attemptCtx, cancel = context.WithTimeout(ctx, budget)
	}
	defer cancel()
	started := time.Now()
	stream, err := session.conn.roundTrip(attemptCtx, authority, c.requestHeader(userAgent), withBody)
	if err != nil {
		if ctx.Err() != nil {
			// The caller stopped waiting. That is a statement about this request, never about the
			// node, so it must not retire, cordon or cool down anything.
			if IsAuthenticationRequired(err) {
				return nil, E.Cause1(ErrAuthenticationRequired, err)
			}
			return nil, E.Cause(err, "trusttunnel: CONNECT ", authority)
		}
		if attemptCtx.Err() != nil {
			retired := c.establishTimedOut(ctx, session, authority, attemptStart, staleAttempt, started)
			timeoutError := E.Cause(errConnectEstablishTimeout, "trusttunnel: CONNECT ", authority)
			if retired {
				return nil, E.Cause1(timeoutError, errCarrierRetired)
			}
			return nil, timeoutError
		}
		if IsAuthenticationRequired(err) {
			// The protocol requires the session to be dropped on an authentication refusal; this is
			// a verdict about the credentials, not about the carrier.
			c.teardown(session)
			return nil, E.Cause1(ErrAuthenticationRequired, err)
		}
		if session.carrier == ProtocolHTTP3 && quicStreamError != nil && quicStreamError(err) {
			// A stream-level failure affects this CONNECT, not the carrier. The connection may still
			// carry other streams; do not retire or cordon it.
			return nil, E.Cause(err, "trusttunnel: CONNECT ", authority)
		}
		if session.carrier == ProtocolHTTP3 && quicConnectionError != nil && quicConnectionError(err) {
			// A CONNECTION-level failure is explicit evidence that the carrier is gone. Tear the
			// session down and arm the HTTP/2 verdict (for the current generation only); the retry
			// of this request then goes to the other carrier.
			c.teardown(session)
			c.cordonSessionFailure(session, "HTTP/3 connection error: "+err.Error())
			connectionError := E.Cause(err, "trusttunnel: CONNECT ", authority)
			return nil, E.Cause1(connectionError, errCarrierRetired)
		}
		if refusedStreamError(err) {
			// The peer closed the stream before processing it (RFC 9113 §8.7): its concurrency
			// accounting had not yet observed the close of an earlier stream. That is a timing fact
			// about the stream limit, never evidence that the carrier is unusable, so the session is
			// kept and the retry reuses this connection instead of paying a new one.
			return nil, E.Cause(err, "trusttunnel: CONNECT ", authority)
		}
		c.retireOnFailure(session, "CONNECT failed: "+err.Error())
		return nil, E.Cause(err, "trusttunnel: CONNECT ", authority)
	}
	status = stream.response.StatusCode
	session.unanswered.Store(0)
	if stream.response.StatusCode != http.StatusOK {
		stream.close()
		statusError := NewStatusError(stream.response.StatusCode, stream.response.Header)
		if statusError.refusesSession() {
			c.logger.DebugContext(ctx, "trusttunnel: server ", c.server, " refused the credentials (", statusError.StatusCode, "), closing session")
			c.teardown(session)
		} else {
			session.markReceived()
		}
		return nil, statusError
	}
	session.markReceived()
	return stream, nil
}

// establishTimedOut decides what a CONNECT that expired without an answer means for the carrier.
// It reports whether the session was actually retired (or its H3 verdict armed), which is what
// tells the caller that a retry would use a different carrier.
//
// It is deliberately conservative, because a slow target is not a dead carrier:
//
//   - a stale probe that expired retires the session only. The session had been silent past the
//     stale window, so the probe's job was to find out whether it still works; it did not. It says
//     nothing about UDP reachability, so it arms no HTTP/3 verdict.
//   - a full-budget expiry where the session received NOTHING after the attempt began is treated as
//     carrier silence: the session is retired and, on HTTP/3 with the fallback configured, the
//     provisional HTTP/2 verdict is armed. Existing streams are kept (retire, not close).
//   - a full-budget expiry where the carrier kept receiving bytes is one slow target until a second
//     unanswered CONNECT or a second concurrent waiter corroborates it. A healthy session carrying
//     a video must not be retired because one website's upstream connect is slow.
func (c *Client) establishTimedOut(ctx context.Context, session *clientSession, authority string, attemptStart int64, staleAttempt bool, started time.Time) bool {
	unanswered := session.unanswered.Add(1)
	if staleAttempt {
		c.logger.DebugContext(ctx, "trusttunnel: stale CONNECT probe for ", authority, " on ", session.carrier,
			" session ", session.id, " timed out after ", time.Since(started).Round(time.Millisecond),
			"; retiring it")
		c.retireSession(session, "stale CONNECT probe timed out")
		return true
	}
	pending := session.pending.Load()
	receivedDuringAttempt := session.received.Load() > attemptStart
	c.logger.DebugContext(ctx, "trusttunnel: CONNECT ", authority, " on ", session.carrier, " session ",
		session.id, " got no response within ", time.Since(started).Round(time.Millisecond),
		" (received=", receivedDuringAttempt, " pending=", pending, " unanswered=", unanswered, ")")
	if receivedDuringAttempt && pending < 2 && unanswered < 2 {
		// The carrier is still delivering to this client and only this target is stuck. Keep the
		// session; the next demand reuses it.
		return false
	}
	reason := "CONNECT establishment timed out with no response"
	if receivedDuringAttempt {
		reason = "repeated CONNECT establishment timeouts while other responses stopped arriving"
	}
	c.retireSession(session, reason)
	if c.quicFallback && session.carrier == ProtocolHTTP3 {
		// Even when a racing failure already detached the session, this timeout is corroborated
		// evidence about HTTP/3 itself, so the verdict is still worth arming - provided the session
		// is from the current network generation.
		c.cordonSessionFailure(session, reason)
	}
	return true
}

func (c *Client) check(ctx context.Context, trace *ClientTrace, session *clientSession) (err error) {
	if session.retiring.Load() {
		return errSessionRetired
	}
	var status int
	done := trace.connect(ctx, AuthorityCheck)
	defer func() { done(status, err) }()
	checkCtx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()
	session.checked.Store(time.Now().UnixNano())
	stream, err := session.conn.roundTrip(checkCtx, AuthorityCheck, c.requestHeader(c.userAgentCheck), false)
	if err != nil {
		if ctx.Err() == nil {
			if IsAuthenticationRequired(err) {
				c.teardown(session)
			} else {
				// The check is the only probe this transport sends without a target: its failure is
				// evidence about the session. Retire rather than close so streams already carried
				// are not cut by a failed probe, and tell the fallback so the next demand does not
				// pay for another dead HTTP/3 attempt.
				c.retireOnFailure(session, "health check failed: "+err.Error())
				c.cordonSessionFailure(session, "health check failed: "+err.Error())
			}
		}
		if IsAuthenticationRequired(err) {
			return E.Cause1(ErrAuthenticationRequired, err)
		}
		return E.Cause(err, "trusttunnel: health check")
	}
	status = stream.response.StatusCode
	stream.close()
	if stream.response.StatusCode != http.StatusOK {
		c.teardown(session)
		return NewStatusError(stream.response.StatusCode, stream.response.Header)
	}
	session.unanswered.Store(0)
	session.markReceived()
	return nil
}

func (c *Client) requestHeader(userAgent string) http.Header {
	return http.Header{
		headerProxyAuthorization: []string{c.authorization},
		headerUserAgent:          []string{userAgent},
	}
}

// retryable reports whether a failed CONNECT may be repeated on a new session:
// any transport failure, but not an answer of the server.
func retryable(err error) bool {
	var statusError *StatusError
	return !errors.As(err, &statusError) && !IsAuthenticationRequired(err)
}

// getSession returns the live session, joining the shared creation in flight or
// starting one when there is none. fresh reports that this call started the
// creation that produced the session. trial is non-nil when the returned session is the
// established-but-unproven HTTP/3 recovery candidate that this demand has claimed: the caller
// must send its real CONNECT on it and report the outcome through promoteTrial/discardTrial.
//
// The waiter's ctx only ever bounds this caller's wait: it cannot cancel a dial
// that other callers (or a later demand) can still use. The creation itself is
// bounded by the client's creation budget, and it is abandoned when its last
// waiter leaves: a creation nobody is waiting for has no consumer, and holding
// its socket and admission permit until the budget expires would be a leak with
// no owner. Close and Reset cancel it explicitly.
func (c *Client) getSession(ctx context.Context, trace *ClientTrace) (*clientSession, bool, *clientTrial, error) {
	for {
		c.access.Lock()
		if c.closed {
			c.access.Unlock()
			return nil, false, nil, net.ErrClosed
		}
		// Reconcile the one unverified recovery candidate. It never replaces a healthy fallback
		// HTTP/2 session by itself: only an answered CONNECT promotes it (promoteTrial), or the
		// loss of the old carrier makes it the only session this client still has (adopt below).
		if trial := c.trial; trial != nil {
			discard := trial.session.generation != c.generation || !trial.session.conn.alive() || c.h3Cordoned()
			var lostPrevious *clientSession
			if !discard {
				healthyPrevious := trial.previous != nil && c.session == trial.previous &&
					!trial.previous.retiring.Load() && trial.previous.conn.alive()
				if !healthyPrevious {
					switch c.session {
					case nil:
						// No carrier exists to protect: the candidate is the only live session.
					case trial.previous:
						// The old fallback carrier died while the candidate waited. Release it and
						// adopt the candidate as the only live carrier; there is nothing healthy left
						// for the trial to displace.
						lostPrevious = c.session
						c.session = nil
					default:
						// A different session is already the current carrier; this candidate is obsolete.
						discard = true
					}
					if !discard {
						c.trial = nil
						c.session = trial.session
						c.access.Unlock()
						if lostPrevious != nil {
							if gracefullyClosingSession(lostPrevious.conn) {
								// The old HTTP/2 carrier only closed itself to new streams (GOAWAY).
								// Its established streams are still alive: retire it so they drain
								// instead of closing the connection underneath them.
								lostPrevious.retiring.Store(true)
								c.residency.noteRetired()
								lostPrevious.drainIfUnused()
							} else {
								lostPrevious.close()
							}
						}
						c.logger.DebugContext(ctx, "trusttunnel: ", trial.session.carrier, " recovery candidate ",
							trial.session.id, " to ", c.server, " adopted as the carrier after the HTTP/2 session ended")
						c.watchIdle(trial.session)
						continue
					}
				}
			}
			if discard {
				c.trial = nil
				candidate := trial.session
				c.access.Unlock()
				c.logger.DebugContext(ctx, "trusttunnel: discarding ", candidate.carrier,
					" recovery candidate ", candidate.id, " to ", c.server)
				candidate.close()
				continue
			}
		}
		// kept is the healthy HTTP/2 session this demand's HTTP/3 verification candidate keeps. A
		// candidate is opened only when nothing else is creating; every other demand reuses the
		// session instead of queueing behind the candidate.
		var kept *clientSession
		if session := c.session; session != nil {
			if session.conn.alive() {
				if c.quicFallback && session.carrier == ProtocolHTTP3 && c.h3Cordoned() {
					// The runtime verdict was armed after this HTTP/3 session was published (for
					// example by an attempt that was already in flight). The verdict applies to every
					// HTTP/3 session, not only to new creations, or a just-published session would
					// silently keep the client on the carrier that was just declared unusable.
					c.detachLocked(session)
					c.access.Unlock()
					c.logger.DebugContext(ctx, "trusttunnel: HTTP/3 session ", session.id,
						" to ", c.server, " retired while the HTTP/2 verdict is open")
					session.drainIfUnused()
					continue
				}
				if trial := c.trial; trial != nil {
					// A candidate is already established over this healthy carrier. One demand at a
					// time proves it with a real CONNECT; every other demand rides the kept session.
					if trial.previous == session && !trial.claimed {
						trial.claimed = true
						trial.session.markActivity()
						trial.session.streams.Add(1)
						c.access.Unlock()
						trace.sessionReused(ctx, trial.session.carrier, c.server, trial.session.opened)
						callSessionHandedOffHook(trial.session)
						return trial.session, true, trial, nil
					}
				} else if c.recoverableFallbackSession(session) && c.pending == nil {
					// The HTTP/3 cooldown is over on a session the fallback produced. THIS demand
					// opens the one bounded HTTP/3 verification candidate, and the healthy HTTP/2
					// session stays the carrier: the candidate is only a trial until it carries a
					// real CONNECT, and a failed candidate leaves this demand on it. Demand-driven:
					// no timer and no probe traffic of its own.
					kept = session
				}
				if kept == nil {
					session.markActivity()
					// Reserve the caller's stream slot while the client lock is still held. Everything that
					// decides "this carrier is unused" - CloseIdleConnections, retireSession's drainIfUnused,
					// the idle watcher and the residency ledger - reads streams under this lock, so a session
					// that is being handed out can no longer be judged idle. roundTrip consumes the slot: it
					// becomes the stream, or it is given back on every path that does not end in one.
					session.streams.Add(1)
					c.access.Unlock()
					// The trace names the session's REAL carrier, not the configured protocol: a
					// quic_fallback_to_h2 client that fell back is carrying this request on HTTP/2.
					trace.sessionReused(ctx, session.carrier, c.server, session.opened)
					callSessionHandedOffHook(session)
					return session, false, nil, nil
				}
			} else if gracefullyClosingSession(session.conn) {
				// HTTP/2 GOAWAY: the server will not accept new streams on this connection but
				// streams already accepted may still finish. Stop lending it and let it drain;
				// closing it here would cut those streams (the new demand must not do that).
				detached := c.detachLocked(session)
				c.access.Unlock()
				if detached {
					c.logger.DebugContext(ctx, "trusttunnel: retiring ", session.carrier, " session ", session.id,
						" to ", c.server, " (connection stopped accepting new streams)")
					session.drainIfUnused()
				}
				continue
			} else {
				spontaneous := session.ctx.Err() == nil
				c.session = nil
				c.access.Unlock()
				if spontaneous {
					// The connection ended without this client closing it (the peer closed it, it
					// timed out, or it was reset). That is carrier evidence for the generation the
					// session belongs to; without it the next creation would dial HTTP/3 again and
					// pay the same timeout a second time.
					c.cordonSessionFailure(session, "HTTP/3 connection ended")
				}
				session.close()
				c.logger.DebugContext(ctx, "trusttunnel: session to ", c.server, " is closed")
				continue
			}
		}
		if pending := c.pending; pending != nil {
			pending.waiters.Add(1)
			c.access.Unlock()
			session, err := pending.wait(ctx)
			if err != nil {
				c.abandonOffer(pending)
				if errors.Is(err, errKeepHTTP2Session) {
					// This demand joined the wait because it saw no usable session, and the candidate
					// kept one that is not this demand's to take. Re-examine the client: the candidate
					// armed the cooldown, so a creation now goes straight to HTTP/2.
					continue
				}
				return nil, false, nil, err
			}
			pending.waiters.Add(-1)
			if testHookAfterPendingSessionWait != nil {
				testHookAfterPendingSessionWait(session)
			}
			if claimed, ok := c.claimPublishedTrial(session); ok {
				trace.sessionReused(ctx, session.carrier, c.server, session.opened)
				callSessionHandedOffHook(session)
				return session, true, claimed, nil
			}
			if c.sessionIsTrialCandidate(session) {
				// Another demand claimed the candidate or it was rejected; re-read the client,
				// which either reuses the healthy HTTP/2 carrier or discards the candidate.
				continue
			}
			if c.rejectPublishedSession(session) {
				continue
			}
			if !c.reserveSessionSlot(session) {
				// A trim, a retirement or Close detached the session between its publication and this
				// reservation. It cannot carry the CONNECT; look at the session the client holds now.
				continue
			}
			trace.sessionReused(ctx, session.carrier, c.server, session.opened)
			callSessionHandedOffHook(session)
			return session, false, nil, nil
		}
		// The offer keeps the caller's context VALUES but not its cancellation:
		// an acquisition marker (resourceguard.HeldPermit) or a traffic class
		// set by an outer seam must reach the dial and its TLS handshake, while
		// this caller stopping its wait must not cancel a creation that other
		// waiters (or a later demand) can still use. Close and Reset cancel the
		// offer explicitly; the creation budget and the last waiter bound it
		// without either of them.
		offerCtx, cancelOffer := c.offerContext(ctx)
		pending := &clientOffer{
			done:     make(chan struct{}),
			cancel:   cancelOffer,
			trace:    trace,
			traceCtx: ctx,
			previous: kept,
		}
		pending.waiters.Store(1)
		c.pending = pending
		c.access.Unlock()
		go c.completeOffer(pending, offerCtx)
		session, err := pending.wait(ctx)
		if err != nil {
			c.abandonOffer(pending)
			if kept != nil && ctx.Err() == nil {
				// The candidate failed. The HTTP/2 session it kept was never detached, so this demand
				// continues on the same carrier instead of paying for a second session or failing.
				if handedOff, ok := c.handOffKeptHTTP2(ctx, trace); ok {
					return handedOff, false, nil, nil
				}
			}
			if errors.Is(err, errKeepHTTP2Session) {
				// The kept session is no longer usable. One more creation: the candidate's verdict is
				// armed, so it goes straight to HTTP/2.
				continue
			}
			return nil, false, nil, err
		}
		pending.waiters.Add(-1)
		if testHookAfterPendingSessionWait != nil {
			testHookAfterPendingSessionWait(session)
		}
		if claimed, ok := c.claimPublishedTrial(session); ok {
			callSessionHandedOffHook(session)
			return session, true, claimed, nil
		}
		if c.sessionIsTrialCandidate(session) {
			continue
		}
		if c.rejectPublishedSession(session) {
			continue
		}
		if !c.reserveSessionSlot(session) {
			continue
		}
		callSessionHandedOffHook(session)
		return session, true, nil, nil
	}
}

// offerContext builds the context one shared creation runs under: the caller's values, the client's
// own creation budget, and an explicit cancel func whose cause names WHY the creation ended (Close,
// Reset, or abandonment). A caller's deadline is deliberately not part of it; the waiter's own wait
// is bounded separately.
func (c *Client) offerContext(ctx context.Context) (context.Context, func(error)) {
	// A cause-cancellable parent under a bounded child: the timeout reports its own cause, and
	// Close/Reset still reach the creation with net.ErrClosed.
	parent, cancelCause := context.WithCancelCause(context.WithoutCancel(ctx))
	budget := c.creationBudget
	if budget <= 0 {
		budget = sessionCreationBudget
	}
	bounded, cancelBudget := context.WithTimeoutCause(parent, budget, errSessionCreationBudget)
	return bounded, func(cause error) {
		cancelCause(cause)
		cancelBudget()
	}
}

// abandonOffer records that one waiter left. When it was the LAST waiter, the creation is discarded
// and cancelled: a shared dial whose consumers are all gone would otherwise keep its socket, its
// TLS handshake and its admission permit until the budget expires. The client remains the owner of
// a late result: completeOffer closes it exactly once (publishOffer), so abandonment cannot publish
// a session nobody waited for either.
//
// The waiter count is re-checked under `access`, the lock a new waiter takes when it joins, so a
// demand that arrives in the same instant is either counted here (and the creation continues) or
// finds `pending` already cleared and starts a fresh creation.
func (c *Client) abandonOffer(pending *clientOffer) {
	if pending.waiters.Add(-1) != 0 {
		return
	}
	c.access.Lock()
	if c.pending != pending || pending.waiters.Load() != 0 {
		c.access.Unlock()
		return
	}
	pending.discarded = true
	if pending.cause == nil {
		pending.cause = errOfferAbandoned
	}
	c.pending = nil
	c.access.Unlock()
	c.logger.DebugContext(pending.traceCtx, "trusttunnel: session creation to ", c.server,
		" abandoned by its last waiter")
	pending.cancel(errOfferAbandoned)
}

// completeOffer runs one shared creation and publishes its result. The client
// is the owner: a success is published unless the offer was discarded (Close
// or Reset while the dial ran), in which case the late connection is closed
// here, exactly once, instead of being published after the client ended.
func (c *Client) completeOffer(pending *clientOffer, offerCtx context.Context) {
	traceCtx := pending.traceCtx
	dialCtx, done := pending.trace.sessionOpen(offerCtx, c.protocol, c.server)
	c.logger.DebugContext(traceCtx, "trusttunnel: opening ", c.protocol, " session to ", c.server)
	finish := func(error) {}
	if c.admitCreation != nil {
		admittedCtx, admittedFinish, admitErr := c.admitCreation(dialCtx)
		if admitErr != nil {
			done(admitErr)
			pending.cancel(nil)
			c.publishOffer(pending, nil, admitErr)
			return
		}
		if admittedCtx != nil {
			dialCtx = admittedCtx
		}
		if admittedFinish != nil {
			finish = admittedFinish
		}
	}
	conn, err := c.dialSession(dialCtx)
	cause := context.Cause(dialCtx)
	finish(err)
	done(err)
	pending.cancel(nil)
	if cause != nil && (errors.Is(cause, errSessionCreationBudget) || errors.Is(cause, errOfferAbandoned)) {
		// Named separately from the dial error: "the creation ran out of its budget" and "nobody was
		// waiting for it any more" are lifecycle facts, not transport verdicts about the node.
		c.logger.DebugContext(traceCtx, "trusttunnel: session creation to ", c.server, " ended: ", cause)
	}
	c.publishOffer(pending, conn, err)
}

// publishOffer publishes one creation result under the client lock. A result
// that arrived after the offer was discarded is never published: the client
// closes it here, exactly once.
func (c *Client) publishOffer(pending *clientOffer, conn sessionConn, err error) {
	if err == nil && conn == nil {
		err = E.New("trusttunnel: session creation returned no connection")
	}
	var session *clientSession
	var retired *clientSession
	var trial *clientTrial
	if err == nil {
		session = newClientSession(c.ctx, conn)
		session.client = c
		session.id = c.nextSessionID.Add(1)
		// The carrier is decided by what the session runs on, not only by the fallback marker:
		// the ECH branch hands back an HTTP/2 session that must stay non-recoverable.
		session.carrier = c.carrierOfConn(conn)
		session.fallbackH2 = usedFallback(conn)
		session.onClose = c.residency.noteReleased
	}
	c.access.Lock()
	discard := pending.discarded
	switch {
	case discard:
		pending.err = pending.cause
		if pending.err == nil {
			pending.err = net.ErrClosed
		}
	case err != nil:
		pending.err = E.Cause(err, "trusttunnel: open session to ", c.server)
	default:
		session.generation = c.generation
		pending.session = session
		previous := pending.previous
		if previous != nil && c.session == previous && !previous.retiring.Load() && previous.conn.alive() &&
			c.trial == nil {
			// QUIC handshake + HTTP/3 SETTINGS established a candidate, not a proven carrier. Keep
			// the healthy fallback HTTP/2 session as c.session and let the candidate be tried by
			// one real CONNECT. Only an answered CONNECT promotes it (promoteTrial); a failed
			// candidate is closed without ever retiring the HTTP/2 session it was keeping.
			trial = &clientTrial{session: session, previous: previous}
			c.trial = trial
		} else {
			// An ordinary creation, or a candidate whose kept HTTP/2 session is already gone or
			// replaced: there is no healthy carrier left to protect, so publish normally.
			if previous != nil && c.session == previous {
				if c.detachLocked(previous) {
					retired = previous
				}
			}
			c.session = session
		}
	}
	if c.pending == pending {
		c.pending = nil
	}
	close(pending.done)
	c.access.Unlock()
	if retired != nil {
		c.logger.DebugContext(pending.traceCtx, "trusttunnel: retiring HTTP/2 session ", retired.id,
			" to ", c.server, " after the recovery candidate replaced it (streams=",
			retired.streams.Load(), ")")
		retired.drainIfUnused()
	}
	if discard {
		// The result belongs to a discarded offer: it is never published. Release the session
		// context (a child of the client's) even though no stream was ever attached, and close the
		// connection exactly once. This path is what keeps a late success from Close/Reset from
		// leaking its context for the rest of the process lifetime.
		if session != nil {
			session.cancel()
		}
		if conn != nil {
			conn.close()
		}
		return
	}
	if session == nil {
		return
	}
	if trial != nil {
		c.logger.DebugContext(pending.traceCtx, "trusttunnel: ", session.carrier, " recovery candidate to ", c.server,
			" established (id ", session.id, ", generation ", session.generation,
			"); keeping HTTP/2 session ", trial.previous.id, " until a CONNECT is answered")
		c.watchIdle(session)
		return
	}
	if session.fallbackH2 {
		// The session is HTTP/2 even though the configured protocol is HTTP/3. Naming the configured
		// protocol here is what made the original incident look like "H3 works": the operator saw
		// "h3 session opened" while every byte was on TCP. Log what was actually opened.
		c.logger.DebugContext(pending.traceCtx, "trusttunnel: ", ProtocolHTTP2, " session to ", c.server,
			" opened (id ", session.id, ", generation ", session.generation,
			", fallback after the ", c.protocol, " attempt failed)")
	} else {
		// Same rule as the branch above, and it is the one that was still wrong: `c.protocol` is the
		// CONFIGURED protocol, but a session can open on HTTP/2 while the configuration says HTTP/3 -
		// ECH is refused over this HTTP/3 seam and answered over H2. Naming the configuration there
		// printed "h3 session opened" while every byte was on TCP, which is the attribution the
		// trace is supposed to make impossible. The carrier is what the session runs on.
		carrier := session.carrier
		if carrier == "" {
			carrier = c.carrierOfConn(conn)
		}
		c.logger.DebugContext(pending.traceCtx, "trusttunnel: ", carrier, " session to ", c.server,
			" opened (id ", session.id, ", generation ", session.generation, ")")
	}
	c.watchIdle(session)
}

func (c *Client) teardown(session *clientSession) {
	c.access.Lock()
	if c.session == session {
		c.session = nil
	}
	c.access.Unlock()
	session.close()
}

// watchIdle starts the one idle watcher of a session. A recovery candidate gets its watcher at
// establishment (so an unclaimed candidate cannot outlive IdleTimeout) and keeps that same watcher
// across adoption/promotion.
func (c *Client) watchIdle(session *clientSession) {
	if c.idleTimeout <= 0 {
		return
	}
	session.watchOnce.Do(func() { go c.idleWatcher(session) })
}

// idleWatcher closes the session after idleTimeout without activity and without
// open streams. It lives as long as the session and sends nothing.
func (c *Client) idleWatcher(session *clientSession) {
	interval := max(c.idleTimeout/4, time.Second)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-session.ctx.Done():
			return
		case <-ticker.C:
			if session.streams.Load() > 0 {
				continue
			}
			idleFor := time.Duration(time.Now().UnixNano() - session.activity.Load())
			if idleFor >= c.idleTimeout {
				c.logger.DebugContext(c.ctx, "trusttunnel: closing session to ", c.server, " after ", idleFor.Round(time.Second), " idle")
				c.access.Lock()
				if c.trial != nil && c.trial.session == session {
					c.trial = nil
				}
				c.access.Unlock()
				c.teardown(session)
				return
			}
		}
	}
}

// sessionConn is one HTTP/2 or HTTP/3 connection to the server.
type sessionConn interface {
	// roundTrip sends CONNECT authority and returns once the response headers
	// arrived, whatever the status. ctx bounds the wait for a stream slot and for
	// the answer, not the life of the stream.
	roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error)
	alive() bool
	close() error
}

// rawStream is an answered CONNECT stream.
type rawStream struct {
	response *http.Response
	reader   io.Reader
	writer   io.Writer
	// closeWriteFunc ends only the write direction (FIN/END_STREAM) and keeps the read half open.
	// nil means the request side was already ended when the stream was opened (no body).
	closeWriteFunc func()
	closeFunc      func()
	deadline       deadlineSetter
	wrapError      func(error) error
	closeOnce      sync.Once
}

func (s *rawStream) close() {
	s.closeOnce.Do(s.closeFunc)
}

// closeWrite ends the write direction without touching the read direction. It is separate from
// close so that a target's FIN (or a client's) can be propagated as a half-close instead of being
// upgraded to a full reset.
func (s *rawStream) closeWrite() {
	if s.closeWriteFunc != nil {
		s.closeWriteFunc()
	}
}

type deadlineSetter interface {
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
}

type clientSession struct {
	conn      sessionConn
	client    *Client
	ctx       context.Context
	cancel    context.CancelFunc
	activity  atomic.Int64
	received  atomic.Int64
	checked   atomic.Int64
	streams   atomic.Int64
	opened    time.Time
	closeOnce sync.Once
	// id, carrier and generation are diagnostics: which session, on which transport, built for which
	// network generation. They are written once before publication and only read afterwards.
	id         uint64
	carrier    string
	generation uint64
	// pending counts CONNECTs currently waiting for an answer on this session. It is separate from
	// streams: streams includes accepted, long-lived flows, while pending is the evidence used to
	// tell "one target is slow" from "several independent requests are stuck together".
	pending atomic.Int32
	// unanswered counts CONNECTs that expired without any answer since the last response. Any
	// answer - 200 or a refusal - resets it: a server that answers is answering.
	unanswered atomic.Int32
	// retiring marks a session removed by RetireSuspect: no new stream attaches
	// to it, and it closes when its last stream returns.
	retiring atomic.Bool
	// fallbackH2 marks a session the HTTP/2 leg of a fallback produced. Once the HTTP/3 cooldown has
	// expired a later demand opens the recovery trial while this session keeps serving, so the probe
	// is driven by real traffic.
	fallbackH2 bool
	drainOnce  sync.Once
	// watchOnce guards the session's single idle watcher across trial -> carrier transitions.
	watchOnce sync.Once
	// onClose reports the completed release to the client's residency ledger.
	onClose func(wasDraining bool)
}

// drainIfUnused closes a retiring session once nothing is carried on it. The
// caller that took the session off the client calls it at the boundary; every
// stream close calls it too, and the once guard makes only the last of them the
// close.
func (s *clientSession) drainIfUnused() {
	if !s.retiring.Load() || s.streams.Load() > 0 {
		return
	}
	s.drainOnce.Do(func() { s.close() })
}

func newClientSession(ctx context.Context, conn sessionConn) *clientSession {
	sessionCtx, cancel := context.WithCancel(ctx)
	session := &clientSession{
		conn:   conn,
		ctx:    sessionCtx,
		cancel: cancel,
		opened: time.Now(),
	}
	session.markReceived()
	return session
}

func (s *clientSession) markActivity() {
	s.activity.Store(time.Now().UnixNano())
}

func (s *clientSession) markReceived() {
	now := time.Now().UnixNano()
	s.activity.Store(now)
	s.received.Store(now)
}

// noteStreamError reports an error returned by an established stream's Read or Write to the client
// that owns this session. A session built without a client (unit fixtures) has no owner to tell.
func (s *clientSession) noteStreamError(err error) {
	if s.client != nil {
		s.client.noteEstablishedFailure(s, err)
	}
}

// silentFor is the time since the server last proved the session alive: data
// received or a request answered.
func (s *clientSession) silentFor() time.Duration {
	return time.Duration(time.Now().UnixNano() - s.received.Load())
}

// checkDue reports whether a health check may be sent: the session has been
// silent for the throttle and no check was sent within it.
func (s *clientSession) checkDue() bool {
	last := max(s.received.Load(), s.checked.Load())
	return time.Duration(time.Now().UnixNano()-last) > healthCheckThrottle
}

func (s *clientSession) close() {
	s.closeOnce.Do(func() {
		s.cancel()
		s.conn.close()
		if s.onClose != nil {
			s.onClose(s.retiring.Load())
		}
	})
}

// streamConn is a CONNECT stream as a net.Conn.
type streamConn struct {
	session        *clientSession
	stream         *rawStream
	localAddr      M.Socksaddr
	remoteAddr     M.Socksaddr
	closeOnce      sync.Once
	closeWriteOnce sync.Once
}

func newStreamConn(session *clientSession, stream *rawStream, localAddr M.Socksaddr, remoteAddr M.Socksaddr) *streamConn {
	return &streamConn{
		session:    session,
		stream:     stream,
		localAddr:  localAddr,
		remoteAddr: remoteAddr,
	}
}

func (c *streamConn) Read(p []byte) (int, error) {
	n, err := c.stream.reader.Read(p)
	if n > 0 {
		c.session.markReceived()
	}
	err = c.stream.wrapError(err)
	if err != nil {
		c.session.noteStreamError(err)
	}
	return n, err
}

func (c *streamConn) Write(p []byte) (int, error) {
	n, err := c.stream.writer.Write(p)
	c.session.markActivity()
	err = c.stream.wrapError(err)
	if err != nil {
		c.session.noteStreamError(err)
	}
	return n, err
}

func (c *streamConn) Close() error {
	c.closeOnce.Do(func() {
		c.stream.close()
		c.session.streams.Add(-1)
		c.session.drainIfUnused()
		c.session.markActivity()
	})
	return nil
}

// CloseWrite ends the request direction only: FIN/END_STREAM for the peer, while the response
// direction stays readable. The stream's slot is NOT returned here - the CONNECT is still alive
// until the caller closes it or the response ends - so a half-closed stream stays part of the
// session's accounting until Close.
//
// This is the half the route layer's copy engine looks for (`N.CloseWrite`): without it, a target
// that finished its answer closed the whole connection, and the client's remaining request bytes
// were lost.
func (c *streamConn) CloseWrite() error {
	c.closeWriteOnce.Do(func() {
		c.stream.closeWrite()
		c.session.markActivity()
	})
	return nil
}

func (c *streamConn) LocalAddr() net.Addr {
	return c.localAddr
}

func (c *streamConn) RemoteAddr() net.Addr {
	return c.remoteAddr
}

func (c *streamConn) SetDeadline(t time.Time) error {
	if c.stream.deadline == nil {
		return os.ErrInvalid
	}
	err := c.stream.deadline.SetReadDeadline(t)
	if err != nil {
		return err
	}
	return c.stream.deadline.SetWriteDeadline(t)
}

func (c *streamConn) SetReadDeadline(t time.Time) error {
	if c.stream.deadline == nil {
		return os.ErrInvalid
	}
	return c.stream.deadline.SetReadDeadline(t)
}

func (c *streamConn) SetWriteDeadline(t time.Time) error {
	if c.stream.deadline == nil {
		return os.ErrInvalid
	}
	return c.stream.deadline.SetWriteDeadline(t)
}

func (c *streamConn) NeedAdditionalReadDeadline() bool {
	return c.stream.deadline == nil
}
