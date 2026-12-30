package libbox

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/leakcheck"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/pipe"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type CommandServer struct {
	*daemon.StartedService
	ctx               context.Context
	managedService    *daemon.ManagedService
	handler           CommandServerHandler
	platformInterface PlatformInterface
	platformWrapper   *platformInterfaceWrapper
	powerManager      *powerreport.Manager
	oomRecorder       *oomkiller.Recorder
	grpcServer        *grpc.Server
	listener          net.Listener
	// socketLock holds the command socket path's ownership lock for the life of the listener. It is
	// what makes "probe, then remove" safe: no other instance of this package can reach the probe while
	// this one holds the lock, so the answer cannot be invalidated by a competitor binding in between.
	socketLock *os.File
	// The device level, remembered across a service reload so a fact delivered while there is no Box
	// is not lost. See rememberDeviceLevel for the window this closes and why only the level, and not
	// the edges, is kept.
	axisAccess        sync.Mutex
	deviceAxisPaused  bool
	deviceAxisTouched bool
	// applyCancels owns the context of an in-flight ApplyServiceChangeReportWithRequest. A client
	// stop can cancel the request id it started even while the daemon is blocked in the Root
	// preparation/recheck; the daemon then sees ctx.Err() before close-old and retains the old
	// instance instead of creating a TUN nobody asked for.
	applyAccess  sync.Mutex
	applyCancels map[string]context.CancelFunc
	// cancelledApplies remembers a cancel that arrived before the apply registered its
	// CancelFunc. The client writes its request id and then enters the bridge; a Stop in that
	// window must not be lost. The tombstone is consumed by the apply and capped so a caller
	// cannot grow it without bound.
	cancelledApplies map[string]struct{}
	// sleepEpisode numbers macOS sleep episodes so the wake and the watchdog reports for one sleep
	// share an identity. It is monotonic for the life of the process and survives a reload; the
	// network manager dedups by it instead of by a wall-clock window, which could swallow a second,
	// independent sleep. See NetworkManager.SystemResumed.
	sleepEpisode atomic.Uint64
	leakCheck    *leakcheck.Check
	// serviceStarted records whether the most recent serialized apply outcome leaves a Box
	// running, so Close can distinguish an ordinary stop from a start failure. It is not derived
	// from the returned error: a retained failure is still running and an interrupted start is not.
	serviceStarted atomic.Bool
	// closeOnce makes Close idempotent and safe to call concurrently, including the outer leak
	// check's non-atomic Finish and the socket-ownership cleanup.
	closeOnce sync.Once
}

type CommandServerHandler interface {
	ServiceStop() error
	ServiceReload() error
	GetSystemProxyStatus() (SystemProxyStatus, error)
	SetSystemProxyEnabled(enabled bool) error
	TriggerNativeCrash() error
	WriteDebugMessage(message string)
	ConnectSSHAgent() (int32, error)
}

// systemResumer is the network manager capability that re-observes the environment and drains the
// pools after a host suspend.
//
// It is a capability rather than a method on adapter.NetworkManager for the same reason the other
// optional contracts in this tree are: a test double or a platform manager with no sleep signal has
// no opinion about it, and asking for it directly degrades to "nothing to do" instead of forcing
// every implementation to grow a method.
type systemResumer interface {
	// SetSleepEpisode tells the manager which platform sleep the next resume closes. The
	// NetworkExtension wake and the watchdog both carry the same number for one sleep.
	SetSleepEpisode(episode uint64)
	// SystemResumed closes the episode. Episode 0 means the caller has no platform number (the
	// watchdog); the manager falls back to its own numbering when the platform announced nothing.
	SystemResumed(episode uint64)
}

