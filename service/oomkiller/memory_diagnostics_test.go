package oomkiller

// JJB-MEM-DIAG-04 / A1 / gate-lane: positive tests for the optional read-only diagnostics.
//
// The legacy-collapse tests in memory_diagnostics_legacy_test.go remain true (the old fields
// are unchanged); these tests prove the ADDITIVE feed distinguishes the real executions.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func diagEventsOfKind(snapshot MemoryDiagnosticSnapshot, kind MemoryDiagnosticEventKind) []MemoryDiagnosticEvent {
	var out []MemoryDiagnosticEvent
	for _, event := range snapshot.Recent {
		if event.Kind == kind {
			out = append(out, event)
		}
	}
	return out
}

func lastDiagEventOfKind(t *testing.T, snapshot MemoryDiagnosticSnapshot, kind MemoryDiagnosticEventKind) MemoryDiagnosticEvent {
	t.Helper()
	events := diagEventsOfKind(snapshot, kind)
	require.NotEmpty(t, events, "expected a %q diagnostic event", kind)
	return events[len(events)-1]
}

func diagCondition(t *testing.T, conditions []MemoryDiagnosticCondition, name string) MemoryDiagnosticCondition {
	t.Helper()
	for _, condition := range conditions {
		if condition.Name == name {
			return condition
		}
	}
	t.Fatalf("condition %q not recorded", name)
	return MemoryDiagnosticCondition{}
}

func requireAfterBlockerNotEvaluated(t *testing.T, conditions []MemoryDiagnosticCondition, blockedIndex int) {
	t.Helper()
	require.Len(t, conditions, len(memoryDirectorGateConditionNames))
	require.True(t, conditions[blockedIndex].Evaluated)
	require.True(t, conditions[blockedIndex].Blocked)
	for index := blockedIndex + 1; index < len(conditions); index++ {
		require.False(t, conditions[index].Evaluated, "condition %s after the blocker must be not-evaluated", conditions[index].Name)
		require.False(t, conditions[index].Blocked)
	}
	for index := 0; index < blockedIndex; index++ {
		require.True(t, conditions[index].Evaluated)
		require.False(t, conditions[index].Blocked)
	}
}

// TestMemoryDiagnosticsOfferGateNamesIntervalAndCooldownBlockers is the positive counterpart of
// the legacy collapse experiment: the same 45 -> 41 -> 46 / 5-connection scenarios now name the
// actual blocker, the frozen elapsed/cooldown context, and which later conditions were not
// evaluated. No gate is called again to build the record.
func TestMemoryDiagnosticsOfferGateNamesIntervalAndCooldownBlockers(t *testing.T) {
	// ---- interval block at +100 ms -----------------------------------------------------
	intervalHost := newMemoryDirectorHostFixture(t, 120)
	intervalObserver := newMemoryDiagnosticObserver(nil)
	intervalHost.adaptiveTimer.diagnostics.Store(intervalObserver)
	intervalHost.pollStable()
	waitForReclaimActions(t, intervalHost.adaptiveTimer, intervalHost.observer, intervalHost.clock, 1)
	intervalHost.advance(100 * time.Millisecond)
	reboundSetUsageMiB(intervalHost, 46)
	intervalHost.pollStable()
	intervalSnapshot := intervalObserver.Snapshot()
	intervalEvent := lastDiagEventOfKind(t, intervalSnapshot, MemoryDiagnosticEventOffer)
	intervalOffer := intervalEvent.Offer
	require.NotNil(t, intervalOffer)
	require.False(t, intervalOffer.Offered)
	require.True(t, intervalOffer.ReachedGate)
	require.Len(t, intervalOffer.GateAttempts, 2, "the ordinary gate and the receipt-continuation call are both recorded")
	require.Equal(t, "release-interval-elapsed", intervalOffer.GateAttempts[0].BlockedBy)
	require.False(t, intervalOffer.GateAttempts[0].Allowed)
	requireAfterBlockerNotEvaluated(t, intervalOffer.GateAttempts[0].Conditions, 6)
	require.True(t, intervalOffer.GateAttempts[0].Conditions[3].Evaluated, "queue-free must be evaluated before the interval check")
	require.Equal(t, time.Duration(100*time.Millisecond), time.Duration(intervalOffer.GateContext.ReleaseElapsed))
	require.Equal(t, int64(defaultReleaseInterval), intervalOffer.GateContext.ReleaseInterval)
	require.NotNil(t, intervalOffer.GateContext)
	require.False(t, intervalOffer.GateAttempts[0].CooldownExceptionChecked,
		"an elapsed interval blocks before the cooldown exception is evaluated")
	require.True(t, intervalEvent.ObservationSequenceKnown)
	require.Equal(t, intervalOffer.ObservationSequence, intervalEvent.ObservationSequence)
	require.Equal(t, intervalHost.adaptiveTimer.observationSeq.Load(), intervalOffer.ObservationSequence)
	require.Equal(t, "stop", intervalOffer.DecisionKind)
	require.Contains(t, intervalOffer.DecisionReason, "no candidate offered")

	// ---- cooldown block at +2 s after the real rebound trim and its receipt ------------
	cooldownHost := newMemoryDirectorHostFixture(t, 120)
	cooldownObserver := newMemoryDiagnosticObserver(nil)
	cooldownHost.adaptiveTimer.diagnostics.Store(cooldownObserver)
	cooldownHost.pollStable()
	waitForReclaimActions(t, cooldownHost.adaptiveTimer, cooldownHost.observer, cooldownHost.clock, 1)
	cooldownHost.advance(2 * time.Second)
	reboundSetUsageMiB(cooldownHost, 46)
	cooldownHost.pollStable()
	first := cooldownHost.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	for index := 0; index < 2; index++ {
		cooldownHost.waitDirectorExecuted(t)
		cooldownHost.pollStable()
	}
	cooldownHost.pollStable()
	cooldownEvent := lastDiagEventOfKind(t, cooldownObserver.Snapshot(), MemoryDiagnosticEventOffer)
	cooldownOffer := cooldownEvent.Offer
	require.NotNil(t, cooldownOffer)
	require.False(t, cooldownOffer.Offered)
	require.Equal(t, "idle-cooldown-elapsed-or-exception", cooldownOffer.GateAttempts[0].BlockedBy)
	require.True(t, cooldownOffer.GateAttempts[0].CooldownExceptionChecked)
	require.True(t, cooldownOffer.GateAttempts[0].SameCrisisCooldown)
	require.False(t, cooldownOffer.GateAttempts[0].CrisisRebound, "the owner-called receipt must have consumed the latch")
	require.False(t, cooldownOffer.GateAttempts[0].ReceiptContinuation)
	requireAfterBlockerNotEvaluated(t, cooldownOffer.GateAttempts[0].Conditions, 7)
	require.NotNil(t, cooldownOffer.GateContext)
	require.True(t, cooldownOffer.GateContext.IdleCooldownRemaining > 0)
	require.NotEqual(t, intervalOffer.GateAttempts[0].BlockedBy, cooldownOffer.GateAttempts[0].BlockedBy)
	require.Equal(t, "stop", cooldownOffer.DecisionKind)
}

