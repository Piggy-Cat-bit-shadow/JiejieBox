package oomkiller

import (
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tun"
)

// tunMemoryDirectorBinding is the service-owned adapter between the memory director and whichever
// production TUN inbound is currently present. The InboundManager is queried through a closure on
// every poll: the oomkiller Service may start before the TUN is built, or the Box may reload it.
// The binding remembers the concrete owner/generation it last observed. When either changes (or
// availability is lost) it invalidates the old owner's permit before returning the new view, so a
// queued old action cannot be applied to a successor TUN.
type tunMemoryDirectorBinding struct {
	mu        sync.Mutex
	source    func() adapter.TUNMemoryOwner
	owner     adapter.TUNMemoryOwner
	gen       uint64
	available bool
	// trim* names the exact owner call currently parked in its receipt wait. The dynamic owner may
	// be replaced while that wait is in flight; cancellation must reach the old owner, never a new
	// one that merely took its place in the binding.
	trimOwner    adapter.TUNMemoryOwner
	trimActionID uint64
	trimPermit   adapter.TUNMemoryExecutionPermit
	trimActive   bool
}

func newTUNMemoryDirectorBinding(source func() adapter.TUNMemoryOwner) *tunMemoryDirectorBinding {
	return &tunMemoryDirectorBinding{source: source}
}

func (b *tunMemoryDirectorBinding) Observation() adapter.TUNMemoryObservation {
	b.mu.Lock()
	var owner adapter.TUNMemoryOwner
	if b.source != nil {
		owner = b.source()
	}
	var observation adapter.TUNMemoryObservation
	if owner != nil {
		observation = owner.TUNMemoryObservation()
	}
	changed := owner != b.owner || observation.Generation != b.gen || observation.Available != b.available
	var retiredOwner adapter.TUNMemoryOwner
	var retiredGeneration uint64
	if changed {
		if b.owner != nil && (b.owner != owner || b.available || observation.Generation != b.gen) {
			b.owner.RevokeTUNMemoryPermit()
			if b.owner != owner || observation.Generation != b.gen {
				// The previous generation is retiring. Reopen the read gate its Critical trim
				// may have closed; the owner-side generation check makes this exactly that old
				// handle and never the successor. Done after releasing b.mu (the owner call
				// takes the owner lock) and a busy/stale failure is simply left to teardown.
				retiredOwner = b.owner
				retiredGeneration = b.gen
			}
		}
		b.owner = owner
		b.gen = observation.Generation
		b.available = observation.Available
	}
	b.mu.Unlock()
	if retiredOwner != nil && retiredGeneration != 0 {
		if gate, ok := retiredOwner.(adapter.TUNMemoryPressureGate); ok {
			_ = gate.SetTUNMemoryPressureGate(false, retiredGeneration)
		}
	}
	return observation
}

func (b *tunMemoryDirectorBinding) Publish(permit adapter.TUNMemoryExecutionPermit) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.owner == nil || !b.available || b.gen != permit.Generation {
		return
	}
	b.owner.PublishTUNMemoryPermit(permit)
}

func (b *tunMemoryDirectorBinding) Revoke() {
	b.mu.Lock()
	owner := b.owner
	b.mu.Unlock()
	if owner != nil {
		owner.RevokeTUNMemoryPermit()
	}
}

func (b *tunMemoryDirectorBinding) Trim(actionID uint64, permit adapter.TUNMemoryExecutionPermit) adapter.TUNMemoryTrimResult {
	b.mu.Lock()
	owner := b.owner
	available := b.available
	generation := b.gen
	b.mu.Unlock()
	if owner == nil || !available || generation != permit.Generation {
		return adapter.TUNMemoryTrimResult{
			Generation:        permit.Generation,
			PermissionVersion: permit.PermissionVersion,
			Receipt: tun.TUNMemoryTrimReceipt{
				ActionID: actionID, Executed: false, Reason: "tun-permit-revoked-or-generation-changed",
			},
		}
	}
	b.mu.Lock()
	b.trimOwner = owner
	b.trimActionID = actionID
	b.trimPermit = permit
	b.trimActive = true
	b.mu.Unlock()
	result := owner.TrimTUNMemoryWithPermit(actionID, permit)
	b.mu.Lock()
	if b.trimActive && b.trimOwner == owner && b.trimActionID == actionID && b.trimPermit == permit {
		b.trimOwner = nil
		b.trimActive = false
	}
	b.mu.Unlock()
	return result
}

// Cancel withdraws only the currently parked Trim's receipt wait. It intentionally targets the
// owner captured when Trim began: Observation may already have replaced b.owner with a successor,
// and an old action must never cancel or otherwise touch that successor's resource.
func (b *tunMemoryDirectorBinding) Cancel(actionID uint64, permit adapter.TUNMemoryExecutionPermit) bool {
	b.mu.Lock()
	if !b.trimActive || b.trimActionID != actionID || b.trimPermit != permit {
		b.mu.Unlock()
		return false
	}
	owner := b.trimOwner
	b.mu.Unlock()
	canceller, ok := owner.(adapter.TUNMemoryOwnerCanceller)
	if !ok {
		return false
	}
	return canceller.CancelTUNMemoryTrim(actionID, permit)
}

// ReleasePressureGate reopens the read-growth gate on the current owner after pressure has left
// Triggered (or the timer stops). The generation check is the same one Trim uses: a late release
// naming a retired owner is refused and can never unfreeze the successor that replaced it.
func (b *tunMemoryDirectorBinding) ReleasePressureGate(generation uint64) bool {
	b.mu.Lock()
	owner := b.owner
	available := b.available
	current := b.gen
	b.mu.Unlock()
	if owner == nil || !available || generation == 0 || current != generation {
		return false
	}
	gate, ok := owner.(adapter.TUNMemoryPressureGate)
	if !ok {
		return false
	}
	return gate.SetTUNMemoryPressureGate(false, generation) == nil
}
