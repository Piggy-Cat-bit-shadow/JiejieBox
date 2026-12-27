package outbound

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// admissionHeavyEndpoint is the smallest published/unpublished Heavy expansion the admission and
// sweep arithmetic need. Evict is the real ownership decision: only an idle expanded endpoint can
// be released, and it stops reporting Expanded afterwards.
type admissionHeavyEndpoint struct {
	countingEndpoint
	expanded atomic.Bool
	evictMu  sync.Mutex
	evicted  atomic.Int32
}

func newAdmissionHeavyEndpoint(tag string, expanded bool) *admissionHeavyEndpoint {
	endpoint := &admissionHeavyEndpoint{}
	endpoint.tag = tag
	endpoint.unit = ResidencyUnitHeavy
	endpoint.expanded.Store(expanded)
	return endpoint
}

func (e *admissionHeavyEndpoint) ExpansionObservation() ExpansionObservation {
	observation := ExpansionObservation{Expanded: e.expanded.Load(), Unit: ResidencyUnitHeavy}
	if e.keepBusy {
		observation.Leased = 1
	}
	return observation
}

func (e *admissionHeavyEndpoint) Evict() bool {
	e.evictMu.Lock()
	defer e.evictMu.Unlock()
	if !e.expanded.Swap(false) {
		return false
	}
	e.evicted.Add(1)
	return true
}

func admissionReserved(t *testing.T, manager *Manager, unit ResidencyUnit) int {
	t.Helper()
	manager.deferredReclaim.access.Lock()
	defer manager.deferredReclaim.access.Unlock()
	return manager.deferredReclaim.buildReserved[unit]
}

