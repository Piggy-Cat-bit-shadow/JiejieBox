package oomkiller

// Codex final-review blocker 2: a sustained Critical generation can submit an unbounded
// sequence of DIFFERENT flow candidates, each rejected by the owner and then gone. The
// retired-attempt prune did not cover these non-Retired failure attempts: after 500 such
// flows attempts still held 500 entries and Next cloned the whole history on every call.
//
// Fix: the observation says whether its candidate slice is a COMPLETE inventory
// (CandidatesIncomplete is false by default; the timer wiring sets it true whenever the
// offer gate did not run or the flow provider was not sampled). A retire-flow attempt with
// OneShot=true is dropped only when a complete snapshot no longer offers its candidate ID:
// FlowObservations enumerates every tracked, non-detached flow under the owner's access
// lock, and flow IDs are monotonic and never reused, so absence there means the owner no
// longer manages that flow (it was closed/retired) and its failure/cooldown state can never
// be consulted again. An incomplete snapshot proves nothing: a live flow's failure backoff,
// timeout/cancel state and shared-group protection are kept and work when the same flow is
// offered again. Retired attempts (owner explicitly reported ObjectRetired) are still
// dropped as before; the offered retired candidate remains exhausted.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func memoryDirectorFlowFailureReceipt(action MemoryDirectorAction, now time.Time, ownerCalled bool) MemoryDirectorReceipt {
	return MemoryDirectorReceipt{
		ActionID: action.ActionID, CandidateID: action.CandidateID, Generation: action.Generation,
		OwnerCalled: ownerCalled, Executed: false, ReceivedAt: now,
	}
}

// The literal Codex counterexample: 500 different flow candidates in one Critical
// generation; each receives OwnerCalled=true, Executed=false and then is no longer offered.
// The complete snapshot (the default pure planner contract) proves each absent ID belongs to
// an already-exited flow, so its record is dropped in the same Next call.
func TestMemoryDirectorRejectedFlowChurnAttemptsBounded(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800010000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	maxAttempts := 0
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorFlowAttemptsTestCandidate(index)
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		action := decision.Action
		obs = obs.Later(time.Millisecond)
		failed := planner.Next(obs, nil, []MemoryDirectorReceipt{
			memoryDirectorFlowFailureReceipt(action, obs.At, true),
		})
		require.True(t, failed.ReceiptApplied)
		require.Equal(t, MemoryDirectorOutcomeNotExecuted, failed.Outcome)
		if len(planner.attempts) > maxAttempts {
			maxAttempts = len(planner.attempts)
		}
		obs = obs.Later(time.Second)
	}
	require.Zero(t, len(planner.attempts), "no live candidates: failed flow attempt history must be bounded")
	require.LessOrEqual(t, maxAttempts, 1, "a failed-flow attempt must be dropped as soon as a complete snapshot excludes it")

	// Stable empty-poll cost must not include copying 500 historical attempts. Compare with a
	// fresh control planner taking the same empty observation (same two allocations for the
	// stop reason); the churned planner must not allocate more per Next than the control.
	control := MemoryDirectorPlanner{}
	baseline := testing.AllocsPerRun(50, func() { control.Next(obs, nil, nil) })
	after := testing.AllocsPerRun(50, func() { planner.Next(obs, nil, nil) })
	t.Logf("stable empty Next: attempts=%d allocs/run=%.1f control=%.1f", len(planner.attempts), after, baseline)
	// Keep the production allocation bound exact. Only the race-instrumented runtime gets
	// one extra allocation slack for the same planner call.
	require.LessOrEqual(t, after, baseline+raceDetectorAllocSlack,
		"Next must not allocate a growing clone of the discarded failure history on every call")
}

// A revocation that fails before the owner was called is the same non-Retired failure path.
func TestMemoryDirectorRevokedFlowChurnAttemptsBounded(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800010500, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorFlowAttemptsTestCandidate(index)
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		action := decision.Action
		obs = obs.Later(time.Millisecond)
		failed := planner.Next(obs, nil, []MemoryDirectorReceipt{
			memoryDirectorFlowFailureReceipt(action, obs.At, false),
		})
		require.True(t, failed.ReceiptApplied)
		require.Equal(t, MemoryDirectorOutcomeNotExecuted, failed.Outcome)
		require.LessOrEqual(t, len(planner.attempts), 1)
		obs = obs.Later(time.Second)
	}
	require.Zero(t, len(planner.attempts))
}

// Timeout (receipt or planner deadline) and explicit cancel also leave non-Retired attempts
// with their shared-group block. The attempt for an exited flow must be bounded, while the
// shared-group protection is untouched (no SharedGroup on these fixture flows).
func TestMemoryDirectorFlowTimeoutAndCancelChurnAttemptsBounded(t *testing.T) {
	for _, mode := range []string{"timeout-receipt", "auto-timeout", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{ActionTimeout: 5 * time.Second}}
			obs := mdTestObs(time.Unix(1800011000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
			for index := 0; index < 500; index++ {
				candidate := memoryDirectorFlowAttemptsTestCandidate(index)
				decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
				require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
				action := decision.Action
				obs = obs.Later(time.Millisecond)
				switch mode {
				case "timeout-receipt":
					timedOut := planner.Next(obs, nil, []MemoryDirectorReceipt{{
						ActionID: action.ActionID, CandidateID: action.CandidateID,
						Generation: action.Generation, Executed: true, OwnerCalled: true,
						WaitKind: MemoryDirectorWaitTimeout, ReceivedAt: obs.At,
					}})
					require.Equal(t, MemoryDirectorOutcomeTimedOut, timedOut.Outcome)
					obs = obs.Later(time.Second)
					planner.Next(obs, nil, nil) // complete snapshot: flow gone -> prune
				case "auto-timeout":
					obs = obs.Later(6 * time.Second)
					timedOut := planner.Next(obs, nil, nil)
					require.Equal(t, MemoryDirectorOutcomeTimedOut, timedOut.Outcome)
					obs = obs.Later(time.Second)
					planner.Next(obs, nil, nil) // complete snapshot: flow gone -> prune
				case "cancel":
					planner.CancelPending("review counterexample cancel", obs.At)
					planner.Next(obs, nil, nil) // complete snapshot: flow gone -> prune
				}
				require.LessOrEqual(t, len(planner.attempts), 1, "mode %s step %d", mode, index)
				obs = obs.Later(time.Second)
			}
			require.Zero(t, len(planner.attempts), "mode %s left failed-flow history behind", mode)
		})
	}
}

