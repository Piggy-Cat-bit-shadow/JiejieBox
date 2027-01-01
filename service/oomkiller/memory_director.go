package oomkiller

// Memory director: the pure decision half of the JJB-IOS-MEM-02 memory authority.
//
// # What this file is, and what it deliberately is NOT
//
// This is a replayable, side-effect-free decision state machine. It reads only its arguments
// (an observation, the holder-supplied candidate list and owner receipts) and its own value
// state. It does not read a clock, sleep, lock, allocate goroutines, call an owner, call the
// GC, close a socket or publish a budget. The caller owns the clock (MemoryDirectorObs.At),
// the executor that turns an Action into a side effect, the owner that re-checks its own
// generation under its own lock, and the recording of every returned Decision.
//
// The existing adaptive timer, its 23/30/35/40 ladder and its executor are untouched. This
// file only freezes the algorithm and interface that the main window will wire later.
//
// # The loop it replaces
//
// The old timer submitted a crisis action only on the edge into Triggered. 45 -> 41 -> 46
// after that edge produced no candidates, no reason and no continuation. The state machine
// below is driven on EVERY sample, not on an edge:
//
//	action -> owner receipt -> fresh footprint -> (continue | wait | stop with a reason)
//
// It emits at most one action per call. A candidate never means "memory was freed": only an
// owner receipt that is executed AND reports a non-zero actual release is credited, and only
// that credited amount moves the accounting/cooldown state. Everything else is a failure,
// a low yield, a pending settlement or a cancellation with an explicit reason.
//
// # Evidence that can re-open a suppressed candidate
//
// A low-yield candidate is not retried for the same "condition":
//
//	{candidate identity (ID/kind/owner), candidate/observation Generation,
//	 SharedGroup (real conflict topology), PolicyVersion, BudgetEpoch, level epoch}
//
// EstimateBytes, TargetBytes, Confidence, CostRank, Available and LastResult are live
// measurements/ranking hints, not condition identity: a one-byte drift in the owner's current
// UsedBytes/HandedReadBytes must NOT change the key, clear cooldown or reset the low-yield
// attempt count. The level epoch advances whenever a KNOWN observation reports a different
// pressure level, so falling below the threshold and later re-entering it re-evaluates. A new
// Generation, a new PolicyVersion, a changed budget SHAPE (BudgetEpoch) or a changed conflict
// topology (SharedGroup) also change the key. A new candidate in the list is evaluated on its
// own.
//
// A REAL credited release is different from measurement drift: after a positive receipt, the
// holder may legitimately offer a changed declaration for the same identity/epoch (for example
// DNS shrinks toward the redrawn target or TUN hands back a different logical capacity). The
// positive-progress attempt is re-opened for that changed declaration so a successful trim can
// continue; a zero-release/low-yield attempt is never re-opened by such a declaration change.
//
// BudgetVersion and BudgetEpoch are caller-supplied evidence and kept as separate fields.
// The wiring passes the BudgetAuthority's authorization version for both: after the M03
// contract fix, Version advances only when the active policy shape, generation or admission
// reopening actually changed; an identical Publish advances SampleSeq alone. Keeping
// BudgetEpoch separate means a future sample/publication counter cannot accidentally clear
// every low-yield suppression on the next poll.
//
// # Single-flight and shared carriers
//
// At most one action is in flight in this planner. While it awaits a receipt no other
// candidate - same SharedGroup or not - can become an action, so two candidates sharing a
// carrier/resource queue can never be closed in parallel. A timed-out or cancelled action
// with a non-empty SharedGroup additionally blocks that group for the rest of the level
// epoch (the outcome is unknown, so re-asking would be unsafe); a fresh generation or a
// level re-entry clears the block. After a timeout/cancel, a late receipt has no pending
// action left to match and is ignored.
//
// # Value semantics
//
// A MemoryDirectorPlanner is a value. Next and CancelPending clone their slices before
// mutating (copy-on-write), so copying the struct and advancing the copies independently is
// safe and deterministic. The same input sequence from the same initial value always yields
// the same Decisions (including action IDs and dedup keys).

import (
	"fmt"
	"sort"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
)

// MemoryDirectorSource says why this observation is being decided. It is logged and
// carried on the Action, but it is not an evidence key: a repeated manual trigger must not
// unlock a low-yield candidate that is still suppressed.
type MemoryDirectorSource string

const (
	// MemoryDirectorSourceOrdinary is a regular timer poll.
	MemoryDirectorSourceOrdinary MemoryDirectorSource = "ordinary"
	// MemoryDirectorSourceEmergency is an OS pressure / emergency notification.
	MemoryDirectorSourceEmergency MemoryDirectorSource = "emergency"
	// MemoryDirectorSourceManual is an explicit user/control-plane request.
	MemoryDirectorSourceManual MemoryDirectorSource = "manual"
)

// MemoryDirectorCarrierState is one carrier owner's lifecycle state observed through the
// owner's all-state lease ledger (adapter.CarrierLeaseObserver.CarrierLeaseObservations).
// It is optional exit evidence for a shared-carrier block: Terminal marks the owner's
// terminal state (no dial succeeds and no build starts, so it can never produce a flow
// again). Generation is LazyOutbound's monotonic build counter: a newer generation proves
// the older one was superseded. Absence from CarrierStates is not exit evidence unless
// CarrierStatesComplete is true.
type MemoryDirectorCarrierState struct {
	OwnerID    uint64
	Generation uint64
	Terminal   bool
}

// MemoryDirectorObs is the immutable observation for one decision.
type MemoryDirectorObs struct {
	// At is the decision clock. The planner never reads time.Now; cooldowns and deadlines
	// are compared only against this value. An observation earlier than the last accepted
	// one is rejected without changing state.
	At time.Time
	// FootprintBytes is the process footprint in bytes. Zero means "not measured".
	FootprintBytes uint64
	// Known is the measurement-validity flag. Known=false (or FootprintBytes==0) makes the
	// director hold: it will not derive an action from an unmeasured sample.
	Known bool
	// Level is the pressure level from the same authority snapshot that published
	// BudgetVersion. It is resourceguard's level, not a second enum: Normal/Armed/Critical
	// already include the timer's 35 MiB hysteresis as Triggered -> Critical.
	Level resourceguard.Level
	// Connections is informational only: it is logged but never used to invent a candidate
	// or to treat a footprint drop as an action.
	Connections int
	// Generation is the instance/resource generation this observation belongs to. A
	// candidate whose Generation differs is stale and is never selected; a change also
	// cancels a pending action and clears suppressed/blocked state.
	Generation uint64
	// PolicyVersion identifies the pressure policy that produced Level. A change re-opens
	// suppressed candidates because the policy that judged them changed.
	PolicyVersion uint64
	// BudgetVersion is the resourceguard.BudgetAuthority authorization version (log and
	// evidence). After the M03 contract it advances only when the active policy shape or
	// generation changes, so the wiring may use snapshot.Version as evidence.
	BudgetVersion resourceguard.BudgetVersion
	// BudgetEpoch must advance only when the effective budget SHAPE (level/limits/shared)
	// changed. A new shape re-opens suppressed candidates. The wiring uses the same
	// authorization version as BudgetVersion; keep this separate so an unrelated sample
	// counter can never re-open a low-yield suppression.
	BudgetEpoch uint64
	// Source is the origin of this observation (ordinary/emergency/manual).
	Source MemoryDirectorSource
	// InstanceID is the timer/planner instance identity (the same globally monotone value
	// the execution permits carry). It is NOT the Service lifecycle generation and is NOT
	// the synthetic DNS/flow/TUN resource Generation above. Zero means a pure planner test
	// without a timer.
	InstanceID uint64
	// LifecycleGeneration is the Service lifecycle/Authority generation that owns this
	// timer (0 in pure/host fixtures that build a timer without a Service). It is separate
	// from both InstanceID and the synthetic resource Generation.
	LifecycleGeneration uint64
	// CandidatesIncomplete says the candidate slice passed to Next is NOT a complete
	// inventory of this observation's live holder candidates: candidate construction was
	// skipped (the offer gate was closed, the observation was not taken, a flow return is
	// pending, ...). The zero value is the pure planner contract: candidates is the whole
	// offered snapshot for this observation. When incomplete, an absent candidate ID is
	// "not offered this poll", never evidence that its holder exited; the planner must keep
	// the attempt's failure/timeout/cancel suppression for a live flow that is offered again.
	// The timer wiring sets this to !offerAllowed (or an unsampled flow provider).
	CandidatesIncomplete bool
	// CarrierStates is the optional all-state snapshot from the carrier owners'
	// CarrierLeaseObservations ledger (wired by the timer from the outbound manager). It is
	// positive owner evidence for pruning a carrier block: Terminal means the owner can never
	// produce a flow again (its terminal closed state); Generation > block.CarrierGeneration
	// means the block's generation was superseded. When CarrierStatesComplete is true the
	// snapshot covered every registered carrier owner, so an owner absent from it has left
	// the outbound manager (a removed/replaced object whose OwnerID is never reused) and its
	// blocks are exit evidence too. When false, missing owners are unknown, not exit.
	CarrierStates         []MemoryDirectorCarrierState
	CarrierStatesComplete bool
	// PendingReturnSharedGroups lists the shared groups whose carrier still has an unresolved
	// flow return: a retirement accepted by the owner whose copy owners / disposal handle
	// have not reached a terminal completion. The timer wiring fills it from the
	// memoryDirectorFlowReturns ledger. A carrier-generation block for such a group must not
	// be pruned on absence/new-generation evidence: the carrier is still held.
	PendingReturnSharedGroups []string
}

// MemoryDirectorCandidateKind names what a candidate owner offers to do. The values are a
// free-form vocabulary; only kinds in the explicit permission table can ever become an
// action. Adding a new strong action therefore requires a deliberate table entry.
type MemoryDirectorCandidateKind string

const (
	// MemoryDirectorKindCacheTrim trims expired/idle caches.
	MemoryDirectorKindCacheTrim MemoryDirectorCandidateKind = "cache-trim"
	// MemoryDirectorKindPoolTrim shrinks idle pools or releases confirmed idle capacity.
	MemoryDirectorKindPoolTrim MemoryDirectorCandidateKind = "pool-trim"
	// MemoryDirectorKindRuntimeGC is a forced runtime collection. It is an action like any
	// other: it is never implied by a footprint drop and never counted without a receipt.
	MemoryDirectorKindRuntimeGC MemoryDirectorCandidateKind = "runtime-gc"
	// MemoryDirectorKindIdleInstance retires an idle old-generation instance.
	MemoryDirectorKindIdleInstance MemoryDirectorCandidateKind = "idle-instance"
	// MemoryDirectorKindRetireFlow closes one explicitly selected active flow.
	MemoryDirectorKindRetireFlow MemoryDirectorCandidateKind = "retire-flow"
	// MemoryDirectorKindRetireCarrier retires a shared carrier/session (SharedGroup).
	MemoryDirectorKindRetireCarrier MemoryDirectorCandidateKind = "retire-carrier"
	// MemoryDirectorKindNetworkReset is the legacy crisis network reset expressed as an
	// explicit candidate. It is permitted only at Critical; a receipt is still required.
	MemoryDirectorKindNetworkReset MemoryDirectorCandidateKind = "network-reset"
	// MemoryDirectorKindDNSCacheTrim shrinks the rebuildable in-memory DNS cache toward a
	// byte target through adapter.MemoryCacheTrimmer.TrimMemoryCache. It is permitted from
	// Armed upward (Armed/Triggered); the owner still reports the real evictions. A DNS
	// budget lowered in Armed is not restored until pressure no longer permits the trim.
	MemoryDirectorKindDNSCacheTrim MemoryDirectorCandidateKind = "dns-memory-cache-trim"
	// MemoryDirectorKindTUNPoolTrim is permission-gated idle read-slot/slab trim through the
	// optional tun.TUNMemoryControl. It is a distinct stronger holder operation (engine safe
	// boundary, scheduler permit, one-shot action). It is permitted from Armed upward, but an
	// Armed permit only offers explicitly idle capacity and never freezes read growth; the
	// Critical-only FreezeReadGrowth semantics stay unchanged. It never retires live flows or
	// changes the legacy pool-trim permission row.
	MemoryDirectorKindTUNPoolTrim MemoryDirectorCandidateKind = "tun-pool-trim"
	// MemoryDirectorKindOrdinaryLayeredReclaim authorizes the existing legacy layered idle
	// reclaim executor (cache → pools → runtime) from measured drop/shrink evidence. The
	// executor's footprint reduction is progress/retest evidence only (no owner-byte ledger,
	// so ActualReleasedBytes stays zero). Its permission row is the deliberate exception at
	// Normal/Warning/Critical: the legacy drop/shrink evidence predicate is the gate (resume
	// line, release interval, cooldowns and busy flags), not the Triggered state alone.
	MemoryDirectorKindOrdinaryLayeredReclaim MemoryDirectorCandidateKind = "ordinary-layered-reclaim"
)

