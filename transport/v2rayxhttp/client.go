// Package v2rayxhttp implements the client side of the Xray "XHTTP"
// (a.k.a. "splithttp") v2ray transport for sing-box-lx. It is a lean-native
// implementation written on sing-box/sing primitives and the in-tree
// v2rayhttp HTTP/2 conn helpers, rather than vendoring Xray internals.
// See SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT.
//
// Wire protocol (mirrors Xray-core transport/internet/splithttp):
//
//	A random per-dial session id is generated. Requests target
//	"<path>/<sessionId>" (and, for upload packets, "<path>/<sessionId>/<seq>").
//	Every request carries a random-length X-Padding header in the
//	configured x_padding_bytes range to blur the on-wire size signature.
//
//	stream-one : a single POST whose request body carries client->server
//	             bytes and whose response body carries server->client bytes
//	             (one fully bidirectional HTTP/2 stream). Closest to
//	             httpupgrade; this is the mode "auto" falls back to here.
//	stream-up  : a single streamed POST for the upload direction plus a
//	             separate GET whose response body is the download direction.
//	packet-up  : a GET download stream plus sequential POST upload packets,
//	             each "<path>/<sessionId>/<seq>" carrying one write.
package v2rayxhttp

import (
	"context"
	cryptorand "crypto/rand"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	sHTTP "github.com/sagernet/sing/protocol/http"
	"github.com/sagernet/sing/service"

	"golang.org/x/net/http2"
)

const (
	modeAuto      = "auto"
	modePacketUp  = "packet-up"
	modeStreamUp  = "stream-up"
	modeStreamOne = "stream-one"
)

var _ adapter.V2RayClientTransport = (*Client)(nil)

var _ adapter.IdleConnectionKeeper = (*Client)(nil)

type Client struct {
	ctx        context.Context
	dialer     N.Dialer
	serverAddr M.Socksaddr
	// xmux owns the pool of HTTP connections; every dial takes one from it and
	// releases it when the conn closes (SPECS/TASKS/059).
	xmux         *xmuxManager
	scheme       string
	host         string
	path         string
	mode         string
	headers      http.Header
	paddingRange intRange
	// meta holds the normalized placement/key/method selection (session, seq,
	// uplink-data, X-Padding obfs). Computed once in NewClient.
	meta metaConfig
	// realityEnabled records whether the TLS config is a Reality client config.
	// It drives mode=auto resolution (Reality → stream-one, like Xray).
	realityEnabled bool
	// httpVersion is the HTTP version the pool speaks (lx: SPEC 104). On HTTP/1.1
	// long requests go out with "Connection: close".
	httpVersion httpVersion
	// noGRPCHeader suppresses the default "Content-Type: application/grpc" on
	// streamed-body requests (stream-one, stream-up). See option.NoGRPCHeader.
	noGRPCHeader bool
	// budget is the shared upload-byte pool that every packet-up uplink of this
	// transport draws from (see uplink_budget.go). It is created here, once per
	// Client, because the Client owns the dials, the conns and the xmux pool —
	// the streams whose SUM has to be bounded. Non-packet-up modes ignore it.
	budget *sharedUplinkBudget
	// uploadBudget is the Box-level handle this client was bound to, if any (see
	// packetup_upload_budget.go). budget is its pool; keeping the handle is what lets
	// a Box prove two outbounds share ONE bound rather than two equal ones.
	uploadBudget *UploadBudget
	// The network generation this pool serves (audit Q12). A nil coordinator yields a nil
	// registration and every check is a no-op, which is the previous behaviour for embedders.
	// See generation.go: the hand-out compares the epoch and runs the pool's own reuse boundary.
	coordinator        *runtimecoord.Coordinator
	registration       *runtimecoord.Registration
	removeRegistration func()
}

