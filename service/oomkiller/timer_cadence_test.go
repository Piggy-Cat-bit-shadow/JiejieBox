package oomkiller

import (
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// v0.1.70: stable observation cadence is independent from event-response urgency. Normal and
// Armed both back off 2s -> 4s -> 8s. A single immediate recheck remains available at the
// historical minInterval (100ms canonical) for CloseAll/pressure/action verification.

func newRegularCadenceTimer(pressure *atomic.Uint32) *adaptiveTimer {
	timer := newPressureTestTimer(pressure)
	timer.regularMinInterval = defaultRegularPollMin
	timer.regularMaxInterval = defaultRegularPollMax
	return timer
}

func TestFreshStartAndArmedUseTwoFourEightBackoff(t *testing.T) {
	for _, state := range []pressureState{pressureStateNormal, pressureStateArmed, pressureStateTriggered} {
		pressure := &atomic.Uint32{}
		timer := newRegularCadenceTimer(pressure)
		timer.access.Lock()
		timer.state = state
		timer.currentInterval = 0
		var schedule []time.Duration
		for i := 0; i < 6; i++ {
			schedule = append(schedule, timer.intervalForState())
		}
		timer.access.Unlock()
		want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second, 8 * time.Second, 8 * time.Second}
		for i := range want {
			if schedule[i] != want[i] {
				t.Fatalf("state %v step %d = %v, want %v (schedule %v)", state, i, schedule[i], want[i], schedule)
			}
		}
	}
}

func TestUrgentRecheckGetsFastScheduleButRegularRampRestartsAtTwoSeconds(t *testing.T) {
	pressure := &atomic.Uint32{}
	timer := newRegularCadenceTimer(pressure)
	timer.access.Lock()
	timer.currentInterval = defaultRegularPollMax
	timer.state = pressureStateArmed
	if got := timer.intervalForStateValue(timer.state, false, time.Time{}); got != defaultRegularPollMax {
		t.Fatalf("stable max interval = %v, want %v", got, defaultRegularPollMax)
	}
	timer.resetPollAfterEvent()
	if got := timer.intervalForStateValue(timer.state, false, time.Time{}); got != defaultRegularPollMin {
		t.Fatalf("after urgent event prediction = %v, want regular restart %v", got, defaultRegularPollMin)
	}
	if got := timer.intervalForState(); got != defaultRegularPollMin || timer.currentInterval != defaultRegularPollMin {
		t.Fatalf("first regular interval after urgent recheck = %v, want %v", got, defaultRegularPollMin)
	}
	if got := timer.intervalForState(); got != 4*time.Second {
		t.Fatalf("second regular interval = %v, want 4s", got)
	}
	if got := timer.intervalForState(); got != defaultRegularPollMax {
		t.Fatalf("third regular interval = %v, want 8s", got)
	}
	// The pressure callback's force flag gets one urgent observation and must not pin Armed to
	// 100ms forever. Consuming it returns the regular floor, not minInterval.
	timer.forceMinInterval = true
	if got := timer.intervalForState(); got != defaultRegularPollMin {
		t.Fatalf("after pressure event interval = %v, want %v", got, defaultRegularPollMin)
	}
	if timer.forceMinInterval {
		t.Fatal("pressure fast-poll flag was not consumed")
	}
	timer.access.Unlock()
}

