package outbound

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestExplicitSweepDuringEvictionKeepsWaitingDemandAndRebuilds is the RES-01/R1-R2 host
// combination: an explicit deferred-reclaim sweep evicts the LRU expansion; while its cleanup is
// parked, a demand asks for that same node and another explicit request coalesces a follow-up
// sweep. The demand must wait for the eviction to settle, rebuild through the normal lazy path,
// keep serving while newer reclaims run, and finally the namespace must settle at the budget.
func TestExplicitSweepDuringEvictionKeepsWaitingDemandAndRebuilds(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.start(t)
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(1 << 20))
	n0 := fixture.create(t, "n0")
	expand(t, n0)
	n1 := fixture.create(t, "n1")
	expand(t, n1)
	require.Equal(t, 2, fixture.manager.DeferredExpansionCount())

	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(1))
	gate := &dialGate{entered: make(chan struct{}), release: make(chan struct{})}
	fixture.cleanupGate = gate
	for _, runtime := range fixture.runtimesSnapshot() {
		runtime.cleanupGate = gate
	}
	released := false
	defer func() {
		if !released {
			close(gate.release)
		}
	}()

	ctx := context.Background()
	fixture.manager.RequestDeferredReclaim(ctx, ReclaimCauseExplicit)
	select {
	case <-gate.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("the explicit sweep never reached the LRU eviction cleanup")
	}
	require.Equal(t, LazyStateRetiring, n0.State(), "the LRU node must be the eviction in flight")
	require.Equal(t, LazyStateReady, n1.State())

	// Demand the exact node whose cleanup is still parked. It must wait for the eviction-owned
	// retirement, not fail with os.ErrClosed as a Close-owned terminal state would.
	waiter := newWaiterProbe(ctx)
	result := dialAsync(n0, waiter)
	waiter.waitForWait(t)
	select {
	case outcome := <-result:
		if outcome.conn != nil {
			_ = outcome.conn.Close()
		}
		t.Fatalf("demand returned while the eviction cleanup was still parked: err=%v", outcome.err)
	case <-time.After(50 * time.Millisecond):
	}

	// A second explicit request while that first sweep is in flight coalesces into one follow-up.
	fixture.manager.RequestDeferredReclaim(ctx, ReclaimCauseExplicit)
	released = true
	close(gate.release)

	var outcome dialOutcome
	select {
	case outcome = <-result:
	case <-time.After(5 * time.Second):
		t.Fatal("the demand waited for eviction but never reached its rebuild")
	}
	require.NoError(t, outcome.err)
	require.NotNil(t, outcome.conn)
	defer outcome.conn.Close()
	require.Equal(t, LazyStateReady, n0.State(), "the demand rebuilt the evicted node after retirement settled")
	require.EqualValues(t, 2, n0.Builds(), "one evicted generation plus one replacement generation")

	// The rebuilt expansion is in use by the open connection, so the follow-up sweep must evict
	// the other idle expansion and return the namespace to the count budget.
	require.Eventually(t, func() bool {
		return fixture.manager.DeferredExpansionCount() == 1
	}, 5*time.Second, time.Millisecond, "follow-up sweep did not settle the namespace at the budget")
	require.Equal(t, LazyStateReady, n0.State())
	require.Equal(t, 1, n0.ExpansionObservation().Conns)
	require.Eventually(t, func() bool {
		return n1.State() == LazyStateNeverBuilt && fixture.runtimesSnapshot()[1].cleanupRuns.Load() == 1
	}, 5*time.Second, time.Millisecond, "the follow-up eviction did not finish retiring the other idle generation")
	require.EqualValues(t, 1, fixture.runtimesSnapshot()[0].cleanupRuns.Load(),
		"the evicted first generation was cleaned exactly once")
	require.Len(t, fixture.runtimesSnapshot(), 3)
	require.EqualValues(t, 0, fixture.runtimesSnapshot()[2].cleanupRuns.Load(),
		"the in-use rebuilt generation must not be cleaned by the follow-up sweep")

	// Closing the connection makes the rebuilt generation idle. A later explicit reclaim under a
	// zero-expansion budget must now release it too, without resurrecting the old generation.
	require.NoError(t, outcome.conn.Close())
	require.Eventually(t, func() bool { return n0.ExpansionObservation().Conns == 0 },
		5*time.Second, time.Millisecond, "the rebuilt generation did not observe its connection closing")
	zeroPolicy := budgetPolicy(1)
	zeroPolicy.MaxExpandedPerUnit = map[ResidencyUnit]int{ResidencyUnitDefault: 0}
	fixture.manager.SetDeferredReclaimPolicy(zeroPolicy)
	fixture.manager.RequestDeferredReclaim(ctx, ReclaimCauseExplicit)
	require.Eventually(t, func() bool {
		return fixture.manager.DeferredExpansionCount() == 0 && n0.State() == LazyStateNeverBuilt && fixture.runtimesSnapshot()[2].cleanupRuns.Load() == 1
	}, 5*time.Second, time.Millisecond, "idle rebuilt expansion was not reclaimable after use ended")
	require.Equal(t, LazyStateNeverBuilt, n0.State())
	require.EqualValues(t, 1, fixture.runtimesSnapshot()[2].cleanupRuns.Load(),
		"the rebuilt generation is cleaned after its last connection closes and the reclaim reruns")
	require.EqualValues(t, 2, n0.Builds(), "reclaim released the rebuilt generation without building another")
}
