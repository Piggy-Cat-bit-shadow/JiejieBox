//go:build with_quic

package masque

// P3-Q01: the production ClientEndpoint in on-demand mode must also recover when a peer accepts
// the CONNECT-IP request and keeps the carrier alive without ever assigning an address. This is
// the default 15s owner deadline end to end, against a real loopback HTTP/3 peer: after the first
// generation is retired, the replacement gets a valid ADDRESS_ASSIGN and the endpoint's normal
// on-demand wait/demand path sees that new ready generation.

import (
	"context"
	stdTLS "crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/adapter"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

type setupTimeoutRealPeer struct {
	address  string
	attempts atomic.Int32
}

func startSetupTimeoutRealPeer(t *testing.T, onTunnel func(attempt int, writer http.ResponseWriter, request *http.Request)) *setupTimeoutRealPeer {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)
	peer := &setupTimeoutRealPeer{}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	peer.address = packetConn.LocalAddr().String()
	server := &http3.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodConnect {
				writer.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			onTunnel(int(peer.attempts.Add(1)), writer, request)
		}),
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{certificate},
			NextProtos:   []string{http3.NextProtoH3},
		},
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       60 * time.Second,
			EnableDatagrams:      true,
		},
		EnableDatagrams: true,
	}
	go func() { _ = server.Serve(packetConn) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return peer
}

func setupTimeoutRealPeerPort(t *testing.T, address string) uint16 {
	t.Helper()
	_, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	return uint16(port)
}

func TestOnDemandEndpointRecoversWhenFirstSetupNeverGetsAnAddress(t *testing.T) {
	requireHTTP3Client(t)
	// ADDRESS_ASSIGN(RequestID=1, 10.77.0.2/32): type 1, length 7, payload
	// request-id varint 1 | version 4 | IPv4 bytes | prefix bits 32.
	assignAddress := []byte{0x01, 0x07, 0x01, 0x04, 10, 77, 0, 2, 32}
	peer := startSetupTimeoutRealPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Capsule-Protocol", "?1")
		writer.WriteHeader(http.StatusOK)
		if flusher, ok := writer.(http.Flusher); ok {
			flusher.Flush()
		}
		if attempt > 1 {
			_, _ = writer.Write(assignAddress)
			if flusher, ok := writer.(http.Flusher); ok {
				flusher.Flush()
			}
		}
		<-request.Context().Done()
	})
	endpoint := startOnDemandConnectIPClient(t, setupTimeoutRealPeerPort(t, peer.address))
	require.Eventually(t, func() bool { return peer.attempts.Load() >= 1 }, 10*time.Second, time.Millisecond,
		"the controlled peer never received the first CONNECT-IP request")

	// The default owner setup deadline is C.TCPTimeout (15s); the retry follows after the loop's
	// first backoff. Wait through both without asking the endpoint for another demand.
	require.Eventually(t, func() bool { return peer.attempts.Load() >= 2 }, 35*time.Second, 5*time.Millisecond,
		"a peer that holds CONNECT-IP open without assigning an address must hit the owner setup deadline and reconnect")
	waitForSessionReady(t, endpoint, 15*time.Second)
	require.True(t, endpoint.client.Ready())
	state := endpoint.state.Load()
	require.True(t, state.configured)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, state.localAddresses)
	require.GreaterOrEqual(t, endpoint.client.ResidencyLedger().Terminated, uint64(1),
		"the stalled on-demand generation must have been terminated before the replacement became ready")

	// The ordinary on-demand waiter now resolves against the replacement generation.
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, endpoint.waitReady(waitCtx))
	snapshot, disposition := endpoint.OnDemandSuspendState()
	require.Equal(t, adapter.OnDemandSuspendReady, disposition)
	require.NotNil(t, snapshot)

	socket, err := endpoint.ListenPacket(context.Background(), M.SocksaddrFrom(netip.MustParseAddr("10.99.0.1"), 5353))
	require.NoError(t, err, "the recovered on-demand generation must accept a real business socket")
	_ = socket.Close()
}
