package libbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/powerreport"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
)

var _ adapter.PlatformInterface = (*platformInterfaceWrapper)(nil)
var _ adapter.PlatformProcessSearchCapability = (*platformInterfaceWrapper)(nil)

// tunnelGeneration is the per-tunnel token of the platform interface (T03).
//
// # Allocation
//
// OpenInterface allocates the next number every time it publishes a device. The device
// returned by tun.New is the generation's identity: the Go stack reports the exact Tun it was
// constructed with, so the token travels with the data path instead of through a side channel
// the stack cannot see.
//
// # Validity and invalidation
//
// A generation is current while the device it published is the one the RUNNING Box opened. Two
// things end it: a replacement publishes its own device (the old token never matches again), and
// the service stops (`invalidate`). Nothing else retires a generation - in particular, a
// configuration apply does NOT. The daemon decides from the plan whether the change is applied to
// the running Box (`applied_live`/`unchanged`, same Box, same TUN) or needs a rebuild, and a
// generation retired before that decision drops the first failure report of a tunnel that is
// still running (HK-P1-03-R3-LIVE).
//
// # Why the device alone cannot decide, and what does
//
// The device is not enough on the rebuild path: after the old Box is closed and before the
// replacement's OpenInterface runs, the last published device is still the old one, and a report
// already in flight from the old stack would match it. The generation therefore records the
// identity of the Box instance that published the device, and a report is accepted only while
// that instance is still the one serving. The daemon clears its instance BEFORE it closes the old
// Box (`StartedService.applyServiceChange`), so this covers the rebuild window from the moment the
// old stack loses its owner, without a retirement guessed before the apply.
//
// # Late and duplicate reports
//
// claim decides whether a report may reach the platform: the reporting device must be the
// current one, the Box that published it must still be the one running, and the current
// generation must not have reported yet. Everything else is a late report from a replaced
// generation, a report from a Box that a rebuild already closed, a report from a stack that is
// not this tunnel (WireGuard and the other MemoryTun stacks in the same process inherit the same
// context handler and carry their own device), or a second reporter for the same failure, and is
// dropped by the caller with a log line.
//
// The Go stack already suppresses a report whose Close won the race and already reports at most
// once per stack (sync.Once). This token is the other half: it covers what the stack cannot see -
// which device is the platform's current tunnel, which Box owns it, and whether that tunnel has
// already been replaced underneath a stack that is still running.
type tunnelGeneration struct {
	access   sync.Mutex
	device   tun.Tun
	number   uint64
	reported bool
	// instanceIdentity names the Box instance that is serving right now, or "" when none is. It is
	// installed once by NewCommandServer; nil means the generation is not tied to a service (a
	// bare wrapper in a unit test), and the device alone decides, which is that shape's contract.
	instanceIdentity func() string
	// instance is the identity published with the device. Empty before the first publish and
	// after an invalidation.
	instance string
	// changed observes retirement/replacement after the generation lock is released.
	changed func()
	// beforeChange optionally serializes a state change with fuse snapshots
	// and host callbacks. The returned function releases that serialization
	// before changed runs.
	beforeChange func() func()
}

// publish makes device the current generation and returns its number. The device must be the
// pointer tun.New returned: device identity is an interface comparison, and every device the
// constructor returns is a pointer, so the comparison is the pointer's identity.
func (g *tunnelGeneration) publish(device tun.Tun) uint64 {
	release := g.acquireChangeGuard()
	instance := g.currentInstance()
	g.access.Lock()
	g.number++
	g.device = device
	g.instance = instance
	g.reported = false
	number := g.number
	g.access.Unlock()
	if release != nil {
		release()
	}
	g.notifyChanged()
	return number
}

// setInstanceIdentity installs the reader that names the serving Box instance. NewCommandServer
// calls it once, before any Box can publish or report.
func (g *tunnelGeneration) setInstanceIdentity(identity func() string) {
	g.access.Lock()
	g.instanceIdentity = identity
	g.access.Unlock()
}

// setChanged installs the wrapper's memory-fuse transition observer. It runs
// after the generation lock is released, so it may serialize with host bind
// and report callbacks without reversing the lock order.
func (g *tunnelGeneration) setChanged(changed func()) {
	g.access.Lock()
	g.changed = changed
	g.access.Unlock()
}

func (g *tunnelGeneration) notifyChanged() {
	g.access.Lock()
	changed := g.changed
	g.access.Unlock()
	if changed != nil {
		changed()
	}
}

func (g *tunnelGeneration) setChangeGuard(guard func() func()) {
	g.access.Lock()
	g.beforeChange = guard
	g.access.Unlock()
}

// acquireChangeGuard takes the wrapper's host-callback serialization before a
// published generation changes. Bind/Report then either complete against the
// old published generation or begin against the new one; they cannot snapshot
// old, have publish take effect, and still deliver an old bind/report in the
// replacement's window.
func (g *tunnelGeneration) acquireChangeGuard() func() {
	g.access.Lock()
	guard := g.beforeChange
	g.access.Unlock()
	if guard == nil {
		return nil
	}
	return guard()
}

// currentInstance reads the identity of the Box that is serving right now.
//
// The reader is invoked OUTSIDE the generation lock: it reads the service's own lifecycle state,
// and holding this lock across that read would order a platform callback's claim against a
// reload's instance change in a way neither side expects. The value is used as an equality probe,
// so a read that races the change can only make the answer stale by the instant it took to read,
// never match a different Box.
func (g *tunnelGeneration) currentInstance() string {
	g.access.Lock()
	identity := g.instanceIdentity
	g.access.Unlock()
	if identity == nil {
		return ""
	}
	return identity()
}

// invalidate clears the current device. It is idempotent and safe before any publish: a stop
// that never saw a tunnel must not make the next report match.
func (g *tunnelGeneration) invalidate() {
	release := g.acquireChangeGuard()
	g.access.Lock()
	g.device = nil
	g.instance = ""
	changed := g.changed
	g.access.Unlock()
	if release != nil {
		release()
	}
	if changed != nil {
		changed()
	}
}

