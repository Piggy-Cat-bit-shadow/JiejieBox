//go:build with_quic

package naive

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type h3ConnFakeStream struct {
	access       sync.Mutex
	reads        []byte
	writes       int
	closeCalls   int
	cancelReads  []quic.StreamErrorCode
	cancelWrites []quic.StreamErrorCode
	deadlines    int
}

func (s *h3ConnFakeStream) Read(p []byte) (int, error) {
	s.access.Lock()
	defer s.access.Unlock()
	if len(s.reads) == 0 {
		return 0, io.EOF
	}
	n := copy(p, s.reads)
	s.reads = s.reads[n:]
	return n, nil
}

func (s *h3ConnFakeStream) Write(p []byte) (int, error) {
	s.access.Lock()
	defer s.access.Unlock()
	s.writes++
	return len(p), nil
}

func (s *h3ConnFakeStream) Close() error {
	s.access.Lock()
	defer s.access.Unlock()
	s.closeCalls++
	return nil
}

func (s *h3ConnFakeStream) CancelRead(code quic.StreamErrorCode) {
	s.access.Lock()
	defer s.access.Unlock()
	s.cancelReads = append(s.cancelReads, code)
}

func (s *h3ConnFakeStream) CancelWrite(code quic.StreamErrorCode) {
	s.access.Lock()
	defer s.access.Unlock()
	s.cancelWrites = append(s.cancelWrites, code)
}

func (s *h3ConnFakeStream) SetWriteDeadline(time.Time) error {
	s.access.Lock()
	defer s.access.Unlock()
	s.deadlines++
	return nil
}

func TestNaiveH3ConnCloseWriteKeepsReadOpenAndDoesNotCancel(t *testing.T) {
	stream := &h3ConnFakeStream{reads: []byte("upload-after-fin")}
	conn := &naiveH3Conn{stream: stream, paddingConn: paddingConn{enabled: false}}
	_, err := conn.Write([]byte("download"))
	require.NoError(t, err)
	require.NoError(t, conn.CloseWrite())
	require.Equal(t, 1, stream.closeCalls, "CloseWrite must send the HTTP/3 stream FIN")
	require.Empty(t, stream.cancelReads, "a half-close must not cancel the request read direction")
	require.Empty(t, stream.cancelWrites, "a clean FIN must not become RESET_STREAM")

	got, err := io.ReadAll(conn)
	require.NoError(t, err)
	require.Equal(t, "upload-after-fin", string(got), "upload must remain readable after response FIN")
	_, err = conn.Write([]byte("too-late"))
	require.ErrorIs(t, err, net.ErrClosed)
	require.Equal(t, 1, stream.writes, "a write after FIN must not reach the stream")

	require.NoError(t, conn.Close())
	require.Len(t, stream.cancelReads, 1, "terminal Close cancels a still-open read half")
	require.Empty(t, stream.cancelWrites, "terminal Close after a clean FIN must not reset the write half")
}

func TestNaiveH3ConnTerminalCloseCancelsBothDirectionsOnce(t *testing.T) {
	stream := &h3ConnFakeStream{}
	conn := &naiveH3Conn{stream: stream, paddingConn: paddingConn{enabled: false}}
	require.NoError(t, conn.Close())
	require.NoError(t, conn.Close())
	require.Equal(t, 1, stream.deadlines, "Close arms a write deadline to release a blocked writer")
	require.Len(t, stream.cancelReads, 1)
	require.Len(t, stream.cancelWrites, 1)
	require.Equal(t, quic.StreamErrorCode(0x10c), stream.cancelWrites[0], "terminal reset uses H3_REQUEST_CANCELLED")
	_, err := conn.Write([]byte("closed"))
	require.ErrorIs(t, err, net.ErrClosed)
	require.Zero(t, stream.writes)
}

func TestNaiveH3ConnExposesCloseWriteThroughRouteUnwrap(t *testing.T) {
	stream := &h3ConnFakeStream{}
	conn := &naiveH3Conn{stream: stream, paddingConn: paddingConn{enabled: false}}
	require.False(t, conn.WriterReplaceable(),
		"unwrapping to the raw http3.Stream would lose the CloseWrite capability")
	unwrapped := N.UnwrapWriter(conn)
	require.Same(t, conn, unwrapped)
	_, isWriteCloser := unwrapped.(N.WriteCloser)
	require.True(t, isWriteCloser, "route/conn.go's half-close branch requires N.WriteCloser")
}
