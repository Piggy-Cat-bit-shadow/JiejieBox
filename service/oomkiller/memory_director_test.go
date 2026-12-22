package oomkiller

// Memory director tests (JJB-IOS-MEM-02 · M04/M11/M14 pure decision state machine).
//
// Six test classes, all based on INPUTS ONLY (no device, no OS measurement, no real owner):
//
//	1 plateau evolution        TestMemoryDirectorPlateau45To41To46
//	2 empty candidate/permit   TestMemoryDirectorEmptyCandidatesAndNoInventedActions
//	3 receipt semantics         TestMemoryDirectorReceiptNoActionAndZeroReleaseAreNotSuccess,
//	                           TestMemoryDirectorPartialSuccessReducesRemainingEstimate,
//	                           TestMemoryDirectorPagesPendingSettlementWindow,
//	                           TestMemoryDirectorTimeoutIgnoresLateReceipt
//	4 suppression/re-evaluation TestMemoryDirectorLowYieldCooldownExhaustionAndBudgetEvidence,
//	                           TestMemoryDirectorLevelReentryCandidateChangeAndGenerationReevaluate
//	5 replay/log chain          TestMemoryDirectorReplayDeterministicAndLogChain
//	6 counterexamples/negative  TestMemoryDirectorCancelAndGenerationChangeIgnoreLateReceipts,
//	                           TestMemoryDirectorSharedGroupNeverClosesInParallel,
//	                           TestMemoryDirectorClockRegressionIsRejected,
//	                           TestMemoryDirectorStaleGenerationCandidateIsNeverSelected
//
// EXPLICIT NEGATIVE CONTROLS (mutation comments; each names the test that has to turn red):
//
//	(a) In applyReceipt, delete the `if !receipt.Executed { ... }` block (letting a
//	    not-executed receipt fall through to the credit branch). Test 3 then fails:
//	    the test sends Executed=false with a tempting ActualReleasedBytes and asserts
//	    Outcome=not-executed, CreditedBytes==0. This is the "申请后实际0释放/没执行不标成功" guard.
//	(b) In Next, delete the `if candidate.Generation != obs.Generation { ... }` filter
//	    (or the matching receipt Generation check in applyReceipt). The stale-generation
//	    and late-generation tests fail: an old-generation candidate/receipt is accepted
//	    or credited against the new generation. A stale receipt must not be applied.
//	(c) In Next, delete `if attempt.Exhausted { ... }` / `if obs.At.Before(attempt.CooldownUntil)`
//	    (or always allow the candidate). The low-yield test then emits the same candidate
//	    again at the same condition and `TestMemoryDirectorLowYieldCooldownExhaustionAndBudgetEvidence`
//	    fails (it asserts Wait cooldown before expiry, Stop after max attempts, no action
//	    even 10 minutes later in the same condition).
//	(d) In Next, delete the `if p.hasPending { ... return }` wait block (or allow a second
//	    action while one is pending). The shared-group test sees a second action for a
//	    candidate in the same carrier while the first action is unresolved and fails.
//	(e) In applyReceipt, delete the `if receipt.Replicate` early return. The duplicate
//	    receipt test sees CreditedBytes double/close the pending action and fails.
//
// The state machine is pure: these tests never start the timer, never touch an owner and
// never read the wall clock; every time is MemoryDirectorObs.At supplied below.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

const mdTestMiB = uint64(1024 * 1024)

func mdTestObs(at time.Time, footprintMiB uint64, level resourceguard.Level, generation, budgetEpoch uint64) MemoryDirectorObs {
	return MemoryDirectorObs{
		At:             at,
		FootprintBytes: footprintMiB * mdTestMiB,
		Known:          true,
		Level:          level,
		Connections:    5,
		Generation:     generation,
		PolicyVersion:  7,
		BudgetVersion:  100,
		BudgetEpoch:    budgetEpoch,
		Source:         MemoryDirectorSourceOrdinary,
	}
}

// Add is a test-only convenience that returns a copy of the observation with its decision
// clock advanced. It does not exist in production code.
func (o MemoryDirectorObs) Later(delta time.Duration) MemoryDirectorObs {
	o.At = o.At.Add(delta)
	return o
}

func mdTestCandidate(id string, kind MemoryDirectorCandidateKind, generation uint64, estimateMiB uint64) MemoryDirectorCandidate {
	return MemoryDirectorCandidate{
		ID:            id,
		Kind:          kind,
		Owner:         "owner",
		Generation:    generation,
		EstimateBytes: estimateMiB * mdTestMiB,
		Confidence:    80,
		CostRank:      1,
		Available:     true,
	}
}

func mdTestReceipt(action MemoryDirectorAction, executed bool, actualMiB uint64, wait MemoryDirectorWaitKind) MemoryDirectorReceipt {
	return MemoryDirectorReceipt{
		ActionID:            action.ActionID,
		CandidateID:         action.CandidateID,
		Generation:          action.Generation,
		Executed:            executed,
		RequestedBytes:      action.RemainingEstimateBytes,
		ActualReleasedBytes: actualMiB * mdTestMiB,
		PagesReturnedKnown:  true,
		WaitKind:            wait,
	}
}

