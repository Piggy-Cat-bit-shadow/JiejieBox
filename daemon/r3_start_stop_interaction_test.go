package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// startStoppingCleanupFault registers a real component cleanup at Initialize, then parks in the
// Start stage. That is the window a concurrent Stop can hit: cleanup already exists, a start error
// is about to be returned, and the Stop's interruptStart has set the lifecycle flag.
type startStoppingCleanupFault struct {
	tag          string
	cleanupCount *atomic.Int32
	entered      chan struct{}
	release      chan struct{}
	enterOnce    sync.Once
	releaseOnce  sync.Once
}

func (s *startStoppingCleanupFault) Tag() string  { return s.tag }
func (s *startStoppingCleanupFault) Type() string { return "start-stop-cleanup-fault" }
func (s *startStoppingCleanupFault) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.AddNamed("actual-start-stop-cleanup", func() error {
			s.cleanupCount.Add(1)
			return componentCleanupErr
		})
	}
	if stage == adapter.StartStateStart {
		s.enterOnce.Do(func() { close(s.entered) })
		<-s.release
		return componentStartErr
	}
	return nil
}

func (s *startStoppingCleanupFault) open() {
	s.releaseOnce.Do(func() { close(s.release) })
}

func newStartStoppingCleanupFaultService(t *testing.T) (*StartedService, *atomic.Int32, *startStoppingCleanupFault) {
	t.Helper()
	ctx := crossSystemContext(t, t.TempDir(), nil)
	registry := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	count := new(atomic.Int32)
	fault := &startStoppingCleanupFault{tag: "fault", cleanupCount: count, entered: make(chan struct{}), release: make(chan struct{})}
	boxservice.Register[cleanupFaultOptions](registry, "start-stop-cleanup-fault",
		func(_ context.Context, _ log.ContextLogger, tag string, _ cleanupFaultOptions) (adapter.Service, error) {
			fault.tag = tag
			return fault, nil
		})
	owner := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() {
		fault.open()
		_ = owner.CloseService()
		owner.Close()
	})
	return owner, count, fault
}

const startStoppingCleanupFaultProfile = `{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}],"services":[{"type":"start-stop-cleanup-fault","tag":"fault"}]}`

// TestConcurrentStopInterruptsFailingComponentStartAndKeepsCleanupVisible runs a real Box start
// whose component registers cleanup at Initialize and then blocks in its Start stage where it will
// return a start error. While parked there, a concurrent CloseService marks the in-flight start
// interrupted. The interruption must win cleanly: same nil-error Interrupted contract, the real
// cleanup runs exactly once with its error visible in the report, the service reaches terminal
// IDLE, and a subsequent clean start succeeds.
func TestConcurrentStopInterruptsFailingComponentStartAndKeepsCleanupVisible(t *testing.T) {
	owner, count, fault := newStartStoppingCleanupFaultService(t)
	type applyResult struct {
		report *ServiceChangeReport
		err    error
	}
	applyDone := make(chan applyResult, 1)
	go func() {
		report, err := owner.ApplyServiceChangeWithRequest(context.Background(), "failing-start-vs-stop", startStoppingCleanupFaultProfile, nil)
		applyDone <- applyResult{report: report, err: err}
	}()
	select {
	case <-fault.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the real component never reached its blocking Start stage")
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- owner.CloseService() }()
	require.Eventually(t, func() bool {
		owner.serviceAccess.RLock()
		defer owner.serviceAccess.RUnlock()
		return owner.startInterrupted
	}, 5*time.Second, time.Millisecond, "CloseService did not mark the in-flight start interrupted")
	fault.open()

	var applied applyResult
	select {
	case applied = <-applyDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the apply did not settle after the concurrent stop released the Start stage")
	}
	select {
	case stopErr := <-stopDone:
		require.NoError(t, stopErr, "Stop only requested interruption; the cleanup fault belongs to the interrupted report")
	case <-time.After(5 * time.Second):
		t.Fatal("the concurrent CloseService did not settle")
	}

	require.NoError(t, applied.err, "an interrupted start keeps the existing nil-error contract")
	require.NotNil(t, applied.report)
	require.Equal(t, ServiceChangeStatusInterrupted, applied.report.Status)
	require.Equal(t, "failing-start-vs-stop", applied.report.RequestID)
	require.Empty(t, applied.report.InstanceID, "nothing is running after the concurrent stop wins")
	require.Empty(t, applied.report.ActiveRevision)
	require.EqualValues(t, 1, count.Load(), "the real component cleanup runs exactly once")
	requireCleanupFailure(t, applied.report, ServiceCleanupStageCandidateStartInterrupted, componentCleanupErr)

	owner.serviceAccess.RLock()
	running := owner.instance
	status := owner.serviceStatus.Status
	interrupted := owner.startInterrupted
	owner.serviceAccess.RUnlock()
	require.Nil(t, running)
	require.Equal(t, ServiceStatus_IDLE, status, "the stop/start interaction must settle in terminal IDLE, not remain STARTING")
	require.False(t, interrupted, "the interrupted flag must be consumed by the start that it interrupted")

	next, err := owner.ApplyServiceChangeWithRequest(context.Background(), "clean-after-concurrent-stop", cleanupFaultCleanProfile, nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusStarted, next.Status)
	require.NotNil(t, owner.Instance())
	require.Equal(t, "clean-after-concurrent-stop", next.RequestID)
	require.Empty(t, next.CleanupFailures, "a later successful start does not inherit the interrupted candidate warning")
}
