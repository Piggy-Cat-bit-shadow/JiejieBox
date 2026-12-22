package socks

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"

	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Destination DNS ownership on per-datagram destinations
// ---------------------------------------------------------------------------
//
// The dial-time tests in outbound_udp_ownership_test.go only prove the REQUEST that opens a
// session names an address. An unconnected SOCKS5 UDP association and a UoT session in its
// non-connect form carry a destination on EVERY datagram, so the session header alone proves
// nothing about what the peer receives for the datagrams that follow. These tests observe the peer.

// setOwnershipLookupAnswers replaces the package lookup seam with a per-domain answer table for
// one harness. Unknown names fall back to the harness answers (normally empty), which is the
// "no address" fail-closed case.
func setOwnershipLookupAnswers(h *udpOwnershipHarness, answers map[string][]netip.Addr) {
	lookupDestinationAddresses = func(ctx context.Context, router adapter.DNSRouter, options adapter.DNSQueryOptions, domain string) ([]netip.Addr, error) {
		h.lookups = append(h.lookups, domain)
		if h.lookupErr != nil {
			return nil, h.lookupErr
		}
		if result, found := answers[domain]; found {
			return result, nil
		}
		return h.answers, nil
	}
}

func encodeSocks5RelayDatagram(source M.Socksaddr, payload []byte) []byte {
	out := []byte{0, 0, 0}
	out = append(out, serializeSOCKS5Address(source)...)
	return append(out, payload...)
}

func (r *fakeUDPRelay) sendReply(t *testing.T, to *net.UDPAddr, source M.Socksaddr, payload []byte) {
	t.Helper()
	require.NotNil(t, to, "the relay never recorded the client's UDP source address")
	_, err := r.socket.WriteToUDP(encodeSocks5RelayDatagram(source, payload), to)
	require.NoError(t, err)
}

func (r *fakeUDPRelay) expectNoDatagram(t *testing.T) {
	t.Helper()
	select {
	case got := <-r.datagrams:
		t.Fatalf("the UDP relay received an unexpected datagram %q -> %s:%d", got.payload, got.host, got.port)
	case <-time.After(150 * time.Millisecond):
	}
}

// TestOwnedNativePacketDatagramNamesTheResolvedAddress is the native SOCKS5 UDP red probe,
// converted to a permanent regression: the peer decodes the real RFC 1928 UDP request header.
func TestOwnedNativePacketDatagramNamesTheResolvedAddress(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.50"))
	dst := M.ParseSocksaddr("owned.example:53")

	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"owned.example"}, h.lookups)

	n, err := conn.WriteTo([]byte("probe"), dst.NetAddr())
	require.NoError(t, err)
	require.Equal(t, len("probe"), n)

	got := h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPIPv4), got.atyp, "the wire address type must be IPv4")
	require.Equal(t, "203.0.113.50", got.host)
	require.Equal(t, uint16(53), got.port)
	require.Equal(t, "probe", string(got.payload))
}

