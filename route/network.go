package route

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/adapter"
	adapterOutbound "github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/netcap"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/settings"
	"github.com/sagernet/sing-box/common/sourceaddr"
	"github.com/sagernet/sing-box/common/suspendwatch"
	"github.com/sagernet/sing-box/common/taskmonitor"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/winpowrprof"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"golang.org/x/exp/slices"
)

var (
	_ adapter.NetworkManager                     = (*NetworkManager)(nil)
	_ adapter.IdlePoolReleaser                   = (*NetworkManager)(nil)
	_ adapter.NetworkResetCounter                = (*NetworkManager)(nil)
	_ adapter.NetworkTransitionState             = (*NetworkManager)(nil)
	_ adapter.NetworkTransitionSnapshotter       = (*NetworkManager)(nil)
	_ adapter.NetworkFamilyCapabilitySnapshotter = (*NetworkManager)(nil)
	_ adapter.IPv6EntryPresentmentReader         = (*NetworkManager)(nil)
	_ adapter.CacheMemoryReleaser                = (*NetworkManager)(nil)
)

type NetworkManager struct {
	ctx    context.Context
	logger logger.ContextLogger
	router adapter.Router
	// interfaceFinder is the finder this manager reads interfaces from.
	//
	// It is typed as networkInterfaceFinder rather than *control.DefaultInterfaceFinder because a TEST
	// has to be able to supply one: on Darwin the platform path calls Update() and then enriches its
	// list through ByIndex, so with the default finder a test's fixture is replaced by the RUNNER's own
	// interfaces and the capability is computed from the host. See test_interface_finder_test.go.
	//
	// The interface is the narrow set this file actually calls, and it exists rather than
	// control.InterfaceFinder because the platform path needs UpdateInterfaces, which that interface
	// does not expose. *control.DefaultInterfaceFinder satisfies this one unchanged.
	interfaceFinder networkInterfaceFinder
	// interfaceRefreshError, when set, makes the next interface refresh report this error instead of
	// enumerating.
	//
	// It exists for one assertion: that a failed refresh does not promote the previous observation to a
	// new network generation's verdict. A real finder on a real machine cannot be made to fail on
	// request, and the failure has to be injectable on BOTH branches - the non-platform refresh and the
	// Darwin platform refresh - because the ordering rule they share is the thing under test.
	//
	// Nil in production, where it costs one predictable branch on a path that runs on network events
	// rather than per connection.
	interfaceRefreshError error
	// routeObservation, when set, replaces the platform's route-table read for the global IPv6 egress
	// term.
	//
	// It exists because the state under test is the ABSENCE of a route, and a developer's machine
	// cannot be put into that state on request - unlike the interface list, where a fixture simply
	// supplies the interfaces it wants. Without this the route-evidence path would have no test at all
	// on the only platform where it is the sole defence, which is the platform whose bug this fixes.
	//
	// Nil in production, where it costs one predictable branch per network event.
	// entryDeliveryRemovesIPv6, when set, replaces the platform deliverability answer for the entry
	// presentment.
	//
	// It exists because the answer is a property of the CLIENT's tunnel settings code - Darwin's
	// Network Extension client builds NEIPv6Settings unconditionally from the options - and a build
	// tag cannot express "which client version is installed". Nil in production, where the answer is
	// fixed per platform; a test sets it to drive both platforms on one runner.
	entryDeliveryRemovesIPv6 func() bool
	routeObservation         func() netcap.RouteObservation
	networkInterfaces        common.TypedValue[[]adapter.NetworkInterface]
	sourceAddresses          sourceaddr.Table
	autoDetectInterface      bool
	defaultOptions           adapter.NetworkOptions
	// autoRedirectOutputMark is the routing mark sing-box puts on its own egress while a TUN redirects
	// traffic, claimed once by the inbound that owns the redirect and read on every dial.
	//
	// The claim is recorded separately from the value instead of being read out of it. The guard used
	// to be "the field is non-zero", which makes a claim of zero indistinguishable from no claim at
	// all: a second auto-redirect inbound was then admitted on top of the first, and the mark the
	// first one's routing depends on was overwritten by whatever the second one asked for.
	//
	// It is read on the dial path, so it is atomic: the read has to be valid on its own rather than
	// valid because of where in the lifecycle the writer happens to run, and a claim taken while
	// another box in the same process dials must not be a race for the detector to find.
	autoRedirectMarkAccess  sync.Mutex
	autoRedirectMarkClaimed bool
	autoRedirectOutputMark  atomic.Uint32
	bridgeInterfaceAccess   sync.Mutex
	bridgeInterfaces        []string
	// hostPort is the tun stack as a routed port. It is published once when the stack starts and
	// read on the flow-judging path, so the read is a plain atomic load: a nil here means "no
	// routed port", which is the pre-existing behaviour.
	hostPortAccess sync.Mutex
	hostPort       tun.RoutedPort
	networkMonitor tun.NetworkUpdateMonitor
	// networkMonitorElement is the network monitor's registration ticket.
	//
	// The network callback is registered at construction, but construction is not the owner of the
	// monitor: Start is. Without keeping the element, teardown could not give the callback back, and
	// the monitor outlives the manager - every later route change reached a NetworkManager that had
	// already been torn down, and postUpdateNetworkEnvironment recomputed the environment and called
	// FlushSystemDNSCache on it. See the unregister cleanup in Start and the `closed` guard in
	// postUpdateNetworkEnvironment.
	networkMonitorElement *list.Element[tun.NetworkUpdateCallback]
	interfaceMonitor      tun.DefaultInterfaceMonitor
	packageManager        tun.PackageManager
	powerListener         winpowrprof.EventListener
	// suspendWatcher is the macOS resume detector.
	//
	// Windows has a real power listener; Apple has the NetworkExtension sleep()/wake() pair in the
	// client. A headless macOS process has neither, so a machine that slept would keep every socket
	// it held and never run the one thing that reclaims them. The watcher is that missing signal:
	// it compares the wall clock against the monotonic one, which stops while the machine sleeps.
	//
	// Nil everywhere except macOS. Stopped by the scope cleanup registered with it.
	suspendWatcher    *suspendwatch.Watcher
	pauseManager      pause.Manager
	platformInterface adapter.PlatformInterface
	connectionManager adapter.ConnectionManager
	endpoint          adapter.EndpointManager
	inbound           adapter.InboundManager
	outbound          adapter.OutboundManager
	// networkPausedSince is when the device was last seen without a default interface, in Unix
	// nanoseconds, or 0 while it has one. See networkIsConfirmedOffline.
	networkPausedSince atomic.Int64
	// System-resume episode bookkeeping. See SystemResumed.
	//
	// The resume reports come from two sources - the NetworkExtension wake and the macOS suspend
	// watchdog - and they can observe the same physical resume. A wall-clock window cannot tell a
	// duplicate from a second, genuinely independent sleep: two lid closes inside the window would
	// have the second resume swallowed. So the dedup is by EPISODE, not by time: the platform sleep
	// edge numbers its episode, and the two reports for that sleep carry the same number. A second
	// sleep gets a new number even if it happens one second later.
	//
	// systemSleepSeen distinguishes "the platform announced a sleep and we have its episode" from
	// "the watchdog saw a divergence but the platform said nothing" (the headless client). In the
	// second case every watchdog detection is a new episode, numbered by systemFallbackEpisode.
	systemResumeAccess       sync.Mutex
	systemSleepEpisode       uint64
	systemSleepStartedAt     time.Time
	systemSleepSeen          bool
	systemFallbackEpisode    uint64
	lastSystemResumeEpisode  uint64
	lastSystemResumePlatform bool
	needWIFIState            bool
	wifiMonitor              settings.WIFIMonitor
	wifiState                adapter.WIFIState
	networkEnvironment       uint64
	gatewayMACAddresses      []string
	stateAccess              sync.RWMutex
	environmentUpdateAccess  sync.Mutex
	// startedCtx is the run's context, published ATOMICALLY.
	//
	// # Why it is not a plain field
	//
	// It is written once, by Start, on the goroutine running the start sequence - and it is read by
	// threads this process does not own. The interface monitor's callback runs on sing-tun's own
	// goroutine (on Windows, the winipcfg interface-change handler's thread) and reaches
	// environmentTransitionApplies, which reads this field; the monitor is started in the SAME
	// Start call, earlier in the same switch, so an interface event delivered in that window reads a
	// field the start goroutine is concurrently writing. That is a data race, and it is not
	// theoretical: the Phase-3 race sweep caught it.
	//
	//	WARNING: DATA RACE
	//	  Write at route/network.go:391        r.startedCtx = scope.Context()   <- start goroutine
	//	  Read  at route/network_environment.go:423   if r.startedContext() == nil  <- monitor thread
	//
	// The write was guarded by interfaceUpdateAccess, which the reading path does not take and must
	// not: it is the monitor's callback, and taking that lock there would put every platform
	// interface event behind every interface update.
	//
	// # Why atomic instead of acquiring a lock at the read sites
	//
	// The field is written once and read on every interface event and route change. An atomic load
	// is the cheapest correct publication, and it keeps the read side lock-free - which is the
	// property the comment above about `stateAccess` is protecting: the transition and update paths
	// must not be forced to take a lock to ask a lifecycle question.
	//
	// The invariant this makes explicit: the context is PUBLISHED before anything that can read it
	// is started, and it is never un-published (teardown cancels it rather than clearing it). See
	// close.go's use of `closed` for the flag that does get set at teardown.
	startedCtx atomic.Pointer[context.Context]
	// closed is set by the scope cleanup that gives the interface monitor its callback back, and is
	// checked by every handler the platform can still reach afterwards.
	//
	// # Why `startedCtx != nil` is not enough
	//
	// The monitor's `UnregisterCallback` is not a delivery barrier: sing-tun's
	// `defaultInterfaceMonitor.emit` snapshots its callback list under its own lock, RELEASES that
	// lock, and only then invokes each callback (monitor_shared.go:139-146). A notification already
	// in that window therefore still reaches this manager after the unregister returned - and
	// `Close` does not stop the monitor's `checkUpdateTimer`, a `time.AfterFunc` armed by
	// `delayCheckUpdate`, so the emit can happen after the monitor was closed as well.
	//
	// `startedCtx` cannot stand in for this flag: it is never nil once set, and it is CANCELLED at
	// teardown rather than cleared, so the old check passed for a dead manager.
	closed atomic.Bool
	// interfaceUpdateAccess serialises the interface-update handlers against teardown.
	interfaceUpdateAccess sync.Mutex
	interfaceUpdateCancel context.CancelFunc
	networkResetPending   bool
	// networkResetPendingToken is the transition the pending notification owns.
	//
	// The notification claims when it is DELIVERED, not when its update goroutine finally reaches the
	// reset lock. Between those two points the lock may be held by another reset, and if this event
	// did not move the environment fingerprint nothing else would claim - so the network would report
	// settled while a reset it has already been told to perform is pending, and a dial or a query in
	// that interval would be accepted against transports that are about to be reset.
	//
	// A repeat notification for the same logical event COALESCES onto the token already held, rather
	// than claiming again: each notification would otherwise advance the epoch, turning a burst of
	// interface callbacks into a reset storm.
	networkResetPendingToken transitionToken
	// networkResetPendingHard records that the pending transition is the RECOVERY from a gap that had
	// already held for HardTransitionConfirm.
	//
	// The classification cannot be re-derived when the reset body runs: dispatchInterfaceUpdateLocked
	// wakes the network first, and NetworkWake is exactly what clears IsNetworkPaused - so the body
	// always observes a live network and a confirmed outage would be laundered into a medium
	// transition by the wake that ended it. Capturing the fact at the recovery edge, under the same
	// lock the consumer reads it with, is what lets a real outage reclaim destructively while a short
	// handover gap still drains.
	networkResetPendingHard bool
	// lastDefaultInterfaceName, lastDefaultInterfaceIndex and lastDefaultInterfaceKnown remember the
	// default interface the manager last published.
	//
	// They exist to classify a handover on WHAT MOVED, not only on how long the gap lasted. A
	// Wi-Fi-to-cellular move is a different interface, and the source address of every socket on the
	// old one is gone the moment it happens - a fact that does not become true only after
	// HardTransitionConfirm. A same-interface report (a new gateway, a new SSID, a DHCP renewal)
	// keeps the duration rule, because the address may have survived.
	//
	// Guarded by interfaceUpdateAccess: notifyInterfaceUpdate is the only writer, and it already
	// holds the lock for the pending-transition state it classifies.
	lastDefaultInterfaceName  string
	lastDefaultInterfaceIndex int
	lastDefaultInterfaceKnown bool
	resetRunAccess            sync.Mutex
	// listenerPhases holds the join of every network-change listener phase whose listeners have not
	// all returned yet: a channel that is closed when the last of them returns, removed from the set
	// at that same moment.
	//
	// A SET, not one slot. The phase body stops WAITING at networkChangeListenerBudget, which bounds
	// the transition but not the goroutine: a listener that ignores its context keeps running
	// against transports the scope is about to close. Those leftovers OUTLIVE their phase, and the
	// next network change starts a new phase while they are still running - the phase BODIES are
	// serialised by resetRunAccess, the leftovers are not. With one done slot the later phase
	// overwrote the earlier phase's join, and its completion cleared the shared in-flight flag, so
	// teardown read "nothing in flight" and returned with the earlier listener still running
	// (g4-llx/NEW-L-01). Every phase is kept here until its OWN listeners return, and
	// awaitNetworkChangeListeners joins all of them under one teardown deadline.
	listenerPhaseAccess sync.Mutex
	listenerPhases      map[chan struct{}]struct{}
	// memoryReclaimAccess serialises the memory reclaim entry points against each other.
	//
	// # Why TrimMemory and ReleaseMemory need a gate of their own
	//
	// They walk the same pools. TrimMemory closes idle connections on every outbound, endpoint and
	// DNS transport; ReleaseMemory resets the network (which drains/retires the same resources) and
	// then closes idle connections again. Before this gate, a platform RUNNING_LOW trim and a
	// RUNNING_CRITICAL release are dispatched on independent goroutines, and nothing kept one pass
	// out of a pool the other was resetting.
	//
	// # What it does not cover, deliberately
	//
	// Network-transition resets (ResetNetwork from an interface event or the control plane) do not
	// take this lock. Making a transition wait behind a trim would delay recovery on the path whose
	// whole purpose is to recover promptly, and a trim only closes resources with no active user
	// traffic. The reclaim entries serialise the two MEMORY passes, which is the pair that can be
	// scheduled concurrently from independent pressure notifications.
	memoryReclaimAccess sync.Mutex
	// networkResetGeneration increases every time a network reset BEGINS - it is advanced as the
	// reset's first statement, so an operation in flight when the reset starts is already stale.
	// Read it as a reset epoch, not as a count of finished resets.
	//
	// It is the epoch a pre-reset network operation is compared against: an operation that began
	// before a reset must not hand a connection to a caller after it, because that connection
	// belongs to the network that has been left.
	networkResetGeneration atomic.Uint64
	// transitionStable reports whether the network is in a settled state. It is cleared by
	// beginTransition and restored by commitTransition, so it is false for exactly the interval in
	// which the new environment is published but the reset body has not finished.
	//
	// # Why the epoch is not sufficient on its own
	//
	// The epoch answers "has a transition started since I captured it", which rejects operations that
	// began BEFORE the transition. It cannot reject an operation that began DURING one: such an
	// operation captures the transition's own epoch, compares equal, and is judged current - while
	// the DNS generation has not advanced and the transport pins still name the old network, so
	// everything it observes belongs to the network being left.
	//
	// This flag is what makes "during" distinguishable from both "before" and "after".
	transitionStable atomic.Bool
	// familyCapability is the local dial path's per-family verdict for the network the manager is
	// currently on. It is published by the same recompute that publishes the environment
	// fingerprint, under stateAccess, so a reader never sees an address-family verdict from one
	// network beside an environment token from another.
	//
	// It is not part of the ownership protocol: it does not advance the epoch, a transition is not
	// required to change it, and nothing refuses a connection because it changed. It answers
	// "would an attempt of this family be wasted right now", which is a fact about the interfaces.
	// The network's identity is still the epoch's business, and the dialer still validates
	// ownership against the epoch at hand-over.
	//
	// It is atomic because it is read on the dial path, where taking stateAccess would put every
	// dial behind every transition.
	familyCapability atomic.Pointer[adapter.NetworkFamilyCapability]
	// entryPresentment is what the application-facing entries present about IPv6: the TUN's
	// effective addressing and, through the same value, whether an application-side AAAA query is
	// answered or refused.
	//
	// # Why a latch and not a live projection
	//
	// The dial verdict above is live because a dial is judged per attempt and can be re-read. An
	// entry cannot: the TUN's addressing is fixed when the interface is opened, and no platform
	// built from this tree offers a cheap in-place update of it. So the value is published ONCE, by
	// this manager's own startup observation, and read back unchanged for the life of the box. A
	// live projection here would let DNS approve AAAA answers for an IPv6 the interface is not
	// carrying.
	//
	// The one later write is a correction by the entry that could not apply the decision - an
	// IPv6-only interface that cannot be reduced without losing its only address - and it describes
	// the interface that is really in use.
	//
	// It is not part of the ownership protocol and it does not move with the network epoch: the
	// decision belongs to the box that applied it, and a later network change does not silently
	// rewrite an interface that is already open.
	//
	// Nil means "no decision was taken", which is every configuration with no IPv6 demand and every
	// test double; the reader answers netcap.PresentIPv6 for it, so the previous behaviour is
	// preserved exactly.
	entryPresentment atomic.Pointer[netcap.IPv6Presentment]
	// entryDemand records whether the configuration has any application-facing surface that can
	// present IPv6 at all. It is set once, by the box, from the assembled typed options before the
	// start sequence runs; false means this manager never observes anything for the entry decision.
	//
	// It is atomic because the two calls are not guaranteed to be on one goroutine: a client may
	// construct the box on its own thread and start it on another, and the publication edge between
	// them (a channel hand-off, a goroutine creation) is the client's, not this field's. An atomic
	// makes the hand-off irrelevant; the read happens once per Start stage and costs nothing.
	entryDemand atomic.Bool
	// entryAllTunReducible records whether EVERY configured TUN can be presented as IPv4 only.
	//
	// The decision the entries share is one value for the whole box, so it may only be "suppress" if
	// every interface it describes can actually be reduced. Deciding per TUN and rolling the value
	// back afterwards is order-dependent and leaves a window in which one interface is stripped and
	// the DNS answer still presents IPv6 (or the reverse). The box therefore pre-checks the typed
	// configuration and this flag makes the answer part of the decision, before anything applies it.
	//
	// It defaults to FALSE, which is the safe direction for a manager nobody configured: no
	// suppression rather than a suppression some interface cannot honour. Atomic for the same
	// hand-off reason as entryDemand.
	entryAllTunReducible atomic.Bool
	// transitionAccess guards the ownership pair (transitionOwner, transitionStable) so that
	// claiming, checking ownership and settling are each a single atomic mutation.
	//
	// It is NEVER held across a reset body: CloseAll, InterfaceUpdated, the DNS reset and
	// transport.Reset are slow and take other locks, and holding this across them would create the
	// deadlocks the transition protocol exists to avoid. Only the ownership words are guarded.
	transitionAccess sync.Mutex
	// transitionOwner is the token of the transition that currently owns the settled state.
	transitionOwner transitionToken
	// interfaceUpdateBeforeLock, when set, runs before updateInterface acquires interfaceUpdateAccess.
	//
	// The decision hook below runs INSIDE that lock, so a test parked there cannot receive a real
	// notification: notifyInterfaceUpdate needs the same lock. This one parks the update earlier, in
	// the state the production notifier actually races against.
	//
	// These are fields rather than package globals so a test cannot leak one into another test's
	// manager, which also makes them safe under t.Parallel. All are nil in production, where each
	// costs one predictable branch.
	interfaceUpdateBeforeLock func()
	// interfaceUpdateDecision, when set, runs between updateInterface's context check and its
	// consumption of networkResetPending.
	interfaceUpdateDecision func()
	// environmentPublished, when set, runs immediately after a recompute publishes a new fingerprint.
	environmentPublished func()
	// familyCapabilityPublished, when set, runs at the instant the local family capability is stored
	// for a transition: after the epoch has been claimed, before stateAccess is released.
	//
	// The two hooks bracket the ordering this matters for. environmentPublished fires while the
	// capability still belongs to the previous network, so a reader there must see a CONSISTENT
	// previous state; this one fires once the capability belongs to the new network, so a reader
	// there must see the new epoch and the unsettled state alongside it. A test that reads the
	// snapshot at both instants covers the whole publish-claim-store sequence rather than the one
	// point a single hook could observe.
	//
	// Nil in production, where it costs one predictable branch.
	familyCapabilityPublished func()
	// beginTransitionHook, when set, runs BETWEEN the two ownership writes in beginTransition.
	//
	// It exists so a test can park the claim midway and observe what a reader that does not hold
	// transitionAccess sees there. Nil in production, where it costs one predictable branch.
	beginTransitionHook func()
	// transitionClaimed, when set, runs AFTER both ownership writes, so a test can join on the claim
	// having happened rather than on an earlier signal that merely precedes it.
	//
	// The distinction is not cosmetic. environmentPublished fires BEFORE the claim - the fingerprint
	// must be written before the transition becomes unstable, or a reader could see the new
	// environment with the old ownership - so a test that waits for it and then reads the epoch is
	// reading a value the claim has not necessarily produced yet.
	transitionClaimed func(transitionToken)
	// runtimeCoordinator publishes each transition to the network-bound resources registered with it.
	// It is optional: a manager built without one simply has no runtime policy, which is what a unit
	// test that constructs a NetworkManager directly wants.
	runtimeCoordinator *runtimecoord.Coordinator
	powerUpdateAccess  sync.Mutex
	powerUpdateCancel  context.CancelFunc
}

