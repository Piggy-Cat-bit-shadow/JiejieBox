package fakeip

// The three defects the final review measured in the exhausted-pool policy, each as a case that is
// red without its fix:
//
//  1. a pool with ONE issuable address wraps onto the SAME address, which the strict `<` never saw -
//     `/30 + refuse` handed out `.2` twice with a nil error;
//  2. an unknown `exhaustion` value panicked from `storeOptions`, and `Box.New` has no recover;
//  3. the default is `refuse`, and nothing pinned "no option means refuse".

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/stretchr/testify/require"
)

// TestASingleAddressPoolRefusesInsteadOfRebinding is the `/30` and `/126` case: one usable address, so
// the wrap lands on the same value and a strict comparison never fires.
func TestASingleAddressPoolRefusesInsteadOfRebinding(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		v4     string
		v6     string
		isIPv6 bool
	}{
		{name: "v4 /30", v4: "198.18.0.0/30"},
		{name: "v6 /126", v6: "2001:db8::/126", isIPv6: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			// The range has to land in the family's OWN slot: passing a v6 prefix as inet4Range would
			// exercise the IPv4 branch with a v6-shaped range, which is not the path this case is about.
			inet4 := netip.Prefix{}
			inet6 := netip.Prefix{}
			if testCase.isIPv6 {
				inet6 = netip.MustParsePrefix(testCase.v6)
			} else {
				inet4 = netip.MustParsePrefix(testCase.v4)
			}
			store := NewStore(t.Context(), log.NewNOPFactory().NewLogger("fakeip"), inet4, inet6,
				WithExhaustionPolicy(ExhaustionRefuse))
			require.NoError(t, store.Start())
			t.Cleanup(func() { _ = store.Close() })

			first, err := store.Create("one.example", testCase.isIPv6)
			require.NoError(t, err)
			// A /30 has one host address per the allocator's walk; the second name must not get it.
			var refused bool
			for index := 0; index < 3; index++ {
				address, createErr := store.Create("extra-"+string(rune('a'+index))+".example", testCase.isIPv6)
				if createErr != nil {
					refused = true
					require.False(t, address.IsValid())
					break
				}
				require.NotEqual(t, first, address,
					"a refused pool must not hand the same address to a second name")
			}
			require.True(t, refused, "the single-address pool never refused")
		})
	}
}

// TestTheDefaultPolicyIsRefuse pins the default without asking for it explicitly.
func TestTheDefaultPolicyIsRefuse(t *testing.T) {
	store := NewStore(t.Context(), log.NewNOPFactory().NewLogger("fakeip"),
		netip.MustParsePrefix("198.18.0.0/30"), netip.Prefix{})
	require.NoError(t, store.Start())
	t.Cleanup(func() { _ = store.Close() })

	_, err := store.Create("one.example", false)
	require.NoError(t, err)
	_, err = store.Create("two.example", false)
	require.Error(t, err, "the default must refuse, not wrap")
}

// TestAnUnknownPolicyFailsTheTransport closes the panic: a typo in the configuration must be an error.
func TestAnUnknownPolicyFailsTheTransport(t *testing.T) {
	prefix := badoption.Prefix(netip.MustParsePrefix("198.18.0.0/15"))
	_, err := NewTransport(t.Context(), log.NewNOPFactory().NewLogger("fakeip"), "fakeip",
		option.FakeIPDNSServerOptions{
			Inet4Range: &prefix,
			Exhaustion: "refuze",
		})
	require.Error(t, err, "an unknown exhaustion policy must be a configuration error")
	require.Contains(t, err.Error(), "unknown fakeip exhaustion policy")
}