func TestAHeavyBuildAdmissionReservesWithinUnitCapAndCancels(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.manager.SetDeferredReclaimPolicy(heavyCapPolicy(100, 2))
	ctx := contextWithEndpoint(t, nil)

	releaseOne, err := fixture.manager.AcquireHeavyExpansionBuild(ctx)
	require.NoError(t, err)
	releaseTwo, err := fixture.manager.AcquireHeavyExpansionBuild(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))

	waitCtx, cancel := context.WithCancel(ctx)
	var releaseThree func()
	third := make(chan error, 1)
	go func() {
		release, acquireErr := fixture.manager.AcquireHeavyExpansionBuild(waitCtx)
		if acquireErr == nil {
			releaseThree = release
		}
		third <- acquireErr
	}()
	select {
	case acquireErr := <-third:
		t.Fatalf("third build was admitted over a heavy cap of 2: err=%v", acquireErr)
	case <-time.After(80 * time.Millisecond):
	}
	cancel()
	require.ErrorIs(t, <-third, context.Canceled)
	require.Nil(t, releaseThree)
	require.Equal(t, 2, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))

	// Release is idempotent: a double release must not give the slot away twice.
	releaseOne()
	releaseOne()
	require.Equal(t, 1, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
	releaseFour, err := fixture.manager.AcquireHeavyExpansionBuild(ctx)
	require.NoError(t, err, "the released reservation must admit the next build")
	require.Equal(t, 2, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
	releaseFour()
	releaseTwo()
	require.Equal(t, 0, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
}

func TestAHeavyBuildAdmissionEvictsOnlyIdlePublishedToAdmit(t *testing.T) {
	idle := newAdmissionHeavyEndpoint("idle-heavy", true)
	busy := newAdmissionHeavyEndpoint("busy-heavy", true)
	busy.keepBusy = true
	fixture := newDeferredFixture(t)
	fixture.manager.SetDeferredReclaimPolicy(heavyCapPolicy(100, 1))
	ctx := contextWithEndpoint(t, []adapter.Endpoint{busy})

	// A live heavy resident fills the cap and must not be evicted; the waiter is cancellable.
	cancelCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	_, err := fixture.manager.AcquireHeavyExpansionBuild(cancelCtx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Zero(t, busy.evicted.Load(), "an in-use heavy resident must never be evicted to admit a build")
	require.Equal(t, 0, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))

	// An idle resident fills the cap; the existing sweep must free it for the waiting build.
	ctx = contextWithEndpoint(t, []adapter.Endpoint{idle})
	acquired := make(chan func(), 1)
	acquireErr := make(chan error, 1)
	go func() {
		release, acquireError := fixture.manager.AcquireHeavyExpansionBuild(ctx)
		if acquireError != nil {
			acquireErr <- acquireError
			return
		}
		acquired <- release
	}()
	select {
	case release := <-acquired:
		require.EqualValues(t, 1, idle.evicted.Load())
		require.Equal(t, 1, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
		release()
	case err := <-acquireErr:
		t.Fatalf("admission failed instead of evicting the idle resident: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("admission did not evict the idle resident and proceed")
	}
	require.Equal(t, 0, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
}

func TestASweepCountsReservationsAgainstTheHeavyCap(t *testing.T) {
	first := newAdmissionHeavyEndpoint("first", true)
	second := newAdmissionHeavyEndpoint("second", false)
	fixture := newDeferredFixture(t)
	fixture.manager.SetDeferredReclaimPolicy(heavyCapPolicy(100, 2))
	ctx := contextWithEndpoint(t, []adapter.Endpoint{first, second})

	// one published + one reservation = cap; this is the state a sweep must see.
	release, err := fixture.manager.AcquireHeavyExpansionBuild(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
	second.expanded.Store(true)

	result := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)
	require.Equal(t, 1, result.Building)
	require.Equal(t, 2, result.Expanded)
	require.GreaterOrEqual(t, result.Evicted, 1,
		"published 2 + reserved 1 is over the heavy cap 2, so an idle published heavy must be reclaimed: %+v", result)
	release()
	require.Equal(t, 0, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
}

type admissionBlockingInventory struct {
	*admissionHeavyEndpoint
	once    sync.Once
	entered chan struct{}
	resume  chan struct{}
}

func (e *admissionBlockingInventory) ExpansionObservation() ExpansionObservation {
	e.once.Do(func() {
		close(e.entered)
		<-e.resume
	})
	return e.admissionHeavyEndpoint.ExpansionObservation()
}

func TestAHeavyBuildAdmissionRejectsCanceledInventorySnapshot(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.manager.SetDeferredReclaimPolicy(heavyCapPolicy(100, 2))
	blocked := &admissionBlockingInventory{
		admissionHeavyEndpoint: newAdmissionHeavyEndpoint("blocked-inventory", false),
		entered:                make(chan struct{}),
		resume:                 make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(contextWithEndpoint(t, []adapter.Endpoint{blocked}))
	defer cancel()
	type result struct {
		release func()
		err     error
	}
	done := make(chan result, 1)
	go func() {
		release, acquireErr := fixture.manager.AcquireHeavyExpansionBuild(ctx)
		done <- result{release: release, err: acquireErr}
	}()
	select {
	case <-blocked.entered:
	case <-time.After(time.Second):
		t.Fatal("admission did not enter the blocking inventory snapshot")
	}
	cancel()
	close(blocked.resume)
	var acquired result
	select {
	case acquired = <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelled Acquire blocked after inventory resumed")
	}
	if acquired.release != nil {
		acquired.release()
	}
	require.Nil(t, acquired.release, "a cancelled request must not return a reservation lease")
	require.ErrorIs(t, acquired.err, context.Canceled,
		"cancelling while expansionInventory runs must not grant a reservation")
	require.Equal(t, 0, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))

	// The two slots are still free: cancellation consumed no reservation.
	freshCtx := contextWithEndpoint(t, []adapter.Endpoint{blocked})
	releaseOne, err := fixture.manager.AcquireHeavyExpansionBuild(freshCtx)
	require.NoError(t, err)
	releaseTwo, err := fixture.manager.AcquireHeavyExpansionBuild(freshCtx)
	require.NoError(t, err)
	require.Equal(t, 2, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
	releaseOne()
	releaseTwo()
	require.Equal(t, 0, admissionReserved(t, fixture.manager, ResidencyUnitHeavy))
}
