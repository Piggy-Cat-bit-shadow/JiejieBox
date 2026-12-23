package oomkiller

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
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
	require.Equal(t, "crisis", snapshot.Recent[0].GCTrigger, "the threshold crisis trigger is classified separately from pressure")
	require.Equal(t, "forced", snapshot.Recent[0].GCMode, "a crisis collection is program-forced")
	records := make([]reclaimActionRecord, 0, 4)
	for _, record := range snapshot.Recent {
		if record.Kind == reclaimActionKindPressure {
			records = append(records, record)
		}
	}
	require.Len(t, records, 4)
	require.Equal(t, "pressure", records[0].GCTrigger, "the first emergency pressure trigger is classified in the report")
	require.Equal(t, "forced", records[0].GCMode, "FreeOSMemory is a forced collection, never a natural GC")
	require.Contains(t, records[0].Stage, "cache+gc")
	for index := 1; index < len(records); index++ {
		require.Empty(t, records[index].GCTrigger, "a suppressed pressure pass must not claim to have run a GC")
		require.Empty(t, records[index].GCMode, "a suppressed pressure pass has no execution mode")
		require.True(t, strings.Contains(records[index].Stage, "gc suppressed"), "stage=%q", records[index].Stage)
	}
	strikes, level, watermark := pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes)
	require.Equal(t, pressureStateTriggered, level)
	require.Equal(t, uint64(46*1024*1024), watermark)
}

// TestPressureGCGateReopensAfterDowngradeAndWorseMeasurement covers the two pressure-state
// re-arm paths. A valid downgrade leaves Triggered and clears the no-yield gate. Separately, only
// a MEANINGFUL rise above the same-level no-yield watermark clears it (hasMeaningfulRise: 10% /
// 16-byte floor). Both then accept the next pressure callback's emergency GC.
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

	host.setUsage(50) // still Triggered; +4 MiB is below the 10% meaningful-rise floor for a 50 MiB reading
	host.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	require.Equal(t, baseline+1, forced.Load(), "the threshold poll itself must not add a pressure GC")
	strikes, _, _ := pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes, "a +4 MiB wobble below the meaningful-rise floor must not clear the gate")
	host.setUsage(56) // +10 MiB is above the 10% / 16-byte meaningful-rise floor
	host.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	strikes, _, _ = pressureGCNumbers(timer)
	require.Zero(t, strikes, "a meaningful worse valid footprint must clear the no-yield gate even at the same level")
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(), "worsening pressure must restore first-response priority")
}

// TestPressureGCGateUnmeasuredSampleGetsOneBoundedRetry: a missing footprint grants one retry for
// the unverifiable reading, but it does not clear the no-yield strike ledger. The retry attempt is
// allowed, then subsequent missing samples stay suppressed because the bounded budget is spent.
func TestPressureGCGateUnmeasuredSampleGetsOneBoundedRetry(t *testing.T) {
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
	used, pending := pressureGCMissingRetryNumbers(timer)
	require.EqualValues(t, 1, strikes, "a missing sample must not clear the existing no-yield strike")
	require.Zero(t, used, "the first missing observation only arms its one bounded retry")
	require.True(t, pending)
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(), "one bounded retry after a missing measurement is allowed")
	strikes, _, _ = pressureGCNumbers(timer)
	used, pending = pressureGCMissingRetryNumbers(timer)
	require.EqualValues(t, 1, strikes, "the bounded retry leaves the no-yield strike ledger intact")
	require.EqualValues(t, 1, used, "its one missing-evidence retry budget is now spent")
	require.False(t, pending)

	for index := 0; index < 3; index++ {
		host.poll()
		pressureGCWaitIdle(t, timer)
		beforeSuppressed := forced.Load()
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, beforeSuppressed, forced.Load(), "sustained missing samples must not refill the retry budget")
	}
}

// TestPressureGCGateUsesReclaimablePagesAndRealSuccess: the gate is only for a no-yield episode.
// A NEW reclaimable reading above the consumed baseline (and the idle floor) reopens it; after
// that attempt is consumed, the same absolute reading is no longer new evidence. A measured
// meaningful gain clears the gate/strike ledger, so the following pressure callback is allowed
// again before a later no-yield pass re-arms the bound.
func TestPressureGCGateUsesReclaimablePagesAndRealSuccess(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)

	// New evidence: the runtime now has reclaimable pages (reading 0 -> floor). Let this very
	// attempt also produce a measured footprint gain, so the success path clears the gate.
	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	timer.freeOSMemory = func() {
		forced.Add(1)
		host.setUsage(44)
	}
	beforePages := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforePages+1, forced.Load(), "reclaimable Go pages must reopen the pressure-GC gate")
	strikes, _, _ := pressureGCNumbers(timer)
	require.Zero(t, strikes, "a measured gain on that attempt clears the pressure no-yield gate")

	// Because the success cleared the gate, the same pressure level may run the next callback
	// again without a polling transition. It now makes no further footprint gain, re-arming one
	// no-yield strike and consuming the current floor reading.
	beforeAfterSuccess := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeAfterSuccess+1, forced.Load(), "a successful same-episode pressure GC keeps the next response available")
	strikes, _, _ = pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes)

	// The absolute reading is the same floor that was just consumed and proved no-yield: not new
	// evidence, so the next callback is suppressed.
	beforeSameReading := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeSameReading, forced.Load(), "the same already-consumed reclaimable reading must not reopen the gate")

	// A real increase in the runtime reclaimable reading above the consumed baseline is new
	// evidence and reopens the gate for one bounded attempt.
	timer.runtimeReclaimable = func() uint64 { return 2 * defaultIdleBenefitFloor }
	beforeHigherReading := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeHigherReading+1, forced.Load(), "a genuinely higher reclaimable reading reopens the gate")
}

