package dns

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// Tests for the pressure shrink of the rebuildable DNS memory caches.
//
// The contract these tests pin:
//
//   - a real target actually removes real entries through the OnEvict release path, so the byte
//     ledger falls and the sum of the remaining cached values still equals Used (no drift, no
//     excess releases);
//   - the lowered limit is sticky until RestoreMemoryCacheBudget returns it to the configured
//     maximum, and stores are admitted again once capacity is restored;
//   - dead entries (past their lifetime, and for an exact entry past its optimistic window) go
//     first, live ones only when the target still needs them, and optimistic-window stale entries
//     are never evicted to reach a target;
//   - the destructive Router.ClearCache path is never involved: policy/network generations do not
//     move, persistent stores and FakeIP state are untouched, a parked in-flight commit still
//     delivers its answer and commits under the new limit, and platform/system DNS hooks are not
//     called.

func shrinkTestClient(capacity uint32, bytes int, optimisticTimeout time.Duration) *Client {
	client := &Client{
		cacheCapacity:     max(capacity, defaultCacheEntries),
		cacheBytes:        bytes,
		optimisticTimeout: optimisticTimeout,
	}
	client.initializeMemoryCache()
	client.initializeNXDomainCache()
	return client
}

// shrinkStoreNegativeWithLifetime puts a negative verdict in the memory negative cache through the
// same reserve -> remove -> add protocol storeNXDomain uses, with a caller-chosen lifetime. It is
// the negative-cache counterpart of storeCacheWithLifetime and lets tests place a verdict in the
// past without sleeping.
func shrinkStoreNegativeWithLifetime(t *testing.T, client *Client, key dnsCacheKey, response *mDNS.Msg, lifetime time.Duration) {
	t.Helper()
	require.NotNil(t, client.nxdomainCache)
	client.cacheBudgetAccess.Lock()
	require.True(t, client.cacheBudget.Reserve(estimateDNSResponseBytes(response)))
	nxKey := nxdomainKeyFrom(key)
	entry := &nxdomainCacheEntry{
		response:    response.Copy(),
		negativeTTL: lifetime,
	}
	client.nxdomainCache.Remove(nxKey)
	client.nxdomainCacheIndex.add(nxKey, client.cacheSequence.Add(1))
	if lifetime == 0 {
		client.nxdomainCache.Add(nxKey, entry)
	} else {
		client.nxdomainCache.AddWithLifetime(nxKey, entry, lifetime)
	}
	client.cacheBudgetAccess.Unlock()
}

// shrinkCacheContents sums the charges of the entries actually present without calling Keys():
// Keys() purges every expired entry, which would destroy the very optimistic-window entries these
// tests are about. GetWithLifetimeNoExpire is the non-purging read the production paths use.
func shrinkCacheContents(t *testing.T, client *Client) int64 {
	t.Helper()
	var total int64
	for _, entry := range client.cacheIndex.snapshot() {
		message, _, loaded := client.cache.GetWithLifetimeNoExpire(entry.key)
		require.True(t, loaded, "indexed exact key %v is missing from the cache", entry.key)
		total += int64(estimateDNSResponseBytes(message))
	}
	for _, entry := range client.nxdomainCacheIndex.snapshot() {
		value, _, loaded := client.nxdomainCache.GetWithLifetimeNoExpire(entry.key)
		require.True(t, loaded, "indexed negative key %v is missing from the cache", entry.key)
		total += int64(estimateDNSResponseBytes(value.response))
	}
	return total
}

func shrinkExactLoaded(client *Client, key dnsCacheKey) (bool, time.Time) {
	_, expireAt, loaded := client.cache.GetWithLifetimeNoExpire(key)
	return loaded, expireAt
}

