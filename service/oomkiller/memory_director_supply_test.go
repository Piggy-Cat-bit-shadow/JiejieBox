package oomkiller

// The memoryDiagnostics offer record already named a closed candidate-offer gate and a
// planner rejection. The remaining ambiguity was a gate-open step that built zero candidates:
// the legacy reason said "no candidate offered ...", and the offer record only had
// candidatesBuilt=0 with no per-provider reason (captured as red-prefix-offer-inventory.log).
//
// These tests drive the real DNS router ledger / the real director step and assert the
// additive Supplies inventory distinguishes: not wired, owner unavailable, empty, below the
// minimum meaningful quantum, and offered. The legacy Decision fields are not changed (the
// legacy-collapse controls in memory_diagnostics_legacy_test.go stay valid).

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func memoryDiagnosticSupplyFor(t *testing.T, offer *MemoryDiagnosticOffer, provider string) MemoryDiagnosticSupply {
	t.Helper()
	for _, supply := range offer.Supplies {
		if supply.Provider == provider {
			return supply
		}
	}
	t.Fatalf("offer has no supply row for %q", provider)
	return MemoryDiagnosticSupply{}
}

// memoryDirectorGateOpenStep drives the real director step under the timer lock with all
// time-based gate conditions cleared. The caller supplies the footprint and DNS stats
// snapshot the poll would have taken; state is sustained Triggered and not the trigger edge.
// A footprint below the 40 MiB trigger exercises the hysteresis band, above it the
// excess-driven branch.
func memoryDirectorGateOpenStep(t *testing.T, timer *adaptiveTimer, usageBytes uint64, stats adapter.MemoryCacheStats) MemoryDirectorDecision {
	t.Helper()
	timer.access.Lock()
	timer.state = pressureStateTriggered
	timer.lastRelease = time.Time{}
	timer.idleCooldownUntil = time.Time{}
	decision := timer.memoryDirectorStepLocked(memorySample{usage: usageBytes}, 5,
		pressureStateTriggered, false, stats)
	timer.access.Unlock()
	return decision
}

func latestMemoryDiagnosticOffer(t *testing.T, observer *MemoryDiagnosticObserver) *MemoryDiagnosticOffer {
	t.Helper()
	event := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventOffer)
	require.NotNil(t, event.Offer)
	return event.Offer
}

func TestMemoryDiagnosticsOfferSupplyNamesEmptyDNSLedger(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 10)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	host.router.TrimMemoryCache(0)
	require.Zero(t, host.router.MemoryCacheStats().UsedBytes)

	decision := memoryDirectorGateOpenStep(t, host.adaptiveTimer, 46<<20, host.router.MemoryCacheStats())
	require.Equal(t, MemoryDirectorDecisionStop, decision.Kind)
	offer := latestMemoryDiagnosticOffer(t, observer)
	require.True(t, offer.Offered, "the gate itself is open")
	require.Zero(t, offer.CandidatesBuilt)

	dns := memoryDiagnosticSupplyFor(t, offer, "dns")
	require.True(t, dns.Wired)
	require.Zero(t, dns.Offered)
	require.Equal(t, memoryDirectorSupplyReasonEmpty, dns.Reason)

	flow := memoryDiagnosticSupplyFor(t, offer, "flow")
	require.False(t, flow.Wired, "this fixture has no flow observation provider")
	require.Equal(t, memoryDirectorSupplyReasonNotWired, flow.Reason)

	tun := memoryDiagnosticSupplyFor(t, offer, "tun")
	require.False(t, tun.Wired)
	require.Equal(t, memoryDirectorSupplyReasonNotWired, tun.Reason)
}

func TestMemoryDiagnosticsOfferSupplyNamesSmallBandDNSAsOneWholeLedgerAction(t *testing.T) {
	// The real dns.Router ledger after one small answer is far below the 512 KiB quantum
	// floor. The band candidate asks for the whole ledger in ONE action (quantum floor), so
	// the supply row is offered with that estimate; after it executes the ledger is empty.
	host := newMemoryDirectorHostFixture(t, 1)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	stats := host.router.MemoryCacheStats()
	require.True(t, stats.Available)
	require.Greater(t, stats.UsedBytes, int64(0))
	require.Less(t, stats.UsedBytes, int64(2*memoryDirectorDNSCacheMinStepBytes),
		"the fixture ledger must be smaller than twice the floor")

	decision := memoryDirectorGateOpenStep(t, host.adaptiveTimer, 39<<20, stats)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	offer := latestMemoryDiagnosticOffer(t, observer)
	require.True(t, offer.Offered)
	require.Equal(t, 1, offer.CandidatesBuilt)
	dns := memoryDiagnosticSupplyFor(t, offer, "dns")
	require.True(t, dns.Wired)
	require.Equal(t, memoryDirectorSupplyReasonOffered, dns.Reason)
	require.Equal(t, 1, dns.Offered)
	require.Equal(t, uint64(stats.UsedBytes), dns.EstimateBytes)
	require.Zero(t, dns.TargetBytes)

	host.waitDirectorExecuted(t)
	after := host.router.MemoryCacheStats()
	require.Zero(t, after.UsedBytes, "the one band action really emptied the real ledger")

	// The next observation consumes that real receipt: no DNS candidate is offered (empty),
	// and the actual evicted bytes are the credited amount of this one action.
	decision = memoryDirectorGateOpenStep(t, host.adaptiveTimer, 39<<20, after)
	require.Equal(t, MemoryDirectorDecisionStop, decision.Kind)
	require.True(t, decision.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, decision.Outcome)
	require.Equal(t, uint64(stats.UsedBytes), decision.CreditedBytes)
	offer = latestMemoryDiagnosticOffer(t, observer)
	require.True(t, offer.Offered)
	require.Zero(t, offer.CandidatesBuilt)
	dns = memoryDiagnosticSupplyFor(t, offer, "dns")
	require.Equal(t, memoryDirectorSupplyReasonEmpty, dns.Reason)
}

