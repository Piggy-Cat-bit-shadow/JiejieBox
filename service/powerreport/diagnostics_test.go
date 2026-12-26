package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func readJSONLines[T any](t *testing.T, path string) []T {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	var records []T
	for _, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var record T
		require.NoError(t, json.Unmarshal([]byte(line), &record))
		records = append(records, record)
	}
	return records
}

// This is the lead's first end-to-end probe through the real Manager.Start/Close archive path.
// The startup reading must exist in the exported files without being forged as a periodic row,
// and an urgent checkpoint must reach the on-disk draft before a normal flush or Close.
func TestMemoryDiagnosticsReachCompletedArchiveAndUrgentDraft(t *testing.T) {
	basePath := t.TempDir()
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath:       basePath,
		SampleInterval: 15 * time.Millisecond,
		BurstInterval:  10 * time.Millisecond,
		BurstDuration:  time.Second,
		FlushInterval:  time.Hour,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	recorder := manager.Recorder()
	require.NotNil(t, recorder)
	require.NotEmpty(t, recorder.reportID)
	require.NotEmpty(t, recorder.processEpochID)

	draftEventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(draftEventsPath)
		return err == nil && strings.Contains(string(content), `"checkpoint":"report-start"`)
	}, 3*time.Second, 10*time.Millisecond, "urgent startup checkpoint must be flushed by the worker without waiting for Close")

	// Deterministically get the first real periodic sample before the manual diagnostic reads
	// below. This used to happen by accident: readMemorySnapshot blocked ~39ms on the Windows
	// thread enumeration, so the first worker wake after Start already exceeded the 15ms sample
	// interval. With that D17 cost fixed the snapshot is fast, a wake inside the interval does not
	// sample, and several producer notifications can coalesce into one wake. Wake the existing
	// worker once after the interval instead of depending on that old latency.
	time.Sleep(20 * time.Millisecond)
	recorder.notifyWorker()
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return recorder.periodicSamples > 0
	}, 2*time.Second, 10*time.Millisecond, "the first real periodic snapshot must be archived")

	observed := time.Now().Add(-2 * time.Second)
	require.True(t, manager.RecordMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "rebound", Source: "test.synthetic", Generation: "box-2", ActionID: "action-1",
		ObservationSeq: 77, ObservedAt: observed,
		Payload: map[string]any{"deltaBytes": uint64(65536), "zeroIsReal": 0},
	}))
	require.True(t, manager.RecordMemoryCheckpoint(MemoryCheckpoint{
		Name: "tunnel-ready", Source: "test.synthetic", Generation: "box-2", Urgent: true,
		Missing: []string{"platform.nativeQueue"}, Details: map[string]any{"phase": "ready"},
	}))
	require.True(t, manager.RecordMemoryObservation(MemoryObservation{
		Name: "after-action", Source: "test.synthetic", Generation: "box-2", ActionID: "action-1",
		ObservationSeq: 78,
	}))
	// Let at least one real periodic worker sample happen after Start and the diagnostic writes.
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return recorder.periodicSamples > 0
	}, 2*time.Second, 10*time.Millisecond)
	require.NoError(t, manager.Close())

	reportsRoot := filepath.Join(basePath, ReportsDirectoryName)
	archives, err := os.ReadDir(reportsRoot)
	require.NoError(t, err)
	require.Len(t, archives, 1)
	archivePath := filepath.Join(reportsRoot, archives[0].Name())
	_, err = os.Stat(filepath.Join(archivePath, completionMarkerFileName))
	require.NoError(t, err, "only a completed archive may carry the normal completion marker")

	metaBytes, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	var metadata map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(metaBytes, &metadata))
	var identity memoryDiagnosticsMetadata
	require.NoError(t, json.Unmarshal(metadata["memoryDiagnostics"], &identity))
	require.EqualValues(t, MemoryDiagnosticsVersion, identity.Version)
	require.Equal(t, recorder.reportID, identity.ReportID)
	require.Equal(t, recorder.processEpochID, identity.ProcessEpoch)

	rows := readJSONLines[timelineRow](t, filepath.Join(archivePath, timelineFileName))
	require.NotEmpty(t, rows)
	seenSamples := map[uint64]bool{}
	for _, row := range rows {
		require.NotNil(t, row.MemoryV2, "timeline row must carry its original memory account")
		require.NotNil(t, row.MemoryDiagnostics)
		require.EqualValues(t, 1, row.MemoryDiagnostics.Version)
		require.Equal(t, recorder.reportID, row.MemoryDiagnostics.ReportID)
		require.Equal(t, recorder.processEpochID, row.MemoryDiagnostics.ProcessEpoch)
		require.NotZero(t, row.MemoryDiagnostics.SampleSeq)
		require.False(t, seenSamples[row.MemoryDiagnostics.SampleSeq], "sample identity must never repeat")
		seenSamples[row.MemoryDiagnostics.SampleSeq] = true
		require.Equal(t, row.MemoryV2.SampleSeq, row.MemoryDiagnostics.SampleSeq)
		require.Greater(t, row.MemoryV2.SampleSeq, uint64(1), "periodic rows start after the saved Start snapshot")
		require.Equal(t, row.MemoryBytes, row.MemoryV2.legacyFootprint())
		require.NotNil(t, row.MemoryV2.Go)
		require.NotNil(t, row.MemoryV2.Go.HeapAllocBytes)
		require.NotNil(t, row.MemoryV2.Go.HeapFreeBytes)
		require.NotNil(t, row.MemoryV2.Go.GCAutomaticCycles)
		require.NotNil(t, row.MemoryV2.Go.GCForcedCycles)
		require.Contains(t, []string{"regular", "burst", "close"}, row.MemoryDiagnostics.Mode)
	}
	require.Contains(t, seenSamples, uint64(2), "the first real periodic snapshot must be archived")

	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	var startCheckpoint, readyCheckpoint, rebound, observation *eventRecord
	for index := range events {
		event := &events[index]
		if event.Diagnostic == nil {
			continue
		}
		require.EqualValues(t, 1, event.Diagnostic.Version)
		require.Equal(t, recorder.reportID, event.Diagnostic.ReportID)
		require.Equal(t, recorder.processEpochID, event.Diagnostic.ProcessEpoch)
		switch event.Type {
		case eventTypeMemoryCheckpoint:
			require.NotNil(t, event.Diagnostic.Memory)
			if event.Diagnostic.Checkpoint == "report-start" {
				startCheckpoint = event
			}
			if event.Diagnostic.Checkpoint == "tunnel-ready" {
				readyCheckpoint = event
			}
		case eventTypeMemoryDiagnostic:
			if event.Diagnostic.Kind == "rebound" {
				rebound = event
			}
		case eventTypeMemoryObservation:
			if event.Diagnostic.Checkpoint == "after-action" {
				observation = event
			}
		}
	}
	require.NotNil(t, startCheckpoint, "Start snapshot must survive archive promotion")
	require.NotNil(t, startCheckpoint.Diagnostic.Memory)
	require.EqualValues(t, 1, startCheckpoint.Diagnostic.Memory.SampleSeq)
	require.Equal(t, "report-start", startCheckpoint.Diagnostic.Checkpoint)
	require.Less(t, startCheckpoint.Diagnostic.ObservedMonoMS, rows[0].MonoMS)
	require.NotNil(t, readyCheckpoint)
	require.Equal(t, "box-2", readyCheckpoint.Diagnostic.Generation)
	require.Equal(t, []string{"platform.nativeQueue"}, readyCheckpoint.Diagnostic.Missing)
	require.Equal(t, DiagnosticPartial, readyCheckpoint.Diagnostic.Completeness, "missing data must not be serialized as complete")
	require.NotNil(t, observation)
	require.Equal(t, "action-1", observation.Diagnostic.ActionID)
	require.EqualValues(t, 78, observation.Diagnostic.ObservationSeq)
	require.NotNil(t, observation.Diagnostic.Memory)
	require.NotNil(t, rebound)
	require.Equal(t, "test.synthetic", rebound.Diagnostic.Source)
	require.Equal(t, "action-1", rebound.Diagnostic.ActionID)
	require.Equal(t, "box-2", rebound.Diagnostic.Generation)
	require.EqualValues(t, 77, rebound.Diagnostic.ObservationSeq)
	require.GreaterOrEqual(t, rebound.Diagnostic.FreshnessMS, int64(1900), "buffered observation must retain its age")
	require.NotZero(t, rebound.Diagnostic.ObservedAt)
	require.NotZero(t, rebound.Diagnostic.RecordedAt)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(rebound.Diagnostic.Payload, &payload))
	require.Contains(t, payload, "zeroIsReal", "measured zero must remain a present payload field")
	require.EqualValues(t, 0, payload["zeroIsReal"])
}

