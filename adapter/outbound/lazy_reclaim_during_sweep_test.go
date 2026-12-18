package outbound

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Regression: a sweep blocked inside an eviction cleanup must not lose a publish that lands
// during the sweep. The in-flight sweep's snapshot cannot see it; the coalesced follow-up does.
func TestADeferredReclaimRequestDuringSweepIsNotLost(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.start(t)
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(1 << 20))
	var nodes []*LazyOutbound[string]
	for i := 0; i < 2; i++ {
		node := fixture.create(t, fmt.Sprintf("n%d", i))
		expand(t, node)
		nodes = append(nodes, node)
	}
	require.Equal(t, 2, fixture.manager.DeferredExpansionCount())

	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(2))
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

	// The third expansion crosses MaxExpanded=2 and starts the async demand sweep.
	n3 := fixture.create(t, "n2")
	expand(t, n3)
	nodes = append(nodes, n3)
	select {
	case <-gate.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("demand sweep never reached the eviction cleanup")
	}

	// While the sweep is parked inside Evict (sweeping==true), publish a fourth expansion.
	n4 := fixture.create(t, "n3")
	expand(t, n4)
	nodes = append(nodes, n4)
	t.Logf("during sweep: expanded=%d", fixture.manager.DeferredExpansionCount())

	released = true
	close(gate.release)

	// Wait for the sweep's eviction to become observable (node 0 is LRU).
	settled := false
	for i := 0; i < 2000; i++ {
		if _, ok := nodes[0].Built(); !ok {
			settled = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	require.True(t, settled, "the in-flight sweep did not finish its eviction")

	// The publish during the sweep was over the budget; the coalesced follow-up sweep must bring
	// the namespace back to the budget without waiting for an unrelated trigger.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && fixture.manager.DeferredExpansionCount() > 2 {
		time.Sleep(time.Millisecond)
	}
	final := fixture.manager.DeferredExpansionCount()
	t.Logf("after follow-up sweep: expanded=%d (budget=2)", final)
	require.Equal(t, 2, final, "the request that arrived during the sweep must cause a follow-up sweep")
	// The follow-up is a single coalesced pass: wait a little and confirm nothing loops forever.
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 2, fixture.manager.DeferredExpansionCount())
}
