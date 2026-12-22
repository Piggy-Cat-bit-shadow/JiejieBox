package tun

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/taskmonitor"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ranges"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"

	"go4.org/netipx"
)

func RegisterInbound(registry *inbound.Registry) {
	inbound.Register[option.TunInboundOptions](registry, C.TypeTun, NewInbound)
}

// ipRoute2TableIndex resolves the route table used by the tun instance. With auto_route off the
// instance must not claim a table of its own: it only installs the explicit route addresses the
// user configured, and forcing the shared default table would put them in a table that another
// (auto_route) tun instance also owns. An explicit index is always honoured.
func ipRoute2TableIndex(options option.TunInboundOptions) int {
	if options.IPRoute2TableIndex != 0 || !options.AutoRoute {
		return options.IPRoute2TableIndex
	}
	return tun.DefaultIPRoute2TableIndex
}

// ipRoute2RuleIndex resolves the rule priority used by auto_route. It is always needed when a
// table is used, which is why it keeps its default even when auto_route is off: sing-tun only reads
// it in its auto_route rule construction.
func ipRoute2RuleIndex(options option.TunInboundOptions) int {
	if options.IPRoute2RuleIndex != 0 {
		return options.IPRoute2RuleIndex
	}
	return tun.DefaultIPRoute2RuleIndex
}

type Inbound struct {
	tag              string
	ctx              context.Context
	router           adapter.Router
	networkManager   adapter.NetworkManager
	logger           log.ContextLogger
	tunOptions       tun.Options
	udpTimeout       time.Duration
	udpMapping       tun.NATMapping
	udpFiltering     tun.NATFiltering
	udpNATMax        uint32
	dnsHijackAddress []netip.Addr
	dnsHijackByPort  bool
	// redirectDNSAddress is the address a link-local source's DNS query is rewritten to before the
	// router sees it. Empty when the inbound has no configured inet6 DNS address to redirect to.
	redirectDNSAddress netip.Addr
	// stackStarted records that StartStatePostStart activated the stack. InterfaceUpdated can be
	// delivered between StartStateStart (where t.tunStack is published) and PostStart; calling
	// ResetNetwork in that window reaches a Go stack whose dispatcher has not been built yet.
	// A reset requested before activation is deferred, never dropped, and replayed once.
	stackStarted      atomic.Bool
	stackResetPending atomic.Bool
	// closed is set at the first Close. It stops a late rule-set callback from touching the
	// auto-redirect after teardown has begun.
	closed atomic.Bool
	// autoRedirectAccess serialises UpdateRouteAddressSet against closeAutoRedirect. The
	// rule-set callback list is copied under its own lock and invoked after that lock is released,
	// so UnregisterCallback alone cannot retract an already-copied callback.
	autoRedirectAccess sync.Mutex
	// fakeIPStore is the configured FakeIP address space, or nil when no FakeIP transport exists.
	//
	// The route-set bypass below hands a destination to the platform's routing table, which is
	// correct for a real address and meaningless for a synthetic one. This is how JudgeFlow knows
	// the difference without asking the router, which the route sets exist to avoid.
	fakeIPStore adapter.FakeIPStore
	// fakeIPRetired is the second half of the same question, resolved once for the same reason the
	// store is: the intervals this INSTALLATION minted placeholders from and has since retired.
	//
	// # Why the current range is not enough
	//
	// `Store().Contains` answers "is this address inside the range I am configured with NOW". A
	// placeholder a client is still holding from an earlier generation - a range move, or fake-IP
	// removed from the configuration - fails that test, so the guard above used to let the route set
	// bypass it: the address went to the platform as a literal, and the router's refusal (which needs
	// the issuance history, route/route.go's `retiredFakeIPAddress`) never ran because the router was
	// never asked. That is the opposite of what this guard exists for.
	//
	// The snapshot is resolved at Start, and the durable record covers the case where this
	// configuration has no fakeip transport at all. It is a slice read without a lock on the per-flow
	// path; everything it can miss was issued after Start, i.e. inside the CURRENT range, which
	// `Contains` already answers.
	fakeIPRetired []adapter.FakeIPIssuanceInterval
	stack         string
	tunIf         tun.Tun
	tunStack      tun.Stack
	// tunMemoryOwner is the immutable handle for the Go stack this Inbound published. Closing
	// gates discovery; old handles stay fail-closed because their engine is no longer running.
	tunMemoryOwner       atomic.Pointer[adapter.TUNMemoryOwnerHandle]
	platformInterface    adapter.PlatformInterface
	usePlatformInterface bool
	// usePlatformAutoRedirect records that the auto-redirect is owned by the platform (Android
	// VpnService). Such a platform installs its own routes, so the TUN route address lists are
	// cleared before the interface is opened; see Start.
	usePlatformAutoRedirect     bool
	platformOptions             option.TunPlatformOptions
	autoRedirect                tun.AutoRedirect
	routeRuleSet                []adapter.RuleSet
	routeRuleSetCallback        []*list.Element[adapter.RuleSetUpdateCallback]
	routeExcludeRuleSet         []adapter.RuleSet
	routeExcludeRuleSetCallback []*list.Element[adapter.RuleSetUpdateCallback]
	routeAddressSetAccess       sync.RWMutex
	routeAddressSet             []*netipx.IPSet
	routeExcludeAddressSet      []*netipx.IPSet
	// The same sets, split by address family. `judgeFlow` consults THESE rather than the flat lists: one flat include
	// list turns "the operator configured only IPv4 route sets" into "every IPv6 destination is outside the include
	// set", which bypasses the whole IPv6 side of the platform's routing table. A family with no configured set has no
	// include constraint; exclude sets still apply per family and still win.
	routeAddressSet4        []netip.Prefix
	routeAddressSet6        []netip.Prefix
	routeExcludeAddressSet4 []netip.Prefix
	routeExcludeAddressSet6 []netip.Prefix
	// routeRuleSetRefs records one entry per reference Start successfully took on a rule-set, in
	// acquisition order. It is guarded by routeAddressSetAccess.
	//
	// A rule-set counts its references by hand: IncRef keeps its parsed rules alive across an
	// update, and a rule-set only drops them once the count is back to zero. The entries are a
	// slice rather than a set on purpose - the same rule-set may be configured as both a route and
	// a route-exclude set, and each acquisition needs its own release.
	routeRuleSetRefs []adapter.RuleSet
	// autoRedirectOutputMark is the mark this inbound claimed from the network manager, and
	// autoRedirectOutputMarkClaimed records that it holds a claim. The claim is a resource of the
	// manager rather than of the tun stack, so it is handed back from Close: the one path that
	// discards an inbound without ever starting it is adapter/inbound.Manager.Create's duplicate-tag
	// loser, which closes what the constructor built, and a mark left behind there is applied to every
	// dial the surviving box makes.
	//
	// It is an ATOMIC bool rather than a plain one because Close is reachable concurrently - the
	// Scope's cleanup drain and the manager's duplicate-tag loser are two independent callers - and
	// the release must happen exactly once. `if claimed { claimed = false; release() }` is not that:
	// two concurrent Closes can both read true, both release, and the second release is the one that
	// can hand back a claim a NEW owner has since taken. CompareAndSwap makes the flag the
	// exactly-once token, so exactly one caller reaches the releaser and the loser does nothing.
	autoRedirectOutputMarkClaimed atomic.Bool
	autoRedirectOutputMark        uint32
	// testCloseObserver, when set, runs at the start of Close.
	//
	// It exists so a test can observe that a Close really happened to a particular inbound - the
	// duplicate-tag loser is closed by adapter/inbound/manager.go and nothing else announces it. Nil in
	// production.
	testCloseObserver func()
	// testBeforePendingResetStore, when set, runs after InterfaceUpdated has observed that the stack
	// is not started and before it stores the pending flag. It exists only for a deterministic
	// interleaving test; nil in production.
	testBeforePendingResetStore func()
	// The two objects StartStatePostStart ACTIVATES are owned through a startupGate, because
	// Scope.Close does not wait for a Start that is already running: the Scope's release of them can
	// run while that activation is in flight, and NativeTun.Start programmes the platform routing
	// table with no closed check of its own.
	stackStartup     startupGate
	interfaceStartup startupGate
	// entryIPv4Only records that the effective options were reduced to IPv4 before the interface was
	// opened, so the route-set append knows to skip the IPv6 prefixes a rule-set would otherwise
	// contribute. The decision itself belongs to the network manager; see entry_ipv6.go.
	entryIPv4Only bool
	// platformCapability is the cache entry this inbound holds a reference to, or nil when the
	// constructor resolved no platform capability. Close (and the constructor's error paths) release
	// it; see platformAutoRedirectCapability for the entry's lifecycle.
	platformCapability atomic.Pointer[platformAutoRedirectCapability]
}

// autoRedirectMarkReleaser is the release half of the claim protocol, implemented by
// route.NetworkManager.
//
// It is asserted rather than declared in adapter.NetworkManager on purpose: the claim is held by the
// single implementation that owns the mark, and widening the interface would oblige every other
// implementation - the platform ones included - to carry a method for a resource they never take. An
// implementation that grants claims through RegisterAutoRedirectOutputMark has to provide this method
// as well; one that never grants a claim never needs it, and the assertion is silent.
type autoRedirectMarkReleaser interface {
	ReleaseAutoRedirectOutputMark(mark uint32)
}

// startupGate owns one resource whose activation in StartStatePostStart can run concurrently with
// the Scope's release of it.
//
// The two must not be allowed to interleave, and the Scope must not be made to wait for the Start:
// nothing bounds how long a component's Start may take, so Close waits only for the cleanup drain it
// already joined. The handoff therefore goes to whichever side is not already busy - the Scope's
// cleanup releases the resource directly, or, when an activation is in flight, the activation
// releases it as soon as the platform call returns. `once` is what makes that exactly-once even when
// both sides reach for it, which matters because closing an already closed interface fd is not
// something the platform layer has to tolerate.
type startupGate struct {
	access     sync.Mutex
	closing    bool
	activating bool
	once       *sync.Once
	release    func() error
	releaseErr error
}

// acquire arms the gate for one lifecycle: it records what that lifecycle releases and installs a
// fresh exactly-once guard. A start that failed and was rolled back can be retried on a new Scope
// with a new interface, and the previous lifecycle's guard would otherwise already be spent.
func (g *startupGate) acquire(release func() error) {
	g.access.Lock()
	defer g.access.Unlock()
	g.release = release
	g.once = new(sync.Once)
	g.releaseErr = nil
	g.closing = false
	g.activating = false
}

// activate starts the owned resource, or refuses when the Scope has already claimed the release.
func (g *startupGate) activate(start func() error) error {
	g.access.Lock()
	if g.closing {
		// Nothing is activated here: the resource has already been released, and a start that ran
		// anyway would add routes that no cleanup is left to remove.
		g.access.Unlock()
		return E.Cause(os.ErrClosed, "tun inbound is closed")
	}
	g.activating = true
	g.access.Unlock()
	err := start()
	g.access.Lock()
	g.activating = false
	releaseNow := g.closing
	g.access.Unlock()
	if !releaseNow {
		return err
	}
	// The Scope ran this resource's cleanup while the activation was in flight; it left the release
	// here rather than closing an object that was being started. The activation is reported as
	// failed: it ran, but the owner that would have kept it is gone.
	return E.Errors(
		E.Cause(os.ErrClosed, "tun inbound is closed while starting"),
		err,
		g.releaseOnce(),
	)
}

// bind records what this gate releases, if nothing has recorded it yet.
//
// StartStateStart binds each gate at the acquisition. Inbound.Close can be reached before that - the
// duplicate-tag loser in adapter/inbound/manager.go, or a caller that assembled the inbound around
// an already-started stack - and it must still release whatever the fields hold.
func (g *startupGate) bind(release func() error) {
	g.access.Lock()
	defer g.access.Unlock()
	if g.release == nil {
		g.release = release
	}
	if g.once == nil {
		g.once = new(sync.Once)
	}
}

// releaseByScope is the cleanup handed to the Scope, and the path Inbound.Close uses.
//
// It never waits for an in-flight activation: it records the decision and, if the activation owns
// the release, returns without releasing anything. The resource is then released by
// [startupGate.activate] the moment its platform call returns, so the exposure is bounded by that
// call alone.
func (g *startupGate) releaseByScope() error {
	g.access.Lock()
	g.closing = true
	if g.activating {
		g.access.Unlock()
		return nil
	}
	g.access.Unlock()
	return g.releaseOnce()
}

// releaseOnce performs the release at most once across every path that can reach it.
func (g *startupGate) releaseOnce() error {
	g.access.Lock()
	once := g.once
	release := g.release
	g.access.Unlock()
	if once == nil || release == nil {
		// Nothing was ever registered on this gate: Inbound.Close can be reached before Start.
		return nil
	}
	once.Do(func() { g.releaseErr = release() })
	g.access.Lock()
	defer g.access.Unlock()
	return g.releaseErr
}

// platformAutoRedirectProber is the optional error-reporting half of the platform auto-redirect
// capability query.
//
// adapter.PlatformInterface can only answer true or false, which flattens "I could not find out"
// into "no platform path". A platform whose probe can fail implements this second interface, and
// the failure is recorded instead of being read as an answer. Android needs no such method - its
// probe reads a cache and cannot fail - but a platform whose probe talks to something outside the
// process must not have a failure silently indistinguishable from a no.
type platformAutoRedirectProber interface {
	ProbePlatformAutoRedirect() (bool, error)
}

