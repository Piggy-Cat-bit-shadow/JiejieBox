package route

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"

	"github.com/stretchr/testify/require"
)

// These tests drive the production routing entry: NewRouter -> Initialize with a real rule-set
// reference -> the four Start stages -> PreMatch. The rule-set is a real RemoteRuleSet, updated
// through its real HTTP refresh and commitGeneration callback path. They pin the CAP fix that
// separates an up-front lookup request from the process facts actually observed while matching a
// particular rule-set snapshot.

const processSearchSnapshotTag = "process-search-snapshot"

func processSearchSnapshotCIDRRule() option.DefaultHeadlessRule {
	return option.DefaultHeadlessRule{
		IPCIDR: badoption.Listable[*badoption.Prefixable]{
			common.Ptr(badoption.Prefixable(netip.MustParsePrefix("93.184.216.0/24"))),
		},
	}
}

func processSearchSnapshotProcessRule() option.DefaultHeadlessRule {
	rule := processSearchSnapshotCIDRRule()
	rule.ProcessName = badoption.Listable[string]{"curl"}
	return rule
}

func processSearchSnapshotPayload(t *testing.T, rules ...option.DefaultHeadlessRule) []byte {
	t.Helper()
	headlessRules := make([]option.HeadlessRule, len(rules))
	for index, rule := range rules {
		headlessRules[index] = option.HeadlessRule{
			Type:           C.RuleTypeDefault,
			DefaultOptions: rule,
		}
	}
	var payload bytes.Buffer
	require.NoError(t, srs.Write(&payload, option.PlainRuleSet{Rules: headlessRules}, C.RuleSetVersionCurrent))
	return append([]byte(nil), payload.Bytes()...)
}

// processSearchSnapshotTransport is a mutable HTTP transport for the real RemoteRuleSet refresh.
// Reading the payload copies its bytes while holding the lock, so changing it between refreshes is
// race-free.
type processSearchSnapshotTransport struct {
	mu      sync.RWMutex
	payload []byte
	hits    atomic.Int32
}

func (t *processSearchSnapshotTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	t.hits.Add(1)
	t.mu.RLock()
	payload := append([]byte(nil), t.payload...)
	t.mu.RUnlock()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(payload)),
	}, nil
}

func (t *processSearchSnapshotTransport) CloseIdleConnections() {}
func (t *processSearchSnapshotTransport) Reset()                {}

func (t *processSearchSnapshotTransport) setPayload(payload []byte) {
	t.mu.Lock()
	t.payload = append([]byte(nil), payload...)
	t.mu.Unlock()
}

// processSearchSnapshotUpdateGate is registered on the rule-set BEFORE Router.Start registers its
// own callback. Rule-set commits swap rules/metadata first and call callbacks afterwards, so a gate
// held here puts a real flow in the publish->callback and removal->callback windows.
type processSearchSnapshotUpdateGate struct {
	mu          sync.Mutex
	wantProcess bool
	entered     chan struct{}
	release     chan struct{}
}

func (g *processSearchSnapshotUpdateGate) arm(wantProcess bool) (entered <-chan struct{}, release chan struct{}) {
	enteredCh := make(chan struct{})
	releaseCh := make(chan struct{}, 1)
	g.mu.Lock()
	if g.entered != nil {
		g.mu.Unlock()
		panic("process-search snapshot update gate armed twice")
	}
	g.entered = enteredCh
	g.release = releaseCh
	g.wantProcess = wantProcess
	g.mu.Unlock()
	return enteredCh, releaseCh
}

func (g *processSearchSnapshotUpdateGate) callback(ruleSet adapter.RuleSet) {
	metadata := ruleSet.Metadata()
	g.mu.Lock()
	if g.entered == nil || metadata.ContainsProcessPathRule != g.wantProcess {
		g.mu.Unlock()
		return
	}
	entered, release := g.entered, g.release
	g.entered = nil
	g.release = nil
	g.wantProcess = false
	g.mu.Unlock()
	close(entered)
	<-release
}

func (g *processSearchSnapshotUpdateGate) releasePending() {
	g.mu.Lock()
	release := g.release
	g.mu.Unlock()
	if release != nil {
		select {
		case release <- struct{}{}:
		default:
		}
	}
}

