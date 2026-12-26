package oomkiller

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func waitRecorderDiagnosticsSettled(t *testing.T, recorder *Recorder) RecorderDiagnosticStats {
	t.Helper()
	require.Eventually(t, func() bool {
		stats := recorder.DiagnosticQueueStats()
		return stats.Accepted == stats.Finished && stats.QueueDepth == 0 && !stats.InFlight
	}, 5*time.Second, time.Millisecond, "accepted urgent diagnostics did not drain")
	return recorder.DiagnosticQueueStats()
}

func readRecorderEventMapsMaybe(draftPath string) ([]map[string]any, bool) {
	data, err := os.ReadFile(filepath.Join(draftPath, eventsFileName))
	if err != nil {
		return nil, false
	}
	var events []map[string]any
	for _, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			return nil, false
		}
		events = append(events, event)
	}
	return events, true
}

func recorderEventsOfType(events []map[string]any, eventType string) []map[string]any {
	var matching []map[string]any
	for _, event := range events {
		if event["t"] == eventType {
			matching = append(matching, event)
		}
	}
	return matching
}

func TestPressureDiagnosticHandoffDoesNotBlockUrgentReclaim(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	timer := fixture.adaptiveTimer
	// Keep the fixture's time.Timer out of this test; the pressure handoff and executor are
	// driven synchronously, while the diagnostic worker is blocked on a real append barrier.
	timer.minInterval = time.Hour

	writeEntered := make(chan struct{})
	writeRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseWrite := func() { releaseOnce.Do(func() { close(writeRelease) }) }
	defer releaseWrite()
	var writeOnce sync.Once

	recorder := NewRecorder(RecorderOptions{BasePath: t.TempDir()})
	recorder.eventWriteHook = func(path string) {
		if filepath.Base(path) != eventsFileName {
			return
		}
		writeOnce.Do(func() {
			close(writeEntered)
			<-writeRelease
		})
	}
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })

	timer.recorder = recorder
	service := &Service{logger: timer.logger, recorder: recorder}
	service.adaptiveTimer.Store(timer)

	callbackDone := make(chan struct{})
	go func() {
		// This is the platform-neutral body of goMemoryPressureCallback.
		service.handleMemoryPressure(memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true})
		close(callbackDone)
	}()
	select {
	case <-callbackDone:
	case <-time.After(5 * time.Second):
		t.Fatal("pressure notify waited for the blocked diagnostic worker")
	}
	select {
	case <-writeEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("pressure diagnostic worker never reached the blocked event write")
	}

	// The urgent pressure executor must finish while the recorder is still blocked in its
	// first event append (holding recorder.access). The old callback held notifyPressure behind
	// both recordPressure and snapshot; neither may gate the reclaim now.
	require.Eventually(t, func() bool {
		return timer.executorIdle() && observer.snapshot(*clock).Actions >= 1
	}, 5*time.Second, time.Millisecond, "pressure reclaim waited for diagnostic I/O")

	stats := recorder.DiagnosticQueueStats()
	require.True(t, stats.InFlight)
	require.Zero(t, stats.Finished)
	require.EqualValues(t, 1, stats.Accepted)
	_, eventsWritten := readRecorderEventMapsMaybe(recorder.draftPath)
	require.False(t, eventsWritten, "the blocked write must not have produced an event yet")

	releaseWrite()
	stats = waitRecorderDiagnosticsSettled(t, recorder)
	require.EqualValues(t, 1, stats.Finished)
	require.Zero(t, stats.Failed)
	require.Zero(t, stats.DroppedTotal)

	events := readRecorderEventMaps(t, recorder.draftPath)
	require.Len(t, events, 2)
	require.Equal(t, eventTypePressure, events[0]["t"])
	require.EqualValues(t, 46<<20, recorderEventInt(t, events[0], "memoryBytes"))
	require.Equal(t, eventTypeSnapshot, events[1]["t"])
	require.Equal(t, SnapshotReasonPressure, events[1]["reason"])
	require.EqualValues(t, 46<<20, recorderEventInt(t, events[1], "memoryBytes"))
}

