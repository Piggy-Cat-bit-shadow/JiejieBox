package box_test

// D-stage M06 regression: the real Box deep-idle walk must batch the same-walk LazyOutbound
// NotifyIdleWalk fan-out just like NetworkManager.TrimIdlePools. See the adversary log
// A\debug-adversary\logs\m06-deep-idle-batch.log: with four real lazy Trojan nodes and the first
// sweep parked, one Box.CloseIdleConnections produced two sweeps instead of one.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func TestBoxDeepIdleWalkBatchesLazyNotificationsIntoOneSweep(t *testing.T) {
	instance := newBoxWithOutbounds(t,
		trojanNodeConfig("deep-lazy-1"),
		trojanNodeConfig("deep-lazy-2"),
		trojanNodeConfig("deep-lazy-3"),
		trojanNodeConfig("deep-lazy-4"),
	)
	require.NoError(t, instance.Start())
	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)

	sweepEntered := make(chan struct{})
	releaseSweep := make(chan struct{})
	var pressureReads atomic.Int32
	var once sync.Once
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseSweep) }) }
	t.Cleanup(release)
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		if pressureReads.Add(1) == 1 {
			once.Do(func() { close(sweepEntered) })
			<-releaseSweep
		}
		return resourceguard.LevelNormal
	})

	walkDone := make(chan struct{})
	go func() {
		instance.CloseIdleConnections()
		close(walkDone)
	}()
	select {
	case <-sweepEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the deep-idle walk never started a deferred sweep")
	}
	// Keep the first sweep parked until the whole walk (all four lazy nodes and Box's common
	// boundary request) has completed. This makes the overlap deterministic.
	select {
	case <-walkDone:
	case <-time.After(5 * time.Second):
		t.Fatal("deep-idle walk did not finish while the sweep was parked")
	}
	release()

	// The boundary is one request after EndIdleWalk. With the four per-object reports batched,
	// this is exactly one sweep; the old unbatched path set its rerun bit and made a second.
	require.Never(t, func() bool { return pressureReads.Load() > 1 }, 300*time.Millisecond, 5*time.Millisecond,
		"one Box.CloseIdleConnections with four real lazy Trojan nodes must be one sweep")
	require.EqualValues(t, 1, pressureReads.Load())
}

// TestBoxDeepIdleWalkDoesNotSwallowConcurrentExplicitReclaim shows that the new batch only
// suppresses the same-walk ReclaimCauseIdleWalkReport fan-out. After the Box walk has delivered
// its one boundary and the sweep is in flight, an independent explicit request must still take
// the normal rerun path. Before the explicit call there is no pending rerun; after it, the parked
// first sweep is followed by exactly one more sweep.
func TestBoxDeepIdleWalkDoesNotSwallowConcurrentExplicitReclaim(t *testing.T) {
	instance := newBoxWithOutbounds(t,
		trojanNodeConfig("explicit-lazy-1"),
		trojanNodeConfig("explicit-lazy-2"),
		trojanNodeConfig("explicit-lazy-3"),
		trojanNodeConfig("explicit-lazy-4"),
	)
	require.NoError(t, instance.Start())
	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)

	sweepEntered := make(chan struct{})
	releaseSweep := make(chan struct{})
	var pressureReads atomic.Int32
	var once sync.Once
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseSweep) }) }
	t.Cleanup(release)
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		if pressureReads.Add(1) == 1 {
			once.Do(func() { close(sweepEntered) })
			<-releaseSweep
		}
		return resourceguard.LevelNormal
	})

	walkDone := make(chan struct{})
	go func() {
		instance.CloseIdleConnections()
		close(walkDone)
	}()
	select {
	case <-sweepEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the deep-idle walk never started its one batched sweep")
	}
	select {
	case <-walkDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the batched Box walk did not finish while its boundary sweep was parked")
	}
	// No second cause has arrived yet: the four same-walk reports were swallowed, and the
	// boundary started this sweep rather than scheduling a rerun behind another sweep.
	require.EqualValues(t, 1, pressureReads.Load())

	// The batch is already closed. An independent explicit request during the in-flight sweep
	// must set the single coalesced rerun rather than be dropped by the Box's batch bookkeeping.
	manager.RequestDeferredReclaim(context.Background(), outbound.ReclaimCauseExplicit)
	release()

	require.Eventually(t, func() bool { return pressureReads.Load() >= 2 }, 5*time.Second, time.Millisecond,
		"an independent explicit request during the Box walk's in-flight sweep was swallowed")
	require.Never(t, func() bool { return pressureReads.Load() > 2 }, 200*time.Millisecond, 5*time.Millisecond,
		"the explicit rerun must coalesce to one follow-up, not a loop")
}

// TestBoxDeepIdleBoundaryDuringInFlightSweepSchedulesRerun covers the second old-contract point:
// when a separate sweep (started explicitly here) is parked, a completed Box deep-idle walk's
// boundary must still set the coalesced rerun. The boundary is outside Begin/EndIdleWalk; batching
// only swallowed the walk's per-object reports. If the boundary were suppressed by an open batch
// or misclassified as an idle report, the parked sweep would be followed by only one sweep total.
func TestBoxDeepIdleBoundaryDuringInFlightSweepSchedulesRerun(t *testing.T) {
	instance := newBoxWithOutbounds(t,
		trojanNodeConfig("boundary-lazy-1"),
		trojanNodeConfig("boundary-lazy-2"),
		trojanNodeConfig("boundary-lazy-3"),
		trojanNodeConfig("boundary-lazy-4"),
	)
	require.NoError(t, instance.Start())
	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)

	sweepEntered := make(chan struct{})
	releaseSweep := make(chan struct{})
	var pressureReads atomic.Int32
	var once sync.Once
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseSweep) }) }
	t.Cleanup(release)
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		if pressureReads.Add(1) == 1 {
			once.Do(func() { close(sweepEntered) })
			<-releaseSweep
		}
		return resourceguard.LevelNormal
	})

	manager.RequestDeferredReclaim(context.Background(), outbound.ReclaimCauseExplicit)
	select {
	case <-sweepEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the explicit initial sweep never started")
	}
	// The first sweep is in flight. Now complete a real Box deep-idle walk; its boundary must be
	// an independent IdleWalk cause (not the suppressed per-object report) and set rerun=true.
	walkDone := make(chan struct{})
	go func() {
		instance.CloseIdleConnections()
		close(walkDone)
	}()
	select {
	case <-walkDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Box walk did not finish while the explicit sweep was parked")
	}
	require.EqualValues(t, 1, pressureReads.Load())
	release()

	require.Eventually(t, func() bool { return pressureReads.Load() >= 2 }, 5*time.Second, time.Millisecond,
		"the Box boundary during an in-flight sweep did not schedule the coalesced rerun")
	require.Never(t, func() bool { return pressureReads.Load() > 2 }, 200*time.Millisecond, 5*time.Millisecond)
}
