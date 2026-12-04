package masque

// The MASQUE client endpoint's residence budget: the userspace stack it builds on demand is a
// device-scale expansion, and the transport already owns the only safe release verb for it.
//
// # Why the CLIENT endpoint, and not both MASQUE roles
//
// Only the client's stack is deferred. StartStateInitialize installs transport/device.Deferred, which
// builds the inner stack on the first demand and whose Release returns the facade to the unbuilt
// state while keeping MTU, addresses, the return path and the packet writer; a later demand rebuilds
// it. The SERVER endpoint builds its device eagerly and its Close is the service's terminal teardown -
// there is no rebuild-after-release path to call - so reporting it as a deferred expansion would
// invite the sweep to kill a listening service rather than reclaim a cache. It is therefore
// deliberately not a candidate.
//
// # What "expanded" and "in use" mean here
//
// A built stack is normally owned by a live tunnel session, which is the thing that carries its
// flows. A carried stack is in use: `Conns` reports the current session (from the session transport
// the endpoint already records) and `Evict` refuses while the session state machine says a session is
// established, so the sweep never tears down a live tunnel. That is the same ownership rule
// session_release.go states, applied to a second caller.
//
// # The gap this closes
//
// The retirement transition releases the stack, but a release REFUSED at that moment (a dial still
// inside it, a build in flight) is never retried: the design says "the next retirement is the next
// opportunity", which for an endpoint that stays up can be never. The refused stack then remains
// built and idle with no owner that would ever free it. This capability is that retry: it releases
// only a stack with no current session, and it releases it through the facade's own Release, so the
// in-flight and queue-handout preconditions are still the transport's to check.
//
// EstimatedBytes stays zero like WireGuard's: no measured published/released stack pair exists on
// this tree, and a made-up number would let the byte budget trade light nodes for it. The COUNT cap is
// this unit's guardrail.

import (
	"time"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/transport/device"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

var _ outbound.DeferredExpansion = (*ClientEndpoint)(nil)

// ExpansionObservation reports this endpoint as a heavy residency unit.
//
// The observation is a pure read: the facade's Diagnostics and the transport's two atomics only. A
// session counts as one open connection because it literally is the tunnel connection carrying the
// stack's flows; a handed-out outbound queue is reported as a lease because the facade refuses to
// release while one exists, so the sweep does not spend a candidate on a permanently refused call.
func (c *ClientEndpoint) ExpansionObservation() outbound.ExpansionObservation {
	observation := outbound.ExpansionObservation{Unit: outbound.ResidencyUnitHeavy}
	if c == nil || c.device == nil {
		return observation
	}
	deferred, isDeferred := c.device.(device.Deferred)
	if !isDeferred {
		// The system device claims host routes and sockets and has no release/rebuild path; it is
		// never a budget candidate. Reporting the unit (not a fabricated expansion) keeps the kind's
		// classification visible without inviting an eviction that cannot exist.
		return observation
	}
	diagnostics := deferred.Diagnostics()
	observation.Expanded = diagnostics.Built
	observation.Dialing = diagnostics.InFlight
	if diagnostics.QueueHandouts > 0 {
		observation.Leased = 1
	}
	if c.sessionTransport.Load() != uint32(transportHTTP.TunnelTransportUnknown) {
		observation.Conns = 1
	}
	if lastUse := c.lastExpansionUse.Load(); lastUse != 0 {
		observation.IdleFor = time.Since(time.Unix(0, lastUse))
	}
	return observation
}

// Evict releases the built stack when no tunnel session carries it, and reports whether the release
// happened.
//
// The lifecycle lock is held across the release for the reason retireSession holds it: a begin that
// arrives during the release waits, and then finds a machine with no session and a facade that
// rebuilds on demand, so it can never attach to a stack that is being closed. Both the state machine
// and the recorded transport are checked because UpdateTunnelTransport stores the transport BEFORE it
// begins or retires, so a sweep racing that transition sees one of the two as "carried" and refuses.
func (c *ClientEndpoint) Evict() bool {
	if c == nil || c.device == nil {
		return false
	}
	deferred, isDeferred := c.device.(device.Deferred)
	if !isDeferred {
		return false
	}
	lifecycle := &c.sessionLifecycle
	lifecycle.access.Lock()
	defer lifecycle.access.Unlock()
	if lifecycle.established {
		return false
	}
	if c.sessionTransport.Load() != uint32(transportHTTP.TunnelTransportUnknown) {
		return false
	}
	diagnostics := deferred.Diagnostics()
	if !diagnostics.Built || diagnostics.InFlight > 0 || diagnostics.QueueHandouts > 0 {
		return false
	}
	if err := deferred.Release(); err != nil {
		return false
	}
	return true
}
