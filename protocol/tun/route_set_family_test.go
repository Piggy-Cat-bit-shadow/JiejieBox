package tun

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
	"go4.org/netipx"
)

func routeSetFromPrefixes(t *testing.T, prefixes ...string) *netipx.IPSet {
	t.Helper()
	var builder netipx.IPSetBuilder
	for _, prefix := range prefixes {
		builder.AddPrefix(netip.MustParsePrefix(prefix))
	}
	set, err := builder.IPSet()
	require.NoError(t, err)
	return set
}

// TestRouteSetsAreJudgedPerAddressFamily is R78's matrix. The defect it guards: one flat include list made "only IPv4
// route sets configured" mean "every IPv6 destination is outside the include", so the whole IPv6 side of the platform's
// routing table was bypassed by a configuration that never mentioned IPv6.
//
// The cases are the four Codex named - single family, empty set, exclude priority, and a reload - because each of them
// resolves differently under a flat list and a per-family one.
func TestRouteSetsAreJudgedPerAddressFamily(t *testing.T) {
	v4Destination := netip.MustParseAddr("198.51.100.7")
	v6Destination := netip.MustParseAddr("2001:db8::7")
	v4Include := []*netipx.IPSet{routeSetFromPrefixes(t, "198.51.100.0/24")}
	otherV4Include := []*netipx.IPSet{routeSetFromPrefixes(t, "203.0.113.0/24")}
	v4Exclude := []*netipx.IPSet{routeSetFromPrefixes(t, "198.51.100.7/32")}

	cases := []struct {
		name    string
		include []*netipx.IPSet
		exclude []*netipx.IPSet
		address netip.Addr
		want    bool
	}{
		{
			name:    "single family: an IPv4 include does not constrain IPv6",
			include: v4Include,
			address: v6Destination,
			want:    false,
		},
		{
			name:    "single family: the IPv4 include carries an address inside it",
			include: v4Include,
			address: v4Destination,
			want:    false,
		},
		{
			name:    "single family: an IPv4 address outside the IPv4 include is bypassed",
			include: otherV4Include,
			address: v4Destination,
			want:    true,
		},
		{
			name:    "empty include: nothing is constrained",
			include: nil,
			address: v4Destination,
			want:    false,
		},
		{
			name:    "exclude wins for its own family",
			include: v4Include,
			exclude: v4Exclude,
			address: v4Destination,
			want:    true,
		},
		{
			name:    "an IPv4 exclude does not bypass an IPv6 destination",
			exclude: v4Exclude,
			address: v6Destination,
			want:    false,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			inbound := &Inbound{}
			inbound.storeRouteAddressSets(testCase.include, testCase.exclude)
			require.Equal(t, testCase.want, inbound.routeSetBypass(testCase.address))
		})
	}

	// Reload: the split must follow the flat lists, not lag behind them.
	inbound := &Inbound{}
	inbound.storeRouteAddressSets(otherV4Include, nil)
	require.True(t, inbound.routeSetBypass(v4Destination))
	inbound.storeRouteAddressSets(v4Include, nil)
	require.False(t, inbound.routeSetBypass(v4Destination))
}
