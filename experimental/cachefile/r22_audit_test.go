package cachefile

import (
	"context"
	"testing"

	"github.com/sagernet/bbolt"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// TestAuditCacheIDNamespaceSweepsItsOwnStaleBuckets covers the startup sweep for a
// cache_id-scoped store. With a cache_id the known buckets live one level down, in a
// top-level namespace named "\x00"+cache_id. The sweep is supposed to drop unknown
// names in that namespace too, but it called DeleteBucket with the OUTER key against
// the namespace bucket: that name does not exist there, the error was ignored, and
// the stale bucket (with all its old rows) stayed in the file forever. A long-lived
// profile switching cache_id or upgrading from a release that removed a bucket keeps
// growing this database; the sibling top-level sweep has a test, this arm had none.
func TestAuditCacheIDNamespaceSweepsItsOwnStaleBuckets(t *testing.T) {
	path := t.TempDir() + "/cached.db"
	namespace := append([]byte{0}, []byte("tenant")...)
	const staleBucket = "stale_bucket_from_an_older_version"

	db, err := bbolt.Open(path, 0o666, nil)
	require.NoError(t, err)
	require.NoError(t, db.Update(func(tx *bbolt.Tx) error {
		bucket, err := tx.CreateBucket(namespace)
		if err != nil {
			return err
		}
		if _, err = bucket.CreateBucket([]byte(staleBucket)); err != nil {
			return err
		}
		keyed, err := bucket.CreateBucket(bucketSelected)
		if err != nil {
			return err
		}
		return keyed.Put([]byte("group"), []byte("selected"))
	}))
	require.NoError(t, db.Close())

	cacheFile := New(
		context.Background(),
		logger.NOP(),
		option.CacheFileOptions{Enabled: true, Path: path, CacheID: "tenant", StoreFakeIP: true},
	)
	t.Cleanup(func() {
		if openDB := cacheFile.database(); openDB != nil {
			_ = openDB.Close()
		}
	})
	require.NoError(t, cacheFile.start())

	require.NoError(t, cacheFile.view(func(tx *bbolt.Tx) error {
		bucket := cacheFile.bucket(tx, []byte(staleBucket))
		require.Nil(t, bucket, "an unknown bucket inside the cache_id namespace must be removed by the startup sweep")
		require.Equal(t, "selected", string(cacheFile.bucket(tx, bucketSelected).Get([]byte("group"))),
			"the sweep must not drop the known buckets beside the stale one")
		return nil
	}))
}
