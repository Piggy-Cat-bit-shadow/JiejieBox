package remote

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/common/artifact"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// TestRestartAfterSplitPathAndCachefileWriteFetchesUnconditionally is the review-5 counterexample:
// v1 was committed; a v2 refresh wrote the path cache and then failed to save the cachefile
// record (still v1). The in-memory pendingRecovery is lost on restart. The new instance used to
// load path v2 + record validator v1 and send If-None-Match: "v1"; after a server rollback that
// got a 304 and kept v2 as if it were v1. Restart must not pair path bytes with a record validator
// unless the record carries the same bytes; without that proof the first refresh is unconditional.
func TestRestartAfterSplitPathAndCachefileWriteFetchesUnconditionally(t *testing.T) {
	for _, outcome := range []string{"rollback-v1", "still-v2"} {
		t.Run(outcome, func(t *testing.T) {
			subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
			server := httptest.NewServer(http.HandlerFunc(subscription.handler))
			t.Cleanup(server.Close)
			first := newDependencyRefreshFixture(t, server.URL)
			first.provider.httpClient = server.Client()
			cachePath := filepath.Join(t.TempDir(), "provider.json")
			first.provider.path = cachePath
			cache := &memorySubscriptionCache{}
			first.provider.cacheFile = cache

			report, err := first.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusCommitted, report.Status)

			subscription.set(dependencyRefreshDocument(2), `"v2"`)
			cache.setFail(true)
			report, err = first.provider.UpdateWithReport()
			require.NoError(t, err)
			require.NotEmpty(t, report.AncillaryError)
			require.True(t, first.provider.pendingRecovery)
			tornPath, err := readCacheFile(cachePath)
			require.NoError(t, err)
			require.Contains(t, tornPath, `"Revision":2`, "the path cache was written before the cachefile save failed")
			tornRecord, _ := cache.snapshot()
			require.Equal(t, `"v1"`, tornRecord.LastEtag)
			require.Contains(t, string(tornRecord.Content), `"Revision":1`, "the old record is the complete v1 pair")

			cache.setFail(false)
			targetRevision, targetEtag := 2, `"v2"`
			if outcome == "rollback-v1" {
				subscription.set(dependencyRefreshDocument(1), `"v1"`)
				targetRevision, targetEtag = 1, `"v1"`
			} else {
				subscription.set(dependencyRefreshDocument(2), `"v2"`)
			}

			// A new provider instance: the in-memory pending flag is gone, only the split files remain.
			restored := newDependencyRefreshFixture(t, server.URL)
			restored.provider.httpClient = server.Client()
			restored.provider.path = cachePath
			restored.provider.cacheFile = cache
			loaded, err := restored.provider.loadCacheFile()
			require.NoError(t, err)
			require.True(t, loaded)
			require.True(t, restored.provider.pendingRecovery, "a split cache write cannot prove path bytes and validator belong together")
			require.Empty(t, restored.provider.lastEtag, "the unproven validator must not be loaded")

			report, err = restored.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusCommitted, report.Status)
			require.True(t, report.Downloaded, "the first refresh after the split write must fetch the current body")
			_, seen := subscription.requestLog()
			require.Empty(t, seen[len(seen)-1], "the first refresh must omit If-None-Match")
			require.Equal(t, targetRevision, restored.published(t, "p/entry").revision)
			require.Equal(t, targetEtag, restored.provider.lastEtag)
			require.False(t, restored.provider.pendingRecovery)
			cached, err := readCacheFile(cachePath)
			require.NoError(t, err)
			require.Contains(t, cached, fmt.Sprintf(`"Revision":%d`, targetRevision))
			record, _ := cache.snapshot()
			require.Equal(t, targetEtag, record.LastEtag)
			require.Equal(t, cached, string(record.Content), "the record now carries the same bytes as the path")

			report, err = restored.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusUnchanged, report.Status)
			require.False(t, report.Downloaded)
			_, seen = subscription.requestLog()
			require.Equal(t, targetEtag, seen[len(seen)-1], "after recovery the saved validator drives an ordinary 304")
		})
	}
}