func TestTrimMemoryCacheEvictsRealEntriesAndRefillsAfterRestore(t *testing.T) {
	client := shrinkTestClient(1024, 0, 0)
	require.EqualValues(t, 2<<20, client.cacheBudget.Limit())
	require.EqualValues(t, 2<<20, client.cacheBudget.ConfiguredLimit())

	const exactCount = 24
	const negativeCount = 8
	firstKey := budgetTestKey("shrink-first.example.", mDNS.TypeTXT)
	lastExactKey := dnsCacheKey{}
	for index := 0; index < exactCount; index++ {
		key := budgetTestKey(fmt.Sprintf("shrink-exact-%02d.example.", index), mDNS.TypeTXT)
		if index == 0 {
			key = firstKey
		}
		lastExactKey = key
		client.storeCache(key, budgetTestResponse(t, 1, 120+index), 300)
	}
	for index := 0; index < negativeCount; index++ {
		key := budgetTestKey(fmt.Sprintf("shrink-negative-%02d.example.", index), mDNS.TypeA)
		client.storeNXDomain(key, budgetTestNXDomain(t), 300, 300)
	}
	require.Equal(t, exactCount, client.cache.Len())
	require.Equal(t, negativeCount, client.nxdomainCache.Len())
	usedBefore := client.cacheBudget.Used()
	require.Greater(t, usedBefore, int64(0))
	require.EqualValues(t, usedBefore, shrinkCacheContents(t, client))

	target := usedBefore / 2
	receipt := client.TrimMemoryCache(target)
	require.True(t, receipt.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, receipt.Reason)
	require.Equal(t, target, receipt.TargetBytes)
	require.EqualValues(t, 2<<20, receipt.LimitBefore)
	require.EqualValues(t, 2<<20, receipt.ConfiguredLimitBytes)
	require.Equal(t, target, receipt.LimitAfter)
	require.Equal(t, usedBefore, receipt.UsedBefore)
	require.LessOrEqual(t, receipt.UsedAfter, target)
	require.True(t, receipt.AtTarget)
	require.Greater(t, receipt.EvictedEntries, 0, "a real shrink must actually evict entries")
	require.Greater(t, receipt.EvictedBytes, int64(0))
	require.Equal(t, receipt.EvictedEntries, receipt.EvictedExactEntries+receipt.EvictedNegativeEntries)
	require.Equal(t, receipt.UsedBefore-receipt.UsedAfter, receipt.EvictedBytes,
		"in a quiescent call the believed bytes must be exactly the ledger delta")
	require.Equal(t, exactCount+negativeCount-receipt.EvictedEntries, receipt.EntriesAfter)
	require.Equal(t, client.cache.Len()+client.nxdomainCache.Len(), receipt.EntriesAfter)
	require.Less(t, receipt.EntriesAfter, receipt.EntriesBefore)
	require.Zero(t, receipt.ExcessReleases)
	require.EqualValues(t, receipt.UsedAfter, client.cacheBudget.Used())
	require.EqualValues(t, receipt.UsedAfter, shrinkCacheContents(t, client),
		"the ledger must still equal the entries that remain")
	// The insertion-order pass evicted the oldest entries, not an arbitrary set.
	_, _, loaded := client.cache.GetWithLifetimeNoExpire(firstKey)
	require.False(t, loaded, "the oldest exact entry should be evicted first")
	_, _, loaded = client.cache.GetWithLifetimeNoExpire(lastExactKey)
	require.True(t, loaded, "the newest exact entry must survive a partial trim")
	require.Zero(t, client.cacheBudget.ExcessReleases())

	// Shrink all the way: both caches reach zero, and every remaining charge is released.
	all := client.TrimMemoryCache(0)
	require.True(t, all.Executed)
	require.True(t, all.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, all.Reason)
	require.Zero(t, all.UsedAfter)
	require.Zero(t, all.EntriesAfter)
	require.Greater(t, all.EvictedNegativeEntries, 0, "the shared negative cache must shrink too")
	require.Zero(t, client.cache.Len())
	require.Zero(t, client.nxdomainCache.Len())
	require.Zero(t, client.cacheBudget.Used())
	require.Zero(t, all.ExcessReleases)
	require.EqualValues(t, all.EvictedBytes, all.UsedBefore)

	// A zero limit refuses new stores: this is the sticky capacity shrink, not a one-shot purge.
	refusedBefore := client.cacheBudget.Refused()
	newKey := budgetTestKey("shrink-refill.example.", mDNS.TypeTXT)
	newMessage := budgetTestResponse(t, 1, 20)
	client.storeCache(newKey, newMessage, 300)
	require.Greater(t, client.cacheBudget.Refused(), refusedBefore, "a store above the lowered limit must be refused")
	require.Zero(t, client.cache.Len())
	require.Zero(t, client.cacheBudget.Used())

	// Restore raises the limit back to the configured maximum and allows the previously refused
	// store through. It evicts nothing and never exceeds the configured limit.
	restored := client.RestoreMemoryCacheBudget()
	require.True(t, restored.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.True(t, restored.AtTarget)
	require.Zero(t, restored.LimitBefore)
	require.EqualValues(t, 2<<20, restored.LimitAfter)
	require.EqualValues(t, 2<<20, restored.ConfiguredLimitBytes)
	require.Zero(t, restored.EvictedEntries)
	require.Equal(t, restored.UsedBefore, restored.UsedAfter)
	client.storeCache(newKey, newMessage, 300)
	require.Equal(t, 1, client.cache.Len())
	require.EqualValues(t, estimateDNSResponseBytes(newMessage), client.cacheBudget.Used())
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
	require.Zero(t, client.cacheBudget.ExcessReleases())
}

func TestTrimMemoryCacheProtectsOptimisticWindowAndRemovesDeadFirst(t *testing.T) {
	client := shrinkTestClient(1024, 1<<20, 24*time.Hour)
	require.EqualValues(t, 1<<20, client.cacheBudget.Limit())

	deadMessage := budgetTestResponse(t, 1, 100)
	deadKey := budgetTestKey("optimistic-dead.example.", mDNS.TypeTXT)
	// 25h in the past is past expireAt+24h: loadResponse would remove it on read.
	client.storeCacheWithLifetime(deadKey, deadMessage, -25*time.Hour)

	protectedMessage := budgetTestResponse(t, 1, 80)
	protectedKey := budgetTestKey("optimistic-protected.example.", mDNS.TypeTXT)
	client.storeCacheWithLifetime(protectedKey, protectedMessage, -time.Minute)

	liveMessage := budgetTestResponse(t, 1, 60)
	liveKey := budgetTestKey("optimistic-live.example.", mDNS.TypeTXT)
	client.storeCache(liveKey, liveMessage, 300)

	negativeMessage := budgetTestNXDomain(t)
	negativeKey := budgetTestKey("optimistic-negative.example.", mDNS.TypeA)
	shrinkStoreNegativeWithLifetime(t, client, negativeKey, negativeMessage, -time.Second)

	require.Equal(t, 3, client.cache.Len())
	require.Equal(t, 1, client.nxdomainCache.Len())
	usedBefore := client.cacheBudget.Used()
	deadSize := int64(estimateDNSResponseBytes(deadMessage))
	negativeSize := int64(estimateDNSResponseBytes(negativeMessage))
	require.EqualValues(t, usedBefore, shrinkCacheContents(t, client))
	require.Greater(t, usedBefore, deadSize+negativeSize)

	// A target that exactly needs the dead entries gone. No live entry or optimistic-window entry
	// has to be touched.
	receipt := client.TrimMemoryCache(usedBefore - deadSize - negativeSize)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, receipt.Reason)
	require.Equal(t, 2, receipt.EvictedEntries)
	require.Equal(t, 2, receipt.EvictedExpiredEntries)
	require.Equal(t, 1, receipt.EvictedExactEntries)
	require.Equal(t, 1, receipt.EvictedNegativeEntries)
	require.EqualValues(t, deadSize+negativeSize, receipt.EvictedBytes)
	require.Equal(t, 1, receipt.ProtectedOptimistic,
		"the in-window stale entry is still servable and must be reported as protected")
	require.EqualValues(t, 1<<20, receipt.LimitBefore)
	require.Equal(t, usedBefore-deadSize-negativeSize, receipt.LimitAfter)
	require.EqualValues(t, usedBefore-deadSize-negativeSize, receipt.UsedAfter)
	require.Zero(t, receipt.ExcessReleases)

	loaded, _ := shrinkExactLoaded(client, deadKey)
	require.False(t, loaded, "an exact entry past its optimistic window is dead and may be removed")
	loaded, _ = shrinkExactLoaded(client, protectedKey)
	require.True(t, loaded, "an optimistic-window stale entry must survive a memory pass")
	loaded, _ = shrinkExactLoaded(client, liveKey)
	require.True(t, loaded, "a live entry is untouched when dead entries already meet the target")
	_, _, negativeLoaded := client.nxdomainCache.GetWithLifetimeNoExpire(nxdomainKeyFrom(negativeKey))
	require.False(t, negativeLoaded, "an expired negative verdict is dead weight and goes first")
	response, _, stale := client.loadResponse(protectedKey)
	require.NotNil(t, response, "the protected optimistic entry must still be served")
	require.True(t, stale)
	require.EqualValues(t, receipt.UsedAfter, client.cacheBudget.Used())
	require.EqualValues(t, receipt.UsedAfter, shrinkCacheContents(t, client))

	// Shrink to zero: all live entries go, but the optimistic-window entry is still protected. The
	// target stays unreached and the receipt says so instead of claiming a release it did not make.
	all := client.TrimMemoryCache(0)
	require.True(t, all.Executed)
	require.False(t, all.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonProtectedOptimistic, all.Reason)
	require.Equal(t, 1, all.ProtectedOptimistic)
	require.Equal(t, 1, all.EvictedEntries, "the one live exact entry is evicted to try to reach zero")
	require.Equal(t, 1, all.EvictedExactEntries)
	require.Zero(t, all.EvictedNegativeEntries)
	require.Zero(t, all.EvictedExpiredEntries, "the protected entry is expired-by-time but not dead")
	require.EqualValues(t, estimateDNSResponseBytes(protectedMessage), all.UsedAfter)
	require.EqualValues(t, all.UsedAfter, client.cacheBudget.Used())
	require.Equal(t, 1, client.cache.Len())
	require.Zero(t, client.nxdomainCache.Len())
	require.Zero(t, all.LimitAfter)
	loaded, _ = shrinkExactLoaded(client, protectedKey)
	require.True(t, loaded, "even a zero target must not evict a still-servable optimistic entry")
	require.Zero(t, all.ExcessReleases)
	require.EqualValues(t, all.UsedAfter, shrinkCacheContents(t, client))

	// The limit is zero now: a new store is refused even though a protected entry occupies the
	// ledger; restoring makes it usable again.
	refusedBefore := client.cacheBudget.Refused()
	client.storeCache(liveKey, liveMessage, 300)
	require.Greater(t, client.cacheBudget.Refused(), refusedBefore)
	require.Equal(t, 1, client.cache.Len())
	restored := client.RestoreMemoryCacheBudget()
	require.EqualValues(t, 1<<20, restored.LimitAfter)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	client.storeCache(liveKey, liveMessage, 300)
	require.Equal(t, 2, client.cache.Len())
	require.EqualValues(t, restored.UsedBefore+int64(estimateDNSResponseBytes(liveMessage)), client.cacheBudget.Used())
	require.Zero(t, client.cacheBudget.ExcessReleases())
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
}

