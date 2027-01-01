package oomkiller

// Additive wiring helpers for the read-only memory diagnostics. The actual call sites live in
// timer.go / memory_director_wiring.go; nothing here makes a scheduling decision.

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
)

func (t *adaptiveTimer) memoryDiagnosticsEnabled() bool {
	return t.diagnostics.Load() != nil
}

// memoryDiagnosticActionBaseline is frozen by the executor at actual action completion. It
// carries the observation generation and the sequence watermark allocated at that instant.
// A rebound watch may start only from a strictly newer valid poll of this same generation;
// neither processing time nor the generation observed later at consumption is evidence.
type memoryDiagnosticActionBaseline struct {
	ActionID       string
	FootprintBytes uint64
	At             time.Time
	Generation     uint64
	Watermark      uint64
	// InvalidReason is set when the completion did not carry a valid measured afterBytes.
	// Such a completion never becomes a rebound watch baseline.
	InvalidReason string
}

// memoryDirectorDNSGeneration is written by poll under t.access but also read by an executor
// while it holds only releaseAccess. Every production access goes through these atomic helpers;
// the field stays uint64 so existing fixtures can initialize it directly before any concurrency.
func (t *adaptiveTimer) currentMemoryDirectorDNSGeneration() uint64 {
	return atomic.LoadUint64(&t.memoryDirectorDNSGeneration)
}

func (t *adaptiveTimer) advanceMemoryDirectorDNSGeneration() {
	atomic.AddUint64(&t.memoryDirectorDNSGeneration, 1)
}

// stageMemoryDiagnostic records a frozen event in the bounded feed. Called with t.access or
// releaseAccess held: it only takes the observer's leaf mutex and never calls the sink.
func (t *adaptiveTimer) stageMemoryDiagnostic(event MemoryDiagnosticEvent) {
	if event.ActionID == "" && (event.Kind == MemoryDiagnosticEventGCGate || event.Kind == MemoryDiagnosticEventGCRun) {
		if current := t.memoryDiagnosticCurrentAction.Load(); current != nil {
			event.ActionID, _ = current.(string)
		}
	}
	observer := t.diagnostics.Load()
	var invalidClosure *MemoryDiagnosticEvent
	if observer != nil && event.Kind == MemoryDiagnosticEventReclaim && event.ActionID != "" && event.Reclaim != nil &&
		event.Reclaim.Stage != "" && event.Reclaim.Stage != "none" {
		invalidReason := ""
		if !event.Reclaim.Measured {
			invalidReason = "action-end-unmeasured"
		} else if event.Reclaim.AfterBytes == 0 {
			invalidReason = "action-end-invalid-baseline"
		}
		// Handoff to the poll's generic rebound watch without taking t.access. The text-only
		// baseline is the executor's own afterBytes; the next valid poll compares its sample.
		baseline := &memoryDiagnosticActionBaseline{
			ActionID: event.ActionID, FootprintBytes: event.Reclaim.AfterBytes, At: event.Reclaim.At,
			Generation: t.currentMemoryDirectorDNSGeneration(), Watermark: t.observationSeq.Load(),
			InvalidReason: invalidReason,
		}
		if prior := t.pendingActionRebound.Swap(baseline); prior != nil && prior.InvalidReason == "" &&
			(prior.ActionID != baseline.ActionID || invalidReason != "") {
			// A newer completion replaced a baseline that never had a strictly newer valid
			// poll. Preserve a readable closure instead of silently overwriting the first action.
			observer.stage(MemoryDiagnosticEvent{
				Kind: MemoryDiagnosticEventRebound, At: prior.At, ActionID: prior.ActionID,
				InstanceID: t.memoryDirectorInstanceID, LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
				Generation: prior.Generation, GenerationKnown: true, Rebound: &MemoryDiagnosticRebound{
					Source: "action-end", Event: "closed", BaseSource: "executor-afterBytes",
					ActionID: prior.ActionID, Generation: prior.Generation, SampleAt: prior.At,
					BaseFootprintBytes: prior.FootprintBytes, FootprintBytes: prior.FootprintBytes,
					Closed: true, CloseReason: "superseded-before-valid-sample",
				},
			})
		}
		if invalidReason != "" {
			// A completion without a valid measured baseline is an explicit, closed result:
			// never derive a delta from zero and never let the next valid sample become a rise.
			at := event.At
			if at.IsZero() {
				at = event.Reclaim.At
			}
			invalidClosure = &MemoryDiagnosticEvent{
				Kind: MemoryDiagnosticEventRebound, At: at, ActionID: event.ActionID,
				InstanceID: t.memoryDirectorInstanceID, LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
				Generation: baseline.Generation, GenerationKnown: true,
				Rebound: &MemoryDiagnosticRebound{
					Source: "action-end", Event: "closed", BaseSource: "executor-afterBytes",
					ActionID: baseline.ActionID, Generation: baseline.Generation, SampleAt: event.Reclaim.At,
					BaseFootprintBytes: baseline.FootprintBytes, FootprintBytes: baseline.FootprintBytes,
					DeltaBytes: 0, Closed: true, CloseReason: invalidReason,
				},
			}
		}
	}
	if observer != nil {
		observer.stage(event)
		if invalidClosure != nil {
			observer.stage(*invalidClosure)
		}
	}
}

