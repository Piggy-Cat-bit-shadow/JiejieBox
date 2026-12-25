//go:build windows

package powerreport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D17 regression: the Windows thread count used to enumerate every system thread on every
// memory snapshot (~39ms/op in this tree). It is now refreshed at most once per bounded
// interval, and a snapshot that did not refresh it must not attach the older count as a
// current measurement: processStatus is partial and processUnavailable names the cache age.
func TestWindowsThreadCountRefreshIsBoundedAndStaleIsMarkedMissing(t *testing.T) {
	diagWindowsThreadCountCache.access.Lock()
	diagWindowsThreadCountCache.entry = diagWindowsThreadCountCacheEntry{}
	diagWindowsThreadCountCache.access.Unlock()

	first := diagWindowsThreadCount()
	require.True(t, first.fresh, "the first call must perform the real enumeration")
	require.NotNil(t, first.count)
	require.NotZero(t, *first.count)

	freshCalls := 0
	var cached diagWindowsThreadCountResult
	for range 100 {
		result := diagWindowsThreadCount()
		if result.fresh {
			freshCalls++
		}
		cached = result
	}
	require.Zero(t, freshCalls, "rapid snapshots must reuse the bounded-age thread count")
	require.NotNil(t, cached.count)
	require.Equal(t, *first.count, *cached.count)
	require.False(t, cached.fresh)

	process, status, missing := readProcessMemoryV2()
	require.NotNil(t, process)
	require.Nil(t, process.ThreadCount, "an older cached count must not be attached as this snapshot's value")
	require.Equal(t, memoryStatusPartial, status)
	require.Contains(t, missing["threadCount"], "not refreshed in this snapshot")
	require.Contains(t, missing["threadCount"], diagWindowsThreadCountRefreshInterval.String())

	diagWindowsThreadCountCache.access.Lock()
	diagWindowsThreadCountCache.entry.at = time.Now().Add(-diagWindowsThreadCountRefreshInterval - time.Second)
	diagWindowsThreadCountCache.access.Unlock()
	process, status, missing = readProcessMemoryV2()
	require.NotNil(t, process)
	require.NotNil(t, process.ThreadCount, "an expired cache must be refreshed for this snapshot")
	require.NotContains(t, missing, "threadCount")
	require.Contains(t, []string{memoryStatusOK, memoryStatusPartial}, status)
}
