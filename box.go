package box

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxCertificate "github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/outbound/catalog"
	boxProvider "github.com/sagernet/sing-box/adapter/provider"
	boxService "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/certificate"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/common/leakcheck"
	"github.com/sagernet/sing-box/common/netns"
	"github.com/sagernet/sing-box/common/physicalpath"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing-box/common/routeflow"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/taskmonitor"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/experimental"
	"github.com/sagernet/sing-box/experimental/cachefile"
	"github.com/sagernet/sing-box/experimental/clashmode"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	boxGroup "github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing-box/route"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

var _ adapter.SimpleLifecycle = (*Box)(nil)

// releasePowerGovernor undoes the governor registration on a construction that is not going to
// return a Box. It is a named function so the cleanup can be tested directly: reaching it through
// NewBox would need every registry in the context satisfied first, and the failure it prevents
// happens precisely when one of them is not.
func releasePowerGovernor(governor *power.Governor, manager pause.Manager, callback *list.Element[pause.Callback]) {
	if manager != nil && callback != nil {
		manager.UnregisterCallback(callback)
	}
	if governor != nil {
		governor.Close()
	}
}

// applyPauseEvent is the whole bridge between the platform's lifecycle and the power governor.
//
// It is a named function rather than an inline closure so the mapping can be tested without building
// a Box: this is the only place the two vocabularies meet, and a mis-mapped event here would show up
// as a device that never sleeps rather than as anything resembling a failure.
//
// Each event is mapped TWICE, to the governor's two axes, and the order is not arbitrary. A pause
// publishes the reuse edge first and then the level, so the sleep is being measured before anything
// reacts to it. A wake publishes the reuse verdict first and then the level, so a pool that predates
// the sleep has already been retired by the time speculative work is released - the released work
// dials a path that is known to be new, which is the entire point.
//
// The level and the edge are separate because they are separate facts. The level is "is the device
// paused", and it is idempotent. The edge is "a sleep started / a sleep ended", and it is what the
// reuse epoch is measured in; on the Apple client the level is entered once and never lifted while
// the edges keep arriving, so a governor driven by levels alone would distrust exactly one sleep per
// process.
func applyPauseEvent(governor *power.Governor, event int) {
	if governor == nil {
		return
	}
	switch event {
	case pause.EventDevicePaused:
		governor.SleepStarted()
		governor.DevicePaused()
	case pause.EventDeviceWake:
		governor.Resumed()
		governor.DeviceWake()
	case pause.EventNetworkPause:
		governor.NetworkPaused()
	case pause.EventNetworkWake:
		governor.NetworkWake()
	}
}

type Box struct {
	ctx context.Context
	// closeOnce makes Close idempotent and safe to call concurrently. The daemon serialises its
	// own stop against start, but Close is exported and an embedder may call it from any
	// goroutine - including while Start is still running, which the daemon deliberately allows.
	// Without this, two Closes unregister the same pause callback, close the same governor and
	// walk the same scope concurrently.
	closeOnce sync.Once
	closeErr  atomic.Pointer[error]
	// ownedURLTestHistory is the storage this Box created, and therefore must close. It is nil when
	// the caller supplied one, so a Box never closes state it does not own.
	ownedURLTestHistory *urltest.HistoryStorage
	createdAt           time.Time
	// powerGovernor is the fork's sleep authority. It is an atomic pointer because it is the one
	// field close() clears that a DEVICE FACT can read concurrently: libbox's command server
	// answers a screen/lock notification by resolving the instance and then calling
	// DeviceXxx()/ReconcileXxx(), which reaches lifecycle() from the notification's goroutine, while
	// a reload or a service stop closes the same instance from another. A plain pointer made that a
	// data race under the Go memory model (and a `-race` abort), even though the governor's own
	// methods are closed-aware and nothing could be resurrected by it.
	powerGovernor atomic.Pointer[power.Governor]
	pauseManager  pause.Manager
	pauseCallback *list.Element[pause.Callback]
	debugOptions  option.DebugOptions
	logFactory    log.Factory
	logger        log.ContextLogger
	network       *route.NetworkManager
	endpoint      *endpoint.Manager
	inbound       *inbound.Manager
	outbound      *outbound.Manager
	// catalogStore is this Box's shared rebuild-record space. The outbound manager's deferred
	// constructor reads it; the Box owns its lifetime.
	catalogStore        *catalog.Store
	provider            *boxProvider.Manager
	service             *boxService.Manager
	certificateProvider *boxCertificate.Manager
	dnsTransport        *dns.TransportManager
	dnsRouter           *dns.Router
	connection          *route.ConnectionManager
	router              *route.Router
	referenceManager    *route.ReferenceManager
	httpClientService   adapter.LifecycleService
	internalService     []adapter.LifecycleService
	ntpService          *ntp.Service
	// uploadBudget holds the one packet-up upload budget the XHTTP outbounds of this Box
	// share. It is created on the construction path (before any outbound exists) and
	// handed to the transport through the construction context, so every XHTTP client a
	// configured outbound builds is bound to the same aggregate. A replaced Box builds a
	// NEW holder: the old Box's streams keep returning their charges to the old ledger,
	// which is what makes a config swap's late returns harmless.
	uploadBudget *boxUploadBudget
	// runtimeCoordinator publishes network generations to registered network-bound resources. It is
	// registered as a service so a subsystem asks it instead of inventing a second epoch.
	runtimeCoordinator *runtimecoord.Coordinator
	scope              *adapter.Scope

	// statusView is the read-only per-hop status view THIS Box owns, and statusResolver is the
	// read-only walk it reads through. They are created together at the end of New - when the
	// object graph they describe is complete - and the view is disconnected as the FIRST act of
	// close, before any component of that graph is torn down. See Status for the read, and close
	// for the linearisation point.
	//
	// Nothing else in the Box reads them: the status surface is optional, and a Box that created
	// them and never answered with them behaves exactly as this Box did before they existed. That
	// is why they are not registered on the context and not added to the scope - a client opts in
	// by asking, and no lifecycle ordering depends on it.
	statusView     *physicalpath.StatusView
	statusResolver *physicalpath.Resolver

	// idleMaintenance is the generic automatic idle pass for a desktop/server Box with no existing
	// automatic memory owner. See box_idle_maintenance.go: the evidence is the ConnectionManager's
	// existing flow counters, the action is TrimCaches + TrimIdlePools (never a reset or a dial),
	// and the timer is installed only at the end of start(). It is an atomic pointer because the
	// diagnostic read is allowed from another goroutine while the Box is running.
	idleMaintenance atomic.Pointer[idleMaintenance]
	// idleMaintenanceInterval is a package-internal test seam for the evidence poll's cadence.
	// Production leaves it zero, which selects defaultIdleMaintenanceInterval.
	idleMaintenanceInterval time.Duration
}

type Options struct {
	option.Options
	Context                    context.Context
	PlatformLogWriter          log.PlatformWriter
	NetworkNamespaceHolderArgs []string
}

func Context(
	ctx context.Context,
	inboundRegistry adapter.InboundRegistry,
	outboundRegistry adapter.OutboundRegistry,
	providerRegistry adapter.ProviderRegistry,
	endpointRegistry adapter.EndpointRegistry,
	dnsTransportRegistry adapter.DNSTransportRegistry,
	serviceRegistry adapter.ServiceRegistry,
	certificateProviderRegistry adapter.CertificateProviderRegistry,
) context.Context {
	if service.FromContext[option.InboundOptionsRegistry](ctx) == nil ||
		service.FromContext[adapter.InboundRegistry](ctx) == nil {
		ctx = service.ContextWith[option.InboundOptionsRegistry](ctx, inboundRegistry)
		ctx = service.ContextWith[adapter.InboundRegistry](ctx, inboundRegistry)
	}
	if service.FromContext[option.OutboundOptionsRegistry](ctx) == nil ||
		service.FromContext[adapter.OutboundRegistry](ctx) == nil {
		ctx = service.ContextWith[option.OutboundOptionsRegistry](ctx, outboundRegistry)
		ctx = service.ContextWith[adapter.OutboundRegistry](ctx, outboundRegistry)
	}
	if service.FromContext[option.ProviderOptionsRegistry](ctx) == nil ||
		service.FromContext[adapter.ProviderRegistry](ctx) == nil {
		ctx = service.ContextWith[option.ProviderOptionsRegistry](ctx, providerRegistry)
		ctx = service.ContextWith[adapter.ProviderRegistry](ctx, providerRegistry)
	}
	if service.FromContext[option.EndpointOptionsRegistry](ctx) == nil ||
		service.FromContext[adapter.EndpointRegistry](ctx) == nil {
		ctx = service.ContextWith[option.EndpointOptionsRegistry](ctx, endpointRegistry)
		ctx = service.ContextWith[adapter.EndpointRegistry](ctx, endpointRegistry)
	}
	if service.FromContext[adapter.DNSTransportRegistry](ctx) == nil {
		ctx = service.ContextWith[option.DNSTransportOptionsRegistry](ctx, dnsTransportRegistry)
		ctx = service.ContextWith[adapter.DNSTransportRegistry](ctx, dnsTransportRegistry)
	}
	if service.FromContext[adapter.ServiceRegistry](ctx) == nil {
		ctx = service.ContextWith[option.ServiceOptionsRegistry](ctx, serviceRegistry)
		ctx = service.ContextWith[adapter.ServiceRegistry](ctx, serviceRegistry)
	}
	if service.FromContext[adapter.CertificateProviderRegistry](ctx) == nil {
		ctx = service.ContextWith[option.CertificateProviderOptionsRegistry](ctx, certificateProviderRegistry)
		ctx = service.ContextWith[adapter.CertificateProviderRegistry](ctx, certificateProviderRegistry)
	}
	return ctx
}

