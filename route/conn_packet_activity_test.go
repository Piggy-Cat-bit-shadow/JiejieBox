package route

import (
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// destinationReportingSource offers datagrams that name their destination, which the generic packet
// path passes to the writer. It must not be a batch waiter: this is about the plain per-datagram
// path, which is where the counters are invoked from packetCopySession.Transfer.
type destinationReportingSource struct {
	remaining   int
	payload     []byte
	destination M.Socksaddr
}

func (s *destinationReportingSource) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	if s.remaining <= 0 {
		return M.Socksaddr{}, io.EOF
	}
	s.remaining--
	if _, err := buffer.Write(s.payload); err != nil {
		return M.Socksaddr{}, err
	}
	return s.destination, nil
}

// packetActivityFixture builds a copy pair over a real, UNCONNECTED UDP socket.
//
// Unconnected matters: the packet writer sends with WriteTo, and a pre-connected socket refuses
// that outright ("use of WriteTo with pre-connected connection"), so the copy would fail before any
// counter ran and the test would be measuring its own fixture.
func packetActivityFixture(t *testing.T) (N.PacketWriter, *destinationReportingSource, func()) {
	t.Helper()
	sink, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	source := &destinationReportingSource{
		remaining:   3,
		payload:     make([]byte, 64),
		destination: M.SocksaddrFromNet(sink.LocalAddr()),
	}
	return bufio.NewPacketConn(sink), source, func() { _ = sink.Close() }
}

// TestPacketCopyRecordsReceivedActivity is the fix for a packet connection that could never prove it
// was alive.
//
// A transition reclaims only what it can prove is idle, and "no transfer has ever been observed" is
// deliberately not idle - that is what a spliced connection looks like from userspace. A packet
// connection read from the peer is a real observation, so the download direction must record it or
// every UDP flow would stay in the unobserved state for the life of the tunnel and be protected
// indefinitely.
func TestPacketCopyRecordsReceivedActivity(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	destination, source, cleanup := packetActivityFixture(t)
	defer cleanup()

	state := managedConnState{createdAt: time.Now(), generation: manager.generation.Load()}
	require.Zero(t, state.lastActive.Load(), "activity was recorded before anything was sent")

	var done atomic.Bool
	manager.packetConnectionCopy(
		context.Background(), source, destination, true, &done, nil, nil, nil, &state, nil)

	require.NotZero(t, state.lastActive.Load(),
		"the copy loop received datagrams but the connection still reports no observed activity, so a "+
			"transition would protect it forever")
}

// TestPacketCopyUploadIsNotEvidenceOfAPath is the other half, and the field case: an old UDP flow keeps
// sending after a Wi-Fi to cellular handover, the kernel keeps accepting the datagrams, and nothing
// comes back.
//
// A UDP write returns success whenever the local socket buffer has room; the route is not consulted
// for the datagram's fate. If uploads refreshed lastActive, such a flow would never look idle, the
// transition drain would keep it, and the sweep would keep sparing it - a black hole for the life of
// the tunnel. The receiving direction is the only observation that can distinguish it.
func TestPacketCopyUploadIsNotEvidenceOfAPath(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	destination, source, cleanup := packetActivityFixture(t)
	defer cleanup()

	state := managedConnState{createdAt: time.Now(), generation: manager.generation.Load()}

	var done atomic.Bool
	manager.packetConnectionCopy(
		context.Background(), source, destination, false, &done, nil, nil, nil, &state, nil)

	require.Zero(t, state.lastActive.Load(),
		"an upload refreshed lastActive; a dead UDP path would then look active for as long as the "+
			"application keeps sending")
}

// TestPacketCopyWithoutStateIsUnchanged keeps the fast path honest: a connection the manager does not
// own carries no counter and must behave exactly as it did before.
func TestPacketCopyWithoutStateIsUnchanged(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	destination, source, cleanup := packetActivityFixture(t)
	defer cleanup()

	var done atomic.Bool
	manager.packetConnectionCopy(
		context.Background(), source, destination, false, &done, nil, nil, nil, nil, nil)
}

// TestManagedConnStateIsFoundThroughWrappers is what makes the copy-site observation reach the
// connection it is about.
//
// By the time a connection arrives at the copy loops it may sit under the dialer's power counters or
// a protocol's own wrapper. Asserting only on the outermost value would observe nothing for exactly
// those connections - the ones with a counter already attached.
func TestManagedConnStateIsFoundThroughWrappers(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	socket, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer socket.Close()

	tracked, isTracked := manager.TrackPacketConn(socket).(*trackedPacketConn)
	require.True(t, isTracked)
	require.Equal(t, &tracked.managedConnState, managedConnStateOf(tracked))

	wrapped := bufio.NewCounterPacketConn(tracked, nil, nil)
	require.Equal(t, &tracked.managedConnState, managedConnStateOf(wrapped),
		"the walk did not reach the managed connection under a wrapper")

	require.Nil(t, managedConnStateOf(M.Socksaddr{}))
	require.Nil(t, managedConnStateOf(nil))
}
