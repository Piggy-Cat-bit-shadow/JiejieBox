package oomkiller

// Director-owned ordinary drop/shrink evidence is separate from the per-sample observation
// baselines. A valid drop that arrives while the common gate is closed or an independent
// Director action is in flight must not vanish merely because lastUsage/lastGoroutines/
// lastConnections advanced. These tests use the real poll path and host fixtures; the pending
// evidence is still offered only through the unchanged gate and planner cooldown/exhausted rules.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func ordinaryPendingNow(timer *adaptiveTimer) bool {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.ordinaryEvidencePending
}

// Real crisis cooldown closes the ordinary gate after a fresh lower sample. The drop is
// retained and selected when the unchanged crisis cooldown has elapsed; the same drop is not
// selected again afterwards.
func TestDirectorOrdinaryPendingEvidenceSurvivesCrisisCooldownGate(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(2 * time.Second) // release interval elapsed; crisis cooldown still active
	host.setUsage(41)
	host.pollStable()
	first := host.report(t).LastDecision
	if first.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, first.Action.Kind)
	}
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)

	host.advance(29 * time.Second) // crisis/idle cooldown pair elapsed, no new drop
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind,
		"the retained drop is offered once the unchanged Director gate opens")
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)

	// The selection consumed the pending evidence. Advancing the cooldown with the same
	// footprint must not resurrect the same drop.
	host.advance(31 * time.Second)
	host.pollStable()
	after := host.report(t).LastDecision
	if after.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, after.Action.Kind)
	}
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"the same drop cannot be selected/executed twice")
}

// A second valid drop while the gate is still closed replaces the pending evidence; the latest
// drop produces exactly one ordinary action once the gate opens (the older drop is not replayed).
func TestDirectorOrdinaryPendingEvidenceNewDropReplacesOlder(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	host.setUsage(41)
	host.pollStable() // valid drop while crisis cooldown closes the gate
	host.setUsage(39)
	host.pollStable() // newer drop replaces it, still gate-closed
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)

	host.advance(29 * time.Second)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	require.Equal(t, uint64(39<<20), selected.Obs.FootprintBytes,
		"the one selected action uses the latest observation")
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"only the latest drop is executed; the replaced drop is not queued")

	host.advance(31 * time.Second)
	host.pollStable()
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"the consumed latest drop is not replayed either")
}

// Below-resume is an explicit invalidation boundary: a pending drop must not revive after the
// process dips below resume and later rises back above it without a fresh drop.
func TestDirectorOrdinaryPendingEvidenceInvalidatedBelowResume(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	// This test isolates the ordinary drop path. At 22 MiB the separate quiet runtime-only
	// release is eligible when the real Go runtime happens to report >=512 KiB free spans;
	// that legitimate action would increment IdleActions and hide what this test measures.
	timer.runtimeReclaimable = func() uint64 { return 0 }
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	host.setUsage(41)
	host.pollStable() // pending while cooldown gate closed
	host.setUsage(22)
	host.pollStable() // below-resume sample explicitly invalidates the pending drop
	host.advance(29 * time.Second)
	host.setUsage(27) // back above the 26 MiB ordinary line, but this is a rise, not a drop
	// This boundary test isolates the footprint evidence. A runtime goroutine that exits
	// between pollStable's baseline assignment and poll's sample would itself be a meaningful
	// shrink and mask the below-line invalidation. A zero previous goroutine count is never a
	// drop (0 -> positive is a rise), so it removes that unrelated scheduler noise while all
	// footprint/conversion evidence remains real.
	timer.access.Lock()
	timer.lastGoroutines = 0
	timer.access.Unlock()
	timer.poll()
	final := host.report(t).LastDecision
	if final.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, final.Action.Kind)
	}
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"an explicitly invalidated below-resume opportunity must not revive")
}

