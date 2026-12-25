package oomkiller

import "fmt"

// runDirectorOrdinaryReclaim executes a Director-selected ordinary-layered-reclaim by reusing
// the existing legacy layered executor. It is called from runDirectorReclaim, which already
// holds releaseAccess, so runIdleReclaimLocked is the same body used by the legacy reclaimIdle
// path: no second worker, queue, manager or copy of the layer logic.
//
// The composite ladder has no owner-byte ledger. Its receipt therefore never supplies
// ActualReleasedBytes (creditedBytes stays untouched); it reports ProgressObserved only when
// the executor measured a footprint drop at or above the existing benefit floor. The ordinary
// poll's later Retest still carries the L4 delta for the next decision.
func (t *adaptiveTimer) runDirectorOrdinaryReclaim(request *reclaimRequest) {
	action := request.directorAction
	stillWanted := func() bool {
		t.access.Lock()
		defer t.access.Unlock()
		pending, hasPending := t.memoryDirector.PendingAction()
		return !t.reclaimStopped && hasPending &&
			pending.ActionID == action.ActionID && pending.Generation == action.Generation
	}
	if !stillWanted() {
		t.memoryDirectorNotExecuted(request, "ordinary layered action was revoked before the owner call")
		return
	}
	if t.memoryDirectorBeforeEffectHook != nil {
		// Test seam: park immediately before the reserved side effect so another poll/owner can
		// revoke the pending action or change state/generation.
		t.memoryDirectorBeforeEffectHook()
	}
	if !stillWanted() {
		t.access.Lock()
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:          t.clockNow(),
			Event:       "pre-effect-revoked",
			ActionID:    action.ActionID,
			CandidateID: action.CandidateID,
			Generation:  action.Generation,
			Outcome:     MemoryDirectorOutcomeCancelled,
			Reason:      "pending ordinary action or lifecycle/generation was revoked before the layered executor ran",
		})
		t.access.Unlock()
		return
	}

	t.access.Lock()
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:             t.clockNow(),
		Event:          "started",
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Reason:         action.Reason,
		RequestedBytes: action.EstimateBytes,
		TargetBytes:    action.TargetBytes,
		BudgetVersion:  action.BudgetVersion,
	})
	t.access.Unlock()

	before := t.readFootprint()
	t.runIdleReclaimLocked(&reclaimRequest{
		kind:        reclaimIdle,
		sample:      request.sample,
		connections: request.connections,
	})
	after := t.readFootprint()
	progress := droppedBytes(before, after) >= defaultIdleBenefitFloor

	now := t.clockNow()
	receipt := MemoryDirectorReceipt{
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		Executed:    true,
		// The composite executor really called the legacy layer owners (or refused/skipped a
		// layer through their existing guards). It is therefore owner-called for the crisis
		// rebound latch, even though it has no per-owner byte ledger to credit.
		OwnerCalled:      true,
		RequestedBytes:   action.EstimateBytes,
		ProgressObserved: progress,
		WaitKind:         MemoryDirectorWaitNone,
		ReceivedAt:       now,
	}
	outcome := MemoryDirectorOutcomeLowYield
	if progress {
		outcome = MemoryDirectorOutcomeProgress
	}
	t.access.Lock()
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, receipt)
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:                  now,
		Event:               "completed",
		ActionID:            action.ActionID,
		CandidateID:         action.CandidateID,
		Generation:          action.Generation,
		Outcome:             outcome,
		Reason:              fmt.Sprintf("ordinary layered executor completed: footprint=%d->%d gain=%d bytes; owner-byte credit unavailable (creditedBytes untouched)", before.bytes, after.bytes, droppedBytes(before, after)),
		RequestedBytes:      action.EstimateBytes,
		TargetBytes:         action.TargetBytes,
		ActualReleasedBytes: 0,
		BudgetVersion:       action.BudgetVersion,
	})
	if t.timer != nil {
		t.timer.Reset(t.minInterval)
	}
	t.access.Unlock()
}
