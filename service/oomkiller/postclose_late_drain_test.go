package oomkiller

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

type postCloseTestBatch struct {
	total     int
	remaining atomic.Int32
}

func (b *postCloseTestBatch) Total() int     { return b.total }
func (b *postCloseTestBatch) Remaining() int { return int(b.remaining.Load()) }

type postCloseTestOwner struct {
	batches  []*postCloseTestBatch
	captured bool
}

// postCloseDrainTestConnections models the optional credentials exposed by the production
// route.ConnectionManager: each owner is a real copy-like participant; CloseAll captures the
// owners active at that instant (captureCloseAll) into a batch; finishing an owner decrements
// only batches that captured it. A copy that starts after the capture is unrelated to that batch.
type postCloseDrainTestConnections struct {
	adapter.ConnectionManager
	active    atomic.Int64
	completed atomic.Uint64
	mu        sync.Mutex
	owners    []*postCloseTestOwner
	lastBatch *postCloseTestBatch
}

func (m *postCloseDrainTestConnections) Count() int { return int(m.active.Load()) }

func (m *postCloseDrainTestConnections) CopyDrainStats() adapter.CopyDrainStats {
	return adapter.CopyDrainStats{ActiveCopies: int(m.active.Load()), CompletedCopies: m.completed.Load()}
}

func (m *postCloseDrainTestConnections) startOwner() {
	m.mu.Lock()
	m.owners = append(m.owners, &postCloseTestOwner{})
	m.mu.Unlock()
	m.active.Add(1)
}

func (m *postCloseDrainTestConnections) captureCloseAll() {
	m.mu.Lock()
	batch := &postCloseTestBatch{}
	for _, owner := range m.owners {
		if owner.captured {
			continue
		}
		owner.captured = true
		owner.batches = append(owner.batches, batch)
		batch.total++
	}
	batch.remaining.Store(int32(batch.total))
	m.lastBatch = batch
	m.mu.Unlock()
}

func (m *postCloseDrainTestConnections) finishOne() {
	m.mu.Lock()
	last := len(m.owners) - 1
	owner := m.owners[last]
	m.owners = m.owners[:last]
	for _, batch := range owner.batches {
		batch.remaining.Add(-1)
	}
	owner.batches = nil
	m.mu.Unlock()
	m.active.Add(-1)
	m.completed.Add(1)
}

func (m *postCloseDrainTestConnections) LastCloseAllCopyBatch() adapter.CopyOwnerBatch {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lastBatch == nil {
		return nil
	}
	return m.lastBatch
}

func lateDrainTimerN(t *testing.T, owners int) (*layeredTimer, *reclaimObserver, *time.Time, *postCloseDrainTestConnections) {
	t.Helper()
	fixture, observer, clock := newPostCloseTimer(t, 27)
	connections := &postCloseDrainTestConnections{}
	for range owners {
		connections.startOwner()
	}
	connections.captureCloseAll()
	fixture.adaptiveTimer.connections = connections
	return fixture, observer, clock, connections
}

func lateDrainTimer(t *testing.T) (*layeredTimer, *reclaimObserver, *time.Time, *postCloseDrainTestConnections) {
	return lateDrainTimerN(t, 1)
}

func firstLateDrainPass(t *testing.T, fixture *layeredTimer, observer *reclaimObserver, clock *time.Time) {
	t.Helper()
	timer := fixture.adaptiveTimer
	connections := fixture.adaptiveTimer.connections.(*postCloseDrainTestConnections)
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-late", connections.LastCloseAllCopyBatch()))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	require.EqualValues(t, 1, waitForReclaimActions(t, timer, observer, clock, 1).Actions)
	require.NotEmpty(t, timer.postCloseLateObservations)
}

