package dns

import (
	"context"
	"fmt"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// newCachePermitTestRouter builds the real memory-director owner (Router + Client + both memory
// caches) with a fake DNS transport and fills real entries. It is the same fixture shape as the
// generation tests: no network, real ledger/eviction.
func newCachePermitTestRouter(t *testing.T, entries int) *Router {
	t.Helper()
	manager := &shrinkFlushCountingNetworkManager{}
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), manager)
	router, err := NewRouter(ctx, log.NewNOPFactory(), option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{ReverseMapping: true},
	})
	require.NoError(t, err)
	require.NoError(t, router.Start(adapter.StartStateStart, &adapter.Scope{}))
	transport := newCountingSourceTransport(netip.MustParseAddr("192.0.2.1"))
	for index := 0; index < entries; index++ {
		var results []adapter.DNSFamilyResult
		err = router.LookupFamilies(context.Background(), fmt.Sprintf("permit-%02d.example.", index), adapter.DNSQueryOptions{
			Transport:      transport,
			LookupStrategy: C.DomainStrategyIPv4Only,
		}, func(result adapter.DNSFamilyResult) {
			results = append(results, result)
		})
		require.NoError(t, err)
		require.Len(t, results, 1)
	}
	return router
}

func memoryCachePermitFor(stats adapter.MemoryCacheStats, instance, version uint64, level resourceguard.Level, authority uint64) adapter.MemoryCacheExecutionPermit {
	return adapter.MemoryCacheExecutionPermit{
		Instance:          instance,
		PermissionVersion: version,
		Level:             uint8(level),
		AuthorityVersion:  authority,
		PolicyGeneration:  stats.PolicyGeneration,
		NetworkGeneration: stats.NetworkGeneration,
	}
}

