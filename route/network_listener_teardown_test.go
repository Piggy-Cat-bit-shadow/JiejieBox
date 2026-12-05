package route

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/netcap"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/control"

	"github.com/stretchr/testify/require"
)

// The listener phase of a network change must not outlive the box.
//
// # The leak this pins (g4-llx/NEW-L-01)
//
// notifyNetworkChangeListeners runs every listener on its own goroutine and stops WAITING at
// networkChangeListenerBudget. The budget bounds the TRANSITION; it cannot stop a listener that
// ignores its context. Such a goroutine therefore kept executing InterfaceUpdated - touching the
// transports, the pause manager and the outbound manager that teardown was closing - after the
// phase had already returned and, before this test's change, after the scope had closed.
//
// # What the fix is, and why this test is built the way it is
//
// The phase publishes a done channel; PostStart registers awaitNetworkChangeListeners as the first
// cleanup of the run, which makes it the last to run, i.e. after the resetRunAccess cleanup has
// joined every transition body. What it waits for is exactly the leftover listener goroutines.
//
// The test therefore has to observe three things, in order:
//
//  1. the listener started, then outlived the phase budget (the transition body returned while it
//     was still blocked) - otherwise a fast listener would make the teardown join untestable;
//  2. Close did NOT return while that listener was blocked;
//  3. Close returned only after the listener returned, and the listener's goroutine had finished.
//
// The budget is the one production constant, shrunk for the test: sleeping through the real six
// seconds would make the case unrunnable. Production never writes it.

// blockedListener ignores its context until the test releases it, then records that it finished.
type blockedListener struct {
	adapter.Outbound
	entered  chan struct{}
	released chan struct{}
	exited   chan struct{}
	enter    sync.Once
	exit     sync.Once
}

func newBlockedListener() *blockedListener {
	return &blockedListener{
		entered:  make(chan struct{}),
		released: make(chan struct{}),
		exited:   make(chan struct{}),
	}
}

func (l *blockedListener) InterfaceUpdated(context.Context) {
	l.enter.Do(func() { close(l.entered) })
	<-l.released
	l.exit.Do(func() { close(l.exited) })
}

// TestCloseJoinsAListenerLeftOverFromAnEarlierPhase is the SAME leak one phase later, and it is the
// case the single-phase test in this file cannot see.
//
// The phase budget stops WAITING, it does not stop the goroutine, so a timed-out phase's listeners
// are still running when the transition body returns. A second network change then starts a second
// phase while those leftovers still run: the phases' BODIES do not overlap (resetRunAccess serialises
// them), but their LEFTOVERS do. With a single done slot the second phase overwrote the first one's
// join, and its completion cleared the shared in-flight flag - so teardown read "nothing in flight"
// and returned with the first listener still executing against the transports it was closing.
//
// # Why this shape is deterministic
//
// No sleep orders the two phases: phase one's notify call returns only at the budget, with its
// listener still blocked; phase two's listener is released BEFORE it is notified, so phase two's
// notify call returns only after its own done channel has been closed (and, before the fix, after the
// shared flag has been cleared). Close then runs with exactly one leftover - phase one's listener.
func TestCloseJoinsAListenerLeftOverFromAnEarlierPhase(t *testing.T) {
	originalBudget := networkChangeListenerBudget
	networkChangeListenerBudget = 500 * time.Millisecond
	t.Cleanup(func() { networkChangeListenerBudget = originalBudget })

	harness := newInterfaceTransitionHarness(t)
	// PostStart registers the teardown cleanups under test. The interface monitor is detached for
	// this call so PostStart's initial dispatch cannot start a phase of its own; the two phases
	// below are driven directly.
	harness.manager.interfaceMonitor = nil
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, harness.manager.Start(adapter.StartStatePostStart, scope))

	// Phase one: a listener that ignores its context and outlives the phase budget. notify returns
	// at the budget while the listener is still blocked - that leftover is what teardown must join.
	first := newBlockedListener()
	releasedFirst := false
	defer func() {
		if !releasedFirst {
			close(first.released)
		}
	}()
	harness.manager.outbound = &listenerOutboundManager{outbounds: []adapter.Outbound{first}}
	harness.manager.notifyNetworkChangeListeners(context.Background())
	select {
	case <-first.entered:
	default:
		t.Fatal("the first listener was never told about the transition")
	}

	// Phase two: a second network change while phase one's listener is still blocked. Its listener
	// is released before it starts, so this call returns only once phase two has completed.
	second := newBlockedListener()
	close(second.released)
	harness.manager.outbound = &listenerOutboundManager{outbounds: []adapter.Outbound{second}}
	harness.manager.notifyNetworkChangeListeners(context.Background())
	select {
	case <-second.exited:
	default:
		t.Fatal("the second listener did not finish, so its phase did not complete")
	}

	// Teardown begins now: one phase completed, one leftover still running. Close must wait for the
	// leftover even though the phase it belonged to is not the most recent one.
	closeReturned := make(chan struct{})
	go func() {
		_ = scope.Close()
		close(closeReturned)
	}()
	select {
	case <-closeReturned:
		t.Fatal("Close returned while a listener left over from an earlier phase was still running: " +
			"its work then lands on torn-down transports")
	case <-time.After(150 * time.Millisecond):
	}

	close(first.released)
	releasedFirst = true
	select {
	case <-closeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return after the leftover listener returned")
	}
	select {
	case <-first.exited:
	default:
		t.Fatal("Close returned before the leftover listener's goroutine finished")
	}
}

