package wireguard

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	N "github.com/sagernet/sing/common/network"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/sagernet/wireguard-go/conn"
	"github.com/sagernet/wireguard-go/device"
	wgTun "github.com/sagernet/wireguard-go/tun"

	"go4.org/netipx"
)

type Endpoint struct {
	options        EndpointOptions
	peers          []peerConfig
	ipcConf        string
	allowedAddress []netip.Prefix
	// staticAllowedIPs answers Lookup/PreferredAddress from the configuration alone.
	//
	// It exists because the address a peer owns must keep the same answer while the heavy chain is
	// released: the Device's AllowedIPs trie is emptied by Device.Close (RemoveAllPeers), so reading
	// it after a suspend would turn every configured address into "not mine" and change routing.
	// The trie is built in the same peer/prefixed order IpcSet uses, with one zero-value Peer per
	// configured peer as the key. The returned *device.Peer is only ever compared with nil by the
	// product (protocol/wireguard PreferredAddress); its identity is not part of the answer.
	staticAllowedIPs *device.AllowedIPs
	tunDevice        Device
	device           atomic.Pointer[device.Device]
	returnPath       atomic.Pointer[returnPathState]
	egressPool       *tun.UDPEgressPool
	pause            pause.Manager
	pauseCallback    *list.Element[pause.Callback]
	// deviceWakeCallback is the DeviceWake half of the recovery nudge. It is separate from
	// pauseCallback because the two events mean different things; see onDeviceWake.
	deviceWakeCallback *list.Element[pause.Callback]
	stateAccess        sync.Mutex
	suspended          atomic.Bool
	networkPaused      bool
	// resumeErr remembers the last failed Up() or BindUpdate() recovery for the device currently
	// published. It is protected by stateAccess, cleared by a successful Up(), by an explicit idle,
	// by publishing a new device, by releasing the chain and by Close. While the error is remembered
	// the existing network event, device wake and activity entry points retry the resume instead of
	// swallowing the failure or treating a down device as healthy. It deliberately does NOT add a
	// second recovery state: the recovery worker in recovery.go still owns stale-session rebinds.
	resumeErr error
	// closing is set by Close under stateAccess. Start checks it in the same critical section, so
	// a Close that lands while the device is still being built cannot leave a live device behind
	// a closed tun, and cannot resurrect a nil device pointer after teardown.
	closing bool
	// ---- heavy-chain lifecycle (W5 selective lazy) ----
	//
	// lazyEligible is the shape verdict computed at construction: private userspace, no listening
	// port, no keepalive timer, every peer a configured IP endpoint. Only this shape may release the
	// wireguard-go Device on suspend; everything else keeps the exact previous Down-only behaviour.
	lazyEligible bool
	// stackStarted records that tunDevice.Start has run. The gVisor stack is started exactly once;
	// a rebuild creates a new Device over the same stack, it does not restart the stack.
	stackStarted bool
	// everPublished records that a heavy chain has been published at least once, so a missing
	// device means "released by idle" rather than "never started". A never-started endpoint keeps
	// its old error surface (the stack is not running, so a dial fails from the stack itself).
	everPublished bool
	// addressingReady gates Lookup: before the first publish the previous implementation had no
	// address table at all, and a query answered nil.
	addressingReady bool
	// deferred records that the heavy chain is absent and must be rebuilt on demand: either it was
	// released by suspend, or this lazy-eligible endpoint started cold (Phase A lazy first build).
	deferred bool
	// udpAssociations counts the UDP associations that are still open through this endpoint.
	//
	// It is an OWNERSHIP boundary for the release, not a statistic. A released chain keeps the stack
	// and its flows but destroys the Device; TCP survives that because the transport retransmits, so
	// the demand path can rebuild the chain and the flow continues. UDP has no retransmission: one
	// datagram IS the request, and the independent review measured a single post-wake request timing
	// out even though the Device rebuilt. Releasing under a live UDP association therefore turns a
	// wake into data loss, and the association is exactly the thing that still needs the Device.
	udpAssociations atomic.Int32
	// activeUses counts calls that are currently creating a flow on the stack. It is the mutual
	// exclusion between "a dial is in flight" and "release the device": suspend only releases when
	// this is zero, otherwise it keeps the previous Down-only behaviour for that pause.
	activeUses int
	// buildAccess serialises builds against releases. A build and a release can both touch the bind's
	// egress provider (the bind's Close calls SetEgressPort(0)), so they must never overlap. Lock
	// order is always buildAccess -> stateAccess. Demand callers use LockContext so cancelling a
	// second waiter does not have to wait for the singleflight owner's admission/build to finish.
	buildAccess buildGate
	// buildAdmission, when set by the owning adapter, admits one heavy build against the SAME
	// residency budget that governs published expansions. Nil keeps the pre-budget behaviour for
	// standalone transport users and tests. It is installed once before Start.
	buildAdmission func(context.Context) (func(), error)
	// buildStopCtx is cancelled by Close so a build waiting for admission is released promptly
	// instead of waiting for its dial context. It never cancels a build that was already admitted.
	buildStopCtx    context.Context
	buildStopCancel context.CancelFunc
	// admissionWait is the current buildAccess holder's cancellable admission wait. Idle delivery
	// cancels it so it need not queue behind unrelated residency capacity. Guarded by stateAccess.
	admissionWait *buildAdmissionWait
	// buildDeviceHook is the failure-injection seam for rebuild tests. Production never sets it.
	buildDeviceHook func() error
	// buildStageHook is a test-only shutdown seam. It runs while buildAccess is still held at the
	// boundary after newBind returned (the egress pool, if any, exists) and after buildDevice
	// returned (the bind has opened and registered its pool callback) but before publication is
	// decided. It only notifies/blocks; it cannot alter the build. Production never sets it.
	buildStageHook func(stage string)
	// upHook and bindUpdateHook are the failure-injection seams for resume/rebind retry tests.
	// Production never sets them. They run at the same points the real device calls would, so a
	// test can make Up or BindUpdate fail and succeed deterministically without a real socket.
	upHook         func(*device.Device) error
	bindUpdateHook func(*device.Device) error
	// recovery is the runtime-lifecycle state: which peers are stale, and the worker that acts on
	// it. See recovery.go and docs/fork/runtime-lifecycle-phase1.5.md.
	recovery recoveryState
	// registration is this endpoint's handle on the runtime coordinator, used to coalesce and
	// bound rebinds. It is inert (not nil) when no coordinator is installed.
	registration       *runtimecoord.Registration
	removeRegistration func()
}

func NewEndpoint(options EndpointOptions) (*Endpoint, error) {
	if options.PrivateKey == "" {
		return nil, E.New("missing private key")
	}
	privateKeyBytes, err := base64.StdEncoding.DecodeString(options.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "decode private key")
	}
	privateKey := hex.EncodeToString(privateKeyBytes)
	ipcConf := "private_key=" + privateKey
	if options.ListenPort != 0 {
		ipcConf += "\nlisten_port=" + F.ToString(options.ListenPort)
	}
	// AmneziaWG device-global obfuscation lines (jc=/h1=/i1=...). awgIpcLines is tag-gated:
	// with with_awg it formats the parameters, and without it a non-empty AWG configuration is
	// an explicit error instead of being silently sent as plain WireGuard.
	awgLines, err := awgIpcLines(options.AmneziaWG)
	if err != nil {
		return nil, err
	}
	ipcConf += awgLines
	var peers []peerConfig
	for peerIndex, rawPeer := range options.Peers {
		// Validate the per-peer keepalive here, where a construction error can still be reported:
		// GenerateIpcLines has no error path once the Device exists. awgKeepaliveSpec is tag-gated,
		// so the AWG 3.x "min-max" form is refused without with_awg instead of being sent as a
		// fixed interval.
		keepaliveSpec, err := awgKeepaliveSpec(rawPeer.PersistentKeepaliveInterval)
		if err != nil {
			return nil, E.Cause(err, "peer ", peerIndex)
		}
		peer := peerConfig{
			allowedIPs:    rawPeer.AllowedIPs,
			keepaliveSpec: keepaliveSpec,
		}
		if rawPeer.Endpoint.Addr.IsValid() {
			peer.endpoint = rawPeer.Endpoint.AddrPort()
		} else if rawPeer.Endpoint.IsDomain() {
			peer.destination = rawPeer.Endpoint
		}
		publicKeyBytes, err := base64.StdEncoding.DecodeString(rawPeer.PublicKey)
		if err != nil {
			return nil, E.Cause(err, "decode public key for peer ", peerIndex)
		}
		if len(publicKeyBytes) != device.NoisePublicKeySize {
			return nil, E.New("invalid public key for peer ", peerIndex, ", required ", device.NoisePublicKeySize, " bytes, got ", len(publicKeyBytes))
		}
		peer.publicKey = device.NoisePublicKey(publicKeyBytes)
		if rawPeer.PreSharedKey != "" {
			preSharedKeyBytes, err := base64.StdEncoding.DecodeString(rawPeer.PreSharedKey)
			if err != nil {
				return nil, E.Cause(err, "decode pre shared key for peer ", peerIndex)
			}
			peer.preSharedKeyHex = hex.EncodeToString(preSharedKeyBytes)
		}
		if len(rawPeer.AllowedIPs) == 0 {
			return nil, E.New("missing allowed ips for peer ", peerIndex)
		}
		if len(rawPeer.Reserved) > 0 {
			if len(rawPeer.Reserved) != 3 {
				return nil, E.New("invalid reserved value for peer ", peerIndex, ", required 3 bytes, got ", len(rawPeer.Reserved))
			}
			copy(peer.reserved[:], rawPeer.Reserved[:])
		}
		peers = append(peers, peer)
	}
	var allowedPrefixBuilder netipx.IPSetBuilder
	for _, peer := range options.Peers {
		for _, prefix := range peer.AllowedIPs {
			allowedPrefixBuilder.AddPrefix(prefix)
		}
	}
	allowedIPSet, err := allowedPrefixBuilder.IPSet()
	if err != nil {
		return nil, err
	}
	allowedAddresses := allowedIPSet.Prefixes()
	if options.MTU == 0 {
		options.MTU = 1408
	}
	if err = validateTunnelMTU(options.MTU, options.Address, options.MTUBoundedBy, options.MTUBoundedRequired); err != nil {
		return nil, err
	}
	// The address table the product queries must not depend on a live Device (see the field comment).
	staticAllowedIPs := &device.AllowedIPs{}
	staticPeers := make([]*device.Peer, len(peers))
	for peerIndex := range staticPeers {
		staticPeers[peerIndex] = &device.Peer{}
	}
	for peerIndex, peer := range peers {
		for _, allowedIP := range peer.allowedIPs {
			staticAllowedIPs.Insert(allowedIP, staticPeers[peerIndex])
		}
	}
	// Shape gating for the selective lazy release. Every condition is a reason the old code kept
	// the Device resident for a purpose the release cannot preserve:
	//   - a listen port is an address passive peers and monitoring rely on;
	//   - keepalive is a timer whose phase a rebuild resets;
	//   - a system stack configures host routes and ports;
	//   - a peer without a configured endpoint is passive (inbound demand), and a domain peer starts
	//     at post-start so a rebuild would re-resolve it at a different time.
	lazyEligible := options.ListenPort == 0 && !options.System && len(peers) > 0
	for _, peer := range peers {
		if !peer.endpoint.IsValid() || peer.keepaliveSpec != "" {
			lazyEligible = false
		}
	}
	buildStopCtx, buildStopCancel := context.WithCancel(context.Background())
	return &Endpoint{
		options:          options,
		peers:            peers,
		ipcConf:          ipcConf,
		allowedAddress:   allowedAddresses,
		staticAllowedIPs: staticAllowedIPs,
		lazyEligible:     lazyEligible,
		buildStopCtx:     buildStopCtx,
		buildStopCancel:  buildStopCancel,
	}, nil
}

