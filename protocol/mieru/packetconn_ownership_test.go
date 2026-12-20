package mieru

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// packetWriterFactory keeps the ownership test on the same three Mieru
// N.PacketWriter implementations the route layer can reach.
type packetWriterFactory struct {
	name string
	new  func(net.Conn, M.Socksaddr) N.PacketWriter
}

var mieruPacketWriterFactories = []packetWriterFactory{
	{
		name: "inbound",
		new: func(conn net.Conn, _ M.Socksaddr) N.PacketWriter {
			return newInboundPacketConn(conn)
		},
	},
	{
		name: "uot",
		new: func(conn net.Conn, _ M.Socksaddr) N.PacketWriter {
			return newUOTPacketConn(conn)
		},
	},
	{
		name: "connected",
		new: func(conn net.Conn, source M.Socksaddr) N.PacketWriter {
			return newConnectedPacketConn(conn, source)
		},
	},
}

// scriptedPacketWriteConn makes the write contract observable without a real
// socket: maxWrite limits each Write, and after failAfter bytes the next
// Write reports writeErr (possibly after a partial frame).
type scriptedPacketWriteConn struct {
	data      bytes.Buffer
	maxWrite  int
	failAfter int
	writeErr  error
}

func newScriptedPacketWriteConn() *scriptedPacketWriteConn {
	return &scriptedPacketWriteConn{failAfter: -1}
}

func (c *scriptedPacketWriteConn) Write(p []byte) (int, error) {
	remaining := len(p)
	if c.maxWrite > 0 && remaining > c.maxWrite {
		remaining = c.maxWrite
	}
	if c.failAfter >= 0 {
		if c.data.Len() >= c.failAfter {
			return 0, c.writeErr
		}
		if c.data.Len()+remaining > c.failAfter {
			remaining = c.failAfter - c.data.Len()
		}
	}
	if remaining == 0 {
		return 0, nil
	}
	written, err := c.data.Write(p[:remaining])
	if err != nil {
		return written, err
	}
	if c.failAfter >= 0 && c.data.Len() == c.failAfter {
		return written, c.writeErr
	}
	return written, nil
}

func (c *scriptedPacketWriteConn) Read([]byte) (int, error) { return 0, io.EOF }
func (c *scriptedPacketWriteConn) Close() error             { return nil }
func (c *scriptedPacketWriteConn) LocalAddr() net.Addr {
	return M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 1)
}
func (c *scriptedPacketWriteConn) RemoteAddr() net.Addr {
	return M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 2)
}
func (c *scriptedPacketWriteConn) SetDeadline(time.Time) error      { return nil }
func (c *scriptedPacketWriteConn) SetReadDeadline(time.Time) error  { return nil }
func (c *scriptedPacketWriteConn) SetWriteDeadline(time.Time) error { return nil }

func newOwnedPacketBuffer(t *testing.T, payload []byte) *buf.Buffer {
	t.Helper()
	buffer := buf.NewSize(len(payload) + 64)
	_, err := buffer.Write(payload)
	require.NoError(t, err)
	require.Equal(t, len(payload), buffer.Len())
	return buffer
}

