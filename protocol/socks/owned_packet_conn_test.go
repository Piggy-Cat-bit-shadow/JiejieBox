package socks

import (
	"context"
	"errors"
	"fmt"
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

// ---------------------------------------------------------------------------
// Round 3: one endpoint, two owners (a resolved name and a literal address)
// ---------------------------------------------------------------------------

// TestOwnedNativePacketMixedDomainAndLiteralReplyAttribution pins the reply attribution of an
// endpoint that was reached both through a name and directly as a literal address. The endpoint is
// then ambiguous: replies must fall back to the numeric source, never alias them to the name.
// The orders cover "name then literal" and "literal then name", with a literal-initial session (the
// independent review's shape) and with a name-initial session.
func TestOwnedNativePacketMixedDomainAndLiteralReplyAttribution(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.60")
	domain := M.ParseSocksaddr("owned.example:53")
	literal := M.SocksaddrFrom(ip, 53)

	for _, testCase := range []struct {
		name          string
		initial       M.Socksaddr
		first, second M.Socksaddr
	}{
		{"domain_then_literal_literal_initial", literal, domain, literal},
		{"literal_then_domain_literal_initial", literal, literal, domain},
		{"literal_then_domain_domain_initial", domain, literal, domain},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			h := newUDPOwnershipHarness(t, true, false)
			setOwnershipLookupAnswers(h, map[string][]netip.Addr{domain.Fqdn: {ip}})
			conn, err := h.outbound.ListenPacket(context.Background(), testCase.initial)
			require.NoError(t, err)
			defer conn.Close()

			_, err = conn.WriteTo([]byte("first"), testCase.first.NetAddr())
			require.NoError(t, err)
			h.relay.awaitDatagram(t)
			_, err = conn.WriteTo([]byte("second"), testCase.second.NetAddr())
			require.NoError(t, err)
			got := h.relay.awaitDatagram(t)
			require.Equal(t, ip.String(), got.host)
			require.Equal(t, uint16(53), got.port)

			h.relay.sendReply(t, got.from, literal, []byte("reply"))
			buffer := make([]byte, 64)
			n, from, err := conn.ReadFrom(buffer)
			require.NoError(t, err)
			require.Equal(t, "reply", string(buffer[:n]))
			require.Equal(t, literal.String(), M.SocksaddrFromNet(from).String(),
				"after both a name and a literal reached the same endpoint, the reply must use the numeric source")
		})
	}
}

// TestOwnedNativePacketMixedAttributionThroughWritePacketAndBatch drives the same ambiguity through
// the other two write entry points; the endpoint ownership decision lives in mapDestination so all
// of them must agree.
func TestOwnedNativePacketMixedAttributionThroughWritePacketAndBatch(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.62")
	domain := M.ParseSocksaddr("mixed.example:53")
	literal := M.SocksaddrFrom(ip, 53)

	t.Run("WritePacket", func(t *testing.T) {
		h := newUDPOwnershipHarness(t, true, false)
		setOwnershipLookupAnswers(h, map[string][]netip.Addr{domain.Fqdn: {ip}})
		conn, err := h.outbound.ListenPacket(context.Background(), literal)
		require.NoError(t, err)
		defer conn.Close()
		writer := conn.(N.PacketWriter)

		first := buf.NewSize(len("domain"))
		_, _ = first.WriteString("domain")
		require.NoError(t, writer.WritePacket(first, domain))
		h.relay.awaitDatagram(t)
		second := buf.NewSize(len("literal"))
		_, _ = second.WriteString("literal")
		require.NoError(t, writer.WritePacket(second, literal))
		got := h.relay.awaitDatagram(t)

		h.relay.sendReply(t, got.from, literal, []byte("reply"))
		buffer := make([]byte, 64)
		n, from, err := conn.ReadFrom(buffer)
		require.NoError(t, err)
		require.Equal(t, "reply", string(buffer[:n]))
		require.Equal(t, literal.String(), M.SocksaddrFromNet(from).String())
	})

	t.Run("WritePacketBatch", func(t *testing.T) {
		h := newUDPOwnershipHarness(t, true, false)
		setOwnershipLookupAnswers(h, map[string][]netip.Addr{domain.Fqdn: {ip}})
		conn, err := h.outbound.ListenPacket(context.Background(), literal)
		require.NoError(t, err)
		defer conn.Close()
		writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
		require.True(t, created)
		options := N.ReadWaitOptions{
			FrontHeadroom: N.CalculateFrontHeadroom(conn),
			RearHeadroom:  N.CalculateRearHeadroom(conn),
		}
		buffers := []*buf.Buffer{options.NewPacketBuffer(), options.NewPacketBuffer()}
		_, _ = buffers[0].WriteString("domain")
		_, _ = buffers[1].WriteString("literal")
		require.NoError(t, writer.WritePacketBatch(buffers, []M.Socksaddr{domain, literal}))
		h.relay.awaitDatagram(t)
		got := h.relay.awaitDatagram(t)

		h.relay.sendReply(t, got.from, literal, []byte("reply"))
		buffer := make([]byte, 64)
		n, from, err := conn.ReadFrom(buffer)
		require.NoError(t, err)
		require.Equal(t, "reply", string(buffer[:n]))
		require.Equal(t, literal.String(), M.SocksaddrFromNet(from).String())
	})
}

