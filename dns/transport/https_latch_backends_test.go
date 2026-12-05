package transport

// P1 D02 residual: the HTTP/1.1 fallback of a latched DoH transport must keep negotiating the
// protocol it is about to speak, even when the next dial leaves the backend that set the latch.
//
// The two cases that the older tests did not pin end to end:
//
//   - (a) the latch is held (no Reset) and the next dial reaches an h2-capable backend;
//   - (b) inside ONE Exchange the h2 probe reaches an HTTP/1.1-only backend and the fallback dial
//     reaches a different, h2-capable backend.
//
// Both drive the real HTTPSTransport.Exchange, the real wrapper, the real common/tls config and
// real TLS servers; the dialers below only choose which localhost listener a TCP connection goes
// to, they do not perform or fake the handshake. The servers record the ALPN offered, the ALPN
// negotiated and the HTTP major version of the request, so "negotiated h2 but wrote HTTP/1.1" is
// an observation from the two ends rather than an inference.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// backendSequenceDoHDialer hands each successive dial to the next fixed target. The transport
// performs the TLS handshake from its own tls.Config, so call N is exactly one dial attempt of the
// wrapper (one h2 probe or one HTTP/1.1 fallback).
type backendSequenceDoHDialer struct {
	access  sync.Mutex
	targets []string
	next    int
	dials   atomic.Int32
}

func newBackendSequenceDoHDialer(targets ...string) *backendSequenceDoHDialer {
	return &backendSequenceDoHDialer{targets: targets}
}

func (d *backendSequenceDoHDialer) DialContext(ctx context.Context, network string, _ M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	d.access.Lock()
	index := d.next
	if index >= len(d.targets) {
		index = len(d.targets) - 1
	}
	d.next++
	target := d.targets[index]
	d.access.Unlock()
	return (&net.Dialer{}).DialContext(ctx, network, target)
}

