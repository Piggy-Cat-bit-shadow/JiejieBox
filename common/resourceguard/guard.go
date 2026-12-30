package resourceguard

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing/service"
)

// Level is the pressure level the guard polices against.
//
// It is a COPY of the level the process already computes, not a second measurement. The owner
// (service/oomkiller on iOS) feeds it from the one timer that already samples the process
// footprint, so the guard cannot disagree with the reclaim path about what state the process is
// in, and there is no second monitor to drift.
type Level uint8

const (
	// LevelNormal admits at the configured limit.
	LevelNormal Level = iota
	// LevelArmed is the first pressure level: the limit tightens, the wait shortens, and the
	// queue shrinks, but admission still succeeds for a burst that fits.
	LevelArmed
	// LevelCritical is the crisis level: only a handful of expensive creations may run, the
	// wait is short, and the queue is nearly closed. Shed hooks run on the transition in.
	LevelCritical
)

func (l Level) String() string {
	switch l {
	case LevelArmed:
		return "armed"
	case LevelCritical:
		return "critical"
	default:
		return "normal"
	}
}

// Config is the admission shape at LevelNormal. The other levels are derived from it by
// planFor, so a change to the base policy moves every level together or fails to compile.
type Config struct {
	// Limit is how many expensive creations may be in flight at once when the process is
	// normal. It is the ONLY number an operator would ever need to tune.
	Limit int
	// Queue is how many callers may wait for a permit instead of being refused.
	Queue int
	// Wait is how long one waiter may wait for a permit.
	Wait time.Duration
	// InteractiveReserve is the number of slots beyond Limit that ClassInteractive may use,
	// so a background burst cannot hold every slot an interactive flow needs.
	InteractiveReserve int
	// DemoteAfter is the minimum time a level is kept after pressure falls, so one quiet
	// sample cannot re-open admission into a burst that is still arriving. The pressure source
	// already has its own hysteresis; this is a second, much shorter dwell that exists purely
	// to debounce the level the ADMISSION path sees.
	DemoteAfter time.Duration
	// StarvationAfter bounds how long a queued caller may be passed over because its class does
	// not fit: after this long it may use the interactive reserve, up to the absolute cap. It is
	// the guarantee that turns the reserve into a priority rather than a permanent lockout for
	// the other class. Zero disables the guarantee, which is only correct for tests that drive
	// the gate by hand.
	StarvationAfter time.Duration
}

// DefaultNetworkExtensionConfig is the admission policy for an iOS Network Extension.
//
// # Where the numbers come from
//
// The measured failure this policy is built against: 200 UDP flows opened in about one second,
// each dialling an AnyTLS destination, produced 201 concurrent TLS handshakes and drove the
// extension from 15 MiB to 49.8 MiB against a 50 MiB budget, with 11.3 MiB of goroutine stacks
// and 15.5 MiB of heap objects.
//
// A limit of 32 concurrent expensive creations is chosen to be far above steady state (a
// healthy process establishes a handful) and far below the burst that failed (201), so the
// transient TLS state of a burst is bounded by roughly one sixth of the failing case.
//
// The queue (256) is sized so the OBSERVED burst is absorbed rather than refused: 200 flows
// behind 32 slots still finish inside the wait budget, while a caller beyond 256 is refused in
// constant time instead of parking. A queued waiter costs one small struct and its own channel;
// it does NOT cost a goroutine, because the caller already owns one. That asymmetry is why the
// queue may be generous while the limit must not be.
//
// These are ADMISSION defaults, not memory guarantees: the gate bounds how much expensive work
// may be STARTED, and the process budget remains owned by the oomkiller policy that already
// exists.
func DefaultNetworkExtensionConfig() Config {
	return Config{
		Limit:              32,
		Queue:              256,
		Wait:               5 * time.Second,
		InteractiveReserve: 4,
		DemoteAfter:        2 * time.Second,
		StarvationAfter:    time.Second,
	}
}

// planFor derives the admission shape for one level.
//
// # Why every derived value is clamped to the level above it
//
// The ratios are deliberately simple and monotonic: half the limit at Armed, a quarter at
// Critical. The FLOORS exist so a degenerate config still has an admittable shape, and they are
// what makes the derivation unsafe unless it is clamped: with Limit=1 the Armed floor of 2 is
// larger than the Normal limit, so arming the guard would admit MORE work than normal. That is
// the policy inverting exactly when it is supposed to tighten, and it is reachable by any
// operator who sets a small limit. Clamping to the previous level makes "higher pressure never
// admits more" a property of the function rather than a property of the defaults.
func (c Config) planFor(level Level) plan {
	normal := plan{limit: max(c.Limit, 1), queue: max(c.Queue, 0), wait: c.Wait}
	if normal.wait <= 0 {
		normal.wait = time.Second
	}
	switch level {
	case LevelCritical:
		armed := c.planFor(LevelArmed)
		return plan{
			limit: min(max(c.Limit/4, 1), armed.limit),
			queue: min(max(c.Queue/8, 2), armed.queue),
			// Fixed rather than derived: at critical the guard admits within one round trip or
			// not at all. Parking a caller for a fraction of the normal budget is the
			// behaviour this level exists to stop - by the time that wait expired the process
			// would have grown by whatever the caller was going to create.
			wait: min(100*time.Millisecond, armed.wait),
		}
	case LevelArmed:
		return plan{
			limit: min(max(c.Limit/2, 2), normal.limit),
			queue: min(max(c.Queue/2, 8), normal.queue),
			wait:  min(max(c.Wait/2, 100*time.Millisecond), normal.wait),
		}
	default:
		return normal
	}
}

