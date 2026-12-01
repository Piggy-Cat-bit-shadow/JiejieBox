package oomkiller

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// The explicit post-close pass.
//
// # What these tests pin, and what they do not
//
// They pin the DECISION and the scheduling contract on synthetic footprints: the pass runs below
// the idle resume line, it does not lose the request to the idle cooldown or a busy executor, it
// runs L2 and one GC even when L1 paid, it does not repeat without a new request, it yields to a
// crisis, and stop discards it without touching an owner. No real device, NetworkExtension or
// byte-level reclaim is measured here; the before/after numbers are the injected fixture's.

// newPostCloseTimer is the NetworkExtension fixture for this file: the canonical 50 MiB budget,
// 100 ms sampling floor and a 27-46 MiB synthetic footprint.
func newPostCloseTimer(t *testing.T, usageMiB uint64) (*layeredTimer, *reclaimObserver, *time.Time) {
	t.Helper()
	fixture, observer, clock := newObservedTimer(t)
	fixture.adaptiveTimer.policyMode = policyModeNetworkExtension
	fixture.adaptiveTimer.minInterval = defaultMinInterval
	fixture.adaptiveTimer.maxInterval = defaultMaxInterval
	// The explicit branch must not need the runtime metric: /memory/classes/heap/free can read zero
	// while an L2 walk has just released a large reference graph, which is exactly the reported
	// case. Every explicit test therefore runs with NO runtime evidence and still expects the GC.
	fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
	fixture.setUsage(usageMiB)
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(usageMiB) }
	return fixture, observer, clock
}

// executorIdle reports whether the single reclaim executor has nothing queued and nothing running.
func (t *adaptiveTimer) executorIdle() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return t.pendingReclaim == nil && t.inFlightReclaim == reclaimNone
}

func waitForReclaimActions(t *testing.T, timer *adaptiveTimer, observer *reclaimObserver, clock *time.Time, want uint64) reclaimSnapshot {
	t.Helper()
	// The executor reads the clock again while it finishes the action (lastRelease), so the test
	// must not advance the simulated clock until the action is recorded AND the worker is idle.
	require.Eventually(t, func() bool {
		return observer.snapshot(*clock).Actions >= want && timer.executorIdle()
	}, 5*time.Second, time.Millisecond)
	return observer.snapshot(*clock)
}

func acknowledgeGrace(t *testing.T, timer *adaptiveTimer, clock *time.Time) {
	t.Helper()
	*clock = clock.Add(timer.minInterval)
	timer.poll()
}

// The reproduction that motivated the pass: 27 MiB is below the idle resume line (30 MiB), so no
// automatic opportunity can exist there - and the process still holds the closed connections'
// memory. The explicit request must run the whole ladder and the GC.
func TestPostCloseReclaimRunsBelowResumeAt27MiB(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"the explicit pass must run L1, L2 and the forced GC below the resume line")
	require.Equal(t, uint64(1), snapshot.Actions)

	action := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindPostClose, action.Kind)
	require.Equal(t, "runtime", action.Stage, "the stage also states that the GC layer ran")
	require.Equal(t, uint64(27*1024*1024), action.BeforeBytes)
	require.True(t, action.LowYield, "sanity: the fixture's gain is zero")
}

// The request must not be consumed by the idle low-yield cooldown: a close-all inside that window
// is a user action, not a repeated automatic pass.
func TestPostCloseReclaimRunsInsideTheIdleCooldown(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	fixture.adaptiveTimer.lastUsage = 35 * 1024 * 1024
	*clock = clock.Add(time.Minute)
	fixture.adaptiveTimer.lastRelease = *clock
	fixture.adaptiveTimer.idleCooldownUntil = clock.Add(defaultIdleCooldown)

	// Proof the ordinary idle path is genuinely suppressed at this instant.
	fixture.adaptiveTimer.releaseIdleMemory(idleSample(33), 10)
	require.Empty(t, fixture.recordedOrder(), "the automatic idle pass must stay in its cooldown")

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder())
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[0].Kind,
		"the explicit pass ran even though the automatic path was cooling down")
}

