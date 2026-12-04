package encryption

// The encryption layer must not turn a half-close into a full close.
//
// # Why CloseWrite and not WriterReplaceable
//
// CommonConn.Write seals every record and XorConn.Write masks five header bytes. Declaring
// WriterReplaceable would tell sing's UnwrapWriter that it may hand the INNER writer straight to the
// copy engine - the transform would be bypassed and plaintext would reach the transport. What the
// route actually needs is narrower: it calls N.UnwrapWriter(destination).(N.WriteCloser) and, when
// that succeeds, closes only the write direction. Without these methods the unwrap stops at the
// encryption layer, the assertion fails, and route/conn.go falls back to destination.Close(), which
// kills the reverse read too.
//
// # What this test drives
//
// A real loopback socket, a recording writer on each side, and the same unwrap chain the route uses
// (a replaceable top wrapper is the stand-in for the VLESS protocol conn, which unwraps to the
// encryption layer after its request is written). It proves, in one flow: the payload reached the
// peer decrypted, the wire was ciphertext, CloseWrite closed only the write half, and the reverse
// direction still carried a decrypted response.

import (
	"bytes"
	"crypto/rand"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// replaceableTop mirrors the VLESS protocol conn's contract: after its request is written it is
// transparent, so the shared core descends to the conn beneath it. The encryption layer must stop
// that descent without losing the half-close capability.
type replaceableTop struct {
	net.Conn
}

func (c replaceableTop) WriterReplaceable() bool { return true }
func (c replaceableTop) Upstream() any           { return c.Conn }

// recordingConn records every byte written through it and forwards CloseWrite to the socket.
type recordingConn struct {
	net.Conn
	access sync.Mutex
	wire   bytes.Buffer
}

func (c *recordingConn) Write(p []byte) (int, error) {
	c.access.Lock()
	c.wire.Write(p)
	c.access.Unlock()
	return c.Conn.Write(p)
}

func (c *recordingConn) CloseWrite() error {
	if closer, isCloser := c.Conn.(interface{ CloseWrite() error }); isCloser {
		return closer.CloseWrite()
	}
	return nil
}

func (c *recordingConn) recorded() []byte {
	c.access.Lock()
	defer c.access.Unlock()
	return append([]byte(nil), c.wire.Bytes()...)
}

// halfCloseTLSKeys configures the two sides the way the existing conn tests do: a shared united key
// and an already-derived peer AEAD (no 0-RTT record to read).
func halfCloseTLSKeys(t *testing.T) ([]byte, []byte) {
	t.Helper()
	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return key, []byte("0123456789abcdef")
}

func TestCommonConnCloseWriteKeepsTheReverseDirectionReadable(t *testing.T) {
	key, iv := halfCloseTLSKeys(t)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	rawClient, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = rawClient.Close() })
	var rawServer net.Conn
	select {
	case rawServer = <-accepted:
		t.Cleanup(func() { _ = rawServer.Close() })
	case <-time.After(5 * time.Second):
		t.Fatal("the loopback peer did not accept the connection")
	}
	require.NoError(t, rawClient.SetDeadline(time.Now().Add(15*time.Second)))
	require.NoError(t, rawServer.SetDeadline(time.Now().Add(15*time.Second)))

	clientWire := &recordingConn{Conn: rawClient}
	serverWire := &recordingConn{Conn: rawServer}

	client := NewCommonConn(clientWire, false)
	client.UnitedKey = key
	client.AEAD = NewAEAD(iv, key, false)
	client.PeerAEAD = NewAEAD(iv, key, false)

	server := NewCommonConn(serverWire, false)
	server.UnitedKey = key
	server.PeerAEAD = NewAEAD(iv, key, false)
	server.AEAD = NewAEAD(iv, key, false)

	request := []byte("GET /secret HTTP/1.1\r\nHost: example.com\r\n\r\n")
	written, err := client.Write(request)
	require.NoError(t, err)
	require.Equal(t, len(request), written)

	received := make([]byte, len(request))
	_, err = io.ReadFull(server, received)
	require.NoError(t, err)
	require.Equal(t, request, received, "the peer did not decrypt the request")

	wire := clientWire.recorded()
	require.NotEmpty(t, wire)
	require.Equal(t, []byte{23, 3, 3}, wire[:3], "the wire must carry TLSv1.3-shaped sealed records")
	require.False(t, bytes.Contains(wire, request),
		"the request appears in plaintext on the wire: the encryption layer was bypassed")

	// The exact decision route/conn.go makes after the upload copy finishes.
	writer, _ := N.UnwrapCountWriter(replaceableTop{Conn: client}, nil)
	duplex, isDuplex := N.UnwrapWriter(writer).(N.WriteCloser)
	require.True(t, isDuplex,
		"the encryption layer hides CloseWrite: route/conn.go falls back to a full close and the "+
			"response direction dies with it")

	require.NoError(t, duplex.CloseWrite())

	// The server sees END OF STREAM on its read side ...
	buffer := make([]byte, 1)
	_, err = server.Read(buffer)
	require.ErrorIs(t, err, io.EOF,
		"the peer did not observe the half-close on the request direction")

	// ... and can still answer on the reverse direction.
	response := []byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
	_, err = server.Write(response)
	require.NoError(t, err)
	require.False(t, bytes.Contains(serverWire.recorded(), response),
		"the response appears in plaintext on the wire: the encryption layer was bypassed")

	echo := make([]byte, len(response))
	_, err = io.ReadFull(client, echo)
	require.NoError(t, err,
		"the reverse direction was closed by the half-close: the response never arrived")
	require.Equal(t, response, echo)
}

