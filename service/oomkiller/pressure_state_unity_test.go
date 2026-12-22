package oomkiller

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func readTimerPressureState(timer *adaptiveTimer) pressureState {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.state
}

// TestPressureReclaimKeepsTimerStateAndAuthorityInOneBand drives the previous R1 sequence through
// the real Service/timer/Authority/GuardWithAuthority fixture:
//
//	notifyPressure -> executorIdle: timer.state=Triggered, atom Critical, Snapshot Critical,
//	                                Guard Critical, Critical gate
//	footprintUnavailable poll:      all four still Critical (zero evidence cannot relax it)
//	measured 32 MiB:                all four recover to Armed via existing nextState
//	measured 20 MiB:                all four return to Normal
func TestPressureReclaimKeepsTimerStateAndAuthorityInOneBand(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	timer.freeOSMemory = func() {}

	before := service.authority.Snapshot()
	require.Equal(t, resourceguard.BudgetVersion(0), before.Version)
	require.Equal(t, resourceguard.LevelNormal, before.Level)
	timer.notifyPressure()
	require.Eventually(t, func() bool {
		return timer.executorIdle() &&
			service.authority.Snapshot().Level == resourceguard.LevelCritical &&
			service.guard.Stats().Transitions >= 1
	}, 5*time.Second, time.Millisecond, "notifyPressure's reclaim did not reach the Authority/Guard")

	critical := service.authority.Snapshot()
	require.Equal(t, resourceguard.LevelCritical, critical.Level)
	require.Greater(t, critical.Version, before.Version)
	require.False(t, critical.Valid)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer), "the reclaim left timer.state behind the Authority")
	criticalAtom := tun.MemoryPressure(service.pressure.Load())
	require.Equal(t, tun.MemoryPressureCritical, criticalAtom)
	require.Equal(t, critical.Level, guardLevelForPressure(criticalAtom))
	require.Equal(t, critical.Level, service.guard.Level())
	stats := service.guard.Stats()
	require.Equal(t, resourceguard.LevelCritical, stats.Level)
	require.Equal(t, critical.Version, stats.BudgetVersion)
	require.Equal(t, uint64(1), stats.Transitions)
	require.Equal(t, 8, stats.Gate.Limit)

	// Missing footprint after the pressure reclaim: the timer state machine must stay in the
	// Critical band and the atom/Authority/Guard must all agree. An invalid observation cannot
	// relax Authority Critical, so nextState starting from Triggered (not Normal) is essential.
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 20 * 1024 * 1024, footprintUnavailable: true}
	}
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	missing := service.authority.Snapshot()
	require.False(t, missing.Valid)
	require.Equal(t, resourceguard.LevelCritical, missing.Level)
	require.Equal(t, critical.Version, missing.Version, "same-Level invalid only advances SampleSeq")
	require.Equal(t, critical.SampleSeq+1, missing.SampleSeq)
	require.Equal(t, pressureStateTriggered, readTimerPressureState(timer))
	missingAtom := tun.MemoryPressure(service.pressure.Load())
	require.Equal(t, tun.MemoryPressureCritical, missingAtom)
	require.Equal(t, missing.Level, guardLevelForPressure(missingAtom))
	require.Equal(t, missing.Level, service.guard.Level())
	stats = service.guard.Stats()
	require.Equal(t, resourceguard.LevelCritical, stats.Level)
	require.Equal(t, missing.Version, stats.BudgetVersion)
	require.Equal(t, missing.SampleSeq, stats.BudgetSampleSeq)
	require.Equal(t, uint64(1), stats.Transitions)
	require.Equal(t, 8, stats.Gate.Limit)

	// Valid 32 MiB is the Armed band (>= 30, < 35 for the NE crisis exit): existing nextState
	// returns Armed and the publication follows it.
	timer.sampleFunc = func() memorySample { return idleSample(32) }
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	armed := service.authority.Snapshot()
	require.True(t, armed.Valid)
	require.Equal(t, resourceguard.LevelArmed, armed.Level)
	require.Greater(t, armed.Version, missing.Version)
	require.Equal(t, pressureStateArmed, readTimerPressureState(timer))
	armedAtom := tun.MemoryPressure(service.pressure.Load())
	require.Equal(t, tun.MemoryPressureWarning, armedAtom)
	require.Equal(t, armed.Level, guardLevelForPressure(armedAtom))
	require.Equal(t, armed.Level, service.guard.Level())
	stats = service.guard.Stats()
	require.Equal(t, resourceguard.LevelArmed, stats.Level)
	require.Equal(t, armed.Version, stats.BudgetVersion)
	require.Equal(t, armed.SampleSeq, stats.BudgetSampleSeq)
	require.Equal(t, uint64(2), stats.Transitions)
	require.Equal(t, 16, stats.Gate.Limit)

	// A valid low sample returns to Normal through the same nextState path.
	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	normal := service.authority.Snapshot()
	require.True(t, normal.Valid)
	require.Equal(t, resourceguard.LevelNormal, normal.Level)
	require.Greater(t, normal.Version, armed.Version)
	require.Equal(t, pressureStateNormal, readTimerPressureState(timer))
	normalAtom := tun.MemoryPressure(service.pressure.Load())
	require.Equal(t, tun.MemoryPressureNone, normalAtom)
	require.Equal(t, normal.Level, guardLevelForPressure(normalAtom))
	require.Equal(t, normal.Level, service.guard.Level())
	stats = service.guard.Stats()
	require.Equal(t, resourceguard.LevelNormal, stats.Level)
	require.Equal(t, normal.Version, stats.BudgetVersion)
	require.Equal(t, normal.SampleSeq, stats.BudgetSampleSeq)
	require.Equal(t, uint64(3), stats.Transitions)
	require.Equal(t, 32, stats.Gate.Limit)
}