func TestMemorySampleIdentityIsUniqueWithinSameClockValue(t *testing.T) {
	recorder := NewRecorder(Options{})
	now := time.Now()
	ids := make(map[string]struct{})
	seenSequences := make(map[uint64]struct{})
	for range 200 {
		snapshot := recorder.readMemorySnapshot(now)
		require.NotEmpty(t, snapshot.SampleID)
		require.NotZero(t, snapshot.SampleSeq)
		_, duplicateID := ids[snapshot.SampleID]
		require.False(t, duplicateID, "two snapshots at the same millisecond must not share an ID")
		_, duplicateSeq := seenSequences[snapshot.SampleSeq]
		require.False(t, duplicateSeq)
		ids[snapshot.SampleID] = struct{}{}
		seenSequences[snapshot.SampleSeq] = struct{}{}
	}
}

func TestDiagnosticPayloadIsBoundedAndMissingStaysExplicit(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	require.True(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oversized", Payload: map[string]string{"blob": strings.Repeat("x", maxDiagnosticPayloadBytes+1)},
	}))
	events := eventsOfType(recorder, eventTypeMemoryDiagnostic)
	require.Len(t, events, 1)
	diagnostic := events[0].Diagnostic
	require.LessOrEqual(t, len(diagnostic.Payload), maxDiagnosticPayloadBytes)
	require.Equal(t, DiagnosticPartial, diagnostic.Completeness)
	require.Contains(t, diagnostic.Missing, "payloadTruncated")
	require.True(t, strings.Contains(string(diagnostic.Payload), `"truncated":true`))
}