// TestMemoryDiagnosticsGateRecordsSecondAttemptReceiptContinuation shows the two real gate
// calls in one poll: the ordinary call is blocked by the idle cooldown (the latch was consumed
// by the owner-called receipt), then the matchable-owner-receipt continuation is allowed. Both
// the retest and its exact poll observation sequence are linked to the action.
func TestMemoryDiagnosticsGateRecordsSecondAttemptReceiptContinuation(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	reboundSetUsageMiB(host, 46)
	host.pollStable()
	require.Equal(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	host.waitDirectorExecuted(t)
	host.pollStable()
	decision := host.report(t).LastDecision
	require.True(t, decision.ReceiptApplied)
	require.NotNil(t, decision.Retest)
	event := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventOffer)
	offer := event.Offer
	require.NotNil(t, offer)
	require.True(t, offer.ReceiptApplied)
	require.True(t, offer.Offered)
	require.Len(t, offer.GateAttempts, 2)
	require.Equal(t, "idle-cooldown-elapsed-or-exception", offer.GateAttempts[0].BlockedBy)
	require.False(t, offer.GateAttempts[0].Allowed)
	require.True(t, offer.GateAttempts[1].Allowed)
	require.True(t, offer.GateAttempts[1].AllowReceiptContinuation)
	require.True(t, offer.GateAttempts[1].ReceiptContinuation)
	require.Equal(t, offer.ObservationSequence, event.ObservationSequence)
	require.NotNil(t, offer.Retest)
	require.Equal(t, decision.Receipt.ActionID, offer.Retest.ActionID)
	require.Equal(t, offer.ObservationSequence, offer.Retest.ObservationSequence,
		"the retest must be linked to the poll's own sequence, not a later Load()")
	require.Equal(t, decision.Retest.FootprintBytes, offer.Retest.FootprintBytes)
	require.Equal(t, decision.Retest.DeltaBytes, offer.Retest.DeltaBytes)
	require.True(t, offer.Retest.Known)
}

// TestMemoryDiagnosticsOfferSeparatesPlannerRejectionFromGateBlock uses the real drift-DNS
// fixture. The gate allows candidates, the planner actually rejects the offered DNS candidate
// as cooling-down after a real low-yield owner result; the offer record shows both facts.
func TestMemoryDiagnosticsOfferSeparatesPlannerRejectionFromGateBlock(t *testing.T) {
	f := newMemoryDirectorDriftDNSFixture(t)
	observer := newMemoryDiagnosticObserver(nil)
	f.adaptiveTimer.diagnostics.Store(observer)
	f.pollStable()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	f.advance(31 * time.Second)
	f.setUsage(46)
	f.pollStable()
	require.Equal(t, MemoryDirectorDecisionAction, f.adaptiveTimer.memoryDirectorLastDecision.Kind)
	f.waitTrimDone(t)
	f.pollStable()
	require.Equal(t, MemoryDirectorOutcomeLowYield, f.adaptiveTimer.memoryDirectorLastDecision.Outcome)
	f.advance(time.Second)
	f.usage.Store(uint64(46<<20) - 1)
	f.pollStable()
	decision := f.adaptiveTimer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorDecisionWait, decision.Kind)
	event := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventOffer)
	offer := event.Offer
	require.NotNil(t, offer)
	require.True(t, offer.Offered)
	require.Greater(t, offer.CandidatesBuilt, 0)
	require.NotEmpty(t, offer.GateAttempts)
	require.True(t, offer.GateAttempts[len(offer.GateAttempts)-1].Allowed)
	require.Equal(t, "wait", offer.DecisionKind)
	foundCooling := false
	for _, rejected := range offer.Rejected {
		if rejected.Reason == "cooling-down" {
			foundCooling = true
			require.False(t, rejected.CooldownUntil.IsZero())
		}
	}
	require.True(t, foundCooling, "planner cooling-down rejection must be carried in the offer event")
	require.Contains(t, offer.DecisionReason, "cooling-down")
}