// Guard is the process-wide admission policy for expensive, memory-amplifying creations.
//
// # Ownership
//
// The Guard owns no measurement, no timer, and no goroutine. It owns exactly two things: the
// admission gate, and the mapping from the process's pressure level to that gate's shape. The
// pressure itself is read from a function supplied at construction, which on iOS is the
// oomkiller service's own published state.
//
// # Why it is safe to call on a nil Guard
//
// Every method tolerates a nil receiver, and a nil Guard admits everything. A build with no
// guard configured (every platform except an iOS Network Extension, and every unit test that
// does not opt in) therefore keeps exactly its previous behaviour with one nil check per
// expensive dial, and no protocol code needs a platform branch.
type Guard struct {
	config   Config
	gate     *Gate
	pressure func() Level
	// authority, when non-nil, is the published budget snapshot this guard follows. Level reads
	// the snapshot's Level directly (so a reader never sees the stale applied value while the
	// policy owner has already published a new generation) and Advance applies that snapshot's
	// plan to the gate. The legacy pressure-closure path below is untouched when this is nil.
	authority *BudgetAuthority
	// authorityAfterPlanTestHook is a test-only pause point, called with g.access held after the
	// new gate plan is installed and before appliedVersion is published. Nil in production.
	authorityAfterPlanTestHook func()

	access     sync.Mutex
	level      Level
	levelSince time.Time
	applied    atomic.Uint32
	// appliedVersion is the transition this guard has PUBLISHED to the gate. It exists because
	// observing and applying are two steps: a caller can read a level, be descheduled, and publish
	// it after a newer transition has already been applied - reopening a gate that critical pressure
	// had just closed, or closing one that a demote had just opened. `transitions` is the sequence
	// number and this is the high-water mark of what reached the gate.
	appliedVersion atomic.Uint64
	transitions    uint64
	// now is the clock the dwell reads. A field rather than a direct time.Now call so the
	// hysteresis bounds can be proven over simulated time.
	now func() time.Time
	// lowSince is when the observed level became CONTINUOUSLY lower than the current one.
	//
	// It exists because a dwell measured from the last transition is not a debounce: a signal
	// alternating every few milliseconds would still satisfy "50 ms since the level changed"
	// after enough toggles, so the guard would demote on a signal that never actually stayed
	// low - and every re-entry into critical runs the shed hooks again. That is the reclaim
	// loop this system must not have. Resetting the stamp on every observation at or above the
	// current level makes the dwell mean what it says: pressure must STAY lower for the full
	// period.
	lowSince time.Time

	// rateConfig is the fast-fail policy's constants, and rateBuckets is its per-destination state.
	// They are kept in the guard - not in a second limiter - because this is already the process's
	// creation-policy owner; a separate type would be a second place that decides whether new work
	// may start. The aggregate counters live outside the buckets so eviction never rewrites totals.
	rateConfig   rateConfig
	rateBuckets  map[string]*rateBucket
	rateCounters rateCounters
	// rateUntil is the atomic mirror of rate.until. It exists so the common case - no window - is
	// one atomic load instead of a mutex acquisition on every dial: the rate policy must not add
	// measurable cost to the path it is supposed to protect.
	rateUntil atomic.Int64
	// wait is the cancellable wait the rate policy uses. Nil means a timer. A test installs its own
	// so the delay can be observed without sleeping through it.
	wait func(context.Context, time.Duration) error

	shedAccess sync.Mutex
	shedHooks  []func()
	// criticalShedMu guards the authority-mode Critical-edge handshake with the timer's crisis
	// executor. The timer arms a one-edge cover before publishing a Critical snapshot whose crisis
	// will perform the network reset; advanceAuthority consumes it to skip the separate runShed
	// (the reset's trimIdleOwners covers the production CloseIdleConnections hooks). The timer then
	// finishes the cover with whether that reset actually ran; if not, the skipped hooks run after
	// the claim is released. Legacy NewGuard.apply never reads this state and keeps its old path.
	criticalShedMu     sync.Mutex
	crisisShedArmed    bool
	crisisShedFinished bool
	crisisShedCovered  bool
	crisisShedDeferred bool
	// crisisShedCancelled is terminal for this Guard lifecycle. An iOS memory
	// fuse sets it so neither deferred FinishAuthorityCrisisCoverage nor a
	// runShed already handed the edge can start new idle-owner cleanup.
	crisisShedCancelled bool
	// reclaim is the shared serialisation point between runShed and the other reclaim executor
	// (the OOM killer's idle/crisis ladder). See ReclaimClaim and Guard.ReclaimClaim.
	reclaim ReclaimClaim
}