func TestCrisisResetDiagnosticsAreAsyncAndPreserveDecidedFacts(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	timer := fixture.adaptiveTimer

	metadataEntered := make(chan struct{})
	metadataRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseMetadata := func() { releaseOnce.Do(func() { close(metadataRelease) }) }
	defer releaseMetadata()
	var metadataOnce sync.Once

	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		MetadataCallback: func(status ReportStatus) any {
			metadataOnce.Do(func() {
				close(metadataEntered)
				<-metadataRelease
			})
			return map[string]any{"peak": status.PeakMemory}
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	timer.recorder = recorder

	// Make the real reset lower the measured after-state below the trigger line. That both
	// exercises the actual crisis-reset executor branch and forces the heap-dump-skip fact.
	timer.releaseNetwork = func(context.Context) {
		fixture.resets.Add(1)
		fixture.usage.Store(34 << 20)
	}

	crisisDone := make(chan struct{})
	go func() {
		timer.runCrisisReclaim(&reclaimRequest{
			kind:        reclaimCrisis,
			sample:      idleSample(46),
			connections: 7,
			reason:      "threshold-test",
		})
		close(crisisDone)
	}()
	select {
	case <-crisisDone:
	case <-time.After(5 * time.Second):
		t.Fatal("crisis reset waited for the blocked metadata provider")
	}
	select {
	case <-metadataEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("crisis diagnostic worker never reached the blocked metadata provider")
	}

	require.EqualValues(t, 1, fixture.resets.Load())
	require.Equal(t, int32(2), fixture.collections.Load())
	require.Equal(t, uint64(1), fixture.observer.snapshot(time.Unix(1700000000, 0)).Actions,
		"the actual reset action must already be recorded while metadata is blocked")
	stats := recorder.DiagnosticQueueStats()
	require.True(t, stats.InFlight)
	require.Zero(t, stats.Finished)

	// The fact was decided and captured before the worker ran. Later state must not rewrite the
	// delayed reset event: its after-state remains the measured 34 MiB, not this 20 MiB.
	fixture.usage.Store(20 << 20)
	releaseMetadata()
	stats = waitRecorderDiagnosticsSettled(t, recorder)
	require.EqualValues(t, 1, stats.Finished)
	require.Zero(t, stats.Failed)

	events := readRecorderEventMaps(t, recorder.draftPath)
	require.Len(t, events, 3)
	require.Equal(t, eventTypeReset, events[0]["t"])
	require.Equal(t, "threshold-test", events[0]["reason"])
	require.EqualValues(t, 46<<20, recorderEventInt(t, events[0], "memoryBytes"))
	require.EqualValues(t, 34<<20, recorderEventInt(t, events[0], "memoryAfterBytes"))
	require.EqualValues(t, 7, recorderEventInt(t, events[0], "connections"))
	require.False(t, events[0]["reportOnly"] == true)
	require.Equal(t, eventTypeHeapDumpSkip, events[1]["t"])
	require.Equal(t, heapDumpResultSkipped, events[1]["heapDumpResult"])
	require.Equal(t, crisisResetHeapDumpSkipReason, events[1]["heapDumpSkipReason"])
	require.Equal(t, eventTypeSnapshot, events[2]["t"])
	require.Equal(t, SnapshotReasonReset, events[2]["reason"])
	require.EqualValues(t, 46<<20, recorderEventInt(t, events[2], "memoryBytes"))
}

func TestReportOnlyCrisisDiagnosticWriteDoesNotHoldPostCloseContinuation(t *testing.T) {
	fixture, _, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	timer.killerDisabled = true

	writeEntered := make(chan struct{})
	writeRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseWrite := func() { releaseOnce.Do(func() { close(writeRelease) }) }
	defer releaseWrite()
	var writeOnce sync.Once

	recorder := NewRecorder(RecorderOptions{BasePath: t.TempDir()})
	recorder.eventWriteHook = func(path string) {
		if filepath.Base(path) != eventsFileName {
			return
		}
		writeOnce.Do(func() {
			close(writeEntered)
			<-writeRelease
		})
	}
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })

	queued := make(chan struct{})
	allowTrimReturn := make(chan struct{})
	var allowOnce sync.Once
	allowReturn := func() { allowOnce.Do(func() { close(allowTrimReturn) }) }
	defer allowReturn()
	var trimOnce sync.Once
	timer.trimCaches = func(context.Context) int {
		trimOnce.Do(func() {
			fixture.note("cache")
			timer.sampleFunc = func() memorySample { return idleSample(46) }
			timer.poll()
			close(queued)
			<-allowTrimReturn
		})
		return 0
	}

	require.True(t, timer.requestPostCloseReclaim())
	acknowledgeGrace(t, timer, clock)
	select {
	case <-queued:
	case <-time.After(5 * time.Second):
		t.Fatal("the post-close pass never queued the report-only crisis")
	}

	// Attach the recorder only once the report-only crisis is already queued, so the initial
	// grace poll cannot consume the blocking event-write barrier.
	timer.recorder = recorder
	allowReturn()
	select {
	case <-writeEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the crisis diagnostic worker never entered the blocked event write")
	}

	require.Eventually(t, func() bool {
		order := fixture.recordedOrder()
		return len(order) == 3 &&
			order[0] == "cache" && order[1] == "pools" && order[2] == "runtime" &&
			timer.executorIdle()
	}, 5*time.Second, time.Millisecond,
		"the post-close continuation waited for the blocked crisis diagnostic write")

	stats := recorder.DiagnosticQueueStats()
	require.True(t, stats.InFlight)
	require.Zero(t, stats.Finished)
	_, writtenBeforeRelease := readRecorderEventMapsMaybe(recorder.draftPath)
	require.False(t, writtenBeforeRelease)

	releaseWrite()
	stats = waitRecorderDiagnosticsSettled(t, recorder)
	require.EqualValues(t, 1, stats.Finished)
	events := readRecorderEventMaps(t, recorder.draftPath)
	require.Len(t, events, 2)
	require.Equal(t, eventTypeReset, events[0]["t"])
	require.True(t, events[0]["reportOnly"] == true)
	require.Equal(t, eventTypeSnapshot, events[1]["t"])
	require.Equal(t, SnapshotReasonReset, events[1]["reason"])
}

