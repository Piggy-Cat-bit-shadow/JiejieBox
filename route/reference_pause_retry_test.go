package route

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/stretchr/testify/require"
)

type ownedSuspendRetryEndpoint struct {
	onDemandTestEndpoint
	activeUntil time.Time
	results     chan bool
}

func (e *ownedSuspendRetryEndpoint) OnDemandSuspendSnapshot() any { return e }
func (e *ownedSuspendRetryEndpoint) TrySuspendOnDemandIdle(snapshot any, _ time.Duration, valid func() bool) bool {
	stopped := snapshot == e && valid() && !time.Now().Before(e.activeUntil)
	e.results <- stopped
	return stopped
}

type ownedSuspendRetryEndpointManager struct {
	adapter.EndpointManager
	endpoint *ownedSuspendRetryEndpoint
}

func (m *ownedSuspendRetryEndpointManager) Endpoints() []adapter.Endpoint {
	return []adapter.Endpoint{m.endpoint}
}
func (m *ownedSuspendRetryEndpointManager) Get(tag string) (adapter.Endpoint, bool) {
	if tag != m.endpoint.Tag() {
		return nil, false
	}
	return m.endpoint, true
}

func newOwnedRetryReference(t *testing.T, pausedManager pause.Manager) (*ReferenceManager, *ownedSuspendRetryEndpoint, *adapter.Scope) {
	t.Helper()
	endpoint := &ownedSuspendRetryEndpoint{onDemandTestEndpoint: onDemandTestEndpoint{tag: "test-endpoint"}, results: make(chan bool, 8)}
	endpointManager := &ownedSuspendRetryEndpointManager{endpoint: endpoint}
	registry := outbound.NewRegistry()
	outbound.Register[publishKeeperOptions](registry, "publish-test",
		func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, options publishKeeperOptions) (adapter.Outbound, error) {
			options.keeper.tag = tag
			return options.keeper, nil
		})
	outboundManager := outbound.NewManager(registry, endpointManager, "")
	logger := log.NewNOPFactory().Logger()
	require.NoError(t, outboundManager.Create(context.Background(), nil, logger,
		"direct", "publish-test", &publishKeeperOptions{keeper: &publishKeeper{}}))
	inbound := &publishReferrerInbound{}
	inbound.setReferences(endpoint.Tag())
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), outboundManager)
	ctx = service.ContextWith[pause.Manager](ctx, pausedManager)
	ctx = service.ContextWith[adapter.EndpointManager](ctx, endpointManager)
	ctx = service.ContextWith[adapter.InboundManager](ctx, &publishInboundManager{inbound: inbound})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &reuseTestDNSTransportManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})
	scope := adapter.NewScope(ctx, logger)
	t.Cleanup(func() { require.NoError(t, scope.Close()) })
	return NewReferenceManager(ctx, logger, option.Options{}), endpoint, scope
}

func TestOwnedSuspendRechecksWhenOnlyEndpointActivityExpires(t *testing.T) {
	pm := &fakePauseManager{}
	m, endpoint, scope := newOwnedRetryReference(t, pm)
	m.activity.window = 200 * time.Millisecond
	endpoint.activeUntil = time.Now().Add(m.activity.window)
	require.NoError(t, m.Start(adapter.StartStateStarted, scope))
	require.True(t, m.waitApplied(time.Second))
	// Some local detour activity has no entry in the route ledger.
	require.False(t, m.activity.active(endpoint.Tag(), time.Now()))
	pm.DevicePause()
	select {
	case stopped := <-endpoint.results:
		require.False(t, stopped, "recent endpoint-local activity must reject the first proposal")
	case <-time.After(time.Second):
		t.Fatal("no initial suspension proposal")
	}
	select {
	case stopped := <-endpoint.results:
		require.True(t, stopped, "activity has expired and the same device pause is still valid")
	case <-time.After(time.Second):
		t.Fatal("no recheck or new proposal after the endpoint became idle")
	}
}

