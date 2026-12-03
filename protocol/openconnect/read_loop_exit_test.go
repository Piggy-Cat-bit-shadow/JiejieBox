package openconnect

// The read loop's bounded exit (audit G7 / P1-L04).
//
// # What was missing
//
// `readLoop` returns only when `ReadDataPackets` fails with a closed/cancelled error, and there was
// no test at all proving that a Close or a cancelled context actually reaches the read parked in the
// client. The Scope layer was covered (teardown joins the loop group); the component inside it was
// not. A silent server is the shape that matters: the HTTP exchange never completes and no data
// packet ever arrives, so the loop waits on exactly the path that has no deadline of its own.
//
// The server below accepts the connection and then never writes a byte. The assertion is the
// acceptance: after Close/cancel the loop returns inside one second and the goroutines it and the
// client created are gone.

import (
	"context"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"

	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// openConnectReadLoopNetworkManager supplies the services the endpoint constructor reads. It
// answers the methods dialer.NewDefault reaches rather than leaving them to the embedded nil: a
// double that panics on the method under test reports the fixture instead of the code.
type openConnectReadLoopNetworkManager struct {
	adapter.NetworkManager
	interfaceFinder  control.InterfaceFinder
	defaultOptions   adapter.NetworkOptions
	protectFunc      control.Func
	autoDetectFunc   control.Func
	redirectMarkFunc control.Func
}

func (m *openConnectReadLoopNetworkManager) InterfaceFinder() control.InterfaceFinder {
	if m.interfaceFinder == nil {
		m.interfaceFinder = control.NewDefaultInterfaceFinder()
	}
	return m.interfaceFinder
}

func (m *openConnectReadLoopNetworkManager) DefaultOptions() adapter.NetworkOptions {
	return m.defaultOptions
}

func (m *openConnectReadLoopNetworkManager) AutoDetectInterface() bool { return false }

func (m *openConnectReadLoopNetworkManager) ProtectFunc() control.Func { return m.protectFunc }

func (m *openConnectReadLoopNetworkManager) AutoDetectInterfaceFunc() control.Func {
	return m.autoDetectFunc
}

func (m *openConnectReadLoopNetworkManager) AutoRedirectOutputMark() uint32 { return 0 }

func (m *openConnectReadLoopNetworkManager) AutoRedirectOutputMarkFunc() control.Func {
	return m.redirectMarkFunc
}

func openConnectReadLoopContext() context.Context {
	return service.ContextWith[adapter.NetworkManager](context.Background(), &openConnectReadLoopNetworkManager{})
}

// silentReadLoopDevice is the device the endpoint writes decapsulated packets to. The server is
// silent, so the embedded nil device must not be reached.
type silentReadLoopDevice struct {
	device.Device
}

// startSilentTCPServer accepts every connection and reads it to EOF without ever writing.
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

func newReadLoopEndpoint(t *testing.T, tag string, serverAddress string) *Endpoint {
	t.Helper()
	rawEndpoint, err := NewEndpoint(openConnectReadLoopContext(), nil, log.NewNOPFactory().Logger(), tag,
		option.OpenConnectEndpointOptions{
			Server: "https://" + serverAddress,
			TLS:    option.OpenConnectTLSOptions{Insecure: true},
		})
	require.NoError(t, err)
	endpoint, isEndpoint := rawEndpoint.(*Endpoint)
	require.True(t, isEndpoint)
	endpoint.device = &silentReadLoopDevice{}
	return endpoint
}

// TestTheReadLoopReturnsWhenTheClientIsClosed is the G7 acceptance.
func TestTheReadLoopReturnsWhenTheClientIsClosed(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()
	address, accepted, stopServer := startSilentTCPServer(t)
	defer stopServer()
	endpoint := newReadLoopEndpoint(t, "oc-close", address)

	require.NoError(t, endpoint.client.Start())

	loopContext, cancelLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		endpoint.readLoop(loopContext)
	}()

	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the client never dialed the silent server, so the read loop is not on the path under test")
	}
	time.Sleep(100 * time.Millisecond)

	startedAt := time.Now()
	require.NoError(t, endpoint.client.Close())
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

// TestTheReadLoopReturnsWhenTheContextIsCancelled is the other half: the loop's exit must not
// depend on the client's own Close having run first.
func TestTheReadLoopReturnsWhenTheContextIsCancelled(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()
	address, accepted, stopServer := startSilentTCPServer(t)
	defer stopServer()
	endpoint := newReadLoopEndpoint(t, "oc-cancel", address)
	require.NoError(t, endpoint.client.Start())
	t.Cleanup(func() { _ = endpoint.client.Close() })

	loopContext, cancelLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		endpoint.readLoop(loopContext)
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

	require.NoError(t, endpoint.client.Close())
	stopServer()
	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+2
	}, 3*time.Second, 20*time.Millisecond,
		"the cancelled loop left goroutines behind (baseline %d, now %d)", baselineGoroutines, runtime.NumGoroutine())
}
