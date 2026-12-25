package dns

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/taskmonitor"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/task"
	"github.com/sagernet/sing/contrab/freelru"
	"github.com/sagernet/sing/contrab/maphash"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSRouter                    = (*Router)(nil)
	_ adapter.DNSRuleSetUpdateValidator    = (*Router)(nil)
	_ adapter.ExpiredCacheReleaser         = (*Router)(nil)
	_ adapter.MemoryCacheTrimmer           = (*Router)(nil)
	_ adapter.MemoryCacheGenerationTrimmer = (*Router)(nil)
	_ adapter.MemoryCachePermitTrimmer     = (*Router)(nil)
)

type Router struct {
	ctx          context.Context
	logger       logger.ContextLogger
	transport    adapter.DNSTransportManager
	outbound     adapter.OutboundManager
	powerManager *powerreport.Manager
	client       adapter.DNSClient
	// queryGate bounds how many DNS exchanges this router may run at once.
	//
	// # Why a DNS query needs a bound at all
	//
	// The hijacked-DNS entry already has a cap (route/dns.go), but every other query path - rule
	// resolution, sniffing, dual-stack family probes, provider lookups - reaches the client without
	// one, and the client spawns work per exchange (a dual-stack lookup is two exchanges, each with
	// its own goroutine). A burst of flows therefore multiplies into an unbounded number of query
	// goroutines and per-query state, on the same process budget the admission guard protects.
	//
	// The gate is deliberately independent of the memory-pressure level: DNS is control-plane work
	// that recovers flows, so it should not be throttled harder just because the process is under
	// pressure. It is a goroutine/queue bound, not a policy knob; the queue absorbs a burst and a
	// caller beyond it fails fast with a clear local error instead of piling up.
	queryGate *resourceguard.Gate
	// concreteClient is the same client, typed.
	//
	// The network reset needs one internal operation on it - re-pinning each transport's environment
	// - and widening adapter.DNSClient for a single caller inside this package would put a
	// fork-specific method on a shared interface. Holding the concrete type keeps that seam local.
	concreteClient *Client
	rawRules       []option.DNSRule
	rules          []adapter.DNSRule
	// ruleNeedsPaths is parallel to rules: it marks the rules whose evaluation reads a process path,
	// so the walk can complete the owner-only answer exactly when it reaches one. rulesAccess guards
	// it together with the rules themselves.
	ruleNeedsPaths []bool
	// ruleProcessNeeds is parallel to rules too: it says WHICH process fields each rule reads, so a
	// path-needing rule is not satisfied by a package list and vice versa.
	ruleProcessNeeds []dnsProcessNeed
	// processPathCompleter is injected by the route layer, which owns the lookup and its cache. Nil
	// means "no deferral": the walk evaluates with the metadata it was given, as before.
	processPathCompleter  func(ctx context.Context, metadata *adapter.InboundContext)
	defaultDomainStrategy C.DomainStrategy
	dnsReverseMapping     *freelru.Cache[netip.Addr, string]
	// networkGeneration advances on every ResetNetwork so a DNS response can be attributed to the
	// network its request was issued on.
	networkGeneration atomic.Uint64
	// policyGeneration advances on every ClearCache so a DNS response can be attributed to the ROUTING
	// POLICY its request was issued under.
	//
	// It exists because a `clash_mode` switch is not a network change: a `clash_mode` DNS rule routes
	// the same question to a different server per mode, while the network fingerprint, the transport
	// tag and the network generation all stay exactly as they were. Without this epoch, an answer that
	// was already in flight when the switch happened was stored under a key the new mode also reads.
	policyGeneration atomic.Uint64
	// memoryDirectorPermit is the latest execution permit published by the memory director.
	// Publishing/revoking is lock-free (atomic pointer), so it never nests with the owner locks.
	// A trim/restore checks this value plus the current generations under its owner critical
	// section; see TrimMemoryCacheWithPermit / RestoreMemoryCacheBudgetWithPermit.
	memoryDirectorPermit atomic.Pointer[adapter.MemoryCacheExecutionPermit]
	// memoryDirectorPermitGateRef remembers the shared gate named by the latest gate-based
	// permit seen here, so the legacy RevokeMemoryCachePermit entry point can withdraw it too.
	memoryDirectorPermitGateRef atomic.Pointer[adapter.MemoryCacheExecutionGate]
	// policyStoreGuard is the commit guard that makes the epoch above an ORDERING fact and not only a
	// value to compare. It is passed to the client, which runs every policy-guarded cache write inside
	// it, and ClearCache takes it exclusively for the whole of "advance the epoch and purge".
	//
	// # Why the epoch alone was not enough
	//
	// The epoch answers "was this answer captured under the policy that holds now". It cannot make that
	// question and the cache write one step, and the invalidation does not need to be inside the
	// exchange to be harmful - it only needs to land between the check and the write:
	//
	//	old exchange captures policy epoch E
	//	old response passes the E check                    <- authorised
	//	ClearCache runs to completion: E -> E+1, purge     <- the whole invalidation
	//	old response stores its answer                     <- live under E+1
	//
	// The next query under the new policy reads that entry and is answered by the server the switch
	// moved away from, which is the outcome the epoch was introduced to prevent. MEASURED, not reasoned:
	// TestAnAnswerAuthorisedBeforeTheClearIsNotRecordedAfterIt drives exactly this interleaving.
	//
	// # Lock order
	//
	// It is a leaf lock: it is taken by the cache-commit path (which holds no other DNS lock while it
	// runs) and by ClearCache as its outermost acquisition, so the client's cache internals, the DNS
	// cache backend and dnsEnvironmentAccess are all acquired UNDER it and never the other way round.
	policyStoreGuard policyStoreGuard
	// dnsEnvironmentAccess guards the DNS environment observation pair
	// (dnsEnvironmentObserved, dnsEnvironmentFingerprint) together with the advance of
	// dnsEnvironmentGeneration, so "the fingerprint I compared" and "the epoch I produced" are one
	// atomic mutation rather than two.
	//
	// It is a leaf lock: it is held only across the transports' own Environment() reads, which do
	// not call back into the router.
	dnsEnvironmentAccess sync.Mutex
	// dnsEnvironmentObserved reports whether the DNS environment has been observed at least once.
	// The first observation PINS the fingerprint without advancing - see observeDNSEnvironment.
	dnsEnvironmentObserved bool
	// dnsEnvironmentFingerprint is the last observed aggregate of every transport's published DNS
	// environment: the resolver addresses and the search domains the platform is currently handing
	// this box. It is the "environment fingerprint" the DNS generation is tied to.
	dnsEnvironmentFingerprint uint64
	// dnsEnvironmentDescription is the human-readable form of the last observed fingerprint, kept
	// only for the log line a change emits - which reads it as the PREVIOUS environment, so a change
	// line can name both sides. It is a field rather than a local for exactly that reason: the value
	// that describes the environment being left behind belongs to the previous observation, not to the
	// one being computed.
	dnsEnvironmentDescription string
	// dnsEnvironmentGeneration advances when - and only when - dnsEnvironmentFingerprint changes.
	//
	// It is INDEPENDENT of networkGeneration on purpose. A DNS server change on an unchanged
	// interface is not a network transition, and the two must be able to move separately: the network
	// epoch moving tears down connections, while this one only retires the DNS verdicts that were
	// learned from the previous resolver set.
	dnsEnvironmentGeneration atomic.Uint64
	platformInterface        adapter.PlatformInterface
	// entryIPv6Presentment is what the application-facing entries present about IPv6, resolved once
	// from the network manager. It is an OPTIONAL capability: a manager that does not implement it
	// leaves this nil, and a nil reader answers "present", which is the behaviour of every build
	// before this round.
	//
	// # Why it is resolved at Start and read per query
	//
	// The reader is the manager that owns the network facts, and the manager's committed value is
	// the one the TUN actually applied. Reading the value per query is one atomic load - it is NOT
	// recomputed from live network facts, because a live projection here would approve AAAA answers
	// for an IPv6 the interface is not carrying. Caching the value instead would be a second copy of
	// the decision, and the two copies would differ for exactly the window in which the TUN is being
	// opened.
	entryIPv6Presentment adapter.IPv6EntryPresentmentReader
	legacyDNSMode        bool
	rulesAccess          sync.RWMutex
	started              bool
	closing              bool
	// testReverseMappingRecordHook, when set, runs inside commitReverseMappingAnswers at the start of
	// the commit protocol - after every step that runs outside the critical section, and before the
	// epoch comparison and the writes it guards.
	//
	// It exists so a test can prove that comparison is atomic with the invalidation rather than assume
	// it: the test stops the recording there and completes a real invalidation from the other side. It
	// is nil in production, where it costs one nil comparison per recorded response.
	//
	// It is a decision seam, not a model of the cache: it passes the answers and the captured epoch, so
	// a test drives the invalidation through the router's own entry points rather than through a
	// reimplementation of them.
	testReverseMappingRecordHook func(answers []reverseMappingAnswer, generation uint64)
	// events is the query-event bus every DNS client of this router publishes to. It is always
	// created: with no subscriber it costs one atomic check per query, and it is the only place a
	// diagnostic consumer (the bounded history, see history_access.go) can attach.
	events *EventBus
	// historyState owns the OPTIONAL history subscription. Zero value means "history is off",
	// which is the state a process that never asked for diagnostics stays in.
	historyState historyState
	// testReverseMappingComparisonHook, when set, runs inside commitReverseMappingAnswers immediately
	// after the epoch comparison has been evaluated and while dnsEnvironmentAccess is still held.
	//
	// It exists so a test can hold the commit side open at the exact point where the counter could be
	// read in two pieces - the network epoch advanced, the purge not yet run - and drive a real
	// ResetNetwork from the other side, which turns that window from an argument into an observation.
	// Nil in production, where it costs one nil comparison per recorded response.
	testReverseMappingComparisonHook func(captured, current uint64)
	// testMemoryCachePermitAcceptedHook, when set by a dns-package test, runs after a permit-aware
	// trim/restore passed its permit, generation and level checks while the owner locks are held,
	// and before the first ledger mutation. It is a deterministic seam for the "action started,
	// revocation arrives later" order; nil in production.
	testMemoryCachePermitAcceptedHook func()
}

// DNS query admission defaults.
//
// 256 concurrent exchanges is far above a healthy process (a handful) and at the size of the
// observed burst the guard was built for; the queue is the same size, so a burst is absorbed rather
// than refused, and the wait is short because resolution delays flows.
const (
	defaultDNSQueryLimit = 256
	defaultDNSQueryQueue = 256
	defaultDNSQueryWait  = 2 * time.Second
)

func (r *Router) admitQuery(ctx context.Context) (*resourceguard.Permit, error) {
	// A router built by hand in a unit test has no gate; it keeps the previous behaviour. Every
	// production router is built by NewRouter, which always installs one.
	if r.queryGate == nil {
		return nil, nil
	}
	permit, err := r.queryGate.Acquire(ctx, resourceguard.ClassNormal)
	if err != nil {
		return nil, E.Cause(err, "dns query admission")
	}
	return permit, nil
}

func NewRouter(ctx context.Context, logFactory log.Factory, options option.DNSOptions) (*Router, error) {
	router := &Router{
		ctx:                   ctx,
		logger:                logFactory.NewLogger("dns"),
		transport:             service.FromContext[adapter.DNSTransportManager](ctx),
		outbound:              service.FromContext[adapter.OutboundManager](ctx),
		powerManager:          service.FromContext[*powerreport.Manager](ctx),
		rawRules:              make([]option.DNSRule, 0, len(options.Rules)),
		rules:                 make([]adapter.DNSRule, 0, len(options.Rules)),
		defaultDomainStrategy: C.DomainStrategy(options.Strategy),
	}
	router.queryGate = resourceguard.NewBoundedGate(defaultDNSQueryLimit, defaultDNSQueryQueue, defaultDNSQueryWait)
	router.policyStoreGuard.router = router
	if options.DNSClientOptions.IndependentCache {
		deprecated.Report(ctx, deprecated.OptionIndependentDNSCache)
	}
	var optimisticTimeout time.Duration
	optimisticOptions := common.PtrValueOrDefault(options.DNSClientOptions.Optimistic)
	if optimisticOptions.Enabled {
		if options.DNSClientOptions.DisableCache {
			return nil, E.New("`optimistic` is conflict with `disable_cache`")
		}
		if options.DNSClientOptions.DisableExpire {
			return nil, E.New("`optimistic` is conflict with `disable_expire`")
		}
		optimisticTimeout = time.Duration(optimisticOptions.Timeout)
		if optimisticTimeout == 0 {
			optimisticTimeout = 3 * 24 * time.Hour
		}
	}
	router.events = NewEventBus(defaultEventQueue)
	router.concreteClient = NewClient(ClientOptions{
		Context:           ctx,
		EventBus:          router.events,
		Timeout:           time.Duration(options.DNSClientOptions.Timeout),
		DisableCache:      options.DNSClientOptions.DisableCache,
		DisableExpire:     options.DNSClientOptions.DisableExpire,
		OptimisticTimeout: optimisticTimeout,
		CacheCapacity:     options.DNSClientOptions.CacheCapacity,
		ClientSubnet:      options.DNSClientOptions.ClientSubnet.Build(netip.Prefix{}),
		RDRC: func() adapter.RDRCStore {
			cacheFile := service.FromContext[adapter.CacheFile](ctx)
			if cacheFile == nil {
				return nil
			}
			if !cacheFile.StoreRDRC() {
				return nil
			}
			return cacheFile
		},
		// The SAME generation the reverse mapping uses. One network reset advances one counter, so
		// the two caches cannot disagree about which epoch an answer belongs to.
		NetworkGeneration: router.dnsGeneration,
		// The routing-policy epoch, advanced by every ClearCache. It is a guard separate from the
		// network generation because a `clash_mode` switch is not a network change: the fingerprint and
		// the generation both stay put, and only the policy epoch moves.
		PolicyGeneration: router.policyEpoch,
		// The SAME epoch, wired as a commit guard rather than only as a value to compare. An epoch
		// tells a store whether it is stale; it cannot make that question and the store one step, and
		// ClearCache's purge otherwise lands in the gap between them. See adapter.PolicyStoreGuard.
		PolicyStoreGuard: &router.policyStoreGuard,
		DNSCache: func() adapter.DNSCacheStore {
			cacheFile := service.FromContext[adapter.CacheFile](ctx)
			if cacheFile == nil {
				return nil
			}
			if !cacheFile.StoreDNS() {
				return nil
			}
			cacheFile.SetDisableExpire(options.DNSClientOptions.DisableExpire)
			cacheFile.SetOptimisticTimeout(optimisticTimeout)
			return cacheFile
		},
		Logger: router.logger,
	})
	router.client = router.concreteClient
	if options.ReverseMapping {
		router.dnsReverseMapping = common.Must1(freelru.New[netip.Addr, string](reverseMappingCapacity, maphash.NewHasher[netip.Addr]().Hash32, true))
	}
	return router, nil
}

// AttachCacheStores publishes the client's cache backends before the Box starts any component.
//
// Box.preStart calls this at its top. box.New registers the cache-file service AFTER NewRouter, so
// the stores cannot be built in NewClient; attaching them in box.New itself would also price their
// allocation in the construct stage that the memory gate measures. Start would otherwise be the first
// publisher, and a component started before the dns-router (the provider download is one) can
// already resolve through this client while Start is writing the fields. See
// Client.initializeCaches for the race this closes.
func (r *Router) AttachCacheStores() {
	if r == nil || r.concreteClient == nil {
		return
	}
	r.concreteClient.initializeCaches()
}

func (r *Router) Initialize(rules []option.DNSRule) error {
	r.rawRules = append(r.rawRules[:0], rules...)
	newRules, _, _, err := r.buildRules(false)
	if err != nil {
		return err
	}
	closeRules(newRules)
	return nil
}

func (r *Router) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	monitor := taskmonitor.New(r.logger, C.StartTimeout)
	switch stage {
	case adapter.StartStateStart:
		scope.Add(func() error {
			r.rulesAccess.Lock()
			r.closing = true
			runtimeRules := r.rules
			r.rules = nil
			r.rulesAccess.Unlock()
			closeRules(runtimeRules)
			return nil
		})
		// The history subscription belongs to this box: its goroutine must not outlive the box that
		// started it, and a shutdown must stop consuming events even if the process keeps running.
		scope.Add(r.closeHistory)
		// Resolved here rather than in NewRouter because the manager is constructed AFTER this
		// router (box.go builds the DNS router first and the network manager second), so it is not
		// in the context yet at construction time. By Start it is, and it does not change for the
		// life of the box.
		if networkManager := service.FromContext[adapter.NetworkManager](r.ctx); networkManager != nil {
			r.entryIPv6Presentment, _ = networkManager.(adapter.IPv6EntryPresentmentReader)
		}
		monitor.Start("initialize DNS client")
		r.client.Start()
		monitor.Finish()

		monitor.Start("initialize DNS rules")
		newRules, legacyDNSMode, modeFlags, err := r.buildRules(true)
		monitor.Finish()
		if err != nil {
			return err
		}
		r.rulesAccess.Lock()
		if r.closing {
			r.rulesAccess.Unlock()
			closeRules(newRules)
			return nil
		}
		r.rules = newRules
		r.ruleNeedsPaths = processPathRuleFlags(r.rawRules)
		r.ruleProcessNeeds = processNeedFlags(r.rawRules)
		r.legacyDNSMode = legacyDNSMode
		r.started = true
		r.rulesAccess.Unlock()
		if legacyDNSMode && common.Any(newRules, func(rule adapter.DNSRule) bool { return rule.WithAddressLimit() }) {
			deprecated.Report(r.ctx, deprecated.OptionLegacyDNSAddressFilter)
		}
		if legacyDNSMode && modeFlags.neededFromStrategy {
			deprecated.Report(r.ctx, deprecated.OptionLegacyDNSRuleStrategy)
		}
	}
	return nil
}