// TestTrimExpiredCachesRemovesExactEntriesPastTheOptimisticWindow is the regression for the
// previous rule "if optimisticTimeout > 0, skip the exact cache entirely". An entry that is past
// expireAt+optimisticTimeout is not servable any more: loadResponse removes it on the next read.
// Leaving it in place meant an old-environment entry nobody reads again stayed charged forever.
func TestTrimExpiredCachesRemovesExactEntriesPastTheOptimisticWindow(t *testing.T) {
	client := shrinkTestClient(1024, 1<<20, 24*time.Hour)

	deadMessage := budgetTestResponse(t, 1, 100)
	deadKey := budgetTestKey("optimistic-trim-dead.example.", mDNS.TypeTXT)
	client.storeCacheWithLifetime(deadKey, deadMessage, -25*time.Hour)

	protectedMessage := budgetTestResponse(t, 1, 80)
	protectedKey := budgetTestKey("optimistic-trim-protected.example.", mDNS.TypeTXT)
	client.storeCacheWithLifetime(protectedKey, protectedMessage, -time.Minute)

	liveMessage := budgetTestResponse(t, 1, 60)
	liveKey := budgetTestKey("optimistic-trim-live.example.", mDNS.TypeTXT)
	client.storeCache(liveKey, liveMessage, 300)

	require.Equal(t, 3, client.cache.Len())
	usedBefore := client.cacheBudget.Used()
	require.Equal(t, 1, client.TrimExpiredCaches())
	require.Equal(t, 2, client.cache.Len())
	require.EqualValues(t, usedBefore-int64(estimateDNSResponseBytes(deadMessage)), client.cacheBudget.Used())
	loaded, _ := shrinkExactLoaded(client, deadKey)
	require.False(t, loaded, "the exact entry past its optimistic window must be trimmed")
	loaded, _ = shrinkExactLoaded(client, protectedKey)
	require.True(t, loaded, "the optimistic-window entry is still served and must stay")
	loaded, _ = shrinkExactLoaded(client, liveKey)
	require.True(t, loaded)
	response, _, stale := client.loadResponse(protectedKey)
	require.NotNil(t, response)
	require.True(t, stale)
	require.Zero(t, client.TrimExpiredCaches(), "a second pass has nothing dead left to remove")
	require.Equal(t, 2, client.cache.Len())
	require.Zero(t, client.cacheBudget.ExcessReleases())
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
}