// processSearchSnapshotBlockingRule pauses one flow after the real rule-set has already been
// evaluated, without touching the flow's observed process facts. It is appended after the real
// rule and never matches. That makes the old flow's in-flight decision deterministic while the
// rule-set is updated to remove its process condition.
type processSearchSnapshotBlockingRule struct {
	mu      sync.Mutex
	entered chan struct{}
	release chan struct{}
	used    bool
}

func (r *processSearchSnapshotBlockingRule) arm() (entered <-chan struct{}, release chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entered = make(chan struct{})
	r.release = make(chan struct{}, 1)
	r.used = false
	return r.entered, r.release
}

func (r *processSearchSnapshotBlockingRule) Match(*adapter.InboundContext) bool {
	r.mu.Lock()
	if r.entered == nil || r.used {
		r.mu.Unlock()
		return false
	}
	r.used = true
	entered, release := r.entered, r.release
	r.mu.Unlock()
	close(entered)
	<-release
	return false
}

func (r *processSearchSnapshotBlockingRule) releasePending() {
	r.mu.Lock()
	release := r.release
	r.mu.Unlock()
	if release != nil {
		select {
		case release <- struct{}{}:
		default:
		}
	}
}

func (r *processSearchSnapshotBlockingRule) Type() string               { return C.RuleTypeDefault }
func (r *processSearchSnapshotBlockingRule) Action() adapter.RuleAction { return nil }
func (r *processSearchSnapshotBlockingRule) String() string             { return "process-snapshot-test-gate" }
func (r *processSearchSnapshotBlockingRule) Start() error               { return nil }
func (r *processSearchSnapshotBlockingRule) Close() error               { return nil }

type processSearchSnapshotFixture struct {
	router      *Router
	ruleSet     adapter.RuleSet
	transport   *processSearchSnapshotTransport
	updateGate  *processSearchSnapshotUpdateGate
	blocking    *processSearchSnapshotBlockingRule
	platform    *declaredProcessSearchPlatform
	nativeCalls *atomic.Int32
}

func newProcessSearchSnapshotFixture(t *testing.T, initialPayload []byte) *processSearchSnapshotFixture {
	t.Helper()
	return newProcessSearchSnapshotFixtureWithMode(t, initialPayload, adapter.ProcessSearchUnsupported)
}

func newProcessSearchSnapshotFixtureWithMode(t *testing.T, initialPayload []byte, ownerMode adapter.ProcessSearchMode) *processSearchSnapshotFixture {
	t.Helper()
	platform := newDeclaredProcessSearchPlatform()
	platform.ownerMode = ownerMode
	platform.legacyOwnerFinder = ownerMode == adapter.ProcessSearchPlatform
	platform.neighborMode = adapter.ProcessSearchUnsupported
	nativeCalls := countNativeProcessSearcher(t, &capabilityNativeProcessSearcher{})

	transport := &processSearchSnapshotTransport{}
	transport.setPayload(initialPayload)

	ctx := service.ContextWithDefaultRegistry(context.Background())
	directory := t.TempDir()
	ctx = filemanager.WithDefault(ctx, directory, directory, -1, -1)
	service.MustRegister[adapter.NetworkManager](ctx, &processSearchNetworkManager{})
	service.MustRegister[adapter.PlatformInterface](ctx, platform)
	service.MustRegister[adapter.HTTPClientManager](ctx, &ruleSetHTTPClientManager{transport: transport})

	rule := option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{
				RuleSet: badoption.Listable[string]{processSearchSnapshotTag},
			},
			RuleAction: option.RuleAction{
				Action:       C.RuleActionTypeRoute,
				RouteOptions: option.RouteActionOptions{Outbound: "direct"},
			},
		},
	}
	// Production hands the same rules to NewRouter as the RouteOptions used to derive the
	// up-front lookup intent; Initialize then builds the rules in that same configuration.
	router := NewRouter(ctx, log.NewNOPFactory(), option.RouteOptions{Rules: []option.Rule{rule}}, option.DNSOptions{})
	service.MustRegister[adapter.Router](ctx, router)
	require.NoError(t, router.Initialize([]option.Rule{rule}, []option.RuleSet{{
		Type:   C.RuleSetTypeRemote,
		Format: C.RuleSetFormatBinary,
		Tag:    []string{processSearchSnapshotTag},
		RemoteOptions: option.RemoteRuleSet{
			URL:            "http://rule-set.test/process-search-snapshot.srs",
			UpdateInterval: badoption.Duration(20 * time.Millisecond),
		},
	}}))
	ruleSet, loaded := router.RuleSet(processSearchSnapshotTag)
	require.True(t, loaded)

	updateGate := &processSearchSnapshotUpdateGate{}
	ruleSet.RegisterCallback(updateGate.callback)
	blocking := &processSearchSnapshotBlockingRule{}
	// Appended after Initialize so the rule and its static need arrays stay exactly what
	// Initialize produced. The gate only observes; processNeedAt returns none past the arrays.
	router.rules = append(router.rules, blocking)

	startProcessSearchRouter(t, router,
		adapter.StartStateInitialize,
		adapter.StartStateStart,
		adapter.StartStatePostStart,
		adapter.StartStateStarted,
	)
	t.Cleanup(func() {
		updateGate.releasePending()
		blocking.releasePending()
	})

	outbound := &plainDirectOutbound{}
	outbound.canBypass.Store(1)
	router.outbound = &stubOutboundManager{
		byTag: map[string]adapter.Outbound{"direct": outbound},
		def:   outbound,
	}
	router.dns = &verdictDNSRouter{}
	router.dnsTransport = &verdictDNSTransport{}
	return &processSearchSnapshotFixture{
		router:      router,
		ruleSet:     ruleSet,
		transport:   transport,
		updateGate:  updateGate,
		blocking:    blocking,
		platform:    platform,
		nativeCalls: nativeCalls,
	}
}

