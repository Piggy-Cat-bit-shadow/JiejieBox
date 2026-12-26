package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// powerReportSchemaVersion is the version of the report DOCUMENT, not of the client. v1 is every
// report without this key; v2 adds memoryV2, the close-all and reclaim events, the connection
// counts, samplingPlan and samplingStats. All of it is additive: a v1 reader ignores the keys it
// does not know, and a v2 reader treats their absence as "not recorded", never as zero.
const powerReportSchemaVersion = 2

// samplingPlan is the reported sampling contract, written once when the recorder starts.
//
// It is in the document so a reader can tell a two-minute gap in the curve from a two-minute
// slowdown: without the plan, an absent sample is indistinguishable from a skipped one.
type samplingPlan struct {
	RegularIntervalMS int64 `json:"regularIntervalMs"`
	GateIntervalMS    int64 `json:"gateIntervalMs"`
	BurstIntervalMS   int64 `json:"burstIntervalMs"`
	BurstDurationMS   int64 `json:"burstDurationMs"`
	BurstCooldownMS   int64 `json:"burstCooldownMs"`
	BurstMaxPerHour   int   `json:"burstMaxPerHour"`
	// BurstTriggers names what may open a burst, so a reader does not have to infer it from the
	// events it happened to receive.
	BurstTriggers []string `json:"burstTriggers"`
	// DiagnosticRing describes the additive recent-basic-metrics stream. It is taken from the
	// existing sample path and flushed by the existing worker; it adds no sampling cadence of its
	// own. Its retention is sample-count based because the actual span depends on the real
	// regular/burst cadence; each snapshot states its observed windowSpanMS.
	DiagnosticRing diagnosticRingPlan `json:"diagnosticRing"`
}

// recordLossSummary is additive detail for samplingStats.recordsDropped. Counts split the lost
// records by stream. The id/sequence/monotonic-time values are inclusive bounds over records that
// were actually discarded, not a claim that every record inside a range is absent: a critical
// event can survive inside an eventId range while older ordinary events were evicted. Event ids
// and sample sequences are assigned before admission, so the archived stream also shows the exact
// gaps; these bounds identify the lost time window without scanning it. A zero bound means the
// discarded records carried no such identity (or that stream had no loss).
type recordLossSummary struct {
	TimelineRows         uint64 `json:"timelineRows"`
	Events               uint64 `json:"events"`
	EventIDMin           uint64 `json:"eventIdMin"`
	EventIDMax           uint64 `json:"eventIdMax"`
	EventMonoMSMin       int64  `json:"eventMonoMSMin"`
	EventMonoMSMax       int64  `json:"eventMonoMSMax"`
	TimelineMonoMSMin    int64  `json:"timelineMonoMSMin"`
	TimelineMonoMSMax    int64  `json:"timelineMonoMSMax"`
	TimelineSampleSeqMin uint64 `json:"timelineSampleSeqMin"`
	TimelineSampleSeqMax uint64 `json:"timelineSampleSeqMax"`
	// EventTypes counts discarded events by event type so a reader can tell a refused critical
	// diagnostic from evicted ordinary noise without scanning an eventId range that still holds
	// survivors. The class vocabulary is the fixed eventType* set.
	EventTypes map[string]uint64 `json:"eventTypes,omitempty"`
	// Diagnostic is the additive provenance of discarded events that carried a diagnostics
	// envelope: their source sequence, producer-observed time and key event classes, which the
	// eventId/recorded-time bounds above cannot express. It is nil when no diagnostic was lost.
	Diagnostic *recordLossDiagnostic `json:"diagnostic,omitempty"`
}

type recordLossDiagnostic struct {
	Events              uint64            `json:"events"`
	ObservedAtMin       string            `json:"observedAtMin,omitempty"`
	ObservedAtMax       string            `json:"observedAtMax,omitempty"`
	ObservedMonoMSMin   int64             `json:"observedMonoMSMin"`
	ObservedMonoMSMax   int64             `json:"observedMonoMSMax"`
	ObservationSeqMin   uint64            `json:"observationSeqMin,omitempty"`
	ObservationSeqMax   uint64            `json:"observationSeqMax,omitempty"`
	ObservationSeqKnown uint64            `json:"observationSeqKnown,omitempty"`
	Classes             map[string]uint64 `json:"classes,omitempty"`
}