func TestTrimMemoryCacheEmptyAndInvalidTargetAreNotExecutedReleases(t *testing.T) {
	bare := &Client{}
	receipt := bare.TrimMemoryCache(0)
	require.False(t, receipt.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonNoMemoryCache, receipt.Reason)
	require.False(t, receipt.AtTarget)
	require.Zero(t, receipt.EvictedEntries)
	require.False(t, bare.RestoreMemoryCacheBudget().Executed)
	require.False(t, bare.MemoryCacheStats().Available)

	disabled := NewClient(ClientOptions{Context: context.Background(), DisableCache: true})
	disabled.Start()
	disabledReceipt := disabled.TrimMemoryCache(1 << 20)
	require.False(t, disabledReceipt.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonNoMemoryCache, disabledReceipt.Reason)
	require.False(t, disabledReceipt.AtTarget)

	client := shrinkTestClient(1024, 1<<20, 0)
	message := budgetTestResponse(t, 1, 20)
	key := budgetTestKey("invalid-target.example.", mDNS.TypeTXT)
	client.storeCache(key, message, 300)
	usedBefore := client.cacheBudget.Used()
	limitBefore := client.cacheBudget.Limit()
	invalid := client.TrimMemoryCache(-1)
	require.False(t, invalid.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonInvalidTarget, invalid.Reason)
	require.False(t, invalid.AtTarget)
	require.EqualValues(t, usedBefore, client.cacheBudget.Used())
	require.EqualValues(t, limitBefore, client.cacheBudget.Limit())
	require.Equal(t, 1, client.cache.Len())

	// A call that runs but finds the ledger already within its target must not claim a release.
	within := client.TrimMemoryCache(usedBefore)
	require.True(t, within.Executed)
	require.True(t, within.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonWithinTarget, within.Reason)
	require.Zero(t, within.EvictedEntries)
	require.Zero(t, within.EvictedBytes)
	require.Equal(t, usedBefore, within.UsedBefore)
	require.Equal(t, usedBefore, within.UsedAfter)
	require.Equal(t, 1, client.cache.Len())

	// A huge target also must not raise the limit above the configured value.
	high := client.TrimMemoryCache(1 << 30)
	require.True(t, high.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonWithinTarget, high.Reason)
	require.EqualValues(t, usedBefore, high.LimitAfter,
		"the earlier trim lowered the limit to its target; a huge later target must not raise it (restore does that)")
	require.Zero(t, high.EvictedEntries)
	require.Equal(t, 1, client.cache.Len())

	stats := client.MemoryCacheStats()
	require.True(t, stats.Available)
	require.Equal(t, 1, stats.ExactEntries)
	require.EqualValues(t, usedBefore, stats.UsedBytes)
	require.EqualValues(t, usedBefore, stats.LimitBytes)
	require.EqualValues(t, limitBefore, stats.ConfiguredLimitBytes)
	require.False(t, stats.Optimistic)
	require.Zero(t, stats.ExcessReleases)
}

// shrinkRecordingDNSCacheStore is a fake persistent adapter.DNSCacheStore. It records every call
// that would touch the persistent backend so the test can assert a memory trim makes none.
type shrinkRecordingDNSCacheStore struct {
	adapter.DNSCacheStore
	access      sync.Mutex
	saves       int
	clears      int
	loads       int
	storedNames map[string]bool
}

func (s *shrinkRecordingDNSCacheStore) SaveDNSCacheAsync(transportName string, qName string, qType uint16, rawMessage []byte, expireAt time.Time, _ logger.Logger) {
	s.access.Lock()
	s.saves++
	if s.storedNames == nil {
		s.storedNames = make(map[string]bool)
	}
	s.storedNames[qName] = true
	s.access.Unlock()
}

func (s *shrinkRecordingDNSCacheStore) SaveDNSCache(transportName string, qName string, qType uint16, rawMessage []byte, expireAt time.Time) error {
	s.access.Lock()
	s.saves++
	if s.storedNames == nil {
		s.storedNames = make(map[string]bool)
	}
	s.storedNames[qName] = true
	s.access.Unlock()
	return nil
}