// newMemoryDiagnosticReclaimID allocates identity for an action that has no director ActionID
// (ordinary idle, pressure, crisis, explicit post-close). It is allocated only when diagnostics
// are enabled, so the default-off path keeps its original allocations and behaviour.
func (t *adaptiveTimer) newMemoryDiagnosticReclaimID(kind string) string {
	sequence := t.memoryDiagnosticReclaimSeq.Add(1)
	instance := t.memoryDirectorInstanceID
	if instance == 0 {
		// Timers outside the NetworkExtension policy never call memoryDirectorEnsureInstanceLocked.
		// Allocate the same per-timer identity from the shared sequence so a reload/new instance
		// cannot collide with the old timer's sequence restarted at one.
		instance = t.memoryDiagnosticInstanceID.Load()
		if instance == 0 {
			candidate := memoryDirectorInstanceSequence.Add(1)
			if t.memoryDiagnosticInstanceID.CompareAndSwap(0, candidate) {
				instance = candidate
			} else {
				instance = t.memoryDiagnosticInstanceID.Load()
			}
		}
	}
	return fmt.Sprintf("reclaim-%s-i%06d-%06d", kind, instance, sequence)
}

func (t *adaptiveTimer) reclaimDiagnosticActionID(request *reclaimRequest, kind string) string {
	if request != nil && request.directorAction.ActionID != "" {
		return request.directorAction.ActionID
	}
	return t.newMemoryDiagnosticReclaimID(kind)
}

// enterReclaimDiagnosticAction makes the identity visible to GC gate/run events staged while
// this actual action runs. The returned function restores the caller context for nested
// continuations (a post-close continuation may run inside a crisis pass).
func (t *adaptiveTimer) enterReclaimDiagnosticAction(actionID string) func() {
	if !t.memoryDiagnosticsEnabled() || actionID == "" {
		return func() {}
	}
	previous := t.memoryDiagnosticCurrentAction.Swap(actionID)
	return func() {
		if previous == nil {
			t.memoryDiagnosticCurrentAction.Store("")
			return
		}
		t.memoryDiagnosticCurrentAction.Store(previous)
	}
}

// flushMemoryDiagnostics delivers staged events to the optional sink. Callers MUST have released
// t.access/releaseAccess first (poll after unlock, executor after the releaseAccess.Unlock).
func (t *adaptiveTimer) flushMemoryDiagnostics() {
	if observer := t.diagnostics.Load(); observer != nil {
		observer.flush()
	}
}

// memoryDirectorGateConditionNames is the evaluation order of the real candidate-offer gate.
// Conditions after the first blocker are recorded Evaluated=false, never as false-valued.
var memoryDirectorGateConditionNames = []string{
	"policy-network-extension",
	"state-armed-or-triggered",
	"not-trigger-edge",
	"queue-free",
	"no-other-reclaim-inflight",
	"no-post-close-obligation",
	"release-interval-elapsed",
	"idle-cooldown-elapsed-or-exception",
}