// Test class 1: the observed 45 -> 41 -> 46 plateau. The old timer only acted on the edge
// into Triggered; this state machine must act on the first Critical sample, refuse to
// re-send the same network reset at 41 (even though the level is still Critical), give a
// readable Stop/Wait with zero candidates, and then pick a NEW candidate at 46 rather than
// repeating the already low-yielding one in the same condition.
func TestMemoryDirectorPlateau45To41To46(t *testing.T) {
	base := time.Unix(1800000000, 0).UTC()
	planner := MemoryDirectorPlanner{}

	obs45 := mdTestObs(base, 45, resourceguard.LevelCritical, 3, 2)
	obs45.BudgetVersion = 11
	obs45.Connections = 5
	reset := mdTestCandidate("crisis-reset", MemoryDirectorKindNetworkReset, 3, 4)
	reset.Owner = "reclaim-executor"
	reset.Confidence = 90
	reset.CostRank = 5

	first := planner.Next(obs45, []MemoryDirectorCandidate{reset}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, "crisis-reset", first.Action.CandidateID)
	require.Equal(t, MemoryDirectorKindNetworkReset, first.Action.Kind)
	require.Equal(t, uint64(3), first.Action.Generation)
	require.Equal(t, resourceguard.BudgetVersion(11), first.BudgetVersion)
	require.Equal(t, resourceguard.BudgetVersion(11), first.Action.BudgetVersion)
	require.Equal(t, MemoryDirectorSourceOrdinary, first.Action.Source)
	require.Equal(t, first.ActionID, first.Action.ActionID)
	require.Equal(t, first.ActionID, first.PendingActionID)
	require.NotEmpty(t, first.DedupKey)
	require.True(t, first.DecidedAt.Equal(base))
	require.Contains(t, first.Reason, "crisis-reset")

	// Still 45, still Triggered/Critical, no receipt yet: no second action in the same
	// decision period, only a Wait for the one in flight.
	waiting := planner.Next(obs45, []MemoryDirectorCandidate{reset}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, waiting.Kind)
	require.Equal(t, MemoryDirectorSignalReceipt, waiting.DeadlineSignal)
	require.Equal(t, first.ActionID, waiting.PendingActionID)
	require.Equal(t, first.ActionID, waiting.ActionID)
	require.Empty(t, waiting.Action.ActionID)
	require.Contains(t, waiting.Reason, "awaiting receipt")

	// 41 is still Critical (the timer's Triggered phase survives down to 35), so the level
	// alone cannot be used to re-fire the reset. The receipt says executed with actual
	// release 0: low yield, nothing credited, a cooldown wait - never a second reset.
	obs41 := mdTestObs(base.Add(time.Second), 41, resourceguard.LevelCritical, 3, 2)
	obs41.BudgetVersion = 12
	obs41.Connections = 5
	receipt := mdTestReceipt(first.Action, true, 0, MemoryDirectorWaitNone)
	after41 := planner.Next(obs41, []MemoryDirectorCandidate{reset}, []MemoryDirectorReceipt{receipt})
	require.True(t, after41.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeLowYield, after41.Outcome)
	require.Zero(t, after41.CreditedBytes)
	require.Zero(t, planner.CreditedBytes())
	require.NotEqual(t, MemoryDirectorDecisionAction, after41.Kind)
	require.Equal(t, MemoryDirectorDecisionWait, after41.Kind)
	require.Equal(t, MemoryDirectorSignalCooldown, after41.DeadlineSignal)
	require.True(t, after41.WaitUntil.Equal(base.Add(31*time.Second)))
	require.Equal(t, first.ActionID, after41.ActionID)
	require.NotEmpty(t, after41.Reason)
	require.Empty(t, after41.Action.ActionID)

	// 46 with NO candidate: explicit reason, no invented action from the higher footprint.
	obs46 := mdTestObs(base.Add(2*time.Second), 46, resourceguard.LevelCritical, 3, 2)
	obs46.BudgetVersion = 13
	obs46.Connections = 5
	empty46 := planner.Next(obs46, nil, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, empty46.Kind)
	require.Equal(t, MemoryDirectorDecisionStop, empty46.Kind)
	require.Contains(t, empty46.Reason, "no candidate offered")
	require.Empty(t, empty46.Action.ActionID)

	// 46 with a new available candidate: pick it; the failed reset is still cooling in the
	// SAME Critical phase and is not repeated.
	shrink := mdTestCandidate("shrink-tun", MemoryDirectorKindPoolTrim, 3, 6)
	shrink.Owner = "tun"
	shrink.Confidence = 85
	at46 := planner.Next(obs46, []MemoryDirectorCandidate{reset, shrink}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, at46.Kind)
	require.Equal(t, "shrink-tun", at46.Action.CandidateID)
	require.Equal(t, MemoryDirectorKindPoolTrim, at46.Action.Kind)
	require.Equal(t, uint64(3), at46.Action.Generation)
	require.Equal(t, resourceguard.BudgetVersion(13), at46.Action.BudgetVersion)
	require.Equal(t, MemoryDirectorSourceOrdinary, at46.Action.Source)
	require.False(t, at46.ReceiptApplied)
	require.Zero(t, at46.CreditedBytes)
	require.NotEqual(t, first.DedupKey, at46.DedupKey)
	require.True(t, at46.DecidedAt.Equal(base.Add(2*time.Second)))

	// Same plateau, but the first action is a credited full success. Still-high 41 must not
	// re-send the network reset either (the candidate is exhausted for this condition).
	planner2 := MemoryDirectorPlanner{}
	first2 := planner2.Next(obs45, []MemoryDirectorCandidate{reset}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first2.Kind)
	success := mdTestReceipt(first2.Action, true, 4, MemoryDirectorWaitNone)
	success.ObjectRetired = true
	success.PagesReturnedBytes = 4 * mdTestMiB
	at41 := planner2.Next(obs41, []MemoryDirectorCandidate{reset}, []MemoryDirectorReceipt{success})
	require.True(t, at41.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, at41.Outcome)
	require.Equal(t, 4*mdTestMiB, at41.CreditedBytes)
	require.NotEqual(t, MemoryDirectorDecisionAction, at41.Kind)
	require.Contains(t, at41.Reason, "no usable candidate")
	late41 := planner2.Next(obs41.Later(2*time.Minute), []MemoryDirectorCandidate{reset}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, late41.Kind)
	require.Contains(t, late41.Reason, "no usable candidate")
	require.Equal(t, 4*mdTestMiB, planner2.CreditedBytes())
}