// MemoryDirectorPermission is one row of the explicit level -> allowed-kind table.
type MemoryDirectorPermission struct {
	Kind         MemoryDirectorCandidateKind
	MinimumLevel resourceguard.Level
}

// memoryDirectorPermissionTable is the whole permission policy for this batch.
//
// It encodes the architecture draft's split (cheap, holder-confirmed trims may run from
// warning upward; closing active flows, shared carriers and the global network reset need
// Critical). It is an interface default, not a measured or device-calibrated threshold;
// changing it is a policy change, visible here in one place.
var memoryDirectorPermissionTable = [...]MemoryDirectorPermission{
	{Kind: MemoryDirectorKindCacheTrim, MinimumLevel: resourceguard.LevelArmed},
	{Kind: MemoryDirectorKindPoolTrim, MinimumLevel: resourceguard.LevelArmed},
	{Kind: MemoryDirectorKindIdleInstance, MinimumLevel: resourceguard.LevelArmed},
	{Kind: MemoryDirectorKindRuntimeGC, MinimumLevel: resourceguard.LevelCritical},
	{Kind: MemoryDirectorKindRetireFlow, MinimumLevel: resourceguard.LevelCritical},
	{Kind: MemoryDirectorKindRetireCarrier, MinimumLevel: resourceguard.LevelCritical},
	{Kind: MemoryDirectorKindNetworkReset, MinimumLevel: resourceguard.LevelCritical},
	{Kind: MemoryDirectorKindDNSCacheTrim, MinimumLevel: resourceguard.LevelArmed},
	{Kind: MemoryDirectorKindTUNPoolTrim, MinimumLevel: resourceguard.LevelArmed},
	// Slice 2: ordinary drop/shrink evidence is the gate (the legacy idle evidence includes the
	// resume line and its cooldowns); the level row itself imposes no extra pressure threshold.
	{Kind: MemoryDirectorKindOrdinaryLayeredReclaim, MinimumLevel: resourceguard.LevelNormal},
}

// MemoryDirectorMinimumLevel returns the minimum level of a known kind. Unknown kinds are
// refused at every level: they must be added to memoryDirectorPermissionTable explicitly.
func MemoryDirectorMinimumLevel(kind MemoryDirectorCandidateKind) (resourceguard.Level, bool) {
	for _, permission := range memoryDirectorPermissionTable {
		if permission.Kind == kind {
			return permission.MinimumLevel, true
		}
	}
	return resourceguard.LevelNormal, false
}

// MemoryDirectorKindPermitted reports whether the explicit table allows kind at level.
// A candidate is actionable only when it is Available, matches the observation Generation
// and this function returns true: candidate + permit, never candidate alone.
func MemoryDirectorKindPermitted(level resourceguard.Level, kind MemoryDirectorCandidateKind) bool {
	if level > resourceguard.LevelCritical {
		return false
	}
	minimum, ok := MemoryDirectorMinimumLevel(kind)
	if !ok {
		return false
	}
	return level >= minimum
}

// memoryDirectorStatePermits maps a timer pressure state through the same production guard
// level used by observations and asks the permission table. Executor pre-effect checks use
// this (rather than a hard-coded Triggered comparison) so DNS/TUN admitted at Armed and
// ordinary admitted at every band stay consistent with the single permission table.
func memoryDirectorStatePermits(state pressureState, kind MemoryDirectorCandidateKind) bool {
	return MemoryDirectorKindPermitted(guardLevelForPressure(state.memoryPressure()), kind)
}

// MemoryDirectorCandidate is the owner-supplied offer. Available=true means "the owner is
// willing to be asked now", never "the bytes were released": only an executed receipt with
// an actual release is credited. LastResult is an opaque owner breadcrumb for diagnostics
// and is excluded from the retry-condition key.
type MemoryDirectorCandidate struct {
	// ID identifies the candidate within one snapshot/generation. It must be non-empty.
	ID string
	// Kind is the action vocabulary value (see the MemoryDirectorKind constants).
	Kind MemoryDirectorCandidateKind
	// Owner is the accountable owner that must re-check its own lock/generation.
	Owner string
	// Generation is the resource generation the offer belongs to.
	Generation uint64
	// EstimateBytes is the owner's expected release, not a promise. Zero means unknown.
	EstimateBytes uint64
	// TargetBytes is an opaque owner parameter copied to the Action: the byte target the
	// owner should shrink toward (for the DNS memory-cache trim the owner's TrimMemoryCache
	// target). Zero means the kind has no parameter.
	TargetBytes uint64
	// Confidence is 0..100; higher is tried first after CostRank.
	Confidence uint8
	// CostRank is the rebuild/disruption cost: LOWER is cheaper and is tried first.
	CostRank int
	// SharedGroup names the shared carrier/resource queue this candidate belongs to.
	// Empty means no shared group. The director will not act on the same non-empty group
	// in parallel or after an uncertain (timed-out/cancelled) action of that group.
	SharedGroup string
	// Available says the owner is willing to be asked right now (not that it released).
	Available bool
	// LastResult is an opaque owner note for logs. Do not put evidence that must re-key
	// retries here; it is intentionally not part of the condition key.
	LastResult string
}

// MemoryDirectorWaitKind is the receipt's wait classification. The zero value is treated
// as MemoryDirectorWaitNone.
type MemoryDirectorWaitKind string

const (
	// MemoryDirectorWaitNone means no further wait state was reported.
	MemoryDirectorWaitNone MemoryDirectorWaitKind = "none"
	// MemoryDirectorWaitReleasePending means the object is released/being released but
	// its final release (e.g. copy owner return) has not been confirmed yet.
	MemoryDirectorWaitReleasePending MemoryDirectorWaitKind = "release-pending"
	// MemoryDirectorWaitPagePending means the object is retired but its pages are not
	// confirmed returned yet. A bounded settlement window is opened.
	MemoryDirectorWaitPagePending MemoryDirectorWaitKind = "page-pending"
	// MemoryDirectorWaitTimeout means the action/owner timed out; the outcome is unknown
	// and must be treated as no credit, with its late receipt ignored.
	MemoryDirectorWaitTimeout MemoryDirectorWaitKind = "timeout"
)

// MemoryDirectorReceipt is the owner/executor report for one previously emitted action.
// Failures and no-ops are expressible explicitly (Executed=false, or Executed=true with
// ActualReleasedBytes=0). Only Executed && ActualReleasedBytes>0 is ever credited.
type MemoryDirectorReceipt struct {
	ActionID       string
	CandidateID    string
	Generation     uint64
	Executed       bool
	RequestedBytes uint64
	// ActualReleasedBytes is the only benefit number the director credits.
	ActualReleasedBytes uint64
	ObjectRetired       bool
	PagesReturnedKnown  bool
	PagesReturnedBytes  uint64
	// ProgressObserved is set only by the ordinary-layered-reclaim executor when its single
	// finishLayeredReclaim result was measured and NOT low-yield (the executor's existing
	// after+floor >= before rule). It is progress evidence (L4/retest), never a byte credit;
	// ActualReleasedBytes stays zero because the composite legacy ladder has no owner byte
	// ledger to attribute it to.
	ProgressObserved bool
	// FootprintUnmeasured marks an ordinary-layered receipt whose executor could not measure
	// both sides of its footprint pair. It is neither progress nor low yield: applying it
	// consumes the pending slot but spends no low-yield attempt/cooldown (the executor itself
	// also recorded lowYield=false, cooldown zero). False for all other receipt kinds.
	FootprintUnmeasured bool
	// NoLayerObserved marks an executed ordinary-layered request whose shared executor summary
	// shows that NO layer ran (stage "none", including a runtime-gate denial or a crisis
	// takeover before any layer). Process footprint readings and the gate-denial reason remain
	// available for audit, but a natural footprint drop is not reclaim progress: applying this
	// receipt neither increments nor clears LowYields/Failures/cooldown/exhausted.
	NoLayerObserved bool
	// NoLayerReason is the executor's admission/gate rejection reason for a no-layer pass
	// (e.g. below-armed-and-runtime-reclaimable-below-floor), when the shared trace recorded it.
	NoLayerReason string
	WaitKind      MemoryDirectorWaitKind
	// TUNReceipt is the complete owner receipt for a TUN idle-capacity action (logical read
	// slots/handed buffers/cached slabs; PagesReturnedKnown stays false). Nil for other kinds.
	TUNReceipt *adapter.TUNMemoryTrimReceipt
	// Replicate marks a re-delivered/duplicate receipt. It is ignored without closing or
	// crediting anything, even if it matches the pending action.
	Replicate bool
	// OwnerCalled reports that the action reached the holder's execution boundary and the
	// owner returned a real result or refusal. Local not-executed paths (shared claim busy,
	// revoked permit/state, generation changed) and a pressure-preempted queued request do not
	// set it. The crisis-rebound latch is consumed only by a real owner result: a refusal or
	// low-yield is still managed by the planner's existing failure/low-yield/exhausted state.
	OwnerCalled bool
	// Preempted marks a queued action displaced by a higher-priority pass (today: the
	// system-pressure flush) before it ever reached an owner. It is not an owner refusal or
	// failure: the planner clears its pending slot (nothing is credited, the action was not
	// executed) but does not spend a failure attempt or an exponential failure cooldown on a
	// pass that never gave the owner a chance. This keeps repeated pressure notifications
	// from turning a promptly chosen cheap continuation into a longer and longer wait.
	Preempted bool
	// ReceivedAt is the scheduler's injected-clock instant when the result reached it (set by
	// the timer completion path). A receipt whose ReceivedAt is at/after the pending action's
	// deadline is a late execution fact: it never applies/credits or clears that pending timeout.
	// Zero is the legacy/manual receipt case and keeps the historical planner ordering.
	ReceivedAt time.Time
}

// MemoryDirectorOutcome classifies what a receipt meant. An empty value means the decision
// carried no receipt outcome (e.g. a freshly emitted action).
type MemoryDirectorOutcome string

const (
	MemoryDirectorOutcomeNone         MemoryDirectorOutcome = ""
	MemoryDirectorOutcomeSuccess      MemoryDirectorOutcome = "success"
	MemoryDirectorOutcomePartial      MemoryDirectorOutcome = "partial-release"
	MemoryDirectorOutcomeLowYield     MemoryDirectorOutcome = "low-yield"
	MemoryDirectorOutcomeNotExecuted  MemoryDirectorOutcome = "not-executed"
	MemoryDirectorOutcomeReleaseWait  MemoryDirectorOutcome = "release-pending"
	MemoryDirectorOutcomePagesPending MemoryDirectorOutcome = "pages-pending"
	// MemoryDirectorOutcomeProgress is an executed ordinary layered reclaim whose executor
	// measured a footprint drop that its own recorded low-yield rule classifies as progress
	// (measured && !LowYield). It advances attempt/retest state but adds NO creditedBytes.
	MemoryDirectorOutcomeProgress MemoryDirectorOutcome = "progress-observed"
	// MemoryDirectorOutcomeUnmeasured is an executed ordinary layered receipt with a missing
	// side in the executor's footprint pair. It spends no low-yield quota or cooldown.
	MemoryDirectorOutcomeUnmeasured MemoryDirectorOutcome = "unmeasured"
	// MemoryDirectorOutcomeNoLayer is an executed ordinary layered request whose executor ran
	// no layer. Natural process-memory change during the admission check is not progress and
	// must not clear or spend the low-yield/failure backoff.
	MemoryDirectorOutcomeNoLayer   MemoryDirectorOutcome = "no-layer"
	MemoryDirectorOutcomeTimedOut  MemoryDirectorOutcome = "timed-out"
	MemoryDirectorOutcomeCancelled MemoryDirectorOutcome = "cancelled"
)

