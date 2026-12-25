package oomkiller

// Policy r7 blocker-2: Armed DNS trims must be bounded (SuccessCooldown) and retain the
// existing 512 KiB floor as a minimum capacity; Critical keeps the existing aggressive
// continuation. These tests use the real dns.Router/permit owner and real timer/planner
// through the same permit-aware host fixture as the production wiring.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/stretchr/testify/require"
)

func newArmedDNSReserveHost(t *testing.T) (*memoryDirectorHostFixture, *adaptiveTimer) {
	t.Helper()
	host := newPermitAwareMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.setUsage(31)
	timer.access.Lock()
	timer.lastUsage = 31 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	return host, timer
}

func lookupArmedDNSDomain(t *testing.T, host *memoryDirectorHostFixture, domain string) {
	t.Helper()
	var results []adapter.DNSFamilyResult
	err := host.router.LookupFamilies(context.Background(), domain, adapter.DNSQueryOptions{
		Transport:      host.transport,
		LookupStrategy: C.DomainStrategyIPv4Only,
	}, func(result adapter.DNSFamilyResult) {
		results = append(results, result)
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
}

func TestArmedDNSStableNoClockContinuationBounded(t *testing.T) {
	host, timer := newArmedDNSReserveHost(t)
	initial := host.router.MemoryCacheStats()
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))

	actions := 0
	for i := 0; i < 12; i++ {
		decision := host.report(t).LastDecision
		if decision.Kind != MemoryDirectorDecisionAction || decision.Action.Kind != MemoryDirectorKindDNSCacheTrim {
			break
		}
		actions++
		host.waitDirectorExecuted(t)
		host.pollStable()
	}
	after := host.router.MemoryCacheStats()
	exchangesBeforeHit := host.transport.exchangeCount()
	lookupArmedDNSDomain(t, host, "memory-director-120.example.")
	hitExchanges := host.transport.exchangeCount() - exchangesBeforeHit
	t.Logf("stable Armed 31 MiB, no clock advance: actions=%d used=%d->%d limit=%d configured=%d entries=%d->%d upstream=%d cacheHits=1 hitUpstream=%d",
		actions, initial.UsedBytes, after.UsedBytes, after.LimitBytes, after.ConfiguredLimitBytes,
		initial.ExactEntries, after.ExactEntries, host.transport.exchangeCount(), hitExchanges)
	require.Equal(t, 1, actions,
		"a stable Armed 31 MiB poll may run one initial action but not auto-chain declaration changes at the same clock")
	require.Greater(t, after.UsedBytes, int64(0), "Armed DNS must retain capacity")
	require.GreaterOrEqual(t, after.LimitBytes, int64(memoryDirectorDNSCacheMinStepBytes),
		"Armed DNS target must not go below the 512 KiB reserve")
	require.Less(t, after.UsedBytes, initial.UsedBytes)
	require.Less(t, after.LimitBytes, after.ConfiguredLimitBytes)
	require.Zero(t, hitExchanges, "a retained newest Armed cache entry is still a real cache hit")
}

func TestArmedDNSCooldownBoundedAtReserve(t *testing.T) {
	host, _ := newArmedDNSReserveHost(t)
	initial := host.router.MemoryCacheStats()
	host.pollStable()
	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, first.Action.Kind)
	actions := 1
	host.waitDirectorExecuted(t)
	host.pollStable() // apply receipt at the same clock: cooldown must hold the next step
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
		"same-clock poll after an Armed success must not reopen the next step")

	for i := 0; i < 20; i++ {
		host.advance(6 * time.Second) // > 5 s SuccessCooldown
		host.pollStable()
		decision := host.report(t).LastDecision
		if decision.Kind != MemoryDirectorDecisionAction || decision.Action.Kind != MemoryDirectorKindDNSCacheTrim {
			break
		}
		actions++
		host.waitDirectorExecuted(t)
		host.pollStable() // same-clock poll must again be cooldown bounded
		require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
			"a changed declaration may clear the exhausted latch but not the Armed SuccessCooldown")
	}
	after := host.router.MemoryCacheStats()
	exchangesBeforeHit := host.transport.exchangeCount()
	lookupArmedDNSDomain(t, host, "memory-director-120.example.")
	hitExchanges := host.transport.exchangeCount() - exchangesBeforeHit
	t.Logf("stable Armed 31 MiB, 6 s cooldown rounds: actions=%d used=%d->%d limit=%d reserve=%d entries=%d->%d upstream=%d cacheHits=1 hitUpstream=%d",
		actions, initial.UsedBytes, after.UsedBytes, after.LimitBytes, memoryDirectorDNSCacheMinStepBytes,
		initial.ExactEntries, after.ExactEntries, host.transport.exchangeCount(), hitExchanges)
	require.GreaterOrEqual(t, actions, 2, "after the 5 s cooldown an Armed declaration change is eligible again")
	require.Less(t, actions, 20, "the chain must terminate at the retained-capacity floor")
	require.Greater(t, after.UsedBytes, int64(0), "Armed DNS must never reach Used 0 through its bounded chain")
	require.GreaterOrEqual(t, after.LimitBytes, int64(memoryDirectorDNSCacheMinStepBytes),
		"the effective limit keeps the 512 KiB reserve")
	require.Less(t, after.LimitBytes, after.ConfiguredLimitBytes)
	require.Zero(t, hitExchanges, "the retained reserve still serves a cached entry without upstream")
}

