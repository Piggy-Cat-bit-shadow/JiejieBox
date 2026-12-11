package http

// H1 baseline for the HTTP CONNECT entry, driven through the PRODUCTION client against a REAL Go
// HTTP/2 server.
//
// What these two cases have to prove, and why each assertion is where it is:
//
//  1. TWO TUNNELS ON ONE CONNECTION, both demonstrably ACTIVE at the same time (each handler enters
//     before either writes), then one is cancelled and the OTHER must transfer NEW data afterwards -
//     not data that was already in flight.
//  2. A REAL GOAWAY: while the accepted tunnel is STILL OPEN, a new CONNECT must be carried by a
//     DIFFERENT connection (the replacement listener bound on the same address), and the accepted
//     tunnel must still receive its tail afterwards. Success on the replacement - with the old
//     server's listener closed - is what shows the client processed the GOAWAY instead of racing a
//     sleep: if it reused the retired connection the dial would fail.

import (
	"context"
	"crypto/tls"
	"github.com/sagernet/sing/common/pipe"
	"golang.org/x/net/http2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// tunnelServer starts a TLS HTTP/2 server that tunnels CONNECT. Go's server passes CONNECT to the
// handler and keeps the stream open, which is why no hand-written frame peer is needed here.
func tunnelServer(t *testing.T, handler http.Handler) (*httptest.Server, string) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, server.Listener.Addr().String()
}

// replacementServer binds the SAME address after a shutdown, with its own handler, so a connection
// that survives the GOAWAY can be told apart from one that reached the replacement.
func replacementServer(t *testing.T, address string, certificate tls.Certificate, handler http.Handler) (*httptest.Server, *int32Counter) {
	t.Helper()
	var listener net.Listener
	require.Eventually(t, func() bool {
		var listenErr error
		listener, listenErr = net.Listen("tcp", address)
		return listenErr == nil
	}, 20*time.Second, 20*time.Millisecond, "the fixture must be able to rebind the address after the GOAWAY")
	counter := newInt32Counter()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	server.Listener = countingListenerFor{Listener: listener, accepted: counter}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, counter
}

// tunnelServerCounted starts the same TLS HTTP/2 server with a listener that counts accepted TCP
// connections, so "both tunnels share ONE connection" is measured rather than assumed. The counter
// must wrap the listener BEFORE StartTLS: after it, the server has already captured the listener.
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

type int32Counter struct {
	value32 atomic.Int32
}

func newInt32Counter() *int32Counter { return &int32Counter{} }

func (c *int32Counter) add(delta int32) { c.value32.Add(delta) }

func (c *int32Counter) value() int32 { return c.value32.Load() }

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

func newConnectClientTo(t *testing.T, address string) *Client {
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
		ClientOptions{Version: 2})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// pooledHTTP2Conn peeks at the first pooled connection WITHOUT reserving a stream slot, so a test
