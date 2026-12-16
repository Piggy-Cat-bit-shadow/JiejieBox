package daemon

import (
	"context"
	"encoding/json"
	logger "github.com/sagernet/sing/common/logger"
	"net/netip"
	"os"
	"runtime"
	runtimeDebug "runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/networkquality"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/stun"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing-box/protocol/tun"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/memory"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/observable"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/gofrs/uuid/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const APIVersion = 5

const (
	urlTestPushMinInterval = 250 * time.Millisecond
	notificationQueueSize  = 16
)

var _ StartedServiceServer = (*StartedService)(nil)

// connectionStreamInstanceCounter hands every StartedService a process-unique stream instance.
//
// A connection stream belongs to a service, and a client application can outlive the Box that
// produced the stream it is holding - a reload closes one Box and builds the next inside the same
// service. Without an instance on the wire, events from the new Box would be applied to the model
// the client built from the old one: connection A's deltas land on connection B's row. The id is
// what lets the client say this stream is a different box instead of guessing from ids it has never
// seen.
var connectionStreamInstanceCounter atomic.Uint64

// connectionStreamSequence tracks the producer's emission order on ONE stream and turns a gap into a
// drop count.
//
// The last event the daemon receives is not necessarily the last event the manager emitted: a
// subscriber whose buffer is full drops events rather than blocking a connection. A gap in Sequence
// is exactly that loss, and Dropped is the cumulative count the client can compare with the rows it
// holds - and the reason to resynchronise from a snapshot rather than apply a delta to a model that
// is missing events.
type connectionStreamSequence struct {
	last    uint64
	dropped uint64
}

// Observe records one received emission and returns the cumulative drop count.
func (s *connectionStreamSequence) Observe(sequence uint64) uint64 {
	if sequence == 0 {
		return s.dropped
	}
	if s.last != 0 && sequence > s.last+1 {
		s.dropped += sequence - s.last - 1
	}
	if sequence > s.last {
		s.last = sequence
	}
	return s.dropped
}

// Dropped is the cumulative number of emissions this stream never received.
func (s *connectionStreamSequence) Dropped() uint64 { return s.dropped }

type StartedService struct {
	// closeOnce makes Close idempotent and safe to call concurrently; see Close.
	closeOnce sync.Once
	// closeInstance is the ONE place a running Box is torn down, or nil for (*Instance).Close.
	//
	// It exists so the propagation this method owns can be exercised: nothing in the `daemon`
	// package can build a Box whose teardown fails (the teardown scope belongs to `box` and its
	// cleanups are unexported), so without a seam the `return closeErr` below could be changed
	// back to `return nil` and every test here would still pass. Production leaves it nil, and
	// the default is the real method.
	//
	// Set it BEFORE the service is used; it is read without a lock. Nothing in production writes
	// it, so the race cannot occur there, and a test that writes it does so before starting
	// anything.
	closeInstance func(*Instance) error
	ctx           context.Context
	// fakeIPIssuanceLedger is the object every Box this service builds records its fakeip issuances
	// into, and consults before dialling a destination it may have invented. It is held here as well as
	// registered in the context so that the owner is explicit rather than implied by a registry key:
	// the ledger's lifetime is this service's lifetime.
	fakeIPIssuanceLedger *adapter.FakeIPIssuanceLedger
	// platform adapter.PlatformInterface
	handler           PlatformHandler
	debug             bool
	oomKillerEnabled  bool
	oomKillerDisabled bool
	oomMemoryLimit    uint64
	// configRecovery is the last-good transaction store, or nil when the daemon was not given a
	// directory to keep one in. configRecoveryAccess guards it and the recovery record.
	configRecovery       *configtxStore
	configRecoveryAccess sync.Mutex
	lastConfigRecovery   *ConfigRecoveryInfo
	recoverToLastGood    bool
	// recoveryDirectory is the directory the caller configured (empty when none was configured) and
	// recoveryOpenError is why it is not open. Both are kept so a report can say "degraded, because
	// the directory could not be opened" instead of "no store".
	recoveryDirectory string
	recoveryOpenError error
	// persistedReferences are the exact artifact versions of the configuration the store would
	// recover right now. They are retained during collection even with no lease, because the next
	// recovery may be the one that needs them.
	persistedReferences map[string]string
	// lastServiceChange is what the last apply attempt planned and did; serviceChangeAccess
	// guards it. It is the change plan's report surface on this side of the bridge.
	lastServiceChange   *ServiceChangeReport
	serviceChangeAccess sync.Mutex
	// workingDirectory string
	// tempDirectory    string
	// userID           int
	// groupID          int
	// systemProxyEnabled      bool
	lifecycleAccess  sync.Mutex
	serviceAccess    sync.RWMutex
	closed           bool
	startInterrupted bool
	// pendingPlatformAutoRedirectToken is the preparation credential for the Box this apply is
	// building. It is written under lifecycleAccess and read by newInstance; empty means no Root
	// preparation was required for this attempt.
	pendingPlatformAutoRedirectToken string
	serviceStatus                    *ServiceStatus
	serviceStatusSubscriber          *observable.Subscriber[*ServiceStatus]
	serviceStatusObserver            *observable.Observer[*ServiceStatus]
	logAccess                        sync.RWMutex
	logLines                         logRing
	logSubscriber                    *observable.Subscriber[*log.Entry]
	logObserver                      *observable.Observer[*log.Entry]
	defaultLogLevel                  log.Level
	defaultLogLevelSubscriber        *observable.Subscriber[struct{}]
	defaultLogLevelObserver          *observable.Observer[struct{}]
	instance                         *Instance
	// runningProfile is the RAW profile text the current instance was started from. instance.options
	// is the parsed, override-merged document and cannot be encoded back into the text the caller
	// holds; the boot input needs that text. After a recovery this is the recovered document, never
	// the request that failed - that request never ran, and persisting it as the next boot input
	// would replay a known failure on every restart. Written and read under serviceAccess.
	runningProfile string
	// instanceID identifies the running instance for the connection-event stream. It is written
	// under serviceAccess together with instance, and a stream captures it at subscribe time so a
	// batch produced by a replaced instance can be told apart from the current one.
	instanceID string
	startedAt  time.Time
	// beforeInstanceStart is a test seam for the interruption window: the instance is published
	// and the service is STARTING, but Start has not returned yet. Nil in production.
	beforeInstanceStart func()
	// beforeSelectionInstanceCheck is a test seam for the reload-during-selection window. Nil in
	// production.
	beforeSelectionInstanceCheck func()
	urlTestSubscriber            *observable.Subscriber[struct{}]
	urlTestObserver              *observable.Observer[struct{}]
	clashModeSubscriber          *observable.Subscriber[struct{}]
	clashModeObserver            *observable.Observer[struct{}]
	notificationSubscriber       *observable.Subscriber[*NotificationEvent]
	notificationObserver         *observable.Observer[*NotificationEvent]
}

// setInstanceLocked records the running instance and the identity a connection-event stream
// reports. Caller holds serviceAccess.
//
// A new identity per instance (not per process) is what lets a client discard a batch produced by
// an instance that a reload already replaced, instead of applying an old snapshot over the new
// state.
func (s *StartedService) setInstanceLocked(instance *Instance) {
	s.instance = instance
	if instance == nil {
		s.instanceID = ""
		s.runningProfile = ""
		return
	}
	s.instanceID = uuid.Must(uuid.NewV4()).String()
}

// connectionStreamBinding returns the running instance and its identity from ONE read.
//
// They are written together under serviceAccess (setInstanceLocked), so a reload can never be
// observed halfway: a stream either belongs to the old instance with the old identity, or to the new
// one. The nil window during STOPPING is the same boundary and is reported as "not running" rather
// than producing a snapshot from a manager that is being torn down.
func (s *StartedService) connectionStreamBinding() (*Instance, string, error) {
	s.serviceAccess.RLock()
	boxService := s.instance
	instanceID := s.instanceID
	s.serviceAccess.RUnlock()
	if boxService == nil || instanceID == "" {
		return nil, "", status.Error(codes.FailedPrecondition, "service is not running")
	}
	return boxService, instanceID, nil
}

// currentInstanceID returns the identity of the running instance, or "" when none is running.
func (s *StartedService) currentInstanceID() string {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	return s.instanceID
}

// ServiceIdentity is the instance identity and the profile revision that instance serves. Both
// are empty when no instance is running.
//
// It is returned as a struct on purpose: gomobile binds this type's methods, and a method with two
// plain string results is not bindable (the bridge requires `(T, error)`), which failed the Android
// binding build before this shape. A struct result is skipped by gobind, so this stays a Go-side
// observation without becoming a new string-result frame on the bridge.
type ServiceIdentity struct {
	InstanceID     string
	ActiveRevision string
}

// ServiceIdentity reports the running instance and the profile revision it serves. They are read
// under one lock so a caller cannot pair the identity of one instance with the revision of its
// successor: a reload publishes both while holding the write side of this lock.
func (s *StartedService) ServiceIdentity() ServiceIdentity {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	if s.instance == nil {
		return ServiceIdentity{InstanceID: s.instanceID}
	}
	return ServiceIdentity{InstanceID: s.instanceID, ActiveRevision: s.instance.revision}
}

// RunningProfile identifies the profile document the running Box was started from.
//
// It is returned as a struct for the same binding reason ServiceIdentity is: a multi-value string
// result is skipped by gobind, a struct result is not.
type RunningProfile struct {
	// Content is the raw profile text, byte for byte what the Box was started from.
	Content string
	// Revision is that document's identity (the same value a plan and a report carry).
	Revision string
	// Available is false when no Box is running; Content and Revision are then meaningless.
	Available bool
}

// RunningProfile returns the profile the running Box was ACTUALLY started from.
//
// This is the document a caller must persist as the next boot input. After a recovery it is the
// recovered profile, not the request whose start failed: the request never ran, and writing it
// back would make every restart replay the same known failure instead of starting what works.
//
// The parsed document (instance.options) is not a substitute for this: platform overrides are
// merged into it and it cannot be encoded back into the text the caller submitted.
func (s *StartedService) RunningProfile() RunningProfile {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	if s.instance == nil || s.serviceStatus.Status != ServiceStatus_STARTED || s.runningProfile == "" {
		return RunningProfile{}
	}
	return RunningProfile{
		Content:   s.runningProfile,
		Revision:  s.instance.revision,
		Available: true,
	}
}

// setRunningProfile records the raw profile text behind the running instance. The caller does not
// hold serviceAccess.
func (s *StartedService) setRunningProfile(profile string) {
	s.serviceAccess.Lock()
	s.runningProfile = profile
	s.serviceAccess.Unlock()
}

type ServiceOptions struct {
	Context context.Context
	// Platform           adapter.PlatformInterface
	Handler           PlatformHandler
	Debug             bool
	LogMaxLines       int
	OOMKillerEnabled  bool
	OOMKillerDisabled bool
	OOMMemoryLimit    uint64
	// ConfigRecoveryDirectory, when set, enables the last-good configuration transaction (C05):
	// a successfully started profile is stored there, and a failed start can recover to it.
	// Empty keeps the daemon stateless, which is what an iOS NetworkExtension needs.
	ConfigRecoveryDirectory string
	// RecoverToLastGood makes a failed start fall back to the stored last-good profile. The
	// recovery is reported through LastConfigRecovery; without this flag a failed start keeps
	// its error and changes nothing.
	RecoverToLastGood bool
	// WorkingDirectory   string
	// TempDirectory      string
	// UserID             int
	// GroupID            int
	// SystemProxyEnabled bool
}

func NewStartedService(options ServiceOptions) *StartedService {
	// The FakeIP issuance ledger is owned HERE, because what it has to outlive is a Box and what it
	// belongs to is the sequence of Boxes: `StartOrReloadService` closes one Box and builds the next
	// from `service.ExtendContext(s.ctx)`, and ExtendContext is a shallow registry clone, so every Box
	// this service builds receives the SAME ledger and the ledger dies with the service.
	//
	// # Why the registry is EXTENDED LAZILY here instead of cloned eagerly
	//
	// It must land in the registry that `options.Context` ALREADY carries, and `s.ctx` must stay that
	// same context. Cloning once here - `service.ExtendContext(options.Context)` - looks equivalent and
	// is not: the clone is a snapshot of the registry at this instant, while `newInstance` extends
	// `s.ctx` at the moment a Box is built. Any service the CALLER registers into its context after
	// this constructor returns would be invisible to every Box afterwards.
	//
	// That is not hypothetical. `experimental/libbox/command_server.go` registers into the same context
	// BEFORE this constructor (`:57` power report manager, `:63` platform interface) and AFTER it
	// (`:87` the OOM killer recorder), and `started_service.go` reads the OOM recorder back out of
	// `s.ctx` on the reload path:
	//
	//	oomRecorder := service.FromContext[*oomkiller.Recorder](s.ctx)
	//	if oomRecorder != nil { oomRecorder.BeginReload(); defer oomRecorder.EndReload() }
	//
	// With an eager clone that lookup returns nil and the OOM killer's reload accounting silently stops
	// running - a behaviour regression in the reload path, introduced by a change made to protect it.
	// `daemon/started_service_registration_test.go` pins the ordering so it cannot come back.
	//
	// `ContextWithDefaultRegistry` returns the SAME context when a registry is already present (it is
	// in all three callers today), and only creates one when there is none - in which case there was
	// nothing to lose. Registering into a shared registry is what the callers themselves already do.
	//
	// # Lifetime
	//
	// `NewStartedService` is constructed once per application session (libbox's command server,
	// `NewAttachedService`, boxdd), so this is one ledger per session and NOT one per reload. Every
	// other Box-construction site - the CLI, `cmd_check`, `cmd_tools`, libbox configuration validation,
	// every test harness - registers nothing, so those processes take the documented boundary: they
	// build one Box for the life of the process and have no cross-Box issuance memory at all.
	startedCtx := service.ContextWithDefaultRegistry(options.Context)
	fakeIPIssuanceLedger := adapter.NewFakeIPIssuanceLedger()
	service.MustRegisterPtr[adapter.FakeIPIssuanceLedger](startedCtx, fakeIPIssuanceLedger)
	// The DEVICE AXIS belongs to the session, not to a Box.
	//
	// `pause.WithDefaultManager` returns an existing manager unchanged and otherwise registers a new
	// one, so before this line every Box created its own: `newInstance` builds from
	// `service.ExtendContext(s.ctx)`, which is a shallow registry CLONE, and nothing registered a
	// manager into `s.ctx`. `box.New`'s own comment assumed the libbox/Apple path supplied one - that
	// path calls `box.Context`, which registers every registry except this one.
	//
	// The consequence was that a profile reload released the device level. `StartOrReloadService`
	// replaces the Box, and with it the manager: a phone that had locked (DevicePause) came back
	// unpaused, `route/reference.go` re-mirrored "not paused", URLTest stopped refusing to run,
	// provider refresh was released and the on-demand tunnels stopped being suspended - silently,
	// with no log line. The Apple client cannot even notice: its screen-state observer deliberately
	// outlives a reload, and its `lastObserved` makes the still-locked snapshot a repeat, so nothing
	// re-publishes the fact (`Library/Network/ScreenStateObserver.swift:243`).
	//
	// Registering it HERE makes the lifetime explicit and puts it where the other cross-Box state
	// already lives - next to the FakeIP issuance ledger, which is registered for the same reason and
	// by the same mechanism. The sleep/wake facts themselves are per-process by nature: they arrive
	// through a command server that outlives every Box.
	//
	// This ordering is safe for the same reason the ledger's is: `ContextWithDefaultRegistry` returned
	// the caller's own registry, so registering into `startedCtx` is visible to `newInstance`'s clone
	// and to every later Box.
	pause.WithDefaultManager(startedCtx)
	s := &StartedService{
		ctx:                  startedCtx,
		fakeIPIssuanceLedger: fakeIPIssuanceLedger,
		// platform:                options.Platform,
		handler:           options.Handler,
		debug:             options.Debug,
		logLines:          logRing{maxLines: options.LogMaxLines},
		oomKillerEnabled:  options.OOMKillerEnabled,
		oomKillerDisabled: options.OOMKillerDisabled,
		oomMemoryLimit:    options.OOMMemoryLimit,
		recoverToLastGood: options.RecoverToLastGood,
		// workingDirectory: options.WorkingDirectory,
		// tempDirectory:    options.TempDirectory,
		// userID:           options.UserID,
		// groupID:          options.GroupID,
		// systemProxyEnabled:      options.SystemProxyEnabled,
		serviceStatus:             &ServiceStatus{Status: ServiceStatus_IDLE},
		serviceStatusSubscriber:   observable.NewSubscriber[*ServiceStatus](4),
		logSubscriber:             observable.NewSubscriber[*log.Entry](128),
		defaultLogLevel:           log.LevelInfo,
		defaultLogLevelSubscriber: observable.NewSubscriber[struct{}](1),
		urlTestSubscriber:         observable.NewSubscriber[struct{}](1),
		clashModeSubscriber:       observable.NewSubscriber[struct{}](1),
		notificationSubscriber:    observable.NewSubscriber[*NotificationEvent](notificationQueueSize),
	}
	s.openConfigRecovery(options.ConfigRecoveryDirectory)
	s.serviceStatusObserver = observable.NewObserver(s.serviceStatusSubscriber, 2)
	s.logObserver = observable.NewObserver(s.logSubscriber, 64)
	s.defaultLogLevelObserver = observable.NewObserver(s.defaultLogLevelSubscriber, 1)
	s.urlTestObserver = observable.NewObserver(s.urlTestSubscriber, 1)
	s.clashModeObserver = observable.NewObserver(s.clashModeSubscriber, 1)
	s.notificationObserver = observable.NewObserver(s.notificationSubscriber, notificationQueueSize)
	return s
}

func (s *StartedService) SetOOMKillerOptions(enabled bool, killerDisabled bool, memoryLimit uint64) {
	s.serviceAccess.Lock()
	defer s.serviceAccess.Unlock()
	s.oomKillerEnabled = enabled
	s.oomKillerDisabled = killerDisabled
	s.oomMemoryLimit = memoryLimit
}

// DestructiveReleaseAuthorized reports whether the user has authorized the reset-shaped memory pass.
//
// # Why both flags are required
//
// The authorization is the OOM killer's "Kill Connections" switch, and that switch only exists under
// the memory-limit feature. With the feature turned off there is no switch the user could have turned
// on, so the answer is false even when the stored kill-connections preference is still true: a
// preference that is not displayed is not a permission. This is the query every path that can reset
// the network asks before it does - the timer derives report-only from the same pair, and the
// platform trim callback asks this method.
//
// The read takes serviceAccess because both flags are written by SetOOMKillerOptions and by the
// constructor. A platform callback is off the main thread by contract, so the brief lock is not on a
// UI path.
// Logger returns the service's own logger, or nil before the factory exists.
//
// It exists for the callers that see a PLATFORM fact arrive and need to record that they saw it - the libbox
// platform sink being the one that matters, because a delivery order is only observable if somebody writes it
// down. Returning nil rather than a no-op keeps the caller's guard honest: "no logger yet" is a state, not a
// logger that silently drops everything.
func (s *StartedService) Logger() logger.Logger {
	if s == nil || s.ctx == nil {
		return nil
	}
	// The factory is registered in the service's context, the same lookup the instance uses when it builds one:
	// there is no second owner of it that could get out of step.
	factory := service.FromContext[log.Factory](s.ctx)
	if factory == nil {
		return nil
	}
	return factory.Logger()
}

func (s *StartedService) DestructiveReleaseAuthorized() bool {
	s.serviceAccess.Lock()
	defer s.serviceAccess.Unlock()
	return s.oomKillerEnabled && !s.oomKillerDisabled
}

func (s *StartedService) GetVersion(ctx context.Context, empty *emptypb.Empty) (*Version, error) {
	return &Version{
		Version:    C.Version,
		ApiVersion: APIVersion,
	}, nil
}

func (s *StartedService) resetLogs() {
	s.logAccess.Lock()
	s.logLines.reset()
	s.logAccess.Unlock()
	s.logSubscriber.Emit(nil)
}

func (s *StartedService) updateStatus(newStatus ServiceStatus_Type) {
	statusObject := &ServiceStatus{Status: newStatus}
	s.serviceStatusSubscriber.Emit(statusObject)
	s.serviceStatus = statusObject
}

func (s *StartedService) updateStatusError(err error) {
	statusObject := &ServiceStatus{Status: ServiceStatus_FATAL, ErrorMessage: err.Error()}
	s.serviceStatusSubscriber.Emit(statusObject)
	s.serviceStatus = statusObject
}

func (s *StartedService) updateDefaultLogLevel(level log.Level) {
	s.logAccess.Lock()
	s.defaultLogLevel = level
	s.logAccess.Unlock()
	s.defaultLogLevelSubscriber.Emit(struct{}{})
}

func (s *StartedService) interruptStart() {
	s.serviceAccess.Lock()
	if s.serviceStatus.Status == ServiceStatus_STARTING && s.instance != nil {
		s.startInterrupted = true
		s.instance.cancel()
	}
	s.serviceAccess.Unlock()
}

func (s *StartedService) waitForTransition(ctx context.Context) (*Instance, *ServiceStatus, error) {
	var (
		subscription observable.Subscription[*ServiceStatus]
		done         <-chan struct{}
	)
	for {
		s.serviceAccess.RLock()
		currentStatus := s.serviceStatus
		instance := s.instance
		s.serviceAccess.RUnlock()
		switch currentStatus.Status {
		case ServiceStatus_STARTING, ServiceStatus_STOPPING:
		default:
			return instance, currentStatus, nil
		}
		if subscription == nil {
			var err error
			subscription, done, err = s.serviceStatusObserver.Subscribe()
			if err != nil {
				return nil, nil, err
			}
			defer s.serviceStatusObserver.UnSubscribe(subscription)
			continue
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-s.ctx.Done():
			return nil, nil, s.ctx.Err()
		case <-subscription:
		case <-done:
			return nil, nil, os.ErrClosed
		}
	}
}

func (s *StartedService) waitForStarted(ctx context.Context) error {
	_, currentStatus, err := s.waitForTransition(ctx)
	if err != nil {
		return err
	}
	switch currentStatus.Status {
	case ServiceStatus_STARTED:
		return nil
	case ServiceStatus_FATAL:
		return status.Error(codes.FailedPrecondition, currentStatus.ErrorMessage)
	default:
		return os.ErrInvalid
	}
}

// WaitStartedInstance waits until the service has a started instance and returns it.
// It is the public form used by in-process consumers that need a Box handle (for example
// libbox's tunnelled HTTP client). A FATAL service returns its error; a service that is
// idle or stopping is invalid to wait on.
func (s *StartedService) WaitStartedInstance(ctx context.Context) (*Instance, error) {
	subscription, done, err := s.serviceStatusObserver.Subscribe()
	if err != nil {
		return nil, err
	}
	defer s.serviceStatusObserver.UnSubscribe(subscription)
	for {
		s.serviceAccess.RLock()
		currentStatus := s.serviceStatus
		instance := s.instance
		s.serviceAccess.RUnlock()
		switch currentStatus.Status {
		case ServiceStatus_STARTED:
			return instance, nil
		case ServiceStatus_STARTING, ServiceStatus_STOPPING:
		case ServiceStatus_FATAL:
			return nil, E.New(currentStatus.ErrorMessage)
		default:
			return nil, os.ErrInvalid
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		case <-subscription:
		case <-done:
			return nil, os.ErrClosed
		}
	}
}

func (s *StartedService) followInstance(ctx context.Context, run func(ctx context.Context, instance *Instance) error) error {
	statusSubscription, statusDone, err := s.serviceStatusObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.serviceStatusObserver.UnSubscribe(statusSubscription)
	for {
		s.serviceAccess.RLock()
		instance := s.instance
		if s.serviceStatus.Status != ServiceStatus_STARTED {
			instance = nil
		}
		s.serviceAccess.RUnlock()
		runCtx, cancel := context.WithCancel(ctx)
		runResult := make(chan error, 1)
		go func() {
			runResult <- run(runCtx, instance)
		}()
		select {
		case <-statusSubscription:
			cancel()
			<-runResult
		case err = <-runResult:
			cancel()
			return err
		case <-ctx.Done():
			cancel()
			<-runResult
			return ctx.Err()
		case <-s.ctx.Done():
			cancel()
			<-runResult
			return s.ctx.Err()
		case <-statusDone:
			cancel()
			<-runResult
			return nil
		}
	}
}

// StartOrReloadService applies a profile to the running service.
//
// The error-only contract is what every existing caller has; the report this call produced is
// what `ApplyServiceChange` returns, and this function is that same path with the report dropped.
// Keeping one implementation means the two entry points cannot disagree about what an apply did.
func (s *StartedService) StartOrReloadService(ctx context.Context, profileContent string, options *OverrideOptions) error {
	_, err := s.ApplyServiceChange(ctx, profileContent, options)
	return err
}

// ApplyServiceChange applies a profile and returns the report THIS call produced.
//
// # Why the report is a return value and not a later read
//
// `LastServiceChange` is the last report this daemon wrote, whoever wrote it. A caller that applied
// something and then read it back has read a fact about the LAST attempt, not about its own: a
// concurrent apply (another profile, another window) can land in between, and an interrupted or
// recovered attempt returns no error at all, so the caller has nothing else to go on. The report
// belongs to the ownership boundary this function already holds - `lifecycleAccess` - and leaving
// that boundary with the report in hand is what makes "what did my apply do" answerable.
//
// It is returned even when the call fails, because a failed attempt still has a state worth
// reporting: which document is running now, whether the previous one was retained, and why.
//
// A caller that must correlate the answer with ITS OWN request supplies a token through
// ApplyServiceChangeWithRequest; this entry keeps the older, token-less contract.
func (s *StartedService) ApplyServiceChange(ctx context.Context, profileContent string, options *OverrideOptions) (*ServiceChangeReport, error) {
	return s.applyServiceChange(ctx, "", profileContent, options)
}

// ApplyServiceChangeWithRequest is ApplyServiceChange with a caller-supplied request token.
//
// The token is echoed in the report on EVERY outcome - applied, unchanged, recovered, interrupted,
// failed, cancelled - because the answer a caller needs is "what did MY request produce", and two of
// those outcomes return no error at all. The report also names the instance identity running after
// the attempt, so the answer joins the connection-event stream's `instanceId` without a revision
// comparison.
//
// An empty requestID means "no token" and is indistinguishable from the older entry; a caller that
// wants a match must send a non-empty one.
func (s *StartedService) ApplyServiceChangeWithRequest(ctx context.Context, requestID string, profileContent string, options *OverrideOptions) (*ServiceChangeReport, error) {
	return s.applyServiceChange(ctx, requestID, profileContent, options)
}

// applyServiceChange is the one implementation behind the entry points.
//
// The request token and the instance identity are stamped in a DEFERRED step rather than in every
// ServiceChangeReport literal below. There are more than a dozen return points (cancelled, unparsable,
// live-only, interrupted, recovered, failed, applied) and a new one added later would silently ship a
// report without its identity - the exact class of defect this token exists to remove. Stamping at
// the boundary makes that impossible by construction.
func (s *StartedService) applyServiceChange(ctx context.Context, requestID string, profileContent string, options *OverrideOptions) (report *ServiceChangeReport, returnErr error) {
	defer func() {
		if report == nil {
			return
		}
		report.RequestID = requestID
		// The identity is read AFTER the attempt, which is what the caller needs: this is the
		// instance that is serving now, so a stream batch carrying the same id belongs to it.
		report.InstanceID = s.currentInstanceID()
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	s.interruptStart()
	s.lifecycleAccess.Lock()
	defer s.lifecycleAccess.Unlock()
	// A caller that is already gone decides nothing - and in particular nothing is CLOSED for it.
	// The restart path below tears down a healthy Box before it builds a replacement, so answering a
	// cancelled request by "applying" it would destroy a working service on behalf of nobody, with a
	// context that cannot build a replacement either. The live path has the same guard below, for the
	// cancellation that arrives while the provider refresh is running.
	if ctxErr := ctx.Err(); ctxErr != nil {
		_, runningRevision, running := s.runningDocumentSnapshot()
		report := &ServiceChangeReport{
			Plan:           ServiceChangePlan{TargetRevision: configRevisionOf(profileContent)},
			Status:         ServiceChangeStatusFailed,
			Retained:       running,
			ActiveRevision: runningRevision,
			Reason:         "the request was cancelled before anything was applied; the running configuration was left in place: " + ctxErr.Error(),
		}
		s.recordServiceChange(report)
		return report, ctxErr
	}
	// C04: the candidate is parsed and planned BEFORE the running Box is touched.
	//
	// A profile that does not even parse used to cost the running configuration: the old Box was
	// closed first, the parse failed after it, and the daemon was left with nothing (or with a
	// recovered last-good that the caller never asked for). A candidate that cannot be parsed was
	// never going to replace the running one, so it is refused here and the old Box keeps running.
	targetOptions, autoRedirectDecision, err := s.parseEffectiveOptionsWithAutoRedirect(ctx, profileContent, options)
	if err != nil {
		_, runningRevision, running := s.runningDocumentSnapshot()
		report := &ServiceChangeReport{
			Plan:           ServiceChangePlan{TargetRevision: configRevisionOf(profileContent)},
			Status:         ServiceChangeStatusFailed,
			Retained:       running,
			ActiveRevision: runningRevision,
			Reason:         err.Error(),
		}
		s.recordServiceChange(report)
		return report, err
	}
	if message := autoRedirectDecision.message(); message != "" {
		s.WriteMessage(log.LevelInfo, message)
	}
	targetRevision := configRevisionOf(profileContent)
	plan := s.planServiceChange(&targetOptions, targetRevision, options)
	var liveFallbackReason string
	if plan.Started && plan.Unchanged && plan.Provider.LiveRefresh {
		// The document is the running one and every input outside it is a remote provider. A
		// caller reloading it wants the provider documents re-read; doing that in place keeps the
		// Box, its connections and every published provider that did not change.
		providerReport, providerErr := s.ApplyProviderDomainContext(ctx, plan.Provider, plan.CurrentRevision, providerLiveRefreshTimeout)
		switch {
		case providerErr != nil:
			liveFallbackReason = "provider refresh failed: " + providerErr.Error()
		case (providerReport.Status == DomainStatusCommitted ||
			providerReport.Status == DomainStatusUnchanged ||
			providerReport.Status == DomainStatusPartial) && providerRefreshDelivered(providerReport):
			report := &ServiceChangeReport{
				Plan:           plan,
				Status:         ServiceChangeStatusAppliedLive,
				ActiveRevision: plan.CurrentRevision,
				Provider:       providerReport,
			}
			if providerReport.Status == DomainStatusPartial {
				report.Reason = providerReport.Reason
			}
			// The document is what runs and what persistRunningConfig is about to store; record the
			// caller's text as the running profile so the boot input is derived from the same bytes.
			s.setRunningProfile(profileContent)
			report.Persistence, report.PersistenceWarning = s.persistRunningConfig(profileContent)
			s.recordServiceChange(report)
			return report, nil
		default:
			liveFallbackReason = "provider refresh: " + providerReport.Reason
		}
		// Nothing was delivered (or the refresh was refused). Report success for none of it:
		// fall through to the restart path, which is the honest answer - UNLESS the reason is that
		// the caller left. The document is unchanged, so the running Box is exactly what the caller
		// asked for; closing it to "apply" a request whose answer has nowhere to go is damage done
		// on behalf of nobody.
		if ctxErr := ctx.Err(); ctxErr != nil {
			report := &ServiceChangeReport{
				Plan:           plan,
				Status:         ServiceChangeStatusFailed,
				Retained:       true,
				ActiveRevision: plan.CurrentRevision,
				Reason:         "the caller was cancelled during the provider refresh; the running configuration was left in place: " + ctxErr.Error(),
			}
			s.recordServiceChange(report)
			return report, ctxErr
		}
		plan.RestartRequired = true
	}
	if plan.Started && plan.LiveOnly {
		// Every difference between the running document and this one is owned by an object the
		// running Box can change in place, so the Box and its connections stay.
		report, applied := s.tryLiveOnlyChange(plan, targetOptions, profileContent)
		if applied {
			report.ActiveRevision = targetRevision
			if report.Status == ServiceChangeStatusAppliedLive {
				report.Persistence, report.PersistenceWarning = s.persistRunningConfig(profileContent)
			}
			s.recordServiceChange(&report)
			return &report, nil
		}
		// The live path could not be taken after all. Fall through to the restart path rather than
		// report success for a change the running Box did not absorb.
		liveFallbackReason = report.Reason
		plan.LiveOnly = false
		plan.RestartRequired = true
	}
	// The Root capability is prepared BEFORE the running instance is touched. On Android the TUN
	// constructor consumes this answer to choose the RootService path; a failure here must leave
	// the healthy instance in place instead of closing it and then failing to build a replacement.
	prepareToken, releaseAutoRedirect, prepareErr := s.preparePlatformAutoRedirect(ctx, targetOptions)
	if prepareErr != nil {
		_, runningRevision, running := s.runningDocumentSnapshot()
		report := &ServiceChangeReport{
			Plan:           plan,
			Status:         ServiceChangeStatusFailed,
			Retained:       running,
			ActiveRevision: runningRevision,
			Reason:         prepareErr.Error(),
		}
		s.recordServiceChange(report)
		return report, prepareErr
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		releaseAutoRedirect()
		_, runningRevision, running := s.runningDocumentSnapshot()
		report := &ServiceChangeReport{
			Plan:           plan,
			Status:         ServiceChangeStatusFailed,
			Retained:       running,
			ActiveRevision: runningRevision,
			Reason:         "the request was cancelled after the Root capability was prepared; the running configuration was left in place: " + ctxErr.Error(),
		}
		s.recordServiceChange(report)
		return report, ctxErr
	}
	s.pendingPlatformAutoRedirectToken = prepareToken
	defer func() {
		s.pendingPlatformAutoRedirectToken = ""
		releaseAutoRedirect()
	}()
	s.serviceAccess.Lock()
	if s.closed {
		s.serviceAccess.Unlock()
		return nil, os.ErrClosed
	}
	oldInstance := s.instance
	s.startedAt = time.Time{}
	if oldInstance != nil {
		s.setInstanceLocked(nil)
		s.updateStatus(ServiceStatus_STOPPING)
		s.serviceAccess.Unlock()
		oomRecorder := service.FromContext[*oomkiller.Recorder](s.ctx)
		if oomRecorder != nil {
			oomRecorder.BeginReload()
			defer oomRecorder.EndReload()
		}
		// The platform auto-redirect capability cache is keyed by the platform wrapper, and the
		// replacement Box built below receives the SAME wrapper. A probe for that wrapper can
		// publish while the old Box is already closed and the new one does not exist yet; without a
		// protection that publication would reclaim the entry the rebuild is about to read, and the
		// new TUN would silently drop to the process-internal auto-redirect. Pin the wrapper for the
		// whole window - the deferred release runs on success, build failure, interrupted start,
		// recovery and shutdown alike - while the probe may still update the cached answer.
		platformInterface := service.FromContext[adapter.PlatformInterface](s.ctx)
		tun.PinPlatformAutoRedirect(platformInterface)
		defer tun.UnpinPlatformAutoRedirect(platformInterface)
		_ = oldInstance.Close()
		runtimeDebug.FreeOSMemory()
		s.serviceAccess.Lock()
	}
	s.startInterrupted = false
	s.updateStatus(ServiceStatus_STARTING)
	if oldInstance == nil {
		s.resetLogs()
	}
	s.serviceAccess.Unlock()
	instance, err := s.buildAndStart(ctx, targetOptions, targetRevision, oldInstance != nil, nil, s.persistedReferenceSnapshot(), options)
	if err == nil && instance == nil {
		// The start was interrupted; buildAndStart has already cleaned up, and the original
		// path returned nil without touching the status, which this preserves. Nothing is left
		// running, so no revision may be named as active.
		report := &ServiceChangeReport{
			Plan: plan, Status: ServiceChangeStatusInterrupted,
			RestartRequired: plan.RestartRequired,
		}
		s.recordServiceChange(report)
		return report, nil
	}
	if err != nil {
		// C05: with a store configured, a failed start recovers to the last-good profile and
		// reports it; without one, nothing about the failure changes.
		if recoveredRevision, recovered := s.tryRecoverToLastGood(ctx, oldInstance != nil, profileContent, options, err); recovered {
			// `Retained` is about the document that was RUNNING before the attempt, not about
			// the one the store kept. When B ran but was never saved, the recovery starts the
			// saved A: A is running now, B is not, and the previous configuration was not
			// retained. Saying `retained` for every recovery hid exactly that difference.
			retained := plan.Started && plan.CurrentRevision == recoveredRevision
			report := &ServiceChangeReport{
				Plan: plan, Status: ServiceChangeStatusRecovered, Retained: retained,
				RestartRequired: plan.RestartRequired,
				ActiveRevision:  recoveredRevision, Reason: err.Error(),
				// The document that now runs is the one the store returned: it IS the persisted
				// configuration, and a later failed start can return to it. Leaving this empty
				// described the recovery as "no store was ever involved", which is both false and
				// the one state where the store is the reason anything is running at all.
				Persistence: persistenceSaved,
			}
			s.recordServiceChange(report)
			return report, nil
		}
		s.discardPendingCandidate()
		s.serviceAccess.Lock()
		s.updateStatusError(err)
		s.serviceAccess.Unlock()
		// The running Box was closed before the candidate was built and no recovery brought one
		// back: nothing runs, so naming the previous revision as active would describe a service
		// that does not exist.
		report := &ServiceChangeReport{
			Plan: plan, Status: ServiceChangeStatusFailed,
			RestartRequired: plan.RestartRequired, Reason: err.Error(),
		}
		s.recordServiceChange(report)
		return report, err
	}
	s.serviceAccess.Lock()
	s.startedAt = time.Now()
	s.runningProfile = profileContent
	s.updateStatus(ServiceStatus_STARTED)
	s.serviceAccess.Unlock()
	runtimeDebug.FreeOSMemory()
	// What the caller asked for is now running; the plan says whether a rebuild was required to
	// get there or whether the document change was one the running Box could have absorbed.
	report = &ServiceChangeReport{Plan: plan, Status: ServiceChangeStatusRestarted, RestartRequired: plan.RestartRequired, ActiveRevision: targetRevision}
	if !plan.Started {
		report.Status = ServiceChangeStatusStarted
	}
	if liveFallbackReason != "" {
		report.Reason = "the live path was not available (" + liveFallbackReason + "); rebuilt instead"
	}
	// The profile is running: it becomes the document a later failed start can return to - when the
	// disk accepted it. A committed-but-unsaved configuration is reported as such.
	report.Persistence, report.PersistenceWarning = s.persistRunningConfig(profileContent)
	s.recordServiceChange(report)
	return report, nil
}

// platformAutoRedirectRequired reports whether this effective configuration will build a TUN
// inbound that asks the platform for Root Auto Redirect. The overrides have already been merged
// into the options, so this is the same decision the TUN constructor will make; it is not the
// client's setting and not the inbound count.
func platformAutoRedirectRequired(options option.Options) bool {
	return platformAutoRedirectCount(options) > 0
}

// platformAutoRedirectCount counts TUN inbounds that request Root Auto Redirect. Android drives one
// packet tunnel, so more than one is a configuration error rather than a reason to prepare twice.
func platformAutoRedirectCount(options option.Options) int {
	count := 0
	for _, inbound := range options.Inbounds {
		tunOptions, isTUN := inbound.Options.(*option.TunInboundOptions)
		if !isTUN {
			continue
		}
		if tunOptions.AutoRedirect {
			count++
		}
	}
	return count
}

// preparePlatformAutoRedirect performs the explicit Root capability preparation before the
// running instance is closed. A failure here leaves the healthy instance in place: the caller
// reports the error before the close-then-build window.
//
// The returned release is deferred by the caller. On success the TUN constructor consumes the
// prepared answer; release is then a no-op. On a build failure or an interrupted start it clears
// the unconsumed answer so a later start cannot consume a stale one.
// platformAutoRedirectPreparationOS selects the platform whose Root preparation is required. It is
// a variable so the host tests can describe an Android apply without a device; production reads
// runtime.GOOS once.
var platformAutoRedirectPreparationOS = runtime.GOOS

func (s *StartedService) preparePlatformAutoRedirect(ctx context.Context, options option.Options) (string, func(), error) {
	if platformAutoRedirectPreparationOS != "android" || !platformAutoRedirectRequired(options) {
		return "", func() {}, nil
	}
	if count := platformAutoRedirectCount(options); count > 1 {
		return "", nil, E.New("multiple TUN inbounds request auto_redirect; Android supports one Root redirect TUN")
	}
	platformInterface := service.FromContext[adapter.PlatformInterface](s.ctx)
	if platformInterface == nil {
		return "", nil, E.New("prepare root auto-redirect: the platform interface is unavailable")
	}
	token := uuid.Must(uuid.NewV4()).String()
	if err := ctx.Err(); err != nil {
		return "", nil, E.Cause(err, "root auto-redirect preparation cancelled")
	}
	if err := tun.PreparePlatformAutoRedirect(platformInterface, token); err != nil {
		return "", nil, E.Cause(err, "prepare root auto-redirect")
	}
	if err := ctx.Err(); err != nil {
		tun.ReleasePreparedPlatformAutoRedirect(platformInterface, token)
		return "", nil, E.Cause(err, "root auto-redirect preparation cancelled")
	}
	// The preparation and the teardown are separated by more than a token: a Root Binder can die
	// in between. Re-ask the platform before returning to the caller, whose next step is closing
	// the healthy instance.
	if err := tun.RecheckPreparedPlatformAutoRedirect(platformInterface, token); err != nil {
		return "", nil, E.Cause(err, "recheck root auto-redirect")
	}
	if err := ctx.Err(); err != nil {
		tun.ReleasePreparedPlatformAutoRedirect(platformInterface, token)
		return "", nil, E.Cause(err, "root auto-redirect preparation cancelled")
	}
	return token, func() {
		tun.ReleasePreparedPlatformAutoRedirect(platformInterface, token)
	}, nil
}

// buildAndStart builds one Box and starts it.
//
// It returns (nil, nil) when the start was interrupted and (nil, err) when it failed, having
// closed the failed Box and cleared s.instance in both cases. The caller owns the status.
func (s *StartedService) buildAndStart(ctx context.Context, targetOptions option.Options, targetRevision string, reloading bool, pinnedReferences map[string]string, retainedReferences map[string]string, overrideOptions *OverrideOptions) (*Instance, error) {
	instance, err := s.newInstance(ctx, targetOptions, targetRevision, reloading, pinnedReferences, retainedReferences, overrideOptions)
	if err != nil {
		return nil, err
	}
	instance.urlTestHistoryStorage.AddUpdateHook(s.urlTestSubscriber)
	if instance.clashMode != nil {
		instance.clashMode.AddUpdateHook(s.clashModeSubscriber)
	}
	s.serviceAccess.Lock()
	s.setInstanceLocked(instance)
	s.serviceAccess.Unlock()
	if s.beforeInstanceStart != nil {
		s.beforeInstanceStart()
	}
	err = instance.Start()
	s.serviceAccess.Lock()
	if s.startInterrupted {
		s.startInterrupted = false
		s.setInstanceLocked(nil)
		s.serviceAccess.Unlock()
		_ = instance.Close()
		runtimeDebug.FreeOSMemory()
		return nil, nil
	}
	if err != nil {
		s.setInstanceLocked(nil)
		s.serviceAccess.Unlock()
		_ = instance.Close()
		runtimeDebug.FreeOSMemory()
		return nil, err
	}
	s.serviceAccess.Unlock()
	return instance, nil
}

// tryRecoverToLastGood starts the stored last-good profile after a failure and records it.
// It returns the revision that is actually running afterwards and whether a Box is running again,
// so the caller's report names the recovered document instead of the one that failed.
func (s *StartedService) tryRecoverToLastGood(ctx context.Context, reloading bool, failedProfile string, options *OverrideOptions, failure error) (string, bool) {
	lastGood, lastGoodRevision, pinnedReferences, usable := s.recoverLastGood(failedProfile)
	if !usable {
		return "", false
	}
	lastGoodOptions, err := s.parseEffectiveOptions(ctx, lastGood, options)
	if err != nil {
		return "", false
	}
	prepareToken, releaseAutoRedirect, prepareErr := s.preparePlatformAutoRedirect(ctx, lastGoodOptions)
	if prepareErr != nil {
		return "", false
	}
	s.pendingPlatformAutoRedirectToken = prepareToken
	defer func() {
		s.pendingPlatformAutoRedirectToken = ""
		releaseAutoRedirect()
	}()
	instance, err := s.buildAndStart(ctx, lastGoodOptions, lastGoodRevision, reloading, pinnedReferences, s.persistedReferenceSnapshot(), options)
	if err != nil || instance == nil {
		return "", false
	}
	s.recordConfigRecovery(failedProfile, lastGood, failure)
	s.serviceAccess.Lock()
	s.startedAt = time.Now()
	// The RECOVERED document is what runs now, and it is what a later boot must start from. The
	// failed request is deliberately not recorded here.
	s.runningProfile = lastGood
	s.updateStatus(ServiceStatus_STARTED)
	s.serviceAccess.Unlock()
	runtimeDebug.FreeOSMemory()
	return lastGoodRevision, true
}

// Close releases the service's subscribers. It is idempotent and safe to call concurrently.
//
// # Why the `closed` flag is not enough on its own
//
// `closed` is set under `serviceAccess`, but it fences the SERVICE's lifecycle, not the five
// `Subscriber.Close()` calls below it: two goroutines can both read `closed == false`, both fall
// through, and both close the same subscriber. `observable.Subscriber.Close` is a check-then-act on
// a done channel, so the loser panics with "close of closed channel" - measured, reproducibly, with
// eight concurrent calls.
//
// That is not a theoretical shape. The two callers on the Apple client are `stopTunnel` (via
// `stopService`) and `unwindFailedStart()`, which run on different tasks with nothing serialising
// them, and `Box` already carries a `closeOnce` for exactly this reason. This is the same guard, in
// the place the panic actually is.
//
// Concurrency matters beyond the shutdown itself: the panic is in the embedder's process, so what it
// kills is the tunnel.
func (s *StartedService) Close() {
	s.closeOnce.Do(func() {
		s.serviceAccess.Lock()
		s.closed = true
		s.serviceAccess.Unlock()
		s.serviceStatusSubscriber.Close()
		s.logSubscriber.Close()
		s.defaultLogLevelSubscriber.Close()
		s.urlTestSubscriber.Close()
		s.clashModeSubscriber.Close()
		s.notificationSubscriber.Close()
	})
}

func (s *StartedService) CloseService() error {
	s.interruptStart()
	s.lifecycleAccess.Lock()
	defer s.lifecycleAccess.Unlock()
	s.serviceAccess.Lock()
	instance := s.instance
	if instance == nil && s.serviceStatus.Status != ServiceStatus_STARTING && s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.Unlock()
		return nil
	}
	s.setInstanceLocked(nil)
	s.updateStatus(ServiceStatus_STOPPING)
	s.serviceAccess.Unlock()
	// The teardown's result travels back to the caller.
	//
	// It used to be discarded here and the function returned a literal nil on every path, so the
	// two callers that are written to report a failure - boxdd's stop handler and libbox's
	// CloseService RPC - could never reach their own error branch. A client was told the tunnel
	// stopped cleanly even when a route, a TUN device or a cache file refused to close, and the
	// tests that assert `require.NoError(t, CloseService())` could not fail either.
	//
	// The services still reach IDLE: the instance is gone, so that is the truthful state. The
	// error is what distinguishes "stopped" from "stopped with a fault".
	var closeErr error
	if instance != nil {
		closeInstance := s.closeInstance
		if closeInstance == nil {
			closeInstance = (*Instance).Close
		}
		closeErr = closeInstance(instance)
	}
	s.serviceAccess.Lock()
	s.startedAt = time.Time{}
	s.updateStatus(ServiceStatus_IDLE)
	s.serviceAccess.Unlock()
	runtimeDebug.FreeOSMemory()
	return closeErr
}

func (s *StartedService) SetError(err error) {
	s.serviceAccess.Lock()
	s.updateStatusError(err)
	s.serviceAccess.Unlock()
	s.WriteMessage(log.LevelError, err.Error())
}

func (s *StartedService) SubscribeServiceStatus(empty *emptypb.Empty, server grpc.ServerStreamingServer[ServiceStatus]) error {
	subscription, done, err := s.serviceStatusObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.serviceStatusObserver.UnSubscribe(subscription)
	var sentStatus *ServiceStatus
	for {
		s.serviceAccess.RLock()
		currentStatus := s.serviceStatus
		s.serviceAccess.RUnlock()
		if currentStatus != sentStatus {
			err = server.Send(currentStatus)
			if err != nil {
				return err
			}
			sentStatus = currentStatus
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-subscription:
		case <-done:
			return nil
		}
	}
}

func (s *StartedService) SubscribeLog(empty *emptypb.Empty, server grpc.ServerStreamingServer[Log]) error {
	levelSubscription, levelDone, err := s.defaultLogLevelObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.defaultLogLevelObserver.UnSubscribe(levelSubscription)
	s.logAccess.Lock()
	savedLines := s.logLines.array()
	sentLevel := s.defaultLogLevel
	subscription, done, err := s.logObserver.Subscribe()
	s.logAccess.Unlock()
	if err != nil {
		return err
	}
	defer s.logObserver.UnSubscribe(subscription)
	err = server.Send(&Log{
		Messages: common.Map(savedLines, func(it *log.Entry) *Log_Message {
			return &Log_Message{
				Level:   LogLevel(it.Level),
				Message: it.Message,
			}
		}),
		Reset_:       true,
		DefaultLevel: common.Ptr(LogLevel(sentLevel)),
	})
	if err != nil {
		return err
	}
	for {
		var rawMessage Log
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-levelSubscription:
		case message := <-subscription:
			if message == nil {
				rawMessage.Reset_ = true
			} else {
				rawMessage.Messages = append(rawMessage.Messages, &Log_Message{
					Level:   LogLevel(message.Level),
					Message: message.Message,
				})
			}
		fetch:
			for {
				select {
				case message = <-subscription:
					if message == nil {
						rawMessage.Messages = nil
						rawMessage.Reset_ = true
					} else {
						rawMessage.Messages = append(rawMessage.Messages, &Log_Message{
							Level:   LogLevel(message.Level),
							Message: message.Message,
						})
					}
				default:
					break fetch
				}
			}
		case <-done:
			return nil
		case <-levelDone:
			return nil
		}
		s.logAccess.RLock()
		currentLevel := s.defaultLogLevel
		s.logAccess.RUnlock()
		if rawMessage.Reset_ || currentLevel != sentLevel {
			rawMessage.DefaultLevel = common.Ptr(LogLevel(currentLevel))
			sentLevel = currentLevel
		} else if len(rawMessage.Messages) == 0 {
			continue
		}
		err = server.Send(&rawMessage)
		if err != nil {
			return err
		}
	}
}

