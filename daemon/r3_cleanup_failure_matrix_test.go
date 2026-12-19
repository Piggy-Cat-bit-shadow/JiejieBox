package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

var (
	componentCleanupErr = errors.New("actual component cleanup failed")
	componentStartErr   = errors.New("actual component start failed")
)

type cleanupFaultOptions struct {
	FailStart bool `json:"fail_start,omitempty"`
	Interrupt bool `json:"interrupt,omitempty"`
}

type cleanupFaultLifecycle struct {
	tag          string
	options      cleanupFaultOptions
	cleanupCount *atomic.Int32
	interrupt    func()
}

func (s *cleanupFaultLifecycle) Tag() string  { return s.tag }
func (s *cleanupFaultLifecycle) Type() string { return "cleanup-fault-lifecycle" }
func (s *cleanupFaultLifecycle) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.AddNamed("actual-test-cleanup", func() error {
			s.cleanupCount.Add(1)
			return componentCleanupErr
		})
	}
	if stage == adapter.StartStateStart {
		if s.options.Interrupt {
			s.interrupt()
		}
		if s.options.FailStart {
			return componentStartErr
		}
	}
	return nil
}

func newCleanupFaultService(t *testing.T) (*StartedService, *atomic.Int32) {
	t.Helper()
	return newCleanupFaultServiceWithRecovery(t, "", false)
}

func newCleanupFaultServiceWithRecovery(t *testing.T, directory string, recover bool) (*StartedService, *atomic.Int32) {
	t.Helper()
	ctx := crossSystemContext(t, t.TempDir(), nil)
	registry := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	var owner *StartedService
	count := new(atomic.Int32)
	boxservice.Register[cleanupFaultOptions](registry, "cleanup-fault-lifecycle",
		func(_ context.Context, _ log.ContextLogger, tag string, opts cleanupFaultOptions) (adapter.Service, error) {
			return &cleanupFaultLifecycle{tag: tag, options: opts, cleanupCount: count, interrupt: owner.interruptStart}, nil
		})
	owner = NewStartedService(ServiceOptions{
		Context:                 ctx,
		ConfigRecoveryDirectory: directory,
		RecoverToLastGood:       recover,
	})
	t.Cleanup(func() { _ = owner.CloseService(); owner.Close() })
	return owner, count
}

const cleanupFaultCloseProfile = `{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}],"services":[{"type":"cleanup-fault-lifecycle","tag":"fault"}]}`
const cleanupFaultStartProfile = `{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}],"services":[{"type":"cleanup-fault-lifecycle","tag":"fault","fail_start":true}]}`
const cleanupFaultInterruptProfile = `{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}],"services":[{"type":"cleanup-fault-lifecycle","tag":"fault","interrupt":true}]}`
const cleanupFaultCleanProfile = `{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}]}`

func requireCleanupFailure(t *testing.T, report *ServiceChangeReport, stage string, err error) ServiceCleanupFailure {
	t.Helper()
	for _, failure := range report.CleanupFailures {
		if failure.Stage == stage && strings.Contains(failure.Error, err.Error()) {
			require.NotEmpty(t, failure.InstanceID, "cleanup failure must retain the failed instance identity")
			require.NotEmpty(t, failure.Revision, "cleanup failure must retain the failed revision")
			return failure
		}
	}
	t.Fatalf("cleanup failure %q stage=%s not present in report: %+v", err, stage, report.CleanupFailures)
	return ServiceCleanupFailure{}
}

func decodeCleanupReport(t *testing.T, report *ServiceChangeReport) map[string]any {
	t.Helper()
	wire, err := json.Marshal(report)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(wire, &decoded))
	return decoded
}

func TestReloadRetainsActualOldGenerationCleanupError(t *testing.T) {
	owner, count := newCleanupFaultService(t)
	require.NoError(t, owner.StartOrReloadService(context.Background(), cleanupFaultCloseProfile, nil))
	old := owner.Instance()
	oldIdentity := owner.ServiceIdentity()
	receipt, err := owner.ApplyServiceChangeWithRequest(context.Background(), "reload-with-close-failure", cleanupFaultCleanProfile, nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusRestarted, receipt.Status)
	require.NotSame(t, old, owner.Instance())
	require.Equal(t, owner.ServiceIdentity(), ServiceIdentity{InstanceID: receipt.InstanceID, ActiveRevision: receipt.ActiveRevision},
		"the report names the healthy replacement, not the failed old generation")
	require.EqualValues(t, 1, count.Load())
	failure := requireCleanupFailure(t, receipt, ServiceCleanupStagePreviousGeneration, componentCleanupErr)
	require.Equal(t, oldIdentity.InstanceID, failure.InstanceID)
	require.Equal(t, oldIdentity.ActiveRevision, failure.Revision)
	require.Contains(t, string(mustCleanupJSON(t, receipt)), componentCleanupErr.Error(),
		"the old scope's actual cleanup error must survive the JSON apply receipt")
	require.True(t, owner.LastServiceChange() != nil)
	// The old warning must not become sticky on a later clean reload.
	next, err := owner.ApplyServiceChange(context.Background(), ruleConfig, nil)
	require.NoError(t, err)
	require.Empty(t, next.CleanupFailures, "a later clean apply must not inherit an old generation's warning")
}