// TestPressureGCGateHeapFreePageDriftStaysBounded is the round-4 M16 counterexample: the
// footprint is fixed at 46 MiB, every GC is credited with zero gain, and runtimeReclaimable adds
// only one 8 KiB step per notification (starting at 2*floor). Six notifyPressure callbacks may
// force only the first emergency GC; sub-floor drift must accumulate against the consumed
// baseline instead of consuming or resetting it on every tick.
func TestPressureGCGateHeapFreePageDriftStaysBounded(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	var reclaimable atomic.Uint64
	timer.runtimeReclaimable = reclaimable.Load
	baseline := forced.Load()
	for index := 0; index < 6; index++ {
		reclaimable.Store(2*defaultIdleBenefitFloor + uint64(index)*8*1024)
		host.poll()
		pressureGCWaitIdle(t, timer)
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline,
		"six notifications with only an 8 KiB heap-free step each must make one emergency GC, not six")
	require.EqualValues(t, 2*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer),
		"sub-floor drift must not consume or reset the baseline")
}

// TestPressureGCGateHeapFreePageDriftAccumulatesToFloor: a small drift is ignored on each tick,
// but it accumulates against the last consumed baseline. At exactly +512 KiB the existing benefit
// floor is reached and one retry is allowed; that attempt consumes the new reading as baseline,
// so the next 8 KiB step is again below the floor and stays suppressed.
func TestPressureGCGateHeapFreePageDriftAccumulatesToFloor(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	var reclaimable atomic.Uint64
	timer.runtimeReclaimable = reclaimable.Load
	baseline := forced.Load()
	for index := 0; index <= 64; index++ {
		reclaimable.Store(2*defaultIdleBenefitFloor + uint64(index)*8*1024)
		host.poll()
		pressureGCWaitIdle(t, timer)
		pressureGCNotifyAndWait(t, host, timer)
		if index == 63 {
			require.Equal(t, baseline+1, forced.Load(), "504 KiB accumulated is still below the 512 KiB floor")
			require.EqualValues(t, 2*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))
		}
	}
	require.Equal(t, baseline+2, forced.Load(), "the accumulated drift reaches the 512 KiB floor and permits one retry")
	require.EqualValues(t, 2*defaultIdleBenefitFloor+512*1024, pressureGCRuntimeConsumed(timer))

	reclaimable.Store(2*defaultIdleBenefitFloor + 65*8*1024)
	host.poll()
	pressureGCWaitIdle(t, timer)
	pressureGCNotifyAndWait(t, host, timer)
	require.Equal(t, baseline+2, forced.Load(), "after the retry consumes the new reading, the next 8 KiB step is below the floor again")
}

// TestPressureGCGateUnchangedRuntimeReclaimableReadingIsConsumedOnce is the round-3 M16
// counterexample: the footprint is fixed at 46 MiB, runtimeReclaimable stays at exactly
// 2*floor on every poll, and every forced GC is credited with zero gain. Four notifyPressure
// callbacks (each after the previous executor is idle) may force only the first emergency GC;
// the same absolute reading is already consumed. Only a strictly higher runtime reading is new
// evidence and may reopen the gate.
func TestPressureGCGateUnchangedRuntimeReclaimableReadingIsConsumedOnce(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	timer.runtimeReclaimable = func() uint64 { return 2 * defaultIdleBenefitFloor }
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		host.poll()
		pressureGCWaitIdle(t, timer)
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline,
		"the same unchanged high runtime-reclaimable reading must not force a GC on every notification")
	consumed := pressureGCRuntimeConsumed(timer)
	require.EqualValues(t, 2*defaultIdleBenefitFloor, consumed)

	timer.runtimeReclaimable = func() uint64 { return 3 * defaultIdleBenefitFloor }
	beforeHigher := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeHigher+1, forced.Load(), "a genuinely higher runtime-reclaimable reading is new evidence and reopens the gate")
	beforeSameAgain := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeSameAgain, forced.Load(), "the higher reading becomes the new consumed baseline and cannot reopen again unchanged")
}

// TestPressureGCGateNewEpisodeReopensWithSameRuntimeReclaimableReading: the consumed reading is
// per pressure no-yield episode, not a permanent global ban. A measured downgrade clears the
// gate (including the consumed runtime baseline), so a later new trigger episode can respond to
// the same absolute runtime reading again.
func TestPressureGCGateNewEpisodeReopensWithSameRuntimeReclaimableReading(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	timer.runtimeReclaimable = func() uint64 { return 2 * defaultIdleBenefitFloor }
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		host.poll()
		pressureGCWaitIdle(t, timer)
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)
	require.EqualValues(t, 2*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))

	host.setUsage(32) // Triggered -> Armed clears the pressure no-yield gate
	host.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.Zero(t, pressureGCNumbersOnly(t, timer))
	require.Zero(t, pressureGCRuntimeConsumed(timer), "a cleared gate starts a new episode with no consumed runtime reading")

	// Same absolute runtime reading, new pressure episode: the first emergency response is
	// allowed again rather than inheriting the old consumed baseline.
	beforeNewEpisode := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNewEpisode+1, forced.Load(), "a new pressure episode must not be permanently blocked by the old consumed reading")
}

