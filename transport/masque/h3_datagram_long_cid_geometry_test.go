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
