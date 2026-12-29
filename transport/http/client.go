package http

import (
	std_bufio "bufio"
	"context"
	"encoding/base64"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/bufio/deadline"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"

	"golang.org/x/net/http2"
)

type tlsDialer interface {
	DialTLSContext(ctx context.Context, destination M.Socksaddr) (aTLS.Conn, error)
}

// HTTP3CandidateConnector establishes ONE HTTP/3 candidate.
//
// It performs the whole of connection setup -- the UDP dial, the QUIC handshake start, and the
// congestion-control installation -- in this package's own order, and returns the connected
// QUIC connection plus the socket underneath it.
//
// # Why this is a closure rather than exposed configuration
//
// A caller that wants to choose among several addresses needs to build candidates itself, but it
// must not need to know HOW a candidate is built. An earlier seam handed out the dialer, the TLS
// config and the QUIC config instead, and the consequence was real: the caller called
// DialEarly itself and could only return after the handshake completed, so congestion control
// was installed AFTER the handshake had already exchanged packets under the default controller.
//
// With a closure, the ordering lives here, once, and a caller cannot get it wrong.
type HTTP3CandidateConnector func(ctx context.Context, address netip.Addr) (net.Conn, *quic.Conn, error)

// HTTP3ConnDialer is an optional seam that replaces candidate SELECTION.
//
// # What this package still owns
//
// Everything that happens around a connection: the congestion-control installation ordering, the
// transport.NewClientConn wrapping, the single-connection memoization, and the lifetime and
// cleanup of both the QUIC connection and its UDP socket.
//
// # What the hook owns
//
// Which candidate to use, and when to give up on one. It receives the server address and a
// connector, and returns the winning connection. It is responsible for closing any candidate it
// creates and does not choose.
//
// nil -- the default, and every non-MASQUE caller -- preserves the existing path verbatim:
// connect one candidate and use it.
type HTTP3ConnDialer func(ctx context.Context, server M.Socksaddr, connectCandidate HTTP3CandidateConnector) (net.Conn, *quic.Conn, error)

type ClientOptions struct {
	Dialer                 N.Dialer
	HTTP1Dialer            N.Dialer
	RawDialer              N.Dialer
	TLSConfig              aTLS.Config
	Server                 M.Socksaddr
	Authority              string
	Username               string
	Password               string
	Path                   string
	Headers                http.Header
	Version                int
	DisableVersionFallback bool
	HTTP2Options           option.HTTP2Options
	HTTP3Options           option.QUICOptions
	// HTTP3ConnDialer optionally replaces the UDP-dial + QUIC-handshake step of the
	// HTTP/3 client. See HTTP3ConnDialer in client_h3.go for what it is for and why it
	// is deliberately narrow. nil keeps the existing behaviour, which is every caller
	// except the MASQUE client.
	HTTP3ConnDialer HTTP3ConnDialer
	// lifecycleLogger is carried through to the HTTP/3 client for TRACE-level connection
	// lifecycle tracing. It is unexported because it is an internal wiring detail: callers
	// pass their logger to NewClientWithTLS, and that is the only entry point that sets it.
	lifecycleLogger logger.ContextLogger
	// quicWindows / hasQUICWindows carry the Box's QUIC receive-window policy to the HTTP/3
	// client.
	//
	// They are unexported, and filled by NewClientWithTLS: the policy is a property of the
	// construction CONTEXT (the Box installed it), not a configuration surface, so it must not
	// become a field an embedder can set on a ClientOptions literal. A client built by calling
	// NewClient directly therefore keeps the library defaults, which is what every non-Box embedder
	// gets.
	quicWindows    quicpolicy.ReceiveWindows
	hasQUICWindows bool
}

// http3Authority is set when this client is configured for HTTP/3, and is the authority
// that generic HTTP/3 requests are validated against. See Client.validateSameOrigin.

type http3Client interface {
	DialContext(ctx context.Context, destination M.Socksaddr) (net.Conn, error)
	OpenTunnel(ctx context.Context, request tunnelRequest) (DatagramStream, error)
	ResetConnection()
	Close() error
}

var NewHTTP3Client func(options ClientOptions, authorization string) (http3Client, error)

