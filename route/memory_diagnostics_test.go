package route

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// TestConnectionMemoryDiagnosticsDetachedCopyAndRelease is the primary evidence for D07: after
// CloseAll returns, the tracked set is empty but the real copy goroutine is still blocked in its
// destination writer holding its read buffer. The snapshot must show that detached owner and its
// estimated bytes without any per-flow observation surviving; only after the copy really returns
// may the detached count/estimate fall to zero and CompletedCopies advance.
func TestConnectionMemoryDiagnosticsDetachedCopyAndRelease(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	app, source := net.Pipe()
	defer app.Close()
	tracked := manager.TrackConn(source)
	destination := newBlockedCopyDestination()
	defer destination.unblock()
	teardown := newFlowTeardown(context.Background(), nil, tracked, destination)
	done := new(atomic.Bool)

	manager.launchConnectionCopy(context.Background(), tracked, destination, false, 0, done, nil, nil, nil, teardown)
	go func() { _, _ = app.Write([]byte("detached-copy-payload")) }()
	destination.waitForWrite(t)

	before := manager.ConnectionMemoryDiagnostics()
	require.Equal(t, 1, before.CopyBufferStats.TrackedFlows)
	require.Equal(t, 1, before.CopyBufferStats.ActiveCopies)
	require.Equal(t, 1, before.CopyBufferStats.AttachedCopies)
	require.Zero(t, before.CopyBufferStats.DetachedCopies)
	require.Equal(t, int64(buf.BufferSize), before.CopyBufferStats.AttachedEstimateBytes)
	require.Equal(t, int64(buf.BufferSize), before.CopyBufferStats.InUseEstimateBytes)
	require.Equal(t, 1, before.CopyBufferStats.PeakActiveCopies)
	require.True(t, before.CopyBufferStats.CopyOwnersObserved)
	require.False(t, before.CopyBufferStats.ActualCapacityObserved,
		"a default manager has not opted into the sing observer; estimates are not measured capacity")
	require.False(t, before.CopyBufferStats.ProtocolQueuesObserved)
	require.Contains(t, before.CopyBufferStats.EstimateBasis, "not measured capacity")

	batch := manager.CloseAllAndCaptureCopyOwners()
	require.Equal(t, 1, batch.Remaining())
	require.Zero(t, manager.Count())
	require.Empty(t, manager.FlowObservations(), "the per-flow view no longer sees the detached owner")

	after := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, after.CopyBufferStats.TrackedFlows)
	require.Equal(t, 1, after.CopyBufferStats.ActiveCopies)
	require.Zero(t, after.CopyBufferStats.AttachedCopies)
	require.Equal(t, 1, after.CopyBufferStats.DetachedCopies)
	require.Zero(t, after.CopyBufferStats.UnattributedCopies)
	require.Equal(t, int64(buf.BufferSize), after.CopyBufferStats.DetachedEstimateBytes)
	require.Zero(t, after.CopyBufferStats.AttachedEstimateBytes)
	require.Equal(t, int64(buf.BufferSize), after.CopyBufferStats.InUseEstimateBytes)
	require.Equal(t, int64(buf.BufferSize), after.CopyBufferStats.PeakDetachedEstimateBytes)
	require.Equal(t, uint64(1), after.CopyBufferStats.StartedCopies)
	require.Zero(t, after.CopyBufferStats.CompletedCopies)
	require.Equal(t, 1, after.CopyBufferStats.PeakActiveCopies)

	destination.unblock()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics()
		return current.CopyBufferStats.ActiveCopies == 0 &&
			current.CopyBufferStats.DetachedCopies == 0 &&
			current.CopyBufferStats.CompletedCopies == 1
	}, 5*time.Second, time.Millisecond)
	final := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, final.CopyBufferStats.DetachedEstimateBytes)
	require.Zero(t, final.CopyBufferStats.InUseEstimateBytes)
	require.Equal(t, 1, final.CopyBufferStats.PeakActiveCopies, "the peak is not erased by release")
	require.GreaterOrEqual(t, final.CopyBufferStats.PeakDetachedEstimateBytes, int64(buf.BufferSize))
}

