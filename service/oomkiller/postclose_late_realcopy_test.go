package oomkiller

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/route"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type r1FixedRouteDialer struct {
	conn net.Conn
}

func (d *r1FixedRouteDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.conn, nil
}

func (d *r1FixedRouteDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("packet dial not used")
}

// TestPostCloseReclaimFollowsTheCapturedRealCopyBatch is the end-to-end host regression for the
// late-release path. It uses a real route.ConnectionManager copy goroutine blocked in a write to
// its peer when CloseAll detaches the tracked inbound. The first explicit pass is held until its
// bounded deadline and runs all layers while that owner is still held. Only after releasing the
// peer, letting the real copy goroutine return and observing this EXACT CloseAll batch reach
// Remaining==0, does the timer arm the one same-operation follow-up. A fake connection counter is
// never used to decide this transition.
func TestPostCloseReclaimFollowsTheCapturedRealCopyBatch(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	fixture.adaptiveTimer.connections = manager

	app, inbound := net.Pipe()
	defer app.Close()
	tracked := manager.TrackConn(inbound)
	remote, peer := net.Pipe()
	defer remote.Close()
	manager.NewConnection(context.Background(), &r1FixedRouteDialer{conn: remote}, tracked,
		adapter.InboundContext{Network: N.NetworkTCP, Destination: M.ParseSocksaddrHostPort("example.test", 443)}, nil)
	require.Eventually(t, func() bool { return manager.CopyDrainStats().ActiveCopies > 0 }, time.Second, time.Millisecond)

	// Fill the upload direction until its copy is blocked writing to the peer, which is not read
	// until after the first explicit pass. Closing the tracked inbound (CloseAll below) cannot
	// unblock that write, so the real copy owner demonstrably outlives the close traversal.
	writeDone := make(chan error, 1)
	go func() {
		_, err := app.Write([]byte("block the real copy in its buffer write"))
		writeDone <- err
	}()
	select {
	case <-writeDone:
	case <-time.After(time.Second):
		t.Fatal("the real copy never read the first payload from the app side")
	}

	manager.CloseAll() // captures the exact active copy owners at the detachment point
	batch := manager.LastCloseAllCopyBatch()
	require.NotNil(t, batch)
	require.NotZero(t, batch.Total())
	require.Equal(t, batch.Total(), batch.Remaining(), "captured copies are active while peer is blocked")
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-real-copy", batch))

	*clock = clock.Add(defaultMinInterval)
	timer.poll()
	require.Zero(t, observer.snapshot(*clock).Actions, "the first pass waits, within budget, for the captured batch")

	*clock = clock.Add(postCloseDrainBudget - defaultMinInterval)
	timer.poll()
	first := waitForReclaimActions(t, timer, observer, clock, 1)
	require.Equal(t, "op-real-copy", first.Recent[0].OperationID)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder())
	require.NotEmpty(t, timer.postCloseLateObservations)
	require.Equal(t, batch.Total(), timer.postCloseLateObservations[0].batch.Remaining())

	// Let the actual owner return: the peer read unblocks the write, the real connectionCopy
	// returns and only then does this captured batch's Remaining become zero.
	require.NoError(t, peer.Close())
	require.Eventually(t, func() bool { return batch.Remaining() == 0 }, 5*time.Second, time.Millisecond,
		"the captured real copy was not marked returned")

	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	second := waitForReclaimActions(t, timer, observer, clock, 2)
	require.Equal(t, uint64(2), second.Actions)
	require.Equal(t, "op-real-copy", second.Recent[1].OperationID)
	require.Equal(t, reclaimActionKindPostClose, second.Recent[1].Kind)
}
