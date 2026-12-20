//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

type auditR26LoopbackHandler struct {
	access sync.Mutex
	config int
	packet chan []byte
}

func (h *auditR26LoopbackHandler) UpdateConfiguration(Configuration) error {
	h.access.Lock()
	h.config++
	h.access.Unlock()
	return nil
}

func (h *auditR26LoopbackHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	for _, packet := range packetBuffers {
		copyPacket := append([]byte(nil), packet.Bytes()...)
		h.packet <- copyPacket
	}
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *auditR26LoopbackHandler) FrontHeadroom() int { return PacketHeadroom }

func auditR26ConfigurationCount(h *auditR26LoopbackHandler) int {
	h.access.Lock()
	defer h.access.Unlock()
	return h.config
}

func auditR26LoopbackClient(t *testing.T, peerAddress string, handler ClientHandler) *Client {
	t.Helper()
	host, portText, err := net.SplitHostPort(peerAddress)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	logger := log.NewNOPFactory().NewLogger("audit-r26-masque")
	httpClient, err := transportHTTP.NewClientWithTLS(
		t.Context(),
		logger,
		e2eUDPDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3},
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = httpClient.Close() })
	client, err := NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger,
		HTTPClient: httpClient,
		Path:       "/",
		Handler:    handler,
	})
	require.NoError(t, err)
	client.Start()
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func auditR26Packet(id byte) []byte {
	return buildOwnershipIPv4Packet(
		netip.AddrFrom4([4]byte{198, 51, 100, id}),
		netip.MustParseAddr("10.77.0.2"),
		17,
		64,
	)
}

func auditR26DatagramCapsule(payload []byte) []byte {
	// Only small payloads are used here; a one-byte length is their canonical
	// RFC 9297 encoding and makes the test's boundary bytes easy to inspect.
	return append([]byte{transportHTTP.CapsuleTypeDatagram, byte(len(payload))}, payload...)
}

func auditR26WriteStream(stream transportHTTP.DatagramStream, payload []byte) error {
	_, err := stream.Write(payload)
	return err
}

func TestAuditR26ControlledHTTP3PeerContextAndCapsuleBoundaries(t *testing.T) {
	handler := &auditR26LoopbackHandler{packet: make(chan []byte, 32)}
	sendInbound := make(chan struct{})
	sendOutbound := make(chan struct{})
	outbound := make(chan []byte, 1)
	streamReady := make(chan transportHTTP.DatagramStream, 1)

	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		stream, ok := transportHTTP.HTTP3StreamFunc(request.Context(), writer)
		if !ok {
			return
		}
		assignment := setupTestAddressCapsule("10.77.0.2")
		assignmentBytes := append([]byte(nil), assignment.Bytes()...)
		assignment.Release()
		if err := auditR26WriteStream(stream, assignmentBytes); err != nil {
			return
		}
		streamReady <- stream
		select {
		case <-sendInbound:
		case <-request.Context().Done():
			return
		}

		packet1, packet2, packet3, packet4 := auditR26Packet(1), auditR26Packet(2), auditR26Packet(3), auditR26Packet(4)
		unsupported := auditR26Packet(99)

		// Native HTTP Datagram (after Quarter Stream ID): Context ID 42 must be
		// silently dropped; a zero Context ID encoded in a non-minimal two-byte
		// varint is still Context ID zero and must be accepted; a truncated
		// Context ID and an empty Context-ID-only datagram are dropped.
		require.NoError(t, stream.SendDatagram(append([]byte{42}, unsupported...)))
		require.NoError(t, stream.SendDatagram(append([]byte{0x40, 0x00}, packet1...)))
		require.NoError(t, stream.SendDatagram([]byte{0x40}))
		require.NoError(t, stream.SendDatagram([]byte{0}))
		require.NoError(t, stream.SendDatagram(append([]byte{0}, packet2...)))

		// Capsule stream: an unknown capsule type is skipped, unknown Context ID
		// zero-capsule frames are dropped, and both minimal and non-minimal zero
		// Context IDs deliver their exact packet.
		require.NoError(t, auditR26WriteStream(stream, []byte{0x17, 0x03, 'x', 'y', 'z'}))
		require.NoError(t, auditR26WriteStream(stream,
			auditR26DatagramCapsule(append([]byte{42}, unsupported...))))
		require.NoError(t, auditR26WriteStream(stream,
			auditR26DatagramCapsule(append([]byte{0x40, 0x00}, packet3...))))
		require.NoError(t, auditR26WriteStream(stream,
			auditR26DatagramCapsule(append([]byte{0}, packet4...))))

		select {
		case <-sendOutbound:
		case <-request.Context().Done():
			return
		}
		readCtx, cancel := context.WithTimeout(request.Context(), 5*time.Second)
		defer cancel()
		echo, err := stream.ReceiveDatagram(readCtx)
		if err == nil {
			outbound <- append([]byte(nil), echo...)
		}
		<-request.Context().Done()
	})

	client := auditR26LoopbackClient(t, peer.address, handler)
	stream := <-streamReady
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.GreaterOrEqual(t, auditR26ConfigurationCount(handler), 1)
	close(sendInbound)

	expected := [][]byte{auditR26Packet(1), auditR26Packet(2), auditR26Packet(3), auditR26Packet(4)}
	seen := make(map[string]bool)
	timeout := time.After(5 * time.Second)
	for len(seen) < len(expected) {
		select {
		case packet := <-handler.packet:
			seen[string(packet)] = true
		case <-timeout:
			t.Fatalf("timed out waiting for four accepted packets; received %d", len(seen))
		}
	}
	for _, packet := range expected {
		require.True(t, seen[string(packet)], "a Context ID zero packet was not delivered byte-for-byte")
	}
	select {
	case extra := <-handler.packet:
		t.Fatalf("an unsupported Context ID or malformed Context-ID-only datagram reached the handler: %x", extra)
	case <-time.After(100 * time.Millisecond):
	}

	outboundPacket := auditR26Packet(7)
	packetBuffer := buf.NewSize(PacketHeadroom + len(outboundPacket))
	packetBuffer.Resize(PacketHeadroom, 0)
	_, err := packetBuffer.Write(outboundPacket)
	require.NoError(t, err)
	close(sendOutbound)
	require.NoError(t, setupTestCurrent(client).writePackets([]*buf.Buffer{packetBuffer}))

	select {
	case received := <-outbound:
		require.Equal(t, append([]byte{0}, outboundPacket...), received,
			"the outbound native HTTP/3 datagram must carry exactly one Context ID zero and the unmodified IP packet")
	case <-time.After(5 * time.Second):
		t.Fatal("the controlled peer received no outbound HTTP/3 datagram")
	}
	_ = stream
}