type Client struct {
	dialer                 N.Dialer
	http1Dialer            N.Dialer
	tlsDialer              tlsDialer
	server                 M.Socksaddr
	authorityOverride      string
	authorization          string
	host                   string
	path                   string
	headers                http.Header
	version                int
	disableVersionFallback bool
	http2Transport         *http2.Transport
	http2Access            sync.Mutex
	// http2GateAccess protects http2DialGate, the single flight that serialises HTTP/2 dials
	// without holding http2Access. ResetConnections takes http2Access on every network change and
	// must not queue behind a TLS handshake belonging to the network being left; see acquireHTTP2.
	http2GateAccess sync.Mutex
	http2DialGate   *http2DialGate
	http2Conns      []*http2ClientConn
	// http2Retired holds connections the peer retired with a GOAWAY. They are out of service for new
	// requests but may still carry streams the peer allowed to finish, so only Close, a network reset or
	// an idle sweep may close them.
	http2Retired                    []*http2ClientConn
	http2Unsupported                atomic.Bool
	http2ExtendedConnectUnsupported atomic.Bool
	http3                           http3Client
	http3Broken                     atomic.Int64
	http3Backoff                    atomic.Int64
	// http3Attempt issues the sequence number that stamps one HTTP/3 attempt, and http3Outcome is
	// the highest sequence whose outcome has already been recorded. Together they are what makes
	// the verdict a memory of the NEWEST attempt rather than of whichever attempt reported last.
	// See claimHTTP3Outcome.
	http3Attempt atomic.Uint64
	http3Outcome atomic.Uint64
	// http3VerdictMu makes the CLAIM and its EFFECT one transaction.
	//
	// # Why the claim alone was not enough, and this is a measured defect rather than a worry
	//
	// claimHTTP3Outcome orders the DECISIONS, and every caller then mutated the verdict in a
	// separate read-modify-write. Two attempts can therefore both pass the claim -- the older one
	// first -- and then land their effects in the opposite order. MEASURED by an independent
	// adversary, two goroutines released from one gate and driving exactly what DialContext calls,
	// 200000 iterations:
	//
	//	an old failure armed the verdict AFTER a newer success cleared it   1896 / 200000
	//	an old failure re-armed it AFTER a real ResetConnections cleared it 1758 / 200000
	//
	// The second line is the A->B->A case this guard exists for, and it means the fix removed the
	// DETERMINISTIC version of the bug while leaving a racy one behind. The mirror direction (an
	// old success clearing a newer failure) was not observed in 200000 iterations, because the
	// lagging effect there is a single store with a window of one or two instructions; it is the
	// same mechanism and it is covered by the same transaction, not by a separate argument.
	//
	// The critical section is a handful of instructions with no I/O and no blocking, and it is
	// entered once per HTTP/3 ATTEMPT -- not per dial, not per packet. The claim stays lock-free
	// for direct callers, and the decision is still not serialised behind a handshake: nothing
	// inside the section can wait on anything outside it.
	http3VerdictMu sync.Mutex
	// closed is set by Close. A closed client must not create a connection: see Close.
	closed atomic.Bool
	// lifecycleLogger is used ONLY for connection-lifecycle tracing. Every call site must
	// stay at TRACE/DEBUG: the success path must be silent at INFO and above, and nothing
	// sensitive (Authorization, Proxy-Authorization, credentials, destination query strings)
	// may be passed.
	lifecycleLogger logger.ContextLogger
	// http3Authority is the authority this client's HTTP/3 connection is authenticated
	// for. Generic HTTP/3 requests are validated against it so an authenticated
	// connection cannot be turned into a cross-origin tunnel.
	http3Authority string
	// http3ExtendedConnectUnsupported is a CAPABILITY answer, not a failure: HTTP/3 works at
	// this authority, but the server did not enable extended CONNECT, so no HTTP/3 CONNECT can
	// succeed here. It is sticky until the network changes.
	// It is deliberately separate from the http3Broken ladder. A capability does not heal on a
	// timer, and charging the failure ladder for it would both pay a fresh CONNECT-IP setup
	// window on every reconnect and read as "the transport is broken" in diagnostics when the
	// truth is "this server cannot carry CONNECT over HTTP/3".
	http3ExtendedConnectUnsupported atomic.Bool
	// http3TunnelAmbiguousUntil is when the last possibly-sent CONNECT-IP setup stops being
	// relevant (unix nanoseconds, 0 = no window). Until then the next setup goes straight to
	// HTTP/2.
	//
	// # Why a window, when the ambiguous attempt already refuses to fall back
	//
	// Refusing the fallback inside one attempt is what prevents a duplicate tunnel. The window is
	// what keeps a server that is merely slower than the setup window usable: the caller's retry
	// then takes the HTTP/2 path instead of paying the same HTTP/3 timeout again and again. The
	// first attempt still fails - that is the price of not guessing - but the tunnel comes up on
	// the retry instead of never.
	//
	// The DEADLINE is atomic because it is read on the setup path; its ELIGIBILITY (network epoch
	// and attempt id) is guarded by capabilityAccess, so a pending result from the network being
	// left cannot reopen the window on the network just entered, and a NEWER same-epoch success
	// clears it. See noteHTTP3TunnelAmbiguous / clearHTTP3TunnelAmbiguous.
	http3TunnelAmbiguousUntil atomic.Int64
	// http3TunnelAmbiguityAttempt is the attempt id that last changed the window.
	http3TunnelAmbiguityAttempt uint64
	// networkEpoch increments on every ResetConnections. A capability observed by an attempt
	// that STARTED before the reset belongs to the network being left; storing it afterwards
	// would make the new network skip a version that works there.
	networkEpoch atomic.Uint64
	// capabilityAccess makes "is this observation still current?" and its store one
	// transaction, so a reset cannot land between the two.
	capabilityAccess sync.Mutex
	// tcpFallbackDiagnostic explains why the TCP fallback CANNOT work for this client because the
	// configuration itself makes it impossible. Empty means the configuration does not stand in
	// the way. See tcpFallbackDiagnostic.
	tcpFallbackDiagnostic string
}

func NewClientWithTLS(ctx context.Context, logger logger.ContextLogger, outboundDialer N.Dialer, serverOptions option.ServerOptions, tlsOptions option.OutboundTLSOptions, options ClientOptions) (*Client, error) {
	// The HTTP outbound and the MASQUE client both arrive here with options that
	// may have been built in code rather than decoded from JSON. Reject an
	// unrepresentable ceiling before the H3 transport narrows it: 65536 would
	// become 0 and silently remove the cap.
	if err := option.ValidateQUICOptions(options.HTTP2Options, options.HTTP3Options); err != nil {
		return nil, err
	}
	if options.Version == 3 && !tlsOptions.Enabled {
		return nil, C.ErrTLSRequired
	}
	alpnIsDefault := tlsOptions.Enabled && len(tlsOptions.ALPN) == 0
	if alpnIsDefault {
		if options.Version == 1 {
			tlsOptions.ALPN = []string{"http/1.1"}
		} else {
			tlsOptions.ALPN = []string{http2.NextProtoTLS, "http/1.1"}
		}
	}
	var err error
	options.Dialer, err = tls.NewDialerFromOptions(ctx, logger, outboundDialer, serverOptions.Server, tlsOptions)
	if err != nil {
		return nil, err
	}
	if options.Version >= 2 && (alpnIsDefault || slices.Contains(tlsOptions.ALPN, "http/1.1")) {
		http1TLSOptions := tlsOptions
		http1TLSOptions.ALPN = []string{"http/1.1"}
		options.HTTP1Dialer, err = tls.NewDialerFromOptions(ctx, logger, outboundDialer, serverOptions.Server, http1TLSOptions)
		if err != nil {
			return nil, err
		}
	}
	if options.Version == 3 {
		if alpnIsDefault {
			tlsOptions.ALPN = []string{"h3"}
		}
		options.TLSConfig, err = tls.NewClient(ctx, logger, serverOptions.Server, tlsOptions)
		if err != nil {
			return nil, err
		}
	}
	// The Box's QUIC receive-window policy, read from the context the Box built this client in.
	// This is the ONE entry point with a context, so it is the only place that can resolve it; the
	// HTTP/3 client reads the two fields instead of taking a context of its own.
	options.quicWindows, options.hasQUICWindows = quicpolicy.FromContext(ctx)
	options.RawDialer = outboundDialer
	options.Server = serverOptions.Build()
	if options.Authority == "" {
		var defaultPort uint16 = 80
		if tlsOptions.Enabled {
			defaultPort = 443
		}
		host := options.Server.AddrString()
		if tlsOptions.Enabled && tlsOptions.ServerName != "" {
			host = tlsOptions.ServerName
		}
		options.Authority = badhttp.FormatHostPort(host, options.Server.Port, defaultPort)
	}
	options.lifecycleLogger = logger
	client, err := NewClient(options)
	if err != nil {
		return nil, err
	}
	if client.version == 3 {
		client.tcpFallbackDiagnostic = tcpFallbackDiagnostic(tlsOptions, alpnIsDefault)
	}
	return client, nil
}

