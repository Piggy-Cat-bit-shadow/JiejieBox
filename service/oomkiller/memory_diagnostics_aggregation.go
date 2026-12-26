package oomkiller

// Repeated diagnostic Offer aggregation.
//
// The observer may fold a run of consecutive Offer events into one stored/delivered event only
// when the whole decision was semantically unchanged. The envelope keeps the FIRST raw Offer;
// MemoryDiagnosticAggregate carries the span (raw event sequences, start/end time and
// observation/decision sequence range, exact count, and footprint min/max). No other event
// kind is ever folded: a GC gate/run, reclaim/result, rebound, or any non-offer event seals the
// open aggregate and is queued behind it, so sink ordering is preserved.
//
// "Semantically unchanged" deliberately excludes only documented volatile readings:
//   - envelope/offer At, ObservationSequence, DecisionSequence and FootprintBytes;
//   - elapsed/remaining durations inside GateContext and human-readable condition Details
//     (the structured condition Name/Evaluated/Blocked and gate flags ARE compared);
//   - the per-sample CrisisLastBytes/CrisisBaselineBytes cursors (the rebound latch flags,
//     completed sequence, cooldown deadline and every explicit Rebound event are compared or
//     kept separate).
//
// DecisionReason embeds the footprint in its text ("... footprint 123 B ..."); only those
// digits are normalized when comparing reasons. Everything else, including state, policy mode,
// triggered edge, gate attempts/allowed/blocked-by, conditions, candidates, supplies, rejected
// candidate identities/reasons/cooldowns, generations, counts, credits, receipts and action
// identities, must match exactly.
//
// Eligibility is intentionally narrow: only (a) a real no-candidate Stop, or (b) a planner
// Stop/Wait whose offered candidates were all rejected. Action decisions, receipt-applied
// outcomes, pending/unsettled action waits, retests/credits and anything carrying an ActionID
// or PendingActionID are never aggregated.

import (
	"slices"
	"strings"
	"time"
)

// MemoryDiagnosticAggregate is the additive aggregation metadata on a repeated Offer event.
// It is non-nil only when Count >= 2: a single Offer is byte-for-byte the legacy shape.
//
// The containing event (EventSequence, At, Offer.At, Offer.ObservationSequence,
// Offer.DecisionSequence, Offer.FootprintBytes) describes the FIRST raw Offer in the run.
// All later raw Offers in the run are represented only by the span fields below.
type MemoryDiagnosticAggregate struct {
	FirstEventSequence       uint64    `json:"firstEventSeq"`
	LastEventSequence        uint64    `json:"lastEventSeq"`
	FirstAt                  time.Time `json:"firstAt"`
	LastAt                   time.Time `json:"lastAt"`
	Count                    uint64    `json:"count"`
	FirstObservationSequence uint64    `json:"firstObservationSeq"`
	LastObservationSequence  uint64    `json:"lastObservationSeq"`
	FirstDecisionSequence    uint64    `json:"firstDecisionSeq"`
	LastDecisionSequence     uint64    `json:"lastDecisionSeq"`
	FirstFootprintBytes      uint64    `json:"firstFootprintBytes"`
	LastFootprintBytes       uint64    `json:"lastFootprintBytes"`
	MinFootprintBytes        uint64    `json:"minFootprintBytes"`
	MaxFootprintBytes        uint64    `json:"maxFootprintBytes"`
	FootprintRangeBytes      uint64    `json:"footprintRangeBytes"`
	// DeliveryDropped is set when the sealed aggregate could not be queued for sink delivery
	// because the bounded pending queue was full. The aggregate remains visible in Snapshot
	// (the ring is independent of sink backpressure); Snapshot.DroppedPending counts its raw
	// observations among all pending-overflow loss.
	DeliveryDropped bool `json:"deliveryDropped,omitempty"`
}

func memoryDiagnosticEventRawCount(event MemoryDiagnosticEvent) uint64 {
	if event.Aggregation != nil && event.Aggregation.Count > 0 {
		return event.Aggregation.Count
	}
	return 1
}

