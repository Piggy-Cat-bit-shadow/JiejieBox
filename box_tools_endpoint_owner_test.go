package box

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	endpointmgr "github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// r3b45ToolsEndpoint is a leaf endpoint stand-in: the embedded adapter.Endpoint supplies the rest
// of the interface; the tools endpoint path only asks for Type/Tag, Start and (optionally)
// WaitEndpointReady. It records every Start stage's Scope so a test can prove all four stages run
// in the SAME Scope the endpoint manager created for it.
type r3b45ToolsEndpoint struct {
	adapter.Endpoint
	tag           string
	mu            sync.Mutex
	scopes        map[adapter.StartStage]*adapter.Scope
	stages        []adapter.StartStage
	cleanupOrder  []string
	failAt        adapter.StartStage
	failErr       error
	waitErr       error
	waitBlock     bool
	cleanupCnt    int
	orderRecorder *[]string
}

func (e *r3b45ToolsEndpoint) Type() string { return "r3b45" }
func (e *r3b45ToolsEndpoint) Tag() string  { return e.tag }

func (e *r3b45ToolsEndpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	e.mu.Lock()
	if e.scopes == nil {
		e.scopes = make(map[adapter.StartStage]*adapter.Scope)
	}
	e.scopes[stage] = scope
	e.stages = append(e.stages, stage)
	recorder := e.orderRecorder
	if recorder != nil {
		*recorder = append(*recorder, fmt.Sprintf("%s:%s", e.tag, stage))
	}
	failAt, failErr := e.failAt, e.failErr
	e.mu.Unlock()
	if failAt == stage && failErr != nil {
		return failErr
	}
	stageName := stage.String()
	scope.Add(func() error {
		e.mu.Lock()
		e.cleanupOrder = append(e.cleanupOrder, stageName)
		e.cleanupCnt++
		e.mu.Unlock()
		return nil
	})
	return nil
}

func (e *r3b45ToolsEndpoint) WaitEndpointReady(ctx context.Context) error {
	if e.waitBlock {
		<-ctx.Done()
		return ctx.Err()
	}
	return e.waitErr
}

type r3b45EndpointRegistry struct {
	adapter.EndpointRegistry
	byTag map[string]adapter.Endpoint
}

func (r *r3b45EndpointRegistry) Create(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, _ string, _ any) (adapter.Endpoint, error) {
	return r.byTag[tag], nil
}

// newR3B45ToolsManager builds the real lifecycle shape of a full Box for the given endpoints:
// one endpoint.Manager started through a root Scope at Initialize, then StartEndpoint per endpoint.
// The manager owns the per-endpoint Scope every later stage must reuse.
func newR3B45ToolsManager(t *testing.T, endpoints ...adapter.Endpoint) (*adapter.Scope, *endpointmgr.Manager) {
	t.Helper()
	root := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	registry := &r3b45EndpointRegistry{byTag: make(map[string]adapter.Endpoint)}
	for _, ep := range endpoints {
		registry.byTag[ep.Tag()] = ep
	}
	manager := endpointmgr.NewManager(registry)
	for _, ep := range endpoints {
		require.NoError(t, manager.Create(context.Background(), nil, nil, ep.Tag(), ep.Type(), nil))
	}
	require.NoError(t, root.Start("endpoint", manager, adapter.StartStateInitialize))
	for _, ep := range endpoints {
		require.NoError(t, manager.StartEndpoint(ep))
	}
	return root, manager
}

func TestR3B45ToolsEndpointStagesShareOneManagerOwnedScopeAndCleanupOnce(t *testing.T) {
	ep := &r3b45ToolsEndpoint{tag: "ep"}
	root, manager := newR3B45ToolsManager(t, ep)
	require.NoError(t, startToolsEndpointStages(manager, []adapter.Endpoint{ep}))
	require.Equal(t, []adapter.StartStage{
		adapter.StartStateInitialize, adapter.StartStateStart,
		adapter.StartStatePostStart, adapter.StartStateStarted,
	}, ep.stages)
	initializeScope := ep.scopes[adapter.StartStateInitialize]
	require.NotNil(t, initializeScope)
	require.Same(t, initializeScope, ep.scopes[adapter.StartStateStart],
		"the real initialize/start path shares the endpoint's manager-owned scope")
	require.Same(t, initializeScope, ep.scopes[adapter.StartStatePostStart],
		"post-start must reuse the manager-owned scope, not create a root child")
	require.Same(t, initializeScope, ep.scopes[adapter.StartStateStarted],
		"started must reuse the manager-owned scope")

	// Tool exit: one Scope, so the four stage cleanups drain in reverse stage order, once.
	require.NoError(t, root.Close())
	require.Equal(t, []string{"finish-start", "post-start", "start", "initialize"}, ep.cleanupOrder)
	require.Equal(t, 4, ep.cleanupCnt)
	require.NoError(t, root.Close())
	require.Equal(t, 4, ep.cleanupCnt, "the manager-owned cleanups must not run twice")
}

