package box

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// r3b45ToolsEndpoint is a leaf endpoint stand-in: the embedded adapter.Endpoint supplies the rest
// of the interface; the tools endpoint path only asks for Type/Tag, Start and (optionally)
// WaitEndpointReady.
type r3b45ToolsEndpoint struct {
	adapter.Endpoint
	tag        string
	mu         sync.Mutex
	stages     []adapter.StartStage
	failAt     adapter.StartStage
	failErr    error
	waitErr    error
	waitBlock  bool
	cleanupCnt int
}

func (e *r3b45ToolsEndpoint) Type() string { return "r3b45" }
func (e *r3b45ToolsEndpoint) Tag() string  { return e.tag }

func (e *r3b45ToolsEndpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	e.mu.Lock()
	e.stages = append(e.stages, stage)
	failAt, failErr := e.failAt, e.failErr
	e.mu.Unlock()
	if failAt == stage && failErr != nil {
		return failErr
	}
	if stage == adapter.StartStatePostStart {
		scope.Add(func() error {
			e.mu.Lock()
			e.cleanupCnt++
			e.mu.Unlock()
			return nil
		})
	}
	return nil
}

func (e *r3b45ToolsEndpoint) WaitEndpointReady(ctx context.Context) error {
	if e.waitBlock {
		<-ctx.Done()
		return ctx.Err()
	}
	return e.waitErr
}

func newR3B45ToolsScope() *adapter.Scope {
	return adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
}

func TestR3B45ToolsEndpointStagesDependenciesFirstPostStartThenStarted(t *testing.T) {
	scope := newR3B45ToolsScope()
	dep := &r3b45ToolsEndpoint{tag: "dep"}
	root := &r3b45ToolsEndpoint{tag: "root"}
	require.NoError(t, startToolsEndpointStages(scope, []adapter.Endpoint{dep, root}))
	require.Equal(t, []adapter.StartStage{adapter.StartStatePostStart, adapter.StartStateStarted}, dep.stages)
	require.Equal(t, []adapter.StartStage{adapter.StartStatePostStart, adapter.StartStateStarted}, root.stages)
	// Tool exit: the Box Scope releases the endpoint's cleanup exactly once.
	require.NoError(t, scope.Close())
	require.Equal(t, 1, dep.cleanupCnt)
	require.Equal(t, 1, root.cleanupCnt)
	require.NoError(t, scope.Close())
	require.Equal(t, 1, dep.cleanupCnt)
}

func TestR3B45ToolsEndpointStageFailureStopsTheChain(t *testing.T) {
	scope := newR3B45ToolsScope()
	boom := errors.New("r3b45 post-start refused")
	failing := &r3b45ToolsEndpoint{tag: "failing", failAt: adapter.StartStatePostStart, failErr: boom}
	after := &r3b45ToolsEndpoint{tag: "after"}
	err := startToolsEndpointStages(scope, []adapter.Endpoint{failing, after})
	require.ErrorIs(t, err, boom)
	require.Len(t, after.stages, 0, "nothing after the failing endpoint may be started")
	require.Equal(t, []adapter.StartStage{adapter.StartStatePostStart}, failing.stages)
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
	require.True(t, strings.Contains(err.Error(), "wait for endpoint/r3b45[login-failed]"))
}
