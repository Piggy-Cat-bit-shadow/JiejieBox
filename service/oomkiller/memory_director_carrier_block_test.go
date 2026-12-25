package oomkiller

// Codex r2 blockers (DIR-03 / DBG-01 / PERF-01): shared-carrier uncertainty blocks also
// accumulated per carrier generation. The counterexample builds 500 different generations of
// one shared carrier owner through the production memoryDirectorFlowCandidate, times each one
// out and then submits a complete empty snapshot: attempts=0, expired=64, blocks=500; Next
// cloned all 500 blocks on every call.
//
// The block is kept for a live shared group, but the group identity is the carrier generation
// (carrier-<ownerID>-<carrierGeneration>; LazyOutbound's generation is its monotonic build
// counter). Once a complete snapshot offers a newer generation of the SAME carrier owner and
// no sibling of the blocked group remains, the old generation has exited and its block is
// dropped. A block is also kept while an unresolved flow return still holds the group, and no
// block is pruned from an incomplete snapshot. Non-carrier blocks (DNS/TUN exclusion groups
// and opaque test groups) are never pruned by this rule.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func memoryDirectorCarrierTestCandidate(t *testing.T, observationGeneration, flowID, carrierOwner, carrierGeneration uint64) MemoryDirectorCandidate {
	t.Helper()
	candidate, ok := memoryDirectorFlowCandidate(adapter.FlowObservation{
		ID: flowID, OwnerID: 1, Generation: 6,
		Carrier:           adapter.CarrierReference{OwnerID: carrierOwner, Generation: carrierGeneration},
		CopyEstimateKnown: true, EstimatedCopyBytes: 32768,
	}, observationGeneration)
	require.True(t, ok)
	return candidate
}

func memoryDirectorCarrierTimeoutReceipt(action MemoryDirectorAction, now time.Time) MemoryDirectorReceipt {
	return MemoryDirectorReceipt{
		ActionID: action.ActionID, CandidateID: action.CandidateID, Generation: action.Generation,
		OwnerCalled: true, Executed: true, WaitKind: MemoryDirectorWaitTimeout, ReceivedAt: now,
	}
}

// Literal r2 counterexample: 500 generations of one carrier owner, each timed out, then a
// complete empty snapshot. The superseded generations' blocks are dropped when the next
// generation is offered; at most the newest generation's block may remain.
func TestMemoryDirectorCarrierGenerationTimeoutChurnBlocksBounded(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800014000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, uint64(index+1), 1, uint64(index+1))
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		require.Equal(t, candidate.SharedGroup, decision.Action.SharedGroup)
		action := decision.Action
		obs = obs.Later(time.Millisecond)
		timedOut := planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(action, obs.At)})
		require.Equal(t, MemoryDirectorOutcomeTimedOut, timedOut.Outcome)
		obs = obs.Later(time.Second)
		require.LessOrEqual(t, len(planner.blocks), 1,
			"only the current carrier generation's block may remain (step %d)", index)
	}
	planner.Next(obs, nil, nil)
	require.LessOrEqual(t, len(planner.blocks), 1, "500 generations must not leave 500 carrier blocks")
	require.Zero(t, len(planner.attempts))
	require.LessOrEqual(t, len(planner.expired), memoryDirectorExpiredActionLimit, "expired remains hard-capped at 64")
	t.Logf("after 500 carrier generations: blocks=%d attempts=%d expired=%d", len(planner.blocks), len(planner.attempts), len(planner.expired))
}

// The same bound for a cancelled (rather than timed-out) carrier action.
func TestMemoryDirectorCarrierGenerationCancelChurnBlocksBounded(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800015000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, uint64(index+1), 1, uint64(index+1))
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		obs = obs.Later(time.Millisecond)
		planner.CancelPending("carrier generation cancel churn", obs.At)
		obs = obs.Later(time.Second)
		require.LessOrEqual(t, len(planner.blocks), 1, "step %d", index)
	}
	planner.Next(obs, nil, nil)
	require.LessOrEqual(t, len(planner.blocks), 1)
	t.Logf("after 500 carrier-generation cancels: blocks=%d attempts=%d", len(planner.blocks), len(planner.attempts))
}

