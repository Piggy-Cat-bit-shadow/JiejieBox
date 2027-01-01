package oomkiller

// Wiring of the pure MemoryDirectorPlanner into the adaptive timer and its single reclaim
// executor. The first holder was the DNS in-memory cache; the same planner now also receives
// Flow retire candidates and dynamically discovered TUN memory-owner candidates.
//
// # Shape of the slice
//
//   - adaptiveTimer.poll() calls MemoryDirectorPlanner.Next() UNDER t.access, but Next is
//     pure: it has no owner call, no clock read and no side effect. Inputs come from the same
//     real sample/state poll just decided on: DNS MemoryCacheStats, Flow observations when
//     the previous published band is Critical, and the current TUN owner observation. The
//     offer gate opens in Armed or sustained Triggered for DNS/TUN owner-byte kinds; Flow
//     enumeration stays Triggered-only. The ordinary-layered drop/shrink kind is permitted in
//     Armed/Normal by its own permission row, using the legacy idle evidence predicate. A gate-open empty result records
//     per-provider diagnostic supplies (wired/offered/observed/reason) instead of making
//     "no candidate" indistinguishable from "not sampled" or "owner unavailable".
//   - A planner Action becomes one new reclaim request kind (reclaimDirector) queued through
//     the existing enqueueReclaimLocked -> reclaimLoop -> claimReclaimPass path. There is no
//     second worker. Crisis, pressure and post-close keep their existing priority: they can
//     supersede a queued director request, and the superseded action is reported back to the
//     planner as Executed=false (never as a release). Explicit obligations are never
//     swallowed by the continuation.
//   - The real owner calls happen on the existing reclaim executor goroutine, under
//     releaseAccess and OUTSIDE t.access: DNS TrimMemoryCache/RestoreMemoryCacheBudget with
//     its policy/network generation permit; ConnectionManager retire-with-permit and copy-owner
//     return; and TUNMemoryOwnerHandle's permit-gated directive into the sing-tun Go engine
//     safe point. Receipts are mapped to MemoryDirectorReceipt for the next poll; only an
//     owner's executed actual release is credited. Estimates, object retirement and a
//     footprint change are not actual bytes released.
//   - Before each owner call the executor re-checks action ID/generation/permit and state.
//     Generation fences and owner-local locks decide the final claim: stale or revoked work
//     does not mutate a successor. DNS limits are restored only after pressure returns to
//     Normal (below the Armed qualification line), not on Triggered->Armed.
//     Flow retirement records release-pending until copy owners/disposal finish and its retest
//     is observational only. A Critical TUN trim freezes further read growth through the same
//     directive and releases that gate only after leaving Triggered, on stop, or on retirement
//     of its generation; it never closes an active flow or discards an already-read packet.
//     An Armed TUN trim carries no new freeze: its permit level is Armed and the owner's
//     existing non-Critical contract leaves FreezeReadGrowth alone.
//     The DNS candidate rounds sub-floor band steps up to one meaningful quantum (small
//     ledgers are taken whole) so repeated declaration changes cannot spin micro-actions.
//
// # What is NOT here
//
// Not here: there is no second planner, executor, pressure machine or budget. Per-owner
// generation/reference ownership remains in the owner packages. Host tests and diagnostics
// are not device validation; allocator bytes and OS page return remain unknown unless the
// owner supplies a truthful receipt.

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
)

// Globally monotonic identities for the DNS execution permit. Instance separates schedulers
// (including a reloaded Service); PermissionVersion orders publications from one owner's point of
// view and lets PublishMemoryCachePermit ignore an old delayed publication.
var (
	memoryDirectorInstanceSequence   atomic.Uint64
	memoryDirectorPermitSequence     atomic.Uint64
	memoryDirectorFlowPermitSequence atomic.Uint64
)

// memoryDirectorEnsureInstanceLocked assigns the timer/planner identity once, while t.access
// is held. The same ID is used by execution permits, Decision/Action/Event trace records and
// the instance-scoped ActionID prefix, so a reloaded Service/timer cannot collide with it.
func (t *adaptiveTimer) memoryDirectorEnsureInstanceLocked() uint64 {
	if t.memoryDirectorInstanceID == 0 {
		t.memoryDirectorInstanceID = memoryDirectorInstanceSequence.Add(1)
	}
	return t.memoryDirectorInstanceID
}

const (
	memoryDirectorDecisionHistorySize = 24
	memoryDirectorEventHistorySize    = 48
	memoryDirectorWiringPolicyVersion = uint64(1)

	memoryDirectorDNSCandidateID         = "dns-memory-cache"
	memoryDirectorDNSOwner               = "dns"
	memoryDirectorDNSCandidateConfidence = uint8(80)
	memoryDirectorDNSCandidateCostRank   = 1

	// A connection-flow retirement is deliberately more expensive than the in-memory DNS cache
	// trim: the director tries the cheaper cache holder first and only selects a live flow when
	// no cheaper permitted candidate is offered. This is an ordering policy, not a byte estimate.
	memoryDirectorFlowCandidatePrefix     = "route-flow:"
	memoryDirectorFlowOwner               = "route-connection-manager"
	memoryDirectorFlowCandidateConfidence = uint8(40)
	memoryDirectorFlowCandidateCostRank   = 100

	// The ordinary layered reclaim represents the legacy drop/shrink-triggered idle ladder
	// (cache → pools → runtime). The Director owns this evidence-driven decision in every NE
	// policy band (Normal/Armed/Triggered); its permission row makes Normal an explicit
	// exception to the owner-byte kinds' Critical-only gate. CostRank 0 keeps the legacy
	// ordering: a drop-driven ordinary pass was submitted before Director actions in the old
	// poll, so when it is genuinely offered it is selected first.
	memoryDirectorOrdinaryCandidateID = "ordinary-layered"
	memoryDirectorOrdinaryOwner       = "adaptive-timer"
	memoryDirectorOrdinaryConfidence  = uint8(90)
	memoryDirectorOrdinaryCostRank    = 0

	// memoryDirectorDNSCacheMinStepBytes is the smallest quantum one DNS candidate asks for.
	// It reuses the timer's existing 512 KiB benefit floor. The candidate declaration is
	// re-derived from the owner ledger after every receipt (a positive release reopens the
	// same condition for a changed declaration), so without a quantum floor the Triggered
	// band's half-step walked down geometrically: the v0.1.68 report shows four back-to-back
	// actions with 2,650 -> 1,233 -> 489 -> 244 B estimates, and above the trigger a one-byte
	// excess would ask for one byte per action. That is a real queued/executed owner call per
	// step, not a measurement.
	//
	// The floor rounds the requested quantum UP instead of suppressing the candidate:
	//   - above the trigger: quantum = max(excess, floor), capped by the ledger;
	//   - in the band: the half-step used-target, or the floor when the half is smaller;
	//   - when the whole ledger is at or below the floor the band asks for all of it.
	// Rounding up keeps the cheap DNS layer first (withholding the candidate would let the
	// planner fall through to a cost-rank-100 flow retirement), and it does not lose the bytes
	// the old chain would have evicted: a 5,300 B band ledger is one 5,300 B action instead of
	// four. A partial owner result still leaves its remaining estimate to the normal retry
	// path.
	memoryDirectorDNSCacheMinStepBytes = uint64(defaultIdleBenefitFloor)
)

// Per-provider reasons in the additive MemoryDiagnosticOffer.Supplies inventory. They only
// describe why this poll's gate-open offering produced (or did not produce) candidates; they
// never decide anything themselves.
const (
	memoryDirectorSupplyReasonOffered            = "offered"
	memoryDirectorSupplyReasonNotWired           = "not-wired"
	memoryDirectorSupplyReasonUnavailable        = "owner-unavailable"
	memoryDirectorSupplyReasonEmpty              = "empty"
	memoryDirectorSupplyReasonEstimateZero       = "estimate-zero"
	memoryDirectorSupplyReasonInvalidObservation = "invalid-observation"
	memoryDirectorSupplyReasonGenerationMismatch = "generation-mismatch"
	memoryDirectorSupplyReasonNoIdleCapacity     = "no-idle-capacity"
	memoryDirectorSupplyReasonNotSampled         = "not-sampled"
	// A pending flow return withholds only the flow candidates that depend on that old flow's
	// completion; the independent DNS/TUN holders stay offerable.
	memoryDirectorSupplyReasonFlowReturnPending = "flow-return-pending"
)

// memoryDirectorFlowCandidateID encodes the owner instance and the flow's own (ID, generation)
// into the planner's opaque candidate ID. The planner's Generation field stays the director's
// observation generation (shared with the DNS candidates), so this ID is what the executor parses
// to address the exact owner flow; an old ID never selects a newer connection because both
// numbers are checked again by the owner under its lock.
func memoryDirectorFlowCandidateID(flow adapter.FlowObservation) string {
	return fmt.Sprintf("%s%d:%d:%d", memoryDirectorFlowCandidatePrefix, flow.OwnerID, flow.ID, flow.Generation)
}

func memoryDirectorParseFlowCandidateID(id string) (ownerID, flowID, generation uint64, ok bool) {
	if !strings.HasPrefix(id, memoryDirectorFlowCandidatePrefix) {
		return 0, 0, 0, false
	}
	parts := strings.Split(strings.TrimPrefix(id, memoryDirectorFlowCandidatePrefix), ":")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	ownerID, errOwner := strconv.ParseUint(parts[0], 10, 64)
	flowID, errFlow := strconv.ParseUint(parts[1], 10, 64)
	generation, errGeneration := strconv.ParseUint(parts[2], 10, 64)
	if errOwner != nil || errFlow != nil || errGeneration != nil || ownerID == 0 || flowID == 0 {
		return 0, 0, 0, false
	}
	return ownerID, flowID, generation, true
}

// memoryDirectorFlowCandidate offers one live tracked flow. The estimate is the flow's own
// approximate copy-buffer occupancy (zero when it has no copy owner); it is never credited as
// actual release. Shared carrier references map to one planner SharedGroup so the director will
// not treat two flows on the same carrier as independent conflict domains.
func memoryDirectorFlowCandidate(flow adapter.FlowObservation, observationGeneration uint64) (MemoryDirectorCandidate, bool) {
	if flow.ID == 0 || flow.OwnerID == 0 {
		return MemoryDirectorCandidate{}, false
	}
	var estimate uint64
	if flow.CopyEstimateKnown && flow.EstimatedCopyBytes > 0 {
		estimate = uint64(flow.EstimatedCopyBytes)
	}
	sharedGroup := ""
	if flow.Carrier.Valid() {
		sharedGroup = memoryDirectorCarrierSharedGroup(flow.Carrier.OwnerID, flow.Carrier.Generation)
	}
	return MemoryDirectorCandidate{
		ID:            memoryDirectorFlowCandidateID(flow),
		Kind:          MemoryDirectorKindRetireFlow,
		Owner:         memoryDirectorFlowOwner,
		Generation:    observationGeneration,
		EstimateBytes: estimate,
		Confidence:    memoryDirectorFlowCandidateConfidence,
		CostRank:      memoryDirectorFlowCandidateCostRank,
		SharedGroup:   sharedGroup,
		Available:     true,
	}, true
}

// memoryDirectorOrdinaryCandidate is the Director decision token for the existing legacy
// layered reclaim executor. It carries no byte estimate/target: the composite ladder has no
// owner-byte ledger. Its receipt reports measured footprint progress (ProgressObserved) and
// never supplies creditedBytes; retest remains the L4 evidence.
func memoryDirectorOrdinaryCandidate(observationGeneration uint64, costRank int) MemoryDirectorCandidate {
	return MemoryDirectorCandidate{
		ID:         memoryDirectorOrdinaryCandidateID,
		Kind:       MemoryDirectorKindOrdinaryLayeredReclaim,
		Owner:      memoryDirectorOrdinaryOwner,
		Generation: observationGeneration,
		Confidence: memoryDirectorOrdinaryConfidence,
		CostRank:   costRank,
		LastResult: "legacy drop/shrink evidence",
		Available:  true,
	}
}

