package oomkiller

// Slice 1: a sustained-Triggered drop/shrink opportunity is decided by MemoryDirector as an
// ordinary-layered-reclaim candidate; the selected action reuses the existing legacy layered
// executor (runIdleReclaimLocked) on the single reclaim loop. No second worker/manager.
// Slice 2: the same evidence-driven ordinary candidate is also offered in Armed/Normal.
// Footprint progress is reported as ProgressObserved with zero creditedBytes (L4/retest only).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func enterTriggeredAndWaitCrisis(t *testing.T, host *memoryDirectorHostFixture) {
	t.Helper()
	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
}

func TestDirectorOwnsSustainedTriggeredDropIdleReusingLayeredExecutor(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	enterTriggeredAndWaitCrisis(t, host)
	host.setUsage(41)
	host.pollStable()

	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind)
	require.Equal(t, memoryDirectorOrdinaryCandidateID, decision.Action.CandidateID)

	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
		"the legacy layered reclaim action ran once through the Director's authorized request")
	require.NotEmpty(t, host.recordedOrder(), "the reused layered executor really walked its layers")
}

func TestDirectorOrdinaryNoDropDoesNotCreateAnOrdinaryAction(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	enterTriggeredAndWaitCrisis(t, host)
	// Same 46 MiB with no footprint/connection drop: the ordinary candidate must not appear.
	host.pollStable()
	decision := host.report(t).LastDecision
	if decision.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind,
			"no drop/shrink evidence means no ordinary-layered-reclaim candidate")
	}
	require.Equal(t, uint64(0), host.observer.snapshot(*host.clock).IdleActions,
		"no new ordinary layered pass may run without drop/shrink evidence")
}

func TestDirectorOrdinaryProgressReceiptDoesNotCreditBytesAndRetests(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	enterTriggeredAndWaitCrisis(t, host)

	// Make the real layered executor's cache stage lower the measured footprint above the floor.
	// This is the L4 progress path; there is no owner byte ledger for the composite action.
	timer.trimCaches = func(context.Context) int {
		host.setUsage(40)
		return 12
	}
	host.setUsage(41)
	host.pollStable()
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, host.report(t).LastDecision.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)

	host.pollStable()
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeProgress, decision.Outcome, decision.Reason)
	require.Zero(t, decision.CreditedBytes,
		"the executor's footprint gain is L4/retest evidence, not owner creditedBytes")
	require.Zero(t, timer.memoryDirector.CreditedBytes())
	require.NotNil(t, decision.Retest, "the receipt must carry the fresh footprint retest")
	require.Less(t, decision.Retest.DeltaBytes, int64(0), "the measured footprint dropped")

	// Progress leaves the ordinary attempt re-offerable: a later fresh drop can ask again.
	host.advance(2 * time.Second)
	host.setUsage(39)
	host.pollStable()
	next := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, next.Kind, next.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, next.Action.Kind)
}

func TestDirectorOrdinaryLowYieldIsBounded(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	enterTriggeredAndWaitCrisis(t, host)

	host.setUsage(41)
	host.pollStable()
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, host.report(t).LastDecision.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	host.pollStable()
	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeLowYield, first.Outcome, first.Reason)
	require.Zero(t, first.CreditedBytes)

	// After the planner/legacy cooldown a second fresh drop asks once more (second attempt).
	host.advance(31 * time.Second)
	host.setUsage(40)
	host.pollStable()
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, host.report(t).LastDecision.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 3)
	host.pollStable()
	second := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeLowYield, second.Outcome, second.Reason)

	// Third drop in the same level epoch: the ordinary candidate is exhausted, not retried.
	host.advance(31 * time.Second)
	host.setUsage(39)
	host.pollStable()
	third := host.report(t).LastDecision
	if third.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, third.Action.Kind,
			"two low-yield ordinary attempts exhaust the candidate for this level epoch")
	}
	exhausted := false
	for _, rejected := range third.Rejected {
		if rejected.CandidateID == memoryDirectorOrdinaryCandidateID && rejected.Reason == "low-yield-exhausted" {
			exhausted = true
		}
	}
	require.True(t, exhausted, "the ordinary candidate must be absent from selection as low-yield-exhausted")
	require.Equal(t, uint64(2), host.observer.snapshot(*host.clock).IdleActions,
		"no third ordinary layered pass ran after exhaustion")
	timer.access.Lock()
	pendingAfterRejection := timer.ordinaryEvidencePending
	timer.access.Unlock()
	require.False(t, pendingAfterRejection,
		"a planner low-yield-exhausted rejection explicitly invalidates pending evidence")
	// A later poll with no new drop must not re-offer the rejected candidate (which would
	// bypass the exhausted latch merely because the evidence was retained).
	host.advance(31 * time.Second)
	host.pollStable()
	afterExhaustion := host.report(t).LastDecision
	for _, rejected := range afterExhaustion.Rejected {
		require.NotEqual(t, memoryDirectorOrdinaryCandidateID, rejected.CandidateID,
			"consumed/rejected pending evidence must not be reoffered without a fresh drop")
	}
	require.Equal(t, uint64(2), host.observer.snapshot(*host.clock).IdleActions)
}

