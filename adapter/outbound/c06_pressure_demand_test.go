package outbound

// C-06 follow-up: the demand trigger and the sweep must use the SAME pressure-shrunk count
// bound. NoteExpansionPublished compared the pending count with the unpressurized policy, so at
// Critical the sweep would have released down to an eighth of the configured budget, but the
// expansion that first crossed that smaller bound never asked for the sweep. The namespace then
// stayed over its pressured budget until an unrelated idle walk happened (or never, while the
// pressure was sustained).

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func TestCriticalPressureScalesTheDeferredDemandTrigger(t *testing.T) {
	fixture := newDeferredFixture(t)
	endpoints := make([]adapter.Endpoint, 9)
	expanded := make([]*triggerEndpoint, 9)
	for index := range expanded {
		expanded[index] = &triggerEndpoint{tag: fmt.Sprintf("pressure-demand-%d", index)}
		endpoints[index] = expanded[index]
	}
	ctx := contextWithEndpoint(t, endpoints)
	fixture.manager.SetDeferredReclaimPolicy(DeferredReclaimPolicy{
		MaxExpanded:           64,
		AssumedExpansionBytes: 3 * 1024,
		MaxEvictionsPerSweep:  16,
		MinInterval:           time.Second,
	})
	var pressure atomic.Int32
	fixture.manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		return resourceguard.Level(pressure.Load())
	})

	// At Normal the configured demand budget is still 64: eight expansions stay inside it.
	for index := 0; index < 8; index++ {
		fixture.manager.NoteExpansionPublished(ctx)
	}
	time.Sleep(100 * time.Millisecond)
	for _, endpoint := range expanded {
		require.Zero(t, endpoint.evicted.Load(),
			"the Normal demand budget is 64; eight expansions must not start a sweep")
	}

	// Critical shrinks the same budget to an eighth (8). The ninth expansion now crosses the
	// pressured bound and must ask for the sweep that enforces it.
	pressure.Store(int32(resourceguard.LevelCritical))
	fixture.manager.NoteExpansionPublished(ctx)
	require.Eventually(t, func() bool {
		var evicted int64
		for _, endpoint := range expanded {
			evicted += endpoint.evicted.Load()
		}
		return evicted == 1
	}, 3*time.Second, 10*time.Millisecond,
		"the expansion that crosses the Critical count budget must trigger the existing demand sweep")
}

func TestDemandCountThresholdAtMatchesThePressurizedSweepBudget(t *testing.T) {
	policies := []DeferredReclaimPolicy{
		DefaultDeferredReclaimPolicy(),
		ProductionDeferredReclaimPolicy(),
		{MaxExpanded: 1},
		{MaxExpanded: 0, MaxExpandedPerUnit: map[ResidencyUnit]int{ResidencyUnitHeavy: 4}},
		{MaxExpanded: 0, MaxExpandedPerUnit: map[ResidencyUnit]int{ResidencyUnitDefault: 1}},
		{MaxExpanded: 64, MaxExpandedPerUnit: map[ResidencyUnit]int{ResidencyUnitHeavy: 4}},
		{MaxExpanded: 64, MaxExpandedPerUnit: map[ResidencyUnit]int{ResidencyUnitDefault: 3}},
		{MaxExpanded: 0, MaxExpandedPerUnit: map[ResidencyUnit]int{ResidencyUnitDefault: -1, ResidencyUnitHeavy: 4}},
	}
	levels := []resourceguard.Level{resourceguard.LevelNormal, resourceguard.LevelArmed, resourceguard.LevelCritical}
	for _, policy := range policies {
		for _, level := range levels {
			got, gotCap := policy.demandCountThresholdAt(level)
			want, wantCap := policy.pressurized(level).demandCountThreshold()
			require.Equal(t, want, got, "policy=%+v level=%s", policy, level)
			require.Equal(t, wantCap, gotCap, "policy=%+v level=%s", policy, level)
		}
	}
}