// memoryDirectorGateEvaluateLocked is the ONE implementation of the candidate-offer gate. It is
// the same predicate chain as the historical boolean gate, in the same order and with the same
// short circuit; attempt != nil only adds frozen observations of the steps actually evaluated.
// The gate itself is never called twice to build a record.
func (t *adaptiveTimer) memoryDirectorGateEvaluateLocked(state pressureState, triggered bool, now time.Time, allowReceiptContinuation bool, attempt *MemoryDiagnosticGateAttempt) bool {
	record := attempt != nil
	if record {
		*attempt = MemoryDiagnosticGateAttempt{AllowReceiptContinuation: allowReceiptContinuation}
	}
	condition := func(name string, blocked bool, detail string) {
		if !record {
			return
		}
		attempt.Conditions = append(attempt.Conditions, MemoryDiagnosticCondition{
			Name: name, Evaluated: true, Blocked: blocked, Detail: detail,
		})
	}
	deny := func(index int, name string) bool {
		if record {
			attempt.BlockedBy = name
			for _, later := range memoryDirectorGateConditionNames[index+1:] {
				attempt.Conditions = append(attempt.Conditions, MemoryDiagnosticCondition{Name: later, Evaluated: false})
			}
		}
		return false
	}

	// detail is an argument to condition, so it is evaluated before the closure can see
	// record == false. Every detail string (concatenation, String(), fmt.Sprintf, time
	// formatting) is therefore built only inside an `if record` block: with diagnostics off
	// (attempt == nil, the hot path) the gate is pure predicates with no text formatting.
	if t.policyMode != policyModeNetworkExtension {
		if record {
			condition("policy-network-extension", true, "policyMode="+t.policyMode.String())
		}
		return deny(0, "policy-network-extension")
	}
	if record {
		condition("policy-network-extension", false, "policyMode="+t.policyMode.String())
	}

	// DNS/TUN owner candidates are permitted from Armed (>=30 MiB) upward; Flow and the
	// other destructive kinds remain Critical-only in the permission table and are filtered by
	// the planner/candidate construction. The ordinary gate is evaluated separately with a
	// synthetic eligible state because its Normal-band permission is evidence-driven.
	if state != pressureStateArmed && state != pressureStateTriggered {
		if record {
			condition("state-armed-or-triggered", true, "state="+state.String())
		}
		return deny(1, "state-armed-or-triggered")
	}
	if record {
		condition("state-armed-or-triggered", false, "state="+state.String())
	}

	if triggered {
		if record {
			condition("not-trigger-edge", true, "triggered=true (this poll is the Triggered edge; the crisis pass owns it)")
		}
		return deny(2, "not-trigger-edge")
	}
	if record {
		condition("not-trigger-edge", false, "triggered=false")
	}

	if t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone {
		if record {
			condition("queue-free", true, fmt.Sprintf("pendingReclaim=%t inFlightReclaim=%s", t.pendingReclaim != nil, reclaimKindName(t.inFlightReclaim)))
		}
		return deny(3, "queue-free")
	}
	if record {
		condition("queue-free", false, fmt.Sprintf("pendingReclaim=false inFlightReclaim=%s", reclaimKindName(t.inFlightReclaim)))
	}

	if t.crisisInFlight || t.pressureInFlight || t.idleInFlight || t.postCloseInFlight {
		if record {
			condition("no-other-reclaim-inflight", true, fmt.Sprintf("crisis=%t pressure=%t idle=%t postClose=%t",
				t.crisisInFlight, t.pressureInFlight, t.idleInFlight, t.postCloseInFlight))
		}
		return deny(4, "no-other-reclaim-inflight")
	}
	if record {
		condition("no-other-reclaim-inflight", false, "crisis=false pressure=false idle=false postClose=false")
	}

	if t.postCloseRequested || t.postCloseResume != nil || len(t.postCloseLateObservations) > 0 {
		if record {
			condition("no-post-close-obligation", true, fmt.Sprintf("requested=%t resume=%t lateObservations=%d",
				t.postCloseRequested, t.postCloseResume != nil, len(t.postCloseLateObservations)))
		}
		return deny(5, "no-post-close-obligation")
	}
	if record {
		condition("no-post-close-obligation", false, "requested=false resume=false lateObservations=0")
	}

	releaseInterval := t.ordinaryReleaseInterval()
	elapsed := now.Sub(t.lastRelease)
	if elapsed < releaseInterval {
		if record {
			condition("release-interval-elapsed", true, fmt.Sprintf("elapsed=%s required=%s", elapsed, releaseInterval))
		}
		return deny(6, "release-interval-elapsed")
	}
	if record {
		condition("release-interval-elapsed", false, fmt.Sprintf("elapsed=%s required=%s", elapsed, releaseInterval))
	}

	// The Director waits for the CRISIS completion cooldown only. idleCooldownUntil is the
	// legacy idle ladder's self-repeat cooldown: a legacy idle low-yield pass renews it for 30s
	// to stop that ladder repeating, and it must not also renew this gate (a repeated drop
	// could otherwise keep the Director shut out indefinitely). The legacy path keeps its own
	// cooldown check in idleOpportunityLocked; the Director's own candidate cooldowns remain in
	// the planner. Leaving Triggered or a new crisis clears memoryDirectorCrisisCooldownUntil.
	if now.Before(t.memoryDirectorCrisisCooldownUntil) {
		crisisCooldownActive := t.memoryDirectorCrisisCompleted && t.memoryDirectorCrisisBaselineValid
		rebound := crisisCooldownActive && t.memoryDirectorCrisisRebound
		receiptContinuation := crisisCooldownActive && allowReceiptContinuation
		if record {
			attempt.CooldownExceptionChecked = true
			attempt.SameCrisisCooldown = crisisCooldownActive
			attempt.CrisisRebound = rebound
			attempt.ReceiptContinuation = receiptContinuation
			detail := fmt.Sprintf("crisisCooldownUntil=%s remaining=%s crisisCooldownActive=%t crisisRebound=%t allowReceiptContinuation=%t receiptContinuation=%t legacyIdleCooldownUntil=%s legacyIdleCooldownIgnored=true",
				t.memoryDirectorCrisisCooldownUntil.UTC().Format(time.RFC3339Nano), t.memoryDirectorCrisisCooldownUntil.Sub(now),
				crisisCooldownActive, rebound, allowReceiptContinuation, receiptContinuation,
				t.idleCooldownUntil.UTC().Format(time.RFC3339Nano))
			if !rebound && !receiptContinuation {
				condition("idle-cooldown-elapsed-or-exception", true, detail)
				return deny(7, "idle-cooldown-elapsed-or-exception")
			}
			condition("idle-cooldown-elapsed-or-exception", false, detail)
		} else if !rebound && !receiptContinuation {
			return deny(7, "idle-cooldown-elapsed-or-exception")
		}
	} else if record {
		condition("idle-cooldown-elapsed-or-exception", false, fmt.Sprintf("crisisCooldownUntil=%s remaining=%s (no active crisis cooldown; exception not evaluated); legacyIdleCooldownUntil=%s legacyIdleCooldownIgnored=true",
			t.memoryDirectorCrisisCooldownUntil.UTC().Format(time.RFC3339Nano), t.memoryDirectorCrisisCooldownUntil.Sub(now),
			t.idleCooldownUntil.UTC().Format(time.RFC3339Nano)))
	}

	if record {
		attempt.Allowed = true
	}
	return true
}