// tcpFallbackDiagnostic explains a configuration that makes the H3 -> TCP fallback impossible.
//
// # What it is about
//
// `tls.alpn` is the list of protocols THIS CLIENT offers. An empty list means "derive per
// version": NewClientWithTLS gives the TCP dialer h2 + http/1.1 and the QUIC configuration h3. A
// non-empty list is a user constraint and is used on BOTH sides. So `alpn: ["h3"]` configures a
// client that can only ever speak HTTP/3: when UDP is blocked there is no protocol left to
// negotiate over TCP, and the server's no_application_protocol alert is the symptom rather than
// the cause.
//
// # Why the client does not "fix" it by adding h2
//
// An explicit ALPN list exists to bound what this client offers on the wire. Adding h2 to it
// would widen that bound silently, against the configuration, on every TCP attempt. The
// constraint is therefore kept, and the fallback reports why it cannot exist instead of handing
// the caller a TLS alert from a handshake that could never have succeeded.
func tcpFallbackDiagnostic(tlsOptions option.OutboundTLSOptions, alpnIsDefault bool) string {
	if !tlsOptions.Enabled || alpnIsDefault {
		return ""
	}
	if slices.Contains(tlsOptions.ALPN, http2.NextProtoTLS) || slices.Contains(tlsOptions.ALPN, "http/1.1") {
		return ""
	}
	return E.New("tls.alpn offers no HTTP/2 or HTTP/1.1 protocol for the TCP fallback (alpn: ",
		strings.Join(tlsOptions.ALPN, ","), "); clear tls.alpn to let the client derive the list per HTTP version, "+
			"or include \"h2\"").Error()
}

// fallbackUnavailableError names the configuration problem in front of the H3 error that made the
// client reach for the TCP path.
func fallbackUnavailableError(cause error, diagnostic string) error {
	if cause != nil {
		return E.Cause(cause, "HTTP/3 failed and the TCP fallback is unavailable: ", diagnostic)
	}
	return E.New("the TCP fallback is unavailable: ", diagnostic)
}

func NewClient(options ClientOptions) (*Client, error) {
	client := &Client{
		lifecycleLogger:        options.lifecycleLogger,
		dialer:                 options.Dialer,
		http1Dialer:            options.HTTP1Dialer,
		server:                 options.Server,
		authorityOverride:      options.Authority,
		path:                   options.Path,
		headers:                options.Headers.Clone(),
		version:                options.Version,
		disableVersionFallback: options.DisableVersionFallback,
	}
	if client.headers != nil {
		client.host = client.headers.Get("Host")
		client.headers.Del("Host")
	}
	if client.host != "" && client.path != "" {
		return nil, E.New("Host header and path are not allowed at the same time")
	}
	client.version = ResolveVersion(client.version, client.path, client.host)
	if client.version >= 2 && (client.path != "" || client.host != "") {
		return nil, E.New("path and Host header are only supported by HTTP/1")
	}
	if client.dialer == nil {
		client.dialer = N.SystemDialer
	}
	if client.http1Dialer == nil {
		client.http1Dialer = client.dialer
	}
	if dialer, isTLSDialer := options.Dialer.(tlsDialer); isTLSDialer && client.version >= 2 {
		client.tlsDialer = dialer
		http2Transport, err := httpclient.ConfigureHTTP2Transport(options.HTTP2Options)
		if err != nil {
			return nil, err
		}
		http2Transport.DisableCompression = true
		client.http2Transport = http2Transport
	} else if client.version == 2 && options.DisableVersionFallback {
		return nil, E.New("HTTP/2 requires TLS")
	}
	if client.version == 3 && NewHTTP3Client == nil {
		return nil, C.ErrQUICNotIncluded
	}
	if options.Username != "" {
		client.authorization = "Basic " + base64.StdEncoding.EncodeToString([]byte(options.Username+":"+options.Password))
	}
	if client.version == 3 {
		http3, err := NewHTTP3Client(options, client.authorization)
		if err != nil {
			return nil, err
		}
		client.http3 = http3
		// Give the HTTP/3 client the same logger for lifecycle tracing only. It is optional:
		// an implementation that does not accept one simply does not trace.
		if tracer, isTracer := http3.(http3LifecycleTracer); isTracer {
			tracer.SetLifecycleLogger(options.lifecycleLogger)
		}
		// A tunnel that completed CONNECT over H3 can still turn out to be unable to carry the
		// CONNECT-IP minimum link MTU in its DATAGRAM frames. That is evidence about the H3
		// carrier after its setup already succeeded; feed it into the same remembered verdict so
		// the next setup can use HTTP/2 capsules instead of reopening a geometry-incapable H3
		// session forever. The concrete client forwards this only for its CURRENT connection.
		if observer, isObserver := http3.(interface{ setTunnelGeometryFailureHandler(func()) }); isObserver {
			observer.setTunnelGeometryFailureHandler(func() {
				if client.disableVersionFallback {
					// Strict mode forbids every fallback, including the
					// remembered one. A geometry report from an H3 carrier
					// must not arm the broken verdict: that would make the
					// next tunnel setup skip H3 and use HTTP/2 even though
					// DisableVersionFallback is true. Leave the verdict
					// untouched so a strict retry still attempts H3.
					return
				}
				client.markHTTP3Broken(client.beginHTTP3Attempt())
			})
		}
		// Record the authority this connection is authenticated for. The generic request
		// path validates against it, so an authenticated connection cannot be used to
		// reach an origin its certificate does not cover.
		client.http3Authority = client.authorityOverride
		if client.http3Authority == "" {
			client.http3Authority = options.Server.String()
		}
	}
	return client, nil
}

func ResolveVersion(version int, path string, host string) int {
	if version != 0 {
		return version
	}
	if path != "" || host != "" {
		return 1
	}
	return 2
}

// MultiplexEnabled reports whether this client can carry more than one logical stream on a
// connection: HTTP/3, or HTTP/2 when the TLS dialer and the HTTP/2 support are present.
func (c *Client) MultiplexEnabled() bool {
	return c.http3Available() || (c.tlsDialer != nil && !c.http2Unsupported.Load())
}

func (c *Client) http3Available() bool {
	return c.http3BaseAvailable() && !c.http3ExtendedConnectUnsupported.Load()
}

// http3BaseAvailable reports whether the HTTP/3 TRANSPORT may be used here, without consulting the
// extended-CONNECT capability memory.
//
// The memory answers "can this server carry a :protocol CONNECT"; it says nothing about an ordinary
// CONNECT (RFC 9114 §4.4), which stays legal on an HTTP/3 server that never advertised
// SETTINGS_ENABLE_CONNECT_PROTOCOL. The plain path therefore consults this, and only the extended
// path consults http3Available.
func (c *Client) http3BaseAvailable() bool {
	if c.http3 == nil {
		return false
	}
	brokenUntil := c.http3Broken.Load()
	return brokenUntil == 0 || time.Now().UnixNano() >= brokenUntil
}

// observeHTTP3ExtendedConnectUnsupported remembers that HTTP/3 cannot carry a CONNECT at this
// authority, but only if the observation belongs to the network that is still current.
func (c *Client) observeHTTP3ExtendedConnectUnsupported(networkEpoch uint64, attempt uint64) {
	c.capabilityAccess.Lock()
	if c.networkEpoch.Load() == networkEpoch {
		c.http3ExtendedConnectUnsupported.Store(true)
	}
	c.capabilityAccess.Unlock()
	// The attempt reached a conclusion, so it must consume its ordering slot even when the
	// observation was superseded: a later outcome has to be newer than this one.
	c.noteHTTP3CapabilityVerdict(attempt)
}