// memoryDirectorDNSCacheCandidate derives the one real candidate of this wiring slice from
// the owner's read-only ledger snapshot. No number here is a new pressure threshold: the
// trigger bytes are the timer's already-decided threshold, and the target is derived from
// the owner's own UsedBytes.
//
//	excess = max(0, footprint - trigger)
//	when footprint > trigger:  quantum = max(excess, floor)
//	otherwise (Triggered band): quantum = max(ceil(used/2), floor)
//	target = used - min(used, quantum)
//
// The candidate therefore asks the holder for the amount the over-trigger pressure
// justifies, and for a bounded half step while still Triggered below the trigger. Its
// declaration (estimate/target) follows the fresh ledger, so after a real reduction the
// planner sees new evidence and re-decides. A stale target never counts as a release.
//
// The floor is what stops the declaration re-derivation from walking the same condition
// through ever smaller quanta (the v0.1.68 report's four DNS actions in 351 ms, or one-byte
// steps above the trigger). It is applied to the quantum, not to a cooldown: a cache that
// is large enough above the floor still continues immediately after a real positive receipt,
// and a ledger at or below the floor is requested whole in one action.
//
// At Critical this is the whole formula. At Armed the same 512 KiB floor is also the
// minimum retained capacity: the target may not go below it and a ledger at or below it has
// no candidate. Armed is a sustained-low-pressure band, so it must not let a chain of
// declaration changes disable the cache (Limit 0) while pressure persists. Level is carried
// explicitly so both callers and tests share one target rule.
func memoryDirectorDNSCacheOfferAtLevel(stats adapter.MemoryCacheStats, footprintBytes, triggerBytes, generation uint64, level resourceguard.Level) (MemoryDirectorCandidate, string, bool) {
	if !stats.Available {
		return MemoryDirectorCandidate{}, memoryDirectorSupplyReasonUnavailable, false
	}
	if stats.UsedBytes <= 0 {
		return MemoryDirectorCandidate{}, memoryDirectorSupplyReasonEmpty, false
	}
	used := uint64(stats.UsedBytes)
	reserve := uint64(0)
	if level < resourceguard.LevelCritical {
		reserve = memoryDirectorDNSCacheMinStepBytes
		if used <= reserve {
			return MemoryDirectorCandidate{}, memoryDirectorSupplyReasonEstimateZero, false
		}
	}
	var target uint64
	if footprintBytes > triggerBytes {
		excess := footprintBytes - triggerBytes
		quantum := excess
		if quantum < memoryDirectorDNSCacheMinStepBytes {
			quantum = memoryDirectorDNSCacheMinStepBytes
		}
		if quantum >= used {
			target = 0
		} else {
			target = used - quantum
		}
	} else {
		target = used / 2
		if used-target < memoryDirectorDNSCacheMinStepBytes {
			// The geometric half-step would be below the floor. Round the quantum up to the
			// floor (or take the whole smaller ledger) so this is one meaningful action, not
			// a chain of decreasing micro steps.
			if used <= memoryDirectorDNSCacheMinStepBytes {
				target = 0
			} else {
				target = used - memoryDirectorDNSCacheMinStepBytes
			}
		}
	}
	if target < reserve {
		target = reserve
	}
	estimate := used - target
	if estimate == 0 {
		return MemoryDirectorCandidate{}, memoryDirectorSupplyReasonEstimateZero, false
	}
	return MemoryDirectorCandidate{
		ID:            memoryDirectorDNSCandidateID,
		Kind:          MemoryDirectorKindDNSCacheTrim,
		Owner:         memoryDirectorDNSOwner,
		Generation:    generation,
		EstimateBytes: estimate,
		TargetBytes:   target,
		Confidence:    memoryDirectorDNSCandidateConfidence,
		CostRank:      memoryDirectorDNSCandidateCostRank,
		SharedGroup:   memoryDirectorDNSCandidateID,
		Available:     true,
	}, memoryDirectorSupplyReasonOffered, true
}

func memoryDirectorDNSCacheOffer(stats adapter.MemoryCacheStats, footprintBytes, triggerBytes, generation uint64) (MemoryDirectorCandidate, string, bool) {
	return memoryDirectorDNSCacheOfferAtLevel(stats, footprintBytes, triggerBytes, generation, resourceguard.LevelCritical)
}

func memoryDirectorDNSCacheCandidate(stats adapter.MemoryCacheStats, footprintBytes, triggerBytes, generation uint64) (MemoryDirectorCandidate, bool) {
	candidate, _, ok := memoryDirectorDNSCacheOffer(stats, footprintBytes, triggerBytes, generation)
	return candidate, ok
}

// memoryDirectorDNSReceipt maps the owner's pure receipt onto the planner's receipt.
//
// Only Executed && EvictedBytes>0 becomes ActualReleasedBytes. EvictedBytes is the owner's
// BELIEVED ledger estimate, not RSS and not returned pages; PagesReturnedKnown stays false.
// ObjectRetired stays false because a cache entry eviction does not retire a single
// object/flow (and the planner's pages-pending state is for a retired object). The raw
// reason/entries/limit fields remain in the event log.
//
// A receipt whose PolicyGeneration/NetworkGeneration does not match the snapshot used to
// select the action is old-generation evidence: its Generation is forced to a value that
// matches neither the pending action nor a later observation, so the planner ignores it
// completely (no credit, no advance of the new generation).
func memoryDirectorDNSReceipt(action MemoryDirectorAction, policyGeneration, networkGeneration uint64, trim adapter.MemoryCacheTrimReceipt) (MemoryDirectorReceipt, bool) {
	receipt := MemoryDirectorReceipt{
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Executed:       trim.Executed,
		OwnerCalled:    true,
		RequestedBytes: action.EstimateBytes,
		WaitKind:       MemoryDirectorWaitNone,
	}
	if trim.Executed && trim.EvictedBytes > 0 {
		receipt.ActualReleasedBytes = uint64(trim.EvictedBytes)
	}
	if trim.PolicyGeneration != policyGeneration || trim.NetworkGeneration != networkGeneration {
		receipt.Generation = ^action.Generation
		return receipt, false
	}
	return receipt, true
}

// memoryDirectorFlowRetireReceipt maps one owner-lock FlowRetireReceipt onto the planner's
// receipt. Only Accepted is Executed; a stale/not-idle/not-permitted answer is a non-executed
// outcome and never credited. The flow has been detached (ObjectRetired) but the owner's
// CopyOwners completion and page return are not claimed here: ActualReleasedBytes stays zero and
// PagesReturnedKnown stays false. This immediate receipt only tells the planner the owner returned;
// the real copy-owner batch + DisposalDone completion is independently tracked in
// memoryDirectorFlowReturns (completion/timeout/late timestamps, retest and next decision) and
// gates the next offered candidate until it is terminal.
func memoryDirectorFlowRetireReceipt(action MemoryDirectorAction, result adapter.FlowRetireReceipt) MemoryDirectorReceipt {
	receipt := MemoryDirectorReceipt{
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Executed:       result.Status == adapter.FlowRetireAccepted,
		OwnerCalled:    true,
		RequestedBytes: action.EstimateBytes,
		WaitKind:       MemoryDirectorWaitNone,
	}
	if !receipt.Executed {
		return receipt
	}
	receipt.ObjectRetired = true
	if result.CopyOwners != nil && result.CopyOwners.Remaining() > 0 {
		receipt.WaitKind = MemoryDirectorWaitReleasePending
	}
	return receipt
}

// runDirectorFlowRetire executes one explicitly authorized active-flow retirement on the single
// reclaim executor goroutine (releaseAccess held by the caller). The owner call happens outside
// t.access; the timer's final pending/state review is the scheduler half, and the owner's
// RetireFlowWithPermit compares the published permit under its own lock as the execution boundary.
func (t *adaptiveTimer) runDirectorFlowRetire(request *reclaimRequest) {
	action := request.directorAction
	t.access.Lock()
	stopped := t.reclaimStopped
	state := t.pressureAuthorizationStateLocked()
	beforeEffectHook := t.memoryDirectorBeforeEffectHook
	t.access.Unlock()
	if stopped {
		return
	}
	if state != pressureStateTriggered {
		t.memoryDirectorNotExecuted(request, "pressure state left Triggered before the flow retirement")
		return
	}
	if t.memoryDirectorFlowRetirePermit == nil {
		t.memoryDirectorNotExecuted(request, "no authorized flow retirement capability is wired")
		return
	}
	ownerID, flowID, generation, parsed := memoryDirectorParseFlowCandidateID(action.CandidateID)
	permit := request.directorFlowPermit
	if !parsed || !request.directorFlowPermitValid || permit.OwnerID != ownerID || permit.FlowID != flowID ||
		permit.Generation != generation || !permit.AllowActive || permit.Level != uint8(resourceguard.LevelCritical) {
		t.memoryDirectorNotExecuted(request, "flow permit does not match the selected flow action")
		return
	}
	t.access.Lock()
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:             t.clockNow(),
		Event:          "started",
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Reason:         action.Reason,
		RequestedBytes: action.EstimateBytes,
		TargetBytes:    action.TargetBytes,
		BudgetVersion:  action.BudgetVersion,
	})
	t.access.Unlock()
	if beforeEffectHook != nil {
		beforeEffectHook()
	}
	t.access.Lock()
	pending, hasPending := t.memoryDirector.PendingAction()
	stillWanted := !t.reclaimStopped && t.pressureAuthorizationStateLocked() == pressureStateTriggered && hasPending &&
		pending.ActionID == action.ActionID && pending.Generation == action.Generation && pending.Kind == action.Kind
	if !stillWanted {
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:          t.clockNow(),
			Event:       "pre-effect-revoked",
			ActionID:    action.ActionID,
			CandidateID: action.CandidateID,
			Generation:  action.Generation,
			Outcome:     MemoryDirectorOutcomeCancelled,
			Reason:      "pending action or pressure state was revoked before the flow owner call",
		})
	}
	t.access.Unlock()
	if !stillWanted {
		return
	}
	result := t.memoryDirectorFlowRetirePermit(flowID, generation, permit)
	receipt := memoryDirectorFlowRetireReceipt(action, result)
	watchFlowReturn := false
	outcome := MemoryDirectorOutcomeNotExecuted
	if receipt.Executed {
		if receipt.WaitKind == MemoryDirectorWaitReleasePending {
			outcome = MemoryDirectorOutcomeReleaseWait
		} else {
			outcome = MemoryDirectorOutcomePagesPending
		}
	}
	t.access.Lock()
	now := t.clockNow()
	receipt.ReceivedAt = now
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, receipt)
	if result.Status == adapter.FlowRetireAccepted {
		watchFlowReturn = t.memoryDirectorAddFlowReturnLocked(action, permit, result, now)
	}
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:          now,
		Event:       "completed",
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		Outcome:     outcome,
		Reason: fmt.Sprintf("flow retire status=%d executed=%t copyOwners=%t disposalDone=%t",
			result.Status, receipt.Executed, result.CopyOwners != nil, result.DisposalDone != nil),
		RequestedBytes: action.EstimateBytes,
		TargetBytes:    action.TargetBytes,
		BudgetVersion:  action.BudgetVersion,
	})
	if t.timer != nil {
		t.resetPollAfterEvent()
	}
	t.access.Unlock()
	if watchFlowReturn {
		go t.memoryDirectorWatchFlowReturn(action.ActionID)
	}
}

func reclaimKindName(kind reclaimKind) string {
	switch kind {
	case reclaimIdle:
		return "idle"
	case reclaimPostClose:
		return "post-close"
	case reclaimPressure:
		return "pressure"
	case reclaimCrisis:
		return "crisis"
	case reclaimDirector:
		return "director"
	default:
		return "none"
	}
}

// memoryDirectorEvent is one queue/lifecycle fact for an action. Decisions themselves are
// stored as full MemoryDirectorDecision rows; these events separate selection (Decision
// Kind=action) from queue acceptance, queue supersession, execution start and completion.
type memoryDirectorEvent struct {
	At                  time.Time            `json:"at"`
	Event               string               `json:"event"`
	InstanceID          uint64               `json:"instanceId,omitempty"`
	LifecycleGeneration uint64               `json:"lifecycleGeneration,omitempty"`
	Source              MemoryDirectorSource `json:"source,omitempty"`
	// ObservationGeneration is the current synthetic resource generation for correlation;
	// Generation above remains the action/candidate generation when the event has one.
	ObservationGeneration uint64                      `json:"observationGeneration,omitempty"`
	ActionID              string                      `json:"actionId,omitempty"`
	CandidateID           string                      `json:"candidateId,omitempty"`
	Generation            uint64                      `json:"generation,omitempty"`
	Outcome               MemoryDirectorOutcome       `json:"outcome,omitempty"`
	Reason                string                      `json:"reason,omitempty"`
	RequestedBytes        uint64                      `json:"requestedBytes,omitempty"`
	TargetBytes           uint64                      `json:"targetBytes,omitempty"`
	ActualReleasedBytes   uint64                      `json:"actualReleasedBytes,omitempty"`
	FootprintBytes        uint64                      `json:"footprintBytes,omitempty"`
	BudgetVersion         resourceguard.BudgetVersion `json:"budgetVersion,omitempty"`
	// RestoreReceipt is the owner's complete MemoryCacheTrimReceipt for a restore
	// (Reason=restored, LimitBefore/After, etc); nil for trim/queue events.
	RestoreReceipt *adapter.MemoryCacheTrimReceipt `json:"restoreReceipt,omitempty"`
	// TUNReceipt is the owner's complete logical-capacity receipt for a completed TUN action.
	TUNReceipt *adapter.TUNMemoryTrimReceipt `json:"tunReceipt,omitempty"`
}

// memoryDirectorReport is the additive `memoryDirector` recorder metadata. It is produced
// at report-write time from state guarded by t.access; it never mutates the planner.
type memoryDirectorReport struct {
	Enabled             bool                     `json:"enabled"`
	InstanceID          uint64                   `json:"instanceId,omitempty"`
	LifecycleGeneration uint64                   `json:"lifecycleGeneration,omitempty"`
	Sequence            uint64                   `json:"sequence"`
	CreditedBytes       uint64                   `json:"creditedBytes"`
	PendingActionID     string                   `json:"pendingActionId,omitempty"`
	LastDecision        MemoryDirectorDecision   `json:"lastDecision"`
	Decisions           []MemoryDirectorDecision `json:"decisions"`
	Events              []memoryDirectorEvent    `json:"events"`
	// FlowReturns is the real completion ledger for accepted FlowRetireWithPermit receipts:
	// copy-owner batch + disposal handle, their completion/timeout/late timestamps, the
	// footprint retest after that terminal return and the decision that followed it.
	FlowReturns []memoryDirectorFlowReturn `json:"flowReturns,omitempty"`
	// MissingReceipts makes absent evidence explicit instead of leaving it to an inference from
	// the absence of a field: an action that started without a terminal owner receipt, and a
	// flow return whose copy-owners/disposal handles have not completed (or timed out).
	MissingReceipts []memoryDirectorMissingReceipt `json:"missingReceipts,omitempty"`
	// ApplePolicy is the actual optional Swift PacketFlow gate receipt stream state. Additive;
	// nil when no such holder is configured for this timer instance.
	ApplePolicy *memoryDirectorApplePolicyReport `json:"applePolicy,omitempty"`
}

