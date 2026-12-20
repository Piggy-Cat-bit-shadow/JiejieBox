package masque

import (
	"context"
	"io"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

type auditR26DeviceProbe struct {
	packets chan []byte
}

func newAuditR26DeviceProbe() *auditR26DeviceProbe {
	return &auditR26DeviceProbe{packets: make(chan []byte, 64)}
}

func (p *auditR26DeviceProbe) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	for _, packet := range packetBuffers {
		p.packets <- append([]byte(nil), packet.Bytes()...)
	}
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (p *auditR26DeviceProbe) FrontHeadroom() int { return PacketHeadroom }

func (p *auditR26DeviceProbe) NewOutboundQueue(handler func([]*buf.Buffer)) *tun.OutboundQueue {
	return newTestOutboundQueue(handler)
}

type auditR26OwnerProbe struct {
	*auditR26DeviceProbe
	access  sync.Mutex
	owners  []*SessionOwner
	release [][]netip.Addr
}

func newAuditR26OwnerProbe() *auditR26OwnerProbe {
	return &auditR26OwnerProbe{auditR26DeviceProbe: newAuditR26DeviceProbe()}
}

func (p *auditR26OwnerProbe) ReleaseSession(addresses []netip.Addr) {
	p.access.Lock()
	p.release = append(p.release, append([]netip.Addr(nil), addresses...))
	p.access.Unlock()
}

func (p *auditR26OwnerProbe) ReleaseSessionOwner(owner *SessionOwner) {
	p.access.Lock()
	p.owners = append(p.owners, owner)
	p.access.Unlock()
}

func (p *auditR26OwnerProbe) releasedOwners() []*SessionOwner {
	p.access.Lock()
	defer p.access.Unlock()
	return append([]*SessionOwner(nil), p.owners...)
}

// auditR26CarrierStream is a live request stream plus, for the native carrier,
// a controllable HTTP/3 datagram channel. Incoming capsule bytes are written
// synchronously through an io.Pipe, so the production session loops parse them.
type auditR26CarrierStream struct {
	inputReader *io.PipeReader
	inputWriter *io.PipeWriter
	outgoing    chan []byte
	datagrams   chan []byte
	native      bool
	closeOnce   sync.Once
}

func newAuditR26CarrierStream(native bool) *auditR26CarrierStream {
	reader, writer := io.Pipe()
	return &auditR26CarrierStream{
		inputReader: reader,
		inputWriter: writer,
		outgoing:    make(chan []byte, 64),
		datagrams:   make(chan []byte, 32),
		native:      native,
	}
}

func (s *auditR26CarrierStream) Read(p []byte) (int, error) { return s.inputReader.Read(p) }

func (s *auditR26CarrierStream) Write(p []byte) (int, error) {
	s.outgoing <- append([]byte(nil), p...)
	return len(p), nil
}

func (s *auditR26CarrierStream) Close() error {
	s.closeOnce.Do(func() {
		_ = s.inputWriter.CloseWithError(io.ErrClosedPipe)
		_ = s.inputReader.CloseWithError(io.ErrClosedPipe)
	})
	return nil
}

func (s *auditR26CarrierStream) writeInput(payload []byte) error {
	_, err := s.inputWriter.Write(payload)
	return err
}

func (s *auditR26CarrierStream) DatagramsEnabled() bool { return s.native }

func (s *auditR26CarrierStream) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	select {
	case datagram := <-s.datagrams:
		return datagram, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *auditR26CarrierStream) SendDatagram([]byte) error { return nil }

type auditR26LiveSession struct {
	t       *testing.T
	server  *Server
	probe   *auditR26OwnerProbe
	current *serverSession
	stream  *auditR26CarrierStream
	done    chan error
	replies chan []byte
	retired bool
}

var auditR26NextRequestID atomic.Uint64

func (h *auditR26LiveSession) sendInput(payload []byte) {
	h.t.Helper()
	if err := h.stream.writeInput(payload); err != nil {
		h.t.Fatalf("writing carrier input failed: %v", err)
	}
}

func (h *auditR26LiveSession) advertise(routes []AddressRange) {
	h.t.Helper()
	capsule := newRouteCapsule(routes)
	payload := append([]byte(nil), capsule.Bytes()...)
	capsule.Release()
	h.sendInput(payload)
}

// barrier writes an ADDRESS_REQUEST and waits for the server's direct
// ADDRESS_ASSIGN write on the request stream. Both are processed serially by
// loopCapsule, so every earlier capsule has completed before barrier returns.
func (h *auditR26LiveSession) barrier() {
	h.t.Helper()
	address := h.current.addresses[0]
	capsule := newAddressCapsule(capsuleTypeAddressRequest, []AssignedAddress{{
		RequestID: auditR26NextRequestID.Add(1),
		Prefix:    netip.PrefixFrom(address, address.BitLen()),
	}})
	payload := append([]byte(nil), capsule.Bytes()...)
	capsule.Release()
	h.sendInput(payload)
	select {
	case <-h.stream.outgoing:
	case <-time.After(5 * time.Second):
		h.t.Fatal("session did not cross the control capsule barrier")
	}
}

func (h *auditR26LiveSession) sendPacket(packet []byte) {
	h.t.Helper()
	payload := append([]byte{0}, packet...)
	if h.stream.native {
		select {
		case h.stream.datagrams <- payload:
		case <-time.After(5 * time.Second):
			h.t.Fatal("native carrier did not accept a datagram")
		}
		return
	}
	framed := appendVarint(nil, transportCapsuleDatagram)
	framed = appendVarint(framed, uint64(len(payload)))
	framed = append(framed, payload...)
	h.sendInput(framed)
}

func (h *auditR26LiveSession) waitReply() []byte {
	h.t.Helper()
	select {
	case packet := <-h.replies:
		return packet
	case <-time.After(5 * time.Second):
		h.t.Fatal("session did not emit the expected queued packet")
		return nil
	}
}

func (h *auditR26LiveSession) waitDevice() []byte {
	h.t.Helper()
	select {
	case packet := <-h.probe.packets:
		return packet
	case <-time.After(5 * time.Second):
		h.t.Fatal("device probe received no packet")
		return nil
	}
}

func (h *auditR26LiveSession) peerRoutes() []AddressRange {
	h.server.access.RLock()
	defer h.server.access.RUnlock()
	return append([]AddressRange(nil), h.current.peerRoutes...)
}

func (h *auditR26LiveSession) retire() {
	if h.retired {
		return
	}
	h.retired = true
	h.current.cancel(context.Canceled)
	_ = h.stream.Close()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		h.t.Error("session did not stop before retirement")
	}
	h.server.releaseSession(h.current)
}