func (e *Endpoint) Initialize(memoryPressure func() tun.MemoryPressure) error {
	e.initRecovery()
	// Registered for the endpoint's lifetime: the registration is what bounds recovery to one
	// rebind per window and makes a network change cancel a rebind that belonged to the old one.
	// The coordinator is optional, so an endpoint built without a core still works.
	if coordinator := service.FromContext[*runtimecoord.Coordinator](e.options.Context); coordinator != nil {
		e.registration, e.removeRegistration = coordinator.Register(e.RuntimeResourceLabel())
	} else {
		e.registration, e.removeRegistration = (*runtimecoord.Coordinator)(nil).Register(e.RuntimeResourceLabel())
	}
	options := e.options
	deviceOptions := DeviceOptions{
		Context:         options.Context,
		Logger:          options.Logger,
		System:          options.System,
		Handler:         options.Handler,
		UDPTimeout:      options.UDPTimeout,
		ICMPTimeout:     options.ICMPTimeout,
		UDPMapping:      options.UDPMapping,
		UDPFiltering:    options.UDPFiltering,
		UDPNATMax:       options.UDPNATMax,
		InterfaceFinder: options.InterfaceFinder,
		MemoryPressure:  memoryPressure,
		CreateDialer:    options.CreateDialer,
		Name:            options.Name,
		MTU:             options.MTU,
		Address:         options.Address,
		AllowedAddress:  e.allowedAddress,
	}
	tunDevice, err := NewDevice(deviceOptions)
	if err != nil {
		return E.Cause(err, "create WireGuard device")
	}
	e.tunDevice = tunDevice
	if stack, isStack := tunDevice.(*stackDevice); isStack {
		// The demand half of the release protocol: a retained flow's packet is what asks for the
		// rebuild, because only a new Dial used to be able to. A system stack keeps its own Device
		// lifecycle and never takes the release path, so it is not wired.
		stack.setWake(e.rebuildOnTrafficDemand)
	}
	return nil
}

func (e *Endpoint) Start(postStart bool) error {
	hasDomainPeer := common.Any(e.peers, func(peer peerConfig) bool {
		return peer.destination.IsDomain()
	})
	if postStart != (!e.options.System || hasDomainPeer) {
		return nil
	}
	// Box.Close is legal at any point of Box.Start - the daemon deliberately lets a stop arrive
	// while a start is still running. The expensive part of the build runs OUTSIDE stateAccess so
	// a concurrent Close is not held up by it, and the publish step at the end re-checks the
	// closing flag under the lock: a start that lost the race closes what it built instead of
	// publishing a live device on top of a torn-down endpoint.
	//
	// Holding the lock across the whole build was the first shape of this fix, and it is wrong:
	// wgDevice.IpcSet brings the device up, which runs the pause/network callbacks, and those
	// take the same lock - a self-deadlock.
	// An endpoint with no dialer has no way to reach the network at all, and the bind it would build
	// from it (ClientBind, since a nil dialer cannot provide the listener capability) would fail
	// later, from wireguard-go's own goroutines. Refusing here reports it as the configuration error
	// it is, before a tun stack and a device have been built for a tunnel that cannot carry a packet.
	if e.options.Dialer == nil {
		return E.New("missing dialer for wireguard endpoint")
	}
	// Builds and releases are serialised: they share the bind's egress provider, and a release must
	// not be able to close a bind that a build is still installing. Lock order is buildAccess then
	// stateAccess everywhere.
	e.lockBuildGateForLifecycle()
	defer e.buildAccess.Unlock()
	// Phase A cold start for the lazyEligible shape: the first Start starts the (cheap) stack but
	// does not take a bind or build/publish the heavy wireguard-go Device. The endpoint enters the
	// same deferred state a released chain uses; the existing beginUse single-flight (buildAccess)
	// constructs the Device on the first real demand, and every later rebuild/release path is
	// unchanged. listen_port/keepalive/system/domain/passive shapes are not lazyEligible and keep
	// the original eager Start below. The shape verdict is fixed at construction; the state is
	// re-read under stateAccess and Close still wins at the publish check below.
	e.stateAccess.Lock()
	coldLazy := e.lazyEligible && e.device.Load() == nil && !e.everPublished && !e.deferred && !e.closing
	e.stateAccess.Unlock()
	var bind conn.Bind
	var egressPool *tun.UDPEgressPool
	published := false
	var err error
	if coldLazy {
		if err = e.validateEgressPoolOptions(); err != nil {
			return err
		}
	}
	if !coldLazy {
		bind, egressPool, err = e.newBind()
		if err != nil {
			return err
		}
		defer func() { e.cleanupBuildEgressPool(egressPool, published) }()
		if e.buildStageHook != nil {
			e.buildStageHook(buildStageAfterBind)
		}
	}
	if err = e.startStack(); err != nil {
		return err
	}
	var wgDevice *device.Device
	var wgPeers []*device.Peer
	if !coldLazy {
		wgDevice, wgPeers, err = e.buildDevice(bind)
		if err != nil {
			return err
		}
		if e.buildStageHook != nil {
			e.buildStageHook(buildStageAfterDevice)
		}
	}
	// Register the pause callbacks BEFORE taking the lock.
	//
	// # Why this call may not sit inside the critical section (LX 084's family)
	//
	// The pause manager invokes every callback INLINE, while holding its own `access` mutex
	// (sing/service/pause/default.go: `DevicePause` takes `d.access` and calls `d.emit`, a plain
	// `for … element.Value(event)` loop with no unlock in between). `onPauseUpdated` takes
	// `stateAccess`, because it must read `e.device` and publish `e.networkPaused`. Registering
	// under `stateAccess` therefore put the two locks in both orders at once:
	//
	//	startDevice / Close : stateAccess -> pause.access   (RegisterCallback / UnregisterCallback)
	//	DevicePause et al.  : pause.access -> stateAccess   (emit -> onPauseUpdated)
	//
	// That is an ABBA deadlock, and its blast radius is the LX 084 one rather than a stalled
	// endpoint: `pause.access` is held forever, so every later `emit`, `RegisterCallback` and
	// `RegisterTicker` blocks behind it - including `URLTestGroup.Touch`'s `RegisterTicker` on the
	// DIAL path, which takes it under the group's own lock. Every new flow through every urltest
	// group stops, with no log line, until the process restarts.
	//
	// `Endpoint.Close` runs on every config reload and every Box teardown, and the pause events
	// arrive from platform power handlers on an independent goroutine set, so the pair is reached by
	// ordinary use rather than by an exotic interleaving.
	//
	// # What replaces the lock here, and why it is enough
	//
	// The lock was there so a `Close` that is already waiting sees the callbacks and gives them up.
	// That is preserved by ordering instead of by mutual exclusion: the handles are PUBLISHED under
	// `stateAccess` below, in the same critical section that checks `closing`. So the two orders are
	// exhaustive -
	//
	//   - Close first: `closing` is set, the check below returns os.ErrClosed before anything is
	//     published, and the registration is undone on the way out;
	//   - registration first: the handles are already in `e.pauseCallback` when Close takes the
	//     lock, and Close gives them up.
	//
	// The callback is registered before the device is published, which is the safe direction: an
	// event that arrives in that window finds `e.device` nil and returns, exactly as it did before
	// this change, and the publish below is what makes later events effective.
	//
	// # Why the delivery stays SYNCHRONOUS
	//
	// A pause is a resource contract, not a notification: `EventNetworkPause` must have RELEASED the
	// UDP socket by the time `DevicePause()` returns, which is what the platform suspend path relies
	// on (`TestPauseWakeCyclesInterleavedWithRebindsKeepOneSocket` asserts the release at the
	// boundary with no grace period). Handing the event to a queue would make that contract a race,
	// so the cycle is broken on THIS side instead of by deferring the callback.
	var pauseManager pause.Manager
	var registeredPause, registeredWake *list.Element[pause.Callback]
	pauseManager = service.FromContext[pause.Manager](e.options.Context)
	registered := pauseManager != nil
	if registered {
		// REGISTERED HERE, outside stateAccess, which is the whole point of the lock-order note
		// above: the pre-fix code registered these while holding stateAccess, so a manager that was
		// mid-`emit` (holding pause.access and waiting for stateAccess) deadlocked against a Start
		// that held stateAccess and wanted pause.access. Doing it before the lock is taken removes
		// that cycle while keeping the callbacks SYNCHRONOUS, which the resource contract needs.
		//
		// These two assignments were MISSING. `34cc5834d9a` moved the registration out of the locked
		// section as this comment describes and deleted the calls without re-adding them, so
		// registeredPause/registeredWake were always nil and the publish below stored nils: the
		// endpoint never received EventNetworkPause, and the DeviceWake recovery nudge never fired.
		// Nothing caught it because the package's tests register the callbacks BY HAND on a fake
		// manager and never call Start, so no test exercised the production registration path.
		registeredPause = pauseManager.RegisterCallback(e.onPauseUpdated)
		registeredWake = pauseManager.RegisterCallback(e.onDeviceWake)
	}

	e.stateAccess.Lock()
	if e.closing {
		// Close ran while this device was being built. Nothing was published, so nothing owns the
		// device: close it here rather than leaving it running against a torn-down endpoint.
		// The registrations above are released OUTSIDE the lock, so a Close that is already holding
		// it is not blocked behind us.
		e.stateAccess.Unlock()
		if registered {
			pauseManager.UnregisterCallback(registeredPause)
			pauseManager.UnregisterCallback(registeredWake)
		}
		if wgDevice != nil {
			wgDevice.Close()
		}
		return os.ErrClosed
	}
	if coldLazy {
		// Same observable "absent, rebuilt on demand" state as a released chain, plus the config-only
		// address table the routing queries already rely on across a release. No Device is published,
		// so the residency budget still reports Expanded=false (nothing to evict yet).
		e.deferred = true
		e.addressingReady = true
		e.suspended.Store(true)
	} else {
		e.publishLocked(wgDevice, wgPeers)
		published = true
	}
	e.pause = pauseManager
	if registered {
		// Published under the lock, in the same critical section as the `closing` check above: that
		// pairing is what replaces the mutual exclusion the registration used to hold.
		e.pauseCallback = registeredPause
		e.deviceWakeCallback = registeredWake
	}
	// A pause that arrived before this device was published could not be applied by the callback
	// (it saw a nil device), and bindListenPort has already brought the device up. Apply the current
	// state now, under the same lock the callback takes, so a pause-before-first-packet start does
	// not leave a live socket on a paused network.
	if pauseManager != nil && pauseManager.IsNetworkPaused() {
		e.networkPaused = true
		if wgDevice != nil {
			wgDevice.Down()
		}
	}
	e.stateAccess.Unlock()

	return nil
}

