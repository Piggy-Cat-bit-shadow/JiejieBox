package box

import (
	"context"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/service"
)

// defaultIdleMaintenanceInterval is the cadence of the generic idle-maintenance wakeup. It is a
// low-frequency poll for EVIDENCE, not a sweep cadence: a tick that finds no new movement does not
// walk an owner. One minute costs one timer wakeup and two counter reads on an otherwise idle Box.
const defaultIdleMaintenanceInterval = time.Minute

// Low-yield policy. A walk that provably released nothing must not be re-armed by every new
// inbound flow, so evidence that arrives while a cooldown is active is consumed and ignored.
// The cooldown starts at 10x the evidence interval and doubles per consecutive no-yield attempt,
// capped at 60x. With the production interval that is 10, 20, 40 and then 60 minutes. A provable
// release (an expired cache entry was removed, or the deferred owner reports a real object
// eviction) clears the streak and the cooldown immediately.
const (
	idleMaintenanceLowYieldBaseFactor = 10
	idleMaintenanceLowYieldMaxFactor  = 60
)

// idleMaintenanceEligible decides who owns the generic automatic idle pass.
//
// iOS and Android already have an automatic memory owner (the NetworkExtension OOM killer /
// MemoryDirector with its 23/30/40 footprint ladder, and the Android client's oom-killer service
// plus its platform trim callback). Giving those platforms a second Box-owned timer would be a
// second scheduling flow and could change their existing thresholds and event semantics, so the
// generic trigger is NOT installed there.
//
// On a desktop/server Box the OOM killer service is optional. When a context does carry one (for
// example a user configured a memory_limit), that service's timer is the existing automatic owner
// and the generic trigger stands down instead of walking the same pools behind it. A plain
// desktop/server Box - the case with no automatic memory owner at all - is the one this trigger is
// for.
func idleMaintenanceEligible(isIos, isAndroid, hasExistingAutomaticOwner bool) bool {
	return !isIos && !isAndroid && !hasExistingAutomaticOwner
}

// IdleMaintenanceStats is the read-only evidence of the generic idle-maintenance trigger.
//
// Every field is a COUNT OF SOMETHING THE BOX ACTUALLY OBSERVED, and none of them is a memory
// measurement:
//
//   - Attempts counts walks that were entered because the evidence advanced. A walk reaching an
//     owner is not proof that the owner released anything: the owner decides that under its own
//     lock and through its existing lease rules.
//   - CompletedAttempts counts walks whose TrimCaches and TrimIdlePools calls have both returned
//     and whose attempt state (trim count, yield, cooldown) has been recorded. It is the
//     synchronization point for callers/tests that must not touch an owner while the walk is still
//     deciding what is idle. It does not wait for the asynchronous deferred-reclaim sweep that
//     TrimIdlePools may request after its completed-walk boundary.
//   - SkippedNoEvidence counts ticks that only read the two cheap evidence counters and found them
//     unchanged. Those ticks did not walk an owner and did not call a trim.
//   - CacheEntriesTrimmed sums the number of entries TrimExpiredCaches reported. It is an entry
//     count from the DNS/process caches, not bytes, not pages, not footprint. The pool layer's
//     yield is not counted here because its contract returns no count (owner reach is not a
//     release count); the only pool yield this trigger counts is the deferred owner's own
//     cumulative real eviction count (DeferredEvictionsSeen, an object count).
//   - LowYieldStreak counts consecutive attempts with no provable release. While it is positive,
//     new flow evidence inside the cooldown is consumed without walking. SuppressedTicks counts
//     how many such ticks happened; DeferredEvictionsSeen is the deferred owner's cumulative
//     number of expansions whose Evict returned true, as last observed by the trigger.
type IdleMaintenanceStats struct {
	Installed               bool
	Attempts                uint64
	CompletedAttempts       uint64
	SkippedNoEvidence       uint64
	SuppressedTicks         uint64
	LowYieldStreak          uint64
	DeferredEvictionsSeen   uint64
	CacheEntriesTrimmed     uint64
	LastCacheEntriesTrimmed int
	LastFlowSequence        uint64
	LastConnectionCount     int
	// LastSeenConnectionCount is the flow count observed by the most recent evidence tick. It is
	// exposed so a diagnostic can tell "the count has not fallen yet" from "the timer never ran".
	LastSeenConnectionCount int
}

