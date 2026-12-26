package oomkiller

// JJB-MEM-DIAG-04 / A1 / gate-lane: additive, read-only memory diagnostics.
//
// # What this is
//
// A bounded event feed built at the REAL decision points (candidate gate, GC admission gates,
// forced GC entry, layered reclaim executor, director decision/receipt/retest). It is an
// observer only: it owns no policy, starts no goroutine, adds no timer/poll, never calls an owner
// or a quota-consuming gate a second time, and changes none of the existing policy fields. The
// legacy reclaimActionRecord / MemoryDirectorDecision shapes and semantics stay exactly as they
// were; this feed is optional and is OFF unless a MemoryDiagnosticObserver is installed.
//
// # Wiring contract (for the report integrator)
//
//   - Service.EnableMemoryDiagnostics(sink) installs the observer for this Service and any timer
//     started afterwards. sink may be nil to only keep the bounded in-process snapshot.
//     Service.MemoryDiagnostics() returns the installed observer.
//   - The observer records a frozen copy under a small leaf mutex while the producer holds its
//     scheduler lock. The sink is called only by flushMemoryDiagnostics AFTER the scheduler lock
//     is released (poll after t.access.Unlock, reclaim executor after releaseAccess.Unlock).
//   - MemoryDiagnosticSink.RecordMemoryDiagnostic MUST be non-blocking: append to the caller's
//     own bounded queue; never call back into oomkiller, never block on I/O. The callback runs on
//     the timer poll goroutine / reclaim executor goroutine before its lifecycle barrier is done.
//   - Snapshot returns copies of the last 64 stored events (oldest first). No owner is called.
//     Consecutive semantically identical no-candidate / all-rejected Offer events are folded
//     into one stored Offer with additive MemoryDiagnosticAggregate metadata (raw sequence and
//     time span, exact count, min/max footprint). A key event or any changed Offer seals the
//     previous aggregate before itself; non-Offer events are never merged. See
//     memory_diagnostics_aggregation.go for the exact key and the explicit Finalize boundary.
//
// Nothing in this file is a new scheduling decision or a second read of a one-shot gate.

import (
	"runtime/metrics"
	"sync"
	"time"
)

const (
	// memoryDiagnosticRingSize bounds the snapshot kept per observer (same order of magnitude as
	// the existing reclaim ring; the report integrator can copy only the new tail).
	memoryDiagnosticRingSize = 64
	// memoryDiagnosticPendingSize bounds sealed events waiting for post-unlock sink delivery
	// (an aggregate counts as one record). A sink that stops draining loses records (their raw
	// observation counts and record count are in DroppedPending/DroppedPendingRecords) rather
	// than growing memory.
	memoryDiagnosticPendingSize = 128
)

// MemoryDiagnosticEventKind names where an event was produced. It is the machine key.
type MemoryDiagnosticEventKind string

const (
	MemoryDiagnosticEventOffer   MemoryDiagnosticEventKind = "offer"
	MemoryDiagnosticEventGCGate  MemoryDiagnosticEventKind = "gc-gate"
	MemoryDiagnosticEventGCRun   MemoryDiagnosticEventKind = "gc-run"
	MemoryDiagnosticEventReclaim MemoryDiagnosticEventKind = "reclaim"
	MemoryDiagnosticEventRebound MemoryDiagnosticEventKind = "rebound"
)

// MemoryDiagnosticSink receives frozen diagnostic events. See the file header for the contract:
// it is invoked outside every scheduler lock, on the producer goroutine, and MUST be non-blocking.
type MemoryDiagnosticSink interface {
	RecordMemoryDiagnostic(event MemoryDiagnosticEvent)
}

// MemoryDiagnosticLossSink is an optional extension of MemoryDiagnosticSink. It lets the observer
// report its bounded observer-side loss ledger OUT OF BAND: recording the loss never consumes an
// event or pending slot, so a full pending queue cannot also swallow the account of what it
// dropped. Return true only when the report was accepted for durable accounting; false leaves it
// pending in the observer for retry on a later flush or Finalize.
type MemoryDiagnosticLossSink interface {
	RecordMemoryDiagnosticLoss(loss MemoryDiagnosticLossReport) bool
}

const (
	// MemoryDiagnosticLossPendingFull is the entry for sealed records dropped because the bounded
	// pending delivery queue was full (including a trailing aggregate sealed by Finalize).
	MemoryDiagnosticLossPendingFull = "pending-full"
	// MemoryDiagnosticLossSinkReplaced is the entry for pending records discarded when SetSink
	// installed a different sink.
	MemoryDiagnosticLossSinkReplaced = "sink-replaced"
)

// MemoryDiagnosticLossReport is one observer-side loss entry's incremental range since the last
// acknowledged report. Records counts sealed records lost; Observations counts the raw
// observations those records represented (an aggregate contributes Count). Time and sequence
// values are inclusive bounds over records actually lost, never over surviving neighbours.
type MemoryDiagnosticLossReport struct {
	Entry                    string            `json:"entry"`
	Records                  uint64            `json:"records"`
	Observations             uint64            `json:"observations"`
	FirstAt                  time.Time         `json:"firstAt,omitempty"`
	LastAt                   time.Time         `json:"lastAt,omitempty"`
	FirstEventSequence       uint64            `json:"firstEventSeq,omitempty"`
	LastEventSequence        uint64            `json:"lastEventSeq,omitempty"`
	FirstObservationSequence uint64            `json:"firstObservationSeq,omitempty"`
	LastObservationSequence  uint64            `json:"lastObservationSeq,omitempty"`
	Classes                  map[string]uint64 `json:"classes,omitempty"`
}

// MemoryDiagnosticFunc adapts a function to MemoryDiagnosticSink.
type MemoryDiagnosticFunc func(event MemoryDiagnosticEvent)

func (f MemoryDiagnosticFunc) RecordMemoryDiagnostic(event MemoryDiagnosticEvent) { f(event) }

