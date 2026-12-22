package dns

import (
	"context"
	"fmt"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// TestRouterTrimMemoryCacheIfGenerationRejectsStaleGeneration pins the owner half of M3:
// the expected (policyGeneration, networkGeneration) pair the scheduler observed is compared
// while the router holds the same locks as the limit/entry change. A stale pair must be a
// complete no-op (no limit lowering, no eviction, no ledger change), and a matching pair must
// still do the real TrimMemoryCache work. This is the contract the memory director calls.
func TestRouterTrimMemoryCacheIfGenerationRejectsStaleGeneration(t *testing.T) {
	manager := &shrinkFlushCountingNetworkManager{}
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), manager)
	router, err := NewRouter(ctx, log.NewNOPFactory(), option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{ReverseMapping: true},
	})
	require.NoError(t, err)
	require.NoError(t, router.Start(adapter.StartStateStart, &adapter.Scope{}))

	transport := newCountingSourceTransport(netip.MustParseAddr("192.0.2.1"))
	for index := 0; index < 16; index++ {
		var results []adapter.DNSFamilyResult
		err = router.LookupFamilies(context.Background(), fmt.Sprintf("generation-trim-%02d.example.", index), adapter.DNSQueryOptions{
			Transport:      transport,
			LookupStrategy: C.DomainStrategyIPv4Only,
		}, func(result adapter.DNSFamilyResult) {
			results = append(results, result)
		})
		require.NoError(t, err)
		require.Len(t, results, 1)
	}
	before := router.MemoryCacheStats()
	require.True(t, before.Available)
	require.Greater(t, before.UsedBytes, int64(0))
	target := before.UsedBytes / 2

	// A stale policy generation: the call must not touch limit, entries or ledger.
	stalePolicy := router.TrimMemoryCacheIfGeneration(target, before.PolicyGeneration+1, before.NetworkGeneration)
	require.False(t, stalePolicy.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonStaleGeneration, stalePolicy.Reason)
	require.Equal(t, before.PolicyGeneration, stalePolicy.PolicyGeneration)
	require.Equal(t, before.NetworkGeneration, stalePolicy.NetworkGeneration)
	afterStalePolicy := router.MemoryCacheStats()
	require.Equal(t, before.LimitBytes, afterStalePolicy.LimitBytes)
	require.Equal(t, before.UsedBytes, afterStalePolicy.UsedBytes)
	require.Equal(t, before.ExactEntries, afterStalePolicy.ExactEntries)
	require.Zero(t, afterStalePolicy.ExcessReleases)

	// A stale network generation behaves the same.
	staleNetwork := router.TrimMemoryCacheIfGeneration(target, before.PolicyGeneration, before.NetworkGeneration+1)
	require.False(t, staleNetwork.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonStaleGeneration, staleNetwork.Reason)
	afterStaleNetwork := router.MemoryCacheStats()
	require.Equal(t, before.LimitBytes, afterStaleNetwork.LimitBytes)
	require.Equal(t, before.UsedBytes, afterStaleNetwork.UsedBytes)
	require.Equal(t, before.ExactEntries, afterStaleNetwork.ExactEntries)

	// The matching pair still performs the real trim under the same locks.
	receipt := router.TrimMemoryCacheIfGeneration(target, before.PolicyGeneration, before.NetworkGeneration)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, receipt.Reason)
	require.Equal(t, target, receipt.LimitAfter)
	require.LessOrEqual(t, receipt.UsedAfter, target)
	require.Equal(t, receipt.UsedBefore-receipt.UsedAfter, receipt.EvictedBytes)
	require.Greater(t, receipt.EvictedEntries, 0)
	require.Equal(t, before.PolicyGeneration, receipt.PolicyGeneration)
	require.Equal(t, before.NetworkGeneration, receipt.NetworkGeneration)
	after := router.MemoryCacheStats()
	require.Equal(t, target, after.LimitBytes)
	require.LessOrEqual(t, after.UsedBytes, target)
	require.Less(t, after.UsedBytes, before.UsedBytes)
	require.Less(t, after.ExactEntries, before.ExactEntries)

	// After a real generation change the old expected pair is stale even though the trim
	// has already succeeded (the limit must stay where it is and no further eviction runs).
	router.policyGeneration.Add(1)
	again := router.TrimMemoryCacheIfGeneration(target/2, before.PolicyGeneration, before.NetworkGeneration)
	require.False(t, again.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonStaleGeneration, again.Reason)
	final := router.MemoryCacheStats()
	require.Equal(t, target, final.LimitBytes)
	require.Equal(t, after.UsedBytes, final.UsedBytes)
	require.Equal(t, after.ExactEntries, final.ExactEntries)

	restored := router.RestoreMemoryCacheBudget()
	require.True(t, restored.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.Equal(t, before.ConfiguredLimitBytes, restored.LimitAfter)
}
