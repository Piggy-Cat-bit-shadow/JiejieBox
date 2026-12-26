package oomkiller

import (
	"sync"
	"time"
)

const (
	// recorderDiagnosticQueueCapacity bounds accepted urgent diagnostic handoffs. The ring
	// itself is preallocated (no producer can allocate or block on an unbounded queue), and
	// pressure submissions leave reset slots free so a pressure storm cannot crowd out the
	// evidence for a destructive reset.
	recorderDiagnosticQueueCapacity = 32
	recorderDiagnosticResetReserve  = 8
)

type recorderDiagnosticKind uint8

const (
	diagnosticKindPressure recorderDiagnosticKind = iota + 1
	diagnosticKindReset
)

// recorderDiagnosticJob is a value snapshot of one urgent fact and the follow-up work that
// used to run synchronously in the Darwin pressure callback or the single reclaim executor.
// It contains no pointer back to timer state, so a worker can never observe a later state in
// place of the state that was actually decided.
type recorderDiagnosticJob struct {
	kind         recorderDiagnosticKind
	reason       string
	before       memorySample
	after        memorySample
	connections  int
	reportOnly   bool
	heapDumpSkip bool
	// sequence is this recorder's monotonic urgent-diagnostic ordinal, assigned before any
	// capacity check so a refused job has a stable source sequence and accepted events show the
	// gaps that refused jobs left. observedAt is the enqueue instant (the collection time of
	// the urgent fact); both survive an accepted job into its pressure/reset event.
	sequence   uint64
	observedAt time.Time
}

// recorderDiagnosticLossAccumulator is a bounded fixed-field loss range for one entry. It is
// guarded by the diagnostic queue mutex; recording a refusal only updates these counters/times.
type recorderDiagnosticLossAccumulator struct {
	count         uint64
	pressure      uint64
	reset         uint64
	firstAt       time.Time
	lastAt        time.Time
	firstSequence uint64
	lastSequence  uint64
}

func (a *recorderDiagnosticLossAccumulator) add(job recorderDiagnosticJob) {
	if a.count == 0 {
		a.firstAt, a.lastAt = job.observedAt, job.observedAt
		a.firstSequence, a.lastSequence = job.sequence, job.sequence
	} else {
		if job.observedAt.Before(a.firstAt) {
			a.firstAt = job.observedAt
		}
		if job.observedAt.After(a.lastAt) {
			a.lastAt = job.observedAt
		}
		if job.sequence < a.firstSequence {
			a.firstSequence = job.sequence
		}
		if job.sequence > a.lastSequence {
			a.lastSequence = job.sequence
		}
	}
	a.count++
	if job.kind == diagnosticKindReset {
		a.reset++
	} else {
		a.pressure++
	}
}

func (a recorderDiagnosticLossAccumulator) document(entry string, base time.Time) *recorderDiagnosticLoss {
	if a.count == 0 {
		return nil
	}
	return &recorderDiagnosticLoss{
		Entry:               entry,
		Count:               a.count,
		Pressure:            a.pressure,
		Reset:               a.reset,
		FirstObservedAt:     a.firstAt.UTC().Format(time.RFC3339Nano),
		LastObservedAt:      a.lastAt.UTC().Format(time.RFC3339Nano),
		FirstObservedMonoMS: a.firstAt.Sub(base).Milliseconds(),
		LastObservedMonoMS:  a.lastAt.Sub(base).Milliseconds(),
		FirstSequence:       a.firstSequence,
		LastSequence:        a.lastSequence,
	}
}

// recorderDiagnosticLoss is one entry's loss detail inside a diagnosticOverflow event. All
// counts, times and sequences are inclusive over the jobs actually refused since the previous
// overflow event; Sequence is the recorder's urgent-diagnostic ordinal assigned before refusal.
type recorderDiagnosticLoss struct {
	Entry               string `json:"entry"` // queue-full | closed
	Count               uint64 `json:"count"`
	Pressure            uint64 `json:"pressure,omitempty"`
	Reset               uint64 `json:"reset,omitempty"`
	FirstObservedAt     string `json:"firstObservedAt,omitempty"`
	LastObservedAt      string `json:"lastObservedAt,omitempty"`
	FirstObservedMonoMS int64  `json:"firstObservedMonoMS"`
	LastObservedMonoMS  int64  `json:"lastObservedMonoMS"`
	FirstSequence       uint64 `json:"firstSequence,omitempty"`
	LastSequence        uint64 `json:"lastSequence,omitempty"`
}