// startStack starts the gVisor stack exactly once. A rebuild creates a new wireguard-go Device
// over the same stack; it must not restart the stack, because that would tear down every flow the
// suspension contract promised to preserve.
func (e *Endpoint) startStack() error {
	e.stateAccess.Lock()
	started := e.stackStarted
	e.stateAccess.Unlock()
	if started {
		return nil
	}
	if err := e.tunDevice.Start(); err != nil {
		return err
	}
	e.stateAccess.Lock()
	e.stackStarted = true
	e.stateAccess.Unlock()
	return nil
}

// validateEgressPoolOptions refuses an enabled UDP egress pool whose three mandatory callbacks are
// unset. It is pure field validation with no bind, pool allocation or Device: a cold-lazy Start has
// no bind to build yet, but the configuration error must still be reported at Start rather than
// surfacing from wireguard-go's own goroutine on the first dial.
func (e *Endpoint) validateEgressPoolOptions() error {
	udpListener, isUDPListener := common.Cast[dialer.UDPListener](e.options.Dialer)
	if !isUDPListener {
		return nil
	}
	_, egressEnabled := udpListener.UDPListenerControl()
	if !egressEnabled {
		return nil
	}
	egressPoolOptions := e.options.EgressPoolOptions
	if egressPoolOptions.InterfaceMonitor == nil {
		return E.New("missing InterfaceMonitor in EgressPoolOptions for wireguard endpoint ",
			e.options.Tag, ": the UDP egress pool dereferences it when it takes a port (sing-tun ",
			"udp_egress.go:119) and the failure would be a nil pointer dereference on ",
			"wireguard-go's own goroutine rather than an error here")
	}
	if egressPoolOptions.InterfaceFinder == nil {
		return E.New("missing InterfaceFinder in EgressPoolOptions for wireguard endpoint ",
			e.options.Tag, ": the UDP egress pool registers an interface callback with it ",
			"(sing-tun udp_egress.go:125) and the failure would be a nil pointer dereference on ",
			"wireguard-go's own goroutine rather than an error here")
	}
	if egressPoolOptions.Logger == nil {
		return E.New("missing Logger in EgressPoolOptions for wireguard endpoint ",
			e.options.Tag, ": the UDP egress pool logs a per-member listen failure through it ",
			"(sing-tun udp_egress.go:218), and a failure that has nothing to report it with is a ",
			"nil pointer dereference instead of the warning it was meant to be")
	}
	return nil
}

// newBind builds one bind. It is called once per heavy chain: at Start and again on every rebuild,
// because closing the Device closes the bind with it.
//
// The egress pool is NOT rebuilt: it is owned by the endpoint and only attached to the bind. The
// bind's Close only calls SetEgressPort(0) on it, so a release/reopen pair does not churn the
// interface registration. The pool's three mandatory callbacks are validated before a device
// exists, both at a cold-lazy Start and here, before the pool is allocated.
const (
	buildStageAfterBind   = "after_bind"
	buildStageAfterDevice = "after_device"
)

func (e *Endpoint) newBind() (conn.Bind, *tun.UDPEgressPool, error) {
	var bind conn.Bind
	var egressPool *tun.UDPEgressPool
	udpListener, isUDPListener := common.Cast[dialer.UDPListener](e.options.Dialer)
	if isUDPListener {
		listenerControl, egressEnabled := udpListener.UDPListenerControl()
		// Only the bind gets the family-tolerant view. The egress pool keeps the raw control,
		// where a per-member failure is already tolerated by the pool itself.
		standardBind := conn.NewStdNetBind(familyTolerantListenerControl(listenerControl)).(*conn.StdNetBind)
		if e.options.ListenPort == 0 && len(e.peers) == 1 && e.peers[0].endpoint.IsValid() {
			standardBind.SetSinglePeerMode()
		}
		if egressEnabled {
			// The egress pool dereferences three fields of this struct UNCONDITIONALLY, from
			// wireguard-go's own goroutines: InterfaceMonitor at SetEgressPort (sing-tun
			// udp_egress.go:119), InterfaceFinder at its bind and at Close (:125, :177, :83), and Logger
			// on the warning path (:218). Their ZERO VALUE is therefore not "unset", it is a nil
			// dereference inside RoutineTUNEventReader - reached from BindUpdate, which is reached from
			// the recovery worker - where no recover can catch it and the process dies.
			//
			// MEASURED: a caller that sets only the fields it cares about panics the whole test binary
			// the first time the bind opens a port.
			//
			// The in-tree callers are all safe - protocol/wireguard/endpoint.go, protocol/openvpn and
			// protocol/tailscale each fill all three from their network manager - so this refuses
			// exactly the configuration that would have crashed later, and refuses it as the
			// configuration error it is, BEFORE a device exists. A check here rather than in sing-tun
			// because the missing guard is in the pinned fork, which this repository does not write to.
			if err := e.validateEgressPoolOptions(); err != nil {
				return nil, nil, err
			}
			egressPoolOptions := e.options.EgressPoolOptions
			egressPoolOptions.Control = listenerControl
			pool, poolErr := e.egressPoolForBind(egressPoolOptions)
			if poolErr != nil {
				return nil, nil, poolErr
			}
			egressPool = pool
			standardBind.SetEgressProvider(egressPool)
		}
		powerManager := service.FromContext[*powerreport.Manager](e.options.Context)
		if powerManager != nil {
			recorder := powerManager.Recorder()
			if recorder != nil {
				attribution := &powerreport.Attribution{Endpoint: e.options.Tag}
				counter := recorder.TrafficCounter(powerreport.TrafficEndpoint, e.options.Tag)
				standardBind.SetIOActivityFuncs(func(size int) {
					if recorder.Touch(powerreport.DirectionInbound, size, attribution) {
						counter.CountIn(int64(size))
					}
				}, func(size int) {
					if recorder.Touch(powerreport.DirectionOutbound, size, attribution) {
						counter.CountOut(int64(size))
					}
				})
			}
		}
		bind = standardBind
	} else {
		var (
			isConnect   bool
			connectAddr netip.AddrPort
			reserved    [3]uint8
		)
		if len(e.peers) == 1 {
			reserved = e.peers[0].reserved
			if e.peers[0].endpoint.IsValid() {
				isConnect = true
				connectAddr = e.peers[0].endpoint
			}
		}
		clientBind := NewClientBind(e.options.Context, e.options.Logger, e.options.Dialer, isConnect, connectAddr, reserved)
		if e.options.AmneziaWG.IsSet() {
			// AWG protects the bytes after the message type; the Reserved-byte rewrite this bind
			// performs for WARP-style peers would corrupt every protected header.
			clientBind.SetAWGTransparent(true)
		}
		bind = clientBind
	}
	if isUDPListener || len(e.peers) > 1 {
		for _, peer := range e.peers {
			if peer.endpoint.IsValid() && peer.reserved != [3]uint8{} {
				bind.SetReservedForEndpoint(peer.endpoint, peer.reserved)
			}
		}
	}
	return bind, egressPool, nil
}