// observeHTTP2ExtendedConnectUnsupported is the HTTP/2 half of the same rule.
//
// The marker used to be written when the H2 CONNECT returned, with nothing tying it to the
// network the attempt started on. A tunnel that spent the network change inside the H2
// handshake could therefore land its "H2 cannot do extended CONNECT" verdict AFTER
// ResetConnections had cleared it, and every later tunnel setup skipped a perfectly usable
// HTTP/2 path in favour of HTTP/1.1.
func (c *Client) observeHTTP2ExtendedConnectUnsupported(networkEpoch uint64) {
	c.capabilityAccess.Lock()
	defer c.capabilityAccess.Unlock()
	if c.networkEpoch.Load() != networkEpoch {
		return
	}
	c.http2ExtendedConnectUnsupported.Store(true)
}

// noteHTTP3CapabilityVerdict consumes this attempt's ordering slot without charging the failure
// ladder: the transport answered, it just cannot do what the request needed.
func (c *Client) noteHTTP3CapabilityVerdict(attempt uint64) {
	c.http3VerdictMu.Lock()
	defer c.http3VerdictMu.Unlock()
	c.claimHTTP3Outcome(attempt)
}

// beginHTTP3Attempt issues the sequence number that stamps one HTTP/3 attempt.
//
// It is taken BEFORE the attempt is made, so "newer" means "started later" rather than "reported
// later". That is the ordering the verdict needs: an attempt that started earlier describes an
// earlier moment, and if a later attempt has already succeeded, the earlier one's failure is
// evidence about a condition that is over.
func (c *Client) beginHTTP3Attempt() uint64 {
	return c.http3Attempt.Add(1)
}

// claimHTTP3Outcome reports whether this attempt's outcome is still the newest observation, and
// records it if so.
//
// # Why the verdict has to be ordered at all
//
// markHTTP3Broken and clearHTTP3Broken used to act on arrival order, and arrival order is not
// attempt order. Two dials can be in flight across the attempt boundary -- the HTTP/3 client
// serialises the handshake, but a dial that has already returned from its attempt and one that is
// about to make one are independent goroutines -- so an attempt that started first can report
// last. A stale failure then arms the verdict directly on top of a newer success, pinning the
// client to the fallback transport for the backoff window (and charging an escalation step, so up
// to the ceiling) on the strength of a condition the success already disproved. The mirror case
// is just as wrong: a stale success clears a newer failure, so a client that has just watched
// HTTP/3 fail pays a failed attempt on every dial.
//
// # Why the claim is a compare-and-swap loop rather than a mutex
//
// This is on the dial path, and a mutex here would serialise the decision of every H3 dial behind
// every other one. One atomic load and, at most, one CAS is the whole cost, and the loop only
// spins when a genuinely concurrent outcome lands between the load and the store.
//
// # What it does not do
//
// It never refuses an outcome that is NEWER than the last one recorded, so the memory is not
// weakened: a failure that happens after the last success is still remembered, at the initial
// step. It only refuses outcomes that a newer attempt has already superseded.
func (c *Client) claimHTTP3Outcome(attempt uint64) bool {
	for {
		recorded := c.http3Outcome.Load()
		if attempt <= recorded {
			return false
		}
		if c.http3Outcome.CompareAndSwap(recorded, attempt) {
			return true
		}
	}
}

// noteHTTP3AmbiguousOutcome consumes the outcome slot for an attempt that proved the QUIC
// connection came up but did not complete the tunnel before its window.
//
// It deliberately leaves the verdict untouched: a slow application response is not evidence of
// transport failure, and it is not proof of health either. Claiming keeps the newest-attempt
// ordering, so an older attempt that failed at the transport layer cannot arm the memory after
// this newer observation; clearing the verdict would claim more than was proved.
func (c *Client) noteHTTP3AmbiguousOutcome(attempt uint64) {
	c.http3VerdictMu.Lock()
	defer c.http3VerdictMu.Unlock()
	c.claimHTTP3Outcome(attempt)
}

// resetHTTP3Verdict marks every attempt issued so far as stale AND clears the verdict, as one
// transaction.
//
// A network transition is the case this exists for: an attempt that was in flight against the
// network being LEFT belongs to that network, so its outcome is not evidence about the one just
// entered. Without this, ResetConnections clears the verdict and the abandoned attempt immediately
// re-arms it, charging the first dial on the new path for the old path's failure.
//
// # Why the supersede and the clear cannot be two statements
//
// They were, and the isolation between them is exactly what let an abandoned attempt through:
// MEASURED, an old failure re-armed the verdict after a real ResetConnections had cleared it in
// 1758 of 200000 iterations. Superseding only rejects outcomes that have not yet CLAIMED; an
// outcome that claimed just before the supersede and stores just after it is not rejected by
// anything, so the clear has to happen inside the same critical section as the supersede.
func (c *Client) resetHTTP3Verdict() {
	c.http3VerdictMu.Lock()
	defer c.http3VerdictMu.Unlock()
	c.claimHTTP3Outcome(c.http3Attempt.Load())
	c.http3Broken.Store(0)
	c.http3Backoff.Store(0)
}

// markHTTP3Broken records a failed HTTP/3 attempt and advances the backoff schedule by one step.
//
// `attempt` is the sequence number beginHTTP3Attempt issued for the attempt being reported. An
// outcome that a newer attempt has already superseded is refused: see claimHTTP3Outcome.
//
// # One failing event, one step
//
// The step is CLAIMED, once, by a compare-and-swap on the deadline. The dial that finds the memory
// unarmed -- or expired -- escalates; every other dial that failed in the same event finds a
// window already open, and its failure is already covered by that window.
//
// The claim is what makes this a memory of EVENTS rather than of DIALS. Without it the
// read-modify-write ran once per failing dial, so a burst of parallel dials met one transient
// failure and multiplied the schedule by 2^N in the same instant: sixteen parallel dials -- a page
// load, a reconnect storm, anything after one blip on the UDP path -- landed on the five-minute
// ceiling straight away. A single fast failure then read as "HTTP/3 has been down for minutes",
// and because every later burst repeated it, the ceiling stayed pinned for the life of the client.
// That is the outcome this memory exists to bound, not to manufacture.
//
// A failure that arrives while a window is open is deliberately NOT charged again: it cannot be
// distinguished from the failure that opened the window, and charging one event twice is the
// direction that strands the caller on HTTP/2.
func (c *Client) markHTTP3Broken(attempt uint64) {
	// The claim and the effect are one transaction: see http3VerdictMu.
	c.http3VerdictMu.Lock()
	defer c.http3VerdictMu.Unlock()
	if !c.claimHTTP3Outcome(attempt) {
		return
	}
	now := time.Now()
	brokenUntil := c.http3Broken.Load()
	if brokenUntil != 0 && now.UnixNano() < brokenUntil {
		// The failure that armed this window is still being remembered: this one belongs to the
		// same event, and the window already covers it.
		return
	}
	next := http3BrokenBackoffInitial
	if previous := time.Duration(c.http3Backoff.Load()); previous != 0 {
		next = min(previous*2, http3BrokenBackoffMax)
	}
	if !c.http3Broken.CompareAndSwap(brokenUntil, now.Add(next).UnixNano()) {
		// Another dial claimed this event first; the window it armed is the one that is
		// remembered, and this failure is covered by it.
		return
	}
	c.http3Backoff.Store(int64(next))
}

