package oomkiller

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// newTUNPressureProjectionService uses the exact NewService body (newServiceWithMode) so the
// context lookup in MemoryPressure(ctx), the production Authority/Guard pair, and its lifecycle
// generation are all the real ones. The long interval leaves explicit poll/notify as the only
// producers while a test runs.
func newTUNPressureProjectionService(t *testing.T, tag string) (*Service, *adaptiveTimer, func() tun.MemoryPressure) {
	t.Helper()
	service := newNetworkExtensionLifecycleService(t, tag)
	require.NoError(t, service.startTimer())
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	pressure := MemoryPressure(service.ctx)
	require.NotNil(t, pressure)
	return service, timer, pressure
}

func waitTUNProjectionIdle(t *testing.T, timer *adaptiveTimer) {
	t.Helper()
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
}

func assertTUNProjectionBand(t *testing.T, service *Service, pressure func() tun.MemoryPressure, want tun.MemoryPressure, wantLevel resourceguard.Level, wantValid bool) resourceguard.BudgetSnapshot {
	t.Helper()
	snapshot := service.authority.Snapshot()
	require.Equal(t, wantLevel, snapshot.Level)
	require.Equal(t, wantValid, snapshot.Valid)
	require.Equal(t, snapshot.Level, service.guard.Level(), "Guard.Level must read the same accepted snapshot")
	stats := service.guard.Stats()
	require.Equal(t, snapshot.Level, stats.Level)
	require.Equal(t, snapshot.Version, stats.BudgetVersion)
	require.Equal(t, want, pressure(), "MemoryPressure(ctx) must project the accepted snapshot Level")
	require.Equal(t, want, service.MemoryPressure())
	return snapshot
}

// TestTUNMemoryPressureProjectsAuthorityNotTimerAtom drives the real Service poll through all
// three published bands. It also corrupts the old pressure atom at each band: a production TUN
// callback must follow the accepted Authority snapshot and Guard.Level, never that atom.
func TestTUNMemoryPressureProjectsAuthorityNotTimerAtom(t *testing.T) {
	service, timer, pressure := newTUNPressureProjectionService(t, "m08-tun-projection-bands")
	t.Cleanup(service.stopTimer)

	initial := service.authority.Snapshot()
	require.Equal(t, resourceguard.LevelNormal, initial.Level)
	require.False(t, initial.Valid)
	require.Equal(t, tun.MemoryPressureNone, pressure())
	require.Equal(t, resourceguard.LevelNormal, service.guard.Level())

	// No Authority publication has happened, but the legacy atom already says Critical. The
	// authority-mode callback still sees the initial accepted Normal snapshot.
	service.pressure.Store(uint32(tun.MemoryPressureCritical))
	require.Equal(t, tun.MemoryPressureNone, pressure())
	require.Equal(t, resourceguard.LevelNormal, service.guard.Level())

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureNone, resourceguard.LevelNormal, true)

	// The old atom is no longer a writer for this callback, even after a valid publication.
	service.pressure.Store(uint32(tun.MemoryPressureCritical))
	require.Equal(t, tun.MemoryPressureNone, pressure())
	assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureNone, resourceguard.LevelNormal, true)

	timer.sampleFunc = func() memorySample { return idleSample(32) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureWarning, resourceguard.LevelArmed, true)
	service.pressure.Store(uint32(tun.MemoryPressureNone))
	require.Equal(t, tun.MemoryPressureWarning, pressure(), "a stale legacy atom cannot relax the accepted Armed snapshot")

	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureCritical, resourceguard.LevelCritical, true)
	service.pressure.Store(uint32(tun.MemoryPressureNone))
	require.Equal(t, tun.MemoryPressureCritical, pressure(), "a stale legacy atom cannot relax the accepted Critical snapshot")
}

