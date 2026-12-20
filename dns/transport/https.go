package transport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

const MimeType = "application/dns-message"

var (
	_ adapter.DNSTransport         = (*HTTPSTransport)(nil)
	_ adapter.IdleConnectionKeeper = (*HTTPSTransport)(nil)
)

func RegisterHTTPS(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.RemoteHTTPSDNSServerOptions](registry, C.DNSTypeHTTPS, NewHTTPS)
}

type HTTPSTransport struct {
	dns.TransportAdapter
	logger logger.ContextLogger
	dialer N.Dialer
	// http1Dialer is the dialer for the HTTP/1.1 half of the wrapper. It differs from dialer
	// whenever the transport owns the ALPN list: it offers only http/1.1 so the fallback retry
	// cannot negotiate h2. It must survive Reset, because a reset only forgets the latch.
	http1Dialer N.Dialer
	// http1Refusal is non-nil when the caller's ALPN list does not include http/1.1. The fallback
	// is then refused rather than dialled, and the refusal survives Reset for the same reason the
	// narrowed dialer does.
	http1Refusal     error
	destination      *url.URL
	headers          http.Header
	serverAddr       M.Socksaddr
	plainHTTP        bool
	keepIdle         atomic.Bool
	transportAccess  sync.Mutex
	transport        *HTTPSTransportWrapper
	transportResetAt time.Time
}

func NewHTTPS(ctx context.Context, logger log.ContextLogger, tag string, options option.RemoteHTTPSDNSServerOptions) (adapter.DNSTransport, error) {
	transportDialer, err := dns.NewRemoteDialer(ctx, options.RemoteDNSServerOptions)
	if err != nil {
		return nil, err
	}
	tlsOptions := common.PtrValueOrDefault(options.TLS)
	tlsOptions.Enabled = true
	// tls.alpn is a user contract. When it is absent this transport owns the list and may narrow
	// the HTTP/1.1 fallback to http/1.1; when it is present the list is used as written, and the
	// wrapper refuses to send HTTP/1.1 over a connection that negotiated h2 instead. A list that
	// does not name http/1.1 also forbids the fallback entirely: a handshake that negotiated no
	// protocol (or anything other than h2) must not become an HTTP/1.1 attempt the caller never
	// permitted.
	explicitALPN := len(tlsOptions.ALPN) > 0
	tlsConfig, err := tls.NewClient(ctx, logger, options.Server, tlsOptions)
	if err != nil {
		return nil, err
	}
	if len(tlsConfig.NextProtos()) == 0 {
		tlsConfig.SetNextProtos([]string{"h2", "http/1.1"})
	}
	headers := options.Headers.Build()
	host := headers.Get("Host")
	if host != "" {
		headers.Del("Host")
	} else {
		if tlsConfig.ServerName() != "" {
			host = tlsConfig.ServerName()
		} else {
			host = options.Server
		}
	}
	destinationURL := url.URL{Scheme: "https", Host: httpsDestinationHost(M.ParseSocksaddrHostPort(host, options.ServerPort), options.ServerPort)}
	path := options.Path
	if path == "" {
		path = "/dns-query"
	}
	err = badhttp.URLSetPath(&destinationURL, path)
	if err != nil {
		return nil, err
	}
	serverAddr := options.DNSServerAddressOptions.Build()
	if serverAddr.Port == 0 {
		serverAddr.Port = 443
	}
	if !serverAddr.IsValid() {
		return nil, E.New("invalid server address: ", serverAddr)
	}
	var http1NextProtos []string
	http1FallbackAllowed := true
	if !explicitALPN {
		http1NextProtos = []string{"http/1.1"}
	} else if !slices.Contains(tlsOptions.ALPN, "http/1.1") {
		// The user's list does not include http/1.1, so the fallback has no permitted protocol to
		// speak. Refuse it instead of dialling a handshake whose only possible HTTP client is
		// HTTP/1.1. The list itself is still used as written, never narrowed or widened.
		http1FallbackAllowed = false
	}
	return newHTTPSRaw(
		dns.NewTransportAdapterWithRemoteOptions(C.DNSTypeHTTPS, tag, options.RemoteDNSServerOptions),
		logger,
		transportDialer,
		&destinationURL,
		headers,
		serverAddr,
		tlsConfig,
		http1NextProtos,
		http1FallbackAllowed,
	), nil
}

