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
	// Let any async sweep the publishes requested reach its pressure snapshot and return.
	time.Sleep(100 * time.Millisecond)

	require.Equal(t, 0, int(sweeps.Load()),
		"twelve light expansions are below the production global cap of 64; their publishes must not "+
			"launch full sweeps for a heavy-unit cap that only 4-megabyte endpoints use")
	require.Equal(t, nodes, fixture.manager.DeferredExpansionCount())
}
