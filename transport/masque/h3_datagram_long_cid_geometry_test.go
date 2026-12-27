//go:build with_quic

package masque

// R3-B49 / R2-38 regression: an HTTP/3 server with the longest connection ID (20 bytes, as
// WARP uses) sees the real outer QUIC packet budget at 1452 bytes minus the short header, the
// connection ID, the packet number, the AEAD tag and the DATAGRAM frame type. quic-go's
// validateDatagramSize estimate omits the packet number and frame type, so a packet accepted
// there used to be silently discarded when it did not fit the real packet. The session now
// refuses it with an ICMP Packet Too Big naming the accounted ceiling.

import (
	"context"
	stdTLS "crypto/tls"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// startLongCIDGeometryServer starts the production CONNECT-IP server over HTTP/3 only, on a
// quic.Transport whose connection ID length is cidLength. It reuses the geometryDualServer
// handler so the delivered inner packets can be inspected.
func startLongCIDGeometryServer(t *testing.T, cidLength int) *geometryDualServer {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)
	logger := log.NewNOPFactory().NewLogger("r238-long-cid-server")
	handler := &e2eServerHandler{}
	server, err := NewServer(ServerOptions{
		Context: context.Background(),
		Logger:  logger,
		Path:    "/",
		Address: []netip.Prefix{
			netip.MustParsePrefix("10.1.0.1/24"),
			netip.MustParsePrefix("fd00:9::1/64"),
		},
		AdvertiseRoutes: []netip.Prefix{
			netip.MustParsePrefix("192.168.77.0/24"),
			netip.MustParsePrefix("fd00:2::/64"),
		},
		Handler: handler,
	})
	require.NoError(t, err)
	current := &geometryDualServer{server: server, handler: handler}
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	current.address = packetConn.LocalAddr().String()
	current.h3 = &http3.Server{
		Handler: current,
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{certificate},
			NextProtos:   []string{http3.NextProtoH3},
		},
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       60 * time.Second,
			EnableDatagrams:      true,
		},
		EnableDatagrams: true,
	}
	transport := &quic.Transport{Conn: packetConn, ConnectionIDLength: cidLength}
	listener, err := transport.ListenEarly(current.h3.TLSConfig, current.h3.QUICConfig)
	require.NoError(t, err)
	go func() { _ = current.h3.ServeListener(listener) }()
	t.Cleanup(func() {
		_ = current.h3.Close()
		_ = listener.Close()
		_ = transport.Close()
		_ = packetConn.Close()
	})
	return current
}

func waitProbeOutcome(t *testing.T, server *geometryDualServer, handler *geometryClientHandler) (delivered, inbound int) {
	t.Helper()
	deadline := time.Now().Add(800 * time.Millisecond)
	for time.Now().Before(deadline) {
		delivered = len(server.handler.delivered())
		inbound = len(handler.inboundPackets())
		if delivered+inbound > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return delivered, inbound
}

// TestH3DatagramLongConnectionIDBoundaryRefusesWithPTB is the boundary case: with the 1452-byte outer maximum the
// derived inner MTU for a 1401-byte inner tunnel is 1452 (1401 + 51). An inner 1412-byte IPv4
// packet is accepted by quic-go's validator (1 quarter-stream-ID + 1 context ID + 1412 = 1414
// <= 1452-37 = 1415) yet does not fit the real 20-byte-CID wire packet:
//
//	1 short header + 20 CID + 2 PN + 16 tag + 1 DATAGRAM type + 1 qsid + 1 context + 1412 = 1454
//
// Before the fix: silently lost (delivered=0, PTB=0). The session now answers with an ICMP
// Packet Too Big naming the actually safe ceiling instead.
func TestH3DatagramLongConnectionIDBoundaryRefusesWithPTB(t *testing.T) {
	server := startLongCIDGeometryServer(t, 20)
	client, handler, _ := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1452,
		InitialPacketSizeCeiling: 1452,
		DisablePathMTUDiscovery:  true,
	})
	source := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	packet := buildBenchIPv4Packet(1412, 17, source, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, packet), false))
	delivered, inbound := waitProbeOutcome(t, server, handler)
	t.Logf("inner 1412 at outer 1452 with 20-byte server CID: delivered=%d inbound(PTB)=%d", delivered, inbound)
	require.NotEmpty(t, handler.inboundPackets(), "an inner 1412 packet that cannot fit the real wire budget must yield an ICMP PTB, not vanish")
	ptb := handler.inboundPackets()[0]
	require.GreaterOrEqual(t, len(ptb), 28, "the ICMPv4 Packet Too Big must carry its full header")
	require.Equal(t, uint8(4), ptb[0]>>4)
	require.Equal(t, uint8(3), ptb[20], "ICMP Destination Unreachable")
	require.Equal(t, uint8(4), ptb[21], "Fragmentation Needed (DF set)")
	// 1452 outer - 1 short header - 20 connection ID - 4 packet number - 16 AEAD tag -
	// 1 DATAGRAM frame type - 8 quarter-stream-ID - 1 context ID = 1401.
	const wantAdvertisedMTU = uint16(1401)
	require.Equal(t, wantAdvertisedMTU, uint16(ptb[26])<<8|uint16(ptb[27]),
		"the advertised MTU is the accounted HTTP/3 DATAGRAM inner ceiling, not quic-go's overestimate")
}