// diagnosticLossRange is one loss entry's inclusive bounds. Records is the number of diagnostic
// records refused/lost at that entry; Observations is how many raw observations those records
// represented (equal to Records for single-event records, larger for a sealed aggregate). The
// time and sequence bounds cover only the records actually lost, never surviving neighbors.
// Zero sequence values mean "not recorded" and must not be read as sequence zero.
type diagnosticLossRange struct {
	Records             uint64            `json:"records"`
	Observations        uint64            `json:"observations"`
	ObservedAtMin       string            `json:"observedAtMin,omitempty"`
	ObservedAtMax       string            `json:"observedAtMax,omitempty"`
	ObservedMonoMSMin   int64             `json:"observedMonoMSMin"`
	ObservedMonoMSMax   int64             `json:"observedMonoMSMax"`
	ObservationSeqMin   uint64            `json:"observationSeqMin,omitempty"`
	ObservationSeqMax   uint64            `json:"observationSeqMax,omitempty"`
	ObservationSeqKnown uint64            `json:"observationSeqKnown,omitempty"`
	EventSeqMin         uint64            `json:"eventSeqMin,omitempty"`
	EventSeqMax         uint64            `json:"eventSeqMax,omitempty"`
	EventSeqKnown       uint64            `json:"eventSeqKnown,omitempty"`
	Urgent              uint64            `json:"urgent,omitempty"`
	Classes             map[string]uint64 `json:"classes,omitempty"`
}

// diagnosticLossAccount is the additive, per-entry ledger for diagnostics lost before they could
// enter the event array. A nil entry means no loss was recorded at that boundary. It is rendered
// from bounded in-memory accumulators at Close, so the last rejected event stays readable even
// when no later event was accepted. It is separate from RecordLosses (which covers records that
// had already entered the event stream and were assigned an eventId).
type diagnosticLossAccount struct {
	QueueFull            *diagnosticLossRange `json:"queueFull,omitempty"`
	EnqueueClosed        *diagnosticLossRange `json:"enqueueClosed,omitempty"`
	CloseFinalDrop       *diagnosticLossRange `json:"closeFinalDrop,omitempty"`
	ObserverPendingFull  *diagnosticLossRange `json:"observerPendingFull,omitempty"`
	ObserverSinkReplaced *diagnosticLossRange `json:"observerSinkReplaced,omitempty"`
}

