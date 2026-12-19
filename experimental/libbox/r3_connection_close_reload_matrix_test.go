//go:build with_clash_api

package libbox

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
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