func (d *backendSequenceDoHDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

// TestLatchedFallbackSwitchToH2BackendKeepsHTTP1 is (a): the latch is set on an HTTP/1.1-only
// backend, then the same transport dials an h2-capable backend WITHOUT Reset. The fallback must
// offer (and negotiate) HTTP/1.1 only, or refuse with ErrHTTP1FallbackNotAdvertised. It must never
// negotiate h2 and then hand the connection to the HTTP/1.1 client.
func TestLatchedFallbackSwitchToH2BackendKeepsHTTP1(t *testing.T) {
	http1Server := newObservedDoHServer(t, []string{"http/1.1"})
	dialer := newSwitchingDoHDialer(http1Server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(http1Server.Listener.Addr()), tlsConfig)

	require.NoError(t, exchangeDoHMaybe(t, transport, "latch.example"))
	offered, negotiated, requests := http1Server.snapshot()
	t.Logf("latch backend: offered=%v negotiated=%v requests=%v", offered, negotiated, requests)
	require.EqualValues(t, 2, dialer.dials.Load(),
		"the first query probes h2, fails ALPN and retries HTTP/1.1")
	require.Len(t, negotiated, 2)
	require.Equal(t, "http/1.1", negotiated[1])
	require.Equal(t, []int{1}, requests)
	require.True(t, transport.transport.fallback.Load(),
		"the ALPN mismatch must have latched the fallback before the backend changes")

	// The path changes to an h2-capable backend. CloseIdleConnections only forces the next query
	// to dial; it is not Reset and it must not clear the latch.
	h2CapableServer := newObservedDoHServer(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport.CloseIdleConnections()
	require.True(t, transport.transport.fallback.Load(),
		"closing idle connections must not clear the fallback latch")
	dialer.setAddress(h2CapableServer.Listener.Addr().String())

	err := exchangeDoHMaybe(t, transport, "after-switch.example")
	offered, negotiated, requests = h2CapableServer.snapshot()
	t.Logf("h2-capable backend: offered=%v negotiated=%v requests=%v err=%v", offered, negotiated, requests, err)
	require.EqualValues(t, 3, dialer.dials.Load(),
		"exactly one dial: the fallback retry, with no new h2 probe, because Reset was not called")
	require.NotContains(t, negotiated, http2.NextProtoTLS,
		"the HTTP/1.1 fallback must never negotiate h2 (offered=%v err=%v)", offered, err)
	if err != nil {
		// A refusal is an acceptable outcome, but only the explicit ALPN refusal is: a malformed
		// HTTP exchange is exactly the failure this guard exists to prevent.
		require.ErrorIs(t, err, ErrHTTP1FallbackNotAdvertised,
			"a failed fallback must be the explicit ALPN refusal, not a broken exchange: %v", err)
		require.Empty(t, requests, "no HTTP/1.1 request may be written into an h2 connection")
		return
	}
	require.Equal(t, [][]string{{"http/1.1"}}, offered,
		"the fallback must offer only HTTP/1.1, never the configured h2 list")
	require.Equal(t, []string{"http/1.1"}, negotiated)
	require.Equal(t, []int{1}, requests,
		"the negotiated protocol and the request protocol must agree")
}

// TestOneExchangeProbeAndFallbackHitDifferentBackends is (b): within a single Exchange the h2
// probe reaches an HTTP/1.1-only backend, which sets the latch, and the fallback dial reaches an
// h2-capable backend. The second handshake must not negotiate h2, because the request written on
// that connection is HTTP/1.1.
func TestOneExchangeProbeAndFallbackHitDifferentBackends(t *testing.T) {
	http1Server := newObservedDoHServer(t, []string{"http/1.1"})
	h2CapableServer := newObservedDoHServer(t, []string{http2.NextProtoTLS, "http/1.1"})
	dialer := newBackendSequenceDoHDialer(
		http1Server.Listener.Addr().String(),
		h2CapableServer.Listener.Addr().String(),
	)
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(h2CapableServer.Listener.Addr()), tlsConfig)

	err := exchangeDoHMaybe(t, transport, "split-backends.example")
	probeOffered, probeNegotiated, probeRequests := http1Server.snapshot()
	fallbackOffered, fallbackNegotiated, fallbackRequests := h2CapableServer.snapshot()
	t.Logf("probe backend: offered=%v negotiated=%v requests=%v", probeOffered, probeNegotiated, probeRequests)
	t.Logf("fallback backend: offered=%v negotiated=%v requests=%v err=%v", fallbackOffered, fallbackNegotiated, fallbackRequests, err)

	require.EqualValues(t, 2, dialer.dials.Load(),
		"one probe dial and one fallback dial, both inside the same Exchange")
	require.Equal(t, [][]string{{http2.NextProtoTLS, "http/1.1"}}, probeOffered,
		"the probe still offers the configured list")
	require.Equal(t, []string{"http/1.1"}, probeNegotiated)
	require.Empty(t, probeRequests, "the probe backend never serves an HTTP/1.1 request")

	require.NotContains(t, fallbackNegotiated, http2.NextProtoTLS,
		"the fallback dial must not negotiate h2 (offered=%v err=%v)", fallbackOffered, err)
	if err != nil {
		require.ErrorIs(t, err, ErrHTTP1FallbackNotAdvertised,
			"a failed fallback must be the explicit ALPN refusal, not a broken exchange: %v", err)
		require.Empty(t, fallbackRequests)
		return
	}
	require.Equal(t, [][]string{{"http/1.1"}}, fallbackOffered,
		"the fallback must offer only HTTP/1.1 even though the backend supports h2")
	require.Equal(t, []string{"http/1.1"}, fallbackNegotiated)
	require.Equal(t, []int{1}, fallbackRequests,
		"the fallback backend must serve the query over HTTP/1.1, not fail on a mismatched connection")
}

// TestDoHExchangeTimeoutAndIdleCloseIsUnchanged is the behavioural regression next to the ALPN
// work: a query timeout still surfaces as context.DeadlineExceeded and rebuilds the wrapper, and
// CloseIdleConnections still forces the next query to dial while the latch avoids a second probe.
func TestDoHExchangeTimeoutAndIdleCloseIsUnchanged(t *testing.T) {
	slowServer := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		// Drain the body first: only then does net/http start the background read that turns the
		// client closing the connection into request.Context().Done().
		_, _ = io.Copy(io.Discard, request.Body)
		<-request.Context().Done()
	}))
	slowServer.StartTLS()
	t.Cleanup(slowServer.Close)

	dialer := newSwitchingDoHDialer(slowServer.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(slowServer.Listener.Addr()), tlsConfig)

	query := new(mDNS.Msg)
	query.SetQuestion(mDNS.Fqdn("timeout.example."), mDNS.TypeA)
	timeoutCtx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := transport.Exchange(timeoutCtx, query)
	require.Error(t, err)
	require.True(t, errors.Is(err, context.DeadlineExceeded),
		"a query timeout must stay classified as context.DeadlineExceeded, got: %v", err)

	// The timeout path must leave a usable wrapper: move to a healthy HTTP/1.1 backend and query.
	healthyServer := newObservedDoHServer(t, []string{"http/1.1"})
	dialer.setAddress(healthyServer.Listener.Addr().String())
	require.NoError(t, exchangeDoHMaybe(t, transport, "after-timeout.example"))

	beforeClose := dialer.dials.Load()
	transport.CloseIdleConnections()
	require.NoError(t, exchangeDoHMaybe(t, transport, "after-close.example"))
	require.EqualValues(t, beforeClose+1, dialer.dials.Load(),
		"CloseIdleConnections must make the next query dial once, and the latch must still skip the h2 probe")
}

