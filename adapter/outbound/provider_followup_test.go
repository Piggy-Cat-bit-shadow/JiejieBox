package outbound

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	endpoints "github.com/sagernet/sing-box/adapter/endpoint"
	commondialer "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

func TestDetourDescriptorCacheDoesNotPinIdleProviderExpansionAndStillDials(t *testing.T) {
	fixture := newAttackFixture(t)
	fixture.startAll(t)
	logger := log.NewNOPFactory().NewLogger("cache-review")
	tag := "p/review"
	require.NoError(t, fixture.manager.ReplaceOwned(context.Background(), nil, logger, tag, "attack", nil, "p"))
	object, ok := fixture.manager.Outbound(tag)
	require.True(t, ok)
	node := object.(*LazyOutbound[string])
	expandAttack(t, node)
	builds := fixture.builds.Load()

	detour := commondialer.NewDetour(fixture.manager, tag, false).(*commondialer.DetourDialer)
	t.Cleanup(detour.Release)
	resolved, err := detour.Dialer()
	require.NoError(t, err)
	require.Same(t, node, resolved)
	require.True(t, node.ExpansionObservation().Idle())
	require.True(t, node.Evict(), "resolving the descriptor must not take an ExpansionLease")

	// The persistent reference pins only the descriptor identity. A real dial through the same
	// cached DetourDialer takes a short hand-off lease, re-expands the runtime, and succeeds.
	conn, err := detour.DialContext(context.Background(), "tcp", M.Socksaddr{})
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.Greater(t, fixture.builds.Load(), builds, "the dial after eviction must rebuild the runtime")
}

type lifecycleScopeDetourAnchor struct{ *detourAnchor }

func (anchor *lifecycleScopeDetourAnchor) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(anchor.Close)
	}
	return nil
}

type lifecycleScopeDetourRegistry struct{ *graphRegistry }

func (registry *lifecycleScopeDetourRegistry) CreateOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag, kind string, options any) (adapter.Outbound, error) {
	object, err := registry.graphRegistry.CreateOutbound(ctx, router, logger, tag, kind, options)
	if anchor, ok := object.(*detourAnchor); ok {
		object = &lifecycleScopeDetourAnchor{anchor}
	}
	return object, err
}

func TestLifecycleScopeCloseReleasesCachedProviderLease(t *testing.T) {
	registry := &lifecycleScopeDetourRegistry{&graphRegistry{}}
	manager := NewManager(registry, &cycleEndpointManager{endpoints: map[string]adapter.Endpoint{}}, "")
	registry.manager = manager
	logger := log.NewNOPFactory().NewLogger("scope-review")
	require.NoError(t, replaceOwnedNode(t, manager, "p/review", "p"))
	old, ok := manager.Outbound("p/review")
	require.True(t, ok)
	require.NoError(t, manager.Create(context.Background(), nil, logger, "anchor", "cached-detour", &graphNodeOptions{Dependencies: []string{"p/review"}}))
	object, ok := manager.Outbound("anchor")
	require.True(t, ok)
	anchor := object.(*lifecycleScopeDetourAnchor)
	t.Cleanup(anchor.detour.Release)
	scope := adapter.NewScope(context.Background(), logger)
	t.Cleanup(func() { _ = scope.Close() })
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, manager.Start(stage, scope))
	}
	resolved, err := anchor.detour.Dialer()
	require.NoError(t, err)
	require.Same(t, old, resolved)
	require.NoError(t, replaceOwnedNode(t, manager, "p/review", "p"))
	require.NoError(t, manager.CompletePublication("p", []string{"p/review"}))
	require.Len(t, manager.retired, 1)
	require.NoError(t, scope.Close())
	require.EqualValues(t, 1, anchor.closed.Load(), "owner was closed through its real scope")
	require.EqualValues(t, 1, old.(*graphNode).closed.Load(), "scope teardown must return the owner's cached lease")
}

var errDeliberateDetourStart = errors.New("deliberate detour owner start failure")

type failingLifecycleScopeDetourAnchor struct{ *lifecycleScopeDetourAnchor }

func (anchor *failingLifecycleScopeDetourAnchor) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if err := anchor.lifecycleScopeDetourAnchor.Start(stage, scope); err != nil {
		return err
	}
	if stage == adapter.StartStateInitialize {
		if _, err := anchor.detour.Dialer(); err != nil {
			return err
		}
		return errDeliberateDetourStart
	}
	return nil
}

type failingLifecycleScopeDetourRegistry struct{ *graphRegistry }

func (registry *failingLifecycleScopeDetourRegistry) CreateOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag, kind string, options any) (adapter.Outbound, error) {
	object, err := registry.graphRegistry.CreateOutbound(ctx, router, logger, tag, kind, options)
	if anchor, ok := object.(*detourAnchor); ok {
		object = &failingLifecycleScopeDetourAnchor{&lifecycleScopeDetourAnchor{anchor}}
	}
	return object, err
}