// TestH3DatagramLongConnectionIDBoundaryDelivers1400 is the safe-boundary control: 1400 bytes fit the same
// 1452-byte outer packet with a 20-byte server CID and must be delivered unchanged.
func TestH3DatagramLongConnectionIDBoundaryDelivers1400(t *testing.T) {
	server := startLongCIDGeometryServer(t, 20)
	client, handler, _ := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1452,
		InitialPacketSizeCeiling: 1452,
		DisablePathMTUDiscovery:  true,
	})
	source := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	packet := buildBenchIPv4Packet(1400, 17, source, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, packet), false))
	delivered := server.handler.delivered()
	deadline := time.Now().Add(2 * time.Second)
	for len(delivered) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		delivered = server.handler.delivered()
	}
	require.Len(t, delivered, 1, "a 1400-byte inner packet fits the 1452 outer packet")
	require.Equal(t, packet, delivered[0])
	t.Logf("inner 1400 at outer 1452 with 20-byte server CID: delivered=%d inbound=%d", len(delivered), len(handler.inboundPackets()))
}

func startDefaultOuterLongCIDProbe(t *testing.T) (*geometryDualServer, *Client, *geometryClientHandler) {
	t.Helper()
	server := startLongCIDGeometryServer(t, 20)
	client, handler, _ := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1331,
		InitialPacketSizeCeiling: 1331,
		DisablePathMTUDiscovery:  true,
	})
	return server, client, handler
}

func waitProbeDelivered(t *testing.T, server *geometryDualServer, want int) [][]byte {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if delivered := server.handler.delivered(); len(delivered) >= want {
			return delivered
		}
		time.Sleep(10 * time.Millisecond)
	}
	return server.handler.delivered()
}

// TestH3DatagramDefaultOuterBoundaryRefusesWithAccuratePTB covers the blocker at the product
// default geometry: outer 1331 (inner MTU 1280 + 51). quic-go's estimate accepts an inner
// 1292-byte packet (1 qsid + 1 context + 1292 = 1294 <= 1331-37) although the real packet with
// a 20-byte server connection ID is 1334 bytes and is silently dropped. The accounted ceiling
// is 1331-51=1280 and the refusal must name exactly that, not the omitted-header estimate.
func TestH3DatagramDefaultOuterBoundaryRefusesWithAccuratePTB(t *testing.T) {
	server, client, handler := startDefaultOuterLongCIDProbe(t)
	source := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, buildBenchIPv4Packet(1292, 17, source, destination)), false))
	delivered, inbound := waitProbeOutcome(t, server, handler)
	require.Zero(t, delivered, "the 1292-byte packet must not reach the server")
	require.Len(t, handler.inboundPackets(), 1, "it must be answered with one ICMP PTB, not silently dropped")
	ptb := handler.inboundPackets()[0]
	require.Equal(t, uint8(4), ptb[0]>>4)
	require.Equal(t, uint8(3), ptb[20])
	require.Equal(t, uint8(4), ptb[21])
	require.Equal(t, uint16(1280), uint16(ptb[26])<<8|uint16(ptb[27]),
		"outer 1331 - 51 accounted overhead = 1280")
	require.Len(t, handler.transportSequence(), 1, "a PTB-eligible refusal must not replace the session")
	t.Logf("inner 1292 at outer 1331 with 20-byte server CID: delivered=%d inbound(PTB)=%d mtu=1280", delivered, inbound)
}

// TestH3DatagramDefaultOuterBoundaryDelivers1280 is the exact accounted boundary control.
func TestH3DatagramDefaultOuterBoundaryDelivers1280(t *testing.T) {
	server, client, handler := startDefaultOuterLongCIDProbe(t)
	source := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	packet := buildBenchIPv4Packet(1280, 17, source, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, packet), false))
	delivered := waitProbeDelivered(t, server, 1)
	require.Len(t, delivered, 1, "the accounted boundary 1280 must cross the default outer 1331 with a 20-byte CID")
	require.Equal(t, packet, delivered[0])
	require.Empty(t, handler.inboundPackets())
}

// TestH3DatagramDefaultOuterOversizeFirstPTBIsAccurate covers the false-first-PTB blocker:
// inner 1402 at outer 1331 must name 1280 immediately; retrying the admitted 1280 is delivered
// without a second PTB.
func TestH3DatagramDefaultOuterOversizeFirstPTBIsAccurate(t *testing.T) {
	server, client, handler := startDefaultOuterLongCIDProbe(t)
	source := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, buildBenchIPv4Packet(1402, 17, source, destination)), false))
	delivered, inbound := waitProbeOutcome(t, server, handler)
	require.Zero(t, delivered)
	require.Len(t, handler.inboundPackets(), 1)
	ptb := handler.inboundPackets()[0]
	require.Equal(t, uint16(1280), uint16(ptb[26])<<8|uint16(ptb[27]), "first PTB must be the accounted max, never 1401")
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, buildBenchIPv4Packet(1280, 17, source, destination)), false))
	deliveredPackets := waitProbeDelivered(t, server, 1)
	require.Len(t, deliveredPackets, 1)
	require.Len(t, handler.inboundPackets(), 1, "the admitted 1280 retry must not produce a second PTB")
	t.Logf("inner 1402 at outer 1331: firstPTB=1280 then inner1280 delivered; inbound=%d delivered=%d", inbound, len(deliveredPackets))
}

// TestH3DatagramLongConnectionIDBoundaryDelivers1401 pins the exact admitted boundary at 1452.
func TestH3DatagramLongConnectionIDBoundaryDelivers1401(t *testing.T) {
	server := startLongCIDGeometryServer(t, 20)
	client, handler, _ := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1452,
		InitialPacketSizeCeiling: 1452,
		DisablePathMTUDiscovery:  true,
	})
	source := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	packet := buildBenchIPv4Packet(1401, 17, source, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, packet), false))
	delivered := waitProbeDelivered(t, server, 1)
	require.Len(t, delivered, 1, "the exact accounted boundary 1401 at outer 1452 must be admitted")
	require.Equal(t, packet, delivered[0])
	require.Empty(t, handler.inboundPackets())
}
