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
	access    sync.Mutex
	document  string
	etag      string
	info      string
	always304 bool
	redirect  string
	requests  int
	seen      []string
}

func (s *conditionalSubscription) set(document, etag string) {
	s.access.Lock()
	s.document, s.etag = document, etag
	s.access.Unlock()
}

func (s *conditionalSubscription) setInfo(info string) {
	s.access.Lock()
	s.info = info
	s.access.Unlock()
}

func (s *conditionalSubscription) setAlways304(always bool) {
	s.access.Lock()
	s.always304 = always
	s.access.Unlock()
}

func (s *conditionalSubscription) setRedirect(target string) {
	s.access.Lock()
	s.redirect = target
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
	document, etag, info, always304, redirect := s.document, s.etag, s.info, s.always304, s.redirect
	s.access.Unlock()
	if info != "" {
		writer.Header().Set("subscription-userinfo", info)
	}
	if redirect != "" {
		http.Redirect(writer, request, redirect, http.StatusFound)
		return
	}
	if always304 || (inm != "" && inm == etag) {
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
//	is UNCONDITIONAL (no If-None-Match: a pending apply has no validator describing its live state)
//	-> the server sends the body again -> retry succeeds and only then does the ETag advance ->
//	the following request is a genuine conditional 304 and changes nothing.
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
	require.Equal(t, []string{"", `"v1"`, "", `"v2"`}, seen,
		"a pending apply must fetch unconditionally; only after a clean apply does the new validator get sent")
}

// TestPendingApplyRefetchesUnconditionallyAfterServerRollsBackToV1 is the review's first
// counterexample. v1 is committed, v2 is partially applied and fails; the server then really
// rolls back to the v1 document under its old validator. If the pending refresh sent
// If-None-Match: "v1" a conforming server would answer 304, and replaying lastOutOpts would store
// ETag v1 together with content v2. The pending refresh must instead send NO If-None-Match, get
// 200 v1 and align the live objects, cache and validator with that v1 response.
func TestPendingApplyRefetchesUnconditionallyAfterServerRollsBackToV1(t *testing.T) {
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
	entry1 := fixture.published(t, "p/entry")
	front1 := fixture.published(t, "p/front")
	cachedBefore, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Contains(t, cachedBefore, `"Revision":1`)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)

	// v2 gets its own validator and is only partially applied: the entry moves, the dependent fails.
	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.NotSame(t, entry1, fixture.published(t, "p/entry"))
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	cachedAfterFailure, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, cachedBefore, cachedAfterFailure)

	// Real rollback: the server serves the v1 document again with the SAME validator the client
	// still holds. The pending request must not revalidate (a 304 would be valid if it did).
	subscription.set(dependencyRefreshDocument(1), `"v1"`)
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded, "the pending refresh must fetch the body unconditionally")
	require.False(t, fixture.provider.pendingRecovery)
	require.Equal(t, 1, fixture.published(t, "p/entry").revision, "the live entry must be the rolled-back v1")
	require.NotSame(t, entry1, fixture.published(t, "p/entry"))
	front3 := fixture.published(t, "p/front")
	require.NotSame(t, front1, front3)
	require.Equal(t, 3, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	require.Equal(t, `"v1"`, fixture.provider.lastEtag, "the validator is the one returned with the v1 body")
	cachedAfterRollback, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, cachedBefore, cachedAfterRollback, "the cache must be the rolled-back v1 document again")
	require.Contains(t, cachedAfterRollback, `"Revision":1`)

	// A clean apply returns to ordinary conditional requests: the next refresh is a genuine 304.
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.False(t, report.Downloaded)
	require.Equal(t, 3, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	require.Same(t, front3, fixture.published(t, "p/front"))

	requests, seen := subscription.requestLog()
	require.Equal(t, 4, requests)
	require.Equal(t, []string{"", `"v1"`, "", `"v1"`}, seen,
		"the pending retry must be unconditional; the 304 is only after a clean apply")
}