// memoryDiagnosticGateContextLocked freezes the policy context around the real gate. It only
// reads fields; it never calls the gate predicate again.
func (t *adaptiveTimer) memoryDiagnosticGateContextLocked(now time.Time, triggered bool, ownerReceiptContinuation bool) *MemoryDiagnosticGateContext {
	return &MemoryDiagnosticGateContext{
		PolicyMode:              t.policyMode.String(),
		State:                   t.state.String(),
		Triggered:               triggered,
		LastRelease:             t.lastRelease,
		ReleaseElapsed:          int64(now.Sub(t.lastRelease)),
		ReleaseInterval:         int64(t.ordinaryReleaseInterval()),
		IdleCooldownUntil:       t.idleCooldownUntil,
		IdleCooldownRemaining:   int64(t.idleCooldownUntil.Sub(now)),
		CrisisCompleted:         t.memoryDirectorCrisisCompleted,
		CrisisBaselineValid:     t.memoryDirectorCrisisBaselineValid,
		CrisisRebound:           t.memoryDirectorCrisisRebound,
		CrisisBaselineBytes:     t.memoryDirectorCrisisBaselineUsage,
		CrisisLastBytes:         t.memoryDirectorCrisisLastUsage,
		CrisisCompletedSequence: t.memoryDirectorCrisisCompletedSeq,
		CrisisCooldownUntil:     t.memoryDirectorCrisisCooldownUntil,
		// The field name is kept for readers of the diagnostic JSON. It now says the Director's
		// own crisis cooldown is active at this observation, not that the legacy idle deadline
		// happens to equal the crisis deadline (those two are independent by design).
		SameCrisisCooldown:        now.Before(t.memoryDirectorCrisisCooldownUntil) && t.memoryDirectorCrisisCompleted && t.memoryDirectorCrisisBaselineValid,
		PendingReclaim:            t.pendingReclaim != nil,
		InFlightReclaim:           reclaimKindName(t.inFlightReclaim),
		CrisisInFlight:            t.crisisInFlight,
		PressureInFlight:          t.pressureInFlight,
		IdleInFlight:              t.idleInFlight,
		PostCloseInFlight:         t.postCloseInFlight,
		PostCloseRequested:        t.postCloseRequested,
		PostCloseResume:           t.postCloseResume != nil,
		PostCloseLateObservations: len(t.postCloseLateObservations),
		OwnerReceiptContinuation:  ownerReceiptContinuation,
	}
}

// memoryDiagnosticOfferPreconditions is the ordered record of the outer candidate-offer
// preconditions. It takes the already-evaluated booleans (not a second gate evaluation).
// detailsSampled=false records that the poll deliberately skipped the detailed DNS/TUN/flow
// owner reads (executor busy, gate closed, or a state that cannot offer); that is NOT an
// owner-unavailable or no-candidate result.
func memoryDiagnosticOfferPreconditions(known bool, detailsSampled bool, flowCandidatesWithheld bool, flowRetestClear bool) []MemoryDiagnosticCondition {
	out := make([]MemoryDiagnosticCondition, 0, 4)
	out = append(out, MemoryDiagnosticCondition{
		Name: "sample-known", Evaluated: true, Blocked: !known,
		Detail: fmt.Sprintf("known=%t", known),
	})
	if !known {
		out = append(out,
			MemoryDiagnosticCondition{Name: "director-details-sampled", Evaluated: false},
			MemoryDiagnosticCondition{Name: "flow-candidate-offer", Evaluated: false},
			MemoryDiagnosticCondition{Name: "flow-retest-pending", Evaluated: false},
		)
		return out
	}
	out = append(out, MemoryDiagnosticCondition{
		Name: "director-details-sampled", Evaluated: true, Blocked: !detailsSampled,
		Detail: fmt.Sprintf("detailsSampled=%t", detailsSampled),
	})
	if !detailsSampled {
		return out
	}
	out = append(out, MemoryDiagnosticCondition{
		Name: "flow-candidate-offer", Evaluated: true, Blocked: flowCandidatesWithheld,
		Detail: fmt.Sprintf("flowReturnPendingWithholdsFlowCandidatesOnly=%t", flowCandidatesWithheld),
	})
	out = append(out, MemoryDiagnosticCondition{
		Name: "flow-retest-pending", Evaluated: true, Blocked: !flowRetestClear,
		Detail: fmt.Sprintf("flowRetestPendingClear=%t", flowRetestClear),
	})
	return out
}

// evaluateFreeOSMemoryGate is the ONE implementation of shouldFreeOSMemory. The historical
// non-iOS path keeps the armed short circuit. A bound iOS fuse must enforce the 2 MiB
// runtime-reclaimable floor even at/above Armed: that line alone is not evidence that an
// ordinary collection has anything to return. Emergency pressure GC has its own gate.
func (t *adaptiveTimer) evaluateFreeOSMemoryGate(sample memorySample, trigger string) (bool, *MemoryDiagnosticGCGate) {
	policy := t.currentIOSMemoryFusePolicy()
	requireFloor := policy.active
	atArmed := t.atOrAboveArmedWithThresholds(sample, policy.thresholds)
	if !t.memoryDiagnosticsEnabled() {
		if atArmed && !requireFloor {
			return true, nil
		}
		reclaimable := readRuntimeReclaimableBytes()
		if t.runtimeReclaimable != nil {
			reclaimable = t.runtimeReclaimable()
		}
		return reclaimable >= policy.ordinaryGCBenefitFloor(), nil
	}
	benefitFloor := policy.ordinaryGCBenefitFloor()
	gate := &MemoryDiagnosticGCGate{
		At:                t.clockNow(),
		Trigger:           trigger,
		Gate:              "shouldFreeOSMemory",
		SampleKnown:       !sample.footprintUnavailable,
		SampleUsageBytes:  sample.usage,
		BenefitFloorBytes: benefitFloor,
	}
	if atArmed && !requireFloor {
		gate.ArmedCheckEvaluated = true
		gate.AtArmed = true
		gate.Conditions = append(gate.Conditions,
			MemoryDiagnosticCondition{Name: "at-or-above-armed", Evaluated: true, Detail: "armed=true"},
			MemoryDiagnosticCondition{Name: "runtime-reclaimable", Evaluated: false, Detail: "short-circuited: armed path does not read free spans"},
		)
		gate.ShouldRun = true
		gate.Reason = "at-or-above-armed"
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{Kind: MemoryDiagnosticEventGCGate, At: gate.At, GCGate: gate})
		return true, gate
	}
	gate.ArmedCheckEvaluated = true
	gate.AtArmed = atArmed
	armedDetail := "armed=false"
	if atArmed {
		armedDetail = "armed=true; bound iOS ordinary reclaim still requires runtime-reclaimable at the floor"
	}
	gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "at-or-above-armed", Evaluated: true, Detail: armedDetail})
	reclaimable := readRuntimeReclaimableBytes()
	if t.runtimeReclaimable != nil {
		reclaimable = t.runtimeReclaimable()
	}
	gate.ReclaimableEvaluated = true
	gate.ReclaimableKnown = true
	gate.ReclaimableBytes = reclaimable
	allowed := reclaimable >= benefitFloor
	gate.ShouldRun = allowed
	if allowed {
		gate.Reason = "runtime-reclaimable-at-or-above-floor"
		gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "runtime-reclaimable", Evaluated: true, Detail: fmt.Sprintf("read=%d floor=%d", reclaimable, benefitFloor)})
	} else {
		gate.Reason = "runtime-reclaimable-below-floor"
		if !atArmed {
			gate.Reason = "below-armed-and-runtime-reclaimable-below-floor"
		}
		gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "runtime-reclaimable", Evaluated: true, Blocked: true, Detail: fmt.Sprintf("read=%d floor=%d", reclaimable, benefitFloor)})
	}
	t.stageMemoryDiagnostic(MemoryDiagnosticEvent{Kind: MemoryDiagnosticEventGCGate, At: gate.At, GCGate: gate})
	return allowed, gate
}

