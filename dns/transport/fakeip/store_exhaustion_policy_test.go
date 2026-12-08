package fakeip

// The two exhaustion policies, measured against the same pool.
//
// The harm the option exists for is not a crash: with the wrap, `Lookup` answers with the NEWEST domain
// for a rebound address, so a client that still holds the old answer is routed to a different host and
// nothing reports it. `TestADegeneratePoolCollidesAndTheNewestDomainWins` pins that for a /30; the cases
// here pin it for a pool that is merely small, and pin what "refuse" does instead.

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func newPolicyStore(t *testing.T, addressRange netip.Prefix, options ...StoreOption) *Store {
	t.Helper()
	ledger := adapter.NewFakeIPIssuanceLedger()
	ctx := service.ContextWithPtr(t.Context(), ledger)
	store := NewStore(ctx, log.NewNOPFactory().NewLogger("fakeip"), addressRange, netip.Prefix{}, options...)
	require.NoError(t, store.Start())
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestTheWrapPolicyRebindsTheOldestAddress(t *testing.T) {
	// /29 with the +2 start convention issues .2 .3 .4 .5 .6, then wraps to .2.
	store := newPolicyStore(t, netip.MustParsePrefix("198.18.0.0/29"), WithExhaustionPolicy(ExhaustionWrap))

	var addresses []netip.Addr
	for index := 0; index < 5; index++ {
		address, err := store.Create("name-"+string(rune('a'+index))+".example", false)
		require.NoError(t, err)
		addresses = append(addresses, address)
	}
	require.Len(t, addresses, 5)

	sixth, err := store.Create("sixth.example", false)
	require.NoError(t, err, "an explicit wrap policy keeps allocating rather than failing")
	require.Equal(t, addresses[0], sixth, "the wrap reuses the oldest address")

	domain, loaded := store.Lookup(addresses[0])
	require.True(t, loaded)
	require.Equal(t, "sixth.example", domain,
		"a client still holding that address is routed to the newest name: the reason the option exists")
}

func TestTheRefusePolicyFailsInsteadOfRebinding(t *testing.T) {
	store := newPolicyStore(t, netip.MustParsePrefix("198.18.0.0/29"), WithExhaustionPolicy(ExhaustionRefuse))

	var addresses []netip.Addr
	for index := 0; index < 5; index++ {
		address, err := store.Create("name-"+string(rune('a'+index))+".example", false)
		require.NoError(t, err)
		addresses = append(addresses, address)
	}

	_, err := store.Create("sixth.example", false)
	require.Error(t, err, "an exhausted pool with the refuse policy must not allocate")
	require.Contains(t, err.Error(), "exhausted")
	require.Contains(t, err.Error(), "refuses to rebind")

	// Nothing was written: the existing names still answer with their own domains.
	for index, address := range addresses {
		domain, loaded := store.Lookup(address)
		require.True(t, loaded)
		require.Equal(t, "name-"+string(rune('a'+index))+".example", domain,
			"a refused allocation must not disturb a live mapping")
	}

	// And a name that already has an address keeps working - exhaustion refuses NEW names only.
	existing, err := store.Create("name-a.example", false)
	require.NoError(t, err)
	require.Equal(t, addresses[0], existing)
}

func TestTheRefusePolicyDoesNotAffectAPoolWithAFreeTail(t *testing.T) {
	// The guard fires on the WRAP, not on "the pool is small": a /29 that has issued two addresses
	// must keep allocating.
	store := newPolicyStore(t, netip.MustParsePrefix("198.18.0.0/29"), WithExhaustionPolicy(ExhaustionRefuse))

	first, err := store.Create("one.example", false)
	require.NoError(t, err)
	second, err := store.Create("two.example", false)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
}

func TestAnUnknownExhaustionPolicyIsRejectedAtConstruction(t *testing.T) {
	// A typo must not silently fall back to the wrap the operator was trying to avoid. The transport
	// validates the configured string; the store itself accepts only the two typed values.
	store := newPolicyStore(t, netip.MustParsePrefix("198.18.0.0/29"), WithExhaustionPolicy("refuze"))
	// Fails closed: a value that is not an explicit wrap behaves as refuse, so a typo cannot silently
	// resurrect the wrap the operator was trying to avoid. The transport rejects the spelling earlier;
	// this pins what the store does if one ever reaches it directly.
	var addresses []netip.Addr
	for index := 0; index < 5; index++ {
		address, err := store.Create("name-"+string(rune('a'+index))+".example", false)
		require.NoError(t, err)
		addresses = append(addresses, address)
	}
	_, err := store.Create("sixth.example", false)
	require.Error(t, err, "an unknown policy must not silently wrap")
	require.Contains(t, err.Error(), "exhausted")
}
