package powerreport

import (
	"bytes"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRecordPollObservationFillsDefaultCadenceRecentHistory(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	base := recorder.baseTime
	const observationCount = 8

	for index := 0; index < observationCount; index++ {
		observedAt := base.Add(time.Duration(index*8) * time.Second)
		require.True(t, recorder.RecordPollObservation(
			uint64(100+index), observedAt, uint64(40+index)<<20, true,
			uint64(70+index), int64(index+2), true))
	}

	recorder.access.Lock()
	require.EqualValues(t, observationCount, recorder.recentRing.recorded)
	require.Len(t, recorder.rows, 0, "poll observations must not create a full timeline sample")
	require.Zero(t, recorder.periodicSamples)
	require.Zero(t, recorder.sampleSeq.Load(), "poll observations must not consume report sampleSeq")
	require.Nil(t, recorder.profileFile)
	require.Nil(t, recorder.auxiliaryLatest)
	require.True(t, recorder.auxiliaryLastAttemptAt.IsZero())
	require.Empty(t, recorder.pendingRecentHistory)
	require.Zero(t, recorder.workerNotifyWakes.Load())
	require.Zero(t, recorder.workerTimerWakes.Load())
	recorder.access.Unlock()

	capturedAt := base.Add(60 * time.Second)
	require.True(t, recorder.captureRecentHistoryLocked(capturedAt, "first-crisis"))
	require.Len(t, recorder.pendingRecentHistory, 1)
	batch := recorder.pendingRecentHistory[0]
	require.Equal(t, "first-crisis", batch.Trigger)
	require.Equal(t, diagnosticRingVersion, batch.Version)
	require.Equal(t, recorder.reportID, batch.ReportID)
	require.Equal(t, recorder.processEpochID, batch.ProcessEpoch)
	require.Equal(t, int64(60_000), batch.CapturedMonoMS)
	require.Equal(t, capturedAt.UnixMilli(), batch.CapturedEpochMS)
	require.Len(t, batch.Samples, observationCount, "the snapshot must include poll-only prehistory")
	require.Equal(t, int64(0), batch.WindowStartMonoMS)
	require.Equal(t, int64(56_000), batch.WindowEndMonoMS)
	require.Equal(t, int64(56_000), batch.WindowSpanMS)

	for index, sample := range batch.Samples {
		observedAt := base.Add(time.Duration(index*8) * time.Second)
		require.Equal(t, recentBasicSample{
			MonoMS:            int64(index) * 8_000,
			EpochMS:           observedAt.UnixMilli(),
			RingSeq:           uint64(index + 1),
			ObservationSeq:    uint64(100 + index),
			FootprintBytes:    uint64(40+index) << 20,
			Goroutines:        uint64(70 + index),
			ConnectionsActive: int64(index + 2),
			Availability: recentSampleFootprintValid | recentSampleGoroutinesValid |
				recentSampleConnectionsValid,
		}, sample)
	}

	stats := recorder.diagnosticRingStatsDocument()
	require.EqualValues(t, observationCount, stats.SamplesRecorded)
	require.EqualValues(t, observationCount, stats.SamplesCaptured)
	require.Zero(t, stats.SamplesWritten)
	require.Zero(t, stats.SamplesDropped)
	require.EqualValues(t, observationCount, stats.UnwrittenSamples)
	require.EqualValues(t, observationCount, stats.PendingSamples)
	require.Equal(t, 1, stats.PendingBatches)
	require.Equal(t, observationCount, stats.RetainedSamples)
	require.Nil(t, stats.Loss)
}

func TestRecordPollObservationAvailabilityAndLifecycle(t *testing.T) {
	recorder := NewRecorder(Options{})
	base := recorder.baseTime
	observedAt := base.Add(1500 * time.Millisecond)

	require.False(t, recorder.RecordPollObservation(1, observedAt, 1<<20, true, 20, 3, true),
		"a recorder that has not started must reject the observation")
	require.Zero(t, recorder.recentRing.count)
	recorder.started = true
	require.False(t, recorder.RecordPollObservation(2, time.Time{}, 1<<20, true, 20, 3, true),
		"a zero observedAt must not create a sample")
	require.Zero(t, recorder.recentRing.count)

	require.True(t, recorder.RecordPollObservation(11, observedAt, 0, false, 20, -3, false))
	require.True(t, recorder.RecordPollObservation(12, base.Add(8*time.Second), 96<<20, true, 21, 0, true))
	require.True(t, recorder.RecordPollObservation(13, base.Add(9*time.Second), 17, false, 22, -4, false))

	require.Equal(t, recentBasicSample{
		MonoMS: 1500, EpochMS: observedAt.UnixMilli(), RingSeq: 1, ObservationSeq: 11,
		Goroutines: 20, Availability: recentSampleGoroutinesValid,
	}, recorder.recentRing.at(0), "invalid footprint and connections must leave zero values and no valid bits")
	require.Equal(t, recentBasicSample{
		MonoMS: 8_000, EpochMS: base.Add(8 * time.Second).UnixMilli(), RingSeq: 2, ObservationSeq: 12,
		FootprintBytes: 96 << 20, Goroutines: 21, ConnectionsActive: 0,
		Availability: recentSampleFootprintValid | recentSampleGoroutinesValid |
			recentSampleConnectionsValid,
	}, recorder.recentRing.at(1), "a tracked zero connection count is measured, not unavailable")
	require.Equal(t, recentBasicSample{
		MonoMS: 9_000, EpochMS: base.Add(9 * time.Second).UnixMilli(), RingSeq: 3, ObservationSeq: 13,
		Goroutines: 22, Availability: recentSampleGoroutinesValid,
	}, recorder.recentRing.at(2), "unavailable nonzero caller values must not be claimed")
	require.EqualValues(t, 3, recorder.recentRing.recorded)

	recorder.closed = true
	require.False(t, recorder.RecordPollObservation(14, base.Add(10*time.Second), 1<<20, true, 23, 5, true),
		"a closing/closing recorder must reject the observation")
	require.EqualValues(t, 3, recorder.recentRing.recorded)
	recorder.closed = false
	recorder.started = false
	require.False(t, recorder.RecordPollObservation(15, base.Add(11*time.Second), 1<<20, true, 24, 5, true))
	require.EqualValues(t, 3, recorder.recentRing.recorded)
}

func TestRecordPollObservationIsAllocationFreeAndDoesNotWakeWorker(t *testing.T) {
	t.Run("allocation free", func(t *testing.T) {
		recorder := NewRecorder(Options{})
		recorder.started = true
		observedAt := recorder.baseTime.Add(8 * time.Second)
		var sequence uint64
		allocs := testing.AllocsPerRun(1000, func() {
			sequence++
			recorder.RecordPollObservation(sequence, observedAt, 48<<20, true, 77, 3, true)
		})
		require.Zero(t, allocs, "feeding one poll observation must not allocate")
		recorder.access.Lock()
		recorded := recorder.recentRing.recorded
		count := recorder.recentRing.count
		recorder.access.Unlock()
		require.EqualValues(t, 1001, recorded, "one warm-up call plus 1000 measured calls")
		require.Equal(t, diagnosticRingCapacity, count)
	})

	t.Run("existing worker stays asleep", func(t *testing.T) {
		recorder := NewRecorder(Options{
			BasePath:         t.TempDir(),
			GateInterval:     time.Hour,
			SampleInterval:   time.Hour,
			FlushInterval:    time.Hour,
			FallbackInterval: time.Hour,
		})
		require.NoError(t, recorder.Start())
		t.Cleanup(func() { _ = recorder.Close() })
		require.Eventually(t, func() bool {
			return recorder.workerNotifyWakes.Load()+recorder.workerTimerWakes.Load() >= 1
		}, 2*time.Second, time.Millisecond)
		time.Sleep(30 * time.Millisecond)

		recorder.access.Lock()
		notifyBefore := recorder.workerNotifyWakes.Load()
		timerBefore := recorder.workerTimerWakes.Load()
		rowsBefore := len(recorder.rows)
		samplesBefore := recorder.recentRing.recorded
		periodicBefore := recorder.periodicSamples
		auxiliaryBefore := recorder.auxiliaryLastAttemptAt
		recorder.access.Unlock()
		for index := 0; index < 16; index++ {
			require.True(t, recorder.RecordPollObservation(
				uint64(index+1), time.Now(), 48<<20, true, 77, int64(index), true))
		}
		time.Sleep(30 * time.Millisecond)

		recorder.access.Lock()
		defer recorder.access.Unlock()
		require.Equal(t, notifyBefore, recorder.workerNotifyWakes.Load(),
			"feeding poll observations must not notify the existing worker")
		require.Equal(t, timerBefore, recorder.workerTimerWakes.Load(),
			"feeding poll observations must not add or fire a timer wake")
		require.Equal(t, rowsBefore, len(recorder.rows), "feeding must not take a full sample")
		require.Equal(t, periodicBefore, recorder.periodicSamples)
		require.Equal(t, samplesBefore+16, recorder.recentRing.recorded)
		require.True(t, recorder.auxiliaryLastAttemptAt.Equal(auxiliaryBefore),
			"feeding must not request or capture an auxiliary snapshot")
		require.Nil(t, recorder.profileFile, "feeding must not start a CPU profile")
		require.Empty(t, recorder.pendingRecentHistory, "feeding must not queue a snapshot")
	})
}

func TestDiagnosticRingMixedDomainLossIsDomainAware(t *testing.T) {
	t.Run("mixed overflow keeps independent sequence gaps", func(t *testing.T) {
		var ring recentSampleRing
		for index := 1; index <= diagnosticRingCapacity; index++ {
			sample := recentBasicSample{
				MonoMS: int64(index) * 1000, EpochMS: int64(index) * 1000,
			}
			switch {
			case index == 1:
				sample.SampleSeq = 100
			case index == 2:
				sample.SampleSeq = 102
			case index <= 12:
				sample.ObservationSeq = uint64(10 + (index-2)*2) // 12,14,...,30
			default:
				sample.SampleSeq = uint64(1000 + index)
			}
			ring.add(sample)
		}
		require.Equal(t, diagnosticRingCapacity, ring.count)
		require.Zero(t, ring.dropped.Count)
		for index := 1; index <= 12; index++ {
			ring.add(recentBasicSample{
				MonoMS: int64(100+index) * 1000, EpochMS: int64(100+index) * 1000,
				SampleSeq: uint64(2000 + index),
			})
		}
		require.EqualValues(t, 12, ring.overwritten)
		require.Equal(t, diagnosticRingLoss{
			Count: 12, MonoMSMin: 1000, MonoMSMax: 12_000,
			SampleSeqMin: 100, SampleSeqMax: 102, SampleSeqGap: 1,
			RingSeqMin: 1, RingSeqMax: 12,
			ObservationSeqMin: 12, ObservationSeqMax: 30, ObservationSeqGap: 9,
			ObservationCount: 10,
		}, ring.dropped, "mixed losses must not merge report and observation sequence domains")
		require.EqualValues(t, 13, ring.at(0).RingSeq)
		require.EqualValues(t, 76, ring.at(diagnosticRingCapacity-1).RingSeq)
	})

	t.Run("observation-only loss has zero sample bounds", func(t *testing.T) {
		var ring recentSampleRing
		for index := 1; index <= diagnosticRingCapacity+2; index++ {
			ring.add(recentBasicSample{
				MonoMS: int64(index) * 1000, EpochMS: int64(index) * 1000,
				ObservationSeq: uint64(index * 3),
			})
		}
		require.Equal(t, diagnosticRingLoss{
			Count: 2, MonoMSMin: 1000, MonoMSMax: 2000,
			RingSeqMin: 1, RingSeqMax: 2,
			ObservationSeqMin: 3, ObservationSeqMax: 6, ObservationSeqGap: 2,
			ObservationCount: 2,
		}, ring.dropped)
		require.Zero(t, ring.dropped.SampleSeqGap)
		require.Zero(t, ring.dropped.SampleSeqMin)
		require.Zero(t, ring.dropped.SampleSeqMax)
	})
}

func TestRecordPollObservationWarningReclaimFlushesPrehistory(t *testing.T) {
	basePath := t.TempDir()
	var auxiliaryCalls atomic.Int64
	recorder := NewRecorder(Options{
		BasePath:           basePath,
		MemoryPressurePush: true,
		MemoryPressure: func() MemoryPressure {
			return MemoryPressureWarning
		},
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			auxiliaryCalls.Add(1)
			return AuxiliaryMemorySnapshot{Provider: "review", ObservedAt: time.Now()}
		},
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return recorder.auxiliaryLatest != nil &&
			recorder.workerNotifyWakes.Load()+recorder.workerTimerWakes.Load() >= 1
	}, 2*time.Second, time.Millisecond)
	time.Sleep(30 * time.Millisecond)

	// No 60-second manual sample has happened yet. Shift only the recorder's time base so the
	// synthetic 8-second poll cadence below has the same 60-second lookback as production without
	// sleeping for 32 seconds. Keep the sample timer from becoming due at the new base.
	recorder.access.Lock()
	require.Zero(t, recorder.recentRing.recorded, "the default 60-second sample path has not run yet")
	require.Empty(t, recorder.rows)
	now := time.Now()
	recorder.baseTime = now.Add(-60 * time.Second)
	recorder.lastSampleAt.Store(int64(now.Sub(recorder.baseTime)))
	base := recorder.baseTime
	notifyBefore := recorder.workerNotifyWakes.Load()
	timerBefore := recorder.workerTimerWakes.Load()
	auxiliaryBefore := recorder.auxiliaryLastAttemptAt
	recorder.access.Unlock()

	for index := 0; index < 8; index++ {
		observedAt := base.Add(time.Duration(4+8*index) * time.Second)
		require.True(t, recorder.RecordPollObservation(
			uint64(index+1), observedAt, uint64(30+index)<<20, true,
			uint64(70+index), int64(index+1), true))
	}

	recorder.access.Lock()
	require.Empty(t, recorder.rows)
	require.Zero(t, recorder.periodicSamples)
	require.True(t, recorder.auxiliaryLastAttemptAt.Equal(auxiliaryBefore))
	require.Nil(t, recorder.profileFile)
	require.Empty(t, recorder.pendingRecentHistory)
	require.Equal(t, notifyBefore, recorder.workerNotifyWakes.Load())
	require.Equal(t, timerBefore, recorder.workerTimerWakes.Load())
	require.EqualValues(t, 8, recorder.recentRing.recorded)
	recorder.access.Unlock()

	ringPath := filepath.Join(recorder.draftPath, diagnosticRingFileName)
	_, err := os.Stat(ringPath)
	require.True(t, os.IsNotExist(err), "no recent-history file exists before the first reclaim/sample flush: %v", err)
	recorder.RecordReclaimWithIdentity("crisis", "network-reset", time.Now(), 45<<20, 41<<20, 4<<20,
		false, time.Time{}, "", "review-action", "review")
	require.Eventually(t, func() bool {
		raw, readErr := os.ReadFile(ringPath)
		return readErr == nil && bytes.Contains(raw, []byte(`"observationSeq":1`))
	}, 2*time.Second, 5*time.Millisecond,
		"the first reclaim's existing worker wake must flush poll-only prehistory")

	batches := readJSONLines[recentDiagnosticsBatch](t, ringPath)
	require.NotEmpty(t, batches)
	var pollBatch *recentDiagnosticsBatch
	for index := range batches {
		if len(batches[index].Samples) == 8 && batches[index].Samples[0].ObservationSeq == 1 {
			pollBatch = &batches[index]
			break
		}
	}
	require.NotNil(t, pollBatch, "first reclaim must have captured the eight poll observations")
	require.Len(t, pollBatch.Samples, 8)
	for index, sample := range pollBatch.Samples {
		require.Equal(t, recentBasicSample{
			MonoMS:            int64((4 + 8*index) * 1000),
			EpochMS:           base.Add(time.Duration(4+8*index) * time.Second).UnixMilli(),
			RingSeq:           uint64(index + 1),
			ObservationSeq:    uint64(index + 1),
			FootprintBytes:    uint64(30+index) << 20,
			Goroutines:        uint64(70 + index),
			ConnectionsActive: int64(index + 1),
			Availability: recentSampleFootprintValid | recentSampleGoroutinesValid |
				recentSampleConnectionsValid,
		}, sample)
	}
	require.Equal(t, int64(4_000), pollBatch.WindowStartMonoMS)
	require.Equal(t, int64(60_000), pollBatch.WindowEndMonoMS)
	require.Equal(t, int64(56_000), pollBatch.WindowSpanMS)
	require.LessOrEqual(t, pollBatch.WindowEndMonoMS, pollBatch.CapturedMonoMS)
	require.Greater(t, auxiliaryCalls.Load(), int64(0))

	require.NoError(t, recorder.Close())
	require.False(t, recorder.RecordPollObservation(99, time.Now(), 1<<20, true, 1, 1, true),
		"a closed recorder must reject poll observations")
}