// shouldFreeOSMemory keeps its historical signature; production call sites use
// evaluateFreeOSMemoryGate with their trigger name so the GC gate event can name its source.
func (t *adaptiveTimer) shouldFreeOSMemory(sample memorySample) bool {
	return t.shouldFreeOSMemoryFor(sample, "")
}

func (t *adaptiveTimer) shouldFreeOSMemoryFor(sample memorySample, trigger string) bool {
	allowed, _ := t.evaluateFreeOSMemoryGate(sample, trigger)
	return allowed
}

// shouldForcePressureGCObserved is the ONE implementation of shouldForcePressureGC. When gate is
// non-nil it records the values the gate itself read in this call (including the missing-retry
// branch that mutates the ledger); the gate is never invoked again for the record.
func (t *adaptiveTimer) shouldForcePressureGCObserved(gate *MemoryDiagnosticGCGate) (collect bool, runtimeReclaimable uint64) {
	runtimeReclaimable = t.runtimeReclaimableNow()
	t.access.Lock()
	limited := t.pressureGCNoYield >= pressureGCMaxNoYield
	consumed := t.pressureGCRuntimeConsumed
	retryPending := t.pressureGCMissingRetryPending
	if gate != nil {
		gate.BenefitFloorBytes = defaultIdleBenefitFloor
		gate.SampleKnown = true
		gate.ReclaimableEvaluated = true
		gate.ReclaimableKnown = true
		gate.ReclaimableBytes = runtimeReclaimable
		gate.Limited = limited
		gate.ConsumedBytes = consumed
		gate.MissingRetryPendingBefore = retryPending
		gate.MissingRetryLimit = pressureGCMaxMissingRetry
		gate.NoYieldBefore = t.pressureGCNoYield
		gate.NoYieldLimit = pressureGCMaxNoYield
	}
	if limited && retryPending {
		t.pressureGCMissingRetryPending = false
		t.pressureGCMissingRetryUsed++
		t.access.Unlock()
		if gate != nil {
			gate.ShouldRun = true
			gate.Reason = "missing-retry"
			gate.MissingRetryUsedThisCall = true
			gate.Conditions = append(gate.Conditions,
				MemoryDiagnosticCondition{Name: "no-yield-limit-reached", Evaluated: true, Detail: "strikes at limit"},
				MemoryDiagnosticCondition{Name: "missing-retry-pending", Evaluated: true, Detail: "bounded missing-evidence retry consumed"},
				MemoryDiagnosticCondition{Name: "runtime-reclaimable-at-floor", Evaluated: false},
				MemoryDiagnosticCondition{Name: "runtime-reclaimable-above-consumed", Evaluated: false},
			)
		}
		return true, runtimeReclaimable
	}
	t.access.Unlock()
	if !limited {
		if gate != nil {
			gate.ShouldRun = true
			gate.Reason = "first-emergency"
			gate.Conditions = append(gate.Conditions,
				MemoryDiagnosticCondition{Name: "no-yield-limit-reached", Evaluated: true, Detail: "below no-yield limit: first emergency allowed"},
				MemoryDiagnosticCondition{Name: "missing-retry-pending", Evaluated: false},
				MemoryDiagnosticCondition{Name: "runtime-reclaimable-at-floor", Evaluated: false},
				MemoryDiagnosticCondition{Name: "runtime-reclaimable-above-consumed", Evaluated: false},
			)
		}
		return true, runtimeReclaimable
	}
	if gate != nil {
		gate.Conditions = append(gate.Conditions,
			MemoryDiagnosticCondition{Name: "no-yield-limit-reached", Evaluated: true, Detail: "strikes at limit"},
			MemoryDiagnosticCondition{Name: "missing-retry-pending", Evaluated: true, Detail: fmt.Sprintf("pending=%t", retryPending)},
		)
	}
	if runtimeReclaimable < defaultIdleBenefitFloor {
		if gate != nil {
			gate.ShouldRun = false
			gate.Reason = "runtime-reclaimable-below-floor"
			gate.Conditions = append(gate.Conditions,
				MemoryDiagnosticCondition{Name: "runtime-reclaimable-at-floor", Evaluated: true, Blocked: true, Detail: fmt.Sprintf("read=%d floor=%d", runtimeReclaimable, defaultIdleBenefitFloor)},
				MemoryDiagnosticCondition{Name: "runtime-reclaimable-above-consumed", Evaluated: false},
			)
		}
		return false, runtimeReclaimable
	}
	// The gate records this branch separately from the < floor branch, although the historical
	// bool returned the same false: at floor but no new bytes above the consumed high-water.
	if gate != nil {
		gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "runtime-reclaimable-at-floor", Evaluated: true, Detail: fmt.Sprintf("read=%d floor=%d", runtimeReclaimable, defaultIdleBenefitFloor)})
	}
	if runtimeReclaimable < consumed {
		if gate != nil {
			gate.ShouldRun = false
			gate.Reason = "runtime-reclaimable-below-consumed"
			gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "runtime-reclaimable-above-consumed", Evaluated: true, Blocked: true, Detail: fmt.Sprintf("read=%d consumed=%d", runtimeReclaimable, consumed)})
		}
		return false, runtimeReclaimable
	}
	allowed := runtimeReclaimable-consumed >= defaultIdleBenefitFloor
	if gate != nil {
		gate.ShouldRun = allowed
		if allowed {
			gate.Reason = "new-reclaimable-pages"
			gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "runtime-reclaimable-above-consumed", Evaluated: true, Detail: fmt.Sprintf("read=%d consumed=%d delta=%d floor=%d", runtimeReclaimable, consumed, runtimeReclaimable-consumed, defaultIdleBenefitFloor)})
		} else {
			gate.Reason = "new-reclaimable-below-floor"
			gate.Conditions = append(gate.Conditions, MemoryDiagnosticCondition{Name: "runtime-reclaimable-above-consumed", Evaluated: true, Blocked: true, Detail: fmt.Sprintf("read=%d consumed=%d delta=%d floor=%d", runtimeReclaimable, consumed, runtimeReclaimable-consumed, defaultIdleBenefitFloor)})
		}
	}
	return allowed, runtimeReclaimable
}