// TestOwnedNativePacketGuardProvenanceKeepsTheName is the deterministic layer test for the route
// guard's provenance: the wire destination is the authorised literal, the original the guard
// remembered is the domain, and the literal->domain pair is NOT a literal the client sent. The
// reply therefore keeps the name. A literal the client actually sends afterwards still conflicts.
func TestOwnedNativePacketGuardProvenanceKeepsTheName(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.67")
	domain := M.ParseSocksaddr("guarded.example:53")
	literal := M.SocksaddrFrom(ip, 53)
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{domain.Fqdn: {ip}})
	conn, err := h.outbound.ListenPacket(context.Background(), literal)
	require.NoError(t, err)
	defer conn.Close()

	attributed, isAttributed := conn.(adapter.PacketOriginalDestinationWriter)
	require.True(t, isAttributed, "the owned packet connection must expose the guard provenance entry point")
	buffer := buf.NewSize(len("guarded"))
	_, _ = buffer.WriteString("guarded")
	require.NoError(t, attributed.WritePacketWithOriginal(buffer, literal, domain))
	got := h.relay.awaitDatagram(t)
	require.Equal(t, ip.String(), got.host, "the authorised literal stays the wire destination")
	require.Equal(t, uint16(53), got.port)
	require.Equal(t, "guarded", string(got.payload))
	require.Empty(t, h.lookups, "the provenance path must not resolve the original again")
	require.Zero(t, buffer.Cap(), "the write consumed the buffer")

	h.relay.sendReply(t, got.from, literal, []byte("reply"))
	reply := make([]byte, 64)
	n, from, err := conn.ReadFrom(reply)
	require.NoError(t, err)
	require.Equal(t, "reply", string(reply[:n]))
	require.Equal(t, domain.String(), M.SocksaddrFromNet(from).String(),
		"a guard-authorised literal carrying domain provenance must not conflict with that domain")

	// A literal the CLIENT itself sends to the same endpoint is still a conflicting owner.
	_, err = conn.WriteTo([]byte("client-literal"), literal.NetAddr())
	require.NoError(t, err)
	got = h.relay.awaitDatagram(t)
	h.relay.sendReply(t, got.from, literal, []byte("reply-after-literal"))
	n, from, err = conn.ReadFrom(reply)
	require.NoError(t, err)
	require.Equal(t, "reply-after-literal", string(reply[:n]))
	require.Equal(t, literal.String(), M.SocksaddrFromNet(from).String())
}

