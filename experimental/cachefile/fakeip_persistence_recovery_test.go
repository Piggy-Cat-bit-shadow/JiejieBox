package cachefile

// R78 / 936a7bcd2, the two failure-mode halves that the restart test does not cover:
//
//	1. a write that FAILS must not drop the staged mapping, and a later flush must persist it;
//	2. two writes to the SAME address must leave the LATER domain on disk, readable by a fresh
//	   CacheFile instance (i.e. what the next process sees), not just by the pending maps.
//
// Both are checked against a real bbolt file rather than an in-memory double, and both read back
// through a SECOND CacheFile opened on the same path, because the question is what a restarted
// process finds - `FakeIPLoad` on the writer's own object could be answered from its pending batch.
//
// The writer's handle is always released before the read-back instance is opened: bbolt takes an
// exclusive lock on the file, so a second handle on the same path is itself a test bug.

import (
	"context"
	"net/netip"
	"path/filepath"
	"testing"

	"github.com/sagernet/bbolt"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// openPersistentCache starts a cache file at path. Its flush loop is never armed: `flush_interval`
// is unset, so nothing is written behind the test's back and each flush below is an explicit one.
func openPersistentCache(t *testing.T, path string) *CacheFile {
	t.Helper()
	cache := New(
		context.Background(),
		logger.NOP(),
		option.CacheFileOptions{Enabled: true, Path: path, StoreFakeIP: true},
	)
	require.NoError(t, cache.start())
	return cache
}

// releasePersistentCache closes whatever bbolt handle the cache currently holds and clears it, so
// the helper is safe to call twice and safe to call between handle swaps.
func releasePersistentCache(t *testing.T, cache *CacheFile) {
	t.Helper()
	cache.dbAccess.Lock()
	db := cache.DB
	cache.DB = nil
	cache.dbAccess.Unlock()
	if db != nil {
		require.NoError(t, db.Close())
	}
}

// installPersistentCacheHandle swaps the cache onto a different handle, the way the recovery below
// makes the same file writable again.
func installPersistentCacheHandle(cache *CacheFile, db *bbolt.DB) {
	cache.dbAccess.Lock()
	cache.DB = db
	cache.dbAccess.Unlock()
}

// TestAFailedWriteKeepsTheBatchForTheNextFlush injects a REAL write failure: the database is
// reopened read-only, which is the "the cache is momentarily not writable" case, and bbolt refuses
// the transaction itself. The mapping must still be staged afterwards, and one successful flush
// must put it on disk where a fresh instance finds it.
func TestAFailedWriteKeepsTheBatchForTheNextFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	cache := openPersistentCache(t, path)
	defer releasePersistentCache(t, cache)

	address := netip.MustParseAddr("198.18.0.11")
	cache.queueFakeIP(address, "recovered.example")

	// Real failure injection: close the writable handle and reopen the same file read-only. The
	// flush now reaches bbolt and is refused by it, which is what an unwritable file looks like.
	releasePersistentCache(t, cache)
	readOnly, err := bbolt.Open(path, 0o666, &bbolt.Options{ReadOnly: true, Timeout: databaseOptions.Timeout})
	require.NoError(t, err)
	installPersistentCacheHandle(cache, readOnly)

	require.Error(t, cache.flush(), "a batch that did not reach the disk must be reported as such")
	require.Equal(t, 1, cache.pending.count,
		"the failed batch was dropped instead of retained; the allocation had already been handed out, "+
			"so dropping its mapping is not recoverable")
	_, stagedWhileFailing := cache.pending.fakeIPDomain[address]
	require.True(t, stagedWhileFailing, "the failed batch lost the address->domain entry")

	// Recover: the file becomes writable again.
	releasePersistentCache(t, cache)
	writable, err := bbolt.Open(path, 0o666, &databaseOptions)
	require.NoError(t, err)
	installPersistentCacheHandle(cache, writable)

	require.NoError(t, cache.flush(), "the retained batch must be written by the next flush")
	require.Zero(t, cache.pending.count, "a successful flush must drain the retained batch")

	// What the NEXT process sees: a second CacheFile on the same file.
	releasePersistentCache(t, cache)
	reopened := openPersistentCache(t, path)
	defer releasePersistentCache(t, reopened)

	domain, loaded := reopened.FakeIPLoad(address)
	require.True(t, loaded, "the recovered mapping is not on disk")
	require.Equal(t, "recovered.example", domain)

	recoveredAddress, loadedReversed := reopened.FakeIPLoadDomain("recovered.example", false)
	require.True(t, loadedReversed, "the reverse direction is not on disk either")
	require.Equal(t, address, recoveredAddress)
}

