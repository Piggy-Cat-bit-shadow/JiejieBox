//go:build with_clash_api

package libbox

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing/service/filemanager"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

// TestCommandClientCloseConnectionsDrainsLiveTrafficAndSameBoxAcceptsAgain is a host regression
// for RES-02/R1-R4 / LIFE-01/R3-R4: a live tracked connection is held when the real libbox command
// client issues CloseAllConnections over real gRPC. The RPC completes, the traffic manager's live
// registry drains, and the same Box can still track a new flow afterwards. This covers the direct
// registry path only; a held snapshot/callback delivery and delayed old-subscription callback
// remain separate scenarios (and true FFI/UI lifetimes are device-verified).
func TestCommandClientCloseConnectionsDrainsLiveTrafficAndSameBoxAcceptsAgain(t *testing.T) {
	service, manager := startSilentTailDaemon(t)
	address := bridgeTestServer(t, func(server *grpc.Server) { daemon.RegisterStartedServiceServer(server, service) })
	handler := newPausingHandler(NewConnections())
	client := NewCommandClient(handler, CommandClientOptions{})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))

	appConn, proxyConn := net.Pipe()
	outbound := testOutbound{}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}, Domain: "before-close.example"}
	tracked := manager.RoutedConnection(context.Background(), proxyConn, metadata, nil, outbound)
	require.NotNil(t, tracked)
	require.Equal(t, 1, manager.ConnectionsLen(), "the live connection must be in the tracked registry")
	before := manager.Connections()
	require.Len(t, before, 1)
	require.NotEmpty(t, before[0].ID.String())
	activeBefore := before[0].ID.String()

	// Hold the application end open while asking the real client RPC to close every connection.
	// The traffic manager's live registry must converge to empty.
	require.NoError(t, client.CloseConnections())
	require.Eventually(t, func() bool { return manager.ConnectionsLen() == 0 }, 5*time.Second, time.Millisecond,
		"CloseConnections returned without draining the real traffic manager")
	for _, live := range manager.Connections() {
		t.Fatalf("active row %s survived CloseConnections", live.ID.String())
	}
	if _, readErr := appConn.Read(make([]byte, 1)); readErr == nil {
		t.Fatal("the application connection unexpectedly stayed usable after CloseConnections")
	}
	_ = appConn.Close()
	_ = tracked.Close()
	_ = proxyConn.Close()

	// Same Box still accepts a new tracked flow: closing connections is not CloseService/terminal.
	newApp, newProxy := net.Pipe()
	newTracked := manager.RoutedConnection(context.Background(), newProxy, adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}, Domain: "after-close.example"}, nil, outbound)
	require.NotNil(t, newTracked)
	require.Equal(t, 1, manager.ConnectionsLen())
	after := manager.Connections()
	require.Len(t, after, 1)
	require.NotEqual(t, activeBefore, after[0].ID.String(), "the new flow must be a distinct generation/ID")
	require.NotNil(t, service.Instance(), "CloseConnections must keep the same Box running")
	_ = newTracked.Close()
	_ = newApp.Close()
	_ = newProxy.Close()
}

// TestCommandClientCloseConnectionsWhileSubscriberCallbackBlockedConverges holds the real
// connection-event subscriber inside its first callback. While it is blocked, a real tracked flow
// is closed by CommandClient.CloseConnections over gRPC. Only after the RPC and server registry have
// drained is the old callback released: the consumer must then converge to no Active row and one
// Closed row, and the same Box must still accept a new flow. (No claim about UI-native refs.)
func TestCommandClientCloseConnectionsWhileSubscriberCallbackBlockedConverges(t *testing.T) {
	service, manager := startSilentTailDaemon(t)
	address := bridgeTestServer(t, func(server *grpc.Server) { daemon.RegisterStartedServiceServer(server, service) })
	connections := NewConnections()
	handler := newPausingHandler(connections)
	options := CommandClientOptions{Commands: []int32{CommandConnections}}
	client := NewCommandClient(handler, options)
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))
	select {
	case <-handler.firstBatch:
	case <-time.After(10 * time.Second):
		t.Fatal("the client never received the baseline")
	}

	appConn, proxyConn := net.Pipe()
	outbound := testOutbound{}
	tracked := manager.RoutedConnection(context.Background(), proxyConn, adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}, Domain: "blocked-callback.example"}, nil, outbound)
	require.NotNil(t, tracked)
	require.Equal(t, 1, manager.ConnectionsLen())
	before := manager.Connections()
	require.Len(t, before, 1)
	oldID := before[0].ID.String()

	rpcDone := make(chan error, 1)
	go func() { rpcDone <- client.CloseConnections() }()
	select {
	case rpcErr := <-rpcDone:
		require.NoError(t, rpcErr, "CloseConnections RPC must complete while the event callback is blocked")
	case <-time.After(10 * time.Second):
		t.Fatal("CloseConnections RPC waited behind the blocked event callback")
	}
	require.Eventually(t, func() bool { return manager.ConnectionsLen() == 0 }, 5*time.Second, time.Millisecond)
	require.NotNil(t, service.Instance(), "the Box must remain running while its subscriber callback is held")

	// Release the pre-close delivery. The old Active batch is applied before the Closed update;
	// the production convergence path must end with no active row and a closed row for the same ID.
	handler.releaseFirst()
	require.Eventually(t, func() bool {
		activeIDs, _ := rowsByState(connections, ConnectionStateActive)
		closedIDs, _ := rowsByState(connections, ConnectionStateClosed)
		return len(activeIDs) == 0 && len(closedIDs) == 1 && closedIDs[0] == oldID
	}, 15*time.Second, 10*time.Millisecond, "connection table did not converge after releasing the blocked callback")
	_ = appConn.Close()
	_ = tracked.Close()
	_ = proxyConn.Close()

	newApp, newProxy := net.Pipe()
	newTracked := manager.RoutedConnection(context.Background(), newProxy, adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}, Domain: "same-box-after-blocked-callback.example"}, nil, outbound)
	require.NotNil(t, newTracked)
	require.Equal(t, 1, manager.ConnectionsLen())
	newMeta := manager.Connections()
	require.Len(t, newMeta, 1)
	require.NotEqual(t, oldID, newMeta[0].ID.String())
	_ = newTracked.Close()
	_ = newApp.Close()
	_ = newProxy.Close()
}

