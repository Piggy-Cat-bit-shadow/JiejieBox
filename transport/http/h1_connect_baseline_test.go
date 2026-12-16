package http

// H1 baseline for the HTTP CONNECT entry, all three shapes through the PRODUCTION client.
//
//  1. two tunnels on ONE measured TCP connection, both active at once; one cancelled and the
//     survivor transfers NEW data;
//  2. a real GOAWAY: the accepted tunnel still delivers its tail, and a new tunnel dialled WHILE that
//     tunnel is still open is carried by ANOTHER connection (the replacement listener bound on the
//     same address). If the client had not processed the GOAWAY it would have tried the retired
//     connection - whose listener is closed - and failed; success on the replacement is therefore the
//     observation, and it cannot be explained by "connection closed" or "budget exhausted";
//  3. extended CONNECT (`:protocol`): x/net's `http2.Server` DOES advertise
//     SETTINGS_ENABLE_CONNECT_PROTOCOL and surfaces `:protocol` to the handler, so this half also
//     runs against a real server. The GOAWAY is injected as a frame through a mutex-guarded wrapper,
//     with the same "new connection while the old tunnel is open" assertion.

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

// ---------------------------------------------------------------------------------------------
// helpers

// testTLSConfig clones a server TLS config that CAN negotiate h2: EnableHTTP2 must be set before
// StartTLS, otherwise NextProtos carries no "h2" and the client's handshake never selects it.
func testTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	probe := httptest.NewUnstartedServer(http.NotFoundHandler())
	probe.EnableHTTP2 = true
	probe.StartTLS()
	config := probe.TLS.Clone()
	probe.Close()
	return config
}

func testDestination() M.Socksaddr { return M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 443) }

func newConnectClientTo(t *testing.T, address string, headers http.Header) *Client {
	t.Helper()
	host, port, err := net.SplitHostPort(address)
	require.NoError(t, err)
	serverPort := 0
	for _, character := range port {
		serverPort = serverPort*10 + int(character-'0')
	}
	client, err := NewClientWithTLS(context.Background(), log.NewNOPFactory().Logger(), N.SystemDialer,
		option.ServerOptions{Server: host, ServerPort: uint16(serverPort)},
		option.OutboundTLSOptions{Enabled: true, Insecure: true},
		ClientOptions{Version: 2, Headers: headers})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

type int32Counter struct{ value32 atomic.Int32 }

func newInt32Counter() *int32Counter    { return &int32Counter{} }
func (c *int32Counter) add(delta int32) { c.value32.Add(delta) }
func (c *int32Counter) value() int32    { return c.value32.Load() }

type countingListenerFor struct {
	net.Listener
	accepted *int32Counter
}

func (l countingListenerFor) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		l.accepted.add(1)
	}
	return conn, err
}

func tunnelServerCounted(t *testing.T, handler http.Handler) (*httptest.Server, string, *int32Counter) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	counter := newInt32Counter()
	server.Listener = countingListenerFor{Listener: server.Listener, accepted: counter}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, server.Listener.Addr().String(), counter
}

// ---------------------------------------------------------------------------------------------
// 1 + 2: ordinary CONNECT through the production client

func TestTheH2ConnectTwoTunnelsShareOneConnectionAndSurviveACancel(t *testing.T) {
	var (
		lock    sync.Mutex
		entries int
	)
	bothEntered := make(chan struct{})
	release := make(chan struct{})
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		lock.Lock()
		entries++
		reached := entries
		lock.Unlock()
		if reached == 2 {
			close(bothEntered)
		}
		<-release
		if reached == 1 {
			_, _ = writer.Write([]byte("first"))
		} else {
			_, _ = writer.Write([]byte("second"))
		}
		writer.(http.Flusher).Flush()
	})
	_, address, counter := tunnelServerCounted(t, handler)
	client := newConnectClientTo(t, address, nil)

	first, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err)
	second, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err)

	select {
	case <-bothEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("both tunnels were never active at the same time")
	}
	require.Equal(t, int32(1), counter.value(),
		"both active tunnels must share ONE TCP connection")

	require.NoError(t, first.Close())
	close(release)

	buffer := make([]byte, 6)
	_, readErr := io.ReadFull(second, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "second", string(buffer),
		"the tunnel that was not cancelled must still transfer data")
	_ = second.Close()
}

