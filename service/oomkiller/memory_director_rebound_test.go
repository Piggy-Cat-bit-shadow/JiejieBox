package oomkiller

// JJB-TF-MEM-03 / IOS-REBOUND (RB02–RB06).
//
// Local host fixtures only: the footprint samples, connection count and fake clock are
// controlled inputs; the DNS router/client/cache/budget and its LookupFamilies path are the
// real objects from the existing MEM-02 host fixture (no network). The adaptiveTimer poll,
// single reclaim queue/executor, resourceguard claim/permit and DNS TrimMemoryCache ledger
// changes are real. Numbers here are decision inputs, not device measurements.
//
// The pre-fix failure kept for the audit trail is documented in
// C:/Deepseek/审核交付/JJB-TF-MEM-03/A/rebound-owner/RETURN.md and logs/.

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// reboundSetUsageMiB is setUsage with the report's decimal MiB values (the fixture's data is
// the original report before/after footprint in MiB; it is a controlled decision input).
func reboundSetUsageMiB(host *memoryDirectorHostFixture, mib float64) {
	host.usage.Store(uint64(mib * (1 << 20)))
}

// reboundLogState records the complete scheduler-side state before a decision is asserted:
// pressure state, old idle cooldown and its remaining time, last release, queue flags, the
// actual DNS ledger (not a limit field), action counts and the planner's last decision with
// structured rejections. This is the RB02 diagnostic trail for the report timeline.
func reboundLogState(t *testing.T, host *memoryDirectorHostFixture, label string) {
	t.Helper()
	timer := host.adaptiveTimer
	now := *host.clock
	timer.access.Lock()
	state := timer.state
	triggered := state == pressureStateTriggered
	idleCooldown := timer.idleCooldownUntil
	lastRelease := timer.lastRelease
	directorIdleCooldown := timer.memoryDirectorIdleCooldown
	pending := timer.pendingReclaim != nil
	inFlight := timer.inFlightReclaim
	crisisInFlight := timer.crisisInFlight
	pressureInFlight := timer.pressureInFlight
	idleInFlight := timer.idleInFlight
	postCloseInFlight := timer.postCloseInFlight
	lastGoroutines := timer.lastGoroutines
	lastConnections := timer.lastConnections
	crisisBaselineValid := timer.memoryDirectorCrisisBaselineValid
	crisisBaselineUsage := timer.memoryDirectorCrisisBaselineUsage
	crisisLastUsage := timer.memoryDirectorCrisisLastUsage
	crisisCompleted := timer.memoryDirectorCrisisCompleted
	crisisCompletedSeq := timer.memoryDirectorCrisisCompletedSeq
	crisisRebound := timer.memoryDirectorCrisisRebound
	crisisCooldownUntil := timer.memoryDirectorCrisisCooldownUntil
	lastAppliedObservation := timer.lastAppliedObservation
	gate := timer.memoryDirectorCanOfferLocked(state, false, now)
	timer.access.Unlock()

	stats := host.router.MemoryCacheStats()
	_, candidateOK := memoryDirectorDNSCacheCandidate(stats, host.usage.Load(), timer.limitThresholds.trigger, 0)
	report := host.report(t)
	decision := report.LastDecision
	reboundLogf(t, "[%s] now=%s state=%s triggered=%t", label, now.Format(time.RFC3339Nano), state, triggered)
	reboundLogf(t, "[%s] idleCooldownUntil=%s remaining=%s lastRelease=%s releaseAge=%s memoryDirectorIdleCooldown=%s",
		label, idleCooldown.Format(time.RFC3339Nano), idleCooldown.Sub(now), lastRelease.Format(time.RFC3339Nano),
		now.Sub(lastRelease), directorIdleCooldown.Format(time.RFC3339Nano))
	reboundLogf(t, "[%s] gate=%t crisisBaselineValid=%t baseline=%d last=%d completed=%t completedSeq=%d lastAppliedObservation=%d rebound=%t crisisCooldownUntil=%s dnsCandidateDerivable=%t",
		label, gate, crisisBaselineValid, crisisBaselineUsage, crisisLastUsage, crisisCompleted, crisisCompletedSeq,
		lastAppliedObservation, crisisRebound, crisisCooldownUntil.Format(time.RFC3339Nano), candidateOK)
	reboundLogf(t, "[%s] queue: pending=%t inFlight=%s crisisInFlight=%t pressureInFlight=%t idleInFlight=%t postCloseInFlight=%t goroutines=%d connections=%d",
		label, pending, reclaimKindName(inFlight), crisisInFlight, pressureInFlight, idleInFlight, postCloseInFlight, lastGoroutines, lastConnections)
	reboundLogf(t, "[%s] dns: available=%t used=%d entries=%d limit=%d configured=%d policyGen=%d networkGen=%d exchanges=%d",
		label, stats.Available, stats.UsedBytes, stats.ExactEntries, stats.LimitBytes, stats.ConfiguredLimitBytes,
		stats.PolicyGeneration, stats.NetworkGeneration, host.transport.exchangeCount())
	reboundLogf(t, "[%s] actions=%d crisisActions=%d idleActions=%d lastDecision kind=%s seq=%d actionID=%s candidate=%s outcome=%s receiptApplied=%t credited=%d pendingActionID=%s",
		label, host.actions(), host.observer.snapshot(now).CrisisActions, host.observer.snapshot(now).IdleActions,
		decision.Kind, decision.Sequence, decision.ActionID, decision.Action.CandidateID, decision.Outcome,
		decision.ReceiptApplied, decision.CreditedBytes, decision.PendingActionID)
	reboundLogf(t, "[%s] decision reason=%q rejected=%d waitUntil=%s deadlineSignal=%s",
		label, decision.Reason, len(decision.Rejected), decision.WaitUntil.Format(time.RFC3339Nano), decision.DeadlineSignal)
	for index, rejected := range decision.Rejected {
		reboundLogf(t, "[%s] rejected[%d]: candidate=%s kind=%s reason=%s cooldownUntil=%s",
			label, index, rejected.CandidateID, rejected.Kind, rejected.Reason, rejected.CooldownUntil.Format(time.RFC3339Nano))
	}
}

