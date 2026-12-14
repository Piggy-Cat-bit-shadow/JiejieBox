package wireguard

import (
	"net/netip"
	"testing"

	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

func TestSystemDeviceDefersNameAndDialerUntilStart(t *testing.T) {
	dialerCalls := 0
	instance, err := newSystemDevice(DeviceOptions{
		MTU: 1500,
		Address: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.1/24"),
		},
		CreateDialer: func(interfaceName string) N.Dialer {
			dialerCalls++
			return nil
		},
	})
	require.NoError(t, err)
	require.Empty(t, instance.options.Name, "OpenTun chooses the automatic interface name at Start")
	require.Nil(t, instance.dialer, "the interface dialer is created in Start, after the TUN exists")
	require.Zero(t, dialerCalls, "the dialer factory must not run before the interface name is known")
	name, err := instance.Name()
	require.NoError(t, err)
	require.Empty(t, name)
	require.Equal(t, netip.MustParseAddr("10.0.0.1"), instance.Inet4Address())
}