// TestConnectionMemoryDiagnosticsOrdinaryCloseDetachesWithoutCapture covers the other detach
// path: an ordinary tracked Close removes the flow but does not put its owner in a CloseAll batch.
// The detached estimate must be visible and must not be double counted by a later empty CloseAll.
func TestConnectionMemoryDiagnosticsOrdinaryCloseDetachesWithoutCapture(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	app, source := net.Pipe()
	defer app.Close()
	tracked := manager.TrackConn(source)
	destination := newBlockedCopyDestination()
	defer destination.unblock()
	teardown := newFlowTeardown(context.Background(), nil, tracked, destination)
	done := new(atomic.Bool)

	manager.launchConnectionCopy(context.Background(), tracked, destination, false, 0, done, nil, nil, nil, teardown)
	go func() { _, _ = app.Write([]byte("ordinary-close-payload")) }()
	destination.waitForWrite(t)

	require.NoError(t, tracked.Close())
	require.Zero(t, manager.Count())
	first := manager.ConnectionMemoryDiagnostics()
	require.Equal(t, 1, first.CopyBufferStats.DetachedCopies)
	require.Equal(t, int64(buf.BufferSize), first.CopyBufferStats.DetachedEstimateBytes)
	require.Zero(t, first.CopyBufferStats.AttachedEstimateBytes)

	batch := manager.CloseAllAndCaptureCopyOwners()
	require.Zero(t, batch.Total(), "ordinary Close already detached this owner; an empty traversal cannot recapture it")
	second := manager.ConnectionMemoryDiagnostics()
	require.Equal(t, 1, second.CopyBufferStats.DetachedCopies, "detached accounting must not be applied twice")
	require.Equal(t, int64(buf.BufferSize), second.CopyBufferStats.DetachedEstimateBytes)

	destination.unblock()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics()
		return current.CopyBufferStats.ActiveCopies == 0 && current.CopyBufferStats.CompletedCopies == 1
	}, 5*time.Second, time.Millisecond)
	final := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, final.CopyBufferStats.DetachedCopies)
	require.Zero(t, final.CopyBufferStats.DetachedEstimateBytes)
}

// TestConnectionMemoryDiagnosticsLegacyUnattributedCopyReleases pins the separate bucket for copy
// owners created without a tracked state: they are visible by count/estimate while running, and
// copyFinished removes exactly their contribution (not zero, not a phantom main-ledger entry).
func TestConnectionMemoryDiagnosticsLegacyUnattributedCopyReleases(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	app, source := net.Pipe()
	defer app.Close()
	destination := newBlockedCopyDestination()
	defer destination.unblock()
	teardown := newFlowTeardown(context.Background(), nil, source, destination)
	done := new(atomic.Bool)

	go manager.connectionCopy(context.Background(), source, destination, false, 0, done, nil, nil, nil, teardown)
	go func() { _, _ = app.Write([]byte("legacy-copy-payload")) }()
	destination.waitForWrite(t)

	running := manager.ConnectionMemoryDiagnostics()
	require.Equal(t, 1, running.CopyBufferStats.ActiveCopies)
	require.Equal(t, 1, running.CopyBufferStats.UnattributedCopies)
	require.Zero(t, running.CopyBufferStats.AttachedCopies)
	require.Zero(t, running.CopyBufferStats.DetachedCopies)
	require.Equal(t, int64(buf.BufferSize), running.CopyBufferStats.UnattributedEstimateBytes)
	require.Equal(t, int64(buf.BufferSize), running.CopyBufferStats.InUseEstimateBytes)

	destination.unblock()
	require.NoError(t, app.Close())
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics()
		return current.CopyBufferStats.ActiveCopies == 0 && current.CopyBufferStats.CompletedCopies == 1
	}, 5*time.Second, time.Millisecond)
	final := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, final.CopyBufferStats.UnattributedCopies)
	require.Zero(t, final.CopyBufferStats.UnattributedEstimateBytes)
	require.Zero(t, final.CopyBufferStats.InUseEstimateBytes)
}