// startedContext returns the run's context, or nil before the manager has been started.
//
// It is an atomic load rather than a field read because the interface monitor's callback reaches
// this from sing-tun's own goroutine (on Windows, the winipcfg interface-change handler's thread)
// while the start sequence may still be running. See the field's comment for the exact race the
// Phase-3 sweep reported.
//
// A caller must handle nil: before Start there is no run, and environmentTransitionApplies is the
// gate that turns that into "no transition applies" rather than into a reset against a context that
// does not exist.
func (r *NetworkManager) startedContext() context.Context {
	if published := r.startedCtx.Load(); published != nil {
		return *published
	}
	return nil
}

// publishStartedContext records the run's context. Called once, by Start.
func (r *NetworkManager) publishStartedContext(ctx context.Context) {
	r.startedCtx.Store(&ctx)
}

// networkInterfaceFinder is the interface-contract this manager needs from a finder.
//
// # Why it is a local interface and not control.InterfaceFinder
//
// The platform path needs `UpdateInterfaces`, which `control.InterfaceFinder` deliberately does not
// expose: it is the injection point used to tell the finder what the platform says the interfaces are,
// rather than asking the OS. Widening the upstream interface would force every implementer to carry a
// method that only exists to be told something, so the narrow contract lives here instead, spelled as
// the exact method set this file calls.
//
// `*control.DefaultInterfaceFinder` satisfies it unchanged - the assertion below is what keeps that
// true, so an upstream signature change fails here rather than at some distant call site.
//
// It is what lets a test install a finder whose enumeration is a fixture. Without that, the Darwin
// enrichment step reads the machine's real interfaces and no fixture-based test in this package can
// describe a network the host does not have.
type networkInterfaceFinder interface {
	Update() error
	UpdateInterfaces(interfaces []control.Interface)
	Interfaces() []control.Interface
	ByName(name string) (*control.Interface, error)
	ByIndex(index int) (*control.Interface, error)
	ByAddr(addr netip.Addr) (*control.Interface, error)
	// The callback pair is here because a consumer passes this finder to control.BindToInterfaceFunc,
	// which takes a control.InterfaceFinder. It is part of the contract this file must satisfy rather
	// than something it calls directly.
	RegisterInterfaceUpdateCallback(callback control.InterfaceUpdateCallback) *list.Element[control.InterfaceUpdateCallback]
	UnregisterInterfaceUpdateCallback(element *list.Element[control.InterfaceUpdateCallback])
}

// The real finder must keep satisfying the narrow contract above.
var _ networkInterfaceFinder = (*control.DefaultInterfaceFinder)(nil)

func NewNetworkManager(ctx context.Context, logger logger.ContextLogger, options option.RouteOptions, dnsOptions option.DNSOptions) (*NetworkManager, error) {
	defaultDomainResolver := common.PtrValueOrDefault(options.DefaultDomainResolver)
	if options.AutoDetectInterface && !(C.IsLinux || C.IsDarwin || C.IsWindows) {
		return nil, E.New("`auto_detect_interface` is only supported on Linux, Windows and macOS")
	} else if options.OverrideAndroidVPN && !C.IsAndroid {
		return nil, E.New("`override_android_vpn` is only supported on Android")
	} else if options.DefaultInterface != "" && !(C.IsLinux || C.IsDarwin || C.IsWindows) {
		return nil, E.New("`default_interface` is only supported on Linux, Windows and macOS")
	} else if options.DefaultMark != 0 && !C.IsLinux {
		return nil, E.New("`default_mark` is only supported on linux")
	}
	nm := &NetworkManager{
		ctx:                 ctx,
		logger:              logger,
		runtimeCoordinator:  service.FromContext[*runtimecoord.Coordinator](ctx),
		interfaceFinder:     control.NewDefaultInterfaceFinder(),
		autoDetectInterface: options.AutoDetectInterface,
		defaultOptions: adapter.NetworkOptions{
			BindInterface:  options.DefaultInterface,
			RoutingMark:    uint32(options.DefaultMark),
			DomainResolver: defaultDomainResolver.Server,
			DomainResolveOptions: adapter.DNSQueryOptions{
				Strategy:               C.DomainStrategy(defaultDomainResolver.Strategy),
				Timeout:                time.Duration(defaultDomainResolver.Timeout),
				DisableCache:           defaultDomainResolver.DisableCache,
				DisableOptimisticCache: defaultDomainResolver.DisableOptimisticCache,
				RewriteTTL:             defaultDomainResolver.RewriteTTL,
				ClientSubnet:           defaultDomainResolver.ClientSubnet.Build(netip.Prefix{}),
			},
			NetworkStrategy:     (*C.NetworkStrategy)(options.DefaultNetworkStrategy),
			NetworkType:         common.Map(options.DefaultNetworkType, option.InterfaceType.Build),
			FallbackNetworkType: common.Map(options.DefaultFallbackNetworkType, option.InterfaceType.Build),
			FallbackDelay:       time.Duration(options.DefaultFallbackDelay),
		},
		pauseManager:      service.FromContext[pause.Manager](ctx),
		platformInterface: service.FromContext[adapter.PlatformInterface](ctx),
		connectionManager: service.FromContext[adapter.ConnectionManager](ctx),
		endpoint:          service.FromContext[adapter.EndpointManager](ctx),
		inbound:           service.FromContext[adapter.InboundManager](ctx),
		outbound:          service.FromContext[adapter.OutboundManager](ctx),
		needWIFIState:     hasRule(options.Rules, isWIFIRule) || hasDNSRule(dnsOptions.Rules, isWIFIDNSRule),
	}
	// The network starts settled: nothing is transitioning before the first event.
	nm.transitionStable.Store(true)
	if options.DefaultNetworkStrategy != nil {
		if options.DefaultInterface != "" {
			return nil, E.New("`default_network_strategy` is conflict with `default_interface`")
		}
		if !options.AutoDetectInterface {
			return nil, E.New("`auto_detect_interface` is required by `default_network_strategy`")
		}
	}
	usePlatformDefaultInterfaceMonitor := nm.platformInterface != nil && nm.platformInterface.UsePlatformDefaultInterfaceMonitor()
	enforceInterfaceMonitor := options.AutoDetectInterface
	if !usePlatformDefaultInterfaceMonitor {
		networkMonitor, err := tun.NewNetworkUpdateMonitor(logger)
		if !((err != nil && !enforceInterfaceMonitor) || errors.Is(err, os.ErrInvalid)) {
			if err != nil {
				return nil, E.Cause(err, "create network monitor")
			}
			nm.networkMonitor = networkMonitor
			nm.registerNetworkMonitorCallback()
			interfaceMonitor, err := tun.NewDefaultInterfaceMonitor(nm.networkMonitor, logger, tun.DefaultInterfaceMonitorOptions{
				InterfaceFinder:       nm.interfaceFinder,
				OverrideAndroidVPN:    options.OverrideAndroidVPN,
				UnderNetworkExtension: nm.platformInterface != nil && nm.platformInterface.UnderNetworkExtension(),
			})
			if err != nil {
				return nil, E.New("auto_detect_interface unsupported on current platform")
			}
			nm.interfaceMonitor = interfaceMonitor
		}
	} else {
		nm.interfaceMonitor = nm.platformInterface.CreateDefaultInterfaceMonitor(logger)
	}
	return nm, nil
}

// registerNetworkMonitorCallback installs the route-change callback and keeps its registration
// ticket.
//
// It is a method rather than two statements in NewNetworkManager because two facts have to stay in
// step: the callback must be registered exactly once, and the element must be retained so Start's
// cleanup can give it back. A construction that registered without retaining is the defect
// g4-llx/L02 measured; a test can call this directly with a counting monitor and assert both halves.
func (r *NetworkManager) registerNetworkMonitorCallback() {
	if r.networkMonitor == nil {
		return
	}
	r.networkMonitorElement = r.networkMonitor.RegisterCallback(r.postUpdateNetworkEnvironment)
}