// newLocalDoHConfigOptions builds the configuration-level DoH options for a real local TLS
// server, so NewHTTPS itself (not only NewHTTPSRaw) is exercised against a real handshake.
func newLocalDoHConfigOptions(serverAddress M.Socksaddr, alpn []string) option.RemoteHTTPSDNSServerOptions {
	return option.RemoteHTTPSDNSServerOptions{
		RemoteTLSDNSServerOptions: option.RemoteTLSDNSServerOptions{
			RemoteDNSServerOptions: option.RemoteDNSServerOptions{
				DNSServerAddressOptions: option.DNSServerAddressOptions{
					Server:     serverAddress.AddrString(),
					ServerPort: serverAddress.Port,
				},
			},
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{
					Enabled:    true,
					Insecure:   true,
					ServerName: "dns.example",
					ALPN:       alpn,
				},
			},
		},
	}
}

// TestNewHTTPSH2OnlyALPNRefusesHTTP1Fallback pins the configuration path (NewHTTPS, not the raw
// constructor): an explicit tls.alpn that omits http/1.1 forbids the fallback. The server below
// negotiates no protocol at all; that is the state in which the wrapper used to speak HTTP/1.1
// even though only h2 had been advertised.
func TestNewHTTPSH2OnlyALPNRefusesHTTP1Fallback(t *testing.T) {
	server := newObservedDoHServer(t, nil)
	serverAddress := M.SocksaddrFromNet(server.Listener.Addr())
	dnsTransport, err := NewHTTPS(context.Background(), log.NewNOPFactory().NewLogger("doh-h2-only-config"), "doh-h2-only-config", newLocalDoHConfigOptions(serverAddress, []string{http2.NextProtoTLS}))
	require.NoError(t, err)
	transport := dnsTransport.(*HTTPSTransport)
	t.Cleanup(transport.CloseIdleConnections)
	require.ErrorIs(t, transport.http1Refusal, ErrHTTP1FallbackNotAdvertised,
		"an explicit h2-only list must forbid the HTTP/1.1 fallback")

	err = exchangeDoHMaybe(t, transport, "h2-only-config.example")
	offered, negotiated, requests := server.snapshot()
	t.Logf("NewHTTPS h2-only config: offered=%v negotiated=%v requests=%v err=%v", offered, negotiated, requests, err)
	require.ErrorIs(t, err, ErrHTTP1FallbackNotAdvertised)
	require.Equal(t, [][]string{{http2.NextProtoTLS}}, offered,
		"the refused fallback must not open a second handshake with a widened protocol")
	require.Equal(t, []string{""}, negotiated, "the test server negotiates no protocol")
	require.Empty(t, requests, "no HTTP/1.1 request may be sent under an h2-only advertisement")
}

// TestNewHTTPSExplicitALPNContainingHTTP1StillFallsBack is the control for the refusal above: an
// explicit list that DOES name http/1.1 keeps the user-owned list and may fall back to a server
// that only offers http/1.1. The fix must refuse only what was never advertised.
func TestNewHTTPSExplicitALPNContainingHTTP1StillFallsBack(t *testing.T) {
	server := newObservedDoHServer(t, []string{"http/1.1"})
	serverAddress := M.SocksaddrFromNet(server.Listener.Addr())
	dnsTransport, err := NewHTTPS(context.Background(), log.NewNOPFactory().NewLogger("doh-h2-or-h1-config"), "doh-h2-or-h1-config", newLocalDoHConfigOptions(serverAddress, []string{http2.NextProtoTLS, "http/1.1"}))
	require.NoError(t, err)
	transport := dnsTransport.(*HTTPSTransport)
	t.Cleanup(transport.CloseIdleConnections)
	require.NoError(t, transport.http1Refusal, "http/1.1 was advertised, so the fallback is permitted")

	require.NoError(t, exchangeDoHMaybe(t, transport, "h2-or-h1-config.example"))
	offered, negotiated, requests := server.snapshot()
	t.Logf("NewHTTPS h2-or-h1 config: offered=%v negotiated=%v requests=%v", offered, negotiated, requests)
	require.Equal(t, [][]string{{http2.NextProtoTLS, "http/1.1"}, {http2.NextProtoTLS, "http/1.1"}}, offered,
		"the user's explicit list is used as written, never narrowed")
	require.Equal(t, []string{"http/1.1", "http/1.1"}, negotiated)
	require.Equal(t, []int{1}, requests)
}
