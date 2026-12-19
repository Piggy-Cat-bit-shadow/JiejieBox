package outbound

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

func TestReplacementDuringSweepKeepsOldLeasedHandoffAndNewPublisher(t *testing.T) {
	ctx := context.Background()
	fixture := newAttackFixture(t)
	fixture.startAll(t)
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(1000))
	cleanup := fixture.gate(t, func(config *attackConfig, gate *attackGate) { config.cleanupGate = gate })
	logger := log.NewNOPFactory().Logger()
	require.NoError(t, fixture.manager.ReplaceOwned(ctx, nil, logger, "p/n", "attack", nil, "p"))
	oldObject, ok := fixture.manager.Outbound("p/n")
	require.True(t, ok)
	old := oldObject.(*LazyOutbound[string])
	expandAttack(t, old)
	policy := budgetPolicy(1)
	policy.MaxExpandedPerUnit = map[ResidencyUnit]int{ResidencyUnitDefault: 0}
	fixture.manager.SetDeferredReclaimPolicy(policy)
	fixture.manager.RequestDeferredReclaim(ctx, ReclaimCauseExplicit)
	cleanup.waitEntered(t)
	require.Equal(t, LazyStateRetiring, old.State())
	release, leased := fixture.manager.AcquireOutbound(old)
	require.True(t, leased)
	defer release()
	waiter := newWaiterProbe(ctx)
	result := dialAsync(old, waiter)
	waiter.waitForWait(t)
	// A leased demand waits for the old generation's current eviction, while publication
	// installs a distinct descriptor under the same tag.
	require.NoError(t, fixture.manager.ReplaceOwned(ctx, nil, logger, "p/n", "attack", nil, "p"))
	require.NoError(t, fixture.manager.CompletePublication("p", []string{"p/n"}))
	nextObject, ok := fixture.manager.Outbound("p/n")
	require.True(t, ok)
	require.NotSame(t, oldObject, nextObject)
	next := nextObject.(*LazyOutbound[string])
	require.Zero(t, next.Builds())
	cleanup.open()
	outcome := awaitOutcome(t, result)
	require.NoError(t, outcome.err)
	require.EqualValues(t, 2, old.Builds())
	require.Equal(t, LazyStateReady, old.State())
	release()
	require.Eventually(t, func() bool { return old.State() == LazyStateClosed }, time.Second, time.Millisecond)
	require.Len(t, fixture.runtimesSnapshot(), 2)
	for _, r := range fixture.runtimesSnapshot() {
		require.EqualValues(t, 1, r.cleanupRuns.Load())
	}
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(1000))
	expandAttack(t, next)
	require.Equal(t, LazyStateReady, next.State())
	require.EqualValues(t, 1, next.Builds())
	require.EqualValues(t, 0, fixture.runtimesSnapshot()[2].cleanupRuns.Load())
}
