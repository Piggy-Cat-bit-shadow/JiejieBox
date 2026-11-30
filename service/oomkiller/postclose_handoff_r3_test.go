package oomkiller

// The C2 handoff contract of the explicit post-close pass.
//
// # The three defects these tests pin
//
//  1. stop() clears the continuation slot and sets reclaimStopped under access, but the worker's
//     write-back took the lock separately and only checked the flag OUTSIDE it. A worker parked in
//     that window wrote a continuation back onto a timer whose stop() had already returned.
//  2. the completion was handed the count and the layer list of the part that already ran, so one
//     L1 trim of 9 entries was reported twice, and the completion claimed layers it never ran.
//  3. report-only mode collected in releaseMemory and then again in the completion's runtime
//     layer: two full GCs for one diagnostic action, the first before the pool walk that made the
//     collection useful.
//
// The tests use the simulated clock and a hook inside the handoff, so the interleaving is a fact
// of the fixture rather than a race the test hopes to hit.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// TestStopDuringContinuationHandoffDropsTheLateWriteBack parks the worker inside the handoff,
// stops the lifecycle to completion, and only then lets the write-back run. The retired timer must
// stay empty, must not touch an owner afterwards, and its replacement must accept a new batch on
// its own state.
func TestStopDuringContinuationHandoffDropsTheLateWriteBack(t *testing.T) {
	fixture, _, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	queued := make(chan struct{})
	queueCrisisDuringCacheTrim(fixture, func() memorySample { return idleSample(27) }, queued)

	atHandoff := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	timer.holdPostCloseHook = func() {
		once.Do(func() { close(atHandoff) })
		<-release
	}
	defer func() { timer.holdPostCloseHook = nil }()

	require.True(t, timer.requestPostCloseReclaim())
	acknowledgeGrace(t, timer, clock)
	select {
	case <-atHandoff:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the worker never reached the continuation handoff")
	}

	stopped := make(chan timerState, 1)
	go func() { stopped <- timer.stop() }()
	// stop() has set reclaimStopped and cleared the slot before it starts waiting for the worker.
	require.Eventually(t, timer.reclaimIsStopped, 5*time.Second, time.Millisecond,
		"stop never entered")
	close(release)
	var state timerState
	select {
	case state = <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not join the worker")
	}

	require.Equal(t, []string{"cache"}, fixture.recordedOrder())
	require.Nil(t, timer.pendingReclaim)
	require.Nil(t, timer.takePostCloseContinuation(),
		"a joined stop must leave no continuation on the retired timer")
	require.False(t, timer.requestPostCloseReclaim(),
		"a retired timer must keep refusing new batches")

	// The replacement starts from the carried state only: the old timer's slot is not part of it.
	replacement := newAdaptiveTimer(timer.logger, timer.network, timer.connections, nil, nil, timer.pressure, timer.timerConfig)
	replacement.policyMode = policyModeNetworkExtension
	replacement.start(&state)
	require.True(t, replacement.requestPostCloseReclaim(),
		"the new instance must accept a batch independently of the retired one")
	require.Nil(t, replacement.takePostCloseContinuation())
	replacement.stop()
}

// TestResumedSegmentDoesNotRepeatTheCacheCount is the C2 accounting case: one L1 trim of 9 entries,
// a crisis queued from inside it, and a revoked crisis that completes L2/L3. The first record owns
// the cache layer and the 9; the completion owns only the layers it executed and has no cache
// count, because it ran no cache layer.
func TestResumedSegmentDoesNotRepeatTheCacheCount(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	queued := make(chan struct{})
	queueCrisisDuringCacheTrim(fixture, func() memorySample { return idleSample(27) }, queued)
	trim := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		trim(ctx)
		return 9
	}

	require.True(t, timer.requestPostCloseReclaim())
	acknowledgeGrace(t, timer, clock)
	<-queued
	records := waitForReclaimActions(t, timer, observer, clock, 2).Recent
	require.Len(t, records, 2)

	require.Equal(t, reclaimActionKindPostClose, records[0].Kind)
	require.Equal(t, "cache (crisis pending)", records[0].Stage)
	require.Equal(t, 9, records[0].CacheEntriesRemoved)
	require.True(t, records[0].CacheEntriesKnown,
		"the segment that ran L1 reports the real count")

	require.Equal(t, reclaimActionKindPostClose, records[1].Kind)
	require.Equal(t, "runtime", records[1].Stage,
		"the completion reports only the layers this segment executed")
	require.False(t, records[1].CacheEntriesKnown,
		"one cache trim must be charged to exactly one action")
	require.Equal(t, -1, records[1].CacheEntriesRemoved,
		"the completion ran no cache layer, so it reports the count as unknown")
	require.Zero(t, records[1].GainBytes)
}