// Test class 2: an empty candidate list always produces Stop/Wait with a reason; a
// footprint drop / connection-count change never becomes a candidate; only candidate +
// permission can emit an action. Unknown kinds are denied at every level.
func TestMemoryDirectorEmptyCandidatesAndNoInventedActions(t *testing.T) {
	base := time.Unix(1800000100, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)

	empty := planner.Next(obs, nil, nil)
	require.Equal(t, MemoryDirectorDecisionStop, empty.Kind)
	require.NotEmpty(t, empty.Reason)
	require.Contains(t, empty.Reason, "no candidate offered")
	require.Empty(t, empty.ActionID)
	require.Empty(t, empty.Action.ActionID)
	require.False(t, empty.ReceiptApplied)

	again := planner.Next(obs, []MemoryDirectorCandidate{}, nil)
	require.Equal(t, MemoryDirectorDecisionStop, again.Kind)
	require.Contains(t, again.Reason, "no candidate offered")

	// A drop-driven idle change (5 -> 0 connections, 45 -> 41) with no candidates is still
	// not an action: the director does not fabricate a holder offer from a footprint drop.
	drop := mdTestObs(base.Add(time.Second), 41, resourceguard.LevelCritical, 1, 1)
	drop.Connections = 0
	afterDrop := planner.Next(drop, nil, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, afterDrop.Kind)
	require.Contains(t, afterDrop.Reason, "no candidate offered")

	// Unmeasured sample: hold, even though a candidate is on offer.
	pool := mdTestCandidate("pool-a", MemoryDirectorKindPoolTrim, 1, 5)
	unavailable := mdTestCandidate("unavailable", MemoryDirectorKindPoolTrim, 1, 5)
	unavailable.Available = false
	unknownObs := mdTestObs(base.Add(2*time.Second), 45, resourceguard.LevelCritical, 1, 1)
	unknownObs.Known = false
	unknownObs.FootprintBytes = 0
	held := planner.Next(unknownObs, []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, held.Kind)
	require.Equal(t, MemoryDirectorDecisionWait, held.Kind)
	require.Contains(t, held.Reason, "measurement unavailable")
	require.Empty(t, held.Action.ActionID)

	// Available=false is not a candidate ask.
	deniedAvailability := planner.Next(mdTestObs(base.Add(3*time.Second), 45, resourceguard.LevelCritical, 1, 1), []MemoryDirectorCandidate{unavailable}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, deniedAvailability.Kind)
	require.Contains(t, deniedAvailability.Reason, "unavailable=1")

	// Candidate offered at Armed, but retire-flow needs Critical: candidate + permit is
	// required; candidate alone is not enough.
	flow := mdTestCandidate("flow-1", MemoryDirectorKindRetireFlow, 1, 3)
	flow.Owner = "route"
	armed := mdTestObs(base.Add(4*time.Second), 33, resourceguard.LevelArmed, 1, 1)
	deniedPermit := planner.Next(armed, []MemoryDirectorCandidate{flow}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, deniedPermit.Kind)
	require.Contains(t, deniedPermit.Reason, "not-permitted=1")
	require.False(t, MemoryDirectorKindPermitted(resourceguard.LevelArmed, MemoryDirectorKindRetireFlow))
	require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelCritical, MemoryDirectorKindRetireFlow))

	// Unknown kinds have no explicit permission-table row and are denied even at Critical.
	mystery := mdTestCandidate("mystery", MemoryDirectorCandidateKind("not-a-listed-kind"), 1, 3)
	mysteryCritical := mdTestObs(base.Add(5*time.Second), 41, resourceguard.LevelCritical, 1, 1)
	deniedKind := planner.Next(mysteryCritical, []MemoryDirectorCandidate{mystery}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, deniedKind.Kind)
	require.Contains(t, deniedKind.Reason, "not-permitted=1")
	require.False(t, MemoryDirectorKindPermitted(resourceguard.LevelCritical, MemoryDirectorCandidateKind("not-a-listed-kind")))
	_, known := MemoryDirectorMinimumLevel(MemoryDirectorCandidateKind("not-a-listed-kind"))
	require.False(t, known)

	// Same candidate, now at Critical: candidate + permit => exactly one Action.
	allowed := planner.Next(mysteryCritical, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, allowed.Kind)
	require.Equal(t, "flow-1", allowed.Action.CandidateID)
	require.Equal(t, MemoryDirectorKindRetireFlow, allowed.Action.Kind)
	require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelCritical, MemoryDirectorKindRetireFlow))
	require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelArmed, MemoryDirectorKindPoolTrim))
	require.False(t, MemoryDirectorKindPermitted(resourceguard.LevelNormal, MemoryDirectorKindPoolTrim))
}

// Test class 3a: executed=false, executed=true with actual=0, and Replicate receipts must
// never be credited. Failure does not consume the low-yield attempt cap: after the
// failure backoff the same candidate may be retried in the same condition.
func TestMemoryDirectorReceiptNoActionAndZeroReleaseAreNotSuccess(t *testing.T) {
	base := time.Unix(1800000200, 0).UTC()
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{FailureCooldown: 10 * time.Second}}
	pool := mdTestCandidate("pool-a", MemoryDirectorKindPoolTrim, 1, 6)
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)

	act := planner.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act.Kind)

	// executed=false with a tempting non-zero actual field: no execution, no credit.
	notExecuted := mdTestReceipt(act.Action, false, 0, MemoryDirectorWaitNone)
	notExecuted.ActualReleasedBytes = 5 * mdTestMiB
	d := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{notExecuted})
	require.True(t, d.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, d.Outcome)
	require.Zero(t, d.CreditedBytes)
	require.Zero(t, planner.CreditedBytes())
	require.Equal(t, MemoryDirectorDecisionWait, d.Kind)
	require.Equal(t, MemoryDirectorSignalCooldown, d.DeadlineSignal)
	require.Zero(t, d.IgnoredReceipts)

	early := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, early.Kind)
	require.Equal(t, MemoryDirectorDecisionWait, early.Kind)

	// After the failure backoff the candidate is retried: a failure did not permanently
	// spend the attempt right.
	retry := planner.Next(obs.Later(11*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, retry.Kind)
	require.Equal(t, "pool-a", retry.Action.CandidateID)
	require.NotEqual(t, act.ActionID, retry.ActionID)

	// executed=true, actual=0: low yield, not success, nothing credited.
	planner2 := MemoryDirectorPlanner{}
	act2 := planner2.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act2.Kind)
	zero := mdTestReceipt(act2.Action, true, 0, MemoryDirectorWaitNone)
	zero.ObjectRetired = false
	zero.PagesReturnedBytes = 0
	z := planner2.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{zero})
	require.True(t, z.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeLowYield, z.Outcome)
	require.NotEqual(t, MemoryDirectorOutcomeSuccess, z.Outcome)
	require.Zero(t, z.CreditedBytes)
	require.Zero(t, planner2.CreditedBytes())
	require.NotEqual(t, MemoryDirectorDecisionAction, z.Kind)
	require.Equal(t, MemoryDirectorDecisionWait, z.Kind)

	// Replicate receipt is ignored and does NOT close the pending action. The same valid
	// receipt delivered twice is applied exactly once. A stale duplicate after settlement
	// adds nothing.
	planner3 := MemoryDirectorPlanner{}
	act3 := planner3.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act3.Kind)
	replicate := mdTestReceipt(act3.Action, true, 6, MemoryDirectorWaitNone)
	replicate.Replicate = true
	rep := planner3.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{replicate})
	require.False(t, rep.ReceiptApplied)
	require.Equal(t, 1, rep.IgnoredReceipts)
	require.Zero(t, rep.CreditedBytes)
	require.Equal(t, act3.ActionID, rep.PendingActionID)
	require.Equal(t, MemoryDirectorDecisionWait, rep.Kind)
	valid := mdTestReceipt(act3.Action, true, 6, MemoryDirectorWaitNone)
	once := planner3.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{valid, valid})
	require.True(t, once.ReceiptApplied)
	require.Equal(t, 1, once.IgnoredReceipts)
	require.Equal(t, 6*mdTestMiB, once.CreditedBytes)
	require.Equal(t, MemoryDirectorOutcomeSuccess, once.Outcome)
	duplicate := planner3.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{valid})
	require.False(t, duplicate.ReceiptApplied)
	require.Equal(t, 6*mdTestMiB, planner3.CreditedBytes())
}

