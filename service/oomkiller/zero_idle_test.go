package oomkiller

// The sustained-empty idle trigger (JJB-IOS-IDLE-01).
//
// The iOS NetworkExtension ladder used to require an observed drop before ordinary idle
// would run. With the explicit 23/30/40 footprint ladder the band 23..30 has no other
// ordinary trigger: the sustained-zero episode below supplies it, once per empty episode.
//
// These tests drive poll() with a synthetic footprint, a connection count, an activity
// sequence and the real decision/executor code. They prove the decision and state
// transitions; they do not claim a device measurement.

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

type zeroIdleConnections struct {
	adapter.ConnectionManager
	count atomic.Int64
	seq   atomic.Uint64
	busy  atomic.Bool
}

func (c *zeroIdleConnections) Count() int { return int(c.count.Load()) }

func (c *zeroIdleConnections) ConnectionActivitySequence() uint64 { return c.seq.Load() }

func (c *zeroIdleConnections) ConnectionActivityBusy() bool { return c.busy.Load() }

var _ adapter.ConnectionActivityCounter = (*zeroIdleConnections)(nil)

type zeroIdleFixture struct {
	*layeredTimer
	observer *reclaimObserver
	clock    *time.Time
	conns    *zeroIdleConnections
}

func newZeroIdleFixture(t *testing.T, usageMiB uint64) *zeroIdleFixture {
	t.Helper()
	fixture, observer, clock := newObservedTimer(t)
	timer := fixture.adaptiveTimer
	timer.policyMode = policyModeNetworkExtension
	timer.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	// The test drives poll() manually. A one-hour sampling floor keeps the real
	// time.Timer from firing an extra poll while the synthetic clock moves.
	timer.minInterval = time.Hour
	timer.maxInterval = time.Hour
	timer.currentInterval = 0
	timer.sampleFunc = func() memorySample { return memorySample{usage: fixture.usage.Load()} }
	conns := &zeroIdleConnections{}
	timer.connections = conns
	timer.connectionActivity = conns.ConnectionActivitySequence
	timer.connectionActivityBusy = conns.ConnectionActivityBusy
	fixture.setUsage(usageMiB)
	timer.lastUsage = usageMiB * 1024 * 1024
	timer.lastConnections = 0
	timer.lastGoroutines = runtime.NumGoroutine()
	return &zeroIdleFixture{layeredTimer: fixture, observer: observer, clock: clock, conns: conns}
}

func (f *zeroIdleFixture) advance(d time.Duration) { *f.clock = f.clock.Add(d) }
func (f *zeroIdleFixture) actions() uint64         { return f.observer.snapshot(*f.clock).Actions }
func (f *zeroIdleFixture) poll()                   { f.adaptiveTimer.poll() }

func (f *zeroIdleFixture) zeroIdleActiveNow() bool {
	f.adaptiveTimer.access.Lock()
	defer f.adaptiveTimer.access.Unlock()
	return f.adaptiveTimer.zeroIdleActive
}

func (f *zeroIdleFixture) zeroIdleConsumedNow() bool {
	f.adaptiveTimer.access.Lock()
	defer f.adaptiveTimer.access.Unlock()
	return f.adaptiveTimer.zeroIdleConsumed
}

// Start one fresh sustained-empty action (callers set up the layer fixtures first).
func (f *zeroIdleFixture) startSustainedZeroIdle(t *testing.T) {
	t.Helper()
	f.poll()
	require.Zero(t, f.actions(), "the first zero sample only starts the delay")
	f.advance(defaultZeroIdleSustain)
	f.poll()
}