func auditR26StartLiveSession(t *testing.T, server *Server, probe *auditR26OwnerProbe, user string, address netip.Addr, native bool) *auditR26LiveSession {
	t.Helper()
	current := tunnelSession(t, server, []netip.Addr{address}, nil)
	current.user = user
	current.owner = &SessionOwner{session: current}
	stream := newAuditR26CarrierStream(native)
	current.session = newSession(context.Background(), stream, current, func() int { return PacketHeadroom })
	replies := make(chan []byte, 128)
	current.queue = newTestOutboundQueue(func(packetBuffers []*buf.Buffer) {
		for _, packet := range packetBuffers {
			replies <- append([]byte(nil), packet.Bytes()...)
		}
		buf.ReleaseMulti(packetBuffers)
	})
	registerSession(server, current)
	done := make(chan error, 1)
	go func() { done <- current.run() }()
	live := &auditR26LiveSession{
		t: t, server: server, probe: probe, current: current, stream: stream,
		done: done, replies: replies,
	}
	t.Cleanup(live.retire)
	return live
}

const transportCapsuleDatagram = 0

func auditR26Wildcard(family6 bool) []AddressRange {
	if family6 {
		return []AddressRange{{
			Start:    netip.MustParseAddr("::"),
			End:      netip.MustParseAddr("ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"),
			Protocol: 0,
		}}
	}
	return []AddressRange{{
		Start:    netip.MustParseAddr("0.0.0.0"),
		End:      netip.MustParseAddr("255.255.255.255"),
		Protocol: 0,
	}}
}

func auditR26TestPacket(family6 bool, source, destination netip.Addr) []byte {
	if family6 {
		return buildOwnershipIPv6Packet(source, destination, uint8(header.UDPProtocolNumber), 64)
	}
	return buildOwnershipIPv4Packet(source, destination, uint8(header.UDPProtocolNumber), 64)
}

