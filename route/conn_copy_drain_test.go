package route

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// TestConnectionCopyDrainStatsFollowTheRealGoroutineReturn pins the late-return observation used
// by the post-close reclaim timer to the actual owner: ActiveCopies becomes one when
// connectionCopy is running, and only the goroutine's return moves it back to zero while
// CompletedCopies advances. Closing the admitted connection does not wait for this copy: the
// timer can read this signal and align its bounded first pass / one re-shot with real completion.
func TestConnectionCopyDrainStatsFollowTheRealGoroutineReturn(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	app, source := net.Pipe()
	destination, peer := net.Pipe()
	defer app.Close()
	defer peer.Close()

	finished := make(chan struct{})
	done := new(atomic.Bool)
	go func() {
		defer close(finished)
		manager.connectionCopy(context.Background(), source, destination, false, 0, done, nil, nil, nil,
			newFlowTeardown(context.Background(), nil, source, destination))
	}()
	require.Eventually(t, func() bool { return manager.CopyDrainStats().ActiveCopies == 1 },
		2*time.Second, time.Millisecond, "the real copy goroutine is the active drain owner")

	// The admitted stream's socket is closed while its copy has not returned yet.
	require.NoError(t, app.Close())
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("connectionCopy did not return after its admitted endpoint closed")
	}
	stats := manager.CopyDrainStats()
	require.Zero(t, stats.ActiveCopies)
	require.Equal(t, uint64(1), stats.CompletedCopies)
	require.IsType(t, adapter.CopyDrainStats{}, stats)
}

// TestCloseAllEmptyTraversalDoesNotRecaptureDetachedCopyOwners pins bounded credential ownership:
// a copy owner already captured by the CloseAll that detached its connection must not be captured
// into the batch of later empty close traversals (repeated clicks or network closes).
func TestCloseAllEmptyTraversalDoesNotRecaptureDetachedCopyOwners(t *testing.T) {
	m := NewConnectionManager(log.NewNOPFactory().Logger())
	defer m.Close()
	peer, source := net.Pipe()
	defer peer.Close()
	tracked := m.TrackConn(source)
	state := managedConnStateOf(tracked)
	require.NotNil(t, state)
	owner, attached := m.copyStartedFor(state)
	require.True(t, attached)
	defer m.copyFinished(owner)
	batch := m.CloseAllAndCaptureCopyOwners()
	require.Equal(t, 1, batch.Total())
	require.Equal(t, batch.Total(), batch.Remaining())
	for range 64 {
		m.CloseAll()
	}
	latest := m.LastCloseAllCopyBatch()
	require.NotNil(t, latest)
	require.Zero(t, latest.Total(), "an empty traversal must not capture a previously detached owner")
	require.Len(t, owner.batches, 1, "an owner that already belongs to one batch must not accumulate more")
	require.Equal(t, 1, batch.Remaining(), "the detached owner is still held until its real copy finishes")
}

// TestCopyOwnerIsRegisteredBeforeGoroutineLaunch pins the race boundary: after a production copy
// is launched but before its goroutine body is allowed to run, CloseAll must already see that
// owner in its detached credential. Owners registered inside the goroutine would be missed.
func TestCopyOwnerIsRegisteredBeforeGoroutineLaunch(t *testing.T) {
	m := NewConnectionManager(log.NewNOPFactory().Logger())
	app, source := net.Pipe()
	defer app.Close()
	tracked := m.TrackConn(source)
	destination, peer := net.Pipe()
	defer peer.Close()
	entered := make(chan struct{})
	release := make(chan struct{})
	m.copyLaunchHook = func() {
		close(entered)
		<-release
	}
	done := new(atomic.Bool)
	launched := make(chan struct{})
	go func() {
		defer close(launched)
		m.launchConnectionCopy(context.Background(), tracked, destination, false, 0, done, nil, nil, nil, nil)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("launch did not reach the pre-goroutine registration hook")
	}
	// The goroutine body has not started (the hook holds it); only prior registration can make
	// these counters and the CloseAll batch contain this owner.
	require.Equal(t, 1, m.CopyDrainStats().ActiveCopies)
	batch := m.CloseAllAndCaptureCopyOwners()
	require.Equal(t, 1, batch.Total(), "CloseAll must capture the owner registered before go")
	require.Equal(t, 1, batch.Remaining())
	close(release)
	require.NoError(t, app.Close())
	require.Eventually(t, func() bool { return batch.Remaining() == 0 }, 5*time.Second, time.Millisecond,
		"the launched real copy must eventually return and complete its already-captured owner")
	<-launched
}

// TestOrdinaryTrackedCloseDoesNotLeaveItsOwnersForALaterCloseAll: detaching one tracked connection
// through its ordinary Close is not a CloseAll. A later CloseAll with an empty tracked set must not
// harvest that already-detached connection's copy owners into a batch.
func TestOrdinaryTrackedCloseDoesNotLeaveItsOwnersForALaterCloseAll(t *testing.T) {
	m := NewConnectionManager(log.NewNOPFactory().Logger())
	app, source := net.Pipe()
	defer app.Close()
	tracked := m.TrackConn(source)
	state := managedConnStateOf(tracked)
	require.NotNil(t, state)
	owner, attached := m.copyStartedFor(state)
	require.True(t, attached)
	defer m.copyFinished(owner)
	require.NoError(t, tracked.Close())
	require.Zero(t, m.Count())
	require.Positive(t, m.CopyDrainStats().ActiveCopies)
	batch := m.CloseAllAndCaptureCopyOwners()
	require.Zero(t, batch.Total(), "an empty CloseAll must not recapture owners of a connection detached by ordinary Close")
}

// TestCopyCompletionDuringBatchCaptureIsNotLost: CloseAll is parked on the second tracked
// connection's state after it has already linked the first owner to the new batch. That first
// copy finishes now, before capture continues. Its decrement must survive; the batch must not
// publish a final whole count that resurrects it as still-held.
func TestCopyCompletionDuringBatchCaptureIsNotLost(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	firstSocket, firstPeer := net.Pipe()
	defer firstPeer.Close()
	secondSocket, secondPeer := net.Pipe()
	defer secondPeer.Close()
	first := manager.TrackConn(firstSocket).(*trackedConn)
	second := manager.TrackConn(secondSocket).(*trackedConn)
	owner, ok := manager.copyStartedFor(&first.managedConnState)
	require.True(t, ok)
	second.copyAccess.Lock()
	unlockSecond := sync.OnceFunc(second.copyAccess.Unlock)
	defer unlockSecond()
	closed := make(chan adapter.CopyOwnerBatch, 1)
	go func() { closed <- manager.CloseAllAndCaptureCopyOwners() }()
	require.Eventually(t, func() bool {
		first.copyAccess.Lock()
		defer first.copyAccess.Unlock()
		return len(owner.batches) == 1
	}, time.Second, time.Millisecond)

	manager.copyFinished(owner)
	unlockSecond()
	select {
	case batch := <-closed:
		require.Equal(t, 1, batch.Total())
		require.Zero(t, manager.CopyDrainStats().ActiveCopies)
		require.Zero(t, batch.Remaining(), "close capture must not overwrite the owner's already recorded decrement")
	case <-time.After(time.Second):
		t.Fatal("CloseAll did not finish")
	}
}
