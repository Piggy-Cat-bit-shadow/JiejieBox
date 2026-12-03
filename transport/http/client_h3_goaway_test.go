//go:build with_quic

package http

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

// QP2-05: a server GOAWAY retires the connection from the new-request pool while
// the streams already on it keep running, and a CONNECT that was refused before
// its request header was written may be retried exactly once on a fresh HTTP/3
// connection. A graceful shutdown is not evidence that HTTP/3 is broken, so the
// degradation ladder must not advance.
//
// # Why the server is assembled from a QUIC listener rather than http3.Server.Serve
//
// The test needs to send GOAWAY on the FIRST connection while the same UDP port
// keeps accepting the replacement connection: that is exactly what a draining
// server does. http3.Server.Shutdown sends GOAWAY on every connection it serves,
// so serving each accepted connection with its OWN http3.Server lets the first
// one drain while a fresh server serves the retry.

type goAwayH3Server struct {
	address    string
	packetConn *net.UDPConn
	listener   *quic.EarlyListener
	newServer  func() *http3.Server
	tunnels    atomic.Int32
	closed     chan struct{}

	access  sync.Mutex
	servers []*http3.Server
	conns   int
}

func startGoAwayH3Server(t *testing.T) *goAwayH3Server {
	t.Helper()
	server := &goAwayH3Server{closed: make(chan struct{})}

	tlsConfig := testServerTLSConfig(t)
	tlsConfig.NextProtos = []string{http3.NextProtoH3}

	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	server.packetConn = packetConn
	server.address = packetConn.LocalAddr().String()

	server.newServer = func() *http3.Server {
		return &http3.Server{
			Handler: http.HandlerFunc(server.handle),
			QUICConfig: &quic.Config{
				HandshakeIdleTimeout: 5 * time.Second,
				MaxIdleTimeout:       60 * time.Second,
				EnableDatagrams:      true,
			},
			EnableDatagrams: true,
		}
	}

	listener, err := quic.ListenEarly(packetConn, tlsConfig, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
		MaxIdleTimeout:       60 * time.Second,
		EnableDatagrams:      true,
	})
	require.NoError(t, err)
	server.listener = listener

	go func() {
		defer close(server.closed)
		for {
			conn, acceptErr := listener.Accept(context.Background())
			if acceptErr != nil {
				return
			}
			http3Server := server.newServer()
			server.access.Lock()
			server.conns++
			server.servers = append(server.servers, http3Server)
			server.access.Unlock()
			go func() {
				_ = http3Server.ServeQUICConn(conn)
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		_ = packetConn.Close()
		<-server.closed
	})
	return server
}

func (s *goAwayH3Server) handle(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodConnect {
		writer.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(writer, "ok")
		return
	}
	s.tunnels.Add(1)
	writer.WriteHeader(http.StatusOK)
	if flusher, isFlusher := writer.(http.Flusher); isFlusher {
		flusher.Flush()
	}
	buffer := make([]byte, 4096)
	for {
		read, readErr := request.Body.Read(buffer)
		if read > 0 {
			if _, writeErr := writer.Write(buffer[:read]); writeErr != nil {
				return
			}
			if flusher, isFlusher := writer.(http.Flusher); isFlusher {
				flusher.Flush()
			}
		}
		if readErr != nil {
			return
		}
	}
}

// goAwayFirstConnection starts a graceful shutdown of the server that serves the
// FIRST accepted connection. It blocks until that connection is gone, so it runs
// in its own goroutine.
func (s *goAwayH3Server) goAwayFirstConnection() {
	s.access.Lock()
	first := s.servers[0]
	s.access.Unlock()
	go func() {
		_ = first.Shutdown(context.Background())
	}()
}

func (s *goAwayH3Server) connectionCount() int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.conns
}

func (s *goAwayH3Server) tunnelCount() int {
	return int(s.tunnels.Load())
}

// waitForClientGoAway polls the client connection until its GOAWAY state is
// observable. Opening a request stream is the only public way to observe it;
// before GOAWAY arrives the probe stream is cancelled immediately.
func waitForClientGoAway(t *testing.T, clientConn *http3.ClientConn) {
	t.Helper()
	require.Eventually(t, func() bool {
		stream, err := clientConn.OpenRequestStream(context.Background())
		if errors.Is(err, http3.ErrNoMoreStreams) {
			return true
		}
		if err != nil {
			return false
		}
		stream.CancelRead(quic.StreamErrorCode(h3StreamErrorCodeRequestCanceled))
		stream.CancelWrite(quic.StreamErrorCode(h3StreamErrorCodeRequestCanceled))
		_ = stream.Close()
		return false
	}, 5*time.Second, 10*time.Millisecond, "the client never observed the server's GOAWAY")
}

