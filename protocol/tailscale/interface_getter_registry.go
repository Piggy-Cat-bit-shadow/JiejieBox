//go:build with_tailscale

package tailscale

import (
	"net"
	"sync"

	"github.com/sagernet/tailscale/net/netmon"
)

// The interface getter tailscale's netmon reads is a process-global UNSYNCHRONIZED
// variable in the pinned dependency (net/netmon/state.go: altNetInterfaces, written by
// RegisterInterfaceGetter and read by netInterfaces with no lock). The pin cannot move
// here, so the race is removed without touching the dependency. The read side is not
// ours to lock, which fixes where the one write may happen:
//
//   - The dependency's global is written exactly ONCE per process, from init below. At
//     package initialization no goroutine has run yet, so no netmon Monitor can exist and
//     no reader can be concurrent with the write. That is the only point where a write to
//     an unlocked global is safe, and it is also the earliest point this package can
//     publish. Writing it again later - even under a mutex of ours - could always race a
//     monitor that another Box already started, because the dependency's reader takes no
//     lock we could share.
//   - Every later publication is this package's own synchronized registry: registration
//     and unregistration take mutex, and netmon's permanent getter reads bindings under
//     mutex.RLock. A first platform registration in a process that already runs a plain
//     Tailscale/Tailcat monitor therefore only writes the registry, never the dependency.
//   - The installed getter reads the MOST RECENTLY registered live binding. That is the
//     process-sharing behaviour the earlier cross-Box leak fix deliberately kept:
//     overlapping Boxes share netmon, and the newest live binding wins.
//   - Unregistering removes exactly the calling binding by identity. A stale Box can no
//     longer clear a newer Box's getter, which the previous
//     RegisterInterfaceGetter(nil) cleanup did.
//   - When the last binding unregisters, the installed getter falls back to the system
//     interface list - the same answer netmon's own nil-getter path gives - so the
//     permanent registration never exposes a dead manager.
//   - In-flight reads are covered by holding the registry's read lock across the
//     binding's getter call: unregister takes the write lock, so it cannot return while a
//     reader is still inside a binding whose manager is being torn down.
//
// The tests in interface_getter_first_write_test.go re-execute the test binary to check the
// first-write case in a genuinely fresh process; that state cannot be recreated in-process.
var processInterfaceBindings struct {
	mutex    sync.RWMutex
	bindings []*interfaceBinding
}

// init installs the one process-wide netmon getter.
//
// It runs before main and before any goroutine, which is what makes the dependency's
// unsynchronized global safe to write: netmon's readers can only exist after a Monitor is
// constructed, and that cannot happen before package initialization finishes. Once this is
// in place, registering a platform interface getter no longer touches the dependency at all.
func init() {
	netmon.RegisterInterfaceGetter(processInterfaceGetter)
}

// interfaceBinding is one registration. released is guarded by the registry mutex.
type interfaceBinding struct {
	getter   func() ([]netmon.Interface, error)
	released bool
}

// registerPlatformInterfaceGetter adds this binding to the process registry. The dependency's
// global is already owned by processInterfaceGetter (installed at init), so this call cannot
// race netmon, no matter how many monitors are running.
func registerPlatformInterfaceGetter(getter func() ([]netmon.Interface, error)) *interfaceBinding {
	binding := &interfaceBinding{getter: getter}
	processInterfaceBindings.mutex.Lock()
	processInterfaceBindings.bindings = append(processInterfaceBindings.bindings, binding)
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
	// Clear the slots the append overwrote in place: `kept` shares the original backing array,
	// so leaving the tail intact would keep the released binding - and the manager its getter
	// closure captures - reachable long after its cleanup returned.
	for i := len(kept); i < len(processInterfaceBindings.bindings); i++ {
		processInterfaceBindings.bindings[i] = nil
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