func (t *adaptiveTimer) memoryDirectorRecordEventLocked(event memoryDirectorEvent) {
	t.memoryDirectorEnsureInstanceLocked()
	if event.At.IsZero() {
		event.At = t.clockNow()
	}
	event.InstanceID = t.memoryDirectorInstanceID
	event.LifecycleGeneration = t.memoryDirectorLifecycleGeneration
	event.ObservationGeneration = t.currentMemoryDirectorDNSGeneration()
	if event.Source == "" {
		event.Source = t.memoryDirectorLastDecision.Source
	}
	if event.BudgetVersion == 0 {
		event.BudgetVersion = t.memoryDirectorBudgetVersion
	}
	t.memoryDirectorEvents[t.memoryDirectorEventNext] = event
	t.memoryDirectorEventNext = (t.memoryDirectorEventNext + 1) % memoryDirectorEventHistorySize
	t.memoryDirectorEventCount++
}

// memoryDirectorRecordDecisionLocked always updates LastDecision. The bounded history
// additionally stores actions, consumed receipts/outcomes and the first occurrence of a
// distinct Wait/Stop; a repeated identical automatic Wait/Stop does not churn the history.
func (t *adaptiveTimer) memoryDirectorRecordDecisionLocked(decision MemoryDirectorDecision) {
	t.memoryDirectorEnsureInstanceLocked()
	if decision.InstanceID == 0 {
		decision.InstanceID = decision.Obs.InstanceID
		if decision.InstanceID == 0 {
			decision.InstanceID = t.memoryDirectorInstanceID
		}
	}
	if decision.LifecycleGeneration == 0 {
		decision.LifecycleGeneration = decision.Obs.LifecycleGeneration
		if decision.LifecycleGeneration == 0 {
			decision.LifecycleGeneration = t.memoryDirectorLifecycleGeneration
		}
	}
	if decision.Generation == 0 {
		decision.Generation = decision.Obs.Generation
	}
	if decision.Source == "" {
		decision.Source = decision.Obs.Source
	}
	t.memoryDirectorLastDecision = decision
	store := true
	if decision.Kind != MemoryDirectorDecisionAction && !decision.ReceiptApplied && decision.Outcome == MemoryDirectorOutcomeNone && t.memoryDirectorDecisionCount > 0 {
		last := t.memoryDirectorLastRecorded
		if last.Kind == decision.Kind && last.Reason == decision.Reason && last.ActionID == decision.ActionID && last.WaitUntil.Equal(decision.WaitUntil) {
			store = false
		}
	}
	if !store {
		return
	}
	t.memoryDirectorLastRecorded = decision
	t.memoryDirectorDecisions[t.memoryDirectorDecisionNext] = decision
	t.memoryDirectorDecisionNext = (t.memoryDirectorDecisionNext + 1) % memoryDirectorDecisionHistorySize
	t.memoryDirectorDecisionCount++
}

// memoryDirectorMetadata is the provider registered (only when a real DNS trimmer is
// wired) under the additive `memoryDirector` report key. Bounded rings are copied oldest
// first while holding t.access; no owner is called here.
func (t *adaptiveTimer) memoryDirectorMetadata() any {
	t.access.Lock()
	defer t.access.Unlock()
	if t.memoryDirectorDNSTrim == nil && t.memoryDirectorFlowObservations == nil && t.memoryDirectorTUNObservation == nil && t.memoryDirectorApplePolicyLink == nil {
		return nil
	}
	report := memoryDirectorReport{
		Enabled:             true,
		InstanceID:          t.memoryDirectorEnsureInstanceLocked(),
		LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
		Sequence:            t.memoryDirectorLastDecision.Sequence,
		CreditedBytes:       t.memoryDirector.CreditedBytes(),
		LastDecision:        t.memoryDirectorLastDecision,
	}
	report.ApplePolicy = t.memoryDirectorApplePolicyReportLocked()
	if pending, ok := t.memoryDirector.PendingAction(); ok {
		report.PendingActionID = pending.ActionID
	}
	decisions := int(min(t.memoryDirectorDecisionCount, uint64(memoryDirectorDecisionHistorySize)))
	for i := 0; i < decisions; i++ {
		index := (t.memoryDirectorDecisionNext - decisions + i + memoryDirectorDecisionHistorySize) % memoryDirectorDecisionHistorySize
		report.Decisions = append(report.Decisions, t.memoryDirectorDecisions[index])
	}
	events := int(min(t.memoryDirectorEventCount, uint64(memoryDirectorEventHistorySize)))
	for i := 0; i < events; i++ {
		index := (t.memoryDirectorEventNext - events + i + memoryDirectorEventHistorySize) % memoryDirectorEventHistorySize
		report.Events = append(report.Events, t.memoryDirectorEvents[index])
	}
	report.FlowReturns = t.memoryDirectorFlowReturnSnapshotsLocked()
	report.MissingReceipts = t.memoryDirectorMissingReceiptsLocked()
	return report
}

// memoryDirectorResetCrisisReboundLocked clears the per-episode crisis-rebound evidence.
// Called with t.access held when the pressure leaves Triggered or a new crisis is submitted.
func (t *adaptiveTimer) memoryDirectorResetCrisisReboundLocked() {
	t.memoryDirectorCrisisBaselineValid = false
	t.memoryDirectorCrisisBaselineUsage = 0
	t.memoryDirectorCrisisLastUsage = 0
	t.memoryDirectorCrisisCompleted = false
	t.memoryDirectorCrisisCompletedSeq = 0
	t.memoryDirectorCrisisRebound = false
	t.memoryDirectorCrisisCooldownUntil = time.Time{}
}

// memoryDirectorNoteCrisisSubmittedLocked records the measured sample that submitted the
// crisis. It is the baseline for the new-evidence comparison; a sample observed while the
// same crisis is still queued or running cannot itself be credited as evidence until the
// pass has completed and the pick-up boundary is safe.
func (t *adaptiveTimer) memoryDirectorNoteCrisisSubmittedLocked(sample memorySample) {
	t.memoryDirectorCrisisCompleted = false
	t.memoryDirectorCrisisCompletedSeq = 0
	t.memoryDirectorCrisisRebound = false
	t.memoryDirectorCrisisCooldownUntil = time.Time{}
	if sample.footprintUnavailable || sample.usage == 0 {
		t.memoryDirectorCrisisBaselineValid = false
		t.memoryDirectorCrisisBaselineUsage = 0
		t.memoryDirectorCrisisLastUsage = 0
		return
	}
	t.memoryDirectorCrisisBaselineValid = true
	t.memoryDirectorCrisisBaselineUsage = sample.usage
	t.memoryDirectorCrisisLastUsage = sample.usage
}

// memoryDirectorObserveCrisisReboundLocked decides, from one fresh poll sample, whether the
// current Triggered episode has NEW substantive worsening evidence after its completed crisis
// pass. It only sets the planner-gate hint; it is not an action and never calls an owner.
//
// "Substantive" reuses the timer's existing 512 KiB idle benefit floor: the valid sample must
// be at least that much above the crisis trigger baseline or above the previous valid
// post-crisis sample. One-byte drift (and a step that stays inside the floor) therefore
// cannot open the gate. The state is cleared when pressure leaves Triggered or a new crisis
// is submitted; a fresh sample is required after the action completed (a measurement taken
// only while the action was running is not converted into evidence by the completion).
//
// The completed-sequence fence is the strict sampling-order check for the concurrent poll:
// poll() allocates observationSeq before readSample() and only later takes t.access. If the
// crisis worker publishes completion while such a poll is between readSample() and its lock,
// the poll's sequence is at or below memoryDirectorCrisisCompletedSeq and must not become
// "post-action evidence" even though it now sees Completed=true and enough fake time passed.
// memoryDirectorCrisisReboundEvidenceEligibleLocked is the cheap validity test shared by the
// observe step and the detail-read precheck. A post-crisis, post-completion, measured sample is
// the only one that may arm (or retain) the crisis-rebound evidence latch.
func (t *adaptiveTimer) memoryDirectorCrisisReboundEvidenceEligibleLocked(sample memorySample, state pressureState, observationSequence uint64) bool {
	if state != pressureStateTriggered {
		return false
	}
	if sample.footprintUnavailable || sample.usage == 0 || !t.memoryDirectorCrisisBaselineValid {
		return false
	}
	if !t.memoryDirectorCrisisCompleted {
		// The pass is still queued/running (or was never submitted by this timer): its own
		// in-flight flags and the single queue remain the admission gate.
		return false
	}
	if observationSequence <= t.memoryDirectorCrisisCompletedSeq {
		// A sample allocated at or below the completion watermark may have been read while the
		// crisis was still executing. It is ignored; it neither creates nor clears a latch.
		return false
	}
	return true
}

// memoryDirectorCrisisReboundWouldArmLocked is a pure prediction of what
// memoryDirectorObserveCrisisReboundLocked will do for this sample. DetailNeeds uses it to
// decide whether a poll currently inside the crisis cooldown can still open the gate through
// the fresh-evidence exception (and therefore deserves detailed snapshots).
func (t *adaptiveTimer) memoryDirectorCrisisReboundWouldArmLocked(sample memorySample, state pressureState, observationSequence uint64) bool {
	if !t.memoryDirectorCrisisReboundEvidenceEligibleLocked(sample, state, observationSequence) {
		return false
	}
	if t.memoryDirectorCrisisRebound {
		return true
	}
	return sample.usage >= t.memoryDirectorCrisisBaselineUsage+defaultIdleBenefitFloor ||
		(t.memoryDirectorCrisisLastUsage > 0 &&
			sample.usage >= t.memoryDirectorCrisisLastUsage+defaultIdleBenefitFloor)
}

func (t *adaptiveTimer) memoryDirectorObserveCrisisReboundLocked(sample memorySample, state pressureState, observationSequence uint64) {
	if state != pressureStateTriggered {
		t.memoryDirectorResetCrisisReboundLocked()
		return
	}
	if !t.memoryDirectorCrisisReboundEvidenceEligibleLocked(sample, state, observationSequence) {
		return
	}
	if t.memoryDirectorCrisisRebound {
		// The valid new-evidence latch is retained through release-interval waits, executor
		// occupation and pressure preemption. Later same-level or lower samples with no new
		// information must not erase it. Keep tracking the latest valid usage for the
		// post-consumption baseline.
		t.memoryDirectorCrisisLastUsage = sample.usage
		return
	}
	if t.memoryDirectorCrisisReboundWouldArmLocked(sample, state, observationSequence) {
		t.memoryDirectorCrisisRebound = true
	}
	t.memoryDirectorCrisisLastUsage = sample.usage
}

// memoryDirectorConsumeCrisisReboundLocked closes the one-evidence/one-attempt latch after a
// director action actually reached an owner and returned a result (accepted, refused, or
// low-yield) or the planner timed the pending action out. A pressure-preempted or locally
// not-executed request never calls this. The current measured level becomes the new
// baseline/anchor so the high sample that justified the consumed action cannot immediately
// re-open the same latch again; a later, genuinely worse fresh sample may establish a new one.
func (t *adaptiveTimer) memoryDirectorConsumeCrisisReboundLocked(sampleUsage uint64) {
	if !t.memoryDirectorCrisisRebound {
		return
	}
	t.memoryDirectorCrisisRebound = false
	if !t.memoryDirectorCrisisBaselineValid {
		return
	}
	anchor := sampleUsage
	if anchor == 0 {
		anchor = t.memoryDirectorCrisisLastUsage
	}
	if anchor == 0 {
		anchor = t.memoryDirectorCrisisBaselineUsage
	}
	if anchor > 0 {
		t.memoryDirectorCrisisBaselineUsage = anchor
		t.memoryDirectorCrisisLastUsage = anchor
	}
}

// memoryDirectorCanOfferLocked is the gate for Director-held candidates.
//
// In NetworkExtension when the Director owns ordinary reclaim, the old drop-triggered legacy
// idle is no longer submitted ahead of this gate; the same evidence becomes an ordinary
// candidate evaluated by the planner. Explicit emergency/post-close submissions still precede
// the Director step. A candidate is offered only when:
//   - the authorization state is Armed or sustained Triggered, not the first measured trigger
//     edge (that edge belongs to the existing crisis pass and its 35 MiB exit line). A rate
//     forecast below the measured trigger stays at its measured Armed band for this decision,
//     so useful DNS/TUN protection may run while Critical-only Flow cannot. Flow stays
//     Critical-only in the permission table and is constructed only when authorized Triggered;
//     DNS/TUN are Armed-or-above;
//   - the single queue/executor slot is free (no pending request, no running pass) and no
//     explicit post-close obligation is armed or pending its late-return follow-up;
//   - the release-interval throttle has expired;
//   - the Director's own crisis completion cooldown has expired OR this is the narrow exception
//     for a completed crisis pass plus a fresh, substantively worse measurement from the same
//     instance (memoryDirectorCrisisRebound). The exception only reaches the planner; the
//     planner's own per-candidate condition key / low-yield cooldown / exhausted latch still
//     decides whether a candidate becomes an Action. The legacy idle ladder's separate
//     idleCooldownUntil (renewed by a low-yield legacy idle pass) does NOT gate this function;
//     otherwise repeated drop evidence could suspend the Director's independent candidates
//     indefinitely. idleOpportunityLocked still honours that legacy cooldown.
//
// The director's own post-success idle cooldown (memoryDirectorIdleCooldown) deliberately
// does NOT gate this function: the planner must be able to continue from its receipt
// without waiting out the old-idle cooldown.
func (t *adaptiveTimer) memoryDirectorCanOfferLocked(state pressureState, triggered bool, now time.Time) bool {
	return t.memoryDirectorCanOfferWithReceiptContinuationLocked(state, triggered, now, false)
}

