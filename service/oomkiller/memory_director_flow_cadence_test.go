package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func b225RejectedCandidate(t *testing.T, decision MemoryDirectorDecision, candidateID string) MemoryDirectorRejectedCandidate {
	t.Helper()
	for _, rejected := range decision.Rejected {
		if rejected.CandidateID == candidateID {
			return rejected
		}
	}
	t.Fatalf("candidate %q was not rejected; decision=%s reason=%s", candidateID, decision.Kind, decision.Reason)
	return MemoryDirectorRejectedCandidate{}
}

// b225ApplyAcceptedFlowRetire drives one accepted Flow retirement through a receipt.
// The caller supplies the planner so each scenario can keep a copy of its post-receipt state.
func b225ApplyAcceptedFlowRetire(t *testing.T, planner *MemoryDirectorPlanner, flow MemoryDirectorCandidate, base time.Time, wait MemoryDirectorWaitKind) (receiptAt, cadenceUntil time.Time) {
	t.Helper()
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	action := planner.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
	require.Equal(t, MemoryDirectorKindRetireFlow, action.Action.Kind)

	receiptAt = base.Add(time.Second)
	receipt := mdTestReceipt(action.Action, true, 0, wait)
	receipt.ObjectRetired = true
	receipt.PagesReturnedKnown = false
	applied := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{receipt})
	require.True(t, applied.ReceiptApplied, applied.Reason)
	if wait == MemoryDirectorWaitReleasePending {
		require.Equal(t, MemoryDirectorOutcomeReleaseWait, applied.Outcome)
	} else {
		require.Equal(t, MemoryDirectorOutcomePagesPending, applied.Outcome)
	}
	require.Equal(t, MemoryDirectorDecisionWait, applied.Kind)
	require.Equal(t, MemoryDirectorSignalSettle, applied.DeadlineSignal)
	require.Equal(t, receiptAt.Add(planner.Config.SettleWindow), applied.WaitUntil)
	cadenceUntil = receiptAt.Add(planner.Config.FlowRetireInterval)
	require.Equal(t, cadenceUntil, planner.flowRetireNotBefore)
	return
}

func TestMemoryDirectorFlowRetireIntervalDefaultsAndOverride(t *testing.T) {
	defaults := MemoryDirectorConfig{}.normalized()
	require.Equal(t, 2*time.Second, defaults.SettleWindow)
	require.Equal(t, 15*time.Second, defaults.FlowRetireInterval)

	custom := MemoryDirectorConfig{FlowRetireInterval: 7 * time.Second}.normalized()
	require.Equal(t, 2*time.Second, custom.SettleWindow)
	require.Equal(t, 7*time.Second, custom.FlowRetireInterval)

	negative := MemoryDirectorConfig{FlowRetireInterval: -time.Second}.normalized()
	require.Equal(t, 15*time.Second, negative.FlowRetireInterval)
}

