package adapter

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
)

var tunMemoryOwnerGenerationSeq atomic.Uint64

const (
	tunMemoryOwnerReceiptWaitLimit = 30 * time.Second
	tunMemoryOwnerReceiptPollMin   = time.Millisecond
	tunMemoryOwnerReceiptPollMax   = 16 * time.Millisecond
)

var (
	errTUNMemoryPressureGateGeneration  = errors.New("tun memory pressure gate: generation mismatch")
	errTUNMemoryPressureGateBusy        = errors.New("tun memory pressure gate: a trim is outstanding")
	errTUNMemoryPressureGateUnavailable = errors.New("tun memory pressure gate: tun unavailable")
)

// tunMemoryOutstandingTrim is an engine trim whose terminal receipt has not been observed yet.
// The caller may stop waiting after an explicit scheduler cancellation or its local timeout, but
// this record keeps the TUN resource exclusively owned until the engine actually produces a
// terminal receipt. waiterDone tells CancelTUNMemoryTrim when the blocked owner call has returned.
type tunMemoryOutstandingTrim struct {
	actionID         uint64
	permit           TUNMemoryExecutionPermit
	directiveVersion uint64
	cancel           chan struct{}
	cancelRequested  bool
	waiterDone       chan struct{}
	waiterDoneClosed bool
}

// tunMemoryPermitState is the optional current grant plus the highest PermissionVersion ever
// published/consumed for this handle. Keeping both in one atomically replaced value avoids a
// separate floor racing with a concurrent revoke: a delayed lower-version publish can never
// install itself after a higher grant was withdrawn.
type tunMemoryPermitState struct {
	permit *TUNMemoryExecutionPermit
	floor  uint64
}

// TUNMemoryOwnerHandle is the production owner-facing permit/revoke implementation. Its permit is
// a lock-free atomic compare-and-consume state; the sing-tun engine remains the owner of all
// pool/slab data and applies the directive at its own safe boundary. Publish/Revoke never wait
// for that boundary or take the owner directive lock. protocol/tun.Inbound embeds one handle and exposes it via
// TUNMemoryOwnerProvider; tests may drive the same handle with a real sing-tun control object.
type TUNMemoryOwnerHandle struct {
	generation uint64
	control    tun.TUNMemoryControl

	// permit is the shared authorization state. Publication and revocation are lock-free atomic
	// pointer stores/CAS on this field: the scheduler calls them while holding its own boundary
	// lock, without taking mu (the owner-side directive/claim lock) or blocking on the engine.
	// Trim claims by CAS from this exact value to nil before it asks the engine for any side
	// effect, so "revocation completed before claim" rejects, while "claim won before
	// revocation" must be allowed to finish and report the engine's actual receipt.
	permit atomic.Pointer[tunMemoryPermitState]

	// mu serialises only claimed actions and their engine directives. It is never taken by
	// Publish/Revoke. It is held for the claim/ApplyTUNMemoryDirective step and for short
	// outstanding-state transitions, never while waiting for the terminal receipt. outstanding
	// keeps the resource exclusive after a waiter has given up, so another Trim cannot emit a
	// newer directive for the same TUN before the first one is confirmed terminal.
	mu                   sync.Mutex
	nextDirectiveVersion uint64
	outstanding          *tunMemoryOutstandingTrim
	receiptWaitLimit     time.Duration
	// pressureFrozen records that a Critical-pressure trim closed the read-growth gate through
	// this handle. It is only a local marker: the engine is the authority for the gate field,
	// and a successful SetTUNMemoryPressureGate(false) (or the snapshot already matching the
	// requested state) keeps this marker in step with it.
	pressureFrozen bool
}

func NewTUNMemoryOwnerHandle(control tun.TUNMemoryControl) *TUNMemoryOwnerHandle {
	return &TUNMemoryOwnerHandle{
		generation:       tunMemoryOwnerGenerationSeq.Add(1),
		control:          control,
		receiptWaitLimit: tunMemoryOwnerReceiptWaitLimit,
	}
}