// N.PacketWriter.WritePacket consumes the *buf.Buffer on every return path:
// sing's writers release it with defer, the route copy loop never releases a
// successfully written buffer, and trafficsched/gate.go explicitly transfers
// ownership to its upstream "including on error". The Mieru packet writers
// only encoded the payload and left the managed buffer owned by nobody.
func TestPacketConnWritePacketReleasesOwnedBuffer(t *testing.T) {
	destination := M.SocksaddrFrom(netip.MustParseAddr("192.0.2.53"), 53)
	payload := []byte("mieru-owned-packet")
	sentinel := errors.New("scripted write failure")

	for _, factory := range mieruPacketWriterFactories {
		factory := factory
		t.Run(factory.name, func(t *testing.T) {
			t.Run("success", func(t *testing.T) {
				conn := newScriptedPacketWriteConn()
				buffer := newOwnedPacketBuffer(t, payload)
				require.NoError(t, factory.new(conn, destination).WritePacket(buffer, destination))
				require.Zero(t, buffer.Len(), "successful WritePacket must return the buffer to its pool")
				require.NotEmpty(t, conn.data.Bytes())
			})

			t.Run("partial_writes", func(t *testing.T) {
				fullConn := newScriptedPacketWriteConn()
				fullBuffer := newOwnedPacketBuffer(t, payload)
				require.NoError(t, factory.new(fullConn, destination).WritePacket(fullBuffer, destination))

				conn := newScriptedPacketWriteConn()
				conn.maxWrite = 1
				buffer := newOwnedPacketBuffer(t, payload)
				require.NoError(t, factory.new(conn, destination).WritePacket(buffer, destination))
				require.Equal(t, fullConn.data.Bytes(), conn.data.Bytes(), "partial writes must still complete the frame")
				require.Zero(t, buffer.Len(), "partial-write success must release the buffer")
			})

			t.Run("write_error", func(t *testing.T) {
				conn := newScriptedPacketWriteConn()
				conn.failAfter = 0
				conn.writeErr = sentinel
				buffer := newOwnedPacketBuffer(t, payload)
				require.ErrorIs(t, factory.new(conn, destination).WritePacket(buffer, destination), sentinel)
				require.Zero(t, buffer.Len(), "WritePacket must release the buffer on error")
			})

			t.Run("partial_write_error", func(t *testing.T) {
				conn := newScriptedPacketWriteConn()
				conn.failAfter = 1
				conn.writeErr = sentinel
				buffer := newOwnedPacketBuffer(t, payload)
				require.ErrorIs(t, factory.new(conn, destination).WritePacket(buffer, destination), sentinel)
				require.Equal(t, 1, conn.data.Len())
				require.Zero(t, buffer.Len(), "WritePacket must release the buffer after a partial-frame error")
			})

			t.Run("write_deadline", func(t *testing.T) {
				client, peer := net.Pipe()
				defer client.Close()
				defer peer.Close()
				require.NoError(t, client.SetWriteDeadline(time.Now().Add(20*time.Millisecond)))
				buffer := newOwnedPacketBuffer(t, payload)
				start := time.Now()
				err := factory.new(client, destination).WritePacket(buffer, destination)
				require.Error(t, err)
				require.Less(t, time.Since(start), time.Second)
				require.Zero(t, buffer.Len(), "a blocked write cancelled by its deadline must release the buffer")
			})
		})
	}
}

// onePacketSource is the plain N.PacketReader shape the route packet copy loop
// uses. It writes exactly one managed packet and retains the pointer so the
// test can observe whether the destination consumed it.
type onePacketSource struct {
	destination M.Socksaddr
	payload     []byte
	delivered   bool
	buffer      *buf.Buffer
}

func (s *onePacketSource) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	if s.delivered {
		return M.Socksaddr{}, io.EOF
	}
	s.delivered = true
	if _, err := buffer.Write(s.payload); err != nil {
		return M.Socksaddr{}, err
	}
	s.buffer = buffer
	return s.destination, nil
}

// exercise the real route copy entry point, not just a direct WritePacket call:
// CopyPacketWithCounters allocates the managed buffer, hands it to the writer
// and expects the writer to release it on success. Before the fix the buffer
// is still live with its payload after the copy returns.
func TestPacketCopyCallerExpectsMieruWriterToConsumeBuffer(t *testing.T) {
	destination := M.SocksaddrFrom(netip.MustParseAddr("192.0.2.53"), 53)
	payload := []byte("via-route-copy-loop")
	for _, factory := range mieruPacketWriterFactories {
		factory := factory
		t.Run(factory.name, func(t *testing.T) {
			conn := newScriptedPacketWriteConn()
			source := &onePacketSource{destination: destination, payload: payload}
			writer := factory.new(conn, destination)
			n, err := bufio.CopyPacketWithCounters(writer, source, source, nil, nil)
			require.ErrorIs(t, err, io.EOF)
			require.Equal(t, int64(len(payload)), n)
			require.NotNil(t, source.buffer)
			require.Zero(t, source.buffer.Len(), "the copy loop does not release a buffer accepted by WritePacket")
			require.NotEmpty(t, conn.data.Bytes())
		})
	}
}