func auditR26DualServer(t *testing.T, probe *auditR26OwnerProbe, grants map[string][]netip.Prefix) *Server {
	t.Helper()
	server := newTestServer(t, ServerOptions{
		Address: []netip.Prefix{
			netip.MustParsePrefix("198.18.0.1/24"),
			netip.MustParsePrefix("2001:db8::1/64"),
		},
		SourceGrants: grants,
	})
	server.handler = probe
	return server
}

func auditR26ICMPProtocol(family6 bool) uint8 {
	if family6 {
		return uint8(header.ICMPv6ProtocolNumber)
	}
	return uint8(header.ICMPv4ProtocolNumber)
}

// TestAuditR26WildcardAdvertisementCannotAuthorizeAnySource is the full default-deny
// counterexample. No local grant exists, yet A advertises 0/0 or ::/0. Sources which
// are neither assigned to A nor otherwise authorized - both public and private/ULA -
// must be rejected on both native HTTP Datagrams and DATAGRAM capsules, for IPv4 and
// IPv6. The wire path includes the real ROUTE_ADVERTISEMENT and DATAGRAM parsers.
func TestAuditR26WildcardAdvertisementCannotAuthorizeAnySource(t *testing.T) {
	for _, native := range []bool{true, false} {
		for _, family6 := range []bool{false, true} {
			name := "capsule"
			if native {
				name = "native-datagram"
			}
			if family6 {
				name += "/ipv6"
			} else {
				name += "/ipv4"
			}
			t.Run(name, func(t *testing.T) {
				probe := newAuditR26OwnerProbe()
				server := auditR26DualServer(t, probe, nil)
				address := netip.MustParseAddr("198.18.0.2")
				if family6 {
					address = netip.MustParseAddr("2001:db8::2")
				}
				live := auditR26StartLiveSession(t, server, probe, "alice", address, native)
				live.advertise(auditR26Wildcard(family6))
				live.barrier()

				require.Empty(t, live.peerRoutes(),
					"without a server-local grant a client route statement is not effective")
				require.False(t, server.Contains(netip.MustParseAddr("192.0.2.44")))
				require.False(t, server.Contains(netip.MustParseAddr("fd00:dead::44")))

				var sources, destination netip.Addr
				if family6 {
					sources = netip.MustParseAddr("2001:db8:dead::77")
					destination = server.inet6Address
				} else {
					sources = netip.MustParseAddr("203.0.113.77")
					destination = server.inet4Address
				}
				for _, source := range []netip.Addr{sources} {
					require.Nil(t, server.OwnerForSource(source))
					require.Nil(t, server.lookup(source, uint8(header.UDPProtocolNumber)))
					packet := auditR26TestPacket(family6, source, destination)
					live.sendPacket(packet)
					reply := live.waitReply()
					replySource, replyDestination, replyProtocol, valid := packetAddresses(reply)
					require.True(t, valid)
					require.Equal(t, source, replyDestination)
					require.Equal(t, auditR26ICMPProtocol(family6), replyProtocol)
					if family6 {
						require.Equal(t, server.inet6Address, replySource)
					} else {
						require.Equal(t, server.inet4Address, replySource)
					}
				}
				select {
				case packet := <-probe.packets:
					t.Fatalf("an unauthorized wildcard-advertised source reached the device: %x", packet)
				default:
				}
				require.False(t, server.Contains(sources))
			})
		}
	}
}

