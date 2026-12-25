package powerreport

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// D21-R enhanced-report cost group. It runs the SAME legacy action load as the shared harness
// plus the new report surface that a real daemon enables: one non-blocking oom.offer diagnostic
// per round, a checkpoint every 16 rounds, and an auxiliary resource snapshot on each periodic
// sample. The auxiliary payload is 4.4 KiB so a row resembles the measured production daemon
// sample (~5.6 KiB per row) rather than the 1.3 KiB host-only row. This is a host CPU/allocation/
// storage cost measurement, not device power.
func TestD21CostEnhanced(t *testing.T) {
	if os.Getenv("D21_COST_GROUP") != "enhanced" {
		t.Skip("set D21_COST_GROUP=enhanced (and D21_COST_ROUNDS) to run the enhanced-report cost group")
	}
	label := os.Getenv("D21_COST_LABEL")
	if label == "" {
		label = "enhanced"
	}
	rounds := d21CostRounds(t)
	auxData := json.RawMessage(`{"pad":"` + strings.Repeat("x", 4400) + `"}`)
	provider := func() AuxiliaryMemorySnapshot {
		return AuxiliaryMemorySnapshot{
			Provider: "d21.cost.equivalent", Generation: "d21-cost-generation",
			ObservedAt: time.Now(), Completeness: DiagnosticComplete, Data: auxData,
		}
	}
	var recorderRef *Recorder
	prepared := func() d21CostPrepared {
		basePath := t.TempDir()
		recorder := NewRecorder(Options{
			BasePath:                  basePath,
			GateInterval:              time.Hour,
			SampleInterval:            time.Hour,
			FlushInterval:             time.Hour,
			FallbackInterval:          time.Hour,
			AuxiliarySnapshot:         provider,
			ValidateAuxiliarySnapshot: func(AuxiliaryMemorySnapshot) bool { return true },
		})
		if err := recorder.Start(); err != nil {
			t.Fatal(err)
		}
		recorderRef = recorder
		time.Sleep(50 * time.Millisecond)
		return d21CostPrepared{recorder: recorder, basePath: basePath}
	}
	step := func(recorder *Recorder, round int) {
		before := 100 + round%5
		after := before - 3
		accepted := round%2 == 0
		recorder.RecordScreenState(round%2 == 0)
		recorder.RecordLockState(round%3 == 0)
		if round%2 == 0 {
			recorder.UpdateNetworkType("wifi")
			recorder.UpdateNetworkPath("wifi/eth0")
		} else {
			recorder.UpdateNetworkType("cellular")
			recorder.UpdateNetworkPath("cellular/rmnet0")
		}
		recorder.RecordServiceStart(d21CostFixedTime, round%2 == 0)
		recorder.RecordCloseAllRequested("d21-cost", &before)
		recorder.RecordCloseAllTraversal("d21-cost", &after, time.Millisecond, &accepted)
		recorder.RecordReclaimWithIdentity("pressure", "trim", time.Now(), 64<<20, 60<<20, 4<<20, false, time.Time{}, "d21-cost", "d21-action", "d21-cost")
		recorder.CountDNSQuery("example.com")
		recorder.CountConnectionOpened()
		recorder.Touch(DirectionOutbound, 1200, d21CostAttribution)
		recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: "oom.offer", Source: "d21.cost", Generation: "d21-cost-generation",
			ActionID: "d21-action", ObservationSeq: uint64(round + 1),
			Payload: map[string]any{"round": round, "gate": "cost-hardening"},
		})
		if round%16 == 0 {
			recorder.RecordMemoryCheckpoint(MemoryCheckpoint{
				Name: "cost-checkpoint", Source: "d21.cost", Generation: "d21-cost-generation",
				ActionID: "d21-action", ObservationSeq: uint64(round + 1),
			})
		}
		if round%8 == 0 {
			recorder.access.Lock()
			_ = recorder.sampleLockedWithAuxiliary(time.Now(), encodeAuxiliaryObservation(provider()))
			recorder.access.Unlock()
		}
		if round%512 == 511 {
			_ = recorder.flush(time.Now())
		}
	}
	result := d21MeasureCost(t, "enhanced", label, rounds, prepared, step)
	stats := recorderRef.samplingStatsDocument()
	t.Logf("D21_ENHANCED_STATS label=%s rounds=%d accepted=%d drained=%d pending=%d dropped=%d queueDropped=%d overflowDropped=%d recordsDropped=%d",
		label, result.Rounds, stats.DiagnosticsAccepted, stats.DiagnosticsDrained, stats.DiagnosticsPending,
		stats.DiagnosticsDropped, stats.DiagnosticsQueueDropped, stats.DiagnosticsOverflowDropped, stats.RecordsDropped)
	if stats.DiagnosticsQueueDropped != 0 || stats.DiagnosticsPending != 0 {
		t.Fatalf("the enhanced cost load overflowed or left diagnostics pending; the comparison is not equivalent: %+v", stats)
	}
}