func TestManualWriteReportProceedsWhileUrgentSnapshotIsQueued(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	timer := fixture.adaptiveTimer
	timer.minInterval = time.Hour

	manualEntered := make(chan struct{})
	manualRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseManual := func() { releaseOnce.Do(func() { close(manualRelease) }) }
	defer releaseManual()
	var manualOnce sync.Once

	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		SnapshotCallback: func(directory string, prefix string) {
			manualOnce.Do(func() {
				close(manualEntered)
				<-manualRelease
			})
			// No require in a worker goroutine: report a plain write and let WriteReport surface
			// an error through its normal return path if the directory became unavailable.
			_ = os.WriteFile(filepath.Join(directory, prefix+".full"), []byte("manual"), 0o666)
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	timer.recorder = recorder

	reportDone := make(chan error, 1)
	go func() { reportDone <- recorder.WriteReport() }()
	select {
	case <-manualEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("manual WriteReport never reached its blocked snapshot callback")
	}

	notifyDone := make(chan struct{})
	go func() {
		timer.notifyPressureWithDiagnostics(memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true})
		close(notifyDone)
	}()
	select {
	case <-notifyDone:
	case <-time.After(5 * time.Second):
		t.Fatal("pressure notify waited for the concurrent manual snapshot")
	}
	require.Eventually(t, func() bool {
		return timer.executorIdle() && observer.snapshot(*clock).Actions >= 1
	}, 5*time.Second, time.Millisecond, "pressure reclaim waited for the manual snapshot lock")

	// The worker can write the pressure event but must wait for snapshotAccess behind the
	// manual export. That queueing must not prevent the manual report from finishing.
	require.Eventually(t, func() bool {
		events, ok := readRecorderEventMapsMaybe(recorder.draftPath)
		return ok && len(events) >= 1 && events[0]["t"] == eventTypePressure
	}, 5*time.Second, time.Millisecond, "pressure fact was not handed to the worker")
	stats := recorder.DiagnosticQueueStats()
	require.True(t, stats.InFlight)
	require.Zero(t, stats.Finished)
	select {
	case err := <-reportDone:
		t.Fatalf("manual WriteReport unexpectedly finished before its callback was released: %v", err)
	default:
	}

	releaseManual()
	select {
	case err := <-reportDone:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("manual WriteReport did not finish after its callback was released")
	}
	stats = waitRecorderDiagnosticsSettled(t, recorder)
	require.EqualValues(t, 1, stats.Finished)

	events := readRecorderEventMaps(t, recorder.draftPath)
	require.Equal(t, eventTypePressure, events[0]["t"])
	snapshots := recorderSnapshotEvents(t, events)
	require.Len(t, snapshots, 2)
	require.Equal(t, SnapshotReasonManual, snapshots[0]["reason"])
	require.Equal(t, SnapshotReasonPressure, snapshots[1]["reason"])
	require.NotEmpty(t, recorderEventsOfType(events, eventTypeReport))

	reportsDir := filepath.Join(recorder.basePath, ReportsDirectoryName)
	entries, err := os.ReadDir(reportsDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, entries[0].IsDir())
	_, err = os.Stat(filepath.Join(reportsDir, entries[0].Name(), eventsFileName))
	require.NoError(t, err)
}

