//go:build with_quic

package masque

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// TestClientEndpointStaticAddressReachesState proves the option flows through the whole
// client stack: configuration -> protocol/masque -> transport/masque connect ->
// clientSession.setAddresses -> UpdateConfiguration -> endpoint state.localAddresses.
// Without sending an ADDRESS_REQUEST, the configured prefix must be published as ready.
func TestClientEndpointStaticAddressReachesState(t *testing.T) {
	requireHTTP3Client(t)

	serverPrefix := netip.MustParsePrefix(connectIPPrefix)
	_, port := startConnectIPServer(t, serverPrefix)
	staticAddress := netip.MustParsePrefix("10.42.0.200/32")

	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       3,
		Path:          "/",
		Username:      connectIPUser,
		Password:      connectIPPassword,
		Address:       badoption.Listable[netip.Prefix]{staticAddress},
	}
	clientOptions.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.test",
		Insecure:   true,
	}
	clientContext := service.ContextWithDefaultRegistry(context.Background())
	clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
	created, err := NewClientEndpoint(clientContext, nil, logger, "static-ip-client", clientOptions)
	require.NoError(t, err)
	clientEndpoint, isClient := created.(*ClientEndpoint)
	require.True(t, isClient)
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, clientEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })

	require.Eventually(t, func() bool {
		return clientEndpoint.state.Load().configured
	}, 15*time.Second, 5*time.Millisecond,
		"the client endpoint never published its static address configuration")
	require.Equal(t, []netip.Prefix{staticAddress}, clientEndpoint.state.Load().localAddresses,
		"the configured static address must become the endpoint's local address state")
}

// TestClientEndpointRejectsInvalidTunnelOptions proves the protocol option and the HTTP/2
// CONNECT mode are passed from the endpoint options into the transport client, whose
// validation is the one that decides whether the tunnel format is known.
func TestClientEndpointRejectsInvalidTunnelOptions(t *testing.T) {
	requireHTTP3Client(t)

	logger := log.NewNOPFactory().Logger()
	for _, testCase := range []struct {
		name             string
		protocol         string
		http2ConnectMode string
		errorContains    string
	}{
		{name: "protocol", protocol: "bad protocol", errorContains: "invalid tunnel protocol"},
		{name: "http2 mode", http2ConnectMode: "unknown", errorContains: "unknown HTTP/2 CONNECT mode"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			baseOptions := option.MASQUEClientEndpointOptions{
				ServerOptions:    option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
				Version:          2,
				Path:             "/",
				Protocol:         testCase.protocol,
				HTTP2ConnectMode: testCase.http2ConnectMode,
			}
			baseOptions.TLS = &option.OutboundTLSOptions{
				Enabled:    true,
				ServerName: "example.test",
				Insecure:   true,
			}
			clientContext := service.ContextWithDefaultRegistry(context.Background())
			clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
			_, err := NewClientEndpoint(clientContext, nil, logger, "invalid-option-client", baseOptions)
			require.ErrorContains(t, err, testCase.errorContains)
		})
	}
}