// TestPressureGCGateNewTimerGenerationReopensWithSameRuntimeReading: the consumed runtime reading
// is transient per timer generation, just like the no-yield ledger. A replacement generation
// starts with a fresh response to its first pressure callback even at the same high reading.
func TestPressureGCGateNewTimerGenerationReopensWithSameRuntimeReading(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	timer.runtimeReclaimable = func() uint64 { return 2 * defaultIdleBenefitFloor }
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		host.poll()
		pressureGCWaitIdle(t, timer)
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline)
	require.EqualValues(t, 2*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))

	carried := timer.stop()
	replacement := newAdaptiveTimer(timer.logger, timer.network, timer.connections, timer.cacheFile, timer.recorder, timer.pressure, timer.timerConfig)
	replacement.readUsage = timer.readUsage
	replacement.sampleFunc = timer.sampleFunc
	replacement.runtimeReclaimable = timer.runtimeReclaimable
	replacement.freeOSMemory = timer.freeOSMemory
	replacement.start(&carried)
	t.Cleanup(func() { replacement.stop() })
	require.Zero(t, pressureGCRuntimeConsumed(replacement), "a new generation does not inherit the consumed runtime baseline")
	beforeNotify := forced.Load()
	replacement.notifyPressure()
	pressureGCWaitIdle(t, replacement)
	require.Equal(t, beforeNotify+1, forced.Load(), "the new generation must respond to its first pressure callback")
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
	require.Equal(t, "post-close", explicit.GCTrigger)
	require.Equal(t, "forced", explicit.GCMode)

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

func pressureGCMissingRetryNumbers(timer *adaptiveTimer) (used uint8, pending bool) {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.pressureGCMissingRetryUsed, timer.pressureGCMissingRetryPending
}

func pressureGCRuntimeConsumed(timer *adaptiveTimer) uint64 {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.pressureGCRuntimeConsumed
}

// TestPressureGCGateByteDriftDoesNotReopenNoYield is the round-2 M16 noise counterexample: each
// of four pressure notifications is preceded by a valid poll one byte larger than the last. A
// one-byte drift is not a meaningful rise, so it must not clear the no-yield gate; the episode
// still makes exactly its first emergency forced GC.
func TestPressureGCGateByteDriftDoesNotReopenNoYield(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	for index := 0; index < 4; index++ {
		host.usage.Store(46*1024*1024 + uint64(index))
		host.poll()
		pressureGCWaitIdle(t, timer)
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline,
		"one-byte positive drift must not reopen the pressure no-yield gate")
}

// TestPressureGCGateSustainedMissingMeasurementsAreBounded is the round-2 missing-measurement
// counterexample: every notification is preceded by an invalid footprint sample with no
// reclaimable pages. Unmeasured evidence gets a bounded attempt, not an unlimited cleanup of the
// strike ledger: four notifications still make only the first forced GC.
func TestPressureGCGateSustainedMissingMeasurementsAreBounded(t *testing.T) {
	host, timer, forced := newPressureGCGateProbe(t)
	baseline := forced.Load()
	originalSample := timer.sampleFunc
	originalReadUsage := timer.readUsage
	timer.sampleFunc = func() memorySample { return memorySample{footprintUnavailable: true} }
	timer.readUsage = func() uint64 { return 0 }
	for index := 0; index < 4; index++ {
		host.poll()
		pressureGCNotifyAndWait(t, host, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline,
		"sustained missing samples must not make four forced-GC episodes")
	strikes, _, _ := pressureGCNumbers(timer)
	used, pending := pressureGCMissingRetryNumbers(timer)
	require.EqualValues(t, 1, strikes, "the unavailable emergency leaves a no-yield strike")
	require.EqualValues(t, 1, used, "its one missing-evidence retry budget is consumed")
	require.False(t, pending)

	// Valid evidence at the same footprint does not reopen the gate (the last valid 46 MiB
	// watermark survived the missing attempt); a meaningful rise later does.
	timer.sampleFunc = originalSample
	timer.readUsage = originalReadUsage
	host.poll()
	pressureGCWaitIdle(t, timer)
	strikes, _, _ = pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes, "valid same-footprint evidence after missing does not count as worsening")
	host.setUsage(56)
	host.poll()
	pressureGCWaitIdle(t, timer)
	strikes, _, _ = pressureGCNumbers(timer)
	require.Zero(t, strikes, "a meaningful valid rise after missing reopens the episode")
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(), "the meaningful rise restores the next emergency GC")
}

// TestReclaimReportSeparatesTriggerFromForcedExecution: the report has two independent fields.
// Idle and quiet are trigger sources; both call runtimeDebug.FreeOSMemory and therefore execute a
// forced collection. Neither may be called a natural GC. The same fields are in metadata.
func TestReclaimReportSeparatesTriggerFromForcedExecution(t *testing.T) {
	t.Run("idle trigger is forced", func(t *testing.T) {
		fixture, observer, clock := newObservedTimer(t)
		fixture.setUsage(33)
		fixture.release()
		snapshot := observer.snapshot(*clock)
		require.Len(t, snapshot.Recent, 1)
		record := snapshot.Recent[0]
		require.Equal(t, reclaimActionKindIdle, record.Kind)
		require.Equal(t, reclaimLayerRuntime, record.Stage)
		require.Equal(t, "idle", record.GCTrigger)
		require.Equal(t, "forced", record.GCMode)

		document, ok := observer.metadata(*clock).(map[string]any)
		require.True(t, ok)
		recent, ok := document["recent"].([]any)
		require.True(t, ok)
		require.Len(t, recent, 1)
		entry, ok := recent[0].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "idle", entry["gcTrigger"])
		require.Equal(t, "forced", entry["gcMode"])
		require.NotContains(t, entry, "gc", "the old conflated gc field is replaced by trigger + mode")
	})
	t.Run("quiet trigger is forced", func(t *testing.T) {
		f := newZeroIdleFixture(t, 22)
		f.poll()
		snapshot := waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
		require.Len(t, snapshot.Recent, 1)
		record := snapshot.Recent[0]
		require.Equal(t, reclaimActionKindIdle, record.Kind)
		require.Contains(t, record.Stage, reclaimLayerRuntime)
		require.Equal(t, "quiet", record.GCTrigger)
		require.Equal(t, "forced", record.GCMode)
	})
}