func (r *NetworkManager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	monitor := taskmonitor.New(r.logger, C.StartTimeout)
	switch stage {
	case adapter.StartStateInitialize:
		r.router = service.FromContext[adapter.Router](r.ctx)
		// Nothing to cancel for the environment boundary: it is established synchronously by the
		// event that causes it, so there is no pending timer that could fire after teardown.
		if r.networkMonitor != nil {
			monitor.Start("initialize network monitor")
			err := r.networkMonitor.Start()
			monitor.Finish()
			if err != nil {
				return err
			}
			scope.Add(r.networkMonitor.Close)
			// Registered AFTER Close, so reverse-order teardown unregisters FIRST: the callback is
			// given back before the monitor it belongs to is closed. The element is saved because
			// UnregisterCallback needs the ticket back; discarding it left the route-change callback
			// installed on a monitor that outlives this manager (g4-llx/L02).
			if r.networkMonitorElement != nil {
				element := r.networkMonitorElement
				scope.Add(func() error {
					r.networkMonitor.UnregisterCallback(element)
					return nil
				})
			}
		}
		if r.interfaceMonitor != nil {
			if r.interfaceFinder != nil {
				sourceAddressUpdate := r.interfaceFinder.RegisterInterfaceUpdateCallback(r.sourceAddresses.Update)
				scope.Add(func() error {
					r.interfaceFinder.UnregisterInterfaceUpdateCallback(sourceAddressUpdate)
					return nil
				})
			}
			monitor.Start("initialize interface monitor")
			err := r.interfaceMonitor.Start()
			monitor.Finish()
			if err != nil {
				return err
			}
			scope.Add(r.interfaceMonitor.Close)
			interfaceUpdateElement := r.interfaceMonitor.RegisterCallback(r.notifyInterfaceUpdate)
			// The callback is unregistered here, and the `closed` flag is NOT armed here: it is
			// armed by a cleanup registered at the END of PostStart, so that it runs FIRST during
			// teardown and covers the power listener too. See that cleanup for the ordering.
			scope.Add(func() error {
				r.interfaceMonitor.UnregisterCallback(interfaceUpdateElement)
				return nil
			})
		}
	case adapter.StartStateStart:
		// The entry decision is taken HERE, before any inbound exists, when the configuration has an
		// application-facing surface that can present IPv6 at all. It is the last moment at which a
		// read-only observation is still cheap and still describes the network the box is starting
		// on: the manager's first environment boundary is established at the END of Box.Start, after
		// the TUN has been opened, so the published snapshot is not available yet.
		//
		// It runs in this stage rather than in the TUN because the decision also governs the
		// application-facing DNS answer, which must be consistent with an interface the TUN may not
		// even be carrying: a configuration whose TUN presents no IPv6 can still hand applications a
		// synthetic AAAA through Fake-IP. The TUN then consumes the decision; see
		// protocol/tun/entry_ipv6.go.
		//
		// The platform gate is checked BEFORE the observation, so a platform whose tunnel delivery
		// cannot express an IPv4-only interface pays nothing for a decision it could never apply.
		if r.entryDemand.Load() && r.entryPresentmentDeliverable() {
			r.observeEntryPresentment()
		}
		if C.IsAndroid && r.platformInterface == nil {
			monitor.Start("initialize package manager")
			packageManager, err := tun.NewPackageManager(tun.PackageManagerOptions{
				Callback: r,
				Logger:   r.logger,
			})
			monitor.Finish()
			if err != nil {
				return E.Cause(err, "create package manager")
			}
			monitor.Start("start package manager")
			err = packageManager.Start()
			monitor.Finish()
			if err != nil {
				r.logger.Warn("initialize package manager: ", err)
			} else {
				r.packageManager = packageManager
				scope.Add(packageManager.Close)
			}
		}
	case adapter.StartStatePostStart:
		// Registered FIRST here, so that it runs LAST at teardown (Scope.Close runs cleanups in
		// reverse order). It must run after the resetRunAccess cleanup below has joined every
		// in-flight transition body: at that point the phase has already returned, and what is left
		// to join is exactly the listener goroutines the phase budget stopped waiting for.
		scope.Add(r.awaitNetworkChangeListeners)
		if r.needWIFIState && !(r.platformInterface != nil && r.platformInterface.UsePlatformWIFIMonitor()) {
			wifiMonitor, err := settings.NewWIFIMonitor(r.onWIFIStateChanged)
			if err != nil {
				if !errors.Is(err, os.ErrInvalid) {
					r.logger.Warn(E.Cause(err, "create WIFI monitor"))
				}
			} else {
				r.wifiMonitor = wifiMonitor
				scope.Add(wifiMonitor.Close)
				err = r.wifiMonitor.Start()
				if err != nil {
					r.logger.Warn(E.Cause(err, "start WIFI monitor"))
				}
			}
		}
		scope.Add(func() error {
			r.resetRunAccess.Lock()
			defer r.resetRunAccess.Unlock()
			return nil
		})
		r.interfaceUpdateAccess.Lock()
		// Published atomically; see the field's comment for why the guard on this line is not
		// enough on its own. It is set at the same point in the sequence as before, so nothing
		// downstream observes a different lifecycle.
		r.publishStartedContext(scope.Context())
		if r.interfaceMonitor != nil {
			r.dispatchInterfaceUpdateLocked()
		}
		r.interfaceUpdateAccess.Unlock()
		if runtime.GOOS == "windows" {
			powerListener, err := winpowrprof.NewEventListener(r.notifyWindowsPowerEvent)
			if err == nil {
				r.powerListener = powerListener
			} else {
				r.logger.Warn("initialize power listener: ", err)
			}
		}
		if r.powerListener != nil {
			monitor.Start("start power listener")
			err := r.powerListener.Start()
			monitor.Finish()
			if err != nil {
				return E.Cause(err, "start power listener")
			}
			scope.Add(r.powerListener.Close)
		}
		if C.IsDarwin {
			// macOS has no power listener and the headless client has no NetworkExtension to report
			// sleep()/wake(). The wall-vs-monotonic divergence is the only signal such a process can
			// produce, and it is exactly the one that says "this process was not running".
			watcher := suspendwatch.New(suspendWatchInterval, suspendWatchThreshold)
			watcher.Start(func(gap time.Duration) {
				if r.closed.Load() {
					return
				}
				r.logger.Info("system resumed after ", gap, " suspended; resetting the network")
				// The watchdog has no platform sleep number, so it reports the gap it measured.
				// SystemResumedGap shares the episode claim with the NetworkExtension wake and
				// applies the same short/long policy.
				r.SystemResumedGap(gap)
			})
			r.suspendWatcher = watcher
			scope.Add(func() error {
				watcher.Close()
				return nil
			})
		}
		// ARMED LAST, so that it RUNS FIRST.
		//
		// Scope.Close runs cleanups in reverse registration order, and the power listener above is
		// registered after the interface monitor's cleanup. Arming the flag from that cleanup - which
		// is where it used to live - therefore ran it AFTER `powerListener.Close`, leaving exactly
		// the window the flag exists to cover: `PowerUnregisterSuspendResumeNotification` plus
		// `Unpin` is not a join, so a suspend or resume dispatched while the listener is closing
		// passed the guard and wrote the SESSION-SHARED pause manager and ran a reset against a
		// half-torn-down box. See the `closed` field.
		//
		// Registering it at the end of PostStart makes it the first cleanup to run, which is the
		// only position that covers every teardown the platform can still reach. It also arms the
		// flag for a manager with NO interface monitor - the condition under which the old placement
		// never set it at all, leaving the power path unguarded for the life of the process.
		//
		// The monitor's own callback unregister stays where it is: it is a separate cleanup, and it
		// still owes the monitor its element back.
		scope.Add(func() error {
			r.closed.Store(true)
			return nil
		})
	}
	return nil
}

func (r *NetworkManager) Initialize(ruleSets []adapter.RuleSet) {
	for _, ruleSet := range ruleSets {
		metadata := ruleSet.Metadata()
		if metadata.ContainsWIFIRule {
			r.needWIFIState = true
			break
		}
	}
}

func (r *NetworkManager) InterfaceFinder() control.InterfaceFinder {
	return r.interfaceFinder
}

func (r *NetworkManager) SourceAddresses() *sourceaddr.Table {
	return &r.sourceAddresses
}

// UpdateInterfaces refreshes the interface list and, when that observation succeeded, republishes the
// network environment and the family verdict derived from it.
//
// # Why the recompute is not an unconditional defer
//
// It used to be, and that made a failed refresh publish the PREVIOUS network's verdict under the NEW
// network's ownership. The fingerprint comes from the default interface's gateways, which come from
// the interface list, so a hand-over whose refresh failed can still move it - and the recompute would
// then claim a new epoch with a capability computed from addressing the machine has left. The verdict
// carries the new generation's ownership from that point on, so the dialer's ownership check cannot
// reject it and nothing later corrects it. See postUpdateNetworkEnvironmentWhenObserved.
//
// Both branches now return WITHOUT recomputing when their observation failed, so the rule is one rule:
// an environment boundary is established only on evidence that was actually observed.
//
// # The two halves are separable for the platform monitor
//
// The recompute reads the DEFAULT interface. A platform monitor that has just been handed a new
// default must publish it, and the pause state that goes with it, BEFORE a recompute can run: at the
// loss edge the monitor still names the old interface, so an eager recompute would publish the old
// network's (or a zero) fingerprint while the device is already offline - and run the reset that the
// offline state exists to defer. RefreshInterfaces is the list-only half for that caller;
// UpdateNetworkEnvironment is the recompute half for the events that do not change the default (a new
// gateway or SSID on the same path), which no callback would otherwise deliver.
func (r *NetworkManager) UpdateInterfaces() error {
	return r.updateInterfaces(true)
}

// RefreshInterfaces refreshes the interface list and the finder without establishing an environment
// boundary.
//
// It is the platform monitor's first step: the list must be current before the monitor resolves and
// publishes the new default, and no environment may be published from the refresh itself. The caller
// is responsible for following with either the default-interface callback (which recomputes with the
// new default) or UpdateNetworkEnvironment (when the default did not change).
func (r *NetworkManager) RefreshInterfaces() error {
	return r.updateInterfaces(false)
}

// UpdateNetworkEnvironment republishes the environment after an observation that did not change the
// default interface.
//
// The boundary is self-locking and may run the reset body; see postUpdateNetworkEnvironment.
func (r *NetworkManager) UpdateNetworkEnvironment() {
	r.postUpdateNetworkEnvironment()
}

func (r *NetworkManager) updateInterfaces(publishEnvironment bool) error {
	// observed is set only by a branch that actually published a list, and the recompute is gated on
	// it. Every early return therefore leaves the environment and the verdict exactly as they were.
	observed := false
	defer func() {
		if publishEnvironment {
			r.postUpdateNetworkEnvironmentWhenObserved(observed)
		}
	}()
	if r.platformInterface == nil || !r.platformInterface.UsePlatformNetworkInterfaces() {
		// The finder is refreshed FIRST, and the public list is published from it after.
		//
		// The order is the whole point of this branch. Publishing before the refresh would put the
		// PREVIOUS finder snapshot into the list the capability is derived from, and the recompute
		// above reads that list - so one call would produce a capability computed from addressing that
		// this very call exists to replace. A caller that reaches this entry point directly, without
		// the monitor having refreshed anything first, would then get a verdict about the interface
		// state it just moved away from.
		//
		// On the ordinary path the monitor has already refreshed the finder before it reports, so the
		// Update below is a cheap re-read rather than a second enumeration, and the publish that
		// follows is the same slice copy it would have been.
		//
		// A refresh that FAILS returns before publishing, which leaves the previous list in place. That
		// is deliberate and matches the platform branch below, which also returns on error without
		// touching the list: the earlier observation is stale but it is still a real observation of
		// this machine, whereas publishing an empty list would turn an enumeration failure into
		// "no interfaces", and the capability would report Unknown for both families on a machine that
		// has addressing. Stale-but-real fails open at worst; empty-therefore-unknown would silently
		// disable the fast-fail.
		err := r.interfaceRefreshError
		if err == nil {
			err = r.interfaceFinder.Update()
		}
		if err != nil {
			return err
		}
		r.observeNonPlatformInterfaces()
		observed = true
		return nil
	} else {
		// The injected failure is honoured here too, and BEFORE the platform's own list is asked for.
		//
		// It has to be: this is the branch where a stale list can be promoted, because the platform
		// supplies the list and the fingerprint's default interface can have moved to a network the
		// list does not describe. Checking it only on the other branch would leave the rule under test
		// unexercised on the path that needs it most.
		if err := r.interfaceRefreshError; err != nil {
			return err
		}
		interfaces, err := r.platformInterface.NetworkInterfaces()
		if err != nil {
			return err
		}
		if C.IsDarwin {
			err = r.interfaceFinder.Update()
			if err != nil {
				return err
			}
			// NEInterface only provides name,index and type
			interfaces = common.Map(interfaces, func(it adapter.NetworkInterface) adapter.NetworkInterface {
				iif, _ := r.interfaceFinder.ByIndex(it.Index)
				if iif != nil {
					it.Interface = *iif
				}
				return it
			})
		} else {
			r.interfaceFinder.UpdateInterfaces(common.Map(interfaces, func(it adapter.NetworkInterface) control.Interface { return it.Interface }))
		}
		oldInterfaces := r.networkInterfaces.Load()
		newInterfaces := common.Filter(interfaces, func(it adapter.NetworkInterface) bool {
			return it.Flags&net.FlagUp != 0
		})
		r.networkInterfaces.Store(newInterfaces)
		if len(newInterfaces) > 0 && !slices.EqualFunc(oldInterfaces, newInterfaces, func(oldInterface adapter.NetworkInterface, newInterface adapter.NetworkInterface) bool {
			return oldInterface.Interface.Index == newInterface.Interface.Index &&
				oldInterface.Interface.Name == newInterface.Interface.Name &&
				oldInterface.Interface.Flags == newInterface.Interface.Flags &&
				oldInterface.Type == newInterface.Type &&
				oldInterface.Expensive == newInterface.Expensive &&
				oldInterface.Constrained == newInterface.Constrained
		}) {
			r.logger.Info("updated available networks: ", strings.Join(common.Map(newInterfaces, func(it adapter.NetworkInterface) string {
				var options []string
				options = append(options, F.ToString(it.Type))
				if it.Expensive {
					options = append(options, "expensive")
				}
				if it.Constrained {
					options = append(options, "constrained")
				}
				return F.ToString(it.Name, " (", strings.Join(options, ", "), ")")
			}), ", "))
		}
		observed = true
		return nil
	}
}

func (r *NetworkManager) DefaultNetworkInterface() *adapter.NetworkInterface {
	iif := r.interfaceMonitor.DefaultInterface()
	if iif == nil {
		return nil
	}
	for _, it := range r.networkInterfaces.Load() {
		if it.Interface.Index == iif.Index {
			return &it
		}
	}
	return &adapter.NetworkInterface{Interface: *iif}
}

func (r *NetworkManager) NetworkInterfaces() []adapter.NetworkInterface {
	return r.networkInterfaces.Load()
}

func (r *NetworkManager) AutoDetectInterface() bool {
	return r.autoDetectInterface
}

