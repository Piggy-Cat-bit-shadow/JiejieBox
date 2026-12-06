package route

// Ownership of the two network monitors, at the only moment it is observable: teardown.
//
// Two separate debts share this file because they are one rule applied to two registrations:
//
//	g4-llx/L02      the NETWORK update monitor's element was discarded at construction and never
//	                unregistered, so a route change after teardown still reached the dead manager;
//	g4-llx/NEW-L-04 the INTERFACE monitor's element was already saved and unregistered, but no test
//	                asserted that a callback delivered after Close is not dispatched.
//
// The fakes below are monitors rather than callbacks because the property is about the REGISTRATION:
// a manager that keeps a callback alive on a monitor that outlives it is indistinguishable from a
// working manager until the monitor emits after teardown. Counting at the monitor's dispatch point is
// therefore the positive control ("wired") and the negative proof ("given back") in one number.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/x/list"

	"github.com/stretchr/testify/require"
)

// countingNetworkUpdateMonitor is a tun.NetworkUpdateMonitor whose callback list the test owns.
//
// It models sing-tun's delivery contract rather than a shortcut: a callback is invoked only while it
// is in the live list, which is the contract `UnregisterCallback` establishes. The residual
// "snapshot taken before unregister" window is covered by the manager's own `closed` guard, and that
// guard is what the post-close dispatch below would reach if it were absent.
type countingNetworkUpdateMonitor struct {
	access     sync.Mutex
	callbacks  map[*list.Element[tun.NetworkUpdateCallback]]tun.NetworkUpdateCallback
	registered int
	removed    int
	started    int
	closed     int
	dispatched atomic.Int64
}

func newCountingNetworkUpdateMonitor() *countingNetworkUpdateMonitor {
	return &countingNetworkUpdateMonitor{
		callbacks: make(map[*list.Element[tun.NetworkUpdateCallback]]tun.NetworkUpdateCallback),
	}
}

func (m *countingNetworkUpdateMonitor) Start() error {
	m.access.Lock()
	defer m.access.Unlock()
	m.started++
	return nil
}

func (m *countingNetworkUpdateMonitor) Close() error {
	m.access.Lock()
	defer m.access.Unlock()
	m.closed++
	return nil
}

func (m *countingNetworkUpdateMonitor) RegisterCallback(callback tun.NetworkUpdateCallback) *list.Element[tun.NetworkUpdateCallback] {
	m.access.Lock()
	defer m.access.Unlock()
	element := &list.Element[tun.NetworkUpdateCallback]{Value: callback}
	m.callbacks[element] = callback
	m.registered++
	return element
}

func (m *countingNetworkUpdateMonitor) UnregisterCallback(element *list.Element[tun.NetworkUpdateCallback]) {
	m.access.Lock()
	defer m.access.Unlock()
	if _, loaded := m.callbacks[element]; loaded {
		delete(m.callbacks, element)
		m.removed++
	}
}

// dispatch delivers one notification to every callback currently registered, the way the platform
// monitor does after a route change.
func (m *countingNetworkUpdateMonitor) dispatch() int {
	m.access.Lock()
	callbacks := make([]tun.NetworkUpdateCallback, 0, len(m.callbacks))
	for _, callback := range m.callbacks {
		callbacks = append(callbacks, callback)
	}
	m.access.Unlock()
	for _, callback := range callbacks {
		m.dispatched.Add(1)
		callback()
	}
	return len(callbacks)
}

// countingDefaultInterfaceMonitor is the interface counterpart. It stores the elements so that a
// post-close dispatch reaches exactly the callbacks that are still registered.
type countingDefaultInterfaceMonitor struct {
	access     sync.Mutex
	current    *control.Interface
	callbacks  map[*list.Element[tun.DefaultInterfaceUpdateCallback]]tun.DefaultInterfaceUpdateCallback
	registered int
	removed    int
	started    int
	closed     int
	dispatched atomic.Int64
}

func newCountingDefaultInterfaceMonitor() *countingDefaultInterfaceMonitor {
	return &countingDefaultInterfaceMonitor{
		current:   &control.Interface{Index: 1, Name: "en0"},
		callbacks: make(map[*list.Element[tun.DefaultInterfaceUpdateCallback]]tun.DefaultInterfaceUpdateCallback),
	}
}

func (m *countingDefaultInterfaceMonitor) Start() error {
	m.access.Lock()
	defer m.access.Unlock()
	m.started++
	return nil
}

func (m *countingDefaultInterfaceMonitor) Close() error {
	m.access.Lock()
	defer m.access.Unlock()
	m.closed++
	return nil
}

func (m *countingDefaultInterfaceMonitor) DefaultInterface() *control.Interface { return m.current }
func (m *countingDefaultInterfaceMonitor) OverrideAndroidVPN() bool             { return false }
func (m *countingDefaultInterfaceMonitor) AndroidVPNEnabled() bool              { return false }

func (m *countingDefaultInterfaceMonitor) RegisterCallback(callback tun.DefaultInterfaceUpdateCallback) *list.Element[tun.DefaultInterfaceUpdateCallback] {
	m.access.Lock()
	defer m.access.Unlock()
	element := &list.Element[tun.DefaultInterfaceUpdateCallback]{Value: callback}
	m.callbacks[element] = callback
	m.registered++
	return element
}