// platformAutoRedirectProbeTimeout is how long one background probe may run before it is REPORTED
// as overdue.
//
// It is not a deadline for the platform call, and it is not a latency budget for the constructor:
// the constructor never waits, and the platform method takes no context with which it could be
// cancelled. A probe that passes this mark is logged once and KEEPS RUNNING, and the in-flight slot
// it holds is released by the platform call returning, never by this timer. See
// platformAutoRedirectCapability for why that distinction is the fix.
//
// The default is longer than the Android root client's own 10s shell timeout, so a slow su round
// trip can still answer. It is a variable only so a test can shorten the report interval.
var platformAutoRedirectProbeTimeout = 15 * time.Second

// platformAutoRedirectCapability is the cached answer to "does the platform own auto-redirect".
//
// # Why the constructor must not ask the platform directly
//
// On Android the answer is derived from RootClient.rootAvailable, and while that flow was still null
// the client blocked in runBlocking on the su round trip (PlatformInterfaceWrapper.kt). The answer
// was requested from the TUN constructor, so a cold start paid that round trip before sing-tun had
// built anything, and a device without root paid it only to fall back to the process-internal
// redirect. The capability is a property of the process, not of one construction.
//
// # The rules the cache keeps
//
//   - The constructor only reads `value`. An unresolved capability reads false and starts one
//     probe; it never waits for it. That is the documented default: the first construction after a
//     process start uses the process-internal path unless an earlier construction resolved it.
//
//   - Every construction re-probes, with AT MOST ONE probe in flight per platform interface. The
//     gate is `inflight`, and it is cleared in exactly one place: after the platform call actually
//     returns. A timeout does not clear it.
//
//     This is the audited regression. The probe used to be wrapped in a bound
//     (`select { case result := <-result: ... case <-time.After(timeout): ... }`), so the timeout
//     path returned, the worker stayed blocked inside the platform method, the wrapper cleared
//     `inflight` anyway, and the next construction - a service reload, or the next Box start -
//     started a SECOND real platform call on the same object. Each further rebuild added one. The
//     platform method takes no context, so it cannot be cancelled: the only honest way to keep
//     "one probe" is to leave the slot occupied until it comes back. A probe that never returns
//     therefore disables further probes for that object - one orphaned call and one entry, not an
//     accumulating pile - while the cached answer keeps being read.
//
//   - Failure and timeout policy, spelled out because the audit found it implicit. `value` is the
//     LAST KNOWN answer, not the result of the newest probe: it is written only when a probe
//     returns without an error, so an error - and the overdue report for a call that has not
//     returned is not an error at all - leaves the cached value exactly as it was. An already-true
//     answer therefore stays true across a slow probe: one slow su round trip is not evidence that
//     root is gone, and dropping to the process-internal redirect would downgrade a working
//     platform path in the middle of a run. Only a probe that RETURNS false can flip it, and that
//     is deliberate. An already-false answer stays false; false is also the first-use default (the
//     zero value). A failed probe is logged once per attempt - not once per construction - and is
//     retried by the next construction, but only after the failed call has returned.
//
//   - Lifecycle is NOT reference-driven. An entry is keyed by the platform wrapper and OUTLIVES the
//     Inbounds that resolved through it: the daemon reloads a whole Box by closing the old instance
//     (daemon/started_service.go:684) and then building the new one (:763) with the SAME wrapper
//     registered by NewCommandServer, so dropping the entry at Close would throw away a capability
//     the process already resolved and downgrade the reload to the process-internal redirect - the
//     audited regression of the third review.
//
//     Reclamation is bounded and it is re-checked on insertion, probe publication and release, not
//     only on insertion: probes that all start while the cache is over its bound have no eviction
//     candidate until they finish, and references are returned after the insertions that made the
//     burst. Only unreferenced, finished entries are evicted, nothing in flight and nothing a live
//     Inbound still holds; a release skips its own entry for that pass so the close-then-build
//     window can read the warm answer. The cache may therefore exceed
//     platformAutoRedirectCapabilityCapacity while probes run or while wrappers are in use, and
//     settles back to the bound once those are finished and released.
type platformAutoRedirectCapability struct {
	// key is the platform interface this entry is stored under.
	key adapter.PlatformInterface
	// value is the last answer a probe RECEIVED.
	value bool
	// inflight is true from the moment a probe is started until the platform call returns - not
	// until the overdue timer fires.
	inflight bool
	// prepared records that an explicit preparation completed without an error. Android Root
	// Auto Redirect consumes this answer in the TUN constructor instead of reading the
	// background-probe cache: the constructor must not decide from an answer that was never
	// bound to this start.
	prepared bool
	// prepareErr is the error the explicit preparation received. A prepared false with a nil
	// error means the platform answered "no"; a non-nil error means "could not find out" and is
	// never flattened into the process-internal path.
	prepareErr error
	// preparedAt is when the successful preparation was published. An answer is only valid for
	// platformAutoRedirectPrepareTTL: a root grant or revocation while the app is alive must be
	// confirmed again for the next start.
	preparedAt time.Time
	// preparedToken binds the ready answer to one apply. The daemon stores the token on the
	// service and the constructor receives it through the Box context; a stale answer from a
	// cancelled request or an older configuration therefore cannot be consumed.
	preparedToken string
	// prepareGeneration invalidates a preparation whose platform call returned after the
	// preparation itself timed out. Only the newest generation may publish.
	prepareGeneration uint64
	// refs counts the Inbounds that currently hold this entry. It never decides whether the entry is
	// removed; it only moves a LIVE wrapper out of the eviction path.
	refs int
	// lastUsed is the cache sequence at the last acquire or probe publication, which is what LRU
	// eviction orders by.
	lastUsed uint64
}

// Android needs the explicit preparation path: the platform answer decides between the
// platform-owned RootService redirect and sing-tun's process-internal redirect, which requires
// uid 0. A non-root app process that takes the internal path fails in Start() with
// "auto_redirect requires root" after the whole service has been torn down. The preparation is
// therefore consumed by the constructor, not by Start.
//
// These are variables rather than constants so the unit tests can describe an Android process on
// a host without changing the production decision.
var (
	platformAutoRedirectRequiresPreparation = runtime.GOOS == "android"
	platformAutoRedirectProcessUID          = os.Getuid
	platformAutoRedirectPrepareTTL          = 2 * time.Minute
	platformAutoRedirectPrepareTimeout      = 12 * time.Second
)

func androidRootAutoRedirectNeedsPreparation() bool {
	return platformAutoRedirectRequiresPreparation && platformAutoRedirectProcessUID() != 0
}

// platformAutoRedirectCapabilityCapacity is the production bound on how many platform wrappers keep
// a cache entry.
//
// Entries must outlive the Inbounds that used them (see the lifecycle rule above), so the map cannot
// be reclaimed by reference count. The bound is what keeps a process that reloads Boxes - each with a
// fresh NewCommandServer wrapper - from retaining one entry per reload for its lifetime.
//
// It is a constant rather than a mutable package variable: the cache re-checks the bound from the
// probe goroutines (publish) and from Close (release), so a mutable default would be read
// concurrently with a test changing it. The cache carries its own capacity field instead, which is
// guarded by the same lock as the entries; tests may shrink that field under the lock.
const platformAutoRedirectCapabilityCapacity = 8

// platformAutoRedirectCapabilityCache is the per-wrapper cache plus the in-flight state. Every field
// is guarded by access: a lookup, a probe publication, a release and an eviction are serialized, so
// one wrapper can never have two probes running and an entry with a running call can never be
// evicted.
type platformAutoRedirectCapabilityCache struct {
	access   sync.Mutex
	capacity int
	sequence uint64
	entries  map[adapter.PlatformInterface]*platformAutoRedirectCapability
}

var platformAutoRedirectCache = &platformAutoRedirectCapabilityCache{
	capacity: platformAutoRedirectCapabilityCapacity,
	entries:  make(map[adapter.PlatformInterface]*platformAutoRedirectCapability),
}

// platformAutoRedirectPins counts the handoff protections held for a platform wrapper.
//
// A whole-Box reload closes the old instance and then builds the replacement from the SAME wrapper
// (daemon/started_service.go). A probe for that wrapper can publish in between, and that publication
// would otherwise reclaim the entry the rebuild is about to read. The daemon pins the wrapper across
// the window and releases the pin on every exit - success, build failure, interrupted start,
// recovery, service shutdown - so the entry stays while the refresh still updates its answer.
//
// The counter is separate from the cache entries because a pin can be taken before a replacement Box
// exists, and it must be releasable even when no entry was ever created. Pins nest, so a caller that
// pins twice must unpin twice.
var platformAutoRedirectPins = struct {
	access sync.Mutex
	counts map[adapter.PlatformInterface]int
}{counts: make(map[adapter.PlatformInterface]int)}

// platformAutoRedirectPinEligible reports whether the wrapper can be used as a map key at all. A
// non-comparable interface has no cache entry either, so it has nothing to protect.
func platformAutoRedirectPinEligible(platformInterface adapter.PlatformInterface) bool {
	return platformInterface != nil && reflect.TypeOf(platformInterface).Comparable()
}

// PinPlatformAutoRedirect protects the capability entry for platformInterface from eviction while a
// service handoff is in progress. The probe still publishes, so the answer keeps improving during the
// window; only reclamation is suspended.
//
// The caller must pair it with UnpinPlatformAutoRedirect on every path - success, failure, interrupt
// and shutdown. The daemon's reload path does that with a deferred release.
func PinPlatformAutoRedirect(platformInterface adapter.PlatformInterface) {
	if !platformAutoRedirectPinEligible(platformInterface) {
		return
	}
	platformAutoRedirectPins.access.Lock()
	platformAutoRedirectPins.counts[platformInterface]++
	platformAutoRedirectPins.access.Unlock()
}

// UnpinPlatformAutoRedirect releases one protection taken by PinPlatformAutoRedirect and re-checks
// the cache bound: a pinned entry may have been the only thing keeping the cache over capacity.
//
// The pin lock is released before the cache is swept, which keeps lock ordering (cache -> pins in
// eviction, pins -> cache only after the pin lock is dropped) acyclic.
func UnpinPlatformAutoRedirect(platformInterface adapter.PlatformInterface) {
	if !platformAutoRedirectPinEligible(platformInterface) {
		return
	}
	platformAutoRedirectPins.access.Lock()
	if count := platformAutoRedirectPins.counts[platformInterface]; count > 1 {
		platformAutoRedirectPins.counts[platformInterface] = count - 1
	} else {
		delete(platformAutoRedirectPins.counts, platformInterface)
	}
	platformAutoRedirectPins.access.Unlock()
	// evictLocked reads the entry map, so the cache lock has to be held here as well: a release can
	// drop the pin while a background probe is publishing, and the sweep would then walk the map the
	// publisher is writing.
	platformAutoRedirectCache.access.Lock()
	platformAutoRedirectCache.evictLocked(nil)
	platformAutoRedirectCache.access.Unlock()
}

// PlatformAutoRedirectPinCount reports the handoff protections currently held for platformInterface.
// It exists for the daemon's tests and for diagnostics; zero means the wrapper is evictable again.
func PlatformAutoRedirectPinCount(platformInterface adapter.PlatformInterface) int {
	if !platformAutoRedirectPinEligible(platformInterface) {
		return 0
	}
	platformAutoRedirectPins.access.Lock()
	defer platformAutoRedirectPins.access.Unlock()
	return platformAutoRedirectPins.counts[platformInterface]
}

// platformAutoRedirectPinned reports whether one wrapper is currently pinned.
func platformAutoRedirectPinned(platformInterface adapter.PlatformInterface) bool {
	return PlatformAutoRedirectPinCount(platformInterface) > 0
}

// The two auto-redirect constructors the block below chooses between are variables so a test can
// observe WHICH branch the constructor committed to without the host's nftables or SO_MARK support.
// They hold the production constructors at every other time.
var (
	autoRedirectPlatformConstructor = newPlatformAutoRedirect
	autoRedirectTunConstructor      = tun.NewAutoRedirect
)

// platformAutoRedirectCapabilityValue returns the cached capability answer, takes one reference on
// the entry that supplied it, and starts a background probe when none is running. It is called from
// the TUN constructor and must never wait on the platform.
//
// The returned reference is released by Inbound.Close, or by the constructor's error path when no
// Inbound is returned; releasing only forgets the reference, it does not remove the entry. A nil
// capability means there is nothing to release: no platform interface, or one that cannot be a map
// key and is therefore probed without caching.
func platformAutoRedirectCapabilityValue(platformInterface adapter.PlatformInterface, logger log.ContextLogger) (bool, *platformAutoRedirectCapability) {
	if platformInterface == nil {
		return false, nil
	}
	if !reflect.TypeOf(platformInterface).Comparable() {
		// The interface cannot be a map key, so there is nothing to cache it by and nothing to
		// release. Probing it in the background still keeps this call from waiting.
		timeout := platformAutoRedirectProbeTimeout
		go probePlatformAutoRedirectCapability(nil, nil, platformInterface, logger, timeout)
		return false, nil
	}
	return platformAutoRedirectCache.acquire(platformInterface, logger)
}

// acquire returns the cached answer for this wrapper, takes a reference on its entry and starts the
// next probe when nothing is in flight.
func (c *platformAutoRedirectCapabilityCache) acquire(platformInterface adapter.PlatformInterface, logger log.ContextLogger) (bool, *platformAutoRedirectCapability) {
	c.access.Lock()
	defer c.access.Unlock()
	if capability, loaded := c.entries[platformInterface]; loaded {
		c.touchLocked(capability)
		capability.refs++
		value := capability.value
		if !capability.inflight {
			capability.inflight = true
			timeout := platformAutoRedirectProbeTimeout
			go probePlatformAutoRedirectCapability(c, capability, platformInterface, logger, timeout)
		}
		return value, capability
	}
	capability := &platformAutoRedirectCapability{key: platformInterface, refs: 1, inflight: true}
	c.touchLocked(capability)
	c.entries[platformInterface] = capability
	c.evictLocked(nil)
	timeout := platformAutoRedirectProbeTimeout
	go probePlatformAutoRedirectCapability(c, capability, platformInterface, logger, timeout)
	return false, capability
}