// TestOwnedNativePacketMapsEveryDestinationAndItsReplies drives one association through several
// destinations: an IPv4 answer, an IPv6 answer, and a second port for the session's own name. It
// also proves the reply path maps the numeric source back to the domain the caller named, with
// the port it used.
func TestOwnedNativePacketMapsEveryDestinationAndItsReplies(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	firstAddress := netip.MustParseAddr("203.0.113.60")
	secondAddress := netip.MustParseAddr("2001:db8::60")
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"first.example":  {firstAddress},
		"second.example": {secondAddress},
	})

	first := M.ParseSocksaddr("first.example:53")
	second := M.ParseSocksaddr("second.example:5353")
	conn, err := h.outbound.ListenPacket(context.Background(), first)
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"first.example"}, h.lookups)

	_, err = conn.WriteTo([]byte("one"), first.NetAddr())
	require.NoError(t, err)
	gotOne := h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPIPv4), gotOne.atyp)
	require.Equal(t, "203.0.113.60", gotOne.host)
	require.Equal(t, uint16(53), gotOne.port)
	require.Equal(t, "one", string(gotOne.payload))

	_, err = conn.WriteTo([]byte("two"), second.NetAddr())
	require.NoError(t, err)
	gotTwo := h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPIPv6), gotTwo.atyp)
	require.Equal(t, "2001:db8::60", gotTwo.host)
	require.Equal(t, uint16(5353), gotTwo.port)
	require.Equal(t, "two", string(gotTwo.payload))
	require.Equal(t, []string{"first.example", "second.example"}, h.lookups)

	// The session's first name keeps the address chosen when the association was opened; another
	// port for the same name must not issue a second lookup.
	third := M.ParseSocksaddr("first.example:443")
	_, err = conn.WriteTo([]byte("three"), third.NetAddr())
	require.NoError(t, err)
	gotThree := h.relay.awaitDatagram(t)
	require.Equal(t, "203.0.113.60", gotThree.host)
	require.Equal(t, uint16(443), gotThree.port)
	require.Equal(t, []string{"first.example", "second.example"}, h.lookups)

	readBuffer := make([]byte, 128)
	h.relay.sendReply(t, gotOne.from, M.SocksaddrFrom(firstAddress, 53), []byte("reply-one"))
	n, from, err := conn.ReadFrom(readBuffer)
	require.NoError(t, err)
	require.Equal(t, "reply-one", string(readBuffer[:n]))
	require.Equal(t, "first.example:53", M.SocksaddrFromNet(from).String(),
		"the reply source must be presented as the domain and port the datagram named")

	h.relay.sendReply(t, gotTwo.from, M.SocksaddrFrom(secondAddress, 5353), []byte("reply-two"))
	n, from, err = conn.ReadFrom(readBuffer)
	require.NoError(t, err)
	require.Equal(t, "reply-two", string(readBuffer[:n]))
	require.Equal(t, "second.example:5353", M.SocksaddrFromNet(from).String())

	// ReadPacket is the other read entry point; the same reply attribution must hold there.
	h.relay.sendReply(t, gotThree.from, M.SocksaddrFrom(firstAddress, 443), []byte("reply-three"))
	buffer := buf.NewSize(128)
	destination, err := conn.(N.NetPacketConn).ReadPacket(buffer)
	require.NoError(t, err)
	require.Equal(t, "first.example:443", destination.String())
	require.Equal(t, "reply-three", string(buffer.Bytes()))
	buffer.Release()
}

