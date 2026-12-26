package oomkiller

import "fmt"

// runDirectorOrdinaryReclaim executes a Director-selected ordinary-layered-reclaim by reusing
// the existing legacy layered executor. It is called from runDirectorReclaim, which already
// holds releaseAccess, so runIdleReclaimLocked is the same body used by the legacy reclaimIdle
// path: no second worker, queue, manager or copy of the layer logic.
//
// The composite ladder has no owner-byte ledger. Its receipt therefore never supplies
// ActualReleasedBytes (creditedBytes stays untouched); it copies the executor's ONE
// finishLayeredReclaim summary: measured/lowYield/cooldown/before-after/stage/actionID. Progress
// Observed means measured && !LowYield under that executor's rule; unmeasured is a separate
// no-penalty outcome. The ordinary poll's later Retest still carries the L4 delta.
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

	// The executor's finishLayeredReclaim records the only before/after pair and the only
	// low-yield decision. Capture THAT summary (and give the nested legacy request the original
	// Director ActionID) instead of measuring a second footprint pair around this call.
	result := layeredReclaimResult{ActionID: action.ActionID}
	previousSink := t.layeredResultSink
	t.layeredResultSink = &result
	func() {
		defer func() { t.layeredResultSink = previousSink }()
		t.runIdleReclaimLocked(&reclaimRequest{
			kind:           reclaimIdle,
			sample:         request.sample,
			connections:    request.connections,
			directorAction: action,
		})
	}()
	if !result.Recorded {
		// Legacy early-return paths that never call finishLayeredReclaim did not produce an
		// outcome or a record. Do not invent low-yield/progress evidence for them.
		t.memoryDirectorNotExecuted(request, "ordinary layered executor returned without a recorded action")
		return
	}
	if result.ActionID != action.ActionID {
		t.memoryDirectorNotExecuted(request, "ordinary layered executor record did not carry the selected action ID")
		return
	}

	now := result.At
	if now.IsZero() {
		now = t.clockNow()
	}
	receipt := MemoryDirectorReceipt{
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		Executed:    true,
		// OwnerCalled is true only when the shared summary shows at least one layer actually
		// executed (an owner/GC boundary reached). A measured "none" pass does not consume the
		// crisis rebound latch; no-layer is not reported as progress.
		OwnerCalled:    result.LayerRan,
		RequestedBytes: action.EstimateBytes,
		// Progress requires an actual executed layer AND the executor's measured non-low-yield
		// result. A natural process drop during a no-layer admission check is not progress.
		ProgressObserved:    result.LayerRan && result.Measured && !result.LowYield,
		FootprintUnmeasured: !result.Measured,
		NoLayerObserved:     !result.LayerRan,
		NoLayerReason:       result.NoLayerReason,
		WaitKind:            MemoryDirectorWaitNone,
		ReceivedAt:          now,
	}
	outcome := MemoryDirectorOutcomeLowYield
	switch {
	case !result.LayerRan:
		outcome = MemoryDirectorOutcomeNoLayer
	case !result.Measured:
		outcome = MemoryDirectorOutcomeUnmeasured
	case !result.LowYield:
		outcome = MemoryDirectorOutcomeProgress
	}
	t.access.Lock()
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, receipt)
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:          now,
		Event:       "completed",
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		Outcome:     outcome,
		Reason: fmt.Sprintf("ordinary layered executor completed: actionID=%s stage=%s measured=%t lowYield=%t footprint=%d->%d gain=%d bytes layerRan=%t gc=%t noLayerReason=%s; owner-byte credit unavailable (creditedBytes untouched)",
			result.ActionID, result.Stage, result.Measured, result.LowYield, result.BeforeBytes, result.AfterBytes, result.GainBytes, result.LayerRan, result.GCRan, result.NoLayerReason),
		RequestedBytes:      action.EstimateBytes,
		TargetBytes:         action.TargetBytes,
		ActualReleasedBytes: 0,
		BudgetVersion:       action.BudgetVersion,
	})
	if t.timer != nil && !t.reclaimStopped {
		// Same event-driven path as the other completion receipts: an in-flight poll started
		// before this completion must not consume its cadence reset or replace its minInterval
		// wake with the old regular deadline.
		t.resetPollAfterEvent()
	}
	t.access.Unlock()
}
