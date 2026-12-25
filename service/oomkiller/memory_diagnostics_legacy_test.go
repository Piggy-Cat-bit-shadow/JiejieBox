package oomkiller

// JJB-MEM-DIAG-04 / A1 / gate-lane: first discriminating experiment (negative control).
//
// These tests run BEFORE the memory-diagnostics interface is implemented and remain valid
// afterwards: they only inspect the LEGACY observable contract (MemoryDirectorDecision and
// reclaimObserver/reclaimActionRecord). Each pair is a deliberately produced pair of different
// real executions that leaves exactly the same legacy record. That is the missing-evidence
// counterexample the new diagnostics must answer, without changing any legacy field.
//
// All numbers are synthetic controlled inputs (45/41/46 MiB, 5 connections, 0/512 KiB free
// spans); the timer, planner, reclaim queue and real DNS cache fixture are the existing ones.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// legacyDecisionSummary is the subset of the legacy decision a report reader can actually see.
type legacyDecisionSummary struct {
	Kind             string
	Reason           string
	Rejected         int
	ActionID         string
	Outcome          string
	ReceiptApplied   bool
	PendingActionID  string
	DeadlineSignal   string
	WaitUntilIsZero  bool
	Retest           bool
	LateReceiptCount int
	IgnoredReceipts  int
}

// summarizeLegacyDecision deliberately excludes the cumulative CreditedBytes: that is historical
// credit from earlier real receipts (0 in the interval scenario, 7,110,120 after the drained DNS
// trim in the cooldown scenario), not a statement about which gate blocked this observation.
func summarizeLegacyDecision(decision MemoryDirectorDecision) legacyDecisionSummary {
	return legacyDecisionSummary{
		Kind:             decision.Kind.String(),
		Reason:           decision.Reason,
		Rejected:         len(decision.Rejected),
		ActionID:         decision.ActionID,
		Outcome:          string(decision.Outcome),
		ReceiptApplied:   decision.ReceiptApplied,
		PendingActionID:  decision.PendingActionID,
		DeadlineSignal:   string(decision.DeadlineSignal),
		WaitUntilIsZero:  decision.WaitUntil.IsZero(),
		Retest:           decision.Retest != nil,
		LateReceiptCount: len(decision.LateReceipts),
		IgnoredReceipts:  decision.IgnoredReceipts,
	}
}

func logLegacyDecision(t *testing.T, label string, decision MemoryDirectorDecision) {
	t.Helper()
	summary := summarizeLegacyDecision(decision)
	encoded, err := json.Marshal(summary)
	require.NoError(t, err)
	t.Logf("[legacy-gate/%s] %s", label, encoded)
}