func TestZeroIdleFiresAfterSustainedDelayExactlyOnce(t *testing.T) {
	f := newZeroIdleFixture(t, 26)

	f.poll()
	require.Zero(t, f.actions(), "entering zero does not act before the delay")
	f.advance(9 * time.Second)
	f.poll()
	require.Zero(t, f.actions(), "9s is not sustained yet")
	f.advance(time.Second)
	f.poll()

	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, f.recordedOrder(),
		"the sustained-empty pass is the thorough one")

	// Wait the low-yield cooldown out as well. Once it has expired, a footprint or
	// goroutine drop that the legacy trigger would treat as a real opportunity must
	// still not re-arm the same empty episode: the latch, not a shortening cooldown, is
	// what keeps this quiet.
	require.True(t, f.adaptiveTimer.clockNow().Before(f.adaptiveTimer.idleCooldownUntil))
	f.advance(time.Hour)
	f.poll()
	require.Equal(t, uint64(1), f.actions())

	f.setUsage(27)
	f.poll()
	f.setUsage(26)
	f.adaptiveTimer.lastGoroutines = 10000
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions(),
		"threshold/jitter/goroutine drift must not re-arm an empty episode")

	// Only a real new session re-arms it. Its sequence changes even though the sampled
	// count at both ends is zero (the short-session case).
	f.conns.seq.Add(1)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
}

func TestZeroIdleShortSessionBetweenPollsRestartsTheDelay(t *testing.T) {
	f := newZeroIdleFixture(t, 26)

	f.poll()
	f.advance(4 * time.Second)
	f.conns.seq.Add(1) // a short session opened and closed between samples; Count is still 0
	f.poll()
	f.advance(5 * time.Second)
	f.poll()
	require.Zero(t, f.actions(), "the new business restarted the 10s sustain window")
	f.advance(5 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
}

func TestZeroIdleActiveConnectionClosesTheEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)

	f.poll()
	f.advance(5 * time.Second)
	f.conns.count.Store(1)
	f.poll()
	require.False(t, f.zeroIdleActiveNow())

	f.advance(5 * time.Second)
	f.poll()
	require.Zero(t, f.actions(), "a non-zero count is not an idle opportunity")

	f.conns.count.Store(0)
	f.poll()
	require.True(t, f.zeroIdleActiveNow())
	f.advance(9 * time.Second)
	f.poll()
	require.Zero(t, f.actions(), "the new empty episode starts its own delay")
	f.advance(time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
}

func TestZeroIdleBelowResumeWaitsForLaterCrossing(t *testing.T) {
	f := newZeroIdleFixture(t, 22)
	f.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }

	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	require.Zero(t, f.actions(), "at 22 MiB the sustained-empty trigger asks nothing")

	f.setUsage(24)
	f.advance(time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"cache", "pools"}, f.recordedOrder(),
		"the fresh post-L2 footprint is 24 MiB and the runtime has nothing to reclaim")
}

func TestZeroIdleQuietClaimConsumesTheEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 22)

	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"runtime"}, f.recordedOrder(),
		"below resume, the quiet runtime-only pass owns the first claim")
	require.True(t, f.zeroIdleConsumedNow(),
		"quiet and the sustained-empty pass share the same one-shot latch")

	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions(), "the same below-resume zero episode stays quiet")

	f.advance(defaultZeroIdleSustain)
	f.setUsage(24)
	f.poll()
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions(),
		"the episode is spent even after crossing the resume line")

	f.conns.seq.Add(1)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
}

func TestZeroIdleQuietRearmsOnShortSessionSequence(t *testing.T) {
	f := newZeroIdleFixture(t, 22)

	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"runtime"}, f.recordedOrder())

	// A real short session only changes the activity sequence; the sampled count stays
	// zero. The unified episode latch re-arms, and once 1s has passed the quiet phase is
	// allowed to release again for this new session (the old connection-rise latch
	// could never re-arm on this shape).
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions())
	f.conns.seq.Add(1)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
	require.Equal(t, []string{"runtime", "runtime"}, f.recordedOrder())
}

func TestZeroIdleThoroughPassBlocksLaterQuietInTheSameEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)

	f.startSustainedZeroIdle(t)
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.True(t, f.zeroIdleConsumedNow())

	// After the pass the footprint falls below the resume line. The quiet phase would
	// otherwise be eligible after the 30s cooldown, but it shares the empty episode's
	// latch and must not collect again.
	f.setUsage(22)
	f.advance(time.Minute)
	f.poll()
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions())
}