func TestOwnedNativePacketRefusesUnresolvableLaterDestination(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.50"))
	initial := M.ParseSocksaddr("initial.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), initial)
	require.NoError(t, err)
	defer conn.Close()

	h.lookupErr = errors.New("test: resolver refused")
	n, err := conn.WriteTo([]byte("bad"), M.ParseSocksaddr("other.example:53").NetAddr())
	require.Error(t, err)
	require.Zero(t, n)
	require.Contains(t, err.Error(), "other.example")
	require.Contains(t, err.Error(), "destination_dns_ownership")
	h.relay.expectNoDatagram(t)

	// The initial destination kept the address and port chosen for it, so it still sends without
	// asking the resolver again.
	_, err = conn.WriteTo([]byte("ok"), initial.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, "203.0.113.50", got.host)
	require.Equal(t, "ok", string(got.payload))
}

// TestOwnedNativePacketWritePacketReturnsTheBufferOnResolutionFailure is the round-2 regression:
// the writer owns the pooled buffer as soon as WritePacket is called (the copy loop does not
// release on error). A datagram that is refused before it reaches the wrapped writer must give
// that buffer back to the pool instead of losing it; the relay must see no datagram at all.
func TestOwnedNativePacketWritePacketReturnsTheBufferOnResolutionFailure(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.50"))
	initial := M.ParseSocksaddr("initial.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), initial)
	require.NoError(t, err)
	defer conn.Close()

	h.lookupErr = errors.New("test: resolver refused")
	buffer := buf.New()
	_, err = buffer.WriteString("must-not-send")
	require.NoError(t, err)
	require.Equal(t, buf.BufferSize, buffer.Cap(), "precondition: a pooled 32 KiB buffer")

	err = conn.(N.PacketWriter).WritePacket(buffer, M.ParseSocksaddr("other.example:53"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "other.example")
	require.Zero(t, buffer.Cap(),
		"the refused WritePacket must return the pooled buffer it was handed")
	require.Zero(t, buffer.Len())
	h.relay.expectNoDatagram(t)
}

func TestOwnedNativePacketRefusesEmptyLaterResolution(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"initial.example": {netip.MustParseAddr("203.0.113.51")},
	})
	conn, err := h.outbound.ListenPacket(context.Background(), M.ParseSocksaddr("initial.example:53"))
	require.NoError(t, err)
	defer conn.Close()

	_, err = conn.WriteTo([]byte("bad"), M.ParseSocksaddr("empty.example:53").NetAddr())
	require.Error(t, err)
	require.Contains(t, err.Error(), "empty.example")
	h.relay.expectNoDatagram(t)
}

func TestWithoutOwnershipNativePacketForwardsDomainDestinations(t *testing.T) {
	h := newUDPOwnershipHarness(t, false, false, netip.MustParseAddr("203.0.113.50"))
	dst := M.ParseSocksaddr("still-a-name.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()
	require.Empty(t, h.lookups, "without the declaration nothing may be resolved locally")

	_, err = conn.WriteTo([]byte("probe"), dst.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPDomain), got.atyp)
	require.Equal(t, "still-a-name.example", got.host)
	require.Equal(t, uint16(53), got.port)
	require.Equal(t, "probe", string(got.payload))
	require.Empty(t, h.lookups)
}

func TestOwnedNativePacketLeavesLiteralDestinationsAlone(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.50"))
	ipv4 := netip.MustParseAddr("198.51.100.77")
	conn, err := h.outbound.ListenPacket(context.Background(), M.SocksaddrFrom(ipv4, 9999))
	require.NoError(t, err)
	defer conn.Close()
	require.Empty(t, h.lookups)

	_, err = conn.WriteTo([]byte("four"), M.SocksaddrFrom(ipv4, 9999).NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPIPv4), got.atyp)
	require.Equal(t, "198.51.100.77", got.host)
	require.Equal(t, uint16(9999), got.port)

	ipv6 := netip.MustParseAddr("2001:db8::77")
	_, err = conn.WriteTo([]byte("six"), M.SocksaddrFrom(ipv6, 9998).NetAddr())
	require.NoError(t, err)
	got = h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPIPv6), got.atyp)
	require.Equal(t, "2001:db8::77", got.host)
	require.Equal(t, uint16(9998), got.port)
	require.Empty(t, h.lookups)
}

func TestOwnedNativePacketStartedOnALiteralStillOwnsLaterDomains(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"later.example": {netip.MustParseAddr("203.0.113.90")},
	})
	literal := M.SocksaddrFrom(netip.MustParseAddr("198.51.100.90"), 53)
	conn, err := h.outbound.ListenPacket(context.Background(), literal)
	require.NoError(t, err)
	defer conn.Close()
	require.Empty(t, h.lookups)

	_, err = conn.WriteTo([]byte("literal"), literal.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, "198.51.100.90", got.host)

	_, err = conn.WriteTo([]byte("named"), M.ParseSocksaddr("later.example:53").NetAddr())
	require.NoError(t, err)
	got = h.relay.awaitDatagram(t)
	require.Equal(t, "203.0.113.90", got.host)
	require.Equal(t, uint16(53), got.port)
	require.Equal(t, "named", string(got.payload))
	require.Equal(t, []string{"later.example"}, h.lookups)
}

func TestOwnedNativePacketUsesAnIPv6InitialAnswer(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("2001:db8::91"))
	dst := M.ParseSocksaddr("v6.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()

	_, err = conn.WriteTo([]byte("six"), dst.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, byte(socks5ATYPIPv6), got.atyp)
	require.Equal(t, "2001:db8::91", got.host)
	require.Equal(t, uint16(53), got.port)
	require.Equal(t, "six", string(got.payload))
}