func newProcessSearchSnapshotMetadata() adapter.InboundContext {
	metadata := fastBypassMetadata(N.NetworkTCP, M.ParseSocksaddr("93.184.216.34:443"))
	metadata.Source = M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 40000)
	return metadata
}

func requireProcessSearchSnapshotSignal(t *testing.T, signal <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatal(message)
	}
}

// TestRuleSetSnapshotCIDROnlyRetainsNativeBypass is requirement 1: a real rule-set with only an IP
// CIDR condition must keep the native bypass. The two shapes exercise both rule-set matching paths:
// one headless rule takes the mergeable branch, two headless rules take RuleSetItem.Match.
func TestRuleSetSnapshotCIDROnlyRetainsNativeBypass(t *testing.T) {
	cidr := processSearchSnapshotCIDRRule()
	for _, testCase := range []struct {
		name  string
		rules []option.DefaultHeadlessRule
	}{
		{name: "mergeable single-rule snapshot", rules: []option.DefaultHeadlessRule{cidr}},
		{name: "multi-rule snapshot", rules: []option.DefaultHeadlessRule{cidr, cidr}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newProcessSearchSnapshotFixture(t, processSearchSnapshotPayload(t, testCase.rules...))
			require.False(t, fixture.router.NeedFindProcess())
			require.Nil(t, fixture.router.processSearcher, "a CIDR-only rule-set installs no process search")
			require.Zero(t, fixture.router.ruleSetFindProcessLevel.Load(), "the rule-set level is none")

			result := fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil)
			require.Equal(t, adapter.PreMatchBypass, result.Action,
				"a rule-set without process conditions must not make the process proof unknown")
			require.Zero(t, fixture.router.upfrontProcessNeed, "referencing a rule-set is a lookup hint, not a flow need")
			require.Zero(t, fixture.nativeCalls.Load())
			require.Zero(t, fixture.platform.findConnectionCalls.Load())
			require.GreaterOrEqual(t, fixture.transport.hits.Load(), int32(1), "the real remote set was fetched before Start returned")
		})
	}
}

// A supported platform whose loaded snapshot really contains a process condition still installs
// its searcher from the committed metadata, and the resolved platform evidence proves the matching
// direct flow. This guards the removal of the static rule-set need: initial metadata must still
// control searcher creation exactly as before.
func TestRuleSetSnapshotSupportedPlatformInitialProcessConditionStillResolves(t *testing.T) {
	fixture := newProcessSearchSnapshotFixtureWithMode(t,
		processSearchSnapshotPayload(t, processSearchSnapshotProcessRule()),
		adapter.ProcessSearchPlatform,
	)
	require.True(t, fixture.router.NeedFindProcess(), "the loaded process-bearing snapshot needs a process fact")
	require.NotNil(t, fixture.router.processSearcher, "the committed metadata still selects the supported searcher")
	require.Zero(t, fixture.nativeCalls.Load())
	require.Equal(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"resolved platform process evidence proves the matching direct flow")
	require.Greater(t, fixture.platform.findConnectionCalls.Load(), int32(0),
		"the platform searcher supplied the process fact")
	require.Zero(t, fixture.nativeCalls.Load())
}

