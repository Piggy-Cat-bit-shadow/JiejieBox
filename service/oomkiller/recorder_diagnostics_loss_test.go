package oomkiller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func readRecorderEventRecords(t *testing.T, draftPath string) []eventRecord {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(draftPath, eventsFileName))
	require.NoError(t, err)
	var events []eventRecord
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event eventRecord
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		events = append(events, event)
	}
	return events
}

// The urgent diagnostic queue assigns a monotonic source sequence at enqueue, before the
// capacity check. Accepted pressure/reset events show their sequence; a full queue and the closed
// gate each leave a durable diagnosticOverflow entry with count, class split, first/last observed
// time and first/last lost sequence. The last refusals happen while the worker is still blocked
// and no accepted job follows them, yet the overflow event still records them before Close.
func TestUrgentQueueOverflowRecordsRangesClassesAndClosedEntry(t *testing.T) {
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

	before := memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true}
	after := memorySample{usage: 34 << 20, available: 8 << 20, availableKnown: true}
	// Sequence 1 is accepted into the worker; its metadata callback blocks the worker.
	require.True(t, recorder.enqueuePressureDiagnostics(before))
	select {
	case <-metadataEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the urgent diagnostic worker never reached the blocked metadata provider")
	}
	initial := recorder.DiagnosticQueueStats()
	require.True(t, initial.InFlight)
	require.Equal(t, recorderDiagnosticQueueCapacity, initial.QueueCapacity)
	require.Equal(t, recorderDiagnosticQueueCapacity-recorderDiagnosticResetReserve, initial.PressureCapacity)

	// Sequences 2..25 are accepted pressure jobs; sequence 26 is refused (queue full, pressure).
	for index := 0; index < initial.PressureCapacity; index++ {
		require.Truef(t, recorder.enqueuePressureDiagnostics(before), "pressure slot %d", index)
	}
	require.False(t, recorder.enqueuePressureDiagnostics(before))
	// Sequences 27..34 are accepted reset jobs (reserved tail); sequence 35 is refused.
	for index := initial.PressureCapacity; index < initial.QueueCapacity; index++ {
		require.Truef(t, recorder.enqueueResetDiagnostics("threshold", before, after, 5, false, true), "reset slot %d", index)
	}
	require.False(t, recorder.enqueueResetDiagnostics("threshold", before, after, 5, false, true))

	// Stop the queue while the worker is still blocked: the next two refusals take the closed
	// entry (sequences 36 pressure, 37 reset) and are the last events offered.
	stopped := make(chan struct{})
	go func() {
		recorder.stopDiagnostics()
		close(stopped)
	}()
	require.Eventually(t, func() bool {
		recorder.diagnostics.access.Lock()
		defer recorder.diagnostics.access.Unlock()
		return recorder.diagnostics.stopping
	}, 5*time.Second, time.Millisecond, "stopDiagnostics never closed the request gate")
	require.False(t, recorder.enqueuePressureDiagnostics(before), "sequence 36: closed pressure refusal")
	require.False(t, recorder.enqueueResetDiagnostics("threshold", before, after, 5, false, true), "sequence 37: closed reset refusal")

	releaseMetadata()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("stopDiagnostics did not finish after releasing the blocked provider")
	}

	stats := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 33, stats.Accepted, "1 in flight + 24 pressure + 8 reset")
	require.EqualValues(t, 33, stats.Finished)
	require.EqualValues(t, 1, stats.DroppedPressure)
	require.EqualValues(t, 1, stats.DroppedReset)
	require.EqualValues(t, 2, stats.DroppedClosed)
	require.EqualValues(t, 4, stats.DroppedTotal)
	require.Zero(t, stats.QueueDepth)
	require.False(t, stats.InFlight)
	require.False(t, stats.WorkerRunning)
	require.GreaterOrEqual(t, stats.OverflowEvents, uint64(1))

	events := readRecorderEventRecords(t, recorder.draftPath)
	var overflows []eventRecord
	for _, event := range events {
		if event.Type == eventTypeDiagnosticOverflow {
			overflows = append(overflows, event)
		}
	}
	require.NotEmpty(t, overflows, "the loss account must be durable even though no job follows the refusals")
	var queueFull, closed recorderDiagnosticLoss
	var overflowCount int
	for _, event := range overflows {
		overflowCount++
		require.Equal(t, "diagnostic-queue-full", event.Reason)
		require.EqualValues(t, 4, event.DiagnosticDropped)
		require.EqualValues(t, 1, event.DiagnosticDroppedPressure)
		require.EqualValues(t, 1, event.DiagnosticDroppedReset)
		require.EqualValues(t, 2, event.DiagnosticDroppedClosed)
		require.EqualValues(t, 4, event.DiagnosticDroppedTotal)
		require.Equal(t, recorderDiagnosticQueueCapacity, event.DiagnosticQueueCapacity)
		for _, loss := range event.DiagnosticLosses {
			switch loss.Entry {
			case "queue-full":
				queueFull = loss
			case "closed":
				closed = loss
			default:
				t.Fatalf("unexpected diagnostic loss entry %q", loss.Entry)
			}
		}
	}
	require.Equal(t, 1, overflowCount, "all four refusals are recorded in one overflow event")
	require.Equal(t, "queue-full", queueFull.Entry)
	require.EqualValues(t, 2, queueFull.Count)
	require.EqualValues(t, 1, queueFull.Pressure)
	require.EqualValues(t, 1, queueFull.Reset)
	require.EqualValues(t, 26, queueFull.FirstSequence)
	require.EqualValues(t, 35, queueFull.LastSequence)
	require.NotEmpty(t, queueFull.FirstObservedAt)
	require.NotEmpty(t, queueFull.LastObservedAt)
	firstAt, err := time.Parse(time.RFC3339Nano, queueFull.FirstObservedAt)
	require.NoError(t, err)
	lastAt, err := time.Parse(time.RFC3339Nano, queueFull.LastObservedAt)
	require.NoError(t, err)
	require.False(t, firstAt.After(lastAt))
	require.LessOrEqual(t, queueFull.FirstObservedMonoMS, queueFull.LastObservedMonoMS)
	require.Equal(t, firstAt.Sub(recorder.diagnosticBaseTime).Milliseconds(), queueFull.FirstObservedMonoMS)
	require.Equal(t, lastAt.Sub(recorder.diagnosticBaseTime).Milliseconds(), queueFull.LastObservedMonoMS)

	require.Equal(t, "closed", closed.Entry)
	require.EqualValues(t, 2, closed.Count)
	require.EqualValues(t, 1, closed.Pressure)
	require.EqualValues(t, 1, closed.Reset)
	require.EqualValues(t, 36, closed.FirstSequence)
	require.EqualValues(t, 37, closed.LastSequence)
	require.NotEmpty(t, closed.FirstObservedAt)
	require.NotEmpty(t, closed.LastObservedAt)

	// Accepted pressure/reset events carry their assigned sequence and enqueue (collection) time,
	// so the archive itself shows the gap left by the refused sequences 26 and 35..37.
	seen := map[uint64]int{}
	for _, event := range events {
		if event.Type != eventTypePressure && event.Type != eventTypeReset {
			continue
		}
		require.NotZero(t, event.DiagnosticSeq)
		require.NotEmpty(t, event.DiagnosticObservedAt)
		seen[event.DiagnosticSeq]++
	}
	for sequence := uint64(1); sequence <= 25; sequence++ {
		require.Equal(t, 1, seen[sequence], "accepted sequence %d", sequence)
	}
	for sequence := uint64(27); sequence <= 34; sequence++ {
		require.Equal(t, 1, seen[sequence], "accepted sequence %d", sequence)
	}
	for _, sequence := range []uint64{26, 35, 36, 37} {
		require.Zero(t, seen[sequence], "refused sequence %d must not appear on an accepted event", sequence)
	}
	require.Len(t, seen, 33)
}

