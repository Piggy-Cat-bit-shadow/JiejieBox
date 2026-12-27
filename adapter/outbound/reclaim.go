package outbound

// Reclamation of deferred expansions: WHO releases an expanded node, WHEN, and under WHAT budget.
//
// # The problem this file exists for
//
// A deferred node costs ~0.7 KiB while it is only a recipe and ~3.6 KiB once it is expanded (MEASURED
// on this tree, see the report). That is the whole point of deferring - until something dials every
// node. A full URLTest round over a 1000-node subscription expands all 1000, and without eviction the
// prototype is then 41% MORE expensive than the eager construction it replaced. Deferring without
// reclaiming is not a memory optimisation, it is a leak with a delayed invoice.
//
// # Who
//
// The MANAGER, because it already owns the one namespace of published objects and it is the only
// component that can see all of them (Outbounds). The individual node never decides anything: it
// answers a read-only observation and it accepts an Evict. That split is deliberate - a policy spread
// over N objects is N chances to disagree with itself, and a node cannot see its siblings.
//
// # When
//
// Three triggers, all of them EXISTING signals. No new sampler, no new timer, no ticker:
//
//  1. The existing idle walk. route/reference.go's retireIdleOwners already walks every outbound
//     for DEEP_IDLE, the memory pass and the resume boundary and asks for CloseIdleConnections; a
//     deferred node reports that walk to its owner (LazyOutbound.NotifyIdleWalk), and the owner may
//     sweep. Debounced by MinInterval because the walk visits every object.
//  2. Demand. An expansion that pushes the live count past the budget asks for one sweep. That is
//     what bounds a full probe round WHILE it runs instead of after the fact, and it needs no clock.
//  3. Explicitly, ReclaimDeferredExpansions, for a product that knows a round just finished.
//
// # What budget
//
// Two upper bounds, both enforced by one sweep: a COUNT (MaxExpanded) and an ESTIMATED BYTE total
// (MaxBytes). The count bounds the number of round trips a later idle walk can make; the byte total
// bounds what a heavier protocol may keep per node. Both shrink under pressure - with the SAME
// resourceguard level the admission gate and the build gate already read, not a second measurement.
//
// # What is never evicted
//
// An expansion that anything is using: a manager hand-off lease, a dial in flight, or an open
// connection. Evict makes that decision under the object's own lock (see LazyOutbound.Evict), so the
// policy cannot get it wrong; the sweep can only choose among nodes whose observation says Idle.
//
// Eviction is always LRU: the node that has gone unused longest is the one least likely to be dialled
// next, and a node that is being used is excluded before ordering matters.

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing/service"
)

// ReclaimCause names why one sweep ran. It is reported, never interpreted: a policy change must not
// have to reverse-engineer which caller it is serving.
type ReclaimCause uint8

const (
	// ReclaimCauseIdleWalk: the existing idle walk reached a deferred node.
	ReclaimCauseIdleWalk ReclaimCause = iota
	// ReclaimCauseBudget: an expansion pushed the live count past the budget.
	ReclaimCauseBudget
	// ReclaimCauseExplicit: a caller asked for a sweep.
	ReclaimCauseExplicit
	// ReclaimCauseIdleWalkReport is the per-object fan-out that LazyOutbound.NotifyIdleWalk
	// sends while a walk passes through the namespace. It is distinct from the completed
	// walk boundary request (ReclaimCauseIdleWalk): only this fan-out is coalesced by
	// BeginIdleWalk/EndIdleWalk. A boundary request from another, concurrently finishing
	// walk (timer or Box.deep-idle) is an independent trigger and must never be swallowed
	// by a batch owned by a different walk.
	ReclaimCauseIdleWalkReport
)

func (c ReclaimCause) String() string {
	switch c {
	case ReclaimCauseIdleWalk:
		return "idle-walk"
	case ReclaimCauseBudget:
		return "budget"
	case ReclaimCauseExplicit:
		return "explicit"
	case ReclaimCauseIdleWalkReport:
		return "idle-walk-report"
	default:
		return "unknown"
	}
}

// DeferredExpansion is the OPTIONAL capability a deferred object exposes to the reclamation policy.
//
// It is the smallest surface that can be swept: a read-only observation and the release verb the
// object already has. Anything else - which node to pick, how many, under what pressure - belongs to
// the owner, so a protocol implements two methods and gets the whole policy.
type DeferredExpansion interface {
	adapter.Outbound
	// ExpansionObservation reports the current residency. It must never build, dial or block on
	// another goroutine: a sweep runs it for every published object, and a management query may run
	// it too.
	ExpansionObservation() ExpansionObservation
	// Evict releases the expansion if nothing is using it, and reports whether it did.
	Evict() bool
}

// DeferredReclaimPolicy is the budget and the cadence of the sweep.
// ResidencyUnit classifies what an expansion costs, so a budget can hold heavy and light objects to
// different caps. The zero value is the ordinary case (an outbound whose expansion is kilobytes), which
// is why every existing implementer keeps working untouched.
type ResidencyUnit uint8

const (
	// ResidencyUnitDefault is an expansion on the scale this tree has always measured: one lazy
	// outbound runtime, kilobytes.
	ResidencyUnitDefault ResidencyUnit = iota
	// ResidencyUnitHeavy is an expansion on the scale of a device or a tunnel stack: megabytes, and
	// the reason a count cap matters more than a byte cap.
	ResidencyUnitHeavy
)