// TestConnectionMemoryDiagnosticsGrowthIsEstimatedAndSeparate pins the unit boundary: the growth
// budget's one granted buffer is a permit count, while the diagnostic bytes are an estimate using
// the documented 64 KiB unit. A detached grown direction keeps its estimate until the copy owner
// really returns; the peak survives the release.
func TestConnectionMemoryDiagnosticsGrowthIsEstimatedAndSeparate(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	peer, source := net.Pipe()
	defer peer.Close()
	tracked := manager.TrackConn(source)
	state := managedConnStateOf(tracked)
	require.NotNil(t, state)
	owner, attached := manager.copyStartedFor(state)
	require.True(t, attached)

	budget := resourceguard.NewGrowthBudget(resourceguard.DefaultGrowthConfig(), nil)
	permit, growth := manager.observeFlowGrowth(owner, state, budget, growthPlan{}, func() int { return 1 })
	require.NotNil(t, permit)
	require.NotNil(t, growth)
	release, granted := permit()
	require.True(t, granted)
	require.NotNil(t, release)

	grownStats := budget.Stats()
	require.Equal(t, 1, grownStats.InUse, "the budget reports its own permit unit")
	current := manager.ConnectionMemoryDiagnostics()
	require.Equal(t, uint64(1), current.CopyBufferStats.GrowthGrants)
	require.Equal(t, uint64(1), current.CopyBufferStats.GrowthBuffers)
	require.Equal(t, int64(1), current.CopyBufferStats.GrowthCurrentDirections)
	require.Equal(t, int64(1), current.CopyBufferStats.GrowthCurrentBuffers)
	require.Equal(t, int64(copyGrownBufferEstimateBytes), current.CopyBufferStats.AttachedEstimateBytes,
		"the grown estimate uses the documented unit and is not the budget's InUse count")

	manager.CloseAll()
	detached := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, detached.CopyBufferStats.TrackedFlows)
	require.Equal(t, 1, detached.CopyBufferStats.DetachedCopies)
	require.Equal(t, int64(copyGrownBufferEstimateBytes), detached.CopyBufferStats.DetachedEstimateBytes,
		"a grown direction remains attributed after its tracked flow is gone")

	release()
	growth.finish()
	afterFinish := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, afterFinish.CopyBufferStats.GrowthCurrentDirections)
	require.Zero(t, afterFinish.CopyBufferStats.GrowthCurrentBuffers)
	require.Equal(t, int64(buf.BufferSize), afterFinish.CopyBufferStats.DetachedEstimateBytes,
		"finishing growth returns the direction to its base estimate while the owner is still running")
	require.Zero(t, budget.Stats().InUse)

	manager.copyFinished(owner)
	final := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, final.CopyBufferStats.ActiveCopies)
	require.Zero(t, final.CopyBufferStats.DetachedEstimateBytes)
	require.Equal(t, uint64(1), final.CopyBufferStats.CompletedCopies)
	require.GreaterOrEqual(t, final.CopyBufferStats.PeakDetachedEstimateBytes, int64(copyGrownBufferEstimateBytes))
	require.Equal(t, 1, final.CopyBufferStats.PeakActiveCopies)
}

// TestConnectionMemoryDiagnosticsReclaimDetachesBeforeWorkerClose pins the removal boundary:
// Reclaim removes the tracked connection and parks before the disposal worker can enter Close.
// The copy owner must already be in the detached bucket while the tracked set is empty; waiting
// for the worker's Close would hide a real tracker-zero-holds-copy window from the snapshot.
func TestConnectionMemoryDiagnosticsReclaimDetachesBeforeWorkerClose(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	app, source := net.Pipe()
	defer app.Close()
	tracked := manager.TrackConn(source)
	destination := newBlockedCopyDestination()
	defer destination.unblock()
	teardown := newFlowTeardown(context.Background(), nil, tracked, destination)
	done := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), tracked, destination, false, 0, done, nil, nil, nil, teardown)
	go func() { _, _ = app.Write([]byte("reclaim-payload")) }()
	destination.waitForWrite(t)

	staged, releaseStage := blockReclaims(manager)
	t.Cleanup(releaseStage)
	reclaimDone := make(chan struct{})
	go func() {
		defer close(reclaimDone)
		manager.Reclaim(ReclaimMemoryPressure)
	}()
	select {
	case <-staged:
	case <-time.After(5 * time.Second):
		t.Fatal("Reclaim never reached the hand-off")
	}

	// Reclaim holds m.access at this seam, so read the copy ledger directly (the public aggregate
	// calls Count and would correctly wait for that same lock). The tracked set is already empty.
	copyStats := manager.copyBufferStats(time.Now())
	require.Equal(t, 1, copyStats.ActiveCopies)
	require.Zero(t, copyStats.AttachedCopies)
	require.Equal(t, 1, copyStats.DetachedCopies)
	require.Equal(t, int64(buf.BufferSize), copyStats.DetachedEstimateBytes)

	releaseStage()
	select {
	case <-reclaimDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Reclaim did not return after the hand-off was released")
	}
	require.Zero(t, manager.Count())
	destination.unblock()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics()
		return current.CopyBufferStats.ActiveCopies == 0 && current.CopyBufferStats.CompletedCopies == 1
	}, 5*time.Second, time.Millisecond)
}

