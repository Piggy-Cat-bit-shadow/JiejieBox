package daemon

import (
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
)

// oomMemoryDiagnosticSink adapts the oomkiller observer's frozen typed events to the additive
// Power Report envelope. It holds only the optional recorder manager, never a timer, Box,
// connection, provider or bridge. The manager's Enqueue form is non-blocking: the producer does
// no recorder locking or disk I/O; the existing recorder worker assigns eventId and persists.
type oomMemoryDiagnosticSink struct {
	manager    *powerreport.Manager
	generation string // fixed captured Box/instance UUID for this service sink
	observer   *oomkiller.MemoryDiagnosticObserver
}

type oomDiagnosticPayload struct {
	oomkiller.MemoryDiagnosticEvent
	// ObserverDroppedPending is cumulative upstream observer backpressure loss at delivery.
	// A non-zero value also sets outer missing=[observerPendingDropped]/partial, so a reader
	// never mistakes an observer-side hole for a complete stream.
	ObserverDroppedPending uint64 `json:"observerDroppedPending"`
}

// oomMemoryDiagnosticObservationSeq returns the envelope's source sequence when recorded, else
// the observation sequence the typed payload actually carries. Offer/Rebound carry it inside the
// payload; without this the loss ledger would see zero for most events.
func oomMemoryDiagnosticObservationSeq(event oomkiller.MemoryDiagnosticEvent) uint64 {
	if event.ObservationSequence != 0 || event.ObservationSequenceKnown {
		return event.ObservationSequence
	}
	if event.Offer != nil {
		return event.Offer.ObservationSequence
	}
	if event.Rebound != nil {
		return event.Rebound.ObservationSequence
	}
	return 0
}

// oomMemoryDiagnosticSourceSpan freezes the raw observation span one forwarded record represents.
// A sealed aggregate stands for Count raw observations with a first/last event sequence, time and
// observation sequence; an ordinary record is exactly one observation. It feeds the recorder's
// loss ledger only and never changes the archived event shape.
func oomMemoryDiagnosticSourceSpan(event oomkiller.MemoryDiagnosticEvent) *powerreport.DiagnosticSourceSpan {
	observationSeq := oomMemoryDiagnosticObservationSeq(event)
	span := &powerreport.DiagnosticSourceSpan{
		Observations:        1,
		FirstObservedAt:     event.At,
		LastObservedAt:      event.At,
		FirstObservationSeq: observationSeq,
		LastObservationSeq:  observationSeq,
		FirstEventSequence:  event.EventSequence,
		LastEventSequence:   event.EventSequence,
	}
	if aggregate := event.Aggregation; aggregate != nil {
		if aggregate.Count > 0 {
			span.Observations = aggregate.Count
		}
		if !aggregate.FirstAt.IsZero() {
			span.FirstObservedAt = aggregate.FirstAt
		}
		if !aggregate.LastAt.IsZero() {
			span.LastObservedAt = aggregate.LastAt
		}
		span.FirstObservationSeq = aggregate.FirstObservationSequence
		span.LastObservationSeq = aggregate.LastObservationSequence
		span.FirstEventSequence = aggregate.FirstEventSequence
		span.LastEventSequence = aggregate.LastEventSequence
	}
	return span
}

func (s oomMemoryDiagnosticSink) RecordMemoryDiagnostic(event oomkiller.MemoryDiagnosticEvent) {
	if s.manager == nil {
		return
	}
	urgent := event.Kind == oomkiller.MemoryDiagnosticEventReclaim ||
		event.Kind == oomkiller.MemoryDiagnosticEventGCRun ||
		event.Kind == oomkiller.MemoryDiagnosticEventRebound
	var dropped uint64
	if s.observer != nil {
		dropped = s.observer.DroppedPendingCount()
	}
	var missing []string
	completeness := ""
	if dropped > 0 {
		missing = []string{"observerPendingDropped"}
		completeness = powerreport.DiagnosticPartial
	}
	s.manager.EnqueueMemoryDiagnostic(powerreport.MemoryDiagnosticEvent{
		Kind:           "oom." + string(event.Kind),
		Source:         "service/oomkiller",
		Generation:     s.generation,
		ActionID:       event.ActionID,
		ObservationSeq: event.ObservationSequence,
		ObservedAt:     event.At,
		Urgent:         urgent,
		Missing:        missing,
		Completeness:   completeness,
		Span:           oomMemoryDiagnosticSourceSpan(event),
		// OOM Generation/InstanceID are numeric budget-lifecycle counters, not the daemon's
		// Box UUID. They stay inside the typed payload; the outer generation is not overloaded.
		Payload: oomDiagnosticPayload{MemoryDiagnosticEvent: event, ObserverDroppedPending: dropped},
	})
}

// RecordMemoryDiagnosticLoss implements oomkiller.MemoryDiagnosticLossSink. Observer-side loss is
// merged straight into the recorder's out-of-band loss ledger: it consumes no diagnostic queue
// slot, so a full queue cannot swallow the account of what the observer already dropped. false
// leaves the report pending in the observer for retry.
func (s oomMemoryDiagnosticSink) RecordMemoryDiagnosticLoss(loss oomkiller.MemoryDiagnosticLossReport) bool {
	if s.manager == nil || loss.Records == 0 {
		return false
	}
	var entry powerreport.DiagnosticLossEntry
	switch loss.Entry {
	case oomkiller.MemoryDiagnosticLossPendingFull:
		entry = powerreport.DiagnosticLossObserverPendingFull
	case oomkiller.MemoryDiagnosticLossSinkReplaced:
		entry = powerreport.DiagnosticLossObserverSinkReplaced
	default:
		return false
	}
	return s.manager.RecordDiagnosticLoss(powerreport.DiagnosticLossReport{
		Entry:               entry,
		Records:             loss.Records,
		Observations:        loss.Observations,
		FirstObservedAt:     loss.FirstAt,
		LastObservedAt:      loss.LastAt,
		FirstObservationSeq: loss.FirstObservationSequence,
		LastObservationSeq:  loss.LastObservationSequence,
		FirstEventSequence:  loss.FirstEventSequence,
		LastEventSequence:   loss.LastEventSequence,
		Classes:             loss.Classes,
	})
}
