package route

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/process"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// processSearchNetworkManager is all Router.Start needs from the network manager in this fixture.
type processSearchNetworkManager struct {
	adapter.NetworkManager
}

func (m *processSearchNetworkManager) Initialize([]adapter.RuleSet)       {}
func (m *processSearchNetworkManager) PackageManager() tun.PackageManager { return nil }

// processSearchPlatformStub implements the historical PlatformInterface surface. The declared
// variant below adds adapter.PlatformProcessSearchCapability; the legacy variant deliberately
// does not. Its legacy booleans can be set independently of the declared mode so each test proves
// which source the router actually consulted.
type processSearchPlatformStub struct {
	adapter.PlatformInterface
	legacyOwnerFinder   bool
	legacyNeighbor      bool
	ownerMode           adapter.ProcessSearchMode
	neighborMode        adapter.ProcessSearchMode
	findConnectionCalls atomic.Int32
	startNeighborCalls  atomic.Int32
	closeNeighborCalls  atomic.Int32
}

func (p *processSearchPlatformStub) UsePlatformConnectionOwnerFinder() bool {
	return p.legacyOwnerFinder
}

func (p *processSearchPlatformStub) FindConnectionOwner(request *adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	p.findConnectionCalls.Add(1)
	return &adapter.ConnectionOwner{UserId: 1000, ProcessPaths: []string{"/usr/bin/curl"}}, nil
}

func (p *processSearchPlatformStub) UsePlatformNeighborResolver() bool {
	return p.legacyNeighbor
}

func (p *processSearchPlatformStub) StartNeighborMonitor(listener adapter.NeighborUpdateListener) error {
	p.startNeighborCalls.Add(1)
	return nil
}

func (p *processSearchPlatformStub) CloseNeighborMonitor(listener adapter.NeighborUpdateListener) error {
	p.closeNeighborCalls.Add(1)
	return nil
}

type declaredProcessSearchPlatform struct {
	*processSearchPlatformStub
}

type mutableProcessSearchRuleSet struct {
	adapter.RuleSet
	metadata adapter.RuleSetMetadata
}

func (s *mutableProcessSearchRuleSet) Metadata() adapter.RuleSetMetadata {
	return s.metadata
}

func (p *declaredProcessSearchPlatform) ConnectionOwnerProcessSearchMode() adapter.ProcessSearchMode {
	return p.ownerMode
}

func (p *declaredProcessSearchPlatform) NeighborResolverProcessSearchMode() adapter.ProcessSearchMode {
	return p.neighborMode
}

func newDeclaredProcessSearchPlatform() *declaredProcessSearchPlatform {
	return &declaredProcessSearchPlatform{&processSearchPlatformStub{ownerMode: adapter.ProcessSearchPlatform, neighborMode: adapter.ProcessSearchPlatform}}
}

// capabilityNativeProcessSearcher stands in for the OS-native process searcher so a Router test
// can count fallback attempts on every host instead of depending on the host's real table.
type capabilityNativeProcessSearcher struct {
	findCalls atomic.Int32
}

func (s *capabilityNativeProcessSearcher) FindProcessInfo(context.Context, string, netip.AddrPort, netip.AddrPort, process.FindLevel) (*adapter.ConnectionOwner, error) {
	s.findCalls.Add(1)
	return &adapter.ConnectionOwner{UserId: 2000, ProcessPaths: []string{"/native/curl"}}, nil
}

func (s *capabilityNativeProcessSearcher) ResetCache()  {}
func (s *capabilityNativeProcessSearcher) Close() error { return nil }

type capabilityNativeNeighborResolver struct {
	startCalls atomic.Int32
	closeCalls atomic.Int32
}

func (r *capabilityNativeNeighborResolver) LookupMAC(netip.Addr) (net.HardwareAddr, bool) {
	return nil, false
}
func (r *capabilityNativeNeighborResolver) LookupHostname(netip.Addr) (string, bool) {
	return "", false
}
func (r *capabilityNativeNeighborResolver) LookupAddresses(string) []netip.Addr { return nil }
func (r *capabilityNativeNeighborResolver) Start() error {
	r.startCalls.Add(1)
	return nil
}
func (r *capabilityNativeNeighborResolver) Close() error {
	r.closeCalls.Add(1)
	return nil
}

func countNativeProcessSearcher(t *testing.T, searcher process.Searcher) *atomic.Int32 {
	t.Helper()
	calls := &atomic.Int32{}
	original := newNativeProcessSearcher
	newNativeProcessSearcher = func(process.Config) (process.Searcher, error) {
		calls.Add(1)
		return searcher, nil
	}
	t.Cleanup(func() { newNativeProcessSearcher = original })
	return calls
}