// MemoryDirectorSignal names the event that should bring the director back. For Wait it is
// part of the wait contract (together with WaitUntil when time-bound); for Stop it names
// what new evidence would re-open the decision.
type MemoryDirectorSignal string

const (
	MemoryDirectorSignalNextObservation MemoryDirectorSignal = "next-observation"
	MemoryDirectorSignalReceipt         MemoryDirectorSignal = "receipt"
	MemoryDirectorSignalCooldown        MemoryDirectorSignal = "cooldown"
	MemoryDirectorSignalSettle          MemoryDirectorSignal = "settle"
	MemoryDirectorSignalEvidenceChange  MemoryDirectorSignal = "evidence-change"
	MemoryDirectorSignalPressureChange  MemoryDirectorSignal = "pressure-change"
)

// MemoryDirectorDecisionKind is the only output vocabulary: at most one Action, or a Wait,
// or a Stop. All three carry a readable Reason and the observation that produced them.
type MemoryDirectorDecisionKind uint8

const (
	MemoryDirectorDecisionWait MemoryDirectorDecisionKind = iota
	MemoryDirectorDecisionAction
	MemoryDirectorDecisionStop
)

func (k MemoryDirectorDecisionKind) String() string {
	switch k {
	case MemoryDirectorDecisionAction:
		return "action"
	case MemoryDirectorDecisionStop:
		return "stop"
	default:
		return "wait"
	}
}

// MemoryDirectorAction is the one small batch this decision asks the caller to execute.
// The caller/owner MUST re-check candidate existence, generation and its own lock before
// creating a side effect; a receipt is still required before anything is credited.
//
// DedupKey is the retry-condition identity (candidate declaration + generation/policy/
// budget-shape/level-epoch); the same DedupKey means the same intent under the same
// evidence. Execution idempotency MUST use the unique ActionID instead: a deliberate retry
// after a cooldown reuses the DedupKey but gets a fresh ActionID.
type MemoryDirectorAction struct {
	ActionID               string
	Kind                   MemoryDirectorCandidateKind
	CandidateID            string
	Owner                  string
	Generation             uint64
	Reason                 string
	EstimateBytes          uint64
	RemainingEstimateBytes uint64
	TargetBytes            uint64
	Confidence             uint8
	CostRank               int
	SharedGroup            string
	DedupKey               string
	Level                  resourceguard.Level
	LevelEpoch             uint64
	Source                 MemoryDirectorSource
	BudgetVersion          resourceguard.BudgetVersion
	BudgetEpoch            uint64
	PolicyVersion          uint64
	FootprintBytes         uint64
	Connections            int
	DecidedAt              time.Time
	InstanceID             uint64
	LifecycleGeneration    uint64
}

// MemoryDirectorRejectedCandidate is one offered candidate that did not become the selected
// action. It is additive trace data: the legacy aggregate counters embedded in Reason remain
// unchanged. It lets a reader distinguish "nothing was offered" from e.g. stale generation,
// permission refusal, low-yield exhaustion, cooldown and eligible-but-not-selected.
type MemoryDirectorRejectedCandidate struct {
	CandidateID   string
	Kind          MemoryDirectorCandidateKind
	Owner         string
	Generation    uint64
	EstimateBytes uint64
	TargetBytes   uint64
	Available     bool
	Reason        string
	CooldownUntil time.Time
}

// MemoryDirectorRetest is the fresh observation consumed together with a receipt. It links
// that re-measurement to the exact action whose result it tested; the Decision containing it
// is the post-receipt decision, so the chain is actionID -> receipt/outcome -> retest.
type MemoryDirectorRetest struct {
	ActionID             string
	ObservedAt           time.Time
	FootprintBytes       uint64
	BeforeFootprintBytes uint64
	Known                bool
	DeltaBytes           int64
}

// MemoryDirectorDecision is both the output and one structured result-log row. A log is
// the ordered stream of Decisions:
//
//	Action.ActionID -> candidate/kind/owner/source -> BudgetVersion -> Generation
//	  -> Decision.Receipt (same ActionID) -> Decision.Obs (fresh re-measure)
//	  -> next Decision (continue | wait | stop with Reason).
//
// Action carries the full identity of an emitted action; ReceiptApplied/Receipt/Outcome
// describe the receipt consumed in this step (if any); Obs is the fresh observation
// (footprint/level/generation) against which the next decision was taken. ActionID is the
// action this decision is about: the emitted Action.ActionID for Kind Action, the matched
// receipt's ActionID for a receipt step, or the cancelled/awaited action. Empty when no
// action is involved.
type MemoryDirectorDecision struct {
	Kind           MemoryDirectorDecisionKind
	Reason         string
	DeadlineSignal MemoryDirectorSignal
	WaitUntil      time.Time
	DecidedAt      time.Time
	Sequence       uint64

	ActionID      string
	DedupKey      string
	BudgetVersion resourceguard.BudgetVersion
	Obs           MemoryDirectorObs

	Action MemoryDirectorAction

	ReceiptApplied bool
	Receipt        MemoryDirectorReceipt
	Outcome        MemoryDirectorOutcome
	CreditedBytes  uint64
	// RemainingEstimateBytes is the receipt's candidate's remaining estimate after this
	// step (also set on Action via Action.RemainingEstimateBytes when one is emitted).
	RemainingEstimateBytes uint64

	// IgnoredReceipts counts receipts that were not applied in this step (duplicate,
	// stale, unmatched, unknown wait kind). IgnoredReason is the first such reason.
	IgnoredReceipts int
	IgnoredReason   string

	// PendingActionID is the action still awaiting its receipt after this decision.
	PendingActionID string

	// Self-describing trace context (additive; the older fields above stay unchanged).
	// InstanceID is the timer identity; LifecycleGeneration is the Service/Authority
	// generation; Generation copies Obs.Generation (the synthetic resource generation) so
	// every decision row carries it directly as well. Source copies Obs.Source.
	InstanceID          uint64
	LifecycleGeneration uint64
	Generation          uint64
	Source              MemoryDirectorSource
	// Rejected enumerates every candidate offered in this observation that was not selected,
	// with a machine-readable reason. Selected/Action stays in Action.
	Rejected []MemoryDirectorRejectedCandidate
	// Retest is non-nil when this decision consumed a receipt; it is the fresh observation
	// that re-measured the receipt's action.
	Retest *MemoryDirectorRetest
	// LateReceipts preserves execution facts that reached the scheduler at/after the pending
	// action's receipt deadline. They are recorded once per action, never set ReceiptApplied,
	// never clear the pending action's timeout and never add credit.
	LateReceipts []MemoryDirectorReceipt
}

// MemoryDirectorConfig is the retry/wait policy. Durations are compared only with
// MemoryDirectorObs.At: there is no sleep, timer or clock read in this file. Zero fields
// take the defaults below. The defaults are interface defaults for wiring, not measured
// or device-validated constants.
type MemoryDirectorConfig struct {
	// LowYieldCooldown is the first cooldown after an executed zero-release outcome; the
	// cooldown doubles for each further low-yield attempt in the same condition.
	LowYieldCooldown time.Duration
	// FailureCooldown is the first cooldown after not-executed/cancelled/timeout; it
	// doubles per consecutive failure. Failures never consume the low-yield attempt cap.
	FailureCooldown time.Duration
	// SuccessCooldown is the cooldown after a partial success before the remaining
	// estimate may be asked again in the same condition.
	SuccessCooldown time.Duration
	// MaxCooldown caps the exponential cooldown.
	MaxCooldown time.Duration
	// LowYieldMaxAttempts is the number of low-yield attempts allowed per condition.
	// Once reached the candidate stays exhausted until its condition key changes (level
	// re-entry, new generation/policy/budget shape, or a changed candidate declaration).
	LowYieldMaxAttempts int
	// ActionTimeout is how long an emitted action may stay without a receipt before the
	// planner treats it as timed out (its late receipt is then ignored).
	ActionTimeout time.Duration
	// SettleWindow is the bounded settlement window opened by release-pending or
	// page-pending receipts.
	SettleWindow time.Duration
	// FlowRetireInterval is the minimum interval after an accepted retire-flow receipt
	// (Executed && ObjectRetired) before another retire-flow action may be selected.
	// It is anchored at the receipt's ReceivedAt acceptance timestamp (or the applying
	// observation when legacy/manual receipts have no timestamp) and is separate from
	// SettleWindow: the global settlement window still runs first, then only retire-flow
	// candidates remain blocked until this interval ends. Other resource kinds are not
	// throttled. The interval persists across Normal phases and unrelated synthetic
	// resource-generation changes; Normal already forbids retire-flow by permission.
	FlowRetireInterval time.Duration
}

const (
	memoryDirectorDefaultLowYieldCooldown    = 30 * time.Second
	memoryDirectorDefaultFailureCooldown     = time.Second
	memoryDirectorDefaultSuccessCooldown     = 5 * time.Second
	memoryDirectorDefaultMaxCooldown         = 5 * time.Minute
	memoryDirectorDefaultLowYieldMaxAttempts = 2
	memoryDirectorDefaultActionTimeout       = 30 * time.Second
	memoryDirectorDefaultSettleWindow        = 2 * time.Second
	memoryDirectorDefaultFlowRetireInterval  = 15 * time.Second
)

func (c MemoryDirectorConfig) normalized() MemoryDirectorConfig {
	if c.LowYieldCooldown <= 0 {
		c.LowYieldCooldown = memoryDirectorDefaultLowYieldCooldown
	}
	if c.FailureCooldown <= 0 {
		c.FailureCooldown = memoryDirectorDefaultFailureCooldown
	}
	if c.SuccessCooldown <= 0 {
		c.SuccessCooldown = memoryDirectorDefaultSuccessCooldown
	}
	if c.MaxCooldown <= 0 {
		c.MaxCooldown = memoryDirectorDefaultMaxCooldown
	}
	if c.LowYieldMaxAttempts <= 0 {
		c.LowYieldMaxAttempts = memoryDirectorDefaultLowYieldMaxAttempts
	}
	if c.ActionTimeout <= 0 {
		c.ActionTimeout = memoryDirectorDefaultActionTimeout
	}
	if c.SettleWindow <= 0 {
		c.SettleWindow = memoryDirectorDefaultSettleWindow
	}
	if c.FlowRetireInterval <= 0 {
		c.FlowRetireInterval = memoryDirectorDefaultFlowRetireInterval
	}
	return c
}

type memoryDirectorAttempt struct {
	Key           string
	CandidateID   string
	Generation    uint64
	LevelEpoch    uint64
	BudgetEpoch   uint64
	PolicyVersion uint64
	Outcome       MemoryDirectorOutcome
	LowYields     int
	Failures      int
	LastAt        time.Time
	CooldownUntil time.Time
	Exhausted     bool
	// ActionEstimateBytes/ActionTargetBytes are the declaration of the last action whose
	// receipt was processed. They are used ONLY to recognise the legacy success-continuation
	// case after a positive release; they are never part of conditionKey, so a low-yield
	// attempt's key and counters survive any estimate drift.
	ActionEstimateBytes uint64
	ActionTargetBytes   uint64
	// Retired is set when the owner receipt for this attempt reported the candidate's object
	// retired (ObjectRetired) or an outcome that explicitly retired it. Such an attempt is
	// terminal: once the candidate is no longer offered there is nothing left to suppress.
	// Candidate IDs with a per-object identity (route-flow:owner:flow:generation) are
	// monotonic and never reused, so Next drops Retired attempts whose CandidateID is absent
	// from the offered list; this keeps a long sustained Triggered epoch from accumulating one
	// entry per retired flow (and cloning all of them on every Next call).
	Retired bool
	// OneShot marks a candidate identity that belongs to one specific owner object
	// (retire-flow: route-flow:owner:flow:generation). Such IDs are never reused. When a
	// COMPLETE candidate snapshot (obs.CandidatesIncomplete == false) no longer offers the
	// ID, the owner no longer manages that object: a rejected/revoked/timed-out flow that
	// has left the owner's FlowObservations snapshot will never be offered again, so its
	// failure/cooldown attempt is dead weight. While the same flow is still offered, or the
	// list is incomplete (gate closed/temporarily not offered), the attempt is kept so the
	// live object's backoff, timeout/cancel and shared-group protection stay intact.
	OneShot bool
}

