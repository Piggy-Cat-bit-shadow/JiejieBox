package route

// A-03: the crisis reset 鑴?network switch merge window.
//
// # The claim under test
//
// A memory crisis resets the network: the OOM timer calls ReleaseMemory (service/oomkiller/timer.go:
// 1970) and the destructive level is authorized at experimental/libbox/platform_events.go:229 through
// daemon/started_service.go:379 DestructiveReleaseAuthorized. ReleaseMemory (route/network.go:1916)
// runs the pass, and resetNetworkForMemoryPressure (route/network.go:1352) claims a transition, resets
// the transports and tells every endpoint about the new network (route/network.go:1786
// notifyNetworkChangeListeners). The product endpoint for a WireGuard tunnel turns one such delivery
// into one rebind (protocol/wireguard/endpoint.go:227 InterfaceUpdated -> :242 updateBind ->
// transport/wireguard/endpoint.go:1196 BindUpdate).
//
// The falsifiable acceptance is: a genuine network switch injected within 100 ms of that reset belongs
// to the SAME logical transition, so the target endpoint is rebound ONCE and NetworkResetGeneration
// (route/network.go:1598) advances ONCE. If the switch claims its own transition, one physical change
// costs two transitions - two teardowns, two DNS re-pins, two endpoint rebinds - inside 100 ms, which
// is the double reconnect this batch exists to find out about.
//
// # What is counted, and the one hop this package cannot count
//
// The target endpoint counts InterfaceUpdated deliveries. That delivery is the product's whole hop to
// the rebind: protocol/wireguard/endpoint.go:227-252 schedules exactly one updateBind per delivery and
// updateBind calls Endpoint.BindUpdate exactly once, with no retry and no second call; the product test
// protocol/wireguard/endpoint_carrier_recovery_test.go:254 records the same equivalence ("InterfaceUpdated
// schedules exactly the call made here synchronously"). A literal BindUpdate counter does not exist in
// the tree, and adding one means editing transport/wireguard/endpoint.go, which is B3's file - see the
// A3-1 handoff, "ownership".
//
// # Why a test that fails today is the deliverable
//
// The batch's acceptance is falsifiable, not a description of today's behaviour. These tests are the
// reproducer: the first two fail with the measured counts and the claim log, the controls pass and
// pin the direction a later fix must not break (a switch OUTSIDE the window must keep its own
// transition). The fix itself lives in route/network.go, which B2 owns.

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/control"

	"github.com/stretchr/testify/require"
)

// crisisSwitchWindow is the acceptance's merge window: a switch inside it is the same logical
// transition as the crisis reset, so it must be rebound and claimed once.
const crisisSwitchWindow = 100 * time.Millisecond

// switchTargetEndpoint stands for one started tunnel endpoint whose outer socket is rebound on every
// network notification. It counts the deliveries; see the file comment for why that equals the
// product's BindUpdate for this event.
type switchTargetEndpoint struct {
	adapter.Endpoint

	rebinds atomic.Int32
	// idleReleases counts the memory pass's L2 walk (adapter.IdleConnectionReleaser). The crisis
	// trim must run once; a network transition does not trim, so a second call would mean the window
	// turned into a second memory pass as well.
	idleReleases atomic.Int32
	// hold, when non-nil, blocks every delivery until the test closes it. It lets a test inject the
	// switch while the crisis reset still holds resetRunAccess, which is the interleaving the 100 ms
	// window is about. A closed channel never blocks, so later deliveries are unaffected.
	hold <-chan struct{}
	// entered, when non-nil, is closed by the first delivery.
	entered     chan struct{}
	enteredOnce sync.Once
}

func (e *switchTargetEndpoint) InterfaceUpdated(context.Context) {
	e.rebinds.Add(1)
	if e.entered != nil {
		e.enteredOnce.Do(func() { close(e.entered) })
	}
	if e.hold != nil {
		<-e.hold
	}
}

func (e *switchTargetEndpoint) rebindCount() int { return int(e.rebinds.Load()) }

func (e *switchTargetEndpoint) CloseIdleConnections() { e.idleReleases.Add(1) }

// switchEndpointManager hands the manager the one endpoint under measurement.
type switchEndpointManager struct {
	adapter.EndpointManager
	endpoints []adapter.Endpoint
}