type recorderDiagnosticDrops struct {
	total     uint64
	pressure  uint64
	reset     uint64
	closed    uint64
	queueFull recorderDiagnosticLossAccumulator
	closedIn  recorderDiagnosticLossAccumulator
}

func (d *recorderDiagnosticDrops) addQueueFull(job recorderDiagnosticJob) {
	d.total++
	if job.kind == diagnosticKindReset {
		d.reset++
	} else {
		d.pressure++
	}
	d.queueFull.add(job)
}

func (d *recorderDiagnosticDrops) addClosed(job recorderDiagnosticJob) {
	d.total++
	d.closed++
	d.closedIn.add(job)
}

// RecorderDiagnosticStats is the lock-safe accounting for the bounded urgent-diagnostic queue.
// DroppedPressure/DroppedReset count jobs refused because the ring was full; DroppedClosed
// counts jobs refused after Close began stopping the queue. Failed counts accepted jobs whose
// snapshot step returned an error. OverflowEvents counts durable diagnosticOverflow events.
type RecorderDiagnosticStats struct {
	QueueCapacity    int
	PressureCapacity int
	QueueDepth       int
	HighWatermark    int
	InFlight         bool
	Accepted         uint64
	Finished         uint64
	Failed           uint64
	DroppedPressure  uint64
	DroppedReset     uint64
	DroppedClosed    uint64
	DroppedTotal     uint64
	OverflowEvents   uint64
	WorkerRunning    bool
}

type recorderDiagnosticQueue struct {
	access sync.Mutex
	cond   *sync.Cond

	ring []recorderDiagnosticJob
	head int
	tail int
	// count is the number of jobs waiting in the ring; the single worker's current job is
	// tracked by inFlight and is not part of count.
	count int

	workerStarted bool
	workerRunning bool
	stopping      bool
	done          chan struct{}

	inFlight      bool
	inFlightKind  recorderDiagnosticKind
	accepted      uint64
	finished      uint64
	failed        uint64
	highWatermark int

	droppedPressure uint64
	droppedReset    uint64
	droppedClosed   uint64
	overflowEvents  uint64
	pendingDrops    recorderDiagnosticDrops
	// finalized is set by stopDiagnostics after the worker has exited. Closed-gate refusals
	// arriving after it only update the counters: the durable loss record has already been
	// emitted and there is no open archive left to extend.
	finalized bool
	stopDone  chan struct{}
}

func (r *Recorder) initDiagnosticQueue() {
	q := &r.diagnostics
	q.access.Lock()
	q.initLocked()
	q.access.Unlock()
}

func (q *recorderDiagnosticQueue) initLocked() {
	if q.cond == nil {
		q.cond = sync.NewCond(&q.access)
	}
	if len(q.ring) == 0 {
		q.ring = make([]recorderDiagnosticJob, recorderDiagnosticQueueCapacity)
	}
}

func (r *Recorder) enqueuePressureDiagnostics(sample memorySample) bool {
	return r.enqueueDiagnostic(recorderDiagnosticJob{
		kind:   diagnosticKindPressure,
		reason: SnapshotReasonPressure,
		before: sample,
	})
}

func (r *Recorder) enqueueResetDiagnostics(reason string, before memorySample, after memorySample, connections int, reportOnly bool, heapDumpSkip bool) bool {
	return r.enqueueDiagnostic(recorderDiagnosticJob{
		kind:         diagnosticKindReset,
		reason:       reason,
		before:       before,
		after:        after,
		connections:  connections,
		reportOnly:   reportOnly,
		heapDumpSkip: heapDumpSkip,
	})
}