// MemoryDiagnosticEvent is the envelope placed in the bounded ring. Exactly one payload is set.
type MemoryDiagnosticEvent struct {
	Kind                     MemoryDiagnosticEventKind `json:"kind"`
	EventSequence            uint64                    `json:"eventSeq"`
	At                       time.Time                 `json:"at"`
	InstanceID               uint64                    `json:"instanceId,omitempty"`
	LifecycleGeneration      uint64                    `json:"lifecycleGeneration,omitempty"`
	Generation               uint64                    `json:"generation,omitempty"`
	GenerationKnown          bool                      `json:"generationKnown,omitempty"`
	ObservationSequence      uint64                    `json:"observationSeq,omitempty"`
	ObservationSequenceKnown bool                      `json:"observationSeqKnown,omitempty"`
	ActionID                 string                    `json:"actionId,omitempty"`
	Offer                    *MemoryDiagnosticOffer    `json:"offer,omitempty"`
	GCGate                   *MemoryDiagnosticGCGate   `json:"gcGate,omitempty"`
	GCRun                    *MemoryDiagnosticGCRun    `json:"gcRun,omitempty"`
	Reclaim                  *MemoryDiagnosticReclaim  `json:"reclaim,omitempty"`
	Rebound                  *MemoryDiagnosticRebound  `json:"rebound,omitempty"`
	// Aggregation is additive and present only on a repeated unchanged Offer (Count >= 2).
	// It spans this event's first raw Offer through the raw sequence/time/count/min/max in
	// MemoryDiagnosticAggregate. All other event kinds are never merged.
	Aggregation *MemoryDiagnosticAggregate `json:"aggregation,omitempty"`
}

