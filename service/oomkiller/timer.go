package oomkiller

import (
	"context"
	"fmt"
	"runtime"
	runtimeDebug "runtime/debug"
	"runtime/metrics"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/byteformats"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/memory"
)

const (
	defaultMinInterval = 100 * time.Millisecond
	defaultMaxInterval = 10 * time.Second
	// defaultRegularPollMin/Max are the v0.1.70 steady observation cadence. minInterval stays
	// the urgent event-response floor; normal/armed polling doubles 2s -> 4s -> 8s and restarts
	// at the floor after an immediate event-driven observation. Higher-memory states do not by
	// themselves justify permanent 100 ms polling.
	defaultRegularPollMin            = 2 * time.Second
	defaultRegularPollMax            = 8 * time.Second
	defaultReleaseInterval           = time.Second
	defaultIdleCooldown              = 30 * time.Second
	defaultIdleBenefitFloor          = 512 * 1024
	defaultReleaseShrinkFloor        = 16
	defaultReleaseShrinkDivisor      = 10
	defaultMaxRateLookahead          = time.Second
	defaultSafetyMargin              = 5 * 1024 * 1024
	defaultAvailableTriggerMarginMin = 32 * 1024 * 1024
	defaultAvailableTriggerMarginMax = 128 * 1024 * 1024
	// defaultZeroIdleSustain is how long the tracked connection count must stay at zero
	// before the iOS NetworkExtension sustained-idle trigger may request ONE ordinary
	// reclaim pass. It is deliberately in the existing poll's own timescale (maxInterval
	// is 10s), so it needs no extra ticker: the next ordinary poll after this deadline is
	// the evaluation. The user asked to try 10-15s; this is the initial 10s point.
	defaultZeroIdleSustain = 10 * time.Second

	// collectionSettleCap bounds the ONE extra look at the footprint after the cheap phase's
	// forced collection.
	//
	// # Why a second look exists at all
	//
	// FreeOSMemory returns after the runtime has released the pages, but the process footprint is
	// the PLATFORM's accounting (Darwin: task_info(TASK_VM_INFO).phys_footprint) and that call does
	// not write it. The ledger can lag the release, and while it lags the immediate re-read still
	// shows the pre-collection number - so the cheap phase cannot revoke and the destructive reset
	// runs for memory that has already been returned. A1 left this as the one unmeasured iOS risk
	// (R3): on such a platform "cheapest layer first" would be decorative.
	//
	// # Why exactly one bounded look
	//
	// The question is only whether the layers this pass ran returned the process below the armed
	// line AS MEASURED. One more reading, taken after the ledger has had at most the shortest
	// interval the policy itself polls at, answers it. A retry loop would re-create the collector
	// loop the ladder exists to avoid, and it would let a stale number revoke a reset it cannot
	// disprove. The cap is a CANDIDATE value, not a measured optimum: it is the canonical policy's
	// sampling floor, and the real-device interval is A1 §8 E4 item 1. The mechanism is safe without
	// that evidence because every failed or still-high reading keeps the original crisis decision,
	// and the only cost of the look is a bounded delay before a reset that was already owed.
	collectionSettleCap = 100 * time.Millisecond

	// postCloseDrainBudget bounds how long the explicit close-all pass will wait for copy
	// goroutines that were already admitted when CloseAll returned. The poll is already woken
	// at minInterval, so this is a ceiling on the real owner signal, not a fixed sleep. If the
	// deadline expires the first pass runs; a later actual return can justify ONE recheck.
	postCloseDrainBudget = 250 * time.Millisecond
	// postCloseLateWindow bounds the post-pass observation of the exact captured owner batch.
	// Once every owner in that batch has returned (or a partial return was observed when the
	// window closes), the one-shot follow-up may be armed. An owner that never returns does not
	// buy another pass for a later unrelated completion.
	postCloseLateWindow = 30 * time.Second
)

// pressureGCMaxNoYield bounds consecutive pressure-forced GCs that return less than the idle
// benefit floor. One is the emergency response; after it the same unchanged high-pressure
// episode must not force another collection until fresh evidence arrives.
const pressureGCMaxNoYield = 1

// pressureGCMaxMissingRetry bounds how many times unavailable footprint evidence may reopen a
// suppressed pressure-GC episode. The unavailable attempt is retried once; it never clears the
// no-yield strike ledger, so sustained missing samples cannot become an unlimited GC loop.
const pressureGCMaxMissingRetry = 1

type pressureState uint8

const (
	pressureStateNormal pressureState = iota
	pressureStateArmed
	pressureStateTriggered
)

// reclaimKind identifies the one destructive action an adaptiveTimer may be running.
//
// # Why the actions need a single authority
//
// Three sources can ask for memory back: a timer poll that observed a real opportunity (idle), a
// timer poll that crossed the crisis threshold (crisis), and the Darwin dispatch source (pressure).
// They all reach the same pools. Before this existed, only the idle path was serialised by
// releaseAccess; a crisis poll could run ReleaseMemory while an idle TrimMemory was still walking the
// same outbound, endpoint and DNS transport lists, and the Linux/Darwin callback could start a third
// pass. The result was not a slower release, it was a release against pools being reset underneath
// it, and two forced GCs for one event.
//
// The kinds are ordered by urgency. A pending action can be replaced by a more urgent one, and the
// in-flight action is never interrupted (there is no safe way to cancel a CloseIdleConnections
// half-way through a pool), only outlasted.
type reclaimKind uint8

const (
	reclaimNone reclaimKind = iota
	// reclaimIdle is the gentle pass: expired caches, then idle pools, then - only when the previous
	// two did not reach the benefit floor - a forced GC. It must never reset the network.
	reclaimIdle
	// reclaimPostClose is the EXPLICIT pass the daemon requests after the user closed every
	// connection. It runs L1 and L2 unconditionally and then one forced GC, because the ordinary
	// early exits are exactly what leave the closed connections' memory behind: a low footprint
	// can still retain closed flows' references, and a pool walk can drop a 12 MiB reference while
	// /memory/classes/heap/free still reads zero, so the old L3 gate would skip the collection that
	// can actually return the pages. It outranks idle (a direct request is not an inference), and
	// it is outranked by pressure and crisis.
	reclaimPostClose
	// reclaimPressure is the Darwin critical notification: flush the cache, publish Critical and
	// force a GC. It deliberately does not reset the network; a system-wide signal is not proof that
	// this process's paths are broken.
	reclaimPressure
	// reclaimCrisis is the threshold/rate pass: ReleaseMemory (network reset) followed by the same
	// cache flush and forced GC as a pressure event.
	reclaimCrisis
	// reclaimDirector is the sustained-high continuation selected by MemoryDirectorPlanner.
	// It is below the explicit obligations (post-close, pressure, crisis) - they can supersede
	// it - and above the drop-triggered idle inference. It uses the same queue, the same
	// reclaimLoop and the same shared claim; it is not a second executor.
	// Its owner effects are the DNS cache trim, Flow retirement and TUN memory-owner trim; the
	// specific candidate and receipt semantics live in memory_director_wiring.go and
	// memory_director_tun.go. Restoring a trimmed DNS budget uses the separate kind below.
	reclaimDirector
	// reclaimDirectorRestore restores the DNS in-memory cache budget to its configured
	// limit after pressure has left Triggered. It is a real executor action through the
	// same queue/claim, not a poll-lock owner call. It is lower urgency than the explicit
	// obligations (which can supersede it) and is only scheduled when the queue is free.
	reclaimDirectorRestore
)

// Layer names are the stages a layered pass can end at, so the executor's decision and the
// recorded stage come from one vocabulary and a report cannot describe a layer the pass did not
// reach.
const (
	reclaimLayerCache   = "cache"
	reclaimLayerPools   = "pools"
	reclaimLayerRuntime = "runtime"
)

// Action kinds are the diagnostic vocabulary of reclaimActionRecord. They are constants because a
// reader groups by them; a typo in one call site would silently create a second bucket.
const (
	reclaimActionKindIdle      = "idle"
	reclaimActionKindPostClose = "post-close"
	reclaimActionKindPressure  = "pressure"
	reclaimActionKindCrisis    = "crisis"
)

// reclaimRequest is one queued destructive action. It carries the sample the decision was taken
// from, so the telemetry a crisis action writes describes the observation that justified it rather
// than a later, unrelated one.
type reclaimRequest struct {
	kind        reclaimKind
	sample      memorySample
	connections int
	reason      string
	reportOnly  bool
	// authorityShedCover says this request owns the Guard's one-edge Critical cover. It is set by
	// the authority-mode poll for a submitted non-report-only crisis on a fresh Critical edge, or
	// by the pressure reclaim executor's publish when its cache+GC pass raises the effective band
	// to Critical. The executor reports the outcome after releasing the shared claim: true only
	// for a crisis that actually reached the network reset; false for the pressure pass, whose GC
	// does not cover idle-owner hooks (so Finish(false) runs them exactly once).
	authorityShedCover bool
	// zeroIdleEpisode is the zeroIdleSince token of the sustained-empty episode this
	// request belongs to; zero for requests not bound to an empty episode. A thorough or
	// quiet request revalidates this token (and zeroIdleActivitySeq) at execution and at
	// the layer boundaries; runCrisisReclaim consumes the episode only if this exact
	// episode is still active after a COMPLETE destructive pass actually ran.
	zeroIdleEpisode     time.Time
	zeroIdleActivitySeq uint64
	// runtimeOnly selects the QUIET phase: it runs the runtime layer alone.
	//
	// The quiet phase exists for the band below the resume line, where the cheap layers are not the
	// retention being chased - a low-footprint process that holds free heap spans needs the collection,
	// and trimming caches or closing idle pools there would be churn paid for nothing. The ordinary
	// ladder is unchanged; this flag only chooses which layers the same executor runs.
	runtimeOnly bool
	// thorough selects the sustained-empty idle pass: every available layer gets one look
	// even when a cheaper one already reached the benefit floor, and L3 is decided from
	// the footprint read AFTER the holders released, not from the trigger-time sample.
	// This is the branch that makes "one pass per empty episode" mean all holders were
	// asked instead of "the first layer that paid ended the pass".
	thorough bool
	// operationID is the control-plane operation that asked for this pass, when there is one. It
	// travels to the action record so a close-all event and the pass it triggered share a value.
	// A merged request set carries the last NON-EMPTY identity: a plain request that merges into an\r
	// already-named one does not erase it. The field says "one of the operations that asked", not\r
	// "the only one".
	operationID string
	copyBatches []*postCloseBatchParty
	followUp    bool
	// directorAction is the planner Action this request was selected for (reclaimDirector
	// only). The policy/network generation pair is the DNS owner's snapshot at selection
	// time; the executor compares it with the trim receipt before the planner may credit it.
	directorAction            MemoryDirectorAction
	directorPolicyGeneration  uint64
	directorNetworkGeneration uint64
	// directorPermit is the exact execution permit the scheduler published when this request
	// was queued. runDirectorReclaim/runDirectorRestore pass it to the owner; the owner refuses
	// it if a newer permit (revocation/re-grant) was published before the owner lock.
	directorPermit      adapter.MemoryCacheExecutionPermit
	directorPermitValid bool
	// directorFlowPermit is the exact single-flow execution permit published for this request.
	// runDirectorFlowRetire carries it to the owner, which compares it under its own lock.
	directorFlowPermit      adapter.FlowRetirePermit
	directorFlowPermitValid bool
	// directorTUNPermit is the exact TUN grant published for this selected idle trim. The owner
	// compares it under its own lock; the final execution boundary is adapter.TUNMemoryOwnerHandle.
	directorTUNPermit      adapter.TUNMemoryExecutionPermit
	directorTUNPermitValid bool
	directorTUNPermitReady <-chan struct{}
}

// layeredReclaimResult is the exact executor outcome that finishLayeredReclaim records and
// applies. It is filled only for the single reclaimLoop ordinary action (releaseAccess is held
// for the whole call) so MemoryDirector can use the SAME before/after pair, measured flag,
// low-yield decision and cooldown as the legacy record. It is deliberately not a second
// measurement: there is one finishLayeredReclaim and one summary.
type layeredReclaimResult struct {
	Recorded            bool
	ActionID            string
	At                  time.Time
	Measured            bool
	LowYield            bool
	BeforeBytes         uint64
	AfterBytes          uint64
	GainBytes           uint64
	Stage               string
	CooldownUntil       time.Time
	LayerRan            bool
	GCRan               bool
	NoLayerReason       string
	CacheEntriesRemoved int
	CacheEntriesKnown   bool
}

type memorySample struct {
	usage          uint64
	available      uint64
	availableKnown bool
	// footprintUnavailable reports that the PROCESS FOOTPRINT could not be read, so `usage` is not a
	// measurement.
	//
	// # Why this is a flag and not a zero check at each use
	//
	// memory.Total() returns phys_footprint through task_info(TASK_VM_INFO), and the platform wrapper
	// reports 0 when that call fails. A live process cannot occupy zero bytes, so a zero read is a
	// failed read - but only the code that performed the read can say WHICH of the two it produced, and
	// everything downstream (the state machine, the reclaim decision, the admission guard reading the
	// published pressure) would otherwise have to re-derive that judgement from the number alone.
	//
	// The zero value means "this sample is a real measurement", which keeps every existing fixture and
	// the normal path unchanged: only a read that failed sets it.
	footprintUnavailable bool
}

type pressureThresholds struct {
	trigger uint64
	armed   uint64
	resume  uint64
}

type timerConfig struct {
	memoryLimit     uint64
	safetyMargin    uint64
	hasSafetyMargin bool
	minInterval     time.Duration
	maxInterval     time.Duration
	// regularMinInterval/regularMaxInterval bound the stable adaptive cadence. Zero in a direct
	// fixture keeps the historical min/max behavior; production buildTimerConfig always sets
	// them, so canonical Apple uses 2s -> 4s -> 8s while urgent paths still use minInterval.
	regularMinInterval time.Duration
	regularMaxInterval time.Duration
	policyMode         policyMode
	killerDisabled     bool
}

func buildTimerConfig(options option.OOMKillerServiceOptions, memoryLimit uint64, policyMode policyMode, killerDisabled bool) (timerConfig, error) {
	// Inside an iOS NetworkExtension the policy is a PLATFORM safety contract, not a
	// tunable. A profile may not widen the sampling gap or shrink the footprint margin,
	// because the Go runtime soft limit is derived from the same margin: letting a profile
	// set one and not the other policed the process against two different notions of
	// "safe", and the failure mode is the process being killed rather than a slow request.
	//
	// Returning the canonical config here, before any option is read, is what makes the
	// two layers consistent by construction instead of by convention.
	if policyMode == policyModeNetworkExtension {
		policy := canonicalNetworkExtensionPolicy
		return timerConfig{
			memoryLimit:        policy.memoryLimit(),
			safetyMargin:       policy.safetyMargin,
			hasSafetyMargin:    true,
			minInterval:        policy.minInterval,
			maxInterval:        policy.maxInterval,
			regularMinInterval: defaultRegularPollMin,
			regularMaxInterval: defaultRegularPollMax,
			policyMode:         policyMode,
			killerDisabled:     killerDisabled,
		}, nil
	}

	minInterval := defaultMinInterval
	if options.MinInterval != 0 {
		minInterval = time.Duration(options.MinInterval.Build())
		if minInterval <= 0 {
			return timerConfig{}, E.New("min_interval must be greater than 0")
		}
	}

	maxInterval := defaultMaxInterval
	if options.MaxInterval != 0 {
		maxInterval = time.Duration(options.MaxInterval.Build())
		if maxInterval <= 0 {
			return timerConfig{}, E.New("max_interval must be greater than 0")
		}
	}
	if maxInterval < minInterval {
		return timerConfig{}, E.New("max_interval must be greater than or equal to min_interval")
	}
	var (
		safetyMargin    uint64
		hasSafetyMargin bool
	)
	if options.SafetyMargin != nil && options.SafetyMargin.Value() > 0 {
		safetyMargin = options.SafetyMargin.Value()
		hasSafetyMargin = true
	} else if memoryLimit > 0 {
		safetyMargin = defaultSafetyMargin
		hasSafetyMargin = true
	}

	return timerConfig{
		memoryLimit:     memoryLimit,
		safetyMargin:    safetyMargin,
		hasSafetyMargin: hasSafetyMargin,
		minInterval:     minInterval,
		maxInterval:     maxInterval,
		policyMode:      policyMode,
		killerDisabled:  killerDisabled,
	}, nil
}

type timerState struct {
	state                   pressureState
	currentInterval         time.Duration
	forceMinInterval        bool
	pendingPressureBaseline bool
	pressureBaseline        memorySample
	pressureBaselineTime    time.Time
}

type postCloseLateObservation struct {
	batch       adapter.CopyOwnerBatch
	operationID string
	windowUntil time.Time
}

// postCloseBatchParty is one CloseAll operation's own copy-owner credential as it travels through
// request coalescing, the shared first pass, and any crisis continuation. Multiple operations can
// share one pass; each party keeps its own operationID and covered verdict.
type postCloseBatchParty struct {
	operationID string
	batch       adapter.CopyOwnerBatch
	deadline    time.Time
	covered     bool
}

