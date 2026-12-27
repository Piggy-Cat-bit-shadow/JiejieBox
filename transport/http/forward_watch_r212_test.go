package http

// R2-12 deterministic loopback probes for the plain HTTP/1.x forward watcher.

import (
	std_bufio "bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type r212Upstream struct {
	silent bool
	conns  chan net.Conn
	first  chan struct{}
	closed chan struct{}

	firstOnce sync.Once
	closeOnce sync.Once
}

func newR212Upstream(silent bool) *r212Upstream {
	return &r212Upstream{
		silent: silent,
		conns:  make(chan net.Conn, 4),
		first:  make(chan struct{}),
		closed: make(chan struct{}),
	}
}

func (h *r212Upstream) markFirst() {
	h.firstOnce.Do(func() { close(h.first) })
}

func (h *r212Upstream) markClosed() {
	h.closeOnce.Do(func() { close(h.closed) })
}

// NewConnectionEx stands for the routed connection: it reads requests from the
// server end of the pipe and either answers each with "ok" or stays silent.
// It reports closed when reading from that pipe fails (client gone, or the
// server side closed).
func (h *r212Upstream) NewConnectionEx(_ context.Context, conn net.Conn, _ M.Socksaddr, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	h.conns <- conn
	reader := std_bufio.NewReader(conn)
	requests := 0
	for {
		request, err := http.ReadRequest(reader)
		if err != nil {
			if requests > 0 {
				h.markClosed()
			}
			conn.Close()
			return
		}
		requests++
		if request.Body != nil {
			_, _ = io.Copy(io.Discard, request.Body)
			request.Body.Close()
		}
		h.markFirst()
		if !h.silent {
			_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
		}
	}
}

func (h *r212Upstream) NewPacketConnectionEx(context.Context, N.PacketConn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc) {
}

// r212NoDeadlineConn refuses read deadlines, as a pipe or part of a detour does.
type r212NoDeadlineConn struct{ net.Conn }

func (c r212NoDeadlineConn) SetReadDeadline(time.Time) error {
	return errors.New("no deadlines")
}

func startR212Proxy(t *testing.T, handler Handler, wrap func(net.Conn) net.Conn) net.Addr {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	server := NewServer(ServerOptions{Logger: testLogger(), HTTP1: true})
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			if wrap != nil {
				conn = wrap(conn)
			}
			go server.ServeConnection(context.Background(), conn, NewReader(conn), handler, M.SocksaddrFromNet(conn.RemoteAddr()), nil)
		}
	}()
	return listener.Addr()
}

const r212Request = "GET http://203.0.113.9/ HTTP/1.1\r\nHost: 203.0.113.9\r\n\r\n"

func r212WaitFirst(t *testing.T, handler *r212Upstream) {
	t.Helper()
	select {
	case <-handler.first:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream never received the request")
	}
}

func r212ExpectClosed(t *testing.T, handler *r212Upstream, limit time.Duration) {
	t.Helper()
	select {
	case <-handler.closed:
	case <-time.After(limit):
		t.Fatalf("the routed end stayed open %s after the client left: no watcher/closeHard", limit)
	}
}

// Client leaves after the full request while the upstream is silent: with the
// watcher both ends of the pipe close. RED on the base (closed never fires).
func TestR212ForwardClientGoneClosesUpstream(t *testing.T) {
	handler := newR212Upstream(true)
	addr := startR212Proxy(t, handler, nil)
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	_, err = io.WriteString(client, r212Request)
	require.NoError(t, err)
	r212WaitFirst(t, handler)
	require.NoError(t, client.Close())
	r212ExpectClosed(t, handler, 1500*time.Millisecond)
}

// Client leaves after sending a 64 KiB request body (which upstream fully
// consumed) and upstream still stays silent.
func TestR212ForwardClientGoneAfterRequestBody(t *testing.T) {
	handler := newR212Upstream(true)
	addr := startR212Proxy(t, handler, nil)
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	body := strings.Repeat("x", 64<<10)
	_, err = fmt.Fprintf(client, "POST http://203.0.113.9/ HTTP/1.1\r\nHost: 203.0.113.9\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	require.NoError(t, err)
	r212WaitFirst(t, handler)
	require.NoError(t, client.Close())
	r212ExpectClosed(t, handler, 1500*time.Millisecond)
}

// Upgrade before the upstream's 101: the same wait, the same watcher.
func TestR212ForwardClientGoneBeforeUpgrade101(t *testing.T) {
	handler := newR212Upstream(true)
	addr := startR212Proxy(t, handler, nil)
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	_, err = io.WriteString(client, "GET http://203.0.113.9/up HTTP/1.1\r\nHost: 203.0.113.9\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	require.NoError(t, err)
	r212WaitFirst(t, handler)
	require.NoError(t, client.Close())
	r212ExpectClosed(t, handler, 1500*time.Millisecond)
}

// Keep-alive: two requests one after the other on one connection.
func TestR212ForwardKeepAlive(t *testing.T) {
	handler := newR212Upstream(false)
	addr := startR212Proxy(t, handler, nil)
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))
	reader := std_bufio.NewReader(client)
	for i := range 2 {
		_, err = io.WriteString(client, r212Request)
		require.NoError(t, err)
		r212RequireOK(t, reader, i)
	}
}

// Pipelining: the second request arrives before the first answer and is not lost.
func TestR212ForwardPipelining(t *testing.T) {
	handler := newR212Upstream(false)
	addr := startR212Proxy(t, handler, nil)
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = io.WriteString(client, r212Request+r212Request)
	require.NoError(t, err)
	reader := std_bufio.NewReader(client)
	r212RequireOK(t, reader, 0)
	r212RequireOK(t, reader, 1)
}

// A connection without read deadlines is served as upstream does (no watcher).
func TestR212ForwardNoDeadlines(t *testing.T) {
	handler := newR212Upstream(false)
	addr := startR212Proxy(t, handler, func(conn net.Conn) net.Conn { return r212NoDeadlineConn{conn} })
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = io.WriteString(client, r212Request)
	require.NoError(t, err)
	r212RequireOK(t, std_bufio.NewReader(client), 0)
}

// The recorded limit (LX 144a7a983): a client that shuts only its write side
// sends the same FIN as one that left, so with a silent upstream it is dropped
// and gets no answer.
func TestR212ForwardHalfClosedClientDropped(t *testing.T) {
	handler := newR212Upstream(true)
	addr := startR212Proxy(t, handler, nil)
	client, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = io.WriteString(client, r212Request)
	require.NoError(t, err)
	r212WaitFirst(t, handler)
	require.NoError(t, client.(*net.TCPConn).CloseWrite())
	answer, err := io.ReadAll(client)
	require.NoError(t, err, "the half-closed client was not dropped")
	require.Empty(t, answer)
	r212ExpectClosed(t, handler, 1500*time.Millisecond)
}

func r212RequireOK(t *testing.T, reader *std_bufio.Reader, i int) {
	t.Helper()
	response, err := http.ReadResponse(reader, nil)
	require.NoError(t, err, "response %d", i)
	body, _ := io.ReadAll(response.Body)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusOK, response.StatusCode, "response %d", i)
	require.Equal(t, "ok", string(body), "response %d", i)
}
