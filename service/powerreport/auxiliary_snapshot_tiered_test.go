package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type tieredAuxHarness struct {
	recorder *Recorder
	pressure atomic.Uint32
	base     time.Time
	calls    atomic.Int64
	response func(call int64) AuxiliaryMemorySnapshot
	stopOnce sync.Once
}

func newTieredAuxHarness(t *testing.T, initial MemoryPressure, response func(call int64) AuxiliaryMemorySnapshot) *tieredAuxHarness {
	t.Helper()
	h := &tieredAuxHarness{base: time.Now().UTC()}
	h.pressure.Store(uint32(initial))
	if response == nil {
		response = func(call int64) AuxiliaryMemorySnapshot {
			return AuxiliaryMemorySnapshot{
				Provider: "tiered.fake", Generation: "gen-1", ObservedAt: h.base,
				Data: map[string]any{"call": call},
			}
		}
	}
	h.response = response
	h.recorder = NewRecorder(Options{
		BasePath:          t.TempDir(),
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot { return h.response(h.calls.Load()) },
		MemoryPressure:    func() MemoryPressure { return MemoryPressure(h.pressure.Load()) },
	})
	recorder := h.recorder
	recorder.started = true
	recorder.baseTime = h.base
	recorder.auxiliaryPressure = initial
	recorder.auxiliaryPressureKnown = true
	// Make the first simulated instant due periodically, without a startup request flag.
	recorder.auxiliaryLastAttemptAt = h.base.Add(-auxiliarySnapshotCadence(initial))
	go func() {
		for {
			select {
			case reply := <-recorder.auxRequests:
				n := h.calls.Add(1)
				reply <- h.response(n)
			case <-recorder.done:
				return
			}
		}
	}()
	t.Cleanup(func() {
		h.stopOnce.Do(func() { close(recorder.done) })
	})
	return h
}

func newAuxStateRecorder(t *testing.T, initial MemoryPressure, validate func(AuxiliaryMemorySnapshot) bool) *Recorder {
	t.Helper()
	recorder := NewRecorder(Options{
		BasePath:                  t.TempDir(),
		AuxiliarySnapshot:         func() AuxiliaryMemorySnapshot { return AuxiliaryMemorySnapshot{Provider: "state.fake"} },
		ValidateAuxiliarySnapshot: validate,
		MemoryPressure:            func() MemoryPressure { return initial },
	})
	recorder.started = true
	recorder.baseTime = time.Now().UTC()
	recorder.auxiliaryPressure = initial
	recorder.auxiliaryPressureKnown = true
	recorder.auxiliaryLastAttemptAt = recorder.baseTime
	return recorder
}

func (h *tieredAuxHarness) capture(now time.Time) *capturedAuxiliarySnapshot {
	return h.recorder.captureAuxiliaryIfDue(now)
}