func NewCommandServer(handler CommandServerHandler, platformInterface PlatformInterface) (*CommandServer, error) {
	var check leakcheck.Check
	check.Start(NewLeakReporter)
	ctx := baseContext(platformInterface)
	powerManager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, powerManager)
	platformWrapper := &platformInterfaceWrapper{
		iif:          platformInterface,
		powerManager: powerManager,
	}
	// A Go embedder that implements the optional reporter on the value it passes as the
	// platform interface is wired here. A bound client cannot rely on this assertion:
	// sing-ffi callbacks are separate objects, so a Swift or Kotlin conformance added later is
	// invisible through the PlatformInterface value. Such a client attaches the reporter
	// explicitly with SetTunFailureReporter.
	if generationReporter, isReporter := platformInterface.(TunFailureGenerationReporter); isReporter {
		platformWrapper.setTunFailureGenerationReporter(generationReporter)
	} else if reporter, isReporter := platformInterface.(TunFailureReporter); isReporter {
		platformWrapper.setTunFailureReporter(reporter)
	}
	if memoryFuseReporter, isReporter := platformInterface.(IOSMemoryFuseReporter); isReporter {
		platformWrapper.setIOSMemoryFuseReporter(memoryFuseReporter)
	}
	// A Go embedder that implements the preparation on the value it passes can be wired here. A
	// bound client cannot rely on this assertion, so it attaches the preparer explicitly with
	// SetPlatformAutoRedirectPreparer.
	if preparer, isPreparer := platformInterface.(PlatformAutoRedirectPreparer); isPreparer {
		platformWrapper.setAutoRedirectPreparer(preparer)
	}
	// Go embedders that implement the optional packet-FD auto-redirect platform
	// contract on the value they pass are wired here. A bound client attaches it
	// explicitly with SetPlatformAutoRedirectPacketHandler for the same reason as
	// the other optional interfaces above.
	if packetHandler, isPacketHandler := platformInterface.(PlatformAutoRedirectPacketHandler); isPacketHandler {
		platformWrapper.setAutoRedirectPacketHandler(packetHandler)
	}
	// Go embedders that implement the optional stderr-aware shell-session
	// platform contract on the value they pass are wired here. A bound client
	// attaches it explicitly with SetPlatformShellSessionWithStderr, for the
	// same binding reason as the optional platform interfaces above.
	if shellSessionWithStderr, isShellSessionWithStderr := platformInterface.(PlatformShellSessionWithStderr); isShellSessionWithStderr {
		platformWrapper.setShellSessionWithStderrHost(shellSessionWithStderr)
	}
	// Go embedders that implement the optional PacketFlow memory bridge on the platform value
	// are wired here. A bound Swift client cannot be detected through its generated
	// PlatformInterface proxy and must call SetPacketFlowMemoryControlBridge explicitly.
	if memoryBridge, isBridge := platformInterface.(PacketFlowMemoryControlBridge); isBridge {
		platformWrapper.setPacketFlowMemoryControlBridge(memoryBridge)
	}
	// Every Go stack built from this service context reports its first unexpected engine exit
	// here. The wrapper's tunnel generation decides whether the report belongs to the tunnel
	// that is current right now; see tunnelGeneration.
	ctx = tun.WithTunFailureHandler(ctx, platformWrapper.reportTunFailure)
	service.MustRegister[adapter.PlatformInterface](ctx, platformWrapper)
	server := &CommandServer{
		ctx:               ctx,
		handler:           handler,
		platformInterface: platformInterface,
		platformWrapper:   platformWrapper,
		powerManager:      powerManager,
		leakCheck:         &check,
	}
	server.StartedService = daemon.NewStartedService(daemon.ServiceOptions{
		Context:           ctx,
		Handler:           (*platformHandler)(server),
		Debug:             sDebug,
		LogMaxLines:       sLogMaxLines,
		OOMKillerEnabled:  sOOMKillerEnabled,
		OOMKillerDisabled: sOOMKillerDisabled,
		OOMMemoryLimit:    uint64(sOOMMemoryLimit),
		NewLeakReporter:   NewLeakReporter,
		ServerLeakCheck:   &check,
	})
	oomRecorder := oomkiller.NewRecorder(OOMRecorderOptions(server.StartedService))
	service.MustRegister[*oomkiller.Recorder](ctx, oomRecorder)
	oomRecorder.Start()
	server.oomRecorder = oomRecorder
	// The published tunnel generation is tied to the Box that opened the device, not to the
	// process. A configuration apply that keeps the running instance (unchanged / applied_live, or
	// a failure that retained it) must keep the device's identity and its one-report entitlement;
	// a rebuild must retire them. This reader is how the generation knows which Box is serving;
	// see tunnelGeneration.
	server.platformWrapper.tunGeneration.setInstanceIdentity(server.currentInstanceID)
	server.platformWrapper.tunGeneration.setChanged(server.platformWrapper.reconcileIOSMemoryFuseBindingAfterTunnelChange)
	server.platformWrapper.tunGeneration.setChangeGuard(server.platformWrapper.lockIOSMemoryFuseHostForTunnelChange)
	server.managedService = daemon.NewManagedService(daemon.ManagedServiceOptions{
		Handler:     (*platformHandler)(server),
		Debug:       sDebug,
		OOMRecorder: oomRecorder,
	})
	if sPowerReportEnabled {
		err := powerManager.Start(PowerReportOptions(server.StartedService))
		if err != nil {
			log.StdLogger().Error(E.Cause(err, "start power report recorder"))
		}
	}
	server.grpcServer = grpc.NewServer(
		grpc.ChainUnaryInterceptor(unaryAuthInterceptor, daemon.UnaryLocaleInterceptor),
		grpc.ChainStreamInterceptor(streamAuthInterceptor, daemon.StreamLocaleInterceptor),
	)
	daemon.RegisterStartedServiceServer(server.grpcServer, server.StartedService)
	daemon.RegisterManagedServiceServer(server.grpcServer, server.managedService)
	healthServer := health.NewServer()
	healthServer.SetServingStatus(daemon.StartedService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(daemon.ManagedService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(server.grpcServer, healthServer)
	return server, nil
}

type commandHandler interface {
	daemon.PlatformHandler
	daemon.ManagedHandler
}

func newCommandServer(ctx context.Context, handler commandHandler, check *leakcheck.Check, options ...grpc.ServerOption) *CommandServer {
	powerManager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, powerManager)
	server := &CommandServer{
		ctx:             ctx,
		platformWrapper: &platformInterfaceWrapper{powerManager: powerManager},
		powerManager:    powerManager,
		leakCheck:       check,
	}
	server.StartedService = daemon.NewStartedService(daemon.ServiceOptions{
		Context:           ctx,
		Handler:           handler,
		Debug:             sDebug,
		LogMaxLines:       sLogMaxLines,
		OOMKillerEnabled:  sOOMKillerEnabled,
		OOMKillerDisabled: sOOMKillerDisabled,
		OOMMemoryLimit:    uint64(sOOMMemoryLimit),
		NewLeakReporter:   NewLeakReporter,
		ServerLeakCheck:   check,
	})
	oomRecorder := oomkiller.NewRecorder(OOMRecorderOptions(server.StartedService))
	service.MustRegister[*oomkiller.Recorder](ctx, oomRecorder)
	oomRecorder.Start()
	server.oomRecorder = oomRecorder
	// The published tunnel generation is tied to the Box that opened the device, not to the
	// process. A configuration apply that keeps the running instance (unchanged / applied_live, or
	// a failure that retained it) must keep the device's identity and its one-report entitlement;
	// a rebuild must retire them. This reader is how the generation knows which Box is serving;
	// see tunnelGeneration.
	server.platformWrapper.tunGeneration.setInstanceIdentity(server.currentInstanceID)
	server.platformWrapper.tunGeneration.setChanged(server.platformWrapper.reconcileIOSMemoryFuseBindingAfterTunnelChange)
	server.platformWrapper.tunGeneration.setChangeGuard(server.platformWrapper.lockIOSMemoryFuseHostForTunnelChange)
	server.managedService = daemon.NewManagedService(daemon.ManagedServiceOptions{
		Handler:     handler,
		Debug:       sDebug,
		OOMRecorder: oomRecorder,
	})
	if sPowerReportEnabled {
		err := powerManager.Start(PowerReportOptions(server.StartedService))
		if err != nil {
			log.StdLogger().Error(E.Cause(err, "start power report recorder"))
		}
	}
	serverOptions := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(unaryAuthInterceptor, daemon.UnaryLocaleInterceptor),
		grpc.ChainStreamInterceptor(streamAuthInterceptor, daemon.StreamLocaleInterceptor),
	}
	server.grpcServer = grpc.NewServer(append(serverOptions, options...)...)
	daemon.RegisterStartedServiceServer(server.grpcServer, server.StartedService)
	daemon.RegisterManagedServiceServer(server.grpcServer, server.managedService)
	healthServer := health.NewServer()
	healthServer.SetServingStatus(daemon.StartedService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(daemon.ManagedService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(server.grpcServer, healthServer)
	return server
}

// SetTunFailureReporter attaches the platform's voluntary tunnel-failure reporter (T03).
//
// It is the explicit half of the optional contract: a bound client (Swift/Kotlin) implements
// TunFailureReporter and hands the implementation over after NewCommandServer, because gomobile
// cannot surface a conformance the platform added to the object it already passes as the
// PlatformInterface. A Go embedder that implements it on that value is wired automatically by
// NewCommandServer; calling this as well is harmless.
//
// Until a reporter is attached, an unexpected engine exit keeps the historical behaviour: the Go
// stack logs it and libbox writes one warning line, and the tunnel session is left to its owner.
// The Go stack reports at most once per tunnel generation and libbox drops reports from any
// generation that is no longer current (see tunnelGeneration), so a reporter sees at most one
// call per replaced tunnel.
func (s *CommandServer) SetTunFailureReporter(reporter TunFailureReporter) {
	s.platformWrapper.setTunFailureReporter(reporter)
}

// SetPlatformAutoRedirectPreparer attaches the explicit Android Root preparation path.
//
// A bound client implements PlatformAutoRedirectPreparer and hands the implementation over after
// NewCommandServer, because gomobile cannot surface a conformance the client added to the object
// it already passes as the PlatformInterface. Until it is attached, the daemon falls back to the
// historical boolean query; a Root start that requires the explicit path then fails closed instead
// of selecting the process-internal redirect.
func (s *CommandServer) SetPlatformAutoRedirectPreparer(preparer PlatformAutoRedirectPreparer) {
	s.platformWrapper.setAutoRedirectPreparer(preparer)
}

// SetPlatformAutoRedirectPacketHandler attaches the optional typed auto-redirect
// platform contract whose callback includes the IPv6 DNS packet relay FD.
//
// A bound client implements PlatformAutoRedirectPacketHandler and passes it here
// after NewCommandServer (gomobile/sing-ffi does not surface an extra conformance
// added to the object already passed as PlatformInterface). Until it is attached
// the unchanged legacy PlatformInterface.CreateAutoRedirect and four-method
// AutoRedirectHandler are used. Passing nil detaches the extension and restores
// that legacy path. A Go embedder implementing the interface on its platform
// value is auto-detected by NewCommandServer; calling this as well is harmless.
func (s *CommandServer) SetPlatformAutoRedirectPacketHandler(handler PlatformAutoRedirectPacketHandler) {
	s.platformWrapper.setAutoRedirectPacketHandler(handler)
}

// SetPlatformShellSessionWithStderr attaches the optional typed platform
// shell-session contract that exposes a separate stderr descriptor.
//
// A bound client implements PlatformShellSessionWithStderr and passes it here
// after NewCommandServer (gomobile/sing-ffi does not surface an extra
// conformance added to the object already passed as PlatformInterface). Until
// it is attached, the unchanged legacy PlatformInterface.OpenShellSession and
// five-method ShellSession are used. Passing nil detaches the extension and
// restores that legacy path. A Go embedder implementing the interface on its
// platform value is auto-detected by NewCommandServer; calling this as well is
// harmless.
func (s *CommandServer) SetPlatformShellSessionWithStderr(handler PlatformShellSessionWithStderr) {
	s.platformWrapper.setShellSessionWithStderrHost(handler)
}

// SetPacketFlowMemoryControlBridge attaches the optional Apple fallback memory gate bridge.
//
// This is the explicit bound-client half of PacketFlowMemoryControlBridge, following the same
// rule as SetTunFailureReporter: a generated Swift proxy only implements the required
// PlatformInterface, so a Swift conformance to the receiver protocol must be handed over here.
// Last attachment wins; nil detaches. Until attached, ApplyPacketFlowMemoryPolicy returns an
// explicit accepted=false/applied=false receiverUnavailable receipt. No required platform
// protocol or wire format is changed.
func (s *CommandServer) SetPacketFlowMemoryControlBridge(bridge PacketFlowMemoryControlBridge) {
	s.platformWrapper.setPacketFlowMemoryControlBridge(bridge)
}

// ApplyPacketFlowMemoryPolicy forwards one versioned optional memory policy to the attached
// fallback bridge and returns its actual receipt. Missing bridge and invalid policy fields are
// explicit non-applications. The Swift provider owns latest-policy ordering; Go only carries the
// generation/version and reports the receiver's answer without manufacturing success.
func (s *CommandServer) ApplyPacketFlowMemoryPolicy(policy PacketFlowMemoryPolicy) PacketFlowMemoryApplyResult {
	return s.platformWrapper.applyPacketFlowMemoryPolicy(policy)
}

// RetirePacketFlowMemoryGeneration asks the attached fallback bridge to retire only the named
// owner generation and unfreeze its live queue. Missing bridge/invalid generation are explicit
// non-applications. Delayed offers for a generation already retired by the Swift provider are
// rejected there as staleGeneration; a delayed retire from an old owner cannot clear its successor.
func (s *CommandServer) RetirePacketFlowMemoryGeneration(generation uint64) PacketFlowMemoryApplyResult {
	return s.platformWrapper.retirePacketFlowMemoryGeneration(generation)
}

// ReadPacketFlowMemorySnapshot reads the optional Apple fallback bridge's pendingToCore view.
// It is read-only: it never applies or retires a policy and does not authorize an action.
// expectedBridgeGeneration == 0 accepts the receiver's current live bridge; non-zero requires the
// snapshot to name exactly that bridge generation. No attached receiver, no live bridge, a stale
// generation or a malformed reply are all explicit Available=false values with a Reason, never a
// fabricated measured zero.
//
// The read is synchronous with the Swift fallback's serial queue and may wait for it. Call it
// only from the existing sampling worker, outside the recorder's access lock; never call it from
// a pressure/policy hot path or while holding recorder.access.
func (s *CommandServer) ReadPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) PacketFlowMemorySnapshot {
	return s.platformWrapper.readPacketFlowMemorySnapshot(expectedBridgeGeneration)
}