// String names the unit that follows the ResidencyUnit value. The report must carry what an
// estimate counts; an unknown value is kept distinct rather than folded into "default".
func (u ResidencyUnit) String() string {
	switch u {
	case ResidencyUnitDefault:
		return "default"
	case ResidencyUnitHeavy:
		return "heavy"
	default:
		return "unknown"
	}
}

// unitCap returns the configured count cap for a unit, and whether per-unit accounting is on at all.
// A unit with no entry is capped by MaxExpanded, so a policy that lists only the heavy unit still holds
// everything else to the global number.
// isZero reports whether the policy was never configured. It replaces a struct comparison, which a map
// field makes impossible.
func (p DeferredReclaimPolicy) isZero() bool {
	return p.MaxExpanded == 0 && p.MaxBytes == 0 && p.AssumedExpansionBytes == 0 &&
		p.MaxEvictionsPerSweep == 0 && p.MinInterval == 0 && p.MaxExpandedPerUnit == nil
}

func (p DeferredReclaimPolicy) unitCap(unit ResidencyUnit) (int, bool) {
	if p.MaxExpandedPerUnit == nil {
		return 0, false
	}
	if cap, found := p.MaxExpandedPerUnit[unit]; found {
		return cap, true
	}
	if p.MaxExpanded > 0 {
		return p.MaxExpanded, true
	}
	return 0, false
}

type DeferredReclaimPolicy struct {
	// MaxExpanded is the hard cap on simultaneously expanded deferred nodes. Zero disables the cap
	// (not the sweep); a negative value disables reclamation entirely (see
	// Manager.DisableDeferredReclaim).
	MaxExpanded int
	// MaxExpandedPerUnit, when set, holds each residency unit to its own count cap instead of the
	// single MaxExpanded. A unit with no entry falls back to MaxExpanded. It is nil by default, and
	// nil means exactly the previous behaviour.
	MaxExpandedPerUnit map[ResidencyUnit]int
	// MaxBytes is the estimated total the expansions may hold. The estimate per node comes from its
	// own observation, or from AssumedExpansionBytes when the protocol does not estimate.
	MaxBytes int64
	// AssumedExpansionBytes is used when an observation reports no estimate. It is the MEASURED cost
	// of an expanded node of the only protocol this tree currently admits, and it is an assumption
	// for any other one - a protocol whose expansion is much heavier must report its own.
	AssumedExpansionBytes int64
	// MaxEvictionsPerSweep bounds one sweep's teardown work. Each eviction runs the protocol's
	// Start-registered cleanups inline, so an unbounded sweep would be an unbounded pause. MEASURED:
	// 5.2 us per eviction on this tree (936 evictions of a 1000-node probe in 4.9 ms), so 256 puts a
	// hard ceiling of ~1.4 ms on one sweep while still letting a fully expanded 1000-node library
	// converge in four sweeps instead of thirty. The demand trigger is asynchronous, so this ceiling
	// is CPU on one goroutine, never a stall in a dial.
	MaxEvictionsPerSweep int
	// MinInterval debounces the walk-triggered sweep: the existing idle walk asks every outbound, so
	// without it one walk over a 1000-node namespace would ask for 1000 sweeps. The demand trigger is
	// not debounced by time - it is bounded by MaxEvictionsPerSweep and by single-flight instead.
	MinInterval time.Duration
}

// DefaultDeferredReclaimPolicy is the budget the manager installs together with the deferred seam.
//
// # Where the numbers come from
//
// MEASURED on this tree (10 000 never-dialled Trojan nodes, real Manager): a never-dialled deferred
// node holds 698 B and an expanded one holds 3 603 B, so one expansion costs about 2.9 KiB. The
// per-node estimate below is that expansion cost rounded up (3 KiB); the never-dialled floor is not
// reclaimable and is therefore not in the budget.
//
//   - MaxExpanded = 64: a session's real working set is a handful of nodes, so 64 is far above the
//     steady state and still bounds a full probe round of an arbitrarily large subscription to
//     64 x 3 KiB ~= 192 KiB, against 2.9 MiB for the same round unreclaimed (1000 nodes) and 29 MiB
//     for 10 000. Above 64 the extra memory buys nothing a rebuild (~3 us) would not restore.
//   - MaxBytes = 256 KiB: it does not bind for Trojan (64 x 3 KiB), and it is what bounds a protocol
//     whose expansion is heavier - a node with a pooled transport is 5-10x that size, and this cap
//     then decides the count instead of the count deciding the bytes.
//   - MaxEvictionsPerSweep = 256: MEASURED at 5.2 us per eviction (a 1000-node probe's 936
//     evictions took 4.9 ms), so one sweep costs at most ~1.4 ms of one goroutine - the demand trigger
//     runs off the dial path and the walk trigger runs on the timer's goroutine. Four sweeps converge
//     a library that a probe expanded completely.
//   - MinInterval = 30 s: the existing idle policy's own cooldown between idle passes
//     (service/oomkiller defaultIdleCooldown). Matching it means a deferred node cannot be swept by
//     the walk more often than the walk itself is allowed to run.
func DefaultDeferredReclaimPolicy() DeferredReclaimPolicy {
	return DeferredReclaimPolicy{
		MaxExpanded:           64,
		MaxBytes:              256 * 1024,
		AssumedExpansionBytes: 3 * 1024,
		MaxEvictionsPerSweep:  256,
		MinInterval:           30 * time.Second,
	}
}