func TestOwnedNativePacketOffloadMapsBothDirections(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.92"))
	dst := M.ParseSocksaddr("offload.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()

	creator, isCreator := conn.(N.PacketOffloadCreator)
	require.True(t, isCreator)
	offload, created := creator.CreatePacketOffload()
	require.True(t, created)
	require.NotNil(t, offload)

	buffer := buf.NewSize(400)
	buffer.Resize(300, 0)
	_, err = buffer.WriteString("probe")
	require.NoError(t, err)
	require.NoError(t, offload.EncodePacket(buffer, dst))
	decoded := decodeUDPRelayDatagram(buffer.Bytes())
	require.Empty(t, decoded.errors)
	require.Equal(t, byte(socks5ATYPIPv4), decoded.atyp)
	require.Equal(t, "203.0.113.92", decoded.host)
	require.Equal(t, "probe", string(decoded.payload))

	source, err := offload.DecodePacket(buffer)
	require.NoError(t, err)
	require.Equal(t, "offload.example:53", source.String())
	require.Equal(t, "probe", string(buffer.Bytes()))
	buffer.Release()
}

// TestOwnedNativePacketOffloadResolutionFailureLeavesBufferToCaller audits the offload ownership
// contract: PacketOffload.EncodePacket only mutates the packet, the splice caller releases it on
// both success and error (sing-tun stack_go_splice.go packetSpliceUpload returns to a caller that
// always Release()s). A refused name must therefore NOT consume the caller's buffer.
func TestOwnedNativePacketOffloadResolutionFailureLeavesBufferToCaller(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.92"))
	dst := M.ParseSocksaddr("offload.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()

	offload, created := conn.(N.PacketOffloadCreator).CreatePacketOffload()
	require.True(t, created)
	require.NotNil(t, offload)
	buffer := buf.NewSize(400)
	buffer.Resize(300, 0)
	_, err = buffer.WriteString("probe")
	require.NoError(t, err)

	h.lookupErr = errors.New("test: resolver refused")
	err = offload.EncodePacket(buffer, M.ParseSocksaddr("offload-bad.example:53"))
	require.Error(t, err)
	require.Equal(t, 400, buffer.Cap(), "the caller still owns the buffer after an offload encode error")
	require.Equal(t, "probe", string(buffer.Bytes()))
	buffer.Release()
	require.Zero(t, buffer.Cap())
	h.relay.expectNoDatagram(t)
}

func TestOwnedNativePacketBatchMapsEveryDestination(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"batch-one.example": {netip.MustParseAddr("203.0.113.80")},
		"batch-two.example": {netip.MustParseAddr("2001:db8::80")},
	})
	first := M.ParseSocksaddr("batch-one.example:53")
	second := M.ParseSocksaddr("batch-two.example:5353")
	conn, err := h.outbound.ListenPacket(context.Background(), first)
	require.NoError(t, err)
	defer conn.Close()

	writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
	require.True(t, created)
	require.NotNil(t, writer)

	payloads := []string{"one", "second", "third"}
	destinations := []M.Socksaddr{
		first,
		second,
		M.ParseSocksaddr("batch-one.example:443"),
	}
	buffers := make([]*buf.Buffer, len(payloads))
	for index, payload := range payloads {
		buffers[index] = buf.NewSize(len(payload))
		_, err = buffers[index].WriteString(payload)
		require.NoError(t, err)
	}
	require.NoError(t, writer.WritePacketBatch(buffers, destinations))

	wantHosts := []string{"203.0.113.80", "2001:db8::80", "203.0.113.80"}
	wantPorts := []uint16{53, 5353, 443}
	for index := range payloads {
		got := h.relay.awaitDatagram(t)
		require.Equal(t, wantHosts[index], got.host)
		require.Equal(t, wantPorts[index], got.port)
		require.Equal(t, payloads[index], string(got.payload))
	}
	require.Equal(t, []string{"batch-one.example", "batch-two.example"}, h.lookups)
	for index, buffer := range buffers {
		require.Zero(t, buffer.Cap(), "buffer %d must be consumed by the successful native batch", index)
	}
}

