package route

import (
	"context"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/experimental/clashmode"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/observable"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

var _ adapter.LifecycleService = (*ReferenceManager)(nil)

type ReferenceManager struct {
	ctx              context.Context
	logger           log.ContextLogger
	rules            []option.Rule
	dnsRules         []option.DNSRule
	staticOutbounds  []string
	staticTransports []string
	// domainResolvers maps an outbound/endpoint tag to the DNS transport its dialer uses. These are
	// associated references of that outbound, not global roots: keeping every declared resolver as a
	// static root made an unreferenced outbound's resolver survive reset/reclaim forever.
	domainResolvers  map[string]string
	subscriber       *observable.Subscriber[struct{}]
	pauseManager     pause.Manager
	devicePaused     atomic.Bool
	pauseEpoch       atomic.Uint64
	pauseStateAccess sync.Mutex
	keepIdle         map[any]bool
	// applyPending is the desired keep-idle state of every owner whose keeper call has not been
	// delivered yet. Writing it is cheap; draining it is what may block on an owner's own lock.
	applyPending struct {
		access sync.Mutex
		// stopped is set when teardown begins: no new decision may reach a keeper after that, and the
		// pending references are dropped instead of being held by the manager.
		stopped bool
		// seq numbers every decision; latest records the newest sequence per owner so a decision taken
		// into a batch can be recognised as superseded before it runs.
		seq     uint64
		latest  map[any]uint64
		targets []applyDecision
	}
	applySignal chan struct{}
	applyStop   chan struct{}
	applyDone   chan struct{}
	// applyEnqueued and applyApplied are the barrier a test (and a careful caller) can wait on: the loop
	// stores how far it has drained, so "the pass has taken effect" is observable instead of timed.
	applyEnqueued          atomic.Uint64
	applyApplied           atomic.Uint64
	applyOnce              sync.Once
	unreferencedTransports map[string]bool
	// activity is the payload-activity ledger for the on-demand tunnels. It is what makes "this
	// tunnel is CARRYING something" an answer this pass can ask for instead of inferring it from a
	// reference or a connection count; see route/traffic_activity.go for the decision and its scope.
	activity *tunnelActivity
	// now is the clock the activity window and the recheck deadline are measured on. It is time.Now
	// in production and injectable so a test can move time through a pause without sleeping, which is
	// the only way the window and the deadline can be asserted deterministically.
	now func() time.Time
	// recheckTimer bounds how long a busy tunnel can hold its exemption. It is armed only while a
	// paused, referenced tunnel is carrying traffic, at the instant that traffic stops being recent;
	// it is the timeout half of the decision, without which a tunnel that once carried something
	// would be kept for the rest of the sleep. See armRecheck.
	recheckAccess sync.Mutex
	recheckTimer  *time.Timer
	// recheckAt is the earliest of the two independent lanes below. Keeping them separate is what
	// stops a pass's route deadline update from erasing the endpoint retry that pass just caused.
	recheckAt time.Time
	// recheckTimerAt is the deadline this physical timer token was actually installed for. A pause
	// event can invalidate an endpoint deadline without taking a clock-dependent reschedule path;
	// the timer callback then sees timerAt != current recheckAt and re-arms instead of emitting.
	recheckTimerAt time.Time
	routeRecheckAt time.Time
	// suspendRetryAt is the earliest valid per-endpoint retry (a compatibility summary for tests and
	// logs). suspendRetries keeps every endpoint's own deadline so one endpoint succeeding cannot
	// clear a different endpoint's still-outstanding retry.
	suspendRetryAt    time.Time
	suspendRetries    map[any]suspendRetryDeadline
	recheckGeneration uint64
	// pausedAtLastPass is the device level the previous pass saw, and it exists for one log line: the
	// exemption is granted without changing any verdict, so "the tunnel was kept" has no transition
	// to hang the evidence on. It is only touched from the pass itself.
	pausedAtLastPass bool
	// powerGovernor is the sleep authority, and the source of the reuse epoch. It is nil in a build
	// with no governor installed, in which case a resume boundary does not exist and nothing here
	// changes - the same zero-configuration rule the rest of the power wiring follows.
	powerGovernor *power.Governor
	// closed makes a late reuse boundary a no-op. The governor is closed before the scope that owns
	// this object, so a boundary can still be in flight while the pools it would retire are being
	// torn down; retiring is idempotent, but reaching into a half-closed manager is not something to
	// leave to chance. Close wins: after this is set, no boundary is acted on and nothing is woken.
	closed atomic.Bool
}

func NewReferenceManager(ctx context.Context, logger log.ContextLogger, options option.Options) *ReferenceManager {
	var (
		staticOutbounds  []string
		staticTransports []string
	)
	if options.NTP != nil && options.NTP.Enabled && options.NTP.Detour != "" {
		staticOutbounds = append(staticOutbounds, options.NTP.Detour)
	}
	domainResolvers := make(map[string]string)
	for i, outboundOptions := range options.Outbounds {
		tag := outboundOptions.Tag
		if tag == "" {
			// Box registers an untagged outbound under its index string. Keying this table by the
			// empty literal would miss every runtime lookup and let multiple unnamed declarations
			// overwrite each other.
			tag = F.ToString(i)
		}
		dialerOptionsWrapper, isDialerOptionsWrapper := outboundOptions.Options.(option.DialerOptionsWrapper)
		if isDialerOptionsWrapper {
			domainResolvers[tag] = domainResolverServer(dialerOptionsWrapper.TakeDialerOptions())
		}
	}
	for i, endpointOptions := range options.Endpoints {
		tag := endpointOptions.Tag
		if tag == "" {
			tag = F.ToString(i)
		}
		dialerOptionsWrapper, isDialerOptionsWrapper := endpointOptions.Options.(option.DialerOptionsWrapper)
		if isDialerOptionsWrapper {
			domainResolvers[tag] = domainResolverServer(dialerOptionsWrapper.TakeDialerOptions())
		}
	}
	// A hysteria2 inbound's realm STUN resolver is its own dialer target: it is resolved before any
	// rule matches, so nothing else would reference the DNS server it names and the reference pass
	// would retire it while the inbound still needs it.
	for _, inboundOptions := range options.Inbounds {
		hysteria2Options, isHysteria2 := inboundOptions.Options.(*option.Hysteria2InboundOptions)
		if isHysteria2 && hysteria2Options.Realm != nil && hysteria2Options.Realm.STUNDomainResolver != nil {
			staticTransports = append(staticTransports, hysteria2Options.Realm.STUNDomainResolver.Server)
		}
	}
	for _, inboundOptions := range options.Inbounds {
		hysteria2Options, isHysteria2 := inboundOptions.Options.(*option.Hysteria2InboundOptions)
		if isHysteria2 && hysteria2Options.Realm != nil && hysteria2Options.Realm.STUNDomainResolver != nil {
			staticTransports = append(staticTransports, hysteria2Options.Realm.STUNDomainResolver.Server)
		}
	}
	var (
		rules    []option.Rule
		dnsRules []option.DNSRule
	)
	if options.Route != nil {
		rules = options.Route.Rules
	}
	if options.DNS != nil {
		dnsRules = options.DNS.Rules
	}
	manager := &ReferenceManager{
		ctx:              ctx,
		logger:           logger,
		rules:            rules,
		dnsRules:         dnsRules,
		staticOutbounds:  staticOutbounds,
		staticTransports: staticTransports,
		domainResolvers:  domainResolvers,
		pauseManager:     service.FromContext[pause.Manager](ctx),
		// The governor is a service so that a component asks it instead of inventing a second epoch;
		// the router does the same for traffic observation.
		powerGovernor: service.FromContext[*power.Governor](ctx),
	}
	// The activity window comes from the sleep authority, not from a constant here: it is the same
	// kind of threshold as DeepIdleAfter and the same reason applies - one edit changes the whole
	// core's trade, and no module can quietly disagree with another.
	//
	// A build with no governor installed still gets the ledger, at the shipped window: the ledger is
	// observational, and an embedder that did not install the power service should not thereby lose
	// the promise that a pause does not cut a transfer.
	activityWindow := power.DefaultPolicy().OnDemandIdleAfter
	if manager.powerGovernor != nil {
		activityWindow = manager.powerGovernor.OnDemandIdleAfter()
	}
	manager.activity = newTunnelActivity(activityWindow, manager.clock)
	return manager
}

// clock reads the manager's clock, which is time.Now unless a test installed one.
func (m *ReferenceManager) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func domainResolverServer(dialerOptions option.DialerOptions) string {
	if dialerOptions.DomainResolver == nil {
		return ""
	}
	return dialerOptions.DomainResolver.Server
}

// handlePauseEvent is the pause manager's synchronous device-state callback. The reuse generation
// advances HERE, at the event, not on a later eligibility pass: Pause -> Wake -> Pause can all be
// delivered between two passes, and each state change must invalidate requests that captured the
// previous generation even when the coalesced update cannot observe the intermediate level.
func (m *ReferenceManager) handlePauseEvent(event int) {
	if event != pause.EventDevicePaused && event != pause.EventDeviceWake {
		return
	}
	m.pauseStateAccess.Lock()
	switch event {
	case pause.EventDevicePaused:
		m.devicePaused.Store(true)
	case pause.EventDeviceWake:
		m.devicePaused.Store(false)
	}
	m.pauseEpoch.Add(1)
	m.pauseStateAccess.Unlock()
	// This callback is synchronous inside the platform pause manager and must not re-enter the
	// injectable clock or an endpoint. The emitted pass reconciles and clears any endpoint retry
	// lane belonging to the old generation (armRecheck checks the epoch); no old timer survives.
	if m.subscriber != nil {
		m.subscriber.Emit(struct{}{})
	}
}

// pauseState returns the level and its generation as one pair. A pass must keep this pair for its
// whole lifetime; a wake/re-pause after the pair was read changes the generation so that all
// decisions derived from the old pair refuse themselves at commit time.
func (m *ReferenceManager) pauseState() (bool, uint64) {
	m.pauseStateAccess.Lock()
	defer m.pauseStateAccess.Unlock()
	return m.devicePaused.Load(), m.pauseEpoch.Load()
}

func (m *ReferenceManager) pauseStillValid(epoch uint64) bool {
	paused, current := m.pauseState()
	return paused && current == epoch
}

func (m *ReferenceManager) Name() string {
	return "reference manager"
}

func (m *ReferenceManager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStarted {
		return nil
	}
	m.subscriber = observable.NewSubscriber[struct{}](1)
	scope.Add(m.subscriber.Close)
	history := service.PtrFromContext[urltest.HistoryStorage](m.ctx)
	if history != nil {
		history.AddUpdateHook(m.subscriber)
	}
	clashMode := service.PtrFromContext[clashmode.Manager](m.ctx)
	if clashMode != nil {
		clashMode.AddUpdateHook(m.subscriber)
	}
	if m.pauseManager != nil {
		// Subscribe BEFORE reading the initial level or running the first pass. A pause event can
		// arrive while that pass is in flight; it sets the state and advances the epoch itself.
		// Only seed when no event has been observed (epoch==0), otherwise the initial read would
		// overwrite a newer callback state with a stale level.
		pauseCallback := m.pauseManager.RegisterCallback(m.handlePauseEvent)
		scope.Add(func() error {
			m.pauseManager.UnregisterCallback(pauseCallback)
			return nil
		})
		initialPaused := m.pauseManager.IsDevicePaused()
		m.pauseStateAccess.Lock()
		if m.pauseEpoch.Load() == 0 {
			m.devicePaused.Store(initialPaused)
		}
		m.pauseStateAccess.Unlock()
	}
	// The graph itself is an input, not only the selection. A provider replacing a node under the
	// same tag, or a group publishing a member list whose selection did not move, changes which
	// objects exist and which of them are referenced - and the history hook above fires only when a
	// selected member moves, so without this the eligibility pass would keep the previous verdict
	// for a node that is now a different object. See adapter.OutboundGraphPublisher for the measured
	// consequence and for what one event does and does not mean.
	//
	// A manager that does not implement the capability (a test double, an embedder with no dynamic
	// namespace) keeps exactly the previous behaviour: the pass runs on the events it always had.
	if outboundManager := service.FromContext[adapter.OutboundManager](m.ctx); outboundManager != nil {
		if graphPublisher, isPublisher := outboundManager.(adapter.OutboundGraphPublisher); isPublisher {
			graphPublisher.AddGraphUpdateHook(m.subscriber)
		}
	}
	m.applySignal = make(chan struct{}, 1)
	m.applyStop = make(chan struct{})
	m.applyDone = make(chan struct{})
	go m.applyLoop()
	m.update()
	go m.loop()
	// Teardown of the apply loop, registered before anything that might enqueue into it. A keeper call in
	// flight is waited for, so a closing owner is never touched by a late one.
	scope.Add(func() error {
		m.stopApply()
		return nil
	})
	// The reuse boundary is the OTHER half of the sleep story, and it is not the pause callback above.
	//
	// The pause callback is about eligibility: which outbound may keep an idle connection, which
	// on-demand tunnel is suspended. It runs for a device pause and a device wake, and on the Apple
	// client the wake may never arrive at all. The reuse boundary is about TRUST: a sleep ended, so
	// reusable state that predates it has not been verified since, and the first flow after the
	// boundary must not be the thing that discovers a blackholed socket. It arrives on a platform
	// resume even when the device wake does not.
	if m.powerGovernor != nil {
		m.powerGovernor.AddReuseObserver(m.onReuseBoundary)
	}
	// The OOM report reads the owner inventory through this capability rather than through a second
	// list of managers, so the report and the walks above cannot disagree about who is reachable. It
	// is registered as the interface, not as *ReferenceManager, which is also what keeps
	// service/oomkiller from importing the route package.
	//
	// A context without a service registry is a bare Scope or a unit test; there is no report for it
	// to feed, so the registration is skipped instead of turning a missing registry into a panic.
	if service.RegistryFromContext(m.ctx) != nil {
		service.MustRegister[adapter.ResidencyReporter](m.ctx, m)
	}
	// Registered last so that it is the FIRST cleanup to run: the manager must be marked closed
	// before the pools and managers it reaches are torn down, not after. The activity deadline is
	// disarmed with it, because a wake-up after this point would run a pass against those same
	// half-closed managers.
	scope.Add(func() error {
		m.closed.Store(true)
		m.cancelRecheck()
		return nil
	})
	return nil
}

// onReuseBoundary is the core's only reaction to a resume boundary, and it is deliberately the
// narrowest one that satisfies the requirement.
//
// What it does: refuses new work on the reusable resources that predate the sleep, and retires the
// ones that are carrying nothing, so the next demand dials a path that is known to be new rather than
// one that merely looks alive. What it does NOT do, and must not be changed to do:
//
//   - it does not reset the network. A reset is reserved for a real network transition, which is a
//     different epoch with a different mechanism (common/runtimecoord); doing it here would kill
//     every active flow, dial everything at once and make the sleep boundary a reconnect storm.
//   - it does not terminate an active stream. A pool that can express "no new work on this, let the
//     work already on it finish" is asked for exactly that (adapter.ReuseSuspect, and today the XHTTP
//     XMUX pool is the one that can). Every other keeper only closes resources with no active user
//     traffic: an HTTP/2 pool closes connections with no in-flight request, a QUIC transport closes
//     only when its stream count is zero, and an in-flight response body holds its epoch open that
//     way by design.
//   - it does not touch the on-demand tunnels. WireGuard, MASQUE, OpenVPN, OpenConnect and the
//     Tailscale endpoint implement SetKeepIdleConnections - a suspend/resume of the tunnel itself,
//     which is not idle-only - and not CloseIdleConnections, so they are not reachable from this walk
//     and are not woken by it. Resuming them here would be a dial with no demand behind it.
//   - it does not dial. Refusing new work and retiring an idle pool cannot start a connection; the
//     next demand does, and that demand was going to dial anyway.
//
// The suspect band retires nothing by policy: it advances the epoch so the distrust is visible and
// monotonic, and leaves the pool alone because a mid-length sleep usually survives and churning it
// would cost a handshake for no correctness gain. Those values live in power.Policy, not here.
func (m *ReferenceManager) onReuseBoundary(boundary power.ReuseBoundary) {
	if m.closed.Load() {
		return
	}
	switch boundary.Action {
	case power.ReuseRetire:
		retired := m.retireSuspectResources()
		if m.logger != nil {
			m.logger.Debug("reuse: epoch ", boundary.Epoch, ", sleep ", boundary.Sleep,
				", retiring idle connections of ", retired, " reusable pool(s); active flows untouched")
		}
	case power.ReuseSuspect:
		if m.logger != nil {
			m.logger.Debug("reuse: epoch ", boundary.Epoch, ", sleep ", boundary.Sleep,
				", reusable state suspect; pools kept by policy")
		}
	}
}

func (m *ReferenceManager) loop() {
	subscription, done := m.subscriber.Subscription()
	for {
		select {
		case <-subscription:
		case <-done:
			return
		}
		m.update()
	}
}

func (m *ReferenceManager) update() {
	var mode string
	clashMode := service.PtrFromContext[clashmode.Manager](m.ctx)
	if clashMode != nil {
		mode = clashMode.Mode()
	}
	outboundManager := service.FromContext[adapter.OutboundManager](m.ctx)
	endpointManager := service.FromContext[adapter.EndpointManager](m.ctx)
	inboundManager := service.FromContext[adapter.InboundManager](m.ctx)
	serviceManager := service.FromContext[adapter.ServiceManager](m.ctx)
	transportManager := service.FromContext[adapter.DNSTransportManager](m.ctx)
	networkManager := service.FromContext[adapter.NetworkManager](m.ctx)
	httpClientManager := service.FromContext[adapter.HTTPClientManager](m.ctx)

	transportQueue := slices.Clone(m.staticTransports)
	outboundQueue := slices.Clone(m.staticOutbounds)
	if !collectDNSRuleReferences(m.dnsRules, mode, &outboundQueue, &transportQueue) {
		defaultTransport := transportManager.Default()
		if defaultTransport != nil {
			transportQueue = append(transportQueue, defaultTransport.Tag())
		}
	}
	transportQueue = append(transportQueue, networkManager.DefaultOptions().DomainResolver)
	if !collectRuleReferences(m.rules, mode, &outboundQueue, &transportQueue) {
		defaultOutbound := outboundManager.Default()
		if defaultOutbound != nil {
			outboundQueue = append(outboundQueue, defaultOutbound.Tag())
		}
	}
	var onDemandEndpoints []adapter.OnDemandEndpoint
	for _, endpoint := range endpointManager.Endpoints() {
		onDemandEndpoint, isOnDemandEndpoint := endpoint.(adapter.OnDemandEndpoint)
		if isOnDemandEndpoint && onDemandEndpoint.OnDemand() {
			onDemandEndpoints = append(onDemandEndpoints, onDemandEndpoint)
			continue
		}
		outboundQueue = append(outboundQueue, endpoint.Tag())
	}
	for _, inbound := range inboundManager.Inbounds() {
		outbounds, dnsServers := adapter.ReferencesOf(inbound)
		outboundQueue = append(outboundQueue, outbounds...)
		transportQueue = append(transportQueue, dnsServers...)
	}
	for _, boxService := range serviceManager.Services() {
		outbounds, dnsServers := adapter.ReferencesOf(boxService)
		outboundQueue = append(outboundQueue, outbounds...)
		transportQueue = append(transportQueue, dnsServers...)
	}
	if certificateProviderManager := service.FromContext[adapter.CertificateProviderManager](m.ctx); certificateProviderManager != nil {
		for _, provider := range certificateProviderManager.CertificateProviders() {
			outbounds, dnsServers := adapter.ReferencesOf(provider)
			outboundQueue = append(outboundQueue, outbounds...)
			transportQueue = append(transportQueue, dnsServers...)
		}
	}
	httpOutbounds, httpDNSServers := adapter.ReferencesOf(httpClientManager)
	outboundQueue = append(outboundQueue, httpOutbounds...)
	transportQueue = append(transportQueue, httpDNSServers...)
	if resolverReferrer, isResolverReferrer := httpClientManager.(interface{ DNSResolverReferences() []string }); isResolverReferrer {
		// A managed HTTP client may name a DNS transport in its DialerOptions. Keep it in the
		// same typed queue as every other DNS edge after translating through the real transport.
		transportQueue = append(transportQueue, resolverReferrer.DNSResolverReferences()...)
	}

	referencedTransports := make(map[string]bool)
	referencedOutbounds := make(map[string]bool)
	// One fixed-point walk. Exhausting the DNS queue first and only then walking outbounds used to
	// leave every DNS edge published by an outbound unprocessed: its domain_resolver and
	// SplitReferrer dnsServers joined a queue nobody read again. Alternate the two typed queues
	// until both are empty.
	for len(transportQueue) > 0 || len(outboundQueue) > 0 {
		if len(transportQueue) > 0 {
			tag := transportQueue[0]
			transportQueue = transportQueue[1:]
			if tag == "" || referencedTransports[tag] {
				continue
			}
			transport, loaded := transportManager.Transport(tag)
			if !loaded {
				continue
			}
			referencedTransports[tag] = true
			transportQueue = append(transportQueue, transport.Dependencies()...)
			outbounds, dnsServers := adapter.ReferencesOf(transport)
			outboundQueue = append(outboundQueue, outbounds...)
			transportQueue = append(transportQueue, dnsServers...)
			continue
		}
		tag := outboundQueue[0]
		outboundQueue = outboundQueue[1:]
		if tag == "" || referencedOutbounds[tag] {
			continue
		}
		outbound, loaded := outboundManager.Outbound(tag)
		if !loaded {
			continue
		}
		referencedOutbounds[tag] = true
		resolverTag := m.domainResolvers[tag]
		// A provider-published object is not in the static option table above, and a replacement
		// can carry a different resolver under the same tag. The object's own Adapter captured the
		// dialer options it actually uses, so its published resolver is the live edge and replaces
		// the construction-time table entry. Keep that entry as the fallback for objects that do
		// not expose this capability.
		if resolver, isResolver := outbound.(interface{ DomainResolverReference() string }); isResolver {
			if current := resolver.DomainResolverReference(); current != "" {
				resolverTag = current
			}
		}
		transportQueue = append(transportQueue, resolverTag)
		_, splitReferrer := outbound.(adapter.SplitReferrer)
		_, legacyReferrer := outbound.(adapter.Referrer)
		outbounds, dnsServers := adapter.ReferencesOf(outbound)
		if splitReferrer || legacyReferrer {
			outboundQueue = append(outboundQueue, outbounds...)
			transportQueue = append(transportQueue, dnsServers...)
		} else {
			outboundQueue = append(outboundQueue, outbound.Dependencies()...)
		}
	}
	devicePaused, passPauseEpoch := m.pauseState()
	now := m.clock()
	keepIdle := make(map[any]bool)
	for _, outbound := range outboundManager.Outbounds() {
		keeper, isKeeper := outbound.(adapter.IdleConnectionKeeper)
		if !isKeeper {
			continue
		}
		m.applyKeepIdle(keepIdle, idleTarget{
			value:    outbound,
			keeper:   keeper,
			kind:     "outbound/",
			action:   "closing idle connections",
			typeName: outbound.Type(),
			tag:      outbound.Tag(),
			keep:     referencedOutbounds[outbound.Tag()],
		})
	}
	var recheckDeadline time.Time
	pauseBegan := devicePaused && !m.pausedAtLastPass
	for _, endpoint := range onDemandEndpoints {
		tag := endpoint.Tag()
		referenced := referencedOutbounds[tag]
		// An on-demand tunnel is suspended at a device pause only when it is IDLE. "Idle" is payload
		// that has not moved for the activity window - not an unreferenced tag and not an empty
		// stream count; route/traffic_activity.go says why those two proxies are wrong in both
		// directions. A tunnel that is carrying traffic keeps its transport, which is the behaviour
		// common/runtimecoord/platform_events.go has promised all along and the one the audit could
		// not find in the code (Q07, option (a)).
		//
		// Losing the routing-tree reference is not proof that an established flow is gone: a selector
		// switch with interrupt_exist_connections=false spares it while References() already names
		// only the new member. Recent payload therefore earns the same bounded retention here; the
		// deadline below suspends the tunnel once the flow stops moving bytes.
		active := m.activity.active(tag, now)
		busy := active && (devicePaused || !referenced)
		keep := (referenced && !devicePaused) || busy
		previousKeep, trackedKeep := m.keepIdle[endpoint]
		m.applyKeepIdle(keepIdle, idleTarget{
			value:        endpoint,
			keeper:       endpoint,
			kind:         "endpoint/",
			action:       "suspending",
			typeName:     endpoint.Type(),
			tag:          tag,
			keep:         keep,
			devicePaused: devicePaused,
			pauseEpoch:   passPauseEpoch,
		})
		// The exemption is logged where it is granted, once: at the pause that found the tunnel
		// carrying traffic, or when a tunnel a demand resumed during the pause gets the verdict back.
		// It is deliberately not inside applyKeepIdle, which returns early when the verdict did not
		// change - and "kept across the pause" is precisely a verdict that did not change.
		if busy && (pauseBegan || !trackedKeep || !previousKeep) {
			m.logger.Debug("endpoint/", endpoint.Type(), "[", tag,
				"] device paused but carrying traffic, keeping the tunnel up")
		}
		if busy {
			// The exemption expires when the last payload grows old. The earliest such instant across
			// every kept tunnel is the next moment this pass has to look again; nothing else will
			// wake it, because a tunnel that stops sending produces no event.
			if lastActivity, observed := m.activity.lastActivity(tag); observed {
				deadline := lastActivity.Add(m.activity.window)
				if recheckDeadline.IsZero() || deadline.Before(recheckDeadline) {
					recheckDeadline = deadline
				}
			}
		}
	}
	unreferencedTransports := make(map[string]bool)
	for _, transport := range transportManager.Transports() {
		tag := transport.Tag()
		referenced := referencedTransports[tag]
		keeper, isKeeper := transport.(adapter.IdleConnectionKeeper)
		if isKeeper {
			m.applyKeepIdle(keepIdle, idleTarget{
				value:    transport,
				keeper:   keeper,
				kind:     "dns/",
				action:   "closing idle connections",
				typeName: transport.Type(),
				tag:      tag,
				keep:     referenced,
			})
			continue
		}
		if referenced {
			continue
		}
		unreferencedTransports[tag] = true
		if m.unreferencedTransports != nil && !m.unreferencedTransports[tag] {
			m.logger.Debug("dns/", transport.Type(), "[", tag, "] is unreferenced, resetting")
			transport.Reset()
		}
	}
	m.keepIdle = keepIdle
	m.unreferencedTransports = unreferencedTransports
	m.pausedAtLastPass = devicePaused
	m.armRecheck(recheckDeadline)
}

// applyDecision is one queued keeper call with the sequence number that can make it stale.
type applyDecision struct {
	target idleTarget
	seq    uint64
}

// applyShutdownTimeout bounds how long teardown waits for a keeper call that is already inside an owner.
//
// The owners' keepers may block on their own locks - that is the whole reason they are off the Start path -
// so an unbounded wait here would let one stuck owner hang the manager's Close.
const applyShutdownTimeout = 2 * time.Second

// enqueueApply records the keeper call for the apply loop instead of making it here.
//
// Called from the eligibility pass, which runs inside Start: making the call here is what let an owner's
// lock-in-a-dial block the manager's startup. The signal is coalescing, so N passes that change N owners
// cost one wakeup, and the loop re-reads what is pending rather than replaying every pass.
func (m *ReferenceManager) enqueueApply(target idleTarget) {
	if m.applySignal == nil {
		// No loop (a manager that was never started, or a test double): keep the previous behaviour.
		target.keeper.SetKeepIdleConnections(target.keep)
		return
	}
	m.applyPending.access.Lock()
	if m.applyPending.stopped {
		// Teardown has begun. The owner may already be torn down, so the decision is resolved without a call.
		m.applyPending.access.Unlock()
		m.applyEnqueued.Add(1)
		m.applyApplied.Add(1)
		return
	}
	// Newest decision per owner wins. Older decisions for the same owner are dropped rather than replayed:
	// replaying them can only produce an intermediate state nobody asked for, and a decision for an owner
	// that is being removed would otherwise run against a torn-down object.
	if m.applyPending.latest == nil {
		m.applyPending.latest = make(map[any]uint64, 2)
	}
	m.applyPending.seq++
	decision := applyDecision{target: target, seq: m.applyPending.seq}
	m.applyPending.latest[target.value] = decision.seq
	replaced := false
	for i := range m.applyPending.targets {
		if m.applyPending.targets[i].target.value == target.value {
			m.applyPending.targets[i] = decision
			replaced = true
			// The decision it replaces will never be delivered, so it counts as resolved here. The barrier
			// compares decisions enqueued with decisions resolved; without this, coalescing would leave the
			// count short forever.
			m.applyApplied.Add(1)
			break
		}
	}
	if !replaced {
		m.applyPending.targets = append(m.applyPending.targets, decision)
	}
	m.applyEnqueued.Add(1)
	m.applyPending.access.Unlock()
	select {
	case m.applySignal <- struct{}{}:
	default:
		// One wakeup is already outstanding and it will drain everything appended.
	}
}

// applyLoop delivers the queued keeper calls one batch at a time.
//
// Serialisation is the point: the owners' keepers are allowed to block, and two of them blocking each other
// in reverse order would be a deadlock the eligibility pass could not fix. One goroutine, one batch at a
// time, and the batch is drained before the next signal is honoured.
func (m *ReferenceManager) applyLoop() {
	defer close(m.applyDone)
	for {
		select {
		case <-m.applyStop:
			return
		case <-m.applySignal:
			m.drainApply()
		}
	}
}

func (m *ReferenceManager) drainApply() {
	m.applyPending.access.Lock()
	decisions := m.applyPending.targets
	m.applyPending.targets = nil
	m.applyPending.access.Unlock()
	for index, decision := range decisions {
		select {
		case <-m.applyStop:
			// Closing: a late keeper call would touch an owner that is being torn down. The decisions left in
			// THIS batch are abandoned too, and the barrier has to account for them - otherwise applied stays
			// permanently short of enqueued and waitApplied never completes.
			_ = decision
			for range decisions[index:] {
				m.applyApplied.Add(1)
			}
			return
		default:
		}
		m.applyPending.access.Lock()
		if m.applyPending.stopped {
			m.applyPending.access.Unlock()
			m.applyApplied.Add(1)
			continue
		}
		newerPending := m.applyPending.latest[decision.target.value] != decision.seq
		if !newerPending {
			// No newer decision for this owner: drop the entry so the table does not pin an owner that a
			// provider has already replaced.
			delete(m.applyPending.latest, decision.target.value)
		}
		m.applyPending.access.Unlock()
		if newerPending {
			// A newer decision for this owner exists (possibly already taken into the next batch). Running
			// this one would apply an older state on top of it. It is resolved, just not delivered.
			m.applyApplied.Add(1)
			continue
		}
		if decision.target.reassert {
			epoch := decision.target.reassertPauseEpoch
			if m.activity.active(decision.target.tag, m.clock()) {
				m.applyApplied.Add(1)
				continue
			}
			// Read the retry clock BEFORE the pause permit. The wait path uses the injectable
			// clock; any pause transition it causes must be seen by stillValid below and make this
			// old proposal refuse rather than install a timer after the wake pass completed.
			now := m.clock()
			window := decision.target.reassertWindow
			// Hold the pause-state permit across the endpoint's final validation and commit. A wake
			// callback cannot slip between them; it either ran first (epoch check fails below) or
			// waits until the suspend has atomically marked its captured session retiring.
			m.pauseStateAccess.Lock()
			stillValid := func() bool {
				return m.devicePaused.Load() && m.pauseEpoch.Load() == epoch
			}
			suspender, isSuspender := decision.target.value.(adapter.OnDemandIdleSuspender)
			accepted := false
			if isSuspender {
				// Deliver the invalidated proposal too: the endpoint must be the one to refuse it
				// through the stillValid closure, and a refused proposal leaves no state behind.
				accepted = suspender.TrySuspendOnDemandIdle(decision.target.reassertSnapshot, window, stillValid)
			}
			stillPaused := stillValid()
			if stillPaused {
				if accepted {
					m.clearSuspendRetry(decision.target.value, now)
				} else if isSuspender && window > 0 {
					// The endpoint may refuse because only ITS OWN packet-activity observation is still
					// recent; the route ledger can therefore schedule no deadline for this tunnel. The
					// endpoint retry is per owner in its own lane, so the enclosing pass's later
					// armRecheck(route deadline) cannot clear it, and another endpoint's success removes
					// only that endpoint's entry. A wake invalidates the old generation on this lane.
					m.armEndpointRetry(decision.target.value, epoch, now.Add(window), now)
				}
			}
			m.pauseStateAccess.Unlock()
			m.applyApplied.Add(1)
			continue
		}
		if decision.target.devicePaused && !decision.target.keep && !m.pauseStillValid(decision.target.pauseEpoch) {
			// This pause decision is stale (wake/re-pause happened before it was delivered). Do not
			// let a queued SetKeepIdleConnections(false) cut a tunnel under a later pause state.
			m.applyApplied.Add(1)
			continue
		}
		decision.target.keeper.SetKeepIdleConnections(decision.target.keep)
		m.applyApplied.Add(1)
	}
}

// waitApplied blocks until every enqueued keeper call has been delivered, or the timeout expires. It
// returns false on timeout, so a caller can fail with its own message.
func (m *ReferenceManager) waitApplied(timeout time.Duration) bool {
	if m.applySignal == nil {
		return true
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if m.applyApplied.Load() >= m.applyEnqueued.Load() {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return m.applyApplied.Load() >= m.applyEnqueued.Load()
}

// stopApply ends the loop and waits for a keeper call already in flight. It is idempotent.
func (m *ReferenceManager) stopApply() {
	if m.applyStop == nil {
		return
	}
	m.applyOnce.Do(func() {
		m.applyPending.access.Lock()
		m.applyPending.stopped = true
		abandoned := len(m.applyPending.targets)
		m.applyPending.targets = nil
		m.applyPending.latest = nil
		m.applyPending.access.Unlock()
		// The dropped decisions are resolved for the barrier's accounting; they are never delivered.
		for i := 0; i < abandoned; i++ {
			m.applyApplied.Add(1)
		}
		close(m.applyStop)
		// Bounded: a keeper that never returns must not hold shutdown hostage. The loop stops at the next
		// target boundary anyway, so the only thing at stake here is how long teardown waits for a call
		// already inside an owner.
		select {
		case <-m.applyDone:
		case <-time.After(applyShutdownTimeout):
		}
	})
}

type idleKeeper interface {
	SetKeepIdleConnections(keep bool)
}

type idleTarget struct {
	value        any
	keeper       idleKeeper
	kind         string
	action       string
	typeName     string
	tag          string
	keep         bool
	devicePaused bool
	// pauseEpoch is the generation paired with devicePaused at the start of the pass that made this
	// decision. Commit must validate this captured pair, not whatever generation is current later.
	pauseEpoch uint64
	// reassert marks an unchanged on-demand suspend wish queued to catch an endpoint that
	// resumed itself without an observed flow. Only adapter.OnDemandIdleSuspender endpoints
	// are eligible; they validate the captured session under their own admission lock.
	reassert           bool
	reassertSnapshot   any
	reassertWindow     time.Duration
	reassertPauseEpoch uint64
}

func (m *ReferenceManager) applyKeepIdle(keepIdle map[any]bool, target idleTarget) {
	keepIdle[target.value] = target.keep
	previous, tracked := m.keepIdle[target.value]
	if tracked && previous == target.keep {
		if target.devicePaused && !target.keep {
			m.proposeOnDemandIdleSuspension(target)
		}
		return
	}
	if !target.keep {
		if target.devicePaused {
			m.logger.Debug(target.kind, target.typeName, "[", target.tag, "] device paused, ", target.action)
		} else {
			m.logger.Debug(target.kind, target.typeName, "[", target.tag, "] is unreferenced, ", target.action)
		}
	}
	if target.devicePaused && !target.keep {
		if _, isSuspender := target.value.(adapter.OnDemandIdleSuspender); isSuspender {
			// Device-pause suspension of a capable endpoint is endpoint-owned even on the first
			// keep=true -> false transition. It must never fall through to the generic keeper.
			m.proposeOnDemandIdleSuspension(target)
			return
		}
	}
	m.enqueueApply(target)
}

// proposeOnDemandIdleSuspension queues an endpoint-owned proposal. The pass captured the exact
// pause pair (devicePaused + epoch) at its start, and the snapshot captures the exact session now.
// Both are validated again at commit: a wake/re-pause or a session replacement refuses this item.
func (m *ReferenceManager) proposeOnDemandIdleSuspension(target idleTarget) {
	suspender, isSuspender := target.value.(adapter.OnDemandIdleSuspender)
	if !isSuspender || m.activity.active(target.tag, m.clock()) {
		return
	}
	var snapshot any
	connecting := false
	if reporter, isReporter := target.value.(adapter.OnDemandIdleSuspenderState); isReporter {
		var disposition adapter.OnDemandSuspendDisposition
		snapshot, disposition = reporter.OnDemandSuspendState()
		switch disposition {
		case adapter.OnDemandSuspendInactive:
			// Terminal for this endpoint's current generation. Drop only its own outstanding
			// Connecting retry; a peer endpoint's retry in the same pause must remain.
			m.clearSuspendRetry(target.value, m.clock())
			return
		case adapter.OnDemandSuspendConnecting:
			connecting = true
		case adapter.OnDemandSuspendReady:
			if snapshot == nil {
				return
			}
		default:
			return
		}
	} else {
		// Compatibility for endpoints implementing only the older two-method contract: nil was
		// always ambiguous there, so keep the pause-bound retry (no cached success flag).
		snapshot = suspender.OnDemandSuspendSnapshot()
		connecting = snapshot == nil
	}
	if connecting {
		// The endpoint has a connecting (or shortly-to-retire) generation but no evaluable
		// session yet. Keep eligibility under the same pause without bypassing demand protection:
		// retry after the idle window and take a fresh exact snapshot on the next pass.
		if m.activity.window <= 0 {
			return
		}
		now := m.clock()
		m.pauseStateAccess.Lock()
		if m.devicePaused.Load() && m.pauseEpoch.Load() == target.pauseEpoch {
			m.armEndpointRetry(target.value, target.pauseEpoch, now.Add(m.activity.window), now)
		}
		m.pauseStateAccess.Unlock()
		return
	}
	target.reassert = true
	target.reassertSnapshot = snapshot
	target.reassertWindow = m.activity.window
	target.reassertPauseEpoch = target.pauseEpoch
	m.enqueueApply(target)
}

// observeOnDemandFlow is the forwarding path's one call per flow, and it returns the activity record
// the flow's bytes are counted into.
//
// It is called when a flow is set up, not per byte: recording the setup is what covers a flow that
// has not sent anything yet (a demand that resumes a suspended tunnel must be allowed to finish
// opening), and the returned slot covers the bytes that follow.
//
// While the device is paused this also wakes the eligibility pass. That is not cosmetic: the pass
// cannot see a flow arrive, so without this the tunnel a demand just resumed would keep its
// "suspend" verdict for the rest of the pause - the opposite of what this change is for. The wake is
// one non-blocking send on a coalescing subscriber, and the pass it triggers re-arms the recheck
// deadline, which is what ultimately reclaims the tunnel.
func (m *ReferenceManager) observeOnDemandFlow(tag string) *tunnelActivitySlot {
	slot := m.activity.slot(tag)
	slot.observe()
	if m.devicePaused.Load() && !m.closed.Load() && m.subscriber != nil {
		m.subscriber.Emit(struct{}{})
	}
	return slot
}

// onDemandActivitySlot returns the activity record a flow through this chain is counted into, or nil
// when the chain carries nothing on-demand.
//
// It exists so the router does not have to know how the ledger is keyed: one call per flow resolves
// the tunnel, records the flow's setup, and hands back the pointer the byte counters use.
func (m *ReferenceManager) onDemandActivitySlot(chain []adapter.Outbound) *tunnelActivitySlot {
	if m == nil {
		return nil
	}
	endpoint := onDemandEndpointOf(chain)
	if endpoint == nil {
		return nil
	}
	return m.observeOnDemandFlow(endpoint.Tag())
}

// recheckSlack is how far past the deadline the recheck timer fires.
//
// A timer that fires a hair early would find the activity still inside the window, re-arm with a
// delay near zero, and spin until the deadline actually passed. The slack is far below the window
// (a millisecond, against a policy in tens of seconds) and it makes the wake-up once rather than a
// burst.
const recheckSlack = time.Millisecond

// armRecheck schedules the pass that expires the activity exemption, or cancels it when nothing is
// being kept.
//
// # Why the deadline cannot be left to the callbacks
//
// Every other trigger for this pass is an event: a pause, a wake, a graph publication, a provider
// round. A tunnel that stops sending produces NONE of them - the flow is still open, the device is
// still asleep, and the last thing that happened was a byte that will never be followed by another
// one. Without a deadline the exemption would become permanent, which is the battery regression the
// audit's D-4 warning is about. So the exemption carries its own expiry, computed from the last
// payload that earned it.
type suspendRetryDeadline struct {
	deadline time.Time
	epoch    uint64
}

// refreshSuspendRetryLocked invalidates endpoint retry entries from a previous pause generation
// and republishes the earliest still-valid one. The caller holds recheckAccess.
func (m *ReferenceManager) refreshSuspendRetryLocked() {
	currentEpoch := m.pauseEpoch.Load()
	paused := m.devicePaused.Load()
	var earliest time.Time
	for owner, retry := range m.suspendRetries {
		if !paused || retry.epoch != currentEpoch {
			delete(m.suspendRetries, owner)
			continue
		}
		if earliest.IsZero() || retry.deadline.Before(earliest) {
			earliest = retry.deadline
		}
	}
	m.suspendRetryAt = earliest
}

func (m *ReferenceManager) armRecheck(deadline time.Time) {
	now := m.clock()
	m.recheckAccess.Lock()
	m.routeRecheckAt = deadline
	m.rescheduleRecheckLocked(now)
	m.recheckAccess.Unlock()
}

// armSuspendRetry records the recheck for one endpoint whose owned proposal refused while the
// pause was still valid. The caller holds pauseStateAccess and has just validated epoch against
// that boundary. Endpoint deadlines form their own lane: the route pass ending afterwards only
// updates routeRecheckAt, and another endpoint's successful commit only removes its own entry.
// armSuspendRetry is the ownership-free form kept for the timer-lane probes: it records a
// retry for a synthetic pseudo-owner. Real endpoint proposals use armEndpointRetry so one
// endpoint's successful commit cannot remove a peer's retry.
func (m *ReferenceManager) armSuspendRetry(epoch uint64, deadline time.Time, now time.Time) {
	m.armEndpointRetry(globalSuspendRetryOwner{}, epoch, deadline, now)
}

type globalSuspendRetryOwner struct{}

func (m *ReferenceManager) armEndpointRetry(owner any, epoch uint64, deadline time.Time, now time.Time) {
	if deadline.IsZero() {
		return
	}
	m.recheckAccess.Lock()
	if m.closed.Load() {
		m.recheckAccess.Unlock()
		return
	}
	if m.suspendRetries == nil {
		m.suspendRetries = make(map[any]suspendRetryDeadline)
	}
	if previous, exists := m.suspendRetries[owner]; !exists || previous.epoch != epoch || deadline.Before(previous.deadline) {
		m.suspendRetries[owner] = suspendRetryDeadline{deadline: deadline, epoch: epoch}
	}
	m.refreshSuspendRetryLocked()
	m.rescheduleRecheckLocked(now)
	m.recheckAccess.Unlock()
}

// clearSuspendRetry drops only this endpoint's retry. Another endpoint that refused in the same
// pass retains its own deadline. A nil/zero owner clears no peer's obligation.
func (m *ReferenceManager) clearSuspendRetry(owner any, now time.Time) {
	m.recheckAccess.Lock()
	if previous, exists := m.suspendRetries[owner]; exists {
		_ = previous
		delete(m.suspendRetries, owner)
		m.refreshSuspendRetryLocked()
		m.rescheduleRecheckLocked(now)
	}
	m.recheckAccess.Unlock()
}

func earliestRecheckLocked(route, endpoint time.Time) time.Time {
	if route.IsZero() || (!endpoint.IsZero() && endpoint.Before(route)) {
		return endpoint
	}
	return route
}

// rescheduleRecheckLocked publishes ONE physical timer at the earliest of the route and endpoint
// lanes. It never calls the injectable clock itself: callers pass the time they already captured,
// which matters while pauseStateAccess is held (the wake path must not re-enter that boundary).
func (m *ReferenceManager) rescheduleRecheckLocked(now time.Time) {
	if m.recheckTimer != nil {
		m.recheckTimer.Stop()
		m.recheckTimer = nil
	}
	m.recheckGeneration++
	m.recheckTimer = nil
	m.recheckTimerAt = time.Time{}
	m.refreshSuspendRetryLocked()
	m.recheckAt = earliestRecheckLocked(m.routeRecheckAt, m.suspendRetryAt)
	if m.recheckAt.IsZero() || m.closed.Load() {
		return
	}
	delay := m.recheckAt.Sub(now) + recheckSlack
	if delay < recheckSlack {
		delay = recheckSlack
	}
	generation := m.recheckGeneration
	m.recheckTimerAt = m.recheckAt
	m.recheckTimer = time.AfterFunc(delay, func() { m.onRecheck(generation) })
}

// onRecheck wakes the eligibility pass only when its generation is current and the physical
// deadline it was installed for is still the earliest valid deadline. A pause event can invalidate
// an endpoint lane without a clock-dependent reschedule: if the timer callback was already running
// it notices the stale deadline here, re-arms for what remains, and emits nothing.
func (m *ReferenceManager) onRecheck(generation uint64) {
	if m.closed.Load() {
		return
	}
	now := m.clock()
	m.recheckAccess.Lock()
	if generation != m.recheckGeneration {
		m.recheckAccess.Unlock()
		return
	}
	scheduled := m.recheckTimerAt
	m.recheckTimer = nil
	m.recheckTimerAt = time.Time{}
	m.refreshSuspendRetryLocked()
	next := earliestRecheckLocked(m.routeRecheckAt, m.suspendRetryAt)
	if scheduled.IsZero() || !scheduled.Equal(next) {
		m.recheckAt = next
		if !next.IsZero() {
			m.rescheduleRecheckLocked(now)
		}
		m.recheckAccess.Unlock()
		return
	}
	if m.routeRecheckAt.Equal(scheduled) {
		m.routeRecheckAt = time.Time{}
	}
	for owner, retry := range m.suspendRetries {
		if retry.deadline.Equal(scheduled) {
			delete(m.suspendRetries, owner)
		}
	}
	m.refreshSuspendRetryLocked()
	m.recheckAt = earliestRecheckLocked(m.routeRecheckAt, m.suspendRetryAt)
	m.recheckAccess.Unlock()
	if m.subscriber == nil {
		return
	}
	m.subscriber.Emit(struct{}{})
}

// cancelRecheck disarms both lanes. It runs on teardown, where a late wake-up would reach a
// manager whose pools and managers are being closed.
func (m *ReferenceManager) cancelRecheck() {
	m.recheckAccess.Lock()
	if m.recheckTimer != nil {
		m.recheckTimer.Stop()
		m.recheckTimer = nil
	}
	m.recheckGeneration++
	m.routeRecheckAt = time.Time{}
	m.suspendRetryAt = time.Time{}
	m.suspendRetries = nil
	m.recheckAt = time.Time{}
	m.recheckTimerAt = time.Time{}
	m.recheckAccess.Unlock()
}

// recheckDeadline reports the armed earliest deadline and whether one is armed. It is read by
// tests, and by nothing on a data path.
func (m *ReferenceManager) recheckDeadline() (time.Time, bool) {
	m.recheckAccess.Lock()
	defer m.recheckAccess.Unlock()
	return m.recheckAt, !m.recheckAt.IsZero()
}

// TrimIdleResources is the progressive memory pass.
//
// # Why it is not CloseIdleConnections
//
// CloseIdleConnections is called from paths that must release everything reusable: DEEP_IDLE, a
// pause, a memory-pressure reset. Those are all points where the device is genuinely not being used
// and the cost of a later handshake is paid once.
//
// Trim is the weaker pass for memory that is merely elevated: it releases what is reusable and
// cheap to lose, and it must not be able to cause a dial. If a trim could start a connection it
// would be a reconnect trigger wearing a memory-management name, which is exactly the shape the
// memory-pressure path must not have.
//
// In this tree the two are the same set of operations, because closing an idle pool cannot dial:
// every keeper drops a connection that has no active user traffic, and the next demand re-dials.
// The distinction that matters is therefore at the CALLER - when to be aggressive - and this method
// exists so that caller has a name for the weaker pass and the stronger one is not silently reused
// for it.
func (m *ReferenceManager) TrimIdleResources() {
	// The owner-reach count is deliberately dropped: it is not a resource count, and nothing on this
	// path reports one. See retireIdleOwners.
	m.retireIdleOwners()
}

func (m *ReferenceManager) CloseIdleConnections() {
	// Same as TrimIdleResources: the return value is owner reach, not resources removed.
	m.retireIdleOwners()
}

// reusableOwnerKind names one class of owner in the retirement walks. The kind is what the residency
// snapshot reports per owner, and what a log line or a test can name without knowing the interface.
type reusableOwnerKind uint8

const (
	reusableOwnerOutbound reusableOwnerKind = iota
	reusableOwnerEndpoint
	reusableOwnerDNSTransport
	reusableOwnerHTTPClient
)

// eachReusableOwner is the ONE enumeration the two retirement walks and the residency snapshot read.
//
// # Why it is shared
//
// The walks had three hand-written manager lists and one HTTP client special case; adding an owner to
// one list was silently not adding it to the others, which is the shape of the bug that left the HTTP
// client pool unreachable through four reviews (see adapter.IdleConnectionReleaser). The shared walk
// makes the owner set a fact of this one function: the trim, the reuse boundary and the report cannot
// disagree about who can be asked.
//
// The HTTP client manager is visited as its own kind rather than as a fourth list entry because it is
// a single service, not a manager of many. It owns the fourth set of reusable resources - the pooled
// connections behind provider refresh, remote rule sets, the dashboard and the API - and its
// CloseIdleConnections is the right idle-only action (see common/httpclient.Manager for why it is not
// ResetNetwork).
//
// The callback receives `any` because the kind, not a common interface, is what the callers switch on:
// the trim asks for IdleConnectionReleaser, the boundary additionally asks for ReuseSuspect, and the
// snapshot only counts. Asserting a common interface here would be the same "assert the bundled
// capability" mistake in a different place.
func (m *ReferenceManager) eachReusableOwner(visit func(kind reusableOwnerKind, owner any)) {
	if outboundManager := service.FromContext[adapter.OutboundManager](m.ctx); outboundManager != nil {
		for _, outbound := range outboundManager.Outbounds() {
			visit(reusableOwnerOutbound, outbound)
		}
	}
	if endpointManager := service.FromContext[adapter.EndpointManager](m.ctx); endpointManager != nil {
		for _, endpoint := range endpointManager.Endpoints() {
			visit(reusableOwnerEndpoint, endpoint)
		}
	}
	if transportManager := service.FromContext[adapter.DNSTransportManager](m.ctx); transportManager != nil {
		for _, transport := range transportManager.Transports() {
			visit(reusableOwnerDNSTransport, transport)
		}
	}
	if httpClientManager := service.FromContext[adapter.HTTPClientManager](m.ctx); httpClientManager != nil {
		visit(reusableOwnerHTTPClient, httpClientManager)
	}
}

// retireIdleOwners is the one walk over every reusable pool this core owns, and it reports how
// many it reached.
//
// Its contract is the reason it is safe to call from a resume boundary as well as from DEEP_IDLE and
// from the memory pass: it can only ever close a resource that has no active user traffic, and it
// can never dial. That is a property of the keepers, not of this function, and it is what every
// review of a new keeper has to establish - a keeper whose CloseIdleConnections can terminate a
// stream carrying traffic does not belong in this list.
//
// The walk asks for adapter.IdleConnectionReleaser, NOT the bundled adapter.IdleConnectionKeeper: a
// pool that can only drop what is idle is exactly what the trim needs, and demanding the eligibility
// axis silently excludes it. See adapter.IdleConnectionReleaser for the full account.
//
// Endpoints are walked as well as outbounds and DNS transports, because the type assertion is the
// only thing that decides: today none of the endpoint kinds implements CloseIdleConnections (they
// implement SetKeepIdleConnections, which suspends the tunnel - a different and much larger action),
// so the walk is inert for them, and a future endpoint that does implement it is covered without
// another review of this file.
//
// The returned number is a count of OWNERS THE WALK COULD ASK, not of resources it closed - which is
// why the function is named for owners rather than for resources. Both production callers below
// discard it; a report that needs counts uses ResidencySnapshot (owner reach) or
// ObjectResidencySnapshot (objects the owners themselves can report, with "cannot say" kept distinct
// from zero). A caller that wants to claim "N resources were freed" must ask the owners: this walk
// cannot know, and a name that invited the mistake was the defect.
func (m *ReferenceManager) retireIdleOwners() int {
	retired := 0
	m.eachReusableOwner(func(_ reusableOwnerKind, owner any) {
		releaser, isReleaser := owner.(adapter.IdleConnectionReleaser)
		if isReleaser {
			releaser.CloseIdleConnections()
			retired++
		}
	})
	return retired
}

// ResidencySnapshot inventories the owners the retirement walks can reach, by kind.
//
// It reads the SAME enumeration the walks act on, so a manager that is walked is counted and a
// manager that is not walked cannot be counted. It performs no action and takes no lock of its own:
// it only asserts the release capability, which is a pure type check.
//
// The counts are owner-reach counts - see adapter.ResidencyOwnerCount for what they are not. The
// active/idle/draining ledger of a pool, and the proof that a teardown finished, belong to that pool
// and are not inferred here. ObjectResidencySnapshot below is the half that DOES ask the pools.
func (m *ReferenceManager) ResidencySnapshot() adapter.ResidencySnapshot {
	var snapshot adapter.ResidencySnapshot
	m.eachReusableOwner(func(kind reusableOwnerKind, owner any) {
		count := residencyCountFor(&snapshot, kind)
		count.Reachable++
		if _, isReleaser := owner.(adapter.IdleConnectionReleaser); isReleaser {
			count.Releasable++
		}
	})
	return snapshot
}

// ObjectResidencySnapshot is the object-identity half of the residency report (audit Q15).
//
// # What it is not
//
// It is not a second walk and not a second inventory: it reads the SAME enumeration as the retire
// walks and the owner-reach snapshot, so an owner is visited exactly once and its objects are summed
// once. That is the "合计不重复" the audit asks for, and it is structural rather than a convention.
//
// # Coverage is part of the answer
//
// An owner that does not implement adapter.ResidencyLedgerReporter is not a zero: it is an UNKNOWN,
// and Unknown carries it per kind. A reader can therefore see the difference between "this kind
// holds no objects" and "this kind's owners cannot say", which is exactly the distinction the
// owner-reach counts used to blur.
//
// # Why the report can be cheap
//
// Each reporter answers from its own atomics (see transport/v2rayquic/residency.go for the first
// one); nothing here walks a pool's objects, allocates a list or takes a pool lock for longer than
// one snapshot read. A kind with a hundred owners costs a hundred constant-time reads.
func (m *ReferenceManager) ObjectResidencySnapshot() adapter.ResidencyObjectSnapshot {
	var snapshot adapter.ResidencyObjectSnapshot
	m.eachReusableOwner(func(kind reusableOwnerKind, owner any) {
		counts := objectResidencyCountsFor(&snapshot, kind)
		counts.Owners++
		reporter, isReporter := owner.(adapter.ResidencyLedgerReporter)
		if !isReporter {
			counts.Unknown++
			objectResidencyAddUnknownReason(counts, adapter.ResidencyUnknownReasonNoReporter)
			return
		}
		ledger := reporter.ResidencyLedger()
		if !ledger.Answered {
			// An owner that implements the interface but cannot observe its objects is still an
			// unknown. Reading its zero values as a count is the precise-zero defect.
			counts.Unknown++
			objectResidencyAddUnknownReason(counts, ledger.Note)
			return
		}
		counts.Reporting++
		if !ledger.Exact {
			counts.Estimated++
		}
		counts.Creating += ledger.Creating
		counts.Active += ledger.Active
		counts.Idle += ledger.Idle
		counts.Draining += ledger.Draining
		counts.Terminated += ledger.Terminated
		generations := ledgerGenerationCount(ledger)
		counts.Generations += generations
		counts.RetiredGenerations += ledger.RetiredGenerations
		unit := objectResidencyUnitFor(counts, ledger.Unit)
		unit.Owners++
		unit.Exact = unit.Exact && ledger.Exact
		if ledger.Generation > unit.Generation {
			unit.Generation = ledger.Generation
		}
		unit.Generations += generations
		unit.RetiredGenerations += ledger.RetiredGenerations
		unit.Creating += ledger.Creating
		unit.Active += ledger.Active
		unit.Idle += ledger.Idle
		unit.Draining += ledger.Draining
		unit.Terminated += ledger.Terminated
	})
	objectResidencyFinalize(&snapshot.Outbounds)
	objectResidencyFinalize(&snapshot.Endpoints)
	objectResidencyFinalize(&snapshot.DNSTransports)
	objectResidencyFinalize(&snapshot.HTTPClients)
	return snapshot
}

// ledgerGenerationCount is how many GENERATIONS one owner holds objects in: its current generation,
// when it has one, plus the retired ones that still hold objects. An owner with no generation concept
// contributes zero, which is why the field is a count of generation instances rather than a number
// every owner is assumed to have.
func ledgerGenerationCount(ledger adapter.ResidencyLedger) int {
	count := ledger.RetiredGenerations
	if ledger.Generation > 0 {
		count++
	}
	return count
}

// objectResidencyUnitFor returns the per-unit record for one ledger's unit, creating it on first use.
//
// The unit is the whole point of the record: a provider that counts streams and one that counts
// sessions are both "outbounds", and adding their Active counts would report one number for two
// different objects. An owner that does not name a unit is kept in its own "unspecified" record
// rather than being folded into every other owner's total.
func objectResidencyUnitFor(counts *adapter.ResidencyObjectCounts, unit adapter.ResidencyUnit) *adapter.ResidencyUnitCounts {
	if unit == "" {
		unit = adapter.ResidencyUnitUnspecified
	}
	for index := range counts.Units {
		if counts.Units[index].Unit == unit {
			return &counts.Units[index]
		}
	}
	counts.Units = append(counts.Units, adapter.ResidencyUnitCounts{Unit: unit, Exact: true})
	return &counts.Units[len(counts.Units)-1]
}

// objectResidencyFinalize orders the unit records and states whether the kind's flat totals span more
// than one unit. The order is by unit name so two snapshots of the same state render identically.
func objectResidencyFinalize(counts *adapter.ResidencyObjectCounts) {
	sort.Strings(counts.UnknownReasons)
	if len(counts.Units) == 0 {
		return
	}
	sort.Slice(counts.Units, func(left int, right int) bool {
		return counts.Units[left].Unit < counts.Units[right].Unit
	})
	counts.MixedUnits = len(counts.Units) > 1
}

// objectResidencyAddUnknownReason keeps the existing reason the owner stated. The same Note is
// usually repeated by every owner of one protocol, so only distinct reasons are kept; the count
// of Unknown owners is already the adjacent Unknown field.
func objectResidencyAddUnknownReason(counts *adapter.ResidencyObjectCounts, reason string) {
	if reason == "" {
		reason = adapter.ResidencyUnknownReasonNoNote
	}
	for _, existing := range counts.UnknownReasons {
		if existing == reason {
			return
		}
	}
	counts.UnknownReasons = append(counts.UnknownReasons, reason)
}

// objectResidencyCountsFor returns the field of the object snapshot that a kind contributes to. The
// panic is the same compile-time-like guard residencyCountFor has: a new owner class must be
// reported somewhere rather than silently dropped from the ledger.
func objectResidencyCountsFor(snapshot *adapter.ResidencyObjectSnapshot, kind reusableOwnerKind) *adapter.ResidencyObjectCounts {
	switch kind {
	case reusableOwnerOutbound:
		return &snapshot.Outbounds
	case reusableOwnerEndpoint:
		return &snapshot.Endpoints
	case reusableOwnerDNSTransport:
		return &snapshot.DNSTransports
	case reusableOwnerHTTPClient:
		return &snapshot.HTTPClients
	default:
		panic("route: unknown reusable owner kind")
	}
}

// residencyCountFor returns the field of the snapshot that a kind contributes to. The panic is the
// compile-time-like guard for a new kind: every owner class must be reported somewhere rather than
// silently dropped from the inventory.
func residencyCountFor(snapshot *adapter.ResidencySnapshot, kind reusableOwnerKind) *adapter.ResidencyOwnerCount {
	switch kind {
	case reusableOwnerOutbound:
		return &snapshot.Outbounds
	case reusableOwnerEndpoint:
		return &snapshot.Endpoints
	case reusableOwnerDNSTransport:
		return &snapshot.DNSTransports
	case reusableOwnerHTTPClient:
		return &snapshot.HTTPClients
	default:
		panic("route: unknown reusable owner kind")
	}
}

// retireSuspectResources is the reuse boundary's walk, and it differs from retireIdleOwners in
// exactly one way: a pool that can express "no NEW work on the resources you hold now, while the work
// already on them finishes" is asked for that AS WELL AS being asked to drop what is idle.
//
// Both actions are applied, and the drain goes first. That order is not cosmetic: draining is what
// stops a new stream from attaching to a session nobody trusts, so it has to be the first thing that
// happens at the boundary; the idle release that follows is then the pool's own answer for whatever
// was not drained. A pool that implements only the idle half - which is every pool except the XHTTP
// XMUX session pool today - gets exactly the behaviour it had before this walk existed, which is why
// this ordering removes nothing.
//
// The distinction between the two actions is not cosmetic either. A multiplexed session with a stream
// still open is the case the idle-only action gets wrong in both directions: it cannot be closed (the
// stream loses its transport) and it must not be left in the pool (an open stream is not proof the
// path survived the sleep - it can be open and silent), so the only correct action is to stop adding
// new work to it and let it drain. adapter.ReuseSuspect is that capability.
func (m *ReferenceManager) retireSuspectResources() int {
	retired := 0
	m.eachReusableOwner(func(_ reusableOwnerKind, owner any) {
		retired = m.retireSuspectTarget(retired, owner)
	})
	return retired
}

// retireSuspectTarget applies the strongest action a reusable owner can express: refuse new work on
// what it holds, drop what is idle, and report whether it owns anything reusable at all.
//
// The assertion is the RELEASE half of the keeper capability, not the bundled interface, and the
// reason is at adapter.IdleConnectionReleaser: the walk calls CloseIdleConnections and nothing else,
// and asking for SetKeepIdleConnections as well silently excluded every owner that can only drop
// what is idle - which is how the HTTP client pools stayed unreachable through four passes of this
// code being read as correct.
func (m *ReferenceManager) retireSuspectTarget(retired int, target any) int {
	if drainer, isDrainer := target.(adapter.ReuseSuspect); isDrainer {
		drainer.RetireSuspect()
	}
	keeper, isKeeper := target.(adapter.IdleConnectionReleaser)
	if isKeeper {
		keeper.CloseIdleConnections()
		retired++
	}
	return retired
}
