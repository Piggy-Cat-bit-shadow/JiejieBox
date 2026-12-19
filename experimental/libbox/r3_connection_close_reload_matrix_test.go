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
