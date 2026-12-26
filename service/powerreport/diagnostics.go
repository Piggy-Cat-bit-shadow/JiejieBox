package powerreport

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// Memory diagnostics are additive to the schema-v2 report. Existing readers ignore the new
// event types and unknown fields. New readers must look at memoryDiagnostics.version and must
// not infer any value from an omitted field.
const (
	MemoryDiagnosticsVersion = 1

	eventTypeMemoryDiagnostic  = "memory-diagnostic"
	eventTypeMemoryCheckpoint  = "memory-checkpoint"
	eventTypeMemoryObservation = "memory-observation"

	DiagnosticComplete    = "complete"
	DiagnosticPartial     = "partial"
	DiagnosticUnavailable = "unavailable"

	// StartClassification is supplied by the production lifecycle owner; the recorder never
	// infers "cold" merely because it cannot see an instance.
	StartClassificationUnspecified      = "unspecified"
	StartClassificationColdServiceStart = "cold-service-start"
	StartClassificationMidSession       = "mid-session-existing-instance"

	maxDiagnosticPayloadBytes = 16 * 1024
	maxAuxiliarySnapshotBytes = 64 * 1024
	auxiliarySnapshotWait     = 500 * time.Millisecond
)

// auxiliaryProviderSlots bounds blocking optional-provider calls process-wide. Closing a
// recorder never waits for a blocked call; subsequent recorders do not launch a second blocking
// provider while the one slot is held, so repeated start/stop cycles cannot accumulate them.
var auxiliaryProviderSlots = make(chan struct{}, 1)
var auxiliaryProviderInFlight atomic.Int64

// MemoryCheckpoint is a named, real-instant sample. The recorder captures memory itself so a
// caller cannot attach a later reading to an earlier event. Name is a stable category such as
// "report-start", "box-created", "tunnel-ready", "idle", "after-reclaim" or "after-rebound".
// Generation is the caller's captured instance identity, if known at the named instant.
type MemoryCheckpoint struct {
	Name           string
	Source         string
	Generation     string
	ActionID       string
	OperationID    string
	ObservationSeq uint64
	Details        any
	Missing        []string
	Completeness   string
	Urgent         bool
}

// MemoryDiagnosticEvent carries a producer's already-decided diagnostic facts. Payload must be
// a small immutable value (JSON-marshalable); it is encoded before taking the recorder lock.
// ObservedAt may predate the call when a producer forwards a buffered observation. A zero value
// means "observed at this call".
type MemoryDiagnosticEvent struct {
	Kind           string
	Source         string
	Generation     string
	ActionID       string
	OperationID    string
	ObservationSeq uint64
	ObservedAt     time.Time
	Completeness   string
	Missing        []string
	Payload        any
	Urgent         bool
}

// MemoryObservation asks the recorder to take a fresh reading at a critical edge. Unlike a
// periodic timeline row it has no previous-sample delta and never advances the periodic timer.
type MemoryObservation struct {
	Name           string
	Source         string
	Generation     string
	ActionID       string
	OperationID    string
	ObservationSeq uint64
	Completeness   string
	Missing        []string
	Payload        any
	Urgent         bool
}

// AuxiliaryMemorySnapshot is a bounded, immutable read from an optional resource provider
// (for example the Apple PacketFlow pending lane or per-owner ledgers). A dedicated sampler
// goroutine runs the possibly blocking provider; the existing recording worker waits only a
// bounded time and never performs the provider call under recorder.access. Generation is the
// captured instance identity; ValidateAuxiliarySnapshot rejects a late result if it changed.
// Available=false / Completeness=unavailable is recorded, not mistaken for measured zero.
type AuxiliaryMemorySnapshot struct {
	Provider     string
	Generation   string
	ObservedAt   time.Time
	Completeness string
	Missing      []string
	Data         any
}

type capturedAuxiliarySnapshot struct {
	provider     string
	generation   string
	observed     time.Time
	completeness string
	missing      []string
	data         json.RawMessage
}

