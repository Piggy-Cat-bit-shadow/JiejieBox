//go:build with_trusttunnel && with_quic

package trusttunnel

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"

	"github.com/stretchr/testify/require"
)

// startTestRelayWith starts the middlebox with different targets for the two legs: TCP reaches the
// node, UDP reaches whatever the caller names.
//
// The production fallback only ever has one server, so this shape exists for exactly one question:
// what happens when the UDP path reaches a peer that completes its QUIC handshake and then says
// nothing. With different targets the TCP leg stays healthy, so a client that still works proves the
// fallback, and the UDP leg can be the silent peer without also breaking the carrier that saves it.
func startTestRelayWith(t *testing.T, serverTCP, serverUDP M.Socksaddr) *testRelay {
	t.Helper()
	var (
		tcpProxy  net.Listener
		udpSocket net.PacketConn
		err       error
	)
	seed := uint64(time.Now().UnixNano())
	for attempt := 0; attempt < 512; attempt++ {
		port := 20000 + int((seed+uint64(attempt)*2654435761)%30000)
		address := fmt.Sprintf("127.0.0.1:%d", port)
		tcpProxy, err = net.Listen("tcp", address)
		if err != nil {
			tcpProxy = nil
			continue
		}
		udpSocket, err = net.ListenPacket("udp", address)
		if err == nil {
			break
		}
		_ = tcpProxy.Close()
		tcpProxy = nil
	}
	require.NotNil(t, tcpProxy, "no port was free for both TCP and UDP")
	require.NotNil(t, udpSocket)

	relay := &testRelay{
		addr:      M.SocksaddrFromNet(tcpProxy.Addr()),
		serverTCP: serverTCP,
		serverUDP: serverUDP,
		tcpProxy:  tcpProxy,
		udpSocket: udpSocket,
	}
	// The UDP leg forwards to the silent peer, so it must not blackhole: a blackhole would prove
	// nothing about SETTINGS, because no handshake would complete at all.
	relay.blackhole.Store(false)
	go relay.serveTCP()
	go relay.serveUDP()
	t.Cleanup(relay.close)
	return relay
}

// startSilentHTTP3Server starts a QUIC listener that completes the handshake with the NODE's own
// certificate and then never sends an HTTP/3 SETTINGS frame.
//
// The certificate is the node's on purpose: with a certificate of its own the client would refuse the
// peer during the TLS handshake, and the case would prove "a wrong certificate is rejected" instead of
// "a peer that completed the handshake is not deliverable". Only the silence after the handshake is
// the variable.
func startSilentHTTP3Server(t *testing.T, serverTLS *testTLSConfig) *quic.Listener {
	t.Helper()
	config := serverTLS.config.Clone()
	config.NextProtos = []string{http3.NextProtoH3}
	listener, err := quic.ListenAddr("127.0.0.1:0", config, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
		MaxIdleTimeout:       10 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept(context.Background())
			if acceptErr != nil {
				return
			}
			// Hold the connection open without ever writing: no SETTINGS, no frames, no answer.
			_ = conn
		}
	}()
	return listener
}

// publishedCarriers counts what publishOffer announced, by carrier.
//
// The final session type is NOT the discriminating signal. A silent HTTP/3 peer is eventually
// abandoned and the demand lands on the kept HTTP/2 session either way - with the gate and without it
// - so a test that only reads the surviving session cannot tell the two worlds apart. What differs is
// whether the silent candidate was ever PUBLISHED: publishOffer logs the carrier of the session it
// just published, and that is the event the failure mode is made of.
func publishedCarriers(logger *recordingContextLogger) (h3 int, h2 int) {
	for _, message := range logger.debugMessages() {
		const marker = " session to "
		index := strings.Index(message, marker)
		if index < 0 || !strings.Contains(message, " opened (id ") {
			continue
		}
		carrier := strings.TrimPrefix(message[:index], "trusttunnel: ")
		switch carrier {
		case ProtocolHTTP3:
			h3++
		case ProtocolHTTP2:
			h2++
		}
	}
	return h3, h2
}

// TestASilentHTTP3PeerIsNeverPublishedAsTheSession is H3-04's production-boundary case.
//
// The fixture is the incident's shape, not a unit stub: the node is a real TrustTunnel service (TCP
// and UDP) and the client dials it through a relay. Only the relay's UDP leg is diverted, to a peer
// that completes the QUIC handshake with the node's certificate and then never sends HTTP/3 SETTINGS.
// The demand must end up on the kept HTTP/2 session, and - the discriminating part - the silent
// candidate must never be announced as a published session.
//
// Removing the SETTINGS wait makes this test fail on the publish count, not on the payload: the silent
// session gets published (and retires the healthy HTTP/2) before the first CONNECT discovers it is
// dead. Both outcomes are visible in the same run log, so the two worlds are distinguishable.
func TestASilentHTTP3PeerIsNeverPublishedAsTheSession(t *testing.T) {
	node := startDualProtocolTestServer(t)
	silent := startSilentHTTP3Server(t, node.serverTLS)
	relay := startTestRelayWith(t, node.address, M.SocksaddrFromNet(silent.Addr()))

	// The shipped bound is ten seconds; the test pays it once, so shorten it. The gate's behaviour is
	// unchanged: a peer that never sends SETTINGS still cannot pass.
	previousTimeout := http3SettingsTimeout
	http3SettingsTimeout = 2 * time.Second
	t.Cleanup(func() { http3SettingsTimeout = previousTimeout })

	logger := newRecordingContextLogger()
	client, err := NewClient(ClientOptions{
		Context:      context.Background(),
		Logger:       logger,
		Dialer:       relay,
		Server:       relay.addr,
		TLSConfig:    node.client,
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "silent-h3-peer",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	echo := startEchoServer(t)
	ctx := testContext(t)

	conn, err := client.DialContext(ctx, echo)
	require.NoError(t, err, "the demand must still be served, over the HTTP/2 fallback")
	echoRoundTrip(t, conn, 4096)
	require.NoError(t, conn.Close())

	require.True(t, fallbackSessionOf(client),
		"the surviving session must be the HTTP/2 fallback: %v", logger.debugMessages())

	h3Published, h2Published := publishedCarriers(logger)
	require.GreaterOrEqual(t, h2Published, 1,
		"the HTTP/2 fallback must have been published: %v", logger.debugMessages())
	require.Zero(t, h3Published,
		"a peer that completed the handshake and never sent SETTINGS was published as a session: %v",
		logger.debugMessages())
}

var _ = tls.Config{}
