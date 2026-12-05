package masque

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/dns"
	dnsTransport "github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

// Assigned DNS execution: run one query against one already-chosen configuration.
//
// # What this layer does NOT do
//
// It does not choose a configuration (the policy did), does not hold mutable assignment state
// (the snapshot is immutable), and does not implement DNS transports (the existing sing-box
// transports do).
//
// # Why plain DNS is delegated
//
// dns/transport.NewUDPRaw already implements everything traditional DNS needs: UDP exchange
// with query multiplexing and EDNS sizing, the truncated-answer retry over TCP, TCP framing,
// deadlines, and lifecycle. Reimplementing it here would mean two implementations of the same
// protocol that could drift, and the previous version had exactly that -- a hand-written UDP
// read and a hand-written TCP retry, neither of which handled multiplexing, EDNS or reset.
//
// So plain DNS constructs a short-lived native transport per attempt, pointed at the MASQUE
// DEVICE. That keeps one implementation of the protocol, and because the transport is used for
// one exchange and closed, no per-assignment socket state exists to own, retire or leak. Closing
// is not optional: the transport is never Start()ed, so its multiplexer has no Scope registration
// and the caller that built it is its only owner (see exchangePlain).
// The cost of constructing one is negligible next to a network round trip; if profiling ever shows
// otherwise, reuse can be added then, deliberately.
//
// # Why DoH is the only special case
//
// Same-connection DoH is the single transport that cannot be expressed through a native
// sing-box DNS transport, because it is not a DNS transport at all: it is an HTTP request
// stream on the connection the tunnel already uses (draft-06 §3.5). That is the entire reason
// this file exists.

// configurationDNSTransport runs queries for ONE compiled configuration.
//
// It is created per lookup, from the snapshot that lookup captured, and is immutable: it has no
// apply, no clear, no state pointer, and no generation. It represents "this configuration, as
// it was when this lookup started" and nothing else.
//
// It implements adapter.DNSTransport so the sing-box DNS client can drive it, which is what
// gives us TTL handling, caching, singleflight and negative caching for free -- the assignment
// layer must never reimplement those.
type configurationDNSTransport struct {
	dns.TransportAdapter
	logger logger.ContextLogger
	// dialer is the MASQUE device: every plain DNS query goes through the tunnel. It is
	// deliberately not optional, because a host socket here would be a cleartext leak. The
	// tunnel-HTTPS shape of DoH uses it too; that is the only way its TCP flow stays inside the
	// tunnel.
	dialer N.Dialer
	// serviceContext carries the endpoint's construction-time values into the tunnel-HTTPS DoH
	// TLS config: the certificate store the request must verify against. The per-query context
	// does not necessarily carry them. Nil falls back to the exchange context (tests).
	serviceContext context.Context
	// configuration is the compiled configuration this transport represents.
	configuration dnsConfigurationSnapshot
	// doh issues same-connection DoH requests, or nil when that path is unavailable.
	doh dohExecutor
}

var _ adapter.DNSTransport = (*configurationDNSTransport)(nil)

// newConfigurationDNSTransport binds a transport to one configuration.
func newConfigurationDNSTransport(
	transportLogger logger.ContextLogger,
	deviceDialer N.Dialer,
	tag string,
	configuration dnsConfigurationSnapshot,
	doh dohExecutor,
) *configurationDNSTransport {
	return &configurationDNSTransport{
		// The tag is stable per endpoint so the DNS router can address it. The cache
		// distinguishes two assignments through Environment, not through the tag.
		TransportAdapter: dns.NewTransportAdapter(assignedDNSType, tag, nil),
		logger:           transportLogger,
		dialer:           deviceDialer,
		configuration:    configuration,
		doh:              doh,
	}
}

// assignedDNSType is the transport's reported type. It is not a user-facing configuration
// type: it exists only as the endpoint's internal resolver.
const assignedDNSType = "masque-assigned"

