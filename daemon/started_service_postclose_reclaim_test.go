package daemon

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The explicit-close wiring on the daemon side.
//
// # What this pins, and what it does not
//
// It pins the PLUMBING: the request is sent after both close passes, through the captured
// instance's own context, to that instance's OOM policy and not to a replacement's. The policy
// itself (accepting only under the iOS NetworkExtension, and the pass it runs) is covered by
// service/oomkiller's tests; no iOS device or NetworkExtension is involved here, and the counter
// proves delivery rather than any real memory reclaimed.
//
// # The service is STARTED, not merely registered
//
// An earlier fixture registered the service and never called Start, so its timer was nil and the
// request could only prove "the call was delivered to this instance", not the lifecycle behaviour
// the C2 audit asked for: a stopped instance must refuse, and a restarted one must accept again.
// The fixture now starts the real service through a real Scope, and its cleanup closes it.

// newReclaimTestOOMService registers and STARTS a real OOM service in its own registry and returns
// the context that carries it, the scope that owns its lifecycle, and the way a Box instance's
// context does in production.
func newReclaimTestOOMService(t *testing.T) (context.Context, *oomkiller.Service, *adapter.Scope) {
	t.Helper()
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	created, err := oomkiller.NewService(ctx, log.NewNOPFactory().Logger(), "oomkiller", option.OOMKillerServiceOptions{
		// A memory budget selects a real timer policy on every platform; the point here is the
		// STARTED lifecycle, not which platform policy won.
		MemoryLimitOverride: 1 << 30,
	})
	require.NoError(t, err)
	reclaimService, isService := created.(*oomkiller.Service)
	require.True(t, isService, "NewService must return the concrete policy the daemon looks up")
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, reclaimService.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return ctx, reclaimService, scope
}

// closeAllProbeConnectionManager records when CloseAll ran and what the reclaim request counter was
// at that instant, which is how the ordering ("after both close passes") is observed.
type closeAllProbeConnectionManager struct {
	adapter.ConnectionManager
	reclaim         *oomkiller.Service
	calls           int
	requestsAtClose uint64
}

func (m *closeAllProbeConnectionManager) CloseAll() {
	m.calls++
	m.requestsAtClose = m.reclaim.PostCloseReclaimRequests()
}

func TestCloseAllConnectionsRequestsTheCapturedInstancesReclaim(t *testing.T) {
	ctxA, reclaimA, _ := newReclaimTestOOMService(t)
	ctxB, reclaimB, _ := newReclaimTestOOMService(t)
	probe := &closeAllProbeConnectionManager{reclaim: reclaimA}
	started := &StartedService{}
	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{ctx: ctxA, connectionManager: probe})
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, 1, probe.calls)
	require.Zero(t, probe.requestsAtClose,
		"the reclaim request must be sent after the connection close pass, not before it")
	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests())
	require.Zero(t, reclaimB.PostCloseReclaimRequests(), "another instance must not be notified")

	// Publish a replacement the way a reload does: the next close-all must reach the new instance's
	// policy and never re-use the retired one.
	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{ctx: ctxB})
	started.serviceAccess.Unlock()
	_, err = started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests(),
		"the retired instance's policy was notified by a call that captured its replacement")
	require.Equal(t, uint64(1), reclaimB.PostCloseReclaimRequests())
}

// The Native API's standalone-run path attaches an Instance rather than building a Box. It must
// carry a context the lookup can use, or the explicit pass would be silently absent there.
func TestCloseAllConnectionsRequestsReclaimOnAnAttachedInstance(t *testing.T) {
	ctx, reclaim, _ := newReclaimTestOOMService(t)
	started := &StartedService{}
	started.serviceAccess.Lock()
	started.setInstanceLocked(attachInstance(ctx))
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaim.PostCloseReclaimRequests())
}

// TestCloseAllConnectionsWithoutAnInstanceIsANoOp: a stop/reload boundary can leave the service
// with no instance, or an instance whose context was never set. The RPC must stay a no-op instead
// of panicking or reaching another instance's policy.
func TestCloseAllConnectionsWithoutAnInstanceIsANoOp(t *testing.T) {
	started := &StartedService{}
	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)

	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{})
	started.serviceAccess.Unlock()
	_, err = started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
}

// TestCloseAllConnectionsKeepsDeliveriesOnAStartedInstanceAcrossStopAndRestart is the C2 lifecycle
// case at the daemon boundary: the route-close barrier records that the reclaim request reaches the
// captured instance only AFTER both close passes (requestsAtClose is zero at that instant), the
// started instance receives it, a stopped lifecycle still receives the delivery but its own timer
// refuses it, and a restart publishes a new timer that accepts again. Deliveries stay on the
// captured instance, so a replacement is never charged for a close it did not run.
func TestCloseAllConnectionsKeepsDeliveriesOnAStartedInstanceAcrossStopAndRestart(t *testing.T) {
	ctx, reclaim, scope := newReclaimTestOOMService(t)
	probe := &closeAllProbeConnectionManager{reclaim: reclaim}
	started := &StartedService{}
	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{ctx: ctx, connectionManager: probe})
	started.serviceAccess.Unlock()

	closeAll := func() {
		t.Helper()
		_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
		require.NoError(t, err)
	}

	closeAll()
	require.Equal(t, 1, probe.calls)
	require.Zero(t, probe.requestsAtClose,
		"the request must be sent after both close passes, never before them")
	require.Equal(t, uint64(1), reclaim.PostCloseReclaimRequests())

	require.NoError(t, scope.Close())
	closeAll()
	require.Equal(t, uint64(2), reclaim.PostCloseReclaimRequests(),
		"a delivery to the captured, stopped instance is still recorded (and refused by its own timer)")
	require.Equal(t, uint64(1), probe.requestsAtClose,
		"the barrier holds on the stopped lifecycle too: the count at the instant of the close is the previous delivery")

	restartScope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, reclaim.Start(adapter.StartStateStart, restartScope))
	t.Cleanup(func() { _ = restartScope.Close() })
	closeAll()
	require.Equal(t, uint64(3), reclaim.PostCloseReclaimRequests(),
		"the restarted timer accepts on its own state")
	require.Equal(t, uint64(2), probe.requestsAtClose,
		"the third request is again delivered only after its close passes")
}