// newAuthorityPressureGCProbe creates the real Service + BudgetAuthority + reclaim executor used
// by round 5. The measured footprint stays 33 MiB (NetworkExtension Armed/Warning), no runtime
// pages are reclaimable, and the freeOSMemory stub counts forced calls without moving the sample.
func newAuthorityPressureGCProbe(t *testing.T) (*Service, *adaptiveTimer, *atomic.Int32) {
	t.Helper()
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const usage = 33 * 1024 * 1024
	timer.sampleFunc = func() memorySample { return idleSample(33) }
	timer.readUsage = func() uint64 { return usage }
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }
	timer.poll()
	pressureGCWaitIdle(t, timer)
	return service, timer, &forced
}

// TestPressureGCGateStableArmedAuthorityNotificationsDoNotRearmTheirOwnGC is the round-5 probe:
// with the real Service + BudgetAuthority + executor at a fixed 33 MiB/zero reclaimable pages,
// each notifyPressure raises the admission band to Critical and the next unchanged 33 MiB poll
// lowers it to Warning (Armed). Those admission transitions are not new GC evidence and must not
// clear the pressure-only no-yield ledger: four notifications force one emergency GC.
func TestPressureGCGateStableArmedAuthorityNotificationsDoNotRearmTheirOwnGC(t *testing.T) {
	service, timer, forced := newAuthorityPressureGCProbe(t)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level)

	for index := 0; index < 4; index++ {
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
		require.Equal(t, resourceguard.LevelCritical, service.authority.Snapshot().Level,
			"the admission band must still rise to Critical for the notification")
		strikes, _, _ := pressureGCNumbers(timer)
		require.EqualValues(t, 1, strikes, "the notification must leave the no-yield ledger set")

		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
		require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level,
			"the unchanged 33 MiB sample must still recover the Warning admission band")
		strikes, _, _ = pressureGCNumbers(timer)
		require.EqualValues(t, 1, strikes, "the Warning admission band must not clear the no-yield ledger")
	}
	require.EqualValues(t, 1, forced.Load(),
		"33 MiB unchanged with Critical/Warning toggling must make one emergency GC, not four")
}

// TestPressureGCGateAuthorityMeaningfulUsageRiseReopens: retaining the ledger across admission
// toggles must not permanently disable pressure GC. A meaningful measured footprint rise while
// the authority is on the same Warning band clears the gate and allows the next notification.
func TestPressureGCGateAuthorityMeaningfulUsageRiseReopens(t *testing.T) {
	service, timer, forced := newAuthorityPressureGCProbe(t)
	require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level)
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.EqualValues(t, 1, forced.Load())
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))

	const worsened = 39 * 1024 * 1024
	timer.sampleFunc = func() memorySample { return idleSample(39) }
	timer.readUsage = func() uint64 { return worsened }
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer),
		"39 MiB stays on the Warning band, so this is a usage-only rise")
	require.Zero(t, pressureGCNumbersOnly(t, timer), "a meaningful usage rise clears the no-yield ledger")
	before := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, before+1, forced.Load(), "the meaningful usage rise must restore the next emergency GC")
}

// TestPressureGCGateAuthorityObservedStateRiseReopens: the pre-publication-band comparison must
// still clear the ledger on a genuinely measured rise into Triggered (the threshold-crossing
// 45 MiB poll here), unlike the Warning/Critical admission toggle at the unchanged 33 MiB.
func TestPressureGCGateAuthorityObservedStateRiseReopens(t *testing.T) {
	service, timer, forced := newAuthorityPressureGCProbe(t)
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.EqualValues(t, 1, forced.Load())
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))

	const high = 45 * 1024 * 1024
	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.readUsage = func() uint64 { return high }
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	require.Equal(t, resourceguard.LevelCritical, service.authority.Snapshot().Level)
	require.Zero(t, pressureGCNumbersOnly(t, timer), "a genuinely measured state rise clears the no-yield ledger")
	before := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, before+1, forced.Load(), "the genuinely measured state rise restores the next pressure GC")
}

// TestPressureGCGateAuthorityNewReclaimablePagesReopen: on the same real authority path, the
// 0 -> 512 KiB benefit-floor runtime-reclaimable reading is genuine new evidence and reopens the
// suppressed gate without relying on a state/usage change.
func TestPressureGCGateAuthorityNewReclaimablePagesReopen(t *testing.T) {
	service, timer, forced := newAuthorityPressureGCProbe(t)
	require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level)
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.EqualValues(t, 1, forced.Load())
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))

	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	before := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, before+1, forced.Load(),
		"new reclaimed-page evidence at the 512 KiB floor must still allow the next pressure GC")
	require.EqualValues(t, defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))
}

