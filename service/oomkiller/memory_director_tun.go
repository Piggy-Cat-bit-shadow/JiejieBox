package oomkiller

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
)

const (
	memoryDirectorTUNCandidateID = "tun-idle-memory"
	memoryDirectorTUNOwner       = "tun"
	memoryDirectorTUNConfidence  = uint8(70)
	// Expensive relative to an in-memory DNS cache trim, far cheaper than retiring a live flow.
	memoryDirectorTUNCostRank = 30
	// A snapshotted estimate may not claim more than the owner's own logical capacity. The
	// goSlabSize is the pinned control contract's 32 KiB logical slab unit; we deliberately do
	// not add unknown flow-map bucket bytes or any resident-page estimate.
	memoryDirectorTUNSlabBytes = int64(32 << 10)
)

var memoryDirectorTUNPermitSequence atomic.Uint64

// memoryDirectorTUNReclaimableBytes is the full logical-capacity estimate used by the existing
// Critical path: reusable read-pool slots, handed read-buffer capacity, and cached slabs. It is
// not RSS. The handed bytes are the pinned owner's "handed to the engine" gauge; between bursts
// the owner releases them at its engine safe point, but the snapshot is taken from the poll
// goroutine and can also observe them during a burst. Armed is therefore more conservative below
// (idle-only estimate) and never carries a Critical freeze.
func memoryDirectorTUNReclaimableBytes(snapshot adapter.TUNMemoryObservation) uint64 {
	if !snapshot.Available || !snapshot.Snapshot.Running {
		return 0
	}
	s := snapshot.Snapshot
	var bytes int64
	bytes += max(int64(0), s.ReadSlotBytes)
	bytes += max(int64(0), s.HandedReadBytes)
	if s.SlabsCached > 0 {
		bytes += s.SlabsCached * memoryDirectorTUNSlabBytes
	}
	return uint64(max(int64(0), bytes))
}

// memoryDirectorTUNArmedReclaimableBytes is the Armed-band offer estimate: explicitly idle
// capacity only — the reusable read-slot pool and cached (unused) slabs. HandedReadBytes is
// deliberately excluded: the pinned owner defines it as buffers still handed to the engine, so
// an Armed candidate must not count that as idle capacity. The owner's existing safe-point trim
// still applies (it flushes/completes current work before releasing read buffers; it never
// retires a flow or drops a live packet). Physical pages remain unknown either way.
func memoryDirectorTUNArmedReclaimableBytes(snapshot adapter.TUNMemoryObservation) uint64 {
	if !snapshot.Available || !snapshot.Snapshot.Running {
		return 0
	}
	s := snapshot.Snapshot
	bytes := max(int64(0), s.ReadSlotBytes)
	if s.SlabsCached > 0 {
		bytes += s.SlabsCached * memoryDirectorTUNSlabBytes
	}
	return uint64(max(int64(0), bytes))
}

func memoryDirectorTUNReclaimableBytesAtLevel(snapshot adapter.TUNMemoryObservation, level resourceguard.Level) uint64 {
	if level >= resourceguard.LevelCritical {
		return memoryDirectorTUNReclaimableBytes(snapshot)
	}
	return memoryDirectorTUNArmedReclaimableBytes(snapshot)
}

// memoryDirectorTUNCandidate derives the only TUN offer from the real owner observation. It is
// offered only when the owner says Available and its permitted-level idle capacity is positive.
// Flow map rebuilds are opportunistic in the owner receipt, not counted here because bucket
// bytes are not portable; mapped virtual pages and resident pages are never part of EstimateBytes.
func memoryDirectorTUNCandidate(observation adapter.TUNMemoryObservation, generation uint64) (MemoryDirectorCandidate, bool) {
	return memoryDirectorTUNCandidateAtLevel(observation, generation, resourceguard.LevelCritical)
}