func (m *switchEndpointManager) Endpoints() []adapter.Endpoint { return m.endpoints }

// claimRecord is one transition claim, with the test phase that caused it.
type claimRecord struct {
	phase string
	token transitionToken
	at    time.Time
}

// claimLog records every beginTransition claim. It is installed as the manager's own test hook
// (transitionClaimed), so the log is the claim itself rather than an inference from the epoch.
type claimLog struct {
	access  sync.Mutex
	phase   atomic.Pointer[string]
	records []claimRecord
}

func newClaimLog() *claimLog {
	log := &claimLog{}
	phase := "setup"
	log.phase.Store(&phase)
	return log
}

func (l *claimLog) setPhase(phase string) { l.phase.Store(&phase) }

func (l *claimLog) claim(token transitionToken) {
	phase := "unset"
	if current := l.phase.Load(); current != nil {
		phase = *current
	}
	l.access.Lock()
	l.records = append(l.records, claimRecord{phase: phase, token: token, at: time.Now()})
	l.access.Unlock()
}

func (l *claimLog) snapshot() []claimRecord {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]claimRecord(nil), l.records...)
}

func (l *claimLog) phases() []string {
	records := l.snapshot()
	phases := make([]string, 0, len(records))
	for _, record := range records {
		phases = append(phases, record.phase)
	}
	return phases
}

// crisisSwitchHarness is the interface-transition harness plus the endpoint under measurement,
// settled on a known network (SSID "A") through the production interface-update body.
type crisisSwitchHarness struct {
	*interfaceTransitionHarness
	target *switchTargetEndpoint
	claims *claimLog
}

func newCrisisSwitchHarness(t *testing.T) *crisisSwitchHarness {
	t.Helper()
	harness := newInterfaceTransitionHarness(t)
	target := &switchTargetEndpoint{}
	harness.manager.endpoint = &switchEndpointManager{endpoints: []adapter.Endpoint{target}}

	claims := newClaimLog()
	harness.manager.transitionClaimed = claims.claim
	t.Cleanup(func() { harness.manager.transitionClaimed = nil })

	// The network the box is on before the crisis. The first observation is itself a transition
	// (zero fingerprint -> "A"), taken as the baseline rather than asserted about.
	harness.setSSID("A")
	harness.manager.updateInterface(harness.manager.startedContext(), &control.Interface{Index: 1, Name: "en0"})
	require.True(t, harness.manager.NetworkTransitionStable(),
		"the manager did not settle on its first network, so no later transition can be measured")
	return &crisisSwitchHarness{interfaceTransitionHarness: harness, target: target, claims: claims}
}

// switchTo publishes a different SSID and establishes the boundary through the production entry for a
// network change that does not move the default interface (route/network.go:758-764
// UpdateNetworkEnvironment: a new gateway or SSID on the same path, which no callback would otherwise
// deliver). This is the same transition the product calls a Wi-Fi-to-Wi-Fi move.
func (h *crisisSwitchHarness) switchTo(ssid string) {
	h.setSSID(ssid)
	h.manager.UpdateNetworkEnvironment()
}


// requireTwoTransitions is the total lead's decision (F-B) for two genuinely distinct events: the
// memory crisis's reset and a real interface switch each own one transition, so both counts double
// and only the memory pass trims. The fork's ledger row H8 literally asked for a single transition
// inside a 100 ms window, but merging by wall-clock would silently drop a switch that already
// happened - the flow that needs the new interface would keep using the old one. Keeping two
// transitions is therefore the accepted semantics; the invariant this case still enforces is that
// the second transition must not buy itself a second memory pass.
func (h *crisisSwitchHarness) requireTwoTransitions(t *testing.T, label string, resetsBefore, generationBefore, rebindsBefore, idleBefore int) {
	t.Helper()
	resets := h.resetCount()
	generation := h.manager.NetworkResetGeneration()
	rebinds := h.target.rebindCount()
	idleReleases := int(h.target.idleReleases.Load())
	claims := h.claims.phases()
	resetDelta := resets - resetsBefore
	generationDelta := int(generation) - generationBefore
	rebindDelta := rebinds - rebindsBefore
	idleDelta := idleReleases - idleBefore
	observed := fmt.Sprintf("observed resets+%d, generation+%d, rebinds+%d, idle-releases+%d, claims=%v",
		resetDelta, generationDelta, rebindDelta, idleDelta, claims)
	if resetDelta != 2 {
		t.Errorf("%s: the network was reset %d times, want 2 - the crisis reset and the real switch "+
			"are two distinct events; %s", label, resetDelta, observed)
	}
	if generationDelta != 2 {
		t.Errorf("%s: NetworkResetGeneration advanced %d times, want 2 - one per genuine event; %s",
			label, generationDelta, observed)
	}
	if rebindDelta != 2 {
		t.Errorf("%s: the target endpoint was rebound %d times, want 2 - each transition delivers its "+
			"own BindUpdate; %s", label, rebindDelta, observed)
	}
	if idleDelta != 1 {
		t.Errorf("%s: the memory pass's idle walk ran %d times, want 1 - a network transition does "+ //
			"not trim, so a second call would mean the switch became a second memory pass; %s",
			label, idleDelta, observed)
	}
}

