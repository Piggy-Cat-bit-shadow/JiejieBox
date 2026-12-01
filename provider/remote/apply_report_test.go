package remote

// C03 — the application report from the real refresh path.
//
// Each case drives the production fetch and reads the report it recorded, and then checks the
// report's claims against what is actually published: a report is only worth having if its
// per-tag lists agree with the provider's real members.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func serveDocument(t *testing.T, document *string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(*document))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestReportCommitsANewDocument(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "test", "tag": "hk"}]}`
	server := serveDocument(t, &document)
	provider, _ := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()

	report, err := provider.UpdateWithReport()
	require.NoError(t, err)
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	require.True(t, report.Downloaded)
	require.EqualValues(t, 1, report.RequestedRevision)
	require.EqualValues(t, 1, report.AppliedRevision)
	require.Equal(t, []string{"p/hk"}, report.AppliedTags)
	require.Empty(t, report.PendingTags)
	require.False(t, report.GroupRejected)
	require.False(t, report.RestartRequired)
	require.Empty(t, report.AncillaryError)
	// The report's claim agrees with what is actually published.
	require.Equal(t, providerTagsOf(provider), report.AppliedTags)
}

func TestReportMarksAnUnchangedDocument(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "test", "tag": "hk"}]}`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if requests.Add(1) > 1 && request.Header.Get("If-None-Match") != "" {
			writer.WriteHeader(http.StatusNotModified)
			return
		}
		writer.Header().Set("Etag", `"v1"`)
		_, _ = writer.Write([]byte(document))
	}))
	t.Cleanup(server.Close)
	provider, _ := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()

	first, err := provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusCommitted, first.Status)
	require.EqualValues(t, 1, first.AppliedRevision)

	second, err := provider.UpdateWithReport()
	require.NoError(t, err)
	require.Equal(t, ApplyStatusUnchanged, second.Status)
	require.False(t, second.Downloaded, "a 304 is unchanged, not downloaded")
	require.EqualValues(t, 2, second.RequestedRevision, "the attempt is counted")
	require.EqualValues(t, 1, second.AppliedRevision, "an unchanged refresh applies no new revision")
	require.Equal(t, []string{"p/hk"}, providerTagsOf(provider), "the published set is untouched")
}

func TestReportIsPartialWhenAGroupRefusesTheDocument(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "test", "tag": "hk"}]}`
	server := serveDocument(t, &document)
	provider, _ := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()
	provider.RegisterCallback(func(string) error { return errors.New("group refused the membership") })

	report, err := provider.UpdateWithReport()
	require.Error(t, err)
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.True(t, report.GroupRejected)
	require.True(t, report.RestartRequired,
		"a refused membership is not fixed by a retry, and the report must say so")
	require.Equal(t, []string{"p/hk"}, report.AppliedTags, "the nodes are installed even though the group refused")
	require.Equal(t, []string{"p/hk"}, providerTagsOf(provider))
	require.NotEmpty(t, report.Diagnostics)
}

func TestReportNamesPendingMembersWhenANodeCannotBeBuilt(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "test", "tag": "hk"}, {"type": "unbuildable", "tag": "bad"}]}`
	server := serveDocument(t, &document)
	provider, _ := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()

	// Register a node type whose construction fails, through the same registry the decoder uses.
	registry, isRegistry := service.FromContext[option.OutboundOptionsRegistry](provider.ctx).(*outbound.Registry)
	require.True(t, isRegistry)
	outbound.Register[option.StubOptions](registry, "unbuildable", func(context.Context, adapter.Router, log.ContextLogger, string, option.StubOptions) (adapter.Outbound, error) {
		return nil, errors.New("cannot construct this node")
	})

	report, err := provider.UpdateWithReport()
	require.Error(t, err)
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusPartial, report.Status)
	require.Equal(t, []string{"p/hk"}, report.AppliedTags)
	require.Equal(t, []string{"p/bad"}, report.PendingTags,
		"a member the document asked for that is not published must be named, not counted")
	require.Equal(t, []string{"p/hk"}, providerTagsOf(provider))
	require.NotEmpty(t, report.Diagnostics)
}

func TestReportExpressesAPostPublishCacheFailureSeparately(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "test", "tag": "hk"}]}`
	server := serveDocument(t, &document)
	provider, _ := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()

	// The cache path's parent is a FILE, so the directory cannot be created and the cache write
	// fails AFTER the nodes are published. That is the ancillary case: live update, failed cache.
	file, err := os.CreateTemp(t.TempDir(), "blocker")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	provider.path = file.Name() + "/cache.json"

	report, updateErr := provider.UpdateWithReport()
	require.Error(t, updateErr, "the old error contract still reports the failure")
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusCommitted, report.Status,
		"the nodes are live, so the attempt is not a failed apply")
	require.NotEmpty(t, report.AncillaryError, "the cache failure must be expressed separately")
	require.Equal(t, []string{"p/hk"}, report.AppliedTags)
	require.Equal(t, []string{"p/hk"}, providerTagsOf(provider))
}

