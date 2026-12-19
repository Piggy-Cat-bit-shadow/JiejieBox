package device

import (
	"context"
	"encoding/binary"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// TestPerDestinationQueueMTUIsReportedAndEnforced pins the supported per-peer MTU consumer contract:
// a caller that routes by destination (the shape sing-sstp uses: one outbound queue per peer, with
// SetMTU(link.MTU)) must have PathMTU(destination) select the same queue that the write path uses,
// and that queue's MTU must actually split an oversized packet.
//
// This is the contrast to a packet-only Route, which cannot be queried with only a destination;
// WireGuard's peerRouter stays on that shape and has no per-peer MTU to report (no peer queue is
// given one). This test covers the real plumbing transport/device adds to MemoryTun.
func TestPerDestinationQueueMTUIsReportedAndEnforced(t *testing.T) {
	const deviceMTU = 1400
	lowDestination := netip.MustParseAddr("198.18.0.2")
	highDestination := netip.MustParseAddr("198.18.0.3")
	source := netip.MustParseAddr("198.18.0.1")

	var lowQueue, highQueue *tun.OutboundQueue
	instance, err := New(Options{
		Context: context.Background(),
		Logger:  log.NewNOPFactory().Logger(),
		MTU:     deviceMTU,
		RouteByDestination: func(destination netip.Addr) *tun.OutboundQueue {
			switch destination {
			case lowDestination:
				return lowQueue
			case highDestination:
				return highQueue
			default:
				return nil
			}
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = instance.Close() })
	stackDevice, isStackDevice := instance.(*stackDevice)
	require.True(t, isStackDevice)

	lowPackets := &mtuPacketSink{}
	highPackets := &mtuPacketSink{}
	lowQueue = stackDevice.NewOutboundQueue(lowPackets.write)
	highQueue = stackDevice.NewOutboundQueue(highPackets.write)
	lowQueue.SetMTU(1200)
	highQueue.SetMTU(1300)

	require.Equal(t, uint32(1200), stackDevice.memoryTun.PathMTU(lowDestination),
		"PathMTU must select the per-destination queue, not the device default, for the low-MTU peer")
	require.Equal(t, uint32(1300), stackDevice.memoryTun.PathMTU(highDestination),
		"each peer destination must report its own queue MTU, not the other peer's")
	require.Equal(t, uint32(deviceMTU), stackDevice.memoryTun.PathMTU(netip.MustParseAddr("198.18.0.4")),
		"an unrouted destination uses the default queue and therefore the device MTU")

	packet := mtuTestIPv4UDPPacket(1400, source, lowDestination)
	lowQueue.WriteBuffers([]*buf.Buffer{buf.As(packet)})
	fragments := lowPackets.await(t, 2)
	require.GreaterOrEqual(t, len(fragments), 2, "a 1400-byte IPv4 UDP packet must be split at 1200 bytes")
	totalIPPayload := 0
	for _, fragment := range fragments {
		require.LessOrEqual(t, len(fragment), 1200,
			"every fragment from the low-MTU peer queue must fit the queue's 1200-byte MTU")
		require.Equal(t, uint8(4), fragment[0]>>4)
		headerLength := int(fragment[0]&0x0f) * 4
		totalIPPayload += len(fragment) - headerLength
	}
	require.Equal(t, len(packet)-20, totalIPPayload,
		"the fragments must preserve the original IPv4 payload bytes and length")

	// The other queue's cap is independent: the same packet is bounded by 1300, not by 1200.
	highQueue.WriteBuffers([]*buf.Buffer{buf.As(packet)})
	highFragments := highPackets.await(t, 2)
	maxHigh := 0
	for _, fragment := range highFragments {
		maxHigh = max(maxHigh, len(fragment))
	}
	require.LessOrEqual(t, maxHigh, 1300)
	require.Greater(t, maxHigh, 1200,
		"the high-MTU queue must use its own 1300-byte cap rather than the lower peer's 1200")
	require.Equal(t, len(packet)-20, sumIPv4FragmentPayloads(highFragments))
}

func sumIPv4FragmentPayloads(fragments [][]byte) int {
	total := 0
	for _, fragment := range fragments {
		headerLength := int(fragment[0]&0x0f) * 4
		total += len(fragment) - headerLength
	}
	return total
}

func mtuTestIPv4UDPPacket(size int, source, destination netip.Addr) []byte {
	packet := make([]byte, size)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:4], uint16(size))
	// Flags/fragment offset stay zero: DF is clear, so IPv4 fragmentation is legal.
	packet[8] = 64
	packet[9] = 17
	sourceBytes := source.As4()
	destinationBytes := destination.As4()
	copy(packet[12:16], sourceBytes[:])
	copy(packet[16:20], destinationBytes[:])
	for index := 20; index < size; index++ {
		packet[index] = byte(index)
	}
	return packet
}

type mtuPacketSink struct {
	access  sync.Mutex
	packets [][]byte
	signal  chan struct{}
}

func (s *mtuPacketSink) write(packetBuffers []*buf.Buffer) {
	s.access.Lock()
	for _, packet := range packetBuffers {
		s.packets = append(s.packets, append([]byte(nil), packet.Bytes()...))
	}
	s.access.Unlock()
	buf.ReleaseMulti(packetBuffers)
	signal := s.signal
	if signal == nil {
		signal = make(chan struct{}, 1)
		s.signal = signal
	}
	select {
	case signal <- struct{}{}:
	default:
	}
}

func (s *mtuPacketSink) snapshot() [][]byte {
	s.access.Lock()
	defer s.access.Unlock()
	return append([][]byte(nil), s.packets...)
}

func (s *mtuPacketSink) await(t *testing.T, want int) [][]byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		packets := s.snapshot()
		if len(packets) >= want {
			return packets
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d packet(s) reached the queue handler within the deadline, want at least %d", len(packets), want)
		}
		time.Sleep(time.Millisecond)
	}
}
