package route

import (
	"context"
	"net"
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
	_ = m.TrackConn(source)
	owner := m.copyStarted()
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
