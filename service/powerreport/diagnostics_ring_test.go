package powerreport

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/require"
)

func recentTestSample(index int) recentBasicSample {
	return recentBasicSample{
		MonoMS:            int64(index) * 1000,
		EpochMS:           int64(index) * 1000,
		SampleSeq:         uint64(index * 2),
		FootprintBytes:    uint64(index) * 4096,
		GoTotalBytes:      uint64(index) * 2048,
		GoHeapLiveBytes:   uint64(index) * 1024,
		GoStacksBytes:     uint64(index) * 256,
		Goroutines:        uint64(index),
		ConnectionsActive: int64(index),
		ConnectionsClosed: uint64(index / 2),
		GCCycles:          uint64(index),
		GCMS:              int64(index),
		CPUUserMS:         int64(index),
		CPUSystemMS:       int64(index),
		Availability: recentSampleFootprintValid | recentSampleCPUTimeValid |
			recentSampleGoroutinesValid | recentSampleGCCyclesValid | recentSampleGCMSTimeValid,
	}
}

// The ring lives inline in Recorder and every heap snapshot is bounded by the same declared
// budget. The hottest operation (putting one basic sample into the ring) must not allocate.
func TestDiagnosticRingStorageBudgetAndAddAllocations(t *testing.T) {
	sampleSize := int(unsafe.Sizeof(recentBasicSample{}))
	require.Equal(t, diagnosticRingSlotBudget, sampleSize,
		"the compact basic sample must stay inside its 128-byte slot budget")
	require.LessOrEqual(t, sampleSize, 128)
	require.Equal(t, diagnosticRingCapacity*sampleSize, 8<<10, "the live ring keeps the 64-slot, 8 KiB sample payload")
	require.Equal(t, 40<<10, diagnosticRingPayloadBudgetBytes,
		"live + queued + in-flight snapshot sample payload is fixed at 40 KiB")
	require.Equal(t, 48<<10, diagnosticRingMemoryBudgetBytes,
		"the complete resident ring/queue/header budget is fixed at 48 KiB")

	// Account for every fixed owner of sample storage: the live ring, two generations (queued
	// and in-flight/retry) of up to PendingLimit snapshot sample arrays, their batch headers and
	// the pending slice header. This is the whole live sample owner set; payload bytes in an
	// appendRecords encoder are transient and bounded by one snapshot, not retained state.
	resident := int(unsafe.Sizeof(recentSampleRing{})) +
		2*diagnosticRingPendingLimit*(int(unsafe.Sizeof(recentDiagnosticsBatch{}))+
			diagnosticRingCapacity*sampleSize) +
		int(unsafe.Sizeof(([]recentDiagnosticsBatch)(nil)))
	require.LessOrEqual(t, resident, diagnosticRingMemoryBudgetBytes,
		"actual fixed resident storage %d exceeds the declared %d-byte budget", resident, diagnosticRingMemoryBudgetBytes)
	t.Logf("recentBasicSample=%d B recentSampleRing=%d B resident-bound=%d B payload-budget=%d B memory-budget=%d B",
		sampleSize, unsafe.Sizeof(recentSampleRing{}), resident,
		diagnosticRingPayloadBudgetBytes, diagnosticRingMemoryBudgetBytes)

	var ring recentSampleRing
	sample := recentTestSample(1)
	allocs := testing.AllocsPerRun(1000, func() {
		ring.add(sample)
	})
	require.Zero(t, allocs, "adding a basic sample must not allocate maps, strings, slices or heap values")
	require.EqualValues(t, 1001, ring.recorded, "one warm-up insertion plus 1000 measured insertions")
	require.Equal(t, diagnosticRingCapacity, ring.count)
}