// TestMemoryDiagnosticsLegacyGateReasonCollapsesIntervalAndCooldown reproduces the report
// shape 45 -> 41 -> 46 MiB with 5 connections and shows that the legacy MemoryDirectorDecision
// gives the SAME record when candidate construction is stopped by the shortest release interval
// and when it is stopped by the ordinary idle cooldown. The director gate is a single boolean:
// both are "no candidate offered at footprint X, level critical".
//
// The difference is real: the first case is only 100 ms after the completed crisis pass (inside
// the 1 s release interval), the second has already consumed the one-shot rebound evidence with a
// real DNS trim + receipt and is blocked by the 30 s cooldown. The legacy record exposes neither
// the interval, the cooldown, nor which check actually hit.
func TestMemoryDiagnosticsLegacyGateReasonCollapsesIntervalAndCooldown(t *testing.T) {
	// ---- (a) blocked by the shortest release interval: 45 -> 46 at +100 ms ----------------
	intervalHost := newMemoryDirectorHostFixture(t, 120)
	intervalTimer := intervalHost.adaptiveTimer
	intervalHost.pollStable() // 45 MiB Critical edge -> existing crisis pass
	waitForReclaimActions(t, intervalTimer, intervalHost.observer, intervalHost.clock, 1)
	require.Equal(t, uint64(1), intervalHost.observer.snapshot(*intervalHost.clock).CrisisActions)
	intervalHost.advance(100 * time.Millisecond)
	reboundSetUsageMiB(intervalHost, 46)
	intervalHost.pollStable()
	intervalDecision := intervalHost.report(t).LastDecision
	logLegacyDecision(t, "interval-100ms", intervalDecision)
	require.Equal(t, MemoryDirectorDecisionStop, intervalDecision.Kind)
	require.Contains(t, intervalDecision.Reason, "no candidate offered")
	require.Empty(t, intervalDecision.Rejected)
	intervalTimer.access.Lock()
	intervalCooldownUntil := intervalTimer.idleCooldownUntil
	intervalLastRelease := intervalTimer.lastRelease
	intervalTimer.access.Unlock()
	t.Logf("[legacy-gate/interval] now=%s lastRelease=%s elapsed=%s idleCooldownUntil=%s",
		intervalHost.clock.Format(time.RFC3339Nano), intervalLastRelease.Format(time.RFC3339Nano),
		intervalHost.clock.Sub(intervalLastRelease), intervalCooldownUntil.Format(time.RFC3339Nano))
	require.Less(t, intervalHost.clock.Sub(intervalLastRelease), defaultReleaseInterval,
		"this scenario must really be inside the shortest release interval")

	// ---- (b) blocked by the ordinary cooldown: 45 -> 46 at +2 s ------------------------
	// At +2 s the release interval is over; the fresh 46 MiB sample opens the one-shot crisis
	// rebound exception and the real DNS trim runs. After its receipt is consumed the same
	// 46 MiB sample no longer has the exception and the ordinary 30 s cooldown is the blocker.
	cooldownHost := newMemoryDirectorHostFixture(t, 120)
	cooldownTimer := cooldownHost.adaptiveTimer
	cooldownHost.pollStable()
	waitForReclaimActions(t, cooldownTimer, cooldownHost.observer, cooldownHost.clock, 1)
	cooldownHost.advance(2 * time.Second)
	reboundSetUsageMiB(cooldownHost, 46)
	cooldownHost.pollStable()
	first := cooldownHost.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind,
		"the +2 s fresh 46 MiB sample must pass the release interval and use the real rebound exception")
	// Drain the real DNS ledger and consume the one-shot latch through its real receipts.
	for index := 0; index < 2; index++ {
		cooldownHost.waitDirectorExecuted(t)
		cooldownHost.pollStable()
	}
	last := cooldownHost.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionStop, last.Kind, "the real ledger is drained")
	cooldownTimer.access.Lock()
	latch := cooldownTimer.memoryDirectorCrisisRebound
	cooldownTimer.access.Unlock()
	require.False(t, latch, "the owner-called receipt must have consumed the one-shot rebound evidence")
	// Same 46 MiB / 5 connections: now the legacy gate allows no candidate again.
	cooldownHost.pollStable()
	cooldownDecision := cooldownHost.report(t).LastDecision
	logLegacyDecision(t, "cooldown-2s", cooldownDecision)
	cooldownTimer.access.Lock()
	cooldownCooldownUntil := cooldownTimer.idleCooldownUntil
	cooldownLastRelease := cooldownTimer.lastRelease
	cooldownTimer.access.Unlock()
	t.Logf("[legacy-gate/cooldown] now=%s lastRelease=%s elapsed=%s idleCooldownUntil=%s",
		cooldownHost.clock.Format(time.RFC3339Nano), cooldownLastRelease.Format(time.RFC3339Nano),
		cooldownHost.clock.Sub(cooldownLastRelease), cooldownCooldownUntil.Format(time.RFC3339Nano))
	require.True(t, cooldownHost.clock.Before(cooldownCooldownUntil),
		"this scenario must really be inside the ordinary idle cooldown")

	// The legacy records are byte-identical in every policy-relevant field. A report reader
	// cannot tell the 100 ms interval block from the 30 s cooldown block, nor see which gate
	// condition was evaluated before the first blocker.
	require.Equal(t, summarizeLegacyDecision(intervalDecision), summarizeLegacyDecision(cooldownDecision))
	t.Logf("[legacy-gate/collapse] both legacy decisions serialize identically: %s", cooldownDecision.Reason)
}

// legacyLayeredRecord is the legacy reclaimActionRecord as a report reader sees it.
type legacyLayeredRecord struct {
	Kind                string
	Stage               string
	BeforeBytes         uint64
	AfterBytes          uint64
	GainBytes           uint64
	CacheEntriesRemoved int
	CacheEntriesKnown   bool
	LowYield            bool
	Mode                string
	GCTrigger           string
	GCMode              string
	ActionID            string
	Source              string
}

func summarizeLegacyReclaim(record reclaimActionRecord) legacyLayeredRecord {
	return legacyLayeredRecord{
		Kind: record.Kind, Stage: record.Stage, BeforeBytes: record.BeforeBytes,
		AfterBytes: record.AfterBytes, GainBytes: record.GainBytes,
		CacheEntriesRemoved: record.CacheEntriesRemoved, CacheEntriesKnown: record.CacheEntriesKnown,
		LowYield: record.LowYield, Mode: record.Mode, GCTrigger: record.GCTrigger,
		GCMode: record.GCMode, ActionID: record.ActionID, Source: record.Source,
	}
}