func (r *NetworkManager) AutoDetectInterfaceFunc() control.Func {
	if r.platformInterface != nil && r.platformInterface.UsePlatformAutoDetectInterfaceControl() {
		return func(network, address string, conn syscall.RawConn) error {
			return control.Raw(conn, func(fd uintptr) error {
				return r.platformInterface.AutoDetectInterfaceControl(int(fd))
			})
		}
	} else {
		if r.interfaceMonitor == nil {
			return nil
		}
		return control.BindToInterfaceFunc(r.interfaceFinder, func(network string, address string) (interfaceName string, interfaceIndex int, err error) {
			remoteAddr := M.ParseSocksaddr(address).Addr
			if remoteAddr.IsValid() {
				iif, err := r.interfaceFinder.ByAddr(remoteAddr)
				if err == nil {
					return iif.Name, iif.Index, nil
				}
			}
			defaultInterface := r.interfaceMonitor.DefaultInterface()
			if defaultInterface == nil {
				return "", -1, tun.ErrNoRoute
			}
			return defaultInterface.Name, defaultInterface.Index, nil
		})
	}
}

func (r *NetworkManager) ProtectFunc() control.Func {
	if r.platformInterface != nil && r.platformInterface.UsePlatformAutoDetectInterfaceControl() {
		return func(network, address string, conn syscall.RawConn) error {
			return control.Raw(conn, func(fd uintptr) error {
				return r.platformInterface.AutoDetectInterfaceControl(int(fd))
			})
		}
	}
	return nil
}

func (r *NetworkManager) DefaultOptions() adapter.NetworkOptions {
	return r.defaultOptions
}

// RegisterAutoRedirectOutputMark claims the mark for the caller, which becomes its owner.
//
// Exactly one claim can exist at a time. The check and the store are one critical section: two
// constructors running concurrently - adapter/inbound.Manager.Create runs the constructor outside the
// lock that installs the tag, and the registry lock that happens to serialise them today is not part
// of this contract - must not both read "unclaimed" and both store.
func (r *NetworkManager) RegisterAutoRedirectOutputMark(mark uint32) error {
	r.autoRedirectMarkAccess.Lock()
	defer r.autoRedirectMarkAccess.Unlock()
	if r.autoRedirectMarkClaimed {
		return E.New("only one auto-redirect can be configured")
	}
	r.autoRedirectMarkClaimed = true
	r.autoRedirectOutputMark.Store(mark)
	return nil
}

// ReleaseAutoRedirectOutputMark hands back a claim taken by RegisterAutoRedirectOutputMark.
//
// The owner releases when the object that made the claim is discarded. That is not a hypothetical
// owner: adapter/inbound.Manager.Create closes the inbound it just built when another goroutine
// installed the same tag first, and the auto-redirect inbound claims this mark as the last side
// effect of its constructor - before the manager gets the chance to reject it. Releasing here is what
// stops the discarded inbound's mark from being applied to every dial the surviving box makes.
//
// The release is matched against the claim so a stale owner cannot clear a mark that has since been
// handed to someone else. It is deliberately NOT part of adapter.NetworkManager: the claim is held by
// this one implementation, and an owner that only ever sees the interface must keep working without
// the method.
func (r *NetworkManager) ReleaseAutoRedirectOutputMark(mark uint32) {
	r.autoRedirectMarkAccess.Lock()
	defer r.autoRedirectMarkAccess.Unlock()
	if !r.autoRedirectMarkClaimed || r.autoRedirectOutputMark.Load() != mark {
		return
	}
	r.autoRedirectMarkClaimed = false
	r.autoRedirectOutputMark.Store(0)
}

func (r *NetworkManager) AutoRedirectOutputMark() uint32 {
	return r.autoRedirectOutputMark.Load()
}

func (r *NetworkManager) RegisterHostPort(port tun.RoutedPort) {
	if port == nil {
		return
	}
	r.hostPortAccess.Lock()
	defer r.hostPortAccess.Unlock()
	if r.hostPort != nil {
		return
	}
	r.hostPort = port
}

func (r *NetworkManager) HostPort() tun.RoutedPort {
	r.hostPortAccess.Lock()
	defer r.hostPortAccess.Unlock()
	return r.hostPort
}

func (r *NetworkManager) RegisterBridgeInterface(interfaceName string) {
	r.bridgeInterfaceAccess.Lock()
	defer r.bridgeInterfaceAccess.Unlock()
	if !slices.Contains(r.bridgeInterfaces, interfaceName) {
		r.bridgeInterfaces = append(r.bridgeInterfaces, interfaceName)
	}
}

func (r *NetworkManager) BridgeInterfaces() []string {
	r.bridgeInterfaceAccess.Lock()
	defer r.bridgeInterfaceAccess.Unlock()
	return slices.Clone(r.bridgeInterfaces)
}

func (r *NetworkManager) AutoRedirectOutputMarkFunc() control.Func {
	return func(network, address string, conn syscall.RawConn) error {
		mark := r.autoRedirectOutputMark.Load()
		if mark == 0 {
			return nil
		}
		return control.RoutingMark(mark)(network, address, conn)
	}
}

func (r *NetworkManager) NetworkMonitor() tun.NetworkUpdateMonitor {
	return r.networkMonitor
}

func (r *NetworkManager) InterfaceMonitor() tun.DefaultInterfaceMonitor {
	return r.interfaceMonitor
}

func (r *NetworkManager) PackageManager() tun.PackageManager {
	return r.packageManager
}

func (r *NetworkManager) NeedWIFIState() bool {
	return r.needWIFIState
}

func (r *NetworkManager) WIFIState() adapter.WIFIState {
	r.stateAccess.RLock()
	defer r.stateAccess.RUnlock()
	return r.wifiState
}

// publishWIFIState stores the new Wi-Fi state and reports whether it actually changed.
//
// It deliberately does NOT establish the environment boundary. A Wi-Fi change moves the environment
// fingerprint, so a boundary is owed - but the boundary is a reset, and one of this function's callers
// (updateInterface) already holds resetRunAccess while another (the monitor callback) does not.
// Splitting "publish" from "establish the boundary" is what lets each caller use the form its lock
// context allows, instead of one of them having to guess.
func (r *NetworkManager) publishWIFIState(state adapter.WIFIState) bool {
	state.BSSID = adapter.NormalizeWIFIBSSID(state.BSSID)
	r.stateAccess.Lock()
	defer r.stateAccess.Unlock()
	if state == r.wifiState {
		return false
	}
	r.wifiState = state
	return true
}

// onWIFIStateChanged is the entry for callers that do NOT hold resetRunAccess - the Wi-Fi monitor
// callback. It establishes the boundary itself, through the exported self-locking reset.
func (r *NetworkManager) onWIFIStateChanged(state adapter.WIFIState) {
	if !r.publishWIFIState(state) {
		return
	}
	r.logWIFIState(state)
	r.postUpdateNetworkEnvironment()
}

// logWIFIState reports the change at the same level the previous implementation used.
func (r *NetworkManager) logWIFIState(state adapter.WIFIState) {
	if state.SSID != "" {
		r.logger.Info("WIFI state changed: SSID=", state.SSID, ", BSSID=", state.BSSID)
	} else {
		r.logger.Info("WIFI disconnected")
	}
}

// UpdateWIFIState is the entry for callers that do NOT hold resetRunAccess.
func (r *NetworkManager) UpdateWIFIState(ctx context.Context) {
	state, loaded := r.readWIFIState(ctx)
	if !loaded {
		return
	}
	r.onWIFIStateChanged(state)
}

// updateWIFIStateLocked is the entry for a caller that DOES hold resetRunAccess.
//
// It publishes the state without taking a boundary: the caller is responsible for establishing one,
// because it holds the reset lock and must not ask for it again. Reading the state and publishing it
// are both done here so the caller's ordering is unchanged.
func (r *NetworkManager) updateWIFIStateLocked(ctx context.Context) {
	state, loaded := r.readWIFIState(ctx)
	if !loaded {
		return
	}
	if !r.publishWIFIState(state) {
		return
	}
	r.logWIFIState(state)
	// No boundary here. updateInterface recomputes the environment after this call and establishes a
	// single boundary covering both the Wi-Fi move and any pending interface reset.
}

// readWIFIState reads the current Wi-Fi state from whichever monitor is configured.
func (r *NetworkManager) readWIFIState(ctx context.Context) (adapter.WIFIState, bool) {
	if r.wifiMonitor != nil {
		return r.wifiMonitor.ReadWIFIState(ctx), true
	}
	if r.platformInterface != nil && r.platformInterface.UsePlatformWIFIMonitor() {
		return r.platformInterface.ReadWIFIState(ctx), true
	}
	return adapter.WIFIState{}, false
}

// ResetNetwork runs a network reset, serialised against every other one.
//
// # Why it takes the lock itself
//
// The interface-driven path and the power paths already hold resetRunAccess when they call the inner
// function, because they need it for a wider critical section that also decides WHETHER to reset.
// The control plane does not: experimental/clashapi and the libbox command server call ResetNetwork
// directly, with no lock at all.
//
// Two resets running concurrently interleave CloseAll, the InterfaceUpdated callbacks and the DNS
// reset. The generation then advances more than once while the transports and callbacks are reset in
// an order belonging to neither run, so a transport can be reset after the generation it was pinned
// to - and a caller observes a state that no single reset produced.
//
// # Why it re-observes before it claims
//
// This entry point used to claim an epoch and then reset, with no observation in between - and the
// same was true of the Windows resume path and ReleaseMemory, which reaches this function. The
// published address-family capability is written by the environment recompute, so claiming an epoch
// WITHOUT one moved the epoch while leaving the verdict exactly as the previous network left it. A
// device whose addressing moved while the reset was in flight - an IPv6 lease that expired, or IPv6
// addressing that appeared - then answered for the whole of the new generation with the previous
// generation's verdict.
//
// That is a P0 rather than a quality issue because the consumer of the verdict is a HARD refusal:
// common/dialer drops every candidate of a family from the race and fails a literal dial before a
// socket exists, so an inherited "IPv6 unavailable" verdict refuses IPv6 on a network that has IPv6
// addressing until some unrelated interface event happens to republish.
//
// The shape below is the one updateInterface already uses, and it produces exactly one epoch per
// logical transition: recomputeNetworkEnvironment claims only when the fingerprint actually moved, so
// its token is used when there is one, and the fallback claims only when there is not.
//
// # Why "re-observe" rather than "clear the verdict on reset"
//
// Clearing satisfies the unavailable -> available direction and is wrong in the other two:
//
//   - a verdict that is still correct for the network the device is still on would be discarded,
//     losing a hard negative the machine has legitimately earned;
//   - an unchanged network would report Unknown forever, so the fast-fail would never engage on a
//     reset-heavy path such as ReleaseMemory.
//
// Re-observing gives the new generation the CURRENT facts whichever way they point, which is also
// what makes the invariant true: a generation either has a verdict derived from facts observed for
// it, or it has none.
func (r *NetworkManager) ResetNetwork(ctx context.Context) {
	r.resetRunAccess.Lock()
	defer r.resetRunAccess.Unlock()
	// Re-observation first. When it finds the environment unchanged it publishes only the capability
	// - the addressing can move without the network moving - and returns no token, and this claims
	// one. When it DOES find a change it has already claimed and published together, so its token is
	// used and the epoch moves exactly once.
	_, token := r.recomputeNetworkEnvironment()
	if token == noTransition {
		// No environment change to carry a token: this reset IS the transition.
		token = r.beginTransition()
	}
	r.performTransitionLocked(ctx, token, false)
}

// SetSleepEpisode records the platform sleep episode that a later resume closes.
//
// It is called from the macOS sleep edge (CommandServer.Pause), which owns the numbering. The
// NetworkExtension wake and the watchdog both report resumes; carrying the same episode through both
// is what lets SystemResumed tell "the second report of one sleep" from "a second sleep".
//
// Episode 0 is "unknown" and is ignored: a wake without a preceding sleep must not manufacture a
// platform episode it never saw.
func (r *NetworkManager) SetSleepEpisode(episode uint64) {
	if episode == 0 {
		return
	}
	r.systemResumeAccess.Lock()
	if !r.systemSleepSeen || r.systemSleepEpisode != episode {
		// Wall, not monotonic: the monotonic clock stops while the host sleeps, which is exactly
		// the interval this duration has to measure. Round(0) strips the monotonic reading.
		r.systemSleepStartedAt = time.Now().Round(0)
	}
	r.systemSleepEpisode = episode
	r.systemSleepSeen = true
	r.systemResumeAccess.Unlock()
}

// claimSystemResume decides whether this report describes a resume that has not been processed.
//
// A report with a platform episode is deduplicated by that episode. A report with episode 0 (the
// watchdog) uses the platform episode when the platform announced one, so it is a duplicate of the
// NetworkExtension report for the same sleep; when the platform announced nothing (the headless
// client), every watchdog detection is a new episode.
//
// The returned duration is the wall time since the platform sleep edge, or zero when the caller has
// no platform start (the headless watchdog passes its own gap to SystemResumedGap).
func (r *NetworkManager) claimSystemResume(episode uint64) (time.Duration, bool) {
	r.systemResumeAccess.Lock()
	defer r.systemResumeAccess.Unlock()
	sleep := time.Duration(0)
	platform := episode != 0
	if !platform {
		if r.systemSleepSeen {
			episode = r.systemSleepEpisode
			platform = episode != 0
		}
		if !platform {
			r.systemFallbackEpisode++
			r.lastSystemResumeEpisode = r.systemFallbackEpisode
			r.lastSystemResumePlatform = false
			return 0, true
		}
	}
	if r.lastSystemResumePlatform && r.lastSystemResumeEpisode == episode {
		return 0, false
	}
	if !r.systemSleepStartedAt.IsZero() {
		sleep = time.Now().Round(0).Sub(r.systemSleepStartedAt)
		if sleep < 0 {
			sleep = 0
		}
	}
	r.lastSystemResumeEpisode = episode
	r.lastSystemResumePlatform = true
	return sleep, true
}

