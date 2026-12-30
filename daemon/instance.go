package daemon

import (
	"bytes"
	"context"
	"net/netip"
	"sync"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/artifact"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/clashmode"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tun"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/gofrs/uuid/v5"
)

type Instance struct {
	ctx      context.Context
	cancel   context.CancelFunc
	instance *box.Box
	// instanceIdentity is allocated before box.New so early diagnostics carry the same
	// generation as the running service. setInstanceLocked publishes this identity instead of
	// minting a second one.
	instanceIdentity string
	// options is the document this Box was built from, and revision identifies the profile it was
	// parsed out of. Together they are what a change plan compares against: the same document a
	// start would build, not a second reading of the profile text.
	options  option.Options
	revision string
	// overrideOptions are the run-only overrides this Box was actually built with (the platform's
	// TUN patch and package selection), or nil when it was built without any.
	//
	// They are kept because they are part of the document above: `parseEffectiveOptions` has
	// ALREADY merged them into `options`, so a plan that parses the candidate without them compares
	// two documents that differ by the override - a difference the apply did not make and would not
	// reproduce. The default input for a preview is therefore the overrides the running document
	// was built from, not `nil`.
	overrideOptions       OverrideOptions
	hasOverrides          bool
	connectionManager     adapter.ConnectionManager
	clashMode             *clashmode.Manager
	trafficManager        *trafficcontrol.Manager
	cacheFile             adapter.CacheFile
	pauseManager          pause.Manager
	pauseCallback         *list.Element[pause.Callback]
	urlTestHistoryStorage *urltest.HistoryStorage
	outboundManager       adapter.OutboundManager
	endpointManager       adapter.EndpointManager
	// providerManager is the box's provider set. It is a narrow interface so a manual refresh
	// can be tested without a live box, and so this holds only what the refresh needs.
	providerManager providerSource
	// artifactRefs is what this Box published, by artifact key. Persisted with the configuration
	// so a recovery can pin the exact versions it ran.
	artifactRefs *artifact.ReferenceSet
	logFactory   log.Factory
	// The optional Power Report consumers wired for THIS Box: the oomkiller reclaim sink and
	// memory-diagnostics observer. They follow the settings switch without a Box rebuild, so
	// the manager's recording-state listener calls syncPowerReportWiring after Start/Close.
	// powerReportAccess serialises that rewiring with Instance.Close, which removes the listener.
	powerReportAccess     sync.Mutex
	powerReportManager    *powerreport.Manager
	powerReportOOM        *oomkiller.Service
	powerReportUnregister func()
	// powerReportCloseUnregister removes the leaf preparer which finalizes and detaches the
	// diagnostics observer before Manager.Close hides and closes the active recorder. It is
	// separate from the state listener: that listener re-enters powerReportAccess wiring,
	// whereas a blocked sample can hold serviceAccess while waiting for powerReportAccess.
	powerReportCloseUnregister func()
	// powerReportWiredRecorder is the recorder the oomkiller consumers are currently attached
	// to. Keeping it makes sync idempotent when two state notifications race and arrive
	// after the state has already reached the same recorder again.
	powerReportWiredRecorder *powerreport.Recorder
	// copyObservationTestHook is a test-only deterministic barrier for the sampling
	// authorization path: stage 0 runs after the candidate recorder token was captured and
	// stage 1 runs after the recording-match check under powerReportAccess, before Enable.
	// It is nil in production.
	copyObservationTestHook func(stage int)
}

func (s *StartedService) CheckConfig(ctx context.Context, configContent string) error {
	selectedLocale := locale.FromContext(ctx)
	ctx, _ = locale.ContextWithLocale(s.ctx, selectedLocale.Locale)
	ctx = service.ExtendContext(ctx)
	options, err := parseConfig(ctx, configContent)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: options,
	})
	if err == nil {
		instance.Close()
	}
	return err
}