// TestPostCloseReclaimFollowsOneActualLateCopyReturn is the positive late-return case. The
// captured owner is still active when CloseAll called; the first explicit pass is held only to
// its bounded deadline and runs while that owner still holds its buffer. When it actually returns,
// ONE follow-up for the same operation is armed through the existing scheduler.
func TestPostCloseReclaimFollowsOneActualLateCopyReturn(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	const operation = "op-close-late"
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch(operation, connections.LastCloseAllCopyBatch()))

	acknowledgeGrace(t, timer, clock)
	require.True(t, timer.postCloseRequested)
	require.Empty(t, fixture.recordedOrder())
	require.Zero(t, observer.snapshot(*clock).Actions)

	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, operation, first.Recent[0].OperationID)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"all three explicit layers already ran while the copy owner still held its buffers")
	require.NotEmpty(t, timer.postCloseLateObservations)
	require.Equal(t, 1, timer.postCloseLateObservations[0].batch.Total())
	require.Equal(t, 1, timer.postCloseLateObservations[0].batch.Remaining())

	// The captured owner now actually returns. The next observation arms the follow-up; the
	// postCloseLastPassAt throttle still stops a GC inside its interval.
	connections.finishOne()
	*clock = clock.Add(defaultMinInterval)
	timer.poll()
	require.True(t, timer.postCloseRequested)
	require.True(t, timer.postCloseRequestedFollowUp)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions, "the throttle must hold the follow-up")

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	second := waitForReclaimActions(t, timer, observer, clock, 2)
	require.Equal(t, uint64(2), second.Actions)
	require.Len(t, second.Recent, 2)
	require.Equal(t, operation, second.Recent[0].OperationID)
	require.Equal(t, operation, second.Recent[1].OperationID)
	require.Equal(t, reclaimActionKindPostClose, second.Recent[1].Kind)

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, uint64(2), observer.snapshot(*clock).Actions,
		"the late-return follow-up is at most once for this operation")
}

// TestPostCloseReclaimDoesNotFollowAnOwnerThatReturnedBeforeThePass: if the captured batch has
// converged before the first pass is submitted (and the original grace has elapsed), the pass
// may start early and no follow-up is needed.
func TestPostCloseReclaimDoesNotFollowAnOwnerThatReturnedBeforeThePass(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-timely", connections.LastCloseAllCopyBatch()))

	*clock = clock.Add(defaultMinInterval)
	connections.finishOne()
	timer.poll() // batch is drained, and eligibility has now elapsed: release early
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, uint64(1), first.Actions)
	require.Empty(t, timer.postCloseLateObservations)
	require.False(t, timer.postCloseRequested)
	require.False(t, timer.postCloseRequestedFollowUp)

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"a timely return was covered by the first pass and must not cause a follow-up")
}

// TestPostCloseReclaimDoesNotChaseAnOwnerThatNeverReturns: the bounded first pass runs at its
// deadline, but the captured owner never returns. Once the observation window expires without
// convergence, the pending credential is dropped and polls do not repeat or extend the work.
func TestPostCloseReclaimDoesNotChaseAnOwnerThatNeverReturns(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-stuck", connections.LastCloseAllCopyBatch()))

	acknowledgeGrace(t, timer, clock)
	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, uint64(1), first.Actions)

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions)
	require.NotEmpty(t, timer.postCloseLateObservations)
	*clock = clock.Add(postCloseLateWindow)
	timer.poll()
	require.Empty(t, timer.postCloseLateObservations)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"an owner that never returned must not cause repeated post-close GC")
}

// TestPostCloseReclaimIgnoresAnUnrelatedCopyCompletion: a copy that began after CloseAll
// captured its batch is not part of that credential. Its completion cannot justify a recheck for
// the old operation while the captured owner is still held.
func TestPostCloseReclaimIgnoresAnUnrelatedCopyCompletion(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	firstLateDrainPass(t, fixture, observer, clock)
	require.Equal(t, int64(1), connections.active.Load())

	connections.startOwner() // unrelated, started after the CloseAll capture
	connections.finishOne()  // it finishes; A's captured owner is still held
	require.Equal(t, int64(1), connections.active.Load())
	require.Equal(t, uint64(1), connections.completed.Load())
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.NotEmpty(t, timer.postCloseLateObservations)
	require.Equal(t, 1, timer.postCloseLateObservations[0].batch.Remaining())
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"an unrelated copy return must not rearm CloseAll A")
}