// NewGuard builds a guard around a pressure source.
//
// pressure is called on every admission and must be cheap and non-blocking (an atomic load in
// production). A nil pressure source means "always normal", which is what a test that only
// exercises the gate wants.
func NewGuard(config Config, pressure func() Level) *Guard {
	config = normalizeGuardConfig(config)
	if pressure == nil {
		pressure = func() Level { return LevelNormal }
	}
	created := &Guard{
		config:   config,
		pressure: pressure,
		level:    LevelNormal,

		levelSince: time.Now(),
		now:        time.Now,

		rateConfig:  defaultRateConfig().normalized(),
		rateBuckets: make(map[string]*rateBucket),
	}
	created.gate = NewGate(config.planFor(LevelNormal), config.InteractiveReserve)
	created.gate.aging = config.StarvationAfter
	created.gate.now = time.Now
	return created
}

func normalizeGuardConfig(config Config) Config {
	if config.Limit < 1 {
		config.Limit = 1
	}
	if config.Queue < 0 {
		config.Queue = 0
	}
	if config.Wait <= 0 {
		config.Wait = time.Second
	}
	if config.InteractiveReserve < 0 {
		config.InteractiveReserve = 0
	}
	if config.DemoteAfter <= 0 {
		config.DemoteAfter = time.Second
	}
	return config
}

// NewGuardWithAuthority builds a guard whose level and gate plan follow a published
// BudgetAuthority instead of a private pressure closure and its own DemoteAfter hysteresis.
//
// Level reads the authority's latest snapshot directly: a consumer of the read-only Level (the
// growth budget, build gate, deferred reclaim) therefore sees the same publication the policy
// owner just made, without waiting for an unrelated Acquire. Advance applies that snapshot's
// plan to the gate, counts a transition only when the applied level changes, and runs the shed
// hooks on a non-Critical -> Critical transition exactly as the legacy guard does. Because the
// snapshot's own producer (the oomkiller state machine) already owns the hysteresis, no second
// dwell is applied here.
//
// The guard starts at the authority's current snapshot: its initial gate plan is the plan for
// that Level and the initial Version is recorded as applied, so the first real level change is
// an ordinary transition. A nil authority falls back to NewGuard(config, nil) and keeps the
// legacy always-normal behaviour. The old NewGuard path is byte-for-byte the legacy behaviour.
func NewGuardWithAuthority(config Config, authority *BudgetAuthority) *Guard {
	if authority == nil {
		return NewGuard(config, nil)
	}
	config = normalizeGuardConfig(config)
	snapshot := authority.Snapshot()
	created := &Guard{
		config:    config,
		authority: authority,
		// Kept non-nil for defensive compatibility with an unexported helper; no authority-mode
		// decision reads it.
		pressure: func() Level { return authority.Snapshot().Level },
		level:    snapshot.Level,

		levelSince: time.Now(),
		now:        time.Now,

		rateConfig:  defaultRateConfig().normalized(),
		rateBuckets: make(map[string]*rateBucket),
	}
	created.gate = NewGate(config.planFor(snapshot.Level), config.InteractiveReserve)
	created.gate.aging = config.StarvationAfter
	created.gate.now = time.Now
	created.applied.Store(uint32(snapshot.Level))
	created.appliedVersion.Store(uint64(snapshot.Version))
	return created
}

// useClock replaces the clock the hysteresis and the aging guarantee read.
//
// It exists so the dwell and starvation bounds can be PROVEN over a simulated minute instead of
// slept through, which is the only way a test can assert "at most one shed per dwell" for a
// realistic 2 s dwell without a two-minute CI step. Only time-of-day reads go through it; the
// per-waiter wait budget keeps a real timer, because that one bounds a caller's patience rather
// than the policy's memory.
func (g *Guard) useClock(now func() time.Time) {
	if now == nil {
		return
	}
	g.access.Lock()
	g.now = now
	g.levelSince = now()
	g.lowSince = time.Time{}
	g.access.Unlock()
	g.gate.now = now
}

// RegisterShed adds a callback that runs when the guard enters LevelCritical.
//
// Hooks are for CHEAP, non-blocking reclamation of resources that are not carrying traffic -
// closing idle sessions, releasing pooled buffers. They must not close a connection that is
// serving a flow: the guard exists so that a working connection survives pressure, and a hook
// that kills one is the failure the layering is meant to prevent.
func (g *Guard) RegisterShed(hook func()) {
	if g == nil || hook == nil {
		return
	}
	g.shedAccess.Lock()
	g.shedHooks = append(g.shedHooks, hook)
	g.shedAccess.Unlock()
}