// invalidateDevice clears the generation only while it still names device.
//
// This is the form used at a stop boundary reached AFTER an operation that may race a start: an
// unconditional invalidation there could clear a device a concurrent start has just published,
// which is the same class of defect as retiring before the outcome is known.
func (g *tunnelGeneration) invalidateDevice(device tun.Tun) {
	if device == nil {
		return
	}
	release := g.acquireChangeGuard()
	g.access.Lock()
	changed := false
	if g.device == device {
		g.device = nil
		g.instance = ""
		changed = true
	}
	g.access.Unlock()
	if release != nil {
		release()
	}
	if changed {
		g.notifyChanged()
	}
}

// publishedDevice returns the device the generation currently names, or nil.
func (g *tunnelGeneration) publishedDevice() tun.Tun {
	g.access.Lock()
	defer g.access.Unlock()
	return g.device
}

// claim reports whether the failure observed on device is the first report of the current
// generation, and why not when it is not. The status exists for the log line: a report from a
// replaced tunnel, a report from a Box that a rebuild already closed, and a duplicate report of
// the live tunnel are all dropped, but they mean different things to whoever reads the log.
func (g *tunnelGeneration) claim(device tun.Tun) (uint64, tunnelGenerationClaim) {
	instance := g.currentInstance()
	g.access.Lock()
	defer g.access.Unlock()
	if device == nil || g.device == nil || g.device != device {
		return g.number, tunnelGenerationNotCurrent
	}
	if g.instanceIdentity != nil && g.instance != instance {
		return g.number, tunnelGenerationNotCurrent
	}
	if g.reported {
		return g.number, tunnelGenerationAlreadyReported
	}
	g.reported = true
	return g.number, tunnelGenerationClaimed
}

// stillNames reports whether generation is still the live one: the device it was claimed for is
// still the published device and no replacement has taken its number.
//
// The platform cannot answer this question for the window this check covers. It learns the number a
// rebuild published only after that apply returns, so a callback delivered between the publish and
// that point carries a number the platform still believes is current; asking it to drop the report
// there is too late. Re-checking the claim here closes the window to the call itself. A stop that
// invalidated the device reports false as well, which matches the "an active stop is silent"
// contract.
func (g *tunnelGeneration) stillNames(generation uint64) bool {
	g.access.Lock()
	defer g.access.Unlock()
	return g.device != nil && g.number == generation
}

// tunGenerationAfterClaim runs after a report has claimed a generation and before it is delivered.
//
// Production leaves it nil. A host test sets it to publish a replacement in exactly the window
// claim leaves open (it releases the generation lock before the reporter runs), which is what
// HK-P1-03-R3 is about.
var tunGenerationAfterClaim func()

type tunnelGenerationClaim uint8

const (
	// tunnelGenerationClaimed is the first report of the current tunnel: it is forwarded.
	tunnelGenerationClaimed tunnelGenerationClaim = iota
	// tunnelGenerationNotCurrent is a report for a device that is not the published one: a
	// replaced or stopped generation, or a Go stack that is not this tunnel.
	tunnelGenerationNotCurrent
	// tunnelGenerationAlreadyReported is the second report of the live generation.
	tunnelGenerationAlreadyReported
)

type platformInterfaceWrapper struct {
	iif                    PlatformInterface
	networkManager         adapter.NetworkManager
	powerManager           *powerreport.Manager
	myTunName              string
	myTunAddress           []netip.Addr
	defaultInterfaceAccess sync.Mutex
	defaultInterface       *control.Interface
	isExpensive            bool
	isConstrained          bool
	// tunGeneration is the tunnel token of this platform interface; see tunnelGeneration.
	tunGeneration tunnelGeneration
	// tunReporterAccess guards tunReporter and tunGenerationReporter. The reporter is set once at
	// construction by NewCommandServer (for a Go embedder that implements it on the platform
	// value) or later by the bound client through CommandServer.SetTunFailureReporter or
	// SetTunFailureGenerationReporter, which can run concurrently with a report from an engine
	// goroutine.
	tunReporterAccess sync.Mutex
	// tunReporter is the generation-less T03 reporter. It is kept for clients that have not
	// moved to the generation-carrying form.
	tunReporter TunFailureReporter
	// tunGenerationReporter is the T03-R3 reporter. It receives the generation claim accepted, so
	// a callback that is delayed past a replacement still carries the old number and the platform
	// can drop it. It takes precedence over tunReporter when both are attached.
	tunGenerationReporter TunFailureGenerationReporter
	// iosMemoryFuseAccess guards the optional iOS hard-fuse reporter and the
	// tunnel generation currently bound to it. iosMemoryFuseHostAccess
	// serializes all host callbacks (bind and report) and is never held
	// together with tunGeneration.access. It also covers host-unbind/rebind
	// transitions during a live apply.
	iosMemoryFuseAccess     sync.Mutex
	iosMemoryFuseHostAccess sync.Mutex
	iosMemoryFuseReporter   IOSMemoryFuseReporter
	iosMemoryFuseGeneration uint64
	iosMemoryFuseInstance   string
	iosMemoryFuseHostBound  bool
	// Preallocated single pending slot for the one irreversible terminal event.
	// The valid bit protects the wrapper from allocating an event on the hot
	// Report path. Suspension/live reannouncement keeps it for the same
	// published tunnel; replacement, stop or detach clears the valid bit.
	iosMemoryFusePending      iosMemoryFuseTerminalEvent
	iosMemoryFusePendingValid bool
	// autoRedirectPreparer is the explicit Android Root preparation path. It is nil for a client
	// that has not attached one; the kernel then falls back to the historical boolean query.
	autoRedirectPreparerAccess sync.Mutex
	autoRedirectPreparer       PlatformAutoRedirectPreparer
	// autoRedirectPacketHost is the optional typed auto-redirect platform path for
	// clients that can consume the packet-FD callback. It is nil for legacy clients.
	autoRedirectPacketHostAccess sync.Mutex
	autoRedirectPacketHost       PlatformAutoRedirectPacketHandler
	// shellSessionWithStderrHost is the optional platform shell-session path for
	// clients that can consume a separate stderr descriptor. It is nil for legacy
	// clients, which keep using PlatformInterface.OpenShellSession unchanged.
	shellSessionWithStderrAccess sync.Mutex
	shellSessionWithStderrHost   PlatformShellSessionWithStderr
	// packetFlowMemoryBridge is the optional Apple fallback memory-control callback explicitly
	// attached by a bound client (or auto-detected for a Go embedding). It is independent of the
	// required PlatformInterface and may be replaced or detached at any time; the lock protects
	// only the pointer copy and is never held while calling the host callback.
	packetFlowMemoryAccess sync.Mutex
	packetFlowMemoryBridge PacketFlowMemoryControlBridge
	// connectionOwnerSearchMode and neighborResolverSearchMode are declarations made by the
	// bound client before the first start. The zero value is ProcessSearchPlatform, which is the
	// historical unconditional platform claim for a client that never calls the setter. The
	// router reads these when it selects its searcher/resolver, so they must be safe to replace
	// without a reload resetting a known limitation.
	connectionOwnerSearchMode  atomic.Int32
	neighborResolverSearchMode atomic.Int32
}

