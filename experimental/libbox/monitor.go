package libbox

import (
	"sync/atomic"

	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/x/list"
)

var (
	_ tun.DefaultInterfaceMonitor = (*platformDefaultInterfaceMonitor)(nil)
	_ InterfaceUpdateListener     = (*interfaceUpdateListenerRegistration)(nil)
)

// interfaceUpdateListenerIdentity numbers every effective registration. A process can host more
// than one Box at once, so the number must be unique across monitors, not only within one monitor.
var interfaceUpdateListenerIdentity atomic.Int64

// interfaceUpdateListenerRegistration is the object handed to the host for one Start and its
// matching Close. The host creates a new object wrapper for each FFI crossing, so the registration
// itself carries the value both wrappers can return. Embedding the monitor keeps callback dispatch
// on the monitor's existing closed fences, while the explicit identity stays frozen even if the
// same monitor is later started again.
type interfaceUpdateListenerRegistration struct {
	*platformDefaultInterfaceMonitor
	identity int64
}

func (r *interfaceUpdateListenerRegistration) Identity() int64 {
	return r.identity
}

// interfaceRefresher is the list-only half of NetworkManager.UpdateInterfaces.
//
// It is a capability rather than a method on adapter.NetworkManager because widening that interface
// would force every implementation and every test double to grow a method it has no opinion about,
// and the monitor's ordering is the only consumer. A manager that does not implement it keeps the
// old combined call.
type interfaceRefresher interface {
	RefreshInterfaces() error
}

// networkEnvironmentUpdater publishes a boundary for an event that did not change the default
// interface, which produces no callback and therefore no other trigger.
type networkEnvironmentUpdater interface {
	UpdateNetworkEnvironment()
}

type platformDefaultInterfaceMonitor struct {
	*platformInterfaceWrapper
	logger                      logger.Logger
	callbacks                   list.List[tun.DefaultInterfaceUpdateCallback]
	myInterfaces                []string
	defaultInterfaceInitialized bool
	lastNetworkPath             string

	// closed fences a delivery that arrives after this monitor's owner is gone.
	//
	// `defaultInterface` lives on the EMBEDDED `platformInterfaceWrapper`, which is created once per
	// `CommandServer` and shared by every per-Box monitor, so it is process-global state with more
	// than one possible writer across a reload. Nothing in this file said which monitor a delivery
	// belonged to: `updateDefaultInterface` wrote that field before its own dedup, the `-1` branch
	// wrote it with no dedup at all, and there was no closed flag, no generation, and no "am I the
	// installed monitor" test.
	//
	// The measured consequence is a closed monitor's late callback overwriting the live monitor's
	// state, so the shared field names the interface the device has LEFT while the monitor that is
	// actually installed still names the right one - and the live monitor's dedup then suppresses the
	// honest repeat that would have repaired it, so the contradiction persists rather than
	// self-correcting. What that costs: the wrong interface and the wrong expensive/constrained flags
	// for Apple's `NetworkInterfaces()`, and the wrong interface for every dial on the non-platform
	// path.
	//
	// Guarded by `defaultInterfaceAccess`, which already guards the field this protects.
	closed bool

	// registration is the listener object handed to the host by the latest Start. Close passes the
	// object back so the host can release exactly the wrapper it registered. Guarded by
	// defaultInterfaceAccess.
	registration *interfaceUpdateListenerRegistration
}

func (m *platformDefaultInterfaceMonitor) Start() error {
	m.defaultInterfaceAccess.Lock()
	if m.closed {
		m.defaultInterfaceAccess.Unlock()
		return E.New("default interface monitor is closed; this monitor instance is one-shot")
	}
	if m.registration != nil {
		m.defaultInterfaceAccess.Unlock()
		return E.New("default interface monitor is already started")
	}
	registration := &interfaceUpdateListenerRegistration{
		platformDefaultInterfaceMonitor: m,
		identity:                        interfaceUpdateListenerIdentity.Add(1),
	}
	m.registration = registration
	m.defaultInterfaceAccess.Unlock()
	return m.iif.StartDefaultInterfaceMonitor(registration)
}