// Level reports the level the guard has PUBLISHED: the level its gate currently admits under.
//
// READING HAS NO SIDE EFFECT. It neither observes the pressure source nor applies a plan nor runs a
// shed hook; a caller can loop on it without changing anything. That is exactly why it is separate
// from Advance: the pressure source's CONSUMERS - the build reservation (box_buildgate.go) and the
// deferred reclaim policy (adapter/outbound/reclaim.go) - read the policy owner's decision. They
// must not be the ones that advance it, and a build admission must not be able to run
// CloseIdle/CloseAll against outbound pools as a side effect of asking how much pressure the process
// is under.
//
// A caller that wants the state machine to look at the CURRENT pressure asks Advance, or is on the
// admission path (Acquire), which advances as part of deciding.
func (g *Guard) Level() Level {
	if g == nil {
		return LevelNormal
	}
	if g.authority != nil {
		return g.authority.Snapshot().Level
	}
	return Level(g.applied.Load())
}

// Advance makes the state machine observe the pressure source and publishes the resulting plan,
// running the shed hooks when the transition reaches LevelCritical.
//
// It is the explicit half of the split: the policy ADVANCES here (or on an admission), and everyone
// else READS with Level/Stats. An owner that wants the published level refreshed without admitting
// anything calls this; the admission path calls it once per expensive creation.
func (g *Guard) Advance() Level {
	if g == nil {
		return LevelNormal
	}
	if g.authority != nil {
		return g.advanceAuthority()
	}
	level, version := g.observe()
	g.apply(level, version)
	return level
}

// advanceAuthority applies the authority's current snapshot plan. The in-flight ordering is the
// same high-water rule the legacy apply/observe split uses, with BudgetVersion as the sequence:
// a caller that read an older snapshot cannot overwrite a newer plan. The level change count
// (Transitions) increments only on an actual level change, and the shed hooks run only on entry
// into Critical, not on every poll that republishes the same Critical level with a new Version.
//
// The gate plan is written BEFORE appliedVersion is published, all under g.access. A concurrent
// AdvanceFor that observes the old appliedVersion therefore blocks on g.access instead of taking
// the fast path and acquiring against the old plan; when it sees the new appliedVersion the plan
// has already been installed. AcquireFor also revalidates Version and Generation after the gate
// returns a permit (see acquireForWithAuthority), covering a publication that lands while the
// caller was queued. The authority producer owns the demotion decision, so a valid snapshot's
// lower level is applied without the legacy DemoteAfter dwell; a stale snapshot cannot reopen
// early because Version is an applied high-water mark.
//
// runShed still uses the existing shared ReclaimClaim/Guard hooks (only on non-Critical ->
// Critical). For a Critical edge whose timer crisis has armed one-edge coverage through
// BeginAuthorityCrisisCoverage, runShed is skipped: that crisis's network reset covers the same
// idle-owner hooks, and FinishAuthorityCrisisCoverage runs the skipped hooks if the reset is
// revoked. Legacy NewGuard.apply is unchanged.
func (g *Guard) advanceAuthority() Level {
	snapshot := g.authority.Snapshot()
	level := snapshot.Level
	version := uint64(snapshot.Version)
	if g.appliedVersion.Load() >= version {
		return level
	}
	g.access.Lock()
	if g.appliedVersion.Load() >= version {
		g.access.Unlock()
		return level
	}
	previous := g.level
	if level != previous {
		// Install the plan first: while appliedVersion is still the old value a concurrent
		// Advance blocks on g.access and cannot return to call gate.Acquire with the old plan.
		g.gate.setPlan(g.config.planFor(level))
		if g.authorityAfterPlanTestHook != nil {
			g.authorityAfterPlanTestHook()
		}
		g.level = level
		g.levelSince = g.clockNow()
		g.lowSince = time.Time{}
		g.transitions++
	}
	// Publishing the new applied version is the single commit point for this snapshot: from here
	// on every fast-path reader observes both the new Version and the new gate plan.
	g.appliedVersion.Store(version)
	g.applied.Store(uint32(level))
	g.access.Unlock()
	if level == LevelCritical && previous != LevelCritical {
		if !g.takeAuthorityCrisisShedCover() {
			g.runShed()
		}
	}
	return level
}

// Acquire asks for permission to start one expensive creation.
//
// On a nil Guard it returns (nil, nil) and the caller proceeds unguarded, which is the
// no-guard-configured behaviour. On a configured Guard it either returns a permit - which the
// caller must Release - or one of ErrQueueFull, ErrWaitTimeout, or the context error.
func (g *Guard) Acquire(ctx context.Context, class Class) (*Permit, error) {
	return g.AcquireFor(ctx, class, "")
}