// Slice 2: the same legacy drop/shrink evidence is handed to the Director in Armed and Normal,
// not silently dropped when the state is outside sustained Triggered. The evidence predicate
// (resume line, release interval, idle cooldowns, busy flags) is still the legacy predicate.
func TestDirectorOwnsOrdinaryDropInArmedAndNormal(t *testing.T) {
	for _, test := range []struct {
		name     string
		baseline uint64
		drop     uint64
		state    pressureState
	}{
		{name: "armed", baseline: 33, drop: 32, state: pressureStateArmed},
		{name: "normal", baseline: 29, drop: 28, state: pressureStateNormal},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			timer.access.Lock()
			timer.lastUsage = test.baseline << 20
			timer.lastConnections = int(host.conns.count.Load())
			timer.access.Unlock()
			host.setUsage(test.drop)
			host.pollStable()

			require.Equal(t, test.state, memoryDirectorTimerState(t, timer))
			decision := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
			require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind)
			waitForReclaimActions(t, timer, host.observer, host.clock, 1)
			require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions,
				"the same legacy layered action ran through the Director's authorized request")
			require.NotEmpty(t, host.recordedOrder(), "the reused layered executor really walked its layers")
		})
	}
}

func TestDirectorOrdinaryNoDropInArmedAndNormal(t *testing.T) {
	for _, test := range []struct {
		name  string
		usage uint64
		state pressureState
	}{
		{name: "armed", usage: 33, state: pressureStateArmed},
		{name: "normal", usage: 29, state: pressureStateNormal},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			timer.access.Lock()
			timer.lastUsage = test.usage << 20
			timer.lastConnections = int(host.conns.count.Load())
			timer.access.Unlock()
			host.setUsage(test.usage)
			host.pollStable()
			require.Equal(t, test.state, memoryDirectorTimerState(t, timer))
			decision := host.report(t).LastDecision
			if decision.Kind == MemoryDirectorDecisionAction {
				require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind,
					"no drop/shrink evidence means no ordinary candidate")
			}
			require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)
		})
	}
}

// Slice 2 keeps the stale-generation fence for an ordinary action whose state is Armed/Normal:
// a pending ordinary action makes the poll sample the detailed snapshots even outside Triggered.
// A real DNS generation change cancels the planner action, and the parked executor's second
// serial check must abort before the layered owners run.
func TestDirectorOrdinaryPendingInArmedIsCancelledByStaleGeneration(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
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
	timer.lastUsage = 33 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()

	host.setUsage(32)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the ordinary layered action never reached the before-effect hook")
	}
	host.router.ClearCache()
	host.pollStable()
	cancelled := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeCancelled, cancelled.Outcome, cancelled.Reason)
	require.Equal(t, selected.ActionID, cancelled.ActionID)
	require.Contains(t, cancelled.Reason, "observation generation")

	releaseNow()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	report := host.report(t)
	revoked := false
	for _, event := range memoryDirectorEventsFor(report, selected.ActionID) {
		if event.Event == "pre-effect-revoked" {
			revoked = true
		}
	}
	require.True(t, revoked, "the final serial check must revoke the stale ordinary action")
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"the stale ordinary action must not run any layered owner")
	require.Empty(t, host.recordedOrder())
	require.Zero(t, host.directorReceiptCount(), "an aborted ordinary action has no receipt")
}