func TestOwnedNativePacketBatchFailureSendsResolvedPrefixOnly(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"session.example": {netip.MustParseAddr("203.0.113.82")},
		"prefix.example":  {netip.MustParseAddr("203.0.113.83")},
	})
	session := M.ParseSocksaddr("session.example:53")
	prefix := M.ParseSocksaddr("prefix.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), session)
	require.NoError(t, err)
	defer conn.Close()

	writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
	require.True(t, created)
	buffers := []*buf.Buffer{buf.NewSize(6), buf.NewSize(7)}
	_, _ = buffers[0].WriteString("prefix")
	_, _ = buffers[1].WriteString("refused")
	// The first destination resolves and the second does not. The first packet is delivered by
	// the sequential fallback, the second is never written.
	err = writer.WritePacketBatch(buffers, []M.Socksaddr{prefix, M.ParseSocksaddr("nope.example:53")})
	require.Error(t, err)
	require.Contains(t, err.Error(), "nope.example")
	got := h.relay.awaitDatagram(t)
	require.Equal(t, "203.0.113.83", got.host)
	require.Equal(t, "prefix", string(got.payload))
	h.relay.expectNoDatagram(t)
	for index, buffer := range buffers {
		require.Zero(t, buffer.Cap(), "native batch buffer %d must be released after the failure", index)
	}
}

func TestOwnedNativePacketBatchFailureAtFirstSendsNothing(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"session.example": {netip.MustParseAddr("203.0.113.84")},
	})
	initial := M.ParseSocksaddr("session.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), initial)
	require.NoError(t, err)
	defer conn.Close()

	writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
	require.True(t, created)
	batchOptions := N.ReadWaitOptions{
		FrontHeadroom: N.CalculateFrontHeadroom(conn),
		RearHeadroom:  N.CalculateRearHeadroom(conn),
	}
	buffers := []*buf.Buffer{batchOptions.NewPacketBuffer(), batchOptions.NewPacketBuffer()}
	_, _ = buffers[0].WriteString("bad")
	_, _ = buffers[1].WriteString("after")
	err = writer.WritePacketBatch(buffers, []M.Socksaddr{
		M.ParseSocksaddr("nope.example:53"),
		initial,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "nope.example")
	h.relay.expectNoDatagram(t)
	for index, buffer := range buffers {
		require.Zero(t, buffer.Cap(), "unresolved native batch buffer %d must be returned", index)
	}
}

// ---- UoT ------------------------------------------------------------------------------------

type ownedUoTPipeDialer struct {
	conn net.Conn
}

func (d ownedUoTPipeDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.conn, nil
}

func (d ownedUoTPipeDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("not used")
}

func attachOwnedUoTPipe(t *testing.T, h *udpOwnershipHarness) net.Conn {
	t.Helper()
	client, peer := net.Pipe()
	_ = client.SetDeadline(time.Now().Add(wireTimeout))
	_ = peer.SetDeadline(time.Now().Add(wireTimeout))
	t.Cleanup(func() {
		_ = client.Close()
		_ = peer.Close()
	})
	h.outbound.uotClient.Dialer = ownedUoTPipeDialer{conn: client}
	return peer
}

// TestOwnedUoTNonConnectFramesCarryTheResolvedAddress is the UoT red probe, converted to a permanent
// regression: the request header AND the per-frame destination are decoded from the actual bytes.
func TestOwnedUoTNonConnectFramesCarryTheResolvedAddress(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true, netip.MustParseAddr("203.0.113.50"))
	dst := M.ParseSocksaddr("owned.example:53")
	peer := attachOwnedUoTPipe(t, h)

	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"owned.example"}, h.lookups)

	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("probe"), dst.NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.False(t, req.IsConnect)
	require.Equal(t, "203.0.113.50:53", req.Destination.String())

	frame := make([]byte, 128)
	n, addr, err := uot.NewConn(peer, *req).ReadFrom(frame)
	require.NoError(t, err)
	require.NoError(t, <-writeDone)
	require.Equal(t, "203.0.113.50:53", addr.String(),
		"actual datagram must also use the owned address")
	require.Equal(t, "probe", string(frame[:n]))
}

