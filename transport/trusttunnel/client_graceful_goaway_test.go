package trusttunnel

// P3-T03: an HTTP/2 GOAWAY is a graceful boundary, not a dead connection.
//
// RFC 9113 §6.8: after GOAWAY the receiver must stop opening new streams, but the streams it
// already accepted (ids up to Last-Stream-ID) continue normally. x/net/http2's legacy ClientConn
// reports exactly that as ClientConnState{Closing:true, Closed:false}; the Go 1.27 stdlib wrapper
// only reports a closed connection, so there the client learns about the GOAWAY from the next
// CONNECT failing. In both implementations the client must retire the session instead of reading
// it as dead and calling session.close() (ClientConn.Close, which "closes the connection
// immediately, interrupting in-flight requests"): a server-side graceful shutdown used to cut
// every established tunnel the moment any new demand arrived.
//
// The real peer below is a loopback net/http HTTP/2 server: it answers CONNECT 200, echoes the
// tunnel bytes, and is gracefully shut down through http.Server.Shutdown (which sends GOAWAY). The
// test then restarts a listener on the same address and makes the next demand: the new demand must
// get a fresh session while the old stream keeps echoing.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"golang.org/x/net/http2"

	"github.com/stretchr/testify/require"
)

// startLoopbackH2EchoServer starts a real HTTP/2 (TLS + ALPN h2) server that treats CONNECT as a
// bidirectional echo tunnel. The handler flushes every echoed chunk: without the flush the bytes
// would sit in the server's response buffer and the client would wait for data the wire never saw.
func startLoopbackH2EchoServer(t *testing.T, address string, tlsConfig *tls.Config) (M.Socksaddr, *http.Server) {
	t.Helper()
	listener, err := net.Listen("tcp", address)
	require.NoError(t, err)
	return serveLoopbackH2EchoServer(t, listener, tlsConfig)
}

func serveLoopbackH2EchoServer(t *testing.T, listener net.Listener, tlsConfig *tls.Config) (M.Socksaddr, *http.Server) {
	t.Helper()
	server := &http.Server{
		TLSConfig: tlsConfig.Clone(),
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodConnect {
				http.Error(writer, "only CONNECT", http.StatusMethodNotAllowed)
				return
			}
			writer.WriteHeader(http.StatusOK)
			flusher, canFlush := writer.(http.Flusher)
			if canFlush {
				flusher.Flush()
			}
			buffer := make([]byte, 4096)
			for {
				n, readErr := request.Body.Read(buffer)
				if n > 0 {
					if _, writeErr := writer.Write(buffer[:n]); writeErr != nil {
						return
					}
					if canFlush {
						flusher.Flush()
					}
				}
				if readErr != nil {
					return
				}
			}
		}),
	}
	go func() { _ = server.ServeTLS(listener, "", "") }()
	t.Cleanup(func() { _ = server.Close() })
	return M.SocksaddrFromNet(listener.Addr()), server
}

// restartLoopbackH2EchoServer waits for a closed listener's address to be bindable again and starts
// a new peer on the SAME address (the client's server address is fixed). The scan is needed on
// Windows where the previous Shutdown may still be unwinding.
func restartLoopbackH2EchoServer(t *testing.T, address string, tlsConfig *tls.Config) M.Socksaddr {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		listener, err := net.Listen("tcp", address)
		if err == nil {
			restarted, _ := serveLoopbackH2EchoServer(t, listener, tlsConfig)
			return restarted
		}
		require.True(t, time.Now().Before(deadline), "the loopback address %s never became available again: %v", address, err)
		time.Sleep(5 * time.Millisecond)
	}
}

func echoOverEstablishedStream(t *testing.T, conn net.Conn, payload string) {
	t.Helper()
	_, err := conn.Write([]byte(payload))
	require.NoError(t, err)
	received := make([]byte, len(payload))
	_, err = io.ReadFull(conn, received)
	require.NoError(t, err)
	require.Equal(t, payload, string(received))
}

