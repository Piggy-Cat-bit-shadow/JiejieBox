package adapter

import "sync/atomic"

// flowRetirePermitGateState is one immutable authorization state. It is replaced with a CAS on
// every publish, revoke or claim; retaining the PermissionVersion in the revoked state is what
// makes a delayed lower-version Publish unable to resurrect a withdrawn permission.
type flowRetirePermitGateState struct {
	permit  FlowRetirePermit
	revoked bool
}

// FlowRetirePermitGate is the lock-free shared authorization state between the memory scheduler
// (one writer) and the flow owner (which claims it under its own lock).
//
// The scheduler updates this gate BEFORE releasing its own decision lock (timer t.access), without
// calling into the owner or taking any owner lock. The owner's RetireFlowWithPermit claims the
// carried permit with Claim in the same owner critical section that re-checks the flow and
// detaches it:
//
//   - revocation/claim is one atomic CAS. If Revoke or a newer Publish wins first, the old
//     Claim returns false and the old action cannot begin;
//   - if Claim wins first, the permit is consumed (revoked with its PermissionVersion retained)
//     and the owner is committed to completing the action and returning the normal actual
//     receipt - a later Revoke can no longer cancel it;
//   - a Publish whose PermissionVersion is not newer than the gate's highest seen version is
//     ignored, so a delayed out-of-order publication cannot restore an old grant.
//
// The zero value is an empty, revoked gate. No method blocks on an owner lock or timer lock.
type FlowRetirePermitGate struct {
	state atomic.Pointer[flowRetirePermitGateState]
}

// Publish installs a newer grant. A zero PermissionVersion or any version not greater than the
// version already seen by the gate (including a revoked/claimed one) is ignored.
func (g *FlowRetirePermitGate) Publish(permit FlowRetirePermit) {
	if g == nil || permit.PermissionVersion == 0 {
		return
	}
	for {
		current := g.state.Load()
		if current != nil && current.permit.PermissionVersion >= permit.PermissionVersion {
			return
		}
		next := &flowRetirePermitGateState{permit: permit}
		if g.state.CompareAndSwap(current, next) {
			return
		}
	}
}

// Revoke withdraws the current grant while retaining its PermissionVersion in a tombstone state.
// A later Publish must carry a strictly greater PermissionVersion. Revoking an empty/already
// revoked/claimed gate is a no-op.
func (g *FlowRetirePermitGate) Revoke() {
	if g == nil {
		return
	}
	for {
		current := g.state.Load()
		if current == nil || current.revoked {
			return
		}
		next := &flowRetirePermitGateState{permit: current.permit, revoked: true}
		if g.state.CompareAndSwap(current, next) {
			return
		}
	}
}

// Claim consumes exactly the currently published, unrevoked permit. It is the owner-side
// linearization point: a successful claim commits the action; a failed claim (revoked,
// superseded, already claimed, wrong value) authorizes nothing.
func (g *FlowRetirePermitGate) Claim(permit FlowRetirePermit) bool {
	if g == nil || permit.PermissionVersion == 0 {
		return false
	}
	for {
		current := g.state.Load()
		if current == nil || current.revoked || current.permit != permit {
			return false
		}
		next := &flowRetirePermitGateState{permit: current.permit, revoked: true}
		if g.state.CompareAndSwap(current, next) {
			return true
		}
	}
}

// Published reports the currently published unclaimed, unrevoked permit. It is a diagnostic
// read only and never consumes a claim.
func (g *FlowRetirePermitGate) Published() (FlowRetirePermit, bool) {
	if g == nil {
		return FlowRetirePermit{}, false
	}
	current := g.state.Load()
	if current == nil || current.revoked {
		return FlowRetirePermit{}, false
	}
	return current.permit, true
}

// FlowRetirePermitGateProvider is the optional capability a flow owner exposes so the scheduler
// holds the shared gate directly and can update it at its own decision boundary without calling
// an owner method or taking an owner lock.
type FlowRetirePermitGateProvider interface {
	FlowRetirePermitGate() *FlowRetirePermitGate
}