func (m *platformDefaultInterfaceMonitor) Close() error {
	// Fence FIRST, and under the same lock the delivery path takes, so a callback already in flight
	// either lands before this and is then reported by the live monitor, or is refused by it. See the
	// `closed` field for what the missing fence cost.
	m.defaultInterfaceAccess.Lock()
	m.closed = true
	registration := m.registration
	m.defaultInterfaceAccess.Unlock()
	if registration == nil {
		// A monitor that was closed without Start still preserves the old non-nil listener shape.
		registration = &interfaceUpdateListenerRegistration{
			platformDefaultInterfaceMonitor: m,
			identity:                        interfaceUpdateListenerIdentity.Add(1),
		}
		m.defaultInterfaceAccess.Lock()
		m.registration = registration
		m.defaultInterfaceAccess.Unlock()
	}
	return m.iif.CloseDefaultInterfaceMonitor(registration)
}

func (m *platformDefaultInterfaceMonitor) DefaultInterface() *control.Interface {
	m.defaultInterfaceAccess.Lock()
	defer m.defaultInterfaceAccess.Unlock()
	return m.defaultInterface
}

func (m *platformDefaultInterfaceMonitor) OverrideAndroidVPN() bool {
	return false
}

func (m *platformDefaultInterfaceMonitor) AndroidVPNEnabled() bool {
	return false
}

func (m *platformDefaultInterfaceMonitor) RegisterCallback(callback tun.DefaultInterfaceUpdateCallback) *list.Element[tun.DefaultInterfaceUpdateCallback] {
	m.defaultInterfaceAccess.Lock()
	defer m.defaultInterfaceAccess.Unlock()
	return m.callbacks.PushBack(callback)
}

func (m *platformDefaultInterfaceMonitor) UnregisterCallback(element *list.Element[tun.DefaultInterfaceUpdateCallback]) {
	m.defaultInterfaceAccess.Lock()
	defer m.defaultInterfaceAccess.Unlock()
	m.callbacks.Remove(element)
}

func (m *platformDefaultInterfaceMonitor) UpdateNetworkPath(networkPath string) {
	// This delivery can arrive from a platform callback that was already in flight when Close ran.
	// The recorder is shared with the monitor that replaced this one (it belongs to the
	// CommandServer, not to a Box), so a closed monitor must not write its stale path into it.
	// Check and publish under the same lock Close uses for its fence.
	m.defaultInterfaceAccess.Lock()
	if m.closed {
		m.defaultInterfaceAccess.Unlock()
		return
	}
	changed := networkPath != m.lastNetworkPath
	if changed {
		m.lastNetworkPath = networkPath
	}
	if m.powerManager != nil {
		if recorder := m.powerManager.Recorder(); recorder != nil {
			recorder.UpdateNetworkPath(networkPath)
		}
	}
	m.defaultInterfaceAccess.Unlock()
	if changed {
		m.logger.Debug("updated network path: ", networkPath)
	}
}

func (m *platformDefaultInterfaceMonitor) UpdateDefaultInterface(interfaceName string, interfaceIndex32 int32, isExpensive bool, isConstrained bool) {
	if sFixAndroidStack {
		done := make(chan struct{})
		go func() {
			m.updateDefaultInterface(interfaceName, interfaceIndex32, isExpensive, isConstrained)
			close(done)
		}()
		<-done
	} else {
		m.updateDefaultInterface(interfaceName, interfaceIndex32, isExpensive, isConstrained)
	}
}