// TestTUNMemoryPressureNotifyMissingThenValidRecovery is the platform-pressure sequence:
// notifyPressure publishes an invalid Critical, an unavailable poll keeps the last-safe Critical,
// and valid Armed/Normal observations recover to their own published bands. MemoryPressure(ctx)
// is checked against the Authority snapshot and Guard at every step, including after corrupting
// the legacy atom.
func TestTUNMemoryPressureNotifyMissingThenValidRecovery(t *testing.T) {
	service, timer, pressure := newTUNPressureProjectionService(t, "m08-tun-projection-notify")
	t.Cleanup(service.stopTimer)
	timer.freeOSMemory = func() {}

	require.Equal(t, tun.MemoryPressureNone, pressure())
	timer.notifyPressure()
	require.Eventually(t, func() bool {
		snapshot := service.authority.Snapshot()
		return timer.executorIdle() &&
			snapshot.Level == resourceguard.LevelCritical &&
			service.guard.Stats().Transitions >= 1
	}, 5*time.Second, time.Millisecond, "notifyPressure did not publish Critical to the Authority and Guard")

	critical := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureCritical, resourceguard.LevelCritical, false)
	require.Equal(t, critical.Level, guardLevelForPressure(tun.MemoryPressure(service.pressure.Load())))

	// Missing footprint after the platform edge: invalid cannot relax Critical. Its Level and
	// Version stay last-safe while SampleSeq records that a new (unavailable) sample arrived.
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 20 * 1024 * 1024, footprintUnavailable: true}
	}
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	missing := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureCritical, resourceguard.LevelCritical, false)
	require.Equal(t, critical.Version, missing.Version, "same-band invalid publication must not advance authorization Version")
	require.Equal(t, critical.SampleSeq+1, missing.SampleSeq)
	service.pressure.Store(uint32(tun.MemoryPressureNone))
	require.Equal(t, tun.MemoryPressureCritical, pressure(), "unavailable last-safe Critical must survive a stale None atom")

	timer.sampleFunc = func() memorySample { return idleSample(32) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	armed := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureWarning, resourceguard.LevelArmed, true)
	require.Greater(t, armed.Version, missing.Version)
	service.pressure.Store(uint32(tun.MemoryPressureCritical))
	require.Equal(t, tun.MemoryPressureWarning, pressure(), "a stale Critical atom cannot override the accepted Armed recovery")

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	normal := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureNone, resourceguard.LevelNormal, true)
	require.Greater(t, normal.Version, armed.Version)
}

// TestTUNMemoryPressureRejectedPublishStaysLastSafe forces the Service's own poll publication to
// be rejected by leaving an in-use ledger category out of the next generated publication. The
// timer atom moves to Critical, but the Authority's accepted snapshot and therefore both
// Guard.Level and MemoryPressure(ctx) stay on the last accepted Normal band until a later
// publication succeeds.
func TestTUNMemoryPressureRejectedPublishStaysLastSafe(t *testing.T) {
	service, timer, pressure := newTUNPressureProjectionService(t, "m08-tun-projection-rejected")
	t.Cleanup(service.stopTimer)

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	base := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureNone, resourceguard.LevelNormal, true)

	// Add an in-use category that the Service's next GrowthBudgetLimits map will not contain.
	rogue := resourceguard.BudgetCategory("tun-pressure-projection-probe")
	limits := make(map[resourceguard.BudgetCategory]resourceguard.BudgetLimit, len(base.Limits)+1)
	for category, limit := range base.Limits {
		limits[category] = limit
	}
	limits[rogue] = resourceguard.BudgetLimit{Unit: resourceguard.BudgetUnitCount, Cap: 1}
	shared := make(map[resourceguard.BudgetUnit]int64, len(base.Shared))
	for unit, amount := range base.Shared {
		shared[unit] = amount
	}
	expanded, err := service.authority.Publish(resourceguard.BudgetPublication{
		Level:      base.Level,
		Valid:      true,
		Generation: base.Generation,
		Limits:     limits,
		Shared:     shared,
	})
	require.NoError(t, err)
	service.guard.Advance()
	probe, err := service.authority.Reserve(resourceguard.BudgetRequest{
		Category: rogue,
		Amount:   1,
		Epoch:    expanded.Generation,
	})
	require.NoError(t, err)

	// Armed is a non-edge poll: its publication is rejected without starting the critical reclaim
	// path, whose own separate invalid Critical publication would legitimately tighten the level.
	timer.sampleFunc = func() memorySample { return idleSample(32) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	require.EqualValues(t, 1, service.budgetPublishErrors.Load())
	require.Equal(t, tun.MemoryPressureWarning, tun.MemoryPressure(service.pressure.Load()), "the legacy atom follows the timer")
	failed := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureNone, resourceguard.LevelNormal, true)
	require.Equal(t, expanded.Version, failed.Version)
	require.Equal(t, expanded.SampleSeq, failed.SampleSeq)

	if _, err = probe.Cancel(); err != nil {
		t.Fatalf("Cancel blocking probe: %v", err)
	}
	timer.sampleFunc = func() memorySample { return idleSample(60) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	recovered := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureCritical, resourceguard.LevelCritical, true)
	require.Greater(t, recovered.Version, expanded.Version)
}

