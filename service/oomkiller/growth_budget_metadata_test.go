package oomkiller

// The OOM report already carries the creation admission and build reservation ledgers. The relay
// copy-growth budget is the third admission ledger and already exposes its own counters
// (resourceguard.GrowthBudget.Stats); those counters were not read by any production report.
// This pins the additive OOM metadata key and its unit boundary; it is not a new sampler.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

type growthBudgetMetadataConnections struct {
	adapter.ConnectionManager
	stats resourceguard.GrowthStats
	known bool
}

func (c growthBudgetMetadataConnections) GrowthBudgetStats() (resourceguard.GrowthStats, bool) {
	return c.stats, c.known
}

type connectionsWithoutGrowthBudgetStats struct{ adapter.ConnectionManager }

func TestGrowthBudgetMetadataUsesExistingCountersAndStatesItsUnit(t *testing.T) {
	killer := &Service{connections: growthBudgetMetadataConnections{
		known: true,
		stats: resourceguard.GrowthStats{
			Level:                  resourceguard.LevelCritical,
			InUse:                  40,
			ReservedInUse:          3,
			Refused:                7,
			DoubleReleases:         0,
			TicketMode:             true,
			BudgetVersion:          12,
			BudgetSampleSeq:        44,
			BudgetGeneration:       2,
			BudgetGenerationActive: true,
			TicketOpen:             5,
			GeometryInUse:          8,
		},
	}}

	rendered, isMap := killer.growthBudgetMetadata().(map[string]any)
	require.True(t, isMap)
	require.Equal(t, "growth-budget-units", rendered["measure"])
	require.Contains(t, rendered["unit"], "not bytes")
	require.Equal(t, "critical", rendered["level"])
	require.Equal(t, 40, rendered["inUse"])
	require.Equal(t, 3, rendered["reservedInUse"])
	require.Equal(t, uint64(7), rendered["refused"])
	require.Equal(t, uint64(0), rendered["doubleReleases"])
	require.Equal(t, true, rendered["ticketMode"])
	require.Equal(t, resourceguard.BudgetVersion(12), rendered["budgetVersion"])
	require.Equal(t, 5, rendered["ticketOpen"])
	require.Equal(t, 8, rendered["geometryInUse"])
}

func TestGrowthBudgetMetadataIsAbsentWithoutAnInstalledBudget(t *testing.T) {
	var noCapability connectionsWithoutGrowthBudgetStats
	require.Nil(t, (&Service{}).growthBudgetMetadata())
	require.Nil(t, (&Service{connections: growthBudgetMetadataConnections{known: false}}).growthBudgetMetadata())
	// A manager that does not implement the optional capability must not be reported as zeros.
	require.Nil(t, (&Service{connections: noCapability}).growthBudgetMetadata())
	require.Nil(t, (&Service{connections: adapter.ConnectionManager(nil)}).growthBudgetMetadata())
}