// TestPostCloseReclaimWaitsForEveryCapturedOwnerBeforeUsingFollowUp: with two owners belonging
// to A, the first return alone cannot spend the one follow-up. Only after the complete captured
// batch converges does the same-operation recheck become eligible.
func TestPostCloseReclaimWaitsForEveryCapturedOwnerBeforeUsingFollowUp(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimerN(t, 2)
	timer := fixture.adaptiveTimer
	firstLateDrainPass(t, fixture, observer, clock)

	connections.finishOne()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.NotEmpty(t, timer.postCloseLateObservations)
	require.Equal(t, 1, timer.postCloseLateObservations[0].batch.Remaining())
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions,
		"one of two captured owners returning must not consume the follow-up")

	connections.finishOne()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	second := waitForReclaimActions(t, timer, observer, clock, 2)
	require.Equal(t, uint64(2), second.Actions)
	require.Equal(t, "op-close-late", second.Recent[1].OperationID)
	require.Empty(t, timer.postCloseLateObservations)
}

// TestPostCloseLateStopDuringPassCannotWriteBack: stop may begin while the first pass is
// blocked inside a layer. The finishing executor's write-back must check the stopped state in
// the same critical section that publishes postCloseLatePending; otherwise stop's clear races
// with the executor and a late credential is resurrected.
func TestPostCloseLateStopDuringPassCannotWriteBack(t *testing.T) {
	fixture, _, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	originalTrim := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		close(entered)
		<-release
		return originalTrim(ctx)
	}
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("stop-during-pass", connections.LastCloseAllCopyBatch()))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first pass did not reach cache")
	}
	stopped := make(chan struct{})
	go func() {
		timer.stop()
		close(stopped)
	}()
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return timer.reclaimStopped
	}, time.Second, time.Millisecond)
	releaseOnce()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not join the pass")
	}
	require.Empty(t, timer.postCloseLateObservations, "executor published late state after stop cleared it")
}

// TestPostCloseOldFollowUpDoesNotOverwriteNewerClickUnderCrisis: a follow-up A already queued,
// user click B arrives, then crisis supersedes the queued post-close pass. Re-arming after
// supersession must keep the newer B identity and must not mark it as A's follow-up.
func TestPostCloseOldFollowUpDoesNotOverwriteNewerClickUnderCrisis(t *testing.T) {
	fixture, _, _, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	timer.access.Lock()
	timer.pendingReclaim = &reclaimRequest{kind: reclaimPostClose, operationID: "close-A", followUp: true}
	timer.pressureCallbacks.Add(1)
	timer.access.Unlock()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("close-B", connections.LastCloseAllCopyBatch()))
	timer.access.Lock()
	queued := timer.submitCrisisLocked(idleSample(46), 1, false)
	operation := timer.postCloseRequestedOperationID
	markedAsFollowUp := timer.postCloseRequestedFollowUp
	timer.access.Unlock()
	require.True(t, queued)
	require.Equal(t, "close-B", operation)
	require.False(t, markedAsFollowUp)
}

// TestPostCloseLateFollowUpIsDroppedOnStop: a pending late-return observation belongs to this
// timer/instance. Stopping clears it; an owner completion after stop cannot arm a pass.
func TestPostCloseLateFollowUpIsDroppedOnStop(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-stop", connections.LastCloseAllCopyBatch()))
	acknowledgeGrace(t, timer, clock)
	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	require.Equal(t, uint64(1), waitForReclaimActions(t, timer, observer, clock, 1).Actions)
	require.NotEmpty(t, timer.postCloseLateObservations)

	require.NotNil(t, timer.stop())
	connections.finishOne()
	require.Empty(t, timer.postCloseLateObservations)
	require.False(t, timer.postCloseRequested)
	require.False(t, timer.postCloseRequestedFollowUp)
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions)
}