// touchLocked records a use of capability for LRU eviction.
func (c *platformAutoRedirectCapabilityCache) touchLocked(capability *platformAutoRedirectCapability) {
	c.sequence++
	capability.lastUsed = c.sequence
}

// release forgets one Inbound's reference and then re-checks the cache bound. The entry stays: a
// serial reload resolves the same wrapper after the old Inbound is closed, and its warm answer is
// what keeps the platform path. The released entry is protected from this pass only, because the
// production order is close-then-build (daemon/started_service.go:684 then :763) and reclaiming it in
// the same instant would guarantee the reload reads the default; it remains a candidate for the next
// insertion, probe publication or release.
func (c *platformAutoRedirectCapabilityCache) release(capability *platformAutoRedirectCapability) {
	c.access.Lock()
	if capability.refs > 0 {
		capability.refs--
	}
	c.evictLocked(capability)
	c.access.Unlock()
}

// publish records what one probe learned and frees the in-flight slot. An error leaves the cached
// value untouched (last-known semantics).
//
// The publication also re-checks the cache bound: eviction used to run only on insertion, so a burst
// of probes that all started while the cache was already over capacity had no candidate at insert
// time and nothing ever reclaimed them after they finished.
//
// The publishing entry itself is skipped for this pass. Without that, a probe that finishes after its
// Inbound closed (exactly the window between the daemon's close and the replacement build) would be
// the only reclaimable entry and would evict the warm answer the rebuild is about to read. It remains
// a candidate for the next insertion, publication, release or unpin.
func (c *platformAutoRedirectCapabilityCache) publish(capability *platformAutoRedirectCapability, value bool, ok bool) {
	c.access.Lock()
	capability.inflight = false
	if ok {
		capability.value = value
	}
	c.touchLocked(capability)
	c.evictLocked(capability)
	c.access.Unlock()
}

// evictLocked drops least-recently-used unreferenced entries until the cache is back within
// capacity.
//
// Three protections are absolute:
//   - an entry with a platform call in flight is never evicted: it is the only record that the call
//     is running, so removing it would let the next construction start a second one;
//   - an entry a live Inbound still references is never evicted. Its wrapper is alive and may be the
//     one the daemon rebuilds, so reclaiming it would discard a capability the process already
//     resolved;
//   - an entry whose wrapper is pinned is never evicted. The daemon pins the wrapper for the whole
//     close-to-build handoff, where a background publication would otherwise reclaim the entry the
//     rebuild is about to read.
//
// If every remaining entry is protected the cache is allowed to exceed the capacity: probes that have
// not returned, wrappers that are in use and handoffs that are in progress are all temporary.
// Convergence is not left to the next insertion - publish and release call this function too, and
// unpin does as well - so the cache returns to capacity once the probes finish, the references are
// returned and the handoff is over.
//
// protected is the entry that triggered this pass; see release and publish for why each event skips
// its own entry once.
func (c *platformAutoRedirectCapabilityCache) evictLocked(protected *platformAutoRedirectCapability) {
	capacity := c.capacity
	if capacity < 1 {
		capacity = 1
	}
	for len(c.entries) > capacity {
		victim := c.evictionCandidateLocked(protected)
		if victim == nil {
			return
		}
		delete(c.entries, victim.key)
	}
}

func (c *platformAutoRedirectCapabilityCache) evictionCandidateLocked(protected *platformAutoRedirectCapability) *platformAutoRedirectCapability {
	var victim *platformAutoRedirectCapability
	for _, candidate := range c.entries {
		if candidate == protected || candidate.inflight || candidate.refs > 0 || platformAutoRedirectPinned(candidate.key) {
			continue
		}
		if victim == nil || candidate.lastUsed < victim.lastUsed {
			victim = candidate
		}
	}
	return victim
}

// cached returns the entry for platformInterface without taking a reference. It exists for tests
// that observe the cache.
func (c *platformAutoRedirectCapabilityCache) cached(platformInterface adapter.PlatformInterface) *platformAutoRedirectCapability {
	c.access.Lock()
	defer c.access.Unlock()
	return c.entries[platformInterface]
}

// entryCount returns the number of cached wrappers. It exists for tests that observe the bound.
func (c *platformAutoRedirectCapabilityCache) entryCount() int {
	c.access.Lock()
	defer c.access.Unlock()
	return len(c.entries)
}

// releasePlatformCapability drops the reference this Inbound took, if any. It is called from Close
// and from the constructor's error paths, and it is idempotent: the pointer is swapped out first, so
// a second Close cannot release twice.
func (t *Inbound) releasePlatformCapability() {
	capability := t.platformCapability.Swap(nil)
	if capability != nil {
		platformAutoRedirectCache.release(capability)
	}
}

// probePlatformAutoRedirectCapability runs one probe and publishes what it learned. It is the only
// writer of `value` and the only clearer of `inflight`, and the clear happens after the platform
// call returns - never on the timer below - so a second probe cannot start while this one runs.
func probePlatformAutoRedirectCapability(cache *platformAutoRedirectCapabilityCache, capability *platformAutoRedirectCapability, platformInterface adapter.PlatformInterface, logger log.ContextLogger, timeout time.Duration) {
	// The timer only REPORTS. The attempt ends when the platform call returns, however long that
	// takes; see platformAutoRedirectCapability for the audited overlap this prevents.
	returned := make(chan struct{})
	watchdog := time.AfterFunc(timeout, func() {
		select {
		case <-returned:
			return
		default:
			logger.Error("probe platform auto-redirect: still running after ", timeout,
				"; the next probe waits for it to return")
		}
	})
	value, err := probePlatformAutoRedirectOnce(platformInterface)
	close(returned)
	watchdog.Stop()
	if capability != nil {
		// Last-known-value semantics: an error leaves the previous answer in place, and so does an
		// overdue call that is still running.
		cache.publish(capability, value, err == nil)
	}
	if err != nil {
		logger.Error("probe platform auto-redirect: ", err)
	}
}

// probePlatformAutoRedirectOnce performs the platform call and turns a panic into an error. The
// implementation is foreign code - on Android a gomobile proxy whose Kotlin side can throw - and an
// exception escaping here would take the process down from a background probe the constructor never
// asked to complete.
func probePlatformAutoRedirectOnce(platformInterface adapter.PlatformInterface) (value bool, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			value = false
			err = E.New("probe panicked: ", recovered)
		}
	}()
	if prober, isProber := platformInterface.(platformAutoRedirectProber); isProber {
		return prober.ProbePlatformAutoRedirect()
	}
	return platformInterface.UsePlatformAutoRedirect(), nil
}

// platformAutoRedirectPreparer is the explicit Android preparation path. It is an OPTIONAL
// interface, deliberately separate from adapter.PlatformInterface: adding a required method there
// would break every existing client conformance (the ABI guard exists for exactly that failure).
// The libbox wrapper implements this method by delegating to the preparer the bound client attaches
// with CommandServer.SetPlatformAutoRedirectPreparer.
type platformAutoRedirectPreparer interface {
	PreparePlatformAutoRedirect() (int32, error)
}

// The preparation result is a small closed vocabulary instead of a bool: "the platform said no",
// "the user denied it", "it timed out" and "the Root service disconnected" have different user
// actions, and flattening them into false is what made the original failure unreadable.
const (
	platformAutoRedirectPrepared      int32 = 0
	platformAutoRedirectNoRoot        int32 = 1
	platformAutoRedirectDenied        int32 = 2
	platformAutoRedirectTimedOut      int32 = 3
	platformAutoRedirectBinderFell    int32 = 4
	platformAutoRedirectUnknown       int32 = 5
	platformAutoRedirectPreparerError int32 = -1
)

func platformAutoRedirectPreparationError(code int32) error {
	switch code {
	case platformAutoRedirectNoRoot:
		return E.New("root auto-redirect is unavailable: the device does not provide a Root service")
	case platformAutoRedirectDenied:
		return E.New("root auto-redirect was denied: the Root authorization was refused")
	case platformAutoRedirectTimedOut:
		return E.New("root auto-redirect timed out: no Root authorization or Root service within the budget")
	case platformAutoRedirectBinderFell:
		return E.New("root auto-redirect is unavailable: the Root service disconnected")
	case platformAutoRedirectUnknown:
		return E.New("root auto-redirect could not be confirmed: the Root authorization state is unknown")
	default:
		return E.New("root auto-redirect preparation returned an unknown result: ", code)
	}
}

// The token binds a preparation to one apply: the daemon prepares for the target configuration,
// stores the token on the service, and the constructor receives the same token through the Box
// context. A stale preparation from a cancelled apply or an older service therefore cannot be
// consumed by the next build.
type platformAutoRedirectTokenKey struct{}

func ContextWithPlatformAutoRedirectToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, platformAutoRedirectTokenKey{}, token)
}

func PlatformAutoRedirectTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(platformAutoRedirectTokenKey{}).(string)
	return token
}

// A configuration check parses and builds a Box to validate its shape; it must never request Root
// or consume a preparation. It runs on the stub platform and does not start the Box, so the legacy
// capability path is safe there and keeps profile validation independent from the Root lifecycle.
type platformAutoRedirectConfigCheckKey struct{}

func ContextWithPlatformAutoRedirectConfigCheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, platformAutoRedirectConfigCheckKey{}, true)
}

func PlatformAutoRedirectConfigCheckFromContext(ctx context.Context) bool {
	value, _ := ctx.Value(platformAutoRedirectConfigCheckKey{}).(bool)
	return value
}

// PreparePlatformAutoRedirect resolves the Root capability for the start that is about to build a
// TUN. It is called by the daemon BEFORE the healthy instance is closed. A non-ready result is an
// error here, not a value the constructor later discovers: closing the old instance and then
// failing the new build would destroy a working service on behalf of a start that cannot succeed.
//
// The platform call is bounded. The timeout only abandons the wait; the platform call keeps running
// (it has no context), so a newer preparation invalidates its publication with prepareGeneration.
func PreparePlatformAutoRedirect(platformInterface adapter.PlatformInterface, token string) error {
	if platformInterface == nil {
		return E.New("platform auto-redirect: no platform interface")
	}
	if token == "" {
		return E.New("platform auto-redirect: a preparation token is required")
	}
	var (
		capability *platformAutoRedirectCapability
		generation uint64
	)
	if reflect.TypeOf(platformInterface).Comparable() {
		platformAutoRedirectCache.access.Lock()
		capability = platformAutoRedirectCache.entries[platformInterface]
		if capability == nil {
			capability = &platformAutoRedirectCapability{key: platformInterface}
			platformAutoRedirectCache.entries[platformInterface] = capability
			platformAutoRedirectCache.touchLocked(capability)
			platformAutoRedirectCache.evictLocked(nil)
		} else {
			platformAutoRedirectCache.touchLocked(capability)
		}
		capability.prepareGeneration++
		generation = capability.prepareGeneration
		capability.prepared = false
		capability.preparedToken = ""
		capability.prepareErr = nil
		platformAutoRedirectCache.access.Unlock()
	}
	type outcome struct {
		code int32
		err  error
	}
	result := make(chan outcome, 1)
	go func() {
		var (
			code int32
			err  error
		)
		if preparer, isPreparer := platformInterface.(platformAutoRedirectPreparer); isPreparer {
			code, err = preparer.PreparePlatformAutoRedirect()
		} else {
			// Compatibility for an embedder that has not attached the explicit preparer. The
			// boolean query cannot classify a failure, so a false is a hard non-ready result and
			// the daemon keeps the running instance.
			if platformInterface.UsePlatformAutoRedirect() {
				code = platformAutoRedirectPrepared
			} else {
				code = platformAutoRedirectNoRoot
			}
		}
		result <- outcome{code: code, err: err}
	}()
	select {
	case prepared := <-result:
		var prepareErr error
		switch {
		case prepared.err != nil:
			prepareErr = E.Cause(prepared.err, "prepare root auto-redirect")
		case prepared.code != platformAutoRedirectPrepared:
			prepareErr = platformAutoRedirectPreparationError(prepared.code)
		}
		if capability != nil {
			platformAutoRedirectCache.access.Lock()
			if capability.prepareGeneration == generation {
				if prepareErr != nil {
					capability.prepared = false
					capability.prepareErr = prepareErr
					capability.preparedAt = time.Time{}
				} else {
					capability.prepared = true
					capability.prepareErr = nil
					capability.value = true
					capability.preparedAt = time.Now()
					capability.preparedToken = token
				}
			}
			platformAutoRedirectCache.access.Unlock()
		}
		return prepareErr
	case <-time.After(platformAutoRedirectPrepareTimeout):
		timeoutErr := platformAutoRedirectPreparationError(platformAutoRedirectTimedOut)
		if capability != nil {
			platformAutoRedirectCache.access.Lock()
			if capability.prepareGeneration == generation {
				capability.prepared = false
				capability.prepareErr = timeoutErr
				capability.preparedToken = ""
				capability.prepareGeneration++
			}
			platformAutoRedirectCache.access.Unlock()
		}
		return timeoutErr
	}
}