// SetTunFailureGenerationReporter attaches the generation-carrying tunnel-failure reporter (T03-R3).
//
// It is the explicit half of the same optional contract as SetTunFailureReporter, for a bound
// client that can compare the report's generation with CurrentTunnelGeneration. When this reporter
// is attached it is used instead of a TunFailureReporter: the generation is what lets the platform
// drop a callback that was claimed for a tunnel a rebuild has already replaced, instead of letting
// it consume the replacement's one report.
//
// A Go embedder that implements TunFailureGenerationReporter on the platform value is wired by
// NewCommandServer; calling this as well is harmless. Until either reporter is attached, the
// historical behaviour is unchanged (one warning line, no callback).
func (s *CommandServer) SetTunFailureGenerationReporter(reporter TunFailureGenerationReporter) {
	s.platformWrapper.setTunFailureGenerationReporter(reporter)
}

// SetPlatformProcessSearchCapability declares the process-information sources this platform can
// actually serve for connection ownership and neighbor resolution.
//
// [connectionOwnerMode] and [neighborResolverMode] are one of PlatformProcessSearchPlatform,
// PlatformProcessSearchNativeFallback or PlatformProcessSearchUnsupported. Call it once on the
// server returned by NewCommandServer and before the first start/apply. The declaration belongs to
// the server: a configuration reload or rule-set update keeps it, while a replacement server must
// declare again.
//
// A bound client must call this explicitly. The generated Swift/Kotlin proxy only exposes the
// required PlatformInterface members, so a conformance added to the platform object cannot be seen
// through the PlatformInterface value. A client that never calls it keeps the historical behaviour
// (the platform finder is claimed as available), which is also why old bindings keep working
// unchanged. Go embedders can call it on their CommandServer as well.
func (s *CommandServer) SetPlatformProcessSearchCapability(connectionOwnerMode int32, neighborResolverMode int32) {
	s.platformWrapper.setPlatformProcessSearchCapability(connectionOwnerMode, neighborResolverMode)
}

// SetIOSMemoryFuseReporter explicitly attaches the optional iOS physical
// footprint hard-fuse reporter. It must be called before Start for the normal
// platform launch order; last attachment wins and nil detaches it. It is
// independent of the tun-failure reporters and never changes PlatformInterface.
func (s *CommandServer) SetIOSMemoryFuseReporter(reporter IOSMemoryFuseReporter) {
	s.platformWrapper.setIOSMemoryFuseReporter(reporter)
}

// CurrentTunnelGeneration returns the number of the tunnel generation libbox last published.
//
// The platform calls it after an apply that reopened the TUN and keeps the result as the only
// generation it will accept from TunFailureGenerationReporter. A report carrying a smaller number
// belongs to a tunnel that apply replaced and must be dropped; in particular it must not consume
// the replacement's one report. Zero means no TUN has been published in this process yet.
func (s *CommandServer) CurrentTunnelGeneration() int64 {
	return s.platformWrapper.currentTunnelGeneration()
}

func unaryAuthInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if sCommandServerSecret == "" {
		return handler(ctx, req)
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing metadata")
	}
	values := md.Get("x-command-secret")
	if len(values) == 0 {
		return nil, status.Error(codes.Unauthenticated, "missing authentication secret")
	}
	if values[0] != sCommandServerSecret {
		return nil, status.Error(codes.Unauthenticated, "invalid authentication secret")
	}
	return handler(ctx, req)
}

func streamAuthInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if sCommandServerSecret == "" {
		return handler(srv, ss)
	}
	md, ok := metadata.FromIncomingContext(ss.Context())
	if !ok {
		return status.Error(codes.Unauthenticated, "missing metadata")
	}
	values := md.Get("x-command-secret")
	if len(values) == 0 {
		return status.Error(codes.Unauthenticated, "missing authentication secret")
	}
	if values[0] != sCommandServerSecret {
		return status.Error(codes.Unauthenticated, "invalid authentication secret")
	}
	return handler(srv, ss)
}