type adaptiveTimer struct {
	timerConfig
	logger          log.ContextLogger
	network         adapter.NetworkManager
	connections     adapter.ConnectionManager
	cacheFile       adapter.CacheFile
	recorder        *Recorder
	pressure        *atomic.Uint32
	limitThresholds pressureThresholds

	access            sync.Mutex
	timer             *time.Timer
	releaseAccess     sync.Mutex
	lastUsage         uint64
	idleCooldownUntil time.Time
	// connectionActivity is the optional monotonic new-business sequence of the connection
	// manager. It is set only when the manager implements
	// adapter.ConnectionActivityCounter; nil means "unknown", never "zero activity". A nil
	// source keeps the sustained-empty trigger out of the decision rather than guessing
	// from a sampled count that cannot see a connection that opened and closed between
	// two polls.
	connectionActivity func() uint64
	// connectionActivityBusy reports a flow still establishing or a copy owner not yet
	// returned. It is part of the same optional capability as connectionActivity.
	connectionActivityBusy func() bool
	// The sustained-empty (zero-connection) idle episode (JJB-IOS-IDLE-01).
	//
	// A zero-connection episode starts when the sampled count is zero, or again when the
	// activity sequence changes while still zero (a short session that opened and closed
	// between polls). It is consumed by ONE ordinary idle submission: the old drop based
	// idle path (which owns 23..30 now) and the quiet runtime-only pass share this single
	// latch. While the episode is active the legacy drop-based opportunity is suppressed
	// so a footprint drop - including the one the pass itself causes - cannot become a
	// second ordinary pass. Only real new business (activity sequence change) or a
	// non-zero count starts a new episode. Cooldown expiry, goroutine drift, crossing 23
	// repeatedly, or screen state do not touch it.
	//
	// The fields are read and written under t.access from poll(); the activity function
	// is an atomic read and is called before taking the lock.
	zeroIdleActive       bool
	zeroIdleConsumed     bool
	zeroIdleSince        time.Time
	zeroIdleActivitySeq  uint64
	zeroIdleActivitySeen bool
	trimMemory           func(context.Context)
	// trimIdlePools is the automatic-idle L2 executor from the NetworkManager: a
	// history-free owner walk that still serialises with ReleaseMemory and requests the
	// deferred-expansion sweep at the walk boundary. It is installed only for the iOS
	// NetworkExtension policy; other platforms keep the old TrimMemory path untouched.
	trimIdlePools func(context.Context)
	// trimCaches is the L1 executor: it drops expired cache entries and nothing that carries
	// traffic, and returns how many entries it removed. Nil means the network manager has no
	// cache-trimming capability, in which case the idle pass starts at L2. It is separate from
	// trimMemory so the pass can measure what the cheap layer actually returned before deciding to
	// close idle pools at all.
	//
	// The count is the one reclaim number that is a real object count rather than a footprint
	// delta: adapter.CacheMemoryReleaser.TrimCaches already reported it and the executor used to
	// discard it. It is recorded with the action (see reclaimActionRecord) so a report can say
	// whether a cache pass was empty, not only that it was cheap.
	trimCaches   func(context.Context) int
	freeOSMemory func()
	// releaseNetwork is the crisis executor (L4). Nil means t.network.ReleaseMemory. A test
	// supplies it to observe the destructive reset without building a full network manager.
	releaseNetwork func(context.Context)
	// readUsage reads the process footprint for the layer-benefit measurements. Nil means
	// memory.Total(). It is separate from sampleFunc because a test needs to drive both the
	// observation that triggers a pass and the footprint each layer reports afterwards.
	//
	// A returned zero is the platform's failure value, not a footprint: readFootprint classifies it
	// once, and the accounting never subtracts an unmeasured reading. A fixture that wants to prove a
	// failed read returns 0 here.
	readUsage func() uint64
	// runtimeReclaimable reports bytes the Go runtime could return without another cycle. Nil
	// means the /memory/classes/heap/free metric. It gates L3 below the armed line: a forced GC
	// is not free, and it must have a reason other than "the previous layers were quiet".
	runtimeReclaimable func() uint64
	// reclaim is the observation sink for completed actions. It is nil in fixtures that do not
	// care, and nil-safe on the recording side, so no production path branches on it.
	reclaim *reclaimObserver
	// layeredResultSink is set only by runDirectorOrdinaryReclaim around the single
	// runIdleReclaimLocked call it makes while holding releaseAccess. finishLayeredReclaim fills
	// it from the same locals it records; no second footprint pair is measured.
	layeredResultSink *layeredReclaimResult
	// diagnostics is the optional additive read-only event feed (memory_diagnostics.go). It is
	// nil unless a MemoryDiagnosticObserver is installed; nil keeps every old path cost-free.
	diagnostics atomic.Pointer[MemoryDiagnosticObserver]
	// powerReport points at the owning Service's observer atomic; nil in bare timer fixtures.
	// It is read lock-free, and callbacks run only after t.access has been released.
	powerReport *atomic.Pointer[powerReportHooks]
	// memoryDiagnosticReboundWatch is the read-only post-retest rebound tracker. It is only
	// touched under t.access and has no effect on any scheduling decision.
	memoryDiagnosticReboundWatch memoryDiagnosticReboundWatch
	// General action-to-next-poll rebound tracking, separate from the director receipt retest
	// tracker above. touched under t.access; pending action completion is an atomic handoff from
	// the executor after it releases the policy lock.
	memoryDiagnosticActionReboundWatch memoryDiagnosticReboundWatch
	pendingActionRebound               atomic.Pointer[memoryDiagnosticActionBaseline]
	memoryDiagnosticCurrentAction      atomic.Value
	memoryDiagnosticReclaimSeq         atomic.Uint64
	// memoryDiagnosticInstanceID is allocated on first use for timers that never enter the
	// NetworkExtension memory-director path (for example the Windows memory_limit policy). Such
	// a timer never gets a memoryDirectorInstanceID; without a separate timer identity every
	// reload would reuse i000000-000001 and two distinct actions would share one actionId.
	memoryDiagnosticInstanceID atomic.Uint64
	// memoryDirectorCrisisCompletedAt is diagnostic-only completion time used for the rebound
	// report's SinceCompletion; it does not participate in any gate.
	memoryDirectorCrisisCompletedAt time.Time
	// reclaimClaim is the shared resourceguard claim between this executor and the guard's
	// synchronous shed hooks. It is set by Service.startTimer (and ensured by Service's explicit
	// close-all request entry for manually wired fixtures); nil keeps old/no-guard behaviour.
	reclaimClaim atomic.Pointer[resourceguard.ReclaimClaim]
	// now is the clock the idle cadence and the recorded timestamps read. Nil means time.Now. It is
	// the same seam guard.useClock provides for admission, and it exists for the same reason: a
	// cooldown of 30 s must be provable over a simulated minute rather than slept through. Tests
	// install it before the timer starts, which is why it is read without the lock.
	now func() time.Time

	// pressureCallbacks tracks every accepted poll, pressure callback and queued/in-flight reclaim
	// action.
	//
	// # Why a WaitGroup is needed at all
	//
	// Checking `t.timer != nil` under the lock is necessary but NOT sufficient. Work that has
	// passed the check releases the lock before doing anything slow, precisely so a long
	// FreeOSMemory does not stall Close. Without something to join on, Close can return while that
	// work is still going to publish a pressure state or touch the network:
	//
	//	poll:  active check passes, decision taken, unlock
	//	Close: timer = nil, pressure = None, Close RETURNS
	//	poll:  publishes Warning / trims / resets the network
	//
	// The active check bounds WHEN the work starts; the barrier bounds when it has FINISHED.
	//
	// # Why this ordering cannot race
	//
	// Every Add happens while t.access is held and only after the active check has passed, and
	// stop() sets timer = nil and reclaimStopped while holding the same lock before it Waits. So:
	//
	//   - work that entered before stop() took the lock has already Added, and Wait observes it;
	//   - work that enters after sees timer == nil (or stopped) and never Adds, so it cannot be
	//     missed.
	//
	// There is no window in which Add can happen after Wait has decided the count is zero, which is
	// the WaitGroup contract stop() relies on.
	pressureCallbacks sync.WaitGroup

	// The reclaim executor. It exists so the three sources - idle opportunity, crisis threshold,
	// Darwin pressure - share one destructive authority instead of racing each other through
	// releaseAccess. Polls only observe and queue; the worker performs. Crisis outranks pressure,
	// pressure outranks idle, and a more urgent pending request replaces a less urgent one so a
	// burst of notifications cannot build a queue of stale resets.
	reclaimWake    chan struct{}
	reclaimStop    chan struct{}
	reclaimExited  chan struct{}
	reclaimStarted bool
	reclaimStopped bool
	// memoryFuseClaimed is the irreversible iOS NetworkExtension physical-footprint
	// safety fuse. It is set once under access; no sample can clear it.
	memoryFuseClaimed bool
	// Optional generation-bound native reporter bound before the timer starts.
	memoryFuseReporter   adapter.IOSMemoryFusePlatformReporter
	memoryFuseGeneration uint64
	// Immutable policy snapshot published atomically by the poll/start writer.
	// Reclaim executors read it without taking access, so dynamic capability
	// changes never race or mix the ladder, cadence and GC floor.
	iosMemoryFusePolicy atomic.Pointer[iosMemoryFusePolicySnapshot]
	// Separate cheap Triggered sampler. Its token invalidates a firing callback
	// across stop/claim/rearm; it is never the regular poll timer.
	memoryFuseTickTimer *time.Timer
	memoryFuseTickToken uint64
	reclaimStopOnce     sync.Once
	pendingReclaim      *reclaimRequest
	inFlightReclaim     reclaimKind
	// inFlightDirectorOrdinary marks the current reclaimDirector action as the ordinary
	// layered candidate itself. It is set/cleared under t.access with inFlightReclaim so the
	// pending-evidence predicate can distinguish own ordinary busy (must not retain/record the
	// action's own release as a new drop) from an independent DNS/TUN/Flow Director action.
	inFlightDirectorOrdinary bool
	idleInFlight             bool
	pressureInFlight         bool
	crisisInFlight           bool

	// postCloseRequested is the explicit close-all intent: one flag, not a queue. Repeated clicks,
	// a busy executor, a running pass and the ordinary idle cooldown all merge into the same
	// pending pass; it is cleared only when that pass actually runs or the lifecycle stops.
	//
	// postCloseInFlight is set by the executor while the pass is running (not merely queued). It is
	// NOT what absorbs a click: a pass that is already running may have walked L1/L2 before the
	// click's connections finished their teardown, so the click must still arm a recheck (see
	// requestPostCloseReclaim). It only tells submitPostCloseLocked that the executor is busy.
	postCloseRequested         bool
	postCloseInFlight          bool
	postCloseRequestedFollowUp bool
	// postCloseRequestedParties holds every CloseAll operation whose request has been merged into
	// the next shared pass. A later empty click must not erase an earlier operation's own batch.
	postCloseRequestedParties []*postCloseBatchParty
	// postCloseFollowUpUsed stores operationIDs that already spent their one late-return
	// follow-up. It is a set, not one last name: overlapping CloseAll operations have their
	// own independent at-most-once debt and may resolve out of order. A tombstone is kept only
	// while another live field still names the operation (requested/observed/continuation party
	// or its bounded late observation); when the last obligation is gone, the ID is forgotten.
	postCloseFollowUpUsed map[string]struct{}
	// postCloseLateObservations holds the outstanding batches of FIRST passes that started
	// while owners were still active. A newer CloseAll request must not erase an older entry:
	// an empty second CloseAll has no new owners but the first close can still be owed its one
	// follow-up when its captured batch converges within that entry's own window. stop clears
	// the whole list; expiry drops only the expired entry.
	postCloseLateObservations []postCloseLateObservation
	// postCloseObservedParties is written at the final completion of the explicit layer runner
	// (including a continuation resumed inside a crisis pass) and consumed just after the
	// executor clears its inFlight flag. The pass cannot arm while it itself is still inFlight.
	postCloseObservedParties []*postCloseBatchParty
	// postCloseRequestedOperationID is the latest NON-EMPTY operation identity among merged clicks.\r
	// It is written under access with postCloseRequested and cleared by the pass that consumes it.
	postCloseRequestedOperationID string
	// operationID is the operation the RUNNING post-close pass belongs to. It is written and read
	// only on the executor goroutine, which is also what lets a resumed continuation keep the
	// identity of the request that asked for it.
	operationID string
	// postCloseEligibleAt is the SHORT GRACE before the pass may measure what the close left behind.
	// The manager CloseAll calls return after the sockets are closed, but their Go objects become
	// unreachable asynchronously, so a pass in the same instant would collect a heap that still
	// looks live. One sampling floor (100 ms in the canonical NetworkExtension policy) is used
	// rather than a new timer: the request re-arms the timer this instance already owns, and the
	// poll refuses to consume the request before this instant, so a poll that was already in flight
	// cannot shrink the grace to zero.
	postCloseEligibleAt time.Time
	// postCloseLastPassAt is the cost throttle BASE: the instant the last explicit pass STARTED. A
	// new request is never refused because of it - that would drop the only pass able to cover a
	// second close batch - the next pass simply may not start until defaultReleaseInterval has
	// elapsed. The interval is the one the ordinary idle path uses between releases, so repeated
	// taps still cannot turn the button into a GC loop. It is deliberately NOT the idle cooldown:
	// that cooldown is what the explicit pass is allowed to bypass, and mixing the two would make
	// a post-close pass inside a low-yield cooldown wait 30 s like an automatic one.
	postCloseLastPassAt time.Time
	// postCloseResume is the part of an explicit pass that is still owed after a queued crisis (or a
	// stop) ended it at a layer boundary. A crisis outranks the pass, but it does not own the pass'
	// remaining layers: the crisis pass either covers them with its destructive reset (a reset
	// flushes the cache, retires the reusable pools and forces a GC) or revokes itself, in which case
	// this continuation runs from inside that pass and completes exactly the layers that had not
	// executed. It is nil unless a boundary was reached; stop() drops it with the queued work.
	postCloseResume *postCloseContinuation
	// holdPostCloseHook, when set, runs inside holdPostCloseContinuation after the boundary has
	// decided to hand the remaining layers over and BEFORE the handoff takes access. It is the
	// test seam for the stop/handoff race: a test parks the worker in exactly the window between
	// "the boundary saw a live timer" and "the write-back takes the lock", stops the timer, and
	// then lets the write-back run. It is nil in production, like the cleanup and executor seams.
	holdPostCloseHook func()
	// lastAppliedObservation is the newest observation sequence whose state has been applied.
	// Polls read their sample before taking the lock, so two of them can finish reading out of
	// order on a Go scheduler that delays one goroutine. Applying the older one last would move the
	// state machine backwards - and could re-arm crisis - from a sample that predates the one
	// already applied. See observationSeq.
	lastAppliedObservation uint64
	observationSeq         atomic.Uint64
	// urgentPollSeq is the highest observation sequence already issued when the latest
	// event-driven urgent recheck was requested. A poll at or below this watermark started
	// before that event: its sample may not consume the event's pending pressure baseline or
	// one-shot cadence reset, and its ordinary re-arm may not postpone the event's earlier
	// minInterval wake. Protected by t.access.
	urgentPollSeq uint64
	// urgentRecheckAt is the earliest still-owed event-driven recheck deadline. Repeated events
	// coalesce onto the earliest future deadline instead of postponing it. It is cleared only
	// when a poll whose sequence is strictly newer than urgentPollSeq applies. Protected by
	// t.access.
	urgentRecheckAt time.Time
	// pendingPressureBaselineSeq is the observationSeq watermark captured by the pressure
	// notification that set pendingPressureBaseline. Only a poll started strictly after this
	// watermark may use its sample as the notification's growth baseline. Protected by t.access.
	pendingPressureBaselineSeq uint64

	// cleanupHook, when set, runs at the start of the destructive cleanup. Tests use it to
	// hold a callback inside the barrier deterministically instead of racing goroutines and
	// hoping to hit the interleaving.
	cleanupHook func()
	// afterDecisionHook, when set, runs after poll has published its decision and released the
	// lock, before telemetry and before any queued reclaim. It exists so a test can hold a poll in
	// the post-decision window and prove that stop() now joins on it and that the pressure state
	// was published while the poll still owned the lifecycle lock. Nil in production, where it
	// costs one predictable branch per sample.
	afterDecisionHook func()
	// afterSampleHook is a test-only pause point immediately after readSample, before the
	// lazy detailed-observation precheck and before t.access. It lets the stale-sample fence
	// test park a poll after its sample was read without relying on a DNS/TUN owner callback
	// that the lazy gate may legitimately skip. Nil in production.
	afterSampleHook func()
	// publishPressure, when set by the Service, runs while poll still owns the lifecycle lock,
	// immediately after the pressure atom for THIS observation was stored. It publishes the
	// observation's level/valid into the BudgetAuthority. It must be a pure ledger update (no
	// owner callbacks, no shed hooks); keeping it inside the lock makes snapshot Version order
	// equal to poll order, so a delayed older poll cannot publish a stale level over a newer one.
	// Installed only by startTimer and nil in bare timer fixtures.
	publishPressure func(sample memorySample, state pressureState)
	// beginCrisisShedCover/finishCrisisShedCover are the authority-mode Service wiring for the
	// Critical-edge shed arbitration. Poll arms the Guard's one-edge cover before publishing the
	// Critical snapshot; runReclaim finishes it after releasing the shared claim with whether the
	// crisis actually reached its network reset. nil for legacy guards and bare timer fixtures.
	beginCrisisShedCover  func()
	finishCrisisShedCover func(covered bool)
	// cancelCrisisShedCover is terminal fuse withdrawal for the same edge: it
	// cancels not-yet-started Guard idle-owner hooks while coverage completion
	// and shared-claim release retain their normal unwind.
	cancelCrisisShedCover func()
	// beforeCrisisClaimHook is a test-only pause point called at the start of runReclaim for a
	// crisis request, before the shared claim is acquired. Nil in production.
	beforeCrisisClaimHook func()
	// beforeReclaimActionHook is a test-only pause point called after the shared reclaim
	// claim is acquired and the initial stop check passed, immediately before any
	// notification or destructive dispatch. A fuse claim made while parked is rechecked
	// after it returns; nil in production.
	beforeReclaimActionHook func(reclaimKind)
	// beforeReclaimClaimHook is a test-only pause point called by reclaimLoop after wake and
	// before it takes pendingReclaim. The caller must clear the field before returning (under
	// t.access); it holds the single executor off a just-queued request while a higher-priority
	// callback deterministically supersedes that still-pending request. Nil in production.
	beforeReclaimClaimHook func()
	// publishCriticalPressure, when set by startTimer in authority mode, is the one publication
	// entry for the reclaim/crisis path that marks the process Critical without a poll sample
	// (releaseMemoryCollecting). It runs under t.access at the same boundary as publishPressure,
	// shares the Service's BudgetAuthority publication helper, and returns the resulting Version.
	// If the snapshot is already Critical the Service returns its Version without publishing a
	// new observation (the atom already agrees with the policy). nil in legacy/bare timer fixtures.
	publishCriticalPressure func() resourceguard.BudgetVersion
	// stopAuthorization closes this instance's new budget authorization before stop waits for an
	// already-claimed action. Service wires it to Authority.Stop. It is called under t.access,
	// the same lock order poll's publishBudget uses (timer.access -> Authority.mu); Stop is
	// terminal for new Reserve/Commit but old committed tickets may still Release.
	stopAuthorization func()
	// afterPressurePublished, when set by the Service, advances the admission guard immediately
	// after the poll released its lock and Publish (if any) has installed this observation's
	// snapshot. Without it a read-only Guard.Level consumer could stay on the previous applied
	// plan until the next expensive Acquire. Runs after t.access is released so the guard's shed
	// hooks never take the timer lock; installed only by startTimer and nil in fixtures.
	afterPressurePublished func()
	// sampleFunc overrides the process sample in tests. Nil means readMemorySample.
	sampleFunc func() memorySample

	// Sustained-high MemoryDirector wiring. The DNS cache was the first holder; Flow observations
	// and the dynamically discovered TUN owner are independent optional capabilities. All state
	// fields are read and written under access. Callbacks are installed once before the timer
	// starts (Service.startTimer, or a test fixture) so poll/executor can call the owner without a
	// second lock. An absent DNS capability does not disable Flow or TUN candidates, and when no
	// director provider is wired the existing timer behaviour is unchanged. Every disabled
	// diagnostic capability adds no candidate and no synthetic zero resource reading.
	memoryDirector                  MemoryDirectorPlanner
	memoryDirectorDNSTrim           func(int64) adapter.MemoryCacheTrimReceipt
	memoryDirectorDNSTrimGeneration func(int64, uint64, uint64) adapter.MemoryCacheTrimReceipt
	memoryDirectorDNSStats          func() adapter.MemoryCacheStats
	memoryDirectorDNSRestore        func() adapter.MemoryCacheTrimReceipt
	// Permit-aware DNS execution contract (M15dns): publish/revoke are lock-free owner atomics,
	// Trim/RestoreWithPermit carry the same permit the scheduler published. Optional: nil on
	// legacy/custom holders and older fixtures, which keep using the callbacks above.
	memoryDirectorDNSPublishPermit func(adapter.MemoryCacheExecutionPermit)
	memoryDirectorDNSRevokePermit  func()
	memoryDirectorDNSTrimPermit    func(int64, adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt
	memoryDirectorDNSRestorePermit func(adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt
	// memoryDirectorDNSGate is the shared atomic authorization slot written DIRECTLY under
	// t.access by memoryDirectorRefreshPermitLocked (and revoked under t.access by stop). The
	// publish/revoke callbacks after the unlock are only notifications; a delayed callback can no
	// longer let an owner claim an old permit after this timer changed permission.
	memoryDirectorDNSGate *adapter.MemoryCacheExecutionGate
	// M15 flow holder: optional FlowReclaimer + FlowPermitReclaimer installed on the real
	// connection manager. Snapshot funcs are read-only and are called before t.access; the
	// FlowRetirePermitGate, when provided, is the lock-free shared authorization state: the
	// scheduler updates it synchronously under t.access before releasing the lock, and the owner
	// claims it inside its own m.access critical section. Callback-only legacy wiring is also
	// invoked (lock-free owner atomics) BEFORE t.access is released; RetireFlowWithPermit is the
	// owner-lock claim and runs only outside t.access. No owner data lock is taken under t.access.
	memoryDirectorFlowObservations func() []adapter.FlowObservation
	memoryDirectorFlowSummary      func() adapter.FlowReclaimSummary
	// memoryDirectorCarrierStates is the optional all-state carrier-owner lifecycle ledger
	// (adapter.CarrierLeaseObserver through the outbound manager). It is sampled with the
	// flow snapshot only; nil means no owner evidence (never treat absence as exit).
	memoryDirectorCarrierStates      func() []MemoryDirectorCarrierState
	memoryDirectorFlowPublishPermit  func(adapter.FlowRetirePermit)
	memoryDirectorFlowRevokePermit   func()
	memoryDirectorFlowRetirePermit   func(uint64, uint64, adapter.FlowRetirePermit) adapter.FlowRetireReceipt
	memoryDirectorFlowPermitGate     *adapter.FlowRetirePermitGate
	memoryDirectorFlowPermit         adapter.FlowRetirePermit
	memoryDirectorFlowPermitValid    bool
	memoryDirectorFlowPermitDirty    bool
	memoryDirectorHaveFlowGeneration bool
	memoryDirectorFlowOwner          uint64
	memoryDirectorFlowGeneration     uint64
	// TUN holder: a dynamic source resolves the current production Inbound owner each poll (the
	// Service may start before the TUN exists). The binding behind these callbacks invalidates the
	// old permit if the concrete owner/generation changes or availability is lost. Observation
	// runs before taking t.access; Publish/Revoke are lock-free owner atomics called before
	// releasing it; the actual Trim owner/engine call runs only outside it.
	memoryDirectorTUNObservation   func() adapter.TUNMemoryObservation
	memoryDirectorTUNPublishPermit func(adapter.TUNMemoryExecutionPermit)
	memoryDirectorTUNRevokePermit  func()
	memoryDirectorTUNTrimPermit    func(uint64, adapter.TUNMemoryExecutionPermit) adapter.TUNMemoryTrimResult
	// CancelTUNMemoryTrim is the optional wake/handoff for an in-flight receipt wait. Grants are
	// still Publish/Revoke only; cancellation is not engine rollback and does not free the owner's
	// outstanding conflict. Called after t.access is unlocked.
	memoryDirectorTUNCancelPermit       func(uint64, adapter.TUNMemoryExecutionPermit) bool
	memoryDirectorTUNCancelPending      adapter.TUNMemoryExecutionPermit
	memoryDirectorTUNCancelPendingValid bool
	// memoryDirectorTUNReleaseGate clears the read-growth gate a Critical-pressure TUN trim
	// closed, once pressure has left Triggered or the timer stops. It is an owner call (the
	// owner takes its lock and checks the generation), so it runs only after t.access is
	// unlocked. A release naming a retired generation is refused and cannot unfreeze a
	// successor TUN handle.
	memoryDirectorTUNReleaseGate func(uint64) bool
	// memoryDirectorTUNAwaitDone is non-nil while an accepted TUN trim owner call is still
	// waiting for its receipt (including a detached wait that no longer occupies the single
	// reclaim executor). Completion is delivered back through finishMemoryDirectorTUNTrim;
	// stop joins it through the existing pressureCallbacks waitgroup.
	memoryDirectorTUNAwaitDone   chan struct{}
	memoryDirectorTUNPermit      adapter.TUNMemoryExecutionPermit
	memoryDirectorTUNPermitValid bool
	memoryDirectorTUNPermitDirty bool
	// memoryDirectorTUNPermitReady is closed after the just-queued TUN action's permit has been
	// published synchronously under the scheduler boundary and t.access has been released. The
	// executor waits for it before the Trim claim, closing the ordinary action-selected ordering.
	memoryDirectorTUNPermitReady     chan struct{}
	memoryDirectorHaveTUNGeneration  bool
	memoryDirectorTUNGeneration      uint64
	memoryDirectorTUNLastObservation adapter.TUNMemoryObservation
	// Optional Apple Swift PacketFlow receiver (CommandServer optional bridge). State is guarded
	// by t.access; only the host Apply/Retire call runs outside it. Generation belongs to this
	// scheduler instance and Version is strict within it. DeliveredVersion advances only when a
	// receipt names the exact request; failure leaves it behind for a newer-version retry.
	memoryDirectorApplePolicyLink             adapter.PacketFlowMemoryControl
	memoryDirectorApplePolicyGeneration       uint64
	memoryDirectorApplePolicyVersion          uint64
	memoryDirectorApplePolicyDeliveredVersion uint64
	memoryDirectorApplePolicyDesired          memoryDirectorApplePolicyDesired
	memoryDirectorApplePolicyHaveDesired      bool
	memoryDirectorApplePolicyLastOperation    string
	memoryDirectorApplePolicyLastOutcome      adapter.PacketFlowMemoryApplyOutcome
	// memoryDirectorApplePolicyLastOutcomeVersion is the request version whose receipt was
	// admitted as the current adjudication row. A late receipt from an older (or already
	// accepted) version cannot overwrite it or DeliveredVersion.
	memoryDirectorApplePolicyLastOutcomeVersion uint64
	memoryDirectorApplePolicyHasOutcome         bool
	memoryDirectorApplePolicyRetired            bool
	memoryDirectorInstanceID                    uint64
	// memoryDirectorLifecycleGeneration is the Service lifecycle/Authority generation that
	// owns this timer; it is copied into the additive MemoryDirector trace metadata. It is
	// separate from memoryDirectorInstanceID (timer identity) and the synthetic resource
	// Generation carried by the planner.
	memoryDirectorLifecycleGeneration  uint64
	memoryDirectorPermit               adapter.MemoryCacheExecutionPermit
	memoryDirectorPermitValid          bool
	memoryDirectorPermitDirty          bool
	memoryDirectorReceipts             []MemoryDirectorReceipt
	memoryDirectorHaveDNSGeneration    bool
	memoryDirectorDNSGeneration        uint64
	memoryDirectorDNSPolicyGeneration  uint64
	memoryDirectorDNSNetworkGeneration uint64
	memoryDirectorBudgetVersion        resourceguard.BudgetVersion
	memoryDirectorIdleCooldown         time.Time
	// ordinaryEvidence* is the Director-owned drop/shrink evidence retained when the
	// observation baselines (lastUsage/lastGoroutines/lastConnections) were already advanced
	// but the ordinary candidate could not be selected yet (gate closed, executor busy, or an
	// independent Director candidate ran first). It is separate from those observation
	// baselines so one drop is never re-detected by the baseline comparison, while a still
	// unconsumed opportunity can be offered once the existing gate/planner limits allow it.
	// Generation/policy/budget identify what the evidence was observed under; mismatch or
	// explicit invalidation (ordinary selection, planner rejection, crisis/pressure/post-close,
	// zeroIdle/quiet, stop, cooldown/resume invalidity) clears it. This is tiny state on the
	// existing timer, not a new manager/queue.
	ordinaryEvidencePending       bool
	ordinaryEvidenceThisPoll      bool
	ordinaryEvidenceGeneration    uint64
	ordinaryEvidencePolicyVersion uint64
	ordinaryEvidenceBudgetEpoch   uint64
	ordinaryEvidenceObservedAt    time.Time
	ordinaryEvidenceUsage         uint64
	ordinaryEvidenceConnections   int
	ordinaryEvidenceGoroutines    int
	// memoryDirectorOrdinaryCostRankOverride is a test-only ordering seam (nil in production):
	// it lets deterministic tests put the ordinary candidate above/below another eligible
	// candidate without changing the production cost policy or thresholds.
	memoryDirectorOrdinaryCostRankOverride *int
	// memoryDirectorCrisis* is the crisis-rebound evidence for the current Triggered episode
	// (JJB-TF-MEM-03/IOS-REBOUND). All fields are guarded by t.access.
	//
	// A completed crisis pass (reclaimCrisis) leaves the old ordinary idle cooldown in
	// idleCooldownUntil for the legacy idle ladder, and records the Director's own crisis
	// cooldown in memoryDirectorCrisisCooldownUntil. The legacy idle low-yield pass may renew
	// idleCooldownUntil later; the Director gate reads only its crisis field, so an ordinary
	// idle pass cannot keep sealing independent Director candidates. The crisis cooldown still
	// applies when the same instance observes a NEW measured worsening after the action. The baseline is the measured sample
	// that submitted the crisis; a later valid sample at least defaultIdleBenefitFloor above
	// that baseline, or above the previous valid sample, is substantive evidence under the
	// timer's existing idle-benefit floor. A byte of drift, a repeated old sample or a
	// temporary admission band alone never changes this state. The comparison is recomputed
	// only while the latch is unset; once a fresh post-completion sample establishes it the
	// latch is retained through release-interval waits and executor/pressure occupancy, and is
	// consumed only by a real owner result or timeout. Leaving Triggered or submitting a new
	// crisis clears it.
	memoryDirectorCrisisBaselineValid bool
	memoryDirectorCrisisBaselineUsage uint64
	memoryDirectorCrisisLastUsage     uint64
	memoryDirectorCrisisCompleted     bool
	// memoryDirectorCrisisCompletedSeq is the observation sequence allocated when the crisis
	// completion was published under t.access (after Completed was set). A poll whose own
	// sequence is at or below this watermark allocated its sequence before completion, so its
	// sample may have been read while the crisis was still executing; it is NOT post-action
	// evidence. Only a strictly newer observation may feed the rebound baseline.
	memoryDirectorCrisisCompletedSeq uint64
	// memoryDirectorCrisisRebound is the retained new-evidence latch (see the helper below).
	memoryDirectorCrisisRebound       bool
	memoryDirectorCrisisCooldownUntil time.Time
	memoryDirectorRestoreRetryAt      time.Time
	// memoryDirectorDNSRestoreOwed and memoryDirectorTUNFreezeOwed are tiny carry-over bits
	// that make the lazy observation gate safe while poll() skips the detailed owner reads:
	//   - DNS restore is an exit-time obligation. Once a sampled ledger shows Limit<Configured,
	//     the bit stays set until a sampled ledger shows Configured again, so an Armed poll still
	//     asks for the stats needed to queue the existing restore after a busy/failed attempt.
	//   - A successful Critical TUN trim applies FreezeReadGrowth in the same directive. The bit
	//     keeps OBSERVATION of the TUN owner needed when pressure later leaves Triggered, so the
	//     existing generation-checked ReleasePressureGate still runs. It clears only after that
	//     release succeeds outside t.access.
	memoryDirectorDNSRestoreOwed bool
	memoryDirectorTUNFreezeOwed  bool
	// memoryDirectorTUNFreezeSerial distinguishes a release that completed after a newer trim
	// re-froze the same owner; only the serial captured under t.access may clear the owed bit.
	memoryDirectorTUNFreezeSerial uint64
	memoryDirectorLastDecision    MemoryDirectorDecision
	memoryDirectorLastRecorded    MemoryDirectorDecision
	memoryDirectorDecisions       [memoryDirectorDecisionHistorySize]MemoryDirectorDecision
	memoryDirectorDecisionNext    int
	memoryDirectorDecisionCount   uint64
	memoryDirectorEvents          [memoryDirectorEventHistorySize]memoryDirectorEvent
	memoryDirectorEventNext       int
	memoryDirectorEventCount      uint64
	// memoryDirectorFlowReturns tracks the real copy-owner batch and disposal handle returned by
	// an accepted FlowRetireWithPermit. Its terminal completion/timeout is tied to the same
	// ActionID as the planner receipt and the legacy powerreport reclaim event.
	memoryDirectorFlowReturns []*memoryDirectorFlowReturn
	// memoryDirectorPendingReclaimRecords are flow-return terminal records waiting to be handed
	// to the legacy reclaim observer after t.access is released by poll.
	memoryDirectorPendingReclaimRecords []reclaimActionRecord
	// memoryDirectorBeforeEffectHook, when set by a test, runs in runDirectorReclaim after
	// the selected action passed its preliminary checks and the owner call is next. It is
	// read under t.access with the other decision state; nil in production.
	memoryDirectorBeforeEffectHook func()
	// memoryDirectorAfterUnlockBeforeFlowPermitHook, when set by a test, runs in poll after
	// t.access is released and before the legacy flow-permit callback block. It lets the test
	// park the scheduler at the old late-publication window while the shared gate (if wired) has
	// already been updated synchronously inside t.access. nil in production.
	memoryDirectorAfterUnlockBeforeFlowPermitHook func()

	lastGoroutines  int
	lastConnections int
	lastGCCycles    uint64
	lastRelease     time.Time
	// lastRegularSample/At are the previous valid observation for the regular polling backoff.
	// They are only scheduling evidence (not reclaim evidence) and never cross a reload.
	lastRegularSample    memorySample
	lastRegularSampleAt  time.Time
	hasLastRegularSample bool
	// regularCadenceReset is set by an event-driven immediate recheck (CloseAll, pressure,
	// action completion). The urgent recheck itself runs at minInterval; its resulting poll
	// restarts the regular ramp at regularMinInterval instead of inheriting an old 8 s age.
	regularCadenceReset atomic.Bool
	// quietReleaseAt and quietBaselineConnections are the quiet phase's own latch.
	//
	// The quiet phase exists for the band BELOW the resume line, where the ordinary ladder never
	// runs: a process sitting below its policy's resume line can still hold free Go heap spans
	// the runtime has not returned. Its trigger is the runtime's own figure, which is not a
	// measurement of what a collection would buy, so the phase needs a second bound that the
	// ordinary cooldown cannot give: ONE release per quiet period. "The period ended" is defined by
	// the observation that traffic came back above the connection count it ran at, not by a timer -
	// a timer would turn a process that stays quiet all night into a collector loop.
	quietReleaseAt           time.Time
	quietBaselineConnections int
	// Pressure-forced GC no-yield gate. A forced Go collection is the emergency response only
	// until its measured footprint outcome says it had nothing to do (less than the ordinary
	// idle benefit floor). At that point consecutive retries in the same unchanged high-pressure
	// episode are bounded by pressureGCMaxNoYield. The gate is re-evaluated when a poll observes
	// a genuinely different pressure band than the last confirmed valid-measurement band
	// (pressureGCLevel), a later valid footprint is a MEANINGFUL rise above this watermark (the
	// same 10% / 16-byte rise rule as the rest of the timer, not arbitrary jitter), a missing
	// sample gets its one bounded retry, a real collection runs for another obligation, or a
	// later pressure GC actually pays. Missing evidence never clears the strike ledger. These are
	// transient timer fields, not timerState: a new generation starts its own zero-valued gate
	// and reload never carries a stale suppression.
	pressureGCNoYield uint8
	// pressureGCLevel is the confirmed valid-measurement pressure band that anchors the current
	// no-yield gate. publishReclaimCriticalPressure writes Critical into t.state for admission,
	// but the next valid poll of the same 33 MiB sample legitimately returns Warning (Armed).
	// An unavailable poll keeps the last-safe Triggered admission band. Neither temporary band is
	// a real pressure baseline: a new gate anchors to pressureGCConfirmedLevel, and an existing
	// gate keeps its previous confirmed baseline through a missing retry. A real valid state
	// change still differs from this recorded baseline and reopens the gate.
	pressureGCLevel pressureState
	// pressureGCConfirmedLevel is the dedicated GC measurement band. It is updated only by a
	// valid (measured) footprint poll and advances from its OWN previous band through the same
	// threshold/hysteresis rule (nextStateFrom), never from the admission t.state that
	// notifyPressure writes Critical. Pressure publications and last-safe unmeasured bands never
	// update it. This is the stable reference a new no-yield gate is anchored to. It is also the
	// authorization band while t.state is Triggered only by a rate forecast or an unmeasured
	// pressure notification: those edges tighten warning/admission protection but cannot grant
	// destructive actions below the actual measured trigger.
	pressureGCConfirmedLevel pressureState
	// pressureGCWatermark is the confirmed high-water footprint for the current no-yield round.
	// It is a peak, not an execution-time reading: a lower before/after measurement in a later
	// retry outcome must not replace it (max is monotonic), and an observation that grants a new
	// retry quota after a meaningful new peak records that observed sample usage immediately.
	// Drops inside the same measured band retain it. It resets only with a genuine new round
	// (measurement band enters/exits Critical, a confirmed non-critical band drop, real gain,
	// explicit/other GC, or a new generation).
	pressureGCWatermark           uint64
	pressureGCMissingRetryUsed    uint8
	pressureGCMissingRetryPending bool
	pressureGCLastValidUsage      uint64
	// pressureGCRuntimeConsumed is the runtimeReclaimable reading already consumed by a
	// pressure-forced GC in this no-yield episode. The absolute reading being above the idle
	// floor is not fresh evidence by itself: a suppressed gate reopens only after the runtime
	// reading has grown by at least defaultIdleBenefitFloor (512 KiB) above this consumed
	// baseline. Sub-floor drift accumulates against the old baseline without being consumed or
	// resetting it. It is a monotonic high-water of consumption within one no-yield round: an
	// outcome (measured or unmeasured) that reads less must not refund previously consumed
	// pages, so the update is a max. It resets only with the rest of the gate (real gain, state
	// change, explicit obligation, new generation) so a new episode can respond again.
	pressureGCRuntimeConsumed uint64
	// crisisOwed is the crisis-disposition ledger, separate from the effective pressure state.
	// A system-pressure reclaim may legitimately raise the effective band to Triggered without a
	// threshold measurement; that tightens admission immediately but does NOT submit a crisis.
	// This flag records that the current Triggered episode still owes the measured crisis action.
	// A rate prediction that raises the effective state below the trigger uses the same debt:
	// it is an early warning/admission tier, not destructive authorization. Only a fresh valid
	// measurement at/above the trigger discharges it; until then destructive permissions use
	// pressureGCConfirmedLevel (the independent measured band), not the forecast t.state.
	// A later valid sample at or above the trigger consumes it with one crisis submission; a valid
	// sample that leaves Triggered clears it, and it never crosses a reload (it is outside
	// timerState like the other transient intent flags).
	crisisOwed bool
	timerState
}

func newAdaptiveTimer(logger log.ContextLogger, network adapter.NetworkManager, connections adapter.ConnectionManager, cacheFile adapter.CacheFile, recorder *Recorder, pressure *atomic.Uint32, config timerConfig) *adaptiveTimer {
	t := &adaptiveTimer{
		timerConfig: config,
		logger:      logger,
		network:     network,
		connections: connections,
		cacheFile:   cacheFile,
		recorder:    recorder,
		pressure:    pressure,
	}
	// The activity sequence is an optional capability, like the cache releaser below: a
	// manager that cannot answer it leaves the sustained-empty trigger out of the decision
	// completely (unknown is not zero) instead of inferring continuity from sampled counts.
	if activityCounter, isCounter := connections.(adapter.ConnectionActivityCounter); isCounter {
		t.connectionActivity = activityCounter.ConnectionActivitySequence
		t.connectionActivityBusy = activityCounter.ConnectionActivityBusy
	}
	// The cache layer is an optional capability: a manager that cannot answer it simply has no L1,
	// and the idle pass starts at the pool layer. The assertion is done once here rather than on
	// every release, which also means a fixture manager without the capability costs nothing.
	if network != nil {
		if cacheReleaser, isReleaser := any(network).(adapter.CacheMemoryReleaser); isReleaser {
			t.trimCaches = func(ctx context.Context) int {
				return cacheReleaser.TrimCaches(ctx)
			}
		}
		if config.policyMode == policyModeNetworkExtension {
			if poolReleaser, isReleaser := any(network).(adapter.IdlePoolReleaser); isReleaser {
				t.trimIdlePools = poolReleaser.TrimIdlePools
			}
		}
	}
	if config.policyMode == policyModeNetworkExtension {
		// The iOS NetworkExtension ladder is explicit (23/30/40): see policy.go. The generic
		// memory_limit mode below keeps the legacy budget-derived formula unchanged.
		t.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	} else if config.policyMode == policyModeMemoryLimit {
		t.limitThresholds = computeLimitThresholds(config.memoryLimit, config.safetyMargin)
	}
	if t.regularMinInterval <= 0 {
		t.regularMinInterval = t.minInterval
	}
	if t.regularMaxInterval <= 0 {
		t.regularMaxInterval = t.maxInterval
	}
	if t.regularMaxInterval < t.regularMinInterval {
		t.regularMaxInterval = t.regularMinInterval
	}
	return t
}

func (t *adaptiveTimer) start(carriedState *timerState) {
	t.access.Lock()
	defer t.access.Unlock()
	if t.timer != nil {
		return
	}
	// Event-driven recheck intent belongs to the old dispatch/lifecycle and never carries into
	// this start (including a reload carrying the observable timerState).
	t.urgentPollSeq = 0
	t.urgentRecheckAt = time.Time{}
	t.pendingPressureBaselineSeq = 0
	t.crisisOwed = false
	t.pressureGCNoYield = 0
	t.pressureGCLevel = pressureStateNormal
	t.pressureGCConfirmedLevel = pressureStateNormal
	t.pressureGCWatermark = 0
	t.pressureGCMissingRetryUsed = 0
	t.pressureGCMissingRetryPending = false
	t.pressureGCRuntimeConsumed = 0
	t.pressureGCLastValidUsage = 0
	if carriedState != nil {
		t.timerState = *carriedState
		// Keep the published band consistent with the carried state. A fresh timer's atom is
		// zero (None); without this the first reloaded poll (previous state already Triggered)
		// would skip the flow-observation sample although the offer gate can be open. The next
		// poll's normal t.pressure.Store below would have corrected it only after that poll.
		t.pressure.Store(uint32(t.state.memoryPressure()))
		t.regularCadenceReset.Store(false)
		t.timer = time.AfterFunc(t.regularMinInterval, t.poll)
		t.syncIOSMemoryFusePolicyLocked()
		t.syncIOSMemoryFuseTickLocked()
		return
	}
	t.startLocked()
}

func (t *adaptiveTimer) startLocked() {
	if t.timer != nil {
		return
	}
	t.state = pressureStateNormal
	t.forceMinInterval = false
	t.currentInterval = 0
	t.regularCadenceReset.Store(false)
	t.timer = time.AfterFunc(t.regularMinInterval, t.poll)
	t.syncIOSMemoryFusePolicyLocked()
	t.syncIOSMemoryFuseTickLocked()
}

// stoppedStateLocked is the state handed to the recorder (and possibly carried into the next
// instance by a reload).
//
// # Why transient intent does not cross a reload
//
// `forceMinInterval` and `pendingPressureBaseline` are not observations: they are "the next poll
// should do X" flags set by a pressure callback. A reload replaces the timer, and the callback that
// set the flag belonged to the old dispatch delivery - the queued action was dropped by stop() for
// exactly the same reason. Carrying the flag would make the new instance's first poll measure growth
// from a sample the old instance took (or treat an already-dropped notification as pending), which is
// the cross-instance state pollution this helper removes. The observable state and the sampling
// interval are the parts a reload legitimately carries.
func (t *adaptiveTimer) stoppedStateLocked() timerState {
	state := t.timerState
	state.forceMinInterval = false
	if state.pendingPressureBaseline {
		state.pendingPressureBaseline = false
		state.pressureBaseline = memorySample{}
		state.pressureBaselineTime = time.Time{}
	}
	// Triggered means "the reset for this episode has been handled". A queued crisis is dropped at
	// stop (above), so a reload must not inherit that claim for work that never ran: the new
	// instance would stay Triggered while the footprint is still above the trigger, and no edge
	// would ever fire again. Armed forces the next observation to re-decide; if the footprint is
	// still critical it escalates in one poll, and if it is not, it leaves the crisis band normally.
	if state.state == pressureStateTriggered {
		state.state = pressureStateArmed
	}
	return state
}

// stop halts the timer and WAITS for every accepted observation and destructive action to finish.
//
// # Why the wait is the point
//
// Setting timer = nil under the lock stops new observations from starting, but an observation that
// already passed its check is still publishing pressure, writing telemetry, or waiting in the
// reclaim queue - and a reclaim that already started is touching the network. If stop returned
// immediately, Service.Close could return while a torn-down instance still writes Warning/Critical
// or resets pools the next instance is about to use. Callers treat the return of stop as "nothing
// further will touch this service", and the barrier is what makes that true rather than likely.
//
// # What is dropped rather than waited for
//
// A request still QUEUED has not touched anything yet. Closing is exactly the moment not to start a
// network reset for a service that no longer exists, so pending requests are dropped (and their
// barrier tokens released). Only work that already started is waited for. This is the difference
// between "all in-flight destructive work completes" and "everything ever planned completes", and
// only the first is required for a safe Close.
//
// # Why the lock is released before Wait
//
// The work must be able to finish, and it does not need t.access to do so. Waiting while holding
// the lock would deadlock the moment a poll or the executor tried to acquire it, and would turn a
// slow FreeOSMemory into a stall for every other reader of the timer state.
func (t *adaptiveTimer) stop() timerState {
	var tunCancel func(uint64, adapter.TUNMemoryExecutionPermit) bool
	var tunCancelPermit adapter.TUNMemoryExecutionPermit
	var tunAwaitDone <-chan struct{}
	t.access.Lock()
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.stopIOSMemoryFuseTickLocked()
	t.reclaimStopped = true
	t.clearOrdinaryEvidenceLocked()
	// Stop is terminal for this timer/instance: the crisis-rebound latch must not survive as
	// reusable evidence in a late poll or be mistaken for a live grant by diagnostics. A
	// reload gets a new timer with zero-valued director state.
	t.memoryDirectorResetCrisisReboundLocked()
	// An armed explicit request has not touched anything yet. Closing is exactly the moment not to
	// start one for a lifecycle that is ending, so it is discarded with the queued requests. The
	// same goes for the layers a preempted pass handed to a crisis: there is no later pass to give
	// them to, and no owner may be touched after this point.
	t.postCloseRequested = false
	t.postCloseRequestedFollowUp = false
	t.postCloseRequestedParties = nil
	t.postCloseLateObservations = nil
	t.postCloseObservedParties = nil
	t.postCloseResume = nil
	t.postCloseFollowUpUsed = nil
	// Anything still queued is discarded before the wait: the service is closing, so starting a
	// trim or a reset now would be work for a lifecycle that has ended. In-flight work is joined
	// below.
	t.dropPendingReclaimLocked()
	// Close all new-authorization sources and withdraw every unclaimed permission while t.access
	// is still held, BEFORE the wait below. A parked action that already passed its last timer
	// check can only lose the permit claim if revoke wins first; doing this after the wait let
	// the old action claim a still-valid TUN/Flow/DNS permit.
	if t.stopAuthorization != nil {
		t.stopAuthorization()
	}
	if t.memoryDirectorDNSGate != nil {
		// Stop withdraws the gate at the state boundary, while t.access is still held; it is a
		// lock-free atomic store, never an owner call. The callback after the unlock below is
		// only a redundant notification for callback-only/legacy wiring.
		t.memoryDirectorDNSGate.Revoke()
	}
	if t.memoryDirectorFlowPermitGate != nil {
		t.memoryDirectorFlowPermitGate.Revoke()
	}
	// TUN's permit is the owner handle's lock-free atomic (the same revoke poll calls under
	// t.access). It only exchanges an atomic pointer: no owner data/engine lock is taken here.
	if t.memoryDirectorTUNRevokePermit != nil {
		t.memoryDirectorTUNRevokePermit()
	}
	// Revoke above withdraws new authorization; it deliberately does not roll back a trim that
	// already claimed its permit. If that claimed action is still waiting for its engine receipt,
	// wake its bounded wait before joining the executor. The owner retains outstanding conflict.
	tunCancel = t.memoryDirectorTUNCancelPermit
	tunCancelPermit = t.memoryDirectorTUNPermit
	tunAwaitDone = t.memoryDirectorTUNAwaitDone
	t.memoryDirectorTUNCancelPendingValid = false
	// Stop is terminal: an already-claimed action may still finish its owner call, but neither
	// its completion path nor any late helper may republish an old-instance grant. The refresh
	// helpers also refuse to run once reclaimStopped is set; clear the dirty flags so the
	// post-unlock callbacks cannot publish the withdrawn permits a second time.
	t.memoryDirectorPermitValid = false
	t.memoryDirectorPermitDirty = false
	t.memoryDirectorFlowPermitValid = false
	t.memoryDirectorFlowPermitDirty = false
	t.memoryDirectorTUNPermitValid = false
	t.memoryDirectorTUNPermitDirty = false
	executorStarted := t.reclaimStarted
	stopChannel := t.reclaimStop
	exitedChannel := t.reclaimExited
	tunGateRelease := uint64(0)
	if t.memoryDirectorTUNReleaseGate != nil {
		if observation := t.memoryDirectorTUNLastObservation; observation.Available && observation.Generation != 0 {
			tunGateRelease = observation.Generation
		}
	}
	state := t.stoppedStateLocked()
	t.access.Unlock()

	// Legacy callback-only wiring and the DNS owner's redundant permit mirror. Both callbacks
	// are lock-free owner atomics by their existing contracts; they run outside t.access and
	// still BEFORE the executor wait. The authoritative shared gates were revoked above.
	if t.memoryDirectorDNSRevokePermit != nil {
		t.memoryDirectorDNSRevokePermit()
	}
	if t.memoryDirectorFlowRevokePermit != nil {
		t.memoryDirectorFlowRevokePermit()
	}
	if tunCancel != nil && tunCancelPermit.PermissionVersion != 0 {
		if tunAwaitDone != nil {
			grace := time.NewTimer(memoryDirectorTUNStopReceiptGrace)
			select {
			case <-tunAwaitDone:
				// A normal claimed trim delivered its real receipt within the grace. Do not
				// replace that result with a cancellation.
			case <-grace.C:
				tunCancel(tunCancelPermit.PermissionVersion, tunCancelPermit)
			}
			grace.Stop()
		}
	}

	if executorStarted {
		t.reclaimStopOnce.Do(func() {
			close(stopChannel)
		})
	}

	// Everything that legitimately started before the lock was released finishes here. Nothing can
	// join the group after this point: a later poll sees timer == nil, a later callback sees the
	// stopped flag, and neither Adds.
	t.pressureCallbacks.Wait()

	if executorStarted {
		// The barrier proves the work is done; this proves the worker itself has left, so a reload
		// cannot accumulate one sleeping goroutine per instance.
		<-exitedChannel
	}
	if tunGateRelease != 0 {
		// Stop must not leave the owner frozen: pressure is no longer scheduled after this point.
		// The owner checks the generation, so a reloaded successor handle is never touched.
		t.memoryDirectorTUNReleaseGate(tunGateRelease)
	}

	return state
}

// poll observes one sample and decides what, if anything, to do about it.
//
// # What happens under the lock and what does not
//
// The state transition, the timer re-arm, the pressure publication and the queue decision are one
// critical section, because a stop() that ran between them could tear the instance's final
// published state. Telemetry and the destructive work run outside it: a recorder write and a
// ForceGC must not make every observer wait.
//
// # The barrier covers the whole poll, not just the destructive branch
//
// The previous version only joined pressureCallbacks when the poll was Triggered. A non-Triggered
// poll published pressure and wrote telemetry after unlocking with nothing joining on it, so
// Close could return and then an old poll rewrote None to Warning. Every accepted poll now Adds,
// and Dones after its telemetry.
func (t *adaptiveTimer) poll() {
	// The sequence is taken BEFORE the sample for the same reason a generation is captured before
	// an operation: two polls can read in either order, and the state machine must never apply an
	// older observation over a newer one. If this poll is overtaken, its sample is dropped rather
	// than moving the state backwards.
	observation := t.observationSeq.Add(1)
	sample := t.readSample()
	if t.claimIOSMemoryFuse(sample) {
		return
	}
	observedAt := t.clockNow()
	if hook := t.afterSampleHook; hook != nil {
		hook()
	}
	goroutines := runtime.NumGoroutine()
	var connections int
	if t.connections != nil {
		connections = t.connections.Count()
	}
	zeroIdleEligible := t.policyMode == policyModeNetworkExtension && t.connections != nil && t.connectionActivity != nil && t.connectionActivityBusy != nil
	var activity uint64
	var activityBusy bool
	if zeroIdleEligible {
		activity = t.connectionActivity()
		activityBusy = t.connectionActivityBusy()
	}
	// Detailed owner reads (DNS ledger, FlowObservations/FlowSummary, TUN observation) take
	// owner locks and can allocate. Poll first checks – under a brief timer lock – whether the
	// Director can actually offer or has an obligation that needs those snapshots; the reads
	// happen outside t.access exactly as before. A poll that cannot offer carries the
	// detailsSampled=false flag instead of mistaking a zero snapshot for an empty owner.
	detailPlan := t.memoryDirectorDetailNeeds(sample, observation)
	dnsNeeded, flowsNeeded, tunNeeded := detailPlan.dns, detailPlan.flows, detailPlan.tun
	var directorStats adapter.MemoryCacheStats
	var directorFlows []adapter.FlowObservation
	var directorFlowSummary adapter.FlowReclaimSummary
	var directorTUN adapter.TUNMemoryObservation
	// Read the owners' read-only snapshots BEFORE taking the timer lock: an owner call must
	// never run under t.access. Each snapshot is read only when memoryDirectorDetailNeeds said
	// this poll can use it (offer, receipt settlement, generation validation or an owed exit
	// obligation); the step's executor still re-reads them before the actual owner action.
	directorDNSStatsSampled := dnsNeeded && t.memoryDirectorDNSStats != nil
	if directorDNSStatsSampled {
		directorStats = t.memoryDirectorDNSStats()
	}
	directorFlowsSampled := flowsNeeded && t.memoryDirectorFlowObservations != nil
	if directorFlowsSampled {
		directorFlows = t.memoryDirectorFlowObservations()
		if t.memoryDirectorFlowSummary != nil {
			directorFlowSummary = t.memoryDirectorFlowSummary()
		}
	}
	directorTUNSampled := tunNeeded && t.memoryDirectorTUNObservation != nil
	if directorTUNSampled {
		directorTUN = t.memoryDirectorTUNObservation()
	}
	var directorCarrierStates []MemoryDirectorCarrierState
	directorCarrierStatesSampled := flowsNeeded && t.memoryDirectorCarrierStates != nil
	if directorCarrierStatesSampled {
		directorCarrierStates = t.memoryDirectorCarrierStates()
	}
	directorDetailsSampled := detailPlan.candidateReady &&
		(t.memoryDirectorDNSStats == nil || !detailPlan.dns || directorDNSStatsSampled) &&
		(t.memoryDirectorFlowObservations == nil || !detailPlan.flows || directorFlowsSampled) &&
		(t.memoryDirectorTUNObservation == nil || !detailPlan.tun || directorTUNSampled)

	t.access.Lock()
	if t.timer == nil || t.reclaimStopped {
		t.access.Unlock()
		return
	}
	if observation <= t.lastAppliedObservation {
		t.access.Unlock()
		return
	}
	// Reporter capability can be registered late or retired by a generation
	// change after start. Switch the full fixed ladder/cadence before this poll
	// evaluates thresholds, while dynamic cadence/GC helpers read the same gate.
	t.syncIOSMemoryFusePolicyLocked()
	t.lastAppliedObservation = observation
	// This observation was allocated before the latest urgent event: its sample cannot consume
	// that event's intent. Only a strictly newer poll may clear the pending urgent deadline.
	if observation > t.urgentPollSeq {
		t.urgentRecheckAt = time.Time{}
	}
	// From here on this poll is visible to stop(), including its telemetry below.
	t.pressureCallbacks.Add(1)

	if len(t.postCloseLateObservations) > 0 {
		now := t.clockNow()
		kept := t.postCloseLateObservations[:0]
		for _, observation := range t.postCloseLateObservations {
			if observation.batch == nil {
				continue
			}
			remaining := observation.batch.Remaining()
			expired := !now.Before(observation.windowUntil)
			if expired {
				// A batch that converges only after its own window is not admitted, and a stuck
				// batch is dropped; neither may keep the timer in a chase loop.
				continue
			}
			if remaining == 0 {
				if !t.postCloseRequested && !t.postCloseInFlight && !t.followUpUsedLocked(observation.operationID) {
					t.armPostCloseFollowUpLocked(observation.operationID)
					continue
				}
				// Stay owed while another pass owns the executor or a follow-up for this op could
				// not arm yet. It will be reconsidered on the next poll.
				kept = append(kept, observation)
				continue
			}
			kept = append(kept, observation)
		}
		t.postCloseLateObservations = kept
		t.prunePostCloseFollowUpUsedLocked()
	}

	if t.pendingPressureBaseline && observation > t.pendingPressureBaselineSeq {
		t.pressureBaseline = sample
		t.pressureBaselineTime = time.Now()
		t.pendingPressureBaseline = false
	}
	previousState := t.state
	previousPressure := tun.MemoryPressure(t.pressure.Load())
	t.state = t.nextState(sample)
	if t.state != pressureStateTriggered {
		t.crisisOwed = false
		t.memoryDirectorResetCrisisReboundLocked()
	}
	if t.state == pressureStateNormal {
		// A pre-event sample must not cancel a notification's one-shot fast recheck while the
		// notification is still waiting for its first post-event observation.
		if observation > t.urgentPollSeq {
			t.forceMinInterval = false
		}
		if !t.pressureBaselineTime.IsZero() && time.Since(t.pressureBaselineTime) > t.maxInterval {
			t.pressureBaselineTime = time.Time{}
		}
	}
	interval := t.intervalForStateForPoll(observation)
	t.armPollAfterObservationLocked(interval, observation)
	triggered := previousState != pressureStateTriggered && t.state == pressureStateTriggered
	// The rate prediction may escalate an armed (or normal) sample before the footprint itself
	// reaches the trigger. Keep that effective Triggered band for early warning and admission
	// protection, but it is NOT destructive authorization: until a fresh measured sample reaches
	// the actual trigger, the crisis debt remains owed and Director permissions stay on the
	// independent measured band. It must not fire AGAIN while already Triggered.
	if !t.measuredAtOrAboveTrigger(sample) && pressureGrowthRateTriggered(sample, t.pressureBaseline, previousState, triggered,
		t.pressureBaselineTime, t.memoryLimit, t.minInterval, interval, time.Now()) {
		triggered = true
		t.state = pressureStateTriggered
		// The trigger-level reset is still owed by this Triggered episode. A later valid
		// measurement at/above the trigger consumes it with exactly one crisis submission.
		t.crisisOwed = true
	}
	// v0.1.70 regular polling backoff. A fresh measured band increase, a meaningful usage rise
	// (existing 10%/16-byte rule), or a persistent rise that the existing growth-rate predictor
	// says is approaching the actual trigger shortens only the regular cadence. This never
	// clears an urgent recheck already scheduled at minInterval and never changes permissions.
	nowForCadence := time.Now()
	acceleration := previousState != t.state && t.state > previousState
	if !acceleration && t.hasLastRegularSample && !sample.footprintUnavailable && sample.usage > t.lastRegularSample.usage {
		acceleration = sample.usage-t.lastRegularSample.usage >= defaultIdleBenefitFloor ||
			hasMeaningfulRise(int(t.lastRegularSample.usage), int(sample.usage))
		triggerThreshold := t.effectiveThresholds().trigger
		if !acceleration && t.policyMode != policyModeAvailable && triggerThreshold > 0 && triggerThreshold > sample.usage {
			acceleration = pressureGrowthRateTriggered(sample, t.lastRegularSample, previousState, triggered,
				t.lastRegularSampleAt, triggerThreshold, t.minInterval, interval, nowForCadence)
		}
	}
	if acceleration && interval > t.regularMinInterval {
		t.currentInterval = t.regularMinInterval
		interval = t.currentInterval
		t.armPollAfterObservationLocked(interval, observation)
	}
	if !sample.footprintUnavailable && sample.usage > 0 {
		t.lastRegularSample = sample
		t.lastRegularSampleAt = nowForCadence
		t.hasLastRegularSample = true
	} else {
		t.hasLastRegularSample = false
	}
	t.notePressureGCObservationLocked(sample)
	state := t.state
	// Destructive authorization is separate from the effective warning band. While Triggered is
	// owed only by a rate forecast or an unmeasured system-pressure notification, this is the
	// independently measured band (Armed at 38 MiB for the NE ladder), so Critical-only Director
	// permission and executors cannot act on the forecast.
	authorizationState := t.pressureAuthorizationStateLocked()
	directorTriggered := triggered && authorizationState == pressureStateTriggered
	measuredTrigger := t.measuredAtOrAboveTrigger(sample)
	// stateEdge is only a state-machine entry that has already been authorized by a fresh valid
	// measurement at/above the actual trigger. A rate-only or pressure-notified Triggered state
	// carries crisisOwed instead and submits one crisis only when measuredTrigger becomes true.
	// This applies to every policy's actual trigger (memory_limit's computed trigger, available
	// mode's available trigger); the 35 MiB NE exit line is never an authorization threshold.
	stateEdge := triggered && measuredTrigger
	crisisDue := stateEdge || (t.state == pressureStateTriggered && t.crisisOwed && measuredTrigger)
	// Authority-mode Critical-edge arbitration (M1): if this poll is about to submit a crisis,
	// arm the Guard's one-edge cover BEFORE the Critical snapshot is published. Guard.Advance
	// then defers its idle-owner shed until the executor reports the action outcome. A normal
	// crisis whose NetworkManager.ReleaseMemory reset ran reports covered=true (its reset owns
	// those same hooks); report-only / revoked crises report covered=false so the deferred hooks
	// run exactly once after the shared claim is released, instead of racing the report-only
	// executor for the claim and being lost.
	// Only a fresh MEASURED state edge that is actually submitting an authorized crisis arms this
	// one-edge cover. A forecast-only Triggered below the trigger is just warning/admission
	// protection: it does not arm a cover, so Guard's Critical transition runs its normal
	// early idle-owner shed once. That uses no deferred ownership from a future poll (which would
	// never see triggered=true again and could never Finish the cover). The same is true for a
	// delayed crisis that consumes crisisOwed after system pressure: that edge's cover was
	// already owned and finished by the pressure executor.
	crisisShedCoverArmed := false
	if stateEdge && !t.crisisInFlight && !t.reclaimStopped && t.beginCrisisShedCover != nil {
		t.beginCrisisShedCover()
		crisisShedCoverArmed = true
	}
	// Publish while the lifecycle lock is still held. This is the write that used to land after
	// stop() had already published None; doing it here makes "the last published state of a stopped
	// instance" a statement the lock guarantees rather than one the scheduler happens to preserve.
	t.pressure.Store(uint32(state.memoryPressure()))
	pressureChanged := state.memoryPressure() != previousPressure
	if publish := t.publishPressure; publish != nil {
		// Authority publication is pure accounting (single short mutex, no owner code). It is
		// inside this lock so snapshot Version order is the same as the state/atom publication
		// order; guard.Advance and its shed hooks stay in the post-unlock hook below.
		publish(sample, state)
	}
	directorConfigured := (t.memoryDirectorDNSTrim != nil && t.memoryDirectorDNSStats != nil) ||
		t.memoryDirectorFlowObservations != nil || t.memoryDirectorTUNObservation != nil
	directorOwnsOrdinary := directorConfigured && t.policyMode == policyModeNetworkExtension
	directorOrdinaryOpportunity := false
	zeroDue := false
	if zeroIdleEligible {
		// Always advance the zero-episode latch, including on a poll whose pressure state is
		// triggered: new business during a crisis still starts a fresh episode, and the crisis
		// branch below intentionally does not consume the ordinary one-shot.
		zeroDue = t.zeroIdleOpportunityLocked(sample, connections, activity, activityBusy)
	}
	crisisSubmitted := false
	if crisisDue {
		// A crisis owns this sample/episode; an older ordinary drop evidence must not be
		// replayed after the destructive pass (or after a report-only/revoked crisis).
		t.clearOrdinaryEvidenceLocked()
		crisisSubmitted = t.submitCrisisLocked(sample, connections)
		if crisisSubmitted && crisisShedCoverArmed && t.pendingReclaim != nil {
			t.pendingReclaim.authorityShedCover = true
		}
		if crisisSubmitted || t.crisisInFlight {
			// The crisis action for this Triggered episode has been accepted (or an earlier one is
			// already in flight); sustained 46 samples must not submit it again in the same round.
			t.crisisOwed = false
		}
	} else {
		// The idle opportunity is computed even when an explicit pass is armed: it records the
		// baselines of this sample, so the same drop cannot be seen a second time by the next poll
		// after the explicit pass. The pass itself is submitted first, because an explicit request
		// outranks the inference an idle opportunity is; when it cannot run (executor busy) the idle
		// opportunity keeps its ordinary meaning and is submitted as before.
		var opportunity bool
		if directorOwnsOrdinary {
			// Director owns the drop/shrink ordinary decision in every NE band. Keep the
			// observation baselines advancing as legacy did, but retain an unconsumed valid
			// drop as pending Director evidence while the common gate/busy/other-candidate
			// path defers it; do not stamp lastRelease here (the gate needs its own check).
			opportunity = t.directorOrdinaryOpportunityLocked(sample, connections, goroutines)
		} else {
			opportunity = t.idleOpportunityLocked(sample, connections, goroutines)
		}
		if t.submitPostCloseLocked(sample, connections) {
			opportunity = false
			zeroDue = false
			t.clearOrdinaryEvidenceLocked()
		}
		if opportunity {
			if directorOwnsOrdinary {
				directorOrdinaryOpportunity = true
				// Director decides in Triggered, Armed and Normal; the selected ordinary
				// candidate reuses runIdleReclaimLocked through the single reclaim executor
				// (no direct legacy enqueue here). zeroIdle/quiet remain on their legacy path.
			} else {
				t.submitIdleLocked(sample, connections)
			}
		} else if zeroDue && t.submitZeroIdleLocked(sample, connections) {
			// The sustained-empty episode's one thorough ordinary pass was claimed. Nothing
			// else may claim the same episode; consumed is set on the successful submission.
		} else if !t.postCloseRequested && t.quietOpportunityLocked(sample, connections) {
			t.submitQuietLocked(sample, connections)
		}
	}
	// While an explicit request is armed but could not run (the grace has not elapsed, or a more
	// urgent action owns the executor), keep observing at the sampling floor instead of letting the
	// normal ramp carry the retry out to maxInterval. The retry is bounded by the next poll and the
	// lifecycle: stop() clears the flag, so no work is scheduled for a torn-down instance.
	if (t.postCloseRequested || len(t.postCloseLateObservations) > 0) && t.timer != nil {
		t.resetPollAfterEvent()
	}
	// Director decision. This runs after emergency/post-close obligations were given the first
	// claim on the single queue. In Director-owned NetworkExtension mode the ordinary
	// drop-triggered candidate is not submitted earlier by legacy code; the step calls the
	// pure planner, and a selected Action becomes a normal queued reclaimDirector request that
	// reuses the existing layered executor. When the Director does not own ordinary reclaim,
	// legacy keeps its prior drop-idle path.
	if directorConfigured {
		t.memoryDirectorStepWithFlowsAndTUNLocked(sample, connections, authorizationState, directorTriggered, directorStats, directorFlows, directorFlowSummary, directorTUN, observation, directorFlowsSampled, directorDNSStatsSampled, directorTUNSampled, directorDetailsSampled, directorOrdinaryOpportunity, directorCarrierStates, directorCarrierStatesSampled)
	} else if t.memoryDiagnosticsEnabled() {
		// Non-NetworkExtension policies (including the Windows memory_limit timer) have no
		// memory-director step, but the generic action-end rebound watch must still see every
		// already-ordered poll. The director step owns this call on its own path above.
		t.memoryDiagnosticObserveActionReboundForPollLocked(sample, connections, state, observation, t.clockNow())
	}
	permitToPublish := false
	var directorPermitToPublish adapter.MemoryCacheExecutionPermit
	if t.memoryDirectorPermitDirty && t.memoryDirectorDNSPublishPermit != nil {
		permitToPublish = true
		directorPermitToPublish = t.memoryDirectorPermit
		t.memoryDirectorPermitDirty = false
	}
	flowPermitPublish := false
	flowPermitRevoke := false
	var flowPermitToPublish adapter.FlowRetirePermit
	if t.memoryDirectorFlowPermitDirty && t.memoryDirectorFlowPublishPermit != nil {
		flowPermitToPublish = t.memoryDirectorFlowPermit
		flowPermitPublish = t.memoryDirectorFlowPermitValid
		flowPermitRevoke = !t.memoryDirectorFlowPermitValid
		t.memoryDirectorFlowPermitDirty = false
	}
	tunPermitPublish := false
	tunPermitRevoke := false
	var tunPermitToPublish adapter.TUNMemoryExecutionPermit
	if t.memoryDirectorTUNPermitDirty && (t.memoryDirectorTUNPublishPermit != nil || t.memoryDirectorTUNRevokePermit != nil) {
		tunPermitToPublish = t.memoryDirectorTUNPermit
		tunPermitPublish = t.memoryDirectorTUNPermitValid
		tunPermitRevoke = !t.memoryDirectorTUNPermitValid
		t.memoryDirectorTUNPermitDirty = false
	}
	tunPermitReady := t.memoryDirectorTUNPermitReady
	t.memoryDirectorTUNPermitReady = nil
	// Flow/TUN authorization is a lock-free owner-side atomic. Publish/revoke it BEFORE the
	// scheduler boundary (t.access) is released, without taking the owner's data/engine lock.
	// A revocation that the planner has decided is therefore visible to any holder entry that
	// starts after this point; a claim that completed its compare-and-consume before this store
	// is earlier than the revocation and is allowed to finish with its real receipt.
	// The shared Flow gate was already CAS-published/revoked inside memoryDirectorStepLocked;
	// this callback branch remains for the callback-only compatibility fixtures. TUN uses its
	// owner atomic permit state directly. Neither takes the owner data/engine lock here.
	if flowPermitPublish {
		t.memoryDirectorFlowPublishPermit(flowPermitToPublish)
	} else if flowPermitRevoke && t.memoryDirectorFlowRevokePermit != nil {
		t.memoryDirectorFlowRevokePermit()
	}
	if tunPermitPublish && t.memoryDirectorTUNPublishPermit != nil {
		t.memoryDirectorTUNPublishPermit(tunPermitToPublish)
	} else if tunPermitRevoke && t.memoryDirectorTUNRevokePermit != nil {
		t.memoryDirectorTUNRevokePermit()
	}
	applePolicyDispatch := t.memoryDirectorApplePolicyPrepareLocked(state)
	directorReclaimRecords := t.memoryDirectorPendingReclaimRecords
	t.memoryDirectorPendingReclaimRecords = nil
	tunGateRelease := uint64(0)
	tunGateReleaseSerial := t.memoryDirectorTUNFreezeSerial
	if t.memoryDirectorTUNReleaseGate != nil && t.memoryDirectorTUNFreezeOwed && t.state != pressureStateTriggered {
		// A Critical-pressure trim closed the owner's read gate. Leaving Triggered is the
		// authority to reopen it; the owner call happens after this lock is released and the
		// owner's own generation check keeps it away from a successor TUN.
		observation := directorTUN
		if !directorTUNSampled {
			// The lazy precheck samples the TUN observation when freeze-owed and not Triggered;
			// keep the last available owner identity as a safe fallback for a skipped poll.
			observation = t.memoryDirectorTUNLastObservation
		}
		if observation.Available && observation.Generation != 0 {
			tunGateRelease = observation.Generation
		}
	}
	t.syncIOSMemoryFuseTickLocked()
	t.access.Unlock()
	// Diagnostics delivery runs here, after t.access is released and before the poll's lifecycle
	// barrier is Done, so a stop cannot return while an old timer is still inside the sink.
	t.flushMemoryDiagnostics()
	defer t.pressureCallbacks.Done()
	// The scalar observation belongs to the sample read above (before any post-sample hook) and is
	// reported only from this applied, already-ordered poll path. The optional ring observer runs
	// outside t.access, before the pressure-band callback, and never starts a worker or a wake.
	t.notifyPowerReportPollObserved(PowerReportPollObservation{
		ObservedAt:       observedAt,
		ObservationSeq:   observation,
		FootprintBytes:   sample.usage,
		FootprintValid:   !sample.footprintUnavailable,
		Goroutines:       goroutines,
		Connections:      connections,
		ConnectionsValid: t.connections != nil,
	})
	if pressureChanged {
		t.notifyPowerReportPressureChanged()
	}
	t.deliverMemoryDirectorTUNCancel()
	if tunGateRelease != 0 {
		if t.memoryDirectorTUNReleaseGate(tunGateRelease) {
			t.access.Lock()
			if t.memoryDirectorTUNFreezeSerial == tunGateReleaseSerial {
				t.memoryDirectorTUNFreezeOwed = false
			}
			t.access.Unlock()
		}
	}
	for _, record := range directorReclaimRecords {
		t.reclaim.forwardIdentity(record)
	}
	t.deliverMemoryDirectorApplePolicy(applePolicyDispatch)
	if permitToPublish {
		// Notification outside t.access only: the authoritative DNS gate write/revoke already
		// happened directly inside memoryDirectorRefreshPermitLocked/stop while t.access was
		// held. This callback (or its legacy Publish entry) cannot make an old permit current.
		t.memoryDirectorDNSPublishPermit(directorPermitToPublish)
	}
	if hook := t.memoryDirectorAfterUnlockBeforeFlowPermitHook; hook != nil {
		hook()
	}
	if tunPermitReady != nil {
		close(tunPermitReady)
	}

	if crisisShedCoverArmed && !crisisSubmitted {
		// Defensive: the eligibility checks above mirror submitCrisisLocked's own early-return
		// conditions while holding t.access, so this is not expected. If it ever happens, record
		// a non-covered outcome; the Guard will run its hooks on the Critical transition.
		t.completeCrisisShedCoverage(false)
	}
	if hook := t.afterPressurePublished; hook != nil {
		hook()
	}
	if hook := t.afterDecisionHook; hook != nil {
		hook()
	}
	if t.recorder != nil {
		t.recorder.sample(sample, state, connections)
		if state != previousState {
			t.recorder.recordStateChange(state, sample)
		}
	}
}

// requestPostCloseReclaim arms ONE explicit post-close pass on this timer.
//
// # What it does to the lifecycle
//
// It never runs a reclaim itself. It records one intent and re-arms the poll this timer already
// owns, so the existing observation path and the single reclaim executor do the work. There is no
// new queue: at most one request is armed at a time and every click merges into it.
//
// # Why a click is never dropped by "a pass is already armed/running"
//
// CloseAll can only close the connections that exist when it runs. A second batch may finish its
// teardown after the previous explicit pass has already walked L1/L2, and the user can tap again
// inside the one-second cost throttle. Merging that tap into the running pass would let it be
// covered by a pass that measured before the batch was unreachable. So a click on an armed pass
// extends its grace, and a click while the pass is running (or after it started, inside the
// throttle) arms ONE deferred recheck. The throttle is applied by submitPostCloseLocked as "not
// before postCloseLastPassAt+defaultReleaseInterval": it DELAYS the recheck instead of refusing it,
// which is what keeps two tabs from becoming a GC loop while still covering the second batch.
//
// # Why the answer is false
//
// The request is refused, not queued, when this build is not an iOS NetworkExtension (the explicit
// branch is scoped there; macOS and Android keep their current policy) and when the timer was never
// started or has stopped. Refusing after stop is what keeps a late RPC from touching owners that
// have been retired.
func (t *adaptiveTimer) requestPostCloseReclaim() bool {
	return t.requestPostCloseReclaimForOperation("")
}

// requestPostCloseReclaimForOperation is requestPostCloseReclaim with the control-plane operation
// that asked. The identity is carried to the action record; it is not used for scheduling.
func (t *adaptiveTimer) requestPostCloseReclaimForOperation(operationID string) bool {
	return t.requestPostCloseReclaimForOperationWithCopyBatch(operationID, nil)
}

// requestPostCloseReclaimForOperationWithCopyBatch carries the credential returned by THIS
// CloseAll traversal; it never reads a manager-global "last batch", which a concurrent close
// could overwrite before the request is made.
func (t *adaptiveTimer) requestPostCloseReclaimForOperationWithCopyBatch(operationID string, batch adapter.CopyOwnerBatch) bool {
	t.access.Lock()
	defer t.access.Unlock()
	if t.timer == nil || t.reclaimStopped {
		return false
	}
	if t.policyMode != policyModeNetworkExtension {
		return false
	}
	t.clearOrdinaryEvidenceLocked()
	now := t.clockNow()
	if t.postCloseRequested || t.postCloseInFlight {
		// One intent, and the pass this click has to be measured after cannot start before a fresh
		// grace has elapsed. Re-arming (instead of ignoring) the click is what keeps it deferred
		// rather than consumed by a pass that is already running or already queued.
		t.postCloseRequested = true
		if operationID != "" {
			t.postCloseRequestedOperationID = operationID
		}
		if eligibleAt := now.Add(t.minInterval); eligibleAt.After(t.postCloseEligibleAt) {
			t.postCloseEligibleAt = eligibleAt
		}
	} else {
		t.postCloseRequested = true
		t.postCloseRequestedOperationID = operationID
		t.postCloseEligibleAt = now.Add(t.minInterval)
	}
	// A direct click is not a late-return follow-up; the internal one-shot path is separate.
	t.postCloseRequestedFollowUp = false
	// Each request carries its own captured owner batch. A newer empty click merges into the same
	// pass but must NOT erase an older outstanding batch: every party keeps its own operationID
	// and its own bounded wait/observation window.
	if batch != nil && batch.Total() > 0 {
		party := &postCloseBatchParty{operationID: operationID, batch: batch}
		if batch.Remaining() > 0 {
			party.deadline = now.Add(postCloseDrainBudget)
		}
		t.postCloseRequestedParties = append(t.postCloseRequestedParties, party)
	}
	// The grace is the re-arm, so a timer that was at maxInterval observes the request one sampling
	// floor from now rather than up to ten seconds later.
	t.resetPollAfterEvent()
	return true
}

// submitPostCloseLocked moves the armed intent onto the executor. It is called under access from
// poll, after the grace has elapsed and no more urgent action is pending.
//
// It may replace a pending IDLE request (explicit outranks an inference) but never a pending
// pressure or crisis request, and it never interrupts an action that is already running: a busy
// executor does not consume the intent, the next poll retries it.
func (t *adaptiveTimer) submitPostCloseLocked(sample memorySample, connections int) bool {
	if !t.postCloseRequested || t.reclaimStopped {
		return false
	}
	t.clearOrdinaryEvidenceLocked()
	now := t.clockNow()
	if now.Before(t.postCloseEligibleAt) {
		return false
	}
	// Wait only for the owner batches captured by the CloseAlls merged into this request. The
	// original grace is already satisfied above; each still-held party can release as soon as
	// its batch drains, bounded by that party's 250 ms deadline.
	for _, party := range t.postCloseRequestedParties {
		if party.batch != nil && party.batch.Total() > 0 && party.batch.Remaining() > 0 && now.Before(party.deadline) {
			return false
		}
	}
	// The cost interval is measured from the previous pass's START, not from a request timestamp:
	// a click that arrived during or after that pass is delayed to here instead of dropped. Two
	// batches inside one interval therefore produce at most two passes, never a chain.
	if !t.postCloseLastPassAt.IsZero() && now.Sub(t.postCloseLastPassAt) < defaultReleaseInterval {
		return false
	}
	if t.inFlightReclaim != reclaimNone {
		return false
	}
	if pending := t.pendingReclaim; pending != nil && pending.kind != reclaimIdle && pending.kind != reclaimDirector && pending.kind != reclaimDirectorRestore {
		return false
	}
	parties := make([]*postCloseBatchParty, 0, len(t.postCloseRequestedParties))
	for _, party := range t.postCloseRequestedParties {
		if party.batch == nil || party.batch.Total() == 0 || party.batch.Remaining() == 0 {
			// Already returned before this first pass starts: that GC covers this party, so it
			// has no outstanding owner credential to observe afterward.
			continue
		}
		copyParty := *party
		copyParty.covered = false
		parties = append(parties, &copyParty)
	}
	followUp := t.postCloseRequestedFollowUp
	t.postCloseRequested = false
	t.postCloseRequestedFollowUp = false
	t.postCloseRequestedParties = nil
	operationID := t.postCloseRequestedOperationID
	t.postCloseRequestedOperationID = ""
	t.enqueueReclaimLocked(&reclaimRequest{
		kind:        reclaimPostClose,
		sample:      sample,
		connections: connections,
		operationID: operationID,
		copyBatches: parties,
		followUp:    followUp,
	})
	// The explicit pass has just been accepted for this empty episode: it walks the
	// holders and forces the runtime collection itself, so the automatic sustained pass
	// must not repeat the same work 10s later in the same episode.
	t.consumeZeroIdleEpisodeLocked()
	return true
}

// releaseIdleMemory is the SYNCHRONOUS idle entry point. Production polls queue the action on the
// reclaim executor instead; this path keeps the decision directly testable and is also the shape a
// future caller with its own serialisation can use.
//
// It takes releaseAccess BEFORE deciding so a direct caller cannot decide against a footprint that
// an in-flight executor action is about to change. That is the same lock the executor holds for the
// whole destructive action; the order is releaseAccess -> access, and no path takes them in the
// other order.
func (t *adaptiveTimer) releaseIdleMemory(sample memorySample, connections int) {
	goroutines := runtime.NumGoroutine()
	t.releaseAccess.Lock()

	t.access.Lock()
	if t.timer == nil || t.reclaimStopped {
		t.access.Unlock()
		t.releaseAccess.Unlock()
		return
	}
	if !t.idleOpportunityLocked(sample, connections, goroutines) {
		t.access.Unlock()
		t.releaseAccess.Unlock()
		return
	}
	t.idleInFlight = true
	// Join the lifecycle barrier under the same lock as the decision, so stop() cannot start
	// waiting between "I will trim" and the count that lets it wait.
	t.pressureCallbacks.Add(1)
	t.access.Unlock()

	t.notifyPowerReportBeforeReclaim()
	t.runIdleReclaimLocked(&reclaimRequest{kind: reclaimIdle, sample: sample, connections: connections})

	t.access.Lock()
	t.idleInFlight = false
	t.access.Unlock()
	t.releaseAccess.Unlock()
	// Sink delivery is outside releaseAccess/t.access and inside the pressureCallbacks barrier, so
	// a stopped timer cannot still invoke the sink after stop() returned.
	t.flushMemoryDiagnostics()
	t.pressureCallbacks.Done()
}

// idleOpportunityLocked records the baselines of this sample and answers whether an idle release is
// justified. It must be called with access held.
//
// # What is and is not an opportunity
//
// A release is justified by an observed opportunity - a meaningful drop in goroutines/connections
// since the previous sample, or a footprint drop of at least the benefit floor - or by real
// pressure. A completed GC is NOT one: FreeOSMemory itself runs a GC, so "no GC since last time"
// made the loop self-sustaining at 33 MiB. Armed is not one either: letting `usage >= armed`
// substitute for a drop is what made a stable 41 MiB footprint run Trim + GC every second.
//
// # What is explicitly excluded
//
// A pending or running reclaim of any kind suppresses a new idle request. The opportunity belongs
// to the sample that observed it, not to a second tick that arrives while the first action is still
// working; queueing those duplicates is how one drop becomes several trims.
func (t *adaptiveTimer) idleOpportunityLocked(sample memorySample, connections int, goroutines int) bool {
	if !t.idleOpportunityEvidenceLocked(sample, connections, goroutines) {
		return false
	}
	t.lastRelease = t.clockNow()
	return true
}

// idleOpportunityEvidenceLocked is the evidence predicate of idleOpportunityLocked without the
// legacy lastRelease stamp. Poll's sustained-Triggered ordinary path hands this evidence to the
// Director gate instead of immediately submitting the legacy idle; stamping lastRelease would
// close that gate's release-interval check in the very poll it just opened. Legacy callers still
// use idleOpportunityLocked above and keep the original stamp.
func (t *adaptiveTimer) idleOpportunityEvidenceLocked(sample memorySample, connections int, goroutines int) bool {
	shrank, dropped := t.recordIdleEvidenceBaselineLocked(sample, connections, goroutines)
	now := t.clockNow()
	if t.policyMode == policyModeNetworkExtension && t.zeroIdleActive {
		// The sustained-empty episode owns this sample. In particular, a footprint drop
		// caused by the pass this episode already spent must never become a second
		// "opportunity": the old drop path stays for non-zero samples only.
		return false
	}
	if t.belowOrdinaryOpportunity(sample) ||
		now.Sub(t.lastRelease) < t.ordinaryReleaseInterval() ||
		now.Before(t.idleCooldownUntil) ||
		now.Before(t.memoryDirectorIdleCooldown) ||
		(!shrank && !dropped) {
		return false
	}
	if t.idleInFlight || t.pressureInFlight || t.crisisInFlight ||
		t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone {
		return false
	}
	return true
}

// recordIdleEvidenceBaselineLocked advances the per-sample observation baselines and
// reports the raw drop/shrink evidence relative to the previous sample. Both the legacy
// predicate and the Director-owned pending-evidence path use this one read of the baselines,
// so pending evidence never makes one drop detectable twice.
func (t *adaptiveTimer) recordIdleEvidenceBaselineLocked(sample memorySample, connections int, goroutines int) (shrank bool, dropped bool) {
	shrank = hasMeaningfulDrop(t.lastGoroutines, goroutines) || hasMeaningfulDrop(t.lastConnections, connections)
	dropped = t.lastUsage > sample.usage && t.lastUsage-sample.usage >= defaultIdleBenefitFloor
	t.lastGoroutines = goroutines
	t.lastConnections = connections
	t.lastUsage = sample.usage
	return shrank, dropped
}

func (t *adaptiveTimer) clearOrdinaryEvidenceLocked() {
	t.ordinaryEvidencePending = false
	t.ordinaryEvidenceThisPoll = false
	t.ordinaryEvidenceGeneration = 0
	t.ordinaryEvidencePolicyVersion = 0
	t.ordinaryEvidenceBudgetEpoch = 0
	t.ordinaryEvidenceObservedAt = time.Time{}
	t.ordinaryEvidenceUsage = 0
	t.ordinaryEvidenceConnections = 0
	t.ordinaryEvidenceGoroutines = 0
}

// ordinaryEvidenceInvalidatedLocked lists the conditions that make a previously observed
// drop/shrink ineligible or owned by an explicit/legacy pass. Busy with an independent
// Director action and the time/crisis-cooldown gate are intentionally NOT here: those retain
// the evidence for the next poll where the common gate opens. Release interval is here because
// a drop sampled right after a release is the just-run action's own effect (duplicate guard);
// low-yield/legacy idle cooldowns are here so pending never bypasses an existing backoff.
func (t *adaptiveTimer) ordinaryEvidenceInvalidatedLocked(sample memorySample, now time.Time) bool {
	if sample.footprintUnavailable || sample.usage == 0 || t.policyMode != policyModeNetworkExtension ||
		t.zeroIdleActive || t.belowOrdinaryOpportunity(sample) ||
		now.Sub(t.lastRelease) < t.ordinaryReleaseInterval() ||
		now.Before(t.memoryDirectorIdleCooldown) {
		return true
	}
	if now.Before(t.idleCooldownUntil) {
		// The crisis pass sets both idleCooldownUntil and the Director's own crisis cooldown
		// to the same deadline. A fresh drop observed during that cooldown may be retained;
		// the unchanged Director gate still enforces the cooldown (with its rebound exception).
		// Every other idleCooldownUntil source (ordinary/quiet/legacy low yield) keeps
		// invalidating the pending evidence so it can never bypass that backoff.
		crisisPair := now.Before(t.memoryDirectorCrisisCooldownUntil) &&
			t.memoryDirectorCrisisCompleted && t.memoryDirectorCrisisBaselineValid &&
			t.idleCooldownUntil.Equal(t.memoryDirectorCrisisCooldownUntil)
		if !crisisPair {
			return true
		}
	}
	if t.crisisInFlight || t.pressureInFlight || t.postCloseInFlight || t.idleInFlight ||
		t.postCloseRequested || t.postCloseResume != nil || len(t.postCloseLateObservations) > 0 {
		return true
	}
	if pending := t.pendingReclaim; pending != nil {
		// A queued DNS/TUN/Flow Director action may retain independent ordinary evidence;
		// the ordinary Director action itself owns the upcoming release and must not create
		// a second ordinary pass for the same drop.
		if pending.kind != reclaimDirector || pending.directorAction.Kind == MemoryDirectorKindOrdinaryLayeredReclaim {
			return true
		}
	}
	if t.inFlightReclaim != reclaimNone {
		// Independent DNS/TUN/Flow Director busy is allowed to retain drop evidence; any
		// other action, and an in-flight ordinary Director action itself, invalidates it.
		if t.inFlightReclaim != reclaimDirector || t.inFlightDirectorOrdinary {
			return true
		}
	}
	return false
}

// directorOrdinaryOpportunityLocked is poll()'s Director-owned variant of the legacy
// evidence predicate. It always advances the observation baselines (same helper as legacy)
// but keeps the raw acceptably-valid drop/shrink as pending evidence when the Director gate or
// an independent Director action prevents selection. The ordinary candidate still has to
// pass the unchanged common gate, permission, cooldown/exhausted and receipts logic in step.
func (t *adaptiveTimer) directorOrdinaryOpportunityLocked(sample memorySample, connections int, goroutines int) bool {
	t.ordinaryEvidenceThisPoll = false
	shrank, dropped := t.recordIdleEvidenceBaselineLocked(sample, connections, goroutines)
	now := t.clockNow()
	if t.ordinaryEvidenceInvalidatedLocked(sample, now) {
		t.clearOrdinaryEvidenceLocked()
		return false
	}
	if shrank || dropped {
		// A fresh drop replaces an older pending one; it is observed under the current
		// generation/policy/budget identity. step() writes the final obs identity after any
		// detailed owner generation advance and clears it again if the action is selected.
		t.ordinaryEvidencePending = true
		t.ordinaryEvidenceThisPoll = true
		t.ordinaryEvidenceGeneration = t.currentMemoryDirectorDNSGeneration()
		t.ordinaryEvidencePolicyVersion = memoryDirectorWiringPolicyVersion
		t.ordinaryEvidenceBudgetEpoch = uint64(t.memoryDirectorBudgetVersion)
		t.ordinaryEvidenceObservedAt = now
		t.ordinaryEvidenceUsage = sample.usage
		t.ordinaryEvidenceConnections = connections
		t.ordinaryEvidenceGoroutines = goroutines
		return true
	}
	if !t.ordinaryEvidencePending {
		return false
	}
	if t.ordinaryEvidenceGeneration != t.currentMemoryDirectorDNSGeneration() ||
		t.ordinaryEvidencePolicyVersion != memoryDirectorWiringPolicyVersion ||
		t.ordinaryEvidenceBudgetEpoch != uint64(t.memoryDirectorBudgetVersion) {
		t.clearOrdinaryEvidenceLocked()
		return false
	}
	// A carried opportunity is invalidated by a meaningful rebound in any of the three
	// dimensions after the drop (same benefit/shrink floors as the evidence predicate). A
	// genuinely new drop in this poll was handled above and replaces it; this branch only
	// rejects stale carried evidence whose conditions materially reversed.
	if (t.ordinaryEvidenceUsage > 0 && sample.usage >= t.ordinaryEvidenceUsage+defaultIdleBenefitFloor) ||
		hasMeaningfulRise(t.ordinaryEvidenceConnections, connections) ||
		hasMeaningfulRise(t.ordinaryEvidenceGoroutines, goroutines) {
		t.clearOrdinaryEvidenceLocked()
		return false
	}
	return true
}

// submitIdleLocked queues the gentle pass. Callers must have just been granted an opportunity.
func (t *adaptiveTimer) submitIdleLocked(sample memorySample, connections int) bool {
	if t.reclaimStopped || t.idleInFlight || t.crisisInFlight || t.pressureInFlight ||
		t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone {
		return false
	}
	t.idleInFlight = true
	t.enqueueReclaimLocked(&reclaimRequest{kind: reclaimIdle, sample: sample, connections: connections})
	return true
}

// zeroIdleOpportunityLocked advances the sustained-empty episode latch and reports whether
// the ONE thorough ordinary pass is due. Called only for the iPhone NetworkExtension mode
// with BOTH a known connection count and a real activity-sequence capability.
//
// The sequence-change check is what covers a light session that opened and closed between
// two polls: the count sampled at both ends is zero, but the activity changed, so the
// previous episode ends and this sample starts a fresh one. A non-zero count is active
// business and also closes the episode; activityBusy does the same while a new flow is
// still being established or a copy owner has not yet returned, which is the pending
// request check a sampled Count() alone cannot make. Nothing else re-arms the latch: cooldown expiry,
// goroutine noise, a footprint drop, threshold oscillation, or screen state.
//
// Until the delay has elapsed this returns false (the sample precedes the deadline). Once
// it has elapsed, a below-resume or unmeasurable footprint keeps the episode unconsumed so
// later existing polls may observe a crossing; no new timer or poll cadence is created.
// The caller still has to win the single executor in submitZeroIdleLocked; only a
// successful submission consumes the episode.
func (t *adaptiveTimer) zeroIdleOpportunityLocked(sample memorySample, connections int, activity uint64, activityBusy bool) bool {
	if t.policyMode != policyModeNetworkExtension || t.connectionActivity == nil {
		return false
	}
	now := t.clockNow()
	activityChanged := !t.zeroIdleActivitySeen || activity != t.zeroIdleActivitySeq
	t.zeroIdleActivitySeq = activity
	t.zeroIdleActivitySeen = true

	if connections > 0 || activityBusy {
		t.zeroIdleActive = false
		t.zeroIdleConsumed = false
		t.zeroIdleSince = time.Time{}
		return false
	}

	if activityChanged || !t.zeroIdleActive {
		t.zeroIdleActive = true
		t.zeroIdleSince = now
		t.zeroIdleConsumed = false
	}
	if t.zeroIdleConsumed {
		return false
	}
	if now.Sub(t.zeroIdleSince) < t.zeroIdleSustain() {
		return false
	}
	if sample.footprintUnavailable || sample.usage < t.effectiveThresholds().resume {
		return false
	}
	return true
}

// submitZeroIdleLocked claims the sustained-empty episode's one ordinary pass. It uses
// the SAME executor queue, priorities and lifecycle flags as every other idle pass; the
// only difference is reclaimRequest.thorough. Successful submission consumes the episode
// immediately, so a high-yield pass (which sets no low-yield cooldown) still cannot be
// followed by a second ordinary pass. If the shared scheduler claim then refuses this
// best-effort idle attempt (the guard's synchronous shed currently owns it), runReclaim
// hands the latch back so a later ordinary poll can retry instead of silently losing the
// episode's only evaluation.
func (t *adaptiveTimer) submitZeroIdleLocked(sample memorySample, connections int) bool {
	if t.reclaimStopped || t.idleInFlight || t.crisisInFlight || t.pressureInFlight ||
		t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone || t.zeroIdleConsumed {
		return false
	}
	t.idleInFlight = true
	t.zeroIdleConsumed = true
	t.lastRelease = t.clockNow()
	t.enqueueReclaimLocked(&reclaimRequest{
		kind:                reclaimIdle,
		sample:              sample,
		connections:         connections,
		thorough:            true,
		zeroIdleEpisode:     t.zeroIdleSince,
		zeroIdleActivitySeq: t.zeroIdleActivitySeq,
	})
	return true
}

// consumeZeroIdleEpisodeLocked marks the current sustained-empty episode as served when
// another pass - an explicit close-all, a Darwin pressure notification, or a crisis -
// already performs the reclaim this episode would have asked for. It does not suppress or
// delay those urgent paths; they still preempt the ordinary pass and run by their own
// priority. It only keeps the automatic sustained-empty pass from repeating the work in
// the same episode.
func (t *adaptiveTimer) consumeZeroIdleEpisodeLocked() {
	if t.policyMode == policyModeNetworkExtension && t.zeroIdleActive {
		t.zeroIdleConsumed = true
	}
}

// zeroIdleRequestCurrent reports whether a request bound to a sustained-empty episode
// may still act. It re-reads the LIVE connection count, activity sequence and busy
// state (a new flow may have arrived since the poll that submitted the request), then
// checks the episode token under access. A request with no zero token (legacy idle,
// post-close, pressure, crisis) returns true so its old semantics are untouched.
func (t *adaptiveTimer) zeroIdleRequestCurrent(request *reclaimRequest) bool {
	if request == nil || request.zeroIdleEpisode.IsZero() {
		return true
	}
	if t.policyMode != policyModeNetworkExtension || t.connections == nil ||
		t.connectionActivity == nil || t.connectionActivityBusy == nil {
		return false
	}
	if t.connectionActivityBusy() || t.connectionActivity() != request.zeroIdleActivitySeq {
		return false
	}
	if t.connections.Count() > 0 {
		return false
	}
	t.access.Lock()
	current := t.zeroIdleActive && t.zeroIdleSince.Equal(request.zeroIdleEpisode)
	t.access.Unlock()
	return current
}

// abandonZeroIdleRequest hands back the episode's one-shot when its accepted pass was
// refused/superseded before doing work, or stopped at a layer because new business
// arrived. It only clears the latch if the request's episode is still the current one:
// a newer episode already owns its own consumed bit.
func (t *adaptiveTimer) abandonZeroIdleRequest(request *reclaimRequest) {
	if request == nil || request.zeroIdleEpisode.IsZero() {
		return
	}
	t.access.Lock()
	if t.zeroIdleActive && t.zeroIdleSince.Equal(request.zeroIdleEpisode) {
		t.zeroIdleConsumed = false
	}
	t.access.Unlock()
}

// quietOpportunityLocked answers whether the quiet phase may run ONE runtime release now.
//
// # Why this exists at all
//
// The ordinary ladder is gated on being at or above the resume line, so a process that settles
// below it never runs a
// collection, even when the runtime itself reports free spans it could return. The retention in
// that band is not the caches or the pools: it is the Go heap the runtime is holding.
//
// # Why each condition is here
//
//   - below the resume line, because above it the ordinary ladder already owns the decision;
//   - a MEASURED footprint, because an unmeasurable one reads as zero and would satisfy "below
//     resume" for the wrong reason;
//   - the runtime's own reclaimable figure at or above the benefit floor, because that is the only
//     evidence that a collection would return anything - a completed GC is not evidence, since
//     FreeOSMemory runs one itself;
//   - one release per quiet period, re-armed when traffic genuinely comes back. Without the latch
//     this becomes a collection every cooldown for a process that is simply idle all night.
func (t *adaptiveTimer) quietOpportunityLocked(sample memorySample, connections int) bool {
	if t.policyActive() {
		// Bound iOS uses only zeroIdleOpportunityLocked below the ordinary line;
		// no separate quiet pass may pre-empt its 33 MiB / 30 s one-shot.
		return false
	}
	if !t.belowResume(sample) || sample.footprintUnavailable {
		return false
	}
	if t.policyMode == policyModeNetworkExtension && t.zeroIdleConsumed {
		// The quiet runtime-only release and the sustained-empty thorough pass share the
		// SAME one-shot per empty episode. Whichever claims the episode first spends it.
		return false
	}
	if t.idleInFlight || t.pressureInFlight || t.crisisInFlight ||
		t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone {
		return false
	}
	now := t.clockNow()
	if now.Sub(t.lastRelease) < t.ordinaryReleaseInterval() {
		return false
	}
	// For a zero-connection episode on the iPhone NE the unified zero-idle latch
	// (zeroIdleConsumed, reset only by real new business) is the one and only
	// re-arm source. The legacy "meaningful connection rise" latch below would
	// otherwise keep a quiet release spent after a *short* session (count 0 at both
	// samples, activity sequence changed) and could never re-arm it. It still
	// governs non-zero quiet periods exactly as before.
	legacyQuietLatchApplies := !(t.policyMode == policyModeNetworkExtension && t.zeroIdleActive)
	if legacyQuietLatchApplies && !t.quietReleaseAt.IsZero() {
		if now.Sub(t.quietReleaseAt) < t.idleReclaimCooldown() {
			return false
		}
		// One release per quiet period: the next one is owed only once traffic has come back
		// above the level it ran at. A session that opens and closes again is not "traffic came
		// back" - it must rise meaningfully, which is the same floor the idle ladder uses.
		if !hasMeaningfulRise(t.quietBaselineConnections, connections) {
			return false
		}
	}
	return t.runtimeReclaimableNow() >= t.ordinaryGCBenefitFloor()
}

// submitQuietLocked queues the runtime-only pass, recording the quiet period it belongs to.
func (t *adaptiveTimer) submitQuietLocked(sample memorySample, connections int) bool {
	if t.reclaimStopped || t.idleInFlight || t.crisisInFlight || t.pressureInFlight ||
		t.pendingReclaim != nil || t.inFlightReclaim != reclaimNone {
		return false
	}
	t.idleInFlight = true
	var zeroIdleEpisodeToken time.Time
	var zeroIdleActivitySeq uint64
	if t.policyMode == policyModeNetworkExtension && t.zeroIdleActive {
		zeroIdleEpisodeToken = t.zeroIdleSince
		zeroIdleActivitySeq = t.zeroIdleActivitySeq
		t.zeroIdleConsumed = true
	}
	t.lastRelease = t.clockNow()
	t.quietReleaseAt = t.lastRelease
	t.quietBaselineConnections = connections
	t.enqueueReclaimLocked(&reclaimRequest{
		kind:                reclaimIdle,
		sample:              sample,
		connections:         connections,
		runtimeOnly:         true,
		zeroIdleEpisode:     zeroIdleEpisodeToken,
		zeroIdleActivitySeq: zeroIdleActivitySeq,
	})
	return true
}

// submitPressureLocked queues the Darwin critical pass. It is a no-op when something at least as
// urgent is already pending or running: a system-wide signal that repeats while this process is
// already flushing the same cache and forcing the same GC does not need a second execution.
func (t *adaptiveTimer) submitPressureLocked() bool {
	t.clearOrdinaryEvidenceLocked()
	if t.reclaimStopped || t.crisisInFlight || t.pressureInFlight {
		return false
	}
	t.pressureInFlight = true
	t.enqueueReclaimLocked(&reclaimRequest{kind: reclaimPressure})
	return true
}

// submitCrisisLocked queues the destructive reset. A crisis request outranks pressure and idle: it
// replaces a pending request of either kind (reusing that request's barrier token) or waits for the
// in-flight one. It never queues a second crisis: the state machine is already Triggered and the
// reset in hand covers the state that would justify another.
func (t *adaptiveTimer) submitCrisisLocked(sample memorySample, connections int) bool {
	t.clearOrdinaryEvidenceLocked()
	if t.reclaimStopped || t.crisisInFlight {
		return false
	}
	t.crisisInFlight = true
	t.memoryDirectorNoteCrisisSubmittedLocked(sample)
	var zeroIdleEpisode time.Time
	if t.policyMode == policyModeNetworkExtension && t.zeroIdleActive {
		zeroIdleEpisode = t.zeroIdleSince
	}
	reason := resetReasonThreshold
	t.enqueueReclaimLocked(&reclaimRequest{
		kind:            reclaimCrisis,
		sample:          sample,
		connections:     connections,
		reason:          reason,
		reportOnly:      t.killerDisabled,
		zeroIdleEpisode: zeroIdleEpisode,
	})
	return true
}

// enqueueReclaimLocked installs a request as the single pending action.
//
// Replacing a pending request does NOT touch the WaitGroup: the count already represents "one
// queued action", and the replacement will release it when it runs or is dropped. Adding for the
// replacement and releasing the old token separately would open a transient zero that stop()'s Wait
// must never observe between the two operations.
func (t *adaptiveTimer) enqueueReclaimLocked(request *reclaimRequest) {
	if pending := t.pendingReclaim; pending != nil {
		// The pending request is superseded. Its dedicated in-flight flag belongs to the new
		// request now, so clear the old one to keep the idle admission gate accurate.
		switch pending.kind {
		case reclaimIdle:
			t.idleInFlight = false
			// The accepted idle request is being dropped in favour of the superseding
			// pressure/crisis request. If it belonged to the still-current sustained-
			// empty episode and had spent its one-shot latch (thorough or quiet), hand
			// the episode back: the replacing pass may only cover part of the ladder
			// (pressure is runtime-only) or may still be revoked, and a later ordinary
			// poll must be able to submit the thorough pass again. A post-close
			// replacement re-consumes the latch in submitPostCloseLocked; a full
			// destructive crisis re-consumes it at the end of runCrisisReclaim.
			if !pending.zeroIdleEpisode.IsZero() && t.zeroIdleActive &&
				t.zeroIdleSince.Equal(pending.zeroIdleEpisode) {
				t.zeroIdleConsumed = false
			}
		case reclaimPostClose:
			// A higher-priority action (pressure or crisis) does NOT consume the explicit intent:
			// re-arm the flag so the post-close pass still runs after that action, which is what
			// makes "cooldown/busy does not consume it" true even when the executor was occupied
			// at the moment the poll tried to submit.
			//
			// submitPostCloseLocked already moved the operation identity off the timer and onto
			// the pending request (and cleared the timer field). Re-arming only the boolean lost
			// that identity: the later pass then recorded an empty operationId, so the close-all
			// request could not be linked to the reclaim it caused. Put the pending identity back
			// with the intent it belongs to.
			// A direct click that arrived while this old follow-up was queued has already armed
			// its own intent. Do not overwrite that newer operation with the superseded pending
			// request (the old bug made a crisis turn B back into A and mark it follow-up).
			if !t.postCloseRequested {
				t.postCloseRequested = true
				t.postCloseRequestedFollowUp = pending.followUp
				t.postCloseRequestedParties = append([]*postCloseBatchParty(nil), pending.copyBatches...)
				if pending.operationID != "" {
					t.postCloseRequestedOperationID = pending.operationID
				}
			} else {
				// B is already armed, so keep B's request identity and let the next pass record it.
				// The superseded A's captured batches must survive too: each party carries its own
				// original operationID and deadline into that shared pass/observation.
				t.postCloseRequestedParties = append(t.postCloseRequestedParties, pending.copyBatches...)
			}
		case reclaimPressure:
			t.pressureInFlight = false
		case reclaimDirector:
			// The continuation was only queued, never executed. Return it to the planner as
			// not-executed so it is never credited and does not keep waiting for a receipt.
			t.memoryDirectorSupersededLocked(pending, request.kind)
		case reclaimDirectorRestore:
			// A queued restore never touched the owner. The next eligible poll will see the
			// trimmed limit and ask again after the more urgent request has run.
			t.memoryDirectorRestoreSupersededLocked(pending, request.kind)
		}
		t.pendingReclaim = request
		t.signalReclaimLocked()
		return
	}
	t.ensureReclaimExecutorLocked()
	t.pendingReclaim = request
	t.pressureCallbacks.Add(1)
	t.signalReclaimLocked()
}

func (t *adaptiveTimer) ensureReclaimExecutorLocked() {
	if t.reclaimStarted {
		return
	}
	t.reclaimStarted = true
	t.reclaimWake = make(chan struct{}, 1)
	t.reclaimStop = make(chan struct{})
	t.reclaimExited = make(chan struct{})
	go t.reclaimLoop(t.reclaimWake, t.reclaimStop, t.reclaimExited)
}

func (t *adaptiveTimer) signalReclaimLocked() {
	select {
	case t.reclaimWake <- struct{}{}:
	default:
	}
}

// dropPendingReclaimLocked discards the queued action and releases its token. The in-flight
// request, if any, is untouched: stop() waits for that one.
func (t *adaptiveTimer) dropPendingReclaimLocked() {
	request := t.pendingReclaim
	if request == nil {
		return
	}
	t.pendingReclaim = nil
	switch request.kind {
	case reclaimIdle:
		t.idleInFlight = false
	case reclaimPostClose:
		// Dropped by stop: the service is closing, so the intent dies with it. Unlike a
		// supersession by a more urgent action, there is no later pass to hand it to.
		t.postCloseRequested = false
		t.postCloseRequestedFollowUp = false
	case reclaimPressure:
		t.pressureInFlight = false
	case reclaimCrisis:
		t.crisisInFlight = false
	case reclaimDirector:
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:          t.clockNow(),
			Event:       "queue-dropped",
			ActionID:    request.directorAction.ActionID,
			CandidateID: request.directorAction.CandidateID,
			Generation:  request.directorAction.Generation,
			Outcome:     MemoryDirectorOutcomeCancelled,
			Reason:      "pending queue discarded by timer stop",
		})
	case reclaimDirectorRestore:
		t.memoryDirectorRecordEventLocked(memoryDirectorEvent{
			At:     t.clockNow(),
			Event:  "restore-dropped",
			Reason: "pending restore discarded by timer stop",
		})
	}
	t.pressureCallbacks.Done()
}