type reloadBatchGateHandler struct {
	*pausingHandler
	calls         atomic.Int32
	parkedBatch   *ConnectionEvents
	entered       chan struct{}
	secondApplied chan struct{}
	secondOnce    sync.Once
	releaseOnce   sync.Once
	releaseCh     chan struct{}
	instanceMu    sync.Mutex
	lastInstance  string
	disconnected  atomic.Int32
}

func newReloadBatchGateHandler(connections *Connections) *reloadBatchGateHandler {
	return &reloadBatchGateHandler{pausingHandler: newPausingHandler(connections), entered: make(chan struct{}), secondApplied: make(chan struct{}), releaseCh: make(chan struct{})}
}
func (h *reloadBatchGateHandler) WriteConnectionEvents(events *ConnectionEvents) {
	h.instanceMu.Lock()
	h.lastInstance = events.InstanceId
	h.instanceMu.Unlock()
	call := h.calls.Add(1)
	if call == 2 {
		h.parkedBatch = events
		close(h.entered)
		<-h.releaseCh
	}
	h.connections.ApplyEvents(events)
	if call == 2 {
		h.secondOnce.Do(func() { close(h.secondApplied) })
	}
}
func (h *reloadBatchGateHandler) releaseOld() { h.releaseOnce.Do(func() { close(h.releaseCh) }) }
func (h *reloadBatchGateHandler) instance() string {
	h.instanceMu.Lock()
	defer h.instanceMu.Unlock()
	return h.lastInstance
}
func (h *reloadBatchGateHandler) Disconnected(string) { h.disconnected.Add(1) }

