package cachefile

// R3-B33 / R2-30: a cache instance whose resetDB cannot reopen the database has
// permanently lost it. These tests pin the terminal state: no panic on the next
// read/write/flush/close, the pending batch is returned instead of retained
// forever, and callers that promise durability still see an error.
//
// The failure is injected by pointing the cache at a path whose parent directory
// does not exist before a real update panic runs update's recovery -> resetDB ->
// Close(old) -> Remove -> Open(fails) -> DB=nil. A resetDB reopen that succeeds
// is covered separately: there the batch is still retained and later persisted.

import (
	"context"
	"fmt"
	"net/netip"
	"path/filepath"
	"testing"

	"github.com/sagernet/bbolt"
	bboltErrors "github.com/sagernet/bbolt/errors"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// r3CatchPanic runs fn and returns the recovered value, nil when fn returned normally.
func r3CatchPanic(fn func()) (r any) {
	defer func() { r = recover() }()
	fn()
	return nil
}

type r3Base struct {
	path  string
	cache *CacheFile
	scope *adapter.Scope
}

func r3Start(t *testing.T) *r3Base {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cache.db")
	logger := log.NewNOPFactory().Logger()
	cache := New(context.Background(), logger, option.CacheFileOptions{
		Enabled:     true,
		Path:        path,
		StoreFakeIP: true,
	})
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, cache.Start(adapter.StartStateInitialize, scope))
	return &r3Base{path: path, cache: cache, scope: scope}
}

// r3LoseDatabase deterministically makes the next resetDB reopen fail: the cache path is
// pointed at a file whose parent directory does not exist, then a real update panic runs
// through update's recovery -> resetDB -> Close(old) -> Remove -> Open(fails) -> DB=nil.
func (b *r3Base) r3LoseDatabase(t *testing.T) {
	t.Helper()
	b.cache.path = filepath.Join(t.TempDir(), "missing-dir", "cache.db")
	err := b.cache.update(func(*bbolt.Tx) error { panic("r3-r230: injected corrupted page") })
	require.Error(t, err)
	require.Nil(t, b.cache.database())
}

func r3PendingCounts(c *CacheFile) (count, size int, writing bool) {
	c.pendingAccess.RLock()
	defer c.pendingAccess.RUnlock()
	return c.pending.count, c.pending.size, c.writing != nil
}

func TestR3R230ReopenFailureIsTerminalAndFlushDoesNotPanic(t *testing.T) {
	b := r3Start(t)
	defer func() { require.NoError(t, b.scope.Close()) }()
	staged := netip.MustParseAddr("198.18.0.71")
	b.cache.queueFakeIP(staged, "staged.example")
	b.r3LoseDatabase(t)
	count, _, _ := r3PendingCounts(b.cache)
	require.Equal(t, 1, count, "the pending batch must be retained until a flush knows the outcome")

	for i := range 3 {
		var flushErr error
		p := r3CatchPanic(func() { flushErr = b.cache.flush() })
		require.Nil(t, p, "flush #%d panicked after the database was lost", i)
		require.ErrorIs(t, flushErr, bboltErrors.ErrDatabaseNotOpen)
		count, size, writing := r3PendingCounts(b.cache)
		require.Zero(t, count, "flush #%d retained a queue that can never be written", i)
		require.Zero(t, size)
		require.False(t, writing, "flush #%d left a detached batch stranded", i)
	}

	for i := range 3 {
		var storeErr error
		p := r3CatchPanic(func() {
			storeErr = b.cache.FakeIPStore(netip.MustParseAddr(fmt.Sprintf("198.18.1.%d", i+1)), fmt.Sprint("new", i, ".example"))
		})
		require.Nil(t, p, "FakeIPStore #%d panicked after the database was lost", i)
		require.ErrorIs(t, storeErr, bboltErrors.ErrDatabaseNotOpen,
			"a durability caller must see the loss, not a false success")
		count, size, writing := r3PendingCounts(b.cache)
		require.Zero(t, count)
		require.Zero(t, size)
		require.False(t, writing)
	}

	var metaErr error
	p := r3CatchPanic(func() { metaErr = b.cache.FakeIPSaveMetadata(testFakeIPMetadata()) })
	require.Nil(t, p)
	require.ErrorIs(t, metaErr, bboltErrors.ErrDatabaseNotOpen)
	count, size, writing := r3PendingCounts(b.cache)
	require.Zero(t, count)
	require.Zero(t, size)
	require.False(t, writing)
}