// AcquireFor is Acquire with the destination the creation is aimed at.
//
// The key is the proxy server address for network creations and empty for process-internal work
// such as the build gate. Only failures reported with the same key arm this acquisition's window,
// so a storm against one node does not slow a creation aimed at another. Empty keeps the original
// process-global behaviour for callers that do not name a destination.
func (g *Guard) AcquireFor(ctx context.Context, class Class, key string) (*Permit, error) {
	if g == nil {
		return nil, nil
	}
	if g.authority != nil {
		return g.acquireForWithAuthority(ctx, class, key)
	}
	// The admission path ADVANCES the policy: a new expensive creation is the moment at which the
	// current pressure must be reflected in the gate's shape, and a shed hook may run for a
	// transition that lands here. Readers never do this (see Level).
	g.Advance()
	// The fast-fail policy is deliberately applied AFTER the level is published and BEFORE the
	// gate is consulted. It is not a capacity decision: a window says the far side has been failing
	// instantaneously, so starting more work now is waste. The interactive class is exempt, because
	// a person waiting on this flow must not inherit a background node's failure storm.
	if class != ClassInteractive {
		if err := g.rateGate(ctx, key); err != nil {
			return nil, err
		}
	}
	return g.gate.Acquire(ctx, class)
}

// acquireForWithAuthority is the authority-backed admission loop. It closes two windows the
// legacy path does not have to think about:
//
//  1. A permit granted by Gate may have waited through a new BudgetVersion or a new generation.
//     The caller must not take an old-generation authorization. After Gate hands out a slot we
//     re-read the authority snapshot; if Version or Generation moved (or admission stopped) the
//     permit is released immediately and the caller retries from the new snapshot, or returns
//     ErrBudgetGeneration if the generation is no longer active. A returned permit is therefore
//     pinned to the same Version+Generation that the applied gate plan belongs to.
//  2. A publication can land between Advance and Gate.Acquire. The post-grant check sees the
//     version change and retries; the gate plan is synchronised before appliedVersion is
//     published, so no caller can use the new version with the old plan.
//
// Waiting/fairness/cancellation still belong to the existing Gate; this loop does not queue.
func (g *Guard) acquireForWithAuthority(ctx context.Context, class Class, key string) (*Permit, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		g.advanceAuthority()
		snapshot := g.authority.Snapshot()
		if !snapshot.GenerationActive {
			return nil, ErrBudgetGeneration
		}
		if uint64(snapshot.Version) != g.appliedVersion.Load() {
			// A newer publication arrived after advanceAuthority read its snapshot; apply it.
			continue
		}
		// The fast-fail policy is applied after the policy is published and before the gate is
		// consulted, exactly as the legacy path documents. It is not a capacity decision.
		if class != ClassInteractive {
			if err := g.rateGate(ctx, key); err != nil {
				return nil, err
			}
		}
		permit, err := g.gate.Acquire(ctx, class)
		if err != nil {
			return nil, err
		}
		after := g.authority.Snapshot()
		if !after.GenerationActive || after.Generation != snapshot.Generation {
			permit.Release()
			return nil, ErrBudgetGeneration
		}
		if after.Version == snapshot.Version {
			return permit, nil
		}
		// The grant belongs to a superseded policy (same generation, newer authorization
		// Version): never hand it to the caller, but retry under the new plan.
		permit.Release()
	}
}

// observe advances the level state machine and reports it.
//
// The rule: a rise is immediate, a fall waits DemoteAfter. A rise is immediate because the cost
// of trusting a stale low level is an admission decision made under pressure; a fall is delayed
// because one quiet sample in the middle of a burst must not re-open the gate that the burst is
// still filling.
//
// The second return value is the transition sequence number this observation belongs to. `apply`
// needs it: observing and publishing are two steps, and a caller that is descheduled between them
// must not overwrite a newer transition's plan.
func (g *Guard) observe() (Level, uint64) {
	observed := g.pressure()
	if observed > LevelCritical {
		observed = LevelCritical
	}
	now := g.clockNow()

	g.access.Lock()
	switch {
	case observed > g.level:
		g.level = observed
		g.levelSince = now
		g.lowSince = time.Time{}
		g.transitions++
	case observed < g.level:
		if g.lowSince.IsZero() {
			g.lowSince = now
		}
		if now.Sub(g.lowSince) >= g.config.DemoteAfter {
			g.level = observed
			g.levelSince = now
			g.lowSince = time.Time{}
			g.transitions++
		}
	default:
		// At the current level: the pressure has not been lower, so any accumulated
		// low-pressure time is void.
		g.lowSince = time.Time{}
	}
	current := g.level
	version := g.transitions
	g.access.Unlock()
	return current, version
}

