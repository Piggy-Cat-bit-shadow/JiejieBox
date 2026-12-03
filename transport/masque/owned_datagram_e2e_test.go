//go:build with_quic

package masque

// The owned DATAGRAM path end to end, through the production session and a REAL QUIC connection.
//
// # The gap this closes
//
// The ownership rules are pinned by owned_datagram_ownership_test.go against a recorder that
// implements the owned-send contract, and the transport's owned capability on a real connection is
// pinned in transport/http. Neither covers the composition: session.writePackets taking a pooled
// buffer, the HTTP/3 owned sender serializing it on a real quic-go connection, the peer decoding it,
// and the buffer being released exactly once. That composition is what B3-2 left open.
//
// # The fixture is real where it matters
//
// The server is the production masque.Server behind a real http3.Server on loopback UDP, and the
// client is the production transport/http client opening a CONNECT-IP tunnel and the production
// session over the returned stream. Only the control-plane capsule exchange is bypassed on the
// client side: the server still assigns an address and advertises routes, and the test reads the
// assignment out of the production session handler before it sends anything.

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/stretchr/testify/require"
)

// e2eUDPDialer hands out connected UDP sockets, which is what the HTTP/3 client dials.
type e2eUDPDialer struct{}

func (d e2eUDPDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(
		netip.AddrPortFrom(destination.Addr, destination.Port)))
}

func (d e2eUDPDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return net.ListenUDP("udp", nil)
}

// e2eServerHandler is the masque.ServerHandler the server delivers decapsulated packets to.
type e2eServerHandler struct {
	access  sync.Mutex
	packets [][]byte
}

func (h *e2eServerHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.access.Lock()
	for _, packetBuffer := range packetBuffers {
		h.packets = append(h.packets, append([]byte(nil), packetBuffer.Bytes()...))
	}
	h.access.Unlock()
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *e2eServerHandler) FrontHeadroom() int { return PacketHeadroom }

func (h *e2eServerHandler) NewOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue {
	return newTestOutboundQueue(handler)
}

func (h *e2eServerHandler) delivered() [][]byte {
	h.access.Lock()
	defer h.access.Unlock()
	delivered := make([][]byte, len(h.packets))
	copy(delivered, h.packets)
	return delivered
}

// e2eTunnelRequest implements transportHTTP.TunnelRequest over a real http3 response writer.
type e2eTunnelRequest struct {
	request   *http.Request
	writer    http.ResponseWriter
	responded bool
}

func (r *e2eTunnelRequest) Request() *http.Request { return r.request }

func (r *e2eTunnelRequest) Source() M.Socksaddr { return M.Socksaddr{} }

func (r *e2eTunnelRequest) Accept() (io.ReadWriteCloser, error) {
	r.responded = true
	r.writer.Header().Set("Capsule-Protocol", "?1")
	r.writer.WriteHeader(http.StatusOK)
	if flusher, ok := r.writer.(http.Flusher); ok {
		flusher.Flush()
	}
	stream, isStream := transportHTTP.HTTP3StreamFunc(r.request.Context(), r.writer)
	if !isStream {
		return nil, errors.New("the HTTP/3 response did not produce a datagram stream")
	}
	return stream, nil
}

func (r *e2eTunnelRequest) Reject(statusCode int, header http.Header) {
	r.responded = true
	r.writer.WriteHeader(statusCode)
}

// e2eClientHandler receives the control capsules and the decapsulated packets of the client side.
type e2eClientHandler struct {
	access   sync.Mutex
	assigned []netip.Addr
	inbound  [][]byte
}

func (h *e2eClientHandler) handleAddressAssign(addresses []AssignedAddress) error {
	h.access.Lock()
	defer h.access.Unlock()
	for _, address := range addresses {
		if address.Prefix.IsValid() {
			h.assigned = append(h.assigned, address.Prefix.Addr())
		}
	}
	return nil
}

func (h *e2eClientHandler) handleAddressRequest([]AssignedAddress) error { return nil }

func (h *e2eClientHandler) handleRouteAdvertisement([]AddressRange) error { return nil }

func (h *e2eClientHandler) handleDNSAssign([]DNSConfiguration) error { return nil }

func (h *e2eClientHandler) handlePREF64([]netip.Prefix) error { return nil }

func (h *e2eClientHandler) handlePacket(packetBuffer *buf.Buffer) {
	h.access.Lock()
	h.inbound = append(h.inbound, append([]byte(nil), packetBuffer.Bytes()...))
	h.access.Unlock()
	packetBuffer.Release()
}

func (h *e2eClientHandler) handlePacketTooBig(packetBuffer *buf.Buffer, mtu int) {
	packetBuffer.Release()
}

func (h *e2eClientHandler) assignedAddress() (netip.Addr, bool) {
	h.access.Lock()
	defer h.access.Unlock()
	if len(h.assigned) == 0 {
		return netip.Addr{}, false
	}
	return h.assigned[0], true
}