// A busy independent Director action (TUN here) must not eat the ordinary drop evidence. The
// TUN action completes first; the next open poll then selects the ordinary candidate for the
// drop observed while TUN held the single executor.
func TestDirectorOrdinaryPendingSurvivesIndependentTUNAction(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.conns.count.Store(5) // active business: zeroIdle/quiet stay out of this ordinary test
	timer.access.Lock()
	timer.lastConnections = 5
	timer.access.Unlock()
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()

	host.poll() // crisis edge (legacy path, not blocked by Director before-effect hook)
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	selected := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, selected.Action.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the independent TUN action never reached the before-effect hook")
	}

	// While TUN is in flight, a valid ordinary drop (46 -> 41 MiB) still arrives. The common
	// gate is closed by the busy single executor; the Director-owned evidence must be retained.
	host.setUsage(41)
	host.poll()
	busy := tunMemoryDirectorReport(t, timer).LastDecision
	if busy.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, busy.Action.Kind)
	}
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)

	// Make the independent TUN trim a real but low-yield pass (zero releasable capacity at the
	// owner boundary), so it does not install the Director's post-success idle cooldown that
	// intentionally suppresses a drop CAUSED by that successful action. The ordinary drop was
	// observed before TUN's owner call while TUN merely held the single executor.
	control.mu.Lock()
	control.snapshot.ReadSlotBytes = 0
	control.snapshot.HandedReadBytes = 0
	control.snapshot.SlabsCached = 0
	control.mu.Unlock()
	releaseNow()
	waitMemoryDirectorTUNReceipt(t, timer)
	host.poll()
	afterTUN := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, afterTUN.Kind, afterTUN.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, afterTUN.Action.Kind,
		"after the independent Director candidate completes, the retained ordinary drop is still offered")
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)
}

// Seed one real low-yield ordinary pass, then observe another fresh drop inside its cooldown.
// Pending evidence must not bypass the existing low-yield cooldown; after the cooldown expires
// the old drop must not be replayed. The exhausted half is also pinned by the existing bounded
// low-yield test (which asserts low-yield-exhausted and no third execution).
func TestDirectorOrdinaryPendingEvidenceDoesNotBypassLowYieldCooldown(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)
	host.setUsage(41)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	host.pollStable()
	firstResult := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeLowYield, firstResult.Outcome, firstResult.Reason)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)

	host.advance(2 * time.Second) // release interval elapsed; low-yield cooldown still active
	host.setUsage(40)             // fresh drop inside that cooldown
	host.pollStable()
	mid := host.report(t).LastDecision
	if mid.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, mid.Action.Kind)
	}
	require.False(t, ordinaryPendingNow(timer),
		"a fresh drop during low-yield cooldown is not retained as pending")
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)

	host.advance(31 * time.Second) // cooldown elapsed, but no new drop
	host.pollStable()
	final := host.report(t).LastDecision
	if final.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, final.Action.Kind,
			"pending evidence must not revive the drop that arrived during low-yield cooldown")
	}
	require.False(t, ordinaryPendingNow(timer))
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"the low-yield cooldown still blocks retry without new evidence")
}

// A successful ordinary pass lowers the process footprint. The next poll sees 41 -> 40 MiB
// during the release interval; that is the just-run action's own effect, not a new pending
// opportunity. After the interval/cooldown elapses with no fresh drop, no second pass runs.
func TestDirectorOrdinarySuccessfulDropDoesNotRetainSameDrop(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)
	timer.trimCaches = func(context.Context) int {
		host.setUsage(40)
		return 12
	}
	host.setUsage(41)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	host.pollStable()
	result := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeProgress, result.Outcome, result.Reason)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)
	timer.access.Lock()
	pendingAfterSuccess := timer.ordinaryEvidencePending
	timer.access.Unlock()
	require.False(t, pendingAfterSuccess,
		"the action-caused drop inside the release interval is not retained as a new opportunity")

	host.advance(2 * time.Second)
	host.advance(29 * time.Second)
	host.pollStable()
	after := host.report(t).LastDecision
	if after.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, after.Action.Kind)
	}
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"same drop after success must not execute ordinary again")
}