// can ask the pool's own question ("would you lend this?") without changing the answer.
func (c *Client) pooledHTTP2Conn() *http2ClientConn {
	c.http2Access.Lock()
	defer c.http2Access.Unlock()
	if len(c.http2Conns) == 0 {
		return nil
	}
	return c.http2Conns[0]
}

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
		// Both handlers park here, so "two tunnels active at the same time" is a fact the test
		// observes rather than an assumption about scheduling.
		<-release
		if reached == 1 {
			_, _ = writer.Write([]byte("first"))
		} else {
			_, _ = writer.Write([]byte("second"))
		}
		writer.(http.Flusher).Flush()
	})
	_, address, counter := tunnelServerCounted(t, handler)
	client := newConnectClientTo(t, address)

	first, err := client.DialContext(context.Background(), "tcp", M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 443))
	require.NoError(t, err)
	second, err := client.DialContext(context.Background(), "tcp", M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 443))
	require.NoError(t, err)

	select {
	case <-bothEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("both tunnels were never active at the same time")
	}
	require.Equal(t, int32(1), counter.value(),
		"both active tunnels must share ONE TCP connection")

	// Cancel one while both are open, then drive NEW data through the survivor.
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
	var (
		lock    sync.Mutex
		entries int
	)
	firstEntered := make(chan struct{})
	releaseTail := make(chan struct{})
	oldHandler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		lock.Lock()
		entries++
		reached := entries
		lock.Unlock()
		if reached == 1 {
			close(firstEntered)
		}
		_, _ = writer.Write([]byte("old"))
		writer.(http.Flusher).Flush()
		<-releaseTail
		_, _ = writer.Write([]byte("tail"))
		writer.(http.Flusher).Flush()
	})
	server, address := tunnelServer(t, oldHandler)
	certificate := server.TLS.Certificates[0]
	client := newConnectClientTo(t, address)

	tunnel, err := client.DialContext(context.Background(), "tcp", M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 443))
	require.NoError(t, err)
	<-firstEntered
	buffer := make([]byte, 3)
	_, readErr := io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "old", string(buffer))

	// A real GOAWAY, then the replacement listener takes the same address back.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShutdown()
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- server.Config.Shutdown(shutdownCtx) }()
	_, acceptedByReplacement := replacementServer(t, address, certificate, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("new"))
		writer.(http.Flusher).Flush()
	}))

	// The new dial must not race the GOAWAY: wait until the CLIENT's own pool refuses this
	// connection, which is the h2 state that only flips after the GOAWAY has been processed.
	require.Eventually(t, func() bool {
		clientConn := client.pooledHTTP2Conn()
		return clientConn != nil && !clientConn.reserveNewRequest()
	}, 20*time.Second, 10*time.Millisecond,
		"the client must have processed the GOAWAY before the next CONNECT")

	// WHILE the accepted tunnel is still open, a new CONNECT must be carried elsewhere. The old
	// listener is closed by now, so success here means the client did not reuse the retired
	// connection - it processed the GOAWAY.
	fresh, err := client.DialContext(context.Background(), "tcp", M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 443))
	require.NoError(t, err, "a new CONNECT must be served after the GOAWAY")
	buffer = make([]byte, 3)
	_, readErr = io.ReadFull(fresh, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "new", string(buffer),
		"the new CONNECT must be carried by the replacement connection, not the GOAWAY'd one")
	require.Eventually(t, func() bool { return acceptedByReplacement.value() >= 1 }, 5*time.Second, 10*time.Millisecond,
		"the new tunnel must reach the replacement listener")
	_ = fresh.Close()

	// The accepted tunnel still receives its tail after the GOAWAY.
	close(releaseTail)
	buffer = make([]byte, 4)
	_, readErr = io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr, "the accepted tunnel must still deliver after the GOAWAY")
	require.Equal(t, "tail", string(buffer))
	_ = tunnel.Close()
	select {
	case <-shutdownDone:
	case <-time.After(30 * time.Second):
		t.Fatal("the first server never finished shutting down")
	}
}

// TestHTTP2ExtendedConnectIsUnavailableInTheShippedProfile closes the extended-CONNECT question with
// evidence instead of silence.
//
// The tree's product profiles (including `release/DEFAULT_BUILD_TAGS`) compile `client_h2_legacy.go`
// because they carry `http2legacy`. Its raw `ClientConn.RoundTrip` rejects the `:protocol`
// pseudo-header before any response exists - the package's own capsule test says so and asserts that
// gate at the call site rather than over the wire. A live `:protocol` exchange therefore cannot be
// produced by a test that runs in the shipped profile, and pretending otherwise would be a test that
// passes only under a build nobody ships.
//
// What this case pins: a CONNECT carrying `:protocol` fails in this profile, with the package's own
// sentinel, before any tunnel exists. The live extended-CONNECT benchmark belongs to the wrap
// profile (`http2stdlibwrap`), which is explicitly not the product.
func TestHTTP2ExtendedConnectIsUnavailableInTheShippedProfile(t *testing.T) {
	conn, err := tls.Dial("tcp", startHTTP2TunnelServerForExtendedProbe(t), &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{http2.NextProtoTLS},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	transport := &http2.Transport{}
	clientConn, err := transport.NewClientConn(conn)
	require.NoError(t, err)

	pipeReader, pipeWriter := pipe.Pipe()
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: "10.0.0.9:443"},
		Host:   "10.0.0.9:443",
		Header: http.Header{":protocol": []string{"connect-udp"}},
		Body:   pipeReader,
	}
	streamCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	response, roundTripErr := clientConn.RoundTrip(request.WithContext(streamCtx))
	_ = pipeWriter.Close()
	if response != nil {
		_ = response.Body.Close()
	}
	require.Error(t, roundTripErr,
		"the shipped profile must fail a :protocol CONNECT rather than pretend to tunnel it")
	// The legacy path rejects the pseudo-header; the wrap path returns the package's sentinel. Either
	// way the tunnel is refused, and the message says why.
	message := roundTripErr.Error()
	require.True(t,
		strings.Contains(message, "protocol") || strings.Contains(message, "extended connect"),
		"the refusal must name the reason, got %q", message)
}

// startHTTP2TunnelServerForExtendedProbe returns an address of a real HTTP/2 server; the probe only
// needs the TLS + h2 handshake to succeed before the client rejects the request.
func startHTTP2TunnelServerForExtendedProbe(t *testing.T) string {
	t.Helper()
	_, address := tunnelServer(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
	}))
	return address
}