// egressPoolForBind returns the endpoint's single UDP egress pool, creating it only while the
// endpoint is still live. The stateAccess critical section makes the closing check and the pool
// installation one order against Close: once Close has set closing, no build can create or install
// a pool on the closed endpoint.
func (e *Endpoint) egressPoolForBind(options tun.UDPEgressPoolOptions) (*tun.UDPEgressPool, error) {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	if e.closing {
		return nil, os.ErrClosed
	}
	if e.egressPool == nil {
		e.egressPool = tun.NewUDPEgressPool(options)
	}
	return e.egressPool, nil
}

// cleanupBuildEgressPool releases the pool a build used when that build will not leave it alive:
// the build failed (published=false) or Close has won (closing=true), including a Close that
// raced the build after it had obtained the pool. The pointer is cleared under stateAccess only if
// it is still this endpoint's pool. Closing outside the lock and after the caller's Device.Close is
// deliberate: a bind Up that raced Close may have re-registered the pool's interface callback, so
// this final Close runs after the build's Device has been detached/closed and unregisters it.
func (e *Endpoint) cleanupBuildEgressPool(pool *tun.UDPEgressPool, published bool) {
	if pool == nil {
		return
	}
	e.stateAccess.Lock()
	closing := e.closing
	if (!published || closing) && e.egressPool == pool {
		e.egressPool = nil
	}
	e.stateAccess.Unlock()
	if !published || closing {
		pool.Close()
	}
}

// newTunTarget gives one wireguard-go Device its private tun view.
//
// The gVisor-backed stack hands out a fresh attachment per Device, which is what makes "close the
// Device without closing the stack" possible. Devices that are not attachment-capable (the system
// stack and the package's test doubles) keep the historical shape: one tun object reused as the
// wireguard-go tun. Those shapes are not eligible for the lazy release anyway.
func (e *Endpoint) newTunTarget() wgTun.Device {
	if provider, isProvider := e.tunDevice.(attachmentProvider); isProvider {
		return provider.newAttachment()
	}
	return e.tunDevice
}

// buildDevice constructs one complete heavy chain: the tun target, the wireguard-go Device, the IPC
// configuration and the up transition. The caller owns publication and the failure path (the
// returned error already closed what this function built).
func (e *Endpoint) buildDevice(bind conn.Bind) (*device.Device, []*device.Peer, error) {
	logger := &device.Logger{
		Verbosef: func(format string, args ...any) {
			e.options.Logger.Debug(fmt.Sprintf(strings.ToLower(format), args...))
		},
		Errorf: func(format string, args ...any) {
			e.options.Logger.Error(fmt.Sprintf(strings.ToLower(format), args...))
		},
	}
	wgDevice := device.NewDevice(e.options.Context, &returnDeviceWrapper{Device: e.newTunTarget(), endpoint: e}, bind, logger, e.options.Workers)
	// The endpoint's coordinator-leased recovery (sessionStateChanged -> recoveryLoop -> RebindStale)
	// is the single rebind owner for this consumer. The pinned fork's own give-up/early/nudge
	// self-heal is enabled by default and calls Device.BindUpdate directly, outside the
	// generation/lease window and without this endpoint's failure bookkeeping: with both enabled one
	// stale handshake series reopened the real socket twice. Disable the fork mechanism at
	// construction, before IpcSet/Up can start a handshake, and keep this endpoint's path.
	wgDevice.SetGiveUpRebind(false, false)
	// Observe session transitions from the moment a peer can start one. SetSessionStateFunc does
	// not replay current state, and Up() (inside bindListenPort below) starts peers and sends the
	// initial persistent-keepalive handshake synchronously; registering after Up lost that
	// Handshake transition, so the early trigger could never arm. The callback only records state
	// and nudges the recovery worker (cheap, serialized per peer, never calls back into Device);
	// publication and the worker's settle window are handled by the caller.
	wgDevice.SetSessionStateFunc(e.sessionStateChanged)
	domainPeers := make(map[device.NoisePublicKey]*peerConfig)
	for peerIndex, peer := range e.peers {
		if peer.destination.IsDomain() {
			domainPeers[peer.publicKey] = &e.peers[peerIndex]
		}
	}
	if len(domainPeers) > 0 {
		wgDevice.SetEndpointResolverFunc(func(publicKey device.NoisePublicKey) ([]conn.Endpoint, error) {
			peer, found := domainPeers[publicKey]
			if !found {
				return nil, nil
			}
			addresses, lookupErr := e.options.ResolvePeer(peer.destination.Fqdn)
			if lookupErr != nil {
				return nil, lookupErr
			}
			endpoints := make([]conn.Endpoint, 0, len(addresses))
			for _, address := range addresses {
				destination := netip.AddrPortFrom(address, peer.destination.Port)
				if peer.reserved != ([3]uint8{}) {
					bind.SetReservedForEndpoint(destination, peer.reserved)
				}
				endpoint, parseErr := bind.ParseEndpoint(destination.String())
				if parseErr != nil {
					return nil, parseErr
				}
				endpoints = append(endpoints, endpoint)
			}
			return endpoints, nil
		})
	}
	var ipcConf strings.Builder
	ipcConf.WriteString(e.ipcConf)
	for _, peer := range e.peers {
		ipcConf.WriteString(peer.GenerateIpcLines())
	}
	err := wgDevice.IpcSet(ipcConf.String())
	if err != nil {
		wgDevice.Close()
		// The IPC configuration is NOT included, and that is the point.
		//
		// # What was leaking
		//
		// This returned `E.Cause(err, "setup wireguard: \n", ipcConf.String())`, and that string
		// begins `private_key=<hex>` and carries every peer's `preshared_key=<hex>`. A failed IpcSet
		// is a ROUTINE event - a malformed allowed_ip, a key the kernel rejects, a port conflict -
		// and each one put the device's identity key and every PSK into an error that the caller
		// logs, wraps, or hands to an SDK. An operator pasting that error into a bug report, or a
		// crash reporter shipping it, would disclose the keys themselves.
		//
		// # Why the fix is not a redaction pass
		//
		// Filtering the text would mean deciding, at the point of the error, which substrings are
		// secret - and that decision is exactly the kind that goes stale: a new IPC field, a new key
		// format, a peer option that carries a token. The configuration is therefore not passed at
		// all. What is kept is everything an operator needs to locate the failure: the subsystem,
		// the underlying parser error (which names the offending FIELD, not its value), and the peer
		// count, so a multi-peer configuration can be narrowed down.
		//
		// The underlying error is NOT swallowed: it is the cause, so `errors.Is`/`errors.As` and the
		// full text still work.
		return nil, nil, E.Cause(err, "setup wireguard: configure device with ",
			strconv.Itoa(len(e.peers)), " peer(s); the configuration itself is deliberately omitted from "+
				"this error because it contains private key material")
	}
	if err = e.bindListenPort(wgDevice); err != nil {
		wgDevice.Close()
		return nil, nil, err
	}
	wgPeers := make([]*device.Peer, 0, len(e.peers))
	for _, peer := range e.peers {
		wgPeer, loaded := wgDevice.LookupActivePeer(peer.publicKey)
		if loaded {
			wgPeers = append(wgPeers, wgPeer)
		}
	}
	return wgDevice, wgPeers, nil
}

// publishLocked makes a built chain the endpoint's live chain. It must be called with stateAccess
// held and after the caller re-checked `closing`.
func (e *Endpoint) publishLocked(wgDevice *device.Device, wgPeers []*device.Peer) {
	e.tunDevice.SetDevice(wgDevice, wgPeers)
	e.device.Store(wgDevice)
	// A fresh device is brought up synchronously by bindListenPort; any failure remembered for the
	// previous device belongs to the generation that is being replaced.
	e.resumeErr = nil
	e.everPublished = true
	e.deferred = false
	e.addressingReady = true
}

// detachLocked removes the live chain from the endpoint and detaches the peer routes, so no packet
// from a flow that stays in the stack can reach the Device that is about to be closed. It returns
// the Device (nil when none was live); the caller closes it outside the lock.
func (e *Endpoint) detachLocked() *device.Device {
	wgDevice := e.device.Swap(nil)
	if wgDevice == nil {
		return nil
	}
	// The released device is going away and the chain is rebuilt on demand: a failure of its last
	// Up/BindUpdate must not be replayed against the next device.
	e.resumeErr = nil
	if provider, isProvider := e.tunDevice.(attachmentProvider); isProvider {
		provider.clearDevice()
	}
	return wgDevice
}

// MinimumIPv6TunnelMTU is the smallest inner IP MTU over which IPv6 can be carried, from RFC 8200
// section 5: every link on an IPv6 path must carry 1280 bytes, and a tunnel interface is a link.
//
// It is exported because protocol/wireguard has to name it too: a nested endpoint's MTU can be bounded
// by a detour's capacity, and the remedy it reports is the detour MTU that would prove this much
// capacity. One definition, read from both places, is the point.
const MinimumIPv6TunnelMTU = 1280

// minimumIPv6TunnelMTU is the in-package reading of the exported constant above, kept so the validation
// below and its tests read as they did before the export.
const minimumIPv6TunnelMTU = MinimumIPv6TunnelMTU

