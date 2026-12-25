package oomkiller

// r4 blocker-1: the Director receipt and the legacy layered record must be two views of the
// SAME executor result. The executor's finishLayeredReclaim is the only measurement and only
// low-yield decision; the ordinary wrapper copies its summary and original ActionID. These
// tests cover both edges of the floor, exactly at it, each one-sided missing measurement,
// no-layer execution, a crisis taking over mid-ladder, and a receipt arriving after deadline.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func lastOrdinaryReclaimRecord(t *testing.T, host *memoryDirectorHostFixture) reclaimActionRecord {
	t.Helper()
	snapshot := host.observer.snapshot(*host.clock)
	require.NotEmpty(t, snapshot.Recent)
	return snapshot.Recent[len(snapshot.Recent)-1]
}

func ordinaryRecordByActionID(snapshot reclaimSnapshot, actionID string) (reclaimActionRecord, bool) {
	for _, record := range snapshot.Recent {
		if record.ActionID == actionID {
			return record, true
		}
	}
	return reclaimActionRecord{}, false
}

func TestDirectorOrdinaryResultMatchesExecutorAtBenefitFloorBoundaries(t *testing.T) {
	before := uint64(41 * 1024 * 1024)
	floor := uint64(defaultIdleBenefitFloor)
	for _, test := range []struct {
		name       string
		gain       uint64
		wantLow    bool
		wantResult MemoryDirectorOutcome
	}{
		{name: "one-byte-below-floor", gain: floor - 1, wantLow: true, wantResult: MemoryDirectorOutcomeLowYield},
		{name: "exactly-floor", gain: floor, wantLow: true, wantResult: MemoryDirectorOutcomeLowYield},
		{name: "one-byte-above-floor", gain: floor + 1, wantLow: false, wantResult: MemoryDirectorOutcomeProgress},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			t.Cleanup(func() { timer.stop() })
			enterTriggeredAndWaitCrisis(t, host)
			after := before - test.gain
			timer.trimCaches = func(context.Context) int {
				// The executor's first read is the real baseline; all later per-layer reads
				// observe exactly this after value. The wrapper must not measure anything new.
				timer.readUsage = func() uint64 { return after }
				return 1
			}
			host.setUsage(41)
			host.pollStable()
			selected := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
			require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)

			waitForReclaimActions(t, timer, host.observer, host.clock, 2)
			record := lastOrdinaryReclaimRecord(t, host)
			require.Equal(t, selected.ActionID, record.ActionID, "legacy record and Director action must share identity")
			require.Equal(t, before, record.BeforeBytes)
			require.Equal(t, after, record.AfterBytes)
			require.Equal(t, test.gain, record.GainBytes)
			require.Equal(t, test.wantLow, record.LowYield, "executor's own low-yield decision")
			require.Equal(t, test.wantLow, !record.CooldownUntil.IsZero(),
				"executor sets the legacy cooldown exactly when its measured result is low-yield")
			timer.access.Lock()
			idleCooldownUntil := timer.idleCooldownUntil
			timer.access.Unlock()
			if test.wantLow {
				require.Equal(t, record.CooldownUntil, idleCooldownUntil)
			} else {
				require.False(t, idleCooldownUntil.Equal(record.CooldownUntil),
					"a measured above-floor result must not install the executor's low-yield cooldown")
			}

			host.pollStable()
			decision := host.report(t).LastDecision
			require.True(t, decision.ReceiptApplied, decision.Reason)
			require.Equal(t, test.wantResult, decision.Outcome)
			require.Zero(t, decision.CreditedBytes)
			require.Zero(t, timer.memoryDirector.CreditedBytes())
			require.Equal(t, !test.wantLow, decision.Receipt.ProgressObserved)
			require.False(t, decision.Receipt.FootprintUnmeasured)
			if decision.Retest != nil {
				require.Equal(t, selected.ActionID, decision.Retest.ActionID)
			}
		})
	}
}