func memoryDirectorTUNCandidateAtLevel(observation adapter.TUNMemoryObservation, generation uint64, level resourceguard.Level) (MemoryDirectorCandidate, bool) {
	estimate := memoryDirectorTUNReclaimableBytesAtLevel(observation, level)
	if estimate == 0 {
		return MemoryDirectorCandidate{}, false
	}
	return MemoryDirectorCandidate{
		ID:            memoryDirectorTUNCandidateID,
		Kind:          MemoryDirectorKindTUNPoolTrim,
		Owner:         memoryDirectorTUNOwner,
		Generation:    generation,
		EstimateBytes: estimate,
		TargetBytes:   0,
		Confidence:    memoryDirectorTUNConfidence,
		CostRank:      memoryDirectorTUNCostRank,
		SharedGroup:   memoryDirectorTUNCandidateID,
		Available:     true,
		LastResult:    fmt.Sprintf("readSlotBytes=%d handedBytes=%d cachedSlabs=%d", observation.Snapshot.ReadSlotBytes, observation.Snapshot.HandedReadBytes, observation.Snapshot.SlabsCached),
	}, true
}

func memoryDirectorIsTUNTrim(action MemoryDirectorAction) bool {
	return action.Kind == MemoryDirectorKindTUNPoolTrim && action.CandidateID == memoryDirectorTUNCandidateID
}

// memoryDirectorRefreshTUNPermitLocked mirrors the flow permit rule: a pending TUN action owns
// exactly one permit. Losing the pending action (receipt consumed, generation change, timeout,
// level drop) marks the previously published permit dirty-invalid. Poll publishes/revokes the
// lock-free owner atomic BEFORE releasing t.access; only the trim claim/owner call is outside.
// Grant/revoke/re-grant each get a new global PermissionVersion.
func (t *adaptiveTimer) memoryDirectorRefreshTUNPermitLocked(observation adapter.TUNMemoryObservation) {
	if t.reclaimStopped {
		return
	}
	if t.memoryDirectorTUNPublishPermit == nil && t.memoryDirectorTUNRevokePermit == nil && t.memoryDirectorTUNTrimPermit == nil {
		return
	}
	level := guardLevelForPressure(t.pressureAuthorizationStateLocked().memoryPressure())
	wants := false
	if pending, ok := t.memoryDirector.PendingAction(); ok &&
		memoryDirectorIsTUNTrim(MemoryDirectorAction{Kind: pending.Kind, CandidateID: pending.CandidateID}) &&
		pending.Generation == t.currentMemoryDirectorDNSGeneration() &&
		observation.Available && t.memoryDirectorHaveTUNGeneration && observation.Generation == t.memoryDirectorTUNGeneration &&
		MemoryDirectorKindPermitted(level, MemoryDirectorKindTUNPoolTrim) {
		wants = true
	}
	if !wants {
		if t.memoryDirectorTUNPermitValid {
			if t.memoryDirectorTUNCancelPermit != nil {
				// The planner may have timed out (or revoked/downgraded) the pending action
				// while its executor is still sleeping on the owner receipt. Wake that exact
				// receipt wait after the lock is released; never send this handoff under t.access.
				t.memoryDirectorTUNCancelPending = t.memoryDirectorTUNPermit
				t.memoryDirectorTUNCancelPendingValid = true
			}
			t.memoryDirectorTUNPermitValid = false
			t.memoryDirectorTUNPermitDirty = true
		}
		return
	}
	if t.memoryDirectorInstanceID == 0 {
		t.memoryDirectorInstanceID = memoryDirectorInstanceSequence.Add(1)
	}
	next := adapter.TUNMemoryExecutionPermit{
		Instance:         t.memoryDirectorInstanceID,
		Level:            uint8(level),
		AuthorityVersion: uint64(t.memoryDirectorBudgetVersion),
		Generation:       observation.Generation,
	}
	if t.memoryDirectorTUNPermitValid {
		current := t.memoryDirectorTUNPermit
		if current.Instance == next.Instance && current.Level == next.Level &&
			current.AuthorityVersion == next.AuthorityVersion && current.Generation == next.Generation {
			return
		}
	}
	next.PermissionVersion = memoryDirectorTUNPermitSequence.Add(1)
	t.memoryDirectorTUNPermit = next
	t.memoryDirectorTUNPermitValid = true
	t.memoryDirectorTUNPermitDirty = true
}

const memoryDirectorTUNCancelHandoffWait = time.Second

// memoryDirectorTUNStopReceiptGrace lets an already-claimed TUN trim deliver its real terminal
// receipt to stop before cancellation wakes a truly silent waiter. It is a grace, not an
// execution deadline: expiry is recorded as cancelled/not-executed and keeps owner exclusivity.
const memoryDirectorTUNStopReceiptGrace = 500 * time.Millisecond

