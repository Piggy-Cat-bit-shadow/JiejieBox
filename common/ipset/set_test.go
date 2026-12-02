package ipset

// An invalid address must never be reported as contained.
//
// # The defect
//
// `Contains` sent anything that was not IPv4 down the IPv6 branch, where `As16()` on an invalid
// `netip.Addr` returns the zero address. A set that covers `::/0` therefore answered "yes" for an
// address that was never constructed - and a caller that built one from an optional field or a failed
// parse got a confident match for something it never asked about.
//
// This is the platform-independent half of upstream b4ca34032b (the other half is an iOS rule-set
// memory change that needs a device). `ipset` is pure range arithmetic, so the guard is testable here.

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
	"go4.org/netipx"
)

func buildSet(t *testing.T, prefixes ...string) *Set {
	t.Helper()
	var builder netipx.IPSetBuilder
	for _, prefix := range prefixes {
		builder.AddPrefix(netip.MustParsePrefix(prefix))
	}
	set, err := builder.IPSet()
	require.NoError(t, err)
	return FromIPSet(set)
}

func TestAnInvalidAddressIsNeverContained(t *testing.T) {
	// A set that covers everything, which is exactly the case where the old code answered "yes" to the
	// zero address: ::/0 contains ::, and an invalid addr is read as ::.
	everything := buildSet(t, "0.0.0.0/0", "::/0")
	require.False(t, everything.Contains(netip.Addr{}),
		"an address that was never constructed is not a member of any set")

	// And a narrow set too, so the result does not depend on the set happening to contain ::.
	narrow := buildSet(t, "192.0.2.0/24", "2001:db8::/32")
	require.False(t, narrow.Contains(netip.Addr{}))
}

func TestContainsStillAnswersForRealAddresses(t *testing.T) {
	// The guard must not change anything about valid input.
	set := buildSet(t, "192.0.2.0/24", "2001:db8::/32")

	require.True(t, set.Contains(netip.MustParseAddr("192.0.2.10")))
	require.False(t, set.Contains(netip.MustParseAddr("198.51.100.10")))
	require.True(t, set.Contains(netip.MustParseAddr("2001:db8::1")))
	require.False(t, set.Contains(netip.MustParseAddr("2001:db9::1")))

	// Note on the IPv4-mapped form: `::ffff:192.0.2.10` is not IPv4 as far as `Addr.Is4()` is
	// concerned, so it is compared against the IPv6 ranges and does NOT match a v4 range. That is
	// existing behaviour, unrelated to the invalid-address guard, and this change neither fixes nor
	// breaks it - asserting it here would smuggle a second contract into a one-line fix.
}