func TestR3R230ReopenFailureReadsAndCloseAreSafe(t *testing.T) {
	b := r3Start(t)
	staged := netip.MustParseAddr("198.18.0.72")
	b.cache.queueFakeIP(staged, "staged.example")
	b.r3LoseDatabase(t)

	p := r3CatchPanic(func() {
		if domain, loaded := b.cache.FakeIPLoad(netip.MustParseAddr("198.18.0.73")); loaded || domain != "" {
			t.Errorf("unexpected staged hit after loss: %q %v", domain, loaded)
		}
		if address, loaded := b.cache.FakeIPLoadDomain("missing.example", false); loaded || address.IsValid() {
			t.Errorf("unexpected reverse hit after loss: %v %v", address, loaded)
		}
		if _, loaded := b.cache.FakeIPLoadCommittedDomain("staged.example", false); loaded {
			t.Error("an uncommitted mapping was reported committed")
		}
		if metadata := b.cache.FakeIPMetadata(); metadata != nil {
			t.Errorf("unexpected metadata after loss: %v", metadata)
		}
		if mode := b.cache.LoadMode(); mode != "" {
			t.Errorf("unexpected mode after loss: %q", mode)
		}
		if err := b.cache.StoreMode("rule"); err == nil {
			t.Error("StoreMode reported success without a database")
		}
	})
	require.Nil(t, p, "a read after losing the DB panicked")

	// A staged entry already in the pending batch is still visible in memory; the
	// point here is that dropping it does not panic and closing reports cleanly.
	p = r3CatchPanic(func() {
		_, _ = b.cache.FakeIPLoad(staged)
		_, _ = b.cache.FakeIPLoadDomain("staged.example", false)
	})
	require.Nil(t, p)

	var closeErr error
	p = r3CatchPanic(func() { closeErr = b.scope.Close() })
	require.Nil(t, p, "Scope.Close must not panic on a lost database")
	require.NoError(t, closeErr, "teardown after a lost database must not turn into a cleanup panic")
	count, size, writing := r3PendingCounts(b.cache)
	require.Zero(t, count)
	require.Zero(t, size)
	require.False(t, writing)
}

// A resetDB reopen that succeeds is not the terminal case: the batch survives the
// reset and the next flush persists it, both directions readable by a fresh instance.
func TestR3R230ReopenSuccessKeepsFailedBatch(t *testing.T) {
	b := r3Start(t)
	staged := netip.MustParseAddr("198.18.0.74")
	b.cache.queueFakeIP(staged, "recovered.example")

	err := b.cache.update(func(*bbolt.Tx) error { panic("r3-r230: injected corrupted page") })
	require.Error(t, err)
	require.NotNil(t, b.cache.database(), "the same path must reopen successfully")
	count, _, _ := r3PendingCounts(b.cache)
	require.Equal(t, 1, count, "a successful reopen must not drop the staged mapping")

	require.NoError(t, b.cache.flush())
	count, _, writing := r3PendingCounts(b.cache)
	require.Zero(t, count)
	require.False(t, writing)
	require.NoError(t, b.scope.Close(), "release the writer handle before the read-back instance")

	fresh := openPersistentCache(t, b.path)
	defer releasePersistentCache(t, fresh)
	domain, loaded := fresh.FakeIPLoad(staged)
	require.True(t, loaded)
	require.Equal(t, "recovered.example", domain)
	address, loaded := fresh.FakeIPLoadDomain("recovered.example", false)
	require.True(t, loaded)
	require.Equal(t, staged, address)
}
