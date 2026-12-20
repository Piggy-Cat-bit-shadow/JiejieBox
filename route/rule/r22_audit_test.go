package rule

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// r22BlockingRuleSetCache holds the first legacy-cache save open, so a newer refresh can finish
// after the older one has already passed its generation check and written its metadata.
type r22BlockingRuleSetCache struct {
	adapter.CacheFile
	mu               sync.Mutex
	saved            *adapter.SavedBinary
	loaded           *adapter.SavedBinary
	saves            int
	firstClaimed     atomic.Bool
	firstSaveStarted chan struct{}
	releaseFirstSave chan struct{}
}

func newR22BlockingRuleSetCache() *r22BlockingRuleSetCache {
	return &r22BlockingRuleSetCache{
		firstSaveStarted: make(chan struct{}),
		releaseFirstSave: make(chan struct{}),
	}
}

func (c *r22BlockingRuleSetCache) LoadRuleSet(string) *adapter.SavedBinary {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded == nil {
		return nil
	}
	copied := *c.loaded
	copied.Content = append([]byte(nil), c.loaded.Content...)
	copied.URLHash = append([]byte(nil), c.loaded.URLHash...)
	return &copied
}

func (c *r22BlockingRuleSetCache) SaveRuleSet(_ string, saved *adapter.SavedBinary) error {
	if c.firstClaimed.CompareAndSwap(false, true) {
		close(c.firstSaveStarted)
		<-c.releaseFirstSave
	}
	copied := *saved
	copied.Content = append([]byte(nil), saved.Content...)
	copied.URLHash = append([]byte(nil), saved.URLHash...)
	c.mu.Lock()
	c.saved = &copied
	c.saves++
	c.mu.Unlock()
	return nil
}

func (c *r22BlockingRuleSetCache) snapshot() (adapter.SavedBinary, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.saved == nil {
		return adapter.SavedBinary{}, c.saves
	}
	return *c.saved, c.saves
}

// Round 22 audit: fetch checks its generation BEFORE writing lastUpdated/lastEtag and the legacy
// cache, and that check-then-act tail is not fenced. An older refresh that has passed the check
// can be held in SaveRuleSet; a newer refresh then completes and persists the new rules; when the
// older SaveRuleSet resumes it writes its older bytes and ETag back over the newer cache. Live
// rules stay new, but a restart that relies on the legacy cache (or repairs a pinned digest from
// it) sees the superseded generation.
func TestR22ALateLegacyCacheSaveCannotOverwriteANewerRefresh(t *testing.T) {
	runR22LateLegacyCacheSave(t)
}

func runR22LateLegacyCacheSave(t *testing.T) {
	ctx := ruleSetArtifactContext(t)
	oldPayload := writeRuleSetPayload(t, "10.0.0.0/8")
	newPayload := writeRuleSetPayload(t, "192.168.0.0/16")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			writer.Header().Set("Etag", `"old"`)
			_, _ = writer.Write(oldPayload)
			return
		}
		writer.Header().Set("Etag", `"new"`)
		_, _ = writer.Write(newPayload)
	}))
	t.Cleanup(server.Close)

	ruleSet := newStoredRemoteRuleSet(t, ctx, server.URL, "r22-cache-tail")
	ruleSet.httpClient = server.Client()
	cache := newR22BlockingRuleSetCache()
	ruleSet.cacheFile = cache

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- ruleSet.fetch(ctx, true)
	}()
	select {
	case <-cache.firstSaveStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("the older refresh never reached SaveRuleSet")
	}

	newerResult := make(chan error, 1)
	newerDone := make(chan struct{})
	go func() {
		newerResult <- ruleSet.fetch(ctx, true)
		close(newerDone)
	}()
	// In the broken order the newer refresh finishes its metadata/cache write while the older
	// SaveRuleSet is held. With the tail fence it waits for that save to release, so this select
	// times out and the test proceeds to release the older refresh.
	select {
	case <-newerDone:
		// The newer refresh already completed; its result is checked below.
	case <-time.After(300 * time.Millisecond):
	}

	close(cache.releaseFirstSave)
	require.NoError(t, <-firstResult, "the older refresh already passed its generation check")
	require.NoError(t, <-newerResult, "the newer refresh must commit")
	require.True(t, remoteRuleSetMatches(t, ruleSet, "192.168.1.1"), "the live rules must stay on the newer generation")

	saved, saves := cache.snapshot()
	require.Equal(t, 2, saves)
	require.Equal(t, newPayload, saved.Content,
		"the older SaveRuleSet must not overwrite the newer refresh's legacy cache entry")
	require.Equal(t, `"new"`, saved.LastEtag,
		"the older SaveRuleSet must not restore its superseded ETag")
}

// Round 22 audit, 304 branch of the same tail: a Not Modified refresh also updates metadata and
// rewrites the legacy cache through SaveRuleSet. The same generation fence is required there too;
// otherwise an older 304 can overwrite a newer 200's cache content and ETag after the newer
// refresh has already completed.
func TestR22LateNotModifiedCannotOverwriteANewerRefresh(t *testing.T) {
	ctx := ruleSetArtifactContext(t)
	oldPayload := writeRuleSetPayload(t, "10.0.0.0/8")
	newPayload := writeRuleSetPayload(t, "192.168.0.0/16")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			writer.WriteHeader(http.StatusNotModified)
			return
		}
		writer.Header().Set("Etag", `"new"`)
		_, _ = writer.Write(newPayload)
	}))
	t.Cleanup(server.Close)

	ruleSet := newStoredRemoteRuleSet(t, ctx, server.URL, "r22-304-tail")
	ruleSet.httpClient = server.Client()
	ruleSet.setUpdateMetadata(time.Now().Add(-time.Minute), `"old"`)
	cache := newR22BlockingRuleSetCache()
	cache.loaded = &adapter.SavedBinary{
		Content:  oldPayload,
		LastEtag: `"old"`,
		URLHash:  ruleSet.urlHash[:],
	}
	ruleSet.cacheFile = cache

	notModified := make(chan error, 1)
	go func() {
		notModified <- ruleSet.fetch(ctx, true)
	}()
	select {
	case <-cache.firstSaveStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("the older 304 refresh never reached SaveRuleSet")
	}

	newer := make(chan error, 1)
	newerDone := make(chan struct{})
	go func() {
		newer <- ruleSet.fetch(ctx, true)
		close(newerDone)
	}()
	// With the fix the newer tail waits on tailAccess; without it, it finishes while the older
	// 304 save is held. Either way release the older save after the window.
	select {
	case <-newerDone:
	case <-time.After(300 * time.Millisecond):
	}
	close(cache.releaseFirstSave)
	require.NoError(t, <-notModified)
	require.NoError(t, <-newer)

	require.True(t, remoteRuleSetMatches(t, ruleSet, "192.168.1.1"))
	saved, saves := cache.snapshot()
	require.Equal(t, 2, saves)
	require.Equal(t, newPayload, saved.Content,
		"the older 304 must not overwrite the newer refresh's legacy cache content")
	require.Equal(t, `"new"`, saved.LastEtag)
	_, etag := ruleSet.updateMetadata()
	require.Equal(t, `"new"`, etag)
}