func TestZeroIdleHighYieldPassDoesNotReactivateLegacyIdle(t *testing.T) {
	f := newZeroIdleFixture(t, 35)
	f.adaptiveTimer.trimCaches = func(context.Context) int {
		f.note("cache")
		f.setUsage(33)
		return 4
	}
	f.adaptiveTimer.trimMemory = func(context.Context) {
		f.note("pools")
		f.setUsage(31)
	}

	f.startSustainedZeroIdle(t)
	snapshot := waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, f.recordedOrder())
	require.False(t, snapshot.Recent[0].LowYield,
		"the fixture's pass is a high-yield one, so no low-yield cooldown is set")
	require.True(t, f.adaptiveTimer.idleCooldownUntil.IsZero())

	// After a high-yield pass the legacy drop path would otherwise see the pass's own
	// footprint drop (lastUsage was 35, now 31) as a fresh opportunity. The episode
	// latch must keep it quiet - even after the cooldown would have expired and after
	// a further threshold-sized drop.
	f.advance(2 * time.Second)
	f.poll()
	require.Equal(t, uint64(1), f.actions())
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions())
	f.setUsage(32)
	f.poll()
	f.setUsage(31)
	f.advance(time.Second)
	f.poll()
	require.Equal(t, uint64(1), f.actions())

	// A real new session (activity sequence change, count stays zero) is the only way
	// to get another ordinary pass.
	f.conns.seq.Add(1)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
}

func TestZeroIdleThoroughRuntimeGateUsesPostLayerFootprint(t *testing.T) {
	t.Run("skip gc after holders drop below armed and nothing is reclaimable", func(t *testing.T) {
		f := newZeroIdleFixture(t, 35)
		f.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
		f.adaptiveTimer.trimCaches = func(context.Context) int {
			f.note("cache")
			f.setUsage(30)
			return 0
		}
		f.adaptiveTimer.trimMemory = func(context.Context) {
			f.note("pools")
			f.setUsage(24)
		}

		f.startSustainedZeroIdle(t)
		snapshot := waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
		require.Equal(t, []string{"cache", "pools"}, f.recordedOrder())
		require.Zero(t, f.frees, "the trigger-time 35 MiB sample is not the L3 gate")
		require.Equal(t, "pools", snapshot.Recent[0].Stage)
		require.Equal(t, uint64(35*1024*1024), snapshot.Recent[0].BeforeBytes)
		require.Equal(t, uint64(24*1024*1024), snapshot.Recent[0].AfterBytes)
	})

	t.Run("gc when the runtime reports reclaimable pages after L2", func(t *testing.T) {
		f := newZeroIdleFixture(t, 35)
		f.adaptiveTimer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
		f.adaptiveTimer.trimMemory = func(context.Context) {
			f.note("pools")
			f.setUsage(24)
		}

		f.startSustainedZeroIdle(t)
		waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
		require.Equal(t, []string{"cache", "pools", "runtime"}, f.recordedOrder())
		require.Equal(t, 1, f.frees)
	})

	t.Run("gc when the fresh footprint is at armed even with a quiet runtime metric", func(t *testing.T) {
		f := newZeroIdleFixture(t, 35)
		f.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
		f.adaptiveTimer.trimMemory = func(context.Context) {
			f.note("pools")
			f.setUsage(31)
		}

		f.startSustainedZeroIdle(t)
		waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
		require.Equal(t, []string{"cache", "pools", "runtime"}, f.recordedOrder())
		require.Equal(t, 1, f.frees)
	})
}

func TestZeroIdleUnknownActivityDoesNotArm(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.adaptiveTimer.connectionActivity = nil

	f.poll()
	f.advance(2 * defaultZeroIdleSustain)
	f.poll()
	require.Zero(t, f.actions(), "without an activity counter the timer must not guess from Count()")
	require.False(t, f.zeroIdleActiveNow())
}

func TestZeroIdleMissingConnectionCountDoesNotArm(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.adaptiveTimer.connections = nil

	f.poll()
	f.advance(2 * defaultZeroIdleSustain)
	f.poll()
	require.Zero(t, f.actions(), "a missing count is unknown, not zero connections")
	require.False(t, f.zeroIdleActiveNow())
}

