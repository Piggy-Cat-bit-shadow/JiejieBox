package oomkiller

// The plannner's attempts slice is keyed by the candidate's condition key. DNS and TUN use
// one stable candidate ID, but every retired flow has its own candidate ID
// (route-flow:owner:flow:generation) and flow identities are monotonic, never reused.
// A successful FlowRetire receipt is ObjectRetired (release-pending / pages-pending), and
// used to leave one memoryDirectorAttempt entry behind for every retired flow for the rest
// of the level epoch. Next clones the entire attempts slice on every call
// (clonePrivate), so that leak also grows per-poll work. The same level epoch can last for
// a long sustained Triggered episode (v0.1.68: 23 minutes, 28 flow returns, same epoch).
//
// The fix is narrow: an attempt marked Retired is pruned only when its candidate ID is no
// longer in the offered candidate list. Flow IDs are never reused, so nothing can observe
// its suppression state again; while the candidate is still offered (existing
// PagesPendingSettlementWindow test) the exhausted state is kept.

import (
	"fmt"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func memoryDirectorFlowAttemptsTestCandidate(index int) MemoryDirectorCandidate {
	return MemoryDirectorCandidate{
		ID:            fmt.Sprintf("route-flow:1:%d:6", 100000+index),
		Kind:          MemoryDirectorKindRetireFlow,
		Owner:         "route-connection-manager",
		Generation:    1,
		EstimateBytes: 32768,
		Confidence:    40,
		CostRank:      100,
		Available:     true,
	}
}

func TestMemoryDirectorRetiredFlowAttemptsDoNotAccumulate(t *testing.T) {
	base := time.Unix(1800010000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)

	const flows = 24
	var receipts []MemoryDirectorReceipt
	for index := 0; index < flows; index++ {
		candidate := memoryDirectorFlowAttemptsTestCandidate(index)
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, receipts)
		if decision.Kind != MemoryDirectorDecisionAction {
			// The previous release-pending receipt opens the two-second global settlement
			// window and the default 15-second Flow retirement cadence. This test is about
			// attempt pruning, so advance past both before offering the next Flow.
			obs = obs.Later(memoryDirectorDefaultFlowRetireInterval + time.Second)
			decision = planner.Next(obs, []MemoryDirectorCandidate{candidate}, receipts)
			receipts = nil
		}
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, "flow %d: %s", index, decision.Reason)
		require.Equal(t, candidate.ID, decision.Action.CandidateID)
		receipts = []MemoryDirectorReceipt{{
			ActionID: decision.Action.ActionID, CandidateID: decision.Action.CandidateID,
			Generation: decision.Action.Generation, Executed: true, OwnerCalled: true,
			ObjectRetired: true, PagesReturnedKnown: false,
			WaitKind: MemoryDirectorWaitReleasePending, ReceivedAt: obs.At,
		}}
		// Time passes: a fresh observation is required after the settle window.
		obs = obs.Later(3 * time.Second)
	}
	// Consume the last flow's receipt with no candidate offered.
	last := planner.Next(obs, nil, receipts)
	require.True(t, last.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeReleaseWait, last.Outcome)

	require.LessOrEqual(t, len(planner.attempts), 1,
		"retired flow attempts must not accumulate for the lifetime of a Triggered epoch")
}

// The existing PagesPendingSettlementWindow guarantee is preserved: while the same
// candidate is still offered after the settle window, its retired/pending attempt remains
// exhausted and a different candidate is selected.
func TestMemoryDirectorRetiredAttemptStillSuppressedWhileOffered(t *testing.T) {
	base := time.Unix(1800011000, 0).UTC()
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{SettleWindow: 2 * time.Second}}
	instance := mdTestCandidate("old-instance", MemoryDirectorKindIdleInstance, 1, 6)
	other := mdTestCandidate("pool-b", MemoryDirectorKindPoolTrim, 1, 4)
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)

	act := planner.Next(obs, []MemoryDirectorCandidate{instance}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, act.Kind)
	pages := mdTestReceipt(act.Action, true, 0, MemoryDirectorWaitNone)
	pages.ObjectRetired = true
	pages.PagesReturnedKnown = false
	wait := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{instance}, []MemoryDirectorReceipt{pages})
	require.Equal(t, MemoryDirectorOutcomePagesPending, wait.Outcome)
	after := planner.Next(obs.Later(3*time.Second), []MemoryDirectorCandidate{instance, other}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, after.Kind)
	require.Equal(t, "pool-b", after.Action.CandidateID,
		"an offered retired candidate keeps its exhausted state and must not be re-selected")
}