// Test class 3b: a partial success credits only the actual released amount, reduces the
// candidate's estimate item by that amount, waits for the next action, and can then
// continue with the reduced estimate. The full estimate is never credited from a partial
// receipt.
func TestMemoryDirectorPartialSuccessReducesRemainingEstimate(t *testing.T) {
	base := time.Unix(1800000300, 0).UTC()
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{SuccessCooldown: 5 * time.Second}}
	pool := mdTestCandidate("pool-partial", MemoryDirectorKindPoolTrim, 1, 8)
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)

	act := planner.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act.Kind)
	require.Equal(t, 8*mdTestMiB, act.Action.RemainingEstimateBytes)

	part := mdTestReceipt(act.Action, true, 3, MemoryDirectorWaitNone)
	after := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{part})
	require.True(t, after.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomePartial, after.Outcome)
	require.Equal(t, 3*mdTestMiB, after.CreditedBytes)
	require.Equal(t, uint64(5)*mdTestMiB, after.RemainingEstimateBytes)
	remaining, ok := planner.RemainingEstimate("pool-partial", 1)
	require.True(t, ok)
	require.Equal(t, 5*mdTestMiB, remaining)
	// The same Next waits for the next action (success cooldown): no immediate re-ask.
	require.Equal(t, MemoryDirectorDecisionWait, after.Kind)
	require.Equal(t, MemoryDirectorSignalCooldown, after.DeadlineSignal)

	// After the success cooldown the same candidate continues with the REDUCED estimate.
	next := planner.Next(obs.Later(7*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, next.Kind)
	require.Equal(t, 5*mdTestMiB, next.Action.RemainingEstimateBytes)
	require.Equal(t, 8*mdTestMiB, next.Action.EstimateBytes)

	finalReceipt := mdTestReceipt(next.Action, true, 5, MemoryDirectorWaitNone)
	final := planner.Next(obs.Later(8*time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{finalReceipt})
	require.True(t, final.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, final.Outcome)
	require.Equal(t, 8*mdTestMiB, final.CreditedBytes)
	require.Zero(t, final.RemainingEstimateBytes)
	require.NotEqual(t, MemoryDirectorDecisionAction, final.Kind)

	// The estimate item is now zero/exhausted: no further action for this condition.
	none := planner.Next(obs.Later(5*time.Minute), []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, none.Kind)
	require.Contains(t, none.Reason, "no usable candidate")
	require.Equal(t, 8*mdTestMiB, planner.CreditedBytes())
}

// Test class 3c: object retired but pages pending opens a bounded settlement window in
// which no other action is issued; afterwards the retired candidate stays exhausted while
// a different candidate may proceed. release-pending uses the same window.
func TestMemoryDirectorPagesPendingSettlementWindow(t *testing.T) {
	base := time.Unix(1800000400, 0).UTC()
	cfg := MemoryDirectorConfig{SettleWindow: 2 * time.Second}
	planner := MemoryDirectorPlanner{Config: cfg}
	instance := mdTestCandidate("old-instance", MemoryDirectorKindIdleInstance, 1, 6)
	other := mdTestCandidate("pool-b", MemoryDirectorKindPoolTrim, 1, 4)
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)

	act := planner.Next(obs, []MemoryDirectorCandidate{instance}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act.Kind)
	// Expressed structurally (ObjectRetired with PagesReturnedKnown=false), no explicit
	// WaitKind needed: the director still recognises "retired but pages pending".
	pages := mdTestReceipt(act.Action, true, 0, MemoryDirectorWaitNone)
	pages.ObjectRetired = true
	pages.PagesReturnedKnown = false
	wait := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{instance}, []MemoryDirectorReceipt{pages})
	require.True(t, wait.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomePagesPending, wait.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, wait.Kind)
	require.Equal(t, MemoryDirectorSignalSettle, wait.DeadlineSignal)
	require.True(t, wait.WaitUntil.Equal(obs.Later(3*time.Second).At))
	require.Zero(t, wait.CreditedBytes)

	// Inside the window even a healthy, cheaper candidate is held.
	inside := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{instance, other}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, inside.Kind)
	require.Equal(t, MemoryDirectorSignalSettle, inside.DeadlineSignal)
	require.Empty(t, inside.Action.ActionID)

	// After the window: the retired candidate is exhausted; the other candidate proceeds.
	after := planner.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{instance, other}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind)
	require.Equal(t, "pool-b", after.Action.CandidateID)

	// release-pending: same bounded window, and no credit for a report that released 0.
	planner2 := MemoryDirectorPlanner{Config: cfg}
	act2 := planner2.Next(obs, []MemoryDirectorCandidate{other}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act2.Kind)
	release := mdTestReceipt(act2.Action, true, 0, MemoryDirectorWaitReleasePending)
	releaseWait := planner2.Next(obs.Later(time.Second), []MemoryDirectorCandidate{other}, []MemoryDirectorReceipt{release})
	require.True(t, releaseWait.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeReleaseWait, releaseWait.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, releaseWait.Kind)
	require.Equal(t, MemoryDirectorSignalSettle, releaseWait.DeadlineSignal)
	require.True(t, releaseWait.WaitUntil.Equal(obs.Later(3*time.Second).At))
	require.Zero(t, releaseWait.CreditedBytes)
}

