package oomkiller

import (
	"fmt"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

// The owner's FlowRetireReceipt closes the scheduler half of the active-flow permit path when the
// owner returns: it names the copy-owner batch and the disposal completion channel that must both
// reach their terminal point before the scheduler can call the return settled. The initial planner
// receipt cannot know that yet (CopyOwners may still be running, DisposalDone may close later), so
// this ledger tracks those two real handles independently of the receipt ledger and of the
// planner's generic 2 s settle window.
//
// A pending return is a gate on offering the next candidate: the existing settle window can
// expire while a copy owner is still unwinding (or while the owner is stuck); the director must
// then report that wait and stay off new flow actions until BOTH handles complete or the explicit
// deadline below timestamps a timeout. A late completion after the timeout is recorded as late
// evidence for the old action/instance; it never turns the timeout into a success, and it is never
// credited to a new action or a new timer instance.
const (
	memoryDirectorFlowReturnHistorySize = 32
	memoryDirectorFlowReturnTimeout     = memoryDirectorDefaultActionTimeout // the planner's existing 30 s action timeout, now also the explicit return deadline
	// The completion watcher starts with the fast 2 ms cadence so a normally returning copy-owner
	// batch/disposal channel is still noticed within milliseconds. When a tick observes no progress
	// it doubles the interval (2,4,8,...,100 ms), capped at 100 ms, instead of polling at 500 Hz for
	// the whole 2 minute wall limit. A real CopyOwners/DisposalDone transition resets the fast
	// cadence so the remaining handle is observed promptly; the 100 ms cap bounds both timeout
	// detection (30 s) and post-timeout late capture latency. Timer polls refresh the ledger
	// directly and remain the exact 30 s timeout boundary.
	memoryDirectorFlowReturnWatchInitialInterval = 2 * time.Millisecond
	memoryDirectorFlowReturnWatchMaxInterval     = 100 * time.Millisecond
	memoryDirectorFlowReturnWatchBackoffFactor   = 2
	memoryDirectorFlowReturnWatchWallLimit       = 2 * time.Minute
)

// MemoryDirectorSignalFlowReturn is the wake-up/wait reason for a retired flow whose copy owners
// or disposal handle have not completed yet. It is additive to the planner's existing signal
// vocabulary; it is set only by the wiring timer's wait projection.
const MemoryDirectorSignalFlowReturn MemoryDirectorSignal = "flow-return"

const (
	memoryDirectorFlowReturnStateReleasePending = "release-pending"
	memoryDirectorFlowReturnStateCompleted      = "completed"
	memoryDirectorFlowReturnStateTimedOut       = "timed-out"

	memoryDirectorFlowRetestStateAwaiting = "awaiting-valid-sample"
	memoryDirectorFlowRetestStateLinked   = "linked"
)

// MemoryDirectorFlowNextDecision is the compact link from a flow return's terminal observation
// to the decision that followed it. It is deliberately a copy, not the full decision row: the
// full row remains in memoryDirectorReport.Decisions for callers that need all fields.
type MemoryDirectorFlowNextDecision struct {
	Sequence       uint64                `json:"sequence"`
	Kind           string                `json:"kind"`
	Reason         string                `json:"reason,omitempty"`
	ActionID       string                `json:"actionId,omitempty"`
	Outcome        MemoryDirectorOutcome `json:"outcome,omitempty"`
	ReceiptApplied bool                  `json:"receiptApplied,omitempty"`
}

// memoryDirectorMissingReceipt is one explicit gap in a reported action chain. It is additive
// evidence: a reader that needs to distinguish "not started" from "started but no owner receipt"
// or "owner returned but copy/disposal return is missing" can read Missing directly.
type memoryDirectorMissingReceipt struct {
	ActionID    string   `json:"actionId"`
	CandidateID string   `json:"candidateId,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	State       string   `json:"state"`
	Missing     []string `json:"missing"`
	Reason      string   `json:"reason,omitempty"`
}

// memoryDirectorFlowReturn is one owner-accepted active-flow retirement and the real completion
// state of its returned copy-owner batch + disposal channel. All fields except the two handles are
// guarded by adaptiveTimer.access and copied under that lock into memoryDirectorReport.
type memoryDirectorFlowReturn struct {
	ActionID            string               `json:"actionId"`
	CandidateID         string               `json:"candidateId,omitempty"`
	InstanceID          uint64               `json:"instanceId,omitempty"`
	LifecycleGeneration uint64               `json:"lifecycleGeneration,omitempty"`
	Source              MemoryDirectorSource `json:"source,omitempty"`
	Generation          uint64               `json:"generation,omitempty"`
	TargetOwnerID       uint64               `json:"targetOwnerId,omitempty"`
	TargetFlowID        uint64               `json:"targetFlowId,omitempty"`
	TargetGeneration    uint64               `json:"targetGeneration,omitempty"`
	PermissionVersion   uint64               `json:"permissionVersion,omitempty"`

	AcceptedAt time.Time `json:"acceptedAt"`
	Deadline   time.Time `json:"deadline"`
	State      string    `json:"state"`

	CopyOwnersTotal     int        `json:"copyOwnersTotal"`
	CopyOwnersRemaining int        `json:"copyOwnersRemaining"`
	CopyOwnersDone      bool       `json:"copyOwnersDone"`
	CopyOwnersDoneAt    *time.Time `json:"copyOwnersDoneAt,omitempty"`
	DisposalDone        bool       `json:"disposalDone"`
	DisposalDoneAt      *time.Time `json:"disposalDoneAt,omitempty"`
	CompletedAt         *time.Time `json:"completedAt,omitempty"`
	TimedOutAt          *time.Time `json:"timedOutAt,omitempty"`
	LateCompletedAt     *time.Time `json:"lateCompletedAt,omitempty"`
	LastObservedAt      *time.Time `json:"lastObservedAt,omitempty"`

	// TerminalObservationSequence is the timer.poll observationSeq in flight when this return
	// became terminal. The retest may only use a later observation sequence (> this value) AND a
	// known footprint: a sample already taken before the return/disposal completed cannot be a
	// post-return retest, even when it is the same poll that first detected the terminal state.
	TerminalObservationSequence uint64 `json:"terminalObservationSequence,omitempty"`
	RetestObservationSequence   uint64 `json:"retestObservationSequence,omitempty"`
	// RetestState distinguishes terminal-without-yet-valid-sample (awaiting-valid-sample) from a
	// linked post-terminal observation (linked). Retest remains nil while awaiting, so the
	// missingReceipts report can expose footprint-retest as missing rather than reusing an
	// earlier sample.
	RetestState          string `json:"retestState,omitempty"`
	RetestInvalidSamples uint64 `json:"retestInvalidSamples,omitempty"`

	// Missing lists the handles that have not been observed complete yet; MissingAtTimeout is the
	// immutable snapshot taken at the timeout so a later late completion cannot hide the gap.
	Missing          []string `json:"missing,omitempty"`
	MissingAtTimeout []string `json:"missingAtTimeout,omitempty"`

	// BeforeFootprintBytes is the selected action's observation footprint. Retest is the fresh
	// footprint observation consumed together with the terminal return (not with the earlier
	// immediate owner receipt), and NextDecision is the decision triggered on that same poll.
	BeforeFootprintBytes uint64                          `json:"beforeFootprintBytes,omitempty"`
	Retest               *MemoryDirectorRetest           `json:"retest,omitempty"`
	NextDecision         *MemoryDirectorFlowNextDecision `json:"nextDecision,omitempty"`

	copyOwners    adapter.CopyOwnerBatch `json:"-"`
	disposalDone  <-chan struct{}        `json:"-"`
	watcherActive bool                   `json:"-"`
}

func (r *memoryDirectorFlowReturn) missingNow() []string {
	if r == nil {
		return nil
	}
	var missing []string
	if !r.CopyOwnersDone {
		missing = append(missing, "copy-owners")
	}
	if !r.DisposalDone {
		missing = append(missing, "disposal")
	}
	return missing
}

func memoryDirectorFlowDisposalObserved(done <-chan struct{}) bool {
	if done == nil {
		return false
	}
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// memoryDirectorAddFlowReturnLocked records the real owner handles returned with an Accepted
// flow retirement. It returns true when a watcher is needed after t.access is released.
func (t *adaptiveTimer) memoryDirectorAddFlowReturnLocked(action MemoryDirectorAction, permit adapter.FlowRetirePermit, result adapter.FlowRetireReceipt, now time.Time) bool {
	if result.Status != adapter.FlowRetireAccepted {
		return false
	}
	record := &memoryDirectorFlowReturn{
		ActionID:             action.ActionID,
		CandidateID:          action.CandidateID,
		InstanceID:           t.memoryDirectorInstanceID,
		LifecycleGeneration:  t.memoryDirectorLifecycleGeneration,
		Source:               action.Source,
		Generation:           action.Generation,
		TargetOwnerID:        permit.OwnerID,
		TargetFlowID:         permit.FlowID,
		TargetGeneration:     permit.Generation,
		PermissionVersion:    permit.PermissionVersion,
		AcceptedAt:           now,
		Deadline:             now.Add(memoryDirectorFlowReturnTimeout),
		State:                memoryDirectorFlowReturnStateReleasePending,
		BeforeFootprintBytes: action.FootprintBytes,
		copyOwners:           result.CopyOwners,
		disposalDone:         result.DisposalDone,
	}
	if result.CopyOwners != nil {
		record.CopyOwnersTotal = result.CopyOwners.Total()
	}
	t.memoryDirectorFlowReturns = append(t.memoryDirectorFlowReturns, record)
	t.memoryDirectorTrimFlowReturnsLocked()
	t.memoryDirectorUpdateFlowReturnLocked(record, now)
	if record.CompletedAt != nil || record.TimedOutAt != nil {
		return false
	}
	record.watcherActive = true
	return true
}

func (t *adaptiveTimer) memoryDirectorTrimFlowReturnsLocked() {
	for len(t.memoryDirectorFlowReturns) > memoryDirectorFlowReturnHistorySize {
		removed := false
		for index, record := range t.memoryDirectorFlowReturns {
			if record.CompletedAt != nil || record.LateCompletedAt != nil ||
				(record.TimedOutAt != nil && !record.watcherActive) {
				t.memoryDirectorFlowReturns = append(t.memoryDirectorFlowReturns[:index], t.memoryDirectorFlowReturns[index+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			return
		}
	}
}

func (t *adaptiveTimer) memoryDirectorFlowReturnByIDLocked(actionID string) *memoryDirectorFlowReturn {
	for _, record := range t.memoryDirectorFlowReturns {
		if record.ActionID == actionID {
			return record
		}
	}
	return nil
}

func (t *adaptiveTimer) memoryDirectorRecordFlowReturnTransitionLocked(record *memoryDirectorFlowReturn, at time.Time, event string, outcome MemoryDirectorOutcome, reason string) {
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:          at,
		Event:       event,
		ActionID:    record.ActionID,
		CandidateID: record.CandidateID,
		Generation:  record.Generation,
		Outcome:     outcome,
		Reason:      reason,
	})
}

// memoryDirectorUpdateFlowReturnLocked observes both handles without blocking or taking any owner
// lock. Transitions are one-way and timestamped: a repeated observation (including a watcher tick
// after the timer already saw the same state) changes nothing and records no duplicate event.
func (t *adaptiveTimer) memoryDirectorUpdateFlowReturnLocked(record *memoryDirectorFlowReturn, now time.Time) {
	if record == nil {
		return
	}
	last := now
	record.LastObservedAt = &last
	remaining := 0
	if record.copyOwners != nil {
		remaining = record.copyOwners.Remaining()
		if remaining < 0 {
			remaining = 0
		}
	}
	record.CopyOwnersRemaining = remaining
	copyDone := remaining == 0
	disposalDone := memoryDirectorFlowDisposalObserved(record.disposalDone)

	if copyDone && !record.CopyOwnersDone {
		record.CopyOwnersDone = true
		at := now
		record.CopyOwnersDoneAt = &at
		t.memoryDirectorRecordFlowReturnTransitionLocked(record, now, "flow-return-copy-owners", MemoryDirectorOutcomeNone,
			fmt.Sprintf("flow return copy owners completed: total=%d remaining=0", record.CopyOwnersTotal))
	}
	if disposalDone && !record.DisposalDone {
		record.DisposalDone = true
		at := now
		record.DisposalDoneAt = &at
		t.memoryDirectorRecordFlowReturnTransitionLocked(record, now, "flow-return-disposal", MemoryDirectorOutcomeNone,
			fmt.Sprintf("flow return disposal completed: copyOwners=%d/%d", record.CopyOwnersRemaining, record.CopyOwnersTotal))
	}

	if record.CompletedAt != nil {
		record.Missing = nil
		return
	}
	if record.TimedOutAt != nil {
		record.Missing = record.missingNow()
		if record.CopyOwnersDone && record.DisposalDone && record.LateCompletedAt == nil {
			at := now
			record.LateCompletedAt = &at
			t.memoryDirectorRecordFlowReturnTransitionLocked(record, now, "flow-return-late", MemoryDirectorOutcomeNone,
				fmt.Sprintf("flow return completed after timeout: copyOwners=0/%d disposal=true", record.CopyOwnersTotal))
		}
		return
	}
	if !now.Before(record.Deadline) {
		at := now
		record.TimedOutAt = &at
		record.State = memoryDirectorFlowReturnStateTimedOut
		record.TerminalObservationSequence = t.observationSeq.Load()
		record.RetestState = memoryDirectorFlowRetestStateAwaiting
		record.Missing = record.missingNow()
		record.MissingAtTimeout = append([]string(nil), record.Missing...)
		t.memoryDirectorRecordFlowReturnTransitionLocked(record, now, "flow-return-timeout", MemoryDirectorOutcomeTimedOut,
			fmt.Sprintf("flow return timed out after %s: missing=%v copyOwners=%d/%d",
				memoryDirectorFlowReturnTimeout, record.Missing, record.CopyOwnersRemaining, record.CopyOwnersTotal))
		if record.CopyOwnersDone && record.DisposalDone {
			lateAt := now
			record.LateCompletedAt = &lateAt
			t.memoryDirectorRecordFlowReturnTransitionLocked(record, now, "flow-return-late", MemoryDirectorOutcomeNone,
				fmt.Sprintf("flow return completed at the timeout boundary: copyOwners=0/%d disposal=true", record.CopyOwnersTotal))
		}
		return
	}
	if record.CopyOwnersDone && record.DisposalDone {
		at := now
		record.CompletedAt = &at
		record.State = memoryDirectorFlowReturnStateCompleted
		record.TerminalObservationSequence = t.observationSeq.Load()
		record.RetestState = memoryDirectorFlowRetestStateAwaiting
		record.Missing = nil
		t.memoryDirectorRecordFlowReturnTransitionLocked(record, now, "flow-return-completed", MemoryDirectorOutcomeNone,
			fmt.Sprintf("flow return completed: copyOwners=0/%d disposal=true", record.CopyOwnersTotal))
		return
	}
	record.State = memoryDirectorFlowReturnStateReleasePending
	record.Missing = record.missingNow()
}

// memoryDirectorRefreshFlowReturnsLocked advances every tracked return from the poll clock. It is
// cheap when there is no outstanding return and is also called before Next so the timeout/return
// decision belongs to the same observation.
func (t *adaptiveTimer) memoryDirectorRefreshFlowReturnsLocked(now time.Time) {
	for _, record := range t.memoryDirectorFlowReturns {
		t.memoryDirectorUpdateFlowReturnLocked(record, now)
	}
}

// memoryDirectorPendingFlowReturnLocked returns the one unresolved return that must keep the
// next candidate from being offered. A terminal timeout is not pending; a late completion is
// recorded separately on the already-terminated record.
func (t *adaptiveTimer) memoryDirectorPendingFlowReturnLocked() *memoryDirectorFlowReturn {
	for _, record := range t.memoryDirectorFlowReturns {
		if record.CompletedAt == nil && record.TimedOutAt == nil {
			return record
		}
	}
	return nil
}

// memoryDirectorWatchFlowReturn is the completion notification path that survives timer.stop():
// it holds only the old timer pointer, polls the owner's atomic Remaining() and non-blocking
// disposal channel, and writes to this instance's ledger. A reloaded timer has a different slice
// and instance identity, so a late old completion can never touch or credit the new instance.
//
// Cadence: starts at 2 ms (normal terminal path), doubles on every tick without handle progress
// up to the 100 ms cap, and resets to 2 ms when CopyOwnersDone or DisposalDone flips. It never
// sleeps beyond the 2 minute wall deadline. That keeps a stuck watcher at <=10 Hz for almost the
// entire wall window (instead of 500 Hz) while still detecting the 30 s timeout within the 100 ms
// cap and observing a late completion before the wall limit. The wall-clock bound prevents a
// permanently never-returning copy from pinning a goroutine forever; after it expires the
// explicit scheduler timeout remains the reported outcome.
func (t *adaptiveTimer) memoryDirectorWatchFlowReturn(actionID string) {
	interval := memoryDirectorFlowReturnWatchInitialInterval
	wallDeadline := time.Now().Add(memoryDirectorFlowReturnWatchWallLimit)
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		<-timer.C
		if !time.Now().Before(wallDeadline) {
			t.access.Lock()
			if record := t.memoryDirectorFlowReturnByIDLocked(actionID); record != nil {
				record.watcherActive = false
			}
			t.access.Unlock()
			return
		}
		t.access.Lock()
		record := t.memoryDirectorFlowReturnByIDLocked(actionID)
		if record == nil {
			t.access.Unlock()
			return
		}
		hadCopyOwnersDone := record.CopyOwnersDone
		hadDisposalDone := record.DisposalDone
		t.memoryDirectorUpdateFlowReturnLocked(record, t.clockNow())
		stop := record.CompletedAt != nil || record.LateCompletedAt != nil
		progressed := (!hadCopyOwnersDone && record.CopyOwnersDone) ||
			(!hadDisposalDone && record.DisposalDone)
		if stop {
			record.watcherActive = false
		}
		t.access.Unlock()
		if stop {
			return
		}
		if progressed {
			interval = memoryDirectorFlowReturnWatchInitialInterval
		} else {
			interval *= memoryDirectorFlowReturnWatchBackoffFactor
			if interval > memoryDirectorFlowReturnWatchMaxInterval {
				interval = memoryDirectorFlowReturnWatchMaxInterval
			}
		}
		wait := interval
		if remaining := time.Until(wallDeadline); remaining < wait {
			wait = remaining
			if wait < 0 {
				wait = 0
			}
		}
		timer.Reset(wait)
	}
}

// memoryDirectorLinkFlowReturnsLocked attaches the fresh footprint observation and the decision
// that follows the terminal flow return. It runs once per record: duplicate observations are
// idempotent and never replace the original retest/next-decision evidence.
func (t *adaptiveTimer) memoryDirectorLinkFlowReturnsLocked(obs MemoryDirectorObs, decision MemoryDirectorDecision) {
	if decision.Sequence == 0 {
		return
	}
	sampleSequence := t.observationSeq.Load()
	for _, record := range t.memoryDirectorFlowReturns {
		if record.Retest != nil || record.NextDecision != nil {
			continue
		}
		if record.CompletedAt == nil && record.TimedOutAt == nil {
			continue
		}
		if record.RetestState == "" {
			record.RetestState = memoryDirectorFlowRetestStateAwaiting
		}
		// The return became terminal from the point of view of a poll sample that may already
		// have been taken before the handles truly completed (for example a sampleFunc that
		// completes inside readSample, or a watcher that observed completion during that read).
		// That sample cannot be the post-return retest: require the next observation sequence,
		// then the first valid footprint after it.
		if sampleSequence <= record.TerminalObservationSequence {
			continue
		}
		if !obs.Known || obs.FootprintBytes == 0 {
			record.RetestInvalidSamples++
			record.RetestState = memoryDirectorFlowRetestStateAwaiting
			continue
		}
		retest := &MemoryDirectorRetest{
			ActionID:             record.ActionID,
			ObservedAt:           obs.At,
			FootprintBytes:       obs.FootprintBytes,
			BeforeFootprintBytes: record.BeforeFootprintBytes,
		}
		if obs.Known && obs.FootprintBytes > 0 {
			retest.Known = true
			retest.DeltaBytes = int64(obs.FootprintBytes) - int64(record.BeforeFootprintBytes)
		}
		record.Retest = retest
		record.RetestObservationSequence = sampleSequence
		record.RetestState = memoryDirectorFlowRetestStateLinked
		nextID := decision.ActionID
		if nextID == "" && decision.Kind == MemoryDirectorDecisionAction {
			nextID = decision.Action.ActionID
		}
		record.NextDecision = &MemoryDirectorFlowNextDecision{
			Sequence:       decision.Sequence,
			Kind:           decision.Kind.String(),
			Reason:         decision.Reason,
			ActionID:       nextID,
			Outcome:        decision.Outcome,
			ReceiptApplied: decision.ReceiptApplied,
		}
		t.memoryDirectorPendingReclaimRecords = append(t.memoryDirectorPendingReclaimRecords, t.memoryDirectorFlowReclaimRecord(record, obs))
	}
}

// memoryDirectorFlowReclaimRecord makes the flow retirement visible in the legacy reclaim event
// chain (powerreport) without changing its record shape: the additive ActionID/source fields tie
// the old reclaim event to the memoryDirector decision/flow-return rows. The bytes are the real
// selected observation and the completion retest; a missing side is marked unmeasured, never
// zero-credited as a measured gain.
func (t *adaptiveTimer) memoryDirectorFlowReclaimRecord(record *memoryDirectorFlowReturn, obs MemoryDirectorObs) reclaimActionRecord {
	before := footprintReading{bytes: record.BeforeFootprintBytes, measured: record.BeforeFootprintBytes > 0}
	after := footprintReading{bytes: obs.FootprintBytes, measured: obs.Known && obs.FootprintBytes > 0}
	stage := "flow-retire"
	if record.TimedOutAt != nil {
		stage = "flow-retire-timeout"
	}
	if record.LateCompletedAt != nil {
		stage += "-late"
	}
	return reclaimActionRecord{
		Kind:        "director",
		Stage:       measuredStage(stage, before, after),
		At:          obs.At,
		BeforeBytes: before.bytes,
		AfterBytes:  after.bytes,
		GainBytes:   droppedBytes(before, after),
		Mode:        t.policyMode.String(),
		ActionID:    record.ActionID,
		Source:      "memory-director",
	}
}

func (t *adaptiveTimer) memoryDirectorFlowReturnSnapshotsLocked() []memoryDirectorFlowReturn {
	if len(t.memoryDirectorFlowReturns) == 0 {
		return nil
	}
	snapshots := make([]memoryDirectorFlowReturn, 0, len(t.memoryDirectorFlowReturns))
	for _, record := range t.memoryDirectorFlowReturns {
		if record == nil {
			continue
		}
		snapshot := *record
		snapshot.copyOwners = nil
		snapshot.disposalDone = nil
		snapshot.watcherActive = false
		snapshot.Missing = append([]string(nil), record.Missing...)
		snapshot.MissingAtTimeout = append([]string(nil), record.MissingAtTimeout...)
		if record.Retest != nil {
			retest := *record.Retest
			snapshot.Retest = &retest
		}
		if record.NextDecision != nil {
			next := *record.NextDecision
			snapshot.NextDecision = &next
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots
}

func (t *adaptiveTimer) memoryDirectorActionHasEventLocked(actionID, event string) bool {
	events := int(min(t.memoryDirectorEventCount, uint64(memoryDirectorEventHistorySize)))
	for index := 0; index < events; index++ {
		slot := (t.memoryDirectorEventNext - events + index + memoryDirectorEventHistorySize) % memoryDirectorEventHistorySize
		if t.memoryDirectorEvents[slot].ActionID == actionID && t.memoryDirectorEvents[slot].Event == event {
			return true
		}
	}
	return false
}

func (t *adaptiveTimer) memoryDirectorMissingReceiptsLocked() []memoryDirectorMissingReceipt {
	var missing []memoryDirectorMissingReceipt
	for _, record := range t.memoryDirectorFlowReturns {
		if record == nil {
			continue
		}
		var gaps []string
		if record.State != memoryDirectorFlowReturnStateCompleted {
			gaps = record.missingNow()
			if record.TimedOutAt != nil && len(record.MissingAtTimeout) > 0 {
				gaps = append([]string(nil), record.MissingAtTimeout...)
			}
		}
		if record.Retest == nil && (record.CompletedAt != nil || record.TimedOutAt != nil) {
			gaps = append(gaps, "footprint-retest")
		}
		if len(gaps) == 0 {
			continue
		}
		state := record.State
		if record.LateCompletedAt != nil {
			state = "timed-out-late-completed"
		}
		missing = append(missing, memoryDirectorMissingReceipt{
			ActionID:    record.ActionID,
			CandidateID: record.CandidateID,
			Kind:        string(MemoryDirectorKindRetireFlow),
			State:       state,
			Missing:     append([]string(nil), gaps...),
			Reason: fmt.Sprintf("flow return %s: copyOwners=%d/%d copyDone=%t disposalDone=%t retestState=%s",
				record.State, record.CopyOwnersRemaining, record.CopyOwnersTotal, record.CopyOwnersDone, record.DisposalDone, record.RetestState),
		})
	}
	if pending, ok := t.memoryDirector.PendingAction(); ok {
		started := t.memoryDirectorActionHasEventLocked(pending.ActionID, "started")
		completed := t.memoryDirectorActionHasEventLocked(pending.ActionID, "completed")
		hasReceipt := false
		for _, receipt := range t.memoryDirectorReceipts {
			if receipt.ActionID == pending.ActionID {
				hasReceipt = true
				break
			}
		}
		if started && !completed && !hasReceipt {
			missing = append(missing, memoryDirectorMissingReceipt{
				ActionID:    pending.ActionID,
				CandidateID: pending.CandidateID,
				Kind:        string(pending.Kind),
				State:       "started-awaiting-owner-receipt",
				Missing:     []string{"execution-receipt"},
				Reason:      "the action recorded started but no terminal owner receipt has been recorded yet",
			})
		}
	}
	return missing
}
