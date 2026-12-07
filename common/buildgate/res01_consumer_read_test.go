package buildgate

// RES-01 at the consumer layer: the build reservation READS the process pressure policy.
//
// The historical defect was fixed inside common/resourceguard, but the two callers that triggered it
// were consumers: the build reservation (box_buildgate.go) and the deferred reclaim policy. A test
// that only drives resourceguard directly cannot see a regression where the CONSUMER starts
// advancing the process guard - for example by wiring `guard.Advance()` into the pressure function,
// or by having Budget() call it. This test wires the same shape production uses
// (`buildPressure` -> `guard.Level()`), then reports and admits, and requires the process policy to
// be untouched until its owner advances it.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"

	"github.com/stretchr/testify/require"
)

func TestRES01ReportingTheBuildBudgetDoesNotAdvanceTheProcessPolicy(t *testing.T) {
	var pressure atomic.Uint32
	processGuard := resourceguard.NewGuard(resourceguard.DefaultNetworkExtensionConfig(), func() resourceguard.Level {
		return resourceguard.Level(pressure.Load())
	})
	var sheds atomic.Int32
	processGuard.RegisterShed(func() { sheds.Add(1) })

	// The production wiring (box_buildgate.go buildPressure): the reservation reads the published
	// level; it does not observe the source itself.
	gate := NewWithPressure(resourceguard.Config{Limit: 2, Queue: 4, Wait: time.Second}, func() resourceguard.Level {
		return processGuard.Level()
	})

	// The source now says critical. Only the policy owner's advance may publish it.
	pressure.Store(uint32(resourceguard.LevelCritical))
	for index := 0; index < 1000; index++ {
		require.Equal(t, resourceguard.LevelNormal, gate.Level())
		budget := gate.Budget()
		require.Equal(t, resourceguard.LevelNormal, budget.Level)
		require.Equal(t, 2, budget.Limit)
	}
	require.Zero(t, sheds.Load(),
		"reporting the build budget completed a pressure transition and ran the process's reclaim hooks")
	require.Equal(t, resourceguard.LevelNormal, processGuard.Level())
	require.Zero(t, processGuard.Stats().Transitions)

	// A real build admission advances the RESERVATION's own guard (it has no shed hooks), never the
	// process policy: a build must not CloseIdle/CloseAll on outbound pools.
	release, err := gate.Acquire(context.Background())
	require.NoError(t, err)
	release()
	require.Zero(t, sheds.Load(), "a build admission ran the process's reclaim hooks")
	require.Equal(t, resourceguard.LevelNormal, processGuard.Level(),
		"a build admission advanced the process pressure policy")

	// The owner advances; now the reservation's report follows the published level, and the
	// transition's hooks run exactly once.
	require.Equal(t, resourceguard.LevelCritical, processGuard.Advance())
	require.Equal(t, int32(1), sheds.Load())
	require.Equal(t, resourceguard.LevelCritical, gate.Level())
	require.Equal(t, 1, gate.Budget().Limit, "the critical plan must admit one build at a time")
}
