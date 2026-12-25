package route

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// blockedCopyDestination is a test-owned net.Conn whose Write blocks until release. Close marks
// the socket closed but deliberately does NOT release the blocked Write: it models the real
// window where a socket was closed while the copy engine is still inside a writer and holding its
// read buffer. The copy engine, the tracked source, CloseAll and its batch are all real; only
// this destination endpoint is a controllable substitute.
type blockedCopyDestination struct {
	once       sync.Once
	releaseOne sync.Once
	started    chan struct{}
	release    chan struct{}
	closed     atomic.Bool
}

func newBlockedCopyDestination() *blockedCopyDestination {
	return &blockedCopyDestination{started: make(chan struct{}), release: make(chan struct{})}
}

func (c *blockedCopyDestination) Read([]byte) (int, error) { return 0, io.EOF }

func (c *blockedCopyDestination) Write(p []byte) (int, error) {
	c.once.Do(func() { close(c.started) })
	<-c.release
	return len(p), nil
}

func (c *blockedCopyDestination) Close() error {
	c.closed.Store(true)
	return nil
}

func (c *blockedCopyDestination) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *blockedCopyDestination) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *blockedCopyDestination) SetDeadline(time.Time) error      { return nil }
func (c *blockedCopyDestination) SetReadDeadline(time.Time) error  { return nil }
func (c *blockedCopyDestination) SetWriteDeadline(time.Time) error { return nil }
func (c *blockedCopyDestination) unblock()                         { c.releaseOne.Do(func() { close(c.release) }) }
func (c *blockedCopyDestination) writeStarted() <-chan struct{}    { return c.started }
func (c *blockedCopyDestination) waitForWrite(t *testing.T) {
	t.Helper()
	<-c.started
}

// TestBeforeSnapshotTrackerZeroStillHoldsCopy is the negative control the diagnostics had to
// close: after CloseAll returned, the tracked set is empty but a real copy goroutine is still
// blocked in the destination writer holding its engine buffer. The pre-existing per-flow view
// (FlowObservations) no longer contains it, so there is no detached capacity or owner record; only
// the manager-global ActiveCopies remains. This test only uses the pre-existing API and passes on
// the baseline, recording the gap the new read-only snapshot must close.
func TestBeforeSnapshotTrackerZeroStillHoldsCopy(t *testing.T) {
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

	before := manager.FlowObservations()
	require.Len(t, before, 1)
	require.Equal(t, 1, before[0].CopyOwners)
	require.True(t, before[0].CopyEstimateKnown)
	require.Greater(t, before[0].EstimatedCopyBytes, int64(0), "old per-flow estimate while tracked")

	batch := manager.CloseAllAndCaptureCopyOwners()
	require.Equal(t, 1, batch.Total())
	require.Equal(t, 1, batch.Remaining())
	require.Zero(t, manager.Count(), "the tracked set is empty after CloseAll")
	require.Empty(t, manager.FlowObservations(), "the old per-flow view dropped the detached owner")
	summary := manager.FlowReclaimSummary()
	require.Equal(t, 1, summary.ActiveCopies)
	require.Zero(t, summary.CompletedCopies)
	require.Equal(t, 0, summary.PendingFlows)

	t.Logf("old output after CloseAll: Count=%d FlowObservations=%d ActiveCopies=%d CompletedCopies=%d batchRemaining=%d",
		manager.Count(), len(manager.FlowObservations()), summary.ActiveCopies, summary.CompletedCopies, batch.Remaining())
	t.Log("old output has no record of the detached copy's estimated bytes or its completed count; tracker zero is not empty")

	destination.unblock()
	require.Eventually(t, func() bool { return batch.Remaining() == 0 }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return manager.CopyDrainStats().ActiveCopies == 0 }, 5*time.Second, time.Millisecond)
	require.Equal(t, uint64(1), manager.CopyDrainStats().CompletedCopies)
}