// A busy single reclaim executor/Owner action claims the shared ResourceGuard ReclaimClaim
// first. The ordinary Director action must fail fast as a local not-executed receipt with no
// layered owner call, no credited bytes, and a later fresh drop may retry after the guard
// releases.
func TestDirectorOrdinarySharedClaimBusyFailsFastThenRetries(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	// Empty the DNS ledger: under policy 169 Armed may also offer DNS, but this test isolates
	// the ordinary candidate's failure backoff and retry after the shared claim is released.
	host.router.TrimMemoryCache(0)
	claim := &resourceguard.ReclaimClaim{}
	releaseClaim, claimed := claim.TryClaim()
	require.True(t, claimed)
	timer.reclaimClaim.Store(claim)
	defer timer.reclaimClaim.Store(nil)
	defer releaseClaim()

	timer.access.Lock()
	timer.lastUsage = 33 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	host.setUsage(32)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, selected.Kind, selected.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	host.waitDirectorExecuted(t)

	timer.access.Lock()
	receipt := timer.memoryDirectorReceipts[len(timer.memoryDirectorReceipts)-1]
	timer.access.Unlock()
	require.False(t, receipt.Executed)
	require.False(t, receipt.OwnerCalled)
	require.Zero(t, receipt.ActualReleasedBytes)
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"the ResourceGuard claim miss must not call any layered owner")
	require.Empty(t, host.recordedOrder())
	require.Zero(t, timer.memoryDirector.CreditedBytes())

	releaseClaim()
	timer.reclaimClaim.Store(nil)
	host.advance(2 * time.Second)
	host.setUsage(31)
	host.pollStable()
	afterMiss := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, afterMiss.Outcome,
		"the claim-miss receipt is applied as not-executed")
	require.NotEqual(t, MemoryDirectorDecisionAction, afterMiss.Kind,
		"the planner's failure backoff bounds the retry until a later fresh drop")
	host.advance(2 * time.Second)
	host.setUsage(30)
	host.pollStable()
	retry := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, retry.Kind, retry.Reason)
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, retry.Action.Kind)
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)
	require.NotEmpty(t, host.recordedOrder())
}

// A drop that arrives while an earlier ordinary Director action is still in flight belongs to
// that busy sample, exactly like the legacy idle predicate: no second request may be queued.
func TestDirectorOrdinaryBusyExecutorDoesNotEnqueueASecondAction(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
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
	timer.lastUsage = 33 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	host.setUsage(32)
	host.pollStable()
	selected := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, selected.Action.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the ordinary layered action never reached the before-effect hook")
	}

	host.setUsage(31)
	host.pollStable()
	busy := host.report(t).LastDecision
	if busy.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, busy.Action.Kind,
			"a busy executor must not accept a second ordinary action")
	}
	require.Equal(t, selected.ActionID, busy.ActionID, "the in-flight action remains the pending one")
	releaseNow()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)
	cacheLayers := 0
	for _, layer := range host.recordedOrder() {
		if layer == "cache" {
			cacheLayers++
		}
	}
	require.Equal(t, 1, cacheLayers,
		"one ordinary layered executor pass only; the drop while busy was not queued")
}

// Crisis authority comes first: a Triggered edge enters the crisis path before ordinary
// opportunity evaluation, so the same large drop cannot become an ordinary Director action.
func TestDirectorOrdinaryDoesNotPreemptCrisisEdge(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	timer.access.Lock()
	timer.lastUsage = 33 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	host.setUsage(45)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	decision := host.report(t).LastDecision
	if decision.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind)
	}
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"the crisis edge owns the drop; ordinary must not also run")
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
}

// The explicit post-close obligation is submitted before ordinary inference and must own the
// same drop sample; ordinary must not add a Director action or layered pass on top of it.
func TestDirectorOrdinaryYieldsToPostCloseRequest(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	timer.access.Lock()
	timer.lastUsage = 29 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	require.True(t, timer.requestPostCloseReclaim())
	host.advance(timer.minInterval)
	host.setUsage(28)
	host.pollStable()
	decision := host.report(t).LastDecision
	if decision.Kind == MemoryDirectorDecisionAction {
		require.NotEqual(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind)
	}
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Zero(t, host.observer.snapshot(*host.clock).IdleActions,
		"the post-close pass owns this drop sample; ordinary inference must not also run")
}