// TestOwnedNativePacketRepeatedSingleDomainStillUsesName is the positive control for the conflict
// rule: the same name written repeatedly is not a conflict, and neither is a different endpoint
// (TestOwnedNativePacketMapsEveryDestinationAndItsReplies already covers that).
func TestOwnedNativePacketRepeatedSingleDomainStillUsesName(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.61")
	domain := M.ParseSocksaddr("repeat.example:53")
	h := newUDPOwnershipHarness(t, true, false, ip)
	conn, err := h.outbound.ListenPacket(context.Background(), domain)
	require.NoError(t, err)
	defer conn.Close()

	for attempt := 0; attempt < 2; attempt++ {
		_, err = conn.WriteTo([]byte("again"), domain.NetAddr())
		require.NoError(t, err)
		got := h.relay.awaitDatagram(t)
		h.relay.sendReply(t, got.from, M.SocksaddrFrom(ip, 53), []byte("reply"))
		buffer := make([]byte, 64)
		n, from, err := conn.ReadFrom(buffer)
		require.NoError(t, err)
		require.Equal(t, "reply", string(buffer[:n]))
		require.Equal(t, domain.String(), M.SocksaddrFromNet(from).String())
	}
}

// TestOwnedNativePacketFailedResolutionDoesNotClaimEndpoint: a destination whose resolution fails
// is not sent and must not be recorded as an owner of any endpoint. A later, different name that
// resolves to that same endpoint must still keep its own reverse mapping.
func TestOwnedNativePacketFailedResolutionDoesNotClaimEndpoint(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.63")
	failedName := M.ParseSocksaddr("failed.example:53")
	laterName := M.ParseSocksaddr("later-owned.example:53")
	literal := M.SocksaddrFrom(ip, 53)
	h := newUDPOwnershipHarness(t, true, false)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		failedName.Fqdn: {ip},
		laterName.Fqdn:  {ip},
	})
	conn, err := h.outbound.ListenPacket(context.Background(), literal)
	require.NoError(t, err)
	defer conn.Close()

	h.lookupErr = errors.New("test: resolver refused")
	_, err = conn.WriteTo([]byte("refused"), failedName.NetAddr())
	require.Error(t, err)
	h.relay.expectNoDatagram(t)

	h.lookupErr = nil
	_, err = conn.WriteTo([]byte("sent"), laterName.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, ip.String(), got.host)
	require.Equal(t, "sent", string(got.payload))

	h.relay.sendReply(t, got.from, literal, []byte("reply"))
	buffer := make([]byte, 64)
	n, from, err := conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, "reply", string(buffer[:n]))
	require.Equal(t, laterName.String(), M.SocksaddrFromNet(from).String(),
		"the refused name must not have claimed the endpoint: the only destination sent was later-owned")
}