// memoryDiagnosticOfferAggregatable reports whether this Offer belongs to the two narrow,
// non-side-effecting repeated decisions the feed may fold. See the file header.
func memoryDiagnosticOfferAggregatable(event MemoryDiagnosticEvent) bool {
	if event.Kind != MemoryDiagnosticEventOffer || event.Offer == nil {
		return false
	}
	offer := event.Offer
	if offer.ActionID != "" || offer.PendingActionID != "" || offer.DedupKey != "" ||
		offer.ReceiptApplied || offer.Outcome != "" || offer.CreditedBytes != 0 ||
		offer.RemainingEstimateBytes != 0 || offer.Retest != nil || len(offer.LateReceipts) != 0 ||
		offer.IgnoredReceipts != 0 || offer.IgnoredReason != "" {
		return false
	}
	switch offer.DecisionKind {
	case MemoryDirectorDecisionStop.String():
		// No candidate was built/offered, or the planner rejected every offered candidate.
		return !offer.Offered || len(offer.Rejected) > 0
	case MemoryDirectorDecisionWait.String():
		// The only aggregatable Wait is the planner cooldown wait after rejecting every
		// offered candidate. Receipt/action waits are excluded above.
		return offer.Offered && len(offer.Rejected) > 0
	default: // "action" and anything unknown
		return false
	}
}

// memoryDiagnosticOfferAggregateEqual compares every decision-relevant field of two Offer
// events except the documented volatile ones. Both events must already be aggregatable.
func memoryDiagnosticOfferAggregateEqual(a, b MemoryDiagnosticEvent) bool {
	if a.Kind != MemoryDiagnosticEventOffer || b.Kind != MemoryDiagnosticEventOffer {
		return false
	}
	if a.InstanceID != b.InstanceID || a.LifecycleGeneration != b.LifecycleGeneration ||
		a.Generation != b.Generation || a.GenerationKnown != b.GenerationKnown ||
		a.ObservationSequenceKnown != b.ObservationSequenceKnown || a.ActionID != b.ActionID {
		return false
	}
	oa, ob := a.Offer, b.Offer
	if oa == nil || ob == nil {
		return false
	}
	if oa.InstanceID != ob.InstanceID || oa.LifecycleGeneration != ob.LifecycleGeneration ||
		oa.Generation != ob.Generation || oa.Known != ob.Known || oa.Connections != ob.Connections ||
		oa.PolicyMode != ob.PolicyMode || oa.State != ob.State || oa.Triggered != ob.Triggered ||
		oa.ReachedGate != ob.ReachedGate || oa.CandidatesBuilt != ob.CandidatesBuilt {
		return false
	}
	if oa.Offered != ob.Offered || oa.DecisionKind != ob.DecisionKind || oa.ActionID != ob.ActionID ||
		oa.DedupKey != ob.DedupKey || oa.Outcome != ob.Outcome || oa.ReceiptApplied != ob.ReceiptApplied ||
		oa.CreditedBytes != ob.CreditedBytes || oa.RemainingEstimateBytes != ob.RemainingEstimateBytes ||
		oa.PendingActionID != ob.PendingActionID || oa.DeadlineSignal != ob.DeadlineSignal ||
		oa.IgnoredReceipts != ob.IgnoredReceipts || oa.IgnoredReason != ob.IgnoredReason {
		return false
	}
	if !oa.WaitUntil.Equal(ob.WaitUntil) {
		return false
	}
	if !memoryDiagnosticDecisionReasonAggregateEqual(oa.DecisionReason, ob.DecisionReason) {
		return false
	}
	if !memoryDiagnosticAggregateConditionsEqual(oa.Preconditions, ob.Preconditions) {
		return false
	}
	if !memoryDiagnosticAggregateGateContextEqual(oa.GateContext, ob.GateContext) {
		return false
	}
	if !memoryDiagnosticAggregateGateAttemptsEqual(oa.GateAttempts, ob.GateAttempts) {
		return false
	}
	if !slices.Equal(oa.Supplies, ob.Supplies) || !slices.Equal(oa.LateReceipts, ob.LateReceipts) {
		return false
	}
	if !memoryDiagnosticAggregateRejectedEqual(oa.Rejected, ob.Rejected) {
		return false
	}
	if (oa.Retest == nil) != (ob.Retest == nil) {
		return false
	}
	if oa.Retest != nil && *oa.Retest != *ob.Retest {
		return false
	}
	return true
}

func memoryDiagnosticDecisionReasonAggregateEqual(a, b string) bool {
	if a == b {
		return true
	}
	aPrefix, aSuffix, aOK := memoryDiagnosticReasonFootprintParts(a)
	bPrefix, bSuffix, bOK := memoryDiagnosticReasonFootprintParts(b)
	return aOK && bOK && aPrefix == bPrefix && aSuffix == bSuffix
}