// goAwaySessionOf reads the client's current session; defined here so the graceful-GOAWAY tests
// also build in the no-QUIC configuration (carrierOf lives in a with_quic-tagged test file).
func goAwaySessionOf(client *Client) *clientSession {
	client.access.Lock()
	defer client.access.Unlock()
	return client.session
}

func TestGracefulHTTP2GoawayRetiresWithoutCuttingEstablishedStream(t *testing.T) {
	serverTLS, clientTLS := newTestTLS(t)
	serverTLS.config.NextProtos = []string{"h2"}
	clientTLS.config.NextProtos = []string{"h2"}
	address, server := startLoopbackH2EchoServer(t, "127.0.0.1:0", serverTLS.config)

	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    address,
		TLSConfig: clientTLS,
		Protocol:  ProtocolHTTP2,
		Username:  testUsername,
		Password:  testPassword,
		AppName:   "graceful-goaway",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	ctx := testContext(t)

	first, err := client.DialContext(ctx, address)
	require.NoError(t, err)
	echoOverEstablishedStream(t, first, "before-goaway")
	oldSession := goAwaySessionOf(client)
	require.NotNil(t, oldSession)
	oldH2, isHTTP2 := oldSession.conn.(*http2Session)
	require.True(t, isHTTP2, "the loopback peer must have produced a real HTTP/2 session")
	require.True(t, oldH2.conn.CanTakeNewRequest(), "the fresh HTTP/2 connection cannot take a new request")

	// Graceful shutdown: net/http sends GOAWAY and closes only the listener. The active CONNECT is
	// left running and keeps carrying data.
	go func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	// CanTakeNewRequest turns false when the client sees the graceful GOAWAY in both HTTP/2
	// implementations; the legacy ClientConn also reports Closing through State().
	require.Eventually(t, func() bool { return !oldH2.conn.CanTakeNewRequest() }, 5*time.Second, 5*time.Millisecond,
		"the client never observed the server's graceful GOAWAY")
	if http2StateReportsGracefulClosing {
		require.False(t, oldH2.alive(), "the legacy ClientConn must stop lending a GOAWAY session")
		state := oldH2.conn.State()
		require.True(t, state.Closing, "GOAWAY should leave the HTTP/2 ClientConn Closing")
		require.False(t, state.Closed, "GOAWAY is not a closed connection")
		require.EqualValues(t, 1, state.StreamsActive)
	} else {
		// The Go 1.27 wrapper keeps State().Closing false until net/http reports Err()!=nil. alive()
		// therefore stays true, the next demand borrows this session, its CONNECT fails, and the
		// client must retire the session on that failure instead of closing the live stream.
		require.True(t, oldH2.alive(), "the wrapper does not expose a graceful GOAWAY as dead")
		require.False(t, oldH2.gracefullyClosing())
	}

	// The established stream is still alive on the GOAWAY connection.
	echoOverEstablishedStream(t, first, "after-goaway-before-new-demand")

	// The node comes back at the same address so the next demand can open a fresh session.
	restartedAddress := restartLoopbackH2EchoServer(t, address.String(), serverTLS.config)
	require.Equal(t, address, restartedAddress)
	second, err := client.DialContext(ctx, address)
	require.NoError(t, err, "the new demand could not use a fresh session after the graceful GOAWAY")
	echoOverEstablishedStream(t, second, "new-session")
	require.NotSame(t, oldSession, goAwaySessionOf(client), "the new demand reused the GOAWAY session")

	// The bug: the next demand treated Closing as death, closed the connection immediately, and cut
	// the pre-existing stream. It must still echo after the new demand opened its own session.
	echoOverEstablishedStream(t, first, "old-stream-after-new-demand")
	require.NoError(t, oldSession.ctx.Err(), "the GOAWAY session was closed while its stream was still attached")
	require.True(t, oldSession.retiring.Load(), "the GOAWAY session was not retired from reuse")

	require.NoError(t, first.Close())
	require.Eventually(t, func() bool { return oldSession.ctx.Err() != nil }, 5*time.Second, 5*time.Millisecond,
		"the GOAWAY session did not drain after its last stream closed")
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool {
		ledger := client.ResidencyLedger()
		return ledger.Draining == 0 && ledger.Terminated == 1 && ledger.Live() == 1
	}, 5*time.Second, 5*time.Millisecond, "the sessions did not settle: %+v", client.ResidencyLedger())
}