func (s *shrinkRecordingDNSCacheStore) LoadDNSCache(transportName string, qName string, qType uint16) ([]byte, time.Time, bool) {
	s.access.Lock()
	s.loads++
	s.access.Unlock()
	return nil, time.Time{}, false
}

func (s *shrinkRecordingDNSCacheStore) ClearDNSCache() error {
	s.access.Lock()
	s.clears++
	s.access.Unlock()
	return nil
}

func (s *shrinkRecordingDNSCacheStore) counts() (saves int, clears int, loads int) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.saves, s.clears, s.loads
}

func TestTrimMemoryCacheLeavesPersistentEXACTStoreAlone(t *testing.T) {
	store := &shrinkRecordingDNSCacheStore{storedNames: make(map[string]bool)}
	client := NewClient(ClientOptions{
		Context:  context.Background(),
		DNSCache: func() adapter.DNSCacheStore { return store },
	})
	client.Start()
	require.Nil(t, client.cache, "a persistent exact store must mean there is no in-memory exact cache")

	persistentKey := budgetTestKey("persistent-shrink.example.", mDNS.TypeA)
	client.storeCache(persistentKey, budgetTestResponse(t, 1, 20), 300)
	require.True(t, store.storedNames[persistentKey.Name], "the persistent store should hold the saved answer")
	require.NotNil(t, client.nxdomainCache, "the name-level negative hot cache still exists")

	negativeKey := budgetTestKey("persistent-negative.example.", mDNS.TypeA)
	negativeMessage := budgetTestNXDomain(t)
	client.storeNXDomain(negativeKey, negativeMessage, 300, 300)
	require.Equal(t, 1, client.nxdomainCache.Len())
	require.Greater(t, client.cacheBudget.Used(), int64(0))
	savesBefore, clearsBefore, loadsBefore := store.counts()

	receipt := client.TrimMemoryCache(0)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, receipt.Reason)
	require.Equal(t, 1, receipt.EvictedNegativeEntries)
	require.Zero(t, receipt.EvictedExactEntries)
	require.EqualValues(t, estimateDNSResponseBytes(negativeMessage), receipt.EvictedBytes)
	require.Zero(t, receipt.UsedAfter)
	require.Zero(t, receipt.LimitAfter)
	require.Zero(t, client.nxdomainCache.Len())
	require.Nil(t, client.cache, "the persistent-only exact deployment still has no memory exact cache")

	savesAfter, clearsAfter, loadsAfter := store.counts()
	require.Equal(t, savesBefore, savesAfter, "a memory trim must not write the persistent store")
	require.Equal(t, clearsBefore, clearsAfter, "a memory trim must never clear the persistent store")
	require.Equal(t, loadsBefore, loadsAfter, "a memory trim must not read the persistent store")
	require.True(t, store.storedNames[persistentKey.Name], "the persisted answer must survive the trim")
	require.Zero(t, client.cacheBudget.ExcessReleases())

	restored := client.RestoreMemoryCacheBudget()
	require.True(t, restored.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.EqualValues(t, restored.ConfiguredLimitBytes, restored.LimitAfter)
}

// shrinkFlushCountingNetworkManager is an adapter.NetworkManager stub that only exists to count
// FlushSystemDNSCache calls (the hook Router.ClearCache uses and the trim must never use).
type shrinkFlushCountingNetworkManager struct {
	adapter.NetworkManager
	flushSystemCalls atomic.Int32
}

func (m *shrinkFlushCountingNetworkManager) NetworkEnvironment() uint64 { return 0 }
func (m *shrinkFlushCountingNetworkManager) FlushSystemDNSCache() {
	m.flushSystemCalls.Add(1)
}

// shrinkCountingPlatform is an adapter.PlatformInterface stub counting ClearDNSCache calls.
type shrinkCountingPlatform struct {
	adapter.PlatformInterface
	clearCalls atomic.Int32
}

func (p *shrinkCountingPlatform) ClearDNSCache() { p.clearCalls.Add(1) }