// resourceSnapshotRecord is attached to one periodic timeline row. SampleSeq ties it to the
// exact memory snapshot taken in the same worker cycle; ObservedAt/CapturedToSampleMS retain
// that the external read happened before the memory read and never claim simultaneity.
type resourceSnapshotRecord struct {
	Version            int             `json:"version"`
	ReportID           string          `json:"reportId"`
	ProcessEpoch       string          `json:"processEpoch"`
	SampleSeq          uint64          `json:"sampleSeq"`
	Provider           string          `json:"provider"`
	Generation         string          `json:"generation,omitempty"`
	ObservedAt         string          `json:"observedAt"`
	ObservedMonoMS     int64           `json:"observedMonoMS"`
	CapturedToSampleMS int64           `json:"capturedToSampleMs"`
	Completeness       string          `json:"completeness"`
	Missing            []string        `json:"missing,omitempty"`
	Data               json.RawMessage `json:"data,omitempty"`
}

type sampleDiagnosticRecord struct {
	Version            int    `json:"version"`
	ReportID           string `json:"reportId"`
	ProcessEpoch       string `json:"processEpoch"`
	SampleSeq          uint64 `json:"sampleSeq"`
	Mode               string `json:"mode"`
	WindowStartMonoMS  int64  `json:"windowStartMonoMS"`
	WindowEndMonoMS    int64  `json:"windowEndMonoMS"`
	WindowSpanMS       int64  `json:"windowSpanMS"`
	ExpectedIntervalMS int64  `json:"expectedIntervalMS,omitempty"`
	// GapMS is positive only when the actual window exceeded the planned interval. Zero is
	// omitted, so absence means "not over plan" rather than an invented measurement.
	GapMS         int64 `json:"gapMS,omitempty"`
	FirstPeriodic bool  `json:"firstPeriodic,omitempty"`
}

// queuedMemoryDiagnostic is the bounded, unowned handoff used by a hot-path producer such as
// the oomkiller observer. Its payload is already encoded, so the producer only does a non-blocking
// channel send. The existing recorder worker appends it under access and assigns eventId.
type queuedMemoryDiagnostic struct {
	kind           string
	source         string
	generation     string
	actionID       string
	operationID    string
	observationSeq uint64
	observed       time.Time
	completeness   string
	missing        []string
	payload        json.RawMessage
	urgent         bool
}

// memoryDiagnosticRecord is the common envelope for events. The recorder fills reportId,
// processEpoch and recorded times; the producer's observed time is kept separately so delayed
// observations cannot masquerade as fresh readings.
type memoryDiagnosticRecord struct {
	Version        int    `json:"version"`
	ReportID       string `json:"reportId"`
	ProcessEpoch   string `json:"processEpoch"`
	Kind           string `json:"kind"`
	Checkpoint     string `json:"checkpoint,omitempty"`
	Source         string `json:"source,omitempty"`
	Generation     string `json:"generation,omitempty"`
	ActionID       string `json:"actionId,omitempty"`
	OperationID    string `json:"operationId,omitempty"`
	ObservationSeq uint64 `json:"observationSeq,omitempty"`
	// StartClassification is present on report-start: cold-service-start, mid-session-existing-instance,
	// or unspecified when a direct caller did not supply its lifecycle context.
	StartClassification string            `json:"startClassification,omitempty"`
	ObservedAt          string            `json:"observedAt"`
	ObservedMonoMS      int64             `json:"observedMonoMS"`
	RecordedAt          string            `json:"recordedAt"`
	RecordedMonoMS      int64             `json:"recordedMonoMS"`
	FreshnessMS         int64             `json:"freshnessMs"`
	Completeness        string            `json:"completeness"`
	Missing             []string          `json:"missing,omitempty"`
	Memory              *memorySnapshotV2 `json:"memory,omitempty"`
	Payload             json.RawMessage   `json:"payload,omitempty"`
}

type memoryDiagnosticsMetadata struct {
	Version           int                `json:"version"`
	ReportID          string             `json:"reportId"`
	ProcessEpoch      string             `json:"processEpoch"`
	ContinuationOf    string             `json:"continuationOf,omitempty"`
	ContinuationGapMS *int64             `json:"continuationGapMs,omitempty"`
	Capabilities      []string           `json:"capabilities"`
	HeapProfileStatus *HeapProfileStatus `json:"heapProfileStatus,omitempty"`
}

