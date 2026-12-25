package oomkiller

// JJB-TF-MEM-03 / IOS-REBOUND: crisis-rebound evidence latch (recheck-4, RB03/RB04).
//
// A valid new-evidence sample after the completed crisis sets the latch; temporarily being
// unable to dispatch (1s release interval, executor busy, pressure preemption) must not erase
// it. The latch is consumed only by a genuine owner result (accepted, refused, low-yield or
// wait) or a planner timeout; local not-executed paths keep it for a later safe re-offer.
// Leaving Triggered or submitting a new crisis clears it.

import (
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// TestMemoryDirectorCrisisReboundEvidenceLatchSurvivesReleaseInterval is the reviewer timing:
//
//	45 crisis complete -> +100ms sample 41 (last=41);
//	+500ms sample 44 (44 >= 41+512KiB, substantive) but the 1s release interval blocks dispatch;
//	+1s same 44 (below the original 45MiB baseline and equal to the previous sample): the latch
//	set at +500ms must still be there, so this poll may now select the real DNS candidate.
//
// The old per-sample recompute cleared the latch at +1s and lost eligibility until the old 30s
// cooldown expired.
func TestMemoryDirectorCrisisReboundEvidenceLatchSurvivesReleaseInterval(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
	timer.access.Lock()
	cooldownUntil := timer.idleCooldownUntil
	lastRelease := timer.lastRelease
	timer.access.Unlock()

	// Post-completion sample 41 at +100ms.
	host.advance(100 * time.Millisecond)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	timer.access.Lock()
	lastUsage := timer.memoryDirectorCrisisLastUsage
	latch := timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	require.Equal(t, uint64(41<<20), lastUsage)
	require.False(t, latch, "a lower post-reset sample must not set the latch")

	// +500ms: 44 is a 3 MiB rise vs last=41 (>=512KiB) but the 1s release interval blocks.
	host.advance(400 * time.Millisecond)
	reboundSetUsageMiB(host, 44.0)
	reboundLogGate(t, host, "latch/44-at+500ms")
	host.pollStable()
	timer.access.Lock()
	latch = timer.memoryDirectorCrisisRebound
	lastUsage = timer.memoryDirectorCrisisLastUsage
	timer.access.Unlock()
	require.True(t, latch, "the valid 41->44 new evidence must set the latch before scheduling is possible")
	require.Equal(t, uint64(44<<20), lastUsage)
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
		"the preserved release interval must still block dispatch at +500ms")
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes,
		"no DNS owner call may happen while the release interval blocks the latch")
	require.True(t, host.clock.Before(cooldownUntil))
	require.GreaterOrEqual(t, host.clock.Sub(lastRelease), 500*time.Millisecond)

	// +1s: same 44, now below the original 45 MiB baseline and equal to the previous sample.
	// The latch must survive and the 1s release interval has now elapsed.
	host.advance(500 * time.Millisecond)
	reboundSetUsageMiB(host, 44.0)
	reboundLogGate(t, host, "latch/44-at+1s")
	host.pollStable()
	timer.access.Lock()
	latch = timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	require.True(t, latch, "an equal lower sample at +1s must not erase the earlier valid evidence latch")
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind,
		"the retained latch must authorize dispatch once the 1s release interval is over")
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	require.Equal(t, memoryDirectorDNSOwner, decision.Action.Owner)
	require.True(t, host.clock.Before(cooldownUntil), "the old 30s cooldown has not expired")
	actionID := decision.ActionID

	host.waitDirectorExecuted(t)
	afterTrim := host.router.MemoryCacheStats()
	require.Less(t, afterTrim.UsedBytes, initial.UsedBytes)
	require.Less(t, afterTrim.ExactEntries, initial.ExactEntries)

	// The real owner-returned receipt (OwnerCalled=true) consumes the latch and anchors the
	// baseline at the current measured-level sample so the same old 44 cannot immediately re-arm.
	host.pollStable()
	receiptDecision := host.report(t).LastDecision
	require.True(t, receiptDecision.ReceiptApplied)
	require.Equal(t, actionID, receiptDecision.Receipt.ActionID)
	require.True(t, receiptDecision.Receipt.OwnerCalled)
	require.Greater(t, receiptDecision.CreditedBytes, uint64(0))
	timer.access.Lock()
	latchAfterReceipt := timer.memoryDirectorCrisisRebound
	baselineAfterReceipt := timer.memoryDirectorCrisisBaselineUsage
	lastAfterReceipt := timer.memoryDirectorCrisisLastUsage
	timer.access.Unlock()
	require.False(t, latchAfterReceipt, "an executed owner result must consume the latch")
	require.Equal(t, uint64(44<<20), baselineAfterReceipt, "post-consumption anchor is the current measured level")
	require.Equal(t, uint64(44<<20), lastAfterReceipt)
}

