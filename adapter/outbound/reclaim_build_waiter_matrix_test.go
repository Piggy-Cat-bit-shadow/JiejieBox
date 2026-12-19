package outbound

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type parkBuildWaitContext struct {
	context.Context
	gate *attackGate
}

func (c *parkBuildWaitContext) Done() <-chan struct{} {
	c.gate.enter()
	return c.Context.Done()
}

func TestBuildWaiterSurvivesEvictionImmediatelyAfterPublication(t *testing.T) {
	fixture := newAttackFixture(t)
	node := fixture.create(t, "build-waiter")
	fixture.startAll(t)
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(1000))
	buildGate := fixture.gate(t, func(config *attackConfig, gate *attackGate) { config.buildGate = gate })
	cleanupGate := fixture.gate(t, func(config *attackConfig, gate *attackGate) { config.cleanupGate = gate })
	waitGate := newAttackGate()
	t.Cleanup(waitGate.open)
	first := dialAsync(node, context.Background())
	buildGate.waitEntered(t)
	require.Equal(t, LazyStateBuilding, node.State())
	second := dialAsync(node, &parkBuildWaitContext{Context: context.Background(), gate: waitGate})
	waitGate.waitEntered(t)
	// The second demand has captured the first build's settled channel but has yet to read the
	// result. Allow the first demand to complete and release its runtime.
	buildGate.open()
	require.NoError(t, awaitOutcome(t, first).err)
	require.Equal(t, LazyStateReady, node.State())
	policy := budgetPolicy(1)
	policy.MaxExpandedPerUnit = map[ResidencyUnit]int{ResidencyUnitDefault: 0}
	fixture.manager.SetDeferredReclaimPolicy(policy)
	fixture.manager.RequestDeferredReclaim(context.Background(), ReclaimCauseExplicit)
	cleanupGate.waitEntered(t)
	require.Equal(t, LazyStateRetiring, node.State())
	// This retirement belongs to eviction: it will return to NeverBuilt, not Closed.
	waitGate.open()
	select {
	case outcome := <-second:
		if outcome.conn != nil {
			_ = outcome.conn.Close()
		}
		t.Fatalf("waiting demand returned during nonterminal eviction: %v", outcome.err)
	case <-time.After(50 * time.Millisecond):
	}
	cleanupGate.open()
	require.NoError(t, awaitOutcome(t, second).err)
}
