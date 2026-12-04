package transport

// The explicit tls.alpn contract, as opposed to the transport-owned default: the user's list is
// authoritative and must not be narrowed for the fallback. If the fallback dial keeps that list,
// an h2-capable backend may negotiate h2; the transport then has to refuse the HTTP/1.1 request
// instead of writing it into the HTTP/2 connection.

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// TestNewHTTPSALPNPolicy pins the input mapping at the configuration boundary: no tls.alpn means
// the transport owns the list and builds a separate HTTP/1.1-only fallback dialer; an explicit
// tls.alpn means the fallback keeps the configured dialer and the wrapper's ALPN guard applies.
func TestNewHTTPSALPNPolicy(t *testing.T) {
	newTransport := func(t *testing.T, alpn []string) *HTTPSTransport {
		t.Helper()
		options := option.RemoteHTTPSDNSServerOptions{
			RemoteTLSDNSServerOptions: option.RemoteTLSDNSServerOptions{
				RemoteDNSServerOptions: option.RemoteDNSServerOptions{
					DNSServerAddressOptions: option.DNSServerAddressOptions{Server: "192.0.2.1", ServerPort: 443},
				},
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: &option.OutboundTLSOptions{Enabled: true, Insecure: true, ALPN: alpn},
				},
			},
		}
		dnsTransport, err := NewHTTPS(context.Background(), log.NewNOPFactory().NewLogger("doh-alpn-policy-test"), "doh-alpn-policy-test", options)
		require.NoError(t, err)
		transport := dnsTransport.(*HTTPSTransport)
		t.Cleanup(transport.CloseIdleConnections)
		return transport
	}

	defaultTransport := newTransport(t, nil)
	require.NotSame(t, defaultTransport.dialer, defaultTransport.http1Dialer,
		"the default ALPN list is transport-owned, so the fallback needs its own http/1.1 dialer")

	explicitTransport := newTransport(t, []string{http2.NextProtoTLS, "http/1.1"})
	require.Same(t, explicitTransport.dialer, explicitTransport.http1Dialer,
		"an explicit tls.alpn is user-owned, so the fallback dialer must keep the configured list")
}

func TestDoHExplicitALPNFallbackIsNotRewritten(t *testing.T) {
	http1Server := newObservedDoHServer(t, []string{"http/1.1"})
	dialer := newSwitchingDoHDialer(http1Server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport := newHTTPSRaw(
		boxDNS.NewTransportAdapterWithRemoteOptions(constant.DNSTypeHTTPS, "doh-alpn-explicit-test", option.RemoteDNSServerOptions{}),
		log.NewNOPFactory().NewLogger("doh-alpn-explicit-test"),
		dialer,
		&url.URL{Scheme: "https", Host: "dns.example", Path: "/dns-query"},
		http.Header{},
		M.SocksaddrFromNet(http1Server.Listener.Addr()),
		tlsConfig,
		nil,  // explicit: do not narrow the configured ALPN list for the fallback dial
		true, // user-owned list: the fallback itself is permitted; the wrapper's ALPN guard applies
	)
	t.Cleanup(transport.CloseIdleConnections)

	// Latch on the HTTP/1.1-only backend. The fallback succeeds there because the server itself
	// picks http/1.1 from the configured list.
	require.NoError(t, exchangeDoHMaybe(t, transport, "first.example"))
	offered, negotiated, requests := http1Server.snapshot()
	t.Logf("explicit latch dial: offered=%v negotiated=%v requests=%v", offered, negotiated, requests)
	require.Equal(t, []int{1}, requests)

	h2CapableServer := newObservedDoHServer(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport.CloseIdleConnections()
	dialer.setAddress(h2CapableServer.Listener.Addr().String())

	err := exchangeDoHMaybe(t, transport, "second.example")
	offered, negotiated, requests = h2CapableServer.snapshot()
	t.Logf("explicit fallback: offered=%v negotiated=%v requests=%v err=%v", offered, negotiated, requests, err)
	require.Error(t, err)
	require.ErrorIs(t, err, errFallbackALPNMismatch)
	require.Equal(t, []string{http2.NextProtoTLS, "http/1.1"}, offered[0],
		"the user's explicit ALPN list must not be silently narrowed")
	require.Equal(t, []string{http2.NextProtoTLS}, negotiated)
	require.Empty(t, requests,
		"no HTTP/1.1 request may be written into an HTTP/2 connection")
}