func TestArmedDNSWorsensIntoCriticalKeepsAggressiveContinuation(t *testing.T) {
	host, timer := newArmedDNSReserveHost(t)
	host.pollStable()
	require.Equal(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	host.waitDirectorExecuted(t)
	host.pollStable()
	afterArmed := host.router.MemoryCacheStats()
	require.Greater(t, afterArmed.UsedBytes, int64(0))
	require.GreaterOrEqual(t, afterArmed.LimitBytes, int64(memoryDirectorDNSCacheMinStepBytes))

	// Pressure worsens inside Armed without a clock advance: SuccessCooldown still holds;
	// it is not an emergency Triggered level yet.
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	worse := host.report(t).LastDecision
	require.NotEqual(t, MemoryDirectorDecisionAction, worse.Kind, "worsening within Armed does not erase its success cooldown")
	require.Equal(t, afterArmed, host.router.MemoryCacheStats())

	// Cross the 40 MiB trigger: the crisis edge owns the poll, then sustained Critical may use
	// the existing immediate DNS continuation again.
	crisisBefore := host.observer.snapshot(*host.clock).Actions
	host.setUsage(40)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	waitForReclaimActions(t, timer, host.observer, host.clock, crisisBefore+1)
	host.advance(31 * time.Second)
	host.pollStable()

	criticalActions := 0
	for i := 0; i < 12; i++ {
		decision := host.report(t).LastDecision
		if decision.Kind != MemoryDirectorDecisionAction || decision.Action.Kind != MemoryDirectorKindDNSCacheTrim {
			break
		}
		criticalActions++
		host.waitDirectorExecuted(t)
		host.pollStable()
	}
	afterCritical := host.router.MemoryCacheStats()
	t.Logf("Armed->Critical: armedUsed=%d armedLimit=%d criticalActions=%d finalUsed=%d finalLimit=%d upstream=%d",
		afterArmed.UsedBytes, afterArmed.LimitBytes, criticalActions, afterCritical.UsedBytes,
		afterCritical.LimitBytes, host.transport.exchangeCount())
	require.GreaterOrEqual(t, criticalActions, 2,
		"Critical keeps the immediate positive-release continuation (no SuccessCooldown wipe at Armed)")
	require.Zero(t, afterCritical.UsedBytes)
	require.Zero(t, afterCritical.LimitBytes)
}

func TestArmedDNSNormalRestoreRecoversWritesAndCacheHits(t *testing.T) {
	host, timer := newArmedDNSReserveHost(t)
	host.pollStable()
	require.Equal(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	host.waitDirectorExecuted(t)
	host.pollStable()
	afterArmed := host.router.MemoryCacheStats()
	require.Greater(t, afterArmed.UsedBytes, int64(0))
	require.Less(t, afterArmed.LimitBytes, afterArmed.ConfiguredLimitBytes)
	actions := 1

	host.setUsage(29)
	host.pollStable()
	require.Equal(t, pressureStateNormal, memoryDirectorTimerState(t, timer))
	restored := memoryDirectorWaitRestore(t, host)
	require.Equal(t, 1, memoryDirectorCountRestoreCompleted(restored))
	restoredStats := host.router.MemoryCacheStats()
	require.Equal(t, restoredStats.ConfiguredLimitBytes, restoredStats.LimitBytes)
	require.Greater(t, restoredStats.UsedBytes, int64(0), "the Armed reserve is still cached after Normal restore")

	writesBefore := restoredStats
	exchangesBeforeFill := host.transport.exchangeCount()
	require.NoError(t, host.fillCache(t, 5))
	afterWrites := host.router.MemoryCacheStats()
	require.Greater(t, afterWrites.UsedBytes, writesBefore.UsedBytes, "Normal restore accepts new cache writes")
	require.Greater(t, afterWrites.ExactEntries, writesBefore.ExactEntries)
	require.Equal(t, afterWrites.ConfiguredLimitBytes, afterWrites.LimitBytes)

	// A new domain misses once (one upstream exchange), is written, and the same lookup hits
	// the cache without another upstream query.
	const hitDomain = "armed-reserve-hit.example."
	exchangesBeforeFirst := host.transport.exchangeCount()
	lookupArmedDNSDomain(t, host, hitDomain)
	exchangesAfterFirst := host.transport.exchangeCount()
	require.Equal(t, exchangesBeforeFirst+1, exchangesAfterFirst, "first lookup writes after one upstream query")
	lookupArmedDNSDomain(t, host, hitDomain)
	require.Equal(t, exchangesAfterFirst, host.transport.exchangeCount(),
		"the second identical lookup is served from the restored cache (no upstream query)")
	t.Logf("Armed->Normal: actions=%d used=%d->%d limit=%d configured=%d fillExchanges=%d writesExact=%d->%d hits=1",
		actions, afterArmed.UsedBytes, afterWrites.UsedBytes, afterWrites.LimitBytes,
		afterWrites.ConfiguredLimitBytes, host.transport.exchangeCount()-exchangesBeforeFill,
		writesBefore.ExactEntries, afterWrites.ExactEntries)
}

func TestArmedDNSCacheOfferReserveAndCriticalOriginal(t *testing.T) {
	const (
		trigger = uint64(40) << 20
		band    = uint64(31) << 20
		mib     = uint64(1) << 20
		reserve = uint64(memoryDirectorDNSCacheMinStepBytes)
	)
	available := func(used uint64) adapter.MemoryCacheStats {
		return adapter.MemoryCacheStats{Available: true, UsedBytes: int64(used)}
	}

	// Above the floor, Armed follows the same half-step; Critical wrapper is unchanged.
	large := available(8 * mib)
	armedLarge, armedReason, armedOK := memoryDirectorDNSCacheOfferAtLevel(large, band, trigger, 9, resourceguard.LevelArmed)
	criticalLarge, criticalReason, criticalOK := memoryDirectorDNSCacheOffer(large, band, trigger, 9)
	require.True(t, armedOK)
	require.True(t, criticalOK)
	require.Equal(t, memoryDirectorSupplyReasonOffered, armedReason)
	require.Equal(t, memoryDirectorSupplyReasonOffered, criticalReason)
	require.Equal(t, criticalLarge.EstimateBytes, armedLarge.EstimateBytes)
	require.Equal(t, criticalLarge.TargetBytes, armedLarge.TargetBytes)

	// A small ledger: Critical's existing floor rounding can target below the reserve; Armed
	// clamps its target up to the reserve so the effective limit cannot reach 0.
	small := available(700 << 10)
	criticalSmall, _, criticalSmallOK := memoryDirectorDNSCacheOffer(small, band, trigger, 9)
	armedSmall, _, armedSmallOK := memoryDirectorDNSCacheOfferAtLevel(small, band, trigger, 9, resourceguard.LevelArmed)
	require.True(t, criticalSmallOK)
	require.True(t, armedSmallOK)
	require.Equal(t, uint64(700<<10)-reserve, criticalSmall.TargetBytes)
	require.Equal(t, reserve, armedSmall.TargetBytes)
	require.Equal(t, uint64(700<<10)-reserve, armedSmall.EstimateBytes)

	// At/below the reserve Armed has no candidate; Critical's whole-ledger path is unchanged.
	atReserve := available(reserve)
	_, armedReason, armedOK = memoryDirectorDNSCacheOfferAtLevel(atReserve, band, trigger, 9, resourceguard.LevelArmed)
	require.False(t, armedOK)
	require.Equal(t, memoryDirectorSupplyReasonEstimateZero, armedReason)
	criticalReserve, _, criticalReserveOK := memoryDirectorDNSCacheOffer(atReserve, band, trigger, 9)
	require.True(t, criticalReserveOK)
	require.Zero(t, criticalReserve.TargetBytes)

	// Above the 40 MiB trigger the Critical excess path can still target 0; Armed retains reserve.
	above := available(2 * mib)
	criticalAbove, _, criticalAboveOK := memoryDirectorDNSCacheOffer(above, 46<<20, trigger, 9)
	armedAbove, _, armedAboveOK := memoryDirectorDNSCacheOfferAtLevel(above, 46<<20, trigger, 9, resourceguard.LevelArmed)
	require.True(t, criticalAboveOK)
	require.True(t, armedAboveOK)
	require.Zero(t, criticalAbove.TargetBytes)
	require.Equal(t, reserve, armedAbove.TargetBytes)
}
