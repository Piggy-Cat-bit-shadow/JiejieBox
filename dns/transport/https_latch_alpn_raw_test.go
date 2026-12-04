package transport

// The raw HTTPS construction entry (NewHTTPSRaw) takes the caller's TLS config as written. For a
// raw caller the configured ALPN list is a permission set, not a hint: a MASQUE assignment, for
// example, passes exactly the protocols the resolver advertised. The HTTP/1.1 fallback may
// therefore offer a subset of that list, and nothing outside it.
//
// The servers below record the ALPN list each ClientHello offered, so "the second dial offered
// http/1.1" is an observation from the handshake rather than an inference from configuration.

import (
	"testing"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// TestRawHTTPSH2OnlyALPNDoesNotFallBackToHTTP1 is the P2 case: an h2-only configured list, a
// handshake that succeeds but negotiates no protocol (a path that strips ALPN), and therefore a
// latched fallback. The fallback must not add http/1.1, because the caller never allowed it.
func TestRawHTTPSH2OnlyALPNDoesNotFallBackToHTTP1(t *testing.T) {
	// No ALPN on the server: the first handshake succeeds with NegotiatedProtocol empty, which is
	// exactly the state that latches the fallback without proving anything about HTTP/1.1.
	server := newObservedDoHServer(t, nil)
	dialer := newSwitchingDoHDialer(server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(server.Listener.Addr()), tlsConfig)

	err := exchangeDoHMaybe(t, transport, "h2-only.example")
	offered, negotiated, requests := server.snapshot()
	t.Logf("h2-only raw caller: offered=%v negotiated=%v requests=%v err=%v", offered, negotiated, requests, err)

	require.Error(t, err)
	require.ErrorIs(t, err, ErrHTTP1FallbackNotAdvertised,
		"the refusal must be identifiable, not a generic transport failure")
	require.Equal(t, [][]string{{http2.NextProtoTLS}}, offered,
		"only the configured h2 list may be offered; the fallback must not add http/1.1")
	require.Empty(t, requests, "no HTTP/1.1 request may be sent to an h2-only origin")
	require.EqualValues(t, 1, dialer.dials.Load(),
		"the refused fallback must not open a second connection")
}

// TestRawHTTPSAdvertisedHTTP1StillFallsBackSafely keeps the safe downgrade: when the configured
// list names http/1.1, the fallback may offer exactly http/1.1 (a subset, never h2).
func TestRawHTTPSAdvertisedHTTP1StillFallsBackSafely(t *testing.T) {
	http1Server := newObservedDoHServer(t, []string{"http/1.1"})
	dialer := newSwitchingDoHDialer(http1Server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS, "http/1.1"})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(http1Server.Listener.Addr()), tlsConfig)

	require.NoError(t, exchangeDoHMaybe(t, transport, "h2-or-h1.example"))
	offered, negotiated, requests := http1Server.snapshot()
	t.Logf("h2-or-h1 raw caller: offered=%v negotiated=%v requests=%v", offered, negotiated, requests)

	require.Equal(t, [][]string{{http2.NextProtoTLS, "http/1.1"}, {"http/1.1"}}, offered,
		"the probe offers the configured list and the fallback offers only http/1.1")
	require.Equal(t, []string{"http/1.1", "http/1.1"}, negotiated)
	require.Equal(t, []int{1}, requests, "http/1.1 was advertised, so the downgrade is legal")
	require.EqualValues(t, 2, dialer.dials.Load())
}

// TestRawHTTPSWithoutALPNKeepsHTTP1Fallback pins the no-list branch: a caller that configured no
// ALPN expressed no constraint, and the historical http/1.1-only fallback is kept.
func TestRawHTTPSWithoutALPNKeepsHTTP1Fallback(t *testing.T) {
	server := newObservedDoHServer(t, nil)
	dialer := newSwitchingDoHDialer(server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, nil)
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(server.Listener.Addr()), tlsConfig)

	require.NoError(t, exchangeDoHMaybe(t, transport, "no-alpn.example"))
	offered, _, requests := server.snapshot()
	t.Logf("no-ALPN raw caller: offered=%v requests=%v", offered, requests)

	require.Equal(t, [][]string{nil, {"http/1.1"}}, offered,
		"no configured list means no constraint, so the fallback keeps offering http/1.1")
	require.Equal(t, []int{1}, requests)
	require.EqualValues(t, 2, dialer.dials.Load())
}

// TestRawHTTPSRefusalSurvivesReset pins the lifecycle: a refusal forbids the fallback rather than
// latching it, so Reset must not turn it into an HTTP/1.1 attempt.
func TestRawHTTPSRefusalSurvivesReset(t *testing.T) {
	server := newObservedDoHServer(t, nil)
	dialer := newSwitchingDoHDialer(server.Listener.Addr().String())
	tlsConfig := newInsecureDoHTLSConfig(t, []string{http2.NextProtoTLS})
	transport := newDoHALPNTransport(t, dialer, M.SocksaddrFromNet(server.Listener.Addr()), tlsConfig)

	require.ErrorIs(t, exchangeDoHMaybe(t, transport, "before-reset.example"), ErrHTTP1FallbackNotAdvertised)
	transport.Reset()
	require.ErrorIs(t, exchangeDoHMaybe(t, transport, "after-reset.example"), ErrHTTP1FallbackNotAdvertised)

	offered, _, requests := server.snapshot()
	t.Logf("before and after Reset: offered=%v requests=%v", offered, requests)
	require.Equal(t, [][]string{{http2.NextProtoTLS}, {http2.NextProtoTLS}}, offered)
	require.Empty(t, requests)
}
