package oomkiller

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func TestIOSMemoryFuseWinsAfterGuardDefersPressureCleanup(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	timer := fixture.timer
	// The process-wide footprint of the test runner is not this fixture's
	// controlled pressure reading. Keep the pass below 47 so the test can inject
	// the terminal report from inside the already-authorized action.
	timer.readUsage = func() uint64 { return 40 << 20 }
	var gcs atomic.Int32
	timer.freeOSMemory = func() { gcs.Add(1) }
	timer.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
	timer.memoryFuseGeneration = 7
	originalAfterPressure := timer.afterPressurePublished
	require.NotNil(t, originalAfterPressure)
	claimResult := make(chan bool, 1)
	timer.afterPressurePublished = func() {
		// Publish Critical -> real guard.Advance consumes armed coverage and
		// defers its idle-owner cleanup, then the fuse wins this exact edge.
		originalAfterPressure()
		claimResult <- timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold})
	}

	timer.notifyPressure()
	select {
	case claimed := <-claimResult:
		require.True(t, claimed, "fuse did not claim immediately after guard.Advance deferred cleanup")
	case <-time.After(5 * time.Second):
		t.Fatal("pressure reclaim never reached afterPressurePublished")
	}
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.service.authority.Stopped()
	}, 5*time.Second, time.Millisecond, "terminal pressure executor did not unwind normally")

	require.Zero(t, fixture.sheds.Load(), "post-fuse deferred Guard cleanup started")
	require.Zero(t, gcs.Load(), "post-fuse pressure GC started")
	require.Zero(t, fixture.resets.Load(), "post-fuse network reset started")
	require.Equal(t, 1, timer.memoryFuseReporter.(*memoryFuseTestReporter).calls, "terminal report count")
	snapshot := fixture.service.authority.Snapshot()
	require.False(t, snapshot.GenerationActive, "BudgetAuthority was not terminally stopped")
	require.False(t, snapshot.Valid)
	require.Equal(t, resourceguard.LevelCritical, fixture.service.guard.Stats().Level)
	reclaimSnapshot := fixture.service.reclaim.snapshot(fixture.timer.clockNow())
	var pressureRecord *reclaimActionRecord
	for index := range reclaimSnapshot.Recent {
		if reclaimSnapshot.Recent[index].Kind == reclaimActionKindPressure {
			pressureRecord = &reclaimSnapshot.Recent[index]
		}
	}
	require.NotNil(t, pressureRecord)
	require.Empty(t, pressureRecord.GCTrigger, "skipped pressure GC recorded pressure trigger")
	require.Empty(t, pressureRecord.GCMode, "skipped pressure GC recorded forced mode")
	require.Contains(t, pressureRecord.Stage, "publication (gc skipped before execution)")
	if !timer.releaseAccess.TryLock() {
		t.Fatal("terminal pressure unwind did not release releaseAccess")
	}
	timer.releaseAccess.Unlock()
}

func TestNormalUncoveredPressureGuardCleanupStillRunsOnce(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	timer := fixture.timer
	var gcs atomic.Int32
	timer.freeOSMemory = func() { gcs.Add(1) }

	timer.notifyPressure()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.sheds.Load() == 1
	}, 5*time.Second, time.Millisecond, "normal uncovered pressure Guard cleanup did not run")
	require.Equal(t, int32(1), fixture.sheds.Load())
	require.Zero(t, fixture.resets.Load(), "pressure cache+GC cleanup is not a network reset")
	require.LessOrEqual(t, gcs.Load(), int32(1), "normal pressure GC repeated")
	require.True(t, fixture.service.authority.Snapshot().GenerationActive, "normal pressure lifecycle was stopped")
	require.Equal(t, uint64(1), fixture.service.guard.Stats().Transitions)
	reclaimSnapshot := fixture.service.reclaim.snapshot(fixture.timer.clockNow())
	var pressureRecord *reclaimActionRecord
	for index := range reclaimSnapshot.Recent {
		if reclaimSnapshot.Recent[index].Kind == reclaimActionKindPressure {
			pressureRecord = &reclaimSnapshot.Recent[index]
		}
	}
	require.NotNil(t, pressureRecord)
	if gcs.Load() == 1 {
		require.Equal(t, "pressure", pressureRecord.GCTrigger)
		require.Equal(t, "forced", pressureRecord.GCMode)
		require.Contains(t, pressureRecord.Stage, "cache+gc")
	} else {
		require.Empty(t, pressureRecord.GCTrigger)
		require.Empty(t, pressureRecord.GCMode)
		require.NotContains(t, pressureRecord.Stage, "cache+gc")
	}
	if !timer.releaseAccess.TryLock() {
		t.Fatal("normal pressure unwind did not release releaseAccess")
	}
	timer.releaseAccess.Unlock()
}

