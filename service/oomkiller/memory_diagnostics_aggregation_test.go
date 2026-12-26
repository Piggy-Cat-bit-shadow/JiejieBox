package oomkiller

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type memoryDiagnosticCaptureSink struct {
	access sync.Mutex
	events []MemoryDiagnosticEvent
}

func (s *memoryDiagnosticCaptureSink) RecordMemoryDiagnostic(event MemoryDiagnosticEvent) {
	s.access.Lock()
	s.events = append(s.events, copyMemoryDiagnosticEvent(event))
	s.access.Unlock()
}

func (s *memoryDiagnosticCaptureSink) take() []MemoryDiagnosticEvent {
	s.access.Lock()
	defer s.access.Unlock()
	events := s.events
	s.events = nil
	return events
}

// testAggregateNoCandidateOffer builds a realistic aggregatable Offer: a real no-candidate
// Stop, identical in all semantic fields except the footprint embedded in DecisionReason, the
// elapsed/remaining readings, At and the volatile sequences.
func testAggregateNoCandidateOffer(observationSequence, decisionSequence, footprint uint64, at time.Time, state string, elapsed time.Duration) MemoryDiagnosticEvent {
	triggered := state == "triggered"
	reason := fmt.Sprintf("no candidate offered at footprint %d B, level %s: a footprint drop or idle change is not a candidate action", footprint, state)
	return MemoryDiagnosticEvent{
		Kind:                     MemoryDiagnosticEventOffer,
		At:                       at,
		InstanceID:               11,
		LifecycleGeneration:      3,
		Generation:               7,
		GenerationKnown:          true,
		ObservationSequence:      observationSequence,
		ObservationSequenceKnown: true,
		Offer: &MemoryDiagnosticOffer{
			At:                  at,
			ObservationSequence: observationSequence,
			Generation:          7,
			InstanceID:          11,
			LifecycleGeneration: 3,
			Known:               true,
			FootprintBytes:      footprint,
			Connections:         5,
			PolicyMode:          "network_extension",
			State:               state,
			Triggered:           triggered,
			Preconditions: []MemoryDiagnosticCondition{{
				Name: "sample-known", Evaluated: true, Detail: "known=true",
			}},
			ReachedGate: true,
			GateContext: &MemoryDiagnosticGateContext{
				PolicyMode:            "network_extension",
				State:                 state,
				Triggered:             triggered,
				ReleaseElapsed:        int64(elapsed),
				ReleaseInterval:       int64(10 * time.Second),
				IdleCooldownRemaining: int64(elapsed / 2),
			},
			GateAttempts: []MemoryDiagnosticGateAttempt{{
				Allowed: !triggered,
				Conditions: []MemoryDiagnosticCondition{{
					Name:      "state-armed-or-triggered",
					Evaluated: true,
					Blocked:   triggered,
					Detail:    fmt.Sprintf("elapsed=%s remaining=%s", elapsed, elapsed/2),
				}},
			}},
			CandidatesBuilt:  0,
			Offered:          false,
			DecisionKind:     MemoryDirectorDecisionStop.String(),
			DecisionReason:   reason,
			DecisionSequence: decisionSequence,
		},
	}
}

func testAggregateRejectedOffer(observationSequence, decisionSequence, footprint uint64, at time.Time, rejectedReason string, cooldownUntil time.Time) MemoryDiagnosticEvent {
	event := testAggregateNoCandidateOffer(observationSequence, decisionSequence, footprint, at, "armed", time.Second)
	offer := event.Offer
	offer.CandidatesBuilt = 1
	offer.Offered = true
	offer.Rejected = []MemoryDiagnosticRejected{{
		CandidateID:   "dns-cache-1",
		Kind:          string(MemoryDirectorKindDNSCacheTrim),
		Owner:         "dns-cache",
		Generation:    7,
		EstimateBytes: 1024,
		TargetBytes:   512,
		Available:     true,
		Reason:        rejectedReason,
		CooldownUntil: cooldownUntil,
	}}
	offer.DecisionReason = fmt.Sprintf("no usable candidate (1 offered at footprint %d B, level armed): invalid=0 unavailable=0 stale-generation=0 not-permitted=0 shared-group-uncertain=0 low-yield-exhausted=0 cooling-down=1", footprint)
	if rejectedReason == "cooling-down" {
		offer.DecisionKind = MemoryDirectorDecisionWait.String()
		offer.WaitUntil = cooldownUntil
		offer.DeadlineSignal = string(MemoryDirectorSignalCooldown)
		offer.DecisionReason += fmt.Sprintf("; earliest cooldown ends %s", cooldownUntil.Format(time.RFC3339Nano))
	}
	return event
}