// The explicit pass must not stop at L1 even when the cache trim pays: a 3 MiB gain is far above
// the 512 KiB floor that ends the ordinary ladder.
func TestPostCloseReclaimRunsPoolsAndGCWhenTheCacheLayerPays(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	fixture.adaptiveTimer.lastUsage = 35 * 1024 * 1024
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.note("cache")
		fixture.setUsage(30)
		return 9
	}
	fixture.adaptiveTimer.trimMemory = func(context.Context) {
		fixture.note("pools")
		fixture.setUsage(29)
	}

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"a paying L1 must not end the explicit pass")
	action := snapshot.Recent[0]
	require.Equal(t, uint64(33*1024*1024), action.BeforeBytes)
	require.Equal(t, uint64(29*1024*1024), action.AfterBytes)
	require.Equal(t, uint64(4*1024*1024), action.GainBytes)
	require.True(t, action.CacheEntriesKnown)
	require.Equal(t, 9, action.CacheEntriesRemoved)
	require.Equal(t, "runtime", action.Stage, "the final layer ran after pools, not instead of them")
}

// One request is one pass. A stable footprint after it, even past the cooldown, must not re-run
// anything: the intent was consumed by the pass, and nothing inferred a new one.
func TestPostCloseReclaimDoesNotRepeatWithoutANewRequest(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)

	*clock = clock.Add(defaultIdleCooldown + time.Second)
	for range 5 {
		fixture.adaptiveTimer.poll()
		*clock = clock.Add(defaultMinInterval)
	}
	require.Eventually(t, fixture.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"a stable footprint with no new request must not repeat the explicit pass")
}

// A busy executor does not consume the request. A pressure pass occupies the only executor; the
// armed post-close request survives it and runs when the executor is free.
func TestPostCloseReclaimWaitsForTheBusyExecutor(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fixture.adaptiveTimer.cleanupHook = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	fixture.adaptiveTimer.notifyPressure()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the pressure pass never reached the executor")
	}

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	require.Zero(t, observer.snapshot(*clock).Actions,
		"the explicit pass must wait for the executor rather than run concurrently")

	close(release)
	require.Eventually(t, func() bool {
		return fixture.adaptiveTimer.executorIdle() && observer.snapshot(*clock).Actions >= 1
	}, 5*time.Second, time.Millisecond)
	require.Equal(t, reclaimActionKindPressure, observer.snapshot(*clock).Recent[0].Kind)

	// The armed intent survived the busy period; the next observation runs it.
	fixture.adaptiveTimer.poll()
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind)
	require.Equal(t, []string{"runtime", "cache", "pools", "runtime"}, fixture.recordedOrder())
}

// Pressure/crisis outrank the explicit pass. A threshold poll queues the crisis and does not touch
// the armed request; the explicit pass runs after the destructive action, not before it.
func TestCrisisOutranksThePostCloseRequest(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(46) }
	fixture.setUsage(46)
	var resets atomic.Int32
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) { resets.Add(1) }

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	first := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, int32(1), resets.Load())
	require.Equal(t, reclaimActionKindCrisis, first.Recent[0].Kind)

	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(33) }
	fixture.setUsage(33)
	fixture.adaptiveTimer.poll()

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind,
		"the explicit request must survive the crisis and run after it")
	require.Equal(t, int32(1), resets.Load(), "the explicit pass must never reset the network")
}

// An armed request that stop() reaches before it runs is discarded: the service is closing, and a
// pass would be work for a lifecycle that has ended.
func TestStopDropsAnArmedPostCloseRequest(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	fixture.adaptiveTimer.stop()
	require.False(t, fixture.adaptiveTimer.requestPostCloseReclaim())

	*clock = clock.Add(time.Second)
	fixture.adaptiveTimer.poll()
	require.Empty(t, fixture.recordedOrder())
	require.Zero(t, observer.snapshot(*clock).Actions)
}

