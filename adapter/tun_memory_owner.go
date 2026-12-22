package adapter

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-tun"
)

var tunMemoryOwnerGenerationSeq atomic.Uint64

// TUNMemoryOwnerHandle is the production owner-facing permit/revoke implementation. It owns the
// publication and one-shot consumption locks; the sing-tun engine remains the owner of all
// pool/slab data and applies the directive at its own safe boundary. Publish/Revoke never wait
// for that boundary. protocol/tun.Inbound embeds one handle and exposes it via
// TUNMemoryOwnerProvider; tests may drive the same handle with a real sing-tun control object.
type TUNMemoryOwnerHandle struct {
	generation uint64
	control    tun.TUNMemoryControl

	mu                   sync.Mutex
	permit               TUNMemoryExecutionPermit
	permitValid          bool
	nextDirectiveVersion uint64
	outstandingTrim      bool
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
	// The control snapshot uses only atomic/short-lock mirrors. Do not hold the owner permit lock
	// across it: Revoke from the scheduler must remain able to run while an executor waits.
	return o.observation()
}

func (o *TUNMemoryOwnerHandle) PublishTUNMemoryPermit(permit TUNMemoryExecutionPermit) {
	if o == nil || permit.Generation != o.generation || permit.PermissionVersion == 0 {
		return
	}
	if !o.TUNMemoryObservation().Available {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.permitValid && permit.PermissionVersion < o.permit.PermissionVersion {
		return
	}
	o.permit = permit
	o.permitValid = true
}

func (o *TUNMemoryOwnerHandle) cancelOutstandingLocked() {
	if !o.outstandingTrim {
		return
	}
	snapshot := o.control.TUNMemorySnapshot()
	if snapshot.Running {
		o.nextDirectiveVersion++
		_ = o.control.ApplyTUNMemoryDirective(tun.TUNMemoryDirective{
			Version:          o.nextDirectiveVersion,
			ReadBatchCeiling: snapshot.ReadBatchCeiling,
			FreezeReadGrowth: snapshot.FreezeReadGrowth,
		})
	}
	o.outstandingTrim = false
}

func (o *TUNMemoryOwnerHandle) RevokeTUNMemoryPermit() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.permitValid = false
	o.cancelOutstandingLocked()
}

func (o *TUNMemoryOwnerHandle) TrimTUNMemoryWithPermit(actionID uint64, permit TUNMemoryExecutionPermit) TUNMemoryTrimResult {
	if o == nil || actionID == 0 {
		return TUNMemoryTrimResult{Receipt: tun.TUNMemoryTrimReceipt{Executed: false, Reason: "invalid-action"}}
	}
	result := TUNMemoryTrimResult{Generation: o.generation, PermissionVersion: permit.PermissionVersion}
	o.mu.Lock()
	valid := o.permitValid && o.permit == permit && permit.Generation == o.generation && permit.PermissionVersion == actionID
	if !valid {
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "permission-revoked"}
		return result
	}
	snapshot := o.control.TUNMemorySnapshot()
	if !snapshot.Running {
		o.permitValid = false
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, Executed: false, Reason: "tun-unavailable"}
		return result
	}
	// Consume the permit exactly once. The subsequent Revoke can still supersede the pending
	// engine request with a newer directive while this goroutine waits for its terminal receipt.
	o.permitValid = false
	o.nextDirectiveVersion++
	version := o.nextDirectiveVersion
	err := o.control.ApplyTUNMemoryDirective(tun.TUNMemoryDirective{
		Version:          version,
		ReadBatchCeiling: snapshot.ReadBatchCeiling,
		FreezeReadGrowth: snapshot.FreezeReadGrowth,
		TrimActionID:     actionID,
	})
	if err != nil {
		o.mu.Unlock()
		result.Receipt = tun.TUNMemoryTrimReceipt{ActionID: actionID, DirectiveVersion: version, Executed: false, Reason: "apply-failed: " + err.Error()}
		return result
	}
	o.outstandingTrim = true
	o.mu.Unlock()

	// Wait for the engine-owned terminal receipt. This is the single reclaim executor goroutine,
	// not the timer/Authority lock. Publish/Revoke remain free to supersede the still-pending
	// directive; if a newer directive cancels it, sing-tun immediately returns not-executed.
	// There is deliberately no caller-side timeout that could let an unaccounted trim execute later.
	for {
		if receipt, ok := o.control.TUNMemoryTrimResult(actionID); ok {
			o.mu.Lock()
			o.outstandingTrim = false
			o.mu.Unlock()
			result.Receipt = receipt
			return result
		}
		time.Sleep(time.Millisecond)
	}
}