// HeapProfileStatus states whether the process runtime is sampling the heap and whether a
// sampled record exists at the observation. It is not a claim that an exported heap.pb file
// exists or is usable: ProfileCallback is an opaque caller writer; the recorder only records
// whether that writer was configured. runtime.MemProfileRate is the runtime's actual average
// bytes-between-samples setting (0 means sampling disabled at process start), not a value
// inferred from a file name.
type HeapProfileStatus struct {
	Source                          string `json:"source"`
	SamplingWindow                  string `json:"samplingWindow"`
	ObservedAt                      string `json:"observedAt"`
	SamplingRateBytes               int    `json:"samplingRateBytes"`
	SamplingEnabled                 bool   `json:"samplingEnabled"`
	Available                       bool   `json:"available"`
	SampleRecords                   *int   `json:"sampleRecords,omitempty"`
	ValidSamples                    bool   `json:"validSamples"`
	FailureReason                   string `json:"failureReason,omitempty"`
	ExternalProfileWriterConfigured bool   `json:"externalProfileWriterConfigured"`
}

func collectHeapProfileStatus(now time.Time, rate int, externalWriter bool, query func() (int, error)) *HeapProfileStatus {
	status := &HeapProfileStatus{
		Source: "runtime.MemProfile", SamplingWindow: "since-process-start",
		ObservedAt: now.UTC().Format(time.RFC3339Nano), SamplingRateBytes: rate,
		SamplingEnabled: rate > 0, ExternalProfileWriterConfigured: externalWriter,
	}
	if rate <= 0 {
		status.FailureReason = "heap sampling disabled at process start: runtime.MemProfileRate=0"
		return status
	}
	records, err := query()
	if err != nil {
		status.FailureReason = "heap profile query failed: " + err.Error()
		return status
	}
	status.Available = true
	status.SampleRecords = &records
	status.ValidSamples = records > 0
	if !status.ValidSamples {
		status.FailureReason = "heap profile returned no sampled records at this observation"
	}
	return status
}

func sampleHeapProfileStatus(now time.Time, externalWriter bool) *HeapProfileStatus {
	// runtime.MemProfile with a nil slice returns the sampled-record count without copying
	// records or starting/altering heap sampling (ok is false whenever n>0 because the supplied
	// slice is empty; n is still the complete record count). This runs only when metadata is rendered.
	return collectHeapProfileStatus(now, runtime.MemProfileRate, externalWriter,
		func() (int, error) {
			records, _ := runtime.MemProfile(nil, true)
			return records, nil
		})
}

var (
	processEpochOnce sync.Once
	processEpochID   string
)

func diagnosticID(prefix string) string {
	var random [12]byte
	if _, err := rand.Read(random[:]); err == nil {
		return prefix + "-" + hex.EncodeToString(random[:])
	}
	// A failure of the OS random source must not disable the report. The fallback still
	// separates this process and this recording; it does not make any security claim.
	return fmt.Sprintf("%s-%d-%d", prefix, os.Getpid(), time.Now().UnixNano())
}

func processEpoch() string {
	processEpochOnce.Do(func() { processEpochID = diagnosticID("pe") })
	return processEpochID
}

func (r *Recorder) memoryDiagnosticsMetadata() memoryDiagnosticsMetadata {
	var continuationGapMS *int64
	if r.continuationOf != "" {
		gap := r.continuationGapMS
		continuationGapMS = &gap
	}
	return memoryDiagnosticsMetadata{
		Version:           MemoryDiagnosticsVersion,
		ReportID:          r.reportID,
		ProcessEpoch:      r.processEpochID,
		ContinuationOf:    r.continuationOf,
		ContinuationGapMS: continuationGapMS,
		Capabilities:      []string{"checkpoints", "memory-observations", "producer-diagnostics", "heap-profile-status"},
		HeapProfileStatus: sampleHeapProfileStatus(time.Now(), r.profileCallback != nil),
	}
}

func diagnosticCompleteness(completeness string, missing []string) string {
	if len(missing) > 0 && completeness != DiagnosticUnavailable {
		// A record that names an absent input cannot claim completeness even if the producer
		// passed a stronger label by mistake.
		return DiagnosticPartial
	}
	switch completeness {
	case DiagnosticComplete, DiagnosticPartial, DiagnosticUnavailable:
		return completeness
	}
	if len(missing) > 0 {
		return DiagnosticPartial
	}
	return DiagnosticComplete
}