func TestOwnedUoTNonConnectMapsLaterDestinationsAndReplies(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true)
	firstAddress := netip.MustParseAddr("203.0.113.61")
	secondAddress := netip.MustParseAddr("2001:db8::61")
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"first.example":  {firstAddress},
		"second.example": {secondAddress},
	})
	peer := attachOwnedUoTPipe(t, h)
	first := M.ParseSocksaddr("first.example:53")
	second := M.ParseSocksaddr("second.example:5353")

	conn, err := h.outbound.ListenPacket(context.Background(), first)
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"first.example"}, h.lookups)

	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("one"), first.NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.False(t, req.IsConnect)
	require.Equal(t, "203.0.113.61:53", req.Destination.String())
	server := uot.NewConn(peer, *req)
	frame := make([]byte, 128)
	n, addr, err := server.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.61:53", addr.String())
	require.Equal(t, "one", string(frame[:n]))
	require.NoError(t, <-writeDone)

	go func() {
		_, err := conn.WriteTo([]byte("two"), second.NetAddr())
		writeDone <- err
	}()
	n, addr, err = server.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "[2001:db8::61]:5353", addr.String())
	require.Equal(t, "two", string(frame[:n]))
	require.NoError(t, <-writeDone)
	require.Equal(t, []string{"first.example", "second.example"}, h.lookups)

	// Reply frames are addressed with the numeric endpoint; the caller sees the domain again.
	go func() {
		_, err := server.WriteTo([]byte("reply-one"), M.SocksaddrFrom(firstAddress, 53).NetAddr())
		writeDone <- err
	}()
	n, from, err := conn.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "reply-one", string(frame[:n]))
	require.Equal(t, "first.example:53", M.SocksaddrFromNet(from).String())
	require.NoError(t, <-writeDone)

	go func() {
		_, err := server.WriteTo([]byte("reply-two"), M.SocksaddrFrom(secondAddress, 5353).NetAddr())
		writeDone <- err
	}()
	n, from, err = conn.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "reply-two", string(frame[:n]))
	require.Equal(t, "second.example:5353", M.SocksaddrFromNet(from).String())
	require.NoError(t, <-writeDone)
}

func TestOwnedUoTNonConnectRefusesUnresolvableLaterDestination(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true, netip.MustParseAddr("203.0.113.51"))
	peer := attachOwnedUoTPipe(t, h)
	initial := M.ParseSocksaddr("initial.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), initial)
	require.NoError(t, err)
	defer conn.Close()

	h.lookupErr = errors.New("test: resolver refused")
	_, err = conn.WriteTo([]byte("bad"), M.ParseSocksaddr("other.example:53").NetAddr())
	require.Error(t, err)
	require.Contains(t, err.Error(), "other.example")

	// Nothing at all reached the peer: a refused datagram must not even flush the deferred
	// request header.
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	probe := make([]byte, 1)
	n, readErr := peer.Read(probe)
	require.Zero(t, n)
	require.Error(t, readErr)
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(wireTimeout)))

	// The session is still usable for a destination that does resolve.
	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("ok"), initial.NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.51:53", req.Destination.String())
	frame := make([]byte, 128)
	n, addr, err := uot.NewConn(peer, *req).ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.51:53", addr.String())
	require.Equal(t, "ok", string(frame[:n]))
	require.NoError(t, <-writeDone)
}