// TestRouterMemoryCachePermitContract pins the owner half of the M15 DNS permission contract:
// the carried permit must equal the latest published permit and fit the operation's level; the
// resource generations must still match; a revocation (newer permit / nil) changes nothing.
// Normal trim, restore and post-restore refill must still work with the new method.
func TestRouterMemoryCachePermitContract(t *testing.T) {
	router := newCachePermitTestRouter(t, 16)
	before := router.MemoryCacheStats()
	require.True(t, before.Available)
	require.Greater(t, before.UsedBytes, int64(0))
	target := before.UsedBytes / 2

	critical := memoryCachePermitFor(before, 11, 1, resourceguard.LevelCritical, 7)

	// Nothing published yet: no permit means no execution and no ledger/limit change.
	denied := router.TrimMemoryCacheWithPermit(target, critical)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, denied.Reason)
	afterDenied := router.MemoryCacheStats()
	require.Equal(t, before.LimitBytes, afterDenied.LimitBytes)
	require.Equal(t, before.UsedBytes, afterDenied.UsedBytes)
	require.Equal(t, before.ExactEntries, afterDenied.ExactEntries)

	router.PublishMemoryCachePermit(critical)

	// An older delayed publication must not overwrite the current permit.
	older := critical
	older.PermissionVersion = 0
	older.Level = uint8(resourceguard.LevelArmed)
	router.PublishMemoryCachePermit(older)

	// A matching Critical permit does the real trim.
	trim := router.TrimMemoryCacheWithPermit(target, critical)
	require.True(t, trim.Executed)
	require.True(t, trim.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, trim.Reason)
	require.Equal(t, target, trim.LimitAfter)
	require.Greater(t, trim.EvictedEntries, 0)
	require.Equal(t, before.PolicyGeneration, trim.PolicyGeneration)
	require.Equal(t, before.NetworkGeneration, trim.NetworkGeneration)
	afterTrim := router.MemoryCacheStats()
	require.Equal(t, target, afterTrim.LimitBytes)
	require.Less(t, afterTrim.UsedBytes, before.UsedBytes)
	require.Less(t, afterTrim.ExactEntries, before.ExactEntries)

	// An Armed permit can trim too: the memory-director permission table opens DNS/TUN at
	// Armed (>=30 MiB). It still must be the current published permit and the generations must
	// match, and it lowers the real limit/entries below the first Critical result.
	armed := critical
	armed.PermissionVersion = 2
	armed.Level = uint8(resourceguard.LevelArmed)
	armed.AuthorityVersion = 8
	router.PublishMemoryCachePermit(armed)
	armedTrim := router.TrimMemoryCacheWithPermit(target/2, armed)
	require.True(t, armedTrim.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, armedTrim.Reason)
	require.Equal(t, target/2, armedTrim.LimitAfter)
	require.Greater(t, armedTrim.EvictedEntries, 0)
	afterArmedTrim := router.MemoryCacheStats()
	require.Equal(t, target/2, afterArmedTrim.LimitBytes)
	require.Less(t, afterArmedTrim.UsedBytes, afterTrim.UsedBytes)
	require.Less(t, afterArmedTrim.ExactEntries, afterTrim.ExactEntries)

	// Armed permits restore normally (below Critical).
	restored := router.RestoreMemoryCacheBudgetWithPermit(armed)
	require.True(t, restored.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.Equal(t, before.ConfiguredLimitBytes, restored.LimitAfter)
	require.Equal(t, afterArmedTrim.UsedBytes, restored.UsedAfter)
	afterRestore := router.MemoryCacheStats()
	require.Equal(t, before.ConfiguredLimitBytes, afterRestore.LimitBytes)
	require.Equal(t, afterArmedTrim.UsedBytes, afterRestore.UsedBytes)
	require.Equal(t, afterArmedTrim.ExactEntries, afterRestore.ExactEntries)

	// A Critical permit cannot restore, even when it is current.
	critical2 := memoryCachePermitFor(afterRestore, 11, 3, resourceguard.LevelCritical, 9)
	router.PublishMemoryCachePermit(critical2)
	denied = router.RestoreMemoryCacheBudgetWithPermit(critical2)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, denied.Reason)
	require.Equal(t, before.ConfiguredLimitBytes, router.MemoryCacheStats().LimitBytes)

	// Refill after restore: new real stores are accepted and charged.
	require.NoError(t, func() error {
		for index := 16; index < 32; index++ {
			transport := newCountingSourceTransport(netip.MustParseAddr("192.0.2.1"))
			var results []adapter.DNSFamilyResult
			err := router.LookupFamilies(context.Background(), fmt.Sprintf("permit-%02d.example.", index), adapter.DNSQueryOptions{
				Transport:      transport,
				LookupStrategy: C.DomainStrategyIPv4Only,
			}, func(result adapter.DNSFamilyResult) { results = append(results, result) })
			if err != nil {
				return err
			}
			if len(results) != 1 {
				return fmt.Errorf("refill lookup returned %d results", len(results))
			}
		}
		return nil
	}())
	filled := router.MemoryCacheStats()
	require.Greater(t, filled.UsedBytes, afterRestore.UsedBytes)
	require.Greater(t, filled.ExactEntries, afterRestore.ExactEntries)
	require.Equal(t, before.ConfiguredLimitBytes, filled.LimitBytes)

	// A new Critical permit trims the refilled cache again.
	critical3 := memoryCachePermitFor(filled, 11, 4, resourceguard.LevelCritical, 10)
	router.PublishMemoryCachePermit(critical3)
	trim2 := router.TrimMemoryCacheWithPermit(filled.UsedBytes/2, critical3)
	require.True(t, trim2.Executed)
	afterTrim2 := router.MemoryCacheStats()
	require.Less(t, afterTrim2.UsedBytes, filled.UsedBytes)
	require.Less(t, afterTrim2.LimitBytes, afterTrim2.ConfiguredLimitBytes)

	// A newer permit (same instance, new authority version) revokes critical3 for restore:
	// the old permit is no longer current and changes nothing.
	revokedPermit := memoryCachePermitFor(afterTrim2, 11, 5, resourceguard.LevelArmed, 11)
	router.PublishMemoryCachePermit(revokedPermit)
	denied = router.RestoreMemoryCacheBudgetWithPermit(critical3)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, denied.Reason)
	require.Equal(t, afterTrim2.LimitBytes, router.MemoryCacheStats().LimitBytes)

	// Instance is part of the identity: another instance's permit with the same numbers is not
	// the current permit. A genuinely new instance publication (higher version) then works.
	otherInstance := revokedPermit
	otherInstance.Instance = 12
	denied = router.RestoreMemoryCacheBudgetWithPermit(otherInstance)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, denied.Reason)
	newInstance := revokedPermit
	newInstance.Instance = 12
	newInstance.PermissionVersion = 6
	router.PublishMemoryCachePermit(newInstance)
	restored2 := router.RestoreMemoryCacheBudgetWithPermit(newInstance)
	require.True(t, restored2.Executed)
	require.Equal(t, before.ConfiguredLimitBytes, router.MemoryCacheStats().LimitBytes)

	// RevokeMemoryCachePermit withdraws permission; no restore/trim may start until a new,
	// higher-version permit is published.
	router.RevokeMemoryCachePermit()
	denied = router.RestoreMemoryCacheBudgetWithPermit(newInstance)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, denied.Reason)

	// Resource generation mismatch under a matching, current permit is stale-generation.
	afterRevokeStats := router.MemoryCacheStats()
	critical4 := memoryCachePermitFor(afterRevokeStats, 12, 7, resourceguard.LevelCritical, 12)
	router.PublishMemoryCachePermit(critical4)
	router.policyGeneration.Add(1)
	denied = router.TrimMemoryCacheWithPermit(afterRevokeStats.UsedBytes/2, critical4)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonStaleGeneration, denied.Reason)
	require.Equal(t, before.ConfiguredLimitBytes, router.MemoryCacheStats().LimitBytes)
}

