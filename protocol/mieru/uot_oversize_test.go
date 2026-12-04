package mieru

import (
	"bytes"
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// An oversized UoT frame is a DROPPED DATAGRAM, not a broken association.
//
// # The defect this pins
//
// Mieru's UDP-over-stream codec consumes a frame in full even when its payload does
// not fit the caller's buffer: it drains the payload, validates the suffix, and then
// returns `io.ErrShortBuffer` (`uot.go`, the `payloadLength > len(p)` branch). The
// framing state is therefore still synchronized - the NEXT frame decodes correctly -
// but `io.ErrShortBuffer` is not something the framework's packet loops recognise.
// `common/bufio.CopyPacketConn` only skips a read error when
// `N.IsPacketTooBig(err)` is true; anything else ends the loop, so ONE oversized
// datagram tore down the whole UDP association (HP2-C07; `PC:249`, `PD:347`).
//
// UDP semantics say the opposite: a datagram that does not fit is dropped and the
// association continues.

const (
	oversizePayloadLength = 20 << 10 // larger than the 16 KiB (8 KiB low-memory) packet buffer
	smallPacketBufferSize = 8 << 10  // deliberately smaller than the oversized payload
)

func oversizeDestination() M.Socksaddr {
	return M.SocksaddrFrom(netip.MustParseAddr("198.51.100.7"), 443)
}

// connWithReadPacket is the N.PacketConn read half both association types implement.
type connWithReadPacket interface {
	ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error)
}

// writeOversizeThenSmall writes the frame sequence both tests read: one datagram
// larger than the caller's buffer, then one that fits.
func writeOversizeThenSmall(t *testing.T, conn net.Conn) {
	t.Helper()
	go func() {
		_ = writeUOTFrame(conn, bytes.Repeat([]byte("x"), oversizePayloadLength), oversizeDestination())
		_ = writeUOTFrame(conn, []byte("still-alive"), oversizeDestination())
		_ = conn.Close()
	}()
}

// TestAnOversizedUoTFrameIsAClassifiedDrop is the assertion the packet loop makes.
//
// The first read reports the drop with a classification the framework already
// understands, and the second read returns the next datagram through the same
// connection: the association survived.
func TestAnOversizedUoTFrameIsAClassifiedDrop(t *testing.T) {
	for _, testCase := range []struct {
		name string
		conn func(net.Conn) connWithReadPacket
	}{
		{name: "client association", conn: func(conn net.Conn) connWithReadPacket { return newUOTPacketConn(conn) }},
		{name: "server association", conn: func(conn net.Conn) connWithReadPacket { return newInboundPacketConn(conn) }},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			client, server := net.Pipe()
			t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
			writeOversizeThenSmall(t, client)
			association := testCase.conn(server)

			oversized := buf.NewSize(smallPacketBufferSize)
			_, err := association.ReadPacket(oversized)
			oversized.Release()
			require.Error(t, err, "the oversized datagram must not be delivered")
			require.True(t, N.IsPacketTooBig(err),
				"an oversized UoT frame must be classified as a datagram to DROP "+
					"(N.IsPacketTooBig); the packet loops end the whole association on any "+
					"other error, and the codec has already skipped this frame. Got: %v", err)

			next := buf.NewSize(64)
			destination, nextErr := association.ReadPacket(next)
			defer next.Release()
			require.NoError(t, nextErr,
				"the frame after an oversized one must still be readable: the codec "+
					"drained the oversized frame, so dropping it must not desynchronise the stream")
			require.Equal(t, []byte("still-alive"), next.Bytes())
			require.Equal(t, oversizeDestination(), destination)
		})
	}
}

// TestAnOversizedUoTFrameDoesNotBreakTheConnectedStreamView covers the same frame
// sequence through the net.Conn view Mieru uses for a connected UDP destination
// (`udpStreamConn`), where a read error is indistinguishable from end of stream.
// The object has one datagram per Read, so an unusable datagram is dropped and the
// next one is returned.
func TestAnOversizedUoTFrameDoesNotBreakTheConnectedStreamView(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	writeOversizeThenSmall(t, client)
	conn := newUDPStreamConn(server, oversizeDestination())

	readBuffer := make([]byte, 64)
	n, err := conn.Read(readBuffer)
	require.NoError(t, err,
		"one oversized datagram must not end the connected UDP stream")
	require.Equal(t, []byte("still-alive"), readBuffer[:n])
}