// TestOwnedUoTNonConnectWritePacketReturnsTheBufferOnResolutionFailure is the UoT half of the
// round-2 regression: the pooled buffer handed to WritePacket must come back when the name is
// refused locally, and no bytes (not even the lazy UoT request header) may reach the peer.
func TestOwnedUoTNonConnectWritePacketReturnsTheBufferOnResolutionFailure(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true, netip.MustParseAddr("203.0.113.52"))
	peer := attachOwnedUoTPipe(t, h)
	initial := M.ParseSocksaddr("initial.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), initial)
	require.NoError(t, err)
	defer conn.Close()

	h.lookupErr = errors.New("test: resolver refused")
	buffer := buf.New()
	_, err = buffer.WriteString("must-not-send")
	require.NoError(t, err)
	require.Equal(t, buf.BufferSize, buffer.Cap(), "precondition: a pooled 32 KiB buffer")

	err = conn.(N.PacketWriter).WritePacket(buffer, M.ParseSocksaddr("other.example:53"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "other.example")
	require.Zero(t, buffer.Cap(),
		"the refused UoT WritePacket must return the pooled buffer it was handed")
	require.Zero(t, buffer.Len())
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	probe := make([]byte, 1)
	n, readErr := peer.Read(probe)
	require.Zero(t, n)
	require.Error(t, readErr)
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(wireTimeout)))
}

func TestOwnedUoTNonConnectBatchMapsEachDestination(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"batch-one.example": {netip.MustParseAddr("203.0.113.85")},
		"batch-two.example": {netip.MustParseAddr("2001:db8::85")},
	})
	peer := attachOwnedUoTPipe(t, h)
	first := M.ParseSocksaddr("batch-one.example:53")
	second := M.ParseSocksaddr("batch-two.example:5353")
	conn, err := h.outbound.ListenPacket(context.Background(), first)
	require.NoError(t, err)
	defer conn.Close()

	writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
	require.True(t, created)
	batchOptions := N.ReadWaitOptions{
		FrontHeadroom: N.CalculateFrontHeadroom(conn),
		RearHeadroom:  N.CalculateRearHeadroom(conn),
	}
	buffers := []*buf.Buffer{batchOptions.NewPacketBuffer(), batchOptions.NewPacketBuffer()}
	_, _ = buffers[0].WriteString("one")
	_, _ = buffers[1].WriteString("twos")
	writeDone := make(chan error, 1)
	go func() {
		writeDone <- writer.WritePacketBatch(buffers, []M.Socksaddr{first, second})
	}()

	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.85:53", req.Destination.String())
	server := uot.NewConn(peer, *req)
	frame := make([]byte, 128)
	n, addr, err := server.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.85:53", addr.String())
	require.Equal(t, "one", string(frame[:n]))
	n, addr, err = server.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "[2001:db8::85]:5353", addr.String())
	require.Equal(t, "twos", string(frame[:n]))
	require.NoError(t, <-writeDone)
	for index, buffer := range buffers {
		require.Zero(t, buffer.Cap(), "buffer %d must be consumed by the successful UoT batch", index)
	}
}

func TestOwnedUoTNonConnectBatchFailureReturnsEveryBuffer(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"batch-one.example": {netip.MustParseAddr("203.0.113.86")},
	})
	peer := attachOwnedUoTPipe(t, h)
	initial := M.ParseSocksaddr("batch-one.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), initial)
	require.NoError(t, err)
	defer conn.Close()

	writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
	require.True(t, created)
	batchOptions := N.ReadWaitOptions{
		FrontHeadroom: N.CalculateFrontHeadroom(conn),
		RearHeadroom:  N.CalculateRearHeadroom(conn),
	}
	buffers := []*buf.Buffer{batchOptions.NewPacketBuffer(), batchOptions.NewPacketBuffer()}
	_, _ = buffers[0].WriteString("bad")
	_, _ = buffers[1].WriteString("after")
	err = writer.WritePacketBatch(buffers, []M.Socksaddr{
		M.ParseSocksaddr("nope.example:53"),
		initial,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "nope.example")
	for index, buffer := range buffers {
		require.Zero(t, buffer.Cap(), "refused UoT batch buffer %d must be returned", index)
	}
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	probe := make([]byte, 1)
	n, readErr := peer.Read(probe)
	require.Zero(t, n)
	require.Error(t, readErr)
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(wireTimeout)))
}

