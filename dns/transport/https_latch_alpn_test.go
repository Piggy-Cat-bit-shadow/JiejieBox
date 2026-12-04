package transport

// The HTTPS DNS transport's fallback latch must not only remember *that* h2 failed; it must keep
// the retry honest. A query that latched on an HTTP/1.1-only backend can be retried against a
// different backend (a pool, a second address, a load balancer) which is h2-capable. The retry
// speaks HTTP/1.1, so its TLS handshake must negotiate HTTP/1.1 - offering h2 again is how an
// HTTP/1.1 request ends up on an HTTP/2 connection and the query fails with a malformed response.
//
// These tests drive the REAL TLS config (common/tls), REAL handshakes and REAL servers. The
// servers record the ALPN they were offered, the ALPN they negotiated and the HTTP major version
// of the request they served, so "negotiated protocol == request protocol" is an observation, not
// an inference.

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// switchingDoHDialer is a plain TCP dialer whose destination can be swapped between queries, the
// way a resolver address set changes when the path behind the transport changes. The transport
// under test performs the TLS handshake itself from its own tls.Config.
type switchingDoHDialer struct {
	access  sync.Mutex
	address string
	dials   atomic.Int32
}

func newSwitchingDoHDialer(address string) *switchingDoHDialer {
	return &switchingDoHDialer{address: address}
}

func (d *switchingDoHDialer) setAddress(address string) {
	d.access.Lock()
	defer d.access.Unlock()
	d.address = address
}

func (d *switchingDoHDialer) currentAddress() string {
	d.access.Lock()
	defer d.access.Unlock()
	return d.address
}

func (d *switchingDoHDialer) DialContext(ctx context.Context, network string, _ M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	return (&net.Dialer{}).DialContext(ctx, network, d.currentAddress())
}

func (d *switchingDoHDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

// observedDoHServer is an HTTPS DoH server that records, per accepted TLS connection, the ALPN
// list the client offered and the protocol that was negotiated, and per served request its HTTP
// major version.
type observedDoHServer struct {
	*httptest.Server
	access     sync.Mutex
	offered    [][]string
	negotiated []string
	requests   []int
}

func newObservedDoHServer(t *testing.T, nextProtos []string) *observedDoHServer {
	t.Helper()
	observed := &observedDoHServer{}
	handler := doHHandler(nil)
	observed.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		observed.access.Lock()
		observed.requests = append(observed.requests, request.ProtoMajor)
		observed.access.Unlock()
		handler.ServeHTTP(writer, request)
	}))
	observed.EnableHTTP2 = len(nextProtos) > 1
	observed.TLS = &tls.Config{
		// A non-nil empty list means "no ALPN selection", so the handshake succeeds without
		// negotiating a protocol. A nil list would be replaced by httptest with http/1.1.
		NextProtos: append([]string{}, nextProtos...),
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			observed.access.Lock()
			observed.offered = append(observed.offered, append([]string(nil), hello.SupportedProtos...))
			observed.access.Unlock()
			return nil, nil
		},
		VerifyConnection: func(state tls.ConnectionState) error {
			observed.access.Lock()
			observed.negotiated = append(observed.negotiated, state.NegotiatedProtocol)
			observed.access.Unlock()
			return nil
		},
	}
	observed.StartTLS()
	t.Cleanup(observed.Close)
	return observed
}

func (s *observedDoHServer) snapshot() (offered [][]string, negotiated []string, requests []int) {
	s.access.Lock()
	defer s.access.Unlock()
	offered = append(offered, s.offered...)
	negotiated = append(negotiated, s.negotiated...)
	requests = append(requests, s.requests...)
	return
}

func newInsecureDoHTLSConfig(t *testing.T, alpn []string) boxTLS.Config {
	t.Helper()
	config, err := boxTLS.NewSTDClient(
		context.Background(),
		log.NewNOPFactory().NewLogger("doh-alpn-test"),
		"dns.example",
		option.OutboundTLSOptions{Enabled: true, Insecure: true, ALPN: alpn},
	)
	require.NoError(t, err)
	return config
}

func newDoHALPNTransport(t *testing.T, dialer N.Dialer, serverAddr M.Socksaddr, tlsConfig boxTLS.Config) *HTTPSTransport {
	t.Helper()
	transport := NewHTTPSRaw(
		boxDNS.NewTransportAdapterWithRemoteOptions(constant.DNSTypeHTTPS, "doh-alpn-test", option.RemoteDNSServerOptions{}),
		log.NewNOPFactory().NewLogger("doh-alpn-test"),
		dialer,
		&url.URL{Scheme: "https", Host: "dns.example", Path: "/dns-query"},
		http.Header{},
		serverAddr,
		tlsConfig,
	)
	t.Cleanup(transport.CloseIdleConnections)
	return transport
}

