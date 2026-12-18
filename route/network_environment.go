package route

import (
	"context"
	"hash/fnv"
	"net/netip"
	"slices"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
)

func (r *NetworkManager) NetworkEnvironment() uint64 {
	r.stateAccess.RLock()
	defer r.stateAccess.RUnlock()
	return r.networkEnvironment
}

// postUpdateNetworkEnvironment recomputes the environment and establishes the boundary NOW.
//
// # Why there is no debounce
//
// It used to defer both by a second, coalescing bursts of notifications. That made the boundary a
// latency detail, and it is not one: the boundary is what re-pins each transport's cache namespace to
// the network it is actually on. During the delay the pin still named the old network while the
// transports were already free to re-dial on the new one - they acquire from a pool and dial through
// the dialer when a connection is invalidated - so a new network's answer could be filed under the
// old network's namespace with no timer ever becoming involved.
//
// # What absorbs the bursts instead
//
// The recompute is what decides whether anything happened: it compares the fingerprint and does
// nothing when it is unchanged. A burst of repeated notifications therefore costs a hash comparison
// and no teardown, which is the same protection the timer provided, without a window in which the
// boundary is owed but not yet taken.
//
// # Locking
//
// None of this function's callers holds resetRunAccess - the network monitor callback, the interface
// list refresh, and the Wi-Fi state change all arrive without it - so the exported, self-locking
// reset is the correct form here. updateInterface, which DOES hold the lock, does not come through
// this function: it recomputes and establishes the boundary itself, inline, under the lock it
// already has.
func (r *NetworkManager) GatewayMACAddresses() []string {
	r.stateAccess.RLock()
	defer r.stateAccess.RUnlock()
	return r.gatewayMACAddresses
}

func (r *NetworkManager) postUpdateNetworkEnvironment() {
	// `closed` is armed FIRST during teardown, before the monitor's callback is unregistered (see
	// StartStatePostStart), because unregistering is not a delivery barrier: sing-tun's emit
	// snapshots the callback list and only then invokes it, so one notification can still arrive
	// after UnregisterCallback returned. A dead manager must not recompute the environment - the
	// boundary write would re-pin transports that no longer exist - and must not reach
	// FlushSystemDNSCache(), which is what made this reachable from the last route change of a
	// torn-down Box (g4-llx/L02).
	if r.closed.Load() {
		return
	}
	r.updateNetworkEnvironment()
}

// postUpdateNetworkEnvironmentWhenObserved is the same recompute, gated on the interface observation
// having actually been taken.
//
// # Why the gate exists
//
// UpdateInterfaces can fail to refresh the interface list, and on that path the previous observation
// stays in place - deliberately, because it is stale but REAL, whereas an empty list would report that
// the machine has no interfaces at all. What must not happen is that the stale observation is then
// promoted to a new network generation's verdict.
//
// The promotion is exactly what an unconditional recompute does. The fingerprint is built from the
// DEFAULT interface's gateways, and those come from the interface list, so a hand-over whose refresh
// failed can still move the fingerprint - the monitor has already reported the new default interface,
// and the gateway lookup is a separate system call. The recompute would then claim a new epoch and
// publish a capability computed from the OLD list under the NEW generation's ownership:
//
//	Wi-Fi, IPv4 only        IPv6 = Unavailable
//	                        <- hand over to dual-stack cellular
//	refresh fails           list still describes Wi-Fi
//	recompute claims N+1    and publishes Wi-Fi's Unavailable as N+1's verdict
//
// The device is then on a dual-stack network with its IPv6 refused by a network it has left, and - the
// part that makes this a semantic defect rather than an inconvenience - the verdict now CARRIES the new
// generation's ownership, so the consumer-side ownership check in the dialer cannot reject it. There is
// no later moment at which it would be corrected.
//
// # What skipping costs
//
// A boundary that this call would have established is deferred, not lost: the fingerprint it would have
// published is still unpublished, so the next interface event - which by definition has a refresh to
// publish - takes the same boundary with the same one-epoch accounting. The epoch is deliberately NOT
// claimed here on its own: claiming it without a publishable verdict would advance ownership for a
// network transition whose only new information is one the machine could not observe, and the next
// successful observation is the right moment for it.
func (r *NetworkManager) postUpdateNetworkEnvironmentWhenObserved(observed bool) {
	if !observed {
		return
	}
	r.postUpdateNetworkEnvironment()
}