func countNativeNeighborResolver(t *testing.T, resolver adapter.NeighborResolver) *atomic.Int32 {
	t.Helper()
	calls := &atomic.Int32{}
	original := newNativeNeighborResolver
	newNativeNeighborResolver = func(logger.ContextLogger, []string) (adapter.NeighborResolver, error) {
		calls.Add(1)
		return resolver, nil
	}
	t.Cleanup(func() { newNativeNeighborResolver = original })
	return calls
}

func newProcessSearchRouter(t *testing.T, platform adapter.PlatformInterface, options option.RouteOptions) *Router {
	t.Helper()
	ctx := service.ContextWithDefaultRegistry(context.Background())
	if platform != nil {
		service.MustRegister[adapter.PlatformInterface](ctx, platform)
	}
	service.MustRegister[adapter.NetworkManager](ctx, &processSearchNetworkManager{})
	router := NewRouter(ctx, log.NewNOPFactory(), options, option.DNSOptions{})
	require.NoError(t, router.Initialize(options.Rules, nil))
	return router
}

func startProcessSearchRouter(t *testing.T, router *Router, stages ...adapter.StartStage) *adapter.Scope {
	t.Helper()
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = scope.Close() })
	for _, stage := range stages {
		require.NoError(t, scope.Start("router", router, stage))
	}
	return scope
}

func processNameRuleOptions() option.RouteOptions {
	return option.RouteOptions{Rules: []option.Rule{defaultRule(option.RawDefaultRule{
		ProcessName: badoption.Listable[string]{"curl"},
	})}}
}

func TestDeclaredUnsupportedConnectionOwnerSkipsPlatformAndNativeFallback(t *testing.T) {
	platform := newDeclaredProcessSearchPlatform()
	platform.legacyOwnerFinder = true // the old unconditional claim must not win over the declaration
	platform.ownerMode = adapter.ProcessSearchUnsupported
	native := &capabilityNativeProcessSearcher{}
	nativeCalls := countNativeProcessSearcher(t, native)

	router := newProcessSearchRouter(t, platform, processNameRuleOptions())
	require.True(t, router.NeedFindProcess(), "the process rule still needs its process fact")
	startProcessSearchRouter(t, router, adapter.StartStateInitialize, adapter.StartStateStart)

	require.Nil(t, router.processSearcher, "unsupported must install neither a platform nor a native searcher")
	require.Zero(t, platform.findConnectionCalls.Load(), "the platform finder must not be called")
	require.Zero(t, nativeCalls.Load(), "the native fallback must not be constructed")

	// The absent process fact is still unproven for a bypass: it must behave like the old failed
	// lookup (which denied the bypass), not like a configuration with no process rules.
	metadata := adapter.InboundContext{Source: M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 40000)}
	require.False(t, router.processMetadataIsProven(&metadata, processTruth{}),
		"an unsupported process lookup must fail closed for a local source, exactly like a failed lookup")
}