func TestDirectorOrdinaryMissingFootprintSideIsUnmeasuredAndSpendsNoLowYield(t *testing.T) {
	for _, test := range []struct {
		name   string
		before bool // true: baseline read fails and after is real; false: baseline real, final read fails
	}{
		{name: "before-missing", before: true},
		{name: "after-missing", before: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			t.Cleanup(func() { timer.stop() })
			enterTriggeredAndWaitCrisis(t, host)
			if test.before {
				timer.readUsage = func() uint64 { return 0 }
			} else {
				timer.trimCaches = func(context.Context) int {
					timer.readUsage = func() uint64 { return 0 }
					return 1
				}
			}
			timer.access.Lock()
			idleCooldownBefore := timer.idleCooldownUntil
			timer.access.Unlock()
			host.setUsage(41)
			host.pollStable()
			selected := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
			require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)

			waitForReclaimActions(t, timer, host.observer, host.clock, 2)
			record := lastOrdinaryReclaimRecord(t, host)
			require.Equal(t, selected.ActionID, record.ActionID)
			require.Contains(t, record.Stage, "unmeasured")
			require.False(t, record.LowYield, "executor does not classify a missing side as low-yield")
			require.True(t, record.CooldownUntil.IsZero(), "executor must not start cooldown on unmeasured data")
			timer.access.Lock()
			require.Equal(t, idleCooldownBefore, timer.idleCooldownUntil,
				"executor must not move the legacy idle cooldown when the pair is unmeasured")
			timer.access.Unlock()

			host.pollStable()
			decision := host.report(t).LastDecision
			require.True(t, decision.ReceiptApplied, decision.Reason)
			require.Equal(t, MemoryDirectorOutcomeUnmeasured, decision.Outcome)
			require.False(t, decision.Receipt.ProgressObserved)
			require.True(t, decision.Receipt.FootprintUnmeasured)
			require.Zero(t, decision.CreditedBytes)
			require.Zero(t, timer.memoryDirector.CreditedBytes())

			timer.access.Lock()
			var ordinaryAttempt *memoryDirectorAttempt
			for index := range timer.memoryDirector.attempts {
				if timer.memoryDirector.attempts[index].CandidateID == memoryDirectorOrdinaryCandidateID {
					ordinaryAttempt = &timer.memoryDirector.attempts[index]
					break
				}
			}
			timer.access.Unlock()
			require.NotNil(t, ordinaryAttempt)
			require.Zero(t, ordinaryAttempt.LowYields, "unmeasured result must not spend a low-yield attempt")
			require.Zero(t, ordinaryAttempt.Failures, "unmeasured result is not a failure either")
			require.Equal(t, MemoryDirectorOutcomeUnmeasured, ordinaryAttempt.Outcome)
			require.False(t, ordinaryAttempt.Exhausted)
		})
	}
}

