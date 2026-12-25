package oomkiller

// Per-poll MemoryDirector flow observation cost.
//
// The candidate-offer gate requires a sustained Triggered state. In the ordinary Armed /
// Warning band the timer still polls at minInterval (100 ms by default), but the flow
// observation provider (ConnectionManager.FlowObservations: m.access + a slice of every
// tracked connection + one copy-owner lock per connection) is currently called before the
// gate decision on every one of those polls. This test counts the provider calls through
// the real poll path: it must see zero while the previous published pressure is not
// Critical, and must see flow observations again as soon as a poll can be inside the
// Triggered (Critical) band.

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func memoryDirectorCountFlowCalls(t *testing.T, timer *adaptiveTimer) *atomic.Int64 {
	t.Helper()
	calls := &atomic.Int64{}
	timer.access.Lock()
	timer.memoryDirectorFlowObservations = func() []adapter.FlowObservation {
		calls.Add(1)
		return nil
	}
	timer.memoryDirectorFlowSummary = func() adapter.FlowReclaimSummary {
		return adapter.FlowReclaimSummary{OwnerID: 1, Generation: 1}
	}
	timer.access.Unlock()
	return calls
}

func memoryDirectorTimerState(t *testing.T, timer *adaptiveTimer) pressureState {
	t.Helper()
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.state
}

func TestMemoryDirectorSkipsFlowObservationWhileArmed(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	// Empty the DNS ledger so the now-Armed-eligible gate can open without selecting a DNS
	// action/receipt; this test isolates only whether Flow is enumerated in Armed.
	host.router.TrimMemoryCache(0)
	calls := memoryDirectorCountFlowCalls(t, timer)

	// Normal -> Armed at 38 MiB (between the 30 MiB armed line and the 40 MiB trigger).
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	for index := 0; index < 4; index++ {
		host.pollStable()
	}
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.Zero(t, calls.Load(),
		"the ordinary Armed/Warning polls must not scan every tracked connection for a candidate the gate cannot offer")

	// The Armed -> Triggered edge is owned by the crisis pass; the gate rejects the edge anyway.
	host.setUsage(45)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	// Still inside the crisis cooldown: Critical alone is not permission to enumerate flows.
	host.advance(2 * time.Second)
	host.pollStable()
	require.Zero(t, calls.Load(),
		"a Critical poll inside the crisis cooldown must not enumerate flows when the gate cannot open")

	// Once the cooldown has elapsed, a poll in the sustained Critical band samples flows again.
	host.advance(29 * time.Second)
	host.pollStable()
	require.Greater(t, calls.Load(), int64(0),
		"a sustained Critical poll whose gate can open must sample the flow candidates")
}

// A reload may carry a Triggered state into a fresh timer. The fresh timer's pressure atom
// starts zero; start() must publish the carried band immediately so the first reloaded poll
// (previous state already Triggered, so not an edge) still takes the flow observation.
func TestReloadCarriedTriggeredPublishesCriticalForFirstFlowSample(t *testing.T) {
	pressure := &atomic.Uint32{}
	timer := &adaptiveTimer{
		timerConfig: timerConfig{policyMode: policyModeNetworkExtension, minInterval: time.Hour, maxInterval: time.Hour},
		pressure:    pressure,
	}
	timer.start(&timerState{state: pressureStateTriggered})
	t.Cleanup(func() {
		if timer.timer != nil {
			timer.timer.Stop()
		}
	})
	require.Equal(t, uint32(pressureStateTriggered.memoryPressure()), pressure.Load(),
		"the carried Triggered band is visible before the first poll")
}