func normalizeProcessSearchMode(mode int32) adapter.ProcessSearchMode {
	switch mode {
	case int32(adapter.ProcessSearchNativeFallback):
		return adapter.ProcessSearchNativeFallback
	case int32(adapter.ProcessSearchUnsupported):
		return adapter.ProcessSearchUnsupported
	default:
		return adapter.ProcessSearchPlatform
	}
}

// setPlatformProcessSearchCapability records the bound client's declaration. Unknown values keep
// the historical platform-finder behaviour rather than silently disabling a capability.
func (w *platformInterfaceWrapper) setPlatformProcessSearchCapability(connectionOwnerMode int32, neighborResolverMode int32) {
	w.connectionOwnerSearchMode.Store(int32(normalizeProcessSearchMode(connectionOwnerMode)))
	w.neighborResolverSearchMode.Store(int32(normalizeProcessSearchMode(neighborResolverMode)))
}

func (w *platformInterfaceWrapper) ConnectionOwnerProcessSearchMode() adapter.ProcessSearchMode {
	return adapter.ProcessSearchMode(w.connectionOwnerSearchMode.Load())
}

func (w *platformInterfaceWrapper) NeighborResolverProcessSearchMode() adapter.ProcessSearchMode {
	return adapter.ProcessSearchMode(w.neighborResolverSearchMode.Load())
}

type iosMemoryFuseTerminalEvent struct {
	generation uint64
	instance   string
	footprint  uint64
}

// setTunFailureReporter attaches the platform's tunnel-failure reporter. It is idempotent and
// the last reporter wins: a client that rebuilds that object can re-attach it.
func (w *platformInterfaceWrapper) setTunFailureReporter(reporter TunFailureReporter) {
	w.tunReporterAccess.Lock()
	w.tunReporter = reporter
	w.tunReporterAccess.Unlock()
}

// setTunFailureGenerationReporter attaches the generation-carrying reporter. The last reporter
// wins, and when one is attached it is used instead of the generation-less TunFailureReporter.
func (w *platformInterfaceWrapper) setTunFailureGenerationReporter(reporter TunFailureGenerationReporter) {
	w.tunReporterAccess.Lock()
	w.tunGenerationReporter = reporter
	w.tunReporterAccess.Unlock()
}

func (w *platformInterfaceWrapper) setIOSMemoryFuseReporter(reporter IOSMemoryFuseReporter) {
	w.iosMemoryFuseHostAccess.Lock()
	defer w.iosMemoryFuseHostAccess.Unlock()
	w.iosMemoryFuseAccess.Lock()
	previous := w.iosMemoryFuseReporter
	if previous == reporter {
		if reporter == nil {
			w.iosMemoryFuseGeneration = 0
			w.iosMemoryFuseInstance = ""
			w.iosMemoryFuseHostBound = false
			w.iosMemoryFusePendingValid = false
		}
		w.iosMemoryFuseAccess.Unlock()
		return
	}
	generation := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	hostBound := w.iosMemoryFuseHostBound
	w.iosMemoryFuseAccess.Unlock()
	if previous != nil && hostBound {
		previous.BindIOSMemoryFuseGeneration(0)
	}
	w.iosMemoryFuseAccess.Lock()
	w.iosMemoryFuseReporter = reporter
	w.iosMemoryFuseHostBound = false
	w.iosMemoryFuseAccess.Unlock()
	if reporter == nil {
		w.iosMemoryFuseAccess.Lock()
		w.iosMemoryFuseGeneration = 0
		w.iosMemoryFuseInstance = ""
		w.iosMemoryFusePendingValid = false
		w.iosMemoryFuseAccess.Unlock()
		return
	}
	valid := generation != 0 && w.tunGeneration.stillNames(generation) &&
		w.tunGeneration.currentInstance() == instance
	// Every attached reporter starts from an explicit unbound state. A
	// replacement receives the still-valid binding after that zero.
	reporter.BindIOSMemoryFuseGeneration(0)
	if !valid {
		w.iosMemoryFuseAccess.Lock()
		w.iosMemoryFuseGeneration = 0
		w.iosMemoryFuseInstance = ""
		w.iosMemoryFusePendingValid = false
		w.iosMemoryFuseAccess.Unlock()
		return
	}
	reporter.BindIOSMemoryFuseGeneration(int64(generation))
	w.iosMemoryFuseAccess.Lock()
	w.iosMemoryFuseHostBound = true
	w.iosMemoryFuseAccess.Unlock()
	w.deliverPendingIOSMemoryFuseLocked()
}

var _ adapter.IOSMemoryFusePlatformReporter = (*platformInterfaceWrapper)(nil)

func (w *platformInterfaceWrapper) CanReportIOSMemoryFuse() bool {
	w.iosMemoryFuseAccess.Lock()
	available := w.iosMemoryFuseReporter != nil && w.iosMemoryFuseGeneration != 0 && w.iosMemoryFuseHostBound
	generation := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	w.iosMemoryFuseAccess.Unlock()
	return available && w.tunGeneration.stillNames(generation) && w.tunGeneration.currentInstance() == instance
}

// HasIOSMemoryFuseReporter reports installed capability and a valid bound
// snapshot without requiring temporary host deliverability. A published TUN
// alone is not capability: Bind may retain its generation for late reporter
// registration, while this method stays false until a reporter is attached.
func (w *platformInterfaceWrapper) HasIOSMemoryFuseReporter() bool {
	w.iosMemoryFuseAccess.Lock()
	reporter := w.iosMemoryFuseReporter
	generation := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	w.iosMemoryFuseAccess.Unlock()
	return reporter != nil && generation != 0 && w.tunGeneration.stillNames(generation) &&
		w.tunGeneration.currentInstance() == instance
}