func reboundLogf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Logf(format, args...)
}

func reboundEventNames(report memoryDirectorReport, actionID string) []string {
	var names []string
	for _, event := range memoryDirectorEventsFor(report, actionID) {
		names = append(names, event.Event)
	}
	return names
}

// TestMemoryDirectorCrisisReboundWithinFreshEvidenceWindow is the minimal RB02/RB03
// counterexample, driven through the unchanged MEM-02 real-DNS host fixture.
//
//	45 MiB first Critical edge -> the existing crisis pass really runs and completes;
//	+1s 41 MiB (post-reset valid sample, still Triggered, 5 connections);
//	+1s 46 MiB (the real report's +1s rebound), then 47/+7s and 48/+9s.
//
// No advance(31s): the old full-cooldown gate would keep the planner from ever receiving a
// DNS candidate for any of these new post-action samples. After the fix each new valid
// sample is offered to the same planner; its per-candidate condition key/cooldown/exhaustion
// still decides whether an action is allowed. The real owner ledger below the selection is
// the proof that this is an execution, not only a planner return value.
func TestMemoryDirectorCrisisReboundWithinFreshEvidenceWindow(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.True(t, initial.Available)
	require.Greater(t, initial.UsedBytes, int64(6<<20), "fixture must offer a real untried DNS cache beyond the trigger excess")
	require.Greater(t, initial.ExactEntries, 0)

	// ---- first Critical edge: the existing (unchanged) crisis pass runs -------------------
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	crisis := host.observer.snapshot(*host.clock)
	require.Equal(t, uint64(1), crisis.CrisisActions)
	require.Equal(t, uint64(1), crisis.Actions)
	require.True(t, timer.executorIdle())
	reboundLogState(t, host, "crisis-completed")
	timer.access.Lock()
	releasedAt := timer.lastRelease
	cooldownUntil := timer.idleCooldownUntil
	timer.access.Unlock()
	require.Equal(t, defaultIdleCooldown, cooldownUntil.Sub(releasedAt),
		"the old crisis finish sets the ordinary 30s idle cooldown this experiment must not skip")

	// ---- post-reset valid sample 41 at +1s: still Triggered, not yet offered ----------------
	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	reboundLogState(t, host, "post-reset-41")
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).Actions,
		"a single lower post-reset sample is not new worsening evidence for the director")

	// ---- 46 at +1s after the 41 sample (absolute +2s after the completed crisis) -------------
	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)
	host.pollStable()
	reboundLogState(t, host, "rebound-46")
	require.Equal(t, pressureStateTriggered, reboundTimerState(timer))
	require.True(t, host.clock.Before(cooldownUntil), "the test must stay strictly inside the old 30s idle cooldown")

	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind,
		"46 MiB after the completed crisis and a fresh 41 MiB post-action sample must offer the untried real DNS candidate without waiting out the ordinary idle cooldown")
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	require.Equal(t, memoryDirectorDNSCandidateID, decision.Action.CandidateID)
	require.Equal(t, memoryDirectorDNSOwner, decision.Action.Owner)
	require.NotZero(t, decision.ActionID)
	actionID := decision.ActionID

	// The selected action must really run on the single executor and call the real DNS owner.
	host.waitDirectorExecuted(t)
	afterTrim := host.router.MemoryCacheStats()
	reboundLogf(t, "[rebound-46] after owner trim: used=%d entries=%d limit=%d", afterTrim.UsedBytes, afterTrim.ExactEntries, afterTrim.LimitBytes)
	require.Less(t, afterTrim.UsedBytes, initial.UsedBytes,
		"the planner-selected DNS trim must actually evict bytes from the real cache ledger")
	require.Less(t, afterTrim.ExactEntries, initial.ExactEntries,
		"real DNS entries must be evicted, not only a limit field changed")
	afterReport := host.report(t)
	names := reboundEventNames(afterReport, actionID)
	reboundLogf(t, "[rebound-46] action events for %s: %v", actionID, names)
	require.Contains(t, names, "queued")
	require.Contains(t, names, "started")
	require.Contains(t, names, "completed")

	// The receipt and the fresh re-measure are separate from the selection.
	host.pollStable()
	afterReceipt := host.report(t).LastDecision
	reboundLogState(t, host, "after-receipt")
	require.True(t, afterReceipt.ReceiptApplied)
	require.Equal(t, actionID, afterReceipt.Receipt.ActionID)
	require.NotNil(t, afterReceipt.Retest)
	require.Equal(t, actionID, afterReceipt.Retest.ActionID)
	require.Equal(t, uint64(initial.UsedBytes-afterTrim.UsedBytes), afterReceipt.CreditedBytes,
		"only the owner's actual evicted bytes are credited")

	// The credited positive release is a NEW real object change: the planner's existing
	// reopenAfterPositiveReleaseLocked path may continue with the changed declaration while the
	// same crisis-episode evidence is still true. The second trim must also really run.
	require.Equal(t, MemoryDirectorDecisionAction, afterReceipt.Kind,
		"a positive release with a changed real DNS declaration must use the planner's existing continuation")
	require.NotEqual(t, actionID, afterReceipt.ActionID, "a new acceptance must use a fresh ActionID")
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, afterReceipt.Action.Kind)
	host.waitDirectorExecuted(t)
	host.pollStable()
	reboundLogState(t, host, "after-continuation-receipt")
	finalDecision := host.report(t).LastDecision
	require.True(t, finalDecision.ReceiptApplied)
	require.Equal(t, afterReceipt.ActionID, finalDecision.Receipt.ActionID)
	require.Equal(t, uint64(initial.UsedBytes), finalDecision.CreditedBytes)
	require.Equal(t, MemoryDirectorDecisionStop, finalDecision.Kind)
	require.Contains(t, finalDecision.Reason, "no candidate offered")

	afterAll := host.router.MemoryCacheStats()
	reboundLogf(t, "[drained] used=%d entries=%d limit=%d", afterAll.UsedBytes, afterAll.ExactEntries, afterAll.LimitBytes)
	require.Zero(t, afterAll.UsedBytes, "the real DNS ledger is drained by the two owner-confirmed actions")
	require.Zero(t, afterAll.ExactEntries)

	// All of this happened within the old ordinary idle cooldown: the gate was not opened by
	// time passing, it was opened only by the real post-action evidence and planner eligibility.
	require.True(t, host.clock.Before(cooldownUntil), "the whole sequence must remain inside the old 30s idle cooldown")
}