// memoryDirectorOwnerReceiptContinuationAllowedLocked is the gate exception for a matchable
// owner-returned receipt in this poll's raw receipt batch (see
// memoryDirectorReceiptIsAppliedOwnerLocked). It does not read the latch: the old evidence latch
// has already been consumed before candidate construction. The planner's existing receipt
// application remains the decision: a positive receipt may reopen a changed-declaration
// continuation, while refusal/low-yield records its existing failure/low-yield cooldown and
// rejects the candidate as cooling-down; a settle/release-pending receipt returns its wait.
// Stale-generation/unmatchable receipts never set this allowance. The Director's crisis
// cooldown still blocks; a legacy idle low-yield cooldown does not.
func (t *adaptiveTimer) memoryDirectorOwnerReceiptContinuationAllowedLocked(state pressureState, triggered bool, now time.Time, matchable bool) bool {
	if !matchable {
		return false
	}
	return t.memoryDirectorCanOfferWithReceiptContinuationLocked(state, triggered, now, true)
}

func (t *adaptiveTimer) memoryDirectorCanOfferWithReceiptContinuationLocked(state pressureState, triggered bool, now time.Time, allowReceiptContinuation bool) bool {
	// The single implementation of the predicate chain lives in memory_diagnostics_wiring.go so
	// the real decision and the optional trace cannot drift. nil attempt = no trace, no allocation.
	return t.memoryDirectorGateEvaluateLocked(state, triggered, now, allowReceiptContinuation, nil)
}

// memoryDirectorReceiptIsAppliedOwnerLocked reports whether Next is about to accept this
// owner-returned receipt for the current pending action (whether its outcome is positive, a
// refusal or low-yield). It mirrors the receipt matching checks in Next/applyReceipt for the
// narrow purpose of allowing candidate construction in the same poll after the latch was
// consumed: only an actually matchable owner receipt may use the receipt-continuation gate;
// stale-generation/ignored receipts may not. If Executed=false or low-yield, planner state
// records the existing failure/low-yield cooldown and rejects any candidate as cooling-down.
func (t *adaptiveTimer) memoryDirectorReceiptIsAppliedOwnerLocked(obs MemoryDirectorObs, receipt MemoryDirectorReceipt) bool {
	if !receipt.OwnerCalled || receipt.Replicate {
		return false
	}
	pending, ok := t.memoryDirector.PendingAction()
	if !ok {
		return false
	}
	wait := receipt.WaitKind
	if wait == "" {
		wait = MemoryDirectorWaitNone
	}
	if !memoryDirectorWaitKindValid(wait) || wait == MemoryDirectorWaitTimeout {
		return false
	}
	if receipt.Generation != obs.Generation || receipt.Generation != pending.Generation ||
		receipt.ActionID != pending.ActionID || receipt.CandidateID != pending.CandidateID {
		return false
	}
	if deadline, hasDeadline := t.memoryDirector.PendingDeadline(); hasDeadline &&
		!receipt.ReceivedAt.IsZero() && !receipt.ReceivedAt.Before(deadline) {
		return false
	}
	return true
}

// memoryDirectorRefreshPermitLocked forms the one execution permit for the current
// instance/resource-generation/pressure-authority state. It runs under t.access and writes the
// new value into the shared MemoryCacheExecutionGate DIRECTLY before returning (a lock-free
// atomic store, never an owner lock). Poll's later callback is only a notification: a delayed or
// blocked notification cannot leave the owner claiming an older permit after this state change.
// The gate write being inside t.access is the synchronization boundary with the owner's
// claim-load under its own lock (revoked first -> refused; loaded first -> action started).
func (t *adaptiveTimer) memoryDirectorRefreshPermitLocked() {
	if t.reclaimStopped {
		return
	}
	if t.memoryDirectorDNSPublishPermit == nil && t.memoryDirectorDNSTrimPermit == nil && t.memoryDirectorDNSRestorePermit == nil {
		return
	}
	if t.memoryDirectorInstanceID == 0 {
		t.memoryDirectorInstanceID = memoryDirectorInstanceSequence.Add(1)
	}
	if t.memoryDirectorDNSGate == nil {
		t.memoryDirectorDNSGate = &adapter.MemoryCacheExecutionGate{}
	}
	level := guardLevelForPressure(t.pressureAuthorizationStateLocked().memoryPressure())
	next := adapter.MemoryCacheExecutionPermit{
		Instance:          t.memoryDirectorInstanceID,
		Level:             uint8(level),
		AuthorityVersion:  uint64(t.memoryDirectorBudgetVersion),
		PolicyGeneration:  t.memoryDirectorDNSPolicyGeneration,
		NetworkGeneration: t.memoryDirectorDNSNetworkGeneration,
		Gate:              t.memoryDirectorDNSGate,
	}
	if t.memoryDirectorPermitValid {
		current := t.memoryDirectorPermit
		if current.Instance == next.Instance && current.Level == next.Level &&
			current.AuthorityVersion == next.AuthorityVersion &&
			current.PolicyGeneration == next.PolicyGeneration && current.NetworkGeneration == next.NetworkGeneration {
			return
		}
	}
	next.PermissionVersion = memoryDirectorPermitSequence.Add(1)
	t.memoryDirectorPermit = next
	t.memoryDirectorPermitValid = true
	// The authoritative revocation/regrant happens here, while t.access is still held, through
	// the shared gate the carried permit names. No wrappable owner callback is on this path.
	t.memoryDirectorDNSGate.Publish(next)
	t.memoryDirectorPermitDirty = true
}

// memoryDirectorRefreshFlowPermitLocked forms the one per-action flow permit for the planner's
// current pending RetireFlow action. A pending action has an exact (owner, flow ID, flow
// generation); the permit is valid only while that pending action exists. When the planner clears
// or replaces the pending action (receipt consumed, level drop, timeout, superseded action), the
// next refresh either bumps PermissionVersion for a new target or marks the old permit for
// revocation. When the shared FlowRetirePermitGate is wired, memoryDirectorApplyFlowPermitLocked
// publishes/revokes it synchronously BEFORE t.access is released (a lock-free CAS only, never an
// owner lock). Callback-only legacy wiring is also invoked before the release where its path
// supports the lock-free owner atomics; the owner-lock retirement stays outside t.access.
func (t *adaptiveTimer) memoryDirectorRefreshFlowPermitLocked() {
	if t.reclaimStopped {
		return
	}
	if t.memoryDirectorFlowPublishPermit == nil && t.memoryDirectorFlowRevokePermit == nil && t.memoryDirectorFlowPermitGate == nil {
		return
	}
	var desired adapter.FlowRetirePermit
	wants := false
	if pending, ok := t.memoryDirector.PendingAction(); ok && pending.Kind == MemoryDirectorKindRetireFlow {
		ownerID, flowID, generation, parsed := memoryDirectorParseFlowCandidateID(pending.CandidateID)
		if parsed {
			if t.memoryDirectorInstanceID == 0 {
				t.memoryDirectorInstanceID = memoryDirectorInstanceSequence.Add(1)
			}
			desired = adapter.FlowRetirePermit{
				Instance:         t.memoryDirectorInstanceID,
				Level:            uint8(guardLevelForPressure(t.pressureAuthorizationStateLocked().memoryPressure())),
				AuthorityVersion: uint64(t.memoryDirectorBudgetVersion),
				OwnerID:          ownerID,
				FlowID:           flowID,
				Generation:       generation,
				AllowActive:      true,
			}
			wants = true
		}
	}
	if !wants {
		if t.memoryDirectorFlowPermitValid {
			t.memoryDirectorFlowPermitValid = false
			t.memoryDirectorFlowPermitDirty = true
		}
		return
	}
	if t.memoryDirectorFlowPermitValid {
		current := t.memoryDirectorFlowPermit
		if current.Instance == desired.Instance && current.Level == desired.Level &&
			current.AuthorityVersion == desired.AuthorityVersion && current.OwnerID == desired.OwnerID &&
			current.FlowID == desired.FlowID && current.Generation == desired.Generation &&
			current.AllowActive == desired.AllowActive {
			return
		}
	}
	desired.PermissionVersion = memoryDirectorFlowPermitSequence.Add(1)
	t.memoryDirectorFlowPermit = desired
	t.memoryDirectorFlowPermitValid = true
	t.memoryDirectorFlowPermitDirty = true
}

// memoryDirectorApplyFlowPermitLocked applies the flow grant/revocation to the shared lock-free
// gate. Caller holds t.access. This is the scheduler side of the explicit sync boundary: the gate
// transition is synchronously visible before t.access is released, so a stale action waiting at
// the owner cannot start after the scheduler has decided to revoke/replace it. No owner lock is
// touched; only the gate's atomic pointer is CAS-exchanged. If no shared gate is wired (legacy
// callback-only fixture), the dirty flag is left for the post-unlock callback path.
func (t *adaptiveTimer) memoryDirectorApplyFlowPermitLocked() {
	if t.reclaimStopped {
		return
	}
	if !t.memoryDirectorFlowPermitDirty || t.memoryDirectorFlowPermitGate == nil {
		return
	}
	if t.memoryDirectorFlowPermitValid {
		t.memoryDirectorFlowPermitGate.Publish(t.memoryDirectorFlowPermit)
	} else {
		t.memoryDirectorFlowPermitGate.Revoke()
	}
	t.memoryDirectorFlowPermitDirty = false
}

// memoryDirectorStepLocked is called from poll with t.access held, after the existing
// crisis/idle/post-close/pressure submissions. It reads the already-sampled DNS stats
// (taken outside the lock), calls the pure planner and, when it selected an Action, queues
// one reclaimDirector request through the normal queue. It returns the decision for tests.
func (t *adaptiveTimer) memoryDirectorStepLocked(sample memorySample, connections int, state pressureState, triggered bool, stats adapter.MemoryCacheStats) MemoryDirectorDecision {
	// Direct test/legacy callers do not go through poll's pre-sample observationSeq.Add(1);
	// mark this call as its own sample so post-terminal retest ordering still works for them.
	observationSequence := t.observationSeq.Add(1)
	return t.memoryDirectorStepWithFlowsAndTUNLocked(sample, connections, state, triggered, stats, nil, adapter.FlowReclaimSummary{}, adapter.TUNMemoryObservation{}, observationSequence, true, true, true, true, false, nil, false)
}

// memoryDirectorStepWithFlowsLocked is memoryDirectorStepLocked with the connection manager's
// flow snapshot. The DNS-only wrapper above keeps the legacy call sites (and tests) unchanged.
func (t *adaptiveTimer) memoryDirectorStepWithFlowsLocked(sample memorySample, connections int, state pressureState, triggered bool, stats adapter.MemoryCacheStats, flows []adapter.FlowObservation, flowSummary adapter.FlowReclaimSummary) MemoryDirectorDecision {
	observationSequence := t.observationSeq.Add(1)
	return t.memoryDirectorStepWithFlowsAndTUNLocked(sample, connections, state, triggered, stats, flows, flowSummary, adapter.TUNMemoryObservation{}, observationSequence, true, true, true, true, false, nil, false)
}

// memoryDirectorDetailNeed is the detailed owner-read plan for one poll. dns/flows/tun say
// which owner snapshots are worth taking; candidateReady says all providers needed to build
// the independent candidates that remain eligible were included. A Flow return that withholds
// only Flow candidates therefore has flows=false, dns/tun as wired and candidateReady=true.
type memoryDirectorDetailNeed struct {
	dns            bool
	flows          bool
	tun            bool
	candidateReady bool
}