func (w *platformInterfaceWrapper) BindIOSMemoryFuseGeneration() (uint64, bool) {
	w.iosMemoryFuseHostAccess.Lock()
	defer w.iosMemoryFuseHostAccess.Unlock()
	w.tunGeneration.access.Lock()
	generation := w.tunGeneration.number
	instance := w.tunGeneration.instance
	published := w.tunGeneration.device != nil
	w.tunGeneration.access.Unlock()
	if !published || generation == 0 {
		w.iosMemoryFuseAccess.Lock()
		w.iosMemoryFuseGeneration = 0
		w.iosMemoryFuseInstance = ""
		w.iosMemoryFusePendingValid = false
		reporter := w.iosMemoryFuseReporter
		hostBound := w.iosMemoryFuseHostBound
		w.iosMemoryFuseHostBound = false
		w.iosMemoryFuseAccess.Unlock()
		if reporter != nil && hostBound {
			reporter.BindIOSMemoryFuseGeneration(0)
		}
		return 0, false
	}
	w.iosMemoryFuseAccess.Lock()
	if w.iosMemoryFusePendingValid &&
		(w.iosMemoryFusePending.generation != generation || w.iosMemoryFusePending.instance != instance) {
		w.iosMemoryFusePendingValid = false
	}
	w.iosMemoryFuseGeneration = generation
	w.iosMemoryFuseInstance = instance
	reporter := w.iosMemoryFuseReporter
	w.iosMemoryFuseHostBound = false
	w.iosMemoryFuseAccess.Unlock()
	if reporter != nil {
		reporter.BindIOSMemoryFuseGeneration(0)
		reporter.BindIOSMemoryFuseGeneration(int64(generation))
		w.iosMemoryFuseAccess.Lock()
		w.iosMemoryFuseHostBound = true
		w.iosMemoryFuseAccess.Unlock()
		w.deliverPendingIOSMemoryFuseLocked()
	}
	return generation, true
}

func (w *platformInterfaceWrapper) ReportIOSMemoryFuse(generation uint64, footprintBytes uint64) bool {
	w.iosMemoryFuseHostAccess.Lock()
	defer w.iosMemoryFuseHostAccess.Unlock()
	w.iosMemoryFuseAccess.Lock()
	reporter := w.iosMemoryFuseReporter
	currentGeneration := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	hostBound := w.iosMemoryFuseHostBound
	w.iosMemoryFuseAccess.Unlock()
	if reporter == nil || currentGeneration == 0 || generation != currentGeneration ||
		!w.tunGeneration.stillNames(generation) || w.tunGeneration.currentInstance() != instance {
		// Detached, replaced or stopped. Never queue an event for a successor.
		return false
	}
	if hostBound && reporter.ReportIOSMemoryFuse(int64(generation), int64(footprintBytes)) {
		w.iosMemoryFuseAccess.Lock()
		if w.iosMemoryFusePendingValid && w.iosMemoryFusePending.generation == generation &&
			w.iosMemoryFusePending.instance == instance {
			w.iosMemoryFusePendingValid = false
		}
		w.iosMemoryFuseAccess.Unlock()
		return true
	}
	// Suspended between CanReport and Report, or the host explicitly rejected
	// the callback (for example Swift pre-unbound for an apply). The tunnel and
	// timer binding are still the same published one, so retain this one event
	// for the retained-apply reannouncement. Replacement/stop won't pass the
	// validation above and release clears any stored event.
	w.iosMemoryFuseAccess.Lock()
	w.iosMemoryFusePending = iosMemoryFuseTerminalEvent{generation: generation, instance: instance, footprint: footprintBytes}
	w.iosMemoryFusePendingValid = true
	w.iosMemoryFuseAccess.Unlock()
	return false
}

// deliverPendingIOSMemoryFuseLocked retries the retained terminal event after
// a positive binding was restored for the same published tunnel. The caller
// holds iosMemoryFuseHostAccess. Only a true host acknowledgement consumes the
// event; false leaves it pending for the next retained reannouncement.
func (w *platformInterfaceWrapper) deliverPendingIOSMemoryFuseLocked() bool {
	w.iosMemoryFuseAccess.Lock()
	event := w.iosMemoryFusePending
	valid := w.iosMemoryFusePendingValid
	reporter := w.iosMemoryFuseReporter
	generation := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	hostBound := w.iosMemoryFuseHostBound
	w.iosMemoryFuseAccess.Unlock()
	if !valid {
		return false
	}
	if !hostBound || reporter == nil || generation == 0 || event.generation != generation ||
		event.instance != instance || !w.tunGeneration.stillNames(generation) ||
		w.tunGeneration.currentInstance() != instance {
		// A new successor binding or invalidation supersedes the old event.
		w.iosMemoryFuseAccess.Lock()
		if w.iosMemoryFusePendingValid && w.iosMemoryFusePending == event {
			w.iosMemoryFusePendingValid = false
		}
		w.iosMemoryFuseAccess.Unlock()
		return false
	}
	if !reporter.ReportIOSMemoryFuse(int64(event.generation), int64(event.footprint)) {
		return false
	}
	w.iosMemoryFuseAccess.Lock()
	if w.iosMemoryFusePendingValid && w.iosMemoryFusePending == event {
		w.iosMemoryFusePendingValid = false
	}
	w.iosMemoryFuseAccess.Unlock()
	return true
}

// reconcileIOSMemoryFuseBindingAfterTunnelChange observes publish and
// invalidation after the tunnel lock has been released. It drops and unbinds an
// old binding, but preserves a newer binding that a concurrent timer Bind has
// already snapshotted from the now-published tunnel. This avoids a late
// publish callback unbinding the valid successor that won the race.
func (w *platformInterfaceWrapper) reconcileIOSMemoryFuseBindingAfterTunnelChange() {
	w.iosMemoryFuseHostAccess.Lock()
	defer w.iosMemoryFuseHostAccess.Unlock()
	w.iosMemoryFuseAccess.Lock()
	generation := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	w.iosMemoryFuseAccess.Unlock()
	if generation != 0 && w.tunGeneration.stillNames(generation) &&
		w.tunGeneration.currentInstance() == instance {
		w.iosMemoryFuseAccess.Lock()
		if pending := w.iosMemoryFusePending; w.iosMemoryFusePendingValid &&
			(pending.generation != generation || pending.instance != instance) {
			w.iosMemoryFusePendingValid = false
		}
		w.iosMemoryFuseAccess.Unlock()
		return
	}
	w.releaseIOSMemoryFuseBindingLocked()
}

