//go:build with_quic

package masque

// Real H3 loopback counterpart of lifecycle_admission_test.go: a session that already published
// Ready is held inside a later synchronous UpdateConfiguration while its owner restarts it. The
// loop cannot clear c.current until the handler returns, which makes the revocation window
// deterministic instead of a microsecond race.

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/uploadbudget"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

func TestRestartRevokesReadyWhileAnOldConfigurationHandlerStillRuns(t *testing.T) {
	setMASQUESetupTimeout(t, 5*time.Second)
	dnsCapsule := setupTestDNSCapsuleBytes(t)
	trigger := make(chan struct{})
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
			select {
			case <-trigger:
			case <-request.Context().Done():
				return
			}
			_ = writeSetupBytes(writer, dnsCapsule)
		}
		<-request.Context().Done()
	})
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	var once sync.Once
	handler := &setupTestConfigurationHandler{}
	handler.hook = func(call int, configuration Configuration) error {
		if call == 2 {
			once.Do(func() { close(entered) })
			<-release
		}
		return nil
	}
	client, _ := newSetupTestClient(t, peer.address, handler, nil)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.True(t, client.Ready())
	old := setupTestCurrent(client)
	require.NotNil(t, old)

	close(trigger)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the post-Ready configuration handler was never entered")
	}

	client.RestartSession()
	// The old run() is still blocked in the handler, so c.current and its published Ready snapshot
	// are exactly what they would be during the real cancellation window.
	require.Same(t, old, setupTestCurrent(client))
	require.Error(t, old.ctx.Err())
	require.False(t, client.Ready(), "RestartSession left the cancelled generation visible as ready")
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelShort()
	require.ErrorIs(t, client.WaitReady(shortCtx), context.DeadlineExceeded,
		"WaitReady accepted a generation RestartSession had already cancelled")
	before := client.datagramsDroppedNoSession.Load()
	require.NoError(t, client.WritePacketBuffers([]*buf.Buffer{buf.NewSize(64)}, false))
	require.Equal(t, before+1, client.datagramsDroppedNoSession.Load(),
		"the cancelled generation admitted a business packet")

}

func TestSuspendRevokesWaitReadyWhileAnOldConfigurationHandlerStillRuns(t *testing.T) {
	setMASQUESetupTimeout(t, 5*time.Second)
	dnsCapsule := setupTestDNSCapsuleBytes(t)
	trigger := make(chan struct{})
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
			select {
			case <-trigger:
			case <-request.Context().Done():
				return
			}
			_ = writeSetupBytes(writer, dnsCapsule)
		}
		<-request.Context().Done()
	})
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	var once sync.Once
	handler := &setupTestConfigurationHandler{}
	handler.hook = func(call int, configuration Configuration) error {
		if call == 2 {
			once.Do(func() { close(entered) })
			<-release
		}
		return nil
	}
	client, _ := newSetupTestClient(t, peer.address, handler, nil)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	old := setupTestCurrent(client)
	require.NotNil(t, old)

	close(trigger)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the post-Ready configuration handler was never entered")
	}

	client.Suspend()
	require.Same(t, old, setupTestCurrent(client))
	require.False(t, client.Ready(), "Suspend left the cancelled generation visible as ready")
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelShort()
	require.ErrorIs(t, client.WaitReady(shortCtx), context.DeadlineExceeded,
		"WaitReady accepted a generation Suspend had already cancelled")

}

type blockingInboundHandler struct {
	access  sync.Mutex
	configs int
	inbound int
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (h *blockingInboundHandler) UpdateConfiguration(configuration Configuration) error {
	h.access.Lock()
	h.configs++
	h.access.Unlock()
	return nil
}

func (h *blockingInboundHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.access.Lock()
	h.inbound++
	h.access.Unlock()
	h.once.Do(func() {
		close(h.entered)
		<-h.release
	})
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *blockingInboundHandler) FrontHeadroom() int { return PacketHeadroom }

func newAdmissionClientWithHandler(t *testing.T, peerAddress string, handler ClientHandler, budget *uploadbudget.Budget) *Client {
	t.Helper()
	logger := log.NewNOPFactory().NewLogger("lifecycle-admission-client")
	host, portText, err := net.SplitHostPort(peerAddress)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), logger, e2eUDPDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	client, err := NewClient(ClientOptions{
		Context:      t.Context(),
		Logger:       logger,
		HTTPClient:   httpClient,
		Path:         "/",
		Handler:      handler,
		UploadBudget: budget,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = client.Close()
		_ = httpClient.Close()
	})
	client.Start()
	return client
}

func TestRetiredSessionDoesNotDeliverLateRepliesToTheSharedHandler(t *testing.T) {
	setMASQUESetupTimeout(t, 5*time.Second)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, newRouteCapsule([]AddressRange{{
				Start: netip.MustParseAddr("10.77.0.0"),
				End:   netip.MustParseAddr("10.77.0.255"),
			}}))
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		} else {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.3"))
		}
		<-request.Context().Done()
	})
	handler := &blockingInboundHandler{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	budget := uploadbudget.New(64)
	client := newAdmissionClientWithHandler(t, peer.address, handler, budget)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	old := setupTestCurrent(client)
	require.NotNil(t, old)
	require.True(t, old.loadState().configuration.RoutesAdvertised)

	// One routed packet occupies writePackets while a second, unrouted one becomes the ICMP reply
	// that WritePacketBuffers delivers through the shared handler after writePackets returns.
	routed := buildBenchIPv4Packet(64, 17, netip.MustParseAddr("10.77.0.2"), netip.MustParseAddr("10.77.0.5"))
	unrouted := buildBenchIPv4Packet(64, 17, netip.MustParseAddr("10.77.0.2"), netip.MustParseAddr("10.88.0.5"))
	packetBuffers := append(newBenchPacketBuffers(1, routed), newBenchPacketBuffers(1, unrouted)...)

	held, err := budget.Acquire(context.Background(), 64)
	require.NoError(t, err)
	defer held.Release()
	done := make(chan error, 1)
	before := client.datagramsFromDevice.Load()
	go func() {
		done <- client.WritePacketBuffers(packetBuffers, false)
	}()
	require.Eventually(t, func() bool { return client.datagramsFromDevice.Load() > before },
		2*time.Second, time.Millisecond)
	// writePackets has built its batch and is parked behind the test-held upload lease. This is the
	// real backpressure seam, so it also works for the H3 DATAGRAM path (which takes no session
	// write lock for a single datagram).
	require.Eventually(t, func() bool { return budget.Snapshot().Waiting == 1 },
		2*time.Second, time.Millisecond)

	client.RestartSession()
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(handler.release) }) }
	defer release()

	select {
	case <-handler.entered:
		// The reply handler is now blocked. Release the session loop: it is independent of this
		// writer goroutine, so the old generation can finish retiring while the reply still waits.
		require.Eventually(t, func() bool { return client.sessionsTerminated.Load() >= 1 },
			5*time.Second, time.Millisecond)
		release()
		<-done
		t.Errorf("the retired generation delivered inbound replies into the shared endpoint after retirement")
	case err := <-done:
		require.NoError(t, err)
		require.Zero(t, handler.inbound, "no retired-generation reply should reach the handler")
		select {
		case <-handler.entered:
			t.Fatal("the retired generation delivered replies just as WritePacketBuffers returned")
		default:
		}
	case <-time.After(5 * time.Second):
		release()
		t.Fatal("WritePacketBuffers did not return after the session restart")
	}
}