func (r *Router) buildRules(startRules bool) ([]adapter.DNSRule, bool, dnsRuleModeFlags, error) {
	for i, ruleOptions := range r.rawRules {
		err := R.ValidateNoNestedDNSRuleActions(ruleOptions)
		if err != nil {
			return nil, false, dnsRuleModeFlags{}, E.Cause(err, "parse dns rule[", i, "]")
		}
	}
	router := service.FromContext[adapter.Router](r.ctx)
	legacyDNSMode, modeFlags, err := resolveLegacyDNSMode(router, r.rawRules, nil)
	if err != nil {
		return nil, false, dnsRuleModeFlags{}, err
	}
	if !legacyDNSMode {
		var validationWarnings []string
		validationWarnings, err = validateLegacyDNSModeDisabledRules(router, r.rawRules, nil)
		if err != nil {
			return nil, false, dnsRuleModeFlags{}, err
		}
		for _, warning := range validationWarnings {
			r.logger.Warn(warning)
		}
	}
	err = validateEvaluateFakeIPRules(r.rawRules, r.transport)
	if err != nil {
		return nil, false, dnsRuleModeFlags{}, err
	}
	newRules := make([]adapter.DNSRule, 0, len(r.rawRules))
	for i, ruleOptions := range r.rawRules {
		var dnsRule adapter.DNSRule
		dnsRule, err = R.NewDNSRule(r.ctx, r.logger, ruleOptions, true, legacyDNSMode)
		if err != nil {
			closeRules(newRules)
			return nil, false, dnsRuleModeFlags{}, E.Cause(err, "parse dns rule[", i, "]")
		}
		newRules = append(newRules, dnsRule)
	}
	if startRules {
		for i, rule := range newRules {
			err = rule.Start()
			if err != nil {
				closeRules(newRules)
				return nil, false, dnsRuleModeFlags{}, E.Cause(err, "initialize DNS rule[", i, "]")
			}
		}
	}
	return newRules, legacyDNSMode, modeFlags, nil
}

func closeRules(rules []adapter.DNSRule) {
	for _, rule := range rules {
		_ = rule.Close()
	}
}

func (r *Router) ValidateRuleSetMetadataUpdate(tag string, metadata adapter.RuleSetMetadata) error {
	if len(r.rawRules) == 0 {
		return nil
	}
	router := service.FromContext[adapter.Router](r.ctx)
	if router == nil {
		return E.New("router service not found")
	}
	overrides := map[string]adapter.RuleSetMetadata{
		tag: metadata,
	}
	r.rulesAccess.RLock()
	started := r.started
	legacyDNSMode := r.legacyDNSMode
	closing := r.closing
	r.rulesAccess.RUnlock()
	if closing {
		return nil
	}
	if !started {
		candidateLegacyDNSMode, _, err := resolveLegacyDNSMode(router, r.rawRules, overrides)
		if err != nil {
			return err
		}
		if !candidateLegacyDNSMode {
			_, err = validateLegacyDNSModeDisabledRules(router, r.rawRules, overrides)
			return err
		}
		return nil
	}
	candidateLegacyDNSMode, flags, err := resolveLegacyDNSMode(router, r.rawRules, overrides)
	if err != nil {
		return err
	}
	if legacyDNSMode {
		if !candidateLegacyDNSMode && flags.disabled {
			_, err = validateLegacyDNSModeDisabledRules(router, r.rawRules, overrides)
			if err != nil {
				return err
			}
			return E.New(deprecated.OptionLegacyDNSAddressFilter.MessageWithLink())
		}
		return nil
	}
	if candidateLegacyDNSMode {
		return E.New(deprecated.OptionLegacyDNSAddressFilter.MessageWithLink())
	}
	_, err = validateLegacyDNSModeDisabledRules(router, r.rawRules, overrides)
	return err
}

// matchDNS walks the legacy rule list. completePaths says whether the walk may run the injected
// process-path completer; the preview calls it with false because a read-only explanation must not
// cause a /proc walk (see PreviewLookup). The last result reports that the walk stopped at a rule
// whose verdict needs a fact the caller did not supply.
func (r *Router) matchDNS(ctx context.Context, rules []adapter.DNSRule, allowFakeIP bool, ruleIndex int, isAddressQuery bool, options *adapter.DNSQueryOptions, completePaths bool) (adapter.DNSTransport, adapter.DNSRule, int, string) {
	metadata := adapter.ContextFrom(ctx)
	if metadata == nil {
		panic("no context")
	}
	var currentRuleIndex int
	if ruleIndex != -1 {
		currentRuleIndex = ruleIndex + 1
	}
	// The path fact is completed at most once per walk: the first rule that needs it triggers the
	// lookup, and every later rule reads the result. A failed lookup is not retried per rule.
	pathsAttempted := false
	for ; currentRuleIndex < len(rules); currentRuleIndex++ {
		currentRule := rules[currentRuleIndex]
		if currentRule.WithAddressLimit() && !isAddressQuery {
			continue
		}
		if !pathsAttempted {
			if completePaths {
				pathsAttempted = r.completeProcessPathsForRule(ctx, metadata, currentRuleIndex)
			} else if need := r.processNeedAt(currentRuleIndex); need != dnsNeedNone && !metadataHasProcessNeed(metadata, need) {
				return nil, currentRule, currentRuleIndex, processNeedDependency(need)
			}
		}
		metadata.ResetRuleCache()
		metadata.DestinationAddressMatchFromResponse = false
		if currentRule.LegacyPreMatch(metadata) {
			if ruleDescription := currentRule.String(); ruleDescription != "" {
				r.logger.DebugContext(ctx, "match[", currentRuleIndex, "] ", currentRule, " => ", currentRule.Action())
			} else {
				r.logger.DebugContext(ctx, "match[", currentRuleIndex, "] => ", currentRule.Action())
			}
			switch action := currentRule.Action().(type) {
			case *R.RuleActionDNSRoute:
				transport, loaded := r.transport.Transport(action.Server)
				if !loaded {
					r.logger.ErrorContext(ctx, "transport not found: ", action.Server)
					continue
				}
				isFakeIP := transport.Type() == C.DNSTypeFakeIP
				if isFakeIP && !allowFakeIP {
					continue
				}
				if action.Strategy != C.DomainStrategyAsIS {
					options.Strategy = action.Strategy
				}
				if isFakeIP || action.DisableCache {
					options.DisableCache = true
				}
				if action.RewriteTTL != nil {
					options.RewriteTTL = action.RewriteTTL
				}
				if action.Timeout > 0 {
					options.Timeout = action.Timeout
				}
				if action.ClientSubnet.IsValid() {
					options.ClientSubnet = action.ClientSubnet
					options.RemoveClientSubnet = false
				}
				if action.RemoveClientSubnet {
					options.ClientSubnet = netip.Prefix{}
					options.RemoveClientSubnet = true
				}
				return transport, currentRule, currentRuleIndex, ""
			case *R.RuleActionDNSRouteOptions:
				if action.Strategy != C.DomainStrategyAsIS {
					options.Strategy = action.Strategy
				}
				if action.DisableCache {
					options.DisableCache = true
				}
				if action.RewriteTTL != nil {
					options.RewriteTTL = action.RewriteTTL
				}
				if action.Timeout > 0 {
					options.Timeout = action.Timeout
				}
				if action.ClientSubnet.IsValid() {
					options.ClientSubnet = action.ClientSubnet
					options.RemoveClientSubnet = false
				}
				if action.RemoveClientSubnet {
					options.ClientSubnet = netip.Prefix{}
					options.RemoveClientSubnet = true
				}
			case *R.RuleActionReject:
				return nil, currentRule, currentRuleIndex, ""
			case *R.RuleActionPredefined:
				return nil, currentRule, currentRuleIndex, ""
			case *R.RuleActionAdblock:
				return nil, currentRule, currentRuleIndex, ""
			}
		}
	}
	transport := r.transport.Default()
	return transport, nil, -1, ""
}

func (r *Router) applyDNSRouteOptions(options *adapter.DNSQueryOptions, routeOptions R.RuleActionDNSRouteOptions) {
	// Strategy is intentionally skipped here. A non-default DNS rule action strategy
	// forces legacy mode via resolveLegacyDNSMode, so this path is only reachable
	// when strategy remains at its default value.
	if routeOptions.DisableCache {
		options.DisableCache = true
	}
	if routeOptions.DisableOptimisticCache {
		options.DisableOptimisticCache = true
	}
	if routeOptions.RewriteTTL != nil {
		options.RewriteTTL = routeOptions.RewriteTTL
	}
	if routeOptions.Timeout > 0 {
		options.Timeout = routeOptions.Timeout
	}
	if routeOptions.ClientSubnet.IsValid() {
		options.ClientSubnet = routeOptions.ClientSubnet
		options.RemoveClientSubnet = false
	}
	if routeOptions.RemoveClientSubnet {
		options.ClientSubnet = netip.Prefix{}
		options.RemoveClientSubnet = true
	}
}

type dnsRouteStatus uint8

const (
	dnsRouteStatusMissing dnsRouteStatus = iota
	dnsRouteStatusSkipped
	dnsRouteStatusResolved
)

func (r *Router) resolveDNSRoute(server string, routeOptions R.RuleActionDNSRouteOptions, allowFakeIP bool, options *adapter.DNSQueryOptions) (adapter.DNSTransport, dnsRouteStatus) {
	transport, loaded := r.transport.Transport(server)
	if !loaded {
		return nil, dnsRouteStatusMissing
	}
	isFakeIP := transport.Type() == C.DNSTypeFakeIP
	if isFakeIP && !allowFakeIP {
		return transport, dnsRouteStatusSkipped
	}
	r.applyDNSRouteOptions(options, routeOptions)
	if isFakeIP {
		options.DisableCache = true
	}
	return transport, dnsRouteStatusResolved
}

func (r *Router) logRuleMatch(ctx context.Context, ruleIndex int, currentRule adapter.DNSRule) {
	if ruleDescription := currentRule.String(); ruleDescription != "" {
		r.logger.DebugContext(ctx, "match[", ruleIndex, "] ", currentRule, " => ", currentRule.Action())
	} else {
		r.logger.DebugContext(ctx, "match[", ruleIndex, "] => ", currentRule.Action())
	}
}

// shouldLogExchangeFailure decides whether a failed exchange deserves an error log.
//
// # Why a reject action is not a failure
//
// A rule that rejects a query has ANSWERED it. That is a deliberate policy decision, reported to the
// caller as an error because DNS has no other way to say "refused", but logging it as an exchange
// failure would fill the log with the expected outcome of every blocked domain - and would make a
// genuinely broken upstream indistinguishable from a policy hit.
//
// Kept as a pure function because the decision is the behaviour; the call itself is one line.
func shouldLogExchangeFailure(result exchangeWithRulesResult) bool {
	return result.err != nil && result.rejectAction == nil
}

// exchangeFailureMessage names the query that failed, without assuming it has a question.
//
// Indexing Question[0] directly would turn a log statement into a panic path if a malformed message
// ever reached here; a diagnostic must not be able to crash the resolver.
func exchangeFailureMessage(message *mDNS.Msg) string {
	if message == nil || len(message.Question) == 0 {
		return "exchange failed for a message with no question"
	}
	return "exchange failed for " + FormatQuestion(message.Question[0].String())
}

type exchangeWithRulesResult struct {
	response     *mDNS.Msg
	transport    adapter.DNSTransport
	rejectAction *R.RuleActionReject
	// rule is the rule that produced a local verdict, when one did. It is carried so the final
	// event can name the decision that terminated the query (see emitFinalQueryEvent).
	rule adapter.DNSRule
	// localAction records that `response` was PRODUCED by a rule action rather than received from
	// an upstream server. It is what lets the dialer-path conversion below mark the rcode error as
	// a verdict, so the router logs a configured answer at Debug instead of reporting it as a
	// failure. See ErrLocalVerdict.
	localAction bool
	// sourceGeneration and hasSourceGeneration carry the DNS environment generation the answer was
	// produced under, straight from the client operation that produced it. A locally synthesized
	// answer and the evaluate-futures path report unknown, which the consumer treats as current.
	sourceGeneration    uint64
	hasSourceGeneration bool
	err                 error
}

const dnsRespondMissingResponseMessage = "respond action requires an evaluated response from a preceding evaluate action"

type dnsRuleWalkState struct {
	ruleIndex        int
	lastLoggedIndex  int
	effectiveOptions adapter.DNSQueryOptions
	anonymousFuture  *dnsEvaluatedFuture
	namedFutures     map[string]*dnsEvaluatedFuture
	namedResponses   map[string]*mDNS.Msg
	namedTransports  map[string]adapter.DNSTransport
	futures          []*dnsEvaluatedFuture
	armedRules       []*dnsArmedRule
	terminalFuture   *dnsEvaluatedFuture
	terminalIndex    int
	wake             chan struct{}
	// pathsAttempted records that the walk already tried to complete the process path. It lives on
	// the state, not on a stack variable, so a suspended walk that resumes does not try again: the
	// first rule that needs the fact triggers one lookup and every later rule - including the rules
	// of the resumed branch - reads that one answer.
	pathsAttempted bool
}

func (s *dnsRuleWalkState) anonymousResponse() *mDNS.Msg {
	if s.anonymousFuture == nil {
		return nil
	}
	return s.anonymousFuture.view()
}

type dnsEvaluatedFuture struct {
	tag       string
	terminal  bool
	transport adapter.DNSTransport
	cancel    context.CancelFunc
	done      chan struct{}
	response  *mDNS.Msg
	err       error
	settled   bool
}

func (f *dnsEvaluatedFuture) resolved() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}

func (f *dnsEvaluatedFuture) view() *mDNS.Msg {
	if !f.resolved() || f.err != nil {
		return nil
	}
	return f.response
}

type dnsArmedRule struct {
	ruleIndex       int
	rule            adapter.DNSRule
	futures         []*dnsEvaluatedFuture
	anonymousFuture *dnsEvaluatedFuture
	bindsAnonymous  bool
	options         adapter.DNSQueryOptions
}

type dnsPendingExchange struct {
	transport adapter.DNSTransport
	options   adapter.DNSQueryOptions
	future    *dnsEvaluatedFuture
}

type dnsWalkSuspension struct {
	await   *dnsEvaluatedFuture
	drain   bool
	pending *dnsPendingExchange
}