// Test class 3d: timeout (explicit receipt or the planner's own deadline) credits nothing
// and permanently closes that action: its late receipt is ignored.
func TestMemoryDirectorTimeoutIgnoresLateReceipt(t *testing.T) {
	base := time.Unix(1800000500, 0).UTC()
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)
	pool := mdTestCandidate("pool-timeout", MemoryDirectorKindPoolTrim, 1, 4)

	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{FailureCooldown: 5 * time.Second}}
	act := planner.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act.Kind)
	timeout := mdTestReceipt(act.Action, true, 0, MemoryDirectorWaitTimeout)
	timedOut := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{timeout})
	require.True(t, timedOut.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeTimedOut, timedOut.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, timedOut.Kind)
	require.Zero(t, timedOut.CreditedBytes)

	late := mdTestReceipt(act.Action, true, 4, MemoryDirectorWaitNone)
	afterLate := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{late})
	require.False(t, afterLate.ReceiptApplied)
	require.Equal(t, 1, afterLate.IgnoredReceipts)
	require.Zero(t, afterLate.CreditedBytes)
	require.Zero(t, planner.CreditedBytes())
	require.NotEqual(t, act.ActionID, afterLate.Action.ActionID) // no resurrection of the old action

	// Auto timeout: the planner's own receipt deadline closes the action without a receipt.
	planner2 := MemoryDirectorPlanner{Config: MemoryDirectorConfig{ActionTimeout: 5 * time.Second}}
	act2 := planner2.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act2.Kind)
	stillWaiting := planner2.Next(obs.Later(4*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, stillWaiting.Kind)
	require.Equal(t, act2.ActionID, stillWaiting.PendingActionID)
	auto := planner2.Next(obs.Later(5*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorOutcomeTimedOut, auto.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, auto.Kind)
	require.Equal(t, act2.ActionID, auto.ActionID)
	require.Zero(t, auto.CreditedBytes)
	late2 := mdTestReceipt(act2.Action, true, 4, MemoryDirectorWaitNone)
	afterAuto := planner2.Next(obs.Later(6*time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{late2})
	require.False(t, afterAuto.ReceiptApplied)
	require.Zero(t, afterAuto.CreditedBytes)
	require.Zero(t, planner2.CreditedBytes())
}

// Test class 4a: low-yield cooldown/exhaustion, time injected only through Obs.At, and
// re-evaluation on budget SHAPE change. BudgetVersion alone (which BudgetAuthority bumps
// on every poll) must NOT re-open the exhausted candidate.
func TestMemoryDirectorLowYieldCooldownExhaustionAndBudgetEvidence(t *testing.T) {
	base := time.Unix(1800000600, 0).UTC()
	cfg := MemoryDirectorConfig{
		LowYieldCooldown:    10 * time.Second,
		FailureCooldown:     time.Second,
		SuccessCooldown:     5 * time.Second,
		MaxCooldown:         time.Minute,
		LowYieldMaxAttempts: 2,
		ActionTimeout:       time.Minute,
		SettleWindow:        time.Second,
	}
	planner := MemoryDirectorPlanner{Config: cfg}
	pool := mdTestCandidate("pool-a", MemoryDirectorKindPoolTrim, 1, 6)
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)

	first := planner.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)

	// First low yield at base+1s => cooldown until base+11s (10s base backoff).
	d1 := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(first.Action, true, 0, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorOutcomeLowYield, d1.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, d1.Kind)
	require.Equal(t, MemoryDirectorSignalCooldown, d1.DeadlineSignal)
	require.True(t, d1.WaitUntil.Equal(base.Add(11*time.Second)))
	require.Zero(t, d1.CreditedBytes)

	// Still the same Critical phase/condition and still before the cooldown: Wait, no action.
	before := planner.Next(obs.Later(10*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionWait, before.Kind)
	require.Equal(t, MemoryDirectorSignalCooldown, before.DeadlineSignal)
	require.NotEqual(t, MemoryDirectorDecisionAction, before.Kind)

	// After the cooldown the same candidate gets its second (last) attempt in the condition.
	second := planner.Next(obs.Later(11*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, second.Kind)
	require.Equal(t, first.Action.CandidateID, second.Action.CandidateID)
	require.Equal(t, first.DedupKey, second.Action.DedupKey)
	require.NotEqual(t, first.ActionID, second.ActionID)

	// Second low yield => exhausted for this condition.
	d2 := planner.Next(obs.Later(12*time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(second.Action, true, 0, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorOutcomeLowYield, d2.Outcome)
	require.Equal(t, MemoryDirectorDecisionStop, d2.Kind)
	require.Equal(t, MemoryDirectorSignalEvidenceChange, d2.DeadlineSignal)
	require.Contains(t, d2.Reason, "low-yield-exhausted=1")

	// Far past every cooldown: still no action without new evidence. Stopping is not a
	// fixed "loop at most N" counter: the condition key/exhaustion state explains it.
	far := planner.Next(obs.Later(10*time.Minute), []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, far.Kind)
	require.Contains(t, far.Reason, "low-yield-exhausted=1")

	// BudgetVersion (per-poll) change alone is not an evidence change.
	bvChanged := mdTestObs(base.Add(10*time.Minute+time.Second), 45, resourceguard.LevelCritical, 1, 1)
	bvChanged.BudgetVersion = 123456
	stillStop := planner.Next(bvChanged, []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, stillStop.Kind)
	require.Contains(t, stillStop.Reason, "low-yield-exhausted=1")

	// Budget SHAPE (BudgetEpoch) change re-opens the candidate for one fresh evaluation.
	budgetChanged := mdTestObs(base.Add(10*time.Minute+2*time.Second), 45, resourceguard.LevelCritical, 1, 2)
	reopened := planner.Next(budgetChanged, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, reopened.Kind)
	require.Equal(t, "pool-a", reopened.Action.CandidateID)
	require.Equal(t, uint64(2), reopened.Action.BudgetEpoch)
}

// Test class 4b: each of the guaranteed re-evaluation triggers (level drop + re-entry,
// candidate list change, changed candidate declaration, new generation, policy version)
// re-opens the decision, while creeping footprint within the same Critical phase does not.
func TestMemoryDirectorLevelReentryCandidateChangeAndGenerationReevaluate(t *testing.T) {
	base := time.Unix(1800000700, 0).UTC()
	cfg := MemoryDirectorConfig{LowYieldCooldown: 10 * time.Second, LowYieldMaxAttempts: 1}

	// (a) Level drop to Armed and re-entry to Critical.
	planner := MemoryDirectorPlanner{Config: cfg}
	flow := mdTestCandidate("flow-1", MemoryDirectorKindRetireFlow, 1, 3)
	flow.Owner = "route"
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)
	a := planner.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, a.Kind)
	low := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flow},
		[]MemoryDirectorReceipt{mdTestReceipt(a.Action, true, 0, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorOutcomeLowYield, low.Outcome)
	require.Equal(t, MemoryDirectorDecisionStop, low.Kind) // max attempts = 1
	still := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{flow}, nil)
	require.Contains(t, still.Reason, "low-yield-exhausted=1")
	// 45 -> 46 within the same Critical phase is NOT a re-evaluation trigger.
	creep := mdTestObs(obs.At.Add(3*time.Second), 46, resourceguard.LevelCritical, 1, 1)
	creeped := planner.Next(creep, []MemoryDirectorCandidate{flow}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, creeped.Kind)
	require.Contains(t, creeped.Reason, "low-yield-exhausted=1")

	armed := mdTestObs(obs.At.Add(4*time.Second), 33, resourceguard.LevelArmed, 1, 1)
	atArmed := planner.Next(armed, []MemoryDirectorCandidate{flow}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, atArmed.Kind) // not permitted at Armed
	require.Contains(t, atArmed.Reason, "not-permitted=1")
	reentry := mdTestObs(obs.At.Add(5*time.Second), 45, resourceguard.LevelCritical, 1, 1)
	again := planner.Next(reentry, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, again.Kind)
	require.Equal(t, "flow-1", again.Action.CandidateID)

	// (b) Candidate list change: exhausted pool-a, then a new pool-b appears in the list.
	planner2 := MemoryDirectorPlanner{Config: cfg}
	pool := mdTestCandidate("pool-a", MemoryDirectorKindPoolTrim, 1, 6)
	pool.Confidence = 95
	b := planner2.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, b.Kind)
	exhausted := planner2.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(b.Action, true, 0, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorOutcomeLowYield, exhausted.Outcome)
	stopped := planner2.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, stopped.Kind)
	newCandidate := mdTestCandidate("pool-b", MemoryDirectorKindPoolTrim, 1, 4)
	newCandidate.Confidence = 60
	withNew := planner2.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{pool, newCandidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, withNew.Kind)
	require.Equal(t, "pool-b", withNew.Action.CandidateID)

	// (c) A volatile declaration change (same ID/generation, estimate/target drift) must NOT
	// re-key a low-yield attempt: its attempt cap and cooldown survive the drift.
	planner3 := MemoryDirectorPlanner{Config: cfg}
	c := planner3.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, c.Kind)
	_ = planner3.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(c.Action, true, 0, MemoryDirectorWaitNone)})
	changed := pool
	changed.EstimateBytes = 4 * mdTestMiB
	changed.TargetBytes = mdTestMiB
	changedBack := planner3.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{changed}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, changedBack.Kind)
	require.Contains(t, changedBack.Reason, "low-yield-exhausted=1")

	// (c2) A REAL positive release is the declaration-sensitive continuation: after crediting
	// actual bytes, the holder's changed next offer for the same stable condition continues
	// immediately (and keeps the same condition key).
	planner3b := MemoryDirectorPlanner{Config: MemoryDirectorConfig{
		LowYieldCooldown: 10 * time.Second, LowYieldMaxAttempts: 1, SuccessCooldown: time.Hour,
	}}
	act3b := planner3b.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act3b.Kind)
	shrunk := pool
	shrunk.EstimateBytes = 4 * mdTestMiB
	continued := planner3b.Next(obs.Later(time.Second), []MemoryDirectorCandidate{shrunk},
		[]MemoryDirectorReceipt{mdTestReceipt(act3b.Action, true, 4, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorDecisionAction, continued.Kind,
		"a real positive release followed by the holder's changed next offer must continue")
	require.Equal(t, shrunk.EstimateBytes, continued.Action.EstimateBytes)
	require.Equal(t, act3b.DedupKey, continued.DedupKey,
		"the stable identity/epoch key is reused; it no longer includes volatile estimate/target")

	// (d) New generation: an old-generation candidate is never selected, a new-generation
	// candidate is re-reviewed and may act again.
	planner4 := MemoryDirectorPlanner{Config: cfg}
	d := planner4.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, d.Kind)
	_ = planner4.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(d.Action, true, 0, MemoryDirectorWaitNone)})
	staleObs := mdTestObs(obs.At.Add(2*time.Second), 45, resourceguard.LevelCritical, 2, 1)
	staleOnly := planner4.Next(staleObs, []MemoryDirectorCandidate{pool}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, staleOnly.Kind)
	require.Contains(t, staleOnly.Reason, "stale-generation=1")
	pool2 := pool
	pool2.Generation = 2
	regenerated := planner4.Next(staleObs, []MemoryDirectorCandidate{pool, pool2}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, regenerated.Kind)
	require.Equal(t, uint64(2), regenerated.Action.Generation, "old generation must not be selected")

	// (e) PolicyVersion change re-opens the candidate.
	planner5 := MemoryDirectorPlanner{Config: cfg}
	e := planner5.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, e.Kind)
	_ = planner5.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(e.Action, true, 0, MemoryDirectorWaitNone)})
	policyObs := mdTestObs(obs.At.Add(2*time.Second), 45, resourceguard.LevelCritical, 1, 1)
	policyObs.PolicyVersion = 8
	policyAgain := planner5.Next(policyObs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, policyAgain.Kind)
}