// TestAuditR26SiteToSiteGrantOwnershipAndCleanup exercises a legitimate grant on
// both carriers and families. A has alice's local grant, B is a second identity;
// both advertise a wildcard (B's is unauthorized). Source acceptance, return route,
// OwnerForSource and Contains must name A, B's retirement must not affect A, and
// A's withdrawal/reconnect must remove and restore every view together.
func TestAuditR26SiteToSiteGrantOwnershipAndCleanup(t *testing.T) {
	for _, native := range []bool{true, false} {
		for _, family6 := range []bool{false, true} {
			name := "capsule"
			if native {
				name = "native-datagram"
			}
			if family6 {
				name += "/ipv6"
			} else {
				name += "/ipv4"
			}
			t.Run(name, func(t *testing.T) {
				var grant netip.Prefix
				var source, other, outside, destination, addressA, addressB netip.Addr
				if family6 {
					grant = netip.MustParsePrefix("fd00:50::/64")
					addressA, addressB = netip.MustParseAddr("2001:db8::2"), netip.MustParseAddr("2001:db8::3")
					source, outside = netip.MustParseAddr("fd00:50::123"), netip.MustParseAddr("fd00:51::5")
					other, destination = netip.MustParseAddr("2001:db8:dead::44"), netip.MustParseAddr("2001:db8:ffff::250")
				} else {
					grant = netip.MustParsePrefix("192.168.50.0/24")
					addressA, addressB = netip.MustParseAddr("198.18.0.2"), netip.MustParseAddr("198.18.0.3")
					source, outside = netip.MustParseAddr("192.168.50.123"), netip.MustParseAddr("192.168.51.5")
					other, destination = netip.MustParseAddr("203.0.113.44"), netip.MustParseAddr("203.0.113.250")
				}
				probe := newAuditR26OwnerProbe()
				server := auditR26DualServer(t, probe, map[string][]netip.Prefix{
					"alice": {grant},
				})
				a := auditR26StartLiveSession(t, server, probe, "alice", addressA, native)
				b := auditR26StartLiveSession(t, server, probe, "bob", addressB, native)
				a.advertise(auditR26Wildcard(family6))
				b.advertise(auditR26Wildcard(family6))
				a.barrier()
				b.barrier()

				require.Equal(t, []AddressRange{{Start: grant.Masked().Addr(), End: lastAddress(grant), Protocol: 0}}, a.peerRoutes(),
					"alice's wildcard claim must be narrowed to exactly her local grant")
				require.Empty(t, b.peerRoutes(), "bob has no grant, so his route advertisement is ineffective")
				require.True(t, server.Contains(source))
				require.False(t, server.Contains(outside))
				require.False(t, server.Contains(other))
				require.Same(t, a.current.owner, server.OwnerForSource(source))
				require.Nil(t, server.OwnerForSource(outside))
				require.Same(t, a.current, server.lookup(source, uint8(header.UDPProtocolNumber)))
				require.Nil(t, server.lookup(outside, uint8(header.UDPProtocolNumber)))

				grantedPacket := auditR26TestPacket(family6, source, destination)
				a.sendPacket(grantedPacket)
				require.Equal(t, grantedPacket, a.waitDevice())

				// B advertises the same wildcard but may not use alice's granted source.
				b.sendPacket(grantedPacket)
				rejected := b.waitReply()
				_, rejectedDestination, rejectedProtocol, valid := packetAddresses(rejected)
				require.True(t, valid)
				require.Equal(t, source, rejectedDestination)
				require.Equal(t, auditR26ICMPProtocol(family6), rejectedProtocol)
				select {
				case packet := <-probe.packets:
					t.Fatalf("B delivered a source owned by A's grant: %x", packet)
				default:
				}
				require.Same(t, a.current.owner, server.OwnerForSource(source))
				require.Same(t, a.current, server.lookup(source, uint8(header.UDPProtocolNumber)))

				// A return packet for the granted source must go to the same A session
				// whose token OwnerForSource returned, never to B's overlapping claim.
				returnPacket := auditR26TestPacket(family6, destination, source)
				returnBuffer := ownedPacketBuffer(returnPacket)
				require.NoError(t, server.WritePacketBuffers([]*buf.Buffer{returnBuffer}, false))
				require.Equal(t, returnPacket, a.waitReply())
				select {
				case packet := <-b.replies:
					t.Fatalf("return traffic for alice's granted source was queued to B: %x", packet)
				default:
				}

				// B's retirement cannot remove A's ownership, grant route or cleanup.
				b.retire()
				require.True(t, b.current.owner.Retired())
				require.False(t, a.current.owner.Retired())
				require.Same(t, a.current.owner, server.OwnerForSource(source))
				require.Same(t, a.current, server.lookup(source, uint8(header.UDPProtocolNumber)))
				require.True(t, server.Contains(source))
				require.Equal(t, []*SessionOwner{b.current.owner}, probe.releasedOwners())
				a.sendPacket(grantedPacket)
				require.Equal(t, grantedPacket, a.waitDevice())

				// Withdrawing the client's advertisement removes every authorization view.
				a.advertise(nil)
				a.barrier()
				require.Empty(t, a.peerRoutes())
				require.False(t, server.Contains(source))
				require.Nil(t, server.OwnerForSource(source))
				require.Nil(t, server.lookup(source, uint8(header.UDPProtocolNumber)))
				a.sendPacket(grantedPacket)
				rejected = a.waitReply()
				_, rejectedDestination, rejectedProtocol, valid = packetAddresses(rejected)
				require.True(t, valid)
				require.Equal(t, source, rejectedDestination)
				require.Equal(t, auditR26ICMPProtocol(family6), rejectedProtocol)
				select {
				case packet := <-probe.packets:
					t.Fatalf("a withdrawn source reached the device: %x", packet)
				default:
				}

				// The assigned address is still a source after route withdrawal.
				ownAssignedPacket := auditR26TestPacket(family6, addressA, destination)
				a.sendPacket(ownAssignedPacket)
				require.Equal(t, ownAssignedPacket, a.waitDevice())

				// Re-advertising inside the unchanged local grant restores all views.
				a.advertise(auditR26Wildcard(family6))
				a.barrier()
				require.Same(t, a.current.owner, server.OwnerForSource(source))
				require.Same(t, a.current, server.lookup(source, uint8(header.UDPProtocolNumber)))
				require.True(t, server.Contains(source))
				a.sendPacket(grantedPacket)
				require.Equal(t, grantedPacket, a.waitDevice())

				a.retire()
				require.True(t, a.current.owner.Retired())
				require.False(t, server.Contains(source))
				require.Nil(t, server.OwnerForSource(source))
				require.Nil(t, server.lookup(source, uint8(header.UDPProtocolNumber)))
				require.ElementsMatch(t, []*SessionOwner{a.current.owner, b.current.owner}, probe.releasedOwners())

				// Reconnect alice through the server's real address pool. The new
				// generation gets a new owner token and can reacquire the same grant.
				var allocated netip.Addr
				var ok bool
				for _, pool := range server.pools {
					if pool.prefix.Addr().BitLen() != addressA.BitLen() {
						continue
					}
					allocated, ok = pool.allocate("alice")
					break
				}
				require.True(t, ok, "alice's released tunnel address was not allocatable for reconnect")
				a2 := auditR26StartLiveSession(t, server, probe, "alice", allocated, native)
				require.NotSame(t, a.current.owner, a2.current.owner)
				a2.advertise(auditR26Wildcard(family6))
				a2.barrier()
				require.Same(t, a2.current.owner, server.OwnerForSource(source))
				require.Same(t, a2.current, server.lookup(source, uint8(header.UDPProtocolNumber)))
				require.True(t, server.Contains(source))
				a2.sendPacket(grantedPacket)
				require.Equal(t, grantedPacket, a2.waitDevice())
				a2.retire()
				require.ElementsMatch(t,
					[]*SessionOwner{a.current.owner, b.current.owner, a2.current.owner},
					probe.releasedOwners())
			})
		}
	}
}

