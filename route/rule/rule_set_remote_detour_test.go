package rule

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// The download transport a `download_detour` produces, and the retry after it times out.
//
// # What the ledger row is about
//
// g9-stqmh/MH07 names two things a remote rule-set download has to survive when the detour is a URL-test
// group: the group may be in the middle of its first round with no measurement yet, and the answer may
// come back late enough that the download has to be retried. The ledger's acceptance says "the group has
// no measurement, the download is not held up; after the timeout a retry succeeds".
//
// # What this file can assert, and why it is split where it is
//
// The "no measurement" half is decided in two places this package owns:
//
//	the empty-direct refusal   `download_detour` asks for `DisableEmptyDirectCheck`, so a detour that has
//	                           not answered yet is not refused before it is tried. Without that flag a
//	                           detour to a direct outbound with nothing measured is rejected at init.
//	the 5-minute bound         `remoteRuleSetHTTPTimeout` is what turns "the answer is late" into a failed
//	                           attempt that can be retried, instead of a download that hangs forever.
//
// What this file does NOT assert is that a URL-test group's own DialContext returns promptly while its
// first round is running: that is `protocol/group`'s property and testing it here would be testing a
// double. It is named so the split is on the record rather than implied.

// recordingTransport is an HTTPTransport that records the options it was resolved with and answers with a
// round tripper the test can steer.
type recordingTransport struct {
	roundTrip http.RoundTripper
}

func (t *recordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return t.roundTrip.RoundTrip(request)
}

func (t *recordingTransport) CloseIdleConnections() {}
func (t *recordingTransport) Reset()                {}

// recordingClientManager answers ResolveTransport, records what it was asked for, and hands back a
// transport whose dial goes to the test server.
type recordingClientManager struct {
	resolved []option.HTTPClientOptions
	inner    http.RoundTripper
}

func (m *recordingClientManager) ResolveTransport(_ context.Context, _ logger.ContextLogger,
	options option.HTTPClientOptions) (adapter.HTTPTransport, error) {
	m.resolved = append(m.resolved, options)
	return &recordingTransport{roundTrip: m.inner}, nil
}

func (m *recordingClientManager) DefaultTransport() adapter.HTTPTransport { return nil }
func (m *recordingClientManager) ResetNetwork()                           {}

func detourContext(t *testing.T, manager adapter.HTTPClientManager) context.Context {
	t.Helper()
	ctx := ruleSetArtifactContext(t)
	service.MustRegister[adapter.HTTPClientManager](ctx, manager)
	return ctx
}

func newDetourRuleSet(t *testing.T, ctx context.Context, sourceURL string, remote option.RemoteRuleSet) *RemoteRuleSet {
	t.Helper()
	ruleSet, err := NewRemoteRuleSet(ctx, log.NewNOPFactory().Logger(), "detour", option.RuleSet{
		Type:          constant.RuleSetTypeRemote,
		Format:        constant.RuleSetFormatBinary,
		RemoteOptions: remote,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ruleSet.Close() })
	_ = sourceURL
	return ruleSet
}

// TestADownloadDetourAsksForTheTransportThatDoesNotRefuseAnUnmeasuredGroup pins the resolution options.
func TestADownloadDetourAsksForTheTransportThatDoesNotRefuseAnUnmeasuredGroup(t *testing.T) {
	manager := &recordingClientManager{inner: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("not used")
	})}
	ctx := detourContext(t, manager)
	ruleSet := newDetourRuleSet(t, ctx, "https://example.invalid/rules.rs", option.RemoteRuleSet{
		URL:            "https://example.invalid/rules.rs",
		DownloadDetour: "probe-group",
	})
	transport, err := ruleSet.resolveTransport()
	require.NoError(t, err, "a detour with no http_client must resolve")
	require.NotNil(t, transport)
	require.Len(t, manager.resolved, 1, "exactly one resolution: the detour's own")
	resolved := manager.resolved[0]
	require.Equal(t, "probe-group", resolved.DialerOptions.Detour,
		"the transport must be built for the configured detour")
	require.True(t, resolved.DisableEmptyDirectCheck,
		"the detour transport must not refuse an outbound that has not measured anything yet: that flag "+
			"is what keeps a probing URL-test group from blocking the download")
}