// Test class 5: identical inputs give identical Decisions (including IDs, dedup keys and
// the full log row); copying the planner value and advancing the copies gives equal
// results. The Decision rows chain actionID -> candidate/source/budgetVersion ->
// generation -> receipt -> fresh re-measure -> continuation/stop.
func TestMemoryDirectorReplayDeterministicAndLogChain(t *testing.T) {
	base := time.Unix(1800000800, 0).UTC()

	run := func() []MemoryDirectorDecision {
		planner := MemoryDirectorPlanner{}
		obs45 := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)
		obs45.BudgetVersion = 21
		reset := mdTestCandidate("crisis-reset", MemoryDirectorKindNetworkReset, 1, 4)
		reset.Owner = "network"
		reset.Confidence = 90
		reset.CostRank = 5
		d0 := planner.Next(obs45, []MemoryDirectorCandidate{reset}, nil)

		obs41 := mdTestObs(base.Add(time.Second), 41, resourceguard.LevelCritical, 1, 1)
		obs41.BudgetVersion = 22
		d1 := planner.Next(obs41, []MemoryDirectorCandidate{reset},
			[]MemoryDirectorReceipt{mdTestReceipt(d0.Action, true, 0, MemoryDirectorWaitNone)})

		obs46 := mdTestObs(base.Add(2*time.Second), 46, resourceguard.LevelCritical, 1, 1)
		obs46.BudgetVersion = 23
		shrink := mdTestCandidate("shrink-tun", MemoryDirectorKindPoolTrim, 1, 6)
		shrink.Owner = "tun"
		shrink.Confidence = 85
		d2 := planner.Next(obs46, []MemoryDirectorCandidate{reset, shrink}, nil)

		obs47 := mdTestObs(base.Add(3*time.Second), 47, resourceguard.LevelCritical, 1, 1)
		obs47.BudgetVersion = 24
		success := mdTestReceipt(d2.Action, true, 6, MemoryDirectorWaitNone)
		success.ObjectRetired = true
		success.PagesReturnedBytes = 6 * mdTestMiB
		d3 := planner.Next(obs47, []MemoryDirectorCandidate{reset, shrink}, []MemoryDirectorReceipt{success})

		obs29 := mdTestObs(base.Add(4*time.Second), 29, resourceguard.LevelNormal, 1, 1)
		obs29.BudgetVersion = 25
		d4 := planner.Next(obs29, []MemoryDirectorCandidate{reset, shrink}, nil)

		obs45b := mdTestObs(base.Add(5*time.Second), 45, resourceguard.LevelCritical, 1, 1)
		obs45b.BudgetVersion = 26
		d5 := planner.Next(obs45b, []MemoryDirectorCandidate{reset, shrink}, nil)
		return []MemoryDirectorDecision{d0, d1, d2, d3, d4, d5}
	}

	firstRun := run()
	secondRun := run()
	require.Equal(t, firstRun, secondRun)
	require.Len(t, firstRun, 6)

	d0, d1, d2, d3, d4, d5 := firstRun[0], firstRun[1], firstRun[2], firstRun[3], firstRun[4], firstRun[5]
	require.Equal(t, MemoryDirectorDecisionAction, d0.Kind)
	require.Equal(t, MemoryDirectorDecisionWait, d1.Kind)
	require.Equal(t, MemoryDirectorOutcomeLowYield, d1.Outcome)
	require.Equal(t, MemoryDirectorDecisionAction, d2.Kind)
	require.Equal(t, "shrink-tun", d2.Action.CandidateID)
	require.Equal(t, MemoryDirectorDecisionWait, d3.Kind)
	require.Equal(t, MemoryDirectorOutcomeSuccess, d3.Outcome)
	require.Equal(t, MemoryDirectorDecisionStop, d4.Kind)
	require.Equal(t, MemoryDirectorDecisionAction, d5.Kind)

	// Chain for the first action: action row -> receipt row with the same ID/candidate/
	// generation -> fresh footprint (41 MiB) -> continuation (the new action at 46).
	require.Equal(t, d0.ActionID, d1.Receipt.ActionID)
	require.Equal(t, d0.Action.CandidateID, d1.Receipt.CandidateID)
	require.Equal(t, d0.Action.Generation, d1.Receipt.Generation)
	require.Equal(t, MemoryDirectorKindNetworkReset, d0.Action.Kind)
	require.Equal(t, "network", d0.Action.Owner)
	require.Equal(t, MemoryDirectorSourceOrdinary, d0.Action.Source)
	require.Equal(t, resourceguard.BudgetVersion(21), d0.Action.BudgetVersion)
	require.Equal(t, uint64(41*mdTestMiB), d1.Obs.FootprintBytes)
	require.Equal(t, d0.ActionID, d1.ActionID, "the receipt step is about the action it closes")
	require.NotEqual(t, d0.ActionID, d2.ActionID)

	// Chain for the second action: action -> receipt (same ID) -> re-measure 47 -> normal stop.
	require.Equal(t, d2.ActionID, d3.Receipt.ActionID)
	require.Equal(t, d2.Action.Generation, d3.Receipt.Generation)
	require.Equal(t, uint64(47*mdTestMiB), d3.Obs.FootprintBytes)
	require.Equal(t, 6*mdTestMiB, d3.CreditedBytes)
	require.Equal(t, resourceguard.BudgetVersion(24), d3.BudgetVersion)
	require.Equal(t, MemoryDirectorSignalPressureChange, d4.DeadlineSignal)
	require.Contains(t, d4.Reason, "pressure level normal")
	// After the level re-entry the exhausted reset candidate is re-evaluated (new epoch).
	require.Equal(t, MemoryDirectorDecisionAction, d5.Kind)

	// Every row is JSON-marshalable so a diagnostic sink can store the whole log row.
	raw, err := json.Marshal(firstRun)
	require.NoError(t, err)
	require.Contains(t, string(raw), d0.ActionID)
	require.Contains(t, string(raw), d2.ActionID)

	// Value-copy semantics: copy the planner mid-stream and advance both copies with the
	// same input; both decisions and their states must be identical.
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)
	pool := mdTestCandidate("pool-a", MemoryDirectorKindPoolTrim, 1, 6)
	act := planner.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	clone := planner
	receipt := mdTestReceipt(act.Action, true, 2, MemoryDirectorWaitNone)
	fromOriginal := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{receipt})
	fromClone := clone.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool}, []MemoryDirectorReceipt{receipt})
	require.Equal(t, fromOriginal, fromClone)
	require.Equal(t, planner.CreditedBytes(), clone.CreditedBytes())
	require.Equal(t, 2*mdTestMiB, planner.CreditedBytes())
	remainingOriginal, _ := planner.RemainingEstimate("pool-a", 1)
	remainingClone, _ := clone.RemainingEstimate("pool-a", 1)
	require.Equal(t, remainingOriginal, remainingClone)
}