// validateTunnelMTU refuses a tunnel whose MTU cannot carry the addresses it is configured with.
//
// # The two cases that must NOT be conflated
//
// An MTU below 1280 is not universally illegal - it is illegal FOR IPv6, and it is a legal special
// case for an IPv4-only tunnel, where a small MTU is a legitimate way to fit a narrow path. A blanket
// floor would reject those configurations, which is why this refuses exactly one combination: an IPv6
// address configured on a tunnel whose MTU cannot carry IPv6.
//
// # What the refusal replaces
//
// Today such a configuration is accepted, and then fails per flow: sing-tun's dispatcher refuses an
// IPv6 flow whose port reports an MTU below header.IPv6MinimumMTU
// (flow_dispatch.go:502-505, `if packet.ipVersion == 6 && effectiveMTU != 0 && effectiveMTU <
// header.IPv6MinimumMTU { return nil, createFlowUnsupported }`), so the operator sees a flow that is
// "unsupported" rather than an MTU that is too small, and IPv4 through the same endpoint keeps
// working - which makes the real cause very hard to see. The address the operator configured is
// unreachable by construction, so the honest place to say so is construction.
//
// # Why the address list, and not the MTU alone
//
// `Address` is the tunnel's own address set, and it is what the endpoint hands to the device and
// judges flows against. An IPv6 prefix there means this endpoint is expected to carry IPv6; no IPv6
// prefix means it is an IPv4-only tunnel, whatever the MTU, and it is left exactly as it was.
func validateTunnelMTU(
	mtu uint32,
	addresses []netip.Prefix,
	// boundedBy names the `detour` whose proven capacity produced the MTU, and is empty when the value
	// is the operator's own. It changes the ADVICE, never the decision: both cases are refused, because
	// an IPv6 address is unreachable on a tunnel below 1280 whichever way the number was arrived at.
	boundedBy string,
	// boundedRequired is the `mtu` the detour would need in order to prove a capacity large enough for
	// this tunnel to carry IPv6, and is meaningful only when boundedBy is set. It is handed in rather
	// than re-derived here: the header lengths and the detour's own encapsulation are common/dialer's
	// arithmetic, and a second derivation in this package would be a second thing to keep in step.
	boundedRequired uint32,
) error {
	if mtu >= minimumIPv6TunnelMTU {
		return nil
	}
	for _, prefix := range addresses {
		if !prefix.Addr().Is6() || prefix.Addr().Is4In6() {
			continue
		}
		if boundedBy != "" {
			// The one remediation the operator cannot perform is the one the generic message leads
			// with, so it must not be offered here at all: `mtu` is derived from `detour`, and a larger
			// configured value is clamped straight back to this same number. The reachable levers are
			// named instead, and the detour's own number is given as a value rather than as a
			// description of one, because it is the thing the operator has to go and change.
			//
			// MEASURED: a detour with a 1210-byte inner MTU produces a 1130-byte nested MTU, and the
			// detour would need 1210 + (1280 - 1130) = 1360 bytes of its own for this tunnel to carry
			// the address.
			return E.New("`mtu` ", mtu, " cannot carry the IPv6 address ", prefix.Addr(),
				": an IPv6 path requires at least ", minimumIPv6TunnelMTU,
				" bytes (RFC 8200 section 5), so the configured address is unreachable. ",
				"This MTU was not configured: it is the capacity detour `", boundedBy,
				"` proves for a tunnel nested inside it, so raising `mtu` cannot help - any larger value ",
				"is clamped back to ", mtu, ". Raise the detour's own `mtu` to at least ",
				boundedRequired, " bytes, or remove the IPv6 address to run an IPv4-only tunnel at ",
				"this MTU")
		}
		return E.New("`mtu` ", mtu, " cannot carry the IPv6 address ", prefix.Addr(),
			": an IPv6 path requires at least ", minimumIPv6TunnelMTU,
			" bytes (RFC 8200 section 5), so the configured address is unreachable. ",
			"Raise `mtu` to at least ", minimumIPv6TunnelMTU,
			", or remove the IPv6 address to run an IPv4-only tunnel at this MTU")
	}
	return nil
}

// bindListenPort brings the device up and makes a configured `listen_port` a fact of the running
// endpoint rather than a line of text in the IPC configuration.
//
// # The two failures this closes
//
// wireguard-go opens the bind from the UP transition, not from IpcSet: `BindUpdate` closes the
// existing sockets and then returns immediately when the device is not up, and the transition that
// actually opens them is driven by the tun device's event channel - an ASYNCHRONOUS goroutine
// (`device.RoutineTUNEventReader`). So `listen_port=N` reached `device.net.port` and the bind was
// opened later, off whichever goroutine happened to observe the event. Two things followed:
//
//  1. Start returned before the socket existed. The port was still free after a successful Start, so
//     the endpoint was published as ready while nothing could receive on it, and anything that
//     checked the port - a monitoring probe, a second instance starting on the same port - got the
//     answer "free" from an endpoint that was about to take it.
//  2. A bind failure was SWALLOWED. When the port was already held by another process, `IpcSet`
//     succeeded (its own BindUpdate was a no-op on a device that was not up yet), Start returned nil,
//     and the failure surfaced only later as a logged "Unable to update bind" while the device fell
//     back to down. The endpoint then had no socket at all and no error to the operator:
//     `listen_port` was configured, silently not honoured, and the tunnel was dead.
//
// # The order, and why it is this order
//
//  1. Up() - the bind is opened HERE, synchronously, and its error is returned. This is the only
//     state in which wireguard-go opens sockets, so a port that cannot be bound fails Start.
//  2. With a pinned port, read back the port the device reports and, when it is not the configured
//     one, re-apply the pin. The device's asynchronous up transition can interleave with the
//     `listen_port` line of IpcSet, and `netc.port` is assigned from the bind's own return value, so
//     a concurrent open with port 0 could replace the pinned port with an ephemeral one - silently,
//     with no error anywhere. Re-applying the pin is deterministic precisely because it runs after
//     the device is up; it happens only when the port is wrong, so the normal path opens one bind.
//  3. Verify. A dialer that cannot own a listening socket at all - ClientBind, which is the bind for a
//     detour and has no local port of its own - reports actualPort 0 instead of failing. That is a
//     capability boundary rather than a transient error, so it is reported as one: the operator asked
//     for a listening port and this endpoint cannot provide one.
//
// It deliberately does not substitute another dialer to make the bind succeed. The dialer carries the
// operator's detour, bind_interface and routing mark, and opening a listening socket on a path the
// operator did not choose would be a worse failure than refusing to start.
func (e *Endpoint) bindListenPort(wgDevice *device.Device) error {
	err := wgDevice.Up()
	if err != nil {
		return E.Cause(err, "bring up wireguard device")
	}
	actualPort := e.currentListenPort(wgDevice)
	if e.options.ListenPort == 0 {
		// Dynamic allocation: there is nothing to verify. The port the kernel chose is still worth
		// reporting, because it is the one fact about this endpoint an operator cannot otherwise see.
		if actualPort != 0 {
			e.options.Logger.Info("wireguard[", e.options.Tag, "] listening on port ", actualPort)
		}
		return nil
	}
	if actualPort != e.options.ListenPort {
		err = wgDevice.IpcSet("listen_port=" + F.ToString(e.options.ListenPort) + "\n")
		if err != nil {
			return E.Cause(err, "bind listen_port ", e.options.ListenPort)
		}
		actualPort = e.currentListenPort(wgDevice)
		if actualPort != e.options.ListenPort {
			return E.New("listen_port ", e.options.ListenPort,
				" is not bound: this endpoint's dialer cannot own a listening socket (the device reports port ",
				actualPort, ")")
		}
	}
	e.options.Logger.Info("wireguard[", e.options.Tag, "] listening on port ", actualPort)
	return nil
}