func TestMemoryDirectorFlowRetireCadenceOnlyBlocksFlows(t *testing.T) {
	base := time.Unix(1800020000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	flowA := mdTestCandidate("route-flow:9001:101:1", MemoryDirectorKindRetireFlow, 1, 3)
	flowB := mdTestCandidate("route-flow:9001:102:1", MemoryDirectorKindRetireFlow, 1, 3)
	dns := mdTestCandidate("dns-memory-cache", MemoryDirectorKindDNSCacheTrim, 1, 4)
	tun := mdTestCandidate("tun-pool", MemoryDirectorKindTUNPoolTrim, 1, 4)

	receiptAt, cadenceUntil := b225ApplyAcceptedFlowRetire(t, &planner, flowA, base, MemoryDirectorWaitReleasePending)
	settleUntil := receiptAt.Add(planner.Config.SettleWindow)

	// The ordinary global settlement window still blocks every kind for two seconds.
	inside := planner.Next(mdTestObs(receiptAt.Add(time.Second), 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{flowB, dns}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, inside.Kind)
	require.Equal(t, MemoryDirectorSignalSettle, inside.DeadlineSignal)
	require.True(t, inside.WaitUntil.Equal(settleUntil))
	require.Zero(t, inside.Action.Kind, "settlement wait must not carry a newly selected action")

	// Keep the post-receipt state to test the flow-only cadence boundary below;
	// the main planner now proves a non-Flow candidate can be selected immediately
	// after the two-second global settlement expires.
	flowOnly := planner
	tunPlanner := planner
	afterSettle := planner.Next(mdTestObs(settleUntil, 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{flowA, flowB, dns}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, afterSettle.Kind, afterSettle.Reason)
	require.Equal(t, dns.ID, afterSettle.Action.CandidateID)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, afterSettle.Action.Kind)
	for _, flow := range []MemoryDirectorCandidate{flowA, flowB} {
		rejected := b225RejectedCandidate(t, afterSettle, flow.ID)
		require.Equal(t, "flow-retire-cadence", rejected.Reason)
		require.True(t, rejected.CooldownUntil.Equal(cadenceUntil))
	}
	afterSettleTun := tunPlanner.Next(mdTestObs(settleUntil.Add(time.Millisecond), 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{flowB, tun}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, afterSettleTun.Kind, afterSettleTun.Reason)
	require.Equal(t, tun.ID, afterSettleTun.Action.CandidateID, "TUN remains selectable during a Flow-only hold")
	require.Equal(t, "flow-retire-cadence", b225RejectedCandidate(t, afterSettleTun, flowB.ID).Reason)

	// With only Flow candidates, the cadence is an explicit wait/rejection until 15s,
	// not the old two-second settle and not a permanent Stop.
	near := flowOnly.Next(mdTestObs(cadenceUntil.Add(-time.Nanosecond), 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{flowB}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, near.Kind, near.Reason)
	require.Equal(t, MemoryDirectorSignalCooldown, near.DeadlineSignal)
	require.True(t, near.WaitUntil.Equal(cadenceUntil))
	require.Contains(t, near.Reason, "flow-retire-cadence=1")
	rejected := b225RejectedCandidate(t, near, flowB.ID)
	require.Equal(t, "flow-retire-cadence", rejected.Reason)
	require.True(t, rejected.CooldownUntil.Equal(cadenceUntil))

	// At the cadence deadline a Flow candidate is selectable again.
	atCadence := flowOnly.Next(mdTestObs(cadenceUntil, 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{flowB}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, atCadence.Kind, atCadence.Reason)
	require.Equal(t, flowB.ID, atCadence.Action.CandidateID)
	require.Equal(t, MemoryDirectorKindRetireFlow, atCadence.Action.Kind)
}

func TestMemoryDirectorFlowRetireCadenceAnchorsToAcceptedAt(t *testing.T) {
	base := time.Unix(1800020500, 0).UTC()
	planner := MemoryDirectorPlanner{}
	flow := mdTestCandidate("route-flow:9001:151:1", MemoryDirectorKindRetireFlow, 1, 3)
	next := mdTestCandidate("route-flow:9001:152:1", MemoryDirectorKindRetireFlow, 1, 3)
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	action := planner.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)

	acceptedAt := base.Add(time.Second)
	receipt := mdTestReceipt(action.Action, true, 0, MemoryDirectorWaitReleasePending)
	receipt.ObjectRetired = true
	receipt.PagesReturnedKnown = false
	receipt.ReceivedAt = acceptedAt
	// The receipt was accepted at +1s but is first consumed at +5s. The cadence
	// deadline must remain acceptance+15s, not consumption+15s.
	consumedAt := acceptedAt.Add(4 * time.Second)
	applied := planner.Next(obs.Later(5*time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{receipt})
	require.True(t, applied.ReceiptApplied, applied.Reason)
	cadenceUntil := acceptedAt.Add(memoryDirectorDefaultFlowRetireInterval)
	require.True(t, planner.flowRetireNotBefore.Equal(cadenceUntil))
	require.True(t, applied.WaitUntil.Equal(consumedAt.Add(memoryDirectorDefaultSettleWindow)))

	blocked := planner.Next(mdTestObs(cadenceUntil.Add(-time.Nanosecond), 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{next}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, blocked.Kind, blocked.Reason)
	require.True(t, blocked.WaitUntil.Equal(cadenceUntil))
	require.Equal(t, "flow-retire-cadence", b225RejectedCandidate(t, blocked, next.ID).Reason)
	allowed := planner.Next(mdTestObs(cadenceUntil, 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{next}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, allowed.Kind, allowed.Reason)
	require.Equal(t, next.ID, allowed.Action.CandidateID)
}

func TestMemoryDirectorNonFlowPagePendingStillUsesTwoSecondSettle(t *testing.T) {
	base := time.Unix(1800021000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	dns := mdTestCandidate("dns-memory-cache", MemoryDirectorKindDNSCacheTrim, 1, 4)
	pool := mdTestCandidate("pool-b", MemoryDirectorKindPoolTrim, 1, 4)
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)

	action := planner.Next(obs, []MemoryDirectorCandidate{dns}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
	receiptAt := base.Add(time.Second)
	pages := mdTestReceipt(action.Action, true, 0, MemoryDirectorWaitNone)
	pages.ObjectRetired = true
	pages.PagesReturnedKnown = false
	wait := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{dns}, []MemoryDirectorReceipt{pages})
	require.True(t, wait.ReceiptApplied, wait.Reason)
	require.Equal(t, MemoryDirectorOutcomePagesPending, wait.Outcome)
	require.True(t, wait.WaitUntil.Equal(receiptAt.Add(memoryDirectorDefaultSettleWindow)))
	require.True(t, planner.flowRetireNotBefore.IsZero(), "a non-Flow page-pending receipt must not start the Flow cadence")

	afterSettle := planner.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{dns, pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, afterSettle.Kind, afterSettle.Reason)
	require.Equal(t, pool.ID, afterSettle.Action.CandidateID)
}

func TestMemoryDirectorFlowRetireCustomIntervalAndPagePending(t *testing.T) {
	base := time.Unix(1800022000, 0).UTC()
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{FlowRetireInterval: 5 * time.Second}}
	flow := mdTestCandidate("route-flow:9001:201:1", MemoryDirectorKindRetireFlow, 1, 3)
	other := mdTestCandidate("route-flow:9001:202:1", MemoryDirectorKindRetireFlow, 1, 3)
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)

	action := planner.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
	receiptAt := base.Add(time.Second)
	pages := mdTestReceipt(action.Action, true, 0, MemoryDirectorWaitNone)
	pages.ObjectRetired = true
	pages.PagesReturnedKnown = false
	applied := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{pages})
	require.True(t, applied.ReceiptApplied, applied.Reason)
	require.Equal(t, MemoryDirectorOutcomePagesPending, applied.Outcome)
	require.True(t, applied.WaitUntil.Equal(receiptAt.Add(planner.Config.SettleWindow)))
	cadenceUntil := receiptAt.Add(planner.Config.FlowRetireInterval)
	require.True(t, planner.flowRetireNotBefore.Equal(cadenceUntil))

	blocked := planner.Next(obs.Later(4*time.Second), []MemoryDirectorCandidate{other}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, blocked.Kind, blocked.Reason)
	require.True(t, blocked.WaitUntil.Equal(cadenceUntil))
	require.Equal(t, "flow-retire-cadence", b225RejectedCandidate(t, blocked, other.ID).Reason)

	allowed := planner.Next(obs.Later(6*time.Second), []MemoryDirectorCandidate{other}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, allowed.Kind, allowed.Reason)
	require.Equal(t, other.ID, allowed.Action.CandidateID)
}

func TestMemoryDirectorFlowRetireCadenceRequiresAcceptedRetirement(t *testing.T) {
	base := time.Unix(1800023000, 0).UTC()
	flowA := mdTestCandidate("route-flow:9001:301:1", MemoryDirectorKindRetireFlow, 1, 3)
	flowB := mdTestCandidate("route-flow:9001:302:1", MemoryDirectorKindRetireFlow, 1, 3)
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	cases := []struct {
		name  string
		build func(MemoryDirectorAction) MemoryDirectorReceipt
		want  MemoryDirectorOutcome
	}{
		{
			name: "not-executed",
			build: func(action MemoryDirectorAction) MemoryDirectorReceipt {
				return mdTestReceipt(action, false, 0, MemoryDirectorWaitNone)
			},
			want: MemoryDirectorOutcomeNotExecuted,
		},
		{
			name: "preempted",
			build: func(action MemoryDirectorAction) MemoryDirectorReceipt {
				receipt := mdTestReceipt(action, false, 0, MemoryDirectorWaitNone)
				receipt.Preempted = true
				return receipt
			},
			want: MemoryDirectorOutcomeNotExecuted,
		},
		{
			name: "low-yield-even-with-object-retired",
			build: func(action MemoryDirectorAction) MemoryDirectorReceipt {
				receipt := mdTestReceipt(action, true, 0, MemoryDirectorWaitNone)
				receipt.ObjectRetired = true
				return receipt
			},
			want: MemoryDirectorOutcomeLowYield,
		},
		{
			name: "timeout",
			build: func(action MemoryDirectorAction) MemoryDirectorReceipt {
				return mdTestReceipt(action, true, 0, MemoryDirectorWaitTimeout)
			},
			want: MemoryDirectorOutcomeTimedOut,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planner := MemoryDirectorPlanner{}
			action := planner.Next(obs, []MemoryDirectorCandidate{flowA}, nil)
			require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
			applied := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flowA}, []MemoryDirectorReceipt{tc.build(action.Action)})
			require.True(t, applied.ReceiptApplied, applied.Reason)
			require.Equal(t, tc.want, applied.Outcome)
			require.True(t, planner.flowRetireNotBefore.IsZero(), "only an accepted retirement may start the Flow cadence")
			if applied.Kind == MemoryDirectorDecisionAction {
				// A preempted request never reached the owner, so the same Flow can be
				// re-offered immediately; this also proves no cadence was armed.
				require.Equal(t, flowA.ID, applied.Action.CandidateID)
				return
			}

			next := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{flowB}, nil)
			require.Equal(t, MemoryDirectorDecisionAction, next.Kind, next.Reason)
			require.Equal(t, flowB.ID, next.Action.CandidateID)
		})
	}
}