// reclaimLoop is the single destructive executor. It is started on first use and exits on stop.
func (t *adaptiveTimer) reclaimLoop(wake <-chan struct{}, stopChannel <-chan struct{}, exited chan<- struct{}) {
	defer close(exited)
	for {
		t.access.Lock()
		if beforeClaim := t.beforeReclaimClaimHook; beforeClaim != nil {
			t.access.Unlock()
			beforeClaim()
			continue
		}
		if t.reclaimStopped {
			t.dropPendingReclaimLocked()
			t.access.Unlock()
			return
		}
		request := t.pendingReclaim
		if request == nil {
			t.access.Unlock()
			select {
			case <-wake:
			case <-stopChannel:
			}
			continue
		}
		t.pendingReclaim = nil
		t.inFlightReclaim = request.kind
		t.inFlightDirectorOrdinary = request.kind == reclaimDirector &&
			request.directorAction.Kind == MemoryDirectorKindOrdinaryLayeredReclaim
		if request.kind == reclaimPostClose {
			t.postCloseInFlight = true
			t.postCloseLastPassAt = t.clockNow()
		}
		t.access.Unlock()

		t.runReclaim(request)

		t.access.Lock()
		t.finishReclaimLocked(request.kind)
		t.resolvePostCloseDrainCompletionLocked()
		t.prunePostCloseFollowUpUsedLocked()
		t.access.Unlock()
		t.pressureCallbacks.Done()
	}
}

