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

type diagnosticLossTestMetadata struct {
	SamplingStats samplingStats `json:"samplingStats"`
}

func readDiagnosticLossStats(t *testing.T, path string) samplingStats {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	var document diagnosticLossTestMetadata
	require.NoError(t, json.Unmarshal(content, &document))
	return document.SamplingStats
}

// A diagnostic refused because the bounded producer queue was full must leave its source
// sequence, collection time and key class in the sealed archive. The last rejected event is a
// sealed aggregate (one record standing for five raw observations) and no accepted event is
// offered after it: the queue-full ledger, not a later accepted event, is what carries it.
func TestDiagnosticQueueFullLossAccountSurvivesSealWithLastRejectedAggregate(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())

	// Hold access so the already-running worker cannot drain the queue while it is filled.
	recorder.access.Lock()
	origin := time.Now().Add(-time.Minute)
	queueCapacity := cap(recorder.diagnosticQueue)
	for index := 0; index < queueCapacity; index++ {
		require.True(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: "oom.offer", ObservationSeq: uint64(index + 1),
			ObservedAt: origin.Add(time.Duration(index) * time.Millisecond),
		}))
	}
	require.Len(t, recorder.diagnosticQueue, queueCapacity)

	firstObserved := origin.Add(5 * time.Second)
	aggregateFirst := origin.Add(6 * time.Second)
	aggregateLast := origin.Add(7 * time.Second)
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.reclaim", ObservationSeq: 1001, ObservedAt: firstObserved, Urgent: true,
	}))
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.gc-gate", ObservationSeq: 1002, ObservedAt: origin.Add(5500 * time.Millisecond),
	}))
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.offer", ObservationSeq: 1003, ObservedAt: aggregateFirst,
		Span: &DiagnosticSourceSpan{
			Observations: 5, FirstObservedAt: aggregateFirst, LastObservedAt: aggregateLast,
			FirstObservationSeq: 1003, LastObservationSeq: 1007,
			FirstEventSequence: 880, LastEventSequence: 884,
		},
	}))
	// No later accepted event is offered after the last rejection above.
	recorder.access.Unlock()
	require.NoError(t, recorder.Close())

	stats := readDiagnosticLossStats(t, newestReportFile(t, basePath, metadataFileName))
	require.Zero(t, stats.DiagnosticsPending)
	require.EqualValues(t, queueCapacity, stats.DiagnosticsAccepted)
	require.EqualValues(t, stats.DiagnosticsAccepted, stats.DiagnosticsDrained)
	require.Zero(t, stats.DiagnosticsOverflowDropped)
	require.EqualValues(t, 3, stats.DiagnosticsQueueDropped)
	require.EqualValues(t, 3, stats.DiagnosticsDropped)
	require.Zero(t, stats.DiagnosticsClosedDropped)
	require.NotNil(t, stats.DiagnosticLosses)
	require.Nil(t, stats.DiagnosticLosses.CloseFinalDrop)
	require.Nil(t, stats.DiagnosticLosses.EnqueueClosed)
	require.Nil(t, stats.DiagnosticLosses.ObserverPendingFull)
	loss := stats.DiagnosticLosses.QueueFull
	require.NotNil(t, loss)
	require.EqualValues(t, 3, loss.Records)
	require.EqualValues(t, 7, loss.Observations, "the aggregate record stands for five raw observations")
	require.Equal(t, firstObserved.UTC().Format(time.RFC3339Nano), loss.ObservedAtMin)
	require.Equal(t, aggregateLast.UTC().Format(time.RFC3339Nano), loss.ObservedAtMax)
	require.Equal(t, firstObserved.Sub(recorder.baseTime).Milliseconds(), loss.ObservedMonoMSMin)
	require.Equal(t, aggregateLast.Sub(recorder.baseTime).Milliseconds(), loss.ObservedMonoMSMax)
	require.EqualValues(t, 1001, loss.ObservationSeqMin)
	require.EqualValues(t, 1007, loss.ObservationSeqMax)
	require.EqualValues(t, 3, loss.ObservationSeqKnown)
	require.EqualValues(t, 880, loss.EventSeqMin)
	require.EqualValues(t, 884, loss.EventSeqMax)
	require.EqualValues(t, 1, loss.EventSeqKnown)
	require.EqualValues(t, 1, loss.Urgent)
	require.Equal(t, map[string]uint64{"reclaim": 1, "gcGate": 1, "offer": 1}, loss.Classes)

	// Only the accepted queue items reached events.jsonl; the refused sources are visible solely
	// through the loss ledger, which is why the ledger must not depend on a later accepted slot.
	archived := readJSONLines[eventRecord](t, newestReportFile(t, basePath, eventsFileName))
	var accepted int
	for _, event := range archived {
		if event.Diagnostic == nil {
			continue
		}
		if event.Diagnostic.Kind == "oom.offer" {
			accepted++
		}
		require.LessOrEqual(t, event.Diagnostic.ObservationSeq, uint64(queueCapacity))
	}
	require.Equal(t, queueCapacity, accepted, "every accepted queued diagnostic must be archived")
}