// creationAdmission bounds one physical HTTP/3 connection creation of this transport.
//
// # Why this seam exists
//
// HTTP/1.1 and HTTP/2 connections are charged through common/tls, because every one of them performs
// its TLS handshake through that dialer. HTTP/3 does not: it calls quic.DialEarlyConn directly on a
// UDP socket, which is a full QUIC handshake and transport state - exactly the expensive creation the
// process budget exists to bound. Before this, an H3 XHTTP route could open as many QUIC connections
// as the demand asked for while the H2 sibling was capped at 32 concurrent creations.
//
// The hook wraps the UDP dial and the handshake only; a reused pooled connection never reaches it.
type creationAdmission func(ctx context.Context, create func(context.Context) error) error

func h3AdmissionFromContext(ctx context.Context) creationAdmission {
	guard := resourceguard.FromContext(ctx)
	if guard == nil {
		return nil
	}
	return func(admitCtx context.Context, create func(context.Context) error) error {
		return guard.AdmitCreation(admitCtx, "xhttp/h3", create)
	}
}

// NewClient builds an XHTTP client transport. The tlsConfig (possibly Reality)
// selects the HTTP version (lx: SPEC 104): HTTP/2 over the TLS dialer by
// default, HTTP/1.1 for tls.alpn ["http/1.1"] and for a cleartext server,
// HTTP/3 over QUIC for tls.alpn ["h3"].
func NewClient(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayXHTTPOptions, tlsConfig tls.Config) (adapter.V2RayClientTransport, error) {
	mode := options.Mode
	if mode == "" {
		mode = modeAuto
	}
	switch mode {
	case modeAuto, modePacketUp, modeStreamUp, modeStreamOne:
	default:
		return nil, E.New("v2ray-xhttp: unknown mode: ", mode)
	}

	paddingRange, err := parseRangeOr(options.XPaddingBytes, "x_padding_bytes", intRange{100, 1000})
	if err != nil {
		return nil, err
	}
	// Xray's GetNormalizedXPaddingBytes treats a range whose upper bound is
	// zero (for example the literal "0") as unset and applies the default.
	// Keeping {0,0} here disabled the padding entirely and a default reference
	// server answered every request with 400 (invalid padding).
	if paddingRange.max == 0 {
		paddingRange = intRange{100, 1000}
	}

	meta, err := normalizeMeta(metaOptions{
		SessionPlacement:     options.SessionPlacement,
		SessionKey:           options.SessionKey,
		SeqPlacement:         options.SeqPlacement,
		SeqKey:               options.SeqKey,
		SessionTable:         options.SessionTable,
		SessionLength:        options.SessionLength,
		UplinkDataPlacement:  options.UplinkDataPlacement,
		UplinkDataKey:        options.UplinkDataKey,
		UplinkChunkSize:      options.UplinkChunkSize,
		UplinkHTTPMethod:     options.UplinkHTTPMethod,
		XPaddingObfsMode:     options.XPaddingObfsMode,
		XPaddingKey:          options.XPaddingKey,
		XPaddingHeader:       options.XPaddingHeader,
		XPaddingPlacement:    options.XPaddingPlacement,
		XPaddingMethod:       options.XPaddingMethod,
		ScMaxEachPostBytes:   options.ScMaxEachPostBytes,
		ScMinPostsIntervalMs: options.ScMinPostsIntervalMs,
		ScMaxInflightPosts:   options.ScMaxInflightPosts,
	}, mode)
	if err != nil {
		return nil, err
	}

	xmuxConfig, err := normalizeXmux(options.Xmux)
	if err != nil {
		return nil, err
	}

	var logger log.ContextLogger
	if logFactory := service.FromContext[log.Factory](ctx); logFactory != nil {
		logger = logFactory.NewLogger("xhttp")
	}
	// Messages go out under the "xhttp" logger tag: "xhttp: <message>".
	warn := func(message string) {
		if logger != nil {
			logger.Warn(message)
		}
	}

	// lx: SPEC 104 — the HTTP version follows tls.alpn, REALITY and the presence
	// of TLS, by Xray's decideHTTPVersion. newConn builds one pooled HTTP
	// connection; XMUX holds several of these and decides which one carries a
	// given stream (SPECS/TASKS/059).
	realityEnabled := tlsConfigIsReality(tlsConfig)
	version := decideHTTPVersion(tlsConfig, realityEnabled)
	admission := h3AdmissionFromContext(ctx)
	var (
		scheme  string
		newConn func() xmuxConn
	)
	switch version {
	case httpVersion3:
		scheme = "https"
		newConn, err = newHTTP3Transport(ctx, dialer, serverAddr, tlsConfig, xmuxConfig.keepAlivePeriod, warn, admission)
		if err != nil {
			return nil, err
		}
	case httpVersion11:
		// Without TLS too: Xray speaks HTTP/1.1 to a cleartext server, and reverse
		// proxies on a cleartext port usually accept nothing else.
		var tlsDialer tls.Dialer
		if tlsConfig == nil {
			scheme = "http"
		} else {
			scheme = "https"
			tlsDialer = tls.NewDialer(dialer, tlsConfig)
		}
		newConn = func() xmuxConn {
			return &http1XmuxConn{transport: newHTTP1Transport(dialer, tlsDialer)}
		}
	default:
		scheme = "https"
		if realityEnabled && realityALPNNeedsH2(tlsConfig.NextProtos()) {
			warn(`REALITY uses HTTP/2, tls.alpn replaced with ["h2"]`)
			tlsConfig.SetNextProtos([]string{http2.NextProtoTLS})
		}
		if len(tlsConfig.NextProtos()) == 0 {
			tlsConfig.SetNextProtos([]string{http2.NextProtoTLS})
		}
		tlsDialer := tls.NewDialer(dialer, tlsConfig)
		newConn = func() xmuxConn {
			// lx: XHTTP Round 2 — the keep-alive period is normalized inside the
			// builder, the way newHTTP3Transport normalizes it for HTTP/3: 0
			// selects the reference's Chrome-equivalent default (45 s) instead of
			// silently disabling pings.
			return &http2XmuxConn{transport: newHTTP2Transport(tlsDialer, xmuxConfig.keepAlivePeriod)}
		}
	}
	if logger != nil {
		logger.Debug("HTTP version ", version)
	}

	var host string
	if options.Host != "" {
		host = options.Host
	} else if tlsConfig != nil && tlsConfig.ServerName() != "" {
		host = tlsConfig.ServerName()
	} else {
		// lx: P3 X03 — the reference's requestURL.Host fallback is the server
		// ADDRESS with no port (splithttp/dialer.go:320-322). Only the browser
		// dialer appends the port (dialer.go:323-328), and this transport has no
		// browser dialer, so host:port here was a client-visible difference on
		// every default-configured node with a non-standard port. An explicit
		// transport `host` (or the TLS SNI) is passed through verbatim, including
		// a port the operator wrote.
		//
		// Address, not Socksaddr.String(): the latter is host:port. An IPv6
		// literal still needs its brackets — removing the port must not produce a
		// Host header no authority parser can read.
		host = serverAddr.AddrString()
		if serverAddr.Addr.Is6() {
			host = "[" + host + "]"
		}
	}

	// Keep the configured path verbatim (only guarantee a leading slash). A
	// trailing slash is load-bearing: reverse proxies (e.g. nginx `location
	// /upload/ {}`) 301-redirect a bare "/upload" to "/upload/", and our download
	// RoundTrip does not follow redirects, so the 301 surfaces as a dial error.
	// The one place the slash must go is stream-one's bare path (empty sessionId),
	// where the Xray server keys the bidirectional branch on an exact bare path —
	// that trim happens locally in applyMeta, not globally here (lx: SPEC 002).
	path := options.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	// lx: P3 X03 — the operator's headers are added through http.Header.Add, which
	// canonicalizes the name exactly as the reference's `header.Add(k, v)` does
	// (splithttp/config.go:59). A raw map assignment kept a lowercase key
	// un-findable by Get, which then made the User-Agent special values invisible
	// and could put TWO User-Agent headers on the wire.
	headers := make(http.Header)
	for key, values := range options.Headers {
		for _, value := range values {
			headers.Add(key, value)
		}
	}
	// lx: P3 X03 — the reference's default Chrome/`fetch` masquerade and the
	// User-Agent special values (common/utils/browser.go TryDefaultHeadersWith).
	// Applied once: the profile strings are process-wide values.
	applyDefaultHeaders(headers)

	xmux := newXmuxManager(xmuxConfig, newConn)
	// The pool's transitions (a connection opened, a connection retired and why)
	// are what is worth observing about XMUX — the pool size itself follows from
	// the config. Debug level, so it costs nothing unless someone is looking.
	// See SPECS/TASKS/059 §8.2.
	if logger != nil {
		xmux.onEvent = func(format string, args ...any) {
			logger.Debug(fmt.Sprintf(format, args...))
		}
	}

	client := &Client{
		ctx:            ctx,
		dialer:         dialer,
		serverAddr:     serverAddr,
		xmux:           xmux,
		scheme:         scheme,
		host:           host,
		path:           path,
		mode:           mode,
		headers:        headers,
		paddingRange:   paddingRange,
		meta:           meta,
		realityEnabled: realityEnabled,
		httpVersion:    version,
		noGRPCHeader:   options.NoGRPCHeader,
		// The per-stream queue bound is the input, not a fixed number: the pool is
		// "four streams' worth" of whatever sc_max_each_post_bytes allows one
		// stream, capped for the aggregate. That keeps one knob meaningful instead
		// of adding a second config surface (there is no option for this yet; if a
		// deployment needs a different aggregate it is a policy change here, not a
		// per-node setting).
		budget: newSharedUplinkBudget(packetUpSharedCapacity(packetUpPendingBound(meta)), packetUpSharedReserve),
	}
	// A Box that wants one bound across its XHTTP outbounds puts a provider in the
	// construction context (WithUploadBudgetProvider); bind here, before any dial, so
	// every stream this client ever opens is charged to the shared ledger. A provider
	// that declines (nil) or a failed bind leaves the client on its own pool, which is
	// the safe direction: two pools bound twice, they never bound less than the sum.
	if provider := uploadBudgetFromContext(ctx); provider != nil {
		if shared := provider.UploadBudgetFor(UploadBudgetSizingFromStats(client.budget.stats())); shared != nil {
			if bindErr := shared.Bind(client); bindErr != nil {
				if logger != nil {
					logger.Warn("v2ray-xhttp: sharing the Box upload budget failed, keeping the per-client pool: ", bindErr)
				}
			}
		}
	}
	// The pool's ownership of the network generation (audit Q12). A nil coordinator - a unit test,
	// an embedder - leaves the registration nil and the hand-out check a no-op.
	client.coordinator = service.FromContext[*runtimecoord.Coordinator](ctx)
	client.registration, client.removeRegistration = generationRegistration(
		client.coordinator, "v2rayxhttp/"+serverAddr.String())
	return client, nil
}