func TestDirectorOrdinaryNoLayerExecutionIsNotProgressOrOwnerCalled(t *testing.T) {
	const before = uint64(28 << 20)
	const gateReason = "below-armed-and-runtime-reclaimable-below-floor"
	for _, test := range []struct {
		name         string
		after        uint64
		missing      bool
		wantLowYield bool
		wantAfter    uint64
		wantGain     uint64
	}{
		{name: "natural-drop", after: 26 << 20, wantLowYield: false, wantAfter: 26 << 20, wantGain: 2 << 20},
		{name: "flat", after: 28 << 20, wantLowYield: true, wantAfter: 28 << 20, wantGain: 0},
		{name: "natural-rise", after: 29 << 20, wantLowYield: true, wantAfter: 29 << 20, wantGain: 0},
		{name: "missing-after", missing: true, wantLowYield: false, wantAfter: 0, wantGain: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			t.Cleanup(func() { timer.stop() })
			observer := newMemoryDiagnosticObserver(nil)
			timer.diagnostics.Store(observer)
			// No capability to run any layer, and the Normal-band runtime gate denies on
			// zero reclaimable bytes. During that admission check the process footprint can
			// change naturally (drop/flat/rise) or fail to read: none of it is reclaim progress.
			timer.trimCaches = nil
			timer.trimMemory = nil
			timer.trimIdlePools = nil
			timer.network = nil
			timer.runtimeReclaimable = func() uint64 {
				if test.missing {
					timer.readUsage = func() uint64 { return 0 }
				} else {
					host.setUsage(test.after >> 20)
				}
				return 0
			}
			var gcCalls atomic.Int64
			timer.freeOSMemory = func() { gcCalls.Add(1) }
			timer.access.Lock()
			timer.lastUsage = 29 << 20
			timer.lastConnections = int(host.conns.count.Load())
			timer.access.Unlock()
			host.setUsage(28)
			host.pollStable()
			selected := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
			require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)

			waitForReclaimActions(t, timer, host.observer, host.clock, 1)
			record := lastOrdinaryReclaimRecord(t, host)
			require.Equal(t, selected.ActionID, record.ActionID)
			if test.missing {
				require.Equal(t, "none (unmeasured)", record.Stage)
			} else {
				require.Equal(t, "none", record.Stage, "the executor records that no layer executed")
			}
			require.Equal(t, before, record.BeforeBytes, "process baseline is preserved")
			require.Equal(t, test.wantAfter, record.AfterBytes, "process outcome reading is preserved")
			require.Equal(t, test.wantGain, record.GainBytes)
			require.Equal(t, test.wantLowYield, record.LowYield)
			require.Equal(t, test.wantLowYield, !record.CooldownUntil.IsZero(),
				"legacy executor cooldown/record semantics are unchanged")
			require.Zero(t, gcCalls.Load(), "runtime GC must not run when its gate denied and no layer is available")
			require.Empty(t, host.recordedOrder(), "no layer callback ran for a none pass")

			diag := observer.Snapshot()
			gateEvent := lastDiagEventOfKind(t, diag, MemoryDiagnosticEventGCGate)
			require.NotNil(t, gateEvent.GCGate)
			require.False(t, gateEvent.GCGate.ShouldRun)
			require.Equal(t, gateReason, gateEvent.GCGate.Reason,
				"the real runtime admission rejection reason is preserved")

			host.pollStable()
			decision := host.report(t).LastDecision
			require.True(t, decision.ReceiptApplied, decision.Reason)
			require.Equal(t, MemoryDirectorOutcomeNoLayer, decision.Outcome)
			require.False(t, decision.Receipt.ProgressObserved)
			require.False(t, decision.Receipt.OwnerCalled, "no owner/GC boundary was reached in a none pass")
			require.True(t, decision.Receipt.NoLayerObserved)
			require.Equal(t, gateReason, decision.Receipt.NoLayerReason)
			require.Equal(t, test.missing, decision.Receipt.FootprintUnmeasured)
			require.Zero(t, decision.CreditedBytes)

			attempt := ordinaryAttemptRecord(t, timer)
			require.Zero(t, attempt.LowYields, "no-layer result must not spend a low-yield attempt")
			require.Zero(t, attempt.Failures, "no-layer result is not a failure")
			require.Equal(t, MemoryDirectorOutcomeNoLayer, attempt.Outcome)
			require.False(t, attempt.Exhausted)
			require.True(t, attempt.CooldownUntil.IsZero())
		})
	}
}

func ordinaryAttemptRecord(t *testing.T, timer *adaptiveTimer) memoryDirectorAttempt {
	t.Helper()
	timer.access.Lock()
	defer timer.access.Unlock()
	for index := range timer.memoryDirector.attempts {
		if timer.memoryDirector.attempts[index].CandidateID == memoryDirectorOrdinaryCandidateID {
			return timer.memoryDirector.attempts[index]
		}
	}
	t.Fatal("ordinary attempt not present")
	return memoryDirectorAttempt{}
}