// clearHTTP3Broken discards the verdict for a successful HTTP/3 attempt.
//
// `attempt` is the sequence number beginHTTP3Attempt issued. A success that a NEWER attempt has
// already superseded does not clear the verdict, for the reason given on claimHTTP3Outcome: the
// newer attempt is the more recent observation of the path, and the older one cannot speak for it.
func (c *Client) clearHTTP3Broken(attempt uint64) {
	// The claim and the effect are one transaction: see http3VerdictMu.
	c.http3VerdictMu.Lock()
	defer c.http3VerdictMu.Unlock()
	if !c.claimHTTP3Outcome(attempt) {
		return
	}
	c.http3Broken.Store(0)
	c.http3Backoff.Store(0)
}

func (c *Client) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	started := time.Now()
	conn, err := c.dialContext(ctx, network, destination)
	// The HTTP tunnel is a protocol-depth stage of a diagnostic dial: a proxy that ANSWERED the
	// CONNECT and said no is a different fact from a tunnel that never got a reply, and the peer
	// answer is a typed error here (`peerResponded`), not something parsed back out of a message.
	adapter.RecordDiagnoseStage(ctx, httpTunnelStage(started, err))
	return conn, err
}

// httpTunnelStage renders one CONNECT attempt, whichever HTTP version carried it.
func httpTunnelStage(started time.Time, err error) adapter.DiagnoseStage {
	stage := adapter.DiagnoseStage{
		Stage:      adapter.DiagnoseStageHTTP,
		Status:     adapter.DiagnoseStageStatusOK,
		Code:       adapter.DiagnoseCodeHTTPTunnelOK,
		Detail:     "the proxy accepted the tunnel",
		DurationMs: adapter.DiagnoseStageDuration(started),
	}
	if err == nil {
		return stage
	}
	stage.Status = adapter.DiagnoseStageStatusFailed
	stage.Detail = err.Error()
	switch {
	case peerResponded(err):
		// The proxy answered. Its answer was "no", and the error carries which refusal it was.
		stage.Code = adapter.DiagnoseCodeHTTPTunnelRefused
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		stage.Code = adapter.DiagnoseCodeHTTPTunnelCancelled
	default:
		stage.Code = adapter.DiagnoseCodeHTTPTunnelFailed
	}
	return stage
}

