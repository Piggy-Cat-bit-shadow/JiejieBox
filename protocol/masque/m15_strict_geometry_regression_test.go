//go:build with_quic

package masque

import (
	"context"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"net/netip"
	"testing"
	"time"
)

func startStrictGeometryReviewClient(t *testing.T, port uint16) *ClientEndpoint {
	t.Helper()
	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       3, DisableVersionFallback: true,
		Path:     "/",
		Username: connectIPUser,
		Password: connectIPPassword,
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

func TestIndependentM15StrictGeometryFailureDoesNotFallBack(t *testing.T) {
	requireHTTP3Client(t)
	router := &carrierRouter{}
	echoPort := startCarrierEcho(t)
	_, port := startDualVersionConnectIPServer(t, netip.MustParsePrefix(connectIPPrefix), router)
	endpoint := startStrictGeometryReviewClient(t, port)
	waitForSessionReady(t, endpoint, 20*time.Second)
	require.EqualValues(t, transportHTTP.TunnelTransportHTTP3, endpoint.sessionTransport.Load())
	before := carrierRoundTrip(t, endpoint, M.SocksaddrFrom(netip.AddrFrom4([4]byte{10, 42, 0, 0}), echoPort), "strict-before-geometry-failure")
	defer before.Close()
	source, _ := endpoint.PortAddresses()
	require.True(t, source.Is4())
	require.NoError(t, endpoint.WritePackets([][]byte{geometryIPv4Packet(1280, source, netip.MustParseAddr("10.42.0.1"))}))
	until := time.Now().Add(7 * time.Second)
	for time.Now().Before(until) {
		transport := transportHTTP.TunnelTransport(endpoint.sessionTransport.Load())
		if transport == transportHTTP.TunnelTransportHTTP2 && endpoint.client.Ready() {
			verdict := endpoint.httpClient.HTTP3Verdict()
			t.Fatalf("strict DisableVersionFallback=true entered ready HTTP/2 after H3 geometry failure (brokenUntil=%v backoff=%v)", verdict.BrokenUntil, verdict.Backoff)
		}
		time.Sleep(10 * time.Millisecond)
	}
	require.True(t, endpoint.httpClient.HTTP3Verdict().BrokenUntil.IsZero(), "strict H3 must not arm a fallback verdict")
}
