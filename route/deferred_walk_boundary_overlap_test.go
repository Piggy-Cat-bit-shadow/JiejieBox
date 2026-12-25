package route

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	adapteroutbound "github.com/sagernet/sing-box/adapter/outbound"
	"github.com/stretchr/testify/require"
)

// A walk that begins while a sweep is in flight can finish after that sweep has returned. Its
// boundary request must still cover an expansion the in-flight snapshot missed; otherwise the
// per-object reports batched during the walk leave no trigger until MinInterval expires.
func TestIdleWalkStartedDuringSweepStillRerunsWhenItsBoundaryArrivesAfterTheSweep(t *testing.T) {
	first := &deferredBudgetEndpoint{tag: "late-boundary-first"}
	second := &deferredBudgetEndpoint{tag: "late-boundary-second"}
	third := &deferredBudgetEndpoint{tag: "late-boundary-third"}
	second.expanded.Store(true)
	third.expanded.Store(true)
	manager, ctx := newRealDeferredBudget(t, []adapter.Endpoint{first, second, third})
	policy := adapteroutbound.DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = 1
	policy.MaxBytes = 0
	policy.MaxExpandedPerUnit = nil
	policy.MaxEvictionsPerSweep = 8
	policy.MinInterval = time.Minute
	manager.SetDeferredReclaimPolicy(policy)

	firstObserved := make(chan struct{})
	secondObserved := make(chan struct{})
	releaseSecond := make(chan struct{})
	var firstOnce, secondOnce sync.Once
	first.onObserve = func() { firstOnce.Do(func() { close(firstObserved) }) }
	second.onObserve = func() {
		secondOnce.Do(func() {
			close(secondObserved)
			<-releaseSecond
		})
	}
	enterWalk := make(chan struct{})
	leaveWalk := make(chan struct{})
	var leaves sync.Once
	releaseWalk := func() { leaves.Do(func() { close(leaveWalk) }) }
	defer releaseWalk()
	network := &NetworkManager{
		router: &deferredWalkRouter{onTrim: func() {
			close(enterWalk)
			<-leaveWalk
		}},
		outbound: manager,
		ctx:      ctx,
	}

	// First sweep snapshots first=false, second=true, third=true. The first endpoint expands
	// after its observation; the second observation parks the sweep while the walk begins.
	manager.RequestDeferredReclaim(ctx, adapteroutbound.ReclaimCauseIdleWalk)
	<-firstObserved
	first.expanded.Store(true)
	<-secondObserved
	walkDone := make(chan struct{})
	go func() {
		network.TrimIdlePools(context.Background())
		close(walkDone)
	}()
	<-enterWalk
	close(releaseSecond)

	// Let the first sweep finish after its eviction; at this point its snapshot missed first.
	require.Eventually(t, func() bool { return manager.DeferredEvictions() > 0 },
		5*time.Second, time.Millisecond, "the first sweep did not evict an over-budget endpoint")
	time.Sleep(100 * time.Millisecond)
	evictionsBeforeBoundary := manager.DeferredEvictions()
	releaseWalk()
	<-walkDone

	require.Eventually(t, func() bool { return manager.DeferredEvictions() > evictionsBeforeBoundary },
		2*time.Second, time.Millisecond,
		"the walk boundary that arrived after the sweep must cover the expansion it overlapped")
	require.LessOrEqual(t, manager.DeferredExpansionCount(), 1)
}