func (c *Client) DialContext(ctx context.Context) (net.Conn, error) {
	startGeneration := c.prepareGeneration()
	sessionID := c.newSessionID()
	// One pooled connection carries this whole dial: both halves of a split mode
	// and every upload POST of packet-up. It is released once, when the conn
	// closes — see releaseOnce in conn.go. getContext may wait out the breaker's
	// backoff window before opening a transport (lx: SPEC 076).
	//
	// The usage slot is acquired BEFORE leaving the selection loop. A client selected just before
	// a network change/trim could otherwise be retired and released, and the old Add(1) would revive
	// a closed transport. acquireUsage refuses a retired client; that client is out of the pool, so
	// the next getContext opens a live one.
	var xmuxClient *xmuxClient
	for {
		selected, err := c.xmux.getContext(ctx)
		if err != nil {
			return nil, err
		}
		if selected.acquireUsage() {
			xmuxClient = selected
			break
		}
		// The client was retired between selection and reservation. It is already closed; remove it
		// from the pool if a close path left it there, so the next get() opens a live client instead
		// of selecting the same retired object again.
		c.xmux.discardRetired(selected)
	}
	// lx: SPEC 077 — one release handle for the whole dial. The conn's Close and
	// fail share it with this error path, so a raise that fails INSIDE the dial
	// (fail already released the slot before the error surfaced here) cannot
	// release twice and drive openUsage negative.
	release := newXmuxRelease(xmuxClient)
	conn, err := c.dialMode(ctx, sessionID, xmuxClient, release)
	if err != nil {
		release.release()
		return nil, err
	}
	// One call, not a compare followed by an acknowledgement: the compare alone leaves the
	// instructions between the two open, and an Advance landing there stamps the NEW epoch on a
	// connection built on the OLD network (v2rayhttp's publishIfCurrent carries the measured case).
	if !c.acknowledgeGenerationIfCurrent(startGeneration) {
		// The connection belongs to a generation that ended while the dial was running. Discard it
		// rather than publish it: acknowledging would claim the pool is current on evidence from the
		// old network. The conn's own release returns the pool slot, so nothing is leaked.
		return c.settleCompletedGeneration(conn, startGeneration)
	}
	return conn, nil
}