func BenchmarkDiagnosticRingAdd(b *testing.B) {
	var ring recentSampleRing
	sample := recentTestSample(1)
	b.ReportAllocs()
	b.SetBytes(int64(unsafe.Sizeof(recentBasicSample{})))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sample.MonoMS = int64(i)
		sample.SampleSeq = uint64(i + 1)
		ring.add(sample)
	}
	b.StopTimer()
	if ring.recorded != uint64(b.N) {
		b.Fatalf("recorded = %d, want %d", ring.recorded, b.N)
	}
}

// A full ring keeps the most recent 64 samples in chronological order and reports the exact
// count, monotonic/wall time bounds and both report and ring-local sequence bounds of what it
// overwrote. Capturing does not renumber or duplicate slots; the next capture starts after the
// delivered watermark.
func TestDiagnosticRingOverflowAccountsLostSamplesAndKeepsOrder(t *testing.T) {
	var ring recentSampleRing
	for index := 1; index <= 100; index++ {
		ring.add(recentTestSample(index))
	}
	require.Equal(t, diagnosticRingCapacity, ring.count)
	require.EqualValues(t, 100, ring.recorded)
	require.EqualValues(t, 36, ring.overwritten)
	require.Zero(t, ring.queueDropped)
	require.Equal(t, diagnosticRingLoss{
		Count: 36, MonoMSMin: 1000, MonoMSMax: 36000,
		SampleSeqMin: 2, SampleSeqMax: 72, RingSeqMin: 1, RingSeqMax: 36,
		SampleSeqGap: 35,
	}, ring.dropped)
	for index := 0; index < diagnosticRingCapacity; index++ {
		sample := ring.at(index)
		require.EqualValues(t, index+37, sample.RingSeq)
		require.Equal(t, int64(index+37)*1000, sample.MonoMS)
		require.EqualValues(t, (index+37)*2, sample.SampleSeq)
	}
	require.EqualValues(t, 37, ring.at(0).RingSeq)

	recorder := NewRecorder(Options{})
	recorder.recentRing = ring
	require.True(t, recorder.captureRecentHistoryLocked(time.UnixMilli(100_000), "test-overflow"))
	require.Len(t, recorder.pendingRecentHistory, 1)
	batch := recorder.pendingRecentHistory[0]
	require.Len(t, batch.Samples, diagnosticRingCapacity)
	require.EqualValues(t, 37, batch.Samples[0].RingSeq)
	require.EqualValues(t, 100, batch.Samples[len(batch.Samples)-1].RingSeq)
	require.Equal(t, int64(63_000), batch.WindowSpanMS)
	require.Equal(t, batch.WindowEndMonoMS-batch.WindowStartMonoMS, batch.WindowSpanMS)
	require.Equal(t, recorder.reportID, batch.ReportID)
	require.Equal(t, recorder.processEpochID, batch.ProcessEpoch)
	require.Equal(t, diagnosticRingVersion, batch.Version)

	// Slots that were already emitted may be overwritten without being called lost. Only a
	// still-uncaptured slot starts a new loss interval.
	recorder.recentRing.add(recentTestSample(101))
	require.EqualValues(t, 36, recorder.recentRing.dropped.Count, "overwriting an emitted slot is not a loss")
	for index := 102; index <= 165; index++ {
		recorder.recentRing.add(recentTestSample(index))
	}
	require.EqualValues(t, 37, recorder.recentRing.dropped.Count)
	require.EqualValues(t, 1, recorder.recentRing.dropped.RingSeqMin)
	require.EqualValues(t, 101, recorder.recentRing.dropped.RingSeqMax)
	require.EqualValues(t, 102, recorder.recentRing.at(0).RingSeq)
	require.EqualValues(t, 165, recorder.recentRing.at(63).RingSeq)

	require.True(t, recorder.captureRecentHistoryLocked(time.UnixMilli(200_000), "test-next"))
	require.Len(t, recorder.pendingRecentHistory, 2)
	next := recorder.pendingRecentHistory[1]
	require.EqualValues(t, 102, next.Samples[0].RingSeq)
	require.EqualValues(t, 165, next.Samples[len(next.Samples)-1].RingSeq)
}