// SystemResumed records that the host process was suspended and is running again.
//
// # Why a resume must reset even when the interface did not move
//
// A suspended process is not told that its sockets died. On the lid-close case the machine comes
// back on the same Wi-Fi, with the same gateway and the same SSID, so the environment fingerprint is
// unchanged and no interface callback fires - and the sockets the outbound pools still hold were
// black-holed while the radio was off. A reset is what re-pins DNS to the current resolvers, drains
// the stale pools and lets the next flow dial a path that exists.
//
// # Short sleeps keep the medium drain; long sleeps use the dead path
//
// A medium transition drains only what it can prove idle. That is the right answer to an interface
// change, where a socket may still be carrying traffic on the path the device left, and it is also
// the right answer to a SHORT sleep: an active stream may genuinely have survived it, and closing it
// would be a self-inflicted failure. A long sleep is different. The process was not running for long
// enough that no observation made before the sleep proves anything about a flow that was active at
// the time: a TCP stream whose peer stopped receiving while the radio was off looks exactly like a
// healthy idle stream to the drain, and the medium reset would leave it black-holed. At or above
// systemResumeDeadPathAfter the dead-path classification closes every managed flow, including that
// active stream; below it the medium transition preserves a healthy active stream. The threshold is
// a product policy, stated here rather than hidden.
//
// A resume reported with no sleep evidence (the headless watchdog) passes its measured gap to
// SystemResumedGap and the same threshold applies.
//
// # Why the dedup is by episode and not by time
//
// One physical resume can be reported twice: the NetworkExtension wake lifts the Box and calls here,
// and the watchdog sees the same divergence a moment later. A fixed time window would suppress the
// duplicate, but it has no way to tell a duplicate from a second, genuine sleep that starts inside
// the window - and suppressing that one leaves the second sleep's black-holed sockets in place. The
// platform sleep edge numbers each sleep; both reports for one sleep carry that number, and a second
// sleep carries a new one. See SetSleepEpisode and claimSystemResume.
//
// # The assumption this key makes
//
// It assumes the platform reports the sleep edge. If macOS announces one sleep and then stops
// announcing them, the watchdog's next detection is indistinguishable from a duplicate of the last
// announced episode. The NetworkExtension is the platform's own signal; the watchdog is the
// no-signal (headless) path, not a cross-check of a partially-reporting platform.
func (r *NetworkManager) SystemResumed(episode uint64) {
	if r.closed.Load() {
		return
	}
	ctx := r.startedContext()
	if ctx == nil {
		// Not started yet: there is no network generation to reset, and claiming a transition now
		// would leave the manager unsettled on a network that never moved.
		return
	}
	r.releaseDevicePauseAfterResume()
	sleep, claimed := r.claimSystemResume(episode)
	if !claimed {
		return
	}
	if sleep >= systemResumeDeadPathAfter {
		r.ResetNetworkHard(ctx)
		return
	}
	r.ResetNetwork(ctx)
}

// SystemResumedGap is the watchdog's resume report: it carries the wall-vs-monotonic gap the
// detector measured, because the watchdog has no platform sleep edge to read a start time from.
// It shares the episode claim and the device-pause release with SystemResumed; the gap decides
// whether the resume is short enough for the medium drain or long enough for the dead path.
func (r *NetworkManager) SystemResumedGap(gap time.Duration) {
	if r.closed.Load() {
		return
	}
	ctx := r.startedContext()
	if ctx == nil {
		return
	}
	r.releaseDevicePauseAfterResume()
	if _, claimed := r.claimSystemResume(0); !claimed {
		return
	}
	if gap >= systemResumeDeadPathAfter {
		r.ResetNetworkHard(ctx)
		return
	}
	r.ResetNetwork(ctx)
}

// releaseDevicePauseAfterResume lifts a level that a headless Mac entered through Pause and has no
// Box to lift. The NetworkExtension path already does this through Box.DeviceWoke, so it is a no-op
// there. The pause manager publishes EventDeviceWake, which the Box maps to governor.Resumed - so
// the reuse verdict is published before the reset runs.
func (r *NetworkManager) releaseDevicePauseAfterResume() {
	if r.pauseManager != nil && r.pauseManager.IsDevicePaused() {
		r.pauseManager.DeviceWake()
	}
}

// ResetNetworkHard is ResetNetwork with the dead-path classification: every managed flow is closed,
// not only the ones the drain can prove idle.
//
// It exists for the one event that invalidates an active flow without producing an interface change:
// a host resume. See SystemResumed for why a medium reset is insufficient there.
func (r *NetworkManager) ResetNetworkHard(ctx context.Context) {
	r.resetRunAccess.Lock()
	defer r.resetRunAccess.Unlock()
	_, token := r.recomputeNetworkEnvironment()
	if token == noTransition {
		token = r.beginTransition()
	}
	r.performTransitionLocked(ctx, token, true)
}

// resetNetworkForMemoryPressure runs the reset body as the memory crisis's destructive pass.
//
// It is not ResetNetworkHard: that one is a dead path and classifies as ReclaimDeadPath, whose
// documented meaning is a device with no default interface. Memory pressure is destructive on a
// device that is usually online, and the two need different policies even though both close
// everything - see ReclaimMemoryPressure.
func (r *NetworkManager) resetNetworkForMemoryPressure(ctx context.Context) {
	r.resetRunAccess.Lock()
	defer r.resetRunAccess.Unlock()
	_, token := r.recomputeNetworkEnvironment()
	if token == noTransition {
		token = r.beginTransition()
	}
	r.performTransitionLockedWithReason(ctx, token, ReclaimMemoryPressure)
}

// beginTransition claims the epoch for a transition that is about to perform a reset.
//
// # Why the epoch is claimed separately from the reset body
//
// The epoch is the ownership token every other subsystem compares against: the DNS generation
// barrier rejects a response whose captured epoch has moved, and the dialer refuses to hand a
// connection to a caller whose epoch is stale.
//
// The DNS client reads a DIFFERENT counter - dns.Router.networkGeneration, advanced by
// Router.ResetNetwork. The two are not shared, which is why advancing a transition's token here does
// not by itself tell the DNS layer that a transition is pending: that is what the transition-state
// capability and the DNS layer's own recorded start state are for.
//
// Advancing it only inside resetNetworkLocked, which runs after resetRunAccess is acquired, left a
// window in which the transition was already half-published: recomputeNetworkEnvironment had
// written the new fingerprint, so NetworkEnvironment() reported the new network, while the epoch
// still reported the old one and every DNS transport pin still named the old network. An operation
// completing inside that window is compared against the OLD epoch, is judged current, and its
// answer is cached under the old namespace although the connection that carried it now reaches the
// new network. Holding the lock for a long time - a slow CloseAll, a contended mutex - only makes
// the window wider; it does not make it safe.
//
// Claiming the epoch BEFORE waiting turns the publish and the epoch into one observation: there is
// no instant at which a reader can see the new fingerprint with the old ownership. The reset body
// then runs without advancing the epoch a second time, so one logical transition still costs
// exactly one epoch.
// transitionToken identifies one logical network transition.
//
// It is produced by beginTransition and must be carried to commitTransition by the SAME transition.
// Recovering it with networkResetGeneration.Load() at commit time returns whatever claimed last, so
// a superseded transition could settle ownership belonging to its successor.
type transitionToken uint64

// noTransition is the zero token: "this call did not claim a transition".
const noTransition transitionToken = 0

// transitionOwns reports whether the given token still describes the live transition.
//
// It reads the ownership state under transitionAccess rather than sampling the epoch, because
// "am I still the owner" and "settle ownership" have to be one decision (see commitTransition).
func (r *NetworkManager) transitionOwns(token transitionToken) bool {
	if token == noTransition {
		return false
	}
	r.transitionAccess.Lock()
	defer r.transitionAccess.Unlock()
	return r.transitionOwner == token
}

func (r *NetworkManager) beginTransition() transitionToken {
	// One atomic ownership mutation: the network becomes unstable AND takes a new token.
	//
	// The two must move together. Storing "unstable" and then advancing the epoch as separate
	// operations leaves an instant in which the new token is visible while the state still reads
	// settled, which is the observation the transition exists to prevent.
	r.transitionAccess.Lock()
	// # Why this is ONE defer, and in this order
	//
	// It used to be two: `defer r.transitionAccess.Unlock()` registered here, then a deferred
	// publication registered below it. Go runs defers LIFO, so the publication ran BEFORE the unlock -
	// the exact opposite of what the comment beneath it claimed, and of what the ABBA reasoning
	// requires. `runtimeCoordinator.Advance` fans out to registered resources, a resource reacts by
	// taking its own locks, and with transitionAccess still held a protocol's lock ordering ended up
	// inside the network manager's.
	//
	// Measured two ways: a probe asserting from inside the publication that transitionAccess was held
	// reported held=true (with a direct-Advance negative control), and a resource whose reaction calls
	// `NetworkTransitionSnapshot` - which takes transitionAccess - deadlocked `beginTransition`, the
	// stack showing Advance -> beginTransition.func1 -> beginTransition while the snapshot blocked.
	//
	// Today's registrants do not react that way, so this is a violated stated invariant and a live
	// foot-gun for the next `NetworkTransitionSnapshot` consumer rather than an observed outage. One
	// defer makes the order explicit instead of resting on the reader noticing the LIFO.
	//
	// # Why the claim is read inside the closure rather than captured before it
	//
	// The token is not assigned until below, so `claimed` must be read when the defer RUNS. Capturing
	// it here - which the first version of this fix did - publishes generation 0 instead of the
	// generation this transition took, and the coordinator's epoch then never reaches the manager's.
	// `TestTransitionPublishesTheCoordinatorAtTheSameEpoch` is what caught that.
	defer func() {
		claimed := uint64(r.transitionOwner)
		r.transitionAccess.Unlock()
		if r.runtimeCoordinator != nil {
			r.runtimeCoordinator.Advance(claimed)
		}
	}()
	// Unstable FIRST, then the token.
	//
	// The reverse order left a window that a reader NOT holding transitionAccess could observe: the
	// new token was already published while the settled flag still read true. NetworkTransitionStable
	// deliberately does not take the lock - it is read on hot paths and a lock there would serialise
	// every DNS query against every transition - so it can land squarely in that window and report a
	// claimed transition as settled.
	//
	// Publishing instability first makes every non-snapshot reader see only safe combinations:
	//
	//	old token + settled      the transition has not claimed yet
	//	old token + unstable     claiming, not yet claimed
	//	new token + unstable     claimed
	//
	// The dangerous combination - a new token with the network still reported settled - is never
	// observable, which is the direction that matters: a reader that sees "unsettled" is never wrong
	// to refuse, whereas one that sees "settled" during a claim would accept an operation the
	// transition exists to reject.
	r.transitionStable.Store(false)
	if r.beginTransitionHook != nil {
		r.beginTransitionHook()
	}
	r.transitionOwner = transitionToken(r.networkResetGeneration.Add(1))
	if r.transitionClaimed != nil {
		r.transitionClaimed(r.transitionOwner)
	}
	// Published after the lock is released, by the deferred call registered above. A registered
	// resource reacts by scheduling or cancelling its own recovery, which takes the resource's locks;
	// doing that while holding transitionAccess would put a protocol's lock ordering inside the
	// network manager's, which is the shape of the ABBA deadlock this fork already paid for once.
	// transitionAccess guards ownership only.
	return r.transitionOwner
}

// commitTransition returns the network to a settled state, but only for the transition that still
// owns it.
//
// # Why the token is required
//
// Two transitions can be in flight at once. B publishes and waits for resetRunAccess; C publishes
// while B is still waiting, taking a later epoch. B's body then runs first, and an unconditional
// commit here would mark the network SETTLED while C's body has not run at all - so an operation
// issued in C's era would be accepted against state that is half B and half C.
//
// Committing only when the caller's epoch is still current means B's completion is ignored once C
// has claimed, and the network stays unstable until C finishes. The last transition to claim is the
// one that decides when the network is settled, which is what "everything after C's linearization
// point belongs to C" has to mean if it is to be true.
func (r *NetworkManager) commitTransition(token transitionToken) {
	// One atomic ownership mutation: check and settle together.
	//
	// Checking the owner and then storing "stable" as two steps is a TOCTOU. B checks and finds
	// itself current; C claims and takes the token and marks the network unstable; B then stores
	// "stable" and the network reports SETTLED while C's body has not run. An operation issued in
	// C's era is then accepted against a state no single transition produced.
	//
	// Holding transitionAccess across both makes the check and the settle indivisible, so a claim
	// either happens entirely before (and B's commit is ignored) or entirely after (and B settles
	// its own transition).
	r.transitionAccess.Lock()
	defer r.transitionAccess.Unlock()
	if r.transitionOwner != token {
		// A newer transition owns the settled state now.
		return
	}
	r.transitionStable.Store(true)
}

// networkEnvironmentAndStability reads the published environment and the settled flag together.
//
// Sampling them with two calls cannot distinguish a contradiction from a legitimate commit landing
// between the reads: the environment may become B and the transition may then settle, which is the
// correct AFTER state rather than a window. Taking both under stateAccess - the lock the publish
// itself holds - makes the pair a single observation.
func (r *NetworkManager) networkEnvironmentAndStability() (uint64, bool) {
	r.stateAccess.RLock()
	defer r.stateAccess.RUnlock()
	return r.networkEnvironment, r.transitionStable.Load()
}

// NetworkTransitionStable reports whether the network is currently settled.
//
// See adapter.NetworkTransitionState: false means a transition is pending, and an operation started
// in that state must not be handed over or cached as a stable-network result.
func (r *NetworkManager) NetworkTransitionStable() bool {
	return r.transitionStable.Load()
}

// NetworkTransitionSnapshot returns the epoch and the settled state as one consistent observation.
//
// Both are read under transitionAccess, the same lock beginTransition and commitTransition take, so
// the pair is always a state the network actually passed through. Read as two calls they can tear:
// a consumer can observe "settled" and then read the epoch of a transition that began in between,
// which describes an operation started AFTER the transition rather than during it - the unsafe
// direction, because it launders a DURING operation into a valid one.
func (r *NetworkManager) NetworkTransitionSnapshot() (uint64, bool) {
	r.transitionAccess.Lock()
	defer r.transitionAccess.Unlock()
	return uint64(r.transitionOwner), r.transitionStable.Load()
}

// NetworkFamilyCapabilitySnapshot returns the epoch, the settled state and the local family
// capability as one observation.
//
// The capability is read under transitionAccess, the same lock that guards the ownership pair, and
// that is what makes the triple a state the network really passed through rather than three
// readings that happen to be adjacent. See adapter.NetworkFamilyCapabilitySnapshotter for the
// interleaving this closes.
//
// The capability's PUBLICATION is not under this lock - it rides the environment recompute - so the
// value returned here is the last one that recompute published. That is deliberate: a capability is
// taken from real interfaces, and the lock that could order it against the epoch is held across
// syscalls elsewhere in this file. The alternative - reading the interfaces here, per call - would
// put interface enumeration on the dial path, which is the cost this whole design exists to avoid.
func (r *NetworkManager) NetworkFamilyCapabilitySnapshot() (uint64, bool, adapter.NetworkFamilyCapability) {
	r.transitionAccess.Lock()
	defer r.transitionAccess.Unlock()
	return uint64(r.transitionOwner), r.transitionStable.Load(), r.loadFamilyCapability()
}

// loadFamilyCapability returns the published capability, or a no-opinion value when none has been
// computed.
//
// The zero NetworkFamilyCapability reports both families as Unknown, so a manager that never
// published one - a box that has not started, a platform with no interface monitor - leaves every
// consumer on its previous behaviour rather than losing a family.
func (r *NetworkManager) loadFamilyCapability() adapter.NetworkFamilyCapability {
	published := r.familyCapability.Load()
	if published == nil {
		return adapter.NetworkFamilyCapability{}
	}
	return *published
}