// TestPendingApplyRefetchesUnconditionallyWhenServerStillServesV2WithTheOldETag is the second
// counterexample: the server's document is still v2, but it reports the OLD validator ("v1").
// A pending refresh must still fetch the body unconditionally, get 200 v2 (not 304), recover the
// dependent and store the v2 cache with the ETag carried by that same 200 response.
func TestPendingApplyRefetchesUnconditionallyWhenServerStillServesV2WithTheOldETag(t *testing.T) {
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
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)

	// v2 is fetched under its own validator and fails partially.
	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.Same(t, front1, fixture.published(t, "p/front"))
	entry2 := fixture.published(t, "p/entry")
	require.Equal(t, 2, entry2.revision)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	cachedAfterFailure, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, cachedBefore, cachedAfterFailure)

	// The server is still on v2 but now reuses the old validator "v1". A conditional request
	// would get a 304; the pending refresh must fetch the body unconditionally instead.
	subscription.set(dependencyRefreshDocument(2), `"v1"`)
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded, "the pending refresh must fetch the v2 body, not replay it")
	require.False(t, fixture.provider.pendingRecovery)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag, "the stored validator is the one returned with the v2 body")
	front3 := fixture.published(t, "p/front")
	require.NotSame(t, front1, front3)
	require.Same(t, entry2, fixture.published(t, "p/entry"), "the already-current entry is reused")
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	cachedAfterRecovery, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.NotEqual(t, cachedBefore, cachedAfterRecovery)
	require.Contains(t, cachedAfterRecovery, `"Revision":2`, "the cache holds the recovered v2 document")

	// After the clean apply the saved validator drives an ordinary conditional 304: no churn.
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.False(t, report.Downloaded)
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 3, fixture.attemptsFor("p/front"))
	require.Same(t, front3, fixture.published(t, "p/front"))

	requests, seen := subscription.requestLog()
	require.Equal(t, 4, requests)
	require.Equal(t, []string{"", `"v1"`, "", `"v1"`}, seen,
		"the pending retry must omit If-None-Match; the 304 is only after the clean v2 apply")
}

