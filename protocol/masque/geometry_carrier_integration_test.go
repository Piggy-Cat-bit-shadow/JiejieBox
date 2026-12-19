//go:build with_quic

package masque

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// startDualVersionConnectIPServer starts the production server endpoint on both HTTP/3 (UDP) and
// HTTP/2 (TCP) on the same loopback port. The dual carrier proves that a data-plane concern can
// change the protocol of the replacement session without changing the authority, credentials,
// inner prefix or router.
func startDualVersionConnectIPServer(t *testing.T, prefix netip.Prefix, router adapter.Router) (*ServerEndpoint, uint16) {
	t.Helper()
	// net/http and QUIC bind separate sockets; ListenPort=0 would choose a different ephemeral
	// port for each, so reserve one numeric port that is free for both TCP and UDP and give it to
	// the endpoint explicitly.
	var listenPort uint16
	for attempt := range 32 {
		tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		port := uint16(tcpListener.Addr().(*net.TCPAddr).Port)
		packetConn, udpErr := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(port)})
		_ = tcpListener.Close()
		if udpErr != nil {
			_ = packetConn.Close()
			if attempt == 31 {
				require.NoError(t, udpErr)
			}
			continue
		}
		_ = packetConn.Close()
		listenPort = port
		break
	}
	require.NotZero(t, listenPort)
	logger := log.NewNOPFactory().Logger()
	certPEM, keyPEM := newLoopbackCertificate(t)
	serverContext := service.ContextWithDefaultRegistry(context.Background())
	serverContext = service.ContextWith[adapter.NetworkManager](serverContext, &stubNetworkManager{})
	created, err := NewServerEndpoint(serverContext, router, logger, "connect-ip-server-dual",
		option.MASQUEServerEndpointOptions{
			MASQUEEndpointOptions: option.MASQUEEndpointOptions{MTU: 1500},
			ListenOptions: option.ListenOptions{
				Listen:     common.Ptr(badoption.Addr(netip.AddrFrom4([4]byte{127, 0, 0, 1}))),
				ListenPort: listenPort,
			},
			Version: badoption.Listable[int]{2, 3},
			Address: badoption.Listable[netip.Prefix]{prefix},
			Path:    "/",
			Users:   []option.VPNServerUser{{Username: connectIPUser, Password: connectIPPassword}},
			InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
				TLS: &option.InboundTLSOptions{
					Enabled:     true,
					ServerName:  "example.test",
					Certificate: []string{certPEM},
					Key:         badoption.Listable[string]{keyPEM},
				},
			},
		})
	require.NoError(t, err)
	serverEndpoint, isServer := created.(*ServerEndpoint)
	require.True(t, isServer)
	// A Scope owns the endpoint's listener/device/TLS resources, exactly like the Box lifecycle.
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, serverEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, serverEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, serverEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	udpAddress := serverEndpoint.listener.UDPConn().LocalAddr().(*net.UDPAddr)
	tcpAddress := serverEndpoint.listener.TCPListener().Addr().(*net.TCPAddr)
	require.Equal(t, udpAddress.Port, tcpAddress.Port,
		"the dual-version server must bind HTTP/3 and HTTP/2 to the same port for one authority")
	return serverEndpoint, uint16(udpAddress.Port)
}

// startGeometryConnectIPClient starts the production client endpoint with the same 1200-byte outer
// QUIC geometry the real detour clamp uses when a lower tunnel leaves exactly QUIC's minimum
// Initial size. The inner MTU stays the product default (1280).
func startGeometryConnectIPClient(t *testing.T, port uint16) *ClientEndpoint {
	t.Helper()
	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       3,
		Path:          "/",
		Username:      connectIPUser,
		Password:      connectIPPassword,
		HTTP3Options: option.QUICOptions{
			InitialPacketSize:        1200,
			InitialPacketSizeCeiling: 1200,
			DisablePathMTUDiscovery:  true,
		},
	}
	clientOptions.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.test",
		Insecure:   true,
	}
	clientContext := service.ContextWithDefaultRegistry(context.Background())
	clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
	created, err := NewClientEndpoint(clientContext, nil, logger, "connect-ip-client-geometry", clientOptions)
	require.NoError(t, err)
	clientEndpoint, isClient := created.(*ClientEndpoint)
	require.True(t, isClient)
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, clientEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return clientEndpoint
}