// consumePreparedPlatformAutoRedirect takes the READY answer prepared for this exact start. The
// token must match; a preparation for another config or a cancelled request is not usable. Only a
// ready answer is stored, so this function has no "false" return.
func consumePreparedPlatformAutoRedirect(platformInterface adapter.PlatformInterface, token string) (*platformAutoRedirectCapability, error) {
	if platformInterface == nil {
		return nil, E.New("platform auto-redirect: no platform interface")
	}
	if token == "" {
		return nil, E.New("root auto-redirect was not prepared for this start: no preparation token")
	}
	if !reflect.TypeOf(platformInterface).Comparable() {
		return nil, E.New("root auto-redirect was not prepared for this start: the platform interface cannot carry a preparation")
	}
	platformAutoRedirectCache.access.Lock()
	capability := platformAutoRedirectCache.entries[platformInterface]
	if capability == nil {
		platformAutoRedirectCache.access.Unlock()
		return nil, E.New("root auto-redirect was not prepared for this start")
	}
	if capability.prepareErr != nil {
		err := capability.prepareErr
		capability.prepareErr = nil
		platformAutoRedirectCache.access.Unlock()
		return nil, E.Cause(err, "prepare root auto-redirect")
	}
	if !capability.prepared || capability.preparedToken != token {
		platformAutoRedirectCache.access.Unlock()
		return nil, E.New("root auto-redirect was not prepared for this start")
	}
	if time.Since(capability.preparedAt) > platformAutoRedirectPrepareTTL {
		capability.prepared = false
		capability.preparedToken = ""
		platformAutoRedirectCache.access.Unlock()
		return nil, E.New("root auto-redirect preparation expired; retry the start")
	}
	capability.prepared = false
	capability.preparedToken = ""
	capability.refs++
	platformAutoRedirectCache.touchLocked(capability)
	platformAutoRedirectCache.access.Unlock()
	return capability, nil
}

// RecheckPreparedPlatformAutoRedirect re-asks the platform immediately before the daemon closes
// the healthy instance. The first preparation can be seconds old; a Binder that died or was
// replaced in between must not let the close proceed on a stale answer. The recheck keeps the
// prepared answer only if the platform still returns ready for the same token.
func RecheckPreparedPlatformAutoRedirect(platformInterface adapter.PlatformInterface, token string) error {
	if platformInterface == nil {
		return E.New("platform auto-redirect: no platform interface")
	}
	if token == "" {
		return E.New("root auto-redirect was not prepared for this start: no preparation token")
	}
	if reflect.TypeOf(platformInterface).Comparable() {
		platformAutoRedirectCache.access.Lock()
		capability := platformAutoRedirectCache.entries[platformInterface]
		if capability == nil || !capability.prepared || capability.preparedToken != token {
			platformAutoRedirectCache.access.Unlock()
			return E.New("root auto-redirect was not prepared for this start")
		}
		platformAutoRedirectCache.access.Unlock()
	}
	var (
		code int32
		err  error
	)
	if preparer, isPreparer := platformInterface.(platformAutoRedirectPreparer); isPreparer {
		code, err = preparer.PreparePlatformAutoRedirect()
	} else {
		if platformInterface.UsePlatformAutoRedirect() {
			code = platformAutoRedirectPrepared
		} else {
			code = platformAutoRedirectNoRoot
		}
	}
	if err == nil && code == platformAutoRedirectPrepared {
		return nil
	}
	if err == nil {
		err = platformAutoRedirectPreparationError(code)
	} else {
		err = E.Cause(err, "recheck root auto-redirect")
	}
	ReleasePreparedPlatformAutoRedirect(platformInterface, token)
	return err
}

// ReleasePreparedPlatformAutoRedirect clears a preparation that was not consumed by a
// constructor. It is deliberately a no-op after consumption: the capability reference is then
// owned by the Inbound and released by Inbound.Close.
func ReleasePreparedPlatformAutoRedirect(platformInterface adapter.PlatformInterface, token string) {
	if platformInterface == nil || !reflect.TypeOf(platformInterface).Comparable() {
		return
	}
	platformAutoRedirectCache.access.Lock()
	if capability := platformAutoRedirectCache.entries[platformInterface]; capability != nil {
		if capability.prepared && capability.preparedToken == token {
			capability.prepared = false
			capability.preparedToken = ""
			capability.prepareErr = nil
			capability.preparedAt = time.Time{}
		}
	}
	platformAutoRedirectCache.access.Unlock()
}

func NewInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TunInboundOptions) (adapter.Inbound, error) {
	//nolint:staticcheck
	if len(options.Inet4Address) > 0 || len(options.Inet6Address) > 0 ||
		len(options.Inet4RouteAddress) > 0 || len(options.Inet6RouteAddress) > 0 ||
		len(options.Inet4RouteExcludeAddress) > 0 || len(options.Inet6RouteExcludeAddress) > 0 {
		return nil, E.New("legacy tun address fields are deprecated in sing-box 1.10.0 and removed in sing-box 1.12.0")
	}
	//nolint:staticcheck
	if options.GSO {
		return nil, E.New("GSO option in tun is deprecated in sing-box 1.11.0 and removed in sing-box 1.12.0")
	}
	//nolint:staticcheck
	if options.InboundOptions != (option.InboundOptions{}) {
		return nil, E.New("legacy inbound fields are deprecated in sing-box 1.11.0 and removed in sing-box 1.13.0, checkout migration: https://sing-box.sagernet.org/en/docs/migration/#migrate-legacy-inbound-fields-to-rule-actions")
	}
	if options.Stack != "" {
		deprecated.Report(ctx, deprecated.OptionTunStack)
	}
	stack := options.Stack
	if warning := loopbackStackWarning(options.Stack, len(options.LoopbackAddress), C.IsIos); warning != "" {
		logger.Warn(warning)
	}

	address := options.Address
	inet4Address := common.Filter(address, func(it netip.Prefix) bool {
		return it.Addr().Is4()
	})
	inet6Address := common.Filter(address, func(it netip.Prefix) bool {
		return it.Addr().Is6()
	})

	routeAddress := options.RouteAddress
	inet4RouteAddress := common.Filter(routeAddress, func(it netip.Prefix) bool {
		return it.Addr().Is4()
	})
	inet6RouteAddress := common.Filter(routeAddress, func(it netip.Prefix) bool {
		return it.Addr().Is6()
	})

	routeExcludeAddress := options.RouteExcludeAddress
	inet4RouteExcludeAddress := common.Filter(routeExcludeAddress, func(it netip.Prefix) bool {
		return it.Addr().Is4()
	})
	inet6RouteExcludeAddress := common.Filter(routeExcludeAddress, func(it netip.Prefix) bool {
		return it.Addr().Is6()
	})

	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	usePlatformInterface := platformInterface != nil && platformInterface.UsePlatformInterface()
	if options.NetNs != "" && !C.IsLinux {
		return nil, E.New("`netns` is only supported on Linux")
	}
	// The App Store build may not configure a loopback address, and this is the only place that
	// can refuse it. App Review reads the TUN's declared routes as the app's own claim about what
	// it captures; a loopback route makes that claim broader than the product needs, and the
	// rejection has to happen at CONSTRUCTION so a configuration carrying one cannot reach a
	// started tunnel at all. Refusing it when the stack is opened would be too late: the tunnel
	// has already asked the system to route by then.
	//
	// The platform interface is nil for an embedder that never registered one, and that embedder
	// is not an App Store build, so the nil check is part of the contract rather than defensive
	// padding. Every non-App-Store platform (macOS, TestFlight, DEBUG, JAILBREAK, the self-sign
	// Release) answers false and keeps the historical behaviour.
	if len(options.LoopbackAddress) > 0 && platformInterface != nil && platformInterface.UnderAppStore() {
		return nil, E.New("`loopback_address` is not available in App Store builds")
	}
	if options.FileDescriptor != 0 {
		if !C.IsLinux {
			return nil, E.New("`file_descriptor` is only supported on Linux")
		}
		if usePlatformInterface {
			return nil, E.New("`file_descriptor` is conflict with platform interface")
		}
		if options.InterfaceName != "" {
			return nil, E.New("`file_descriptor` is conflict with `interface_name`")
		}
		if options.NetNs != "" {
			return nil, E.New("`file_descriptor` is conflict with `netns`")
		}
		if options.AutoRoute {
			return nil, E.New("`file_descriptor` is conflict with `auto_route`")
		}
		if options.AutoRedirect {
			return nil, E.New("`file_descriptor` is conflict with `auto_redirect`")
		}
		if options.MultiQueue {
			return nil, E.New("`file_descriptor` is conflict with `multi_queue`")
		}
	}
	tunMTU := options.MTU
	if tunMTU == 0 {
		if platformInterface != nil && platformInterface.UnderNetworkExtension() {
			// In Network Extension, when MTU exceeds 4064 (4096-UTUN_IF_HEADROOM_SIZE), the performance of tun will drop significantly, which may be a system bug.
			tunMTU = 4064
		} else if C.IsAndroid {
			// Some Android devices report ENOBUFS when using MTU 65535
			tunMTU = 9000
		} else {
			tunMTU = 65535
		}
	}
	var enableGSO bool
	if C.IsLinux && !usePlatformInterface {
		switch options.Stack {
		case "", "go", "gvisor":
			enableGSO = tunMTU < 49152
		}
	}
	if options.MultiQueue {
		if !C.IsLinux || usePlatformInterface {
			return nil, E.New("`multi_queue` is only supported on Linux")
		}
		switch options.Stack {
		case "", "go":
		default:
			return nil, E.New("`multi_queue` requires sing-tun's own TCP/IP stack, remove `stack` to use it")
		}
	}
	var udpTimeout time.Duration
	if options.UDPTimeout != 0 {
		udpTimeout = time.Duration(options.UDPTimeout)
	} else {
		udpTimeout = C.UDPTimeout
	}
	var err error
	includeUID := uidToRange(options.IncludeUID)
	if len(options.IncludeUIDRange) > 0 {
		includeUID, err = parseRange(includeUID, options.IncludeUIDRange)
		if err != nil {
			return nil, E.Cause(err, "parse include_uid_range")
		}
	}
	excludeUID := uidToRange(options.ExcludeUID)
	if len(options.ExcludeUIDRange) > 0 {
		excludeUID, err = parseRange(excludeUID, options.ExcludeUIDRange)
		if err != nil {
			return nil, E.Cause(err, "parse exclude_uid_range")
		}
	}

	tableIndex := ipRoute2TableIndex(options)
	ruleIndex := ipRoute2RuleIndex(options)
	autoRedirectFallbackRuleIndex := options.AutoRedirectFallbackRuleIndex
	if autoRedirectFallbackRuleIndex == 0 {
		autoRedirectFallbackRuleIndex = tun.DefaultIPRoute2AutoRedirectFallbackRuleIndex
	}
	nfQueue := options.AutoRedirectNFQueue
	if nfQueue == 0 {
		nfQueue = tun.DefaultAutoRedirectNFQueue
	}
	var includeMACAddress []net.HardwareAddr
	for i, macString := range options.IncludeMACAddress {
		mac, macErr := net.ParseMAC(macString)
		if macErr != nil {
			return nil, E.Cause(macErr, "parse include_mac_address[", i, "]")
		}
		includeMACAddress = append(includeMACAddress, mac)
	}
	var excludeMACAddress []net.HardwareAddr
	for i, macString := range options.ExcludeMACAddress {
		mac, macErr := net.ParseMAC(macString)
		if macErr != nil {
			return nil, E.Cause(macErr, "parse exclude_mac_address[", i, "]")
		}
		excludeMACAddress = append(excludeMACAddress, mac)
	}
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	inet4LoopbackAddress, inet6LoopbackAddress := SplitLoopbackAddresses(options.LoopbackAddress)
	inbound := &Inbound{
		tag:            tag,
		ctx:            ctx,
		router:         router,
		networkManager: networkManager,
		logger:         logger,
		tunOptions: tun.Options{
			Name:                                  options.InterfaceName,
			FileDescriptor:                        options.FileDescriptor,
			NetNs:                                 options.NetNs,
			MTU:                                   tunMTU,
			GSO:                                   enableGSO,
			MultiQueue:                            options.MultiQueue,
			Inet4Address:                          inet4Address,
			Inet6Address:                          inet6Address,
			DNSMode:                               options.DNSMode,
			DNSAddress:                            options.DNSAddress,
			AutoRoute:                             options.AutoRoute,
			IPRoute2TableIndex:                    tableIndex,
			IPRoute2RuleIndex:                     ruleIndex,
			IPRoute2AutoRedirectFallbackRuleIndex: autoRedirectFallbackRuleIndex,
			AutoRedirectInputMark:                 uint32(options.AutoRedirectInputMark),
			AutoRedirectOutputMark:                uint32(options.AutoRedirectOutputMark),
			AutoRedirectResetMark:                 uint32(options.AutoRedirectResetMark),
			AutoRedirectTProxyMark:                uint32(options.AutoRedirectTProxyMark),
			AutoRedirectNFQueue:                   nfQueue,
			ExcludeMPTCP:                          options.ExcludeMPTCP,
			Inet4LoopbackAddress:                  inet4LoopbackAddress,
			Inet6LoopbackAddress:                  inet6LoopbackAddress,
			StrictRoute:                           options.StrictRoute,
			IncludeInterface:                      options.IncludeInterface,
			ExcludeInterface:                      options.ExcludeInterface,
			Inet4RouteAddress:                     inet4RouteAddress,
			Inet6RouteAddress:                     inet6RouteAddress,
			Inet4RouteExcludeAddress:              inet4RouteExcludeAddress,
			Inet6RouteExcludeAddress:              inet6RouteExcludeAddress,
			IncludeUID:                            includeUID,
			ExcludeUID:                            excludeUID,
			IncludeAndroidUser:                    options.IncludeAndroidUser,
			IncludePackage:                        options.IncludePackage,
			ExcludePackage:                        options.ExcludePackage,
			IncludeMACAddress:                     includeMACAddress,
			ExcludeMACAddress:                     excludeMACAddress,
			InterfaceMonitor:                      networkManager.InterfaceMonitor(),
			Logger:                                logger,
			EXP_MultiPendingPackets:               C.IsDarwin,
		},
		udpTimeout:           udpTimeout,
		udpMapping:           tun.NATMapping(options.UDPMapping),
		udpFiltering:         tun.NATFiltering(options.UDPFiltering),
		udpNATMax:            options.UDPNATMax,
		stack:                stack,
		platformInterface:    platformInterface,
		usePlatformInterface: usePlatformInterface,
		platformOptions:      common.PtrValueOrDefault(options.Platform),
	}
	for _, routeAddressSet := range options.RouteAddressSet {
		ruleSet, loaded := router.RuleSet(routeAddressSet)
		if !loaded {
			return nil, E.New("parse route_address_set: rule-set not found: ", routeAddressSet)
		}
		inbound.routeRuleSet = append(inbound.routeRuleSet, ruleSet)
	}
	for _, routeExcludeAddressSet := range options.RouteExcludeAddressSet {
		ruleSet, loaded := router.RuleSet(routeExcludeAddressSet)
		if !loaded {
			return nil, E.New("parse route_exclude_address_set: rule-set not found: ", routeExcludeAddressSet)
		}
		inbound.routeExcludeRuleSet = append(inbound.routeExcludeRuleSet, ruleSet)
	}
	if options.AutoRedirect {
		if !options.AutoRoute {
			return nil, E.New("`auto_route` is required by `auto_redirect`")
		}
		inbound.tunOptions.AutoRedirectMarkMode = true
		var (
			usePlatformAutoRedirect bool
			platformCapability      *platformAutoRedirectCapability
		)
		if platformInterface != nil {
			if androidRootAutoRedirectNeedsPreparation() && !PlatformAutoRedirectConfigCheckFromContext(ctx) {
				preparedCapability, prepareErr := consumePreparedPlatformAutoRedirect(platformInterface, PlatformAutoRedirectTokenFromContext(ctx))
				if prepareErr != nil {
					return nil, E.Cause(prepareErr, "prepare root auto-redirect")
				}
				usePlatformAutoRedirect = true
				platformCapability = preparedCapability
			} else {
				usePlatformAutoRedirect, platformCapability = platformAutoRedirectCapabilityValue(platformInterface, logger)
			}
			inbound.platformCapability.Store(platformCapability)
		} else if androidRootAutoRedirectNeedsPreparation() && !PlatformAutoRedirectConfigCheckFromContext(ctx) {
			return nil, E.New("root auto-redirect was not prepared for this start: no platform interface")
		}
		inbound.usePlatformAutoRedirect = usePlatformAutoRedirect
		if usePlatformAutoRedirect {
			inbound.autoRedirect, err = autoRedirectPlatformConstructor(inbound)
		} else {
			disableNFTables, parseErr := strconv.ParseBool(os.Getenv("DISABLE_NFTABLES"))
			// The route and route_exclude rule sets are installed by the auto-redirect itself: it
			// owns the nftables sets (or, with iptables, the nfqueue destination filter) that have
			// to change when the rule set updates. Passing the accessor only when a rule set is
			// configured keeps `hasAddressFilter()` false otherwise - an empty include set means
			// "match everything", so a redirect without rule sets must not look at one at all.
			var routeAddressSet func() (include []netip.Prefix, exclude []netip.Prefix, err error)
			if len(inbound.routeRuleSet) > 0 || len(inbound.routeExcludeRuleSet) > 0 {
				routeAddressSet = func() ([]netip.Prefix, []netip.Prefix, error) {
					include, exclude := inbound.routeAddressSetPrefixes()
					return include, exclude, nil
				}
			}
			inbound.autoRedirect, err = autoRedirectTunConstructor(tun.AutoRedirectOptions{
				TunOptions:      &inbound.tunOptions,
				Context:         ctx,
				Handler:         (*autoRedirectHandler)(inbound),
				Logger:          logger,
				NetworkMonitor:  networkManager.NetworkMonitor(),
				InterfaceFinder: networkManager.InterfaceFinder(),
				TableName:       "sing-box",
				DisableNFTables: parseErr == nil && disableNFTables,
				RouteAddressSet: routeAddressSet,
			})
		}
		if err != nil {
			// The cache reference is released with the object that would have owned it: this
			// constructor returns no Inbound, so no Close will ever run for it.
			inbound.releasePlatformCapability()
			return nil, E.Cause(err, "initialize auto-redirect")
		}
		inbound.dnsHijackByPort = inbound.tunOptions.DNSModeOrDefault() == tun.DNSModeHijack
		if !usePlatformAutoRedirect && options.NetNs == "" {
			mark := inbound.tunOptions.AutoRedirectOutputMarkOrDefault()
			err = networkManager.RegisterAutoRedirectOutputMark(mark)
			if err != nil {
				// The redirect was built before the claim was attempted, and this constructor is
				// returning an error: nobody will ever receive the *Inbound, so nobody will ever call
				// Close on it and nobody else can release what the redirect holds. Without this the
				// already-created redirect - its nftables/iptables rules, its network monitor and its
				// goroutines - outlives the failed construction with no owner at all.
				//
				// The field is cleared so the object being abandoned cannot be closed twice if a
				// caller ever did reach it.
				redirect := inbound.autoRedirect
				inbound.autoRedirect = nil
				inbound.releasePlatformCapability()
				return nil, E.Errors(err, common.Close(redirect))
			}
			inbound.autoRedirectOutputMark = mark
			inbound.autoRedirectOutputMarkClaimed.Store(true)
		}
	}
	return inbound, nil
}

