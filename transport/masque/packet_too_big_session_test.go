package masque

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// Packet Too Big must be delivered to the session that owns the failing tunnel, and to the
// local stack that sourced the packet, but never to another peer's session.
//
// # Why the local copy exists
//
// The packet that failed was handed to one session's outbound queue, so its IP source is a
// local sender (the endpoint's device or a routed site) or another peer. Writing the error
// into the device is what makes a LOCAL TCP source retransmit with smaller segments; without
// it the source keeps emitting full-MTU packets that are refused forever. That is the
// TestMASQUEPacketTooBig hang, and it is why the local copy is load-bearing rather than
// redundant with the peer copy.
//
// # Why this is a security-relevant test and not just a correctness one
//
// The endpoint serves several peers from one Server. A Packet Too Big is generated because
// a packet the endpoint was SENDING could not fit in one peer's QUIC connection, so the
// peer copy belongs to that peer alone.
//
// The delivery path used to look up the session from the ERROR's destination address, which
// is derived from the quoted packet's source. For an endpoint-generated packet that source
// is the endpoint itself, so the lookup matched nothing and the error was handed to the
// local device instead of into any tunnel. The fix addresses the error to the peer that
// owns the session and queues it on that same session.
//
// That fix is what this test pins. If delivery were ever re-derived by lookup, a packet too
// big on one peer's tunnel could be reported into ANOTHER peer's tunnel - one user's network
// conditions leaking into another user's session - which is why the assertion is on
// cross-session isolation and not merely on "an error was delivered".

// recordingSession is a sessionHandler that records what reached it.
//
// It needs no mutex of its own: the tests below drive one session at a time from a single
// goroutine, and the fields are read only after the call under test has returned.
//
// handlePacketTooBig is reached through session.writePacket when the QUIC connection
// reports a datagram that does not fit. The serverSession.handlePacketTooBig path builds an
// ICMP error and QUEUES it, so the tests below assert on the queued reply and on WHICH
// session received it - the recording handler is the instrument for the writePacket path
// and for proving the other session's handler saw nothing.
type recordingSession struct {
	// packets are the buffers passed to handlePacket.
	packets []*buf.Buffer
	// tooBig are the buffers passed to handlePacketTooBig.
	tooBig []*buf.Buffer
	// mtus are the MTU values reported alongside them.
	mtus []int
}

func (h *recordingSession) handleAddressAssign([]AssignedAddress) error  { return nil }
func (h *recordingSession) handleAddressRequest([]AssignedAddress) error { return nil }
func (h *recordingSession) handleDNSAssign([]DNSConfiguration) error     { return nil }

func (h *recordingSession) handlePREF64([]netip.Prefix) error { return nil }

func (h *recordingSession) handleRouteAdvertisement([]AddressRange) error { return nil }

func (h *recordingSession) handlePacket(buffer *buf.Buffer) {
	h.packets = append(h.packets, buffer)
}

func (h *recordingSession) handlePacketTooBig(buffer *buf.Buffer, mtu int) {
	h.tooBig = append(h.tooBig, buffer)
	h.mtus = append(h.mtus, mtu)
}

// queuedReplies collects the buffers a session handed to its outbound queue.
//
// handlePacketTooBig builds the ICMP error and writes it to the session's queue rather than
// invoking the handler directly, so the queue is the observable effect. The queue delivers
// through its handler loop asynchronously, so this waits for expected replies to arrive
// before draining: without the wait the read would race the loop and see nothing.
func queuedReplies(session *serverSession, expected int) [][]byte {
	var replies [][]byte
	for {
		buffer := session.takeQueuedUntil(func(queued int) bool {
			return len(replies)+queued < expected
		})
		if buffer == nil {
			return replies
		}
		replies = append(replies, append([]byte(nil), buffer.Bytes()...))
		buffer.Release()
	}
}

