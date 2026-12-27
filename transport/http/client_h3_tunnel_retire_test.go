//go:build with_quic

package http

import (
	"context"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

// TestH3TunnelWindowExpiryRetiresConnectionWaitingForSettings pins the connection whose wait for
// HTTP/3 has ended: a peer completes the QUIC handshake and sends no SETTINGS; the tunnel's own
// window expires before the CONNECT header is written, and the attempt falls back. That
// connection must leave the new-request pool. Otherwise the next HTTP/3 attempt opens a request
// stream on the same connection and pays the whole window again, even though a fresh connection
// would answer (LX 1172f8899 retired the connection on this path for exactly this reason).
func TestH3TunnelWindowExpiryRetiresConnectionWaitingForSettings(t *testing.T) {
	address, accepted := startSettingsSwitchH3Server(t)
	tcp := &recordingDialer{err: E.New("tcp fallback reached")}
	client := newNoExtendedConnectClient(t, address, tcp)
	t.Cleanup(func() { _ = client.Close() })
	previous := http3TunnelEstablishTimeout
	http3TunnelEstablishTimeout = 150 * time.Millisecond
	t.Cleanup(func() { http3TunnelEstablishTimeout = previous })

	started := time.Now()
	_, _, transport, err := client.openTunnel(context.Background(), tunnelRequestForTest())
	first := time.Since(started)
	require.Error(t, err)
	require.Equal(t, TunnelTransportUnknown, transport)
	require.Equal(t, 1, tcp.calls, "nothing was written, so the first window must still reach the fallback")
	require.Zero(t, client.http3Broken.Load(), "our own window is not an H3 transport verdict")
	require.False(t, client.http3TunnelAmbiguous(time.Now()),
		"nothing was written, so the possibly-sent window must not be armed")
	require.Equal(t, int32(1), accepted.Load())
	require.Less(t, first, 2*time.Second)

	_, stream, transport, err := client.openTunnel(context.Background(), tunnelRequestForTest())
	require.NoError(t, err, "the fresh connection sends SETTINGS and answers the tunnel")
	require.Equal(t, TunnelTransportHTTP3, transport)
	require.Equal(t, int32(2), accepted.Load(),
		"the next HTTP/3 attempt must dial a fresh connection, not wait on the one whose SETTINGS wait ended")
	require.Equal(t, 1, tcp.calls, "the fresh HTTP/3 connection must not need the fallback")
	require.NotNil(t, stream)
	_ = stream.Close()
}

// startSettingsSwitchH3Server models one stalled connection followed by healthy ones:
// connection #1 completes QUIC but never sends SETTINGS; connections #2+ are served by a real
// HTTP/3 server that answers CONNECT-IP with 200.
func startSettingsSwitchH3Server(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	tlsConfig := testServerTLSConfig(t)
	tlsConfig.NextProtos = []string{http3.NextProtoH3}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	listener, err := quic.ListenEarly(packetConn, tlsConfig, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
		MaxIdleTimeout:       60 * time.Second,
		EnableDatagrams:      true,
	})
	require.NoError(t, err)

	healthy := &http3.Server{
		EnableDatagrams: true,
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Capsule-Protocol", "?1")
			writer.WriteHeader(http.StatusOK)
			if flusher, ok := writer.(http.Flusher); ok {
				flusher.Flush()
			}
			<-request.Context().Done()
		}),
	}
	accepted := &atomic.Int32{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		_ = listener.Close()
		_ = healthy.Close()
		_ = packetConn.Close()
	})
	go func() {
		for {
			conn, acceptErr := listener.Accept(ctx)
			if acceptErr != nil {
				return
			}
			if accepted.Add(1) == 1 {
				go func() {
					for {
						stream, streamErr := conn.AcceptStream(ctx)
						if streamErr != nil {
							return
						}
						_ = stream // never read, never answer, never send SETTINGS
					}
				}()
				continue
			}
			go func() { _ = healthy.ServeQUICConn(conn) }()
		}
	}()
	return packetConn.LocalAddr().String(), accepted
}