// memoryDirectorTUNInlineReceiptWait gives an immediately completing owner call the existing
// synchronous result path. A call still waiting after this short handoff is detached from the
// single executor; its completion is delivered by finishMemoryDirectorTUNTrim.
const memoryDirectorTUNInlineReceiptWait = 5 * time.Millisecond

// deliverMemoryDirectorTUNCancel runs after the poll/stop has released t.access. The owner wake
// is non-destructive (no engine rollback); we also wait, with a strict bound, for the executor's
// current iteration to clear inFlightReclaim so a timeout poll cannot return with the single
// executor still occupied. Request cancellation itself remains the owner's job to bound.
func (t *adaptiveTimer) deliverMemoryDirectorTUNCancel() {
	t.access.Lock()
	if !t.memoryDirectorTUNCancelPendingValid || t.memoryDirectorTUNCancelPermit == nil {
		t.memoryDirectorTUNCancelPendingValid = false
		t.access.Unlock()
		return
	}
	cancel := t.memoryDirectorTUNCancelPermit
	permit := t.memoryDirectorTUNCancelPending
	done := t.memoryDirectorTUNAwaitDone
	t.memoryDirectorTUNCancelPendingValid = false
	t.memoryDirectorTUNCancelPending = adapter.TUNMemoryExecutionPermit{}
	t.access.Unlock()
	if !cancel(permit.PermissionVersion, permit) || done == nil {
		return
	}
	timer := time.NewTimer(memoryDirectorTUNCancelHandoffWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

func memoryDirectorTUNReceipt(action MemoryDirectorAction, permit adapter.TUNMemoryExecutionPermit, result adapter.TUNMemoryTrimResult) (MemoryDirectorReceipt, bool) {
	fresh := result.Generation == permit.Generation && result.PermissionVersion == permit.PermissionVersion &&
		result.Receipt.ActionID == permit.PermissionVersion
	receipt := MemoryDirectorReceipt{
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		// The owner was really called even when its result is stale for this permit/action.
		// OwnerCalled consumes the crisis-rebound latch once; freshness still decides whether
		// the planner may credit this receipt (fresh=false keeps the mismatched generation).
		OwnerCalled:    true,
		RequestedBytes: action.EstimateBytes,
		WaitKind:       MemoryDirectorWaitNone,
	}
	if !fresh {
		receipt.Generation = ^action.Generation
		return receipt, false
	}
	if result.Receipt.Executed {
		receipt.Executed = true
		if result.Receipt.ReleasedLogicalBytes > 0 {
			receipt.ActualReleasedBytes = uint64(result.Receipt.ReleasedLogicalBytes)
		}
	}
	detailed := result.Receipt
	receipt.TUNReceipt = &detailed
	// An executed trim that only changed the logical read-batch limit or rebuilt the flow map
	// has zero byte credit. The receipt remains truthful (Executed=true, zero actual bytes) and
	// the planner decides low-yield/continuation from that actual amount, not from this estimate.
	return receipt, true
}

// memoryDirectorReceiptOnTimeLocked answers whether a stamped receipt reached the scheduler
// before its matching pending action's receipt deadline. A receipt for an already-timed-out or
// unrelated action cannot earn timer-level cooldown credit. Zero ReceivedAt preserves older
// manual/legacy receipts, for which the planner keeps its historical ordering.
func (t *adaptiveTimer) memoryDirectorReceiptOnTimeLocked(receipt MemoryDirectorReceipt) bool {
	if receipt.ReceivedAt.IsZero() {
		return true
	}
	pending, ok := t.memoryDirector.PendingAction()
	if !ok || !sameMemoryDirectorAction(receiptToAction(receipt), pending) {
		return false
	}
	deadline, ok := t.memoryDirector.PendingDeadline()
	return ok && receipt.ReceivedAt.Before(deadline)
}

// runDirectorTUNTrim starts on the existing single reclaim executor goroutine under releaseAccess.
// It validates and dispatches the owner call outside t.access; the permit validation and engine
// safe-boundary claim remain the owner boundary. An immediate receipt completes inline, while
// an unexpired receipt wait is detached from the executor and completed by callback. That keeps
// urgent crisis/pressure work able to use the same executor without releasing TUN exclusivity.
func (t *adaptiveTimer) runDirectorTUNTrim(request *reclaimRequest) {
	action := request.directorAction
	t.access.Lock()
	stopped := t.reclaimStopped
	state := t.pressureAuthorizationStateLocked()
	beforeEffectHook := t.memoryDirectorBeforeEffectHook
	t.access.Unlock()
	if stopped {
		return
	}
	if !memoryDirectorStatePermits(state, MemoryDirectorKindTUNPoolTrim) {
		t.memoryDirectorNotExecuted(request, "pressure state no longer permits the TUN trim")
		return
	}
	if t.memoryDirectorTUNTrimPermit == nil || !request.directorTUNPermitValid {
		t.memoryDirectorNotExecuted(request, "no authorized TUN trim capability/permit is wired")
		return
	}
	permit := request.directorTUNPermit
	// The queued request carries the permit that was published when the action was selected.
	// If pressure changed Triggered->Armed while it was parked, the Armed poll re-grants a new
	// permission version with Level=Armed; this old Critical permit must never reach the owner
	// in the Armed band (the owner's snapshot freeze is derived from permit.Level). Refuse here
	// before the owner call so no Critical FreezeReadGrowth can be carried into Armed.
	if permit.Level != uint8(guardLevelForPressure(state.memoryPressure())) {
		t.memoryDirectorNotExecuted(request, "TUN permit pressure level does not match the current authority")
		return
	}

	t.access.Lock()
	pending, hasPending := t.memoryDirector.PendingAction()
	stillWanted := !t.reclaimStopped && memoryDirectorStatePermits(t.pressureAuthorizationStateLocked(), MemoryDirectorKindTUNPoolTrim) && hasPending &&
		permit.Level == uint8(guardLevelForPressure(t.pressureAuthorizationStateLocked().memoryPressure())) &&
		pending.ActionID == action.ActionID && pending.Generation == action.Generation
	if stillWanted {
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
	}
	t.access.Unlock()
	if !stillWanted {
		return
	}
	if beforeEffectHook != nil {
		beforeEffectHook()
	}
	// The hook is a test seam for the authority race: lower pressure, revoke/replace the
	// published permit, or replace the TUN owner before the owner call. The owner's own lock is
	// still the final boundary; this scheduler check cannot replace it.
	t.access.Lock()
	pending, hasPending = t.memoryDirector.PendingAction()
	stillWanted = !t.reclaimStopped && memoryDirectorStatePermits(t.pressureAuthorizationStateLocked(), MemoryDirectorKindTUNPoolTrim) && hasPending &&
		permit.Level == uint8(guardLevelForPressure(t.pressureAuthorizationStateLocked().memoryPressure())) &&
		pending.ActionID == action.ActionID && pending.Generation == action.Generation
	if !stillWanted {
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:          t.clockNow(),
			Event:       "pre-effect-revoked",
			ActionID:    action.ActionID,
			CandidateID: action.CandidateID,
			Generation:  action.Generation,
			Outcome:     MemoryDirectorOutcomeCancelled,
			Reason:      "pending TUN action or pressure state was revoked before the owner call",
		})
	}
	t.access.Unlock()
	if !stillWanted {
		return
	}
	if request.directorTUNPermitReady != nil {
		// poll publishes/revokes the grant atomically before releasing t.access, then closes
		// this readiness channel. Waiting here preserves the action-selected ordering without
		// holding t.access across the actual owner trim.
		<-request.directorTUNPermitReady
	}

	// Two-phase owner wait: the single reclaim executor only dispatches the accepted owner
	// call. An engine that completes immediately stays on the low-latency inline path; a real
	// receipt wait is detached so a later crisis/pressure request can use the same executor.
	// The planner pending action and the owner's outstanding record both remain until a real
	// terminal receipt or the scheduler timeout/cancel resolves this call.
	resultChannel := make(chan adapter.TUNMemoryTrimResult, 1)
	callDone := make(chan struct{})
	t.access.Lock()
	if t.reclaimStopped {
		t.access.Unlock()
		t.memoryDirectorNotExecuted(request, "timer stopped before TUN trim dispatch")
		return
	}
	if t.memoryDirectorTUNAwaitDone != nil {
		t.access.Unlock()
		t.memoryDirectorNotExecuted(request, "previous TUN trim receipt wait is still active")
		return
	}
	trimPermit := t.memoryDirectorTUNTrimPermit
	t.memoryDirectorTUNAwaitDone = callDone
	// This is a separate async completion token in addition to the executor iteration's token.
	// It is added before any goroutine starts and while the executor token is still active, so
	// stop()'s WaitGroup cannot miss it or race a Wait with a zero counter.
	t.pressureCallbacks.Add(1)
	t.access.Unlock()
	go func() {
		resultChannel <- trimPermit(permit.PermissionVersion, permit)
	}()

	inline := time.NewTimer(memoryDirectorTUNInlineReceiptWait)
	select {
	case result := <-resultChannel:
		inline.Stop()
		t.finishMemoryDirectorTUNTrim(action, permit, result, callDone)
	case <-inline.C:
		go func() {
			t.finishMemoryDirectorTUNTrim(action, permit, <-resultChannel, callDone)
		}()
	}
}

