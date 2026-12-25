package oomkiller

// Codex r4 blocker 3 (cross-owner carrier history): 500 DIFFERENT CarrierOwners each timed
// out and became absent, so the previous same-owner "higher generation" rule never fired and
// blocks stayed 500. This file covers the owner-lifecycle evidence and the bounded fallback:
//
//   - adapter.CarrierLeaseObservations (all-state, includes the terminal "closed" state and
//     the owner's monotonic generation) is wired from the outbound manager to the timer and
//     passed as MemoryDirectorObs.CarrierStates/CarrierStatesComplete.
//   - A terminal owner, a higher generation, or an owner absent from a COMPLETE owner snapshot
//     drops the block (after the sibling/pending-return checks).
//   - A present, non-terminal, same-generation owner is live (even if idle) and keeps its
//     block regardless of age.
//   - With no owner evidence at all, a carrier block has an explicit bounded protection
//     lifetime (memoryDirectorCarrierBlockProtection = two flow-return timeouts); a churn of
//     different owners therefore reaches a steady bounded block count instead of growing.
//   - Live siblings, unresolved returns and incomplete snapshots always keep the block.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

func memoryDirectorCarrierBlockAfterTimeout(t *testing.T, base time.Time, carrierOwner uint64) (MemoryDirectorPlanner, MemoryDirectorObs, MemoryDirectorCandidate) {
	t.Helper()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, 1, carrierOwner, 1)
	decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	obs = obs.Later(time.Millisecond)
	planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(decision.Action, obs.At)})
	require.Len(t, planner.blocks, 1)
	return planner, obs.Later(time.Second), candidate
}

func TestMemoryDirectorCarrierOwnerTerminalStatePrunesBlock(t *testing.T) {
	planner, obs, _ := memoryDirectorCarrierBlockAfterTimeout(t, time.Unix(1800019000, 0).UTC(), 1)
	obs.CarrierStates = []MemoryDirectorCarrierState{{OwnerID: 1, Generation: 1, Terminal: true}}
	obs.CarrierStatesComplete = true
	planner.Next(obs, nil, nil)
	require.Empty(t, planner.blocks, "a terminal carrier owner (closed, cannot build/dial again) is exit evidence")
}

func TestMemoryDirectorCarrierOwnerHigherGenerationPrunesBlock(t *testing.T) {
	planner, obs, _ := memoryDirectorCarrierBlockAfterTimeout(t, time.Unix(1800019500, 0).UTC(), 1)
	obs.CarrierStates = []MemoryDirectorCarrierState{{OwnerID: 1, Generation: 2}}
	obs.CarrierStatesComplete = true
	planner.Next(obs, nil, nil)
	require.Empty(t, planner.blocks, "the owner's all-state ledger generation supersedes the blocked generation")
}

func TestMemoryDirectorCarrierOwnerAbsentCompleteSnapshotPrunesBlock(t *testing.T) {
	planner, obs, _ := memoryDirectorCarrierBlockAfterTimeout(t, time.Unix(1800020000, 0).UTC(), 1)
	obs.CarrierStates = nil
	obs.CarrierStatesComplete = true // walked every registered outbound; owner 1 is gone
	planner.Next(obs, nil, nil)
	require.Empty(t, planner.blocks, "an owner absent from a complete owner snapshot has left the outbound manager")

	// The same absence without a complete owner snapshot is unknown, never exit.
	planner2, obs2, _ := memoryDirectorCarrierBlockAfterTimeout(t, time.Unix(1800020500, 0).UTC(), 1)
	obs2.CarrierStates = nil
	obs2.CarrierStatesComplete = false
	planner2.Next(obs2, nil, nil)
	require.Len(t, planner2.blocks, 1, "no owner snapshot means unknown, not exit")
}

func TestMemoryDirectorCarrierOwnerLiveStateKeepsBlockBeyondAge(t *testing.T) {
	planner, obs, _ := memoryDirectorCarrierBlockAfterTimeout(t, time.Unix(1800021000, 0).UTC(), 1)
	late := obs.Later(2 * memoryDirectorCarrierBlockProtection)
	late.CarrierStates = []MemoryDirectorCarrierState{{OwnerID: 1, Generation: 1, Terminal: false}}
	late.CarrierStatesComplete = true
	planner.Next(late, nil, nil)
	require.Len(t, planner.blocks, 1,
		"a present non-terminal owner at the same generation is live (possibly idle): age must not prune it")
}

func TestMemoryDirectorCarrierBlockAgeBoundWithoutOwnerEvidence(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800022000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	churn := func(start, count int) {
		for index := start; index < start+count; index++ {
			candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, uint64(index+1), uint64(index+1), 1)
			decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
			require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
			action := decision.Action
			obs = obs.Later(time.Millisecond)
			planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(action, obs.At)})
			obs = obs.Later(time.Second)
			require.LessOrEqual(t, len(planner.blocks), 64,
				"the bounded protection window caps cross-owner churn (step %d)", index)
		}
	}
	churn(0, 500)
	planner.Next(obs, nil, nil)
	require.LessOrEqual(t, len(planner.blocks), 64, "500 distinct carrier owners must not leave 500 blocks")
	require.Zero(t, len(planner.attempts))
	require.Equal(t, memoryDirectorExpiredActionLimit, len(planner.expired))
	t.Logf("after 500 different carrier owners: blocks=%d attempts=%d expired=%d", len(planner.blocks), len(planner.attempts), len(planner.expired))

	// Another 500 owners must not grow the steady-state block count.
	before := len(planner.blocks)
	churn(500, 500)
	planner.Next(obs, nil, nil)
	require.LessOrEqual(t, len(planner.blocks), 64)
	t.Logf("after 1000 different carrier owners: blocks=%d (was %d at 500)", len(planner.blocks), before)
}