func TestZeroIdlePendingFlowPostponesEvaluation(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.conns.busy.Store(true)

	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	require.Zero(t, f.actions(), "a pending dial is not an empty process even though Count() is zero")

	f.conns.busy.Store(false)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
}

func TestZeroIdlePostClosePassConsumesTheEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(2 * time.Second)
	require.True(t, f.adaptiveTimer.requestPostCloseReclaim())

	// The fixture's sampling floor is its one-hour post-close grace too. Advance past
	// it; the zero deadline has also elapsed.
	f.advance(time.Hour)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	snapshot := f.observer.snapshot(*f.clock)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[0].Kind)
	require.True(t, f.zeroIdleConsumedNow(),
		"an accepted explicit close-all pass already covers this empty episode")

	f.poll()
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions(),
		"the automatic thorough pass must not repeat the explicit pass in the same episode")
}

func TestZeroIdleCrisisPassConsumesTheEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(5 * time.Second)
	f.setUsage(41)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.True(t, f.zeroIdleConsumedNow(),
		"the crisis already covered this empty episode's reclaim")

	f.advance(5 * time.Second)
	f.setUsage(35)
	f.poll()
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions(),
		"the ordinary thorough pass must not follow the crisis in the same episode")
}

func TestZeroIdleReportOnlyCrisisDoesNotConsumeEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(5 * time.Second)
	f.adaptiveTimer.killerDisabled = true
	f.setUsage(41)
	f.poll()
	snapshot := waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[0].Kind)
	require.False(t, f.zeroIdleConsumedNow(),
		"report-only crisis did not retire pools and must not consume the episode")

	f.advance(5 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
}

func TestZeroIdleCrisisCheapPhaseRevokeDoesNotConsumeEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(5 * time.Second)
	f.setUsage(41)
	f.adaptiveTimer.trimCaches = func(context.Context) int {
		f.note("cache")
		f.setUsage(25)
		return 3
	}
	f.poll()
	snapshot := waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[0].Kind)
	require.False(t, f.zeroIdleConsumedNow(),
		"a revoked crisis only ran the cheap phase (no L2) and must not consume the episode")

	f.advance(5 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
}

func TestZeroIdlePressurePassLeavesTheOrdinaryEpisodeOpen(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(5 * time.Second)
	f.adaptiveTimer.notifyPressure()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.False(t, f.zeroIdleConsumedNow(),
		"the pressure pass only collects the runtime; it did not cover L1/L2")

	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(2), f.actions(),
		"the empty episode gets its one thorough pass after the independent pressure pass")
}

func TestZeroIdlePressureReplacingPendingThoroughKeepsEpisodeRetryable(t *testing.T) {
	misses := 0
	for i := 0; i < 30; i++ {
		f := newZeroIdleFixture(t, 26)
		f.poll()
		f.advance(defaultZeroIdleSustain)
		f.poll() // due: enqueues the thorough idle and wakes the executor
		f.adaptiveTimer.notifyPressure()
		require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
		f.advance(time.Second)
		f.poll()
		require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
		if f.actions() < 2 {
			misses++
			t.Logf("iter %d: actions=%d order=%v consumed=%v", i, f.actions(), f.recordedOrder(), f.zeroIdleConsumedNow())
		}
	}
	require.Zero(t, misses,
		"pressure replaced the pending thorough idle; the episode must stay retryable")
}