// newServerSessionForTest builds a serverSession with the given assigned addresses and an
// outbound queue that records what the session sends.
func newServerSessionForTest(t *testing.T, server *Server, addresses []netip.Addr) (*serverSession, *recordingSession) {
	t.Helper()
	handler := &recordingSession{}
	ctx, cancel := context.WithCancelCause(context.Background())
	t.Cleanup(func() { cancel(net.ErrClosed) })
	current := &serverSession{
		session: &session{
			ctx:     ctx,
			cancel:  cancel,
			handler: handler,
		},
		server:    server,
		ctx:       ctx,
		addresses: addresses,
	}
	// The queue's handler records what the session sends, which is how these tests observe
	// a Packet Too Big: handlePacketTooBig builds the error and writes it to the queue.
	current.queue = newTestOutboundQueue(func(packetBuffers []*buf.Buffer) {
		recordDelivery(current, packetBuffers)
	})
	return current, handler
}

// newServerForTest builds the minimum Server a serverSession needs for delivery.
func newServerForTest(t *testing.T) *Server {
	t.Helper()
	server, _ := newServerAndHandlerForTest(t)
	return server
}

// newServerAndHandlerForTest is newServerForTest plus the handler that observes the LOCAL
// copy of a Packet Too Big, which is delivered through WriteInboundBuffers.
func newServerAndHandlerForTest(t *testing.T) (*Server, *ptbTestHandler) {
	t.Helper()
	// The server needs a handler because handlePacketTooBig derives its ICMP headroom from
	// the device through receivedPacketHeadroom, which reads handler.FrontHeadroom.
	handler := &ptbTestHandler{}
	return &Server{
		logger:       logger.NOP(),
		handler:      handler,
		inet4Address: netip.MustParseAddr("198.18.0.1"),
		inet6Address: netip.MustParseAddr("2001:db8::1"),
	}, handler
}

// buildIPv4PacketForTest builds a valid IPv4 packet so buildICMPErrorTo accepts it.
func buildIPv4PacketForTest(t *testing.T, source, destination netip.Addr, payloadLength int) []byte {
	t.Helper()
	total := header.IPv4MinimumSize + payloadLength
	packet := make([]byte, total)
	packet[0] = 0x45
	packet[2] = byte(total >> 8)
	packet[3] = byte(total)
	packet[8] = 64
	packet[9] = 17 // UDP
	copy(packet[12:16], source.AsSlice())
	copy(packet[16:20], destination.AsSlice())
	ipHeader := header.IPv4(packet)
	ipHeader.SetChecksum(0)
	ipHeader.SetChecksum(^ipHeader.CalculateChecksum())
	return packet
}

// TestPacketTooBigIsAlsoDeliveredToTheLocalStack is the PMTU-feedback assertion.
//
// The quoted packet's source is the gateway, so the local copy must be addressed BACK to the
// gateway: that is the only form a local stack matches against its own in-flight send. The
// peer copy is asserted alongside it so a future change cannot satisfy one by deleting the
// other.
func TestPacketTooBigIsAlsoDeliveredToTheLocalStack(t *testing.T) {
	server, handler := newServerAndHandlerForTest(t)

	gateway := netip.MustParseAddr("198.18.0.1")
	peer := netip.MustParseAddr("198.18.0.2")
	session, _ := newServerSessionForTest(t, server, []netip.Addr{peer})

	oversized := buildIPv4PacketForTest(t, gateway, peer, 1400)
	const advertisedMTU = 1311

	session.handlePacketTooBig(buf.As(oversized), advertisedMTU)

	// The local stack must receive exactly one error, and it must be the same ICMP Packet
	// Too Big shape as the peer copy.
	local := handler.localDeliveries()
	require.Len(t, local, 1,
		"the local stack that sourced the oversized packet must be told, or a TCP source "+
			"never lowers its path MTU and every full-size packet is refused forever")
	packet := local[0]
	require.Equal(t, uint8(4), packet[0]>>4, "the local reply must be IPv4")
	require.Equal(t, uint8(3), packet[20], "the local reply must be ICMP Destination Unreachable")
	require.Equal(t, uint8(4), packet[21], "the code must be 4 (Fragmentation Needed)")
	require.Equal(t, gateway.As4(), [4]byte(packet[12:16]),
		"the local error must be sourced from the gateway")
	require.Equal(t, gateway.As4(), [4]byte(packet[16:20]),
		"the local error must be addressed to the quoted packet's SOURCE, which is the "+
			"stack that has to lower its MTU; addressing it to the peer would be ignored "+
			"there because the peer never sent the quoted packet")
	require.Equal(t, uint16(advertisedMTU), uint16(packet[26])<<8|uint16(packet[27]),
		"the advertised MTU must be carried through unchanged")

	// And the peer copy is still produced. Both deliveries are required; this one is the
	// established CONNECT-IP contract, the local one is what makes a TCP flow converge.
	replies := queuedReplies(session, 1)
	require.Len(t, replies, 1,
		"the owning peer must still receive its copy of the Packet Too Big")
	require.Equal(t, peer.As4(), [4]byte(replies[0][16:20]),
		"the peer copy must be addressed to the owning peer")
}