// TestPressureGCGateAuthoritySustainedMissingMeasurementsAreBounded: on the same authority path,
// an unavailable sample keeps the last-safe Triggered admission band even though the gate's
// pre-publication measured band is Armed. That is not a real state transition. Missing evidence
// must only use its one bounded retry and must not clear the ledger every poll.
func TestPressureGCGateAuthoritySustainedMissingMeasurementsAreBounded(t *testing.T) {
	_, timer, forced := newAuthorityPressureGCProbe(t)
	baseline := forced.Load()
	timer.sampleFunc = func() memorySample { return memorySample{footprintUnavailable: true} }
	timer.readUsage = func() uint64 { return 0 }
	for index := 0; index < 4; index++ {
		timer.poll()
		pressureGCWaitIdle(t, timer)
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
	}
	require.EqualValues(t, 1, forced.Load()-baseline,
		"sustained missing samples on the authority path must not force four GCs")
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))
	used, pending := pressureGCMissingRetryNumbers(timer)
	require.EqualValues(t, 1, used, "the one missing-evidence retry budget is consumed")
	require.False(t, pending)
}

// TestPressureGCGateAuthorityMissingRetryKeepsConfirmedBaseline is the round-6 probe: at a fixed
// 33 MiB and zero reclaimable pages, each of three pressure notifications is followed by an
// unavailable sample and then recovery to the original 33 MiB. The missing retry used to record
// the post-publication Critical admission band as its GC baseline; restoring Warning at the same
// 33 MiB then looked like a new state and cleared/re-armed the no-yield ledger. The confirmed
// valid-measurement baseline must survive the retry: total forced GCs are the first emergency
// plus one bounded missing retry (2), and the admission band still toggles Critical/Warning.
func TestPressureGCGateAuthorityMissingRetryKeepsConfirmedBaseline(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	var missing atomic.Bool
	const usage = 33 * 1024 * 1024
	timer.sampleFunc = func() memorySample {
		if missing.Load() {
			return memorySample{footprintUnavailable: true}
		}
		return idleSample(33)
	}
	timer.readUsage = func() uint64 {
		if missing.Load() {
			return 0
		}
		return usage
	}
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level)

	for index := 0; index < 3; index++ {
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
		require.Equal(t, resourceguard.LevelCritical, service.authority.Snapshot().Level)
		missing.Store(true)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		missing.Store(false)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		strikes, level, watermark := pressureGCNumbers(timer)
		t.Logf("cycle=%d restored 33 MiB; forced GC=%d strike=%d gate level=%v actual band=%v",
			index+1, forced.Load(), strikes, level, readTimerPressureState(timer))
		require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
		require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level)
		require.EqualValues(t, 1, strikes, "the restored 33 MiB Warning band must not clear the ledger")
		require.Equal(t, pressureStateArmed, level, "the retry must keep the previously confirmed Armed baseline")
		require.Equal(t, uint64(usage), watermark)
	}
	require.EqualValues(t, 2, forced.Load(),
		"three notifications with missing+restore cycles allow first emergency plus one bounded missing retry")
	used, pending := pressureGCMissingRetryNumbers(timer)
	require.EqualValues(t, 1, used, "the one missing retry stays consumed; restoring Warning must not refund it")
	require.False(t, pending)
}

// TestPressureGCGateAuthorityBelowTriggerSampleDoesNotConfirmGCBand is the round-7 probe for a
// fixed 36 MiB footprint: notifyPressure raises admission to Critical, and the 35 MiB admission
// exit line keeps the next valid 36 MiB poll at Critical admission even though the GC measurement
// band (its own previous Armed band advanced through the 40 MiB trigger rule) stays Armed. That
// temporary admission state must not clear the no-yield ledger or rearm another GC.
func TestPressureGCGateAuthorityBelowTriggerSampleDoesNotConfirmGCBand(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const usage = 36 * 1024 * 1024
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage} }
	timer.readUsage = func() uint64 { return usage }
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.Equal(t, pressureStateArmed, pressureGCConfirmedBand(timer))

	for index := 0; index < 4; index++ {
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer),
			"the admission 35 MiB exit hysteresis must remain unchanged for the fixed 36 MiB sample")
		require.Equal(t, pressureStateArmed, pressureGCConfirmedBand(timer),
			"the GC measurement band must advance from its own previous Armed band, not admission Critical")
		strikes, baseline, _ := pressureGCNumbers(timer)
		require.EqualValues(t, 1, strikes)
		require.Equal(t, pressureStateArmed, baseline)
		require.Equal(t, int32(1), forced.Load(), "fixed 36 MiB may force only the first emergency GC")
	}
}

// TestPressureGCGateAuthorityExitNoiseDoesNotResetGCBand is the round-7 35 MiB +/- 4 KiB probe:
// admission legitimately oscillates Critical/Warning across the 35 MiB exit line, but the GC
// measurement band stays Armed (never reaches the 40 MiB trigger) and must remain the anchor.
// Six notifications produce one emergency GC, not six.
func TestPressureGCGateAuthorityExitNoiseDoesNotResetGCBand(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const exit = 35 * 1024 * 1024
	const noise = 4 * 1024
	var usage atomic.Uint64
	usage.Store(exit - noise)
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.readUsage = usage.Load
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }
	timer.poll()
	pressureGCWaitIdle(t, timer)

	for index := 0; index < 3; index++ {
		usage.Store(exit - noise)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
		require.Equal(t, pressureStateArmed, pressureGCConfirmedBand(timer))
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		usage.Store(exit + noise)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer),
			"admission keeps Critical above the 35 MiB exit line")
		require.Equal(t, pressureStateArmed, pressureGCConfirmedBand(timer),
			"the GC measurement band remains Armed below its own 40 MiB trigger")
		require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, int32(1), forced.Load(),
			"all footprints are within +/-4 KiB of the exit line and below 40 MiB; only the first emergency GC is allowed")
	}
}

