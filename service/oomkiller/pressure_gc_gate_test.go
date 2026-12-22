package oomkiller

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// newPressureGCGateProbe is the original M16 counterexample shape: 46 MiB, five connections,
// zero Go-reclaimable pages, and a forced-GC stub that does not move the footprint. It runs the
// ordinary 46 MiB poll (one crisis edge), then returns with that baseline action already recorded.
func newPressureGCGateProbe(t *testing.T) (*zeroIdleFixture, *adaptiveTimer, *atomic.Int32) {
	t.Helper()
	host := newZeroIdleFixture(t, 46)
	host.conns.count.Store(5)
	timer := host.adaptiveTimer
	timer.minInterval = time.Hour
	timer.maxInterval = time.Hour
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }
	timer.start(nil)
	t.Cleanup(func() { timer.stop() })
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	return host, timer, &forced
}

func pressureGCWaitIdle(t *testing.T, timer *adaptiveTimer) {
	t.Helper()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
}

func pressureGCNotifyAndWait(t *testing.T, host *zeroIdleFixture, timer *adaptiveTimer) {
	t.Helper()
	host.advance(4 * time.Second)
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
}

func pressureGCNumbers(timer *adaptiveTimer) (strikes uint8, level pressureState, watermark uint64) {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.pressureGCNoYield, timer.pressureGCLevel, timer.pressureGCWatermark
}

// TestPressureCallbackNoYieldGCIsBoundedAtSameHighEpisode is the exact M16 §3 dynamic regression:
// four notifyPressure callbacks at a fixed 46 MiB/5 connections/no reclaimable pages, each after
// the previous executor is idle, may force only the first emergency GC. The unchanged high-pressure
// episode then suppresses the forced runtime layer while still recording each pressure pass and
// keeping its cache/Critical publication behavior.
func TestPressureCallbackNoYieldGCIsBoundedAtSameHighEpisode(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline,
		"four pressure callbacks at an unchanged zero-yield high episode must make one emergency GC, not four")

	snapshot := host.observer.snapshot(*host.clock)
	require.EqualValues(t, 4, snapshot.PressureActions, "each pressure callback is still a pressure action record")
	require.Len(t, snapshot.Recent, 5, "initial crisis + four pressure actions")
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[0].Kind)
	require.Equal(t, "crisis", snapshot.Recent[0].GC, "the threshold crisis GC is classified separately from pressure")
	records := make([]reclaimActionRecord, 0, 4)
	for _, record := range snapshot.Recent {
		if record.Kind == reclaimActionKindPressure {
			records = append(records, record)
		}
	}
	require.Len(t, records, 4)
	require.Equal(t, "pressure", records[0].GC, "the first emergency pressure GC is classified in the report")
	require.Contains(t, records[0].Stage, "cache+gc")
	for index := 1; index < len(records); index++ {
		require.Empty(t, records[index].GC, "a suppressed pressure pass must not claim to have run a GC")
		require.True(t, strings.Contains(records[index].Stage, "gc suppressed"), "stage=%q", records[index].Stage)
	}
	strikes, level, watermark := pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes)
	require.Equal(t, pressureStateTriggered, level)
	require.Equal(t, uint64(46*1024*1024), watermark)
}

// TestPressureGCGateReopensAfterDowngradeAndWorseMeasurement covers the two pressure-state
// re-arm paths. A valid downgrade leaves Triggered and clears the no-yield gate. Separately, a
// worse measured footprint in the SAME Triggered level exceeds the no-yield watermark and also
// clears it. Both then accept the next pressure callback's emergency GC.
func TestPressureGCGateReopensAfterDowngradeToArmed(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)

	host.setUsage(32) // Triggered -> Armed; cooldown still covers the idle ladder
	host.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	strikes, _, _ := pressureGCNumbers(timer)
	require.Zero(t, strikes, "leaving the suppressed pressure level must clear the no-yield gate")
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(), "a pressure callback after a downgrade must regain its emergency GC")
}

func TestPressureGCGateReopensOnWorseSameLevelFootprint(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)

	host.setUsage(50) // still Triggered, but materially worse than the 46 MiB no-yield watermark
	host.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	require.Equal(t, baseline+1, forced.Load(), "the threshold poll itself must not add a pressure GC")
	strikes, _, _ := pressureGCNumbers(timer)
	require.Zero(t, strikes, "a worse valid footprint must clear the no-yield gate even at the same level")
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(), "worsening pressure must restore first-response priority")
}

// TestPressureGCGateReopensOnUnmeasuredSample: a missing footprint makes the previous no-yield
// conclusion unverifiable. It clears the gate rather than silencing the next emergency callback.
func TestPressureGCGateReopensOnUnmeasuredSample(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)

	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 46 * 1024 * 1024, footprintUnavailable: true}
	}
	host.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer),
		"an unmeasured sample keeps the last-safe Triggered level")
	strikes, _, _ := pressureGCNumbers(timer)
	require.Zero(t, strikes, "a missing measurement must not sustain the old no-yield suppression")
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(), "a pressure callback after a missing measurement must be re-evaluated")
}