func (s *StartedService) GetDefaultLogLevel(ctx context.Context, empty *emptypb.Empty) (*DefaultLogLevel, error) {
	s.logAccess.RLock()
	defer s.logAccess.RUnlock()
	return &DefaultLogLevel{Level: LogLevel(s.defaultLogLevel)}, nil
}

func (s *StartedService) ClearLogs(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	s.resetLogs()
	return &emptypb.Empty{}, nil
}

func (s *StartedService) SubscribeStatus(request *SubscribeStatusRequest, server grpc.ServerStreamingServer[Status]) error {
	interval := time.Duration(request.Interval)
	if interval <= 0 {
		interval = time.Second // Default to 1 second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	status := s.readStatus()
	uploadTotal := status.UplinkTotal
	downloadTotal := status.DownlinkTotal
	for {
		err := server.Send(status)
		if err != nil {
			return err
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-ticker.C:
		}
		status = s.readStatus()
		upload := status.UplinkTotal - uploadTotal
		download := status.DownlinkTotal - downloadTotal
		uploadTotal = status.UplinkTotal
		downloadTotal = status.DownlinkTotal
		status.Uplink = upload
		status.Downlink = download
	}
}

func (s *StartedService) readStatus() *Status {
	var status Status
	status.Memory = memory.Total()
	status.Goroutines = int32(runtime.NumGoroutine())
	s.serviceAccess.RLock()
	nowService := s.instance
	s.serviceAccess.RUnlock()
	if nowService != nil && nowService.connectionManager != nil {
		status.ConnectionsOut = int32(nowService.connectionManager.Count())
	}
	if nowService != nil && nowService.trafficManager != nil {
		status.TrafficAvailable = true
		status.UplinkTotal, status.DownlinkTotal = nowService.trafficManager.Total()
		status.ConnectionsIn = int32(nowService.trafficManager.ConnectionsLen())
	}
	return &status
}

func (s *StartedService) SubscribeGroups(empty *emptypb.Empty, server grpc.ServerStreamingServer[Groups]) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	subscription, done, err := s.urlTestObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.urlTestObserver.UnSubscribe(subscription)
	statusSubscription, statusDone, err := s.serviceStatusObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.serviceStatusObserver.UnSubscribe(statusSubscription)
	var lastSendTime time.Time
	for {
		s.serviceAccess.RLock()
		var groups *Groups
		if s.serviceStatus.Status == ServiceStatus_STARTED {
			groups = s.readGroups()
		} else {
			groups = &Groups{}
		}
		s.serviceAccess.RUnlock()
		err = server.Send(groups)
		if err != nil {
			return err
		}
		lastSendTime = time.Now()
		select {
		case <-subscription:
		case <-statusSubscription:
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-done:
			return nil
		case <-statusDone:
			return nil
		}
		throttleDelay := urlTestPushMinInterval - time.Since(lastSendTime)
		if throttleDelay <= 0 {
			continue
		}
		throttleTimer := time.NewTimer(throttleDelay)
		select {
		case <-throttleTimer.C:
		case <-s.ctx.Done():
			throttleTimer.Stop()
			return s.ctx.Err()
		case <-server.Context().Done():
			throttleTimer.Stop()
			return server.Context().Err()
		case <-done:
			throttleTimer.Stop()
			return nil
		case <-statusDone:
			throttleTimer.Stop()
			return nil
		}
		select {
		case <-subscription:
		default:
		}
		select {
		case <-statusSubscription:
		default:
		}
	}
}