// Scheduler-path producers use the non-blocking queue: the existing worker drains it into the
// same archive, and a full queue is an explicit count rather than a silent or unbounded wait.
func TestEnqueuedDiagnosticsAreDrainedByWorkerAndOverflowIsCounted(t *testing.T) {
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: t.TempDir(), SampleInterval: time.Hour, FlushInterval: time.Hour,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	observed := time.Now().Add(-50 * time.Millisecond)
	for index := range 4 {
		require.True(t, manager.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: "oom.rebound", Source: "service/oomkiller", ActionID: "action-q",
			ObservationSeq: uint64(index + 1), ObservedAt: observed, Urgent: index == 3,
			Payload: map[string]any{"index": index, "known": false},
		}))
	}
	draftEvents := filepath.Join(manager.Recorder().draftPath, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(draftEvents)
		return err == nil && strings.Contains(string(content), `"kind":"oom.rebound"`)
	}, 2*time.Second, 10*time.Millisecond)
	require.NoError(t, manager.Close())
	archives, err := os.ReadDir(filepath.Join(filepath.Dir(filepath.Dir(draftEvents)), ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	events := readJSONLines[eventRecord](t, filepath.Join(filepath.Dir(filepath.Dir(draftEvents)), ReportsDirectoryName, archives[0].Name(), eventsFileName))
	count := 0
	for _, event := range events {
		if event.Diagnostic != nil && event.Diagnostic.Kind == "oom.rebound" {
			count++
			require.Equal(t, "action-q", event.Diagnostic.ActionID)
			require.GreaterOrEqual(t, event.Diagnostic.FreshnessMS, int64(40))
			require.Contains(t, string(event.Diagnostic.Payload), `"known":false`)
		}
	}
	require.Equal(t, 4, count, "all accepted queued facts must be archived, including on Close")

	// Deterministic queue overflow: no worker is started for this fixture, so the channel fills.
	recorder := NewRecorder(Options{})
	recorder.started = true
	for index := range cap(recorder.diagnosticQueue) {
		require.True(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "oom.offer", Payload: index}))
	}
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "oom.offer"}))
	require.EqualValues(t, 1, recorder.diagnosticDropped.Load())
	recorder.access.Lock()
	recorder.drainQueuedDiagnosticsLocked(false)
	recorder.access.Unlock()
	require.Len(t, recorder.events, cap(recorder.diagnosticQueue))
	require.EqualValues(t, 1, recorder.samplingStatsDocument().DiagnosticsDropped)
	recorder.diagnosticClosed = true
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "oom.offer"}))
}