// A sink that implements the optional loss extension records both the event batch and the
// out-of-band incremental loss reports so tests can assert delivery and retry.
type memoryDiagnosticLossCaptureSink struct {
	access sync.Mutex
	events []MemoryDiagnosticEvent
	losses []MemoryDiagnosticLossReport
	refuse bool
}

func (s *memoryDiagnosticLossCaptureSink) RecordMemoryDiagnostic(event MemoryDiagnosticEvent) {
	s.access.Lock()
	s.events = append(s.events, copyMemoryDiagnosticEvent(event))
	s.access.Unlock()
}

func (s *memoryDiagnosticLossCaptureSink) RecordMemoryDiagnosticLoss(loss MemoryDiagnosticLossReport) bool {
	s.access.Lock()
	defer s.access.Unlock()
	if s.refuse {
		return false
	}
	s.losses = append(s.losses, loss)
	return true
}

func (s *memoryDiagnosticLossCaptureSink) setRefuse(refuse bool) {
	s.access.Lock()
	s.refuse = refuse
	s.access.Unlock()
}

func (s *memoryDiagnosticLossCaptureSink) lossReports() []MemoryDiagnosticLossReport {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]MemoryDiagnosticLossReport(nil), s.losses...)
}

// The observer's pending queue is full; a trailing Offer aggregate is sealed by Finalize and
// dropped there. Without any later accepted event, Finalize must still deliver a loss report out
// of band (not through pending) with the aggregate's full raw-observation span, sequences, times
// and class; the snapshot exposes the same cumulative ledger.
func TestObserverPendingOverflowReportsTrailingAggregateOutOfBand(t *testing.T) {
	sink := &memoryDiagnosticLossCaptureSink{}
	observer := newMemoryDiagnosticObserver(sink)
	origin := time.Now().Add(-time.Minute)
	for index := 0; index < memoryDiagnosticPendingSize; index++ {
		observer.stage(MemoryDiagnosticEvent{
			Kind: MemoryDiagnosticEventGCGate, At: origin.Add(time.Duration(index) * time.Millisecond),
			GCGate: &MemoryDiagnosticGCGate{At: origin, Gate: "shouldFreeOSMemory"},
		})
	}
	firstAt := origin.Add(10 * time.Second)
	for index := 0; index < 3; index++ {
		observer.stage(testAggregateNoCandidateOffer(
			uint64(500+index), uint64(10+index), uint64(1000+index),
			firstAt.Add(time.Duration(index)*time.Second), "armed", time.Second,
		))
	}
	observer.Finalize()

	require.Len(t, sink.events, memoryDiagnosticPendingSize, "the old pending batch is delivered; the trailing aggregate is not")
	reports := sink.lossReports()
	require.Len(t, reports, 1)
	loss := reports[0]
	require.Equal(t, MemoryDiagnosticLossPendingFull, loss.Entry)
	require.EqualValues(t, 1, loss.Records)
	require.EqualValues(t, 3, loss.Observations, "one aggregate record stands for three raw offers")
	require.EqualValues(t, 129, loss.FirstEventSequence)
	require.EqualValues(t, 131, loss.LastEventSequence)
	require.EqualValues(t, 500, loss.FirstObservationSequence)
	require.EqualValues(t, 502, loss.LastObservationSequence)
	require.Equal(t, firstAt, loss.FirstAt)
	require.Equal(t, firstAt.Add(2*time.Second), loss.LastAt)
	require.Equal(t, map[string]uint64{"offer": 1}, loss.Classes)

	require.EqualValues(t, 3, observer.DroppedPendingCount())
	snapshot := observer.Snapshot()
	require.EqualValues(t, 3, snapshot.DroppedPending)
	require.EqualValues(t, 1, snapshot.DroppedPendingRecords)
	require.Len(t, snapshot.Loss, 1)
	require.Equal(t, loss, snapshot.Loss[0])
	require.EqualValues(t, 131, snapshot.EventSequence)
}

