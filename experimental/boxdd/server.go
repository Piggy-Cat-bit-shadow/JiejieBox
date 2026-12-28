package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/netx"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/libbox"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/tailscale/atomicfile"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

// configRecoveryDirectoryName is where the daemon keeps the last-good configuration transaction
// inside the per-user working directory. It is beside configuration.json: the snapshot is what the
// last start asked for, this directory is what actually worked.
const configRecoveryDirectoryName = "config-recovery"

type Daemon struct {
	ctx                     context.Context
	logger                  log.ContextLogger
	startedService          *daemon.StartedService
	powerManager            *powerreport.Manager
	oomRecorder             *oomkiller.Recorder
	server                  *grpc.Server
	runtimeWorkingDirectory string
	setRestrictedDirectory  func(directory string)
	lifecycleAccess         sync.Mutex
	closed                  bool
	peerAccess              sync.Mutex
	peerConnections         map[peerConnection]peerIdentity
	platform                daemonPlatform
}

func newDaemon() (*Daemon, error) {
	restoreLocale()
	ctx := include.Context(context.Background())
	d := &Daemon{
		ctx:                     ctx,
		logger:                  log.StdLogger(),
		runtimeWorkingDirectory: workingDirectory,
	}
	platformInterface, err := newPlatformInterface(d)
	if err != nil {
		return nil, err
	}
	d.platform = platformInterface
	if platformInterface != nil {
		service.MustRegister[adapter.PlatformInterface](ctx, platformInterface)
	}
	registerSecurityPolicy(ctx, d)
	d.startedService = daemon.NewStartedService(daemon.ServiceOptions{
		Context:         ctx,
		LogMaxLines:     3000,
		NewLeakReporter: libbox.NewLeakReporter,
	})
	d.oomRecorder = oomkiller.NewRecorder(libbox.OOMRecorderOptions(d.startedService))
	service.MustRegister[*oomkiller.Recorder](ctx, d.oomRecorder)
	d.oomRecorder.Start()
	d.powerManager = powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, d.powerManager)
	managedService := daemon.NewManagedService(daemon.ManagedServiceOptions{
		Handler:     &managedHandler{d},
		Debug:       debugEnabled,
		OOMRecorder: d.oomRecorder,
	})
	authorizer := newAuthorizer(d)
	serverOptions := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(newUnaryAuthorizeInterceptor(authorizer), daemon.UnaryLocaleInterceptor),
		grpc.ChainStreamInterceptor(newStreamAuthorizeInterceptor(authorizer), daemon.StreamLocaleInterceptor),
	}
	platformOptions, err := platformServerOptions(d)
	if err != nil {
		return nil, err
	}
	serverOptions = append(serverOptions, platformOptions...)
	d.server = grpc.NewServer(serverOptions...)
	daemon.RegisterStartedServiceServer(d.server, d.startedService)
	daemon.RegisterManagedServiceServer(d.server, managedService)
	RegisterDesktopServiceServer(d.server, &desktopService{daemon: d})
	healthServer := health.NewServer()
	healthServer.SetServingStatus(daemon.StartedService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(daemon.ManagedService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(DesktopService_ServiceDesc.ServiceName, grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(d.server, healthServer)
	if listenAddress != "" {
		reflection.Register(d.server)
	}
	return d, nil
}

func (d *Daemon) listen() (net.Listener, error) {
	if listenAddress != "" {
		d.logger.Warn("listening on TCP address ", listenAddress, ": development only, no access control")
		return netx.ListenTCP("tcp", listenAddress)
	}
	return listenEndpoint()
}

func (d *Daemon) Start() error {
	listener, err := d.listen()
	if err != nil {
		return err
	}
	d.logger.Info("daemon listening at ", listener.Addr())
	go func() {
		serveError := d.server.Serve(listener)
		if serveError != nil && !errors.Is(serveError, grpc.ErrServerStopped) {
			d.logger.Error("serve: ", serveError)
		}
	}()
	go d.restore()
	return nil
}

func (d *Daemon) restore() {
	d.lifecycleAccess.Lock()
	defer d.lifecycleAccess.Unlock()
	if d.closed {
		return
	}
	ownerState, err := loadOwnerState()
	if err != nil {
		if !os.IsNotExist(err) {
			d.logger.Warn("load owner: ", err)
		}
		return
	}
	ownerUserID := ownerState.UserID
	ownerWorkingDirectory := userWorkingDirectory(ownerUserID)
	err = d.configureWorkingDirectoryLocked(ownerWorkingDirectory)
	if err != nil {
		d.logger.Warn("configure working directory: ", err)
		return
	}
	options, err := loadStartOptions(ownerUserID)
	if err != nil {
		if !os.IsNotExist(err) {
			d.logger.Warn("load start options: ", err)
		}
		return
	}
	err = tagUnownedReports(filepath.Join(ownerWorkingDirectory, crashReportsDirectoryName), ownerUserID)
	if err != nil {
		d.logger.Warn("tag crash reports: ", err)
	}
	err = tagUnownedReports(filepath.Join(ownerWorkingDirectory, oomReportsDirectoryName), ownerUserID)
	if err != nil {
		d.logger.Warn("tag OOM reports: ", err)
	}
	if !options.WasRunning {
		return
	}
	if d.platform != nil {
		d.platform.SetSystemProxyPreference(options.systemProxyEnabled())
		err = d.platform.RestoreOwner(ownerState)
		if err != nil {
			d.logger.Warn("restore owner session: ", err)
		}
	}
	configContent, err := loadServiceConfig(ownerUserID)
	if err != nil {
		d.logger.Error("restore service: ", err)
		return
	}
	d.logger.Info("restoring service")
	err = d.startServiceLocked(d.ctx, ownerUserID, configContent, options)
	if err != nil {
		d.logger.Error("restore service: ", err)
		return
	}
	// A boot that recovered must repair its own input. Otherwise config.json keeps the document
	// that just failed and the next boot replays the same failure forever instead of starting the
	// configuration that is running now.
	d.syncServiceConfig(ownerUserID, configContent)
}

// effectiveServiceConfig is the document a successful start must leave as the next boot input: the
// profile the running Box was ACTUALLY started from. After a recovery that is the stored document,
// not the request whose start failed - the request never ran, and writing it back would replay a
// known failure on every restart.
//
// The caller's request is returned only when no Box is running, which a successful start cannot
// produce; keeping the fallback makes the function total instead of inventing a third state.
func (d *Daemon) effectiveServiceConfig(requested string) string {
	profile := d.startedService.RunningProfile()
	if !profile.Available {
		return requested
	}
	return profile.Content
}

// syncServiceConfig makes the boot input (config.json) the document the running Box was started
// from. It is used by the start paths that do not otherwise rewrite the file (boot restore and the
// managed reload); the DesktopService start path writes the effective document directly.
func (d *Daemon) syncServiceConfig(ownerUserID string, requested string) {
	effective := d.effectiveServiceConfig(requested)
	if effective == requested {
		return
	}
	err := atomicfile.WriteFile(filepath.Join(userWorkingDirectory(ownerUserID), serviceConfigFileName), []byte(effective), 0o600)
	if err != nil {
		d.logger.Warn("persist the effective configuration as the boot input: ", err)
	}
}

func (d *Daemon) configureWorkingDirectoryLocked(directory string) error {
	if d.runtimeWorkingDirectory == directory {
		return nil
	}
	err := os.MkdirAll(directory, 0o700)
	if err != nil {
		return err
	}
	err = os.Chdir(directory)
	if err != nil {
		return err
	}
	d.setRestrictedDirectory(directory)
	err = libbox.Setup(libbox.SetupOptions{
		BasePath:          directory,
		WorkingPath:       directory,
		TempPath:          directory,
		CrashReportSource: "Daemon",
		AppVersion:        C.Version,
	})
	if err != nil {
		return err
	}
	libbox.PromoteOOMDraft()
	libbox.DiscardPowerReportDraft()
	d.runtimeWorkingDirectory = directory
	return nil
}

func (d *Daemon) startServiceLocked(ctx context.Context, ownerUserID string, configContent string, options startOptions) error {
	directory := userWorkingDirectory(ownerUserID)
	err := d.configureWorkingDirectoryLocked(directory)
	if err != nil {
		return err
	}
	// The last-good configuration transaction runs on the daemon's real start path, against the
	// same persistent per-user directory the configuration snapshot lives in. It is enabled HERE
	// rather than in the constructor because the directory is only resolved at start time; other
	// embedders (libbox's clients, attached services) keep the opt-in default and are unaffected.
	d.startedService.ConfigureConfigRecovery(filepath.Join(directory, configRecoveryDirectoryName), true)
	// A directory being configured now also means the store left behind by the previous process is
	// repaired BEFORE this start: a candidate from an interrupted attempt is discarded and a
	// damaged active document is rolled back to last-good. The facts are reported through
	// LastConfigRecovery as storeRepair; the boot input is still config.json.
	d.startedService.RecoverStoredConfiguration()
	// This is the REPORT snapshot, not the boot input: it records what THIS start asked for, which
	// is what a crash or an OOM report needs to explain the attempt. The boot input is config.json
	// and it is written from the document that actually started (see effectiveServiceConfig).
	_ = os.WriteFile(filepath.Join(directory, configSnapshotFileName), []byte(configContent), 0o600)
	libbox.ReloadSetupOptions(libbox.SetupOptions{
		OomKillerEnabled:   options.OOMKillerEnabled,
		OomKillerDisabled:  options.OOMKillerDisabled,
		OomMemoryLimit:     options.OOMMemoryLimit,
		PowerReportEnabled: options.PowerReportEnabled,
	})
	d.startedService.SetOOMKillerOptions(options.OOMKillerEnabled, options.OOMKillerDisabled, uint64(options.OOMMemoryLimit))
	if options.PowerReportEnabled {
		err = d.powerManager.Start(libbox.PowerReportOptions(d.startedService))
		if err != nil {
			d.logger.Warn("start power report recorder: ", err)
		}
	} else {
		d.powerManager.Close()
	}
	if d.platform != nil {
		d.platform.SetSystemProxyPreference(options.systemProxyEnabled())
		err = d.platform.ResetPlatformOptions()
		if err != nil {
			return err
		}
	}
	err = d.startedService.StartOrReloadService(ctx, configContent, nil)
	// A startup store repair is also recorded as a recovery, but it has no failed start to explain:
	// only a failed-start recovery carries the failure. Logging the latter here (and not the
	// repair, which the store entry already warned about) keeps the message truthful.
	if recovery := d.startedService.LastConfigRecovery(); recovery != nil && recovery.Error != "" {
		d.logger.Warn("configuration recovered after a failed start: ", recovery.Error,
			"; running revision ", recovery.ActiveRevision, " instead of ", recovery.FailedRevision)
	}
	if err != nil && d.platform != nil {
		return E.Errors(err, d.platform.ResetPlatformOptions())
	}
	return err
}

func (d *Daemon) stopServiceLocked(ownerUserID string) error {
	options, err := loadStartOptions(ownerUserID)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if d.platform != nil {
		err = d.platform.ResetPlatformOptions()
		if err != nil {
			return err
		}
	}
	var closeErr error
	if d.startedService.Instance() != nil {
		// The teardown's result is REPORTED, not used to abort the stop.
		//
		// This used to be `if err != nil { return err }`, which was unreachable while
		// CloseService could not fail - it returned a literal nil on every path. Now that it
		// can fail, an early return here would skip every line below, including
		// `options.WasRunning = false`. The next daemon start reads that flag and would bring
		// back a tunnel the user had just stopped, while the client was shown an error. The
		// stop's bookkeeping must complete either way; the errors travel back with it.
		closeErr = d.startedService.CloseService()
	}
	d.powerManager.Close()
	libbox.DiscardPowerReportDraft()
	directory := userWorkingDirectory(ownerUserID)
	// The report tagging is part of the same bookkeeping, for the same reason: failing to
	// attribute a crash/OOM/power report must not resurrect the tunnel on the next boot. The
	// three errors are collected and returned together with the teardown's.
	reportErr := E.Errors(
		tagUnownedReports(filepath.Join(directory, crashReportsDirectoryName), ownerUserID),
		tagUnownedReports(filepath.Join(directory, oomReportsDirectoryName), ownerUserID),
		tagUnownedReports(filepath.Join(directory, powerReportsDirectoryName), ownerUserID),
	)
	options.WasRunning = false
	return E.Errors(closeErr, reportErr, saveStartOptions(ownerUserID, options))
}

func (d *Daemon) Close() {
	d.lifecycleAccess.Lock()
	d.closed = true
	d.lifecycleAccess.Unlock()
	d.server.Stop()
	d.lifecycleAccess.Lock()
	if d.platform != nil {
		_ = d.platform.ResetPlatformOptions()
	}
	_ = d.startedService.CloseService()
	d.startedService.Close()
	_ = d.oomRecorder.Close()
	if d.platform != nil {
		_ = d.platform.Close()
	}
	d.lifecycleAccess.Unlock()
}

func (d *Daemon) disconnectPeerConnectionsExcept(userID string) {
	d.peerAccess.Lock()
	var connections []peerConnection
	for connection, identity := range d.peerConnections {
		if identity.UserID != userID {
			connections = append(connections, connection)
		}
	}
	d.peerAccess.Unlock()
	for _, connection := range connections {
		connection.Close()
	}
}

type Authorizer interface {
	Authorize(ctx context.Context, method string) error
	InvokeUnary(ctx context.Context, method string, handler func() (any, error)) (any, error)
}

func newAuthorizer(daemon *Daemon) Authorizer {
	if listenAddress != "" {
		return &allowAllAuthorizer{daemon: daemon}
	}
	return &daemonAuthorizer{daemon: daemon}
}

type allowAllAuthorizer struct {
	daemon *Daemon
}

func (a *allowAllAuthorizer) Authorize(ctx context.Context, method string) error {
	return nil
}

func (a *allowAllAuthorizer) InvokeUnary(ctx context.Context, method string, handler func() (any, error)) (any, error) {
	if ownerProtectedMethod(method) {
		a.daemon.lifecycleAccess.Lock()
		defer a.daemon.lifecycleAccess.Unlock()
	}
	return handler()
}

type daemonAuthorizer struct {
	daemon *Daemon
}

func (a *daemonAuthorizer) Authorize(ctx context.Context, method string) error {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return status.Error(codes.Unauthenticated, err.Error())
	}
	if hasServiceMethodPrefix(method, DesktopService_ServiceDesc.ServiceName) {
		return nil
	}
	if ownerProtectedMethod(method) {
		a.daemon.lifecycleAccess.Lock()
		defer a.daemon.lifecycleAccess.Unlock()
		err = a.daemon.authorizeOwnerLocked(identity.UserID)
		if err != nil {
			return err
		}
		err = a.daemon.preparePlatformOwnerLocked(identity)
		if err != nil {
			return err
		}
		if a.daemon.platform != nil {
			return saveOwner(identity.UserID, identity.SessionID)
		}
		return nil
	}
	return status.Error(codes.PermissionDenied, "the service is not available")
}

func (a *daemonAuthorizer) InvokeUnary(ctx context.Context, method string, handler func() (any, error)) (any, error) {
	if !ownerProtectedMethod(method) {
		err := a.Authorize(ctx, method)
		if err != nil {
			return nil, err
		}
		return handler()
	}
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}
	a.daemon.lifecycleAccess.Lock()
	defer a.daemon.lifecycleAccess.Unlock()
	err = a.daemon.authorizeOwnerLocked(identity.UserID)
	if err != nil {
		return nil, err
	}
	err = a.daemon.preparePlatformOwnerLocked(identity)
	if err != nil {
		return nil, err
	}
	if a.daemon.platform != nil {
		err = saveOwner(identity.UserID, identity.SessionID)
		if err != nil {
			return nil, err
		}
	}
	return handler()
}

