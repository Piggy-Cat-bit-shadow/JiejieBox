package box

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// TestBoxBuildGateFollowsAuthoritySnapshotVersionAndGeneration is the production-box wiring proof
// for the budget consumer: withBuildGate is installed before the oomkiller Service exists (as in
// Box.New), then an authority-backed process Guard is registered on the shared registry. The
// build reservation must switch from its dynamic legacy fallback to a GuardWithAuthority bound to
// the SAME Authority/config: published Armed/Critical/Normal snapshots shape Build Budget and
// actual new admissions, carry that snapshot's Version/Generation, and a stopped generation
// refuses an admission rather than reading the last-safe normal level.
func TestBoxBuildGateFollowsAuthoritySnapshotVersionAndGeneration(t *testing.T) {
	originalLimit, originalQueue, originalWait := buildGateLimit, buildGateQueue, buildGateWait
	buildGateLimit, buildGateQueue, buildGateWait = 8, 0, time.Second
	t.Cleanup(func() {
		buildGateLimit, buildGateQueue, buildGateWait = originalLimit, originalQueue, originalWait
	})

	base := registryContext()
	ctx := withBuildGate(base)
	gate := buildgate.FromContext(ctx)
	require.NotNil(t, gate)
	// A pre-policy build is admitted by the fallback Normal gate and released before the guard
	// exists. Once the Authority-backed guard registers, the same gate must be able to bind it
	// after this legacy use has drained (no permit is split between two gates).
	earlyRelease, earlyErr := gate.Acquire(context.Background())
	require.NoError(t, earlyErr)
	earlyRelease()

	// The Box built its gate before any service exists. Register the authority-backed process
	// Guard now, on the same shared registry; the gate must pick it up on first use.
	authority := resourceguard.NewBudgetAuthorityWithGeneration(77)
	guard := resourceguard.NewGuardWithAuthority(resourceguard.DefaultNetworkExtensionConfig(), authority)
	service.MustRegister[*resourceguard.Guard](base, guard)
	require.Same(t, authority, guard.BudgetAuthority())

	publish := func(level resourceguard.Level) resourceguard.BudgetSnapshot {
		t.Helper()
		limits, shared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), level)
		snapshot, err := authority.Publish(resourceguard.BudgetPublication{
			Level: level, Valid: true, Generation: 77, Limits: limits, Shared: shared,
		})
		require.NoError(t, err)
		return snapshot
	}
	releaseAndCheck := func(want int, wantLevel resourceguard.Level) {
		t.Helper()
		releases := make([]func(), 0, want)
		for index := 0; index < want; index++ {
			release, err := gate.Acquire(context.Background())
			require.NoError(t, err, "admission %d under %s", index, wantLevel)
			releases = append(releases, release)
		}
		extraRelease, err := gate.Acquire(context.Background())
		require.Nil(t, extraRelease)
		require.ErrorIs(t, err, buildgate.ErrDeferred, "admission %d under %s should be deferred", want, wantLevel)
		for _, release := range releases {
			release()
		}
	}

	normal := publish(resourceguard.LevelNormal)
	normalBudget := gate.Budget()
	require.Equal(t, resourceguard.LevelNormal, normalBudget.Level)
	require.Equal(t, 8, normalBudget.Limit)
	require.Equal(t, normal.Version, gate.Stats().BudgetVersion)
	require.Equal(t, uint64(77), gate.Stats().BudgetGeneration)
	require.True(t, gate.Stats().BudgetGenerationActive)
	releaseAndCheck(8, resourceguard.LevelNormal)

	armed := publish(resourceguard.LevelArmed)
	armedBudget := gate.Budget()
	require.Equal(t, resourceguard.LevelArmed, armedBudget.Level)
	require.Equal(t, 4, armedBudget.Limit, "Armed must halve the build admission limit immediately")
	require.Equal(t, armed.Version, gate.Stats().BudgetVersion)
	require.Equal(t, uint64(77), gate.Stats().BudgetGeneration)
	require.True(t, gate.Stats().BudgetGenerationActive)
	releaseAndCheck(4, resourceguard.LevelArmed)

	critical := publish(resourceguard.LevelCritical)
	// Do not call Level/Budget first: AcquireFor itself must advance the bound Guard from this
	// newly published snapshot, so a brand-new build is admitted under the Critical shape.
	releaseAndCheck(2, resourceguard.LevelCritical)
	criticalBudget := gate.Budget()
	require.Equal(t, resourceguard.LevelCritical, criticalBudget.Level)
	require.Equal(t, 2, criticalBudget.Limit, "Critical must tighten to the quarter limit (min 1)")
	require.Equal(t, critical.Version, gate.Stats().BudgetVersion)
	require.Equal(t, uint64(77), gate.Stats().BudgetGeneration)
	require.True(t, gate.Stats().BudgetGenerationActive)

	// The Authority lowers its own level immediately; the authority-backed build Guard must not
	// add the legacy Guard's independent DemoteAfter dwell on top.
	normalAgain := publish(resourceguard.LevelNormal)
	recoveredBudget := gate.Budget()
	require.Equal(t, resourceguard.LevelNormal, recoveredBudget.Level)
	require.Equal(t, 8, recoveredBudget.Limit)
	require.Equal(t, normalAgain.Version, gate.Stats().BudgetVersion)
	require.Equal(t, uint64(77), gate.Stats().BudgetGeneration)
	releaseAndCheck(8, resourceguard.LevelNormal)

	// Stop is terminal for the Authority lifecycle: the same gate must refuse new admissions
	// (not read the last-safe Normal Level and admit eight more builds).
	stopped := authority.Stop()
	require.False(t, stopped.GenerationActive)
	require.Equal(t, resourceguard.LevelNormal, stopped.Level)
	release, err := gate.Acquire(context.Background())
	require.Nil(t, release)
	require.ErrorIs(t, err, resourceguard.ErrBudgetGeneration,
		"a stopped Authority generation must not admit a new build")
	require.False(t, gate.Stats().BudgetGenerationActive)
}