// TestRuleSetSnapshotAddedProcessConditionFailsClosed is requirement 2. It covers both the
// commit->callback publish window (router level still false while metadata is already true) and the
// steady state after the callback (level true, unsupported platform has no searcher).
func TestRuleSetSnapshotAddedProcessConditionFailsClosed(t *testing.T) {
	fixture := newProcessSearchSnapshotFixture(t, processSearchSnapshotPayload(t, processSearchSnapshotCIDRRule()))
	require.Equal(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"the starting CIDR-only state must keep bypass")

	entered, release := fixture.updateGate.arm(true)
	fixture.transport.setPayload(processSearchSnapshotPayload(t, processSearchSnapshotProcessRule()))
	requireProcessSearchSnapshotSignal(t, entered, "the real remote refresh did not reach its update callback")
	require.True(t, fixture.ruleSet.Metadata().ContainsProcessPathRule, "new snapshot metadata is already visible")
	require.False(t, fixture.router.NeedFindProcess(), "Router's callback is still gated in the publish window")
	require.NotEqual(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"a reached new process condition must fail closed even before the live level is raised")

	release <- struct{}{}
	require.Eventually(t, fixture.router.NeedFindProcess, 5*time.Second, 2*time.Millisecond,
		"the post-commit callback raises the live level")
	require.Nil(t, fixture.router.processSearcher, "the unsupported platform installs no searcher")
	require.NotEqual(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"the steady unsupported state keeps the reached process snapshot unproven")
	require.Zero(t, fixture.nativeCalls.Load())
	require.Zero(t, fixture.platform.findConnectionCalls.Load())
}

// TestRuleSetSnapshotRemovedProcessConditionRestoresNewFlowsOnly is requirement 3. An old flow is
// paused after it evaluated the process-bearing snapshot. While it is in flight the real refresh
// removes the process condition: a flow in the callback removal window still fails closed, a fresh
// flow after the callback bypasses, and the already-decided old flow remains unproven.
func TestRuleSetSnapshotRemovedProcessConditionRestoresNewFlowsOnly(t *testing.T) {
	cidrPayload := processSearchSnapshotPayload(t, processSearchSnapshotCIDRRule())
	fixture := newProcessSearchSnapshotFixture(t, cidrPayload)
	require.Equal(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action)

	fixture.transport.setPayload(processSearchSnapshotPayload(t, processSearchSnapshotProcessRule()))
	require.Eventually(t, fixture.router.NeedFindProcess, 5*time.Second, 2*time.Millisecond,
		"the real refresh publishes the process condition")
	require.True(t, fixture.ruleSet.Metadata().ContainsProcessPathRule)
	require.NotEqual(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action)

	enteredRule, releaseRule := fixture.blocking.arm()
	oldResult := make(chan adapter.PreMatchResult, 1)
	go func() {
		oldResult <- fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil)
	}()
	requireProcessSearchSnapshotSignal(t, enteredRule,
		"the old flow did not reach the gate after evaluating the process-bearing rule-set snapshot")

	enteredUpdate, releaseUpdate := fixture.updateGate.arm(false)
	fixture.transport.setPayload(cidrPayload)
	requireProcessSearchSnapshotSignal(t, enteredUpdate, "the real remote removal did not reach its update callback")
	require.False(t, fixture.ruleSet.Metadata().ContainsProcessPathRule, "the CIDR-only snapshot is already visible")
	require.True(t, fixture.router.NeedFindProcess(), "Router's callback is still gated in the removal window")
	require.NotEqual(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"the removal->callback window must still fail closed while the live level is high")

	releaseUpdate <- struct{}{}
	require.Eventually(t, func() bool { return !fixture.router.NeedFindProcess() }, 5*time.Second, 2*time.Millisecond,
		"the post-commit callback lowers the live level")
	require.Equal(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"a new flow after the removal evaluates only the CIDR snapshot and regains bypass")

	// The old flow has been paused the whole time. Its old snapshot requirement is already part of
	// its reachedProcessNeed; lowering the live level must not turn that flow into a bypass.
	releaseRule <- struct{}{}
	select {
	case result := <-oldResult:
		require.NotEqual(t, adapter.PreMatchBypass, result.Action,
			"the in-flight flow that reached the old process snapshot must stay unproven")
	case <-time.After(10 * time.Second):
		t.Fatal("the old in-flight flow did not finish after its gate was released")
	}
	require.Equal(t, adapter.PreMatchBypass, fixture.router.PreMatch(newProcessSearchSnapshotMetadata(), nil).Action,
		"the old flow's retained truth does not poison later flows")
	require.Zero(t, fixture.nativeCalls.Load())
	require.Zero(t, fixture.platform.findConnectionCalls.Load())
}