func reboundTimerState(timer *adaptiveTimer) pressureState {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.state
}

// reboundLogGate records the gate inputs immediately BEFORE the next poll. The post-poll
// diagnostic above intentionally sees the queued action (pending=true makes its gate value
// false); this pre-poll row is the causal "would the gate offer the candidate now?" value.
func reboundLogGate(t *testing.T, host *memoryDirectorHostFixture, label string) {
	t.Helper()
	timer := host.adaptiveTimer
	now := *host.clock
	timer.access.Lock()
	state := timer.state
	gate := timer.memoryDirectorCanOfferLocked(state, false, now)
	baseline := timer.memoryDirectorCrisisBaselineUsage
	last := timer.memoryDirectorCrisisLastUsage
	completed := timer.memoryDirectorCrisisCompleted
	rebound := timer.memoryDirectorCrisisRebound
	cooldown := timer.idleCooldownUntil
	timer.access.Unlock()
	stats := host.router.MemoryCacheStats()
	_, candidateOK := memoryDirectorDNSCacheCandidate(stats, host.usage.Load(), timer.limitThresholds.trigger, 0)
	reboundLogf(t, "[%s] PRE-POLL now=%s state=%s gate=%t baseline=%d last=%d completed=%t rebound=%t idleCooldownUntil=%s candidateDerivable=%t",
		label, now.Format(time.RFC3339Nano), state, gate, baseline, last, completed, rebound,
		cooldown.Format(time.RFC3339Nano), candidateOK)
}