type memoryDirectorEstimate struct {
	CandidateID    string
	Generation     uint64
	EstimateBytes  uint64
	RemainingBytes uint64
}

type memoryDirectorGroupBlock struct {
	Group      string
	Generation uint64
	LevelEpoch uint64
	// BlockedAt is the observation clock when the uncertainty began (the timeout/cancel that
	// created the block). It anchors the bounded protection lifetime for carrier blocks that
	// have no positive owner exit evidence: see memoryDirectorCarrierBlockProtection.
	BlockedAt time.Time
	// CarrierOwner/CarrierGeneration identify the shared carrier generation encoded in Group
	// for a retire-flow group ("carrier-<ownerID>-<carrierGeneration>"). Zero for non-carrier
	// shared groups (the stable DNS/TUN exclusion groups): those are not one-shot carrier
	// generations and are never pruned by the superseded-generation rule.
	CarrierOwner      uint64
	CarrierGeneration uint64
}

type memoryDirectorSettle struct {
	kind        MemoryDirectorWaitKind
	until       time.Time
	actionID    string
	candidateID string
	generation  uint64
}

func (s memoryDirectorSettle) active() bool { return s.kind != "" && !s.until.IsZero() }

type memoryDirectorExpiredAction struct {
	action       MemoryDirectorAction
	deadline     time.Time
	factRecorded bool
}

const memoryDirectorExpiredActionLimit = 64

// MemoryDirectorPlanner is the decision state. Its zero value is usable (default config).
// See the file header for the value/copy semantics.
type MemoryDirectorPlanner struct {
	// Config is read on every call; zero fields use the defaults.
	Config MemoryDirectorConfig
	// lowYieldCooldown resolves the iOS capability policy snapshot at the
	// receipt. It is immutable after wiring; no executor writes Config.
	lowYieldCooldown func() time.Duration

	sequence       uint64
	actionSequence uint64

	haveObs   bool
	lastObsAt time.Time

	haveKnownObs bool
	lastLevel    resourceguard.Level
	levelEpoch   uint64

	haveBudgetEpoch   bool
	lastBudgetEpoch   uint64
	havePolicyVersion bool
	lastPolicyVersion uint64

	haveGeneration bool
	generation     uint64

	hasPending      bool
	pending         MemoryDirectorAction
	pendingDeadline time.Time
	// expired keeps bounded timeout adjudication identity so a late execution fact can still
	// be recorded after the pending account itself has been timed out and cleared.
	expired []memoryDirectorExpiredAction

	settle memoryDirectorSettle
	// flowRetireNotBefore is the planner-wide end of the accepted retire-flow cadence.
	// It is independent of the pressure level and synthetic resource generation, so a
	// Normal dip or generation change cannot reopen continuous Flow retirement early.
	flowRetireNotBefore time.Time

	attempts  []memoryDirectorAttempt
	estimates []memoryDirectorEstimate
	blocks    []memoryDirectorGroupBlock

	creditedBytes uint64
}

// CreditedBytes is the cumulative actually-released bytes credited from executed receipts.
// It only grows for Executed && ActualReleasedBytes > 0 receipts that matched the pending
// action and generation; duplicates, late receipts, failures and timeouts add nothing.
func (p *MemoryDirectorPlanner) CreditedBytes() uint64 {
	if p == nil {
		return 0
	}
	return p.creditedBytes
}

// PendingAction returns the action currently awaiting its receipt, if any.
func (p *MemoryDirectorPlanner) PendingAction() (MemoryDirectorAction, bool) {
	if p == nil {
		return MemoryDirectorAction{}, false
	}
	return p.pending, p.hasPending
}

// PendingDeadline returns the receipt deadline of the current pending action, if any.
func (p *MemoryDirectorPlanner) PendingDeadline() (time.Time, bool) {
	if p == nil || !p.hasPending || p.pendingDeadline.IsZero() {
		return time.Time{}, false
	}
	return p.pendingDeadline, true
}

// RemainingEstimate reports the planner's remaining estimate for one candidate/generation
// after credited actual releases. ok is false when no estimate has been recorded.
func (p *MemoryDirectorPlanner) RemainingEstimate(candidateID string, generation uint64) (uint64, bool) {
	if p == nil {
		return 0, false
	}
	for i := range p.estimates {
		if p.estimates[i].CandidateID == candidateID && p.estimates[i].Generation == generation {
			return p.estimates[i].RemainingBytes, true
		}
	}
	return 0, false
}

// clonePrivate makes the planner's slices private so that a copied planner can be advanced
// independently. It is called before any mutation.
func (p *MemoryDirectorPlanner) clonePrivate() {
	if len(p.attempts) > 0 {
		p.attempts = append([]memoryDirectorAttempt(nil), p.attempts...)
	}
	if len(p.estimates) > 0 {
		p.estimates = append([]memoryDirectorEstimate(nil), p.estimates...)
	}
	if len(p.blocks) > 0 {
		p.blocks = append([]memoryDirectorGroupBlock(nil), p.blocks...)
	}
	if len(p.expired) > 0 {
		p.expired = append([]memoryDirectorExpiredAction(nil), p.expired...)
	}
}

func memoryDirectorBackoff(base, maximum time.Duration, exponent int) time.Duration {
	if base <= 0 {
		return 0
	}
	if maximum <= 0 || base >= maximum {
		return maximum
	}
	if exponent <= 1 {
		return base
	}
	d := base
	for i := 1; i < exponent; i++ {
		if d >= maximum/2 {
			return maximum
		}
		d *= 2
	}
	if d > maximum {
		return maximum
	}
	return d
}