// TestPressureGCGateAuthorityWarningLineNoiseDoesNotResetGCBand is the round-8 probe: the real
// Service+BudgetAuthority at 30 MiB +/-4 KiB alternates Normal/Warning on every valid poll with
// no reclaimable pages and no footprint gain. A non-critical band flip with only threshold noise
// is not substantive usage evidence and must not clear the no-yield ledger; six notifications
// therefore produce only the first emergency GC.
func TestPressureGCGateAuthorityWarningLineNoiseDoesNotResetGCBand(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const armed = 30 * 1024 * 1024
	const noise = 4 * 1024
	var usage atomic.Uint64
	usage.Store(armed - noise)
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.readUsage = usage.Load
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }

	for index := 0; index < 6; index++ {
		expectedBand := pressureStateNormal
		if index%2 == 1 {
			usage.Store(armed + noise)
			expectedBand = pressureStateArmed
		} else {
			usage.Store(armed - noise)
		}
		timer.poll()
		pressureGCWaitIdle(t, timer)
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		strikes, baseline, _ := pressureGCNumbers(timer)
		t.Logf("step=%d footprint=%d forced=%d strike=%d gc baseline=%v", index+1, usage.Load(), forced.Load(), strikes, baseline)
		require.Equal(t, expectedBand, pressureGCConfirmedBand(timer),
			"the GC measurement band follows its own threshold at 30 MiB")
		require.EqualValues(t, 1, strikes, "a sub-meaningful 8 KiB Warning-line wobble must not clear the ledger")
		require.Equal(t, int32(1), forced.Load(), "six alternating boundary notifications make one emergency GC")
	}
}

// newAuthorityCriticalGCProbe starts the real Service + BudgetAuthority + executor at a fixed
// 46 MiB Triggered footprint. The initial poll accounts for the original crisis action; callers
// take their baseline after it.
func newAuthorityCriticalGCProbe(t *testing.T) (*Service, *adaptiveTimer, *atomic.Uint64, *atomic.Int32) {
	t.Helper()
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	var usage atomic.Uint64
	usage.Store(46 * 1024 * 1024)
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.readUsage = usage.Load
	timer.runtimeReclaimable = func() uint64 { return 0 }
	var forced atomic.Int32
	timer.freeOSMemory = func() { forced.Add(1) }
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	return service, timer, &usage, &forced
}

// TestPressureGCGateAuthorityCriticalPlateauReboundDoesNotReopen is the round-9 probe: inside
// the same Critical episode the footprint alternates 46 -> 41 -> 46 MiB. The 46 -> 41 drop is
// meaningful by hasMeaningfulDrop alone, but has not exited Critical (41 MiB is above the
// 35 MiB exit line). It must not clear the retained high watermark/used no-yield quota; six
// pressure notifications then produce one pressure GC (the original crisis action is separate).
func TestPressureGCGateAuthorityCriticalPlateauReboundDoesNotReopen(t *testing.T) {
	service, timer, usage, forced := newAuthorityCriticalGCProbe(t)
	baseline := forced.Load()
	for index, value := range []uint64{46, 41, 46, 41, 46, 41} {
		usage.Store(value * 1024 * 1024)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer),
			"all readings 41..46 MiB remain inside the same Critical band")
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		strikes, level, watermark := pressureGCNumbers(timer)
		t.Logf("step=%d footprint=%d MiB forcedPressureGC=%d strike=%d GC band=%v watermark=%d MiB",
			index+1, value, forced.Load()-baseline, strikes, level, watermark/(1024*1024))
		require.EqualValues(t, 1, strikes)
		require.Equal(t, pressureStateTriggered, level)
		require.Equal(t, uint64(46*1024*1024), watermark,
			"the high watermark must survive a drop inside the same Critical episode")
		require.EqualValues(t, 1, forced.Load()-baseline,
			"a rebound inside the same Critical band must not refund the no-yield GC quota")
	}
	snapshot := service.reclaim.snapshot(timer.clockNow())
	require.EqualValues(t, 1, snapshot.CrisisActions)
	require.EqualValues(t, 0, snapshot.IdleActions)
	require.EqualValues(t, 6, snapshot.PressureActions)
	require.EqualValues(t, 1, forced.Load()-baseline)
}

// TestPressureGCGateAuthorityCriticalExitThenReentryReopens: a measured exit below the 35 MiB
// Critical band ends the episode and clears its no-yield ledger. A later valid rise back into
// Critical is then allowed to submit a new pressure action instead of inheriting the old quota.
func TestPressureGCGateAuthorityCriticalExitThenReentryReopens(t *testing.T) {
	service, timer, usage, forced := newAuthorityCriticalGCProbe(t)
	baseline := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.EqualValues(t, baseline+1, forced.Load())
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))

	usage.Store(32 * 1024 * 1024)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	require.Equal(t, pressureStateArmed, pressureGCConfirmedBand(timer))
	require.Zero(t, pressureGCNumbersOnly(t, timer), "a real measured exit from Critical ends the old episode")
	require.Equal(t, resourceguard.LevelArmed, service.authority.Snapshot().Level)

	usage.Store(46 * 1024 * 1024)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	require.Equal(t, resourceguard.LevelCritical, service.authority.Snapshot().Level)
	require.Zero(t, pressureGCNumbersOnly(t, timer))
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load(),
		"after genuinely exiting Critical, a new measured rise may reclaim again")
}

