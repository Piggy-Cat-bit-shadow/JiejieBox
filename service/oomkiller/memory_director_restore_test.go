package oomkiller

// Restore-after-pressure-falls host comparison (JJB-IOS-MEM-02 H1 follow-up).
//
// Sequence (all through the real adaptiveTimer poll/nextState/queue/claim/executor, the
// real guard-level mapping, and the real dns.Router cache budget):
//
//	45 MiB Critical edge -> existing crisis (live DNS ledger unchanged)
//	+31s 46 MiB sustained -> planner selects DNS TrimMemoryCache -> real limit/used drop
//	33 MiB -> real nextState => Armed (adapter/guard LevelArmed)
//	        -> receipt success applied, then a restore request is queued
//	        -> RestoreMemoryCacheBudget really runs through the reclaim executor,
//	           receipt says restored, LimitAfter == ConfiguredLimitBytes, Used is preserved
//	refill -> new LookupFamilies stores are accepted; UsedBytes/ExactEntries increase
//	29 MiB -> real nextState => Normal (guard LevelNormal), no second restore
//	46 MiB again -> crisis edge, then +31s sustained -> the planner again selects the DNS
//	               trim now that the restored cache has refillable entries; real eviction.
//
// Local host only: footprint/connections/clock are fixture inputs; the DNS transport is
// fake (no network) but Router/Client/cache/byte-budget/receipts and the timer executor are
// the production objects. No device or production measurement is claimed.

import (
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	tun "github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func memoryDirectorRestoreEvents(report memoryDirectorReport) []memoryDirectorEvent {
	var events []memoryDirectorEvent
	for _, event := range report.Events {
		if strings.HasPrefix(event.Event, "restore-") {
			events = append(events, event)
		}
	}
	return events
}

func memoryDirectorCountRestoreCompleted(report memoryDirectorReport) int {
	count := 0
	for _, event := range report.Events {
		if event.Event == "restore-completed" {
			count++
		}
	}
	return count
}

func memoryDirectorWaitRestore(t *testing.T, host *memoryDirectorHostFixture) memoryDirectorReport {
	t.Helper()
	require.Eventually(t, func() bool {
		if !host.adaptiveTimer.executorIdle() {
			return false
		}
		stats := host.router.MemoryCacheStats()
		return stats.ConfiguredLimitBytes > 0 && stats.LimitBytes == stats.ConfiguredLimitBytes
	}, 5*time.Second, time.Millisecond, "the queued restore must run on the reclaim executor")
	return host.report(t)
}

