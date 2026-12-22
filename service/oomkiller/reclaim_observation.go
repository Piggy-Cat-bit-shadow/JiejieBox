package oomkiller

import (
	"sync"
	"time"
)

// reclaimActionRingSize bounds the per-action history kept for one report.
//
// # Why a ring and not a log
//
// The OOM report's metadata document is rewritten on every event, so an append-only list of reclaim
// actions would grow with the session and eventually cost more to serialise than the reclaim itself.
// The actions that CHANGE state already go to events.jsonl (start/stop/state/reset/snapshot); what a
// reader of one report needs from this structure is the recent shape - which layer ran, what it was
// credited with, whether it cooled down - plus totals. Eight is enough to see a cache/pool/runtime
// ladder and a few repeated passes, and it is a constant.
const reclaimActionRingSize = 8

// reclaimActionRecord is one completed reclaim action as measured by the executor that ran it.
//
// # What the numbers are, and what they are not
//
// Before and After are PROCESS FOOTPRINT samples taken immediately around the action (memory.Total()
// where the platform provides it), not allocations attributed to it. Between the two reads the
// runtime may collect, another subsystem may allocate, and the OS may reclaim pages, so GainBytes is
// the footprint the action is CREDITED with - the same quantity the executor's own low-yield rule
// uses - not bytes it provably freed. Protocol windows and candidate weights are never reported here
// as if they were RSS.
//
// CacheEntriesRemoved is the one field that is a real count: it is what the L1 capability reported it
// dropped (adapter.CacheMemoryReleaser.TrimCaches). CacheEntriesKnown exists because "this layer does
// not count entries" and "this layer removed none" are different facts, and a JSON zero for both
// would be a lie.
//
// The pool layer has no equivalent count today: adapter.Router.TrimIdleResources and
// adapter.NetworkManager.TrimMemory return nothing, so an idle pool pass can only be measured by
// footprint. A real per-resource termination count belongs to the residency ledger (the owner that
// will close individual resources and can say so); this record must not guess one.
type reclaimActionRecord struct {
	// Kind is the executor branch that ran: "idle", "post-close", "pressure" or "crisis".
	//
	// "post-close" is the explicit pass the daemon requests after the user closed every connection.
	// It is a VALUE of the existing kind field rather than a new branch counter. A reader that
	// knows only idle/pressure/crisis still sees the action, its stage and its bytes, and can
	// group by a kind it does not recognise. When a runtime collection ran, its trigger source
	// and execution mode are the additive optional gcTrigger / gcMode fields below.
	Kind string `json:"kind"`
	// Stage is the last layer that ACTUALLY ran: "cache", "pools" or "runtime" for a layered pass,
	// "none" when no layer executed, with "(crisis pending)" when the pass stopped at a layer
	// boundary because a crisis was queued and took the remaining layers, "(stopped)" when the
	// lifecycle ended there, and "(unmeasured)" appended when either footprint read failed; the
	// bytes of an unmeasured pass are not a measurement. "cache+gc", "network-reset" or
	// "report-only" for the pressure/crisis branches. A pass that skipped the forced GC reports the
	// layer it really stopped at, never "runtime", so the stage is also the answer to "did the GC
	// run".
	Stage string `json:"stage"`
	// At is when the action finished, read through the timer's clock seam.
	At time.Time `json:"at"`
	// BeforeBytes and AfterBytes are footprint samples around the action.
	BeforeBytes uint64 `json:"beforeBytes"`
	AfterBytes  uint64 `json:"afterBytes"`
	// GainBytes is BeforeBytes - AfterBytes, floored at zero.
	GainBytes uint64 `json:"gainBytes"`
	// CacheEntriesRemoved is the L1 drop count, valid only when CacheEntriesKnown is true.
	CacheEntriesRemoved int  `json:"cacheEntriesRemoved"`
	CacheEntriesKnown   bool `json:"cacheEntriesKnown"`
	// LowYield records the executor's decision that this action did not reach the benefit floor,
	// which is what put the idle path into its cooldown.
	LowYield bool `json:"lowYield"`
	// CooldownUntil is set only when this action triggered the low-yield cooldown.
	CooldownUntil time.Time `json:"cooldownUntil,omitempty"`
	// Mode records the policy mode the sample was taken under ("network_extension",
	// "memory_limit", "available" or "none"), because the same bytes mean different things under
	// a fixed limit and under an available-memory policy.
	Mode string `json:"mode"`
	// OperationID is the close-all operation this action was requested by, when the caller supplied
	// one. It is empty for passes that no user action asked for, and it is the ONLY link between a
	// request and an asynchronous pass: a merged request set may name several operations, so a
	// reader must treat this as "one of the operations that asked", not as one-to-one.
	OperationID string `json:"operationId,omitempty"`
	// GCTrigger names what caused the collector execution this action ran: "idle" for an ordinary
	// idle opportunity, "quiet" for the quiet runtime-only pass, "post-close" for the explicit
	// close-all obligation, "pressure" for the system notifyPressure reclaim, or "crisis" for the
	// measured threshold/rate crisis. Empty when this record ran no GC (including a pressure
	// callback that the no-yield gate turned into cache-only work).
	GCTrigger string `json:"gcTrigger,omitempty"`
	// GCMode names how that runtime collection was executed. The executor's idle/quiet/post-close/
	// pressure/crisis paths all call runtimeDebug.FreeOSMemory, a program-forced collection, so
	// they report "forced". "natural" is reserved for a collector cycle the Go runtime initiated
	// on its own; such a cycle is not a reclaim action, so no record here invents one. Empty when
	// this record ran no GC. Trigger source and execution mode are deliberately separate: an idle
	// or quiet trigger is still forced, not natural.
	GCMode string `json:"gcMode,omitempty"`
	// ActionID and Source are additive identity fields for a memory-director action. The older
	// executor paths leave them empty and keep the exact old record shape; a director flow
	// retirement sets them so the legacy powerreport reclaim event can be joined to the
	// memoryDirector decision, receipt, return ledger and footprint retest by ActionID.
	ActionID string `json:"actionId,omitempty"`
	Source   string `json:"source,omitempty"`
}