// observePostCloseDrainCompletionLocked is called with t.access held just after a post-close pass
// finished. A first pass that started while copies were active either sees an actual return now
// (arm the single follow-up) or stores the completion baseline for a later poll. The follow-up
// itself is marked followUp and never arms another one.
func (t *adaptiveTimer) observePostCloseDrainCompletion(parties []*postCloseBatchParty) {
	t.access.Lock()
	defer t.access.Unlock()
	if t.reclaimStopped {
		return
	}
	observed := make([]*postCloseBatchParty, 0, len(parties))
	for _, party := range parties {
		if party == nil || party.covered || party.batch == nil || party.batch.Total() == 0 {
			continue
		}
		copyParty := *party
		observed = append(observed, &copyParty)
	}
	t.postCloseObservedParties = observed
}

// resolvePostCloseDrainCompletionLocked consumes observations after the executor has cleared
// postCloseInFlight. Every party that did not converge before its actual GC stays owed in the
// late list with its own operationID and deadline, even if another click is already waiting to
// use the executor. A later poll arms each operation's one follow-up when it can.
func (t *adaptiveTimer) resolvePostCloseDrainCompletionLocked() {
	parties := t.postCloseObservedParties
	t.postCloseObservedParties = nil
	if t.reclaimStopped || len(parties) == 0 {
		return
	}
	changed := false
	for _, party := range parties {
		if party == nil || party.covered || party.batch == nil || party.batch.Total() == 0 || party.operationID == "" || t.followUpUsedLocked(party.operationID) {
			continue
		}
		windowUntil := t.clockNow().Add(postCloseLateWindow)
		found := false
		for index := range t.postCloseLateObservations {
			if t.postCloseLateObservations[index].operationID == party.operationID {
				t.postCloseLateObservations[index] = postCloseLateObservation{batch: party.batch, operationID: party.operationID, windowUntil: windowUntil}
				found = true
				break
			}
		}
		if !found {
			t.postCloseLateObservations = append(t.postCloseLateObservations, postCloseLateObservation{batch: party.batch, operationID: party.operationID, windowUntil: windowUntil})
		}
		changed = true
	}
	if changed && t.timer != nil {
		t.resetPollAfterEvent()
	}
}

func (t *adaptiveTimer) followUpUsedLocked(operationID string) bool {
	_, used := t.postCloseFollowUpUsed[operationID]
	return used
}

// prunePostCloseFollowUpUsedLocked forgets tombstones whose operation no longer has a
// live late-return obligation. The used set is an at-most-once guard, not a permanent
// operation registry: an ID is needed only while a request, continuation, observed
// party or bounded late observation can still try to arm its follow-up.
//
// Call this only while the executor is settled. While a pass runs, its continuation
// can still be on that goroutine's stack rather than in a timer field; deleting its
// tombstone there could permit a second late-return follow-up.
func (t *adaptiveTimer) prunePostCloseFollowUpUsedLocked() {
	if len(t.postCloseFollowUpUsed) == 0 || t.postCloseInFlight || t.inFlightReclaim != reclaimNone {
		return
	}
	referenced := make(map[string]struct{})
	add := func(operationID string) {
		if operationID != "" {
			referenced[operationID] = struct{}{}
		}
	}
	addParties := func(parties []*postCloseBatchParty) {
		for _, party := range parties {
			if party != nil {
				add(party.operationID)
			}
		}
	}
	if t.postCloseRequested {
		add(t.postCloseRequestedOperationID)
	}
	addParties(t.postCloseRequestedParties)
	addParties(t.postCloseObservedParties)
	for _, observation := range t.postCloseLateObservations {
		add(observation.operationID)
	}
	if pending := t.pendingReclaim; pending != nil && pending.kind == reclaimPostClose {
		add(pending.operationID)
		addParties(pending.copyBatches)
	}
	if continuation := t.postCloseResume; continuation != nil {
		add(continuation.operationID)
		addParties(continuation.copyBatches)
	}
	for operationID := range t.postCloseFollowUpUsed {
		if _, stillOwed := referenced[operationID]; !stillOwed {
			delete(t.postCloseFollowUpUsed, operationID)
		}
	}
}

// addPostCloseLateObservation records an unresolved captured batch after some other actual GC
// (e.g. a destructive crisis reset) took over the explicit layers. The operation keeps its own
// identity and one bounded window; a later actual return can still arm its one follow-up.
func (t *adaptiveTimer) addPostCloseLateObservation(operationID string, batch adapter.CopyOwnerBatch) {
	if batch == nil || operationID == "" || batch.Total() == 0 {
		return
	}
	t.access.Lock()
	defer t.access.Unlock()
	if t.reclaimStopped {
		return
	}
	for index := range t.postCloseLateObservations {
		if t.postCloseLateObservations[index].operationID == operationID {
			t.postCloseLateObservations[index] = postCloseLateObservation{batch: batch, operationID: operationID, windowUntil: t.clockNow().Add(postCloseLateWindow)}
			if t.timer != nil {
				t.resetPollAfterEvent()
			}
			return
		}
	}
	t.postCloseLateObservations = append(t.postCloseLateObservations, postCloseLateObservation{batch: batch, operationID: operationID, windowUntil: t.clockNow().Add(postCloseLateWindow)})
	if t.timer != nil {
		t.resetPollAfterEvent()
	}
}