func TestMemoryDirectorFlowRetireCadenceIgnoresDuplicateLateCancelAndMalformed(t *testing.T) {
	base := time.Unix(1800023500, 0).UTC()
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	flowA := mdTestCandidate("route-flow:9001:351:1", MemoryDirectorKindRetireFlow, 1, 3)
	flowB := mdTestCandidate("route-flow:9001:352:1", MemoryDirectorKindRetireFlow, 1, 3)

	t.Run("duplicate-does-not-extend", func(t *testing.T) {
		planner := MemoryDirectorPlanner{}
		action := planner.Next(obs, []MemoryDirectorCandidate{flowA}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
		receipt := mdTestReceipt(action.Action, true, 0, MemoryDirectorWaitReleasePending)
		receipt.ObjectRetired = true
		receipt.PagesReturnedKnown = false
		receipt.ReceivedAt = base.Add(time.Second)
		applied := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flowA}, []MemoryDirectorReceipt{receipt})
		require.True(t, applied.ReceiptApplied, applied.Reason)
		cadenceUntil := planner.flowRetireNotBefore
		require.True(t, cadenceUntil.Equal(base.Add(16*time.Second)))

		duplicate := planner.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{flowB}, []MemoryDirectorReceipt{receipt})
		require.False(t, duplicate.ReceiptApplied)
		require.Equal(t, 1, duplicate.IgnoredReceipts)
		require.True(t, planner.flowRetireNotBefore.Equal(cadenceUntil), "a duplicate receipt must not push the cadence")
		require.Equal(t, MemoryDirectorDecisionWait, duplicate.Kind, duplicate.Reason)
		require.Equal(t, "flow-retire-cadence", b225RejectedCandidate(t, duplicate, flowB.ID).Reason)
	})

	t.Run("malformed-wait-does-not-arm", func(t *testing.T) {
		planner := MemoryDirectorPlanner{}
		action := planner.Next(obs, []MemoryDirectorCandidate{flowA}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
		bad := mdTestReceipt(action.Action, true, 0, MemoryDirectorWaitKind("bogus"))
		bad.ObjectRetired = true
		ignored := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flowA}, []MemoryDirectorReceipt{bad})
		require.False(t, ignored.ReceiptApplied)
		require.Equal(t, 1, ignored.IgnoredReceipts)
		require.True(t, planner.flowRetireNotBefore.IsZero())
	})

	t.Run("late-accepted-fact-does-not-arm-or-reopen", func(t *testing.T) {
		planner := MemoryDirectorPlanner{}
		action := planner.Next(obs, []MemoryDirectorCandidate{flowA}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
		late := mdTestReceipt(action.Action, true, 0, MemoryDirectorWaitReleasePending)
		late.ObjectRetired = true
		late.PagesReturnedKnown = false
		late.ReceivedAt = base.Add(memoryDirectorDefaultActionTimeout)
		result := planner.Next(mdTestObs(late.ReceivedAt.Add(time.Second), 46, resourceguard.LevelCritical, 1, 1),
			[]MemoryDirectorCandidate{flowB}, []MemoryDirectorReceipt{late})
		require.False(t, result.ReceiptApplied)
		require.Len(t, result.LateReceipts, 1)
		require.True(t, planner.flowRetireNotBefore.IsZero())
	})

	t.Run("cancel-does-not-arm", func(t *testing.T) {
		planner := MemoryDirectorPlanner{}
		action := planner.Next(obs, []MemoryDirectorCandidate{flowA}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, action.Kind, action.Reason)
		cancelled := planner.CancelPending("test cancellation", base.Add(500*time.Millisecond))
		require.Equal(t, MemoryDirectorOutcomeCancelled, cancelled.Outcome)
		require.True(t, planner.flowRetireNotBefore.IsZero())
		next := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flowB}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, next.Kind, next.Reason)
		require.Equal(t, flowB.ID, next.Action.CandidateID)
	})
}

