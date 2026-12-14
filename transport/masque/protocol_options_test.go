package masque

import (
	"bytes"
	"context"
	"io"
	"net/netip"
	"sync"
	"testing"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// omitTestStream records the capsule bytes the session writes to the stream.
type omitTestStream struct {
	access  sync.Mutex
	written []byte
}

func (s *omitTestStream) Read([]byte) (int, error) { return 0, io.EOF }

func (s *omitTestStream) Write(payload []byte) (int, error) {
	s.access.Lock()
	s.written = append(s.written, payload...)
	s.access.Unlock()
	return len(payload), nil
}

func (s *omitTestStream) Close() error { return nil }

func (s *omitTestStream) bytes() []byte {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]byte(nil), s.written...)
}

// omitTestOwnedStream is a datagram stream whose owned send is refused, so the capsule
// fallback runs after the transport attempted a native HTTP/3 datagram.
type omitTestOwnedStream struct {
	*omitTestStream
	datagramsEnabled bool
	access           sync.Mutex
	datagramAttempts [][]byte
}

func (s *omitTestOwnedStream) DatagramsEnabled() bool { return s.datagramsEnabled }

func (s *omitTestOwnedStream) SendDatagram(payload []byte) error {
	return transportHTTP.ErrDatagramUnsupported
}

func (s *omitTestOwnedStream) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s *omitTestOwnedStream) SendDatagramOwned(buffer *buf.Buffer) error {
	s.access.Lock()
	s.datagramAttempts = append(s.datagramAttempts, append([]byte(nil), buffer.Bytes()...))
	s.access.Unlock()
	return transportHTTP.ErrDatagramUnsupported
}

func (s *omitTestOwnedStream) attempts() [][]byte {
	s.access.Lock()
	defer s.access.Unlock()
	return append([][]byte(nil), s.datagramAttempts...)
}

func omitTestPacket() []byte {
	return buildBenchIPv4Packet(40, 17,
		netip.MustParseAddr("10.8.0.2"), netip.MustParseAddr("192.0.2.1"))
}

func omitTestPacketBuffer(packet []byte) *buf.Buffer {
	buffer := buf.NewSize(PacketHeadroom + len(packet))
	buffer.Resize(PacketHeadroom, 0)
	_, _ = buffer.Write(packet)
	return buffer
}

// TestWriteCapsuleOmitsContextID covers the capsule-only path (no HTTP Datagrams): with
// the option disabled the capsule payload is the raw IP packet, and with the default it
// still starts with Context ID 0. The option is tri-state in configuration, so both
// spellings must produce their exact wire bytes.
func TestWriteCapsuleOmitsContextID(t *testing.T) {
	t.Parallel()

	packet := omitTestPacket()
	for _, omit := range []bool{true, false} {
		name := "include"
		if omit {
			name = "omit"
		}
		t.Run(name, func(t *testing.T) {
			stream := &omitTestStream{}
			current := benchSession(nil, stream, &benchHandler{})
			current.session.omitCapsuleContextID = omit
			require.NoError(t, current.writePackets([]*buf.Buffer{omitTestPacketBuffer(packet)}))

			expected := []byte{0, byte(1 + len(packet)), 0}
			if omit {
				expected = []byte{0, byte(len(packet))}
			}
			expected = append(expected, packet...)
			require.Equal(t, expected, stream.bytes())
		})
	}
}

// TestWriteDatagramFallbackOmitsContextID covers the path that matters for a server
// without HTTP Datagrams: the session first attempts a native datagram (which always
// carries Context ID 0), then falls back to a DATAGRAM capsule, whose payload omits that
// Context ID when requested. The ownership path is exercised too, since that is where a
// retained prefix would shift the IP header by one byte.
func TestWriteDatagramFallbackOmitsContextID(t *testing.T) {
	t.Parallel()

	packet := omitTestPacket()

	t.Run("copying", func(t *testing.T) {
		stream := &omitTestStream{}
		sink := &benchDatagramSink{unsupported: true}
		current := benchSession(sink, stream, &benchHandler{})
		current.session.omitCapsuleContextID = true
		require.NoError(t, current.writePackets([]*buf.Buffer{omitTestPacketBuffer(packet)}))

		expected := append([]byte{0, byte(len(packet))}, packet...)
		require.Equal(t, expected, stream.bytes())
	})

	t.Run("owned", func(t *testing.T) {
		stream := &omitTestOwnedStream{
			omitTestStream:   &omitTestStream{},
			datagramsEnabled: true,
		}
		handler := &recordingSessionHandler{}
		current := newSession(context.Background(), stream, handler,
			func() int { return PacketHeadroom })
		current.omitCapsuleContextID = true
		require.NoError(t, current.writePackets([]*buf.Buffer{omitTestPacketBuffer(packet)}))

		attempts := stream.attempts()
		require.Len(t, attempts, 1)
		require.Equal(t, append([]byte{0}, packet...), attempts[0],
			"native HTTP/3 datagrams must still carry the Context ID")
		expected := append([]byte{0, byte(len(packet))}, packet...)
		require.Equal(t, expected, stream.bytes(),
			"the capsule fallback must carry the raw packet with no Context ID")
	})
}