// With the event array completely full of critical evidence, a direct diagnostic is refused at
// the array gate and its source provenance must be added to recordLosses (which already had the
// eventId/time bounds). The same full buffer must still flush and let the accepted queue drain
// to a completed archive; queue-full losses remain visible with their own range.
func TestAllCriticalEventFullLoadKeepsLossProvenanceAndCompletedArchive(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(eventsPath)
		return err == nil && len(content) > 0
	}, 5*time.Second, 10*time.Millisecond)

	recorder.access.Lock()
	recorder.events = make([]eventRecord, eventCapacity)
	for index := range recorder.events {
		recorder.events[index] = eventRecord{Type: eventTypeMemoryCheckpoint}
	}
	recorder.access.Unlock()

	refusedObserved := time.Now().Add(-1500 * time.Millisecond)
	require.False(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.reclaim", ObservationSeq: 424242, ObservedAt: refusedObserved, Urgent: true,
	}), "an all-critical full event array must refuse a new critical diagnostic")

	recorder.access.Lock()
	queueCapacity := cap(recorder.diagnosticQueue)
	for index := 0; index < queueCapacity; index++ {
		require.True(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: "oom.offer", ObservationSeq: uint64(index + 1), ObservedAt: time.Now(),
		}))
	}
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.rebound", ObservationSeq: 5001, ObservedAt: time.Now(), Urgent: true,
	}))
	recorder.access.Unlock()
	require.NoError(t, recorder.Close())

	stats := readDiagnosticLossStats(t, newestReportFile(t, basePath, metadataFileName))
	require.Zero(t, stats.DiagnosticsPending)
	require.EqualValues(t, queueCapacity, stats.DiagnosticsAccepted)
	require.EqualValues(t, queueCapacity, stats.DiagnosticsDrained)
	require.Zero(t, stats.DiagnosticsOverflowDropped)
	require.EqualValues(t, 1, stats.DiagnosticsQueueDropped)
	require.EqualValues(t, 1, stats.RecordsDropped)
	require.NotNil(t, stats.RecordLosses)
	require.EqualValues(t, 1, stats.RecordLosses.Events)
	require.EqualValues(t, 1, stats.RecordLosses.EventTypes[eventTypeMemoryDiagnostic])
	diagnostic := stats.RecordLosses.Diagnostic
	require.NotNil(t, diagnostic)
	require.EqualValues(t, 1, diagnostic.Events)
	require.EqualValues(t, 424242, diagnostic.ObservationSeqMin)
	require.EqualValues(t, 424242, diagnostic.ObservationSeqMax)
	require.EqualValues(t, 1, diagnostic.ObservationSeqKnown)
	require.Equal(t, refusedObserved.UTC().Format(time.RFC3339Nano), diagnostic.ObservedAtMin)
	require.Equal(t, refusedObserved.UTC().Format(time.RFC3339Nano), diagnostic.ObservedAtMax)
	require.Equal(t, map[string]uint64{"reclaim": 1}, diagnostic.Classes)
	require.NotNil(t, stats.DiagnosticLosses)
	require.NotNil(t, stats.DiagnosticLosses.QueueFull)
	require.EqualValues(t, 1, stats.DiagnosticLosses.QueueFull.Records)
	require.EqualValues(t, 5001, stats.DiagnosticLosses.QueueFull.ObservationSeqMin)
	require.EqualValues(t, 5001, stats.DiagnosticLosses.QueueFull.ObservationSeqMax)
	require.EqualValues(t, 1, stats.DiagnosticLosses.QueueFull.Urgent)

	// The completed archive proves the full critical buffer and every accepted queued fact
	// reached disk; a non-zero loss account does not mean the report itself is incomplete.
	_, err := os.Stat(newestReportFile(t, basePath, completionMarkerFileName))
	require.NoError(t, err)
	archived := readJSONLines[eventRecord](t, newestReportFile(t, basePath, eventsFileName))
	checkpoints, diagnostics := 0, 0
	for _, event := range archived {
		if event.Type == eventTypeMemoryCheckpoint {
			checkpoints++
		}
		if event.Diagnostic != nil && event.Diagnostic.Kind == "oom.offer" {
			diagnostics++
		}
	}
	require.GreaterOrEqual(t, checkpoints, eventCapacity)
	require.Equal(t, queueCapacity, diagnostics)
}

