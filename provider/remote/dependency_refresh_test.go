package remote

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// dependencyRefreshOptions / dependencyRefreshNode are the remote-provider half of the dependency
// generation test: a node whose only graph edge is its detour, plus a constructor that can be made
// to fail transiently for the downstream node. newRemoteHarness's manager has no lifecycle scope,
// so the failure is a constructor error (the same class the provider's real protocols raise).
type dependencyRefreshOptions struct {
	option.DialerOptions
	Revision int
}

type dependencyRefreshNode struct {
	outbound.Adapter
	revision int
	closes   atomic.Int32
}

func (n *dependencyRefreshNode) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, errors.New("not dialled in this test")
}

func (n *dependencyRefreshNode) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("not dialled in this test")
}

func (n *dependencyRefreshNode) Close() error {
	n.closes.Add(1)
	return nil
}

type dependencyRefreshFixture struct {
	provider *ProviderRemote
	manager  *outbound.Manager

	access    sync.Mutex
	attempts  map[string]int
	failFront bool
	all       []*dependencyRefreshNode
}

func newDependencyRefreshFixture(t *testing.T, providerURL string) *dependencyRefreshFixture {
	t.Helper()
	provider, manager := newRemoteHarness(t, providerURL)
	fixture := &dependencyRefreshFixture{provider: provider, manager: manager, attempts: make(map[string]int)}
	registry := service.FromContext[option.OutboundOptionsRegistry](provider.ctx).(*outbound.Registry)
	outbound.Register[dependencyRefreshOptions](registry, "deptest", func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, options dependencyRefreshOptions) (adapter.Outbound, error) {
		fixture.access.Lock()
		fixture.attempts[tag]++
		fail := fixture.failFront && strings.HasSuffix(tag, "/front")
		fixture.access.Unlock()
		if fail {
			return nil, errors.New("front revision failed to build")
		}
		node := &dependencyRefreshNode{
			Adapter:  outbound.NewAdapter("deptest", tag, []string{"tcp"}, nil),
			revision: options.Revision,
		}
		fixture.access.Lock()
		fixture.all = append(fixture.all, node)
		fixture.access.Unlock()
		return node, nil
	})
	return fixture
}

func (f *dependencyRefreshFixture) setFrontFail(fail bool) {
	f.access.Lock()
	f.failFront = fail
	f.access.Unlock()
}

func (f *dependencyRefreshFixture) attemptsFor(tag string) int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.attempts[tag]
}

func (f *dependencyRefreshFixture) published(t *testing.T, tag string) *dependencyRefreshNode {
	t.Helper()
	object, loaded := f.provider.Outbound(tag)
	require.True(t, loaded, "%s must be published", tag)
	node, isNode := object.(*dependencyRefreshNode)
	require.True(t, isNode)
	return node
}

func dependencyRefreshDocument(entryRevision int) string {
	return fmt.Sprintf(`{"outbounds": [
		{"type": "deptest", "tag": "entry", "revision": %d},
		{"type": "deptest", "tag": "front", "detour": "entry"}
	]}`, entryRevision)
}

// conditionalSubscription is a real HTTP server with a mutable document and ETag. It answers 304
// exactly when the request's If-None-Match equals the ETag it would send with the document.
type conditionalSubscription struct {
	access   sync.Mutex
	document string
	etag     string
	requests int
	seen     []string
}

func (s *conditionalSubscription) set(document, etag string) {
	s.access.Lock()
	s.document, s.etag = document, etag
	s.access.Unlock()
}

func (s *conditionalSubscription) requestLog() (int, []string) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.requests, append([]string(nil), s.seen...)
}

func (s *conditionalSubscription) handler(writer http.ResponseWriter, request *http.Request) {
	s.access.Lock()
	s.requests++
	inm := request.Header.Get("If-None-Match")
	s.seen = append(s.seen, inm)
	document, etag := s.document, s.etag
	s.access.Unlock()
	if inm != "" && inm == etag {
		writer.Header().Set("Etag", etag)
		writer.WriteHeader(http.StatusNotModified)
		return
	}
	writer.Header().Set("Etag", etag)
	_, _ = writer.Write([]byte(document))
}