func encodeDiagnosticPayload(payload any, missing []string) (json.RawMessage, string, []string) {
	if payload == nil {
		return nil, "", missing
	}
	content, err := json.Marshal(payload)
	if err != nil || len(content) > maxDiagnosticPayloadBytes {
		if err != nil {
			missing = append(missing, "payloadEncodingFailed")
		} else {
			missing = append(missing, "payloadTruncated")
			content = []byte(fmt.Sprintf(`{"truncated":true,"originalBytes":%d}`, len(content)))
		}
		return content, DiagnosticPartial, missing
	}
	return append(json.RawMessage(nil), content...), "", missing
}

func (r *Recorder) newDiagnosticRecord(kind string, observed time.Time, recorded time.Time, completeness string, missing []string, payload json.RawMessage) *memoryDiagnosticRecord {
	record := &memoryDiagnosticRecord{
		Version:        MemoryDiagnosticsVersion,
		ReportID:       r.reportID,
		ProcessEpoch:   r.processEpochID,
		Kind:           kind,
		ObservedAt:     observed.UTC().Format(time.RFC3339Nano),
		ObservedMonoMS: observed.Sub(r.baseTime).Milliseconds(),
		RecordedAt:     recorded.UTC().Format(time.RFC3339Nano),
		RecordedMonoMS: recorded.Sub(r.baseTime).Milliseconds(),
		FreshnessMS:    recorded.Sub(observed).Milliseconds(),
		Completeness:   completeness,
		Payload:        payload,
	}
	if len(missing) > 0 {
		record.Missing = append([]string(nil), missing...)
	}
	return record
}

// isCriticalEvent reports whether an event is evidence the report exists to keep: the checkpoints
// and observations that establish identity and memory state, the producer diagnostics that
// explain an action, and the reclaim/close-all action records themselves. Ordinary platform
// noise (screen, network, break, burst boundaries) must not be able to crowd these out.
func isCriticalEvent(event eventRecord) bool {
	switch event.Type {
	case eventTypeMemoryDiagnostic, eventTypeMemoryCheckpoint, eventTypeMemoryObservation,
		eventTypeReclaim, eventTypeCloseAllRequested, eventTypeCloseAllTraversal:
		return true
	}
	return false
}

// appendEventLocked is the single hard-capacity gate for the event stream. It is called with
// recorder.access held. A caller that receives false must not report success; recordsDropped
// accounts for every discarded event. This closes the path where direct diagnostics, checkpoints,
// burst boundaries or legacy reclaim events could grow past eventCapacity.
//
// At the hard cap a critical event displaces the OLDEST ordinary event rather than being
// refused. Without this, a flood of e.g. screen or network events would fill all 8192 slots and
// the next urgent checkpoint/action diagnostic would be lost even though it is the evidence the
// report exists to keep. Only ordinary records can be victims; if the buffer is already entirely
// critical, the new critical record is refused and counted like any other drop. The victim was
// already appended, so its eventId becomes a visible hole and recordsDropped says how many holes
// exist. A flush is requested because the batch has reached the hard cap and must be written out;
// that keeps the memory bounded. This never runs disk I/O in the producer.
func (r *Recorder) appendEventLocked(event eventRecord) bool {
	if len(r.events) < eventCapacity {
		r.events = append(r.events, event)
		return true
	}
	if isCriticalEvent(event) {
		for index := range r.events {
			if isCriticalEvent(r.events[index]) {
				continue
			}
			victim := r.events[index]
			copy(r.events[index:], r.events[index+1:])
			r.events[len(r.events)-1] = event
			r.recordDroppedEventLocked(victim)
			r.quickFlushRequested.Store(true)
			return true
		}
	}
	r.recordDroppedEventLocked(event)
	return false
}

