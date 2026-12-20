package route

import (
	"context"
	"fmt"
	"net/netip"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// TestPacketDestinationGuardMemoIsBounded feeds a single long-lived guard more
// distinct destinations than its capacity. The memo is a performance aid for a
// verdict that can be recomputed; retaining one entry per destination a peer
// tried would make the session's memory a function of attacker input. This
// inspection is reflective so it measures whichever bounded map implementation
// the guard uses (the old implementation kept two unbounded map fields).
func TestPacketDestinationGuardMemoIsBounded(t *testing.T) {
	const cacheBound = 512
	guard := newPacketDestinationGuard(
		context.Background(), &Router{ctx: context.Background()}, nil,
		adapter.InboundContext{}, nil,
	)
	const attempts = 4096
	seen := make(map[string]struct{}, attempts)
	for index := 0; index < attempts; index++ {
		destination := M.SocksaddrFrom(
			netip.MustParseAddr("10.0.0.1"), uint16(1024+index%1024))
		// Vary the address and port independently; keep the sessionDestination
		// zero so no destination is the old session fast path.
		destination.Addr = netip.AddrFrom4([4]byte{10, byte(index >> 8), byte(index), 1})
		key := cacheKey(destination)
		require.NotContains(t, seen, key)
		seen[key] = struct{}{}
		require.True(t, guard.permits(destination))
	}
	retained := packetGuardMapEntries(guard)
	require.LessOrEqual(t, retained, cacheBound,
		"a single guard retained %d entries for %d distinct destinations; the cache must be bounded",
		retained, attempts)
	require.Greater(t, retained, 0, "the bounded memo should still retain recent decisions")

	// Re-offering destinations must not grow the cache past its bound either.
	for index := 0; index < attempts; index++ {
		destination := M.SocksaddrFrom(
			netip.AddrFrom4([4]byte{10, byte(index >> 8), byte(index), 1}),
			uint16(2048+index%1024))
		require.True(t, guard.permits(destination))
	}
	require.LessOrEqual(t, packetGuardMapEntries(guard), cacheBound)
}

// packetGuardMapEntries sums the lengths of the map fields on the guard. The
// pre-fix shape has allowed/rejected maps; the bounded shape has one cache map.
// This measures the actual retained population rather than a proxy.
func packetGuardMapEntries(guard *packetDestinationGuard) int {
	value := reflect.ValueOf(guard).Elem()
	retained := 0
	for index := 0; index < value.NumField(); index++ {
		field := value.Field(index)
		if field.Kind() == reflect.Map {
			retained += field.Len()
		}
	}
	return retained
}

// The keys are built by cacheKey, which normalises an IPv4-mapped IPv6 address onto its plain IPv4 form
// and includes the port. This pins that the normalisation cannot be used to collapse distinct
// destinations into one key - which is what would turn the growth above into an unbounded map on a
// SMALLER population than the peer offered, i.e. the reverse problem.
func TestPacketDestinationGuardKeysCannotBeCollapsed(t *testing.T) {
	distinct := []M.Socksaddr{
		M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 1024),
		M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 1025),
		M.SocksaddrFrom(netip.MustParseAddr("10.0.0.2"), 1024),
		M.SocksaddrFrom(netip.MustParseAddr("::ffff:10.0.0.1"), 1024), // same as the first, deliberately
		{Fqdn: "host.example", Port: 1024},
		{Fqdn: "host.example", Port: 1025},
	}

	keys := make(map[string]struct{}, len(distinct))
	for index, destination := range distinct {
		keys[cacheKey(destination)] = struct{}{}
		_ = index
	}

	require.Len(t, keys, len(distinct)-1,
		"the IPv4-mapped form must share the plain IPv4 key (that is the intended normalisation) and "+
			"every other pair must stay distinct, so neither an attacker nor the memo can merge two "+
			"different destinations into one decision: %s", fmt.Sprint(keys))
}
