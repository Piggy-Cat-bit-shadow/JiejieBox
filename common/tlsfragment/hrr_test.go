package tf_test

// Regression coverage for upstream b954b3563 ("Fix TLS fragmentation after
// HelloRetryRequest").
//
// The defect is about the SECOND ClientHello. A TLS 1.3 server that answers the
// first one with a HelloRetryRequest makes the client send a dummy
// ChangeCipherSpec record and then a new ClientHello. The pre-fix wrapper had
// already marked the flight as written, so the second ClientHello went out in one
// packet with the ServerName intact - and the 6-byte dummy record in front of it
// would have defeated the indexer as well.
//
// The first test drives that exchange through crypto/tls so the message that is
// asserted on is a real HelloRetryRequest flight rather than a fixture. The
// remaining tests drive the exact byte shapes that only occur behind a real peer
// or that the real peer does not produce (a coalesced dummy record, trailing
// records in the same write).

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	tf "github.com/sagernet/sing-box/common/tlsfragment"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// discardConn is a net.Conn whose write side accepts everything and whose read
// side is closed. It is the sink for the synthetic write tests, which only look at
// what the wrapper handed down.
type discardConn struct{}

func (discardConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (discardConn) Write(p []byte) (int, error)      { return len(p), nil }
func (discardConn) Close() error                     { return nil }
func (discardConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (discardConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (discardConn) SetDeadline(time.Time) error      { return nil }
func (discardConn) SetReadDeadline(time.Time) error  { return nil }
func (discardConn) SetWriteDeadline(time.Time) error { return nil }

// captureConn records the writes of a handshake and then fails the read side, so
// a crypto/tls client produces exactly its first flight and stops.
type captureConn struct {
	discardConn
	mu     sync.Mutex
	writes [][]byte
}

func (c *captureConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.writes = append(c.writes, append([]byte(nil), p...))
	c.mu.Unlock()
	return len(p), nil
}

func (c *captureConn) recorded() [][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([][]byte, len(c.writes))
	copy(out, c.writes)
	return out
}

// captureClientHello runs a TLS 1.3 client far enough to emit its first
// ClientHello and returns those bytes.
func captureClientHello(t *testing.T) []byte {
	t.Helper()
	_, clientConfig := localTLSConfig(t)
	capture := &captureConn{}
	client := tls.Client(capture, clientConfig)
	// The handshake cannot finish: nothing reads the capture's read side. It does
	// write the first ClientHello before it blocks, and that is all this helper is
	// for. The error is therefore expected, not a failure.
	_ = client.Handshake()
	client.Close()
	writes := capture.recorded()
	require.NotEmpty(t, writes, "the client must have written its ClientHello")
	return writes[0]
}

// tls13Configs returns a client/server pair that forces a HelloRetryRequest: the
// client offers only an X25519 key share and the server only accepts P-256, so
// the server must ask for another key share before it can continue.
func tls13Configs(t *testing.T) (server *tls.Config, client *tls.Config) {
	t.Helper()
	serverConfig, clientConfig := localTLSConfig(t)
	serverConfig = serverConfig.Clone()
	serverConfig.MinVersion = tls.VersionTLS13
	serverConfig.MaxVersion = tls.VersionTLS13
	serverConfig.CurvePreferences = []tls.CurveID{tls.CurveP256}
	clientConfig = clientConfig.Clone()
	clientConfig.MinVersion = tls.VersionTLS13
	clientConfig.MaxVersion = tls.VersionTLS13
	// The client offers a key share for its first preference (X25519) and lists
	// P-256 as supported, so the server can ask for the P-256 key share it wants
	// without the handshake failing for lack of a common group.
	clientConfig.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256}
	return serverConfig, clientConfig
}

// TestTLSFragmentAfterHelloRetryRequest performs a real HelloRetryRequest
// handshake through the wrapper and asserts that the SECOND ClientHello is
// fragmented too, with the dummy ChangeCipherSpec carried through byte for byte.
func TestTLSFragmentAfterHelloRetryRequest(t *testing.T) {
	t.Parallel()
	serverConfig, clientConfig := tls13Configs(t)

	// A real loopback socket, not net.Pipe: an HRR makes BOTH peers write a dummy
	// ChangeCipherSpec before either of them reads again, and an unbuffered pipe
	// deadlocks on exactly that (the client's CCS write cannot complete until the
	// server reads, and the server is blocked writing its own).
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	serverDone := make(chan error, 1)
	go func() {
		raw, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverDone <- acceptErr
			return
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(30 * time.Second))
		serverDone <- tls.Server(raw, serverConfig).Handshake()
	}()

	rawConn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	defer rawConn.Close()
	require.NoError(t, rawConn.SetDeadline(time.Now().Add(30*time.Second)))
	recorder := &recordingConn{Conn: rawConn}

	fragmentConn, err := tf.NewConn(recorder, context.Background(), C.TLSFragmentSegment, 10*time.Millisecond)
	require.NoError(t, err)
	client := tls.Client(fragmentConn, clientConfig)
	require.NoError(t, client.Handshake())
	require.NoError(t, <-serverDone, "the local TLS server must accept the fragmented flight")
	require.True(t, fragmentConn.WriterReplaceable(), "after both ClientHellos the writer is replaceable")

	writes := recorder.recorded()
	// "www.cloudflare.com" under a known public suffix leaves one label to split,
	// and packet mode writes one fragment per cut: two writes per ClientHello.
	require.GreaterOrEqual(t, len(writes), 5,
		"expected the first flight, the dummy ChangeCipherSpec and the second flight, got %d writes", len(writes))

	firstFlight := writes[:2]
	firstWhole := bytes.Join(firstFlight, nil)
	firstName := tf.IndexTLSServerName(firstWhole)
	require.NotNil(t, firstName, "the first ClientHello must still parse")
	require.Equal(t, testServerName, firstName.ServerName)

	dummyCCS := []byte{0x14, 0x03, 0x03, 0x00, 0x01, 0x01}
	require.Equal(t, dummyCCS, writes[2],
		"the dummy ChangeCipherSpec must reach the wire unchanged and in its own write")

	secondFlight := writes[3:5]
	secondWhole := bytes.Join(secondFlight, nil)
	secondName := tf.IndexTLSServerName(secondWhole)
	require.NotNil(t, secondName, "the second ClientHello must be a well-formed handshake message")
	require.Equal(t, testServerName, secondName.ServerName)
	require.Equal(t, len(testServerName), secondName.Length)
	require.Equal(t, testServerName, string(secondWhole[secondName.Index:secondName.Index+secondName.Length]))
	require.Less(t, len(secondFlight[0]), secondName.Index+secondName.Length,
		"the ServerName must not fit inside the first piece of the second flight")
}

// TestTLSFragmentSecondClientHelloWithCoalescedDummyCCS covers the shape Go's
// crypto/tls does not produce but other stacks do: the dummy ChangeCipherSpec and
// the second ClientHello in one write.
func TestTLSFragmentSecondClientHelloWithCoalescedDummyCCS(t *testing.T) {
	t.Parallel()
	clientHello := captureClientHello(t)
	dummyCCS := []byte{0x14, 0x03, 0x03, 0x00, 0x01, 0x01}

	recorder := &recordingConn{Conn: discardConn{}}
	fragmentConn, err := tf.NewConn(recorder, context.Background(), C.TLSFragmentRecord, time.Millisecond)
	require.NoError(t, err)
	_, err = fragmentConn.Write(clientHello)
	require.NoError(t, err)
	require.False(t, fragmentConn.WriterReplaceable(), "the first flight is not the end of the handshake")

	_, err = fragmentConn.Write(append(append([]byte(nil), dummyCCS...), clientHello...))
	require.NoError(t, err)
	require.True(t, fragmentConn.WriterReplaceable())

	writes := recorder.recorded()
	require.Len(t, writes, 2, "record mode rewrites the whole flight in place: one write per flight")
	flight := writes[1]
	require.True(t, bytes.HasPrefix(flight, dummyCCS), "the dummy ChangeCipherSpec must lead the rewritten flight")

	// The bytes after the dummy record are the reframed ClientHello: more than one
	// record, each self-consistent, and together the original handshake body.
	offset := len(dummyCCS)
	var body []byte
	pieces := 0
	for offset < len(flight) {
		require.GreaterOrEqual(t, len(flight)-offset, recordHeaderLen)
		header := flight[offset : offset+recordHeaderLen]
		require.Equal(t, byte(handshakeContentType), header[0])
		payloadLen := int(binary.BigEndian.Uint16(header[3:5]))
		require.LessOrEqual(t, offset+recordHeaderLen+payloadLen, len(flight))
		body = append(body, flight[offset+recordHeaderLen:offset+recordHeaderLen+payloadLen]...)
		pieces++
		offset += recordHeaderLen + payloadLen
	}
	require.Greater(t, pieces, 1, "the second ClientHello must be split across records")
	require.Equal(t, clientHello[recordHeaderLen:], body,
		"the reframed records must reconstruct the ClientHello body byte for byte")
}

// TestTLSFragmentSecondClientHelloAfterStandaloneDummyCCS covers the shape Go
// actually emits: the dummy ChangeCipherSpec in a write of its own, then the
// second ClientHello.
func TestTLSFragmentSecondClientHelloAfterStandaloneDummyCCS(t *testing.T) {
	t.Parallel()
	clientHello := captureClientHello(t)
	dummyCCS := []byte{0x14, 0x03, 0x03, 0x00, 0x01, 0x01}

	recorder := &recordingConn{Conn: discardConn{}}
	fragmentConn, err := tf.NewConn(recorder, context.Background(), C.TLSFragmentRecord, time.Millisecond)
	require.NoError(t, err)
	_, err = fragmentConn.Write(clientHello)
	require.NoError(t, err)
	_, err = fragmentConn.Write(dummyCCS)
	require.NoError(t, err)
	require.False(t, fragmentConn.WriterReplaceable(), "a dummy ChangeCipherSpec does not end the handshake")
	_, err = fragmentConn.Write(clientHello)
	require.NoError(t, err)
	require.True(t, fragmentConn.WriterReplaceable())

	writes := recorder.recorded()
	require.Len(t, writes, 3)
	require.Equal(t, dummyCCS, writes[1], "a standalone dummy ChangeCipherSpec is passed through verbatim")
	flight := writes[2]
	require.NotEqual(t, byte(0x14), flight[0], "the rewritten flight starts with the ClientHello")
	pieces := 0
	for offset := 0; offset < len(flight); {
		require.GreaterOrEqual(t, len(flight)-offset, recordHeaderLen)
		header := flight[offset : offset+recordHeaderLen]
		require.Equal(t, byte(handshakeContentType), header[0])
		payloadLen := int(binary.BigEndian.Uint16(header[3:5]))
		require.LessOrEqual(t, offset+recordHeaderLen+payloadLen, len(flight))
		pieces++
		offset += recordHeaderLen + payloadLen
	}
	require.Greater(t, pieces, 1, "the second ClientHello must be split across records")
}

// TestIndexTLSServerNameIgnoresTrailingRecords pins the indexer half of the fix:
// a write may carry records after the ClientHello, and the SNI must still be
// found instead of the handshake-length check rejecting the tail.
func TestIndexTLSServerNameIgnoresTrailingRecords(t *testing.T) {
	t.Parallel()
	clientHello := captureClientHello(t)
	trailing := []byte{0x17, 0x03, 0x03, 0x00, 0x04, 0xde, 0xad, 0xbe, 0xef}
	serverName := tf.IndexTLSServerName(append(append([]byte(nil), clientHello...), trailing...))
	require.NotNil(t, serverName)
	require.Equal(t, testServerName, serverName.ServerName)
}