// Environment implements adapter.DNSTransport.
//
// The DNS cache keys on this value, so it must describe the EFFECTIVE resolver behaviour and
// nothing else. It is derived from the compiled configuration, which means:
//
//   - two identical assignments produce the same value, so a repeated capsule does not
//     invalidate a cache;
//   - a PREF64-only update cannot affect it, because PREF64 is not part of this configuration;
//   - it never contains a monotonic generation, so it does not change merely because a capsule
//     arrived.
//
// It DOES change when a route change makes a resolver unusable, because that changes where
// queries actually go -- which is exactly the case that must invalidate cached answers.
func (t *configurationDNSTransport) Environment() []string {
	environment := []string{"masque-assigned", t.configuration.effectiveIdentity()}
	return environment
}

// Start and Close are no-ops: this transport owns no socket, no goroutine and no lifecycle. The
// short-lived native transports used per query close themselves.
func (t *configurationDNSTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	return nil
}
func (t *configurationDNSTransport) Reset() {}

// Exchange runs one query, walking this configuration's resolvers by priority.
//
// A resolver that cannot be used is a failure for THAT resolver, so the next one in the same
// configuration is tried. There is no path from here to a resolver outside this configuration
// and none to a host resolver: the configuration was chosen because it OWNS the name, and that
// is the guarantee the caller depends on.
func (t *configurationDNSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	var lastErr error
	for _, resolver := range t.configuration.resolversByPriority() {
		if resolver.unusable != unusableNone {
			// A resolver compiled as unusable is still worth naming in the log: it is why the
			// query is going somewhere else, or why it will fail entirely.
			t.logger.DebugContext(ctx, "assigned DNS resolver ", resolver.describe(),
				" is unusable: ", resolver.unusable)
			lastErr = E.New("assigned DNS resolver ", resolver.describe(), ": ",
				string(resolver.unusable))
			continue
		}
		response, err := t.exchangeWith(ctx, resolver, message)
		if err == nil {
			return response, nil
		}
		lastErr = err
		t.logger.DebugContext(ctx, "assigned DNS resolver ", resolver.describe(), " failed: ", err)
	}
	if lastErr == nil {
		lastErr = E.New("the assigned configuration has no resolvers")
	}
	return nil, lastErr
}

// ExchangeAsync implements adapter.DNSTransport.
func (t *configurationDNSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	go func() {
		response, err := t.Exchange(ctx, message)
		callback(response, err)
	}()
}

// exchangeWith runs one query against one resolver, walking its capabilities in order.
//
// # Why both capabilities are tried
//
// A resolver may advertise same-connection DoH AND plain DNS. The capability was decided at
// compile time, but usability can change at query time -- the tunnel can drop between compiling
// and sending -- so a DoH failure falls back to plain DNS WITHIN THE SAME RESOLVER rather than
// skipping to the next one. Skipping would discard a transport the server explicitly offered,
// and would report the resolver as failed when it was still usable.
//
// The fallback never leaves this resolver, and never reaches a host resolver.
func (t *configurationDNSTransport) exchangeWith(ctx context.Context, resolver dnsResolverSnapshot, message *mDNS.Msg) (*mDNS.Msg, error) {
	var lastErr error
	for _, transport := range resolver.transportPreference() {
		var (
			response *mDNS.Msg
			err      error
		)
		switch transport {
		case assignedTransportDoH:
			response, err = t.exchangeDoH(ctx, resolver, message)
		case assignedTransportPlainUDP:
			response, err = t.exchangePlain(ctx, resolver, message)
		default:
			continue
		}
		if err == nil {
			return response, nil
		}
		lastErr = err
		t.logger.DebugContext(ctx, "assigned DNS resolver ", resolver.describe(),
			" failed over ", transport, ": ", err)
	}
	if lastErr == nil {
		lastErr = E.New("no usable transport")
	}
	return nil, lastErr
}

