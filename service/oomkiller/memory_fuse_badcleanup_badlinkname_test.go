//go:build badlinkname

package oomkiller

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func TestIOSMemoryFuseWinsBeforeBadCleanupPreservesJSONFieldCaches(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	timer := fixture.timer
	// The macOS test process can already exceed 47 MiB. Keep the entry reads
	// deterministic so the terminal claim is injected only inside the published
	// pressure cleanup, as the companion guard-cancel test also does.
	timer.readUsage = func() uint64 { return 40 << 20 }
	var gcs atomic.Int32
	timer.freeOSMemory = func() { gcs.Add(1) }
	timer.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
	timer.memoryFuseGeneration = 7
	originalAfterPressure := timer.afterPressurePublished
	require.NotNil(t, originalAfterPressure)
	claimResult := make(chan bool, 1)
	jsonMarker := &struct{ name string }{"r227-json-field-cache-marker"}
	contextMarker := &struct{ name string }{"r227-context-json-field-cache-marker"}
	t.Cleanup(func() {
		jsonFieldCache.Delete(jsonMarker)
		contextJSONFieldCache.Delete(contextMarker)
	})
	timer.afterPressurePublished = func() {
		originalAfterPressure()
		claimed := timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold})
		if claimed {
			// Real Apple badlinkname cleanup clears both caches. Put fresh
			// markers AFTER terminal claim returns; resume must not clear them.
			jsonFieldCache.Store(jsonMarker, struct{}{})
			contextJSONFieldCache.Store(contextMarker, struct{}{})
		}
		claimResult <- claimed
	}

	timer.notifyPressure()
	select {
	case claimed := <-claimResult:
		require.True(t, claimed)
	case <-time.After(5 * time.Second):
		t.Fatal("pressure reclaim never reached post-publish fuse injection")
	}
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.service.authority.Stopped()
	}, 5*time.Second, time.Millisecond, "terminal pressure executor did not unwind")
	_, jsonPresent := jsonFieldCache.Load(jsonMarker)
	_, contextPresent := contextJSONFieldCache.Load(contextMarker)
	require.True(t, jsonPresent, "badCleanup cleared json.fieldCache after terminal fuse")
	require.True(t, contextPresent, "badCleanup cleared contextjson.fieldCache after terminal fuse")
	require.Zero(t, fixture.sheds.Load(), "post-fuse Guard cleanup started")
	require.Zero(t, gcs.Load(), "post-fuse GC started")
	require.Zero(t, fixture.resets.Load(), "post-fuse network reset started")
	require.Equal(t, 1, timer.memoryFuseReporter.(*memoryFuseTestReporter).calls)
	require.True(t, fixture.service.authority.Stopped())
	require.Equal(t, resourceguard.LevelCritical, fixture.service.guard.Stats().Level)
	reclaimSnapshot := fixture.service.reclaim.snapshot(timer.clockNow())
	var pressureRecord *reclaimActionRecord
	for index := range reclaimSnapshot.Recent {
		if reclaimSnapshot.Recent[index].Kind == reclaimActionKindPressure {
			pressureRecord = &reclaimSnapshot.Recent[index]
		}
	}
	require.NotNil(t, pressureRecord)
	require.Empty(t, pressureRecord.GCTrigger)
	require.Empty(t, pressureRecord.GCMode)
	require.Contains(t, pressureRecord.Stage, "gc skipped before execution")
	require.True(t, badCleanup(), "real badlinkname cleanup must report actual JSON cache work")
	if !timer.releaseAccess.TryLock() {
		t.Fatal("terminal pressure executor did not release releaseAccess")
	}
	timer.releaseAccess.Unlock()
}