// idleMaintenance is the per-Box, evidence-driven trigger for the lightweight automatic idle pass.
//
// # What is the evidence
//
// It reads the ConnectionManager's two existing, cheap counters: ConnectionActivitySequence (new
// inbound flows) and Count (tracked outbound connections). There are two local events:
//
//   - the sequence advanced since the last walk: new demand arrived (a new flow was accepted);
//   - the tracked count FELL since the previous tick: a connection ended, so a holder may have
//     become idle even while a sibling flow is still running.
//
// A tracked count that merely rises is not evidence of idle state and does not by itself schedule
// a walk (it can be a DNS/dial socket, not an inbound flow). No global snapshot, pressure reading,
// zero-connection precondition or screen state is consulted: the walk is allowed while the Box is
// busy, is not under pressure, and no platform notification exists. A new inbound flow does not
// wait for the flow to end or for zero connections: its owner keeps everything that is still in
// use, and the walk is only allowed to touch idle holders.
//
// A walk consumes the evidence it acted on BEFORE it runs. A sweep that released nothing therefore
// cannot re-arm on the same evidence, and it also must not be re-armed by EVERY new inbound flow.
// After a no-yield attempt the trigger enters an exponentially growing cooldown (see the factor
// constants above); evidence that arrives during it is consumed and ignored, not kept pending.
// Only fresh evidence after the cooldown may try again, and each further no-yield attempt doubles
// the wait up to the cap. A provable release (a trimmed cache entry or a real deferred expansion
// eviction reported by the owner) clears the cooldown immediately, so the next genuine business
// movement can reach the newly idle owners without waiting out a suppression intended for a
// fruitless loop. A Box whose owners released nothing in an attempt still gets re-checked when
// new evidence arrives after the capped cooldown: conservative, never permanently frozen.
//
// The baseline is the state at the end of Start, so a Box with no business at all does not scan
// "just in case".
//
// # What it does
//
// Exactly the reusable history-free idle layers, in their existing order: TrimCaches (expired
// cache entries only; no capacity shrink and no budget restore) and TrimIdlePools (the single
// owner enumeration with BeginIdleWalk/EndIdleWalk plus the completed-walk deferred boundary).
// It never calls TrimMemory, ReleaseMemory, ResetNetwork or any dialer: TrimIdlePools cannot dial
// and the callers below only reuse that contract. No GC is requested.
type idleMaintenance struct {
	box      *Box
	ctx      context.Context
	interval time.Duration

	access       sync.Mutex
	closed       bool
	timer        *time.Timer
	running      sync.WaitGroup
	consumedSeq  uint64
	lastSeenConn int

	attempts            uint64
	completedAttempts   uint64
	skippedNoEvidence   uint64
	cacheEntriesTrimmed uint64
	lastTrimmed         int
	lastSeq             uint64
	lastConn            int
	// lowYieldStreak and cooldownUntil implement the suppression described above.
	lowYieldStreak        uint64
	cooldownUntil         time.Time
	lastObservedEvictions uint64
	suppressedTicks       uint64
}

