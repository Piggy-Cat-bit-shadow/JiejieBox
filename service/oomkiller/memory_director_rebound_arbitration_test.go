package oomkiller

// JJB-TF-MEM-03 / IOS-REBOUND RB04: arbitration and lifecycle around the early continuation.
// The real-DNS host fixture is used for all director decisions; the footprint, connection count
// and clock remain controlled inputs. No device claim is made here.

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func reboundCountStage(host *memoryDirectorHostFixture, stage string) int {
	count := 0
	for _, recorded := range host.recordedOrder() {
		if recorded == stage {
			count++
		}
	}
	return count
}

// TestMemoryDirectorPressurePreemptionDoesNotSpendTheReboundOpportunity is the deterministic
// queue-priority counterexample:
//
//	46 MiB -> the director selects the untried real DNS candidate and queues it;
//	the poll's post-decision/after-unlock seam is the exact window where a routine system
//	pressure notification arrives and takes the single executor before the director starts;
//	the director request is superseded by pressure (never an owner call, never a release);
//	after that pressure pass finishes, the NEXT poll must re-offer the same condition under the
//	normal candidate criteria rather than spend a one-second failure backoff for work that was
//	never attempted.
//
// The pressure notification is not dropped: its pressure pass really executes and records its
// pressure action; the test asserts that. Only the accidental failure penalty for the
// preempted, never-started director request is removed (MemoryDirectorReceipt.Preempted).
func TestMemoryDirectorPressurePreemptionDoesNotSpendTheReboundOpportunity(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)

	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)

	// The reclaim worker is signalled as soon as poll queues the director request. Hold it
	// before it can take that pending request so the pressure callback below is guaranteed
	// to run against a queued (not already in-flight) director action. This is a test-only
	// gate: production leaves the hook nil and its scheduling is unchanged.
	workerPaused := make(chan struct{})
	releaseWorker := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			timer.access.Lock()
			timer.beforeReclaimClaimHook = nil
			timer.access.Unlock()
			close(releaseWorker)
		})
	}
	timer.access.Lock()
	timer.beforeReclaimClaimHook = func() {
		close(workerPaused)
		<-releaseWorker
	}
	timer.access.Unlock()
	defer release()

	// This hook runs inside poll after t.access is released, i.e. after the director request
	// was accepted into the single queue but before the reclaim worker has to claim it.
	timer.memoryDirectorAfterUnlockBeforeFlowPermitHook = func() {
		timer.notifyPressure()
		// Do not return from poll until the worker has reached the pause, so the test's
		// subsequent report read observes the deterministic supersession, not a scheduling race.
		<-workerPaused
	}
	host.pollStable()
	timer.memoryDirectorAfterUnlockBeforeFlowPermitHook = nil
	release()
	reboundLogState(t, host, "preemption/after-46-poll")

	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	firstID := first.ActionID
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, first.Action.Kind)

	// Let the accepted pressure notification run on the single executor.
	require.Eventually(t, func() bool {
		return host.observer.snapshot(*host.clock).PressureActions >= 1 && timer.executorIdle()
	}, 5*time.Second, time.Millisecond, "the pressure notification must still run; it must not be dropped to make room for the director")
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)

	supersededReport := host.report(t)
	names := reboundEventNames(supersededReport, firstID)
	reboundLogf(t, "[preemption] first action %s events: %v", firstID, names)
	require.Contains(t, names, "queued")
	require.Contains(t, names, "queue-superseded")
	require.NotContains(t, names, "started", "the preempted queued action must never reach the owner")
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes,
		"the preempted queued action must not release anything")
	timer.access.Lock()
	require.True(t, timer.memoryDirectorCrisisRebound,
		"pressure preemption of a never-started director request must retain the crisis-rebound latch")
	timer.access.Unlock()

	// Next poll: the preempted receipt is applied (nothing credited), and the same condition is
	// re-offered to the planner immediately. Without the Preempted distinction the planner
	// would book a failure and return a cooling-down Wait for defaultFailureCooldown.
	host.pollStable()
	reboundLogState(t, host, "preemption/next-poll")
	afterPreempt := host.report(t).LastDecision
	require.True(t, afterPreempt.ReceiptApplied)
	require.Equal(t, firstID, afterPreempt.Receipt.ActionID)
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, afterPreempt.Outcome)
	require.Zero(t, afterPreempt.CreditedBytes)
	require.True(t, afterPreempt.Receipt.Preempted, "the preempted receipt must be distinguishable from an owner refusal")
	require.Equal(t, MemoryDirectorDecisionAction, afterPreempt.Kind,
		"after a pressure pass finishes, the same still-Critical rebound must be re-offered immediately")
	require.NotEqual(t, firstID, afterPreempt.ActionID)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, afterPreempt.Action.Kind)
	timer.access.Lock()
	require.True(t, timer.memoryDirectorCrisisRebound,
		"applying the pressure-preempted receipt must not consume the retained latch")
	timer.access.Unlock()

	host.waitDirectorExecuted(t)
	afterTrim := host.router.MemoryCacheStats()
	reboundLogf(t, "[preemption] after re-offer owner trim: used=%d entries=%d", afterTrim.UsedBytes, afterTrim.ExactEntries)
	require.Less(t, afterTrim.UsedBytes, initial.UsedBytes)
	require.Less(t, afterTrim.ExactEntries, initial.ExactEntries)
	host.pollStable()
	afterOwnerReceipt := host.report(t).LastDecision
	require.True(t, afterOwnerReceipt.ReceiptApplied)
	require.True(t, afterOwnerReceipt.Receipt.OwnerCalled)
	timer.access.Lock()
	require.False(t, timer.memoryDirectorCrisisRebound,
		"the real owner-returned receipt consumes the latch")
	timer.access.Unlock()
	require.True(t, host.clock.Before(reboundCooldownDeadline(timer)),
		"re-offer after preemption stays inside the old 30s idle cooldown")
}