// exchangePlain runs traditional DNS through the native sing-box UDP transport, over the
// tunnel.
//
// Every advertised address is tried in turn. A nameserver structure may carry several, and all
// of them are ways to reach the same resolver; using only the first would treat a resolver whose
// first address is stale as entirely unusable and never contact the rest.
//
// # Why each attempt gets a protocol-constrained dialer
//
// The native UDP transport retries a truncated answer over TCP, dialing through whatever dialer it
// was given. Handing it the raw device dialer would let that retry reach the tunnel even when the
// server's ROUTE_ADVERTISEMENT never permitted TCP to that address -- the tunnel would carry a
// flow the server said it does not route, and the failure would surface as a confusing timeout
// rather than as the policy refusal it is.
//
// So the dialer is wrapped per address to permit exactly the protocols advertised for it. A TCP
// retry is then refused up front, with a reason, when TCP was not advertised.
func (t *configurationDNSTransport) exchangePlain(ctx context.Context, resolver dnsResolverSnapshot, message *mDNS.Msg) (*mDNS.Msg, error) {
	if resolver.plain == nil {
		return nil, E.New("assigned DNS resolver ", resolver.describe(), " has no plain DNS capability")
	}
	var lastErr error
	for _, address := range resolver.plain.udpAddresses {
		serverAddress := M.SocksaddrFrom(address, resolver.dnsPort())
		// A short-lived transport per attempt. It owns only this query's sockets, so a
		// snapshot replacement never has to retire anything.
		native := dnsTransport.NewUDPRaw(
			t.logger,
			dns.NewTransportAdapter(assignedDNSType, "masque-assigned", nil),
			newAssignedResolverDialer(t.dialer, resolver, address),
			serverAddress,
		)
		response, err := native.Exchange(ctx, message)
		// Close is the whole lifecycle of this transport: it is never Start()ed, so the
		// multiplexer's Scope registration never runs and nothing else can release the tunnel
		// flow this attempt dialled. Dropping it instead leaves the UDP socket parked in the
		// serial keep-alive pool of an object nobody can reach - one leaked flow per query.
		//
		// Exchange returns only after the multiplexer has settled its connection (released to
		// the pool or invalidated), so closing here cannot race an in-flight query.
		_ = native.Close()
		if err == nil {
			return response, nil
		}
		lastErr = err
		t.logger.DebugContext(ctx, "assigned DNS to ", address, " failed: ", err)
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = E.New("no usable address")
	}
	return nil, E.Cause(lastErr, "assigned DNS resolver ", resolver.describe())
}

// dohExecutor issues a same-connection DoH request.
//
// It is an interface rather than a concrete client so this package cannot reach further into
// transport/http than the single call it needs, and so the path can be doubled in tests.
type dohExecutor interface {
	RoundTripExistingHTTP3(ctx context.Context, request *http.Request) (*http.Response, error)
}

// buildDoHRequestURL assembles the DoH request URL without re-escaping the path.
//
// # The bug this exists to prevent
//
// A dohpath is a URI Template, and its expansion is already a valid ":path": a server that
// advertises `/%E4%B8%AD/dns-query` means that percent-encoded octet sequence, not the literal
// characters `%`, `E`, `4`.
//
// The obvious construction --
//
//	&url.URL{Scheme: "https", Host: authority, Path: requestPath}
//
// gets this wrong. Assigning to Path marks the string as DECODED, so url.String() escapes it
// again, and every '%' in the template becomes '%25':
//
//	/dns%2Dquery  ->  /dns%252Dquery
//	/%E4%B8%AD     ->  /%25E4%25B8%25AD
//
// The request still reaches the right origin, which is what makes this fail quietly: the server
// answers 404 or a wrong resource, and the operator sees a DNS failure with no hint that the path
// was mangled. Setting RawPath alongside Path tells url.String() the path is already encoded, so
// it is emitted verbatim.
//
// A template whose escapes are not valid percent-encoding is rejected rather than passed through,
// because it cannot be a ":path" and copying it verbatim would send a malformed request line.
func buildDoHRequestURL(authority string, requestPath string) (string, error) {
	decodedPath, err := url.PathUnescape(requestPath)
	if err != nil {
		return "", E.Cause(err, "dohpath is not valid percent-encoding: ", requestPath)
	}
	requestURL := &url.URL{
		Scheme:   "https",
		Host:     authority,
		Path:     decodedPath,
		RawPath:  requestPath,
		RawQuery: "",
	}
	return requestURL.String(), nil
}