// startIdleMaintenance installs the generic trigger at the end of Box.start, after every component
// has reached Started and the network environment is established. It must be called only there:
// an earlier installation could observe the construction traffic (or the initial environment
// observation) as business evidence.
func (s *Box) startIdleMaintenance() {
	if s == nil || s.network == nil || s.connection == nil {
		return
	}
	if s.idleMaintenance.Load() != nil {
		return
	}
	hasExistingOwner := service.FromContext[*oomkiller.Service](s.ctx) != nil
	if !idleMaintenanceEligible(C.IsIos, C.IsAndroid, hasExistingOwner) {
		return
	}
	// The two capabilities are optional by contract. A manager that cannot answer either one is
	// not a candidate for this pass: there is nothing to ask, and the standing-down is recorded by
	// leaving Installed false rather than by walking an owner that will ignore the request.
	if _, ok := any(s.network).(adapter.CacheMemoryReleaser); !ok {
		return
	}
	if _, ok := any(s.network).(adapter.IdlePoolReleaser); !ok {
		return
	}
	initialSequence := s.connection.ConnectionActivitySequence()
	initialConnections := s.connection.Count()
	var initialEvictions uint64
	if s.outbound != nil {
		initialEvictions = s.outbound.DeferredEvictions()
	}
	m := &idleMaintenance{
		box:                   s,
		ctx:                   s.ctx,
		interval:              s.idleMaintenanceInterval,
		consumedSeq:           initialSequence,
		lastSeenConn:          initialConnections,
		lastObservedEvictions: initialEvictions,
	}
	if m.interval <= 0 {
		m.interval = defaultIdleMaintenanceInterval
	}
	// The interval setter is a package-internal test seam; production always leaves it zero.
	s.idleMaintenance.Store(m)
	// Registering AFTER every component means this cleanup runs FIRST in the reverse-order scope
	// drain: the timer is stopped and an in-flight walk is joined before any pool it reaches is
	// torn down.
	s.scope.AddNamed("stop idle-maintenance", func() error {
		m.stop()
		return nil
	})
	m.arm()
}

func (m *idleMaintenance) arm() {
	m.access.Lock()
	defer m.access.Unlock()
	if m.closed || m.timer != nil {
		return
	}
	m.timer = time.AfterFunc(m.interval, m.onTimer)
}

func (m *idleMaintenance) onTimer() {
	m.access.Lock()
	if m.closed {
		m.access.Unlock()
		return
	}
	m.timer = nil
	// Added under the same lock stop() uses to set closed and then Wait. A callback that loses this
	// race sees closed and never touches a manager; a callback that wins is waited for.
	m.running.Add(1)
	m.access.Unlock()
	defer m.running.Done()

	m.run()

	m.access.Lock()
	if !m.closed && m.timer == nil {
		m.timer = time.AfterFunc(m.interval, m.onTimer)
	}
	m.access.Unlock()
}

func (m *idleMaintenance) run() {
	seq := m.box.connection.ConnectionActivitySequence()
	conn := m.box.connection.Count()
	var evicted uint64
	if m.box.outbound != nil {
		evicted = m.box.outbound.DeferredEvictions()
	}

	m.access.Lock()
	// The deferred owner reports actual evictions as its asynchronous sweep completes. Seeing the
	// cumulative count grow is a provable release, so it clears suppression regardless of which
	// trigger requested that sweep.
	if evicted > m.lastObservedEvictions {
		m.lastObservedEvictions = evicted
		m.lowYieldStreak = 0
		m.cooldownUntil = time.Time{}
	}
	previousConn := m.lastSeenConn
	evidence := seq > m.consumedSeq || conn < previousConn
	m.lastSeenConn = conn
	if !evidence {
		m.skippedNoEvidence++
		m.access.Unlock()
		return
	}
	if time.Now().Before(m.cooldownUntil) {
		// A no-yield walk is cooling down. Consume this evidence, exactly as a walk would, so it
		// cannot become a pending trigger that fires when the cooldown expires. New flows inside
		// the window therefore do not re-arm the suppressed scan; a flow after the window does.
		m.consumedSeq = seq
		m.suppressedTicks++
		m.access.Unlock()
		return
	}
	// Consume before acting. Any movement during the walk is next round's evidence; it cannot be
	// lost, and this round's evidence cannot be used twice.
	m.consumedSeq = seq
	m.lastSeq = seq
	m.lastConn = conn
	m.attempts++
	m.access.Unlock()

	trimmed := m.box.network.TrimCaches(m.ctx)
	m.box.network.TrimIdlePools(m.ctx)
	if m.box.outbound != nil {
		evicted = m.box.outbound.DeferredEvictions()
	}

	m.access.Lock()
	if trimmed > 0 {
		m.cacheEntriesTrimmed += uint64(trimmed)
	}
	m.lastTrimmed = trimmed
	yielded := trimmed > 0
	if evicted > m.lastObservedEvictions {
		m.lastObservedEvictions = evicted
		yielded = true
	}
	if yielded {
		// A real cache removal or object eviction is the evidence that the pass did something.
		// The next piece of business may reach the newly idle owners without waiting.
		m.lowYieldStreak = 0
		m.cooldownUntil = time.Time{}
	} else {
		m.lowYieldStreak++
		m.cooldownUntil = time.Now().Add(m.lowYieldCooldown(m.lowYieldStreak))
	}
	// Publish completion only after both synchronous walks returned and all attempt state
	// (including the yield/cooldown decision) has been recorded. A caller that waits for
	// CompletedAttempts may then inspect the owners without racing the walk's own close/release
	// decision. The asynchronous deferred boundary requested by TrimIdlePools is intentionally not
	// included in this synchronization point; callers observing its result wait on that owner's
	// actual state instead.
	m.completedAttempts++
	m.access.Unlock()
	if m.box.logger != nil {
		m.box.logger.Debug("idle maintenance: flowSequence=", seq, " connections=", conn,
			" expiredCacheEntries=", trimmed, " deferredEvictions=", evicted)
	}
}