func reboundCooldownDeadline(timer *adaptiveTimer) time.Time {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.idleCooldownUntil
}

// TestMemoryDirectorPressureStorm19PerSecondKeepsSamplingAndContinuation replays the report's
// ~19 notifications/second peak while a real DNS rebound is live. The simulated clock advances
// 53 ms per notification (19 over one simulated second); after each notification the test
// waits for that pressure pass to complete, then polls. This is an upper bound for pressure
// passes (every notification gets a pass) and gives the single worker a schedulable boundary.
//
// Observed contract:
//   - all 19 notifications still run their pressure passes; nothing is silently dropped;
//   - the pressure-GC no-yield gate keeps forced GC bounded (only the first pass collects);
//   - the timer keeps taking new measured samples and the director's real DNS continuation
//     completes inside the old 30s cooldown;
//   - no second crisis/reset is submitted.
func TestMemoryDirectorPressureStorm19PerSecondKeepsSamplingAndContinuation(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
	timer.access.Lock()
	cooldownUntil := timer.idleCooldownUntil
	timer.access.Unlock()

	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()

	// From here on the footprint is the 46 MiB rebound. 19 notifications at 53 ms spacing =
	// one simulated second, i.e. the old report's 19-per-second peak.
	host.advance(53 * time.Millisecond)
	reboundSetUsageMiB(host, 46.0)
	runtimeBefore := reboundCountStage(host, "runtime")
	pressureBefore := host.observer.snapshot(*host.clock).PressureActions
	directorCompleted := 0
	for i := 0; i < 19; i++ {
		if i > 0 {
			host.advance(53 * time.Millisecond)
		}
		wantPressure := pressureBefore + uint64(i) + 1
		timer.notifyPressure()
		require.Eventually(t, func() bool {
			return host.observer.snapshot(*host.clock).PressureActions >= wantPressure && timer.executorIdle()
		}, 5*time.Second, time.Millisecond, "pressure notification %d must still run its pass", i)
		host.pollStable()
		if host.report(t).LastDecision.Kind == MemoryDirectorDecisionAction {
			host.waitDirectorExecuted(t)
			directorCompleted++
		}
	}
	// Let the last receipt and any remaining candidate settle, then take one fresh sample.
	host.pollStable()
	reboundLogState(t, host, "storm-19/after")
	report := host.report(t)
	for _, event := range report.Events {
		if event.Event == "completed" && event.CandidateID == memoryDirectorDNSCandidateID {
			reboundLogf(t, "[storm-19] director completed action=%s released=%d at=%s", event.ActionID, event.ActualReleasedBytes, event.At.Format(time.RFC3339Nano))
		}
	}

	actualPressure := host.observer.snapshot(*host.clock).PressureActions - pressureBefore
	actualGC := reboundCountStage(host, "runtime") - runtimeBefore
	reboundLogf(t, "[storm-19] pressurePasses=%d forcedGC=%d directorCompletedDuringStorm=%d actions=%d statsUsed=%d entries=%d fakeClock=%s",
		actualPressure, actualGC, directorCompleted, host.actions(), host.router.MemoryCacheStats().UsedBytes,
		host.router.MemoryCacheStats().ExactEntries, host.clock.Format(time.RFC3339Nano))
	require.Equal(t, uint64(19), actualPressure, "all 19 pressure notifications must still execute a pressure pass (not suppressed)")
	require.LessOrEqual(t, actualGC, pressureGCMaxNoYield,
		"the existing pressure-GC no-yield gate must bound forced GC at the same fixed high footprint")
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions,
		"the pressure peak must not submit another crisis/reset in the same Triggered episode")
	require.Greater(t, directorCompleted, 0,
		"the real DNS continuation must complete inside the notification peak")
	afterStorm := host.router.MemoryCacheStats()
	require.Less(t, afterStorm.UsedBytes, initial.UsedBytes,
		"the director action must really change the DNS owner ledger during the storm")
	require.True(t, host.clock.Before(cooldownUntil),
		"the whole storm replay stays inside the old 30s idle cooldown")
}

