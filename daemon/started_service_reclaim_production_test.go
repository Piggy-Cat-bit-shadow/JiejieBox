package daemon

// The ONE production-path witness for the explicit close-all reclaim.
//
// # Why this file exists next to started_service_postclose_reclaim_test.go
//
// That file builds `&Instance{ctx: ...}` by hand and installs the reclaim policy itself, so it pins
// the RPC's plumbing but never exercises the step that makes the plumbing reachable in production:
// `parseEffectiveOptions` appending the oom-killer service, and `box.New` constructing it into the
// instance's own context. A regression in THAT step (the service no longer injected, or no longer
// registered into the context `CloseAllConnections` looks the policy up in) leaves every hand-built
// fixture green while the explicit reclaim silently disappears from the shipping product.
//
// This test was written as the judgment probe for exactly that gap, and it is deliberately the only
// one in this package that goes through `NewStartedService` -> real `box.Box`: the cost is a real
// Box start, the value is that the production injection cannot regress unnoticed. Removing the
// injection in daemon/instance.go makes this test fail while the seven hand-built ones stay green.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// productStartedService builds a StartedService over the product composition, with the oom-killer
// service type registered the way include.ServiceRegistry does it for every shipped build.
func productStartedService(t *testing.T) *StartedService {
	t.Helper()
	productContext := crossSystemContext(t, t.TempDir(), nil)
	serviceRegistry, isConcrete := service.FromContext[adapter.ServiceRegistry](productContext).(*boxservice.Registry)
	require.True(t, isConcrete, "the product test context must carry the concrete service registry")
	oomkiller.RegisterService(serviceRegistry)
	started := NewStartedService(ServiceOptions{
		Context:          productContext,
		OOMKillerEnabled: true,
		// Any real budget selects a real timer policy on every platform; the subject here is the
		// injection and the delivery, not which platform policy won.
		OOMMemoryLimit: 4 << 30,
	})
	t.Cleanup(func() {
		_ = started.CloseService()
		started.Close()
	})
	return started
}

// TestCloseAllConnectionsReachesTheRealBoxesReclaimPolicy is the production-path witness.
func TestCloseAllConnectionsReachesTheRealBoxesReclaimPolicy(t *testing.T) {
	started := productStartedService(t)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	first := started.Instance()
	require.NotNil(t, first)
	require.NotNil(t, first.Box(), "the service must hold a real Box, not a stand-in")

	// 1. THE injection check: the running Box must publish the policy into the context the daemon
	//    later looks it up in. A hand-built Instance cannot prove this.
	firstReclaim := service.FromContext[*oomkiller.Service](first.ctx)
	require.NotNil(t, firstReclaim,
		"the real Box did not publish an oom-killer service into the instance context, so "+
			"CloseAllConnections' explicit reclaim is silently absent in production")
	require.Zero(t, firstReclaim.PostCloseReclaimRequests())

	// 2. The control-plane close must reach that policy exactly once.
	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), firstReclaim.PostCloseReclaimRequests(),
		"the explicit close on a real Box was not delivered to the policy the Box published")

	// 3. A replacement must publish its OWN policy and must not inherit the retired generation's
	//    delivery. The document is changed so the daemon rebuilds rather than live-refreshing.
	report, err := started.ApplyServiceChange(context.Background(), `{"log":{"level":"warn"}}`, nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusRestarted, report.Status, "%+v", report)
	second := started.Instance()
	require.NotNil(t, second)
	require.NotSame(t, first, second)
	secondReclaim := service.FromContext[*oomkiller.Service](second.ctx)
	require.NotNil(t, secondReclaim,
		"the replacement Box did not publish its own oom-killer service into its instance context")
	require.Zero(t, secondReclaim.PostCloseReclaimRequests(),
		"the replacement inherited the retired generation's reclaim delivery")
	require.Equal(t, uint64(1), firstReclaim.PostCloseReclaimRequests(),
		"the retired generation was charged again after the reload")

	// 4. The next legal operation on the live generation reaches the live generation's policy.
	_, err = started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), secondReclaim.PostCloseReclaimRequests())
	require.Equal(t, uint64(1), firstReclaim.PostCloseReclaimRequests(),
		"a close of the live generation was charged to the retired one")
}
