package powerreport

import "time"

// Recent basic-metric ring.
//
// A power report normally samples once a minute. When a memory anomaly or a key action happens,
// the surrounding worker flush can therefore be missing the seconds immediately before it. This
// ring keeps the last diagnosticRingCapacity basic readings taken by the existing sampling path
// as a fixed array of scalars: no maps, strings or per-sample heap objects.
//
// # Retention and budget
//
// The 64 slots are a hard worst-case bound for a 1 Hz burst (60s needs ~61 samples). A snapshot
// only emits samples inside the fixed 60-second lookback window ending at its capture time; the
// ring itself never grows and evicts oldest slots on write. There is no timer of its own. At
// steady 8s polling that window holds the last ~8 points, while at burst it can hold up to 61.
// windowSpanMS on each snapshot is the actual emitted span.
//
// All resident sample storage is bounded by diagnosticRingMemoryBudgetBytes. The ring itself is
// inline in Recorder (diagnosticRingCapacity slots). A snapshot copies at most one ring of
// samples into the pending queue; up to diagnosticRingPendingLimit snapshots can wait there
// while one already-taken flush batch is being written outside the recorder lock. The budget
// below covers those ring, queued and in-flight sample arrays plus fixed headers/counters with
// headroom. Slice capacities never grow above the limits below: queue overflow evicts and
// accounts an old snapshot, and a failed flush re-inserts only into this same fixed-size queue.
//
// # Loss and key events
//
// The ring holds ordinary basic samples only. Key events go through appendEventLocked exactly as
// before, and an urgent/key event only makes a snapshot copy of the ring; ring eviction can
// therefore never displace or drop an event. Overwriting a sample that has not been captured in
// any snapshot increments the additive loss account (count, monotonic time bounds, report sample
// sequence bounds, ring-local sequence bounds and the arithmetic sequence gap inside those
// bounds). It does not increment samplingStats.recordsDropped, which remains the timeline/event
// stream's own loss account. A snapshot evicted from the bounded pending queue or discarded by a
// failed rollback is accounted in the same ring loss account.

const (
	diagnosticRingVersion      = 1
	diagnosticRingFileName     = "diagnostics-recent.jsonl"
	diagnosticRingCapacity     = 64
	diagnosticRingSlotBudget   = 128
	diagnosticRingPendingLimit = 2
	diagnosticRingRetentionMS  = 60_000

	// One live ring, one queued set and one already-detached/in-flight set. Each set has
	// diagnosticRingPendingLimit snapshots of at most diagnosticRingCapacity slots.
	diagnosticRingPayloadBudgetBytes = diagnosticRingCapacity * diagnosticRingSlotBudget *
		(1 + 2*diagnosticRingPendingLimit)
	diagnosticRingMemoryBudgetBytes = 48 << 10

	// Availability bits tell a reader which zero-valued basic numbers were actually measured.
	// A zero without its bit is absent, never a measured zero.
	recentSampleFootprintValid uint32 = 1 << iota
	recentSampleGoTotalValid
	recentSampleGoStackValid
	recentSampleGoLiveValid
	recentSampleConnectionsValid
	recentSampleConnectionsClosedValid
	recentSampleCPUTimeValid
	recentSampleGoroutinesValid
	recentSampleGCCyclesValid
	recentSampleGCMSTimeValid
)