func TestZeroIdleClaimMissKeepsTheEpisodeRetryable(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(defaultZeroIdleSustain)

	blocked := startBlockedGuardClaim(t, f.layeredTimer)
	f.poll()
	require.Eventually(t, func() bool { return blocked.guard.ReclaimClaim().Stats().Skipped >= 1 },
		5*time.Second, time.Millisecond, "the idle executor never attempted the shared claim")
	require.Zero(t, f.actions())
	require.False(t, f.zeroIdleConsumedNow(),
		"a claim miss must hand the one-shot episode back to later polling")

	blocked.letGo(t)
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	f.advance(time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
}

func TestZeroIdleNewTrafficBeforeExecutionCancelsThorough(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(defaultZeroIdleSustain)

	// Hold the layer lock so the request is dequeued and owns the shared claim but
	// cannot enter L1 yet. New business then arrives in exactly that window.
	f.adaptiveTimer.releaseAccess.Lock()
	f.poll()
	f.conns.seq.Add(1)
	f.conns.count.Store(1)
	f.adaptiveTimer.releaseAccess.Unlock()
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)

	require.Zero(t, f.actions())
	require.Empty(t, f.recordedOrder(), "the stale thorough pass must not enter L1 after new business arrived")
	require.False(t, f.zeroIdleConsumedNow())

	// The new active session closes the old episode; the next empty interval starts a
	// fresh 10s window and is still served once.
	f.poll()
	require.False(t, f.zeroIdleActiveNow())
	f.conns.count.Store(0)
	f.poll()
	require.True(t, f.zeroIdleActiveNow())
	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
}

func TestZeroIdleNewTrafficBetweenL1AndL2StopsThePass(t *testing.T) {
	f := newZeroIdleFixture(t, 35)
	entered := make(chan struct{})
	release := make(chan struct{})
	f.adaptiveTimer.trimCaches = func(context.Context) int {
		f.note("cache")
		close(entered)
		<-release
		return 0
	}

	f.poll()
	f.advance(defaultZeroIdleSustain)
	f.poll()
	<-entered
	f.conns.seq.Add(1)
	f.conns.count.Store(1)
	close(release)
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)

	require.Equal(t, []string{"cache"}, f.recordedOrder(),
		"only the harmless L1 ran; L2 must not touch pools after new traffic arrived")
	require.Zero(t, f.frees)
	require.False(t, f.zeroIdleConsumedNow())
	snapshot := f.observer.snapshot(*f.clock)
	require.Len(t, snapshot.Recent, 1)
	require.Contains(t, snapshot.Recent[0].Stage, "activity resumed")
}

func TestZeroIdleQuietClaimMissKeepsEpisodeRetryable(t *testing.T) {
	f := newZeroIdleFixture(t, 22)
	blocked := startBlockedGuardClaim(t, f.layeredTimer)
	f.poll()
	require.Eventually(t, func() bool { return blocked.guard.ReclaimClaim().Stats().Skipped >= 1 },
		5*time.Second, time.Millisecond, "the quiet executor never attempted the shared claim")
	require.Zero(t, f.actions())
	require.False(t, f.zeroIdleConsumedNow(),
		"a quiet pass that never ran must not spend the empty episode")

	blocked.letGo(t)
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	f.advance(2 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"runtime"}, f.recordedOrder())
}

func TestZeroIdlePressureReplacingPendingQuietKeepsEpisodeRetryable(t *testing.T) {
	f := newZeroIdleFixture(t, 22)
	f.poll() // quiet request is pending
	f.adaptiveTimer.notifyPressure()
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	f.advance(2 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 2)
}

func TestZeroIdleNewTrafficBeforeQuietExecutionCancelsQuiet(t *testing.T) {
	f := newZeroIdleFixture(t, 22)
	f.adaptiveTimer.releaseAccess.Lock()
	f.poll() // zero starts, quiet is submitted, executor blocks at the layer lock
	f.conns.seq.Add(1)
	f.conns.count.Store(1)
	f.adaptiveTimer.releaseAccess.Unlock()
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	require.Zero(t, f.actions())
	require.Empty(t, f.recordedOrder())
	require.False(t, f.zeroIdleConsumedNow())

	// Return to zero: the next episode is still eligible for its quiet pass.
	f.poll()
	f.conns.count.Store(0)
	f.advance(2 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
}

func TestZeroIdleReportOnlyCrisisAfterQueuedThoroughDoesNotSpendEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	f.adaptiveTimer.trimCaches = func(context.Context) int {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		f.note("cache")
		return 0
	}
	f.adaptiveTimer.killerDisabled = true

	f.poll() // due: thorough enters L1 and blocks
	<-entered
	f.setUsage(40)
	f.poll() // a report-only crisis is queued behind the in-flight thorough
	close(release)
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)

	require.Equal(t, uint64(2), f.actions())
	require.NotContains(t, f.recordedOrder(), "pools")
	require.False(t, f.zeroIdleConsumedNow(),
		"report-only crisis did not cover L2; the aborted thorough must hand the episode back")

	f.advance(time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 3)
	require.Contains(t, f.recordedOrder(), "pools",
		"the untouched layer gets its one thorough pass after the report-only crisis")
}