// TestGoAwayRetiresTheConnectionAndRetriesTheConnectOnce is the acceptance test
// for QP2-05: after a real GOAWAY, the in-flight tunnel keeps carrying payload,
// a new CONNECT succeeds on a SECOND HTTP/3 connection, and the server processes
// the new CONNECT exactly once.
func TestGoAwayRetiresTheConnectionAndRetriesTheConnectOnce(t *testing.T) {
	t.Parallel()

	server := startGoAwayH3Server(t)
	client := newSameConnClient(t, server.address)
	t.Cleanup(func() { _ = client.Close() })

	tunnel, transport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	require.NoError(t, err)
	require.Equal(t, TunnelTransportHTTP3, transport)
	defer tunnel.Close()
	writeAndReadThroughTunnel(t, tunnel, "before-goaway")

	require.Equal(t, 1, server.connectionCount())
	require.EqualValues(t, 1, server.tunnelCount())

	impl, isImpl := client.http3.(*http3ClientImpl)
	require.True(t, isImpl)
	firstConn, live := impl.existingConn()
	require.True(t, live, "the first tunnel must have memoized the connection")

	server.goAwayFirstConnection()
	waitForClientGoAway(t, firstConn)

	// Streams the peer had already accepted continue to completion.
	writeAndReadThroughTunnel(t, tunnel, "after-goaway")

	// The new CONNECT must leave the retired connection alone, open a fresh one,
	// and succeed over HTTP/3.
	retryTunnel, retryTransport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	require.NoError(t, err,
		"a CONNECT refused by GOAWAY before its header was sent must retry once on a fresh HTTP/3 connection")
	require.Equal(t, TunnelTransportHTTP3, retryTransport)
	defer retryTunnel.Close()
	writeAndReadThroughTunnel(t, retryTunnel, "retry-works")

	require.Equal(t, 2, server.connectionCount(),
		"the retry must use exactly one replacement HTTP/3 connection")
	require.EqualValues(t, 2, server.tunnelCount(),
		"the server must process the retried CONNECT exactly once; a duplicate would be a second CONNECT for the same request")
	require.Zero(t, client.http3Broken.Load(),
		"a peer's graceful shutdown is not a verdict that HTTP/3 is broken")
	require.Zero(t, client.http3Backoff.Load())
}

// TestGoAwayRetryIsBoundedToTwoAttempts pins the retry policy without a network:
// a second consecutive GOAWAY must not produce a third attempt, and the result
// must be the graceful-shutdown marker rather than a transport verdict. An error
// that may have been sent is never retried at all.
func TestGoAwayRetryIsBoundedToTwoAttempts(t *testing.T) {
	t.Parallel()

	t.Run("second GOAWAY stops at two attempts", func(t *testing.T) {
		attempts := 0
		_, err := retryGoAwayOnce(context.Background(), func() (connectStreamAttempt, error) {
			attempts++
			return connectStreamAttempt{}, http3.ErrNoMoreStreams
		})
		require.Equal(t, 2, attempts,
			"one GOAWAY entitles the request to exactly one replacement connection, not a third attempt")
		require.ErrorIs(t, err, errHTTP3GracefulShutdown)
		require.False(t, errors.Is(err, ErrHTTP3Unavailable),
			"a planned shutdown must not be reported as HTTP/3 being unavailable")
	})

	t.Run("cancelled context prevents the retry", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		attempts := 0
		_, err := retryGoAwayOnce(ctx, func() (connectStreamAttempt, error) {
			attempts++
			return connectStreamAttempt{}, http3.ErrNoMoreStreams
		})
		require.Equal(t, 1, attempts)
		require.ErrorIs(t, err, errHTTP3PreSend)
	})

	t.Run("an already sent request is never retried", func(t *testing.T) {
		attempts := 0
		_, err := retryGoAwayOnce(context.Background(), func() (connectStreamAttempt, error) {
			attempts++
			return connectStreamAttempt{}, E.Cause(errHTTP3ResponsePending, errors.New("no response"))
		})
		require.Equal(t, 1, attempts,
			"once the request header may have been sent, the peer's state is unknown and no retry is safe")
		require.ErrorIs(t, err, errHTTP3ResponsePending)
	})

	t.Run("the first GOAWAY is retried immediately", func(t *testing.T) {
		attempts := 0
		_, err := retryGoAwayOnce(context.Background(), func() (connectStreamAttempt, error) {
			attempts++
			if attempts == 1 {
				return connectStreamAttempt{}, http3.ErrNoMoreStreams
			}
			return connectStreamAttempt{}, nil
		})
		require.NoError(t, err)
		require.Equal(t, 2, attempts)
	})
}

// gracefulShutdownHTTP3Client reports a draining endpoint from the tunnel path.
type gracefulShutdownHTTP3Client struct {
	*scriptableHTTP3Client
}

func (c *gracefulShutdownHTTP3Client) OpenTunnel(context.Context, tunnelRequest) (DatagramStream, error) {
	return nil, E.Cause1(errHTTP3GracefulShutdown, http3.ErrNoMoreStreams)
}

// TestGoAwayIsNotATransportVerdict drives the CONNECT fallback ladder with a
// draining endpoint: the setup may fall back to another HTTP version, but the
// HTTP/3 degradation counter must stay untouched.
func TestGoAwayIsNotATransportVerdict(t *testing.T) {
	t.Parallel()

	h1 := &countingH2Dialer{err: errTestNoConn}
	client := &Client{
		http3:       &gracefulShutdownHTTP3Client{scriptableHTTP3Client: &scriptableHTTP3Client{}},
		http1Dialer: h1,
		version:     3,
	}
	_, _, _, err := client.openTunnel(context.Background(), tunnelRequestForTest())
	require.Error(t, err)
	require.EqualValues(t, 1, h1.calls.Load(), "the fallback branch must be reached")
	require.Zero(t, client.http3Broken.Load(),
		"a graceful shutdown must not arm the HTTP/3 degradation window")
	require.Zero(t, client.http3Backoff.Load(),
		"and it must not advance the escalation schedule")
}