// TestRouterTrimMemoryCacheIsMemoryOnly uses a Router built by the production constructor: its
// client is the real Client and the cache is filled through the real LookupFamilies exchange path.
// It proves the entry point is reachable at the Router level, shrinks real answers, leaves both
// generations alone, purges only expired reverse mappings, and never calls the platform/system
// DNS hooks that ClearCache would (the final ClearCache is a positive control showing those
// counters do catch the destructive path).
func TestRouterTrimMemoryCacheIsMemoryOnly(t *testing.T) {
	manager := &shrinkFlushCountingNetworkManager{}
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), manager)
	router, err := NewRouter(ctx, log.NewNOPFactory(), option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{ReverseMapping: true},
	})
	require.NoError(t, err)
	require.NoError(t, router.Start(adapter.StartStateStart, &adapter.Scope{}))
	platform := &shrinkCountingPlatform{}
	router.platformInterface = platform

	transport := newCountingSourceTransport(netip.MustParseAddr("192.0.2.1"))
	for index := 0; index < 16; index++ {
		var results []adapter.DNSFamilyResult
		err = router.LookupFamilies(context.Background(), fmt.Sprintf("router-shrink-%02d.example.", index), adapter.DNSQueryOptions{
			Transport:      transport,
			LookupStrategy: C.DomainStrategyIPv4Only,
		}, func(result adapter.DNSFamilyResult) { results = append(results, result) })
		require.NoError(t, err)
		require.Len(t, results, 1)
	}
	client := router.concreteClient
	require.NotNil(t, client)
	require.NotNil(t, client.cache)
	require.GreaterOrEqual(t, client.cache.Len(), 16)
	usedBefore := client.cacheBudget.Used()
	require.Greater(t, usedBefore, int64(0))
	require.EqualValues(t, usedBefore, client.cacheBudget.Used())
	statsBefore := router.MemoryCacheStats()
	require.True(t, statsBefore.Available)
	require.Equal(t, client.cache.Len(), statsBefore.ExactEntries)
	require.EqualValues(t, usedBefore, statsBefore.UsedBytes)
	require.EqualValues(t, client.cacheBudget.Limit(), statsBefore.LimitBytes)
	require.NotZero(t, statsBefore.ConfiguredLimitBytes)

	validAddress := netip.MustParseAddr("203.0.113.1")
	expiredAddress := netip.MustParseAddr("203.0.113.2")
	router.dnsReverseMapping.AddWithLifetime(validAddress, "reverse-valid.example", time.Hour)
	router.dnsReverseMapping.AddWithLifetime(expiredAddress, "reverse-expired.example", -time.Second)

	policyBefore := router.policyGeneration.Load()
	networkBefore := router.networkGeneration.Load()
	environmentBefore := router.dnsEnvironmentGeneration.Load()
	limitBefore := client.cacheBudget.Limit()
	target := usedBefore / 2
	receipt := router.TrimMemoryCache(target)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, receipt.Reason)
	require.LessOrEqual(t, receipt.UsedAfter, target)
	require.Greater(t, receipt.EvictedEntries, 0)
	require.Equal(t, receipt.UsedBefore-receipt.UsedAfter, receipt.EvictedBytes)
	require.Equal(t, limitBefore, receipt.LimitBefore)
	require.Equal(t, target, receipt.LimitAfter)
	require.Equal(t, 1, receipt.ReverseMappingExpired, "only the already-expired reverse mapping is dropped")
	require.Zero(t, receipt.ExcessReleases)
	require.Equal(t, receipt.PolicyGeneration, policyBefore)
	require.Equal(t, receipt.NetworkGeneration, networkBefore)
	require.Equal(t, policyBefore, router.policyGeneration.Load(), "trim must not advance the policy generation")
	require.Equal(t, networkBefore, router.networkGeneration.Load(), "trim must not advance the network generation")
	require.Equal(t, environmentBefore, router.dnsEnvironmentGeneration.Load())
	require.Zero(t, platform.clearCalls.Load(), "trim must not call platform ClearDNSCache")
	require.Zero(t, manager.flushSystemCalls.Load(), "trim must not flush the system DNS cache")
	domain, loaded := router.dnsReverseMapping.Get(validAddress)
	require.True(t, loaded, "a valid reverse mapping must survive the trim")
	require.Equal(t, "reverse-valid.example", domain)
	_, loaded = router.dnsReverseMapping.Get(expiredAddress)
	require.False(t, loaded)
	require.EqualValues(t, receipt.UsedAfter, client.cacheBudget.Used())
	require.Equal(t, receipt.EntriesAfter, client.cache.Len()+client.nxdomainCache.Len())
	require.Zero(t, client.cacheBudget.ExcessReleases())

	restored := router.RestoreMemoryCacheBudget()
	require.True(t, restored.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.Equal(t, limitBefore, restored.LimitAfter)

	// Positive control: the destructive path really does trip the counters this test asserts are
	// zero after TrimMemoryCache. That is what makes "clearCache was not used" observable.
	router.ClearCache()
	require.Equal(t, int32(1), platform.clearCalls.Load(), "the platform counter must watch ClearCache")
	require.Equal(t, int32(1), manager.flushSystemCalls.Load(), "the system flush counter must watch ClearCache")
	require.Equal(t, policyBefore+1, router.policyGeneration.Load())
	require.Zero(t, client.cacheBudget.Used())
}