// TestPostCloseRequestCarriesItsOwnCloseAllBatch: traversal A has captured batchA, then a
// concurrent traversal B captures batchB before A submits its reclaim request. A's request must
// carry the batch returned by A, never a manager-global "last batch" that B overwrote.
func TestPostCloseRequestCarriesItsOwnCloseAllBatch(t *testing.T) {
	fixture, _, _, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	batchA := connections.LastCloseAllCopyBatch()
	connections.startOwner()
	connections.captureCloseAll()
	batchB := connections.LastCloseAllCopyBatch()
	require.NotSame(t, batchA, batchB)
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-A", batchA))
	require.Len(t, timer.postCloseRequestedParties, 1)
	require.True(t, batchA == timer.postCloseRequestedParties[0].batch,
		"the request must hold the credential returned by its own CloseAll, not the latest global batch")
	require.True(t, batchA != batchB)
}

// TestPostCloseLateWindowRejectsCompletionAfterDeadline: the observation window is a real
// deadline. If the captured batch converges only after it, the poll must drop it rather than
// reviving the one follow-up because Remaining happens to read zero now.
func TestPostCloseLateWindowRejectsCompletionAfterDeadline(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	firstLateDrainPass(t, fixture, observer, clock)
	*clock = clock.Add(postCloseLateWindow + time.Millisecond)
	connections.finishOne()
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	require.Empty(t, timer.postCloseLateObservations)
	require.EqualValues(t, 1, observer.snapshot(*clock).Actions,
		"a completion after the observation deadline must not arm the follow-up")
}

// TestPostCloseOwnerReturnBeforeRuntimeLayerIsCoveredByThatGC: the actual L3 boundary is the
// decision point. If the whole captured batch returns during L1, the same pass's L3 later covers
// it. The candidate must not arm a second GC merely because the batch was still active when the
// pass was submitted.
func TestPostCloseOwnerReturnBeforeRuntimeLayerIsCoveredByThatGC(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	original := timer.trimCaches
	returned := false
	timer.trimCaches = func(ctx context.Context) int {
		if !returned {
			connections.finishOne()
			returned = true
		}
		return original(ctx)
	}
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-returns-before-L3", connections.LastCloseAllCopyBatch()))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder())
	require.EqualValues(t, 1, first.Actions)
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	require.EqualValues(t, 1, observer.snapshot(*clock).Actions,
		"the first pass's L3 already covered the owner that returned during L1")
}

// TestAnotherCloseAllDoesNotEraseAnEarlierLateObservation: close A's first pass starts with its
// captured owner still held. A second CloseAll with no new connections must not clear A's pending
// observation. When A's owner finally returns, A still receives its one follow-up even after the
// empty B pass has run.
func TestAnotherCloseAllDoesNotEraseAnEarlierLateObservation(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-A", connections.LastCloseAllCopyBatch()))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	require.EqualValues(t, 1, waitForReclaimActions(t, timer, observer, clock, 1).Actions)
	require.Len(t, timer.postCloseLateObservations, 1)
	require.Equal(t, "op-close-A", timer.postCloseLateObservations[0].operationID)

	// A second user click with no fresh connections: its CloseAll has an empty credential, but
	// must not erase the first operation's still-open observation.
	connections.captureCloseAll()
	batchB := connections.LastCloseAllCopyBatch()
	require.Equal(t, 0, batchB.Total())
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-B", batchB))
	require.Len(t, timer.postCloseLateObservations, 1, "empty B must not erase A's pending late observation")
	// B is subject to the ordinary one-second post-close cost throttle as well.
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.EqualValues(t, 2, waitForReclaimActions(t, timer, observer, clock, 2).Actions)
	require.Len(t, timer.postCloseLateObservations, 1, "B's own completion must leave A's observation intact")

	connections.finishOne() // now A's old captured owner actually returns
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	third := waitForReclaimActions(t, timer, observer, clock, 3)
	require.Equal(t, "op-close-A", third.Recent[2].OperationID,
		"the old CloseAll still gets its one follow-up after the newer empty close")
	require.Empty(t, timer.postCloseLateObservations)
}