var _ TUNMemoryPressureGate = (*TUNMemoryOwnerHandle)(nil)

func (o *TUNMemoryOwnerHandle) observation() TUNMemoryObservation {
	if o == nil || o.control == nil {
		return TUNMemoryObservation{}
	}
	o.mu.Lock()
	o.reapTUNOutstandingLocked()
	o.mu.Unlock()
	snapshot := o.control.TUNMemorySnapshot()
	return TUNMemoryObservation{
		Available:  snapshot.Running,
		Generation: o.generation,
		Snapshot:   snapshot,
	}
}

func (o *TUNMemoryOwnerHandle) TUNMemoryObservation() TUNMemoryObservation {
	if o == nil {
		return TUNMemoryObservation{}
	}
	// The control snapshot uses only atomic/short-lock mirrors and this path takes no owner
	// permit/directive lock; Revoke from the scheduler remains lock-free.
	return o.observation()
}

// TUNMemoryPassiveObservation is the report's read path: it returns the same pinned engine
// snapshot without calling reapTUNOutstandingLocked. TUNMemoryObservation keeps its existing
// behavior for the oomkiller (where a terminal receipt may release an abandoned trim's exclusive
// conflict); a periodic report must not advance that state as a side effect of being read.
func (o *TUNMemoryOwnerHandle) TUNMemoryPassiveObservation() TUNMemoryObservation {
	if o == nil || o.control == nil {
		return TUNMemoryObservation{}
	}
	snapshot := o.control.TUNMemorySnapshot()
	return TUNMemoryObservation{
		Available:  snapshot.Running,
		Generation: o.generation,
		Snapshot:   snapshot,
	}
}

func (o *TUNMemoryOwnerHandle) PublishTUNMemoryPermit(permit TUNMemoryExecutionPermit) {
	if o == nil || permit.Generation != o.generation || permit.PermissionVersion == 0 {
		return
	}
	for {
		current := o.permit.Load()
		floor := uint64(0)
		if current != nil {
			floor = current.floor
		}
		if permit.PermissionVersion <= floor {
			return
		}
		if current != nil && current.permit != nil && current.permit.PermissionVersion >= permit.PermissionVersion {
			return
		}
		published := permit
		next := &tunMemoryPermitState{permit: &published, floor: permit.PermissionVersion}
		if o.permit.CompareAndSwap(current, next) {
			return
		}
	}
}

func (o *TUNMemoryOwnerHandle) RevokeTUNMemoryPermit() {
	if o == nil {
		return
	}
	// One CAS to the same floor with no permit is the whole revocation boundary. A claim that
	// already CASed the permit away is an action that started before this revocation; it is
	// allowed to finish and its real (possibly not-executed due stack closed) engine receipt is
	// recorded. The loop also withdraws a newer grant published concurrently with this revoke.
	for {
		current := o.permit.Load()
		if current == nil || current.permit == nil {
			return
		}
		next := &tunMemoryPermitState{floor: current.floor}
		if o.permit.CompareAndSwap(current, next) {
			return
		}
	}
}

