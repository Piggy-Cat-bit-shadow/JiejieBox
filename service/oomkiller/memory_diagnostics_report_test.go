package oomkiller

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
		ConnectionStats: func() powerreport.ConnectionStats {
			return powerreport.ConnectionStats{Generation: "box-generation-report", Active: 5, Closed: 1, Available: true}
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	sink := MemoryDiagnosticFunc(func(event MemoryDiagnosticEvent) {
		urgent := event.Kind == MemoryDiagnosticEventReclaim || event.Kind == MemoryDiagnosticEventGCRun || event.Kind == MemoryDiagnosticEventRebound
		manager.EnqueueMemoryDiagnostic(powerreport.MemoryDiagnosticEvent{
			Kind: "oom." + string(event.Kind), Source: "service/oomkiller",
			Generation: "box-generation-report", ActionID: event.ActionID, ObservationSeq: event.ObservationSequence,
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
	// Fewer than five seconds after completion: the next high-frequency poll sees 46 MiB
	// against the executor's 45 MiB afterBytes. No periodic timeline sample exists at this
	// cadence (SampleInterval is one hour); the generic action-end watch still must report it.
	host.advance(500 * time.Millisecond)
	reboundSetUsageMiB(host, 46)
	host.pollStable()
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
	var actionEndRebound map[string]any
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
		if kind == "oom.rebound" {
			body, _ := diag["payload"].(map[string]any)
			if body != nil && body["rebound"] != nil {
				if rebound, ok := body["rebound"].(map[string]any); ok && rebound["source"] == "action-end" {
					actionEndRebound = rebound
				}
			}
		}
	}
	require.Positive(t, kinds["oom.reclaim"], "the actual crisis reclaim must reach the disk archive")
	t.Logf("archived diagnostic kinds: %v", kinds)
	require.NotNil(t, reclaim, "missing exported oom.reclaim envelope")
	payload, ok := reclaim["payload"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "reclaim", payload["kind"])
	actionID, _ := payload["actionId"].(string)
	require.NotEmpty(t, actionID, "non-director crisis must receive one action identity")
	require.Equal(t, actionID, reclaim["actionId"])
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
	var legacyActionID string
	var afterReclaimGen, afterActionGen string
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		switch event["t"] {
		case "reclaim":
			legacyActionID, _ = event["actionId"].(string)
			require.Equal(t, actionID, legacyActionID, "legacy and layered events must share the executor-assigned identity")
		case "memory-observation":
			diag := event["memoryDiagnostics"].(map[string]any)
			switch diag["checkpoint"] {
			case "after-reclaim":
				afterReclaimGen, _ = diag["generation"].(string)
				require.Equal(t, actionID, diag["actionId"])
			case "after-reclaim-action":
				afterActionGen, _ = diag["generation"].(string)
				require.Equal(t, actionID, diag["actionId"])
			}
		}
	}
	require.Equal(t, "box-generation-report", afterReclaimGen)
	require.Equal(t, "box-generation-report", afterActionGen)
	for _, gc := range gcRuns {
		require.Equal(t, actionID, gc["actionId"], "forced GC entries inside this action must carry its identity")
	}
	require.NotNil(t, actionEndRebound, "generic action-end rebound must be archived even without a periodic sample")
	require.Equal(t, actionID, actionEndRebound["actionId"])
	require.Equal(t, "first-rise", actionEndRebound["event"])
	require.Equal(t, "executor-afterBytes", actionEndRebound["baseSource"])
	require.EqualValues(t, 47185920, actionEndRebound["baseFootprintBytes"])
	require.EqualValues(t, 46*1024*1024, actionEndRebound["footprintBytes"])
}

// Negative control for the generic action-end watch: only a valid sample from the same
// generation can become a rise. A late old-generation poll closes the watch as an event but
// never becomes a first-rise or new-max for the new generation.
func TestGenericActionReboundWatchRejectsOldGenerationPoll(t *testing.T) {
	observer := newMemoryDiagnosticObserver(nil)
	timer := &adaptiveTimer{}
	timer.diagnostics.Store(observer)
	now := time.Unix(100, 0)
	base := uint64(8 * 1024 * 1024)
	timer.pendingActionRebound.Store(&memoryDiagnosticActionBaseline{
		ActionID: "reclaim-crisis-i000001-000001", FootprintBytes: base,
		At: now.Add(-100 * time.Millisecond), Generation: 2, Watermark: 9,
	})
	timer.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
		Known: true, Generation: 2, FootprintBytes: base + defaultIdleBenefitFloor,
	}, 10, now)
	first := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventRebound)
	require.Equal(t, "first-rise", first.Rebound.Event)
	require.Equal(t, "action-end", first.Rebound.Source)
	require.Equal(t, "executor-afterBytes", first.Rebound.BaseSource)
	require.Equal(t, "reclaim-crisis-i000001-000001", first.ActionID)
	require.Equal(t, int64(defaultIdleBenefitFloor), first.Rebound.DeltaBytes)

	// A stale poll from the retired generation arrives later: it closes the watch explicitly
	// and its high footprint must not appear as rebound evidence.
	timer.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
		Known: true, Generation: 1, FootprintBytes: base + 4*defaultIdleBenefitFloor,
	}, 11, now.Add(time.Millisecond))
	snapshot := observer.Snapshot()
	rebounds := diagEventsOfKind(snapshot, MemoryDiagnosticEventRebound)
	require.NotEmpty(t, rebounds)
	var closedOld *MemoryDiagnosticRebound
	for _, event := range rebounds {
		if event.Rebound != nil && event.Rebound.Closed && event.Rebound.CloseReason == "generation-changed" {
			closedOld = event.Rebound
		}
	}
	require.NotNil(t, closedOld, "late old-generation sample must close the watch with an explicit reason")
	require.Equal(t, uint64(11), closedOld.ObservationSequence)
}