// TestAStillFailingPendingApplyStaysPendingAcrossUnconditionalRetries is the repeated-failure
// half of the new flow: when the server's current document is still not buildable, an
// unconditional refresh returns the same error, keeps the old object and the pending state, and
// writes no cache/metadata/ETag. Once the fault clears the next unconditional refresh recovers.
func TestAStillFailingPendingApplyStaysPendingAcrossUnconditionalRetries(t *testing.T) {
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

	// The server reuses the old validator. Because the request is unconditional it is a 200 body
	// again, the still-failing retry keeps everything untouched, and pending stays armed.
	subscription.set(dependencyRefreshDocument(2), `"v1"`)
	report, err := fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, report.Downloaded)
	require.True(t, fixture.provider.pendingRecovery)
	require.Equal(t, 3, fixture.attemptsFor("p/front"), "the unconditional refresh retried the still-failing dependent")
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, 2, fixture.attemptsFor("p/entry"), "the already-current entry is not rebuilt")
	requests, seen := subscription.requestLog()
	require.Equal(t, 3, requests)
	require.Equal(t, []string{"", `"v1"`, ""}, seen)

	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	require.False(t, fixture.provider.pendingRecovery)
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
	require.True(t, fixture.provider.pendingRecovery)
	require.Equal(t, 2, fixture.attemptsFor("p/front"))
	updatedBeforeCancel := fixture.provider.UpdatedAt()
	infoBeforeCancel := fixture.provider.SubscriptionInfo()

	// A fetch cancelled while the request is in flight changes nothing: no publish, no ETag
	// change, and the pending retry is still armed for the next complete refresh.
	requestArrived := make(chan struct{})
	requestValidator := make(chan string, 1)
	fixture.provider.httpClient = &http.Client{Transport: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		requestValidator <- request.Header.Get("If-None-Match")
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
	require.Empty(t, <-requestValidator, "the pending request must be unconditional even when it is cancelled")
	cancel()
	select {
	case updateErr := <-fetchDone:
		require.Error(t, updateErr)
		require.Contains(t, updateErr.Error(), "context canceled")
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled fetch did not return")
	}
	require.True(t, fixture.provider.pendingRecovery, "a cancelled fetch leaves the pending retry armed")
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Equal(t, updatedBeforeCancel, fixture.provider.UpdatedAt())
	require.Equal(t, infoBeforeCancel, fixture.provider.SubscriptionInfo())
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

// memorySubscriptionCache is a cachefile record that actually stores what SaveSubscription is
// handed, so a test can compare the record a failed retry would have overwritten.
type memorySubscriptionCache struct {
	adapter.CacheFile
	access sync.Mutex
	sub    *adapter.SavedBinary
	saves  int
	fail   bool
}

func cloneSavedBinary(sub *adapter.SavedBinary) *adapter.SavedBinary {
	if sub == nil {
		return nil
	}
	copied := *sub
	copied.Content = append([]byte(nil), sub.Content...)
	copied.URLHash = append([]byte(nil), sub.URLHash...)
	return &copied
}

func (c *memorySubscriptionCache) LoadSubscription(string) *adapter.SavedBinary {
	c.access.Lock()
	defer c.access.Unlock()
	return cloneSavedBinary(c.sub)
}

func (c *memorySubscriptionCache) setFail(fail bool) {
	c.access.Lock()
	c.fail = fail
	c.access.Unlock()
}

func (c *memorySubscriptionCache) SaveSubscription(_ string, sub *adapter.SavedBinary) error {
	c.access.Lock()
	defer c.access.Unlock()
	if c.fail {
		return errors.New("cachefile write failed")
	}
	c.saves++
	c.sub = cloneSavedBinary(sub)
	return nil
}

func (c *memorySubscriptionCache) snapshot() (*adapter.SavedBinary, int) {
	c.access.Lock()
	defer c.access.Unlock()
	return cloneSavedBinary(c.sub), c.saves
}

// TestAFailingUnconditionalPendingRetryLeavesPathCacheAndMetadataUntouched pins that a
// still-failing pending retry writes nothing, even though the pending request now asks for the
// body unconditionally and carries fresh metadata. With a path cache and no cachefile record it
// must leave the old cache bytes/mtime, subscriptionInfo, lastUpdated and ETag exactly where the
// last successful apply left them; only a successful retry stores the recovered document.
func TestAFailingUnconditionalPendingRetryLeavesPathCacheAndMetadataUntouched(t *testing.T) {
	const (
		oldInfo   = "upload=1; download=2; total=3; expire=4"
		newInfo   = "upload=10; download=20; total=30; expire=40"
		retryInfo = "upload=100; download=200; total=300; expire=400"
	)
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`, info: oldInfo}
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
	cachedBefore, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	require.Contains(t, string(cachedBefore), `"Revision":1`)
	statBefore, err := os.Stat(cachePath)
	require.NoError(t, err)
	updatedBefore := fixture.provider.UpdatedAt()
	infoBefore := fixture.provider.SubscriptionInfo()
	require.Equal(t, int64(3), infoBefore.Total)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)

	// A 200 v2 partially fails: nothing advances the cache, metadata or validator.
	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	subscription.setInfo(newInfo)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.Same(t, front1, fixture.published(t, "p/front"))
	cachedAfterFailure, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, string(cachedBefore), string(cachedAfterFailure))
	require.Equal(t, updatedBefore, fixture.provider.UpdatedAt())
	require.Equal(t, infoBefore, fixture.provider.SubscriptionInfo())
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)

	// The next refresh is the unconditional pending request (no If-None-Match). The server
	// returns the v2 body with NEW metadata while the fault is still present. The retry fails,
	// so none of the response bookkeeping may be stored.
	subscription.set(dependencyRefreshDocument(2), `"v1"`)
	subscription.setInfo(retryInfo)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	cachedAfterRetry, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, string(cachedBefore), string(cachedAfterRetry), "a failing pending retry must not rewrite the path cache")
	statAfterRetry, err := os.Stat(cachePath)
	require.NoError(t, err)
	require.Equal(t, statBefore.ModTime(), statAfterRetry.ModTime(), "the path cache mtime must not move on a failed retry")
	require.Equal(t, updatedBefore, fixture.provider.UpdatedAt(), "lastUpdated must not move on a failed pending retry")
	require.Equal(t, infoBefore, fixture.provider.SubscriptionInfo(), "the response subscription info must not be adopted on a failed retry")
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Same(t, front1, fixture.published(t, "p/front"))

	// Fault cleared: the next unconditional refresh retries successfully and only then stores
	// document/cache/info.
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	requests, seen := subscription.requestLog()
	require.Equal(t, 4, requests)
	require.Equal(t, []string{"", `"v1"`, "", ""}, seen,
		"both pending requests omit If-None-Match; the second one is the successful one")
	require.False(t, fixture.provider.pendingRecovery)
	require.NotSame(t, front1, fixture.published(t, "p/front"))
	cachedAfterRecovery, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	require.NotEqual(t, string(cachedBefore), string(cachedAfterRecovery))
	require.Contains(t, string(cachedAfterRecovery), `"Revision":2`)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Equal(t, int64(300), fixture.provider.SubscriptionInfo().Total)
	require.True(t, fixture.provider.UpdatedAt().After(updatedBefore))
}

// TestAFailingUnconditionalPendingRetryLeavesTheCacheFileRecordUntouched is the cachefile-record
// variant, both with and without a path cache. A failing pending retry must not save the record
// at all (no new LastUpdated, no content rewrite), and a successful unconditional retry must
// replace it with the recovered document and the validator from that response.
func TestAFailingUnconditionalPendingRetryLeavesTheCacheFileRecordUntouched(t *testing.T) {
	for _, withPath := range []bool{false, true} {
		name := "cachefile-only"
		if withPath {
			name = "path-and-cachefile"
		}
		t.Run(name, func(t *testing.T) {
			const (
				oldInfo   = "upload=1; download=2; total=3; expire=4"
				newInfo   = "upload=10; download=20; total=30; expire=40"
				retryInfo = "upload=100; download=200; total=300; expire=400"
			)
			subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`, info: oldInfo}
			server := httptest.NewServer(http.HandlerFunc(subscription.handler))
			t.Cleanup(server.Close)
			fixture := newDependencyRefreshFixture(t, server.URL)
			fixture.provider.httpClient = server.Client()
			cache := &memorySubscriptionCache{}
			fixture.provider.cacheFile = cache
			var cachePath string
			if withPath {
				cachePath = filepath.Join(t.TempDir(), "provider.json")
				fixture.provider.path = cachePath
			}

			report, err := fixture.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusCommitted, report.Status)
			front1 := fixture.published(t, "p/front")
			recordBefore, savesBefore := cache.snapshot()
			require.NotNil(t, recordBefore)
			require.Equal(t, 1, savesBefore)
			require.Equal(t, `"v1"`, recordBefore.LastEtag)
			require.Equal(t, fixture.provider.urlHash[:], recordBefore.URLHash)
			var pathBefore []byte
			if withPath {
				pathBefore, err = os.ReadFile(cachePath)
				require.NoError(t, err)
				require.Contains(t, string(pathBefore), `"Revision":1`)
			} else {
				require.Contains(t, string(recordBefore.Content), `"Revision":1`)
			}
			updatedBefore := fixture.provider.UpdatedAt()
			infoBefore := fixture.provider.SubscriptionInfo()

			subscription.set(dependencyRefreshDocument(2), `"v2"`)
			subscription.setInfo(newInfo)
			fixture.setFrontFail(true)
			_, err = fixture.provider.UpdateWithReport()
			require.ErrorContains(t, err, "front revision failed to build")
			require.True(t, fixture.provider.pendingRecovery)

			// Unconditional retry, still failing: record, save count, path bytes and metadata all
			// stay where the last successful document left them.
			subscription.set(dependencyRefreshDocument(2), `"v1"`)
			subscription.setInfo(retryInfo)
			report, err = fixture.provider.UpdateWithReport()
			require.ErrorContains(t, err, "front revision failed to build")
			require.Equal(t, ApplyStatusPartial, report.Status)
			require.True(t, fixture.provider.pendingRecovery)
			recordAfter, savesAfter := cache.snapshot()
			require.Equal(t, savesBefore, savesAfter, "a failing retry must not save the cachefile record")
			require.Equal(t, recordBefore, recordAfter)
			require.Equal(t, updatedBefore, fixture.provider.UpdatedAt())
			require.Equal(t, infoBefore, fixture.provider.SubscriptionInfo())
			require.Equal(t, `"v1"`, fixture.provider.lastEtag)
			if withPath {
				pathAfter, readErr := os.ReadFile(cachePath)
				require.NoError(t, readErr)
				require.Equal(t, string(pathBefore), string(pathAfter))
			}

			fixture.setFrontFail(false)
			report, err = fixture.provider.UpdateWithReport()
			require.NoError(t, err)
			require.Equal(t, ApplyStatusCommitted, report.Status)
			require.True(t, report.Downloaded)
			require.False(t, fixture.provider.pendingRecovery)
			require.NotSame(t, front1, fixture.published(t, "p/front"))
			requests, seen := subscription.requestLog()
			require.Equal(t, 4, requests)
			require.Equal(t, []string{"", `"v1"`, "", ""}, seen)
			recordRecovered, savesRecovered := cache.snapshot()
			require.Equal(t, savesBefore+1, savesRecovered)
			require.Equal(t, `"v1"`, recordRecovered.LastEtag)
			require.NotEqual(t, recordBefore.LastUpdated, recordRecovered.LastUpdated)
			if withPath {
				pathRecovered, readErr := os.ReadFile(cachePath)
				require.NoError(t, readErr)
				require.Contains(t, string(pathRecovered), `"Revision":2`)
			} else {
				require.Contains(t, string(recordRecovered.Content), `"Revision":2`)
			}
			require.Equal(t, int64(300), fixture.provider.SubscriptionInfo().Total)
		})
	}
}