// armPostCloseFollowUpLocked queues the at-most-one recheck for the same operation and instance.
// It reuses postCloseRequested/submitPostCloseLocked, the existing executor, merge logic and
// postCloseLastPassAt throttle; no GC, reset or cache walk happens here. The caller holds access.
func (t *adaptiveTimer) armPostCloseFollowUpLocked(operationID string) bool {
	if operationID == "" || t.reclaimStopped || t.followUpUsedLocked(operationID) || t.postCloseRequested || t.postCloseInFlight {
		return false
	}
	if t.postCloseFollowUpUsed == nil {
		t.postCloseFollowUpUsed = make(map[string]struct{})
	}
	t.postCloseFollowUpUsed[operationID] = struct{}{}
	t.postCloseRequested = true
	t.postCloseRequestedOperationID = operationID
	t.postCloseRequestedFollowUp = true
	t.postCloseRequestedParties = nil
	t.postCloseEligibleAt = time.Time{}
	if t.timer != nil {
		t.resetPollAfterEvent()
	}
	return true
}

// finishReclaimLocked clears the flags of the action that just finished and applies the post-crisis
// cooling. The cooldown is the important half: after a reset the footprint really did drop, and
// without it the very next ordinary poll sees that drop as a fresh opportunity and runs another
// Trim + GC immediately after the crisis pass already did both.
func (t *adaptiveTimer) finishReclaimLocked(kind reclaimKind) {
	t.inFlightReclaim = reclaimNone
	t.inFlightDirectorOrdinary = false
	switch kind {
	case reclaimIdle:
		t.idleInFlight = false
	case reclaimPostClose:
		// The explicit intent is consumed only here, by the pass that actually ran. The shared
		// lastRelease throttle is stamped too, so an automatic idle drop cannot immediately repeat
		// the same cache/pool walk after a user-triggered one.
		t.postCloseInFlight = false
		t.lastRelease = t.clockNow()
	case reclaimPressure:
		t.pressureInFlight = false
	case reclaimCrisis:
		t.crisisInFlight = false
		now := t.clockNow()
		t.lastRelease = now
		t.idleCooldownUntil = now.Add(t.idleReclaimCooldown())
		t.memoryDirectorCrisisCompleted = true
		// Publish the sampling fence AFTER Completed is set. Polls allocate their observation
		// sequence before reading the footprint and before taking t.access, so a sequence at or
		// below this value may belong to a sample read while the crisis was still in flight.
		// Only an observation with a strictly larger sequence is post-completion evidence.
		t.memoryDirectorCrisisCompletedSeq = t.observationSeq.Load()
		t.memoryDirectorCrisisCooldownUntil = t.idleCooldownUntil
		t.memoryDirectorCrisisCompletedAt = now
		// Completion publishes the rebound-evidence watermark; wake a strictly newer observation
		// at the urgent floor so the first post-completion sample can be taken promptly instead
		// of waiting for the regular ladder (which may still be at maxInterval).
		if t.timer != nil && !t.reclaimStopped {
			t.resetPollAfterEvent()
		}
	case reclaimDirector:
		// The director owns its own receipt/cooldown accounting; nothing in the legacy
		// in-flight flags belongs to it. inFlightReclaim was cleared at the top.
	case reclaimDirectorRestore:
		// Restore has no legacy in-flight flag either; inFlightReclaim was cleared above.
	}
}

// claimReclaimPass serialises the real OOM-killer executor with resourceguard's synchronous shed
// hooks. Automatic idle/pressure passes are redundant while another executor holds the claim and
// are skipped. An explicit post-close or crisis pass is an obligation and must not be dropped when
// the guard grabbed the claim first: wait until the guard's hooks return (or this lifecycle stops).
func (t *adaptiveTimer) claimReclaimPass(kind reclaimKind) (func(), bool) {
	claim := t.reclaimClaim.Load()
	if claim == nil {
		return func() {}, true
	}
	switch kind {
	case reclaimIdle, reclaimDirector, reclaimDirectorRestore:
		// An idle inference is retried by later normal polling; it is redundant while the guard
		// already owns the claim, so fail-fast here (no waiting, no extra shed).
		release, claimed := claim.TryClaim()
		return release, claimed
	default:
		// Pressure's cache flush + forced GC, an explicit CloseAll, and a crisis network reset are
		// obligations the guard's pool-only shed cannot cover. Wait on its release notification
		// (cancellable by stop) instead of dropping the accepted request or spinning every ms.
		return claim.TryClaimWait(t.reclaimStop)
	}
}

func (t *adaptiveTimer) runReclaim(request *reclaimRequest) {
	// Diagnostic sink delivery happens after the executor released releaseAccess (each run* path
	// unlocks its own function) and before this worker returns, hence before stop() joins it.
	defer t.flushMemoryDiagnostics()
	if request.kind == reclaimCrisis && t.beforeCrisisClaimHook != nil {
		t.beforeCrisisClaimHook()
	}
	release, claimed := t.claimReclaimPass(request.kind)
	if !claimed {
		if request.kind == reclaimDirector {
			t.memoryDirectorNotExecuted(request, "shared reclaim claim busy")
		}
		if request.kind == reclaimDirectorRestore {
			t.memoryDirectorRestoreNotExecuted("shared reclaim claim busy")
		}
		if request.kind == reclaimIdle && !request.zeroIdleEpisode.IsZero() {
			// The guard's synchronous shed held the shared claim at this instant. An
			// automatic idle inference is fail-fast by design and later normal polls
			// retry it; handing the one-shot episode back is what makes that retry
			// possible instead of losing the episode's only evaluation to a claim miss.
			// This covers BOTH the thorough pass and the quiet runtime-only pass.
			t.abandonZeroIdleRequest(request)
		}
		return
	}
	authorityCoverPending := request.authorityShedCover
	coveredShed := false
	completed := false
	defer func() {
		// Release the shared claim first: FinishAuthorityCrisisCoverage may need to run the
		// Guard's skipped hooks with runShed's normal TryClaim, which must find the claim free.
		release()
		if authorityCoverPending && completed {
			t.completeCrisisShedCoverage(coveredShed)
		}
	}()
	// A cancellation can race the claim handoff: stop() sets reclaimStopped under access before it
	// closes reclaimStop. Once the claim is ours, this lock orders "start the destructive pass"
	// against "stop the instance"; if stop went first, no owner is touched and the claim is returned
	// by the defer above.
	t.access.Lock()
	stopped := t.reclaimStopped
	t.access.Unlock()
	if stopped {
		return
	}
	if hook := t.beforeReclaimActionHook; hook != nil {
		hook(request.kind)
	}
	// The fuse can claim the terminal state while an executor is parked after its
	// shared-claim grant. Re-open the lifecycle gate immediately before any
	// notification or owner/GC dispatch; the defer above returns the shared claim.
	t.access.Lock()
	stopped = t.reclaimStopped
	t.access.Unlock()
	if stopped {
		return
	}
	// The queued executor has acquired the shared claim and crossed the lifecycle boundary. Report
	// the before-reclaim edge on this goroutine, with t.access released, immediately before the
	// actual owner/GC work. The callback is a cheap coalesced request and never waits for a
	// provider, so it cannot delay a crisis pass.
	t.notifyPowerReportBeforeReclaim()
	completed = true
	switch request.kind {
	case reclaimIdle:
		t.runIdleReclaim(request)
	case reclaimPostClose:
		// The continuation needs the operation identity when a crisis preempts the pass and the
		// remainder is resumed later, so it is published on the executor for the duration.
		t.operationID = request.operationID
		t.runPostCloseReclaim(request.copyBatches)
		t.operationID = ""
	case reclaimPressure:
		if t.runPressureReclaim() {
			request.authorityShedCover = true
			authorityCoverPending = true
		}
	case reclaimCrisis:
		coveredShed = t.runCrisisReclaim(request)
	case reclaimDirector:
		t.runDirectorReclaim(request)
	case reclaimDirectorRestore:
		t.runDirectorRestore(request)
	}
}

// runIdleReclaim is the layered gentle pass.
//
// # The order, and why it is observable rather than cosmetic
//
//	L1  expired caches          no socket is touched; reuse of live entries is preserved
//	L2  idle pools              sockets that carry nothing; the next demand may re-handshake
//	L3  forced GC               STW and CPU; only when L1/L2 did not reach the benefit floor
//
// Each stage is measured from the same starting footprint, and a stage that reaches the floor stops
// the pass. This is what makes "trim before GC" a decision instead of a fixed sequence: a cache
// trim that returns a megabyte must not also cost a full GC and a round of handshakes. A later pass
// starts again from L1, so the cheap layer is never skipped merely because it was insufficient once.
//
// request.thorough is the sustained-empty ONE-SHOT pass and deliberately changes the stop rule:
// every holder class is asked even when a cheaper layer already reached the floor, and the runtime
// layer is judged from the footprint read AFTER those holders released. That is the difference
// between "the first layer that paid" and "all systems were given the chance to let go".
func (t *adaptiveTimer) runIdleReclaim(request *reclaimRequest) {
	t.releaseAccess.Lock()
	defer t.releaseAccess.Unlock()
	t.runIdleReclaimLocked(request)
}

// runIdleReclaimLocked is the body, for callers that already hold releaseAccess (the synchronous
// releaseIdleMemory entry point and the executor both do).
func (t *adaptiveTimer) runIdleReclaimLocked(request *reclaimRequest) {
	// A request that was granted when the count was zero must not act on a process that
	// has since received new business. Re-read the live count/activity/busy state before
	// the first layer (and again at every layer boundary below).
	var trace *memoryDiagnosticReclaimTrace
	if t.memoryDiagnosticsEnabled() {
		variant := "idle"
		if request.thorough {
			variant = "thorough"
		}
		if request.runtimeOnly {
			variant = "quiet"
		}
		trace = &memoryDiagnosticReclaimTrace{variant: variant, actionID: t.reclaimDiagnosticActionID(request, reclaimActionKindIdle)}
		finishDiagnosticAction := t.enterReclaimDiagnosticAction(trace.actionID)
		defer finishDiagnosticAction()
	}
	if !t.zeroIdleRequestCurrent(request) {
		if trace != nil {
			trace.outcome = "activity-resumed"
			trace.stopReason = "activity-resumed-before-first-layer"
			t.stageReclaimAttempt(reclaimActionKindIdle, trace, footprintReading{})
		}
		t.abandonZeroIdleRequest(request)
		return
	}
	// A terminal fuse (which sets reclaimStopped) or a stop that landed while the
	// request was waiting for the executor must not begin even L1.
	if t.iosMemoryFuseStopRequested() {
		t.abandonZeroIdleRequest(request)
		return
	}
	if request.runtimeOnly && t.policyActive() {
		// For a bound iOS fuse, the sustained zero-idle pass is the sole
		// automatic empty-idle reclaim. The legacy below-resume quiet pass must
		// not run below 33 MiB or consume the shared one-shot before 30 seconds.
		t.abandonZeroIdleRequest(request)
		return
	}
	before := t.readFootprint()
	if t.claimIOSMemoryFuseReading(before) {
		return
	}
	ctx := context.Background()
	// cacheEntries stays -1 unless L1 actually ran and reported: "this pass has no cache count" and
	// "the cache pass removed nothing" are different facts, and the recorder preserves the difference.
	cacheEntries := -1
	// layers records what actually EXECUTED, not what the ladder was willing to consider. The old
	// code recorded "runtime" even when shouldFreeOSMemory said no and no GC ran, which made the
	// report claim the most expensive layer on a pass that never reached it. The recorded stage is
	// derived from this list, so the stage is the last layer the pass really reached.
	layers := make([]string, 0, 3)

	// The quiet phase: below the resume line, the runtime layer is the only one that owns the
	// retention being chased. See quietOpportunityLocked.
	if request.runtimeOnly {
		if t.iosMemoryFuseStopRequested() {
			t.abandonZeroIdleRequest(request)
			return
		}
		allowed, gate := t.evaluateFreeOSMemoryGate(request.sample, "quiet")
		if trace != nil {
			trace.gcGate = gate
		}
		if allowed {
			if !t.zeroIdleRequestCurrent(request) {
				if trace != nil {
					trace.add(MemoryDiagnosticReclaimStep{
						Name: reclaimLayerRuntime, Executed: false, Outcome: "activity-resumed",
						Reason: gate.Reason, BeforeBytes: before.bytes, Measured: before.measured,
					})
					trace.outcome = "activity-resumed"
					t.stageReclaimAttempt(reclaimActionKindIdle, trace, before)
				}
				t.abandonZeroIdleRequest(request)
				return
			}
			if t.iosMemoryFuseStopRequested() {
				t.abandonZeroIdleRequest(request)
				return
			}
			t.freeOSMemoryNowFor("quiet")
			layers = append(layers, reclaimLayerRuntime)
			if trace != nil {
				after := t.readFootprint()
				_ = t.claimIOSMemoryFuseReading(after)
				trace.add(MemoryDiagnosticReclaimStep{
					Name: reclaimLayerRuntime, Executed: true, Outcome: "ran",
					Reason: gate.Reason, BeforeBytes: before.bytes, AfterBytes: after.bytes,
					Measured: before.measured && after.measured,
				})
				trace.outcome = "completed"
				t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, " (quiet)"), cacheEntries, trace)
				return
			}
		} else if !request.zeroIdleEpisode.IsZero() {
			// The runtime gate was true when this quiet pass was submitted but the live
			// reclaimable figure (or the measured footprint) declined by execution time.
			// No layer ran: return the episode's one-shot so crossing 23 MiB can still
			// reach L1/L2, and leave lastRelease stamped so the quiet retry stays rate
			// limited. Recording an empty action would claim a release that never ran.
			if trace != nil {
				trace.add(MemoryDiagnosticReclaimStep{
					Name: reclaimLayerRuntime, Executed: false, Outcome: "gate-denied",
					Reason: gate.Reason, BeforeBytes: before.bytes, Measured: before.measured,
				})
				trace.outcome = "gate-denied"
				trace.stopReason = "quiet-gate-denied-abandoned-episode"
				t.stageReclaimAttempt(reclaimActionKindIdle, trace, before)
			}
			t.abandonZeroIdleRequest(request)
			return
		} else if trace != nil {
			trace.add(MemoryDiagnosticReclaimStep{
				Name: reclaimLayerRuntime, Executed: false, Outcome: "gate-denied",
				Reason: gate.Reason, BeforeBytes: before.bytes, Measured: before.measured,
			})
		}
		after := t.readFootprint()
		_ = t.claimIOSMemoryFuseReading(after)
		if trace != nil {
			if !allowed {
				trace.outcome = "gate-denied"
				trace.stopReason = "quiet-gate-denied"
				trace.gcGate = gate
			}
			t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, " (quiet)"), cacheEntries, trace)
		} else {
			t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, " (quiet)"), cacheEntries)
		}
		return
	}

	// L1: expired cache entries. This is deliberately first: it has no connection ownership at all.
	if t.trimCaches != nil {
		cacheEntries = t.trimCaches(ctx)
		layers = append(layers, reclaimLayerCache)
		afterCache := t.readFootprint()
		if t.claimIOSMemoryFuseReading(afterCache) {
			return
		}
		if trace != nil {
			trace.add(MemoryDiagnosticReclaimStep{
				Name: reclaimLayerCache, Executed: true, Outcome: "ran",
				BeforeBytes: before.bytes, AfterBytes: afterCache.bytes,
				Measured:            before.measured && afterCache.measured,
				CacheEntriesRemoved: cacheEntries, CacheEntriesKnown: cacheEntries >= 0,
			})
		}
		// droppedBytes reports zero for an unmeasured side, so a failed reading can never be
		// mistaken for the floor being reached: the ladder continues to L2/L3 instead of ending on
		// a gain nobody measured. The thorough pass never ends here: a cache trim that pays still
		// leaves the idle pools to ask and the runtime decision is made after they answered.
		if !request.thorough {
			if gain := droppedBytes(before, afterCache); gain >= defaultIdleBenefitFloor {
				if trace != nil {
					trace.stopReason = "floor-reached-after-cache"
					trace.outcome = "completed"
					t.finishLayeredReclaim(reclaimActionKindIdle, before, afterCache, layeredStage(layers, ""), cacheEntries, trace)
				} else {
					t.finishLayeredReclaim(reclaimActionKindIdle, before, afterCache, layeredStage(layers, ""), cacheEntries)
				}
				return
			}
		}
	} else if trace != nil {
		trace.add(MemoryDiagnosticReclaimStep{
			Name: reclaimLayerCache, Executed: false, Outcome: "no-capability",
			Reason: "trimCaches is nil", BeforeBytes: before.bytes, Measured: before.measured,
		})
	}

	if request.thorough && !t.zeroIdleRequestCurrent(request) {
		// New business arrived after L1 (which owns no socket and is harmless). Do not
		// touch pools or force a collection for the now-stale empty episode; give its
		// latch back so the new episode keeps its own chance.
		afterCache := t.readFootprint()
		_ = t.claimIOSMemoryFuseReading(afterCache)
		if trace != nil {
			trace.stopReason = "activity-resumed-after-cache"
			trace.outcome = "activity-resumed"
			t.finishLayeredReclaim(reclaimActionKindIdle, before, afterCache, layeredStage(layers, " (activity resumed)"), cacheEntries, trace)
		} else {
			t.finishLayeredReclaim(reclaimActionKindIdle, before, afterCache, layeredStage(layers, " (activity resumed)"), cacheEntries)
		}
		t.abandonZeroIdleRequest(request)
		return
	}

	// A crisis observed while the cheap layer was running must not wait for a pool walk it does not
	// need. The layer boundary is the cancellation point: the caches are already trimmed, so ending
	// here loses nothing and lets the destructive pass take the executor immediately.
	if t.crisisQueued() {
		afterCache := t.readFootprint()
		_ = t.claimIOSMemoryFuseReading(afterCache)
		if trace != nil {
			trace.stopReason = "crisis-pending-after-cache"
			trace.add(MemoryDiagnosticReclaimStep{Name: "boundary", Executed: false, Outcome: "crisis-pending"})
		}
		t.finishLayeredReclaim(reclaimActionKindIdle, before, afterCache, layeredStage(layers, " (crisis pending)"), cacheEntries, trace)
		// The queued crisis decides whether it consumes this episode: a full destructive
		// reset does, but a report-only or a cheap-phase-revoked crisis does not cover
		// L2 and must not leave the thorough request's latch spent with no pass to show.
		t.abandonZeroIdleRequest(request)
		return
	}

	// L2: idle pools. On the ordinary path this may cost a handshake, so it only runs when the
	// cheap layer did not already reach the benefit floor. The thorough pass always asks it (and
	// uses the history-free, walk-level-budget-capable executor when the manager provides one).
	poolsRan := false
	if t.trimMemory != nil {
		t.trimMemory(ctx)
		layers = append(layers, reclaimLayerPools)
		poolsRan = true
	} else if t.trimIdlePools != nil {
		t.trimIdlePools(ctx)
		layers = append(layers, reclaimLayerPools)
		poolsRan = true
	} else if t.network != nil {
		t.network.TrimMemory(ctx)
		layers = append(layers, reclaimLayerPools)
		poolsRan = true
	}
	afterPools := t.readFootprint()
	if t.claimIOSMemoryFuseReading(afterPools) {
		return
	}
	if trace != nil {
		step := MemoryDiagnosticReclaimStep{
			Name: reclaimLayerPools, Executed: poolsRan, BeforeBytes: before.bytes,
			AfterBytes: afterPools.bytes, Measured: before.measured && afterPools.measured,
		}
		if poolsRan {
			step.Outcome = "ran"
		} else {
			step.Outcome = "no-capability"
			step.Reason = "no trimMemory/trimIdlePools/network capability"
			step.AfterBytes = 0
			step.Measured = false
		}
		trace.add(step)
	}
	if !request.thorough {
		if gain := droppedBytes(before, afterPools); gain >= defaultIdleBenefitFloor {
			if trace != nil {
				trace.stopReason = "floor-reached-after-pools"
				trace.outcome = "completed"
				t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, ""), cacheEntries, trace)
			} else {
				t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, ""), cacheEntries)
			}
			return
		}
	}

	if request.thorough && !t.zeroIdleRequestCurrent(request) {
		afterPools = t.readFootprint()
		_ = t.claimIOSMemoryFuseReading(afterPools)
		if trace != nil {
			trace.stopReason = "activity-resumed-after-pools"
			trace.outcome = "activity-resumed"
			t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, " (activity resumed)"), cacheEntries, trace)
		} else {
			t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, " (activity resumed)"), cacheEntries)
		}
		t.abandonZeroIdleRequest(request)
		return
	}

	// Same cancellation point before the most expensive action. A reset already queued behind this
	// pass will do the runtime work itself.
	if t.crisisQueued() {
		afterPools = t.readFootprint()
		_ = t.claimIOSMemoryFuseReading(afterPools)
		if trace != nil {
			trace.stopReason = "crisis-pending-after-pools"
			trace.add(MemoryDiagnosticReclaimStep{Name: "boundary", Executed: false, Outcome: "crisis-pending"})
		}
		t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, " (crisis pending)"), cacheEntries, trace)
		t.abandonZeroIdleRequest(request)
		return
	}

	if request.thorough && !t.zeroIdleRequestCurrent(request) {
		afterPools = t.readFootprint()
		_ = t.claimIOSMemoryFuseReading(afterPools)
		if trace != nil {
			trace.stopReason = "activity-resumed-after-pools"
			trace.outcome = "activity-resumed"
			t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, " (activity resumed)"), cacheEntries, trace)
		} else {
			t.finishLayeredReclaim(reclaimActionKindIdle, before, afterPools, layeredStage(layers, " (activity resumed)"), cacheEntries)
		}
		t.abandonZeroIdleRequest(request)
		return
	}

	// L3: the runtime. FreeOSMemory is a forced GC plus scavenge, and it is the most expensive
	// action available short of a network reset. It must have a reason beyond "the first two layers
	// were quiet": real pressure at/above armed, or idle Go pages the runtime itself reports.
	//
	// The thorough pass evaluates that reason from the fresh post-L2 footprint instead of the
	// trigger-time sample: the holders have just released references, and whether there is now a
	// reason to collect is a question about that state, not about what the process looked like
	// before the walk.
	gateSample := request.sample
	if request.thorough {
		gateSample = memorySample{usage: afterPools.bytes, footprintUnavailable: !afterPools.measured}
	}
	gateAllowed, gate := t.evaluateFreeOSMemoryGate(gateSample, "idle")
	if trace != nil {
		trace.gcGate = gate
	}
	if sink := t.layeredResultSink; sink != nil && !gateAllowed && gate == nil {
		// With diagnostics disabled evaluateFreeOSMemoryGate returns no gate object; the only
		// false branch there is below-armed-with-reclaimable-below-floor. Preserve that
		// admission rejection reason for a no-layer result instead of losing it with the trace.
		sink.NoLayerReason = "below-armed-and-runtime-reclaimable-below-floor"
	}
	if gateAllowed {
		if !t.zeroIdleRequestCurrent(request) {
			// shouldFreeOSMemory reads the runtime's reclaimable figure (and can take
			// time). New business may have arrived during that L3 decision: do not run
			// the forced collection. Keep the L1/L2 that actually ran as one partial
			// action and give the episode's latch back.
			after := t.readFootprint()
			_ = t.claimIOSMemoryFuseReading(after)
			if trace != nil {
				trace.add(MemoryDiagnosticReclaimStep{
					Name: reclaimLayerRuntime, Executed: false, Outcome: "activity-resumed",
					Reason: gate.Reason, BeforeBytes: before.bytes, Measured: before.measured,
				})
				trace.stopReason = "activity-resumed-after-runtime-gate"
				trace.outcome = "activity-resumed"
				t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, " (activity resumed)"), cacheEntries, trace)
			} else {
				t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, " (activity resumed)"), cacheEntries)
			}
			t.abandonZeroIdleRequest(request)
			return
		}
		if t.iosMemoryFuseStopRequested() {
			t.abandonZeroIdleRequest(request)
			return
		}
		t.freeOSMemoryNowFor("idle")
		layers = append(layers, reclaimLayerRuntime)
	}
	after := t.readFootprint()
	if t.claimIOSMemoryFuseReading(after) {
		return
	}
	if trace != nil {
		if gateAllowed {
			trace.add(MemoryDiagnosticReclaimStep{
				Name: reclaimLayerRuntime, Executed: true, Outcome: "ran",
				Reason: gate.Reason, BeforeBytes: before.bytes, AfterBytes: after.bytes,
				Measured: before.measured && after.measured,
			})
			trace.outcome = "completed"
		} else {
			trace.add(MemoryDiagnosticReclaimStep{
				Name: reclaimLayerRuntime, Executed: false, Outcome: "gate-denied",
				Reason: gate.Reason, BeforeBytes: before.bytes, AfterBytes: after.bytes,
				Measured: before.measured && after.measured,
			})
			trace.stopReason = "runtime-gate-denied"
			trace.outcome = "gate-denied"
		}
		t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, ""), cacheEntries, trace)
	} else {
		t.finishLayeredReclaim(reclaimActionKindIdle, before, after, layeredStage(layers, ""), cacheEntries)
	}
}

// runPostCloseReclaim is the EXPLICIT pass the daemon requests after the user closed every
// connection. It is the same L1/L2 walk with two deliberate differences:
//
//   - it does not stop at the first layer that reaches the 512 KiB floor. A cache trim that pays
//     still leaves the idle-pool references and the free heap spans the close produced, and the
//     point of the request is to release what the close left behind;
//   - it runs one forced GC afterwards unconditionally. The ordinary L3 gate measures
//     /memory/classes/heap/free, which can legitimately read zero while an L2 walk has just
//     dropped a large reference graph (the reason the old path collected nothing), and the explicit
//     request is the evidence that a collection is wanted. The collection is the only expensive
//     step here and it is throttled by the request rate, not skipped by a metric that cannot see
//     the references the walk just released.
//
// It never resets the network, never dials, never publishes Critical and never touches the health
// flow ownership: it reuses exactly the two non-destructive capabilities the idle ladder already
// uses.
func (t *adaptiveTimer) runPostCloseReclaim(copyBatches []*postCloseBatchParty) {
	t.releaseAccess.Lock()
	defer t.releaseAccess.Unlock()
	t.runPostCloseReclaimLocked(copyBatches)
}

func (t *adaptiveTimer) runPostCloseReclaimLocked(copyBatches []*postCloseBatchParty) {
	continuation := t.takePostCloseContinuation()
	if continuation == nil {
		// A crisis queued before this pass starts outranks it, and a stopped lifecycle must not touch
		// a single owner. This check lives in the layer runner so it runs before the first owner is
		// touched; a crisis found here does not consume the pass: the whole continuation is handed
		// to the crisis pass, which either covers it with the reset or revokes itself and completes it.
		continuation = &postCloseContinuation{
			before:       t.readFootprint(),
			operationID:  t.operationID,
			copyBatches:  copyBatches,
			cacheEntries: -1,
			layers:       make([]string, 0, 3),
		}
	}
	if t.claimIOSMemoryFuseReading(continuation.before) {
		return
	}
	t.runPostCloseLayersLocked(continuation)
}

// postCloseContinuation is the part of an explicit pass that is still owed after a queued crisis
// ended the pass at a layer boundary.
//
// # Why the layers travel instead of being re-run
//
// The pass is measured from one baseline and the layers have different costs: L1 is a cache walk, L2
// may close idle sockets, L3 is a forced GC. Re-running the whole ladder after a revoked crisis would
// re-walk the layers that already ran and would charge them to a second action. Keeping the layer
// position lets the completion run EXACTLY the layers that did not execute, which is what "the
// revocation only cancels the crisis-specific action" means here.
type postCloseContinuation struct {
	// before is the baseline the resumed part is measured from. It is re-read when the continuation
	// resumes, so a destructive pass that ran in between (the report-only branch) is not credited to
	// the explicit pass.
	before footprintReading
	// operationID is the control-plane operation that asked for this pass, carried across a
	// preemption so the completion record names the same operation as the request.
	operationID string
	// copyBatches are the owner credentials of every operation merged into this pass. They travel
	// with the continuation through crisis preemption; each party has its own covered verdict set
	// at the actual GC boundary.
	copyBatches []*postCloseBatchParty
	// cacheEntries is the L1 count for THIS SEGMENT, or -1 when this segment did not run L1. A
	// handoff starts a new segment: the count of the part that already ran stays on that record and
	// is not copied here, which is what keeps "one trim, one count" true across a preemption.
	cacheEntries int
	// layers names the layers that THIS SEGMENT executed, in order; it is what the record's stage
	// derives from. A handoff starts empty, so the completion cannot re-report the layers the
	// interrupted part already recorded.
	layers []string
	// next is the layer the resumed part starts at.
	next postCloseLayer
}

// postCloseLayer positions the explicit ladder. The order matches the idle ladder; the constants are
// positional because a continuation resumes at the first layer that did not run.
type postCloseLayer int

const (
	postCloseLayerCache postCloseLayer = iota
	postCloseLayerPools
	postCloseLayerRuntime
	postCloseLayerDone
)

// takePostCloseContinuation removes the owed layers, if any, from the timer.
func (t *adaptiveTimer) takePostCloseContinuation() *postCloseContinuation {
	t.access.Lock()
	defer t.access.Unlock()
	continuation := t.postCloseResume
	t.postCloseResume = nil
	return continuation
}

// holdPostCloseContinuation stores the owed layers for the pass that follows this boundary.
//
// # The stop decision and the write-back are ONE critical section
//
// stop() sets reclaimStopped and clears this slot under t.access, then joins the worker. The
// write-back therefore has to take the same lock and re-check the flag INSIDE it: either it
// stores before stop() clears (and the clear removes it), or it stores after (and sees
// reclaimStopped, so it drops it). An earlier version checked reclaimStopped outside the lock,
// so a worker parked between that check and the store could write a continuation back onto a
// timer whose stop() had already returned. That is what the C2 handoff probe reproduced: the
// slot was empty inside stop() and non-empty after the joined worker finished. A late callback
// from a retired timer is now dropped unconditionally, and the new owner never inherits work
// that belongs to the old lifecycle.
//
// # The stored continuation is a SEGMENT, not the whole pass
//
// The layers and the L1 count in continuation belong to the part that just ran and
// finishLayeredReclaim has already charged them to that action. The completion records only
// the layers it executes and only the gains it measures, so one cache trim is reported once
// (the C2 red case reported the same L1 count of 9 in both records).
func (t *adaptiveTimer) holdPostCloseContinuation(continuation *postCloseContinuation) {
	if hook := t.holdPostCloseHook; hook != nil {
		hook()
	}
	segment := *continuation
	segment.cacheEntries = -1
	segment.layers = nil
	t.access.Lock()
	defer t.access.Unlock()
	if t.reclaimStopped {
		// There is no later pass to give these layers to, and stop() already cleared whatever
		// was in the slot. Dropping here is what makes the late write-back harmless.
		return
	}
	t.postCloseResume = &segment
}

// reclaimIsStopped reports whether the lifecycle has ended. Unlike crisisQueued it does not conflate
// a stop with a queued crisis, which the continuation decision has to keep apart.
func (t *adaptiveTimer) reclaimIsStopped() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return t.reclaimStopped
}

// postClosePreempted reports whether a queued crisis that is NOT the one currently running owns the
// executor. The exclusion matters: the resumed pass runs inside the crisis' own executor slot, so the
// running crisis must not be read as a new preemption and abort the completion it just enabled.
func (t *adaptiveTimer) postClosePreempted() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return t.crisisInFlight && t.inFlightReclaim != reclaimCrisis
}

// postCloseMustYield reports whether the explicit pass has to stop at its next layer boundary.
func (t *adaptiveTimer) postCloseMustYield() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return t.reclaimStopped || (t.crisisInFlight && t.inFlightReclaim != reclaimCrisis)
}