// A failed close flush discards accepted queue items via dropQueuedDiagnosticsLocked. Even though
// the recording is incomplete and never archived, the metadata written into the kept draft must
// carry the closeFinalDrop entry with the caller's source sequence/time/classes, while the
// rolled-back 8191-event batch is accounted in recordLosses with diagnostic provenance. This is
// the write-failure/shutdown-overlap path: no later accepted event and no successful write.
func TestDiagnosticCloseFinalDropAfterFlushFailureKeepsLossRange(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(eventsPath)
		return err == nil && strings.Contains(string(content), eventTypeMemoryCheckpoint)
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, os.Chmod(eventsPath, 0o444))
	t.Cleanup(func() { _ = os.Chmod(eventsPath, 0o666) })

	// White-box: fill the event array to the drain boundary and put three already-accepted items
	// in the queue WITHOUT waking the worker. Close is therefore the only flusher; its pre-flush
	// must fail on the read-only events file and drop the accepted queue items as final drops.
	recorder.access.Lock()
	fill := diagnosticEventDrainLimit
	recorder.events = make([]eventRecord, fill)
	for index := range recorder.events {
		recorder.events[index] = eventRecord{
			Type: eventTypeMemoryCheckpoint, EventID: uint64(900000 + index), MonoMS: int64(500000 + index),
			Diagnostic: &memoryDiagnosticRecord{
				Kind: eventTypeMemoryCheckpoint, ObservationSeq: uint64(20000 + index),
				ObservedAt: time.Unix(1700000000, 0).UTC().Format(time.RFC3339Nano), ObservedMonoMS: int64(index),
			},
		}
	}
	origin := time.Now().Add(-3 * time.Second)
	classes := []string{"oom.reclaim", "oom.rebound", "oom.gc-run"}
	starts := []time.Time{origin, origin.Add(time.Second), origin.Add(2 * time.Second)}
	urgent := []bool{true, false, true}
	for index := range classes {
		recorder.diagnosticQueue <- queuedMemoryDiagnostic{
			kind: classes[index], observationSeq: uint64(7100 + index), observed: starts[index], urgent: urgent[index],
		}
	}
	recorder.diagnosticAccepted.Add(3)
	recorder.access.Unlock()

	closeErr := recorder.Close()
	require.Error(t, closeErr)
	require.Contains(t, closeErr.Error(), "recording incomplete")
	_, statErr := os.Stat(filepath.Join(basePath, ReportsDirectoryName))
	require.True(t, os.IsNotExist(statErr), "an incomplete recording must not be archived")
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	_, statErr = os.Stat(filepath.Join(draftPath, completionMarkerFileName))
	require.True(t, os.IsNotExist(statErr))

	stats := readDiagnosticLossStats(t, filepath.Join(draftPath, metadataFileName))
	require.Zero(t, stats.DiagnosticsPending)
	require.EqualValues(t, 3, stats.DiagnosticsAccepted)
	require.EqualValues(t, 3, stats.DiagnosticsOverflowDropped)
	require.EqualValues(t, 3, stats.DiagnosticsDropped)
	require.Zero(t, stats.DiagnosticsQueueDropped)
	require.NotNil(t, stats.DiagnosticLosses)
	require.Nil(t, stats.DiagnosticLosses.QueueFull)
	drop := stats.DiagnosticLosses.CloseFinalDrop
	require.NotNil(t, drop)
	require.EqualValues(t, 3, drop.Records)
	require.EqualValues(t, 3, drop.Observations)
	require.Equal(t, origin.UTC().Format(time.RFC3339Nano), drop.ObservedAtMin)
	require.Equal(t, starts[2].UTC().Format(time.RFC3339Nano), drop.ObservedAtMax)
	require.Equal(t, origin.Sub(recorder.baseTime).Milliseconds(), drop.ObservedMonoMSMin)
	require.Equal(t, starts[2].Sub(recorder.baseTime).Milliseconds(), drop.ObservedMonoMSMax)
	require.EqualValues(t, 7100, drop.ObservationSeqMin)
	require.EqualValues(t, 7102, drop.ObservationSeqMax)
	require.EqualValues(t, 3, drop.ObservationSeqKnown)
	require.EqualValues(t, 2, drop.Urgent)
	require.Equal(t, map[string]uint64{"reclaim": 1, "rebound": 1, "gcRun": 1}, drop.Classes)

	// The 8191-event batch failed its rollback and was dropped: recordLosses keeps the existing
	// eventId/recorded-time bounds and now also names the diagnostic source seq/class.
	require.NotNil(t, stats.RecordLosses)
	require.EqualValues(t, fill, stats.RecordLosses.Events)
	require.EqualValues(t, 900000, stats.RecordLosses.EventIDMin)
	require.EqualValues(t, 900000+fill-1, stats.RecordLosses.EventIDMax)
	require.NotNil(t, stats.RecordLosses.Diagnostic)
	require.EqualValues(t, fill, stats.RecordLosses.Diagnostic.Events)
	require.EqualValues(t, 20000, stats.RecordLosses.Diagnostic.ObservationSeqMin)
	require.EqualValues(t, 20000+fill-1, stats.RecordLosses.Diagnostic.ObservationSeqMax)
	require.EqualValues(t, fill, stats.RecordLosses.Diagnostic.ObservationSeqKnown)
	require.EqualValues(t, fill, stats.RecordLosses.EventTypes[eventTypeMemoryCheckpoint])
}