func lastAddress(prefix netip.Prefix) netip.Addr {
	raw := prefix.Masked().Addr().AsSlice()
	for index := prefix.Bits(); index < len(raw)*8; index++ {
		raw[index/8] |= 1 << (7 - index%8)
	}
	address, ok := netip.AddrFromSlice(raw)
	if !ok {
		panic("invalid prefix")
	}
	return address
}

func TestAuditR26SourceGrantValidation(t *testing.T) {
	tunnel := []netip.Prefix{netip.MustParsePrefix("198.18.0.1/24")}
	valid := []struct {
		name   string
		grants map[string][]netip.Prefix
	}{
		{name: "no grants", grants: nil},
		{name: "disjoint identities", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("192.168.40.0/24")},
			"bob":   {netip.MustParsePrefix("192.168.50.0/24")},
		}},
		{name: "same identity overlapping prefixes", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("192.168.40.0/24"), netip.MustParsePrefix("192.168.40.0/25")},
		}},
	}
	for _, testCase := range valid {
		t.Run("valid/"+testCase.name, func(t *testing.T) {
			_, err := NewServer(ServerOptions{Address: tunnel, SourceGrants: testCase.grants})
			require.NoError(t, err)
		})
	}
	invalid := []struct {
		name   string
		grants map[string][]netip.Prefix
	}{
		{name: "anonymous identity", grants: map[string][]netip.Prefix{
			"": {netip.MustParsePrefix("192.168.40.0/24")},
		}},
		{name: "unmasked prefix", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("192.168.40.1/24")},
		}},
		{name: "invalid prefix", grants: map[string][]netip.Prefix{
			"alice": {{}},
		}},
		{name: "overlaps tunnel pool", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("198.18.0.0/25")},
		}},
		{name: "IPv4-mapped IPv6 prefix", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("::ffff:192.168.40.0/120")},
		}},
		{name: "IPv6 prefix containing mapped space", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("::/0")},
		}},
		{name: "overlapping identities", grants: map[string][]netip.Prefix{
			"alice": {netip.MustParsePrefix("192.168.40.0/23")},
			"bob":   {netip.MustParsePrefix("192.168.41.0/24")},
		}},
	}
	for _, testCase := range invalid {
		t.Run("invalid/"+testCase.name, func(t *testing.T) {
			_, err := NewServer(ServerOptions{Address: tunnel, SourceGrants: testCase.grants})
			require.Error(t, err)
		})
	}
}

