package resourceguard

import (
	"testing"

	"github.com/sagernet/sing-box/common/trafficclass"
	"github.com/sagernet/sing/common/bufio"
	"github.com/stretchr/testify/require"
)

func growthAuthorityTestBudget(t *testing.T, config GrowthConfig, level Level) (*BudgetAuthority, *GrowthBudget) {
	t.Helper()
	authority := NewBudgetAuthority()
	growthAuthorityTestPublish(t, authority, config, level)
	return authority, NewGrowthBudgetWithAuthority(config, authority)
}

func growthAuthorityTestPublish(t *testing.T, authority *BudgetAuthority, config GrowthConfig, level Level) BudgetSnapshot {
	t.Helper()
	limits, shared := GrowthBudgetLimits(config, level)
	snapshot, err := authority.Publish(BudgetPublication{
		Level:  level,
		Valid:  true,
		Limits: limits,
		Shared: shared,
	})
	require.NoError(t, err)
	return snapshot
}

func TestGrowthBudgetAuthorityNormalCapReleaseAndDoubleRelease(t *testing.T) {
	config := GrowthConfig{Flows: 4, InteractiveReserve: 2}
	authority, budget := growthAuthorityTestBudget(t, config, LevelNormal)

	stats := budget.Stats()
	require.True(t, stats.TicketMode, "the authority-backed budget must identify its ticket mode")
	require.Equal(t, LevelNormal, stats.Level)
	require.Equal(t, 4, stats.Flows)
	require.Equal(t, 2, stats.Reserve)

	permits := make([]*GrowthPermit, 0, 4)
	for i := 0; i < 4; i++ {
		threshold, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
		require.Equal(t, CopyGrowthDefault, threshold)
		require.NotNil(t, permit)
		permits = append(permits, permit)
	}
	stats = budget.Stats()
	require.Equal(t, 4, stats.InUse)
	require.Equal(t, uint64(4), stats.Granted)
	require.Equal(t, uint64(4), stats.TicketGranted)
	require.Equal(t, uint64(4), stats.TicketCommitted)
	require.Equal(t, 4, stats.TicketOpen, "four committed tickets are still held until copy-lifecycle Release")
	require.Equal(t, uint64(4), authority.Stats().Categories[BudgetCategoryGrowth].Granted)
	require.Equal(t, int64(4), authority.Stats().Categories[BudgetCategoryGrowth].Used)

	threshold, refused := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
	require.Equal(t, CopyGrowthNever, threshold)
	require.Nil(t, refused)
	stats = budget.Stats()
	require.Equal(t, 4, stats.InUse)
	require.Equal(t, uint64(1), stats.Refused)
	require.Equal(t, uint64(1), stats.TicketRefused)

	// Releasing one ticket restores exactly one unit; the next admission takes it again.
	permits[0].Release()
	require.Equal(t, 3, budget.Stats().InUse)
	threshold, replacement := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
	require.Equal(t, CopyGrowthDefault, threshold)
	require.NotNil(t, replacement)
	require.Equal(t, 4, budget.Stats().InUse)

	// A double Release is a counted defect and must not refund a second unit.
	permits[1].Release()
	permits[1].Release()
	stats = budget.Stats()
	require.Equal(t, 3, stats.InUse)
	require.Equal(t, uint64(1), stats.DoubleReleases)
	require.Equal(t, int64(3), authority.Stats().Categories[BudgetCategoryGrowth].Used)

	permits[2].Release()
	permits[3].Release()
	replacement.Release()
	require.Equal(t, 0, budget.Stats().InUse)
	require.Zero(t, authority.Stats().Categories[BudgetCategoryGrowth].Used)
	require.Equal(t, 0, budget.Stats().TicketOpen)
}