// Next consumes one observation, the holder candidate snapshot and any receipts delivered
// since the previous call, and returns the one Decision for this step. It is the only
// required entry point. Inputs are not retained by reference.
func (p *MemoryDirectorPlanner) Next(obs MemoryDirectorObs, candidates []MemoryDirectorCandidate, receipts []MemoryDirectorReceipt) MemoryDirectorDecision {
	if p == nil {
		return MemoryDirectorDecision{
			Kind:           MemoryDirectorDecisionWait,
			Reason:         "memory director: nil planner",
			DeadlineSignal: MemoryDirectorSignalNextObservation,
		}
	}
	p.Config = p.Config.normalized()
	p.clonePrivate()

	decision := MemoryDirectorDecision{
		DecidedAt:           obs.At,
		Obs:                 obs,
		BudgetVersion:       obs.BudgetVersion,
		DeadlineSignal:      MemoryDirectorSignalNextObservation,
		InstanceID:          obs.InstanceID,
		LifecycleGeneration: obs.LifecycleGeneration,
		Generation:          obs.Generation,
		Source:              obs.Source,
	}

	// A clock regression is rejected before anything is mutated. Debug-guide M04 injects
	// a backward clock; the safe answer is to hold, not to reopen a suppression.
	if p.haveObs && obs.At.Before(p.lastObsAt) {
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = fmt.Sprintf("observation rejected: time %s precedes the last accepted observation %s; state unchanged",
			obs.At.Format(time.RFC3339Nano), p.lastObsAt.Format(time.RFC3339Nano))
		if p.hasPending {
			decision.ActionID = p.pending.ActionID
			decision.DedupKey = p.pending.DedupKey
			decision.PendingActionID = p.pending.ActionID
		}
		return decision
	}

	p.sequence++
	decision.Sequence = p.sequence
	p.haveObs = true
	p.lastObsAt = obs.At

	// Receipts are applied first: an outcome earned under the previous decision must be
	// booked even when the fresh sample is already lower. Only the first matching receipt
	// can be applied; everything else is counted and ignored.
	var receiptAction MemoryDirectorAction
	if p.hasPending {
		receiptAction = p.pending
	}
	for _, receipt := range receipts {
		if p.adjudicateLateReceipt(receipt, obs.Generation, &decision) {
			continue
		}
		applied, outcome, remaining, ignored := p.applyReceipt(receipt, obs.Generation, obs.At)
		if !applied {
			decision.IgnoredReceipts++
			if decision.IgnoredReason == "" {
				decision.IgnoredReason = ignored
			}
			continue
		}
		decision.ReceiptApplied = true
		decision.Receipt = receipt
		decision.Outcome = outcome
		decision.RemainingEstimateBytes = remaining
		decision.ActionID = receipt.ActionID
	}
	decision.CreditedBytes = p.creditedBytes
	if decision.ReceiptApplied {
		// The fresh observation in this decision is the retest of the action whose receipt
		// was just applied. Carry the link explicitly instead of relying on time order.
		retest := &MemoryDirectorRetest{
			ActionID:             decision.Receipt.ActionID,
			ObservedAt:           obs.At,
			FootprintBytes:       obs.FootprintBytes,
			BeforeFootprintBytes: receiptAction.FootprintBytes,
			Known:                obs.Known && obs.FootprintBytes > 0,
		}
		if retest.Known {
			retest.DeltaBytes = int64(obs.FootprintBytes) - int64(receiptAction.FootprintBytes)
		}
		decision.Retest = retest
	}

	// A new generation invalidates old-generation work. The pending action is abandoned
	// (its late receipt will not match anything) and old attempt/estimate/block state is
	// pruned so the new generation is reviewed from first principles.
	if !p.haveGeneration {
		p.haveGeneration = true
		p.generation = obs.Generation
	} else if p.generation != obs.Generation {
		p.generation = obs.Generation
		p.pruneGeneration(obs.Generation)
		p.settle = memoryDirectorSettle{}
		if p.hasPending {
			cancelled := p.pending
			p.hasPending = false
			p.pending = MemoryDirectorAction{}
			p.pendingDeadline = time.Time{}
			decision.Kind = MemoryDirectorDecisionWait
			decision.ActionID = cancelled.ActionID
			decision.DedupKey = cancelled.DedupKey
			decision.Outcome = MemoryDirectorOutcomeCancelled
			decision.Reason = fmt.Sprintf("pending action %s (candidate %s, generation %d) abandoned: observation generation is now %d; stale-generation receipts are ignored and the new generation is re-reviewed",
				cancelled.ActionID, cancelled.CandidateID, cancelled.Generation, obs.Generation)
			decision.PendingActionID = ""
			return decision
		}
	}

	known := obs.Known && obs.FootprintBytes > 0
	validLevel := obs.Level <= resourceguard.LevelCritical

	// A known sample at a different pressure level starts a new level epoch. This is the
	// "drop below the threshold and re-enter" re-evaluation, not a usage-band change:
	// creeping from 41 to 46 within the same Critical/Triggered phase does not reset the
	// low-yield suppression of a candidate that already failed.
	if known && validLevel {
		if !p.haveKnownObs || obs.Level != p.lastLevel {
			p.levelEpoch++
			p.lastLevel = obs.Level
			p.haveKnownObs = true
			p.pruneLevelEpoch(p.levelEpoch)
		}
	}
	if !p.haveBudgetEpoch || p.lastBudgetEpoch != obs.BudgetEpoch {
		p.lastBudgetEpoch = obs.BudgetEpoch
		p.haveBudgetEpoch = true
		p.pruneBudgetEpoch(obs.BudgetEpoch)
	}
	if !p.havePolicyVersion || p.lastPolicyVersion != obs.PolicyVersion {
		p.lastPolicyVersion = obs.PolicyVersion
		p.havePolicyVersion = true
		p.prunePolicyVersion(obs.PolicyVersion)
	}

	// If pressure fell enough that the pending action's kind is no longer permitted, the
	// unexecuted action is revoked. Its receipt (if it ever comes) is ignored.
	if p.hasPending && known && validLevel && !MemoryDirectorKindPermitted(obs.Level, p.pending.Kind) {
		cancelled := p.pending
		p.hasPending = false
		p.pending = MemoryDirectorAction{}
		p.pendingDeadline = time.Time{}
		p.recordCancelled(cancelled, obs.At)
		p.blockSharedGroup(cancelled, obs.At)
		decision.Kind = MemoryDirectorDecisionStop
		decision.ActionID = cancelled.ActionID
		decision.DedupKey = cancelled.DedupKey
		decision.Outcome = MemoryDirectorOutcomeCancelled
		decision.Reason = fmt.Sprintf("pending action %s (candidate %s, kind %s) revoked: pressure level %s no longer permits it; its late receipt is ignored",
			cancelled.ActionID, cancelled.CandidateID, cancelled.Kind, obs.Level)
		decision.PendingActionID = ""
		decision.DeadlineSignal = MemoryDirectorSignalNextObservation
		return decision
	}

	// Bounded settlement window after a release-pending/page-pending receipt. While it
	// is open no other action is issued: the previous object may still be occupying
	// memory. At the normal level the window is irrelevant and is cleared.
	if p.settle.active() {
		if known && validLevel && obs.Level == resourceguard.LevelNormal {
			p.settle = memoryDirectorSettle{}
		} else if obs.At.Before(p.settle.until) {
			decision.Kind = MemoryDirectorDecisionWait
			decision.ActionID = p.settle.actionID
			decision.Reason = fmt.Sprintf("settlement window (%s) for action %s (candidate %s): waiting until %s before deciding again",
				p.settle.kind, p.settle.actionID, p.settle.candidateID, p.settle.until.Format(time.RFC3339Nano))
			decision.DeadlineSignal = MemoryDirectorSignalSettle
			decision.WaitUntil = p.settle.until
			return decision
		} else {
			p.settle = memoryDirectorSettle{}
		}
	}

	// An action with no receipt by its deadline is timed out. Its late receipt is ignored
	// and a shared group is marked uncertain (handled in blockSharedGroup).
	if p.hasPending {
		if !p.pendingDeadline.IsZero() && !obs.At.Before(p.pendingDeadline) {
			cancelled := p.pending
			deadline := p.pendingDeadline
			p.noteExpiredAction(cancelled, deadline)
			p.hasPending = false
			p.pending = MemoryDirectorAction{}
			p.pendingDeadline = time.Time{}
			p.recordTimeout(cancelled, obs.At)
			p.blockSharedGroup(cancelled, obs.At)
			decision.Kind = MemoryDirectorDecisionWait
			decision.ActionID = cancelled.ActionID
			decision.DedupKey = cancelled.DedupKey
			decision.Outcome = MemoryDirectorOutcomeTimedOut
			decision.Reason = fmt.Sprintf("pending action %s (candidate %s) exceeded its receipt deadline %s; its late receipt is ignored; waiting for a fresh observation",
				cancelled.ActionID, cancelled.CandidateID, deadline.Format(time.RFC3339Nano))
			decision.DeadlineSignal = MemoryDirectorSignalNextObservation
			decision.PendingActionID = ""
			return decision
		}
		decision.Kind = MemoryDirectorDecisionWait
		decision.ActionID = p.pending.ActionID
		decision.DedupKey = p.pending.DedupKey
		decision.Reason = fmt.Sprintf("awaiting receipt for action %s (candidate %s, generation %d, dedup %s); receipt deadline %s",
			p.pending.ActionID, p.pending.CandidateID, p.pending.Generation, p.pending.DedupKey, p.pendingDeadline.Format(time.RFC3339Nano))
		decision.DeadlineSignal = MemoryDirectorSignalReceipt
		decision.WaitUntil = p.pendingDeadline
		decision.PendingActionID = p.pending.ActionID
		return decision
	}

	// A receipt that reported a timeout closes the wait for this step; the next fresh
	// observation is required before another action (the timed-out work may still be out).
	if decision.ReceiptApplied && decision.Outcome == MemoryDirectorOutcomeTimedOut {
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = fmt.Sprintf("action %s timed out; its late receipt is ignored; waiting for the next observation before deciding again", decision.Receipt.ActionID)
		decision.DeadlineSignal = MemoryDirectorSignalNextObservation
		decision.PendingActionID = ""
		return decision
	}

	if !validLevel {
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = fmt.Sprintf("unknown pressure level %d: refusing to emit an action", uint8(obs.Level))
		decision.DeadlineSignal = MemoryDirectorSignalNextObservation
		return decision
	}
	if !known {
		decision.Kind = MemoryDirectorDecisionWait
		decision.Reason = "footprint measurement unavailable (Known=false or FootprintBytes=0): holding; no action is derived from an unmeasured sample"
		decision.DeadlineSignal = MemoryDirectorSignalNextObservation
		return decision
	}
	normalCandidateOffered := false
	if obs.Level == resourceguard.LevelNormal {
		// Normal is normally a hard Stop for the Director. The one exception is a candidate
		// whose kind the permission table explicitly permits at Normal (today only the
		// ordinary-layered-reclaim drop/shrink candidate). The evidence gate already checked
		// the legacy resume line/cooldowns/busy flags; if no such candidate was offered, keep
		// the original Normal Stop unchanged.
		for index := range candidates {
			candidate := candidates[index]
			if candidate.Available && MemoryDirectorKindPermitted(obs.Level, candidate.Kind) {
				normalCandidateOffered = true
				break
			}
		}
	}
	if obs.Level == resourceguard.LevelNormal && !normalCandidateOffered {
		decision.Kind = MemoryDirectorDecisionStop
		decision.Reason = fmt.Sprintf("pressure level normal at footprint %d B: memory director emits no action; a new pressure level re-evaluates", obs.FootprintBytes)
		decision.DeadlineSignal = MemoryDirectorSignalPressureChange
		return decision
	}

	// Prune attempt history only on positive exit evidence, never on mere absence:
	//   - Retired: the owner receipt reported the object retired (release-pending/pages-pending/
	//     object-retired success); once the candidate is no longer offered it can never return.
	//   - OneShot (retire-flow) + COMPLETE candidate snapshot: the owner's FlowObservations
	//     enumerates every tracked, non-detached flow under its access lock and allocates
	//     flow IDs monotonically without reuse. A flow candidate absent from a complete
	//     gate-open snapshot has left the owner's management (it was closed/retired), so a
	//     rejected/revoked/timed-out attempt for it can never be consulted again.
	// When obs.CandidatesIncomplete is true the candidates that were not offered are unknown,
	// not absent: live-object failure backoff and shared-group protection must survive.
	if len(p.attempts) > 0 {
		kept := p.attempts[:0]
		for index := range p.attempts {
			attempt := p.attempts[index]
			offered := memoryDirectorCandidateOffered(candidates, attempt.CandidateID)
			if !offered && (attempt.Retired || (attempt.OneShot && !obs.CandidatesIncomplete)) {
				continue
			}
			kept = append(kept, attempt)
		}
		for index := len(kept); index < len(p.attempts); index++ {
			p.attempts[index] = memoryDirectorAttempt{}
		}
		p.attempts = kept
	}

	// Shared-group blocks are bounded by carrier identity as well, but only on positive
	// evidence. A block created for a retire-flow shared group carries the carrier identity
	// parsed from carrier-<ownerID>-<carrierGeneration>. When the candidate snapshot is
	// complete:
	//   - a sibling candidate of the same SharedGroup still offered -> live holder, keep;
	//   - an unresolved flow return of the group (obs.PendingReturnSharedGroups) -> keep;
	//   - otherwise a newer generation of the SAME carrier owner offered in this snapshot
	//     proves the block's generation was superseded and exited (LazyOutbound's generation is
	//     its monotonic build counter; an old build never becomes current again), so drop it;
	//   - no such evidence (including a temporarily idle carrier that may be reused) -> keep.
	// Non-carrier blocks (DNS/TUN fixed exclusion groups, opaque test groups) are never
	// touched here: an absent stable candidate is not an exit signal.
	// An incomplete snapshot (obs.CandidatesIncomplete) proves nothing and prunes no block.
	if len(p.blocks) > 0 && !obs.CandidatesIncomplete {
		kept := p.blocks[:0]
		for index := range p.blocks {
			block := p.blocks[index]
			if block.CarrierOwner == 0 {
				kept = append(kept, block)
				continue
			}
			liveSibling := false
			for candidateIndex := range candidates {
				candidate := candidates[candidateIndex]
				if candidate.SharedGroup == block.Group && candidate.Generation == block.Generation {
					liveSibling = true
					break
				}
			}
			if liveSibling {
				kept = append(kept, block)
				continue
			}
			pendingReturn := false
			for _, group := range obs.PendingReturnSharedGroups {
				if group == block.Group {
					pendingReturn = true
					break
				}
			}
			if pendingReturn {
				kept = append(kept, block)
				continue
			}
			superseded := false
			for candidateIndex := range candidates {
				ownerID, generation, ok := memoryDirectorParseCarrierSharedGroup(candidates[candidateIndex].SharedGroup)
				if ok && ownerID == block.CarrierOwner && generation > block.CarrierGeneration {
					superseded = true
					break
				}
			}
			// Owner lifecycle evidence: the all-state CarrierLeaseObservations ledger is
			// positive exit evidence. Terminal (closed: no dial succeeds and no build starts)
			// can never produce a flow again; a higher generation of the same owner supersedes
			// the blocked generation. When the snapshot covered every registered carrier owner
			// (CarrierStatesComplete) an absent owner has left the outbound manager (its
			// OwnerID is never reused). A present, non-terminal, same-generation owner is a
			// live carrier (possibly temporarily idle): it keeps its block and is exempt from
			// the age bound below. If the lifecycle snapshot is unavailable (false), absence
			// is unknown, never exit.
			ownerKnownLive := false
			if !superseded {
				for _, state := range obs.CarrierStates {
					if state.OwnerID != block.CarrierOwner {
						continue
					}
					if state.Terminal || state.Generation > block.CarrierGeneration {
						superseded = true
						break
					}
					if state.Generation == block.CarrierGeneration {
						ownerKnownLive = true
					}
				}
				if !superseded && obs.CarrierStatesComplete && !ownerKnownLive {
					ownerFound := false
					for _, state := range obs.CarrierStates {
						if state.OwnerID == block.CarrierOwner {
							ownerFound = true
							break
						}
					}
					if !ownerFound {
						superseded = true
					}
				}
			}
			if superseded {
				continue
			}
			if ownerKnownLive {
				kept = append(kept, block)
				continue
			}
			// Equivalent bounded protection when no owner lifecycle evidence is available: a
			// timed-out/cancelled carrier generation cannot keep an unbounded history across a
			// churn of different carrier owners. After the declared protection window, with
			// complete snapshots, no live sibling and no unresolved return, the block expires.
			// A live sibling or pending return above still keeps it regardless of age.
			if !block.BlockedAt.IsZero() && obs.At.Sub(block.BlockedAt) >= memoryDirectorCarrierBlockProtection {
				continue
			}
			kept = append(kept, block)
		}
		for index := len(kept); index < len(p.blocks); index++ {
			p.blocks[index] = memoryDirectorGroupBlock{}
		}
		p.blocks = kept
	}

	// Candidate eligibility: candidate + permission + fresh generation + not suppressed +
	// not in an uncertain shared group. A drop in footprint never creates a candidate.
	type eligibleCandidate struct {
		index     int
		key       string
		remaining uint64
	}
	eligible := make([]eligibleCandidate, 0, len(candidates))
	var invalid, unavailable, staleGeneration, notPermitted, groupBlocked, exhausted, cooling int
	var flowRetireCadence int
	var earliestCooldown time.Time
	reject := func(candidate MemoryDirectorCandidate, reason string, cooldownUntil time.Time) {
		decision.Rejected = append(decision.Rejected, MemoryDirectorRejectedCandidate{
			CandidateID:   candidate.ID,
			Kind:          candidate.Kind,
			Owner:         candidate.Owner,
			Generation:    candidate.Generation,
			EstimateBytes: candidate.EstimateBytes,
			TargetBytes:   candidate.TargetBytes,
			Available:     candidate.Available,
			Reason:        reason,
			CooldownUntil: cooldownUntil,
		})
	}
	for i := range candidates {
		candidate := candidates[i]
		if candidate.ID == "" || candidate.Owner == "" {
			invalid++
			reject(candidate, "invalid-candidate", time.Time{})
			continue
		}
		if !candidate.Available {
			unavailable++
			reject(candidate, "unavailable", time.Time{})
			continue
		}
		if candidate.Generation != obs.Generation {
			staleGeneration++
			reject(candidate, "stale-generation", time.Time{})
			continue
		}
		if !MemoryDirectorKindPermitted(obs.Level, candidate.Kind) {
			notPermitted++
			reject(candidate, "not-permitted", time.Time{})
			continue
		}
		if candidate.Kind == MemoryDirectorKindRetireFlow && !p.flowRetireNotBefore.IsZero() && obs.At.Before(p.flowRetireNotBefore) {
			flowRetireCadence++
			reject(candidate, "flow-retire-cadence", p.flowRetireNotBefore)
			if earliestCooldown.IsZero() || p.flowRetireNotBefore.Before(earliestCooldown) {
				earliestCooldown = p.flowRetireNotBefore
			}
			continue
		}
		if p.groupIsBlocked(candidate) {
			groupBlocked++
			reject(candidate, "shared-group-uncertain", time.Time{})
			continue
		}
		key := p.conditionKey(candidate, obs)
		// A positive release may be followed by a genuinely changed declaration (the holder
		// now offers the next quantum). Re-open that progress step for the SAME stable
		// condition key; low-yield/failure outcomes deliberately do not enter this path.
		// At Armed, DNS keeps its SuccessCooldown: clear the exhausted latch for the new
		// declaration but do not wipe the cooldown. Critical keeps the existing immediate
		// continuation so emergency reclaim is not throttled.
		if candidate.Kind == MemoryDirectorKindDNSCacheTrim && obs.Level < resourceguard.LevelCritical {
			p.reopenAfterPositiveReleaseKeepingCooldownLocked(key, candidate)
		} else {
			p.reopenAfterPositiveReleaseLocked(key, candidate)
		}
		if attempt, ok := p.findAttempt(key); ok {
			if attempt.Exhausted {
				exhausted++
				reject(candidate, "low-yield-exhausted", time.Time{})
				continue
			}
			if obs.At.Before(attempt.CooldownUntil) {
				cooling++
				reject(candidate, "cooling-down", attempt.CooldownUntil)
				if earliestCooldown.IsZero() || attempt.CooldownUntil.Before(earliestCooldown) {
					earliestCooldown = attempt.CooldownUntil
				}
				continue
			}
		}
		remaining := candidate.EstimateBytes
		if estimate, ok := p.findEstimate(candidate.ID, candidate.Generation); ok && estimate.EstimateBytes == candidate.EstimateBytes {
			remaining = estimate.RemainingBytes
		}
		if remaining == 0 && candidate.EstimateBytes > 0 {
			exhausted++
			reject(candidate, "remaining-estimate-exhausted", time.Time{})
			continue
		}
		eligible = append(eligible, eligibleCandidate{index: i, key: key, remaining: remaining})
	}

	if len(eligible) == 0 {
		decision.Kind = MemoryDirectorDecisionStop
		decision.DeadlineSignal = MemoryDirectorSignalEvidenceChange
		if len(candidates) == 0 {
			decision.Reason = fmt.Sprintf("no candidate offered at footprint %d B, level %s: a footprint drop or idle change is not a candidate action", obs.FootprintBytes, obs.Level)
			return decision
		}
		decision.Reason = fmt.Sprintf("no usable candidate (%d offered at footprint %d B, level %s): invalid=%d unavailable=%d stale-generation=%d not-permitted=%d shared-group-uncertain=%d low-yield-exhausted=%d cooling-down=%d flow-retire-cadence=%d",
			len(candidates), obs.FootprintBytes, obs.Level, invalid, unavailable, staleGeneration, notPermitted, groupBlocked, exhausted, cooling, flowRetireCadence)
		if (cooling > 0 || flowRetireCadence > 0) && !earliestCooldown.IsZero() {
			decision.Kind = MemoryDirectorDecisionWait
			decision.DeadlineSignal = MemoryDirectorSignalCooldown
			decision.WaitUntil = earliestCooldown
			decision.Reason += fmt.Sprintf("; earliest cooldown ends %s", earliestCooldown.Format(time.RFC3339Nano))
		}
		return decision
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		return memoryDirectorCandidateLess(candidates[eligible[i].index], candidates[eligible[j].index])
	})
	best := eligible[0]
	chosen := candidates[best.index]
	for i := 1; i < len(eligible); i++ {
		reject(candidates[eligible[i].index], "eligible-not-selected", time.Time{})
	}

	p.actionSequence++
	actionID := memoryDirectorActionID(obs.InstanceID, p.actionSequence)
	reason := fmt.Sprintf("selected candidate %s (%s, owner %s, generation %d) at level %s: costRank %d, confidence %d, estimate %d B, remaining estimate %d B, sharedGroup %q; an owner receipt with executed actual release is still required",
		chosen.ID, chosen.Kind, chosen.Owner, chosen.Generation, obs.Level, chosen.CostRank, chosen.Confidence, chosen.EstimateBytes, best.remaining, chosen.SharedGroup)
	action := MemoryDirectorAction{
		ActionID:               actionID,
		Kind:                   chosen.Kind,
		CandidateID:            chosen.ID,
		Owner:                  chosen.Owner,
		Generation:             chosen.Generation,
		Reason:                 reason,
		EstimateBytes:          chosen.EstimateBytes,
		RemainingEstimateBytes: best.remaining,
		TargetBytes:            chosen.TargetBytes,
		Confidence:             chosen.Confidence,
		CostRank:               chosen.CostRank,
		SharedGroup:            chosen.SharedGroup,
		DedupKey:               best.key,
		Level:                  obs.Level,
		LevelEpoch:             p.levelEpoch,
		Source:                 obs.Source,
		BudgetVersion:          obs.BudgetVersion,
		BudgetEpoch:            obs.BudgetEpoch,
		PolicyVersion:          obs.PolicyVersion,
		FootprintBytes:         obs.FootprintBytes,
		Connections:            obs.Connections,
		DecidedAt:              obs.At,
		InstanceID:             obs.InstanceID,
		LifecycleGeneration:    obs.LifecycleGeneration,
	}
	p.pending = action
	p.hasPending = true
	p.pendingDeadline = obs.At.Add(p.Config.ActionTimeout)

	decision.Kind = MemoryDirectorDecisionAction
	decision.Reason = reason
	decision.DeadlineSignal = MemoryDirectorSignalReceipt
	decision.WaitUntil = p.pendingDeadline
	decision.ActionID = action.ActionID
	decision.DedupKey = best.key
	decision.Action = action
	decision.PendingActionID = action.ActionID
	return decision
}