// reclaimObserver aggregates what the reclaim executor actually did, for one process.
//
// # Ownership
//
// It owns no policy, no timer, no goroutine and no sample. The executor still decides when to run and
// whether to cool down; this type only remembers the decisions and their measured outcome, and is
// read at report-write time. That split is what keeps it from becoming a second reclaim control
// loop: nothing here can start, stop or reschedule a pass.
//
// Zero value is not usable for recording (it is nil-safe instead); construct with
// newReclaimObserver, which is what the owning Service does once.
// ReclaimEventSink receives a copy of every completed reclaim action.
//
// # The contract
//
// It is called on the executor's goroutine AFTER the action finished and AFTER the observer's own
// lock is released, so a sink can never delay or reorder the reclaim decision, and a slow sink
// cannot deadlock a pass. Implementations must be non-blocking: append to a queue, do not write
// files, do not run a pass. A sink that returns nothing is the whole contract; failures are the
// sink's to report in its own record.
type ReclaimEventSink interface {
	RecordReclaim(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string)
}

// ReclaimEventIdentitySink is the optional additive extension used when a reclaim action has a
// memory-director ActionID and source. Existing sinks keep implementing only ReclaimEventSink;
// the observer falls back to RecordReclaim for them, so the old interface/shape is unchanged.
type ReclaimEventIdentitySink interface {
	RecordReclaimWithIdentity(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string, actionID string, source string)
}

type reclaimObserver struct {
	access sync.Mutex

	// sink is set once at wiring time (daemon instance setup) and read under access. It is the
	// power report's recorder or nil; nothing here depends on it being present.
	sink ReclaimEventSink

	// actions is the TOTAL number of recorded actions. idleActions, pressureActions and
	// crisisActions name three of the four kinds; the residual is the explicit "post-close" pass,
	// which deliberately has no bucket of its own because the metadata document's shape is fixed by
	// the report contract (a new branch is expressed as a new Kind value, not as a new field). A
	// reader that knows the kind derives that count as actions - (idle + pressure + crisis).
	actions         uint64
	idleActions     uint64
	pressureActions uint64
	crisisActions   uint64
	lowYieldActions uint64
	totalGainBytes  uint64

	ring     [reclaimActionRingSize]reclaimActionRecord
	ringNext int
	ringLen  int

	lastCooldownUntil time.Time
}

func newReclaimObserver() *reclaimObserver {
	return &reclaimObserver{}
}

// reclaimSnapshot is a consistent point-in-time view of the observer, oldest action first.
type reclaimSnapshot struct {
	Actions         uint64
	IdleActions     uint64
	PressureActions uint64
	CrisisActions   uint64
	LowYieldActions uint64
	TotalGainBytes  uint64

	CoolingDown       bool
	CooldownRemaining time.Duration

	Recent []reclaimActionRecord
}

// SetSink installs the optional forwarder. It may be called once per instance wiring; a later call
// replaces the sink for actions that have not completed yet.
func (o *reclaimObserver) SetSink(sink ReclaimEventSink) {
	if o == nil {
		return
	}
	o.access.Lock()
	o.sink = sink
	o.access.Unlock()
}

// record stores one completed action and updates the totals. It is nil-safe so a test fixture that
// drives the executor directly needs no observer. The forwarder runs after the lock is released.
func (o *reclaimObserver) record(action reclaimActionRecord) {
	if o == nil {
		return
	}
	o.access.Lock()
	o.actions++
	switch action.Kind {
	case reclaimActionKindIdle:
		o.idleActions++
	case reclaimActionKindPressure:
		o.pressureActions++
	case reclaimActionKindCrisis:
		o.crisisActions++
	}
	if action.LowYield {
		o.lowYieldActions++
	}
	o.totalGainBytes += action.GainBytes
	o.ring[o.ringNext] = action
	o.ringNext = (o.ringNext + 1) % reclaimActionRingSize
	if o.ringLen < reclaimActionRingSize {
		o.ringLen++
	}
	if action.CooldownUntil.After(o.lastCooldownUntil) {
		o.lastCooldownUntil = action.CooldownUntil
	}
	sink := o.sink
	o.access.Unlock()
	if sink != nil {
		forwardReclaimAction(sink, action)
	}
}