// enqueueDiagnostic is deliberately nonblocking with respect to disk and provider callbacks:
// it only takes the queue mutex for the bounded ring update. If the ring is full the fact is
// refused, its class is counted, and the worker writes an overflow event once it makes progress.
func (r *Recorder) enqueueDiagnostic(job recorderDiagnosticJob) bool {
	now := time.Now()
	job.observedAt = now
	job.sequence = r.diagnosticSequence.Add(1)
	q := &r.diagnostics
	q.access.Lock()
	defer q.access.Unlock()
	q.initLocked()
	if q.stopping {
		q.droppedClosed++
		if !q.finalized {
			q.pendingDrops.addClosed(job)
		}
		return false
	}
	capacity := len(q.ring)
	pressureCapacity := capacity - recorderDiagnosticResetReserve
	if pressureCapacity < 1 {
		pressureCapacity = capacity
	}
	if (job.kind == diagnosticKindPressure && q.count >= pressureCapacity) || q.count >= capacity {
		if job.kind == diagnosticKindReset {
			q.droppedReset++
			q.pendingDrops.addQueueFull(job)
		} else {
			q.droppedPressure++
			q.pendingDrops.addQueueFull(job)
		}
		return false
	}
	q.ring[q.tail] = job
	q.tail = (q.tail + 1) % capacity
	q.count++
	q.accepted++
	if q.count > q.highWatermark {
		q.highWatermark = q.count
	}
	if !q.workerStarted {
		done := make(chan struct{})
		q.done = done
		q.workerStarted = true
		q.workerRunning = true
		go r.runDiagnostics(done)
	}
	// Broadcast, not Signal: flushDiagnostics waits on the same condition and a Signal could
	// wake a flusher that then finds the predicate still false, leaving the worker asleep.
	q.cond.Broadcast()
	return true
}

// runDiagnostics is the one optional worker per recorder. It is created on the first accepted
// handoff (so recorders that never see urgent diagnostics pay no goroutine), blocks on a
// condition variable (no polling timer), drains in FIFO order, and exits only after Close stops
// submissions and the ring plus pending overflow counts are empty.
func (r *Recorder) runDiagnostics(done chan struct{}) {
	q := &r.diagnostics
	for {
		q.access.Lock()
		for {
			if q.pendingDrops.total != 0 {
				drops := q.pendingDrops
				q.pendingDrops = recorderDiagnosticDrops{}
				q.access.Unlock()
				r.recordDiagnosticDrops(drops)
				q.access.Lock()
				q.overflowEvents++
				q.cond.Broadcast()
				continue
			}
			if q.count != 0 {
				job := q.ring[q.head]
				q.ring[q.head] = recorderDiagnosticJob{}
				q.head = (q.head + 1) % len(q.ring)
				q.count--
				q.inFlight = true
				q.inFlightKind = job.kind
				q.access.Unlock()
				err := r.runDiagnosticJob(job)
				q.access.Lock()
				q.inFlight = false
				q.inFlightKind = 0
				q.finished++
				if err != nil {
					q.failed++
				}
				q.cond.Broadcast()
				continue
			}
			if q.stopping {
				q.workerRunning = false
				close(done)
				q.cond.Broadcast()
				q.access.Unlock()
				return
			}
			q.cond.Wait()
		}
	}
}

func (r *Recorder) runDiagnosticJob(job recorderDiagnosticJob) error {
	switch job.kind {
	case diagnosticKindPressure:
		r.recordPressure(job)
		return r.snapshot(SnapshotReasonPressure, job.before, false, false)
	case diagnosticKindReset:
		r.recordResetDiagnostics(job)
		return r.snapshot(SnapshotReasonReset, job.before, false, false)
	default:
		return nil
	}
}

// recordResetDiagnostics puts the reset event and its skip decision in one recorder critical
// section. A concurrent periodic sample may still be serialized before or after this block, but
// it can no longer split the reset from the heap-dump-skip fact that belongs to the same action.
func (r *Recorder) recordResetDiagnostics(job recorderDiagnosticJob) {
	r.access.Lock()
	defer r.access.Unlock()
	r.appendResetEventLocked(job)
	if job.heapDumpSkip {
		r.appendHeapDumpSkipLocked(SnapshotReasonReset, crisisResetHeapDumpSkipReason)
	}
}