// TestPacketTooBigLocalDeliveryCarriesTheSessionUser is the user-dimension guard for the local
// copy. sing-tun keys named TCP flows by the user carried on the inbound packets that created
// them; a local Packet Too Big delivered with the anonymous identity can never match a named
// flow, so an authenticated CONNECT-IP session would keep retransmitting full-MTU segments
// forever (the TestMASQUEPacketTooBig failure). The anonymous session must stay anonymous.
func TestPacketTooBigLocalDeliveryCarriesTheSessionUser(t *testing.T) {
	for _, testCase := range []struct {
		name string
		user string
	}{
		{name: "authenticated session", user: "alice"},
		{name: "anonymous session", user: ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			server, handler := newServerAndHandlerForTest(t)
			peer := netip.MustParseAddr("198.18.0.2")
			session, _ := newServerSessionForTest(t, server, []netip.Addr{peer})
			session.user = testCase.user

			gateway := netip.MustParseAddr("198.18.0.1")
			oversized := buildIPv4PacketForTest(t, gateway, peer, 1400)
			session.handlePacketTooBig(buf.As(oversized), 1311)

			require.Len(t, handler.localDeliveries(), 1)
			require.Equal(t, []string{testCase.user}, handler.users,
				"the local copy must carry the session's authenticated user so sing-tun's named flow lookup can find the TCP flow")
			queuedReplies(session, 1)
		})
	}
}

// TestPacketTooBigIsDeliveredOnlyToTheOwningSession is the isolation assertion.
func TestPacketTooBigIsDeliveredOnlyToTheOwningSession(t *testing.T) {
	server := newServerForTest(t)

	gateway := netip.MustParseAddr("198.18.0.1")
	peerA := netip.MustParseAddr("198.18.0.2")
	peerB := netip.MustParseAddr("198.18.0.3")

	sessionA, _ := newServerSessionForTest(t, server, []netip.Addr{peerA})
	sessionB, handlerB := newServerSessionForTest(t, server, []netip.Addr{peerB})

	// Register both sessions so a lookup-based implementation would have something to
	// find. Without this the test could pass merely because lookup finds nothing at all,
	// which is not the property being asserted.
	server.access.Lock()
	server.addresses = map[netip.Addr]*serverSession{
		peerA: sessionA,
		peerB: sessionB,
	}
	server.access.Unlock()

	// The oversized packet is one the endpoint was SENDING to peer A, so its source is the
	// gateway - the exact shape that used to be misrouted.
	oversized := buildIPv4PacketForTest(t, gateway, peerA, 1400)

	const advertisedMTU = 1311

	sessionA.handlePacketTooBig(buf.As(oversized), advertisedMTU)

	// The owning session must have exactly one queued reply, and it must be correctly
	// addressed.
	repliesA := queuedReplies(sessionA, 1)
	require.Len(t, repliesA, 1,
		"the owning session must receive exactly one Packet Too Big for its own tunnel")

	packet := repliesA[0]
	require.Equal(t, uint8(4), packet[0]>>4, "the reply must be IPv4")
	require.Equal(t, uint8(3), packet[20], "the reply must be an ICMP Destination Unreachable")
	require.Equal(t, uint8(4), packet[21], "the code must be 4 (Fragmentation Needed)")
	require.Equal(t, gateway.As4(), [4]byte(packet[12:16]),
		"the error must be sourced from the endpoint's gateway")
	require.Equal(t, peerA.As4(), [4]byte(packet[16:20]),
		"the error must be addressed to the OWNING peer, not to the endpoint and not to "+
			"another peer")
	require.Equal(t, uint16(advertisedMTU), uint16(packet[26])<<8|uint16(packet[27]),
		"the advertised MTU must be carried through unchanged")

	// And the OTHER session must have been handed nothing. This is the isolation
	// property: one peer's network conditions must never be reported into another peer's
	// session.
	require.Empty(t, queuedReplies(sessionB, 0),
		"a Packet Too Big for one peer must never be queued on another peer's session; "+
			"that would leak one user's network conditions into another session")
	require.Empty(t, handlerB.tooBig,
		"the other peer's handler must not be invoked either")
	require.Empty(t, handlerB.packets)
}