func uidToRange(uidList badoption.Listable[uint32]) []ranges.Range[uint32] {
	return common.Map(uidList, func(uid uint32) ranges.Range[uint32] {
		return ranges.NewSingle(uid)
	})
}

func parseRange(uidRanges []ranges.Range[uint32], rangeList []string) ([]ranges.Range[uint32], error) {
	for _, uidRange := range rangeList {
		if !strings.Contains(uidRange, ":") {
			return nil, E.New("missing ':' in range: ", uidRange)
		}
		subIndex := strings.Index(uidRange, ":")
		if subIndex == 0 {
			return nil, E.New("missing range start: ", uidRange)
		} else if subIndex == len(uidRange)-1 {
			return nil, E.New("missing range end: ", uidRange)
		}
		var start, end uint64
		var err error
		start, err = strconv.ParseUint(uidRange[:subIndex], 0, 32)
		if err != nil {
			return nil, E.Cause(err, "parse range start")
		}
		end, err = strconv.ParseUint(uidRange[subIndex+1:], 0, 32)
		if err != nil {
			return nil, E.Cause(err, "parse range end")
		}
		uidRanges = append(uidRanges, ranges.New(uint32(start), uint32(end)))
	}
	return uidRanges, nil
}

func (t *Inbound) Type() string {
	return C.TypeTun
}

func (t *Inbound) Tag() string {
	return t.tag
}

// isFlowCapable reports whether a registered component can hand a whole flow to the TUN, which is
// the capability the GSO / multi-pending-packets probe below is looking for.
func isFlowCapable(component any) bool {
	flowOutbound, isFlowOutbound := component.(adapter.FlowOutbound)
	return isFlowOutbound && flowOutbound.PreMatchFlow(N.NetworkTCP, netip.Addr{}) == adapter.PreMatchFlow
}

// setFlowCapability records, on the options the platform interface is built from, that a
// flow-capable component exists. The Linux and Darwin spellings are two names for the same probe.
func (t *Inbound) setFlowCapability() {
	if C.IsLinux {
		t.tunOptions.GSO = true
	} else {
		t.tunOptions.EXP_MultiPendingPackets = true
	}
}