func testAggregateGateEvent(at time.Time, index int) MemoryDiagnosticEvent {
	return MemoryDiagnosticEvent{
		Kind: MemoryDiagnosticEventGCGate,
		At:   at,
		GCGate: &MemoryDiagnosticGCGate{
			At:     at,
			Gate:   "shouldFreeOSMemory",
			Reason: fmt.Sprintf("test-gate-%d", index),
		},
	}
}

func TestMemoryDiagnosticsRealPollAggregatesUnchangedNoCandidateOffers(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	observer := newMemoryDiagnosticObserver(nil)
	timer := host.adaptiveTimer
	timer.diagnostics.Store(observer)
	t.Cleanup(func() { timer.stop() })
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	// After the first crisis poll, successive polls remain inside the release-interval gate.
	// The footprint, elapsed time, reason text and GateContext duration readings all change a
	// little; the no-candidate decision stays semantically identical and must fold into one
	// aggregate that preserves its first raw Offer and the full footprint range.
	baseFootprint := uint64(45<<20) - 64<<10
	for index := 0; index < 5; index++ {
		if index > 0 {
			host.advance(100 * time.Millisecond)
		}
		host.usage.Store(baseFootprint + uint64(index)*32<<10)
		host.pollStable()
	}
	snapshot := observer.Snapshot()
	offers := diagEventsOfKind(snapshot, MemoryDiagnosticEventOffer)
	require.NotEmpty(t, offers)
	last := offers[len(offers)-1]
	require.NotNil(t, last.Offer)
	require.Equal(t, MemoryDirectorDecisionStop.String(), last.Offer.DecisionKind)
	require.False(t, last.Offer.Offered)
	require.NotEmpty(t, last.Offer.GateAttempts)
	require.Equal(t, "release-interval-elapsed", last.Offer.GateAttempts[0].BlockedBy)
	require.NotNil(t, last.Aggregation)
	aggregate := last.Aggregation
	require.EqualValues(t, 5, aggregate.Count)
	require.Equal(t, last.EventSequence, aggregate.FirstEventSequence)
	require.Equal(t, last.EventSequence+4, aggregate.LastEventSequence)
	require.Equal(t, last.Offer.ObservationSequence, aggregate.FirstObservationSequence)
	require.Equal(t, last.Offer.DecisionSequence, aggregate.FirstDecisionSequence)
	require.Equal(t, aggregate.FirstObservationSequence+4, aggregate.LastObservationSequence)
	require.Equal(t, aggregate.FirstDecisionSequence+4, aggregate.LastDecisionSequence)
	require.Equal(t, last.At, aggregate.FirstAt)
	require.Equal(t, last.At.Add(400*time.Millisecond), aggregate.LastAt)
	require.EqualValues(t, baseFootprint, aggregate.FirstFootprintBytes)
	require.EqualValues(t, baseFootprint, last.Offer.FootprintBytes, "the envelope Offer is the first raw Offer")
	require.EqualValues(t, baseFootprint+4*32<<10, aggregate.LastFootprintBytes)
	require.EqualValues(t, baseFootprint, aggregate.MinFootprintBytes)
	require.EqualValues(t, baseFootprint+4*32<<10, aggregate.MaxFootprintBytes)
	require.EqualValues(t, 4*32<<10, aggregate.FootprintRangeBytes)
}

func TestMemoryDiagnosticsRealPollAggregatesRepeatedRejectedCandidates(t *testing.T) {
	f := newMemoryDirectorDriftDNSFixture(t)
	observer := newMemoryDiagnosticObserver(nil)
	timer := f.adaptiveTimer
	timer.diagnostics.Store(observer)
	t.Cleanup(func() { timer.stop() })
	f.pollStable()
	waitForReclaimActions(t, timer, f.observer, f.clock, 1)
	f.advance(31 * time.Second)
	f.setUsage(46)
	f.pollStable()
	f.waitTrimDone(t)
	f.pollStable()
	f.advance(time.Second)
	f.usage.Store(uint64(46<<20) - 1)

	// First rejected poll after the low-yield receipt: candidate estimate differs by one byte
	// from the following steady polls, so it is its own exact record. The next four polls have
	// identical candidate conditions and must aggregate into one Wait/cooldown rejection.
	f.pollStable()
	for index := 0; index < 3; index++ {
		f.advance(time.Second)
		f.pollStable()
	}
	snapshot := observer.Snapshot()
	offers := diagEventsOfKind(snapshot, MemoryDiagnosticEventOffer)
	require.GreaterOrEqual(t, len(offers), 2)
	last := offers[len(offers)-1]
	require.NotNil(t, last.Offer)
	require.Equal(t, MemoryDirectorDecisionWait.String(), last.Offer.DecisionKind)
	require.True(t, last.Offer.Offered)
	require.Len(t, last.Offer.Rejected, 1)
	require.Equal(t, "cooling-down", last.Offer.Rejected[0].Reason)
	require.NotNil(t, last.Aggregation)
	aggregate := last.Aggregation
	require.EqualValues(t, 4, aggregate.Count)
	require.Equal(t, last.EventSequence, aggregate.FirstEventSequence)
	require.Equal(t, last.EventSequence+3, aggregate.LastEventSequence)
	require.Equal(t, aggregate.FirstObservationSequence+3, aggregate.LastObservationSequence)
	require.Equal(t, aggregate.FirstDecisionSequence+3, aggregate.LastDecisionSequence)
	require.Equal(t, last.At.Add(3*time.Second), aggregate.LastAt)
	require.EqualValues(t, uint64(46<<20)-1, aggregate.MinFootprintBytes)
	require.EqualValues(t, uint64(46<<20)-1, aggregate.MaxFootprintBytes)
	require.Zero(t, aggregate.FootprintRangeBytes)

	// The differing candidate estimate from the preceding poll was not merged into this run.
	previous := offers[len(offers)-2]
	require.NotEqual(t, last.Aggregation.FirstEventSequence, previous.EventSequence)
	require.Nil(t, previous.Aggregation)
	require.NotEqual(t, previous.Offer.Rejected[0].EstimateBytes, last.Offer.Rejected[0].EstimateBytes)
}