func NewHTTPSRaw(
	adapter dns.TransportAdapter,
	logger log.ContextLogger,
	dialer N.Dialer,
	destination *url.URL,
	headers http.Header,
	serverAddr M.Socksaddr,
	tlsConfig tls.Config,
) *HTTPSTransport {
	// Raw callers build their own TLS config, so this function cannot tell a hard-coded default
	// list from a user's tls.alpn. The configured list is therefore treated as the set of
	// protocols the caller permits: the fallback may only offer a subset of it. It still offers
	// http/1.1 when the list names it (that is the protocol the HTTP/1.1 client speaks), and it
	// refuses the fallback outright when the list omits it - an h2-only advertisement must not
	// become an HTTP/1.1 attempt just because the first handshake did not negotiate h2.
	http1NextProtos, http1FallbackAllowed := http1FallbackPolicy(tlsConfig)
	return newHTTPSRaw(adapter, logger, dialer, destination, headers, serverAddr, tlsConfig, http1NextProtos, http1FallbackAllowed)
}

// http1FallbackPolicy derives the fallback ALPN list from the caller's configured list.
//
// An empty list expresses no constraint: the caller left ALPN to the transport, so the historical
// HTTP/1.1-only fallback is kept. A list that names http/1.1 narrows to exactly http/1.1, which is
// a subset of what the caller permitted. A non-empty list without http/1.1 permits no fallback at
// all, because the only protocol the fallback can speak was never offered.
func http1FallbackPolicy(tlsConfig tls.Config) ([]string, bool) {
	if tlsConfig == nil {
		return []string{"http/1.1"}, true
	}
	configured := tlsConfig.NextProtos()
	if len(configured) == 0 {
		return []string{"http/1.1"}, true
	}
	for _, protocol := range configured {
		if protocol == "http/1.1" {
			return []string{"http/1.1"}, true
		}
	}
	return nil, false
}

// newHTTPSRaw builds the transport. http1NextProtos is the ALPN list the HTTP/1.1 client offers
// when the fallback latches; nil keeps the configured list untouched (used only when the caller
// owns tls.alpn, where narrowing would silently change the user's configuration).
// http1FallbackAllowed false refuses the fallback instead of dialling it.
func newHTTPSRaw(
	adapter dns.TransportAdapter,
	logger log.ContextLogger,
	dialer N.Dialer,
	destination *url.URL,
	headers http.Header,
	serverAddr M.Socksaddr,
	tlsConfig tls.Config,
	http1NextProtos []string,
	http1FallbackAllowed bool,
) *HTTPSTransport {
	plainHTTP := plainHTTPDestination(destination)
	http1Dialer := dialer
	if tlsConfig != nil {
		tlsDialer := tls.NewDialer(dialer, tlsConfig)
		http1Dialer = tlsDialer
		// A plain HTTP endpoint has no TLS layer to configure; its fallback is the same plain
		// dialer. Everything else may need a separate HTTP/1.1 handshake, because the connection
		// the fallback uses must not negotiate h2.
		if len(http1NextProtos) > 0 && !plainHTTP {
			http1Config := tlsConfig.Clone()
			http1Config.SetNextProtos(http1NextProtos)
			http1Dialer = tls.NewDialer(dialer, http1Config)
		}
		dialer = tlsDialer
	}
	// A plain HTTP DoH endpoint (the one Tailscale supplies) cannot negotiate h2 at all, so it
	// starts latched and needs no ALPN policy. Every TLS transport either may fall back (with the
	// narrowed list above) or must refuse it because http/1.1 was never permitted.
	var http1Refusal error
	if !http1FallbackAllowed && !plainHTTP {
		http1Refusal = ErrHTTP1FallbackNotAdvertised
	}
	transport := &HTTPSTransport{
		TransportAdapter: adapter,
		logger:           logger,
		dialer:           dialer,
		http1Dialer:      http1Dialer,
		http1Refusal:     http1Refusal,
		destination:      destination,
		headers:          headers,
		serverAddr:       serverAddr,
		plainHTTP:        plainHTTP,
		transport:        newHTTPSTransportWrapper(dialer, http1Dialer, serverAddr, plainHTTP, http1Refusal),
	}
	transport.keepIdle.Store(true)
	return transport
}

func plainHTTPDestination(destination *url.URL) bool {
	return destination.Scheme == "http"
}

func (t *HTTPSTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(func() error {
		t.Reset()
		return nil
	})
	if initErr := dialer.InitializeDetour(t.dialer); initErr != nil {
		return initErr
	}
	scope.Add(func() error { return dialer.ReleaseDetour(t.dialer) })
	// The reference EXISTS; now ask whether it can carry this transport's queries. See
	// dialer.CheckDetourCapability for why the demand is read from the type's implementation rather
	// than from its name - udp needs TCP as well, because a truncated response is retried.
	detourObject, hasDetour := dialer.DetourOf(t.dialer)
	if hasDetour {
		// A detour that exists but cannot carry this transport's queries is a capability finding:
		// the queries it would carry fail at run time, and refusing the whole start here would also
		// refuse every other lookup the configuration can serve. Reported once, at warn level.
		if capabilityErr := CheckDetourCapability("dns/transport/https["+t.Tag()+"]", detourObject, RequirementFor("https", nil)); capabilityErr != nil {
			t.logger.Warn(capabilityErr)
		}
	}
	return nil
}

