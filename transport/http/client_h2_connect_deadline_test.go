package http

// R2-11 / LX SPEC 161 shape, HTTP/2 half.
//
// The H1 CONNECT exchange is bounded by C.TCPTimeout in Client.connect. The H2 exchange used to
// rely on the caller's context alone: with context.Background() a proxy that accepted the CONNECT
// and never answered parked RoundTrip forever. These tests pin the H2 exchange budget, that it
// starts only after the connection was acquired (a slow TLS dial is not charged to it), that it
// is disarmed on success (a live tunnel is not bounded), and that the caller's own cancellation
// or earlier deadline still wins.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// silentH2TunnelHandler accepts the CONNECT and never writes a response while the test lives.
func silentH2TunnelHandler(t *testing.T) (func(http.ResponseWriter, *http.Request), <-chan struct{}) {
	t.Helper()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	entered := make(chan struct{})
	var once sync.Once
	handler := func(writer http.ResponseWriter, request *http.Request) {
		once.Do(func() { close(entered) })
		select {
		case <-release:
		case <-request.Context().Done():
		}
	}
	return handler, entered
}

// TestH2ConnectExchangeToASilentProxyHasItsOwnDeadline is the red-before/green-after case.
func TestH2ConnectExchangeToASilentProxyHasItsOwnDeadline(t *testing.T) {
	handler, entered := silentH2TunnelHandler(t)
	_, address := startXnetTunnelServer(t, "127.0.0.1:0", testTLSConfig(t), handler)
	client := newConnectClientTo(t, address, nil)

	type dialResult struct {
		conn net.Conn
		err  error
	}
	done := make(chan dialResult, 1)
	started := time.Now()
	go func() {
		conn, err := client.DialContext(context.Background(), "tcp", testDestination())
		done <- dialResult{conn, err}
	}()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the CONNECT never reached the HTTP/2 proxy handler")
	}
	// The observation window is wider than the exchange budget, so "returned within the budget"
	// and "still blocked" are distinguishable without the test's own deadline deciding the result.
	select {
	case got := <-done:
		if got.conn != nil {
			_ = got.conn.Close()
		}
		require.Error(t, got.err, "a silent HTTP/2 proxy must produce an error, not a usable connection")
		require.ErrorIs(t, got.err, context.DeadlineExceeded,
			"the H2 CONNECT exchange must end on its own budget, not on a caller deadline")
		require.Less(t, time.Since(started), C.TCPTimeout+5*time.Second)
	case <-time.After(C.TCPTimeout + 5*time.Second):
		t.Fatal("the H2 CONNECT dial is still blocked 5s after the 15s exchange budget; roundTripHTTP2 has no exchange deadline of its own")
	}
}

// delayedReadConn delays the first Read, which is where the TLS server handshake starts.
type delayedReadConn struct {
	net.Conn
	delay time.Duration
	once  sync.Once
}

func (c *delayedReadConn) Read(p []byte) (int, error) {
	c.once.Do(func() { time.Sleep(c.delay) })
	return c.Conn.Read(p)
}

// startSlowHandshakeH2Server is startXnetTunnelServer with a TLS handshake slower than the
// exchange budget. Only the server side is delayed; the client's dial context has no deadline.
func startSlowHandshakeH2Server(t *testing.T, delay time.Duration, handler http.Handler) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	config := testTLSConfig(t)
	var (
		mu    sync.Mutex
		conns []net.Conn
	)
	t.Cleanup(func() {
		_ = listener.Close()
		mu.Lock()
		for _, conn := range conns {
			_ = conn.Close()
		}
		mu.Unlock()
	})
	go func() {
		for {
			raw, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			// The delay sits BELOW tls.Server, so it really delays the handshake: delaying the
			// outer tls.Conn.Read would only stall application reads after the handshake.
			tlsConn := tls.Server(&delayedReadConn{Conn: raw, delay: delay}, config)
			mu.Lock()
			conns = append(conns, tlsConn)
			mu.Unlock()
			go func() {
				defer tlsConn.Close()
				// ServeConn inspects ConnectionState, so the handshake must be complete first.
				if handshakeErr := tlsConn.Handshake(); handshakeErr != nil {
					return
				}
				(&http2.Server{}).ServeConn(tlsConn, &http2.ServeConnOpts{Handler: handler})
			}()
		}
	}()
	return listener.Addr().String()
}