func TestMemoryDiagnosticsServiceDisableFinalizesTrailingAggregate(t *testing.T) {
	var service Service
	sink := &memoryDiagnosticCaptureSink{}
	observer := service.EnableMemoryDiagnostics(sink)
	base := time.Unix(2150000000, 0)
	for index := 0; index < 3; index++ {
		observer.stage(testAggregateNoCandidateOffer(
			uint64(10+index), uint64(20+index), uint64(100+index)<<10,
			base.Add(time.Duration(index)*time.Second), "armed", time.Second,
		))
	}
	require.Empty(t, sink.take())
	service.DisableMemoryDiagnostics()
	require.Nil(t, service.MemoryDiagnostics())
	delivered := sink.take()
	require.Len(t, delivered, 1, "DisableMemoryDiagnostics finalizes the trailing aggregate while the sink is attached")
	require.NotNil(t, delivered[0].Aggregation)
	require.EqualValues(t, 3, delivered[0].Aggregation.Count)
}

func TestMemoryDiagnosticsAggregateRepeatedNoCandidateOffers(t *testing.T) {
	sink := &memoryDiagnosticCaptureSink{}
	observer := newMemoryDiagnosticObserver(sink)
	base := time.Unix(1700000000, 0)
	footprints := []uint64{100 << 10, 104 << 10, 96 << 10, 108 << 10}
	for index, footprint := range footprints {
		observer.stage(testAggregateNoCandidateOffer(
			uint64(10+index), uint64(20+index), footprint,
			base.Add(time.Duration(index)*time.Second), "armed", time.Duration(index+1)*100*time.Millisecond,
		))
	}
	require.Empty(t, sink.take(), "an open aggregate is not delivered under the producer lock")
	observer.flush()
	require.Empty(t, sink.take(), "flush must not close the still-open aggregate")

	snapshot := observer.Snapshot()
	require.EqualValues(t, 4, snapshot.Events, "Events counts raw observations")
	require.EqualValues(t, 4, snapshot.EventSequence, "EventSequence is the last raw sequence")
	require.Len(t, snapshot.Recent, 1, "all four raw offers share one stored aggregate")
	event := snapshot.Recent[0]
	require.Equal(t, MemoryDiagnosticEventOffer, event.Kind)
	require.EqualValues(t, 1, event.EventSequence)
	require.Equal(t, base, event.At)
	require.EqualValues(t, 10, event.ObservationSequence)
	require.NotNil(t, event.Offer)
	require.Equal(t, base, event.Offer.At)
	require.EqualValues(t, 10, event.Offer.ObservationSequence)
	require.EqualValues(t, 20, event.Offer.DecisionSequence)
	require.EqualValues(t, footprints[0], event.Offer.FootprintBytes)
	require.Equal(t, "network_extension", event.Offer.PolicyMode)
	require.Equal(t, "armed", event.Offer.State)
	require.NotNil(t, event.Aggregation)
	aggregate := event.Aggregation
	require.EqualValues(t, 1, aggregate.FirstEventSequence)
	require.EqualValues(t, 4, aggregate.LastEventSequence)
	require.Equal(t, base, aggregate.FirstAt)
	require.Equal(t, base.Add(3*time.Second), aggregate.LastAt)
	require.EqualValues(t, 4, aggregate.Count)
	require.EqualValues(t, 10, aggregate.FirstObservationSequence)
	require.EqualValues(t, 13, aggregate.LastObservationSequence)
	require.EqualValues(t, 20, aggregate.FirstDecisionSequence)
	require.EqualValues(t, 23, aggregate.LastDecisionSequence)
	require.EqualValues(t, footprints[0], aggregate.FirstFootprintBytes)
	require.EqualValues(t, footprints[3], aggregate.LastFootprintBytes)
	require.EqualValues(t, footprints[2], aggregate.MinFootprintBytes)
	require.EqualValues(t, footprints[3], aggregate.MaxFootprintBytes)
	require.EqualValues(t, footprints[3]-footprints[2], aggregate.FootprintRangeBytes)
	require.False(t, aggregate.DeliveryDropped)

	// Snapshot must deep-copy the additive metadata as it does all other payload pointers.
	snapshot.Recent[0].Aggregation.Count = 999
	snapshot.Recent[0].Aggregation.LastEventSequence = 999
	again := observer.Snapshot()
	require.EqualValues(t, 4, again.Recent[0].Aggregation.Count)
	require.EqualValues(t, 4, again.Recent[0].Aggregation.LastEventSequence)

	// A key event seals the aggregate before itself; both are delivered in raw order.
	keyAt := base.Add(4 * time.Second)
	observer.stage(MemoryDiagnosticEvent{
		Kind: MemoryDiagnosticEventGCGate, At: keyAt,
		GCGate: &MemoryDiagnosticGCGate{At: keyAt, Gate: "shouldFreeOSMemory", Reason: "below-armed", ShouldRun: false},
	})
	require.Empty(t, sink.take(), "stage still never calls the sink")
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 2)
	require.EqualValues(t, 5, snapshot.Events)
	require.EqualValues(t, 5, snapshot.EventSequence)
	require.Equal(t, MemoryDiagnosticEventOffer, snapshot.Recent[0].Kind)
	require.NotNil(t, snapshot.Recent[0].Aggregation)
	require.EqualValues(t, 4, snapshot.Recent[0].Aggregation.Count)
	require.Equal(t, MemoryDiagnosticEventGCGate, snapshot.Recent[1].Kind)
	require.Nil(t, snapshot.Recent[1].Aggregation)
	require.EqualValues(t, 5, snapshot.Recent[1].EventSequence)
	require.Equal(t, keyAt, snapshot.Recent[1].At)
	observer.flush()
	delivered := sink.take()
	require.Len(t, delivered, 2)
	require.Equal(t, MemoryDiagnosticEventOffer, delivered[0].Kind)
	require.NotNil(t, delivered[0].Aggregation)
	require.EqualValues(t, 4, delivered[0].Aggregation.Count)
	require.Equal(t, MemoryDiagnosticEventGCGate, delivered[1].Kind)
	require.Equal(t, keyAt, delivered[1].At)

	// Once sealed by the key event, later equal Offers form a new aggregate; they never merge
	// backwards across the key event.
	observer.stage(testAggregateNoCandidateOffer(
		14, 24, footprints[0], base.Add(5*time.Second), "armed", time.Second,
	))
	require.Len(t, observer.Snapshot().Recent, 3)
	require.Nil(t, observer.Snapshot().Recent[2].Aggregation, "a single Offer keeps the legacy shape")
	observer.stage(testAggregateNoCandidateOffer(
		15, 25, footprints[1], base.Add(6*time.Second), "armed", time.Second,
	))
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 3)
	require.NotNil(t, snapshot.Recent[2].Aggregation)
	require.EqualValues(t, 2, snapshot.Recent[2].Aggregation.Count)
	observer.stage(testAggregateNoCandidateOffer(
		16, 26, footprints[2], base.Add(7*time.Second), "armed", 2*time.Second,
	))
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 3)
	require.NotNil(t, snapshot.Recent[2].Aggregation)
	require.EqualValues(t, 3, snapshot.Recent[2].Aggregation.Count)
	require.EqualValues(t, 6, snapshot.Recent[2].Aggregation.FirstEventSequence)
	require.EqualValues(t, 8, snapshot.Recent[2].Aggregation.LastEventSequence)

	observer.Finalize()
	delivered = sink.take()
	require.Len(t, delivered, 1, "Finalize seals and delivers the trailing aggregate once")
	require.EqualValues(t, 3, delivered[0].Aggregation.Count)
	observer.Finalize()
	require.Empty(t, sink.take(), "repeated Finalize is idempotent")
}