func (s *StartedService) readGroups() *Groups {
	historyStorage := s.instance.urlTestHistoryStorage
	boxService := s.instance
	outbounds := boxService.outboundManager.Outbounds()
	var iGroups []adapter.OutboundGroup
	for _, it := range outbounds {
		outboundGroup, isGroup := it.(adapter.OutboundGroup)
		if !isGroup {
			continue
		}
		// A hidden group is skipped HERE and nowhere else.
		//
		// This loop is the one place that decides whether a group becomes a card of its own, and
		// readGroups() is the only builder of the list SubscribeGroups emits, so every consumer of
		// that stream sees the same decision. Nothing above it is touched: the group is still in the
		// outbound manager, still resolvable by tag, still a legal member of its parent and still a
		// legal route target - and readOutbounds() keeps listing it, because the outbound list is not
		// a group DISPLAY.
		//
		// The check is a capability assertion, not a type switch: a group that does not implement
		// adapter.HiddenOutboundGroup is visible, which is what every group was before this existed.
		if hiddenGroup, isHidden := outboundGroup.(adapter.HiddenOutboundGroup); isHidden && hiddenGroup.Hidden() {
			continue
		}
		iGroups = append(iGroups, outboundGroup)
	}
	var gs Groups
	for _, iGroup := range iGroups {
		var g Group
		g.Tag = iGroup.Tag()
		g.Type = iGroup.Type()
		_, g.Selectable = iGroup.(*group.Selector)
		// A flow-aware group has no selected member: each flow is given its own, so the
		// honest value is none. The group's Type still identifies it, and its members are
		// listed below, so a client can present it without being told a member it is not
		// using.
		if _, isFlowAware := iGroup.(adapter.FlowAwareOutboundGroup); !isFlowAware {
			if selected := iGroup.Selected(N.NetworkTCP); selected != nil {
				g.Selected = selected.Tag()
			}
		}
		if boxService.cacheFile != nil {
			if isExpand, loaded := boxService.cacheFile.LoadGroupExpand(g.Tag); loaded {
				g.IsExpand = isExpand
			}
		}

		// A URLTest group's members are shown with the delay the GROUP measured.
		//
		// The group selects from its own URL-and-status scope, so showing a member's process-wide
		// display value would describe the node with a number the selection never used - a UI
		// reporting 30ms while the group chose on 80ms, or the reverse. Every other group has no
		// scope of its own and keeps reading the display layer.
		var groupScope *urltest.MeasurementScope
		if urlTestGroup, isURLTestGroup := iGroup.(*group.URLTest); isURLTestGroup {
			scope := urlTestGroup.MeasurementScope()
			groupScope = &scope
		}

		for _, itemTag := range iGroup.All() {
			itemOutbound, isLoaded := resolveURLTestTarget(boxService, itemTag)
			if !isLoaded {
				continue
			}

			var item GroupItem
			item.Tag = itemTag
			item.Type = itemOutbound.Type()

			var history *adapter.URLTestHistory
			realTag := group.RealTag(itemOutbound, N.NetworkTCP)
			if groupScope != nil {
				history = historyStorage.LoadURLTestHistoryFor(realTag, *groupScope)
			} else {
				history = historyStorage.LoadURLTestHistory(realTag)
			}
			// The DISPLAY TERMINAL result wins over the last-success history: it carries the outcome
			// of the most recent probe, including a failure (delay 0 with a completion time), which
			// the success-only history cannot express. Without this, a failed test left the client
			// showing the previous success - the "timeout" it was told to display never arrived.
			if groupScope != nil {
				if result, loaded := historyStorage.LoadDisplayResultFor(realTag, *groupScope); loaded {
					item.UrlTestTime = result.CompletedAt.Unix()
					item.UrlTestDelay = int32(result.Delay)
					g.Items = append(g.Items, &item)
					continue
				}
			} else if result, loaded := historyStorage.LoadDisplayResult(realTag); loaded {
				item.UrlTestTime = result.CompletedAt.Unix()
				item.UrlTestDelay = int32(result.Delay)
				g.Items = append(g.Items, &item)
				continue
			}
			if history != nil {
				item.UrlTestTime = history.Time.Unix()
				item.UrlTestDelay = int32(history.Delay)
			}
			g.Items = append(g.Items, &item)
		}
		// Every group that is not explicitly hidden is emitted, whatever its size.
		//
		// This used to `continue` on len(g.Items) == 0, which silently hides
		// single-node selectors whose only member failed to resolve AND empty groups.
		// The reference documents the same drop as a regression against Clash, whose
		// /proxies returned group.All() unfiltered (SagerNet/sing-box 94c41b50,
		// SPEC 015 §3.5): the UI then shows a proxy list that is missing groups the
		// configuration demonstrably defines, with no error to explain the absence.
		//
		// Size is still NOT a filter, and the hidden check above is not a return of
		// one: that check reads a property the configuration stated, and a group with
		// one member or none is emitted exactly as before unless it asks not to be.
		//
		// readGroups() is the single source feeding SubscribeGroups - the only group
		// RPC the current proto declares - so this list is what every command client
		// renders. That is why the hidden check above belongs in this function and
		// not in a caller: a filter added downstream would let a second consumer
		// disagree with the first.
		gs.Group = append(gs.Group, &g)
	}
	return &gs
}