// TestAFailingUnconditionalPendingRetryDoesNotCreateAMissingPathCache covers a provider that has
// never completed an apply: the first document is partially applied and no path cache exists.
// Both a repeated failing unconditional refresh and an anomalous 304 to that unconditional request
// must leave the file absent and the metadata at its zero value; once the fault clears, the next
// unconditional refresh creates the cache and stores the ETag from that response.
func TestAFailingUnconditionalPendingRetryDoesNotCreateAMissingPathCache(t *testing.T) {
	subscription := &conditionalSubscription{
		document: dependencyRefreshDocument(1),
		etag:     `"v1"`,
		info:     "upload=1; download=2; total=3; expire=4",
	}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)
	fixture := newDependencyRefreshFixture(t, server.URL)
	fixture.provider.httpClient = server.Client()
	cachePath := filepath.Join(t.TempDir(), "provider.json")
	fixture.provider.path = cachePath
	fixture.setFrontFail(true)

	// The first document is only partially applied: no cache file and no ETag were ever stored.
	report, err := fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.NoFileExists(t, cachePath)
	require.Empty(t, fixture.provider.lastEtag)
	require.True(t, fixture.provider.UpdatedAt().IsZero())
	require.Equal(t, adapter.SubscriptionInfo{}, fixture.provider.SubscriptionInfo())

	// A repeated unconditional refresh whose retry still fails writes nothing either.
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, report.Downloaded)
	require.True(t, fixture.provider.pendingRecovery)
	require.NoFileExists(t, cachePath, "a failing retry must not create a cache file that never existed")
	require.Empty(t, fixture.provider.lastEtag)
	require.True(t, fixture.provider.UpdatedAt().IsZero())
	require.Equal(t, adapter.SubscriptionInfo{}, fixture.provider.SubscriptionInfo())

	// An anomalous 304 answer to the unconditional request is refused without writing anything.
	subscription.setAlways304(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "304 Not Modified for an unconditional request")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusUnknown, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.NoFileExists(t, cachePath, "an anomalous 304 must not create a cache file that never existed")
	require.Empty(t, fixture.provider.lastEtag)
	require.True(t, fixture.provider.UpdatedAt().IsZero())
	require.Equal(t, adapter.SubscriptionInfo{}, fixture.provider.SubscriptionInfo())

	// Cleared fault and a normal server: the unconditional refresh recovers and creates the cache.
	subscription.setAlways304(false)
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	require.False(t, fixture.provider.pendingRecovery)
	cached, readErr := os.ReadFile(cachePath)
	require.NoError(t, readErr)
	require.Contains(t, string(cached), `"Revision":1`)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Equal(t, int64(3), fixture.provider.SubscriptionInfo().Total)
}

