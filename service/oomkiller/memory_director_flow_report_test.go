package oomkiller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/route"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/stretchr/testify/require"
)

// m16LegacyReportEvent is the subset of powerreport.Recorder's events.jsonl row needed to join
// the old powerreport event chain to memoryDirector. It deliberately uses the public JSON names,
// not the private powerreport struct, so this is a real read-back of the exported host file.
type m16LegacyReportEvent struct {
	Type        string `json:"t"`
	At          string `json:"at"`
	EventID     uint64 `json:"eventId,omitempty"`
	ActionID    string `json:"actionId,omitempty"`
	Source      string `json:"source,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Stage       string `json:"stage,omitempty"`
	BeforeBytes uint64 `json:"beforeBytes,omitempty"`
	AfterBytes  uint64 `json:"afterBytes,omitempty"`
	GainBytes   uint64 `json:"gainBytes,omitempty"`
}

type m16HostFlowChain struct {
	ActionID            string                          `json:"actionId"`
	InstanceID          uint64                          `json:"instanceId,omitempty"`
	LifecycleGeneration uint64                          `json:"lifecycleGeneration,omitempty"`
	Authorization       *MemoryDirectorDecision         `json:"authorization,omitempty"`
	ExecutionEvents     []memoryDirectorEvent           `json:"executionEvents"`
	FlowReturn          *memoryDirectorFlowReturn       `json:"flowReturn,omitempty"`
	FootprintRetest     *MemoryDirectorRetest           `json:"footprintRetest,omitempty"`
	NextDecision        *MemoryDirectorFlowNextDecision `json:"nextDecision,omitempty"`
	LegacyReclaimEvents []m16LegacyReportEvent          `json:"legacyReclaimEvents"`
	Missing             []string                        `json:"missing,omitempty"`
	Complete            bool                            `json:"complete"`
}

type m16HostFlowReport struct {
	Schema              string                 `json:"schema"`
	ActionID            string                 `json:"actionId"`
	MemoryDirector      memoryDirectorReport   `json:"memoryDirector"`
	LegacyReclaimEvents []m16LegacyReportEvent `json:"legacyReclaimEvents"`
	Chain               m16HostFlowChain       `json:"chain"`
}

func m16BuildHostFlowChain(report memoryDirectorReport, actionID string, legacy []m16LegacyReportEvent) m16HostFlowChain {
	chain := m16HostFlowChain{ActionID: actionID, ExecutionEvents: []memoryDirectorEvent{}, LegacyReclaimEvents: []m16LegacyReportEvent{}}
	for index := range report.Decisions {
		decision := report.Decisions[index]
		if decision.Kind == MemoryDirectorDecisionAction && decision.Action.ActionID == actionID {
			copyDecision := decision
			chain.Authorization = &copyDecision
			chain.InstanceID = decision.InstanceID
			chain.LifecycleGeneration = decision.LifecycleGeneration
			break
		}
	}
	for _, event := range report.Events {
		if event.ActionID == actionID {
			chain.ExecutionEvents = append(chain.ExecutionEvents, event)
		}
	}
	for index := range report.FlowReturns {
		record := report.FlowReturns[index]
		if record.ActionID == actionID {
			copyRecord := record
			chain.FlowReturn = &copyRecord
			chain.FootprintRetest = record.Retest
			chain.NextDecision = record.NextDecision
			break
		}
	}
	for _, event := range legacy {
		if event.ActionID == actionID {
			chain.LegacyReclaimEvents = append(chain.LegacyReclaimEvents, event)
		}
	}

	missing := []string{}
	if chain.Authorization == nil {
		missing = append(missing, "authorization-decision")
	}
	hasStarted := false
	hasCompleted := false
	for _, event := range chain.ExecutionEvents {
		if event.Event == "started" {
			hasStarted = true
		}
		if event.Event == "completed" {
			hasCompleted = true
		}
	}
	if !hasStarted {
		missing = append(missing, "execution-started")
	}
	if !hasCompleted {
		missing = append(missing, "execution-receipt")
	}
	if chain.FlowReturn == nil {
		missing = append(missing, "flow-return")
	} else {
		switch chain.FlowReturn.State {
		case memoryDirectorFlowReturnStateCompleted:
		case memoryDirectorFlowReturnStateTimedOut:
			missing = append(missing, "flow-return-timeout")
			missing = append(missing, chain.FlowReturn.MissingAtTimeout...)
		default:
			missing = append(missing, "flow-return")
			missing = append(missing, chain.FlowReturn.Missing...)
		}
	}
	if chain.FootprintRetest == nil {
		missing = append(missing, "footprint-retest")
	}
	if chain.NextDecision == nil {
		missing = append(missing, "next-decision")
	}
	if len(chain.LegacyReclaimEvents) == 0 {
		missing = append(missing, "legacy-powerreport-event")
	}
	chain.Missing = missing
	chain.Complete = len(missing) == 0
	return chain
}

// m16WriteHostReport writes the actual host export to a test-owned file, optionally also to the
// evidence directory named by JJB_M16_FLOW_REPORT_DIR, then reads it back as JSON to prove the
// exported chain is readable. No production state is read by a second fabricated report path.
func m16WriteHostReport(t *testing.T, name string, report memoryDirectorReport, actionID string, legacy []m16LegacyReportEvent) m16HostFlowReport {
	t.Helper()
	chain := m16BuildHostFlowChain(report, actionID, legacy)
	document := m16HostFlowReport{
		Schema:              "jjb-mem02-m16-flow-retire-host-report/v1",
		ActionID:            actionID,
		MemoryDirector:      report,
		LegacyReclaimEvents: legacy,
		Chain:               chain,
	}
	encoded, err := json.MarshalIndent(document, "", "  ")
	require.NoError(t, err)
	name = filepath.Base(name)
	if directory := os.Getenv("JJB_M16_FLOW_REPORT_DIR"); directory != "" {
		require.NoError(t, os.MkdirAll(directory, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), append(encoded, '\n'), 0o644))
	}
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, encoded, 0o644))
	roundTrip, err := os.ReadFile(path)
	require.NoError(t, err)
	var decoded m16HostFlowReport
	require.NoError(t, json.Unmarshal(roundTrip, &decoded))
	require.Equal(t, actionID, decoded.ActionID)
	require.Equal(t, len(document.Chain.ExecutionEvents), len(decoded.Chain.ExecutionEvents))
	return decoded
}

func m16WireRealRouteFlowHost(t *testing.T, host *zeroIdleFixture) *route.ConnectionManager {
	t.Helper()
	timer := host.adaptiveTimer
	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	timer.connections = manager
	timer.connectionActivity = manager.ConnectionActivitySequence
	timer.connectionActivityBusy = manager.ConnectionActivityBusy
	timer.memoryDirectorFlowObservations = manager.FlowObservations
	timer.memoryDirectorFlowSummary = manager.FlowReclaimSummary
	timer.memoryDirectorFlowPublishPermit = manager.PublishFlowRetirePermit
	timer.memoryDirectorFlowRevokePermit = manager.RevokeFlowRetirePermit
	timer.memoryDirectorFlowRetirePermit = manager.RetireFlowWithPermit
	timer.memoryDirectorFlowPermitGate = manager.FlowRetirePermitGate()
	timer.memoryDirectorBudgetVersion = 7
	return manager
}

func m16CreateTwoRealActiveFlows(t *testing.T, manager *route.ConnectionManager) (*m5ActiveFlow, *m5ActiveFlow) {
	t.Helper()
	flowA := newM5ActiveFlow(t, manager)
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 1 || observations[0].CopyOwners != 2 {
			return false
		}
		return observations[0].ID != 0
	}, 3*time.Second, time.Millisecond)
	flowB := newM5ActiveFlow(t, manager)
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if observation.CopyOwners != 2 || !observation.Busy || observation.Reclaimable {
				return false
			}
		}
		return true
	}, 3*time.Second, time.Millisecond)
	m5ActiveRoundTrip(t, flowA.app, flowA.peer, "m16-report-a")
	m5ActiveRoundTrip(t, flowB.app, flowB.peer, "m16-report-b")
	return flowA, flowB
}

// TestMemoryDirectorFlowRetireHostReportChainsActionToNextDecision exports a real host report:
// real route ConnectionManager + two real active flows + real permit gate/owner receipt + real
// timer/planner/executor + real powerreport.Recorder. One ActionID joins authorization decision,
// execution events, the flow return ledger (copy-owner batch + disposal handle), the post-return
// footprint retest, the following decision, and the legacy powerreport reclaim event (now with
// additive actionId/source fields). The JSON is written and read back as a testable file.
func TestMemoryDirectorFlowRetireHostReportChainsActionToNextDecision(t *testing.T) {
	base := t.TempDir()
	recorder := powerreport.NewRecorder(powerreport.Options{
		BasePath:         base,
		SampleInterval:   time.Hour,
		GateInterval:     time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	recorderClosed := false
	t.Cleanup(func() {
		if !recorderClosed {
			_ = recorder.Close()
		}
	})
	host := newZeroIdleFixture(t, 45)
	host.observer.SetSink(recorder)
	manager := m16WireRealRouteFlowHost(t, host)
	m16CreateTwoRealActiveFlows(t, manager)

	host.setUsage(45)
	host.poll()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool {
		return manager.Count() == 1 && host.adaptiveTimer.executorIdle()
	}, 5*time.Second, time.Millisecond, "the real director must close exactly one active flow")
	host.adaptiveTimer.access.Lock()
	decision := host.adaptiveTimer.memoryDirectorLastDecision
	host.adaptiveTimer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindRetireFlow, decision.Action.Kind)
	actionID := decision.Action.ActionID
	require.NotEmpty(t, actionID)

	// Wait for the real route copy-owner batch and disposal channel to finish. The watcher
	// records completion before poll; then the poll consumes the immediate planner receipt and
	// links the terminal return to the fresh footprint retest + next decision.
	require.Eventually(t, func() bool {
		report := m16Report(t, host)
		for _, record := range report.FlowReturns {
			if record.ActionID == actionID && record.State == memoryDirectorFlowReturnStateCompleted {
				return true
			}
		}
		return false
	}, 5*time.Second, time.Millisecond, "the real route flow's copy/disposal handles must complete")
	host.poll()
	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, memoryDirectorFlowReturnStateCompleted, record.State)
	require.NotNil(t, record.CompletedAt)
	require.NotNil(t, record.CopyOwnersDoneAt)
	require.NotNil(t, record.DisposalDoneAt)
	require.Equal(t, 0, record.CopyOwnersRemaining)
	require.GreaterOrEqual(t, record.CopyOwnersTotal, 1)
	require.True(t, record.DisposalDone)
	require.NotNil(t, record.Retest)
	require.Equal(t, actionID, record.Retest.ActionID)
	require.NotNil(t, record.NextDecision)
	require.NotZero(t, record.NextDecision.Sequence)
	require.False(t, record.CompletedAt.Before(record.AcceptedAt))
	require.NotZero(t, record.PermissionVersion)

	// The legacy powerreport event must carry the same ActionID/source and preserve its old
	// kind/stage/bytes fields. It exists only after the poll drained the pending reclaim record.
	recorderClosed = true
	require.NoError(t, recorder.Close())
	reports, err := filepath.Glob(filepath.Join(base, powerreport.ReportsDirectoryName, "*", "events.jsonl"))
	require.NoError(t, err)
	require.Len(t, reports, 1, "the real powerreport recorder must archive one events.jsonl")
	content, err := os.ReadFile(reports[0])
	require.NoError(t, err)
	var legacyEvents []m16LegacyReportEvent
	for _, line := range splitNonEmptyLines(content) {
		var event m16LegacyReportEvent
		require.NoError(t, json.Unmarshal(line, &event), string(line))
		legacyEvents = append(legacyEvents, event)
	}
	matched := 0
	for _, event := range legacyEvents {
		if event.Type == "reclaim" && event.ActionID == actionID {
			matched++
			require.Equal(t, "memory-director", event.Source)
			require.Equal(t, "director", event.Kind)
			require.Contains(t, event.Stage, "flow-retire")
		}
	}
	require.Equal(t, 1, matched, "one legacy powerreport reclaim event must share the ActionID")
	require.Empty(t, report.MissingReceipts, "a fully linked host report must not leave a missing receipt")

	exported := m16WriteHostReport(t, "host-report.json", report, actionID, legacyEvents)
	require.True(t, exported.Chain.Complete, "missing=%v", exported.Chain.Missing)
	require.Empty(t, exported.Chain.Missing)
	require.NotNil(t, exported.Chain.Authorization)
	require.NotNil(t, exported.Chain.FlowReturn)
	require.NotNil(t, exported.Chain.FootprintRetest)
	require.NotNil(t, exported.Chain.NextDecision)
	require.Len(t, exported.Chain.LegacyReclaimEvents, 1)
	require.Equal(t, actionID, exported.Chain.Authorization.Action.ActionID)
	require.Equal(t, actionID, exported.Chain.FlowReturn.ActionID)
	require.Equal(t, actionID, exported.Chain.FootprintRetest.ActionID)
	require.Equal(t, record.NextDecision.Sequence, exported.Chain.NextDecision.Sequence)
	require.True(t, record.CompletedAt.Equal(*exported.Chain.FlowReturn.CompletedAt),
		"the exported JSON preserves the instant, even though time.Time location becomes UTC on decode")
	require.GreaterOrEqual(t, record.CopyOwnersTotal, 1)
}

func splitNonEmptyLines(content []byte) [][]byte {
	var lines [][]byte
	start := 0
	for index, b := range content {
		if b == '\n' {
			if index > start {
				lines = append(lines, content[start:index])
			}
			start = index + 1
		}
	}
	if start < len(content) {
		lines = append(lines, content[start:])
	}
	return lines
}

// Keep the adapter import live in this test file: the harness relies on the real
// FlowRetireReceipt/Accepted seam defined there.
var _ adapter.FlowRetireStatus = adapter.FlowRetireAccepted
