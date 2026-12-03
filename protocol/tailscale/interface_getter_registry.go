//go:build with_tailscale

package tailscale

import (
	"net"
	"sync"

	"github.com/sagernet/tailscale/net/netmon"
)

// The interface getter tailscale's netmon reads is a process-global UNSYNCHRONIZED
// variable in the pinned dependency (net/netmon/state.go: altNetInterfaces, written
// by RegisterInterfaceGetter and read by netInterfaces with no lock). The pin
// cannot move here, so the race is removed without touching the dependency:
//
//   - Exactly ONE getter is ever installed in netmon, the first time this package
//     registers a binding. Every later registration only updates this package's own
//     synchronized registry, so netmon's global is never written from a goroutine
//     that can race a reader.
//   - The installed getter reads the MOST RECENTLY registered live binding. That is
//     the process-sharing behaviour the earlier cross-Box leak fix deliberately
//     kept: overlapping Boxes share netmon, and the newest live binding wins.
//   - Unregistering removes exactly the calling binding by identity. A stale Box can
//     no longer clear a newer Box's getter, which the previous
//     RegisterInterfaceGetter(nil) cleanup did.
//   - When the last binding unregisters, the installed getter falls back to the
//     system interface list - the same answer netmon's own nil-getter path gives -
//     so the permanent registration never exposes a dead manager.
//   - In-flight reads are covered by holding the registry's read lock across the
//     binding's getter call: unregister takes the write lock, so it cannot return
//     while a reader is still inside a binding whose manager is being torn down.
var processInterfaceBindings struct {
	mutex     sync.RWMutex
	installed bool
	bindings  []*interfaceBinding
}

// interfaceBinding is one registration. released is guarded by the registry mutex.
type interfaceBinding struct {
	getter   func() ([]netmon.Interface, error)
	released bool
}

// registerPlatformInterfaceGetter installs this binding and, on the first call,
// the single process-wide netmon getter.
func registerPlatformInterfaceGetter(getter func() ([]netmon.Interface, error)) *interfaceBinding {
	binding := &interfaceBinding{getter: getter}
	processInterfaceBindings.mutex.Lock()
	processInterfaceBindings.bindings = append(processInterfaceBindings.bindings, binding)
	if !processInterfaceBindings.installed {
		processInterfaceBindings.installed = true
		// The ONLY write to netmon's global. It happens before any endpoint in this
		// process can own a monitor, so no netmon read can be concurrent with it.
		netmon.RegisterInterfaceGetter(processInterfaceGetter)
	}
	processInterfaceBindings.mutex.Unlock()
	return binding
}

// unregister removes exactly this binding. It is idempotent: a cleanup can run on
// every teardown path.
func (b *interfaceBinding) unregister() error {
	processInterfaceBindings.mutex.Lock()
	defer processInterfaceBindings.mutex.Unlock()
	if b.released {
		return nil
	}
	b.released = true
	kept := processInterfaceBindings.bindings[:0]
	for _, candidate := range processInterfaceBindings.bindings {
		if candidate != b {
			kept = append(kept, candidate)
		}
	}
	processInterfaceBindings.bindings = kept
	return nil
}

// processInterfaceGetter is the one getter installed in netmon. It answers from the
// newest live binding, or from the system list when none is left.
func processInterfaceGetter() ([]netmon.Interface, error) {
	processInterfaceBindings.mutex.RLock()
	defer processInterfaceBindings.mutex.RUnlock()
	for index := len(processInterfaceBindings.bindings) - 1; index >= 0; index-- {
		binding := processInterfaceBindings.bindings[index]
		if binding.released {
			continue
		}
		return binding.getter()
	}
	return systemInterfaceList()
}

// systemInterfaceList reproduces netmon's nil-getter path: the standard library's
// interfaces, with the feature hook as the last resort when net.Interfaces fails
// (Android app UIDs).
func systemInterfaceList() ([]netmon.Interface, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		if fallback, ok := netmon.HookInterfacesFallback.GetOk(); ok {
			if list, fallbackErr := fallback(); fallbackErr == nil {
				return list, nil
			}
		}
		return nil, err
	}
	list := make([]netmon.Interface, len(interfaces))
	for index := range interfaces {
		list[index].Interface = &interfaces[index]
	}
	return list, nil
}