func mustCleanupJSON(t *testing.T, report *ServiceChangeReport) []byte {
	t.Helper()
	wire, err := json.Marshal(report)
	require.NoError(t, err)
	return wire
}

func TestFailedStartPreservesActualCleanupError(t *testing.T) {
	owner, count := newCleanupFaultService(t)
	receipt, err := owner.ApplyServiceChange(context.Background(), cleanupFaultStartProfile, nil)
	require.ErrorIs(t, err, componentStartErr)
	require.ErrorIs(t, err, componentCleanupErr, "the error already returned by the real Box.Close was discarded")
	require.Equal(t, ServiceChangeStatusFailed, receipt.Status)
	require.Nil(t, owner.Instance())
	require.EqualValues(t, 1, count.Load())
	failure := requireCleanupFailure(t, receipt, ServiceCleanupStageCandidateStartFailed, componentCleanupErr)
	require.Contains(t, failure.Error, componentCleanupErr.Error())
	require.NotEmpty(t, failure.Revision)

	// Subsequent clean start must still work and must not carry the failed attempt's cleanup warning.
	require.NoError(t, owner.StartOrReloadService(context.Background(), cleanupFaultCleanProfile, nil))
	require.NotNil(t, owner.Instance())
	require.Empty(t, owner.LastServiceChange().CleanupFailures)
}

func TestInterruptedStartPreservesActualCleanupError(t *testing.T) {
	owner, count := newCleanupFaultService(t)
	receipt, err := owner.ApplyServiceChange(context.Background(), cleanupFaultInterruptProfile, nil)
	require.NoError(t, err, "interrupted start keeps the existing nil-error contract")
	require.Equal(t, ServiceChangeStatusInterrupted, receipt.Status)
	require.Nil(t, owner.Instance())
	require.EqualValues(t, 1, count.Load())
	requireCleanupFailure(t, receipt, ServiceCleanupStageCandidateStartInterrupted, componentCleanupErr)
	require.Contains(t, string(mustCleanupJSON(t, receipt)), componentCleanupErr.Error(),
		"interrupt cleanup failure must survive the JSON apply receipt")
}

func TestFailedCandidateCleanupFailureSurvivesLastGoodRecovery(t *testing.T) {
	directory := t.TempDir()
	owner, count := newCleanupFaultServiceWithRecovery(t, directory, true)
	require.NoError(t, owner.StartOrReloadService(context.Background(), minimalConfig, nil))
	before := owner.Instance()
	require.NotNil(t, before)

	receipt, err := owner.ApplyServiceChange(context.Background(), cleanupFaultStartProfile, nil)
	require.NoError(t, err, "last-good recovery returns nil with a Recovered report")
	require.Equal(t, ServiceChangeStatusRecovered, receipt.Status)
	require.NotNil(t, owner.Instance(), "last-good profile is running again")
	require.NotSame(t, before, owner.Instance())
	require.Equal(t, configRevisionOf(minimalConfig), receipt.ActiveRevision)
	require.EqualValues(t, 1, count.Load())
	require.Contains(t, receipt.Reason, componentStartErr.Error(), "the original candidate start fault is retained")
	require.Contains(t, receipt.Reason, componentCleanupErr.Error(), "the candidate cleanup fault is retained")
	failure := requireCleanupFailure(t, receipt, ServiceCleanupStageCandidateStartFailed, componentCleanupErr)
	require.Equal(t, configRevisionOf(cleanupFaultStartProfile), failure.Revision)
	require.NotEmpty(t, failure.InstanceID)
	require.Equal(t, receipt.InstanceID, owner.currentInstanceID(), "the report's instance identity is the recovered generation")
	info := owner.LastConfigRecovery()
	require.NotNil(t, info)
	require.Equal(t, configRevisionOf(cleanupFaultStartProfile), info.FailedRevision)
}