func TestAuxiliarySnapshotIsReadOutsideRecorderLockByWorker(t *testing.T) {
	var recorderPtr atomic.Pointer[Recorder]
	var calls atomic.Int64
	var lockWasFree atomic.Bool
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: t.TempDir(), SampleInterval: 25 * time.Millisecond, FlushInterval: time.Hour,
		FallbackInterval: 20 * time.Millisecond,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			calls.Add(1)
			if rec := recorderPtr.Load(); rec != nil && rec.access.TryLock() {
				lockWasFree.Store(true)
				rec.access.Unlock()
			}
			return AuxiliaryMemorySnapshot{
				Provider: "apple.packetFlow", ObservedAt: time.Now().Add(-5 * time.Millisecond),
				Data: map[string]any{"available": true, "pendingBytes": 0, "retainedPendingBytes": 4096, "estimated": false},
			}
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	recorder := manager.Recorder()
	recorderPtr.Store(recorder)
	require.Eventually(t, func() bool { return calls.Load() >= 1 }, 2*time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return len(recorder.rows) > 0 && recorder.rows[len(recorder.rows)-1].ResourceSnapshot != nil
	}, 2*time.Second, 10*time.Millisecond)
	require.EqualValues(t, 1, calls.Load(), "unchanged stable samples reuse the captured result without a duplicate provider call")
	require.NoError(t, manager.Close())
	archives, err := os.ReadDir(filepath.Join(filepath.Dir(recorder.draftPath), ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	rows := readJSONLines[timelineRow](t, filepath.Join(filepath.Dir(recorder.draftPath), ReportsDirectoryName, archives[0].Name(), timelineFileName))
	require.NotEmpty(t, rows)
	var checked int
	for _, row := range rows {
		if row.ResourceSnapshot == nil {
			continue
		}
		checked++
		snapshot := row.ResourceSnapshot
		require.EqualValues(t, MemoryDiagnosticsVersion, snapshot.Version)
		require.Equal(t, recorder.reportID, snapshot.ReportID)
		require.Equal(t, recorder.processEpochID, snapshot.ProcessEpoch)
		require.Equal(t, row.MemoryV2.SampleSeq, snapshot.SampleSeq)
		require.Equal(t, "apple.packetFlow", snapshot.Provider)
		require.Equal(t, DiagnosticComplete, snapshot.Completeness)
		require.NotEmpty(t, snapshot.CapturedAt)
		require.GreaterOrEqual(t, snapshot.FreshnessMS, int64(0))
		require.GreaterOrEqual(t, snapshot.CapturedToSampleMS, int64(0))
		require.Contains(t, string(snapshot.Data), `"pendingBytes":0`)
		require.Contains(t, string(snapshot.Data), `"estimated":false`)
	}
	require.GreaterOrEqual(t, checked, 1)
	require.True(t, lockWasFree.Load(), "Swift-compatible provider callback must run outside recorder.access")
	require.EqualValues(t, 2, calls.Load(), "Close may add one bounded best-effort fresh capture after the stable window")
}

// D18-return negative control 1: a platform queue.sync that never returns must not keep
// Recorder.Close from finalizing the archive. The worker is woken by done and the optional
// sampler is deliberately not joined; accepted urgent facts still reach the archive.
func TestBlockedAuxiliaryProviderCannotBlockClose(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	basePath := t.TempDir()
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, SampleInterval: 20 * time.Millisecond,
		FallbackInterval: 20 * time.Millisecond, FlushInterval: time.Hour,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			enteredOnce.Do(func() { close(entered) })
			<-release // simulates an indefinitely blocked platform queue.sync
			return AuxiliaryMemorySnapshot{
				Provider: "blockedBridge", Generation: "old", ObservedAt: time.Now(),
				Data: map[string]any{"lateStaleData": true},
			}
		},
	}))
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("auxiliary provider was never entered")
	}
	require.True(t, manager.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "urgent-before-close", Urgent: true, Payload: map[string]any{"marker": "keep-me"},
	}))
	recorder := manager.Recorder()
	draftEvents := filepath.Join(recorder.draftPath, eventsFileName)
	draftTimeline := filepath.Join(recorder.draftPath, timelineFileName)
	require.Eventually(t, func() bool {
		events, err := os.ReadFile(draftEvents)
		if err != nil || !strings.Contains(string(events), "urgent-before-close") {
			return false
		}
		timeline, err := os.ReadFile(draftTimeline)
		return err == nil && strings.Contains(string(timeline), "snapshotProviderTimeout")
	}, 3*time.Second, 10*time.Millisecond)
	started := time.Now()
	closeResult := make(chan error, 1)
	go func() { closeResult <- manager.Close() }()
	var closeErr error
	select {
	case closeErr = <-closeResult:
	case <-time.After(2 * time.Second):
		t.Fatal("Recorder.Close blocked on a platform provider that never returned")
	}
	require.NoError(t, closeErr)
	require.Less(t, time.Since(started), time.Second, "close must not wait for the blocked auxiliary sampler")
	close(release) // release the test goroutine only after archive completion was observed
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	archivePath := filepath.Join(basePath, ReportsDirectoryName, archives[0].Name())
	rawEvents, err := os.ReadFile(filepath.Join(archivePath, eventsFileName))
	require.NoError(t, err)
	require.Contains(t, string(rawEvents), "urgent-before-close")
	rawTimeline, err := os.ReadFile(filepath.Join(archivePath, timelineFileName))
	require.NoError(t, err)
	require.NotContains(t, string(rawTimeline), "lateStaleData", "late provider data must never enter the archive")
}

