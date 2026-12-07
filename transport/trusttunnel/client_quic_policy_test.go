//go:build with_quic

package trusttunnel

// C01③④ for the HTTP/3 session: the QUIC receive-window policy and the ECH contract.
//
// # The two gaps
//
// ③ The TrustTunnel HTTP/3 session built its quic.Config inline and never read
// `common/quicpolicy`, so on the mobile Network Extension - the one deployment that installs the
// policy - the tunnel's QUIC session kept the library defaults while every other QUIC protocol was
// bounded. The policy is a construction-context value (box_quicwindow.go), and the TrustTunnel
// outbound carries that context, so the only missing piece was the read.
//
// ④ The session dialled through sing-quic's `STDConfig()` seam. For a dynamic ECH config that call
// returns the UNDERLYING std config: the ECH fetch never runs, no ECHConfigList reaches the
// ClientHello, and the handshake proceeds as if ECH had not been configured. `tls.STDConfigForQUIC`
// is the one place that states the project's rule - ECH is refused over HTTP/3 with
// `ErrECHOverQUIC` - and every other HTTP/3 transport calls it; TrustTunnel was the only one that
// bypassed it.
//
// The expected consequence is the same as XHTTP-H3's: with `quic_fallback_to_h2` the session moves
// to HTTP/2, where ECH is supported, and the failed HTTP/3 attempt must NOT arm the "UDP is down"
// verdict - a configuration-level refusal is not evidence about the network.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/quicpolicy"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// TestHTTP3SessionConfigCarriesTheReceiveWindowPolicy is the wiring half: the policy installed in
// the construction context must reach the quic.Config the session dials with. Before this, the
// fields were zero and quic-go filled its own defaults.
func TestHTTP3SessionConfigCarriesTheReceiveWindowPolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)
	client := &Client{ctx: ctx, protocol: ProtocolHTTP3}
	config := client.quicSessionConfig()

	require.Equal(t, windows.InitialStream, config.InitialStreamReceiveWindow,
		"the advertised stream grant is the flow-control credit the peer may fill; the policy is "+
			"the reason this transport must not keep the library default")
	require.Equal(t, windows.MaxStream, config.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, config.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxConnection, config.MaxConnectionReceiveWindow)
	require.EqualValues(t, -1, config.MaxIncomingStreams)
	require.Equal(t, maxClientIdleTimeout, config.MaxIdleTimeout)

	// No policy: the config must stay exactly what it was before this change, so a Box that never
	// installed one behaves identically.
	unset := (&Client{ctx: context.Background(), protocol: ProtocolHTTP3}).quicSessionConfig()
	require.Zero(t, unset.InitialStreamReceiveWindow)
	require.Zero(t, unset.MaxStreamReceiveWindow)
	require.Zero(t, unset.InitialConnectionReceiveWindow)
	require.Zero(t, unset.MaxConnectionReceiveWindow)
	require.Equal(t, maxClientIdleTimeout, unset.MaxIdleTimeout)
}

// echTestConfig builds the config NewOutbound builds when dynamic ECH is enabled: an
// *ECHClientConfig whose ECHConfigList is fetched on the first H2 handshake. Over HTTP/3 there is no
// such fetch, which is exactly the bypass this test pins.
func echTestConfig(t *testing.T) boxTLS.Config {
	t.Helper()
	config, err := boxTLS.NewClientWithOptions(boxTLS.ClientOptions{
		Context: context.Background(),
		Logger:  logger.NOP(),
		Options: option.OutboundTLSOptions{
			Enabled:    true,
			ServerName: "localhost",
			Insecure:   true,
			ECH:        &option.OutboundECHOptions{Enabled: true},
		},
	})
	require.NoError(t, err)
	_, isECHConfig := config.(*boxTLS.ECHClientConfig)
	require.True(t, isECHConfig, "the test needs the dynamic-ECH config shape, got %T", config)
	return config
}

// TestHTTP3RefusesECHInsteadOfDroppingIt is the user-visible half: a dial with a dynamic ECH config
// must fail with ErrECHOverQUIC instead of succeeding WITHOUT ECH.
func TestHTTP3RefusesECHInsteadOfDroppingIt(t *testing.T) {
	server := startTestServer(t, ProtocolHTTP3)
	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    server.address,
		TLSConfig: echTestConfig(t),
		Protocol:  ProtocolHTTP3,
		Username:  testUsername,
		Password:  testPassword,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = client.DialContext(ctx, holdDestination())
	require.Error(t, err)
	require.ErrorIs(t, err, boxTLS.ErrECHOverQUIC,
		"HTTP/3 accepted an ECH config and silently performed a non-ECH handshake; it must refuse "+
			"with ErrECHOverQUIC like every other HTTP/3 transport")
}

// TestECHOverQUICFallsBackWithoutArmingTheNetworkVerdict pins the consequence of the refusal on the
// fallback seam: HTTP/2 is attempted (it supports ECH) and the HTTP/3 verdict stays closed, because
// "this project does not do ECH over HTTP/3" says nothing about the node's UDP path.
func TestECHOverQUICFallsBackWithoutArmingTheNetworkVerdict(t *testing.T) {
	server := startTestServer(t, ProtocolHTTP3)
	client := server.newClient(t, ProtocolHTTP3, testPassword, &testDialer{}, func(options *ClientOptions) {
		options.QUICFallback = true
	})
	h2Session := &stubSessionConn{}
	var h3Attempts int
	client.connectH3 = func(context.Context) (sessionConn, error) {
		h3Attempts++
		return nil, boxTLS.ErrECHOverQUIC
	}
	client.connectH2 = func(context.Context) (sessionConn, error) {
		return h2Session, nil
	}

	session, err := client.connectSession(context.Background())
	require.NoError(t, err)
	// The HTTP/2 session is NOT marked as a suspicious fallback: ECH is refused over HTTP/3 by
	// design, so retiring this session later to "retry HTTP/3" would only repeat the same refusal.
	// A plain session is reused until it dies, and the next creation makes the same choice.
	//
	// The returned connection is the HTTP/2 leg wrapped in the carrier label - the wrapper exists
	// only so publishOffer records `h2` for a session that is not a recoverable fallback. Identity
	// of the underlying session is what this assertion is about.
	labelled, ok := session.(echHTTP2Session)
	require.True(t, ok, "the ECH refusal must fall back to the HTTP/2 leg")
	require.Same(t, h2Session, labelled.conn, "the ECH fallback must reuse the HTTP/2 leg it created")
	require.False(t, usedFallback(session),
		"the ECH fallback must stay non-recoverable: an ECH refusal says nothing about the UDP path")
	require.Equal(t, 1, h3Attempts, "the HTTP/2 fallback must not re-attempt the refused HTTP/3 leg")
	require.False(t, client.h3Cordoned(),
		"an ECH refusal armed the HTTP/3 network verdict: a configuration-level refusal is not "+
			"evidence that the node's UDP path is down")
}