// TestMemoryDiagnosticsOfferRecordsReceiptWaitWhileExecutorInFlight parks the real director
// executor at its existing test seam. The next poll sees the same planner pending action and a
// blocked queue-free gate; the offer carries both the gate blocker and the planner's receipt wait.
func TestMemoryDiagnosticsOfferRecordsReceiptWaitWhileExecutorInFlight(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	observer := newMemoryDiagnosticObserver(nil)
	timer.diagnostics.Store(observer)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	defer closeRelease()
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	reboundSetUsageMiB(host, 46)
	host.pollStable()
	require.Equal(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("director executor never reached the before-effect hook")
	}
	host.pollStable()
	event := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventOffer)
	offer := event.Offer
	require.NotNil(t, offer)
	require.False(t, offer.Offered)
	require.Equal(t, "queue-free", offer.GateAttempts[0].BlockedBy)
	require.Equal(t, "wait", offer.DecisionKind)
	require.Contains(t, offer.DecisionReason, "awaiting receipt")
	require.NotEmpty(t, offer.PendingActionID)
	require.NotEmpty(t, offer.ActionID)
	require.Equal(t, offer.PendingActionID, offer.ActionID)
	closeRelease()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
}

// TestMemoryDiagnosticsGCGateRecordsActualFreeReadingRunsTheRealGateOnce checks the idle L3
// path: with usage below armed and a small free-span reading the gate is evaluated once, the
// actual reading is recorded (not re-read), the runtime layer is marked gate-denied, and no
// GC-run event exists.
func TestMemoryDiagnosticsGCGateRecordsActualFreeReadingAndGateDeniedStep(t *testing.T) {
	fixture, _, _ := newObservedTimer(t)
	observer := newMemoryDiagnosticObserver(nil)
	fixture.adaptiveTimer.diagnostics.Store(observer)
	fixture.setUsage(33)
	fixture.adaptiveTimer.trimCaches = func(context.Context) int { return 0 }
	fixture.adaptiveTimer.trimMemory = func(context.Context) { fixture.setUsage(33) }
	var reads atomic.Int32
	fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { reads.Add(1); return 123456 }
	fixture.release()

	snapshot := observer.Snapshot()
	var gate *MemoryDiagnosticGCGate
	for _, event := range snapshot.Recent {
		if event.GCGate != nil && event.GCGate.Gate == "shouldFreeOSMemory" {
			gate = event.GCGate
		}
	}
	require.NotNil(t, gate)
	require.Equal(t, "idle", gate.Trigger)
	require.False(t, gate.ShouldRun)
	require.Equal(t, "below-armed-and-runtime-reclaimable-below-floor", gate.Reason)
	require.True(t, gate.ArmedCheckEvaluated)
	require.False(t, gate.AtArmed)
	require.True(t, gate.ReclaimableEvaluated)
	require.True(t, gate.ReclaimableKnown)
	require.Equal(t, uint64(123456), gate.ReclaimableBytes)
	require.Equal(t, uint64(defaultIdleBenefitFloor), gate.BenefitFloorBytes)
	require.Equal(t, int32(1), reads.Load(), "the gate's own reading must be reused for the record")
	require.True(t, diagCondition(t, gate.Conditions, "runtime-reclaimable").Blocked)
	require.True(t, diagCondition(t, gate.Conditions, "at-or-above-armed").Evaluated)
	require.Empty(t, diagEventsOfKind(snapshot, MemoryDiagnosticEventGCRun))

	reclaimEvent := lastDiagEventOfKind(t, snapshot, MemoryDiagnosticEventReclaim)
	reclaim := reclaimEvent.Reclaim
	require.NotNil(t, reclaim)
	require.Equal(t, "idle", reclaim.Kind)
	require.Len(t, reclaim.Steps, 3)
	require.Equal(t, reclaimLayerCache, reclaim.Steps[0].Name)
	require.True(t, reclaim.Steps[0].Executed)
	require.True(t, reclaim.Steps[0].CacheEntriesKnown)
	require.Equal(t, reclaimLayerPools, reclaim.Steps[1].Name)
	require.True(t, reclaim.Steps[1].Executed)
	require.Equal(t, reclaimLayerRuntime, reclaim.Steps[2].Name)
	require.False(t, reclaim.Steps[2].Executed)
	require.Equal(t, "gate-denied", reclaim.Steps[2].Outcome)
	require.NotNil(t, reclaim.GCGate)
	require.Equal(t, "runtime-gate-denied", reclaim.StopReason)
	require.Empty(t, reclaim.GCTrigger)
	require.Equal(t, "pools", reclaim.Stage)
}