// An in-flight request that loses the race with stop() must not touch a single owner: it is already
// on the executor, so stop waits for it, and its first cancellation point stands it down.
func TestStopDoesNotLetAnInFlightPostClosePassTouchOwners(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	*clock = clock.Add(fixture.adaptiveTimer.minInterval)

	// Hold the destructive section so the request is taken by the executor but cannot start.
	fixture.adaptiveTimer.releaseAccess.Lock()
	unlocked := false
	defer func() {
		if !unlocked {
			fixture.adaptiveTimer.releaseAccess.Unlock()
		}
	}()

	fixture.adaptiveTimer.poll()
	waitForTimerState(t, fixture.adaptiveTimer, "the explicit pass to be in flight", func() bool {
		fixture.adaptiveTimer.access.Lock()
		defer fixture.adaptiveTimer.access.Unlock()
		return fixture.adaptiveTimer.inFlightReclaim == reclaimPostClose
	})

	stopDone := make(chan struct{})
	go func() {
		fixture.adaptiveTimer.stop()
		close(stopDone)
	}()
	waitForTimerState(t, fixture.adaptiveTimer, "stop to close the lifecycle", func() bool {
		fixture.adaptiveTimer.access.Lock()
		defer fixture.adaptiveTimer.access.Unlock()
		return fixture.adaptiveTimer.reclaimStopped
	})

	fixture.adaptiveTimer.releaseAccess.Unlock()
	unlocked = true
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not return after the cancelled explicit pass finished")
	}
	require.Empty(t, fixture.recordedOrder(), "a cancelled pass must not touch caches or pools")
	require.Zero(t, observer.snapshot(*clock).Actions)
}

// The explicit branch is scoped to the iOS NetworkExtension policy. A memory_limit (desktop,
// Android) timer refuses the request before it changes any state.
func TestPostCloseRequestIsScopedToTheNetworkExtension(t *testing.T) {
	fixture := newLayeredTimer(t, 33)
	timer := fixture.adaptiveTimer

	require.False(t, timer.requestPostCloseReclaim(), "a non-NetworkExtension policy must not arm the pass")
	timer.policyMode = policyModeNetworkExtension
	require.True(t, timer.requestPostCloseReclaim())
	require.True(t, timer.requestPostCloseReclaim(), "a click while the pass is armed is merged")
	timer.stop()
	require.False(t, timer.requestPostCloseReclaim(), "a stopped lifecycle must refuse a late request")
}

// Repeated clicks are one armed pass, and a click after the previous pass started is a DELAYED
// recheck rather than a refusal: the first pass cannot have measured connections that finished
// their teardown after it walked its layers. The cost interval bounds the recheck, so taps still
// cannot become a GC loop.
func TestPostCloseRequestMergesAndDefersTheNextPass(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim(),
		"a click inside the cost throttle is deferred, not refused: the pass started after the close")
	fixture.adaptiveTimer.poll()
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"the deferral must not turn a repeated click into an immediate second GC")
	*clock = clock.Add(defaultReleaseInterval)
	fixture.adaptiveTimer.poll()
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind,
		"after the cost interval the deferred recheck is the one pass that runs")
}

// The old idle record claimed the runtime layer even when no GC ran. The record now names the last
// layer that EXECUTED, so "runtime" in the stage is also the answer to "did the collection run",
// and the metadata entry carries that corrected stage without any new field.
func TestIdleRecordNamesTheLayerThatRan(t *testing.T) {
	fixture, observer, clock := newObservedTimer(t)
	fixture.setUsage(33)
	fixture.adaptiveTimer.lastUsage = 35 * 1024 * 1024
	fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
	fixture.adaptiveTimer.trimCaches = func(context.Context) int { return 0 }
	fixture.adaptiveTimer.trimMemory = func(context.Context) {}

	fixture.release()

	action := observer.snapshot(*clock).Recent[0]
	require.Equal(t, reclaimActionKindIdle, action.Kind)
	require.Equal(t, "pools", action.Stage, "a pass that stopped at L2 must not claim the runtime layer")

	document, isDocument := observer.metadata(*clock).(map[string]any)
	require.True(t, isDocument)
	recent := document["recent"].([]any)
	entry := recent[0].(map[string]any)
	require.Equal(t, "pools", entry["stage"])
	require.NotContains(t, entry, "forcedGC", "the action's shape is fixed; the stage carries the fact")
	require.NotContains(t, entry, "layers")
	require.NotContains(t, entry, "trigger")

	// And the positive half: when the runtime layer does run, the record says so.
	other, otherObserver, otherClock := newObservedTimer(t)
	other.setUsage(33)
	other.adaptiveTimer.lastUsage = 35 * 1024 * 1024
	other.release()
	action = otherObserver.snapshot(*otherClock).Recent[0]
	require.Equal(t, "runtime", action.Stage)
}