func (t *Inbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		if err := t.configureDNSHijack(); err != nil {
			return err
		}
		// Transports are constructed before any component starts, so this is the earliest point at
		// which the FakeIP range is known. It is resolved once rather than per flow: the range is
		// fixed for the transport's lifetime, and a per-flow lookup would put a manager call on the
		// path this whole file exists to keep cheap.
		if t.fakeIPStore == nil {
			transportManager := service.FromContext[adapter.DNSTransportManager](t.ctx)
			if transportManager != nil {
				for _, transport := range transportManager.Transports() {
					if fakeIPTransport, isFakeIP := transport.(adapter.FakeIPTransport); isFakeIP {
						t.fakeIPStore = fakeIPTransport.Store()
						break
					}
				}
			}
		}
		// The retirement snapshot, resolved here for the same reason: it is a property of the
		// installation, not of a flow. A live store carries it (store + ledger + the durable record
		// when `store_fakeip` is on). With NO fakeip transport there is no store, and the durable
		// record in the cache file is the only surviving statement of a range this installation
		// issued from - see fakeIPPlaceholder.
		if t.fakeIPStore != nil {
			t.fakeIPRetired = adapter.FakeIPNormalizeRetiredIntervals(t.fakeIPStore.RetiredAddresses())
		} else if cacheFile := service.FromContext[adapter.CacheFile](t.ctx); cacheFile != nil {
			t.fakeIPRetired = adapter.FakeIPNormalizeRetiredIntervals(cacheFile.FakeIPRetired())
		}
	case adapter.StartStateStart:
		// The entry decision is taken FIRST, before any of the option-derived work below builds on
		// these options: the Android rules, the route-set prefixes appended further down, the
		// auto-redirect rules armed in PostStart and the stack all read this struct, and every one
		// of them must see the same interface. See entry_ipv6.go for the decision itself.
		t.applyEntryIPv6Presentment()
		if !t.usePlatformInterface &&
			((C.IsLinux && !t.tunOptions.GSO) || (C.IsDarwin && !t.tunOptions.EXP_MultiPendingPackets)) {
			// A manager can legitimately be absent from this context, and that is not an error: the
			// probe below asks whether some component can hand a whole flow to the TUN, so a context
			// with no outbound or endpoint registry simply has nothing to ask. Dereferencing the nil
			// crashed Start outright - MEASURED on the race gate as
			//
			//	panic: runtime error: invalid memory address or nil pointer dereference
			//	github.com/sagernet/sing-box/protocol/tun.(*Inbound).Start
			//		protocol/tun/inbound.go:549
			//
			// from a scope that registered neither manager. The Initialize stage above already
			// guards its own manager lookup this way; this stage was the one that did not.
			outboundManager := service.FromContext[adapter.OutboundManager](t.ctx)
			if outboundManager != nil {
				for _, outbound := range outboundManager.Outbounds() {
					if isFlowCapable(outbound) {
						t.setFlowCapability()
						break
					}
				}
			}
			endpointManager := service.FromContext[adapter.EndpointManager](t.ctx)
			if endpointManager != nil {
				for _, endpoint := range endpointManager.Endpoints() {
					if isFlowCapable(endpoint) {
						t.setFlowCapability()
						break
					}
				}
			}
		}
		if C.IsAndroid && t.platformInterface == nil && t.tunOptions.FileDescriptor == 0 {
			t.tunOptions.BuildAndroidRules(t.networkManager.PackageManager())
		}
		if t.tunOptions.Name == "" && t.tunOptions.FileDescriptor == 0 {
			t.tunOptions.Name = tun.CalculateInterfaceName("")
		}
		t.tunOptions.BridgeInterface = t.networkManager.BridgeInterfaces()
		if t.tunOptions.NetNs != "" {
			manager := service.FromContext[adapter.NetworkNamespaceManager](t.ctx)
			if manager != nil {
				t.tunOptions.NetNs = manager.ResolvePath(t.tunOptions.NetNs)
			}
		}
		var (
			routeAddressSet        []*netipx.IPSet
			routeExcludeAddressSet []*netipx.IPSet
		)
		if t.autoRedirect != nil || !t.usePlatformInterface {
			for _, routeRuleSet := range t.routeRuleSet {
				ipSets := routeRuleSet.ExtractIPSet()
				if len(ipSets) == 0 {
					t.logger.Warn("route_address_set: no destination IP CIDR rules found in rule-set: ", routeRuleSet.Name())
				}
				t.acquireRouteSetRef(routeRuleSet)
				routeAddressSet = append(routeAddressSet, ipSets...)
			}
			for _, routeExcludeRuleSet := range t.routeExcludeRuleSet {
				ipSets := routeExcludeRuleSet.ExtractIPSet()
				if len(ipSets) == 0 {
					t.logger.Warn("route_exclude_address_set: no destination IP CIDR rules found in rule-set: ", routeExcludeRuleSet.Name())
				}
				t.acquireRouteSetRef(routeExcludeRuleSet)
				routeExcludeAddressSet = append(routeExcludeAddressSet, ipSets...)
			}
			if t.autoRedirect != nil {
				t.routeAddressSetAccess.Lock()
				t.routeAddressSet = routeAddressSet
				t.routeExcludeAddressSet = routeExcludeAddressSet
				t.routeAddressSetAccess.Unlock()
				for _, routeRuleSet := range t.routeRuleSet {
					t.routeRuleSetCallback = append(t.routeRuleSetCallback, routeRuleSet.RegisterCallback(t.updateRouteAddressSet))
				}
				for _, routeExcludeRuleSet := range t.routeExcludeRuleSet {
					t.routeExcludeRuleSetCallback = append(t.routeExcludeRuleSetCallback, routeExcludeRuleSet.RegisterCallback(t.updateRouteAddressSet))
				}
			}
			// Hand the release to the Scope in the same breath as the acquisition.
			//
			// The product closes a Box by closing its Scope, and Scope.Close() runs the entries
			// handed to it through scope.Add - it never calls a component's Close() method. Storing
			// the elements here and releasing them from Close() left the Scope with no knowledge of
			// a resource Start had acquired, so on a real Box.Close() the callbacks were never
			// unregistered: every rule-set kept an observer pointed at a torn-down inbound for the
			// lifetime of the process.
			//
			// Registering here rather than at the end of the start sequence is deliberate. The
			// acquisition is what needs an owner, and every later step in Start and PostStart can
			// fail; an owner established at the acquisition covers all of those failures with the
			// Box's existing rollback (Box.Start closes the Scope when start() returns an error).
			//
			// It sits OUTSIDE the auto-redirect branch because Start takes the reference whether or
			// not an auto-redirect exists - a plain desktop TUN with route_address_set also reaches
			// this block - and a release registered only when callbacks were registered left those
			// references held for the lifetime of the process, so the rule-set could never drop its
			// rules. The references are the acquisition; the callbacks are a second, optional one.
			scope.Add(t.releaseRouteSetsCleanup)
		}
		var (
			tunInterface tun.Tun
			err          error
		)
		monitor := taskmonitor.New(t.logger, C.StartTimeout)
		tunOptions := t.tunOptions
		if t.autoRedirect == nil {
			// The prefixes are the SECOND place IPv6 can enter these options, after the leading
			// address lists that the entry decision already reduced, so the same decision has to be
			// applied here or a route_address_set would hand the platform the IPv6 routes the
			// decision just removed. See appendRouteSetPrefixes.
			appendRouteSetPrefixes(&tunOptions, routeAddressSet, routeExcludeAddressSet, t.entryIPv4Only)
		}
		if t.usePlatformAutoRedirect {
			tunOptions.Inet4RouteAddress = nil
			tunOptions.Inet6RouteAddress = nil
			tunOptions.Inet4RouteExcludeAddress = nil
			tunOptions.Inet6RouteExcludeAddress = nil
		}
		if t.usePlatformAutoRedirect {
			tunOptions.Inet4RouteAddress = nil
			tunOptions.Inet6RouteAddress = nil
			tunOptions.Inet4RouteExcludeAddress = nil
			tunOptions.Inet6RouteExcludeAddress = nil
		}
		monitor.Start("open interface")
		if t.usePlatformInterface {
			tunInterface, err = t.platformInterface.OpenInterface(&tunOptions, t.platformOptions)
		} else if tunOptions.FileDescriptor != 0 {
			tunInterface, tunOptions.Name, err = openFileDescriptorTUN(tunOptions)
		} else {
			tunInterface, err = tun.New(tunOptions)
		}
		monitor.Finish()
		if err != nil {
			return E.Cause(err, "configure tun interface")
		}
		t.tunOptions.Name = tunOptions.Name
		if t.tunOptions.Name == "" {
			t.tunOptions.Name, err = tunInterface.Name()
			if err != nil {
				return E.Cause(err, "query tun interface name")
			}
		}
		t.interfaceStartup.acquire(tunInterface.Close)
		scope.Add(t.interfaceStartup.releaseByScope)
		if t.tunOptions.FileDescriptor != 0 {
			t.networkManager.InterfaceMonitor().RegisterMyInterface(t.tunOptions.Name)
		}
		t.logger.Trace("creating stack")
		t.tunIf = tunInterface
		if t.platformInterface != nil {
			err = t.platformInterface.ProcessPlatformOptions(t.platformOptions)
			if err != nil {
				return E.Cause(err, "process platform options")
			}
		}
		var includeAllNetworks bool
		if t.platformInterface != nil && t.platformInterface.UnderNetworkExtension() {
			includeAllNetworks = t.platformInterface.NetworkExtensionIncludeAllNetworks()
		}
		var memoryPressure func() tun.MemoryPressure
		oomKiller := service.FromContext[*oomkiller.Service](t.ctx)
		if oomKiller != nil {
			memoryPressure = oomKiller.MemoryPressure
		}
		tunStack, err := tun.NewStack(t.stack, tun.StackOptions{
			Context:                t.ctx,
			Tun:                    tunInterface,
			TunOptions:             t.tunOptions,
			UDPTimeout:             t.udpTimeout,
			ICMPTimeout:            C.ICMPTimeout,
			UDPMapping:             t.udpMapping,
			UDPFiltering:           t.udpFiltering,
			UDPNATMax:              t.udpNATMax,
			Handler:                t,
			Logger:                 t.logger,
			ForwarderBindInterface: C.IsDarwin,
			InterfaceFinder:        t.networkManager.InterfaceFinder(),
			IncludeAllNetworks:     includeAllNetworks,
			MemoryPressure:         memoryPressure,
		})
		if err != nil {
			return err
		}
		t.stackStartup.acquire(tunStack.Close)
		scope.Add(t.stackStartup.releaseByScope)
		t.tunStack = tunStack
		if control, isControl := tunStack.(tun.TUNMemoryControl); isControl {
			t.tunMemoryOwner.Store(adapter.NewTUNMemoryOwnerHandle(control))
		}
		// Publish the stack as the routed port. A stack that cannot serve flows itself (the system
		// stack, the gVisor stack) keeps the previous behaviour: no registration, and
		// JudgeHostFlow falls back to ActionAccept.
		if routedPort, isRoutedPort := t.tunStack.(tun.RoutedPort); isRoutedPort {
			t.networkManager.RegisterHostPort(routedPort)
		}
		t.logger.Info("started at ", t.tunOptions.Name)
	case adapter.StartStatePostStart:
		monitor := taskmonitor.New(t.logger, C.StartTimeout)
		monitor.Start("starting tun stack")
		err := t.stackStartup.activate(t.tunStack.Start)
		monitor.Finish()
		if err != nil {
			return E.Cause(err, "starting tun stack")
		}
		t.stackDidStart()
		monitor.Start("starting tun interface")
		err = t.interfaceStartup.activate(t.tunIf.Start)
		monitor.Finish()
		if err != nil {
			return E.Cause(err, "starting TUN interface")
		}
		if routedPort, isRoutedPort := t.tunStack.(tun.RoutedPort); isRoutedPort {
			t.networkManager.RegisterHostPort(routedPort)
		}
		if t.autoRedirect != nil {
			// Closing the auto-redirect is the last cleanup registered and therefore the first to run,
			// and it releases the route-set callbacks before it tears anything down. Ordering the
			// release by position alone would put it last (the Scope runs cleanups in reverse
			// registration order) - after this Close - which is exactly the window the release exists
			// to close.
			scope.Add(t.closeAutoRedirect)
			monitor.Start("initialize auto-redirect")
			err = t.autoRedirect.Start()
			monitor.Finish()
			if err != nil {
				return E.Cause(err, "auto-redirect")
			}
			autoRedirectMode := "process-internal"
			if t.usePlatformAutoRedirect {
				autoRedirectMode = "platform-root"
			}
			t.logger.Info("auto_redirect started (", autoRedirectMode, ")")
		}
	}
	return nil
}

func (t *Inbound) configureDNSHijack() error {
	t.dnsHijackAddress = nil
	mode := t.tunOptions.DNSModeOrDefault()
	t.dnsHijackByPort = mode == tun.DNSModeHijack
	// The address list is populated when hijack mode is explicit, or when the mode is enabled and
	// the operator has not supplied an address (the stack derives the next address). The old gate
	// skipped an explicitly configured address entirely, which made dns_mode:hijack accept the
	// configuration and then send the query out as ordinary traffic.
	if mode != tun.DNSModeHijack && (mode == tun.DNSModeDisabled || len(t.tunOptions.DNSAddress) > 0) {
		return nil
	}
	// Both derivations are asked for below with their errors discarded. The pinned dependency used
	// to PANIC on one shape instead of returning its error (an IPv4-only TUN whose first prefix has
	// no successor, where it formatted the message with the absent IPv6 slice); the current pin
	// returns that error, and validateDNSAddressDerivation still refuses the shape - the guard is now
	// a policy choice kept for the configurations that cannot honour dns_mode, not a crash workaround.
	if err := validateDNSAddressDerivation(t.tunOptions.Inet4Address, t.tunOptions.Inet6Address, t.tunOptions.DNSAddress); err != nil {
		return err
	}
	inet4DNSAddress, _ := t.tunOptions.Inet4DNSAddress()
	inet6DNSAddress, _ := t.tunOptions.Inet6DNSAddress()
	t.dnsHijackAddress = append(inet4DNSAddress, inet6DNSAddress...)
	// A link-local IPv6 source cannot be answered from the addresses the stack derives for itself: the
	// reply has to carry a routable source. When the operator configured an inet6 DNS address, rewrite
	// such a query to it; with none configured there is nothing to rewrite to, so leave it empty.
	t.redirectDNSAddress = netip.Addr{}
	if mode == tun.DNSModeHijack && len(t.tunOptions.DNSAddress) > 0 && len(inet6DNSAddress) > 0 {
		t.redirectDNSAddress = inet6DNSAddress[0]
	}
	return nil
}

// validateDNSAddressDerivation refuses the one TUN shape whose DNS address derivation PANICS.
//
// # What the derivation is
//
// sing-tun names the DNS server as the address after the first IPv4 prefix, and falls back to the
// first IPv6 address when that prefix has no successor. Both halves can be absent at once: a /31 or
// /32 IPv4 prefix has no address after it, and an IPv4-only TUN has no IPv6 fallback.
//
// # The one shape that must be refused
//
// With an IPv4 prefix that has no successor and NO IPv6 address at all, the getter has nothing to
// name. The pin this tree carried when the guard was written formatted that error with the empty
// IPv6 slice and panicked; the current pin returns the error. The guard is kept because the shape
// still cannot honour dns_mode, and the error names both ways out.
//
// # Why the other underivable shapes are still accepted
//
// A derivation that returns an error instead of panicking (an IPv6 prefix without a successor, both
// families without one, no address at all) does not make the tunnel unusable. Every query to port 53
// is hijacked by rule regardless of the derived list (dnsHijackByPort); the derived address is only
// an ADDITIONAL destination that is hijacked on every port. That rule is what carries DNS on darwin,
// where the stack never asks for the derived address and the Network Extension treats
// getDNSServerAddress' error as "no DNS servers to set", and on Linux without resolvectl. Refusing
// those shapes turns a working tunnel into a startup error on exactly the platforms that have no
// other way to name the address. This is not a general address validator.
func validateDNSAddressDerivation(inet4Address []netip.Prefix, inet6Address []netip.Prefix, dnsAddress []netip.Addr) error {
	if len(dnsAddress) > 0 || len(inet4Address) == 0 {
		return nil
	}
	if tun.HasNextAddress(inet4Address[0], 1) {
		return nil
	}
	if len(inet6Address) > 0 {
		return nil
	}
	return E.New("tun: ", inet4Address[0], " has no address after it and no inet6 address is configured, ",
		"so the DNS hijack address cannot be derived; set dns_address, or add an inet6 address, ",
		"or disable dns hijack")
}

// storeRouteAddressSets records the flat lists and their per-family split under one lock, so a judgement can never see
// the flat lists updated and the split stale.
func (t *Inbound) storeRouteAddressSets(routeAddressSet, routeExcludeAddressSet []*netipx.IPSet) {
	var include4, include6, exclude4, exclude6 []netip.Prefix
	for _, set := range routeAddressSet {
		for _, prefix := range set.Prefixes() {
			if prefix.Addr().Is4() {
				include4 = append(include4, prefix)
			} else {
				include6 = append(include6, prefix)
			}
		}
	}
	for _, set := range routeExcludeAddressSet {
		for _, prefix := range set.Prefixes() {
			if prefix.Addr().Is4() {
				exclude4 = append(exclude4, prefix)
			} else {
				exclude6 = append(exclude6, prefix)
			}
		}
	}
	t.routeAddressSetAccess.Lock()
	t.routeAddressSet = routeAddressSet
	t.routeExcludeAddressSet = routeExcludeAddressSet
	t.routeAddressSet4 = include4
	t.routeAddressSet6 = include6
	t.routeExcludeAddressSet4 = exclude4
	t.routeExcludeAddressSet6 = exclude6
	t.routeAddressSetAccess.Unlock()
}

// routeSetBypass answers the route-set half of the flow policy for one destination, by the destination's own family.
func (t *Inbound) routeSetBypass(address netip.Addr) bool {
	t.routeAddressSetAccess.RLock()
	defer t.routeAddressSetAccess.RUnlock()
	include, exclude := t.routeAddressSet4, t.routeExcludeAddressSet4
	if !address.Is4() {
		include, exclude = t.routeAddressSet6, t.routeExcludeAddressSet6
	}
	if len(include) > 0 && !slices.ContainsFunc(include, func(prefix netip.Prefix) bool {
		return prefix.Contains(address)
	}) {
		return true
	}
	return slices.ContainsFunc(exclude, func(prefix netip.Prefix) bool {
		return prefix.Contains(address)
	})
}

func (t *Inbound) updateRouteAddressSet(it adapter.RuleSet) {
	if t.closed.Load() {
		return
	}
	routeAddressSet := common.FlatMap(t.routeRuleSet, adapter.RuleSet.ExtractIPSet)
	routeExcludeAddressSet := common.FlatMap(t.routeExcludeRuleSet, adapter.RuleSet.ExtractIPSet)
	t.storeRouteAddressSets(routeAddressSet, routeExcludeAddressSet)
	t.autoRedirectAccess.Lock()
	defer t.autoRedirectAccess.Unlock()
	if t.closed.Load() || t.autoRedirect == nil {
		return
	}
	err := t.autoRedirect.UpdateRouteAddressSet()
	if err != nil {
		t.logger.Error("update route address set: ", err)
	}
}