// runPostCloseLayersLocked runs the explicit layers from continuation.next and records the pass.
//
// # Where it may stop
//
// At a layer boundary, never inside a layer: a queued crisis (or a stop) ends the pass at the boundary
// so the destructive action does not wait for a pool walk it does not need. A crisis never consumes
// the layers it interrupted: they are kept as a continuation and handed to the crisis pass. A stop
// discards them with the rest of the lifecycle's queued work.
func (t *adaptiveTimer) runPostCloseLayersLocked(continuation *postCloseContinuation) {
	ctx := context.Background()
	// The continuation owns the identity: a pass resumed after a crisis must still name the
	// operation that asked for it, not the operation that preempted it.
	t.operationID = continuation.operationID
	var trace *memoryDiagnosticReclaimTrace
	if t.memoryDiagnosticsEnabled() {
		trace = &memoryDiagnosticReclaimTrace{variant: "post-close", actionID: t.newMemoryDiagnosticReclaimID(reclaimActionKindPostClose)}
		finishDiagnosticAction := t.enterReclaimDiagnosticAction(trace.actionID)
		defer finishDiagnosticAction()
	}
	started := len(continuation.layers) > 0
	// A pass that has not touched an owner yet records nothing when it is cancelled: there is no
	// measured action, and the old contract also returned silently here.
	if !started && t.reclaimIsStopped() {
		return
	}
	for continuation.next < postCloseLayerDone {
		if started && t.postCloseMustYield() {
			after := t.readFootprint()
			_ = t.claimIOSMemoryFuseReading(after)
			suffix := " (stopped)"
			if !t.reclaimIsStopped() {
				// A queued crisis owns the remaining layers now; keep them for the pass that
				// follows. The handoff itself re-checks the stop under the lock, so the suffix is
				// re-derived after it: the worker may have been stopped inside that window.
				t.holdPostCloseContinuation(continuation)
				if t.reclaimIsStopped() {
					suffix = " (stopped)"
				} else {
					suffix = " (crisis pending)"
				}
			}
			if trace != nil {
				if suffix == " (stopped)" {
					trace.stopReason = "stopped"
					trace.outcome = "stopped"
				} else {
					trace.stopReason = "crisis-pending"
					trace.outcome = "crisis-pending"
				}
				trace.add(MemoryDiagnosticReclaimStep{Name: "boundary", Executed: false, Outcome: trace.stopReason})
				t.finishLayeredReclaim(reclaimActionKindPostClose, continuation.before, after, layeredStage(continuation.layers, suffix), continuation.cacheEntries, trace)
			} else {
				t.finishLayeredReclaim(reclaimActionKindPostClose, continuation.before, after, layeredStage(continuation.layers, suffix), continuation.cacheEntries)
			}
			return
		}
		if !started && t.postClosePreempted() {
			// Nothing ran, so nothing can be recorded; the whole pass is owed to the crisis.
			t.holdPostCloseContinuation(continuation)
			if trace != nil {
				trace.outcome = "preempted-before-start"
				trace.stopReason = "crisis-pending"
				t.stageReclaimAttempt(reclaimActionKindPostClose, trace, continuation.before)
			}
			return
		}
		started = true
		switch continuation.next {
		case postCloseLayerCache:
			if t.trimCaches != nil {
				var stepBefore footprintReading
				if trace != nil {
					stepBefore = t.readFootprint()
					if t.claimIOSMemoryFuseReading(stepBefore) {
						return
					}
				}
				continuation.cacheEntries = t.trimCaches(ctx)
				continuation.layers = append(continuation.layers, reclaimLayerCache)
				if trace != nil {
					stepAfter := t.readFootprint()
					if t.claimIOSMemoryFuseReading(stepAfter) {
						return
					}
					trace.add(MemoryDiagnosticReclaimStep{
						Name: reclaimLayerCache, Executed: true, Outcome: "ran",
						BeforeBytes: stepBefore.bytes, AfterBytes: stepAfter.bytes,
						Measured:            stepBefore.measured && stepAfter.measured,
						CacheEntriesRemoved: continuation.cacheEntries,
						CacheEntriesKnown:   continuation.cacheEntries >= 0,
					})
				}
			} else if trace != nil {
				trace.add(MemoryDiagnosticReclaimStep{Name: reclaimLayerCache, Executed: false, Outcome: "no-capability", Reason: "trimCaches is nil"})
			}
			continuation.next = postCloseLayerPools
		case postCloseLayerPools:
			var stepBefore footprintReading
			if trace != nil {
				stepBefore = t.readFootprint()
				if t.claimIOSMemoryFuseReading(stepBefore) {
					return
				}
			}
			if t.trimMemory != nil {
				t.trimMemory(ctx)
				continuation.layers = append(continuation.layers, reclaimLayerPools)
			} else if t.network != nil {
				t.network.TrimMemory(ctx)
				continuation.layers = append(continuation.layers, reclaimLayerPools)
			}
			if trace != nil {
				ran := len(continuation.layers) > 0 && continuation.layers[len(continuation.layers)-1] == reclaimLayerPools
				step := MemoryDiagnosticReclaimStep{Name: reclaimLayerPools, Executed: ran, BeforeBytes: stepBefore.bytes}
				if ran {
					stepAfter := t.readFootprint()
					if t.claimIOSMemoryFuseReading(stepAfter) {
						return
					}
					step.Outcome = "ran"
					step.AfterBytes = stepAfter.bytes
					step.Measured = stepBefore.measured && stepAfter.measured
				} else {
					step.Outcome = "no-capability"
					step.Reason = "no trimMemory/network capability"
				}
				trace.add(step)
			}
			continuation.next = postCloseLayerRuntime
		case postCloseLayerRuntime:
			// This is the actual reclaim boundary: owners already returned BEFORE this GC are
			// covered by it (including a runtime layer reached after crisis took over).
			var stepBefore footprintReading
			if trace != nil {
				stepBefore = t.readFootprint()
				if t.claimIOSMemoryFuseReading(stepBefore) {
					return
				}
			}
			for _, party := range continuation.copyBatches {
				if party != nil && !party.covered && party.batch != nil && party.batch.Remaining() == 0 {
					party.covered = true
				}
			}
			t.freeOSMemoryNowFor("post-close")
			continuation.layers = append(continuation.layers, reclaimLayerRuntime)
			if trace != nil {
				stepAfter := t.readFootprint()
				if t.claimIOSMemoryFuseReading(stepAfter) {
					return
				}
				trace.add(MemoryDiagnosticReclaimStep{
					Name: reclaimLayerRuntime, Executed: true, Outcome: "ran",
					BeforeBytes: stepBefore.bytes, AfterBytes: stepAfter.bytes,
					Measured: stepBefore.measured && stepAfter.measured,
				})
			}
			continuation.next = postCloseLayerDone
		}
	}
	after := t.readFootprint()
	if t.claimIOSMemoryFuseReading(after) {
		return
	}
	if trace != nil {
		trace.outcome = "completed"
		t.finishLayeredReclaim(reclaimActionKindPostClose, continuation.before, after, layeredStage(continuation.layers, ""), continuation.cacheEntries, trace)
	} else {
		t.finishLayeredReclaim(reclaimActionKindPostClose, continuation.before, after, layeredStage(continuation.layers, ""), continuation.cacheEntries)
	}
	t.observePostCloseDrainCompletion(continuation.copyBatches)
}

// resumePostCloseContinuationLocked completes the layers an interrupted explicit pass still owes.
// The caller holds releaseAccess (the crisis pass does), so the layers keep the same serialisation
// they have on the reclaim executor.
func (t *adaptiveTimer) resumePostCloseContinuationLocked() {
	t.resumePostCloseContinuation(t.takePostCloseContinuation())
}

// resumePostCloseContinuation is the body, for a caller that already took the continuation. The
// report-only branch takes it before deciding how many collections to run, so ownership of the
// owed layers and the collection decision are one step rather than a check followed by a take.
func (t *adaptiveTimer) resumePostCloseContinuation(continuation *postCloseContinuation) {
	if continuation == nil {
		return
	}
	// Re-baseline: the completion is measured from now, so work done by a destructive pass that ran
	// first is not credited to the explicit pass.
	continuation.before = t.readFootprint()
	if t.claimIOSMemoryFuseReading(continuation.before) {
		return
	}
	t.runPostCloseLayersLocked(continuation)
}

// discardPostCloseContinuation drops owed layers that a destructive pass already covered. A reset
// flushes the cache, retires every reusable pool through ReleaseMemory and forces a GC - exactly the
// three layers the explicit pass was going to run - so running them again would only repeat a GC and
// a pool walk on a network that has already been rebuilt.
func (t *adaptiveTimer) discardPostCloseContinuation() {
	continuation := t.takePostCloseContinuation()
	if continuation == nil {
		return
	}
	t.logger.Trace("post-close reclaim: remaining layers covered by the crisis reset, after ",
		layeredStage(continuation.layers, ""))
	// The reset's GC covered the layers but not necessarily this captured owner batch: if its
	// copies were still held when that GC ran, keep the same operation's unfinished obligation.
	for _, party := range continuation.copyBatches {
		if party != nil && !party.covered && party.batch != nil {
			t.addPostCloseLateObservation(party.operationID, party.batch)
		}
	}
}

// finishLayeredReclaim applies the low-yield rule and records the action.
//
// # The recorded numbers are the ones the decision used
//
// lowYield is computed from the same before/after pair the record carries, so a reader can re-derive
// the cooldown decision instead of taking a boolean on trust. The cooldown itself is unchanged: it is
// still what makes a footprint at its floor stop costing a trim per sample, and the record exists so
// a report can explain why a pass did not run rather than only that it did not.
//
// # An unmeasured pair does not decide anything
//
// A failed platform read is not a pair. It is not credited as a gain (the subtraction would turn the
// failure value into a release), it is not classified as low yield and it does not start the cooldown:
// the same rule the poll's state machine applies to an unmeasurable footprint. The record still says
// what EXECUTED, because the layers did run; its stage carries "(unmeasured)" so a reader cannot
// mistake the zero gain for a measured one, and no measurement flag is invented for it.
//
// cacheEntries is the L1 count for THIS SEGMENT, or -1 when this segment did not run L1. A hit on
// the cheap layer is charged to the action that ran it and not copied into a later completion:
// "the cache pass removed 12 entries" and "the pools then returned the floor" are two measured
// segments (two records) when a crisis preempted the pass between them, and one record with the
// cache count when the same pass reached both. Otherwise one trim would appear once per segment and
// the report would claim work the completion never did (the C2 red case reported 9 twice).
// recordOperationID names the operation a record belongs to. Only the explicit post-close pass has
// one: idle, pressure and crisis are not requested by a control-plane operation, and naming the
// running operation there would link records that were never asked for.
func (t *adaptiveTimer) recordOperationID(kind string) string {
	if kind != reclaimActionKindPostClose {
		return ""
	}
	return t.operationID
}

func (t *adaptiveTimer) finishLayeredReclaim(kind string, before footprintReading, after footprintReading, stage string, cacheEntries int, traces ...*memoryDiagnosticReclaimTrace) {
	var trace *memoryDiagnosticReclaimTrace
	if len(traces) > 0 {
		trace = traces[0]
	}
	measured := before.measured && after.measured
	gain := droppedBytes(before, after)
	lowYield := false
	if measured {
		lowYield = after.bytes+defaultIdleBenefitFloor >= before.bytes
	}
	gcTrigger := ""
	gcMode := ""
	if strings.HasPrefix(stage, reclaimLayerRuntime) {
		gcMode = "forced"
		switch kind {
		case reclaimActionKindIdle:
			gcTrigger = "idle"
			if strings.Contains(stage, "(quiet)") {
				gcTrigger = "quiet"
			}
		case reclaimActionKindPostClose:
			gcTrigger = "post-close"
		}
	}
	if !measured {
		stage += " (unmeasured)"
	}
	now := t.clockNow()
	var cooldownUntil time.Time
	t.access.Lock()
	t.lastGCCycles = readGCCycles()
	if lowYield {
		// The footprint is at its floor for this layer set. Back off instead of repeating the same
		// work on the next sample; a crisis path does not consult this cooldown.
		cooldownUntil = now.Add(t.idleReclaimCooldown())
		t.idleCooldownUntil = cooldownUntil
	}
	t.access.Unlock()

	actionID := ""
	if trace != nil {
		actionID = trace.actionID
	}
	if sink := t.layeredResultSink; actionID == "" && sink != nil {
		// With diagnostics off there is no trace from runIdleReclaimLocked, but a
		// Director-selected ordinary action still owns its planner ActionID. The wrapper
		// pre-fills that ID on the sink before calling the executor; the legacy record and
		// the Director receipt must carry the same identity.
		actionID = sink.ActionID
	}
	if actionID == "" && t.memoryDiagnosticsEnabled() {
		if trace == nil {
			trace = &memoryDiagnosticReclaimTrace{variant: kind}
		}
		trace.actionID = t.newMemoryDiagnosticReclaimID(kind)
		actionID = trace.actionID
		finishDiagnosticAction := t.enterReclaimDiagnosticAction(actionID)
		defer finishDiagnosticAction()
	}
	if sink := t.layeredResultSink; sink != nil {
		// layeredStage names the last layer that actually executed, or "none"; it is the same
		// value the reclaim record gets. With diagnostics on, trace.steps has the per-layer
		// detail; with diagnostics off the stage is still an exact executed/no-layer summary.
		layerRan := !strings.HasPrefix(stage, "none")
		gcRan := strings.HasPrefix(stage, reclaimLayerRuntime)
		if trace != nil {
			layerRan = false
			gcRan = false
			for _, step := range trace.steps {
				if !step.Executed {
					continue
				}
				layerRan = true
				if step.Name == reclaimLayerRuntime {
					gcRan = true
				}
			}
		}
		noLayerReason := sink.NoLayerReason
		if !layerRan && trace != nil {
			traceReason := trace.gateReason()
			if traceReason == "" {
				traceReason = trace.stopReason
			}
			if traceReason != "" {
				noLayerReason = traceReason
			}
		}
		if layerRan {
			noLayerReason = ""
		}
		*sink = layeredReclaimResult{
			Recorded:            true,
			ActionID:            actionID,
			At:                  now,
			Measured:            measured,
			LowYield:            lowYield,
			BeforeBytes:         before.bytes,
			AfterBytes:          after.bytes,
			GainBytes:           gain,
			Stage:               stage,
			CooldownUntil:       cooldownUntil,
			LayerRan:            layerRan,
			GCRan:               gcRan,
			NoLayerReason:       noLayerReason,
			CacheEntriesRemoved: cacheEntries,
			CacheEntriesKnown:   cacheEntries >= 0,
		}
	}
	t.reclaim.record(reclaimActionRecord{
		Kind:                kind,
		ActionID:            actionID,
		Source:              "service/oomkiller",
		Stage:               stage,
		At:                  now,
		BeforeBytes:         before.bytes,
		AfterBytes:          after.bytes,
		GainBytes:           gain,
		CacheEntriesRemoved: cacheEntries,
		CacheEntriesKnown:   cacheEntries >= 0,
		LowYield:            lowYield,
		CooldownUntil:       cooldownUntil,
		Mode:                t.policyMode.String(),
		OperationID:         t.recordOperationID(kind),
		GCTrigger:           gcTrigger,
		GCMode:              gcMode,
	})

	if t.memoryDiagnosticsEnabled() {
		if trace == nil {
			trace = &memoryDiagnosticReclaimTrace{}
		}
		variant := trace.variant
		if variant == "" {
			variant = kind
		}
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind:     MemoryDiagnosticEventReclaim,
			At:       now,
			ActionID: actionID,
			Reclaim: &MemoryDiagnosticReclaim{
				At:                  now,
				Kind:                kind,
				Variant:             variant,
				ActionID:            actionID,
				Source:              "service/oomkiller",
				Stage:               stage,
				BeforeBytes:         before.bytes,
				AfterBytes:          after.bytes,
				GainBytes:           gain,
				Measured:            measured,
				LowYield:            lowYield,
				BelowBenefitFloor:   measured && gain < defaultIdleBenefitFloor,
				CooldownUntil:       cooldownUntil,
				CacheEntriesRemoved: cacheEntries,
				CacheEntriesKnown:   cacheEntries >= 0,
				Mode:                t.policyMode.String(),
				OperationID:         t.recordOperationID(kind),
				GCTrigger:           gcTrigger,
				GCMode:              gcMode,
				Outcome:             trace.outcome,
				StopReason:          trace.stopReason,
				Steps:               trace.steps,
				GCGate:              trace.gcGate,
			},
		})
	}

	if kind == reclaimActionKindPostClose {
		// Logged at Info, not Trace: this is a user action and it is rate-limited, so it is both
		// rare and something a support trail must be able to find.
		t.logger.Info("post-close reclaim: stage=", stage, ", usage: ",
			byteformats.FormatMemoryBytes(before.bytes), " -> ", byteformats.FormatMemoryBytes(after.bytes),
			", delta ", byteformats.FormatMemoryBytes(gain))
		return
	}

	if !measured {
		t.logger.Trace("release via ", stage, ": the footprint read failed, no gain is credited and ",
			"the state is unchanged")
		return
	}

	switch {
	case gain >= defaultIdleBenefitFloor:
		t.logger.Trace("released idle memory via ", stage, ", usage: ", byteformats.FormatMemoryBytes(before.bytes),
			" -> ", byteformats.FormatMemoryBytes(after.bytes), ", delta ", byteformats.FormatMemoryBytes(gain))
	case gain > 0:
		t.logger.Trace("idle release via ", stage, " gained only ", byteformats.FormatMemoryBytes(gain),
			", cooling down for ", t.idleReclaimCooldown(), ", usage: ",
			byteformats.FormatMemoryBytes(before.bytes), " -> ", byteformats.FormatMemoryBytes(after.bytes))
	default:
		t.logger.Trace("idle release via ", stage, " made no measurable gain, cooling down for ",
			t.idleReclaimCooldown(), ", usage: ", byteformats.FormatMemoryBytes(after.bytes))
	}
}

// layeredStage names the last layer that ACTUALLY ran, with the reason the ladder stopped when it
// was preempted. An empty list is "none": no capability ran at all, and the record must not invent
// one.
func layeredStage(layers []string, suffix string) string {
	if len(layers) == 0 {
		return "none" + suffix
	}
	return layers[len(layers)-1] + suffix
}

// freeOSMemoryNow runs the one forced collection, through the test seam when present.
// notePostCloseCoverageBeforeGC snapshots, at the instant a real GC is about to start, which
// pending copy batches are already back to zero. Such a batch is covered by this GC and needs no
// follow-up; a batch that was still outstanding here stays uncovered even if it returns after the
// GC but before settlement. That distinction must use the GC-start snapshot, never a later read.
func (t *adaptiveTimer) notePostCloseCoverageBeforeGC() {
	t.access.Lock()
	defer t.access.Unlock()
	if t.reclaimStopped {
		return
	}
	// A real forced collection is about to run. Whether it is the idle/quiet runtime layer, a
	// crisis reset, the explicit post-close pass, or an allowed pressure retry, this is fresh
	// evidence for the pressure-only no-yield gate: clear the old strikes before the collection.
	// The pressure path records its new outcome after this GC returns.
	t.clearPressureGCGateLocked()
	if continuation := t.postCloseResume; continuation != nil {
		for _, party := range continuation.copyBatches {
			if party != nil && !party.covered && party.batch != nil && party.batch.Remaining() == 0 {
				party.covered = true
			}
		}
	}
	if len(t.postCloseLateObservations) > 0 {
		kept := t.postCloseLateObservations[:0]
		for _, observation := range t.postCloseLateObservations {
			if observation.batch != nil && observation.batch.Remaining() == 0 {
				continue // this GC covers the already-returned batch
			}
			kept = append(kept, observation)
		}
		t.postCloseLateObservations = kept
	}
}

func (t *adaptiveTimer) freeOSMemoryNow() {
	t.freeOSMemoryNowFor("")
}

// freeOSMemoryNowFor is the actual forced-GC entry. With diagnostics off it is byte-for-byte the
// old call sequence. With diagnostics on it takes ONE additional runtime/metrics.Read before and
// after the collection (never a second collection) and freezes the pressure ledger around it.
// The event is staged with only the observer leaf mutex and delivered after releaseAccess unlock.
func (t *adaptiveTimer) freeOSMemoryNowFor(trigger string) {
	if !t.memoryDiagnosticsEnabled() {
		t.notePostCloseCoverageBeforeGC()
		if t.freeOSMemory != nil {
			t.freeOSMemory()
			return
		}
		runtimeDebug.FreeOSMemory()
		return
	}
	at := t.clockNow()
	runtimeBefore := readMemoryDiagnosticRuntime()
	gateBefore := t.pressureGCGateSnapshot()
	t.notePostCloseCoverageBeforeGC()
	if t.freeOSMemory != nil {
		t.freeOSMemory()
	} else {
		runtimeDebug.FreeOSMemory()
	}
	runtimeAfter := readMemoryDiagnosticRuntime()
	gateAfter := t.pressureGCGateSnapshot()
	run := &MemoryDiagnosticGCRun{
		At:                 at,
		Trigger:            trigger,
		Mode:               "forced",
		Executed:           true,
		RuntimeBefore:      &runtimeBefore,
		RuntimeAfter:       &runtimeAfter,
		PressureGateBefore: memoryDiagnosticPressureGate(gateBefore),
		PressureGateAfter:  memoryDiagnosticPressureGate(gateAfter),
	}
	if runtimeBefore.Known && runtimeAfter.Known {
		if runtimeAfter.AutomaticCycles >= runtimeBefore.AutomaticCycles {
			run.AutomaticDelta = runtimeAfter.AutomaticCycles - runtimeBefore.AutomaticCycles
		}
		if runtimeAfter.ForcedCycles >= runtimeBefore.ForcedCycles {
			run.ForcedDelta = runtimeAfter.ForcedCycles - runtimeBefore.ForcedCycles
		}
		if runtimeAfter.TotalCycles >= runtimeBefore.TotalCycles {
			run.TotalDelta = runtimeAfter.TotalCycles - runtimeBefore.TotalCycles
		}
	}
	t.stageMemoryDiagnostic(MemoryDiagnosticEvent{Kind: MemoryDiagnosticEventGCRun, At: at, GCRun: run})
}

// clearPressureGCGateLocked gives the pressure-forced GC path a fresh emergency response. It is
// called only while t.access is held.
func (t *adaptiveTimer) clearPressureGCGateLocked() {
	t.pressureGCNoYield = 0
	t.pressureGCLevel = pressureStateNormal
	t.pressureGCWatermark = 0
	t.pressureGCMissingRetryUsed = 0
	t.pressureGCMissingRetryPending = false
	t.pressureGCRuntimeConsumed = 0
}

// pressureGCGate is the no-yield ledger snapshot a pressure pass carries across its own forced
// GC. freeOSMemoryNow's generic pre-GC hook clears the gate for a real collection; the pressure
// path must restore this ledger so a bounded missing-evidence retry stays counted after its GC.
type pressureGCGate struct {
	noYield          uint8
	level            pressureState
	watermark        uint64
	missingRetryUsed uint8
	missingPending   bool
	runtimeConsumed  uint64
}

func (t *adaptiveTimer) pressureGCGateSnapshot() pressureGCGate {
	t.access.Lock()
	defer t.access.Unlock()
	return pressureGCGate{
		noYield:          t.pressureGCNoYield,
		level:            t.pressureGCLevel,
		watermark:        t.pressureGCWatermark,
		missingRetryUsed: t.pressureGCMissingRetryUsed,
		missingPending:   t.pressureGCMissingRetryPending,
		runtimeConsumed:  t.pressureGCRuntimeConsumed,
	}
}

func (t *adaptiveTimer) restorePressureGCGateLocked(gate pressureGCGate) {
	t.pressureGCNoYield = gate.noYield
	t.pressureGCLevel = gate.level
	t.pressureGCWatermark = gate.watermark
	t.pressureGCMissingRetryUsed = gate.missingRetryUsed
	t.pressureGCMissingRetryPending = gate.missingPending
	t.pressureGCRuntimeConsumed = gate.runtimeConsumed
}

// runtimeReclaimableNow is the optional seam for the runtime's free Go heap spans. The idle L3
// gate and the pressure retry gate read the same number; nil uses the live runtime metric.
func (t *adaptiveTimer) runtimeReclaimableNow() uint64 {
	if t.runtimeReclaimable != nil {
		return t.runtimeReclaimable()
	}
	return readRuntimeReclaimableBytes()
}

// shouldForcePressureGC is the bounded-retry gate for the SYSTEM-pressure callback. The first
// pressure forced GC in an episode is always allowed. Once pressureGCMaxNoYield consecutive
// collections at the same pressure level produced less than the benefit floor, the next callback
// still flushes the cache and publishes Critical, but does not force another Go collection unless
// the runtime reports genuinely NEW reclaimable pages: at least the existing 512 KiB benefit
// floor above the reading already consumed by this no-yield episode (and therefore above the idle
// floor too). Small drift accumulates against the old consumed baseline; it is not consumed or
// reset until it reaches the floor. The same absolute reading staying high after a zero-gain GC
// is not new evidence. The return value also carries the runtime reading so the pressure path can
// charge it to pressureGCRuntimeConsumed after the outcome. The limited check deliberately
// ignores live t.state: an authority pressure publication writes Critical into t.state for
// admission while the next poll of the unchanged sample can return Warning (Armed); the no-yield
// ledger belongs to the recorded pre-publication measured band, not to that admission toggle.
// Everything else that can reopen the
// gate is recorded in notePressureGCObservationLocked / the explicit GC paths.
// The implementation is shouldForcePressureGCObserved in memory_diagnostics_wiring.go: the real
// gate and its optional frozen trace share one predicate chain, so the diagnostic cannot become
// a second evaluation of a quota-consuming gate.

// notePressureGCObservationLocked is the complete poll-side reopen rule for a suppressed
// pressure-GC gate. The GC measurement band is independent of admission state:
//
//   - a valid poll whose GC measurement band ENTERS Triggered (Critical) from a non-Critical
//     band is a real pressure escalation and clears the no-yield ledger;
//   - a valid poll whose GC measurement band EXITS Triggered (back to Armed/Normal) ends that
//     episode and clears the ledger, so a later new escalation can be handled again;
//   - inside the SAME Critical band, only a MEANINGFUL RISE above the high watermark reopens.
//     A fall 46 -> 41 MiB (or any other drop) is NOT new pressure evidence while still above the
//     35 MiB exit line: it must not clear the high watermark or refund the used GC quota, even
//     though hasMeaningfulDrop alone would be true. A later rise above the retained high
//     watermark (by hasMeaningfulRise's 10% / 16-byte floor) can reopen;
//   - between the non-critical Normal and Armed (Warning) bands, a band flip is not enough:
//     a MEANINGFUL usage rise against the no-yield watermark (hasMeaningfulRise, 10% / 16-byte
//     floor) reopens, while a meaningful drop clears only together with a CONFIRMED GC-band
//     change. A same-band Warning drop such as 34 -> 30 MiB (both still Armed) must retain its
//     high watermark/quota, exactly like a same-Critical drop. A few-KiB wobble across the
//     30 MiB Warning line is threshold noise and must not clear the strike ledger either.
//
// Whenever an observation reopens the quota with a real new peak (entering Critical, a Critical
// high-water rise, a non-critical meaningful rise, or a confirmed band-exit/drop baseline), the
// peak is recorded as the observed sample usage. A pressure action may execute later after the
// footprint has dipped: its outcome must never replace a higher confirmed peak with its lower
// execution-time reading (see notePressureReclaimOutcome's monotonic peak rule).
//
// The admission band itself toggling Critical (notifyPressure) and Warning (next unchanged poll)
// restores the recorded confirmed baseline and does not clear the ledger. One byte of drift is
// noise and does not reopen it. A missing footprint grants at most one bounded retry; it never
// clears the strike ledger, so repeated missing samples cannot reset the gate. It runs under
// t.access.
func (t *adaptiveTimer) notePressureGCObservationLocked(sample memorySample) {
	if !sample.footprintUnavailable {
		// Remember the last valid measurement so a missing-outcome gate still has a meaningful
		// usage watermark when validity returns (a missing sample itself must not lower it).
		t.pressureGCLastValidUsage = sample.usage
		// Only a valid measured poll may move the stable GC measurement band. Advance it from its
		// OWN previous band, never from admission t.state: notifyPressure raises t.state to
		// Critical and the 35 MiB admission exit line keeps a later 36 MiB sample Critical even
		// though the GC measurement ladder (still Armed below its 40 MiB trigger) has not risen.
		// The last-safe Triggered band from a missing sample is likewise admission-only.
		t.pressureGCConfirmedLevel = t.nextStateFrom(t.pressureGCConfirmedLevel, sample)
	}
	if t.pressureGCNoYield == 0 {
		return
	}
	if sample.footprintUnavailable {
		// An unavailable sample keeps the last-safe Triggered admission band, which can be
		// higher than the pre-publication measured band recorded in pressureGCLevel. It is not
		// evidence of a real state transition: handle only the bounded missing retry, never the
		// state-change clear below. Otherwise sustained missing samples in authority mode could
		// clear the ledger every poll again.
		if t.pressureGCMissingRetryUsed < pressureGCMaxMissingRetry && !t.pressureGCMissingRetryPending {
			t.pressureGCMissingRetryPending = true
		}
		return
	}
	measuredMemory := t.policyMode == policyModeMemoryLimit || t.policyMode == policyModeNetworkExtension
	if t.pressureGCConfirmedLevel == pressureStateTriggered {
		if t.pressureGCLevel != pressureStateTriggered {
			// GC measurement entered Critical from a non-Critical band: real escalation.
			t.clearPressureGCGateLocked()
			t.pressureGCWatermark = sample.usage
		} else if measuredMemory && hasMeaningfulRise(int(t.pressureGCWatermark), int(sample.usage)) {
			// Same Critical episode: only a meaningful new high above the retained watermark
			// reopens. A drop inside Critical never reaches this branch (and is deliberately not
			// treated as evidence to refund the no-yield quota).
			t.clearPressureGCGateLocked()
			// Reopening the retry quota must not throw away the just-confirmed higher peak: the
			// following pressure action may execute after the footprint has already dipped.
			t.pressureGCWatermark = sample.usage
		}
		return
	}
	if t.pressureGCLevel == pressureStateTriggered {
		// The GC measurement band really left Critical: the old Critical episode ended. Clearing
		// its ledger lets a future genuine re-entry be handled as a fresh escalation.
		t.clearPressureGCGateLocked()
		t.pressureGCWatermark = sample.usage
		return
	}
	if measuredMemory && hasMeaningfulRise(int(t.pressureGCWatermark), int(sample.usage)) {
		t.clearPressureGCGateLocked()
		t.pressureGCWatermark = sample.usage
		return
	}
	if t.pressureGCConfirmedLevel != t.pressureGCLevel && measuredMemory &&
		hasMeaningfulDrop(int(t.pressureGCWatermark), int(sample.usage)) {
		// A drop is new evidence only with a confirmed GC-measurement band change. A same-band
		// Warning drop (e.g. 34 -> 30 MiB both in Armed) must retain the high watermark/quota just
		// like a same-Critical drop does.
		t.clearPressureGCGateLocked()
		t.pressureGCWatermark = sample.usage
	}
}

// notePressureReclaimOutcome records the measured result of one pressure pass against the gate
// snapshot taken after its retry claim. A real measured gain clears the gate. A measured no-yield
// GC keeps its strike (and any already-spent missing retry). An unavailable outcome cannot prove
// gain: the first such emergency still charges the bounded strike and consumes the missing-retry
// budget, while a later bounded retry restores its already-counted budget. A skipped GC
// (ranGC=false) changes nothing unless the cache flush itself paid. The fields are protected by
// t.access.
func (t *adaptiveTimer) notePressureReclaimOutcome(prior pressureGCGate, runtimeReclaimable uint64, before, after footprintReading, ranGC bool) {
	gain := droppedBytes(before, after)
	measured := before.measured && after.measured
	t.access.Lock()
	defer t.access.Unlock()
	if !ranGC {
		if measured && gain >= defaultIdleBenefitFloor {
			t.clearPressureGCGateLocked()
		}
		return
	}
	// freeOSMemoryNow cleared the gate before starting this GC. Restore the pressure ledger (the
	// retry claim is in prior) and then record what this particular collection achieved.
	t.restorePressureGCGateLocked(prior)
	if measured && gain >= defaultIdleBenefitFloor {
		t.clearPressureGCGateLocked()
		return
	}
	if !measured {
		if t.pressureGCNoYield < pressureGCMaxNoYield {
			t.pressureGCNoYield++
		}
		// A lower execution-time reading (or an unmeasured pair) never lowers the confirmed peak.
		t.pressureGCWatermark = max(t.pressureGCWatermark, before.bytes, after.bytes, t.pressureGCLastValidUsage)
		if prior.noYield == 0 {
			// The first emergency attempt itself observed unavailable evidence. That consumes the
			// one missing-evidence retry; sustained missing samples must not repeat it.
			t.pressureGCLevel = t.pressureGCConfirmedLevel
			t.pressureGCMissingRetryUsed = pressureGCMaxMissingRetry
		} else {
			// A retry of the same no-yield episode keeps its previously confirmed valid baseline.
			// Do not let the Critical admission band from the previous notification or the
			// last-safe band from this missing poll become the baseline; otherwise the next valid
			// Warning sample is misread as a new state and clears/re-arms the ledger.
			t.pressureGCLevel = prior.level
		}
		t.pressureGCMissingRetryPending = false
		// A missing-evidence retry (or any outcome) may read less free-span memory than the earlier
		// attempt already consumed. Never refund that consumption: an unmeasured receipt must not
		// turn the previous absolute reading back into "new reclaimable pages".
		t.pressureGCRuntimeConsumed = max(t.pressureGCRuntimeConsumed, runtimeReclaimable)
		return
	}
	if t.pressureGCNoYield < pressureGCMaxNoYield {
		t.pressureGCNoYield++
	}
	if t.pressureGCNoYield >= pressureGCMaxNoYield {
		if prior.noYield == 0 {
			t.pressureGCLevel = t.pressureGCConfirmedLevel
		} else {
			t.pressureGCLevel = prior.level
		}
		// The outcome is an execution-time lower bound/reading, not the peak that authorized the
		// attempt. Keep the watermark monotonic: a dip at execution must not erase a higher
		// sampled peak, otherwise returning to the same old peak looks like a fresh new high.
		t.pressureGCWatermark = max(t.pressureGCWatermark, before.bytes, after.bytes, t.pressureGCLastValidUsage)
	}
	t.pressureGCMissingRetryPending = false
	// The outcome reading is not a refund of previously consumed free spans; retain the high-water
	// so restoring the old absolute reclaimable level is not mistaken for fresh page evidence.
	t.pressureGCRuntimeConsumed = max(t.pressureGCRuntimeConsumed, runtimeReclaimable)
}