// recentBasicSample is deliberately an all-scalar 128-byte value. It is copied by value into the
// preallocated ring and into a snapshot; no per-sample map, string, pointer or heap object exists.
//
// RingSeq is local to this recorder's ring and increases by exactly one for every recorded basic
// sample (unlike SampleSeq, which is shared with checkpoints/observations and therefore has
// gaps). MonoMS/EpochMS are the sample's existing monotonic report time and wall-clock time.
// Availability is a bitmask of recentSample*Valid flags.
type recentBasicSample struct {
	MonoMS            int64  `json:"monoMS"`
	EpochMS           int64  `json:"epochMS"`
	SampleSeq         uint64 `json:"sampleSeq"`
	RingSeq           uint64 `json:"ringSeq"`
	FootprintBytes    uint64 `json:"footprintBytes,omitempty"`
	GoTotalBytes      uint64 `json:"goTotalBytes,omitempty"`
	GoHeapLiveBytes   uint64 `json:"goHeapLiveBytes,omitempty"`
	GoStacksBytes     uint64 `json:"goStacksBytes,omitempty"`
	Goroutines        uint64 `json:"goroutines,omitempty"`
	ConnectionsActive int64  `json:"connectionsActive,omitempty"`
	ConnectionsClosed uint64 `json:"connectionsClosed,omitempty"`
	GCCycles          uint64 `json:"gcCycles,omitempty"`
	GCMS              int64  `json:"gcMS,omitempty"`
	CPUUserMS         int64  `json:"cpuUserMS,omitempty"`
	CPUSystemMS       int64  `json:"cpuSystemMS,omitempty"`
	Availability      uint32 `json:"availability,omitempty"`
	_                 uint32
}

// recentSampleRing is one inline fixed array plus bounded counters. dropped includes both ring
// overwrite losses and pending-queue/rollback losses; written counts samples whose batch append
// returned successfully. Invariant once all pending snapshots have been written or dropped:
// recorded == written + dropped.Count.
type recentSampleRing struct {
	samples        [diagnosticRingCapacity]recentBasicSample
	next           int
	count          int
	nextRingSeq    uint64
	emittedThrough uint64
	recorded       uint64
	captured       uint64
	written        uint64
	overwritten    uint64
	queueDropped   uint64
	dropped        diagnosticRingLoss
}

// diagnosticRingLoss is the additive detail for samples that never reached a snapshot. Bounds
// are inclusive over records actually lost. SampleSeq is the report-wide snapshot sequence;
// RingSeq is the contiguous ring-local sequence. SampleSeqGap is arithmetic (max-min+1-count)
// and may include report-wide sequence numbers that were never basic-ring samples (checkpoints,
// observations, etc.); it is not an extra loss count.
type diagnosticRingLoss struct {
	Count        uint64 `json:"count"`
	MonoMSMin    int64  `json:"monoMSMin"`
	MonoMSMax    int64  `json:"monoMSMax"`
	SampleSeqMin uint64 `json:"sampleSeqMin"`
	SampleSeqMax uint64 `json:"sampleSeqMax"`
	RingSeqMin   uint64 `json:"ringSeqMin"`
	RingSeqMax   uint64 `json:"ringSeqMax"`
	SampleSeqGap uint64 `json:"sampleSeqGap,omitempty"`
}

func (l *diagnosticRingLoss) account(sample recentBasicSample) {
	if l.Count == 0 {
		l.MonoMSMin, l.MonoMSMax = sample.MonoMS, sample.MonoMS
		l.SampleSeqMin, l.SampleSeqMax = sample.SampleSeq, sample.SampleSeq
		l.RingSeqMin, l.RingSeqMax = sample.RingSeq, sample.RingSeq
	} else {
		if sample.MonoMS < l.MonoMSMin {
			l.MonoMSMin = sample.MonoMS
		}
		if sample.MonoMS > l.MonoMSMax {
			l.MonoMSMax = sample.MonoMS
		}
		if sample.SampleSeq < l.SampleSeqMin {
			l.SampleSeqMin = sample.SampleSeq
		}
		if sample.SampleSeq > l.SampleSeqMax {
			l.SampleSeqMax = sample.SampleSeq
		}
		if sample.RingSeq < l.RingSeqMin {
			l.RingSeqMin = sample.RingSeq
		}
		if sample.RingSeq > l.RingSeqMax {
			l.RingSeqMax = sample.RingSeq
		}
	}
	l.Count++
	var span uint64
	if l.SampleSeqMax >= l.SampleSeqMin {
		span = l.SampleSeqMax - l.SampleSeqMin + 1
	}
	if span > l.Count {
		l.SampleSeqGap = span - l.Count
	} else {
		l.SampleSeqGap = 0
	}
}