func forwardReclaimAction(sink ReclaimEventSink, action reclaimActionRecord) {
	if sink == nil {
		return
	}
	if identitySink, ok := sink.(ReclaimEventIdentitySink); ok {
		identitySink.RecordReclaimWithIdentity(action.Kind, action.Stage, action.At, action.BeforeBytes, action.AfterBytes, action.GainBytes, action.LowYield, action.CooldownUntil, action.OperationID, action.ActionID, action.Source)
	} else {
		sink.RecordReclaim(action.Kind, action.Stage, action.At, action.BeforeBytes, action.AfterBytes, action.GainBytes, action.LowYield, action.CooldownUntil, action.OperationID)
	}
}

// forwardIdentity forwards an additive memory-director reclaim identity event to the sink without
// putting it into the legacy executor aggregate (Actions/Idle/Pressure/Crisis and the residual
// post-close derivation). That keeps the old record shape/counters unchanged while the old
// powerreport event chain gains the shared ActionID/source.
func (o *reclaimObserver) forwardIdentity(action reclaimActionRecord) {
	if o == nil {
		return
	}
	o.access.Lock()
	sink := o.sink
	o.access.Unlock()
	if sink != nil {
		forwardReclaimAction(sink, action)
	}
}

// snapshot copies the totals and the ring in chronological order. The copy happens under the lock so
// a report cannot show a half-written ring; the returned slice is the caller's.
func (o *reclaimObserver) snapshot(now time.Time) reclaimSnapshot {
	if o == nil {
		return reclaimSnapshot{}
	}
	o.access.Lock()
	defer o.access.Unlock()
	snapshot := reclaimSnapshot{
		Actions:         o.actions,
		IdleActions:     o.idleActions,
		PressureActions: o.pressureActions,
		CrisisActions:   o.crisisActions,
		LowYieldActions: o.lowYieldActions,
		TotalGainBytes:  o.totalGainBytes,
	}
	snapshot.Recent = make([]reclaimActionRecord, 0, o.ringLen)
	start := o.ringNext - o.ringLen
	if start < 0 {
		start += reclaimActionRingSize
	}
	for index := 0; index < o.ringLen; index++ {
		snapshot.Recent = append(snapshot.Recent, o.ring[(start+index)%reclaimActionRingSize])
	}
	if !o.lastCooldownUntil.IsZero() && now.Before(o.lastCooldownUntil) {
		snapshot.CoolingDown = true
		snapshot.CooldownRemaining = o.lastCooldownUntil.Sub(now)
	}
	return snapshot
}

// reclaimMetadata renders the snapshot as the top-level object the Recorder writes under
// "memoryReclaim".
//
// # Why a map and not a struct
//
// The report schema belongs to the client (experimental/libbox), which does not know about this
// package's reclaim executor. Recorder.SetExtraMetadata splices top-level keys next to the client's
// document, and an unknown key is ignored by every existing reader - the same additive rule the
// admission guard's "resourceGuard" key follows. A struct with tags here would be a second schema to
// keep in step with the first.
func (o *reclaimObserver) metadata(now time.Time) any {
	if o == nil {
		return nil
	}
	snapshot := o.snapshot(now)
	recent := make([]any, 0, len(snapshot.Recent))
	for _, action := range snapshot.Recent {
		entry := map[string]any{
			"kind":        action.Kind,
			"stage":       action.Stage,
			"at":          action.At.UTC().Format(time.RFC3339Nano),
			"beforeBytes": action.BeforeBytes,
			"afterBytes":  action.AfterBytes,
			"gainBytes":   action.GainBytes,
			"lowYield":    action.LowYield,
			"mode":        action.Mode,
		}
		if action.CacheEntriesKnown {
			entry["cacheEntriesRemoved"] = action.CacheEntriesRemoved
		}
		if !action.CooldownUntil.IsZero() {
			entry["cooldownUntil"] = action.CooldownUntil.UTC().Format(time.RFC3339Nano)
		}
		if action.OperationID != "" {
			entry["operationId"] = action.OperationID
		}
		if action.GCTrigger != "" {
			entry["gcTrigger"] = action.GCTrigger
		}
		if action.GCMode != "" {
			entry["gcMode"] = action.GCMode
		}
		if action.ActionID != "" {
			entry["actionId"] = action.ActionID
		}
		if action.Source != "" {
			entry["source"] = action.Source
		}
		recent = append(recent, entry)
	}
	document := map[string]any{
		"actions":         snapshot.Actions,
		"idleActions":     snapshot.IdleActions,
		"pressureActions": snapshot.PressureActions,
		"crisisActions":   snapshot.CrisisActions,
		"lowYieldActions": snapshot.LowYieldActions,
		"totalGainBytes":  snapshot.TotalGainBytes,
		"coolingDown":     snapshot.CoolingDown,
		"recent":          recent,
	}
	if snapshot.CoolingDown {
		document["cooldownRemainingMs"] = snapshot.CooldownRemaining.Milliseconds()
	}
	return document
}
