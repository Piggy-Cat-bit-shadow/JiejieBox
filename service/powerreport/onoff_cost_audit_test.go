package powerreport

import (
	"encoding/json"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

type powerReportOnOffAudit struct {
	Mode                   string  `json:"mode"`
	ElapsedMS              float64 `json:"elapsedMs"`
	CPUUserMS              float64 `json:"cpuUserMs"`
	CPUSystemMS            float64 `json:"cpuSystemMs"`
	AllocBytes             uint64  `json:"allocBytes"`
	AllocObjects           uint64  `json:"allocObjects"`
	WorkerTimerWakeups     uint64  `json:"workerTimerWakeups"`
	WorkerNotifyWakeups    uint64  `json:"workerNotifyWakeups"`
	WorkerProcessPasses    uint64  `json:"workerProcessPasses"`
	AuxiliaryProviderCalls uint64  `json:"auxiliaryProviderCalls"`
	HeapObjectsAfterGC     uint64  `json:"heapObjectsAfterGc"`
	Rows                   int     `json:"rows"`
	Events                 int     `json:"events"`
	ProfilesRetained       int     `json:"profilesRetained"`
	ProfileRunning         bool    `json:"profileRunning"`
}

// TestPowerReportOnOffIdleCostAudit is the reproducible, gated companion to the hot-path
// benchmarks. It measures a real recorder worker (production defaults, quick auxiliary
// provider, pushed Normal pressure) against an identical OFF process interval. Run with
// POWER_REPORT_COST_AUDIT=1; POWER_REPORT_COST_AUDIT_SECONDS defaults to 65 so one normal
// full-resource sample/tick is included. It is intentionally skipped in ordinary tests.
func TestPowerReportOnOffIdleCostAudit(t *testing.T) {
	if os.Getenv("POWER_REPORT_COST_AUDIT") != "1" {
		t.Skip("set POWER_REPORT_COST_AUDIT=1 to run the wall-clock ON/OFF audit")
	}
	seconds := 65
	if raw := os.Getenv("POWER_REPORT_COST_AUDIT_SECONDS"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			t.Fatalf("invalid POWER_REPORT_COST_AUDIT_SECONDS=%q", raw)
		}
		seconds = parsed
	}
	for _, mode := range []string{"off", "on"} {
		t.Run(mode, func(t *testing.T) {
			audit := powerReportOnOffAudit{Mode: mode}
			var recorder *Recorder
			var timerWakeBase, notifyWakeBase, providerBase uint64
			var providerCalls atomic.Uint64
			if mode == "on" {
				// Count only the provider calls; Data is deliberately small, so this arm is
				// idle scheduling/allocation overhead, not Apple's expensive full snapshot.
				recorder = NewRecorder(Options{
					BasePath:           t.TempDir(),
					MemoryPressure:     func() MemoryPressure { return MemoryPressureNormal },
					MemoryPressurePush: true,
					AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
						providerCalls.Add(1)
						return AuxiliaryMemorySnapshot{
							Provider: "onoff.audit.fast", Generation: "audit",
							ObservedAt: time.Now(), Data: map[string]any{"ok": true},
						}
					},
				})
				if err := recorder.Start(); err != nil {
					t.Fatal(err)
				}
				// Remove the one-time startup capture from the measured steady interval.
				deadline := time.Now().Add(5 * time.Second)
				for {
					recorder.access.Lock()
					ready := recorder.auxiliaryLatest != nil &&
						recorder.workerNotifyWakes.Load()+recorder.workerTimerWakes.Load() == 1
					recorder.access.Unlock()
					if ready {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("startup auxiliary capture did not finish in one wake")
					}
					time.Sleep(time.Millisecond)
				}
				timerWakeBase = recorder.workerTimerWakes.Load()
				notifyWakeBase = recorder.workerNotifyWakes.Load()
				providerBase = providerCalls.Load()
				// auxiliaryLatest publishes before the worker appends the resource event and
				// handles the report-start urgent flush. Let that startup pass fully settle
				// outside the measured steady-state interval.
				time.Sleep(100 * time.Millisecond)
				providerBase = providerCalls.Load()
			}

			// Reading process times/alloc counters happens outside the measured interval.
			// A GC before each arm makes the heap baseline comparable.
			runtime.GC()
			var beforeHeap runtime.MemStats
			runtime.ReadMemStats(&beforeHeap)
			usageBefore := readSystemUsage()
			started := time.Now()
			time.Sleep(time.Duration(seconds) * time.Second)
			elapsed := time.Since(started)
			usageAfter := readSystemUsage()
			var afterHeap runtime.MemStats
			runtime.ReadMemStats(&afterHeap)

			audit.ElapsedMS = float64(elapsed) / float64(time.Millisecond)
			if usageBefore.valid && usageAfter.valid {
				// systemUsage times are platform monotonic CPU nanoseconds.
				audit.CPUUserMS = float64(usageAfter.userTime-usageBefore.userTime) / float64(time.Millisecond)
				audit.CPUSystemMS = float64(usageAfter.systemTime-usageBefore.systemTime) / float64(time.Millisecond)
			}
			audit.AllocBytes = afterHeap.TotalAlloc - beforeHeap.TotalAlloc
			audit.AllocObjects = afterHeap.Mallocs - beforeHeap.Mallocs
			audit.HeapObjectsAfterGC = afterHeap.HeapObjects
			if recorder != nil {
				audit.WorkerTimerWakeups = recorder.workerTimerWakes.Load() - timerWakeBase
				audit.WorkerNotifyWakeups = recorder.workerNotifyWakes.Load() - notifyWakeBase
				audit.WorkerProcessPasses = audit.WorkerTimerWakeups + audit.WorkerNotifyWakeups
				audit.AuxiliaryProviderCalls = providerCalls.Load() - providerBase
				recorder.access.Lock()
				audit.Rows = len(recorder.rows)
				audit.Events = len(recorder.events)
				audit.ProfilesRetained = len(recorder.profiles)
				audit.ProfileRunning = recorder.profileFile != nil
				recorder.access.Unlock()
				if recorder.Close() != nil {
					// Close is outside the measured interval but must not leave the temp draft
					// behind in a way that hides a failure.
					t.Fatal("recorder close failed")
				}
			}
			encoded, err := json.Marshal(audit)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("POWER_REPORT_ON_OFF_AUDIT %s", encoded)
			if recorder != nil && elapsed >= 61*time.Second && audit.WorkerTimerWakeups != 1 {
				t.Fatalf("idle pushed Normal recorder must have exactly one steady timer wake in %v, got %d", elapsed, audit.WorkerTimerWakeups)
			}
		})
	}
}