func (c *Client) dialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if c.closed.Load() {
		return nil, net.ErrClosed
	}
	// The epoch an observation belongs to. Anything learned by this dial is only stored if the
	// network it started on is still the current one; see observeHTTP3ExtendedConnectUnsupported.
	networkEpoch := c.networkEpoch.Load()
	switch N.NetworkName(network) {
	case N.NetworkTCP:
	case N.NetworkUDP:
		return nil, os.ErrInvalid
	default:
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
	var http3AttemptErr error
	if c.http3BaseAvailable() {
		// The sequence number is taken BEFORE the attempt, so an outcome is judged against the
		// newest attempt STARTED rather than the one that happened to report last. See
		// claimHTTP3Outcome.
		http3Attempt := c.beginHTTP3Attempt()
		// The H3 attempt gets its OWN window, not the caller's whole dial budget; see
		// http3EstablishTimeout. context.WithTimeout resolves to the EARLIER of this window and
		// the caller's deadline, so a caller with less time than the window is not delayed by it.
		//
		// When a TCP fallback exists, the window is capped at half of the caller's remaining
		// budget: an HTTP/3 handshake that never completes must not consume the whole deadline, or
		// the fallback the caller asked for has no time left to run. This is computed HERE because
		// this is the only point where both the caller's deadline and the window are still visible -
		// inside the HTTP/3 client the context has already been narrowed to the window, and halving
		// that narrows it twice (10 s budget -> 3 s window -> 1.5 s, which was a real defect).
		probeBudget := h3ProbeBudget(ctx, c.http3FallbackAvailable())
		probeCtx, cancelProbe := context.WithTimeout(ctx, probeBudget)
		conn, err := c.http3.DialContext(probeCtx, destination)
		http3AttemptErr = err
		probeExpired := probeCtx.Err() != nil
		cancelProbe()
		if err == nil {
			c.clearHTTP3Broken(http3Attempt)
			return conn, nil
		}
		// The CALLER gave up, or the core is closing. That is a local lifecycle event: it is not
		// evidence about H3 and it is not a reason to fall back - the user is gone, and starting an
		// H2 dial for them would be work nobody is waiting for.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// This process's admission policy, not the peer, ended the attempt: the creation was
		// still waiting for a permit when the H3 window expired, so no UDP socket was ever
		// opened. The error is the gate's local outcome, and it is returned as it is. Charging
		// it to the H3 verdict would demote a healthy authority to HTTP/2 for the length of the
		// backoff, and falling back would start a TCP dial for a creation this process just
		// refused; the caller's own retry policy owns what happens next. A REAL QUIC handshake
		// timeout has no such marker and still reaches the classification below.
		if errors.Is(err, errHTTP3AdmissionDeferred) {
			return nil, err
		}
		// Strict mode is checked BEFORE the failure is classified, and it covers EVERY way H3 can
		// fail - including running out of the window above.
		//
		// The check used to sit inside `if !probeExpired`, so a window expiry skipped it and fell
		// through to HTTP/2 while also arming the H3-broken memory; the next dial then saw H3 as
		// unavailable and went to HTTP/2 as well. A configuration that said "do not fall back to
		// another HTTP version" fell back on that dial and on every dial during the backoff.
		//
		// Nothing is armed here either, for the same reason: arming the memory is itself a fallback,
		// because it makes the next dial skip H3.
		//
		// This is a user-facing option on two config surfaces (the MASQUE client and the plain HTTP
		// outbound), so "strict" has to mean strict rather than "strict except when it matters".
		if c.disableVersionFallback {
			if probeExpired {
				// A window expiry surfaces as the probe context's own deadline, which would be
				// indistinguishable from the caller's deadline at the call site. Name the cause.
				return nil, E.Cause(err, "HTTP/3 attempt exceeded ", http3EstablishTimeout)
			}
			return nil, err
		}
		// An attempt that merely ran out of its window is still an attempt that did not work.
		// Returning that error would hand a QUIC timeout to the caller and never try H2, which is
		// the opposite of what the window is for.
		if errors.Is(err, errHTTP3ExtendedConnectUnsupported) {
			// The transport answered, and the answer is "not this protocol for CONNECT". That
			// is remembered as a capability (sticky, per network) instead of charging the
			// failure ladder, and it still falls back so this dial can succeed.
			c.observeHTTP3ExtendedConnectUnsupported(networkEpoch, http3Attempt)
		} else if peerResponded(err) {
			// The proxy answered this CONNECT. Our own window expiring in the same instant does
			// not change the answer, and a second CONNECT over HTTP/2 would duplicate a request
			// the peer already handled.
			return nil, err
		} else if c.closed.Load() {
			// The generation bump that made this look superseded came from OUR OWN Close, not
			// from a network change. Continuing on the TCP path would dial for a request nobody
			// is waiting for and report a peer fault that never happened.
			return nil, errHTTP3ClientClosed
		} else if errors.Is(err, errHTTP3DialSuperseded) {
			// The dial belongs to the network being left. This call continues on the new
			// network's TCP path; nothing is remembered about the peer.
		} else if errors.Is(err, errHTTP3RequestRejected) {
			// The peer explicitly did not process the CONNECT: a TCP attempt cannot duplicate it.
		} else if httpclient.IsH3GracefulShutdown(err) {
			// The endpoint is draining HTTP/3 connections and the one replacement
			// connection was refused for new streams too. Nothing was written, so a
			// TCP attempt cannot duplicate anything. A planned shutdown is not a
			// transport failure: falling back is right, but the degradation ladder
			// must not advance, or every restart would pin the next five minutes to
			// HTTP/2. The predicate is shared with common/httpclient so its own ladder
			// cannot charge the same event (M2-05).
		} else if errors.Is(err, errHTTP3PreSend) {
			// Nothing was written, so the CONNECT cannot have reached the peer: a TCP attempt is
			// safe. Our own window expiring is not a transport verdict either.
		} else if errors.Is(err, errHTTP3ResponsePending) {
			// The request header went out and the response did not arrive. The proxy may already
			// have opened the tunnel; repeating the CONNECT on another version would duplicate it.
			return nil, err
		} else if errors.Is(err, errHTTP3ClientClosed) {
			// WE closed the client. A shutdown is not a verdict about the peer, and a
			// fallback cannot serve a request nobody is waiting for: return it.
			return nil, err
		} else if !probeExpired && !errors.Is(err, ErrHTTP3Unavailable) {
			return nil, err
		} else {
			c.markHTTP3Broken(http3Attempt)
		}
	}
	if c.tcpFallbackDiagnostic != "" {
		// The configuration itself leaves no protocol for the TCP side, so the fallback cannot
		// exist on this network. Say that instead of reporting a TLS alert from a handshake that
		// could never have succeeded.
		return nil, fallbackUnavailableError(http3AttemptErr, c.tcpFallbackDiagnostic)
	}
	if c.tlsDialer != nil && !c.http2Unsupported.Load() {
		clientConn, conn, err := c.acquireHTTP2(ctx)
		if err != nil {
			return nil, err
		}
		if clientConn != nil {
			if testHookHTTP2BeforeDispatch != nil {
				testHookHTTP2BeforeDispatch(clientConn)
			}
			tunnel, connectErr := c.connectHTTP2(ctx, clientConn, destination)
			if connectErr == nil {
				return tunnel, nil
			}
			if !isHTTP2DispatchRejection(connectErr) {
				return nil, connectErr
			}
			// The peer retired this connection after the slot was reserved on it and before the
			// CONNECT could be accepted. The stream was never created, so this call may spend its
			// remaining budget on one fresh connection; a second rejection is the peer's answer.
			c.retireHTTP2Conn(clientConn)
			retryConn, retryRaw, retryErr := c.acquireHTTP2(ctx)
			if retryErr != nil {
				return nil, connectErr
			}
			if retryConn != nil {
				return c.connectHTTP2(ctx, retryConn, destination)
			}
			if retryRaw != nil {
				// The fresh connection did not negotiate HTTP/2: it is the same shape the ordinary
				// path falls back on, so use it (or release it) rather than losing the dial.
				if c.disableVersionFallback {
					retryRaw.Close()
					return nil, connectErr
				}
				return c.connectAndClose(ctx, retryRaw, destination)
			}
			return nil, connectErr
		}
		if c.disableVersionFallback {
			conn.Close()
			return nil, ErrHTTP2Unsupported
		}
		return c.connectAndClose(ctx, conn, destination)
	}
	conn, err := c.http1Dialer.DialContext(ctx, N.NetworkTCP, c.server)
	if err != nil {
		return nil, err
	}
	return c.connectAndClose(ctx, conn, destination)
}

// HTTP3Verdict is the remembered HTTP/3 failure ladder together with the network generation it
// belongs to.
//
// The three values are ONE fact, which is why they are returned together: BrokenUntil and Backoff
// are the memory this client carries, and NetworkEpoch is the generation they describe. A caller
// that reads them separately can observe a window from the generation it has just left.
type HTTP3Verdict struct {
	// BrokenUntil is when HTTP/3 may be attempted again; the zero value means "no verdict".
	BrokenUntil time.Time
	// Backoff is the current ladder step: the length the last armed window was given.
	Backoff time.Duration
	// NetworkEpoch advances once per ResetConnections, so it counts the network transitions this
	// client has observed.
	NetworkEpoch uint64
}

// HTTP3Verdict reports the remembered HTTP/3 verdict for the current network generation.
//
// It is a DIAGNOSTIC surface, not a decision one: the dial path reads the same fields directly, and
// nothing here may be used to decide whether to try HTTP/3. It exists because "a remembered verdict
// must not outlive the network it described" is a CROSS-LAYER invariant - the clearing happens in
// ResetConnections, the trigger is another layer's network transition (protocol/masque's generation
// gate), and only a caller that holds both ends can assert they compose. See
// protocol/masque/generation_recovery_test.go.
func (c *Client) HTTP3Verdict() HTTP3Verdict {
	brokenUntil := c.http3Broken.Load()
	if brokenUntil == 0 {
		return HTTP3Verdict{NetworkEpoch: c.networkEpoch.Load()}
	}
	return HTTP3Verdict{
		BrokenUntil:  time.Unix(0, brokenUntil),
		Backoff:      time.Duration(c.http3Backoff.Load()),
		NetworkEpoch: c.networkEpoch.Load(),
	}
}

// CloseIdleConnections drops the idle HTTP/2 connections. It is the trim action the reference
// walk calls on an unreferenced outbound: it never dials and never closes a connection carrying a
// stream. HTTP/3 has no idle-only API and is deliberately untouched.
func (c *Client) CloseIdleConnections() {
	c.http2Access.Lock()
	defer c.http2Access.Unlock()
	kept := c.http2Conns[:0]
	for _, clientConn := range c.http2Conns {
		if clientConn.idle() {
			clientConn.Close()
			continue
		}
		kept = append(kept, clientConn)
	}
	c.http2Conns = kept
	// Retired connections are trimmed on the same rule: idle ones go, ones still carrying a stream
	// stay until the stream ends.
	c.sweepRetiredHTTP2Locked()
}