func TestMemoryDirectorWiringRestoreAfterTrimFallAndRefill(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer

	initial := host.router.MemoryCacheStats()
	require.True(t, initial.Available)
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024),
		"fixture must have a real trim target that still leaves a candidate")
	require.Equal(t, initial.ConfiguredLimitBytes, initial.LimitBytes)
	require.Greater(t, initial.ConfiguredLimitBytes, int64(0))

	// A real resourceguard.Guard reading the same pressure atom the poll publishes (the
	// adapter mapping the budget/guard consumers use).
	guardConfig := resourceguard.DefaultNetworkExtensionConfig()
	guardConfig.DemoteAfter = time.Millisecond // shorten only the test's real-time demote dwell
	guard := resourceguard.NewGuard(guardConfig, func() resourceguard.Level {
		return guardLevelForPressure(tun.MemoryPressure(timer.pressure.Load()))
	})

	// ---- 45 MiB: existing crisis edge; the guard sees Critical --------------------------
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	guard.Advance()
	require.Equal(t, pressureStateTriggered, timer.state)
	require.Equal(t, resourceguard.LevelCritical, guard.Level())

	// ---- +31s 46 MiB: planner selects the one real DNS holder once ----------------------
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, timer.state)
	firstReport := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, firstReport.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, firstReport.LastDecision.Action.Kind)
	firstActionID := firstReport.LastDecision.ActionID
	host.waitDirectorExecuted(t)

	afterTrim := host.router.MemoryCacheStats()
	require.Less(t, afterTrim.UsedBytes, initial.UsedBytes)
	require.Greater(t, afterTrim.UsedBytes, int64(0),
		"the first excess-sized trim must leave usable leftover entries for restore/refill")
	require.Less(t, afterTrim.LimitBytes, afterTrim.ConfiguredLimitBytes,
		"the real trim lowerered the effective DNS byte limit")
	require.Zero(t, afterTrim.ExcessReleases)
	t.Logf("after first Critical DNS trim: used=%d limit=%d configured=%d entries=%d",
		afterTrim.UsedBytes, afterTrim.LimitBytes, afterTrim.ConfiguredLimitBytes, afterTrim.ExactEntries)

	// ---- 33 MiB: real nextState Triggered -> Armed; receipt applied; restore queued -----
	host.setUsage(33)
	host.pollStable()
	require.Equal(t, pressureStateArmed, timer.state)
	require.Eventually(t, func() bool {
		guard.Advance()
		return guard.Level() == resourceguard.LevelArmed
	}, time.Second, time.Millisecond)
	require.Equal(t, resourceguard.LevelArmed, guardLevelForPressure(timer.state.memoryPressure()))

	afterFall := host.report(t)
	require.True(t, afterFall.LastDecision.ReceiptApplied,
		"the trim receipt delivered with the falling sample is applied before the restore request")
	require.Equal(t, MemoryDirectorOutcomeSuccess, afterFall.LastDecision.Outcome)
	require.Equal(t, firstActionID, afterFall.LastDecision.Receipt.ActionID)
	require.Equal(t, uint64(initial.UsedBytes-afterTrim.UsedBytes), afterFall.LastDecision.CreditedBytes,

		"only the real evicted bytes of the first action were credited; restore is not a release")

	restoredReport := memoryDirectorWaitRestore(t, host)
	var restoreReceipt *adapter.MemoryCacheTrimReceipt
	var restoreEvents []string
	for _, event := range memoryDirectorRestoreEvents(restoredReport) {
		restoreEvents = append(restoreEvents, event.Event)
		if event.Event == "restore-completed" && event.RestoreReceipt != nil {
			restoreReceipt = event.RestoreReceipt
		}
	}
	require.Contains(t, restoreEvents, "restore-queued")
	require.Contains(t, restoreEvents, "restore-started")
	require.Contains(t, restoreEvents, "restore-completed")
	require.NotNil(t, restoreReceipt, "the owner receipt must be kept on the restore-completed event")
	require.True(t, restoreReceipt.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restoreReceipt.Reason)
	require.Equal(t, afterTrim.LimitBytes, restoreReceipt.LimitBefore)
	require.Equal(t, initial.ConfiguredLimitBytes, restoreReceipt.LimitAfter)
	require.Equal(t, initial.ConfiguredLimitBytes, restoreReceipt.ConfiguredLimitBytes)
	require.Equal(t, afterTrim.UsedBytes, restoreReceipt.UsedBefore,
		"restore must not evict or recreate entries; it only raises the effective limit")
	require.Equal(t, afterTrim.UsedBytes, restoreReceipt.UsedAfter)
	require.Zero(t, restoreReceipt.EvictedBytes)
	t.Logf("restore receipt: executed=%t reason=%s limit=%d->%d configured=%d used=%d->%d",
		restoreReceipt.Executed, restoreReceipt.Reason, restoreReceipt.LimitBefore, restoreReceipt.LimitAfter,
		restoreReceipt.ConfiguredLimitBytes, restoreReceipt.UsedBefore, restoreReceipt.UsedAfter)

	restored := host.router.MemoryCacheStats()
	require.Equal(t, initial.ConfiguredLimitBytes, restored.LimitBytes)
	require.Equal(t, initial.ConfiguredLimitBytes, restored.ConfiguredLimitBytes)
	require.Equal(t, afterTrim.UsedBytes, restored.UsedBytes)
	require.Less(t, afterTrim.LimitBytes, restored.LimitBytes)

	// No repeat restore: another poll at the same Armed/33 MiB state must not enqueue one.
	host.pollStable()
	require.True(t, timer.executorIdle())
	require.Equal(t, 1, memoryDirectorCountRestoreCompleted(host.report(t)))
	require.Equal(t, restored.LimitBytes, host.router.MemoryCacheStats().LimitBytes)

	// ---- refill after restore: new stores are accepted and charged ---------------------
	usedBeforeRefill := restored.UsedBytes
	require.NoError(t, host.fillCache(t, 24))
	filled := host.router.MemoryCacheStats()
	require.Greater(t, filled.UsedBytes, usedBeforeRefill,
		"new DNS stores must be accepted after RestoreMemoryCacheBudget")
	require.Greater(t, filled.ExactEntries, restored.ExactEntries,
		"new real cache entries must be stored after restore")
	require.Equal(t, restored.Refused, filled.Refused,
		"restore makes the next stores succeed rather than incrementing Refused")
	require.Equal(t, filled.ConfiguredLimitBytes, filled.LimitBytes)
	t.Logf("after restore refill: used=%d entries=%d limit=%d", filled.UsedBytes, filled.ExactEntries, filled.LimitBytes)

	host.pollStable()
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
		"the Armed band must not start another DNS trim just because the cache refilled")

	// ---- 29 MiB: real nextState Armed -> Normal; guard sees Normal; no repeated restore --
	host.setUsage(29)
	host.pollStable()
	require.Equal(t, pressureStateNormal, timer.state)
	require.Eventually(t, func() bool {
		guard.Advance()
		return guard.Level() == resourceguard.LevelNormal
	}, time.Second, time.Millisecond)
	require.Equal(t, 1, memoryDirectorCountRestoreCompleted(host.report(t)))
	require.True(t, timer.executorIdle())
	require.Equal(t, filled.LimitBytes, host.router.MemoryCacheStats().LimitBytes)

	// ---- 46 MiB again: crisis edge, then +31s sustained -> planner trims the restored cache
	host.setUsage(46)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, timer.state)
	guard.Advance()
	require.Equal(t, resourceguard.LevelCritical, guard.Level())
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	crisisSnapshot := host.observer.snapshot(*host.clock)
	require.Equal(t, uint64(2), crisisSnapshot.CrisisActions)

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	secondReport := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, secondReport.LastDecision.Kind,
		"the planner must select the DNS holder again after restore+refill and a new Critical episode")
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, secondReport.LastDecision.Action.Kind)
	require.NotEqual(t, firstActionID, secondReport.LastDecision.ActionID)
	host.waitDirectorExecuted(t)

	afterSecondTrim := host.router.MemoryCacheStats()
	require.Less(t, afterSecondTrim.UsedBytes, filled.UsedBytes)
	require.Zero(t, afterSecondTrim.UsedBytes)
	t.Logf("after second Critical DNS trim (after restore+refill): used=%d entries=%d limit=%d",
		afterSecondTrim.UsedBytes, afterSecondTrim.ExactEntries, afterSecondTrim.LimitBytes)

	host.pollStable()
	finalReport := host.report(t)
	require.True(t, finalReport.LastDecision.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, finalReport.LastDecision.Outcome)
	require.Equal(t, MemoryDirectorDecisionStop, finalReport.LastDecision.Kind)
	require.Contains(t, finalReport.LastDecision.Reason, "no candidate offered")
	require.Equal(t, uint64(initial.UsedBytes+(filled.UsedBytes-afterTrim.UsedBytes)), timer.memoryDirector.CreditedBytes())

	// Only one restore happened across both pressure episodes and the refill; the trim
	// receipts/generations stayed in the planner chain (the first action's receipt was
	// applied at the Armed transition above).
	require.Equal(t, 1, memoryDirectorCountRestoreCompleted(finalReport))
	require.NotEmpty(t, firstActionID)
}