func exchangeDoHMaybe(t *testing.T, transport *HTTPSTransport, name string) error {
	t.Helper()
	query := new(mDNS.Msg)
	query.SetQuestion(mDNS.Fqdn(name), mDNS.TypeA)
	query.RecursionDesired = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	response, err := transport.Exchange(ctx, query)
	if err != nil {
		return err
	}
	require.Len(t, response.Answer, 1)
	return nil
}

// TestDoHFallbackAcrossBackendsNegotiatesHTTP1 is the red->green case. No Reset is called: the
// latch is set on an HTTP/1.1-only backend and the transport is then pointed at an h2-capable
// backend. Before the fix the retry still offers h2, the backend negotiates h2, and an HTTP/1.1
// request is written into an HTTP/2 connection. After the fix the retry negotiates and speaks
// HTTP/1.1, and Reset is still the operation that allows h2 again.
func TestDoHFallbackAcrossBackendsNegotiatesHTTP1(t *testing.T) {
	http1Server := newObservedDoHServer(t, []string{"http/1.1"})
	dialer := newSwitchingDoHDialer(http1Server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(http1Server.Listener.Addr()), tlsConfig)

	require.NoError(t, exchangeDoHMaybe(t, transport, "first.example"))
	offered, negotiated, requests := http1Server.snapshot()
	t.Logf("latch dial: offered=%v negotiated=%v requests=%v", offered, negotiated, requests)
	require.EqualValues(t, 2, dialer.dials.Load(),
		"the first query probes h2, fails ALPN and retries HTTP/1.1")
	require.Equal(t, []string{http2.NextProtoTLS, "http/1.1"}, offered[0])
	require.Equal(t, "http/1.1", negotiated[1])
	require.Equal(t, []int{1}, requests,
		"the fallback must have served the query over HTTP/1.1")

	// The path changes: same transport, a backend that supports h2 and prefers it. Closing idle
	// connections forces the next query to dial again; the latch is deliberately NOT reset.
	h2CapableServer := newObservedDoHServer(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport.CloseIdleConnections()
	dialer.setAddress(h2CapableServer.Listener.Addr().String())

	err := exchangeDoHMaybe(t, transport, "second.example")
	offered, negotiated, requests = h2CapableServer.snapshot()
	t.Logf("fallback dial: offered=%v negotiated=%v requests=%v err=%v", offered, negotiated, requests, err)
	require.NoError(t, err)
	require.EqualValues(t, 3, dialer.dials.Load(),
		"exactly one dial: the fallback retry, with no new h2 probe, because Reset was not called")
	require.Equal(t, []string{"http/1.1"}, offered[0],
		"the HTTP/1.1 fallback must offer only HTTP/1.1, not h2")
	require.Equal(t, []string{"http/1.1"}, negotiated)
	require.Equal(t, []int{1}, requests,
		"the negotiated protocol and the request protocol must agree")

	// Reset is still the way back to h2: it forgets the latch and rebuilds with the configured
	// ALPN list, so the next query negotiates h2 and is served over HTTP/2.
	transport.Reset()
	require.NoError(t, exchangeDoHMaybe(t, transport, "recovered.example"))
	offered, negotiated, requests = h2CapableServer.snapshot()
	t.Logf("after Reset: offered=%v negotiated=%v requests=%v", offered, negotiated, requests)
	require.Equal(t, []string{http2.NextProtoTLS, "http/1.1"}, offered[1])
	require.Equal(t, []string{"http/1.1", http2.NextProtoTLS}, negotiated)
	require.Equal(t, []int{1, 2}, requests,
		"after Reset the query must be served over HTTP/2")
}

// TestPlainHTTPDoHNeverNegotiatesALPN keeps the third input pinned: a plain-HTTP DoH endpoint has
// no TLS layer at all, so it starts latched and Reset must rebuild it latched as well.
func TestPlainHTTPDoHNeverNegotiatesALPN(t *testing.T) {
	server := httptest.NewServer(doHHandler(nil))
	t.Cleanup(server.Close)
	dialer := &plainDoHDialer{}
	transport := newDoHTestTransport(t, dialer, "http", M.SocksaddrFromNet(server.Listener.Addr()))

	require.True(t, transport.plainHTTP)
	require.True(t, transport.transport.fallback.Load(),
		"a plain-HTTP endpoint is permanently HTTP/1.1, without a probe")

	require.NoError(t, exchangeDoHMaybe(t, transport, "plain-first.example"))
	transport.Reset()
	require.True(t, transport.transport.fallback.Load(),
		"Reset must rebuild a plain-HTTP transport in HTTP/1.1-only mode")
	require.NoError(t, exchangeDoHMaybe(t, transport, "plain-second.example"))
	require.EqualValues(t, 2, dialer.dials.Load())
}