// TestAnHTTPClientAndADownloadDetourTogetherAreRefused pins the conflict the same function declares.
func TestAnHTTPClientAndADownloadDetourTogetherAreRefused(t *testing.T) {
	manager := &recordingClientManager{}
	ctx := detourContext(t, manager)
	empty := option.HTTPClientOptions{}
	ruleSet := newDetourRuleSet(t, ctx, "https://example.invalid/rules.rs", option.RemoteRuleSet{
		URL:            "https://example.invalid/rules.rs",
		DownloadDetour: "probe-group",
		HTTPClient:     &empty,
	})
	// An empty http_client is not a conflict - it is the shape every generated configuration has.
	_, err := ruleSet.resolveTransport()
	require.NoError(t, err, "an empty http_client must not conflict with the deprecated detour field")

	nonEmpty := option.HTTPClientOptions{}
	nonEmpty.DisableEmptyDirectCheck = false
	nonEmpty.DialerOptions.Detour = "another"
	ruleSet = newDetourRuleSet(t, ctx, "https://example.invalid/rules.rs", option.RemoteRuleSet{
		URL:            "https://example.invalid/rules.rs",
		DownloadDetour: "probe-group",
		HTTPClient:     &nonEmpty,
	})
	_, err = ruleSet.resolveTransport()
	require.Error(t, err, "a real http_client and a detour together must be refused, not silently preferred")
	require.Contains(t, err.Error(), "download_detour")
}

// TestTheDownloadClientCarriesTheFiveMinuteBound pins the value that makes a late answer retryable.
func TestTheDownloadClientCarriesTheFiveMinuteBound(t *testing.T) {
	require.Equal(t, 5*time.Minute, remoteRuleSetHTTPTimeout,
		"the bound is what turns a stalled answer into a failed attempt; a nil or zero timeout would make "+
			"the retry the ledger asks for impossible to reach")
}

// TestASTalledDownloadFailsAndARetrySucceeds is the retry half, end to end over a real HTTP server.
func TestASTalledDownloadFailsAndARetrySucceeds(t *testing.T) {
	payload := writeRuleSetPayload(t, "10.0.0.0/8")
	var stall atomicBool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if stall.Get() {
			// Longer than the client's own deadline in this test, so the attempt fails rather than waits.
			select {
			case <-request.Context().Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		writer.Header().Set("Content-Type", "application/octet-stream")
		_, _ = writer.Write(payload)
	}))
	t.Cleanup(server.Close)

	ctx := ruleSetArtifactContext(t)
	ruleSet := newStoredRemoteRuleSet(t, ctx, server.URL, "stall")
	ruleSet.httpClient = &http.Client{Transport: server.Client().Transport, Timeout: 300 * time.Millisecond}

	stall.Set(true)
	err := ruleSet.fetch(ctx, true)
	require.Error(t, err, "an answer later than the deadline must fail the attempt: otherwise nothing retries")

	stall.Set(false)
	require.NoError(t, ruleSet.fetch(ctx, true), "the retry after the timeout must succeed")
	require.True(t, remoteRuleSetMatches(t, ruleSet, "10.1.2.3"), "the retry's bytes are the live rules")
}

// --- small helpers, so the test bodies stay about the behaviour ---

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

type atomicBool struct {
	value bool
	lock  chan struct{}
}

func (b *atomicBool) Set(value bool) {
	if b.lock == nil {
		b.lock = make(chan struct{}, 1)
	}
	b.lock <- struct{}{}
	b.value = value
	<-b.lock
}

func (b *atomicBool) Get() bool {
	if b.lock == nil {
		b.lock = make(chan struct{}, 1)
	}
	b.lock <- struct{}{}
	value := b.value
	<-b.lock
	return value
}