func TestMemoryDiagnosticsAggregateNoCandidateStateAndConditionChangesSeal(t *testing.T) {
	observer := newMemoryDiagnosticObserver(nil)
	base := time.Unix(1800000000, 0)
	stage := func(index int, state string, footprint uint64, elapsed time.Duration) {
		observer.stage(testAggregateNoCandidateOffer(
			uint64(100+index), uint64(200+index), footprint,
			base.Add(time.Duration(index)*time.Second), state, elapsed,
		))
	}

	stage(0, "armed", 100<<10, time.Second)
	stage(1, "armed", 104<<10, 2*time.Second)
	snapshot := observer.Snapshot()
	require.Len(t, snapshot.Recent, 1)
	require.EqualValues(t, 2, snapshot.Recent[0].Aggregation.Count)

	// Pressure state change must never be merged.
	stage(2, "triggered", 105<<10, 3*time.Second)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 2)
	require.EqualValues(t, 2, snapshot.Recent[0].Aggregation.Count)
	require.Nil(t, snapshot.Recent[1].Aggregation)
	require.Equal(t, "triggered", snapshot.Recent[1].Offer.State)

	stage(3, "triggered", 106<<10, 4*time.Second)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 2)
	require.NotNil(t, snapshot.Recent[1].Aggregation)
	require.EqualValues(t, 2, snapshot.Recent[1].Aggregation.Count)
	require.EqualValues(t, 3, snapshot.Recent[1].Aggregation.FirstEventSequence)
	require.EqualValues(t, 4, snapshot.Recent[1].Aggregation.LastEventSequence)

	// A structured gate condition change (same state) seals the run.
	changedCondition := testAggregateNoCandidateOffer(104, 204, 107<<10, base.Add(4*time.Second), "triggered", 5*time.Second)
	changedCondition.Offer.GateAttempts[0].Allowed = false
	changedCondition.Offer.GateAttempts[0].BlockedBy = "state-armed-or-triggered"
	changedCondition.Offer.GateAttempts[0].Conditions[0].Blocked = true
	observer.stage(changedCondition)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 3)
	require.EqualValues(t, 2, snapshot.Recent[1].Aggregation.Count)
	require.Nil(t, snapshot.Recent[2].Aggregation, "the first event with the changed condition opens a new run")

	// Repeating the changed condition aggregates only the new run.
	changedCondition2 := testAggregateNoCandidateOffer(105, 205, 108<<10, base.Add(5*time.Second), "triggered", 6*time.Second)
	changedCondition2.Offer.GateAttempts[0].Allowed = false
	changedCondition2.Offer.GateAttempts[0].BlockedBy = "state-armed-or-triggered"
	changedCondition2.Offer.GateAttempts[0].Conditions[0].Blocked = true
	observer.stage(changedCondition2)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 3)
	require.NotNil(t, snapshot.Recent[2].Aggregation)
	require.EqualValues(t, 2, snapshot.Recent[2].Aggregation.Count)
	require.EqualValues(t, 5, snapshot.Recent[2].Aggregation.FirstEventSequence)
	require.EqualValues(t, 6, snapshot.Recent[2].Aggregation.LastEventSequence)
}