func (s *StartedService) GetClashModeStatus(ctx context.Context, empty *emptypb.Empty) (*ClashModeStatus, error) {
	instance, currentStatus, err := s.waitForTransition(ctx)
	if err != nil {
		return nil, err
	}
	if currentStatus.Status != ServiceStatus_STARTED {
		return &ClashModeStatus{}, nil
	}
	clashMode := instance.clashMode
	if clashMode == nil {
		return nil, status.Error(codes.NotFound, "clash mode not available")
	}
	return &ClashModeStatus{
		ModeList:    clashMode.ModeList(),
		CurrentMode: clashMode.Mode(),
	}, nil
}

func (s *StartedService) SubscribeClashMode(empty *emptypb.Empty, server grpc.ServerStreamingServer[ClashMode]) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	subscription, done, err := s.clashModeObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.clashModeObserver.UnSubscribe(subscription)
	statusSubscription, statusDone, err := s.serviceStatusObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.serviceStatusObserver.UnSubscribe(statusSubscription)
	for {
		s.serviceAccess.RLock()
		var message *ClashMode
		if s.serviceStatus.Status == ServiceStatus_STARTED {
			clashMode := s.instance.clashMode
			if clashMode == nil {
				s.serviceAccess.RUnlock()
				return status.Error(codes.NotFound, "clash mode not available")
			}
			message = &ClashMode{Mode: clashMode.Mode()}
		} else {
			message = &ClashMode{}
		}
		s.serviceAccess.RUnlock()
		err = server.Send(message)
		if err != nil {
			return err
		}
		select {
		case <-subscription:
		case <-statusSubscription:
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-done:
			return nil
		case <-statusDone:
			return nil
		}
	}
}