// prepareGeneration answers the hand-out question before a dial: has the network moved since this
// pool last served, and if so, run the pool's own reuse boundary.
//
// It is a named step rather than three lines inside DialContext so the rule can be driven directly by
// a test at the same seam the production dial uses (see generation_test.go), without a fake HTTP
// server standing in for the pool.
func (c *Client) prepareGeneration() uint64 {
	// The hand-out is where "this pool belongs to a previous network" must be answered: the listener
	// phase has not run yet, so the pool generation would otherwise still be the one built on the
	// path that just ended. The generation boundary here is the pool's OWN RetireSuspect.
	if c.generationStale() {
		c.retireGeneration()
	}
	return c.currentGeneration()
}

// settleCompletedGeneration discards a connection whose dial crossed a network change. The
// connection is closed (its release returns the pool slot) and a retryable error is returned.
func (c *Client) settleCompletedGeneration(conn net.Conn, startGeneration uint64) (net.Conn, error) {
	_ = conn.Close()
	return nil, staleGenerationError{}
}

func (c *Client) dialMode(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease) (net.Conn, error) {
	switch c.mode {
	case modeAuto:
		// Match Xray's auto resolution (transport/internet/splithttp/dialer.go):
		// Reality → stream-one; otherwise → packet-up (the most broadly compatible
		// mode, live-validated against Xray 3x-ui). Xray also picks stream-up when
		// downloadSettings is present, but we don't support asymmetric transport.
		if c.realityEnabled {
			return c.dialStreamOne(ctx, sessionID, xmuxClient, release)
		}
		return c.dialPacketUp(ctx, sessionID, xmuxClient, release)
	case modePacketUp:
		return c.dialPacketUp(ctx, sessionID, xmuxClient, release)
	case modeStreamUp:
		return c.dialStreamUp(ctx, sessionID, xmuxClient, release)
	case modeStreamOne:
		return c.dialStreamOne(ctx, sessionID, xmuxClient, release)
	default:
		return nil, E.New("v2ray-xhttp: unknown mode: ", c.mode)
	}
}