func TestMemoryDiagnosticsAggregateRejectedCandidatesAndKeyEvents(t *testing.T) {
	observer := newMemoryDiagnosticObserver(nil)
	base := time.Unix(1900000000, 0)
	cooldown := base.Add(time.Minute)
	stageRejected := func(observationSequence, decisionSequence, footprint uint64, at time.Time, reason string, until time.Time) {
		observer.stage(testAggregateRejectedOffer(observationSequence, decisionSequence, footprint, at, reason, until))
	}

	stageRejected(10, 20, 100<<10, base, "cooling-down", cooldown)
	stageRejected(11, 21, 104<<10, base.Add(time.Second), "cooling-down", cooldown)
	snapshot := observer.Snapshot()
	require.Len(t, snapshot.Recent, 1)
	require.NotNil(t, snapshot.Recent[0].Aggregation)
	require.EqualValues(t, 2, snapshot.Recent[0].Aggregation.Count)
	require.True(t, snapshot.Recent[0].Offer.Offered)
	require.Len(t, snapshot.Recent[0].Offer.Rejected, 1)
	require.Equal(t, "cooling-down", snapshot.Recent[0].Offer.Rejected[0].Reason)

	// Candidate-condition change: the same candidate now has a different cooldown deadline.
	nextCooldown := cooldown.Add(time.Second)
	stageRejected(12, 22, 105<<10, base.Add(2*time.Second), "cooling-down", nextCooldown)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 2)
	require.EqualValues(t, 2, snapshot.Recent[0].Aggregation.Count)
	require.Nil(t, snapshot.Recent[1].Aggregation)
	require.EqualValues(t, nextCooldown.UnixNano(), snapshot.Recent[1].Offer.Rejected[0].CooldownUntil.UnixNano())
	stageRejected(13, 23, 106<<10, base.Add(3*time.Second), "cooling-down", nextCooldown)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 2)
	require.EqualValues(t, 2, snapshot.Recent[1].Aggregation.Count)
	require.EqualValues(t, 3, snapshot.Recent[1].Aggregation.FirstEventSequence)
	require.EqualValues(t, 4, snapshot.Recent[1].Aggregation.LastEventSequence)

	// Rejection reason change: low-yield-exhausted is a different semantic condition.
	stageRejected(14, 24, 107<<10, base.Add(4*time.Second), "low-yield-exhausted", time.Time{})
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 3)
	require.Equal(t, "low-yield-exhausted", snapshot.Recent[2].Offer.Rejected[0].Reason)
	require.EqualValues(t, 2, snapshot.Recent[1].Aggregation.Count)
	require.Nil(t, snapshot.Recent[2].Aggregation)

	// An actual action must stay complete and never merge, even with an otherwise identical
	// second action event.
	action := testAggregateRejectedOffer(15, 25, 108<<10, base.Add(5*time.Second), "low-yield-exhausted", time.Time{})
	action.Offer.DecisionKind = MemoryDirectorDecisionAction.String()
	action.Offer.ActionID = "action-1"
	action.Offer.PendingActionID = "action-1"
	action.Offer.DeadlineSignal = string(MemoryDirectorSignalReceipt)
	action.Offer.DecisionReason = "selected candidate dns-cache-1 (dns-cache-trim, owner dns-cache, generation 7) at level armed"
	action.ActionID = "action-1"
	observer.stage(action)
	observer.stage(action)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 5)
	for _, index := range []int{3, 4} {
		require.Equal(t, MemoryDiagnosticEventOffer, snapshot.Recent[index].Kind)
		require.Nil(t, snapshot.Recent[index].Aggregation, "an action event is never aggregated")
		require.NotNil(t, snapshot.Recent[index].Offer)
		require.Equal(t, MemoryDirectorDecisionAction.String(), snapshot.Recent[index].Offer.DecisionKind)
		require.Equal(t, "action-1", snapshot.Recent[index].Offer.ActionID)
		require.Equal(t, "action-1", snapshot.Recent[index].ActionID)
	}

	// A receipt-applied outcome is also non-aggregatable even if it has no ActionID.
	receipt := testAggregateNoCandidateOffer(16, 26, 108<<10, base.Add(6*time.Second), "armed", time.Second)
	receipt.Offer.ReceiptApplied = true
	receipt.Offer.Outcome = string(MemoryDirectorOutcomeSuccess)
	receipt.Offer.CreditedBytes = 4096
	observer.stage(receipt)
	observer.stage(receipt)
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 7)
	require.Nil(t, snapshot.Recent[5].Aggregation)
	require.Nil(t, snapshot.Recent[6].Aggregation)
	require.True(t, snapshot.Recent[5].Offer.ReceiptApplied)
	require.EqualValues(t, 4096, snapshot.Recent[5].Offer.CreditedBytes)

	// Key event kinds are individually retained, in order, and can never be merged.
	keyEvents := []MemoryDiagnosticEvent{
		{Kind: MemoryDiagnosticEventGCGate, At: base.Add(7 * time.Second), GCGate: &MemoryDiagnosticGCGate{At: base.Add(7 * time.Second), Gate: "shouldFreeOSMemory", Reason: "test"}},
		{Kind: MemoryDiagnosticEventGCRun, At: base.Add(8 * time.Second), GCRun: &MemoryDiagnosticGCRun{At: base.Add(8 * time.Second), Trigger: "idle", Mode: "forced", Executed: true}},
		{Kind: MemoryDiagnosticEventReclaim, At: base.Add(9 * time.Second), ActionID: "reclaim-action", Reclaim: &MemoryDiagnosticReclaim{At: base.Add(9 * time.Second), Kind: "idle", ActionID: "reclaim-action", Stage: "pools", Outcome: "failed"}},
		{Kind: MemoryDiagnosticEventRebound, At: base.Add(10 * time.Second), ActionID: "reclaim-action", Rebound: &MemoryDiagnosticRebound{Source: "director-retest", Event: "first-rise", ActionID: "reclaim-action", SampleAt: base.Add(10 * time.Second), FootprintBytes: 46 << 20, DeltaBytes: 1 << 20}},
	}
	beforeKeyEvents := len(observer.Snapshot().Recent)
	for _, keyEvent := range keyEvents {
		observer.stage(keyEvent)
		observer.stage(keyEvent)
	}
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, beforeKeyEvents+2*len(keyEvents))
	for index, keyEvent := range keyEvents {
		first := snapshot.Recent[beforeKeyEvents+2*index]
		second := snapshot.Recent[beforeKeyEvents+2*index+1]
		require.Equal(t, keyEvent.Kind, first.Kind)
		require.Equal(t, keyEvent.Kind, second.Kind)
		require.Nil(t, first.Aggregation)
		require.Nil(t, second.Aggregation)
		require.Equal(t, keyEvent.At, first.At)
		require.Equal(t, keyEvent.At, second.At)
		require.Equal(t, keyEvent.ActionID, second.ActionID)
	}
	require.Equal(t, "failed", snapshot.Recent[beforeKeyEvents+4].Reclaim.Outcome)
	require.Equal(t, "first-rise", snapshot.Recent[beforeKeyEvents+6].Rebound.Event)
}