func TestManualWriteReportDrainsAcceptedDiagnosticsBeforeExport(t *testing.T) {
	metadataEntered := make(chan struct{})
	metadataRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseMetadata := func() { releaseOnce.Do(func() { close(metadataRelease) }) }
	defer releaseMetadata()
	var metadataOnce sync.Once

	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		MetadataCallback: func(status ReportStatus) any {
			metadataOnce.Do(func() {
				close(metadataEntered)
				<-metadataRelease
			})
			return map[string]any{"peak": status.PeakMemory}
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	require.True(t, recorder.enqueuePressureDiagnostics(memorySample{usage: 46 << 20}))
	select {
	case <-metadataEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the pressure diagnostic worker never reached the blocked metadata provider")
	}

	reportDone := make(chan error, 1)
	go func() { reportDone <- recorder.WriteReport() }()
	select {
	case err := <-reportDone:
		t.Fatalf("WriteReport exported before its accepted urgent facts drained: %v", err)
	case <-time.After(100 * time.Millisecond):
		// Correct: flushDiagnostics is waiting for the blocked accepted pressure job.
	}

	releaseMetadata()
	select {
	case err := <-reportDone:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("WriteReport did not resume after the diagnostic worker drained")
	}
	stats := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 1, stats.Accepted)
	require.EqualValues(t, 1, stats.Finished)

	events := readRecorderEventMaps(t, recorder.draftPath)
	require.Len(t, events, 4)
	require.Equal(t, eventTypePressure, events[0]["t"])
	require.Equal(t, eventTypeSnapshot, events[1]["t"])
	require.Equal(t, SnapshotReasonPressure, events[1]["reason"])
	require.Equal(t, eventTypeSnapshot, events[2]["t"])
	require.Equal(t, SnapshotReasonManual, events[2]["reason"])
	require.Equal(t, eventTypeReport, events[3]["t"])
}

