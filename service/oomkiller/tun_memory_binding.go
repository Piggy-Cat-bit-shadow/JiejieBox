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
}

func newTUNMemoryDirectorBinding(source func() adapter.TUNMemoryOwner) *tunMemoryDirectorBinding {
	return &tunMemoryDirectorBinding{source: source}
}

func (b *tunMemoryDirectorBinding) Observation() adapter.TUNMemoryObservation {
	b.mu.Lock()
	defer b.mu.Unlock()
	var owner adapter.TUNMemoryOwner
	if b.source != nil {
		owner = b.source()
	}
	var observation adapter.TUNMemoryObservation
	if owner != nil {
		observation = owner.TUNMemoryObservation()
	}
	changed := owner != b.owner || observation.Generation != b.gen || observation.Available != b.available
	if changed {
		if b.owner != nil && (b.owner != owner || b.available || observation.Generation != b.gen) {
			b.owner.RevokeTUNMemoryPermit()
		}
		b.owner = owner
		b.gen = observation.Generation
		b.available = observation.Available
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
	return owner.TrimTUNMemoryWithPermit(actionID, permit)
}