// CancelPending cancels the action currently awaiting a receipt (e.g. a caller-side
// revocation). The cancelled action's late receipt will no longer match anything and is
// ignored. The candidate is put on the failure backoff (not the low-yield attempt cap) and
// a non-empty SharedGroup is marked uncertain for this level epoch.
func (p *MemoryDirectorPlanner) CancelPending(reason string, at time.Time) MemoryDirectorDecision {
	if p == nil {
		return MemoryDirectorDecision{Kind: MemoryDirectorDecisionWait, Reason: "memory director: nil planner", DeadlineSignal: MemoryDirectorSignalNextObservation}
	}
	p.Config = p.Config.normalized()
	p.clonePrivate()
	decision := MemoryDirectorDecision{
		Kind:                MemoryDirectorDecisionWait,
		DeadlineSignal:      MemoryDirectorSignalNextObservation,
		DecidedAt:           at,
		BudgetVersion:       p.pending.BudgetVersion,
		InstanceID:          p.pending.InstanceID,
		LifecycleGeneration: p.pending.LifecycleGeneration,
		Generation:          p.pending.Generation,
		Source:              p.pending.Source,
	}
	if !p.hasPending {
		decision.Reason = "cancel ignored: no pending action"
		return decision
	}
	p.sequence++
	decision.Sequence = p.sequence
	cancelled := p.pending
	p.hasPending = false
	p.pending = MemoryDirectorAction{}
	p.pendingDeadline = time.Time{}
	p.recordCancelled(cancelled, at)
	p.blockSharedGroup(cancelled, at)
	decision.ActionID = cancelled.ActionID
	decision.DedupKey = cancelled.DedupKey
	decision.Outcome = MemoryDirectorOutcomeCancelled
	decision.Reason = fmt.Sprintf("pending action %s (candidate %s, generation %d) cancelled: %s; its late receipt is ignored", cancelled.ActionID, cancelled.CandidateID, cancelled.Generation, reason)
	decision.PendingActionID = ""
	return decision
}

func memoryDirectorWaitKindValid(wait MemoryDirectorWaitKind) bool {
	if wait == "" {
		wait = MemoryDirectorWaitNone
	}
	switch wait {
	case MemoryDirectorWaitNone, MemoryDirectorWaitReleasePending, MemoryDirectorWaitPagePending, MemoryDirectorWaitTimeout:
		return true
	default:
		return false
	}
}

func sameMemoryDirectorAction(left, right MemoryDirectorAction) bool {
	return left.ActionID == right.ActionID && left.CandidateID == right.CandidateID &&
		left.Generation == right.Generation
}

func (p *MemoryDirectorPlanner) noteExpiredAction(action MemoryDirectorAction, deadline time.Time) int {
	for i := range p.expired {
		if sameMemoryDirectorAction(p.expired[i].action, action) {
			return i
		}
	}
	if len(p.expired) >= memoryDirectorExpiredActionLimit {
		copy(p.expired, p.expired[1:])
		p.expired = p.expired[:len(p.expired)-1]
	}
	p.expired = append(p.expired, memoryDirectorExpiredAction{action: action, deadline: deadline})
	return len(p.expired) - 1
}

// adjudicateLateReceipt is the time-of-arrival gate. A timer-stamped receipt that reaches the
// scheduler at/after its action's receipt deadline is preserved once as an execution fact, but it
// cannot consume the pending action, suppress the timeout, or add credit. A receipt stamped
// before the deadline follows the normal applyReceipt path even if the next poll happens later.
// Zero ReceivedAt keeps legacy/manual planner receipts on the historical path.
func (p *MemoryDirectorPlanner) adjudicateLateReceipt(receipt MemoryDirectorReceipt, observedGeneration uint64, decision *MemoryDirectorDecision) bool {
	if receipt.Replicate || receipt.ReceivedAt.IsZero() || receipt.Generation != observedGeneration {
		return false
	}
	wait := receipt.WaitKind
	if wait == "" {
		wait = MemoryDirectorWaitNone
	}
	if !memoryDirectorWaitKindValid(wait) {
		return false
	}
	index := -1
	deadline := time.Time{}
	if p.hasPending && sameMemoryDirectorAction(receiptToAction(receipt), p.pending) {
		if receipt.ReceivedAt.Before(p.pendingDeadline) {
			return false
		}
		index = p.noteExpiredAction(p.pending, p.pendingDeadline)
		deadline = p.pendingDeadline
	} else {
		for i := range p.expired {
			if sameMemoryDirectorAction(receiptToAction(receipt), p.expired[i].action) {
				index = i
				deadline = p.expired[i].deadline
				break
			}
		}
		if index < 0 || receipt.ReceivedAt.Before(deadline) {
			return false
		}
	}
	if !p.expired[index].factRecorded {
		p.expired[index].factRecorded = true
		decision.LateReceipts = append(decision.LateReceipts, receipt)
	}
	decision.IgnoredReceipts++
	if decision.IgnoredReason == "" {
		decision.IgnoredReason = "receipt arrived at/after the action deadline; recorded as late execution fact only"
	}
	return true
}

func receiptToAction(receipt MemoryDirectorReceipt) MemoryDirectorAction {
	return MemoryDirectorAction{ActionID: receipt.ActionID, CandidateID: receipt.CandidateID, Generation: receipt.Generation}
}