func TestAuxiliarySnapshotCadenceTiersAndCachedFreshness(t *testing.T) {
	h := newTieredAuxHarness(t, MemoryPressureNormal, nil)
	recorder := h.recorder

	require.Equal(t, 60*time.Second, auxiliarySnapshotCadence(MemoryPressureNormal))
	require.Equal(t, 30*time.Second, auxiliarySnapshotCadence(MemoryPressureWarning),
		"Warning is the powerreport band for Armed")
	require.Equal(t, 30*time.Second, auxiliarySnapshotCadence(MemoryPressureCritical))
	require.Equal(t, 30*time.Second, auxiliarySnapshotCadence(MemoryPressureUnknown))

	first := h.capture(h.base)
	require.NotNil(t, first)
	require.EqualValues(t, 1, h.calls.Load())
	firstCapturedAt := first.capturedAt.UTC().Format(time.RFC3339Nano)
	require.Equal(t, h.base.Format(time.RFC3339Nano), firstCapturedAt)

	recorder.access.Lock()
	recorder.sampleLockedWithAuxiliary(h.base, first)
	recorder.sampleLockedWithAuxiliary(h.base.Add(15*time.Second), nil)
	reusedRow := recorder.rows[len(recorder.rows)-1]
	recorder.access.Unlock()
	require.NotNil(t, reusedRow.ResourceSnapshot)
	require.True(t, reusedRow.ResourceSnapshot.Reused)
	require.Equal(t, firstCapturedAt, reusedRow.ResourceSnapshot.CapturedAt,
		"cached reuse must keep the original capture timestamp")
	require.EqualValues(t, 15000, reusedRow.ResourceSnapshot.FreshnessMS)

	for _, offset := range []time.Duration{10 * time.Second, 30 * time.Second, 59 * time.Second} {
		require.Nil(t, h.capture(h.base.Add(offset)))
		require.EqualValues(t, 1, h.calls.Load(), "unchanged stable samples must not call the provider again")
	}

	second := h.capture(h.base.Add(60 * time.Second))
	require.NotNil(t, second)
	require.EqualValues(t, 2, h.calls.Load())
	require.Equal(t, "periodic-normal", second.trigger)

	// A pull-only band change is noticed at the next worker wake and captured immediately, even
	// though the 60-second Normal interval has not elapsed since the last capture.
	h.pressure.Store(uint32(MemoryPressureWarning))
	armed := h.capture(h.base.Add(61 * time.Second))
	require.NotNil(t, armed)
	require.EqualValues(t, 3, h.calls.Load())
	require.Equal(t, "pressure-transition:normal->armed", armed.trigger)

	require.Nil(t, h.capture(h.base.Add(90*time.Second)),
		"Armed cadence is 30 seconds after the transition capture, not 30 seconds after the Normal capture")
	require.EqualValues(t, 3, h.calls.Load())
	require.NotNil(t, h.capture(h.base.Add(91*time.Second)))
	require.EqualValues(t, 4, h.calls.Load())

	recorder.access.Lock()
	resourceEvents := 0
	for _, event := range recorder.events {
		if event.Type == eventTypeResourceSnapshot {
			resourceEvents++
		}
	}
	recorder.access.Unlock()
	require.Equal(t, 4, resourceEvents, "one additive result event per provider call, including no duplicate on reuse")
}

func TestAuxiliarySnapshotImmediateEventCoalescingKeepsKeyEvents(t *testing.T) {
	h := newTieredAuxHarness(t, MemoryPressureNormal, nil)
	recorder := h.recorder

	first := h.capture(h.base)
	require.NotNil(t, first)
	require.EqualValues(t, 1, h.calls.Load())
	firstCapturedAt := first.capturedAt.UTC().Format(time.RFC3339Nano)

	require.True(t, recorder.RecordMemoryCheckpoint(MemoryCheckpoint{Name: "before-edge"}))
	require.True(t, recorder.RecordMemoryCheckpoint(MemoryCheckpoint{Name: "after-edge"}))
	require.True(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "oom.offer"}))
	require.True(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "custom-anomaly", Urgent: true}))
	require.EqualValues(t, 1, h.calls.Load(), "event producers only set a flag and never call the provider")

	recorder.access.Lock()
	checkpoints := 0
	offer := false
	anomaly := false
	for _, event := range recorder.events {
		if event.Type == eventTypeMemoryCheckpoint {
			checkpoints++
			require.NotNil(t, event.ResourceSnapshot)
			require.True(t, event.ResourceSnapshot.Reused)
			require.Equal(t, firstCapturedAt, event.ResourceSnapshot.CapturedAt,
				"the event uses the previous immutable capture with its original timestamp")
		}
		if event.Type == eventTypeMemoryDiagnostic && event.Diagnostic != nil {
			if event.Diagnostic.Kind == "oom.offer" {
				offer = true
				require.Nil(t, event.ResourceSnapshot, "routine offer diagnostics stay on the tiered path")
			}
			if event.Diagnostic.Kind == "custom-anomaly" {
				anomaly = true
				require.NotNil(t, event.ResourceSnapshot)
			}
		}
	}
	recorder.access.Unlock()
	require.Equal(t, 2, checkpoints, "coalescing a snapshot request must not drop either key event")
	require.True(t, offer)
	require.True(t, anomaly)

	requested := h.capture(h.base.Add(5 * time.Second))
	require.NotNil(t, requested)
	require.EqualValues(t, 2, h.calls.Load(), "one coalesced provider call serves all queued key edges")
	require.Equal(t, "checkpoint:before-edge", requested.trigger)
	require.NotZero(t, requested.requestedAt)

	recorder.access.Lock()
	var resultEvents []eventRecord
	for _, event := range recorder.events {
		if event.Type == eventTypeResourceSnapshot {
			resultEvents = append(resultEvents, event)
		}
	}
	recorder.access.Unlock()
	require.Len(t, resultEvents, 2)
	latest := resultEvents[len(resultEvents)-1].ResourceSnapshot
	require.NotNil(t, latest)
	require.Equal(t, "checkpoint:before-edge", latest.Trigger)
	require.NotEmpty(t, latest.RequestedAt)
	require.False(t, latest.Reused)
	require.Equal(t, h.base.Add(5*time.Second).Format(time.RFC3339Nano), latest.CapturedAt)
}