// TestMemoryDiagnosticsGCGateArmedShortCircuitAndGCRun demonstrates the other branch of
// shouldFreeOSMemory: at/above armed the gate allows without reading the free-span metric, then
// the real GC entry emits a gc-run record with metrics before/after and the executor step ran.
func TestMemoryDiagnosticsGCGateArmedShortCircuitAndGCRun(t *testing.T) {
	fixture, _, _ := newObservedTimer(t)
	observer := newMemoryDiagnosticObserver(nil)
	fixture.adaptiveTimer.diagnostics.Store(observer)
	fixture.adaptiveTimer.lastUsage = 43 * 1024 * 1024
	fixture.setUsage(41)
	fixture.adaptiveTimer.trimCaches = func(context.Context) int { return 0 }
	fixture.adaptiveTimer.trimMemory = func(context.Context) { fixture.note("pools") }
	var freeReads atomic.Int32
	fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { freeReads.Add(1); return 0 }
	fixture.releaseAt(41)

	snapshot := observer.Snapshot()
	var gate *MemoryDiagnosticGCGate
	for _, event := range snapshot.Recent {
		if event.GCGate != nil && event.GCGate.Gate == "shouldFreeOSMemory" {
			gate = event.GCGate
		}
	}
	require.NotNil(t, gate)
	require.True(t, gate.ShouldRun)
	require.Equal(t, "at-or-above-armed", gate.Reason)
	require.True(t, gate.ArmedCheckEvaluated)
	require.True(t, gate.AtArmed)
	require.False(t, gate.ReclaimableEvaluated, "the armed path must not read free spans")
	require.False(t, gate.ReclaimableKnown)
	require.Equal(t, int32(0), freeReads.Load(), "runtimeReclaimable must not be called on the armed path")
	notRead := diagCondition(t, gate.Conditions, "runtime-reclaimable")
	require.False(t, notRead.Evaluated)
	require.False(t, notRead.Blocked)

	runEvent := lastDiagEventOfKind(t, snapshot, MemoryDiagnosticEventGCRun)
	run := runEvent.GCRun
	require.NotNil(t, run)
	require.Equal(t, "idle", run.Trigger)
	require.Equal(t, "forced", run.Mode)
	require.True(t, run.Executed)
	require.NotNil(t, run.RuntimeBefore)
	require.NotNil(t, run.RuntimeAfter)
	require.True(t, run.RuntimeBefore.Known)
	require.True(t, run.RuntimeAfter.Known)
	require.NotNil(t, run.PressureGateBefore)
	require.NotNil(t, run.PressureGateAfter)

	reclaim := lastDiagEventOfKind(t, snapshot, MemoryDiagnosticEventReclaim).Reclaim
	require.Equal(t, "idle", reclaim.Kind)
	require.True(t, reclaim.Steps[len(reclaim.Steps)-1].Executed)
	require.Equal(t, reclaimLayerRuntime, reclaim.Steps[len(reclaim.Steps)-1].Name)
	require.Equal(t, "ran", reclaim.Steps[len(reclaim.Steps)-1].Outcome)
	require.Equal(t, "runtime", reclaim.Stage)
	require.Equal(t, "idle", reclaim.GCTrigger)
	require.Equal(t, "forced", reclaim.GCMode)
}

// TestMemoryDiagnosticsPressureGCGateReasons checks the real pressure callback gate. The same
// legacy stage now carries the branch that decided it (first emergency, below floor, at floor
// but no new bytes above the consumed high-water, and the bounded missing-evidence retry), plus
// the frozen pressure ledger and the actual GC entry record.
func TestMemoryDiagnosticsPressureGCGateReasons(t *testing.T) {
	lastPressureGate := func(t *testing.T, observer *MemoryDiagnosticObserver) *MemoryDiagnosticGCGate {
		t.Helper()
		var gate *MemoryDiagnosticGCGate
		for _, event := range observer.Snapshot().Recent {
			if event.GCGate != nil && event.GCGate.Gate == "shouldForcePressureGC" {
				gate = event.GCGate
			}
		}
		require.NotNil(t, gate)
		return gate
	}

	t.Run("below floor then at floor without new bytes", func(t *testing.T) {
		host, timer, _ := newPressureGCGateProbe(t)
		observer := newMemoryDiagnosticObserver(nil)
		timer.diagnostics.Store(observer)
		timer.access.Lock()
		timer.runtimeReclaimable = func() uint64 { return 0 }
		timer.access.Unlock()
		pressureGCNotifyAndWait(t, host, timer)
		first := lastPressureGate(t, observer)
		require.True(t, first.ShouldRun)
		require.Equal(t, "first-emergency", first.Reason)
		require.True(t, first.ReclaimableKnown)
		require.Equal(t, uint64(0), first.ReclaimableBytes)
		run := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventGCRun).GCRun
		require.NotNil(t, run)
		require.Equal(t, "pressure", run.Trigger)
		require.True(t, run.Executed)
		require.NotNil(t, run.PressureGateBefore)
		require.NotNil(t, run.PressureGateAfter)

		pressureGCNotifyAndWait(t, host, timer)
		below := lastPressureGate(t, observer)
		require.False(t, below.ShouldRun)
		require.Equal(t, "runtime-reclaimable-below-floor", below.Reason)
		require.True(t, below.Limited)
		require.Equal(t, uint8(1), below.NoYieldBefore)
		require.NotNil(t, below.PressureGateBefore)
		require.NotNil(t, below.PressureGateAfter)
		require.Equal(t, uint8(1), below.PressureGateBefore.NoYield)
		require.Equal(t, uint8(1), below.PressureGateAfter.NoYield)

		// Same host, change only the free reading to the floor: this is genuinely NEW
		// reclaimable evidence above the consumed high-water (floor - 0 == floor), so the gate
		// reopens and the forced GC really runs again. Its outcome consumes the floor.
		timer.access.Lock()
		timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
		timer.access.Unlock()
		pressureGCNotifyAndWait(t, host, timer)
		newPages := lastPressureGate(t, observer)
		require.True(t, newPages.ShouldRun)
		require.Equal(t, "new-reclaimable-pages", newPages.Reason)
		require.Equal(t, uint64(defaultIdleBenefitFloor), newPages.ReclaimableBytes)
		require.Equal(t, uint64(0), newPages.ConsumedBytes)

		// At the same floor reading again: consumed == floor, delta 0 -> suppressed through a
		// DIFFERENT branch, while the legacy record stays the identical suppressed stage.
		pressureGCNotifyAndWait(t, host, timer)
		atFloor := lastPressureGate(t, observer)
		require.False(t, atFloor.ShouldRun)
		require.Equal(t, "new-reclaimable-below-floor", atFloor.Reason)
		require.Equal(t, uint64(defaultIdleBenefitFloor), atFloor.ReclaimableBytes)
		require.Equal(t, uint64(defaultIdleBenefitFloor), atFloor.ConsumedBytes)
		require.NotEqual(t, below.Reason, atFloor.Reason)
	})

	t.Run("missing evidence bounded retry", func(t *testing.T) {
		host, timer, forced := newPressureGCGateProbe(t)
		observer := newMemoryDiagnosticObserver(nil)
		timer.diagnostics.Store(observer)
		timer.access.Lock()
		timer.runtimeReclaimable = func() uint64 { return 0 }
		timer.pressureGCNoYield = pressureGCMaxNoYield
		timer.pressureGCLevel = pressureStateTriggered
		timer.pressureGCWatermark = 46 * 1024 * 1024
		timer.pressureGCMissingRetryPending = true
		timer.pressureGCMissingRetryUsed = 0
		timer.pressureGCRuntimeConsumed = 0
		timer.access.Unlock()
		before := forced.Load()
		host.advance(4 * time.Second)
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		gate := lastPressureGate(t, observer)
		require.True(t, gate.ShouldRun)
		require.Equal(t, "missing-retry", gate.Reason)
		require.True(t, gate.MissingRetryPendingBefore)
		require.True(t, gate.MissingRetryUsedThisCall)
		require.Greater(t, forced.Load(), before, "the missing-evidence retry must really invoke the collection")
		timer.access.Lock()
		used := timer.pressureGCMissingRetryUsed
		pending := timer.pressureGCMissingRetryPending
		timer.access.Unlock()
		require.EqualValues(t, 1, used)
		require.False(t, pending)
	})
}