// finishMemoryDirectorTUNTrim is the completion callback for either the inline fast path or a
// detached owner wait. Only a receipt naming this exact permit is eligible for Director credit;
// late/cancelled evidence is still appended truthfully and the planner decides whether to ignore
// it. Clearing AwaitDone and closing callDone happen under t.access before the async token Done.
func (t *adaptiveTimer) finishMemoryDirectorTUNTrim(action MemoryDirectorAction, permit adapter.TUNMemoryExecutionPermit, result adapter.TUNMemoryTrimResult, callDone chan struct{}) {
	receipt, fresh := memoryDirectorTUNReceipt(action, permit, result)

	t.access.Lock()
	// Stamp while holding the same boundary lock as the poll that may timeout this action, so
	// arrival order and deadline arbitration cannot depend on which goroutine won the lock.
	now := t.clockNow()
	receipt.ReceivedAt = now
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, receipt)
	outcome := MemoryDirectorOutcomeNotExecuted
	if fresh && receipt.Executed {
		if permit.Level >= uint8(resourceguard.LevelCritical) {
			// The successful Critical trim carried FreezeReadGrowth in the same engine
			// directive. Record that the exit-time release is owed even though the lazy
			// observation precheck may skip this owner on the pressure-exit poll.
			t.memoryDirectorTUNFreezeOwed = true
			t.memoryDirectorTUNFreezeSerial++
		}
		switch {
		case receipt.ActualReleasedBytes > 0:
			outcome = MemoryDirectorOutcomePartial
		default:
			outcome = MemoryDirectorOutcomeLowYield
		}
	}
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:          now,
		Event:       "completed",
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		Outcome:     outcome,
		Reason: fmt.Sprintf("TUN trim owner executed=%t reason=%s actionID=%d releasedLogicalBytes=%d pagesKnown=false",
			result.Receipt.Executed, result.Receipt.Reason, result.Receipt.ActionID, receipt.ActualReleasedBytes),
		RequestedBytes:      action.EstimateBytes,
		TargetBytes:         action.TargetBytes,
		ActualReleasedBytes: receipt.ActualReleasedBytes,
		BudgetVersion:       action.BudgetVersion,
		TUNReceipt:          receipt.TUNReceipt,
	})
	if fresh && receipt.Executed && receipt.ActualReleasedBytes > 0 && t.memoryDirectorReceiptOnTimeLocked(receipt) {
		until := now.Add(t.idleReclaimCooldown())
		if until.After(t.memoryDirectorIdleCooldown) {
			t.memoryDirectorIdleCooldown = until
		}
	}
	if t.timer != nil && !t.reclaimStopped {
		// Same event-driven path as the other completion receipts: an in-flight poll started
		// before this completion must not consume its cadence reset or replace its minInterval
		// wake with the old regular deadline.
		t.resetPollAfterEvent()
	}
	if t.memoryDirectorTUNAwaitDone == callDone {
		t.memoryDirectorTUNAwaitDone = nil
		close(callDone)
	}
	t.access.Unlock()
	t.pressureCallbacks.Done()
}
