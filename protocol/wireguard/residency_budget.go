package wireguard

// The WireGuard endpoint's residence budget: a device-scale expansion reported to the same sweep
// that reclaims deferred outbounds.
//
// # Why this type and not a LazyOutbound
//
// A deferred protocol node is a rebuildable recipe; a WireGuard endpoint is a started device. The
// reclaim policy is written against the OBJECT capability (DeferredExpansion), not against the
// deferral mechanism, and the endpoint manager's objects are already visited by the sweep
// (adapter/outbound/reclaim.go deferredExpansionCandidates). Before this file the ONLY production
// implementation was LazyOutbound, which reports ResidencyUnitDefault - so the per-unit cap had no
// heavy object to hold, and the heaviest resident object in the tree (a wireguard-go device with its
// 8.4 MB TUN-reader batch) competed with a 64-node budget it could never fit.
//
// # What "expanded" means here, and what eviction does
//
// Expanded means a wireguard-go device is PUBLISHED and the shape is eligible to release it. The
// release itself is the transport's documented suspend path: it refuses while a release would be
// unsafe (an in-flight flow creation, a live return path, a UDP association) and otherwise closes the
// device while keeping the stack and its TCP flows; the next packet rebuilds it. That is why this
// reports the transport's state instead of deciding anything itself - a second release mechanism
// here would be a second thing to keep safe.

import (
	"time"

	"github.com/sagernet/sing-box/adapter/outbound"
)

var _ outbound.DeferredExpansion = (*Endpoint)(nil)

// ExpansionObservation reports the device as a heavy residency unit.
//
// The in-use counters are the transport's own ownership boundaries, not statistics: Dialing is the
// number of flow-creation calls that must not race a release, Conns is the open UDP associations that
// need the device, and Leased marks an attached return path (inbound packets would need the device
// that a release closes). Leaving any of them at zero would let the sweep try to release a device
// whose owner still needs it; the transport would refuse, and the refusal would be reported as "in
// use" one sweep late.
//
// EstimatedBytes stays zero on purpose: no measurement of a released/published device pair exists on
// this tree, and inventing one would either hide the heavy unit inside the byte budget or make that
// budget evict light nodes to pay for a number nobody measured. The COUNT cap is the guardrail for
// this unit (see DefaultDeferredReclaimPolicy), and the policy's documented assumption remains the
// honest fallback.
func (w *Endpoint) ExpansionObservation() outbound.ExpansionObservation {
	observation := outbound.ExpansionObservation{Unit: outbound.ResidencyUnitHeavy}
	if w == nil || w.endpoint == nil {
		return observation
	}
	state := w.endpoint.HeavyChainState()
	// started gates the observation: between the phase that publishes the device and the phase that
	// marks the endpoint started, the endpoint is still coming up, and a release there would race
	// the start ordering rather than reclaim an idle device.
	observation.Expanded = w.started.Load() && state.Eligible && state.Published
	observation.Dialing = state.ActiveUses
	observation.Conns = state.UDPAssociations
	if state.ReturnPathAttached {
		observation.Leased = 1
	}
	if lastActivity := w.lastActivity.Load(); lastActivity != 0 {
		observation.IdleFor = time.Since(time.Unix(0, lastActivity))
	}
	return observation
}

// Evict releases the device through the transport's suspend path. false means the transport refused
// (in use, ineligible, or closing), which a budget counts as in-use rather than as an eviction.
func (w *Endpoint) Evict() bool {
	if w == nil || w.endpoint == nil {
		return false
	}
	return w.endpoint.EvictHeavyChain()
}
