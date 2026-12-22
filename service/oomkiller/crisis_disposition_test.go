package oomkiller

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func m15CrisisWaitIdle(t *testing.T, timer *adaptiveTimer) {
	t.Helper()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
}

func m15CrisisOwed(timer *adaptiveTimer) bool {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.crisisOwed
}

func m15CrisisRequireBand(t *testing.T, service *Service, timer *adaptiveTimer, level resourceguard.Level, limit int, transitions uint64) {
	t.Helper()
	snapshot := service.authority.Snapshot()
	require.Equal(t, level, snapshot.Level)
	require.Equal(t, pressureState(level), readTimerPressureState(timer))
	require.Equal(t, level, guardLevelForPressure(tun.MemoryPressure(service.pressure.Load())),
		"TUN pressure and timer state must describe the same effective band")
	require.Equal(t, level, service.guard.Level())
	stats := service.guard.Stats()
	require.Equal(t, level, stats.Level)
	require.Equal(t, snapshot.Version, stats.BudgetVersion)
	require.True(t, stats.BudgetGenerationActive)
	require.Equal(t, transitions, stats.Transitions)
	require.Equal(t, limit, stats.Gate.Limit)
}

// TestSystemPressureDispositionStillSubmitsFirstMeasuredCrisis is the re-review regression:
//
//	notifyPressure -> missing-footprint poll -> first measured 46 -> exactly one network reset,
//	then sustained 46 -> no reset; a measured 34 leaves Triggered -> Armed (the 35 MiB exit line)
//	and a later 46 is a fresh crisis with its own cover.
//
// The effective pressure band is already Triggered after the pressure reclaim; crisisOwed is the
// separate disposition ledger that makes the first valid 46 submit what the old state-edge-only
// code swallowed. The wrap of Begin/Finish also pins M1: the pressure GC does not cover the Guard's
// idle-owner hooks (covered=false, hooks run once), the delayed crisis does not arm a stale cover
// on a band that is already Critical, and the later fresh edge arms covered=true for its reset.
func TestSystemPressureDispositionStillSubmitsFirstMeasuredCrisis(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	service, timer := fixture.service, fixture.timer

	var beginCalls atomic.Int32
	originalBegin := timer.beginCrisisShedCover
	timer.beginCrisisShedCover = func() {
		beginCalls.Add(1)
		originalBegin()
	}
	finishOutcomes := make(chan bool, 8)
	originalFinish := timer.finishCrisisShedCover
	timer.finishCrisisShedCover = func(covered bool) {
		finishOutcomes <- covered
		originalFinish(covered)
	}

	timer.notifyPressure()
	require.Eventually(t, func() bool {
		return timer.executorIdle() &&
			service.authority.Snapshot().Level == resourceguard.LevelCritical &&
			service.guard.Stats().Transitions >= 1 &&
			fixture.sheds.Load() == 1
	}, 5*time.Second, time.Millisecond, "the pressure reclaim did not publish Critical, run its GC and hand uncovered hook work back to the Guard")

	snapshot := service.authority.Snapshot()
	require.False(t, snapshot.Valid, "a pressure reclaim has no fresh measurement")
	m15CrisisRequireBand(t, service, timer, resourceguard.LevelCritical, 8, 1)
	require.True(t, m15CrisisOwed(timer), "raising the effective band did not create a measured-crisis disposition debt")
	require.EqualValues(t, 1, beginCalls.Load(), "the pressure reclaim owns the cover for the Critical edge it raised")
	require.EqualValues(t, 1, fixture.sheds.Load(), "GC does not cover the idle-owner shed hooks")
	require.Zero(t, fixture.resets.Load(), "a system-pressure reclaim is not a network reset")
	select {
	case covered := <-finishOutcomes:
		require.False(t, covered, "the pressure action must report that it did not cover the Guard's idle-owner hooks")
	case <-time.After(time.Second):
		t.Fatal("the pressure edge's cover never reported its uncovered outcome")
	}

	// An unavailable poll must not consume the disposition debt and must not claim a recovery.
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 20 * 1024 * 1024, footprintUnavailable: true}
	}
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.Zero(t, fixture.resets.Load())
	require.EqualValues(t, 1, beginCalls.Load(), "a missing sample creates no new Critical edge")
	require.EqualValues(t, 1, fixture.sheds.Load())
	require.True(t, m15CrisisOwed(timer), "an invalid sample cannot discharge the measured-crisis debt")
	m15CrisisRequireBand(t, service, timer, resourceguard.LevelCritical, 8, 1)

	// The first valid sample at the trigger line must submit exactly the one crisis the debt asks for.
	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the first measured Critical sample did not submit its crisis reset")
	require.False(t, m15CrisisOwed(timer), "an accepted crisis discharges this Triggered episode's debt")
	require.EqualValues(t, 1, beginCalls.Load(), "the delayed crisis must not arm a cover for an already-Critical band")
	require.EqualValues(t, 1, fixture.sheds.Load(), "the already-Critical guard edge must not run idle-owner hooks a second time")
	require.Equal(t, uint64(1), service.guard.Stats().Transitions)
	m15CrisisRequireBand(t, service, timer, resourceguard.LevelCritical, 8, 1)
	select {
	case covered := <-finishOutcomes:
		t.Fatalf("the delayed crisis reported an armed cover outcome %v for an edge it did not own", covered)
	default:
	}
	require.True(t, service.authority.Snapshot().Valid)

	// Sustained 46 MiB in the same round: no second reset.
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.EqualValues(t, 1, fixture.resets.Load(), "a sustained 46 MiB sample re-ran the same Triggered episode")
	require.EqualValues(t, 1, beginCalls.Load())
	require.False(t, m15CrisisOwed(timer))

	// A valid sample below the 35 MiB crisis-exit line leaves Triggered for Armed. This is the
	// existing hysteresis the disposition ledger must not bypass.
	timer.sampleFunc = func() memorySample { return idleSample(34) }
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.EqualValues(t, 1, fixture.resets.Load())
	require.False(t, m15CrisisOwed(timer))
	m15CrisisRequireBand(t, service, timer, resourceguard.LevelArmed, 16, 2)

	// A later 46 is a fresh state edge and a fresh crisis: its own cover suppresses the Guard's
	// duplicate shed and reports covered=true because the reset actually ran.
	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 2
	}, 5*time.Second, time.Millisecond, "the fresh 46 MiB edge after leaving Triggered did not submit its own crisis")
	require.EqualValues(t, 2, beginCalls.Load(), "the fresh Critical edge must arm a fresh cover")
	require.EqualValues(t, 1, fixture.sheds.Load(), "the fresh crisis reset covers the Guard's idle-owner hooks")
	require.False(t, m15CrisisOwed(timer))
	m15CrisisRequireBand(t, service, timer, resourceguard.LevelCritical, 8, 3)
	select {
	case covered := <-finishOutcomes:
		require.True(t, covered, "the fresh crisis ran the network reset and must report coverage=true")
	case <-time.After(time.Second):
		t.Fatal("the fresh crisis cover never reported its outcome")
	}
}