func TestMemoryDiagnosticsAggregateRingEvictionAndBackpressureAccounting(t *testing.T) {
	t.Run("ring eviction accounts for represented raw observations", func(t *testing.T) {
		observer := newMemoryDiagnosticObserver(nil)
		base := time.Unix(2000000000, 0)
		for index := 0; index < memoryDiagnosticRingSize; index++ {
			observer.stage(testAggregateGateEvent(base.Add(time.Duration(index)*time.Second), index))
		}
		for index := 0; index < 5; index++ {
			observer.stage(testAggregateNoCandidateOffer(
				uint64(10+index), uint64(20+index), uint64(100+index)<<10,
				base.Add(time.Duration(100+index)*time.Second), "armed", time.Second,
			))
		}
		snapshot := observer.Snapshot()
		require.Len(t, snapshot.Recent, memoryDiagnosticRingSize)
		require.EqualValues(t, memoryDiagnosticRingSize+5, snapshot.Events)
		require.EqualValues(t, memoryDiagnosticRingSize+5, snapshot.EventSequence)
		require.EqualValues(t, 1, snapshot.RingEvicted)
		require.EqualValues(t, 1, snapshot.RingEvictedRawEvents)
		last := snapshot.Recent[len(snapshot.Recent)-1]
		require.Equal(t, MemoryDiagnosticEventOffer, last.Kind)
		require.NotNil(t, last.Aggregation)
		require.EqualValues(t, 5, last.Aggregation.Count)

		// The aggregate occupies one ring slot, but once evicted it contributes its Count to
		// RingEvictedRawEvents rather than pretending one observation was lost.
		for index := 0; index < memoryDiagnosticRingSize; index++ {
			observer.stage(testAggregateGateEvent(
				base.Add(time.Duration(200+index)*time.Second), 1000+index,
			))
		}
		snapshot = observer.Snapshot()
		require.Len(t, snapshot.Recent, memoryDiagnosticRingSize)
		require.EqualValues(t, 2*memoryDiagnosticRingSize+5, snapshot.Events)
		require.EqualValues(t, 2*memoryDiagnosticRingSize+5, snapshot.EventSequence)
		require.EqualValues(t, memoryDiagnosticRingSize+1, snapshot.RingEvicted)
		require.EqualValues(t, memoryDiagnosticRingSize+5, snapshot.RingEvictedRawEvents)
		for _, event := range snapshot.Recent {
			require.Equal(t, MemoryDiagnosticEventGCGate, event.Kind)
			require.Nil(t, event.Aggregation)
		}
	})

	t.Run("pending overflow counts aggregate observations and marks the aggregate", func(t *testing.T) {
		sink := &memoryDiagnosticCaptureSink{}
		observer := newMemoryDiagnosticObserver(sink)
		base := time.Unix(2000000000, 0)
		for index := 0; index < memoryDiagnosticPendingSize; index++ {
			observer.stage(testAggregateGateEvent(base.Add(time.Duration(index)*time.Second), index))
		}
		for index := 0; index < 5; index++ {
			observer.stage(testAggregateNoCandidateOffer(
				uint64(10+index), uint64(20+index), uint64(100+index)<<10,
				base.Add(time.Duration(100+index)*time.Second), "armed", time.Second,
			))
		}
		// This key event seals the five-offer aggregate and is itself queued after it. Both
		// fail to enter the already-full pending queue.
		observer.stage(testAggregateGateEvent(base.Add(200*time.Second), 999))

		snapshot := observer.Snapshot()
		require.EqualValues(t, 6, snapshot.DroppedPending, "five aggregated observations + the sealing gate")
		require.EqualValues(t, 2, snapshot.DroppedPendingRecords, "the aggregate is one record, the gate one more")
		require.EqualValues(t, 6, observer.DroppedPendingCount(), "the sink-visible loss count reflects raw observations")
		var aggregateEvent *MemoryDiagnosticEvent
		for index := range snapshot.Recent {
			if snapshot.Recent[index].Kind == MemoryDiagnosticEventOffer {
				aggregateEvent = &snapshot.Recent[index]
				break
			}
		}
		require.NotNil(t, aggregateEvent, "the aggregate must remain visible in the ring despite pending loss")
		require.NotNil(t, aggregateEvent.Aggregation)
		require.EqualValues(t, 5, aggregateEvent.Aggregation.Count)
		require.True(t, aggregateEvent.Aggregation.DeliveryDropped)
		require.EqualValues(t, memoryDiagnosticPendingSize+1, aggregateEvent.Aggregation.FirstEventSequence)
		require.EqualValues(t, memoryDiagnosticPendingSize+5, aggregateEvent.Aggregation.LastEventSequence)

		observer.flush()
		delivered := sink.take()
		require.Len(t, delivered, memoryDiagnosticPendingSize, "only the older queued events survived")
		for _, event := range delivered {
			require.Equal(t, MemoryDiagnosticEventGCGate, event.Kind)
		}
	})
}