// TestMemoryDiagnosticsLayeredStepsReconstructOrdinaryVsThorough proves the additive steps list
// differs where the legacy record is identical (the legacy collapse test above):
// ordinary stops after L2 at the floor (L3 never evaluated); thorough continues to L3 where the
// gate is evaluated and denies. Both have the same legacy "pools" record.
func TestMemoryDiagnosticsLayeredStepsReconstructOrdinaryVsThorough(t *testing.T) {
	cacheAndPools := func(fixture *layeredTimer) {
		fixture.adaptiveTimer.trimCaches = func(context.Context) int {
			fixture.note("cache")
			return 0
		}
		fixture.adaptiveTimer.trimMemory = func(context.Context) {
			fixture.note("pools")
			fixture.setUsage(30)
		}
		fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
		fixture.setUsage(33)
	}

	ordinary, _, _ := newObservedTimer(t)
	ordinaryObserver := newMemoryDiagnosticObserver(nil)
	ordinary.adaptiveTimer.diagnostics.Store(ordinaryObserver)
	cacheAndPools(ordinary)
	ordinary.release()

	thorough, _, _ := newObservedTimer(t)
	thoroughObserver := newMemoryDiagnosticObserver(nil)
	thorough.adaptiveTimer.diagnostics.Store(thoroughObserver)
	cacheAndPools(thorough)
	thorough.adaptiveTimer.runIdleReclaim(&reclaimRequest{
		kind: reclaimIdle, sample: idleSample(33), connections: 10, thorough: true,
	})

	ordinaryReclaim := lastDiagEventOfKind(t, ordinaryObserver.Snapshot(), MemoryDiagnosticEventReclaim).Reclaim
	require.NotNil(t, ordinaryReclaim)
	require.Equal(t, "idle", ordinaryReclaim.Kind)
	require.Equal(t, "floor-reached-after-pools", ordinaryReclaim.StopReason)
	require.Len(t, ordinaryReclaim.Steps, 2)
	require.Equal(t, reclaimLayerCache, ordinaryReclaim.Steps[0].Name)
	require.Equal(t, reclaimLayerPools, ordinaryReclaim.Steps[1].Name)
	require.True(t, ordinaryReclaim.Steps[1].Executed)
	require.Equal(t, uint64(30*1024*1024), ordinaryReclaim.Steps[1].AfterBytes)
	require.Nil(t, ordinaryReclaim.GCGate, "ordinary pass never evaluated the L3 gate")

	thoroughReclaim := lastDiagEventOfKind(t, thoroughObserver.Snapshot(), MemoryDiagnosticEventReclaim).Reclaim
	require.NotNil(t, thoroughReclaim)
	require.Equal(t, "thorough", thoroughReclaim.Variant)
	require.Equal(t, "runtime-gate-denied", thoroughReclaim.StopReason)
	require.Len(t, thoroughReclaim.Steps, 3)
	require.Equal(t, reclaimLayerRuntime, thoroughReclaim.Steps[2].Name)
	require.False(t, thoroughReclaim.Steps[2].Executed)
	require.Equal(t, "gate-denied", thoroughReclaim.Steps[2].Outcome)
	require.NotNil(t, thoroughReclaim.GCGate)
	require.False(t, thoroughReclaim.GCGate.ShouldRun)
	require.Equal(t, "below-armed-and-runtime-reclaimable-below-floor", thoroughReclaim.GCGate.Reason)
	require.Equal(t, "pools", thoroughReclaim.Stage)
}

