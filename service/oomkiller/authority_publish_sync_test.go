package oomkiller

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// newAuthorityPollService is the real Service/timer/guard path with the NE policy, but a host
// sample source for the footprint: the same shape as the c206 guard synchronization test, now
// with a real BudgetAuthority whose Snapshot is the single published source of the guard level.
func newAuthorityPollService(t *testing.T) (*Service, *adaptiveTimer) {
	t.Helper()
	service := &Service{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		timerConfig: timerConfig{
			policyMode:      policyModeNetworkExtension,
			memoryLimit:     50 * 1024 * 1024,
			minInterval:     time.Hour,
			maxInterval:     2 * time.Hour,
			safetyMargin:    5 * 1024 * 1024,
			hasSafetyMargin: true,
		},
		reclaim: newReclaimObserver(),
	}
	service.authority = resourceguard.NewBudgetAuthority()
	service.guard = resourceguard.NewGuardWithAuthority(resourceguard.DefaultNetworkExtensionConfig(), service.authority)
	require.NoError(t, service.startTimer())
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	return service, timer
}

// TestPollPublishesBudgetAuthorityAndGuardLevelWithoutAcquire drives the real oomkiller poll
// without ever calling Acquire: the poll must publish one versioned BudgetAuthority snapshot for
// its observation, and the same snapshot's Level must be what Guard.Level, Guard.Stats and the
// gate plan follow. It then drives the existing nextState hysteresis back through Armed and Normal.
func TestPollPublishesBudgetAuthorityAndGuardLevelWithoutAcquire(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)

	before := service.authority.Snapshot()
	require.Equal(t, resourceguard.LevelNormal, before.Level)
	require.False(t, before.Valid, "a fresh authority has not published a valid measurement yet")
	require.Equal(t, resourceguard.BudgetVersion(0), before.Version)
	require.Equal(t, uint64(0), service.guard.Stats().Transitions)

	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)

	critical := service.authority.Snapshot()
	require.True(t, critical.Valid)
	require.Equal(t, resourceguard.LevelCritical, critical.Level)
	require.Equal(t, before.Version+1, critical.Version, "one poll must publish exactly one version")
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level())
	stats := service.guard.Stats()
	require.Equal(t, resourceguard.LevelCritical, stats.Level)
	require.Equal(t, critical.Version, stats.BudgetVersion)
	require.True(t, stats.BudgetValid)
	require.Equal(t, uint64(1), stats.Transitions)
	require.Equal(t, 8, stats.Gate.Limit, "the applied gate plan must be the Critical plan")
	require.Equal(t, 32, stats.Gate.QueueLimit)
	if snapshot, ok := service.guard.BudgetSnapshot(); !ok || snapshot.Version != critical.Version {
		t.Fatalf("guard.BudgetSnapshot()=%+v ok=%v; want same version %d", snapshot, ok, critical.Version)
	}

	// Missing footprint: publish Valid=false but keep the last-safe Critical level. No new
	// transition, no reopen of the gate, and the version still advances so consumers see the miss.
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 45 * 1024 * 1024, footprintUnavailable: true}
	}
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	invalid := service.authority.Snapshot()
	require.False(t, invalid.Valid)
	require.Equal(t, resourceguard.LevelCritical, invalid.Level, "an invalid sample must not reopen or raise the last-safe level")
	require.Greater(t, invalid.Version, critical.Version)
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level())
	stats = service.guard.Stats()
	require.False(t, stats.BudgetValid)
	require.Equal(t, invalid.Version, stats.BudgetVersion)
	require.Equal(t, resourceguard.LevelCritical, stats.Level)
	require.Equal(t, uint64(1), stats.Transitions)
	require.Equal(t, 8, stats.Gate.Limit)

	// Existing nextState: from Triggered, 32 MiB (below the 35 exit line, at/above 30 armed) is
	// Armed. The snapshot, Guard.Level and gate plan follow that same publication.
	timer.sampleFunc = func() memorySample { return idleSample(32) }
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	armed := service.authority.Snapshot()
	require.True(t, armed.Valid)
	require.Equal(t, resourceguard.LevelArmed, armed.Level)
	require.Greater(t, armed.Version, invalid.Version)
	require.Equal(t, resourceguard.LevelArmed, service.guard.Level())
	stats = service.guard.Stats()
	require.Equal(t, resourceguard.LevelArmed, stats.Level)
	require.Equal(t, armed.Version, stats.BudgetVersion)
	require.True(t, stats.BudgetValid)
	require.Equal(t, uint64(2), stats.Transitions)
	require.Equal(t, 16, stats.Gate.Limit)
	require.Equal(t, 128, stats.Gate.QueueLimit)

	// ... and below the 30 warning line the same state machine returns to Normal.
	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	normal := service.authority.Snapshot()
	require.True(t, normal.Valid)
	require.Equal(t, resourceguard.LevelNormal, normal.Level)
	require.Greater(t, normal.Version, armed.Version)
	require.Equal(t, resourceguard.LevelNormal, service.guard.Level())
	stats = service.guard.Stats()
	require.Equal(t, resourceguard.LevelNormal, stats.Level)
	require.Equal(t, normal.Version, stats.BudgetVersion)
	require.True(t, stats.BudgetValid)
	require.Equal(t, uint64(3), stats.Transitions)
	require.Equal(t, 32, stats.Gate.Limit)
	require.Equal(t, 256, stats.Gate.QueueLimit)
}

// TestStoppedTimerDoesNotReopenBudgetAuthorityLevel: stopTimer publishes None to the old
// pressure atom (which the TUN stack consumes), but must not publish a Normal/Valid snapshot.
// The guard's Level reads the authority, so stopping at Critical keeps it Critical; there is no
// "stop => open the gate" path.
func TestStoppedTimerDoesNotReopenBudgetAuthorityLevel(t *testing.T) {
	service, timer := newAuthorityPollService(t)

	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	beforeStop := service.authority.Snapshot()
	require.Equal(t, resourceguard.LevelCritical, beforeStop.Level)
	require.True(t, beforeStop.Valid)

	service.stopTimer()
	afterStop := service.authority.Snapshot()
	require.Equal(t, beforeStop.Level, afterStop.Level)
	require.Equal(t, beforeStop.Version, afterStop.Version, "stop must not publish a new level")
	require.True(t, afterStop.Valid)
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level())
	require.Equal(t, 8, service.guard.Stats().Gate.Limit)
}