// lockIOSMemoryFuseHostForTunnelChange is the tunnelGeneration change guard.
// It uses the same mutex as fuse Bind and Report, and is released before the
// post-change reconciliation callback runs.
func (w *platformInterfaceWrapper) lockIOSMemoryFuseHostForTunnelChange() func() {
	w.iosMemoryFuseHostAccess.Lock()
	return w.iosMemoryFuseHostAccess.Unlock
}

func (w *platformInterfaceWrapper) releaseIOSMemoryFuseBindingLocked() {
	w.iosMemoryFuseAccess.Lock()
	reporter := w.iosMemoryFuseReporter
	hostBound := w.iosMemoryFuseHostBound
	w.iosMemoryFuseGeneration = 0
	w.iosMemoryFuseInstance = ""
	w.iosMemoryFuseHostBound = false
	w.iosMemoryFusePendingValid = false
	w.iosMemoryFuseAccess.Unlock()
	if reporter != nil && hostBound {
		reporter.BindIOSMemoryFuseGeneration(0)
	}
}

// suspendIOSMemoryFuseBinding runs before an apply starts. The host may
// deliberately unbind for its entire startService attempt, so Go must stop
// accepting a terminal claim until a successful apply explicitly rebinds it.
// The active timer identity is retained for that reannouncement, but no emit
// is allowed while the host is unbound.
func (w *platformInterfaceWrapper) suspendIOSMemoryFuseBinding() {
	w.iosMemoryFuseHostAccess.Lock()
	defer w.iosMemoryFuseHostAccess.Unlock()
	w.iosMemoryFuseAccess.Lock()
	reporter := w.iosMemoryFuseReporter
	hostBound := w.iosMemoryFuseHostBound
	w.iosMemoryFuseHostBound = false
	w.iosMemoryFuseAccess.Unlock()
	if reporter != nil && hostBound {
		reporter.BindIOSMemoryFuseGeneration(0)
	}
}

// reannounceIOSMemoryFuseBinding re-sends zero and the already-bound
// generation after a successful apply or a failed receipt that retained the
// still-running old service. Swift deliberately unbinds at every startService
// attempt; unchanged/applied_live and retained failures reuse the generation
// number and do not publish a new device, so no other transition would restore
// the host.
// It never adopts a new published generation or binds without an active timer
// binding; only BindIOSMemoryFuseGeneration may establish one.
func (w *platformInterfaceWrapper) reannounceIOSMemoryFuseBinding() bool {
	w.iosMemoryFuseHostAccess.Lock()
	defer w.iosMemoryFuseHostAccess.Unlock()
	w.iosMemoryFuseAccess.Lock()
	reporter := w.iosMemoryFuseReporter
	generation := w.iosMemoryFuseGeneration
	instance := w.iosMemoryFuseInstance
	w.iosMemoryFuseAccess.Unlock()
	if reporter == nil {
		return false
	}
	if generation == 0 || !w.tunGeneration.stillNames(generation) ||
		w.tunGeneration.currentInstance() != instance {
		w.releaseIOSMemoryFuseBindingLocked()
		return false
	}
	reporter.BindIOSMemoryFuseGeneration(0)
	reporter.BindIOSMemoryFuseGeneration(int64(generation))
	w.iosMemoryFuseAccess.Lock()
	w.iosMemoryFuseHostBound = true
	w.iosMemoryFuseAccess.Unlock()
	w.deliverPendingIOSMemoryFuseLocked()
	return true
}

// setAutoRedirectPreparer attaches the explicit Android Root preparation path. It is idempotent;
// the last preparer wins, so a client that rebuilds the object can re-attach it.
func (w *platformInterfaceWrapper) setAutoRedirectPreparer(preparer PlatformAutoRedirectPreparer) {
	w.autoRedirectPreparerAccess.Lock()
	w.autoRedirectPreparer = preparer
	w.autoRedirectPreparerAccess.Unlock()
}

// setAutoRedirectPacketHandler attaches the optional platform-side packet-FD
// auto-redirect contract. The last attachment wins; nil detaches it and restores
// the legacy CreateAutoRedirect path.
func (w *platformInterfaceWrapper) setAutoRedirectPacketHandler(handler PlatformAutoRedirectPacketHandler) {
	w.autoRedirectPacketHostAccess.Lock()
	w.autoRedirectPacketHost = handler
	w.autoRedirectPacketHostAccess.Unlock()
}

// setShellSessionWithStderrHost attaches the optional platform shell-session
// contract that returns ShellSessionWithStderr. The last attachment wins; nil
// detaches it and restores the unchanged legacy OpenShellSession path.
func (w *platformInterfaceWrapper) setShellSessionWithStderrHost(handler PlatformShellSessionWithStderr) {
	w.shellSessionWithStderrAccess.Lock()
	w.shellSessionWithStderrHost = handler
	w.shellSessionWithStderrAccess.Unlock()
}

// createAutoRedirectPlatformSession invokes the optional platform contract when
// attached, otherwise the unchanged legacy CreateAutoRedirect. The lock is only
// held to snapshot the interface pointer, never while calling the host.
func (w *platformInterfaceWrapper) createAutoRedirectPlatformSession(options []byte, handler AutoRedirectHandlerWithPacket) (AutoRedirectSession, error) {
	w.autoRedirectPacketHostAccess.Lock()
	packetHost := w.autoRedirectPacketHost
	w.autoRedirectPacketHostAccess.Unlock()
	if packetHost != nil {
		return packetHost.CreateAutoRedirectWithPacket(options, handler)
	}
	return w.iif.CreateAutoRedirect(options, handler)
}

// PreparePlatformAutoRedirect implements the kernel's optional preparer contract. The daemon calls
// it before closing a healthy instance; the client's preparer owns the su/RootService budget and
// returns the closed result vocabulary. A missing preparer is a hard error, not a false: the
// daemon must not close the running instance for a start it cannot confirm.
func (w *platformInterfaceWrapper) PreparePlatformAutoRedirect() (int32, error) {
	w.autoRedirectPreparerAccess.Lock()
	preparer := w.autoRedirectPreparer
	w.autoRedirectPreparerAccess.Unlock()
	if preparer == nil {
		return -1, E.New("platform: the client has not attached an auto-redirect preparer")
	}
	return preparer.PrepareAutoRedirect()
}

