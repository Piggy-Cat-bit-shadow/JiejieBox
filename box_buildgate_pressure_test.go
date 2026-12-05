package box

// Q20 at the box boundary: the reservation is shaped by the process's ONE pressure fact.
//
// common/buildgate proves the derivation itself. What this file proves is the WIRING, which is the
// half that can silently rot: the gate the box installs must read the guard the pressure policy
// owner registers (service/oomkiller registers it while the box starts, AFTER this gate is
// created), must not invent pressure when no guard exists, and must expose the level it applied.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// pressureSource is a registered guard whose level the test drives.
type pressureSource struct {
	level atomic.Uint32
}

func (p *pressureSource) set(level resourceguard.Level) { p.level.Store(uint32(level)) }
func (p *pressureSource) get() resourceguard.Level      { return resourceguard.Level(p.level.Load()) }

// registryContext is the production shape: one service registry for the whole box. Every later
// `service.MustRegister` on a context derived from it is visible to the earlier contexts too,
// because the registry is a pointer stored in the context.
func registryContext() context.Context {
	return service.ContextWithDefaultRegistry(context.Background())
}

// registerPressureGuard registers a guard on the shared registry, exactly as the OOM service does
// while the box starts.
func registerPressureGuard(ctx context.Context) *pressureSource {
	source := &pressureSource{}
	guard := resourceguard.NewGuard(resourceguard.Config{Limit: 2, Queue: 4, Wait: time.Second}, source.get)
	service.MustRegister[*resourceguard.Guard](ctx, guard)
	return source
}

// TestTheBoxBuildGateFollowsTheRegisteredPressureGuard is the wiring proof.
//
// The gate is created BEFORE the guard exists in a real box (withBuildGate runs at construction,
// the OOM service registers its guard while starting), so the pressure function must look the guard
// up at acquisition time. The test therefore creates the gate first and registers the guard
// afterwards - reversing that order would pass even with a snapshot taken at construction.
func TestTheBoxBuildGateFollowsTheRegisteredPressureGuard(t *testing.T) {
	originalLimit, originalQueue, originalWait := buildGateLimit, buildGateQueue, buildGateWait
	buildGateLimit, buildGateQueue, buildGateWait = 2, 4, time.Second
	t.Cleanup(func() {
		buildGateLimit, buildGateQueue, buildGateWait = originalLimit, originalQueue, originalWait
	})

	base := registryContext()
	// The box installs the gate at construction time, when no pressure policy exists yet.
	ctx := withBuildGate(base)
	require.NotNil(t, buildgate.FromContext(ctx))

	// A build with no pressure policy: the flat reservation, both slots admitted.
	firstRelease, err := buildgate.FromContext(ctx).Acquire(context.Background())
	require.NoError(t, err)
	secondRelease, err := buildgate.FromContext(ctx).Acquire(context.Background())
	require.NoError(t, err)
	firstRelease()
	secondRelease()
	require.Equal(t, resourceguard.LevelNormal, buildgate.FromContext(ctx).Level(),
		"a box with no pressure policy must read normal, not invent pressure")

	// The policy owner registers its guard - AFTER the gate was built - on the shared registry.
	source := registerPressureGuard(base)
	source.set(resourceguard.LevelCritical)
	// The level is PUBLISHED by its owner. Reading the source does not publish it (g3-dm/M09): that
	// is what stops a build admission from running the guard's reclaim hooks.
	require.Equal(t, resourceguard.LevelCritical, resourceguard.FromContext(base).Advance())

	// The function the box installed reads the guard through the registry the two contexts share,
	// even though the gate captured the context before the registration existed.
	require.Equal(t, resourceguard.LevelCritical, buildPressure(ctx)(),
		"the installed pressure function does not see the guard the policy owner registered")
	require.Equal(t, resourceguard.LevelCritical, buildgate.FromContext(ctx).Level(),
		"the reservation did not adopt the level the process reported")
}

// TestTheBuildPressureFunctionIsLazy proves the lookup happens at acquisition time rather than at
// construction: the guard is registered after buildPressure was created, and the function still
// sees it. That ordering is the production one, and a snapshot would fail here.
func TestTheBuildPressureFunctionIsLazy(t *testing.T) {
	base := registryContext()
	pressure := buildPressure(base)
	require.Equal(t, resourceguard.LevelNormal, pressure())

	source := registerPressureGuard(base)
	source.set(resourceguard.LevelArmed)
	require.Equal(t, resourceguard.LevelArmed, resourceguard.FromContext(base).Advance())
	require.Equal(t, resourceguard.LevelArmed, pressure())

	// A different process-wide context has its own registry and its own answer: two contexts cannot
	// share one pressure source by accident.
	require.Equal(t, resourceguard.LevelNormal, buildPressure(registryContext())())
}