// memoryDirectorDetailNeeds is poll()'s cheap, lock-protected precheck before the detailed
// owner reads (DNS stats, FlowObservations/FlowSummary, TUN observation). Those reads take the
// owners' locks and allocate, so cheap time/cooldown/flow-wait predicates are checked first:
//
//   - a receipt is waiting: all three snapshots revalidate its generation even when the gate
//     cannot open, and a positive receipt may itself be the continuation exception;
//   - the first poll needs one DNS snapshot to seed the policy/network generation and to see
//     a limit lowered before this timer instance existed (restore obligation);
//   - after leaving Triggered, a DNS restore (only once the state is Normal again: Armed is
//     still eligible to trim) or a TUN read-gate release recorded as owed asks only that
//     owner's snapshot. A pending ordinary action does NOT full-scan DNS/Flow/TUN;
//   - in Armed: only DNS/TUN can be offered. The gate is evaluated first (same cheap gate:
//     policy/state/queue/in-flight/post-close/release interval/crisis cooldown); an open gate
//     samples DNS/TUN only, never Flow. A closed time gate or cooldown buys NO detailed scan
//     (apart from the one-time DNS baseline and owed obligations). A pending owner action
//     revalidates only its own provider snapshot;
//   - in sustained Triggered: receipts/pending actions first, then the same cheap gate. Flow
//     enumeration remains Triggered-only (or receipt/return-retest driven);
//   - flowReturnPending withholds only Flow candidates in both Armed and Triggered: take
//     DNS/TUN (independent continuation) and skip the Flow enumeration. flowRetestPending
//     takes the detailed snapshots only when this sample can link the retest and the gate is
//     otherwise open; an invalid/pre-return sample pauses offering and pays nothing.
//
// The predicted authorization state for THIS sample is used for the branch: a Triggered->Armed
// poll therefore does not enumerate Flow, while a first measured entry into Triggered remains
// the crisis edge (the gate rejects it) and skips detailed reads. A rate forecast below the
// measured trigger is evaluated at its measured Armed band (safe DNS/TUN protection only, never
// Flow) until actual measured evidence authorizes the Triggered episode. Time-based blockers
// skip BEFORE the owner reads (r4).
func (t *adaptiveTimer) memoryDirectorDetailNeeds(sample memorySample, observationSequence uint64) memoryDirectorDetailNeed {
	hasDNS := t.memoryDirectorDNSStats != nil
	hasFlows := t.memoryDirectorFlowObservations != nil
	hasTUN := t.memoryDirectorTUNObservation != nil
	if !hasDNS && !hasFlows && !hasTUN {
		return memoryDirectorDetailNeed{}
	}
	t.access.Lock()
	defer t.access.Unlock()
	all := func() memoryDirectorDetailNeed {
		return memoryDirectorDetailNeed{dns: hasDNS, flows: hasFlows, tun: hasTUN, candidateReady: true}
	}
	known := !sample.footprintUnavailable && sample.usage > 0
	dns := hasDNS && !t.memoryDirectorHaveDNSGeneration
	state := t.state
	if t.policyMode == policyModeNetworkExtension && known {
		state = t.nextStateFrom(t.state, sample)
		// Mirror poll's pure growth-rate edge prediction: a sample that poll will escalate
		// (Armed/Normal -> Triggered with triggered=true) is first mapped to its authorization
		// band below. Share pressureGrowthRateTriggered/intervalForStateValue with poll so this
		// precheck cannot drift. pendingPressureBaseline would reset the baseline to this sample
		// in poll, so no growth evidence exists for that poll.
		if state != pressureStateTriggered && t.state != pressureStateTriggered && !t.pendingPressureBaseline {
			forceMinInterval := t.forceMinInterval
			baselineAt := t.pressureBaselineTime
			if state == pressureStateNormal {
				forceMinInterval = false
				if !baselineAt.IsZero() && time.Since(baselineAt) > t.maxInterval {
					baselineAt = time.Time{}
				}
			}
			interval := t.intervalForStateValue(state, forceMinInterval, baselineAt)
			if pressureGrowthRateTriggered(sample, t.pressureBaseline, t.state, false,
				baselineAt, t.memoryLimit, t.minInterval, interval, time.Now()) {
				state = pressureStateTriggered
			}
		}
	}
	if t.policyMode == policyModeNetworkExtension {
		// The predicted Triggered above is the effective warning band. Only measured evidence
		// authorizes destructive Director permissions, so the precheck mirrors poll's
		// authorization band (Armed at 38 MiB for a rate forecast) before choosing owner reads.
		state = t.predictedPressureAuthorizationStateLocked(sample, state)
	}
	if len(t.memoryDirectorReceipts) > 0 {
		if t.policyMode == policyModeNetworkExtension && (state != pressureStateTriggered || t.state != pressureStateTriggered) {
			// Receipt settlement in Normal/Armed revalidates only the independent DNS/TUN
			// owners. Flow enumeration remains Triggered-only. In Armed an accepted positive
			// receipt may reopen DNS/TUN continuation in this same poll, so those providers
			// are candidateReady; Normal has no owner-candidate offers (ordinary is separate).
			return memoryDirectorDetailNeed{dns: hasDNS, tun: hasTUN, candidateReady: state == pressureStateArmed}
		}
		return all()
	}
	if state == pressureStateTriggered && t.state != pressureStateTriggered {
		// This poll is the Triggered edge: the crisis pass owns it and the gate rejects it.
		// Do not pay for owner detail reads because the predicted state crossed the line now.
		return memoryDirectorDetailNeed{dns: dns}
	}
	if state != pressureStateTriggered {
		// Normal/Armed. A DNS budget lowered while eligible (Armed/Triggered) is restored
		// only after the state drops back to Normal; an Armed poll must not cancel the trim
		// it was just allowed to perform. A TUN Critical freeze obligation still asks for
		// its owner snapshot at Armed/Normal so leaving Triggered can release it.
		tun := hasTUN && t.memoryDirectorTUNFreezeOwed
		if state == pressureStateNormal && t.memoryDirectorDNSRestoreOwed {
			dns = true
		}
		if !known {
			return memoryDirectorDetailNeed{dns: dns, tun: tun}
		}
		if pending, ok := t.memoryDirector.PendingAction(); ok {
			// Pending ordinary needs no owner snapshot: the layered executor re-reads the
			// real resources itself. Other eligible kinds only validate their own provider;
			// Flow is not enumerated below Triggered.
			switch pending.Kind {
			case MemoryDirectorKindDNSCacheTrim:
				return memoryDirectorDetailNeed{dns: hasDNS, tun: tun}
			case MemoryDirectorKindTUNPoolTrim:
				return memoryDirectorDetailNeed{dns: dns, tun: hasTUN}
			case MemoryDirectorKindOrdinaryLayeredReclaim:
				// Keep DNS generation revalidation for the pending ordinary action (a stale
				// owner generation must still cancel it); do not full-scan Flow/TUN here.
				return memoryDirectorDetailNeed{dns: hasDNS, tun: tun}
			default:
				return memoryDirectorDetailNeed{dns: hasDNS, tun: hasTUN}
			}
		}
		retestPending := t.memoryDirectorPendingFlowReturnRetestLocked()
		if retestPending != nil {
			linkable := false
			for _, record := range t.memoryDirectorFlowReturns {
				if record == nil || record.Retest != nil || record.NextDecision != nil {
					continue
				}
				if record.CompletedAt == nil && record.TimedOutAt == nil {
					continue
				}
				if observationSequence > record.TerminalObservationSequence {
					linkable = true
					break
				}
			}
			if !linkable {
				return memoryDirectorDetailNeed{dns: dns, tun: tun}
			}
		}
		if state != pressureStateArmed {
			return memoryDirectorDetailNeed{dns: dns, tun: tun}
		}
		now := t.clockNow()
		if !t.memoryDirectorGateEvaluateLocked(state, false, now, false, nil) {
			return memoryDirectorDetailNeed{dns: dns, tun: tun}
		}
		// The Armed gate can only offer DNS/TUN owner candidates (Flow stays Critical-only).
		// A pending flow return still withholds only Flow; it does not block these independent
		// holders and must not cause a Flow enumeration in this band.
		return memoryDirectorDetailNeed{dns: hasDNS, tun: hasTUN, candidateReady: true}
	}
	if !known {
		return memoryDirectorDetailNeed{dns: dns}
	}
	// A pending Director action needs its owner/generation revalidated while it is in flight;
	// that is the one executor-busy case that still takes the detailed snapshots. Busy from a
	// legacy pass (crisis/idle/pressure/postclose) does not.
	if _, pending := t.memoryDirector.PendingAction(); pending {
		return all()
	}
	retestPending := t.memoryDirectorPendingFlowReturnRetestLocked()
	if retestPending != nil {
		linkable := false
		for _, record := range t.memoryDirectorFlowReturns {
			if record == nil || record.Retest != nil || record.NextDecision != nil {
				continue
			}
			if record.CompletedAt == nil && record.TimedOutAt == nil {
				continue
			}
			if observationSequence > record.TerminalObservationSequence {
				linkable = true
				break
			}
		}
		if !linkable {
			return memoryDirectorDetailNeed{dns: dns}
		}
	}
	// Evaluate the same pure gate the step will evaluate. This is cheap (no owner reads) and
	// includes the release interval and crisis cooldown exceptions. If it cannot open, none
	// of the details can serve a candidate this poll. The step calls
	// ObserveCrisisRebound before this gate; a fresh worse sample inside the cooldown can arm
	// the latch, so predict that pure decision and only then pay for details.
	now := t.clockNow()
	gateWillOpen := t.memoryDirectorGateEvaluateLocked(state, false, now, false, nil)
	if !gateWillOpen && t.memoryDirectorCrisisReboundWouldArmLocked(sample, state, observationSequence) {
		previousRebound := t.memoryDirectorCrisisRebound
		t.memoryDirectorCrisisRebound = true // pure gate read; restored before returning under t.access
		gateWillOpen = t.memoryDirectorGateEvaluateLocked(state, false, now, false, nil)
		t.memoryDirectorCrisisRebound = previousRebound
	}
	if !gateWillOpen {
		return memoryDirectorDetailNeed{dns: dns}
	}
	if retestPending != nil {
		// This sample links a post-terminal retest and may reopen candidate offering in the
		// same step, so only now is paying for all owner details justified.
		return all()
	}
	if t.memoryDirectorPendingFlowReturnLocked() != nil {
		// Only Flow candidates are withheld. DNS/TUN have their own generation/permit/ledger
		// and stay independently offerable; do not enumerate the waiting Flow owner.
		return memoryDirectorDetailNeed{dns: hasDNS, tun: hasTUN, candidateReady: true}
	}
	return all()
}