func TestGrowthBudgetAuthorityArmedCriticalLimitsAndOldTicketRelease(t *testing.T) {
	config := GrowthConfig{Flows: 4, InteractiveReserve: 2}
	authority, budget := growthAuthorityTestBudget(t, config, LevelNormal)

	permits := make([]*GrowthPermit, 0, 4)
	for i := 0; i < 4; i++ {
		_, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
		require.NotNil(t, permit)
		permits = append(permits, permit)
	}

	// Armed halves both the ordinary cap and the reserve through the same growthPlanFor.
	growthAuthorityTestPublish(t, authority, config, LevelArmed)
	stats := budget.Stats()
	require.Equal(t, LevelArmed, stats.Level)
	require.Equal(t, 2, stats.Flows)
	require.Equal(t, 1, stats.Reserve)
	require.Equal(t, 4, stats.InUse)
	if _, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1); permit != nil {
		t.Fatal("Armed admitted growth while the existing 4 units were above the new cap 2")
	}

	permits[0].Release() // old-version ticket release must still work after the Armed publication
	require.Equal(t, 3, budget.Stats().InUse)
	if _, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1); permit != nil {
		t.Fatal("Armed admitted above its cap while InUse was 3")
	}
	permits[1].Release()
	require.Equal(t, 2, budget.Stats().InUse)
	if _, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1); permit != nil {
		t.Fatal("Armed admitted above its cap 2")
	}
	permits[2].Release()
	require.Equal(t, 1, budget.Stats().InUse)
	_, accepted := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
	require.NotNil(t, accepted, "Armed must admit again once release brings InUse below the cap")
	require.Equal(t, 2, budget.Stats().InUse)

	// Critical is a hard zero for ordinary growth; the still-held old tickets stay counted and
	// drain via Release, not by rewriting the ledger.
	growthAuthorityTestPublish(t, authority, config, LevelCritical)
	stats = budget.Stats()
	require.Equal(t, LevelCritical, stats.Level)
	require.Equal(t, 0, stats.Flows)
	require.Equal(t, 0, stats.Reserve)
	if _, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1); permit != nil {
		t.Fatal("Critical admitted ordinary growth")
	}
	permits[3].Release()
	accepted.Release()
	require.Equal(t, 0, budget.Stats().InUse)
	require.Zero(t, authority.Stats().Categories[BudgetCategoryGrowth].Used)
}

func TestGrowthBudgetAuthorityHighPriorityUsesBorrowOnlyAfterOrdinaryCap(t *testing.T) {
	config := GrowthConfig{Flows: 2, InteractiveReserve: 2}
	authority, budget := growthAuthorityTestBudget(t, config, LevelNormal)

	first, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
	require.Equal(t, CopyGrowthDefault, first)
	require.NotNil(t, permit)
	_, second := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
	require.NotNil(t, second)
	if _, refused := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1); refused != nil {
		t.Fatal("ordinary traffic used the interactive reserve")
	}

	stats := budget.Stats()
	require.Equal(t, 2, stats.InUse)
	require.Zero(t, stats.ReservedInUse)
	require.Zero(t, authority.Stats().Categories[BudgetCategoryGrowth].Borrowed)

	threshold, highPriority := budget.AdmitBuffers(trafficclass.ClassInteractive, false, 1)
	require.Equal(t, CopyGrowthDefault, threshold)
	require.NotNil(t, highPriority, "a high-priority direction may borrow the reserve after the ordinary cap")
	stats = budget.Stats()
	require.Equal(t, 3, stats.InUse)
	require.Equal(t, 1, stats.ReservedInUse)
	require.Equal(t, int64(1), authority.Stats().Categories[BudgetCategoryGrowth].Borrowed)

	_, highPriority2 := budget.AdmitBuffers(trafficclass.ClassInteractive, false, 1)
	require.NotNil(t, highPriority2)
	stats = budget.Stats()
	require.Equal(t, 4, stats.InUse)
	require.Equal(t, 2, stats.ReservedInUse)
	if _, refused := budget.AdmitBuffers(trafficclass.ClassInteractive, false, 1); refused != nil {
		t.Fatal("high-priority traffic exceeded Flows+InteractiveReserve")
	}

	permit.Release()
	second.Release()
	highPriority.Release()
	highPriority2.Release()
	require.Equal(t, 0, budget.Stats().InUse)
	require.Zero(t, budget.Stats().ReservedInUse)
	require.Zero(t, authority.Stats().Categories[BudgetCategoryGrowth].Used)
}