// RecordMemoryDiagnostic appends one producer-side fact without touching the sampling timer,
// reclaim state or GC. It is nil-safe and returns false when no recording is active.
func (r *Recorder) RecordMemoryDiagnostic(event MemoryDiagnosticEvent) bool {
	if r == nil {
		return false
	}
	now := time.Now()
	observed := event.ObservedAt
	if observed.IsZero() {
		observed = now
	}
	missing := append([]string(nil), event.Missing...)
	payload, payloadStatus, missing := encodeDiagnosticPayload(event.Payload, missing)
	completeness := diagnosticCompleteness(event.Completeness, missing)
	if payloadStatus == DiagnosticPartial && completeness == DiagnosticComplete {
		completeness = DiagnosticPartial
	}
	// The recorder critical sections are short and never wait for disk or a platform bridge.
	// A plain lock is deliberate: TryLock turned ordinary worker contention into silent loss
	// of an important diagnostic (caught by the archive integration probe).
	r.access.Lock()
	defer r.access.Unlock()
	if !r.started || r.closed {
		return false
	}
	record := r.newDiagnosticRecord(event.Kind, observed, now, completeness, missing, payload)
	record.Source = event.Source
	record.Generation = event.Generation
	record.ActionID = event.ActionID
	record.OperationID = event.OperationID
	record.ObservationSeq = event.ObservationSeq
	ev := r.newEvent(eventTypeMemoryDiagnostic, now)
	ev.Diagnostic = record
	if !r.appendEventLocked(ev) {
		return false
	}
	r.captureRecentHistoryLocked(now, "memory-diagnostic")
	if event.Urgent {
		r.quickFlushRequested.Store(true)
	}
	r.notifyWorker()
	return true
}

// EnqueueMemoryDiagnostic is the non-blocking producer form. It encodes the small payload on
// the caller and performs one non-blocking send to a bounded queue; the existing recorder worker
// does all locking, sequence assignment and serialization of the event envelope. A full queue is
// counted in samplingStats.diagnosticsDropped rather than delaying a scheduler or reclaim path.
func (r *Recorder) EnqueueMemoryDiagnostic(event MemoryDiagnosticEvent) bool {
	if r == nil || r.diagnosticQueue == nil {
		return false
	}
	now := time.Now()
	observed := event.ObservedAt
	if observed.IsZero() {
		observed = now
	}
	missing := append([]string(nil), event.Missing...)
	payload, payloadStatus, missing := encodeDiagnosticPayload(event.Payload, missing)
	completeness := diagnosticCompleteness(event.Completeness, missing)
	if payloadStatus == DiagnosticPartial && completeness == DiagnosticComplete {
		completeness = DiagnosticPartial
	}
	item := queuedMemoryDiagnostic{
		kind: event.Kind, source: event.Source, generation: event.Generation,
		actionID: event.ActionID, operationID: event.OperationID,
		observationSeq: event.ObservationSeq, observed: observed, completeness: completeness,
		missing: missing, payload: payload, urgent: event.Urgent,
	}
	// The read gate closes only during Close and is otherwise uncontended. It closes the
	// check-then-send race: once Close takes the write side, every earlier send has completed;
	// a producer that already passed the check cannot report success after final drain.
	r.diagnosticAccess.RLock()
	defer r.diagnosticAccess.RUnlock()
	if r.diagnosticClosed {
		return false
	}
	select {
	case r.diagnosticQueue <- item:
		r.diagnosticAccepted.Add(1)
		r.notifyWorker()
		return true
	default:
		r.diagnosticQueueDropped.Add(1)
		r.diagnosticDropped.Add(1)
		return false
	}
}