// The fixed 64 slots are a worst-case bound; the emitted snapshot is the trailing 60-second
// lookback window. A faster cadence fills more slots inside that window, it does not enlarge it.
func TestDiagnosticRingRetainedSpanTracksActualSampleCadence(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		intervalMS int64
		wantCount  int
	}{
		{name: "one-second", intervalMS: 1_000, wantCount: 61},
		{name: "five-second-burst", intervalMS: 5_000, wantCount: 13},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := NewRecorder(Options{})
			for index := 0; index < 70; index++ {
				recorder.recentRing.add(recentBasicSample{
					MonoMS: int64(index) * testCase.intervalMS, SampleSeq: uint64(index + 1),
				})
			}
			capturedAt := recorder.baseTime.Add(time.Duration(69*testCase.intervalMS) * time.Millisecond)
			require.True(t, recorder.captureRecentHistoryLocked(capturedAt, "cadence-test"))
			batch := recorder.pendingRecentHistory[0]
			require.Len(t, batch.Samples, testCase.wantCount)
			require.Equal(t, int64(60_000), batch.WindowSpanMS)
			require.Equal(t, batch.WindowEndMonoMS-batch.WindowStartMonoMS, batch.WindowSpanMS)
			require.Greater(t, batch.WindowSpanMS, int64(30_000))
			require.LessOrEqual(t, batch.WindowSpanMS, int64(60_000))
		})
	}
}

// Pending snapshots are bounded independently from the ring. Overflow is not silent: the oldest
// queued snapshot is evicted and its samples extend the additive loss bounds. A burst of key
// events still receives its own accepted events; it only competes for supplementary snapshots.
func TestDiagnosticRingPendingQueueOverflowIsAccounted(t *testing.T) {
	recorder := NewRecorder(Options{})
	for index := 1; index <= diagnosticRingPendingLimit+2; index++ {
		recorder.recentRing.add(recentTestSample(index))
		require.True(t, recorder.captureRecentHistoryLocked(time.UnixMilli(int64(index)), "queue-test"))
	}
	require.Len(t, recorder.pendingRecentHistory, diagnosticRingPendingLimit)
	require.Equal(t, "queue-test", recorder.pendingRecentHistory[0].Trigger)
	require.EqualValues(t, 3, recorder.pendingRecentHistory[0].Samples[0].RingSeq)
	require.EqualValues(t, 4, recorder.pendingRecentHistory[1].Samples[0].RingSeq)

	stats := recorder.diagnosticRingStatsDocument()
	require.EqualValues(t, 4, stats.SamplesRecorded)
	require.EqualValues(t, 4, stats.SamplesCaptured)
	require.EqualValues(t, 0, stats.SamplesWritten)
	require.EqualValues(t, 2, stats.SamplesDropped)
	require.Zero(t, stats.SamplesOverwritten)
	require.EqualValues(t, 2, stats.SamplesQueueDropped)
	require.EqualValues(t, 2, stats.UnwrittenSamples)
	require.EqualValues(t, 2, stats.PendingSamples)
	require.Equal(t, diagnosticRingPendingLimit, stats.PendingBatches)
	require.NotNil(t, stats.Loss)
	require.EqualValues(t, 2, stats.Loss.Count)
	require.EqualValues(t, 1, stats.Loss.RingSeqMin)
	require.EqualValues(t, 2, stats.Loss.RingSeqMax)

	batches := recorder.takeRecentHistoryBatchesLocked()
	require.Len(t, batches, diagnosticRingPendingLimit)
	require.Empty(t, recorder.pendingRecentHistory)
	require.Equal(t, diagnosticRingPendingLimit, cap(recorder.pendingRecentHistory),
		"taking a batch must leave a fixed-capacity queue for producers")
	stats = recorder.diagnosticRingStatsDocument()
	require.Zero(t, stats.PendingSamples)
	require.EqualValues(t, 2, stats.UnwrittenSamples, "taken in-flight samples remain unwritten")
}

