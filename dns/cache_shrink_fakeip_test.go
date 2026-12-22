package dns_test

import (
	"context"
	"net/netip"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/fakeip"
	"github.com/sagernet/sing-box/experimental/cachefile"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// TestTrimMemoryCacheLeavesFakeIPStoreAlone is an external-package sanity check that the new
// Router-level memory trim has no relationship with the FakeIP store: a real store is started over
// a temp cache file, an address is issued, the real Router is asked to trim its (empty) memory
// caches to zero, and the FakeIP mapping still resolves and is still persisted. FakeIP state lives
// in a separate store with its own persistent metadata; a DNS answer-cache shrink must not
// allocate, retire or rebind any of it.
func TestTrimMemoryCacheLeavesFakeIPStoreAlone(t *testing.T) {
	ctx := context.Background()
	cacheFile := cachefile.New(ctx, logger.NOP(), option.CacheFileOptions{
		Enabled:     true,
		Path:        filepath.Join(t.TempDir(), "cache.db"),
		StoreFakeIP: true,
	})
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	require.NoError(t, cacheFile.Start(adapter.StartStateInitialize, scope))
	t.Cleanup(func() {
		require.NoError(t, scope.Close())
	})
	storeCtx := service.ContextWith[adapter.CacheFile](ctx, cacheFile)
	store := fakeip.NewStore(
		storeCtx,
		logger.NOP(),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("fdfe:dcba:9876::/64"),
	)
	require.NoError(t, store.Start())
	t.Cleanup(func() {
		require.NoError(t, store.Close())
	})
	address, err := store.Create("fake-shrink.example.", false)
	require.NoError(t, err)
	domain, loaded := store.Lookup(address)
	require.True(t, loaded)
	require.Equal(t, "fake-shrink.example.", domain)

	router, err := dns.NewRouter(ctx, log.NewNOPFactory(), option.DNSOptions{})
	require.NoError(t, err)
	router.AttachCacheStores()
	before := router.MemoryCacheStats()
	require.True(t, before.Available)
	require.Equal(t, 0, before.ExactEntries+before.NegativeEntries)
	require.Greater(t, before.LimitBytes, int64(0))

	receipt := router.TrimMemoryCache(0)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, int64(0), receipt.LimitAfter)
	require.Zero(t, receipt.UsedAfter)
	require.Zero(t, receipt.EvictedEntries)
	require.Zero(t, receipt.EvictedBytes)

	domain, loaded = store.Lookup(address)
	require.True(t, loaded, "a memory-cache trim must not rebind or retire FakeIP state")
	require.Equal(t, "fake-shrink.example.", domain)
	// The next FakeIP address must still be the next one in the original range, proving no FakeIP
	// cursor/state was advanced by the trim either.
	next, err := store.Create("fake-shrink-next.example.", false)
	require.NoError(t, err)
	require.Equal(t, address.Next(), next)
	domain, loaded = store.Lookup(address)
	require.True(t, loaded)
	require.Equal(t, "fake-shrink.example.", domain)
}
