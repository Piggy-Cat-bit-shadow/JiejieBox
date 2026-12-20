package rule

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// Round 23 P1: tailAccess fenced concurrent refreshes of ONE RemoteRuleSet, but Close was not part
// of that boundary. An old instance paused in its 304 cache-write tail could return from Close,
// lose ownership of the tag, and later write its superseded cache entry over a NEW same-tag
// instance's persisted state. The old instance must finish or abandon its tail before Close
// returns; after Close no old tail may write.
func TestR23ClosedRemoteRuleSetTailCannotOverwriteNewSameTag(t *testing.T) {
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

	const tag = "r23-same-tag"
	oldSet := newStoredRemoteRuleSet(t, ctx, server.URL, tag)
	oldSet.httpClient = server.Client()
	oldSet.setUpdateMetadata(time.Now().Add(-time.Minute), `"old"`)
	cache := newR22BlockingRuleSetCache()
	cache.loaded = &adapter.SavedBinary{
		Content:  oldPayload,
		LastEtag: `"old"`,
		URLHash:  oldSet.urlHash[:],
	}
	oldSet.cacheFile = cache

	oldFetch := make(chan error, 1)
	go func() {
		oldFetch <- oldSet.fetch(ctx, true)
	}()
	select {
	case <-cache.firstSaveStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("the old 304 refresh never reached SaveRuleSet")
	}

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- oldSet.Close()
	}()
	select {
	case err := <-closeDone:
		// Old order: Close returned while the old tail was still inside SaveRuleSet. This is
		// the interleaving that lets a new owner be installed before the old tail writes.
		require.NoError(t, err)
		newSet := newStoredRemoteRuleSet(t, ctx, server.URL, tag)
		newSet.httpClient = server.Client()
		newSet.cacheFile = cache
		require.NoError(t, newSet.fetch(ctx, true), "the new same-tag instance must commit")
		require.True(t, remoteRuleSetMatches(t, newSet, "192.168.1.1"))
		saved, _ := cache.snapshot()
		require.Equal(t, newPayload, saved.Content, "the new instance's cache state must be in place")

		close(cache.releaseFirstSave)
		require.NoError(t, <-oldFetch)
		saved, _ = cache.snapshot()
		require.Equal(t, newPayload, saved.Content,
			"a closed old rule-set's blocked 304 tail must not overwrite the new same-tag cache")
	case <-time.After(500 * time.Millisecond):
		// Fixed order: Close is waiting on the same tailAccess boundary. Release the old save,
		// let Close return, then install and fetch the new same-tag instance.
		close(cache.releaseFirstSave)
		select {
		case err := <-closeDone:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Fatal("Close did not return after the old tail was released")
		}
		require.NoError(t, <-oldFetch)
		newSet := newStoredRemoteRuleSet(t, ctx, server.URL, tag)
		newSet.httpClient = server.Client()
		newSet.cacheFile = cache
		require.NoError(t, newSet.fetch(ctx, true), "the new same-tag instance must commit")
		require.True(t, remoteRuleSetMatches(t, newSet, "192.168.1.1"))
		saved, _ := cache.snapshot()
		require.Equal(t, newPayload, saved.Content)
	}
}