// TestMemoryDiagnosticsPostCloseSteps proves the explicit pass records each executed layer
// (cache entries, pools, runtime) in steps, not only the last "runtime" stage.
func TestMemoryDiagnosticsPostCloseStepsRecorded(t *testing.T) {
	fixture, legacyObserver, clock := newPostCloseTimer(t, 27)
	diagObserver := newMemoryDiagnosticObserver(nil)
	fixture.adaptiveTimer.diagnostics.Store(diagObserver)
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	waitForReclaimActions(t, fixture.adaptiveTimer, legacyObserver, clock, 1)
	reclaim := lastDiagEventOfKind(t, diagObserver.Snapshot(), MemoryDiagnosticEventReclaim).Reclaim
	require.NotNil(t, reclaim)
	require.Equal(t, "post-close", reclaim.Kind)
	require.Equal(t, "post-close", reclaim.Variant)
	require.Equal(t, "runtime", reclaim.Stage)
	require.Len(t, reclaim.Steps, 3)
	require.Equal(t, reclaimLayerCache, reclaim.Steps[0].Name)
	require.True(t, reclaim.Steps[0].Executed)
	require.True(t, reclaim.Steps[0].CacheEntriesKnown)
	require.Equal(t, reclaimLayerPools, reclaim.Steps[1].Name)
	require.True(t, reclaim.Steps[1].Executed)
	require.Equal(t, reclaimLayerRuntime, reclaim.Steps[2].Name)
	require.True(t, reclaim.Steps[2].Executed)
	require.Equal(t, "completed", reclaim.Outcome)
	require.Equal(t, "post-close", reclaim.GCTrigger)
	run := lastDiagEventOfKind(t, diagObserver.Snapshot(), MemoryDiagnosticEventGCRun).GCRun
	require.NotNil(t, run)
	require.Equal(t, "post-close", run.Trigger)
	require.True(t, run.Executed)
}

// TestMemoryDiagnosticsCrisisReclaimSteps drives the real 45 MiB crisis on the host fixture with
// diagnostics on: the cheap phase (cache + forced GC), its non-revocation and the subsequent
// network reset + release-memory collect are visible as ordered steps, and both real GC entries
// carry the crisis trigger names.
func TestMemoryDiagnosticsCrisisReclaimSteps(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	snapshot := observer.Snapshot()
	reclaim := lastDiagEventOfKind(t, snapshot, MemoryDiagnosticEventReclaim).Reclaim
	require.NotNil(t, reclaim)
	require.Equal(t, "crisis", reclaim.Kind)
	require.Equal(t, "crisis-completed", reclaim.Outcome)
	steps := map[string]MemoryDiagnosticReclaimStep{}
	for _, step := range reclaim.Steps {
		steps[step.Name] = step
	}
	require.Equal(t, "reset-owed", steps["entry-recheck"].Outcome)
	require.True(t, steps[reclaimLayerCache].Executed)
	require.True(t, steps[reclaimLayerRuntime].Executed)
	require.Equal(t, "not-revoked", steps["reset-decision"].Outcome)
	require.True(t, steps["network-reset"].Executed)
	require.True(t, steps["release-memory-collect"].Executed)
	triggers := map[string]bool{}
	for _, event := range diagEventsOfKind(snapshot, MemoryDiagnosticEventGCRun) {
		if event.GCRun != nil {
			triggers[event.GCRun.Trigger] = true
			require.True(t, event.GCRun.Executed)
		}
	}
	require.True(t, triggers["crisis-cheap-phase"], "cheap-phase GC entry must be recorded")
	require.True(t, triggers["crisis-reset"], "reset GC entry must be recorded")
}