// shouldForcePressureGC keeps its historical signature for existing callers/tests.
func (t *adaptiveTimer) shouldForcePressureGC() (collect bool, runtimeReclaimable uint64) {
	return t.shouldForcePressureGCObserved(nil)
}

// memoryDiagnosticReclaimTrace collects the actual steps of ONE reclaim action for the additive
// event. It is nil when diagnostics are off; all helpers are nil-safe.
type memoryDiagnosticReclaimTrace struct {
	variant    string
	actionID   string
	steps      []MemoryDiagnosticReclaimStep
	stopReason string
	outcome    string
	gcGate     *MemoryDiagnosticGCGate
}

func (trace *memoryDiagnosticReclaimTrace) add(step MemoryDiagnosticReclaimStep) {
	if trace == nil {
		return
	}
	trace.steps = append(trace.steps, step)
}

func (trace *memoryDiagnosticReclaimTrace) gateReason() string {
	if trace == nil || trace.gcGate == nil {
		return ""
	}
	return trace.gcGate.Reason
}

// stageReclaimAttempt records a real attempt that the legacy reclaim observer does not store at
// all (for example a quiet runtime gate denial that abandons its zero-idle episode). It is only
// emitted when diagnostics were enabled for this pass (trace != nil).
func (t *adaptiveTimer) stageReclaimAttempt(kind string, trace *memoryDiagnosticReclaimTrace, before footprintReading) {
	if trace == nil || !t.memoryDiagnosticsEnabled() {
		return
	}
	now := t.clockNow()
	reclaim := &MemoryDiagnosticReclaim{
		At:          now,
		Kind:        kind,
		Variant:     trace.variant,
		ActionID:    trace.actionID,
		Source:      "service/oomkiller",
		Stage:       "none",
		BeforeBytes: before.bytes,
		Measured:    false,
		Mode:        t.policyMode.String(),
		Outcome:     trace.outcome,
		StopReason:  trace.stopReason,
		Steps:       trace.steps,
		GCGate:      trace.gcGate,
	}
	t.stageMemoryDiagnostic(MemoryDiagnosticEvent{Kind: MemoryDiagnosticEventReclaim, At: now, ActionID: trace.actionID, Reclaim: reclaim})
}

// memoryDiagnosticReboundWatch is a read-only post-retest observer for the most recent director
// action. It never feeds a decision: it only compares later samples to the exact observation
// sequence that carried the receipt retest, so an older poll, a late receipt or a same-millisecond
// action cannot borrow a newer sequence.
type memoryDiagnosticReboundWatch struct {
	active              bool
	source              string
	actionID            string
	generation          uint64
	baseSequence        uint64
	baseFootprint       uint64
	firstSequence       uint64
	firstFootprint      uint64
	maxFootprint        uint64
	samplesAfterBase    uint64
	instanceID          uint64
	lifecycleGeneration uint64
	lastSequence        uint64
	lastActionAt        time.Time
}

