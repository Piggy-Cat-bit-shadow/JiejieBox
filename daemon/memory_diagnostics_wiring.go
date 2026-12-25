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
		// OOM Generation/InstanceID are numeric budget-lifecycle counters, not the daemon's
		// Box UUID. They stay inside the typed payload; the outer generation is not overloaded.
		Payload: oomDiagnosticPayload{MemoryDiagnosticEvent: event, ObserverDroppedPending: dropped},
	})
}