// A refused report is retried on a later flush/Finalize without duplicating: the in-flight range
// returns to the unreported ledger, is delivered exactly once when the sink accepts, and the
// cumulative Snapshot.Loss detail remains visible throughout.
func TestObserverLossReportRetriesAfterSinkRefusalWithoutDuplication(t *testing.T) {
	sink := &memoryDiagnosticLossCaptureSink{refuse: true}
	observer := newMemoryDiagnosticObserver(sink)
	origin := time.Now().Add(-time.Minute)
	for index := 0; index < memoryDiagnosticPendingSize; index++ {
		observer.stage(MemoryDiagnosticEvent{
			Kind: MemoryDiagnosticEventGCGate, At: origin,
			GCGate: &MemoryDiagnosticGCGate{At: origin, Gate: "shouldFreeOSMemory"},
		})
	}
	observer.stage(testAggregateNoCandidateOffer(900, 20, 2048, origin.Add(time.Second), "armed", time.Second))
	observer.stage(testAggregateNoCandidateOffer(901, 21, 2049, origin.Add(2*time.Second), "armed", time.Second))
	observer.Finalize()
	require.Empty(t, sink.lossReports(), "the refused loss report must not be treated as delivered")
	snapshot := observer.Snapshot()
	require.Len(t, snapshot.Loss, 1)
	require.EqualValues(t, 2, snapshot.Loss[0].Observations, "cumulative detail stays visible while delivery is pending")
	require.EqualValues(t, 2, snapshot.DroppedPending)

	sink.setRefuse(false)
	observer.flush()
	reports := sink.lossReports()
	require.Len(t, reports, 1)
	require.EqualValues(t, 2, reports[0].Observations)
	require.EqualValues(t, 1, reports[0].Records)
	require.EqualValues(t, 129, reports[0].FirstEventSequence)
	require.EqualValues(t, 130, reports[0].LastEventSequence)
	require.Equal(t, map[string]uint64{"offer": 1}, reports[0].Classes)
	observer.flush()
	require.Len(t, sink.lossReports(), 1, "a second flush must not duplicate an acknowledged report")
	require.Len(t, observer.Snapshot().Loss, 1, "cumulative snapshot ledger is not cleared by delivery")
}