func (s *CommandServer) Start() error {
	var (
		listener net.Listener
		err      error
	)
	if sCommandServerListenPort == 0 {
		sockPath, sockErr := resolveCommandSocketPath(sBasePath, sTempPath)
		if sockErr != nil {
			return E.Cause(sockErr, "listen command server")
		}
		// Only a name this package could have created is cleared, and only when nothing is listening
		// on it. The base path's command.sock is ours by convention; a fallback name carries our
		// hash. Anything else in these directories belongs to somebody else and is left alone: an
		// unconditional remove here would delete a file the command server has no claim on.
		//
		// The liveness half is what keeps two live instances from taking each other's address. An
		// unlink-then-bind is invisible from the outside: the old listener keeps serving the
		// connections it already accepted while every NEW connection lands on the new one, and the
		// process that lost control of its own socket has no way to notice. Refusing is the honest
		// outcome. The stale case still recovers, because when a previous process died without
		// unlinking (SIGSEGV, Jetsam) nothing answers the probe and the file is removed.
		// Claim the path under its ownership lock. Only the lock holder probes and removes, so a second
		// instance starting on the same path cannot bind it between our probe and our removal - the
		// window that let a live socket be deleted. The lock is held for the life of the listener.
		lock, lockErr := acquireCommandSocket(sockPath)
		if lockErr != nil {
			return E.Cause(lockErr, "listen command server")
		}
		// A second Start on the same server (a reload path that re-runs setup) must not leak the
		// previous lock; the old listener is already closed by then.
		unlockCommandSocketPath(s.socketLock)
		s.socketLock = lock
		listener, err = net.ListenUnix("unix", &net.UnixAddr{
			Name: sockPath,
			Net:  "unix",
		})
		if err != nil {
			unlockCommandSocketPath(s.socketLock)
			s.socketLock = nil
			return E.Cause(err, "listen command server")
		}
		if sUserID != os.Getuid() {
			err = os.Chown(sockPath, sUserID, sGroupID)
			if err != nil {
				listener.Close()
				os.Remove(sockPath)
				unlockCommandSocketPath(s.socketLock)
				s.socketLock = nil
				return E.Cause(err, "chown")
			}
		}
	} else {
		listener, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(sCommandServerListenPort))))
		if err != nil {
			return E.Cause(err, "listen command server")
		}
	}
	s.serve(listener)
	return nil
}

func (s *CommandServer) serve(listener net.Listener) {
	s.listener = listener
	go s.grpcServer.Serve(listener)
}

func (s *CommandServer) Close() {
	s.closeOnce.Do(func() {
		stop := s.leakCheck.WatchClose()
		defer stop()
		s.cancelPendingApplies()
		if s.grpcServer != nil {
			s.grpcServer.Stop()
		}
		common.Close(s.listener)
		// The path is free once the listener is closed, so the ownership lock can go. Releasing it earlier
		// would let another instance bind while this one still accepts on the old inode.
		unlockCommandSocketPath(s.socketLock)
		s.socketLock = nil
		// Close is the process-local shutdown, so it owns the Box as well as the subscribers. The
		// separate CloseService RPC is the ordered path a client uses while the transport is alive;
		// an embedder that tears the transport down first must not leave the Box running merely
		// because it did not issue one last RPC. CloseService is idempotent and reuses the same
		// lifecycle lock, so the ordered path and this one cannot race into a double close.
		_ = s.CloseService()
		s.StartedService.Close()
		s.oomRecorder.Close()
		s.powerManager.Close()
		stop()
		reason := leakcheck.ReasonStop
		if !s.serviceStarted.Load() {
			reason = leakcheck.ReasonStartError
		}
		s.leakCheck.Finish(reason)
	})
}

type OverrideOptions struct {
	AutoRedirect   bool
	IncludePackage []string
	ExcludePackage []string
	// LoopbackAddress carries the addresses the platform wants the effective TUN to answer for
	// locally, e.g. the Apple client's "Local Signing Loopback" address. It is a list rather than
	// a flag so the core stays generic: the platform decides which address, this only transports
	// it. Empty (the default everywhere) leaves the parsed configuration exactly as it was.
	LoopbackAddress []string
}

// parseLoopbackAddresses converts the platform's list into addresses the core can merge.
//
// An entry that does not parse is dropped rather than failing the start: the list is a platform
// hint about one optional feature, and refusing to start the tunnel because a hint was malformed
// would turn a cosmetic problem into "the VPN does not work". The drop is visible to the platform
// in that the address it asked for is simply not in the TUN, which is what it would get anyway if
// it had not asked.
func parseLoopbackAddresses(addressList []string) []netip.Addr {
	if len(addressList) == 0 {
		return nil
	}
	var addresses []netip.Addr
	for _, addressText := range addressList {
		address, err := netip.ParseAddr(addressText)
		if err != nil {
			continue
		}
		addresses = append(addresses, address)
	}
	return addresses
}

// StartOrReloadService applies a configuration to the running service.
//
// The error-only contract is unchanged for every existing embedder. `ApplyServiceChangeReport` is
// the same attempt with the report attached; keeping both means an older client cannot be affected
// by the newer one, and the newer one cannot drift from the older one's behaviour.
func (s *CommandServer) StartOrReloadService(configContent string, options OverrideOptions) error {
	_, err := s.applyServiceChange(s.ctx, "", configContent, options)
	return err
}

// ApplyServiceChangeReport applies a configuration and returns the report THIS call produced, as a
// versioned JSON document.
//
// # Why this is a separate method instead of "call apply, then read the last report"
//
// Reading `GetLastServiceChange` after an apply is not a receipt: the report it returns belongs to
// whichever attempt was last, and an apply that was interrupted or recovered returns no error at
// all, so a caller has nothing else to distinguish "my document is running" from "something else
// is". This method leaves the daemon's own ownership boundary (`StartedService.ApplyServiceChange`
// holds `lifecycleAccess` across the whole attempt) with the report in hand, and it never returns a
// Go error, because the gomobile bridge throws on a non-nil error and would drop the document:
// the outcome, including a failure, travels INSIDE the document.
//
// See `daemon.DescribeServiceChangeOutcome` for the shape and for why `ok` is not "no error".
func (s *CommandServer) ApplyServiceChangeReport(configContent string, options OverrideOptions) string {
	return s.ApplyServiceChangeReportWithRequest("", configContent, options)
}

// ApplyServiceChangeReportWithRequest is ApplyServiceChangeReport with a caller-supplied request
// token.
//
// # Where the token has to live, and why it is here
//
// The daemon protocol has no Reload RPC: a profile is applied through this process-internal path
// (`CommandServer` -> `StartedService`), and the platform sends the patch with the call. A token that
// travelled on the wire would need a request field the protocol does not have, so it travels on this
// call and comes back inside the report as `requestId`, next to the instance identity the report now
// names. That is enough for a client to answer "did MY reload produce the instance I am talking to",
// including for the two outcomes that return no error at all.
func (s *CommandServer) ApplyServiceChangeReportWithRequest(requestID string, configContent string, options OverrideOptions) string {
	ctx := s.ctx
	cancel := func() {}
	if requestID != "" {
		ctx, cancel = context.WithCancel(s.ctx)
		s.applyAccess.Lock()
		if s.applyCancels == nil {
			s.applyCancels = make(map[string]context.CancelFunc)
		}
		if previous := s.applyCancels[requestID]; previous != nil {
			previous()
		}
		s.applyCancels[requestID] = cancel
		s.applyAccess.Unlock()
		s.applyAccess.Lock()
		_, cancelledBeforeRegister := s.cancelledApplies[requestID]
		if cancelledBeforeRegister {
			delete(s.cancelledApplies, requestID)
		}
		s.applyAccess.Unlock()
		if cancelledBeforeRegister {
			// The Stop won the race; the apply must see a cancelled context before it can
			// prepare a Root capability or build a TUN.
			cancel()
		}
		defer func() {
			s.applyAccess.Lock()
			delete(s.applyCancels, requestID)
			s.applyAccess.Unlock()
			cancel()
		}()
	}
	report, applyErr := s.applyServiceChange(ctx, requestID, configContent, options)
	return daemon.EncodeServiceChangeOutcome(daemon.DescribeServiceChangeOutcome(report, applyErr))
}

// CancelServiceChange cancels the in-flight apply that owns requestID. It is safe to call when the
// id is unknown or the apply already returned.
func (s *CommandServer) CancelServiceChange(requestID string) {
	if requestID == "" {
		return
	}
	s.applyAccess.Lock()
	cancel := s.applyCancels[requestID]
	if cancel == nil {
		if s.cancelledApplies == nil {
			s.cancelledApplies = make(map[string]struct{})
		}
		// Bound the tombstone set: a client that cancels ids it never applies must not grow it.
		if len(s.cancelledApplies) >= 64 {
			for id := range s.cancelledApplies {
				delete(s.cancelledApplies, id)
				break
			}
		}
		s.cancelledApplies[requestID] = struct{}{}
	}
	s.applyAccess.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *CommandServer) cancelPendingApplies() {
	s.applyAccess.Lock()
	for id, cancel := range s.applyCancels {
		cancel()
		delete(s.applyCancels, id)
	}
	s.cancelledApplies = nil
	s.applyAccess.Unlock()
}