func TestMemoryDirectorFlowRetireCadenceSurvivesNormalAndGenerationChange(t *testing.T) {
	base := time.Unix(1800024000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	flow := mdTestCandidate("route-flow:9001:401:1", MemoryDirectorKindRetireFlow, 1, 3)
	flowNext := mdTestCandidate("route-flow:9001:402:1", MemoryDirectorKindRetireFlow, 1, 3)
	receiptAt, cadenceUntil := b225ApplyAcceptedFlowRetire(t, &planner, flow, base, MemoryDirectorWaitReleasePending)

	// A Normal-phase poll still stops Flow retirement by permission and does not
	// discard the accepted-retirement cadence.
	normal := planner.Next(mdTestObs(receiptAt.Add(3*time.Second), 33, resourceguard.LevelNormal, 1, 1),
		[]MemoryDirectorCandidate{flowNext}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, normal.Kind)
	require.True(t, planner.flowRetireNotBefore.Equal(cadenceUntil))
	critical := planner.Next(mdTestObs(receiptAt.Add(4*time.Second), 46, resourceguard.LevelCritical, 1, 1),
		[]MemoryDirectorCandidate{flowNext}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, critical.Kind, critical.Reason)
	require.True(t, critical.WaitUntil.Equal(cadenceUntil))
	require.Equal(t, "flow-retire-cadence", b225RejectedCandidate(t, critical, flowNext.ID).Reason)

	// A resource-generation change prunes old-generation attempts/settlement but is
	// still inside the same continuous intervention period.
	generationTwo := mdTestObs(receiptAt.Add(5*time.Second), 46, resourceguard.LevelCritical, 2, 1)
	flowGenerationTwo := flowNext
	flowGenerationTwo.Generation = 2
	blockedNewGeneration := planner.Next(generationTwo, []MemoryDirectorCandidate{flowGenerationTwo}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, blockedNewGeneration.Kind, blockedNewGeneration.Reason)
	require.True(t, blockedNewGeneration.WaitUntil.Equal(cadenceUntil))
	require.Equal(t, "flow-retire-cadence", b225RejectedCandidate(t, blockedNewGeneration, flowGenerationTwo.ID).Reason)

	allowed := planner.Next(mdTestObs(cadenceUntil, 46, resourceguard.LevelCritical, 2, 1),
		[]MemoryDirectorCandidate{flowGenerationTwo}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, allowed.Kind, allowed.Reason)
	require.Equal(t, flowGenerationTwo.ID, allowed.Action.CandidateID)
	require.Equal(t, uint64(2), allowed.Action.Generation)
}

func TestMemoryDirectorFlowRetireCadenceDoesNotReplaceReturnGateBeyond15(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, _ := newM16FlowReturnOwner(2, disposal)
	secondFlow := owner.observations[0]
	secondFlow.ID++
	wireM16FlowReturnOwner(timer, owner)

	first := m16DriveFlowReturnAction(t, host, owner)
	actionID := first.Action.ActionID
	host.poll()
	timer.access.Lock()
	cadenceUntil := timer.memoryDirector.flowRetireNotBefore
	now := timer.clockNow()
	timer.access.Unlock()
	require.False(t, cadenceUntil.IsZero(), "the accepted Flow receipt must arm the 15s cadence")

	owner.mu.Lock()
	owner.observations = append(owner.observations, secondFlow)
	owner.mu.Unlock()
	// The copy-owner/disposal return is still outstanding beyond the cadence deadline
	// but before its own 30s return deadline. The original Flow-return gate must keep
	// naming that stronger pending-return state and must not call the second Flow.
	m16AdvanceClock(host, cadenceUntil.Sub(now)+time.Second)
	host.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	require.Equal(t, 1, owner.calls(), "the still-pending return must block after the cadence expires")
	report := m16Report(t, host)
	require.Equal(t, MemoryDirectorDecisionWait, report.LastDecision.Kind, report.LastDecision.Reason)
	require.Equal(t, MemoryDirectorSignalFlowReturn, report.LastDecision.DeadlineSignal)
	require.Equal(t, actionID, report.LastDecision.ActionID)
}

func TestMemoryDirectorFlowRetireCadencePersistsAfterEarlyReturnCompletionAndRetest(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	secondFlow := owner.observations[0]
	secondFlow.ID++
	wireM16FlowReturnOwner(timer, owner)

	first := m16DriveFlowReturnAction(t, host, owner)
	firstID := first.Action.ActionID
	host.poll()
	timer.access.Lock()
	cadenceUntil := timer.memoryDirector.flowRetireNotBefore
	now := timer.clockNow()
	timer.access.Unlock()
	require.False(t, cadenceUntil.IsZero())
	require.True(t, cadenceUntil.After(now.Add(10*time.Second)), "default cadence must extend well past the old 2s window")

	owner.mu.Lock()
	owner.observations = append(owner.observations, secondFlow)
	owner.mu.Unlock()
	m16AdvanceClock(host, 3*time.Second)
	oldSample := timer.sampleFunc
	sampled := false
	timer.sampleFunc = func() memorySample {
		result := oldSample()
		if !sampled {
			sampled = true
			host.setUsage(32)
			batch.remaining.Store(0)
			close(disposal)
		}
		return result
	}
	host.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	require.Equal(t, 1, owner.calls(), "the pre-return sample must remain blocked by the retest boundary")

	// The next valid post-return sample links Retest and makes the later Flow eligible
	// generally, but must not bypass the acceptance-anchored cadence before its deadline.
	host.setUsage(46)
	host.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, firstID)
	require.NotNil(t, record.Retest, "the valid post-return sample should have linked Retest")
	require.Equal(t, 1, owner.calls(), "retest completion alone must not retire another Flow before 15s")
	timer.access.Lock()
	lastDecision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionWait, lastDecision.Kind, lastDecision.Reason)
	require.Equal(t, MemoryDirectorSignalCooldown, lastDecision.DeadlineSignal)
	require.True(t, lastDecision.WaitUntil.Equal(cadenceUntil))

	// An observation at the cadence deadline is now eligible and reaches the second Flow.
	current := *host.clock
	m16AdvanceClock(host, cadenceUntil.Sub(current))
	host.poll()
	require.Eventually(t, func() bool { return owner.calls() == 2 }, 5*time.Second, time.Millisecond,
		"an eligible poll at the Flow cadence deadline should retire the next Flow")
}