// Pending evidence is tied to the observation identity. If the DNS owner generation advances
// before the gate reopens, the carried opportunity must be discarded rather than replayed in a
// new generation.
func TestDirectorOrdinaryPendingEvidenceInvalidatedByStaleGeneration(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	host.setUsage(41)
	host.pollStable()
	require.True(t, ordinaryPendingNow(timer), "precondition: a gate-closed drop is pending")
	host.router.ClearCache() // real owner generation change
	host.advance(29 * time.Second)
	host.pollStable()
	final := host.report(t).LastDecision
	if final.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, final.Action.Kind)
	}
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"pending evidence from the old owner generation must not be offered")
	require.False(t, ordinaryPendingNow(timer))
}

// A crisis edge owns the whole sample and invalidates pending ordinary evidence from before it,
// even if pressure/cooldown later allows ordinary again.
func TestDirectorOrdinaryPendingEvidenceClearedByCrisis(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	timer.access.Lock()
	timer.lastUsage = 29 << 20
	timer.lastConnections = int(host.conns.count.Load())
	// Busy-with-an-independent-Director-request fixture: the common gate is closed by the
	// single in-flight Director slot, so this ordinary drop becomes pending before the real
	// Triggered crisis edge arrives.
	timer.inFlightReclaim = reclaimDirector
	timer.access.Unlock()
	host.setUsage(28)
	host.pollStable()
	require.True(t, ordinaryPendingNow(timer), "precondition: gate-closed drop pending")
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)

	timer.access.Lock()
	timer.inFlightReclaim = reclaimNone
	timer.access.Unlock()
	host.setUsage(45)
	host.pollStable() // real Triggered edge + crisis owns the sample
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.False(t, ordinaryPendingNow(timer), "crisis submission invalidates old ordinary evidence")
	host.advance(31 * time.Second)
	host.pollStable()
	final := host.report(t).LastDecision
	if final.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, final.Action.Kind)
	}
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)
}

// An explicit post-close request clears pending ordinary evidence and the explicit pass owns
// the sample; after it completes there is no delayed ordinary replay for the old drop.
func TestDirectorOrdinaryPendingEvidenceClearedByPostClose(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(2 * time.Second)
	host.setUsage(41)
	host.pollStable() // pending while crisis cooldown closes gate
	require.True(t, ordinaryPendingNow(timer))

	require.True(t, timer.requestPostCloseReclaim())
	require.False(t, ordinaryPendingNow(timer),
		"explicit post-close request immediately invalidates pending ordinary evidence")
	host.advance(timer.minInterval) // post-close grace elapsed (fixture minInterval=1h)
	host.pollStable()
	decision := host.report(t).LastDecision
	if decision.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind)
	}
	// Let the explicit pass finish; no delayed ordinary action may claim the old drop.
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	host.advance(31 * time.Second)
	host.pollStable()
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"post-close owns the sample and the old drop never becomes ordinary")
}

// The pending path itself is a few booleans/numbers on the existing timer. Repeated evidence
// replacement under a closed gate is bounded and does not allocate on the predicate path.
func TestDirectorOrdinaryPendingEvidenceStressAndAllocs(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)
	// Hold only the Director's cooldown gate closed for the stress window. Completed/baseline
	// false keeps the gate denying even when alternating samples arm the rebound latch; the
	// unchanged gate code still evaluates normally.
	timer.access.Lock()
	timer.idleCooldownUntil = time.Time{}
	timer.memoryDirectorCrisisCompleted = false
	timer.memoryDirectorCrisisBaselineValid = false
	timer.memoryDirectorCrisisRebound = false
	timer.memoryDirectorCrisisCooldownUntil = host.clock.Add(time.Hour)
	timer.access.Unlock()
	usage := uint64(40)
	for index := 0; index < 600; index++ {
		if index > 0 && index%100 == 0 && usage > 35 {
			usage--
		}
		host.setUsage(usage)
		host.pollStable()
	}
	require.True(t, ordinaryPendingNow(timer), "a single pending evidence slot survives the stress loop")
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"the future gate deadline must not be bypassed by stress replacements")

	timer.access.Lock()
	timer.memoryDirectorCrisisCooldownUntil = time.Time{}
	timer.access.Unlock()
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)

	// AllocsPerRun on the evidence predicate: after the baseline is primed, carrying/replacing
	// the pending evidence must not allocate (no slices/new manager/queue).
	timer.access.Lock()
	sample := memorySample{usage: 39 << 20}
	connections := int(host.conns.count.Load())
	goroutines := timer.lastGoroutines
	timer.access.Unlock()
	allocs := testing.AllocsPerRun(200, func() {
		timer.access.Lock()
		_ = timer.directorOrdinaryOpportunityLocked(sample, connections, goroutines)
		timer.access.Unlock()
	})
	require.Zero(t, allocs, "pending evidence path must not allocate")
}