func TestGrowthBudgetAuthorityGeometryIsBoundedAndRefused(t *testing.T) {
	config := GrowthConfig{Flows: 4, InteractiveReserve: 1}
	authority, budget := growthAuthorityTestBudget(t, config, LevelNormal)
	limit := bufio.DefaultBatchSize

	stats := budget.Stats()
	require.Equal(t, limit, stats.GeometryLimit)
	require.Zero(t, stats.GeometryInUse)

	geometryPermits := make([]*GrowthPermit, 0, limit)
	threshold, permit := budget.AdmitBuffers(trafficclass.ClassDefault, true, 1)
	require.Equal(t, CopyGrowthImmediate, threshold)
	require.NotNil(t, permit, "an authority-backed geometry direction now receives a real ticket")
	geometryPermits = append(geometryPermits, permit)
	for i := 1; i < limit; i++ {
		threshold, permit = budget.AdmitBuffers(trafficclass.ClassDefault, true, 1)
		require.Equal(t, CopyGrowthImmediate, threshold)
		require.NotNil(t, permit)
		geometryPermits = append(geometryPermits, permit)
	}
	stats = budget.Stats()
	require.Equal(t, limit, stats.GeometryInUse)
	require.Equal(t, uint64(limit), stats.GeometryGranted)
	require.Equal(t, uint64(limit), stats.GeometryNeeded)
	require.Equal(t, int64(limit), authority.Stats().Categories[BudgetCategoryGeometry].Used)
	require.Zero(t, stats.InUse, "geometry must stay out of the ordinary Growth cap and its InUse")

	threshold, refused := budget.AdmitBuffers(trafficclass.ClassDefault, true, 1)
	require.Equal(t, CopyGrowthNever, threshold)
	require.Nil(t, refused, "geometry-required growth must be refused once its bounded account is full")
	stats = budget.Stats()
	require.Equal(t, uint64(1), stats.GeometryRefused)
	require.Equal(t, uint64(limit+1), stats.GeometryNeeded)

	// The seam reports a real refusal for authority geometry (not the legacy geometry exemption).
	seam := budget.GrowthBoundaryFor(trafficclass.ClassDefault, true, nil)
	release, granted := seam()
	require.False(t, granted)
	require.Nil(t, release)

	for _, geometryPermit := range geometryPermits {
		geometryPermit.Release()
	}
	stats = budget.Stats()
	require.Zero(t, stats.GeometryInUse)
	release, granted = seam()
	require.True(t, granted, "releasing geometry tickets must restore the bounded account")
	require.NotNil(t, release)
	release()
	require.Zero(t, budget.Stats().GeometryInUse)
}

func TestGrowthBudgetAuthorityStopRefusesNewAdmissionAndAllowsOldRelease(t *testing.T) {
	config := GrowthConfig{Flows: 2, InteractiveReserve: 1}
	authority, budget := growthAuthorityTestBudget(t, config, LevelNormal)
	_, permit := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1)
	require.NotNil(t, permit)
	require.Equal(t, 1, budget.Stats().InUse)

	authority.Stop()
	stats := budget.Stats()
	require.False(t, stats.BudgetGenerationActive)
	require.Equal(t, LevelNormal, stats.Level, "the last-safe level stays readable as history")
	require.Equal(t, int64(1), authority.Stats().Categories[BudgetCategoryGrowth].Used)
	if _, refused := budget.AdmitBuffers(trafficclass.ClassDefault, false, 1); refused != nil {
		t.Fatal("a stopped generation admitted new growth")
	}

	permit.Release()
	require.Equal(t, 0, budget.Stats().InUse)
	require.Zero(t, authority.Stats().Categories[BudgetCategoryGrowth].Used)
	require.Equal(t, uint64(1), authority.Stats().Categories[BudgetCategoryGrowth].Released)
}