func TestGrowthShortensStableArmedPollingAndStableAdaptsBackToEightSeconds(t *testing.T) {
	pressure := &atomic.Uint32{}
	timer := newPressureTestTimer(pressure)
	timer.regularMinInterval = defaultRegularPollMin
	timer.regularMaxInterval = defaultRegularPollMax
	timer.minInterval = time.Hour // polls are called directly; a live callback must not race this test
	sample := memorySample{usage: 31 << 20, availableKnown: true}
	timer.sampleFunc = func() memorySample { return sample }
	timer.start(nil)
	defer func() {
		timer.timer.Stop()
		timer.timer = nil
	}()

	pollOnce := func(usage uint64) time.Duration {
		sample.usage = usage
		timer.poll()
		timer.access.Lock()
		interval := timer.currentInterval
		timer.access.Unlock()
		return interval
	}
	// 31 MiB is Armed. The first observation starts at 2s; a stable sample doubles to 4s and then 8s.
	if got := pollOnce(31 << 20); got != 2*time.Second {
		t.Fatalf("first Armed poll interval = %v, want 2s", got)
	}
	if got := pollOnce(31 << 20); got != 4*time.Second {
		t.Fatalf("stable Armed second poll interval = %v, want 4s", got)
	}
	if got := pollOnce(31 << 20); got != 8*time.Second {
		t.Fatalf("stable Armed third poll interval = %v, want 8s", got)
	}
	// A meaningful rise while stable Armed resets only the regular cadence to 2s.
	if got := pollOnce((31 << 20) + defaultIdleBenefitFloor); got != 2*time.Second {
		t.Fatalf("growing Armed interval = %v, want 2s", got)
	}
	if got := pollOnce((31 << 20) + defaultIdleBenefitFloor); got != 4*time.Second {
		t.Fatalf("stable after growth interval = %v, want 4s", got)
	}
	if got := pollOnce((31 << 20) + defaultIdleBenefitFloor); got != 8*time.Second {
		t.Fatalf("stable twice after growth interval = %v, want 8s", got)
	}
}

func TestRegularCadenceHourlyCountIsFarBelowLegacyHundredMilliseconds(t *testing.T) {
	const hour = time.Hour
	var elapsed time.Duration
	polls := 0
	// Start at 2s and simulate an unchanged Armed state: 2,4,8,8,...
	for interval := defaultRegularPollMin; elapsed < hour; interval = min(interval*2, defaultRegularPollMax) {
		elapsed += interval
		polls++
	}
	legacy := int(hour / defaultMinInterval)
	if polls > 500 {
		t.Fatalf("regular hourly poll count = %d, expected roughly 450", polls)
	}
	if polls >= legacy/10 {
		t.Fatalf("regular hourly poll count %d not far below legacy %d", polls, legacy)
	}
	t.Logf("regular stable hourly polls=%d vs legacy=%d (%.2f%% fewer); this is poll count, not total device power", polls, legacy, 100*(1-float64(polls)/float64(legacy)))
}

func TestOnlyAppleNetworkExtensionUsesTheNewSteadyCadence(t *testing.T) {
	options := option.OOMKillerServiceOptions{}
	require.NoError(t, json.Unmarshal([]byte(`{"min_interval":"100ms","max_interval":"1s"}`), &options))

	generic, err := buildTimerConfig(options, 100<<20, policyModeMemoryLimit, false)
	require.NoError(t, err)
	timer := newAdaptiveTimer(log.NewNOPFactory().Logger(), nil, nil, nil, nil, &atomic.Uint32{}, generic)
	// Non-Apple configurations retain their explicit min/max ladder. The new v0.1.70 regular
	// fields are zero and newAdaptiveTimer falls back to the configured bounds, never forcing
	// 2s above an explicit 1s maximum.
	require.Zero(t, generic.regularMinInterval)
	require.Zero(t, generic.regularMaxInterval)
	timer.access.Lock()
	var genericSchedule []time.Duration
	for i := 0; i < 6; i++ {
		genericSchedule = append(genericSchedule, timer.intervalForState())
	}
	timer.access.Unlock()
	require.Equal(t, []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, time.Second, time.Second}, genericSchedule)

	// Apple NE ignores operator interval overrides and uses the reviewed 2s -> 4s -> 8s cadence.
	apple, err := buildTimerConfig(options, canonicalNetworkExtensionPolicy.memoryLimit(), policyModeNetworkExtension, false)
	require.NoError(t, err)
	require.Equal(t, defaultRegularPollMin, apple.regularMinInterval)
	require.Equal(t, defaultRegularPollMax, apple.regularMaxInterval)
	appleTimer := newAdaptiveTimer(log.NewNOPFactory().Logger(), nil, nil, nil, nil, &atomic.Uint32{}, apple)
	appleTimer.access.Lock()
	var appleSchedule []time.Duration
	for i := 0; i < 4; i++ {
		appleSchedule = append(appleSchedule, appleTimer.intervalForState())
	}
	appleTimer.access.Unlock()
	require.Equal(t, []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second}, appleSchedule)
}