// TestTrimMemoryCacheDoesNotCancelOrDropAnInFlightAnswer parks a real exchange at the pre-commit
// seam (after every guard, before the cache write), runs a real trim against the same client, then
// releases it. The caller must still receive its answer and the commit must still be able to store
// the answer when the lowered limit has room: trimming does not cancel, wait for or invalidate an
// exchange in flight.
func TestTrimMemoryCacheDoesNotCancelOrDropAnInFlightAnswer(t *testing.T) {
	client := NewClient(ClientOptions{
		Context:       context.Background(),
		CacheCapacity: 1024,
	})
	client.Start()
	require.NotNil(t, client.cache)

	giantMessage := budgetTestResponse(t, 8, 200)
	giantKey := budgetTestKey("inflight-old.example.", mDNS.TypeTXT)
	client.storeCache(giantKey, giantMessage, 300)
	giantSize := client.cacheBudget.Used()
	require.Greater(t, giantSize, int64(2000))
	require.Equal(t, 1, client.cache.Len())

	frozen := make(chan struct{})
	release := make(chan struct{})
	var hookOnce sync.Once
	client.storePreCommitHook = func() {
		hookOnce.Do(func() {
			close(frozen)
			<-release
		})
	}

	transport := newCountingSourceTransport(netip.MustParseAddr("192.0.2.7"))
	message := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 77, RecursionDesired: true},
		Question: []mDNS.Question{{Name: "inflight-new.example.", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}},
	}
	type exchangeResult struct {
		response *mDNS.Msg
		err      error
	}
	finished := make(chan exchangeResult, 1)
	go func() {
		response, err := client.Exchange(context.Background(), transport, message, adapter.DNSQueryOptions{}, nil)
		finished <- exchangeResult{response: response, err: err}
	}()

	select {
	case <-frozen:
	case result := <-finished:
		t.Fatalf("the exchange finished before reaching the pre-commit seam: %v", result.err)
	case <-time.After(10 * time.Second):
		t.Fatal("the exchange never reached the pre-commit seam")
	}

	// The parked commit holds no cache lock yet (the seam is before the store), so the trim runs to
	// completion while the answer is in flight. Target: the giant entry is evicted and there is
	// still room for the smaller new response after the release.
	target := giantSize / 2
	receipt := client.TrimMemoryCache(target)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, adapter.MemoryCacheTrimReasonTargetReached, receipt.Reason)
	require.Equal(t, 1, receipt.EvictedExactEntries)
	require.EqualValues(t, giantSize, receipt.EvictedBytes)
	require.Zero(t, receipt.UsedAfter)
	require.Equal(t, target, receipt.LimitAfter)
	require.Zero(t, client.cache.Len())
	require.Zero(t, client.cacheBudget.Used())
	require.Zero(t, transport.exchangeCount()-1, "the first exchange is still the one in flight")

	close(release)
	var result exchangeResult
	select {
	case result = <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("the parked exchange never finished after the trim released it")
	}
	require.NoError(t, result.err)
	require.NotNil(t, result.response)
	require.Equal(t, mDNS.RcodeSuccess, result.response.Rcode)
	require.NotEmpty(t, result.response.Answer, "the caller must still receive the in-flight answer")
	address, isA := result.response.Answer[0].(*mDNS.A)
	require.True(t, isA)
	require.Equal(t, "192.0.2.7", address.A.String())

	// The commit ran after the trim and was admitted under the lowered limit: the answer was
	// stored, the ledger matches the stored entry, and nothing was double-released.
	require.Equal(t, 1, client.cache.Len(), "a commit in flight across a trim must still be stored if the lowered limit has room")
	require.LessOrEqual(t, client.cacheBudget.Used(), int64(target))
	require.Greater(t, client.cacheBudget.Used(), int64(0))
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
	require.Zero(t, client.cacheBudget.ExcessReleases())

	restored := client.RestoreMemoryCacheBudget()
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.EqualValues(t, restored.ConfiguredLimitBytes, restored.LimitAfter)
}

// TestTrimMemoryCacheDoesNotLetAnOldGenerationAnswerBackIn is the old-generation half of the
// race: the exchange captures generation 1, the network moves to generation 2 while the answer is
// parked before its commit, and a real memory trim runs in the same window. The trim must not
// change the generation guard's verdict (the answer is delivered to its caller but not recorded),
// and a fresh answer under the current generation must still be stored once capacity is restored.
func TestTrimMemoryCacheDoesNotLetAnOldGenerationAnswerBackIn(t *testing.T) {
	var generation atomic.Uint64
	generation.Store(1)
	client := NewClient(ClientOptions{
		Context:           context.Background(),
		CacheCapacity:     1024,
		NetworkGeneration: func() uint64 { return generation.Load() },
	})
	client.Start()
	require.NotNil(t, client.cache)

	oldMessage := budgetTestResponse(t, 1, 30)
	oldKey := budgetTestKey("old-generation-prefill.example.", mDNS.TypeTXT)
	client.storeCache(oldKey, oldMessage, 300)
	require.Greater(t, client.cacheBudget.Used(), int64(0))

	frozen := make(chan struct{})
	release := make(chan struct{})
	var hookOnce sync.Once
	client.storePreCommitHook = func() {
		hookOnce.Do(func() {
			close(frozen)
			<-release
		})
	}
	transport := newCountingSourceTransport(netip.MustParseAddr("192.0.2.9"))
	message := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 91, RecursionDesired: true},
		Question: []mDNS.Question{{Name: "old-generation-answer.example.", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}},
	}
	type exchangeResult struct {
		response *mDNS.Msg
		err      error
	}
	finished := make(chan exchangeResult, 1)
	go func() {
		response, err := client.Exchange(context.Background(), transport, message, adapter.DNSQueryOptions{}, nil)
		finished <- exchangeResult{response: response, err: err}
	}()
	select {
	case <-frozen:
	case result := <-finished:
		t.Fatalf("the exchange finished before reaching the pre-commit seam: %v", result.err)
	case <-time.After(10 * time.Second):
		t.Fatal("the exchange never reached the pre-commit seam")
	}

	generation.Store(2)
	receipt := client.TrimMemoryCache(0)
	require.True(t, receipt.Executed)
	require.True(t, receipt.AtTarget)
	require.Equal(t, 1, receipt.EvictedExactEntries)
	require.Zero(t, receipt.UsedAfter)
	require.EqualValues(t, 2, receipt.NetworkGeneration,
		"the receipt carries the generation observed when it was produced; trim never advances it")
	require.EqualValues(t, 2, generation.Load())

	close(release)
	var result exchangeResult
	select {
	case result = <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("the parked old-generation exchange never finished")
	}
	require.NoError(t, result.err)
	require.NotNil(t, result.response)
	require.NotEmpty(t, result.response.Answer, "the old-generation caller must still receive its answer")
	require.Zero(t, client.cache.Len(), "an answer captured under the retired generation must not be recorded")
	require.Zero(t, client.cacheBudget.Used())
	require.Zero(t, client.cacheBudget.ExcessReleases())

	// Positive control: capacity restored under the current generation, the same question is a
	// miss and its fresh answer is stored normally.
	restored := client.RestoreMemoryCacheBudget()
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	fresh, err := client.Exchange(context.Background(), transport, message, adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err)
	require.NotNil(t, fresh)
	require.Equal(t, mDNS.RcodeSuccess, fresh.Rcode)
	require.Equal(t, 1, client.cache.Len())
	require.Greater(t, client.cacheBudget.Used(), int64(0))
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
	require.Zero(t, client.cacheBudget.ExcessReleases())
}

