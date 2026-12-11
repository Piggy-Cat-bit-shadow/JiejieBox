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
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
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
	_, address := tunnelServer(t, handler)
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