func (o *TUNMemoryOwnerHandle) TrimTUNMemoryWithPermit(actionID uint64, permit TUNMemoryExecutionPermit) TUNMemoryTrimResult {
	if o == nil || o.control == nil || actionID == 0 {
		return TUNMemoryTrimResult{Receipt: tun.TUNMemoryTrimReceipt{Executed: false, Reason: "invalid-action"}}
	}
	result := TUNMemoryTrimResult{Generation: o.generation, PermissionVersion: permit.PermissionVersion}
	o.mu.Lock()
	current := o.permit.Load()
	if current == nil || current.permit == nil || *current.permit != permit || permit.Generation != o.generation || permit.PermissionVersion != actionID {
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "permission-revoked"}
		return result
	}
	// A previous trim may have outlived its waiter. A late terminal receipt is safe to reap here;
	// without one the resource remains exclusively owned and this new authorization is consumed
	// without emitting another directive (never execute two TUN trims in parallel).
	o.reapTUNOutstandingLocked()
	if o.outstanding != nil {
		claimed := &tunMemoryPermitState{floor: current.floor}
		o.permit.CompareAndSwap(current, claimed)
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "previous-trim-outstanding"}
		return result
	}
	claimed := &tunMemoryPermitState{floor: current.floor}
	if !o.permit.CompareAndSwap(current, claimed) {
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "permission-revoked"}
		return result
	}
	snapshot := o.control.TUNMemorySnapshot()
	if !snapshot.Running {
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "tun-unavailable"}
		return result
	}
	// The CAS above consumed the permit exactly once. Revoke after that point cannot cancel this
	// already-claimed action. Only the claim and engine directive use mu; waiting for the
	// terminal receipt happens after unlocking so Publish/Revoke and cancellation remain possible.
	o.nextDirectiveVersion++
	version := o.nextDirectiveVersion
	// A trim granted while pressure is Critical also closes the read-growth gate, in the same
	// engine directive as the trim. The trim has just lowered the limit to the floor; without
	// the freeze the next busy window would grow the pool back from fresh demand. The gate only
	// limits future read-slot growth: already-read packets and live flows are untouched. The
	// scheduler releases it (SetTUNMemoryPressureGate(false, generation)) when pressure leaves
	// Triggered or the owner lifecycle stops.
	pressureFreeze := permit.Level >= uint8(resourceguard.LevelCritical)
	freeze := snapshot.FreezeReadGrowth || pressureFreeze
	err := o.control.ApplyTUNMemoryDirective(tun.TUNMemoryDirective{
		Version:          version,
		ReadBatchCeiling: snapshot.ReadBatchCeiling,
		FreezeReadGrowth: freeze,
		TrimActionID:     actionID,
	})
	if err != nil {
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, DirectiveVersion: version, Executed: false, Reason: "apply-failed: " + err.Error()}
		return result
	}
	if pressureFreeze {
		o.pressureFrozen = true
	}
	outstanding := &tunMemoryOutstandingTrim{
		actionID:         actionID,
		permit:           permit,
		directiveVersion: version,
		cancel:           make(chan struct{}),
		waiterDone:       make(chan struct{}),
	}
	o.outstanding = outstanding
	o.mu.Unlock()

	receipt, waitResult := o.waitTUNMemoryTrimReceipt(outstanding)
	o.mu.Lock()
	terminal := waitResult == ""
	if terminal && o.outstanding == outstanding {
		o.outstanding = nil
	}
	if !outstanding.waiterDoneClosed {
		close(outstanding.waiterDone)
		outstanding.waiterDoneClosed = true
	}
	o.mu.Unlock()
	if terminal {
		result.Receipt = receipt
		return result
	}
	// The scheduler/caller withdrew its wait; this is explicitly not an executed/trimmed receipt.
	// The outstanding record remains (unless a terminal receipt was reaped) to block a parallel
	// TUN action. A later real receipt is evidence for reap, never a success credited to this call.
	result.Receipt = tun.TUNMemoryTrimReceipt{
		ActionID: actionID, DirectiveVersion: version, Executed: false, Reason: waitResult,
	}
	return result
}

