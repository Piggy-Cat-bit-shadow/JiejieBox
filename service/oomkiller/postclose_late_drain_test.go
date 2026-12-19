package oomkiller

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// postCloseDrainTestConnections supplies the optional CopyDrainObserver capability the reclaim
// timer reads from the production route.ConnectionManager. finishOne models the exact owner
// completion that matters: the copy goroutine has returned, so the completed counter advances
// and the active count falls. It is the only way these tests make a follow-up eligible.
type postCloseDrainTestConnections struct {
	adapter.ConnectionManager
	active    atomic.Int64
	completed atomic.Uint64
}

func (m *postCloseDrainTestConnections) Count() int { return int(m.active.Load()) }

func (m *postCloseDrainTestConnections) CopyDrainStats() adapter.CopyDrainStats {
	return adapter.CopyDrainStats{ActiveCopies: int(m.active.Load()), CompletedCopies: m.completed.Load()}
}

func (m *postCloseDrainTestConnections) finishOne() {
	m.completed.Add(1)
	m.active.Add(-1)
}

func lateDrainTimer(t *testing.T) (*layeredTimer, *reclaimObserver, *time.Time, *postCloseDrainTestConnections) {
	t.Helper()
	fixture, observer, clock := newPostCloseTimer(t, 27)
	connections := &postCloseDrainTestConnections{}
	connections.active.Store(1)
	fixture.adaptiveTimer.connections = connections
	return fixture, observer, clock, connections
}

// TestPostCloseReclaimFollowsOneActualLateCopyReturn is the positive late-return case. A real
// copy owner is still active when CloseAll called; the first explicit pass is held only to its
// bounded deadline and then runs while that owner still holds its buffer. When the owner later
// actually returns, ONE follow-up for the same operation is armed through the existing scheduler.
func TestPostCloseReclaimFollowsOneActualLateCopyReturn(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	const operation = "op-close-late"
	require.True(t, timer.requestPostCloseReclaimForOperation(operation))

	// At the old fixed 100 ms grace point the copy owner is still active, so the bounded wait
	// keeps the request armed rather than running a pass that cannot see the returned buffer.
	acknowledgeGrace(t, timer, clock)
	require.True(t, timer.postCloseRequested)
	require.Empty(t, fixture.recordedOrder())
	require.Zero(t, observer.snapshot(*clock).Actions)

	// The bounded deadline expires with the owner still active: the first pass runs and records
	// the snapshot that makes a later actual return observable.
	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, uint64(1), first.Actions)
	require.Equal(t, reclaimActionKindPostClose, first.Recent[0].Kind)
	require.Equal(t, operation, first.Recent[0].OperationID)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"all three explicit layers already ran while the copy owner still held its buffers")
	require.True(t, timer.postCloseLatePending,
		"a pass that started with active copies must remember the actual-return baseline")

	// The owner now actually returns its buffers. The next observation arms the single follow-up;
	// the postCloseLastPassAt throttle still applies, so a poll inside the interval runs no GC.
	connections.finishOne()
	*clock = clock.Add(defaultMinInterval)
	timer.poll()
	require.True(t, timer.postCloseRequested)
	require.True(t, timer.postCloseRequestedFollowUp)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions, "the throttle must still hold the follow-up")

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	second := waitForReclaimActions(t, timer, observer, clock, 2)
	require.Equal(t, uint64(2), second.Actions)
	require.Len(t, second.Recent, 2)
	require.Equal(t, operation, second.Recent[0].OperationID)
	require.Equal(t, operation, second.Recent[1].OperationID)
	require.Equal(t, reclaimActionKindPostClose, second.Recent[1].Kind)

	// A late return is bounded to one recheck: further polls observe no new completion and arm
	// no further pass, even after the throttle and cooldown have elapsed.
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, uint64(2), observer.snapshot(*clock).Actions,
		"the late-return follow-up must be at most once for this operation")
}

// TestPostCloseReclaimDoesNotFollowAnOwnerThatReturnedBeforeThePass covers the timely-return
// control. A copy that finishes inside the bounded wait is observed as already completed when
// the first pass snapshots the drain state; that pass covers it and no follow-up is armed.
func TestPostCloseReclaimDoesNotFollowAnOwnerThatReturnedBeforeThePass(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperation("op-close-timely"))

	*clock = clock.Add(defaultMinInterval)
	connections.finishOne()
	timer.poll() // completion is visible, but eligibility still holds the pass
	require.Zero(t, observer.snapshot(*clock).Actions)
	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, uint64(1), first.Actions)
	require.False(t, timer.postCloseLatePending)
	require.False(t, timer.postCloseRequested)
	require.False(t, timer.postCloseRequestedFollowUp)

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"a timely return was already covered by the first pass and must not cause a follow-up")
}

// TestPostCloseReclaimDoesNotChaseAnOwnerThatNeverReturns and the failed/lost completion path:
// the bounded first pass still runs at its deadline, but completed never advances. Polls must not
// re-arm the timer's pass, repeat GC, or turn a stuck owner into a collector loop.
func TestPostCloseReclaimDoesNotChaseAnOwnerThatNeverReturns(t *testing.T) {
	fixture, observer, clock, _ := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperation("op-close-stuck"))

	acknowledgeGrace(t, timer, clock)
	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, uint64(1), first.Actions)

	for range 4 {
		*clock = clock.Add(defaultReleaseInterval)
		timer.poll()
	}
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"an owner that never returned must not cause repeated post-close GC")
}

// TestPostCloseLateFollowUpIsDroppedOnStop: a pending late-return observation belongs to this
// timer/instance. Stopping the instance clears it, and a completion after stop cannot arm a pass
// against a new owner. The stop barrier also guarantees the old executor is gone.
func TestPostCloseLateFollowUpIsDroppedOnStop(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperation("op-close-stop"))
	acknowledgeGrace(t, timer, clock)
	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	require.Equal(t, uint64(1), waitForReclaimActions(t, timer, observer, clock, 1).Actions)
	require.True(t, timer.postCloseLatePending)

	require.NotNil(t, timer.stop())
	connections.finishOne() // late completion after the old lifecycle ended
	require.False(t, timer.postCloseLatePending)
	require.False(t, timer.postCloseRequested)
	require.False(t, timer.postCloseRequestedFollowUp)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"stop must drop the pending old-instance follow-up rather than writing to a new instance")
}