// applyServiceChange is the one implementation behind the exported entry points.
func (s *CommandServer) applyServiceChange(ctx context.Context, requestID string, configContent string, options OverrideOptions) (*daemon.ServiceChangeReport, error) {
	// The host unbinds before each startService attempt. Mirror that at the
	// public apply boundary so sampling cannot claim and then lose its only
	// report while the host is deliberately unbound.
	s.platformWrapper.suspendIOSMemoryFuseBinding()
	// A configuration apply does NOT retire the published TUN generation up front.
	//
	// The daemon decides, from its plan and before it touches the Box, whether this attempt applies
	// the change to the running Box (`unchanged`/`applied_live`, and a failure that retains it) or
	// needs a replacement. Only that decision may retire a device: on the live path nothing
	// publishes a replacement, so a generation retired before the attempt has no successor and the
	// first failure report of a TUN that is still running is dropped (HK-P1-03-R3-LIVE). A
	// replacement publishes its own device from OpenInterface, which retires the old one by
	// identity; `retireTunnelGenerationAfterApply` below retires it only when the attempt is known
	// to have left nothing running. See tunnelGeneration.
	previousDevice := s.platformWrapper.tunGeneration.publishedDevice()
	saveConfigSnapshot(configContent)
	if s.powerManager.Recorder() != nil {
		copyConfigSnapshot(filepath.Join(sWorkingPath, powerreport.DraftDirectoryName))
	}
	report, err := s.StartedService.ApplyServiceChangeWithRequest(ctx, requestID, configContent, &daemon.OverrideOptions{
		AutoRedirect:    options.AutoRedirect,
		IncludePackage:  options.IncludePackage,
		ExcludePackage:  options.ExcludePackage,
		LoopbackAddress: parseLoopbackAddresses(options.LoopbackAddress),
	})
	s.serviceStarted.Store(report.HasRunningService())
	s.retireTunnelGenerationAfterApply(report, previousDevice)
	if err != nil {
		// A rejected candidate can leave the old Box/tunnel and its OOM timer
		// running. The host deliberately unbound at attempt start, so restore
		// the same still-current active snapshot only when the receipt says
		// that old service was retained and it is actually still running. A
		// concurrent successor Bind wins through the wrapper's current
		// snapshot; a failed rebuild with nothing running stays unbound.
		if report != nil && report.Retained && report.HasRunningService() &&
			s.StartedService != nil && s.StartedService.Instance() != nil {
			s.platformWrapper.reannounceIOSMemoryFuseBinding()
		}
		// The report is returned with the error: a failed attempt still has a state worth
		// reporting (which document runs, whether the previous one was retained, and why).
		return report, E.Cause(err, "start or reload service")
	}
	// The window is closed again: whatever the platform reported while there was no Box is applied to
	// the Box that now exists. See rememberDeviceLevel.
	s.restoreDeviceLevel()
	// A successful unchanged/applied_live apply reuses the published generation
	// and does not run publish, while the host unbound at attempt start. Restore
	// the zero-then-generation sequence for the still-active timer binding only.
	s.platformWrapper.reannounceIOSMemoryFuseBinding()
	return report, nil
}

// retireTunnelGenerationAfterApply applies the daemon's receipt to the published device generation.
//
// # What each outcome means for the device
//
//   - `unchanged` / `applied_live`: the daemon kept the running Box, so the device it published is
//     still the platform's tunnel and its consumed entitlement stays consumed. Nothing is retired.
//   - `started` / `restarted` / `recovered`: a Box was built and started, and its own
//     OpenInterface published the replacement device. Nothing is retired here either - retiring
//     "the old generation" at this point would retire the NEW device, which is the opposite defect.
//   - `failed` / `interrupted`: the running Box may have been closed before the candidate was
//     built. This is a real close, so the device is retired - but only when the attempt left
//     NOTHING running (a failure that retained the running configuration still owns its device),
//     and only while the generation still names the device the attempt started from (a concurrent
//     start that published its own device must not be retired by this attempt's ending).
//
// The daemon's status is the receipt; the lifecycle is the authority. The status is used here
// because it is the only place the "kept the Box" and "built a replacement" outcomes are
// distinguishable without re-reading the plan after the fact - and because a new status added
// later must be classified deliberately rather than defaulting to "retire".
func (s *CommandServer) retireTunnelGenerationAfterApply(report *daemon.ServiceChangeReport, previousDevice tun.Tun) {
	if report == nil {
		return
	}
	switch report.Status {
	case daemon.ServiceChangeStatusUnchanged, daemon.ServiceChangeStatusAppliedLive,
		daemon.ServiceChangeStatusStarted, daemon.ServiceChangeStatusRestarted,
		daemon.ServiceChangeStatusRecovered:
		return
	}
	s.retireTunnelGenerationIfStopped(previousDevice)
}

// retireTunnelGenerationIfStopped retires previousDevice when nothing is running after an
// operation that could have stopped the Box.
//
// It is the conditional stop boundary shared by the apply and the two reload entries: a call that
// keeps the running Box must keep its device, and only a call that left nothing running retires
// the one that was current before it.
func (s *CommandServer) retireTunnelGenerationIfStopped(previousDevice tun.Tun) {
	if s.StartedService.Instance() != nil {
		return
	}
	s.platformWrapper.tunGeneration.invalidateDevice(previousDevice)
}

// currentInstanceID names the Box instance serving right now, or "" when none is.
//
// It is read on the engine goroutine from the failure handler, so it is a plain lifecycle read:
// StartedService.ServiceIdentity takes the service lock for one comparison value and calls into
// nothing.
func (s *CommandServer) currentInstanceID() string {
	if s.StartedService == nil {
		return ""
	}
	return s.StartedService.ServiceIdentity().InstanceID
}

func (s *CommandServer) CloseService() error {
	s.cancelPendingApplies()
	// Invalidate before the Box is asked to close. The Go stack suppresses a report it detects
	// after its own Close; this closes the earlier window in which a failure that raced the stop
	// could still be delivered for a tunnel that is already going away. See tunnelGeneration.
	s.platformWrapper.tunGeneration.invalidate()
	return s.StartedService.CloseService()
}

// ConfigureConfigRecovery forwards the last-good configuration transaction setting to
// the started service. It is an explicit wrapper so native FFI bindings see the method
// on CommandServer rather than only as a promoted method of the embedded service.
func (s *CommandServer) ConfigureConfigRecovery(directory string, recoverToLastGood bool) {
	s.StartedService.ConfigureConfigRecovery(directory, recoverToLastGood)
}

func (s *CommandServer) WriteMessage(level int32, message string) {
	s.StartedService.WriteMessage(log.Level(level), message)
}

func (s *CommandServer) SetError(message string) {
	s.StartedService.SetError(E.New(message))
}

func (s *CommandServer) NeedWIFIState() bool {
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return false
	}
	return instance.Box().Network().NeedWIFIState()
}

func (s *CommandServer) NeedFindProcess() bool {
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return false
	}
	return instance.Box().Router().NeedFindProcess()
}