// TestBlockedOldSubscriptionAfterRealReloadCannotRollbackNewSnapshot pins the remaining real
// combination over a real StartedService/Box/gRPC/CommandClient. The old subscription's active
// batch is parked inside the consumer; a real reload creates a new instance/traffic manager and a
// fresh subscription delivers its Reset snapshot. Only then is the old batch released; it must not
// roll the connection table back and the stale stream termination must not be attributed as a
// failure of the current subscription.
func TestBlockedOldSubscriptionAfterRealReloadCannotRollbackNewSnapshot(t *testing.T) {
	service, manager := startSilentTailDaemon(t)
	address := bridgeTestServer(t, func(server *grpc.Server) { daemon.RegisterStartedServiceServer(server, service) })
	connections := NewConnections()
	handler := newReloadBatchGateHandler(connections)
	t.Cleanup(handler.releaseOld)
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandConnections}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))
	require.Eventually(t, func() bool { return handler.instance() != "" }, 5*time.Second, time.Millisecond)
	oldInstance := handler.instance()

	appConn, proxyConn := net.Pipe()
	outbound := testOutbound{}
	tracked := manager.RoutedConnection(context.Background(), proxyConn, adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}, Domain: "old-generation.example"}, nil, outbound)
	require.NotNil(t, tracked)
	select {
	case <-handler.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("old subscription active batch never reached blocked consumer")
	}
	oldMeta := manager.Connections()
	require.Len(t, oldMeta, 1)
	oldID := oldMeta[0].ID.String()
	require.Equal(t, oldInstance, handler.parkedBatch.InstanceId)
	require.True(t, slices.ContainsFunc(handler.parkedBatch.events, func(event *ConnectionEvent) bool {
		return event.ID == oldID && event.Type == ConnectionEventNew
	}), "the held batch must introduce the actual old flow")

	// Real reload while the old active callback is parked.
	require.NoError(t, service.StartOrReloadService(context.Background(), `{"log":{"level":"error"},"experimental":{"clash_api":{}}}`, nil))
	newInstance := service.ServiceIdentity().InstanceID
	require.NotEmpty(t, newInstance)
	require.NoError(t, client.connect(dialTestServer(address)))
	require.Eventually(t, func() bool {
		connections.access.Lock()
		defer connections.access.Unlock()
		return connections.activeInstanceID == newInstance
	},
		10*time.Second, time.Millisecond, "new subscription's Reset snapshot was not delivered")
	require.NotEqual(t, oldInstance, newInstance)

	// The new Reset snapshot has already been applied. Release the pre-reload Active batch now.
	handler.releaseOld()
	select {
	case <-handler.secondApplied:
	case <-time.After(5 * time.Second):
		t.Fatal("released old callback never returned from ApplyEvents")
	}
	for _, id := range connectionSnapshotIDs(t, connections) {
		require.NotEqual(t, oldID, id, "old subscription batch rolled the table back after reload")
	}
	connections.access.Lock()
	appliedInstance := connections.activeInstanceID
	connections.access.Unlock()
	require.Equal(t, newInstance, appliedInstance, "the applied snapshot must remain current after old callback resumes")
	require.NotNil(t, service.Instance(), "the new Box remains running")
	newManager := service.Instance().TrafficManager()
	require.NotNil(t, newManager)
	require.NotSame(t, manager, newManager, "reload must install a new generation traffic manager")
	_ = tracked.Close()
	_ = proxyConn.Close()
	_ = appConn.Close()

	newApp, newProxy := net.Pipe()
	newTracked := newManager.RoutedConnection(context.Background(), newProxy, adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}, Domain: "new-generation.example"}, nil, outbound)
	require.NotNil(t, newTracked)
	require.Equal(t, 1, len(newManager.Connections()))
	newID := newManager.Connections()[0].ID.String()
	require.Eventually(t, func() bool {
		for _, id := range connectionSnapshotIDs(t, connections) {
			if id == newID {
				return true
			}
		}
		return false
	}, 10*time.Second, 5*time.Millisecond, "new subscription did not receive the new-generation flow")
	_ = newTracked.Close()
	_ = newApp.Close()
	_ = newProxy.Close()
}

func TestSameBoxAfterCloseConnectionsCarriesBytesThroughRealSocksEntry(t *testing.T) {
	echoListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer echoListener.Close()
	go func() {
		for {
			c, e := echoListener.Accept()
			if e != nil {
				return
			}
			go func(conn net.Conn) { defer conn.Close(); _, _ = io.Copy(conn, conn) }(c)
		}
	}()
	reserve, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	socksPort := reserve.Addr().(*net.TCPAddr).Port
	reserve.Close()
	dir, err := os.MkdirTemp("", "libbox-socks-e2e-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	ctx := filemanager.WithDefault(include.Context(context.Background()), dir, dir, -1, -1)
	service := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)
	config := fmt.Sprintf(`{"log":{"level":"error"},"inbounds":[{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"direct"}],"route":{"final":"direct"},"experimental":{"clash_api":{}}}`, socksPort)
	require.NoError(t, service.StartOrReloadService(context.Background(), config, nil))
	address := bridgeTestServer(t, func(server *grpc.Server) { daemon.RegisterStartedServiceServer(server, service) })
	client := NewCommandClient(newPausingHandler(NewConnections()), CommandClientOptions{})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))
	require.NoError(t, client.CloseConnections())

	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", socksPort))
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.Write([]byte{5, 1, 0})
	require.NoError(t, err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(conn, greeting)
	require.NoError(t, err)
	require.Equal(t, []byte{5, 0}, greeting)
	echoPort := echoListener.Addr().(*net.TCPAddr).Port
	request := []byte{5, 1, 0, 1, 127, 0, 0, 1, 0, 0}
	binary.BigEndian.PutUint16(request[8:], uint16(echoPort))
	_, err = conn.Write(request)
	require.NoError(t, err)
	response := make([]byte, 10)
	_, err = io.ReadFull(conn, response)
	require.NoError(t, err)
	require.Equal(t, byte(0), response[1])
	payload := []byte("real-byte-roundtrip-after-close")
	_, err = conn.Write(payload)
	require.NoError(t, err)
	echoed := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echoed)
	require.NoError(t, err)
	require.Equal(t, payload, echoed)
	require.GreaterOrEqual(t, service.Instance().TrafficManager().ConnectionsLen(), 1)
	require.NotNil(t, service.Instance())
}