func TestMemoryDirectorCarrierOwnerTerminalEvidenceChurnDropsBlocks(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800023000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, uint64(index+1), uint64(index+1), 1)
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		action := decision.Action
		obs = obs.Later(time.Millisecond)
		planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(action, obs.At)})
		obs = obs.Later(time.Second)
		// The owner reports its terminal closed state (no dial succeeds, no build starts).
		obs.CarrierStates = []MemoryDirectorCarrierState{{OwnerID: uint64(index + 1), Generation: 1, Terminal: true}}
		obs.CarrierStatesComplete = true
		planner.Next(obs, nil, nil)
		require.Empty(t, planner.blocks, "terminal owner evidence must drop the carrier block immediately (step %d)", index)
		obs.CarrierStates = nil
		obs.CarrierStatesComplete = false
	}
	require.Zero(t, len(planner.blocks))
}

func TestMemoryDirectorCarrierLateReturnKeepsBlockThenDrops(t *testing.T) {
	planner, obs, candidate := memoryDirectorCarrierBlockAfterTimeout(t, time.Unix(1800024000, 0).UTC(), 1)
	late := obs.Later(2 * memoryDirectorCarrierBlockProtection)
	late.CarrierStates = []MemoryDirectorCarrierState{{OwnerID: 1, Generation: 1, Terminal: true}}
	late.CarrierStatesComplete = true
	late.PendingReturnSharedGroups = []string{candidate.SharedGroup}
	planner.Next(late, nil, nil)
	require.Len(t, planner.blocks, 1,
		"an unresolved flow return still holds the carrier group even past the age bound and with terminal owner state")

	resolved := late.Later(time.Second)
	resolved.PendingReturnSharedGroups = nil
	planner.Next(resolved, nil, nil)
	require.Empty(t, planner.blocks, "after the return completes the terminal owner evidence drops the block")
}

// Production wiring: Service.startTimer walks the outbound manager and installs the
// all-state CarrierLeaseObserver provider; the terminal "closed" state maps to Terminal.
type memoryDirectorCarrierLeaseTestManager struct {
	adapter.OutboundManager
	outbounds []adapter.Outbound
}

func (m *memoryDirectorCarrierLeaseTestManager) Outbounds() []adapter.Outbound { return m.outbounds }

type memoryDirectorCarrierLeaseTestOutbound struct {
	adapter.Outbound
	observations []adapter.CarrierLeaseObservation
}

func (o *memoryDirectorCarrierLeaseTestOutbound) CarrierLeaseObservations() []adapter.CarrierLeaseObservation {
	return o.observations
}

func TestServiceStartTimerWiresCarrierLeaseObserverStates(t *testing.T) {
	owner := &memoryDirectorCarrierLeaseTestOutbound{observations: []adapter.CarrierLeaseObservation{{
		Reference: adapter.CarrierReference{OwnerID: 7, Generation: 3},
		State:     "closed",
	}}}
	manager := &memoryDirectorCarrierLeaseTestManager{outbounds: []adapter.Outbound{owner}}
	ctx := singservice.ContextWithRegistry(context.Background(), singservice.NewRegistry())
	ctx = singservice.ContextWith[adapter.OutboundManager](ctx, manager)
	created, err := newServiceWithMode(ctx, log.NewNOPFactory().Logger(), "carrier-owner-wiring",
		option.OOMKillerServiceOptions{}, 0, policyModeNetworkExtension)
	require.NoError(t, err)
	svc, ok := created.(*Service)
	require.True(t, ok)
	svc.timerConfig.minInterval = time.Hour
	svc.timerConfig.maxInterval = 2 * time.Hour
	require.NoError(t, svc.startTimer())
	t.Cleanup(svc.stopTimer)
	timer := svc.adaptiveTimer.Load()
	require.NotNil(t, timer)
	require.NotNil(t, timer.memoryDirectorCarrierStates,
		"the production NetworkExtension timer must discover the outbound manager's CarrierLeaseObserver owners")
	require.Equal(t, []MemoryDirectorCarrierState{{OwnerID: 7, Generation: 3, Terminal: true}},
		timer.memoryDirectorCarrierStates())
}

// Stable high-pressure cost after a cross-owner churn: the bounded block window plus the
// hard-capped expired ledger must stay a constant (not proportional to the 500 owners).
func TestMemoryDirectorDifferentCarrierOwnerChurnStableCost(t *testing.T) {
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(time.Unix(1800025000, 0).UTC(), 46, resourceguard.LevelCritical, 1, 1)
	for index := 0; index < 500; index++ {
		candidate := memoryDirectorCarrierTestCandidate(t, obs.Generation, uint64(index+1), uint64(index+1), 1)
		decision := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
		require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
		action := decision.Action
		obs = obs.Later(time.Millisecond)
		planner.Next(obs, nil, []MemoryDirectorReceipt{memoryDirectorCarrierTimeoutReceipt(action, obs.At)})
		obs = obs.Later(time.Second)
	}
	planner.Next(obs, nil, nil)
	require.LessOrEqual(t, len(planner.blocks), 64)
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
	t.Logf("stable after 500 different carrier owners: blocks=%d %d ns/op %d allocs/op %d B/op",
		len(planner.blocks), churned.NsPerOp(), churned.AllocsPerOp(), churned.AllocedBytesPerOp())
	t.Logf("zero-history control: %d ns/op %d allocs/op %d B/op",
		baseline.NsPerOp(), baseline.AllocsPerOp(), baseline.AllocedBytesPerOp())
	require.Less(t, churned.AllocedBytesPerOp(), int64(64*1024),
		"the bounded state's per-round allocation must be a constant, not 500-owner-proportional")
}
