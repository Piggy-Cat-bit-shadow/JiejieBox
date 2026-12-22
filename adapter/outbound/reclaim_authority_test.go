package outbound

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// TestDeferredPressurizedPolicyReadsAuthoritySnapshotIdentity drives the default deferred-pressure
// path (no SetDeferredReclaimPressure override): the sweep context carries an authority-backed
// Guard, and the manager must read the current Authority snapshot for its pressurization decision.
// The returned BudgetVersion/BudgetGeneration must be the same snapshot that supplied Level, and
// Normal -> Armed -> Critical -> Normal must tighten and then recover the actual eviction target.
func TestDeferredPressurizedPolicyReadsAuthoritySnapshotIdentity(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.start(t)
	createExpanded(t, fixture, 10)
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(8))

	authority := resourceguard.NewBudgetAuthorityWithGeneration(91)
	guard := resourceguard.NewGuardWithAuthority(resourceguard.DefaultNetworkExtensionConfig(), authority)
	ctx := resourceguard.NewContext(context.Background(), guard)
	publish := func(level resourceguard.Level) resourceguard.BudgetSnapshot {
		t.Helper()
		limits, shared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), level)
		snapshot, err := authority.Publish(resourceguard.BudgetPublication{
			Level: level, Valid: true, Generation: 91, Limits: limits, Shared: shared,
		})
		require.NoError(t, err)
		return snapshot
	}
	sweep := func() ReclaimResult {
		t.Helper()
		return fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)
	}

	normalSnapshot := publish(resourceguard.LevelNormal)
	normal := sweep()
	require.Equal(t, resourceguard.LevelNormal, normal.Level)
	require.Equal(t, normalSnapshot.Version, normal.BudgetVersion, "the sweep must report the Authority snapshot it read")
	require.Equal(t, uint64(91), normal.BudgetGeneration)
	require.True(t, normal.BudgetGenerationActive)
	require.Equal(t, 8, normal.Target)
	require.Equal(t, 2, normal.Evicted)

	armedSnapshot := publish(resourceguard.LevelArmed)
	armed := sweep()
	require.Equal(t, resourceguard.LevelArmed, armed.Level)
	require.Equal(t, armedSnapshot.Version, armed.BudgetVersion)
	require.Equal(t, uint64(91), armed.BudgetGeneration)
	require.True(t, armed.BudgetGenerationActive)
	require.Equal(t, 4, armed.Target, "Armed halves the deferred budget")
	require.Equal(t, 4, armed.Evicted)

	criticalSnapshot := publish(resourceguard.LevelCritical)
	critical := sweep()
	require.Equal(t, resourceguard.LevelCritical, critical.Level)
	require.Equal(t, criticalSnapshot.Version, critical.BudgetVersion)
	require.Equal(t, uint64(91), critical.BudgetGeneration)
	require.True(t, critical.BudgetGenerationActive)
	require.Equal(t, 2, critical.Target, "Critical uses the documented eighth with floor two")
	require.Equal(t, 2, critical.Evicted)

	// A lower Authority publication is also effective immediately - the deferred reader does not
	// keep a private DemoteAfter epoch or a stale cached level.
	normalAgainSnapshot := publish(resourceguard.LevelNormal)
	normalAgain := sweep()
	require.Equal(t, resourceguard.LevelNormal, normalAgain.Level)
	require.Equal(t, normalAgainSnapshot.Version, normalAgain.BudgetVersion)
	require.Equal(t, uint64(91), normalAgain.BudgetGeneration)
	require.True(t, normalAgain.BudgetGenerationActive)
	require.Equal(t, 8, normalAgain.Target)
	require.Zero(t, normalAgain.Evicted, "the normal budget is already satisfied")

	// After Stop the authority is terminal. The sweep still reports the last-safe Level for
	// diagnosis but also exposes GenerationActive=false; deferred evacuation is shrink-only and
	// this old manager's context remains bound to its old Authority (a reload builds a new Manager
	// and a new Authority via NewService).
	stopped := authority.Stop()
	afterStop := sweep()
	require.False(t, afterStop.BudgetGenerationActive)
	require.Equal(t, stopped.Version, afterStop.BudgetVersion)
	require.Equal(t, uint64(91), afterStop.BudgetGeneration)
	require.Equal(t, resourceguard.LevelNormal, afterStop.Level)
}