func TestPauseDuringInitialPassIsNotLost(t *testing.T) {
	ctx := pause.WithDefaultManager(context.Background())
	pm := service.FromContext[pause.Manager](ctx)
	m, _, scope := newOwnedRetryReference(t, pm)
	entered, release := make(chan struct{}), make(chan struct{})
	var first sync.Once
	m.now = func() time.Time {
		first.Do(func() { close(entered); <-release })
		return time.Now()
	}
	started := make(chan error, 1)
	go func() { started <- m.Start(adapter.StartStateStarted, scope) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("initial pass never ran")
	}
	// The pause manager has no reference callback yet in the failing implementation.
	pm.DevicePause()
	close(release)
	require.NoError(t, <-started)
	level, epoch := m.pauseState()
	require.True(t, pm.IsDevicePaused())
	require.True(t, level, "the reference manager must reconcile a pause during startup")
	require.NotZero(t, epoch)
}

type parkDrainDNSTransportManager struct {
	reuseTestDNSTransportManager
	entered chan struct{}
	release chan struct{}
}

func (d *parkDrainDNSTransportManager) Transports() []adapter.DNSTransport {
	close(d.entered)
	<-d.release
	return nil
}

func armOwnedRetryProbe(t *testing.T) (*ReferenceManager, *ownedSuspendRetryEndpoint) {
	t.Helper()
	m, e, _ := newOwnedRetryReference(t, &fakePauseManager{})
	m.applySignal = make(chan struct{}, 1)
	m.applyStop = make(chan struct{})
	m.applyDone = make(chan struct{})
	m.keepIdle = map[any]bool{e: true}
	m.activity.window = time.Minute
	e.activeUntil = time.Now().Add(time.Hour)
	m.handlePauseEvent(pause.EventDevicePaused)
	t.Cleanup(m.cancelRecheck)
	return m, e
}

func TestOwnedSuspendRetrySurvivesItsEnqueueingPass(t *testing.T) {
	m, e := armOwnedRetryProbe(t)
	gated := &parkDrainDNSTransportManager{entered: make(chan struct{}), release: make(chan struct{})}
	m.ctx = service.ContextWith[adapter.DNSTransportManager](m.ctx, gated)
	go m.applyLoop()
	t.Cleanup(m.stopApply)
	passed := make(chan struct{})
	go func() { m.update(); close(passed) }()
	released := false
	defer func() {
		if !released {
			close(gated.release)
			<-passed
		}
	}()
	select {
	case <-gated.entered:
	case <-time.After(time.Second):
		t.Fatal("pass did not reach the post-enqueue barrier")
	}
	select {
	case accepted := <-e.results:
		require.False(t, accepted)
	case <-time.After(time.Second):
		t.Fatal("owned endpoint did not receive the first proposal")
	}
	require.True(t, m.waitApplied(time.Second))
	_, armed := m.recheckDeadline()
	require.True(t, armed, "the refusal armed the endpoint retry while update was parked")
	close(gated.release)
	released = true
	<-passed
	_, armed = m.recheckDeadline()
	require.True(t, armed, "finishing the same pass must preserve the endpoint retry")
}

func TestOwnedSuspendRetryDoesNotPostponeEarlierRouteDeadline(t *testing.T) {
	m, e := armOwnedRetryProbe(t)
	early := time.Now().Add(5 * time.Second)
	m.armRecheck(early)
	paused, epoch := m.pauseState()
	m.applyKeepIdle(make(map[any]bool), idleTarget{value: e, keeper: e, tag: e.Tag(), devicePaused: paused, pauseEpoch: epoch})
	m.drainApply()
	require.False(t, <-e.results)
	actual, armed := m.recheckDeadline()
	require.True(t, armed)
	require.Equal(t, early, actual)
}

func TestOldPauseRefusalCannotRearmAfterWakePass(t *testing.T) {
	m, e := armOwnedRetryProbe(t)
	paused, epoch := m.pauseState()
	m.applyKeepIdle(make(map[any]bool), idleTarget{value: e, keeper: e, tag: e.Tag(), devicePaused: paused, pauseEpoch: epoch})
	reads := 0
	m.now = func() time.Time {
		reads++
		if reads == 2 {
			m.handlePauseEvent(pause.EventDeviceWake)
			m.update()
		}
		return time.Now()
	}
	m.drainApply()
	require.False(t, <-e.results)
	_, armed := m.recheckDeadline()
	require.False(t, armed, "a refusal from the old pause must not install a timer after the wake pass")
}