// memoryDiagnosticReasonFootprintParts returns the reason around its embedded footprint
// number ("... footprint <digits> B ..."). Only that number is ignored by the aggregate key.
func memoryDiagnosticReasonFootprintParts(reason string) (prefix, suffix string, ok bool) {
	const marker = " footprint "
	start := strings.Index(reason, marker)
	if start < 0 {
		return "", "", false
	}
	after := reason[start+len(marker):]
	end := strings.Index(after, " B")
	if end < 0 {
		return "", "", false
	}
	digits := after[:end]
	if digits == "" {
		return "", "", false
	}
	for index := 0; index < len(digits); index++ {
		if digits[index] < '0' || digits[index] > '9' {
			return "", "", false
		}
	}
	return reason[:start], after[end:], true
}

func memoryDiagnosticAggregateConditionsEqual(a, b []MemoryDiagnosticCondition) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index].Name != b[index].Name || a[index].Evaluated != b[index].Evaluated ||
			a[index].Blocked != b[index].Blocked {
			return false
		}
	}
	return true
}

func memoryDiagnosticAggregateGateAttemptsEqual(a, b []MemoryDiagnosticGateAttempt) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index].AllowReceiptContinuation != b[index].AllowReceiptContinuation ||
			a[index].Allowed != b[index].Allowed || a[index].BlockedBy != b[index].BlockedBy ||
			a[index].CooldownExceptionChecked != b[index].CooldownExceptionChecked ||
			a[index].SameCrisisCooldown != b[index].SameCrisisCooldown ||
			a[index].CrisisRebound != b[index].CrisisRebound ||
			a[index].ReceiptContinuation != b[index].ReceiptContinuation ||
			!memoryDiagnosticAggregateConditionsEqual(a[index].Conditions, b[index].Conditions) {
			return false
		}
	}
	return true
}

func memoryDiagnosticAggregateGateContextEqual(a, b *MemoryDiagnosticGateContext) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.PolicyMode != b.PolicyMode || a.State != b.State || a.Triggered != b.Triggered ||
		a.ReleaseInterval != b.ReleaseInterval ||
		a.CrisisCompleted != b.CrisisCompleted || a.CrisisBaselineValid != b.CrisisBaselineValid ||
		a.CrisisRebound != b.CrisisRebound || a.CrisisCompletedSequence != b.CrisisCompletedSequence ||
		a.SameCrisisCooldown != b.SameCrisisCooldown || a.PendingReclaim != b.PendingReclaim ||
		a.InFlightReclaim != b.InFlightReclaim || a.CrisisInFlight != b.CrisisInFlight ||
		a.PressureInFlight != b.PressureInFlight || a.IdleInFlight != b.IdleInFlight ||
		a.PostCloseInFlight != b.PostCloseInFlight || a.PostCloseRequested != b.PostCloseRequested ||
		a.PostCloseResume != b.PostCloseResume ||
		a.PostCloseLateObservations != b.PostCloseLateObservations ||
		a.OwnerReceiptContinuation != b.OwnerReceiptContinuation {
		return false
	}
	if !a.LastRelease.Equal(b.LastRelease) || !a.IdleCooldownUntil.Equal(b.IdleCooldownUntil) ||
		!a.CrisisCooldownUntil.Equal(b.CrisisCooldownUntil) {
		return false
	}
	// ReleaseElapsed/IdleCooldownRemaining are elapsed-time readings that necessarily change
	// between polls; CrisisBaselineBytes/CrisisLastBytes are per-sample cursors and the
	// explicit rebound latch/sequence/cooldown/event fields above carry meaningful changes.
	return true
}

func memoryDiagnosticAggregateRejectedEqual(a, b []MemoryDiagnosticRejected) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index].CandidateID != b[index].CandidateID || a[index].Kind != b[index].Kind ||
			a[index].Owner != b[index].Owner || a[index].Generation != b[index].Generation ||
			a[index].EstimateBytes != b[index].EstimateBytes || a[index].TargetBytes != b[index].TargetBytes ||
			a[index].Available != b[index].Available || a[index].Reason != b[index].Reason ||
			!a[index].CooldownUntil.Equal(b[index].CooldownUntil) {
			return false
		}
	}
	return true
}