// TestMemoryDiagnosticsObserverBoundsAndSnapshotIsolation checks the bounded ring and that a
// snapshot is a deep copy (a caller mutating it cannot alter the stored events).
func TestMemoryDiagnosticsObserverBoundsAndSnapshotIsolation(t *testing.T) {
	observer := newMemoryDiagnosticObserver(nil)
	for index := 0; index < memoryDiagnosticRingSize+5; index++ {
		observer.stage(MemoryDiagnosticEvent{
			Kind: MemoryDiagnosticEventOffer,
			At:   time.Unix(1700000000+int64(index), 0),
			Offer: &MemoryDiagnosticOffer{
				ObservationSequence: uint64(index + 1),
				Preconditions:       []MemoryDiagnosticCondition{{Name: "sample-known", Evaluated: true}},
			},
		})
	}
	snapshot := observer.Snapshot()
	require.Len(t, snapshot.Recent, memoryDiagnosticRingSize)
	require.Equal(t, uint64(memoryDiagnosticRingSize+5), snapshot.Events)
	require.Equal(t, uint64(memoryDiagnosticRingSize+5), snapshot.EventSequence)
	require.Equal(t, uint64(6), snapshot.Recent[0].Offer.ObservationSequence, "oldest kept event")
	require.Equal(t, uint64(memoryDiagnosticRingSize+5), snapshot.Recent[len(snapshot.Recent)-1].Offer.ObservationSequence)
	snapshot.Recent[0].Offer.ObservationSequence = 999
	snapshot.Recent[0].Offer.Preconditions[0].Name = "mutated"
	again := observer.Snapshot()
	require.Equal(t, uint64(6), again.Recent[0].Offer.ObservationSequence)
	require.Equal(t, "sample-known", again.Recent[0].Offer.Preconditions[0].Name)

	// Sink delivery happens only in flush, outside staging; an overflow is counted, not unbounded.
	var delivered atomic.Int32
	observer.SetSink(MemoryDiagnosticFunc(func(event MemoryDiagnosticEvent) { delivered.Add(1) }))
	for index := 0; index < memoryDiagnosticPendingSize+3; index++ {
		observer.stage(MemoryDiagnosticEvent{Kind: MemoryDiagnosticEventOffer, At: time.Unix(1800000000, 0)})
	}
	require.Zero(t, delivered.Load(), "stage must not call the sink under the producer's lock")
	observer.flush()
	require.EqualValues(t, memoryDiagnosticPendingSize, delivered.Load())
	require.EqualValues(t, 3, observer.Snapshot().DroppedPending)
}

// TestMemoryDiagnosticsServiceEnableIsDefaultOffAndAttachesToTimer checks the exported Service
// API and that a timer created by startTimer inherits the enabled observer.
func TestMemoryDiagnosticsServiceEnableIsDefaultOffAndAttachesToTimer(t *testing.T) {
	service := newNetworkExtensionLifecycleService(t, "oomkiller-diag-enable")
	require.Nil(t, service.MemoryDiagnostics(), "diagnostics must be default-off")
	observer := service.EnableMemoryDiagnostics(nil)
	require.NotNil(t, observer)
	require.Same(t, observer, service.MemoryDiagnostics())
	require.NoError(t, service.startTimer())
	t.Cleanup(func() { service.stopTimer() })
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	require.Same(t, observer, timer.diagnostics.Load())
}

// Compile-time assertion for the exported sink adapter the report integrator can rely on.
var _ MemoryDiagnosticSink = MemoryDiagnosticFunc(nil)

// TestMemoryDiagnosticsStalePollIsDroppedAndCannotBorrowNewSequence stalls the first poll after
// it has allocated its observationSeq but before it reads the sample. A second poll runs and is
// applied (higher sequence); when the first wakes up it is dropped by the existing sequence
// fence and stages no offer. The only offer carries the newer poll's own sequence.
func TestMemoryDiagnosticsStalePollIsDroppedAndCannotBorrowNewSequence(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	observer := newMemoryDiagnosticObserver(nil)
	timer.diagnostics.Store(observer)
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	var enteredOnce sync.Once
	timer.sampleFunc = func() memorySample {
		if calls.Add(1) == 1 {
			enteredOnce.Do(func() { close(entered) })
			<-release
		}
		return memorySample{usage: host.usage.Load()}
	}
	done := make(chan struct{})
	go func() {
		timer.poll()
		close(done)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first poll never reached its sample read")
	}
	host.pollStable()
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stale poll did not return")
	}
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	offers := diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventOffer)
	require.Len(t, offers, 1, "the dropped stale poll must not stage an offer")
	require.Equal(t, timer.observationSeq.Load(), offers[0].Offer.ObservationSequence)
	require.Equal(t, uint64(2), offers[0].Offer.ObservationSequence)
	require.Equal(t, offers[0].ObservationSequence, offers[0].Offer.ObservationSequence)
	require.Equal(t, "stop", offers[0].Offer.DecisionKind, "the stub sample has no candidates: a normal applied decision")
}

// TestMemoryDiagnosticsLateReceiptIsCarriedButNeverRetests uses the existing TUN receipt
// timeout fixture: the real engine receipt arrives at the injected clock after the pending
// deadline but BEFORE the next poll. The decision times out the old action without applying the
// receipt; the additive offer carries the late receipt fact once and has no Retest or credit.
func TestMemoryDiagnosticsLateReceiptIsCarriedButNeverRetests(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	observer := newMemoryDiagnosticObserver(nil)
	timer.diagnostics.Store(observer)
	control := newMemoryDirectorTUNTestControl()
	control.autoComplete = false
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return len(control.trimDirectives()) == 1 }, time.Second, time.Millisecond)
	directive := control.trimDirectives()[0]
	actionID := directive.TrimActionID
	host.advance(31 * time.Second)
	control.mu.Lock()
	control.results[actionID] = tun.TUNMemoryTrimReceipt{
		ActionID: actionID, DirectiveVersion: directive.Version, Executed: true,
		Reason: "late-trimmed", ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()
	waitMemoryDirectorTUNAwaitSettled(t, timer)
	host.poll()
	decision := timer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorOutcomeTimedOut, decision.Outcome)
	require.False(t, decision.ReceiptApplied)
	require.Len(t, decision.LateReceipts, 1)
	event := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventOffer)
	require.NotNil(t, event.Offer)
	require.Nil(t, event.Offer.Retest, "a late receipt must never be linked as a retest")
	require.False(t, event.Offer.ReceiptApplied)
	require.Len(t, event.Offer.LateReceipts, 1)
	late := event.Offer.LateReceipts[0]
	require.NotEmpty(t, decision.LateReceipts[0].ActionID)
	require.Equal(t, decision.LateReceipts[0].ActionID, late.ActionID)
	require.True(t, late.Executed)
	require.Equal(t, uint64(4096), late.ActualReleasedBytes)
	require.Zero(t, decision.CreditedBytes, "a late receipt never adds credit")
	timer.stop()
}