// add records one sample in O(1) without allocating. Caller holds Recorder.access.
func (ring *recentSampleRing) add(sample recentBasicSample) {
	ring.nextRingSeq++
	sample.RingSeq = ring.nextRingSeq
	if ring.count == diagnosticRingCapacity {
		victim := ring.samples[ring.next]
		if victim.RingSeq > ring.emittedThrough {
			ring.overwritten++
			ring.dropped.account(victim)
		}
	} else {
		ring.count++
	}
	ring.samples[ring.next] = sample
	ring.next++
	if ring.next == diagnosticRingCapacity {
		ring.next = 0
	}
	ring.recorded++
}

// at returns the chronological entry (zero is the oldest retained sample). Caller holds access.
func (ring *recentSampleRing) at(chronological int) recentBasicSample {
	oldest := ring.next - ring.count
	if oldest < 0 {
		oldest += diagnosticRingCapacity
	}
	index := oldest + chronological
	if index >= diagnosticRingCapacity {
		index -= diagnosticRingCapacity
	}
	return ring.samples[index]
}

// recentDiagnosticsBatch is one additive JSON-lines snapshot in diagnostics-recent.jsonl. Its
// samples slice is always at most diagnosticRingCapacity long.
type recentDiagnosticsBatch struct {
	Version           int                 `json:"version"`
	ReportID          string              `json:"reportId"`
	ProcessEpoch      string              `json:"processEpoch"`
	Trigger           string              `json:"trigger"`
	CapturedMonoMS    int64               `json:"capturedMonoMS"`
	CapturedEpochMS   int64               `json:"capturedEpochMS"`
	WindowStartMonoMS int64               `json:"windowStartMonoMS"`
	WindowEndMonoMS   int64               `json:"windowEndMonoMS"`
	WindowSpanMS      int64               `json:"windowSpanMS"`
	Samples           []recentBasicSample `json:"samples"`
}

// diagnosticRingPlan and diagnosticRingStats are additive schema documents. They make the
// resident budget and the actual counts/loss bounds self-describing in metadata.json.
type diagnosticRingPlan struct {
	Version            int    `json:"version"`
	File               string `json:"file"`
	Capacity           int    `json:"capacity"`
	SlotBytes          int    `json:"slotBytes"`
	PendingBatches     int    `json:"pendingBatches"`
	PayloadBudgetBytes int    `json:"payloadBudgetBytes"`
	MemoryBudgetBytes  int    `json:"memoryBudgetBytes"`
	Retention          string `json:"retention"`
	RetentionWindowMS  int64  `json:"retentionWindowMs"`
}

type diagnosticRingStats struct {
	SamplesRecorded     uint64              `json:"samplesRecorded"`
	SamplesCaptured     uint64              `json:"samplesCaptured"`
	SamplesWritten      uint64              `json:"samplesWritten"`
	SamplesDropped      uint64              `json:"samplesDropped,omitempty"`
	SamplesOverwritten  uint64              `json:"samplesOverwritten,omitempty"`
	SamplesQueueDropped uint64              `json:"samplesQueueDropped,omitempty"`
	UnwrittenSamples    uint64              `json:"unwrittenSamples,omitempty"`
	RetainedSamples     int                 `json:"retainedSamples"`
	PendingBatches      int                 `json:"pendingBatches,omitempty"`
	PendingSamples      int                 `json:"pendingSamples,omitempty"`
	Loss                *diagnosticRingLoss `json:"loss,omitempty"`
}

func diagnosticRingPlanDocument() diagnosticRingPlan {
	return diagnosticRingPlan{
		Version:            diagnosticRingVersion,
		File:               diagnosticRingFileName,
		Capacity:           diagnosticRingCapacity,
		SlotBytes:          diagnosticRingSlotBudget,
		PendingBatches:     diagnosticRingPendingLimit,
		PayloadBudgetBytes: diagnosticRingPayloadBudgetBytes,
		MemoryBudgetBytes:  diagnosticRingMemoryBudgetBytes,
		Retention:          "last-60s-window-within-fixed-64-slot-ring",
		RetentionWindowMS:  diagnosticRingRetentionMS,
	}
}

