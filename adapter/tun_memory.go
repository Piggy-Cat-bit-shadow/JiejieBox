package adapter

import "github.com/sagernet/sing-tun"

// TUNMemoryTrimReceipt is the pinned sing-tun owner receipt. It carries the actual logical
// read-slot/handed/slab releases and explicitly does not claim returned physical pages.
type TUNMemoryTrimReceipt = tun.TUNMemoryTrimReceipt

// TUNMemoryObservation is the read-only capacity view a real TUN owner offers to the memory
// director. Available is false when the platform stack is not a controllable Go stack (or its
// control is unsupported); callers must treat that as "no candidate", never as zero reclaim.
// Generation identifies the concrete TUN owner/control object, not the planner's observation epoch.
type TUNMemoryObservation struct {
	Available  bool
	Generation uint64
	Snapshot   tun.TUNMemorySnapshot
}

// TUNMemoryExecutionPermit binds a TUN trim action to one scheduler instance, authority version,
// pressure level, TUN generation and permission publication. PermissionVersion is globally
// monotonic from the scheduler. The owner compares the whole value under its own lock and
// consumes it exactly once; a newer publish or a revoke invalidates an old permit.
type TUNMemoryExecutionPermit struct {
	Instance          uint64
	PermissionVersion uint64
	Level             uint8
	AuthorityVersion  uint64
	Generation        uint64
}

// TUNMemoryTrimResult is the owner's terminal answer for one authorized action. Receipt is the
// owner's logical-capacity receipt (never a physical memory claim). PermissionVersion is always
// the permit the owner evaluated: a receipt for another permission/generation is stale evidence
// and must not be credited by the memory director.
type TUNMemoryTrimResult struct {
	Generation        uint64
	PermissionVersion uint64
	Receipt           tun.TUNMemoryTrimReceipt
}

// TUNMemoryOwner is the optional, owner-facing control contract implemented by a production TUN
// owner (protocol/tun.Inbound). PublishTUNMemoryPermit and RevokeTUNMemoryPermit MUST be lock-free
// atomic state updates: the scheduler calls them under its own permission boundary lock and they
// must never take an owner data/engine lock. TrimTUNMemoryWithPermit is the separate owner-lock
// claim: it consumes the matching permit exactly once before any engine side effect and may wait
// for the actual terminal receipt; it runs outside the timer/Authority lock.
type TUNMemoryOwner interface {
	TUNMemoryObservation() TUNMemoryObservation
	PublishTUNMemoryPermit(TUNMemoryExecutionPermit)
	RevokeTUNMemoryPermit()
	TrimTUNMemoryWithPermit(actionID uint64, permit TUNMemoryExecutionPermit) TUNMemoryTrimResult
}

// TUNMemoryOwnerProvider is the optional method a production inbound implements to expose its
// current TUN memory owner. The oomkiller finds it through adapter.InboundManager.Inbounds(); no
// test-only injection is needed. Returning nil means this inbound has no controllable Go stack.
type TUNMemoryOwnerProvider interface {
	TUNMemoryOwner() TUNMemoryOwner
}