func TestAuxiliaryResultFromReplacedGenerationIsRejected(t *testing.T) {
	var current atomic.Value
	current.Store("gen-old")
	entered := make(chan struct{})
	release := make(chan struct{})
	var first atomic.Bool
	basePath := t.TempDir()
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, SampleInterval: 20 * time.Millisecond,
		FallbackInterval: 20 * time.Millisecond, FlushInterval: time.Hour,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			generation := current.Load().(string)
			if first.CompareAndSwap(false, true) {
				close(entered)
				<-release
			}
			return AuxiliaryMemorySnapshot{
				Provider: "generationBridge", Generation: generation, ObservedAt: time.Now(),
				Data: map[string]any{"generation": generation, "marker": "data-" + generation},
			}
		},
		ValidateAuxiliarySnapshot: func(snapshot AuxiliaryMemorySnapshot) bool {
			return snapshot.Generation == current.Load().(string)
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("auxiliary provider was never entered")
	}
	// Simulate a reload publishing a new Box generation while the old bridge read is in flight.
	current.Store("gen-new")
	close(release)
	require.True(t, manager.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "urgent-after-reload", Urgent: true, Payload: map[string]any{"marker": "flush"},
	}))
	recorder := manager.Recorder()
	draftEvents := filepath.Join(recorder.draftPath, eventsFileName)
	require.Eventually(t, func() bool {
		events, err := os.ReadFile(draftEvents)
		return err == nil && strings.Contains(string(events), "urgent-after-reload") &&
			strings.Contains(string(events), "providerStaleGeneration")
	}, 3*time.Second, 10*time.Millisecond)
	raw, err := os.ReadFile(draftEvents)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "data-gen-old", "old generation values must be rejected even with valid JSON")
}