func TestAuxiliarySnapshotTimeoutLateReplyAndFailureAreTruthful(t *testing.T) {
	recorder := newAuxStateRecorder(t, MemoryPressureNormal, nil)
	base := recorder.baseTime
	timeoutAt := base.Add(auxiliarySnapshotWait)
	reply := make(chan AuxiliaryMemorySnapshot, 1)
	pending := &auxiliarySnapshotPending{
		reply: reply, requestedAt: base, deadline: timeoutAt,
		reason: "checkpoint:slow", actionID: "action-slow", operationID: "operation-slow",
		generation: "gen-request",
	}
	recorder.access.Lock()
	recorder.auxiliaryPending = pending
	recorder.auxiliaryLastAttemptAt = base
	recorder.access.Unlock()

	timedOut := recorder.captureAuxiliaryIfDue(timeoutAt)
	require.NotNil(t, timedOut)
	require.Equal(t, DiagnosticUnavailable, timedOut.completeness)
	require.Equal(t, []string{"snapshotProviderTimeout"}, timedOut.missing)
	require.Equal(t, timeoutAt, timedOut.capturedAt)
	require.Equal(t, "gen-request", timedOut.requestGeneration)
	recorder.access.Lock()
	require.Same(t, pending, recorder.auxiliaryPending, "the timed-out request stays pending for a late reply")
	require.True(t, pending.timedOut)
	recorder.access.Unlock()

	recorder.access.Lock()
	recorder.sampleLockedWithAuxiliary(timeoutAt.Add(time.Second), nil)
	failedRow := recorder.rows[len(recorder.rows)-1]
	recorder.access.Unlock()
	require.NotNil(t, failedRow.ResourceSnapshot)
	require.True(t, failedRow.ResourceSnapshot.Reused)
	require.Equal(t, DiagnosticUnavailable, failedRow.ResourceSnapshot.Completeness)
	require.Equal(t, []string{"snapshotProviderTimeout"}, failedRow.ResourceSnapshot.Missing)
	require.Equal(t, "gen-request", failedRow.ResourceSnapshot.RequestedGeneration)
	require.Equal(t, timeoutAt.Format(time.RFC3339Nano), failedRow.ResourceSnapshot.CapturedAt)
	require.EqualValues(t, 1000, failedRow.ResourceSnapshot.FreshnessMS)
	require.Empty(t, failedRow.ResourceSnapshot.Data)

	recorder.access.Lock()
	eventCount := len(recorder.events)
	recorder.access.Unlock()
	require.Nil(t, recorder.captureAuxiliaryIfDue(timeoutAt.Add(2*time.Second)))
	recorder.access.Lock()
	require.Len(t, recorder.events, eventCount, "a still-pending request does not spam another failure every poll")
	recorder.access.Unlock()

	// The provider eventually answers. It is attached at the later real capture time, never
	// backdated to the original request/sample and never labeled fresh for the timed-out sample.
	reply <- AuxiliaryMemorySnapshot{
		Provider: "late.fake", Generation: "gen-late", ObservedAt: timeoutAt,
		Data: map[string]any{"late": true},
	}
	lateAt := timeoutAt.Add(3 * time.Second)
	late := recorder.captureAuxiliaryIfDue(lateAt)
	require.NotNil(t, late)
	require.Equal(t, DiagnosticComplete, late.completeness)
	require.Equal(t, lateAt, late.capturedAt)
	require.Equal(t, "checkpoint:slow", late.trigger)
	require.Equal(t, "action-slow", late.actionID)
	require.Equal(t, "operation-slow", late.operationID)
	recorder.access.Lock()
	require.Nil(t, recorder.auxiliaryPending)
	require.Same(t, late, recorder.auxiliaryLatest)
	recorder.access.Unlock()
	require.Contains(t, string(late.data), `"late":true`)
}