// A block is kept while a sibling candidate of the same shared group is still offered, even
// if a newer carrier generation is also present. The newer generation is not blocked (it is
// a different shared group) and may proceed.
func TestMemoryDirectorCarrierBlockKeptWhileSiblingOffered(t *testing.T) {
	base := time.Unix(1800016000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	a := memoryDirectorCarrierTestCandidate(t, obs.Generation, 1, 1, 1)
	b := memoryDirectorCarrierTestCandidate(t, obs.Generation, 2, 1, 1)
	nextGen := memoryDirectorCarrierTestCandidate(t, obs.Generation, 3, 1, 2)

	first := planner.Next(obs, []MemoryDirectorCandidate{a, b}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	require.Equal(t, a.ID, first.Action.CandidateID)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(first.Action, obs.At)})

	obs = obs.Later(time.Second)
	after := planner.Next(obs, []MemoryDirectorCandidate{a, b, nextGen}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind, after.Reason)
	require.Equal(t, nextGen.ID, after.Action.CandidateID,
		"the newer carrier generation is a different shared group and is not blocked")
	require.Len(t, planner.blocks, 1, "the sibling of the blocked generation keeps its block")
	require.Equal(t, a.SharedGroup, planner.blocks[0].Group)
}

// Once the blocked generation has no sibling and the complete snapshot offers a newer
// generation of the same carrier owner, the old block is dropped (the new generation was
// already allowed; the old group is gone).
func TestMemoryDirectorSupersededCarrierGenerationBlockPruned(t *testing.T) {
	base := time.Unix(1800016500, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	old := memoryDirectorCarrierTestCandidate(t, obs.Generation, 1, 1, 1)
	newGen := memoryDirectorCarrierTestCandidate(t, obs.Generation, 2, 1, 2)

	first := planner.Next(obs, []MemoryDirectorCandidate{old}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(first.Action, obs.At)})
	require.Len(t, planner.blocks, 1)

	obs = obs.Later(time.Second)
	after := planner.Next(obs, []MemoryDirectorCandidate{newGen}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind, after.Reason)
	require.Equal(t, newGen.ID, after.Action.CandidateID)
	require.Empty(t, planner.blocks, "the superseded carrier generation block must be dropped")
}

// A newer generation of a DIFFERENT carrier owner is not exit evidence for this carrier.
func TestMemoryDirectorCarrierBlockNotPrunedByDifferentCarrierOwner(t *testing.T) {
	base := time.Unix(1800017000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	mine := memoryDirectorCarrierTestCandidate(t, obs.Generation, 1, 1, 1)
	otherOwner := memoryDirectorCarrierTestCandidate(t, obs.Generation, 2, 2, 1)

	first := planner.Next(obs, []MemoryDirectorCandidate{mine}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(first.Action, obs.At)})

	obs = obs.Later(time.Second)
	after := planner.Next(obs, []MemoryDirectorCandidate{otherOwner}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind, after.Reason)
	require.Equal(t, otherOwner.ID, after.Action.CandidateID)
	require.Len(t, planner.blocks, 1, "another carrier owner's generation says nothing about this carrier")
	require.Equal(t, mine.SharedGroup, planner.blocks[0].Group)
}

// An incomplete snapshot cannot prove a generation exited, even if a newer generation is in
// the partial candidate list: the block stays. A later complete snapshot with the newer
// generation drops the old block.
func TestMemoryDirectorCarrierBlockKeptWhileSnapshotIncomplete(t *testing.T) {
	base := time.Unix(1800017500, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	old := memoryDirectorCarrierTestCandidate(t, obs.Generation, 1, 1, 1)

	first := planner.Next(obs, []MemoryDirectorCandidate{old}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(first.Action, obs.At)})

	obs = obs.Later(time.Second)
	incomplete := obs
	incomplete.CandidatesIncomplete = true
	planner.Next(incomplete, nil, nil)
	require.Len(t, planner.blocks, 1, "an incomplete snapshot prunes no carrier block")

	obs = obs.Later(time.Second)
	newGen := memoryDirectorCarrierTestCandidate(t, obs.Generation, 2, 1, 2)
	after := planner.Next(obs, []MemoryDirectorCandidate{newGen}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind, after.Reason)
	require.Empty(t, planner.blocks, "a later complete snapshot with the new generation drops the old block")
}