func (s *StartedService) FormatConfig(ctx context.Context, configContent string) (string, error) {
	selectedLocale := locale.FromContext(ctx)
	ctx, _ = locale.ContextWithLocale(s.ctx, selectedLocale.Locale)
	options, err := parseConfig(ctx, configContent)
	if err != nil {
		return "", err
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(options)
	if err != nil {
		return "", err
	}
	return buffer.String(), nil
}

type OverrideOptions struct {
	AutoRedirect   bool
	IncludePackage []string
	ExcludePackage []string
	// LoopbackAddress is what the platform asks the effective TUN to answer for locally.
	//
	// It exists because the address is not in the user's configuration and must never be written
	// into it: the Apple client's "Local Signing Loopback" switch travels down the start options,
	// and this is where it becomes configuration for this run only. Every other platform leaves
	// this nil, which makes the merge below a no-op - same code path, no new behaviour.
	LoopbackAddress []netip.Addr
}

// tunAutoRedirectDecision records what the profile asked for and what the platform override made
// effective. It is diagnostic input only: the document and the apply path still use the effective
// option, but an operator can now tell why auto_redirect did not appear in the log.
type tunAutoRedirectDecision struct {
	TUNFound              bool
	ProfileAutoRedirect   bool
	AutoRoute             bool
	OverrideProvided      bool
	OverrideAutoRedirect  bool
	EffectiveAutoRedirect bool
}

func (d tunAutoRedirectDecision) message() string {
	if !d.TUNFound {
		if d.OverrideProvided && d.OverrideAutoRedirect {
			return "auto_redirect decision: ignored (platform override auto_redirect=true, but the profile has no TUN inbound)"
		}
		return ""
	}
	if d.EffectiveAutoRedirect {
		if d.OverrideProvided && d.OverrideAutoRedirect {
			if d.ProfileAutoRedirect {
				return "auto_redirect decision: effective=true (profile auto_redirect=true, auto_route=true, platform override auto_redirect=true)"
			}
			return "auto_redirect decision: effective=true (profile auto_redirect=false, auto_route=true, platform override auto_redirect=true)"
		}
		if d.AutoRoute {
			return "auto_redirect decision: effective=true (profile auto_redirect=true, auto_route=true, no platform override)"
		}
		return "auto_redirect decision: invalid (profile auto_redirect=true, auto_route=false, no platform override; TUN construction rejects auto_redirect without auto_route)"
	}
	if !d.ProfileAutoRedirect && !(d.OverrideProvided && d.OverrideAutoRedirect) {
		return ""
	}
	if d.OverrideProvided {
		return "auto_redirect decision: effective=false (profile auto_redirect=" + boolText(d.ProfileAutoRedirect) +
			", auto_route=" + boolText(d.AutoRoute) +
			", platform override auto_redirect=" + boolText(d.OverrideAutoRedirect) + ")"
	}
	return "auto_redirect decision: effective=false (profile auto_redirect=" + boolText(d.ProfileAutoRedirect) +
		", auto_route=" + boolText(d.AutoRoute) + ", no platform override)"
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// applyTUNOverrides applies the platform's overrides to the ONE TUN inbound this service drives.
//
// # Why the first TUN, and only the first
//
// These overrides describe how the *packet tunnel this process runs inside* should behave, and
// there is exactly one of those. A configuration with no TUN is legal (a plain proxy) and gets
// nothing; a configuration with several is a shape the Apple client does not produce, and the
// established behaviour of these overrides is to patch the first. Silently editing a second TUN
// would be worse than leaving it alone: it would change an inbound the platform never asked
// about.
//
// # What the loopback merge is careful about
//
// The user may already list loopback addresses in their own configuration. Those are preserved
// verbatim, in order, and are never removed here - this function only appends what the platform
// asked for and the configuration does not already contain. Comparisons use the same
// normalisation the core uses when it matches a packet destination (IPv4-mapped IPv6 unmapped,
// zone stripped), so "::ffff:10.7.0.1" and "10.7.0.1" are one address and a duplicate entry
// cannot exist.
func applyTUNOverrides(options *option.Options, overrideOptions *OverrideOptions) tunAutoRedirectDecision {
	var decision tunAutoRedirectDecision
	if overrideOptions == nil {
		overrideOptions = new(OverrideOptions)
	}
	decision.OverrideProvided = true
	decision.OverrideAutoRedirect = overrideOptions.AutoRedirect
	for _, inbound := range options.Inbounds {
		tunInboundOptions, isTUN := inbound.Options.(*option.TunInboundOptions)
		if !isTUN {
			continue
		}
		decision.TUNFound = true
		decision.ProfileAutoRedirect = tunInboundOptions.AutoRedirect
		decision.AutoRoute = tunInboundOptions.AutoRoute
		tunInboundOptions.AutoRedirect = overrideOptions.AutoRedirect && tunInboundOptions.AutoRoute
		decision.EffectiveAutoRedirect = tunInboundOptions.AutoRedirect
		tunInboundOptions.IncludePackage = append(tunInboundOptions.IncludePackage, overrideOptions.IncludePackage...)
		tunInboundOptions.ExcludePackage = append(tunInboundOptions.ExcludePackage, overrideOptions.ExcludePackage...)
		tunInboundOptions.LoopbackAddress = mergeLoopbackAddresses(tunInboundOptions.LoopbackAddress, overrideOptions.LoopbackAddress)
		break
	}
	return decision
}

// mergeLoopbackAddresses returns the configuration's own addresses followed by the ones the
// platform added, normalised and de-duplicated, or the configuration unchanged when the platform
// added nothing.
//
// The early return on an empty addition is deliberate: with the feature off, the slice the user's
// configuration produced must come out byte-identical, not merely equivalent.
func mergeLoopbackAddresses(existing badoption.Listable[netip.Addr], addition []netip.Addr) badoption.Listable[netip.Addr] {
	if len(addition) == 0 {
		return existing
	}
	merged := make(badoption.Listable[netip.Addr], 0, len(existing)+len(addition))
	seen := make(map[netip.Addr]struct{}, len(existing)+len(addition))
	appendAddress := func(address netip.Addr) {
		address = address.Unmap().WithZone("")
		if !address.IsValid() {
			return
		}
		if _, loaded := seen[address]; loaded {
			return
		}
		seen[address] = struct{}{}
		merged = append(merged, address)
	}
	for _, address := range existing {
		appendAddress(address)
	}
	for _, address := range addition {
		appendAddress(address)
	}
	return merged
}

// parseEffectiveOptions turns a profile into the document the Box is actually built from: the
// profile as parsed, plus the run-only overrides (the platform's TUN patch and the OOM killer
// service). ConfigRecoveryDirectory aside, it is the ONE place a profile becomes options, so the
// change plan compares exactly the documents a start would build rather than a second reading of
// the same text.
func (s *StartedService) parseEffectiveOptions(ctx context.Context, profileContent string, overrideOptions *OverrideOptions) (option.Options, error) {
	options, _, err := s.parseEffectiveOptionsWithAutoRedirect(ctx, profileContent, overrideOptions)
	return options, err
}

func (s *StartedService) parseEffectiveOptionsWithAutoRedirect(ctx context.Context, profileContent string, overrideOptions *OverrideOptions) (option.Options, tunAutoRedirectDecision, error) {
	selectedLocale := locale.FromContext(ctx)
	ctx, _ = locale.ContextWithLocale(s.ctx, selectedLocale.Locale)
	ctx = deprecated.ContextWithCollector(service.ExtendContext(ctx))
	options, err := parseConfig(ctx, profileContent)
	if err != nil {
		return option.Options{}, tunAutoRedirectDecision{}, err
	}
	var autoRedirectDecision tunAutoRedirectDecision
	if overrideOptions != nil {
		autoRedirectDecision = applyTUNOverrides(&options, overrideOptions)
	} else {
		for _, inbound := range options.Inbounds {
			tunInboundOptions, isTUN := inbound.Options.(*option.TunInboundOptions)
			if !isTUN {
				continue
			}
			autoRedirectDecision.TUNFound = true
			autoRedirectDecision.ProfileAutoRedirect = tunInboundOptions.AutoRedirect
			autoRedirectDecision.AutoRoute = tunInboundOptions.AutoRoute
			autoRedirectDecision.EffectiveAutoRedirect = tunInboundOptions.AutoRedirect
			break
		}
	}
	if s.oomKillerEnabled {
		configured := false
		for index := range options.Services {
			service := options.Services[index]
			if service.Type != C.TypeOOMKiller {
				continue
			}
			oomOptions, isOOMOptions := service.Options.(*option.OOMKillerServiceOptions)
			if !isOOMOptions {
				continue
			}
			// A profile may carry its own oom-killer service, and that service was the third way to
			// reach the destructive reset: it kept its own killer_disabled while the platform's Kill
			// Connections switch said report-only. The switch is the only authorization the user gave,
			// so when the platform runs the memory policy the profile's service obeys it too. Its own
			// budget override is left alone: this clamps the destructive action, not the tuning.
			oomOptions.KillerDisabled = s.oomKillerDisabled
			configured = true
			break
		}
		if !configured {
			oomOptions := &option.OOMKillerServiceOptions{
				KillerDisabled:      s.oomKillerDisabled,
				MemoryLimitOverride: s.oomMemoryLimit,
			}
			options.Services = append(options.Services, option.Service{
				Type:    C.TypeOOMKiller,
				Options: oomOptions,
			})
		}
	}
	return options, autoRedirectDecision, nil
}

func (s *StartedService) newInstance(ctx context.Context, options option.Options, revision string, reloading bool, pinnedReferences map[string]string, retainedReferences map[string]string, overrideOptions *OverrideOptions) (*Instance, error) {
	selectedLocale := locale.FromContext(ctx)
	ctx, _ = locale.ContextWithLocale(s.ctx, selectedLocale.Locale)
	ctx = service.ExtendContext(ctx)
	if prepareToken := s.pendingPlatformAutoRedirectToken; prepareToken != "" {
		ctx = tun.ContextWithPlatformAutoRedirectToken(ctx, prepareToken)
	}
	ctx = deprecated.ContextWithCollector(ctx)
	if s.leakCheck != nil {
		ctx = service.ContextWithPtr(ctx, s.leakCheck)
	}
	ctx, cancel := context.WithCancel(ctx)
	artifactReferences := artifact.NewReferenceSet(pinnedReferences, retainedReferences)
	service.MustRegister[*artifact.ReferenceSet](ctx, artifactReferences)
	urlTestHistoryStorage := urltest.NewHistoryStorage()
	ctx = service.ContextWithPtr(ctx, urlTestHistoryStorage)
	// ONE measurement budget for this Box.
	//
	// A separate coordinator per Box is what keeps a temporary configuration-check Box from
	// competing with the running one for slots.
	ctx = urltest.ContextWithCoordinator(ctx, urltest.NewCoordinator(C.URLTestConcurrencyLimit))
	i := &Instance{
		ctx:                   ctx,
		cancel:                cancel,
		options:               options,
		revision:              revision,
		instanceIdentity:      uuid.Must(uuid.NewV4()).String(),
		urlTestHistoryStorage: urlTestHistoryStorage,
		artifactRefs:          artifactReferences,
	}
	if overrideOptions != nil {
		i.overrideOptions = *overrideOptions
		i.hasOverrides = true
	}
	boxInstance, err := box.New(box.Options{
		Context:           ctx,
		Options:           options,
		PlatformLogWriter: s,
	})
	if err != nil {
		cancel()
		return nil, err
	}
	i.instance = boxInstance
	i.connectionManager = service.FromContext[adapter.ConnectionManager](ctx)
	i.clashMode = service.PtrFromContext[clashmode.Manager](ctx)
	i.trafficManager = service.PtrFromContext[trafficcontrol.Manager](ctx)
	i.pauseManager = service.FromContext[pause.Manager](ctx)
	i.registerPowerReport(ctx, reloading)
	i.cacheFile = service.FromContext[adapter.CacheFile](ctx)
	i.outboundManager = service.FromContext[adapter.OutboundManager](ctx)
	i.endpointManager = service.FromContext[adapter.EndpointManager](ctx)
	i.providerManager = service.FromContext[adapter.ProviderManager](ctx)
	i.logFactory = boxInstance.LogFactory()
	s.updateDefaultLogLevel(i.logFactory.Level())
	return i, nil
}

func attachInstance(ctx context.Context) *Instance {
	return &Instance{
		ctx:                   ctx,
		connectionManager:     service.FromContext[adapter.ConnectionManager](ctx),
		clashMode:             service.PtrFromContext[clashmode.Manager](ctx),
		trafficManager:        service.PtrFromContext[trafficcontrol.Manager](ctx),
		pauseManager:          service.FromContext[pause.Manager](ctx),
		cacheFile:             service.FromContext[adapter.CacheFile](ctx),
		urlTestHistoryStorage: service.PtrFromContext[urltest.HistoryStorage](ctx),
		outboundManager:       service.FromContext[adapter.OutboundManager](ctx),
		endpointManager:       service.FromContext[adapter.EndpointManager](ctx),
		providerManager:       service.FromContext[adapter.ProviderManager](ctx),
		logFactory:            service.FromContext[log.Factory](ctx),
	}
}

func (i *Instance) Start() error {
	return i.instance.Start()
}

func (i *Instance) Close() error {
	i.powerReportAccess.Lock()
	if i.instance != nil {
		i.instance.DisableCopyBufferObservation()
	}
	unregister := i.powerReportUnregister
	closeUnregister := i.powerReportCloseUnregister
	oomService := i.powerReportOOM
	i.powerReportUnregister = nil
	i.powerReportCloseUnregister = nil
	i.powerReportManager = nil
	i.powerReportOOM = nil
	i.powerReportWiredRecorder = nil
	i.powerReportAccess.Unlock()
	if oomService != nil {
		oomService.SetPowerReportHooks(nil, nil)
	}
	if unregister != nil {
		unregister()
	}
	if closeUnregister != nil {
		closeUnregister()
	}
	i.cancel()
	if i.pauseCallback != nil {
		i.pauseManager.UnregisterCallback(i.pauseCallback)
		i.pauseCallback = nil
	}
	i.urlTestHistoryStorage.Close()
	return i.instance.Close()
}

func (i *Instance) registerPowerReport(ctx context.Context, reloading bool) {
	powerManager := service.FromContext[*powerreport.Manager](ctx)
	if powerManager == nil {
		return
	}
	recorder := powerManager.Recorder()
	if recorder != nil {
		recorder.RecordServiceStart(i.instance.CreatedAt(), reloading)
		recorder.RecordMemoryCheckpoint(powerreport.MemoryCheckpoint{
			Name: "after-box-created", Source: "daemon.Instance.newInstance", Generation: i.instanceIdentity,
			Urgent: true,
			Details: map[string]any{
				"reload":     reloading,
				"boxCreated": i.instance.CreatedAt().UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
			},
		})
	}
	// The reclaim executor's completed actions are forwarded to the same recorder, so one report
	// carries the action that ran and the memory curve it ran on. The wiring is per instance and
	// follows recording state: the settings switch can close and reopen the recorder without
	// rebuilding this Box, so the listener below re-attaches (or detaches) the oomkiller sink and
	// diagnostics observer whenever the manager starts or stops recording.
	i.powerReportAccess.Lock()
	i.powerReportManager = powerManager
	if oomService := service.FromContext[*oomkiller.Service](ctx); oomService != nil {
		i.powerReportOOM = oomService
		i.powerReportCloseUnregister = powerManager.AddRecorderClosePreparer(oomService.DisableMemoryDiagnostics)
	}
	i.powerReportUnregister = powerManager.AddRecordingStateListener(i.syncPowerReportWiring)
	i.powerReportAccess.Unlock()
	i.syncPowerReportWiring()
	if i.pauseManager == nil {
		return
	}
	i.pauseCallback = i.pauseManager.RegisterCallback(func(event int) {
		recorder := powerManager.Recorder()
		if recorder != nil {
			recorder.RecordPauseEvent(event)
		}
	})
}

// syncPowerReportWiring attaches the oomkiller consumers to the active recorder, or detaches
// them when recording is off. The state listener calls it after every Start/Close with the
// manager lock released; it re-reads Recorder(), so the last state always wins. With recording
// off the observer must be removed from the Service AND its timer: leaving it installed keeps
// staging the per-poll offer snapshot, ring entries and pending copies for a sink that can
// only discard them (the recorder is gone). The reclaim sink would otherwise keep calling the
// closed recorder. Both are restored by the next Start without a Box rebuild.
func (i *Instance) syncPowerReportWiring() {
	i.powerReportAccess.Lock()
	if i.powerReportManager == nil {
		i.powerReportAccess.Unlock()
		return
	}
	recorder := i.powerReportManager.Recorder()
	// Copy-buffer observation follows the recording state. Sampling may enable it while a
	// recorder exists; stopping or a continuation's failure clears new-flow eligibility here.
	// Buffers already borrowed keep their observer and can still settle after this disable.
	if recorder == nil && i.instance != nil {
		i.instance.DisableCopyBufferObservation()
	}
	if i.powerReportOOM == nil {
		i.powerReportAccess.Unlock()
		return
	}
	// A nil recorder always goes through the detach path (idempotent): the constructor-time
	// "off" state must still clear a sink an earlier wiring may have left. Only a repeated
	// notification for the SAME live recorder can skip the work.
	if recorder != nil && recorder == i.powerReportWiredRecorder {
		i.powerReportAccess.Unlock()
		return
	}
	if recorder == nil {
		i.powerReportOOM.SetReclaimSink(nil)
		i.powerReportOOM.DisableMemoryDiagnostics()
		i.powerReportOOM.SetPowerReportHooks(nil, nil)
		i.powerReportWiredRecorder = nil
		i.powerReportAccess.Unlock()
		return
	}
	i.powerReportOOM.SetReclaimSink(recorder)
	diagnosticSink := &oomMemoryDiagnosticSink{manager: i.powerReportManager, generation: i.instanceIdentity}
	diagnosticSink.observer = i.powerReportOOM.EnableMemoryDiagnostics(diagnosticSink)
	i.installPowerReportPressureHooksLocked()
	i.powerReportWiredRecorder = recorder
	manager := i.powerReportManager
	oomService := i.powerReportOOM
	i.powerReportAccess.Unlock()
	// Close the interval between recorder Start (which read its initial pull band) and
	// hook installation. This must be outside powerReportAccess: the method takes the
	// recorder lock, while a sampling worker holding that lock may call the pull memory
	// pressure callback, which needs StartedService.serviceAccess. Repeating the current
	// band is a no-op and a concurrent stop simply sees no live recorder.
	manager.RecordMemoryPressure(daemonPowerReportMemoryPressure(oomService.MemoryPressure()))
}

// authorizeCopyBufferObservation is the single authority that may open copy-buffer observation.
// expectedRecorder is the recorder token the sample saw when it started. It is re-read under
// powerReportAccess, the same lock that serializes recording-state revocation and Instance.Close:
//   - a live, identical recorder grants (the sample belongs to the current recording);
//   - no recorder (stop/close) revokes;
//   - a different live recorder is a newer generation, so an old sample cannot enable (or disable)
//     it; only that newer recorder's own sample may grant.
//
// The check and Enable/Disable are one critical section, so a stop listener cannot interleave
// between them. Manager.access is never taken here, so a blocked worker can never be waited on
// by this path.
func (i *Instance) authorizeCopyBufferObservation(boxInstance *box.Box, expectedRecorder *powerreport.Recorder) {
	if boxInstance == nil {
		return
	}
	i.powerReportAccess.Lock()
	defer i.powerReportAccess.Unlock()
	if i.powerReportManager == nil {
		boxInstance.DisableCopyBufferObservation()
		return
	}
	current := i.powerReportManager.Recorder()
	if current == nil {
		boxInstance.DisableCopyBufferObservation()
		return
	}
	if expectedRecorder == nil || current != expectedRecorder {
		return
	}
	if hook := i.copyObservationTestHook; hook != nil {
		hook(1)
	}
	boxInstance.EnableCopyBufferObservation()
}

func (i *Instance) Box() *box.Box {
	return i.instance
}

func (i *Instance) Context() context.Context {
	return i.ctx
}

func (i *Instance) PauseManager() pause.Manager {
	return i.pauseManager
}

func (i *Instance) TrafficManager() *trafficcontrol.Manager {
	return i.trafficManager
}

func parseConfig(ctx context.Context, configContent string) (option.Options, error) {
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(configContent))
	if err != nil {
		return option.Options{}, E.Cause(err, "decode config")
	}
	// option.Options.UnmarshalJSONContext keeps the document it was handed in RawMessage, which
	// exists for the CLI's config-merge path (cmd/sing-box/cmd_run.go and cmd_rule_set_merge.go
	// are the only two readers of the field). The daemon never merges, so keeping it means the
	// profile is pinned for the service's whole lifetime - and it is pinned as a VIEW: the decoder
	// hands UnmarshalJSONContext a sub-slice of the buffer stripJSONComments copied the document
	// into, so len(RawMessage) is the parsed value's span while cap(RawMessage) is the whole file.
	// Measured on this tree: a 4 MiB document left a 25-byte view with a 4 MiB cap, and a
	// 5 MiB config left 5,266,072 B of live heap after a successful apply, with 5,128.23 kB of it
	// attributed to the stripJSONComments buffer. Clearing the field costs one assignment and
	// changes no marshalled output: RawMessage is `json:"-"`, so Options.MarshalJSONContext never
	// emitted it in the first place.
	options.RawMessage = nil
	return options, nil
}