func TestAuxiliarySnapshotGenerationRejectionAndUnavailableReplaceCache(t *testing.T) {
	currentGeneration := atomic.Value{}
	currentGeneration.Store("gen-current")
	recorder := newAuxStateRecorder(t, MemoryPressureNormal, func(observation AuxiliaryMemorySnapshot) bool {
		return observation.Generation == currentGeneration.Load().(string)
	})
	base := recorder.baseTime

	success := AuxiliaryMemorySnapshot{
		Provider: "generation.fake", Generation: "gen-current", ObservedAt: base,
		Data: map[string]any{"secret": "current-only"},
	}
	pending := &auxiliarySnapshotPending{
		reply: make(chan AuxiliaryMemorySnapshot, 1), requestedAt: base,
		deadline: base.Add(auxiliarySnapshotWait), reason: "checkpoint:generation",
	}
	recorder.access.Lock()
	recorder.auxiliaryPending = pending
	recorder.access.Unlock()
	completed := recorder.completeAuxiliarySnapshotLocked(base.Add(time.Second), pending, success)
	require.Equal(t, DiagnosticComplete, completed.completeness)
	require.Equal(t, base.Add(time.Second), completed.capturedAt)

	currentGeneration.Store("gen-replaced")
	rejected := recorder.completeAuxiliarySnapshotLocked(base.Add(2*time.Second), pending, AuxiliaryMemorySnapshot{
		Provider: "generation.fake", Generation: "gen-current", ObservedAt: base.Add(2 * time.Second),
		Data: map[string]any{"secret": "stale-old-data"},
	})
	require.Equal(t, DiagnosticUnavailable, rejected.completeness)
	require.Equal(t, []string{"providerStaleGeneration"}, rejected.missing)
	require.Empty(t, rejected.data)
	recorder.access.Lock()
	require.Same(t, rejected, recorder.auxiliaryLatest, "the stale result replaces the cache instead of showing old data as current")
	encoded, err := json.Marshal(recorder.events)
	recorder.access.Unlock()
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "stale-old-data")

	unavailable := recorder.completeAuxiliarySnapshotLocked(base.Add(3*time.Second), pending, AuxiliaryMemorySnapshot{
		Provider: "generation.fake", Generation: "gen-replaced", ObservedAt: base.Add(3 * time.Second),
		Completeness: DiagnosticUnavailable, Missing: []string{"bridgeUnavailable"},
	})
	require.Equal(t, DiagnosticUnavailable, unavailable.completeness)
	require.Equal(t, []string{"bridgeUnavailable"}, unavailable.missing)
	require.Empty(t, unavailable.data)
	recorder.access.Lock()
	recorder.sampleLockedWithAuxiliary(base.Add(4*time.Second), nil)
	row := recorder.rows[len(recorder.rows)-1]
	recorder.access.Unlock()
	require.NotNil(t, row.ResourceSnapshot)
	require.True(t, row.ResourceSnapshot.Reused)
	require.Equal(t, DiagnosticUnavailable, row.ResourceSnapshot.Completeness)
	require.Contains(t, row.ResourceSnapshot.Missing, "bridgeUnavailable")
	require.Empty(t, row.ResourceSnapshot.Data)
}