// ProductionDeferredReclaimPolicy is the budget the production Box installs for its own deferred
// seam: DefaultDeferredReclaimPolicy plus the per-unit count cap.
//
// # Why the per-unit cap is a PRODUCTION layer, not the library default
//
// The default value is also what an embedder and every unit test of the sweep's arithmetic get, and
// it has always meant "one global count". Adding a unit map to it would silently change the meaning
// of a policy a caller constructed for its own numbers, and it would make a test that installs a
// target cap inherit a second cap it never asked for. The production assembly is the place that
// KNOWS it is running a Box with endpoint-scale objects (and installs the deferred seam at all), so
// that is where the cap belongs: box_deferred.go installs this policy together with the seam.
//
// # Where the number comes from
//
// Device-scale expansions (a WireGuard device, a tunnel stack) cost megabytes each; four of them is
// the order of the 256 KiB global byte budget divided by that cost, and it is far above the number of
// heavy endpoints a phone configuration carries. A unit with no entry still falls back to
// MaxExpanded, and a caller that wants no per-unit accounting sets the map to nil through
// SetDeferredReclaimPolicy.
func ProductionDeferredReclaimPolicy() DeferredReclaimPolicy {
	policy := DefaultDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[ResidencyUnit]int{ResidencyUnitHeavy: 4}
	return policy
}

// pressurized returns the policy as it applies at one pressure level. The levels are resourceguard's,
// i.e. the same ones the admission gate and the build reservation tighten with: at Armed the budget
// halves, at Critical it drops to an eighth, always keeping a floor of two so the node a flow is
// about to use (and its detour) is not released on every pressure transition.
//
// # Why the floor is clamped to the configured budget
//
// A floor is a LOWER bound on how far pressure may shrink a budget; it is not permission to grow one.
// Written without the clamp, a budget of one expansion became TWO under Critical pressure (max(1/8,2)),
// and a byte budget below two expansions' worth was raised the same way - i.e. a pressure event made
// the process hold more than the operator configured, which is the exact opposite of what the level is
// for. The floor therefore takes the configured value as its ceiling, and the byte floor is computed
// only when it cannot overflow (AssumedExpansionBytes is an int64 an embedder supplies).
func (p DeferredReclaimPolicy) pressurized(level resourceguard.Level) DeferredReclaimPolicy {
	if level == resourceguard.LevelNormal {
		return p
	}
	divisor := 2
	if level == resourceguard.LevelCritical {
		divisor = 8
	}
	if p.MaxExpanded > 0 {
		p.MaxExpanded = pressureScaledCount(p.MaxExpanded, divisor)
	}
	if p.MaxBytes > 0 {
		// Two expansions' worth, without multiplying past MaxInt64 and never above what was configured.
		floor := p.MaxBytes
		if p.AssumedExpansionBytes > 0 && p.AssumedExpansionBytes <= p.MaxBytes/2 {
			floor = p.AssumedExpansionBytes * 2
		}
		p.MaxBytes = max(p.MaxBytes/int64(divisor), floor)
	}
	if p.MaxExpandedPerUnit != nil {
		// The per-unit caps are count budgets too, so pressure has to tighten them as well. Without
		// this a policy whose ONLY count bound is a per-unit cap (MaxExpanded disabled) is completely
		// pressure-insensitive: the crisis the sweep exists for releases nothing, and the device-scale
		// unit keeps its full configured residency.
		//
		// The same divisor and the same floor rule as MaxExpanded apply, with the floor clamped to
		// what was configured exactly as above. A negative entry means "this unit is not count-capped"
		// for the sweep (unitCap ignores it), so it stays negative. The map is COPIED: the policy is a
		// value but its map is shared with the stored policy, and scaling in place would mutate the
		// operator's configuration on the first pressure event.
		scaled := make(map[ResidencyUnit]int, len(p.MaxExpandedPerUnit))
		for unit, unitMax := range p.MaxExpandedPerUnit {
			if unitMax < 0 {
				scaled[unit] = unitMax
				continue
			}
			scaled[unit] = pressureScaledCount(unitMax, divisor)
		}
		p.MaxExpandedPerUnit = scaled
	}
	return p
}

// pressureScaledCount is the one count transform shared by pressurized and the demand
// threshold. The floor is clamped to the configured count so pressure never raises a budget.
func pressureScaledCount(count, divisor int) int {
	if count < 0 {
		return count
	}
	floor := 2
	if count < floor {
		floor = count
	}
	return max(count/divisor, floor)
}

// ReclaimResult is one sweep's outcome. It is a report, not a promise: Expanded is what the sweep
// observed before acting, and Evicted is how many the object layer actually released.
type ReclaimResult struct {
	Cause ReclaimCause
	Level resourceguard.Level
	// BudgetVersion, BudgetGeneration and BudgetGenerationActive are copied from the same
	// BudgetAuthority snapshot that supplied Level on the default guard-sourced path. They let a
	// caller see which instance generation/authorization shaped this sweep; they are zero/false
	// for an explicit SetDeferredReclaimPressure callback or a legacy non-authority Guard.
	BudgetVersion          resourceguard.BudgetVersion
	BudgetGeneration       uint64
	BudgetGenerationActive bool
	Expanded               int
	// Building is the number of admitted-but-not-yet-published heavy builds (reservations) that
	// counted against the same budget as Expanded in this sweep.
	Building       int
	Target         int
	EstimatedBytes int64
	BudgetBytes    int64
	Evicted        int
	ReleasedBytes  int64
	// InUse is how many expanded nodes the sweep would not touch because something was using them
	// (a lease, a dial, or an open connection).
	InUse int
	// DeferredByBudget is how many candidates were left for a later sweep because this one hit
	// MaxEvictionsPerSweep.
	DeferredByBudget int
	// EvictedByUnit breaks the evictions down per residency unit, so a policy with per-unit caps
	// can be checked against what actually happened. Nil unless per-unit accounting is configured.
	EvictedByUnit map[ResidencyUnit]int
}