func TestUrgentDiagnosticQueueOverflowIsBoundedCountedAndResetPrioritized(t *testing.T) {
	metadataEntered := make(chan struct{})
	metadataRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseMetadata := func() { releaseOnce.Do(func() { close(metadataRelease) }) }
	defer releaseMetadata()
	var metadataOnce sync.Once
	var latestStatus atomic.Pointer[ReportStatus]

	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		MetadataCallback: func(status ReportStatus) any {
			statusCopy := status
			latestStatus.Store(&statusCopy)
			metadataOnce.Do(func() {
				close(metadataEntered)
				<-metadataRelease
			})
			return map[string]any{"peak": status.PeakMemory}
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })

	before := memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true}
	after := memorySample{usage: 34 << 20, available: 8 << 20, availableKnown: true}
	require.True(t, recorder.enqueuePressureDiagnostics(before))
	select {
	case <-metadataEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the pressure job never blocked inside its metadata provider")
	}
	initial := recorder.DiagnosticQueueStats()
	require.True(t, initial.InFlight)
	require.Equal(t, recorderDiagnosticQueueCapacity, initial.QueueCapacity)
	require.Equal(t, recorderDiagnosticQueueCapacity-recorderDiagnosticResetReserve, initial.PressureCapacity)

	for i := 0; i < initial.PressureCapacity; i++ {
		require.Truef(t, recorder.enqueuePressureDiagnostics(before),
			"pressure slot %d should be accepted", i)
	}
	require.False(t, recorder.enqueuePressureDiagnostics(before),
		"pressure submissions must stop at their reserved headroom")

	// A reset still fits into the reserved tail even though pressure just overflowed.
	require.True(t, recorder.enqueueResetDiagnostics("threshold", before, after, 5, false, true))
	remaining := recorder.DiagnosticQueueStats().QueueDepth
	for i := remaining; i < initial.QueueCapacity; i++ {
		require.Truef(t, recorder.enqueueResetDiagnostics("threshold", before, after, 5, false, true),
			"reset slot %d should be accepted", i)
	}
	require.False(t, recorder.enqueueResetDiagnostics("threshold", before, after, 5, false, true),
		"reset submissions must also be bounded")

	full := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 1, full.DroppedPressure)
	require.EqualValues(t, 1, full.DroppedReset)
	require.EqualValues(t, 2, full.DroppedTotal)
	require.Equal(t, initial.QueueCapacity, full.QueueDepth, "all bounded slots are now occupied")

	releaseMetadata()
	stats := waitRecorderDiagnosticsSettled(t, recorder)
	require.EqualValues(t, 2, stats.DroppedTotal)
	require.EqualValues(t, 1, stats.DroppedPressure)
	require.EqualValues(t, 1, stats.DroppedReset)
	require.EqualValues(t, stats.Accepted, stats.Finished)
	require.GreaterOrEqual(t, stats.OverflowEvents, uint64(1))

	events := readRecorderEventMaps(t, recorder.draftPath)
	overflows := recorderEventsOfType(events, eventTypeDiagnosticOverflow)
	require.NotEmpty(t, overflows)
	var dropped, droppedPressure, droppedReset, droppedTotal int64
	for _, event := range overflows {
		dropped += recorderEventInt(t, event, "diagnosticDropped")
		droppedPressure += recorderEventInt(t, event, "diagnosticDroppedPressure")
		droppedReset += recorderEventInt(t, event, "diagnosticDroppedReset")
		droppedTotal = recorderEventInt(t, event, "diagnosticDroppedTotal")
		require.EqualValues(t, recorderDiagnosticQueueCapacity, recorderEventInt(t, event, "diagnosticQueueCapacity"))
	}
	require.EqualValues(t, 2, dropped)
	require.EqualValues(t, 1, droppedPressure)
	require.EqualValues(t, 1, droppedReset)
	require.EqualValues(t, 2, droppedTotal)

	resets := recorderEventsOfType(events, eventTypeReset)
	require.Len(t, resets, recorderDiagnosticResetReserve)
	require.Equal(t, "threshold", resets[0]["reason"])
	require.EqualValues(t, 46<<20, recorderEventInt(t, resets[0], "memoryBytes"))
	require.EqualValues(t, 34<<20, recorderEventInt(t, resets[0], "memoryAfterBytes"))
	require.NotEmpty(t, recorderEventsOfType(events, eventTypeHeapDumpSkip))

	status := latestStatus.Load()
	require.NotNil(t, status)
	require.Equal(t, recorderDiagnosticQueueCapacity, status.DiagnosticQueueCapacity)
	require.Equal(t, uint64(1), status.DiagnosticDroppedPressure)
	require.Equal(t, uint64(1), status.DiagnosticDroppedReset)
	require.GreaterOrEqual(t, status.DiagnosticQueueFinished, uint64(1))
}

func TestDiagnosticWorkerCountsSnapshotFailure(t *testing.T) {
	recorder := NewRecorder(RecorderOptions{BasePath: t.TempDir()})
	require.True(t, recorder.enqueuePressureDiagnostics(memorySample{usage: 46 << 20}))
	stats := waitRecorderDiagnosticsSettled(t, recorder)
	require.EqualValues(t, 1, stats.Accepted)
	require.EqualValues(t, 1, stats.Finished)
	require.EqualValues(t, 1, stats.Failed, "an unstarted recorder must surface the snapshot failure count")
	require.Zero(t, stats.DroppedTotal)
	require.NoError(t, recorder.Close())
	require.False(t, recorder.DiagnosticQueueStats().WorkerRunning)
}