// Test class 6a: explicit cancellation and stale/late receipts. After a cancel, a level
// revocation, or a generation change, the old action's receipt is ignored (no credit, no
// old-generation action). A receipt with matching ActionID but wrong generation is also
// ignored while the action is still pending.
func TestMemoryDirectorCancelAndGenerationChangeIgnoreLateReceipts(t *testing.T) {
	base := time.Unix(1800000900, 0).UTC()
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)
	flow := mdTestCandidate("flow-a", MemoryDirectorKindRetireFlow, 1, 3)

	// (a) Explicit CancelPending.
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{FailureCooldown: 10 * time.Second}}
	act := planner.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act.Kind)
	cancelled := planner.CancelPending("test revocation", obs.At.Add(time.Second))
	require.Equal(t, MemoryDirectorOutcomeCancelled, cancelled.Outcome)
	require.Equal(t, act.ActionID, cancelled.ActionID)
	require.Equal(t, MemoryDirectorDecisionWait, cancelled.Kind)
	require.Contains(t, cancelled.Reason, "test revocation")
	late := mdTestReceipt(act.Action, true, 3, MemoryDirectorWaitNone)
	afterLate := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{late})
	require.False(t, afterLate.ReceiptApplied)
	require.Equal(t, 1, afterLate.IgnoredReceipts)
	require.Zero(t, afterLate.CreditedBytes)
	require.Zero(t, planner.CreditedBytes())
	require.NotEqual(t, MemoryDirectorDecisionAction, afterLate.Kind)

	// (b) Automatic revocation when the pressure level falls below the kind's permission.
	planner2 := MemoryDirectorPlanner{}
	act2 := planner2.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act2.Kind)
	armed := mdTestObs(obs.At.Add(time.Second), 33, resourceguard.LevelArmed, 1, 1)
	revoked := planner2.Next(armed, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorOutcomeCancelled, revoked.Outcome)
	require.Equal(t, act2.ActionID, revoked.ActionID)
	require.Equal(t, MemoryDirectorDecisionStop, revoked.Kind)
	require.Contains(t, revoked.Reason, "revoked")
	late2 := mdTestReceipt(act2.Action, true, 3, MemoryDirectorWaitNone)
	afterRevoke := planner2.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{late2})
	require.False(t, afterRevoke.ReceiptApplied)
	require.Zero(t, afterRevoke.CreditedBytes)
	require.Zero(t, planner2.CreditedBytes())

	// (c) Generation change abandons the pending action; the old generation candidate is
	// never selected and the new generation is reviewed from scratch.
	planner3 := MemoryDirectorPlanner{}
	act3 := planner3.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act3.Kind)
	gen2Obs := mdTestObs(obs.At.Add(time.Second), 45, resourceguard.LevelCritical, 2, 1)
	flow2 := flow
	flow2.Generation = 2
	crossed := planner3.Next(gen2Obs, []MemoryDirectorCandidate{flow, flow2}, nil)
	require.Equal(t, MemoryDirectorOutcomeCancelled, crossed.Outcome)
	require.Equal(t, act3.ActionID, crossed.ActionID)
	require.NotEqual(t, MemoryDirectorDecisionAction, crossed.Kind)
	late3 := mdTestReceipt(act3.Action, true, 3, MemoryDirectorWaitNone)
	afterGen := planner3.Next(gen2Obs.Later(time.Second), []MemoryDirectorCandidate{flow, flow2}, []MemoryDirectorReceipt{late3})
	require.False(t, afterGen.ReceiptApplied)
	require.Zero(t, afterGen.CreditedBytes)
	require.Equal(t, MemoryDirectorDecisionAction, afterGen.Kind)
	require.Equal(t, uint64(2), afterGen.Action.Generation)

	// (c2) A receipt for the old-generation action arriving together with the first
	// new-generation observation is ignored: the action is abandoned, not credited.
	planner3b := MemoryDirectorPlanner{}
	act3b := planner3b.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act3b.Kind)
	sameCall := planner3b.Next(gen2Obs, []MemoryDirectorCandidate{flow, flow2},
		[]MemoryDirectorReceipt{mdTestReceipt(act3b.Action, true, 3, MemoryDirectorWaitNone)})
	require.False(t, sameCall.ReceiptApplied)
	require.Equal(t, 1, sameCall.IgnoredReceipts)
	require.Equal(t, MemoryDirectorOutcomeCancelled, sameCall.Outcome)
	require.Zero(t, sameCall.CreditedBytes)
	require.Equal(t, act3b.ActionID, sameCall.ActionID)

	// (d) Matching ActionID but stale generation while pending: ignored, pending stays.
	planner4 := MemoryDirectorPlanner{}
	act4 := planner4.Next(obs, []MemoryDirectorCandidate{flow}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act4.Kind)
	wrongGen := mdTestReceipt(act4.Action, true, 3, MemoryDirectorWaitNone)
	wrongGen.Generation = 99
	ignored := planner4.Next(obs.Later(time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{wrongGen})
	require.False(t, ignored.ReceiptApplied)
	require.Equal(t, act4.ActionID, ignored.PendingActionID)
	require.Zero(t, ignored.CreditedBytes)
	require.Equal(t, MemoryDirectorDecisionWait, ignored.Kind)
	// The correct-generation receipt is still applied exactly once.
	good := mdTestReceipt(act4.Action, true, 3, MemoryDirectorWaitNone)
	applied := planner4.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{flow}, []MemoryDirectorReceipt{good})
	require.True(t, applied.ReceiptApplied)
	require.Equal(t, 3*mdTestMiB, applied.CreditedBytes)
}