// deferredReclaimState is the manager's own half of the policy: the settings, the single-flight flag
// that keeps one sweep in the air, and the debounce clock. It is a separate struct so the Manager's
// hot fields are not padded by policy state.
type deferredReclaimState struct {
	access    sync.Mutex
	enabled   bool
	policy    DeferredReclaimPolicy
	pressure  func(context.Context) resourceguard.Level
	lastSweep time.Time
	sweeping  bool
	// rerun records a trigger that arrived while a sweep was already in flight. The sweep
	// snapshots the published namespace when it starts, so a node published after that snapshot
	// is invisible to it; dropping the request left the namespace above its budget until an
	// unrelated event happened to walk again. One coalesced re-sweep after the current one closes
	// the window without allowing more than one sweep in flight.
	rerun      bool
	rerunCause ReclaimCause
	// idleWalkBatches counts the NetworkManager walk bodies currently open. Inside one
	// body every lazy owner may send NotifyIdleWalk and the boundary then sends one
	// common request. Those per-object calls are fan-out of the SAME walk and are
	// dropped here; the boundary request after EndIdleWalk is the one trigger. Other
	// causes are never batched. A boundary request that finds a sweep in flight still
	// takes the normal rerun path below, which is what catches a heavy endpoint that
	// became Expanded after the in-flight sweep's snapshot (heavy endpoints do not
	// call NoteExpansionPublished).
	idleWalkBatches int
	// idleWalkSweepCredit is how many still-open idle-walk bodies overlapped a sweep that has
	// since completed. Their per-object reports were batched away while the sweep was running,
	// so each completed boundary may bypass MinInterval once: a walk that started during the
	// sweep can finish after it and still cover an expansion the sweep's snapshot missed.
	idleWalkSweepCredit int
	// pending is the number of expansions the objects have reported and not yet reported releasing.
	// It is a TRIGGER only - the sweep counts the published objects itself - but it is kept exact by
	// construction (one increment per publish, one decrement per release), so the demand trigger fires
	// as soon as the live count passes the budget AND falls silent as soon as it drops back under it.
	pending atomic.Int64
	// evictedTotal is the cumulative number of EXPANSION OBJECTS whose Evict returned true in a
	// manager sweep. It is an object count reported by the creator of the policy (not an estimate
	// of bytes, pages or footprint) and exists so a caller can tell a real release from a sweep
	// that found nothing to do. Read through DeferredEvictions.
	evictedTotal atomic.Uint64
	// buildReserved is the heavy-build admission ledger. A reservation is an expansion that has
	// been admitted to build but whose object does not report Expanded yet; counting it with the
	// published inventory is what keeps concurrent first builds inside the same per-unit cap.
	// Guarded by access, like policy/enabled.
	buildReserved map[ResidencyUnit]int
	// buildDecision serialises an inventory snapshot with the reservation increment. It is never
	// held while waiting for a permit: waiters observe the wake channel or the poll fallback.
	buildDecision sync.Mutex
	// buildWake is closed and replaced to wake admitted-build waiters when a reservation ends or
	// a sweep releases a resident. Nil until someone waits.
	buildWake chan struct{}
}

// SetDeferredReclaimPolicy replaces the budget. It does not sweep by itself: a policy change takes
// effect on the next trigger, which keeps "changing a setting" from doing teardown work inline.
func (m *Manager) SetDeferredReclaimPolicy(policy DeferredReclaimPolicy) {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	state.access.Lock()
	state.policy = policy
	state.enabled = policy.MaxExpanded >= 0
	state.signalBuildWaitersLocked()
	state.access.Unlock()
}

// DisableDeferredReclaim stops all sweeps. The deferred seam keeps working: nodes are still built on
// demand, they are just never released automatically. It exists for an embedder that wants the object
// layer without a policy, and for tests that must observe a set of expansions stay put.
func (m *Manager) DisableDeferredReclaim() {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	state.access.Lock()
	state.enabled = false
	state.signalBuildWaitersLocked()
	state.access.Unlock()
}

// DeferredReclaimPolicy reports the budget currently installed and whether reclamation is armed.
//
// It is a read-only query for diagnostics and for the assembly test that asserts the production
// policy (DefaultDeferredReclaimPolicy plus the per-unit heavy cap) is what a Box actually installs.
// It copies the map, so a caller cannot mutate the live policy through the answer.
func (m *Manager) DeferredReclaimPolicy() (DeferredReclaimPolicy, bool) {
	if m == nil {
		return DeferredReclaimPolicy{}, false
	}
	state := &m.deferredReclaim
	state.access.Lock()
	defer state.access.Unlock()
	policy := state.policy
	if policy.MaxExpandedPerUnit != nil {
		units := make(map[ResidencyUnit]int, len(policy.MaxExpandedPerUnit))
		for unit, cap := range policy.MaxExpandedPerUnit {
			units[unit] = cap
		}
		policy.MaxExpandedPerUnit = units
	}
	return policy, state.enabled
}