// applyReceipt matches one receipt against the single pending action and books exactly
// one outcome. A receipt that does not match is ignored without mutating anything. A
// receipt whose generation is not the observed generation is late old-generation evidence:
// it is ignored, even if it happens to carry the pending action's generation. The
// observation generation is the boundary; old releases are not credited across it.
func (p *MemoryDirectorPlanner) applyReceipt(receipt MemoryDirectorReceipt, observedGeneration uint64, now time.Time) (applied bool, outcome MemoryDirectorOutcome, remaining uint64, ignored string) {
	if receipt.Replicate {
		return false, "", 0, "receipt flagged Replicate (duplicate delivery) is ignored"
	}
	if !p.hasPending {
		return false, "", 0, "no pending action to match receipt"
	}
	if receipt.Generation != observedGeneration {
		return false, "", 0, fmt.Sprintf("receipt generation %d is not the observed generation %d; ignored as late old-generation evidence",
			receipt.Generation, observedGeneration)
	}
	if receipt.ActionID != p.pending.ActionID {
		return false, "", 0, fmt.Sprintf("receipt actionID %q does not match pending action %q", receipt.ActionID, p.pending.ActionID)
	}
	if receipt.CandidateID != p.pending.CandidateID || receipt.Generation != p.pending.Generation {
		return false, "", 0, fmt.Sprintf("receipt candidate/generation (%q, %d) does not match pending (%q, %d); ignored as stale",
			receipt.CandidateID, receipt.Generation, p.pending.CandidateID, p.pending.Generation)
	}
	wait := receipt.WaitKind
	if wait == "" {
		wait = MemoryDirectorWaitNone
	}
	if !memoryDirectorWaitKindValid(wait) {
		return false, "", 0, fmt.Sprintf("receipt has unknown wait kind %q; ignored", receipt.WaitKind)
	}

	action := p.pending
	deadline := p.pendingDeadline
	p.hasPending = false
	p.pending = MemoryDirectorAction{}
	p.pendingDeadline = time.Time{}

	if wait == MemoryDirectorWaitTimeout {
		p.noteExpiredAction(action, deadline)
		p.recordTimeout(action, now)
		p.blockSharedGroup(action, now)
		return true, MemoryDirectorOutcomeTimedOut, p.remainingForAction(action), ""
	}
	if !receipt.Executed {
		if receipt.Preempted {
			// Higher-priority work took the single executor before this action started. No
			// owner call happened, so this is neither a release nor an owner failure: close
			// the pending slot and let the next candidate evaluation (which may be the same
			// Next call) re-offer under the normal per-candidate condition key.
			return true, MemoryDirectorOutcomeNotExecuted, p.remainingForAction(action), ""
		}
		p.recordFailure(action, now)
		return true, MemoryDirectorOutcomeNotExecuted, p.remainingForAction(action), ""
	}

	credit := receipt.ActualReleasedBytes
	if credit > 0 {
		remaining = p.creditAction(action, credit)
	} else {
		remaining = p.remainingForAction(action)
	}

	switch {
	case wait == MemoryDirectorWaitReleasePending:
		p.recordFlowRetireCadence(action, receipt, now)
		until := now.Add(p.Config.SettleWindow)
		p.settle = memoryDirectorSettle{kind: wait, until: until, actionID: action.ActionID, candidateID: action.CandidateID, generation: action.Generation}
		p.recordReleasePending(action, now, until)
		if receipt.ObjectRetired {
			p.markAttemptRetired(action)
		}
		return true, MemoryDirectorOutcomeReleaseWait, remaining, ""
	case wait == MemoryDirectorWaitPagePending || (receipt.ObjectRetired && !receipt.PagesReturnedKnown):
		p.recordFlowRetireCadence(action, receipt, now)
		until := now.Add(p.Config.SettleWindow)
		p.settle = memoryDirectorSettle{kind: MemoryDirectorWaitPagePending, until: until, actionID: action.ActionID, candidateID: action.CandidateID, generation: action.Generation}
		p.recordPagesPending(action, now, until)
		if receipt.ObjectRetired {
			p.markAttemptRetired(action)
		}
		return true, MemoryDirectorOutcomePagesPending, remaining, ""
	case credit > 0:
		p.recordFlowRetireCadence(action, receipt, now)
		if remaining == 0 {
			p.recordProgress(action, now, MemoryDirectorOutcomeSuccess, remaining, receipt.ObjectRetired)
			return true, MemoryDirectorOutcomeSuccess, remaining, ""
		}
		p.recordProgress(action, now, MemoryDirectorOutcomePartial, remaining, receipt.ObjectRetired)
		return true, MemoryDirectorOutcomePartial, remaining, ""
	case receipt.NoLayerObserved:
		// Actual execution fact comes first: no layer ran, so even a process-memory drop
		// observed across the admission check is not reclaim progress. Leave all retry/backoff
		// counters and deadlines exactly as they were (neither spend nor clear them).
		p.recordNoLayer(action, now)
		return true, MemoryDirectorOutcomeNoLayer, remaining, ""
	case receipt.FootprintUnmeasured:
		// Same executor summary says both sides of the footprint pair were not measured.
		// Keep the pending slot closed, but do not charge the low-yield attempt cap or start a
		// cooldown on evidence that was never obtained.
		p.recordUnmeasured(action, now)
		return true, MemoryDirectorOutcomeUnmeasured, remaining, ""
	case receipt.ProgressObserved:
		// Executed by the ordinary-layered executor with a measured footprint reduction, but
		// with no owner-byte ledger: advance continuation/retest accounting without touching
		// creditedBytes. This is an explicit outcome so it cannot be mistaken for owner credit.
		p.recordProgress(action, now, MemoryDirectorOutcomeProgress, remaining, false)
		return true, MemoryDirectorOutcomeProgress, remaining, ""
	default:
		// Executed with zero actual release (and no pending-release wait state): low
		// yield. An already-retired object is exhausted immediately; otherwise the
		// cooldown/max-attempt rule below decides.
		p.recordLowYield(action, now, receipt.ObjectRetired)
		return true, MemoryDirectorOutcomeLowYield, remaining, ""
	}
}

// recordFlowRetireCadence starts the proactive Flow retirement interval only when an
// accepted retirement receipt is applied. Non-executed/failure/timeout and low-yield
// paths return before reaching an accepted branch, so they never throttle other flows.
func (p *MemoryDirectorPlanner) recordFlowRetireCadence(action MemoryDirectorAction, receipt MemoryDirectorReceipt, now time.Time) {
	if action.Kind != MemoryDirectorKindRetireFlow || !receipt.Executed || !receipt.ObjectRetired {
		return
	}
	acceptedAt := now
	if !receipt.ReceivedAt.IsZero() {
		acceptedAt = receipt.ReceivedAt
	}
	until := acceptedAt.Add(p.Config.FlowRetireInterval)
	if until.After(p.flowRetireNotBefore) {
		p.flowRetireNotBefore = until
	}
}

// conditionKey builds the retry/suppression identity of a candidate in its current
// evidence. The raw footprint and BudgetVersion are intentionally absent: 41 -> 46 in the
// same Critical phase and per-poll republication must not re-open a failed candidate.
// SharedGroup stays because it is real conflict topology (DNS/TUN use a fixed group and a Flow's
// carrier reference is stamped once in ConnectionManager.initConnState); Confidence/CostRank
// are ranking hints, not evidence, and Available is always true for a key looked up here.
func (p *MemoryDirectorPlanner) conditionKey(candidate MemoryDirectorCandidate, obs MemoryDirectorObs) string {
	return fmt.Sprintf("md2|id=%s|kind=%s|owner=%s|gen=%d|group=%s|ogen=%d|policy=%d|budgetEpoch=%d|levelEpoch=%d",
		candidate.ID, candidate.Kind, candidate.Owner, candidate.Generation,
		candidate.SharedGroup, obs.Generation, obs.PolicyVersion, obs.BudgetEpoch, p.levelEpoch)
}

// memoryDirectorActionID makes action IDs unique across timer/planner instances and reloads.
// The timer supplies its globally monotone InstanceID through Obs; pure planner tests (and
// old callers that do not have an instance) keep the deterministic legacy format.
func memoryDirectorActionID(instanceID, sequence uint64) string {
	if instanceID == 0 {
		return fmt.Sprintf("memory-director-%06d", sequence)
	}
	return fmt.Sprintf("memory-director-i%06d-%06d", instanceID, sequence)
}

// memoryDirectorCandidateLess is the deterministic, stable ordering among eligible
// candidates: cheaper cost first, then higher confidence, larger estimated release, then
// the stable ID (and remaining fields as final tie-breakers).
func memoryDirectorCandidateLess(left, right MemoryDirectorCandidate) bool {
	if left.CostRank != right.CostRank {
		return left.CostRank < right.CostRank
	}
	if left.Confidence != right.Confidence {
		return left.Confidence > right.Confidence
	}
	if left.EstimateBytes != right.EstimateBytes {
		return left.EstimateBytes > right.EstimateBytes
	}
	if left.ID != right.ID {
		return left.ID < right.ID
	}
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	if left.Owner != right.Owner {
		return left.Owner < right.Owner
	}
	if left.Generation != right.Generation {
		return left.Generation < right.Generation
	}
	if left.SharedGroup != right.SharedGroup {
		return left.SharedGroup < right.SharedGroup
	}
	if left.TargetBytes != right.TargetBytes {
		return left.TargetBytes < right.TargetBytes
	}
	return left.Available && !right.Available
}

func (p *MemoryDirectorPlanner) findAttempt(key string) (memoryDirectorAttempt, bool) {
	for i := range p.attempts {
		if p.attempts[i].Key == key {
			return p.attempts[i], true
		}
	}
	return memoryDirectorAttempt{}, false
}

// memoryDirectorCandidateOffered reports whether candidateID is in this observation's
// offered candidate list (pure, allocation-free).
func memoryDirectorCandidateOffered(candidates []MemoryDirectorCandidate, candidateID string) bool {
	for index := range candidates {
		if candidates[index].ID == candidateID {
			return true
		}
	}
	return false
}

// markAttemptRetired flags the already-recorded attempt for this action so the next Next
// call can drop it once the candidate is no longer offered.
func (p *MemoryDirectorPlanner) markAttemptRetired(action MemoryDirectorAction) {
	for index := range p.attempts {
		if p.attempts[index].Key == action.DedupKey {
			p.attempts[index].Retired = true
			return
		}
	}
}

func (p *MemoryDirectorPlanner) findEstimate(candidateID string, generation uint64) (memoryDirectorEstimate, bool) {
	for i := range p.estimates {
		if p.estimates[i].CandidateID == candidateID && p.estimates[i].Generation == generation {
			return p.estimates[i], true
		}
	}
	return memoryDirectorEstimate{}, false
}

func (p *MemoryDirectorPlanner) ensureAttempt(action MemoryDirectorAction, now time.Time) *memoryDirectorAttempt {
	for i := range p.attempts {
		if p.attempts[i].Key == action.DedupKey {
			return &p.attempts[i]
		}
	}
	p.attempts = append(p.attempts, memoryDirectorAttempt{
		Key:           action.DedupKey,
		CandidateID:   action.CandidateID,
		Generation:    action.Generation,
		LevelEpoch:    action.LevelEpoch,
		BudgetEpoch:   action.BudgetEpoch,
		PolicyVersion: action.PolicyVersion,
		OneShot:       action.Kind == MemoryDirectorKindRetireFlow,
	})
	return &p.attempts[len(p.attempts)-1]
}

func (p *MemoryDirectorPlanner) remainingForAction(action MemoryDirectorAction) uint64 {
	remaining := action.EstimateBytes
	for i := range p.estimates {
		if p.estimates[i].CandidateID == action.CandidateID && p.estimates[i].Generation == action.Generation {
			if p.estimates[i].EstimateBytes == action.EstimateBytes {
				remaining = p.estimates[i].RemainingBytes
			}
			break
		}
	}
	return remaining
}

// creditAction adds the actual released bytes (the only credited amount) and reduces the
// candidate's estimate item, never below zero.
func (p *MemoryDirectorPlanner) creditAction(action MemoryDirectorAction, actual uint64) uint64 {
	index := -1
	for i := range p.estimates {
		if p.estimates[i].CandidateID == action.CandidateID && p.estimates[i].Generation == action.Generation {
			index = i
			break
		}
	}
	if index < 0 {
		p.estimates = append(p.estimates, memoryDirectorEstimate{
			CandidateID:    action.CandidateID,
			Generation:     action.Generation,
			EstimateBytes:  action.EstimateBytes,
			RemainingBytes: action.EstimateBytes,
		})
		index = len(p.estimates) - 1
	}
	estimate := &p.estimates[index]
	if estimate.EstimateBytes != action.EstimateBytes {
		estimate.EstimateBytes = action.EstimateBytes
		estimate.RemainingBytes = action.EstimateBytes
	}
	p.creditedBytes += actual
	if actual >= estimate.RemainingBytes {
		estimate.RemainingBytes = 0
	} else {
		estimate.RemainingBytes -= actual
	}
	return estimate.RemainingBytes
}