func TestQueuedDiagnosticsRespectEventCapacityAndAccountEveryAcceptedFact(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	recorder.events = make([]eventRecord, eventCapacity-2)
	for index := range 3 {
		require.True(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: "oom.offer", Payload: map[string]any{"index": index},
		}))
	}
	recorder.access.Lock()
	recorder.drainQueuedDiagnosticsLocked(false)
	require.Len(t, recorder.events, eventCapacity-1, "drain keeps one slot reserved for a companion observation")
	require.Len(t, recorder.diagnosticQueue, 2, "accepted items beyond the cap stay queued until a flush")
	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, 3, stats.DiagnosticsAccepted)
	require.EqualValues(t, 1, stats.DiagnosticsDrained)
	require.EqualValues(t, 2, stats.DiagnosticsPending)
	require.Zero(t, stats.DiagnosticsDropped)
	// If a final flush cannot succeed, the close path accounts leftovers as explicit overflow.
	recorder.dropQueuedDiagnosticsLocked()
	recorder.access.Unlock()
	stats = recorder.samplingStatsDocument()
	require.EqualValues(t, 2, stats.DiagnosticsOverflowDropped)
	require.EqualValues(t, 2, stats.DiagnosticsDropped)
	require.Zero(t, stats.DiagnosticsPending)
	require.Equal(t, stats.DiagnosticsAccepted, stats.DiagnosticsDrained+stats.DiagnosticsOverflowDropped)
}

func TestDirectDiagnosticCannotExceedEventCapacity(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	recorder.baseTime = time.Now()
	// A buffer full of ordinary noise makes room by discarding exactly one ordinary record for
	// the critical fact; the hard capacity itself is unchanged and the drop is counted.
	recorder.events = make([]eventRecord, eventCapacity)
	require.True(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "review"}))
	require.Len(t, recorder.events, eventCapacity)
	require.EqualValues(t, 1, recorder.recordsDropped)
	// When every slot already holds critical evidence, a new critical fact is refused. It can
	// never grow the event array past eventCapacity.
	for index := range recorder.events {
		recorder.events[index].Type = eventTypeMemoryCheckpoint
	}
	require.False(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{Kind: "review"}))
	require.Len(t, recorder.events, eventCapacity)
	require.EqualValues(t, 2, recorder.recordsDropped)
}

// Repeated recorder starts while a platform provider is already blocked must not accumulate
// blocked provider calls. One process-wide slot owns the blocking call; later samplers wait on
// that slot or exit on their own done, and every recorder Close still completes promptly.
func TestBlockedAuxiliaryProviderSlotsBoundAcrossRepeatedRecorders(t *testing.T) {
	require.Eventually(t, func() bool { return auxiliaryProviderInFlight.Load() == 0 }, 3*time.Second, 10*time.Millisecond)
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var calls atomic.Int64
	provider := func() AuxiliaryMemorySnapshot {
		calls.Add(1)
		enteredOnce.Do(func() { close(entered) })
		<-release
		return AuxiliaryMemorySnapshot{Provider: "blocked", ObservedAt: time.Now(), Completeness: DiagnosticUnavailable, Missing: []string{"blockedForTest"}}
	}
	managers := make([]*Manager, 0, 3)
	for range 3 {
		manager := NewManager()
		require.NoError(t, manager.Start(Options{
			BasePath: t.TempDir(), SampleInterval: 15 * time.Millisecond,
			FallbackInterval: 15 * time.Millisecond, FlushInterval: time.Hour,
			AuxiliarySnapshot: provider,
		}))
		managers = append(managers, manager)
		if len(managers) == 1 {
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("first provider call never started")
			}
		}
	}
	require.EqualValues(t, 1, calls.Load(), "later recorders must not start another blocking provider while the global slot is held")
	require.EqualValues(t, 1, auxiliaryProviderInFlight.Load())
	for _, manager := range managers {
		started := time.Now()
		done := make(chan error, 1)
		go func(manager *Manager) { done <- manager.Close() }(manager)
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(time.Second):
			t.Fatal("Close waited on the bounded auxiliary provider slot")
		}
		require.Less(t, time.Since(started), time.Second)
	}
	require.EqualValues(t, 1, calls.Load())
	require.EqualValues(t, 1, auxiliaryProviderInFlight.Load())
	close(release)
	require.Eventually(t, func() bool { return auxiliaryProviderInFlight.Load() == 0 }, 2*time.Second, 10*time.Millisecond)
}