// TestNormalFirstMeasuredCrisisStillSubmitsOnce guards the ordinary, no-notify path: the first
// measured 46 still submits exactly one crisis, its one-edge cover suppresses the Guard's separate
// shed, and sustained 46 does not repeat it.
func TestNormalFirstMeasuredCrisisStillSubmitsOnce(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	service, timer := fixture.service, fixture.timer
	timer.sampleFunc = func() memorySample { return idleSample(46) }

	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the normal first 46 MiB edge did not submit a crisis")
	require.Zero(t, fixture.sheds.Load(), "the armed crisis cover must suppress the Guard's duplicate shed")
	require.False(t, m15CrisisOwed(timer))
	m15CrisisRequireBand(t, service, timer, resourceguard.LevelCritical, 8, 1)
	require.True(t, service.authority.Snapshot().Valid)

	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.EqualValues(t, 1, fixture.resets.Load(), "sustained 46 MiB must not re-run the same crisis")
	require.Zero(t, fixture.sheds.Load())
}

// TestNotifiedCriticalBelowTriggerDoesNotReset holds the effective band at Triggered (the sample
// is above the 35 MiB exit line) while the valid footprint never reaches the 40 MiB trigger.
// Those samples must not submit a network reset; the disposition debt survives until 46.
func TestNotifiedCriticalBelowTriggerDoesNotReset(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	service, timer := fixture.service, fixture.timer
	timer.notifyPressure()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && service.authority.Snapshot().Level == resourceguard.LevelCritical
	}, 5*time.Second, time.Millisecond)
	require.EqualValues(t, 1, fixture.sheds.Load())
	require.True(t, m15CrisisOwed(timer))

	for _, usageMiB := range []uint64{35, 36, 39} {
		timer.sampleFunc = func() memorySample { return idleSample(usageMiB) }
		timer.poll()
		m15CrisisWaitIdle(t, timer)
		require.Zero(t, fixture.resets.Load(), "a valid %d MiB sample below the trigger line must not reset paths", usageMiB)
		require.True(t, m15CrisisOwed(timer), "a %d MiB sample below trigger did not discharge the crisis debt", usageMiB)
		m15CrisisRequireBand(t, service, timer, resourceguard.LevelCritical, 8, 1)
		require.EqualValues(t, 1, fixture.sheds.Load())
	}

	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the disposition debt did not submit once the valid sample reached 46 MiB")
	require.False(t, m15CrisisOwed(timer))
	require.EqualValues(t, 1, fixture.sheds.Load())
}

// TestOwedCrisisHonors35MiBExitThreshold exercises the executor's entry recheck after the same
// system-pressure-disposition sequence: 34 MiB is below the explicit 35 MiB exit line and revokes
// the reset; exactly 35 MiB is still on the crisis side and proceeds. It also validates that a
// revoked owed crisis does not leave a phantom debt for the next Triggered episode.
func TestOwedCrisisHonors35MiBExitThreshold(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	service, timer := fixture.service, fixture.timer
	timer.notifyPressure()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && service.authority.Snapshot().Level == resourceguard.LevelCritical
	}, 5*time.Second, time.Millisecond)

	var phase atomic.Int32
	timer.sampleFunc = func() memorySample {
		if phase.Add(1) == 1 {
			return idleSample(46) // poll's measured threshold sample
		}
		return idleSample(34) // executor entry recheck: below the 35 MiB exit line
	}
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.Zero(t, fixture.resets.Load(), "34 MiB below the 35 MiB exit line must revoke the owed crisis reset")
	require.False(t, m15CrisisOwed(timer), "the submitted crisis consumed this episode's disposition debt even though the recheck revoked it")

	// A measured 34 MiB poll moves Triggered -> Armed; now a fresh 46 -> 35 recheck is a new crisis.
	timer.sampleFunc = func() memorySample { return idleSample(34) }
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))

	phase.Store(0)
	timer.sampleFunc = func() memorySample {
		if phase.Add(1) == 1 {
			return idleSample(46)
		}
		return idleSample(35) // exactly on the 35 MiB exit line: the reset proceeds
	}
	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "exactly 35 MiB must remain on the crisis side of the exit line")
	require.False(t, m15CrisisOwed(timer))
}
