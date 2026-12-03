package oomkiller

// The crisis-handover contract of the explicit post-close pass.
//
// # The case these tests pin
//
// The explicit pass runs on the single reclaim executor. A poll can observe real pressure between two
// of its layers, queue the destructive reset, and the pass then stops at that boundary so the reset
// does not wait behind a pool walk it does not need. The reset is not guaranteed to run: it re-samples
// first and revokes itself when the footprint has fallen back below the armed line.
//
// That revocation must cancel ONLY the crisis-specific action. The layers the explicit pass had not
// reached yet are still owed: they belong to the user's close-all, not to the crisis. The old code
// returned from the pass at the boundary, consumed the request, then let the crisis return without a
// reset - so the remaining L2/L3 were dropped and never ran again.
//
// The tests use the simulated clock and call poll from inside the layer that is running, so which
// layer the crisis interrupts is a fact of the fixture rather than a race the test hopes to hit.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// queueCrisisDuringCacheTrim installs the L1 hook that makes the interleaving deterministic: the
// explicit pass is already running, and a measured 46 MiB poll queues the crisis before the pass
// reaches its first boundary. After poll returns, sampleFunc answers with the crisis' re-sample.
//
// The injection is single-shot. The hook is no longer reached only by the explicit pass: the crisis
// itself runs L1 (cheap layer) before it decides whether the reset is owed, so a second invocation is
// the fixture being consulted twice, not a second interleaving. Firing the injection twice would
// close the same notification channel twice and panic inside the layer it is trying to observe.
func queueCrisisDuringCacheTrim(fixture *layeredTimer, resample func() memorySample, queued chan<- struct{}) {
	var once sync.Once
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		once.Do(func() {
			fixture.note("cache")
			fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(46) }
			fixture.adaptiveTimer.poll()
			fixture.adaptiveTimer.sampleFunc = resample
			close(queued)
		})
		return 0
	}
}

// The crisis revokes itself against the re-sample. The explicit pass must still complete the layers
// it had not reached, without the crisis touching the network.
//
// RED on the P2 implementation: the pass returned at the boundary, the request had already been
// consumed, the crisis returned without a reset and NOTHING ran the remaining pools/runtime layers.
func TestRevokedCrisisDoesNotDropTheDeferredPostCloseLayers(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	var resets atomic.Int32
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) { resets.Add(1) }

	queued := make(chan struct{})
	queueCrisisDuringCacheTrim(fixture, func() memorySample { return idleSample(27) }, queued)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	select {
	case <-queued:
	case <-time.After(5 * time.Second):
		t.Fatal("the explicit pass never reached its cache layer")
	}

	// The executor runs the queued crisis, which revokes itself, and then the deferred layers.
	require.Eventually(t, fixture.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)

	require.Zero(t, resets.Load(),
		"the crisis must revoke itself against the 27 MiB re-sample, not reset the network")
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"the revoked crisis must not consume the pools/runtime layers the explicit pass still owed")

	snapshot := observer.snapshot(*clock)
	require.Equal(t, uint64(2), snapshot.Actions,
		"the preempted pass and its deferred completion are two measured actions")
	preempted := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindPostClose, preempted.Kind)
	require.Equal(t, "cache (crisis pending)", preempted.Stage)
	completed := snapshot.Recent[1]
	require.Equal(t, reclaimActionKindPostClose, completed.Kind,
		"the deferred work is still the explicit pass, not an idle inference")
	require.Equal(t, "runtime", completed.Stage,
		"the deferred completion must reach the runtime layer")
	require.Zero(t, completed.GainBytes, "the fixture footprint does not fall")
}

// The other half of the same handover: when the crisis really executes, its destructive pass flushes
// the cache, retires every reusable pool through ReleaseMemory and forces one GC. Those are exactly
// the three layers the explicit pass was going to run, so the deferred work is COVERED, not dropped:
// no pool walk and no collection may follow the reset for the deferred layers.
//
// # Why the collection count is now two
//
// The crisis first runs its cheap layer (L1 plus one collection) so that a measurement can decide
// whether the reset is still owed. Here the re-sample still reads 46 MiB, so the reset runs and its
// own collection follows: one collection to be able to re-measure, one to collect what the reset
// released. That is the designed cost of the cheap-first decision, and it is charged only when the
// process is still under its budget. What must NOT happen is a THIRD collection, or a pool walk, from
// the deferred pass - that is what the counters and the layer order below assert.
func TestExecutedCrisisCoversTheDeferredPostCloseLayers(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	var resets atomic.Int32
	var collections atomic.Int32
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) { resets.Add(1) }
	// Count the forced collections without recording a layer, so "pools" in the order can only come
	// from a deferred post-close pass.
	fixture.adaptiveTimer.freeOSMemory = func() { collections.Add(1) }

	queued := make(chan struct{})
	// The re-sample still reads 46 MiB, so the crisis does NOT revoke itself.
	queueCrisisDuringCacheTrim(fixture, func() memorySample { return idleSample(46) }, queued)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	select {
	case <-queued:
	case <-time.After(5 * time.Second):
		t.Fatal("the explicit pass never reached its cache layer")
	}
	require.Eventually(t, func() bool {
		return observer.snapshot(*clock).Actions >= 2 && fixture.adaptiveTimer.executorIdle()
	}, 5*time.Second, time.Millisecond)

	require.Equal(t, int32(1), resets.Load(), "the measured crisis must run exactly one reset")
	require.Equal(t, int32(2), collections.Load(),
		"one collection lets the crisis re-measure, one collects what the reset released; a deferred pass must not add a third")
	require.Equal(t, []string{"cache"}, fixture.recordedOrder(),
		"one L1 entry is all this fixture can record - its hook is single-shot - and no deferred pool walk may follow the reset; a pool walk would appear here as \"pools\"")

	snapshot := observer.snapshot(*clock)
	require.Equal(t, uint64(2), snapshot.Actions)
	last := snapshot.Recent[len(snapshot.Recent)-1]
	require.Equal(t, reclaimActionKindCrisis, last.Kind)
	require.Equal(t, "network-reset", last.Stage)
}
