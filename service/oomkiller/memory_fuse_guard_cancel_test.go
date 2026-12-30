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
	if !timer.releaseAccess.TryLock() {
		t.Fatal("normal pressure unwind did not release releaseAccess")
	}
	timer.releaseAccess.Unlock()
}
