package oomkiller

// The director's kind vocabulary is wider than its executors. The executor used to dispatch
// TUN and RetireFlow by kind and send EVERYTHING ELSE down the DNS cache-trim branch, so a
// candidate of a future kind (runtime-gc, cache-trim, network-reset, ...) would silently call
// the DNS owner with that kind's TargetBytes. Only dns-memory-cache-trim has the DNS executor
// today; an unwired kind must be refused with an explicit not-executed receipt.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func TestDirectorReclaimRequiresAnExplicitExecutorForTheCandidateKind(t *testing.T) {
	timer := &adaptiveTimer{timerConfig: timerConfig{policyMode: policyModeNetworkExtension}}
	timer.state = pressureStateTriggered
	obs := mdTestObs(time.Now(), 45, resourceguard.LevelCritical, 1, 1)
	candidate := mdTestCandidate("runtime-gc", MemoryDirectorKindRuntimeGC, 1, 4)
	decision := timer.memoryDirector.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindRuntimeGC, decision.Action.Kind)

	trimCalls := 0
	timer.memoryDirectorDNSTrim = func(int64) adapter.MemoryCacheTrimReceipt {
		trimCalls++
		return adapter.MemoryCacheTrimReceipt{Executed: true, EvictedBytes: 1}
	}
	timer.memoryDirectorDNSStats = func() adapter.MemoryCacheStats {
		return adapter.MemoryCacheStats{Available: true, UsedBytes: 1 << 20, LimitBytes: 2 << 20, ConfiguredLimitBytes: 2 << 20}
	}
	timer.runDirectorReclaim(&reclaimRequest{kind: reclaimDirector, directorAction: decision.Action})

	require.Zero(t, trimCalls,
		"a candidate kind without an executor must not fall through and call the DNS cache trim")
	require.Len(t, timer.memoryDirectorReceipts, 1)
	require.False(t, timer.memoryDirectorReceipts[0].Executed)
	require.Equal(t, decision.Action.ActionID, timer.memoryDirectorReceipts[0].ActionID)
}