// TestPressureGCGateUsesReclaimablePagesAndRealSuccess: the gate is only for a no-yield episode.
// If the runtime reports reclaimable pages again, the next pressure callback is allowed even
// without a level change. A measured meaningful gain clears the gate, so the following pressure
// callback at the same level is allowed again before a later no-yield pass re-arms the bound.
func TestPressureGCGateUsesReclaimablePagesAndRealSuccess(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)

	// New evidence: the runtime now has reclaimable pages. The same level/watermark is no longer
	// a settled no-yield conclusion.
	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	beforePages := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforePages+1, forced.Load(), "reclaimable Go pages must reopen the pressure-GC gate")
	strikes, _, _ := pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes, "that attempt still had no footprint gain, so it becomes the new bounded no-yield strike")

	// A measured gain is real success, not a no-yield strike: the same pressure level may run the
	// next pressure callback again without any polling transition.
	timer.freeOSMemory = func() {
		forced.Add(1)
		host.setUsage(44)
	}
	beforeSuccess := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeSuccess+1, forced.Load())
	strikes, _, _ = pressureGCNumbers(timer)
	require.Zero(t, strikes, "a measured gain clears the pressure no-yield gate")
	beforeAfterSuccess := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeAfterSuccess+1, forced.Load(), "a successful same-episode pressure GC keeps the next response available")
}

// TestPressureGCGateExplicitPostCloseReevaluates: an explicit post-close obligation never goes
// through the pressure-only gate. Its runtime layer runs, is reported as an explicit GC, and
// clears the pressure no-yield gate so the next pressure callback is re-evaluated with a fresh
// emergency response rather than inheriting the old suppression.
func TestPressureGCGateExplicitPostCloseReevaluates(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)
	beforeExplicit := host.observer.snapshot(*host.clock).Actions

	require.True(t, timer.requestPostCloseReclaim())
	host.advance(timer.minInterval)
	host.poll()
	snapshot := waitForReclaimActions(t, timer, host.observer, host.clock, beforeExplicit+1)
	require.Greater(t, forced.Load(), baseline+1, "the explicit pass must still run its forced GC despite pressure suppression")
	require.Zero(t, pressureGCNumbersOnly(t, timer), "an actual explicit GC clears the pressure no-yield gate")
	require.Len(t, snapshot.Recent, 6)
	explicit := snapshot.Recent[len(snapshot.Recent)-1]
	require.Equal(t, reclaimActionKindPostClose, explicit.Kind)
	require.Equal(t, "explicit", explicit.GC)

	beforePressure := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforePressure+1, forced.Load(), "pressure must respond again after the explicit obligation re-evaluated the episode")
}

// TestPressureGCGateStartsFreshForNextTimerGeneration: stop/start carries the timer state across a
// reload, but the no-yield gate is deliberately transient. A new generation gets a fresh first
// emergency response instead of inheriting the previous generation's suppression.
func TestPressureGCGateStartsFreshForNextTimerGeneration(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer), "sanity: the old generation is suppressed")

	carried := timer.stop()
	replacement := newAdaptiveTimer(timer.logger, timer.network, timer.connections, timer.cacheFile, timer.recorder, timer.pressure, timer.timerConfig)
	replacement.readUsage = timer.readUsage
	replacement.sampleFunc = timer.sampleFunc
	replacement.runtimeReclaimable = timer.runtimeReclaimable
	replacement.freeOSMemory = timer.freeOSMemory
	replacement.start(&carried)
	t.Cleanup(func() { replacement.stop() })
	require.Zero(t, pressureGCNumbersOnly(t, replacement), "the new timer generation must start with an empty no-yield ledger")
	beforeNotify := forced.Load()
	replacement.notifyPressure()
	pressureGCWaitIdle(t, replacement)
	require.Equal(t, beforeNotify+1, forced.Load(), "the first emergency pressure callback of a new generation must force its GC")
}

func pressureGCNumbersOnly(t *testing.T, timer *adaptiveTimer) uint8 {
	t.Helper()
	strikes, _, _ := pressureGCNumbers(timer)
	return strikes
}

// TestReclaimReportNamesNaturalRuntimeGC completes the report classification contract: an idle
// runtime layer is "natural", an explicit post-close GC is "explicit", and the pressure cases are
// asserted in the bounded-episode test. The same value is present in the exported metadata.
func TestReclaimReportNamesNaturalRuntimeGC(t *testing.T) {
	fixture, observer, clock := newObservedTimer(t)
	fixture.setUsage(33)
	fixture.release()
	snapshot := observer.snapshot(*clock)
	require.Len(t, snapshot.Recent, 1)
	record := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindIdle, record.Kind)
	require.Equal(t, reclaimLayerRuntime, record.Stage)
	require.Equal(t, "natural", record.GC)

	document, ok := observer.metadata(*clock).(map[string]any)
	require.True(t, ok)
	recent, ok := document["recent"].([]any)
	require.True(t, ok)
	require.Len(t, recent, 1)
	entry, ok := recent[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "natural", entry["gc"])
}