func TestLateRuleSetProcessMetadataFailsClosedForUnsupportedPlatform(t *testing.T) {
	platform := newDeclaredProcessSearchPlatform()
	platform.ownerMode = adapter.ProcessSearchUnsupported
	nativeCalls := countNativeProcessSearcher(t, &capabilityNativeProcessSearcher{})

	// No static process rule and no process condition in any loaded rule-set at Start.
	router := newProcessSearchRouter(t, platform, option.RouteOptions{})
	require.False(t, router.NeedFindProcess())
	startProcessSearchRouter(t, router, adapter.StartStateInitialize, adapter.StartStateStart)
	require.Nil(t, router.processSearcher)
	require.Zero(t, nativeCalls.Load())
	require.Zero(t, platform.findConnectionCalls.Load())

	// Install the same bypass surroundings the direct-fast-path tests use. This is a real PreMatch
	// decision, not only a getter assertion.
	direct := &plainDirectOutbound{}
	direct.canBypass.Store(1)
	router.outbound = &stubOutboundManager{byTag: map[string]adapter.Outbound{"direct": direct}, def: direct}
	router.dns = &verdictDNSRouter{}
	router.dnsTransport = &verdictDNSTransport{}

	destination := M.ParseSocksaddr("93.184.216.34:443")
	localMetadata := func() adapter.InboundContext {
		metadata := fastBypassMetadata(N.NetworkTCP, destination)
		metadata.Source = M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 40000)
		return metadata
	}
	zeroRules := fastBypassMetadata(N.NetworkTCP, destination)
	resultBefore := router.preMatchFlowWithNeed(context.Background(), &zeroRules, destination, nil, "", processNeedNone)
	require.Equal(t, adapter.PreMatchBypass, resultBefore.Action,
		"Unsupported with zero process rules must keep the ordinary local bypass")

	// Publish window A: the rule-set's metadata is already visible to the rule walk, but the
	// post-publish callback has not stored the new level yet. This is the real RemoteRuleSet
	// commit order (publish rules/metadata, then invoke callbacks), so NeedFindProcess is still
	// false while a flow can already reach the new process condition.
	ruleSet := &mutableProcessSearchRuleSet{metadata: adapter.RuleSetMetadata{ContainsProcessPathRule: true}}
	router.ruleSets = append(router.ruleSets, ruleSet)
	require.True(t, ruleSet.Metadata().ContainsProcessPathRule)
	require.False(t, router.NeedFindProcess(), "metadata is visible before the level callback runs")
	require.Nil(t, router.processSearcher)
	windowA := localMetadata()
	truthA := router.processTruthFor(&windowA, processNeedPath)
	require.True(t, truthA.pathsUnknown, "reached process path with nil metadata is unproven independently of live need")
	require.False(t, router.processMetadataIsProven(&windowA, truthA),
		"the publish->callback window must fail closed for a reached process fact")
	resultA := router.preMatchFlowWithNeed(context.Background(), &windowA, destination, nil, "", processNeedPath)
	require.NotEqual(t, adapter.PreMatchBypass, resultA.Action,
		"production reached-path flow in the publish window must not bypass")
	require.Zero(t, nativeCalls.Load())
	require.Zero(t, platform.findConnectionCalls.Load())

	// The callback body Router.Start registers on every rule-set now stores the level.
	router.updateRuleSetFindProcessLevel()
	require.True(t, router.NeedFindProcess(), "the callback now publishes the process-path need")
	require.Nil(t, router.processSearcher, "the unsupported platform still installs no searcher")
	steady := localMetadata()
	resultAfter := router.preMatchFlowWithNeed(context.Background(), &steady, destination, nil, "", processNeedPath)
	require.NotEqual(t, adapter.PreMatchBypass, resultAfter.Action,
		"after the callback the reached process path still fails closed")
	require.Zero(t, nativeCalls.Load())
	require.Zero(t, platform.findConnectionCalls.Load())

	// Removal window B: this flow took its truth while the rule-set still required a process path.
	// Its missing process fact must stay encoded in that truth after a later update lowers the live
	// need; the guard must not flip the same flow to proven and allow its bypass.
	inFlightMetadata := localMetadata()
	inFlightTruth := router.processTruthFor(&inFlightMetadata, processNeedPath)
	require.True(t, inFlightTruth.pathsUnknown)
	require.False(t, router.processMetadataIsProven(&inFlightMetadata, inFlightTruth))
	ruleSet.metadata = adapter.RuleSetMetadata{}
	router.updateRuleSetFindProcessLevel()
	require.False(t, router.NeedFindProcess())
	require.False(t, router.processMetadataIsProven(&inFlightMetadata, inFlightTruth),
		"the same in-flight truth must remain unproven after live need drops")
	resultInFlight := router.preMatchFlowWithTruth(context.Background(), &inFlightMetadata, destination, nil, "", inFlightTruth)
	require.NotEqual(t, adapter.PreMatchBypass, resultInFlight.Action,
		"an in-flight reached process rule must not become bypassable when metadata is removed")
	require.Zero(t, nativeCalls.Load())
	require.Zero(t, platform.findConnectionCalls.Load())

	// With no reached process rule after removal, an Unsupported platform with no process condition
	// is again an ordinary bypass (no sticky flag / global negative cache).
	restored := fastBypassMetadata(N.NetworkTCP, destination)
	resultRestored := router.preMatchFlowWithNeed(context.Background(), &restored, destination, nil, "", processNeedNone)
	require.Equal(t, adapter.PreMatchBypass, resultRestored.Action,
		"after the process condition is gone, zero-process-rule bypass is preserved")
	require.Zero(t, nativeCalls.Load())
	require.Zero(t, platform.findConnectionCalls.Load())
}