func TestFailedLifecycleStartStillReturnsCachedLeaseOnScopeClose(t *testing.T) {
	registry := &failingLifecycleScopeDetourRegistry{&graphRegistry{}}
	manager := NewManager(registry, &cycleEndpointManager{endpoints: map[string]adapter.Endpoint{}}, "")
	registry.manager = manager
	manager.Initialize(func() (adapter.Outbound, error) { return &graphNode{tag: "direct"}, nil })
	logger := log.NewNOPFactory().NewLogger("scope-start-failure")
	require.NoError(t, replaceOwnedNode(t, manager, "p/review", "p"))
	old, ok := manager.Outbound("p/review")
	require.True(t, ok)
	require.NoError(t, manager.Create(context.Background(), nil, logger, "anchor", "cached-detour", &graphNodeOptions{Dependencies: []string{"p/review"}}))
	object, ok := manager.Outbound("anchor")
	require.True(t, ok)
	_, ok = object.(*failingLifecycleScopeDetourAnchor)
	require.True(t, ok)
	scope := adapter.NewScope(context.Background(), logger)
	t.Cleanup(func() { _ = scope.Close() })
	require.ErrorIs(t, manager.Start(adapter.StartStateInitialize, scope), errDeliberateDetourStart)
	require.NoError(t, replaceOwnedNode(t, manager, "p/review", "p"))
	require.NoError(t, manager.CompletePublication("p", []string{"p/review"}))
	require.Zero(t, old.(*graphNode).closed.Load(), "the failed owner still holds its resolved detour cache")
	require.NoError(t, scope.Close())
	require.EqualValues(t, 1, old.(*graphNode).closed.Load(), "closing the parent Scope must release a failed starter's cache lease")
}

func TestGroupCloseRetiresCachedLifecycleProviderWithoutDeadlock(t *testing.T) {
	fixture := newAttackFixture(t)
	registry := &lifecycleScopeDetourRegistry{&graphRegistry{manager: fixture.manager}}
	fixture.manager.registry = registry
	logger := log.NewNOPFactory().NewLogger("group-close-review")
	scope := adapter.NewScope(context.Background(), logger)
	t.Cleanup(func() { _ = scope.Close() })
	tag := "p/review-retired-lifecycle"
	require.NoError(t, fixture.manager.ReplaceOwned(context.Background(), nil, logger, tag, "attack", nil, "p"))
	before, ok := fixture.manager.Outbound(tag)
	require.True(t, ok)
	old := before.(*LazyOutbound[string])
	require.NoError(t, fixture.manager.Create(context.Background(), nil, logger, "anchor-lifecycle", "cached-detour", &graphNodeOptions{Dependencies: []string{tag}}))
	object, ok := fixture.manager.Outbound("anchor-lifecycle")
	require.True(t, ok)
	anchor := object.(*lifecycleScopeDetourAnchor)
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, fixture.manager.Start(stage, scope))
	}
	expandAttack(t, old)
	resolved, err := anchor.detour.Dialer()
	require.NoError(t, err)
	require.Same(t, old, resolved)
	require.NoError(t, fixture.manager.ReplaceOwned(context.Background(), nil, logger, tag, "attack", nil, "p"))
	require.NoError(t, fixture.manager.CompletePublication("p", []string{tag}))
	require.Len(t, fixture.manager.retired, 1)

	done := make(chan error, 1)
	go func() { done <- scope.Close() }()
	select {
	case err = <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("parent Scope.Close deadlocked while a cached retired provider lifecycle left the same group")
	}
	require.Equal(t, LazyStateClosed, old.State(), "the retired provider lifecycle must also be closed")
	require.EqualValues(t, 1, anchor.closed.Load(), "the detour owner must be closed exactly once")
	require.NoError(t, scope.Close())
	require.EqualValues(t, 1, anchor.closed.Load(), "a repeated Scope.Close must not clean the owner twice")
}

type duplicateEndpointDetourRegistry struct {
	outboundManager *Manager
	entered         chan struct{}
	proceed         chan struct{}
}

func (*duplicateEndpointDetourRegistry) CreateOptions(string) (any, bool) { return nil, false }
func (*duplicateEndpointDetourRegistry) OptionTypes() []string            { return nil }

func (registry *duplicateEndpointDetourRegistry) Create(ctx context.Context, _ adapter.Router, _ log.ContextLogger, tag, kind string, _ any) (adapter.Endpoint, error) {
	anchor := &lifecycleScopeDetourAnchor{&detourAnchor{graphNode: &graphNode{tag: tag}}}
	if kind == "pause-with-unresolved-detour" {
		ctx = service.ContextWith(ctx, adapter.OutboundManager(registry.outboundManager))
		detour, err := commondialer.NewWithOptions(commondialer.Options{
			Context: ctx,
			Options: option.DialerOptions{Detour: "peer-endpoint"},
		})
		if err != nil {
			return nil, err
		}
		anchor.detour = detour.(*commondialer.DetourDialer)
		close(registry.entered)
		<-registry.proceed
	}
	return anchor, nil
}

func TestDuplicateEndpointCleanupRunsOutsideLockAndDoesNotResolveDetour(t *testing.T) {
	registry := &duplicateEndpointDetourRegistry{entered: make(chan struct{}), proceed: make(chan struct{})}
	endpointManager := endpoints.NewManager(registry)
	registry.outboundManager = NewManager(nil, endpointManager, "")
	logger := log.NewNOPFactory().NewLogger("endpoint-race-review")
	require.NoError(t, endpointManager.Create(context.Background(), nil, logger, "peer-endpoint", "plain", nil))
	result := make(chan error, 1)
	go func() {
		result <- endpointManager.Create(context.Background(), nil, logger, "duplicate", "pause-with-unresolved-detour", nil)
	}()
	<-registry.entered
	require.NoError(t, endpointManager.Create(context.Background(), nil, logger, "duplicate", "plain", nil))
	close(registry.proceed)
	select {
	case err := <-result:
		require.ErrorContains(t, err, "already exists")
	case <-time.After(time.Second):
		t.Fatal("duplicate endpoint cleanup blocked resolving an unused detour through the same endpoint manager")
	}
}
