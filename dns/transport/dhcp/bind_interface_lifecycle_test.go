package dhcp

// R78 / 2356caa84, the configured-interface callback at the points the existing table does not
// cover: a SEQUENCE of snapshots (the table checks each snapshot from a fixed baseline, so it cannot
// show what the baseline became), and the callback that is still delivered after the scope released
// the registration.
//
// The finder hands the whole interface list to every registered callback on every change. A callback
// that reacts to "the configured name is in the snapshot" therefore refreshes when an unrelated NIC
// comes up, and never refreshes when the configured interface disappears - the one case where the
// servers must be re-read. The transport keeps the configured interface as the last snapshot
// described it and reacts to its own state only; the sequence below is what that means step by step.

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/x/list"

	"github.com/stretchr/testify/require"
)

// TestTheConfiguredInterfaceTransitionsAreTrackedInSequence walks the six states R78 names, in the
// order a lease renewal, a cable pull and a re-plug produce them, and requires the DECISION at each
// step - not just the decision for an isolated snapshot, because "reappeared" is only a change when
// the previous step was "disappeared".
func TestTheConfiguredInterfaceTransitionsAreTrackedInSequence(t *testing.T) {
	up := control.Interface{Name: "eth0", Flags: net.FlagUp}
	withAddress := control.Interface{
		Name:      "eth0",
		Flags:     net.FlagUp,
		Addresses: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24")},
	}
	down := control.Interface{Name: "eth0", Flags: 0}
	other := control.Interface{Name: "eth1", Flags: net.FlagUp}

	transport := &Transport{interfaceName: "eth0"}
	transport.bindInterface.Store(&up)

	steps := []struct {
		name     string
		snapshot []control.Interface
		want     bool
		why      string
	}{
		{"same value again", []control.Interface{up}, false,
			"the finder re-reports the same snapshot constantly; refreshing on it is the defect"},
		{"an unrelated interface appears", []control.Interface{up, other}, false,
			"another NIC coming up says nothing about this interface's DHCP lease"},
		{"the configured interface gains an address", []control.Interface{withAddress, other}, true,
			"a new lease is exactly what the refresh is for"},
		{"the changed address is reported again", []control.Interface{withAddress, other}, false,
			"the new state is now the baseline, so a repeat is not a change"},
		{"the configured interface goes down", []control.Interface{down, other}, true,
			"flags are part of the state; going down can drop the servers"},
		{"the configured interface disappears", []control.Interface{other}, true,
			"the servers have to be re-read once the interface is gone, and the baseline must become absence"},
		{"the configured interface reappears with its old state", []control.Interface{up, other}, true,
			"reappearance is a change even when the state is identical to what it was before it vanished"},
		{"the reappeared state is reported again", []control.Interface{up, other}, false,
			"the baseline is the reappeared state now"},
		{"the configured interface disappears again", []control.Interface{other}, true,
			"the baseline was the reappeared state, so losing it is a change again"},
		{"it is still absent", []control.Interface{other}, false,
			"absence is the baseline now; repeating it must not refresh forever"},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			changed := transport.bindInterfaceChanged(step.snapshot)
			require.Equal(t, step.want, changed, step.why)
		})
	}
}

// recordingFinder is a control.InterfaceFinder whose snapshots the test delivers, and which records
// the registration pair so the unregister step can be observed.
type recordingFinder struct {
	access       sync.Mutex
	interfaces   []control.Interface
	callbacks    []*list.Element[control.InterfaceUpdateCallback]
	registered   int
	unregistered int
}

func (f *recordingFinder) Update() error { return nil }

func (f *recordingFinder) Interfaces() []control.Interface {
	f.access.Lock()
	defer f.access.Unlock()
	return append([]control.Interface(nil), f.interfaces...)
}

func (f *recordingFinder) ByName(name string) (*control.Interface, error) {
	f.access.Lock()
	defer f.access.Unlock()
	for index := range f.interfaces {
		if f.interfaces[index].Name == name {
			return &f.interfaces[index], nil
		}
	}
	return nil, context.Canceled
}