// updateNetworkEnvironment refreshes the fingerprint and, on a real transition, establishes the
// transport/generation boundary.
//
// It is the ENTRY POINT FOR CALLERS THAT DO NOT HOLD resetRunAccess - the network monitor callback,
// the interface list refresh, and the Wi-Fi state change all arrive without it. updateInterface, which
// holds resetRunAccess for a wider critical section, does not come through here: it recomputes and
// establishes its boundary inline, so that one interface update produces one reset. Taking the
// exported form from a lock holder would self-deadlock, because sync.Mutex is not reentrant.
func (r *NetworkManager) updateNetworkEnvironment() {
	changed, token := r.recomputeNetworkEnvironment()
	if !changed {
		return
	}
	r.boundEnvironmentTransitionExported(token)
	r.FlushSystemDNSCache()
}

// EstablishInitialNetworkEnvironment publishes and bounds the box's FIRST environment observation,
// and returns only once that boundary has run.
//
// # Why the first observation is a step of Start rather than a background update
//
// The first observation is not a network change: there is no previous network for anything to
// belong to. It is still a transition in the machinery - the fingerprint moves from the zero value,
// an epoch is claimed, the network is marked unsettled, the reset body re-pins every transport to
// the network the box is actually on, and the transition commits - and through the ordinary update
// path that whole sequence runs on a goroutine spawned during StartStatePostStart.
//
// Being a goroutine, it could land arbitrarily late: after Start had returned, while a caller's
// first connection was in flight. Such a connection was dialled on the network the box was merely
// LEARNING, and the transition refused it - "network changed while dialling" from the dialer's epoch
// guard, or a cancelled dial setup context from ConnectionManager.Reclaim - so the first connection
// through a freshly started box failed on a network that had not changed. Measured on this tree: 1
// of 300 isolated starts, and it is the only defect that reproduces in both -race runs of the e2e
// suite.
//
// So the box does not report itself started until its network manager is on a network it has
// observed. The caller is the composition root, after its last start stage, so the reset body
// reaches components that have finished starting instead of racing them - which is what the
// background update was doing anyway, only non-deterministically.
//
// # What this is not
//
// It is not a new kind of transition and it does not skip anything: the claim, the body and the
// commit are the ordinary ones, so a genuine change still moves the epoch, cancels in-flight dials
// and re-pins the transports exactly as before. It changes only WHEN the first one happens.
//
// # Serialisation
//
// An interface update holds resetRunAccess for its whole life - recompute, claim, body, commit - so
// taking it here either waits for an update already in flight or gets there first; in both orders
// exactly one transition is claimed for the first observation. A pending interface notification is
// unaffected either way: notifyInterfaceUpdate claims its own token, and its own update consumes and
// commits it.
//
// A genuine change detected during Start keeps its own transition, from whichever entry point
// detected it; this call then finds the fingerprint unchanged and does nothing.
func (r *NetworkManager) EstablishInitialNetworkEnvironment() {
	// Nothing is owed before the manager has started: the reset body is gated on the lifecycle, so a
	// transition claimed there could never be committed and the network would report itself unsettled
	// for the rest of the process - every dial refused, on a network that never changed.
	if !r.environmentTransitionApplies() {
		return
	}
	r.resetRunAccess.Lock()
	defer r.resetRunAccess.Unlock()
	changed, token := r.recomputeNetworkEnvironment()
	if !changed {
		// An update already observed the environment, or there is nothing to observe (no default
		// interface). Both leave the manager in the state this call exists to guarantee.
		return
	}
	r.performTransitionLocked(r.startedContext(), token, false)
}

// recomputeNetworkEnvironment refreshes the fingerprint and reports whether it changed.
//
// It holds environmentUpdateAccess for the whole computation, which is what serialises concurrent
// updates and stops a pending timer from firing into a half-updated state. It deliberately does NOT
// take the reset: the reset can block on resetRunAccess, and Close takes that lock while waiting for
// startedCancel - so holding environmentUpdateAccess across it would stop every later
// postUpdateNetworkEnvironment behind a Close that is itself waiting. That is a three-way cycle, and
// it hung the jiejie reference suite for the full 40-minute test timeout.
//
// # A manager that has not started does not observe its environment
//
// The observation belongs to a RUNNING box. Before StartStatePostStart there is nothing bound to any
// environment for a boundary to move - the monitors are the only reason this can be reached at all,
// because the network monitor is started one stage earlier and reports route changes immediately -
// and a transition claimed here cannot be completed: the body is gated on the same lifecycle, so
// boundEnvironmentTransitionExported returns without committing and the network is left unsettled
// for the rest of the process, refusing every dial on a network that never changed. Publishing
// without claiming is not an option either: the fingerprint would move while the transports still
// named the previous environment, and the first observation could no longer be told apart from a
// real transition. So the observation is deferred, and EstablishInitialNetworkEnvironment makes it
// before Start returns - which is also what makes it reach a dial at the right moment.
func (r *NetworkManager) recomputeNetworkEnvironment() (bool, transitionToken) {
	return r.recomputeNetworkEnvironmentAdopting(noTransition)
}