func TestZeroIdleRevokedCrisisAfterQueuedThoroughLeavesEpisodeRetryable(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.poll()
	f.advance(defaultZeroIdleSustain)
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	f.adaptiveTimer.trimCaches = func(context.Context) int {
		n := calls.Add(1)
		f.note("cache")
		if n == 1 {
			close(entered)
			<-release
		}
		if n == 2 {
			f.setUsage(31) // the queued crisis's cheap phase recovers below the 35 line
		}
		return 0
	}

	f.poll() // due: thorough enters L1 and blocks
	<-entered
	f.setUsage(40)
	f.poll() // a real crisis is queued behind the in-flight thorough
	close(release)
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)

	require.Equal(t, uint64(2), f.actions())
	require.NotContains(t, f.recordedOrder(), "pools")
	require.False(t, f.zeroIdleConsumedNow(),
		"a cheap-phase-revoked crisis did not cover L2; the aborted thorough must hand back the episode")

	f.advance(time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 3)
	require.Contains(t, f.recordedOrder(), "pools",
		"the next ordinary poll supplies the thorough pass the revoked crisis did not run")
}

func TestZeroIdleNewTrafficDuringL3DecisionCancelsForcedGC(t *testing.T) {
	f := newZeroIdleFixture(t, 26)
	f.adaptiveTimer.runtimeReclaimable = func() uint64 {
		// The runtime's reclaimable figure is read after the L2 boundary check. New
		// business arriving during that read must still cancel the forced collection.
		f.conns.seq.Add(1)
		f.conns.busy.Store(true)
		return defaultIdleBenefitFloor
	}

	f.startSustainedZeroIdle(t)
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, []string{"cache", "pools"}, f.recordedOrder(),
		"only the completed L1/L2 layers remain; the L3 runtime layer must not run")
	require.Zero(t, f.frees, "no forced GC after new traffic arrived during the L3 decision")
	require.False(t, f.zeroIdleConsumedNow())
	snapshot := f.observer.snapshot(*f.clock)
	require.Len(t, snapshot.Recent, 1)
	require.Contains(t, snapshot.Recent[0].Stage, "activity resumed")
}

func TestZeroIdleQuietDeclinedAtExecutionDoesNotSpendEpisode(t *testing.T) {
	f := newZeroIdleFixture(t, 22)
	var reads atomic.Int32
	f.adaptiveTimer.runtimeReclaimable = func() uint64 {
		if reads.Add(1) == 1 {
			return defaultIdleBenefitFloor
		}
		return 0
	}

	f.poll() // the submission-time gate sees enough reclaimable pages and queues quiet
	require.Eventually(t, f.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	require.Empty(t, f.recordedOrder(), "the execution-time runtime gate declined: no action ran")
	require.False(t, f.zeroIdleConsumedNow(),
		"a quiet pass that did not collect must keep the episode eligible for a future L1/L2 crossing")

	f.setUsage(24)
	f.advance(defaultZeroIdleSustain)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Contains(t, f.recordedOrder(), "pools",
		"the same empty episode crosses 23 MiB and gets the layered pass")

	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions(),
		"after the successful thorough pass this episode stays spent")
}

func TestZeroIdleStopBeforeDeadlineLeavesNoCallback(t *testing.T) {
	f := newZeroIdleFixture(t, 26)

	f.poll()
	f.advance(5 * time.Second)
	f.adaptiveTimer.stop()
	f.advance(defaultZeroIdleSustain)
	f.adaptiveTimer.poll() // a poll that was already queued after stop must be a no-op
	require.Zero(t, f.actions())
	require.False(t, f.zeroIdleConsumedNow())
}