// TestH3TunnelWindowExpiryRetiredConnectionClosesWithoutIdleTimeout is the lifetime half: the
// non-GOAWAY retired connection must not wait for an idle timeout that QUIC keepalive can suppress
// forever. With keepalive far shorter than the idle timeout it closes as soon as its stream ends,
// and the retired bookkeeping goes with it.
func TestH3TunnelWindowExpiryRetiredConnectionClosesWithoutIdleTimeout(t *testing.T) {
	address, accepted := startSettingsSwitchH3Server(t)
	tcp := &recordingDialer{err: E.New("tcp fallback reached")}
	client := newNoExtendedConnectClient(t, address, tcp)
	t.Cleanup(func() { _ = client.Close() })
	h3 := client.http3.(*http3ClientImpl)
	h3.quicConfig.KeepAlivePeriod = 100 * time.Millisecond
	h3.quicConfig.MaxIdleTimeout = 500 * time.Millisecond
	previous := http3TunnelEstablishTimeout
	http3TunnelEstablishTimeout = 150 * time.Millisecond
	t.Cleanup(func() { http3TunnelEstablishTimeout = previous })

	_, _, _, err := client.openTunnel(context.Background(), tunnelRequestForTest())
	require.Error(t, err)
	require.Equal(t, int32(1), accepted.Load())
	h3.access.Lock()
	var cc *http3.ClientConn
	for conn := range h3.retiredConns {
		cc = conn
		break
	}
	h3.access.Unlock()
	if cc != nil {
		require.Eventually(t, func() bool { return cc.Context().Err() != nil }, 2*time.Second, 10*time.Millisecond,
			"a window-retired connection must close once its streams end, not wait for keepalive/idle expiry")
	}
	require.Eventually(t, func() bool {
		h3.access.Lock()
		defer h3.access.Unlock()
		return len(h3.retiredConns) == 0
	}, 2*time.Second, 10*time.Millisecond, "the retired entry must be cleared")
}

// TestH3TunnelWindowRetirementKeepsActiveSharedStreamUntilItEnds is the shared-stream half:
// a healthy tunnel stream already on the connection must survive another attempt's window expiry,
// and the retired connection must close promptly when that last stream is closed.
func TestH3TunnelWindowRetirementKeepsActiveSharedStreamUntilItEnds(t *testing.T) {
	address := startB43FirstTunnelThenStallServer(t)
	client := newTunnelTransportClient(t, address)
	t.Cleanup(func() { _ = client.Close() })
	h3 := client.http3.(*http3ClientImpl)
	h3.quicConfig.KeepAlivePeriod = 100 * time.Millisecond
	h3.quicConfig.MaxIdleTimeout = 500 * time.Millisecond
	previous := http3TunnelEstablishTimeout
	http3TunnelEstablishTimeout = 150 * time.Millisecond
	t.Cleanup(func() { http3TunnelEstablishTimeout = previous })

	_, shared, transport, err := client.openTunnel(context.Background(), tunnelRequestForTest())
	require.NoError(t, err)
	require.Equal(t, TunnelTransportHTTP3, transport)
	require.NotNil(t, shared)
	h3.access.Lock()
	cc := h3.conn
	h3.access.Unlock()
	require.NotNil(t, cc)

	_, _, _, err = client.openTunnel(context.Background(), tunnelRequestForTest())
	require.Error(t, err, "the second CONNECT is stalled past the window")
	h3.access.Lock()
	_, retired := h3.retiredConns[cc]
	h3.access.Unlock()
	require.True(t, retired)
	require.NoError(t, cc.Context().Err(), "retiring the connection must not kill the shared tunnel stream")
	deadliner, ok := shared.(interface{ SetWriteDeadline(time.Time) error })
	require.True(t, ok)
	require.NoError(t, deadliner.SetWriteDeadline(time.Now().Add(time.Second)))
	_, err = shared.Write([]byte("still alive"))
	require.NoError(t, err, "the shared stream must still be writable after the second attempt retired the connection")

	require.NoError(t, shared.Close())
	require.Eventually(t, func() bool { return cc.Context().Err() != nil }, 2*time.Second, 10*time.Millisecond,
		"closing the last shared stream must close the window-retired connection")
	require.Eventually(t, func() bool {
		h3.access.Lock()
		defer h3.access.Unlock()
		_, stillRetired := h3.retiredConns[cc]
		return !stillRetired
	}, 2*time.Second, 10*time.Millisecond, "the retired entry must be cleared")
}

// startB43FirstTunnelThenStallServer answers the first CONNECT-IP with 200 and keeps that stream
// open; every later CONNECT waits for its own cancellation, so the client's tunnel window expires
// while the first stream is still active on the connection.
func startB43FirstTunnelThenStallServer(t *testing.T) string {
	t.Helper()
	tlsConfig := testServerTLSConfig(t)
	tlsConfig.NextProtos = []string{http3.NextProtoH3}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	var requests atomic.Int32
	server := &http3.Server{
		TLSConfig:       tlsConfig,
		EnableDatagrams: true,
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       60 * time.Second,
			EnableDatagrams:      true,
		},
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if requests.Add(1) > 1 {
				select {
				case <-time.After(time.Second):
				case <-request.Context().Done():
				}
				return
			}
			writer.Header().Set("Capsule-Protocol", "?1")
			writer.WriteHeader(http.StatusOK)
			if flusher, ok := writer.(http.Flusher); ok {
				flusher.Flush()
			}
			<-request.Context().Done()
		}),
	}
	go func() { _ = server.Serve(packetConn) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return packetConn.LocalAddr().String()
}