// TestReportOnlyCrisisCollectsOnceAfterTheOwedPoolLayer is the C2 report-only case: a report-only
// crisis runs in the slot an interrupted explicit pass handed over. It must run the owed pool
// layer and then exactly ONE collection, after that layer. The old order was
// cache -> runtime (crisis' own GC) -> pools -> runtime (completion), i.e. two collections.
func TestReportOnlyCrisisCollectsOnceAfterTheOwedPoolLayer(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	timer.killerDisabled = true
	var collections atomic.Int32
	timer.freeOSMemory = func() {
		fixture.note("gc")
		collections.Add(1)
	}
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) {
		resets.Add(1)
		fixture.note("unexpected network reset")
	}
	queued := make(chan struct{})
	queueCrisisDuringCacheTrim(fixture, func() memorySample { return idleSample(46) }, queued)

	require.True(t, timer.requestPostCloseReclaim())
	acknowledgeGrace(t, timer, clock)
	<-queued
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	require.Zero(t, resets.Load(), "report-only must not reset the network")
	require.Equal(t, int32(1), collections.Load(),
		"report-only must perform exactly one forced collection")
	require.Equal(t, []string{"cache", "pools", "gc"}, fixture.recordedOrder(),
		"the single collection must run AFTER the owed pool walk")

	snapshot := observer.snapshot(*clock)
	require.Equal(t, uint64(3), snapshot.Actions,
		"the interrupted pass, the report-only crisis and its completion are three actions")
	require.Equal(t, "cache (crisis pending)", snapshot.Recent[0].Stage)
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[1].Kind)
	require.Equal(t, "report-only", snapshot.Recent[1].Stage)
	completion := snapshot.Recent[2]
	require.Equal(t, reclaimActionKindPostClose, completion.Kind)
	require.Equal(t, "runtime", completion.Stage)
	require.False(t, completion.CacheEntriesKnown,
		"the completion ran no cache layer and must not borrow the count")
}

// TestReportOnlyCrisisWithoutAnOwedPassCollectsOnce is the other half of the rule: a report-only
// crisis that does not take over an explicit pass still performs its own single collection. The
// deferred-cost design must not turn the ordinary path into "no collection at all".
func TestReportOnlyCrisisWithoutAnOwedPassCollectsOnce(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	timer.killerDisabled = true
	var collections atomic.Int32
	timer.freeOSMemory = func() { collections.Add(1) }
	fixture.setUsage(46)
	timer.sampleFunc = func() memorySample { return idleSample(46) }

	timer.poll()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	require.Equal(t, int32(1), collections.Load())
	snapshot := observer.snapshot(*clock)
	require.Equal(t, uint64(1), snapshot.Actions)
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[0].Kind)
	require.Equal(t, "report-only", snapshot.Recent[0].Stage)
}

// TestStartedNetworkExtensionPolicyStopsAndRestarts uses a REAL started oomkiller Service whose
// timer runs the NetworkExtension policy, not a bare timer fixture: it is the C2 "started NE
// policy fixture" that proves stop/restart at the Service boundary (the daemon's existing fixture
// only cancels a context and never starts the registered service). The request is accepted before
// the stop, refused after it, and accepted by the NEW timer after the restart; the stopped timer
// keeps no continuation and no pending request for someone else to inherit.
func TestStartedNetworkExtensionPolicyStopsAndRestarts(t *testing.T) {
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	created, err := NewService(ctx, log.NewNOPFactory().Logger(), "oomkiller", option.OOMKillerServiceOptions{
		MemoryLimitOverride: 1 << 30,
	})
	require.NoError(t, err)
	policy, isService := created.(*Service)
	require.True(t, isService)
	// The canonical NetworkExtension mode is selected by the iOS platform interface in production;
	// this host cannot provide one, so the started Service is put in that policy explicitly. The
	// timer, lifecycle, request path and stop/start behaviour under test are the production ones.
	policy.timerConfig.policyMode = policyModeNetworkExtension

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, policy.Start(adapter.StartStateStart, scope))
	retired := policy.adaptiveTimer.Load()
	require.NotNil(t, retired)
	require.True(t, policy.RequestPostCloseReclaim(), "a started NE policy accepts the request")
	require.Nil(t, retired.takePostCloseContinuation())

	require.NoError(t, scope.Close())
	require.True(t, retired.reclaimIsStopped())
	require.False(t, policy.RequestPostCloseReclaim(), "a stopped lifecycle refuses")
	require.Nil(t, retired.takePostCloseContinuation(),
		"the stopped timer must not keep work for the next owner")
	retired.access.Lock()
	require.Nil(t, retired.pendingReclaim)
	retired.access.Unlock()

	restartScope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, policy.Start(adapter.StartStateStart, restartScope))
	replacement := policy.adaptiveTimer.Load()
	require.NotSame(t, retired, replacement)
	require.True(t, policy.RequestPostCloseReclaim(),
		"the replacement timer accepts independently")
	require.Equal(t, uint64(3), policy.PostCloseReclaimRequests(),
		"all three deliveries reached the instance; two were accepted and one refused")
	require.NoError(t, restartScope.Close())
	require.True(t, replacement.reclaimIsStopped())
}