// TestConditionalRefreshRetriesAFailedDependentOn200AndThenStaysUnchangedOn304 drives the real
// HTTP refresh path through the whole conditional lifecycle:
//
//	200 v1 committed -> 200 v2 partially failed (downstream constructor error) -> the next request
//	must still carry the OLD validator, so the server sends the body again -> retry succeeds and
//	only then does the ETag advance -> the following request is a genuine 304 and changes nothing.
func TestConditionalRefreshRetriesAFailedDependentOn200AndThenStaysUnchangedOn304(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	fixture := newDependencyRefreshFixture(t, server.URL)
	fixture.provider.httpClient = server.Client()

	report, err := fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	entry1 := fixture.published(t, "p/entry")
	front1 := fixture.published(t, "p/front")
	require.Equal(t, 1, entry1.revision)
	require.Equal(t, 1, fixture.attemptsFor("p/entry"))
	require.Equal(t, 1, fixture.attemptsFor("p/front"))

	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusPartial, report.Status)
	entry2 := fixture.published(t, "p/entry")
	require.NotSame(t, entry1, entry2, "the upstream node was replaced")
	require.Same(t, front1, fixture.published(t, "p/front"), "the failed downstream keeps its old object")
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 2, fixture.attemptsFor("p/front"))
	require.Equal(t, `"v1"`, fixture.provider.lastEtag, "a failed apply must not advance the ETag")
	require.Len(t, fixture.provider.lastOutOpts, 2)
	require.Equal(t, 2, fixture.provider.lastOutOpts[0].Options.(*dependencyRefreshOptions).Revision)

	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.Equal(t, `"v2"`, fixture.provider.lastEtag)
	front3 := fixture.published(t, "p/front")
	require.NotSame(t, front1, front3, "the unchanged downstream is rebuilt on the dependency generation mismatch")
	require.Same(t, entry2, fixture.published(t, "p/entry"), "the already-current upstream is not rebuilt again")
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))

	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.False(t, report.Downloaded, "a 304 is unchanged, not downloaded")
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	require.Same(t, front3, fixture.published(t, "p/front"))

	requests, seen := subscription.requestLog()
	require.Equal(t, 4, requests)
	require.Equal(t, []string{"", `"v1"`, `"v1"`, `"v2"`}, seen,
		"the failed attempt must not advance the validator: the retry still revalidates as v1")
}

// TestA304WithAPendingDependentRetryReappliesTheSameDocument covers the other reachable shape: the
// server reuses its ETag across the changed document (or went back to the cached one), so the
// refresh after the partial failure is a 304, not a body. "Unchanged" must not abandon the
// pending dependent rebuild: the same parsed document is re-applied, recovers the downstream,
// and the cache is rewritten from the now fully-published document.
func TestA304WithAPendingDependentRetryReappliesTheSameDocument(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	fixture := newDependencyRefreshFixture(t, server.URL)
	fixture.provider.httpClient = server.Client()
	cachePath := filepath.Join(t.TempDir(), "provider.json")
	fixture.provider.path = cachePath

	report, err := fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	front1 := fixture.published(t, "p/front")
	cachedBefore, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Contains(t, cachedBefore, `"Revision":1`)

	// v2 arrives under its own ETag and the downstream build fails.
	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	entry2 := fixture.published(t, "p/entry")
	require.Same(t, front1, fixture.published(t, "p/front"))
	cachedAfterFailure, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, cachedBefore, cachedAfterFailure, "a failed apply must not rewrite the cache with the new document")

	// Before the next refresh the server reports the validator the client still holds ("v1"),
	// although its document is the v2 body that was parsed: the answer is a 304. It must retry the
	// pending dependent rebuild against the already-parsed document and recover.
	subscription.set(dependencyRefreshDocument(2), `"v1"`)
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.False(t, report.Downloaded, "the 304 carried no body")
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	front3 := fixture.published(t, "p/front")
	require.NotSame(t, front1, front3)
	require.Same(t, entry2, fixture.published(t, "p/entry"))
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	cachedAfterRecovery, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.NotEqual(t, cachedBefore, cachedAfterRecovery)
	require.Contains(t, cachedAfterRecovery, `"Revision":2`,
		"the cache is rewritten from the document that is now fully published")

	// The next 304 has no pending rebuild left and is a true no-op.
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	require.Same(t, front3, fixture.published(t, "p/front"))

	// Restoring from that cache on a new provider yields the recovered document.
	restored := newDependencyRefreshFixture(t, server.URL)
	restored.provider.path = cachePath
	loaded, err := restored.provider.loadCacheFile()
	require.NoError(t, err)
	require.True(t, loaded)
	require.Equal(t, 2, restored.published(t, "p/entry").revision)
}