// D18-r2 independent counterexample, kept as a permanent regression: an already-allocated
// sequence is not newer than the action's watermark, and the generation frozen at completion
// (not the generation observed when the executor is finally consumed) decides attribution.
func TestGenericActionReboundWatchRequiresFrozenGenerationAndNewerWatermark(t *testing.T) {
	now := time.Unix(100, 0)
	for _, scenario := range []struct {
		name       string
		sequence   uint64
		generation uint64
		wantRise   bool
	}{
		{"allocated-before-action", 10, 2, false},
		{"first-consumption-after-reload", 11, 3, false},
		{"strictly-newer-same-generation", 11, 2, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			observer := newMemoryDiagnosticObserver(nil)
			timer := &adaptiveTimer{memoryDirectorDNSGeneration: 2}
			timer.diagnostics.Store(observer)
			timer.observationSeq.Store(10)
			timer.stageMemoryDiagnostic(MemoryDiagnosticEvent{
				Kind: MemoryDiagnosticEventReclaim, ActionID: "review-action",
				Reclaim: &MemoryDiagnosticReclaim{
					ActionID: "review-action", Stage: "cache", At: now,
					AfterBytes: 45 << 20, Measured: true, Outcome: "completed",
				},
			})
			timer.memoryDirectorDNSGeneration = scenario.generation
			timer.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
				Generation: scenario.generation, Known: true, FootprintBytes: 46 << 20,
			}, scenario.sequence, now.Add(time.Millisecond))
			var rises int
			for _, event := range observer.Snapshot().Recent {
				if event.Kind == MemoryDiagnosticEventRebound && event.Rebound != nil && !event.Rebound.Closed {
					rises++
					require.Equal(t, "review-action", event.Rebound.ActionID)
					require.Equal(t, uint64(2), event.Rebound.Generation, "baseline identity stays frozen at action completion")
				}
			}
			if scenario.wantRise {
				require.Equal(t, 1, rises)
			} else {
				require.Zero(t, rises, "stale watermark or changed generation cannot be first-rise")
			}
		})
	}
}

// D18-r3 independent counterexample, kept as a permanent regression: an action completion
// without a valid measured afterBytes must not create a zero baseline. It emits one explicit
// closed result with no delta, and the following valid same-generation sample cannot become
// a first-rise for that action.
func TestGenericActionReboundRejectsInvalidCompletionBaseline(t *testing.T) {
	now := time.Unix(100, 0)
	for _, scenario := range []struct {
		name       string
		measured   bool
		afterBytes uint64
		wantReason string
	}{
		{"unmeasured-zero", false, 0, "action-end-unmeasured"},
		{"unmeasured-nonzero", false, 45 << 20, "action-end-unmeasured"},
		{"measured-zero-baseline", true, 0, "action-end-invalid-baseline"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			observer := newMemoryDiagnosticObserver(nil)
			timer := &adaptiveTimer{memoryDirectorDNSGeneration: 2}
			timer.diagnostics.Store(observer)
			timer.observationSeq.Store(10)
			timer.stageMemoryDiagnostic(MemoryDiagnosticEvent{
				Kind: MemoryDiagnosticEventReclaim, ActionID: "review-action",
				Reclaim: &MemoryDiagnosticReclaim{
					ActionID: "review-action", Stage: "cache (unmeasured)", At: now,
					AfterBytes: scenario.afterBytes, Measured: scenario.measured, Outcome: "unmeasured",
				},
			})
			rebounds := diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound)
			require.Len(t, rebounds, 1, "invalid completion is an explicit closed result, not a silent baseline")
			closed := rebounds[0].Rebound
			require.NotNil(t, closed)
			require.True(t, closed.Closed)
			require.Equal(t, scenario.wantReason, closed.CloseReason)
			require.Zero(t, closed.DeltaBytes, "an invalid baseline must never derive a delta")
			require.Equal(t, "review-action", closed.ActionID)
			require.EqualValues(t, 2, closed.Generation)
			require.Equal(t, scenario.afterBytes, closed.BaseFootprintBytes)
			require.Equal(t, scenario.afterBytes, closed.FootprintBytes)

			// The next valid same-generation sample is still just a sample: no first-rise,
			// new-max, or second closure for the invalid action.
			timer.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
				Generation: 2, Known: true, FootprintBytes: 46 << 20,
			}, 11, now.Add(time.Millisecond))
			rebounds = diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound)
			require.Len(t, rebounds, 1)
			for _, event := range rebounds {
				require.True(t, event.Rebound.Closed)
				require.Equal(t, scenario.wantReason, event.Rebound.CloseReason)
				require.Zero(t, event.Rebound.DeltaBytes)
			}
		})
	}
}