// deviceAxisPaused mirrors the device LEVEL across a service reload.
//
// # The window this closes
//
// `StartedService.StartOrReloadService` sets `s.instance = nil` and leaves it nil for the whole of
// `newInstance` - the old Box is closed, a new one is built and started. Every entry point here
// resolves `Instance()` and returns early when it is nil, so a fact that arrives in that window is
// **dropped**: not queued, not remembered, not reported to anyone.
//
// That used to be masked. Each Box created its own pause manager, so a reload also reset the level to
// unpaused, and a dropped lock was accidentally consistent with the state the reload left behind.
// Since `daemon.NewStartedService` now registers one manager for the service's life - so that the
// level survives a reload at all - the two errors no longer cancel: a phone that was locked stays
// recorded as locked (correct), and an UNLOCK delivered during the reload window is dropped, so the
// level latches paused while the device is in use. The client cannot repair that either: its
// screen-state observer treats the lock source's unchanged `0` as a repeat and publishes nothing
// (`Library/Network/ScreenStateObserver.swift:243`), so nothing re-asserts the fact.
//
// # What is remembered, and why only the level
//
// Only the LEVEL boolean, not the sequence of facts. The edges are measurements - the governor
// classifies a sleep by its duration - and replaying an edge for a sleep that has already been
// measured would open a second measurement. The level is a plain fact about the device that must
// outlive the Box, and it is exactly what is lost.
//
// `deviceAxisTouched` is separate from `deviceAxisPaused` because "the device is not paused" and
// "nothing has ever said anything about this device" are different: a fresh process must not
// manufacture a wake from a zero value.
//
// Both fields are read and written under `axisAccess`, and they are only consulted on the
// iOS/Android device axis - the platforms whose level a reload would otherwise silently reset.
func (s *CommandServer) rememberDeviceLevel(paused bool) {
	s.axisAccess.Lock()
	s.deviceAxisPaused = paused
	s.deviceAxisTouched = true
	s.axisAccess.Unlock()
}

// restoreDeviceLevel re-applies the remembered level to a Box that has just started.
//
// Called after every `StartOrReloadService`, so the replacement Box is told the fact the platform
// already reported instead of starting optimistic.
//
// # Why the LEVEL and not `Box.DeviceSlept()`
//
// `DeviceSlept` publishes the sleep EDGE as well as the level, and the edge is a MEASUREMENT: the
// governor's `SleepStarted` stamps `pausedSince`, and the reuse policy classifies the sleep by how
// long it lasted (`SuspectAfter` 5s, `RetireAfter` 15s). Replaying the edge for a sleep the previous
// governor had already been measuring would re-stamp the start of that sleep at reload time, so a
// four-hour sleep would be re-measured as zero seconds and classified as "nothing happened" - losing
// exactly the pool retirement a long sleep is supposed to earn. The level is a plain fact that must
// outlive the Box; the edge is a verdict about the past, and the Box it belonged to already published
// it. Only the level moves here, in both directions.
//
// # Why there is a WAKE direction, and why the first version of this was wrong
//
// `pause.Manager.DevicePause` and `DeviceWake` are both level-guarded: the second call in the same
// direction is a silent no-op that emits nothing. That makes this function the only thing that can
// move the level after a reload, and it means the two directions are not symmetric by accident:
//
//   - remembered PAUSED, manager not paused -> enter the level. An unlock delivered during the
//     reload window moved the level, so re-entering it is correct.
//   - remembered NOT paused, manager paused -> **release** the level. This is the case the first
//     version missed. A lock arrives, the reload window opens (`StartedService` sets `s.instance =
//     nil` for the whole of `newInstance`), the user unlocks, the unlock is `rememberDeviceLevel(false)`
//     and then dropped by the nil-instance return below. Without this direction the level stays
//     entered while the phone is in the user's hand: `route/reference.go` mirrors "paused",
//     `protocol/group/urltest.go` refuses to measure, the on-demand tunnels stay suspended - and
//     nothing repairs it, because the client's screen-state observer treats the lock source's
//     unchanged value as a repeat (`Library/Network/ScreenStateObserver.swift`'s repeat rule) and
//     so re-publishes nothing. Measured before this fix: `axisPaused=false` recorded,
//     `managerPaused=true` after the reload.
//
// The governor of the replacement Box is NOT set here: `box.New` seeds it from the manager's level
// when it builds, which is where the level is actually known. This function only moves the level.
//
// # Why the remembered value is only a cache, and is corrected here
//
// The mirror is written where the level moves, but it is not the only writer of the level:
// `PlatformEvents` (the Android path) reaches `instance.PauseManager()` directly, and `WakeNow` records
// before it knows whether there is a Box to apply the fact to. So the mirror can disagree with the
// manager, and acting on it blindly would MEMORY the disagreement forward - a reload could release a
// pause the device is genuinely in, which is the same latch this function exists to close, pointing the
// other way.
//
// The manager is therefore the source of truth and the mirror is a cache: the level is moved only when
// the two disagree, and the mirror is then set from the manager rather than from what was remembered.
// That makes this function self-correcting, which is the property that matters - a stale mirror costs at
// most one reload's worth of wrongness, not a latch.
func (s *CommandServer) restoreDeviceLevel() {
	if !(C.IsAndroid || C.IsIos || C.IsDarwin) || C.IsTvOS {
		return
	}
	s.axisAccess.Lock()
	paused, touched := s.deviceAxisPaused, s.deviceAxisTouched
	s.axisAccess.Unlock()
	if !touched {
		return
	}
	instance := s.StartedService.Instance()
	if instance == nil {
		return
	}
	manager := instance.PauseManager()
	if manager == nil {
		return
	}
	if manager.IsDevicePaused() != paused {
		if paused {
			manager.DevicePause()
		} else {
			manager.DeviceWake()
		}
	}
	// Read back rather than copy: the manager is the authority even when it was another writer that
	// moved it, and this is the one place the two are reconciled.
	s.rememberDeviceLevel(manager.IsDevicePaused())
	// A replacement Box has a fresh network manager. If the device is still in the sleep this reload
	// happened inside, hand it the sleep episode Pause numbered; otherwise a watchdog that fires
	// before the wake would number it independently and a later Wake would look like a second sleep.
	if C.IsDarwin && manager.IsDevicePaused() {
		if episode := s.sleepEpisode.Load(); episode != 0 {
			if box := instance.Box(); box != nil {
				if resumer, isResumer := box.Network().(systemResumer); isResumer {
					resumer.SetSleepEpisode(episode)
				}
			}
		}
	}
}

// Pause enters the device pause on the platform whose sleep signal means the device is going to
// sleep.
//
// It publishes the sleep EDGE and then the LEVEL, and it is the Apple and Android `sleep()` override.
// The edge is what matters on Apple, where nothing but an unlock (iOS) or a system wake (macOS)
// lifts the level: a governor driven by levels alone would measure the first sleep of the process
// and trust every one after it. See Box.DeviceSlept and box_lifecycle.go.
//
// macOS is included because its NetworkExtension `sleep()` is the one sleep signal a Mac reports.
// Before this, Pause returned for anything that was not Android or iOS, so a sleeping Mac never
// entered the device axis and never earned a reuse boundary; the pools the sleep invalidated stayed
// in use. docs/fork/post-wake-reuse.md §6 recorded that as a known gap.
func (s *CommandServer) Pause() {
	recorder := s.powerManager.Recorder()
	if recorder != nil {
		recorder.RecordDeviceSleep()
	}
	if !(C.IsAndroid || C.IsIos || C.IsDarwin) || C.IsTvOS {
		return
	}
	s.rememberDeviceLevel(true)
	// Number the macOS sleep before the instance is resolved. The number is what lets the wake and
	// the watchdog reports for THIS sleep be deduplicated without a wall-clock window; a second sleep
	// increments it even if it happens a second later. The manager is told when one exists; if the
	// service is mid-reload, Wake carries the same number to the replacement Box.
	var sleepEpisode uint64
	if C.IsDarwin {
		sleepEpisode = s.sleepEpisode.Add(1)
	}
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	if C.IsDarwin {
		if resumer, isResumer := instance.Box().Network().(systemResumer); isResumer {
			resumer.SetSleepEpisode(sleepEpisode)
		}
	}
	// CloseIdleConnections() used to be called here, the moment the device paused. It is not any
	// more: closing the pool on every screen-off turns each unlock into a burst of DNS, TLS and QUIC
	// handshakes at exactly the moment the user wants a request answered. The pool is released later,
	// from the power governor's DEEP_IDLE transition, which is reached only once the device has stayed
	// paused with no real traffic - so a brief screen-off costs nothing and an afternoon in a pocket
	// does not hold sockets. See common/power and the Box observer that performs it.
	//
	// The sleep edge and the level are published together, and the level is not published separately
	// here: on Apple the level is entered once and lifted by an unlock (iOS) or a system wake
	// (macOS), so a second Pause() that only touched the level would leave the next sleep unmeasured -
	// which is the reuse defect the edge exists to close.
	instance.Box().DeviceSlept()
}

