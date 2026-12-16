package tun

import (
	"net/netip"
	"os"
	"testing"

	"github.com/sagernet/sing-box/common/srs"

	"github.com/stretchr/testify/require"
	"go4.org/netipx"
)

// The route-set descriptor is written by the app-side Go process and decoded by the root-side Go
// process after the fd crosses Android's AIDL/Java layer. That layer only detaches and forwards the
// descriptor; it does not decode the bytes. This test therefore pins the actual Go producer ->
// pipe -> Go consumer contract at every state the consumer must distinguish.
func roundTripRouteAddressSet(t *testing.T, include, exclude []netip.Prefix) ([]netip.Prefix, []netip.Prefix) {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	defer reader.Close()
	writeErr := make(chan error, 1)
	go func() {
		defer writer.Close()
		writeErr <- srs.WriteRouteAddressSet(writer, include, exclude)
	}()
	gotInclude, gotExclude, err := srs.ReadRouteAddressSet(reader)
	require.NoError(t, err)
	require.NoError(t, <-writeErr)
	return gotInclude, gotExclude
}

func TestRouteAddressSetDescriptorContract(t *testing.T) {
	prefixSet := func(prefixes ...string) *netipx.IPSet {
		var builder netipx.IPSetBuilder
		for _, prefix := range prefixes {
			builder.AddPrefix(netip.MustParsePrefix(prefix))
		}
		set, err := builder.IPSet()
		require.NoError(t, err)
		return set
	}
	for _, testCase := range []struct {
		name        string
		include     []*netipx.IPSet
		exclude     []*netipx.IPSet
		wantInclude []string
		wantExclude []string
	}{
		{
			name:        "no include rules",
			wantInclude: nil,
			wantExclude: nil,
		},
		{
			name:        "explicit empty set",
			include:     []*netipx.IPSet{prefixSet()},
			wantInclude: []string{"0.0.0.0/32", "::/128"},
			wantExclude: nil,
		},
		{
			name:        "IPv4 only",
			include:     []*netipx.IPSet{prefixSet("198.51.100.0/24")},
			wantInclude: []string{"198.51.100.0/24"},
			wantExclude: nil,
		},
		{
			name:        "IPv6 only",
			include:     []*netipx.IPSet{prefixSet("2001:db8::/32")},
			wantInclude: []string{"2001:db8::/32"},
			wantExclude: nil,
		},
		{
			name:        "dual stack",
			include:     []*netipx.IPSet{prefixSet("198.51.100.0/24", "2001:db8::/32")},
			exclude:     []*netipx.IPSet{prefixSet("192.0.2.0/24", "2001:db8:2::/48")},
			wantInclude: []string{"198.51.100.0/24", "2001:db8::/32"},
			wantExclude: []string{"192.0.2.0/24", "2001:db8:2::/48"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			inbound := &Inbound{}
			inbound.storeRouteAddressSets(testCase.include, testCase.exclude)
			include, exclude := inbound.routeAddressSetPrefixes()
			gotInclude, gotExclude := roundTripRouteAddressSet(t, include, exclude)
			require.ElementsMatch(t, testCase.wantInclude, commonPrefixStrings(include),
				"the producer's include list is part of the wire contract")
			require.ElementsMatch(t, testCase.wantExclude, commonPrefixStrings(exclude),
				"the producer's exclude list is part of the wire contract")
			require.ElementsMatch(t, commonPrefixStrings(include), commonPrefixStrings(gotInclude),
				"the consumer must decode exactly the include prefixes the producer wrote")
			require.ElementsMatch(t, commonPrefixStrings(exclude), commonPrefixStrings(gotExclude),
				"the consumer must decode exactly the exclude prefixes the producer wrote")
		})
	}
}

func commonPrefixStrings(prefixes []netip.Prefix) []string {
	if len(prefixes) == 0 {
		return nil
	}
	result := make([]string, len(prefixes))
	for index, prefix := range prefixes {
		result[index] = prefix.String()
	}
	return result
}
