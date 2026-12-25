package oomkiller

// r5: an in-memory observer/planner assertion is not enough for the ordinary archive chain.
// This drives the real PowerReport manager with the same non-blocking diagnostic/reclaim sinks
// used by the daemon wiring, closes it into a completed on-disk report, and reads the exported
// events.jsonl back. The single selected ActionID must join the selection offer, layered
// diagnostic steps, actual forced GC run, terminal reclaim row, and the receipt/retest offer.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/stretchr/testify/require"
)

func TestDirectorOrdinaryActualPowerReportExportSharesActionIDChain(t *testing.T) {
	basePath := t.TempDir()
	if evidenceRoot := os.Getenv("JJB_MEM_DIAG_EVIDENCE_DIR"); evidenceRoot != "" {
		var err error
		basePath, err = os.MkdirTemp(evidenceRoot, "ordinary-r5-archive-")
		require.NoError(t, err)
	}
	t.Logf("ordinary archive base: %s", basePath)
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour,
		FallbackInterval: time.Hour,
		ConnectionStats: func() powerreport.ConnectionStats {
			return powerreport.ConnectionStats{Generation: "ordinary-r5-generation", Active: 5, Closed: 1, Available: true}
		},
	}))
	closed := false
	closeManager := func() {
		t.Helper()
		if closed {
			return
		}
		closed = true
		require.NoError(t, manager.Close())
	}
	t.Cleanup(func() {
		if !closed {
			_ = manager.Close()
		}
	})

	// The same diagnostic envelope shape as daemon.registerPowerReport's sink.
	sink := MemoryDiagnosticFunc(func(event MemoryDiagnosticEvent) {
		urgent := event.Kind == MemoryDiagnosticEventReclaim || event.Kind == MemoryDiagnosticEventGCRun || event.Kind == MemoryDiagnosticEventRebound
		manager.EnqueueMemoryDiagnostic(powerreport.MemoryDiagnosticEvent{
			Kind: "oom." + string(event.Kind), Source: "service/oomkiller",
			Generation: "ordinary-r5-generation", ActionID: event.ActionID, ObservationSeq: event.ObservationSequence,
			ObservedAt: event.At, Urgent: urgent, Payload: event,
		})
	})
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	observer := newMemoryDiagnosticObserver(sink)
	timer.diagnostics.Store(observer)
	// Same two forwards as registerPowerReport: the legacy reclaim row carries executor stats and
	// the optional feed carries per-layer detail/GC/offer rows.
	host.observer.SetSink(manager.Recorder())
	enterTriggeredAndWaitCrisis(t, host)

	// Let the ordinary Director action really run cache -> pools -> runtime with a forced GC.
	timer.trimCaches = func(context.Context) int { return 0 }
	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	host.setUsage(41)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	actionID := selected.ActionID
	require.NotEmpty(t, actionID)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)

	// Next real poll applies the receipt and records its Retest; the ordinary action ran layers
	// without a measured drop, so both views classify it as low-yield.
	host.pollStable()
	decision := host.report(t).LastDecision
	require.True(t, decision.ReceiptApplied, decision.Reason)
	require.Equal(t, MemoryDirectorOutcomeLowYield, decision.Outcome)
	require.NotNil(t, decision.Retest)
	require.Equal(t, actionID, decision.Retest.ActionID)
	require.Zero(t, decision.CreditedBytes)
	closeManager()

	entries, err := os.ReadDir(filepath.Join(basePath, powerreport.ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	archivePath := filepath.Join(basePath, powerreport.ReportsDirectoryName, entries[0].Name())
	_, err = os.Stat(filepath.Join(archivePath, "report.complete"))
	require.NoError(t, err, "the on-disk report must be a completed export")
	content, err := os.ReadFile(filepath.Join(archivePath, "events.jsonl"))
	require.NoError(t, err)
	raw := string(content)
	require.Contains(t, raw, actionID)

	var legacyReclaim map[string]any
	var diagnosticReclaim map[string]any
	var selectionOffer map[string]any
	var resultOffer map[string]any
	var gcRuns []map[string]any
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		switch event["t"] {
		case "reclaim":
			got, _ := event["actionId"].(string)
			if got == actionID {
				legacyReclaim = event
			}
		case "memory-diagnostic":
			diag, ok := event["memoryDiagnostics"].(map[string]any)
			if !ok {
				continue
			}
			got, _ := diag["actionId"].(string)
			if got != actionID {
				continue
			}
			kind, _ := diag["kind"].(string)
			payload, _ := diag["payload"].(map[string]any)
			switch kind {
			case "oom.offer":
				offer, _ := payload["offer"].(map[string]any)
				if offer == nil {
					continue
				}
				if decisionKind, _ := offer["decisionKind"].(string); decisionKind == "action" {
					selectionOffer = offer
				}
				if applied, _ := offer["receiptApplied"].(bool); applied {
					resultOffer = offer
				}
			case "oom.reclaim":
				diagnosticReclaim, _ = payload["reclaim"].(map[string]any)
			case "oom.gc-run":
				gcRuns = append(gcRuns, payload)
			}
		}
	}

	require.NotNil(t, selectionOffer, "the exported archive must contain the Director action selection")
	require.Equal(t, actionID, selectionOffer["actionId"])
	require.Equal(t, "action", selectionOffer["decisionKind"])
	require.NotEmpty(t, selectionOffer["observationSeq"], "selection is tied to its observation")
	require.NotNil(t, diagnosticReclaim, "the exported archive must contain the layered diagnostic result")
	require.Equal(t, actionID, diagnosticReclaim["actionId"])
	require.Equal(t, "runtime", diagnosticReclaim["stage"])
	require.Equal(t, "idle", diagnosticReclaim["gcTrigger"])
	require.Equal(t, "forced", diagnosticReclaim["gcMode"])
	require.Equal(t, true, diagnosticReclaim["lowYield"])
	require.EqualValues(t, 0, diagnosticReclaim["gainBytes"])
	steps, ok := diagnosticReclaim["steps"].([]any)
	require.True(t, ok)
	layerNames := map[string]bool{}
	for _, rawStep := range steps {
		step, _ := rawStep.(map[string]any)
		if ran, _ := step["executed"].(bool); ran {
			name, _ := step["name"].(string)
			layerNames[name] = true
		}
	}
	for _, layer := range []string{reclaimLayerCache, reclaimLayerPools, reclaimLayerRuntime} {
		require.True(t, layerNames[layer], "the exported per-layer steps must include executed %s", layer)
	}
	require.NotEmpty(t, gcRuns, "the exported archive must include the real forced GC row")
	gcMatched := false
	for _, payload := range gcRuns {
		gcRun, _ := payload["gcRun"].(map[string]any)
		if gcRun == nil || payload["actionId"] != actionID {
			continue
		}
		if executed, _ := gcRun["executed"].(bool); executed {
			gcMatched = true
			require.Equal(t, "forced", gcRun["mode"])
			require.Equal(t, true, payload["actionId"] == actionID)
		}
	}
	require.True(t, gcMatched, "a real executed GC row must carry the selected ActionID")

	require.NotNil(t, legacyReclaim, "the exported archive must contain the executor's legacy reclaim row")
	require.Equal(t, actionID, legacyReclaim["actionId"])
	require.Equal(t, "runtime", legacyReclaim["stage"])
	require.Equal(t, true, legacyReclaim["lowYield"])
	if gain, ok := legacyReclaim["gainBytes"]; ok {
		require.EqualValues(t, 0, gain, "the omitted zero-gain export field must not claim a gain")
	}

	require.NotNil(t, resultOffer, "the exported archive must contain the terminal receipt/retest offer")
	require.Equal(t, actionID, resultOffer["actionId"])
	require.Equal(t, true, resultOffer["receiptApplied"])
	require.Equal(t, "low-yield", resultOffer["outcome"])
	require.EqualValues(t, 0, resultOffer["creditedBytes"])
	retest, ok := resultOffer["retest"].(map[string]any)
	require.True(t, ok, "the exported terminal offer must carry its retest")
	require.Equal(t, actionID, retest["actionId"], "the exported retest must join the same ActionID")
	require.Equal(t, true, retest["known"])
}
