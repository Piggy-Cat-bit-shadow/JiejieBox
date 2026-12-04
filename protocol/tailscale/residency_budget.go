//go:build with_tailscale

package tailscale

// The Tailscale endpoint's residence budget: the tsnet server, its userspace netstack and the
// wireguard engine are a device-scale expansion, and the endpoint already owns the only safe release
// verb for them - the on-demand suspension path.
//
// # Why this endpoint is a candidate, and what "expanded" means
//
// `started` marks the point after which the tsnet server and its netstack exist (postStart), and the
// endpoint keeps them for the process lifetime unless it is suspended. An on-demand endpoint already
// suspends when the idle policy asks it to; this makes the SAME suspension reachable from the
// residency budget, so a heavy endpoint that a route still references (and therefore keeps
// `SetKeepIdleConnections(true)` from suspending) is not permanently exempt from a memory-pressure
// sweep. The release action is unchanged: `suspendLocked` sets `WantRunning=false` through the
// backend, and the next `DialContext`/`ListenPacket`/`WritePackets` calls `resume` exactly as it
// already does for an idle on-demand endpoint.
//
// # Why the state is read from atomics
//
// The observation runs for every published object in a sweep, so it must not block on a suspension
// that is in progress: `suspended`, `backendPresent`, `started` and `activeDials` are all atomics,
// and the last activity timestamp is one too. The decision to release is taken under the machine's
// own lock in Evict, never here.
//
// # What refuses
//
// `Dialing` is the number of dials inside the endpoint, including one waiting for a resume. It is the
// in-use signal the budget reads and the condition Evict re-checks under the lock: suspending the
// backend between a completed resume and the actual dial would fail a connection the caller had
// already started. An attached return path is NOT an in-use signal - suspension keeps it, exactly as
// the on-demand path already does - and neither is a non-Running backend, which simply has nothing to
// suspend and is refused by the machine itself.
//
// EstimatedBytes stays zero, like WireGuard's: no measured published/suspended pair exists on this
// tree, and inventing one would let the byte budget evict light nodes to pay for a number nobody
// measured. The COUNT cap is this unit's guardrail.

import (
	"time"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/tailscale/ipn"
)

var _ outbound.DeferredExpansion = (*Endpoint)(nil)

// ExpansionObservation reports the endpoint as a heavy residency unit.
func (t *Endpoint) ExpansionObservation() outbound.ExpansionObservation {
	observation := outbound.ExpansionObservation{Unit: outbound.ResidencyUnitHeavy}
	if t == nil {
		return observation
	}
	observation.Dialing = int(t.activeDials.Load())
	if lastActivity := t.lastActivity.Load(); lastActivity != 0 {
		observation.IdleFor = time.Since(time.Unix(0, lastActivity))
	}
	// Expanded is "a device exists and is not suspended", not "the backend reached Running": the
	// tsnet server, its netstack and the engine are allocated from postStart on, including while the
	// backend is still authenticating. Evict refuses that shape itself (the machine only suspends a
	// Running backend), so the count is honest without claiming a release that cannot happen.
	observation.Expanded = t.started.Load() && t.backendPresent.Load() && !t.suspended.Load()
	return observation
}

// Evict suspends the backend through the endpoint's own on-demand path and reports whether it did.
//
// Refusals are the machine's own preconditions, re-checked before the call because a sweep may race
// a dial or a resume: a dial is inside (Dialing), a resume is in flight, it is already suspended, or
// there is no Running backend to suspend. The mutex is the one the suspend/resume state machine
// already uses, so a resume that starts during an eviction waits for it and then sees a suspended
// endpoint, exactly as it would after an idle request. A refusal is not retried here; the next sweep
// is the retry.
func (t *Endpoint) Evict() bool {
	if t == nil || !t.started.Load() || t.activeDials.Load() != 0 {
		return false
	}
	t.suspendAccess.Lock()
	defer t.suspendAccess.Unlock()
	if t.suspended.Load() || t.resumeDone != nil {
		return false
	}
	localBackend := t.localBackend
	if localBackend == nil || localBackend.State() != ipn.Running {
		return false
	}
	t.suspendLocked()
	return t.suspended.Load()
}