// currentTunnelGeneration returns the number of the tunnel generation libbox last published.
//
// The platform reads it after an apply that reopened the TUN, so a report carrying an older number
// is known to belong to the tunnel that apply replaced. Invalidation does not lower the number:
// it retires the device, and the next publish allocates the next number.
func (w *platformInterfaceWrapper) currentTunnelGeneration() int64 {
	w.tunGeneration.access.Lock()
	defer w.tunGeneration.access.Unlock()
	return int64(w.tunGeneration.number)
}

// reportTunFailure is the handler a Go stack calls once when an engine exits unexpectedly. It
// is installed in the service context, so it also runs for stacks that are not this tunnel;
// claim rejects those by device.
//
// The claim is released before the reporter is called, so a callback can be delayed past a
// replacement. That is why the generation-carrying reporter receives the number claim accepted:
// the platform compares it with the tunnel it is running now and drops a stale callback instead of
// letting it consume the replacement's one report.
func (w *platformInterfaceWrapper) reportTunFailure(device tun.Tun, reason error) {
	if reason == nil {
		return
	}
	generation, claim := w.tunGeneration.claim(device)
	switch claim {
	case tunnelGenerationNotCurrent:
		log.StdLogger().Debug("platform: dropped tun failure (not the current tunnel): ", reason)
		return
	case tunnelGenerationAlreadyReported:
		log.StdLogger().Debug("platform: dropped duplicate tun failure for generation ", generation, ": ", reason)
		return
	}
	if tunGenerationAfterClaim != nil {
		tunGenerationAfterClaim()
	}
	w.tunReporterAccess.Lock()
	generationReporter := w.tunGenerationReporter
	reporter := w.tunReporter
	w.tunReporterAccess.Unlock()
	if generationReporter != nil {
		if !w.tunGeneration.stillNames(generation) {
			log.StdLogger().Debug("platform: dropped tun failure for a replaced tunnel generation ", generation, ": ", reason)
			return
		}
		generationReporter.ReportTunFailure(int64(generation), reason.Error())
		return
	}
	if reporter == nil {
		// The pre-existing behaviour for a client that has not opted in: the stack already
		// logged the exit, and nothing here ends the tunnel. One line, because the Go stack
		// reports at most once per generation.
		log.StdLogger().Warn("platform: tun failure not reported (platform has no TunFailureReporter): ", reason)
		return
	}
	if !w.tunGeneration.stillNames(generation) {
		log.StdLogger().Debug("platform: dropped tun failure for a replaced tunnel generation ", generation, ": ", reason)
		return
	}
	reporter.ReportTunFailure(reason.Error())
}

func (w *platformInterfaceWrapper) Initialize(networkManager adapter.NetworkManager) error {
	w.networkManager = networkManager
	return nil
}

func (w *platformInterfaceWrapper) UsePlatformAutoDetectInterfaceControl() bool {
	return w.iif.UsePlatformAutoDetectInterfaceControl()
}

func (w *platformInterfaceWrapper) AutoDetectInterfaceControl(fd int) error {
	return w.iif.AutoDetectInterfaceControl(int32(fd))
}

func (w *platformInterfaceWrapper) UsePlatformInterface() bool {
	return true
}

func (w *platformInterfaceWrapper) OpenInterface(options *tun.Options, platformOptions option.TunPlatformOptions) (tun.Tun, error) {
	if len(options.IncludeUID) > 0 || len(options.ExcludeUID) > 0 {
		return nil, E.New("platform: unsupported uid options")
	}
	if len(options.IncludeAndroidUser) > 0 {
		return nil, E.New("platform: unsupported android_user option")
	}
	tunOptions, err := newTunOptions(options, platformOptions)
	if err != nil {
		return nil, err
	}
	tunFd, err := w.iif.OpenTun(tunOptions)
	if err != nil {
		return nil, err
	}
	return w.publishHandedOverInterface(options, tunFd)
}

// publishHandedOverInterface classifies the descriptor the platform returned, builds the device
// for it, and publishes that device as the current tunnel generation. The two transports and the
// line between them are documented in handover.go.
//
// # Descriptor ownership (HK-P2-01)
//
// The platform's descriptor (tunFd) belongs to the platform: this method only reads it for the
// classification and duplicates it, and never closes it. The duplicate set in
// options.FileDescriptor is owned by the device constructor it is handed to: a returned device
// closes it on Close, and a constructor that fails has already closed it (newDirectDevice,
// newPacketFlowDevice). That is why the error path below has no close of its own - the
// packet-flow builder may already have released the number through its holder device, and a
// second close could hit an unrelated descriptor once the number is reused.
func (w *platformInterfaceWrapper) publishHandedOverInterface(options *tun.Options, tunFd int32) (tun.Tun, error) {
	tunnelName, nameErr := getTunnelName(tunFd)
	handover := classifyHandover(nameErr, packetFlowDescriptorProbe(tunFd))
	if handover == handoverUnsupported {
		return nil, E.Cause(nameErr, "query tun name")
	}
	if handover == handoverDirect {
		// The direct transport is the interface itself: the name is what the interface monitor
		// and the platform's own bookkeeping need.
		options.Name = tunnelName
		options.InterfaceMonitor.RegisterMyInterface(options.Name)
	}
	dupFd, err := dupTunDescriptor(int(tunFd))
	if err != nil {
		return nil, E.Cause(err, "dup tun file descriptor")
	}
	options.FileDescriptor = dupFd
	w.myTunAddress = myTunAddress(options)
	var device tun.Tun
	if handover == handoverPacketFlow {
		// A packet-flow transport has no interface name of its own: the platform owns the
		// interface and its settings. "packet-flow" is a log label, not an interface name, and
		// myTunName stays empty because there is no interface of ours to exclude from the
		// platform's list.
		options.Name = "packet-flow"
		w.myTunName = ""
		// The bridge's own terminal failures are bound to the same generation token this
		// method publishes, so the T03 claim treats them exactly like an engine exit.
		device, err = packetFlowDeviceBuilder(options, w.reportTunFailure)
	} else {
		w.myTunName = options.Name
		w.iif.RegisterMyInterface(options.Name)
		device, err = newDirectDevice(options)
	}
	// The builder owns the duplicate on both outcomes (see the ownership section above): no
	// close here, deliberately.
	if err != nil {
		return nil, err
	}
	// Publish last: the device is the generation's identity, and the stack that will report
	// against it is built from this value after OpenInterface returns.
	w.tunGeneration.publish(device)
	return device, nil
}