// assignedResolverDialer permits only the transports the server advertised for one address.
//
// # What it constrains
//
// A ROUTE_ADVERTISEMENT may route an address for UDP only. The native DNS transport's
// truncated-answer retry dials TCP through the same dialer it was given for UDP, so without this
// wrapper a UDP-only route still produces TCP traffic in the tunnel. That traffic is not merely
// wasted: the server has stated it does not route it, so the flow is dropped and the caller sees a
// timeout that looks like packet loss.
//
// # Why the permission is per-ADDRESS
//
// A nameserver structure may list several addresses with different route coverage, so an address
// whose TCP is unadvertised must not inherit permission from a sibling address that has it. The
// permission is therefore computed once, for the single address this dialer was built for.
//
// Only TCP is refused. UDP was already validated by reachableForProtocol when the address was
// selected for this attempt, so re-checking it here would add a refusal path that can never
// legitimately fire -- and if it ever did, plain DNS would stop working entirely.
type assignedResolverDialer struct {
	N.Dialer
	// tcpPermitted is true when this address is reachable under a route that permits TCP (or
	// permits all protocols).
	tcpPermitted bool
	// address is retained so the refusal names the address it applies to.
	address netip.Addr
}

func newAssignedResolverDialer(dialerInstance N.Dialer, resolver dnsResolverSnapshot, address netip.Addr) N.Dialer {
	tcpPermitted := false
	for _, permitted := range resolver.plain.tcpAddresses {
		if permitted == address {
			tcpPermitted = true
			break
		}
	}
	return &assignedResolverDialer{
		Dialer:       dialerInstance,
		tcpPermitted: tcpPermitted,
		address:      address,
	}
}