type lockedTestLogBuffer struct {
	access sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedTestLogBuffer) Write(payload []byte) (int, error) {
	b.access.Lock()
	defer b.access.Unlock()
	return b.buffer.Write(payload)
}

func (b *lockedTestLogBuffer) String() string {
	b.access.Lock()
	defer b.access.Unlock()
	return b.buffer.String()
}

// TestBudgetPublishErrorIsLoggedCountedAndLeavesSnapshotUntouched makes the service-generated
// publication fail (an extra in-use category is omitted by the next poll's generated maps) and
// verifies it is not silently swallowed: an Error log line, the budgetPublishErrors counter and
// guard metadata all report it, the last-safe Authority snapshot/Version/SampleSeq stay untouched,
// and a later valid poll can recover once the blocking account is gone.
func TestBudgetPublishErrorIsLoggedCountedAndLeavesSnapshotUntouched(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)

	base := service.authority.Snapshot()
	rogueCategory := resourceguard.BudgetCategory("publish-probe")
	limitsCopy := make(map[resourceguard.BudgetCategory]resourceguard.BudgetLimit, len(base.Limits)+1)
	for category, limit := range base.Limits {
		limitsCopy[category] = limit
	}
	limitsCopy[rogueCategory] = resourceguard.BudgetLimit{Unit: resourceguard.BudgetUnitCount, Cap: 1}
	sharedCopy := make(map[resourceguard.BudgetUnit]int64, len(base.Shared))
	for unit, amount := range base.Shared {
		sharedCopy[unit] = amount
	}
	expanded, err := service.authority.Publish(resourceguard.BudgetPublication{
		Level:      base.Level,
		Valid:      true,
		Generation: base.Generation,
		Limits:     limitsCopy,
		Shared:     sharedCopy,
	})
	require.NoError(t, err)
	service.guard.Advance()
	probe, err := service.authority.Reserve(resourceguard.BudgetRequest{
		Category: rogueCategory, Amount: 1, Epoch: expanded.Generation,
	})
	require.NoError(t, err)

	logBuffer := &lockedTestLogBuffer{}
	factory := log.NewDefaultFactory(context.Background(), log.Formatter{}, logBuffer, "", nil, false)
	require.NoError(t, factory.Start())
	t.Cleanup(func() { _ = factory.Close() })
	service.logger = factory.Logger()

	beforeFailure := service.authority.Snapshot()
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)

	require.EqualValues(t, 1, service.budgetPublishErrors.Load())
	logOutput := logBuffer.String()
	require.Contains(t, logOutput, "budget authority publish failed")
	require.Contains(t, logOutput, "budget category still has usage")
	afterFailure := service.authority.Snapshot()
	require.Equal(t, beforeFailure.Version, afterFailure.Version)
	require.Equal(t, beforeFailure.SampleSeq, afterFailure.SampleSeq)
	require.Equal(t, beforeFailure.Level, afterFailure.Level)
	require.Equal(t, beforeFailure.Valid, afterFailure.Valid)
	require.Equal(t, beforeFailure.Limits, afterFailure.Limits)
	require.Equal(t, beforeFailure.Shared, afterFailure.Shared)
	require.Equal(t, beforeFailure.Generation, afterFailure.Generation)
	require.Equal(t, afterFailure.Version, service.guard.Stats().BudgetVersion)
	metadata, ok := service.guardMetadata().(map[string]any)
	require.True(t, ok)
	require.Equal(t, uint64(1), metadata["budgetPublishErrors"])

	if _, err = probe.Cancel(); err != nil {
		t.Fatalf("Cancel blocking probe: %v", err)
	}
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	recovered := service.authority.Snapshot()
	require.True(t, recovered.Valid)
	require.Greater(t, recovered.Version, beforeFailure.Version)
	require.NotContains(t, recovered.Limits, rogueCategory)
	require.EqualValues(t, 1, service.budgetPublishErrors.Load(), "a successful poll must not hide the earlier failure")
}