func (c *Client) closeHTTP2Locked() {
	for _, clientConn := range c.http2Conns {
		clientConn.Close()
	}
	c.http2Conns = nil
	// A retired connection is still this client's to close: retireHTTP2Conn took it out of the pool,
	// and without this sweep nothing would ever release it.
	c.closeRetiredHTTP2Locked()
}

func (c *Client) ResetConnections() {
	// The epoch moves FIRST and the capability memories are cleared inside the same critical
	// section, so an observation that started on the network being left cannot land after the
	// clear. http2Unsupported is written under http2Access (acquireHTTP2 holds it for the whole
	// attempt), but it is cleared here with the others because the epoch it belongs to also
	// moved.
	c.capabilityAccess.Lock()
	c.networkEpoch.Add(1)
	c.http2Unsupported.Store(false)
	c.http2ExtendedConnectUnsupported.Store(false)
	c.http3ExtendedConnectUnsupported.Store(false)
	c.http3TunnelAmbiguousUntil.Store(0)
	c.http3TunnelAmbiguityAttempt = 0
	// The pool is cleared INSIDE the same critical section as the epoch bump, so a dial that
	// finishes concurrently either lands in the pool before this clear (and is cleared) or sees
	// the new epoch and is discarded. Taking http2Access here can wait for a reserve, which is a
	// handful of instructions - it never waits for a dial, because dials no longer hold it.
	c.http2Access.Lock()
	c.closeHTTP2Locked()
	c.http2Access.Unlock()
	c.capabilityAccess.Unlock()
	if c.http3 != nil {
		c.http3.ResetConnection()
		// Anything already in flight belongs to the network being left, so it is superseded AND
		// the verdict is cleared inside ONE critical section: see resetHTTP3Verdict. Doing the two
		// as separate statements left a window in which an abandoned attempt re-armed the verdict
		// on the network that was just entered, measured at 1758/200000.
		c.resetHTTP3Verdict()
	}
}

func (c *Client) connect(ctx context.Context, conn net.Conn, destination M.Socksaddr) (net.Conn, error) {
	// The TCP connect has a budget; the CONNECT exchange after it did not. A proxy that accepts the
	// connection and then never answers left ReadResponse blocked until the caller's own context
	// expired - and for a request without a deadline that is forever. SPEC 161 is exactly this shape.
	//
	// The cancel is registered FIRST so that the deferred stop() below (registered later, so it runs
	// earlier) disarms the closer before this cancel runs: otherwise cancelling on the success path
	// would close the tunnel we just established.
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, C.TCPTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stop()
	request := &http.Request{
		Method: http.MethodConnect,
		Header: http.Header{
			"Proxy-Connection": []string{"Keep-Alive"},
		},
	}
	if c.host != "" && c.host != destination.Fqdn {
		request.Host = c.host
		request.URL = &url.URL{Opaque: destination.String()}
	} else {
		request.URL = &url.URL{Host: destination.String()}
	}
	if c.path != "" {
		err := badhttp.URLSetPath(request.URL, c.path)
		if err != nil {
			return nil, err
		}
	}
	maps.Copy(request.Header, buildRequestHeader(c.headers, c.authorization, false))
	err := request.Write(conn)
	if err != nil {
		return nil, E.Cause(err, "write request")
	}
	reader := std_bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return nil, E.Cause(err, "read response")
	}
	if response.StatusCode != http.StatusOK {
		return nil, statusError(response)
	}
	if !stop() {
		return nil, ctx.Err()
	}
	if reader.Buffered() > 0 {
		buffer := buf.NewSize(reader.Buffered())
		_, err = buffer.ReadFullFrom(reader, buffer.FreeLen())
		if err != nil {
			buffer.Release()
			return nil, err
		}
		return bufio.NewCachedConn(conn, buffer), nil
	}
	return conn, nil
}

func buildRequestHeader(headers http.Header, authorization string, originAuthorization bool) http.Header {
	header := headers.Clone()
	if header == nil {
		header = make(http.Header)
	}
	if _, loaded := header["User-Agent"]; !loaded {
		header["User-Agent"] = nil
	}
	if authorization != "" {
		if originAuthorization {
			header.Set("Authorization", authorization)
		} else {
			header.Set("Proxy-Authorization", authorization)
		}
	}
	return header
}

// Close releases the client, and a closed client stops being a dialer.
//
// # Why the closed flag is not decoration
//
// Close is reached from the outbound's composition scope at shutdown and on a configuration
// reload. Before the flag existed, a dial that raced that teardown found `c.http3` non-nil and the
// verdict clear, so it went on to perform a whole QUIC handshake and install a connection on a
// transport that had ALREADY been closed. Nothing owns that connection afterwards: the scope has
// run, so no later Close reaches it, and the socket lives until the process does.
//
// MEASURED on the loopback HTTP/3 stand (h3_churn_stand_test.go,
// TestH3StandCloseDuringChurnIsClean): a tunnel established after Close returned successfully over
// HTTP/3, with no error at all.
//
// The flag is set BEFORE the teardown, so a dial that observes the client as open is either
// already inside a teardown that will reach its connection, or has been refused. It is checked
// first in every entry point that can create a connection, and the error is net.ErrClosed, which
// the route layer already classifies as a closed/canceled lifecycle event rather than a fault.
func (c *Client) Close() error {
	c.closed.Store(true)
	c.http2Access.Lock()
	defer c.http2Access.Unlock()
	c.closeHTTP2Locked()
	if c.http3 != nil {
		c.http3.Close()
	}
	return nil
}

// The ladder's rungs come from the shared HTTP/3 policy, not from local numbers: this client and
// common/httpclient's generic H3 transport observe the same authorities, and a failure must be
// remembered for the same duration by both consumers. The arithmetic stays local because the
// scopes differ (this verdict is per client and reset by a network change; the generic one is per
// authority), but a 60x window divergence between the two was the M2-06 defect.
const (
	http3BrokenBackoffInitial = httpclient.H3BackoffInitial
	http3BrokenBackoffMax     = httpclient.H3BackoffMax
)

// h3ProbeBudget is the window ONE HTTP/3 attempt gets, given the caller's context and whether a TCP fallback exists.
//
//	min(window, remaining/2)   when a fallback exists and the caller has a deadline
//	window                     otherwise
//
// The cap is a RESERVE, not a smaller timeout: it only binds when the caller's budget is tighter than the window, so a
// long budget keeps the full window and a short one still leaves half of itself for the fallback. When no fallback exists
// (explicit h3-only ALPN, or version fallback disabled) nothing is reserved - shortening the attempt there would only
// make a working configuration fail sooner.
func h3ProbeBudget(ctx context.Context, fallbackAvailable bool) time.Duration {
	if !fallbackAvailable {
		return http3EstablishTimeout
	}
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		return http3EstablishTimeout
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return http3EstablishTimeout
	}
	if reserve := remaining / 2; reserve < http3EstablishTimeout {
		return reserve
	}
	return http3EstablishTimeout
}