// TestDestructiveCrisisResetRetainsLateCopyObligation: a crisis reset takes over and runs its GC
// before the captured copy returns. Discarding the old layer continuation must still preserve
// this operation's captured owner batch; the later actual return earns its one follow-up.
func TestDestructiveCrisisResetRetainsLateCopyObligation(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	timer.killerDisabled = false
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }
	queued := make(chan struct{})
	queueCrisisDuringCacheTrim(fixture, func() memorySample { return idleSample(55) }, queued)
	batch := connections.LastCloseAllCopyBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("A-crisis", batch))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.EqualValues(t, 1, resets.Load())
	before := observer.snapshot(*clock)
	require.EqualValues(t, 2, before.Actions)
	require.Equal(t, reclaimActionKindCrisis, before.Recent[1].Kind)
	require.Positive(t, batch.Remaining(), "owner must still hold resources at the crisis GC")

	timer.sampleFunc = func() memorySample { return idleSample(27) }
	connections.finishOne()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	after := observer.snapshot(*clock)
	t.Logf("before=%d after=%d lateObservations=%d layers=%v", before.Actions, after.Actions, len(timer.postCloseLateObservations), fixture.recordedOrder())
	require.EqualValues(t, before.Actions+1, after.Actions, "the destructive collection ran before the captured copy returned")
	require.Equal(t, "A-crisis", after.Recent[len(after.Recent)-1].OperationID)
}

// TestCopyReturnAfterCrisisGCBeforeFinalAccountingIsStillOwed: the batch was still outstanding
// when the destructive GC began. Its owner returns during the after-GC sample, before the
// continuation is disposed. Settlement must use the GC-start state, not the now-zero Remaining,
// so this remains an uncovered obligation and the same operation gets its one follow-up.
func TestCopyReturnAfterCrisisGCBeforeFinalAccountingIsStillOwed(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	timer.killerDisabled = false
	var gcRuns atomic.Int32
	var returned atomic.Bool
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }
	timer.freeOSMemory = func() { gcRuns.Add(1); fixture.note("runtime") }
	queued := make(chan struct{})
	queueCrisisDuringCacheTrim(fixture, func() memorySample {
		if gcRuns.Load() == 1 && returned.CompareAndSwap(false, true) {
			connections.finishOne()
		}
		return idleSample(55)
	}, queued)
	batch := connections.LastCloseAllCopyBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("crisis-late-at-accounting", batch))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	require.Eventually(t, timer.executorIdle, 2*time.Second, time.Millisecond)
	require.EqualValues(t, 1, resets.Load())
	require.EqualValues(t, 1, gcRuns.Load())
	require.True(t, returned.Load())
	batchRemaining := batch.Remaining()
	require.Zero(t, batchRemaining)
	before := observer.snapshot(*clock)
	require.EqualValues(t, 2, before.Actions)
	timer.sampleFunc = func() memorySample { return idleSample(27) }
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	require.EqualValues(t, 2, gcRuns.Load(), "post-GC owner return was incorrectly classified as already covered")
}

// TestEmptyClickDuringFirstPassDoesNotDiscardEarlierLateBatch: B arrives from inside A's L1
// while A's first pass is in flight. B may use the executor, but A's captured batch is still
// unresolved: after both A and B's GC, its actual return must still earn A's one follow-up.
func TestEmptyClickDuringFirstPassDoesNotDiscardEarlierLateBatch(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	var once sync.Once
	trim := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		once.Do(func() { timer.requestPostCloseReclaimForOperationWithCopyBatch("empty-B-during-first-pass", nil) })
		return trim(ctx)
	}
	batch := connections.LastCloseAllCopyBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("A-original", batch))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	require.True(t, timer.postCloseRequested)
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 2)
	require.Positive(t, batch.Remaining())
	connections.finishOne()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	snapshot := observer.snapshot(*clock)
	require.EqualValues(t, 3, snapshot.Actions)
	require.Equal(t, "A-original", snapshot.Recent[len(snapshot.Recent)-1].OperationID)
}