// Natural process drop during a no-layer admission check must not clear an already accumulated
// low-yield backoff. Seed one real low-yield pass in Normal, wait for its cooldown to expire,
// then let another ordinary action be admitted, be denied every layer, and see the process
// naturally drop during the runtime gate. Outcome must be no-layer while LowYields and the
// attempt's old CooldownUntil stay byte-for-byte unchanged.
func TestDirectorOrdinaryNoLayerDropDoesNotClearPriorLowYieldBackoff(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	timer.access.Lock()
	timer.lastUsage = 29 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	host.setUsage(28)
	host.pollStable()
	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, first.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.pollStable()
	firstResult := host.report(t).LastDecision
	require.True(t, firstResult.ReceiptApplied, firstResult.Reason)
	require.Equal(t, MemoryDirectorOutcomeLowYield, firstResult.Outcome)
	beforeAttempt := ordinaryAttemptRecord(t, timer)
	require.Equal(t, 1, beforeAttempt.LowYields, "seed one real low-yield attempt")
	orderBeforeSecond := len(host.recordedOrder())
	require.Positive(t, orderBeforeSecond, "the first real pass executed layers")

	host.advance(31 * time.Second)
	timer.trimCaches = nil
	timer.trimMemory = nil
	timer.trimIdlePools = nil
	timer.network = nil
	var gcCalls atomic.Int64
	timer.freeOSMemory = func() { gcCalls.Add(1) }
	timer.runtimeReclaimable = func() uint64 {
		host.setUsage(26) // natural footprint drop during the admission check
		return 0
	}
	host.setUsage(27)
	host.pollStable()
	second := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, second.Kind, second.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, second.Action.Kind)
	require.NotEqual(t, first.ActionID, second.ActionID)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	record := lastOrdinaryReclaimRecord(t, host)
	require.Equal(t, second.ActionID, record.ActionID)
	require.Equal(t, "none", record.Stage)
	require.EqualValues(t, 1<<20, record.GainBytes, "the natural drop is preserved as an audit reading")
	require.False(t, record.LowYield)
	require.Zero(t, gcCalls.Load())
	require.Len(t, host.recordedOrder(), orderBeforeSecond,
		"the no-layer pass must not add any layer execution")

	host.pollStable()
	secondResult := host.report(t).LastDecision
	require.True(t, secondResult.ReceiptApplied, secondResult.Reason)
	require.Equal(t, MemoryDirectorOutcomeNoLayer, secondResult.Outcome)
	require.False(t, secondResult.Receipt.ProgressObserved)
	require.Equal(t, "below-armed-and-runtime-reclaimable-below-floor", secondResult.Receipt.NoLayerReason,
		"the admission rejection reason survives even with diagnostics off")
	afterAttempt := ordinaryAttemptRecord(t, timer)
	require.Equal(t, 1, afterAttempt.LowYields,
		"a natural no-layer drop must not clear the prior low-yield count")
	require.Equal(t, beforeAttempt.Failures, afterAttempt.Failures)
	require.Equal(t, beforeAttempt.CooldownUntil, afterAttempt.CooldownUntil,
		"the old attempt deadline is left exactly as is, neither extended nor cleared")
	require.False(t, afterAttempt.Exhausted)
	require.Equal(t, MemoryDirectorOutcomeNoLayer, afterAttempt.Outcome)
}

// A real crisis queued while the ordinary layered pass is inside its first layer takes over at
// the executor's existing boundary. The ordinary record and Director receipt must both carry
// the same ActionID, the same partial "cache (crisis pending)" stage and the same low-yield
// decision (the executor's result), without pools/GC being claimed by the ordinary pass.
func TestDirectorOrdinaryCrisisTakeoverUsesSamePartialExecutorResult(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)
	originalTrimCaches := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		trimmed := originalTrimCaches(ctx)
		// Leave Triggered, then re-enter with a fresh edge while the ordinary action still holds
		// releaseAccess. The poll's crisis path queues the higher-priority pass behind it.
		timer.trimCaches = originalTrimCaches
		host.setUsage(24)
		host.pollStable()
		host.setUsage(45)
		host.pollStable()
		return trimmed
	}
	host.setUsage(41)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)

	waitForReclaimActions(t, timer, host.observer, host.clock, 3)
	snapshot := host.observer.snapshot(*host.clock)
	record, ok := ordinaryRecordByActionID(snapshot, selected.ActionID)
	require.True(t, ok, "the partial ordinary record must keep the selected ActionID")
	require.Contains(t, record.Stage, "crisis pending")
	require.NotContains(t, record.Stage, "runtime")
	require.Equal(t, uint64(41*1024*1024), record.BeforeBytes)
	require.Equal(t, uint64(45*1024*1024), record.AfterBytes)
	require.Zero(t, record.GainBytes)
	require.True(t, record.LowYield)
	require.Equal(t, record.LowYield, !record.CooldownUntil.IsZero())

	host.pollStable()
	decision := host.report(t).LastDecision
	require.True(t, decision.ReceiptApplied, decision.Reason)
	require.Equal(t, MemoryDirectorOutcomeLowYield, decision.Outcome,
		"Director must use the executor's result for the partial crisis-interrupted segment")
	require.False(t, decision.Receipt.ProgressObserved)
	require.Equal(t, selected.ActionID, decision.Receipt.ActionID)
	require.Equal(t, selected.ActionID, record.ActionID)
	require.Zero(t, decision.CreditedBytes)
	require.Zero(t, timer.memoryDirector.CreditedBytes())
}