// http3FallbackAvailable reports whether a TCP fallback can actually be attempted for this client. It is the same
// judgement tcpFallbackDiagnostic makes: version fallback not disabled, and the ALPN list leaves TCP something to
// negotiate. `tcpFallbackDiagnostic` is empty exactly when the configuration does not stand in the way.
func (c *Client) http3FallbackAvailable() bool {
	return !c.disableVersionFallback && c.tcpFallbackDiagnostic == ""
}

// http3EstablishTimeout is the window the HTTP/3 attempt gets inside one dial.
//
// # Why the version fallback needs a bound of its own
//
// The fallback to HTTP/2 exists in the code below, but without a window of its own it is
// unreachable in exactly the failure it was written for. A peer whose UDP path is silently
// blackholed - packets dropped, nothing refused - makes the QUIC handshake wait until the
// CALLER's deadline (15s for a proxied dial, more for a detour), and only then does the code
// reach the H2 branch. The caller has usually given up by then, so the observed behaviour is
// "this node does not work over UDP", not "this node fell back".
//
// A bounded window makes the fallback real, and it costs that window once per backoff period
// rather than once per connection: an expired window marks H3 broken below, exactly as an
// explicit refusal does.
//
// A var rather than a const because it is a tunable that tests shrink, like the two backoff
// bounds above it.
var http3EstablishTimeout = 3 * time.Second

var (
	ErrHTTP2Unsupported = E.New("server does not support HTTP/2")
	ErrHTTP3Unavailable = E.New("HTTP/3 unavailable")
	// errHTTP3ClientClosed means THIS process closed the client while the request
	// was in flight. It is deliberately private and distinct from net.ErrClosed:
	// every quic-go error unwraps to net.ErrClosed whatever its code, so that
	// sentinel cannot tell a shutdown from a peer fault.
	errHTTP3ClientClosed          = E.New("HTTP/3 client closed")
	errExtendedConnectUnsupported = E.New("server does not support HTTP/2 extended CONNECT")
	errExtendedConnectUnavailable = E.New("HTTP/2 extended CONNECT is unavailable in this build: Go 1.27+ requires the badlinkname build tag")
	// errHTTP3ExtendedConnectUnsupported is a capability answer, not a transport failure: the
	// server speaks HTTP/3 but did not advertise SETTINGS_ENABLE_CONNECT_PROTOCOL, so an HTTP/3
	// CONNECT would be a protocol violation. See openConnectStream.
	errHTTP3ExtendedConnectUnsupported = E.New("server does not support HTTP/3 extended CONNECT")
	// errHTTP3DialSuperseded marks a dial that belongs to the network being left. Its result is
	// never installed; the caller continues on the new network.
	errHTTP3DialSuperseded = E.New("the network changed while the HTTP/3 connection was being dialled")
	// errHTTP3PreSend marks an HTTP/3 CONNECT that ended before its request header was written.
	// The peer cannot have processed anything, so another version may be tried.
	errHTTP3PreSend = E.New("HTTP/3 CONNECT ended before the request header was sent")
	// errHTTP3RequestRejected marks a CONNECT the peer EXPLICITLY did not process (RFC 9114
	// H3_REQUEST_REJECTED). Unlike a silent handshake or a lost response, this is proof that a
	// retry on another version cannot duplicate anything.
	errHTTP3RequestRejected = E.New("the peer explicitly did not process the HTTP/3 CONNECT")
	// errHTTP3GracefulShutdown marks an HTTP/3 CONNECT that the endpoint refused for new
	// request streams (RFC 9114 GOAWAY) even on the one replacement connection it is allowed.
	// The request was never written, so another HTTP version may be tried, but a planned
	// shutdown says nothing about HTTP/3 being broken: it must not advance the degradation
	// ladder.
	errHTTP3GracefulShutdown = E.New("the peer is shutting down HTTP/3 connections")
	// errHTTP3AdmissionDeferred marks an HTTP/3 creation that NEVER STARTED because this
	// process's admission policy was still making it wait (or had just refused it) when the
	// attempt's own window expired. The peer was never contacted, so it is deliberately not
	// ErrHTTP3Unavailable: the H3 verdict and the version fallback must both be left alone.
	// See http3ClientImpl.createConn.
	errHTTP3AdmissionDeferred = E.New("HTTP/3 connection creation was deferred by process admission")
)

// peerRespondedError marks an error that IS an answer from the proxy: the CONNECT was received
// and refused with a status, rather than lost on a broken transport.
//
// The distinction is the one requirement 4 of the H3 work is about: a server authentication or
// application rejection, an expired probe window, a retired network and a transport failure have
// different consequences, and only the last two justify trying another version. The wrapper keeps
// the message of the status error unchanged (and unwraps to it), so every existing caller and
// assertion keeps working.
type peerRespondedError struct {
	err error
}

func (e *peerRespondedError) Error() string { return e.err.Error() }

func (e *peerRespondedError) Unwrap() error { return e.err }

// peerResponded reports whether the error is an answer from the proxy rather than a transport
// failure.
func peerResponded(err error) bool {
	var responded *peerRespondedError
	return errors.As(err, &responded)
}

func statusError(response *http.Response) error {
	switch response.StatusCode {
	case http.StatusProxyAuthRequired:
		return &peerRespondedError{err: E.New("authentication required")}
	case http.StatusMethodNotAllowed:
		return &peerRespondedError{err: E.New("method not allowed")}
	default:
		return &peerRespondedError{err: E.New("unexpected status: ", response.Status)}
	}
}

func (c *Client) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, err := c.listenPacket(ctx, destination)
	if err != nil {
		return nil, err
	}
	return deadline.NewPacketConn(bufio.NewNetPacketConn(&boundPacketConn{PacketConn: packetConn, destination: destination.Unwrap()})), nil
}

func (c *Client) listenPacket(ctx context.Context, destination M.Socksaddr) (N.PacketConn, error) {
	// The transport kind is not needed here: this path only needs the stream. It is discarded
	// deliberately rather than plumbed through a caller that has no use for it.
	conn, stream, _, err := c.openTunnel(ctx, tunnelRequest{
		protocol:    connectUDPProtocol,
		url:         connectUDPURL(destination),
		destination: destination,
	})
	if err != nil {
		return nil, err
	}
	if stream != nil {
		return newHTTP3PacketConn(stream, destination, M.Socksaddr{}), nil
	}
	return newCapsuleConn(std_bufio.NewReader(conn), conn, destination), nil
}

var _ N.Dialer = (*Client)(nil)

type boundPacketConn struct {
	N.PacketConn
	destination M.Socksaddr
}

func (c *boundPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	if destination.Unwrap() != c.destination {
		buffer.Release()
		return E.New("connect-udp: destination mismatch: ", destination)
	}
	return c.PacketConn.WritePacket(buffer, destination)
}

func (c *boundPacketConn) NeedAdditionalReadDeadline() bool {
	return true
}

func (c *boundPacketConn) Upstream() any {
	return c.PacketConn
}