// apply pushes the level's plan into the gate and runs shed hooks once per transition.
//
// The plan is only written when this observation is the newest one published, because Acquire is on
// the dial path of every expensive connection and re-taking the gate's lock to store an unchanged
// plan would be paid for on every dial to save nothing.
func (g *Guard) apply(level Level, version uint64) {
	// Fast path: a caller at an unchanged level carries the version that is already published, and
	// this check must not take the policy lock. It is an atomic load instead, which is what keeps
	// the hot path to one mutex acquisition (observe) plus the gate's own.
	if g.appliedVersion.Load() >= version {
		return
	}
	g.access.Lock()
	if g.appliedVersion.Load() >= version || g.transitions != version {
		// Either this transition was already published, or the state machine moved on after this
		// caller observed it - in which case THAT transition's observer publishes it, and a stale
		// plan must not be written over the newer one.
		g.access.Unlock()
		return
	}
	g.appliedVersion.Store(version)
	g.applied.Store(uint32(level))
	// The plan is written while the same lock is held, so no reader can see the version advanced
	// with the previous level's plan still in place.
	g.gate.setPlan(g.config.planFor(level))
	g.access.Unlock()
	if level == LevelCritical {
		g.runShed()
	}
}

// runShed executes the hooks synchronously.
//
// Synchronous on purpose: the hooks are the same reclaim actions the oomkiller already runs
// from its own poll, which is already a sequential executor, and running them inline keeps the
// "one reclaim authority" property - a second goroutine per transition would be a second
// executor racing the first.
//
// The pass takes the shared ReclaimClaim first. The OOM killer's idle/crisis ladder is the other
// executor of the same pools and this is the one point at which the two can be told apart:
// a ladder pass already in flight makes these hooks redundant for the same pressure event, so the
// hooks are skipped rather than run on top of it (g3-dm/M11).
func (g *Guard) runShed() {
	release, claimed := g.reclaim.TryClaim()
	if !claimed {
		// Another executor is reclaiming for this event. Running the hooks too would close pools it
		// is already closing and would double-report the benefit of one reclaim.
		return
	}
	defer release()
	g.shedAccess.Lock()
	hooks := make([]func(), len(g.shedHooks))
	copy(hooks, g.shedHooks)
	g.shedAccess.Unlock()
	for _, hook := range hooks {
		if g.crisisShedRunCancelled() {
			return
		}
		hook()
	}
}

func (g *Guard) crisisShedRunCancelled() bool {
	g.criticalShedMu.Lock()
	defer g.criticalShedMu.Unlock()
	return g.crisisShedCancelled
}

// BeginAuthorityCrisisCoverage arms the one-edge handshake for an authority-mode Critical edge
// whose timer crisis is about to be published. The Service calls this while it holds timer.access,
// before the Critical snapshot becomes visible, for a successfully submitted crisis. The
// executor's NetworkManager.ReleaseMemory (trimIdleOwners) calls the same CloseIdleConnections
// hooks the production RegisterShed wiring installs, so that crisis owns the edge's idle-owner
// reclaim and advanceAuthority must skip its separate runShed. Finish(false) also handles the
// report-only/revoked paths: they do not own the network-reset layer, so the deferred hooks run
// after the executor releases the shared claim.
//
// This state is authority-mode only. Legacy NewGuard.apply never consumes it.
func (g *Guard) BeginAuthorityCrisisCoverage() {
	if g == nil || g.authority == nil {
		return
	}
	g.criticalShedMu.Lock()
	g.crisisShedArmed = true
	g.crisisShedFinished = false
	g.crisisShedCovered = false
	g.crisisShedDeferred = false
	g.criticalShedMu.Unlock()
}

// CancelAuthorityCrisisCoverage is the terminal iOS physical-memory fuse
// withdrawal. It suppresses not-yet-started idle-owner hooks on immediate,
// deferred and delayed-Advance paths while still completing the one-edge
// coverage state. Shared ReclaimClaim handling stays normal: the timer's
// executor defer releases it before coverage completion, and runShed returns
// without taking/starting hooks when cancelled. Already-running hooks are
// in-flight work and are allowed to finish. Cancellation is terminal for this
// Guard lifecycle; a successor uses a fresh Guard.
func (g *Guard) CancelAuthorityCrisisCoverage() {
	if g == nil || g.authority == nil {
		return
	}
	g.criticalShedMu.Lock()
	g.crisisShedCancelled = true
	if g.crisisShedArmed {
		// Delayed Advance will consume a finished, suppressed outcome.
		g.crisisShedFinished = true
		g.crisisShedCovered = false
		g.crisisShedDeferred = false
	} else {
		g.crisisShedDeferred = false
		g.crisisShedFinished = false
		g.crisisShedCovered = false
	}
	g.criticalShedMu.Unlock()
}