// The grace is the whole reason the pass is not run in the same instant as the close: the sockets
// are closed when the RPC returns, but the teardown that drops the last references is not finished.
// A poll that arrives before postCloseEligibleAt must leave the request armed, and the first poll
// at/after it may consume it. Without this test the grace could be deleted and every other test
// would still pass, because they all advance the clock first.
func TestPostCloseReclaimWaitsForTheGrace(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	// Same instant: the timer is free, the request is armed, and the pass must still not start.
	fixture.adaptiveTimer.poll()
	require.True(t, fixture.adaptiveTimer.executorIdle(),
		"the grace must hold the request back even when the executor is idle")
	require.Empty(t, fixture.recordedOrder())
	require.Zero(t, observer.snapshot(*clock).Actions)

	*clock = clock.Add(fixture.adaptiveTimer.minInterval)
	fixture.adaptiveTimer.poll()
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[0].Kind)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder())
}

// A crisis that arrives while the explicit request is still QUEUED must replace it without
// consuming the intent. This is the path that the poll-priority test above does not reach: there
// the crisis is submitted before the explicit pass is queued at all.
//
// Both submits happen under the lifecycle lock, so the executor cannot observe the pending request
// between them - the interleaving is deterministic rather than a race the test hopes to hit.
func TestACrisisSupersedingAPendingPostCloseRequestDoesNotConsumeIt(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	var resets atomic.Int32
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) { resets.Add(1) }

	fixture.adaptiveTimer.access.Lock()
	fixture.adaptiveTimer.postCloseRequested = true
	fixture.adaptiveTimer.postCloseEligibleAt = time.Time{}
	require.True(t, fixture.adaptiveTimer.submitPostCloseLocked(idleSample(46), 10))
	require.Equal(t, reclaimPostClose, fixture.adaptiveTimer.pendingReclaim.kind)
	require.True(t, fixture.adaptiveTimer.submitCrisisLocked(idleSample(46), 10, false))
	require.Equal(t, reclaimCrisis, fixture.adaptiveTimer.pendingReclaim.kind)
	require.True(t, fixture.adaptiveTimer.postCloseRequested,
		"a superseded explicit request must stay armed for a later pass")
	fixture.adaptiveTimer.access.Unlock()

	first := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, reclaimActionKindCrisis, first.Recent[0].Kind)
	require.Equal(t, int32(1), resets.Load())

	// The surviving intent runs its own pass once the footprint is back below the trigger.
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(33) }
	fixture.setUsage(33)
	fixture.adaptiveTimer.poll()
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind)
	require.Equal(t, int32(1), resets.Load(), "the explicit pass must never reset the network")
}

// The daemon publishes the instance before Start() runs, so a close-all can arrive while
// startTimer is publishing the timer. The Service field is an atomic pointer for exactly that
// window; this test drives both sides concurrently so the race detector can see it. Without the
// atomic it is a plain read/write pair on a pointer the RPC goroutine reads.
func TestRequestPostCloseReclaimRacesStartTimerWithoutARace(t *testing.T) {
	service := &Service{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		timerConfig: timerConfig{
			policyMode:      policyModeMemoryLimit,
			memoryLimit:     50 * 1024 * 1024,
			minInterval:     time.Hour,
			maxInterval:     2 * time.Hour,
			safetyMargin:    5 * 1024 * 1024,
			hasSafetyMargin: true,
		},
		reclaim: newReclaimObserver(),
	}

	var requests sync.WaitGroup
	requests.Add(1)
	go func() {
		defer requests.Done()
		for range 200 {
			// A memory_limit build refuses the explicit branch, which is the point: the read of the
			// timer pointer must still be safe before, during and after startTimer publishes it.
			require.False(t, service.RequestPostCloseReclaim())
		}
	}()
	require.NoError(t, service.startTimer())
	requests.Wait()
	service.stopTimer()

	require.Equal(t, uint64(200), service.PostCloseReclaimRequests(),
		"every delivered request is counted, accepted or not")
}