// gracefulGoAwaySession is a scripted sessionConn that flips into the HTTP/2 GOAWAY state (alive()
// false, gracefullyClosing() true) on a chosen roundTrip and fails it with the real GoAwayError.
type gracefulGoAwaySession struct {
	closed            atomic.Bool
	goAway            atomic.Bool
	goAwayOnRoundTrip int32
	roundTrips        atomic.Int32
}

func (s *gracefulGoAwaySession) roundTrip(context.Context, string, http.Header, bool) (*rawStream, error) {
	if s.roundTrips.Add(1) == s.goAwayOnRoundTrip {
		s.goAway.Store(true)
		return nil, http2.GoAwayError{LastStreamID: 1, ErrCode: http2.ErrCodeNo}
	}
	return &rawStream{
		response:  &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
		reader:    nil,
		writer:    io.Discard,
		closeFunc: func() {},
		wrapError: func(err error) error { return err },
	}, nil
}

func (s *gracefulGoAwaySession) alive() bool             { return !s.closed.Load() && !s.goAway.Load() }
func (s *gracefulGoAwaySession) gracefullyClosing() bool { return s.goAway.Load() && !s.closed.Load() }
func (s *gracefulGoAwaySession) close() error            { s.closed.Store(true); return nil }

// gracefullyClosingFakeSession is fakeSession plus the HTTP/2 GOAWAY capability: aliveOK is
// cleared by the test (no new streams) while goAway makes gracefullyClosing() true.
type gracefullyClosingFakeSession struct {
	*fakeSession
	goAway atomic.Bool
}

func (s *gracefullyClosingFakeSession) gracefullyClosing() bool { return s.goAway.Load() }

// TestGracefulHTTP2GoawayInRoundTripRetiresWithoutClosingStream pins the roundTrip path for the
// same boundary: the session still looked alive when the new demand borrowed it, the peer's GOAWAY
// made that CONNECT fail with http2.GoAwayError, and retireOnFailure must retire the session
// (drain) instead of closing it underneath the existing stream.
func TestGracefulHTTP2GoawayInRoundTripRetiresWithoutClosingStream(t *testing.T) {
	firstSession := &gracefulGoAwaySession{goAwayOnRoundTrip: 2}
	secondSession := newFakeSession()
	var dials atomic.Int32
	client := newSharedOfferClient(t, ProtocolHTTP2, func(context.Context) (sessionConn, error) {
		if dials.Add(1) == 1 {
			return firstSession, nil
		}
		return secondSession, nil
	})

	first, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.Same(t, firstSession, goAwaySessionOf(client).conn)
	oldSession := goAwaySessionOf(client)

	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err, "the demand that hit GOAWAY must recover on a fresh session")
	require.NotSame(t, firstSession, goAwaySessionOf(client).conn)
	require.EqualValues(t, 2, dials.Load())
	require.True(t, firstSession.goAway.Load())
	require.True(t, oldSession.retiring.Load(), "the GOAWAY session was not retired")
	require.False(t, firstSession.closed.Load(), "the GOAWAY session was closed underneath its live stream")
	require.NoError(t, oldSession.ctx.Err())
	require.NoError(t, second.Close())

	// The old session closes only after its last stream returns.
	require.NoError(t, first.Close())
	require.Eventually(t, func() bool { return firstSession.closed.Load() }, 2*time.Second, 5*time.Millisecond,
		"the retired session did not drain after its stream closed")
}
