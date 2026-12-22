package oomkiller

// The explicit iOS NetworkExtension footprint ladder (JJB-IOS-IDLE-01) and its
// separation from the Go runtime soft limit.

import (
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

func TestNetworkExtensionFootprintLadderBoundaries(t *testing.T) {
	const mib = uint64(1024 * 1024)
	timer := &adaptiveTimer{
		timerConfig:     timerConfig{policyMode: policyModeNetworkExtension},
		limitThresholds: canonicalNetworkExtensionPolicy.thresholds(),
	}

	require.True(t, timer.belowResume(memorySample{usage: 23*mib - 1}),
		"one byte below the resume line is still below it")
	require.False(t, timer.belowResume(memorySample{usage: 23 * mib}),
		"the resume line is inclusive")

	cases := []struct {
		name    string
		current pressureState
		usage   uint64
		want    pressureState
	}{
		{"one byte below armed", pressureStateNormal, 30*mib - 1, pressureStateNormal},
		{"exactly armed", pressureStateNormal, 30 * mib, pressureStateArmed},
		{"one byte below trigger", pressureStateNormal, 40*mib - 1, pressureStateArmed},
		{"exactly trigger", pressureStateNormal, 40 * mib, pressureStateTriggered},
		{"triggered holds above the exit line", pressureStateTriggered, 39 * mib, pressureStateTriggered},
		{"triggered holds exactly at the 35 MiB exit line", pressureStateTriggered, 35 * mib, pressureStateTriggered},
		{"triggered exits one byte below the exit line to armed", pressureStateTriggered, 35*mib - 1, pressureStateArmed},
		{"triggered is armed at 31 MiB after cheap cleanup", pressureStateTriggered, 31 * mib, pressureStateArmed},
		{"triggered is armed at the 30 MiB warning line", pressureStateTriggered, 30 * mib, pressureStateArmed},
		{"triggered exits below the armed line", pressureStateTriggered, 30*mib - 1, pressureStateNormal},
		{"armed retriggers at 40 MiB", pressureStateArmed, 40 * mib, pressureStateTriggered},
		{"armed falls below resume", pressureStateArmed, 23*mib - 1, pressureStateNormal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			timer.state = tc.current
			require.Equal(t, tc.want, timer.nextState(memorySample{usage: tc.usage}))
		})
	}

	// Rapid 29<->30 oscillation does not create a new state tier: 29 normal, 30 armed.
	timer.state = pressureStateNormal
	for range 5 {
		timer.state = timer.nextState(memorySample{usage: 29 * mib})
		require.Equal(t, pressureStateNormal, timer.state)
		timer.state = timer.nextState(memorySample{usage: 30 * mib})
		require.Equal(t, pressureStateArmed, timer.state)
	}

	// The 35 MiB exit is independent of the 30 MiB Warning line: it preserves the
	// old 5 MiB hysteresis width below the 40 MiB trigger.
	require.Equal(t, uint64(35*1024*1024), uint64(networkExtensionCrisisExitThreshold))
	require.Less(t, timer.limitThresholds.armed, uint64(networkExtensionCrisisExitThreshold))
	require.Less(t, uint64(networkExtensionCrisisExitThreshold), timer.limitThresholds.trigger)
}

func TestNetworkExtensionTimerGetsTheExplicitLadder(t *testing.T) {
	config, err := buildTimerConfig(
		option.OOMKillerServiceOptions{},
		canonicalNetworkExtensionPolicy.memoryLimit(),
		policyModeNetworkExtension,
		false,
	)
	require.NoError(t, err)

	timer := newAdaptiveTimer(
		log.NewNOPFactory().Logger(),
		nil, nil, nil, nil,
		new(atomic.Uint32),
		config,
	)
	require.Equal(t, pressureThresholds{
		trigger: 40 * 1024 * 1024,
		armed:   30 * 1024 * 1024,
		resume:  23 * 1024 * 1024,
	}, timer.limitThresholds)
	require.Equal(t, uint64(50*1024*1024), timer.memoryLimit,
		"the growth-prediction base stays the 50 MiB budget")
	require.Equal(t, uint64(40*1024*1024), canonicalNetworkExtensionPolicy.runtimeMemoryLimit())
	require.Equal(t, uint64(40*1024*1024), RuntimeMemoryLimit(timer.memoryLimit))
	require.Equal(t, uint64(30*1024*1024), timer.limitThresholds.armed,
		"the armed footprint threshold is no longer the Go runtime soft limit")
}
