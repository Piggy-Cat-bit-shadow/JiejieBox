package adapter

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-tun"
)

var tunMemoryOwnerGenerationSeq atomic.Uint64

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
	// Publish/Revoke and is held until the claimed trim reaches its terminal receipt so a later
	// grant cannot supersede an already-claimed action with a newer engine directive.
	mu                   sync.Mutex
	nextDirectiveVersion uint64
}

func NewTUNMemoryOwnerHandle(control tun.TUNMemoryControl) *TUNMemoryOwnerHandle {
	return &TUNMemoryOwnerHandle{
		generation: tunMemoryOwnerGenerationSeq.Add(1),
		control:    control,
	}
}

func (o *TUNMemoryOwnerHandle) observation() TUNMemoryObservation {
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

func (o *TUNMemoryOwnerHandle) TUNMemoryObservation() TUNMemoryObservation {
	if o == nil {
		return TUNMemoryObservation{}
	}
	// The control snapshot uses only atomic/short-lock mirrors and this path takes no owner
	// permit/directive lock; Revoke from the scheduler remains lock-free.
	return o.observation()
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
	if o == nil || actionID == 0 {
		return TUNMemoryTrimResult{Receipt: tun.TUNMemoryTrimReceipt{Executed: false, Reason: "invalid-action"}}
	}
	result := TUNMemoryTrimResult{Generation: o.generation, PermissionVersion: permit.PermissionVersion}
	o.mu.Lock()
	defer o.mu.Unlock()
	current := o.permit.Load()
	if current == nil || current.permit == nil || *current.permit != permit || permit.Generation != o.generation || permit.PermissionVersion != actionID {
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "permission-revoked"}
		return result
	}
	claimed := &tunMemoryPermitState{floor: current.floor}
	if !o.permit.CompareAndSwap(current, claimed) {
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "permission-revoked"}
		return result
	}
	snapshot := o.control.TUNMemorySnapshot()
	if !snapshot.Running {
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "tun-unavailable"}
		return result
	}
	// The CAS above consumed the permit exactly once. Revoke after that point cannot cancel this
	// already-claimed action. mu remains held until its terminal receipt so another grant/action
	// cannot emit a newer directive that would supersede it on the engine.
	o.nextDirectiveVersion++
	version := o.nextDirectiveVersion
	err := o.control.ApplyTUNMemoryDirective(tun.TUNMemoryDirective{
		Version:          version,
		ReadBatchCeiling: snapshot.ReadBatchCeiling,
		FreezeReadGrowth: snapshot.FreezeReadGrowth,
		TrimActionID:     actionID,
	})
	if err != nil {
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, DirectiveVersion: version, Executed: false, Reason: "apply-failed: " + err.Error()}
		return result
	}

	// Wait for the engine-owned terminal receipt. This is the single reclaim executor goroutine,
	// not the timer/Authority lock. Revoke remains a lock-free atomic and does not need mu: once
	// this action claimed the permit, revocation is too late to cancel it by contract.
	for {
		if receipt, ok := o.control.TUNMemoryTrimResult(actionID); ok {
			result.Receipt = receipt
			return result
		}
		time.Sleep(time.Millisecond)
	}
}