// NetworkResetGeneration reports the current reset epoch: it increases every time a network
// reset BEGINS, advanced as the reset's first statement rather than on completion.
//
// Read by the dialer to decide whether a connection it just produced still belongs to the network it
// was dialled for. See adapter.NetworkResetCounter.
//
// # This epoch is the dialer's ONE clock, and it is deliberately not the connection manager's
//
// The admission policy, the candidate scheduler and the family-health namespace all take their
// generation from here - through the capability snapshot's ownership, so they cannot disagree with each
// other. `ConnectionManager.generation` is a DIFFERENT counter with a different advance rule: it moves
// only inside a draining reclaim, so a ReclaimDeadPath reset advances this epoch and not that one. There
// is no fixed relationship between the two values and nothing compares them; a check that needs both
// must pick one and derive the other. Written down at both declarations because the question "which
// generation am I in" has two correct answers that are not the same number.
func (r *NetworkManager) NetworkResetGeneration() uint64 {
	return r.networkResetGeneration.Load()
}

// resetNetworkLocked performs the reset. Callers must hold resetRunAccess.
//
// The epoch must already have been claimed, by beginTransition or by one of the entry points that
// claims it as part of taking the lock. It is NOT advanced here: a transition claims its epoch
// before it waits for the lock, so that the epoch moves with the published environment rather than
// a lock acquisition later.
// HardTransitionConfirm is how long the device must have been without a default interface before a
// transition is allowed to reclaim destructively.
//
// It is provisional tuning, not a measured optimum: long enough that a Wi-Fi to Cellular handover
// finishes inside it, short enough that a device which really is offline is not left holding dead
// sockets. The cost of being wrong in the generous direction is a slower reclaim; in the stingy
// direction it is the connection storm this work exists to prevent.
//
// The window is measured from the pause onset recorded by noteNetworkPaused, and the recovery edge
// must carry the verdict it produced: NetworkWake clears the pause before the reset body runs, so a
// body that re-derived it would classify every handover as medium however long the device was
// actually offline. See NetworkManager.networkResetPendingHard.
const HardTransitionConfirm = 2 * time.Second

// The macOS suspend watchdog.
//
// The interval is the upper bound on how long a woken Mac can stay on dead sockets, and the threshold
// is the divergence that cannot be ordinary scheduling: a delayed callback advances BOTH clocks by
// the same amount, so only a real suspend produces a gap. Five seconds is below the shortest sleep a
// person would call "a while" and far above scheduler jitter.
const (
	suspendWatchInterval  = 5 * time.Second
	suspendWatchThreshold = 5 * time.Second
	// systemResumeDeadPathAfter is the sleep length at which a resume stops trusting pre-sleep
	// sockets. Below it the medium drain preserves a stream that may have survived a brief lid
	// close; at or above it the active black-holed stream would look idle to the drain and stay
	// forever, so the resume closes every managed flow. It is a product policy: above the shortest
	// sleep a person would call "a while", and well above scheduler jitter.
	systemResumeDeadPathAfter = 30 * time.Second
)

func (r *NetworkManager) resetNetworkLocked(ctx context.Context, recoveredFromConfirmedOffline bool) {
	reason := ReclaimNetworkTransition
	if recoveredFromConfirmedOffline || r.networkIsConfirmedOffline() {
		reason = ReclaimDeadPath
	}
	r.resetNetworkLockedWithReason(ctx, reason)
}

// resetNetworkLockedWithReason is the reset body with the reclaim class already decided.
//
// The split exists for the memory crisis: it is destructive like a dead path, but it happens on a
// device that is usually online, so it cannot borrow ReclaimDeadPath's meaning or its policy (see
// ReclaimMemoryPressure). Everything else still classifies from the transition, above.
func (r *NetworkManager) resetNetworkLockedWithReason(ctx context.Context, reason ReclaimReason) {
	// The router is assigned on the initialize stage, and a reset can arrive before the manager
	// has reached it: the command protocol publishes the instance before Start finishes, so a
	// network-change RPC in that window (a Wi-Fi to cellular handover during tunnel startup, for
	// instance) used to dereference a nil router and take the whole process down. A reset of a
	// manager that has no router yet has nothing to publish, so it is a no-op.
	if r.router == nil {
		return
	}
	if r.connectionManager != nil {
		// Drain, do not kill. This used to be CloseAll, which meant every path change - a Wi-Fi
		// roam, a new SSID, a cell handover that moved the gateway address - terminated every
		// stream the device was running, including ones still transferring on a socket that was
		// perfectly healthy. The transports below are told about the new network and drop what they
		// must; the streams are left to fail on their own or to finish, and the idle ones are
		// reclaimed. See ReclaimNetworkTransition.
		//
		// The class is the transition's own, carried from the notification that claimed it: the LIVE
		// pause state cannot answer this at the moment the body runs, because
		// dispatchInterfaceUpdateLocked wakes the network before spawning this reset. What mattered
		// is whether the device was offline long enough BEFORE the wake, and that verdict was
		// captured at the recovery edge.
		//
		// "Offline" is still the pause manager's answer rather than a fresh guess:
		// dispatchInterfaceUpdateLocked already drives NetworkPause/NetworkWake from the platform's
		// own report, and IsNetworkPaused is that state - a second judgement built from one
		// DefaultNetworkInterface lookup would be the kind of parallel authority this fork avoids.
		//
		// The live check below is kept for the entry points that are not a recovery: a reset that
		// lands WHILE the gap is in effect (an environment transition, an explicit RPC) must still
		// classify on the instant, and there the pause is genuinely still set.
		//
		// It is also not enough on its own, because a Wi-Fi to Cellular handover really does pass
		// through a moment with no default interface, and the environment fingerprint goes to zero
		// there and back - so an environment transition can arrive while that moment is in effect.
		// Classifying on the instant would close every connection of a device that is about to have
		// a perfectly good one, which is the drain undone by its own special case. The state has to
		// have HELD: HardTransitionConfirm of continuous pause.
		//
		// The adapter interface cannot express the policy without the reason type, and widening it
		// would force every test double to grow a method it has no opinion about. The capability is
		// therefore asked for directly, and its absence falls back to the previous behaviour.
		if reclaimer, isReclaimer := r.connectionManager.(networkTransitionReclaimer); isReclaimer {
			reclaimer.Reclaim(reason)
		} else {
			r.connectionManager.CloseAll()
		}
	}

	// The DNS pin moves FIRST, for the generation this transition has already claimed.
	//
	// It used to move last, after every listener had been told. That made the pin - and with it the
	// transition's own commit - wait for the slowest OLD-generation teardown: the V2Ray QUIC
	// outbound validates a migration candidate synchronously, so with N active QUIC outbounds the
	// pin was up to N x candidate-budget late, and so was every dial decision that reads the
	// settled state. Nothing about validating the old generation's sockets can make the pin more
	// correct: the claim above has already published this generation, and the pin describes the
	// network the device is on now.
	//
	// router.ResetNetwork stays unconditional and deliberately so. It is where the DNS transports and
	// their environment pins move TOGETHER, so gating it on the pause would let the pin and the socket
	// disagree - the exact inconsistency the pin exists to prevent. See network_environment.go.
	r.router.ResetNetwork()
}

// performTransitionLocked runs one network transition to completion: it publishes the new generation
// (drain + DNS pin), SETTLES it, and only then tells the listeners about the old one.
//
// # Why the settle comes before the listener phase
//
// A production dial taken while the network is unsettled is refused at hand-over with
// "network changed while dialling" (see common/dialer's captureEpoch) and retried by its caller. So
// "the network is settled" is exactly the gate the new generation's traffic waits behind, and putting
// the old generation's teardown in front of that gate made the new generation wait for it - one
// candidate budget per active V2Ray QUIC outbound, plus whatever their slow closes cost. The body
// above is what the new generation actually needs: the connections of the previous path are drained,
// and DNS is pinned to the network the device is on now.
//
// Telling the listeners is a reaction to the change, not a precondition for it. Every implementation
// in docs/fork/interface-update-lifecycle.md acts only on its OWN transports - close a pool, migrate a
// socket, re-test a group - so the new generation is correct while that work is still running. The
// phase is bounded and concurrent (notifyNetworkChangeListeners); the transition's commit is not.
//
// The transition's own token is settled here, so callers no longer commit after this returns; a
// superseded transition's token is ignored by commitTransition exactly as it was when the commit was
// deferred.
func (r *NetworkManager) performTransitionLocked(ctx context.Context, token transitionToken, recoveredFromConfirmedOffline bool) {
	reason := ReclaimNetworkTransition
	if recoveredFromConfirmedOffline || r.networkIsConfirmedOffline() {
		reason = ReclaimDeadPath
	}
	r.performTransitionLockedWithReason(ctx, token, reason)
}

// performTransitionLockedWithReason is the transition body with the reclaim class decided by the
// caller, for the one entry that is not a network change: the memory crisis.
func (r *NetworkManager) performTransitionLockedWithReason(ctx context.Context, token transitionToken, reason ReclaimReason) {
	r.resetNetworkLockedWithReason(ctx, reason)
	r.commitTransition(token)
	if !r.networkIsPaused() {
		r.notifyNetworkChangeListeners(ctx)
	}
}

// networkChangeListenerBudget bounds the whole listener phase of one network change.
//
// It is an outer watchdog, not the working budget: each listener owns its own bound (the V2Ray QUIC
// migration is 2 s probe + 2 s retire), and a listener that honours its context stops when this
// expires. It exists so a listener that ignores its context cannot hold the transition - and every
// reset behind it - open forever.
//
// A variable rather than a constant only so a test can shrink it: the teardown join below is a
// seconds-scale behaviour, and proving it by sleeping through six real seconds would make the case
// unrunnable in CI. Production never writes it.
var networkChangeListenerBudget = 6 * time.Second

// registerListenerPhase publishes the join of a new listener phase before any of its listeners runs,
// and returns the channel that is closed when the last of them returns.
//
// Registration is separate from the wait on purpose: a teardown that begins while the phase is
// running must find the join, and a phase whose listeners outlive the budget must stay findable
// until they return - which is exactly what a single, overwritten slot failed to do.
func (r *NetworkManager) registerListenerPhase() chan struct{} {
	phaseDone := make(chan struct{})
	r.listenerPhaseAccess.Lock()
	if r.listenerPhases == nil {
		r.listenerPhases = make(map[chan struct{}]struct{})
	}
	r.listenerPhases[phaseDone] = struct{}{}
	r.listenerPhaseAccess.Unlock()
	return phaseDone
}

// unregisterListenerPhase removes a phase whose listeners have all returned, then closes its join.
//
// Removal comes before the close: a teardown that no longer sees the phase has already had the
// return it would have waited for, and one that still sees it is waiting on the close. A phase is
// removed only by its own completion goroutine, after the WaitGroup, so no other phase's completion
// can clear it.
func (r *NetworkManager) unregisterListenerPhase(phaseDone chan struct{}) {
	r.listenerPhaseAccess.Lock()
	delete(r.listenerPhases, phaseDone)
	r.listenerPhaseAccess.Unlock()
	close(phaseDone)
}

// notifyNetworkChangeListeners tells every endpoint, inbound and outbound about the new network.
//
// # Why this is concurrent
//
// Each listener owns its own transport and the notifications do not interact: the inventory in
// docs/fork/interface-update-lifecycle.md is per implementation, and none of them reads another
// listener's state. Run serially, the phase cost the SUM of their budgets, and only one of them is
// slow: the V2Ray QUIC outbound validates a migration candidate synchronously (up to
// migrationProbeBudget + migrationRetireBudget). Two active QUIC outbounds on a black-holed network
// therefore made one physical change take two candidate budgets before the phase finished. Run
// together, the phase costs the SLOWEST listener instead, which is what puts the whole change under
// one bound independent of the number of outbounds.
//
// # Why it is bounded
//
// The phase runs inside the transition, and the transition holds resetRunAccess: everything queued
// behind it - the next interface event, a control-plane reset, ReleaseMemory - waits for it. A
// listener that never returns would therefore block every later reset. The phase gets its own
// deadline (networkChangeListenerBudget), derived with WithoutCancel so that a superseding event
// does not abort a candidate that is still being validated for THIS one; each listener sees that
// deadline and can stop at it. A listener that ignores its context is reported and left to its own
// budget rather than being able to hold the network manager forever.
func (r *NetworkManager) notifyNetworkChangeListeners(ctx context.Context) {
	// The endpoints, inbounds and outbounds are told about the new network HERE, and not while the
	// device is paused.
	//
	// Almost every outbound reads InterfaceUpdated as "tear the session down" - see
	// docs/fork/interface-update-lifecycle.md for the inventory - and while the network is paused
	// there is no new network to hand them. The teardown cannot lead to a working connection; it can
	// only produce a dial that is certain to fail, and it throws away a session that was still
	// carrying traffic over a path the notification did not necessarily break. protocol/group/urltest
	// already makes exactly this judgement for its own re-test; this applies it to the rest.
	//
	// The work is deferred, not skipped: the wake notification runs this same body with the pause
	// lifted, so every listener is told once there is something to tell it about. A socket that is
	// genuinely dead in the meantime fails on its own and reconnects, which is the behaviour this
	// whole change set is built around.
	listeners := make([]adapter.InterfaceUpdateListener, 0, 16)
	for _, endpoint := range r.endpoint.Endpoints() {
		if listener, isListener := endpoint.(adapter.InterfaceUpdateListener); isListener {
			listeners = append(listeners, listener)
		}
	}
	for _, inbound := range r.inbound.Inbounds() {
		if listener, isListener := inbound.(adapter.InterfaceUpdateListener); isListener {
			listeners = append(listeners, listener)
		}
	}
	for _, outbound := range r.outbound.Outbounds() {
		if listener, isListener := outbound.(adapter.InterfaceUpdateListener); isListener {
			listeners = append(listeners, listener)
		}
	}
	if len(listeners) == 0 {
		return
	}

	phaseContext, cancelPhase := context.WithTimeout(context.WithoutCancel(ctx), networkChangeListenerBudget)
	defer cancelPhase()

	// Publish the join of THIS phase before any listener runs, so a teardown that begins while the
	// phase is in flight waits for the listeners this call starts - and, because every phase keeps
	// its join until its own listeners return, for the leftovers of phases that timed out earlier.
	// The one goroutine below is both the phase's own join and the teardown's: it unregisters and
	// closes phaseDone when the last listener returns.
	phaseDone := r.registerListenerPhase()

	var waitGroup sync.WaitGroup
	waitGroup.Add(len(listeners))
	go func() {
		waitGroup.Wait()
		r.unregisterListenerPhase(phaseDone)
	}()
	for _, listener := range listeners {
		go func() {
			defer waitGroup.Done()
			listener.InterfaceUpdated(phaseContext)
		}()
	}
	select {
	case <-phaseDone:
	case <-phaseContext.Done():
		r.logger.Error("network change listeners did not finish within ", networkChangeListenerBudget,
			"; the new generation is published and the leftovers are joined by teardown")
	}
}