func (m *countingDefaultInterfaceMonitor) UnregisterCallback(element *list.Element[tun.DefaultInterfaceUpdateCallback]) {
	m.access.Lock()
	defer m.access.Unlock()
	if _, loaded := m.callbacks[element]; loaded {
		delete(m.callbacks, element)
		m.removed++
	}
}

func (m *countingDefaultInterfaceMonitor) RegisterMyInterface(string) {}
func (m *countingDefaultInterfaceMonitor) MyInterfaces() []string     { return nil }

func (m *countingDefaultInterfaceMonitor) dispatch() int {
	m.access.Lock()
	callbacks := make([]tun.DefaultInterfaceUpdateCallback, 0, len(m.callbacks))
	for _, callback := range m.callbacks {
		callbacks = append(callbacks, callback)
	}
	m.access.Unlock()
	for _, callback := range callbacks {
		m.dispatched.Add(1)
		callback(m.current, 0)
	}
	return len(callbacks)
}

// newMonitorTeardownManager builds the smallest manager that reaches the monitor registration in
// StartStateInitialize. The manager has no started context on purpose: the callback's own body is
// gated on the lifecycle, so what is measured here is whether the monitor still DELIVERS, not what
// the delivered callback decided.
func newMonitorTeardownManager() *NetworkManager {
	return &NetworkManager{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
	}
}

// TestNetworkUpdateCallbackIsGivenBackOnTeardown is g4-llx/L02's acceptance: the network monitor's
// element is saved, so teardown can unregister it, and a route change after Close is not dispatched.
func TestNetworkUpdateCallbackIsGivenBackOnTeardown(t *testing.T) {
	manager := newMonitorTeardownManager()
	monitor := newCountingNetworkUpdateMonitor()
	manager.networkMonitor = monitor
	manager.registerNetworkMonitorCallback()

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	// Registered LAST so reverse-order teardown runs it FIRST, exactly as StartStatePostStart arms
	// `closed` in production.
	scope.Add(func() error {
		manager.closed.Store(true)
		return nil
	})

	require.Equal(t, 1, monitor.registered, "Start did not register the network callback")
	require.NotNil(t, manager.networkMonitorElement,
		"the monitor's element was discarded at registration; teardown cannot give the callback back")
	require.Equal(t, 1, monitor.dispatch(), "the callback is not wired while the manager is live")

	require.NoError(t, scope.Close())
	require.True(t, manager.closed.Load(), "the production teardown arms `closed`")
	require.Equal(t, 1, monitor.removed,
		"teardown closed the monitor without unregistering the network callback")
	require.Equal(t, 1, monitor.closed, "the monitor itself was closed")

	require.Zero(t, monitor.dispatch(),
		"a route notification reached the network callback after Close: the element was not given back")
	require.EqualValues(t, 1, monitor.dispatched.Load(),
		"the callback was dispatched after teardown")
}

// TestInterfaceCallbackIsGivenBackOnTeardown is g4-llx/NEW-L-04's acceptance: the element was
// already saved (the fix this row was reopened against), and the missing half was a test that the
// monitor's dispatch count is unchanged after Close.
func TestInterfaceCallbackIsGivenBackOnTeardown(t *testing.T) {
	manager := newMonitorTeardownManager()
	monitor := newCountingDefaultInterfaceMonitor()
	manager.interfaceMonitor = monitor

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	scope.Add(func() error {
		manager.closed.Store(true)
		return nil
	})

	require.Equal(t, 1, monitor.registered, "Start did not register the interface callback")
	require.Equal(t, 1, monitor.dispatch(), "the callback is not wired while the manager is live")

	require.NoError(t, scope.Close())
	require.Equal(t, 1, monitor.removed,
		"teardown closed the interface monitor without unregistering the callback")
	require.Equal(t, 1, monitor.closed, "the monitor itself was closed")

	require.Zero(t, monitor.dispatch(),
		"an interface notification reached the callback after Close")
	require.EqualValues(t, 1, monitor.dispatched.Load(),
		"the callback was dispatched after teardown")
}

// TestClosedManagerIgnoresASnapshottedNetworkNotification is the residual window the element alone
// cannot close: sing-tun's emit snapshots the callback list and only then invokes it, so one
// notification can arrive AFTER UnregisterCallback returned. The `closed` guard is what makes that
// late notification inert; without it the dead manager would recompute the environment and reach
// FlushSystemDNSCache, which is the residue L02 names.
func TestClosedManagerIgnoresASnapshottedNetworkNotification(t *testing.T) {
	manager := newMonitorTeardownManager()
	monitor := newCountingNetworkUpdateMonitor()
	manager.networkMonitor = monitor
	manager.registerNetworkMonitorCallback()

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	scope.Add(func() error {
		manager.closed.Store(true)
		return nil
	})
	// Take the snapshot BEFORE teardown, then deliver it after: this is the documented interleaving.
	monitor.access.Lock()
	snapshot := make([]tun.NetworkUpdateCallback, 0, len(monitor.callbacks))
	for _, callback := range monitor.callbacks {
		snapshot = append(snapshot, callback)
	}
	monitor.access.Unlock()

	require.NoError(t, scope.Close())
	require.True(t, manager.closed.Load())
	generationBefore := manager.NetworkResetGeneration()

	for _, callback := range snapshot {
		callback()
	}
	require.Equal(t, generationBefore, manager.NetworkResetGeneration(),
		"a snapshotted route notification made a closed manager claim a network transition")
}