func TestAuxiliarySnapshotPushTransitionAndReclaimDoNotWait(t *testing.T) {
	h := newTieredAuxHarness(t, MemoryPressureNormal, nil)
	recorder := h.recorder
	require.NotNil(t, h.capture(h.base))
	require.EqualValues(t, 1, h.calls.Load())

	// A producer that knows the transition can request it immediately. Repeating the same band
	// is a no-op and never waits for the provider.
	h.pressure.Store(uint32(MemoryPressureWarning))
	require.True(t, recorder.RecordMemoryPressure(MemoryPressureWarning))
	require.True(t, recorder.RecordMemoryPressure(MemoryPressureWarning))
	recorder.access.Lock()
	require.True(t, recorder.auxiliaryRequested)
	recorder.access.Unlock()
	require.EqualValues(t, 1, h.calls.Load())
	transition := h.capture(h.base.Add(2 * time.Second))
	require.NotNil(t, transition)
	require.EqualValues(t, 2, h.calls.Load())
	require.Equal(t, "pressure-transition:normal->armed", transition.trigger)

	// RecordReclaimWithIdentity runs on the action producer. Without a worker started here, it
	// must return promptly and must not enter the optional provider at all; it only appends the
	// reclaim/observation events and sets the coalesced request flag.
	reclaimStarted := time.Now()
	recorder.RecordReclaimWithIdentity("pressure", "cache", h.base.Add(3*time.Second),
		64<<20, 60<<20, 4<<20, false, time.Time{}, "op-reclaim", "action-reclaim", "test")
	require.Less(t, time.Since(reclaimStarted), 250*time.Millisecond)
	require.EqualValues(t, 2, h.calls.Load(), "the reclaim producer must never call the optional provider")
	recorder.access.Lock()
	require.True(t, recorder.auxiliaryRequested)
	require.Equal(t, "reclaim:pressure", recorder.auxiliaryRequest.reason)
	reclaimEvents := 0
	for _, event := range recorder.events {
		if event.Type == eventTypeReclaim {
			reclaimEvents++
			require.NotNil(t, event.ResourceSnapshot)
			require.True(t, event.ResourceSnapshot.Reused)
		}
	}
	recorder.access.Unlock()
	require.Equal(t, 1, reclaimEvents)

	require.True(t, recorder.RequestResourceSnapshot("before-reclaim"))
	require.EqualValues(t, 2, h.calls.Load())
	recorder.access.Lock()
	require.Equal(t, "reclaim:pressure", recorder.auxiliaryRequest.reason,
		"coalesced requests keep the earliest reason and timestamp")
	recorder.access.Unlock()
	require.NotNil(t, h.capture(h.base.Add(4*time.Second)))
	require.EqualValues(t, 3, h.calls.Load())
	recorder.access.Lock()
	var reclaimResult *eventRecord
	for index := range recorder.events {
		event := &recorder.events[index]
		if event.Type == eventTypeResourceSnapshot && event.ResourceSnapshot != nil &&
			event.ResourceSnapshot.Trigger == "reclaim:pressure" {
			reclaimResult = event
		}
	}
	recorder.access.Unlock()
	require.NotNil(t, reclaimResult, "the post-reclaim capture is linked to the action identity")
	require.Equal(t, "action-reclaim", reclaimResult.ActionID)
	require.Equal(t, "op-reclaim", reclaimResult.OperationID)
	require.False(t, reclaimResult.ResourceSnapshot.Reused)

	recorder.access.Lock()
	require.False(t, recorder.auxiliaryRequested)
	recorder.requestAuxiliarySnapshotLocked("direct", h.base, "", "", "", true)
	require.True(t, recorder.auxiliaryRequested)
	recorder.access.Unlock()
	require.EqualValues(t, 3, h.calls.Load())
}