// awaitNetworkChangeListeners joins every listener phase at teardown.
//
// # Why a bounded phase still needs this
//
// notifyNetworkChangeListeners stops WAITING at networkChangeListenerBudget, but it cannot stop the
// goroutine: a listener that ignores its context keeps executing InterfaceUpdated - against the
// transports, the pause manager and the outbound manager that teardown is closing underneath it.
// MEASURED as the leak this closes: a listener that needed 7 s on a 6 s budget outlived Box.Close()
// and ran its final work after the scope had returned.
//
// PostStart registers this method as the FIRST cleanup of the run, which makes it the LAST to run:
// by then the resetRunAccess cleanup has released the transition it joined, so every phase body has
// returned and only leftover listener goroutines remain.
//
// # Why EVERY phase, not just the last one
//
// A leftover outlives the phase that started it, so the next network change can start a second phase
// while the first phase's listener still runs (g4-llx/NEW-L-01). The join therefore cannot be a
// single slot: it is a set, one entry per phase, removed only by that phase's own completion. This
// method snapshots the set and waits for each entry, so a phase that completed earlier cannot stand
// in for one that did not, and no phase's completion can clear another phase's join.
//
// # Why the wait is bounded
//
// A listener that ignores its context forever must be reported, not allowed to hold teardown open -
// that is the same rule the phase itself follows. ONE deadline covers every outstanding phase, so
// the total wait stays bounded no matter how many phases are left over. The budget is reused rather
// than invented: it is the longest a listener was ever allowed to take while the box was alive.
func (r *NetworkManager) awaitNetworkChangeListeners() error {
	deadline := time.Now().Add(networkChangeListenerBudget)
	for {
		r.listenerPhaseAccess.Lock()
		outstanding := make([]chan struct{}, 0, len(r.listenerPhases))
		for phaseDone := range r.listenerPhases {
			outstanding = append(outstanding, phaseDone)
		}
		r.listenerPhaseAccess.Unlock()
		if len(outstanding) == 0 {
			return nil
		}
		for _, phaseDone := range outstanding {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				r.logger.Error("network change listeners are still running at teardown; the teardown " +
					"budget expired and the remaining goroutines are bounded by each listener's own budget")
				return nil
			}
			select {
			case <-phaseDone:
			case <-time.After(remaining):
				r.logger.Error("network change listeners did not finish before the teardown budget; " +
					"the remaining goroutines are bounded by each listener's own budget")
				return nil
			}
		}
		// A phase that started while this snapshot was being joined is caught by the next pass: its
		// join is published before any of its listeners runs, so it cannot be missed here.
	}
}

// TrimMemory is the progressive pool pass: release reusable pools, without a network reset.
//
// # Why this is not ReleaseMemory
//
// ReleaseMemory resets the network, which retires every transport and every ownership epoch. That is
// correct when the process is about to be killed, and wrong when memory is merely elevated: the
// rebuild costs handshakes the user waits on, and doing it for a soft threshold would trade a
// memory reading for latency.
//
// A trim must only reduce memory. Everything here closes a pool that has no active user traffic;
// nothing dials, nothing wakes, and nothing rebuilds. If a trim could cause a connection it would be
// a reconnect trigger wearing a memory-management name.
//
// # Why the walk lives in the router (and only there)
//
// The reference manager already walks every reusable owner in this core - outbounds, endpoints, DNS
// transports and the HTTP client pool - with the IdleConnectionReleaser contract reviewed per owner.
// This method used to call that walk and then walk endpoints and outbounds AGAIN itself, so every
// trim closed each pool twice. The second walk was invisible because the closers are idempotent, but
// it made "the trim reached this owner once" untestable and doubled the lock traffic on every
// pressure notification. The router's pass is now the single walk; the local fallback exists only
// for a manager constructed without a router at all.
//
// Cache entries are a separate, cheaper layer and are NOT part of this pass; see TrimCaches and
// adapter.CacheMemoryReleaser.
func (r *NetworkManager) TrimMemory(ctx context.Context) {
	// Serialise against a concurrent ReleaseMemory / platform trim. Both passes own the same pools,
	// and a memory-pressure notification and a critical notification are dispatched independently.
	r.memoryReclaimAccess.Lock()
	defer r.memoryReclaimAccess.Unlock()
	if r.router != nil {
		r.router.TrimIdleResources()
		return
	}
	r.trimIdleOwners()
}

// TrimCaches is the L1 memory layer: drop expired cache entries without touching a connection.
//
// It deliberately does not take memoryReclaimAccess. The pass owns no socket and closes nothing, so
// serialising it behind a pool walk would only delay the cheap layer; the cache implementations are
// internally thread-safe and the DNS reverse-mapping purge takes its own commit lock.
func (r *NetworkManager) TrimCaches(ctx context.Context) int {
	trimmer, isTrimmer := r.router.(adapter.ExpiredCacheReleaser)
	if !isTrimmer {
		return 0
	}
	return trimmer.TrimExpiredCaches()
}

// TrimIdlePools is the automatic-idle L2 pass: it closes idle reusable owners through the
// reference manager's single enumeration WITHOUT clearing retained connection history,
// serialises that walk against ReleaseMemory with the same memoryReclaimAccess, and asks
// for one walk-level deferred-expansion sweep afterwards.
//
// It is the narrower sibling of TrimMemory. TrimMemory remains the explicit/platform
// pass and keeps its wider semantics (including the history trim). An ordinary idle
// walk has no reason to throw away a user-visible closed-connection window, so it uses
// this path instead. The deferred sweep request belongs at the common walk boundary:
// LazyOutbound's NotifyIdleWalk only covers lazy outbounds, and a configuration whose
// only heavy resident is an endpoint otherwise never asks.
func (r *NetworkManager) TrimIdlePools(_ context.Context) {
	r.trimIdlePoolsDuringWalk()
	r.requestDeferredReclaimAfterIdleWalk()
}

// idleWalkBatcher is optionally implemented by the deferred-expansion owner. A route
// walk reaches every idle lazy owner (each calls NotifyIdleWalk) and then this boundary
// sends one common request. Batching suppresses the per-object fan-out in the owner so
// one walk is one request; the common request below remains outside the batch so it can
// still coalesce with an in-flight sweep's rerun when a heavy endpoint changed after its
// snapshot.
type idleWalkBatcher interface {
	BeginIdleWalk()
	EndIdleWalk()
}

func (r *NetworkManager) trimIdlePoolsDuringWalk() {
	if batcher, ok := r.outbound.(idleWalkBatcher); ok {
		batcher.BeginIdleWalk()
		defer batcher.EndIdleWalk()
	}
	r.memoryReclaimAccess.Lock()
	if r.router != nil {
		if trimmer, isTrimmer := r.router.(interface{ TrimIdlePools() }); isTrimmer {
			trimmer.TrimIdlePools()
		} else {
			// A test or alternative router that does not implement the history-free
			// variant must not fall back to TrimIdleResources (it clears history). The
			// manager's own owner lists are the same safest subset its nil-router path
			// uses.
			r.trimIdleOwners()
		}
	} else {
		r.trimIdleOwners()
	}
	r.memoryReclaimAccess.Unlock()
}

// requestDeferredReclaimAfterIdleWalk asks the deferred-expansion budget for one sweep
// after an idle walk. It mirrors Box.requestDeferredReclaimAfterIdleWalk at the network
// layer so the timer's L2 path also covers a configuration with only heavy endpoints.
// The manager's own context is used: ReclaimDeferredExpansions looks the EndpointManager
// up from it to widen the sweep namespace, exactly as the Box path does.
func (r *NetworkManager) requestDeferredReclaimAfterIdleWalk() {
	if r == nil || r.outbound == nil || r.ctx == nil {
		return
	}
	requester, canRequest := r.outbound.(interface {
		RequestDeferredReclaim(context.Context, adapterOutbound.ReclaimCause)
	})
	if !canRequest {
		return
	}
	requester.RequestDeferredReclaim(r.ctx, adapterOutbound.ReclaimCauseIdleWalk)
}

// trimIdleOwners is the local walk used only when this manager has no router to delegate to. In a
// real box the router's reference manager performs it, once.
func (r *NetworkManager) trimIdleOwners() {
	if r.endpoint != nil {
		for _, endpoint := range r.endpoint.Endpoints() {
			keeper, isKeeper := endpoint.(adapter.IdleConnectionReleaser)
			if isKeeper {
				keeper.CloseIdleConnections()
			}
		}
	}
	if r.outbound != nil {
		for _, outbound := range r.outbound.Outbounds() {
			keeper, isKeeper := outbound.(adapter.IdleConnectionReleaser)
			if isKeeper {
				keeper.CloseIdleConnections()
			}
		}
	}
}

func (r *NetworkManager) ReleaseMemory(ctx context.Context) {
	// The same gate as TrimMemory: this pass resets the resources the trim walks, so the two must not
	// interleave. ResetNetwork below takes the reset lock itself; a network-transition reset that
	// does not go through here remains independent on purpose (see memoryReclaimAccess).
	r.memoryReclaimAccess.Lock()
	defer r.memoryReclaimAccess.Unlock()
	// The L1 layer runs FIRST, and it runs here rather than being left to the caller.
	//
	// The ladder is L1 cache -> L2 pools -> L3 reset, cheapest first, and TrimMemory
	// (adapter/network.go) deliberately does NOT include L1: a PROGRESSIVE pass has to measure what
	// the cheap layer returned before it can decide whether the pool pass is justified, so its
	// caller asks for L1 separately. The crisis has no such decision to make - it is taking the
	// pool pass and the reset unconditionally - so the same split leaves it skipping the only layer
	// that costs nothing to drop.
	//
	// What that skip retains is material in this build: the answer caches are now byte-budgeted to
	// 1-8 MiB (dns/cache_budget.go), and a network reset does NOT clear them - Router.ResetNetwork
	// retires the transports and the process caches, not the stored answers (route/router.go,
	// dns/router.go). Before this line the crisis step tore down every socket and every pool while
	// holding up to 8 MiB of the one kind of state it could have dropped for free.
	r.TrimCaches(ctx)
	// A memory release is the ONE entry point that may terminate a flow carrying traffic: it is the
	// crisis step of the reclaim ladder, and the retention it has to be able to free is the per-flow
	// one (grown copy buffers, goroutine stacks, sockets). Classified as a drain it can free none of
	// that, and the ladder has no other destructive step.
	//
	// ResetNetwork is the drain: ReclaimNetworkTransition protects every stream that is not already
	// silent, which is the correct answer to a path change and the wrong one to an OOM crisis. The
	// contract says so in adapter/network.go - "the aggressive pass: it resets the network and
	// releases everything reusable ... the right answer to a genuine OOM" - and in
	// common/runtimecoord/platform_events.go, "the reset-shaped pass ... only earned by pressure that
	// is about to end the process". Both contradicted the code before this change.
	//
	// The reason is its own, not ReclaimDeadPath: memory pressure arrives on a device that is
	// usually online, so it must open the reconnect governor's window while a dead path need not.
	r.resetNetworkForMemoryPressure(ctx)
	r.trimIdleOwners()
}

// networkIsConfirmedOffline reports whether the device has been without a default interface for
// long enough to be treated as offline rather than mid-handover.
//
// It requires the pause manager to say so AND the state to have held for HardTransitionConfirm. Both
// halves matter: the pause alone is true during a handover's gap, and elapsed time alone would call
// a device offline that never paused anything (a desktop with no monitor, for instance).
// networkIsPaused reports the platform's own view of whether the device is offline or mid-handover.
//
// It is the pause manager's answer rather than a fresh lookup, for the reason given at the call
// sites: dispatchInterfaceUpdateLocked already drives that state from the platform report.
func (r *NetworkManager) networkIsPaused() bool {
	return r.pauseManager != nil && r.pauseManager.IsNetworkPaused()
}

func (r *NetworkManager) networkIsConfirmedOffline() bool {
	if !r.networkIsPaused() {
		return false
	}
	since := r.networkPausedSince.Load()
	if since == 0 {
		// Paused, but by something that did not come through this manager, so there is no onset to
		// measure. Treated as confirmed: an explicit NetworkPause from outside is an assertion about
		// the device, not a lookup that raced.
		return true
	}
	return time.Since(time.Unix(0, since)) >= HardTransitionConfirm
}

// noteNetworkPaused records when the device lost its default interface. It is idempotent for the
// duration of one outage, so a burst of notifications does not keep pushing the deadline out.
func (r *NetworkManager) noteNetworkPaused() {
	if r.pauseManager == nil {
		return
	}
	if !r.pauseManager.IsNetworkPaused() {
		// Set before the pause is recorded, so no reader can see paused-without-onset and skip the
		// confirmation window.
		r.networkPausedSince.Store(time.Now().UnixNano())
	}
}

func (r *NetworkManager) clearNetworkPaused() {
	r.networkPausedSince.Store(0)
}

func (r *NetworkManager) FlushSystemDNSCache() {
	r.interfaceUpdateAccess.Lock()
	started := r.startedCtx.Load() != nil
	r.interfaceUpdateAccess.Unlock()
	if !started {
		return
	}
	for _, inbound := range r.inbound.Inbounds() {
		flusher, isFlusher := inbound.(adapter.SystemDNSCacheFlusher)
		if isFlusher {
			flusher.FlushSystemDNSCache()
		}
	}
}

func (r *NetworkManager) notifyInterfaceUpdate(_ *control.Interface, _ int) {
	// The interface list is republished from the finder before anything decides on it, so the state
	// the reset body and the family capability observe is the state this event reported rather than
	// whatever the previous event left behind.
	//
	// On this path the monitor has already refreshed the finder - it refreshes before it reports -
	// so this is a copy of a short slice. It is a no-op where a platform interface supplies the list.
	// It is done before the lock below because it touches neither the pending flag nor the ownership
	// pair, and holding interfaceUpdateAccess across it would serialise every notification behind a
	// slice copy.
	r.observeNonPlatformInterfaces()
	r.interfaceUpdateAccess.Lock()
	defer r.interfaceUpdateAccess.Unlock()
	if r.closed.Load() {
		// A notification that was already past the monitor's snapshot when this manager gave its
		// callback back. See the `closed` field: without this, a torn-down Box writes the
		// SESSION-SHARED pause manager (see below) and the next Box inherits the pause.
		return
	}
	if !r.networkResetPending {
		// First notification for this event: claim. This is what makes the network unstable before
		// the update goroutine can be blocked on the reset lock.
		r.networkResetPendingToken = r.beginTransition()
		// A new event starts with no inherited classification: the previous transition consumed its
		// own, and a stale "hard" must not be applied to a gap this event did not observe.
		r.networkResetPendingHard = false
	} else if !r.transitionOwns(r.networkResetPendingToken) {
		// A newer transition claimed while this event was pending - a real environment change, say.
		// This event is superseded, so it takes a fresh token rather than committing one that now
		// belongs to somebody else.
		r.networkResetPendingToken = r.beginTransition()
	}
	// Otherwise the pending event already owns a token and this is a repeat of it: coalesce, so a
	// burst of notifications costs one epoch rather than one each.
	r.networkResetPending = true
	// The recovery edge is the last instant the gap is still observable: the dispatch below calls
	// NetworkWake, and the reset body runs after it. A default interface means the device has a path
	// again, so this notification is the recovery.
	currentInterface := r.interfaceMonitor.DefaultInterface()
	if currentInterface != nil {
		// A different interface is a hard transition on its own: the old source address is gone the
		// moment the system moves, and waiting for HardTransitionConfirm would leave every socket on
		// it black-holed for the rest of the gap - which on a fast handover is the whole outage. The
		// duration rule is kept for a same-interface report, where the address may have survived.
		if r.lastDefaultInterfaceKnown &&
			(r.lastDefaultInterfaceName != currentInterface.Name ||
				r.lastDefaultInterfaceIndex != currentInterface.Index) {
			r.networkResetPendingHard = true
		}
		r.lastDefaultInterfaceName = currentInterface.Name
		r.lastDefaultInterfaceIndex = currentInterface.Index
		r.lastDefaultInterfaceKnown = true
		if r.networkIsConfirmedOffline() {
			r.networkResetPendingHard = true
		}
	}
	if r.startedContext() != nil {
		r.dispatchInterfaceUpdateLocked()
	}
}