func (c *Client) Close() error {
	c.xmux.Close()
	// Unregister last: a torn-down pool must never be reached by a later generation sweep.
	if c.removeRegistration != nil {
		c.removeRegistration()
		c.removeRegistration = nil
	}
	return nil
}

// Reset is the network-change action, under the name the V2Ray outbounds look for: a physical
// change resets a transport, it does not close it (see protocol/vless's InterfaceUpdated and
// transport/v2rayquic's Reset).
//
// It is the pool's reuse-boundary action: no pooled connection may carry a NEW stream, idle ones are
// closed now, and one that still carries a stream is drained - it keeps its transport until that
// stream finishes, which is what "healthy old flows drain" means here. Close empties the same pool,
// but it is the lifecycle's final action and it does not start a new pool generation, so the
// inventory could not tell pre-change connections from the ones opened after the change.
func (c *Client) Reset() error {
	c.xmux.RetireSuspect()
	return nil
}

// CloseIdleConnections releases pooled connections that carry no live stream.
//
// It implements adapter.IdleConnectionKeeper, which is how this transport is reached by the runtime
// lifecycle: the VLESS outbound forwards the call, the reference manager forwards that, and the
// memory-trim pass ends here. A network change does NOT come through this - it calls Close and
// retires everything.
//
// This is the TRIM action and it is deliberately weaker than RetireSuspect: it must not be able to
// make the next stream dial a different connection, because a memory pass that did would be a
// reconnect trigger. The reuse boundary uses RetireSuspect.
func (c *Client) CloseIdleConnections() {
	c.xmux.CloseIdleConnections()
}