func TestTheH2ConnectGoAwayDrainsTheTunnelAndANewTunnelGetsANewConnection(t *testing.T) {
	releaseTail := make(chan struct{})
	oldHandler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("old"))
		writer.(http.Flusher).Flush()
		<-releaseTail
		_, _ = writer.Write([]byte("tail"))
		writer.(http.Flusher).Flush()
	})
	server, address, _ := tunnelServerCounted(t, oldHandler)
	certificate := server.TLS.Certificates[0]
	client := newConnectClientTo(t, address, nil)

	tunnel, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err)
	buffer := make([]byte, 3)
	_, readErr := io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "old", string(buffer))

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShutdown()
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- server.Config.Shutdown(shutdownCtx) }()

	var listener net.Listener
	require.Eventually(t, func() bool {
		var listenErr error
		listener, listenErr = net.Listen("tcp", address)
		return listenErr == nil
	}, 20*time.Second, 20*time.Millisecond, "the fixture must be able to rebind the address")
	replacementCounter := newInt32Counter()
	replacement := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("new"))
		writer.(http.Flusher).Flush()
	}))
	replacement.EnableHTTP2 = true
	replacement.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	replacement.Listener = countingListenerFor{Listener: listener, accepted: replacementCounter}
	replacement.StartTLS()
	t.Cleanup(replacement.Close)

	// Shutdown closes the old listener and starts GOAWAY; rebinding the address only proves the
	// listener was released. Wait until the client has actually observed the draining state before
	// the second dial, otherwise reusing the old connection is a legal timing outcome rather than
	// an assertion about which connection carries the new tunnel.
	awaitHTTP2GoAwayObserved(t, client)

	// The new tunnel is dialled while the accepted one is STILL OPEN. Its old listener is closed, so
	// success here means the client did not reuse the GOAWAY'd connection: that is the observation.
	fresh, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err, "a new CONNECT must be served after the GOAWAY, while the old tunnel is open")
	buffer = make([]byte, 3)
	_, readErr = io.ReadFull(fresh, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "new", string(buffer),
		"the new CONNECT must be carried by the replacement connection, not the GOAWAY'd one")
	require.Equal(t, int32(1), replacementCounter.value(), "the new tunnel must use a new connection")

	close(releaseTail)
	buffer = make([]byte, 4)
	_, readErr = io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr, "the accepted tunnel must still deliver after the GOAWAY")
	require.Equal(t, "tail", string(buffer))
	_ = fresh.Close()
	_ = tunnel.Close()
	select {
	case <-shutdownDone:
	case <-time.After(30 * time.Second):
		t.Fatal("the first server never finished shutting down")
	}
}

// ---------------------------------------------------------------------------------------------
// 3: extended CONNECT (`:protocol`)

// injectableConn lets the test put a raw frame on the wire (the GOAWAY) without racing the server's
// own writes.
type injectableConn struct {
	net.Conn
	writeMu sync.Mutex
}

func (c *injectableConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.Conn.Write(p)
}

func (c *injectableConn) writeFrame(frame []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.Conn.Write(frame)
	return err
}

// xnetTunnelServer runs x/net's HTTP/2 server (not net/http's): that is the one that advertises
// SETTINGS_ENABLE_CONNECT_PROTOCOL and passes `:protocol` to the handler.
type xnetTunnelServer struct {
	listener net.Listener
	mu       sync.Mutex
	conns    []*injectableConn
	sawProto atomic.Bool
	accepted *int32Counter
}

func startXnetTunnelServer(t *testing.T, address string, config *tls.Config, body func(writer http.ResponseWriter, request *http.Request)) (*xnetTunnelServer, string) {
	t.Helper()
	listener, err := net.Listen("tcp", address)
	require.NoError(t, err)
	tlsListener := tls.NewListener(listener, config)
	server := &xnetTunnelServer{listener: tlsListener, accepted: newInt32Counter()}
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get(":protocol") != "" {
			server.sawProto.Store(true)
		}
		body(writer, request)
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := tlsListener.Accept()
			if acceptErr != nil {
				return
			}
			server.accepted.add(1)
			wrapped := &injectableConn{Conn: conn}
			server.mu.Lock()
			server.conns = append(server.conns, wrapped)
			server.mu.Unlock()
			go func() {
				defer conn.Close()
				(&http2.Server{}).ServeConn(wrapped, &http2.ServeConnOpts{Handler: handler})
			}()
		}
	}()
	t.Cleanup(func() {
		_ = tlsListener.Close()
		<-done
	})
	return server, listener.Addr().String()
}

