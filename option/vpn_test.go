package option

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildVPNAddressPools(t *testing.T) {
	serverPrefix := netip.MustParsePrefix("10.0.0.1/24")
	alicePrefix := netip.MustParsePrefix("10.0.0.64/26")
	bobPrefix := netip.MustParsePrefix("10.0.0.128/26")

	pools, err := BuildVPNAddressPools([]VPNServerUser{
		{Username: "alice", Password: "secret", Address: []netip.Prefix{alicePrefix}},
		{Username: "bob", Password: "secret", Address: []netip.Prefix{bobPrefix}},
		{Username: "carol", Password: "secret"},
	}, []netip.Prefix{serverPrefix})
	require.NoError(t, err)
	require.Equal(t, map[string][]netip.Prefix{
		"alice": {alicePrefix},
		"bob":   {bobPrefix},
	}, pools)

	noPools, err := BuildVPNAddressPools([]VPNServerUser{{Username: "carol", Password: "secret"}}, []netip.Prefix{serverPrefix})
	require.NoError(t, err)
	require.Nil(t, noPools, "users without reserved prefixes must not create a pools map")
}

func TestBuildVPNAddressPoolsAcceptsRepeatedIdenticalUsernamePool(t *testing.T) {
	serverPrefix := netip.MustParsePrefix("10.0.0.1/24")
	userPrefix := netip.MustParsePrefix("10.0.0.64/26")
	pools, err := BuildVPNAddressPools([]VPNServerUser{
		{Username: "alice", Password: "first", Address: []netip.Prefix{userPrefix}},
		{Username: "alice", Password: "second", Address: []netip.Prefix{userPrefix}},
	}, []netip.Prefix{serverPrefix})
	require.NoError(t, err)
	require.Equal(t, map[string][]netip.Prefix{"alice": {userPrefix}}, pools)
}

func TestBuildVPNAddressPoolsRejectsInvalidUserPools(t *testing.T) {
	serverPrefix := netip.MustParsePrefix("10.0.0.1/24")
	testCases := []struct {
		name   string
		users  []VPNServerUser
		prefix []netip.Prefix
	}{
		{
			name:   "missing username",
			users:  []VPNServerUser{{Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.64/26")}}},
			prefix: []netip.Prefix{serverPrefix},
		},
		{
			name: "conflicting pools for one username",
			users: []VPNServerUser{
				{Username: "alice", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.64/26")}},
				{Username: "alice", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.128/26")}},
			},
			prefix: []netip.Prefix{serverPrefix},
		},
		{
			name:   "unmasked prefix",
			users:  []VPNServerUser{{Username: "alice", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.65/26")}}},
			prefix: []netip.Prefix{serverPrefix},
		},
		{
			name:   "invalid prefix",
			users:  []VPNServerUser{{Username: "alice", Password: "secret", Address: []netip.Prefix{{}}}},
			prefix: []netip.Prefix{serverPrefix},
		},
		{
			name:   "outside server pools",
			users:  []VPNServerUser{{Username: "alice", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.1.0/26")}}},
			prefix: []netip.Prefix{serverPrefix},
		},
		{
			name:   "wider than server pool",
			users:  []VPNServerUser{{Username: "alice", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/23")}}},
			prefix: []netip.Prefix{serverPrefix},
		},
		{
			name: "overlapping pools",
			users: []VPNServerUser{
				{Username: "alice", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.64/26")}},
				{Username: "bob", Password: "secret", Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.96/27")}},
			},
			prefix: []netip.Prefix{serverPrefix},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := BuildVPNAddressPools(testCase.users, testCase.prefix)
			require.Error(t, err)
		})
	}
}