// takeAuthorityCrisisShedCover is called by advanceAuthority on a non-Critical -> Critical
// transition, after g.access is released. It consumes the armed cover once:
//   - no cover: the caller runs runShed as before;
//   - cover without an outcome yet: hooks are deferred (true) until FinishAuthorityCrisisCoverage;
//   - finished, covered: hooks are skipped permanently (true);
//   - finished, not covered: hooks are owed now (false), e.g. a revoked crisis.
func (g *Guard) takeAuthorityCrisisShedCover() bool {
	g.criticalShedMu.Lock()
	defer g.criticalShedMu.Unlock()
	if !g.crisisShedArmed {
		return false
	}
	g.crisisShedArmed = false
	if g.crisisShedCancelled {
		g.crisisShedDeferred = false
		g.crisisShedFinished = false
		g.crisisShedCovered = false
		return true
	}
	if !g.crisisShedFinished {
		g.crisisShedDeferred = true
		return true
	}
	covered := g.crisisShedCovered
	g.crisisShedFinished = false
	g.crisisShedCovered = false
	return covered
}

// FinishAuthorityCrisisCoverage reports whether the crisis that owns the armed Critical edge
// actually reached its network reset (covered=true). It is called by the reclaim executor only
// after it has released the shared ReclaimClaim, so a deferred runShed can acquire that claim.
// If the guard has not yet applied the Critical transition, the outcome is stored for its later
// transition. If it already skipped its hooks, a non-covered outcome runs them now; a covered
// outcome leaves them skipped exactly once. Report-only and revoked crises report covered=false
// so the deferred hooks run once after the shared claim is released.
func (g *Guard) FinishAuthorityCrisisCoverage(covered bool) {
	if g == nil || g.authority == nil {
		return
	}
	runHooks := false
	g.criticalShedMu.Lock()
	switch {
	case g.crisisShedArmed && !g.crisisShedFinished:
		g.crisisShedFinished = true
		g.crisisShedCovered = covered
	case g.crisisShedDeferred:
		g.crisisShedDeferred = false
		g.crisisShedFinished = false
		g.crisisShedCovered = false
		runHooks = !covered
	default:
		g.criticalShedMu.Unlock()
		return
	}
	g.criticalShedMu.Unlock()
	if runHooks {
		g.runShed()
	}
}

// ReclaimClaim returns the claim both reclaim executors share.
//
// The guard's shed hooks take it in runShed; an external executor (the OOM killer's idle/crisis
// ladder) must take the SAME object before its pass and call the returned release when the pass
// ends. That is what makes "only one reclaim runs for one pressure event" structural instead of a
// convention between two goroutines.
//
// It returns nil for a nil Guard, and TryClaim is nil-safe, so a caller without a guard keeps its
// previous behaviour.
func (g *Guard) ReclaimClaim() *ReclaimClaim {
	if g == nil {
		return nil
	}
	return &g.reclaim
}

// GuardStats is the observability surface: the level, how often it moved, and the gate's
// counters. It is what turns "the governor is installed" into "the governor refused 168
// creations and the peak in-flight was 32".
type GuardStats struct {
	Level       Level
	Transitions uint64
	Gate        Stats
	// Rate is the fast-fail policy's view: separate from the gate's capacity counters, so a report
	// can tell "the limit refused it" from "starting it would have been wasted".
	Rate RateStats
	// BudgetVersion is the Version of the BudgetAuthority snapshot Level was read from when the
	// guard was built with NewGuardWithAuthority. It is zero for a legacy pressure-source guard.
	BudgetVersion BudgetVersion
	// BudgetSampleSeq is the authority's observation counter for that same snapshot. It advances
	// even when the authorization Version does not (validity-only changes, unchanged policy).
	BudgetSampleSeq uint64
	// BudgetValid reports whether that snapshot was a valid measurement. It is false for a
	// legacy guard and for an authority that has not published a valid observation yet.
	BudgetValid bool
	// BudgetGeneration and BudgetGenerationActive expose the snapshot's instance generation and
	// whether admission is open for it. They are zero/false for a legacy guard.
	BudgetGeneration       uint64
	BudgetGenerationActive bool
}