// declaredDestinationDNSOwnership collects the tags whose CONFIGURATION declared
// dialer_options.destination_dns_ownership.
//
// # Why it is collected here rather than read from the object later
//
// The declaration and the object are two different things, and the whole value of the start-time
// check is comparing them: an outbound type that does not read the field produces an object that
// cannot report it, and the configuration would otherwise look honoured while every destination
// name travels to the peer. The configuration text is the only place the declaration exists, and
// the Box is what holds it.
//
// Both namespaces are walked, because the field lives on the shared DialerOptions: an endpoint
// that declares it is exactly as much a downstream hop as an outbound that does.
func declaredDestinationDNSOwnership(options option.Options) physicalpath.Declarations {
	declarations := physicalpath.Declarations{DestinationDNSOwnership: make(map[string]bool)}
	record := func(tag string, index int, entryOptions any) {
		name := tag
		if name == "" {
			name = F.ToString(index)
		}
		wrapper, isWrapper := entryOptions.(option.DialerOptionsWrapper)
		if !isWrapper {
			return
		}
		if wrapper.TakeDialerOptions().DestinationDNSOwnership {
			declarations.DestinationDNSOwnership[name] = true
		}
	}
	for index, outboundOptions := range options.Outbounds {
		record(outboundOptions.Tag, index, outboundOptions.Options)
	}
	for index, endpointOptions := range options.Endpoints {
		record(endpointOptions.Tag, index, endpointOptions.Options)
	}
	return declarations
}

// physicalPathDelivery reports, per outbound tag, the networks the ROUTES prove can reach it.
//
// # Why the answer is computed from the COMPILED rules
//
// The question is "which networks can still be, when they arrive at this tag", and the only object
// that answers it is the routing decision the runtime router will actually make. The compiled rule
// list is that object, so the analysis reads it - `router.Rules()` - rather than re-parsing the
// configuration. A summary taken from the configuration text is a second routing engine by
// construction, and it was the one this replaces: it unioned the networks of every rule that named
// a tag with an explicit network condition, so it had no rule ORDER, could not see a terminal
// action that was not a route, read no logical rule and no `invert`.
//
// # Why this is called after the router is initialized
//
// `routeflow.Reach` needs the compiled rules, and the router compiles them in `Initialize`. The
// result is installed on the outbound manager, which consumes it in its own `Start` - long after
// this returns - so the ordering here is the only thing that matters, not a lifetime.
//
// # What it deliberately still does not prove
//
// Anything the routes do not constrain. `route.final` receives every flow no rule matched, so it
// proves nothing about WHICH networks arrive; a rule whose predicate the static summary cannot
// resolve (`UNKNOWN` - a domain, process, port or rule-set condition, and any rule that pairs a
// network with one of them) may match any flow, so it proves nothing either. A tag in neither case
// is ABSENT from this map, which the manager reads as "nothing proven" and never as "nothing
// reaches it" - it is then checked against what its own reachable objects advertise. See
// EnablePhysicalPathDelivery and common/routeflow's UNKNOWN policy.
func physicalPathDelivery(router adapter.Router, finalOutbound string) map[string][]string {
	if router == nil {
		return nil
	}
	return routeflow.Reach(router.Rules(), finalOutbound).Proven
}

// ensureURLTestServices supplies the URL-test services a Box needs, if the caller has not.
//
// # The three decisions are INDEPENDENT
//
// They were previously nested: the coordinator was created only inside the branch that created a
// missing HistoryStorage. That coupling failed in both directions.
//
//   - HistoryStorage provided, coordinator missing - the common case for a caller that builds its
//     own Box context - skipped the coordinator entirely, so every measurement in that Box ran
//     unbounded: several groups, each with ten concurrent probes, with no ceiling.
//   - Coordinator provided, HistoryStorage missing - the caller's carefully sized limiter was
//     replaced by a default one, silently discarding the configuration.
//
// Each service is now supplied only if absent, and neither is ever overwritten. A caller that has
// already chosen a limit keeps it; one that has not gets the Box default.
// It returns the storage it CREATED, or nil when the caller already supplied one.
//
// # Why ownership has to be reported
//
// Putting a storage on the context does not make it part of the Box lifecycle. When the Box created
// it, only the Box knows it exists and only the Box can close it - and the daemon does exactly that
// for the instance it creates. A standalone Box that created one and never closed it left the
// storage live after Close: the closed flag stayed false, the maps were retained, and a late writer
// was still accepted.
//
// The caller's storage is deliberately not reported, so a Box never closes something it does not
// own.
//
// # Why the measurement share is supplied here too
//
// Equivalent health probes in one Box must ask one question: two URLTest groups measuring the same
// member against the same target on the same network generation should produce ONE dial, not one
// each. That registry lives on the Box context, so two Boxes cannot share answers and a caller that
// supplies its own keeps it. It owns no goroutine or timer of its own - probes run on their
// callers' contexts - so there is nothing to close and no ownership is reported.
func ensureURLTestServices(ctx context.Context) (context.Context, *urltest.HistoryStorage) {
	var ownedHistory *urltest.HistoryStorage
	if service.PtrFromContext[urltest.HistoryStorage](ctx) == nil {
		ownedHistory = urltest.NewHistoryStorage()
		ctx = service.ContextWithPtr(ctx, ownedHistory)
	}
	if urltest.CoordinatorFromContext(ctx) == nil {
		ctx = urltest.ContextWithCoordinator(ctx, urltest.NewCoordinator(C.URLTestConcurrencyLimit))
	}
	// The measurement share is the third independent service. Without it every group measures on
	// its own, so two groups asking the same health question open two connections for one answer.
	// It carries no goroutine and needs no Close: entries exist only while participants are present.
	if urltest.MeasurementShareFromContext(ctx) == nil {
		ctx = urltest.ContextWithMeasurementShare(ctx, urltest.NewMeasurementShare())
	}
	return ctx, ownedHistory
}