// memoryDiagnosticObserveReboundLocked updates the watch with this poll's already-ordered
// observation. It is called under t.access after Next returned the final decision.
func (t *adaptiveTimer) memoryDiagnosticObserveReboundLocked(obs MemoryDirectorObs, sequence uint64, decision MemoryDirectorDecision, now time.Time) {
	if !t.memoryDiagnosticsEnabled() {
		t.memoryDiagnosticReboundWatch = memoryDiagnosticReboundWatch{}
		t.memoryDiagnosticActionReboundWatch = memoryDiagnosticReboundWatch{}
		t.pendingActionRebound.Store(nil)
		return
	}
	t.memoryDiagnosticObserveActionReboundLocked(obs, sequence, now)
	watch := &t.memoryDiagnosticReboundWatch
	build := func(event string, footprint uint64, closed bool, reason string) *MemoryDiagnosticRebound {
		source := watch.source
		if source == "" {
			source = "director-retest"
		}
		baseSource := "retest-observation"
		if source == "action-end" {
			baseSource = "executor-afterBytes"
		}
		rebound := &MemoryDiagnosticRebound{
			Source:                  source,
			Event:                   event,
			BaseSource:              baseSource,
			ActionID:                watch.actionID,
			ObservationSequence:     sequence,
			Generation:              watch.generation,
			SampleAt:                now,
			BaseObservationSequence: watch.baseSequence,
			BaseFootprintBytes:      watch.baseFootprint,
			FootprintBytes:          footprint,
			DeltaBytes:              int64(footprint) - int64(watch.baseFootprint),
			FirstReboundSequence:    watch.firstSequence,
			FirstReboundFootprint:   watch.firstFootprint,
			MaxFootprintBytes:       watch.maxFootprint,
			SamplesAfterBase:        watch.samplesAfterBase,
			Closed:                  closed,
			CloseReason:             reason,
		}
		return rebound
	}
	stage := func(rebound *MemoryDiagnosticRebound) {
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind:                     MemoryDiagnosticEventRebound,
			At:                       now,
			InstanceID:               watch.instanceID,
			LifecycleGeneration:      watch.lifecycleGeneration,
			Generation:               watch.generation,
			GenerationKnown:          true,
			ObservationSequence:      sequence,
			ObservationSequenceKnown: true,
			ActionID:                 watch.actionID,
			Rebound:                  rebound,
		})
	}
	closeWatch := func(reason string, footprint uint64) {
		if !watch.active {
			return
		}
		stage(build("closed", footprint, true, reason))
		*watch = memoryDiagnosticReboundWatch{}
	}

	if watch.active && (obs.Generation != watch.generation || !obs.Known || obs.Level == resourceguard.LevelNormal) {
		reason := "sample-unknown"
		if obs.Generation != watch.generation {
			reason = "generation-changed"
		} else if obs.Known && obs.Level == resourceguard.LevelNormal {
			reason = "level-normal"
		}
		closeWatch(reason, obs.FootprintBytes)
	}
	if decision.ReceiptApplied && decision.Retest != nil && decision.Retest.Known && obs.Known && obs.Level != resourceguard.LevelNormal {
		if watch.active && watch.actionID != decision.Retest.ActionID {
			closeWatch("new-receipt", obs.FootprintBytes)
		}
		*watch = memoryDiagnosticReboundWatch{
			active:              true,
			actionID:            decision.Retest.ActionID,
			generation:          obs.Generation,
			baseSequence:        sequence,
			baseFootprint:       obs.FootprintBytes,
			maxFootprint:        obs.FootprintBytes,
			instanceID:          obs.InstanceID,
			lifecycleGeneration: obs.LifecycleGeneration,
		}
		return
	}
	if !watch.active || sequence <= watch.baseSequence || !obs.Known {
		return
	}
	watch.samplesAfterBase++
	if obs.FootprintBytes < watch.baseFootprint+defaultIdleBenefitFloor {
		return
	}
	first := watch.firstSequence == 0
	if first {
		watch.firstSequence = sequence
		watch.firstFootprint = obs.FootprintBytes
	}
	newMax := obs.FootprintBytes > watch.maxFootprint
	if newMax {
		watch.maxFootprint = obs.FootprintBytes
	}
	if !first && !newMax {
		return
	}
	event := "new-max"
	if first {
		event = "first-rise"
	}
	stage(build(event, obs.FootprintBytes, false, ""))
}