// samplingStats is what the plan actually did, written again when the recorder closes.
type samplingStats struct {
	BurstsStarted    uint64 `json:"burstsStarted"`
	BurstsSuppressed uint64 `json:"burstsSuppressed"`
	BurstSamples     uint64 `json:"burstSamples"`
	// BurstProfileCut reports that a burst interrupted an already-running CPU profile. The profile
	// is truncated, and a reader must not treat it as a full window.
	BurstProfileCut bool `json:"burstProfileCut,omitempty"`
	// ProfileSkips counts CPU-profile opportunities that passed the cadence/burst/quota gates
	// but were skipped because the existing pressure band was Critical. The map key is the
	// reason. A skip consumes neither the profile interval nor a candidate slot, so a later
	// opportunity after pressure recovers can start normally.
	ProfileSkips map[string]uint64 `json:"profileSkips,omitempty"`
	// ProfilePayloadSkipped records that an automatic draft-budget seal omitted the profile
	// payload (in libbox the six pprof files) because the pressure band was Critical. Explicit
	// Close keeps the manual full payload and leaves this false. The report's timeline/events and
	// completion marker are unaffected; the reason is explicit rather than claiming profiles ran.
	ProfilePayloadSkipped    bool   `json:"profilePayloadSkipped,omitempty"`
	ProfilePayloadSkipReason string `json:"profilePayloadSkipReason,omitempty"`
	// BurstTriggers counts every trigger received, including the merged and suppressed ones, by
	// reason.
	BurstTriggers map[string]uint64 `json:"burstTriggers,omitempty"`
	// RecordsDropped counts records discarded because a pending buffer hit its cap: rows/events
	// after a failed write, an ordinary event refused at the 8192 hard event cap, or the oldest
	// ordinary event evicted to make room for a critical fact. A non-zero value means the
	// timeline or the event stream has a hole; the dropped eventIds are not re-used. RecordLosses
	// carries the additive stream split and inclusive eventId/sampleSeq/monotonic-time bounds of
	// the discarded records.
	RecordsDropped uint64             `json:"recordsDropped,omitempty"`
	RecordLosses   *recordLossSummary `json:"recordLosses,omitempty"`
	// DraftBudgetBytes is the configured single-draft seal threshold. DraftBudgetReached says
	// this report was sealed because the threshold was crossed (not because the caller closed
	// it); DraftBytesAtSeal is the observed draft size at that decision, before the final
	// sample/metadata/profile tail. The report content is complete up to the seal; a Manager
	// continues in a new segment whose continuationOf names this report's reportId. Absence means
	// the report ended for another reason (or is an older package).
	DraftBudgetBytes   int64 `json:"draftBudgetBytes,omitempty"`
	DraftBudgetReached bool  `json:"draftBudgetReached,omitempty"`
	DraftBytesAtSeal   int64 `json:"draftBytesAtSeal,omitempty"`
	// DiagnosticsDropped counts accepted-path diagnostic facts lost because the non-blocking
	// producer queue was full or a final capacity overflow could not be written. Non-zero means
	// the diagnostics stream has a hole.
	DiagnosticsDropped uint64 `json:"diagnosticsDropped,omitempty"`
	// DiagnosticsAccepted counts events that entered the producer queue; DiagnosticsDrained
	// counts those appended to the event stream. At a completed Close, Accepted = Drained +
	// OverflowDropped (Pending is zero); otherwise Pending makes the end-to-end gap explicit.
	DiagnosticsAccepted        uint64 `json:"diagnosticsAccepted,omitempty"`
	DiagnosticsDrained         uint64 `json:"diagnosticsDrained,omitempty"`
	DiagnosticsQueueDropped    uint64 `json:"diagnosticsQueueDropped,omitempty"`
	DiagnosticsOverflowDropped uint64 `json:"diagnosticsOverflowDropped,omitempty"`
	DiagnosticsPending         uint64 `json:"diagnosticsPending,omitempty"`
	// DiagnosticsClosedDropped counts Enqueue calls refused because Close had already closed the
	// admission gate. These were never accepted; they are reported separately from the
	// accepted-path counters above.
	DiagnosticsClosedDropped uint64 `json:"diagnosticsClosedDropped,omitempty"`
	// DiagnosticLosses is the additive per-entry loss account for diagnostics refused/lost before
	// entering the event array (queue full, closed gate, close final drop, and upstream observer
	// losses reported through RecordDiagnosticLoss). It is out of band: a loss needs no queue
	// slot and no later accepted event to be readable here.
	DiagnosticLosses *diagnosticLossAccount `json:"diagnosticLosses,omitempty"`
	// DiagnosticRing reports the fixed recent-basic-metrics ring without changing the meaning of
	// RecordsDropped/RecordLosses (those remain the timeline and event streams' loss account).
	// Ring overflow, pending-snapshot eviction and failed-rollback discards are counted in
	// DiagnosticRing.SamplesDropped with explicit monotonic-time, report sample-sequence and
	// ring-local sequence bounds in DiagnosticRing.Loss.
	DiagnosticRing *diagnosticRingStats `json:"diagnosticRing,omitempty"`
}

func (r *Recorder) samplingPlanDocument() samplingPlan {
	return samplingPlan{
		RegularIntervalMS: r.sampleNano / int64(time.Millisecond),
		GateIntervalMS:    r.gateNano / int64(time.Millisecond),
		BurstIntervalMS:   r.burstInterval.Milliseconds(),
		BurstDurationMS:   r.burstDuration.Milliseconds(),
		BurstCooldownMS:   r.burstCooldown.Milliseconds(),
		BurstMaxPerHour:   r.burstMaxPerHour,
		BurstTriggers:     []string{"close-all", "reclaim"},
		DiagnosticRing:    diagnosticRingPlanDocument(),
	}
}