// drainQueuedDiagnosticsLocked moves queued producer facts into this recording. Caller holds
// access; allowClosed is used only by Close after the worker has stopped, to preserve facts that
// were already accepted before the close began.
func (r *Recorder) drainQueuedDiagnosticsLocked(allowClosed bool) {
	if r.diagnosticQueue == nil {
		return
	}
	// Append at most to the existing hard event capacity. If full, leave later accepted items
	// in the bounded queue; worker flushes this full batch and wakes again to drain the rest.
	// Keep one slot free for the companion after-reclaim-action observation. If only one slot
	// were available, the primary would fill it and the companion would previously be silently
	// skipped. The deferred item stays at the head of the queue until flush makes room.
	for len(r.events) < diagnosticEventDrainLimit {
		select {
		case item := <-r.diagnosticQueue:
			if !r.started || (r.closed && !allowClosed) {
				continue
			}
			recorded := time.Now()
			record := r.newDiagnosticRecord(eventTypeMemoryDiagnostic, item.observed, recorded, item.completeness, item.missing, item.payload)
			record.Kind = item.kind
			record.Source = item.source
			record.Generation = item.generation
			record.ActionID = item.actionID
			record.OperationID = item.operationID
			record.ObservationSeq = item.observationSeq
			event := r.newEvent(eventTypeMemoryDiagnostic, recorded)
			event.Diagnostic = record
			if !r.appendEventLocked(event) {
				return
			}
			r.captureRecentHistoryLocked(recorded, "memory-diagnostic")
			r.diagnosticDrained.Add(1)
			if item.kind == "oom.reclaim" && item.actionID != "" && item.generation != "" && len(r.events) < eventCapacity {
				// The daemon adapter stamps the fixed Box UUID on producer events. Attach a
				// fresh actual reading to the same action identity/generation, outside any
				// policy lock, so the end observation can be joined without borrowing the
				// next periodic sample or the previous generation's values.
				r.appendObservationLocked(recorded, "after-reclaim-action",
					"powerreport.recorder.afterDiagnosticReclaim", item.generation, item.actionID,
					item.operationID, item.observationSeq, item.urgent)
			}
			if item.urgent {
				r.quickFlushRequested.Store(true)
			}
		default:
			return
		}
	}
}

// diagnosticBatchFlushDueLocked is the single worker/flush threshold for diagnostics. Draining
// stops at diagnosticEventDrainLimit; if accepted items remain behind that boundary the full
// batch must be detached even before the ordinary timer or the hard eventCapacity is reached.
// Caller holds access.
func (r *Recorder) diagnosticBatchFlushDueLocked() bool {
	if len(r.events) >= eventCapacity {
		return true
	}
	return len(r.diagnosticQueue) > 0 && len(r.events) >= diagnosticEventDrainLimit
}

// dropQueuedDiagnosticsLocked is used only after a final pre-close flush failed. It accounts
// for every accepted-but-not-yet-appended fact as lost, so accepted=drained+dropped+pending
// remains exact even when the report cannot be completed.
func (r *Recorder) dropQueuedDiagnosticsLocked() {
	if r.diagnosticQueue == nil {
		return
	}
	for {
		select {
		case <-r.diagnosticQueue:
			r.diagnosticOverflowDropped.Add(1)
			r.diagnosticDropped.Add(1)
		default:
			return
		}
	}
}

// RecordMemoryObservation captures a fresh memory snapshot at a real edge and stores it as an
// event, not as a periodic timeline row. The periodic baseline is not altered. It uses a short
// normal short recorder lock; it never waits for a platform bridge or disk.
func (r *Recorder) RecordMemoryObservation(observation MemoryObservation) bool {
	if r == nil {
		return false
	}
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return false
	}
	now := time.Now()
	snapshot := r.readMemorySnapshot(now)
	r.access.Unlock()
	return r.recordSnapshotDiagnostic(eventTypeMemoryObservation, observation.Name, observation.Source, observation.Generation, observation.ActionID, observation.OperationID, observation.ObservationSeq, observation.Completeness, observation.Missing, observation.Payload, observation.Urgent, now, snapshot)
}

// RecordMemoryCheckpoint is the named-edge form. The name is required; an empty name is
// rejected rather than persisted as an anonymous checkpoint.
func (r *Recorder) RecordMemoryCheckpoint(checkpoint MemoryCheckpoint) bool {
	if checkpoint.Name == "" || r == nil {
		return false
	}
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return false
	}
	now := time.Now()
	snapshot := r.readMemorySnapshot(now)
	r.access.Unlock()
	return r.recordSnapshotDiagnostic(eventTypeMemoryCheckpoint, checkpoint.Name, checkpoint.Source, checkpoint.Generation, checkpoint.ActionID, checkpoint.OperationID, checkpoint.ObservationSeq, checkpoint.Completeness, checkpoint.Missing, checkpoint.Details, checkpoint.Urgent, now, snapshot)
}