// TestAStillFailingDependentStaysPendingAcross304Retries is the negative half of the 304 path: a
// retry that fails again reports the same error, keeps the old object published, and leaves the
// pending state armed so the next 304 can try again once the fault clears.
func TestAStillFailingDependentStaysPendingAcross304Retries(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	fixture := newDependencyRefreshFixture(t, server.URL)
	fixture.provider.httpClient = server.Client()

	_, err := fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	front1 := fixture.published(t, "p/front")

	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	_, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, 2, fixture.attemptsFor("p/front"))
	subscription.set(dependencyRefreshDocument(2), `"v1"`)

	report, err := fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingNodeApply)
	require.Equal(t, 3, fixture.attemptsFor("p/front"), "the 304 retried the still-failing dependent")
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, 2, fixture.attemptsFor("p/entry"), "the already-current entry is not rebuilt")

	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.False(t, fixture.provider.pendingNodeApply)
	require.Equal(t, 4, fixture.attemptsFor("p/front"))
	require.NotSame(t, front1, fixture.published(t, "p/front"))
}

// TestCancellingAFetchKeepsThePendingApplyAndCloseReleasesIt: a cancelled fetch after the partial
// apply neither clears the pending state nor publishes anything, and Close releases the objects the
// partially applied document still holds.
func TestCancellingAFetchKeepsThePendingApplyAndCloseReleasesIt(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	fixture := newDependencyRefreshFixture(t, server.URL)
	fixture.provider.httpClient = server.Client()
	_, err := fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	front1 := fixture.published(t, "p/front")

	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	_, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	entry2 := fixture.published(t, "p/entry")
	require.True(t, fixture.provider.pendingNodeApply)
	require.Equal(t, 2, fixture.attemptsFor("p/front"))

	// A fetch cancelled while the request is in flight changes nothing: no publish, no ETag
	// change, and the pending retry is still armed for the next complete refresh.
	requestArrived := make(chan struct{})
	fixture.provider.httpClient = &http.Client{Transport: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		close(requestArrived)
		<-request.Context().Done()
		return nil, request.Context().Err()
	})}
	ctx, cancel := context.WithCancel(context.Background())
	fetchDone := make(chan error, 1)
	go func() {
		_, updateErr := fixture.provider.UpdateWithReportContext(ctx)
		fetchDone <- updateErr
	}()
	select {
	case <-requestArrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the provider never sent the cancelled request")
	}
	cancel()
	select {
	case updateErr := <-fetchDone:
		require.Error(t, updateErr)
		require.Contains(t, updateErr.Error(), "context canceled")
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled fetch did not return")
	}
	require.True(t, fixture.provider.pendingNodeApply, "a cancelled fetch leaves the pending retry armed")
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, 2, fixture.attemptsFor("p/front"))
	require.Same(t, entry2, fixture.published(t, "p/entry"))

	// Close releases everything the partially applied document published, exactly once, and a
	// fetch after Close is refused without touching the objects again.
	fixture.provider.httpClient = server.Client()
	require.NoError(t, fixture.provider.Close())
	require.Empty(t, fixture.provider.Outbounds())
	closedEntry := entry2.closes.Load()
	closedFront := front1.closes.Load()
	require.EqualValues(t, 1, closedEntry)
	require.EqualValues(t, 1, closedFront)
	_, err = fixture.provider.UpdateWithReport()
	require.Error(t, err)
	require.Equal(t, closedEntry, entry2.closes.Load())
	require.Equal(t, closedFront, front1.closes.Load())
}

func readCacheFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	return string(content), err
}
