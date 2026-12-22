package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// TestMemoryDirectorWiringKeepsReceiptsAcrossClockRollback reproduces the L2 wiring bug: a poll
// observes a backward wall clock, planner.Next rejects that observation without consuming its
// receipts, but the wiring had already cleared memoryDirectorReceipts. The owed receipt must be
// restored and applied by the next accepted observation, without changing any planner state in
// the rejected step.
func TestMemoryDirectorWiringKeepsReceiptsAcrossClockRollback(t *testing.T) {
	acceptedAt := time.Unix(1800002000, 0).UTC()
	timer := &adaptiveTimer{timerConfig: timerConfig{policyMode: policyModeNetworkExtension}}
	timer.now = func() time.Time { return acceptedAt }
	timer.state = pressureStateTriggered
	timer.memoryDirectorHaveDNSGeneration = true
	timer.memoryDirectorDNSGeneration = 3
	timer.memoryDirectorDNSPolicyGeneration = 10
	timer.memoryDirectorDNSNetworkGeneration = 20
	timer.memoryDirectorBudgetVersion = 11

	obs := MemoryDirectorObs{
		At:             acceptedAt,
		FootprintBytes: 45 << 20,
		Known:          true,
		Level:          resourceguard.LevelCritical,
		Connections:    5,
		Generation:     3,
		PolicyVersion:  memoryDirectorWiringPolicyVersion,
		BudgetVersion:  timer.memoryDirectorBudgetVersion,
		BudgetEpoch:    uint64(timer.memoryDirectorBudgetVersion),
		Source:         MemoryDirectorSourceOrdinary,
	}
	candidate := mdTestCandidate("dns-memory-cache", MemoryDirectorKindDNSCacheTrim, 3, 6)
	first := timer.memoryDirector.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.True(t, first.Action.ActionID != "")

	receipt := MemoryDirectorReceipt{
		ActionID:            first.Action.ActionID,
		CandidateID:         first.Action.CandidateID,
		Generation:          first.Action.Generation,
		Executed:            true,
		RequestedBytes:      first.Action.RemainingEstimateBytes,
		ActualReleasedBytes: 4 << 20,
		WaitKind:            MemoryDirectorWaitNone,
	}
	timer.memoryDirectorReceipts = []MemoryDirectorReceipt{receipt}
	stats := adapter.MemoryCacheStats{Available: true, PolicyGeneration: 10, NetworkGeneration: 20}
	unavailable := memorySample{footprintUnavailable: true}

	// A backward wall clock: planner.Next returns before sequence++ and must not consume the
	// receipt. The wiring checks the zero Sequence and puts the owed receipt back.
	timer.now = func() time.Time { return acceptedAt.Add(-time.Second) }
	timer.access.Lock()
	rolled := timer.memoryDirectorStepLocked(unavailable, 5, pressureStateTriggered, false, stats)
	timer.access.Unlock()
	require.Equal(t, uint64(0), rolled.Sequence, "the backward clock observation must be rejected before mutation")
	require.Contains(t, rolled.Reason, "precedes")
	require.False(t, rolled.ReceiptApplied)
	require.Zero(t, timer.memoryDirector.CreditedBytes())
	timer.access.Lock()
	owed := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Equal(t, []MemoryDirectorReceipt{receipt}, owed, "the rejected poll must preserve the receipt owed by the previous accepted action")

	// The next accepted observation consumes the preserved receipt and credits its actual bytes.
	timer.now = func() time.Time { return acceptedAt.Add(time.Second) }
	timer.access.Lock()
	accepted := timer.memoryDirectorStepLocked(unavailable, 5, pressureStateTriggered, false, stats)
	timer.access.Unlock()
	require.NotZero(t, accepted.Sequence)
	require.True(t, accepted.ReceiptApplied)
	require.Equal(t, receipt.ActionID, accepted.Receipt.ActionID)
	require.Equal(t, uint64(4<<20), accepted.CreditedBytes)
	require.Equal(t, uint64(4<<20), timer.memoryDirector.CreditedBytes())
	require.Empty(t, timer.memoryDirectorReceipts)
}
