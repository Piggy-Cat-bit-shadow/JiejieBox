package masque

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func newUDPNatCapacityTestContext() context.Context {
	ctx := service.ContextWithDefaultRegistry(context.Background())
	return service.ContextWith[adapter.NetworkManager](ctx, &stubNetworkManager{})
}

func TestServerEndpointSelectsUDPNatPacketQueueCapacity(t *testing.T) {
	created, err := NewServerEndpoint(
		newUDPNatCapacityTestContext(),
		nil,
		log.NewNOPFactory().Logger(),
		"m05-server-capacity",
		option.MASQUEServerEndpointOptions{
			MASQUEEndpointOptions: option.MASQUEEndpointOptions{MTU: 1500},
			Address:               badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.42.0.0/24")},
			Version:               badoption.Listable[int]{1},
			Path:                  "/",
		},
	)
	require.NoError(t, err)
	serverEndpoint, ok := created.(*ServerEndpoint)
	require.True(t, ok)
	require.NotNil(t, serverEndpoint.deviceOptions)
	require.Equal(t, masqueServerUDPNatPacketQueueCapacity, serverEndpoint.deviceOptions.UDPNatPacketQueueCapacity)
	require.Equal(t, 512, serverEndpoint.deviceOptions.UDPNatPacketQueueCapacity)
	require.False(t, serverEndpoint.deviceOptions.System)
}

func TestSharedDeviceOptionsHelperKeepsUDPNatCapacityDefault(t *testing.T) {
	for _, system := range []bool{false, true} {
		options := newDeviceOptions(
			newUDPNatCapacityTestContext(),
			log.NewNOPFactory().Logger(),
			nil,
			option.MASQUEEndpointOptions{System: system, MTU: 1500},
			0,
			nil,
		)
		require.NotNil(t, options)
		require.Zero(t, options.UDPNatPacketQueueCapacity, "shared client/default helper must not select the server capacity")
	}
}