func (d *assignedResolverDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if !d.tcpPermitted && network == N.NetworkTCP {
		return nil, E.New("assigned DNS resolver address ", d.address,
			" is not advertised as reachable over TCP, so the truncated-answer retry is refused")
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// exchangeDoH issues one RFC 8484 POST for this resolver, using whichever compiled DoH shape the
// server advertised and this session can carry.
//
// # The order, and why it is not arbitrary
//
// Same-connection HTTP/3 comes first: draft-06 §3.5 says queries SHOULD be coalesced over the
// connection the tunnel already uses, so when that connection is live and authenticated for this
// exact origin it is the preferred carrier. If it fails at query time, the tunnel-HTTPS shape is
// tried before falling back to plain DNS: the server explicitly advertised HTTP/2 for this
// origin, and the failure may be about the H3 connection rather than about the resolver.
//
// Every value in the request comes from THIS resolver: taking the authority from one nameserver
// and the path or port from another would address the request to an origin the connection was
// never authenticated for. The same-origin check in transport/http is the backstop, not the
// mechanism.
func (t *configurationDNSTransport) exchangeDoH(ctx context.Context, resolver dnsResolverSnapshot, message *mDNS.Msg) (*mDNS.Msg, error) {
	if resolver.doh == nil {
		return nil, E.New("assigned DNS resolver ", resolver.describe(), " has no DoH capability")
	}
	var lastErr error
	if resolver.doh.sameConnection {
		if t.doh == nil {
			lastErr = E.New("same-connection DoH is not available")
		} else {
			response, err := t.exchangeSameConnectionDoH(ctx, resolver, message)
			if err == nil {
				return response, nil
			}
			lastErr = err
		}
	}
	if len(resolver.doh.tunnelAddresses) > 0 {
		response, err := t.exchangeTunnelDoH(ctx, resolver, message)
		if err == nil {
			return response, nil
		}
		// An h2-only advertisement never attempts same-connection DoH, so lastErr can still be
		// nil here; E.Cause refuses a nil cause and this tunnel failure is the only error the
		// caller can be told about.
		if lastErr == nil {
			lastErr = err
		} else {
			// Both carriers failed. E.Cause keeps only the FIRST error's unwrap chain, so a
			// caller looking for the second carrier's reason - the ALPN refusal that says "this
			// advertisement does not allow an HTTP/1.1 fallback" - would not find it even
			// though the text mentions it. errors.Join keeps both identities reachable with
			// errors.Is while the messages stay in order.
			lastErr = errors.Join(lastErr, err)
		}
	}
	if lastErr == nil {
		lastErr = E.New("assigned DNS resolver ", resolver.describe(), ": no DoH transport is available")
	}
	return nil, lastErr
}

// exchangeSameConnectionDoH issues one RFC 8484 POST on the tunnel's own HTTP/3 connection.
func (t *configurationDNSTransport) exchangeSameConnectionDoH(ctx context.Context, resolver dnsResolverSnapshot, message *mDNS.Msg) (*mDNS.Msg, error) {
	// EVERY value in the request comes from THIS resolver, through its compiled capability.
	// Taking the authority from one nameserver and the path or port from another would address
	// the request to an origin the connection was never authenticated for; the same-origin check
	// in transport/http is a backstop rather than the mechanism.
	authority := resolver.doh.authority
	requestPath := resolver.doh.path

	packed, err := message.Pack()
	if err != nil {
		return nil, E.Cause(err, "pack DNS query")
	}
	// RFC 8484 §4.1: "DoH clients using media formats that include the ID field from the DNS
	// message header, such as application/dns-message, SHOULD use a DNS ID of 0 in every DNS
	// request." A varying ID makes semantically equivalent queries cache separately.
	//
	// zeroDNSMessageID works on our own copy of the wire bytes, so the caller's message is not
	// mutated: the DNS client owns it and matches the reply against it.
	originalID, err := zeroDNSMessageID(packed)
	if err != nil {
		return nil, err
	}

	requestURL, err := buildDoHRequestURL(authority, requestPath)
	if err != nil {
		return nil, E.Cause(err, "build DoH request URL")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewReader(packed))
	if err != nil {
		return nil, E.Cause(err, "build DoH request")
	}
	request.Header.Set("Content-Type", dnsTransport.MimeType)
	request.Header.Set("Accept", dnsTransport.MimeType)
	// Stating the length lets the server reject a truncated query instead of parsing a partial
	// one.
	request.ContentLength = int64(len(packed))

	response, err := t.doh.RoundTripExistingHTTP3(ctx, request)
	if err != nil {
		return nil, E.Cause(err, "DoH request on the MASQUE connection")
	}
	defer response.Body.Close()

	// RFC 8484 §4.2.1: "A successful HTTP response with a 2xx status code is used for any valid
	// DNS response, regardless of the DNS response code." The whole 2xx range is a success, not
	// only 200.
	if response.StatusCode < 200 || response.StatusCode > 299 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, maxDoHErrorBodySize))
		return nil, E.New("DoH server returned ", response.Status, formatDoHErrorDetail(detail))
	}
	if err = checkDoHMediaType(response); err != nil {
		return nil, err
	}
	// One byte PAST the ceiling is read deliberately, so an oversized response is reported as
	// oversized rather than as an obscure decode failure.
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxAssignedDNSMessageSize+1))
	if err != nil {
		return nil, E.Cause(err, "read DoH response")
	}
	if len(payload) > maxAssignedDNSMessageSize {
		return nil, E.New("DoH response exceeds ", maxAssignedDNSMessageSize, " bytes")
	}
	if len(payload) == 0 {
		return nil, E.New("DoH response carried no DNS message")
	}
	var parsed mDNS.Msg
	if err = parsed.Unpack(payload); err != nil {
		return nil, E.Cause(err, "decode DoH response")
	}
	// Restore the caller's ID: the DNS client sent this query with that ID and matches the reply
	// against it.
	parsed.Id = originalID
	return &parsed, nil
}