func (m *platformDefaultInterfaceMonitor) updateDefaultInterface(interfaceName string, interfaceIndex32 int32, isExpensive bool, isConstrained bool) {
	// The fence, before anything observable happens. This monitor's owner is gone, so `defaultInterface`
	// - which belongs to the wrapper shared by every Box - now belongs to whoever replaced it, and a
	// delivery from here would overwrite that monitor's state with an interface the device has left.
	// The shared recorder and the wrapper's expensive/constrained flags are published under the same
	// lock, so a Close cannot land between the check and those writes either.
	m.defaultInterfaceAccess.Lock()
	if m.closed {
		m.defaultInterfaceAccess.Unlock()
		return
	}
	if m.powerManager != nil {
		if recorder := m.powerManager.Recorder(); recorder != nil {
			networkType := interfaceName
			if interfaceIndex32 == -1 {
				networkType = "none"
			} else {
				if isExpensive {
					networkType += ",expensive"
				}
				if isConstrained {
					networkType += ",constrained"
				}
			}
			recorder.UpdateNetworkType(networkType)
		}
	}
	m.isExpensive = isExpensive
	m.isConstrained = isConstrained
	m.defaultInterfaceAccess.Unlock()
	// The refresh and the environment boundary are deliberately two steps here.
	//
	// UpdateInterfaces does the boundary as part of the refresh, and the boundary reads the default
	// interface. At this point the monitor has not published the new one yet, so that recompute sees
	// the interface the device has just LEFT - or, once the platform has already dropped it from the
	// list, no gateway at all. It then claims a transition and runs a reset while the pause state for
	// the loss edge has not been published, which tears transports down in the one window the pause
	// exists to defer. Refreshing the LIST first, then publishing the default and the pause, lets the
	// default-interface callback own the single recompute with the state it is about to become.
	canRefresh := false
	if refresher, isRefresher := m.networkManager.(interfaceRefresher); isRefresher {
		canRefresh = true
		if err := refresher.RefreshInterfaces(); err != nil {
			m.logger.Error(E.Cause(err, "refresh interfaces"))
		}
	} else if err := m.networkManager.UpdateInterfaces(); err != nil {
		// A NetworkManager that cannot split the two keeps the previous behaviour. The production
		// manager implements RefreshInterfaces; this arm exists for implementations and doubles that
		// predate it.
		m.logger.Error(E.Cause(err, "update interfaces"))
	}
	m.defaultInterfaceAccess.Lock()
	// Re-check the fence under the lock the write happens under. The check at the top of this
	// function only refuses a delivery that began after Close; the refresh above can take real time
	// (a platform interface enumeration), and a Close that lands inside it would otherwise let this
	// delivery write the interface the device has left into the wrapper shared with the monitor that
	// replaced this one. That is the exact contradiction the `closed` field exists to prevent.
	if m.closed {
		m.defaultInterfaceAccess.Unlock()
		return
	}
	if interfaceIndex32 == -1 {
		m.defaultInterface = nil
		m.defaultInterfaceInitialized = true
		callbacks := m.callbacks.Array()
		m.defaultInterfaceAccess.Unlock()
		for _, callback := range callbacks {
			callback(nil, 0)
		}
		return
	}
	oldInterface := m.defaultInterface
	newInterface, err := m.networkManager.InterfaceFinder().ByIndex(int(interfaceIndex32))
	if err != nil {
		m.defaultInterfaceAccess.Unlock()
		m.logger.Error(E.Cause(err, "find updated interface: ", interfaceName))
		return
	}
	m.defaultInterface = newInterface
	if m.defaultInterfaceInitialized && oldInterface != nil && oldInterface.Name == m.defaultInterface.Name && oldInterface.Index == m.defaultInterface.Index {
		m.defaultInterfaceAccess.Unlock()
		// The default interface did not move, so no callback will fire - but the environment can
		// still have moved under it (a new gateway, a new SSID, a renumbered prefix). Nothing else
		// publishes that boundary on this path, so it is taken here, after the list is current and
		// with the default interface already naming where the device is.
		if canRefresh {
			if updater, isUpdater := m.networkManager.(networkEnvironmentUpdater); isUpdater {
				updater.UpdateNetworkEnvironment()
			}
		}
		return
	}
	m.defaultInterfaceInitialized = true
	callbacks := m.callbacks.Array()
	m.defaultInterfaceAccess.Unlock()
	for _, callback := range callbacks {
		callback(newInterface, 0)
	}
}

func (m *platformDefaultInterfaceMonitor) RegisterMyInterface(interfaceName string) {
	m.defaultInterfaceAccess.Lock()
	defer m.defaultInterfaceAccess.Unlock()
	m.myInterfaces = append(m.myInterfaces, interfaceName)
}

func (m *platformDefaultInterfaceMonitor) MyInterfaces() []string {
	m.defaultInterfaceAccess.Lock()
	defer m.defaultInterfaceAccess.Unlock()
	return m.myInterfaces
}