// eligible-not-selected is NOT an explicit rejection: the ordinary candidate was eligible but
// ranked behind another candidate. Its pending drop must survive, and once the synthetic rank
// policy again prefers ordinary the next poll selects it exactly once. The first poll uses a
// higher (worse) CostRank than the low-yield TUN owner; the second uses the production rank.
func TestDirectorOrdinaryEligibleNotSelectedKeepsPendingEvidence(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.conns.count.Store(5)
	timer.access.Lock()
	timer.lastConnections = 5
	timer.access.Unlock()
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()

	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	highRank := 31 // worse than TUN's production CostRank 30
	timer.access.Lock()
	timer.memoryDirectorOrdinaryCostRankOverride = &highRank
	timer.access.Unlock()
	host.setUsage(44) // valid ordinary drop 45 -> 44 MiB, TUN candidate also eligible
	host.poll()
	first := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, first.Action.Kind)
	ordinaryNotSelected := false
	for _, rejected := range first.Rejected {
		if rejected.CandidateID == memoryDirectorOrdinaryCandidateID {
			require.Equal(t, "eligible-not-selected", rejected.Reason)
			ordinaryNotSelected = true
		}
	}
	require.True(t, ordinaryNotSelected, "ordinary must be listed eligible-not-selected behind TUN")
	require.True(t, ordinaryPendingNow(timer),
		"eligible-not-selected must keep the unconsumed ordinary evidence")
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the lower-cost TUN action never reached the before-effect hook")
	}

	// TUN completes as a real low-yield owner call (no released bytes, no post-success idle
	// cooldown). Restore the lower/production ordinary CostRank before the next poll.
	control.mu.Lock()
	control.snapshot.ReadSlotBytes = 0
	control.snapshot.HandedReadBytes = 0
	control.snapshot.SlabsCached = 0
	control.mu.Unlock()
	lowRank := 0
	timer.access.Lock()
	timer.memoryDirectorOrdinaryCostRankOverride = &lowRank
	timer.access.Unlock()
	releaseNow()
	waitMemoryDirectorTUNReceipt(t, timer)
	host.poll()
	second := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, second.Kind, second.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, second.Action.Kind,
		"after the other candidate ran, the retained ordinary evidence is selected")
	require.Eventually(t, func() bool {
		return host.observer.snapshot(*host.clock).IdleActions == 1 && timer.executorIdle()
	}, 5*time.Second, time.Millisecond)

	host.advance(31 * time.Second)
	host.poll()
	after := tunMemoryDirectorReport(t, timer).LastDecision
	if after.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, after.Action.Kind)
	}
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"the selected ordinary action consumed the pending drop; it must not repeat")
	timer.access.Lock()
	timer.memoryDirectorOrdinaryCostRankOverride = nil
	timer.access.Unlock()
}