// captureRecentHistoryLocked isolates every still-uncaptured retained sample into one bounded
// snapshot. Caller holds Recorder.access. The only allocation is the snapshot's compact sample
// slice (bounded by the ring capacity); no disk or platform work happens here, so a producer
// holding access never waits for the worker's write.
func (r *Recorder) captureRecentHistoryLocked(now time.Time, trigger string) bool {
	ring := &r.recentRing
	if ring.count == 0 {
		return false
	}
	capturedMonoMS := now.Sub(r.baseTime).Milliseconds()
	cutoffMonoMS := capturedMonoMS - diagnosticRingRetentionMS
	newest := ring.at(ring.count - 1)
	previouslyEmitted := ring.emittedThrough
	count := 0
	for index := 0; index < ring.count; index++ {
		sample := ring.at(index)
		if sample.RingSeq > previouslyEmitted && sample.MonoMS >= cutoffMonoMS {
			count++
		}
	}
	// Advancing past aged-out samples is deliberate expiry, not an overflow loss: those points
	// are outside the promised 60-second window. Any not-yet-captured recent ones are below.
	ring.emittedThrough = newest.RingSeq
	if count == 0 {
		return false
	}
	samples := make([]recentBasicSample, 0, count)
	for index := 0; index < ring.count; index++ {
		sample := ring.at(index)
		if sample.RingSeq <= newest.RingSeq && sample.MonoMS >= cutoffMonoMS && sample.RingSeq > previouslyEmitted {
			samples = append(samples, sample)
		}
	}
	last := samples[len(samples)-1]
	batch := recentDiagnosticsBatch{
		Version:           diagnosticRingVersion,
		ReportID:          r.reportID,
		ProcessEpoch:      r.processEpochID,
		Trigger:           trigger,
		CapturedMonoMS:    capturedMonoMS,
		CapturedEpochMS:   now.UnixMilli(),
		WindowStartMonoMS: samples[0].MonoMS,
		WindowEndMonoMS:   last.MonoMS,
		WindowSpanMS:      last.MonoMS - samples[0].MonoMS,
		Samples:           samples,
	}
	ring.captured += uint64(len(samples))
	r.queueRecentHistoryLocked(batch)
	return true
}

// queueRecentHistoryLocked keeps at most diagnosticRingPendingLimit snapshots. A bounded queue
// can lose supplementary history (never its triggering event); the loss is accounted.
func (r *Recorder) queueRecentHistoryLocked(batch recentDiagnosticsBatch) {
	if len(r.pendingRecentHistory) == diagnosticRingPendingLimit {
		oldest := r.pendingRecentHistory[0]
		copy(r.pendingRecentHistory, r.pendingRecentHistory[1:])
		r.pendingRecentHistory[len(r.pendingRecentHistory)-1] = recentDiagnosticsBatch{}
		r.pendingRecentHistory = r.pendingRecentHistory[:len(r.pendingRecentHistory)-1]
		r.recordDroppedRecentSamplesLocked(oldest.Samples)
	}
	r.pendingRecentHistory = append(r.pendingRecentHistory, batch)
}

// takeRecentHistoryBatchesLocked hands the queued snapshots to the existing flush worker. The
// pending queue is replaced by a new fixed-capacity header slice so producers can keep queuing
// while the detached batches are written outside access.
func (r *Recorder) takeRecentHistoryBatchesLocked() []recentDiagnosticsBatch {
	if len(r.pendingRecentHistory) == 0 {
		return nil
	}
	batches := r.pendingRecentHistory
	r.pendingRecentHistory = make([]recentDiagnosticsBatch, 0, diagnosticRingPendingLimit)
	return batches
}