// startE2EMASQUETunnel starts the production server side and returns the tunnel address together
// with the server handler that receives the client's packets.
func startE2EMASQUETunnel(t *testing.T) (address string, serverHandler *e2eServerHandler) {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)

	logger := log.NewNOPFactory().NewLogger("owned-e2e-server")
	serverHandler = &e2eServerHandler{}
	masqueServer, err := NewServer(ServerOptions{
		Context:         context.Background(),
		Logger:          logger,
		Path:            "/",
		Address:         []netip.Prefix{netip.MustParsePrefix("10.1.0.1/24")},
		AdvertiseRoutes: []netip.Prefix{netip.MustParsePrefix("192.168.77.0/24")},
		Handler:         serverHandler,
	})
	require.NoError(t, err)

	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	http3Server := &http3.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			masqueServer.NewTunnelRequest(request.Context(), &e2eTunnelRequest{request: request, writer: writer})
		}),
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
	go func() { _ = http3Server.Serve(packetConn) }()
	t.Cleanup(func() {
		_ = http3Server.Close()
		_ = packetConn.Close()
	})
	return packetConn.LocalAddr().String(), serverHandler
}

// openE2EClientSession opens the production client tunnel and wraps the returned stream in the
// production session, running the capsule and datagram loops.
func openE2EClientSession(t *testing.T, address string) (*session, *e2eClientHandler) {
	t.Helper()
	logger := log.NewNOPFactory().NewLogger("owned-e2e-client")
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), logger, e2eUDPDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	t.Cleanup(func() { _ = httpClient.Close() })

	tunnel, tunnelTransport, err := httpClient.OpenTunnelWithInfo(t.Context(), "connect-ip", "/")
	require.NoError(t, err)
	require.Equal(t, transportHTTP.TunnelTransportHTTP3, tunnelTransport,
		"the fixture must exercise the real QUIC transport, not a fallback")
	stream, isStream := tunnel.(transportHTTP.DatagramStream)
	require.True(t, isStream, "the tunnel must expose HTTP Datagrams")
	require.True(t, stream.DatagramsEnabled(), "HTTP Datagrams must be negotiated")
	require.NotNil(t, transportHTTP.AsOwnedDatagramSender(stream),
		"the owned path must be the one under test; a stream without it would exercise the copying path")
	require.NotNil(t, transportHTTP.AsBatchOwnedDatagramSender(stream),
		"the batch owned path is part of the same capability and is exercised below")

	handler := &e2eClientHandler{}
	sessionContext, cancelSession := context.WithCancel(context.Background())
	t.Cleanup(cancelSession)
	current := newSession(sessionContext, stream, handler, func() int { return PacketHeadroom })
	go func() { _ = current.run() }()
	return current, handler
}

// TestOwnedDatagramsReachThePeerThroughARealMASQUESession is the acceptance test B3-2 left open.
func TestOwnedDatagramsReachThePeerThroughARealMASQUESession(t *testing.T) {
	address, serverHandler := startE2EMASQUETunnel(t)
	current, clientHandler := openE2EClientSession(t, address)

	var assigned netip.Addr
	require.Eventually(t, func() bool {
		var loaded bool
		assigned, loaded = clientHandler.assignedAddress()
		return loaded
	}, 5*time.Second, 10*time.Millisecond, "the server never assigned the client an address")
	require.True(t, assigned.Is4())

	packet := buildBenchIPv4Packet(512, 17, assigned, netip.MustParseAddr("192.168.77.10"))

	// The single-packet path: writePackets -> SendDatagramOwned -> real quic-go.
	//
	// The buffers are NOT inspected after the call. A successful owned send TRANSFERS ownership to
	// the transport, which serializes and releases the buffer on its own goroutine; reading the
	// buffer here would be exactly the double-ownership bug the path exists to avoid, and -race
	// reports it (it did, before this comment was written). The exactly-once release is pinned at
	// the transport boundary by the recorder in owned_datagram_ownership_test.go; this test's job is
	// that the bytes cross a real connection.
	single := newBenchPacketBuffers(1, packet)
	require.NoError(t, current.writePackets(single))

	require.Eventually(t, func() bool {
		return len(serverHandler.delivered()) == 1
	}, 5*time.Second, 10*time.Millisecond,
		"the owned DATAGRAM never reached the peer's MASQUE session")
	require.Equal(t, packet, serverHandler.delivered()[0],
		"the peer must receive the exact IP packet: the context ID is framing, not payload")

	// The batch path: two buffers go through writeBatchOwned and the real batch owned sender. Same
	// rule: ownership moved for the whole chunk, so the caller must not touch them afterwards.
	batch := newBenchPacketBuffers(2, packet)
	require.NoError(t, current.writePackets(batch))
	require.Eventually(t, func() bool {
		return len(serverHandler.delivered()) == 3
	}, 5*time.Second, 10*time.Millisecond,
		"the batch owned DATAGRAMs never reached the peer")
	delivered := serverHandler.delivered()
	require.Equal(t, packet, delivered[1])
	require.Equal(t, packet, delivered[2])
}
