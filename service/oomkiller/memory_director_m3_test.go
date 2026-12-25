package oomkiller

// M3 regression tests: the window between the executor's pre-effect checks and the real DNS
// TrimMemoryCache call must not let a revoked action evict. Two blockers make the race
// deterministic:
//
//   1. memoryDirectorBeforeEffectHook parks the executor after its preliminary checks and
//      immediately before the final serial check. A real poll lowers 46 MiB -> 33 MiB, the
//      planner cancels the pending DNS action; after release the final check must abort and
//      the real DNS ledger/limit/entries must be unchanged.
//   2. A blocking wrapper around the owner's generation-aware trim parks AFTER the timer's
//      final check (inside the owner call). The real Router.ClearCache advances the DNS policy
//      generation, and a real poll observes the new generation (timer epoch advances and the
//      planner cancels the pending action); when the wrapper delegates, the owner's
//      TrimMemoryCacheIfGeneration checks the expected pair under its own locks and returns
//      stale-generation without changing the limit or ledger.
//
// Both use the same real dns.Router/Client/cache + real adaptiveTimer/queue/executor fixture
// as the other wiring tests; the only synthetic inputs are footprint/connections/clock and the
// fake DNS transport (no network). Negative control: deleting the final check makes the
// first test fail with a real eviction/limit change.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func TestMemoryDirectorWiringM3RevokedBeforeOwnerTrimDoesNotEvict(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024))

	entered := make(chan struct{})
	release := make(chan struct{})
	hook := func() {
		select {
		case <-entered:
		default:
			close(entered)
		}
		<-release
	}
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = hook
	timer.access.Unlock()

	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	firstActionID := selected.LastDecision.ActionID

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the director trim never reached the before-effect hook")
	}

	// While the executor is parked after its checks, a real poll drops 46 -> 29 MiB. The real
	// nextState goes Triggered -> Normal, which no longer permits a DNS trim, so the planner
	// cancels its pending action. (Armed would still permit DNS and is exercised separately.)
	host.setUsage(29)
	host.pollStable()
	require.Equal(t, pressureStateNormal, timer.state)
	cancelled := host.report(t)
	require.Equal(t, MemoryDirectorOutcomeCancelled, cancelled.LastDecision.Outcome,
		"the falling poll must revoke the pending planner action")
	require.Equal(t, firstActionID, cancelled.LastDecision.ActionID)

	close(release)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	// The old action must not have lowered the limit or evicted a single entry.
	after := host.router.MemoryCacheStats()
	require.Equal(t, initial.UsedBytes, after.UsedBytes, "revoked trim must not evict")
	require.Equal(t, initial.ExactEntries, after.ExactEntries)
	require.Equal(t, initial.LimitBytes, after.LimitBytes, "revoked trim must not lower the DNS limit")
	require.Zero(t, timer.memoryDirector.CreditedBytes())

	report := host.report(t)
	foundRevoked := false
	for _, event := range report.Events {
		if event.ActionID == firstActionID && event.Event == "pre-effect-revoked" {
			foundRevoked = true
		}
	}
	require.True(t, foundRevoked, "the final serial check must record the pre-effect revocation")
	require.Zero(t, host.directorReceiptCount(), "an aborted action has no owner receipt to apply")
}

func TestMemoryDirectorWiringM3DNSGenerationChangeRejectedUnderOwnerLock(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024))
	require.Equal(t, initial.ConfiguredLimitBytes, initial.LimitBytes)

	realGenerationTrim := timer.memoryDirectorDNSTrimGeneration
	require.NotNil(t, realGenerationTrim, "the production router must implement the generation-aware optional capability")
	entered := make(chan struct{})
	release := make(chan struct{})
	blockingTrim := func(targetBytes int64, policyGeneration, networkGeneration uint64) adapter.MemoryCacheTrimReceipt {
		select {
		case <-entered:
		default:
			close(entered)
		}
		<-release
		return realGenerationTrim(targetBytes, policyGeneration, networkGeneration)
	}
	timer.memoryDirectorDNSTrimGeneration = blockingTrim

	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	firstActionID := selected.LastDecision.ActionID

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the director trim never reached the owner-call seam")
	}

	// The executor has passed the timer's final check and is parked at the owner call. ClearCache
	// is a real DNS generation change (policyGeneration++) that purges the cache; then a real
	// poll observes the new generation and the timer epoch advances, cancelling the planner pending.
	host.router.ClearCache()
	afterClear := host.router.MemoryCacheStats()
	require.Zero(t, afterClear.UsedBytes)
	require.Equal(t, initial.ConfiguredLimitBytes, afterClear.LimitBytes)
	host.pollStable()
	require.Equal(t, MemoryDirectorOutcomeCancelled, host.report(t).LastDecision.Outcome,
		"the generation change observed by poll must revoke the pending planner action")

	close(release)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	// The owner compared the old expected pair with the current generation under its own
	// locks and refused: no limit lowering (the action target was 818664), no eviction.
	after := host.router.MemoryCacheStats()
	require.Equal(t, initial.ConfiguredLimitBytes, after.LimitBytes,
		"the stale owner trim must not lower the DNS limit")
	require.Zero(t, after.UsedBytes)
	require.Zero(t, after.ExactEntries)
	require.Zero(t, timer.memoryDirector.CreditedBytes())

	// The stale receipt is marked unmatchable and ignored on the next poll; no benefit is booked.
	host.pollStable()
	ignored := host.report(t)
	require.GreaterOrEqual(t, ignored.LastDecision.IgnoredReceipts, 1)
	require.Zero(t, ignored.LastDecision.CreditedBytes)
	require.Zero(t, timer.memoryDirector.CreditedBytes())

	foundStaleCompleted := false
	for _, event := range host.report(t).Events {
		if event.ActionID == firstActionID && event.Event == "completed" &&
			event.Reason != "" && event.Outcome == MemoryDirectorOutcomeNotExecuted {
			foundStaleCompleted = true
		}
	}
	require.True(t, foundStaleCompleted, "the owner's stale-generation receipt must be recorded as not executed")
}