// RecordDiagnosticLoss is out of band: it needs no queue slot, works while the queue is full,
// and is rendered by samplingStats without any later accepted event. The closed admission gate
// is a separate entry from queue-full and is counted separately from accepted-path losses.
func TestRecordDiagnosticLossIsOutOfBandAndClosedGateIsSeparateEntry(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	recorder.baseTime = time.Now()
	queueCapacity := cap(recorder.diagnosticQueue)
	for index := 0; index < queueCapacity; index++ {
		require.True(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: "oom.offer", ObservationSeq: uint64(index + 1),
		}))
	}
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.offer", ObservationSeq: 8888, ObservedAt: time.Now().Add(-time.Second),
	}))

	first := time.Now().Add(-2 * time.Second)
	last := first.Add(time.Second)
	require.True(t, recorder.RecordDiagnosticLoss(DiagnosticLossReport{
		Entry: DiagnosticLossObserverPendingFull, Records: 1, Observations: 37,
		FirstObservedAt: first, LastObservedAt: last,
		FirstObservationSeq: 4000, LastObservationSeq: 4036,
		FirstEventSequence: 500, LastEventSequence: 536,
		Classes: map[string]uint64{"offer": 1},
	}))
	require.True(t, recorder.RecordDiagnosticLoss(DiagnosticLossReport{
		Entry: DiagnosticLossObserverSinkReplaced, Records: 2, Observations: 2,
		FirstObservedAt: first, LastObservedAt: last,
		FirstObservationSeq: 4100, LastObservationSeq: 4101,
		Classes: map[string]uint64{"offer": 1, "gc-gate": 1},
	}))
	require.False(t, recorder.RecordDiagnosticLoss(DiagnosticLossReport{
		Entry: DiagnosticLossEntry("unknown"), Records: 1,
	}))

	recorder.diagnosticAccess.Lock()
	recorder.diagnosticClosed = true
	recorder.diagnosticAccess.Unlock()
	closedObserved := time.Now()
	require.False(t, recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind: "oom.reclaim", ObservationSeq: 9001, ObservedAt: closedObserved, Urgent: true,
	}))

	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, 1, stats.DiagnosticsQueueDropped)
	require.EqualValues(t, 1, stats.DiagnosticsClosedDropped)
	require.EqualValues(t, 1, stats.DiagnosticsDropped, "accepted-path loss excludes never-accepted closed refusals")
	require.NotNil(t, stats.DiagnosticLosses)
	require.NotNil(t, stats.DiagnosticLosses.QueueFull)
	require.EqualValues(t, 1, stats.DiagnosticLosses.QueueFull.Records)
	require.EqualValues(t, 8888, stats.DiagnosticLosses.QueueFull.ObservationSeqMax)
	observer := stats.DiagnosticLosses.ObserverPendingFull
	require.NotNil(t, observer)
	require.EqualValues(t, 1, observer.Records)
	require.EqualValues(t, 37, observer.Observations)
	require.Equal(t, first.UTC().Format(time.RFC3339Nano), observer.ObservedAtMin)
	require.Equal(t, last.UTC().Format(time.RFC3339Nano), observer.ObservedAtMax)
	require.Equal(t, first.Sub(recorder.baseTime).Milliseconds(), observer.ObservedMonoMSMin)
	require.Equal(t, last.Sub(recorder.baseTime).Milliseconds(), observer.ObservedMonoMSMax)
	require.EqualValues(t, 4000, observer.ObservationSeqMin)
	require.EqualValues(t, 4036, observer.ObservationSeqMax)
	require.EqualValues(t, 1, observer.ObservationSeqKnown)
	require.EqualValues(t, 500, observer.EventSeqMin)
	require.EqualValues(t, 536, observer.EventSeqMax)
	require.EqualValues(t, 1, observer.EventSeqKnown)
	require.Equal(t, map[string]uint64{"offer": 1}, observer.Classes)
	replaced := stats.DiagnosticLosses.ObserverSinkReplaced
	require.NotNil(t, replaced)
	require.EqualValues(t, 2, replaced.Records)
	require.Equal(t, map[string]uint64{"offer": 1, "gcGate": 1}, replaced.Classes)
	closed := stats.DiagnosticLosses.EnqueueClosed
	require.NotNil(t, closed)
	require.EqualValues(t, 1, closed.Records)
	require.EqualValues(t, 9001, closed.ObservationSeqMin)
	require.EqualValues(t, 1, closed.Urgent)
	require.Equal(t, map[string]uint64{"reclaim": 1}, closed.Classes)

	// The rendered document is JSON-additive and omits empty entries.
	encoded, err := json.Marshal(stats.DiagnosticLosses)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"queueFull"`)
	require.Contains(t, string(encoded), `"observerPendingFull"`)
	require.NotContains(t, string(encoded), `"closeFinalDrop":{`)
}

// Shutdown overlap: producers keep calling Enqueue while Close fences the queue. Every accepted
// item must be drained (no overflow when the close flush succeeds), and every refusal must be
// accounted exactly once by the queue-full or closed entry, never silently dropped or double
// counted. Queue-full accounting freezes when the admission gate closes, so the archived ledger
// matches the in-memory final count for that entry even though closed refusals may arrive after
// metadata was rendered.
func TestDiagnosticLossAccountingOverlapsShutdownWithoutDoubleCount(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	// Prevent the worker draining while the queue is filled to capacity, guaranteeing queue-full
	// refusals before Close starts.
	recorder.access.Lock()
	const producers = 6
	const perProducer = 300
	var accepted atomic.Uint64
	var start sync.WaitGroup
	start.Add(producers)
	ready := make(chan struct{})
	var producersDone sync.WaitGroup
	for producer := 0; producer < producers; producer++ {
		producersDone.Add(1)
		go func(producer int) {
			defer producersDone.Done()
			start.Done()
			<-ready
			for sequence := 0; sequence < perProducer; sequence++ {
				if recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
					Kind: "oom.offer", ObservationSeq: uint64(100000 + producer*perProducer + sequence),
					ObservedAt: time.Now(),
				}) {
					accepted.Add(1)
				}
			}
		}(producer)
	}
	start.Wait()
	close(ready)
	require.Eventually(t, func() bool {
		return recorder.diagnosticQueueDropped.Load() > 0
	}, 5*time.Second, time.Millisecond, "the full queue must refuse producers")
	recorder.access.Unlock()

	closeDone := make(chan error, 1)
	go func() { closeDone <- recorder.Close() }()
	producersDone.Wait()
	require.NoError(t, <-closeDone)

	final := recorder.samplingStatsDocument()
	require.Zero(t, final.DiagnosticsPending)
	require.Zero(t, final.DiagnosticsOverflowDropped)
	require.Equal(t, accepted.Load(), final.DiagnosticsAccepted)
	require.Equal(t, final.DiagnosticsAccepted, final.DiagnosticsDrained)
	require.EqualValues(t, producers*perProducer, final.DiagnosticsAccepted+final.DiagnosticsQueueDropped+final.DiagnosticsClosedDropped,
		"every Enqueue attempt is either accepted or refused at exactly one gate")
	require.NotNil(t, final.DiagnosticLosses)
	require.NotNil(t, final.DiagnosticLosses.QueueFull)
	require.Equal(t, final.DiagnosticsQueueDropped, final.DiagnosticLosses.QueueFull.Records,
		"queue-full refusals are each accounted exactly once")
	if final.DiagnosticsClosedDropped > 0 {
		require.NotNil(t, final.DiagnosticLosses.EnqueueClosed)
		require.Equal(t, final.DiagnosticsClosedDropped, final.DiagnosticLosses.EnqueueClosed.Records)
	}

	stats := readDiagnosticLossStats(t, newestReportFile(t, basePath, metadataFileName))
	require.Equal(t, final.DiagnosticsQueueDropped, stats.DiagnosticsQueueDropped)
	require.NotNil(t, stats.DiagnosticLosses)
	require.NotNil(t, stats.DiagnosticLosses.QueueFull)
	require.Equal(t, final.DiagnosticsQueueDropped, stats.DiagnosticLosses.QueueFull.Records,
		"the archived queue-full ledger matches the final count: the closed gate cannot add to it")
	require.Equal(t, final.DiagnosticsAccepted, stats.DiagnosticsAccepted)
}