func TestRecorderCloseDrainsAcceptedUrgentFactsAndCountsLateEnqueue(t *testing.T) {
	metadataEntered := make(chan struct{})
	metadataRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseMetadata := func() { releaseOnce.Do(func() { close(metadataRelease) }) }
	defer releaseMetadata()
	var metadataOnce sync.Once

	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		MetadataCallback: func(status ReportStatus) any {
			metadataOnce.Do(func() {
				close(metadataEntered)
				<-metadataRelease
			})
			return map[string]any{"peak": status.PeakMemory}
		},
	})
	recorder.Start()
	sample := memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true}
	for i := 0; i < 3; i++ {
		require.True(t, recorder.enqueuePressureDiagnostics(sample))
	}
	select {
	case <-metadataEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the diagnostic worker never reached the blocked metadata provider")
	}

	closeResults := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { closeResults <- recorder.Close() }()
	}
	require.Eventually(t, func() bool {
		recorder.diagnostics.access.Lock()
		defer recorder.diagnostics.access.Unlock()
		return recorder.diagnostics.stopping
	}, 5*time.Second, time.Millisecond, "Close never stopped accepting diagnostics")

	select {
	case err := <-closeResults:
		t.Fatalf("Close returned while an accepted diagnostic fact was blocked in its worker: %v", err)
	default:
	}
	require.False(t, recorder.enqueuePressureDiagnostics(sample),
		"an enqueue racing after Close must be refused, not touch a closing queue")
	blockedStats := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 1, blockedStats.DroppedClosed)
	require.EqualValues(t, 1, blockedStats.DroppedTotal)

	releaseMetadata()
	for i := 0; i < 2; i++ {
		select {
		case err := <-closeResults:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("Close did not join the draining diagnostic worker")
		}
	}
	stats := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 3, stats.Accepted)
	require.EqualValues(t, 3, stats.Finished, "Close must finish every accepted fact before removing the draft")
	require.EqualValues(t, 1, stats.DroppedClosed)
	require.Zero(t, stats.QueueDepth)
	require.False(t, stats.InFlight)
	require.False(t, stats.WorkerRunning)
	require.NoError(t, recorder.Close(), "a later Close remains a no-op")
	require.EqualValues(t, 3, recorder.DiagnosticQueueStats().Finished)
}

func TestServiceStopDrainsUrgentDiagnosticsBeforeStopMarker(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	timer := fixture.adaptiveTimer
	timer.minInterval = time.Hour

	metadataEntered := make(chan struct{})
	metadataRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseMetadata := func() { releaseOnce.Do(func() { close(metadataRelease) }) }
	defer releaseMetadata()
	var metadataOnce sync.Once

	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		MetadataCallback: func(status ReportStatus) any {
			metadataOnce.Do(func() {
				close(metadataEntered)
				<-metadataRelease
			})
			return map[string]any{"peak": status.PeakMemory}
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	timer.recorder = recorder
	service := &Service{logger: timer.logger, recorder: recorder}
	service.adaptiveTimer.Store(timer)

	timer.notifyPressureWithDiagnostics(memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true})
	select {
	case <-metadataEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the pressure diagnostic worker never reached the blocked metadata provider")
	}
	require.Eventually(t, func() bool {
		return timer.executorIdle() && observer.snapshot(*clock).Actions >= 1
	}, 5*time.Second, time.Millisecond)

	stopped := make(chan struct{})
	go func() {
		service.stopTimer()
		close(stopped)
	}()
	require.Eventually(t, timer.reclaimIsStopped, 5*time.Second, time.Millisecond,
		"service stop never stopped the timer")
	select {
	case <-stopped:
		t.Fatal("service stop returned before the accepted pressure diagnostics were drained")
	default:
	}

	releaseMetadata()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("service stop did not finish after releasing the diagnostic provider")
	}

	events := readRecorderEventMaps(t, recorder.draftPath)
	require.Len(t, events, 3)
	require.Equal(t, eventTypePressure, events[0]["t"])
	require.Equal(t, eventTypeSnapshot, events[1]["t"])
	require.Equal(t, SnapshotReasonPressure, events[1]["reason"])
	require.Equal(t, eventTypeStop, events[2]["t"],
		"the stop marker must follow the drained pressure fact and snapshot")
	stats := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 1, stats.Accepted)
	require.EqualValues(t, 1, stats.Finished)
}