// lowYieldCooldown returns the evidence-suppression window after the given number of consecutive
// no-yield attempts: interval*10, interval*20, interval*40, then interval*60 (capped).
func (m *idleMaintenance) lowYieldCooldown(streak uint64) time.Duration {
	factor := uint64(idleMaintenanceLowYieldBaseFactor)
	for step := uint64(1); step < streak && factor < idleMaintenanceLowYieldMaxFactor; step++ {
		factor *= 2
		if factor > idleMaintenanceLowYieldMaxFactor {
			factor = idleMaintenanceLowYieldMaxFactor
		}
	}
	return m.interval * time.Duration(factor)
}

func (m *idleMaintenance) stop() {
	m.access.Lock()
	m.closed = true
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	m.access.Unlock()
	// Wait for an already-claimed walk. The Box scope runs this before the components it would
	// reach are closed, so letting it finish is safe and prevents a late callback from reaching a
	// half-torn-down owner.
	m.running.Wait()
	// Wait has joined every callback that could still read box or ctx, and closed prevents a new
	// one from being claimed. Drop both references so m cannot keep the Box graph reachable after
	// stop. This matters even though stop already clears its own timer: a stopped runtime timer may
	// stay on the timer heap as a zombie and keep m alive until the heap removes it.
	m.access.Lock()
	m.box = nil
	m.ctx = nil
	m.access.Unlock()
}

// IdleMaintenanceStats returns a snapshot of the generic idle-maintenance trigger's counters.
// A zero Installed means this Box did not install it (an existing automatic owner, a mobile
// platform, or a manager without the two capabilities). It is pure: it takes only the trigger's
// own lock and walks nothing.
func (s *Box) IdleMaintenanceStats() IdleMaintenanceStats {
	if s == nil {
		return IdleMaintenanceStats{}
	}
	m := s.idleMaintenance.Load()
	if m == nil {
		return IdleMaintenanceStats{}
	}
	m.access.Lock()
	defer m.access.Unlock()
	return IdleMaintenanceStats{
		Installed:               true,
		Attempts:                m.attempts,
		CompletedAttempts:       m.completedAttempts,
		SkippedNoEvidence:       m.skippedNoEvidence,
		SuppressedTicks:         m.suppressedTicks,
		LowYieldStreak:          m.lowYieldStreak,
		DeferredEvictionsSeen:   m.lastObservedEvictions,
		CacheEntriesTrimmed:     m.cacheEntriesTrimmed,
		LastCacheEntriesTrimmed: m.lastTrimmed,
		LastFlowSequence:        m.lastSeq,
		LastConnectionCount:     m.lastConn,
		LastSeenConnectionCount: m.lastSeenConn,
	}
}