func TestOwnedUoTConnectModeUsesTheResolvedAddress(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true, netip.MustParseAddr("203.0.113.70"))
	peer := attachOwnedUoTPipe(t, h)

	conn, err := h.outbound.DialContext(context.Background(), N.NetworkUDP,
		M.ParseSocksaddr("connected.example:443"))
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"connected.example"}, h.lookups)

	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.Write([]byte("probe"))
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.True(t, req.IsConnect, "the connected form keeps its request semantics")
	require.Equal(t, "203.0.113.70:443", req.Destination.String())

	frame := make([]byte, 128)
	n, addr, err := uot.NewConn(peer, *req).ReadFrom(frame)
	require.NoError(t, err)
	require.NoError(t, <-writeDone)
	require.Equal(t, "203.0.113.70:443", addr.String(),
		"the connected UoT form carries no per-frame address; the request destination is the target")
	require.Equal(t, "probe", string(frame[:n]))
}

func TestOwnedUoTNonConnectStartedOnALiteralStillOwnsLaterDomains(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"later.example": {netip.MustParseAddr("203.0.113.93")},
	})
	peer := attachOwnedUoTPipe(t, h)
	literal := M.SocksaddrFrom(netip.MustParseAddr("198.51.100.93"), 53)
	conn, err := h.outbound.ListenPacket(context.Background(), literal)
	require.NoError(t, err)
	defer conn.Close()
	require.Empty(t, h.lookups)

	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("named"), M.ParseSocksaddr("later.example:53").NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, "198.51.100.93:53", req.Destination.String(),
		"the request header is the literal the session was opened on")
	frame := make([]byte, 128)
	n, addr, err := uot.NewConn(peer, *req).ReadFrom(frame)
	require.NoError(t, err)
	require.NoError(t, <-writeDone)
	require.Equal(t, "203.0.113.93:53", addr.String(),
		"the later domain destination is owned even though the session opened on a literal")
	require.Equal(t, "named", string(frame[:n]))
}

func TestOwnedUoTNonConnectUsesAnIPv6InitialAnswer(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true, netip.MustParseAddr("2001:db8::94"))
	peer := attachOwnedUoTPipe(t, h)
	dst := M.ParseSocksaddr("v6.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()

	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("six"), dst.NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, "[2001:db8::94]:53", req.Destination.String())
	frame := make([]byte, 128)
	n, addr, err := uot.NewConn(peer, *req).ReadFrom(frame)
	require.NoError(t, err)
	require.NoError(t, <-writeDone)
	require.Equal(t, "[2001:db8::94]:53", addr.String())
	require.Equal(t, "six", string(frame[:n]))
}

func TestWithoutOwnershipUoTNonConnectKeepsTheDomain(t *testing.T) {
	h := newUDPOwnershipHarness(t, false, true, netip.MustParseAddr("203.0.113.50"))
	dst := M.ParseSocksaddr("remote-resolves.example:53")
	peer := attachOwnedUoTPipe(t, h)

	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()
	require.Empty(t, h.lookups)

	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("probe"), dst.NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, "remote-resolves.example:53", req.Destination.String())
	frame := make([]byte, 128)
	n, addr, err := uot.NewConn(peer, *req).ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, "remote-resolves.example:53", addr.String())
	require.Equal(t, "probe", string(frame[:n]))
	require.NoError(t, <-writeDone)
	require.Empty(t, h.lookups)
}

// TestOwnedNativeConnectedModeWritesTheResolvedAddress follows the connected UDP arm's actual
// entry: DialContext(UDP) -> bufio.NewUnbindPacketConn -> ExtendedConn.WriteBuffer -> Write.
func TestOwnedNativeConnectedModeWritesTheResolvedAddress(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.71"))
	conn, err := h.outbound.DialContext(context.Background(), N.NetworkUDP,
		M.ParseSocksaddr("connected-native.example:53"))
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"connected-native.example"}, h.lookups)

	unbound := bufio.NewUnbindPacketConn(conn)
	buffer := buf.NewSize(5)
	_, err = buffer.WriteString("probe")
	require.NoError(t, err)
	require.NoError(t, unbound.WritePacket(buffer, M.Socksaddr{}))

	got := h.relay.awaitDatagram(t)
	require.Equal(t, "203.0.113.71", got.host)
	require.Equal(t, uint16(53), got.port)
	require.Equal(t, "probe", string(got.payload))
}