//nolint:unused
func (t *Inbound) routeAddressSetPrefixes() (include []netip.Prefix, exclude []netip.Prefix) {
	t.routeAddressSetAccess.RLock()
	defer t.routeAddressSetAccess.RUnlock()
	include = common.FlatMap(t.routeAddressSet, (*netipx.IPSet).Prefixes)
	if len(t.routeAddressSet) > 0 && len(include) == 0 {
		include = []netip.Prefix{netip.PrefixFrom(netip.IPv4Unspecified(), 32), netip.PrefixFrom(netip.IPv6Unspecified(), 128)}
	}
	exclude = common.FlatMap(t.routeExcludeAddressSet, (*netipx.IPSet).Prefixes)
	return
}

func (t *Inbound) InterfaceUpdated(ctx context.Context) {
	if t.closed.Load() {
		return
	}
	if !t.stackStarted.Load() {
		if t.testBeforePendingResetStore != nil {
			t.testBeforePendingResetStore()
		}
		t.stackResetPending.Store(true)
		// Re-check after publishing. stackDidStart may have loaded the pending flag before this
		// store and returned; without this second check that reset would be lost forever.
		if !t.stackStarted.Load() {
			return
		}
		// The event we just published is the one stackDidStart may have missed. Consume it here;
		// there is no second, independent event on this branch.
		t.consumePendingReset()
		return
	}
	// The stack is already running: every accepted network update is its own reset. Pending is
	// only for events that raced Start, so do not let a still-pending startup event hide this one.
	t.consumePendingReset()
	t.resetNetwork()
}

func (t *Inbound) stackDidStart() {
	t.stackStarted.Store(true)
	t.consumePendingReset()
}

// consumePendingReset is the single winner of the pending flag. Both the post-Start path and the
// late InterfaceUpdated re-check go through it, so a reset requested during the handoff runs
// exactly once and never before the stack is started.
func (t *Inbound) consumePendingReset() {
	if t.closed.Load() || !t.stackResetPending.Swap(false) {
		return
	}
	if !t.stackStarted.Load() {
		return
	}
	t.resetNetwork()
}

func (t *Inbound) resetNetwork() {
	if t.closed.Load() || !t.stackStarted.Load() {
		return
	}
	if tunStack := t.tunStack; tunStack != nil {
		tunStack.ResetNetwork()
	}
}

func (t *Inbound) Close() error {
	if t.testCloseObserver != nil {
		t.testCloseObserver()
	}
	t.closed.Store(true)
	// Release the route-set callbacks and references BEFORE tearing anything down.
	//
	// Start registers t.updateRouteAddressSet on every route and exclude rule-set and stores the
	// returned elements, but nothing used to release them. The callback closes over this *Inbound,
	// so a rule-set kept a reference to a closed inbound and would call into it on the next
	// update - reading fields the Close below has already invalidated. The stored element slice
	// made the omission look handled: the bookkeeping existed, only the release was missing.
	//
	// Releasing first also means the rule-set can never fire between the teardown and the release.
	t.releaseRouteSets()

	// Drop the platform-capability cache reference this inbound took. The entry leaves the map with
	// its last reference, so a Box reload does not leave one behind for every platform wrapper it
	// ever built; a probe still running defers the removal to itself, because removing the key
	// earlier would let a construction duplicate the call. See platformAutoRedirectCapability.
	t.releasePlatformCapability()

	// The two activated objects go through their startupGate: this path can also be reached while
	// StartStatePostStart is activating them (the duplicate-tag loser in adapter/inbound/manager.go
	// closes an inbound whose start is in flight), and the gate is what keeps the release
	// exactly-once and stops a late activation from re-arming what this is releasing. A caller that
	// assembled the inbound around an already-started stack binds the gates here instead of in Start.
	if t.tunIf != nil {
		t.interfaceStartup.bind(t.tunIf.Close)
	}
	if t.tunStack != nil {
		t.stackStartup.bind(t.tunStack.Close)
	}
	closeErr := E.Errors(
		t.stackStartup.releaseByScope(),
		t.interfaceStartup.releaseByScope(),
		t.closeAutoRedirectSession(),
	)
	// Hand the auto-redirect output mark back LAST, after the redirect that needed it is stopped.
	//
	// The claim is taken by the constructor and the object carrying it can be discarded before it is
	// ever started: Manager.Create closes the inbound it built when a concurrent Create installed the
	// same tag first. Without this the manager keeps a mark for a redirect that no longer exists and
	// stamps it on every later dial, including the dials of the box that won the tag.
	//
	// The claim flag is consumed with a CompareAndSwap, so exactly one Close can reach the releaser
	// even when two of them run at once - the Scope's drain and the duplicate-tag loser are
	// independent callers - and a second Close cannot hand the same claim back twice and clear a mark
	// that has since been taken by a new owner.
	if t.autoRedirectOutputMarkClaimed.CompareAndSwap(true, false) {
		if releaser, isReleaser := t.networkManager.(autoRedirectMarkReleaser); isReleaser {
			releaser.ReleaseAutoRedirectOutputMark(t.autoRedirectOutputMark)
		}
	}
	return closeErr
}

// acquireRouteSetRef takes one reference on ruleSet and records it for release.
//
// Taking the reference and recording it under the same lock is what keeps the pair exact: a Scope
// that is already closing runs releaseRouteSetsCleanup on this goroutine the moment it is handed
// over, so a drain that observed the reference before it was recorded would release a reference
// that was never taken, and one that missed it would leak. Holding routeAddressSetAccess across
// both makes the two orders impossible to interleave.
func (t *Inbound) acquireRouteSetRef(ruleSet adapter.RuleSet) {
	t.routeAddressSetAccess.Lock()
	defer t.routeAddressSetAccess.Unlock()
	ruleSet.IncRef()
	t.routeRuleSetRefs = append(t.routeRuleSetRefs, ruleSet)
}

// releaseRouteSetRefs releases exactly the references Start acquired and clears the record.
//
// Clearing is what makes this idempotent and what makes the pairing exact: the slice holds one
// entry per successful IncRef - including the same rule-set twice when it is configured as both a
// route and a route-exclude set - so a second call finds an empty slice and cannot drive a
// rule-set's counter negative, which is a panic in every real implementation.
func (t *Inbound) releaseRouteSetRefs() {
	// Take the references under the lock, then release them OUTSIDE it, for the same reason the
	// callbacks are released outside it: DecRef may take the rule-set's own lock.
	t.routeAddressSetAccess.Lock()
	refs := t.routeRuleSetRefs
	t.routeRuleSetRefs = nil
	t.routeAddressSetAccess.Unlock()

	for _, ruleSet := range refs {
		ruleSet.DecRef()
	}
}

// releaseRouteSets releases everything Start acquired from the route rule-sets: the registered
// callbacks first, then the references.
//
// # Why the order matters
//
// A callback that is still registered can be delivered the moment its rule-set updates, and it
// reads the rule-sets' rules through ExtractIPSet. Releasing the reference first would let a
// concurrent update drop those rules while a callback that is still wired into this inbound is
// reading them. Unregistering first means no new delivery can start, and the reference is only
// dropped once nothing is wired to read through it.
//
// Both halves are individually idempotent, so an explicit Inbound.Close(), the Scope's cleanup and
// closeAutoRedirect's release can all run in any order without releasing anything twice.
func (t *Inbound) releaseRouteSets() {
	t.releaseRouteSetCallbacks()
	t.releaseRouteSetRefs()
}

// releaseRouteSetsCleanup is the Scope-cleanup form of releaseRouteSets.
//
// Start hands this to the Scope at the acquisition, so the Scope - not a later Inbound.Close() that
// the product never calls - is the owner. The release itself stays the single idempotent
// implementation, so the Scope path and an explicit Close() cannot release the same element or the
// same reference twice.
func (t *Inbound) releaseRouteSetsCleanup() error {
	t.releaseRouteSets()
	return nil
}

// closeAutoRedirect stops new route-set notifications before it releases the auto-redirect those
// notifications would be delivered to.
//
// The two are one cleanup because the order between them is load-bearing and cannot be expressed by
// where they sit in the Scope's list. Scope.Close() runs cleanups in reverse registration order, so
// a release registered when the callbacks were acquired runs LAST - after the auto-redirect is
// already closed, which is precisely the state updateRouteAddressSet must never observe. Releasing
// first means a notification that races the teardown finds no observer left, and the window between
// "auto-redirect closed" and "callbacks released" does not exist.
func (t *Inbound) closeAutoRedirect() error {
	t.autoRedirectAccess.Lock()
	defer t.autoRedirectAccess.Unlock()
	t.closed.Store(true)
	t.releaseRouteSets()
	if t.autoRedirect == nil {
		return nil
	}
	return t.autoRedirect.Close()
}

// closeAutoRedirectSession serialises the direct Close path with a rule-set callback that is
// already past its closed check. closeAutoRedirect remains the Scope-owned wrapper because it
// must release the rule-set callbacks before closing the session; this helper only takes the
// session half and is used by Close's aggregate error path.
func (t *Inbound) closeAutoRedirectSession() error {
	t.autoRedirectAccess.Lock()
	defer t.autoRedirectAccess.Unlock()
	if t.autoRedirect == nil {
		return nil
	}
	return t.autoRedirect.Close()
}

// releaseRouteSetCallbacks unregisters everything Start registered and clears the stored elements.
//
// Clearing them is what makes Close idempotent: a second call finds nothing to release and cannot
// hand the same element to UnregisterCallback twice, which would corrupt the rule-set's list.
func (t *Inbound) releaseRouteSetCallbacks() {
	// Take the elements under the lock, then release them OUTSIDE it.
	//
	// UnregisterCallback takes the rule-set's own lock. Holding this inbound's lock across that
	// call would order the two locks for no benefit, and a rule-set that ever grew a reason to
	// read back from the inbound would deadlock.
	t.routeAddressSetAccess.Lock()
	routeCallbacks := t.routeRuleSetCallback
	excludeCallbacks := t.routeExcludeRuleSetCallback
	t.routeRuleSetCallback = nil
	t.routeExcludeRuleSetCallback = nil
	t.routeAddressSetAccess.Unlock()

	for index, ruleSet := range t.routeRuleSet {
		if index < len(routeCallbacks) && routeCallbacks[index] != nil {
			ruleSet.UnregisterCallback(routeCallbacks[index])
		}
	}
	for index, ruleSet := range t.routeExcludeRuleSet {
		if index < len(excludeCallbacks) && excludeCallbacks[index] != nil {
			ruleSet.UnregisterCallback(excludeCallbacks[index])
		}
	}
}

func (t *Inbound) FlushSystemDNSCache() {
	linuxTUN, isLinuxTUN := t.tunIf.(tun.LinuxTUN)
	if !isLinuxTUN {
		return
	}
	serviceManager := service.FromContext[adapter.ServiceManager](t.ctx)
	if slices.ContainsFunc(serviceManager.Services(), func(it adapter.Service) bool {
		return it.Type() == C.TypeResolved
	}) {
		return
	}
	linuxTUN.FlushDNSCache()
}

// JudgeFlow decides what happens to a new flow at the TUN boundary.
//
// # The complete order, and what each step is allowed to decide
//
//  1. canonicalise a v4-mapped destination (::ffff:a.b.c.d -> a.b.c.d)
//  2. configured DNS hijack address      UDP -> ActionHijackDNS, TCP -> ActionAccept
//  3. dnsHijackByPort && port 53         UDP -> ActionHijackDNS, TCP -> ActionAccept
//  4. FakeIP placeholder guard           makes step 5 inapplicable
//  5. route_address_set miss / route_exclude_address_set hit
//     -> ActionBypass, and the Router is never consulted
//  6. otherwise                          adapter.JudgeFlow -> Router.PreMatch, and therefore
//     reverse mapping, domain/process/protocol policy and the
//     router-level Direct Fast Path eligibility
//
// # L0 is an authoritative IP-only pre-router policy, and that is a product decision
//
// Step 5 terminates evaluation. A matching L0 policy decides the flow on the DESTINATION ADDRESS
// alone, which means domain, process, protocol and reverse-mapped-domain policy deliberately do not
// participate in it - and the Router's call count is zero, not "one, then ignored". That is not an
// oversight to be repaired by routing literal-IP flows through the router for safety: the route sets
// ARE the platform routing table's configuration, so a flow they cover is one the platform carries
// whether or not sing-box has an opinion about its domain, and a verdict produced by consulting the
// router first is one this layer could not then honour.
//
// The consequence for whoever writes the configuration, stated plainly: putting an address in
// route_address_set (or route_exclude_address_set) OUTRANKS every domain, process and protocol rule
// that would otherwise have described a flow to that address. An address rule and a domain rule are
// two independent ways to write the same policy, and DNS state is what makes them describe the same
// flow; when they disagree, the address wins.
//
// # The three verdicts that are easy to confuse
//
//	ActionAccept      for a configured TCP DNS destination. The flow is NOT bypassed: it stays in
//	                  sing-box and the existing stream DNS path takes it. Reading this as "hand DNS
//	                  to the platform" is the mistake this distinction exists to prevent.
//	ActionBypass      the platform carries the flow and sing-box does not see it again.
//	L0 bypass vs      a different thing entirely: the router's Direct Fast Path is a per-flow
//	router-level   decision made from full metadata (sniffed domain, FakeIP state, trackers,
//	                  resolved candidates, destination rewrite, group membership), which is why it
//	                  can refuse a flow L0 would have carried.
//
// # What takes precedence over L0
//
// Configured DNS hijack (step 2, and step 3 when the by-port rule is on) and FakeIP protection
// (step 4). Those two are checked FIRST, so a query to a configured DNS server is never bypassed
// just because its address is outside a route set, and a FakeIP placeholder is never handed to a
// platform that has no route for it. Everything else - including whether port 53 is special at all -
// follows the configuration: with `dns_hijack` by-port disabled and no configured hijack address,
// UDP/53 is ordinary traffic and the route sets decide it.
//
// # Evidence
//
// Steps 2, 3, 4 and 5 were each reverse-broken in a disposable tree and every mutation turned the
// named tests red (see docs/fork/v016-overnight-implementation-report.md):
//
//	move steps 2-3 below step 5        -> TestDNSHijackBeatsRouteExcludeAddressSet and 6 others RED
//	remove the step 4 guard            -> TestFakeIPIsNotBypassedByRouteAddressSet and 2 others RED
//	let a step 5 hit continue to step 6 -> TestL0HitReport, TestL0CannotExpressAnythingButAddresses,
//	                                      TestL0AuthoritativeIPPolicyWinsBeforeReverseMapping RED
//	make step 6 unconditional          -> the same three plus
//	                                      TestL0DoesNotDiscardProcessOrProtocolRulesOnTheNonL0Branch RED
//
// # Cost
//
// Steps 1-3 are a slice scan and a port/network comparison, and a non-DNS flow pays only those. Step
// 4 is two prefix comparisons, skipped entirely when no FakeIP transport is configured. Step 5 is two
// radix lookups. Nothing here allocates, takes a lock beyond an RWMutex read of the route sets, or
// performs a DNS lookup: a flow that reaches step 5 and returns never touches the router, the reverse
// mapping, the process searcher or any timer.
//
// # Which entry calls it
//
// The stack installs whatever verdict it is given as an accept entry, so it is not a consumer of a
// Bypass verdict and does not ask the router to compute one; see
// adapter.InboundContext.ConsumesBypassVerdict. The auto-redirect entry below is the consumer and
// goes through judgeFlow directly.
func (t *Inbound) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return t.judgeFlow(network, source, destination, firstPacket, false)
}