func TestR3B45ToolsEndpointStageFailureReusesManagerScopeAndKeepsCleanupsOwned(t *testing.T) {
	boom := errors.New("r3b45 post-start refused")
	ep := &r3b45ToolsEndpoint{tag: "failing", failAt: adapter.StartStatePostStart, failErr: boom}
	root, manager := newR3B45ToolsManager(t, ep)
	err := startToolsEndpointStages(manager, []adapter.Endpoint{ep})
	require.ErrorIs(t, err, boom)
	require.Equal(t, []adapter.StartStage{
		adapter.StartStateInitialize, adapter.StartStateStart, adapter.StartStatePostStart,
	}, ep.stages, "nothing after the failing endpoint may be started")
	require.Same(t, ep.scopes[adapter.StartStateInitialize], ep.scopes[adapter.StartStatePostStart],
		"the failing stage must still have received the manager-owned scope")

	// Failed midway: the Initialize/Start cleanups remain owned by that manager scope and are
	// released exactly once on Close (no root-level orphan, no double release).
	require.NoError(t, root.Close())
	require.Equal(t, []string{"start", "initialize"}, ep.cleanupOrder)
	require.Equal(t, 2, ep.cleanupCnt)
	require.NoError(t, root.Close())
	require.Equal(t, 2, ep.cleanupCnt)
}

func TestR3B45ToolsEndpointStagesRunDependenciesFirstInTheirOwnScopes(t *testing.T) {
	var order []string
	dep := &r3b45ToolsEndpoint{tag: "dep", orderRecorder: &order}
	root := &r3b45ToolsEndpoint{tag: "root", orderRecorder: &order}
	scope, manager := newR3B45ToolsManager(t, dep, root)
	require.NoError(t, startToolsEndpointStages(manager, []adapter.Endpoint{dep, root}))
	// Stage-outer like a full Box.Start: every endpoint's post-start (dependencies first), then
	// every endpoint's finish-start (dependencies first).
	require.Equal(t, []string{
		"dep:post-start", "root:post-start", "dep:finish-start", "root:finish-start",
	}, order[len(order)-4:]) // the prefix is the Initialize/Start stages newR3B45ToolsManager ran
	require.NotSame(t, dep.scopes[adapter.StartStateInitialize], root.scopes[adapter.StartStateInitialize],
		"each endpoint keeps its own scope inside the manager")
	require.NoError(t, scope.Close())
}

func TestR3B45ToolsEndpointWaitIsBoundedAndNamed(t *testing.T) {
	slow := &r3b45ToolsEndpoint{tag: "slow-tunnel", waitBlock: true}
	start := time.Now()
	err := waitToolsEndpointReady(context.Background(), 25*time.Millisecond, []adapter.Endpoint{slow})
	require.Error(t, err)
	require.Less(t, time.Since(start), time.Second, "the per-endpoint wait must end at its deadline")
	require.Contains(t, err.Error(), "wait for endpoint/r3b45[slow-tunnel]")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestR3B45ToolsEndpointWaitPassesThroughTerminalError(t *testing.T) {
	terminal := errors.New("rejected credentials")
	failing := &r3b45ToolsEndpoint{tag: "login-failed", waitErr: terminal}
	later := &r3b45ToolsEndpoint{tag: "later"}
	err := waitToolsEndpointReady(context.Background(), time.Second, []adapter.Endpoint{failing, later})
	require.ErrorIs(t, err, terminal)
	require.Contains(t, err.Error(), "wait for endpoint/r3b45[login-failed]")
}