// The existing flush path writes this additive stream and requeues a failed batch without
// growing beyond the fixed queue. A retry writes it exactly once; a failed rollback discards it
// with explicit loss accounting rather than silently losing it.
func TestDiagnosticRingFlushRetryAndRollbackFailure(t *testing.T) {
	recorder := NewRecorder(Options{BasePath: t.TempDir()})
	recorder.recentRing.add(recentTestSample(1))
	require.True(t, recorder.captureRecentHistoryLocked(time.UnixMilli(1000), "flush-retry"))
	now := time.Now()

	// The draft directory does not exist yet: the append fails and the rollback removes nothing,
	// so the whole snapshot is re-inserted into the pending queue.
	require.Error(t, recorder.flush(now))
	require.False(t, recorder.storageBroken)
	require.Len(t, recorder.pendingRecentHistory, 1)
	require.EqualValues(t, 0, recorder.recentRing.written)
	require.Zero(t, recorder.recentRing.dropped.Count)

	require.NoError(t, os.MkdirAll(recorder.draftPath, 0o777))
	require.NoError(t, recorder.flush(now))
	path := filepath.Join(recorder.draftPath, diagnosticRingFileName)
	batches := readJSONLines[recentDiagnosticsBatch](t, path)
	require.Len(t, batches, 1)
	require.Equal(t, "flush-retry", batches[0].Trigger)
	require.Len(t, batches[0].Samples, 1)
	require.Equal(t, diagnosticRingVersion, batches[0].Version)
	require.Empty(t, recorder.pendingRecentHistory)
	stats := recorder.diagnosticRingStatsDocument()
	require.EqualValues(t, 1, stats.SamplesRecorded)
	require.EqualValues(t, 1, stats.SamplesWritten)
	require.Zero(t, stats.UnwrittenSamples)
	require.Nil(t, stats.Loss)

	// A path that is a directory makes the append fail; rollback cannot truncate a directory, so
	// this batch is discarded. It must be counted and make the recording incomplete, not vanish.
	recorder2 := NewRecorder(Options{BasePath: t.TempDir()})
	require.NoError(t, os.MkdirAll(filepath.Join(recorder2.draftPath, diagnosticRingFileName), 0o777))
	recorder2.recentRing.add(recentTestSample(2))
	require.True(t, recorder2.captureRecentHistoryLocked(time.UnixMilli(2000), "flush-dropped"))
	require.Error(t, recorder2.flush(now))
	require.True(t, recorder2.storageBroken)
	require.Empty(t, recorder2.pendingRecentHistory)
	stats = recorder2.diagnosticRingStatsDocument()
	require.EqualValues(t, 1, stats.SamplesDropped)
	require.EqualValues(t, 1, stats.SamplesQueueDropped)
	require.Zero(t, stats.SamplesOverwritten)
	require.EqualValues(t, 1, stats.SamplesRecorded)
	require.Zero(t, stats.SamplesWritten)
	require.Zero(t, stats.UnwrittenSamples)
	require.NotNil(t, stats.Loss)
	require.EqualValues(t, 1, stats.Loss.Count)
}