// judgeFlow is JudgeFlow with the caller's ability to apply a Bypass verdict made explicit.
//
// Only the auto-redirect handler passes true. Everything in the body is otherwise shared: the same
// DNS hijack, FakeIP guard, L0 route sets and router pre-match serve both entries, so the two
// cannot drift into two different flow policies.
func (t *Inbound) judgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte, consumesBypassVerdict bool) tun.FlowVerdict {
	// The destination is canonicalised BEFORE any policy comparison, and that order is part of the
	// contract rather than tidiness.
	//
	// A v4-mapped address (::ffff:a.b.c.d) is an IPv4 address written in sixteen bytes: a dual-stack
	// application reaches 10.0.0.53 exactly as ::ffff:10.0.0.53, and sing-tun's parser carries the
	// sixteen-byte form through unchanged. Every comparison below is written against the four-byte
	// form, and each of them fails open on the mapped one:
	//
	//	netip.Addr equality      a configured DNS address is not recognised, so the query is not
	//	                         hijacked and DNS policy - including Fake-IP - is skipped entirely
	//	netip.Prefix.Contains    a FakeIP range does not contain its own address, so the L0 guard
	//	                         does not fire and the placeholder is handed to the platform
	//	netipx.IPSet.Contains    a route set does not contain its own address either, so an address
	//	                         the include set was supposed to match is bypassed, and one an
	//	                         exclude set was supposed to bypass is routed
	//
	// Failing open is the dangerous direction in all four cases, and they share one cause, so the
	// fix belongs here rather than in each comparison.
	destination = canonicalAddrPort(destination)

	// A configured DNS address is hijacked on every port.
	if slices.Contains(t.dnsHijackAddress, destination.Addr()) {
		if network == uint8(header.UDPProtocolNumber) {
			return tun.FlowVerdict{Action: tun.ActionHijackDNS}
		}
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}
	// The by-port rule, which must also precede the bypasses below.
	//
	// UDP is hijacked here; TCP is ACCEPTED so the existing stream DNS path takes over. TCP is
	// deliberately not hijacked at the flow level - changing that would alter the stream DNS
	// architecture - but it must be accepted rather than bypassed, because a bypassed TCP/53
	// leaves sing-box entirely.
	if t.dnsHijackByPort && destination.Port() == 53 &&
		(network == uint8(header.TCPProtocolNumber) || network == uint8(header.UDPProtocolNumber)) {
		if network == uint8(header.UDPProtocolNumber) {
			return tun.FlowVerdict{Action: tun.ActionHijackDNS}
		}
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}

	destinationAddress := destination.Addr()

	// The route sets decide what the PLATFORM's routing table is trusted to carry, and a FakeIP
	// address is not something the platform knows anything about: it is a placeholder this process
	// minted, it has no route, and the domain it stands for is only recovered by the router.
	//
	// This check is here rather than in the router because the route sets bypass the router
	// entirely. With route_address_set configured, every destination OUTSIDE the set is bypassed -
	// including a FakeIP address that the DNS layer just handed to an application - so without this
	// guard the placeholder is silently black-holed instead of being unmapped. The same applies to
	// an exclude set that happens to cover the FakeIP range, which is not far-fetched: 198.18.0.0/15
	// sits inside several broadly-written sets.
	//
	// It is two prefix comparisons on a path that already does radix lookups, runs once per flow
	// rather than per packet, and is skipped entirely when no FakeIP transport is configured.
	routeSetsApply := !t.fakeIPPlaceholder(destinationAddress)
	if routeSetsApply {
		if t.routeSetBypass(destinationAddress) {
			return tun.FlowVerdict{Action: tun.ActionBypass}
		}
	}
	return adapter.JudgeFlow(t.router, adapter.InboundContext{
		Inbound:               t.tag,
		InboundType:           C.TypeTun,
		ConsumesBypassVerdict: consumesBypassVerdict,
	}, network, source, destination, firstPacket)
}

// fakeIPPlaceholder reports whether a destination is a placeholder THIS installation minted, in the
// current generation or in a retired one.
//
// It is the question the route-set guard has to ask. "Inside the current fake-IP range" is only the
// first half: an address from a retired range is still synthetic, still has no route on the platform,
// and its domain is still recoverable only by the router - which is where the refusal for an
// unattributable placeholder lives (route/route.go's retiredFakeIPAddress). Answering the narrow
// question made the guard bypass exactly those addresses, so the refusal never ran.
func (t *Inbound) fakeIPPlaceholder(address netip.Addr) bool {
	if t.fakeIPStore != nil && t.fakeIPStore.Contains(address) {
		return true
	}
	if len(t.fakeIPRetired) == 0 {
		return false
	}
	_, covered := adapter.FakeIPRetiredCovers(t.fakeIPRetired, address)
	return covered
}

// canonicalAddrPort rewrites a v4-mapped IPv6 address to its four-byte form.
// A no-op for every other address. It exists so the reason above is written once: an address that
// arrives in sixteen bytes and is compared against four-byte policy is the shape of every bug in this
// family.
func canonicalAddrPort(destination netip.AddrPort) netip.AddrPort {
	address := destination.Addr()
	if !address.Is4In6() {
		return destination
	}
	return netip.AddrPortFrom(address.Unmap(), destination.Port())
}

// canonicalSocksaddr is canonicalAddrPort for the userspace entry points.
func canonicalSocksaddr(destination M.Socksaddr) M.Socksaddr {
	address := destination.Addr
	if !address.Is4In6() {
		return destination
	}
	return M.Socksaddr{
		Addr: address.Unmap(),
		Port: destination.Port,
	}
}

func (t *Inbound) isDNSHijackDestination(destination M.Socksaddr) bool {
	destination = canonicalSocksaddr(destination)
	return slices.Contains(t.dnsHijackAddress, destination.Addr) || t.dnsHijackByPort && destination.Port == 53
}

func (t *Inbound) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(t.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = t.tag
	metadata.InboundType = C.TypeTun
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	t.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	t.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (t *Inbound) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	// The router sees the canonical form for the same reason JudgeFlow does: rule matching compares
	// addresses against CIDR sets, and a sixteen-byte spelling of a four-byte address fails every one
	// of those comparisons - so the connection would be routed by whichever rules match nothing.
	destination = canonicalSocksaddr(destination)
	var metadata adapter.InboundContext
	metadata.Inbound = t.tag
	metadata.InboundType = C.TypeTun
	metadata.Source = source
	metadata.Destination = destination
	if t.isDNSHijackDestination(destination) {
		metadata.Protocol = C.ProtocolDNS
	}
	if metadata.Protocol == C.ProtocolDNS {
		t.logger.InfoContext(ctx, "inbound DNS connection from ", metadata.Source)
	} else {
		t.logger.InfoContext(ctx, "inbound connection from ", metadata.Source)
		t.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	}
	t.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (t *Inbound) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	destination = canonicalSocksaddr(destination)
	var metadata adapter.InboundContext
	metadata.Inbound = t.tag
	metadata.InboundType = C.TypeTun
	metadata.Source = source
	metadata.Destination = destination
	// The tun UDP NAT hands one packet connection per source; each datagram
	// carries its own destination and must still be checked against the rules.
	metadata.UoTDatagramDestinations = true
	if t.isDNSHijackDestination(destination) {
		metadata.Protocol = C.ProtocolDNS
	}
	if metadata.Protocol == C.ProtocolDNS {
		t.logger.InfoContext(ctx, "inbound DNS packet connection from ", metadata.Source)
	} else {
		t.logger.InfoContext(ctx, "inbound packet connection from ", metadata.Source)
		t.logger.InfoContext(ctx, "inbound packet connection to ", metadata.Destination)
	}
	t.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

type autoRedirectHandler Inbound

// redirectDNSDestination rewrites the destination of a DNS query arriving from a link-local IPv6 source.
//
// A host that only has a link-local address sends its query to a link-local or otherwise unroutable
// destination; the answer has to come from an address that host can route back to. Without this, the
// query is hijacked and then routed with its original destination, so the reply is lost - which looks
// exactly like "auto-redirect does not hijack DNS" from the client's side.
func (t *autoRedirectHandler) redirectDNSDestination(source M.Socksaddr, destination M.Socksaddr) M.Socksaddr {
	inbound := (*Inbound)(t)
	if inbound.redirectDNSAddress.IsValid() && destination.Port == 53 && source.Addr.Is6() && source.Addr.IsLinkLocalUnicast() {
		return M.SocksaddrFrom(inbound.redirectDNSAddress, 53)
	}
	return destination
}

func (t *autoRedirectHandler) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	(*Inbound)(t).NewDNSPacket(payload, source, t.redirectDNSDestination(source, destination), writer)
}

// JudgeFlow is the auto-redirect entry's judgement, and the only entry whose transport applies the
// verdict it returns: sing-tun's nfqueue handler answers NfRepeat plus the output mark for
// ActionBypass. It therefore asks the router for the implicit Direct Fast Path decision; the plain
// TUN stack above does not. See adapter.InboundContext.ConsumesBypassVerdict.
func (t *autoRedirectHandler) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return (*Inbound)(t).judgeFlow(network, source, destination, firstPacket, true)
}

func (t *autoRedirectHandler) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	destination = canonicalSocksaddr(destination)
	var metadata adapter.InboundContext
	metadata.Inbound = t.tag
	metadata.InboundType = C.TypeTun
	metadata.Source = source
	metadata.Destination = destination
	if (*Inbound)(t).isDNSHijackDestination(destination) {
		metadata.Protocol = C.ProtocolDNS
	}
	if metadata.Protocol == C.ProtocolDNS {
		t.logger.InfoContext(ctx, "inbound redirect DNS connection from ", metadata.Source)
	} else {
		t.logger.InfoContext(ctx, "inbound redirect connection from ", metadata.Source)
		t.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	}
	t.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

// NewPacketConnectionEx is the packet-connection entry of the same handler. sing-tun's
// AutoRedirectHandler carries it because the redirect server's UDP socket and the nfqueue judge
// deliver DNS as packets; the auto-redirect entry forwards it to the inbound's own implementation
// so both entries keep one routing policy.
func (t *autoRedirectHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	(*Inbound)(t).NewPacketConnectionEx(ctx, conn, source, t.redirectDNSDestination(source, destination), onClose)
}

var _ tun.AutoRedirectHandler = (*autoRedirectHandler)(nil)

// loopbackStackWarning reports the one combination where a configured loopback address cannot
// work, instead of leaving it to be discovered as "the switch does nothing".
//
// The address is answered by the `go` stack's hairpin: packets the device addressed to it are
// handed back to the platform with the two ends exchanged. The `gvisor`, `mixed` and `system`
// stacks have no equivalent (gvisor only routes TCP to that destination into its own stack), so
// on iOS - where the Apple client's switch injects the address - a profile that selects one of
// them would silently get no loopback.
//
// It is a warning rather than an error, and it is iOS-only, because the same configuration field
// means something else on Linux: auto-redirect installs rules for those addresses itself, and
// refusing or warning there would be wrong.
func loopbackStackWarning(stack string, addresses int, isIos bool) string {
	if !isIos || addresses == 0 {
		return ""
	}
	switch stack {
	case "", "go":
		return ""
	default:
		return fmt.Sprintf("`loopback_address` is configured but the `%s` stack does not reflect loopback traffic; only the `go` stack does, so the address will not be answered", stack)
	}
}

var _ tun.AutoRedirectHandler = (*autoRedirectHandler)(nil)