// TestTUNMemoryPressureStopKeepsAuthorityLastSafe checks the authority/legacy split at lifecycle
// stop. In authority mode Guard and the TUN callback retain the last-safe Critical level after
// Stop, even though the legacy atom becomes None and a stale post-stop publication asks for
// Normal. A Service without an Authority keeps its original None-on-stop legacy behaviour.
func TestTUNMemoryPressureStopKeepsAuthorityLastSafe(t *testing.T) {
	service, timer, pressure := newTUNPressureProjectionService(t, "m08-tun-projection-stop")
	running := true
	t.Cleanup(func() {
		if running {
			service.stopTimer()
		}
	})

	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	waitTUNProjectionIdle(t, timer)
	beforeStop := assertTUNProjectionBand(t, service, pressure, tun.MemoryPressureCritical, resourceguard.LevelCritical, true)

	service.stopTimer()
	running = false
	afterStop := service.authority.Snapshot()
	require.Equal(t, resourceguard.LevelCritical, afterStop.Level)
	require.False(t, afterStop.GenerationActive)
	require.Equal(t, beforeStop.Version+1, afterStop.Version)
	require.True(t, afterStop.Valid)
	require.Equal(t, tun.MemoryPressureNone, tun.MemoryPressure(service.pressure.Load()), "legacy atom keeps its old None-on-stop write")
	require.Equal(t, tun.MemoryPressureCritical, pressure(), "authority-mode TUN must keep the last-safe Critical after Stop")
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level())
	require.Equal(t, tun.MemoryPressureCritical, service.MemoryPressure())

	// A rejected/late reopen-shaped publication after Stop cannot change Level or the projection.
	limits, shared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), resourceguard.LevelNormal)
	afterStopPublish, err := service.authority.Publish(resourceguard.BudgetPublication{
		Level:      resourceguard.LevelNormal,
		Valid:      true,
		Generation: afterStop.Generation,
		Limits:     limits,
		Shared:     shared,
	})
	require.NoError(t, err)
	require.Equal(t, afterStop.Version, afterStopPublish.Version)
	require.Equal(t, resourceguard.LevelCritical, afterStopPublish.Level)
	require.Equal(t, tun.MemoryPressureCritical, pressure())

	// No Authority: the Service method is the untouched legacy atom reader, including stop=>None.
	legacy := &Service{ctx: context.Background()}
	require.Nil(t, MemoryPressure(legacy.ctx))
	legacy.pressure.Store(uint32(tun.MemoryPressureWarning))
	require.Equal(t, tun.MemoryPressureWarning, legacy.MemoryPressure())
	legacy.stopTimer()
	require.Equal(t, tun.MemoryPressureNone, legacy.MemoryPressure())
}
