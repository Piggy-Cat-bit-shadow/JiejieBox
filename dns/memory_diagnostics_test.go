package dns

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// TestRouterMemoryDiagnosticsDistinguishesUnavailableFromZero pins the "unknown is not zero"
// boundary: a configuration with no in-memory cache or history must report the feature
// unavailable, not a measured zero cache.
func TestRouterMemoryDiagnosticsDistinguishesUnavailableFromZero(t *testing.T) {
	router := newHistoryTestRouter(t)

	none := router.MemoryDiagnostics()
	require.False(t, none.CacheAvailable)
	require.False(t, none.CacheBytesAreEstimated)
	require.False(t, none.HistoryAvailable)
	require.False(t, none.HistoryBytesAreEstimated)
	require.False(t, none.ReverseMapping.Available,
		"ReverseMapping is not configured by this fixture; that is unavailable, not zero entries")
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
	require.True(t, history.HistoryBytesAreEstimated, "history bytes are owner accounting, not a heap measurement")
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
	require.True(t, diagnostics.CacheBytesAreEstimated)
	require.Equal(t, before, diagnostics.Cache)
	require.False(t, diagnostics.HistoryAvailable, "history is off in this fixture")
	require.True(t, diagnostics.ReverseMapping.Available)
	require.Equal(t, reverseMappingCapacity, diagnostics.ReverseMapping.Capacity)
	require.Equal(t, router.dnsReverseMapping.Len(), diagnostics.ReverseMapping.Entries)
}

// TestRouterMemoryDiagnosticsReportsReverseMappingAsASeparateHolder pins the "DNS holders" gap:
// the reverse address-to-name cache is a real, bounded holder outside the exact/negative byte
// ledger. Its exact entry count must be readable without purging it or changing the cache ledger.
func TestRouterMemoryDiagnosticsReportsReverseMappingAsASeparateHolder(t *testing.T) {
	router := newCachePermitTestRouter(t, 4)
	before := router.MemoryDiagnostics()
	require.True(t, before.ReverseMapping.Available)
	require.Equal(t, reverseMappingCapacity, before.ReverseMapping.Capacity)
	require.Equal(t, router.dnsReverseMapping.Len(), before.ReverseMapping.Entries)
	require.Greater(t, before.Cache.UsedBytes, int64(0))

	address := netip.MustParseAddr("203.0.113.77")
	router.dnsReverseMapping.AddWithLifetime(address, "reverse-holder.example", time.Minute)
	after := router.MemoryDiagnostics()
	require.Equal(t, before.ReverseMapping.Entries+1, after.ReverseMapping.Entries,
		"the report reads the existing holder's count, including the new mapping")
	require.Equal(t, before.Cache.UsedBytes, after.Cache.UsedBytes,
		"the reverse mapping is not part of the byte-budgeted cache ledger")
	require.Equal(t, before.Cache.ExactEntries, after.Cache.ExactEntries)
	require.Equal(t, before.Cache.NegativeEntries, after.Cache.NegativeEntries)
}

// TestRouterMemoryDiagnosticsConcurrentWithCacheInitialization pins the D17/D09 read-path race:
// the Power Report auxiliary sampler starts before Box.Start, so it can call MemoryDiagnostics
// while preStart's AttachCacheStores (or Client.Start) is publishing the lazy caches for the first
// time. The reader is held at that exact boundary and keeps reading while initialization resumes;
// -race must not see a concurrent field read/write, and the diagnostic must still report the real
// cache after initialization. Reading the report must never trigger cache creation itself.
func TestRouterMemoryDiagnosticsConcurrentWithCacheInitialization(t *testing.T) {
	router := newHistoryTestRouter(t)
	client := router.concreteClient
	require.NotNil(t, client)
	require.Nil(t, client.cache, "NewRouter leaves the memory cache unpublished until AttachCacheStores/Start")
	require.False(t, router.MemoryDiagnostics().CacheAvailable,
		"a report read before initialization is unavailable, not a measured zero")
	require.Nil(t, client.cache, "reading the report must not initialize the cache")

	initEntered := make(chan struct{})
	allowInit := make(chan struct{})
	client.initDNSCacheFunc = func() adapter.DNSCacheStore {
		close(initEntered)
		<-allowInit
		return nil
	}
	initDone := make(chan struct{})
	go func() {
		defer close(initDone)
		router.AttachCacheStores()
	}()
	select {
	case <-initEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("cache initialization did not reach the DNS store factory")
	}

	stop := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = router.MemoryDiagnostics()
				}
			}
		}()
	}
	close(allowInit)
	select {
	case <-initDone:
	case <-time.After(5 * time.Second):
		t.Fatal("cache initialization did not return")
	}
	close(stop)
	readers.Wait()

	diagnostics := router.MemoryDiagnostics()
	require.True(t, diagnostics.CacheAvailable, "the published cache must be visible after initialization")
	require.Zero(t, diagnostics.Cache.UsedBytes)
	require.NotNil(t, client.cache)
	require.NotNil(t, client.cacheBudget)
	require.NotNil(t, client.nxdomainCache)
}