// SetDeferredReclaimPressure installs the pressure source. It must be the process's ONE pressure
// fact - resourceguard.Guard.Level, which service/oomkiller feeds from the timer that already samples
// the footprint - and not a second measurement: a policy that samples for itself can disagree with
// the reclaim path about what state the process is in.
//
// A nil source restores the default, which reads resourceguard.FromContext from the context the
// trigger carried (the deferred node's construction context, i.e. the Box context the guard was
// registered on).
func (m *Manager) SetDeferredReclaimPressure(pressure func(context.Context) resourceguard.Level) {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	state.access.Lock()
	state.pressure = pressure
	state.signalBuildWaitersLocked()
	state.access.Unlock()
}

// deferredReclaimPressureSnapshot reads the guard the pressure policy owner registered. No guard
// means no pressure policy, which is resourceguard.LevelNormal - the same mapping the build gate uses.
//
// An authority-backed guard is read as ONE BudgetSnapshot (Level/Version/Generation atomically);
// the snapshot fields are returned with the sweep result so it is attributable to that published
// policy. A legacy guard falls back to its Level (zero snapshot fields). Both are the READ-ONLY
// half: a reclaim policy asks what the owner decided, it does not advance the guard's state machine,
// and reading it cannot run a shed hook. That matters here more than anywhere else - a policy that
// advanced the guard would inspect pressure and thereby trigger the very CloseIdle/CloseAll pass it
// is deciding about (g3-dm/M09).
func deferredReclaimPressureSnapshot(ctx context.Context) (level resourceguard.Level, version resourceguard.BudgetVersion, generation uint64, active bool) {
	if ctx == nil {
		return resourceguard.LevelNormal, 0, 0, false
	}
	guard := resourceguard.FromContext(ctx)
	if guard == nil {
		return resourceguard.LevelNormal, 0, 0, false
	}
	if snapshot, ok := guard.BudgetSnapshot(); ok {
		return snapshot.Level, snapshot.Version, snapshot.Generation, snapshot.GenerationActive
	}
	return guard.Level(), 0, 0, false
}

// DeferredReclaimEnabled reports whether sweeps are armed. It is a read-only query: it builds
// nothing and takes only the policy lock.
func (m *Manager) DeferredReclaimEnabled() bool {
	if m == nil {
		return false
	}
	state := &m.deferredReclaim
	state.access.Lock()
	enabled := state.enabled
	state.access.Unlock()
	return enabled
}

// DeferredExpansionCount reports how many published nodes are expanded right now. It is a pure
// query over the published namespace: it takes no build, no dial and no eviction, and a never-built
// node is not counted.
func (m *Manager) DeferredExpansionCount() int {
	if m == nil {
		return 0
	}
	expanded := 0
	for _, object := range m.Outbounds() {
		deferred, isDeferred := object.(DeferredExpansion)
		if !isDeferred {
			continue
		}
		if deferred.ExpansionObservation().Expanded {
			expanded++
		}
	}
	return expanded
}

// DeferredEvictions returns the cumulative number of expansion objects that a manager sweep
// actually evicted: each increment is a candidate.object.Evict() that returned true after the
// object's own lock, lease and activity checks. It is a real OBJECT RELEASE count owned by the
// policy, not an estimate of bytes, pages or footprint, and it is read-only.
//
// The counter is process-lifetime monotonic for this manager. A caller that wants to know whether
// one of its actions released something records the value before the action and compares later;
// a later sweep (for example the asynchronous deferred sweep a completed idle walk requests) is
// included because the eviction is a real release regardless of who requested the sweep.
func (m *Manager) DeferredEvictions() uint64 {
	if m == nil {
		return 0
	}
	return m.deferredReclaim.evictedTotal.Load()
}

// NoteExpansionPublished is called by a deferred object after it publishes an expansion. It is on the
// dial path, so it does one atomic add, one allocation-free pressure-level read for the threshold,
// and (only when the trigger fires) one goroutine hand-off.
// The trigger compares the pending count with the SAME pressured count bound the sweep enforces:
// at Critical a production budget of 64 expands to 8 counts, so the ninth expansion must ask for
// the sweep instead of waiting for the next idle walk (which may never come while pressure holds).
//
// The count is incremented BEFORE the enabled check, because NoteExpansionReleased decrements
// unconditionally: a policy that is disarmed and re-armed must not inherit a count that is missing the
// publishes made while it was disarmed. That drift made the demand trigger fall silent exactly when a
// process was already over budget - only the 30-second idle walk would have noticed. Keeping the
// increment unconditional costs one atomic add and makes the pair exact by construction.
func (m *Manager) NoteExpansionPublished(ctx context.Context) {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	pending := state.pending.Add(1)
	state.access.Lock()
	enabled := state.enabled
	policy := state.policy
	pressure := state.pressure
	state.access.Unlock()
	if !enabled {
		return
	}
	level := resourceguard.LevelNormal
	if pressure != nil {
		level = pressure(ctx)
	} else {
		level = deferredReclaimPressureLevel(ctx)
	}
	threshold, hasCountCap := policy.demandCountThresholdAt(level)
	if !hasCountCap || int(pending) <= threshold {
		return
	}
	m.RequestDeferredReclaim(ctx, ReclaimCauseBudget)
}