// TestMemoryDirectorCrisisReboundReportFrequencyCases feeds the four report before/after and
// near-30s timeline samples as separate controlled inputs, using the real DNS host fixture:
//
//	report before -> first Critical edge (existing crisis pass, completed);
//	report after  -> first valid post-reset sample (still Triggered, lower);
//	report new    -> at the report's time offset, a substantive rebound sample.
//
// The reference clocks are relative to the crisis completion in this HOST fixture; they are
// not claimed as new-version device cooldown remainders (task book §1.2). Every case must
// remain strictly inside the old 30s idle cooldown and still reach the real DNS owner.
func TestMemoryDirectorCrisisReboundReportFrequencyCases(t *testing.T) {
	cases := []struct {
		name    string
		before  float64
		after   float64
		rebound float64
		offset  time.Duration
	}{
		{"20-01-55 45.41-44.33-48.42 at +1s", 45.41, 44.33, 48.42, time.Second},
		{"10-45-13 45.0-42.3-46.41 at +9s", 45.0, 42.3, 46.41, 9 * time.Second},
		{"12-28-50 45.06-39.08-45.28 at +7s", 45.06, 39.08, 45.28, 7 * time.Second},
		{"10-45-13 45.05-36.81-45.03 at +8s", 45.05, 36.81, 45.03, 8 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			initial := host.router.MemoryCacheStats()
			require.Greater(t, initial.UsedBytes, int64(6<<20))
			require.Greater(t, initial.ExactEntries, 0)

			reboundSetUsageMiB(host, tc.before)
			host.pollStable()
			waitForReclaimActions(t, timer, host.observer, host.clock, 1)
			require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
			require.True(t, timer.executorIdle())
			timer.access.Lock()
			cooldownUntil := timer.idleCooldownUntil
			timer.access.Unlock()
			require.Equal(t, nowPlus(host.clock, defaultIdleCooldown), cooldownUntil)

			// report after sample: a fresh valid post-reset measurement, at +100ms (inside the
			// 1s release interval too), strictly lower than the crisis trigger.
			host.advance(100 * time.Millisecond)
			reboundSetUsageMiB(host, tc.after)
			host.pollStable()
			reboundLogState(t, host, tc.name+"/after-sample")
			require.Equal(t, pressureStateTriggered, reboundTimerState(timer),
				"all four report after-samples are at/above the 35 MiB crisis exit line in the current policy")
			require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
				"the lower after-sample is not new worsening evidence")
			require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions,
				"no second crisis/reset in the same episode")

			// report timeline sample at the stated offset from the reset/completion time.
			host.advance(tc.offset - 100*time.Millisecond)
			require.True(t, host.clock.Before(cooldownUntil), "must stay strictly inside the old 30s idle cooldown")
			reboundSetUsageMiB(host, tc.rebound)
			reboundLogGate(t, host, tc.name+"/rebound")
			host.pollStable()
			reboundLogState(t, host, tc.name+"/rebound")
			decision := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, decision.Kind,
				"the new substantive post-crisis measurement must reach the planner without the old cooldown wait")
			require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
			require.Equal(t, memoryDirectorDNSOwner, decision.Action.Owner)
			actionID := decision.ActionID

			host.waitDirectorExecuted(t)
			done := host.router.MemoryCacheStats()
			reboundLogf(t, "[%s/rebound] owner result used=%d->%d entries=%d->%d cost-relevant limit=%d->%d",
				tc.name, initial.UsedBytes, done.UsedBytes, initial.ExactEntries, done.ExactEntries, initial.LimitBytes, done.LimitBytes)
			require.Less(t, done.UsedBytes, initial.UsedBytes)
			require.Less(t, done.ExactEntries, initial.ExactEntries)
			names := reboundEventNames(host.report(t), actionID)
			require.Contains(t, names, "queued")
			require.Contains(t, names, "started")
			require.Contains(t, names, "completed")

			// The receipt is a separate decision and the clock has not reached the old cooldown.
			host.pollStable()
			receiptDecision := host.report(t).LastDecision
			reboundLogState(t, host, tc.name+"/receipt")
			require.True(t, receiptDecision.ReceiptApplied)
			require.Equal(t, actionID, receiptDecision.Receipt.ActionID)
			require.Greater(t, receiptDecision.CreditedBytes, uint64(0))
			require.True(t, host.clock.Before(cooldownUntil))
		})
	}
}