// flowsSampled reports whether this poll's caller actually took the flow observation (and
// summary) snapshot. poll() skips it while the previously published pressure is not Critical
// because the offer gate cannot be open in that band; the direct wrappers above always pass
// true because their caller supplied the flows explicitly. A false value must not be compared
// with the stored flow owner/generation: a zero summary is "not observed", not a new owner.
// detailsSampled is the same contract for the DNS stats and TUN observation: false means the
// caller's lazy-observation precheck skipped them, so a zero value is not an unavailable owner.
func (t *adaptiveTimer) memoryDirectorStepWithFlowsAndTUNLocked(sample memorySample, connections int, state pressureState, triggered bool, stats adapter.MemoryCacheStats, flows []adapter.FlowObservation, flowSummary adapter.FlowReclaimSummary, tunObservation adapter.TUNMemoryObservation, observationSequence uint64, flowsSampled bool, dnsSampled bool, tunSampled bool, detailsSampled bool, ordinaryOpportunity bool, carrierStates []MemoryDirectorCarrierState, carrierStatesSampled bool) MemoryDirectorDecision {
	now := t.clockNow()
	t.memoryDirectorEnsureInstanceLocked()
	crisisReboundWasLatched := t.memoryDirectorCrisisRebound
	t.memoryDirectorObserveCrisisReboundLocked(sample, state, observationSequence)
	crisisReboundArmedNow := !crisisReboundWasLatched && t.memoryDirectorCrisisRebound
	if t.memoryDirectorRefreshFlowReturnsLocked(now, observationSequence) && t.timer != nil && !t.reclaimStopped {
		// A poll can be the observation that first sees an accepted flow return complete or
		// time out. The confirming sample itself must not become the retest, so ask for the
		// next observation at the urgent floor instead of leaving that to the regular ladder.
		t.resetPollAfterEvent()
	}
	flowReturnPending := t.memoryDirectorPendingFlowReturnLocked()
	if dnsSampled {
		if !t.memoryDirectorHaveDNSGeneration || stats.PolicyGeneration != t.memoryDirectorDNSPolicyGeneration || stats.NetworkGeneration != t.memoryDirectorDNSNetworkGeneration {
			t.advanceMemoryDirectorDNSGeneration()
			t.memoryDirectorHaveDNSGeneration = true
			t.memoryDirectorDNSPolicyGeneration = stats.PolicyGeneration
			t.memoryDirectorDNSNetworkGeneration = stats.NetworkGeneration
		}
		// Carry the exit-time restore obligation across polls where the lazy gate skips the
		// detailed DNS snapshot. Only a sampled ledger may set or clear it.
		if stats.Available && stats.ConfiguredLimitBytes > 0 {
			t.memoryDirectorDNSRestoreOwed = stats.LimitBytes < stats.ConfiguredLimitBytes
		}
	}
	if t.memoryDirectorFlowObservations != nil && flowsSampled {
		if !t.memoryDirectorHaveFlowGeneration || flowSummary.OwnerID != t.memoryDirectorFlowOwner || flowSummary.Generation != t.memoryDirectorFlowGeneration {
			t.memoryDirectorHaveFlowGeneration = true
			t.memoryDirectorFlowOwner = flowSummary.OwnerID
			t.memoryDirectorFlowGeneration = flowSummary.Generation
			t.advanceMemoryDirectorDNSGeneration()
		}
	}
	if t.memoryDirectorTUNObservation != nil && tunSampled {
		if !t.memoryDirectorHaveTUNGeneration || tunObservation.Generation != t.memoryDirectorTUNGeneration ||
			tunObservation.Available != t.memoryDirectorTUNLastObservation.Available {
			if t.memoryDirectorHaveTUNGeneration && tunObservation.Generation != t.memoryDirectorTUNGeneration {
				// The binding has already released the retired owner's read gate (with its
				// generation check). The successor has not been trimmed, so no freeze is owed
				// from here; keeping the bit would make Armed polls read TUN forever.
				t.memoryDirectorTUNFreezeOwed = false
			}
			t.memoryDirectorHaveTUNGeneration = true
			t.memoryDirectorTUNGeneration = tunObservation.Generation
			t.advanceMemoryDirectorDNSGeneration()
		}
		t.memoryDirectorTUNLastObservation = tunObservation
	}
	t.memoryDirectorRefreshPermitLocked()
	footprint := sample.usage
	known := !sample.footprintUnavailable && sample.usage > 0
	if !known {
		footprint = 0
	}
	obs := MemoryDirectorObs{
		At:                  now,
		FootprintBytes:      footprint,
		Known:               known,
		Level:               guardLevelForPressure(state.memoryPressure()),
		Connections:         connections,
		Generation:          t.currentMemoryDirectorDNSGeneration(),
		PolicyVersion:       memoryDirectorWiringPolicyVersion,
		BudgetVersion:       t.memoryDirectorBudgetVersion,
		BudgetEpoch:         uint64(t.memoryDirectorBudgetVersion),
		Source:              MemoryDirectorSourceOrdinary,
		InstanceID:          t.memoryDirectorInstanceID,
		LifecycleGeneration: t.memoryDirectorLifecycleGeneration,
	}
	// Pending ordinary evidence is tied to the observation identity it was admitted under.
	// Fresh evidence from this poll is the current sample (metadata is written below); carried
	// evidence must still match the generation/policy/budget THIS step will hand the planner.
	if t.ordinaryEvidencePending && !t.ordinaryEvidenceThisPoll &&
		(t.ordinaryEvidenceGeneration != obs.Generation ||
			t.ordinaryEvidencePolicyVersion != uint64(obs.PolicyVersion) ||
			t.ordinaryEvidenceBudgetEpoch != obs.BudgetEpoch) {
		t.clearOrdinaryEvidenceLocked()
		ordinaryOpportunity = false
	}
	// Link a valid post-terminal retest using THIS poll sample's sequence before candidate
	// construction. A terminal record waiting for that sample keeps candidates paused; the same
	// sample that links Retest is allowed to re-open candidate offering.
	t.memoryDirectorLinkFlowReturnRetestsLocked(obs, observationSequence)
	flowRetestPending := t.memoryDirectorPendingFlowReturnRetestLocked()
	// Take this poll's raw owner receipts BEFORE constructing candidates. An owner-called
	// receipt consumes the one-evidence latch at this boundary, not after Next has already built
	// candidates from the old latch. A receipt that Next is about to actually credit as a
	// positive release may instead use the separate positive-continuation gate (which does not
	// read the latch) so the planner's existing receipt credit / changed-declaration reopening
	// still works in the same poll.
	receipts := t.memoryDirectorReceipts
	t.memoryDirectorReceipts = nil
	ownerCalledInBatch := false
	ownerReceiptContinuation := false
	for index := range receipts {
		receipt := receipts[index]
		if !receipt.OwnerCalled || receipt.Replicate {
			continue
		}
		ownerCalledInBatch = true
		if t.memoryDirectorReceiptIsAppliedOwnerLocked(obs, receipt) {
			ownerReceiptContinuation = true
		}
	}
	if ownerCalledInBatch {
		// The owner was really called, even when Next will ignore the receipt as stale-
		// generation/unmatchable or not credit it. Consume the latch before candidate
		// construction, and anchor the baseline/last usage to this poll's sample.
		t.memoryDirectorConsumeCrisisReboundLocked(sample.usage)
	}
	var diagnosticOffer *MemoryDiagnosticOffer
	if t.memoryDiagnosticsEnabled() {
		diagnosticOffer = &MemoryDiagnosticOffer{
			At:                  now,
			ObservationSequence: observationSequence,
			Generation:          obs.Generation,
			InstanceID:          obs.InstanceID,
			LifecycleGeneration: obs.LifecycleGeneration,
			Known:               known,
			FootprintBytes:      obs.FootprintBytes,
			Connections:         connections,
			PolicyMode:          t.policyMode.String(),
			State:               state.String(),
			Triggered:           triggered,
		}
	}
	var candidates []MemoryDirectorCandidate
	offerAllowed := false
	// flowReturnPending withholds the flow candidates below (their completion would depend on
	// the old flow's copy owners/disposal already returning). It is not a precondition for the
	// independent DNS/TUN holders; only flowRetestPending, which lasts until the next valid
	// post-terminal sample links the retest, still pauses the whole offer.
	if known && flowRetestPending == nil {
		if diagnosticOffer != nil {
			diagnosticOffer.ReachedGate = true
			diagnosticOffer.GateContext = t.memoryDiagnosticGateContextLocked(now, triggered, ownerReceiptContinuation)
			var attempt MemoryDiagnosticGateAttempt
			offerAllowed = t.memoryDirectorGateEvaluateLocked(state, triggered, now, false, &attempt)
			diagnosticOffer.GateAttempts = append(diagnosticOffer.GateAttempts, attempt)
			if !offerAllowed {
				var continuationAttempt MemoryDiagnosticGateAttempt
				offerAllowed = t.memoryDirectorGateEvaluateLocked(state, triggered, now, ownerReceiptContinuation, &continuationAttempt)
				diagnosticOffer.GateAttempts = append(diagnosticOffer.GateAttempts, continuationAttempt)
			}
		} else {
			// The historical boolean gate, unchanged, when diagnostics are off.
			offerAllowed = t.memoryDirectorCanOfferLocked(state, triggered, now) ||
				t.memoryDirectorOwnerReceiptContinuationAllowedLocked(state, triggered, now, ownerReceiptContinuation)
		}
	}
	// The gate evaluation itself is cheap predicates and stays visible in diagnostics even on a
	// poll that deliberately skipped the detailed owner reads. Only a sampled poll may build a
	// candidate from those snapshots.
	gateAllowed := offerAllowed
	offerAllowed = offerAllowed && detailsSampled
	// The ordinary layered gate is the legacy drop/shrink evidence that poll computed (it
	// already checked the resume line, legacy idle cooldowns and busy flags). Outside sustained
	// Triggered the normal gate rejects purely because state!=Triggered; evaluate the same
	// remaining safety gate conditions as if Triggered (queue/in-flight/post-close/interval/
	// crisis cooldown). No detailed DNS/flow/TUN snapshot is required for this composite
	// candidate; its executor re-reads the real resources.
	ordinaryGateAllowed := false
	if ordinaryOpportunity && known && flowRetestPending == nil {
		if state == pressureStateTriggered {
			ordinaryGateAllowed = gateAllowed
		} else {
			ordinaryGateAllowed = t.memoryDirectorGateEvaluateLocked(pressureStateTriggered, false, now, false, nil)
		}
	}
	if ordinaryGateAllowed {
		costRank := memoryDirectorOrdinaryCostRank
		if t.memoryDirectorOrdinaryCostRankOverride != nil {
			costRank = *t.memoryDirectorOrdinaryCostRankOverride
		}
		candidates = append(candidates, memoryDirectorOrdinaryCandidate(obs.Generation, costRank))
	}
	var supplies []MemoryDiagnosticSupply
	if offerAllowed {
		// The per-provider inventory mirrors exactly the candidate builders below; it is only
		// retained when the optional diagnostics feed is installed. It never changes a
		// candidate: "not-wired", "owner-unavailable", "empty", "invalid-observation",
		// "generation-mismatch" and "no-idle-capacity" are the distinguishable supply
		// outcomes of this gate-open step.
		dnsSupply := MemoryDiagnosticSupply{Provider: "dns", Wired: t.memoryDirectorDNSStats != nil}
		if dnsSupply.Wired {
			candidate, reason, ok := memoryDirectorDNSCacheOfferAtLevel(stats, footprint, t.effectiveThresholds().trigger, obs.Generation, obs.Level)
			dnsSupply.Reason = reason
			if ok {
				candidates = append(candidates, candidate)
				dnsSupply.Offered = 1
				dnsSupply.EstimateBytes = candidate.EstimateBytes
				dnsSupply.TargetBytes = candidate.TargetBytes
			}
		} else {
			dnsSupply.Reason = memoryDirectorSupplyReasonNotWired
		}

		flowSupply := MemoryDiagnosticSupply{Provider: "flow", Wired: t.memoryDirectorFlowObservations != nil}
		if !flowSupply.Wired {
			flowSupply.Reason = memoryDirectorSupplyReasonNotWired
		} else if flowReturnPending != nil {
			// A second retire-flow while the previous flow's copy owners/disposal are still
			// unwinding would depend on that old flow completion; keep it withheld. The Flow
			// enumeration is deliberately not sampled in this poll (r4): DNS and TUN are
			// independent (own generations, permits, shared groups and ledgers).
			flowSupply.Reason = memoryDirectorSupplyReasonFlowReturnPending
		} else if !flowsSampled {
			flowSupply.Reason = memoryDirectorSupplyReasonNotSampled
		} else {
			flowSupply.Observed = len(flows)
			for _, flow := range flows {
				if candidate, ok := memoryDirectorFlowCandidate(flow, obs.Generation); ok {
					candidates = append(candidates, candidate)
					flowSupply.Offered++
				}
			}
			switch {
			case flowSupply.Observed == 0:
				flowSupply.Reason = memoryDirectorSupplyReasonEmpty
			case flowSupply.Offered == 0:
				flowSupply.Reason = memoryDirectorSupplyReasonInvalidObservation
			default:
				flowSupply.Reason = memoryDirectorSupplyReasonOffered
			}
		}

		tunSupply := MemoryDiagnosticSupply{Provider: "tun", Wired: t.memoryDirectorTUNObservation != nil}
		switch {
		case !tunSupply.Wired:
			tunSupply.Reason = memoryDirectorSupplyReasonNotWired
		case !tunObservation.Available:
			tunSupply.Reason = memoryDirectorSupplyReasonUnavailable
		case !t.memoryDirectorHaveTUNGeneration || tunObservation.Generation != t.memoryDirectorTUNGeneration:
			tunSupply.Reason = memoryDirectorSupplyReasonGenerationMismatch
		default:
			if candidate, ok := memoryDirectorTUNCandidateAtLevel(tunObservation, obs.Generation, obs.Level); ok {
				candidates = append(candidates, candidate)
				tunSupply.Offered = 1
				tunSupply.EstimateBytes = candidate.EstimateBytes
				tunSupply.TargetBytes = candidate.TargetBytes
				tunSupply.Reason = memoryDirectorSupplyReasonOffered
			} else {
				tunSupply.Reason = memoryDirectorSupplyReasonNoIdleCapacity
			}
		}

		if diagnosticOffer != nil {
			supplies = []MemoryDiagnosticSupply{dnsSupply, flowSupply, tunSupply}
		}
	}
	if diagnosticOffer != nil && ordinaryGateAllowed {
		supplies = append(supplies, MemoryDiagnosticSupply{
			Provider: "ordinary", Wired: true, Offered: 1, Reason: memoryDirectorSupplyReasonOffered,
		})
	}
	if diagnosticOffer != nil {
		flowCandidatesWithheld := t.memoryDirectorFlowObservations != nil && flowReturnPending != nil
		diagnosticOffer.Preconditions = memoryDiagnosticOfferPreconditions(known, detailsSampled, flowCandidatesWithheld, flowRetestPending == nil)
		diagnosticOffer.CandidatesBuilt = len(candidates)
		diagnosticOffer.Offered = offerAllowed || ordinaryGateAllowed
		diagnosticOffer.Supplies = supplies
	}
	// The candidate slice is a complete inventory only when the offer gate actually ran and
	// every provider that can yield one-shot flow candidates was sampled. A closed gate or an
	// unsampled flow provider means "not offered this poll", not "the holder exited": the
	// planner must not prune a live flow's failure/timeout/cancel backoff from such a poll.
	obs.CandidatesIncomplete = !offerAllowed ||
		(t.memoryDirectorFlowObservations != nil && (!flowsSampled || flowReturnPending != nil))
	obs.PendingReturnSharedGroups = t.memoryDirectorPendingFlowReturnSharedGroupsLocked()
	obs.CarrierStates = carrierStates
	obs.CarrierStatesComplete = carrierStatesSampled
	decision := t.memoryDirector.Next(obs, candidates, receipts)
	if decision.Sequence == 0 {
		// Next rejected this observation before consuming any input (a backward wall clock, or
		// a nil planner). Its Sequence stays zero on that early return. Keep the receipts owed
		// by the last accepted action instead of dropping them; the next accepted observation
		// will apply them. An accepted Next always assigns sequence >= 1 before touching receipts.
		t.memoryDirectorReceipts = receipts
	}
	// Owner-called receipts were already consumed before candidate construction. A planner
	// timeout has no receipt, so it consumes the latch here after Next (existing timeout /
	// shared-group accounting already ran inside Next; this only clears the latch and anchors).
	if decision.Outcome == MemoryDirectorOutcomeTimedOut {
		t.memoryDirectorConsumeCrisisReboundLocked(sample.usage)
	}
	ordinaryExplicitlyRejected := false
	if ordinaryOpportunity {
		for _, rejected := range decision.Rejected {
			if rejected.CandidateID == memoryDirectorOrdinaryCandidateID &&
				rejected.Reason != "eligible-not-selected" {
				ordinaryExplicitlyRejected = true
				break
			}
		}
	}
	if ordinaryOpportunity && ordinaryExplicitlyRejected {
		// Only an explicit veto rejects ordinary (low-yield cooldown/exhausted, stale
		// generation, shared-group etc). eligible-not-selected means it was eligible but a
		// different candidate won ordering; that is equivalent to an independent candidate
		// running first and keeps the unconsumed evidence for a later poll.
		t.clearOrdinaryEvidenceLocked()
	} else if t.ordinaryEvidencePending && ordinaryOpportunity {
		// Still unconsumed (gate closed/busy/independent candidate selected). Keep it under
		// this accepted observation's identity for the next poll; selection below clears it.
		t.ordinaryEvidenceGeneration = obs.Generation
		t.ordinaryEvidencePolicyVersion = uint64(obs.PolicyVersion)
		t.ordinaryEvidenceBudgetEpoch = obs.BudgetEpoch
		t.ordinaryEvidenceThisPoll = false
	}
	if gateAllowed && !detailsSampled && state == pressureStateTriggered && decision.Kind == MemoryDirectorDecisionStop {
		// Do not pass a skipped detailed observation off as "no candidate was offered": the gate
		// was not evaluated this poll (executor/queue busy, cooldown or another gate condition).
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = "director detailed observations deferred this poll: gate not evaluated; the next observation can offer"
		decision.DeadlineSignal = MemoryDirectorSignalNextObservation
	} else if flowReturnPending != nil && decision.Kind == MemoryDirectorDecisionStop {
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = fmt.Sprintf("flow return pending action=%s: copyOwners=%d/%d disposalDone=%t; wait until %s",
			flowReturnPending.ActionID, flowReturnPending.CopyOwnersRemaining, flowReturnPending.CopyOwnersTotal,
			flowReturnPending.DisposalDone, flowReturnPending.Deadline.UTC().Format(time.RFC3339Nano))
		decision.DeadlineSignal = MemoryDirectorSignalFlowReturn
		decision.WaitUntil = flowReturnPending.Deadline
		decision.ActionID = flowReturnPending.ActionID
	} else if flowRetestPending != nil && decision.Kind == MemoryDirectorDecisionStop {
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = fmt.Sprintf("flow return retest pending action=%s: terminal state=%s retestState=%s; awaiting first valid post-terminal sample",
			flowRetestPending.ActionID, flowRetestPending.State, flowRetestPending.RetestState)
		decision.DeadlineSignal = MemoryDirectorSignalFlowReturn
		decision.ActionID = flowRetestPending.ActionID
	}
	t.memoryDirectorRecordDecisionLocked(decision)
	t.memoryDirectorFinishFlowReturnLinksLocked(decision)
	// Build/refresh/revoke the single-flow permit to match the planner's pending action BEFORE a
	// newly selected request is enqueued. A revocation or re-grant therefore always has a new
	// PermissionVersion, and a request carries the exact permit that was published for it.
	t.memoryDirectorRefreshFlowPermitLocked()
	t.memoryDirectorApplyFlowPermitLocked()
	if tunSampled {
		t.memoryDirectorRefreshTUNPermitLocked(tunObservation)
	} else if state != pressureStateTriggered {
		// A state exit still revokes the published TUN permit without reading the owner; the
		// observation is stale only for the "wants" decision, and Next has already revoked the
		// pending action, so this can only close, never open, the gate.
		t.memoryDirectorRefreshTUNPermitLocked(t.memoryDirectorTUNLastObservation)
	}

	if decision.Kind == MemoryDirectorDecisionAction {
		if decision.Action.Kind == MemoryDirectorKindOrdinaryLayeredReclaim {
			// The Director has just consumed the pending/fresh drop evidence. Stamp the legacy
			// lastRelease now, after the gate, so the release-interval throttle still spaces
			// this action from the next one and the same drop can never be selected twice.
			t.clearOrdinaryEvidenceLocked()
			t.lastRelease = now
		}
		request := &reclaimRequest{
			kind:                      reclaimDirector,
			sample:                    sample,
			connections:               connections,
			directorAction:            decision.Action,
			directorPolicyGeneration:  stats.PolicyGeneration,
			directorNetworkGeneration: stats.NetworkGeneration,
		}
		if t.memoryDirectorPermitValid {
			request.directorPermit = t.memoryDirectorPermit
			request.directorPermitValid = true
		}
		if decision.Action.Kind == MemoryDirectorKindRetireFlow && t.memoryDirectorFlowPermitValid {
			request.directorFlowPermit = t.memoryDirectorFlowPermit
			request.directorFlowPermitValid = true
		}
		if memoryDirectorIsTUNTrim(decision.Action) && t.memoryDirectorTUNPermitValid {
			request.directorTUNPermit = t.memoryDirectorTUNPermit
			request.directorTUNPermitValid = true
			ready := make(chan struct{})
			request.directorTUNPermitReady = ready
			t.memoryDirectorTUNPermitReady = ready
		}
		t.enqueueReclaimLocked(request)
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:             now,
			Event:          "queued",
			ActionID:       decision.Action.ActionID,
			CandidateID:    decision.Action.CandidateID,
			Generation:     decision.Action.Generation,
			Reason:         decision.Action.Reason,
			RequestedBytes: decision.Action.EstimateBytes,
			TargetBytes:    decision.Action.TargetBytes,
			FootprintBytes: decision.Action.FootprintBytes,
			BudgetVersion:  decision.Action.BudgetVersion,
		})
	}

	// If the planner cancelled its pending action (level drop / new generation) before the
	// executor picked up the queued request, remove the queued request too. Otherwise the
	// executor would run a side effect the planner already revoked. The planner has already
	// returned the cancellation decision; no receipt is invented for it.
	if request := t.pendingReclaim; request != nil && request.kind == reclaimDirector {
		pending, ok := t.memoryDirector.PendingAction()
		if !ok || pending.ActionID != request.directorAction.ActionID {
			t.pendingReclaim = nil
			t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
				At:          now,
				Event:       "queue-cancelled",
				ActionID:    request.directorAction.ActionID,
				CandidateID: request.directorAction.CandidateID,
				Generation:  request.directorAction.Generation,
				Outcome:     MemoryDirectorOutcomeCancelled,
				Reason:      "planner cancelled the pending action before the queued request started",
			})
			t.pressureCallbacks.Done()
		}
	}
	if dnsSampled {
		t.memoryDirectorMaybeRestoreLocked(state, known, stats, now)
	}
	if diagnosticOffer != nil {
		diagnosticOffer.DecisionKind = decision.Kind.String()
		diagnosticOffer.DecisionReason = decision.Reason
		diagnosticOffer.DecisionSequence = decision.Sequence
		diagnosticOffer.ActionID = decision.ActionID
		diagnosticOffer.DedupKey = decision.DedupKey
		diagnosticOffer.Outcome = string(decision.Outcome)
		diagnosticOffer.ReceiptApplied = decision.ReceiptApplied
		diagnosticOffer.CreditedBytes = decision.CreditedBytes
		diagnosticOffer.RemainingEstimateBytes = decision.RemainingEstimateBytes
		diagnosticOffer.PendingActionID = decision.PendingActionID
		diagnosticOffer.WaitUntil = decision.WaitUntil
		diagnosticOffer.DeadlineSignal = string(decision.DeadlineSignal)
		diagnosticOffer.IgnoredReceipts = decision.IgnoredReceipts
		diagnosticOffer.IgnoredReason = decision.IgnoredReason
		for _, rejected := range decision.Rejected {
			diagnosticOffer.Rejected = append(diagnosticOffer.Rejected, MemoryDiagnosticRejected{
				CandidateID:   rejected.CandidateID,
				Kind:          string(rejected.Kind),
				Owner:         rejected.Owner,
				Generation:    rejected.Generation,
				EstimateBytes: rejected.EstimateBytes,
				TargetBytes:   rejected.TargetBytes,
				Available:     rejected.Available,
				Reason:        rejected.Reason,
				CooldownUntil: rejected.CooldownUntil,
			})
		}
		if decision.Retest != nil {
			diagnosticOffer.Retest = &MemoryDiagnosticRetest{
				ActionID:             decision.Retest.ActionID,
				ObservationSequence:  observationSequence,
				ObservedAt:           decision.Retest.ObservedAt,
				FootprintBytes:       decision.Retest.FootprintBytes,
				BeforeFootprintBytes: decision.Retest.BeforeFootprintBytes,
				DeltaBytes:           decision.Retest.DeltaBytes,
				Known:                decision.Retest.Known,
			}
		}
		for _, late := range decision.LateReceipts {
			diagnosticOffer.LateReceipts = append(diagnosticOffer.LateReceipts, MemoryDiagnosticLateReceipt{
				ActionID:            late.ActionID,
				CandidateID:         late.CandidateID,
				Generation:          late.Generation,
				Executed:            late.Executed,
				RequestedBytes:      late.RequestedBytes,
				ActualReleasedBytes: late.ActualReleasedBytes,
				WaitKind:            string(late.WaitKind),
				ReceivedAt:          late.ReceivedAt,
			})
		}
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind:                     MemoryDiagnosticEventOffer,
			At:                       now,
			InstanceID:               obs.InstanceID,
			LifecycleGeneration:      obs.LifecycleGeneration,
			Generation:               obs.Generation,
			GenerationKnown:          true,
			ObservationSequence:      observationSequence,
			ObservationSequenceKnown: true,
			ActionID:                 decision.ActionID,
			Offer:                    diagnosticOffer,
		})
	}
	// The crisis-rebound latch is set at its actual decision point (above). Record the first
	// sample that armed it, with the completed observation-sequence fence and the baseline.
	if crisisReboundArmedNow {
		rebound := &MemoryDiagnosticRebound{
			Source:                  "crisis-latch",
			Event:                   "first-rise",
			ObservationSequence:     observationSequence,
			Generation:              obs.Generation,
			SampleAt:                now,
			BaseObservationSequence: t.memoryDirectorCrisisCompletedSeq,
			BaseFootprintBytes:      t.memoryDirectorCrisisBaselineUsage,
			FootprintBytes:          sample.usage,
			DeltaBytes:              int64(sample.usage) - int64(t.memoryDirectorCrisisBaselineUsage),
			CompletedSequence:       t.memoryDirectorCrisisCompletedSeq,
		}
		if !t.memoryDirectorCrisisCompletedAt.IsZero() {
			rebound.SinceCompletion = int64(now.Sub(t.memoryDirectorCrisisCompletedAt))
		}
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind:                     MemoryDiagnosticEventRebound,
			At:                       now,
			InstanceID:               t.memoryDirectorInstanceID,
			LifecycleGeneration:      t.memoryDirectorLifecycleGeneration,
			Generation:               obs.Generation,
			GenerationKnown:          true,
			ObservationSequence:      observationSequence,
			ObservationSequenceKnown: true,
			Rebound:                  rebound,
		})
	}
	t.memoryDiagnosticObserveReboundLocked(obs, observationSequence, decision, now)
	return decision
}