// memoryDiagnosticObserveActionReboundLocked follows every completed action that has an
// ActionID, not only director receipt retests. The executor atomically hands off its own
// afterBytes when it stages completion. The FIRST later valid poll can already be a rise above
// that executor baseline, even when fewer than 5 seconds elapsed and no periodic timeline row
// exists yet. The baseline is explicitly tagged executor-afterBytes; it is not presented as a
// poll sequence. Old-generation values, unknown samples and a superseded action close the watch
// rather than retroactively becoming evidence for the new action.
func (t *adaptiveTimer) memoryDiagnosticObserveActionReboundLocked(obs MemoryDirectorObs, sequence uint64, now time.Time) {
	watch := &t.memoryDiagnosticActionReboundWatch
	stage := func(event string, footprint uint64, closed bool, reason string) {
		rebound := &MemoryDiagnosticRebound{
			Source: "action-end", Event: event, BaseSource: "executor-afterBytes",
			ActionID: watch.actionID, ObservationSequence: sequence, Generation: watch.generation,
			SampleAt: now, BaseObservationSequence: 0,
			BaseFootprintBytes: watch.baseFootprint, FootprintBytes: footprint,
			DeltaBytes:           int64(footprint) - int64(watch.baseFootprint),
			FirstReboundSequence: watch.firstSequence, FirstReboundFootprint: watch.firstFootprint,
			MaxFootprintBytes: watch.maxFootprint, SamplesAfterBase: watch.samplesAfterBase,
			Closed: closed, CloseReason: reason,
		}
		if !watch.lastActionAt.IsZero() {
			rebound.SinceCompletion = int64(now.Sub(watch.lastActionAt))
		}
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind: MemoryDiagnosticEventRebound, At: now, ActionID: watch.actionID,
			InstanceID: t.memoryDirectorInstanceID, LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
			Generation: watch.generation, GenerationKnown: true,
			ObservationSequence: sequence, ObservationSequenceKnown: true, Rebound: rebound,
		})
	}
	closeWatch := func(reason string, footprint uint64) {
		if !watch.active {
			return
		}
		stage("closed", footprint, true, reason)
		*watch = memoryDiagnosticReboundWatch{}
	}
	if watch.active && (obs.Generation != watch.generation || !obs.Known) {
		reason := "sample-unknown"
		if obs.Generation != watch.generation {
			reason = "generation-changed"
		}
		closeWatch(reason, obs.FootprintBytes)
	}
	if pending := t.pendingActionRebound.Load(); pending != nil {
		if pending.InvalidReason != "" {
			// The invalid completion already emitted its explicit closed rebound at the
			// action end. Its marker still supersedes any older active/pending watch so a
			// later valid sample cannot keep attributing a rise to the previous action.
			if t.pendingActionRebound.CompareAndSwap(pending, nil) && watch.active {
				reason := "superseded-by-new-action"
				if watch.actionID == pending.ActionID {
					reason = "superseded-by-invalid-action"
				}
				closeWatch(reason, obs.FootprintBytes)
			}
		} else if obs.Generation != pending.Generation {
			// The action completed for a generation that has already been replaced. This is
			// known from the frozen completion identity, not inferred from processing time.
			if t.pendingActionRebound.CompareAndSwap(pending, nil) {
				rejected := &MemoryDiagnosticRebound{
					Source: "action-end", Event: "closed", BaseSource: "executor-afterBytes",
					ActionID: pending.ActionID, Generation: pending.Generation, SampleAt: now,
					BaseFootprintBytes: pending.FootprintBytes, FootprintBytes: pending.FootprintBytes,
					Closed: true, CloseReason: "generation-changed-before-observation",
				}
				t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
					Kind: MemoryDiagnosticEventRebound, At: now, ActionID: pending.ActionID,
					InstanceID: t.memoryDirectorInstanceID, LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
					Generation: pending.Generation, GenerationKnown: true, Rebound: rejected,
				})
			}
		} else if obs.Known && sequence > pending.Watermark &&
			t.pendingActionRebound.CompareAndSwap(pending, nil) {
			if watch.active && watch.actionID != pending.ActionID {
				closeWatch("superseded-by-new-action", obs.FootprintBytes)
			}
			*watch = memoryDiagnosticReboundWatch{
				active: true, source: "action-end", actionID: pending.ActionID,
				generation: pending.Generation, baseFootprint: pending.FootprintBytes,
				maxFootprint: pending.FootprintBytes, instanceID: t.memoryDirectorInstanceID,
				lifecycleGeneration: t.memoryDirectorLifecycleGeneration, lastActionAt: pending.At,
			}
		}
	}
	if !watch.active || !obs.Known || sequence <= watch.lastSequence {
		return
	}
	watch.lastSequence = sequence
	watch.samplesAfterBase++
	if obs.FootprintBytes < watch.baseFootprint+defaultIdleBenefitFloor {
		return
	}
	first := watch.firstSequence == 0
	if first {
		watch.firstSequence = sequence
		watch.firstFootprint = obs.FootprintBytes
	}
	newMax := obs.FootprintBytes > watch.maxFootprint
	if newMax {
		watch.maxFootprint = obs.FootprintBytes
	}
	if !first && !newMax {
		return
	}
	event := "new-max"
	if first {
		event = "first-rise"
	}
	stage(event, obs.FootprintBytes, false, "")
}

// memoryDiagnosticObserveActionReboundForPollLocked feeds the generic action-end rebound
// watch from a real poll when this timer has no NetworkExtension memory-director step. The
// Windows memory_limit policy (and every other non-director mode) never calls
// memoryDirectorStepWithFlowsAndTUNLocked, but its idle/pressure/crisis/post-close completions
// still freeze an executor baseline. Without this call that baseline is never compared with a
// later poll and action-end rebound is silently absent from those reports. It only reads the
// poll's already-ordered sample and never makes or changes a decision.
func (t *adaptiveTimer) memoryDiagnosticObserveActionReboundForPollLocked(sample memorySample, connections int, state pressureState, observationSequence uint64, now time.Time) {
	if !t.memoryDiagnosticsEnabled() {
		return
	}
	footprint := sample.usage
	known := !sample.footprintUnavailable && sample.usage > 0
	if !known {
		footprint = 0
	}
	t.memoryDiagnosticObserveActionReboundLocked(MemoryDirectorObs{
		At:                  now,
		FootprintBytes:      footprint,
		Known:               known,
		Level:               guardLevelForPressure(state.memoryPressure()),
		Connections:         connections,
		Generation:          t.currentMemoryDirectorDNSGeneration(),
		InstanceID:          t.memoryDirectorInstanceID,
		LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
		Source:              MemoryDirectorSourceOrdinary,
	}, observationSequence, now)
}