// TestRestartWithProvablyPairedPathAndCachefileKeepsConditionalRefresh pins the normal restart
// contract: a complete store writes the SAME bytes to the path cache and the cachefile record
// (including the subscription-info header line), so loadCacheFile can prove the pairing and keep
// the restored validator. The first refresh is then a genuine conditional 304 with no download.
func TestRestartWithProvablyPairedPathAndCachefileKeepsConditionalRefresh(t *testing.T) {
	const info = "upload=1; download=2; total=3; expire=4"
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`, info: info}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)

	first := newDependencyRefreshFixture(t, server.URL)
	first.provider.httpClient = server.Client()
	cachePath := filepath.Join(t.TempDir(), "provider.json")
	first.provider.path = cachePath
	cache := &memorySubscriptionCache{}
	first.provider.cacheFile = cache
	report, err := first.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	pathBytes, err := readCacheFile(cachePath)
	require.NoError(t, err)
	record, _ := cache.snapshot()
	require.Equal(t, pathBytes, string(record.Content), "the record must carry the exact path bytes for proof")
	require.Contains(t, pathBytes, "# upload=1; download=2; total=3; expire=4;")
	require.Equal(t, `"v1"`, record.LastEtag)

	restored := newDependencyRefreshFixture(t, server.URL)
	restored.provider.httpClient = server.Client()
	restored.provider.path = cachePath
	restored.provider.cacheFile = cache
	loaded, err := restored.provider.loadCacheFile()
	require.NoError(t, err)
	require.True(t, loaded)
	require.False(t, restored.provider.pendingRecovery, "an equal-bytes record is provably the same commit")
	require.Equal(t, `"v1"`, restored.provider.lastEtag)
	entryBefore := restored.published(t, "p/entry")
	attemptsBefore := restored.attemptsFor("p/entry")

	report, err = restored.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.False(t, report.Downloaded, "the proven pair keeps the conditional 304 contract")
	_, seen := subscription.requestLog()
	require.Equal(t, `"v1"`, seen[len(seen)-1])
	require.Same(t, entryBefore, restored.published(t, "p/entry"))
	require.Equal(t, attemptsBefore, restored.attemptsFor("p/entry"))
}

// TestRestartWithLegacyPathRecordCannotProvePairing covers records from before the record carried
// its content: even when the path bytes happen to be the old document, there is no proof that the
// validator was stored with them, so the first refresh must be unconditional.
func TestRestartWithLegacyPathRecordCannotProvePairing(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	first := newDependencyRefreshFixture(t, server.URL)
	first.provider.httpClient = server.Client()
	cachePath := filepath.Join(t.TempDir(), "provider.json")
	first.provider.path = cachePath
	cache := &memorySubscriptionCache{}
	first.provider.cacheFile = cache
	_, err := first.provider.UpdateWithReport()
	require.NoError(t, err)

	legacy, _ := cache.snapshot()
	legacy.Content = nil
	require.NoError(t, cache.SaveSubscription("legacy", legacy))

	restored := newDependencyRefreshFixture(t, server.URL)
	restored.provider.httpClient = server.Client()
	restored.provider.path = cachePath
	restored.provider.cacheFile = cache
	loaded, err := restored.provider.loadCacheFile()
	require.NoError(t, err)
	require.True(t, loaded)
	require.True(t, restored.provider.pendingRecovery, "a record without its content cannot prove the pairing")
	require.Empty(t, restored.provider.lastEtag)

	report, err := restored.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	_, seen := subscription.requestLog()
	require.Empty(t, seen[len(seen)-1])
	require.Equal(t, `"v1"`, restored.provider.lastEtag)
	require.False(t, restored.provider.pendingRecovery)
	record, _ := cache.snapshot()
	require.Equal(t, `"v1"`, record.LastEtag)
	require.NotEmpty(t, record.Content, "the recovered store writes the pairing content into the record")
}

// TestRestartWithCachefileOnlyUsesTheAtomicRecord: without a path cache the document and its
// validator live in ONE SavedBinary record, so the pair is inherently coherent. A clean restart
// keeps the conditional contract; after a failed v2 cachefile save the old record is still a
// complete v1 pair, which is safe against both a v1 rollback and a still-v2 server.
func TestRestartWithCachefileOnlyUsesTheAtomicRecord(t *testing.T) {
	t.Run("clean-restart-conditional", func(t *testing.T) {
		subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
		server := httptest.NewServer(http.HandlerFunc(subscription.handler))
		t.Cleanup(server.Close)
		cache := &memorySubscriptionCache{}
		first := newDependencyRefreshFixture(t, server.URL)
		first.provider.httpClient = server.Client()
		first.provider.cacheFile = cache
		_, err := first.provider.UpdateWithReport()
		require.NoError(t, err)

		restored := newDependencyRefreshFixture(t, server.URL)
		restored.provider.httpClient = server.Client()
		restored.provider.cacheFile = cache
		loaded, err := restored.provider.loadCacheFile()
		require.NoError(t, err)
		require.True(t, loaded)
		require.False(t, restored.provider.pendingRecovery)
		require.Equal(t, `"v1"`, restored.provider.lastEtag)
		report, err := restored.provider.UpdateWithReport()
		require.NoError(t, err)
		require.Equal(t, ApplyStatusUnchanged, report.Status)
		require.False(t, report.Downloaded)
		_, seen := subscription.requestLog()
		require.Equal(t, `"v1"`, seen[len(seen)-1])
	})

	for _, outcome := range []string{"rollback-v1", "still-v2"} {
		t.Run("failed-save-"+outcome, func(t *testing.T) {
			subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
			server := httptest.NewServer(http.HandlerFunc(subscription.handler))
			t.Cleanup(server.Close)
			cache := &memorySubscriptionCache{}
			first := newDependencyRefreshFixture(t, server.URL)
			first.provider.httpClient = server.Client()
			first.provider.cacheFile = cache
			_, err := first.provider.UpdateWithReport()
			require.NoError(t, err)

			subscription.set(dependencyRefreshDocument(2), `"v2"`)
			cache.setFail(true)
			report, err := first.provider.UpdateWithReport()
			require.NoError(t, err)
			require.NotEmpty(t, report.AncillaryError)
			require.True(t, first.provider.pendingRecovery)
			require.Equal(t, `"v1"`, first.provider.lastEtag)

			cache.setFail(false)
			targetRevision, targetEtag := 2, `"v2"`
			if outcome == "rollback-v1" {
				subscription.set(dependencyRefreshDocument(1), `"v1"`)
				targetRevision, targetEtag = 1, `"v1"`
			} else {
				subscription.set(dependencyRefreshDocument(2), `"v2"`)
			}

			restored := newDependencyRefreshFixture(t, server.URL)
			restored.provider.httpClient = server.Client()
			restored.provider.cacheFile = cache
			loaded, err := restored.provider.loadCacheFile()
			require.NoError(t, err)
			require.True(t, loaded)
			require.False(t, restored.provider.pendingRecovery, "the cachefile-only record is one coherent pair")
			require.Equal(t, `"v1"`, restored.provider.lastEtag)
			require.Equal(t, 1, restored.published(t, "p/entry").revision, "the old record is a complete v1 document")

			report, err = restored.provider.UpdateWithReport()
			require.NoError(t, err)
			_, seen := subscription.requestLog()
			require.Equal(t, `"v1"`, seen[len(seen)-1])
			if targetRevision == 1 {
				require.Equal(t, ApplyStatusUnchanged, report.Status)
				require.False(t, report.Downloaded, "the paired v1 record correctly matches a v1 server with 304")
			} else {
				require.Equal(t, ApplyStatusCommitted, report.Status)
				require.True(t, report.Downloaded, "a still-v2 server makes the paired v1 validator download v2")
			}
			require.Equal(t, targetRevision, restored.published(t, "p/entry").revision)
			require.Equal(t, targetEtag, restored.provider.lastEtag)
			require.False(t, restored.provider.pendingRecovery)
			record, _ := cache.snapshot()
			require.Equal(t, targetEtag, record.LastEtag)
		})
	}
}

// TestRestartWithPathOnlyUsesNoValidator: path-only caching persists NO validator, so a restart
// can never pair old bytes with an old ETag. Its first refresh is a full download, and only after
// that does the saved validator start driving conditional requests.
func TestRestartWithPathOnlyUsesNoValidator(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	cachePath := filepath.Join(t.TempDir(), "provider.json")
	first := newDependencyRefreshFixture(t, server.URL)
	first.provider.httpClient = server.Client()
	first.provider.path = cachePath
	_, err := first.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, `"v1"`, first.provider.lastEtag)

	restored := newDependencyRefreshFixture(t, server.URL)
	restored.provider.httpClient = server.Client()
	restored.provider.path = cachePath
	loaded, err := restored.provider.loadCacheFile()
	require.NoError(t, err)
	require.True(t, loaded)
	require.Empty(t, restored.provider.lastEtag, "path-only caching persists no validator")
	require.False(t, restored.provider.pendingRecovery)

	report, err := restored.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	_, seen := subscription.requestLog()
	require.Empty(t, seen[len(seen)-1], "no stored validator means an unconditional request")
	require.Equal(t, `"v1"`, restored.provider.lastEtag)

	report, err = restored.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.False(t, report.Downloaded)
	_, seen = subscription.requestLog()
	require.Equal(t, `"v1"`, seen[len(seen)-1])
}

// TestRestartFromPinnedArtifactDoesNotTrustASeparateValidator is the artifact safety boundary: a
// pinned artifact restores the document only. restorePinned never sets a validator, arms
// pendingRecovery, and the first refresh fetches the server's current body unconditionally even
// though a separate path/cachefile pair with an old validator is present on disk.
func TestRestartFromPinnedArtifactDoesNotTrustASeparateValidator(t *testing.T) {
	for _, outcome := range []string{"rollback-v1", "still-v2"} {
		t.Run(outcome, func(t *testing.T) {
			subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
			server := httptest.NewServer(http.HandlerFunc(subscription.handler))
			t.Cleanup(server.Close)
			root := t.TempDir()
			artifactDir := filepath.Join(root, "artifacts")
			cachePath := filepath.Join(root, "provider.json")
			cache := &memorySubscriptionCache{}

			first := newDependencyRefreshFixture(t, server.URL)
			first.provider.httpClient = server.Client()
			first.provider.path = cachePath
			first.provider.cacheFile = cache
			storeA, err := artifact.Open(artifactDir)
			require.NoError(t, err)
			key := providerArtifactKey(first.provider.Tag(), first.provider.url)
			first.provider.artifactStore = storeA
			first.provider.artifactKey = key
			refsA := artifact.NewReferenceSet(nil, nil)
			first.provider.ctx = service.ContextWith[*artifact.ReferenceSet](first.provider.ctx, refsA)
			report, err := first.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusCommitted, report.Status)
			pinnedID := refsA.Snapshot()[key]
			require.NotEmpty(t, pinnedID, "the successful store records its artifact version")
			// Keep the v1 snapshot alive across the v2 store so the pinned restore can load it.
			refsA.RetainAll(map[string]string{key: pinnedID})

			// Advance to v2 and leave a torn path/cachefile pair on disk too.
			subscription.set(dependencyRefreshDocument(2), `"v2"`)
			cache.setFail(true)
			report, err = first.provider.UpdateWithReport()
			require.NoError(t, err)
			require.NotEmpty(t, report.AncillaryError)
			require.True(t, first.provider.pendingRecovery)
			cache.setFail(false)

			targetRevision, targetEtag := 2, `"v2"`
			if outcome == "rollback-v1" {
				subscription.set(dependencyRefreshDocument(1), `"v1"`)
				targetRevision, targetEtag = 1, `"v1"`
			}

			restored := newDependencyRefreshFixture(t, server.URL)
			restored.provider.httpClient = server.Client()
			restored.provider.path = cachePath
			restored.provider.cacheFile = cache
			storeB, err := artifact.Open(artifactDir)
			require.NoError(t, err)
			restored.provider.artifactStore = storeB
			restored.provider.artifactKey = key
			restored.provider.ctx = service.ContextWith[*artifact.ReferenceSet](
				restored.provider.ctx,
				artifact.NewReferenceSet(map[string]string{key: pinnedID}, nil),
			)

			restoredPinned, err := restored.provider.restorePinned()
			require.NoError(t, err)
			require.True(t, restoredPinned)
			require.Equal(t, 1, restored.published(t, "p/entry").revision, "the pinned artifact holds the v1 document")
			require.Empty(t, restored.provider.lastEtag, "an artifact has no validator; none may be borrowed from the cachefile")
			require.True(t, restored.provider.pendingRecovery)

			report, err = restored.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusCommitted, report.Status)
			require.True(t, report.Downloaded)
			_, seen := subscription.requestLog()
			require.Empty(t, seen[len(seen)-1])
			require.Equal(t, targetRevision, restored.published(t, "p/entry").revision)
			require.Equal(t, targetEtag, restored.provider.lastEtag)
			require.False(t, restored.provider.pendingRecovery)
			cached, err := readCacheFile(cachePath)
			require.NoError(t, err)
			require.Contains(t, cached, fmt.Sprintf(`"Revision":%d`, targetRevision))

			report, err = restored.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusUnchanged, report.Status)
			require.False(t, report.Downloaded)
			_, seen = subscription.requestLog()
			require.Equal(t, targetEtag, seen[len(seen)-1])
		})
	}
}