func (r *Recorder) recordDiagnosticDrops(drops recorderDiagnosticDrops) {
	stats := r.DiagnosticQueueStats()
	base := r.diagnosticBaseTime
	reason := "diagnostic-queue-full"
	if drops.queueFull.count == 0 {
		reason = "diagnostic-queue-closed"
	}
	event := eventRecord{
		Type:                      eventTypeDiagnosticOverflow,
		Reason:                    reason,
		DiagnosticDropped:         drops.total,
		DiagnosticDroppedPressure: drops.queueFull.pressure,
		DiagnosticDroppedReset:    drops.queueFull.reset,
		DiagnosticDroppedClosed:   drops.closed,
		DiagnosticDroppedTotal:    stats.DroppedTotal,
		DiagnosticQueueCapacity:   stats.QueueCapacity,
	}
	if loss := drops.queueFull.document("queue-full", base); loss != nil {
		event.DiagnosticLosses = append(event.DiagnosticLosses, *loss)
	}
	if loss := drops.closedIn.document("closed", base); loss != nil {
		event.DiagnosticLosses = append(event.DiagnosticLosses, *loss)
	}
	r.access.Lock()
	defer r.access.Unlock()
	r.appendEventLocked(event)
}

func (r *Recorder) DiagnosticQueueStats() RecorderDiagnosticStats {
	q := &r.diagnostics
	q.access.Lock()
	defer q.access.Unlock()
	capacity := len(q.ring)
	if capacity == 0 {
		capacity = recorderDiagnosticQueueCapacity
	}
	pressureCapacity := capacity - recorderDiagnosticResetReserve
	if pressureCapacity < 1 {
		pressureCapacity = capacity
	}
	return RecorderDiagnosticStats{
		QueueCapacity:    capacity,
		PressureCapacity: pressureCapacity,
		QueueDepth:       q.count,
		HighWatermark:    q.highWatermark,
		InFlight:         q.inFlight,
		Accepted:         q.accepted,
		Finished:         q.finished,
		Failed:           q.failed,
		DroppedPressure:  q.droppedPressure,
		DroppedReset:     q.droppedReset,
		DroppedClosed:    q.droppedClosed,
		DroppedTotal:     q.droppedPressure + q.droppedReset + q.droppedClosed,
		OverflowEvents:   q.overflowEvents,
		WorkerRunning:    q.workerRunning,
	}
}

// flushDiagnostics waits for every job accepted before the call to finish, including writing
// any overflow counts they produced. It does not stop the queue or reject later handoffs.
func (r *Recorder) flushDiagnostics() {
	q := &r.diagnostics
	q.access.Lock()
	defer q.access.Unlock()
	if q.cond == nil {
		return
	}
	target := q.accepted
	for q.finished < target || q.pendingDrops.total != 0 {
		q.cond.Wait()
	}
}

// stopDiagnostics stops new handoffs and waits for all accepted work and pending loss counts to
// be recorded. It is idempotent and safe to race with enqueueDiagnostic: an enqueue that wins
// the queue mutex first is drained, while one that loses is counted in DroppedClosed.
func (r *Recorder) stopDiagnostics() {
	q := &r.diagnostics
	q.access.Lock()
	if q.stopping {
		// Another Close is already stopping the queue: wait for its complete drain instead of
		// racing it for the final pending-loss record.
		done := q.stopDone
		q.access.Unlock()
		if done != nil {
			<-done
		}
		return
	}
	q.stopping = true
	q.stopDone = make(chan struct{})
	stopDone := q.stopDone
	if q.cond != nil {
		q.cond.Broadcast()
	}
	started := q.workerStarted
	done := q.done
	q.access.Unlock()
	if started && done != nil {
		<-done
	}
	// The worker can exit between its last pendingDrops check and a concurrent refusal on the
	// closed gate. Seal the accumulator and record that residual range now, while the recorder
	// is still open and WriteReport/Close have not discarded the draft.
	q.access.Lock()
	q.finalized = true
	drops := q.pendingDrops
	q.pendingDrops = recorderDiagnosticDrops{}
	q.access.Unlock()
	if drops.total != 0 {
		r.recordDiagnosticDrops(drops)
		q.access.Lock()
		q.overflowEvents++
		q.cond.Broadcast()
		q.access.Unlock()
	}
	q.access.Lock()
	close(stopDone)
	q.access.Unlock()
}