// TestReadCapsuleContextIDMode pins the read half symmetrically: a capsule with no
// Context ID is decoded as a raw packet when the option is set, and the default framing
// with Context ID 0 still decodes identically.
func TestReadCapsuleContextIDMode(t *testing.T) {
	t.Parallel()

	packet := omitTestPacket()
	for _, omit := range []bool{true, false} {
		name := "include"
		if omit {
			name = "omit"
		}
		t.Run(name, func(t *testing.T) {
			body := packet
			if !omit {
				body = append([]byte{0}, packet...)
			}
			wire := append([]byte{0, byte(len(body))}, body...)
			handler := &recordingSessionHandler{}
			current := newTestSession(t, bytes.NewReader(wire), handler, false)
			current.omitCapsuleContextID = omit
			runFiniteSession(t, current)

			require.Len(t, handler.packets, 1)
			require.Equal(t, packet, handler.packets[0].Bytes())
		})
	}
}

type omitTestConfigurationHandler struct {
	access         sync.Mutex
	configurations []Configuration
}

func (h *omitTestConfigurationHandler) UpdateConfiguration(configuration Configuration) error {
	h.access.Lock()
	h.configurations = append(h.configurations, configuration)
	h.access.Unlock()
	return nil
}

func (h *omitTestConfigurationHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *omitTestConfigurationHandler) FrontHeadroom() int { return PacketHeadroom }

func (h *omitTestConfigurationHandler) received() []Configuration {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]Configuration(nil), h.configurations...)
}

// TestStaticAddressesBecomeTheSessionConfiguration pins how the static address option
// reaches the handler that feeds the client endpoint's localAddresses/state: the session
// publishes the configured prefixes as ready without waiting for an ADDRESS_ASSIGN, and
// a server assignment later must not overwrite them.
func TestStaticAddressesBecomeTheSessionConfiguration(t *testing.T) {
	t.Parallel()

	handler := &omitTestConfigurationHandler{}
	client := &Client{
		ctx:          context.Background(),
		logger:       logger.NOP(),
		handler:      handler,
		stateUpdated: make(chan struct{}),
	}
	staticAddresses := []netip.Prefix{
		netip.MustParsePrefix("10.8.0.2/32"),
		netip.MustParsePrefix("2001:db8::2/128"),
	}
	client.staticAddresses = staticAddresses

	current := &clientSession{client: client}
	current.publishStateLocked()
	require.NoError(t, current.setAddresses(staticAddresses))

	state := current.loadState()
	require.True(t, state.ready)
	require.Equal(t, staticAddresses, state.configuration.Address)
	received := handler.received()
	require.Len(t, received, 1)
	require.Equal(t, staticAddresses, received[0].Address)

	require.NoError(t, current.handleAddressAssign([]AssignedAddress{
		{RequestID: 1, Prefix: netip.MustParsePrefix("10.8.0.99/32")},
	}))
	require.Equal(t, staticAddresses, current.loadState().configuration.Address,
		"a server ADDRESS_ASSIGN must be ignored while static addresses are configured")
	require.Len(t, handler.received(), 1)
}

// TestNewClientProtocolOptionsWiring checks the transport-level client consumes the new
// options: defaults resolve, validation refuses bad tokens/modes, and the fields that
// change session framing are carried into the client.
func TestNewClientProtocolOptionsWiring(t *testing.T) {
	t.Parallel()

	staticAddresses := []netip.Prefix{netip.MustParsePrefix("10.8.0.2/32")}
	client, err := NewClient(ClientOptions{
		Context:              context.Background(),
		Logger:               logger.NOP(),
		Protocol:             "example-ip",
		Path:                 "/vpn",
		HTTP2ConnectMode:     "plain",
		OmitCapsuleContextID: true,
		Address:              staticAddresses,
		Handler:              &benchHandler{},
	})
	require.NoError(t, err)
	require.NotNil(t, client.request)
	require.True(t, client.omitCapsuleContextID)
	require.Equal(t, staticAddresses, client.staticAddresses)

	_, err = NewClient(ClientOptions{
		Context:  context.Background(),
		Protocol: "invalid protocol",
		Path:     "/",
		Handler:  &benchHandler{},
	})
	require.ErrorContains(t, err, "invalid tunnel protocol")

	_, err = NewClient(ClientOptions{
		Context:          context.Background(),
		HTTP2ConnectMode: "unknown",
		Path:             "/",
		Handler:          &benchHandler{},
	})
	require.ErrorContains(t, err, "unknown HTTP/2 CONNECT mode")
}
