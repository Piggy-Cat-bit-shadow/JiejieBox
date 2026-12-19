package oomkiller

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPostClosePassPressureNotificationKeepsExplicitIntentBounded is the R1-pressure combination:
// the ordinary idle path is genuinely inside its cooldown, then an explicit CloseAll request runs.
// While its L1 cache layer is executing, the Darwin critical-pressure callback fires twice. The
// explicit pass must keep its own layers (pressure does not drop them), the repeated pressure event
// must coalesce, and the executor must settle without a network reset or an unbounded replay.
func TestPostClosePassPressureNotificationKeepsExplicitIntentBounded(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	timer := fixture.adaptiveTimer
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }

	// Pin the ordinary idle path inside its cooldown: that path must not run by itself.
	fixture.setUsage(33)
	timer.lastUsage = 35 * 1024 * 1024
	*clock = clock.Add(time.Minute)
	timer.lastRelease = *clock
	timer.idleCooldownUntil = clock.Add(defaultIdleCooldown)
	timer.releaseIdleMemory(idleSample(33), 10)
	require.Empty(t, fixture.recordedOrder(), "ordinary idle must still be in its cooldown")

	baseTrim := timer.trimCaches
	var once sync.Once
	timer.trimCaches = func(ctx context.Context) int {
		once.Do(func() {
			timer.notifyPressure()
			timer.notifyPressure()
		})
		return baseTrim(ctx)
	}

	require.True(t, timer.requestPostCloseReclaim())
	acknowledgeGrace(t, timer, clock)
	snapshot := waitForReclaimActions(t, timer, observer, clock, 2)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	require.EqualValues(t, 2, snapshot.Actions, "one explicit pass plus one coalesced pressure pass")
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[0].Kind)
	require.Equal(t, "runtime", snapshot.Recent[0].Stage,
		"the explicit pass must retain and complete all of its own layers")
	require.Equal(t, reclaimActionKindPressure, snapshot.Recent[1].Kind,
		"the coalesced platform pressure is delivered after the in-flight explicit pass")
	require.Equal(t, "cache+gc", snapshot.Recent[1].Stage)
	require.Zero(t, resets.Load(), "neither explicit post-close nor critical pressure is a network reset")
	require.Empty(t, timer.postCloseRequestedParties, "the explicit intent was consumed exactly once")
	require.False(t, timer.postCloseRequested)
	require.False(t, timer.crisisInFlight)
	require.False(t, timer.pressureInFlight)
}

// TestExplicitCloseAllArrivingDuringIdleTrimIsNotMergedAway: an ordinary idle pass is already in
// its cache layer when a CloseAll request arrives. It must not be treated as covered by the idle
// pass: after the idle action completes, the explicit request runs its own full ladder with its
// operationID exactly once. Ordering is [idle action, post-close action].
func TestExplicitCloseAllArrivingDuringIdleTrimIsNotMergedAway(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	timer := fixture.adaptiveTimer
	timer.lastUsage = 35 * 1024 * 1024
	*clock = clock.Add(time.Minute)
	timer.lastRelease = clock.Add(-defaultReleaseInterval)
	var once sync.Once
	baseTrim := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		once.Do(func() {
			require.True(t, timer.requestPostCloseReclaimForOperation("closeall-during-idle-trim"))
		})
		return baseTrim(ctx)
	}
	timer.releaseIdleMemory(idleSample(33), 10)
	idleSnapshot := observer.snapshot(*clock)
	require.EqualValues(t, 1, idleSnapshot.Actions)
	require.Equal(t, reclaimActionKindIdle, idleSnapshot.Recent[0].Kind,
		"sanity: the ordinary idle pass was already executing before the CloseAll request")
	idleOrder := fixture.recordedOrder()
	require.NotEmpty(t, idleOrder)

	acknowledgeGrace(t, timer, clock)
	snapshot := waitForReclaimActions(t, timer, observer, clock, 2)
	require.EqualValues(t, 2, snapshot.Actions,
		"the in-flight ordinary trim must not consume or merge away the explicit CloseAll obligation")
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[1].Kind)
	require.Equal(t, "closeall-during-idle-trim", snapshot.Recent[1].OperationID)
	require.Equal(t, "runtime", snapshot.Recent[1].Stage)
	finalOrder := fixture.recordedOrder()
	require.Greater(t, len(finalOrder), len(idleOrder), "the explicit pass must add its own layers after idle finished")
	require.Equal(t, []string{"cache", "pools", "runtime"}, finalOrder[len(finalOrder)-3:],
		"the explicit pass ran its whole ladder after the idle trim completed")
}