func (w *platformInterfaceWrapper) ProcessPlatformOptions(options option.TunPlatformOptions) error {
	return nil
}

func myTunAddress(options *tun.Options) []netip.Addr {
	addresses := make([]netip.Addr, 0, len(options.Inet4Address)+len(options.Inet6Address))
	for _, prefix := range options.Inet4Address {
		addresses = append(addresses, prefix.Addr())
	}
	for _, prefix := range options.Inet6Address {
		addresses = append(addresses, prefix.Addr())
	}
	return addresses
}

func (w *platformInterfaceWrapper) MyInterfaceAddress() []netip.Addr {
	return w.myTunAddress
}

func (w *platformInterfaceWrapper) UsePlatformDefaultInterfaceMonitor() bool {
	return true
}

func (w *platformInterfaceWrapper) CreateDefaultInterfaceMonitor(logger logger.Logger) tun.DefaultInterfaceMonitor {
	return &platformDefaultInterfaceMonitor{
		platformInterfaceWrapper: w,
		logger:                   logger,
	}
}

func (w *platformInterfaceWrapper) UsePlatformNetworkInterfaces() bool {
	return true
}

func (w *platformInterfaceWrapper) NetworkInterfaces() ([]adapter.NetworkInterface, error) {
	rawInterfaces, err := w.iif.GetInterfaces()
	if err != nil {
		return nil, err
	}
	var interfaces []adapter.NetworkInterface
	for _, netInterface := range rawInterfaces {
		w.defaultInterfaceAccess.Lock()
		// (GOOS=windows) SA4006: this value of `isDefault` is never used
		// Why not used?
		//nolint:staticcheck
		isDefault := netInterface.Name != w.myTunName && w.defaultInterface != nil && int(netInterface.Index) == w.defaultInterface.Index
		w.defaultInterfaceAccess.Unlock()
		interfaces = append(interfaces, adapter.NetworkInterface{
			Interface: control.Interface{
				Index:     int(netInterface.Index),
				MTU:       int(netInterface.MTU),
				Name:      netInterface.Name,
				Addresses: common.Map(netInterface.Addresses, netip.MustParsePrefix),
				Flags:     linkFlags(uint32(netInterface.Flags)),
			},
			Type:             C.InterfaceType(netInterface.Type),
			DNSServers:       netInterface.DNSServer,
			DNSSearchDomains: netInterface.DNSSearchDomain,
			Gateways: common.Filter(common.Map(netInterface.Gateway, func(it string) netip.Addr {
				gateway, _ := netip.ParseAddr(it)
				return gateway.Unmap().WithZone("")
			}), netip.Addr.IsValid),
			Expensive:   netInterface.Metered || isDefault && w.isExpensive,
			Constrained: isDefault && w.isConstrained,
		})
	}
	interfaces = common.UniqBy(interfaces, func(it adapter.NetworkInterface) string {
		return it.Name
	})
	return interfaces, nil
}

func (w *platformInterfaceWrapper) UnderNetworkExtension() bool {
	return w.iif.UnderNetworkExtension()
}

func (w *platformInterfaceWrapper) UnderAppStore() bool {
	return w.iif.UnderAppStore()
}

func (w *platformInterfaceWrapper) NetworkExtensionIncludeAllNetworks() bool {
	return w.iif.IncludeAllNetworks()
}

func (w *platformInterfaceWrapper) ClearDNSCache() {
	w.iif.ClearDNSCache()
}

func (w *platformInterfaceWrapper) RequestPermissionForWIFIState() error {
	return nil
}

func (w *platformInterfaceWrapper) UsePlatformWIFIMonitor() bool {
	return true
}

func (w *platformInterfaceWrapper) ReadWIFIState(ctx context.Context) adapter.WIFIState {
	return adapter.WIFIState(w.iif.ReadWIFIState())
}

func (w *platformInterfaceWrapper) UsePlatformConnectionOwnerFinder() bool {
	return w.ConnectionOwnerProcessSearchMode() == adapter.ProcessSearchPlatform
}

func (w *platformInterfaceWrapper) FindConnectionOwner(request *adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	result, err := w.iif.FindConnectionOwner(request.IpProtocol, request.SourceAddress, request.SourcePort, request.DestinationAddress, request.DestinationPort)
	if err != nil {
		return nil, err
	}
	processPaths := result.ProcessPaths
	if len(processPaths) == 0 && result.ProcessPath != "" {
		processPaths = []string{result.ProcessPath}
	}
	return &adapter.ConnectionOwner{
		UserId:       result.UserId,
		UserName:     result.UserName,
		ProcessPaths: processPaths,
		PackageNames: result.AndroidPackageNames,
	}, nil
}

func (w *platformInterfaceWrapper) DisableColors() bool {
	return runtime.GOOS != "android"
}

func (w *platformInterfaceWrapper) UsePlatformNotification() bool {
	return true
}

func (w *platformInterfaceWrapper) SendNotification(notification *adapter.Notification) error {
	return w.iif.SendNotification(Notification(*notification))
}

func (w *platformInterfaceWrapper) CancelNotification(identifier string, typeID int32) error {
	return w.iif.CancelNotification(identifier, typeID)
}

func (w *platformInterfaceWrapper) UsePlatformNeighborResolver() bool {
	return w.NeighborResolverProcessSearchMode() == adapter.ProcessSearchPlatform
}

func (w *platformInterfaceWrapper) StartNeighborMonitor(listener adapter.NeighborUpdateListener) error {
	return w.iif.StartNeighborMonitor(&neighborUpdateListenerWrapper{listener: listener})
}

func (w *platformInterfaceWrapper) CloseNeighborMonitor(listener adapter.NeighborUpdateListener) error {
	return w.iif.CloseNeighborMonitor(nil)
}

func (w *platformInterfaceWrapper) UsePlatformShell() bool {
	return w.iif.UsePlatformShell()
}