func TestConcurrentDiagnosticEnqueueAndCloseHasNoUnacceptedLoss(t *testing.T) {
	basePath := t.TempDir()
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour, FallbackInterval: time.Hour,
	}))
	var accepted atomic.Uint64
	var firstAccepted atomic.Bool
	acceptedReady := make(chan struct{})
	start := make(chan struct{})
	var producers sync.WaitGroup
	for producer := range 24 {
		producers.Add(1)
		go func(producer int) {
			defer producers.Done()
			<-start
			for sequence := range 300 {
				if manager.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
					Kind: "oom.offer", Payload: map[string]any{"producer": producer, "sequence": sequence},
				}) {
					accepted.Add(1)
					if firstAccepted.CompareAndSwap(false, true) {
						close(acceptedReady)
					}
				}
			}
		}(producer)
	}
	close(start)
	select {
	case <-acceptedReady:
	case <-time.After(3 * time.Second):
		t.Fatal("no diagnostic producer was accepted before close")
	}
	closeResult := make(chan error, 1)
	go func() { closeResult <- manager.Close() }()
	producers.Wait()
	require.NoError(t, <-closeResult)
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	archivePath := filepath.Join(basePath, ReportsDirectoryName, archives[0].Name())
	metadataRaw, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	var metadata struct {
		SamplingStats samplingStats `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(metadataRaw, &metadata))
	stats := metadata.SamplingStats
	require.Equal(t, accepted.Load(), stats.DiagnosticsAccepted, "only successful Enqueue calls are accepted")
	require.Zero(t, stats.DiagnosticsPending, "a completed archive cannot leave accepted diagnostics pending")
	require.Equal(t, stats.DiagnosticsAccepted, stats.DiagnosticsDrained+stats.DiagnosticsOverflowDropped,
		"accepted, drained and accepted-but-lost must reconcile exactly; queue-full refusals were never accepted")
	require.GreaterOrEqual(t, stats.DiagnosticsQueueDropped, uint64(0))
	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	var archived uint64
	for _, event := range events {
		if event.Diagnostic != nil && strings.HasPrefix(event.Diagnostic.Kind, "oom.") {
			archived++
		}
	}
	require.Equal(t, stats.DiagnosticsDrained, archived, "every drained diagnostic must exist in the exported event file")
	require.Greater(t, stats.DiagnosticsAccepted, uint64(0))
}

// D18-r3 independent counterexample, kept across the whole capacity boundary: draining stops
// at 8191 events, so 8190/8191/8192 pre-existing events plus one accepted queued event must
// still be flushed and archived by Close. A reclaim must reach the export with its companion
// observation, and the completed archive may never report accepted items still pending.
func TestDiagnosticQueueTailAtCapacityBoundaryReachesCompletedArchive(t *testing.T) {
	for _, fill := range []int{diagnosticEventDrainLimit - 1, diagnosticEventDrainLimit, eventCapacity} {
		for _, reclaim := range []bool{false, true} {
			kind := "oom.offer"
			if reclaim {
				kind = "oom.reclaim"
			}
			t.Run(kind+"-at-"+strconv.Itoa(fill), func(t *testing.T) {
				basePath := t.TempDir()
				recorder := NewRecorder(Options{
					BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour,
					FallbackInterval: time.Hour,
				})
				require.NoError(t, recorder.Start())
				recorder.access.Lock()
				recorder.events = make([]eventRecord, fill)
				accepted := recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
					Kind: kind, ActionID: "tail-action", Generation: "tail-generation",
				})
				recorder.access.Unlock()
				require.True(t, accepted)
				require.NoError(t, recorder.Close())

				stats := recorder.samplingStatsDocument()
				require.EqualValues(t, 1, stats.DiagnosticsAccepted)
				require.EqualValues(t, 1, stats.DiagnosticsDrained)
				require.Zero(t, stats.DiagnosticsPending, "Close must not mark complete with accepted diagnostics pending")
				require.Zero(t, stats.DiagnosticsOverflowDropped)
				require.Equal(t, stats.DiagnosticsAccepted, stats.DiagnosticsDrained+stats.DiagnosticsOverflowDropped)

				archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
				require.NoError(t, err)
				require.Len(t, archives, 1)
				archivePath := filepath.Join(basePath, ReportsDirectoryName, archives[0].Name())
				_, err = os.Stat(filepath.Join(archivePath, completionMarkerFileName))
				require.NoError(t, err, "normal completion marker is written only after the pending invariant holds")
				rawMeta, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
				require.NoError(t, err)
				var meta struct {
					SamplingStats samplingStats `json:"samplingStats"`
				}
				require.NoError(t, json.Unmarshal(rawMeta, &meta))
				require.Equal(t, stats.DiagnosticsAccepted, meta.SamplingStats.DiagnosticsAccepted)
				require.Equal(t, stats.DiagnosticsDrained, meta.SamplingStats.DiagnosticsDrained)
				require.Zero(t, meta.SamplingStats.DiagnosticsPending)

				events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
				var primaries, companions int
				for _, event := range events {
					if event.Diagnostic == nil || event.Diagnostic.Generation != "tail-generation" {
						continue
					}
					switch event.Type {
					case eventTypeMemoryDiagnostic:
						require.Equal(t, kind, event.Diagnostic.Kind)
						require.Equal(t, "tail-action", event.Diagnostic.ActionID)
						primaries++
					case eventTypeMemoryObservation:
						require.Equal(t, "after-reclaim-action", event.Diagnostic.Checkpoint)
						require.Equal(t, "tail-action", event.Diagnostic.ActionID)
						companions++
					}
				}
				require.Equal(t, 1, primaries, "the accepted tail event must be present in the exported archive")
				if reclaim {
					require.Equal(t, 1, companions, "the reclaim companion observation must not be lost at the tail")
				} else {
					require.Zero(t, companions)
				}
			})
		}
	}
}

// At the same drain boundary, producers enqueue ordinary diagnostics while the worker writes a
// full-size batch and Close fences new producers. Every successful Enqueue must be accepted in
// stats, every accepted item must either drain or be accounted as overflow, and a successful
// close must export exactly the drained diagnostics and leave pending zero.
func TestDiagnosticTailCapacityConcurrentEnqueueAndCloseArchivesEveryAcceptedFact(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	recorder.access.Lock()
	recorder.events = make([]eventRecord, diagnosticEventDrainLimit)
	recorder.access.Unlock()

	var accepted atomic.Uint64
	var firstAccepted atomic.Bool
	acceptedReady := make(chan struct{})
	var producers sync.WaitGroup
	start := make(chan struct{})
	for producer := range 8 {
		producers.Add(1)
		go func(producer int) {
			defer producers.Done()
			<-start
			for sequence := range 100 {
				if recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
					Kind: "oom.offer", Generation: "tail-overlap",
					Payload: map[string]any{"producer": producer, "sequence": sequence},
				}) {
					accepted.Add(1)
					if firstAccepted.CompareAndSwap(false, true) {
						close(acceptedReady)
					}
				}
			}
		}(producer)
	}
	close(start)
	select {
	case <-acceptedReady:
	case <-time.After(3 * time.Second):
		t.Fatal("no diagnostic producer was accepted before close")
	}
	closed := make(chan error, 1)
	go func() { closed <- recorder.Close() }()
	producers.Wait()
	require.NoError(t, <-closed)

	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	archivePath := filepath.Join(basePath, ReportsDirectoryName, archives[0].Name())
	rawMeta, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	var meta struct {
		SamplingStats samplingStats `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(rawMeta, &meta))
	stats := meta.SamplingStats
	require.Equal(t, accepted.Load(), stats.DiagnosticsAccepted, "only successful Enqueue calls are accepted")
	require.Zero(t, stats.DiagnosticsPending, "a completed archive cannot leave accepted diagnostics pending")
	require.Zero(t, stats.DiagnosticsOverflowDropped, "a completed normal disk write has no accepted-path overflow")
	require.Equal(t, stats.DiagnosticsAccepted, stats.DiagnosticsDrained+stats.DiagnosticsOverflowDropped)
	require.NotZero(t, stats.DiagnosticsAccepted)

	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	var archived uint64
	for _, event := range events {
		if event.Diagnostic != nil && event.Diagnostic.Kind == "oom.offer" && event.Diagnostic.Generation == "tail-overlap" {
			archived++
		}
	}
	require.Equal(t, stats.DiagnosticsDrained, archived, "every drained diagnostic must exist in the exported event file")
}
