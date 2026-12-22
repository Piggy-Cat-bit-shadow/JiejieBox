package remote

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/artifact"
	"github.com/stretchr/testify/require"
)

// TestPendingRecoveryForGroupAndStoreFailures is the review-4 matrix. A failure encountered
// anywhere after UpdateNodes can leave the live nodes (v2) different from the caches and the
// validator (v1). Every such failure must leave pendingRecovery set so the NEXT refresh fetches
// the server's current body unconditionally (no If-None-Match); only a fully stored apply clears
// it. Each failure class is exercised against both server outcomes: a real rollback to v1 and the
// server still serving v2. After recovery the next refresh must be an ordinary conditional 304
// with no rebuild churn.
func TestPendingRecoveryForGroupAndStoreFailures(t *testing.T) {
	kinds := []string{"group", "path-cache", "cachefile", "artifact-snapshot"}
	outcomes := []string{"rollback-v1", "still-v2"}
	for _, kind := range kinds {
		for _, outcome := range outcomes {
			t.Run(kind+"/"+outcome, func(t *testing.T) {
				subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
				server := httptest.NewServer(http.HandlerFunc(subscription.handler))
				t.Cleanup(server.Close)
				fixture := newDependencyRefreshFixture(t, server.URL)
				fixture.provider.httpClient = server.Client()

				root := t.TempDir()
				cacheDir := filepath.Join(root, "cache")
				require.NoError(t, os.Mkdir(cacheDir, 0o700))
				cachePath := filepath.Join(cacheDir, "provider.json")
				fixture.provider.path = cachePath

				var cache *memorySubscriptionCache
				if kind == "cachefile" {
					cache = &memorySubscriptionCache{}
					fixture.provider.cacheFile = cache
				}
				var artifactDir string
				if kind == "artifact-snapshot" {
					artifactDir = filepath.Join(root, "artifacts")
					store, openErr := artifact.Open(artifactDir)
					require.NoError(t, openErr)
					fixture.provider.artifactStore = store
					fixture.provider.artifactKey = providerArtifactKey(fixture.provider.Tag(), fixture.provider.url)
				}
				var rejectGroup atomic.Bool
				if kind == "group" {
					element := fixture.provider.RegisterCallback(func(string) error {
						if rejectGroup.Load() {
							return errors.New("membership temporarily refused")
						}
						return nil
					})
					t.Cleanup(func() { fixture.provider.UnregisterCallback(element) })
				}

				report, err := fixture.provider.UpdateWithReport()
				require.NoError(t, err)
				require.Equal(t, ApplyStatusCommitted, report.Status)
				require.False(t, fixture.provider.pendingRecovery)
				front1 := fixture.published(t, "p/front")
				oldCache, err := readCacheFile(cachePath)
				require.NoError(t, err)
				require.Contains(t, oldCache, `"Revision":1`)
				var oldRecord *adapter.SavedBinary
				var oldSaves int
				if cache != nil {
					oldRecord, oldSaves = cache.snapshot()
					require.NotNil(t, oldRecord)
				}

				// Publish v2 while injecting the class-specific failure.
				subscription.set(dependencyRefreshDocument(2), `"v2"`)
				movedCacheDir := filepath.Join(root, "cache-moved")
				switch kind {
				case "group":
					rejectGroup.Store(true)
				case "path-cache":
					require.NoError(t, os.Rename(cacheDir, movedCacheDir))
					require.NoError(t, os.WriteFile(cacheDir, []byte("directory unavailable"), 0o600))
				case "cachefile":
					cache.setFail(true)
				case "artifact-snapshot":
					require.NoError(t, os.Rename(artifactDir, artifactDir+"-moved"))
					require.NoError(t, os.WriteFile(artifactDir, []byte("store unavailable"), 0o600))
				}

				report, err = fixture.provider.UpdateWithReport()
				switch kind {
				case "group":
					require.ErrorContains(t, err, "membership temporarily refused")
				case "path-cache":
					require.ErrorContains(t, err, "save outbound provider cache file")
				case "cachefile":
					require.NoError(t, err, "the existing cachefile-save contract reports the failure in the report, not as an error")
					require.NotNil(t, report)
					require.NotEmpty(t, report.AncillaryError)
				case "artifact-snapshot":
					require.ErrorContains(t, err, "store provider snapshot")
				}
				// The runtime already moved to v2, yet the validator still describes v1: the state
				// is inconsistent and the next refresh MUST be unconditional.
				require.True(t, fixture.provider.pendingRecovery, "the failure must leave the provider pending a recovery")
				require.Equal(t, 2, fixture.published(t, "p/entry").revision)
				require.NotSame(t, front1, fixture.published(t, "p/front"))
				require.Equal(t, `"v1"`, fixture.provider.lastEtag, "the old validator must not advance on the inconsistent outcome")

				if kind == "cachefile" {
					// The path cache was written BEFORE the cachefile save failed: a real partial
					// success. The cachefile record and the validator must still describe v1.
					partial, readErr := readCacheFile(cachePath)
					require.NoError(t, readErr)
					require.Contains(t, partial, `"Revision":2`, "the path cache save succeeded before the cachefile save failed")
					recordAfterFailure, savesAfterFailure := cache.snapshot()
					require.Equal(t, oldSaves, savesAfterFailure)
					require.Equal(t, oldRecord, recordAfterFailure)
				}

				// Heal the injected fault and choose what the server serves next.
				switch kind {
				case "group":
					rejectGroup.Store(false)
				case "path-cache":
					require.NoError(t, os.Remove(cacheDir))
					require.NoError(t, os.Rename(movedCacheDir, cacheDir))
				case "cachefile":
					cache.setFail(false)
				case "artifact-snapshot":
					require.NoError(t, os.Remove(artifactDir))
					require.NoError(t, os.Rename(artifactDir+"-moved", artifactDir))
				}
				targetRevision, targetEtag := 1, `"v1"`
				if outcome == "rollback-v1" {
					subscription.set(dependencyRefreshDocument(1), `"v1"`)
				} else {
					subscription.set(dependencyRefreshDocument(2), `"v2"`)
					targetRevision, targetEtag = 2, `"v2"`
				}

				requestsBefore, _ := subscription.requestLog()
				report, err = fixture.provider.UpdateWithReport()
				require.NoError(t, err)
				require.Equal(t, ApplyStatusCommitted, report.Status)
				require.True(t, report.Downloaded, "the recovery refresh must fetch the server's current body")
				require.Equal(t, targetRevision, fixture.published(t, "p/entry").revision,
					"the live document must be the server's current document")
				require.Equal(t, targetEtag, fixture.provider.lastEtag,
					"the validator must be the one returned with that same body")
				require.False(t, fixture.provider.pendingRecovery,
					"a fully stored apply is the only thing that clears the pending recovery")
				requestsAfter, seen := subscription.requestLog()
				require.Equal(t, requestsBefore+1, requestsAfter)
				require.Empty(t, seen[len(seen)-1], "the recovery refresh must omit If-None-Match")

				cached, err := readCacheFile(cachePath)
				require.NoError(t, err)
				if targetRevision == 1 {
					require.Equal(t, oldCache, cached, "the cache matches the rolled-back server document again")
				} else {
					require.Contains(t, cached, `"Revision":2`, "the cache matches the still-v2 server document")
				}
				if cache != nil {
					record, saves := cache.snapshot()
					require.Equal(t, oldSaves+1, saves, "the recovered document must store the cachefile record once")
					require.Equal(t, targetEtag, record.LastEtag)
				}

				// A cleanly stored apply restores ordinary conditional requests: 304 no churn.
				attemptsEntry := fixture.attemptsFor("p/entry")
				attemptsFront := fixture.attemptsFor("p/front")
				report, err = fixture.provider.UpdateWithReport()
				require.NoError(t, err)
				require.Equal(t, ApplyStatusUnchanged, report.Status)
				require.False(t, report.Downloaded)
				require.Equal(t, attemptsEntry, fixture.attemptsFor("p/entry"))
				require.Equal(t, attemptsFront, fixture.attemptsFor("p/front"))
				_, seen = subscription.requestLog()
				require.Equal(t, targetEtag, seen[len(seen)-1],
					"after recovery the saved validator drives the conditional request again")
			})
		}
	}
}