func nowPlus(clock *time.Time, duration time.Duration) time.Time {
	return clock.Add(duration)
}

// TestMemoryDirectorCrisisReboundSequentialReportSchedule follows the exact host schedule
// 41 (post-reset) -> +1s 46 -> +7s 47 -> +9s 48 with 5 live connections, without any advance(31s).
// It records that the first rebound leads to real DNS owner actions and that later samples
// either continue from the real receipt or end with the explicit no-candidate stop. It does
// not reset the cooldown to make anything fit.
func TestMemoryDirectorCrisisReboundSequentialReportSchedule(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))
	require.Greater(t, initial.ExactEntries, 0)

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
	timer.access.Lock()
	cooldownUntil := timer.idleCooldownUntil
	timer.access.Unlock()

	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()
	reboundLogState(t, host, "schedule/41")
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)

	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)
	reboundLogGate(t, host, "schedule/46-at+2s")
	host.pollStable()
	reboundLogState(t, host, "schedule/46-at+2s")
	first := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	firstID := first.ActionID
	host.waitDirectorExecuted(t)
	after46 := host.router.MemoryCacheStats()
	require.Less(t, after46.UsedBytes, initial.UsedBytes)

	host.advance(6 * time.Second) // absolute +8s from crisis completion = +7s after the 41 sample
	reboundSetUsageMiB(host, 47.0)
	reboundLogGate(t, host, "schedule/47-at+8s")
	host.pollStable()
	reboundLogState(t, host, "schedule/47-at+8s")
	at47 := host.report(t).LastDecision
	require.True(t, at47.ReceiptApplied)
	require.Equal(t, firstID, at47.Receipt.ActionID)
	if at47.Kind == MemoryDirectorDecisionAction {
		require.Equal(t, MemoryDirectorKindDNSCacheTrim, at47.Action.Kind)
		require.NotEqual(t, firstID, at47.ActionID, "the continuation uses a fresh ActionID")
		host.waitDirectorExecuted(t)
	}
	after47 := host.router.MemoryCacheStats()
	require.Less(t, after47.UsedBytes, after46.UsedBytes)

	host.advance(2 * time.Second) // absolute +10s = +9s after the 41 sample
	reboundSetUsageMiB(host, 48.0)
	reboundLogGate(t, host, "schedule/48-at+10s")
	host.pollStable()
	reboundLogState(t, host, "schedule/48-at+10s")
	at48 := host.report(t).LastDecision
	require.True(t, at48.ReceiptApplied)
	require.Equal(t, MemoryDirectorDecisionStop, at48.Kind,
		"with the real DNS ledger drained by the credited owner actions, no candidate remains; the director stops")
	require.Contains(t, at48.Reason, "no candidate offered")

	after48 := host.router.MemoryCacheStats()
	require.Zero(t, after48.UsedBytes)
	require.Zero(t, after48.ExactEntries)
	require.True(t, host.clock.Before(cooldownUntil),
		"the entire 41 -> 46 -> 47 -> 48 schedule stays inside the old 30s idle cooldown")
}