func (s *StartedService) SetClashMode(ctx context.Context, request *ClashMode) (*emptypb.Empty, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, os.ErrInvalid
	}
	clashMode := s.instance.clashMode
	s.serviceAccess.RUnlock()
	if clashMode == nil {
		return nil, status.Error(codes.NotFound, "clash mode not available")
	}
	clashMode.SetMode(request.Mode)
	return &emptypb.Empty{}, nil
}

func (s *StartedService) URLTest(ctx context.Context, request *URLTestRequest) (*emptypb.Empty, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, os.ErrInvalid
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()
	outboundTag := request.OutboundTag

	// A URLTest target may be an outbound OR an endpoint.
	//
	// Endpoints are listed alongside outbounds in the UI, so a node the user can see must be one
	// they can measure. This resolver is deliberately local to URLTest: other APIs keep their
	// outbound-only meaning, which is a separate question from what may be measured.
	outbound, isLoaded := resolveURLTestTarget(boxService, outboundTag)
	if !isLoaded {
		return nil, status.Error(codes.NotFound, "outbound not found: "+outboundTag)
	}
	historyStorage := boxService.urlTestHistoryStorage
	urlTest, isURLTest := outbound.(*group.URLTest)
	outboundGroup, isOutboundGroup := outbound.(adapter.OutboundGroup)
	if isURLTest {
		// The origin is declared here because it cannot be derived later: an automatic recheck is
		// forced too, so `force` does not carry it. A person pressed a button.
		foregroundCtx := runtimecoord.ContextWithProbeOrigin(context.Background(), runtimecoord.ProbeForeground)
		go urlTest.CheckOutboundsContext(foregroundCtx)
	} else if isOutboundGroup {
		outbounds := common.FilterNotNil(common.Map(outboundGroup.All(), func(it string) adapter.Outbound {
			itOutbound, _ := boxService.outboundManager.Outbound(it)
			return itOutbound
		}))
		// DISPLAY ONLY. A user testing a generic group is running a diagnostic, not asking the
		// group to re-decide: a Selector has no configured target to check against, and its members
		// were not measured against any group's scope. Writing health evidence here would let a
		// manual test move selection.
		go group.URLTestOutboundsWithMode(boxService.ctx, boxService.outboundManager, historyStorage,
			boxService.logFactory.Logger(), outbounds, "", 0, true, group.TestHistoryDisplayOnly)
	} else {
		go func() {
			// DISPLAY ONLY. This is a manual diagnostic against whatever URL was requested, not a
			// measurement of any group's target, so it must not become selection evidence. Writing
			// it into the health map would also let a user grow that map without bound by testing
			// arbitrary URLs.
			//
			// The completed OUTCOME is recorded either way: a success with its delay, a genuine
			// probe failure with delay 0 and a completion time. That pair is what lets the client
			// show "timeout" instead of an older success. Management outcomes - the node is idle and
			// the probe may not wake it, this process is closing, the caller went away - are NOT
			// facts about the node and are not recorded.
			probeStart := time.Now()
			scope := urltest.MeasurementScope{}
			// The evidence stamp is captured BEFORE the probe, and the writes below are authorised by
			// it. Without that, a probe that was already running when the node's evidence was dropped
			// (a removal, a reload, a re-admission under the same tag) would create a display record
			// AFTERWARDS: an entry for a node whose evidence is gone, which no later code cleans up and
			// which a reused tag would then show as a real measurement. The group paths have always
			// passed ownership here; this path was the one that did not, and a stalled probe released
			// after a DeleteURLTestHistory reproduced it.
			tagEpoch, scopeEpoch := historyStorage.EvidenceStamp(outboundTag, scope)
			ownership := urltest.EvidenceOwnership{TagEpoch: tagEpoch, ScopeEpoch: scopeEpoch}
			measurement, err := urltest.Measure(boxService.ctx, urltest.MeasureOptions{}, outbound)
			completedAt := time.Now()
			if err == nil {
				historyStorage.StoreDisplayHistoryOwned(outboundTag, scope, &adapter.URLTestHistory{
					Time:  completedAt,
					Delay: measurement.Delay,
				}, ownership)
				historyStorage.StoreDisplayResult(outboundTag, scope, measurement.Delay, probeStart, completedAt, &ownership)
				return
			}
			if !isGenuineProbeFailure(err) {
				boxService.logFactory.Logger().Debug("urltest: node ", outboundTag, " not measured: ", err)
				return
			}
			boxService.logFactory.Logger().Debug("urltest: node ", outboundTag, " failed: ", err)
			historyStorage.StoreDisplayResult(outboundTag, scope, 0, probeStart, completedAt, &ownership)
		}()
	}
	return &emptypb.Empty{}, nil
}

// resolveURLTestTarget finds a node that can be measured, by outbound tag or endpoint tag.
//
// Outbounds win a tag collision, so every name that resolved before still resolves to the same
// node.
func resolveURLTestTarget(instance *Instance, tag string) (adapter.Outbound, bool) {
	if instance == nil {
		return nil, false
	}
	if outbound, loaded := instance.outboundManager.Outbound(tag); loaded {
		return outbound, true
	}
	if instance.endpointManager != nil {
		if endpoint, loaded := instance.endpointManager.Get(tag); loaded {
			return endpoint, true
		}
	}
	return nil, false
}

func (s *StartedService) SelectOutbound(ctx context.Context, request *SelectOutboundRequest) (*SelectOutboundResponse, error) {
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()
	if boxService == nil {
		return nil, os.ErrInvalid
	}
	outboundGroup, isLoaded := boxService.outboundManager.Outbound(request.GroupTag)
	if !isLoaded {
		return nil, status.Error(codes.NotFound, "selector not found: "+request.GroupTag)
	}
	selector, isSelector := outboundGroup.(*group.Selector)
	if !isSelector {
		return nil, status.Error(codes.InvalidArgument, "outbound is not a selector: "+request.GroupTag)
	}
	// The revision BEFORE the selection is what the caller's view has to match: it describes the
	// state the decision was taken against. The selection, the member it produced and the revision
	// it left behind are ONE transition - see SelectOutboundSnapshot - so a second selection
	// landing between them cannot make this answer describe a state that never existed.
	snapshot, selected := selector.SelectOutboundSnapshot(request.OutboundTag)
	if !selected {
		return nil, status.Error(codes.NotFound, "outbound not found in selector: "+request.OutboundTag)
	}
	// A selection that landed on a Box that has since been replaced (or closed) must not be
	// reported as applied: the caller would store a confirmation for state that no longer exists.
	// The window is narrow - a reload during one RPC - but the alternative is a silent success on a
	// dead object, and Aborted is a retry the caller already knows how to do.
	if s.beforeSelectionInstanceCheck != nil {
		s.beforeSelectionInstanceCheck()
	}
	s.serviceAccess.RLock()
	currentInstance := s.instance
	s.serviceAccess.RUnlock()
	if currentInstance != boxService {
		return nil, status.Error(codes.Aborted, "the service was reloaded during the selection")
	}
	return &SelectOutboundResponse{
		RequestId:          request.RequestId,
		AppliedRevision:    snapshot.Revision,
		AppliedOutboundTag: snapshot.AppliedTag,
		Stale:              request.ExpectedRevision != 0 && request.ExpectedRevision != snapshot.PreviousRevision,
	}, nil
}

func (s *StartedService) SetGroupExpand(ctx context.Context, request *SetGroupExpandRequest) (*emptypb.Empty, error) {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		return nil, os.ErrInvalid
	}
	boxService := s.instance
	if boxService.cacheFile != nil {
		err := boxService.cacheFile.StoreGroupExpand(request.GroupTag, request.IsExpand)
		if err != nil {
			return nil, err
		}
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) SubscribeConnections(request *SubscribeConnectionsRequest, server grpc.ServerStreamingServer[ConnectionEvents]) error {
	boxService, err := s.WaitStartedInstance(server.Context())
	if err != nil {
		return err
	}
	// The instance AND its identity are read at ONE lock boundary.
	//
	// Reading the manager first and the identity later let a reload land in between: the stream then
	// published a snapshot built from the OLD manager stamped with the NEW identity, and a consumer
	// that trusts the identity would apply that stale table as the current instance's state. Both
	// values are written together under serviceAccess, so they are read together.
	boxService, instanceID, err := s.connectionStreamBinding()
	if err != nil {
		return err
	}

	trafficManager := boxService.trafficManager
	if trafficManager == nil {
		return status.Error(codes.Unimplemented, "connection tracking not available")
	}

	// The subscription's exact loss counter is what makes SILENT tail loss recoverable: the queue can
	// drop while no source event follows to reveal a gap, and the counter is still the truth.
	subscription, done, dropped, err := trafficManager.SubscribeEventsWithLoss()
	if err != nil {
		return err
	}
	defer trafficManager.UnSubscribeEvents(subscription)

	connectionSnapshots := make(map[uuid.UUID]connectionSnapshot)
	// emitted tracks the producer's sequence on THIS stream. A gap is a dropped event, and the
	// cumulative count travels with every message so the consumer can decide to resynchronise.
	var emitted connectionStreamSequence
	initialEvents := s.buildInitialConnectionState(trafficManager, connectionSnapshots)
	// The stream's identity and loss accounting belong to this subscription: a reload replaces the
	// instance for later streams, and a loss is only meaningful against the source sequence.
	envelope := &connectionEventEnvelope{instanceID: instanceID, loss: dropped}
	// send returns the drop count THE ENVELOPE CARRIED. That, and only that, may be recorded as
	// notified: a drop that lands while Send blocks is not in the message anyone received.
	send := func(events []*ConnectionEvent, reset bool) (uint64, error) {
		batch, batchDropped := envelope.wrap(events, reset)
		return batchDropped, server.Send(batch)
	}
	sendBatch := func(batch *ConnectionEvents) error {
		return server.Send(batch)
	}
	sentDropped, err := sendConnectionSnapshot(envelope, initialEvents, sendBatch)
	if err != nil {
		return err
	}
	// A baseline carries zero, so any drop the snapshot could not prove stays on the counter and is
	// announced by the next batch or the ticker.
	lastReportedLoss := sentDropped

	// apply translates one received emission and advances the gap tracker. An event the snapshot
	// already knows is suppressed from the message but still counts as observed: suppressing it is
	// deduplication, not loss.
	apply := func(event trafficcontrol.ConnectionEvent, pending []*ConnectionEvent) []*ConnectionEvent {
		emitted.Observe(event.Sequence)
		if protoEvent := s.applyConnectionEvent(event, connectionSnapshots); protoEvent != nil {
			return append(pending, protoEvent)
		}
		return pending
	}

	interval := time.Duration(request.Interval)
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-done:
			return nil

		case event := <-subscription:
			envelope.observe(event)
			var pendingEvents []*ConnectionEvent
			pendingEvents = apply(event, pendingEvents)
		drain:
			for {
				select {
				case event = <-subscription:
					envelope.observe(event)
					if protoEvent := s.applyConnectionEvent(event, connectionSnapshots); protoEvent != nil {
						pendingEvents = append(pendingEvents, protoEvent)
					}
				default:
					break drain
				}
			}
			if len(pendingEvents) > 0 {
				var sent uint64
				sent, err = send(pendingEvents, false)
				if err != nil {
					return err
				}
				lastReportedLoss = sent
			}

		case <-ticker.C:
			protoEvents := s.buildTrafficUpdates(trafficManager, connectionSnapshots)
			currentLoss := dropped()
			if !shouldSendConnectionBatch(len(protoEvents), currentLoss, lastReportedLoss) {
				continue
			}
			// A batch with no events but a RAISED drop count is the silent-tail recovery signal: the
			// consumer sees `dropped` grow, refuses the increment and takes a fresh snapshot. Sending
			// it needs no business traffic and no unbounded refresh - one small message per tick while
			// the loss is new, and nothing at all when the queue is merely slow but complete.
			var sent uint64
			sent, err = send(protoEvents, false)
			if err != nil {
				return err
			}
			lastReportedLoss = sent
		}
	}
}

type connectionSnapshot struct {
	uplink     int64
	downlink   int64
	hadTraffic bool
}

func (s *StartedService) buildInitialConnectionState(manager *trafficcontrol.Manager, snapshots map[uuid.UUID]connectionSnapshot) []*ConnectionEvent {
	var events []*ConnectionEvent

	for _, metadata := range manager.Connections() {
		events = append(events, &ConnectionEvent{
			Type:       ConnectionEventType_CONNECTION_EVENT_NEW,
			Id:         metadata.ID.String(),
			Connection: buildConnectionProto(metadata),
		})
		snapshots[metadata.ID] = connectionSnapshot{
			uplink:   metadata.Upload.Load(),
			downlink: metadata.Download.Load(),
		}
	}

	for _, metadata := range manager.ClosedConnections() {
		conn := buildConnectionProto(metadata)
		conn.ClosedAt = metadata.ClosedAt.UnixMilli()
		events = append(events, &ConnectionEvent{
			Type:       ConnectionEventType_CONNECTION_EVENT_NEW,
			Id:         metadata.ID.String(),
			Connection: conn,
		})
	}

	return events
}

func (s *StartedService) applyConnectionEvent(event trafficcontrol.ConnectionEvent, snapshots map[uuid.UUID]connectionSnapshot) *ConnectionEvent {
	switch event.Type {
	case trafficcontrol.ConnectionEventNew:
		if _, exists := snapshots[event.ID]; exists {
			return nil
		}
		snapshots[event.ID] = connectionSnapshot{
			uplink:   event.Metadata.Upload.Load(),
			downlink: event.Metadata.Download.Load(),
		}
		return &ConnectionEvent{
			Type:       ConnectionEventType_CONNECTION_EVENT_NEW,
			Id:         event.ID.String(),
			Connection: buildConnectionProto(event.Metadata),
			Sequence:   event.Sequence,
		}
	case trafficcontrol.ConnectionEventClosed:
		delete(snapshots, event.ID)
		protoEvent := &ConnectionEvent{
			Type:     ConnectionEventType_CONNECTION_EVENT_CLOSED,
			Id:       event.ID.String(),
			Sequence: event.Sequence,
		}
		closedAt := event.ClosedAt
		if closedAt.IsZero() && !event.Metadata.ClosedAt.IsZero() {
			closedAt = event.Metadata.ClosedAt
		}
		if closedAt.IsZero() {
			closedAt = time.Now()
		}
		protoEvent.ClosedAt = closedAt.UnixMilli()
		if event.Metadata.ID != uuid.Nil {
			conn := buildConnectionProto(event.Metadata)
			conn.ClosedAt = protoEvent.ClosedAt
			protoEvent.Connection = conn
		}
		return protoEvent
	default:
		return nil
	}
}