// TestConnectionDisposalStatsQueueCondemnedWaitAndCompletion covers D08's visible states and its
// bounded wait evidence. Six blocked physical closes with a budget of two leave two pending (one
// in-flight close plus one queued) and four condemned. The observations stay O(1): only the head
// timestamps are read, never the queues.
func TestConnectionDisposalStatsQueueCondemnedWaitAndCompletion(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	manager.disposalBudgetOverride = 2

	conns := make([]*blockedPacketClose, 0, 6)
	for range 6 {
		conn := newBlockedPacketClose(t)
		conns = append(conns, conn)
		manager.TrackPacketConn(conn)
	}
	reclaimDone := make(chan struct{})
	go func() {
		defer close(reclaimDone)
		manager.Reclaim(ReclaimNetworkTransition)
	}()
	select {
	case <-reclaimDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the reclaim waited for the physical close budget")
	}
	require.Eventually(t, func() bool { return conns[0].closes.Load() == 1 },
		5*time.Second, time.Millisecond, "the first physical close never started")

	first := manager.ConnectionDisposalStats()
	require.Equal(t, 2, first.Pending)
	require.Equal(t, 1, first.Queue)
	require.Equal(t, 1, first.InFlight)
	require.Equal(t, 4, first.Condemned)
	require.Zero(t, first.Syncing)
	require.Zero(t, first.Admitted)
	require.Equal(t, 6, first.Backlog)
	require.Equal(t, 2, first.AdmissionLimit)
	require.True(t, first.WorkerRunning)
	require.False(t, first.Shutdown)
	require.Zero(t, first.CloseReturnedTotal)
	require.True(t, first.OldestPendingWaitKnown)
	require.True(t, first.OldestQueueWaitKnown)
	require.True(t, first.OldestCondemnedWaitKnown)

	time.Sleep(20 * time.Millisecond)
	later := manager.ConnectionDisposalStats()
	require.Greater(t, later.OldestPendingWait, first.OldestPendingWait)
	require.Greater(t, later.OldestQueueWait, first.OldestQueueWait)
	require.Greater(t, later.OldestCondemnedWait, first.OldestCondemnedWait)

	for _, conn := range conns {
		conn.releaseClose()
	}
	require.Eventually(t, func() bool {
		current := manager.ConnectionDisposalStats()
		return current.Pending == 0 && current.Condemned == 0 && current.CloseReturnedTotal == 6
	}, 5*time.Second, time.Millisecond)
	finished := manager.ConnectionDisposalStats()
	require.Zero(t, finished.InFlight)
	require.Zero(t, finished.Queue)
	require.Equal(t, uint64(6), finished.CloseReturnedTotal)
	require.True(t, finished.WorkerRunning, "the idle disposal worker stays alive until shutdown")
	require.False(t, finished.OldestPendingWaitKnown)
	require.False(t, finished.OldestQueueWaitKnown)
	require.False(t, finished.OldestCondemnedWaitKnown)
	for index, conn := range conns {
		require.EqualValues(t, 1, conn.closes.Load(), "socket %d closed once", index)
	}
	require.NoError(t, manager.Close())
	closed := manager.ConnectionDisposalStats()
	require.True(t, closed.Shutdown)
	require.False(t, closed.WorkerRunning)
	require.Equal(t, uint64(6), closed.CloseReturnedTotal)
}

// TestConnectionDisposalStatsAdmittedAndSyncing covers the two count-only states: dial admission
// tickets and CloseAll's inline synchronous closes. They have no per-item timestamp in the ledger,
// so the snapshot reports their counts and deliberately leaves oldest-wait unknown.
func TestConnectionDisposalStatsAdmittedAndSyncing(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	firstTicket, err := manager.AcquireConnection(context.Background())
	require.NoError(t, err)
	secondTicket, err := manager.AcquireConnection(context.Background())
	require.NoError(t, err)
	admitted := manager.ConnectionDisposalStats()
	require.Equal(t, 2, admitted.Admitted)
	require.Zero(t, admitted.PriorityAdmitted)
	require.Equal(t, 2, admitted.Backlog)
	require.False(t, admitted.OldestPendingWaitKnown)
	require.False(t, admitted.OldestQueueWaitKnown)
	require.False(t, admitted.OldestCondemnedWaitKnown)
	firstTicket.Release()
	require.Equal(t, 1, manager.ConnectionDisposalStats().Admitted)
	secondTicket.Release()
	require.Zero(t, manager.ConnectionDisposalStats().Admitted)

	blocked := newBlockedPacketClose(t)
	manager.TrackPacketConn(blocked)
	closeDone := make(chan struct{})
	go func() {
		defer close(closeDone)
		manager.CloseAll()
	}()
	select {
	case <-blocked.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("CloseAll never entered the blocked physical Close")
	}
	syncing := manager.ConnectionDisposalStats()
	require.Equal(t, 1, syncing.Syncing)
	require.Zero(t, syncing.Pending)
	require.Zero(t, syncing.CloseReturnedTotal)
	require.False(t, syncing.OldestPendingWaitKnown,
		"syncing has no per-item timestamp; do not report zero wait as measured")
	require.False(t, syncing.OldestQueueWaitKnown)
	require.False(t, syncing.OldestCondemnedWaitKnown)

	blocked.releaseClose()
	select {
	case <-closeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("CloseAll did not return after the blocked Close was released")
	}
	done := manager.ConnectionDisposalStats()
	require.Zero(t, done.Syncing)
	require.Equal(t, uint64(1), done.CloseReturnedTotal)
}