func TestCloseWaitsForANetworkChangeListenerThatOutlivedThePhaseBudget(t *testing.T) {
	originalBudget := networkChangeListenerBudget
	networkChangeListenerBudget = 500 * time.Millisecond
	t.Cleanup(func() { networkChangeListenerBudget = originalBudget })

	harness := newInterfaceTransitionHarness(t)
	harness.manager.routeObservation = func() netcap.RouteObservation { return netcap.RouteAbsent }

	// PostStart registers the teardown cleanups under test. The interface monitor is detached for
	// this one call so PostStart's initial dispatch does not race the baseline below; it is restored
	// immediately afterwards.
	monitor := harness.manager.interfaceMonitor
	harness.manager.interfaceMonitor = nil
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, harness.manager.Start(adapter.StartStatePostStart, scope))
	harness.manager.interfaceMonitor = monitor

	// The baseline the handover below moves away from.
	harness.setSSID("wifi-A")
	harness.manager.updateNetworkEnvironment()
	require.True(t, harness.manager.NetworkTransitionStable(), "the harness must start settled")

	// The listener is installed only now, so the baseline transition above cannot be what it sees.
	listener := newBlockedListener()
	harness.manager.outbound = &listenerOutboundManager{outbounds: []adapter.Outbound{listener}}

	// A real handover, exactly as the settle tests drive it: a monitor interface no platform list can
	// describe, plus an SSID move, reported through the production notification entry.
	monitor.(*staticInterfaceMonitor).current = &control.Interface{Index: 4242, Name: "rmnet0"}
	harness.setSSID("cellular-B")
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 4242, Name: "rmnet0"}, 0)
	select {
	case <-listener.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the network-change listener was never told about the transition")
	}

	// The phase budget expires while the listener is still blocked. TryLock on resetRunAccess is the
	// join on "the transition body returned": updateInterface holds it for the whole body, including
	// the phase, and releases it before the leftover listener can be mistaken for a running phase.
	require.Eventually(t, func() bool {
		if harness.manager.resetRunAccess.TryLock() {
			harness.manager.resetRunAccess.Unlock()
			return true
		}
		return false
	}, 5*time.Second, 5*time.Millisecond,
		"the transition body never returned, so the phase budget did not expire")
	require.True(t, harness.manager.NetworkTransitionStable(),
		"the generation was published while its listener was still running")

	// Teardown begins now, with the leftover listener still running: this is the window the phase
	// budget leaves behind. Close is started AFTER the transition body returned, so what it joins is
	// exactly the leftover goroutine rather than a running phase.
	closeReturned := make(chan struct{})
	go func() {
		_ = scope.Close()
		close(closeReturned)
	}()

	// Close is now waiting for the listener. It must not return yet.
	select {
	case <-closeReturned:
		t.Fatal("Close returned while a network-change listener that outlived the phase budget was " +
			"still running: its work then lands on torn-down transports")
	case <-time.After(150 * time.Millisecond):
	}

	// Release the listener: Close must then return, and only after the listener's goroutine finished.
	close(listener.released)
	select {
	case <-closeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return after the listener returned")
	}
	select {
	case <-listener.exited:
	default:
		t.Fatal("Close returned before the listener's goroutine finished")
	}
}