func (e *Endpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if !destination.Addr.IsValid() {
		return nil, E.Cause(os.ErrInvalid, "invalid non-IP destination")
	}
	if err := e.resumeForCaller(ctx); err != nil {
		return nil, err
	}
	release, err := e.beginUse(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	conn, dialErr := e.tunDevice.DialContext(ctx, network, destination)
	if dialErr != nil {
		return nil, dialErr
	}
	if N.NetworkName(network) == N.NetworkUDP {
		return e.trackUDPAssociation(conn), nil
	}
	return conn, nil
}

// SetBuildAdmission installs the heavy-build admission hook owned by the adapter. It is called
// once at construction, before Start; nil (the standalone transport default) leaves builds
// unconstrained exactly as they were before the residency budget existed.
func (e *Endpoint) SetBuildAdmission(acquire func(context.Context) (func(), error)) {
	if e == nil {
		return
	}
	e.buildAdmission = acquire
}

// acquireBuildAdmission waits for one heavy-build permit if an owner installed the hook. The
// returned release is idempotent and must run on every exit of the build path. The admission
// context is cancelled by the caller's ctx, Close, or idle delivery's wait interrupt; the release
// itself does not depend on that cancellation.
func (e *Endpoint) acquireBuildAdmission(ctx context.Context, wait *buildAdmissionWait) (func(), error) {
	if wait != nil && wait.ctx.Err() != nil {
		return nil, wait.ctx.Err()
	}
	if e.buildAdmission == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	buildStopCtx := e.buildStopCtx
	if buildStopCtx == nil {
		buildStopCtx = context.Background()
	}
	if err := buildStopCtx.Err(); err != nil {
		return nil, os.ErrClosed
	}
	admissionCtx, cancel := context.WithCancel(ctx)
	stopClose := context.AfterFunc(buildStopCtx, cancel)
	stopWait := func() bool { return false }
	if wait != nil {
		stopWait = context.AfterFunc(wait.ctx, cancel)
	}
	release, err := e.buildAdmission(admissionCtx)
	// context.AfterFunc propagates idle/Close cancellation asynchronously. At the synchronous
	// grant handoff check the cancellation SOURCES directly, not only the derived admissionCtx:
	// a pressure-callback interrupt on another goroutine (or a single processor) can cancel the
	// wait just before the Manager inventories/grants while the derived ctx is still alive.
	handoffErr := func() error {
		if buildStopCtx.Err() != nil {
			return os.ErrClosed
		}
		if wait != nil && wait.ctx.Err() != nil {
			return wait.ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return admissionCtx.Err()
	}()
	if err == nil && handoffErr != nil {
		// The grant and the cancellation raced. The Manager may already have counted the
		// reservation; return it before this caller can touch the lifecycle/build gates. No
		// caller receives a release handle for a request that has already been cancelled.
		if release != nil {
			release()
		}
		release = nil
		err = handoffErr
	}
	stopWait()
	stopClose()
	cancel()
	if err != nil {
		if buildStopCtx.Err() != nil {
			return nil, os.ErrClosed
		}
		if wait != nil && wait.ctx.Err() != nil {
			return nil, wait.ctx.Err()
		}
		return nil, err
	}
	if release == nil {
		release = func() {}
	}
	return release, nil
}

func (e *Endpoint) reportBuildAdmissionFailure(err error) error {
	e.stateAccess.Lock()
	closing := e.closing
	e.stateAccess.Unlock()
	if closing || errors.Is(err, os.ErrClosed) {
		return os.ErrClosed
	}
	return err
}

// beginUse is the flow-creation side of the release protocol.
//
// It holds buildAccess across BOTH the (possible) rebuild and the increment of activeUses. That
// ordering is the whole mutual exclusion: a suspend also takes buildAccess before it may release
// anything, so it can never observe "no device and no use" in the window between a rebuild
// publishing a device and the dial starting to use it.
func (e *Endpoint) beginUse(ctx context.Context) (func(), error) {
	if err := e.buildAccess.LockContext(ctx); err != nil {
		return nil, err
	}
	defer e.buildAccess.Unlock()
	wait := e.beginBuildAdmissionWait()
	defer e.endBuildAdmissionWait(wait)

	e.stateAccess.Lock()
	if e.closing {
		e.stateAccess.Unlock()
		return nil, os.ErrClosed
	}
	if wgDevice := e.device.Load(); wgDevice != nil {
		if e.suspended.Load() || e.resumeErr != nil {
			if e.networkPaused {
				e.suspended.Store(false)
			} else if err := e.resumeUpLocked(wgDevice); err != nil {
				e.stateAccess.Unlock()
				return nil, err
			}
		}
		e.activeUses++
		e.stateAccess.Unlock()
		return e.releaseUse, nil
	}
	everPublished, deferred := e.everPublished, e.deferred
	if !everPublished && !deferred {
		// Never started: the stack is not running either, so keep the endpoint's previous error
		// surface (the dial fails from the stack, exactly as it did before this mechanism).
		e.activeUses++
		e.stateAccess.Unlock()
		return e.releaseUse, nil
	}
	if deferred && adapter.IsBackgroundProbe(ctx) {
		// A released or cold-lazy chain is a suspended resource: the probe must not be what builds it.
		e.stateAccess.Unlock()
		return nil, adapter.ErrResourceSuspended
	}
	if err := ctx.Err(); err != nil {
		// A demand that is already cancelled must not start the heavy build. The deferred state is
		// left intact, so the next live demand still builds exactly once.
		e.stateAccess.Unlock()
		return nil, err
	}
	// Demand: a caller that is not a background probe resumes the endpoint and pays the rebuild.
	e.suspended.Store(false)
	hook := e.buildDeviceHook
	e.stateAccess.Unlock()

	admissionRelease, admissionErr := e.acquireBuildAdmission(ctx, wait)
	if admissionErr != nil {
		return nil, e.reportBuildAdmissionFailure(admissionErr)
	}
	admissionHeld := true
	releaseAdmission := func() {
		if admissionHeld {
			admissionHeld = false
			admissionRelease()
		}
	}
	defer releaseAdmission()

	if hook != nil {
		if hookErr := hook(); hookErr != nil {
			return nil, E.Cause(hookErr, "rebuild wireguard device")
		}
	}
	bind, egressPool, err := e.newBind()
	if err != nil {
		return nil, err
	}
	published := false
	defer func() { e.cleanupBuildEgressPool(egressPool, published) }()
	if e.buildStageHook != nil {
		e.buildStageHook(buildStageAfterBind)
	}
	wgDevice, wgPeers, err := e.buildDevice(bind)
	if err != nil {
		return nil, err
	}
	if e.buildStageHook != nil {
		e.buildStageHook(buildStageAfterDevice)
	}
	e.stateAccess.Lock()
	if e.closing {
		e.stateAccess.Unlock()
		wgDevice.Close()
		return nil, os.ErrClosed
	}
	e.publishLocked(wgDevice, wgPeers)
	if e.networkPaused {
		wgDevice.Down()
	}
	e.activeUses++
	published = true
	e.stateAccess.Unlock()
	releaseAdmission()
	e.options.Logger.Debug("wireguard[", e.options.Tag, "] rebuilt the wireguard-go device on demand")
	return e.releaseUse, nil
}

func (e *Endpoint) releaseUse() {
	e.stateAccess.Lock()
	e.activeUses--
	e.stateAccess.Unlock()
}

// acquireDevice hands out the CURRENT device for a caller that must not wake a released chain (a
// rebind or an inbound packet write). It returns nil when no device is published, which every such
// caller already had to handle.
func (e *Endpoint) acquireDevice() (*device.Device, func(), error) {
	e.stateAccess.Lock()
	if e.closing {
		e.stateAccess.Unlock()
		return nil, nil, os.ErrClosed
	}
	wgDevice := e.device.Load()
	if wgDevice == nil {
		e.stateAccess.Unlock()
		return nil, nil, nil
	}
	e.activeUses++
	e.stateAccess.Unlock()
	return wgDevice, e.releaseUse, nil
}

// resumeForCaller wakes a suspended endpoint only for a caller that is allowed to.
//
// # Why a background probe may not wake it
//
// A suspended endpoint has been released deliberately - nothing references it, or the device is
// paused - so its device is down. A periodic health check that woke it would spin up a tunnel
// engine for a measurement, which is the opposite of what the idle policy is for, and it would also
// mean the device never stays idle. The probe therefore fails, with a sentinel the health layer
// recognises, and the endpoint's existing health evidence is left alone: "not measured" is not
// "unhealthy".
//
// Real device traffic never reaches here. A flow the device asked for is handed to the endpoint's
// own tun path, which is where demand wakes it.
func (e *Endpoint) resumeForCaller(ctx context.Context) error {
	e.stateAccess.Lock()
	closing := e.closing
	needsResume := e.suspended.Load() || e.resumeErr != nil
	e.stateAccess.Unlock()
	if closing {
		return os.ErrClosed
	}
	if !needsResume {
		return nil
	}
	if adapter.IsBackgroundProbe(ctx) {
		return adapter.ErrResourceSuspended
	}
	return e.resume()
}

func (e *Endpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if !destination.Addr.IsValid() {
		return nil, E.Cause(os.ErrInvalid, "invalid non-IP destination")
	}
	if err := e.resumeForCaller(ctx); err != nil {
		return nil, err
	}
	release, err := e.beginUse(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	conn, listenErr := e.tunDevice.ListenPacket(ctx, destination)
	if listenErr != nil {
		return nil, listenErr
	}
	return e.trackUDPAssociationPacket(conn), nil
}

// SetIdle applies the idle policy. true is the suspend path: the Device goes down and, for the
// eligible shape, the heavy chain is released entirely. false only clears the suspension (and brings
// a still-published device up); a released chain is rebuilt on the next real demand, which is what
// makes the release useful instead of a costly stop/start on every pause boundary.
func (e *Endpoint) SetIdle(idle bool) {
	if idle {
		e.suspend()
	} else {
		e.resume()
	}
}

// suspend is the idle policy's reclamation point for the heavy chain.
//
// The pre-existing behaviour (Device.Down, keeping the Device and its 8.4 MB TUN-reader batch
// resident) is preserved whenever the release would not be safe:
//   - the shape is not eligible (listen port / keepalive / system / passive or domain peer);
//   - a flow-creation call is in flight (activeUses > 0);
//   - a return path is attached, so inbound packets would need the Device that is being closed;
//   - a Close already won.
//
// The safety decision is taken BEFORE the device is taken down. Down() and the release used to run
// in the other order, so a UDP association that appeared after a sweep had observed "idle" was taken
// down by the Down() and then reported as a REFUSED release - the worst of both: the device was
// disturbed and nothing was reclaimed. The check, the Down() and the release now happen under one
// stateAccess critical section, and the budget-driven caller (EvictHeavyChain) does not touch the
// device at all when the release would not be safe.
func (e *Endpoint) suspend() {
	e.lockBuildGateForLifecycle()
	defer e.buildAccess.Unlock()
	e.stateAccess.Lock()
	// An explicit idle declaration supersedes a pending failed resume: suspended itself records
	// that the next resume must bring the device up, while clearing the error keeps network and
	// device wakes from bringing a deliberately idle endpoint up. A later SetIdle(false) or demand
	// still calls Up() because suspended is set.
	e.resumeErr = nil
	if e.suspended.Load() {
		e.stateAccess.Unlock()
		return
	}
	e.suspended.Store(true)
	wgDevice := e.device.Load()
	if wgDevice == nil {
		e.stateAccess.Unlock()
		return
	}
	if e.releaseSafeLocked() {
		wgDevice = e.releaseChainLocked()
		e.stateAccess.Unlock()
		// Close outside stateAccess: it waits for the device's own goroutines, and a pause callback
		// that wants the lock must not be blocked behind that wait.
		wgDevice.Close()
		e.logHeavyChainReleased()
		return
	}
	// The idle policy still declares this endpoint idle: a shape that cannot be released, or one
	// that has a live use, keeps its Device but is taken down exactly as before.
	wgDevice.Down()
	e.stateAccess.Unlock()
}

// releaseSafeLocked reports whether the heavy chain may be released at this instant. Caller holds
// stateAccess (and the build lock).
//
// It is the single definition of "safe": suspend and EvictHeavyChain would otherwise each carry a
// copy of the predicate, and a second copy is how the observation and the execution drifted apart in
// the first place.
func (e *Endpoint) releaseSafeLocked() bool {
	return e.lazyEligible && !e.closing && e.activeUses == 0 && e.returnPath.Load() == nil &&
		e.udpAssociations.Load() == 0
}

// releaseChainLocked performs a release that releaseSafeLocked has authorized: it takes the device
// down (so its UDP bind is closed synchronously, exactly as before), detaches it from the stack and
// records the deferred state. It returns the detached device, which the caller closes OUTSIDE the
// lock. Caller holds stateAccess (and the build lock).
func (e *Endpoint) releaseChainLocked() *device.Device {
	wgDevice := e.device.Load()
	if wgDevice == nil {
		return nil
	}
	wgDevice.Down()
	wgDevice = e.detachLocked()
	e.deferred = true
	return wgDevice
}

func (e *Endpoint) logHeavyChainReleased() {
	e.options.Logger.Debug("wireguard[", e.options.Tag, "] suspended: released the wireguard-go device (the stack and its flows are kept)")
}

func (e *Endpoint) resume() error {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	if e.closing {
		return os.ErrClosed
	}
	if !e.suspended.Load() && e.resumeErr == nil {
		return nil
	}
	wgDevice := e.device.Load()
	if wgDevice == nil {
		// A released chain: rebuilt on demand, not here. Waking it eagerly would spend the Device's
		// 8.4 MB for a network event that may carry no traffic. The demand that DOES justify the
		// rebuild is a packet from a flow that stayed in the stack; see rebuildOnTrafficDemand.
		e.suspended.Store(false)
		e.resumeErr = nil
		return nil
	}
	if e.networkPaused {
		// The device cannot be up while the network is paused; the network wake event retries Up
		// and clears the remembered error. Keep the existing behaviour of clearing suspended here.
		e.suspended.Store(false)
		return nil
	}
	return e.resumeUpLocked(wgDevice)
}

// upLocked performs the device's Up transition and remembers its outcome. Caller holds stateAccess.
func (e *Endpoint) upLocked(wgDevice *device.Device) error {
	var err error
	if e.upHook != nil {
		err = e.upHook(wgDevice)
	} else {
		err = wgDevice.Up()
	}
	e.resumeErr = err
	return err
}

// resumeUpLocked retries a pending resume and only clears the old suspended state on success: a
// failed attempt must not discard the state that says the device is down.
func (e *Endpoint) resumeUpLocked(wgDevice *device.Device) error {
	err := e.upLocked(wgDevice)
	if err == nil {
		e.suspended.Store(false)
	}
	return err
}

// rebuildOnTrafficDemand restores a released heavy chain because a flow that survived the release
// produced traffic again.
//
// # Why this is not beginUse
//
// beginUse answers a NEW flow, so it increments activeUses and refuses a background probe. This path
// answers a flow that already exists: there is no new dial to account for and no probe context to
// consult - a background probe cannot reach it, because a probe opens its own flow and goes through
// beginUse. What it shares with beginUse is the protocol: buildAccess for the whole rebuild (so a
// concurrent suspend cannot release a chain that is being rebuilt), stateAccess only for the checks
// and the publish, and the same closing re-check before anything is published.
//
// # What it deliberately does not do
//
// It does not run while the endpoint is still suspended. A packet can only appear here after the
// caller resumed the endpoint (that is what cleared the suspension), and rebuilding during a real
// suspend - a paused network, an app that keeps retransmitting - would spend the Device on traffic
// that cannot leave the machine anyway. It also does not hold the packet that triggered it: the
// packet is dropped by the caller and the flow's retransmission is the one that arrives.
func (e *Endpoint) rebuildOnTrafficDemand() {
	stopCtx := e.buildStopCtx
	if stopCtx == nil {
		stopCtx = context.Background()
	}
	if err := e.buildAccess.LockContext(stopCtx); err != nil {
		return
	}
	defer e.buildAccess.Unlock()
	wait := e.beginBuildAdmissionWait()
	defer e.endBuildAdmissionWait(wait)

	e.stateAccess.Lock()
	if e.closing || e.device.Load() != nil || !e.deferred || e.suspended.Load() {
		e.stateAccess.Unlock()
		return
	}
	hook := e.buildDeviceHook
	e.stateAccess.Unlock()

	admissionRelease, admissionErr := e.acquireBuildAdmission(context.Background(), wait)
	if admissionErr != nil {
		e.options.Logger.Debug("wireguard[", e.options.Tag, "] rebuild on traffic admission failed: ", admissionErr)
		return
	}
	admissionHeld := true
	releaseAdmission := func() {
		if admissionHeld {
			admissionHeld = false
			admissionRelease()
		}
	}
	defer releaseAdmission()

	if hook != nil {
		if hookErr := hook(); hookErr != nil {
			e.options.Logger.Debug("wireguard[", e.options.Tag, "] rebuild on traffic failed: ", hookErr)
			return
		}
	}
	bind, egressPool, err := e.newBind()
	if err != nil {
		e.options.Logger.Debug("wireguard[", e.options.Tag, "] rebuild on traffic failed: ", err)
		return
	}
	published := false
	defer func() { e.cleanupBuildEgressPool(egressPool, published) }()
	if e.buildStageHook != nil {
		e.buildStageHook(buildStageAfterBind)
	}
	wgDevice, wgPeers, err := e.buildDevice(bind)
	if err != nil {
		e.options.Logger.Debug("wireguard[", e.options.Tag, "] rebuild on traffic failed: ", err)
		return
	}
	if e.buildStageHook != nil {
		e.buildStageHook(buildStageAfterDevice)
	}
	e.stateAccess.Lock()
	if e.closing {
		e.stateAccess.Unlock()
		wgDevice.Close()
		return
	}
	e.publishLocked(wgDevice, wgPeers)
	if e.networkPaused {
		wgDevice.Down()
	}
	published = true
	e.stateAccess.Unlock()
	releaseAdmission()
	e.options.Logger.Debug("wireguard[", e.options.Tag, "] rebuilt the release wireguard-go device for a retained flow")
}

func (e *Endpoint) Close() error {
	// The closing flag is set under the lock every publisher takes. A build that is still running
	// when Close lands is NOT waited for here - the Start path is deliberately not blocked behind the
	// expensive build - it re-checks `closing` under stateAccess at publish time and closes what it
	// built instead of publishing. That check is the whole "no late publish" guarantee; a build takes
	// nothing from the stack except its own attachment, so it cannot resurrect a closed endpoint.
	if e.buildStopCancel != nil {
		// Release a build queued in admission right now. Builds ALREADY admitted keep running and
		// still re-check closing at publish, exactly as before; this cancel only shortens the wait.
		e.buildStopCancel()
	}
	e.closeRecovery()
	if e.removeRegistration != nil {
		e.removeRegistration()
		e.removeRegistration = nil
	}
	// The handles are taken OUT of the endpoint under the lock, and released to the manager only
	// after it is dropped. Unregistering inside the critical section is the other half of the ABBA
	// cycle described at the registration site: `UnregisterCallback` needs `pause.access`, which a
	// concurrent `emit` holds while it waits for `stateAccess`. Clearing the fields under the lock
	// still guarantees exactly-one unregister, including for a repeated Close.
	e.stateAccess.Lock()
	e.closing = true
	e.resumeErr = nil
	pauseCallback := e.pauseCallback
	deviceWakeCallback := e.deviceWakeCallback
	e.pauseCallback = nil
	e.deviceWakeCallback = nil
	wgDevice := e.device.Swap(nil)
	if wgDevice != nil {
		wgDevice.Down()
	}
	// Take the pool out of the endpoint in the same critical section that sets closing: a build
	// that already obtained this pool keeps its local reference and its exit cleanup will close it
	// again after its Device is closed (see cleanupBuildEgressPool); a build that has not created
	// one yet is refused by egressPoolForBind. A concurrent second Close sees nil and does nothing.
	egressPool := e.egressPool
	e.egressPool = nil
	e.stateAccess.Unlock()
	if wgDevice != nil {
		// Outside the lock: Device.Close waits for every goroutine it owns.
		wgDevice.Close()
	}
	if egressPool != nil {
		// Close after the Device: its bind.Close resets the egress port; this also unregisters the
		// interface callback that the port-open registered.
		egressPool.Close()
	}

	// Released to the manager only now that `stateAccess` is dropped. See the registration site:
	// `UnregisterCallback` needs `pause.access`, which a concurrent `emit` holds while it waits for
	// `stateAccess`, so unregistering inside the critical section would close the same cycle from
	// the other side.
	pauseManager := e.pause
	if pauseManager != nil {
		if pauseCallback != nil {
			pauseManager.UnregisterCallback(pauseCallback)
		}
		if deviceWakeCallback != nil {
			pauseManager.UnregisterCallback(deviceWakeCallback)
		}
	}

	// The stack/tun is closed exactly once, whether or not a Device was ever published. For the
	// lazy shape the Device's Close only detached its attachment, so this is what releases the
	// stack; for the other Device kinds their own Close already ran and their close is idempotent.
	return common.Close(e.tunDevice)
}

// HeavyChainState is what an owning adapter needs to report this device to a residency budget.
//
// # Why the adapter cannot derive it
//
// Published, Released, Eligible and the two use counters all live behind stateAccess here, and the
// adapter must not guess any of them: "published but ineligible" (a system/keepalive shape that can
// only be brought Down) and "released by idle" (rebuilt on demand) look identical from outside, and
// reporting either as the other is what makes a budget evict a device it cannot restore or count a
// device it has already released.
type HeavyChainState struct {
	// Eligible reports whether this shape may release the device at all. A shape that cannot must
	// not be presented as a residency candidate.
	Eligible bool
	// Published reports a wireguard-go device is resident right now.
	Published bool
	// Released reports the heavy chain is in the deferred state, absent and rebuilt on demand:
	// released by a suspend, or never built after a cold-lazy first Start.
	Released bool
	// ActiveUses is how many flow-creation calls are inside the stack; a release is refused while
	// it is non-zero.
	ActiveUses int
	// UDPAssociations is how many UDP associations are still open; they need the device and pin it.
	UDPAssociations int
	// ReturnPathAttached reports that inbound packets would need the device that a release closes.
	ReturnPathAttached bool
}

// HeavyChainState reports the heavy-chain residency described above. It takes the same lock the
// publish/release paths take and performs no I/O, so a sweep can call it for every endpoint.
func (e *Endpoint) HeavyChainState() HeavyChainState {
	if e == nil {
		return HeavyChainState{}
	}
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	return HeavyChainState{
		Eligible:           e.lazyEligible,
		Published:          e.device.Load() != nil,
		Released:           e.deferred,
		ActiveUses:         e.activeUses,
		UDPAssociations:    int(e.udpAssociations.Load()),
		ReturnPathAttached: e.returnPath.Load() != nil,
	}
}

// EvictHeavyChain releases the device through the SAME suspend path the idle policy uses, and
// reports whether the device is now released.
//
// # Why this is the honest release verb
//
// The device is the heavy object, and the documented way to release it is suspend: it refuses while
// a release would be unsafe (an in-flight flow creation, a live return path, a UDP association) and
// otherwise closes the wireguard-go device while keeping the stack and its TCP flows. A later packet
// rebuilds it (rebuildOnTrafficDemand). The return value therefore reports the state AFTER the call
// rather than "an action was attempted": a refused release is a false, which a budget counts as
// in-use, not as an eviction.
//
// # Why it does not reuse suspend()
//
// A sweep observes the chain and then acts, and traffic can move in between. suspend() is the IDLE
// policy: it takes the device down even when it cannot release it, because "this endpoint is idle" is
// the caller's declaration. For a budget-driven reclaim that behaviour is wrong twice over - the
// sweep declared nothing about the endpoint, and taking down a device that an association or a
// flow-creation call needs, only to report "refused", is exactly the transient outage the reclaim
// path must not create. This method therefore performs the observation, the safety decision and the
// release under ONE stateAccess critical section, and a refused release leaves every field -
// including the suspended flag - untouched.
func (e *Endpoint) EvictHeavyChain() bool {
	if e == nil {
		return false
	}
	// A sweep can observe an idle device and then race a demand that released and began rebuilding
	// it. Waiting for that unrelated build would make admission-driven eviction non-cancellable
	// and could deadlock progress behind another waiter. Refuse this candidate instead: nothing
	// is touched and the caller treats false as in-use/not-evicted this pass.
	if !e.buildAccess.TryLock() {
		return false
	}
	defer e.buildAccess.Unlock()
	e.stateAccess.Lock()
	if e.device.Load() == nil {
		// Already released (or never published): releasing again is a no-op whose honest answer is
		// whether a released chain exists.
		released := e.deferred
		e.stateAccess.Unlock()
		return released
	}
	if !e.releaseSafeLocked() {
		e.stateAccess.Unlock()
		return false
	}
	e.suspended.Store(true)
	wgDevice := e.releaseChainLocked()
	e.stateAccess.Unlock()
	wgDevice.Close()
	e.logHeavyChainReleased()
	return true
}

// lazyState reports whether a heavy chain is published and whether it was released by suspend. It
// exists for the lifecycle tests and diagnostics, which must distinguish "never built" from
// "released" without racing the publish.
func (e *Endpoint) lazyState() (published bool, released bool) {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	return e.device.Load() != nil, e.deferred
}

// Lookup answers from configuration, not from the live Device, so the answer is identical before
// Start, while published, while suspended, and after a rebuild.
//
// Exact previous semantics: nil before the first publish and after Close (there was no address
// table then, and the Device's trie is emptied by its Close); the owning peer for a covered address
// in between. The returned *device.Peer is a stable per-config key - the product only compares it
// with nil (protocol/wireguard PreferredAddress), and its identity was never part of the answer.
func (e *Endpoint) Lookup(address netip.Addr) *device.Peer {
	e.stateAccess.Lock()
	ready := e.addressingReady && !e.closing
	e.stateAccess.Unlock()
	if !ready || e.staticAllowedIPs == nil {
		return nil
	}
	return e.staticAllowedIPs.LookupFromPacket(netip.Addr{}, address, nil)
}

func (e *Endpoint) BindUpdate() error {
	wgDevice, release, err := e.acquireDevice()
	if err != nil {
		return err
	}
	if wgDevice == nil {
		return nil
	}
	defer release()

	e.stateAccess.Lock()
	if e.closing || e.suspended.Load() || e.networkPaused {
		e.stateAccess.Unlock()
		return nil
	}
	if e.resumeErr != nil {
		// The device is down (or has a closed bind from a previous failure): a direct BindUpdate
		// would be a no-op on a down device, so retry the up transition through the same seam.
		err = e.resumeUpLocked(wgDevice)
		e.stateAccess.Unlock()
		return err
	}
	hook := e.bindUpdateHook
	e.stateAccess.Unlock()

	// The device call stays outside stateAccess: BindUpdate reaches the dialer's socket control
	// and the device's own callbacks, which must not be able to deadlock against this endpoint's
	// state lock (the same rule RebindStale follows).
	if hook != nil {
		err = hook(wgDevice)
	} else {
		err = wgDevice.BindUpdate()
	}
	if err == nil {
		return nil
	}
	e.stateAccess.Lock()
	// Apply the failure only to the device and lifecycle it belongs to. A device replaced by a
	// rebuild, an explicit idle, or a Close that won the race must not be resurrected by a late
	// result from the old operation.
	e.recordBindFailureLocked(wgDevice, err)
	e.stateAccess.Unlock()
	return err
}

// recordBindFailureLocked remembers a failed bind reopen for the device that owns it. wireguard-go
// leaves the device up when reopening its bind fails, so it is taken down as well: the next Up()
// then actually reopens the bind instead of being a no-op changeState(up). A device replaced by a
// rebuild, an explicit idle, or a Close that won the race is left to the new lifecycle. Caller
// holds stateAccess.
func (e *Endpoint) recordBindFailureLocked(wgDevice *device.Device, err error) {
	if e.closing || e.suspended.Load() || e.device.Load() != wgDevice {
		return
	}
	wgDevice.Down()
	e.resumeErr = err
}

// recordBindFailure is recordBindFailureLocked for callers that do not hold stateAccess.
func (e *Endpoint) recordBindFailure(wgDevice *device.Device, err error) {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	e.recordBindFailureLocked(wgDevice, err)
}

// onPauseUpdated applies a network pause or wake to the live device.
//
// # Why this is synchronous, and why that is the constraint the fix had to respect
//
// A pause is a resource contract, not a notification: `EventNetworkPause` must have RELEASED the
// device's UDP socket by the time the manager's `DevicePause()` returns, because the platform
// suspend path relies on it and `TestPauseWakeCyclesInterleavedWithRebindsKeepOneSocket` asserts
// the release at the boundary with no grace period. Deferring this to a queue would turn that
// contract into a race.
//
// So the deadlock this callback used to take part in is NOT broken here: it is broken at the
// registration sites, by keeping `stateAccess` out of the calls into the pause manager. See the
// comment at `RegisterCallback` in startDevice.
func (e *Endpoint) onPauseUpdated(event int) {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	wgDevice := e.device.Load()
	// The network-paused flag is endpoint state even while no Device exists: a cold-lazy endpoint
	// (or a released one) may be paused before its first build and woken again before its first
	// dial. Recording both events here keeps the first build from inheriting a stale paused value;
	// only an existing Device can be taken Down / brought Up.
	switch event {
	case pause.EventNetworkPause:
		e.networkPaused = true
		if wgDevice != nil {
			wgDevice.Down()
		}
	case pause.EventNetworkWake:
		e.networkPaused = false
		if wgDevice == nil {
			return
		}
		// A failed resume keeps the old suspended state (failure does not clear state); it is a
		// retry target, not a deliberate idle. An explicit SetIdle(true) already cleared resumeErr.
		if !e.suspended.Load() || e.resumeErr != nil {
			_ = e.resumeUpLocked(wgDevice)
		}
	}
}

// onDeviceWake is the consumer's nudge (trigger 3 of the recovery contract).
//
// # Why this is a separate callback from onPauseUpdated
//
// They are different events with different meanings. EventNetworkWake says the routing environment
// came back; EventDeviceWake says the DEVICE woke - the foreground/background transition the Apple
// and Android clients drive through PauseManager.DeviceWake. A tunnel that slept through a device
// wake is precisely the field case LX 041 was written for: the handshake is still retrying into a
// flow the sleep destroyed, and the user is looking at the screen.
//
// The nudge applies the same stale predicate as the other triggers, so a healthy session costs
// nothing, and it skips a suspended endpoint, so it cannot spin up a tunnel the idle policy
// released.
func (e *Endpoint) onDeviceWake(event int) {
	switch event {
	case pause.EventDeviceWake:
		go e.rebindOnWake()
	}
}

type peerConfig struct {
	destination     M.Socksaddr
	endpoint        netip.AddrPort
	publicKey       device.NoisePublicKey
	preSharedKeyHex string
	allowedIPs      []netip.Prefix
	keepaliveSpec   string
	reserved        [3]uint8
}

func (c peerConfig) GenerateIpcLines() string {
	var ipcLines strings.Builder
	ipcLines.WriteString("\npublic_key=" + hex.EncodeToString(c.publicKey[:]))
	if c.endpoint.IsValid() {
		ipcLines.WriteString("\nendpoint=" + c.endpoint.String())
	}
	if c.preSharedKeyHex != "" {
		ipcLines.WriteString("\npreshared_key=" + c.preSharedKeyHex)
	}
	for _, allowedIP := range c.allowedIPs {
		ipcLines.WriteString("\nallowed_ip=" + allowedIP.String())
	}
	if c.keepaliveSpec != "" {
		ipcLines.WriteString("\npersistent_keepalive_interval=" + c.keepaliveSpec)
	}
	return ipcLines.String()
}

// trackUDPAssociation counts the association BEFORE returning it, so a suspend racing the caller
// cannot observe "no association" and release the Device under it. The wrapper itself is chosen by
// the object's real capabilities in endpoint_association.go - embedding only net.Conn/net.PacketConn
// would hide the packet/waiter fast paths the product selects by type assertion.
func (e *Endpoint) trackUDPAssociation(conn net.Conn) net.Conn {
	return wrapUDPAssociationConn(conn, e)
}

func (e *Endpoint) trackUDPAssociationPacket(conn net.PacketConn) net.PacketConn {
	return wrapUDPAssociationPacket(conn, e)
}