// demandCountThreshold is the count bound the shared pending counter is compared with.
//
// The pending counter is a TOTAL over the deferred objects that report a publish, so a cap for an
// unrelated unit must not be applied to it. ProductionDeferredReclaimPolicy carries a heavy-endpoint
// cap of 4 beside the global cap of 64. Using the minimum put every light default-unit publish past
// the fourth above the threshold and launched a full sweep that could find nothing; a sequential
// probe round then paid O(N^2) observations and a fresh candidate slice per publish. The heavy cap
// is still enforced by every sweep and by the idle-walk boundary.
//
// The global cap and an explicit default-unit cap both describe the objects that increment pending,
// so they set the threshold. A policy that configures ONLY per-unit caps keeps the smallest declared
// cap as its demand threshold: without a global or default-unit bound that is the only count bound
// the trigger can honour. A cap of zero is a real cap; negative entries mean "not capped" and are
// skipped. hasCountCap=false means no count bound exists.
func (p DeferredReclaimPolicy) demandCountThreshold() (int, bool) {
	return p.demandCountThresholdAt(resourceguard.LevelNormal)
}

// demandCountThresholdAt is demandCountThreshold after the same count pressure transform the
// sweep applies. It computes only the scalar threshold and never copies MaxExpandedPerUnit:
// NoteExpansionPublished calls it for every expansion on the dial path.
func (p DeferredReclaimPolicy) demandCountThresholdAt(level resourceguard.Level) (int, bool) {
	divisor := 0
	switch level {
	case resourceguard.LevelArmed:
		divisor = 2
	case resourceguard.LevelCritical:
		divisor = 8
	}
	scaled := func(countCap int) int {
		if divisor == 0 || countCap < 0 {
			return countCap
		}
		return pressureScaledCount(countCap, divisor)
	}
	threshold, found := 0, false
	consider := func(countCap int) {
		countCap = scaled(countCap)
		if countCap < 0 {
			return
		}
		if !found || countCap < threshold {
			threshold = countCap
			found = true
		}
	}
	// MaxExpanded == 0 disables the global count cap (it does not mean "cap at zero"), so only a
	// positive value is a count bound. A per-unit entry is different by contract: 0 is a real cap.
	if p.MaxExpanded > 0 {
		consider(p.MaxExpanded)
	}
	defaultCap, hasDefaultCap := p.MaxExpandedPerUnit[ResidencyUnitDefault]
	if hasDefaultCap {
		consider(defaultCap)
	}
	if !found && !hasDefaultCap {
		for _, unitCap := range p.MaxExpandedPerUnit {
			consider(unitCap)
		}
	}
	return threshold, found
}

// deferredReclaimPressureLevel reads only the level the sweep would apply. Unlike
// deferredReclaimPressureSnapshot it never clones the authority's publication maps: the demand
// trigger calls it for every expansion on the dial path. EffectiveLevel is documented as exactly
// Snapshot().Level at the same lock boundary; a legacy guard's Level is a published atomic.
func deferredReclaimPressureLevel(ctx context.Context) resourceguard.Level {
	if ctx == nil {
		return resourceguard.LevelNormal
	}
	guard := resourceguard.FromContext(ctx)
	if guard == nil {
		return resourceguard.LevelNormal
	}
	if authority := guard.BudgetAuthority(); authority != nil {
		return authority.EffectiveLevel()
	}
	return guard.Level()
}

// NoteExpansionReleased is called by a deferred object after it released an expansion, so the demand
// trigger does not drift upward as nodes are evicted.
func (m *Manager) NoteExpansionReleased() {
	if m == nil {
		return
	}
	m.deferredReclaim.pending.Add(-1)
}

// RequestDeferredReclaim asks for one sweep without waiting for it. Single-flight: one sweep is in
// the air at a time. A DEMAND or EXPLICIT request that arrives while a sweep is running is coalesced
// into ONE follow-up sweep, not dropped: the running sweep snapshots the namespace when it began, so
// a node published after that snapshot is invisible to it and would otherwise leave the namespace
// above its budget until some unrelated event walked again.
//
// IDLE-WALK fan-out inside one managed walk is collapsed by BeginIdleWalk/EndIdleWalk below: the
// per-object NotifyIdleWalk calls use ReclaimCauseIdleWalkReport and are dropped while the walk body
// is open; the single boundary request the walk sends after EndIdleWalk uses ReclaimCauseIdleWalk
// and is the trigger. The two causes are deliberately different: idleWalkBatches is manager-wide,
// so suppressing by cause=IdleWalk alone would also swallow a completed walk's boundary request
// while a different walk is still open (overlapping timer walks, or Box.deep-idle during a timer
// walk). Boundary requests are never batched.
//
// A boundary request that arrives while a sweep is already in flight still takes the normal rerun
// path (like a demand or explicit request): a heavy endpoint can become Expanded after that
// sweep's snapshot and does not call NoteExpansionPublished, so dropping its walk's boundary
// request would leave it over budget until a later walk clears MinInterval. The two mechanisms
// are different: batching removes same-walk per-object fan-out, rerun preserves coverage for
// changes the snapshot could not see.
//
// BeginIdleWalk and EndIdleWalk are exported for the route package's walk boundary. They are only
// markers around an existing walk, do not sweep, start no goroutine and do nothing when the manager
// is nil. Nested opens are counted, and EndIdleWalk never lets the count go negative.
func (m *Manager) BeginIdleWalk() {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	state.access.Lock()
	state.idleWalkBatches++
	state.access.Unlock()
}