// RetireSuspect refuses new streams on every pooled connection, closing the ones that carry nothing.
//
// It implements adapter.ReuseSuspect, which is the one capability a pool can have that an idle-only
// release cannot express, and it is reached only by the reuse boundary: the VLESS outbound forwards
// it, and the reference manager calls it instead of CloseIdleConnections for the pools that have it.
// See xmuxManager.RetireSuspect for why a connection with a live stream is drained rather than closed
// and why that is the only action that is neither wrong nor a stall.
func (c *Client) RetireSuspect() {
	c.xmux.RetireSuspect()
}

// SetKeepIdleConnections honours the idle policy.
//
// XHTTP has no "keep one warm connection" mode distinct from its pool, so refusing to keep idle
// connections means the same thing as closing them: release what is not in use, and let the next
// demand dial. Implementing it as a no-op when keep is true is deliberate - there is nothing to
// pre-warm, and pre-warming would be a dial this fork's lifecycle model does not want on a timer.
func (c *Client) SetKeepIdleConnections(keep bool) {
	if !keep {
		c.xmux.CloseIdleConnections()
	}
}

// ResidencyLedger implements adapter.ResidencyLedgerReporter (audit Q15).
//
// The resident objects are the XMUX pool's connections, and the unit says so: it is a CONNECTION,
// not a session and not a stream. A connection is Active while a stream is attached, Idle while
// pooled and unused, Draining after the reuse boundary while its last stream finishes, and
// Terminated once the underlying close actually ran (the pool's Released total). Creating is zero
// because this pool creates a connection synchronously inside get(); there is no window in which an
// allocated connection is neither pooled nor closed.
//
// # Across generations
//
// Generation is the pool's own reuse-boundary counter and RetiredGenerations is one when the
// draining connections were opened before it: that is the cross-generation account the audit asks
// for, and it is why Draining is not subtracted from Live() at the boundary. Close() empties the pool
// without starting a generation, which is why the inventory can tell pre-change connections from the
// ones opened after the change (see RetireSuspect).
//
// The HTTP/2 library's own idle-connection cache is a DIFFERENT owner and is not visible here. That
// limit is stated in the Note rather than hidden, and it is the same boundary xmuxPoolStats
// documents; the ledger is exact for the pool it owns, not for the library's cache.
func (c *Client) ResidencyLedger() adapter.ResidencyLedger {
	if c == nil || c.xmux == nil {
		return adapter.ResidencyLedger{
			Answered: false,
			Note:     "the XMUX pool was not constructed; this transport cannot answer",
		}
	}
	stats := c.xmux.stats()
	retiredGenerations := 0
	if stats.DrainingOldGeneration > 0 {
		retiredGenerations = 1
	}
	return adapter.ResidencyLedger{
		Unit:               adapter.ResidencyUnitConnection,
		Active:             uint64(stats.Active),
		Idle:               uint64(stats.Idle),
		Draining:           uint64(stats.Draining),
		Generation:         stats.Generation,
		RetiredGenerations: retiredGenerations,
		Terminated:         stats.Released,
		Exact:              true,
		Answered:           true,
		Note: "XMUX pooled connections of this transport (unit=connection); Generation is the pool's " +
			"reuse boundary and RetiredGenerations is set when draining connections predate it; the " +
			"HTTP/2 library's internal idle-connection cache is a different owner and is not counted",
	}
}