func (s *StartedService) buildTrafficUpdates(manager *trafficcontrol.Manager, snapshots map[uuid.UUID]connectionSnapshot) []*ConnectionEvent {
	activeConnections := manager.Connections()
	activeIndex := make(map[uuid.UUID]*trafficcontrol.TrackerMetadata, len(activeConnections))
	var events []*ConnectionEvent

	for _, metadata := range activeConnections {
		activeIndex[metadata.ID] = metadata
		currentUpload := metadata.Upload.Load()
		currentDownload := metadata.Download.Load()
		snapshot, exists := snapshots[metadata.ID]
		if !exists {
			snapshots[metadata.ID] = connectionSnapshot{
				uplink:   currentUpload,
				downlink: currentDownload,
			}
			events = append(events, &ConnectionEvent{
				Type:       ConnectionEventType_CONNECTION_EVENT_NEW,
				Id:         metadata.ID.String(),
				Connection: buildConnectionProto(metadata),
			})
			continue
		}
		uplinkDelta := currentUpload - snapshot.uplink
		downlinkDelta := currentDownload - snapshot.downlink
		if uplinkDelta < 0 || downlinkDelta < 0 {
			if snapshot.hadTraffic {
				events = append(events, &ConnectionEvent{
					Type:          ConnectionEventType_CONNECTION_EVENT_UPDATE,
					Id:            metadata.ID.String(),
					UplinkDelta:   0,
					DownlinkDelta: 0,
				})
			}
			snapshot.uplink = currentUpload
			snapshot.downlink = currentDownload
			snapshot.hadTraffic = false
			snapshots[metadata.ID] = snapshot
			continue
		}
		if uplinkDelta > 0 || downlinkDelta > 0 {
			snapshot.uplink = currentUpload
			snapshot.downlink = currentDownload
			snapshot.hadTraffic = true
			snapshots[metadata.ID] = snapshot
			events = append(events, &ConnectionEvent{
				Type:          ConnectionEventType_CONNECTION_EVENT_UPDATE,
				Id:            metadata.ID.String(),
				UplinkDelta:   uplinkDelta,
				DownlinkDelta: downlinkDelta,
			})
			continue
		}
		if snapshot.hadTraffic {
			snapshot.uplink = currentUpload
			snapshot.downlink = currentDownload
			snapshot.hadTraffic = false
			snapshots[metadata.ID] = snapshot
			events = append(events, &ConnectionEvent{
				Type:          ConnectionEventType_CONNECTION_EVENT_UPDATE,
				Id:            metadata.ID.String(),
				UplinkDelta:   0,
				DownlinkDelta: 0,
			})
		}
	}

	var closedIndex map[uuid.UUID]*trafficcontrol.TrackerMetadata
	for id := range snapshots {
		if _, exists := activeIndex[id]; exists {
			continue
		}
		if closedIndex == nil {
			closedIndex = make(map[uuid.UUID]*trafficcontrol.TrackerMetadata)
			for _, metadata := range manager.ClosedConnections() {
				closedIndex[metadata.ID] = metadata
			}
		}
		closedAt := time.Now()
		var conn *Connection
		if metadata, ok := closedIndex[id]; ok {
			if !metadata.ClosedAt.IsZero() {
				closedAt = metadata.ClosedAt
			}
			conn = buildConnectionProto(metadata)
			conn.ClosedAt = closedAt.UnixMilli()
		}
		events = append(events, &ConnectionEvent{
			Type:       ConnectionEventType_CONNECTION_EVENT_CLOSED,
			Id:         id.String(),
			ClosedAt:   closedAt.UnixMilli(),
			Connection: conn,
		})
		delete(snapshots, id)
	}

	return events
}

func buildConnectionProto(metadata *trafficcontrol.TrackerMetadata) *Connection {
	var rule string
	if metadata.Rule != nil {
		rule = metadata.Rule.String()
	}
	uplinkTotal := metadata.Upload.Load()
	downlinkTotal := metadata.Download.Load()
	var processInfo *ProcessInfo
	if metadata.Metadata.ProcessInfo != nil {
		processInfo = &ProcessInfo{
			ProcessId:    metadata.Metadata.ProcessInfo.ProcessID,
			UserId:       metadata.Metadata.ProcessInfo.UserId,
			UserName:     metadata.Metadata.ProcessInfo.UserName,
			PackageNames: metadata.Metadata.ProcessInfo.PackageNames,
		}
		if len(metadata.Metadata.ProcessInfo.ProcessPaths) > 0 {
			processInfo.ProcessPath = metadata.Metadata.ProcessInfo.ProcessPaths[0]
		}
	}
	return &Connection{
		Id:            metadata.ID.String(),
		Inbound:       metadata.Metadata.Inbound,
		InboundType:   metadata.Metadata.InboundType,
		IpVersion:     int32(metadata.Metadata.IPVersion),
		Network:       metadata.Metadata.Network,
		Source:        metadata.Metadata.Source.String(),
		Destination:   metadata.Metadata.Destination.String(),
		Domain:        metadata.Metadata.Domain,
		Protocol:      metadata.Metadata.Protocol,
		User:          metadata.Metadata.User,
		FromOutbound:  metadata.Metadata.Outbound,
		CreatedAt:     metadata.CreatedAt.UnixMilli(),
		UplinkTotal:   uplinkTotal,
		DownlinkTotal: downlinkTotal,
		Rule:          rule,
		Outbound:      metadata.Outbound,
		OutboundType:  metadata.OutboundType,
		ChainList:     metadata.Chain,
		ProcessInfo:   processInfo,
	}
}

func (s *StartedService) CloseConnection(ctx context.Context, request *CloseConnectionRequest) (*emptypb.Empty, error) {
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()
	if boxService == nil {
		return nil, os.ErrInvalid
	}
	if boxService.trafficManager == nil {
		return nil, status.Error(codes.Unimplemented, "connection tracking not available")
	}
	targetConn := boxService.trafficManager.Connection(uuid.FromStringOrNil(request.Id))
	if targetConn != nil {
		targetConn.Close()
	}
	return &emptypb.Empty{}, nil
}

// ConnectionStats reports the traffic-control tracker of the running instance, tagged with the
// instance identity that owns it.
//
// The identity is not decoration: the closed total is cumulative per instance, and a reload
// replaces the instance. A reader that differences the total across two identities would invent
// closures that never happened, so the power report records the identity beside the number.
func (s *StartedService) ConnectionStats() powerreport.ConnectionStats {
	s.serviceAccess.RLock()
	instance := s.instance
	instanceID := s.instanceID
	s.serviceAccess.RUnlock()
	return connectionStatsFrom(instance, instanceID)
}

// connectionStatsFrom reads the tracker of ONE captured instance, with the identity captured
// beside it. A close-all must describe the instance it is closing, not whichever instance the
// field holds when the second reading happens.
func connectionStatsFrom(instance *Instance, instanceID string) powerreport.ConnectionStats {
	if instance == nil || instance.trafficManager == nil {
		return powerreport.ConnectionStats{}
	}
	return powerreport.ConnectionStats{
		Generation: instanceID,
		Active:     instance.trafficManager.ConnectionsLen(),
		Closed:     instance.trafficManager.ClosedConnectionsTotal(),
		Available:  true,
	}
}

func (s *StartedService) CloseAllConnections(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	s.serviceAccess.RLock()
	nowService := s.instance
	nowInstanceID := s.instanceID
	s.serviceAccess.RUnlock()
	if nowService != nil {
		// The close-all events are for the power report, not a second close path. They are
		// appended to an in-memory slice under the recorder's own short lock and written by its
		// worker; nothing here touches a file, waits for a consumer or changes the traversal. A
		// recorder that is not running makes every call a no-op.
		// A service constructed without a context (unit fixtures) has no registry to consult; the
		// recorder is optional, so that case simply records nothing.
		var powerManager *powerreport.Manager
		if s.ctx != nil {
			powerManager = service.FromContext[*powerreport.Manager](s.ctx)
		}
		operationID := uuid.Must(uuid.NewV4()).String()
		var connectionsBefore *int
		if stats := connectionStatsFrom(nowService, nowInstanceID); stats.Available {
			active := stats.Active
			connectionsBefore = &active
		}
		if powerManager != nil {
			powerManager.RecordCloseAllRequested(operationID, connectionsBefore)
		}
		traversalStarted := time.Now()
		// The reclaim context is selected TOGETHER with the instance, before either close pass runs.
		// The close passes enter the route/connection managers and can take long enough for a reload
		// to publish a replacement; deciding "which instance's OOM policy" after them would let the
		// replacement be charged for a close it never ran. Selecting it here makes the ownership a
		// fact of the capture, not a second lookup at a later instant.
		reclaimCtx := nowService.ctx
		if nowService.connectionManager != nil {
			nowService.connectionManager.CloseAll()
		}
		if nowService.trafficManager != nil {
			nowService.trafficManager.CloseAllConnections()
		}
		var reclaimAccepted *bool
		// The explicit post-close reclaim is requested AFTER both close passes and OUTSIDE the
		// lifecycle lock. Opening the reclaim path under serviceAccess would hold every status,
		// log and stream reader behind a cache walk and a forced GC, and the request itself is
		// already asynchronous: it only arms the instance's existing poll.
		//
		// It is sent through the CAPTURED instance's own context, never s.instance/s.ctx, so a
		// reload that published a replacement between the capture and this call cannot deliver the
		// request to the new instance (and a request for an instance already being closed is
		// discarded by that instance's own stopped flag).
		if reclaimCtx != nil {
			if reclaimService := service.FromContext[*oomkiller.Service](reclaimCtx); reclaimService != nil {
				accepted := reclaimService.RequestPostCloseReclaimForOperation(operationID)
				reclaimAccepted = &accepted
			}
		}
		if powerManager != nil {
			var connectionsAfter *int
			if stats := connectionStatsFrom(nowService, nowInstanceID); stats.Available {
				active := stats.Active
				connectionsAfter = &active
			}
			powerManager.RecordCloseAllTraversal(operationID, connectionsAfter, time.Since(traversalStarted), reclaimAccepted)
		}
	}
	return &emptypb.Empty{}, nil
}

// StopPowerReport stops the power report recorder and archives it. The tunnel is not touched: the
// recorder is a listener on the running instance, not part of it.
//
// The comparison a caller needs is between "the recording stopped" and "the report can be read",
// and the archive step is what makes the second true: Manager.Close waits for the worker, takes a
// final sample, flushes and finalizes the draft before returning.
//
// Old servers do not implement this method at all (gRPC answers Unimplemented); a new server
// without a recorder answers FailedPrecondition, and one without a power service answers
// Unavailable. Those are three different facts and a client must show them differently.
func (s *StartedService) StopPowerReport(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	var powerManager *powerreport.Manager
	if s.ctx != nil {
		powerManager = service.FromContext[*powerreport.Manager](s.ctx)
	}
	if powerManager == nil {
		return nil, status.Error(codes.Unavailable, "power report is not available")
	}
	if powerManager.Recorder() == nil {
		return nil, status.Error(codes.FailedPrecondition, "power report is not recording")
	}
	if err := powerManager.Close(); err != nil {
		return nil, status.Error(codes.Internal, "stop power report: "+err.Error())
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) GetDeprecatedWarnings(ctx context.Context, empty *emptypb.Empty) (*DeprecatedWarnings, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, os.ErrInvalid
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()
	manager, isCollecting := service.FromContext[deprecated.Manager](boxService.ctx).(*deprecatedManager)
	if !isCollecting {
		return &DeprecatedWarnings{}, nil
	}
	notes := manager.Get()
	selectedLocale := locale.FromContext(ctx)
	return &DeprecatedWarnings{
		Warnings: common.Map(notes, func(it deprecated.Note) *DeprecatedWarning {
			return &DeprecatedWarning{
				Message:           it.MessageForLocale(selectedLocale),
				Impending:         it.Impending(),
				MigrationLink:     it.MigrationLink,
				Description:       it.Description,
				DeprecatedVersion: it.DeprecatedVersion,
				ScheduledVersion:  it.ScheduledVersion,
			}
		}),
	}, nil
}

func (s *StartedService) GetStartedAt(ctx context.Context, empty *emptypb.Empty) (*StartedAt, error) {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	return &StartedAt{StartedAt: s.startedAt.UnixMilli()}, nil
}

func (s *StartedService) PreviewServiceChange(_ context.Context, request *PreviewServiceChangeRequest) (*JSONDocument, error) {
	plan, err := s.PlanServiceChange(request.ConfigContent, nil)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(plan)
	if err != nil {
		return nil, err
	}
	return &JSONDocument{Json: string(encoded)}, nil
}

func (s *StartedService) GetLastServiceChange(_ context.Context, _ *emptypb.Empty) (*JSONDocument, error) {
	report := s.LastServiceChange()
	encoded, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	return &JSONDocument{Json: string(encoded)}, nil
}

func (s *StartedService) GetLastConfigRecovery(_ context.Context, _ *emptypb.Empty) (*JSONDocument, error) {
	recovery := s.LastConfigRecovery()
	encoded, err := json.Marshal(recovery)
	if err != nil {
		return nil, err
	}
	return &JSONDocument{Json: string(encoded)}, nil
}

func (s *StartedService) SubscribeOutbounds(_ *emptypb.Empty, server grpc.ServerStreamingServer[OutboundList]) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	subscription, done, err := s.urlTestObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.urlTestObserver.UnSubscribe(subscription)
	statusSubscription, statusDone, err := s.serviceStatusObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.serviceStatusObserver.UnSubscribe(statusSubscription)
	var lastSendTime time.Time
	for {
		s.serviceAccess.RLock()
		started := s.serviceStatus.Status == ServiceStatus_STARTED
		s.serviceAccess.RUnlock()
		var list OutboundList
		if started {
			// The same builder GetOutbounds uses, so the stream and the unary
			// snapshot cannot disagree about the same instance.
			list = *s.readOutbounds()
		}
		err = server.Send(&list)
		if err != nil {
			return err
		}
		lastSendTime = time.Now()
		select {
		case <-subscription:
		case <-statusSubscription:
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-done:
			return nil
		case <-statusDone:
			return nil
		}
		throttleDelay := urlTestPushMinInterval - time.Since(lastSendTime)
		if throttleDelay <= 0 {
			continue
		}
		throttleTimer := time.NewTimer(throttleDelay)
		select {
		case <-throttleTimer.C:
		case <-s.ctx.Done():
			throttleTimer.Stop()
			return s.ctx.Err()
		case <-server.Context().Done():
			throttleTimer.Stop()
			return server.Context().Err()
		case <-done:
			throttleTimer.Stop()
			return nil
		case <-statusDone:
			throttleTimer.Stop()
			return nil
		}
		select {
		case <-subscription:
		default:
		}
		select {
		case <-statusSubscription:
		default:
		}
	}
}

func resolveOutbound(instance *Instance, tag string) (adapter.Outbound, error) {
	if tag == "" {
		return instance.outboundManager.Default(), nil
	}
	outbound, loaded := instance.outboundManager.Outbound(tag)
	if !loaded {
		return nil, status.Error(codes.NotFound, "outbound not found: "+tag)
	}
	return outbound, nil
}

func resolveTailscaleEndpoint(instance *Instance, tag string) (adapter.Endpoint, error) {
	endpointManager := service.FromContext[adapter.EndpointManager](instance.ctx)
	endpoint, loaded := endpointManager.Get(tag)
	if !loaded {
		return nil, status.Error(codes.NotFound, "endpoint not found: "+tag)
	}
	if endpoint.Type() != C.TypeTailscale {
		return nil, status.Error(codes.InvalidArgument, "endpoint is not Tailscale: "+tag)
	}
	return endpoint, nil
}

func NewNetworkQualityTestProgress(progress networkquality.Progress) *NetworkQualityTestProgress {
	return &NetworkQualityTestProgress{
		Phase:                    int32(progress.Phase),
		DownloadCapacity:         progress.DownloadCapacity,
		UploadCapacity:           progress.UploadCapacity,
		DownloadRPM:              progress.DownloadRPM,
		UploadRPM:                progress.UploadRPM,
		IdleLatencyMs:            progress.IdleLatencyMs,
		ElapsedMs:                progress.ElapsedMs,
		DownloadCapacityAccuracy: int32(progress.DownloadCapacityAccuracy),
		UploadCapacityAccuracy:   int32(progress.UploadCapacityAccuracy),
		DownloadRPMAccuracy:      int32(progress.DownloadRPMAccuracy),
		UploadRPMAccuracy:        int32(progress.UploadRPMAccuracy),
	}
}