// TestPacketTooBigIsNotBroadcastToEverySession is the direct cross-user assertion.
//
// The isolation test above uses two peers. This one uses several and requires that exactly
// one session - the owner - receives the error, so an implementation that queued the reply
// on every registered session would fail rather than pass by coincidence.
func TestPacketTooBigIsNotBroadcastToEverySession(t *testing.T) {
	server := newServerForTest(t)
	gateway := netip.MustParseAddr("198.18.0.1")

	type peer struct {
		address netip.Addr
		session *serverSession
		handler *recordingSession
	}

	peers := make([]peer, 0, 4)
	server.access.Lock()
	server.addresses = make(map[netip.Addr]*serverSession, 4)
	server.access.Unlock()

	for index := range 4 {
		address := netip.AddrFrom4([4]byte{198, 18, 0, byte(2 + index)})
		session, handler := newServerSessionForTest(t, server, []netip.Addr{address})
		server.access.Lock()
		server.addresses[address] = session
		server.access.Unlock()
		peers = append(peers, peer{address: address, session: session, handler: handler})
	}

	// The oversized packet belongs to the SECOND peer.
	owner := peers[1]
	oversized := buildIPv4PacketForTest(t, gateway, owner.address, 1400)
	owner.session.handlePacketTooBig(buf.As(oversized), 1311)

	totalDelivered := 0
	for index, current := range peers {
		replies := queuedReplies(current.session, func() int {
			if current.address == owner.address {
				return 1
			}
			return 0
		}())
		totalDelivered += len(replies)
		if current.address == owner.address {
			require.Len(t, replies, 1,
				"the owning peer must receive the error")
			continue
		}
		require.Empty(t, replies,
			"peer %d (%s) must not receive a Packet Too Big generated for %s",
			index, current.address, owner.address)
	}

	require.Equal(t, 1, totalDelivered,
		"exactly one session must receive the error; a broadcast would reach every peer "+
			"and leak one user's conditions into the others")
}

// TestPacketTooBigWithoutAnAssignedAddressIsDropped proves the degenerate case is handled.
//
// With no assigned address in the packet's family there is no peer copy to make, and the
// buffer must be released rather than queued on a session that cannot carry the right
// address family. The LOCAL copy is still delivered: it carries the PMTU correction to the
// source regardless of whether any peer is addressable, and that is the copy the source
// acts on.
func TestPacketTooBigWithoutAnAssignedAddressIsDropped(t *testing.T) {
	server := newServerForTest(t)
	gateway := netip.MustParseAddr("198.18.0.1")
	destination := netip.MustParseAddr("198.18.0.2")

	// A session with NO addresses assigned.
	session, handler := newServerSessionForTest(t, server, nil)

	oversized := buildIPv4PacketForTest(t, gateway, destination, 1400)

	require.NotPanics(t, func() {
		session.handlePacketTooBig(buf.As(oversized), 1311)
	}, "a session with no assignment must not panic")

	require.Empty(t, handler.tooBig,
		"no error may be generated when there is no peer to address it to")
	require.Empty(t, queuedReplies(session, 0),
		"nothing may be queued when there is no peer to address it to")
}