// TestPressureGCGateAuthorityCriticalHigherHighWaterReopens: within Critical, a drop retains
// the high watermark, and a later MEANINGFUL rise above that watermark is new evidence and
// reopens the gate for another pressure GC.
func TestPressureGCGateAuthorityCriticalHigherHighWaterReopens(t *testing.T) {
	_, timer, usage, forced := newAuthorityCriticalGCProbe(t)
	baseline := forced.Load()
	usage.Store(46 * 1024 * 1024)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.EqualValues(t, baseline+1, forced.Load())

	usage.Store(41 * 1024 * 1024)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.EqualValues(t, 1, pressureGCNumbersOnly(t, timer))
	require.EqualValues(t, baseline+1, forced.Load())

	usage.Store(56 * 1024 * 1024)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	require.Zero(t, pressureGCNumbersOnly(t, timer),
		"a meaningful rise above the Critical high watermark is new pressure evidence")
	beforeNotify := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	require.Equal(t, beforeNotify+1, forced.Load())
}

// TestPressureGCGateAuthorityRuntimePageRetryAtDipKeepsCriticalHighWater is the round-10 first
// probe: 46 MiB -> 41 MiB inside Critical, then new reclaimable pages legitimately authorize one
// retry whose execution-time footprint is the lower 41 MiB. The retry outcome must not lower the
// confirmed 46 MiB high watermark; returning to the original 46 MiB is the same peak, not a new
// high. Total pressure GCs are the initial emergency plus that one retry (2), not 3.
func TestPressureGCGateAuthorityRuntimePageRetryAtDipKeepsCriticalHighWater(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const MiB = 1024 * 1024
	var usage atomic.Uint64
	var pages atomic.Uint64
	var forced atomic.Int32
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.readUsage = usage.Load
	timer.runtimeReclaimable = pages.Load
	timer.freeOSMemory = func() { forced.Add(1) }
	doPoll := func(at uint64) {
		usage.Store(at * MiB)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	}
	notify := func() {
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
	}
	doPoll(46)
	baseline := forced.Load()
	notify() // Initial system pressure GC, high watermark 46.
	doPoll(41)
	pages.Store(defaultIdleBenefitFloor)
	notify() // One retry authorized by new heap pages, at the lower execution-time footprint.
	strikes, state, watermark := pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes)
	require.Equal(t, pressureStateTriggered, state)
	require.EqualValues(t, 46*MiB, watermark)
	doPoll(46)
	notify() // Original peak again; same reclaimable pages.
	snap := service.reclaim.snapshot(timer.clockNow())
	t.Logf("46→41 runtime retry→46: watermark=%d MiB strike=%d band=%v; forced pressure GCs=%d (crisis=%d idle=%d pressure=%d)",
		watermark/MiB, strikes, state, forced.Load()-baseline, snap.CrisisActions, snap.IdleActions, snap.PressureActions)
	require.EqualValues(t, 0, snap.IdleActions)
	require.EqualValues(t, 3, snap.PressureActions)
	require.EqualValues(t, 2, forced.Load()-baseline)
	require.EqualValues(t, 46*MiB, watermark)
}

// TestPressureGCGateAuthoritySameWarningBandDropKeepsLedger is the round-10 Warning probe:
// 34 -> 30 -> 34 -> ... MiB all stay in Armed (Warning); the 34 -> 30 drop is meaningful only
// numerically. With no confirmed GC-band change it must not clear the ledger. Six notifications
// produce the first emergency GC only, with the watermark retained at 34 MiB.
func TestPressureGCGateAuthoritySameWarningBandDropKeepsLedger(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const MiB = 1024 * 1024
	var usage atomic.Uint64
	var forced atomic.Int32
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.readUsage = usage.Load
	timer.runtimeReclaimable = func() uint64 { return 0 }
	timer.freeOSMemory = func() { forced.Add(1) }
	// Establish the ordinary post-crisis cooldown so it does not introduce an unrelated idle GC.
	usage.Store(46 * MiB)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	baseline := forced.Load()
	for _, value := range []uint64{34, 30, 34, 30, 34, 30} {
		usage.Store(value * MiB)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateArmed, pressureGCConfirmedBand(timer))
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		strikes, _, watermark := pressureGCNumbers(timer)
		t.Logf("warning sample=%d MiB, pressure GC count=%d, strike=%d watermark=%d MiB",
			value, forced.Load()-baseline, strikes, watermark/MiB)
		require.EqualValues(t, 1, strikes)
		require.EqualValues(t, 34*MiB, watermark)
		require.EqualValues(t, 1, forced.Load()-baseline)
	}
	snap := service.reclaim.snapshot(timer.clockNow())
	require.EqualValues(t, 0, snap.IdleActions)
	require.EqualValues(t, 6, snap.PressureActions)
	require.EqualValues(t, 1, forced.Load()-baseline)
}

