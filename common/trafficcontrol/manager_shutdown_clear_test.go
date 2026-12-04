package trafficcontrol

// The shutdown half of AM08's regression pair.
//
// Clear is registered directly on the box scope in Start (manager.go), and that is the ONLY lifetime
// the history was ever released on. Wiring the memory pass to the same operation must not move,
// weaken or duplicate this path: the scope still clears at close, still leaves the live set alone,
// and still keeps the traffic totals. A refactor that routed the trim through a private copy of the
// clearing body would make this test pass while the trim silently stopped folding totals - which is
// why the trim path's own test asserts the same totals rule.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

func TestShutdownScopeStillClearsClosedConnectionHistory(t *testing.T) {
	manager := NewManager()
	outbound := &reachabilityOutbound{tag: "proxy"}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}
	for range 2 {
		tracked := manager.RoutedConnection(context.Background(), reachabilityConn{}, metadata, nil, outbound)
		_, err := tracked.Write([]byte("payload"))
		require.NoError(t, err)
		require.NoError(t, tracked.Close())
	}
	live := manager.RoutedConnection(context.Background(), reachabilityConn{}, metadata, nil, outbound)
	require.Len(t, manager.ClosedConnections(), 2)
	uploadBefore, downloadBefore := manager.Total()

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	// Registering the cleanup must not run it: a Start that clears would wipe the history of every
	// box that is merely starting (a reload) while the control plane was still reading it.
	require.Len(t, manager.ClosedConnections(), 2, "Start cleared the history instead of registering it")

	require.NoError(t, scope.Close())

	require.Empty(t, manager.ClosedConnections(), "shutdown no longer clears the closed-connection history")
	require.Equal(t, 1, manager.ConnectionsLen(), "shutdown Clear dropped a live connection")
	uploadAfter, downloadAfter := manager.Total()
	require.Equal(t, uploadBefore, uploadAfter, "shutdown Clear lost upload accounting")
	require.Equal(t, downloadBefore, downloadAfter, "shutdown Clear lost download accounting")
	require.NoError(t, live.Close())
}