// recomputeNetworkEnvironmentAdopting is recomputeNetworkEnvironment for a caller whose event has
// ALREADY claimed a transition.
//
// A platform handover reaches the manager as one interface notification, and notifyInterfaceUpdate
// claims the transition at that instant so the network is marked unstable before the update goroutine
// can be blocked on the reset lock. That claim and the environment observation below describe the
// SAME physical event, so the observation ADOPTS the claimed token instead of claiming a second one:
// one event, one epoch, one coordinator advance. The existing code claimed twice, which advanced the
// reset epoch and fanned out to every registered resource twice for a single handover.
//
// Adoption is conditional on the claimed token still being the live owner. A newer notification
// supersedes the pending one by claiming its own token, and a superseded update must not publish the
// new environment under an ownership it no longer holds - it claims nothing it can commit anyway, so
// it takes the ordinary claim, whose body the ownership check will then skip.
//
// A caller with no claim of its own passes noTransition and keeps the original behaviour: claim when
// the fingerprint actually moved.
func (r *NetworkManager) recomputeNetworkEnvironmentAdopting(claimed transitionToken) (bool, transitionToken) {
	r.environmentUpdateAccess.Lock()
	defer r.environmentUpdateAccess.Unlock()
	if !r.environmentTransitionApplies() {
		return false, noTransition
	}
	var defaultInterface *adapter.NetworkInterface
	if r.interfaceMonitor != nil {
		defaultInterface = r.DefaultNetworkInterface()
	}
	var (
		gatewayStrings  []string
		hardwareStrings []string
		wifiSSID        string
	)
	if defaultInterface != nil {
		gateways := defaultInterface.Gateways
		if len(gateways) == 0 {
			gateways = systemGateways(defaultInterface.Interface.Index)
		}
		gateways = common.Uniq(gateways)
		slices.SortFunc(gateways, netip.Addr.Compare)
		gatewayStrings = common.Map(gateways, netip.Addr.String)
		wifiSSID = r.WIFIState().SSID
		if len(gateways) > 0 {
			hardwareAddresses := systemNeighborHardwareAddresses(defaultInterface.Interface.Index, gateways)
			for _, gateway := range gateways {
				hardwareAddress := hardwareAddresses[gateway]
				if len(hardwareAddress) > 0 {
					hardwareStrings = append(hardwareStrings, hardwareAddress.String())
				}
			}
		}
	}
	var options []string
	if len(gatewayStrings) > 0 {
		options = append(options, "gateway "+formatEnvironmentValues(gatewayStrings))
	}
	if wifiSSID != "" {
		options = append(options, "ssid "+wifiSSID)
	} else if len(hardwareStrings) > 0 {
		options = append(options, "gateway_mac "+formatEnvironmentValues(hardwareStrings))
	}
	var environmentHash uint64
	if len(options) > 0 {
		digest := fnv.New64a()
		for _, option := range options {
			digest.Write([]byte(option))
			digest.Write([]byte{0})
		}
		environmentHash = digest.Sum64()
	}
	r.stateAccess.Lock()
	// The capability is COMPUTED here, inside the same critical section that publishes the
	// environment fingerprint, but it is not stored until the transition below has been claimed.
	//
	// # Why it is not stored at this point
	//
	// A reader that took the snapshot in the gap between "the new capability is stored" and "the
	// epoch is claimed" would see the NEW network's address-family verdict beside the OLD epoch and
	// the old settled flag - a pair that describes no network, and one that hands the new network's
	// verdict to an operation that belongs to the old one. Computing it here and storing it next to
	// the claim makes the epoch, the settled flag and the capability move as one observation: a
	// reader sees either all of the previous network or all of the new one.
	//
	// # Why it is computed even when the fingerprint does not change
	//
	// The fingerprint names a NETWORK (gateways, SSID, gateway hardware address), while the
	// capability describes the ADDRESSING, which can change without the network changing - an
	// interface that loses its IPv6 address after its DHCPv6 lease expires is the same network with a
	// different capability. Skipping the publish on an unchanged fingerprint would freeze the verdict
	// for as long as the network lasted.
	capability := r.localFamilyCapability()
	changed := environmentHash != r.networkEnvironment
	r.gatewayMACAddresses = hardwareStrings
	if !changed {
		// Same network, possibly different addressing. The epoch does not move, so the capability may
		// be stored directly: there is no claim for it to be ordered against.
		r.storeFamilyCapability(capability)
		r.stateAccess.Unlock()
		return false, noTransition
	}
	r.networkEnvironment = environmentHash
	// The test hook runs HERE: after the fingerprint is written, before the transition is claimed,
	// while stateAccess is still held. That is precisely the instant the ordering is about, so a test
	// parked here observes the window if the claim is not part of it.
	if r.environmentPublished != nil {
		r.environmentPublished()
	}
	// Claim the transition BEFORE releasing stateAccess.
	//
	// Readers of NetworkEnvironment take stateAccess.RLock, so holding it here is what makes "the
	// new fingerprint is visible" and "the network is no longer settled" a single observation. Doing
	// the claim after the unlock - which is what this replaced - left a window in which a reader saw
	// the new environment while every ownership token still described the old one.
	//
	// Adoption, when the caller's event already claimed, is the same single observation: the token
	// was claimed before this function was entered, the network is already marked unstable, and the
	// fingerprint is published under that ownership. The lock order is unchanged - transitionAccess
	// is taken with stateAccess held, which is the established direction.
	token := claimed
	if !r.transitionOwns(token) {
		token = r.beginTransition()
	}
	// Stored AFTER the claim and before the lock is released, so no reader can observe the new
	// network's capability beside the previous network's ownership, or the reverse. The lock order is
	// the established one: transitionAccess is only ever taken while stateAccess is held, never the
	// other way round.
	r.storeFamilyCapability(capability)
	if r.familyCapabilityPublished != nil {
		r.familyCapabilityPublished()
	}
	r.stateAccess.Unlock()
	// A zero fingerprint is a real environment, not a missing reading.
	//
	// The hash is built from the default interface's gateways, the Wi-Fi SSID, or the gateway
	// hardware addresses, so it is zero exactly when the device has no default interface, no gateways
	// and no SSID - a disconnected network, or one whose link is down. The value is PUBLISHED as the
	// environment either way, which is what makes skipping the boundary here an inconsistency: the
	// manager would report "not the previous network" while the transports stayed pinned to it, so a
	// transport re-dialling as the device comes back up on the next network would file that network's
	// answers under the old namespace. Returning early for an empty fingerprint meant exactly that
	// transition - the one where the old network is definitively gone - was the only one without a
	// boundary.
	if len(options) > 0 {
		r.logger.Info("updated network environment: ", strings.Join(options, ", "))
	} else {
		r.logger.Info("updated network environment: no default interface, gateways or SSID")
	}

	// The transition was claimed above, while stateAccess was still held, so the publish and the
	// claim are one observation. The caller decides whether a reset body runs; what is settled here
	// is only that the network is no longer stable.
	return true, token
}