func TestUpdateStillReturnsOnlyTheError(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "test", "tag": "hk"}]}`
	server := serveDocument(t, &document)
	provider, _ := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()

	require.NoError(t, provider.Update())
	report := provider.LastApplyReport()
	require.NotNil(t, report)
	require.Equal(t, ApplyStatusCommitted, report.Status)
	// The returned report is a copy: mutating it cannot change what the provider recorded.
	report.Status = ApplyStatusUnknown
	require.Equal(t, ApplyStatusCommitted, provider.LastApplyReport().Status)
}

// dialableTestNode is a node type this test can both build and DIAL, so "the previous nodes are still
// serving" is asserted as "they still hand out a connection" rather than as "they were not replaced".
// Its Start registers a cleanup, exactly like a real outbound, so a retirement would show up as
// closes=1 and as net.ErrClosed from DialContext.
type dialableTestNode struct {
	outbound.Adapter
	closes atomic.Int32
}

func (n *dialableTestNode) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(func() error {
			n.closes.Add(1)
			return nil
		})
	}
	return nil
}

func (n *dialableTestNode) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	if n.closes.Load() != 0 {
		return nil, net.ErrClosed
	}
	client, server := net.Pipe()
	go func() {
		// Drain until the caller closes, so the pipe holds no goroutine past the test.
		_, _ = io.Copy(io.Discard, server)
		_ = server.Close()
	}()
	return client, nil
}

func (*dialableTestNode) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("unsupported")
}

// TestReportRefusesAnApplyThatWouldEmptyTheProvider is the sibling of
// TestReportNamesPendingMembersWhenANodeCannotBeBuilt: that one has at least one buildable node, this
// one has none.
//
// The defect it pins: the removal phase runs with the NEW document's tags as its keep-set, so a
// document whose nodes are all unbuildable - and which renames them, the ordinary shape when an
// airport puts region or load in the tag - used to unlink and close every node the previous document
// had published. The provider went from N serving nodes to zero while the report said `unknown`, i.e.
// "the document was not applied at all", which is what a download failure says.
func TestReportRefusesAnApplyThatWouldEmptyTheProvider(t *testing.T) {
	t.Parallel()
	document := `{"outbounds": [{"type": "dialable-node", "tag": "a"}, {"type": "dialable-node", "tag": "b"}, {"type": "dialable-node", "tag": "c"}]}`
	server := serveDocument(t, &document)
	provider, manager := newRemoteHarness(t, server.URL)
	provider.httpClient = server.Client()

	registry, isRegistry := service.FromContext[option.OutboundOptionsRegistry](provider.ctx).(*outbound.Registry)
	require.True(t, isRegistry)
	outbound.Register[option.StubOptions](registry, "dialable-node", func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, _ option.StubOptions) (adapter.Outbound, error) {
		return &dialableTestNode{Adapter: outbound.NewAdapter("dialable-node", tag, []string{"tcp"}, nil)}, nil
	})
	outbound.Register[option.StubOptions](registry, "never-builds", func(context.Context, adapter.Router, log.ContextLogger, string, option.StubOptions) (adapter.Outbound, error) {
		return nil, errors.New("cannot construct this node")
	})

	require.NoError(t, provider.fetch(context.Background(), true))
	require.Equal(t, []string{"p/a", "p/b", "p/c"}, providerTagsOf(provider))
	before := make(map[string]adapter.Outbound)
	for _, node := range provider.Outbounds() {
		before[node.Tag()] = node
	}
	require.Len(t, before, 3)
	firstReport := provider.LastApplyReport()
	require.NotNil(t, firstReport)
	require.EqualValues(t, 1, firstReport.AppliedRevision)

	served, found := provider.Outbound("p/a")
	require.True(t, found)
	servedConn, err := served.DialContext(context.Background(), "tcp", M.Socksaddr{})
	require.NoError(t, err, "the first document's node is dialable")
	require.NoError(t, servedConn.Close())

	// A well-formed document that renames every node, none of which this build can construct.
	document = `{"outbounds": [{"type": "never-builds", "tag": "x"}, {"type": "never-builds", "tag": "y"}, {"type": "never-builds", "tag": "z"}]}`
	report, updateErr := provider.UpdateWithReport()
	require.Error(t, updateErr, "the refusal is a failure, not a silent success")
	require.NotNil(t, report)

	// 1. The previous set is untouched: same objects, still published, still addressable, still dialable.
	require.Equal(t, []string{"p/a", "p/b", "p/c"}, providerTagsOf(provider),
		"an apply that publishes nothing must not remove the nodes that are serving")
	for _, tag := range []string{"p/a", "p/b", "p/c"} {
		published, stillPublished := provider.Outbound(tag)
		require.True(t, stillPublished, "%s must still be published by the provider", tag)
		require.Same(t, before[tag], published, "%s must still be the object that was serving", tag)
		live, stillThere := manager.Outbound(tag)
		require.True(t, stillThere, "%s must still be in the outbound manager", tag)
		require.Same(t, before[tag], live)
	}
	stillServing, found := provider.Outbound("p/a")
	require.True(t, found)
	keptConn, err := stillServing.DialContext(context.Background(), "tcp", M.Socksaddr{})
	require.NoError(t, err, "a node the refused apply left in service must still dial")
	require.NoError(t, keptConn.Close())
	require.Zero(t, stillServing.(*dialableTestNode).closes.Load(),
		"a node the refused apply left in service must not have been closed")

	// 2. The report says "refused, nothing published, the old set is what is serving".
	require.NotEqual(t, ApplyStatusUnknown, report.Status,
		"a refusal that was a decision is not 'the document was never applied'")
	require.Equal(t, ApplyStatusFailed, report.Status)
	require.Empty(t, report.AppliedTags, "no node of this document was published")
	require.Equal(t, []string{"p/x", "p/y", "p/z"}, report.PendingTags,
		"every node the document asked for is pending")
	require.Equal(t, []string{"p/a", "p/b", "p/c"}, report.RetainedTags,
		"the nodes still in service are named, so a consumer can see the old set is intact")
	require.Contains(t, strings.Join(report.Diagnostics, "\n"), "refusing to publish an empty node set")
	require.EqualValues(t, 2, report.RequestedRevision)
	require.EqualValues(t, 1, report.AppliedRevision,
		"an apply that installed nothing must not advance the applied revision")
}