// The active diagnostic has no socket and cannot obtain process facts. A rule-set that only
// reveals its process requirement while its snapshot is evaluated must still be reported as
// Unknown; otherwise the diagnostic would claim a later rule or the default outbound decided it.
func TestRuleSetSnapshotDiagnosticReportsObservedProcessNeed(t *testing.T) {
	fixture := newProcessSearchSnapshotFixture(t, processSearchSnapshotPayload(t, processSearchSnapshotProcessRule()))

	missing := newProcessSearchSnapshotMetadata()
	missing.ProcessInfo = &adapter.ConnectionOwner{UserId: 1000}
	missingResult := RouteDiagnoseResult{RuleIndex: -1, UnknownRuleIndex: -1}
	selected, err := fixture.router.diagnoseWalk(context.Background(), &missing, &missingResult)
	require.NoError(t, err)
	require.Nil(t, selected)
	require.False(t, missingResult.Matched)
	require.NotEmpty(t, missingResult.Unknown)
	require.Equal(t, 0, missingResult.UnknownRuleIndex)

	resolved := newProcessSearchSnapshotMetadata()
	resolved.ProcessInfo = &adapter.ConnectionOwner{UserId: 1000, ProcessPaths: []string{"/usr/bin/curl"}}
	resolvedResult := RouteDiagnoseResult{RuleIndex: -1, UnknownRuleIndex: -1}
	selected, err = fixture.router.diagnoseWalk(context.Background(), &resolved, &resolvedResult)
	require.NoError(t, err)
	require.NotNil(t, selected)
	require.True(t, resolvedResult.Matched)
	require.Empty(t, resolvedResult.Unknown)
	require.Equal(t, 0, resolvedResult.RuleIndex)
	require.Equal(t, C.RuleActionTypeRoute, resolvedResult.ActionType)

	previewRequest := RoutePreviewRequest{
		Network:     N.NetworkTCP,
		Source:      netip.MustParseAddrPort("127.0.0.1:40000"),
		Destination: M.ParseSocksaddr("93.184.216.34:443"),
		UserId:      1000,
	}
	preview := fixture.router.PreviewRoute(context.Background(), previewRequest)
	require.False(t, preview.Matched)
	require.NotEmpty(t, preview.Unknown)
	require.Equal(t, missingResult.UnknownRuleIndex, preview.UnknownRuleIndex)

	previewRequest.ProcessPaths = []string{"/usr/bin/curl"}
	preview = fixture.router.PreviewRoute(context.Background(), previewRequest)
	require.True(t, preview.Matched)
	require.Empty(t, preview.Unknown)
	require.Equal(t, resolvedResult.RuleIndex, preview.RuleIndex)
	require.Equal(t, resolvedResult.ActionType, preview.ActionType)

	// With a CIDR-only snapshot both socketless observers decide the same matching rule instead
	// of retaining the old reference-level Unknown.
	cidrFixture := newProcessSearchSnapshotFixture(t, processSearchSnapshotPayload(t, processSearchSnapshotCIDRRule()))
	previewRequest.ProcessPaths = nil
	preview = cidrFixture.router.PreviewRoute(context.Background(), previewRequest)
	require.True(t, preview.Matched)
	require.Empty(t, preview.Unknown)
	require.Equal(t, 0, preview.RuleIndex)
	cidrMetadata := newProcessSearchSnapshotMetadata()
	cidrResult := RouteDiagnoseResult{RuleIndex: -1, UnknownRuleIndex: -1}
	selected, err = cidrFixture.router.diagnoseWalk(context.Background(), &cidrMetadata, &cidrResult)
	require.NoError(t, err)
	require.NotNil(t, selected)
	require.True(t, cidrResult.Matched)
	require.Empty(t, cidrResult.Unknown)
	require.Equal(t, preview.RuleIndex, cidrResult.RuleIndex)
}