// TestMemoryDirectorCrisisReboundLatchSurvivesClaimMiss checks the "never executed" path:
// the shared claim is held, so the director request is locally refused (Executed=false,
// OwnerCalled=false). That must NOT consume the latch. The planner's existing failure backoff
// still bounds the retry; once the claim is free and the backoff elapses, the same evidence can
// be dispatched for real.
func TestMemoryDirectorCrisisReboundLatchSurvivesClaimMiss(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)

	claim := &resourceguard.ReclaimClaim{}
	releaseClaim, claimed := claim.TryClaim()
	require.True(t, claimed)
	defer releaseClaim()
	timer.reclaimClaim.Store(claim)
	defer timer.reclaimClaim.Store(nil)

	host.pollStable()
	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, first.Action.Kind)
	require.Eventually(t, func() bool {
		return timer.executorIdle() && host.directorReceiptCount() > 0
	}, 5*time.Second, time.Millisecond, "the claim-missed director request must complete locally without an owner call")
	timer.access.Lock()
	latch := timer.memoryDirectorCrisisRebound
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.True(t, latch, "a claim-missed (never executed) request must retain the latch")
	require.Len(t, receipts, 1)
	require.False(t, receipts[0].Executed)
	require.False(t, receipts[0].OwnerCalled, "the shared-claim miss never reached the DNS owner")
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// Applying the local not-executed receipt books the planner's failure backoff but must not
	// consume the latch or credit a release.
	host.pollStable()
	afterClaimMiss := host.report(t).LastDecision
	require.True(t, afterClaimMiss.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, afterClaimMiss.Outcome)
	require.NotEqual(t, MemoryDirectorDecisionAction, afterClaimMiss.Kind, "the existing failure backoff must bound the retry")
	timer.access.Lock()
	latch = timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	require.True(t, latch, "applying a local not-executed receipt must not consume the latch")
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// Free the claim, let the planner's one-second failure backoff elapse, and the retained
	// latch re-offers the same candidate for a real owner execution (inside the old 30s cooldown).
	releaseClaim()
	host.advance(time.Second)
	host.pollStable()
	retry := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, retry.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, retry.Action.Kind)
	host.waitDirectorExecuted(t)
	afterRetry := host.router.MemoryCacheStats()
	require.Less(t, afterRetry.UsedBytes, initial.UsedBytes)
	require.Less(t, afterRetry.ExactEntries, initial.ExactEntries)
}

// TestMemoryDirectorCrisisReboundLatchClearedOnLevelExit: leaving Triggered revokes the latch
// and all evidence state. A later re-entry is a new crisis edge and must not reuse the old
// evidence.
func TestMemoryDirectorCrisisReboundLatchClearedOnLevelExit(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(100 * time.Millisecond)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	host.advance(400 * time.Millisecond)
	reboundSetUsageMiB(host, 44.0)
	host.pollStable()
	timer.access.Lock()
	require.True(t, timer.memoryDirectorCrisisRebound)
	timer.access.Unlock()

	// A measurement below the 35 MiB crisis exit line leaves Triggered (20 -> Normal) and
	// resets the latch, baseline, completion and completion-sequence fence.
	host.setUsage(20)
	host.pollStable()
	require.Equal(t, pressureStateNormal, reboundTimerState(timer))
	timer.access.Lock()
	latch := timer.memoryDirectorCrisisRebound
	baselineValid := timer.memoryDirectorCrisisBaselineValid
	completed := timer.memoryDirectorCrisisCompleted
	completedSeq := timer.memoryDirectorCrisisCompletedSeq
	timer.access.Unlock()
	require.False(t, latch)
	require.False(t, baselineValid)
	require.False(t, completed)
	require.Zero(t, completedSeq)
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// Re-entering at 46 is the normal crisis edge, not a director rebound from the old latch.
	host.setUsage(46)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, reboundTimerState(timer))
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	require.Equal(t, uint64(2), host.observer.snapshot(*host.clock).CrisisActions)
	timer.access.Lock()
	require.False(t, timer.memoryDirectorCrisisRebound)
	timer.access.Unlock()
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)
}

// TestMemoryDirectorCrisisReboundLatchConsumedOnPlannerTimeout covers the timeout path: the
// selected action is parked at the existing pre-effect hook past its receipt deadline. The
// planner times it out; the latch is consumed and the parked action is revoked without an owner
// call (the existing timeout/revocation rules still apply).
func TestMemoryDirectorCrisisReboundLatchConsumedOnPlannerTimeout(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()
	defer closeRelease()

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)
	host.pollStable()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the selected director action never reached its pre-effect hook")
	}
	timer.access.Lock()
	require.True(t, timer.memoryDirectorCrisisRebound)
	timer.access.Unlock()

	// Past the action's 30s receipt deadline: Next times it out, books the existing timeout
	// failure/shared-group block, and consumes the latch.
	host.advance(31 * time.Second)
	host.pollStable()
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	latch := timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorOutcomeTimedOut, decision.Outcome)
	require.False(t, latch, "a timed-out pending action consumes the latch")
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	closeRelease()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes,
		"the parked action must be revoked by the existing timeout/pending rules without an owner call")
}