// runPressureReclaim is the Darwin critical pass. It is deliberately not a network reset: the
// dispatch notification is system-wide and says nothing about whether this process's paths broke.
func (t *adaptiveTimer) runPressureReclaim() (coverArmed bool) {
	t.releaseAccess.Lock()
	defer t.releaseAccess.Unlock()
	var trace *memoryDiagnosticReclaimTrace
	var gateDiag *MemoryDiagnosticGCGate
	if t.memoryDiagnosticsEnabled() {
		trace = &memoryDiagnosticReclaimTrace{variant: "pressure", actionID: t.newMemoryDiagnosticReclaimID(reclaimActionKindPressure)}
		finishDiagnosticAction := t.enterReclaimDiagnosticAction(trace.actionID)
		defer finishDiagnosticAction()
		gateDiag = &MemoryDiagnosticGCGate{At: t.clockNow(), Trigger: "pressure", Gate: "shouldForcePressureGC"}
		beforeLedger := t.pressureGCGateSnapshot()
		gateDiag.PressureGateBefore = memoryDiagnosticPressureGate(beforeLedger)
	}
	collect, runtimeReclaimable := t.shouldForcePressureGCObserved(gateDiag)
	priorGate := t.pressureGCGateSnapshot()
	if gateDiag != nil {
		gateDiag.PressureGateAfter = memoryDiagnosticPressureGate(priorGate)
		trace.gcGate = gateDiag
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{Kind: MemoryDiagnosticEventGCGate, At: gateDiag.At, GCGate: gateDiag})
	}
	before := t.readFootprint()
	if t.claimIOSMemoryFuseReading(before) {
		return false
	}
	memoryOutcome := t.releaseMemoryCollecting(collect, "pressure")
	coverArmed = memoryOutcome.coverArmed
	after := t.readFootprint()
	_ = t.claimIOSMemoryFuseReading(after)
	t.notePressureReclaimOutcome(priorGate, runtimeReclaimable, before, after, memoryOutcome.gcRan)
	stage, gcTrigger, gcMode := pressureReclaimOutcomeLabels(collect, memoryOutcome)
	actionID := ""
	if trace != nil {
		actionID = trace.actionID
	}
	t.reclaim.record(reclaimActionRecord{
		Kind:        reclaimActionKindPressure,
		ActionID:    actionID,
		Source:      "service/oomkiller",
		Stage:       measuredStage(stage, before, after),
		At:          t.clockNow(),
		BeforeBytes: before.bytes,
		AfterBytes:  after.bytes,
		GainBytes:   droppedBytes(before, after),
		Mode:        t.policyMode.String(),
		GCTrigger:   gcTrigger,
		GCMode:      gcMode,
	})
	if trace != nil {
		trace.add(MemoryDiagnosticReclaimStep{
			Name: "pressure-gate", Executed: collect, Outcome: map[bool]string{true: "allowed", false: "suppressed"}[collect],
			Reason: gateDiag.Reason, BeforeBytes: before.bytes, Measured: before.measured,
		})
		cacheFlushed := memoryOutcome.cacheFlushed
		cacheStep := MemoryDiagnosticReclaimStep{Name: "cache-file-flush", Executed: cacheFlushed, BeforeBytes: before.bytes}
		if cacheFlushed {
			cacheStep.Outcome = "ran"
		} else if t.cacheFile != nil {
			cacheStep.Outcome = "skipped"
			cacheStep.Reason = "terminal fuse before cache flush"
		} else {
			cacheStep.Outcome = "no-capability"
			cacheStep.Reason = "cacheFile is nil"
		}
		trace.add(cacheStep)
		runtimeStep := MemoryDiagnosticReclaimStep{Name: reclaimLayerRuntime, Executed: memoryOutcome.gcRan, BeforeBytes: before.bytes}
		if memoryOutcome.gcRan {
			runtimeStep.Outcome = "ran"
			runtimeStep.AfterBytes = after.bytes
			runtimeStep.Measured = before.measured && after.measured
		} else if memoryOutcome.terminalSkipped {
			runtimeStep.Outcome = "skipped"
			runtimeStep.Reason = "terminal fuse before GC execution"
			runtimeStep.AfterBytes = after.bytes
			runtimeStep.Measured = before.measured && after.measured
		} else if !collect {
			runtimeStep.Outcome = "gate-denied"
			runtimeStep.Reason = gateDiag.Reason
			runtimeStep.AfterBytes = after.bytes
			runtimeStep.Measured = before.measured && after.measured
		}
		trace.add(runtimeStep)
		measured := before.measured && after.measured
		if measured && droppedBytes(before, after) < defaultIdleBenefitFloor {
			trace.outcome = "low-yield"
		} else if measured {
			trace.outcome = "completed"
		} else {
			trace.outcome = "unmeasured"
		}
		if memoryOutcome.terminalSkipped {
			trace.outcome = "gc-skipped-terminal-fuse"
			trace.stopReason = "terminal-fuse-before-gc"
		} else if !collect {
			trace.stopReason = "pressure-gc-suppressed"
		}
		if !t.iosMemoryFuseTerminalClaimed() {
			t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
				Kind:     MemoryDiagnosticEventReclaim,
				At:       t.clockNow(),
				ActionID: actionID,
				Reclaim: &MemoryDiagnosticReclaim{
					At:                t.clockNow(),
					Kind:              reclaimActionKindPressure,
					Variant:           trace.variant,
					ActionID:          actionID,
					Source:            "service/oomkiller",
					Stage:             measuredStage(stage, before, after),
					BeforeBytes:       before.bytes,
					AfterBytes:        after.bytes,
					GainBytes:         droppedBytes(before, after),
					Measured:          measured,
					BelowBenefitFloor: measured && droppedBytes(before, after) < defaultIdleBenefitFloor,
					Mode:              t.policyMode.String(),
					GCTrigger:         gcTrigger,
					GCMode:            gcMode,
					Outcome:           trace.outcome,
					StopReason:        trace.stopReason,
					Steps:             trace.steps,
					GCGate:            trace.gcGate,
				},
			})
		}
	}
	return coverArmed
}

// pressureReclaimOutcomeLabels reports only work that actually happened.
// Terminal interruption takes precedence over the normal gate-denied narrative,
// including a collect=false pass stopped before cache cleanup started.
func pressureReclaimOutcomeLabels(collect bool, outcome releaseMemoryOutcome) (stage, gcTrigger, gcMode string) {
	stage, gcTrigger, gcMode = "cache+gc", "pressure", "forced"
	if outcome.terminalSkipped {
		if outcome.cacheFlushed || outcome.jsonCachesCleared {
			stage = "cache (gc skipped before execution)"
		} else {
			stage = "publication (gc skipped before execution)"
		}
		return stage, "", ""
	}
	if !collect {
		return "cache (gc suppressed: no-yield)", "", ""
	}
	return stage, gcTrigger, gcMode
}

// runCrisisReclaim is the destructive reset: ReleaseMemory (which retires the network) followed by
// the cache flush, Critical publication and forced GC that the report-only mode also performs.
//
// # The decision is re-checked before the destructive step
//
// A crisis request can wait behind an in-flight idle pass. That pass may have released exactly the
// memory the crisis was called for - the trigger was observed before the trim completed, not after
// it. Resetting the network then would terminate healthy paths for a footprint that is already back
// below the crisis exit line: the most expensive possible answer to a problem that no longer exists.
//
// The re-check is deliberately against the crisis exit line, not the trigger. Authorization for
// this crisis required a fresh valid measurement at/above the trigger; after that authorization
// the state machine's hysteresis intentionally keeps the episode active above the exit line even
// when a queued pass or cheap cleanup later measures below the trigger. For iOS NE the exit line
// is the explicit 35 MiB chosen for this ladder; other policies keep their armed-derived line.
// Report-only mode has no network reset to skip and is left on its own path.
//
// # Only a MEASUREMENT may revoke the reset
//
// The same rule the poll's state machine applies to an unmeasurable footprint applies here: a lost
// measurement is not evidence of recovery. A failed re-sample cannot prove the footprint fell below
// the crisis exit line, so the trigger that WAS measured stands. Treating the failure value (0) as "below
// every threshold" would let a broken platform read silently cancel the one action the measured
// state asked for - and, before this pass, the interrupted explicit pass would then lose its
// remaining layers to a revocation that never happened.
//
// # What an interrupted explicit pass owes
//
// A queued crisis outranks the explicit pass, but it does not own the layers the pass had not run.
// If the reset runs, its destructive pass covers them (cache flush, ReleaseMemory retires the pools,
// forced GC) and the continuation is discarded. If the reset is revoked - or the request was
// report-only - the continuation completes exactly the layers that had not executed. Report-only
// has no reset to cover the runtime layer, so it performs exactly one collection: when a
// continuation is owed, this pass skips its own collection and the completion's runtime layer
// collects once AFTER the pool walk (see the report-only branch below).
func (t *adaptiveTimer) runCrisisReclaim(request *reclaimRequest) (coveredShed bool) {
	t.releaseAccess.Lock()
	defer t.releaseAccess.Unlock()
	var trace *memoryDiagnosticReclaimTrace
	if t.memoryDiagnosticsEnabled() {
		trace = &memoryDiagnosticReclaimTrace{variant: "crisis", actionID: t.reclaimDiagnosticActionID(request, reclaimActionKindCrisis)}
		finishDiagnosticAction := t.enterReclaimDiagnosticAction(trace.actionID)
		defer finishDiagnosticAction()
	}
	actionID := ""
	if trace != nil {
		actionID = trace.actionID
	}

	current := t.readSample()
	if t.fuseStopsCrisisDecision(current) {
		return false
	}
	currentReading := sampleReading(current)
	t.logCrisisRecheck("entry", current)
	if trace != nil {
		entryOutcome := "reset-owed"
		if request.reportOnly {
			entryOutcome = "report-only"
		} else if !currentReading.measured {
			entryOutcome = "unmeasured-keeps-reset"
		} else if !t.atOrAboveCrisisExit(current) {
			entryOutcome = "below-crisis-exit-line"
		}
		trace.add(MemoryDiagnosticReclaimStep{
			Name: "entry-recheck", Executed: false, Outcome: entryOutcome,
			BeforeBytes: current.usage, AfterBytes: current.usage, Measured: currentReading.measured,
		})
	}
	if !request.reportOnly && currentReading.measured && !t.atOrAboveCrisisExit(current) {
		t.logger.Trace("crisis reset skipped, footprint fell below the crisis exit line: ",
			byteformats.FormatMemoryBytes(current.usage), t.logDetails(current))
		// The revocation cancels the reset and nothing else. The layers the explicit pass handed
		// over are still owed, and this is the executor slot they were waiting for.
		if trace != nil {
			trace.outcome = "revoked-below-crisis-exit-line"
			trace.stopReason = "entry-recheck-revoked"
			t.stageReclaimAttempt(reclaimActionKindCrisis, trace, currentReading)
		}
		t.resumePostCloseContinuationLocked()
		return false
	}

	// The log says what HAPPENS, not what is being evaluated. It used to be emitted here, before
	// the cheap phase, so a revoked reset left an Error line saying "resetting network" next to
	// the Warning that says the reset was skipped - and an operator reading Errors drew the
	// opposite conclusion. Each branch below logs its own outcome once the decision is made.
	// Report-only runs no network reset. When an interrupted explicit pass still owes its pool
	// layer, the one forced collection belongs AFTER that walk: a collection before it cannot
	// collect the references the walk releases, and collecting here and again in the completion
	// would charge one diagnostic action two full GCs. Taking the continuation before the
	// destructive work makes the collection decision and the ownership of the owed layers one
	// step, not a check followed by a later take that stop() could empty.
	var owed *postCloseContinuation
	// cacheEntries stays -1 unless L1 actually ran and reported, so "this pass has no cache count"
	// and "the cache pass removed nothing" stay different facts (the recorder preserves the
	// difference the same way the idle pass does).
	cacheEntries := -1
	if request.reportOnly {
		t.logCrisisDecision(request, current, " (report only)")
		owed = t.takePostCloseContinuation()
		// Report-only is not a no-op: it is the default whenever the user has not turned Kill
		// Connections on, so it must still run the cheap layer. The one that owns no socket cannot
		// dial or end a flow, and dropping it would make the default path free nothing at all while
		// the diagnostic collection below still ran - the exact inversion of "cheapest first".
		// The destructive half stays gated on the user's authorization (Q2).
		//
		// A continuation that is owed layers already owns the L1 charge: the completion runs the
		// layers from its own position, so trimming the cache here would either duplicate one cache
		// pass or hide whose record owns it. With no continuation, this pass owns the cheap layer.
		if t.trimCaches != nil && owed == nil {
			cacheEntries = t.trimCaches(context.Background())
			if trace != nil {
				cacheAfter := t.readFootprint()
				if t.claimIOSMemoryFuseReading(cacheAfter) {
					return false
				}
				trace.add(MemoryDiagnosticReclaimStep{
					Name: reclaimLayerCache, Executed: true, Outcome: "ran",
					BeforeBytes: currentReading.bytes, AfterBytes: cacheAfter.bytes,
					Measured:            currentReading.measured && cacheAfter.measured,
					CacheEntriesRemoved: cacheEntries, CacheEntriesKnown: cacheEntries >= 0,
				})
			}
		} else if trace != nil {
			trace.add(MemoryDiagnosticReclaimStep{Name: reclaimLayerCache, Executed: false, Outcome: "skipped", Reason: "owned by post-close continuation or trimCaches is nil"})
		}
	} else if t.crisisCheapPhaseRevokesWithTrace(request, trace) {
		// The layers that own no socket returned the process under the armed line on their
		// own. The reset is not owed: it exists to end live paths, and there is nothing left
		// to earn that cost. See crisisCheapPhaseRevokes.
		//
		// What the revocation must NOT take with it is the interrupted explicit pass's
		// remaining layers. The cheap phase ran L1 and one collection, so it covers a
		// continuation that was only owed the runtime layer - but NOT one that was still owed
		// the pool walk. That pool walk belongs to the user's close-all, not to the crisis,
		// and the pre-existing rule for a revoked crisis is that it cancels only the
		// crisis-specific action. Resuming keeps that rule true for this new path too.
		continuation := t.takePostCloseContinuation()
		if continuation != nil {
			if continuation.next < postCloseLayerRuntime {
				t.resumePostCloseContinuation(continuation)
			} else {
				t.logger.Trace("post-close reclaim: remaining layers covered by the crisis' cheap collection, after ",
					layeredStage(continuation.layers, ""))
				for _, party := range continuation.copyBatches {
					if party != nil && !party.covered && party.batch != nil {
						t.addPostCloseLateObservation(party.operationID, party.batch)
					}
				}
			}
		}
		return false
	} else {
		if t.fuseStopsCrisisDecision(memorySample{}) {
			return false
		}
		t.logCrisisDecision(request, current, ", resetting network")
		t.releaseNetworkMemory(context.Background())
		trace.add(MemoryDiagnosticReclaimStep{Name: "network-reset", Executed: true, Outcome: "ran", BeforeBytes: current.usage, Measured: currentReading.measured})
		// The aggressive network reset calls NetworkManager.trimIdleOwners, the same
		// CloseIdleConnections path as the production shed hooks. This is the coverage the
		// Guard's one-edge crisis cover promises; report-only and revoked paths return false.
		coveredShed = true
	}
	trace.add(MemoryDiagnosticReclaimStep{
		Name: "release-memory-collect", Executed: true, BeforeBytes: current.usage,
		Measured: currentReading.measured, Reason: fmt.Sprintf("collectGC=%t", owed == nil),
	})
	memoryOutcome := t.releaseMemoryCollecting(owed == nil, "crisis-reset")
	// The destructive reset really ran: ReleaseMemory retired the reusable pools,
	// releaseMemoryCollecting flushed the cache and forced the collection (or a post-close
	// continuation will). A crisis therefore covers the whole ladder for the empty
	// episode that requested it, and the automatic thorough pass must not repeat it.
	// Report-only and revoked paths returned above without reaching this point and
	// deliberately leave the episode unconsumed: they did not cover L2.
	if !request.reportOnly && !request.zeroIdleEpisode.IsZero() {
		t.access.Lock()
		if t.policyMode == policyModeNetworkExtension && t.zeroIdleActive &&
			t.zeroIdleSince.Equal(request.zeroIdleEpisode) {
			t.zeroIdleConsumed = true
		}
		t.access.Unlock()
	}
	after := t.readSample()
	_ = t.fuseStopsCrisisDecision(after)
	afterReading := sampleReading(after)
	t.logCrisisRecheck("reset", after)
	crisisGC := ""
	crisisGCMode := ""
	if owed == nil && memoryOutcome.gcRan {
		crisisGC = "crisis"
		crisisGCMode = "forced"
	}
	finalStage := measuredStage(crisisStage(request), currentReading, afterReading)
	if owed == nil && !memoryOutcome.gcRan {
		finalStage = measuredStage(crisisStage(request)+" (gc skipped before execution)", currentReading, afterReading)
	}
	if memoryOutcome.terminalSkipped && owed != nil {
		finalStage = measuredStage(crisisStage(request)+" (terminal fuse; continuation tail skipped)", currentReading, afterReading)
	}
	t.reclaim.record(reclaimActionRecord{
		Kind:                reclaimActionKindCrisis,
		ActionID:            actionID,
		Source:              "service/oomkiller",
		Stage:               finalStage,
		At:                  t.clockNow(),
		BeforeBytes:         current.usage,
		AfterBytes:          after.usage,
		GainBytes:           droppedBytes(currentReading, afterReading),
		CacheEntriesRemoved: cacheEntries,
		CacheEntriesKnown:   cacheEntries >= 0,
		Mode:                t.policyMode.String(),
		GCTrigger:           crisisGC,
		GCMode:              crisisGCMode,
	})
	terminal := t.iosMemoryFuseTerminalClaimed()
	if trace != nil && t.memoryDiagnosticsEnabled() {
		now := t.clockNow()
		trace.outcome = "crisis-completed"
		if request.reportOnly {
			trace.outcome = "report-only-completed"
		}
		if memoryOutcome.terminalSkipped {
			trace.outcome = "crisis-partial"
			if owed == nil {
				trace.stopReason = "terminal-fuse-before-gc"
			} else {
				trace.stopReason = "terminal-fuse-before-tail-cleanup"
			}
		}
		if !terminal {
			t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
				Kind:     MemoryDiagnosticEventReclaim,
				At:       now,
				ActionID: actionID,
				Reclaim: &MemoryDiagnosticReclaim{
					At:                  now,
					Kind:                reclaimActionKindCrisis,
					Variant:             "crisis",
					ActionID:            actionID,
					Source:              "service/oomkiller",
					Stage:               finalStage,
					BeforeBytes:         current.usage,
					AfterBytes:          after.usage,
					GainBytes:           droppedBytes(currentReading, afterReading),
					Measured:            currentReading.measured && afterReading.measured,
					CacheEntriesRemoved: cacheEntries,
					CacheEntriesKnown:   cacheEntries >= 0,
					Mode:                t.policyMode.String(),
					GCTrigger:           crisisGC,
					GCMode:              crisisGCMode,
					Outcome:             trace.outcome,
					StopReason:          trace.stopReason,
					Steps:               trace.steps,
				},
			})
		}
	}
	if t.recorder != nil {
		// Hand the actual reset decision, its measured after-state and the skip decision to the
		// recorder's bounded worker before returning to the single executor. Everything slow -
		// draft/event/metadata writes and the light snapshot callback - stays off the urgent
		// executor and post-close obligations continue immediately. Passing value snapshots means
		// the delayed record still describes the reset that really ran, not later timer state.
		t.enqueueResetDiagnosticsUnlessTerminal(request.reason, current, after, request.connections,
			request.reportOnly, t.belowTrigger(after))
	}
	if request.reportOnly {
		// Report-only does not retire the network, so the pool layer the explicit pass owed is
		// still owed. The cache flush ran above; the completion runs the pool walk and then the
		// single collection, both inside this executor slot. A stop that lands in between wins:
		// the completion touches no owner and performs no collection for a lifecycle that ended.
		t.resumePostCloseContinuation(owed)
		return false
	}
	// The reset flushed the cache, retired every reusable pool through ReleaseMemory and forced a
	// GC: the destructive pass covered every layer the interrupted explicit pass still owed.
	t.discardPostCloseContinuation()
	return coveredShed
}

// logCrisisDecision emits the crisis line for the branch that actually ran.
//
// suffix names the outcome, so the severity can match it: a report-only pass and a reset are
// different events, and a pass that escaped the reset must not leave an Error claiming one.
func (t *adaptiveTimer) logCrisisDecision(request *reclaimRequest, current memorySample, suffix string) {
	reason := crisisReasonName(request)
	if request.reportOnly {
		t.logger.Warn(reason+suffix+", usage: ", byteformats.FormatMemoryBytes(current.usage), t.logDetails(current))
		return
	}
	t.logger.Error(reason+suffix+", usage: ", byteformats.FormatMemoryBytes(current.usage), t.logDetails(current))
}

// crisisCheapPhaseRevokes runs the cheap half of the crisis ladder and re-measures.
//
// # Why the destructive pass is not the first thing a crisis does
//
// The crisis used to answer a measured footprint above the trigger with a network reset
// and only then drop the layers that own no socket and collect. But the reset is the most
// destructive action this process can take - it retires every transport and every
// reusable pool, and every stream on the device is torn down - and at the moment it runs
// the process has usually crossed the crisis trigger, not the budget: 40 MiB of the canonical
// 50 MiB budget for iOS NE. The old 45 MiB ladder derived other lines from computeLimitThresholds;
// this ladder has an explicit 30 MiB armed line and a separate 35 MiB crisis exit line. On a
// device whose answer caches alone are budgeted to
// 1-8 MiB (dns/cache_budget.go) and whose idle pools hold another measure, the cheap layers
// can be enough on their own, and the reset then killed every flow for a problem it did not
// have to solve.
//
// So the crisis runs the ladder the way every other reclaim does - cheapest first - and
// keeps the reset for the case where the measurement says it is still owed. The decision
// rule is the one this function already applied at its entry point: ONLY A MEASUREMENT may
// revoke a reset. Nothing here trusts a prediction, a layer's return value or a timing
// argument; the pass re-reads the footprint after the layers ran, and only a measured
// reading below the crisis exit line cancels the destructive half.
//
// # Why it is bounded
//
// The cheap phase is one cache walk and one forced collection. The cache walk is the layer
// that owns no socket at all, and the reset path would have paid it anyway (ReleaseMemory
// runs L1 first). The collection is the only new cost, and it is spent only when the
// process is still UNDER its budget, and only when this build has a cache layer to drop in
// the first place: a build without L1 has nothing cheap to offer, so it keeps the old
// order. Past the budget there is no headroom left to buy information with either, so the
// destructive pass goes first as before. A failed measurement is likewise not evidence of
// recovery - an unmeasured re-sample keeps the reset.
//
// The pool walk (L2) is deliberately NOT part of the cheap phase: the reset retires every
// reusable pool anyway, so walking them first would be work duplicated in exactly the case
// where the reset still had to run, and closing a pool socket is already a partial version
// of the thing this phase exists to avoid.
//
// # What it does not do
//
// It does not run in report-only mode (nothing destructive exists to skip there, so the
// extra collection would be charged for no decision), and it touches no owner directly:
// the L1 capability is the same one the idle and post-close ladders use.
func (t *adaptiveTimer) crisisCheapPhaseRevokes(request *reclaimRequest) bool {
	return t.crisisCheapPhaseRevokesWithTrace(request, nil)
}

func (t *adaptiveTimer) crisisCheapPhaseRevokesWithTrace(request *reclaimRequest, trace *memoryDiagnosticReclaimTrace) bool {
	actionID := ""
	if trace != nil {
		actionID = trace.actionID
	}
	if request == nil || request.reportOnly {
		return false
	}
	if t.trimCaches == nil {
		// Nothing cheap to run: a collection alone would not tell us anything the reset's
		// own collection does not.
		trace.add(MemoryDiagnosticReclaimStep{Name: "cheap-phase", Executed: false, Outcome: "skipped", Reason: "trimCaches is nil"})
		return false
	}
	if t.memoryLimit == 0 {
		// The budget is what makes a re-measurement affordable: "45 of 50 MiB" leaves a
		// known margin to spend on one cache walk and one collection. Available-memory mode
		// has no such calibrated ceiling - the reading is the operating system's spare
		// memory, not this process's distance from a limit - so the cheap phase would be
		// guessing how much room there is. That mode keeps the reset-first order.
		trace.add(MemoryDiagnosticReclaimStep{Name: "cheap-phase", Executed: false, Outcome: "skipped", Reason: "memoryLimit is 0"})
		return false
	}
	before := t.readSample()
	if t.fuseStopsCrisisDecision(before) {
		return false
	}
	beforeReading := sampleReading(before)
	// Past the budget there is nothing to learn: the line that ends the process has been
	// crossed, and the destructive pass is owed regardless of what a trim would return.
	if before.usage >= t.memoryLimit {
		trace.add(MemoryDiagnosticReclaimStep{Name: "cheap-phase", Executed: false, Outcome: "skipped", Reason: "usage at or above memoryLimit"})
		return false
	}
	layers := make([]string, 0, 2)
	cacheEntries := t.trimCaches(context.Background())
	layers = append(layers, reclaimLayerCache)
	if t.iosMemoryFuseTerminalClaimed() {
		return false
	}
	if t.iosMemoryFuseAttached() && t.fuseStopsCrisisDecision(t.readSample()) {
		return false
	}
	cacheAfterReading := beforeReading
	if trace != nil {
		cacheAfterReading = t.readFootprint()
		if t.claimIOSMemoryFuseReading(cacheAfterReading) {
			return false
		}
		trace.add(MemoryDiagnosticReclaimStep{
			Name: reclaimLayerCache, Executed: true, Outcome: "ran",
			BeforeBytes: beforeReading.bytes, AfterBytes: cacheAfterReading.bytes,
			Measured:            beforeReading.measured && cacheAfterReading.measured,
			CacheEntriesRemoved: cacheEntries, CacheEntriesKnown: cacheEntries >= 0,
		})
	}
	// The collection is what lets the re-measurement see the references the cache walk just
	// dropped; without it an L1 trim is invisible to the footprint for as long as the runtime
	// keeps the spans.
	t.freeOSMemoryNowFor("crisis-cheap-phase")
	layers = append(layers, reclaimLayerRuntime)
	after := t.readSample()
	if t.fuseStopsCrisisDecision(after) {
		return false
	}
	afterReading := sampleReading(after)
	if trace != nil {
		trace.add(MemoryDiagnosticReclaimStep{
			Name: reclaimLayerRuntime, Executed: true, Outcome: "ran",
			BeforeBytes: cacheAfterReading.bytes, AfterBytes: afterReading.bytes,
			Measured: cacheAfterReading.measured && afterReading.measured,
		})
	}
	t.logCrisisRecheck("collection", after)
	settled := false
	if afterReading.measured && t.atOrAboveCrisisExit(after) && after.usage < t.memoryLimit {
		// The immediate reading is valid, still on the wrong side of the armed line and below the
		// budget: the collection just returned, and the platform's ledger may simply not have
		// caught up with it yet. One bounded look decides that; every other outcome - no reading,
		// still high, lifecycle ended - keeps the original crisis decision.
		t.logger.Trace("crisis cheap phase: immediate re-sample still at or above the crisis exit line (",
			byteformats.FormatMemoryBytes(after.usage), "), taking the one bounded settle look")
		if settledSample, settledOK := t.resampleAfterCollectionSettles(); settledOK {
			if t.fuseStopsCrisisDecision(settledSample) {
				// The post-GC settle sample is another real decision reading. A
				// valid 47 MiB sample must win here, before runCrisisReclaim can
				// fall through to ReleaseMemory/network reset.
				return false
			}
			after = settledSample
			afterReading = sampleReading(after)
			settled = true
			t.logCrisisRecheck("settled", after)
			if trace != nil {
				trace.add(MemoryDiagnosticReclaimStep{Name: "settle-resample", Executed: true, Outcome: "resampled", AfterBytes: after.usage, Measured: afterReading.measured})
			}
		}
	}
	if !afterReading.measured || t.atOrAboveCrisisExit(after) {
		trace.add(MemoryDiagnosticReclaimStep{Name: "reset-decision", Executed: false, Outcome: "not-revoked", Reason: "still at/above crisis exit or unmeasured"})
		t.logger.Trace("crisis cheap phase: not enough to revoke the reset (stage=",
			layeredStage(layers, ""), ", settled=", settled, "), before ",
			byteformats.FormatMemoryBytes(before.usage), " -> after ",
			byteformats.FormatMemoryBytes(after.usage))
		return false
	}
	stageSuffix := " (reset skipped)"
	if settled {
		// The extra look is part of the evidence, not an implementation detail: a report must be able
		// to tell a pass that revoked on the immediate reading from one whose revocation depended on
		// the platform ledger catching up.
		stageSuffix = " (reset skipped, settled)"
	}
	stage := measuredStage(layeredStage(layers, stageSuffix), beforeReading, afterReading)
	t.reclaim.record(reclaimActionRecord{
		Kind:                reclaimActionKindCrisis,
		ActionID:            actionID,
		Source:              "service/oomkiller",
		Stage:               stage,
		At:                  t.clockNow(),
		BeforeBytes:         before.usage,
		AfterBytes:          after.usage,
		GainBytes:           droppedBytes(beforeReading, afterReading),
		CacheEntriesRemoved: cacheEntries,
		CacheEntriesKnown:   cacheEntries >= 0,
		Mode:                t.policyMode.String(),
		GCTrigger:           "crisis",
		GCMode:              "forced",
	})
	if trace != nil && t.memoryDiagnosticsEnabled() {
		trace.add(MemoryDiagnosticReclaimStep{Name: "network-reset", Executed: false, Outcome: "reset-skipped", Reason: "cheap phase revoked the reset"})
		trace.outcome = "crisis-revoked-by-cheap-phase"
		trace.stopReason = "network-reset-skipped"
		now := t.clockNow()
		t.stageMemoryDiagnostic(MemoryDiagnosticEvent{
			Kind:     MemoryDiagnosticEventReclaim,
			At:       now,
			ActionID: actionID,
			Reclaim: &MemoryDiagnosticReclaim{
				At:                  now,
				Kind:                reclaimActionKindCrisis,
				Variant:             "crisis-cheap-phase",
				ActionID:            actionID,
				Source:              "service/oomkiller",
				Stage:               stage,
				BeforeBytes:         before.usage,
				AfterBytes:          after.usage,
				GainBytes:           droppedBytes(beforeReading, afterReading),
				Measured:            beforeReading.measured && afterReading.measured,
				CacheEntriesRemoved: cacheEntries,
				CacheEntriesKnown:   cacheEntries >= 0,
				Mode:                t.policyMode.String(),
				GCTrigger:           "crisis",
				GCMode:              "forced",
				Outcome:             trace.outcome,
				StopReason:          trace.stopReason,
				Steps:               trace.steps,
			},
		})
	}
	t.logger.Warn("memory crisis resolved by the non-destructive layers, network reset skipped (",
		crisisReasonName(request), "), usage: ",
		byteformats.FormatMemoryBytes(before.usage), " -> ", byteformats.FormatMemoryBytes(after.usage))
	return true
}

// resampleAfterCollectionSettles takes the one extra footprint reading the cheap phase is allowed
// after its forced collection.
//
// # What it is not
//
// It runs no second collection, takes no lock on any owner, and cannot revoke anything by itself: it
// returns a reading and a boolean, and the caller applies the SAME rule as before (measured AND below
// the armed line). A timeout, a lost reading or a still-high reading therefore all fall back to the
// original crisis decision rather than to a guess.
//
// # Why the lifecycle is checked on both sides of the wait
//
// The wait is bounded but it is still the only place in the reclaim path that spends wall time for
// information. A stop or reload that lands during it ends the lifecycle that owns the decision: the
// wait is abandoned at once (stop() closes reclaimStop before it joins the worker) instead of making
// Close wait out the window. Fixtures that drive the pass synchronously have no executor and no
// channel, which is why the lifecycle flag is read before and after the wait as well.
func (t *adaptiveTimer) resampleAfterCollectionSettles() (memorySample, bool) {
	if t.reclaimIsStopped() {
		return memorySample{}, false
	}
	settle := collectionSettleCap
	if t.minInterval > 0 && t.minInterval < settle {
		settle = t.minInterval
	}
	if settle <= 0 {
		return memorySample{}, false
	}
	if !t.waitForCollectionSettle(settle) {
		return memorySample{}, false
	}
	if t.reclaimIsStopped() {
		return memorySample{}, false
	}
	return t.readSample(), true
}

// waitForCollectionSettle waits out the settle window, or returns early when the lifecycle ends.
func (t *adaptiveTimer) waitForCollectionSettle(settle time.Duration) bool {
	stopChannel := t.reclaimStop
	if stopChannel == nil {
		// A fixture that calls the pass synchronously has no executor and no exit channel. The
		// caller's lifecycle checks bound it; nothing else can close a channel that does not exist.
		time.Sleep(settle)
		return true
	}
	timer := time.NewTimer(settle)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-stopChannel:
		return false
	}
}

// logCrisisRecheck emits the one line per crisis re-measurement point, tagged with the STAGE that
// produced it.
//
// # Why a tag instead of the bare number
//
// A crisis re-measures up to four times - before it acts ("entry"), right after the cheap layer's
// collection ("collection"), after the bounded settle look ("settled") and after the destructive
// pass ("reset") - and the readings are only meaningful with the point that produced them. The
// actions recorded in the OOM report carry two of them, but a log line that says only
// "usage: 41 MiB" cannot answer "did the cheap phase help, or was that the entry reading". The tag
// makes the sequence greppable, and "unmeasured" is spelled out because a failed platform read is
// not a small footprint.
func (t *adaptiveTimer) logCrisisRecheck(stage string, sample memorySample) {
	state := "measured"
	if sample.footprintUnavailable {
		state = "unmeasured"
	}
	t.logger.Trace("crisis recheck (stage=", stage, "): ", byteformats.FormatMemoryBytes(sample.usage),
		", ", state, t.logDetails(sample))
}

// crisisReasonName names the trigger, so a revoked reset's Warning still says WHY the crisis was
// evaluated. Destructive authorization is always consumed by a fresh measured trigger; a growth
// rate forecast alone only escalates the effective warning/admission band.
func crisisReasonName(_ *reclaimRequest) string {
	return "memory threshold reached"
}

// crisisStage names the destructive branch that actually ran, so a report cannot mistake a
// report-only pass for a network reset that terminated live paths.
func crisisStage(request *reclaimRequest) string {
	if request.reportOnly {
		return "report-only"
	}
	return "network-reset"
}

func (t *adaptiveTimer) releaseNetworkMemory(ctx context.Context) {
	if t.releaseNetwork != nil {
		t.releaseNetwork(ctx)
		return
	}
	// A timer built without a network manager is a unit fixture; the crisis pass still does the
	// cache flush and GC, which is what report-only mode does in production too.
	if t.network != nil {
		t.network.ReleaseMemory(ctx)
	}
}

func (t *adaptiveTimer) readSample() memorySample {
	if t.sampleFunc != nil {
		return t.sampleFunc()
	}
	return readMemorySample(t.policyMode)
}