// TestMergedEmptyClickBeforeSubmitKeepsOriginalLateBatch: B-empty arrives while A's request is
// still armed for the shared first pass. B contributes no owner batch, but must not erase the
// credential carried by A; after the merged first GC and A's later owner return, A still gets
// its own one-shot follow-up under its original operationID.
func TestMergedEmptyClickBeforeSubmitKeepsOriginalLateBatch(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	batch := connections.LastCloseAllCopyBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("A-with-owner", batch))
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("B-empty-before-submit", nil))
	require.Len(t, timer.postCloseRequestedParties, 1, "empty B must not erase A's queued batch while coalescing")
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	require.Positive(t, batch.Remaining(), "A's owner was still retained when the merged first pass collected")
	connections.finishOne()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	snapshot := observer.snapshot(*clock)
	require.EqualValues(t, 2, snapshot.Actions, "A must keep its one-shot obligation through request coalescing")
	require.Equal(t, "A-with-owner", snapshot.Recent[len(snapshot.Recent)-1].OperationID)
}

// TestQueuedFirstBatchSurvivesCrisisWithNewEmptyClick: A is already in the executor's pending
// slot when empty B is requested, then a crisis supersedes that pending pass. B keeps its own
// request identity, while A's captured batch must be carried into the next shared pass and its
// own late observation (otherwise A's return after B's GC would only have one GC).
func TestQueuedFirstBatchSurvivesCrisisWithNewEmptyClick(t *testing.T) {
	fixture, observer, clock, connections := lateDrainTimer(t)
	timer := fixture.adaptiveTimer
	batch := connections.LastCloseAllCopyBatch()
	timer.access.Lock()
	timer.pendingReclaim = &reclaimRequest{
		kind: reclaimPostClose, operationID: "close-A-queued",
		copyBatches: []*postCloseBatchParty{{operationID: "close-A-queued", batch: batch}},
	}
	timer.pressureCallbacks.Add(1)
	timer.access.Unlock()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("close-B-empty", nil))
	timer.access.Lock()
	queued := timer.submitCrisisLocked(idleSample(46), 1, false)
	stillCarried := len(timer.postCloseRequestedParties)
	timer.ensureReclaimExecutorLocked()
	timer.signalReclaimLocked()
	timer.access.Unlock()
	require.True(t, queued)
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	require.Positive(t, batch.Remaining())
	connections.finishOne()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	snapshot := observer.snapshot(*clock)
	t.Logf("A batches carried after crisis=%d; A returned after B GC; actions=%d layers=%v", stillCarried, snapshot.Actions, fixture.recordedOrder())
	require.EqualValues(t, 2, snapshot.Actions, "queued A's owner must survive crisis supersession even when B is already armed")
	require.Equal(t, "close-A-queued", snapshot.Recent[len(snapshot.Recent)-1].OperationID)
}

// TestTwoNonEmptyClicksKeepDistinctLateObligations: two non-empty requests merged into one
// shared first pass each retain their own batch/operationID and become independent one-shot
// follow-ups as their owners return.
func TestTwoNonEmptyClicksKeepDistinctLateObligations(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	first := &postCloseTestBatch{total: 1}
	first.remaining.Store(1)
	second := &postCloseTestBatch{total: 1}
	second.remaining.Store(1)
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("A", first))
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("B", second))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	require.Len(t, timer.postCloseLateObservations, 2)

	first.remaining.Store(0)
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, "A", waitForReclaimActions(t, timer, observer, clock, 2).Recent[1].OperationID)
	require.Equal(t, 1, second.Remaining())
	second.remaining.Store(0)
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.Equal(t, "B", waitForReclaimActions(t, timer, observer, clock, 3).Recent[2].OperationID)
}