// Wake ends the device pause on the platform whose wake signal means the device is usable.
//
// # Why this is not the same thing everywhere
//
// On Android the wake command is driven by Doze leaving, which is a statement that the device is out
// of its low-power state and usable again: the pause ends and speculative work is released on the
// stagger.
//
// On macOS the same command is the NetworkExtension's system-wake callback, and unlike iOS it is not
// delivered for every push: the process only runs again because the machine did. The pause is lifted
// (the device axis is entered by Pause on macOS too) and the network is reset, because a Mac that
// slept on the same Wi-Fi produces no interface callback and every socket it held may be dead. See
// route.NetworkManager.SystemResumed and docs/fork/post-wake-reuse.md.
//
// On iOS the same command arrives for every push and background task, while the phone is still
// locked and nobody is looking at it. Lifting the pause there would be wrong - it would release
// health checks, probes and provider refreshes for a device in a pocket, which is the wake storm the
// power policy exists to prevent. But ignoring it entirely is wrong too: a resume is proof that the
// sleep ended, so reusable state that predates it has not been verified since, and the first flow
// after the unlock must not discover that by blackholing. The reuse boundary is owed at the END of
// that episode, which on this platform is the unlock - not this resume.
//
// An earlier version of this comment said the resume published the reuse edge itself. It does not:
// `Box.DeviceResumed` is deliberately empty after the P1-C measurement (a resume inside a locked
// episode must not re-anchor the episode's boundary), and the display/lock facts are what publish it.
// A future reader who "restores" the edge on a resume re-opens the 28-minute-sleep defect recorded in
// box_lifecycle.go.
//
// # Why the remembered level is moved on Android and macOS but NOT on iOS
//
// Whether this call moves the LEVEL is platform-dependent - it does on Android and macOS, it does not
// on iOS - and `rememberDeviceLevel` has to record what the manager now holds, not what this method
// would like it to hold. On Android and macOS the level moves with the edge, so the mirror is written
// before the instance is resolved, which covers the reload window where there is no Box to move; a
// mirror left saying "paused" would be re-applied by the next `restoreDeviceLevel` and re-enter the
// level on a device that is awake. On iOS the level does not move here, so writing `false` would make
// the mirror disagree with the manager and the next reload would then release a pause the device is
// still in - there the two places that do move the level are `RecordLockState` and `WakeNow`, and
// they are the two that write it. `Pause` writes it too, because it moves the level wherever the
// device axis exists.
func (s *CommandServer) Wake() {
	recorder := s.powerManager.Recorder()
	if recorder != nil {
		recorder.RecordDeviceWake()
	}
	// Record the level BEFORE the instance is resolved. This is the reload window: on Android and
	// macOS this call moves the level, so a wake that arrives while there is no Box must still move
	// the mirror the replacement Box is restored from. On iOS the level does not move here and the
	// mirror must not claim it did - see the comment above.
	if C.IsAndroid || C.IsDarwin {
		s.rememberDeviceLevel(false)
	}
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	if C.IsAndroid {
		// A Doze exit is a device wake: the level moves with the edge.
		instance.Box().DeviceWoke()
		return
	}
	if C.IsDarwin {
		// The system woke the machine, so this is the device becoming usable: the level moves with
		// the edge, exactly as Android's Doze exit. The reset is the half the process cannot infer
		// from its own sockets: after a sleep on the same network the interface does not move and no
		// callback arrives, so the stale pools have to be drained here.
		instance.Box().DeviceWoke()
		episode := s.sleepEpisode.Load()
		if resumer, isResumer := instance.Box().Network().(systemResumer); isResumer {
			// Re-state the episode for the replacement Box: Pause may have run with no instance
			// while a reload was in progress. Episode 0 means no sleep was announced; the manager
			// treats that as a watchdog-style resume and numbers it itself.
			if episode != 0 {
				resumer.SetSleepEpisode(episode)
			}
			resumer.SystemResumed(episode)
		}
		return
	}
	instance.Box().DeviceResumed()
}

// WakeNow publishes a device wake that the platform has confirmed by other means.
//
// It is the dedicated host event: an unlock, a user-present transition, or a client that watched for
// one itself. It is the only entry point that lifts the device pause on Apple, and it is deliberately
// narrow - it publishes the reuse verdict and then releases the level, it dials nothing, and the
// release is staggered by the governor.
//
// It resolves the Box because the edge and the level are published through the same bridge; a wake
// with no running Box has no governor to publish to, and reaching the pause manager directly in that
// window would deliver the event to whichever governor is still registered - the resurrection shape
// a reload creates.
func (s *CommandServer) WakeNow() {
	s.rememberDeviceLevel(false)
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().DeviceWoke()
}

// RecordScreenState applies the display fact to the device axis, and records it for the power report.
//
// # Why this is not telemetry only any more
//
// It used to feed the recorder and nothing else, which made the device axis depend on a fact nobody
// published: the Apple client's sleep()/wake() overrides were the only driver, and on a client whose
// resume is a push the level was entered once and never lifted. The display fact is the platform's
// own "nobody is looking at this device" statement, and it is the fact the client's screen-state
// observer reports, so it drives the axis now - see box_lifecycle.go for the mapping and, in
// particular, for why a display turning ON publishes the resume edge but does NOT release the level:
// a push notification lights the lock screen, and treating that as "the device is usable" is the
// wake storm the power policy exists to prevent.
//
// # Apple only, and why
//
// Android already has exactly one writer of this fact - PlatformEvents.SetScreenOn, whose doc warns
// that two drivers of the device axis desync the shared policy - so driving it from here as well
// would be the double-write that warning is about. tvOS is excluded for the same reason Pause is:
// it has no sleep signal and no level to release.
func (s *CommandServer) RecordScreenState(on bool) {
	recorder := s.powerManager.Recorder()
	if recorder != nil {
		recorder.RecordScreenState(on)
	}
	if !C.IsIos || C.IsTvOS {
		return
	}
	// A display going OFF is a level pause; a display going ON is a resume EDGE and does NOT release
	// the level (see box_lifecycle.go), so only the off direction is remembered.
	if !on {
		s.rememberDeviceLevel(true)
	}
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().ScreenStateChanged(on)
}

// RecordLockState applies the lock fact to the device axis, and records it for the power report.
//
// Locking is the same statement as a display going off, from a source that does not depend on whether
// a notification lit the screen, so it pauses and starts a measurement. UNLOCKING is the device
// wake: it is the one platform fact that means a person is using the device, and it is therefore the
// one that lifts the pause. Both are coalesced by the governor, so a client that reports the display
// and the lock for the same transition still produces one measurement and one boundary.
//
// Apple only, for the same reason RecordScreenState is.
func (s *CommandServer) RecordLockState(locked bool) {
	recorder := s.powerManager.Recorder()
	if recorder != nil {
		recorder.RecordLockState(locked)
	}
	if !C.IsIos || C.IsTvOS {
		return
	}
	// Locked pauses the level, unlocked is the one fact that releases it - and it is the only release
	// this client has, so it is the one that must not be lost to a reload window.
	s.rememberDeviceLevel(locked)
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().LockStateChanged(locked)
}