// clockNow reads the timer's clock, defaulting to the wall clock when the field is unset.
//
// The cadence rules (release interval, cooldown) and the recorded timestamps all go through here, so
// a test can prove a 30 s cooldown over simulated time instead of sleeping. It is deliberately not an
// interface: the hot paths that need a monotonic read already keep their own timers, and this seam
// exists for the policy clock only.
func (t *adaptiveTimer) clockNow() time.Time {
	if t.now == nil {
		return time.Now()
	}
	return t.now()
}

// footprintReading is one process-footprint read for the layer-benefit accounting.
//
// # Why the validity travels with the number
//
// memory.Total() returns 0 when the platform read fails. Subtracting that zero from a real baseline
// turns a failed read into a "gain" of the whole footprint, and a baseline that failed into a
// measured "0 -> 0". Only the code that performed the read can say which of the two it produced, so
// the judgement is made once, here, with the same rule sampleFromTotal uses for the poll sample: no
// live process occupies zero bytes, so a zero read is a failed read. Every consumer then gets the
// flag instead of re-deriving it from the number.
type footprintReading struct {
	bytes    uint64
	measured bool
}

// readFootprint takes the reading the layer accounting measures with.
func (t *adaptiveTimer) readFootprint() footprintReading {
	var bytes uint64
	if t.readUsage != nil {
		bytes = t.readUsage()
	} else {
		bytes = memory.Total()
	}
	return footprintReading{bytes: bytes, measured: bytes != 0}
}

// sampleReading adapts a poll sample's footprint to the accounting vocabulary.
func sampleReading(sample memorySample) footprintReading {
	return footprintReading{bytes: sample.usage, measured: !sample.footprintUnavailable}
}

// droppedBytes is the credited drop between two readings. An unmeasured side is never credited: a
// failed read is not evidence that anything was released.
func droppedBytes(before footprintReading, after footprintReading) uint64 {
	if !before.measured || !after.measured || after.bytes >= before.bytes {
		return 0
	}
	return before.bytes - after.bytes
}

// measuredStage marks a stage whose before/after pair contains a failed read, so the report cannot
// present the zero gain of an unmeasured pass as a measured one.
func measuredStage(stage string, before footprintReading, after footprintReading) string {
	if before.measured && after.measured {
		return stage
	}
	return stage + " (unmeasured)"
}

// crisisQueued reports whether a destructive reset is waiting behind the gentle pass, or the timer is
// being closed and the remaining layers would be work for a lifecycle that is ending. It is the idle
// ladder's abort signal. The explicit pass uses postCloseMustYield instead, because it has to keep the
// layers it has not run yet for the crisis that took them.
func (t *adaptiveTimer) crisisQueued() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return t.crisisInFlight || t.reclaimStopped
}

// shouldFreeOSMemory decides whether the runtime layer is justified. Its implementation is
// evaluateFreeOSMemoryGate in memory_diagnostics_wiring.go (one predicate chain, optional trace).

func (t *adaptiveTimer) atOrAboveArmed(sample memorySample) bool {
	return t.atOrAboveArmedWithThresholds(sample, t.effectiveThresholds())
}

func (t *adaptiveTimer) atOrAboveArmedWithThresholds(sample memorySample, thresholds pressureThresholds) bool {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		return sample.usage >= thresholds.armed
	case policyModeAvailable:
		return sample.availableKnown && sample.available <= t.availableThresholds(sample).armed
	default:
		return false
	}
}

// atOrAboveCrisisExit is the line that keeps a Triggered instance in crisis and decides
// whether the crisis cheap phase revokes the pending network reset. For the iOS
// NetworkExtension it is the user-chosen explicit 35 MiB (5 MiB hysteresis below the
// 40 MiB trigger). The 30 MiB armed line still controls the Warning/admission tier; it is
// deliberately NOT the crisis exit line (after a cheap cleanup 40 -> 31 MiB the network
// reset is revoked and the state is Armed, not still Triggered/Critical). Every other
// policy keeps its armed-derived line unchanged.
func (t *adaptiveTimer) atOrAboveCrisisExit(sample memorySample) bool {
	if t.policyMode == policyModeNetworkExtension {
		if t.policyActive() {
			return sample.usage >= iosMemoryFuseCrisisExit
		}
		return sample.usage >= networkExtensionCrisisExitThreshold
	}
	return t.atOrAboveArmed(sample)
}

// measuredAtOrAboveTrigger is the evidence gate for a crisis obligation that outlived a
// system-pressure publication. Only a successfully MEASURED sample at the trigger line may buy
// the destructive reset; a missing footprint or the lower 35 MiB exit band is not that evidence.
func (t *adaptiveTimer) measuredAtOrAboveTrigger(sample memorySample) bool {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		return !sample.footprintUnavailable && sample.usage >= t.effectiveThresholds().trigger
	case policyModeAvailable:
		return sample.availableKnown && sample.available <= t.availableThresholds(sample).trigger
	default:
		return false
	}
}

// pressureAuthorizationStateLocked returns the pressure band authorized by fresh measured
// thresholds, not the effective warning band that a growth-rate forecast may have escalated.
// t.state is still kept Triggered for early warning/admission protection, and that is safe for
// non-destructive protection. While the episode is in crisisOwed it has not yet had a valid
// measurement at/above the trigger, so the independent confirmed measured band is authoritative.
// Once a measured sample authorizes the crisis, the debt is consumed and t.state's hysteresis
// (including the NE 35 MiB exit line) remains in force. Direct legacy fixtures that set t.state
// without going through poll keep the old behavior because their crisisOwed is false.
func (t *adaptiveTimer) pressureAuthorizationStateLocked() pressureState {
	if t.state == pressureStateTriggered && t.crisisOwed {
		return t.pressureGCConfirmedLevel
	}
	return t.state
}

// measuredPressureBandForSample returns only what thresholds say about this valid sample,
// without relying on the effective state's forecast or hysteresis. It is used by the detail
// precheck to predict the authorization band a poll will publish before it mutates any state.
func (t *adaptiveTimer) measuredPressureBandForSample(sample memorySample) (pressureState, bool) {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		if sample.footprintUnavailable {
			return pressureStateNormal, false
		}
		thresholds := t.effectiveThresholds()
		switch {
		case sample.usage >= thresholds.trigger:
			return pressureStateTriggered, true
		case sample.usage >= thresholds.armed:
			return pressureStateArmed, true
		default:
			return pressureStateNormal, true
		}
	case policyModeAvailable:
		if !sample.availableKnown {
			return pressureStateNormal, false
		}
		thresholds := t.availableThresholds(sample)
		switch {
		case sample.available <= thresholds.trigger:
			return pressureStateTriggered, true
		case sample.available <= thresholds.armed:
			return pressureStateArmed, true
		default:
			return pressureStateNormal, true
		}
	default:
		return pressureStateNormal, false
	}
}

// predictedPressureAuthorizationStateLocked mirrors poll's authorization-band choice for a
// would-be effective state computed by memoryDirectorDetailNeeds. Without authorizing evidence
// a predicted Triggered edge falls back to the measured band (Armed at 38 MiB), never Critical.
func (t *adaptiveTimer) predictedPressureAuthorizationStateLocked(sample memorySample, predictedEffective pressureState) pressureState {
	if predictedEffective != pressureStateTriggered {
		return predictedEffective
	}
	if t.state == pressureStateTriggered && !t.crisisOwed {
		return pressureStateTriggered
	}
	if t.measuredAtOrAboveTrigger(sample) {
		return pressureStateTriggered
	}
	if band, ok := t.measuredPressureBandForSample(sample); ok {
		return band
	}
	return t.pressureGCConfirmedLevel
}

// readRuntimeReclaimableBytes reports free Go heap spans that a GC/scavenge can return to the OS.
//
// It is evidence for L3 below the armed line. It is not a promise: the runtime may choose to keep
// some free spans, and the footprint measurement is authoritative. It only prevents a forced GC
// from running when the runtime has nothing to give - which is the "33 MiB is the working set" case
// the idle loop must not turn into a collector loop.
func readRuntimeReclaimableBytes() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/heap/free:bytes"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return samples[0].Value.Uint64()
}

func hasMeaningfulDrop(previous int, current int) bool {
	if current >= previous {
		return false
	}
	return previous-current >= max(defaultReleaseShrinkFloor, previous/defaultReleaseShrinkDivisor)
}

// hasMeaningfulRise is hasMeaningfulDrop in the other direction: it reports that `current` is
// meaningfully ABOVE `previous`. It exists so "traffic came back" is judged with the same floor as
// "traffic went away", rather than with a second constant that could drift from it.
func hasMeaningfulRise(previous int, current int) bool {
	return hasMeaningfulDrop(current, previous)
}

func readGCCycles() uint64 {
	samples := []metrics.Sample{{Name: "/gc/cycles/total:gc-cycles"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return samples[0].Value.Uint64()
}

func (t *adaptiveTimer) belowResume(sample memorySample) bool {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		return sample.usage < t.effectiveThresholds().resume
	case policyModeAvailable:
		return !sample.availableKnown || sample.available > t.availableThresholds(sample).resume
	default:
		return true
	}
}

// belowOrdinaryOpportunity is the evaluation floor of the ordinary drop/shrink ladder.
// Inside the iOS NetworkExtension that line is 26 MiB: the 24-25 MiB band is normal
// working-set memory and must not be reclaimed just because a drop was observed. The
// 23 MiB resume line remains the lifecycle line for the sustained-empty zero-idle pass and
// the below-resume quiet runtime pass, so neither is moved by this ordinary floor (and quiet
// still cannot consume a zero-idle episode before its 10 s deadline). Only the canonical
// NetworkExtension ladder uses the 26 MiB ordinary line; other policies (and fixtures with a
// custom resume threshold) keep their computed resume line unchanged.
func (t *adaptiveTimer) belowOrdinaryOpportunity(sample memorySample) bool {
	policy := t.currentIOSMemoryFusePolicy()
	if policy.active {
		return sample.usage < iosMemoryFuseOrdinaryThreshold
	}
	if t.policyMode == policyModeNetworkExtension && policy.thresholds.resume == networkExtensionResumeThreshold {
		return sample.usage < networkExtensionOrdinaryThreshold
	}
	return t.belowResume(sample)
}

func (t *adaptiveTimer) belowTrigger(sample memorySample) bool {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		return sample.usage < t.effectiveThresholds().trigger
	case policyModeAvailable:
		return !sample.availableKnown || sample.available > t.availableThresholds(sample).trigger
	default:
		return true
	}
}

func (t *adaptiveTimer) releaseMemory() {
	t.releaseMemoryCollecting(true, "release")
}

// publishReclaimCriticalPressure is the timer's single Critical-pressure write path for the
// reclaim/crisis actions. It uses the same t.access boundary as poll's pressure publication so
// the atom and the BudgetAuthority snapshot cannot be ordered behind each other: inside the lock
// it stores Critical and publishes Critical (through the Service's shared budget publication
// helper), then outside the lock it advances the Guard so the gate plan follows the snapshot.
// Both callers hold the shared ReclaimClaim while this runs. The poll-submitted crisis Critical
// edge arms the one-edge Guard cover before publication and reports the actual reset outcome
// through FinishAuthorityCrisisCoverage after releasing the claim. A pressure reclaim (notify =
// cacheFile flush + GC, no network reset) that *raises* the effective band to Critical arms the
// same one-edge cover here, before publication, and reports covered=false after releasing the
// claim: its GC does not cover the idle-owner hooks, so Finish(false) runs them exactly once.
// Both callers hold releaseAccess, never t.access; releaseAccess -> t.access is the same order
// runCrisisReclaim already uses, so this adds no new lock inversion.
//
// The helper only runs the Guard advance when an authority publication callback exists. Legacy
// timers keep their pre-existing behavior: atom Critical, no Guard advance from this path.
func (t *adaptiveTimer) publishReclaimCriticalPressure() (coverArmed bool) {
	t.access.Lock()
	previousPressure := tun.MemoryPressure(t.pressure.Load())
	t.pressure.Store(uint32(tun.MemoryPressureCritical))
	pressureChanged := previousPressure != tun.MemoryPressureCritical
	publish := t.publishCriticalPressure
	if publish != nil {
		wasTriggered := t.state == pressureStateTriggered
		if !wasTriggered && t.inFlightReclaim == reclaimPressure && t.beginCrisisShedCover != nil {
			// This pressure reclaim is the action that raises the effective band to Critical. It
			// covers the cache/files+GC layers only, NOT the Guard's idle-owner shed hooks. Hold
			// the edge's hooks via the one-edge cover, then report covered=false when the reclaim
			// executor releases the shared claim so those hooks run exactly once.
			t.beginCrisisShedCover()
			coverArmed = true
		}
		if !wasTriggered {
			// Effective band and crisis disposition are separate. Raising the band from system
			// pressure tightens every consumer immediately but does not count as the measured
			// crisis action; a later valid sample at the trigger line still owes that action.
			t.crisisOwed = true
		}
		// The reclaim/crisis path just published Critical. Keep the timer's state machine in the
		// matching Critical band: without this, after notifyPressure the next unavailable poll
		// would step Normal->Armed and publish Warning while the Authority (which cannot relax
		// Critical on an invalid observation) stayed Critical. Triggered is also what the existing
		// nextState hysteresis expects for this band: unavailable stays Critical, a measured
		// sample in the armed band returns Armed, and a low sample returns Normal.
		t.state = pressureStateTriggered
		t.memoryDirectorBudgetVersion = publish()
	}
	t.memoryDirectorRefreshPermitLocked()
	t.memoryDirectorRefreshFlowPermitLocked()
	t.memoryDirectorApplyFlowPermitLocked()
	if t.memoryDirectorTUNObservation != nil {
		t.memoryDirectorRefreshTUNPermitLocked(t.memoryDirectorTUNLastObservation)
	}
	permitToPublish := false
	var directorPermitToPublish adapter.MemoryCacheExecutionPermit
	if t.memoryDirectorPermitDirty && t.memoryDirectorDNSPublishPermit != nil {
		permitToPublish = true
		directorPermitToPublish = t.memoryDirectorPermit
		t.memoryDirectorPermitDirty = false
	}
	flowPermitPublish := false
	flowPermitRevoke := false
	var flowPermitToPublish adapter.FlowRetirePermit
	if t.memoryDirectorFlowPermitDirty && t.memoryDirectorFlowPublishPermit != nil {
		flowPermitToPublish = t.memoryDirectorFlowPermit
		flowPermitPublish = t.memoryDirectorFlowPermitValid
		flowPermitRevoke = !t.memoryDirectorFlowPermitValid
		t.memoryDirectorFlowPermitDirty = false
	}
	tunPermitPublish := false
	tunPermitRevoke := false
	var tunPermitToPublish adapter.TUNMemoryExecutionPermit
	if t.memoryDirectorTUNPermitDirty && (t.memoryDirectorTUNPublishPermit != nil || t.memoryDirectorTUNRevokePermit != nil) {
		tunPermitToPublish = t.memoryDirectorTUNPermit
		tunPermitPublish = t.memoryDirectorTUNPermitValid
		tunPermitRevoke = !t.memoryDirectorTUNPermitValid
		t.memoryDirectorTUNPermitDirty = false
	}
	tunPermitReady := t.memoryDirectorTUNPermitReady
	t.memoryDirectorTUNPermitReady = nil
	// Same synchronous boundary as poll: flow/TUN publish and revoke are lock-free owner
	// atomics and happen before the planner boundary lock is dropped. No owner data/engine lock
	// is acquired here. DNS keeps its pre-existing path in this slice.
	if flowPermitPublish {
		t.memoryDirectorFlowPublishPermit(flowPermitToPublish)
	} else if flowPermitRevoke && t.memoryDirectorFlowRevokePermit != nil {
		t.memoryDirectorFlowRevokePermit()
	}
	if tunPermitPublish && t.memoryDirectorTUNPublishPermit != nil {
		t.memoryDirectorTUNPublishPermit(tunPermitToPublish)
	} else if tunPermitRevoke && t.memoryDirectorTUNRevokePermit != nil {
		t.memoryDirectorTUNRevokePermit()
	}
	applePolicyDispatch := t.memoryDirectorApplePolicyPrepareLocked(t.state)
	tunGateRelease := uint64(0)
	if t.memoryDirectorTUNReleaseGate != nil && t.state != pressureStateTriggered {
		if observation := t.memoryDirectorTUNLastObservation; observation.Available && observation.Generation != 0 {
			tunGateRelease = observation.Generation
		}
	}
	t.access.Unlock()
	t.deliverMemoryDirectorTUNCancel()
	if tunGateRelease != 0 {
		t.memoryDirectorTUNReleaseGate(tunGateRelease)
	}
	t.deliverMemoryDirectorApplePolicy(applePolicyDispatch)
	if permitToPublish {
		t.memoryDirectorDNSPublishPermit(directorPermitToPublish)
	}
	if tunPermitReady != nil {
		close(tunPermitReady)
	}
	if publish != nil {
		if hook := t.afterPressurePublished; hook != nil {
			hook()
		}
	}
	if pressureChanged {
		t.notifyPowerReportPressureChanged()
	}
	return coverArmed
}

// releaseMemoryCollecting is releaseMemory with the forced collection optional.
//
// Report-only mode uses it for the ONE case where the collection must wait: when an interrupted
// explicit pass still owes its pool layer, collecting before that walk cannot collect the
// references the walk is about to release, and collecting again afterwards would charge one
// diagnostic action two full GCs. The completion's runtime layer is then the single collection,
// after L2. Every other caller still collects here, exactly once.
type releaseMemoryOutcome struct {
	coverArmed        bool
	cacheFlushed      bool
	jsonCachesCleared bool
	gcRan             bool
	terminalSkipped   bool
}

func (t *adaptiveTimer) releaseMemoryCollecting(collect bool, diagnosticTrigger string) (outcome releaseMemoryOutcome) {
	// The hook runs BEFORE the destructive work, so a test can hold a callback inside the
	// in-flight barrier and observe whether stop() waits for it. Placed after the work it would
	// only prove the work had already happened.
	//
	// It is read without the lock: tests install it before starting anything, and reading it
	// under t.access would deadlock against stop(), which holds that lock while a callback is
	// meant to be finishing.
	if hook := t.cleanupHook; hook != nil {
		hook()
	}
	if t.iosMemoryFuseTerminalClaimed() {
		outcome.terminalSkipped = true
		return outcome
	}
	if t.cacheFile != nil {
		t.cacheFile.Flush()
		outcome.cacheFlushed = true
	}
	if t.iosMemoryFuseTerminalClaimed() {
		outcome.terminalSkipped = true
		return outcome
	}
	outcome.coverArmed = t.publishReclaimCriticalPressure()
	// Critical publication can drive afterPressurePublished -> guard.Advance
	// and a concurrent fuse can win during that callback. Check before the
	// badlinkname JSON field-cache cleanup as well as before runtime GC.
	if t.iosMemoryFuseTerminalClaimed() {
		outcome.terminalSkipped = true
		return outcome
	}
	outcome.jsonCachesCleared = badCleanup()
	if t.iosMemoryFuseTerminalClaimed() {
		outcome.terminalSkipped = true
		return outcome
	}
	if collect {
		t.freeOSMemoryNowFor(diagnosticTrigger)
		outcome.gcRan = true
	}
	return outcome
}

func (s pressureState) memoryPressure() tun.MemoryPressure {
	switch s {
	case pressureStateArmed:
		return tun.MemoryPressureWarning
	case pressureStateTriggered:
		return tun.MemoryPressureCritical
	default:
		return tun.MemoryPressureNone
	}
}

func (t *adaptiveTimer) nextState(sample memorySample) pressureState {
	return t.nextStateFrom(t.state, sample)
}

// nextStateFrom advances the same threshold/hysteresis band rule from an explicit previous
// current band. nextState is the admission ladder (t.state); the pressure-GC measurement ladder
// keeps its own previous confirmed band so a Critical admission written by notifyPressure cannot
// turn the next valid sub-trigger sample (36 MiB under the 35 MiB exit line) into a "measured"
// GC state change. Admission behavior is unchanged: nextState still starts from t.state.
func (t *adaptiveTimer) nextStateFrom(current pressureState, sample memorySample) pressureState {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		// An unmeasurable footprint must not be read as "below every threshold". This is the branch
		// that used to publish Normal - and therefore reopen admission to its widest shape - exactly
		// when the process had lost sight of its own memory. See unmeasuredPressureState.
		if sample.footprintUnavailable {
			return unmeasuredPressureState(current)
		}
		policy := t.currentIOSMemoryFusePolicy()
		if t.policyMode == policyModeNetworkExtension && current == pressureStateTriggered {
			// The iOS NE ladder has an explicit crisis exit / reset-revocation line (35 MiB)
			// separate from the 30 MiB Warning line: at 31-34 MiB the state falls to Armed
			// (Warning) rather than staying at the most restrictive Critical admission shape.
			var crisisExit uint64 = networkExtensionCrisisExitThreshold
			if policy.active {
				crisisExit = iosMemoryFuseCrisisExit
			}
			if sample.usage >= crisisExit {
				return pressureStateTriggered
			}
			if sample.usage >= policy.thresholds.armed {
				return pressureStateArmed
			}
			return pressureStateNormal
		}
		return nextPressureState(current,
			sample.usage >= policy.thresholds.trigger,
			sample.usage >= policy.thresholds.armed,
		)
	case policyModeAvailable:
		if !sample.availableKnown {
			return pressureStateNormal
		}
		thresholds := t.availableThresholds(sample)
		return nextPressureState(current,
			sample.available <= thresholds.trigger,
			sample.available <= thresholds.armed,
		)
	default:
		return pressureStateNormal
	}
}

func computeLimitThresholds(memoryLimit uint64, safetyMargin uint64) pressureThresholds {
	triggerMargin := min(safetyMargin, memoryLimit)
	armedMargin := min(triggerMargin*2, memoryLimit)
	resumeMargin := min(triggerMargin*4, memoryLimit)
	return pressureThresholds{
		trigger: memoryLimit - triggerMargin,
		armed:   memoryLimit - armedMargin,
		resume:  memoryLimit - resumeMargin,
	}
}

// RuntimeMemoryLimit returns the Go runtime soft limit for a given process budget.
//
// It is the "armed" threshold - the budget less two safety margins - and it shares the
// derivation with the canonical NetworkExtension policy rather than repeating the
// arithmetic. When this and the timer thresholds were computed independently they could
// disagree about the same budget, which is exactly the fork this helper removes.
func RuntimeMemoryLimit(memoryLimit uint64) uint64 {
	return computeLimitThresholds(memoryLimit, defaultSafetyMargin).armed
}

func (t *adaptiveTimer) availableThresholds(sample memorySample) pressureThresholds {
	var triggerMargin uint64
	if t.hasSafetyMargin {
		triggerMargin = t.safetyMargin
	} else if sample.usage == 0 {
		triggerMargin = defaultAvailableTriggerMarginMin
	} else {
		triggerMargin = max(defaultAvailableTriggerMarginMin, min(sample.usage/4, defaultAvailableTriggerMarginMax))
	}
	return pressureThresholds{
		trigger: triggerMargin,
		armed:   triggerMargin * 2,
		resume:  triggerMargin * 4,
	}
}

// resetPollAfterEvent schedules one urgent observation at the event-response floor and asks the
// next regular poll to restart its stable ramp. It does not delay or cancel immediate work: the
// pressure executor, post-close logic and staged diagnostics continue through their existing
// independent paths.
func (t *adaptiveTimer) resetPollAfterEvent() {
	t.regularCadenceReset.Store(true)
	// All polls already issued started before this event. Any one of them may still be between
	// readSample and t.access; strict sequence ordering keeps them from consuming the event.
	t.urgentPollSeq = t.observationSeq.Load()
	now := time.Now()
	next := now.Add(t.minInterval)
	// Coalesce repeated events onto the earliest still-pending deadline. If the old deadline has
	// already elapsed, its callback may already have started before this event's watermark, so a
	// fresh wake is required rather than preserving an already-fired timer.
	if t.urgentRecheckAt.IsZero() || !t.urgentRecheckAt.After(now) || next.Before(t.urgentRecheckAt) {
		t.urgentRecheckAt = next
		if t.timer != nil {
			t.timer.Reset(t.minInterval)
		}
	}
}

// armPollAfterObservationLocked re-arms the regular poll for an observation that has finished
// deciding, without letting a pre-event poll push back an earlier event-driven recheck. The
// caller holds t.access. A poll started strictly after the event already consumed (and cleared)
// its urgent deadline and continues through this helper normally.
func (t *adaptiveTimer) armPollAfterObservationLocked(interval time.Duration, observation uint64) {
	if t.timer == nil {
		return
	}
	if observation <= t.urgentPollSeq && !t.urgentRecheckAt.IsZero() &&
		!time.Now().Add(interval).Before(t.urgentRecheckAt) {
		return
	}
	t.timer.Reset(interval)
}

// nextRegularInterval advances the v0.1.70 stable observation ladder 2s -> 4s -> 8s. The urgent
// minInterval is deliberately not part of this ladder: it remains available to event callbacks
// and finite post-action verification. Direct fixtures that omit the new fields retain their
// historical min/max ladder; every production buildTimerConfig sets the regular fields.
func (t *adaptiveTimer) nextRegularInterval(current time.Duration) time.Duration {
	floor := t.regularMinInterval
	if floor <= 0 {
		floor = t.minInterval
	}
	ceiling := t.regularMaxInterval
	if ceiling <= 0 {
		ceiling = t.maxInterval
	}
	if floor <= 0 {
		return 0
	}
	if ceiling < floor {
		ceiling = floor
	}
	if current < floor {
		return floor
	}
	next := current * 2
	if next <= current || next > ceiling {
		return ceiling
	}
	return next
}

// intervalForStateValue is the read-only prediction shared with memoryDirectorDetailNeeds. State
// alone no longer forces a fast cadence and a previous pressure baseline no longer pins polling
// at 100 ms: stable Normal and Armed both lengthen toward regularMaxInterval. An urgent event
// starts a new regular ramp after its one fast recheck.
func (t *adaptiveTimer) intervalForStateValue(_ pressureState, _ bool, _ time.Time) time.Duration {
	current := t.currentInterval
	if t.regularCadenceReset.Load() {
		current = 0
	}
	return t.nextRegularInterval(current)
}

// intervalForState consumes the event reset and advances the regular stable ladder. It is the
// direct unit-test entry point; poll uses intervalForStateForPoll so only a post-event observation
// can consume urgent intent. The caller holds t.access.
func (t *adaptiveTimer) intervalForState() time.Duration {
	return t.intervalForStateConsumingUrgent(true)
}

// intervalForStateForPoll advances the regular ladder for one observation. Only an observation
// allocated strictly after the latest urgent event may consume that event's one-shot cadence reset
// or system-pressure fast-poll flag; a pre-event poll continues its ladder without cancelling the
// newer notification. The caller holds t.access.
func (t *adaptiveTimer) intervalForStateForPoll(observation uint64) time.Duration {
	return t.intervalForStateConsumingUrgent(observation > t.urgentPollSeq)
}

func (t *adaptiveTimer) intervalForStateConsumingUrgent(consumeUrgent bool) time.Duration {
	if consumeUrgent && (t.regularCadenceReset.Swap(false) || t.forceMinInterval) {
		t.currentInterval = 0
		t.forceMinInterval = false
	}
	t.currentInterval = t.nextRegularInterval(t.currentInterval)
	return t.currentInterval
}

// pressureGrowthRateTriggered is the single growth-rate edge predicate shared by poll() and
// memoryDirectorDetailNeeds' no-opportunity precheck. It is a pure function of the sample,
// the current baseline/gate and the interval poll is about to use. poll passing time.Now()
// preserves its wall-clock (monotonic) elapsed semantics; the detail precheck only predicts
// the same edge so a poll that will be owned by the crisis pass pays for no DNS/TUN detail.
func pressureGrowthRateTriggered(sample memorySample, baseline memorySample, previousState pressureState, triggered bool, baselineAt time.Time, memoryLimit uint64, minInterval time.Duration, interval time.Duration, now time.Time) bool {
	if triggered || previousState == pressureStateTriggered || baselineAt.IsZero() ||
		memoryLimit == 0 || sample.usage <= baseline.usage || sample.usage >= memoryLimit {
		return false
	}
	elapsed := now.Sub(baselineAt)
	if elapsed < minInterval/2 {
		return false
	}
	growth := sample.usage - baseline.usage
	ratePerSecond := float64(growth) / elapsed.Seconds()
	headroom := memoryLimit - sample.usage
	secondsUntilLimit := float64(headroom) / ratePerSecond
	lookahead := min(2*interval, defaultMaxRateLookahead)
	return secondsUntilLimit < lookahead.Seconds()
}

// intervalScheduleForDiagnostics returns the observation schedule a fresh timer follows while
// everything stays normal, for reporting and for tests.
//
// It exists so the ramp's shape is a stated property rather than something a reader has to
// derive by simulating the timer.
func intervalScheduleForDiagnostics(minInterval time.Duration, maxInterval time.Duration, steps int) []time.Duration {
	if steps <= 0 {
		return nil
	}
	schedule := make([]time.Duration, 0, steps)
	current := time.Duration(0)
	for i := 0; i < steps; i++ {
		if current == 0 {
			current = minInterval
		} else {
			current = min(current*2, maxInterval)
		}
		schedule = append(schedule, current)
	}
	return schedule
}

func (t *adaptiveTimer) logDetails(sample memorySample) string {
	switch t.policyMode {
	case policyModeMemoryLimit, policyModeNetworkExtension:
		headroom := uint64(0)
		if sample.usage < t.memoryLimit {
			headroom = t.memoryLimit - sample.usage
		}
		return ", limit: " + byteformats.FormatMemoryBytes(t.memoryLimit) + ", headroom: " + byteformats.FormatMemoryBytes(headroom)
	case policyModeAvailable:
		if sample.availableKnown {
			return ", available: " + byteformats.FormatMemoryBytes(sample.available)
		}
	}
	return ""
}

func nextPressureState(current pressureState, shouldTrigger, shouldArm bool) pressureState {
	if current == pressureStateTriggered {
		// Exit the crisis state at the ARMED line, not at resume. The resume line is the idle
		// hysteresis floor (23 MiB under the explicit iOS NetworkExtension ladder); a process
		// can sit below the trigger while still above armed, so using resume here pinned the
		// killer in Triggered after one reset and kept GOMEMLIMIT/ReleaseMemory pressure on a
		// process that was no longer at the armed level. Upstream 9c2aa1bed32a.
		if shouldArm {
			return pressureStateTriggered
		}
		return pressureStateNormal
	}
	if shouldTrigger {
		return pressureStateTriggered
	}
	if shouldArm {
		return pressureStateArmed
	}
	return pressureStateNormal
}

// readMemorySample reads the process footprint, and the available-memory figure when the
// platform actually provides one.
//
// # Why availableKnown is not simply set by mode
//
// The previous version marked the sample "known" whenever the mode was one that could use
// it. That conflates two different states: "the platform says there are N bytes free" and
// "this platform has no such API". On the second, memory.Available() returns 0, and a
// zero read as a real measurement means "no memory available" - the timer would treat a
// healthy process on an unsupported platform as being in permanent critical pressure.
//
// memory.AvailableAvailable() is the platform's own answer to whether the figure is
// meaningful, so it decides.
//
// # Why the footprint has no equivalent "TotalAvailable()" call
//
// It has one, but it is not trustworthy for this question: memory_darwin.go returns true
// unconditionally, so on Darwin it says "the API exists" and never "this read succeeded".
// task_info can still fail, and it returns 0 when it does. A zero footprint is not a
// measurement - no live process occupies zero bytes - which is the one signal available at
// this layer and the reason footprintUnavailable exists. See memorySample.
func readMemorySample(mode policyMode) memorySample {
	return readMemorySampleFor(mode, memory.Total())
}

// readMemorySampleFor is readMemorySample with the platform read injected, so the failed-read
// classification is testable without a device whose task_info fails on demand.
func readMemorySampleFor(mode policyMode, total uint64) memorySample {
	sample := sampleFromTotal(total)
	if mode == policyModeAvailable || mode == policyModeNetworkExtension {
		if memory.AvailableAvailable() {
			sample.available = memory.Available()
			sample.availableKnown = true
		}
	}
	return sample
}

// sampleFromTotal builds a footprint sample from one platform read.
//
// A zero read is classified as unavailable here, once, so the state machine, the reclaim decision and
// the report all agree about what zero means. A live process cannot occupy zero bytes; the platform
// wrapper returns 0 when task_info fails.
func sampleFromTotal(total uint64) memorySample {
	return memorySample{usage: total, footprintUnavailable: total == 0}
}

// unmeasuredPressureState maps an unmeasurable footprint onto the one conservative state that needs no
// evidence.
//
// # Why ARMED and why never Normal, and why never Triggered
//
// Normal is the claim these tests forbid: it says the process has headroom it was unable to observe.
// Triggered is a crisis, and a crisis authorises a destructive reset (ReleaseMemory, forced GC) plus
// the most restrictive admission shape; manufacturing that from an absent measurement would make a
// broken platform API tear down live paths on its own.
//
// Armed is the only level that is both safe and evidence-free: admission tightens (half the creation
// limit, half the queue, half the wait), the TUN pools shrink, the sampling cadence shortens, and
// nothing is destroyed. A crisis that was already MEASURED is held rather than cleared, because a lost
// measurement is not evidence of recovery.
func unmeasuredPressureState(current pressureState) pressureState {
	if current == pressureStateTriggered {
		return pressureStateTriggered
	}
	return pressureStateArmed
}

func (s pressureState) String() string {
	switch s {
	case pressureStateArmed:
		return "armed"
	case pressureStateTriggered:
		return "triggered"
	default:
		return "normal"
	}
}
