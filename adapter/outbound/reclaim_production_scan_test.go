package outbound

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// The production policy carries a heavy-unit cap of 4 as well as a global cap of 64. The lazy nodes
// that report publishes are the default unit: expanding a dozen light nodes is far inside both of
// their caps. Counting the heavy cap against that total made every publish past the fourth launch a
// full sweep that could only find nothing, turning a probe round into O(N^2) observations.
func TestProductionPolicyDoesNotSweepForLightExpansionsBelowItsGlobalCap(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.start(t)
	var sweeps atomic.Int32
	fixture.manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		sweeps.Add(1)
		return resourceguard.LevelNormal
	})
	fixture.manager.SetDeferredReclaimPolicy(ProductionDeferredReclaimPolicy())

	const nodes = 12
	expanded := make([]*LazyOutbound[string], 0, nodes)
	for index := range nodes {
		node := fixture.create(t, fmt.Sprintf("light-%02d", index))
		expand(t, node)
		expanded = append(expanded, node)
	}
	// Every publish reads the one pressure fact once to scale its demand threshold; a sweep
	// would read it once more through ReclaimDeferredExpansions. Twelve light expansions below
	// the Normal global cap of 64 must therefore produce exactly twelve threshold reads and no
	// sweep (zero evictions, all twelve expansions still resident).
	time.Sleep(100 * time.Millisecond)

	require.Equal(t, nodes, int(sweeps.Load()),
		"each publish reads the pressure fact once for its threshold; a sweep would add a read")
	require.Zero(t, fixture.manager.DeferredEvictions(),
		"twelve light expansions are below the production global cap of 64; their publishes must not "+
			"launch full sweeps for a heavy-unit cap that only 4-megabyte endpoints use")
	require.Equal(t, nodes, fixture.manager.DeferredExpansionCount())
}