// exchangeTunnelDoH issues the DoH POST over an ordinary HTTPS connection to one of the
// resolver's advertised addresses, carried INSIDE the tunnel.
//
// # What makes this a legal DoH path
//
// RFC 9461 defines `alpn` as the protocols the DoH origin speaks and `dohpath` as the resource,
// and RFC 9460 §7.1.2 requires a connection with a protocol both sides named. Nothing in that
// contract requires the DoH connection to BE the tunnel's connection: an `alpn=h2` origin is
// reached with HTTP/2, and in a CONNECT-IP tunnel that is an ordinary inner TCP flow to the
// resolver address the server advertised. The coalescing preference of draft-06 §3.5 applies
// when the tunnel itself is HTTP/3 and the origin matches; it is a preference, not the only
// legal carrier.
//
// # Why this reuses the native DNS transport
//
// dns/transport.NewHTTPSRaw already implements the RFC 8484 POST framing, HTTP/2 with an
// HTTP/1.1 retry, TLS, pooling and deadlines. Reusing it keeps one implementation of the
// protocol. The dialer handed to it is the MASQUE device, so the TCP flow - and the DNS query on
// it - cannot leave the tunnel; the compiled address list already contains only addresses the
// ROUTE_ADVERTISEMENT routes for TCP.
//
// The cost is one TLS handshake per attempt: the transport is bound to one configuration
// snapshot and one lookup, exactly like the per-query plain DNS transport, and its idle
// connections are closed as soon as the exchange returns. If profiling ever shows the handshake
// dominating, a snapshot-held transport can be added deliberately with a real owner.
func (t *configurationDNSTransport) exchangeTunnelDoH(ctx context.Context, resolver dnsResolverSnapshot, message *mDNS.Msg) (*mDNS.Msg, error) {
	if len(resolver.doh.tunnelAddresses) == 0 {
		return nil, E.New("assigned DNS resolver ", resolver.describe(), " has no address reachable over TCP")
	}
	host := normalizeHostName(resolver.authenticationDomainName)
	if host == "" {
		return nil, E.New("assigned DNS resolver ", resolver.describe(),
			": an HTTP/2 DoH connection needs an authentication domain name to verify the server")
	}
	alpn := tunnelDoHALPN(resolver.alpn)
	if len(alpn) == 0 {
		return nil, E.New("assigned DNS resolver ", resolver.describe(),
			": the advertisement names no HTTP/2 or HTTP/1.1 ALPN for the tunnel connection")
	}
	// The certificate store lives in the endpoint's construction context; a per-query context
	// does not necessarily carry the box services. Tests inject it through the exchange context.
	tlsContext := t.serviceContext
	if tlsContext == nil {
		tlsContext = ctx
	}
	tlsConfig, err := boxTLS.NewClient(tlsContext, t.logger, host, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: host,
		ALPN:       alpn,
	})
	if err != nil {
		return nil, E.Cause(err, "build the DoH TLS config")
	}
	requestURL, err := buildDoHRequestURL(resolver.doh.authority, resolver.doh.path)
	if err != nil {
		return nil, E.Cause(err, "build DoH request URL")
	}
	destinationURL, err := url.Parse(requestURL)
	if err != nil {
		return nil, E.Cause(err, "parse DoH request URL")
	}

	var lastErr error
	for _, address := range resolver.doh.tunnelAddresses {
		serverAddress := M.SocksaddrFrom(address, resolver.dohPort())
		// A non-nil header map is required: HTTPSTransport clones it and then sets the two
		// content headers, and Clone on a nil map yields nil.
		native := dnsTransport.NewHTTPSRaw(
			dns.NewTransportAdapter(assignedDNSType, "masque-assigned-doh", nil),
			t.logger,
			t.dialer,
			destinationURL,
			http.Header{},
			serverAddress,
			tlsConfig,
		)
		response, exchangeErr := native.Exchange(ctx, message)
		// The transport was never Start()ed, so nothing else releases its pooled connection:
		// closing here is the whole lifecycle of this attempt.
		native.CloseIdleConnections()
		if exchangeErr == nil {
			return response, nil
		}
		lastErr = E.Cause(exchangeErr, "DoH over HTTPS to ", address)
		t.logger.DebugContext(ctx, "assigned DoH to ", address, " over the tunnel failed: ", exchangeErr)
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = E.New("no usable address")
	}
	return nil, E.Cause(lastErr, "assigned DNS resolver ", resolver.describe(),
		" over an HTTP/2 connection through the tunnel")
}

