package oomkiller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/stretchr/testify/require"
)

// This closes the last seam between the real crisis executor and a real completed Power
// Report archive. The timer fixture drives the production policy with controlled footprint
// readings; the sink is the same non-blocking envelope used by daemon.registerPowerReport.
// The assertions read only the exported events.jsonl, not the observer's in-memory ring.
func TestPressureReclaimReachesCompletedPowerReportArchive(t *testing.T) {
	basePath := t.TempDir()
	if evidenceRoot := os.Getenv("JJB_MEM_DIAG_EVIDENCE_DIR"); evidenceRoot != "" {
		var err error
		basePath, err = os.MkdirTemp(evidenceRoot, "pressure-archive-")
		require.NoError(t, err)
	}
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour,
		FallbackInterval: time.Hour,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	sink := MemoryDiagnosticFunc(func(event MemoryDiagnosticEvent) {
		urgent := event.Kind == MemoryDiagnosticEventReclaim || event.Kind == MemoryDiagnosticEventGCRun || event.Kind == MemoryDiagnosticEventRebound
		manager.EnqueueMemoryDiagnostic(powerreport.MemoryDiagnosticEvent{
			Kind: "oom." + string(event.Kind), Source: "service/oomkiller",
			ActionID: event.ActionID, ObservationSeq: event.ObservationSequence,
			ObservedAt: event.At, Urgent: urgent, Payload: event,
		})
	})
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(sink)
	host.adaptiveTimer.diagnostics.Store(observer)
	// Same two forwards as registerPowerReport: the legacy reclaim event carries the executor's
	// own credited bytes, while the optional feed carries the per-layer detail.
	host.observer.SetSink(manager.Recorder())
	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	require.NoError(t, manager.Close())
	archives, err := os.ReadDir(filepath.Join(basePath, powerreport.ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	archive := filepath.Join(basePath, powerreport.ReportsDirectoryName, archives[0].Name())
	_, err = os.Stat(filepath.Join(archive, "report.complete"))
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(archive, "events.jsonl"))
	require.NoError(t, err)
	kinds := map[string]int{}
	var reclaim map[string]any
	var offer map[string]any
	var gcRuns []map[string]any
	for _, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		if event["t"] != "memory-diagnostic" {
			continue
		}
		diag, ok := event["memoryDiagnostics"].(map[string]any)
		require.True(t, ok)
		kind, _ := diag["kind"].(string)
		kinds[kind]++
		if kind == "oom.reclaim" {
			reclaim = diag
		}
		if kind == "oom.offer" {
			offer = diag
		}
		if kind == "oom.gc-run" {
			gcRuns = append(gcRuns, diag)
		}
	}
	require.Positive(t, kinds["oom.reclaim"], "the actual crisis reclaim must reach the disk archive")
	t.Logf("archived diagnostic kinds: %v", kinds)
	require.NotNil(t, reclaim, "missing exported oom.reclaim envelope")
	payload, ok := reclaim["payload"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "reclaim", payload["kind"])
	reclaimBody, ok := payload["reclaim"].(map[string]any)
	require.True(t, ok)
	steps, ok := reclaimBody["steps"].([]any)
	require.True(t, ok)
	require.Greater(t, len(steps), 1, "per-layer steps, not just the legacy final stage, must survive export")
	require.NotEmpty(t, gcRuns, "the real forced GC entries around the crisis must be archived")
	gcRun := gcRuns[0]["payload"].(map[string]any)["gcRun"].(map[string]any)
	require.Equal(t, "forced", gcRun["mode"])
	require.Equal(t, true, gcRun["executed"])
	require.NotEmpty(t, gcRun["trigger"])
	require.NotNil(t, offer)
	offerBody := offer["payload"].(map[string]any)["offer"].(map[string]any)
	attempts := offerBody["gateAttempts"].([]any)
	require.NotEmpty(t, attempts[0].(map[string]any)["blockedBy"])

	// The real observation is a separate later on-disk event; its timestamp/freshness cannot
	// replace the action's own before/after values.
	raw := string(content)
	require.Contains(t, raw, `"after-reclaim"`)
	require.Contains(t, raw, `"freshnessMs"`)
	require.Contains(t, raw, `"t":"reclaim"`, "legacy credited reclaim event must still be present")
}
