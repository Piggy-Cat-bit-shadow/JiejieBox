package fakeip

// The remaining MH03 gap, restated: what happens when the CACHE FILE is deleted (or cleared) while a
// client is still holding an address it was issued from it.
//
// # The upstream shape (mihomo#3313)
//
// A reload or a cache flush destroys the fake-ip mappings. The clients are not part of the Box: they
// keep using the addresses they were handed for as long as their sockets live. If the new generation
// then re-issues one of those addresses to a different name, the router resolves the client's
// destination to the NEW name - not refused, silently rewritten. That is the wrong-destination
// failure the ledger and the retirement record exist to prevent.
//
// # What this file covers that store_reload_test.go did not
//
// `TestStoreRestartWithoutCloseSkipsIssuedAddresses` covers an abandoned store over the SAME cache
// file: the cursor is on disk, so the restart reads it. Here the file itself is gone. The durable
// cursor is then unavailable by construction, and the only remaining evidence is the in-process
// issuance ledger (`adapter.FakeIPIssuanceLedger`), which is owned by whoever owns the sequence of
// Boxes. Two file-level cases are pinned:
//
//  1. the file is deleted WHILE the store holds it open (the literal "live cache file" case). The OS
//     either refuses the delete (Windows: a sharing violation on the open bbolt handle) or unlinks
//     the entry while the open handle keeps serving (POSIX). Both are bounded outcomes: the live
//     client's mapping survives, the store keeps allocating, and Close still saves normally.
//  2. the file is deleted BETWEEN generations (the clear-during-use case). The next generation starts
//     on a fresh file and must not re-issue the held address; a lookup of the held address must never
//     name a different domain.
//
// What this deliberately does NOT claim: across a PROCESS restart with no cache file there is still
// no evidence at all (the ledger dies with the process). That boundary is documented on
// `Store.recordRetiredRanges`; this file cannot close it and does not pretend to.

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/experimental/cachefile"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// openLiveCacheFile starts a real cache file and hands back the scope that owns it. The caller closes
// the scope to release the bbolt handle, which is what makes "delete the file" meaningful.
func openLiveCacheFileAt(t *testing.T, path string) (*cachefile.CacheFile, *adapter.Scope) {
	t.Helper()
	cacheFile := cachefile.New(
		context.Background(),
		logger.NOP(),
		option.CacheFileOptions{
			Enabled:     true,
			Path:        path,
			StoreFakeIP: true,
		},
	)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, cacheFile.Start(adapter.StartStateInitialize, scope))
	return cacheFile, scope
}

// newLiveCacheStore builds a store over cacheFile on a context that also carries the issuance ledger,
// which is the pair production builds (the ledger outlives the Box, the cache file provides the
// durable half).
func newLiveCacheStore(t *testing.T, ledger *adapter.FakeIPIssuanceLedger, cacheFile *cachefile.CacheFile) *Store {
	t.Helper()
	storeContext := service.ContextWithPtr(context.Background(), ledger)
	storeContext = service.ContextWith[adapter.CacheFile](storeContext, cacheFile)
	return NewStore(
		storeContext,
		logger.NOP(),
		netip.MustParsePrefix(testInet4RangeText),
		netip.MustParsePrefix(testInet6RangeText),
	)
}

