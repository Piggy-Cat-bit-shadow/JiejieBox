package openvpn

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/option"
	ovpn "github.com/sagernet/sing-openvpn"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

func TestApplyServerPushOptionsBuildsUserAddressPools(t *testing.T) {
	alicePrefix := netip.MustParsePrefix("10.8.0.64/26")
	options := option.OpenVPNServerEndpointOptions{
		Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.1/24")},
		Users: []option.VPNServerUser{
			{Username: "alice", Password: "secret", Address: badoption.Listable[netip.Prefix]{alicePrefix}},
			{Username: "bob", Password: "secret"},
		},
	}
	serverOptions := &ovpn.ServerOptions{}
	require.NoError(t, applyServerPushOptions(serverOptions, options))
	require.Equal(t, map[string][]netip.Prefix{"alice": {alicePrefix}}, serverOptions.Tunnel.UserAddressPools)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.8.0.1/24")}, serverOptions.Tunnel.AddressPools)
}

func TestApplyServerPushOptionsRejectsUserPoolOutsideServerAddress(t *testing.T) {
	options := option.OpenVPNServerEndpointOptions{
		Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.1/24")},
		Users: []option.VPNServerUser{
			{Username: "alice", Password: "secret", Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.9.0.0/26")}},
		},
	}
	err := applyServerPushOptions(&ovpn.ServerOptions{}, options)
	require.ErrorContains(t, err, "outside the server address pools")
}

func TestApplyServerPushOptionsRejectsOverlappingUserPools(t *testing.T) {
	options := option.OpenVPNServerEndpointOptions{
		Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.1/24")},
		Users: []option.VPNServerUser{
			{Username: "alice", Password: "secret", Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.64/26")}},
			{Username: "bob", Password: "secret", Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.96/27")}},
		},
	}
	err := applyServerPushOptions(&ovpn.ServerOptions{}, options)
	require.ErrorContains(t, err, "overlapping user address pools")
}