// TestPacketTooBigAddressingFollowsThePacketFamily proves the address family is respected.
//
// An IPv4 oversized packet must produce an IPv4 error addressed to the peer's IPv4 address,
// and likewise for IPv6. With both families assigned, using the wrong one would address the
// error to an address the peer does not have on that tunnel.
func TestPacketTooBigAddressingFollowsThePacketFamily(t *testing.T) {
	server := newServerForTest(t)
	gateway4 := server.inet4Address
	peer4 := netip.MustParseAddr("198.18.0.2")
	peer6 := netip.MustParseAddr("2001:db8::2")

	// Both families assigned, IPv4 first, so a naive "first address" implementation would
	// pick IPv4 even for an IPv6 packet.
	session, _ := newServerSessionForTest(t, server, []netip.Addr{peer4, peer6})

	oversized6 := make([]byte, header.IPv6MinimumSize+8)
	oversized6[0] = 0x60
	oversized6[4] = 0
	oversized6[5] = 8
	oversized6[6] = 17
	oversized6[7] = 64
	copy(oversized6[8:24], gateway4.AsSlice())
	// An IPv6 destination, written directly since inet4Address is what the endpoint sources
	// from for IPv6 through inet6Address.
	copy(oversized6[24:40], server.inet6Address.AsSlice())

	session.handlePacketTooBig(buf.As(oversized6), 1280)

	replies := queuedReplies(session, 1)
	require.Len(t, replies, 1, "the IPv6 packet must produce exactly one error")

	packet := replies[0]
	require.Equal(t, uint8(6), packet[0]>>4,
		"an IPv6 oversized packet must produce an IPv6 error, not an IPv4 one")
	require.Equal(t, uint8(58), packet[6],
		"the IPv6 error must declare ICMPv6 as its next header")
	// The destination must be the peer's IPv6 address, not its IPv4 one.
	require.Equal(t, peer6.As16(), [16]byte(packet[24:40]),
		"the IPv6 error must be addressed to the peer's IPv6 address")
}

// Compile-time reference so the test's use of Socksaddr stays meaningful if the fixtures
// change.
var _ = M.Socksaddr{}

// newTestOutboundQueue builds a usable OutboundQueue.
//
// The zero value is not usable: its rings are uninitialised and Close dereferences them, so
// a fixture that constructs one directly panics during teardown. The queue must come from a
// MemoryTun, which allocates the rings and starts the handler loop.
func newTestOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue {
	memoryTun := tun.NewMemoryTun(tun.MemoryTunOptions{})
	if handler == nil {
		handler = func(packetBuffers []*buf.Buffer) {
			for _, packet := range packetBuffers {
				packet.Release()
			}
		}
	}
	return memoryTun.NewOutboundQueue(handler)
}

// ptbTestHandler satisfies ServerHandler for the Packet Too Big fixture, which needs a
// headroom source, a queue factory, and a record of the LOCAL copies written to the device.
type ptbTestHandler struct {
	// local holds a copy of every packet handed to WriteInboundBuffers. These tests drive
	// one call at a time from one goroutine and read the field after it returns, so no
	// mutex is needed.
	local [][]byte
	// users records the authenticated user each local delivery carried, one entry per
	// WriteInboundBuffers call ("") or WriteInboundBuffersWithUser call (that user).
	users []string
}

func (h *ptbTestHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	return h.WriteInboundBuffersWithUser(packetBuffers, "")
}

func (h *ptbTestHandler) WriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error {
	h.users = append(h.users, user)
	for _, packetBuffer := range packetBuffers {
		h.local = append(h.local, append([]byte(nil), packetBuffer.Bytes()...))
	}
	buf.ReleaseMulti(packetBuffers)
	return nil
}

// localDeliveries returns copies of the packets written into the local device.
func (h *ptbTestHandler) localDeliveries() [][]byte {
	return h.local
}

func (h *ptbTestHandler) FrontHeadroom() int { return PacketHeadroom }

func (h *ptbTestHandler) NewOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue {
	return newTestOutboundQueue(handler)
}