// An incomplete candidate snapshot (gate closed, flow provider not sampled, ...) proves
// nothing about a flow's exit. A live flow's failure backoff must survive it and reject the
// same candidate until its cooldown has elapsed; then the same declaration with real new
// evidence is eligible again.
func TestMemoryDirectorLiveFlowFailureBackoffSurvivesIncompleteOffer(t *testing.T) {
	base := time.Unix(1800012000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	candidate := memoryDirectorFlowAttemptsTestCandidate(0)

	first := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	obs = obs.Later(time.Millisecond)
	failed := planner.Next(obs, []MemoryDirectorCandidate{candidate}, []MemoryDirectorReceipt{
		memoryDirectorFlowFailureReceipt(first.Action, obs.At, true),
	})
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, failed.Outcome)
	require.NotEqual(t, MemoryDirectorDecisionAction, failed.Kind)
	require.Contains(t, failed.Reason, "cooling-down")
	require.Len(t, planner.attempts, 1, "the still-offered live flow keeps its failure backoff")

	// A gate-closed / unsampled poll: candidates is nil, but the observation explicitly says
	// the list is not a complete inventory. The live attempt must not be treated as exited.
	incomplete := obs.Later(100 * time.Millisecond)
	incomplete.CandidatesIncomplete = true
	planner.Next(incomplete, nil, nil)
	require.Len(t, planner.attempts, 1,
		"an incomplete list must not prune a live flow's failure attempt")

	// The same flow is offered again before the cooldown: the original failure backoff still
	// suppresses it.
	again := incomplete.Later(100 * time.Millisecond)
	stillCooling := planner.Next(again, []MemoryDirectorCandidate{candidate}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, stillCooling.Kind)
	require.Contains(t, stillCooling.Reason, "cooling-down")

	// After the cooldown the same candidate with a changed declaration (real new evidence,
	// e.g. the holder now offers a larger copy estimate) is eligible again.
	later := obs.Later(2 * time.Second)
	changed := candidate
	changed.EstimateBytes = 65536
	retry := planner.Next(later, []MemoryDirectorCandidate{changed}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, retry.Kind, retry.Reason)
	require.Equal(t, candidate.ID, retry.Action.CandidateID)
}

// When a COMPLETE snapshot drops the live candidate after a failure, the attempt is gone and
// the flow's (never-reused) candidate ID can be forgotten: a fresh planner state is all that
// remains for that ID, and the old action ID can never be resurrected.
func TestMemoryDirectorCompleteSnapshotExitPrunesFailedFlow(t *testing.T) {
	base := time.Unix(1800013000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	candidate := memoryDirectorFlowAttemptsTestCandidate(0)
	first := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, []MemoryDirectorCandidate{candidate}, []MemoryDirectorReceipt{
		memoryDirectorFlowFailureReceipt(first.Action, obs.At, true),
	})
	require.Len(t, planner.attempts, 1)

	// Complete snapshot with no candidates: the flow left the owner's FlowObservations.
	exit := obs.Later(100 * time.Millisecond)
	planner.Next(exit, nil, nil)
	require.Zero(t, len(planner.attempts), "complete snapshot absence is positive exit evidence for a one-shot flow ID")
}

// The timer wiring must mark incomplete snapshots itself: a gate-closed step (no candidate
// construction) says CandidatesIncomplete=true; a gate-open step that actually built the
// candidate inventory says false. This is the contract the planner prune relies on.
func TestMemoryDirectorWiringSetsCandidateCompleteness(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	stats := host.router.MemoryCacheStats()

	timer.access.Lock()
	timer.lastRelease = time.Time{}
	timer.idleCooldownUntil = time.Time{}
	// Armed now opens the DNS/TUN candidate gate; close it with an explicit non-director
	// queue occupant so this case still exercises the "gate closed => no inventory" contract.
	timer.pendingReclaim = &reclaimRequest{kind: reclaimIdle}
	closed := timer.memoryDirectorStepLocked(memorySample{usage: 39 << 20}, 5, pressureStateArmed, false, stats)
	timer.pendingReclaim = nil
	timer.access.Unlock()
	require.True(t, closed.Obs.CandidatesIncomplete,
		"a gate-closed step did not build the flow inventory: absence proves nothing")

	open := memoryDirectorGateOpenStep(t, timer, 39<<20, stats)
	require.False(t, open.Obs.CandidatesIncomplete,
		"a gate-open step built the full candidate inventory")
	if open.Kind == MemoryDirectorDecisionAction {
		host.waitDirectorExecuted(t)
	}
}