func TestMemoryDiagnosticsAggregateSetSinkAndFinalize(t *testing.T) {
	base := time.Unix(2100000000, 0)
	observer := newMemoryDiagnosticObserver(nil)
	for index := 0; index < 3; index++ {
		observer.stage(testAggregateNoCandidateOffer(
			uint64(10+index), uint64(20+index), uint64(100+index)<<10,
			base.Add(time.Duration(index)*time.Second), "armed", time.Second,
		))
	}
	snapshot := observer.Snapshot()
	require.Len(t, snapshot.Recent, 1)
	require.EqualValues(t, 3, snapshot.Recent[0].Aggregation.Count)

	// Installing the first sink does not drop or prematurely seal the open aggregate; a later
	// equal Offer extends it and the eventual seal delivers the whole run to the new sink once.
	sink := &memoryDiagnosticCaptureSink{}
	observer.SetSink(sink)
	observer.flush()
	require.Empty(t, sink.take())
	observer.stage(testAggregateNoCandidateOffer(13, 23, 104<<10, base.Add(3*time.Second), "armed", 2*time.Second))
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 1)
	require.EqualValues(t, 4, snapshot.Recent[0].Aggregation.Count)
	observer.stage(testAggregateNoCandidateOffer(14, 24, 105<<10, base.Add(4*time.Second), "triggered", 3*time.Second))
	require.Empty(t, sink.take())
	observer.flush()
	delivered := sink.take()
	require.Len(t, delivered, 1)
	require.NotNil(t, delivered[0].Aggregation)
	require.EqualValues(t, 4, delivered[0].Aggregation.Count)
	require.EqualValues(t, 1, delivered[0].Aggregation.FirstEventSequence)
	require.EqualValues(t, 4, delivered[0].Aggregation.LastEventSequence)

	// A pending drop on sink replacement leaves the open aggregate in the ring. It is sealed
	// and delivered to the replacement sink once a changed Offer ends the run.
	second := &memoryDiagnosticCaptureSink{}
	observer.stage(testAggregateGateEvent(base.Add(5*time.Second), 1)) // seals the single triggered Offer
	observer.stage(testAggregateGateEvent(base.Add(6*time.Second), 2))
	observer.stage(testAggregateNoCandidateOffer(15, 25, 105<<10, base.Add(7*time.Second), "triggered", 4*time.Second))
	observer.stage(testAggregateNoCandidateOffer(16, 26, 106<<10, base.Add(8*time.Second), "triggered", 5*time.Second))
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, 5)
	require.EqualValues(t, 2, snapshot.Recent[4].Aggregation.Count)
	observer.SetSink(second)
	snapshot = observer.Snapshot()
	require.EqualValues(t, 3, snapshot.DroppedPending, "sealed triggered Offer + two gates")
	require.EqualValues(t, 3, snapshot.DroppedPendingRecords)
	require.Len(t, snapshot.Recent, 5, "the open aggregate and ring were not cleared by SetSink")
	require.EqualValues(t, 2, snapshot.Recent[4].Aggregation.Count)
	observer.flush()
	require.Empty(t, sink.take())
	require.Empty(t, second.take())
	observer.stage(testAggregateNoCandidateOffer(17, 27, 107<<10, base.Add(9*time.Second), "armed", 6*time.Second))
	observer.flush()
	delivered = second.take()
	require.Len(t, delivered, 1)
	require.NotNil(t, delivered[0].Aggregation)
	require.EqualValues(t, 2, delivered[0].Aggregation.Count)
	require.Equal(t, "triggered", delivered[0].Offer.State)

	// Finalize seals the trailing single Offer too and flushes immediately; a later equal Offer
	// does not merge across the finalize boundary.
	before := len(observer.Snapshot().Recent)
	observer.Finalize()
	delivered = second.take()
	require.Len(t, delivered, 1, "the single trailing Offer is sealed and delivered by Finalize")
	require.Equal(t, "armed", delivered[0].Offer.State)
	require.Nil(t, delivered[0].Aggregation)
	require.Equal(t, before, len(observer.Snapshot().Recent))
	observer.stage(testAggregateNoCandidateOffer(18, 28, 108<<10, base.Add(10*time.Second), "armed", 7*time.Second))
	snapshot = observer.Snapshot()
	require.Len(t, snapshot.Recent, before+1)
	require.Nil(t, snapshot.Recent[before].Aggregation)
}