// TestPressureGCGateAuthorityObservedCriticalHighSurvivesExecutorDip is the round-10 sampled-peak
// probe: three times a valid poll observes 56 MiB (meaningful new high over 46), then the
// execution-time read without another poll is 41 MiB. The first observed 56 peak grants one retry
// and must be recorded as the high watermark, not overwritten by the 41 outcome; repeated 56
// observations are therefore the same peak, not new evidence. Total pressure GCs: 2.
func TestPressureGCGateAuthorityObservedCriticalHighSurvivesExecutorDip(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const MiB = 1024 * 1024
	var usage atomic.Uint64
	var forced atomic.Int32
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.readUsage = usage.Load
	timer.runtimeReclaimable = func() uint64 { return 0 }
	timer.freeOSMemory = func() { forced.Add(1) }
	usage.Store(46 * MiB)
	timer.poll()
	pressureGCWaitIdle(t, timer)
	baseline := forced.Load()
	timer.notifyPressure()
	pressureGCWaitIdle(t, timer)
	for index := 0; index < 3; index++ {
		usage.Store(56 * MiB)
		timer.poll()
		pressureGCWaitIdle(t, timer)
		require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
		usage.Store(41 * MiB) // Subsequent real read during the pressure action. No intervening poll.
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
		strikes, _, watermark := pressureGCNumbers(timer)
		t.Logf("cycle=%d sampled peak=56 MiB; during action=41 MiB; forced=%d strike=%d watermark=%d MiB",
			index+1, forced.Load()-baseline, strikes, watermark/MiB)
		require.EqualValues(t, 56*MiB, watermark)
		require.EqualValues(t, 1, strikes)
	}
	snap := service.reclaim.snapshot(timer.clockNow())
	require.EqualValues(t, 0, snap.IdleActions)
	require.EqualValues(t, 4, snap.PressureActions)
	require.EqualValues(t, 2, forced.Load()-baseline,
		"same 56 MiB observation cannot reopen GC three times")
}

// TestPressureGCGateAuthorityMissingRetryKeepsConsumedPagesHighWaterAndBudget is the round-11
// probe: one Critical episode at a fixed valid 46 MiB footprint first consumes 1 MiB of
// reclaimable heap pages; the one bounded missing-evidence retry then reads zero pages. That
// unmeasured retry outcome must not roll the consumed-page baseline back to zero, so restoring
// the original 1 MiB is still the same already-spent level, not new page evidence. The high
// watermark and the one-use missing-retry budget must also survive the same round. Total forced
// GCs: first emergency + one missing retry = 2; only genuinely new pages may add another.
func TestPressureGCGateAuthorityMissingRetryKeepsConsumedPagesHighWaterAndBudget(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	const usage = 46 * 1024 * 1024
	var unknown atomic.Bool
	var pages atomic.Uint64
	var forced atomic.Int32
	timer.sampleFunc = func() memorySample {
		if unknown.Load() {
			return memorySample{footprintUnavailable: true}
		}
		return memorySample{usage: usage}
	}
	timer.readUsage = func() uint64 {
		if unknown.Load() {
			return 0
		}
		return usage
	}
	timer.runtimeReclaimable = pages.Load
	timer.freeOSMemory = func() { forced.Add(1) }
	poll := func() {
		timer.poll()
		pressureGCWaitIdle(t, timer)
	}
	notify := func() {
		timer.notifyPressure()
		pressureGCWaitIdle(t, timer)
	}
	poll()
	baseline := forced.Load()
	pages.Store(2 * defaultIdleBenefitFloor) // 1 MiB of reclaimable heap pages.
	notify()                                 // First emergency consumes this level.
	require.EqualValues(t, 1, forced.Load()-baseline)
	require.EqualValues(t, 2*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))
	strikes, level, watermark := pressureGCNumbers(timer)
	require.EqualValues(t, 1, strikes)
	require.Equal(t, pressureStateTriggered, level)
	require.EqualValues(t, usage, watermark)

	unknown.Store(true)
	pages.Store(0)
	poll()
	used, pending := pressureGCMissingRetryNumbers(timer)
	require.Zero(t, used)
	require.True(t, pending, "a valid missing poll only arms the bounded retry")
	notify() // The single missing-evidence retry reads zero pages.
	consumedAfterMissing := pressureGCRuntimeConsumed(timer)
	strikes, level, watermark = pressureGCNumbers(timer)
	used, pending = pressureGCMissingRetryNumbers(timer)
	t.Logf("46 MiB unchanged, pages 1 MiB -> 0 during missing retry -> restored 1 MiB; forced=%d consumed-after-missing=%d strike=%d watermark=%d MiB missing-used=%d pending=%v",
		forced.Load()-baseline, consumedAfterMissing, strikes, watermark/(1024*1024), used, pending)
	require.EqualValues(t, 2, forced.Load()-baseline)
	require.EqualValues(t, 2*defaultIdleBenefitFloor, consumedAfterMissing,
		"the missing retry receipt must not refund already-consumed pages")
	require.EqualValues(t, 1, strikes)
	require.Equal(t, pressureStateTriggered, level)
	require.EqualValues(t, usage, watermark, "the confirmed footprint high watermark survives the missing retry")
	require.EqualValues(t, 1, used)
	require.False(t, pending)

	unknown.Store(false)
	pages.Store(2 * defaultIdleBenefitFloor)
	poll()
	notify()
	require.EqualValues(t, 2, forced.Load()-baseline,
		"restoring the already-consumed 1 MiB page level is not new reclaimable evidence")
	require.EqualValues(t, 2*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))
	_, _, watermark = pressureGCNumbers(timer)
	require.EqualValues(t, usage, watermark)

	// A genuinely new page level (one full idle-benefit floor above the consumed baseline) still
	// reopens the gate; the monotonic consumed ledger must not block real new evidence.
	pages.Store(2*defaultIdleBenefitFloor + defaultIdleBenefitFloor)
	notify()
	require.EqualValues(t, 3, forced.Load()-baseline)
	require.EqualValues(t, 3*defaultIdleBenefitFloor, pressureGCRuntimeConsumed(timer))
}

func pressureGCConfirmedBand(timer *adaptiveTimer) pressureState {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.pressureGCConfirmedLevel
}

func pressureGCNumbersOnly(t *testing.T, timer *adaptiveTimer) uint8 {
	t.Helper()
	strikes, _, _ := pressureGCNumbers(timer)
	return strikes
}