// Stats reports a consistent snapshot: the level, how often it moved, and the gate's counters.
//
// # Why reading does not apply the level
//
// This used to observe and apply before reading, so a caller could be told "critical, limit 32"
// whenever no admission had happened since the pressure changed. The cure was worse than the
// problem: a REPORT could complete a transition and run the shed hooks - CloseIdle/CloseAll against
// outbound pools - because someone asked for numbers. Stats is a reader now, like Level, and the
// consistency the old comment was defending comes from where it always really came from: `applied`
// and the gate's plan are published under ONE lock, so a snapshot read under that same lock always
// describes one transition. The freshness is the policy owner's job (Advance, or the admission
// path), not the report's.
func (g *Guard) Stats() GuardStats {
	if g == nil {
		return GuardStats{}
	}
	if g.authority != nil {
		// The authority is the source of the Level/Budget fields. Take one snapshot, then read the
		// applied transition count and gate stats under the guard lock. Gate is the plan applied by
		// the most recent Advance; it can lag one publication until Advance runs (the service's
		// poll hook calls Publish then Advance).
		snapshot := g.authority.Snapshot()
		g.access.Lock()
		transitions := g.transitions
		gateStats := g.gate.Stats()
		g.access.Unlock()
		return GuardStats{
			Level:                  snapshot.Level,
			Transitions:            transitions,
			Gate:                   gateStats,
			Rate:                   g.rateStats(g.clockNow()),
			BudgetVersion:          snapshot.Version,
			BudgetSampleSeq:        snapshot.SampleSeq,
			BudgetValid:            snapshot.Valid,
			BudgetGeneration:       snapshot.Generation,
			BudgetGenerationActive: snapshot.GenerationActive,
		}
	}
	// The snapshot is read under the policy lock, and the level is the one the gate is actually
	// publishing.
	//
	// apply publishes `applied` and the gate's plan under ONE lock, so reading both under that same
	// lock makes the pair describe one transition by construction. The counters may lag an
	// observation that has not been applied yet: a report may be one transition behind, but it can
	// never mix two.
	g.access.Lock()
	level := Level(g.applied.Load())
	transitions := g.transitions
	gateStats := g.gate.Stats()
	g.access.Unlock()
	return GuardStats{Level: level, Transitions: transitions, Gate: gateStats, Rate: g.rateStats(g.clockNow())}
}

// BudgetSnapshot returns the authority snapshot this guard follows, when it was built with
// NewGuardWithAuthority. The second result is false for a legacy guard (and for a nil guard).
// The snapshot is a copy; mutating its maps cannot affect the authority.
func (g *Guard) BudgetSnapshot() (BudgetSnapshot, bool) {
	if g == nil || g.authority == nil {
		return BudgetSnapshot{}, false
	}
	return g.authority.Snapshot(), true
}

// BudgetAuthority returns the authority this guard follows, or nil for a legacy guard (or a nil
// guard). It is the wiring hook for consumers such as the relay copy-growth budget, which must
// reserve tickets against the SAME authority the guard's Level comes from.
func (g *Guard) BudgetAuthority() *BudgetAuthority {
	if g == nil {
		return nil
	}
	return g.authority
}

// FromContext returns the guard registered for this process, or nil.
//
// The registration is done by the component that owns the pressure policy (service/oomkiller
// on an iOS Network Extension), which is also the component that can decide whether a guard
// should exist at all. Consumers therefore never decide "am I on iOS" themselves.
func FromContext(ctx context.Context) *Guard {
	return service.FromContext[*Guard](ctx)
}

// NewContext registers a guard in a context, for the owner and for tests that build a box by
// hand.
func NewContext(ctx context.Context, guard *Guard) context.Context {
	return service.ContextWith(ctx, guard)
}

// BackgroundAllowed reports whether low-priority background work may start right now.
//
// # Why only Critical
//
// Armed is a capacity reduction - the process is preparing to reclaim, but a probe or a speculative
// cache refresh is still cheap next to a user flow, and keeping them alive is what lets failover and
// freshness work during the preparation. Critical is the state where the process is already being
// asked to shed, and background work that only improves freshness must not compete with the flows
// that are being kept. The mapping is deliberately one-sided: an unknown level is not Critical, so a
// wiring mistake cannot silently stop recovery work.
//
// A process without a guard (desktop, Android, any build without a Network Extension budget) always
// allows background work, which is the historical behaviour.
func BackgroundAllowed(ctx context.Context) bool {
	guard := FromContext(ctx)
	if guard == nil {
		return true
	}
	if guard.authority != nil && !guard.authority.Snapshot().GenerationActive {
		// A stopped generation is not allowed to start new speculative work (and Level's last-safe
		// value is kept only as history, not as an admission grant).
		return false
	}
	// This is a DECISION about whether work may start, not a status read, so it ADVANCES the policy
	// first - the same rule AcquireFor follows. Level() is deliberately read-only after the M09
	// split, and a process that is quiet (no admissions) would otherwise keep its applied level at
	// whatever the last admission saw: the "critical pressure stops periodic work" rule would then
	// hold only while traffic was already flowing, which is exactly when it matters least.
	//
	// The alternative - advancing on a timer - would put the pressure source in a goroutine that
	// has to exist in every build, for a decision that is already made on a tick.
	return guard.Advance() != LevelCritical
}

// clockNow reads the guard's clock, defaulting to the wall clock when the field is unset.
//
// It exists so the dwell and the aging rule can be driven by a simulated clock in tests without
// every production read paying for an interface or a nil check that the compiler cannot fold.
func (g *Guard) clockNow() time.Time {
	if g.now == nil {
		return time.Now()
	}
	return g.now()
}