// Overflow of the ordinary ring cannot reject, evict or renumber a key event. The checkpoint is
// in events.jsonl's in-memory source and its snapshot contains exactly the retained suffix; the
// pre-existing timeline/event loss counter is untouched because this is a separate stream.
func TestDiagnosticRingOverflowNeverDropsKeyEvents(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	for index := 1; index <= 100; index++ {
		recorder.recentRing.add(recentTestSample(index))
	}
	require.True(t, recorder.RecordMemoryCheckpoint(MemoryCheckpoint{
		Name: "after-ring-overflow", Source: "test", Generation: "generation", Urgent: true,
	}))
	checkpoints := eventsOfType(recorder, eventTypeMemoryCheckpoint)
	require.Len(t, checkpoints, 1, "a ring overflow must never drop a key event")
	require.Equal(t, "after-ring-overflow", checkpoints[0].Diagnostic.Checkpoint)
	require.True(t, recorder.quickFlushRequested.Load())
	require.Len(t, recorder.pendingRecentHistory, 1)
	require.Len(t, recorder.pendingRecentHistory[0].Samples, diagnosticRingCapacity)
	require.EqualValues(t, 37, recorder.pendingRecentHistory[0].Samples[0].RingSeq)
	require.EqualValues(t, 100, recorder.pendingRecentHistory[0].Samples[len(recorder.pendingRecentHistory[0].Samples)-1].RingSeq)

	stats := recorder.diagnosticRingStatsDocument()
	require.EqualValues(t, 36, stats.SamplesDropped)
	require.EqualValues(t, 36, stats.SamplesOverwritten)
	require.Zero(t, stats.SamplesQueueDropped)
	require.EqualValues(t, 64, stats.SamplesCaptured)
	require.Zero(t, recorder.samplingStatsDocument().RecordsDropped,
		"ring loss must not be mixed into the timeline/event orphan counter")
}