func (r *NetworkManager) dispatchInterfaceUpdateLocked() {
	defaultInterface := r.interfaceMonitor.DefaultInterface()
	if defaultInterface == nil {
		// Recorded before the pause so the confirmation window starts here, at the platform's own
		// report, rather than at whatever later noticed.
		r.noteNetworkPaused()
		r.pauseManager.NetworkPause()
		r.logger.Error("missing default interface")
		return
	}
	r.pauseManager.NetworkWake()
	r.clearNetworkPaused()
	if r.interfaceUpdateCancel != nil {
		r.interfaceUpdateCancel()
	}
	updateContext, updateCancel := context.WithCancel(r.startedContext())
	r.interfaceUpdateCancel = updateCancel
	go r.updateInterface(updateContext, defaultInterface)
}

func (r *NetworkManager) updateInterface(ctx context.Context, defaultInterface *control.Interface) {
	r.resetRunAccess.Lock()
	defer r.resetRunAccess.Unlock()
	if ctx.Err() != nil {
		return
	}
	// A second place the non-platform list is republished, and it is not redundant with the one in
	// notifyInterfaceUpdate.
	//
	// PostStart dispatches an interface update DIRECTLY, without a notification - it has no event to
	// notify about, it is asking the monitor where the box woke up - and on that path nothing else
	// would publish the list at all. The box would then run its whole first network generation with an
	// empty interface list, which is precisely the generation whose capability the first connections
	// read.
	//
	// It is idempotent, so the ordinary notification path pays one slice copy for it.
	r.observeNonPlatformInterfaces()
	var options []string
	// platformInterfaceMissing is set when the platform owns the interface list but the list does not
	// describe the interface the monitor reported. It only changes the LOG: the update must still run
	// the transition it is the body of. See the branch below for why returning here was a defect.
	platformInterfaceMissing := false
	options = append(options, F.ToString("index ", defaultInterface.Index))
	if C.IsAndroid && r.platformInterface == nil {
		var vpnStatus string
		if r.interfaceMonitor.AndroidVPNEnabled() {
			vpnStatus = "enabled"
		} else {
			vpnStatus = "disabled"
		}
		options = append(options, "vpn "+vpnStatus)
	} else if r.platformInterface != nil && r.platformInterface.UsePlatformNetworkInterfaces() {
		networkInterface := common.Find(r.networkInterfaces.Load(), func(it adapter.NetworkInterface) bool {
			return it.Interface.Index == defaultInterface.Index
		})
		if networkInterface.Name == "" {
			// The platform's list does not describe the interface the monitor has just reported.
			//
			// # Why this must NOT return
			//
			// This function is the BODY of the transition notifyInterfaceUpdate has already claimed for
			// this event: beginTransition ran there, so the network is already marked unsettled and
			// networkResetPendingToken holds the claim. The only place that claim is consumed is the
			// single decision further down, which runs AFTER this block. Returning here left the claim
			// owned but never settled - NetworkTransitionStable() false for the rest of the process, so
			// dns/client.go refuses every query with errNetworkTransitioning (beginExchange) and every
			// cache write (generationStillCurrent), and the dialer refuses every hand-over - and it
			// also skipped router.ResetNetwork and notifyNetworkChangeListeners, so the DNS transports
			// were never re-pinned to the new environment and no listener was told the network moved.
			// A real handover was lost over a metadata miss.
			//
			// # Why the list can miss, and why the report is still real
			//
			// The platform supplies the list (UsePlatformNetworkInterfaces() == true: the Apple and
			// Android libbox clients). experimental/libbox/monitor.go refreshes the list before it
			// publishes the default interface, so a miss is supposed to be a race; it is reachable when
			// that refresh fails - the monitor logs the failure and publishes the callback anyway - or
			// when the new interface is filtered out of the stored list, which keeps only FlagUp
			// entries. In both cases the monitor's report is a real observation of the interface the
			// device is on; what is missing is the platform's type/metered/constrained metadata, which
			// only decorates the log line below.
			//
			// So the update converges on the interface the monitor passed: the metadata is omitted, the
			// miss is logged, and the ordinary decision consumes the claim, runs the reset body and
			// commits. A miss that coincides with an environment move still publishes that move,
			// because the recompute reads the monitor's own default interface.
			//
			// This is deliberately NOT "settle without resetting": committing with no body would clear
			// the unstable state while the transports stayed pinned to the network being left and no
			// listener was notified - the handover would be silently swallowed.
			//
			// It is also not the nil-default-interface case in dispatchInterfaceUpdateLocked, which
			// stays as it is: there the network is genuinely gone, and the pending transition is meant
			// to stay unsettled until its recovery event consumes it.
			platformInterfaceMissing = true
		} else {
			options = append(options, F.ToString("type ", networkInterface.Type))
			if networkInterface.Expensive {
				options = append(options, "expensive")
			}
			if networkInterface.Constrained {
				options = append(options, "constrained")
			}
		}
	}
	if platformInterfaceMissing {
		r.logger.Warn("updated default interface ", defaultInterface.Name, ", index ", defaultInterface.Index,
			", ", strings.Join(options, ", "),
			": the platform interface list does not describe this interface, so its type is unknown; "+
				"continuing the transition on the monitor's report")
	} else {
		r.logger.Info("updated default interface ", defaultInterface.Name, ", ", strings.Join(options, ", "))
	}
	// The Wi-Fi state is read through the monitor. A CHANGE in it moves the environment fingerprint,
	// but this function must NOT let that take its own boundary: updateInterface already holds
	// resetRunAccess, and the boundary is a reset. Establishing it from inside here would ask for the
	// lock this goroutine is holding - a self-deadlock, since sync.Mutex is not reentrant - and it
	// would also reset before this function has decided about the pending interface reset.
	//
	// So the state is published without a boundary, and the single decision below takes one reset
	// covering both reasons.
	r.updateWIFIStateLocked(ctx)
	if ctx.Err() != nil {
		return
	}
	// One decision, one reset.
	//
	// Two independent reasons can call for a reset here, and they describe the SAME physical
	// transition: an interface change sets networkResetPending AND usually moves the environment
	// fingerprint with it. Deciding them separately reset the network twice for one event, tearing
	// down pooled connections a second time with no second event behind it.
	//
	// The recompute runs first because it is what answers "did the environment move", and it must
	// NOT take the reset itself - the boundary is taken once, below, under this function's lock.
	//
	// The locked form throughout: this function holds resetRunAccess (taken above), and the boundary
	// resets the network. Calling the exported, self-locking entry from here would self-deadlock,
	// because sync.Mutex is not reentrant.
	// The transition claim this event already owns, if any.
	//
	// notifyInterfaceUpdate claims when the platform event arrives, and this update is the body for
	// that same event, so the claim is this event's own epoch. Handing it to the recompute lets the
	// environment publish UNDER that claim instead of claiming a second time for the same handover -
	// one event, one epoch. Read under interfaceUpdateAccess because that is the lock the notifier
	// takes to install the pending token; ownership is re-checked inside the recompute, so a
	// notification that supersedes this one between the read and the recompute wins.
	r.interfaceUpdateAccess.Lock()
	var claimedTransition transitionToken
	if r.networkResetPending {
		claimedTransition = r.networkResetPendingToken
	}
	r.interfaceUpdateAccess.Unlock()
	environmentChanged, environmentToken := r.recomputeNetworkEnvironmentAdopting(claimedTransition)

	// Consume the pending flag only if THIS update is the one that will act on it.
	//
	// A newer interface notification cancels this update's context and arms the flag for itself. If a
	// cancelled update cleared the flag anyway, that newer transition would be dropped: its own update
	// would find nothing pending and skip the reset it exists to perform.
	// ONE ownership decision.
	//
	// Everything that decides whether this update still owns its event happens under
	// interfaceUpdateAccess, and it happens as a single step:
	//
	//	- whether this update is still current, and
	//	- whether networkResetPending belongs to it.
	//
	// Checking the context OUTSIDE the lock and consuming the flag INSIDE it made those two facts
	// separately readable, and a superseding notification - which arms the flag and cancels this
	// update's context under that same lock - could land between them. The check passed, the flag it
	// then consumed belonged to the newer event, and that event's own update found nothing to do.
	// The interface change was silently dropped.
	//
	// The two must therefore be observed together: the lock that the notifier takes is the lock in
	// which "am I still current" is answered. A context cancelled before this critical section is
	// seen as cancelled here; one cancelled after it has already lost, because this update has
	// claimed its epoch and committed to the transition.
	// The pre-lock hook parks this update BEFORE it takes interfaceUpdateAccess, so a real
	// notification can be delivered while it waits - which is the interleaving the notifier's own
	// lock discipline creates, and the one a synthetic flag write cannot reproduce.
	if r.interfaceUpdateBeforeLock != nil {
		r.interfaceUpdateBeforeLock()
	}

	ownedByThisUpdate := false
	superseded := false
	// pendingToken is the transition this update consumes when it owns the pending event. It is the
	// token the NOTIFICATION claimed, not one this update invents: the notification is what made the
	// network unstable, so it is what owns the settle.
	var pendingToken transitionToken
	// pendingHard is the classification the notification captured at the recovery edge. It belongs to
	// the pending event, so it is consumed with the token rather than read from the live pause state,
	// which the wake has already cleared by the time this body runs.
	var pendingHard bool
	r.interfaceUpdateAccess.Lock()
	if ctx.Err() != nil {
		superseded = true
	} else {
		if r.interfaceUpdateDecision != nil {
			r.interfaceUpdateDecision()
		}
		// Re-check inside the lock: the hook above explicitly widens the window, and a notification
		// that arrived while it ran must still win.
		if ctx.Err() != nil {
			superseded = true
		} else if r.networkResetPending {
			r.networkResetPending = false
			pendingToken = r.networkResetPendingToken
			r.networkResetPendingToken = noTransition
			pendingHard = r.networkResetPendingHard
			r.networkResetPendingHard = false
			ownedByThisUpdate = true
		}
	}
	r.interfaceUpdateAccess.Unlock()

	// The environment half is governed by the same decision. A superseded update does not run a
	// reset for a state it no longer owns: the notification that superseded it will establish that
	// boundary itself, and running it here as well would be a second reset for one transition - with
	// the epoch already claimed by the newer event.
	if superseded && !ownedByThisUpdate {
		// The flag may still have been armed by the superseding notification, which is exactly what
		// must survive for its own update to consume.
		return
	}

	if environmentChanged || ownedByThisUpdate {
		// One transition, one epoch.
		//
		// The two reasons above describe the same physical event, so whichever of them fired, this
		// is one transition. But they claim differently: recomputeNetworkEnvironment already claimed
		// when the environment actually moved, in the same step that published the fingerprint,
		// because otherwise the new environment would be observable with the old ownership. When
		// ONLY the pending flag fired - an interface change that did not move the fingerprint - no
		// environment was published and nothing has claimed yet.
		// Claim unless recomputeNetworkEnvironment already did.
		//
		// recompute claims whenever the environment actually moved, in the same step that published
		// the new fingerprint - that is what makes publish and ownership one observable state. When
		// only the interface reset is pending the fingerprint did not move, so nothing has claimed
		// yet and the network is still marked settled: this transition must mark it unstable before
		// it runs a reset body, or a concurrent DNS query or dial (neither of which takes
		// resetRunAccess) would be accepted as a stable result while the transports are mid-reset.
		// The token comes from the claim that produced it, never from a later read.
		//
		//	environment moved  -> recomputeNetworkEnvironment claimed and returned that token
		//	pending only       -> the NOTIFICATION claimed, and this update consumes its token
		token := environmentToken
		if !environmentChanged {
			token = pendingToken
		}
		// A newer transition may own the network by now. Running the body anyway would mutate the
		// successor's state, so the stale body is skipped and only its owner resets. A skipped body
		// does not commit either: commitTransition would ignore a token that is no longer the owner,
		// and this update has nothing left to settle.
		if r.transitionOwns(token) {
			r.performTransitionLocked(ctx, token, pendingHard)
		}
	}
}

func (r *NetworkManager) notifyWindowsPowerEvent(event int) {
	if r.closed.Load() {
		// The Windows power listener is closed with the scope, but `PowerUnregisterSuspendResume-
		// Notification` plus `Unpin` is not a join: the C callback can still be dispatched while it
		// runs, and it dereferences the pinned context and calls straight through. A suspend that
		// lands here would pause the SESSION-SHARED pause manager and take the next Box's WireGuard
		// devices down. See the `closed` field.
		return
	}
	switch event {
	case winpowrprof.EVENT_SUSPEND:
		r.pauseManager.DevicePause()
		r.cancelPowerUpdate()
		r.ResetNetwork(r.startedContext())
	case winpowrprof.EVENT_RESUME:
		if !r.pauseManager.IsDevicePaused() {
			return
		}
		fallthrough
	case winpowrprof.EVENT_RESUME_AUTOMATIC:
		r.pauseManager.DeviceWake()
		updateContext, updateCancel := context.WithCancel(r.startedContext())
		r.powerUpdateAccess.Lock()
		previousCancel := r.powerUpdateCancel
		r.powerUpdateCancel = updateCancel
		r.powerUpdateAccess.Unlock()
		if previousCancel != nil {
			previousCancel()
		}
		go func() {
			r.resetRunAccess.Lock()
			defer r.resetRunAccess.Unlock()
			if updateContext.Err() != nil {
				return
			}
			// Re-observe before claiming, for the same reason ResetNetwork does: this wakes into a
			// new network generation, and the generation must not carry the previous one's
			// address-family verdict. A resume is exactly when the device may have moved networks
			// while it was asleep, so re-observing is the substantive step here rather than a
			// formality.
			_, token := r.recomputeNetworkEnvironment()
			if token == noTransition {
				token = r.beginTransition()
			}
			r.performTransitionLocked(updateContext, token, false)
		}()
	}
}

func (r *NetworkManager) cancelPowerUpdate() {
	r.powerUpdateAccess.Lock()
	previousCancel := r.powerUpdateCancel
	r.powerUpdateCancel = nil
	r.powerUpdateAccess.Unlock()
	if previousCancel != nil {
		previousCancel()
	}
}

func (r *NetworkManager) OnPackagesUpdated(packages int, sharedUsers int) {
	r.logger.Info("updated packages list: ", packages, " packages, ", sharedUsers, " shared users")
}