func (r *Recorder) recordSnapshotDiagnostic(eventType, name, source, generation, actionID, operationID string, observationSeq uint64, completeness string, missing []string, details any, urgent bool, observed time.Time, snapshot *memorySnapshotV2) bool {
	now := time.Now()
	missing = append([]string(nil), missing...)
	payload, payloadStatus, missing := encodeDiagnosticPayload(details, missing)
	completeness = diagnosticCompleteness(completeness, missing)
	if payloadStatus == DiagnosticPartial && completeness == DiagnosticComplete {
		completeness = DiagnosticPartial
	}
	r.access.Lock()
	defer r.access.Unlock()
	if !r.started || r.closed {
		return false
	}
	record := r.newDiagnosticRecord(eventType, observed, now, completeness, missing, payload)
	record.Checkpoint = name
	record.Source = source
	record.Generation = generation
	record.ActionID = actionID
	record.OperationID = operationID
	record.ObservationSeq = observationSeq
	record.Memory = snapshot
	ev := r.newEvent(eventType, now)
	ev.Diagnostic = record
	if !r.appendEventLocked(ev) {
		return false
	}
	r.captureRecentHistoryLocked(now, eventType)
	if urgent {
		r.quickFlushRequested.Store(true)
	}
	r.notifyWorker()
	return true
}

// appendObservationLocked appends an actual reading immediately after its triggering event.
// Caller holds access. It is used for the two existing executor edges whose legacy event shape
// must stay byte-compatible: completion of a reclaim action and completion of close-all
// traversal. The observation has its own eventId and never moves the periodic sampling timer.
func (r *Recorder) appendObservationLocked(now time.Time, name, source, generation, actionID, operationID string, observationSeq uint64, urgent bool) {
	snapshot := r.readMemorySnapshot(now)
	record := r.newDiagnosticRecord(eventTypeMemoryObservation, now, now, DiagnosticComplete, nil, nil)
	record.Checkpoint = name
	record.Source = source
	record.Generation = generation
	record.ActionID = actionID
	record.OperationID = operationID
	record.ObservationSeq = observationSeq
	record.Memory = snapshot
	event := r.newEvent(eventTypeMemoryObservation, now)
	event.Diagnostic = record
	r.appendEventLocked(event)
	r.captureRecentHistoryLocked(now, "memory-observation")
	if urgent {
		r.quickFlushRequested.Store(true)
	}
}

func (r *Recorder) recordStartDiagnosticLocked(now time.Time, snapshot *memorySnapshotV2) {
	record := r.newDiagnosticRecord(eventTypeMemoryCheckpoint, now, now, DiagnosticComplete, nil, nil)
	record.Checkpoint = "report-start"
	record.Source = "powerreport.recorder.Start"
	record.StartClassification = r.startClassification
	record.Memory = snapshot
	ev := r.newEvent(eventTypeMemoryCheckpoint, now)
	ev.Diagnostic = record
	r.appendEventLocked(ev)
	r.quickFlushRequested.Store(true)
}

// runAuxiliarySnapshotSampler is the only caller of the optional provider. It is started only
// when a provider exists, owns no timer/poll and references only the callback and two channels,
// never the Recorder or a Box. A provider blocked in a platform queue.sync therefore cannot
// hold the recording worker, its locks, or a retired instance captured by the recorder.
func runAuxiliarySnapshotSampler(requests <-chan chan AuxiliaryMemorySnapshot, done <-chan struct{}, provider func() AuxiliaryMemorySnapshot) {
	for {
		// Prefer shutdown after a blocked provider finally returns: do not start another call.
		select {
		case <-done:
			return
		default:
		}
		select {
		case reply := <-requests:
			select {
			case auxiliaryProviderSlots <- struct{}{}:
			case <-done:
				return
			}
			auxiliaryProviderInFlight.Add(1)
			observation := callAuxiliarySnapshotProvider(provider)
			auxiliaryProviderInFlight.Add(-1)
			<-auxiliaryProviderSlots
			select {
			case reply <- observation:
			case <-done:
				return
			}
		case <-done:
			return
		}
	}
}

func callAuxiliarySnapshotProvider(provider func() AuxiliaryMemorySnapshot) (observation AuxiliaryMemorySnapshot) {
	defer func() {
		if recover() != nil {
			observation = AuxiliaryMemorySnapshot{
				Provider: "auxiliarySampler", ObservedAt: time.Now(),
				Completeness: DiagnosticUnavailable, Missing: []string{"providerPanic"},
			}
		}
	}()
	return provider()
}