func TestMemoryDiagnosticsOfferSupplyNamesOfferedDNSWithQuantum(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	stats := host.router.MemoryCacheStats()
	require.Greater(t, stats.UsedBytes, int64(2*memoryDirectorDNSCacheMinStepBytes))

	decision := memoryDirectorGateOpenStep(t, host.adaptiveTimer, 46<<20, stats)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	offer := latestMemoryDiagnosticOffer(t, observer)
	require.True(t, offer.Offered)
	require.Equal(t, 1, offer.CandidatesBuilt)
	dns := memoryDiagnosticSupplyFor(t, offer, "dns")
	require.True(t, dns.Wired)
	require.Equal(t, memoryDirectorSupplyReasonOffered, dns.Reason)
	require.Equal(t, 1, dns.Offered)
	require.Equal(t, decision.Action.EstimateBytes, dns.EstimateBytes)
	require.Equal(t, decision.Action.TargetBytes, dns.TargetBytes)

	// Let the queued director action finish on the real executor before the fixture closes.
	host.waitDirectorExecuted(t)
}

func TestMemoryDiagnosticsOfferSupplyNamesFlowEmptyAndTUNUnavailable(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 1)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	timer := host.adaptiveTimer

	timer.access.Lock()
	timer.memoryDirectorFlowObservations = func() []adapter.FlowObservation { return nil }
	timer.memoryDirectorTUNObservation = func() adapter.TUNMemoryObservation {
		return adapter.TUNMemoryObservation{} // Available=false
	}
	timer.access.Unlock()
	host.router.TrimMemoryCache(0)

	decision := memoryDirectorGateOpenStep(t, timer, 39<<20, host.router.MemoryCacheStats())
	require.Equal(t, MemoryDirectorDecisionStop, decision.Kind)
	offer := latestMemoryDiagnosticOffer(t, observer)
	require.True(t, offer.Offered)

	flow := memoryDiagnosticSupplyFor(t, offer, "flow")
	require.True(t, flow.Wired, "the flow provider is configured")
	require.Equal(t, memoryDirectorSupplyReasonEmpty, flow.Reason)
	require.Zero(t, flow.Offered)

	tun := memoryDiagnosticSupplyFor(t, offer, "tun")
	require.True(t, tun.Wired, "the TUN binding is configured")
	require.Equal(t, memoryDirectorSupplyReasonUnavailable, tun.Reason)
	require.Zero(t, tun.Offered)

	// The DNS row of the same step is the real empty-ledger reason.
	dns := memoryDiagnosticSupplyFor(t, offer, "dns")
	require.Equal(t, memoryDirectorSupplyReasonEmpty, dns.Reason)
}

// The first v0.1.68 report's 24 "no candidate offered" decisions were all Obs.Level=armed at
// ~39.8 MiB. Policy now opens DNS/TUN admission from Armed, so the same shape must reach the
// gate and offer the real DNS holder (and the idle-capacity TUN holder) instead of being
// blocked by the old sustained-Triggered-only state condition. Flow remains Critical-only.
func TestMemoryDiagnosticsOfferArmedGateNowOpensForDNSAndTUN(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()

	decision := host.report(t).LastDecision
	require.Equal(t, resourceguard.LevelArmed, decision.Obs.Level, "Obs.Level is Armed, as in the first report")
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind,
		"DNS is the cheaper Armed-eligible holder")

	offer := latestMemoryDiagnosticOffer(t, observer)
	require.True(t, offer.ReachedGate)
	require.True(t, offer.Offered)
	require.GreaterOrEqual(t, offer.CandidatesBuilt, 1)
	require.NotEmpty(t, offer.GateAttempts)
	require.True(t, offer.GateAttempts[0].Allowed)
	stateCondition := diagCondition(t, offer.GateAttempts[0].Conditions, "state-armed-or-triggered")
	require.True(t, stateCondition.Evaluated)
	require.False(t, stateCondition.Blocked)
	require.Contains(t, stateCondition.Detail, "state=armed")
	dns := memoryDiagnosticSupplyFor(t, offer, "dns")
	require.Equal(t, memoryDirectorSupplyReasonOffered, dns.Reason)
	require.Equal(t, 1, dns.Offered)
	tun := memoryDiagnosticSupplyFor(t, offer, "tun")
	require.Equal(t, memoryDirectorSupplyReasonOffered, tun.Reason)
	require.Equal(t, 1, tun.Offered)
	host.waitDirectorExecuted(t)
}