// An unresolved flow return for the blocked carrier group keeps the block even when a newer
// generation is offered and no sibling candidate remains.
func TestMemoryDirectorCarrierBlockKeptWhileReturnPending(t *testing.T) {
	base := time.Unix(1800018000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	old := memoryDirectorCarrierTestCandidate(t, obs.Generation, 1, 1, 1)

	first := planner.Next(obs, []MemoryDirectorCandidate{old}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind, first.Reason)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(first.Action, obs.At)})

	obs = obs.Later(time.Second)
	newGen := memoryDirectorCarrierTestCandidate(t, obs.Generation, 2, 1, 2)
	obs.PendingReturnSharedGroups = []string{old.SharedGroup}
	after := planner.Next(obs, []MemoryDirectorCandidate{newGen}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind, after.Reason)
	require.Len(t, planner.blocks, 1, "an unresolved flow return still holds the carrier group")
	require.Equal(t, old.SharedGroup, planner.blocks[0].Group)
}

// Wiring: an accepted flow retirement carries its action's SharedGroup into the flow-return
// ledger; unresolved records expose it to the planner, and a terminal completion releases it.
func TestMemoryDirectorPendingFlowReturnSharedGroupsLedger(t *testing.T) {
	fixture, _, clock := newObservedTimer(t)
	timer := fixture.adaptiveTimer
	now := *clock
	timer.observationSeq.Store(25)
	action := MemoryDirectorAction{
		ActionID: "carrier-return-a", CandidateID: "route-flow:1:1:6",
		Kind: MemoryDirectorKindRetireFlow, Generation: 1, SharedGroup: "carrier-1-1",
	}
	watcher := timer.memoryDirectorAddFlowReturnLocked(action,
		adapter.FlowRetirePermit{OwnerID: 1, FlowID: 1, Generation: 6, PermissionVersion: 1},
		adapter.FlowRetireReceipt{Status: adapter.FlowRetireAccepted}, now)
	require.True(t, watcher)
	record := timer.memoryDirectorFlowReturnByIDLocked(action.ActionID)
	require.NotNil(t, record)
	require.Equal(t, "carrier-1-1", record.SharedGroup)
	require.Equal(t, []string{"carrier-1-1"}, timer.memoryDirectorPendingFlowReturnSharedGroupsLocked())

	completedAt := now.Add(time.Second)
	record.CompletedAt = &completedAt
	require.Empty(t, timer.memoryDirectorPendingFlowReturnSharedGroupsLocked(),
		"a terminally completed return no longer holds the carrier group")
}

// Stable-phase cost after 500 carrier generations vs a zero-history control.
func TestMemoryDirectorCarrierGenerationChurnStableCost(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800018500, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, uint64(index+1), 1, uint64(index+1))
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		action := decision.Action
		obs = obs.Later(time.Millisecond)
		planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(action, obs.At)})
		obs = obs.Later(time.Second)
	}
	planner.Next(obs, nil, nil)
	control := MemoryDirectorPlanner{}
	churned := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			planner.Next(obs, nil, nil)
		}
	})
	baseline := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			control.Next(obs, nil, nil)
		}
	})
	t.Logf("stable after 500 carrier generations: blocks=%d %d ns/op %d allocs/op %d B/op",
		len(planner.blocks), churned.NsPerOp(), churned.AllocsPerOp(), churned.AllocedBytesPerOp())
	t.Logf("zero-history control: %d ns/op %d allocs/op %d B/op",
		baseline.NsPerOp(), baseline.AllocsPerOp(), baseline.AllocedBytesPerOp())
	require.LessOrEqual(t, len(planner.blocks), 1)
	require.Less(t, churned.AllocedBytesPerOp(), baseline.AllocedBytesPerOp()*200,
		"stable cost must be bounded by the remaining capped state, not the 500-generation history")
}