// tunnelDoHALPN keeps only the advertised protocols the tunnel-HTTPS shape can speak.
//
// h3 is a QUIC ALPN and is meaningless on a TCP connection; offering it would be a guess rather
// than a protocol both sides named. HTTP/1.1 is included only when the server named it. The
// caller only reaches this path for an advertisement that names h2, so the result is non-empty
// in practice.
func tunnelDoHALPN(advertised []string) []string {
	alpn := make([]string, 0, len(advertised))
	for _, protocol := range advertised {
		switch protocol {
		case "h2", "http/1.1":
			alpn = append(alpn, protocol)
		}
	}
	return alpn
}

// zeroDNSMessageID sets a packed DNS message's ID to zero and returns the original.
func zeroDNSMessageID(packed []byte) (uint16, error) {
	if len(packed) < 2 {
		return 0, E.New("DNS message is too short to contain an ID")
	}
	originalID := uint16(packed[0])<<8 | uint16(packed[1])
	packed[0] = 0
	packed[1] = 0
	return originalID, nil
}

// checkDoHMediaType validates the response content type.
//
// RFC 8484 §4.2 defines application/dns-message as the response type, and §5.4 requires both
// peers to support it. The RFC sets no MUST for an ABSENT header, so absence is tolerated; but a
// response that DECLARES a different type is refused, because otherwise an HTML error page from
// an intercepting proxy would reach the DNS decoder and be reported as a corrupt message rather
// than as what it is. Parsing is done with the MIME parser so parameters and case cannot defeat
// it.
func checkDoHMediaType(response *http.Response) error {
	contentType := response.Header.Get("Content-Type")
	if contentType == "" {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return E.New("DoH response has an unparseable Content-Type: ", contentType)
	}
	if !strings.EqualFold(mediaType, dnsTransport.MimeType) {
		return E.New("DoH response has Content-Type ", mediaType, ", expected ", dnsTransport.MimeType)
	}
	return nil
}

// joinAuthority appends a port to a host, bracketing an IPv6 literal so the result is a valid
// authority rather than one whose colons are ambiguous.
func joinAuthority(host string, port uint16) string {
	if parsed, err := netip.ParseAddr(host); err == nil && parsed.Is6() && !parsed.Is4In6() {
		return "[" + host + "]:" + strconv.Itoa(int(port))
	}
	return host + ":" + strconv.Itoa(int(port))
}

// maxDoHErrorBodySize bounds how much of an error response is quoted back in an error.
//
// A failure explanation is useful; a server streaming megabytes into an error string is not.
const maxDoHErrorBodySize = 4096

// maxAssignedDNSMessageSize bounds a single response. The largest realistic DoH payload is far
// below this; the ceiling exists so a hostile or broken server cannot make us allocate without
// limit.
const maxAssignedDNSMessageSize = 65535

// formatDoHErrorDetail renders an error response body for an error message, quoting it only when
// it is short enough to be a diagnostic rather than a document.
func formatDoHErrorDetail(detail []byte) string {
	if len(detail) == 0 {
		return ""
	}
	text := strings.TrimSpace(string(detail))
	if text == "" {
		return ""
	}
	if len(text) > 256 {
		text = text[:256] + "..."
	}
	return ": " + text
}

// ensure masque stays referenced: the compilation layer above uses its types, and this import
// keeps the dependency explicit if that file is ever split.
var _ = masque.DNSConfiguration{}
