package route

// The automatic-idle L2 pass (JJB-IOS-IDLE-01).
//
// NetworkManager.TrimMemory is the wider memory pass and, by design, also trims the
// closed-connection history window. An ordinary idle walk must not: history is a
// user-visible record. These tests pin the narrower TrimIdlePools capability to the
// history-free walk, the history retention, and the walk-level deferred budget request.

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	adapteroutbound "github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/stretchr/testify/require"
)

func TestTrimIdlePoolsPreservesConnectionHistory(t *testing.T) {
	manager := trafficcontrol.NewManager()
	outbound := &historyTrimOutbound{}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}

	for range 5 {
		tracked := manager.RoutedConnection(context.Background(), historyTrimConn{}, metadata, nil, outbound)
		_, err := tracked.Write([]byte("payload"))
		require.NoError(t, err)
		require.NoError(t, tracked.Close())
	}
	live := manager.RoutedConnection(context.Background(), historyTrimConn{}, metadata, nil, outbound)
	before := len(manager.ClosedConnections())
	require.Positive(t, before, "the fixture must retain closed history")
	uploadBefore, downloadBefore := manager.Total()

	router := &Router{}
	router.AppendTracker(manager)
	network := &NetworkManager{router: router}
	network.TrimIdlePools(context.Background())

	require.Equal(t, before, len(manager.ClosedConnections()),
		"the automatic idle pass cleared the closed-connection history window")
	require.Equal(t, 1, manager.ConnectionsLen(), "the idle pass closed a live connection")
	uploadAfter, downloadAfter := manager.Total()
	require.Equal(t, uploadBefore, uploadAfter)
	require.Equal(t, downloadBefore, downloadAfter)
	_ = live.Close()
}

// historyFreeRouter records which of the two L2 entry points the manager selected. The
// wider one is the history-clearing Router.TrimIdleResources; the automatic idle path
// must never call it.
type historyFreeRouter struct {
	adapter.Router
	trimResources atomic.Int32
	trimPools     atomic.Int32
}

func (r *historyFreeRouter) TrimIdleResources() { r.trimResources.Add(1) }
func (r *historyFreeRouter) TrimIdlePools()     { r.trimPools.Add(1) }

func TestTrimIdlePoolsUsesTheHistoryFreeRouterPath(t *testing.T) {
	router := &historyFreeRouter{}
	network := &NetworkManager{router: router}

	network.TrimIdlePools(context.Background())

	require.Equal(t, int32(1), router.trimPools.Load())
	require.Zero(t, router.trimResources.Load(),
		"an automatic idle pass must not use the history-clearing TrimIdleResources entry point")
}

type deferredRequestOutboundManager struct {
	adapter.OutboundManager
	calls atomic.Int32
	cause atomic.Int32
}

func (m *deferredRequestOutboundManager) RequestDeferredReclaim(_ context.Context, cause adapteroutbound.ReclaimCause) {
	m.calls.Add(1)
	m.cause.Store(int32(cause))
}

func TestTrimIdlePoolsRequestsOneWalkLevelDeferredSweep(t *testing.T) {
	requester := &deferredRequestOutboundManager{}
	network := &NetworkManager{
		router:   &historyFreeRouter{},
		outbound: requester,
		ctx:      context.Background(),
	}

	network.TrimIdlePools(context.Background())

	require.Equal(t, int32(1), requester.calls.Load(),
		"the walk boundary must request exactly one deferred sweep")
	require.Equal(t, int32(adapteroutbound.ReclaimCauseIdleWalk), requester.cause.Load())
}