// SetTUNMemoryPressureGate implements TUNMemoryPressureGate. It changes only the existing
// sing-tun FreezeReadGrowth field for this generation: no permit is consumed, no trim runs and no
// engine-owned capacity is touched. freeze=true closes the gate at the current read limit (the
// limit a Critical trim already lowered to the floor); freeze=false restores normal
// demand-sized growth. The owner lock is held only for the short directive publication, and a
// still-outstanding trim is reported as busy instead of revoking its pending action.
func (o *TUNMemoryOwnerHandle) SetTUNMemoryPressureGate(freeze bool, generation uint64) error {
	if o == nil || o.control == nil || generation == 0 || generation != o.generation {
		return errTUNMemoryPressureGateGeneration
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if generation != o.generation {
		return errTUNMemoryPressureGateGeneration
	}
	if !freeze && !o.pressureFrozen {
		// This handle never froze a Critical trim (or already released it): nothing to change.
		return nil
	}
	if o.outstanding != nil {
		return errTUNMemoryPressureGateBusy
	}
	snapshot := o.control.TUNMemorySnapshot()
	if !snapshot.Running {
		return errTUNMemoryPressureGateUnavailable
	}
	if snapshot.FreezeReadGrowth == freeze {
		o.pressureFrozen = freeze
		return nil
	}
	o.nextDirectiveVersion++
	if err := o.control.ApplyTUNMemoryDirective(tun.TUNMemoryDirective{
		Version:          o.nextDirectiveVersion,
		ReadBatchCeiling: snapshot.ReadBatchCeiling,
		FreezeReadGrowth: freeze,
	}); err != nil {
		return err
	}
	o.pressureFrozen = freeze
	return nil
}

// reapTUNOutstandingLocked clears an unconfirmed outstanding record only when the engine already
// exposes its terminal receipt. It is called with the short owner lock held; it never waits.
func (o *TUNMemoryOwnerHandle) reapTUNOutstandingLocked() {
	if o.outstanding == nil || !o.outstanding.waiterDoneClosed {
		// A live waiter owns its terminal-receipt handoff. Observation reaping is only for an
		// already-abandoned wait whose late engine receipt has finally appeared.
		return
	}
	if _, ok := o.control.TUNMemoryTrimResult(o.outstanding.actionID); ok {
		o.outstanding = nil
	}
}

// CancelTUNMemoryTrim withdraws a scheduler wait for one exact claimed action. It never cancels or
// rewrites an engine directive. It closes the waiter's wake channel and waits (briefly in practice)
// for that owner call to return, so the scheduler's executor can be released without polling.
// The outstanding record stays unless the engine terminal receipt was already observed.
func (o *TUNMemoryOwnerHandle) CancelTUNMemoryTrim(actionID uint64, permit TUNMemoryExecutionPermit) bool {
	if o == nil || actionID == 0 || permit.PermissionVersion != actionID {
		return false
	}
	o.mu.Lock()
	outstanding := o.outstanding
	if outstanding == nil || outstanding.actionID != actionID || outstanding.permit != permit {
		o.mu.Unlock()
		return false
	}
	if !outstanding.cancelRequested {
		outstanding.cancelRequested = true
		close(outstanding.cancel)
	}
	waiterDone := outstanding.waiterDone
	o.mu.Unlock()
	<-waiterDone
	return true
}

// waitTUNMemoryTrimReceipt checks the engine receipt and otherwise sleeps incrementally without
// holding the owner lock. Cancellation is an immediate wake. The local limit is a final bound for
// callers that do not implement the scheduler cancellation path; it is never reported as success.
func (o *TUNMemoryOwnerHandle) waitTUNMemoryTrimReceipt(outstanding *tunMemoryOutstandingTrim) (tun.TUNMemoryTrimReceipt, string) {
	poll := time.NewTimer(tunMemoryOwnerReceiptPollMin)
	defer poll.Stop()
	limit := o.receiptWaitLimit
	if limit <= 0 {
		limit = tunMemoryOwnerReceiptWaitLimit
	}
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	backoff := tunMemoryOwnerReceiptPollMin
	for {
		if receipt, ok := o.control.TUNMemoryTrimResult(outstanding.actionID); ok {
			return receipt, ""
		}
		select {
		case <-outstanding.cancel:
			// Terminal receipt wins if it became available before or together with cancellation.
			if receipt, ok := o.control.TUNMemoryTrimResult(outstanding.actionID); ok {
				return receipt, ""
			}
			return tun.TUNMemoryTrimReceipt{}, "receipt-wait-cancelled"
		case <-deadline.C:
			if receipt, ok := o.control.TUNMemoryTrimResult(outstanding.actionID); ok {
				return receipt, ""
			}
			return tun.TUNMemoryTrimReceipt{}, "receipt-timeout"
		case <-poll.C:
			backoff = min(backoff*2, tunMemoryOwnerReceiptPollMax)
			poll.Reset(backoff)
		}
	}
}