// TestTrimMemoryCacheConcurrentStoresAndTrims repeatedly races real stores against real trims and
// restores. The final invariant - ledger equal to the sum of present entries, within the limit,
// no excess releases - is what a lost reservation, a double release or a stale index would break.
func TestTrimMemoryCacheConcurrentStoresAndTrims(t *testing.T) {
	client := shrinkTestClient(1024, 1<<20, 0)
	const workers = 4
	const steps = 120
	var waitGroup sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		waitGroup.Add(1)
		go func(worker int) {
			defer waitGroup.Done()
			for step := 0; step < steps; step++ {
				key := budgetTestKey(fmt.Sprintf("concurrent-%d-%d.example.", worker, step%37), mDNS.TypeTXT)
				client.storeCache(key, budgetTestResponse(t, 1+step%3, 20+step%40), 300)
			}
		}(worker)
	}
	for trimmer := 0; trimmer < 2; trimmer++ {
		waitGroup.Add(1)
		go func(trimmer int) {
			defer waitGroup.Done()
			for step := 0; step < steps; step++ {
				if step%7 == 0 {
					client.RestoreMemoryCacheBudget()
					continue
				}
				client.TrimMemoryCache(int64(step*257 + trimmer*11))
			}
		}(trimmer)
	}
	waitGroup.Wait()

	require.Zero(t, client.cacheBudget.ExcessReleases(), "concurrent stores and trims must not double-release or lose a charge")
	require.LessOrEqual(t, client.cacheBudget.Used(), client.cacheBudget.Limit())
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client),
		"ledger and the sum of surviving entries must agree after the race")
	require.Equal(t, client.cache.Len(), len(client.cacheIndex.snapshot()),
		"the insertion index must contain exactly the live exact keys")
	require.Equal(t, client.nxdomainCache.Len(), len(client.nxdomainCacheIndex.snapshot()))

	restored := client.RestoreMemoryCacheBudget()
	require.True(t, restored.Executed)
	require.EqualValues(t, 1<<20, restored.LimitAfter)
	finalMessage := budgetTestResponse(t, 1, 20)
	finalKey := budgetTestKey("concurrent-final.example.", mDNS.TypeTXT)
	client.storeCache(finalKey, finalMessage, 300)
	loaded, _ := shrinkExactLoaded(client, finalKey)
	require.True(t, loaded, "the cache must work normally after concurrent trims and a restore")
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
	require.Zero(t, client.cacheBudget.ExcessReleases())
}

// TestTrimMemoryCacheOptimisticConcurrentRefreshRacesStores checks the optimistic-mode variant:
// the index/trim path uses GetWithLifetimeNoExpire (never Keys()), so a concurrent refresh that
// re-stores the same key while a trim walks the index must not lose a charge or leave a stale
// index entry.
func TestTrimMemoryCacheOptimisticConcurrentRefreshRacesStores(t *testing.T) {
	client := shrinkTestClient(1024, 1<<20, 24*time.Hour)
	var waitGroup sync.WaitGroup
	var trimmers sync.WaitGroup
	stop := make(chan struct{})
	trimmers.Add(1)
	go func() {
		defer trimmers.Done()
		for step := 0; step < 200; step++ {
			select {
			case <-stop:
				return
			default:
			}
			client.TrimMemoryCache(int64((step % 5) * 4096))
			if step%11 == 0 {
				client.RestoreMemoryCacheBudget()
			}
			client.trimDeadExactOptimistic()
		}
	}()
	for worker := 0; worker < 3; worker++ {
		waitGroup.Add(1)
		go func(worker int) {
			defer waitGroup.Done()
			for step := 0; step < 150; step++ {
				key := budgetTestKey(fmt.Sprintf("optimistic-race-%d-%d.example.", worker, step%23), mDNS.TypeTXT)
				client.storeCacheWithLifetime(key, budgetTestResponse(t, 1, 40), -time.Minute)
				client.storeCacheWithLifetime(key, budgetTestResponse(t, 2, 50), 300)
			}
		}(worker)
	}
	waitGroup.Wait()
	close(stop)
	trimmers.Wait()
	require.Zero(t, client.cacheBudget.ExcessReleases())
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
	require.Equal(t, client.cache.Len(), len(client.cacheIndex.snapshot()))
	// In optimistic mode Used may exceed a lowered Limit: the entries left are still-servable
	// optimistic ones that must not be evicted. Restoring the configured limit brings the ledger
	// back under it; from then on stores are admitted normally again.
	restored := client.RestoreMemoryCacheBudget()
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restored.Reason)
	require.LessOrEqual(t, client.cacheBudget.Used(), client.cacheBudget.Limit())
	client.storeCacheWithLifetime(budgetTestKey("optimistic-race-final.example.", mDNS.TypeTXT), budgetTestResponse(t, 1, 20), 300)
	require.Zero(t, client.cacheBudget.ExcessReleases())
	require.EqualValues(t, client.cacheBudget.Used(), shrinkCacheContents(t, client))
}