func TestDeclaredConnectionOwnerPlatformStillServesLookups(t *testing.T) {
	platform := newDeclaredProcessSearchPlatform()
	platform.ownerMode = adapter.ProcessSearchPlatform
	platform.legacyOwnerFinder = true // the wrapper keeps this consistent with its declared mode
	nativeCalls := countNativeProcessSearcher(t, &capabilityNativeProcessSearcher{})

	router := newProcessSearchRouter(t, platform, processNameRuleOptions())
	startProcessSearchRouter(t, router, adapter.StartStateInitialize, adapter.StartStateStart)

	require.IsType(t, &platformSearcher{}, router.processSearcher)
	require.Zero(t, nativeCalls.Load())
	owner, err := router.processSearcher.FindProcessInfo(
		context.Background(),
		N.NetworkTCP,
		netip.MustParseAddrPort("127.0.0.1:40000"),
		netip.MustParseAddrPort("127.0.0.1:443"),
		process.FindLevelPath,
	)
	require.NoError(t, err)
	require.NotNil(t, owner)
	require.Equal(t, []string{"/usr/bin/curl"}, owner.ProcessPaths)
	require.EqualValues(t, 1, platform.findConnectionCalls.Load())
}

func TestDeclaredConnectionOwnerNativeFallbackIsExplicit(t *testing.T) {
	platform := newDeclaredProcessSearchPlatform()
	platform.ownerMode = adapter.ProcessSearchNativeFallback
	platform.legacyOwnerFinder = true // only the declaration chooses the fallback
	native := &capabilityNativeProcessSearcher{}
	nativeCalls := countNativeProcessSearcher(t, native)

	router := newProcessSearchRouter(t, platform, processNameRuleOptions())
	startProcessSearchRouter(t, router, adapter.StartStateInitialize, adapter.StartStateStart)

	require.NotNil(t, router.processSearcher)
	_, isPlatformSearcher := router.processSearcher.(*platformSearcher)
	require.False(t, isPlatformSearcher)
	require.EqualValues(t, 1, nativeCalls.Load(), "the native fallback is constructed exactly once")
	require.Zero(t, platform.findConnectionCalls.Load())
	owner, err := router.processSearcher.FindProcessInfo(
		context.Background(),
		N.NetworkTCP,
		netip.MustParseAddrPort("127.0.0.1:40000"),
		netip.MustParseAddrPort("127.0.0.1:443"),
		process.FindLevelPath,
	)
	require.NoError(t, err)
	require.NotNil(t, owner)
	require.EqualValues(t, 1, native.findCalls.Load(), "the selected native searcher serves the lookup")
}

func TestLegacyPlatformInterfaceKeepsHistoricalProcessSearchChoice(t *testing.T) {
	for _, testCase := range []struct {
		name                  string
		legacyOwnerFinder     bool
		wantPlatform          bool
		wantNativeConstructor int32
	}{
		{name: "legacy true keeps platform finder", legacyOwnerFinder: true, wantPlatform: true, wantNativeConstructor: 0},
		{name: "legacy false keeps native fallback", legacyOwnerFinder: false, wantPlatform: false, wantNativeConstructor: 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			platform := &processSearchPlatformStub{legacyOwnerFinder: testCase.legacyOwnerFinder}
			nativeCalls := countNativeProcessSearcher(t, &capabilityNativeProcessSearcher{})

			router := newProcessSearchRouter(t, platform, processNameRuleOptions())
			startProcessSearchRouter(t, router, adapter.StartStateInitialize, adapter.StartStateStart)

			require.EqualValues(t, testCase.wantNativeConstructor, nativeCalls.Load())
			if testCase.wantPlatform {
				require.IsType(t, &platformSearcher{}, router.processSearcher)
			} else {
				require.NotNil(t, router.processSearcher)
				_, isPlatformSearcher := router.processSearcher.(*platformSearcher)
				require.False(t, isPlatformSearcher)
			}
		})
	}
}