func TestIOSMemoryFuseDuringCrisisBeforeGCRecordsActualWorkOnly(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 45)
	timer := fixture.adaptiveTimer
	timer.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
	timer.memoryFuseGeneration = 7
	var snapshotCallbacks atomic.Int32
	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		LightSnapshotCallback: func(string, string) {
			snapshotCallbacks.Add(1)
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	timer.recorder = recorder
	entered := make(chan struct{})
	release := make(chan struct{})
	timer.cleanupHook = func() {
		close(entered)
		<-release
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer.runReclaim(&reclaimRequest{
			kind:        reclaimCrisis,
			sample:      idleSample(45),
			connections: 3,
		})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("crisis reset did not reach cleanupHook before GC")
	}
	if fixture.collections.Load() != 1 {
		t.Fatalf("cheap-phase collections=%d want1 before fuse", fixture.collections.Load())
	}
	require.True(t, timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}))
	collectionsAtFuse := fixture.collections.Load()
	diagnosticsAtFuse := recorder.DiagnosticQueueStats()
	callbacksAtFuse := snapshotCallbacks.Load()
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("crisis executor did not unwind after fuse")
	}
	require.Equal(t, collectionsAtFuse, fixture.collections.Load(), "crisis GC started after terminal fuse")
	require.Equal(t, int32(1), fixture.resets.Load(), "already-started network reset did not finish once")
	require.Equal(t, 1, timer.memoryFuseReporter.(*memoryFuseTestReporter).calls)
	diagnosticsAfter := recorder.DiagnosticQueueStats()
	require.Equal(t, diagnosticsAtFuse.Accepted, diagnosticsAfter.Accepted, "post-fuse automatic diagnostic task enqueued")
	require.Equal(t, diagnosticsAtFuse.Finished, diagnosticsAfter.Finished, "post-fuse diagnostic task executed")
	require.Equal(t, callbacksAtFuse, snapshotCallbacks.Load(), "post-fuse snapshot callback ran")
	if !timer.releaseAccess.TryLock() {
		t.Fatal("crisis executor did not release releaseAccess")
	}
	timer.releaseAccess.Unlock()
	snapshot := fixture.observer.snapshot(time.Unix(1700000000, 0))
	require.NotEmpty(t, snapshot.Recent)
	var crisisRecord *reclaimActionRecord
	for index := range snapshot.Recent {
		if snapshot.Recent[index].Kind == reclaimActionKindCrisis {
			crisisRecord = &snapshot.Recent[index]
		}
	}
	require.NotNil(t, crisisRecord)
	require.Empty(t, crisisRecord.GCTrigger, "skipped crisis GC recorded crisis trigger")
	require.Empty(t, crisisRecord.GCMode, "skipped crisis GC recorded forced mode")
	require.Contains(t, crisisRecord.Stage, "gc skipped before execution")
}

func TestNormalCrisisResetStillSubmitsOneAutomaticSnapshot(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	timer := fixture.adaptiveTimer
	var snapshotCallbacks atomic.Int32
	recorder := NewRecorder(RecorderOptions{
		BasePath: t.TempDir(),
		LightSnapshotCallback: func(string, string) {
			snapshotCallbacks.Add(1)
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	timer.recorder = recorder

	fixture.runCrisis(t)
	require.Eventually(t, func() bool {
		stats := recorder.DiagnosticQueueStats()
		return stats.Accepted == 1 && stats.Finished == 1 && snapshotCallbacks.Load() == 1
	}, 5*time.Second, time.Millisecond, "normal crisis did not run its automatic reset snapshot exactly once")
	stats := recorder.DiagnosticQueueStats()
	require.EqualValues(t, 1, stats.Accepted)
	require.EqualValues(t, 1, stats.Finished)
	require.Equal(t, int32(1), snapshotCallbacks.Load())
}

func TestPressureStageLabelsPrioritizeTerminalSkipAndActualCleanup(t *testing.T) {
	cases := []struct {
		name       string
		collect    bool
		outcome    releaseMemoryOutcome
		wantStage  string
		wantForced bool
	}{
		{"gate denied ordinary", false, releaseMemoryOutcome{}, "cache (gc suppressed: no-yield)", false},
		{"gate denied interrupted before cleanup", false, releaseMemoryOutcome{terminalSkipped: true}, "publication (gc skipped before execution)", false},
		{"gate allowed interrupted before cleanup", true, releaseMemoryOutcome{terminalSkipped: true}, "publication (gc skipped before execution)", false},
		{"terminal after actual cache flush", false, releaseMemoryOutcome{terminalSkipped: true, cacheFlushed: true}, "cache (gc skipped before execution)", false},
		{"terminal after real badlinkname cleanup", false, releaseMemoryOutcome{terminalSkipped: true, jsonCachesCleared: true}, "cache (gc skipped before execution)", false},
		{"actual pressure GC", true, releaseMemoryOutcome{gcRan: true}, "cache+gc", true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			stage, trigger, mode := pressureReclaimOutcomeLabels(testCase.collect, testCase.outcome)
			require.Equal(t, testCase.wantStage, stage)
			if testCase.wantForced {
				require.Equal(t, "pressure", trigger)
				require.Equal(t, "forced", mode)
			} else {
				require.Empty(t, trigger)
				require.Empty(t, mode)
			}
		})
	}
}