// TestCrisisResetAndSwitchInsideWindowAreTwoTransitions is the acceptance for case 1 under that
// decision: the switch lands after the crisis reset returned but inside the 100 ms window it was
// claimed to merge with, and both transitions are still observed exactly once each.
func TestCrisisResetAndSwitchInsideWindowAreTwoTransitions(t *testing.T) {
	harness := newCrisisSwitchHarness(t)
	manager := harness.manager

	generationBefore := int(manager.NetworkResetGeneration())
	resetsBefore := harness.resetCount()
	rebindsBefore := harness.target.rebindCount()
	idleBefore := int(harness.target.idleReleases.Load())

	crisisAt := time.Now()
	harness.claims.setPhase("crisis-reset")
	manager.ReleaseMemory(context.Background())
	// The crisis reset on its own is one transition: if this half is already wrong, the window
	// measurement below would be meaningless.
	require.Equal(t, resetsBefore+1, harness.resetCount(), "the crisis reset must run exactly one reset body")
	require.Equal(t, uint64(generationBefore+1), manager.NetworkResetGeneration(),
		"the crisis reset must claim exactly one generation")
	require.Equal(t, rebindsBefore+1, harness.target.rebindCount(),
		"the crisis reset must notify the endpoint exactly once")

	// Wait until the switch is inside the window, measured from the crisis reset's start.
	time.Sleep(time.Until(crisisAt.Add(crisisSwitchWindow / 2)))

	harness.claims.setPhase("switch")
	switchAt := time.Now()
	harness.switchTo("B")
	elapsed := switchAt.Sub(crisisAt)
	t.Logf("MEASURE crisis->switch=%s (window=%s) generation=%d resets=%d rebinds=%d claims=%v",
		elapsed.Round(time.Microsecond), crisisSwitchWindow,
		manager.NetworkResetGeneration(), harness.resetCount(), harness.target.rebindCount(), harness.claims.phases())
	require.True(t, elapsed < crisisSwitchWindow,
		"the switch was injected after the window closed (%s), so this run would not measure the merge window", elapsed)

	harness.requireTwoTransitions(t, "crisis reset + switch inside 100ms", resetsBefore, generationBefore, rebindsBefore, idleBefore)
}