// TestMemoryDirectorCrisisReboundLatchConsumedByLowYield: an owner that really runs but
// releases zero bytes returns Executed=true / ActualReleasedBytes=0. That is still an
// owner-returned result, so it consumes the latch; the planner's existing low-yield cooldown
// (and exhausted latch after its max attempts) remains the only retry bound.
func TestMemoryDirectorCrisisReboundLatchConsumedByLowYield(t *testing.T) {
	f := newMemoryDirectorDriftDNSFixture(t)
	timer := f.adaptiveTimer

	f.pollStable()
	waitForReclaimActions(t, timer, f.observer, f.clock, 1)
	f.advance(time.Second)
	f.setUsage(41)
	f.pollStable()
	f.advance(time.Second)
	f.setUsage(46)
	f.pollStable()
	first := timer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, first.Action.Kind)
	f.waitTrimDone(t)
	require.Equal(t, 1, f.trimCalls)

	// Apply the zero-release owner receipt: the latch is consumed and the planner books the
	// existing low-yield cooldown/exhaustion; it must not re-open the old evidence.
	f.pollStable()
	low := timer.memoryDirectorLastDecision
	require.True(t, low.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeLowYield, low.Outcome)
	require.True(t, low.Receipt.OwnerCalled)
	timer.access.Lock()
	latch := timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	require.False(t, latch, "an executed low-yield owner result must consume the latch")
	require.Equal(t, MemoryDirectorDecisionWait, low.Kind)
	require.Equal(t, 1, f.trimCalls)

	f.advance(time.Second)
	f.setUsage(46)
	f.pollStable()
	require.NotEqual(t, MemoryDirectorDecisionAction, timer.memoryDirectorLastDecision.Kind,
		"the planner's low-yield cooldown, not a retained latch, bounds the retry")
	require.Equal(t, 1, f.trimCalls)
}

// TestMemoryDirectorCrisisReboundLatchClearedOnStop: stop() is terminal for the timer
// instance; the latch and evidence must not remain usable on a late poll. A reloaded timer is
// a new zero-valued instance (covered by the existing reload identity tests).
func TestMemoryDirectorCrisisReboundLatchClearedOnStop(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(100 * time.Millisecond)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	host.advance(400 * time.Millisecond)
	reboundSetUsageMiB(host, 44.0)
	host.pollStable()
	timer.access.Lock()
	require.True(t, timer.memoryDirectorCrisisRebound)
	timer.access.Unlock()

	timer.stop()
	timer.access.Lock()
	latch := timer.memoryDirectorCrisisRebound
	baselineValid := timer.memoryDirectorCrisisBaselineValid
	completed := timer.memoryDirectorCrisisCompleted
	timer.access.Unlock()
	require.False(t, latch, "stop must clear the crisis-rebound latch")
	require.False(t, baselineValid)
	require.False(t, completed)
}

// TestMemoryDirectorCrisisReboundLatchSurvivesTheLegacyIdleCooldown: the latch still needs the
// Director's own crisis cooldown to still be active (the gate reads that dedicated deadline),
// but a legacy idle low-yield pass renewing idleCooldownUntil must not erase the exception.
// idleCooldownUntil only protects the legacy idle ladder's self-repeat; using its equality with
// the crisis deadline let a recurring legacy idle pass suspend the Director indefinitely.
func TestMemoryDirectorCrisisReboundLatchSurvivesTheLegacyIdleCooldown(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(100 * time.Millisecond)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	host.advance(400 * time.Millisecond)
	reboundSetUsageMiB(host, 44.0)
	host.pollStable()
	timer.access.Lock()
	latch := timer.memoryDirectorCrisisRebound
	atSafeBoundary := host.clock.Add(500 * time.Millisecond) // exactly the 1s release boundary; old crisis cooldown still active
	allowedWithCrisisCooldown := timer.memoryDirectorCanOfferLocked(pressureStateTriggered, false, atSafeBoundary)
	originalCooldown := timer.idleCooldownUntil
	timer.idleCooldownUntil = originalCooldown.Add(time.Second) // simulate an ordinary idle low-yield pass overwrite
	allowedAfterIdleOverwrite := timer.memoryDirectorCanOfferLocked(pressureStateTriggered, false, atSafeBoundary)
	timer.idleCooldownUntil = originalCooldown
	timer.access.Unlock()
	require.True(t, latch)
	require.True(t, allowedWithCrisisCooldown,
		"the latch may be used at the release boundary while the Director crisis cooldown is active")
	require.True(t, allowedAfterIdleOverwrite,
		"a legacy idle low-yield cooldown is separate from the Director crisis cooldown and cannot erase the latch")
}