// memoryDirectorMaybeRestoreLocked schedules the restore action when pressure is Normal again
// (<30 MiB) and the owner's ledger still shows a lowered effective limit. Armed is still a
// permitted DNS trim band, so leaving Triggered for Armed must not immediately restore the
// budget and cancel the trim that band was allowed to perform.
//
// It is deliberately NOT a poll-lock owner call. It queues reclaimDirectorRestore through
// the existing executor path; the actual RestoreMemoryCacheBudget call and its receipt are
// recorded by runDirectorRestore. The conditions make the restore:
//   - only when a valid sample moved the state to Normal (DNS trimming is Armed/Triggered);
//   - only when the owner reports ConfiguredLimitBytes > LimitBytes;
//   - only when the single queue/executor slot is free and no explicit obligation is armed
//     (so a pending trim can never be followed by restore-then-trim, and a queued trim is
//     cancelled by the planner first if the level fell);
//   - at most once per failed attempt: a miss/failed restore sets memoryDirectorRestoreRetryAt
//     to one release interval; after a successful restore the stats show Limit==Configured
//     and no later poll enqueues another restore.
func (t *adaptiveTimer) memoryDirectorMaybeRestoreLocked(state pressureState, known bool, stats adapter.MemoryCacheStats, now time.Time) {
	if (t.memoryDirectorDNSRestore == nil && t.memoryDirectorDNSRestorePermit == nil) || t.policyMode != policyModeNetworkExtension {
		return
	}
	if !known || state != pressureStateNormal {
		return
	}
	if !stats.Available || stats.ConfiguredLimitBytes <= 0 || stats.LimitBytes >= stats.ConfiguredLimitBytes {
		return
	}
	if t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone {
		return
	}
	if t.crisisInFlight || t.pressureInFlight || t.idleInFlight || t.postCloseInFlight ||
		t.postCloseRequested || t.postCloseResume != nil || len(t.postCloseLateObservations) > 0 {
		return
	}
	if now.Before(t.memoryDirectorRestoreRetryAt) {
		return
	}
	request := &reclaimRequest{kind: reclaimDirectorRestore}
	if t.memoryDirectorPermitValid {
		request.directorPermit = t.memoryDirectorPermit
		request.directorPermitValid = true
	}
	t.enqueueReclaimLocked(request)
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:     now,
		Event:  "restore-queued",
		Reason: fmt.Sprintf("pressure returned to Normal: state=%s limit=%d configured=%d used=%d", state, stats.LimitBytes, stats.ConfiguredLimitBytes, stats.UsedBytes),
	})
}

// memoryDirectorRestoreSupersededLocked records a queued (never executed) restore that was
// replaced by a more urgent request. The next eligible poll will see Limit<Configured and
// ask again; there is no planner action/receipt to fake for a restore.
func (t *adaptiveTimer) memoryDirectorRestoreSupersededLocked(_ *reclaimRequest, replacing reclaimKind) {
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:     t.clockNow(),
		Event:  "restore-superseded",
		Reason: "queued restore superseded by " + reclaimKindName(replacing),
	})
}

// memoryDirectorRestoreNotExecuted books a restore that the shared claim refused (or
// another pre-effect check skipped) and starts a bounded retry interval. A restore is not
// a planner action: there is no planner pending to close, and no memory release is claimed.
func (t *adaptiveTimer) memoryDirectorRestoreNotExecuted(reason string) {
	t.access.Lock()
	defer t.access.Unlock()
	now := t.clockNow()
	t.memoryDirectorRestoreRetryAt = now.Add(defaultReleaseInterval)
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:      now,
		Event:   "restore-not-executed",
		Outcome: MemoryDirectorOutcomeNotExecuted,
		Reason:  reason,
	})
	if t.timer != nil && !t.reclaimStopped {
		t.resetPollAfterEvent()
	}
}