// TestPendingAnomalous304IsRefusedWithoutWrites: a server that answers 304 to the unconditional
// pending request must not be treated as "unchanged" or as a trigger to replay lastOutOpts.
// Nothing - live objects, path cache bytes/mtime, subscription info, lastUpdated or ETag - may
// move, and the pending retry stays armed for the next refresh.
func TestPendingAnomalous304IsRefusedWithoutWrites(t *testing.T) {
	const (
		oldInfo   = "upload=1; download=2; total=3; expire=4"
		newInfo   = "upload=10; download=20; total=30; expire=40"
		retryInfo = "upload=100; download=200; total=300; expire=400"
	)
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`, info: oldInfo}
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
	cachedBefore, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	statBefore, err := os.Stat(cachePath)
	require.NoError(t, err)
	updatedBefore := fixture.provider.UpdatedAt()
	infoBefore := fixture.provider.SubscriptionInfo()

	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	subscription.setInfo(newInfo)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	entry2 := fixture.published(t, "p/entry")
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)

	// The server answers 304 to the next, unconditional pending request. It carries new metadata
	// and an ETag; none of it may be adopted, and lastOutOpts must not be replayed as a body.
	subscription.setInfo(retryInfo)
	subscription.setAlways304(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "304 Not Modified for an unconditional request")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusUnknown, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	cachedAfter304, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, string(cachedBefore), string(cachedAfter304))
	statAfter304, err := os.Stat(cachePath)
	require.NoError(t, err)
	require.Equal(t, statBefore.ModTime(), statAfter304.ModTime())
	require.Equal(t, updatedBefore, fixture.provider.UpdatedAt())
	require.Equal(t, infoBefore, fixture.provider.SubscriptionInfo())
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Same(t, entry2, fixture.published(t, "p/entry"))
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, 2, fixture.attemptsFor("p/entry"))
	require.Equal(t, 2, fixture.attemptsFor("p/front"))
	requests, seen := subscription.requestLog()
	require.Equal(t, 3, requests)
	require.Equal(t, []string{"", `"v1"`, ""}, seen,
		"the anomalous 304 must have been the answer to an unconditional request")

	// A normal server/document afterwards still recovers on the next unconditional refresh.
	subscription.setAlways304(false)
	subscription.setInfo(newInfo)
	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	require.False(t, fixture.provider.pendingRecovery)
	require.NotSame(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, `"v2"`, fixture.provider.lastEtag)
}

// TestPendingUnconditionalRequestFollowsARedirectAndStoresTheFinalResponseValidator: after a
// pending apply the unconditional GET may be redirected. Neither request may carry the old
// validator, and the body plus ETag stored must be the final response's own pair.
func TestPendingUnconditionalRequestFollowsARedirectAndStoresTheFinalResponseValidator(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)

	var targetAccess sync.Mutex
	var targetSeen []string
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		targetAccess.Lock()
		targetSeen = append(targetSeen, request.Header.Get("If-None-Match"))
		targetAccess.Unlock()
		writer.Header().Set("Etag", `"v2-redirected"`)
		_, _ = writer.Write([]byte(dependencyRefreshDocument(2)))
	}))
	t.Cleanup(target.Close)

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

	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.Same(t, front1, fixture.published(t, "p/front"))

	subscription.setRedirect(target.URL + "/subscription")
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	require.False(t, fixture.provider.pendingRecovery)
	require.NotSame(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, `"v2-redirected"`, fixture.provider.lastEtag, "the validator must come from the final response")
	cachedAfter, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Contains(t, cachedAfter, `"Revision":2`)

	requests, seen := subscription.requestLog()
	require.Equal(t, 3, requests)
	require.Equal(t, []string{"", `"v1"`, ""}, seen)
	targetAccess.Lock()
	redirected := append([]string(nil), targetSeen...)
	targetAccess.Unlock()
	require.Equal(t, []string{""}, redirected, "the old validator must not be forwarded to the redirect target")

	// Restore the ordinary origin and validator: the next request is a genuine conditional 304.
	subscription.setRedirect("")
	subscription.set(dependencyRefreshDocument(2), `"v2-redirected"`)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, report.Status)
	require.False(t, report.Downloaded)
	requests, seen = subscription.requestLog()
	require.Equal(t, 4, requests)
	require.Equal(t, `"v2-redirected"`, seen[3])
}

// TestPendingUnconditionalRequestRefusesA304FromARedirectTarget: a redirect is followed, but a
// 304 from the final target is still an invalid answer to the unconditional pending request. It
// must leave the state untouched and the pending retry armed.
func TestPendingUnconditionalRequestRefusesA304FromARedirectTarget(t *testing.T) {
	subscription := &conditionalSubscription{document: dependencyRefreshDocument(1), etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(subscription.handler))
	t.Cleanup(server.Close)

	var targetAccess sync.Mutex
	var targetSeen []string
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		targetAccess.Lock()
		targetSeen = append(targetSeen, request.Header.Get("If-None-Match"))
		targetAccess.Unlock()
		writer.Header().Set("Etag", `"v1"`)
		writer.WriteHeader(http.StatusNotModified)
	}))
	t.Cleanup(target.Close)

	fixture := newDependencyRefreshFixture(t, server.URL)
	fixture.provider.httpClient = server.Client()
	cachePath := filepath.Join(t.TempDir(), "provider.json")
	fixture.provider.path = cachePath

	report, err := fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	front1 := fixture.published(t, "p/front")
	cachedBefore, err := readCacheFile(cachePath)
	require.NoError(t, err)

	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	fixture.setFrontFail(true)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "front revision failed to build")
	require.True(t, fixture.provider.pendingRecovery)

	subscription.setRedirect(target.URL + "/subscription")
	fixture.setFrontFail(false)
	report, err = fixture.provider.UpdateWithReport()
	require.ErrorContains(t, err, "304 Not Modified for an unconditional request")
	require.Equal(t, ApplyStatusUnknown, report.Status)
	require.True(t, fixture.provider.pendingRecovery)
	require.Equal(t, `"v1"`, fixture.provider.lastEtag)
	require.Same(t, front1, fixture.published(t, "p/front"))
	require.Equal(t, 2, fixture.attemptsFor("p/front"))
	cachedAfter, err := readCacheFile(cachePath)
	require.NoError(t, err)
	require.Equal(t, cachedBefore, cachedAfter)

	targetAccess.Lock()
	redirected := append([]string(nil), targetSeen...)
	targetAccess.Unlock()
	require.Equal(t, []string{""}, redirected)
	requests, seen := subscription.requestLog()
	require.Equal(t, 3, requests)
	require.Equal(t, []string{"", `"v1"`, ""}, seen)

	// Recovery is still possible once the server behaves: the next unconditional request wins.
	subscription.setRedirect("")
	subscription.set(dependencyRefreshDocument(2), `"v2"`)
	report, err = fixture.provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	require.False(t, fixture.provider.pendingRecovery)
	require.NotSame(t, front1, fixture.published(t, "p/front"))
}