func (t *HTTPSTransport) Reset() {
	t.transportAccess.Lock()
	defer t.transportAccess.Unlock()
	t.resetTransportLocked()
}

func (t *HTTPSTransport) SetKeepIdleConnections(keep bool) {
	t.keepIdle.Store(keep)
	if !keep {
		t.CloseIdleConnections()
	}
}

func (t *HTTPSTransport) CloseIdleConnections() {
	t.transportAccess.Lock()
	defer t.transportAccess.Unlock()
	t.transport.CloseIdleConnections()
}

func (t *HTTPSTransport) resetTransportLocked() {
	// Rebuild from the transport's configured mode, not from what the previous wrapper observed.
	//
	// The ALPN mismatch that sets a wrapper's fallback describes the path at that moment - a proxy,
	// a captive portal or a middlebox that strips ALPN - and Reset is the operation that claims the
	// path may have changed. Keeping the fallback inside the wrapper makes this rebuild forget it,
	// so the next query negotiates once more. The latch still covers every query that reuses the new
	// wrapper, which is what prevents per-query renegotiation. A plain-HTTP transport passes
	// plainHTTP=true again, so its HTTP/1.1-only mode is not reopened by a reset.
	//
	// http1Dialer is rebuilt too, but from the same source as before: a reset forgets the latch,
	// it does not forget the ALPN contract that keeps the HTTP/1.1 half from negotiating h2, nor
	// the refusal that forbids the fallback when http/1.1 was never advertised.
	oldTransport := t.transport
	t.transport = newHTTPSTransportWrapper(t.dialer, t.http1Dialer, t.serverAddr, t.plainHTTP, t.http1Refusal)
	t.transportResetAt = time.Now()
	oldTransport.Close()
}

func (t *HTTPSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	startAt := time.Now()
	response, err := t.exchange(ctx, message)
	if !t.keepIdle.Load() {
		t.CloseIdleConnections()
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			t.transportAccess.Lock()
			defer t.transportAccess.Unlock()
			if t.transportResetAt.After(startAt) {
				return nil, err
			}
			t.resetTransportLocked()
		}
		return nil, err
	}
	return response, nil
}

func (t *HTTPSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	go func() {
		callback(t.Exchange(ctx, message))
	}()
}

func (t *HTTPSTransport) exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	exMessage := message.Copy()
	exMessage.Id = 0
	exMessage.Compress = true
	requestBuffer := buf.NewSize(1 + message.Len())
	rawMessage, err := exMessage.PackBuffer(requestBuffer.FreeBytes())
	if err != nil {
		requestBuffer.Release()
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.destination.String(), bytes.NewReader(rawMessage))
	if err != nil {
		requestBuffer.Release()
		return nil, err
	}
	request.Header = t.headers.Clone()
	request.Header.Set("Content-Type", MimeType)
	request.Header.Set("Accept", MimeType)
	t.transportAccess.Lock()
	currentTransport := t.transport
	t.transportAccess.Unlock()
	response, err := currentTransport.RoundTrip(request)
	requestBuffer.Release()
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, E.New("unexpected status: ", response.Status)
	}
	var responseMessage mDNS.Msg
	if response.ContentLength > 0 {
		responseBuffer := buf.NewSize(int(response.ContentLength))
		defer responseBuffer.Release()
		_, err = responseBuffer.ReadFullFrom(response.Body, int(response.ContentLength))
		if err != nil {
			return nil, err
		}
		err = responseMessage.Unpack(responseBuffer.Bytes())
	} else {
		rawMessage, err = io.ReadAll(response.Body)
		if err != nil {
			return nil, err
		}
		err = responseMessage.Unpack(rawMessage)
	}
	if err != nil {
		return nil, err
	}
	return &responseMessage, nil
}

// httpsDestinationHost renders a DNS server address for a url.URL. An explicit non-443 port
// uses the address's own host:port spelling; otherwise the port is omitted and an IPv6 literal
// needs brackets so the URL parser does not read the address as a host:port pair. Ordinary
// domains and IPv4 literals must remain unchanged.
func httpsDestinationHost(address M.Socksaddr, port uint16) string {
	if port != 0 && port != 443 {
		return address.String()
	}
	if address.IsIPv6() {
		return "[" + address.AddrString() + "]"
	}
	return address.AddrString()
}