func TestAuxiliarySnapshotWorkerWakeDelayUsesExistingWorkerTimer(t *testing.T) {
	h := newTieredAuxHarness(t, MemoryPressureNormal, nil)
	recorder := h.recorder
	recorder.access.Lock()
	recorder.auxiliaryLastAttemptAt = h.base
	recorder.auxiliaryPressure = MemoryPressureNormal
	recorder.auxiliaryPressureKnown = true
	delay := recorder.workerWakeDelayLocked(h.base.Add(time.Second))
	recorder.access.Unlock()
	require.Equal(t, auxiliarySnapshotPressureCheck, delay,
		"with a pull pressure callback the worker wakes at least every 30s to notice a band change")
	require.LessOrEqual(t, delay, 60*time.Second)

	recorder.access.Lock()
	recorder.auxiliaryPressure = MemoryPressureWarning
	delay = recorder.workerWakeDelayLocked(h.base.Add(time.Second))
	recorder.access.Unlock()
	require.LessOrEqual(t, delay, 30*time.Second, "Armed wake must not exceed the 30s recapture bound")
	require.Equal(t, 29*time.Second, delay)

	pending := &auxiliarySnapshotPending{
		reply: make(chan AuxiliaryMemorySnapshot, 1), deadline: h.base.Add(1500 * time.Millisecond),
	}
	recorder.access.Lock()
	recorder.auxiliaryPending = pending
	delay = recorder.workerWakeDelayLocked(h.base.Add(time.Second))
	recorder.access.Unlock()
	require.Equal(t, 500*time.Millisecond, delay, "the worker timer also honors the bounded provider wait")
	recorder.access.Lock()
	pending.timedOut = true
	require.Equal(t, auxiliarySnapshotPressureCheck, recorder.workerWakeDelayLocked(h.base.Add(2*time.Second)),
		"a timed-out pending request waits for the sampler notification, not a tight poll; the pressure watchdog remains")
	recorder.auxiliaryPending = nil
	recorder.auxiliaryRequested = true
	require.Equal(t, time.Duration(0), recorder.workerWakeDelayLocked(h.base.Add(2*time.Second)))
	recorder.access.Unlock()

	withoutPressure := NewRecorder(Options{
		BasePath:          t.TempDir(),
		FallbackInterval:  time.Hour,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot { return AuxiliaryMemorySnapshot{Provider: "no-pressure"} },
	})
	withoutPressure.started = true
	withoutPressure.baseTime = h.base
	withoutPressure.auxiliaryLastAttemptAt = h.base
	withoutPressure.auxiliaryPressure = MemoryPressureNormal
	withoutPressure.auxiliaryPressureKnown = true
	withoutPressure.access.Lock()
	delay = withoutPressure.workerWakeDelayLocked(h.base.Add(time.Second))
	withoutPressure.access.Unlock()
	require.Equal(t, 59*time.Second, delay, "Normal still wakes at its 60s due time when no pressure callback exists")
}