// TestMemoryDiagnosticsLegacyLayeredStageCollapsesStopAndGateFalse runs the same real
// L1/L2 ladder twice. One pass is the ordinary idle request and stops after L2 because the
// measured gain reached the benefit floor. The other is the thorough pass that must continue to
// L3, where the runtime gate (usage below the armed line, zero reclaimable free spans) refuses the
// collection. The legacy record is the same "pools" record for both: the final layer name cannot
// say whether L3 was never evaluated or was evaluated and said no.
func TestMemoryDiagnosticsLegacyLayeredStageCollapsesStopAndGateFalse(t *testing.T) {
	cacheAndPools := func(fixture *layeredTimer) {
		fixture.adaptiveTimer.trimCaches = func(context.Context) int {
			fixture.note("cache")
			return 0
		}
		fixture.adaptiveTimer.trimMemory = func(context.Context) {
			fixture.note("pools")
			fixture.setUsage(30)
		}
		fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
		fixture.setUsage(33)
	}

	// ---- ordinary pass: L1 -> L2, stops at the floor; L3 is never evaluated -------------
	ordinary, ordinaryObserver, ordinaryClock := newObservedTimer(t)
	cacheAndPools(ordinary)
	ordinary.release()

	// ---- thorough pass: the same L1 -> L2 gain does not stop; L3 is evaluated and refuses --
	thorough, thoroughObserver, thoroughClock := newObservedTimer(t)
	cacheAndPools(thorough)
	thorough.adaptiveTimer.runIdleReclaim(&reclaimRequest{
		kind: reclaimIdle, sample: idleSample(33), connections: 10, thorough: true,
	})

	ordinaryRecord := ordinaryObserver.snapshot(*ordinaryClock).Recent
	thoroughRecord := thoroughObserver.snapshot(*thoroughClock).Recent
	require.Len(t, ordinaryRecord, 1)
	require.Len(t, thoroughRecord, 1)
	ordinaryLegacy := summarizeLegacyReclaim(ordinaryRecord[0])
	thoroughLegacy := summarizeLegacyReclaim(thoroughRecord[0])
	encoded, err := json.Marshal(ordinaryLegacy)
	require.NoError(t, err)
	t.Logf("[legacy-layered/ordinary] %s", encoded)
	encoded, err = json.Marshal(thoroughLegacy)
	require.NoError(t, err)
	t.Logf("[legacy-layered/thorough] %s", encoded)
	require.Equal(t, ordinaryLegacy, thoroughLegacy,
		"legacy record cannot tell 'stopped at floor before L3' from 'L3 gate evaluated and refused'")
	require.Equal(t, []string{"cache", "pools"}, ordinary.recordedOrder())
	require.Equal(t, []string{"cache", "pools"}, thorough.recordedOrder())
}

// pressureRecordSummary is the legacy record for one pressure pass.
type pressureRecordSummary = legacyLayeredRecord

// TestMemoryDiagnosticsLegacyPressureGateReasonCollapsesOnSuppression constructs two real
// suppressed pressure passes whose runtime ledger reasons differ:
//
//	A: the runtime reclaimable reading is below the 512 KiB floor;
//	B: the reading is at the floor but no NEW bytes appeared above the already-consumed
//	   high-water (delta 0), so the bounded retry gate still refuses.
//
// Both leave the identical legacy "cache (gc suppressed: no-yield)" record: the legacy shape has
// no field for the free reading, the consumed high-water, the strike count, the missing-retry
// budget or which branch of shouldForcePressureGC returned false.
func TestMemoryDiagnosticsLegacyPressureGateReasonCollapsesOnSuppression(t *testing.T) {
	drive := func(t *testing.T, runtimeReclaimable uint64) legacyLayeredRecord {
		host, timer, forced := newPressureGCGateProbe(t)
		timer.access.Lock()
		timer.runtimeReclaimable = func() uint64 { return runtimeReclaimable }
		timer.access.Unlock()
		// Two notifications: the first emergency is allowed (and yields nothing), the second
		// reaches the limited gate and is suppressed. Both runs have the same actions and clock.
		pressureGCNotifyAndWait(t, host, timer)
		pressureGCNotifyAndWait(t, host, timer)
		snapshot := host.observer.snapshot(*host.clock)
		require.Len(t, snapshot.Recent, 3, "initial crisis + two pressure passes")
		record := snapshot.Recent[2]
		require.Equal(t, reclaimActionKindPressure, record.Kind)
		require.Contains(t, record.Stage, "gc suppressed", "this experiment is about the suppressed gate")
		strikes, _, _ := pressureGCNumbers(timer)
		require.EqualValues(t, 1, strikes)
		t.Logf("[legacy-pressure] runtimeReclaimable=%d forced=%d record=%+v", runtimeReclaimable, forced.Load(), record)
		return summarizeLegacyReclaim(record)
	}

	belowFloor := drive(t, 0)
	notNewAboveConsumed := drive(t, defaultIdleBenefitFloor)
	require.Equal(t, belowFloor, notNewAboveConsumed,
		"the legacy record cannot tell 'below floor' from 'at floor but no new bytes above consumed'")
	encoded, err := json.Marshal(belowFloor)
	require.NoError(t, err)
	t.Logf("[legacy-pressure/collapse] both legacy records serialize identically: %s", encoded)
}