func TestDeclaredNeighborResolverCapabilitySelection(t *testing.T) {
	neighborOptions := option.RouteOptions{FindNeighbor: true}
	for _, testCase := range []struct {
		name            string
		mode            adapter.ProcessSearchMode
		legacyNeighbor  bool
		wantPlatform    bool
		wantNative      bool
		wantNilResolver bool
	}{
		{name: "declared unsupported installs neither source", mode: adapter.ProcessSearchUnsupported, legacyNeighbor: true, wantNilResolver: true},
		{name: "declared platform starts the platform monitor", mode: adapter.ProcessSearchPlatform, legacyNeighbor: false, wantPlatform: true},
		{name: "declared native fallback constructs the native resolver", mode: adapter.ProcessSearchNativeFallback, legacyNeighbor: true, wantNative: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			platform := newDeclaredProcessSearchPlatform()
			platform.neighborMode = testCase.mode
			platform.legacyNeighbor = testCase.legacyNeighbor
			nativeResolver := &capabilityNativeNeighborResolver{}
			nativeCalls := countNativeNeighborResolver(t, nativeResolver)

			router := newProcessSearchRouter(t, platform, neighborOptions)
			require.True(t, router.NeedFindNeighbor())
			scope := startProcessSearchRouter(t, router, adapter.StartStateInitialize)

			if testCase.wantNilResolver {
				require.Nil(t, router.NeighborResolver())
				require.Zero(t, platform.startNeighborCalls.Load())
				require.Zero(t, nativeCalls.Load())
			} else if testCase.wantPlatform {
				require.IsType(t, &platformNeighborResolver{}, router.NeighborResolver())
				require.EqualValues(t, 1, platform.startNeighborCalls.Load())
				require.Zero(t, nativeCalls.Load())
				require.NoError(t, scope.Close())
				require.EqualValues(t, 1, platform.closeNeighborCalls.Load(), "the platform monitor is closed with its resolver")
			} else {
				require.NotNil(t, router.NeighborResolver())
				_, isPlatformResolver := router.NeighborResolver().(*platformNeighborResolver)
				require.False(t, isPlatformResolver)
				require.Zero(t, platform.startNeighborCalls.Load())
				require.EqualValues(t, 1, nativeCalls.Load())
				require.EqualValues(t, 1, nativeResolver.startCalls.Load())
				require.NoError(t, scope.Close())
				require.EqualValues(t, 1, nativeResolver.closeCalls.Load(), "the native resolver is closed with its scope")
			}
		})
	}
}

func TestLegacyPlatformInterfaceKeepsHistoricalNeighborChoice(t *testing.T) {
	neighborOptions := option.RouteOptions{FindNeighbor: true}
	for _, legacyNeighbor := range []bool{true, false} {
		name := "legacy false keeps native resolver"
		if legacyNeighbor {
			name = "legacy true keeps platform resolver"
		}
		t.Run(name, func(t *testing.T) {
			platform := &processSearchPlatformStub{legacyNeighbor: legacyNeighbor}
			nativeResolver := &capabilityNativeNeighborResolver{}
			nativeCalls := countNativeNeighborResolver(t, nativeResolver)

			router := newProcessSearchRouter(t, platform, neighborOptions)
			scope := startProcessSearchRouter(t, router, adapter.StartStateInitialize)

			if legacyNeighbor {
				require.IsType(t, &platformNeighborResolver{}, router.NeighborResolver())
				require.EqualValues(t, 1, platform.startNeighborCalls.Load())
				require.Zero(t, nativeCalls.Load())
			} else {
				require.IsType(t, &capabilityNativeNeighborResolver{}, router.NeighborResolver())
				require.Zero(t, platform.startNeighborCalls.Load())
				require.EqualValues(t, 1, nativeCalls.Load())
				require.EqualValues(t, 1, nativeResolver.startCalls.Load())
				require.NoError(t, scope.Close())
				require.EqualValues(t, 1, nativeResolver.closeCalls.Load(), "the native resolver is closed with its scope")
			}
		})
	}
}

func TestNoProcessNeedDoesNotSelectASearcher(t *testing.T) {
	platform := newDeclaredProcessSearchPlatform()
	platform.ownerMode = adapter.ProcessSearchPlatform
	nativeCalls := countNativeProcessSearcher(t, &capabilityNativeProcessSearcher{})

	router := newProcessSearchRouter(t, platform, option.RouteOptions{})
	require.False(t, router.NeedFindProcess())
	startProcessSearchRouter(t, router, adapter.StartStateInitialize, adapter.StartStateStart)

	require.Nil(t, router.processSearcher)
	require.Zero(t, platform.findConnectionCalls.Load())
	require.Zero(t, nativeCalls.Load())
}

func TestProcessTruthForWithoutNetworkManagerDoesNotPanic(t *testing.T) {
	// A Router parsed without a NetworkManager has no interface list to inspect. The truth
	// calculation is now reached for local-looking sources before a process searcher exists,
	// so it must keep the old loopback-only answer instead of dereferencing that absent manager.
	router := &Router{}
	loopback := adapter.InboundContext{
		Source: M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 40000),
	}
	require.True(t, router.isLocalSource(loopback.Source.Addr))
	truth := router.processTruthFor(&loopback, processNeedPath)
	require.True(t, truth.pathsUnknown)
	require.False(t, router.processMetadataIsProven(&loopback, truth))

	lan := adapter.InboundContext{
		Source: M.SocksaddrFrom(netip.MustParseAddr("192.168.1.2"), 40000),
	}
	require.False(t, router.isLocalSource(lan.Source.Addr))
	require.Equal(t, processTruth{}, router.processTruthFor(&lan, processNeedPath))
}