func TestStartupAuxiliarySnapshotIsImmediateAndCloseTriesFreshCapture(t *testing.T) {
	manager := NewManager()
	var calls atomic.Int64
	require.NoError(t, manager.Start(Options{
		BasePath: t.TempDir(), SampleInterval: time.Hour, FallbackInterval: time.Hour, FlushInterval: time.Hour,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			calls.Add(1)
			now := time.Now().UTC()
			return AuxiliaryMemorySnapshot{
				Provider: "startup.fake", Generation: "gen-start", ObservedAt: now,
				Data: map[string]any{"startup": true},
			}
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	recorder := manager.Recorder()

	require.Eventually(t, func() bool { return calls.Load() == 1 }, time.Second, 5*time.Millisecond,
		"startup must request the first full resource snapshot immediately, not after a sample interval")
	draftEvents := filepath.Join(recorder.draftPath, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(draftEvents)
		return err == nil && strings.Contains(string(content), `"t":"resource-snapshot"`) &&
			strings.Contains(string(content), `"trigger":"startup"`)
	}, time.Second, 5*time.Millisecond, "the urgent startup checkpoint and its resource result reach the draft")

	require.NoError(t, manager.Close())
	recorder.access.Lock()
	archivePath := recorder.archivePath
	recorder.access.Unlock()
	require.NotEmpty(t, archivePath)
	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	var startupResult *eventRecord
	for index := range events {
		event := &events[index]
		if event.Type == eventTypeResourceSnapshot && event.ResourceSnapshot != nil &&
			event.ResourceSnapshot.Trigger == "startup" {
			startupResult = event
			break
		}
	}
	require.NotNil(t, startupResult)
	require.NotNil(t, startupResult.ResourceSnapshot)
	require.Equal(t, DiagnosticComplete, startupResult.ResourceSnapshot.Completeness)
	require.NotEmpty(t, startupResult.ResourceSnapshot.CapturedAt)
	require.NotEmpty(t, startupResult.ResourceSnapshot.RequestedAt)
	rows := readJSONLines[timelineRow](t, filepath.Join(archivePath, timelineFileName))
	require.NotEmpty(t, rows)
	closeRow := rows[len(rows)-1]
	require.Equal(t, "close", closeRow.MemoryDiagnostics.Mode)
	require.NotNil(t, closeRow.ResourceSnapshot)
	require.True(t, closeRow.ResourceSnapshot.Reused)
	require.Equal(t, "close", closeRow.ResourceSnapshot.Trigger,
		"an idle fast provider gets a bounded best-effort fresh capture on Close")
	require.EqualValues(t, 2, calls.Load())
	startupCapturedAt, err := time.Parse(time.RFC3339Nano, startupResult.ResourceSnapshot.CapturedAt)
	require.NoError(t, err)
	closeCapturedAt, err := time.Parse(time.RFC3339Nano, closeRow.ResourceSnapshot.CapturedAt)
	require.NoError(t, err)
	require.False(t, closeCapturedAt.Before(startupCapturedAt),
		"the close result keeps its own truthful capture time and never invents freshness")
	require.GreaterOrEqual(t, closeRow.ResourceSnapshot.FreshnessMS, int64(0))
}

func TestAuxiliarySnapshotResourceEventJSONIsAdditive(t *testing.T) {
	h := newTieredAuxHarness(t, MemoryPressureNormal, nil)
	captured := h.capture(h.base)
	require.NotNil(t, captured)
	recorder := h.recorder
	recorder.access.Lock()
	var result eventRecord
	found := false
	for _, event := range recorder.events {
		if event.Type == eventTypeResourceSnapshot {
			result = event
			found = true
			break
		}
	}
	recorder.access.Unlock()
	require.True(t, found)
	encoded, err := json.Marshal(result)
	require.NoError(t, err)
	raw := string(encoded)
	require.True(t, strings.Contains(raw, `"resourceSnapshot":{`))
	require.True(t, strings.Contains(raw, `"capturedAt":"`))
	require.True(t, strings.Contains(raw, `"freshnessMs":`))
	require.True(t, strings.Contains(raw, `"trigger":"periodic-normal"`))

	// A row-shaped record retains its original schema fields and adds the new timestamps without
	// dropping observed-at/age fields used by existing readers.
	recorder.access.Lock()
	recorder.sampleLockedWithAuxiliary(h.base, captured)
	row := recorder.rows[len(recorder.rows)-1]
	recorder.access.Unlock()
	rowJSON, err := json.Marshal(row)
	require.NoError(t, err)
	require.Contains(t, string(rowJSON), `"observedAt":`)
	require.Contains(t, string(rowJSON), `"capturedToSampleMs":`)
	require.Contains(t, string(rowJSON), `"capturedAt":`)
	require.Contains(t, string(rowJSON), `"freshnessMs":`)
	require.NotNil(t, row.MemoryV2)
	require.NotNil(t, row.MemoryDiagnostics)
	require.Equal(t, row.MemoryV2.SampleSeq, row.ResourceSnapshot.SampleSeq)

	// The old reader-facing files remain valid JSONL with the event envelope intact.
	eventsPath := filepath.Join(recorder.draftPath, eventsFileName)
	require.NoError(t, os.MkdirAll(recorder.draftPath, 0o777))
	require.NoError(t, recorder.flush(h.base))
	content, err := os.ReadFile(eventsPath)
	require.NoError(t, err)
	require.Contains(t, string(content), `"t":"resource-snapshot"`)
}