// TestXorConnForwardsCloseWrite is the second layer of the same chain: when the appearance is
// xorpub/random, CommonConn wraps XorConn, so both must forward the half-close.
func TestXorConnForwardsCloseWrite(t *testing.T) {
	inner := &closeWriteRecorder{}
	xor := NewXorConn(inner, NewCTR(make([]byte, 32), make([]byte, 16)), nil, 0, 0)

	writer, _ := N.UnwrapCountWriter(xor, nil)
	duplex, isDuplex := N.UnwrapWriter(writer).(N.WriteCloser)
	require.True(t, isDuplex,
		"XorConn hides CloseWrite: a CommonConn wrapping it cannot forward the half-close")
	require.NoError(t, duplex.CloseWrite())
	require.EqualValues(t, 1, inner.closeWrites.Load())
}

// TestEncryptionLayerFallsBackToFullCloseWithoutTransportHalfClose pins the unsupported case: a
// transport that cannot express a half-close (the XHTTP stream is the concrete one) must be closed
// the way route/conn.go closed it before the capability existed, not left with an open write side
// that a request/response peer may wait on forever.
func TestEncryptionLayerFallsBackToFullCloseWithoutTransportHalfClose(t *testing.T) {
	inner := &fullCloseRecorder{}
	common := NewCommonConn(inner, false)

	writer, _ := N.UnwrapCountWriter(common, nil)
	duplex, isDuplex := N.UnwrapWriter(writer).(N.WriteCloser)
	require.True(t, isDuplex)
	require.NoError(t, duplex.CloseWrite())
	require.EqualValues(t, 1, inner.closes.Load(),
		"a transport without CloseWrite was not closed: its upload side stays open")
}

// closeWriteRecorder is a conn with no encryption and no socket that records a half-close.
type closeWriteRecorder struct {
	closeWrites atomic.Int32
}

func (c *closeWriteRecorder) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *closeWriteRecorder) Write(p []byte) (int, error)      { return len(p), nil }
func (c *closeWriteRecorder) Close() error                     { return nil }
func (c *closeWriteRecorder) LocalAddr() net.Addr              { return nil }
func (c *closeWriteRecorder) RemoteAddr() net.Addr             { return nil }
func (c *closeWriteRecorder) SetDeadline(time.Time) error      { return nil }
func (c *closeWriteRecorder) SetReadDeadline(time.Time) error  { return nil }
func (c *closeWriteRecorder) SetWriteDeadline(time.Time) error { return nil }
func (c *closeWriteRecorder) CloseWrite() error {
	c.closeWrites.Add(1)
	return nil
}

// fullCloseRecorder is a conn that offers no half-close and records the full close.
type fullCloseRecorder struct {
	closes atomic.Int32
}

func (c *fullCloseRecorder) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *fullCloseRecorder) Write(p []byte) (int, error)      { return len(p), nil }
func (c *fullCloseRecorder) LocalAddr() net.Addr              { return nil }
func (c *fullCloseRecorder) RemoteAddr() net.Addr             { return nil }
func (c *fullCloseRecorder) SetDeadline(time.Time) error      { return nil }
func (c *fullCloseRecorder) SetReadDeadline(time.Time) error  { return nil }
func (c *fullCloseRecorder) SetWriteDeadline(time.Time) error { return nil }
func (c *fullCloseRecorder) Close() error {
	c.closes.Add(1)
	return nil
}