// runDirectorRestore calls the owner's RestoreMemoryCacheBudget on the single reclaim
// executor goroutine (releaseAccess held, t.access released for the owner call) and
// records the complete receipt. It refuses to run if pressure is Armed/Triggered again (DNS
// trimming is still permitted there) or the owner no longer reports a lowered limit.
func (t *adaptiveTimer) runDirectorRestore(request *reclaimRequest) {
	t.releaseAccess.Lock()
	defer t.releaseAccess.Unlock()

	t.access.Lock()
	stopped := t.reclaimStopped
	state := t.state
	restore := t.memoryDirectorDNSRestore
	restorePermit := t.memoryDirectorDNSRestorePermit
	statsFn := t.memoryDirectorDNSStats
	t.access.Unlock()
	if stopped || (restore == nil && restorePermit == nil) {
		return
	}
	if state != pressureStateNormal {
		t.access.Lock()
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:     t.clockNow(),
			Event:  "restore-skipped",
			Reason: fmt.Sprintf("pressure state is still eligible for DNS trim before restore: state=%s", state),
		})
		t.access.Unlock()
		return
	}
	var before adapter.MemoryCacheStats
	if statsFn != nil {
		before = statsFn()
	}
	if !before.Available || before.ConfiguredLimitBytes <= 0 || before.LimitBytes >= before.ConfiguredLimitBytes {
		t.access.Lock()
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:     t.clockNow(),
			Event:  "restore-skipped",
			Reason: "cache budget already at configured limit or unavailable",
		})
		t.access.Unlock()
		return
	}
	t.access.Lock()
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:     t.clockNow(),
		Event:  "restore-started",
		Reason: fmt.Sprintf("limit=%d configured=%d used=%d", before.LimitBytes, before.ConfiguredLimitBytes, before.UsedBytes),
	})
	t.access.Unlock()

	// Final serial check the timer can make without holding t.access across the owner call.
	// This is only the timer half: the actual execution boundary is the permit comparison the
	// owner makes inside the cache-budget critical section (RestoreMemoryCacheBudgetWithPermit).
	t.access.Lock()
	stillAllowed := !t.reclaimStopped && t.state == pressureStateNormal
	if !stillAllowed {
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:     t.clockNow(),
			Event:  "restore-skipped",
			Reason: fmt.Sprintf("pressure state is still eligible for DNS trim before the owner call: state=%s", t.state),
		})
	}
	t.access.Unlock()
	if !stillAllowed {
		return
	}
	var receipt adapter.MemoryCacheTrimReceipt
	if restorePermit != nil {
		if request == nil || !request.directorPermitValid {
			t.memoryDirectorRestoreNotExecuted("no execution permit was attached to the restore request")
			return
		}
		receipt = restorePermit(request.directorPermit)
	} else {
		receipt = restore()
	}
	now := t.clockNow()
	receiptCopy := receipt
	t.access.Lock()
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:    now,
		Event: "restore-completed",
		Reason: fmt.Sprintf("restore executed=%t reason=%s limit=%d->%d configured=%d used=%d->%d entries=%d->%d",
			receipt.Executed, receipt.Reason, receipt.LimitBefore, receipt.LimitAfter, receipt.ConfiguredLimitBytes,
			receipt.UsedBefore, receipt.UsedAfter, receipt.EntriesBefore, receipt.EntriesAfter),
		RestoreReceipt: &receiptCopy,
	})
	if receipt.Executed && receipt.LimitAfter == receipt.ConfiguredLimitBytes {
		t.memoryDirectorRestoreRetryAt = time.Time{}
	} else {
		t.memoryDirectorRestoreRetryAt = now.Add(defaultReleaseInterval)
	}
	if t.timer != nil {
		t.resetPollAfterEvent()
	}
	t.access.Unlock()
}

// memoryDirectorSupersededLocked is called from enqueueReclaimLocked when a queued director
// request is replaced by a more urgent one. The old action is reported as not executed, so
// the planner never credits it and does not keep waiting for a receipt that cannot exist.
func (t *adaptiveTimer) memoryDirectorSupersededLocked(request *reclaimRequest, replacing reclaimKind) {
	action := request.directorAction
	now := t.clockNow()
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, MemoryDirectorReceipt{
		ActionID:    action.ActionID,
		CandidateID: action.CandidateID,
		Generation:  action.Generation,
		Executed:    false,
		// A routine system-pressure notification took the single executor before the
		// director action was claimed. Record it as preempted (no owner verdict, no
		// failure backoff) only for that replacing kind; an explicit crisis/close
		// supersession keeps its existing not-executed/failure accounting.
		Preempted:      replacing == reclaimPressure,
		RequestedBytes: action.EstimateBytes,
		WaitKind:       MemoryDirectorWaitNone,
		ReceivedAt:     now,
	})
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:             now,
		Event:          "queue-superseded",
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Outcome:        MemoryDirectorOutcomeNotExecuted,
		Reason:         "queued director action superseded by " + reclaimKindName(replacing),
		RequestedBytes: action.EstimateBytes,
		TargetBytes:    action.TargetBytes,
		BudgetVersion:  action.BudgetVersion,
	})
}

// memoryDirectorNotExecuted is the non-blocked (t.access released) path for a request that
// was accepted by the queue but did not execute: claim miss, state left Triggered before
// the side effect, or the owner's DNS generation changed. It books Executed=false; no
// release, no cooldown credit, no success.
func (t *adaptiveTimer) memoryDirectorNotExecuted(request *reclaimRequest, reason string) {
	action := request.directorAction
	t.access.Lock()
	defer t.access.Unlock()
	now := t.clockNow()
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, MemoryDirectorReceipt{
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Executed:       false,
		RequestedBytes: action.EstimateBytes,
		WaitKind:       MemoryDirectorWaitNone,
		ReceivedAt:     now,
	})
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:             now,
		Event:          "not-executed",
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Outcome:        MemoryDirectorOutcomeNotExecuted,
		Reason:         reason,
		RequestedBytes: action.EstimateBytes,
		TargetBytes:    action.TargetBytes,
		BudgetVersion:  action.BudgetVersion,
	})
	if t.timer != nil && !t.reclaimStopped {
		t.resetPollAfterEvent()
	}
}

// runDirectorReclaim executes one selected DNS memory-cache trim on the single reclaim
// executor goroutine, following the same releaseAccess -> access order as the other
// destructive passes. The owner call runs outside t.access.
func (t *adaptiveTimer) runDirectorReclaim(request *reclaimRequest) {
	action := request.directorAction
	t.releaseAccess.Lock()
	defer t.releaseAccess.Unlock()

	t.access.Lock()
	stopped := t.reclaimStopped
	state := t.pressureAuthorizationStateLocked()
	beforeEffectHook := t.memoryDirectorBeforeEffectHook
	t.access.Unlock()
	if stopped {
		return
	}
	// Execution authority is the one permission table again: DNS/TUN are legal in Armed and
	// Triggered, ordinary in every band, and Flow/other destructive kinds stay Triggered-only.
	if !memoryDirectorStatePermits(state, action.Kind) {
		t.memoryDirectorNotExecuted(request, "pressure state no longer permits this action before the side effect")
		return
	}
	if memoryDirectorIsTUNTrim(action) {
		t.runDirectorTUNTrim(request)
		return
	}
	if action.Kind == MemoryDirectorKindRetireFlow {
		t.runDirectorFlowRetire(request)
		return
	}
	if action.Kind == MemoryDirectorKindOrdinaryLayeredReclaim {
		t.runDirectorOrdinaryReclaim(request)
		return
	}
	if action.Kind != MemoryDirectorKindDNSCacheTrim {
		// The kind vocabulary is deliberately wider than the executors wired here today.
		// Falling through would call the DNS cache trimmer with another kind's target: an
		// explicit not-executed receipt keeps a future producer from becoming an accidental
		// execution, instead of silently turning the DNS owner into a catch-all executor.
		t.memoryDirectorNotExecuted(request, "no executor is wired for candidate kind "+string(action.Kind))
		return
	}
	if t.memoryDirectorDNSTrim == nil && t.memoryDirectorDNSTrimGeneration == nil && t.memoryDirectorDNSTrimPermit == nil {
		t.memoryDirectorNotExecuted(request, "no DNS memory-cache trimmer is wired")
		return
	}
	// Re-check the owner's generation just before the side effect. This is the same
	// snapshot pair the candidate was built from; a change is old-generation evidence.
	var stats adapter.MemoryCacheStats
	if t.memoryDirectorDNSStats != nil {
		stats = t.memoryDirectorDNSStats()
	}
	if !stats.Available || stats.PolicyGeneration != request.directorPolicyGeneration || stats.NetworkGeneration != request.directorNetworkGeneration {
		t.memoryDirectorNotExecuted(request, "DNS generation changed before the side effect")
		return
	}
	t.access.Lock()
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:             t.clockNow(),
		Event:          "started",
		ActionID:       action.ActionID,
		CandidateID:    action.CandidateID,
		Generation:     action.Generation,
		Reason:         action.Reason,
		RequestedBytes: action.EstimateBytes,
		TargetBytes:    action.TargetBytes,
		BudgetVersion:  action.BudgetVersion,
	})
	t.access.Unlock()

	if beforeEffectHook != nil {
		// Test seam: park the executor after the selected action passed its checks and
		// immediately before the owner call so another goroutine can lower the pressure
		// state, cancel the planner action or advance the DNS generation. Nil in production.
		beforeEffectHook()
	}
	// Final serial re-check the timer can make without holding t.access across the owner
	// call: a poll that lowered the level or cancelled/advanced the planner action while the
	// executor was between the checks above and the owner must win. The generation check
	// itself is moved into the owner's lock by the generation-aware trimmer below.
	t.access.Lock()
	pending, hasPending := t.memoryDirector.PendingAction()
	stillWanted := !t.reclaimStopped && memoryDirectorStatePermits(t.pressureAuthorizationStateLocked(), action.Kind) && hasPending &&
		pending.ActionID == action.ActionID && pending.Generation == action.Generation
	if !stillWanted {
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:          t.clockNow(),
			Event:       "pre-effect-revoked",
			ActionID:    action.ActionID,
			CandidateID: action.CandidateID,
			Generation:  action.Generation,
			Outcome:     MemoryDirectorOutcomeCancelled,
			Reason:      "pending action or pressure state was revoked before the owner call",
		})
	}
	t.access.Unlock()
	if !stillWanted {
		return
	}
	var trim adapter.MemoryCacheTrimReceipt
	if t.memoryDirectorDNSTrimPermit != nil {
		if !request.directorPermitValid {
			t.memoryDirectorNotExecuted(request, "no execution permit was attached to the DNS trim request")
			return
		}
		// Owner locks final boundary: published permit equality + resource generation + level.
		trim = t.memoryDirectorDNSTrimPermit(int64(action.TargetBytes), request.directorPermit)
	} else if t.memoryDirectorDNSTrimGeneration != nil {
		// The owner compares the expected pair with its current generation under its own
		// ledger lock and evicts nothing when they differ (stale-generation receipt).
		trim = t.memoryDirectorDNSTrimGeneration(int64(action.TargetBytes), request.directorPolicyGeneration, request.directorNetworkGeneration)
	} else {
		// Compatibility fallback for a trimmer that does not implement the optional
		// generation-aware extension; production *dns.Router implements it.
		trim = t.memoryDirectorDNSTrim(int64(action.TargetBytes))
	}
	receipt, fresh := memoryDirectorDNSReceipt(action, request.directorPolicyGeneration, request.directorNetworkGeneration, trim)

	t.access.Lock()
	now := t.clockNow()
	receipt.ReceivedAt = now
	t.memoryDirectorReceipts = append(t.memoryDirectorReceipts, receipt)
	outcome := MemoryDirectorOutcomeNotExecuted
	if trim.Executed {
		switch {
		case trim.EvictedBytes > 0 && trim.AtTarget:
			outcome = MemoryDirectorOutcomeSuccess
		case trim.EvictedBytes > 0:
			outcome = MemoryDirectorOutcomePartial
		default:
			outcome = MemoryDirectorOutcomeLowYield
		}
	}
	reason := fmt.Sprintf("trim executed=%t reason=%s evictedEntries=%d evictedBytes=%d used=%d->%d limit=%d->%d atTarget=%t protectedOptimistic=%d",
		trim.Executed, trim.Reason, trim.EvictedEntries, trim.EvictedBytes, trim.UsedBefore, trim.UsedAfter,
		trim.LimitBefore, trim.LimitAfter, trim.AtTarget, trim.ProtectedOptimistic)
	if !fresh {
		reason = "stale DNS generation receipt marked unmatchable: " + reason
	}
	t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
		At:                  now,
		Event:               "completed",
		ActionID:            action.ActionID,
		CandidateID:         action.CandidateID,
		Generation:          action.Generation,
		Outcome:             outcome,
		Reason:              reason,
		RequestedBytes:      action.EstimateBytes,
		TargetBytes:         action.TargetBytes,
		ActualReleasedBytes: receipt.ActualReleasedBytes,
		BudgetVersion:       action.BudgetVersion,
	})
	if fresh && trim.Executed && trim.EvictedBytes > 0 && t.memoryDirectorReceiptOnTimeLocked(receipt) {
		// The drop this action caused must not become an ordinary drop-triggered idle
		// opportunity. The planner's own continuation is not gated by this field (see
		// memoryDirectorCanOfferLocked).
		until := now.Add(t.idleReclaimCooldown())
		if until.After(t.memoryDirectorIdleCooldown) {
			t.memoryDirectorIdleCooldown = until
		}
	}
	if t.timer != nil {
		t.resetPollAfterEvent()
	}
	t.access.Unlock()
}