// A poll may already have allocated its sequence before the action completes and only be
// consumed later (sampling boundary/executor defer). That exact sequence is not newer than the
// action watermark. It stays pending without spawning a watch; the next strictly newer sample
// of the same generation is the positive first-rise.
func TestGenericActionReboundWaitsForSampleAllocatedAfterCompletion(t *testing.T) {
	observer := newMemoryDiagnosticObserver(nil)
	timer := &adaptiveTimer{memoryDirectorDNSGeneration: 2}
	timer.diagnostics.Store(observer)
	now := time.Unix(100, 0)
	timer.observationSeq.Store(11)
	timer.stageMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: MemoryDiagnosticEventReclaim, ActionID: "review-action",
		Reclaim: &MemoryDiagnosticReclaim{
			ActionID: "review-action", Stage: "cache", At: now,
			AfterBytes: 45 << 20, Measured: true, Outcome: "completed",
		},
	})
	// Sequence 11 was allocated before the completion and is consumed afterwards.
	timer.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
		Generation: 2, Known: true, FootprintBytes: 46 << 20,
	}, 11, now.Add(time.Millisecond))
	require.Empty(t, diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound),
		"same watermark sample must not become a rise or close the pending baseline")
	timer.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
		Generation: 2, Known: true, FootprintBytes: 46 << 20,
	}, 12, now.Add(2*time.Millisecond))
	rebounds := diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound)
	require.Len(t, rebounds, 1)
	require.Equal(t, "first-rise", rebounds[0].Rebound.Event)
	require.False(t, rebounds[0].Rebound.Closed)
	require.Equal(t, "review-action", rebounds[0].Rebound.ActionID)
	require.EqualValues(t, 12, rebounds[0].Rebound.ObservationSequence)
	require.Equal(t, int64(1<<20), rebounds[0].Rebound.DeltaBytes)
}

// Poll increments the generation under t.access while executor completion freezes it under
// releaseAccess. Production uses atomic helpers on both sides; run them concurrently so a
// -race-enabled toolchain can check the shared field and every frozen baseline stays within
// the generation interval observed around the completion.
func TestMemoryDirectorGenerationConcurrentAdvanceAndBaselineFreeze(t *testing.T) {
	observer := newMemoryDiagnosticObserver(nil)
	timer := &adaptiveTimer{memoryDirectorDNSGeneration: 7}
	timer.diagnostics.Store(observer)
	start := make(chan struct{})
	advanced := make(chan struct{})
	go func() {
		<-start
		for range 5000 {
			timer.advanceMemoryDirectorDNSGeneration()
			runtime.Gosched()
		}
		close(advanced)
	}()
	close(start)
	now := time.Unix(100, 0)
	for index := range 1500 {
		timer.observationSeq.Add(1)
		before := timer.currentMemoryDirectorDNSGeneration()
		timer.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: MemoryDiagnosticEventReclaim, ActionID: fmt.Sprintf("concurrent-%d", index),
			Reclaim: &MemoryDiagnosticReclaim{
				ActionID: fmt.Sprintf("concurrent-%d", index), Stage: "cache", At: now,
				AfterBytes: 45 << 20, Measured: true, Outcome: "completed",
			},
		})
		after := timer.currentMemoryDirectorDNSGeneration()
		pending := timer.pendingActionRebound.Load()
		require.NotNil(t, pending)
		require.GreaterOrEqual(t, pending.Generation, before)
		require.LessOrEqual(t, pending.Generation, after)
	}
	<-advanced
	require.EqualValues(t, 7+5000, timer.currentMemoryDirectorDNSGeneration())
}

// Optional bridge reads use the generation named by the last actual policy receipt rather
// than the permissive expectedBridgeGeneration==0 path once a bridge generation is known.
func TestPacketFlowBridgeGenerationUsesLatestPolicyReceipt(t *testing.T) {
	service := &Service{}
	require.Zero(t, service.PacketFlowBridgeGeneration())
	timer := &adaptiveTimer{}
	service.adaptiveTimer.Store(timer)
	require.Zero(t, service.PacketFlowBridgeGeneration(), "no outcome is unknown, not bridge generation zero")
	timer.memoryDirectorApplePolicyHasOutcome = true
	timer.memoryDirectorApplePolicyLastOutcome.BridgeGeneration = 41
	require.EqualValues(t, 41, service.PacketFlowBridgeGeneration())
}