// End-to-end: the ring is filled by the real sample path, an urgent checkpoint flushes its
// pre-event snapshot without waiting for the hour-long regular flush interval, and the report
// replays every written basic sample against its full timeline row. Close adds its own final
// snapshot; the metadata describes the fixed budget and exact accounting.
func TestDiagnosticRingFlushesBeforeEventAndReplaysWithTimeline(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   5 * time.Millisecond,
		FlushInterval:    time.Hour,
		FallbackInterval: 5 * time.Millisecond,
		BurstInterval:    5 * time.Millisecond,
		BurstDuration:    time.Second,
		BurstCooldown:    time.Second,
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })

	// The start checkpoint has its own existing flush. Wait for it, then for the real sample
	// path to fill several compact ring slots.
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(filepath.Join(recorder.draftPath, eventsFileName))
		return err == nil && len(raw) > 0
	}, 5*time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return recorder.recentRing.recorded >= 4
	}, 5*time.Second, 2*time.Millisecond)

	require.True(t, recorder.RecordMemoryCheckpoint(MemoryCheckpoint{
		Name: "ring-anomaly", Source: "test", Generation: "generation", Urgent: true,
	}))
	historyDraftPath := filepath.Join(recorder.draftPath, diagnosticRingFileName)
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(historyDraftPath)
		return err == nil && bytes.Contains(raw, []byte(`"trigger":"memory-checkpoint"`))
	}, 5*time.Second, 5*time.Millisecond,
		"the existing urgent worker wake must write the recent snapshot before the regular hour interval")
	require.NoError(t, recorder.Close())

	archiveEntries, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archiveEntries, 1)
	archivePath := filepath.Join(basePath, ReportsDirectoryName, archiveEntries[0].Name())
	_, err = os.Stat(filepath.Join(archivePath, completionMarkerFileName))
	require.NoError(t, err)

	batches := readJSONLines[recentDiagnosticsBatch](t, filepath.Join(archivePath, diagnosticRingFileName))
	require.NotEmpty(t, batches)
	written := 0
	byRingSeq := make(map[uint64]recentBasicSample)
	var markedCheckpointBatch *recentDiagnosticsBatch
	for index := range batches {
		batch := &batches[index]
		require.Equal(t, diagnosticRingVersion, batch.Version)
		require.Equal(t, recorder.reportID, batch.ReportID)
		require.Equal(t, recorder.processEpochID, batch.ProcessEpoch)
		require.NotEmpty(t, batch.Trigger)
		require.NotEmpty(t, batch.Samples)
		require.LessOrEqual(t, len(batch.Samples), diagnosticRingCapacity)
		require.Equal(t, batch.WindowEndMonoMS-batch.WindowStartMonoMS, batch.WindowSpanMS)
		require.Equal(t, batch.Samples[0].MonoMS, batch.WindowStartMonoMS)
		require.Equal(t, batch.Samples[len(batch.Samples)-1].MonoMS, batch.WindowEndMonoMS)
		require.LessOrEqual(t, batch.WindowEndMonoMS, batch.CapturedMonoMS)
		for sampleIndex, sample := range batch.Samples {
			if sampleIndex > 0 {
				require.Greater(t, sample.RingSeq, batch.Samples[sampleIndex-1].RingSeq,
					"samples in one snapshot must be in real chronological order")
				require.GreaterOrEqual(t, sample.MonoMS, batch.Samples[sampleIndex-1].MonoMS)
			}
			_, duplicate := byRingSeq[sample.RingSeq]
			require.False(t, duplicate, "a ring sample must not be copied into two snapshots")
			byRingSeq[sample.RingSeq] = sample
			written++
		}
		if batch.Trigger == "memory-checkpoint" {
			markedCheckpointBatch = batch
		}
	}
	require.NotNil(t, markedCheckpointBatch, "the urgent checkpoint snapshot must be in the archive")

	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	var checkpoint *eventRecord
	for index := range events {
		event := &events[index]
		if event.Type == eventTypeMemoryCheckpoint && event.Diagnostic != nil &&
			event.Diagnostic.Checkpoint == "ring-anomaly" {
			checkpoint = event
			break
		}
	}
	require.NotNil(t, checkpoint)
	require.Equal(t, checkpoint.MonoMS, markedCheckpointBatch.CapturedMonoMS)
	require.LessOrEqual(t, markedCheckpointBatch.WindowEndMonoMS, checkpoint.MonoMS,
		"the anomaly snapshot must contain readings from before its key event")

	rawMetadata, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	var document struct {
		SamplingPlan  samplingPlan  `json:"samplingPlan"`
		SamplingStats samplingStats `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(rawMetadata, &document))
	plan := document.SamplingPlan.DiagnosticRing
	require.Equal(t, diagnosticRingVersion, plan.Version)
	require.Equal(t, diagnosticRingFileName, plan.File)
	require.Equal(t, diagnosticRingCapacity, plan.Capacity)
	require.Equal(t, diagnosticRingSlotBudget, plan.SlotBytes)
	require.Equal(t, diagnosticRingPendingLimit, plan.PendingBatches)
	require.Equal(t, diagnosticRingPayloadBudgetBytes, plan.PayloadBudgetBytes)
	require.Equal(t, diagnosticRingMemoryBudgetBytes, plan.MemoryBudgetBytes)
	require.Equal(t, "last-60s-window-within-fixed-64-slot-ring", plan.Retention)
	require.Equal(t, int64(diagnosticRingRetentionMS), plan.RetentionWindowMS)
	stats := document.SamplingStats.DiagnosticRing
	require.NotNil(t, stats)
	require.Greater(t, stats.SamplesRecorded, uint64(0))
	require.EqualValues(t, written, stats.SamplesWritten)
	require.EqualValues(t, stats.SamplesWritten, stats.SamplesCaptured-stats.SamplesQueueDropped)
	require.EqualValues(t, stats.SamplesWritten+stats.SamplesDropped, stats.SamplesRecorded)
	require.EqualValues(t, stats.SamplesDropped,
		stats.SamplesOverwritten+stats.SamplesQueueDropped)
	require.Zero(t, stats.UnwrittenSamples, "Close must leave no ring sample unpersisted or unaccounted")
	require.Zero(t, document.SamplingStats.RecordsDropped,
		"this run dropped no full timeline rows or events")

	rows := readJSONLines[timelineRow](t, filepath.Join(archivePath, timelineFileName))
	rowsBySample := make(map[uint64]timelineRow, len(rows))
	for _, row := range rows {
		require.NotNil(t, row.MemoryDiagnostics)
		rowsBySample[row.MemoryDiagnostics.SampleSeq] = row
	}
	for _, sample := range byRingSeq {
		row, found := rowsBySample[sample.SampleSeq]
		require.True(t, found, "every compact sample must join its full timeline row by sampleSeq")
		require.Equal(t, row.MonoMS, sample.MonoMS)
		require.Equal(t, row.MemoryBytes, sample.FootprintBytes)
		require.Equal(t, row.GoMemoryBytes, sample.GoTotalBytes)
		require.Equal(t, row.GoHeapLiveBytes, sample.GoHeapLiveBytes)
		require.Equal(t, row.Goroutines, sample.Goroutines)
		require.Equal(t, row.GCCycles, sample.GCCycles)
		require.Equal(t, row.CPUGCMS, sample.GCMS)
	}
}

// Concurrent producers, snapshots, worker samples and flushes exercise the same ring under the
// real recorder lock. Every accepted key diagnostic must survive; every captured ring sample is
// either on disk exactly once or counted in the additive loss account.
func TestDiagnosticRingConcurrentProducersAndWriter(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   2 * time.Millisecond,
		FlushInterval:    7 * time.Millisecond,
		FallbackInterval: 20 * time.Millisecond,
		BurstInterval:    2 * time.Millisecond,
	})
	require.NoError(t, recorder.Start())
	var accepted atomic.Int64
	var producers sync.WaitGroup
	for producer := 0; producer < 6; producer++ {
		producers.Add(1)
		go func(producer int) {
			defer producers.Done()
			for index := 0; index < 30; index++ {
				if recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{
					Kind: "ring-concurrent", Source: "test", Generation: "generation",
					Urgent: index%7 == 0,
				}) {
					accepted.Add(1)
				}
				if index%3 == 0 {
					recorder.RecordScreenState(index%2 == 0)
				}
				time.Sleep(time.Millisecond)
			}
		}(producer)
	}
	producers.Wait()
	require.NoError(t, recorder.Close())
	require.EqualValues(t, 180, accepted.Load())

	entries, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	archivePath := filepath.Join(basePath, ReportsDirectoryName, entries[0].Name())
	batches := readJSONLines[recentDiagnosticsBatch](t, filepath.Join(archivePath, diagnosticRingFileName))
	require.NotEmpty(t, batches)
	seen := make(map[uint64]struct{})
	var previousRingSeq uint64
	written := 0
	for _, batch := range batches {
		for _, sample := range batch.Samples {
			require.NotContains(t, seen, sample.RingSeq, "concurrent capture must not duplicate a ring sequence")
			seen[sample.RingSeq] = struct{}{}
			require.Greater(t, sample.RingSeq, previousRingSeq,
				"successful snapshots must be archived in ring order")
			previousRingSeq = sample.RingSeq
			written++
		}
	}
	var document struct {
		SamplingStats samplingStats `json:"samplingStats"`
	}
	rawMetadata, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawMetadata, &document))
	stats := document.SamplingStats.DiagnosticRing
	require.NotNil(t, stats)
	require.EqualValues(t, written, stats.SamplesWritten)
	require.EqualValues(t, stats.SamplesWritten+stats.SamplesDropped, stats.SamplesRecorded)
	require.EqualValues(t, stats.SamplesDropped,
		stats.SamplesOverwritten+stats.SamplesQueueDropped)
	require.EqualValues(t, stats.SamplesWritten,
		stats.SamplesCaptured-stats.SamplesQueueDropped)
	require.Zero(t, stats.UnwrittenSamples)
	if stats.SamplesDropped > 0 {
		require.NotNil(t, stats.Loss)
		require.Equal(t, stats.SamplesDropped, stats.Loss.Count)
	}
	var archivedDiagnostics int
	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	for _, event := range events {
		if event.Type == eventTypeMemoryDiagnostic && event.Diagnostic != nil &&
			event.Diagnostic.Kind == "ring-concurrent" {
			archivedDiagnostics++
		}
	}
	require.Equal(t, int(accepted.Load()), archivedDiagnostics,
		"ring snapshots and ordinary data must never cause an accepted key diagnostic to be lost")
}