// TestOwnedNativePacketReturnAttributionEvictsOldestAtCapacity keeps the bounded attribution
// table honest after literal endpoints became owners too: 512 entries are kept, the oldest is
// evicted first, and only eviction (not a conflict) drops a name back to the numeric address.
func TestOwnedNativePacketReturnAttributionEvictsOldestAtCapacity(t *testing.T) {
	total := ownedDestinationReturnCapacity + 1 // domains[0] is seeded, domains[1..512] fill, domains[512] evicts 0
	h := newUDPOwnershipHarness(t, true, false)
	answers := make(map[string][]netip.Addr, total)
	domains := make([]M.Socksaddr, total)
	addresses := make([]netip.Addr, total)
	for index := 0; index < total; index++ {
		address := netip.AddrFrom4([4]byte{10, byte(index >> 8), byte(index), 1})
		name := fmt.Sprintf("evict-%d.example", index)
		domains[index] = M.ParseSocksaddrHostPort(name, 53)
		addresses[index] = address
		answers[name] = []netip.Addr{address}
	}
	setOwnershipLookupAnswers(h, answers)
	conn, err := h.outbound.ListenPacket(context.Background(), domains[0])
	require.NoError(t, err)
	defer conn.Close()

	var from0 *net.UDPAddr
	for index := 0; index < total; index++ {
		_, err = conn.WriteTo([]byte("x"), domains[index].NetAddr())
		require.NoError(t, err)
		got := h.relay.awaitDatagram(t)
		require.Equal(t, addresses[index].String(), got.host)
		if index == 0 {
			from0 = got.from
		}
	}

	readReply := func(source netip.Addr, payload string) string {
		t.Helper()
		h.relay.sendReply(t, from0, M.SocksaddrFrom(source, 53), []byte(payload))
		buffer := make([]byte, 64)
		n, from, err := conn.ReadFrom(buffer)
		require.NoError(t, err)
		require.Equal(t, payload, string(buffer[:n]))
		return M.SocksaddrFromNet(from).String()
	}
	require.Equal(t, M.SocksaddrFrom(addresses[0], 53).String(), readReply(addresses[0], "evicted"),
		"the oldest attribution is evicted at capacity and falls back to the numeric source")
	require.Equal(t, domains[1].String(), readReply(addresses[1], "oldest-kept"))
	require.Equal(t, domains[total-1].String(), readReply(addresses[total-1], "newest-kept"))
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

// TestOwnedUoTNonConnectMixedDomainAndLiteralReplyAttribution is the UoT half of the round-3
// mixed-attribution regression: a literal-initial non-connect session sends both the resolved name
// and the literal address (both orders), then the reply from their shared endpoint must be numeric.
func TestOwnedUoTNonConnectMixedDomainAndLiteralReplyAttribution(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.64")
	domain := M.ParseSocksaddr("owned-uot.example:53")
	literal := M.SocksaddrFrom(ip, 53)

	for _, testCase := range []struct {
		name          string
		first, second M.Socksaddr
	}{
		{"domain_then_literal", domain, literal},
		{"literal_then_domain", literal, domain},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			h := newUDPOwnershipHarness(t, true, true)
			setOwnershipLookupAnswers(h, map[string][]netip.Addr{domain.Fqdn: {ip}})
			peer := attachOwnedUoTPipe(t, h)
			conn, err := h.outbound.ListenPacket(context.Background(), literal)
			require.NoError(t, err)
			defer conn.Close()

			writeDone := make(chan error, 1)
			writeOne := func(payload string, destination M.Socksaddr) {
				go func() {
					_, err := conn.WriteTo([]byte(payload), destination.NetAddr())
					writeDone <- err
				}()
			}
			writeOne("first", testCase.first)
			req, err := uot.ReadRequest(peer)
			require.NoError(t, err)
			require.False(t, req.IsConnect)
			require.Equal(t, literal.String(), req.Destination.String())
			server := uot.NewConn(peer, *req)
			frame := make([]byte, 128)
			n, addr, err := server.ReadFrom(frame)
			require.NoError(t, err)
			require.Equal(t, literal.String(), addr.String())
			require.Equal(t, "first", string(frame[:n]))
			require.NoError(t, <-writeDone)

			writeOne("second", testCase.second)
			n, addr, err = server.ReadFrom(frame)
			require.NoError(t, err)
			require.Equal(t, literal.String(), addr.String())
			require.Equal(t, "second", string(frame[:n]))
			require.NoError(t, <-writeDone)

			go func() {
				_, err := server.WriteTo([]byte("reply"), literal.NetAddr())
				writeDone <- err
			}()
			buffer := make([]byte, 64)
			n, from, err := conn.ReadFrom(buffer)
			require.NoError(t, err)
			require.Equal(t, "reply", string(buffer[:n]))
			require.Equal(t, literal.String(), M.SocksaddrFromNet(from).String(),
				"after both a name and a literal reached the same UoT endpoint, the reply must use the numeric source")
			require.NoError(t, <-writeDone)
		})
	}
}