// TestMemoryDirectorCrisisCooldownStillBlocksWithoutSubstantiveNewEvidence is the reverse
// direction of the fix. After a completed crisis, simply waiting inside the old 30s cooldown,
// re-reading the same high sample, or adding 1-byte/sub-floor noise must NOT offer the
// director candidate. The same applies to a "stable 48"-style plateau: the baseline is the
// measured sample that submitted the crisis, so remaining exactly at 46 never reaches the
// existing 512 KiB substantive-change floor. Only at baseline+floor does the new evidence
// open the planner, and even then the same real owner/executor/receipt path is required.
func TestMemoryDirectorCrisisCooldownStillBlocksWithoutSubstantiveNewEvidence(t *testing.T) {
	for _, baselineMiB := range []float64{45.0, 46.0} {
		t.Run(fmt.Sprintf("baseline-%.0fMiB", baselineMiB), func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			initial := host.router.MemoryCacheStats()
			require.Greater(t, initial.UsedBytes, int64(6<<20))
			reboundSetUsageMiB(host, baselineMiB)
			host.pollStable()
			waitForReclaimActions(t, timer, host.observer, host.clock, 1)
			require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
			timer.access.Lock()
			cooldownUntil := timer.idleCooldownUntil
			timer.access.Unlock()
			baseBytes := uint64(baselineMiB * (1 << 20))

			checkBlocked := func(label string, usage uint64) {
				t.Helper()
				host.advance(time.Second)
				require.True(t, host.clock.Before(cooldownUntil))
				host.usage.Store(usage)
				reboundLogGate(t, host, label)
				host.pollStable()
				reboundLogState(t, host, label)
				require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
					"%s must not be treated as new substantive evidence", label)
				require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes,
					"%s must not call the DNS owner", label)
				require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).CrisisActions)
			}
			checkBlocked("same-footprint", baseBytes)
			checkBlocked("one-byte-drift", baseBytes+1)
			checkBlocked("one-hundred-KiB-drift", baseBytes+100*1024)
			checkBlocked("just-below-512KiB-floor", baseBytes+defaultIdleBenefitFloor-1)

			// At exactly the existing substantive floor the new sample is valid evidence.
			host.advance(time.Second)
			require.True(t, host.clock.Before(cooldownUntil))
			host.usage.Store(baseBytes + defaultIdleBenefitFloor)
			reboundLogGate(t, host, "at-floor")
			host.pollStable()
			reboundLogState(t, host, "at-floor")
			decision := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, decision.Kind,
				"the existing idle-benefit floor is the substantive-change boundary")
			require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
			host.waitDirectorExecuted(t)
			require.Less(t, host.router.MemoryCacheStats().UsedBytes, initial.UsedBytes)
		})
	}
}
