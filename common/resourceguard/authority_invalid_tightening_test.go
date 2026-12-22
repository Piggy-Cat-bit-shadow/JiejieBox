package resourceguard

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBudgetAuthorityInvalidTighteningFromNormalToArmed: losing the footprint while Normal must
// arm the same authorization, not leave the Authority/Guard/Growth at the Normal shape. The
// invalid publication's Armed Level and its tighter Growth limits are adopted atomically, Version
// advances, and an uncommitted old-version reservation becomes stale with a full refund.
func TestBudgetAuthorityInvalidTighteningFromNormalToArmed(t *testing.T) {
	config := DefaultGrowthConfig()
	authority := NewBudgetAuthority()
	normalLimits, normalShared := GrowthBudgetLimits(config, LevelNormal)
	base, err := authority.Publish(BudgetPublication{
		Level:  LevelNormal,
		Valid:  true,
		Limits: normalLimits,
		Shared: normalShared,
	})
	require.NoError(t, err)
	require.True(t, base.GenerationActive)
	guard := NewGuardWithAuthority(DefaultNetworkExtensionConfig(), authority)
	require.Equal(t, LevelNormal, guard.Level())
	require.Equal(t, DefaultNetworkExtensionConfig().planFor(LevelNormal).limit, guard.Stats().Gate.Limit)

	ticket, err := authority.Reserve(BudgetRequest{Category: BudgetCategoryGrowth, Amount: 4})
	require.NoError(t, err)

	armedLimits, armedShared := GrowthBudgetLimits(config, LevelArmed)
	invalid, err := authority.Publish(BudgetPublication{
		Level:      LevelArmed,
		Valid:      false,
		Generation: 77, // an invalid publication must not move the active generation
		Limits:     armedLimits,
		Shared:     armedShared,
	})
	require.NoError(t, err)
	require.False(t, invalid.Valid)
	require.Equal(t, LevelArmed, invalid.Level)
	require.Equal(t, base.Version+1, invalid.Version, "a tightening invalid Level is an authorization change")
	require.Equal(t, base.SampleSeq+1, invalid.SampleSeq)
	require.Equal(t, base.Generation, invalid.Generation)
	require.True(t, invalid.GenerationActive)
	require.Equal(t, int64(128), invalid.Limits[BudgetCategoryGrowth].Cap)
	require.Equal(t, int64(8), invalid.Limits[BudgetCategoryGrowth].Borrow)
	require.Equal(t, int64(8), invalid.Shared[BudgetUnitCount])

	receipt, err := ticket.Commit(4)
	require.ErrorIs(t, err, ErrBudgetStale)
	require.Equal(t, int64(4), receipt.Returned)
	require.Equal(t, BudgetTicketClosed, receipt.State)
	require.Zero(t, authority.Stats().Categories[BudgetCategoryGrowth].Used)
	require.GreaterOrEqual(t, authority.Stats().Categories[BudgetCategoryGrowth].StaleRejects, uint64(1))

	require.Equal(t, LevelArmed, guard.Advance())
	guardStats := guard.Stats()
	require.Equal(t, LevelArmed, guardStats.Level)
	require.Equal(t, invalid.Version, guardStats.BudgetVersion)
	require.Equal(t, invalid.SampleSeq, guardStats.BudgetSampleSeq)
	require.False(t, guardStats.BudgetValid)
	require.Equal(t, DefaultNetworkExtensionConfig().planFor(LevelArmed).limit, guardStats.Gate.Limit)

	// GrowthBudget reads the same snapshot: its ordinary cap and reserve both follow Armed.
	growth := NewGrowthBudgetWithAuthority(config, authority)
	growthStats := growth.Stats()
	require.True(t, growthStats.TicketMode)
	require.Equal(t, LevelArmed, growthStats.Level)
	require.Equal(t, 128, growthStats.Flows)
	require.Equal(t, 8, growthStats.Reserve)
}

// TestBudgetAuthorityInvalidAtSameLevelDoesNotVersionOrStale drives the other two unmeasured
// transitions explicitly (Armed -> Armed and Critical -> Critical) plus Normal -> Normal: a
// same-Level invalid publication must keep Version and the policy, advance only SampleSeq and set
// Valid=false, and an outstanding ticket at that Version must still commit.
func TestBudgetAuthorityInvalidAtSameLevelDoesNotVersionOrStale(t *testing.T) {
	for _, level := range []Level{LevelNormal, LevelArmed, LevelCritical} {
		t.Run(level.String(), func(t *testing.T) {
			authority := NewBudgetAuthority()
			limits, shared := GrowthBudgetLimits(DefaultGrowthConfig(), level)
			base, err := authority.Publish(BudgetPublication{
				Level:  level,
				Valid:  true,
				Limits: limits,
				Shared: shared,
			})
			require.NoError(t, err)
			require.True(t, base.Valid)

			// Geometry has the same non-zero bounded cap (one DefaultBatchSize) at all levels, so
			// this ticket can be held across each of the three invalid transitions.
			ticket, err := authority.Reserve(BudgetRequest{Category: BudgetCategoryGeometry, Amount: 1})
			require.NoError(t, err)

			invalid, err := authority.Publish(BudgetPublication{
				Level:  level,
				Valid:  false,
				Limits: limits,
				Shared: shared,
			})
			require.NoError(t, err)
			require.False(t, invalid.Valid)
			require.Equal(t, level, invalid.Level)
			require.Equal(t, base.Version, invalid.Version, "same-Level invalid must not bump Version")
			require.Equal(t, base.SampleSeq+1, invalid.SampleSeq)
			require.Equal(t, base.Limits, invalid.Limits)
			require.Equal(t, base.Shared, invalid.Shared)

			receipt, err := ticket.Commit(1)
			require.NoError(t, err, "same-Level invalid must not stale an outstanding ticket")
			require.Equal(t, int64(1), receipt.Charged)
			require.Equal(t, BudgetTicketCommitted, receipt.State)
			_, err = ticket.Release()
			require.NoError(t, err)
		})
	}
}

// TestBudgetAuthorityInvalidMorePermissiveLevelIsIgnored: an invalid publication cannot lower
// Armed to Normal or widen its caps; the last-safe Armed policy remains and a held reservation
// stays fresh.
func TestBudgetAuthorityInvalidMorePermissiveLevelIsIgnored(t *testing.T) {
	config := DefaultGrowthConfig()
	authority := NewBudgetAuthority()
	armedLimits, armedShared := GrowthBudgetLimits(config, LevelArmed)
	armed, err := authority.Publish(BudgetPublication{Level: LevelArmed, Valid: true, Limits: armedLimits, Shared: armedShared})
	require.NoError(t, err)
	ticket, err := authority.Reserve(BudgetRequest{Category: BudgetCategoryGrowth, Amount: 4})
	require.NoError(t, err)

	normalLimits, normalShared := GrowthBudgetLimits(config, LevelNormal)
	invalid, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: false, Limits: normalLimits, Shared: normalShared})
	require.NoError(t, err)
	require.False(t, invalid.Valid)
	require.Equal(t, LevelArmed, invalid.Level, "an invalid publication cannot relax Armed to Normal")
	require.Equal(t, armed.Version, invalid.Version)
	require.Equal(t, armed.SampleSeq+1, invalid.SampleSeq)
	require.Equal(t, int64(128), invalid.Limits[BudgetCategoryGrowth].Cap)
	require.Equal(t, int64(8), invalid.Shared[BudgetUnitCount])
	require.Equal(t, armed.Version, ticket.Version())
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release after more-permissive invalid: %v", err)
	}
}