// TestRouterMemoryCachePermitStartedThenRevoked pins the order where the owner's permit check
// already passed: a revocation published afterwards is TOO LATE to undo the action; the owner
// returns the real receipt (which the scheduler records and re-measures), not a fake not-executed.
// The hook runs while the owner locks are held, so the revocation is a lock-free atomic store
// exactly as the production publish path is; it does not try to take an Authority/t timer lock.
func TestRouterMemoryCachePermitStartedThenRevoked(t *testing.T) {
	router := newCachePermitTestRouter(t, 16)
	before := router.MemoryCacheStats()
	target := before.UsedBytes / 2
	critical := memoryCachePermitFor(before, 21, 1, resourceguard.LevelCritical, 7)
	router.PublishMemoryCachePermit(critical)

	entered := make(chan struct{})
	release := make(chan struct{})
	router.testMemoryCachePermitAcceptedHook = func() {
		close(entered)
		<-release
	}
	result := make(chan adapter.MemoryCacheTrimReceipt, 1)
	go func() {
		result <- router.TrimMemoryCacheWithPermit(target, critical)
	}()
	<-entered
	revoked := critical
	revoked.PermissionVersion = 2
	revoked.Level = uint8(resourceguard.LevelArmed)
	revoked.AuthorityVersion = 8
	router.PublishMemoryCachePermit(revoked)
	close(release)
	trim := <-result
	require.True(t, trim.Executed, "the action started before revocation, so its real result stands")
	require.Greater(t, trim.EvictedEntries, 0)
	require.Equal(t, target, trim.LimitAfter)
	require.LessOrEqual(t, trim.UsedAfter, target)
	afterTrim := router.MemoryCacheStats()
	require.Less(t, afterTrim.UsedBytes, before.UsedBytes)
	require.Equal(t, target, afterTrim.LimitBytes)

	// The revoked old permit cannot start a NEW trim; no further ledger change.
	denied := router.TrimMemoryCacheWithPermit(target/2, critical)
	require.False(t, denied.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, denied.Reason)
	unchanged := router.MemoryCacheStats()
	require.Equal(t, afterTrim.UsedBytes, unchanged.UsedBytes)
	require.Equal(t, afterTrim.LimitBytes, unchanged.LimitBytes)

	// Symmetric restore: Armed permit is current and accepted; revoke with Critical while its
	// owner check already passed; the real limit restoration is reported.
	entered = make(chan struct{})
	release = make(chan struct{})
	router.testMemoryCachePermitAcceptedHook = func() {
		close(entered)
		<-release
	}
	restoreResult := make(chan adapter.MemoryCacheTrimReceipt, 1)
	go func() {
		restoreResult <- router.RestoreMemoryCacheBudgetWithPermit(revoked)
	}()
	<-entered
	criticalNext := revoked
	criticalNext.PermissionVersion = 3
	criticalNext.Level = uint8(resourceguard.LevelCritical)
	criticalNext.AuthorityVersion = 9
	router.PublishMemoryCachePermit(criticalNext)
	close(release)
	restored := <-restoreResult
	router.testMemoryCachePermitAcceptedHook = nil
	require.True(t, restored.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.Equal(t, before.ConfiguredLimitBytes, restored.LimitAfter)
	require.Equal(t, afterTrim.UsedBytes, restored.UsedAfter)
	afterRestore := router.MemoryCacheStats()
	require.Equal(t, before.ConfiguredLimitBytes, afterRestore.LimitBytes)
	require.Equal(t, afterTrim.UsedBytes, afterRestore.UsedBytes)
	require.Equal(t, afterTrim.ExactEntries, afterRestore.ExactEntries)
}