// TestAuditR26MappedIPv6CannotBypassIdentityNormalization covers the alternate
// representation probe: ::ffff:198.18.0.3 denotes assigned IPv4 address
// 198.18.0.3. It must resolve to that address's owner for Contains, return
// lookup and the flow owner token, and must not be accepted from the other
// session merely because an IPv6 advertisement covers the mapped range.
func TestAuditR26MappedIPv6CannotBypassIdentityNormalization(t *testing.T) {
	for _, native := range []bool{true, false} {
		name := "capsule"
		if native {
			name = "native-datagram"
		}
		t.Run(name, func(t *testing.T) {
			probe := newAuditR26OwnerProbe()
			server := auditR26DualServer(t, probe, map[string][]netip.Prefix{
				"alice": {netip.MustParsePrefix("fd00:50::/64")},
			})
			a := auditR26StartLiveSession(t, server, probe, "alice",
				netip.MustParseAddr("198.18.0.2"), native)
			b := auditR26StartLiveSession(t, server, probe, "bob",
				netip.MustParseAddr("198.18.0.3"), native)
			a.advertise([]AddressRange{{
				Start:    netip.MustParseAddr("::ffff:198.18.0.0"),
				End:      netip.MustParseAddr("::ffff:198.18.0.255"),
				Protocol: 0,
			}})
			a.barrier()
			require.Empty(t, a.peerRoutes(),
				"alice's grant is fd00:50::/64, not the mapped IPv4 tunnel range")

			mappedVictim := netip.MustParseAddr("::ffff:198.18.0.3")
			mappedOwn := netip.MustParseAddr("::ffff:198.18.0.2")
			require.Equal(t, netip.MustParseAddr("198.18.0.3"), mappedVictim.Unmap())
			require.Same(t, b.current.owner, server.OwnerForSource(mappedVictim),
				"the mapped source must identify the IPv4 address's real owner")
			require.Same(t, b.current, server.lookup(mappedVictim, uint8(header.UDPProtocolNumber)))
			require.True(t, server.Contains(mappedVictim))
			require.Same(t, a.current.owner, server.OwnerForSource(mappedOwn))
			require.Same(t, a.current, server.lookup(mappedOwn, uint8(header.UDPProtocolNumber)))

			// Reproduce the reviewer's ownership-layer probe directly: even if an
			// unfiltered mapped-range advertisement were somehow present, the mapped
			// source must still canonicalize to the assigned IPv4 address's owner and
			// therefore be refused for A. Injection bypasses only the new filter; the
			// shared owner resolver and ingress policy remain the production functions.
			server.access.Lock()
			a.current.peerRoutes = []AddressRange{{
				Start:    netip.MustParseAddr("::ffff:198.18.0.0"),
				End:      netip.MustParseAddr("::ffff:198.18.0.255"),
				Protocol: 0,
			}}
			server.advertisements = append(server.advertisements, a.current)
			server.access.Unlock()
			require.False(t, a.current.allowsIngressSource(mappedVictim, uint8(header.UDPProtocolNumber)),
				"mapped source must resolve to B, never to the advertising A")

			destination := netip.MustParseAddr("2001:db8:ffff::250")
			packet := auditR26TestPacket(true, mappedVictim, destination)
			a.sendPacket(packet)
			reply := a.waitReply()
			_, replyDestination, replyProtocol, valid := packetAddresses(reply)
			require.True(t, valid)
			require.Equal(t, mappedVictim, replyDestination)
			require.Equal(t, uint8(header.ICMPv6ProtocolNumber), replyProtocol)
			select {
			case packet := <-probe.packets:
				t.Fatalf("IPv4-mapped IPv6 form bypassed the victim identity: %x", packet)
			default:
			}
		})
	}
}