// Test class 6b: two candidates sharing a carrier SharedGroup are never closed in
// parallel. At most one action is pending globally; a timeout makes the group uncertain for
// the rest of the level epoch; a fresh generation re-reviews the group.
func TestMemoryDirectorSharedGroupNeverClosesInParallel(t *testing.T) {
	base := time.Unix(1800001000, 0).UTC()
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{FailureCooldown: 5 * time.Second}}
	a := mdTestCandidate("flow-a", MemoryDirectorKindRetireFlow, 1, 3)
	a.SharedGroup = "carrier-1"
	a.Confidence = 90
	b := mdTestCandidate("flow-b", MemoryDirectorKindRetireFlow, 1, 3)
	b.SharedGroup = "carrier-1"
	b.Confidence = 80

	first := planner.Next(obs, []MemoryDirectorCandidate{a, b}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, "flow-a", first.Action.CandidateID)
	require.Equal(t, "carrier-1", first.Action.SharedGroup)

	// The other candidate of the same carrier is available and eligible, but the first
	// action is still unresolved: no second action in parallel.
	second := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{a, b}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, second.Kind)
	require.Equal(t, MemoryDirectorDecisionWait, second.Kind)
	require.Equal(t, first.ActionID, second.PendingActionID)
	require.Empty(t, second.Action.ActionID)

	// Timeout (outcome unknown) blocks the whole SharedGroup for this level epoch.
	timeout := mdTestReceipt(first.Action, true, 0, MemoryDirectorWaitTimeout)
	blocked := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{a, b}, []MemoryDirectorReceipt{timeout})
	require.True(t, blocked.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeTimedOut, blocked.Outcome)
	require.NotEqual(t, MemoryDirectorDecisionAction, blocked.Kind)
	blocked2 := planner.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{a, b}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, blocked2.Kind)
	require.Contains(t, blocked2.Reason, "shared-group-uncertain=2")
	require.Zero(t, planner.CreditedBytes())

	// A late success receipt for the timed-out action is ignored AND still no other
	// same-group action is allowed in this epoch.
	late := mdTestReceipt(first.Action, true, 3, MemoryDirectorWaitNone)
	lateNext := planner.Next(obs.Later(4*time.Second), []MemoryDirectorCandidate{a, b}, []MemoryDirectorReceipt{late})
	require.False(t, lateNext.ReceiptApplied)
	require.Zero(t, lateNext.CreditedBytes)
	require.NotEqual(t, MemoryDirectorDecisionAction, lateNext.Kind)

	// A new generation re-reviews the group.
	gen2Obs := mdTestObs(obs.At.Add(5*time.Second), 46, resourceguard.LevelCritical, 2, 1)
	a2 := a
	a2.Generation = 2
	b2 := b
	b2.Generation = 2
	fresh := planner.Next(gen2Obs, []MemoryDirectorCandidate{a2, b2}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, fresh.Kind)
	require.Equal(t, uint64(2), fresh.Action.Generation)
	require.Equal(t, "flow-a", fresh.Action.CandidateID)
}

// Test class 6c: a backward observation clock is rejected without mutating state (a held
// pending action is still there, nothing is credited or lost).
func TestMemoryDirectorClockRegressionIsRejected(t *testing.T) {
	base := time.Unix(1800001100, 0).UTC()
	planner := MemoryDirectorPlanner{}
	pool := mdTestCandidate("pool-clock", MemoryDirectorKindPoolTrim, 1, 6)
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 1, 1)
	first := planner.Next(obs, []MemoryDirectorCandidate{pool}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)

	staleObs := obs
	staleObs.At = base.Add(-time.Second)
	stale := planner.Next(staleObs, []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(first.Action, true, 6, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorDecisionWait, stale.Kind)
	require.Contains(t, stale.Reason, "precedes")
	require.False(t, stale.ReceiptApplied)
	require.Zero(t, planner.CreditedBytes())
	require.Equal(t, first.ActionID, stale.ActionID)

	ok := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{pool},
		[]MemoryDirectorReceipt{mdTestReceipt(first.Action, true, 6, MemoryDirectorWaitNone)})
	require.True(t, ok.ReceiptApplied)
	require.Equal(t, 6*mdTestMiB, ok.CreditedBytes)
}

// Test class 6d: a stale-generation candidate is never selected when a fresh-generation
// candidate exists; this is the test that makes an overlay mutation deleting the
// candidate.Generation filter fail (the older generation would sort first and be chosen).
func TestMemoryDirectorStaleGenerationCandidateIsNeverSelected(t *testing.T) {
	base := time.Unix(1800001200, 0).UTC()
	planner := MemoryDirectorPlanner{}
	old := mdTestCandidate("shared-id", MemoryDirectorKindPoolTrim, 1, 6)
	fresh := old
	fresh.Generation = 2
	obs := mdTestObs(base, 45, resourceguard.LevelCritical, 2, 1)

	decision := planner.Next(obs, []MemoryDirectorCandidate{old, fresh}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, uint64(2), decision.Action.Generation)
	require.Equal(t, fresh.ID, decision.Action.CandidateID)
}
