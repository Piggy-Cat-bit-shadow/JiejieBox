package dns

import (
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
