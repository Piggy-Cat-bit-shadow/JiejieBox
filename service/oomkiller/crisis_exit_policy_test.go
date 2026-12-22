package oomkiller

// User decision (JJB-IOS-IDLE-01 review:1): the iOS NetworkExtension ladder has an
// explicit 35 MiB crisis-exit / reset-revocation line. It is separate from the 30 MiB
// armed/Warning line and keeps the old 5 MiB hysteresis width below the 40 MiB trigger.

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNetworkExtensionCrisisExitSequence(t *testing.T) {
	timer := &adaptiveTimer{
		timerConfig:     timerConfig{policyMode: policyModeNetworkExtension},
		limitThresholds: canonicalNetworkExtensionPolicy.thresholds(),
	}
	timer.state = pressureStateNormal

	// 40 triggers the crisis; after the cheap phase brings it to 31 the state falls to
	// Armed (Warning), not straight to Normal; rising to 40 again re-enters Triggered.
	timer.state = timer.nextState(idleSample(40))
	require.Equal(t, pressureStateTriggered, timer.state)
	timer.state = timer.nextState(idleSample(31))
	require.Equal(t, pressureStateArmed, timer.state)
	timer.state = timer.nextState(idleSample(40))
	require.Equal(t, pressureStateTriggered, timer.state)
	// 40 -> 31 -> 29 leaves the Warning band and returns to Normal at < 30.
	timer.state = timer.nextState(idleSample(31))
	require.Equal(t, pressureStateArmed, timer.state)
	timer.state = timer.nextState(idleSample(29))
	require.Equal(t, pressureStateNormal, timer.state)
}

func TestNetworkExtensionCrisisCheapPhaseDropTo31RevokesAndBecomesArmed(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 40)
	fixture.adaptiveTimer.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	fixture.adaptiveTimer.state = pressureStateTriggered
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.cacheTrims.Add(1)
		fixture.usage.Store(31 * 1024 * 1024)
		return 4
	}

	fixture.runCrisis(t)

	require.Zero(t, fixture.resets.Load(),
		"31 MiB is below the explicit 35 MiB crisis-exit line: the network reset is revoked")
	require.Equal(t, int32(1), fixture.cacheTrims.Load(), "the cheap cache layer still ran once")
	require.Equal(t, int32(1), fixture.collections.Load(), "one collection made the drop measurable")
	fixture.adaptiveTimer.state = fixture.adaptiveTimer.nextState(idleSample(31))
	require.Equal(t, pressureStateArmed, fixture.adaptiveTimer.state,
		"the next poll publishes Warning/Armed at 31 MiB, not the Critical admission shape")
	// 40 -> 31 -> 40: a fresh 40 MiB peak re-enters Triggered and is evaluated as a
	// fresh crisis. With the cheap phase again bringing it to 31, that reset is revoked
	// too: actual network resets remain zero over both peaks.
	fixture.usage.Store(40 * 1024 * 1024)
	fixture.adaptiveTimer.state = fixture.adaptiveTimer.nextState(idleSample(40))
	require.Equal(t, pressureStateTriggered, fixture.adaptiveTimer.state,
		"a later rise to 40 re-enters Triggered and is evaluated as a fresh crisis")
	fixture.runCrisis(t)
	require.Zero(t, fixture.resets.Load(), "the second 40->31 cheap phase also revokes the reset")

	// 40 -> 31 -> 29: below the Warning line the next poll returns to Normal.
	fixture.adaptiveTimer.state = fixture.adaptiveTimer.nextState(idleSample(31))
	require.Equal(t, pressureStateArmed, fixture.adaptiveTimer.state)
	fixture.adaptiveTimer.state = fixture.adaptiveTimer.nextState(idleSample(29))
	require.Equal(t, pressureStateNormal, fixture.adaptiveTimer.state)
}

func TestNetworkExtensionCrisisAt35StillKeepsTheReset(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 40)
	fixture.adaptiveTimer.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	fixture.adaptiveTimer.state = pressureStateTriggered
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.cacheTrims.Add(1)
		fixture.usage.Store(35 * 1024 * 1024)
		return 4
	}

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load(),
		"exactly 35 MiB is still on the crisis side of the exit line; the reset proceeds")
}
