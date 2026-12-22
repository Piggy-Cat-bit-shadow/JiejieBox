package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// TestPressureReclaimPublishesCriticalThroughAuthority is the real dynamic B1 regression:
// the production Service/adaptiveTimer/BudgetAuthority/GuardWithAuthority fixture receives a
// checkin notifyPressure() (Darwin dispatch pressure reclaim), its single reclaim executor runs
// runPressureReclaim -> releaseMemoryCollecting, and the published pressure atom must then map to
// the SAME Critical level as the Authority snapshot and Guard plan.
//
// Negative control: remove publishCriticalPressure from publishReclaimCriticalPressure (leaving
// only the old t.pressure.Store(Critical)). Then the atom is still Critical while snapshot.Level,
// Guard.Level, Gate.Limit and Version all stay at Normal/Version0/gate32, and these assertions
// fail. If only Authority.Publish is removed but the guard hook remains, Guard still sees the old
// snapshot too; the test fails at snapshot.Level/Version/Gate. The real call path has no polling
// shortcut here: minInterval is one hour and no poll is issued by the test.
func TestPressureReclaimPublishesCriticalThroughAuthority(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	timer.freeOSMemory = func() {} // keep the regression about publication/guard, not a host GC

	before := service.authority.Snapshot()
	require.Equal(t, resourceguard.BudgetVersion(0), before.Version)
	require.Equal(t, resourceguard.LevelNormal, before.Level)
	require.True(t, before.GenerationActive)
	require.Equal(t, resourceguard.LevelNormal, service.guard.Level())
	require.Equal(t, 32, service.guard.Stats().Gate.Limit)
	require.Equal(t, uint64(0), service.guard.Stats().Transitions)

	timer.notifyPressure()
	require.Eventually(t, func() bool {
		snapshot := service.authority.Snapshot()
		return timer.executorIdle() && snapshot.Version > before.Version && snapshot.Level == resourceguard.LevelCritical
	}, 5*time.Second, time.Millisecond, "notifyPressure's pressure reclaim never published its Critical level")

	atom := tun.MemoryPressure(service.pressure.Load())
	require.Equal(t, tun.MemoryPressureCritical, atom)
	after := service.authority.Snapshot()
	require.Equal(t, resourceguard.LevelCritical, after.Level)
	require.False(t, after.Valid, "a reclaim-time Critical has no fresh measurement and must not claim Valid=true")
	require.Equal(t, guardLevelForPressure(atom), after.Level, "TUN atom and Authority snapshot must agree")
	require.Greater(t, after.Version, before.Version, "the Critical publication must advance authorization Version")
	require.Equal(t, before.Generation, after.Generation, "the Critical publication must preserve the current generation")
	require.True(t, after.GenerationActive)
	require.Equal(t, int64(0), after.Limits[resourceguard.BudgetCategoryGrowth].Cap)
	require.Equal(t, int64(0), after.Limits[resourceguard.BudgetCategoryGrowth].Borrow)
	require.Zero(t, after.Shared[resourceguard.BudgetUnitCount])

	require.Equal(t, after.Level, service.guard.Level(), "Guard.Level must read the new Critical snapshot")
	stats := service.guard.Stats()
	require.Equal(t, resourceguard.LevelCritical, stats.Level)
	require.Equal(t, after.Version, stats.BudgetVersion)
	require.Equal(t, after.SampleSeq, stats.BudgetSampleSeq)
	require.False(t, stats.BudgetValid)
	require.Equal(t, uint64(1), stats.Transitions)
	require.Equal(t, 8, stats.Gate.Limit,
		"the Critical gate plan must be installed by the authority publication's guard advance")
}