func (r *Router) launchDNSEvaluate(ctx context.Context, state *dnsRuleWalkState, tag string, transport adapter.DNSTransport, message *mDNS.Msg, options adapter.DNSQueryOptions) *dnsEvaluatedFuture {
	if state.wake == nil {
		state.wake = make(chan struct{}, 1)
	}
	wake := state.wake
	exchangeCtx, cancel := context.WithCancel(adapter.OverrideContext(ctx))
	future := &dnsEvaluatedFuture{
		tag:       tag,
		transport: transport,
		cancel:    cancel,
		done:      make(chan struct{}),
	}
	state.futures = append(state.futures, future)
	r.client.ExchangeAsync(exchangeCtx, transport, message, r.finalizeExchangeOptions(options), nil, func(response *mDNS.Msg, err error) {
		future.response = response
		future.err = err
		close(future.done)
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	return future
}

func (r *Router) settleDNSFutures(ctx context.Context, message *mDNS.Msg, state *dnsRuleWalkState) {
	for _, future := range state.futures {
		if future.settled || !future.resolved() {
			continue
		}
		future.settled = true
		if future.err != nil && !future.terminal {
			r.logger.ErrorContext(ctx, E.Cause(future.err, "exchange failed for ", FormatQuestion(message.Question[0].String())))
		}
		if future.tag == "" {
			continue
		}
		newResponses := make(map[string]*mDNS.Msg, len(state.namedResponses)+1)
		maps.Copy(newResponses, state.namedResponses)
		newResponses[future.tag] = future.view()
		state.namedResponses = newResponses
		newTransports := make(map[string]adapter.DNSTransport, len(state.namedTransports)+1)
		maps.Copy(newTransports, state.namedTransports)
		newTransports[future.tag] = future.transport
		state.namedTransports = newTransports
	}
}

func cancelDNSFutures(state *dnsRuleWalkState) {
	for _, future := range state.futures {
		future.cancel()
	}
}

func dnsRefusedResponse(message *mDNS.Msg) *mDNS.Msg {
	return &mDNS.Msg{
		MsgHdr: mDNS.MsgHdr{
			Id:       message.Id,
			Rcode:    mDNS.RcodeRefused,
			Response: true,
		},
		Question: []mDNS.Question{message.Question[0]},
	}
}

// applyDefaultDomainStrategy fills the router's configured default into a query that expressed no
// preference of its own.
//
// # Why a caller's forced family suppresses the fill
//
// LookupStrategy is how a caller - and the dual-stack probe - forces ONE family for a work item.
// Writing the router's default into Strategy on top of that creates a disagreement between two
// fields that describe the same decision, and the client resolves a disagreement between two strict
// families as a forbidden item and issues nothing. A complete Lookup from service/resolved
// returned `empty result` with zero queries whenever the default was the opposite family.
//
// The default is a DEFAULT: it may fill an empty Strategy, it may not overrule a decision the caller
// already made. The rule's own strict strategy is unaffected - a rule writes Strategy during the
// walk, after this fill, so a genuine disagreement with the caller's forced family is still reported
// as a forbidden item and still stops the query before the cache and before the wire.
func (r *Router) applyDefaultDomainStrategy(options adapter.DNSQueryOptions) adapter.DNSQueryOptions {
	if options.Strategy == C.DomainStrategyAsIS && options.LookupStrategy == C.DomainStrategyAsIS {
		options.Strategy = r.defaultDomainStrategy
	}
	return options
}

func (r *Router) finalizeExchangeOptions(options adapter.DNSQueryOptions) adapter.DNSQueryOptions {
	return r.applyDefaultDomainStrategy(options)
}

// sourcedLookupClient and sourcedExchangeClient are the DNS client capabilities that report the
// generation an answer was produced under.
//
// They are optional and package-private: adapter.DNSClient is a shared interface with implementers
// outside this package, and adding a method there would break them for a value only this package's
// streaming path consumes. A client without the capability keeps its previous behaviour and reports
// an unknown source, which the consumer treats as current.
type sourcedLookupClient interface {
	lookupWithSource(ctx context.Context, transport adapter.DNSTransport, domain string, options adapter.DNSQueryOptions, responseChecker func(*mDNS.Msg) bool) ([]netip.Addr, uint64, bool, error)
}

type sourcedExchangeClient interface {
	exchangeWithSource(ctx context.Context, transport adapter.DNSTransport, message *mDNS.Msg, options adapter.DNSQueryOptions, responseChecker func(*mDNS.Msg) bool) (*mDNS.Msg, uint64, bool, error)
}

// clientLookupWithSource asks the client for the answer together with its source, degrading to
// "unknown" for a client that cannot report one.
func (r *Router) clientLookupWithSource(ctx context.Context, transport adapter.DNSTransport, domain string, options adapter.DNSQueryOptions, responseChecker func(*mDNS.Msg) bool) ([]netip.Addr, uint64, bool, error) {
	if sourced, isSourced := r.client.(sourcedLookupClient); isSourced {
		return sourced.lookupWithSource(ctx, transport, domain, options, responseChecker)
	}
	addresses, err := r.client.Lookup(ctx, transport, domain, options, responseChecker)
	return addresses, 0, false, err
}

// clientExchangeWithSource is clientLookupWithSource for the rule-walk path, which exchanges a
// message rather than performing a lookup.
func (r *Router) clientExchangeWithSource(ctx context.Context, transport adapter.DNSTransport, message *mDNS.Msg, options adapter.DNSQueryOptions, responseChecker func(*mDNS.Msg) bool) (*mDNS.Msg, uint64, bool, error) {
	if sourced, isSourced := r.client.(sourcedExchangeClient); isSourced {
		return sourced.exchangeWithSource(ctx, transport, message, options, responseChecker)
	}
	response, err := r.client.Exchange(ctx, transport, message, options, responseChecker)
	return response, 0, false, err
}

func (r *Router) walkDNSRules(ctx context.Context, rules []adapter.DNSRule, message *mDNS.Msg, state *dnsRuleWalkState, allowFakeIP bool) (exchangeWithRulesResult, *dnsWalkSuspension) {
	metadata := adapter.ContextFrom(ctx)
	if metadata == nil {
		panic("no context")
	}
	for ; state.ruleIndex < len(rules); state.ruleIndex++ {
		currentRule := rules[state.ruleIndex]
		hasBindings := len(currentRule.MatchResponseTags()) > 0 || currentRule.MatchResponseAnonymous()
		if hasBindings {
			r.settleDNSFutures(ctx, message, state)
			if currentRule.Race() {
				var (
					pendingFutures  []*dnsEvaluatedFuture
					anonymousFuture *dnsEvaluatedFuture
				)
				for _, responseTag := range currentRule.MatchResponseTags() {
					future := state.namedFutures[responseTag]
					if future != nil && !future.resolved() {
						pendingFutures = append(pendingFutures, future)
					}
				}
				bindsAnonymous := currentRule.MatchResponseAnonymous()
				if bindsAnonymous {
					anonymousFuture = state.anonymousFuture
					if anonymousFuture != nil && !anonymousFuture.resolved() {
						pendingFutures = append(pendingFutures, anonymousFuture)
					}
				}
				if len(pendingFutures) > 0 {
					r.logger.DebugContext(ctx, "armed[", state.ruleIndex, "] ", currentRule, " => ", currentRule.Action())
				}
				state.armedRules = append(state.armedRules, &dnsArmedRule{
					ruleIndex:       state.ruleIndex,
					rule:            currentRule,
					futures:         pendingFutures,
					anonymousFuture: anonymousFuture,
					bindsAnonymous:  bindsAnonymous,
					options:         state.effectiveOptions,
				})
				if len(pendingFutures) == 0 {
					sweepResult, sweepPending, committed := r.sweepArmedDNSRules(ctx, message, state, allowFakeIP)
					if committed {
						if sweepPending != nil {
							state.armedRules = nil
							return exchangeWithRulesResult{}, &dnsWalkSuspension{pending: sweepPending}
						}
						return sweepResult, nil
					}
				}
				continue
			}
			var awaitFuture *dnsEvaluatedFuture
			for _, responseTag := range currentRule.MatchResponseTags() {
				future := state.namedFutures[responseTag]
				if future != nil && !future.resolved() {
					awaitFuture = future
					break
				}
			}
			if awaitFuture == nil && currentRule.MatchResponseAnonymous() {
				if future := state.anonymousFuture; future != nil && !future.resolved() {
					awaitFuture = future
				}
			}
			if awaitFuture != nil {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{await: awaitFuture}
			}
		}
		metadata.ResetRuleCache()
		metadata.DNSResponse = state.anonymousResponse()
		metadata.NamedDNSResponses = state.namedResponses
		metadata.DestinationAddressMatchFromResponse = false
		// The modern walk is the production path for every configuration that is not in legacy
		// mode, so this is where a process-path rule must get its fact. Without it the rule is
		// evaluated against nil metadata and silently reads as "does not match", which is the
		// regression that made the deferred completion unreachable for real queries.
		if !state.pathsAttempted {
			state.pathsAttempted = r.completeProcessPathsForRule(ctx, metadata, state.ruleIndex)
		}
		if !currentRule.Match(metadata) {
			continue
		}
		if state.lastLoggedIndex != state.ruleIndex {
			state.lastLoggedIndex = state.ruleIndex
			r.logRuleMatch(ctx, state.ruleIndex, currentRule)
		}
		switch action := currentRule.Action().(type) {
		case *R.RuleActionDNSRouteOptions:
			r.applyDNSRouteOptions(&state.effectiveOptions, *action)
		case *R.RuleActionEvaluate:
			transport, loaded := r.transport.Transport(action.Server)
			if !loaded {
				r.logger.ErrorContext(ctx, "transport not found: ", action.Server)
				if action.Tag == "" {
					state.anonymousFuture = nil
				}
				continue
			}
			if !action.Speculative && len(state.armedRules) > 0 {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
			}
			queryOptions := state.effectiveOptions
			r.applyDNSRouteOptions(&queryOptions, action.RuleActionDNSRouteOptions)
			future := r.launchDNSEvaluate(ctx, state, action.Tag, transport, message, queryOptions)
			if action.Tag == "" {
				state.anonymousFuture = future
			} else {
				if state.namedFutures == nil {
					state.namedFutures = make(map[string]*dnsEvaluatedFuture)
				}
				state.namedFutures[action.Tag] = future
			}
		case *R.RuleActionRespond:
			if len(state.armedRules) > 0 {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
			}
			if responseTag := currentRule.MatchResponseTag(); responseTag != "" {
				namedResponse := state.namedResponses[responseTag]
				if namedResponse == nil {
					return exchangeWithRulesResult{
						err: E.New(dnsRespondMissingResponseMessage),
					}, nil
				}
				return exchangeWithRulesResult{
					response:  namedResponse,
					transport: state.namedTransports[responseTag],
					rule:      currentRule,
				}, nil
			}
			if !hasBindings {
				if future := state.anonymousFuture; future != nil && !future.resolved() {
					return exchangeWithRulesResult{}, &dnsWalkSuspension{await: future}
				}
			}
			response := state.anonymousResponse()
			if response == nil {
				return exchangeWithRulesResult{
					err: E.New(dnsRespondMissingResponseMessage),
				}, nil
			}
			return exchangeWithRulesResult{
				response:  response,
				transport: state.anonymousFuture.transport,
				rule:      currentRule,
			}, nil
		case *R.RuleActionDNSRoute:
			queryOptions := state.effectiveOptions
			transport, status := r.resolveDNSRoute(action.Server, action.RuleActionDNSRouteOptions, allowFakeIP, &queryOptions)
			switch status {
			case dnsRouteStatusMissing:
				r.logger.ErrorContext(ctx, "transport not found: ", action.Server)
				continue
			case dnsRouteStatusSkipped:
				continue
			}
			if len(state.armedRules) > 0 {
				if action.Speculative && state.terminalFuture == nil {
					future := r.launchDNSEvaluate(ctx, state, "", transport, message, queryOptions)
					future.terminal = true
					state.terminalFuture = future
					state.terminalIndex = state.ruleIndex
				}
				return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
			}
			if state.terminalFuture != nil && state.terminalIndex == state.ruleIndex {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{pending: &dnsPendingExchange{transport: state.terminalFuture.transport, future: state.terminalFuture}}
			}
			return exchangeWithRulesResult{}, &dnsWalkSuspension{pending: &dnsPendingExchange{transport: transport, options: queryOptions}}
		case *R.RuleActionReject:
			if len(state.armedRules) > 0 {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
			}
			switch action.Method {
			case C.RuleActionRejectMethodDefault:
				return exchangeWithRulesResult{
					response:     dnsRefusedResponse(message),
					rejectAction: action,
					rule:         currentRule,
				}, nil
			case C.RuleActionRejectMethodDrop:
				return exchangeWithRulesResult{
					rejectAction: action,
					err:          R.ErrDrop,
					rule:         currentRule,
				}, nil
			}
		case *R.RuleActionPredefined:
			if len(state.armedRules) > 0 {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
			}
			return exchangeWithRulesResult{
				response: action.Response(message),
				rule:     currentRule,
				// A response-producing action answers LOCALLY: the name never left this process,
				// so a non-success rcode is the configuration working rather than a failure. See
				// localAction and ErrLocalVerdict. Both actions are marked here because both can
				// answer a non-success rcode, and the router must not report either as a lookup
				// failure.
				localAction: true,
			}, nil
		case *R.RuleActionAdblock:
			// The match already decided this name is advertising, so the answer is built here
			// and the walk ends. No transport is resolved, no query option is applied and no
			// pending exchange is created - reaching this line is the earliest point in the DNS
			// path at which a rule action can produce a response, which is what keeps the first
			// query for an ad name off the wire rather than merely making its answer look right.
			//
			// A deliberately armed rule still drains first, like every other response-producing
			// action: `race` exists so a response-bound rule can decide against a lookup that is
			// already running, and suppressing that lookup here would change what the armed rule
			// observes. The user paid for that query by writing `race`.
			if len(state.armedRules) > 0 {
				return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
			}
			return exchangeWithRulesResult{
				response:    action.Response(message),
				localAction: true,
				rule:        currentRule,
			}, nil
		}
	}
	if len(state.armedRules) > 0 {
		return exchangeWithRulesResult{}, &dnsWalkSuspension{drain: true}
	}
	return exchangeWithRulesResult{}, &dnsWalkSuspension{pending: &dnsPendingExchange{transport: r.transport.Default(), options: state.effectiveOptions}}
}

func (r *Router) exchangeWithRules(ctx context.Context, rules []adapter.DNSRule, message *mDNS.Msg, options adapter.DNSQueryOptions, allowFakeIP bool) exchangeWithRulesResult {
	state := dnsRuleWalkState{effectiveOptions: options, lastLoggedIndex: -1}
	result, suspension := r.walkDNSRules(ctx, rules, message, &state, allowFakeIP)
	if suspension == nil {
		cancelDNSFutures(&state)
		return result
	}
	return r.resumeExchangeWithRules(ctx, rules, message, &state, allowFakeIP, suspension)
}

func (r *Router) resumeExchangeWithRules(ctx context.Context, rules []adapter.DNSRule, message *mDNS.Msg, state *dnsRuleWalkState, allowFakeIP bool, suspension *dnsWalkSuspension) exchangeWithRulesResult {
	defer cancelDNSFutures(state)
	for {
		r.settleDNSFutures(ctx, message, state)
		sweepResult, sweepPending, committed := r.sweepArmedDNSRules(ctx, message, state, allowFakeIP)
		if committed {
			if sweepPending != nil {
				return r.finishPendingExchange(ctx, message, state, sweepPending)
			}
			return sweepResult
		}
		if suspension != nil {
			if suspension.pending != nil {
				return r.finishPendingExchange(ctx, message, state, suspension.pending)
			}
			if (suspension.await != nil && !suspension.await.resolved()) || (suspension.drain && len(state.armedRules) > 0) {
				select {
				case <-state.wake:
				case <-ctx.Done():
					return exchangeWithRulesResult{err: ctx.Err()}
				}
				continue
			}
		}
		var result exchangeWithRulesResult
		result, suspension = r.walkDNSRules(ctx, rules, message, state, allowFakeIP)
		if suspension == nil {
			return result
		}
	}
}

func (r *Router) sweepArmedDNSRules(ctx context.Context, message *mDNS.Msg, state *dnsRuleWalkState, allowFakeIP bool) (exchangeWithRulesResult, *dnsPendingExchange, bool) {
	metadata := adapter.ContextFrom(ctx)
	for index := 0; index < len(state.armedRules); {
		armed := state.armedRules[index]
		ready := true
		for _, future := range armed.futures {
			if !future.resolved() {
				ready = false
				break
			}
		}
		if !ready {
			index++
			continue
		}
		state.armedRules = append(state.armedRules[:index], state.armedRules[index+1:]...)
		metadata.ResetRuleCache()
		if armed.bindsAnonymous {
			if armed.anonymousFuture != nil {
				metadata.DNSResponse = armed.anonymousFuture.view()
			} else {
				metadata.DNSResponse = nil
			}
		} else {
			metadata.DNSResponse = state.anonymousResponse()
		}
		metadata.NamedDNSResponses = state.namedResponses
		metadata.DestinationAddressMatchFromResponse = false
		if !armed.rule.Match(metadata) {
			continue
		}
		r.logRuleMatch(ctx, armed.ruleIndex, armed.rule)
		switch action := armed.rule.Action().(type) {
		case *R.RuleActionRespond:
			var (
				response  *mDNS.Msg
				transport adapter.DNSTransport
			)
			if responseTag := armed.rule.MatchResponseTag(); responseTag != "" {
				response = state.namedResponses[responseTag]
				transport = state.namedTransports[responseTag]
			} else if armed.anonymousFuture != nil {
				response = armed.anonymousFuture.view()
				transport = armed.anonymousFuture.transport
			} else if state.anonymousFuture != nil {
				response = state.anonymousResponse()
				transport = state.anonymousFuture.transport
			}
			if response == nil {
				return exchangeWithRulesResult{
					err: E.New(dnsRespondMissingResponseMessage),
				}, nil, true
			}
			return exchangeWithRulesResult{
				response:  response,
				transport: transport,
			}, nil, true
		case *R.RuleActionDNSRoute:
			queryOptions := armed.options
			transport, status := r.resolveDNSRoute(action.Server, action.RuleActionDNSRouteOptions, allowFakeIP, &queryOptions)
			switch status {
			case dnsRouteStatusMissing:
				r.logger.ErrorContext(ctx, "transport not found: ", action.Server)
				continue
			case dnsRouteStatusSkipped:
				continue
			}
			return exchangeWithRulesResult{}, &dnsPendingExchange{transport: transport, options: queryOptions}, true
		case *R.RuleActionReject:
			switch action.Method {
			case C.RuleActionRejectMethodDefault:
				return exchangeWithRulesResult{
					response:     dnsRefusedResponse(message),
					rejectAction: action,
				}, nil, true
			case C.RuleActionRejectMethodDrop:
				return exchangeWithRulesResult{
					rejectAction: action,
					err:          R.ErrDrop,
				}, nil, true
			}
		case *R.RuleActionPredefined:
			return exchangeWithRulesResult{
				response: action.Response(message),
				// Both response-producing actions are LOCAL verdicts: the name never left this
				// process, so a non-success rcode is the configuration working, not a failure.
				localAction: true,
			}, nil, true
		case *R.RuleActionAdblock:
			return exchangeWithRulesResult{
				response:    action.Response(message),
				localAction: true,
				rule:        armed.rule,
			}, nil, true
		}
	}
	return exchangeWithRulesResult{}, nil, false
}

func (r *Router) finishPendingExchange(ctx context.Context, message *mDNS.Msg, state *dnsRuleWalkState, pending *dnsPendingExchange) exchangeWithRulesResult {
	for _, future := range state.futures {
		if future != pending.future {
			future.cancel()
		}
	}
	if pending.future != nil {
		select {
		case <-pending.future.done:
		case <-ctx.Done():
			return exchangeWithRulesResult{err: ctx.Err()}
		}
		return exchangeWithRulesResult{
			response:  pending.future.view(),
			transport: pending.future.transport,
			err:       pending.future.err,
		}
	}
	response, generation, hasGeneration, err := r.clientExchangeWithSource(adapter.OverrideContext(ctx), pending.transport, message, r.finalizeExchangeOptions(pending.options), nil)
	return exchangeWithRulesResult{
		response:            response,
		transport:           pending.transport,
		sourceGeneration:    generation,
		hasSourceGeneration: hasGeneration,
		err:                 err,
	}
}

func (r *Router) exchangeWithRulesAsync(ctx context.Context, rules []adapter.DNSRule, message *mDNS.Msg, options adapter.DNSQueryOptions, allowFakeIP bool, callback func(result exchangeWithRulesResult)) {
	state := &dnsRuleWalkState{effectiveOptions: options, lastLoggedIndex: -1}
	result, suspension := r.walkDNSRules(ctx, rules, message, state, allowFakeIP)
	if suspension == nil {
		cancelDNSFutures(state)
		callback(result)
		return
	}
	if suspension.pending != nil && suspension.pending.future == nil {
		cancelDNSFutures(state)
		pending := suspension.pending
		r.client.ExchangeAsync(adapter.OverrideContext(ctx), pending.transport, message, r.finalizeExchangeOptions(pending.options), nil, func(response *mDNS.Msg, err error) {
			callback(exchangeWithRulesResult{
				response:  response,
				transport: pending.transport,
				err:       err,
			})
		})
		return
	}
	go func() {
		callback(r.resumeExchangeWithRules(ctx, rules, message, state, allowFakeIP, suspension))
	}()
}

// ResolveStrategy reports the strategy that will actually be applied for the given options.
//
// AsIS means "use this router's default", and only the router knows what that is. A caller that
// must plan or order work with the SAME policy the lookup will use - rather than re-deriving it
// from the raw options - reads it here. Without this, a caller passing AsIS sees only the literal
// value and cannot tell "no preference expressed" from "the default is about to be applied".
func (r *Router) ResolveStrategy(options adapter.DNSQueryOptions) C.DomainStrategy {
	return r.resolveLookupStrategy(options)
}

func (r *Router) resolveLookupStrategy(options adapter.DNSQueryOptions) C.DomainStrategy {
	if options.LookupStrategy != C.DomainStrategyAsIS {
		return options.LookupStrategy
	}
	if options.Strategy != C.DomainStrategyAsIS {
		return options.Strategy
	}
	return r.defaultDomainStrategy
}

func withLookupQueryMetadata(ctx context.Context, qType uint16) context.Context {
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.QueryType = qType
	metadata.QueryClientSubnet = netip.Prefix{}
	metadata.QueryDNSSEC = false
	metadata.IPVersion = 0
	switch qType {
	case mDNS.TypeA:
		metadata.IPVersion = 4
	case mDNS.TypeAAAA:
		metadata.IPVersion = 6
	}
	return ctx
}

func filterAddressesByQueryType(addresses []netip.Addr, qType uint16) []netip.Addr {
	switch qType {
	case mDNS.TypeA:
		return common.Filter(addresses, func(address netip.Addr) bool {
			return address.Is4()
		})
	case mDNS.TypeAAAA:
		return common.Filter(addresses, func(address netip.Addr) bool {
			return address.Is6()
		})
	default:
		return addresses
	}
}

func (r *Router) lookupWithRules(ctx context.Context, rules []adapter.DNSRule, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, uint64, bool, error) {
	strategy := r.resolveLookupStrategy(options)
	lookupOptions := options
	if strategy != C.DomainStrategyAsIS {
		lookupOptions.Strategy = strategy
	}
	if strategy == C.DomainStrategyIPv4Only {
		return r.lookupWithRulesType(ctx, rules, domain, mDNS.TypeA, lookupOptions)
	}
	if strategy == C.DomainStrategyIPv6Only {
		return r.lookupWithRulesType(ctx, rules, domain, mDNS.TypeAAAA, lookupOptions)
	}
	var (
		response4 []netip.Addr
		response6 []netip.Addr
	)
	// The epoch this complete lookup belongs to, captured BEFORE either family is dispatched.
	//
	// A and AAAA are two independent resolutions, and each captures the network generation when its
	// own request is issued. A reset landing between them splits them: A is answered on the network
	// that has been left and AAAA on the one that is current. Both halves are individually
	// well-formed, and the caller receives ONE address set that was never simultaneously true on any
	// network - with nothing in the result distinguishing them.
	//
	// A complete lookup is a single claim about a name, so its halves must share an epoch. The
	// streaming entry point is deliberately different: each family is published as its own
	// observation, so a superseded one simply loses a connection race there.
	lookupEpoch := r.dnsGeneration()

	var group task.Group
	group.Append("exchange4", func(ctx context.Context) error {
		result, _, _, err := r.lookupWithRulesType(ctx, rules, domain, mDNS.TypeA, lookupOptions)
		response4 = result
		return err
	})
	group.Append("exchange6", func(ctx context.Context) error {
		result, _, _, err := r.lookupWithRulesType(ctx, rules, domain, mDNS.TypeAAAA, lookupOptions)
		response6 = result
		return err
	})
	err := group.Run(ctx)
	if len(response4) == 0 && len(response6) == 0 {
		// The combined answer set was never assembled, so there is no single source to name.
		return nil, 0, false, err
	}

	// Refuse a set assembled across an epoch change, before it can be observed as a complete answer.
	//
	// Refusing is the minimal behaviour change: the answer was never valid, so it becomes an error
	// rather than a silently half-stale success. The per-exchange generation guard keeps doing its
	// own job - nothing from a superseded family is cached either way.
	if r.dnsGeneration() != lookupEpoch {
		return nil, 0, false, E.New("network changed while resolving ", domain,
			"; the address families belong to different networks")
	}

	// A complete lookup combines both families into one claim about a name. There is no single
	// producing operation behind the set, so the source is unknown rather than fabricated.
	return sortAddresses(response4, response6, strategy), 0, false, nil
}

func (r *Router) lookupWithRulesType(ctx context.Context, rules []adapter.DNSRule, domain string, qType uint16, options adapter.DNSQueryOptions) ([]netip.Addr, uint64, bool, error) {
	started := time.Now()
	request := &mDNS.Msg{
		MsgHdr: mDNS.MsgHdr{
			RecursionDesired: true,
		},
		Question: []mDNS.Question{{
			Name:   mDNS.Fqdn(domain),
			Qtype:  qType,
			Qclass: mDNS.ClassINET,
		}},
	}
	exchangeResult := r.exchangeWithRules(withLookupQueryMetadata(ctx, qType), rules, request, options, false)
	if exchangeResult.transport == nil {
		// The dialer's lookup is a second production entry, and a local verdict here is just as
		// invisible to the client as one in Exchange: no client exchange runs, so this is its only
		// event. The error/rcode below still tells the caller, unchanged.
		r.emitFinalQueryEvent(started, request, localVerdictSource(exchangeResult), exchangeResult.rule, exchangeResult.response, exchangeResult.err)
	}
	if exchangeResult.rejectAction != nil {
		return nil, 0, false, exchangeResult.rejectAction.Error(ctx)
	}
	if exchangeResult.err != nil {
		return nil, exchangeResult.sourceGeneration, exchangeResult.hasSourceGeneration, exchangeResult.err
	}
	if exchangeResult.response.Rcode != mDNS.RcodeSuccess {
		if exchangeResult.localAction {
			// The rcode came from a rule action, so it is a configured verdict rather than an
			// answer from a server. It is marked so the logging classification can report it at
			// Debug: "the configuration blocked this name" is the feature working, and calling it
			// `lookup failed` for every blocked dial is both wrong and the log-volume cost the
			// action's own documentation reasons about.
			return nil, 0, false, LocalVerdictRcode(RcodeError(exchangeResult.response.Rcode))
		}
		return nil, exchangeResult.sourceGeneration, exchangeResult.hasSourceGeneration,
			RcodeError(exchangeResult.response.Rcode)
	}
	return filterAddressesByQueryType(MessageToAddresses(exchangeResult.response), qType),
		exchangeResult.sourceGeneration, exchangeResult.hasSourceGeneration, nil
}

type dnsExchangeContext struct {
	ctx           context.Context
	rules         []adapter.DNSRule
	legacyDNSMode bool
	metadata      *adapter.InboundContext
	// generation is the network generation this request was issued on.
	generation uint64
}

func (r *Router) prepareExchange(ctx context.Context, message *mDNS.Msg) (*dnsExchangeContext, *mDNS.Msg, error) {
	if r.powerManager != nil {
		recorder := r.powerManager.Recorder()
		if recorder != nil {
			var domain string
			if len(message.Question) == 1 {
				domain = message.Question[0].Name
			}
			recorder.CountDNSQuery(domain)
		}
	}
	if len(message.Question) != 1 {
		r.logger.WarnContext(ctx, "bad question size: ", len(message.Question))
		return nil, &mDNS.Msg{
			MsgHdr: mDNS.MsgHdr{
				Id:       message.Id,
				Response: true,
				Rcode:    mDNS.RcodeFormatError,
			},
			Question: message.Question,
		}, nil
	}
	if isResolverDiscoveryQuery(message.Question[0]) {
		r.logger.DebugContext(ctx, "rejected resolver discovery query ", FormatQuestion(message.Question[0].String()))
		return nil, &mDNS.Msg{
			MsgHdr: mDNS.MsgHdr{
				Id:                 message.Id,
				Response:           true,
				RecursionDesired:   message.RecursionDesired,
				RecursionAvailable: true,
				Rcode:              mDNS.RcodeSuccess,
			},
			Question: message.Question,
		}, nil
	}
	// The entry presentment gate. It sits AFTER the two structural early returns above (a malformed
	// question is a different answer, and a resolver discovery query is not an address question) and
	// BEFORE rule matching, so a suppressed AAAA never reaches a rule, the Hosts transport, the
	// Fake-IP store, an upstream resolver or the cache. See entry_ipv6.go for why the answer is a
	// local NODATA, why only the TUN source is recognised, and why the decision is the committed one
	// rather than a live recomputation.
	if message.Question[0].Qtype == mDNS.TypeAAAA && r.applicationEntrySuppressesIPv6(ctx) {
		r.logger.DebugContext(ctx, "suppressed ipv6 for application query ", FormatQuestion(message.Question[0].String()))
		return nil, appIPv4OnlyNoData(message), nil
	}
	r.rulesAccess.RLock()
	if r.closing {
		r.rulesAccess.RUnlock()
		return nil, nil, E.New("dns router closed")
	}
	rules := r.rules
	legacyDNSMode := r.legacyDNSMode
	r.rulesAccess.RUnlock()
	r.logger.DebugContext(ctx, "exchange ", FormatQuestion(message.Question[0].String()))
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Destination = M.Socksaddr{}
	metadata.QueryType = message.Question[0].Qtype
	metadata.DNSResponse = nil
	metadata.NamedDNSResponses = nil
	metadata.DestinationAddressMatchFromResponse = false
	switch metadata.QueryType {
	case mDNS.TypeA:
		metadata.IPVersion = 4
	case mDNS.TypeAAAA:
		metadata.IPVersion = 6
	}
	metadata.Domain = FqdnToDomain(message.Question[0].Name)
	metadata.QueryClientSubnet = clientSubnetFromMessage(message)
	edns0Option := message.IsEdns0()
	metadata.QueryDNSSEC = edns0Option != nil && edns0Option.Do()
	return &dnsExchangeContext{
		ctx:           ctx,
		rules:         rules,
		legacyDNSMode: legacyDNSMode,
		metadata:      metadata,
		// The generation is captured HERE, when the request is issued.
		//
		// Reading it when the response arrives is not a guard at all: a request in flight across a
		// network change would capture the post-change value, compare it against itself, match, and
		// write into the cache the change had just purged. The comparison has to be against the
		// network the question was asked on.
		generation: r.dnsGeneration(),
	}, nil, nil
}

// dnsGeneration returns the current DNS generation: the network epoch plus the DNS environment
// epoch.
//
// # Why there are two components
//
// The network epoch answers "has a NETWORK transition begun since I captured this". It advances in
// Router.ResetNetwork, and it is the right counter for a changed interface, gateway or SSID.
//
// It is the wrong counter for a change to only the DNS servers or search domains on an UNCHANGED
// interface. Such a change moves nothing the network epoch watches: route/network_environment.go
// hashes the default interface's gateways, the Wi-Fi SSID and the gateway hardware addresses, and
// nothing else; the Darwin monitor that drives it reads an AF_ROUTE socket and emits on a route
// message, which a dnsinfo change is not. So the network epoch does not move, and neither does
// Router.ResetNetwork run.
//
// Every DNS cache except one is nevertheless safe, because Client.environmentHash mixes each
// transport's LIVE environment list into its cache namespace - the exact entry, the NXDOMAIN
// verdict, the RDRC namespace and the persistent key all carry it, so a resolver change separates
// them on its own. The REVERSE MAPPING is the exception: its only namespace is this generation. Its
// purge in Router.ResetNetwork is justified by exactly the case a resolver change IS - "with
// split-horizon or captive-portal DNS the same address can mean a different name on the new
// network" - and a resolver change on the same interface reaches that case without reaching the
// reset.
//
// # What the DNS environment epoch deliberately does NOT do
//
// It does not run the network reset body, does not advance NetworkManager's reset epoch, and does
// not publish anything to runtimecoord. A resolver change is not a network transition: the sockets
// still lead to the right network, and tearing them down for it would kill every active QUIC, H2,
// MASQUE and voice session on a device whose network never changed. Only the DNS layer's own
// ownership epoch moves, plus the one cache that has no other namespace.
//
// # Why the observation happens here rather than at a notification
//
// There is no push to hook. dns/transport/local/systemconfig/source_darwin.go registers a
// notify_register_check token and POLLS it with notify_check; notify_check is not a blocking wait,
// so nothing is woken when the DNS configuration changes and the change becomes visible only when
// something reads it. Reading it here makes every consumer of the generation - the request capture,
// the response ownership check and the reverse mapping guard - observe the environment before it
// acts on the epoch, so no reader can act on a generation that a resolver change has already
// invalidated. It is the same "no debounce, the recompute decides" shape as
// NetworkManager.postUpdateNetworkEnvironment, and it needs no goroutine, timer or extra lock
// ordering.
//
// # Cost
//
// One aggregate observation per generation read, where the DNS path previously observed the issuing
// transport's environment once or twice per query. The transports cache their own reads, so an
// unchanged environment costs one notify_check per transport.
func (r *Router) dnsGeneration() uint64 {
	return r.networkGeneration.Load() + r.observeDNSEnvironment()
}

// DNSGeneration reports the DNS environment generation currently in force.
//
// It exists so the connection layer can tell an answer requested under one environment from the
// environment it is about to dial in. The value is the router's own aggregate (network generation
// plus its DNS environment fingerprint counter) and is deliberately NOT the connection-manager's
// reset epoch: a DNS-only change must not tear down established connections, which is why the two
// are separate counters in the first place.
//
// # Why this reads the counters instead of observing
//
// dnsGeneration - the accessor a QUERY uses - calls observeDNSEnvironment, which takes the router's
// DNS-environment lock and recomputes the fingerprint of every transport's Environment(). That is
// the right cost once per query: observing at issue is what makes a resolver change visible at the
// answer that is about to be stamped.
//
// It is the wrong cost on the connection path. This reporter is read by the candidate scheduler on
// every launch decision of every connection, so a reporter that observed would put a process-wide
// DNS lock and an all-transport scan in the middle of the dial hot path, shared with every
// concurrent DNS query. The counters are already the published truth, and every query has already
// observed the environment before it stamped its answer, so a consumer that reads them sees the same
// value the answer carries and never triggers network observation from a dial.
func (r *Router) DNSGeneration() uint64 {
	return r.networkGeneration.Load() + r.dnsEnvironmentGeneration.Load()
}

// DNSPolicyGeneration reports the routing-policy epoch that namespaces the DNS
// caches. ClearCache advances it on every mode switch or explicit flush, so a
// consumer that memoises decisions derived from DNS answers can drop them even
// though the network generation has not moved.
func (r *Router) DNSPolicyGeneration() uint64 {
	return r.policyGeneration.Load()
}

// dnsGenerationLocked is dnsGeneration for a caller that already holds dnsEnvironmentAccess.
//
// The lock is NOT reentrant, so the two-phase commit in commitReverseMappingAnswers - the one place
// that has to read the epoch and publish under the same acquisition - cannot call dnsGeneration. This
// is the same expression with that one acquisition removed, and it exists so the commit path has no
// second lock to order: the epoch it compares against is read from the counter the invalidation
// advances, while the invalidation cannot run.
func (r *Router) dnsGenerationLocked() uint64 {
	return r.networkGeneration.Load() + r.observeDNSEnvironmentLocked()
}

// observeDNSEnvironment refreshes the aggregate DNS environment fingerprint and returns the DNS
// environment epoch that is current as a result.
//
// The compare, the advance and the read happen under one lock, so the fingerprint and the epoch are
// a single observation: a reader that sees the new epoch has also seen the fingerprint that
// produced it, and no reader can advance the epoch twice for one change.
func (r *Router) observeDNSEnvironment() uint64 {
	if r.transport == nil {
		// A Router built without a transport manager has no DNS environment to observe, and
		// nothing to attribute an answer to either. Degrade to the network epoch alone.
		return r.dnsEnvironmentGeneration.Load()
	}
	// The snapshot is taken INSIDE the lock, and that is load-bearing rather than tidy.
	//
	// Reading the snapshot first and locking only to compare is a lost-update race. Two observers
	// see states A and B; the one that saw B locks first, advances the epoch and stores B; the one
	// still holding A then locks, finds A != B, and stores A on top of it. The next observation of
	// B is a "change" again. The epoch advances twice for one change, and while two observers keep
	// interleaving the stored fingerprint oscillates between A and B and the epoch advances without
	// bound - the reset storm the de-bounce exists to prevent, produced by the de-bounce itself.
	//
	// Held across the transports' Environment() reads, this is a leaf lock: an Environment()
	// implementation reads platform state and does not call back into the router. The cost is that
	// one observation runs at a time; the transports cache their own reads, so an unchanged
	// environment is one notify_check per transport.
	r.dnsEnvironmentAccess.Lock()
	defer r.dnsEnvironmentAccess.Unlock()
	return r.observeDNSEnvironmentLocked()
}

// observeDNSEnvironmentLocked is the body of observeDNSEnvironment, for callers that already hold
// dnsEnvironmentAccess.
//
// Holding the lock is what makes "the fingerprint I compared" and "the epoch I produced" one atomic
// mutation, and it is also what makes the two-phase commit in commitReverseMappingAnswers a single
// decision: while the commit holds this lock, an invalidation cannot advance the epoch or purge
// between its check and its writes.
func (r *Router) observeDNSEnvironmentLocked() uint64 {
	if r.transport == nil {
		// A Router built without a transport manager has no DNS environment to observe, and
		// nothing to attribute an answer to either. Degrade to the network epoch alone.
		return r.dnsEnvironmentGeneration.Load()
	}
	// The FINGERPRINT is recomputed on every observation, because that is what makes a change visible
	// immediately - observing here rather than at the next query is the whole point of this call being
	// on the connection path. The DESCRIPTION is not: it exists to be logged, and it is built only on
	// the two branches that log. See dnsEnvironmentFingerprintOnly for the measurement.
	fingerprint, published := r.dnsEnvironmentFingerprintOnly()
	if !r.dnsEnvironmentObserved {
		// The FIRST observation pins without advancing.
		//
		// It is not a change: there is no previous environment for anything to be stale against.
		// Advancing here would also make the initial epoch depend on whether a query happened to
		// be issued before the first one - a value that must be a property of the network, not of
		// the order in which the box's callers happened to ask. It matches how
		// Client.transportEnvironment pins its own first observation.
		r.dnsEnvironmentObserved = true
		r.dnsEnvironmentFingerprint = fingerprint
		if published {
			description := r.dnsEnvironmentDescriptionFor()
			r.dnsEnvironmentDescription = description
			r.logger.Debug("pinned DNS environment: ", description)
		}
		return r.dnsEnvironmentGeneration.Load()
	}
	if fingerprint == r.dnsEnvironmentFingerprint {
		// A duplicate or reordered notification carrying the same information. This is the
		// de-bounce: notify_check documents false positives, and the platform repeats itself, but
		// a repeated notification is not a state change and must not cost an epoch.
		return r.dnsEnvironmentGeneration.Load()
	}
	// This branch logs, so this is one of the two places the description is worth building.
	//
	// The field is read here rather than only written. It is documented as "the human-readable form of
	// the last observed fingerprint, kept only for the log line a change emits", and until this was
	// wired up nothing read it at all: both branches computed the description into a local, stored it,
	// and logged the LOCAL, so every change paid for a string that no one could observe. Reporting the
	// previous environment alongside the new one is what a change line is for - "the resolver set moved"
	// is far less useful than "it moved from A to B".
	previousDescription := r.dnsEnvironmentDescription
	description := r.dnsEnvironmentDescriptionFor()
	r.dnsEnvironmentFingerprint = fingerprint
	r.dnsEnvironmentDescription = description
	r.dnsEnvironmentGeneration.Add(1)
	epoch := r.dnsEnvironmentGeneration.Load()
	// The reverse mapping is the one DNS cache with no environment component in its key, so it is
	// the one that has to be purged here. With split-horizon or captive-portal DNS the same address
	// can mean a different name on the new resolver set, which is the reason Router.ResetNetwork
	// purges it for a network change; a resolver change reaches the same case without a network
	// change.
	//
	// The other caches - the exact entry, the NXDOMAIN verdict, the RDC namespace and the
	// persistent key - are namespaced by Client.environmentHash, which already mixes the
	// transport's environment list in. Purging them here would additionally discard entries that
	// are still correct for the old resolver set and are simply no longer reachable, and would make
	// a resolver change far more expensive than it needs to be.
	if r.dnsReverseMapping != nil {
		r.dnsReverseMapping.Purge()
	}
	r.logger.Info("DNS environment changed, advancing DNS generation to ", epoch,
		": ", description, " (was: ", previousDescription, ")")
	return epoch
}

// dnsEnvironmentFingerprintNow builds the aggregate fingerprint of every transport's published DNS
// environment, and reports whether any transport published one at all.
//
// A transport that publishes an EMPTY list contributes nothing, which is the same rule
// Client.environmentHash applies when it decides that a transport with no list of its own is
// namespaced by the network alone. Keeping the two consistent by construction is what lets this
// fingerprint stand in for "the DNS namespace the caches are about to use".
//
// The transports are sorted by TAG, because Transports() is backed by a map and map iteration order
// is not a property of the environment. Within one transport the published order is SIGNIFICANT, for
// two reasons that agree:
//
//   - Client.environmentHash hashes the list in order, so a reordered list is already a different
//     cache namespace. A fingerprint that ignored the order would leave the reverse mapping and the
//     in-flight generation guards on the old epoch while the caches had already moved to the new
//     namespace - the epoch would be WEAKER than the namespace it is supposed to bound;
//   - the order is resolution semantics, not bookkeeping. A transport that still expands a search
//     list walks it in order (dhcp's nameList through ExchangeNames, and the pushed lists of
//     OpenVPN/OpenConnect/Tailscale), and a transport walks its server list in order, so the same
//     addresses in a different order can produce a different answer. The local transport's own
//     name-list expansion was removed upstream (3f2a908d7, ancestor of this tree), so
//     systemconfig.Config.NameList no longer exists here and this router does not expand.
//
// The cost of being order-sensitive is that a platform returning its resolver list in a
// nondeterministically shuffled order would advance an epoch on every read. That risk is real and is
// stated rather than hidden; the measured behaviour of both readers this tree has - dnsinfo's
// nameserver array and resolv.conf's lines - is index-stable for an unchanged configuration, and
// TestDuplicateDNSEnvironmentNotificationDoesNotAdvanceWithoutBound asserts that a stably re-read
// environment does not advance.
// environmentHashEntry mixes one (tag, entry) pair into a digest.
//
// It is FNV-1a over the NUL-separated pair, written by hand into the running offset basis instead of
// through a `hash.Hash`, because this runs for every transport on every observation and the
// interface costs two allocations per call. The arithmetic is the same one fnv.New64a performs.
func environmentHashEntry(offset uint64, tag string, entry string) uint64 {
	const (
		offsetBasis = 14695981039346656037
		prime       = 1099511628211
	)
	if offset == 0 {
		offset = offsetBasis
	}
	for index := range len(tag) {
		offset ^= uint64(tag[index])
		offset *= prime
	}
	offset ^= 0
	offset *= prime
	for index := range len(entry) {
		offset ^= uint64(entry[index])
		offset *= prime
	}
	offset ^= 0
	offset *= prime
	return offset
}

// dnsEnvironmentFingerprintOnly computes the aggregate fingerprint of every transport's published DNS
// environment, and reports whether any transport published one at all.
//
// # Why this is separate from the description
//
// The fingerprint must be recomputed on EVERY observation, because that is what makes a change visible
// immediately - the whole point of observing here rather than waiting for the next query. The
// DESCRIPTION is different: it exists only to be logged, and only when the fingerprint actually
// changes (or on the very first pin). Building it on every call meant a sort, a slice and a
// strings.Join of every transport's entries for every direct-IP connection, and this function is
// called from `LookupReverseMapping` on that path.
//
// MEASURED, same machine, same build, before and after: 1 transport 360 ns / 5 allocs -> 36 ns / 0
// allocs; 8 transports 2.27 us / 23 allocs; 32 transports 8.27 us / 73 allocs. The old shape was that
// O(transports) work with O(transports) allocation, per connection.
func (r *Router) dnsEnvironmentFingerprintOnly() (uint64, bool) {
	if r.transport == nil {
		return 0, false
	}
	// The aggregate is order-INVARIANT across transports, because Transports() is backed by a map and
	// map iteration order is not a property of the environment. It is ORDER-SENSITIVE within one
	// transport's own list, because Client.environmentHash hashes that list in order and the order is
	// resolution semantics rather than bookkeeping - see the note on the description builder.
	//
	// A single running FNV cannot be order-invariant across transports, so each entry is mixed with a
	// per-entry operation and the results are combined with XOR: the combination is commutative, so two
	// transports contributing in either order produce the same aggregate.
	var combined uint64
	var published bool
	for _, transport := range r.transport.Transports() {
		environmentTransport, withEnvironment := transport.(adapter.DNSTransportWithEnvironment)
		if !withEnvironment {
			continue
		}
		environment := environmentTransport.Environment()
		if len(environment) == 0 {
			continue
		}
		published = true
		tag := transport.Tag()
		// One running digest per TRANSPORT keeps the within-transport order significant.
		var digest uint64
		for _, entry := range environment {
			digest = environmentHashEntry(digest, tag, entry)
		}
		combined ^= digest
	}
	if !published {
		return 0, false
	}
	return combined, true
}

// dnsEnvironmentDescriptionFor builds the log-safe description of the current environment.
//
// It is called only when the fingerprint has changed or is being pinned, which is the only time the
// description is read.
func (r *Router) dnsEnvironmentDescriptionFor() string {
	if r.transport == nil {
		return ""
	}
	type publishedEnvironment struct {
		tag     string
		entries []string
	}
	var published []publishedEnvironment
	for _, transport := range r.transport.Transports() {
		environmentTransport, withEnvironment := transport.(adapter.DNSTransportWithEnvironment)
		if !withEnvironment {
			continue
		}
		environment := environmentTransport.Environment()
		if len(environment) == 0 {
			continue
		}
		published = append(published, publishedEnvironment{tag: transport.Tag(), entries: environment})
	}
	if len(published) == 0 {
		return ""
	}
	slices.SortFunc(published, func(a publishedEnvironment, b publishedEnvironment) int {
		return strings.Compare(a.tag, b.tag)
	})
	// The description is log-safe: a NUL byte in a log line truncates it in every consumer, which is
	// why the hash above and this string are built separately.
	descriptions := make([]string, 0, len(published))
	for _, environment := range published {
		for _, entry := range environment.entries {
			descriptions = append(descriptions, environment.tag+"="+entry)
		}
	}
	return strings.Join(descriptions, ", ")
}

// dnsEnvironmentFingerprintNow builds both, for the callers that need the description anyway.
func (r *Router) dnsEnvironmentFingerprintNow() (uint64, string, bool) {
	fingerprint, published := r.dnsEnvironmentFingerprintOnly()
	if !published {
		return 0, "", false
	}
	return fingerprint, r.dnsEnvironmentDescriptionFor(), true
}

// reverseMappingAnswer is one address-to-name mapping learned from a DNS answer.
type reverseMappingAnswer struct {
	address  netip.Addr
	domain   string
	lifetime time.Duration
}

// reverseMappingAnswersFrom extracts the address-to-name pairs a response carries.
//
// A, AAAA and the ipv4hint/ipv6hint values of HTTPS and SVCB records all say the same thing - an
// address the resolver attributed to an owner name - so all of them are recorded here. The service
// records are not expanded for their ALPN/target/priority data: only their ADDRESS hints belong in a
// cache whose key is an address.
//
// Fake-IP answers are excluded HERE rather than at the write: a fake address is a local stand-in for
// a name, not something a resolver said the name means, so it must never enter the one cache route
// policy reads as "what this address really is".
//
// Records with a non-positive TTL are excluded for the same reason, one step further down the
// lifetime scale: the resolver said this answer is not cacheable at all, and the cache this feeds
// treats a ZERO lifetime as "never expire" (freelru stores it without an expiry, so neither the read
// nor PurgeExpired ever removes it). Skipping the record here is what keeps "do not cache" from
// becoming "keep forever". A positive TTL answer is unaffected.
func reverseMappingAnswersFrom(response *mDNS.Msg, transport adapter.DNSTransport) []reverseMappingAnswer {
	if response == nil || len(response.Answer) == 0 {
		return nil
	}
	if transport != nil && transport.Type() == C.DNSTypeFakeIP {
		return nil
	}
	var answers []reverseMappingAnswer
	for _, answer := range response.Answer {
		switch record := answer.(type) {
		case *mDNS.A:
			answers = appendReverseMappingAnswer(answers, M.AddrFromIP(record.A), record.Hdr.Name, record.Hdr.Ttl)
		case *mDNS.AAAA:
			answers = appendReverseMappingAnswer(answers, M.AddrFromIP(record.AAAA), record.Hdr.Name, record.Hdr.Ttl)
		case *mDNS.HTTPS:
			// HTTPS is a distinct type that embeds SVCB (github.com/miekg/dns svcb.go), and RFC 9460
			// makes everything valid for SVCB valid for it; the address hints live in the shared
			// Value list.
			answers = appendReverseMappingHintAnswers(answers, record.Hdr.Name, record.Hdr.Ttl, record.Value)
		case *mDNS.SVCB:
			answers = appendReverseMappingHintAnswers(answers, record.Hdr.Name, record.Hdr.Ttl, record.Value)
		}
	}
	return answers
}

// appendReverseMappingAnswer appends one address-to-name mapping unless the resolver said the record
// is not cacheable. Keeping the TTL guard here rather than at the caller means every record shape
// goes through it.
func appendReverseMappingAnswer(answers []reverseMappingAnswer, address netip.Addr, name string, ttl uint32) []reverseMappingAnswer {
	if ttl <= 0 {
		return answers
	}
	return append(answers, reverseMappingAnswer{
		address:  address,
		domain:   FqdnToDomain(name),
		lifetime: time.Duration(ttl) * time.Second,
	})
}

// appendReverseMappingHintAnswers expands an HTTPS/SVCB record's ipv4hint and ipv6hint values into
// mappings under the record's owner name and TTL.
//
// The hints carry the same evidence an A/AAAA answer carries, and this repository already reads them
// for route matching (adapter.DNSResponseAddresses, adapter/inbound.go:269-300), so the parsing path
// is not new. An IP literal in a hint maps through Unmap, exactly as route's destination address is
// unmapped before LookupReverseMapping, so an IPv4 hint cannot miss the key the router reads. Invalid
// addresses are skipped: unlike an A/AAAA field, a hint is a general net.IP and a malformed record
// must not put an unusable key into the cache.
func appendReverseMappingHintAnswers(answers []reverseMappingAnswer, name string, ttl uint32, values []mDNS.SVCBKeyValue) []reverseMappingAnswer {
	if ttl <= 0 {
		return answers
	}
	lifetime := time.Duration(ttl) * time.Second
	appendAddress := func(address netip.Addr) {
		if !address.IsValid() {
			return
		}
		answers = append(answers, reverseMappingAnswer{
			address:  address,
			domain:   FqdnToDomain(name),
			lifetime: lifetime,
		})
	}
	for _, value := range values {
		switch hint := value.(type) {
		case *mDNS.SVCBIPv4Hint:
			for _, ip := range hint.Hint {
				appendAddress(M.AddrFromIP(ip).Unmap())
			}
		case *mDNS.SVCBIPv6Hint:
			for _, ip := range hint.Hint {
				appendAddress(M.AddrFromIP(ip))
			}
		}
	}
	return answers
}

// recordReverseMappingFrom records a mapping only if the response still belongs to the resolver set it
// was asked on.
//
// The generation is captured when the REQUEST is issued and re-checked here, but the check alone is
// not the guard: it is the check TOGETHER WITH the write, under one lock, that makes this atomic
// against the invalidation protocol.
//
// # Why the check and the write cannot be two steps
//
// Everything that retires this cache - observeDNSEnvironment for a resolver/search-domain change,
// ResetNetwork for a network transition - advances an epoch and then purges, and both do it under
// dnsEnvironmentAccess. Read-then-write with nothing in between is not a guard against them: the
// purge lands in the gap, clears a cache the write has not filled yet, and the write then adds the
// answer it was supposed to retire. What route-rule matching reads afterwards is a name learned from
// resolvers the device is no longer using, which is the exact outcome ResetNetwork's purge exists to
// prevent.
//
// # What the locked section establishes
//
// The epoch is re-read from the same counter the invalidation advances, inside the lock that
// invalidation holds while it advances it and purges. So either the invalidation happened first - the
// epoch moved, the answers are refused, nothing is written - or the write happened first, and the
// purge that follows removes exactly what it wrote. There is no third ordering.
//
// # Cost
//
// One acquisition of the lock this path already takes for its observation. The answers are extracted
// before the lock, so only the comparison and the writes are inside it, and the writes are bounded by
// the number of A/AAAA records in one response.
func (r *Router) recordReverseMappingFrom(message *mDNS.Msg, response *mDNS.Msg, transport adapter.DNSTransport, generation uint64) {
	if r.dnsReverseMapping == nil {
		return
	}
	if len(message.Question) == 0 {
		return
	}
	answers := reverseMappingAnswersFrom(response, transport)
	if len(answers) == 0 {
		return
	}
	r.commitReverseMappingAnswers(answers, generation, r.policyEpoch())
}

// commitReverseMappingAnswers publishes a response's answers if, and only if, BOTH captured epochs are
// still current at the moment of publication.
//
// The comparison and the writes are one decision because they are made while holding
// dnsEnvironmentAccess: that is the lock the invalidation protocol - observeDNSEnvironment's advance
// and Purge, and ResetNetwork's - is performed under, so no invalidation can be interleaved between
// this check and these writes. See recordReverseMappingFrom for why that matters.
//
// # Why the policy epoch is checked here as well
//
// dnsEnvironmentAccess serialises the NETWORK invalidation protocol. `Router.ClearCache` - the
// `clash_mode` switch and `POST /dns/flush` - purges this same cache, but it advances policyGeneration
// rather than the network generation, and it is the policy epoch that says which resolver set produced
// an answer. Without the comparison below, an answer that was already authorised under the retired
// policy could be published after ClearCache's purge had completed, so route matching would read a name
// learned from the resolvers the switch moved away from - the same defect class as the cache-commit
// window, on the cache whose only purpose is to feed route rules.
//
// This IS atomic, unlike the DNS client cache's, because ClearCache purges this cache under the same
// dnsEnvironmentAccess this critical section holds. So one comparison inside the section is enough
// here; the client needs the store guard because its purge is not on this lock's critical path.
//
// The lock covers the two things it may cover here and nothing else: reading the counters and
// publishing already-extracted answers into the cache. Nothing inside the critical section calls out,
// waits, or takes another lock.
func (r *Router) commitReverseMappingAnswers(answers []reverseMappingAnswer, generation uint64, policy uint64) {
	// The seam sits at the START of the commit protocol, and that is the only place it can sit.
	//
	// Everything this protocol excludes - purging the cache, advancing an epoch - has to happen while
	// this side is stopped, and every one of those operations takes dnsEnvironmentAccess itself. A
	// seam held INSIDE the critical section would deadlock the invalidation instead of interleaving
	// with it, and would prove nothing about the ordering. Held here, a test establishes the exact
	// ordering the protocol is a claim about: the recording side has passed every pre-lock step, and
	// the invalidation runs to completion before the guarded comparison is made.
	if hook := r.testReverseMappingRecordHook; hook != nil {
		hook(answers, generation)
	}
	r.dnsEnvironmentAccess.Lock()
	comparison := r.dnsGenerationLocked()
	policyComparison := r.policyEpoch()
	// The second seam sits AFTER the comparison has been evaluated and while the critical section is
	// still held, which is the only way to hold open the window that ResetNetwork's generation bump
	// used to leave.
	//
	// The window was not between two lock acquisitions - the comparison and the writes were already
	// one critical section - it was inside the counter itself: ResetNetwork advanced
	// networkGeneration with a plain atomic add that took no lock, so a comparison could read the NEW
	// value while the purge that belongs to it had not run yet. A capture evaluated there matched, and
	// its answer - asked for under the network being left - was written after a purge that had not
	// happened yet and before the one that would remove it. A seam that stops after the comparison
	// therefore observes exactly the state that combination produced.
	//
	// It is a test seam, not a model: it reports the value the comparison produced and lets a test run
	// a real ResetNetwork from the other side. Nil in production.
	if hook := r.testReverseMappingComparisonHook; hook != nil {
		hook(generation, comparison)
	}
	if generation != comparison {
		r.dnsEnvironmentAccess.Unlock()
		return
	}
	// The routing policy that produced these answers must still be the one in force. ClearCache advances
	// this counter and purges this cache under the same lock, so the comparison and the purge cannot
	// interleave: either the purge ran first, the counter moved, and nothing is written here, or this
	// write happened first and that purge removes it.
	if policy != policyComparison {
		r.dnsEnvironmentAccess.Unlock()
		return
	}
	for _, answer := range answers {
		r.dnsReverseMapping.AddWithLifetime(answer.address, answer.domain, answer.lifetime)
	}
	r.dnsEnvironmentAccess.Unlock()
}

func (r *Router) exchangeLegacy(ctx context.Context, exchangeCtx *dnsExchangeContext, message *mDNS.Msg, options adapter.DNSQueryOptions) (*mDNS.Msg, adapter.DNSTransport, error) {
	var (
		transport adapter.DNSTransport
		rule      adapter.DNSRule
		ruleIndex int
	)
	ruleIndex = -1
	for {
		dnsCtx := adapter.OverrideContext(ctx)
		dnsOptions := options
		transport, rule, ruleIndex, _ = r.matchDNS(ctx, exchangeCtx.rules, true, ruleIndex, isAddressQuery(message), &dnsOptions, true)
		if rule != nil {
			switch action := rule.Action().(type) {
			case *R.RuleActionReject:
				switch action.Method {
				case C.RuleActionRejectMethodDefault:
					return &mDNS.Msg{
						MsgHdr: mDNS.MsgHdr{
							Id:       message.Id,
							Rcode:    mDNS.RcodeRefused,
							Response: true,
						},
						Question: []mDNS.Question{message.Question[0]},
					}, nil, nil
				case C.RuleActionRejectMethodDrop:
					return nil, nil, R.ErrDrop
				}
			case *R.RuleActionPredefined:
				return action.Response(message), nil, nil
			case *R.RuleActionAdblock:
				// Same local answer as the modern walk. Legacy mode is selected by an address
				// filter, not by the action, so an adblock rule can land in either path and both
				// must terminate before the client.
				return action.Response(message), nil, nil
			}
		}
		responseCheck := addressLimitResponseCheck(rule, exchangeCtx.metadata)
		response, err := r.client.Exchange(dnsCtx, transport, message, r.finalizeExchangeOptions(dnsOptions), responseCheck)
		var rejected bool
		if err != nil {
			if errors.Is(err, ErrResponseRejectedCached) {
				rejected = true
				r.logger.DebugContext(ctx, E.Cause(err, "response rejected for ", FormatQuestion(message.Question[0].String())), " (cached)")
			} else if errors.Is(err, ErrResponseRejected) {
				rejected = true
				r.logger.DebugContext(ctx, E.Cause(err, "response rejected for ", FormatQuestion(message.Question[0].String())))
			} else if len(message.Question) > 0 {
				r.logger.ErrorContext(ctx, E.Cause(err, "exchange failed for ", FormatQuestion(message.Question[0].String())))
			} else {
				r.logger.ErrorContext(ctx, E.Cause(err, "exchange failed for <empty query>"))
			}
		}
		if responseCheck != nil && rejected {
			continue
		}
		return response, transport, err
	}
}

func (r *Router) Exchange(ctx context.Context, message *mDNS.Msg, options adapter.DNSQueryOptions) (*mDNS.Msg, error) {
	started := time.Now()
	exchangeCtx, earlyResponse, err := r.prepareExchange(ctx, message)
	if exchangeCtx == nil {
		// A structural early answer (a malformed question, a resolver-discovery query, an entry
		// policy suppression) never reaches the client, so this is its only event.
		if err == nil && earlyResponse != nil {
			r.emitFinalQueryEvent(started, message, QuerySourceLocal, nil, earlyResponse, nil)
		}
		return earlyResponse, err
	}
	ctx = exchangeCtx.ctx
	permit, gateErr := r.admitQuery(ctx)
	if gateErr != nil {
		return nil, gateErr
	}
	defer permit.Release()
	var (
		response    *mDNS.Msg
		transport   adapter.DNSTransport
		localSource = QuerySourceLocal
		localRule   adapter.DNSRule
	)
	if options.Transport != nil {
		transport = options.Transport
		response, err = r.client.Exchange(ctx, transport, message, r.finalizeExchangeOptions(options), nil)
	} else if !exchangeCtx.legacyDNSMode {
		exchangeResult := r.exchangeWithRules(ctx, exchangeCtx.rules, message, options, true)
		response, transport, err = exchangeResult.response, exchangeResult.transport, exchangeResult.err
		if shouldLogExchangeFailure(exchangeResult) {
			r.logger.ErrorContext(ctx, E.Cause(err, exchangeFailureMessage(message)))
		}
		localSource, localRule = localVerdictSource(exchangeResult), exchangeResult.rule
	} else {
		response, transport, err = r.exchangeLegacy(ctx, exchangeCtx, message, options)
		localSource = legacyLocalVerdictSource(response, err)
	}
	if transport == nil {
		// No client exchange ran, so this verdict has no attempt event of its own. Emitting it here
		// is what makes a local REFUSED visible in the event stream and the bounded history.
		r.emitFinalQueryEvent(started, message, localSource, localRule, response, err)
	}
	if err != nil {
		return nil, err
	}
	r.recordReverseMappingFrom(message, response, transport, exchangeCtx.generation)
	return response, nil
}

// ExchangeAsync starts a DNS exchange asynchronously AFTER it has been admitted.
//
// # It is not non-blocking at the call boundary
//
// Admission is synchronous: this call may wait in the query gate's queue for up to the gate's wait
// budget before it returns, and a refusal invokes the callback before returning. Once admitted, the
// exchange itself runs asynchronously and the permit stays held until the callback fires (success,
// error or a callback short-circuit). Callers must therefore:
//
//   - not treat a return from ExchangeAsync as "the query was started";
//   - not assume the callback runs on another goroutine or after the return - a refusal and a
//     client that completes synchronously both invoke it before ExchangeAsync returns;
//   - not hold a lock across the call that the callback needs.
//
// The callback is expected exactly once by the client contract. This router releases the permit
// through sync.Once, so a misbehaving transport that calls back twice cannot release it twice.
func (r *Router) ExchangeAsync(ctx context.Context, message *mDNS.Msg, options adapter.DNSQueryOptions, callback func(response *mDNS.Msg, err error)) {
	started := time.Now()
	exchangeCtx, earlyResponse, err := r.prepareExchange(ctx, message)
	if exchangeCtx == nil {
		if err == nil && earlyResponse != nil {
			r.emitFinalQueryEvent(started, message, QuerySourceLocal, nil, earlyResponse, nil)
		}
		callback(earlyResponse, err)
		return
	}
	ctx = exchangeCtx.ctx
	permit, gateErr := r.admitQuery(ctx)
	if gateErr != nil {
		callback(nil, gateErr)
		return
	}
	// The permit is released exactly once, on whichever path completes the exchange. releaseOnce is
	// what makes "a callback is called twice by a misbehaving transport" unable to double-release.
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(permit.Release)
	}
	if options.Transport != nil {
		transport := options.Transport
		r.client.ExchangeAsync(ctx, transport, message, r.finalizeExchangeOptions(options), nil, func(response *mDNS.Msg, exchangeErr error) {
			defer release()
			r.finishExchangeAsync(message, transport, response, exchangeErr, exchangeCtx.generation, callback)
		})
	} else if !exchangeCtx.legacyDNSMode {
		r.exchangeWithRulesAsync(ctx, exchangeCtx.rules, message, options, true, func(result exchangeWithRulesResult) {
			defer release()
			if shouldLogExchangeFailure(result) {
				r.logger.ErrorContext(ctx, E.Cause(result.err, exchangeFailureMessage(message)))
			}
			if result.transport == nil {
				r.emitFinalQueryEvent(started, message, localVerdictSource(result), result.rule, result.response, result.err)
			}
			r.finishExchangeAsync(message, result.transport, result.response, result.err, exchangeCtx.generation, callback)
		})
	} else {
		go func() {
			defer release()
			response, transport, exchangeErr := r.exchangeLegacy(ctx, exchangeCtx, message, options)
			if transport == nil {
				r.emitFinalQueryEvent(started, message, legacyLocalVerdictSource(response, exchangeErr), nil, response, exchangeErr)
			}
			r.finishExchangeAsync(message, transport, response, exchangeErr, exchangeCtx.generation, callback)
		}()
	}
}

func (r *Router) finishExchangeAsync(message *mDNS.Msg, transport adapter.DNSTransport, response *mDNS.Msg, err error, generation uint64, callback func(response *mDNS.Msg, err error)) {
	if err != nil {
		callback(nil, err)
		return
	}
	r.recordReverseMappingFrom(message, response, transport, generation)
	callback(response, nil)
}

func (r *Router) Lookup(ctx context.Context, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, error) {
	addresses, _, _, err := r.lookupWithSource(ctx, domain, options)
	return addresses, err
}

// lookupWithSource is Lookup plus the DNS environment generation the answer was actually produced
// under.
//
// The stamp travels from the client operation that produced the answer (see
// Client.lookupWithSource), not from a read taken around this call: rule matching, transport
// selection and the transport's own hooks all run between a caller-side read and the exchange, and a
// generation advanced there would make the published stamp older than the answer's source - which
// demotes a current candidate as if it belonged to the environment the flow had already left.
//
// A locally synthesized answer (a predefined rule, an adblock verdict, a rule rejection) and the
// evaluate-futures path report unknown, and the consumer treats unknown as current.
func (r *Router) lookupWithSource(ctx context.Context, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, uint64, bool, error) {
	r.rulesAccess.RLock()
	if r.closing {
		r.rulesAccess.RUnlock()
		return nil, 0, false, E.New("dns router closed")
	}
	rules := r.rules
	legacyDNSMode := r.legacyDNSMode
	r.rulesAccess.RUnlock()
	// Lookup is the other public entry into the client. It does not pass through Exchange (it has
	// its own rule walk and may combine two family exchanges), so it needs the same query budget;
	// otherwise a flow burst that resolves names for dialing would still create unbounded query work
	// while the Exchange path was correctly bounded. The permit is held across the whole lookup:
	// the two families of a complete lookup are one caller's work.
	permit, gateErr := r.admitQuery(ctx)
	if gateErr != nil {
		return nil, 0, false, gateErr
	}
	defer permit.Release()
	var (
		responseAddrs       []netip.Addr
		sourceGeneration    uint64
		hasSourceGeneration bool
		err                 error
	)
	printResult := func() {
		emptyResult := err == nil && len(responseAddrs) == 0
		if emptyResult {
			err = E.New("empty result")
		}
		if err != nil {
			if errors.Is(err, ErrResponseRejectedCached) {
				r.logger.DebugContext(ctx, "response rejected for ", domain, " (cached)")
			} else if errors.Is(err, ErrResponseRejected) {
				r.logger.DebugContext(ctx, "response rejected for ", domain)
			} else if R.IsRejected(err) {
				r.logger.DebugContext(ctx, "lookup rejected for ", domain)
			} else if errors.Is(err, ErrNotCached) {
				r.logger.DebugContext(ctx, "cache-only lookup missed for ", domain)
			} else if IsLocalVerdict(err) {
				// A rule action answered this lookup: the name was blocked on purpose, so the
				// verdict is the configuration working and belongs at Debug. It is checked AFTER
				// the reject/cache branches so those keep their own messages, and it is checked
				// rather than inferred so a genuine upstream failure still takes its own branch.
				r.logger.DebugContext(ctx, "lookup blocked by a rule for ", domain)
			} else if IsNXDomain(err) {
				// An upstream NXDOMAIN is a normal negative answer, not a resolver fault. The caller
				// still receives the error (RCODE, negative cache and dial behaviour are unchanged);
				// only its log level moves. The predicate requires EVERY leaf to be NXDOMAIN, so a
				// mixed A=NXDOMAIN/AAAA=SERVFAIL or NXDOMAIN+timeout error stays at Error.
				r.logger.DebugContext(ctx, E.Cause(err, "lookup failed for ", domain))
			} else if emptyResult && options.QuietEmptyFamilyResult {
				// One family of a dual-stack probe answered "no records of this type". That is the
				// normal outcome for a name published only as A or only as AAAA - it happened on
				// every connection to a hosts-resolved outbound server - so it belongs at Debug.
				// The error is still returned and still published per family; the caller that
				// combines both families decides whether the lookup failed.
				r.logger.DebugContext(ctx, "no addresses for ", domain)
			} else {
				r.logger.ErrorContext(ctx, E.Cause(err, "lookup failed for ", domain))
			}
		}
		if err != nil {
			err = E.Cause(err, "lookup ", domain)
		}
	}
	r.logger.DebugContext(ctx, "lookup domain ", domain)
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Destination = M.Socksaddr{}
	metadata.Domain = FqdnToDomain(domain)
	metadata.DNSResponse = nil
	metadata.NamedDNSResponses = nil
	metadata.DestinationAddressMatchFromResponse = false
	if options.Transport != nil {
		transport := options.Transport
		// A FakeIP server ANSWERS a name with a synthetic address it invents, and the caller of this
		// function is a dialer: the result is dialled. Every other path that could put a fakeip server
		// in front of a real address already refuses it - the rule walk skips a fakeip transport when
		// allowFakeIP is false (:411, :507), the manager refuses it as a default (:228) and refuses to
		// replace one (:224), the evaluate action refuses it outright (:2427), and its answers are kept
		// out of the reverse mapping (:1621). This branch was the one that did not, and a caller that
		// names one explicitly - `domain_resolver` on an outbound, or route.default_domain_resolver -
		// therefore received the fake address as though it were real.
		//
		// MEASURED before this check: Lookup("leak.test", Transport=fakeip) returned [198.18.0.1] with no
		// error, while the router's own store mapped 198.18.0.1 back to "leak.test" - so the address
		// handed to the dialer was one only this process can interpret, and the reverse mapping that
		// would have identified it is excluded for exactly that reason one screen up.
		//
		// Refusing rather than falling through is the same choice the evaluate action makes, and for the
		// same reason: the configuration names a server that cannot answer this question, so the honest
		// answer is an error that names it rather than a different server's answer.
		if transport.Type() == C.DNSTypeFakeIP {
			return nil, 0, false, E.New("domain resolver ", transport.Tag(),
				" is a fakeip server: a fakeip server answers with a synthetic address that is only ",
				"meaningful inside this process, so it cannot resolve a destination that will be dialled")
		}
		options = r.applyDefaultDomainStrategy(options)
		responseAddrs, sourceGeneration, hasSourceGeneration, err = r.clientLookupWithSource(ctx, transport, domain, options, nil)
	} else if !legacyDNSMode {
		responseAddrs, sourceGeneration, hasSourceGeneration, err = r.lookupWithRules(ctx, rules, domain, options)
	} else {
		var (
			transport adapter.DNSTransport
			rule      adapter.DNSRule
			ruleIndex int
		)
		ruleIndex = -1
		for {
			dnsCtx := adapter.OverrideContext(ctx)
			dnsOptions := options
			transport, rule, ruleIndex, _ = r.matchDNS(ctx, rules, false, ruleIndex, true, &dnsOptions, true)
			if rule != nil {
				switch action := rule.Action().(type) {
				case *R.RuleActionReject:
					return nil, 0, false, &R.RejectedError{Cause: action.Error(ctx)}
				case *R.RuleActionPredefined:
					responseAddrs = nil
					if action.Rcode != mDNS.RcodeSuccess {
						err = RcodeError(action.Rcode)
					} else {
						err = nil
						for _, answer := range action.Answer {
							switch record := answer.(type) {
							case *mDNS.A:
								responseAddrs = append(responseAddrs, M.AddrFromIP(record.A))
							case *mDNS.AAAA:
								responseAddrs = append(responseAddrs, M.AddrFromIP(record.AAAA))
							}
						}
					}
					goto response
				case *R.RuleActionAdblock:
					// This path resolves for a dialer, so there is no message to answer: the
					// verdict can only surface as the error the caller already understands for
					// "this name has no address", which is what NXDOMAIN means to a lookup.
					//
					// Marked as a local verdict for the same reason the modern path marks it: the
					// rcode is this router's configured answer, and the logging classification
					// must not report it as a lookup failure. The error STRING is unchanged, so a
					// caller that prints it sees exactly what it saw before.
					responseAddrs = nil
					err = LocalVerdictRcode(RcodeError(mDNS.RcodeNameError))
					goto response
				}
			}
			responseCheck := addressLimitResponseCheck(rule, metadata)
			dnsOptions = r.applyDefaultDomainStrategy(dnsOptions)
			responseAddrs, sourceGeneration, hasSourceGeneration, err = r.clientLookupWithSource(dnsCtx, transport, domain, dnsOptions, responseCheck)
			if responseCheck == nil || err == nil {
				break
			}
			printResult()
		}
	}
response:
	printResult()
	if len(responseAddrs) > 0 {
		r.logger.InfoContext(ctx, "lookup succeed for ", domain, ": ", strings.Join(F.MapToString(responseAddrs), " "))
	}
	return responseAddrs, sourceGeneration, hasSourceGeneration, err
}

func isResolverDiscoveryQuery(question mDNS.Question) bool {
	return question.Qtype == mDNS.TypeSVCB && len(question.Name) > 5 && strings.EqualFold(question.Name[:5], "_dns.")
}

func isAddressQuery(message *mDNS.Msg) bool {
	for _, question := range message.Question {
		if question.Qtype == mDNS.TypeA || question.Qtype == mDNS.TypeAAAA || question.Qtype == mDNS.TypeHTTPS {
			return true
		}
	}
	return false
}

func addressLimitResponseCheck(rule adapter.DNSRule, metadata *adapter.InboundContext) func(response *mDNS.Msg) bool {
	if rule == nil || !rule.WithAddressLimit() {
		return nil
	}
	responseMetadata := *metadata
	return func(response *mDNS.Msg) bool {
		checkMetadata := responseMetadata
		return rule.MatchAddressLimit(&checkMetadata, response)
	}
}

// ClearCache drops every cached DNS answer, including the reverse mapping.
//
// The reverse-mapping purge is performed under dnsEnvironmentAccess, which is the third invalidation
// source and the only one that advances no epoch at all. It therefore has nothing else to order it
// against a concurrent commit: the commit holds this lock across its epoch comparison and its writes,
// so a purge taken outside it can land in the middle of that critical section and be undone by the
// write that follows - an entry surviving a completed ClearCache. Taking the lock makes the two
// mutually exclusive, so either the purge runs first and the commit's own comparison decides, or the
// commit completes first and this purge removes what it wrote.
//
// # Why this also advances the policy epoch
//
// `clashmode.Manager.SetMode` calls this precisely because a `clash_mode` DNS rule routes the same
// question to a different DNS server per mode. The purge alone was not enough for that caller: a query
// already in flight when the switch happened finishes AFTER the purge, and its answer - produced by
// the server the switch moved away from - was then stored under a key the new mode also reads, so the
// new mode served it. Measured in TestAnInFlightAnswerFromTheOldModeIsNotServedUnderTheNewMode, not
// reasoned about.
//
// The epoch is what makes "asked under the old policy" observable to the store path. It does NOT make
// a clear a request barrier: nothing is cancelled, nothing waits, no in-flight exchange is disturbed.
// The answer is still delivered to the caller that asked for it - a DNS answer is a dated observation
// about a name, and the caller's question was legitimate. Only its RECORDING is declined, because the
// routing decision behind it no longer holds.
//
// A manual `POST /dns/flush` with no mode change keeps its best-effort meaning: it still empties the
// cache and still refuses to be a barrier, and the only thing that changes for it is that an answer
// arriving from a query that was already in flight is not re-inserted after the flush the user asked
// for - which is what the user asked for.
//
// The advance happens BEFORE the purge, so a query that captures the new epoch necessarily starts
// after the invalidation and its answer describes the new policy.
// TrimExpiredCaches is the cheapest DNS reclaim: remove entries whose lifetime has lapsed, and
// nothing the read path could still serve.
//
// # Why the exact cache is trimmed by the client, not here
//
// The client owns the optimistic policy, so it is the only layer that can decide whether a lapsed
// entry is still serviceable. An optimistic deployment answers inside its optimistic window; purging
// those entries would be correctness-preserving but latency-visible, and a memory pass must not
// silently turn chance-to-reuse into an upstream query. See Client.TrimExpiredCaches.
//
// The reverse mapping has no such exception: an expired mapping is never returned. Its purge takes
// dnsEnvironmentAccess for the same reason ClearCache does - the commit protocol holds that lock
// across its epoch comparison and writes, so a purge outside it could land in the middle and be
// undone by the write that follows.
func (r *Router) TrimExpiredCaches() int {
	trimmed := 0
	if r.concreteClient != nil {
		trimmed += r.concreteClient.TrimExpiredCaches()
	}
	if r.dnsReverseMapping != nil {
		r.dnsEnvironmentAccess.Lock()
		before := r.dnsReverseMapping.Len()
		r.dnsReverseMapping.PurgeExpired()
		after := r.dnsReverseMapping.Len()
		r.dnsEnvironmentAccess.Unlock()
		if after < before {
			trimmed += before - after
		}
	}
	return trimmed
}

// TrimMemoryCache is the DNS-router entry point for a pressure shrink. The exact answer cache and
// the name-level negative cache share one byte ledger and are shrunk together by
// Client.TrimMemoryCache; see that method and adapter.MemoryCacheTrimReceipt for the contract.
//
// The reverse-mapping cache is not byte-budgeted. Only entries already past their lifetime are
// dropped here, under the same dnsEnvironmentAccess TrimExpiredCaches uses; valid mappings stay,
// and the count is reported separately (ReverseMappingExpired) because its bytes are unknown and
// deliberately not guessed. Nothing here advances policyGeneration or networkGeneration, touches
// the persistent DNSCacheStore or FakeIP state, cancels an in-flight query, or calls the platform
// /system DNS hooks - that is the Router.ClearCache path, and this one must remain safe to call
// from a memory scheduler.
func (r *Router) TrimMemoryCache(targetBytes int64) adapter.MemoryCacheTrimReceipt {
	var receipt adapter.MemoryCacheTrimReceipt
	if r.concreteClient != nil {
		receipt = r.concreteClient.TrimMemoryCache(targetBytes)
	} else {
		receipt.TargetBytes = targetBytes
		receipt.Reason = adapter.MemoryCacheTrimReasonNoMemoryCache
	}
	if receipt.Executed && r.dnsReverseMapping != nil {
		r.dnsEnvironmentAccess.Lock()
		before := r.dnsReverseMapping.Len()
		r.dnsReverseMapping.PurgeExpired()
		after := r.dnsReverseMapping.Len()
		r.dnsEnvironmentAccess.Unlock()
		if after < before {
			receipt.ReverseMappingExpired = before - after
		}
	}
	return receipt
}

// TrimMemoryCacheIfGeneration is the generation-checked trim used by the memory director. The
// expected pair is the one the caller observed when it selected the action (MemoryCacheStats or
// the trim receipt); a different current pair returns Executed=false / stale-generation without
// touching the limit, entries, ledger or reverse mapping.
//
// The generation comparison and the ledger change are one owner critical section. Lock order:
// policyStoreGuard -> dnsEnvironmentAccess -> Client.cacheBudgetAccess.
//
//   - policyStoreGuard (write) stops ClearCache's policyGeneration advance and purge;
//   - dnsEnvironmentAccess stops ResetNetwork's networkGeneration advance and the
//     observeDNSEnvironment fingerprint advance;
//   - Client.cacheBudgetAccess makes the limit change and evictions atomic against stores and
//     ClearCache, exactly like the ordinary trim.
//
// Existing DNS paths never nest those three in the opposite order: the Client generation
// callbacks are read only after cacheBudgetAccess is released precisely because the router
// network accessor takes dnsEnvironmentAccess. The new path therefore reads only
// dnsGenerationLocked() (the already-locked variant) and the policy atomic while it holds the
// locks, and never calls the callbacks underneath cacheBudgetAccess.
func (r *Router) TrimMemoryCacheIfGeneration(targetBytes int64, policyGeneration, networkGeneration uint64) adapter.MemoryCacheTrimReceipt {
	if r.concreteClient == nil {
		return adapter.MemoryCacheTrimReceipt{TargetBytes: targetBytes, Reason: adapter.MemoryCacheTrimReasonNoMemoryCache}
	}
	r.policyStoreGuard.Lock()
	defer r.policyStoreGuard.Unlock()
	r.dnsEnvironmentAccess.Lock()
	currentNetworkGeneration := r.dnsGenerationLocked()
	currentPolicyGeneration := r.policyGeneration.Load()
	if currentPolicyGeneration != policyGeneration || currentNetworkGeneration != networkGeneration {
		r.dnsEnvironmentAccess.Unlock()
		return adapter.MemoryCacheTrimReceipt{
			TargetBytes:       targetBytes,
			Reason:            adapter.MemoryCacheTrimReasonStaleGeneration,
			PolicyGeneration:  currentPolicyGeneration,
			NetworkGeneration: currentNetworkGeneration,
		}
	}
	client := r.concreteClient
	client.cacheBudgetAccess.Lock()
	receipt := client.trimMemoryCacheLocked(targetBytes)
	client.cacheBudgetAccess.Unlock()
	receipt.PolicyGeneration = policyGeneration
	receipt.NetworkGeneration = networkGeneration
	if receipt.Executed && r.dnsReverseMapping != nil {
		before := r.dnsReverseMapping.Len()
		r.dnsReverseMapping.PurgeExpired()
		after := r.dnsReverseMapping.Len()
		if after < before {
			receipt.ReverseMappingExpired = before - after
		}
	}
	r.dnsEnvironmentAccess.Unlock()
	return receipt
}

// PublishMemoryCachePermit publishes an execution permit. A permit with Gate set names the shared
// atomic gate that the scheduler's state-owning path already wrote directly under its own lock;
// this call is then an idempotent notification (and may be delayed without weakening authority).
// A Gate-less permit keeps the legacy owner-private CAS loop (refusing an older
// PermissionVersion). Neither path takes an owner lock or the budget Authority lock.
func (r *Router) PublishMemoryCachePermit(permit adapter.MemoryCacheExecutionPermit) {
	if permit.Gate != nil {
		// The scheduler's state-owning path already wrote this gate directly under its own lock.
		// This notification is idempotent: the gate ignores an equal/older PermissionVersion.
		// A delayed or blocked notification cannot hide the newer permit from the owner.
		r.memoryDirectorPermitGateRef.Store(permit.Gate)
		permit.Gate.Publish(permit)
		return
	}
	for {
		current := r.memoryDirectorPermit.Load()
		if current != nil && current.PermissionVersion >= permit.PermissionVersion {
			return
		}
		if r.memoryDirectorPermit.CompareAndSwap(current, &permit) {
			return
		}
	}
}

// RevokeMemoryCachePermit withdraws the current execution permission, including the shared gate
// named by the latest gate-based permit seen here. Any trim/restore not yet past its owner-lock
// comparison is refused; one that already passed it is an action started and reports its real
// receipt. The timer's direct gate.Revoke under its own lock remains the production boundary.
func (r *Router) RevokeMemoryCachePermit() {
	r.memoryDirectorPermit.Store(nil)
	if gate := r.memoryDirectorPermitGateRef.Load(); gate != nil {
		gate.Revoke()
	}
}

// memoryDirectorCurrentPermit returns the authorization value the owner must compare with the
// carried permit. A gate-based permit is checked against the shared gate the scheduler writes
// directly under its own state lock; nil/Gate-less permits keep the legacy private-slot path.
func (r *Router) memoryDirectorCurrentPermit(carried adapter.MemoryCacheExecutionPermit) *adapter.MemoryCacheExecutionPermit {
	if carried.Gate != nil {
		current, ok := carried.Gate.Current()
		if !ok {
			return nil
		}
		return &current
	}
	return r.memoryDirectorPermit.Load()
}

// SetMemoryCachePermitAcceptedTestHook installs (or, with nil, removes) a test-only hook that
// runs after a permit-aware trim/restore passed its owner-lock gates and before its first ledger
// mutation. service/oomkiller's integration tests use it to publish a revocation with the same
// lock-free PublishMemoryCachePermit the scheduler uses, proving that an action which already
// started reports its real receipt. Production never sets it.
func (r *Router) SetMemoryCachePermitAcceptedTestHook(hook func()) {
	r.testMemoryCachePermitAcceptedHook = hook
}

// TrimMemoryCacheWithPermit is the memory-director trim contract: under the owner locks the
// currently published permit must equal the carried permit, the current policy/network generations
// must equal the permit's resource generations, and the level must be Armed or Critical (both
// bands may trim the rebuildable cache; restore still requires below Critical). Only then does
// the client ledger change (while the same locks are held). The permit check and the mutation
// are one boundary: a revocation published before the check wins and changes nothing; one
// published after the check is after the action started and the real receipt is returned.
//
// Lock order is the same as TrimMemoryCacheIfGeneration: policyStoreGuard -> dnsEnvironmentAccess
// -> Client.cacheBudgetAccess. The permit itself is a lock-free atomic load, so no scheduler or
// Authority lock is ever acquired here.
func (r *Router) TrimMemoryCacheWithPermit(targetBytes int64, permit adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt {
	if r.concreteClient == nil {
		return adapter.MemoryCacheTrimReceipt{TargetBytes: targetBytes, Reason: adapter.MemoryCacheTrimReasonNoMemoryCache}
	}
	r.policyStoreGuard.Lock()
	defer r.policyStoreGuard.Unlock()
	r.dnsEnvironmentAccess.Lock()
	currentNetworkGeneration := r.dnsGenerationLocked()
	currentPolicyGeneration := r.policyGeneration.Load()
	currentPermit := r.memoryDirectorCurrentPermit(permit)
	if currentPermit == nil || *currentPermit != permit {
		r.dnsEnvironmentAccess.Unlock()
		return adapter.MemoryCacheTrimReceipt{
			TargetBytes:       targetBytes,
			Reason:            adapter.MemoryCacheTrimReasonPermissionRevoked,
			PolicyGeneration:  currentPolicyGeneration,
			NetworkGeneration: currentNetworkGeneration,
		}
	}
	if currentPolicyGeneration != permit.PolicyGeneration || currentNetworkGeneration != permit.NetworkGeneration {
		r.dnsEnvironmentAccess.Unlock()
		return adapter.MemoryCacheTrimReceipt{
			TargetBytes:       targetBytes,
			Reason:            adapter.MemoryCacheTrimReasonStaleGeneration,
			PolicyGeneration:  currentPolicyGeneration,
			NetworkGeneration: currentNetworkGeneration,
		}
	}
	if permit.Level != uint8(resourceguard.LevelArmed) && permit.Level != uint8(resourceguard.LevelCritical) {
		r.dnsEnvironmentAccess.Unlock()
		return adapter.MemoryCacheTrimReceipt{
			TargetBytes:       targetBytes,
			Reason:            adapter.MemoryCacheTrimReasonPermissionRevoked,
			PolicyGeneration:  currentPolicyGeneration,
			NetworkGeneration: currentNetworkGeneration,
		}
	}
	if hook := r.testMemoryCachePermitAcceptedHook; hook != nil {
		// Test seam: all gates passed and the owner has started. A revocation published from here
		// is deliberately TOO LATE to undo this action; the real receipt below must describe it.
		hook()
	}
	client := r.concreteClient
	client.cacheBudgetAccess.Lock()
	receipt := client.trimMemoryCacheLocked(targetBytes)
	client.cacheBudgetAccess.Unlock()
	receipt.PolicyGeneration = permit.PolicyGeneration
	receipt.NetworkGeneration = permit.NetworkGeneration
	if receipt.Executed && r.dnsReverseMapping != nil {
		before := r.dnsReverseMapping.Len()
		r.dnsReverseMapping.PurgeExpired()
		after := r.dnsReverseMapping.Len()
		if after < before {
			receipt.ReverseMappingExpired = before - after
		}
	}
	r.dnsEnvironmentAccess.Unlock()
	return receipt
}

// RestoreMemoryCacheBudgetWithPermit is the restore half of the same execution contract. It
// accepts Normal or Armed permits (below Critical), checks the same published permit and resource
// generations under the same owner locks, and refuses without any limit change when revoked. The
// hook sits after all checks and before the limit is touched, exactly like the trim half.
func (r *Router) RestoreMemoryCacheBudgetWithPermit(permit adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt {
	if r.concreteClient == nil {
		return adapter.MemoryCacheTrimReceipt{Reason: adapter.MemoryCacheTrimReasonNoMemoryCache}
	}
	r.policyStoreGuard.Lock()
	defer r.policyStoreGuard.Unlock()
	r.dnsEnvironmentAccess.Lock()
	currentNetworkGeneration := r.dnsGenerationLocked()
	currentPolicyGeneration := r.policyGeneration.Load()
	currentPermit := r.memoryDirectorCurrentPermit(permit)
	if currentPermit == nil || *currentPermit != permit ||
		currentPolicyGeneration != permit.PolicyGeneration || currentNetworkGeneration != permit.NetworkGeneration ||
		permit.Level > uint8(resourceguard.LevelArmed) {
		// Keep stale-generation distinct from a withdrawn permission, as in the trim half.
		reason := adapter.MemoryCacheTrimReasonPermissionRevoked
		if currentPermit != nil && *currentPermit == permit &&
			(currentPolicyGeneration != permit.PolicyGeneration || currentNetworkGeneration != permit.NetworkGeneration) {
			reason = adapter.MemoryCacheTrimReasonStaleGeneration
		}
		r.dnsEnvironmentAccess.Unlock()
		return adapter.MemoryCacheTrimReceipt{
			Reason:            reason,
			PolicyGeneration:  currentPolicyGeneration,
			NetworkGeneration: currentNetworkGeneration,
		}
	}
	if hook := r.testMemoryCachePermitAcceptedHook; hook != nil {
		hook()
	}
	client := r.concreteClient
	client.cacheBudgetAccess.Lock()
	receipt := client.restoreMemoryCacheBudgetLocked()
	client.cacheBudgetAccess.Unlock()
	receipt.PolicyGeneration = permit.PolicyGeneration
	receipt.NetworkGeneration = permit.NetworkGeneration
	r.dnsEnvironmentAccess.Unlock()
	return receipt
}

// RestoreMemoryCacheBudget returns the effective DNS cache byte limit to the configured maximum
// after a TrimMemoryCache. It is delegated unchanged to the client and touches nothing else.
func (r *Router) RestoreMemoryCacheBudget() adapter.MemoryCacheTrimReceipt {
	if r.concreteClient == nil {
		return adapter.MemoryCacheTrimReceipt{Reason: adapter.MemoryCacheTrimReasonNoMemoryCache}
	}
	return r.concreteClient.RestoreMemoryCacheBudget()
}

// MemoryCacheStats is the read-only snapshot behind the memory director's DNS cache candidate.
func (r *Router) MemoryCacheStats() adapter.MemoryCacheStats {
	if r.concreteClient == nil {
		return adapter.MemoryCacheStats{}
	}
	return r.concreteClient.MemoryCacheStats()
}

func (r *Router) ClearCache() {
	// The epoch advance and the purge are ONE step with respect to a policy-guarded cache commit.
	//
	// Without the write access below, a commit that had already passed its epoch check could write
	// between the advance and the purge - or after both - and the entry it wrote would be live under the
	// epoch that rejected it. With it, the commit is either entirely before this section, in which case
	// the purge below removes what it wrote, or entirely after it, in which case its own epoch check
	// (re-read inside the guard) fails and it writes nothing.
	//
	// What this deliberately does NOT do: it does not wait for in-flight exchanges, cancel them, or
	// make the clear a barrier they must pass. Only a commit takes the read side, and only for the
	// duration of one cache insert, so no DNS query waits on a clear and no clear waits on a query that
	// is not committing.
	r.policyStoreGuard.Lock()
	defer r.policyStoreGuard.Unlock()
	r.policyGeneration.Add(1)
	r.client.ClearCache()
	if r.platformInterface != nil {
		r.platformInterface.ClearDNSCache()
	}
	if r.ctx != nil {
		if networkManager := service.FromContext[adapter.NetworkManager](r.ctx); networkManager != nil {
			networkManager.FlushSystemDNSCache()
		}
	}
	if r.dnsReverseMapping != nil {
		r.dnsEnvironmentAccess.Lock()
		r.dnsReverseMapping.Purge()
		r.dnsEnvironmentAccess.Unlock()
	}
}

// policyStoreGuard implements adapter.PolicyStoreGuard over the router's policy epoch.
//
// It is a reader/writer lock rather than a plain mutex because a DNS cache commit happens once per
// upstream exchange, while a clear is a control-plane event: many commits may hold the read side at the
// same time, and a clear waits only for the ones already inside a cache insert.
//
// # Why the epoch is read through a pointer rather than through the guard's own copy
//
// The guard must compare against the counter ClearCache advances. A copy taken when the guard was built
// would be a fixed epoch, and every comparison against it would be a comparison against the past. The
// pointer is wired at construction (`NewRouter` assigns `policyStoreGuard.router`, and the harnesses
// that build a Router literal do the same). A nil router is a construction error rather than a state
// the query path has to survive: PolicyStoreEpoch panics with that sentence instead of faulting.
type policyStoreGuard struct {
	router *Router
	access sync.RWMutex
}

func (g *policyStoreGuard) PolicyStoreEpoch() uint64 {
	// Read while the read side is held, so the value cannot be withdrawn between the check and the
	// write it authorises.
	return g.router.policyEpoch()
}

func (g *policyStoreGuard) StoreUnderPolicy(commit func()) {
	g.access.RLock()
	defer g.access.RUnlock()
	commit()
}

// Lock and Unlock are the invalidation side: the whole of "advance the policy epoch and purge every
// cache that epoch namespaces" runs between them, so no guarded commit can be in flight across it.
func (g *policyStoreGuard) Lock() {
	g.access.Lock()
}

func (g *policyStoreGuard) Unlock() {
	g.access.Unlock()
}

// policyEpoch is the current routing-policy epoch, exposed to the client.
func (r *Router) policyEpoch() uint64 {
	return r.policyGeneration.Load()
}

// LookupReverseMapping answers "what name does this address mean".
//
// # Why it observes the DNS environment before it reads
//
// This is the only reader of a DNS cache that is not namespaced by the live environment: the exact
// entry, the NXDOMAIN verdict, the RDRC namespace and the persistent key all mix
// Client.environmentHash in, so a resolver change separates them by construction. This cache is
// guarded by the generation alone, and the generation only moves when SOMETHING observes the
// environment.
//
// observeDNSEnvironment is called from the query path - prepareExchange, the response ownership check
// and the reverse mapping commit - so a resolver change is noticed at the next DNS request. That is
// not good enough for this caller: route/route.go reads this mapping while matching a connection that
// needs no DNS request at all (a literal destination address, or a name already known), so between
// the change and the first new query a route rule could match on a name learned from the previous
// resolver set. Reading without observing is a read of the retired epoch.
//
// # Cost
//
// One observation, which is a mutex, a loop over the transports and an FNV hash over the entries they
// publish. The transports cache their own platform reads, so an unchanged environment is a cached
// value per transport; a change advances the epoch and purges here rather than at the next query.
// This is the same observation dnsGeneration already performs several times per DNS exchange, moved
// onto the connection path, and it is what makes the epoch a property of the environment rather than
// of who happened to ask.
func (r *Router) LookupReverseMapping(ip netip.Addr) (string, bool) {
	if r.dnsReverseMapping == nil {
		return "", false
	}
	// The observation and the read are ONE critical section.
	//
	// Observing first and reading afterwards is not the same guarantee: an invalidation that completes
	// between the two - observeDNSEnvironment's advance and purge, or ResetNetwork's - leaves this
	// read looking at a cache the invalidation has already retired, and the caller cannot tell. Holding
	// dnsEnvironmentAccess across both makes the pair atomic against exactly those steps, because they
	// are the ones that perform their advance and their purge under this same lock.
	//
	// The lock covers the observation and one cache read and nothing else: no transport reset, no DNS
	// query, no I/O, no callback, and nothing that can re-enter this router.
	r.dnsEnvironmentAccess.Lock()
	defer r.dnsEnvironmentAccess.Unlock()
	r.observeDNSEnvironmentLocked()
	domain, loaded := r.dnsReverseMapping.Get(ip)
	return domain, loaded
}

func (r *Router) ResetNetwork() {
	// The epoch and the reverse mapping's retirement are ONE step, and that is the ordering this
	// function's barrier semantics require.
	//
	// # Why the advance and the purge belong together
	//
	// Advancing first is what makes every capture taken before the reset stale - a request in flight
	// compared its captured generation against the still-current value and was accepted, refilling the
	// cache the purge had just cleared. But advancing first is only half of it: the purge is the other
	// half, and while the two were separate steps a capture taken between them was accepted into a
	// cache whose purge was still pending.
	//
	// That interleaving is real and the commit cannot defend against it on its own. The commit holds
	// dnsEnvironmentAccess across its comparison and its writes, so an invalidation either completes
	// before the comparison (nothing is written) or starts after the writes (the purge removes them).
	// The gap's generation bump, however, is a plain atomic add that takes no lock, so a capture read
	// between the bump and the purge saw the NEW counter value and matched it - and its answer, asked
	// for under the network being left, landed in the cache after the purge that was supposed to retire
	// it. Moving the purge next to the advance, under dnsEnvironmentAccess, closes that: the commit's
	// comparison and this pair are now mutually exclusive, so a capture that matched before the pair
	// has its write purged by it, and a capture that reads after the pair belongs to the new network.
	//
	// # What deliberately did NOT change
	//
	// The observable order the reset promises is preserved: the epoch advances FIRST, so the barrier
	// holds from its first instruction; the transports are reset AFTER it; the environment is re-pinned
	// after that. The purge moved from the end of the function to sit with the advance, which is still
	// after the barrier and still before any query can be answered on the new network - and it cannot
	// discard anything the reset was going to keep, because nothing in this function writes to the
	// reverse mapping.
	//
	// The lock is held for the two steps only. It is NOT held across transport.Reset(), across
	// refreshTransportEnvironments(), or across anything else that leaves this file: those are exactly
	// the calls the lock must never cover.
	r.dnsEnvironmentAccess.Lock()
	r.networkGeneration.Add(1)
	if r.dnsReverseMapping != nil {
		// The reverse mapping is a cache of what previous answers said an address meant, and a network
		// change is exactly when that may no longer hold: with split-horizon or captive-portal DNS the
		// same address can mean a different name on the new network. Leaving entries behind lets a
		// stale name participate in route rule matching until its DNS TTL expires.
		//
		// Nothing depends on the mapping surviving a network change - it is a cache, and every entry
		// is re-learned from the next answer - so purging it here is strictly a reduction in stale
		// state rather than a behaviour change for any correct configuration.
		r.dnsReverseMapping.Purge()
	}
	r.dnsEnvironmentAccess.Unlock()

	for _, transport := range r.transport.Transports() {
		transport.Reset()
	}

	// Re-pin every transport's network environment.
	//
	// NetworkManager publishes the new environment BEFORE it calls this, so a query issued in
	// between would otherwise be stamped with the new fingerprint while travelling over a connection
	// belonging to the previous network - and because the stamp matched, the answer would be served
	// to every later query on the new network for the rest of its TTL.
	//
	// The transports have just been reset, which is what makes this the correct moment: a transport
	// now serves the new network, so stamping it with the new environment is accurate rather than
	// premature.
	if r.concreteClient != nil {
		r.concreteClient.refreshTransportEnvironments()
	}
}

func defaultRuleNeedsLegacyDNSModeFromAddressFilter(rule option.DefaultDNSRule) bool {
	if rule.RuleSetIPCIDRAcceptEmpty { //nolint:staticcheck
		return true
	}
	return !rule.MatchResponse.IsEnabled() && (rule.IPAcceptAny || len(rule.IPCIDR) > 0 || rule.IPIsPrivate)
}

func hasResponseMatchFields(rule option.DefaultDNSRule) bool {
	return rule.ResponseRcode != nil ||
		len(rule.ResponseAnswer) > 0 ||
		len(rule.ResponseNs) > 0 ||
		len(rule.ResponseExtra) > 0
}

func defaultRuleDisablesLegacyDNSMode(rule option.DefaultDNSRule) bool {
	return rule.MatchResponse.IsEnabled() ||
		hasResponseMatchFields(rule) ||
		rule.Action == C.RuleActionTypeEvaluate ||
		rule.Action == C.RuleActionTypeRespond ||
		rule.IPVersion > 0 ||
		len(rule.QueryType) > 0
}

type dnsRuleModeFlags struct {
	disabled           bool
	needed             bool
	neededFromStrategy bool
}

func (f *dnsRuleModeFlags) merge(other dnsRuleModeFlags) {
	f.disabled = f.disabled || other.disabled
	f.needed = f.needed || other.needed
	f.neededFromStrategy = f.neededFromStrategy || other.neededFromStrategy
}

func resolveLegacyDNSMode(router adapter.Router, rules []option.DNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) (bool, dnsRuleModeFlags, error) {
	flags, err := dnsRuleModeRequirements(router, rules, metadataOverrides)
	if err != nil {
		return false, flags, err
	}
	if flags.disabled && flags.neededFromStrategy {
		return false, flags, E.New(deprecated.OptionLegacyDNSRuleStrategy.MessageWithLink())
	}
	if flags.disabled {
		return false, flags, nil
	}
	return flags.needed, flags, nil
}

func dnsRuleModeRequirements(router adapter.Router, rules []option.DNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) (dnsRuleModeFlags, error) {
	var flags dnsRuleModeFlags
	for i, rule := range rules {
		ruleFlags, err := dnsRuleModeRequirementsInRule(router, rule, metadataOverrides)
		if err != nil {
			return dnsRuleModeFlags{}, E.Cause(err, "dns rule[", i, "]")
		}
		flags.merge(ruleFlags)
	}
	return flags, nil
}

func dnsRuleModeRequirementsInRule(router adapter.Router, rule option.DNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) (dnsRuleModeFlags, error) {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		return dnsRuleModeRequirementsInDefaultRule(router, rule.DefaultOptions, metadataOverrides)
	case C.RuleTypeLogical:
		flags := dnsRuleModeFlags{
			disabled: dnsRuleActionType(rule) == C.RuleActionTypeEvaluate ||
				dnsRuleActionType(rule) == C.RuleActionTypeRespond ||
				dnsRuleActionDisablesLegacyDNSMode(rule.LogicalOptions.DNSRuleAction),
			neededFromStrategy: dnsRuleActionHasStrategy(rule.LogicalOptions.DNSRuleAction),
		}
		flags.needed = flags.neededFromStrategy
		for i, subRule := range rule.LogicalOptions.Rules {
			subFlags, err := dnsRuleModeRequirementsInRule(router, subRule, metadataOverrides)
			if err != nil {
				return dnsRuleModeFlags{}, E.Cause(err, "sub rule[", i, "]")
			}
			flags.merge(subFlags)
		}
		return flags, nil
	default:
		return dnsRuleModeFlags{}, nil
	}
}

func dnsRuleModeRequirementsInDefaultRule(router adapter.Router, rule option.DefaultDNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) (dnsRuleModeFlags, error) {
	flags := dnsRuleModeFlags{
		disabled:           defaultRuleDisablesLegacyDNSMode(rule) || dnsRuleActionDisablesLegacyDNSMode(rule.DNSRuleAction),
		neededFromStrategy: dnsRuleActionHasStrategy(rule.DNSRuleAction),
	}
	flags.needed = defaultRuleNeedsLegacyDNSModeFromAddressFilter(rule) || flags.neededFromStrategy
	if len(rule.RuleSet) == 0 {
		return flags, nil
	}
	if router == nil {
		return dnsRuleModeFlags{}, E.New("router service not found")
	}
	for _, tag := range rule.RuleSet {
		metadata, err := lookupDNSRuleSetMetadata(router, tag, metadataOverrides)
		if err != nil {
			return dnsRuleModeFlags{}, err
		}
		// ip_version is not a headless-rule item, so ContainsIPVersionRule is intentionally absent.
		flags.disabled = flags.disabled || metadata.ContainsDNSQueryTypeRule
		if !rule.RuleSetIPCIDRMatchSource && metadata.ContainsIPCIDRRule {
			flags.needed = true
		}
	}
	return flags, nil
}

func lookupDNSRuleSetMetadata(router adapter.Router, tag string, metadataOverrides map[string]adapter.RuleSetMetadata) (adapter.RuleSetMetadata, error) {
	if metadataOverrides != nil {
		if metadata, loaded := metadataOverrides[tag]; loaded {
			return metadata, nil
		}
	}
	ruleSet, loaded := router.RuleSet(tag)
	if !loaded {
		return adapter.RuleSetMetadata{}, E.New("rule-set not found: ", tag)
	}
	return ruleSet.Metadata(), nil
}

type dnsRuleResponseUse struct {
	needsAnonymous bool
	referencedTags []string
}

func validateLegacyDNSModeDisabledRules(router adapter.Router, rules []option.DNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) ([]string, error) {
	var (
		warnings               []string
		seenAnonymousEvaluate  bool
		seenRace               bool
		definedTags            = make(map[string]bool)
		definedTagOrder        []string
		referencedTags         = make(map[string]bool)
		lastAnonymousEvaluate  = -1
		anonymousReadSinceLast bool
	)
	for i, rule := range rules {
		use, err := validateLegacyDNSModeDisabledRuleTree(router, rule, metadataOverrides)
		if err != nil {
			return nil, E.Cause(err, "validate dns rule[", i, "]")
		}
		if dnsRuleActionSpeculative(rule) && !seenRace {
			warnings = append(warnings, F.ToString("dns rule[", i, "]: `speculative` has no effect without a preceding `race` rule"))
		}
		if dnsRuleRace(rule) {
			seenRace = true
		}
		if use.needsAnonymous {
			if !seenAnonymousEvaluate {
				if len(definedTagOrder) > 0 {
					return nil, E.New("dns rule[", i, "]: response-based matching requires a preceding evaluate action without `tag`; use `match_response` with an evaluate tag to reference a tagged result")
				}
				return nil, E.New("dns rule[", i, "]: response-based matching requires a preceding evaluate action")
			}
			anonymousReadSinceLast = true
		}
		for _, tag := range use.referencedTags {
			if !definedTags[tag] {
				return nil, E.New("dns rule[", i, "]: undefined evaluate tag: ", tag)
			}
			referencedTags[tag] = true
		}
		if dnsRuleActionType(rule) == C.RuleActionTypeEvaluate {
			tag := dnsRuleActionEvaluateTag(rule)
			if tag == "" {
				if lastAnonymousEvaluate >= 0 && !anonymousReadSinceLast {
					warnings = append(warnings, F.ToString("dns rule[", lastAnonymousEvaluate, "]: evaluated response is overwritten by dns rule[", i, "] before any use"))
				}
				seenAnonymousEvaluate = true
				lastAnonymousEvaluate = i
				anonymousReadSinceLast = false
			} else {
				if definedTags[tag] {
					return nil, E.New("dns rule[", i, "]: duplicate evaluate tag: ", tag)
				}
				definedTags[tag] = true
				definedTagOrder = append(definedTagOrder, tag)
			}
		}
	}
	for _, tag := range definedTagOrder {
		if !referencedTags[tag] {
			warnings = append(warnings, F.ToString("evaluate tag is never referenced: ", tag))
		}
	}
	return warnings, nil
}

func validateEvaluateFakeIPRules(rules []option.DNSRule, transportManager adapter.DNSTransportManager) error {
	if transportManager == nil {
		return nil
	}
	for i, rule := range rules {
		if dnsRuleActionType(rule) != C.RuleActionTypeEvaluate {
			continue
		}
		server := dnsRuleActionServer(rule)
		if server == "" {
			continue
		}
		transport, loaded := transportManager.Transport(server)
		if !loaded || transport.Type() != C.DNSTypeFakeIP {
			continue
		}
		return E.New("dns rule[", i, "]: evaluate action cannot use fakeip server: ", server)
	}
	return nil
}

func validateLegacyDNSModeDisabledRuleTree(router adapter.Router, rule option.DNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) (dnsRuleResponseUse, error) {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		return validateLegacyDNSModeDisabledDefaultRule(router, rule.DefaultOptions, metadataOverrides)
	case C.RuleTypeLogical:
		var use dnsRuleResponseUse
		for i, subRule := range rule.LogicalOptions.Rules {
			subUse, err := validateLegacyDNSModeDisabledRuleTree(router, subRule, metadataOverrides)
			if err != nil {
				return dnsRuleResponseUse{}, E.Cause(err, "sub rule[", i, "]")
			}
			use.needsAnonymous = use.needsAnonymous || subUse.needsAnonymous
			use.referencedTags = append(use.referencedTags, subUse.referencedTags...)
		}
		if rule.LogicalOptions.Action == C.RuleActionTypeRespond {
			if len(use.referencedTags) > 0 {
				return dnsRuleResponseUse{}, E.New("respond on a logical rule cannot bind a `match_response` tag from its sub rules; use a non-logical rule")
			}
			use.needsAnonymous = true
		}
		return use, nil
	default:
		return dnsRuleResponseUse{}, nil
	}
}

func validateLegacyDNSModeDisabledDefaultRule(router adapter.Router, rule option.DefaultDNSRule, metadataOverrides map[string]adapter.RuleSetMetadata) (dnsRuleResponseUse, error) {
	hasResponseRecords := hasResponseMatchFields(rule)
	if (hasResponseRecords || len(rule.IPCIDR) > 0 || rule.IPIsPrivate || rule.IPAcceptAny) && !rule.MatchResponse.IsEnabled() {
		return dnsRuleResponseUse{}, E.New("Response Match Fields (ip_cidr, ip_is_private, ip_accept_any, response_rcode, response_answer, response_ns, response_extra) require match_response to be enabled")
	}
	// rule_set entries are only rejected when every referenced set is pure-IP;
	// mixed sets still fall through because their non-IP branches remain matchable
	// before a DNS response is available.
	if !rule.MatchResponse.IsEnabled() && len(rule.RuleSet) > 0 {
		for _, tag := range rule.RuleSet {
			metadata, err := lookupDNSRuleSetMetadata(router, tag, metadataOverrides)
			if err != nil {
				return dnsRuleResponseUse{}, err
			}
			if metadata.ContainsIPCIDRRule && !metadata.ContainsNonIPCIDRRule {
				return dnsRuleResponseUse{}, E.New(deprecated.OptionLegacyDNSAddressFilter.MessageWithLink())
			}
		}
	}
	if rule.RuleSetIPCIDRAcceptEmpty { //nolint:staticcheck
		return dnsRuleResponseUse{}, E.New(deprecated.OptionRuleSetIPCIDRAcceptEmpty.MessageWithLink())
	}
	var use dnsRuleResponseUse
	if rule.MatchResponse.IsEnabled() {
		if responseTag := rule.MatchResponse.ResponseTag(); responseTag != "" {
			use.referencedTags = append(use.referencedTags, responseTag)
		} else {
			use.needsAnonymous = true
		}
	}
	if rule.Action == C.RuleActionTypeRespond && rule.MatchResponse.ResponseTag() == "" {
		use.needsAnonymous = true
	}
	return use, nil
}

func dnsRuleActionDisablesLegacyDNSMode(action option.DNSRuleAction) bool {
	if action.Race {
		return true
	}
	switch action.Action {
	case "", C.RuleActionTypeRoute:
		return action.RouteOptions.DisableOptimisticCache || action.RouteOptions.Speculative
	case C.RuleActionTypeEvaluate:
		return action.EvaluateOptions.DisableOptimisticCache || action.EvaluateOptions.Speculative
	case C.RuleActionTypeRouteOptions:
		return action.RouteOptionsOptions.DisableOptimisticCache
	default:
		return false
	}
}

func dnsRuleActionHasStrategy(action option.DNSRuleAction) bool {
	switch action.Action {
	case "", C.RuleActionTypeRoute:
		return C.DomainStrategy(action.RouteOptions.Strategy) != C.DomainStrategyAsIS
	case C.RuleActionTypeEvaluate:
		return C.DomainStrategy(action.EvaluateOptions.Strategy) != C.DomainStrategyAsIS
	case C.RuleActionTypeRouteOptions:
		return C.DomainStrategy(action.RouteOptionsOptions.Strategy) != C.DomainStrategyAsIS
	default:
		return false
	}
}

func dnsRuleActionType(rule option.DNSRule) string {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		if rule.DefaultOptions.Action == "" {
			return C.RuleActionTypeRoute
		}
		return rule.DefaultOptions.Action
	case C.RuleTypeLogical:
		if rule.LogicalOptions.Action == "" {
			return C.RuleActionTypeRoute
		}
		return rule.LogicalOptions.Action
	default:
		return ""
	}
}

