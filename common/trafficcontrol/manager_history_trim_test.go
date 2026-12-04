package trafficcontrol

// The operation behind the memory pass, asserted where it is implemented.
//
// route/trim_releases_connection_history_test.go proves the production CHAIN: a pressure
// notification reaches Manager through NetworkManager.TrimMemory and the router's tracker registry.
// This file proves the promises the pass relies on once it arrives: only CLOSED records go, the
// cumulative totals survive the fold, and nothing is published.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// addClosedTestConnection closes one tracked connection that carries a small upload, so a trimmed
// record has accounting worth preserving.
func addClosedTestConnection(t *testing.T, manager *Manager, metadata adapter.InboundContext, outbound adapter.Outbound) {
	t.Helper()
	tracked := manager.RoutedConnection(context.Background(), reachabilityConn{}, metadata, nil, outbound)
	_, err := tracked.Write([]byte("payload"))
	require.NoError(t, err)
	require.NoError(t, tracked.Close())
}

func TestTrimConnectionHistoryDropsOnlyTheClosedWindow(t *testing.T) {
	manager := NewManager()
	outbound := &reachabilityOutbound{tag: "proxy"}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}

	for range closedConnectionsLimit + 200 {
		addClosedTestConnection(t, manager, metadata, outbound)
	}
	live := manager.RoutedConnection(context.Background(), reachabilityConn{}, metadata, nil, outbound)
	require.Len(t, manager.ClosedConnections(), closedConnectionsLimit)
	uploadBefore, downloadBefore := manager.Total()

	manager.TrimConnectionHistory()

	require.Zero(t, len(manager.ClosedConnections()), "the closed window survived the trim")
	require.Equal(t, 1, manager.ConnectionsLen(), "the trim dropped a live connection")
	// The totals are cumulative, not a property of the retained window: the records may go, the
	// accounting may not.
	uploadAfter, downloadAfter := manager.Total()
	require.Equal(t, uploadBefore, uploadAfter, "the trim lost upload accounting")
	require.Equal(t, downloadBefore, downloadAfter, "the trim lost download accounting")

	require.NoError(t, live.Close())
}

func TestTrimConnectionHistoryPublishesNoEvents(t *testing.T) {
	manager := NewManager()
	subscription, _, err := manager.SubscribeEvents()
	require.NoError(t, err)
	defer manager.UnSubscribeEvents(subscription)
	outbound := &reachabilityOutbound{tag: "proxy"}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}

	for range 2 {
		addClosedTestConnection(t, manager, metadata, outbound)
	}
	live := manager.RoutedConnection(context.Background(), reachabilityConn{}, metadata, nil, outbound)
	// Two joined-and-closed (New + Closed each) and one live join.
	for range 5 {
		<-subscription
	}
	_, err = live.Write([]byte("payload"))
	require.NoError(t, err)

	manager.TrimConnectionHistory()

	// The closed event was published when the connection left. A trim that published anything would
	// make a control plane resynchronise over a memory action, and a Closed event for a record the
	// consumer already knows about is exactly the "duplicate close row" the event protocol forbids.
	select {
	case event := <-subscription:
		t.Fatalf("the trim published a connection event (type=%d)", event.Type)
	default:
	}
	require.Equal(t, 1, manager.ConnectionsLen())

	require.NoError(t, live.Close())
}