// TestH2ConnectExchangeBudgetStartsAfterASlowDial: the exchange budget is armed around the
// CONNECT exchange, not around connection acquisition. A slow TLS handshake consumes its own
// time: 8s of handshake plus a 9s response delay (17s in total, past the 15s budget) must still
// yield a working tunnel, because the exchange itself waited only 9s.
func TestH2ConnectExchangeBudgetStartsAfterASlowDial(t *testing.T) {
	const handshakeDelay = 8 * time.Second
	const responseDelay = 9 * time.Second
	address := startSlowHandshakeH2Server(t, handshakeDelay, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(responseDelay)
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("slow"))
		writer.(http.Flusher).Flush()
	}))
	client := newConnectClientTo(t, address, nil)

	started := time.Now()
	tunnel, err := client.DialContext(context.Background(), "tcp", testDestination())
	elapsed := time.Since(started)
	require.NoError(t, err, "a slow (but successful) dial must not be cut by the CONNECT exchange budget")
	require.GreaterOrEqual(t, elapsed, handshakeDelay+responseDelay, "both server-side delays must really have happened")
	require.NotNil(t, tunnel)
	defer tunnel.Close()
	require.NoError(t, tunnel.SetReadDeadline(time.Now().Add(5*time.Second)))
	buffer := make([]byte, 4)
	_, err = io.ReadFull(tunnel, buffer)
	require.NoError(t, err)
	require.Equal(t, "slow", string(buffer))
}

// TestH2EstablishedTunnelOutlivesTheConnectExchangeBudget: after a successful response the
// stream is owned by the caller, not by the setup timer. Waiting past the budget and then using
// both directions must still work.
func TestH2EstablishedTunnelOutlivesTheConnectExchangeBudget(t *testing.T) {
	_, address := startXnetTunnelServer(t, "127.0.0.1:0", testTLSConfig(t), http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		buffer := make([]byte, 4)
		for {
			n, readErr := request.Body.Read(buffer)
			if n > 0 {
				if _, writeErr := writer.Write(buffer[:n]); writeErr != nil {
					return
				}
				writer.(http.Flusher).Flush()
			}
			if readErr != nil {
				return
			}
		}
	}))
	client := newConnectClientTo(t, address, nil)
	tunnel, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err)
	defer tunnel.Close()

	time.Sleep(C.TCPTimeout + 500*time.Millisecond)
	require.NoError(t, tunnel.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = tunnel.Write([]byte("ping"))
	require.NoError(t, err, "a live tunnel must remain writable after the exchange budget")
	buffer := make([]byte, 4)
	_, err = io.ReadFull(tunnel, buffer)
	require.NoError(t, err, "a live tunnel must remain readable after the exchange budget")
	require.Equal(t, "ping", string(buffer))
}

// TestH2ConnectExchangeStillHonoursCallerCancellation: the exchange budget is an upper bound,
// not a replacement for the caller's own context.
func TestH2ConnectExchangeStillHonoursCallerCancellation(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		handler, entered := silentH2TunnelHandler(t)
		_, address := startXnetTunnelServer(t, "127.0.0.1:0", testTLSConfig(t), handler)
		client := newConnectClientTo(t, address, nil)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			conn, err := client.DialContext(ctx, "tcp", testDestination())
			if conn != nil {
				_ = conn.Close()
			}
			done <- err
		}()
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the CONNECT never reached the HTTP/2 proxy handler")
		}
		cancel()
		select {
		case err := <-done:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(5 * time.Second):
			t.Fatal("caller cancellation did not end the H2 CONNECT exchange promptly")
		}
	})

	t.Run("earlier deadline", func(t *testing.T) {
		handler, entered := silentH2TunnelHandler(t)
		_, address := startXnetTunnelServer(t, "127.0.0.1:0", testTLSConfig(t), handler)
		client := newConnectClientTo(t, address, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			conn, err := client.DialContext(ctx, "tcp", testDestination())
			if conn != nil {
				_ = conn.Close()
			}
			done <- err
		}()
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the CONNECT never reached the HTTP/2 proxy handler")
		}
		select {
		case err := <-done:
			require.ErrorIs(t, err, context.DeadlineExceeded)
		case <-time.After(5 * time.Second):
			t.Fatal("the caller's earlier deadline did not end the H2 CONNECT exchange promptly")
		}
	})
}