// TestMemoryDiagnosticsSameMillisecondActionsKeepDistinctSequenceAndRetest runs two real
// director actions with the synthetic clock NOT advancing between them (same millisecond / same
// instant). They still have distinct action identities, strictly increasing observation
// sequences, and each retest points at the action whose receipt produced it.
func TestMemoryDiagnosticsSameMillisecondActionsKeepDistinctSequenceAndRetest(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	reboundSetUsageMiB(host, 46)
	host.pollStable()
	host.waitDirectorExecuted(t)
	host.pollStable()
	host.waitDirectorExecuted(t)
	host.pollStable()
	var actionOffers []*MemoryDiagnosticOffer
	for _, event := range diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventOffer) {
		if event.Offer != nil && event.Offer.DecisionKind == "action" {
			actionOffers = append(actionOffers, event.Offer)
		}
	}
	require.GreaterOrEqual(t, len(actionOffers), 2)
	first, second := actionOffers[0], actionOffers[1]
	require.Equal(t, first.At, second.At, "both actions really share the frozen synthetic instant")
	require.NotEqual(t, first.ActionID, second.ActionID)
	require.NotEmpty(t, first.ActionID)
	require.NotEmpty(t, second.ActionID)
	require.Less(t, first.ObservationSequence, second.ObservationSequence)
	require.NotNil(t, second.Retest)
	require.Equal(t, first.ActionID, second.Retest.ActionID)
	require.Equal(t, second.ObservationSequence, second.Retest.ObservationSequence)
	require.Equal(t, first.Generation, second.Generation)
	require.NotZero(t, first.Generation)
}

// TestMemoryDiagnosticsReboundLatchAndRetestWatch checks both rebound sources:
//   - the crisis-rebound latch records the first valid post-completion worsening sample with the
//     completed observation-sequence fence and the time since completion;
//   - after a director receipt, the retest watch records the first later rise and a new maximum
//     against the exact receipt-poll observation sequence (never a stale sample).
func TestMemoryDiagnosticsReboundLatchAndRetestWatch(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	observer := newMemoryDiagnosticObserver(nil)
	timer.diagnostics.Store(observer)
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(time.Second)
	reboundSetUsageMiB(host, 41)
	host.pollStable()
	host.advance(time.Second)
	reboundSetUsageMiB(host, 46)
	host.pollStable()
	firstAction := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, firstAction.Kind)

	var latch *MemoryDiagnosticRebound
	for _, event := range diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound) {
		if event.Rebound != nil && event.Rebound.Source == "crisis-latch" {
			latch = event.Rebound
		}
	}
	require.NotNil(t, latch)
	require.Equal(t, "first-rise", latch.Event)
	require.Equal(t, uint64(46*1024*1024), latch.FootprintBytes)
	require.Equal(t, uint64(45*1024*1024), latch.BaseFootprintBytes)
	require.Greater(t, latch.ObservationSequence, latch.CompletedSequence,
		"the latch needs a sequence strictly above the completed-poll fence")
	require.Equal(t, int64(2*time.Second), latch.SinceCompletion,
		"45 -> 41 at +1s -> 46 at +1s: the latch fires one second after the 41 MiB post-reset sample")

	host.waitDirectorExecuted(t)
	host.pollStable()
	receipt := host.report(t).LastDecision
	require.True(t, receipt.ReceiptApplied)
	require.NotNil(t, receipt.Retest)
	secondActionID := receipt.ActionID
	require.NotEmpty(t, secondActionID)
	require.NotEqual(t, firstAction.ActionID, secondActionID)
	host.waitDirectorExecuted(t)
	host.pollStable()
	require.Equal(t, MemoryDirectorDecisionStop, host.report(t).LastDecision.Kind,
		"both DNS trim quanta are drained before the rebound sample")
	// A later sample above the retest base by at least the 512 KiB floor is the first rise.
	host.advance(time.Second)
	reboundSetUsageMiB(host, 47)
	host.pollStable()
	var firstRise *MemoryDiagnosticRebound
	for _, event := range diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound) {
		if event.Rebound != nil && event.Rebound.Source == "director-retest" && event.Rebound.Event == "first-rise" {
			firstRise = event.Rebound
		}
	}
	require.NotNil(t, firstRise)
	require.Equal(t, secondActionID, firstRise.ActionID,
		"the rebound watch belongs to the action whose receipt-retest started it")
	require.Equal(t, uint64(47*1024*1024), firstRise.FootprintBytes)
	require.Equal(t, uint64(46*1024*1024), firstRise.BaseFootprintBytes)
	require.Greater(t, firstRise.ObservationSequence, firstRise.BaseObservationSequence,
		"the rebound sample must be strictly newer than the retest observation")
	require.Equal(t, firstRise.ObservationSequence, firstRise.FirstReboundSequence)
	require.GreaterOrEqual(t, firstRise.MaxFootprintBytes, firstRise.FootprintBytes)
}