// TestADeletedCacheFileWhileTheStoreIsLiveIsABoundedFailure is case 1: the file is deleted while the
// store still owns the handle and a client holds an address from it.
func TestADeletedCacheFileWhileTheStoreIsLiveIsABoundedFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	cacheFile, scope := openLiveCacheFileAt(t, path)
	ledger := adapter.NewFakeIPIssuanceLedger()
	store := newLiveCacheStore(t, ledger, cacheFile)
	require.NoError(t, store.Start())
	t.Cleanup(func() { _ = scope.Close() })

	held, err := store.Create("held.example", false)
	require.NoError(t, err)
	require.True(t, store.Contains(held))

	// The client is still using `held`; now the cache file disappears underneath the process.
	removeErr := os.Remove(path)
	t.Logf("deleting the open cache file reported: %v", removeErr)
	if removeErr == nil {
		// POSIX: the directory entry is gone and the open handle keeps serving the unlinked file.
		// Nothing the live client relies on may disappear just because the name did.
		domain, loaded := store.Lookup(held)
		require.True(t, loaded,
			"deleting the cache file dropped the mapping a live client is still using")
		require.Equal(t, "held.example", domain)
		fresh, createErr := store.Create("fresh.example", false)
		require.NoError(t, createErr,
			"allocation after the file disappeared returned an unbounded error instead of using the "+
				"still-open handle")
		require.NotEqual(t, held, fresh,
			"allocation after the file disappeared re-issued the address a live client holds")
	} else {
		// Windows: a file open by bbolt cannot be deleted (sharing violation). That IS the bounded
		// outcome this platform offers, and it must leave a completely usable store behind.
		require.Error(t, removeErr,
			"a failed delete must be reported, not swallowed")
		require.FileExists(t, path,
			"the delete reported an error but the file is gone: the error and the state disagree")
		domain, loaded := store.Lookup(held)
		require.True(t, loaded,
			"a refused delete broke the live mapping it was refused to protect")
		require.Equal(t, "held.example", domain)
		fresh, createErr := store.Create("fresh.example", false)
		require.NoError(t, createErr,
			"a refused delete left the store unable to allocate")
		require.NotEqual(t, held, fresh)
	}

	// Teardown is part of the contract: the cursor save must still be an ordinary success, not a
	// panic and not a fatal error caused by the file's disappearance.
	require.NoError(t, store.Close(),
		"closing the store after the cache file was deleted/failed-to-delete must stay a bounded success")
}

// TestADeletedCacheFileBetweenGenerationsDoesNotReissueAHeldAddress is case 2: the file is cleared
// between generations while the client keeps the address. This is the mihomo#3313 wrong-destination
// shape, at the file level.
func TestADeletedCacheFileBetweenGenerationsDoesNotReissueAHeldAddress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	ledger := adapter.NewFakeIPIssuanceLedger()

	// Generation 1: issue an address the client will keep holding, then shut the Box down.
	firstCacheFile, firstScope := openLiveCacheFileAt(t, path)
	first := newLiveCacheStore(t, ledger, firstCacheFile)
	require.NoError(t, first.Start())
	held, err := first.Create("held.example", false)
	require.NoError(t, err)
	require.Equal(t, netip.MustParseAddr("198.18.0.2"), held, "the fixture must issue from the pool start")
	require.NoError(t, first.Close())
	require.NoError(t, firstScope.Close())

	// The cache file is cleared while the client still holds `held`. The client's mapping lifetime
	// is not the Box's, so this is exactly the "deleted while in use" event.
	require.NoError(t, os.Remove(path), "the closed cache file must be deletable")
	require.NoFileExists(t, path)

	// Generation 2 starts on a FRESH file at the same path: no durable cursor, no mappings.
	secondCacheFile, secondScope := openLiveCacheFileAt(t, path)
	t.Cleanup(func() { _ = secondScope.Close() })
	second := newLiveCacheStore(t, ledger, secondCacheFile)
	require.NoError(t, second.Start(),
		"a generation starting on a fresh cache file after a deletion must start, not crash")
	t.Cleanup(func() { _ = second.Close() })

	fresh, err := second.Create("new.example", false)
	require.NoError(t, err)
	require.NotEqual(t, held, fresh,
		"the generation after the deletion re-issued %v, which the live client still holds for %q: "+
			"its destination would be silently rewritten to the new domain", held, "held.example")
	require.Greater(t, fresh.Compare(held), 0,
		"the new generation must start issuing PAST the address the live client holds")

	// The held address must never be re-bound to the new name. Either the lookup misses (a bounded
	// literal dial failure) or it still names the OLD domain; "new.example" is the wrong-destination
	// failure and must be impossible.
	domain, loaded := second.Lookup(held)
	if loaded {
		require.Equal(t, "held.example", domain,
			"the address a live client holds was re-bound to %q", domain)
	}

	// The evidence the router refuses on must still exist: the in-process ledger knows the address.
	require.True(t, ledger.Issued(held),
		"the ledger lost the address the previous generation issued, so nothing can attribute the "+
			"client's held address after the cache file was deleted")
	retired := second.RetiredAddresses()
	require.True(t, intervalsContain(retired, held),
		"no retired interval covers %v, so route cannot refuse a dial to the address a live client "+
			"holds; it would be treated as an ordinary literal", held)
}

// intervalsContain reports whether any interval covers address.
func intervalsContain(intervals []adapter.FakeIPIssuanceInterval, address netip.Addr) bool {
	for _, interval := range intervals {
		if address.Compare(interval.From) >= 0 && address.Compare(interval.To) <= 0 {
			return true
		}
	}
	return false
}