// ReconcileScreenState applies a CURRENT-STATE read of the display to the device axis.
//
// The sibling of RecordScreenState, and the difference is the one P1-C is about. RecordScreenState
// carries a transition the platform witnessed and starts a new reuse measurement; this carries the
// answer to "what is the display doing right now", which the client takes at observer start and on
// every NetworkExtension resume. A re-read may only reconcile the LEVEL: it must never move the
// anchor of a measurement that is already running, because the resume that triggers it has already
// been published as a boundary, and re-anchoring there is what turns a measured five-hour sleep into
// the seconds between the resume and the read. See box_lifecycle.go for the full sequence.
//
// Recorded for the power report on the same terms as RecordScreenState, so a device trace shows the
// re-reads next to the transitions rather than hiding the fact that one happened. Apple only, for the
// same reason RecordScreenState is.
func (s *CommandServer) ReconcileScreenState(on bool) {
	recorder := s.powerManager.Recorder()
	if recorder != nil {
		recorder.RecordScreenState(on)
	}
	if !C.IsIos || C.IsTvOS {
		return
	}
	// A current-state read that pauses the device axis must also move the reload mirror. Otherwise
	// restoreDeviceLevel sees the old "unpaused" mirror against a paused manager and releases a
	// pause the device is actually in. A read that found the display on is refused by the core as
	// an unlock edge and must not change the mirror.
	if !on {
		s.rememberDeviceLevel(true)
	}
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().ReconcileScreenState(on)
}

// ReconcileLockState applies a CURRENT-STATE read of the lock to the device axis.
//
// Locked reconciles the pause and leaves the running measurement's anchor alone; unlocked is refused
// by the core, because a re-read cannot establish that a person unlocked the device. Apple only, for
// the same reason RecordScreenState is.
func (s *CommandServer) ReconcileLockState(locked bool) {
	recorder := s.powerManager.Recorder()
	if recorder != nil {
		recorder.RecordLockState(locked)
	}
	if !C.IsIos || C.IsTvOS {
		return
	}
	// Locked is a level-only pause; keep the reload mirror in step with the level it just moved.
	// Unlocked is refused by the core as a resume edge, so it must not release the mirror either.
	if locked {
		s.rememberDeviceLevel(true)
	}
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().ReconcileLockState(locked)
}

func (s *CommandServer) ResetNetwork() {
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().Network().ResetNetwork(context.Background())
}

func (s *CommandServer) UpdateWIFIState() {
	instance := s.StartedService.Instance()
	if instance == nil || instance.Box() == nil {
		return
	}
	instance.Box().Network().UpdateWIFIState(context.Background())
}

type platformHandler CommandServer

func (h *platformHandler) ServiceStop() error {
	// The platform is being asked to stop the tunnel, so a failure report from the current
	// stack must not reach it as a request to cancel a tunnel that is already ending.
	(*CommandServer)(h).platformWrapper.tunGeneration.invalidate()
	return (*CommandServer)(h).handler.ServiceStop()
}

func (h *platformHandler) ServiceReload(ctx context.Context) error {
	server := (*CommandServer)(h)
	// The platform owns what a reload means: it may restart the Box, apply the change live, or
	// decide nothing needs to happen. The generation follows that lifecycle - a restart publishes
	// its own device, a live apply publishes nothing and must keep the device - so the reload entry
	// retires the device only when the reload left nothing running. Retiring before the platform
	// has decided dropped the first report of a tunnel the reload kept (HK-P1-03-R3-LIVE); see
	// tunnelGeneration.
	previousDevice := server.platformWrapper.tunGeneration.publishedDevice()
	err := server.handler.ServiceReload()
	server.retireTunnelGenerationIfStopped(previousDevice)
	return err
}

// ServiceReloadWithRequest runs the same platform reload the legacy entry runs, and observes the
// service identity around it. The platform owns what a reload means (the extension restarts its
// box); this method only answers which instance and revision the caller ended up with.
func (h *platformHandler) ServiceReloadWithRequest(ctx context.Context, requestID string, expectedInstanceID string) (*daemon.ReloadOutcome, error) {
	server := (*CommandServer)(h)
	previous := server.StartedService.ServiceIdentity()
	stale := expectedInstanceID != "" && expectedInstanceID != previous.InstanceID
	previousDevice := server.platformWrapper.tunGeneration.publishedDevice()
	err := server.handler.ServiceReload()
	server.retireTunnelGenerationIfStopped(previousDevice)
	if err != nil {
		return nil, err
	}
	identity := server.StartedService.ServiceIdentity()
	status := daemon.ReloadStatusStopped
	if identity.InstanceID != "" {
		status = daemon.ReloadStatusRestarted
	}
	return &daemon.ReloadOutcome{
		RequestID:      requestID,
		InstanceID:     identity.InstanceID,
		ActiveRevision: identity.ActiveRevision,
		Stale:          stale,
		Status:         status,
	}, nil
}

func (s *CommandServer) NewHTTPClient() HTTPClient {
	client := NewHTTPClient().(*httpClient)
	client.tunneled = true
	client.transport.DialContext = s.dialContext
	return client
}

func (s *CommandServer) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	instance, err := s.StartedService.WaitStartedInstance(ctx)
	if err != nil {
		return nil, E.Cause(err, "libbox: wait for service")
	}
	input, output := pipe.Pipe()
	clientConn := &routedClientConn{Conn: input}
	go instance.Box().Router().RouteConnectionEx(log.ContextWithNewID(instance.Context()), &routedConn{Conn: output, clientConn: clientConn}, adapter.InboundContext{
		Network:     N.NetworkTCP,
		Destination: M.ParseSocksaddr(addr),
	}, func(error) {})
	return clientConn, nil
}

type routedClientConn struct {
	net.Conn
	access   sync.Mutex
	routeErr error
}

func (c *routedClientConn) closeWithError(err error) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.routeErr == nil {
		c.routeErr = err
	}
}

func (c *routedClientConn) wrapError(err error) error {
	c.access.Lock()
	defer c.access.Unlock()
	if c.routeErr != nil {
		return E.Cause(c.routeErr, "libbox: route connection")
	}
	return err
}

func (c *routedClientConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if err != nil {
		err = c.wrapError(err)
	}
	return n, err
}

func (c *routedClientConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if err != nil {
		err = c.wrapError(err)
	}
	return n, err
}

type routedConn struct {
	net.Conn
	clientConn *routedClientConn
}

func (c *routedConn) HandshakeFailure(err error) error {
	c.clientConn.closeWithError(err)
	return nil
}

func (c *routedConn) ReaderReplaceable() bool {
	return true
}

func (c *routedConn) WriterReplaceable() bool {
	return true
}

func (c *routedConn) Upstream() any {
	return c.Conn
}

func (h *platformHandler) SystemProxyStatus() (*daemon.SystemProxyStatus, error) {
	status, err := (*CommandServer)(h).handler.GetSystemProxyStatus()
	if err != nil {
		return nil, E.Cause(err, "get system proxy status")
	}
	return &daemon.SystemProxyStatus{
		Enabled:   status.Enabled,
		Available: status.Available,
	}, nil
}

func (h *platformHandler) SetSystemProxyEnabled(enabled bool) error {
	return (*CommandServer)(h).handler.SetSystemProxyEnabled(enabled)
}

func (h *platformHandler) TriggerNativeCrash() error {
	return (*CommandServer)(h).handler.TriggerNativeCrash()
}

func (h *platformHandler) WriteDebugMessage(message string) {
	(*CommandServer)(h).handler.WriteDebugMessage(message)
}

func (h *platformHandler) ConnectSSHAgent() (int32, error) {
	return (*CommandServer)(h).handler.ConnectSSHAgent()
}

var (
	_ N.HandshakeFailure   = (*routedConn)(nil)
	_ N.ReaderWithUpstream = (*routedConn)(nil)
	_ N.WriterWithUpstream = (*routedConn)(nil)
)