func (r *Recorder) samplingStatsDocument() samplingStats {
	triggers := make(map[string]uint64, len(r.burstTriggers))
	for reason, count := range r.burstTriggers {
		triggers[reason] = count
	}
	profileSkips := make(map[string]uint64, len(r.profileSkips))
	for reason, count := range r.profileSkips {
		profileSkips[reason] = count
	}
	queueDropped := r.diagnosticQueueDropped.Load()
	overflowDropped := r.diagnosticOverflowDropped.Load()
	accepted := r.diagnosticAccepted.Load()
	drained := r.diagnosticDrained.Load()
	var pending uint64
	if accepted > drained+overflowDropped {
		pending = accepted - drained - overflowDropped
	}
	var recordLosses *recordLossSummary
	if r.recordLosses.TimelineRows > 0 || r.recordLosses.Events > 0 {
		detail := r.recordLosses
		recordLosses = &detail
	}
	return samplingStats{
		BurstsStarted:              r.burstsStarted,
		BurstsSuppressed:           r.burstsSuppressed,
		BurstSamples:               r.burstSamples,
		BurstProfileCut:            r.burstProfileCut,
		BurstTriggers:              triggers,
		ProfileSkips:               profileSkips,
		ProfilePayloadSkipped:      r.profilePayloadSkipped,
		ProfilePayloadSkipReason:   r.profilePayloadSkipReason,
		RecordsDropped:             r.recordsDropped,
		RecordLosses:               recordLosses,
		DraftBudgetBytes:           r.draftBudgetBytes,
		DraftBudgetReached:         r.draftBudgetSealed.Load(),
		DraftBytesAtSeal:           r.draftBytesAtSeal.Load(),
		DiagnosticsDropped:         queueDropped + overflowDropped,
		DiagnosticsAccepted:        accepted,
		DiagnosticsDrained:         drained,
		DiagnosticsQueueDropped:    queueDropped,
		DiagnosticsOverflowDropped: overflowDropped,
		DiagnosticsPending:         pending,
		DiagnosticsClosedDropped:   r.diagnosticClosedDropped.Load(),
		DiagnosticLosses:           diagnosticLossAccountDocument(r),
		DiagnosticRing:             r.diagnosticRingStatsDocument(),
	}
}

// metadataDocumentLocked renders metadata.json as bytes. The caller holds access; the disk write
// happens outside it (see writeMetadataFile) so a close-all producer never waits on storage.
func (r *Recorder) metadataDocumentLocked() ([]byte, error) {
	document := make(map[string]json.RawMessage)
	if r.metadata != nil {
		content, err := json.Marshal(r.metadata)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(content, &document); err != nil {
			return nil, err
		}
	}
	schemaVersion, err := json.Marshal(powerReportSchemaVersion)
	if err != nil {
		return nil, err
	}
	document["schemaVersion"] = schemaVersion
	plan, err := json.Marshal(r.samplingPlanDocument())
	if err != nil {
		return nil, err
	}
	document["samplingPlan"] = plan
	stats, err := json.Marshal(r.samplingStatsDocument())
	if err != nil {
		return nil, err
	}
	document["samplingStats"] = stats
	diagnostics, err := json.Marshal(r.memoryDiagnosticsMetadata())
	if err != nil {
		return nil, err
	}
	document["memoryDiagnostics"] = diagnostics
	return json.Marshal(document)
}

// writeMetadataFile writes an already rendered document. No recorder lock is required.
func (r *Recorder) writeMetadataFile(content []byte) error {
	path := filepath.Join(r.draftPath, metadataFileName)
	if err := os.WriteFile(path, content, 0o666); err != nil {
		return err
	}
	r.chown(path)
	return nil
}

// writeMetadataLocked is the convenience form for callers that already hold access and are not on a
// producer path (Start). It renders and writes in one step.
func (r *Recorder) writeMetadataLocked() error {
	content, err := r.metadataDocumentLocked()
	if err != nil {
		return err
	}
	return r.writeMetadataFile(content)
}