// hasServiceMethodPrefix reports whether a method belongs to a service, whatever the peer's
// SPELLING of the leading slash.
//
// # Why the slash may not be part of the comparison
//
// The method string these callers receive is grpc's `info.FullMethod`, which is built from
// the HTTP/2 `:path` in `(*Server).handleStream` AFTER a conditional strip:
//
//	sm := stream.Method()
//	if sm != "" && sm[0] == '/' {
//	    sm = sm[1:]                       // <- the leading slash is removed here
//	}
//	...
//	service := sm[:pos]
//	method := sm[pos+1:]
//
// so `/daemon.StartedService/GetVersion` and `daemon.StartedService/GetVersion` are the SAME
// handler with two different method strings. A prefix test that embeds the leading slash
// therefore answers a question about the spelling rather than about the method.
//
// # What that cost, measured
//
// MEASURED before this change, with the owner recorded as `owner-user`:
//
//	ownerProtectedMethod("/daemon.StartedService/GetVersion")  = true
//	ownerProtectedMethod("daemon.StartedService/GetVersion")   = false
//	InvokeUnary(owner, canonical)  -> nil            (admitted)
//	InvokeUnary(owner, slashless)  -> PermissionDenied "the service is not available"
//
// So the failure is fail-CLOSED: an owner using the other spelling is refused a method that
// grpc routed to the same handler, and the error names a service that is in fact available.
// It is not an escalation - the unprotected branch runs `Authorize`, whose fallback denies
// everything that is neither desktop-prefixed nor owner-protected, so an attacker is refused
// too.
//
// It is still a defect worth fixing, and not a cosmetic one. An access-control decision that
// depends on how the caller spelled a path is one refactor away from an escalation: any
// future change that makes the fallback permissive - a broader desktop prefix, an
// allow-list for health or reflection, a "not protected, so allow" default - turns this into
// the CVE-2026-33186 shape, where dispatch and authorization disagree about which method is
// being called. The fix is to make both sides normalize the same way, which is also what
// makes the deny branch's message true.
//
// `strings.CutPrefix` for exactly ONE slash, mirroring dispatch: grpc strips a single leading
// slash and then splits on the LAST slash, so for `//svc/M` the service it looks up is
// `/svc` - which is registered by nothing. Normalizing further than dispatch does would make
// this predicate claim a method that dispatch will refuse, and the point of the fix is that
// both sides agree.
func hasServiceMethodPrefix(method string, serviceName string) bool {
	stripped, _ := strings.CutPrefix(method, "/")
	return strings.HasPrefix(stripped, serviceName+"/")
}

func ownerProtectedMethod(method string) bool {
	return hasServiceMethodPrefix(method, daemon.StartedService_ServiceDesc.ServiceName) ||
		hasServiceMethodPrefix(method, daemon.ManagedService_ServiceDesc.ServiceName)
}

func (d *Daemon) authorizeOwnerLocked(userID string) error {
	ownerUserID, err := loadOwner()
	if err != nil {
		if os.IsNotExist(err) {
			return status.Error(codes.PermissionDenied, "the service has no owner")
		}
		return err
	}
	if ownerUserID == "" || ownerUserID != userID {
		return status.Error(codes.PermissionDenied, "the service is owned by another user")
	}
	return nil
}

func newUnaryAuthorizeInterceptor(authorizer Authorizer) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		return authorizer.InvokeUnary(ctx, info.FullMethod, func() (any, error) {
			return handler(ctx, request)
		})
	}
}

func newStreamAuthorizeInterceptor(authorizer Authorizer) grpc.StreamServerInterceptor {
	return func(server any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		err := authorizer.Authorize(stream.Context(), info.FullMethod)
		if err != nil {
			return err
		}
		return handler(server, stream)
	}
}
