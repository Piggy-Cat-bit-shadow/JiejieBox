package route

import (
	"context"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	B "github.com/sagernet/sing/common/bufio"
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

type r1ReviewFixedDialer struct {
	N.Dialer
	remote net.Conn
}

func (d r1ReviewFixedDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.remote, nil
}

// TestCloseAllBetweenCopyLaunchesStillCallsOnCloseOnce: CloseAll lands after the first copy
// direction registered/launched and before the second. The second direction is refused by the
// detached tracked state, but it still meets the same teardown: onClose fires exactly once.
func TestCloseAllBetweenCopyLaunchesStillCallsOnCloseOnce(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	app, inbound := net.Pipe()
	defer app.Close()
	defer inbound.Close()
	remote, peer := net.Pipe()
	defer remote.Close()
	defer peer.Close()
	tracked := manager.TrackConn(inbound)
	firstRegistered := make(chan struct{})
	allowFirstLaunch := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(allowFirstLaunch) })
	defer unblock()
	var once sync.Once
	manager.copyLaunchHook = func() {
		once.Do(func() {
			close(firstRegistered)
			<-allowFirstLaunch
		})
	}
	onClose := make(chan error, 2)
	setupDone := make(chan struct{})
	go func() {
		defer close(setupDone)
		manager.NewConnection(context.Background(), r1ReviewFixedDialer{remote: remote}, tracked,
			adapter.InboundContext{Network: N.NetworkTCP, Destination: M.ParseSocksaddrHostPort("example.test", 443)},
			func(err error) { onClose <- err })
	}()
	select {
	case <-firstRegistered:
	case <-time.After(time.Second):
		t.Fatal("did not reach first launch")
	}
	batch := manager.CloseAllAndCaptureCopyOwners()
	require.Equal(t, 1, batch.Total(), "close lands between registration of the two directions")
	unblock()
	select {
	case <-setupDone:
	case <-time.After(time.Second):
		t.Fatal("setup did not return")
	}
	require.Eventually(t, func() bool { return batch.Remaining() == 0 && manager.CopyDrainStats().ActiveCopies == 0 }, time.Second, time.Millisecond)
	select {
	case <-onClose:
		select {
		case <-onClose:
			t.Fatal("onClose was called more than once")
		case <-time.After(50 * time.Millisecond):
		}
	case <-time.After(time.Second):
		t.Fatalf("both launch attempts resolved but onClose was never called (copies=%+v)", manager.CopyDrainStats())
	}
}

// TestRejectedPacketCopyDirectionStillCallsOnCloseOnce: the UDP launch's rejection path uses
// the existing done flag and onClose (and closes its endpoints) exactly as a normal first
// completion would; the second rejected direction cannot call it again.
func TestRejectedPacketCopyDirectionStillCallsOnCloseOnce(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	source, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	require.NoError(t, err)
	sourceTracked := manager.TrackPacketConn(source)
	destination, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	require.NoError(t, err)
	defer destination.Close()
	state := managedConnStateOf(sourceTracked)
	require.NotNil(t, state)
	state.detachCopyOwners(manager)
	calls := atomic.Int32{}
	done := new(atomic.Bool)
	packetSource := B.NewPacketConn(sourceTracked)
	packetDestination := B.NewPacketConn(destination)
	manager.launchPacketConnectionCopy(context.Background(), packetSource, packetDestination, false, done, func(error) { calls.Add(1) }, nil, nil, state, nil)
	manager.launchPacketConnectionCopy(context.Background(), packetSource, packetDestination, true, done, func(error) { calls.Add(1) }, nil, nil, state, nil)
	require.Equal(t, int32(1), calls.Load(), "the rejected UDP direction still calls the one teardown")
	require.True(t, done.Load())
	require.Zero(t, manager.CopyDrainStats().ActiveCopies)
}