// MemoryDiagnosticCondition is one predicate of a real decision, recorded in evaluation order.
// Evaluated=false means the decision short-circuited before reaching this predicate (its value
// is UNKNOWN and must not be read as false). Blocked=true means this predicate hit and stopped
// the gate. Detail is human-readable context with the actual frozen numbers.
type MemoryDiagnosticCondition struct {
	Name      string `json:"name"`
	Evaluated bool   `json:"evaluated"`
	Blocked   bool   `json:"blocked,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// MemoryDiagnosticGateContext freezes the policy-side context around the actual gate call.
type MemoryDiagnosticGateContext struct {
	PolicyMode                string    `json:"policyMode"`
	State                     string    `json:"state"`
	Triggered                 bool      `json:"triggered"`
	LastRelease               time.Time `json:"lastRelease"`
	ReleaseElapsed            int64     `json:"releaseElapsedNs"`
	ReleaseInterval           int64     `json:"releaseIntervalNs"`
	IdleCooldownUntil         time.Time `json:"idleCooldownUntil"`
	IdleCooldownRemaining     int64     `json:"idleCooldownRemainingNs"`
	CrisisCompleted           bool      `json:"crisisCompleted"`
	CrisisBaselineValid       bool      `json:"crisisBaselineValid"`
	CrisisRebound             bool      `json:"crisisRebound"`
	CrisisBaselineBytes       uint64    `json:"crisisBaselineBytes,omitempty"`
	CrisisLastBytes           uint64    `json:"crisisLastBytes,omitempty"`
	CrisisCompletedSequence   uint64    `json:"crisisCompletedSeq,omitempty"`
	CrisisCooldownUntil       time.Time `json:"crisisCooldownUntil"`
	SameCrisisCooldown        bool      `json:"sameCrisisCooldown"`
	PendingReclaim            bool      `json:"pendingReclaim"`
	InFlightReclaim           string    `json:"inFlightReclaim"`
	CrisisInFlight            bool      `json:"crisisInFlight"`
	PressureInFlight          bool      `json:"pressureInFlight"`
	IdleInFlight              bool      `json:"idleInFlight"`
	PostCloseInFlight         bool      `json:"postCloseInFlight"`
	PostCloseRequested        bool      `json:"postCloseRequested"`
	PostCloseResume           bool      `json:"postCloseResume"`
	PostCloseLateObservations int       `json:"postCloseLateObservations"`
	OwnerReceiptContinuation  bool      `json:"ownerReceiptContinuation"`
}

// MemoryDiagnosticGateAttempt is one real evaluation of the candidate-offer gate. The existing
// code may call the gate twice per poll (ordinary, then the matchable-owner-receipt exception);
// each call is recorded with its own allowReceiptContinuation input and its own result.
type MemoryDiagnosticGateAttempt struct {
	AllowReceiptContinuation bool                        `json:"allowReceiptContinuation"`
	Allowed                  bool                        `json:"allowed"`
	BlockedBy                string                      `json:"blockedBy,omitempty"`
	Conditions               []MemoryDiagnosticCondition `json:"conditions"`
	CooldownExceptionChecked bool                        `json:"cooldownExceptionChecked"`
	SameCrisisCooldown       bool                        `json:"sameCrisisCooldown"`
	CrisisRebound            bool                        `json:"crisisRebound"`
	ReceiptContinuation      bool                        `json:"receiptContinuation"`
}

// MemoryDiagnosticRejected is one candidate the pure planner actually rejected.
type MemoryDiagnosticRejected struct {
	CandidateID   string    `json:"candidateId"`
	Kind          string    `json:"kind"`
	Owner         string    `json:"owner,omitempty"`
	Generation    uint64    `json:"generation,omitempty"`
	EstimateBytes uint64    `json:"estimateBytes,omitempty"`
	TargetBytes   uint64    `json:"targetBytes,omitempty"`
	Available     bool      `json:"available"`
	Reason        string    `json:"reason"`
	CooldownUntil time.Time `json:"cooldownUntil"`
}

// MemoryDiagnosticRetest links a receipt to the exact observation sequence that re-measured it.
type MemoryDiagnosticRetest struct {
	ActionID             string    `json:"actionId"`
	ObservationSequence  uint64    `json:"observationSeq"`
	ObservedAt           time.Time `json:"observedAt"`
	FootprintBytes       uint64    `json:"footprintBytes"`
	BeforeFootprintBytes uint64    `json:"beforeFootprintBytes"`
	DeltaBytes           int64     `json:"deltaBytes"`
	Known                bool      `json:"known"`
}

// MemoryDiagnosticLateReceipt preserves a receipt that arrived at/after the pending deadline.
// It never credits and never became a retest.
type MemoryDiagnosticLateReceipt struct {
	ActionID            string    `json:"actionId"`
	CandidateID         string    `json:"candidateId,omitempty"`
	Generation          uint64    `json:"generation,omitempty"`
	Executed            bool      `json:"executed"`
	RequestedBytes      uint64    `json:"requestedBytes,omitempty"`
	ActualReleasedBytes uint64    `json:"actualReleasedBytes,omitempty"`
	WaitKind            string    `json:"waitKind,omitempty"`
	ReceivedAt          time.Time `json:"receivedAt"`
}

// MemoryDiagnosticSupply is one candidate provider's inventory result for a gate-open offering
// step. It answers the question the legacy "no candidate offered" Decision reason cannot:
// was the provider not wired at all, was its owner unavailable, was the ledger empty, did an
// observation fail validation, was the generation stale, or was there no idle capacity?
// Offered is the number of candidates this provider built (one DNS candidate at most, every
// qualifying flow, one TUN candidate at most).
type MemoryDiagnosticSupply struct {
	Provider      string `json:"provider"`
	Wired         bool   `json:"wired"`
	Reason        string `json:"reason"`
	Offered       int    `json:"offered,omitempty"`
	Observed      int    `json:"observed,omitempty"`
	EstimateBytes uint64 `json:"estimateBytes,omitempty"`
	TargetBytes   uint64 `json:"targetBytes,omitempty"`
}

// MemoryDiagnosticOffer is the frozen record of one real candidate-offering step: the outer
// preconditions, every gate evaluation attempt, how many candidates were built, and the planner
// decision that actually resulted (including rejections/receipt/retest/late receipts).
type MemoryDiagnosticOffer struct {
	At                     time.Time                     `json:"at"`
	ObservationSequence    uint64                        `json:"observationSeq"`
	Generation             uint64                        `json:"generation"`
	InstanceID             uint64                        `json:"instanceId,omitempty"`
	LifecycleGeneration    uint64                        `json:"lifecycleGeneration,omitempty"`
	Known                  bool                          `json:"known"`
	FootprintBytes         uint64                        `json:"footprintBytes"`
	Connections            int                           `json:"connections"`
	PolicyMode             string                        `json:"policyMode"`
	State                  string                        `json:"state"`
	Triggered              bool                          `json:"triggered"`
	Preconditions          []MemoryDiagnosticCondition   `json:"preconditions"`
	ReachedGate            bool                          `json:"reachedGate"`
	GateContext            *MemoryDiagnosticGateContext  `json:"gateContext,omitempty"`
	GateAttempts           []MemoryDiagnosticGateAttempt `json:"gateAttempts,omitempty"`
	CandidatesBuilt        int                           `json:"candidatesBuilt"`
	Supplies               []MemoryDiagnosticSupply      `json:"supplies,omitempty"`
	Offered                bool                          `json:"offered"`
	DecisionKind           string                        `json:"decisionKind"`
	DecisionReason         string                        `json:"decisionReason"`
	DecisionSequence       uint64                        `json:"decisionSeq"`
	ActionID               string                        `json:"actionId,omitempty"`
	DedupKey               string                        `json:"dedupKey,omitempty"`
	Outcome                string                        `json:"outcome,omitempty"`
	ReceiptApplied         bool                          `json:"receiptApplied"`
	CreditedBytes          uint64                        `json:"creditedBytes"`
	RemainingEstimateBytes uint64                        `json:"remainingEstimateBytes,omitempty"`
	PendingActionID        string                        `json:"pendingActionId,omitempty"`
	WaitUntil              time.Time                     `json:"waitUntil"`
	DeadlineSignal         string                        `json:"deadlineSignal,omitempty"`
	IgnoredReceipts        int                           `json:"ignoredReceipts,omitempty"`
	IgnoredReason          string                        `json:"ignoredReason,omitempty"`
	Rejected               []MemoryDiagnosticRejected    `json:"rejected,omitempty"`
	Retest                 *MemoryDiagnosticRetest       `json:"retest,omitempty"`
	LateReceipts           []MemoryDiagnosticLateReceipt `json:"lateReceipts,omitempty"`
}

// MemoryDiagnosticPressureGate is the frozen pressure-GC quota/no-yield ledger.
type MemoryDiagnosticPressureGate struct {
	NoYield              uint8  `json:"noYield"`
	NoYieldLimit         uint8  `json:"noYieldLimit"`
	Level                string `json:"level"`
	WatermarkBytes       uint64 `json:"watermarkBytes,omitempty"`
	MissingRetryUsed     uint8  `json:"missingRetryUsed"`
	MissingRetryLimit    uint8  `json:"missingRetryLimit"`
	MissingRetryPending  bool   `json:"missingRetryPending"`
	RuntimeConsumedBytes uint64 `json:"runtimeConsumedBytes,omitempty"`
	Limited              bool   `json:"limited"`
}

// MemoryDiagnosticGCGate is one real evaluation of an actual GC admission gate
// (shouldFreeOSMemory or shouldForcePressureGC). The values are those the gate itself read at
// this call; it is never evaluated again to build this record.
type MemoryDiagnosticGCGate struct {
	At                        time.Time                     `json:"at"`
	Trigger                   string                        `json:"trigger,omitempty"`
	Gate                      string                        `json:"gate"`
	ShouldRun                 bool                          `json:"shouldRun"`
	Reason                    string                        `json:"reason"`
	Conditions                []MemoryDiagnosticCondition   `json:"conditions,omitempty"`
	SampleKnown               bool                          `json:"sampleKnown"`
	SampleUsageBytes          uint64                        `json:"sampleUsageBytes,omitempty"`
	AtArmed                   bool                          `json:"atArmed"`
	ArmedCheckEvaluated       bool                          `json:"armedCheckEvaluated"`
	ReclaimableEvaluated      bool                          `json:"reclaimableEvaluated"`
	ReclaimableKnown          bool                          `json:"reclaimableKnown"`
	ReclaimableBytes          uint64                        `json:"reclaimableBytes,omitempty"`
	BenefitFloorBytes         uint64                        `json:"benefitFloorBytes,omitempty"`
	Limited                   bool                          `json:"limited,omitempty"`
	ConsumedBytes             uint64                        `json:"consumedBytes,omitempty"`
	MissingRetryPendingBefore bool                          `json:"missingRetryPendingBefore,omitempty"`
	MissingRetryUsedThisCall  bool                          `json:"missingRetryUsedThisCall,omitempty"`
	MissingRetryLimit         uint8                         `json:"missingRetryLimit,omitempty"`
	NoYieldBefore             uint8                         `json:"noYieldBefore,omitempty"`
	NoYieldLimit              uint8                         `json:"noYieldLimit,omitempty"`
	PressureGateBefore        *MemoryDiagnosticPressureGate `json:"pressureGateBefore,omitempty"`
	PressureGateAfter         *MemoryDiagnosticPressureGate `json:"pressureGateAfter,omitempty"`
}

// MemoryDiagnosticRuntimeSample is one legal runtime/metrics.Read taken around a GC entry. All
// fields are meaningful only when Known is true; a failed type check is NOT reported as zeros
// being real readings (Known=false, callers must not subtract them).
type MemoryDiagnosticRuntimeSample struct {
	Known           bool   `json:"known"`
	AutomaticCycles uint64 `json:"automaticGCCycles,omitempty"`
	ForcedCycles    uint64 `json:"forcedGCCycles,omitempty"`
	TotalCycles     uint64 `json:"totalGCCycles,omitempty"`
	HeapAllocsBytes uint64 `json:"heapAllocsBytes,omitempty"`
	HeapFreesBytes  uint64 `json:"heapFreesBytes,omitempty"`
	HeapLiveBytes   uint64 `json:"heapLiveBytes,omitempty"`
	HeapObjects     uint64 `json:"heapObjects,omitempty"`
}

// MemoryDiagnosticGCRun is emitted around a real forced GC entry. Trigger names the executor
// branch; Mode is "forced". RuntimeBefore/After are one metrics.Read each at the actual entry.
type MemoryDiagnosticGCRun struct {
	At                 time.Time                      `json:"at"`
	Trigger            string                         `json:"trigger"`
	Mode               string                         `json:"mode"`
	Executed           bool                           `json:"executed"`
	RuntimeBefore      *MemoryDiagnosticRuntimeSample `json:"runtimeBefore,omitempty"`
	RuntimeAfter       *MemoryDiagnosticRuntimeSample `json:"runtimeAfter,omitempty"`
	AutomaticDelta     uint64                         `json:"automaticGCCyclesDelta,omitempty"`
	ForcedDelta        uint64                         `json:"forcedGCCyclesDelta,omitempty"`
	TotalDelta         uint64                         `json:"totalGCCyclesDelta,omitempty"`
	PressureGateBefore *MemoryDiagnosticPressureGate  `json:"pressureGateBefore,omitempty"`
	PressureGateAfter  *MemoryDiagnosticPressureGate  `json:"pressureGateAfter,omitempty"`
}

// MemoryDiagnosticReclaimStep is one layer actually reached by a reclaim pass. Executed=false
// means the layer was considered/skipped for Reason (e.g. no capability, gate denied, stopped).
type MemoryDiagnosticReclaimStep struct {
	Name                string `json:"name"`
	Executed            bool   `json:"executed"`
	Outcome             string `json:"outcome,omitempty"`
	Reason              string `json:"reason,omitempty"`
	BeforeBytes         uint64 `json:"beforeBytes,omitempty"`
	AfterBytes          uint64 `json:"afterBytes,omitempty"`
	Measured            bool   `json:"measured,omitempty"`
	CacheEntriesRemoved int    `json:"cacheEntriesRemoved,omitempty"`
	CacheEntriesKnown   bool   `json:"cacheEntriesKnown,omitempty"`
}

// MemoryDiagnosticReclaim is the additive, per-layer record for one real reclaim action (or a
// real refused/skipped attempt that legacy records do not store at all). Stage and the legacy
// byte fields mirror the old record; Steps is what the old "last stage only" record could not say.
type MemoryDiagnosticReclaim struct {
	At                  time.Time                     `json:"at"`
	Kind                string                        `json:"kind"`
	Variant             string                        `json:"variant,omitempty"`
	Stage               string                        `json:"stage"`
	BeforeBytes         uint64                        `json:"beforeBytes"`
	AfterBytes          uint64                        `json:"afterBytes"`
	GainBytes           uint64                        `json:"gainBytes"`
	Measured            bool                          `json:"measured"`
	LowYield            bool                          `json:"lowYield"`
	BelowBenefitFloor   bool                          `json:"belowBenefitFloor,omitempty"`
	CooldownUntil       time.Time                     `json:"cooldownUntil"`
	CacheEntriesRemoved int                           `json:"cacheEntriesRemoved"`
	CacheEntriesKnown   bool                          `json:"cacheEntriesKnown"`
	Mode                string                        `json:"mode"`
	OperationID         string                        `json:"operationId,omitempty"`
	ActionID            string                        `json:"actionId,omitempty"`
	Source              string                        `json:"source,omitempty"`
	GCTrigger           string                        `json:"gcTrigger,omitempty"`
	GCMode              string                        `json:"gcMode,omitempty"`
	Outcome             string                        `json:"outcome,omitempty"`
	StopReason          string                        `json:"stopReason,omitempty"`
	Steps               []MemoryDiagnosticReclaimStep `json:"steps,omitempty"`
	GCGate              *MemoryDiagnosticGCGate       `json:"gcGate,omitempty"`
	GCRun               *MemoryDiagnosticGCRun        `json:"gcRun,omitempty"`
}

// MemoryDiagnosticRebound is one observed post-action rise (or the closing summary of a watch).
// Base is a real prior observation (the receipt-retest sample or the crisis baseline), never a
// Load() of a newer sequence. Sequence ordering is the fence: Late/old polls cannot be a rise.
type MemoryDiagnosticRebound struct {
	Source string `json:"source"`
	Event  string `json:"event"`
	// BaseSource says what the baseline came from: a real poll sequence for director-retest,
	// or the executor's own afterBytes at action completion for generic action tracking.
	BaseSource              string    `json:"baseSource,omitempty"`
	ActionID                string    `json:"actionId,omitempty"`
	ObservationSequence     uint64    `json:"observationSeq"`
	Generation              uint64    `json:"generation,omitempty"`
	SampleAt                time.Time `json:"sampleAt"`
	BaseObservationSequence uint64    `json:"baseObservationSeq"`
	BaseFootprintBytes      uint64    `json:"baseFootprintBytes"`
	FootprintBytes          uint64    `json:"footprintBytes"`
	DeltaBytes              int64     `json:"deltaBytes"`
	CompletedSequence       uint64    `json:"completedSeq,omitempty"`
	SinceCompletion         int64     `json:"sinceCompletionNs,omitempty"`
	FirstReboundSequence    uint64    `json:"firstReboundSeq,omitempty"`
	FirstReboundFootprint   uint64    `json:"firstReboundFootprintBytes,omitempty"`
	MaxFootprintBytes       uint64    `json:"maxFootprintBytes,omitempty"`
	SamplesAfterBase        uint64    `json:"samplesAfterBase,omitempty"`
	Closed                  bool      `json:"closed,omitempty"`
	CloseReason             string    `json:"closeReason,omitempty"`
}

// MemoryDiagnosticSnapshot is the consistent point-in-time copy of the bounded feed.
// Events/EventSequence count raw producer observations (an aggregate contributes Count);
// Recent contains the stored records (a currently open aggregate is already visible there).
// DroppedPending counts raw observations lost to pending overflow (DroppedPendingRecords counts
// the aggregated records); RingEvicted/RingEvictedRawEvents count snapshot-ring evictions.
type MemoryDiagnosticSnapshot struct {
	Enabled               bool                    `json:"enabled"`
	Events                uint64                  `json:"events"`
	RingCapacity          int                     `json:"ringCapacity"`
	DroppedPending        uint64                  `json:"droppedPending,omitempty"`
	DroppedPendingRecords uint64                  `json:"droppedPendingRecords,omitempty"`
	RingEvicted           uint64                  `json:"ringEvicted,omitempty"`
	RingEvictedRawEvents  uint64                  `json:"ringEvictedRawEvents,omitempty"`
	EventSequence         uint64                  `json:"eventSeq"`
	Recent                []MemoryDiagnosticEvent `json:"recent"`
	// Loss is the cumulative observer-side loss ledger by entry: records, raw observations, time
	// and sequence ranges, and key event classes. It is populated from the same bounded fields
	// the out-of-band loss reports use and never depends on sink delivery.
	Loss []MemoryDiagnosticLossReport `json:"loss,omitempty"`
}

// MemoryDiagnosticObserver is the optional bounded feed. The zero value is not enabled; use
// Service.EnableMemoryDiagnostics or newMemoryDiagnosticObserver. It is safe for concurrent use.
type MemoryDiagnosticObserver struct {
	access sync.Mutex
	sink   MemoryDiagnosticSink

	ring     [memoryDiagnosticRingSize]MemoryDiagnosticEvent
	ringNext int
	ringLen  int
	events   uint64
	eventSeq uint64

	pending               []MemoryDiagnosticEvent
	droppedPending        uint64 // raw observations lost when a queued event was evicted
	droppedPendingRecords uint64 // aggregated events lost when a queued event was evicted

	// openMemoryDiagnosticAggregate is the trailing run of semantically identical Offer
	// events. It already occupies openAggregateIndex in the ring (so Snapshot sees the live
	// count/min/max) but is queued to pending only once sealed by a change or key event.
	openMemoryDiagnosticAggregate bool
	openAggregateIndex            int

	ringEvicted          uint64
	ringEvictedRawEvents uint64

	// Observer-side loss ledger. lossTotal is cumulative and only read by Snapshot; lossUnreported
	// holds entries not yet acknowledged by a MemoryDiagnosticLossSink; lossInFlight is the
	// claimed snapshot currently being delivered by one flusher. All three are fixed-size arrays
	// of plain counters/times (no slices, no maps) guarded by access, so recording a drop on the
	// hot path cannot allocate or block.
	lossTotal      [memoryDiagnosticLossEntryCount]memoryDiagnosticLossAccumulator
	lossUnreported [memoryDiagnosticLossEntryCount]memoryDiagnosticLossAccumulator
	lossInFlight   [memoryDiagnosticLossEntryCount]memoryDiagnosticLossAccumulator
	lossDelivering bool
}

const (
	memoryDiagnosticLossPendingFull = iota
	memoryDiagnosticLossSinkReplaced
	memoryDiagnosticLossEntryCount
)

var memoryDiagnosticLossEntryNames = [...]string{
	MemoryDiagnosticLossPendingFull, MemoryDiagnosticLossSinkReplaced,
}

const (
	memoryDiagnosticLossClassOffer = iota
	memoryDiagnosticLossClassGCGate
	memoryDiagnosticLossClassGCRun
	memoryDiagnosticLossClassReclaim
	memoryDiagnosticLossClassRebound
	memoryDiagnosticLossClassOther
	memoryDiagnosticLossClassCount
)

var memoryDiagnosticLossClassNames = [...]string{
	"offer", "gc-gate", "gc-run", "reclaim", "rebound", "other",
}

func memoryDiagnosticLossClass(kind MemoryDiagnosticEventKind) int {
	switch kind {
	case MemoryDiagnosticEventOffer:
		return memoryDiagnosticLossClassOffer
	case MemoryDiagnosticEventGCGate:
		return memoryDiagnosticLossClassGCGate
	case MemoryDiagnosticEventGCRun:
		return memoryDiagnosticLossClassGCRun
	case MemoryDiagnosticEventReclaim:
		return memoryDiagnosticLossClassReclaim
	case MemoryDiagnosticEventRebound:
		return memoryDiagnosticLossClassRebound
	}
	return memoryDiagnosticLossClassOther
}

// memoryDiagnosticLossAccumulator is a fixed, allocation-free per-entry loss range. It is guarded
// by the observer's access mutex and never copied outside it.
type memoryDiagnosticLossAccumulator struct {
	records         uint64
	observations    uint64
	firstAt         time.Time
	lastAt          time.Time
	firstEventSeq   uint64
	lastEventSeq    uint64
	eventSeqRecords uint64
	firstObsSeq     uint64
	lastObsSeq      uint64
	obsSeqRecords   uint64
	classes         [memoryDiagnosticLossClassCount]uint64
}

func (a *memoryDiagnosticLossAccumulator) addRange(firstAt, lastAt time.Time, firstEventSeq, lastEventSeq, firstObsSeq, lastObsSeq uint64) {
	if !firstAt.IsZero() || !lastAt.IsZero() {
		if firstAt.IsZero() {
			firstAt = lastAt
		}
		if lastAt.IsZero() {
			lastAt = firstAt
		}
		if a.firstAt.IsZero() || firstAt.Before(a.firstAt) {
			a.firstAt = firstAt
		}
		if a.lastAt.IsZero() || lastAt.After(a.lastAt) {
			a.lastAt = lastAt
		}
	}
	if firstEventSeq != 0 || lastEventSeq != 0 {
		if firstEventSeq == 0 {
			firstEventSeq = lastEventSeq
		}
		if lastEventSeq == 0 {
			lastEventSeq = firstEventSeq
		}
		if a.eventSeqRecords == 0 {
			a.firstEventSeq, a.lastEventSeq = firstEventSeq, lastEventSeq
		} else {
			if firstEventSeq < a.firstEventSeq {
				a.firstEventSeq = firstEventSeq
			}
			if lastEventSeq > a.lastEventSeq {
				a.lastEventSeq = lastEventSeq
			}
		}
		a.eventSeqRecords++
	}
	if firstObsSeq != 0 || lastObsSeq != 0 {
		if firstObsSeq == 0 {
			firstObsSeq = lastObsSeq
		}
		if lastObsSeq == 0 {
			lastObsSeq = firstObsSeq
		}
		if a.obsSeqRecords == 0 {
			a.firstObsSeq, a.lastObsSeq = firstObsSeq, lastObsSeq
		} else {
			if firstObsSeq < a.firstObsSeq {
				a.firstObsSeq = firstObsSeq
			}
			if lastObsSeq > a.lastObsSeq {
				a.lastObsSeq = lastObsSeq
			}
		}
		a.obsSeqRecords++
	}
}

// account folds one dropped sealed diagnostic record into this entry, preserving its source
// event/observation sequence range, observed time range and key event class. A sealed aggregate
// contributes its whole raw-observation span (count/sequence/time from Aggregation).
func (a *memoryDiagnosticLossAccumulator) account(event MemoryDiagnosticEvent) {
	observations := memoryDiagnosticEventRawCount(event)
	firstAt, lastAt := event.At, event.At
	firstEventSeq, lastEventSeq := event.EventSequence, event.EventSequence
	firstObsSeq, lastObsSeq := event.ObservationSequence, event.ObservationSequence
	if firstObsSeq == 0 && event.Offer != nil {
		firstObsSeq, lastObsSeq = event.Offer.ObservationSequence, event.Offer.ObservationSequence
	}
	if firstObsSeq == 0 && event.Rebound != nil {
		firstObsSeq, lastObsSeq = event.Rebound.ObservationSequence, event.Rebound.ObservationSequence
	}
	if aggregate := event.Aggregation; aggregate != nil {
		if aggregate.Count > 0 {
			observations = aggregate.Count
		}
		if !aggregate.FirstAt.IsZero() {
			firstAt = aggregate.FirstAt
		}
		if !aggregate.LastAt.IsZero() {
			lastAt = aggregate.LastAt
		}
		if aggregate.FirstEventSequence != 0 || aggregate.LastEventSequence != 0 {
			firstEventSeq, lastEventSeq = aggregate.FirstEventSequence, aggregate.LastEventSequence
		}
		if aggregate.FirstObservationSequence != 0 || aggregate.LastObservationSequence != 0 {
			firstObsSeq, lastObsSeq = aggregate.FirstObservationSequence, aggregate.LastObservationSequence
		}
	}
	a.addRange(firstAt, lastAt, firstEventSeq, lastEventSeq, firstObsSeq, lastObsSeq)
	a.records++
	a.observations += observations
	a.classes[memoryDiagnosticLossClass(event.Kind)]++
}

// merge folds another accumulator into this one, used when a delivery attempt is refused and
// the in-flight range returns to the unreported ledger.
func (a *memoryDiagnosticLossAccumulator) merge(other memoryDiagnosticLossAccumulator) {
	if other.records == 0 {
		return
	}
	if !other.firstAt.IsZero() || !other.lastAt.IsZero() {
		firstAt, lastAt := other.firstAt, other.lastAt
		if firstAt.IsZero() {
			firstAt = lastAt
		}
		if lastAt.IsZero() {
			lastAt = firstAt
		}
		if a.firstAt.IsZero() || firstAt.Before(a.firstAt) {
			a.firstAt = firstAt
		}
		if a.lastAt.IsZero() || lastAt.After(a.lastAt) {
			a.lastAt = lastAt
		}
	}
	if other.eventSeqRecords != 0 {
		if a.eventSeqRecords == 0 {
			a.firstEventSeq, a.lastEventSeq = other.firstEventSeq, other.lastEventSeq
		} else {
			if other.firstEventSeq < a.firstEventSeq {
				a.firstEventSeq = other.firstEventSeq
			}
			if other.lastEventSeq > a.lastEventSeq {
				a.lastEventSeq = other.lastEventSeq
			}
		}
		a.eventSeqRecords += other.eventSeqRecords
	}
	if other.obsSeqRecords != 0 {
		if a.obsSeqRecords == 0 {
			a.firstObsSeq, a.lastObsSeq = other.firstObsSeq, other.lastObsSeq
		} else {
			if other.firstObsSeq < a.firstObsSeq {
				a.firstObsSeq = other.firstObsSeq
			}
			if other.lastObsSeq > a.lastObsSeq {
				a.lastObsSeq = other.lastObsSeq
			}
		}
		a.obsSeqRecords += other.obsSeqRecords
	}
	a.records += other.records
	a.observations += other.observations
	for index := range a.classes {
		a.classes[index] += other.classes[index]
	}
}

func (a *memoryDiagnosticLossAccumulator) report(entry string) MemoryDiagnosticLossReport {
	report := MemoryDiagnosticLossReport{
		Entry:                    entry,
		Records:                  a.records,
		Observations:             a.observations,
		FirstAt:                  a.firstAt,
		LastAt:                   a.lastAt,
		FirstEventSequence:       a.firstEventSeq,
		LastEventSequence:        a.lastEventSeq,
		FirstObservationSequence: a.firstObsSeq,
		LastObservationSequence:  a.lastObsSeq,
	}
	var classes map[string]uint64
	for index, count := range a.classes {
		if count == 0 {
			continue
		}
		if classes == nil {
			classes = make(map[string]uint64, memoryDiagnosticLossClassCount)
		}
		classes[memoryDiagnosticLossClassNames[index]] = count
	}
	if len(classes) > 0 {
		report.Classes = classes
	}
	return report
}

// accountLossLocked records one observer-side loss in the cumulative ledger (for Snapshot) and
// the unreported ledger (for the next out-of-band delivery). Caller holds access.
func (o *MemoryDiagnosticObserver) accountLossLocked(entry int, event MemoryDiagnosticEvent) {
	o.lossTotal[entry].account(event)
	o.lossUnreported[entry].account(event)
}

func newMemoryDiagnosticObserver(sink MemoryDiagnosticSink) *MemoryDiagnosticObserver {
	return &MemoryDiagnosticObserver{sink: sink}
}

// SetSink installs or replaces the optional forwarder. Pending undelivered events are dropped
// (counted) so a stopped sink cannot retain memory. A currently open aggregate is kept open in
// the ring across the change (never silently lost): it is visible in Snapshot and will be
// delivered to the new sink once sealed.
func (o *MemoryDiagnosticObserver) SetSink(sink MemoryDiagnosticSink) {
	if o == nil {
		return
	}
	o.access.Lock()
	if o.sink != sink {
		for _, event := range o.pending {
			o.droppedPending += memoryDiagnosticEventRawCount(event)
			o.accountLossLocked(memoryDiagnosticLossSinkReplaced, event)
		}
		o.droppedPendingRecords += uint64(len(o.pending))
		o.pending = nil
	}
	o.sink = sink
	o.access.Unlock()
}

// stage freezes one event into the ring and queues it for the post-unlock sink flush. It never
// calls the sink. It is safe to call while holding t.access / releaseAccess: only this leaf
// mutex is taken and no owner or I/O is touched.
//
// Consecutive semantically-equal no-candidate/rejected-candidate Offers are folded into the
// open aggregate (already in the ring, but not yet queued). Any other event or changed Offer
// seals it first, so the aggregate is always delivered before the event that ended its run.
func (o *MemoryDiagnosticObserver) stage(event MemoryDiagnosticEvent) {
	if o == nil {
		return
	}
	o.access.Lock()
	o.eventSeq++
	event.EventSequence = o.eventSeq
	o.events++
	if memoryDiagnosticOfferAggregatable(event) {
		if o.openMemoryDiagnosticAggregate {
			open := &o.ring[o.openAggregateIndex]
			if memoryDiagnosticOfferAggregateEqual(*open, event) {
				memoryDiagnosticAggregateExtend(open, event)
				o.access.Unlock()
				return
			}
			o.sealMemoryDiagnosticAggregateLocked()
		}
		o.openAggregateIndex = o.appendMemoryDiagnosticRingLocked(event)
		o.openMemoryDiagnosticAggregate = true
		o.access.Unlock()
		return
	}
	o.sealMemoryDiagnosticAggregateLocked()
	o.appendMemoryDiagnosticRingLocked(event)
	o.queueMemoryDiagnosticPendingLocked(event)
	o.access.Unlock()
}

// flush delivers events staged since the last flush. It must be called outside scheduler locks.
// The sink is called without the observer mutex held and must be non-blocking by contract.
func (o *MemoryDiagnosticObserver) flush() {
	if o == nil {
		return
	}
	o.access.Lock()
	sink := o.sink
	var batch []MemoryDiagnosticEvent
	if sink != nil && len(o.pending) > 0 {
		batch = o.pending
		o.pending = nil
	}
	// Claim the unreported loss ledger for delivery before unlocking. Claims are delivered after
	// the pending batch and through MemoryDiagnosticLossSink when the sink implements it, so a
	// refused loss report consumes no event/pending slot and a full pending queue cannot hide
	// the account of what it dropped. New drops during delivery accumulate in lossUnreported.
	var reports []MemoryDiagnosticLossReport
	var reportEntries []int
	if sink != nil && !o.lossDelivering {
		for entry := 0; entry < memoryDiagnosticLossEntryCount; entry++ {
			if o.lossUnreported[entry].records == 0 {
				continue
			}
			o.lossInFlight[entry] = o.lossUnreported[entry]
			o.lossUnreported[entry] = memoryDiagnosticLossAccumulator{}
			reports = append(reports, o.lossInFlight[entry].report(memoryDiagnosticLossEntryNames[entry]))
			reportEntries = append(reportEntries, entry)
		}
		o.lossDelivering = len(reports) > 0
	}
	o.access.Unlock()
	if sink == nil {
		return
	}
	for _, event := range batch {
		sink.RecordMemoryDiagnostic(event)
	}
	if len(reports) == 0 {
		return
	}
	accepted := make([]bool, len(reports))
	if lossSink, ok := sink.(MemoryDiagnosticLossSink); ok {
		for index, report := range reports {
			accepted[index] = lossSink.RecordMemoryDiagnosticLoss(report)
		}
	}
	o.access.Lock()
	for index, entry := range reportEntries {
		if accepted[index] {
			o.lossInFlight[entry] = memoryDiagnosticLossAccumulator{}
		} else {
			// Refused or unsupported: put the claimed range back for a later flush/Finalize.
			o.lossUnreported[entry].merge(o.lossInFlight[entry])
			o.lossInFlight[entry] = memoryDiagnosticLossAccumulator{}
		}
	}
	o.lossDelivering = false
	o.access.Unlock()
}

// Finalize is the report-finalization boundary: it seals the currently open aggregate (if any)
// and synchronously delivers all ready events to the installed sink. Call it before the report
// recorder is closed so a trailing aggregate is not left open only in Snapshot. It never calls
// a sink under the observer lock; the sink contract remains non-blocking. More events staged
// later start a new aggregate as usual. Finalize is safe to call repeatedly and on nil.
func (o *MemoryDiagnosticObserver) Finalize() {
	if o == nil {
		return
	}
	o.access.Lock()
	o.sealMemoryDiagnosticAggregateLocked()
	o.access.Unlock()
	o.flush()
}

// Snapshot returns the last bounded events oldest-first. The slices are copies owned by caller.
// A currently open Offer aggregate is already its newest ring entry with live span metadata.
func (o *MemoryDiagnosticObserver) Snapshot() MemoryDiagnosticSnapshot {
	if o == nil {
		return MemoryDiagnosticSnapshot{}
	}
	o.access.Lock()
	defer o.access.Unlock()
	snapshot := MemoryDiagnosticSnapshot{
		Enabled:               true,
		Events:                o.events,
		RingCapacity:          memoryDiagnosticRingSize,
		DroppedPending:        o.droppedPending,
		DroppedPendingRecords: o.droppedPendingRecords,
		RingEvicted:           o.ringEvicted,
		RingEvictedRawEvents:  o.ringEvictedRawEvents,
		EventSequence:         o.eventSeq,
	}
	snapshot.Recent = make([]MemoryDiagnosticEvent, 0, o.ringLen)
	start := o.ringNext - o.ringLen
	if start < 0 {
		start += memoryDiagnosticRingSize
	}
	for index := 0; index < o.ringLen; index++ {
		event := o.ring[(start+index)%memoryDiagnosticRingSize]
		event = copyMemoryDiagnosticEvent(event)
		snapshot.Recent = append(snapshot.Recent, event)
	}
	for entry := 0; entry < memoryDiagnosticLossEntryCount; entry++ {
		if o.lossTotal[entry].records == 0 {
			continue
		}
		snapshot.Loss = append(snapshot.Loss, o.lossTotal[entry].report(memoryDiagnosticLossEntryNames[entry]))
	}
	return snapshot
}

// DroppedPendingCount reports observer-level backpressure loss in raw diagnostic observations
// (an aggregated record contributes its Count) without allocating a snapshot. The daemon sink
// carries this cumulative value in every delivered diagnostic payload once it is non-zero, so
// report readers can distinguish a complete stream from an observer-side hole.
func (o *MemoryDiagnosticObserver) DroppedPendingCount() uint64 {
	if o == nil {
		return 0
	}
	o.access.Lock()
	defer o.access.Unlock()
	return o.droppedPending
}

// copyMemoryDiagnosticEvent deep-copies the slices so a caller cannot mutate the ring.
func copyMemoryDiagnosticEvent(event MemoryDiagnosticEvent) MemoryDiagnosticEvent {
	if event.Offer != nil {
		offer := *event.Offer
		offer.Preconditions = append([]MemoryDiagnosticCondition(nil), offer.Preconditions...)
		offer.Rejected = append([]MemoryDiagnosticRejected(nil), offer.Rejected...)
		offer.LateReceipts = append([]MemoryDiagnosticLateReceipt(nil), offer.LateReceipts...)
		if offer.GateContext != nil {
			context := *offer.GateContext
			offer.GateContext = &context
		}
		if len(offer.GateAttempts) > 0 {
			attempts := make([]MemoryDiagnosticGateAttempt, len(offer.GateAttempts))
			for index := range offer.GateAttempts {
				attempts[index] = offer.GateAttempts[index]
				attempts[index].Conditions = append([]MemoryDiagnosticCondition(nil), offer.GateAttempts[index].Conditions...)
			}
			offer.GateAttempts = attempts
		}
		if offer.Retest != nil {
			retest := *offer.Retest
			offer.Retest = &retest
		}
		event.Offer = &offer
	}
	if event.GCGate != nil {
		gate := *event.GCGate
		gate.Conditions = append([]MemoryDiagnosticCondition(nil), gate.Conditions...)
		if gate.PressureGateBefore != nil {
			copy := *gate.PressureGateBefore
			gate.PressureGateBefore = &copy
		}
		if gate.PressureGateAfter != nil {
			copy := *gate.PressureGateAfter
			gate.PressureGateAfter = &copy
		}
		event.GCGate = &gate
	}
	if event.GCRun != nil {
		run := *event.GCRun
		if run.RuntimeBefore != nil {
			copy := *run.RuntimeBefore
			run.RuntimeBefore = &copy
		}
		if run.RuntimeAfter != nil {
			copy := *run.RuntimeAfter
			run.RuntimeAfter = &copy
		}
		if run.PressureGateBefore != nil {
			copy := *run.PressureGateBefore
			run.PressureGateBefore = &copy
		}
		if run.PressureGateAfter != nil {
			copy := *run.PressureGateAfter
			run.PressureGateAfter = &copy
		}
		event.GCRun = &run
	}
	if event.Reclaim != nil {
		reclaim := *event.Reclaim
		reclaim.Steps = append([]MemoryDiagnosticReclaimStep(nil), reclaim.Steps...)
		if reclaim.GCGate != nil {
			copy := *reclaim.GCGate
			reclaim.GCGate = &copy
		}
		if reclaim.GCRun != nil {
			copy := *reclaim.GCRun
			reclaim.GCRun = &copy
		}
		event.Reclaim = &reclaim
	}
	if event.Rebound != nil {
		rebound := *event.Rebound
		event.Rebound = &rebound
	}
	if event.Aggregation != nil {
		aggregate := *event.Aggregation
		event.Aggregation = &aggregate
	}
	return event
}

// readMemoryDiagnosticRuntime is the one legal runtime/metrics.Read used at the GC entry and
// exit when diagnostics are enabled. It is never called for policy: Known=false means at least
// one metric kind was not the expected uint64 and none of the numbers may be treated as readings.
func readMemoryDiagnosticRuntime() MemoryDiagnosticRuntimeSample {
	samples := []metrics.Sample{
		{Name: "/gc/cycles/automatic:gc-cycles"},
		{Name: "/gc/cycles/forced:gc-cycles"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/gc/heap/allocs:bytes"},
		{Name: "/gc/heap/frees:bytes"},
		{Name: "/gc/heap/live:bytes"},
		{Name: "/gc/heap/objects:objects"},
	}
	metrics.Read(samples)
	for index := range samples {
		if samples[index].Value.Kind() != metrics.KindUint64 {
			return MemoryDiagnosticRuntimeSample{}
		}
	}
	return MemoryDiagnosticRuntimeSample{
		Known:           true,
		AutomaticCycles: samples[0].Value.Uint64(),
		ForcedCycles:    samples[1].Value.Uint64(),
		TotalCycles:     samples[2].Value.Uint64(),
		HeapAllocsBytes: samples[3].Value.Uint64(),
		HeapFreesBytes:  samples[4].Value.Uint64(),
		HeapLiveBytes:   samples[5].Value.Uint64(),
		HeapObjects:     samples[6].Value.Uint64(),
	}
}

// memoryDiagnosticPressureGate converts the private ledger snapshot without reading policy
// state again. The caller supplies the frozen pressureGCGate snapshot it already took.
func memoryDiagnosticPressureGate(gate pressureGCGate) *MemoryDiagnosticPressureGate {
	return &MemoryDiagnosticPressureGate{
		NoYield:              gate.noYield,
		NoYieldLimit:         pressureGCMaxNoYield,
		Level:                gate.level.String(),
		WatermarkBytes:       gate.watermark,
		MissingRetryUsed:     gate.missingRetryUsed,
		MissingRetryLimit:    pressureGCMaxMissingRetry,
		MissingRetryPending:  gate.missingPending,
		RuntimeConsumedBytes: gate.runtimeConsumed,
		Limited:              gate.noYield >= pressureGCMaxNoYield,
	}
}
