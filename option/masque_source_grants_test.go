package option

import (
	"context"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildMASQUESourceGrantsRequiresConfiguredIdentity(t *testing.T) {
	users := []VPNServerUser{
		{Username: "alice", Password: "one"},
		{Username: "bob", Password: "two"},
	}
	alicePrefix := netip.MustParsePrefix("192.168.50.0/24")
	bobPrefix := netip.MustParsePrefix("192.168.60.0/24")
	grants, err := BuildMASQUESourceGrants(users, map[string][]netip.Prefix{
		"alice": {alicePrefix},
		"bob":   {bobPrefix},
	})
	require.NoError(t, err)
	require.Equal(t, map[string][]netip.Prefix{
		"alice": {alicePrefix},
		"bob":   {bobPrefix},
	}, grants)

	empty, err := BuildMASQUESourceGrants(users, nil)
	require.NoError(t, err)
	require.Nil(t, empty)

	for _, testCase := range []struct {
		name   string
		users  []VPNServerUser
		grants map[string][]netip.Prefix
	}{
		{name: "no configured users", grants: map[string][]netip.Prefix{"alice": {alicePrefix}}},
		{name: "empty username", users: users, grants: map[string][]netip.Prefix{"": {alicePrefix}}},
		{name: "unknown username", users: users, grants: map[string][]netip.Prefix{"carol": {alicePrefix}}},
		{name: "unmasked prefix", users: users, grants: map[string][]netip.Prefix{"alice": {netip.MustParsePrefix("192.168.50.1/24")}}},
		{name: "invalid prefix", users: users, grants: map[string][]netip.Prefix{"alice": {{}}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := BuildMASQUESourceGrants(testCase.users, testCase.grants)
			require.Error(t, err)
		})
	}
}

func TestMASQUEServerOptionsJSONSourceGrants(t *testing.T) {
	var options MASQUEServerEndpointOptions
	err := options.UnmarshalJSONContext(context.Background(), []byte(`{
		"version": 1,
		"address": ["198.18.0.1/24"],
		"users": [{"username":"alice","password":"secret"}],
		"source_grants": {"alice": ["192.168.50.0/24"]}
	}`))
	require.NoError(t, err)
	require.Equal(t, map[string][]netip.Prefix{
		"alice": {netip.MustParsePrefix("192.168.50.0/24")},
	}, options.SourceGrants,
		"the server-local site-to-site grant must be expressible in the public JSON configuration")
}