// memoryDiagnosticAggregateExtend folds one semantically-equal Offer into the open aggregate
// stored at the observer's ring slot. The first event envelope/Offer is never rewritten.
func memoryDiagnosticAggregateExtend(event *MemoryDiagnosticEvent, next MemoryDiagnosticEvent) bool {
	if event == nil || event.Offer == nil || next.Offer == nil {
		return false
	}
	aggregate := event.Aggregation
	if aggregate == nil {
		firstFootprint := event.Offer.FootprintBytes
		aggregate = &MemoryDiagnosticAggregate{
			FirstEventSequence:       event.EventSequence,
			LastEventSequence:        event.EventSequence,
			FirstAt:                  event.At,
			LastAt:                   event.At,
			Count:                    1,
			FirstObservationSequence: event.Offer.ObservationSequence,
			LastObservationSequence:  event.Offer.ObservationSequence,
			FirstDecisionSequence:    event.Offer.DecisionSequence,
			LastDecisionSequence:     event.Offer.DecisionSequence,
			FirstFootprintBytes:      firstFootprint,
			LastFootprintBytes:       firstFootprint,
			MinFootprintBytes:        firstFootprint,
			MaxFootprintBytes:        firstFootprint,
		}
		event.Aggregation = aggregate
	}
	aggregate.Count++
	aggregate.LastEventSequence = next.EventSequence
	aggregate.LastAt = next.At
	aggregate.LastObservationSequence = next.Offer.ObservationSequence
	aggregate.LastDecisionSequence = next.Offer.DecisionSequence
	aggregate.LastFootprintBytes = next.Offer.FootprintBytes
	if next.Offer.FootprintBytes < aggregate.MinFootprintBytes {
		aggregate.MinFootprintBytes = next.Offer.FootprintBytes
	}
	if next.Offer.FootprintBytes > aggregate.MaxFootprintBytes {
		aggregate.MaxFootprintBytes = next.Offer.FootprintBytes
	}
	aggregate.FootprintRangeBytes = aggregate.MaxFootprintBytes - aggregate.MinFootprintBytes
	return true
}

// appendMemoryDiagnosticRingLocked stores one already-frozen event in the bounded snapshot
// ring, returning its slot. It counts an evicted stored record and the raw observations that
// record represented. Caller holds observer.access.
func (o *MemoryDiagnosticObserver) appendMemoryDiagnosticRingLocked(event MemoryDiagnosticEvent) int {
	index := o.ringNext
	if o.ringLen == memoryDiagnosticRingSize {
		o.ringEvicted++
		o.ringEvictedRawEvents += memoryDiagnosticEventRawCount(o.ring[index])
	} else {
		o.ringLen++
	}
	o.ring[index] = event
	o.ringNext = (index + 1) % memoryDiagnosticRingSize
	return index
}

// queueMemoryDiagnosticPendingLocked queues one sealed event for the next post-unlock flush.
// Pending overflow is bounded and accounted in raw observations (plus a record count), rather
// than growing memory or losing the aggregate from Snapshot. Caller holds observer.access.
func (o *MemoryDiagnosticObserver) queueMemoryDiagnosticPendingLocked(event MemoryDiagnosticEvent) {
	if o.sink == nil {
		return
	}
	if len(o.pending) >= memoryDiagnosticPendingSize {
		o.droppedPending += memoryDiagnosticEventRawCount(event)
		o.droppedPendingRecords++
		// Keep the source sequence/time span and key class of the dropped record (including a
		// sealed aggregate's whole raw-observation range) in the bounded out-of-band loss ledger.
		o.accountLossLocked(memoryDiagnosticLossPendingFull, event)
		if event.Aggregation != nil {
			event.Aggregation.DeliveryDropped = true
		}
		return
	}
	o.pending = append(o.pending, event)
}

// sealMemoryDiagnosticAggregateLocked closes the open aggregate, leaving it visible in the
// ring and queuing one final event for sink delivery (if a sink is installed). Caller holds
// observer.access. The next raw event will start a new aggregate.
func (o *MemoryDiagnosticObserver) sealMemoryDiagnosticAggregateLocked() {
	if !o.openMemoryDiagnosticAggregate {
		return
	}
	o.openMemoryDiagnosticAggregate = false
	o.queueMemoryDiagnosticPendingLocked(o.ring[o.openAggregateIndex])
}
