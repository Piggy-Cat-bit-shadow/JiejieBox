package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func authorityTimerState(timer *adaptiveTimer) pressureState {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.state
}

// TestPollUnmeasuredFootprintArmsFromNormalAndKeepsHigherLevels drives the real Service poll,
// adaptiveTimer, BudgetAuthority and GuardWithAuthority through the three unmeasurable-footprint
// transitions explicitly called out by the pre-audit:
//
//	Normal -> unmeasured => Armed   (full tightens to the Armed growth caps and gate plan)
//	Armed  -> unmeasured => Armed   (same level: Version must not move, tickets stay fresh)
//	Critical -> unmeasured => Critical
//
// It also compares the TUN pressure atom's mapped Level with Snapshot.Level and Guard.Level so
// the timer state machine, budget authority and admission gate cannot disagree at that instant.
func TestPollUnmeasuredFootprintArmsFromNormalAndKeepsHigherLevels(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)

	pollSample := func(sample memorySample) {
		t.Helper()
		timer.sampleFunc = func() memorySample { return sample }
		timer.poll()
		require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	}
	atomLevel := func() resourceguard.Level {
		return guardLevelForPressure(tun.MemoryPressure(service.pressure.Load()))
	}

	// A real low-footprint measurement first establishes the valid Normal snapshot.
	pollSample(idleSample(20))
	normal := service.authority.Snapshot()
	require.True(t, normal.Valid)
	require.Equal(t, resourceguard.LevelNormal, normal.Level)
	require.Equal(t, pressureStateNormal, authorityTimerState(timer))
	require.Equal(t, normal.Level, atomLevel())
	require.Equal(t, normal.Level, service.guard.Level())
	require.Equal(t, 32, service.guard.Stats().Gate.Limit)
	growth := resourceguard.NewGrowthBudgetWithAuthority(resourceguard.DefaultGrowthConfig(), service.authority)
	require.Equal(t, 256, growth.Stats().Flows)
	require.Equal(t, 16, growth.Stats().Reserve)

	// Normal -> unmeasured: nextState says Armed, the invalid publication now tightens the same
	// Authority snapshot to Armed with its reduced Growth limits, Version advances, and Guard's
	// plan follows after the poll's post-unlock Advance.
	pollSample(memorySample{usage: 20 * 1024 * 1024, footprintUnavailable: true})
	require.Equal(t, pressureStateArmed, authorityTimerState(timer))
	armed := service.authority.Snapshot()
	require.False(t, armed.Valid)
	require.Equal(t, resourceguard.LevelArmed, armed.Level)
	require.Equal(t, normal.Version+1, armed.Version)
	require.Equal(t, normal.SampleSeq+1, armed.SampleSeq)
	require.Equal(t, int64(128), armed.Limits[resourceguard.BudgetCategoryGrowth].Cap)
	require.Equal(t, int64(8), armed.Limits[resourceguard.BudgetCategoryGrowth].Borrow)
	require.Equal(t, int64(8), armed.Shared[resourceguard.BudgetUnitCount])
	require.Equal(t, tun.MemoryPressureWarning, tun.MemoryPressure(service.pressure.Load()))
	require.Equal(t, armed.Level, atomLevel())
	require.Equal(t, armed.Level, service.guard.Level())
	guardStats := service.guard.Stats()
	require.Equal(t, resourceguard.LevelArmed, guardStats.Level)
	require.Equal(t, armed.Version, guardStats.BudgetVersion)
	require.Equal(t, armed.SampleSeq, guardStats.BudgetSampleSeq)
	require.False(t, guardStats.BudgetValid)
	require.Equal(t, 16, guardStats.Gate.Limit)
	require.Equal(t, uint64(1), guardStats.Transitions)
	growthStats := growth.Stats()
	require.True(t, growthStats.TicketMode)
	require.Equal(t, resourceguard.LevelArmed, growthStats.Level)
	require.Equal(t, 128, growthStats.Flows)
	require.Equal(t, 8, growthStats.Reserve)

	// Armed -> unmeasured stays Armed and must not move Version (only SampleSeq/Valid change).
	pollSample(memorySample{usage: 20 * 1024 * 1024, footprintUnavailable: true})
	require.Equal(t, pressureStateArmed, authorityTimerState(timer))
	stillArmed := service.authority.Snapshot()
	require.False(t, stillArmed.Valid)
	require.Equal(t, resourceguard.LevelArmed, stillArmed.Level)
	require.Equal(t, armed.Version, stillArmed.Version, "same-Level invalid must not bump Version")
	require.Equal(t, armed.SampleSeq+1, stillArmed.SampleSeq)
	require.Equal(t, int64(128), stillArmed.Limits[resourceguard.BudgetCategoryGrowth].Cap)
	require.Equal(t, resourceguard.LevelArmed, atomLevel())
	require.Equal(t, resourceguard.LevelArmed, service.guard.Level())
	require.Equal(t, armed.Version, service.guard.Stats().BudgetVersion)
	require.Equal(t, 16, service.guard.Stats().Gate.Limit)

	// A real high measurement triggers Critical. Waiting for the executor also covers the crisis
	// pass's releaseMemory helper: the snapshot is already Critical, so it must not add another
	// observation or leave Valid flipped behind the valid poll.
	pollSample(idleSample(45))
	require.Equal(t, pressureStateTriggered, authorityTimerState(timer))
	critical := service.authority.Snapshot()
	require.True(t, critical.Valid)
	require.Equal(t, resourceguard.LevelCritical, critical.Level)
	require.Equal(t, stillArmed.Version+1, critical.Version)
	require.Equal(t, stillArmed.SampleSeq+1, critical.SampleSeq)
	require.Equal(t, int64(0), critical.Limits[resourceguard.BudgetCategoryGrowth].Cap)
	require.Equal(t, resourceguard.LevelCritical, atomLevel())
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level())
	criticalStats := service.guard.Stats()
	require.Equal(t, resourceguard.LevelCritical, criticalStats.Level)
	require.Equal(t, critical.Version, criticalStats.BudgetVersion)
	require.Equal(t, uint64(2), criticalStats.Transitions)
	require.Equal(t, 8, criticalStats.Gate.Limit)
	require.Equal(t, 0, growth.Stats().Flows)
	require.Equal(t, 0, growth.Stats().Reserve)

	// Critical -> unmeasured: stays Critical, Version unchanged, only SampleSeq/Valid move.
	pollSample(memorySample{usage: 45 * 1024 * 1024, footprintUnavailable: true})
	require.Equal(t, pressureStateTriggered, authorityTimerState(timer))
	criticalInvalid := service.authority.Snapshot()
	require.False(t, criticalInvalid.Valid)
	require.Equal(t, resourceguard.LevelCritical, criticalInvalid.Level)
	require.Equal(t, critical.Version, criticalInvalid.Version, "same-Level invalid must not bump Version")
	require.Equal(t, critical.SampleSeq+1, criticalInvalid.SampleSeq)
	require.Equal(t, resourceguard.LevelCritical, atomLevel())
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level())
	require.Equal(t, critical.Version, service.guard.Stats().BudgetVersion)
	require.Equal(t, uint64(2), service.guard.Stats().Transitions)
	require.Equal(t, 8, service.guard.Stats().Gate.Limit)
}