func unavailableAuxiliaryObservation(missing string) *capturedAuxiliarySnapshot {
	return &capturedAuxiliarySnapshot{
		provider: "auxiliarySampler", observed: time.Now(),
		completeness: DiagnosticUnavailable, missing: []string{missing},
	}
}

// captureAuxiliaryIfDue runs on the recording worker, but never calls the potentially blocking
// provider itself. It hands a one-shot reply channel to the optional sampler and waits with a
// hard timeout that also wakes on recorder shutdown. A slow provider can delay this sample by at
// most auxiliarySnapshotWait; Recorder.Close closes done and does not await the sampler.
func (r *Recorder) captureAuxiliaryIfDue(now time.Time) *capturedAuxiliarySnapshot {
	if r == nil || r.auxRequests == nil {
		return nil
	}
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return nil
	}
	interval := r.sampleNano
	if r.inBurstLocked(now) {
		interval = int64(r.burstInterval)
	}
	due := int64(now.Sub(r.baseTime))-r.lastSampleAt.Load() >= interval
	r.access.Unlock()
	if !due {
		return nil
	}
	reply := make(chan AuxiliaryMemorySnapshot, 1)
	select {
	case r.auxRequests <- reply:
	default:
		return unavailableAuxiliaryObservation("snapshotProviderBusy")
	}
	timer := time.NewTimer(auxiliarySnapshotWait)
	defer timer.Stop()
	select {
	case observation := <-reply:
		if observation.Completeness != DiagnosticUnavailable && r.validateAuxiliarySnapshot != nil &&
			!r.validateAuxiliarySnapshot(observation) {
			return unavailableAuxiliaryObservation("providerStaleGeneration")
		}
		return encodeAuxiliaryObservation(observation)
	case <-r.done:
		return nil
	case <-timer.C:
		return unavailableAuxiliaryObservation("snapshotProviderTimeout")
	}
}

func encodeAuxiliaryObservation(observation AuxiliaryMemorySnapshot) *capturedAuxiliarySnapshot {
	observed := observation.ObservedAt
	if observed.IsZero() {
		observed = time.Now()
	}
	captured := &capturedAuxiliarySnapshot{
		provider: observation.Provider, generation: observation.Generation,
		observed: observed, completeness: DiagnosticComplete,
	}
	captured.missing = append([]string(nil), observation.Missing...)
	captured.completeness = diagnosticCompleteness(observation.Completeness, captured.missing)
	if observation.Data == nil {
		if captured.completeness == DiagnosticComplete {
			captured.completeness = DiagnosticPartial
			captured.missing = append(captured.missing, "providerDataAbsent")
		}
		return captured
	}
	encoded, err := json.Marshal(observation.Data)
	if err != nil {
		captured.completeness = DiagnosticPartial
		captured.missing = append(captured.missing, "providerEncodingFailed")
		return captured
	}
	if len(encoded) > maxAuxiliarySnapshotBytes {
		captured.completeness = DiagnosticPartial
		captured.missing = append(captured.missing, "providerDataTruncated")
		captured.data = json.RawMessage(fmt.Sprintf(`{"truncated":true,"originalBytes":%d}`, len(encoded)))
		return captured
	}
	captured.data = append(json.RawMessage(nil), encoded...)
	return captured
}

func (r *Recorder) resourceSnapshotRecord(sampleSeq uint64, sampleTime time.Time, captured *capturedAuxiliarySnapshot) *resourceSnapshotRecord {
	if captured == nil {
		return nil
	}
	return &resourceSnapshotRecord{
		Version:            MemoryDiagnosticsVersion,
		ReportID:           r.reportID,
		ProcessEpoch:       r.processEpochID,
		SampleSeq:          sampleSeq,
		Provider:           captured.provider,
		Generation:         captured.generation,
		ObservedAt:         captured.observed.UTC().Format(time.RFC3339Nano),
		ObservedMonoMS:     int64(captured.observed.Sub(r.baseTime) / time.Millisecond),
		CapturedToSampleMS: sampleTime.Sub(captured.observed).Milliseconds(),
		Completeness:       captured.completeness,
		Missing:            append([]string(nil), captured.missing...),
		Data:               append(json.RawMessage(nil), captured.data...),
	}
}