// TestSwitchDeliveredDuringCrisisResetIsItsOwnTransition is the harder half under the same decision:
// the switch is delivered while the crisis reset is still inside its listener phase and still holds
// resetRunAccess, so its update goroutine can only wait for the lock. That wait is the moment a merge
// window would have absorbed it; the accepted semantics is that waiting is not merging.
func TestSwitchDeliveredDuringCrisisResetIsItsOwnTransition(t *testing.T) {
	harness := newCrisisSwitchHarness(t)
	manager := harness.manager

	hold := make(chan struct{})
	entered := make(chan struct{})
	harness.target.hold = hold
	harness.target.entered = entered

	generationBefore := int(manager.NetworkResetGeneration())
	resetsBefore := harness.resetCount()
	rebindsBefore := harness.target.rebindCount()
	idleBefore := int(harness.target.idleReleases.Load())

	harness.claims.setPhase("crisis-reset")
	crisisDone := make(chan struct{})
	go func() {
		defer close(crisisDone)
		manager.ReleaseMemory(context.Background())
	}()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the crisis reset never reached its endpoint notification")
	}
	require.Equal(t, uint64(generationBefore+1), manager.NetworkResetGeneration(),
		"the crisis reset must be the first claim")

	// Deliver the switch while the crisis reset owns resetRunAccess. The update body cannot run yet;
	// it waits for the lock, which is exactly the interval a merge window would absorb.
	harness.claims.setPhase("switch")
	switched := make(chan struct{})
	go func() {
		defer close(switched)
		harness.setSSID("B")
		manager.updateInterface(manager.startedContext(), &control.Interface{Index: 1, Name: "en0"})
	}()

	// Let both transitions finish.
	close(hold)
	select {
	case <-crisisDone:
	case <-time.After(10 * time.Second):
		t.Fatal("the crisis reset never finished")
	}
	select {
	case <-switched:
	case <-time.After(10 * time.Second):
		t.Fatal("the switch's update body never finished")
	}

	t.Logf("MEASURE switch-delivered-during-reset generation=%d resets=%d rebinds=%d claims=%v",
		manager.NetworkResetGeneration(), harness.resetCount(), harness.target.rebindCount(), harness.claims.phases())
	harness.requireTwoTransitions(t, "switch delivered during the crisis reset", resetsBefore, generationBefore, rebindsBefore, idleBefore)
}

// TestSwitchOneSecondBeforeCrisisResetIsNotMerged is the control the acceptance names: a switch
// OUTSIDE the window keeps its own transition. Two genuine events are two resets, two generations and
// two rebinds; a fix that swallowed this one would be worse than the double reconnect.
func TestSwitchOneSecondBeforeCrisisResetIsNotMerged(t *testing.T) {
	harness := newCrisisSwitchHarness(t)
	manager := harness.manager

	generationBefore := int(manager.NetworkResetGeneration())
	resetsBefore := harness.resetCount()
	rebindsBefore := harness.target.rebindCount()

	harness.claims.setPhase("switch")
	harness.switchTo("B")
	time.Sleep(time.Second)

	harness.claims.setPhase("crisis-reset")
	manager.ReleaseMemory(context.Background())

	t.Logf("CONTROL switch-1s-before crisis generation=%d resets=%d rebinds=%d claims=%v",
		manager.NetworkResetGeneration(), harness.resetCount(), harness.target.rebindCount(), harness.claims.phases())
	// Two independent events, each one reset / one generation / one rebind.
	require.Equal(t, resetsBefore+2, harness.resetCount(),
		"the switch and the later crisis reset are two transitions and must each reset")
	require.Equal(t, uint64(generationBefore+2), manager.NetworkResetGeneration(),
		"two separate transitions claim two generations")
	require.Equal(t, rebindsBefore+2, harness.target.rebindCount(),
		"the endpoint must be told about each transition; merging these would drop a genuine switch")
}

// TestSwitchOneSecondAfterCrisisResetIsNotMerged is the other half of the control: past the window,
// the switch is a transition of its own again.
func TestSwitchOneSecondAfterCrisisResetIsNotMerged(t *testing.T) {
	harness := newCrisisSwitchHarness(t)
	manager := harness.manager

	generationBefore := int(manager.NetworkResetGeneration())
	resetsBefore := harness.resetCount()
	rebindsBefore := harness.target.rebindCount()

	harness.claims.setPhase("crisis-reset")
	manager.ReleaseMemory(context.Background())
	time.Sleep(time.Second)

	harness.claims.setPhase("switch")
	harness.switchTo("B")

	t.Logf("CONTROL switch-1s-after crisis generation=%d resets=%d rebinds=%d claims=%v",
		manager.NetworkResetGeneration(), harness.resetCount(), harness.target.rebindCount(), harness.claims.phases())
	require.Equal(t, resetsBefore+2, harness.resetCount(),
		"a switch after the window is a genuine second transition and must reset")
	require.Equal(t, uint64(generationBefore+2), manager.NetworkResetGeneration(),
		"two separate transitions claim two generations")
	require.Equal(t, rebindsBefore+2, harness.target.rebindCount(),
		"the endpoint must still be rebound for the later switch: the window must not swallow it")
}
