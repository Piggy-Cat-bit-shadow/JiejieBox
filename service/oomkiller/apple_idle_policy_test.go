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
		{"triggered holds at 39 MiB", pressureStateTriggered, 39 * mib, pressureStateTriggered},
		{"triggered holds at armed", pressureStateTriggered, 30 * mib, pressureStateTriggered},
		{"triggered exits one byte below armed", pressureStateTriggered, 30*mib - 1, pressureStateNormal},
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