func NewNetworkQualityTestResult(result *networkquality.Result) *NetworkQualityTestProgress {
	return &NetworkQualityTestProgress{
		Phase:                    int32(networkquality.PhaseDone),
		DownloadCapacity:         result.DownloadCapacity,
		UploadCapacity:           result.UploadCapacity,
		DownloadRPM:              result.DownloadRPM,
		UploadRPM:                result.UploadRPM,
		IdleLatencyMs:            result.IdleLatencyMs,
		IsFinal:                  true,
		DownloadCapacityAccuracy: int32(result.DownloadCapacityAccuracy),
		UploadCapacityAccuracy:   int32(result.UploadCapacityAccuracy),
		DownloadRPMAccuracy:      int32(result.DownloadRPMAccuracy),
		UploadRPMAccuracy:        int32(result.UploadRPMAccuracy),
	}
}

func NewSTUNTestProgress(progress stun.Progress) *STUNTestProgress {
	return &STUNTestProgress{
		Phase:        int32(progress.Phase),
		ExternalAddr: progress.ExternalAddr,
		LatencyMs:    progress.LatencyMs,
		NatMapping:   int32(progress.NATMapping),
		NatFiltering: int32(progress.NATFiltering),
	}
}

func NewSTUNTestResult(result *stun.Result) *STUNTestProgress {
	return &STUNTestProgress{
		Phase:            int32(stun.PhaseDone),
		ExternalAddr:     result.ExternalAddr,
		LatencyMs:        result.LatencyMs,
		NatMapping:       int32(result.NATMapping),
		NatFiltering:     int32(result.NATFiltering),
		IsFinal:          true,
		NatTypeSupported: result.NATTypeSupported,
	}
}

func resolveEndpoint[T adapter.Endpoint](instance *Instance, tag string, endpointType string, endpointName string) (T, error) {
	var zero T
	endpointManager := service.FromContext[adapter.EndpointManager](instance.ctx)
	endpoint, loaded := endpointManager.Get(tag)
	if !loaded {
		return zero, status.Error(codes.NotFound, "endpoint not found: "+tag)
	}
	if endpoint.Type() != endpointType {
		return zero, status.Error(codes.InvalidArgument, "endpoint is not "+endpointName+": "+tag)
	}
	return endpoint.(T), nil
}

type endpointStatusProvider interface {
	adapter.Endpoint
	StatusUpdated() <-chan struct{}
}

func subscribeEndpointStatus[T endpointStatusProvider](ctx context.Context, startedService *StartedService, endpointType string, send func([]T) error) error {
	return startedService.followInstance(ctx, func(runCtx context.Context, instance *Instance) error {
		var endpoints []T
		if instance != nil {
			for _, endpoint := range instance.endpointManager.Endpoints() {
				if endpoint.Type() == endpointType {
					endpoints = append(endpoints, endpoint.(T))
				}
			}
		}
		updated := make(chan struct{}, 1)
		updated <- struct{}{}
		for _, endpoint := range endpoints {
			go func(provider T) {
				for {
					statusUpdated := provider.StatusUpdated()
					select {
					case updated <- struct{}{}:
					default:
					}
					select {
					case <-statusUpdated:
					case <-runCtx.Done():
						return
					}
				}
			}(endpoint)
		}

		for {
			select {
			case <-updated:
			case <-runCtx.Done():
				return nil
			}
			err := send(endpoints)
			if err != nil {
				return err
			}
		}
	})
}

type taggedStatusSource[T any] struct {
	tag       string
	subscribe func(ctx context.Context, listener func(T))
}

func streamTaggedStatus[T any](ctx context.Context, sources []taggedStatusSource[T], send func(statuses map[string]T) error) error {
	type subscription struct {
		tag      string
		latest   chan T
		finished chan struct{}
	}
	var waitGroup sync.WaitGroup
	subscriptions := make([]subscription, 0, len(sources))
	for _, source := range sources {
		current := subscription{
			tag:      source.tag,
			latest:   make(chan T, 1),
			finished: make(chan struct{}),
		}
		subscriptions = append(subscriptions, current)
		waitGroup.Go(func() {
			defer close(current.finished)
			source.subscribe(ctx, func(status T) {
				storeLatestStatus(current.latest, status)
			})
		})
	}

	statuses := make(map[string]T, len(sources))
	for _, current := range subscriptions {
		select {
		case status := <-current.latest:
			statuses[current.tag] = status
		case <-current.finished:
			select {
			case status := <-current.latest:
				statuses[current.tag] = status
			default:
			}
		case <-ctx.Done():
			return nil
		}
	}
	err := send(statuses)
	if err != nil {
		return err
	}

	type taggedStatus struct {
		tag    string
		status T
	}
	updates := make(chan taggedStatus, len(sources))
	for _, current := range subscriptions {
		waitGroup.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case status := <-current.latest:
					select {
					case updates <- taggedStatus{tag: current.tag, status: status}:
					case <-ctx.Done():
						return
					}
				}
			}
		})
	}
	go func() {
		waitGroup.Wait()
		close(updates)
	}()

	for update := range updates {
		statuses[update.tag] = update.status
		err = send(statuses)
		if err != nil {
			return err
		}
	}
	<-ctx.Done()
	return nil
}

func storeLatestStatus[T any](slot chan T, status T) {
	select {
	case slot <- status:
		return
	default:
	}
	select {
	case <-slot:
	default:
	}
	select {
	case slot <- status:
	default:
	}
}

func (s *StartedService) StartNetworkQualityTest(
	request *NetworkQualityTestRequest,
	server grpc.ServerStreamingServer[NetworkQualityTestProgress],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	outbound, err := resolveOutbound(boxService, request.OutboundTag)
	if err != nil {
		return err
	}

	resolvedDialer := dialer.NewResolveDialer(boxService.ctx, outbound, true, "", adapter.DNSQueryOptions{}, 0)
	httpClient := networkquality.NewHTTPClient(resolvedDialer)
	defer httpClient.CloseIdleConnections()

	measurementClientFactory, err := networkquality.NewOptionalHTTP3Factory(resolvedDialer, request.Http3)
	if err != nil {
		return err
	}

	result, nqErr := networkquality.Run(networkquality.Options{
		ConfigURL:            request.ConfigURL,
		HTTPClient:           httpClient,
		NewMeasurementClient: measurementClientFactory,
		Serial:               request.Serial,
		MaxRuntime:           time.Duration(request.MaxRuntimeSeconds) * time.Second,
		Context:              server.Context(),
		OnProgress: func(p networkquality.Progress) {
			_ = server.Send(NewNetworkQualityTestProgress(p))
		},
	})
	if nqErr != nil {
		return server.Send(&NetworkQualityTestProgress{
			IsFinal: true,
			Error:   nqErr.Error(),
		})
	}
	return server.Send(NewNetworkQualityTestResult(result))
}

func (s *StartedService) StartSTUNTest(
	request *STUNTestRequest,
	server grpc.ServerStreamingServer[STUNTestProgress],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	outbound, err := resolveOutbound(boxService, request.OutboundTag)
	if err != nil {
		return err
	}

	resolvedDialer := dialer.NewResolveDialer(boxService.ctx, outbound, true, "", adapter.DNSQueryOptions{}, 0)

	result, stunErr := stun.Run(stun.Options{
		Server:  request.Server,
		Dialer:  resolvedDialer,
		Context: server.Context(),
		OnProgress: func(p stun.Progress) {
			_ = server.Send(NewSTUNTestProgress(p))
		},
	})
	if stunErr != nil {
		return server.Send(&STUNTestProgress{
			IsFinal: true,
			Error:   stunErr.Error(),
		})
	}
	return server.Send(NewSTUNTestResult(result))
}

func (s *StartedService) SubscribeTailscaleStatus(
	_ *emptypb.Empty,
	server grpc.ServerStreamingServer[TailscaleStatusUpdate],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	selectedLocale := locale.FromContext(server.Context())
	return s.followInstance(server.Context(), func(ctx context.Context, instance *Instance) error {
		type tailscaleEndpoint struct {
			tag      string
			provider adapter.TailscaleEndpoint
		}
		var endpoints []tailscaleEndpoint
		if instance != nil {
			for _, endpoint := range instance.endpointManager.Endpoints() {
				if endpoint.Type() != C.TypeTailscale {
					continue
				}
				provider, loaded := endpoint.(adapter.TailscaleEndpoint)
				if !loaded {
					continue
				}
				endpoints = append(endpoints, tailscaleEndpoint{
					tag:      endpoint.Tag(),
					provider: provider,
				})
			}
		}
		sources := common.Map(endpoints, func(endpoint tailscaleEndpoint) taggedStatusSource[*adapter.TailscaleEndpointStatus] {
			return taggedStatusSource[*adapter.TailscaleEndpointStatus]{
				tag: endpoint.tag,
				subscribe: func(subscribeCtx context.Context, listener func(*adapter.TailscaleEndpointStatus)) {
					_ = endpoint.provider.SubscribeTailscaleStatus(subscribeCtx, listener)
				},
			}
		})
		return streamTaggedStatus(ctx, sources, func(statuses map[string]*adapter.TailscaleEndpointStatus) error {
			protoEndpoints := make([]*TailscaleEndpointStatus, 0, len(endpoints))
			for _, endpoint := range endpoints {
				endpointStatus, found := statuses[endpoint.tag]
				if !found {
					continue
				}
				protoEndpoints = append(protoEndpoints, tailscaleEndpointStatusToProto(endpoint.tag, endpointStatus, selectedLocale))
			}
			return server.Send(&TailscaleStatusUpdate{
				Endpoints: protoEndpoints,
			})
		})
	})
}

func tailscaleEndpointStatusToProto(tag string, s *adapter.TailscaleEndpointStatus, selectedLocale *locale.Locale) *TailscaleEndpointStatus {
	userGroups := make([]*TailscaleUserGroup, len(s.UserGroups))
	for i, group := range s.UserGroups {
		peers := make([]*TailscalePeer, len(group.Peers))
		for j, peer := range group.Peers {
			peers[j] = tailscalePeerToProto(peer)
		}
		userGroups[i] = &TailscaleUserGroup{
			UserID:        group.UserID,
			LoginName:     group.LoginName,
			DisplayName:   group.DisplayName,
			ProfilePicURL: group.ProfilePicURL,
			Peers:         peers,
		}
	}
	result := &TailscaleEndpointStatus{
		EndpointTag:        tag,
		BackendState:       s.BackendState,
		StateText:          selectedLocale.TailscaleStateText(s.BackendState),
		AuthURL:            s.AuthURL,
		NetworkName:        s.NetworkName,
		MagicDNSSuffix:     s.MagicDNSSuffix,
		UserGroups:         userGroups,
		KeyAuth:            s.KeyAuth,
		CanShareFiles:      s.CanShareFiles,
		WaitingFileCount:   s.WaitingFileCount,
		ReceivingFileCount: s.ReceivingFileCount,
		UnreadFileCount:    s.UnreadFileCount,
		CertDomains:        s.CertDomains,
	}
	if s.Self != nil {
		result.Self = tailscalePeerToProto(s.Self)
	}
	if s.ExitNode != nil {
		result.ExitNode = tailscalePeerToProto(s.ExitNode)
	}
	return result
}

func tailscalePeerToProto(peer *adapter.TailscalePeer) *TailscalePeer {
	return &TailscalePeer{
		StableID:        peer.StableID,
		HostName:        peer.HostName,
		DnsName:         peer.DNSName,
		Os:              peer.OS,
		TailscaleIPs:    peer.TailscaleIPs,
		SshHostKeys:     peer.SSHHostKeys,
		Online:          peer.Online,
		ExitNode:        peer.ExitNode,
		ExitNodeOption:  peer.ExitNodeOption,
		ShareeNode:      peer.ShareeNode,
		Expired:         peer.Expired,
		Active:          peer.Active,
		CanReceiveFiles: peer.CanReceiveFiles,
		RxBytes:         peer.RxBytes,
		TxBytes:         peer.TxBytes,
		KeyExpiry:       peer.KeyExpiry,
		LastSeen:        peer.LastSeen,
	}
}

func (s *StartedService) StartTailscalePing(
	request *TailscalePingRequest,
	server grpc.ServerStreamingServer[TailscalePingResponse],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	provider, _, err := resolveTailscaleProvider(boxService, request.EndpointTag)
	if err != nil {
		return err
	}

	return provider.StartTailscalePing(server.Context(), request.PeerIP, func(result *adapter.TailscalePingResult) {
		_ = server.Send(&TailscalePingResponse{
			LatencyMs:      result.LatencyMs,
			IsDirect:       result.IsDirect,
			Endpoint:       result.Endpoint,
			PeerRelay:      result.PeerRelay,
			DerpRegionID:   result.DERPRegionID,
			DerpRegionCode: result.DERPRegionCode,
			Error:          result.Error,
		})
	})
}

