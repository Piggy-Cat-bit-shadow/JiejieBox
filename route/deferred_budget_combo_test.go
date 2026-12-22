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
	expanded         atomic.Bool
	observations     atomic.Int32
	evictions        atomic.Int32
	onObserve        func()
}

func (e *deferredBudgetEndpoint) Type() string           { return "deferred-budget-endpoint" }
func (e *deferredBudgetEndpoint) Tag() string            { return e.tag }
func (e *deferredBudgetEndpoint) Network() []string      { return []string{"tcp"} }
func (e *deferredBudgetEndpoint) Dependencies() []string { return nil }

func (e *deferredBudgetEndpoint) ExpansionObservation() adapteroutbound.ExpansionObservation {
	e.observations.Add(1)
	if e.onObserve != nil {
		e.onObserve()
	}
	return adapteroutbound.ExpansionObservation{
		Expanded:       e.expanded.Load(),
		EstimatedBytes: 1024,
	}
}

func (e *deferredBudgetEndpoint) Evict() bool {
	if !e.expanded.Load() {
		return false
	}
	if e.evictions.Add(1) != 1 {
		return false
	}
	e.expanded.Store(false)
	return true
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
	first.expanded.Store(true)
	second.expanded.Store(true)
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

// A heavy endpoint can become Expanded without NoteExpansionPublished (its transport
// resumes / publishes; only LazyOutbound reports demand). An IdleWalk at a real walk
// boundary arriving while a sweep is in flight must therefore still set the one coalesced
// rerun: the in-flight snapshot may have missed the expansion.
func TestTrimIdlePoolsDuringInFlightSweepRerunsForEndpointExpansion(t *testing.T) {
	first := &deferredBudgetEndpoint{tag: "endpoint-first"}
	second := &deferredBudgetEndpoint{tag: "endpoint-second"}
	second.expanded.Store(true)
	manager, ctx := newRealDeferredBudget(t, []adapter.Endpoint{first, second})
	policy := adapteroutbound.DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = 1
	policy.MaxBytes = 0
	policy.MaxExpandedPerUnit = nil
	policy.MaxEvictionsPerSweep = 8
	policy.MinInterval = time.Second
	manager.SetDeferredReclaimPolicy(policy)

	firstObserved := make(chan struct{})
	releaseSecond := make(chan struct{})
	var firstOnce, secondOnce sync.Once
	first.onObserve = func() { firstOnce.Do(func() { close(firstObserved) }) }
	second.onObserve = func() { secondOnce.Do(func() { <-releaseSecond }) }
	network := &NetworkManager{
		router:   &deferredWalkRouter{onTrim: func() {}},
		outbound: manager,
		ctx:      ctx,
	}

	// First sweep snapshots first=false, second=true; count is exactly at MaxExpanded.
	manager.RequestDeferredReclaim(ctx, adapteroutbound.ReclaimCauseIdleWalk)
	<-firstObserved
	first.expanded.Store(true) // expands after that object's snapshot observation
	// A real network walk arrives while the first sweep is parked before finishing.
	network.TrimIdlePools(context.Background())
	close(releaseSecond)

	require.Eventually(t, func() bool {
		return first.evictions.Load()+second.evictions.Load() > 0
	}, 5*time.Second, time.Millisecond,
		"the IdleWalk boundary during the in-flight sweep must schedule the coalesced rerun that sees the expanded endpoint")
	require.Greater(t, first.observations.Load(), int32(1),
		"the follow-up sweep must observe the endpoint that expanded after the first snapshot")
}

type overlappingWalkManager struct {
	*adapteroutbound.Manager
	begins      atomic.Int32
	secondBegin chan struct{}
}

func (m *overlappingWalkManager) BeginIdleWalk() {
	m.Manager.BeginIdleWalk()
	if m.begins.Add(1) == 2 {
		close(m.secondBegin)
	}
}

// Two timer walks overlap while a sweep is blocked. Walk A finishes first; its boundary
// request must not be swallowed just because walk B's batch is still open. Otherwise the
// expanded endpoint after the in-flight snapshot is never seen (and B is debounced).
func TestTrimIdlePoolsOverlappingWalksDoesNotSwallowEarlierBoundary(t *testing.T) {
	first := &deferredBudgetEndpoint{tag: "overlap-first"}
	second := &deferredBudgetEndpoint{tag: "overlap-second"}
	second.expanded.Store(true)
	manager, ctx := newRealDeferredBudget(t, []adapter.Endpoint{first, second})
	policy := adapteroutbound.DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = 1
	policy.MaxBytes = 0
	policy.MaxExpandedPerUnit = nil
	policy.MinInterval = time.Minute
	manager.SetDeferredReclaimPolicy(policy)

	enteredSweep := make(chan struct{})
	leaveSweep := make(chan struct{})
	var sweepOnce sync.Once
	second.onObserve = func() { sweepOnce.Do(func() { close(enteredSweep); <-leaveSweep }) }
	wrap := &overlappingWalkManager{Manager: manager, secondBegin: make(chan struct{})}

	enteredA := make(chan struct{})
	leaveA := make(chan struct{})
	enteredB := make(chan struct{})
	leaveB := make(chan struct{})
	var trimCalls atomic.Int32
	network := &NetworkManager{
		router: &deferredWalkRouter{onTrim: func() {
			if trimCalls.Add(1) == 1 {
				close(enteredA)
				<-leaveA
			} else {
				close(enteredB)
				<-leaveB
			}
		}},
		outbound: wrap,
		ctx:      ctx,
	}

	manager.RequestDeferredReclaim(ctx, adapteroutbound.ReclaimCauseIdleWalk)
	<-enteredSweep
	first.expanded.Store(true)
	doneA := make(chan struct{})
	go func() { network.TrimIdlePools(ctx); close(doneA) }()
	<-enteredA
	doneB := make(chan struct{})
	go func() { network.TrimIdlePools(ctx); close(doneB) }()
	<-wrap.secondBegin
	close(leaveA)
	<-doneA
	<-enteredB
	close(leaveSweep)
	time.Sleep(100 * time.Millisecond)
	close(leaveB)
	<-doneB

	require.Eventually(t, func() bool {
		return first.evictions.Load()+second.evictions.Load() > 0
	}, 2*time.Second, time.Millisecond,
		"a boundary request from the earlier completed walk must survive the later overlapping batch")
}

// The deep-idle Box boundary uses ReclaimCauseIdleWalk while a timer walk's batch is open.
// It is an independent completion request, not per-object fan-out, so it must keep the rerun.
func TestTrimIdlePoolsDeepIdleBoundarySurvivesOpenBatch(t *testing.T) {
	first := &deferredBudgetEndpoint{tag: "deep-first"}
	second := &deferredBudgetEndpoint{tag: "deep-second"}
	second.expanded.Store(true)
	manager, ctx := newRealDeferredBudget(t, []adapter.Endpoint{first, second})
	policy := adapteroutbound.DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = 1
	policy.MaxBytes = 0
	policy.MaxExpandedPerUnit = nil
	policy.MinInterval = time.Minute
	manager.SetDeferredReclaimPolicy(policy)

	enteredSweep := make(chan struct{})
	leaveSweep := make(chan struct{})
	var sweepOnce sync.Once
	second.onObserve = func() { sweepOnce.Do(func() { close(enteredSweep); <-leaveSweep }) }
	enteredWalk := make(chan struct{})
	leaveWalk := make(chan struct{})
	network := &NetworkManager{
		router:   &deferredWalkRouter{onTrim: func() { close(enteredWalk); <-leaveWalk }},
		outbound: manager,
		ctx:      ctx,
	}

	manager.RequestDeferredReclaim(ctx, adapteroutbound.ReclaimCauseIdleWalk)
	<-enteredSweep
	first.expanded.Store(true)
	done := make(chan struct{})
	go func() { network.TrimIdlePools(ctx); close(done) }()
	<-enteredWalk
	// Same manager/context/cause as Box.requestDeferredReclaimAfterIdleWalk.
	manager.RequestDeferredReclaim(ctx, adapteroutbound.ReclaimCauseIdleWalk)
	close(leaveSweep)

	require.Eventually(t, func() bool {
		return first.evictions.Load()+second.evictions.Load() > 0
	}, 2*time.Second, time.Millisecond,
		"an independent completed-walk boundary must survive an open timer batch")
	close(leaveWalk)
	<-done
}