// A real receipt stamped at/after the pending deadline is a late execution fact: preserve it
// once with the same ActionID, but never apply it, credit it, or consume low-yield/retry state.
func TestDirectorOrdinaryLateReceiptIsFactOnlyAndKeepsActionIdentity(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()
	host.setUsage(41)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the ordinary action never reached the before-effect hook")
	}
	timer.access.Lock()
	deadline, hasDeadline := timer.memoryDirector.PendingDeadline()
	timer.access.Unlock()
	require.True(t, hasDeadline)

	host.advance(31 * time.Second)
	releaseNow()
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.NotEmpty(t, receipts)
	factBeforeApply := receipts[len(receipts)-1]
	require.Equal(t, selected.ActionID, factBeforeApply.ActionID)
	require.True(t, factBeforeApply.Executed)
	require.True(t, !factBeforeApply.ReceivedAt.Before(deadline),
		"the real completion was stamped at/after the pending deadline")

	host.pollStable()
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeTimedOut, decision.Outcome)
	require.False(t, decision.ReceiptApplied, "a late receipt cannot consume the timed-out pending action")
	require.Len(t, decision.LateReceipts, 1, "the execution fact is preserved once")
	fact := decision.LateReceipts[0]
	require.Equal(t, selected.ActionID, fact.ActionID)
	require.Equal(t, factBeforeApply.ReceivedAt, fact.ReceivedAt)
	require.True(t, fact.Executed)
	require.Zero(t, decision.CreditedBytes)
	require.Zero(t, timer.memoryDirector.CreditedBytes())
	require.NotEqual(t, MemoryDirectorOutcomeLowYield, decision.Outcome,
		"a late result must not spend a fresh low-yield attempt")

	record := lastOrdinaryReclaimRecord(t, host)
	require.Equal(t, selected.ActionID, record.ActionID,
		"the archived reclaim row still joins the selection by the original ActionID")
}

// The actual archive chain must join selection, the per-layer steps, the GC gate/run and the
// terminal receipt/retest under one ActionID. Before r4 the nested legacy request lost the
// original ID, so the reclaim and diagnostic rows were allocated a second identity.
func TestDirectorOrdinaryArchiveChainSharesOneActionID(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)
	observer := newMemoryDiagnosticObserver(nil)
	timer.diagnostics.Store(observer)
	// Let the executor reach cache -> pools -> runtime so the archive has per-layer steps and a
	// real forced GC. It reaches finishLayeredReclaim with the same measured low-yield result.
	timer.trimCaches = func(context.Context) int { return 0 }
	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	host.setUsage(41)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)

	record := lastOrdinaryReclaimRecord(t, host)
	require.Equal(t, selected.ActionID, record.ActionID)
	require.Equal(t, "runtime", record.Stage)
	require.Equal(t, "idle", record.GCTrigger)
	require.Equal(t, "forced", record.GCMode)
	require.True(t, record.LowYield)

	diag := observer.Snapshot()
	reclaimEvent := lastDiagEventOfKind(t, diag, MemoryDiagnosticEventReclaim)
	require.NotNil(t, reclaimEvent.Reclaim)
	require.Equal(t, selected.ActionID, reclaimEvent.ActionID)
	require.Equal(t, selected.ActionID, reclaimEvent.Reclaim.ActionID)
	require.Equal(t, "runtime", reclaimEvent.Reclaim.Stage)
	require.Equal(t, "idle", reclaimEvent.Reclaim.GCTrigger)
	require.Equal(t, "forced", reclaimEvent.Reclaim.GCMode)
	layersSeen := map[string]bool{}
	for _, step := range reclaimEvent.Reclaim.Steps {
		if step.Executed {
			layersSeen[step.Name] = true
		}
	}
	require.True(t, layersSeen[reclaimLayerCache])
	require.True(t, layersSeen[reclaimLayerPools])
	require.True(t, layersSeen[reclaimLayerRuntime])
	runs := diagEventsOfKind(diag, MemoryDiagnosticEventGCRun)
	require.NotEmpty(t, runs)
	gcMatched := false
	for _, event := range runs {
		if event.ActionID == selected.ActionID && event.GCRun != nil && event.GCRun.Executed {
			gcMatched = true
		}
	}
	require.True(t, gcMatched, "the actual forced-GC row must carry the selected ActionID")

	host.pollStable()
	decision := host.report(t).LastDecision
	require.True(t, decision.ReceiptApplied, decision.Reason)
	require.Equal(t, MemoryDirectorOutcomeLowYield, decision.Outcome)
	require.Equal(t, selected.ActionID, decision.Receipt.ActionID)
	require.NotNil(t, decision.Retest)
	require.Equal(t, selected.ActionID, decision.Retest.ActionID)
	require.Zero(t, decision.CreditedBytes)
}