// restoreFailedRecentHistoryLocked re-inserts a failed batch at the front of the fixed-size
// pending queue. If that exceeds the queue limit the oldest entries are evicted and accounted.
func (r *Recorder) restoreFailedRecentHistoryLocked(old []recentDiagnosticsBatch) {
	if len(old) == 0 {
		return
	}
	combined := make([]recentDiagnosticsBatch, 0, len(old)+len(r.pendingRecentHistory))
	combined = append(combined, old...)
	combined = append(combined, r.pendingRecentHistory...)
	if excess := len(combined) - diagnosticRingPendingLimit; excess > 0 {
		for _, batch := range combined[:excess] {
			r.recordDroppedRecentSamplesLocked(batch.Samples)
		}
		combined = combined[excess:]
	}
	kept := make([]recentDiagnosticsBatch, len(combined), diagnosticRingPendingLimit)
	copy(kept, combined)
	r.pendingRecentHistory = kept
}

func (r *Recorder) recordDroppedRecentSamplesLocked(samples []recentBasicSample) {
	r.recentRing.queueDropped += uint64(len(samples))
	for _, sample := range samples {
		r.recentRing.dropped.account(sample)
	}
}

func (r *Recorder) diagnosticRingStatsDocument() *diagnosticRingStats {
	ring := &r.recentRing
	pendingSamples := 0
	for _, batch := range r.pendingRecentHistory {
		pendingSamples += len(batch.Samples)
	}
	stats := &diagnosticRingStats{
		SamplesRecorded:     ring.recorded,
		SamplesCaptured:     ring.captured,
		SamplesWritten:      ring.written,
		SamplesDropped:      ring.dropped.Count,
		SamplesOverwritten:  ring.overwritten,
		SamplesQueueDropped: ring.queueDropped,
		RetainedSamples:     ring.count,
		PendingBatches:      len(r.pendingRecentHistory),
		PendingSamples:      pendingSamples,
	}
	if accounted := ring.written + ring.dropped.Count; ring.recorded > accounted {
		stats.UnwrittenSamples = ring.recorded - accounted
	}
	if ring.dropped.Count > 0 {
		loss := ring.dropped
		stats.Loss = &loss
	}
	return stats
}

// recordRecentBasicSampleLocked copies only scalar fields from the sample that the existing
// sampleLockedWithAuxiliary path has just taken. It reads no map and builds no string. Caller
// holds Recorder.access.
func (r *Recorder) recordRecentBasicSampleLocked(now time.Time, snapshot *memorySnapshotV2, row *timelineRow, usageValid bool) {
	sample := recentBasicSample{
		MonoMS:          row.MonoMS,
		EpochMS:         now.UnixMilli(),
		SampleSeq:       snapshot.SampleSeq,
		FootprintBytes:  row.MemoryBytes,
		GoTotalBytes:    row.GoMemoryBytes,
		GoHeapLiveBytes: row.GoHeapLiveBytes,
		Goroutines:      row.Goroutines,
		GCCycles:        row.GCCycles,
		GCMS:            row.CPUGCMS,
		CPUUserMS:       row.CPUUserMS,
		CPUSystemMS:     row.CPUSystemMS,
		Availability: recentSampleGoroutinesValid | recentSampleGCCyclesValid |
			recentSampleGCMSTimeValid,
	}
	if snapshot.Process != nil && (snapshot.Process.TotalBytes != nil || snapshot.Process.Footprint != nil) {
		sample.Availability |= recentSampleFootprintValid
	}
	if snapshot.Go != nil {
		if snapshot.Go.Total != nil {
			sample.Availability |= recentSampleGoTotalValid
		}
		if snapshot.Go.Live != nil {
			sample.Availability |= recentSampleGoLiveValid
		}
		if snapshot.Go.Stacks != nil {
			sample.GoStacksBytes = *snapshot.Go.Stacks
			sample.Availability |= recentSampleGoStackValid
		}
	}
	if row.TrackedActiveConnections != nil {
		sample.ConnectionsActive = int64(*row.TrackedActiveConnections)
		sample.Availability |= recentSampleConnectionsValid
	}
	if row.TrackedConnectionsClosed != nil {
		sample.ConnectionsClosed = *row.TrackedConnectionsClosed
		sample.Availability |= recentSampleConnectionsClosedValid
	}
	if usageValid {
		sample.Availability |= recentSampleCPUTimeValid
	}
	r.recentRing.add(sample)
}