// TestMemoryDirectorCrisisInFlightRetainsUrgencyAndSerializesHandoff covers the other half of
// the report timing: measurements at +1/+2/+8/+10 s (41 -> 46 -> 47 -> 48) arrive while the
// FIRST crisis action is still queued/running. The single queue/executor is owned by that
// crisis, so no parallel destructive action may start, no candidate is offered, and no DNS
// byte may move. Once the crisis completes, the first poll at the safe release boundary
// (defaultReleaseInterval = 1s) must respond to the retained 48 MiB sample without waiting
// out the rest of the 30s idle cooldown.
func TestMemoryDirectorCrisisInFlightRetainsUrgencyAndSerializesHandoff(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	timer.beforeCrisisClaimHook = func() {
		once.Do(func() { close(entered) })
		<-release
	}

	host.pollStable()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first crisis action never reached its pre-claim pause")
	}
	timer.access.Lock()
	inflight := timer.inFlightReclaim
	pending := timer.pendingReclaim != nil
	state := timer.state
	timer.access.Unlock()
	require.Equal(t, reclaimCrisis, inflight)
	require.False(t, pending, "the crisis request is being executed, so there is no second queue slot for a director action")
	require.Equal(t, pressureStateTriggered, state)

	// New measurements keep arriving while the first action is still inside the executor.
	for index, step := range []struct {
		mib     float64
		advance time.Duration
		label   string
	}{
		{41.0, time.Second, "inflight/41-at+1s"},
		{46.0, time.Second, "inflight/46-at+2s"},
		{47.0, 6 * time.Second, "inflight/47-at+8s"},
		{48.0, 2 * time.Second, "inflight/48-at+10s"},
	} {
		host.advance(step.advance)
		reboundSetUsageMiB(host, step.mib)
		host.pollStable()
		reboundLogState(t, host, step.label)
		require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
			"no parallel director action may be offered while the crisis owns the single executor (%d)", index)
		require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes,
			"the DNS owner ledger must not move while the first action is still running")
	}
	require.Zero(t, host.observer.snapshot(*host.clock).CrisisActions,
		"the first crisis action has not completed yet")
	report := host.report(t)
	for _, event := range report.Events {
		require.NotContains(t, event.Event, "started", "no director action may start while crisis is in flight")
	}
	require.False(t, timer.executorIdle())

	// Safe handoff: the first action completes; the queued/pending flags clear through the
	// existing finish path, which stamps the 30s idle cooldown at the completion instant.
	close(release)
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
	timer.access.Lock()
	completed := timer.memoryDirectorCrisisCompleted
	cooldownUntil := timer.idleCooldownUntil
	lastRelease := timer.lastRelease
	timer.access.Unlock()
	require.True(t, completed, "finishReclaimLocked(reclaimCrisis) must mark the episode's action complete")
	require.Equal(t, lastRelease.Add(defaultIdleCooldown), cooldownUntil)

	// Same instant after completion: the 1s release interval is the only remaining throttle;
	// the recorded 48 MiB sample has not been forgotten (the urgency is retained).
	host.pollStable()
	reboundLogState(t, host, "inflight/handoff-same-instant")
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
		"the minimum release interval still separates two releases")
	host.advance(time.Second)
	reboundLogGate(t, host, "inflight/handoff-at+1s")
	host.pollStable()
	reboundLogState(t, host, "inflight/handoff-at+1s")
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind,
		"the first safe poll after the crisis completion must respond to the retained 48 MiB measurement")
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	require.Equal(t, memoryDirectorDNSOwner, decision.Action.Owner)
	require.True(t, host.clock.Before(cooldownUntil), "handoff still occurs inside the old 30s idle cooldown")
	actionID := decision.ActionID

	host.waitDirectorExecuted(t)
	after := host.router.MemoryCacheStats()
	reboundLogf(t, "[inflight] after owner trim used=%d entries=%d", after.UsedBytes, after.ExactEntries)
	require.Less(t, after.UsedBytes, initial.UsedBytes)
	require.Less(t, after.ExactEntries, initial.ExactEntries)
	names := reboundEventNames(host.report(t), actionID)
	require.Contains(t, names, "queued")
	require.Contains(t, names, "started")
	require.Contains(t, names, "completed")

	host.pollStable()
	receipt := host.report(t).LastDecision
	require.True(t, receipt.ReceiptApplied)
	require.Equal(t, actionID, receipt.Receipt.ActionID)
	require.Greater(t, receipt.CreditedBytes, uint64(0))
}

