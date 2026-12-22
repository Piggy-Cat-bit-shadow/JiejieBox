package route

// JJB-IOS-IDLE-01 key 05 combination evidence: the real NetworkManager.TrimIdlePools
// boundary must reach the real deferred-expansion Manager, not just a request spy.
// Cover (a) a configuration whose only deferred residents are endpoints, and (b) the
// same walk where real LazyOutbound notifications also call RequestDeferredReclaim.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	adapteroutbound "github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

type deferredBudgetEndpoint struct {
	adapter.Endpoint // only the identity surface is used; the embedded dialer is never called
	tag              string
	observations     atomic.Int32
	evictions        atomic.Int32
}

func (e *deferredBudgetEndpoint) Type() string           { return "deferred-budget-endpoint" }
func (e *deferredBudgetEndpoint) Tag() string            { return e.tag }
func (e *deferredBudgetEndpoint) Network() []string      { return []string{"tcp"} }
func (e *deferredBudgetEndpoint) Dependencies() []string { return nil }

func (e *deferredBudgetEndpoint) ExpansionObservation() adapteroutbound.ExpansionObservation {
	e.observations.Add(1)
	return adapteroutbound.ExpansionObservation{
		Expanded:       e.evictions.Load() == 0,
		EstimatedBytes: 1024,
	}
}

func (e *deferredBudgetEndpoint) Evict() bool {
	return e.evictions.Add(1) == 1
}

var _ adapteroutbound.DeferredExpansion = (*deferredBudgetEndpoint)(nil)

type deferredWalkRouter struct {
	adapter.Router
	onTrim func()
}

func (r *deferredWalkRouter) TrimIdlePools() { r.onTrim() }

func newRealDeferredBudget(t *testing.T, endpoints []adapter.Endpoint) (*adapteroutbound.Manager, context.Context) {
	t.Helper()
	endpointManager := &reuseTestEndpointManager{endpoints: endpoints}
	manager := adapteroutbound.NewManager(adapteroutbound.NewRegistry(), endpointManager, "")
	ctx := service.ContextWith[adapter.EndpointManager](context.Background(), endpointManager)
	return manager, ctx
}

func TestTrimIdlePoolsReachesRealDeferredBudgetForPureEndpoints(t *testing.T) {
	first := &deferredBudgetEndpoint{tag: "endpoint-a"}
	second := &deferredBudgetEndpoint{tag: "endpoint-b"}
	manager, ctx := newRealDeferredBudget(t, []adapter.Endpoint{first, second})
	policy := adapteroutbound.DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = 1
	policy.MaxBytes = 0
	policy.MaxExpandedPerUnit = nil
	policy.MaxEvictionsPerSweep = 8
	manager.SetDeferredReclaimPolicy(policy)

	var sweeps atomic.Int32
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		sweeps.Add(1)
		return resourceguard.LevelNormal
	})
	network := &NetworkManager{
		router:   &deferredWalkRouter{onTrim: func() {}},
		outbound: manager,
		ctx:      ctx,
	}

	// No outbound exists in this configuration and no lazy node can report the walk:
	// the request has to come from TrimIdlePools itself, then reach the real sweep
	// whose context resolves the endpoint namespace.
	network.TrimIdlePools(context.Background())

	require.Eventually(t, func() bool {
		return first.evictions.Load()+second.evictions.Load() == 1
	}, 5*time.Second, time.Millisecond, "the real budget sweep did not evict the over-budget endpoint")
	require.Greater(t, first.observations.Load()+second.observations.Load(), int32(0))
	require.Equal(t, int32(1), sweeps.Load())
}

func TestTrimIdlePoolsAbsorbsLazyIdleWalkNotificationsIntoOneSweep(t *testing.T) {
	manager, ctx := newRealDeferredBudget(t, nil)
	policy := adapteroutbound.DefaultDeferredReclaimPolicy()
	policy.MaxBytes = 0
	manager.SetDeferredReclaimPolicy(policy)

	// A real LazyOutbound's NotifyIdleWalk is what catalog/Trojan wrappers call during
	// the route's reference walk. Calling it several times models one walk reaching
	// several lazy nodes before NetworkManager sends its own walk-boundary request.
	lazy := adapteroutbound.NewLazyOutbound[string](
		adapteroutbound.NewAdapter("lazy", "deferred-budget-lazy", []string{"tcp"}, nil),
		log.NewNOPFactory().NewLogger("deferred-budget-combo"),
		ctx, "recipe", nil,
	)
	lazy.SetDeferredReclaimOwner(manager)

	var sweeps atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		sweeps.Add(1)
		once.Do(func() { close(entered) })
		<-release
		return resourceguard.LevelNormal
	})

	network := &NetworkManager{
		router: &deferredWalkRouter{onTrim: func() {
			for range 4 {
				lazy.NotifyIdleWalk()
			}
		}},
		outbound: manager,
		ctx:      ctx,
	}
	network.TrimIdlePools(context.Background()) // four lazy reports + one common boundary request

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the real deferred budget sweep never started")
	}
	close(release)
	require.Eventually(t, func() bool { return sweeps.Load() >= 1 }, 5*time.Second, time.Millisecond)
	require.Never(t, func() bool { return sweeps.Load() > 1 }, 200*time.Millisecond, time.Millisecond,
		"duplicate idle-walk reports during a sweep must not turn into follow-up sweeps")

	// A second completed walk inside MinInterval is still debounced by time.
	network.TrimIdlePools(context.Background())
	require.Never(t, func() bool { return sweeps.Load() > 1 }, 100*time.Millisecond, time.Millisecond)
}
