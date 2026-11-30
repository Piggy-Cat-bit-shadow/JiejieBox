package oomkiller

// The SECOND-BATCH contract of the explicit post-close pass.
//
// # The case these tests pin
//
// CloseAll closes the connections it can see at that instant. A first batch leaves the process, the
// explicit pass runs (L1, L2 and the forced GC), and only then does the SECOND batch finish its
// asynchronous teardown and the user taps close-all again inside the one-second cost throttle.
//
// The first pass could not have measured that second batch: it walked the caches and the pools
// before the batch's references were dropped. So an implementation that answers the second tap by
// (a) merging it into a pass that is already running or (b) refusing it because the cost throttle
// has not elapsed loses the only pass that could release the second batch, and the process keeps it
// until some unrelated later event.
//
// The required behaviour is "delayed, not dropped": the tap arms ONE deferred recheck, the cost
// throttle decides WHEN it runs (never sooner than defaultReleaseInterval after the previous pass
// started), repeated taps merge into that one recheck, and the recheck itself walks L1/L2 and runs
// the GC. These tests use the simulated clock, so the interleaving is exact and there is no sleep.

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// firstPassHasRun drives one complete explicit pass at the start of the simulated clock and returns
// the instant the pass started. The pass must have reached all three layers before the second batch
// is allowed to close: that is what makes "the first pass cannot cover the second batch" a fact of
// the fixture instead of an assumption.
func firstPassHasRun(t *testing.T, fixture *layeredTimer, observer *reclaimObserver, clock *time.Time) time.Time {
	t.Helper()
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"the first pass must have walked every layer before the second batch exists")
	require.Equal(t, reclaimActionKindPostClose, observer.snapshot(*clock).Recent[0].Kind)
	return *clock
}

// The second batch finishes after the first pass already completed. The tap arrives inside the
// one-second throttle. The intent must survive as a deferred recheck; the refusal path drops the
// only pass that can still cover the batch.
func TestPostCloseSecondBatchAfterTheFirstPassIsDeferredNotDropped(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	passStarted := firstPassHasRun(t, fixture, observer, clock)

	// The second batch's teardown completes 100 ms after the first pass started; the user taps
	// again at once, still far inside defaultReleaseInterval.
	*clock = passStarted.Add(100 * time.Millisecond)
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim(),
		"a close-all after the previous pass started must be deferred, not refused by the cost throttle")

	// The throttle is a delay, not an immediate second GC: at +200 ms the recheck is still armed
	// and the executor is idle.
	*clock = passStarted.Add(200 * time.Millisecond)
	fixture.adaptiveTimer.poll()
	require.True(t, fixture.adaptiveTimer.executorIdle())
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"the deferred recheck must wait for the cost interval instead of running back to back")

	// One cost interval after the first pass started, the recheck runs and walks the same layers.
	*clock = passStarted.Add(defaultReleaseInterval)
	fixture.adaptiveTimer.poll()
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind)
	require.Equal(t, []string{"cache", "pools", "runtime", "cache", "pools", "runtime"},
		fixture.recordedOrder(),
		"the deferred recheck must walk L1/L2 and run its own GC for the second batch")
}

// The second batch finishes while the first pass is already running. The tap merges into the
// in-flight pass, which cannot see the batch (it has already walked L1/L2). The intent must still
// survive as one deferred recheck instead of being consumed by the in-flight pass.
func TestPostCloseSecondBatchDuringTheFirstPassIsDeferredNotMerged(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	gcEntered := make(chan struct{})
	releaseGC := make(chan struct{})
	var firstGC sync.Once
	fixture.adaptiveTimer.freeOSMemory = func() {
		fixture.note("runtime")
		first := false
		firstGC.Do(func() {
			first = true
			close(gcEntered)
		})
		if first {
			<-releaseGC
		}
	}

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	select {
	case <-gcEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first pass never reached its GC layer")
	}
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"the first pass has already passed L1/L2 when the second batch is closed")

	// The user taps again while the first pass is still in its GC layer. The answer is true (the
	// tap was accepted), but acceptance alone is not the contract - a recheck must survive.
	*clock = clock.Add(100 * time.Millisecond)
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())

	close(releaseGC)
	waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"the in-flight pass must not be duplicated before the cost interval elapses")

	// After the first pass finishes, a poll inside the throttle must still not start a second GC.
	fixture.adaptiveTimer.poll()
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions)

	// One cost interval after the first pass started, the deferred recheck runs.
	*clock = clock.Add(defaultReleaseInterval)
	fixture.adaptiveTimer.poll()
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind)
	require.Equal(t, []string{"cache", "pools", "runtime", "cache", "pools", "runtime"},
		fixture.recordedOrder(),
		"the recheck armed by the in-flight tap must walk L1/L2 and run its own GC")
}