func (m *Manager) EndIdleWalk() {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	state.access.Lock()
	if state.idleWalkBatches > 0 {
		state.idleWalkBatches--
	}
	state.access.Unlock()
}

func (m *Manager) RequestDeferredReclaim(ctx context.Context, cause ReclaimCause) {
	if m == nil {
		return
	}
	state := &m.deferredReclaim
	state.access.Lock()
	if !state.enabled {
		state.access.Unlock()
		return
	}
	if cause == ReclaimCauseIdleWalkReport && state.idleWalkBatches > 0 {
		// A per-object report from a walk whose body is open. The walk boundary sends
		// the one IdleWalk request after EndIdleWalk; individual notifications must not
		// each start or follow-up a sweep (and in particular must not bypass MinInterval).
		// A boundary request from another already-completed walk is a different cause and
		// is never discarded here.
		state.access.Unlock()
		return
	}
	if state.sweeping {
		state.rerun = true
		state.rerunCause = cause
		state.access.Unlock()
		return
	}
	if (cause == ReclaimCauseIdleWalk || cause == ReclaimCauseIdleWalkReport) &&
		!state.lastSweep.IsZero() && time.Since(state.lastSweep) < state.policy.MinInterval {
		if cause == ReclaimCauseIdleWalk && state.idleWalkSweepCredit > 0 {
			state.idleWalkSweepCredit--
		} else {
			state.access.Unlock()
			return
		}
	}
	state.sweeping = true
	state.access.Unlock()
	go func() {
		currentCause := cause
		for {
			m.ReclaimDeferredExpansions(ctx, currentCause)
			state.access.Lock()
			state.lastSweep = time.Now()
			// These walks are still open when the sweep returns, so they began before its snapshot
			// could see their demand. Each gets one boundary through MinInterval above; assigning
			// (not adding) also clears credit for a walk whose boundary already ran.
			state.idleWalkSweepCredit = state.idleWalkBatches
			if state.rerun && state.enabled {
				state.rerun = false
				currentCause = state.rerunCause
				state.access.Unlock()
				continue
			}
			state.rerun = false
			state.sweeping = false
			state.access.Unlock()
			return
		}
	}()
}

// ReclaimDeferredExpansions runs one sweep synchronously and reports what it did.
//
// It is safe to call from any goroutine, including while traffic flows: every eviction decision is
// made by the object under its own lock, and a node in use is refused there. It never builds, never
// dials and never publishes.
// deferredExpansionCandidates names every published owner the budget may reclaim.
//
// It is not just m.Outbounds(): a WireGuard, MASWG or MASQUE endpoint is published by the ENDPOINT
// manager, and the round-08 audit measured that a heavy endpoint implementing DeferredExpansion was
// never visited by any sweep while a deferred outbound was evicted in the same pass. The namespace, not
// the type of the object, is what the budget has to cover.
//
// The endpoint manager is read from the context the caller already passes, so nothing about the
// Manager's construction changes and a Manager built without a context simply yields outbounds only -
// the previous behaviour exactly.
func (m *Manager) deferredExpansionCandidates(ctx context.Context) []any {
	outbounds := m.Outbounds()
	var endpointManager adapter.EndpointManager
	if ctx != nil {
		endpointManager = service.FromContext[adapter.EndpointManager](ctx)
	}
	if endpointManager == nil {
		// The manager was constructed with its endpoint namespace; a build reservation is made
		// from the dial context, which carries no service registry. Fall back to the owner's own
		// endpoint manager so admission sees the same namespace as a Box sweep.
		endpointManager = m.endpoint
	}
	if endpointManager == nil {
		combined := make([]any, len(outbounds))
		for i, outbound := range outbounds {
			combined[i] = outbound
		}
		return combined
	}
	endpoints := endpointManager.Endpoints()
	combined := make([]any, 0, len(outbounds)+len(endpoints))
	for _, outbound := range outbounds {
		combined = append(combined, outbound)
	}
	for _, endpoint := range endpoints {
		combined = append(combined, endpoint)
	}
	return combined
}

func (m *Manager) ReclaimDeferredExpansions(ctx context.Context, cause ReclaimCause) ReclaimResult {
	return m.reclaimDeferredExpansions(ctx, cause, 0)
}