// TestALaterWriteToTheSameAddressWinsAcrossARestart is R78's "后写顺序" case. The same address is
// mapped twice - once in an earlier batch, once in a later one - and the later domain must be the
// one a fresh instance reads back, in BOTH directions. The earlier domain's reverse entry must not
// survive as a second answer for the same address.
func TestALaterWriteToTheSameAddressWinsAcrossARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	cache := openPersistentCache(t, path)

	address := netip.MustParseAddr("198.18.0.12")
	cache.queueFakeIP(address, "first.example")
	require.NoError(t, cache.flush(), "the first mapping must reach the disk")

	cache.queueFakeIP(address, "later.example")
	require.NoError(t, cache.flush(), "the second mapping must reach the disk")

	// In the writer's own view both directions already say "later".
	require.Equal(t, "later.example", mustLoadAddress(t, cache, address))
	require.Equal(t, address, mustLoadDomain(t, cache, "later.example"))

	releasePersistentCache(t, cache)
	reopened := openPersistentCache(t, path)
	defer releasePersistentCache(t, reopened)

	require.Equal(t, "later.example", mustLoadAddress(t, reopened, address),
		"a restart sees the EARLIER domain for an address that was written twice")
	require.Equal(t, address, mustLoadDomain(t, reopened, "later.example"))

	if staleAddress, staleLoaded := reopened.FakeIPLoadDomain("first.example", false); staleLoaded {
		require.Failf(t, "the superseded domain is still resolvable",
			"first.example still maps to %v although the address was re-mapped to later.example; a "+
				"client resolving the old name would be sent to an address that now belongs to "+
				"another destination", staleAddress)
	}

	// And the ordering holds for a write that happens AFTER the restart, which is the ordinary
	// reload-then-write sequence.
	reopened.queueFakeIP(address, "third.example")
	require.NoError(t, reopened.flush())
	require.Equal(t, "third.example", mustLoadAddress(t, reopened, address))
}

func mustLoadAddress(t *testing.T, cache *CacheFile, address netip.Addr) string {
	t.Helper()
	domain, loaded := cache.FakeIPLoad(address)
	require.True(t, loaded, "no mapping on disk for %v", address)
	return domain
}

func mustLoadDomain(t *testing.T, cache *CacheFile, domain string) netip.Addr {
	t.Helper()
	address, loaded := cache.FakeIPLoadDomain(domain, false)
	require.True(t, loaded, "no reverse mapping on disk for %q", domain)
	return address
}

// TestR79FailedBatchDoesNotReplaceANewerMapping is the merge half of the R79 counterexample: when a
// batch that failed to reach the disk is folded back into the pending batch, a key the pending batch
// already holds is NEWER than the batch being restored (the failed batch was detached before the
// current pending batch existed). Restoring it must not overwrite the newer value, or an older
// in-flight write resurrects the domain that has since been replaced.
func TestR79FailedBatchDoesNotReplaceANewerMapping(t *testing.T) {
	address := netip.MustParseAddr("198.18.0.2")
	failed := newPendingWrites()
	failed.count = 1
	failed.fakeIPDomain[address] = "older.example"
	failed.fakeIPAddress4["older.example"] = address
	pending := newPendingWrites()
	pending.count = 1
	pending.fakeIPDomain[address] = "newer.example"
	pending.fakeIPAddress4["older.example"] = netip.Addr{}
	pending.fakeIPAddress4["newer.example"] = address
	pending.merge(failed)
	require.Equal(t, "newer.example", pending.fakeIPDomain[address], "an older in-flight batch overwrote a newer pending mapping")
	require.False(t, pending.fakeIPAddress4["older.example"].IsValid())
}
