package route

import (
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/control"

	"github.com/stretchr/testify/require"
)

// ONE platform event, ONE transition epoch.
//
// # The defect this pins
//
// A platform handover reaches this package as one interface notification. notifyInterfaceUpdate
// claims the transition at that instant - deliberately, so the network is marked unstable before the
// update goroutine can be blocked on the reset lock - and updateInterface then re-observes the
// environment, which claimed a SECOND time when the gateway/SSID fingerprint had moved with the same
// event. Both claims advance the reset epoch and fan out to the runtime coordinator, so one physical
// handover published two epochs, two coordinator advances and two ownership claims, while only one
// reset body ran.
//
// The comments on beginTransition, recomputeNetworkEnvironment and updateInterface all state the
// invariant that is violated here: "one logical transition still costs exactly one epoch". The
// existing coalescing test could not see it because it read its epoch baseline AFTER the notification
// had already claimed, so its "+1" was measuring the second claim.
//
// # What must NOT change
//
// Two real events are still two transitions: a crisis reset followed by a handover is a reset plus a
// handover, not one of them. The fix therefore reuses the notification's token for the environment
// recompute of the SAME event; it must never merge two events into one epoch by time.

// settleInterfaceTransition waits for the manager to publish a stable network again.
func settleInterfaceTransition(t *testing.T, harness *interfaceTransitionHarness) {
	t.Helper()
	require.Eventually(t, func() bool {
		return harness.manager.NetworkTransitionStable()
	}, 5*time.Second, 5*time.Millisecond, "the transition never settled")
}

// TestPlatformHandoverClaimsOneEpoch is the reproduction: a new default interface and a moved
// fingerprint delivered by the monitor's callback.
func TestPlatformHandoverClaimsOneEpoch(t *testing.T) {
	harness := newInterfaceTransitionHarness(t)
	harness.setSSID("A")
	harness.manager.updateNetworkEnvironment()
	settleInterfaceTransition(t, harness)

	generationBefore := harness.manager.NetworkResetGeneration()
	resetsBefore := harness.resetCount()

	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 2, Name: "en1"}
	harness.manager.networkInterfaces.Store([]adapter.NetworkInterface{{
		Interface: control.Interface{Index: 2, Name: "en1"},
		Type:      C.InterfaceTypeWIFI,
		Gateways:  []netip.Addr{netip.MustParseAddr("198.51.100.1")},
	}})
	harness.setSSID("B")
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 2, Name: "en1"}, 0)
	settleInterfaceTransition(t, harness)

	require.EqualValues(t, 1, harness.manager.NetworkResetGeneration()-generationBefore,
		"one platform handover advanced the reset epoch %d times. The notification and the "+
			"environment recompute both claimed the same physical event, so every epoch "+
			"consumer and the runtime coordinator saw two transitions where there was one",
		harness.manager.NetworkResetGeneration()-generationBefore)
	require.Equal(t, resetsBefore+1, harness.resetCount(),
		"one platform handover must run exactly one reset body")
}

// TestPlatformHandoverStillResetsWhenTheFingerprintDoesNotMove is the control: the notification's
// token must still drive the reset when only the interface moved.
func TestPlatformHandoverStillResetsWhenTheFingerprintDoesNotMove(t *testing.T) {
	harness := newInterfaceTransitionHarness(t)
	harness.setSSID("A")
	harness.manager.updateNetworkEnvironment()
	settleInterfaceTransition(t, harness)

	generationBefore := harness.manager.NetworkResetGeneration()
	resetsBefore := harness.resetCount()

	// The SSID and the gateway both stay as they were: the interface is renamed and re-indexed but
	// the environment fingerprint does not move, so the pending interface reset is the only reason.
	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 2, Name: "en1"}
	harness.manager.networkInterfaces.Store([]adapter.NetworkInterface{{
		Interface: control.Interface{Index: 2, Name: "en1"},
		Type:      C.InterfaceTypeWIFI,
		Gateways:  []netip.Addr{netip.MustParseAddr("192.0.2.1")},
	}})
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 2, Name: "en1"}, 0)
	settleInterfaceTransition(t, harness)

	require.EqualValues(t, 1, harness.manager.NetworkResetGeneration()-generationBefore)
	require.Equal(t, resetsBefore+1, harness.resetCount(),
		"an interface change that did not move the fingerprint must still reset once")
}

// TestTwoRealEventsStillCostTwoEpochs pins the half that must NOT be collapsed.
//
// A crisis reset and a platform handover are two different physical events. The handover's
// notification claims its own transition while the crisis token is still the live one, so the two
// epochs are separate; reusing the notification's token for the environment recompute must not
// merge them.
func TestTwoRealEventsStillCostTwoEpochs(t *testing.T) {
	harness := newInterfaceTransitionHarness(t)
	harness.setSSID("A")
	harness.manager.updateNetworkEnvironment()
	settleInterfaceTransition(t, harness)

	generationBefore := harness.manager.NetworkResetGeneration()
	resetsBefore := harness.resetCount()

	// The crisis reset is the first real event.
	harness.manager.ResetNetwork(harness.manager.startedContext())
	generationAfterCrisis := harness.manager.NetworkResetGeneration()
	resetsAfterCrisis := harness.resetCount()
	require.EqualValues(t, 1, generationAfterCrisis-generationBefore,
		"the crisis reset must cost exactly one epoch")
	require.Equal(t, resetsBefore+1, resetsAfterCrisis,
		"the crisis reset must run exactly one reset body")

	// The platform handover is the second, while the crisis transition is still recent.
	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 2, Name: "en1"}
	harness.manager.networkInterfaces.Store([]adapter.NetworkInterface{{
		Interface: control.Interface{Index: 2, Name: "en1"},
		Type:      C.InterfaceTypeWIFI,
		Gateways:  []netip.Addr{netip.MustParseAddr("198.51.100.1")},
	}})
	harness.setSSID("B")
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 2, Name: "en1"}, 0)
	settleInterfaceTransition(t, harness)

	require.EqualValues(t, 1, harness.manager.NetworkResetGeneration()-generationAfterCrisis,
		"the handover after the crisis is a second real event and must cost its own single epoch")
	require.Equal(t, resetsAfterCrisis+1, harness.resetCount(),
		"the handover after the crisis must run its own single reset body")
}