func reboundReportPointer(timer *adaptiveTimer) (memoryDirectorReport, bool) {
	produced := timer.memoryDirectorMetadata()
	report, ok := produced.(memoryDirectorReport)
	return report, ok
}

// TestMemoryDirectorCrisisReboundWallClockCadence is the actual wall-clock contrast requested
// by task book §3.3. It switches the same real-DNS fixture from its manual fake clock to the
// real adaptiveTimer (time.AfterFunc at the canonical defaultMinInterval=100ms) and drives
// 45 -> 41 -> 46 with real time:
//
//   - the old 30s idle cooldown is stamped against real time at crisis completion;
//   - the real post-action 46 MiB sample opens the new admission while that cooldown still has
//     almost all of its 30 seconds left;
//   - owner accept/start/completion/receipt happen in well under a second (logged as the
//     difference between the sample instant and each recorded event);
//   - after the real DNS ledger is drained, a 500ms observation window sees the timer still
//     sampling at roughly its 100ms cadence and no new action/self-excitation loop.
//
// The test is intentionally only a host wall-clock/cadence check; it does not claim device
// memory reduction or device timing.
func TestMemoryDirectorCrisisReboundWallClockCadence(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	timer.access.Lock()
	if timer.timer != nil {
		timer.timer.Stop()
		timer.timer = nil
	}
	timer.minInterval = defaultMinInterval
	timer.maxInterval = defaultMaxInterval
	timer.currentInterval = 0
	timer.now = nil // real wall clock from here on
	timer.access.Unlock()
	timer.start(nil)
	timerStopped := false
	defer func() {
		if !timerStopped {
			timer.stop()
			timerStopped = true
		}
	}()

	require.Eventually(t, func() bool {
		snapshot := host.observer.snapshot(time.Now())
		return snapshot.CrisisActions >= 1 && timer.executorIdle()
	}, 5*time.Second, 5*time.Millisecond, "the real timer must sample 45 MiB and complete the crisis pass")
	timer.access.Lock()
	cooldownUntil := timer.idleCooldownUntil
	timer.access.Unlock()
	require.Greater(t, time.Until(cooldownUntil), 20*time.Second,
		"the old 30s idle cooldown is stamped on the real clock at crisis completion")

	host.usage.Store(41 << 20)
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return timer.memoryDirectorCrisisLastUsage == 41<<20 && !timer.memoryDirectorCrisisRebound
	}, 3*time.Second, 5*time.Millisecond, "the real timer must observe the post-reset 41 MiB sample inside the cooldown")

	sampleSet := time.Now()
	host.usage.Store(46 << 20)
	var firstCompleted memoryDirectorEvent
	require.Eventually(t, func() bool {
		report, ok := reboundReportPointer(timer)
		if !ok {
			return false
		}
		for _, event := range report.Events {
			if event.Event == "completed" && event.ActualReleasedBytes > 0 {
				firstCompleted = event
				return true
			}
		}
		return false
	}, 5*time.Second, 2*time.Millisecond, "the real timer must reach the real DNS owner within the old 30s cooldown")
	completedSeen := time.Now()
	timer.access.Lock()
	stillCooldown := timer.idleCooldownUntil
	timer.access.Unlock()
	require.True(t, completedSeen.Before(stillCooldown), "the owner completion happened before the old idle cooldown expired")

	report, ok := reboundReportPointer(timer)
	require.True(t, ok)
	var queuedAt, startedAt time.Time
	for _, event := range report.Events {
		if event.ActionID != firstCompleted.ActionID {
			continue
		}
		switch event.Event {
		case "queued":
			queuedAt = event.At
		case "started":
			startedAt = event.At
		}
	}
	reboundLogf(t, "[wallclock] sampleSet=%s firstCompleted=%s queuedAfter=%s startedAfter=%s completedAfter=%s cooldownRemainingAfterComplete=%s firstAction=%s released=%d",
		sampleSet.Format(time.RFC3339Nano), completedSeen.Format(time.RFC3339Nano),
		queuedAt.Sub(sampleSet), startedAt.Sub(sampleSet), completedSeen.Sub(sampleSet),
		time.Until(stillCooldown), firstCompleted.ActionID, firstCompleted.ActualReleasedBytes)
	require.WithinDuration(t, sampleSet, completedSeen, 5*time.Second,
		"the first owner completion must be prompt on the real clock")

	// Wait for the real owner ledger to drain (the credited first release re-opens the changed
	// declaration through the existing planner path) and for the receipt to be applied.
	require.Eventually(t, func() bool {
		current := host.router.MemoryCacheStats()
		if current.UsedBytes != 0 || !timer.executorIdle() {
			return false
		}
		report, ok := reboundReportPointer(timer)
		return ok && report.CreditedBytes == uint64(initial.UsedBytes)
	}, 5*time.Second, 5*time.Millisecond, "the real DNS ledger must drain through owner-confirmed actions and receipts")

	time.Sleep(200 * time.Millisecond) // let the final receipt decision settle
	reportBefore, ok := reboundReportPointer(timer)
	require.True(t, ok)
	completedBefore := 0
	queuedBefore := 0
	for _, event := range reportBefore.Events {
		switch event.Event {
		case "completed":
			completedBefore++
		case "queued":
			queuedBefore++
		}
	}
	observationsBefore := timer.observationSeq.Load()
	time.Sleep(500 * time.Millisecond)
	observationsAfter := timer.observationSeq.Load()
	reportAfter, ok := reboundReportPointer(timer)
	require.True(t, ok)
	completedAfter := 0
	queuedAfter := 0
	for _, event := range reportAfter.Events {
		switch event.Event {
		case "completed":
			completedAfter++
		case "queued":
			queuedAfter++
		}
	}
	reboundLogf(t, "[wallclock] after-drain 500ms observationDelta=%d queuedBefore=%d queuedAfter=%d completedBefore=%d completedAfter=%d used=%d credited=%d cooldownRemaining=%s",
		observationsAfter-observationsBefore, queuedBefore, queuedAfter, completedBefore, completedAfter,
		host.router.MemoryCacheStats().UsedBytes, reportAfter.CreditedBytes, time.Until(cooldownUntil))
	// v0.1.70: after the action-end immediate recheck the regular cadence backs off to 2->4->8s.
	// A 500ms window can contain at most the single bounded post-action recheck, never the old
	// permanent 100ms stream. The no-new-actions assertions below remain the safety contract.
	require.LessOrEqual(t, observationsAfter-observationsBefore, uint64(2),
		"the stable Armed timer must not keep sampling at the old 100ms cadence")
	require.Equal(t, queuedBefore, queuedAfter, "no new director action is queued after the real owner ledger is drained")
	require.Equal(t, completedBefore, completedAfter, "no repeated execution after the real owner ledger is drained")
	require.True(t, time.Now().Before(cooldownUntil),
		"the whole wall-clock run, including the 500ms observation window, is still inside the old 30s cooldown")
}