// TestOwnedUoTNonConnectBatchMixedDomainAndLiteralConflict drives the same shared-endpoint
// ambiguity through the UoT batch writer.
func TestOwnedUoTNonConnectBatchMixedDomainAndLiteralConflict(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.65")
	domain := M.ParseSocksaddr("owned-uot-batch.example:53")
	literal := M.SocksaddrFrom(ip, 53)
	h := newUDPOwnershipHarness(t, true, true)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{domain.Fqdn: {ip}})
	peer := attachOwnedUoTPipe(t, h)
	conn, err := h.outbound.ListenPacket(context.Background(), literal)
	require.NoError(t, err)
	defer conn.Close()

	writer, created := bufio.CreatePacketBatchWriter(conn.(N.NetPacketConn))
	require.True(t, created)
	options := N.ReadWaitOptions{
		FrontHeadroom: N.CalculateFrontHeadroom(conn),
		RearHeadroom:  N.CalculateRearHeadroom(conn),
	}
	buffers := []*buf.Buffer{options.NewPacketBuffer(), options.NewPacketBuffer()}
	_, _ = buffers[0].WriteString("domain")
	_, _ = buffers[1].WriteString("literal")
	writeDone := make(chan error, 1)
	go func() {
		writeDone <- writer.WritePacketBatch(buffers, []M.Socksaddr{domain, literal})
	}()

	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, literal.String(), req.Destination.String())
	server := uot.NewConn(peer, *req)
	frame := make([]byte, 128)
	for attempt := 0; attempt < 2; attempt++ {
		n, addr, err := server.ReadFrom(frame)
		require.NoError(t, err)
		require.Equal(t, literal.String(), addr.String())
		require.Equal(t, []string{"domain", "literal"}[attempt], string(frame[:n]))
	}
	require.NoError(t, <-writeDone)

	go func() {
		_, err := server.WriteTo([]byte("reply"), literal.NetAddr())
		writeDone <- err
	}()
	buffer := make([]byte, 64)
	n, from, err := conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, "reply", string(buffer[:n]))
	require.Equal(t, literal.String(), M.SocksaddrFromNet(from).String())
	require.NoError(t, <-writeDone)
}

// TestOwnedUoTNonConnectFailedResolutionDoesNotClaimEndpoint is the UoT half of the
// failure-not-accounted control.
func TestOwnedUoTNonConnectFailedResolutionDoesNotClaimEndpoint(t *testing.T) {
	ip := netip.MustParseAddr("203.0.113.66")
	failedName := M.ParseSocksaddr("failed-uot.example:53")
	laterName := M.ParseSocksaddr("later-uot.example:53")
	literal := M.SocksaddrFrom(ip, 53)
	h := newUDPOwnershipHarness(t, true, true)
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		failedName.Fqdn: {ip},
		laterName.Fqdn:  {ip},
	})
	peer := attachOwnedUoTPipe(t, h)
	conn, err := h.outbound.ListenPacket(context.Background(), literal)
	require.NoError(t, err)
	defer conn.Close()

	h.lookupErr = errors.New("test: resolver refused")
	_, err = conn.WriteTo([]byte("refused"), failedName.NetAddr())
	require.Error(t, err)
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	probe := make([]byte, 1)
	if n, readErr := peer.Read(probe); n != 0 || readErr == nil {
		t.Fatalf("refused UoT write reached the peer: n=%d err=%v", n, readErr)
	}
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(wireTimeout)))

	h.lookupErr = nil
	writeDone := make(chan error, 1)
	go func() {
		_, err := conn.WriteTo([]byte("sent"), laterName.NetAddr())
		writeDone <- err
	}()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.Equal(t, literal.String(), req.Destination.String())
	server := uot.NewConn(peer, *req)
	frame := make([]byte, 128)
	n, addr, err := server.ReadFrom(frame)
	require.NoError(t, err)
	require.Equal(t, literal.String(), addr.String())
	require.Equal(t, "sent", string(frame[:n]))
	require.NoError(t, <-writeDone)

	go func() {
		_, err := server.WriteTo([]byte("reply"), literal.NetAddr())
		writeDone <- err
	}()
	buffer := make([]byte, 64)
	n, from, err := conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, "reply", string(buffer[:n]))
	require.Equal(t, laterName.String(), M.SocksaddrFromNet(from).String(),
		"the refused name must not have claimed the endpoint: the only destination sent was later-uot")
	require.NoError(t, <-writeDone)
}
