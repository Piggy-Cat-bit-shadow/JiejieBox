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

// newReclaimTestOOMService registers a real OOM service in its own registry and returns the context
// that carries it, the way a Box instance's context does in production. The service is never
// started: the delivered-request counter is the part this package can observe on every platform.
func newReclaimTestOOMService(t *testing.T) (context.Context, *oomkiller.Service) {
	t.Helper()
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	created, err := oomkiller.NewService(ctx, log.NewNOPFactory().Logger(), "oomkiller", option.OOMKillerServiceOptions{})
	require.NoError(t, err)
	reclaimService, isService := created.(*oomkiller.Service)
	require.True(t, isService, "NewService must return the concrete policy the daemon looks up")
	return ctx, reclaimService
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
	ctxA, reclaimA := newReclaimTestOOMService(t)
	ctxB, reclaimB := newReclaimTestOOMService(t)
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
	ctx, reclaim := newReclaimTestOOMService(t)
	started := &StartedService{}
	started.serviceAccess.Lock()
	started.setInstanceLocked(attachInstance(ctx))
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaim.PostCloseReclaimRequests())
}

// A stop/reload boundary can leave the service with no instance, or an instance whose context was
// never set. The RPC must stay a no-op instead of panicking or reaching another instance's policy.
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
