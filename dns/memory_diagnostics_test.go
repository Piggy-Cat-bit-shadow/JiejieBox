package dns

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestRouterMemoryDiagnosticsDistinguishesUnavailableFromZero pins the "unknown is not zero"
// boundary: a configuration with no in-memory cache or history must report the feature
// unavailable, not a measured zero cache.
func TestRouterMemoryDiagnosticsDistinguishesUnavailableFromZero(t *testing.T) {
	router := newHistoryTestRouter(t)

	none := router.MemoryDiagnostics()
	require.False(t, none.CacheAvailable)
	require.False(t, none.HistoryAvailable)
	require.NotEmpty(t, none.HistoryUnavailableReason)
	require.Zero(t, none.History.Entries, "the zero value is only a placeholder while HistoryAvailable is false")

	router.EnableHistory(HistoryOptions{MaxEntries: 8})
	emitTestQuery(router, "remote-a", QuerySourceUpstream)
	require.Eventually(t, func() bool {
		current := router.MemoryDiagnostics()
		return current.HistoryAvailable && current.History.Entries >= 1
	}, time.Second, time.Millisecond, "enabled history must reach the snapshot")
	history := router.MemoryDiagnostics()
	require.True(t, history.HistoryAvailable)
	require.Greater(t, history.History.Bytes, 0)
	require.GreaterOrEqual(t, history.History.Entries, 1)
	require.Zero(t, history.HistoryUnavailableReason)
}

// TestRouterMemoryDiagnosticsReusesTheCacheLedger proves the DNS block is the existing owner
// ledger, not a second accounting path: its cache fields are the same values MemoryCacheStats
// returns for the same router.
func TestRouterMemoryDiagnosticsReusesTheCacheLedger(t *testing.T) {
	router := newCachePermitTestRouter(t, 4)
	before := router.MemoryCacheStats()
	require.True(t, before.Available)

	diagnostics := router.MemoryDiagnostics()
	require.True(t, diagnostics.CacheAvailable)
	require.Equal(t, before, diagnostics.Cache)
	require.False(t, diagnostics.HistoryAvailable, "history is off in this fixture")
}