func (f *recordingFinder) ByIndex(index int) (*control.Interface, error) {
	return nil, context.Canceled
}

func (f *recordingFinder) ByAddr(netip.Addr) (*control.Interface, error) {
	return nil, context.Canceled
}

func (f *recordingFinder) RegisterInterfaceUpdateCallback(callback control.InterfaceUpdateCallback) *list.Element[control.InterfaceUpdateCallback] {
	f.access.Lock()
	defer f.access.Unlock()
	f.registered++
	element := &list.Element[control.InterfaceUpdateCallback]{Value: callback}
	f.callbacks = append(f.callbacks, element)
	return element
}

func (f *recordingFinder) UnregisterInterfaceUpdateCallback(element *list.Element[control.InterfaceUpdateCallback]) {
	f.access.Lock()
	defer f.access.Unlock()
	f.unregistered++
	for index, existing := range f.callbacks {
		if existing == element {
			f.callbacks = append(f.callbacks[:index], f.callbacks[index+1:]...)
			return
		}
	}
}

// deliver invokes every registration that is still installed - or, when the finder has already
// queued the call, the elements it captured before an unregister.
func (f *recordingFinder) deliver(interfaces []control.Interface, captured ...*list.Element[control.InterfaceUpdateCallback]) {
	f.access.Lock()
	callbacks := make([]*list.Element[control.InterfaceUpdateCallback], 0, len(f.callbacks))
	callbacks = append(callbacks, f.callbacks...)
	f.access.Unlock()
	if len(captured) > 0 {
		callbacks = captured
	}
	for _, element := range callbacks {
		element.Value(interfaces)
	}
}

// stubNetworkManager supplies only the finder the transport asks for.
type stubNetworkManager struct {
	adapter.NetworkManager
	finder control.InterfaceFinder
}

func (m *stubNetworkManager) InterfaceFinder() control.InterfaceFinder { return m.finder }

// TestASnapshotQueuedAfterUnregisterDoesNotRefresh is the "注销后排队回调" case. The scope releases
// the registration on shutdown, but the finder may already have queued a delivery: the callback then
// runs once after close(). It must not start a refresh - and it must not publish over the state close
// released.
func TestASnapshotQueuedAfterUnregisterDoesNotRefresh(t *testing.T) {
	eth0 := control.Interface{Name: "eth0", Index: 7, Flags: net.FlagUp}
	finder := &recordingFinder{interfaces: []control.Interface{eth0}}
	transport := &Transport{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		networkManager: &stubNetworkManager{finder: finder},
		interfaceName:  "eth0",
	}
	// A fresh, successful state makes Start's initial fetch a no-op instead of a real DHCP exchange.
	transport.savedState.Store(&transportState{updatedAt: time.Now()})

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, transport.Start(adapter.StartStateStart, scope))
	require.Equal(t, 1, finder.registered, "the configured interface must be registered with the finder")

	// Capture the registration the way a finder that has already queued a delivery would.
	finder.access.Lock()
	queued := append([]*list.Element[control.InterfaceUpdateCallback](nil), finder.callbacks...)
	finder.access.Unlock()

	require.NoError(t, scope.Close())
	require.Equal(t, 1, finder.unregistered, "shutdown must release the registration")
	require.Nil(t, transport.updateCancel,
		"shutdown must not leave an update cycle running; this is the state before the queued callback")

	// The delivery that was already queued arrives after the release. The interface's state HAS
	// changed, so a decision made on the snapshot alone would refresh.
	changed := control.Interface{
		Name:      "eth0",
		Index:     7,
		Flags:     net.FlagUp,
		Addresses: []netip.Prefix{netip.MustParsePrefix("192.0.2.20/24")},
	}
	finder.deliver([]control.Interface{changed}, queued...)

	require.Nil(t, transport.updateCancel,
		"a snapshot delivered after shutdown started an update cycle: it runs against a cancelled "+
			"context and then publishes its failure over the state close() has just released")
	require.Nil(t, transport.savedState.Load(),
		"a snapshot delivered after shutdown must not repopulate the state")
}