// The ordinary Director action itself owns its own footprint release. While that action is
// queued/in flight, a poll that sees its L1 output (41 -> 40 MiB) must not record fresh/pending
// ordinary evidence: the busy semantics are the original legacy ones. After the PROGRESS receipt
// (no idle cooldown) the same usage/no-new-drop poll must not launch a second ordinary pass.
// Only a genuinely new drop after completion can offer ordinary again.
func TestDirectorOrdinaryOwnInFlightDropDoesNotRequeuePending(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	enterTriggeredAndWaitCrisis(t, host)

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()
	originalTrimCaches := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		host.setUsage(40) // this ordinary action's own L1 release, >= floor
		enteredOnce.Do(func() { close(entered) })
		<-release
		return originalTrimCaches(ctx)
	}
	host.setUsage(41)
	host.pollStable()
	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, first.Action.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("ordinary Director action never entered its first cache layer")
	}

	// Poll while the same ordinary Director action is in flight, after the 1s release interval.
	host.advance(2 * time.Second)
	host.pollStable()
	during := host.report(t).LastDecision
	if during.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, during.Action.Kind)
	}
	require.False(t, ordinaryPendingNow(timer),
		"an in-flight ordinary action's own drop must not be recorded/retained as pending evidence")
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)

	releaseNow()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	firstOutcome := ""
	for _, event := range host.report(t).Events {
		if event.ActionID == first.Action.ActionID && event.Event == "completed" {
			firstOutcome = string(event.Outcome)
		}
	}
	require.Equal(t, string(MemoryDirectorOutcomeProgress), firstOutcome,
		"precondition: first action is a real progress with no idle cooldown")
	require.False(t, ordinaryPendingNow(timer))
	// Isolate the ordinary path from an independent DNS trim for the remainder of this test:
	// a real DNS trim that releases bytes legitimately installs its own
	// memoryDirectorIdleCooldown, which would also gate the fresh ordinary drop below. Keep the
	// stats reader and a non-nil no-op trimmer (so the Director remains configured and its
	// report is published, but any independent DNS action releases nothing); test-only setup.
	timer.access.Lock()
	timer.memoryDirectorDNSTrimGeneration = nil
	timer.memoryDirectorDNSTrimPermit = nil
	timer.memoryDirectorDNSRestore = nil
	timer.memoryDirectorDNSTrim = func(int64) adapter.MemoryCacheTrimReceipt {
		return adapter.MemoryCacheTrimReceipt{}
	}
	timer.access.Unlock()

	// Same usage as the action's own release, no fresh drop: must not select ordinary again.
	host.pollStable()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"the own drop must not re-arm a second ordinary pass")
	require.False(t, ordinaryPendingNow(timer))

	// A genuinely new external drop after completion can still offer ordinary once.
	host.advance(2 * time.Second)
	host.setUsage(39)
	host.pollStable()
	next := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, next.Kind, next.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, next.Action.Kind,
		"a fresh drop after completion remains offerable")
	require.Eventually(t, func() bool {
		return host.observer.snapshot(*host.clock).IdleActions == 2 && timer.executorIdle()
	}, 5*time.Second, time.Millisecond)
}

// The queued side of the same boundary: a reclaimDirector request whose selected action is
// ordinary is the ordinary action itself (not an independent Director candidate). The evidence
// predicate must invalidate pending ordinary evidence while that request waits for the single
// executor; a queued independent Director action keeps the previous retain behavior.
func TestDirectorOrdinaryEvidenceRejectsOwnQueuedDirectorAction(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	sample := memorySample{usage: 28 << 20}
	timer.access.Lock()
	now := timer.clockNow()
	withoutPending := timer.ordinaryEvidenceInvalidatedLocked(sample, now)
	timer.pendingReclaim = &reclaimRequest{
		kind: reclaimDirector,
		directorAction: MemoryDirectorAction{
			Kind: MemoryDirectorKindOrdinaryLayeredReclaim,
		},
	}
	ownQueued := timer.ordinaryEvidenceInvalidatedLocked(sample, now)
	timer.pendingReclaim = &reclaimRequest{
		kind: reclaimDirector,
		directorAction: MemoryDirectorAction{
			Kind: MemoryDirectorKindDNSCacheTrim,
		},
	}
	independentQueued := timer.ordinaryEvidenceInvalidatedLocked(sample, now)
	timer.pendingReclaim = nil
	timer.access.Unlock()
	require.False(t, withoutPending, "precondition: no other gate is closing the predicate")
	require.True(t, ownQueued,
		"an own queued ordinary Director action must invalidate ordinary evidence")
	require.False(t, independentQueued,
		"a queued independent DNS Director action must keep ordinary evidence")
}