// boundEnvironmentTransition establishes the transport/generation boundary for a confirmed
// environment change.
//
// # Why the environment alone is not enough
//
// The DNS cache is namespaced by a per-transport environment pin, and the pin was only moved by
// Router.ResetNetwork. But a transport does not hold one socket for its lifetime: TCP, TLS and HTTPS
// acquire from a pool and re-dial through their dialer when a connection is invalidated or missing,
// and a dial resolves the device's routes at that moment. So after an SSID change on one interface -
// which reaches here through onWIFIStateChanged or UpdateInterfaces, and historically reset NOTHING -
// the old pooled connection can die and the next query can travel over the new network while the pin
// still says the old one. The answer is then filed under a network that did not serve it, and a
// query issued on that network can be handed it.
//
// Rebinding the pins without resetting the transports would be worse than the bug: a live connection
// on the OLD network would start filing its answers under the NEW environment. The transport's
// connections have to be torn down at the same boundary, so the pin and the socket move together.
// That is what ResetNetwork does, which is why this calls into the reset rather than poking the
// environment map.
//
// ClearCache is deliberately NOT called. Entries belonging to the old environment are correct for
// that environment and are kept; they simply stop being reachable from the new one.
//
// # Locking, and why this is a separate function
//
// The caller has already released environmentUpdateAccess. It MUST be released before this runs:
// this takes resetRunAccess, and Close holds startedCancel while waiting for resetRunAccess, so a
// holder of environmentUpdateAccess that waited here would block every later
// postUpdateNetworkEnvironment behind a Close that is itself waiting to proceed. That cycle hung the
// jiejie reference suite for its full test timeout.
//
// This takes the exported, self-locking form because the debounced timer holds no reset lock.
// updateInterface, the one caller that already holds resetRunAccess, does not come through here - it
// calls resetNetworkLocked directly for the same boundary. Reaching for the exported form from a lock
// holder would self-deadlock, because sync.Mutex is not reentrant.
//
// # Initialisation
//
// Gated on startedCtx, not on the old value: NetworkEnvironment is a hash for which 0 is a real,
// representable fingerprint, so "old == 0" cannot distinguish a first observation from a genuine
// transition. startedCtx is nil until Start, which is the lifecycle fact that actually
// distinguishes them.
// THE LINEARIZATION POINT of an environment transition is r.beginTransition() below: the instant the
// epoch advances. Everything before it belongs to the previous network; everything after it - the
// reset body, the transport re-pinning, the re-dialled connections - belongs to the new one. The
// fingerprint is published immediately before it, under the same call, so no reader can observe the
// new environment with the old ownership.
//
// The epoch is claimed BEFORE resetRunAccess is taken. That ordering is the whole point of this
// function's shape: waiting for the lock is exactly the interval in which the transition is
// half-published, and claiming afterwards would leave that interval observable. Claiming first makes
// the wait harmless - a long wait only delays the reset body, and by then the epoch has already told
// every other subsystem to treat the previous network's operations as stale.
func (r *NetworkManager) boundEnvironmentTransitionExported(token transitionToken) {
	if !r.environmentTransitionApplies() {
		return
	}
	if r.logger != nil {
		r.logger.Info("network environment changed, resetting network transports")
	}
	// The epoch was claimed by recomputeNetworkEnvironment, in the same step that published the new
	// fingerprint. Here the body runs and the transition commits, so the network is unstable for
	// exactly the interval between publishing and finishing the reset - however long the lock is
	// contended, and one epoch per logical transition.
	// `token` is the one THIS transition's claim produced, carried from recomputeNetworkEnvironment.
	// Recovering it with Load() here would return whatever claimed last, letting a superseded
	// transition commit ownership belonging to its successor. performTransitionLocked settles only
	// this token, so a superseded transition's completion is ignored exactly as before.
	if !r.transitionOwns(token) {
		return
	}
	r.resetRunAccess.Lock()
	defer r.resetRunAccess.Unlock()
	// Re-checked UNDER the reset lock: acquiring it is precisely the wait during which a newer claim
	// happens, so the check before the lock alone would let a superseded body through.
	if !r.transitionOwns(token) {
		return
	}
	r.performTransitionLocked(r.startedContext(), token, false)
}