func (s *xnetTunnelServer) first(t *testing.T) *injectableConn {
	t.Helper()
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.conns) >= 1
	}, 10*time.Second, 20*time.Millisecond, "the client never opened a connection")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns[0]
}

// isExtendedConnectHeaderRejection matches the ONE rejection that means "this build cannot carry the
// `:protocol` pseudo-header": net/http's header-name validation, naming that exact field. A looser
// match would let any other header problem skip the case, including in the shipped profile.
func isExtendedConnectHeaderRejection(err error) bool {
	return err != nil && strings.Contains(err.Error(), `invalid header field name ":protocol"`)
}

// awaitHTTP2GoAwayObserved blocks until the client has processed an injected GOAWAY.
//
// The replacement dial below asserts WHICH connection carried it, so the client must already know
// the old one is retired. Without this barrier the dial races the frame: a dial that wins
// legitimately reuses the connection the frame has not retired yet, and the assertion reports a
// connection choice that was never available. It waits on the client's own connection state rather
// than sleeping, and it does not widen any timeout the product uses.
func awaitHTTP2GoAwayObserved(t *testing.T, client *Client) {
	t.Helper()
	require.Eventually(t, func() bool {
		client.http2Access.Lock()
		defer client.http2Access.Unlock()
		for _, pooled := range client.http2Conns {
			if pooled.draining() {
				return true
			}
		}
		return false
	}, 5*time.Second, time.Millisecond,
		"the client never observed the GOAWAY, so the next dial would race the frame instead of testing the connection choice")
}

func TestTheH2ExtendedConnectGoAwayDrainsTheTunnelAndUsesANewConnection(t *testing.T) {
	releaseTail := make(chan struct{})
	config := testTLSConfig(t)
	server, address := startXnetTunnelServer(t, "127.0.0.1:0", config, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.Header().Set("capsule-protocol", "?1")
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("old"))
		writer.(http.Flusher).Flush()
		<-releaseTail
		_, _ = writer.Write([]byte("tail"))
		writer.(http.Flusher).Flush()
	})
	client := newConnectClientTo(t, address, http.Header{":protocol": []string{"connect-udp"}})

	tunnel, err := client.DialContext(context.Background(), "tcp", testDestination())
	if !h1ExtendedConnectTestable && isExtendedConnectHeaderRejection(err) {
		// Skipping is allowed only here: a build WITHOUT `http2legacy` (which the shipped profile
		// carries), the FIRST dial, and the exact rejection of this one pseudo-header. The shipped
		// profile never reaches this branch, so a failure there stays a failure; and the dial after
		// the GOAWAY below keeps its assertion, because by then the first dial has proved this
		// profile can carry the header.
		t.Skipf("this build profile cannot carry the :protocol pseudo-header: %v", err)
	}
	require.NoError(t, err, "an extended CONNECT tunnel must open against a peer that declares support")
	require.True(t, server.sawProto.Load(),
		"the peer must actually have received the :protocol pseudo-header")

	buffer := make([]byte, 3)
	_, readErr := io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "old", string(buffer))

	// A real GOAWAY, injected as a frame on the accepted connection.
	firstConn := server.first(t)
	var goAway bytes.Buffer
	require.NoError(t, http2.NewFramer(&goAway, nil).WriteGoAway(1, http2.ErrCodeNo, nil))
	require.NoError(t, firstConn.writeFrame(goAway.Bytes()))
	awaitHTTP2GoAwayObserved(t, client)

	// Rebind the same address, then dial WHILE the accepted tunnel is still open: success proves the
	// client processed the GOAWAY and did not reuse the retired connection.
	require.NoError(t, server.listener.Close())
	replacement, replacementAddress := startXnetTunnelServer(t, address, config, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.Header().Set("capsule-protocol", "?1")
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("new"))
		writer.(http.Flusher).Flush()
	})
	fresh, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err, "a new extended CONNECT must be served after the GOAWAY")
	require.True(t, replacement.sawProto.Load(), "the new tunnel must also carry :protocol")
	buffer = make([]byte, 3)
	_, readErr = io.ReadFull(fresh, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "new", string(buffer),
		"the new tunnel must be carried by the replacement connection")
	_ = fresh.Close()
	_ = replacementAddress

	close(releaseTail)
	buffer = make([]byte, 4)
	_, readErr = io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr, "the accepted tunnel must still deliver after the GOAWAY")
	require.Equal(t, "tail", string(buffer))
	_ = tunnel.Close()
}
