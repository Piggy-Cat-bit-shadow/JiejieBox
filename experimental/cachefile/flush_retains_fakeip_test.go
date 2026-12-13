package cachefile

import (
	"context"
	"net/netip"
	"path/filepath"
	"testing"

	bbolt "github.com/sagernet/bbolt"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// TestAFailedFlushRetainsTheFakeIPMapping is R78's persistence question, at the level the fix lives in.
//
// The defect: `flush()` dropped a batch it could not write, and `FakeIPStore` reported success anyway. A FakeIP allocation
// has already been handed to an application by then, so losing its mapping means the next process cannot recover the
// address.
//
// The failure is injected by closing the database AFTER the mapping is staged (staging reads from it, so it has to happen
// while the handle is alive), which is what a transiently unwritable cache looks like to `flush`.
func TestAFailedFlushRetainsTheFakeIPMapping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	cache := New(
		context.Background(),
		logger.NOP(),
		option.CacheFileOptions{Enabled: true, Path: path, StoreFakeIP: true},
	)
	require.NoError(t, cache.start())
	t.Cleanup(func() {
		if db := cache.database(); db != nil {
			_ = db.Close()
		}
	})

	address := netip.MustParseAddr("198.18.0.7")
	cache.queueFakeIP(address, "failed-flush.example")

	// Make the write fail: the handle is closed, so `update` returns instead of writing.
	require.NoError(t, cache.database().Close())
	require.Error(t, cache.flush(), "a batch that did not reach the disk must be reported as such")

	// Reopen the same file and flush again: the retained batch must land.
	reopened, openErr := bbolt.Open(path, 0o666, &databaseOptions)
	require.NoError(t, openErr)
	cache.dbAccess.Lock()
	cache.DB = reopened
	cache.dbAccess.Unlock()

	require.NoError(t, cache.flush())
	domain, loaded := cache.FakeIPLoad(address)
	require.True(t, loaded, "the retained mapping must be written by the next flush")
	require.Equal(t, "failed-flush.example", domain)
}