// boundEnvironmentTransitionLocked is the inner form for a caller holding resetRunAccess.
func (r *NetworkManager) boundEnvironmentTransitionLocked(ctx context.Context, token transitionToken) {
	if !r.environmentTransitionApplies() {
		return
	}
	if r.logger != nil {
		r.logger.Info("network environment changed, resetting network transports")
	}
	// The epoch was claimed by recomputeNetworkEnvironment, in the same step that published the new
	// fingerprint - NOT here. Claiming again would advance the epoch twice for one logical
	// transition, and a token recovered afterwards would be the wrong one.
	if !r.transitionOwns(token) {
		return
	}
	r.performTransitionLocked(ctx, token, false)
}

// environmentTransitionApplies reports whether a confirmed environment change should be bounded now.
//
// Gated on startedCtx rather than on the old environment value: NetworkEnvironment is a hash for
// which 0 is a real, representable fingerprint, so "old == 0" cannot distinguish a first observation
// from a genuine transition. startedCtx is nil until Start and cancelled by Close, which is the
// lifecycle fact that actually distinguishes them - and the cancellation check also keeps a timer
// that fires during shutdown from starting a reset the manager is already tearing down.
func (r *NetworkManager) environmentTransitionApplies() bool {
	if r.startedContext() == nil {
		return false
	}
	if r.startedContext().Err() != nil {
		return false
	}
	return true
}

func formatEnvironmentValues(values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	return "[" + strings.Join(values, " ") + "]"
}