func geometryIPv4Packet(size int, source, destination netip.Addr) []byte {
	packet := make([]byte, size)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:4], uint16(size))
	packet[8] = 64
	packet[9] = 17
	sourceBytes := source.As4()
	destinationBytes := destination.As4()
	copy(packet[12:16], sourceBytes[:])
	copy(packet[16:20], destinationBytes[:])
	for i := 20; i < size; i++ {
		packet[i] = byte(i)
	}
	return packet
}

// TestH3DatagramGeometryFailureFallsBackToH2AndRebuildsTheInnerStack is the endpoint-level
// composition of the geometry feedback: the production ClientEndpoint owns the deferred inner stack
// and the production ServerEndpoint serves both carriers. It proves that a full-size inner packet
// refused by the 1200-byte outer H3 DATAGRAM budget:
//
//  1. ends the H3 session and reports its stack generation as released;
//  2. arms the H3 verdict so the replacement session is HTTP/2 on the same server authority;
//  3. rebuilds the inner stack as a new generation when a new business flow needs it;
//  4. carries a real TCP echo through the replacement HTTP/2 capsule tunnel.
func TestH3DatagramGeometryFailureFallsBackToH2AndRebuildsTheInnerStack(t *testing.T) {
	requireHTTP3Client(t)
	serverPrefix := netip.MustParsePrefix(connectIPPrefix)
	echoPort := startCarrierEcho(t)
	router := &carrierRouter{}
	_, port := startDualVersionConnectIPServer(t, serverPrefix, router)
	clientEndpoint := startGeometryConnectIPClient(t, port)
	waitForSessionReady(t, clientEndpoint, 20*time.Second)
	require.EqualValues(t, uint32(transportHTTP.TunnelTransportHTTP3), clientEndpoint.sessionTransport.Load(),
		"the initial session must be established over HTTP/3")
	require.Zero(t, clientEndpoint.httpClient.HTTP3Verdict().BrokenUntil)

	facade := deferredOf(t, clientEndpoint)
	require.False(t, facade.Built(), "the stack must not be built before any demand")
	innerDestination := M.SocksaddrFrom(netip.AddrFrom4([4]byte{10, 42, 0, 0}), echoPort)
	before := carrierRoundTrip(t, clientEndpoint, innerDestination, "before-geometry-failure")
	beforeDiagnostics := facade.Diagnostics()
	require.True(t, beforeDiagnostics.Built)
	require.Equal(t, 1, beforeDiagnostics.Builds)
	require.EqualValues(t, 1, beforeDiagnostics.Generation)
	require.EqualValues(t, 1, router.flows.Load())

	// A full-size IPv4 packet is valid on the wire and matches the server-advertised inner route;
	// only the HTTP/3 DATAGRAM geometry cannot carry it at the constrained outer size.
	source, _ := clientEndpoint.PortAddresses()
	require.True(t, source.Is4())
	packet := geometryIPv4Packet(1280, source, netip.MustParseAddr("10.42.0.1"))
	require.NoError(t, clientEndpoint.WritePackets([][]byte{packet}))

	require.Eventually(t, func() bool {
		return clientEndpoint.sessionTransport.Load() == uint32(transportHTTP.TunnelTransportHTTP2) &&
			clientEndpoint.state.Load().configured && clientEndpoint.client.Ready()
	}, 20*time.Second, 10*time.Millisecond,
		"the geometry-failed H3 session must be replaced by an HTTP/2 tunnel on the same authority")

	verdict := clientEndpoint.httpClient.HTTP3Verdict()
	require.False(t, verdict.BrokenUntil.IsZero(),
		"the H3 data-plane geometry failure must be remembered by the carrier owner")
	require.Positive(t, verdict.Backoff)
	require.False(t, facade.Built(),
		"the failed session's inner stack generation must be released while the replacement session waits for demand")
	require.GreaterOrEqual(t, facade.Diagnostics().Releases, 1,
		"session retirement must run the real inner-stack release")
	_ = before.Close()

	after := carrierRoundTrip(t, clientEndpoint, innerDestination, "after-geometry-failure")
	afterDiagnostics := facade.Diagnostics()
	require.True(t, afterDiagnostics.Built, "the first demand on the replacement session must rebuild the stack")
	require.Equal(t, beforeDiagnostics.Builds+1, afterDiagnostics.Builds,
		"the replacement stack must be a new built generation, not the released one")
	require.Greater(t, afterDiagnostics.Generation, beforeDiagnostics.Generation,
		"the rebuilt stack must advance the deferred-device generation")
	require.EqualValues(t, 2, router.flows.Load(),
		"the replacement HTTP/2 session must carry the new business flow to the server router")
	_ = after.Close()
}