// TestTheInstalledGateDefersOnlyAtTheDerivedLimit closes the loop: the level read above actually
// changes admission, which is what "the slots follow pressure" has to mean.
func TestTheInstalledGateDefersOnlyAtTheDerivedLimit(t *testing.T) {
	originalLimit, originalQueue, originalWait := buildGateLimit, buildGateQueue, buildGateWait
	buildGateLimit, buildGateQueue, buildGateWait = 2, 0, 20*time.Millisecond
	t.Cleanup(func() {
		buildGateLimit, buildGateQueue, buildGateWait = originalLimit, originalQueue, originalWait
	})

	base := registryContext()
	ctx := withBuildGate(base)
	gate := buildgate.FromContext(ctx)
	source := registerPressureGuard(base)

	// Normal: two concurrent builds, the third deferred (queue is zero in this fixture).
	firstRelease, err := gate.Acquire(context.Background())
	require.NoError(t, err)
	secondRelease, err := gate.Acquire(context.Background())
	require.NoError(t, err)
	_, err = gate.Acquire(context.Background())
	require.ErrorIs(t, err, buildgate.ErrDeferred)

	// Critical: the derived limit is one build, so a second one is deferred EVEN THOUGH the normal
	// capacity is still free - the slot count is what pressure changes.
	source.set(resourceguard.LevelCritical)
	require.Equal(t, resourceguard.LevelCritical, resourceguard.FromContext(base).Advance(),
		"the policy owner publishes the level")
	require.Equal(t, resourceguard.LevelCritical, gate.Level())
	firstRelease()
	secondRelease()
	criticalRelease, err := gate.Acquire(context.Background())
	require.NoError(t, err, "one build is still allowed at critical pressure")
	_, err = gate.Acquire(context.Background())
	require.ErrorIs(t, err, buildgate.ErrDeferred, "critical pressure must not admit two builds")
	criticalRelease()
}

// TestABuildAdmissionReadsPressureWithoutReclaiming is g3-dm/M09 at the box boundary.
//
// The build reservation's pressure function is a READ: a build admission asks the process guard what
// the policy owner decided. Before the split that read advanced the guard's state machine, so a
// build admission arriving just after pressure rose could complete the transition and run the shed
// hooks - CloseIdle/CloseAll against outbound pools - as a side effect of admitting a configuration
// build. The assertion is the acceptance's: a read must not change the guard's state and must not
// reclaim anything.
func TestABuildAdmissionReadsPressureWithoutReclaiming(t *testing.T) {
	originalLimit, originalQueue, originalWait := buildGateLimit, buildGateQueue, buildGateWait
	buildGateLimit, buildGateQueue, buildGateWait = 2, 4, time.Second
	t.Cleanup(func() {
		buildGateLimit, buildGateQueue, buildGateWait = originalLimit, originalQueue, originalWait
	})

	base := registryContext()
	ctx := withBuildGate(base)
	source := registerPressureGuard(base)
	guard := resourceguard.FromContext(base)
	var closeIdle atomic.Int32
	guard.RegisterShed(func() { closeIdle.Add(1) })
	gate := buildgate.FromContext(ctx)

	// Pressure rises. The source changed; nothing has been published yet.
	source.set(resourceguard.LevelCritical)

	// A build admission runs. It READS the pressure: the published level must not move and the
	// reclaim hook - the close-idle pass in production - must not run.
	release, err := gate.Acquire(context.Background())
	require.NoError(t, err,
		"the reservation is still shaped by the published level, which is normal until its owner "+
			"advances")
	release()
	require.Zero(t, closeIdle.Load(),
		"a build admission ran the process guard's reclaim hooks: CloseIdle/CloseAll could be "+
			"invoked on outbound pools by a configuration build")
	require.Equal(t, resourceguard.LevelNormal, guard.Level(),
		"a build admission advanced the process guard's state machine")

	// Repeated reads likewise change nothing.
	for index := 0; index < 50; index++ {
		_ = buildPressure(ctx)()
	}
	require.Zero(t, closeIdle.Load())
	require.Equal(t, resourceguard.LevelNormal, guard.Level())

	// The owner publishes the level explicitly. Only now do the hooks run and the reservation
	// tighten.
	require.Equal(t, resourceguard.LevelCritical, guard.Advance())
	require.Equal(t, int32(1), closeIdle.Load(), "the critical transition must reclaim exactly once")
	require.Equal(t, resourceguard.LevelCritical, buildPressure(ctx)())
	require.Equal(t, resourceguard.LevelCritical, gate.Level(),
		"the reservation did not adopt the level its owner published")
	require.Equal(t, 1, gate.Budget().Limit, "the critical plan admits one build at a time")

	// Reads after the transition do not reclaim again.
	for index := 0; index < 50; index++ {
		_ = buildPressure(ctx)()
		_ = guard.Stats()
	}
	require.Equal(t, int32(1), closeIdle.Load(), "a read after the transition re-ran the reclaim hooks")
}