func (w *platformInterfaceWrapper) CheckPlatformShell() error {
	return w.iif.CheckPlatformShell()
}

func platformUserFromAdapter(user *adapter.PlatformUser) PlatformUser {
	return PlatformUser{
		Username: user.Username,
		Uid:      int32(user.Uid),
		Gid:      int32(user.Gid),
		HomeDir:  user.HomeDir,
		Shell:    user.Shell,
		Groups:   common.Map(user.Groups, func(g int) int32 { return int32(g) }),
	}
}

func (w *platformInterfaceWrapper) OpenShellSession(user *adapter.PlatformUser, command string, environ []string, term string, rows int32, cols int32) (adapter.ShellSession, error) {
	libboxUser := platformUserFromAdapter(user)
	w.shellSessionWithStderrAccess.Lock()
	withStderrHost := w.shellSessionWithStderrHost
	w.shellSessionWithStderrAccess.Unlock()
	if withStderrHost != nil {
		session, err := withStderrHost.OpenShellSessionWithStderr(libboxUser, command, environ, term, rows, cols)
		if err != nil {
			return nil, err
		}
		return session, nil
	}
	session, err := w.iif.OpenShellSession(libboxUser, command, environ, term, rows, cols)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// OpenShellSessionForSFTP snapshots the provider once, asks the SFTP caller to
// build the command for that snapshot, and opens the session with the same
// snapshot. A concurrent setter attach/detach cannot change which provider
// handles this call, so an unsuppressed command is never paired with a merged
// legacy session.
func (w *platformInterfaceWrapper) OpenShellSessionForSFTP(user *adapter.PlatformUser, buildCommand func(separateStderr bool) string, environ []string, term string, rows int32, cols int32) (adapter.ShellSession, error) {
	w.shellSessionWithStderrAccess.Lock()
	withStderrHost := w.shellSessionWithStderrHost
	w.shellSessionWithStderrAccess.Unlock()
	libboxUser := platformUserFromAdapter(user)
	if withStderrHost != nil {
		command := buildCommand(true)
		session, err := withStderrHost.OpenShellSessionWithStderr(libboxUser, command, environ, term, rows, cols)
		if err != nil {
			return nil, err
		}
		return session, nil
	}
	command := buildCommand(false)
	session, err := w.iif.OpenShellSession(libboxUser, command, environ, term, rows, cols)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (w *platformInterfaceWrapper) LookupSFTPServer() (string, error) {
	return w.iif.LookupSFTPServer()
}

func (w *platformInterfaceWrapper) ReadSystemSSHHostKey() ([]byte, error) {
	result, err := w.iif.ReadSystemSSHHostKey()
	if err != nil {
		return nil, err
	}
	return []byte(result), nil
}

func (w *platformInterfaceWrapper) TailscaleHostname() string {
	return w.iif.TailscaleHostname()
}

func (w *platformInterfaceWrapper) UsePlatformBridge() bool {
	return w.iif.UsePlatformBridge()
}

func (w *platformInterfaceWrapper) CreateBridge(options adapter.BridgeOptions) (adapter.BridgeSession, error) {
	bridgeOptions := BridgeOptions{
		BridgeName: options.BridgeName,
		MTU:        int32(options.MTU),
		Interface:  options.Interface,
		RuleIndex:  int32(options.RuleIndex),
		RouteTable: int32(options.RouteTable),
	}
	if options.Inet4Port.IsValid() {
		bridgeOptions.Inet4Port = options.Inet4Port.String()
	}
	if options.Inet6Port.IsValid() {
		bridgeOptions.Inet6Port = options.Inet6Port.String()
	}
	session, err := w.iif.CreateBridge(bridgeOptions)
	if err != nil {
		return nil, err
	}
	return &bridgeSessionWrapper{session}, nil
}

type bridgeSessionWrapper struct {
	session BridgeSession
}

func (w *bridgeSessionWrapper) FileDescriptor() int {
	return int(w.session.FileDescriptor())
}

func (w *bridgeSessionWrapper) Name() string {
	return w.session.Name()
}

func (w *bridgeSessionWrapper) Inet6Active() bool {
	return w.session.Inet6Active()
}

func (w *bridgeSessionWrapper) SetEgress(interfaceName string) error {
	return w.session.SetEgress(interfaceName)
}

func (w *bridgeSessionWrapper) Close() error {
	return w.session.Close()
}

func (w *platformInterfaceWrapper) UsePlatformAutoRedirect() bool {
	return w.iif.UsePlatformAutoRedirect()
}

func (w *platformInterfaceWrapper) LookupUser(username string) (*adapter.PlatformUser, error) {
	platformUser, err := w.iif.LookupUser(username)
	if err != nil {
		return nil, err
	}
	return &adapter.PlatformUser{
		Username: platformUser.Username,
		Uid:      int(platformUser.Uid),
		Gid:      int(platformUser.Gid),
		HomeDir:  platformUser.HomeDir,
		Shell:    platformUser.Shell,
		Groups:   common.Map(platformUser.Groups, func(g int32) int { return int(g) }),
	}, nil
}

type neighborUpdateListenerWrapper struct {
	listener adapter.NeighborUpdateListener
}

func (w *neighborUpdateListenerWrapper) UpdateNeighborTable(entries []NeighborEntry) {
	var result []adapter.NeighborEntry
	for _, entry := range entries {
		address, err := netip.ParseAddr(entry.Address)
		if err != nil {
			continue
		}
		macAddress, err := net.ParseMAC(entry.MacAddress)
		if err != nil {
			continue
		}
		result = append(result, adapter.NeighborEntry{
			Address:    address,
			MACAddress: macAddress,
			Hostname:   entry.Hostname,
		})
	}
	w.listener.UpdateNeighborTable(result)
}

func AvailablePort(startPort int32) (int32, error) {
	for port := int(startPort); ; port++ {
		if port > 65535 {
			return 0, E.New("no available port found")
		}
		listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
		if err != nil {
			if errors.Is(err, syscall.EADDRINUSE) {
				continue
			}
			return 0, E.Cause(err, "find available port")
		}
		err = listener.Close()
		if err != nil {
			return 0, E.Cause(err, "close listener")
		}
		return int32(port), nil
	}
}

func RandomHex(length int32) string {
	bytes := make([]byte, length)
	common.Must1(rand.Read(bytes))
	return hex.EncodeToString(bytes)
}