// reclaimDeferredExpansions is ReclaimDeferredExpansions with an optional reservation-free demand:
// pendingHeavy is a build that has not been granted a reservation yet. Counting it against the cap
// lets the existing sweep free one idle published heavy resident before the build is admitted.
func (m *Manager) reclaimDeferredExpansions(ctx context.Context, cause ReclaimCause, pendingHeavy int) ReclaimResult {
	result := ReclaimResult{Cause: cause}
	if m == nil {
		return result
	}
	state := &m.deferredReclaim
	state.access.Lock()
	enabled := state.enabled
	policy := state.policy
	pressure := state.pressure
	reservations := make(map[ResidencyUnit]int, len(state.buildReserved))
	reservedTotal := 0
	for unit, count := range state.buildReserved {
		reservations[unit] = count
		reservedTotal += count
	}
	state.access.Unlock()
	if !enabled {
		return result
	}
	if pressure != nil {
		result.Level = pressure(ctx)
	} else {
		result.Level, result.BudgetVersion, result.BudgetGeneration, result.BudgetGenerationActive = deferredReclaimPressureSnapshot(ctx)
	}
	policy = policy.pressurized(result.Level)
	result.Target = policy.MaxExpanded
	result.BudgetBytes = policy.MaxBytes
	result.Building = reservedTotal

	// The victim list is built from ONE snapshot of the published namespace: an object removed or
	// replaced during the sweep is simply no longer there when its turn comes, and Evict refuses.
	type candidate struct {
		object    DeferredExpansion
		estimated int64
		idleFor   time.Duration
		sequence  int
		unit      ResidencyUnit
	}
	var candidates []candidate
	// expandedPerUnit is what the per-unit caps are compared against. It is filled even when no
	// per-unit cap is configured, because the cost is one map increment per expanded node and the
	// alternative is a second pass over the same observation.
	expandedPerUnit := make(map[ResidencyUnit]int, 2)
	for unit, count := range reservations {
		expandedPerUnit[unit] += count
	}
	if pendingHeavy > 0 {
		expandedPerUnit[ResidencyUnitHeavy] += pendingHeavy
	}
	estimatedTotal := int64(0)
	for sequence, object := range m.deferredExpansionCandidates(ctx) {
		deferred, isDeferred := object.(DeferredExpansion)
		if !isDeferred {
			continue
		}
		observation := deferred.ExpansionObservation()
		if !observation.Expanded {
			continue
		}
		result.Expanded++
		// The per-unit count describes the PUBLISHED namespace, so it is taken before the in-use check.
		// Counting only idle expansions made the cap one higher than configured for any unit with a live
		// member: the sweep could leave an evictable idle heavy next to an in-use one.
		expandedPerUnit[observation.Unit]++
		estimated := observation.EstimatedBytes
		if estimated <= 0 {
			estimated = policy.AssumedExpansionBytes
		}
		estimatedTotal += estimated
		if !observation.Idle() {
			result.InUse++
			continue
		}
		candidates = append(candidates, candidate{
			object:    deferred,
			estimated: estimated,
			idleFor:   observation.IdleFor,
			sequence:  sequence,
			unit:      observation.Unit,
		})
	}
	result.EstimatedBytes = estimatedTotal
	// Least recently used first; the sequence is the published order and only breaks ties, so a
	// sweep over a corpus measured in the same instant is still deterministic.
	sort.SliceStable(candidates, func(i int, j int) bool {
		if candidates[i].idleFor != candidates[j].idleFor {
			return candidates[i].idleFor > candidates[j].idleFor
		}
		return candidates[i].sequence < candidates[j].sequence
	})
	remaining := result.Expanded + reservedTotal + pendingHeavy
	remainingBytes := estimatedTotal
	if policy.AssumedExpansionBytes > 0 {
		remainingBytes += int64(reservedTotal+pendingHeavy) * policy.AssumedExpansionBytes
	}
	evictions := 0
	for _, candidate := range candidates {
		if pendingHeavy > 0 && ctx != nil && ctx.Err() != nil {
			// Admission-driven reclaim belongs to a waiter that has already given up. Stop the
			// remaining nonblocking evictions and let the caller return its cancellation.
			break
		}
		overCount := policy.MaxExpanded > 0 && remaining > policy.MaxExpanded
		// A configured per-unit cap can require an eviction even when the global count is inside its
		// budget: the global cap may be generous precisely because the heavy unit has its own.
		overUnit := false
		if cap, hasCap := policy.unitCap(candidate.unit); hasCap && cap >= 0 && expandedPerUnit[candidate.unit] > cap {
			overUnit = true
		}
		overBytes := policy.MaxBytes > 0 && remainingBytes > policy.MaxBytes
		if !overUnit && !overCount && !overBytes {
			if policy.MaxExpandedPerUnit != nil {
				// This candidate is inside its own cap, but another unit may still be over. With a single
				// counter the loop could stop here; with several, stopping would leave the over-cap unit
				// untouched whenever it sorts behind an ordinary one.
				continue
			}
			break
		}
		if evictions >= policy.MaxEvictionsPerSweep && policy.MaxEvictionsPerSweep > 0 {
			result.DeferredByBudget++
			continue
		}
		if !candidate.object.Evict() {
			// A hand-off began between the observation and the call. It is in use now, so it is not
			// a candidate; the budget is simply not met by this sweep.
			result.InUse++
			continue
		}
		evictions++
		result.Evicted++
		result.ReleasedBytes += candidate.estimated
		remaining--
		remainingBytes -= candidate.estimated
		if expandedPerUnit[candidate.unit] > 0 {
			expandedPerUnit[candidate.unit]--
		}
		if policy.MaxExpandedPerUnit != nil {
			if result.EvictedByUnit == nil {
				result.EvictedByUnit = make(map[ResidencyUnit]int, 2)
			}
			result.EvictedByUnit[candidate.unit]++
		}
	}
	// The expansion count is NOT corrected here. An earlier version stored "expanded after this
	// sweep" back into it, which silently discarded every publish that happened DURING the sweep -
	// and a library that finished a probe just above the budget then had no further publish to
	// trigger the sweep that would fix it. `pending` is exact as long as every publish and every
	// release reports (LazyOutbound does, on the ready path of Close and on a successful Evict), and
	// its failure mode if one is ever missed is an extra sweep that finds nothing - not a stale count
	// nobody re-checks.
	if result.Evicted > 0 {
		m.deferredReclaim.evictedTotal.Add(uint64(result.Evicted))
		state.access.Lock()
		state.signalBuildWaitersLocked()
		state.access.Unlock()
	}
	return result
}