// baseURL builds a fresh request URL targeting the normalized base path. The
// placement engine (applyMeta) appends session/seq path segments and query params
// as configured; applyXPadding attaches the padding. The base path is set via
// sHTTP.URLSetPath so percent-encoding matches the rest of sing-box.
//
// # A configured QUERY is a query, not path content
//
// XHTTP deployments routinely put a query in the configured path:
//
//	"path": "/?proxyip=192.0.2.62"    the Cloudflare Worker / edgetunnel / relay shape
//	"path": "/base?x=1"
//
// The worker reads that query to pick an upstream, so losing it is losing the relay.
//
// `URLSetPath` is `net/url.(*URL).setPath`, which percent-encodes everything handed to it AS A PATH.
// A `?` is not a legal path character, so a configured query used to arrive as a literal path segment:
//
//	configured   /?proxyip=192.0.2.62
//	URL.Path     /%3Fproxyip=192.0.2.62     (request line: GET /%3Fproxyip=192.0.2.62 HTTP/1.1)
//	URL.RawQuery ""                            an EMPTY query, so the worker sees no `proxyip`
//
// Nothing errors: the request is well formed and the origin answers. That is why the split happens
// BEFORE setPath rather than by repairing the path afterwards - once the `?` is inside Path it is
// already escaped, and `RawQuery` no longer carries the operator's bytes.
//
// The split is `strings.Cut` on the FIRST `?`, which is exactly where a URI's query begins (RFC 3986
// section 3). A `?` inside a query VALUE arrives percent-encoded, so it is already `%3F` by the time
// it is configured and is not a separator here; a `?` inside a path SEGMENT is likewise written
// `%3F`. The query half is assigned to RawQuery verbatim, so the operator's own encoding - including
// deliberate `%20` and an empty `c=` - reaches the wire unchanged and is never re-encoded.
func (c *Client) baseURL() (*url.URL, error) {
	u := &url.URL{
		Scheme: c.scheme,
		Host:   c.serverAddr.String(),
	}
	configuredPath, configuredQuery, hasQuery := strings.Cut(c.path, "?")
	if !strings.HasPrefix(configuredPath, "/") {
		// A bare "?query" with no path is a legal URI reference; it targets "/".
		configuredPath = "/" + configuredPath
	}
	if err := sHTTP.URLSetPath(u, configuredPath); err != nil {
		return nil, E.Cause(err, "parse path")
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	if hasQuery {
		u.RawQuery = configuredQuery
	}
	return u, nil
}

// newRequest constructs an XHTTP request: it builds the base URL, lets the
// placement engine position the sessionID and (packet-up) seqStr, then attaches
// X-Padding. An empty sessionID emits no session metadata (stream-one targets the
// bare path with no sessionId, which is how the server routes the bidirectional
// branch). An empty seqStr emits no seq (stream modes).
func (c *Client) newRequest(ctx context.Context, method, sessionID, seqStr string, body interface{ Read([]byte) (int, error) }) (*http.Request, error) {
	u, err := c.baseURL()
	if err != nil {
		return nil, err
	}
	basePath := u.Path
	request := &http.Request{
		Method: method,
		URL:    u,
		Header: c.headers.Clone(),
		Host:   c.host,
	}
	if request.Header == nil {
		request.Header = make(http.Header)
	}
	c.applyMeta(request, basePath, sessionID, seqStr)
	c.applyXPadding(request)
	if body != nil {
		request.Body = readCloser{body}
	}
	// lx: SPEC 104 — on HTTP/1.1 the long requests (download GET, streamed
	// bodies; no seq) take their own connection, like Xray's DisableKeepAlives
	// client; packet-up upload POSTs (with a seq) stay on keep-alive.
	if c.httpVersion == httpVersion11 && seqStr == "" {
		request.Close = true
	}
	return request.WithContext(ctx), nil
}

// newSessionID returns a cryptographically random session id for one dial. With
// session_table and session_length configured it draws a crypto-random number of characters
// from the alphabet; otherwise it falls back to the dashed v4 UUID form. Session
// IDs group an unauthenticated server-side stream and must not be guessable, so
// both the default UUID and custom alphabets use crypto/rand (unlike the old
// math/rand source, which is not a security primitive).
func (c *Client) newSessionID() string {
	if c.meta.sessionTable == "" {
		return newUUIDSessionID()
	}
	return newRandomSessionID(c.meta.sessionTable, secureSessionLength(c.meta.sessionLength))
}

func newRandomSessionID(table string, length int) string {
	return randomStringFromTable(cryptorand.Reader, table, length)
}

// secureSessionLength draws the configured inclusive length range with
// crypto/rand too, so neither the alphabet characters nor the per-dial length
// use a non-cryptographic source.
func secureSessionLength(r intRange) int {
	if r.max <= r.min {
		return r.min
	}
	span := int64(r.max) - int64(r.min) + 1
	if span <= 0 {
		return r.min
	}
	value, err := cryptorand.Int(cryptorand.Reader, big.NewInt(span))
	if err != nil {
		panic("v2ray-xhttp: crypto/rand: " + err.Error())
	}
	return r.min + int(value.Int64())
}

// randomStringFromTable is the unbiased sampler used for custom alphabets.
// Bytes >= 256-(256%len(table)) are rejected and the rest map by modulo, so
// every alphabet symbol has the same probability (unlike a plain byte%len).
// Sampling is chunked to amortise syscalls, and reader errors fail closed. The
// production source is crypto/rand;
// reader is a parameter so a deterministic reader can test exact boundaries.
func randomStringFromTable(reader io.Reader, table string, length int) string {
	if length <= 0 {
		return ""
	}
	alphabetLen := len(table)
	if alphabetLen == 0 {
		return ""
	}
	limit := 256 - (256 % alphabetLen)
	id := make([]byte, length)
	var random [256]byte
	for written := 0; written < length; {
		n, err := reader.Read(random[:])
		if n == 0 && err == nil {
			panic("v2ray-xhttp: crypto/rand: reader made no progress")
		}
		if n > 0 {
			for _, value := range random[:n] {
				if int(value) >= limit {
					continue
				}
				id[written] = table[int(value)%alphabetLen]
				written++
				if written == length {
					break
				}
			}
		}
		if written < length && err != nil {
			panic("v2ray-xhttp: crypto/rand: " + err.Error())
		}
	}
	return string(id)
}

// newUUIDSessionID returns a random session id formatted as a dashed UUID string
// (8-4-4-4-12), matching Xray's sessionId = uuid.New().String() (verified against
// XTLS/Xray-core transport/internet/splithttp dialer.go). This is the default and
// the form an unconfigured Xray peer also produces.
//
// lx: P3 X03 — the version and variant bits are part of "a v4 UUID", and the
// reference's google/uuid NewString sets them (NewRandomFromReader: B[6] =
// B[6]&0x0f|0x40, B[8] = B[8]&0x3f|0x80). Sixteen random bytes formatted with
// dashes look the same to a human and are a different value to a validator.
func newUUIDSessionID() string {
	var b [16]byte
	_, _ = cryptorand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	const hexdigits = "0123456789abcdef"
	var h [32]byte
	for i, v := range b {
		h[i*2] = hexdigits[v>>4]
		h[i*2+1] = hexdigits[v&0x0f]
	}
	return string(h[0:8]) + "-" + string(h[8:12]) + "-" + string(h[12:16]) + "-" + string(h[16:20]) + "-" + string(h[20:32])
}

// readCloser adapts a plain reader to io.ReadCloser for use as a request body
// without pulling in an extra import.
type readCloser struct {
	r interface{ Read([]byte) (int, error) }
}

func (r readCloser) Read(p []byte) (int, error) { return r.r.Read(p) }

// Close delegates to the body. net/http closes Request.Body when the request ends - including
// cancellation, timeout and a peer reset - so a no-op here meant the upload pipe was only ever
// closed by conn teardown, not by the request lifecycle that raised it.
func (r readCloser) Close() error {
	if closer, isCloser := r.r.(io.Closer); isCloser {
		return closer.Close()
	}
	return nil
}

// drainAndClose fully discards then closes an HTTP response body.
func drainAndClose(body interface {
	Read([]byte) (int, error)
	Close() error
},
) {
	buffer := buf.Get(buf.BufferSize)
	for {
		if _, err := body.Read(buffer); err != nil {
			break
		}
	}
	buf.Put(buffer)
	_ = body.Close()
}