func (s *StartedService) SetTailscaleExitNode(ctx context.Context, request *SetTailscaleExitNodeRequest) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveTailscaleEndpoint(boxService, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	tsEndpoint, loaded := endpoint.(adapter.TailscaleEndpoint)
	if !loaded {
		return nil, status.Error(codes.FailedPrecondition, "endpoint does not support tailscale")
	}
	err = tsEndpoint.SetTailscaleExitNode(ctx, request.StableID)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) TailscaleLogout(ctx context.Context, request *TailscaleLogoutRequest) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveTailscaleEndpoint(boxService, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	tsEndpoint, loaded := endpoint.(adapter.TailscaleEndpoint)
	if !loaded {
		return nil, status.Error(codes.FailedPrecondition, "endpoint does not support tailscale")
	}
	err = tsEndpoint.Logout(ctx)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) TailscaleReauthenticate(ctx context.Context, request *TailscaleReauthenticateRequest) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveTailscaleEndpoint(boxService, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	tsEndpoint, loaded := endpoint.(adapter.TailscaleEndpoint)
	if !loaded {
		return nil, status.Error(codes.FailedPrecondition, "endpoint does not support tailscale")
	}
	err = tsEndpoint.Reauthenticate(ctx)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) GetTailscaleCertificate(ctx context.Context, request *TailscaleCertificateRequest) (*TailscaleCertificate, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveTailscaleEndpoint(boxService, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	tsEndpoint, loaded := endpoint.(adapter.TailscaleEndpoint)
	if !loaded {
		return nil, status.Error(codes.FailedPrecondition, "endpoint does not support tailscale")
	}
	certificatePEM, privateKeyPEM, err := tsEndpoint.GetTailscaleCertificate(ctx, request.Domain, time.Duration(request.MinValiditySeconds)*time.Second)
	if err != nil {
		return nil, err
	}
	return &TailscaleCertificate{
		CertificatePEM: certificatePEM,
		PrivateKeyPEM:  privateKeyPEM,
	}, nil
}

func (s *StartedService) SubscribeOpenConnectStatus(
	_ *emptypb.Empty,
	server grpc.ServerStreamingServer[OpenConnectStatusUpdate],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	selectedLocale := locale.FromContext(server.Context())
	return subscribeEndpointStatus(server.Context(), s, C.TypeOpenConnect, func(endpoints []adapter.OpenConnectEndpoint) error {
		return server.Send(&OpenConnectStatusUpdate{
			Endpoints: common.Map(endpoints, func(endpoint adapter.OpenConnectEndpoint) *OpenConnectEndpointStatus {
				return openConnectEndpointStatusToProto(endpoint.Tag(), endpoint.OpenConnectStatus(), selectedLocale)
			}),
		})
	})
}

func openConnectEndpointStatusToProto(tag string, endpointStatus adapter.OpenConnectStatus, selectedLocale *locale.Locale) *OpenConnectEndpointStatus {
	result := &OpenConnectEndpointStatus{
		EndpointTag: tag,
		State:       endpointStatus.State,
		StateText:   selectedLocale.VPNStateText(endpointStatus.State),
		Error:       endpointStatus.Error,
		TunnelInfo:  openConnectTunnelInfoToProto(endpointStatus.TunnelInfo),
	}
	if endpointStatus.AuthChallenge != nil {
		challenge := &OpenConnectAuthChallenge{
			Id:      endpointStatus.AuthChallenge.ID,
			Banner:  endpointStatus.AuthChallenge.Banner,
			Message: endpointStatus.AuthChallenge.Message,
			Error:   endpointStatus.AuthChallenge.Error,
		}
		if endpointStatus.AuthChallenge.Form != nil {
			challenge.Challenge = &OpenConnectAuthChallenge_Form{Form: &OpenConnectAuthForm{
				Fields: common.Map(endpointStatus.AuthChallenge.Form.Fields, func(field adapter.OpenConnectAuthFormField) *OpenConnectAuthFormField {
					return &OpenConnectAuthFormField{
						SubmissionKey: field.SubmissionKey,
						Name:          field.Name,
						Label:         field.Label,
						Kind:          field.Kind,
						Value:         field.Value,
						Options: common.Map(field.Options, func(option adapter.OpenConnectAuthFormChoice) *OpenConnectAuthFormChoice {
							return &OpenConnectAuthFormChoice{
								Value: option.Value,
								Label: option.Label,
							}
						}),
					}
				}),
			}}
		}
		if endpointStatus.AuthChallenge.Browser != nil {
			challenge.Challenge = &OpenConnectAuthChallenge_Browser{Browser: &OpenConnectBrowserRequest{
				Url:                 endpointStatus.AuthChallenge.Browser.URL,
				FinalURL:            endpointStatus.AuthChallenge.Browser.FinalURL,
				CookieNames:         endpointStatus.AuthChallenge.Browser.CookieNames,
				EarlyCookieNames:    endpointStatus.AuthChallenge.Browser.EarlyCookieNames,
				HeaderNames:         endpointStatus.AuthChallenge.Browser.HeaderNames,
				CallbackURLPrefixes: endpointStatus.AuthChallenge.Browser.CallbackURLPrefixes,
				CacheID:             endpointStatus.AuthChallenge.Browser.CacheID,
			}}
		}
		result.AuthChallenge = challenge
	}
	return result
}

func (s *StartedService) SubmitOpenConnectAuthResponse(ctx context.Context, request *OpenConnectAuthResponseSubmission) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveEndpoint[adapter.OpenConnectEndpoint](boxService, request.EndpointTag, C.TypeOpenConnect, "OpenConnect client")
	if err != nil {
		return nil, err
	}
	var authResponse adapter.OpenConnectAuthResponse
	form := request.GetForm()
	if form != nil {
		authResponse.Form = &adapter.OpenConnectAuthFormResponse{Values: form.Values}
	}
	browser := request.GetBrowser()
	if browser != nil {
		authResponse.Browser = &adapter.OpenConnectBrowserResult{
			FinalURL: browser.FinalURL,
			Cookies: common.Map(browser.Cookies, func(cookie *OpenConnectBrowserCookie) adapter.OpenConnectBrowserCookie {
				return adapter.OpenConnectBrowserCookie{Name: cookie.Name, Value: cookie.Value}
			}),
			Headers: common.Map(browser.Headers, func(header *OpenConnectBrowserHeader) adapter.OpenConnectBrowserHeader {
				return adapter.OpenConnectBrowserHeader{Name: header.Name, Values: header.Values}
			}),
		}
	}
	err = endpoint.CompleteAuthChallenge(request.ChallengeID, authResponse)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) CancelOpenConnectAuthChallenge(ctx context.Context, request *OpenConnectAuthChallengeCancel) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveEndpoint[adapter.OpenConnectEndpoint](boxService, request.EndpointTag, C.TypeOpenConnect, "OpenConnect client")
	if err != nil {
		return nil, err
	}
	err = endpoint.CancelAuthChallenge(request.ChallengeID)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) SubscribeOpenVPNStatus(
	_ *emptypb.Empty,
	server grpc.ServerStreamingServer[OpenVPNStatusUpdate],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	selectedLocale := locale.FromContext(server.Context())
	return subscribeEndpointStatus(server.Context(), s, C.TypeOpenVPNClient, func(endpoints []adapter.OpenVPNEndpoint) error {
		return server.Send(&OpenVPNStatusUpdate{
			Endpoints: common.Map(endpoints, func(endpoint adapter.OpenVPNEndpoint) *OpenVPNEndpointStatus {
				return openVPNEndpointStatusToProto(endpoint.Tag(), endpoint.OpenVPNStatus(), selectedLocale)
			}),
		})
	})
}

func openVPNEndpointStatusToProto(tag string, endpointStatus adapter.OpenVPNStatus, selectedLocale *locale.Locale) *OpenVPNEndpointStatus {
	result := &OpenVPNEndpointStatus{
		EndpointTag: tag,
		State:       endpointStatus.State,
		StateText:   selectedLocale.VPNStateText(endpointStatus.State),
		Error:       endpointStatus.Error,
		TunnelInfo:  openVPNTunnelInfoToProto(endpointStatus.TunnelInfo),
	}
	if endpointStatus.Challenge != nil {
		challenge := &OpenVPNChallenge{
			Id:            endpointStatus.Challenge.ID,
			Kind:          endpointStatus.Challenge.Kind,
			Username:      endpointStatus.Challenge.Username,
			Message:       endpointStatus.Challenge.Message,
			Url:           endpointStatus.Challenge.URL,
			SecretMessage: endpointStatus.Challenge.SecretMessage,
			Echo:          endpointStatus.Challenge.Echo,
			PreviousError: endpointStatus.Challenge.PreviousError,
		}
		if !endpointStatus.Challenge.Deadline.IsZero() {
			challenge.Deadline = endpointStatus.Challenge.Deadline.Unix()
		}
		result.Challenge = challenge
	}
	return result
}

func openConnectTunnelInfoToProto(tunnelInfo *adapter.OpenConnectTunnelInfo) *OpenConnectTunnelInfo {
	if tunnelInfo == nil {
		return nil
	}
	result := &OpenConnectTunnelInfo{
		Server:    tunnelInfo.Server,
		Flavor:    tunnelInfo.Flavor,
		Transport: tunnelInfo.Transport,
		Mtu:       tunnelInfo.MTU,
	}
	if !tunnelInfo.ConnectedSince.IsZero() {
		result.ConnectedSince = tunnelInfo.ConnectedSince.Unix()
	}
	result.Ipv4 = common.Map(tunnelInfo.IPv4, netip.Prefix.String)
	result.Ipv6 = common.Map(tunnelInfo.IPv6, netip.Prefix.String)
	result.Dns = common.Map(tunnelInfo.DNS, netip.Addr.String)
	return result
}

func openVPNTunnelInfoToProto(tunnelInfo *adapter.OpenVPNTunnelInfo) *OpenVPNTunnelInfo {
	if tunnelInfo == nil {
		return nil
	}
	result := &OpenVPNTunnelInfo{
		Server:  tunnelInfo.Server,
		Network: tunnelInfo.Network,
		Cipher:  tunnelInfo.Cipher,
		Mtu:     tunnelInfo.MTU,
	}
	if !tunnelInfo.ConnectedSince.IsZero() {
		result.ConnectedSince = tunnelInfo.ConnectedSince.Unix()
	}
	result.Ipv4 = common.Map(tunnelInfo.IPv4, netip.Prefix.String)
	result.Ipv6 = common.Map(tunnelInfo.IPv6, netip.Prefix.String)
	result.Dns = common.Map(tunnelInfo.DNS, netip.Addr.String)
	return result
}

func (s *StartedService) SubmitOpenVPNChallengeResponse(ctx context.Context, request *OpenVPNChallengeSubmission) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveEndpoint[adapter.OpenVPNEndpoint](boxService, request.EndpointTag, C.TypeOpenVPNClient, "OpenVPN client")
	if err != nil {
		return nil, err
	}
	err = endpoint.CompleteChallenge(request.ChallengeID, adapter.OpenVPNChallengeResponse{
		Username: request.Username,
		Password: request.Password,
		Secret:   request.Secret,
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) CancelOpenVPNChallenge(ctx context.Context, request *OpenVPNChallengeCancel) (*emptypb.Empty, error) {
	err := s.waitForStarted(ctx)
	if err != nil {
		return nil, err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, err := resolveEndpoint[adapter.OpenVPNEndpoint](boxService, request.EndpointTag, C.TypeOpenVPNClient, "OpenVPN client")
	if err != nil {
		return nil, err
	}
	err = endpoint.CancelChallenge(request.ChallengeID)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) SubscribeIKEv2Status(
	_ *emptypb.Empty,
	server grpc.ServerStreamingServer[IKEv2StatusUpdate],
) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	selectedLocale := locale.FromContext(server.Context())
	return subscribeEndpointStatus(server.Context(), s, C.TypeIKEv2Client, func(endpoints []adapter.IKEv2Endpoint) error {
		return server.Send(&IKEv2StatusUpdate{
			Endpoints: common.Map(endpoints, func(endpoint adapter.IKEv2Endpoint) *IKEv2EndpointStatus {
				endpointStatus := endpoint.IKEv2Status()
				return &IKEv2EndpointStatus{
					EndpointTag: endpoint.Tag(),
					State:       endpointStatus.State,
					StateText:   selectedLocale.VPNStateText(endpointStatus.State),
					Error:       endpointStatus.Error,
					LastError:   endpointStatus.LastError,
					TunnelInfo:  ikev2TunnelInfoToProto(endpointStatus.TunnelInfo),
				}
			}),
		})
	})
}

func ikev2TunnelInfoToProto(tunnelInfo *adapter.IKEv2TunnelInfo) *IKEv2TunnelInfo {
	if tunnelInfo == nil {
		return nil
	}
	result := &IKEv2TunnelInfo{
		Server:    tunnelInfo.Server,
		Transport: tunnelInfo.Transport,
		Mtu:       tunnelInfo.MTU,
	}
	if tunnelInfo.LocalAddress.IsValid() {
		result.LocalAddress = tunnelInfo.LocalAddress.String()
	}
	if tunnelInfo.RemoteAddress.IsValid() {
		result.RemoteAddress = tunnelInfo.RemoteAddress.String()
	}
	if !tunnelInfo.ConnectedSince.IsZero() {
		result.ConnectedSince = tunnelInfo.ConnectedSince.Unix()
	}
	result.Ipv4 = common.Map(tunnelInfo.IPv4, netip.Prefix.String)
	result.Ipv6 = common.Map(tunnelInfo.IPv6, netip.Prefix.String)
	result.Dns = common.Map(tunnelInfo.DNS, netip.Addr.String)
	return result
}

func (s *StartedService) SendNotification(notification *adapter.Notification) error {
	s.notificationSubscriber.Emit(&NotificationEvent{
		Event: &NotificationEvent_Send{
			Send: &Notification{
				Identifier: notification.Identifier,
				TypeName:   notification.TypeName,
				TypeID:     notification.TypeID,
				Title:      notification.Title,
				Subtitle:   notification.Subtitle,
				Body:       notification.Body,
				OpenURL:    notification.OpenURL,
			},
		},
	})
	return nil
}

func (s *StartedService) CancelNotification(identifier string, typeID int32) error {
	s.notificationSubscriber.Emit(&NotificationEvent{
		Event: &NotificationEvent_Cancel{
			Cancel: &NotificationCancel{
				Identifier: identifier,
				TypeID:     typeID,
			},
		},
	})
	return nil
}

func (s *StartedService) SubscribeNotifications(empty *emptypb.Empty, server grpc.ServerStreamingServer[NotificationEvent]) error {
	subscription, done, err := s.notificationObserver.Subscribe()
	if err != nil {
		return err
	}
	defer s.notificationObserver.UnSubscribe(subscription)
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-done:
			return nil
		case event := <-subscription:
			err = server.Send(event)
			if err != nil {
				return err
			}
		}
	}
}

func (s *StartedService) mustEmbedUnimplementedStartedServiceServer() {
}

func (s *StartedService) WriteMessage(level log.Level, message string) {
	item := &log.Entry{Level: level, Message: message}
	s.logAccess.Lock()
	s.logLines.push(item)
	s.logAccess.Unlock()
	s.logSubscriber.Emit(item)
	if s.debug {
		s.handler.WriteDebugMessage(message)
	}
}

func (s *StartedService) SavedLog() []*log.Entry {
	s.logAccess.RLock()
	defer s.logAccess.RUnlock()
	return s.logLines.array()
}

func (s *StartedService) Instance() *Instance {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	return s.instance
}

// readOutbounds builds the OutboundList shared by SubscribeOutbounds and
// GetOutbounds.
//
// The caller holds at least a read lock on serviceAccess, so instance is stable for
// the duration of the build.
func (s *StartedService) readOutbounds() *OutboundList {
	boxService := s.instance
	historyStorage := boxService.urlTestHistoryStorage
	var list OutboundList
	appendItem := func(detour adapter.Outbound) {
		item := &GroupItem{
			Tag:  detour.Tag(),
			Type: detour.Type(),
		}
		if result, loaded := historyStorage.LoadDisplayResult(group.RealTag(detour, N.NetworkTCP)); loaded {
			// Terminal display state first: delay 0 with a completion time is a failed probe, which
			// the success-only history below cannot represent.
			item.UrlTestTime = result.CompletedAt.Unix()
			item.UrlTestDelay = int32(result.Delay)
		} else if history := historyStorage.LoadURLTestHistory(group.RealTag(detour, N.NetworkTCP)); history != nil {
			item.UrlTestTime = history.Time.Unix()
			item.UrlTestDelay = int32(history.Delay)
		}
		// NOTE: the reference fills EndpointState/IdleSinceSeconds here from
		// adapter.IdleStateReporter (WG/AWG suspend, SPEC 097/106). This fork has no
		// such adapter interface and no idle-suspend subsystem, so the fields are
		// left at their zero values rather than ported along with a feature that does
		// not exist here. The proto fields are absent for the same reason.
		list.Outbounds = append(list.Outbounds, item)
	}
	for _, outbound := range boxService.outboundManager.Outbounds() {
		appendItem(outbound)
	}
	if endpointManager := service.FromContext[adapter.EndpointManager](boxService.ctx); endpointManager != nil {
		for _, endpoint := range endpointManager.Endpoints() {
			appendItem(endpoint)
		}
	}
	return &list
}

// isGenuineProbeFailure reports whether a failed probe is a fact about the NODE.
//
// The display terminal state must not turn management outcomes into node timeouts: an endpoint that
// refused to wake because it is idle, this process ending the operation, and the caller going away are
// all facts about the core, not about the node. Everything else - a refused connection, a handshake
// that never completed, an HTTP answer that did not match, a target that rejected the probe - is the
// probe failing to complete, which is what the client shows as "timeout".
func isGenuineProbeFailure(err error) bool {
	if err == nil {
		return false
	}
	if adapter.IsResourceSuspended(err) || adapter.IsOwnTeardown(err) || adapter.IsCallerCancellation(err) {
		return false
	}
	return true
}