func New(options Options) (*Box, error) {
	createdAt := time.Now()
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = service.ContextWithDefaultRegistry(ctx)
	// The build reservation is created HERE, once per box, and injected before any provider is
	// constructed: a provider captures its context at construction and takes the reservation
	// per refresh, so an embedder that already installed one keeps it and every other build
	// (a remote provider refresh, and later a rule-set compile) shares the same slots.
	//
	// The limits are deliberately conservative: a refresh is a build, not a connection, and two
	// at once already double the peak a box pays for one (measured at ~2 MiB per 1 MiB
	// document). Callers that do not fit wait; beyond the queue they receive a retryable
	// deferral instead of an unbounded queue of blocked refreshes.
	ctx = withBuildGate(ctx)
	// And the QUIC receive-window policy, for the one platform whose footprint is enforced. Like
	// the gate this is a PER BOX decision read from the construction context, so two boxes in one
	// process cannot see each other's answer and an embedder's own policy is never overwritten.
	ctx = withNetworkExtensionQUICReceiveWindows(ctx)
	// And the unread-payload budget for the protocols that can stop reading instead of allocating.
	ctx = withNetworkExtensionReceiveBudget(ctx)
	// One packet-up upload budget for the whole Box, plus the shared budget for HTTP/3 DATAGRAM
	// payloads. The XHTTP transport asks the construction context for its half when the first
	// client is built (the client is created inside the vless outbound constructor, which is why
	// the provider travels through the context rather than an argument); the MASQUE data plane
	// reads its half when the endpoint is constructed and charges every datagram send. See
	// box_upload_budget.go for the sizing rules and for the replaced-Box lifecycle.
	uploadBudget := newBoxUploadBudget()
	ctx = withBoxUploadBudgets(ctx, uploadBudget)

	endpointRegistry := service.FromContext[adapter.EndpointRegistry](ctx)
	inboundRegistry := service.FromContext[adapter.InboundRegistry](ctx)
	outboundRegistry := service.FromContext[adapter.OutboundRegistry](ctx)
	providerRegistry := service.FromContext[adapter.ProviderRegistry](ctx)
	dnsTransportRegistry := service.FromContext[adapter.DNSTransportRegistry](ctx)
	serviceRegistry := service.FromContext[adapter.ServiceRegistry](ctx)
	certificateProviderRegistry := service.FromContext[adapter.CertificateProviderRegistry](ctx)

	if endpointRegistry == nil {
		return nil, E.New("missing endpoint registry in context")
	}
	if inboundRegistry == nil {
		return nil, E.New("missing inbound registry in context")
	}
	if outboundRegistry == nil {
		return nil, E.New("missing outbound registry in context")
	}
	if providerRegistry == nil {
		return nil, E.New("missing provider registry in context")
	}
	if dnsTransportRegistry == nil {
		return nil, E.New("missing DNS transport registry in context")
	}
	if serviceRegistry == nil {
		return nil, E.New("missing service registry in context")
	}
	if certificateProviderRegistry == nil {
		return nil, E.New("missing certificate provider registry in context")
	}

	ctx = pause.WithDefaultManager(ctx)
	// The power governor is the single authority for how much background work is allowed while the
	// device is asleep. It is registered as a service so a subsystem asks it rather than deriving a
	// sleep policy of its own, and it is driven from the platform's own lifecycle rather than from a
	// timer: see common/power.
	powerGovernor := power.NewGovernor(power.DefaultPolicy())
	service.MustRegister[*power.Governor](ctx, powerGovernor)
	// The runtime resource coordinator is the one place that knows which network generation is
	// current and which resources have registered against it. It is created before the router so
	// the router can publish generations to it; see docs/fork/runtime-lifecycle-phase1.5.md.
	runtimeCoordinator := runtimecoord.New()
	service.MustRegister[*runtimecoord.Coordinator](ctx, runtimeCoordinator)
	pauseManager := service.FromContext[pause.Manager](ctx)
	pauseCallback := pauseManager.RegisterCallback(func(event int) {
		applyPauseEvent(powerGovernor, event)
	})
	// Seed the LEVEL from the manager, because the manager may outlive this Box.
	//
	// `pause.WithDefaultManager` returns an existing manager unchanged, and since
	// `daemon.NewStartedService` registers one for the life of the service, a Box built by a reload
	// resolves the SAME manager the previous Box used. The manager's own `DevicePause` is
	// level-guarded - the second call is a silent no-op that emits nothing (see the sing
	// `pause.defaultManager`) - so when a reload happens on an already-paused device, no
	// `EventDevicePaused` ever reaches this governor and it would start ACTIVE.
	//
	// The consequence is not cosmetic. A governor that thinks the device is awake permits
	// `ProviderRefresh` and `Statistics` (`common/power.DefaultPolicy`'s QUIESCENT row denies them),
	// so a locked phone whose configuration was just reloaded goes back to refreshing remote rule
	// sets and writing statistics - the exact behaviour the device axis exists to suppress, for the
	// rest of the lock, with no log line and no self-correction (a later lock fact is an EDGE only).
	//
	// The LEVEL and nothing else - and the spelling matters, because two of the three available
	// spellings are wrong here:
	//
	//   * `powerGovernor.DevicePaused()` sets the level AND calls `noteSleepLocked`, which re-stamps
	//     `pausedSince` unless a measurement is already running and un-resumed. Re-stamping at the
	//     construction instant makes a sleep that has already lasted hours look like it began here, and
	//     the reuse policy classifies a sleep by its duration (`SuspectAfter` 5s, `RetireAfter` 15s):
	//     the misclassification turns a `ReuseRetire` into a `ReuseKeep`, so the first flow after the
	//     unlock can be handed a pooled socket that predates the sleep - the harm
	//     `experimental/libbox/command_server.go`'s `restoreDeviceLevel` refuses to replay a sleep EDGE
	//     for. Measured: control (16 s sleep, no reload) `epoch=1 boundary={Sleep:16.0008s
	//     Action:retire}`; seeded through the governor `epoch=0 boundaryKnown=false`.
	//   * `pauseManager.DevicePause()` is level-guarded, so on an already-paused manager it emits
	//     nothing - and this Box's consumer, registered just above, would never learn the level at all.
	//
	// The third spelling - `pause.Manager.SeedDevicePause`, which moves the LEVEL and emits the fact
	// while measuring nothing - is the one this call wants, and it does not exist in the pinned `sing`
	// revision. It is written and carried as `out/p3-sing-seeddevicepause.patch`; landing it in the
	// `Piggy-Cat-bit-shadow/sing` fork is a two-line follow-up, after which this line becomes
	// `pauseManager.SeedDevicePause()`.
	//
	// Until then the governor's setter is used, because the LEVEL is the load-bearing half: a governor
	// that believes the device is awake permits `ProviderRefresh` and `Statistics` for the rest of the
	// lock. The measurement imprecision is the smaller, known cost, and
	// `TestAdoptingTheLevelDoesNotRestartTheSleepMeasurement` currently pins the boundary NOT moving -
	// so it fails the moment the seed starts re-stamping, which is the tripwire for this debt.
	if pauseManager != nil && pauseManager.IsDevicePaused() {
		powerGovernor.DevicePaused()
	}
	// From here there are many ways to fail - every registry check, every manager constructor - and a
	// callback registered on a manager this Box does not own would outlive it.
	//
	// That is not hypothetical. `WithDefaultManager` returns an EXISTING manager unchanged, and a
	// manager supplied by the caller belongs to the caller: `daemon.NewStartedService` registers one
	// for the life of the service, so on every path that goes through it - the libbox command server,
	// the desktop daemon's attached service, and `StartedService.CheckConfig`, which extends the same
	// context - the manager outlives each Box the service builds and is replaced only when the process
	// ends. Callers that build a Box straight from their own context without registering one (the
	// `sing-box` CLI and its `check`/`tools` subcommands, and every test harness that is not driving a
	// `StartedService`) get a manager owned by this Box instead.
	//
	// Either way RegisterCallback only appends to a list, and nothing else would ever remove the
	// entry, so without this guard every device pause and wake for the rest of the session would call
	// into a governor whose Box was never returned.
	boxConstructed := false
	defer func() {
		if boxConstructed {
			return
		}
		releasePowerGovernor(powerGovernor, pauseManager, pauseCallback)
	}()
	experimentalOptions := common.PtrValueOrDefault(options.Experimental)
	debugOptions := common.PtrValueOrDefault(experimentalOptions.Debug)
	err := checkDebugOptions(debugOptions)
	if err != nil {
		return nil, err
	}
	var needCacheFile bool
	var needV2RayAPI bool
	var needClashAPI bool
	if experimentalOptions.CacheFile != nil && experimentalOptions.CacheFile.Enabled || options.PlatformLogWriter != nil {
		needCacheFile = true
	}
	if experimentalOptions.V2RayAPI != nil && experimentalOptions.V2RayAPI.Listen != "" {
		needV2RayAPI = true
	}
	if experimentalOptions.ClashAPI != nil {
		needClashAPI = true
	}
	needAPIService := common.Any(options.Services, func(it option.Service) bool {
		return it.Type == C.TypeAPI
	})
	ctx, ownedURLTestHistory := ensureURLTestServices(ctx)
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	var defaultLogWriter io.Writer
	if platformInterface != nil {
		defaultLogWriter = io.Discard
	}
	logFactory, err := log.New(log.Options{
		Context: ctx,
		Options: common.PtrValueOrDefault(options.Log),
		// Either control plane needs an observable log factory: the Native API's
		// SubscribeLog consumes it, and the Clash API's external_controller is what
		// serves /logs. Neither may be dropped for the other - a build with both
		// gets one factory serving both.
		Observable: needAPIService ||
			(needClashAPI && experimentalOptions.ClashAPI.ExternalController != ""),
		DefaultWriter:  defaultLogWriter,
		BaseTime:       createdAt,
		PlatformWriter: options.PlatformLogWriter,
	})
	if err != nil {
		return nil, E.Cause(err, "create log factory")
	}
	service.MustRegister[log.Factory](ctx, logFactory)

	// Let URLTest report the two phases of a measurement. This is diagnostics only and runs
	// once per measurement, never on a packet path.

	var internalServices []adapter.LifecycleService
	routeOptions := common.PtrValueOrDefault(options.Route)
	certificateOptions := common.PtrValueOrDefault(options.Certificate)
	if C.IsAndroid || certificateOptions.Store != "" && certificateOptions.Store != C.CertificateStoreSystem ||
		len(certificateOptions.Certificate) > 0 ||
		len(certificateOptions.CertificatePath) > 0 ||
		len(certificateOptions.CertificateDirectoryPath) > 0 {
		certificateStore, err := certificate.NewStore(ctx, logFactory.NewLogger("certificate"), certificateOptions)
		if err != nil {
			return nil, err
		}
		service.MustRegister[adapter.CertificateStore](ctx, certificateStore)
		internalServices = append(internalServices, certificateStore)
	}
	netnsManager, err := netns.NewManager(logFactory.NewLogger("netns"), options.NetworkNamespaces, options.NetworkNamespaceHolderArgs)
	if err != nil {
		return nil, err
	}
	service.MustRegister[adapter.NetworkNamespaceManager](ctx, netnsManager)
	internalServices = append(internalServices, netnsManager)
	dnsOptions := common.PtrValueOrDefault(options.DNS)
	endpointManager := endpoint.NewManager(endpointRegistry)
	inboundManager := inbound.NewManager(inboundRegistry, endpointManager)
	outboundManager := outbound.NewManager(outboundRegistry, endpointManager, routeOptions.Final)
	catalogStore := catalog.NewStore()
	// The reachable-leaf dry run reports non-fatal capability findings as warnings, and a warning
	// must go through the normal log interface so the configured level applies to it.
	outboundManager.SetLogger(logFactory.NewLogger("outbound/manager"))
	// The deferred-construction seam for the node kinds that can honour it, with the manager's own
	// bounded reclaim policy. Installed before any provider exists, because a provider builds its
	// outbounds through this manager. See box_deferred.go for why it is on rather than switched.
	withDeferredOutbounds(outboundManager, catalogStore)
	// The reachable-leaf dry run needs three facts the outbound objects cannot report themselves:
	// which tags DECLARED destination_dns_ownership, how a domain resolver is derived for one of
	// them, and whether the network layer configures a resolver that applies when an outbound
	// declares none. See adapter/outbound/manager.go for why the check itself lives in the manager
	// rather than here, and common/physicalpath/dryrun.go for the per-leaf contract.
	//
	// The resolver derivation reads Adapter.DomainResolverReference, which is the SAME edge
	// route/reference.go walks and the same one common/dialer builds the ResolveDialer from, so
	// the dry run and the dial path cannot disagree about which transport an outbound uses.
	outboundManager.EnablePhysicalPathValidation(
		declaredDestinationDNSOwnership(options.Options),
		func(tag string) string {
			outboundToCheck, loaded := outboundManager.Outbound(tag)
			if !loaded {
				return ""
			}
			if provider, isProvider := outboundToCheck.(interface{ DomainResolverReference() string }); isProvider {
				return provider.DomainResolverReference()
			}
			return ""
		},
		common.PtrValueOrDefault(routeOptions.DefaultDomainResolver).Server != "",
	)
	// The dry run's OTHER input - what the ROUTES prove can reach a tag - cannot be installed here:
	// it is derived from the compiled rule list, and the router compiles that below. Installing it
	// is what makes a delivery a PROOF rather than a guess, and the manager consumes it in its own
	// Start, so it is installed immediately after `router.Initialize` succeeds.
	//
	// A Manager that is never given it behaves exactly as one with no route model at all, which is
	// what every embedder that calls EnablePhysicalPathValidation alone keeps - see
	// EnablePhysicalPathDelivery.
	dnsTransportManager := dns.NewTransportManager(dnsTransportRegistry, outboundManager, dnsOptions.Final)
	service.MustRegister[adapter.DNSTransportManager](ctx, dnsTransportManager)
	// NOW the resolver question has a real owner, so the dry run stops guessing at it.
	//
	// The validation seam above was installed before this manager existed, and until it did the dry
	// run could only consult the static `route.default_domain_resolver is set` bool. That bool cannot
	// express the case this manager is what creates: no resolver is NAMED anywhere, and the manager
	// still holds a transport of its own to answer with, so a name resolves. Refusing that was a
	// confirmed false deny against a configuration the runtime runs.
	//
	// The closure below asks common/dialer.ResolveAuthority - the function NewDNSQueryOptions is
	// itself built on - so the validator and the dial path read one answer from one function rather
	// than deriving it twice. A failure to resolve the authority is reported as "no authority", which
	// is the conservative direction for a check whose job is to refuse a promise the object cannot
	// keep: an object that cannot resolve must not be told it can.
	outboundManager.SetResolverAuthority(func(tag string) bool {
		outboundToCheck, loaded := outboundManager.Outbound(tag)
		if !loaded {
			return false
		}
		// The declared resolver comes from the object's own reference, which Adapter documents as
		// "the same source common/dialer reads when it builds the ResolveDialer" - so the validator
		// asks about the object that will dial, not about the configuration text.
		var domainResolver *option.DomainResolveOptions
		if provider, isProvider := outboundToCheck.(interface{ DomainResolverReference() string }); isProvider {
			if server := provider.DomainResolverReference(); server != "" {
				domainResolver = &option.DomainResolveOptions{Server: server}
			}
		}
		authority, authorityErr := dialer.ResolveAuthority(ctx, domainResolver, false)
		if authorityErr != nil {
			return false
		}
		return authority != dialer.AuthorityNone
	})
	serviceManager := boxService.NewManager(serviceRegistry)
	certificateProviderManager := boxCertificate.NewManager(certificateProviderRegistry)
	providerManager := boxProvider.NewManager(ctx, logFactory.NewLogger("provider"), providerRegistry)
	service.MustRegister[adapter.EndpointManager](ctx, endpointManager)
	service.MustRegister[adapter.InboundManager](ctx, inboundManager)
	service.MustRegister[adapter.OutboundManager](ctx, outboundManager)
	service.MustRegister[adapter.ProviderManager](ctx, providerManager)
	service.MustRegister[adapter.DNSTransportManager](ctx, dnsTransportManager)
	service.MustRegister[adapter.ServiceManager](ctx, serviceManager)
	service.MustRegister[adapter.CertificateProviderManager](ctx, certificateProviderManager)
	dnsRouter, err := dns.NewRouter(ctx, logFactory, dnsOptions)
	if err != nil {
		return nil, E.Cause(err, "initialize DNS router")
	}
	service.MustRegister[adapter.DNSRouter](ctx, dnsRouter)
	service.MustRegister[adapter.DNSRuleSetUpdateValidator](ctx, dnsRouter)
	connectionManager := route.NewConnectionManager(logFactory.NewLogger("connection"))
	// A failed dial through a URLTest group must clear that node's measurement, or the next flow
	// picks it again before the periodic test catches up (upstream 5372a195b3e).
	connectionManager.SetURLTestHistory(service.PtrFromContext[urltest.HistoryStorage](ctx))
	// The fork's upload scheduler. Absent - the overwhelmingly common case - leaves it inert, so a
	// configuration that does not mention it behaves exactly as it did before the field existed.
	if trafficScheduler := routeOptions.TrafficScheduler; trafficScheduler != nil {
		connectionManager.SetUploadRate(trafficScheduler.UploadRate.Build())
	}
	service.MustRegister[adapter.ConnectionManager](ctx, connectionManager)
	networkManager, err := route.NewNetworkManager(ctx, logFactory.NewLogger("network"), routeOptions, dnsOptions)
	if err != nil {
		return nil, E.Cause(err, "initialize network manager")
	}
	// The entry demand is a fact about the ASSEMBLED configuration, so it is resolved here, once,
	// where the typed inbound and DNS options are both in scope, and handed to the one component that
	// owns the network facts. A configuration with no application-facing IPv6 surface sets false and
	// the whole adaptive entry system - the startup observation, the route-table read, the decision
	// and its consumers - takes the fast path that does nothing. See option/ipv6_entry.go.
	//
	// The second value is the box-wide safety answer: the decision is one value for every entry, so
	// it may only be "suppress" when EVERY configured TUN can actually be presented as IPv4 only.
	// The predicate is the same one the reduction itself uses, so the pre-check and the interface
	// cannot disagree; a configuration with one irreducible TUN keeps IPv6 everywhere, which is the
	// fail-open direction and the only order-independent answer.
	networkManager.SetIPv6EntryDemand(
		option.ResolveIPv6EntryDemand(options.Options).Required(),
		option.AllTunInboundsReducibleToIPv4Only(options.Options.Inbounds),
	)
	service.MustRegister[adapter.NetworkManager](ctx, networkManager)
	// Must register after ConnectionManager: the Apple HTTP engine's proxy bridge reads it from the context when Manager.Start resolves the default client.
	httpClientManager := httpclient.NewManager(ctx, logFactory.NewLogger("httpclient"), options.HTTPClients, routeOptions.DefaultHTTPClient)
	service.MustRegister[adapter.HTTPClientManager](ctx, httpClientManager)
	httpClientService := adapter.LifecycleService(httpClientManager)
	router := route.NewRouter(ctx, logFactory, routeOptions, dnsOptions)
	service.MustRegister[adapter.Router](ctx, router)
	err = router.Initialize(routeOptions.Rules, routeOptions.RuleSet)
	if err != nil {
		return nil, E.Cause(err, "initialize router")
	}
	// Now that the rules are COMPILED, the routes can be summarised for the dry run. This is the
	// only point at which the answer is derivable, and it is deliberately not duplicated anywhere:
	// the analysis reads the same rule objects the router evaluates, so the start-time verdict and
	// the run-time decision cannot disagree about which networks reach a tag.
	outboundManager.EnablePhysicalPathDelivery(physicalPathDelivery(router, routeOptions.Final))
	// The cross-kind cycle check needs the NETWORK-WIDE resolver as a graph edge, and it is installed
	// here rather than at the validation seam because it is a fact about the ROUTE options, which are
	// in scope at this point and were not when that seam was built.
	//
	// # Why it is an edge at all
	//
	// `route.default_domain_resolver` is what an object with no resolver of its own actually resolves
	// through (common/dialer consults it whenever the object declares none). MEASURED before this
	// was wired: a configuration that closes a recursive cycle ONLY through the default resolver was
	// ACCEPTED, while the refused twin - identical except for WHERE the resolver was named - was
	// correctly refused. The graph was describing a different graph from the one the dial path runs.
	//
	// The reader is a closure rather than the value so the answer stays live, the same reason
	// SetResolverAuthority takes one.
	outboundManager.SetDefaultDomainResolver(func() string {
		return common.PtrValueOrDefault(routeOptions.DefaultDomainResolver).Server
	})
	// ONE shared traffic manager and ONE shared mode manager, created if any consumer
	// needs them: the Clash API (traffic + mode endpoints), the Native API
	// (SubscribeConnections, SetClashMode) or the platform log writer. Creating a
	// second pair for the second control plane would mean two managers observing
	// different state.
	if needClashAPI || needAPIService || options.PlatformLogWriter != nil {
		trafficManager := trafficcontrol.NewManager()
		service.MustRegisterPtr(ctx, trafficManager)
		router.AppendTracker(trafficManager)
		internalServices = append(internalServices, trafficManager)
		// The routing mode is shared state: the Clash API serves it, and the Native
		// API's SetClashMode drives it. When the Clash API is configured its
		// default_mode seeds the manager; otherwise the mode list is derived from the
		// route rules (CalculateModeList) and no default is imposed.
		var clashDefaultMode string
		if needClashAPI {
			clashDefaultMode = experimentalOptions.ClashAPI.DefaultMode
		}
		clashMode := clashmode.NewManager(ctx, logFactory.NewLogger("clash-mode"), clashDefaultMode, clashmode.CalculateModeList(options.Options))
		service.MustRegisterPtr(ctx, clashMode)
		internalServices = append(internalServices, clashMode)
	}
	referenceManager := route.NewReferenceManager(ctx, logFactory.NewLogger("reference"), options.Options)
	// The router's memory-trim pass reaches the reusable pools through the reference manager, which
	// already owns the idle/keep decision for them.
	router.SetReferenceManager(referenceManager)
	internalServices = append(internalServices, referenceManager)
	ntpOptions := common.PtrValueOrDefault(options.NTP)
	var timeService *tls.TimeServiceWrapper
	if ntpOptions.Enabled {
		timeService = new(tls.TimeServiceWrapper)
		service.MustRegister[ntp.TimeService](ctx, timeService)
	}
	for i, transportOptions := range dnsOptions.Servers {
		var tag string
		if transportOptions.Tag != "" {
			tag = transportOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		err = dnsTransportManager.Create(
			ctx,
			logFactory.NewLogger(F.ToString("dns/", transportOptions.Type, "[", tag, "]")),
			tag,
			transportOptions.Type,
			transportOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize DNS server[", i, "] ", transportOptions.Type, "[", tag, "]")
		}
	}
	err = dnsRouter.Initialize(dnsOptions.Rules)
	if err != nil {
		return nil, E.Cause(err, "initialize dns router")
	}
	// Certificate providers must exist before endpoints and inbounds are constructed: an endpoint
	// (IKEv2) and inbound TLS share resolve their provider during construction, and inline providers
	// are registered with the manager at that point. Their lifecycle (start stages and cleanup) is
	// owned by the certificate provider manager, not by the TLS server or endpoint that resolved them.
	for i, certificateProviderOptions := range options.CertificateProviders {
		var tag string
		if certificateProviderOptions.Tag != "" {
			tag = certificateProviderOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		err = certificateProviderManager.Create(
			ctx,
			logFactory.NewLogger(F.ToString("certificate-provider/", certificateProviderOptions.Type, "[", tag, "]")),
			tag,
			certificateProviderOptions.Type,
			certificateProviderOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize certificate provider[", i, "] ", certificateProviderOptions.Type, "[", tag, "]")
		}
	}
	for i, endpointOptions := range options.Endpoints {
		var tag string
		if endpointOptions.Tag != "" {
			tag = endpointOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		endpointCtx := ctx
		if tag != "" {
			// TODO: remove this
			endpointCtx = adapter.WithContext(endpointCtx, &adapter.InboundContext{
				Outbound: tag,
			})
		}
		err = endpointManager.Create(
			endpointCtx,
			router,
			logFactory.NewLogger(F.ToString("endpoint/", endpointOptions.Type, "[", tag, "]")),
			tag,
			endpointOptions.Type,
			endpointOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize endpoint[", i, "] ", endpointOptions.Type, "[", tag, "]")
		}
	}
	for i, inboundOptions := range options.Inbounds {
		var tag string
		if inboundOptions.Tag != "" {
			tag = inboundOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		err = inboundManager.Create(
			ctx,
			router,
			logFactory.NewLogger(F.ToString("inbound/", inboundOptions.Type, "[", tag, "]")),
			tag,
			inboundOptions.Type,
			inboundOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize inbound[", i, "] ", inboundOptions.Type, "[", tag, "]")
		}
	}
	for i, serviceOptions := range options.Services {
		var tag string
		if serviceOptions.Tag != "" {
			tag = serviceOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		err = serviceManager.Create(
			ctx,
			logFactory.NewLogger(F.ToString("service/", serviceOptions.Type, "[", tag, "]")),
			tag,
			serviceOptions.Type,
			serviceOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize service[", i, "] ", serviceOptions.Type, "[", tag, "]")
		}
	}
	for i, outboundOptions := range options.Outbounds {
		var tag string
		if outboundOptions.Tag != "" {
			tag = outboundOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		// Refuse a tag already used by an ENDPOINT.
		//
		// Endpoints and outbounds are separate namespaces, but a lookup resolves an outbound first
		// and only falls back to an endpoint when no outbound matches, and the API lists both
		// collections. A tag used in both therefore creates two objects, shows the tag twice to a
		// client, and makes the endpoint permanently unreachable and unmeasurable - the
		// configuration appears to have an endpoint that silently does not exist.
		//
		// Endpoints are created before outbounds above, so the collision is detectable here.
		if _, endpointCollision := endpointManager.Get(tag); endpointCollision {
			return nil, E.New("outbound ", tag, " conflicts with an endpoint of the same tag")
		}
		outboundCtx := ctx
		if tag != "" {
			// TODO: remove this
			outboundCtx = adapter.WithContext(outboundCtx, &adapter.InboundContext{
				Outbound: tag,
			})
		}
		err = outboundManager.Create(
			outboundCtx,
			router,
			logFactory.NewLogger(F.ToString("outbound/", outboundOptions.Type, "[", tag, "]")),
			tag,
			outboundOptions.Type,
			outboundOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize outbound[", i, "] ", outboundOptions.Type, "[", tag, "]")
		}
		// Refuse fast_path on anything that is not a logical group that can carry it.
		//
		// This is the check that keeps the key GROUP-ONLY. Accepting it on a leaf would make
		// "fast_path": true on a node look like a node capability, which is precisely the model this
		// feature does not implement - the same node may be selected by an authorised group and by a
		// plain one, and only the group decides. Ignoring the key instead would leave an operator
		// believing a node had been authorised when nothing reads it, so it is an error naming the
		// outbound.
		//
		// The single assertion covers both refusals, because adapter.FastPathAuthorizedGroup embeds
		// adapter.OutboundGroup: a leaf fails it, and so does every group that does not declare the
		// marker - `loadbalance` among them, since it may own the dial of the flow it selected.
		if outboundOptions.FastPath != nil {
			created, loaded := outboundManager.Outbound(tag)
			if !loaded {
				return nil, E.New("outbound ", tag, " was created but cannot be looked up for fast_path validation")
			}
			_, canCarry := created.(adapter.FastPathAuthorizedGroup)
			if !canCarry {
				return nil, E.New("fast_path is not supported on outbound ", tag, " of type ", outboundOptions.Type,
					": it authorises the flows entering a logical GROUP, not the node that serves them, and "+
						"only a pure selection group (selector, urltest) may carry it")
			}
		}
	}

	// Providers are constructed after the static outbounds. An inline provider publishes its nodes
	// during this call (through the outbound manager's prepare-then-swap path), and those nodes must
	// be in the manager's list before the outbound manager's Start sorts and starts the graph. A
	// remote/local provider only records its options here; its nodes arrive when it starts.
	for i, providerOptions := range options.Providers {
		var tag string
		if providerOptions.Tag != "" {
			tag = providerOptions.Tag
		} else {
			tag = F.ToString(i)
		}
		err = providerManager.Create(
			ctx,
			router,
			logFactory,
			tag,
			providerOptions.Type,
			providerOptions.Options,
		)
		if err != nil {
			return nil, E.Cause(err, "initialize provider[", i, "] ", providerOptions.Type, "[", tag, "]")
		}
	}

	// Collect the explicit traffic classes before any flow is routed.
	//
	// The class is declared on the outbound envelope, where every outbound type shares it, so it is
	// gathered here into a tag-keyed map rather than pushed into each outbound object. See
	// route.TrafficClassPolicies for why the object itself must not carry it.
	//
	// Only outbounds that explicitly state a class appear. A configuration that never uses the
	// field produces an empty map, and classification then rests entirely on tag matching - which
	// is the mode a stock configuration runs in.
	trafficClassPolicies := make(route.TrafficClassPolicies)
	for i, outboundOptions := range options.Outbounds {
		if outboundOptions.TrafficClass == nil {
			continue
		}
		tag := outboundOptions.Tag
		if tag == "" {
			// Mirrors the fallback used when the outbound was created above, so a tagless entry
			// resolves to the same name the router will see.
			tag = F.ToString(i)
		}
		trafficClassPolicies[tag] = *outboundOptions.TrafficClass
	}
	router.SetTrafficClassPolicies(trafficClassPolicies)

	// Collect the explicit fast_path intents, for the same reason and by the same mechanism.
	//
	// Only groups that explicitly state one appear, so a configuration that never uses the field
	// produces an empty map - and the router then decides purely by the automatic tag rule, which is
	// the mode a stock configuration runs in. The validation above already refused the key on any
	// outbound that cannot carry it, so everything collected here is a logical group.
	//
	// Nothing is written to the leaf. The map is keyed by the GROUP's tag, and the only reader -
	// resolveFastPathRequest - walks the flow's own chain at setup time. That is what lets one node
	// selected by an authorised group and by a plain group produce two different answers.
	fastPathPolicies := make(route.FastPathPolicies)
	for i, outboundOptions := range options.Outbounds {
		if outboundOptions.FastPath == nil {
			continue
		}
		tag := outboundOptions.Tag
		if tag == "" {
			tag = F.ToString(i)
		}
		fastPathPolicies[tag] = *outboundOptions.FastPath
	}
	router.SetFastPathPolicies(fastPathPolicies)
	outboundManager.Initialize(func() (adapter.Outbound, error) {
		return direct.NewOutbound(
			ctx,
			router,
			logFactory.NewLogger("outbound/direct"),
			"direct",
			option.DirectOutboundOptions{},
		)
	})
	dnsTransportManager.Initialize(func() (adapter.DNSTransport, error) {
		return dnsTransportRegistry.CreateDNSTransport(
			ctx,
			logFactory.NewLogger("dns/local"),
			"local",
			C.DNSTypeLocal,
			&option.LocalDNSServerOptions{},
		)
	})
	httpClientManager.Initialize(func() (*httpclient.ManagedTransport, error) {
		// The `implicit-default-http-client` deprecation is NOT reported here.
		//
		// This initializer builds the shared default transport on first use, and the consumers are
		// not all the same deprecated shape: a remote RULE-SET without `http_client` is the case the
		// note names, while an outbound PROVIDER without `http_client` is an ordinary configuration
		// with no field to migrate at the provider's level. Reporting at construction made the note
		// fire for the second shape too, and a note is a modal warning in the Android client - every
		// subscription-based profile showed "Deprecated Warning" on every start.
		//
		// So the report belongs to the consumer that is actually deprecated; it lives in
		// route/rule/rule_set_remote.go, next to the fallback it describes. What remains the same is
		// the transport itself: default outbound, built once, shared.
		var httpClientOptions option.HTTPClientOptions
		httpClientOptions.DefaultOutbound = true
		return httpclient.NewTransport(ctx, logFactory.NewLogger("httpclient"), "", httpClientOptions)
	})
	if platformInterface != nil {
		err = platformInterface.Initialize(networkManager)
		if err != nil {
			return nil, E.Cause(err, "initialize platform interface")
		}
	}
	if needCacheFile {
		cacheFile := cachefile.New(ctx, logFactory.NewLogger("cache-file"), common.PtrValueOrDefault(experimentalOptions.CacheFile))
		service.MustRegister[adapter.CacheFile](ctx, cacheFile)
		internalServices = append(internalServices, cacheFile)
	}
	// The DNS client's cache backends are attached in preStart, not here. Attaching them during
	// construction moved the allocation of the sharded DNS caches from the service_start stage into
	// the construct stage, which is what the memory gate measures: base-construct-delta went from
	// ~18 KiB to ~96 KiB on CI and the gate failed on the v0.1.59 release commit. preStart runs before
	// any component starts, so a lookup started by an earlier component (the provider download) still
	// cannot read the stores while Start would be writing them. Start's own call is a no-op.
	if needClashAPI {
		clashServer, err := experimental.NewClashServer(ctx, logFactory.(log.ObservableFactory), common.PtrValueOrDefault(experimentalOptions.ClashAPI))
		if err != nil {
			return nil, E.Cause(err, "create clash-server")
		}
		internalServices = append(internalServices, clashServer)
	}
	if needV2RayAPI {
		v2rayServer, err := experimental.NewV2RayServer(logFactory.NewLogger("v2ray-api"), common.PtrValueOrDefault(experimentalOptions.V2RayAPI))
		if err != nil {
			return nil, E.Cause(err, "create v2ray-server")
		}
		if v2rayServer.StatsService() != nil {
			router.AppendTracker(v2rayServer.StatsService())
			internalServices = append(internalServices, v2rayServer)
			service.MustRegister[adapter.V2RayServer](ctx, v2rayServer)
		}
	}
	var ntpService *ntp.Service
	if ntpOptions.Enabled {
		if ntpOptions.WriteToSystem {
			err = adapter.CheckSecurityFeature(ctx, "NTP `write_to_system`")
			if err != nil {
				return nil, err
			}
		}
		ntpDialer, err := dialer.New(ctx, ntpOptions.DialerOptions, ntpOptions.ServerIsDomain())
		if err != nil {
			return nil, E.Cause(err, "create NTP service")
		}
		ntpService = ntp.NewService(ntp.Options{
			Context:       ctx,
			Dialer:        ntpDialer,
			Logger:        logFactory.NewLogger("ntp"),
			Server:        ntpOptions.ServerOptions.Build(),
			Interval:      time.Duration(ntpOptions.Interval),
			WriteToSystem: ntpOptions.WriteToSystem,
		})
		timeService.TimeService = ntpService
	}
	// The read-only status surface, created HERE: the object graph it describes is complete, and the
	// Box is about to take ownership of it.
	//
	// # Who builds the resolver, and on what
	//
	// `outboundManager.Outbound` and nothing else. It is the canonical read-only lookup this tree
	// has - common/physicalpath's Resolver doc names it as such - because it answers from the
	// outbound map and falls back to the ENDPOINT namespace, which is exactly the lookup the dial
	// path performs. A resolver built on `Outbounds()` would hand a walk a snapshot of a slice that
	// ignores endpoints; one built on the registry would skip the tag collision rules the manager
	// enforces. The manager also owns `m.access`, so the lookup is safe for concurrent reads
	// without this Box holding anything.
	//
	// # Why the Snapshot is EMPTY
	//
	// A Snapshot entry REPLACES the live answer, and the only selection this Box may state as the
	// path is one the group itself has committed. Filling `Selections` from the configuration's
	// declared defaults, or from a cachefile's stored member, would present a preference as the
	// route the traffic takes - the defect protocol/group/selector.go's References() was corrected
	// for and that Status re-checks per group. Nothing here needs a pin: `Build` takes a preview
	// that consumes no group state (no round-robin cursor, no sticky key, no URLTest measurement),
	// which is the property the status answer is allowed to rely on.
	statusView, statusResolver := newStatusSurface(outboundManager.Outbound)
	box := &Box{
		ctx:                 ctx,
		ownedURLTestHistory: ownedURLTestHistory,
		network:             networkManager,
		endpoint:            endpointManager,
		inbound:             inboundManager,
		outbound:            outboundManager,
		catalogStore:        catalogStore,
		provider:            providerManager,
		dnsTransport:        dnsTransportManager,
		service:             serviceManager,
		certificateProvider: certificateProviderManager,
		dnsRouter:           dnsRouter,
		connection:          connectionManager,
		router:              router,
		referenceManager:    referenceManager,
		httpClientService:   httpClientService,
		createdAt:           createdAt,
		runtimeCoordinator:  runtimeCoordinator,
		uploadBudget:        uploadBudget,
		pauseManager:        pauseManager,
		pauseCallback:       pauseCallback,
		debugOptions:        debugOptions,
		logFactory:          logFactory,
		logger:              logFactory.Logger(),
		internalService:     internalServices,
		ntpService:          ntpService,
		scope:               adapter.NewScope(ctx, logFactory.Logger()),
		statusView:          statusView,
		statusResolver:      statusResolver,
	}
	// Set after the literal because the field is an atomic pointer: it is read from a device fact's
	// goroutine while close() clears it, so it cannot be assigned as part of the literal.
	box.powerGovernor.Store(powerGovernor)

	// Releasing reusable connections is deferred to DEEP_IDLE rather than done the moment the screen
	// goes off, and that timing is the whole point.
	//
	// The Apple client used to call CloseIdleConnections() from pause(), which is the shape the brief
	// names as a trap: it looks like a saving, and it turns every unlock into a pile of DNS, TLS and
	// QUIC handshakes at exactly the moment the user wants a request answered. What the pool is worth
	// depends on how long the device stays asleep - a screen that goes off for a minute should cost
	// nothing, and a phone left in a pocket for an afternoon should not hold sockets it will not use.
	// DEEP_IDLE is precisely that distinction: the device has been paused, and no real traffic has
	// moved, for Policy.DeepIdleAfter.
	//
	// Business connections are untouched at every state. The governor closes nothing itself; it
	// reports, and this is the one place that reacts by releasing only what exists to be reused.
	powerGovernor.AddObserver(func(state power.State) {
		if state != power.StateDeepIdle {
			return
		}
		// Re-check before acting, because notifications are coalesced: flushNotifications delivers the
		// state as it is when the flush runs, but real traffic can move the governor on between that
		// read and this call. The two directions are not equally bad - missing an idle-pool release
		// costs one wakeup's worth of sockets, while releasing a pool that traffic has just started
		// using costs a handshake at the worst possible moment - so this errs toward doing nothing.
		if powerGovernor.State() != power.StateDeepIdle {
			return
		}
		box.CloseIdleConnections()
	})

	boxConstructed = true
	return box, nil
}

func (s *Box) PreStart() error {
	err := s.preStart()
	if err != nil {
		s.Close()
		return err
	}
	s.logger.Info("sing-box pre-started (", F.Seconds(time.Since(s.createdAt).Seconds()), "s)")
	return nil
}

func (s *Box) Start() error {
	err := s.start()
	if err != nil {
		s.Close()
		return err
	}
	s.logger.Info("sing-box started (", F.Seconds(time.Since(s.createdAt).Seconds()), "s)")
	return nil
}

type boxComponent struct {
	name      string
	lifecycle adapter.Lifecycle
}

func (s *Box) startComponents(stage adapter.StartStage, components ...boxComponent) error {
	for _, component := range components {
		err := s.scope.Start(component.name, component.lifecycle, stage)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Box) startInternalServices(stage adapter.StartStage) error {
	for _, lifecycleService := range s.internalService {
		err := s.scope.Start(lifecycleService.Name(), lifecycleService, stage)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Box) preStart() error {
	// Attach the DNS cache stores here rather than in New: the sharded caches must be allocated at
	// start time, not construction time, or base-construct-delta fails its budget (the v0.1.59 release
	// carried that regression: ~96 KiB against a 25 608-byte budget). This runs before every component
	// below, so the provider download still cannot race a cache write, and the client's own Start call
	// stays a no-op.
	if s.dnsRouter != nil {
		s.dnsRouter.AttachCacheStores()
	}
	monitor := taskmonitor.New(s.logger, C.StartTimeout)
	monitor.Start("start logger")
	err := s.logFactory.Start()
	monitor.Finish()
	if err != nil {
		return E.Cause(err, "start logger")
	}
	// Registered before every component, so reverse-order cleanup stops the coordinator LAST: a
	// resource must be unregistered by its own cleanup before the coordinator that would call it
	// goes away. Both are named for the bounded close diagnostic: if either Close is the one that
	// wedges, the report says which owner, not just "cleanup".
	s.scope.AddNamed("close runtime-coordinator", s.runtimeCoordinator.Close)
	s.scope.AddNamed("close log-factory", s.logFactory.Close)
	// Close the URL-test storage THIS Box created, and only that one.
	//
	// Putting it on the context does not make it part of the lifecycle: without a cleanup a
	// standalone Box left the storage live after Close, with its closed flag unset, its maps
	// retained and late writers still accepted - so a measurement that finished after teardown
	// could write into a Box that no longer existed. A storage the CALLER supplied is not touched,
	// because the Box does not own it and the daemon closes its own.
	if s.ownedURLTestHistory != nil {
		ownedURLTestHistory := s.ownedURLTestHistory
		s.scope.AddNamed("close url-test-history", func() error {
			s.ownedURLTestHistory = nil
			return ownedURLTestHistory.Close()
		})
	}
	applyDebugOptions(s.debugOptions)
	debugHTTPServer, err := startDebugHTTPServer(s.logger, s.debugOptions)
	if err != nil {
		return err
	}
	if debugHTTPServer != nil {
		s.scope.AddNamed("close debug-http-server", debugHTTPServer.Close)
	}
	err = s.startInternalServices(adapter.StartStateInitialize) // cache-file clash-api v2ray-api
	if err != nil {
		return err
	}
	err = s.startComponents(adapter.StartStateInitialize,
		boxComponent{s.httpClientService.Name(), s.httpClientService},
		boxComponent{"network", s.network},
		boxComponent{"dns-transport", s.dnsTransport},
		boxComponent{"dns-router", s.dnsRouter},
		boxComponent{"connection", s.connection},
		boxComponent{"router", s.router},
		boxComponent{"outbound", s.outbound},
		boxComponent{"endpoint", s.endpoint},
		boxComponent{"provider", s.provider},
		boxComponent{"certificate-provider", s.certificateProvider},
		boxComponent{"inbound", s.inbound},
		boxComponent{"service", s.service},
	)
	if err != nil {
		return err
	}
	err = s.startComponents(adapter.StartStateStart,
		boxComponent{"outbound", s.outbound},
		boxComponent{"dns-transport", s.dnsTransport},
		boxComponent{"network", s.network},
		boxComponent{"connection", s.connection},
		boxComponent{s.httpClientService.Name(), s.httpClientService},
		boxComponent{"provider", s.provider},
		boxComponent{"router", s.router},
		boxComponent{"dns-router", s.dnsRouter},
	)
	if err != nil {
		return err
	}
	return nil
}

func (s *Box) start() error {
	err := s.preStart()
	if err != nil {
		return err
	}
	err = s.startInternalServices(adapter.StartStateStart)
	if err != nil {
		return err
	}
	if s.ntpService != nil {
		done := adapter.LogElapsed(s.logger, "start ntp service")
		err = s.ntpService.Start()
		done()
		if err != nil {
			return E.Cause(err, "start ntp service")
		}
		s.scope.AddNamed("close ntp-service", s.ntpService.Close)
	}
	err = s.startComponents(adapter.StartStateStart,
		boxComponent{"certificate-provider", s.certificateProvider},
		boxComponent{"inbound", s.inbound},
		boxComponent{"service", s.service},
	)
	if err != nil {
		return err
	}
	err = s.startComponents(adapter.StartStatePostStart,
		boxComponent{"outbound", s.outbound},
		boxComponent{"provider", s.provider},
		boxComponent{"network", s.network},
		boxComponent{"dns-transport", s.dnsTransport},
		boxComponent{"dns-router", s.dnsRouter},
		boxComponent{"connection", s.connection},
		boxComponent{"router", s.router},
		boxComponent{"endpoint", s.endpoint},
		boxComponent{"certificate-provider", s.certificateProvider},
		boxComponent{"inbound", s.inbound},
		boxComponent{"service", s.service},
	)
	if err != nil {
		return err
	}
	err = s.startInternalServices(adapter.StartStatePostStart)
	if err != nil {
		return err
	}
	err = s.startComponents(adapter.StartStateStarted,
		boxComponent{"network", s.network},
		boxComponent{"dns-transport", s.dnsTransport},
		boxComponent{"dns-router", s.dnsRouter},
		boxComponent{"connection", s.connection},
		boxComponent{"router", s.router},
		boxComponent{"outbound", s.outbound},
		boxComponent{"endpoint", s.endpoint},
		boxComponent{"provider", s.provider},
		boxComponent{"certificate-provider", s.certificateProvider},
		boxComponent{"inbound", s.inbound},
		boxComponent{"service", s.service},
	)
	if err != nil {
		return err
	}
	err = s.startInternalServices(adapter.StartStateStarted)
	if err != nil {
		return err
	}
	// The box is not started until the network manager has observed the network it is on.
	//
	// Its first environment observation is a transition in the machinery - it claims an epoch, runs a
	// reset body and commits - and on the ordinary update path it runs on a goroutine spawned during
	// the network component's PostStart. That goroutine can land after this function has returned,
	// while a caller's first connection is already in flight, and the connection is then refused or
	// cancelled by a transition that describes no change at all: the box was still learning which
	// network it is on. So the last thing Start does is establish that observation, here, where every
	// component has finished starting and no caller has been told the box is up.
	if s.network != nil {
		s.network.EstablishInitialNetworkEnvironment()
	}
	// This is deliberately the last statement of start: the trigger reads the two flow counters as
	// evidence and must not mistake construction or the initial environment observation for business
	// activity. It installs only on a platform/owner where no automatic memory owner already exists.
	s.startIdleMaintenance()
	return nil
}

func (s *Box) Close() error {
	// Idempotent, and safe against a concurrent second call: a repeat Close joins the first one
	// rather than unregistering a callback that is already gone or walking a half-torn-down scope.
	s.closeOnce.Do(func() {
		// A caller blocked in Close is not told why. Arm the bounded close report inside the
		// once-protected teardown so exactly one real attempt owns the timeout and its cause.
		stop := func() {}
		if check := service.PtrFromContext[leakcheck.Check](s.scope.Context()); check != nil {
			stop = check.WatchClose()
		}
		defer stop()
		// Scope cleanups are isolated and recovered inside adapter.Scope.Close, which reports a
		// cleanup panic as the same "panic during close: ..." error this recover used to produce and
		// then lets close() continue to the catalog store. The recover stays as the backstop for a
		// panic OUTSIDE the drain (the status view, the power governor, the catalog store, a future
		// phase): sync.Once must not leave closeErr nil on the next Close, or a repeated Close would
		// report success after a half-finished teardown.
		closeErr := func() (closeErr error) {
			defer func() {
				if recovered := recover(); recovered != nil {
					closeErr = E.New("panic during close: ", recovered)
				}
			}()
			return s.close()
		}()
		s.closeErr.Store(&closeErr)
	})
	stored := s.closeErr.Load()
	if stored == nil {
		return nil
	}
	return *stored
}

func (s *Box) close() error {
	// The top-level close phases are timed for the debug line at the end of this function. They are
	// bounded and documented as non-blocking; the one phase that can wait without a bound is the
	// scope drain, and that is where the bounded watchdog lives (adapter.Scope). Nothing below may
	// use these timings to decide anything - they exist so a slow close can be attributed.
	closeStarted := time.Now()
	// The status view is detached FIRST - before the pause callback, before the governor, and
	// before the scope walks a single component.
	//
	// # Why this is the linearisation point, and why it is here rather than last
	//
	// Everything below this line tears down the object graph the status view reads. A view that was
	// still answered from after that point would report hops of a closed box as the current path,
	// which is the one lie this whole surface exists to prevent - and a caller reading a diagnostic
	// is precisely the caller who cannot tell a live tunnel from a dismantled one.
	//
	// Disconnect publishes one bool and returns: it does NOT wait for a snapshot in flight, so this
	// cannot block teardown behind a reporter that is slow or wedged - the case that matters, since
	// a hop's status method belongs to an adapter this Box does not control. The other half of the
	// rule is in physicalpath: a snapshot reads the generation before it observes anything and
	// again after, and one whose observation straddled this call discards its own result rather
	// than publishing a half-live path.
	//
	// It runs INSIDE closeOnce, so a repeated or concurrent Close reaches it exactly once - the
	// same property that keeps every other cleanup below from running twice.
	//
	// A nil view is a legal value here (the receiver contract on physicalpath.StatusView), which
	// is what keeps a Box assembled by a test - or one that never reached the status construction
	// above - closing without a status surface at all.
	s.statusView.Disconnect()
	viewElapsed := time.Since(closeStarted)
	pauseStarted := time.Now()
	// The callback is unregistered first and the governor closed below. Snapshot-based pause
	// dispatch means Unregister does not wait for a callback that was already captured: an
	// in-flight callback may still overlap governor Close. That overlap is why the governor's
	// methods must remain closed-aware; Unregister is not a dispatch fence.
	if s.pauseManager != nil && s.pauseCallback != nil {
		s.pauseManager.UnregisterCallback(s.pauseCallback)
		s.pauseCallback = nil
	}
	pauseElapsed := time.Since(pauseStarted)
	governorStarted := time.Now()
	// Loaded once, closed, then cleared: a device fact that resolves this Box concurrently sees
	// either the governor (already closed, and every entry point of it is closed-aware) or nil. What
	// it must never see is a torn pointer, which is what the plain field allowed.
	if governor := s.powerGovernor.Load(); governor != nil {
		governor.Close()
		s.powerGovernor.Store(nil)
	}
	governorElapsed := time.Since(governorStarted)
	// The scope owns teardown. Every component registered through scope.Start, and everything that
	// added itself through scope.Add, is closed here in reverse registration order - which is the
	// ordering the old hand-written close list was trying to express.
	scopeStarted := time.Now()
	closeErr := s.scope.Close()
	// Descriptors were closed by the scope drain; a record whose last reference is gone is
	// unlinked now. Closing after the drain (not before) keeps a late build readable during the
	// close window, as the store contract requires.
	if s.catalogStore != nil {
		s.catalogStore.Close()
	}
	// One debug line per close, with the phase that was slow. The scope drain's own worst stage is
	// named by the bounded watchdog inside it when it wedges; when it merely takes a while, its
	// slow-cleanup lines carry the detail.
	if s.logger != nil {
		s.logger.Debug("close: status-view ", viewElapsed.Round(time.Millisecond),
			", pause-callback ", pauseElapsed.Round(time.Millisecond),
			", power-governor ", governorElapsed.Round(time.Millisecond),
			", scope ", time.Since(scopeStarted).Round(time.Millisecond),
			" (total ", time.Since(closeStarted).Round(time.Millisecond), ")")
	}
	return closeErr
}

func (s *Box) Network() adapter.NetworkManager {
	return s.network
}

func (s *Box) Router() adapter.Router {
	return s.router
}

func (s *Box) Inbound() adapter.InboundManager {
	return s.inbound
}

func (s *Box) Outbound() adapter.OutboundManager {
	return s.outbound
}

func (s *Box) Endpoint() adapter.EndpointManager {
	return s.endpoint
}

// selectionStatusReporter is the read-only capability a control group publishes about its OWN
// selection: which one of the four things it knows, plus the evidence for the three it is not in.
//
// # Why it is an interface here rather than a concrete type
//
// The Box must not care which group implementation it is reading - the capability is the contract,
// exactly as physicalpath's optional hop reporters are. A group that does not implement it keeps the
// model's References-derived answer, which is the right answer for a group that publishes one.
type selectionStatusReporter interface {
	SelectionStatus() boxGroup.SelectionReport
}

// newStatusSurface builds the pair a Box owns: the read-only view, and the read-only walk it answers
// through. It is a named function so the construction `New` performs is the construction a test can
// perform, which is what lets a lifecycle test drive the real view rather than a look-alike.
//
// lookup MUST be read-only and MUST NOT create anything; see the Resolver contract in
// common/physicalpath. The Snapshot is deliberately empty - see the call site in New for why an
// entry there would state a selection the group has not committed.
func newStatusSurface(lookup func(tag string) (adapter.Outbound, bool)) (*physicalpath.StatusView, *physicalpath.Resolver) {
	return physicalpath.NewStatusView(), physicalpath.NewResolver(lookup, physicalpath.Snapshot{})
}

// Status reports the read-only status of the path the named root currently resolves to.
//
// This is the whole of the Box's status surface, and it is OPTIONAL: nothing in this Box's own
// lifecycle calls it, and a client that never does pays one mutex and one closure. It exists so a
// client CAN read it - the model in common/physicalpath is only useful once something in the
// lifecycle owns a view, and until now nothing did.
//
// # What it answers, and what it refuses to answer
//
// The result is a VALUE: every field is a copy, taken for this call. It describes the hops `Build`
// reconstructs in PACKET order, each with the readiness its owner reports, the error it has already
// observed, and its capacity. A hop that reports nothing is UNKNOWN with a reason; "the object was
// constructed" is never returned as "the peer answers".
//
//   - Before Start, an outbound exists but has committed no selection, so a group reports no live
//     member and the path is UNKNOWN - never the configuration's default, never a cachefile's stored
//     preference, and never READY.
//   - After Close - including a Close reached through a failed Start - the view is disconnected and
//     the answer says so, whatever the caller asks for.
//   - A Box that has no view at all answers the same way rather than with a blank PathStatus, which
//     would read as "a path was walked and nothing was wrong with it".
//
// network is the flow the question is about ("tcp", "udp", or "" for no requirement). root is a tag
// in the outbound or ENDPOINT namespace - the same namespace the dial path resolves in.
//
// # Read-only, in the strong sense
//
// It dials nothing, resolves nothing, starts nothing, measures no latency, runs no URLTest, and
// takes no selection. The walk it performs is `Build`, whose preview consumes no group state, and the
// only group method this file calls itself is `SelectionStatus`, which is documented and tested as a
// read that changes nothing. It holds no lock across a call into a hop, so a hop reporter may call it
// back - a re-entrant read performs its own walk and neither sees nor disturbs the outer one.
//
// # The one cost, stated rather than hidden
//
// Explaining a group that has committed nothing asks that group for its own report, and an unstarted
// selector answers from the cachefile - the same read-only `LoadSelected` its own Start performs. It
// is a bounded read of state the selector already owns, not a probe, and it happens only while no
// member is live; once a member is committed the report is an atomic load. A caller reading a
// diagnostic before Start is the caller who most needs the preference named, so the read is bought
// deliberately rather than avoided.
//
// # Why the view is not handed out
//
// A `*physicalpath.StatusView` carries the one mutator in this surface - `Disconnect` - so returning
// it would let a caller detach the Box's own diagnostic, or hand a second component a capability to
// do so. This method returns values instead, and a caller that mutates what it gets back changes
// nothing here: the next call walks the graph again.
func (s *Box) Status(root string, network string) physicalpath.PathStatus {
	status := s.statusView.SnapshotStatus(
		s.statusResolver,
		physicalpath.TagOrOutbound{Tag: root},
		physicalpath.Options{Network: network},
	)
	// The control nodes are re-read from each group's own report. It is skipped entirely when there
	// is no resolver to look a group up through, which is also the case for the answers that never
	// walked - an absent or disconnected view has no controls to explain.
	if s.statusResolver == nil {
		return status
	}
	for index := range status.Controls {
		s.explainSelection(&status.Controls[index])
	}
	return status
}

// explainSelection replaces the model's References-derived answer for one control node with the
// group's OWN report, when the group publishes one.
//
// # Why the group's own report is the authority
//
// `physicalpath`'s control node is derived from `adapter.Referrer`, which publishes the COMMITTED
// member and nothing else. That is never wrong, and it is not the whole answer: from it a reader
// cannot tell whether nothing is committed because the configuration names a default, because a
// cachefile holds a stored preference, or because there is no preference at all. Those are three
// different facts with three different remedies, and `SelectionStatus` is the read that separates
// them.
//
// # The one rule
//
// `Committed` is true EXACTLY when the group reports its live slot filled, and the decision is the
// member that slot holds. A configured default (`SelectionConfigured`) and a stored preference
// (`SelectionPersisted`) are PREFERENCES - what a start WOULD install, not what any flow takes - so
// neither is ever reported as this group's decision. Presenting one as the current value would
// describe a route the traffic may not take, which is the same defect `protocol/group/selector.go`'s
// References() was corrected for; this is where the Box stops it from reaching a caller.
func (s *Box) explainSelection(node *physicalpath.ControlNode) {
	object, loaded := s.statusResolver.Lookup(node.Tag)
	if !loaded || object == nil {
		return
	}
	reporter, isReporter := object.(selectionStatusReporter)
	if !isReporter {
		// A group that does not publish its own selection - a urltest, a balancing group - keeps
		// the model's answer. It is not second best: for a per-flow group the model's "no single
		// decision describes this path" is exactly right.
		return
	}
	report := reporter.SelectionStatus()
	if report.State == boxGroup.SelectionCommitted {
		if !node.Committed || node.Decision != report.Committed {
			// The group moved after the walk captured this path. Keep the walk's snapshot: rewriting
			// Decision here would make Controls disagree with the Hops returned in the same answer.
			return
		}
		node.Reason = ""
		return
	}
	if node.Committed {
		// The walk saw a committed member; a later uncommitted report must not erase it.
		return
	}
	// Nothing is committed. The decision field stays EMPTY - a preference is not a decision - and
	// the reason names which of the three remaining states this is, with its evidence.
	node.Decision = ""
	node.Committed = false
	var reason strings.Builder
	reason.WriteString("this group has committed no member, so no single member describes the traffic it carries; " +
		"its selection is ")
	reason.WriteString(report.State.String())
	switch report.State {
	case boxGroup.SelectionConfigured:
		reason.WriteString(": the configuration names ")
		reason.WriteString(quoteTag(report.ConfiguredDefault))
		reason.WriteString(" as this group's default, which is the preference a start would install and not what any flow takes")
	case boxGroup.SelectionPersisted:
		reason.WriteString(": the cachefile holds ")
		reason.WriteString(quoteTag(report.Persisted))
		reason.WriteString(" as this group's stored selection, which this group declares, and which is likewise a preference a start would restore rather than a commitment")
	default:
		reason.WriteString(": neither the configuration nor the cachefile names a member, and the group has not started")
	}
	if report.PersistedRejected != "" {
		reason.WriteString("; the cachefile holds ")
		reason.WriteString(quoteTag(report.PersistedRejected))
		reason.WriteString(", which this group does not declare, so it was refused")
	}
	node.Reason = reason.String()
}

// quoteTag renders a configuration tag the way a diagnostic should show it: quoted, so an empty or
// whitespace-bearing tag is visible as itself rather than as a gap in the sentence.
func quoteTag(tag string) string {
	return "\"" + tag + "\""
}

func (s *Box) CreatedAt() time.Time {
	return s.createdAt
}

func (s *Box) CloseIdleConnections() {
	// This is the same managed walk as NetworkManager.TrimIdlePools: every lazy owner reached by
	// the reference walk reports NotifyIdleWalk (ReclaimCauseIdleWalkReport). Keep that same-walk
	// fan-out inside a Begin/EndIdleWalk batch so it cannot each start or follow-up a sweep. The
	// batch is closed BEFORE the boundary request below: only per-object reports are suppressed,
	// never the completed-walk boundary (another walk's report/boundary stays independent), and a
	// boundary arriving while a sweep is already in flight still takes the normal rerun path.
	s.outbound.BeginIdleWalk()
	func() {
		defer s.outbound.EndIdleWalk()
		s.referenceManager.CloseIdleConnections()
	}()
	// The walk is also the deferred budget's documented trigger. See
	// requestDeferredReclaimAfterIdleWalk for why the request belongs here and not only to the
	// nodes that implement their own report.
	s.requestDeferredReclaimAfterIdleWalk()
}

// DeviceSlept publishes the Apple lifecycle's "the device is going to sleep" fact.
//
// It is the sleep EDGE and the device LEVEL pause together, in that order; see box_lifecycle.go for
// why the order is not arbitrary and for what each Apple fact means. It exists because the pause
// manager's device axis is a LEVEL, and on a platform whose resume is not a wake a level with no
// lift would be entered once and held for the life of the process.
//
// No pool is closed here. The verdict belongs to the resume, when the sleep duration is finally
// known, and the policy's short-sleep band deliberately keeps everything.
func (s *Box) DeviceSlept() {
	s.lifecycle().slept()
}

// DeviceResumed publishes the Apple lifecycle's "the extension is running again" edge.
//
// It is deliberately NOT a device wake, and it deliberately publishes NOTHING. On iOS the platform
// resumes the extension for every push and background task while the device is still locked, so a
// resume cannot be allowed to lift the device pause: that would release health checks, probes,
// provider refreshes and statistics for a phone in a pocket - and a push notification lights the lock
// screen, so "the display is on" cannot be used as a proxy for it either.
//
// It is also not a reuse boundary. An earlier revision called governor.Resumed() here, and one
// 28 m 24 s lock with 13 extension resumes produced 13 anchors and a 12-boundary measurement whose
// last boundary reported 28.29 seconds - the measurement was destroyed by the resumes themselves.
// The boundary is owed at the END of the episode, which on iOS is the unlock (`LockStateChanged(false)`
// -> `woke()`), and on macOS is the system wake, which takes the `CommandServer.Wake` branch that
// lifts the level and resets the network.
//
// It is a method rather than a direct call into the governor because the governor is owned by this
// composition root: the bridge between a platform's lifecycle vocabulary and the core's belongs where
// applyPauseEvent already is, and an embedder should reach a lifecycle fact, not a policy object.
func (s *Box) DeviceResumed() {
	s.lifecycle().resumed()
}

// DeviceWoke publishes the dedicated device-wake host event: the device just became usable.
//
// It is the only Apple fact that lifts the device pause, and on iOS it is delivered by an unlock
// (`lockstate == 0`) or by the embedder's own explicit call. It publishes the reuse verdict and then
// releases the level, so the work the release permits dials a path that is known to be new.
//
// A platform that reports no such event keeps its pause. That is a stated limitation and not
// something to be worked around with a timer: no timer can tell a locked phone from an unlocked one,
// and guessing releases speculative work for a phone in a pocket.
func (s *Box) DeviceWoke() {
	s.lifecycle().woke()
}

// ScreenStateChanged applies the Apple display fact.
//
// Off pauses and starts a measurement; on publishes the resume edge and nothing else. The asymmetry
// is the point - see box_lifecycle.go - because a display lights up for a push notification and for
// raise-to-wake, neither of which is a person using the device.
func (s *Box) ScreenStateChanged(on bool) {
	s.lifecycle().screenState(on)
}

// LockStateChanged applies the Apple lock fact.
//
// Locking pauses and starts a measurement; UNLOCKING is the device wake, and it is the only fact
// that releases the level.
func (s *Box) LockStateChanged(locked bool) {
	s.lifecycle().lockState(locked)
}

// ReconcileScreenState applies a CURRENT-STATE read of the Apple display fact.
//
// The sibling of ScreenStateChanged, and the difference between them is the whole of P1-C: that one
// is an EDGE the platform witnessed and it starts a new reuse measurement, this one is a LEVEL a
// re-read established and it may not move a measurement that is already running. A client takes a
// current-state read at observer start and on every NetworkExtension resume, and the resume arrives
// after the core has already been woken - so publishing an edge there destroys the measurement it
// was taken to preserve. See box_lifecycle.go.
func (s *Box) ReconcileScreenState(on bool) {
	s.lifecycle().reconcileScreenState(on)
}

// ReconcileLockState applies a CURRENT-STATE read of the Apple lock fact.
//
// Locked reconciles the pause without touching the measurement's anchor; unlocked is refused, because
// a re-read cannot establish that a person unlocked the device and releasing the level on one would
// be the wake storm this axis exists to prevent. See box_lifecycle.go.
func (s *Box) ReconcileLockState(locked bool) {
	s.lifecycle().reconcileLockState(locked)
}

func (s *Box) LogFactory() log.Factory {
	return s.logFactory
}
