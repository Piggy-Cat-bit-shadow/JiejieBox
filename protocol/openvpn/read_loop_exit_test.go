package openvpn

// The read loop's bounded exit (audit G7 / P1-L04).
//
// # What was missing
//
// `readLoop` returns only when `ReadDataPackets` fails with a closed/cancelled error, and there was
// no test at all proving that a Close or a cancelled context actually reaches the read parked in the
// client. The Scope layer was covered (teardown joins the loop group); the component inside it was
// not. A silent server is the shape that matters: the handshake never completes and no data packet
// ever arrives, so the loop waits on exactly the path that has no deadline of its own.
//
// The server below accepts the connection and then never writes a byte - not a TLS record, not a
// reset. The assertion is the acceptance: after Close/cancel the loop returns inside one second and
// the goroutines it and the client created are gone.

import (
	"context"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"

	"github.com/stretchr/testify/require"
)

// silentReadLoopDevice is the device the endpoint writes decapsulated packets to. The test never
// delivers a packet (the server is silent), so the embedded nil device must not be reached; if the
// loop ever calls it, the panic names the wrong behaviour immediately.
type silentReadLoopDevice struct {
	device.Device
}

// startSilentTCPServer accepts every connection and reads it to EOF without ever writing. The
// returned channel reports the first accepted connection, so a test can tell "the client is parked
// on a live connection" apart from "the client never dialed".
func startSilentTCPServer(t *testing.T) (address string, accepted <-chan struct{}, stop func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	firstAccepted := make(chan struct{}, 1)
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			select {
			case firstAccepted <- struct{}{}:
			default:
			}
			go func(conn net.Conn) {
				// Silent and half-dead from the client's perspective: the socket stays open, the
				// peer reads, and nothing is ever written.
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
			}(conn)
		}
	}()
	return listener.Addr().String(), firstAccepted, func() {
		_ = listener.Close()
		<-serverDone
	}
}

// TestTheReadLoopReturnsWhenTheClientIsClosed is the G7 acceptance.
func TestTheReadLoopReturnsWhenTheClientIsClosed(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()
	address, accepted, stopServer := startSilentTCPServer(t)
	defer stopServer()
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := net.LookupPort("tcp", portText)
	require.NoError(t, err)

	trustAnchor, _ := serverTLSMaterial(t)
	endpoint, err := NewClientEndpoint(endpointTestContext(), nil, log.NewNOPFactory().Logger(), "client",
		option.OpenVPNClientEndpointOptions{
			ServerOptions: option.ServerOptions{Server: host, ServerPort: uint16(port)},
			Network:       "tcp",
			TLS:           &option.OpenVPNOutboundTLSOptions{Certificate: trustAnchor},
		})
	require.NoError(t, err)
	clientEndpoint, isClientEndpoint := endpoint.(*ClientEndpoint)
	require.True(t, isClientEndpoint)
	clientEndpoint.device = &silentReadLoopDevice{}

	require.NoError(t, clientEndpoint.client.Start())

	loopContext, cancelLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		clientEndpoint.readLoop(loopContext)
	}()

	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the client never dialed the silent server, so the read loop is not on the path under test")
	}
	// Let ReadDataPackets park on the (never-answering) session.
	time.Sleep(100 * time.Millisecond)

	startedAt := time.Now()
	require.NoError(t, clientEndpoint.client.Close())
	cancelLoop()
	select {
	case <-loopDone:
		t.Logf("readLoop returned %s after Close/cancel", time.Since(startedAt))
	case <-time.After(time.Second):
		t.Fatal("readLoop did not return within 1s of Close/cancel against a silent server")
	}

	stopServer()
	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+2
	}, 3*time.Second, 20*time.Millisecond,
		"the closed client left goroutines behind (baseline %d, now %d)", baselineGoroutines, runtime.NumGoroutine())
}

// TestTheReadLoopReturnsWhenTheContextIsCancelled is the other half of the acceptance: the loop's
// exit must not depend on the client's own Close having run first. Production cancels the scope
// context on teardown, and a loop that ignored ctx would keep a dead session's packets flowing.
func TestTheReadLoopReturnsWhenTheContextIsCancelled(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()
	address, accepted, stopServer := startSilentTCPServer(t)
	defer stopServer()
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := net.LookupPort("tcp", portText)
	require.NoError(t, err)

	trustAnchor, _ := serverTLSMaterial(t)
	endpoint, err := NewClientEndpoint(endpointTestContext(), nil, log.NewNOPFactory().Logger(), "client-cancel",
		option.OpenVPNClientEndpointOptions{
			ServerOptions: option.ServerOptions{Server: host, ServerPort: uint16(port)},
			Network:       "tcp",
			TLS:           &option.OpenVPNOutboundTLSOptions{Certificate: trustAnchor},
		})
	require.NoError(t, err)
	clientEndpoint, isClientEndpoint := endpoint.(*ClientEndpoint)
	require.True(t, isClientEndpoint)
	clientEndpoint.device = &silentReadLoopDevice{}
	require.NoError(t, clientEndpoint.client.Start())
	t.Cleanup(func() { _ = clientEndpoint.client.Close() })

	loopContext, cancelLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		clientEndpoint.readLoop(loopContext)
	}()

	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the client never dialed the silent server")
	}
	time.Sleep(100 * time.Millisecond)

	startedAt := time.Now()
	cancelLoop()
	select {
	case <-loopDone:
		t.Logf("readLoop returned %s after ctx cancellation", time.Since(startedAt))
	case <-time.After(time.Second):
		t.Fatal("readLoop did not return within 1s of ctx cancellation against a silent server")
	}

	require.NoError(t, clientEndpoint.client.Close())
	stopServer()
	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+2
	}, 3*time.Second, 20*time.Millisecond,
		"the cancelled loop left goroutines behind (baseline %d, now %d)", baselineGoroutines, runtime.NumGoroutine())
}