func (p *MemoryDirectorPlanner) recordLowYield(action MemoryDirectorAction, now time.Time, retired bool) {
	attempt := p.ensureAttempt(action, now)
	attempt.Retired = retired
	attempt.LowYields++
	attempt.Failures = 0
	attempt.Outcome = MemoryDirectorOutcomeLowYield
	attempt.LastAt = now
	lowYieldCooldown := p.Config.LowYieldCooldown
	if p.lowYieldCooldown != nil {
		lowYieldCooldown = p.lowYieldCooldown()
	}
	attempt.CooldownUntil = now.Add(memoryDirectorBackoff(lowYieldCooldown, p.Config.MaxCooldown, attempt.LowYields))
	if retired || attempt.LowYields >= p.Config.LowYieldMaxAttempts {
		attempt.Exhausted = true
	}
}

func (p *MemoryDirectorPlanner) recordProgress(action MemoryDirectorAction, now time.Time, outcome MemoryDirectorOutcome, remaining uint64, retired bool) {
	attempt := p.ensureAttempt(action, now)
	attempt.Retired = retired
	attempt.LowYields = 0
	attempt.Failures = 0
	attempt.Outcome = outcome
	attempt.LastAt = now
	attempt.CooldownUntil = now.Add(p.Config.SuccessCooldown)
	attempt.Exhausted = retired || remaining == 0
	if outcome == MemoryDirectorOutcomeProgress {
		// A progress-only ordinary action has no byte estimate to exhaust, and the executor's
		// release-interval gate already supplies its throttle. Keep the attempt re-offerable
		// on the next fresh drop evidence instead of permanently exhausting it for this epoch.
		attempt.CooldownUntil = now
		attempt.Exhausted = false
	}
	attempt.ActionEstimateBytes = action.EstimateBytes
	attempt.ActionTargetBytes = action.TargetBytes
}

// recordUnmeasured applies an executed ordinary-layered receipt whose shared executor summary
// says measured=false. It records the observation time/outcome for audit but deliberately does
// not increment LowYields or Failures, does not set Exhausted, and does not shorten/extend an
// existing cooldown: a failed footprint read is not evidence of a low-yield pass.
func (p *MemoryDirectorPlanner) recordUnmeasured(action MemoryDirectorAction, now time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Outcome = MemoryDirectorOutcomeUnmeasured
	attempt.LastAt = now
	attempt.ActionEstimateBytes = action.EstimateBytes
	attempt.ActionTargetBytes = action.TargetBytes
}

// recordNoLayer applies an executed ordinary-layered receipt whose executor actually ran no
// layer. It records the terminal no-layer fact/time for audit but deliberately leaves every
// LowYields/Failures/CooldownUntil/Exhausted value untouched: a natural footprint change while
// all admission checks rejected execution is not reclaim progress and must neither clear an
// old backoff nor spend a new low-yield attempt.
func (p *MemoryDirectorPlanner) recordNoLayer(action MemoryDirectorAction, now time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Outcome = MemoryDirectorOutcomeNoLayer
	attempt.LastAt = now
	attempt.ActionEstimateBytes = action.EstimateBytes
	attempt.ActionTargetBytes = action.TargetBytes
}

// reopenAfterPositiveReleaseLocked handles the one declaration-sensitive continuation the
// old key accidentally encoded by including Estimate/Target: after an executed positive
// release, the holder may immediately offer the next quantum (a different declaration) in the
// same stable condition. Clearing the positive-progress attempt's cooldown/exhausted latch lets
// that continuation proceed with the same stable key; the next receipt sets the new state.
// It deliberately does nothing after low-yield/failure/timeout outcomes, so volatile estimate
// drift cannot erase their cumulative attempts/cooldown.
func (p *MemoryDirectorPlanner) reopenAfterPositiveReleaseLocked(key string, candidate MemoryDirectorCandidate) {
	p.reopenAfterPositiveRelease(key, candidate, true)
}

// reopenAfterPositiveReleaseKeepingCooldownLocked is the Armed DNS variant: the declaration
// change may clear Exhausted (otherwise one half-step would permanently exhaust the candidate
// for the whole Armed level epoch), but the existing SuccessCooldown still bounds it to one
// action per cooldown. Critical DNS keeps the full reopenAfterPositiveReleaseLocked above.
func (p *MemoryDirectorPlanner) reopenAfterPositiveReleaseKeepingCooldownLocked(key string, candidate MemoryDirectorCandidate) {
	p.reopenAfterPositiveRelease(key, candidate, false)
}

func (p *MemoryDirectorPlanner) reopenAfterPositiveRelease(key string, candidate MemoryDirectorCandidate, clearCooldown bool) {
	for i := range p.attempts {
		attempt := &p.attempts[i]
		if attempt.Key != key {
			continue
		}
		if attempt.Outcome != MemoryDirectorOutcomeSuccess && attempt.Outcome != MemoryDirectorOutcomePartial {
			return
		}
		if attempt.ActionEstimateBytes == candidate.EstimateBytes && attempt.ActionTargetBytes == candidate.TargetBytes {
			return
		}
		attempt.LowYields = 0
		attempt.Failures = 0
		attempt.Outcome = MemoryDirectorOutcomeNone
		attempt.LastAt = time.Time{}
		if clearCooldown {
			attempt.CooldownUntil = time.Time{}
		}
		attempt.Exhausted = false
		return
	}
}

func (p *MemoryDirectorPlanner) recordFailure(action MemoryDirectorAction, now time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Failures++
	attempt.Outcome = MemoryDirectorOutcomeNotExecuted
	attempt.LastAt = now
	attempt.CooldownUntil = now.Add(memoryDirectorBackoff(p.Config.FailureCooldown, p.Config.MaxCooldown, attempt.Failures))
}

func (p *MemoryDirectorPlanner) recordTimeout(action MemoryDirectorAction, now time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Failures++
	attempt.Outcome = MemoryDirectorOutcomeTimedOut
	attempt.LastAt = now
	attempt.CooldownUntil = now.Add(memoryDirectorBackoff(p.Config.FailureCooldown, p.Config.MaxCooldown, attempt.Failures))
}

func (p *MemoryDirectorPlanner) recordCancelled(action MemoryDirectorAction, now time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Failures++
	attempt.Outcome = MemoryDirectorOutcomeCancelled
	attempt.LastAt = now
	attempt.CooldownUntil = now.Add(memoryDirectorBackoff(p.Config.FailureCooldown, p.Config.MaxCooldown, attempt.Failures))
}

func (p *MemoryDirectorPlanner) recordReleasePending(action MemoryDirectorAction, now time.Time, until time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Outcome = MemoryDirectorOutcomeReleaseWait
	attempt.LastAt = now
	attempt.CooldownUntil = until
}

func (p *MemoryDirectorPlanner) recordPagesPending(action MemoryDirectorAction, now time.Time, until time.Time) {
	attempt := p.ensureAttempt(action, now)
	attempt.Outcome = MemoryDirectorOutcomePagesPending
	attempt.LastAt = now
	attempt.CooldownUntil = until
	attempt.Exhausted = true
}

// memoryDirectorCarrierSharedGroup is the SharedGroup value of a flow produced by one shared
// carrier generation. The identity is the owner instance (stable for one carrier object, e.g.
// one LazyOutbound) plus its build/generation counter: a rebuild advances the generation and
// an old generation never becomes current again. The planner only uses the canonical encoding
// to relate blocks and candidate groups; the semantic truth is the owner's CarrierReference.
func memoryDirectorCarrierSharedGroup(ownerID, generation uint64) string {
	return fmt.Sprintf("carrier-%d-%d", ownerID, generation)
}

// memoryDirectorParseCarrierSharedGroup accepts only the canonical carrier-owner-generation
// form (the same text memoryDirectorCarrierSharedGroup produces). Other shared-group strings
// (DNS/TUN exclusion groups, opaque test groups) report ok=false.
func memoryDirectorParseCarrierSharedGroup(group string) (ownerID, generation uint64, ok bool) {
	var owner, carrierGeneration uint64
	if count, err := fmt.Sscanf(group, "carrier-%d-%d", &owner, &carrierGeneration); err != nil || count != 2 {
		return 0, 0, false
	}
	if memoryDirectorCarrierSharedGroup(owner, carrierGeneration) != group {
		return 0, 0, false
	}
	return owner, carrierGeneration, true
}

// memoryDirectorCarrierBlockProtection bounds how long a carrier-generation block protects
// an absent group when no positive owner exit evidence (terminal/superseded state) is
// available. It is two action/return timeouts: the action timeout plus one full settlement
// window. This is the "equivalent bounded protection" for a churn of different carrier
// owners whose terminal state cannot be observed: after this window, with complete
// snapshots, no live sibling and no unresolved return, the uncertain generation no longer
// holds an unbounded history. Live siblings and pending returns still keep the block
// regardless of age.
const memoryDirectorCarrierBlockProtection = 2 * memoryDirectorFlowReturnTimeout

func (p *MemoryDirectorPlanner) blockSharedGroup(action MemoryDirectorAction, now time.Time) {
	if action.SharedGroup == "" {
		return
	}
	for _, block := range p.blocks {
		if block.Group == action.SharedGroup && block.Generation == action.Generation && block.LevelEpoch == p.levelEpoch {
			return
		}
	}
	block := memoryDirectorGroupBlock{Group: action.SharedGroup, Generation: action.Generation, LevelEpoch: p.levelEpoch, BlockedAt: now}
	if action.Kind == MemoryDirectorKindRetireFlow {
		if ownerID, generation, ok := memoryDirectorParseCarrierSharedGroup(action.SharedGroup); ok {
			block.CarrierOwner = ownerID
			block.CarrierGeneration = generation
		}
	}
	p.blocks = append(p.blocks, block)
}

func (p *MemoryDirectorPlanner) groupIsBlocked(candidate MemoryDirectorCandidate) bool {
	if candidate.SharedGroup == "" {
		return false
	}
	for _, block := range p.blocks {
		if block.Group == candidate.SharedGroup && block.Generation == candidate.Generation && block.LevelEpoch == p.levelEpoch {
			return true
		}
	}
	return false
}

func (p *MemoryDirectorPlanner) pruneGeneration(generation uint64) {
	attempts := p.attempts[:0]
	for _, attempt := range p.attempts {
		if attempt.Generation == generation {
			attempts = append(attempts, attempt)
		}
	}
	p.attempts = attempts
	estimates := p.estimates[:0]
	for _, estimate := range p.estimates {
		if estimate.Generation == generation {
			estimates = append(estimates, estimate)
		}
	}
	p.estimates = estimates
	blocks := p.blocks[:0]
	for _, block := range p.blocks {
		if block.Generation == generation {
			blocks = append(blocks, block)
		}
	}
	p.blocks = blocks
}

func (p *MemoryDirectorPlanner) pruneLevelEpoch(levelEpoch uint64) {
	attempts := p.attempts[:0]
	for _, attempt := range p.attempts {
		if attempt.LevelEpoch == levelEpoch {
			attempts = append(attempts, attempt)
		}
	}
	p.attempts = attempts
	blocks := p.blocks[:0]
	for _, block := range p.blocks {
		if block.LevelEpoch == levelEpoch {
			blocks = append(blocks, block)
		}
	}
	p.blocks = blocks
}

func (p *MemoryDirectorPlanner) pruneBudgetEpoch(budgetEpoch uint64) {
	attempts := p.attempts[:0]
	for _, attempt := range p.attempts {
		if attempt.BudgetEpoch == budgetEpoch {
			attempts = append(attempts, attempt)
		}
	}
	p.attempts = attempts
}

func (p *MemoryDirectorPlanner) prunePolicyVersion(policyVersion uint64) {
	attempts := p.attempts[:0]
	for _, attempt := range p.attempts {
		if attempt.PolicyVersion == policyVersion {
			attempts = append(attempts, attempt)
		}
	}
	p.attempts = attempts
}