// Replacing the sink discards pending events; that boundary is its own ledger entry with the
// event counts, classes and sequence/time range, reported through the replacement sink.
func TestObserverSinkReplacementRecordsLossRange(t *testing.T) {
	firstSink := &memoryDiagnosticLossCaptureSink{}
	observer := newMemoryDiagnosticObserver(firstSink)
	origin := time.Now().Add(-time.Minute)
	for index := 0; index < 5; index++ {
		observer.stage(MemoryDiagnosticEvent{
			Kind: MemoryDiagnosticEventGCGate, At: origin.Add(time.Duration(index) * time.Second),
			ObservationSequence: uint64(700 + index), ObservationSequenceKnown: true,
			GCGate: &MemoryDiagnosticGCGate{At: origin, Gate: "shouldFreeOSMemory"},
		})
	}
	replacement := &memoryDiagnosticLossCaptureSink{}
	observer.SetSink(replacement)
	require.Empty(t, firstSink.events, "pending events are not delivered to the replacement")
	observer.flush()
	reports := replacement.lossReports()
	require.Len(t, reports, 1)
	loss := reports[0]
	require.Equal(t, MemoryDiagnosticLossSinkReplaced, loss.Entry)
	require.EqualValues(t, 5, loss.Records)
	require.EqualValues(t, 5, loss.Observations)
	require.EqualValues(t, 1, loss.FirstEventSequence)
	require.EqualValues(t, 5, loss.LastEventSequence)
	require.EqualValues(t, 700, loss.FirstObservationSequence)
	require.EqualValues(t, 704, loss.LastObservationSequence)
	require.Equal(t, origin, loss.FirstAt)
	require.Equal(t, origin.Add(4*time.Second), loss.LastAt)
	require.Equal(t, map[string]uint64{"gc-gate": 5}, loss.Classes)
	snapshot := observer.Snapshot()
	require.EqualValues(t, 5, snapshot.DroppedPending)
	require.EqualValues(t, 5, snapshot.DroppedPendingRecords)
	require.Len(t, snapshot.Loss, 1)
	require.Equal(t, loss, snapshot.Loss[0])
}