func dnsRuleActionServer(rule option.DNSRule) string {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		if dnsRuleActionType(rule) == C.RuleActionTypeEvaluate {
			return rule.DefaultOptions.EvaluateOptions.Server
		}
		return rule.DefaultOptions.RouteOptions.Server
	case C.RuleTypeLogical:
		if dnsRuleActionType(rule) == C.RuleActionTypeEvaluate {
			return rule.LogicalOptions.EvaluateOptions.Server
		}
		return rule.LogicalOptions.RouteOptions.Server
	default:
		return ""
	}
}

func dnsRuleActionEvaluateTag(rule option.DNSRule) string {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		return rule.DefaultOptions.EvaluateOptions.Tag
	case C.RuleTypeLogical:
		return rule.LogicalOptions.EvaluateOptions.Tag
	default:
		return ""
	}
}

func dnsRuleActionSpeculative(rule option.DNSRule) bool {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		if dnsRuleActionType(rule) == C.RuleActionTypeEvaluate {
			return rule.DefaultOptions.EvaluateOptions.Speculative
		}
		return rule.DefaultOptions.RouteOptions.Speculative
	case C.RuleTypeLogical:
		if dnsRuleActionType(rule) == C.RuleActionTypeEvaluate {
			return rule.LogicalOptions.EvaluateOptions.Speculative
		}
		return rule.LogicalOptions.RouteOptions.Speculative
	default:
		return false
	}
}

func dnsRuleRace(rule option.DNSRule) bool {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		return rule.DefaultOptions.Race
	case C.RuleTypeLogical:
		return rule.LogicalOptions.Race
	default:
		return false
	}
}
