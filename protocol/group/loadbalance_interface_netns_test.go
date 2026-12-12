//go:build linux

package group

import (
	"context"
	"net"
	"net/netip"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// DS05's last cell: one `DialWithFailover` that observes all four layers, with a real interface switch in it.
//
// # The topology, and why it is the only model that works
//
// Three cheaper fixtures were measured wrong in this repository: an unbindable interface name does not fail
// the bind, a real non-loopback interface can still reach 127.0.0.1 on Linux, and a dummy interface without an
// IPv4 address still gets a source address. What a dead primary path really is, is a DESTINATION the primary
// cannot reach - so the script builds two veth pairs with each peer in its own namespace and listens only on
// the fallback peer's address. The primary can never answer for it.
//
// # The flow this case drives
//
//	member-a   a resolver over the production DefaultDialer, primary interface only   -> the real dial times out
//	member-b   the same dialer, fallback enabled                                     -> connects via ds05f
//
// `DialWithFailover` retries a to b, and the shared counter records which member dialled which candidate and how
// many sockets were created. So the four layers are observed on one flow: candidate scheduling, the recovery
// lookup, the group's failover retry, and the real interface fallback - the last one proven by the socket being
// bound to ds05f, which is checked in the dialer's own veth case and relied on here through the same dialer.
//
// Run it through scripts/ci/run-interface-fallback-netns.sh; without DS05_NETNS_ENDPOINT it skips.
func TestOneFlowSpendsItsBudgetAcrossTheFourLayers(t *testing.T) {
	endpoint := os.Getenv("DS05_NETNS_ENDPOINT")
	if endpoint == "" {
		t.Skip("this case needs the veth topology: run scripts/ci/run-interface-fallback-netns.sh")
	}
	destination := M.ParseSocksaddr(endpoint)

	counter := &layerCounter{}
	manager := &layerManager{interfaces: []adapter.NetworkInterface{
		layerInterface(t, "ds05p", "10.233.10.1/30", C.InterfaceTypeWIFI),
		layerInterface(t, "ds05f", "10.233.20.1/30", C.InterfaceTypeCellular),
	}, counter: counter}
	baseCtx := service.ContextWith[adapter.NetworkManager](context.Background(), manager)
	created, err := dialer.NewDefault(baseCtx, option.DialerOptions{})
	require.NoError(t, err)

	// member-a: primary interface only, so its real dial cannot reach the fallback peer.
	layerPrimary := []C.InterfaceType{C.InterfaceTypeWIFI}
	layerFallback := []C.InterfaceType{C.InterfaceTypeCellular}
	fallback := C.NetworkStrategyFallback
	primaryOnly := C.NetworkStrategyDefault
	memberA := &layerOutbound{
		tag: "member-a", counter: counter,
		attempt: func(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
			// A bounded per-attempt timeout: this member has to FAIL in time for the group to spend its
			// retry on the alternate. Without the bound the attempt consumes the flow's own deadline and
			// there is nothing left to retry with.
			attemptCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
			defer cancel()
			return created.DialParallelInterface(attemptCtx, network, destination, &primaryOnly, layerPrimary,
				nil, time.Second)
		},
	}
	memberB := &layerOutbound{
		tag: "member-b", counter: counter,
		attempt: func(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
			return created.DialParallelInterface(ctx, network, destination, &fallback, layerPrimary,
				layerFallback, 75*time.Millisecond)
		},
	}

	harness := newFailoverHarness(t)
	harness.add(memberA, memberB)
	group := harness.group(t, "lb", nil, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
	})

	metadata := failoverMetadata("")
	conn, dialErr := group.DialWithFailover(failoverContext(t), metadata, N.NetworkTCP, destination)
	t.Logf("attempts by member %v, sockets %d, error %v", counter.byMember(), counter.sockets(), dialErr)

	require.NoError(t, dialErr,
		"the alternate member reaches the fallback peer, so the retried flow must succeed")
	require.NotNil(t, conn)
	_ = conn.Close()

	attempts := counter.byMember()
	require.Contains(t, attempts, "member-a", "the primary member must be tried first")
	require.Contains(t, attempts, "member-b",
		"the group's failover retry must reach the alternate member")
	require.Equal(t, destination.Addr, attempts["member-a"][0],
		"the primary member dials the application's own address")

	// The budget: one candidate per member on this topology (there is no sniffed domain, so no recovery
	// candidate), and the sockets are the sum of those attempts - two for the alternate, because its primary
	// interface attempt fails before the fallback one connects.
	require.LessOrEqual(t, len(attempts["member-a"]), 1, "member-a spent more than its candidate set")
	require.LessOrEqual(t, len(attempts["member-b"]), 1, "member-b spent more than its candidate set")
	require.LessOrEqual(t, counter.sockets(), 3,
		"four layers created %d sockets for two members on one flow", counter.sockets())
	require.GreaterOrEqual(t, counter.sockets(), 2,
		"the alternate member's own interface fallback must have created a second socket: %d sockets means "+
			"the fallback did not happen", counter.sockets())
}

type layerCounter struct {
	access  sync.Mutex
	entries map[string][]netip.Addr
	created int
}

func (c *layerCounter) add(member string, address netip.Addr) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.entries == nil {
		c.entries = make(map[string][]netip.Addr)
	}
	c.entries[member] = append(c.entries[member], address)
}

func (c *layerCounter) socketCreated() {
	c.access.Lock()
	c.created++
	c.access.Unlock()
}

func (c *layerCounter) byMember() map[string][]netip.Addr {
	c.access.Lock()
	defer c.access.Unlock()
	out := make(map[string][]netip.Addr, len(c.entries))
	for member, addresses := range c.entries {
		out[member] = append([]netip.Addr(nil), addresses...)
	}
	return out
}

func (c *layerCounter) sockets() int {
	c.access.Lock()
	defer c.access.Unlock()
	return c.created
}

type layerMonitor struct{ tun.DefaultInterfaceMonitor }

func (layerMonitor) DefaultInterface() *control.Interface { return nil }
func (layerMonitor) MyInterfaces() []string               { return nil }

type layerManager struct {
	adapter.NetworkManager
	interfaces []adapter.NetworkInterface
	counter    *layerCounter
}

func (m *layerManager) NetworkInterfaces() []adapter.NetworkInterface { return m.interfaces }
func (m *layerManager) InterfaceMonitor() tun.DefaultInterfaceMonitor  { return layerMonitor{} }
func (m *layerManager) InterfaceFinder() control.InterfaceFinder {
	return control.NewDefaultInterfaceFinder()
}
func (m *layerManager) DefaultOptions() adapter.NetworkOptions { return adapter.NetworkOptions{} }
func (m *layerManager) AutoDetectInterface() bool              { return false }

// AutoRedirectOutputMarkFunc is installed on every socket this dialer creates, which makes it the honest place
// to count them: a counter outside the dialer would miss the sockets it creates for its own attempts.
func (m *layerManager) AutoRedirectOutputMarkFunc() control.Func {
	return func(network, address string, conn syscall.RawConn) error {
		m.counter.socketCreated()
		return nil
	}
}
func (m *layerManager) NetworkEnvironment() uint64 { return 1 }

func layerInterface(t *testing.T, name, address string, kind C.InterfaceType) adapter.NetworkInterface {
	t.Helper()
	iface, err := net.InterfaceByName(name)
	require.NoError(t, err, "the fixture's interface %s must exist: run the script that creates it", name)
	return adapter.NetworkInterface{
		Interface: control.Interface{
			Index: iface.Index, Name: iface.Name, MTU: iface.MTU, Flags: iface.Flags,
			Addresses: []netip.Prefix{netip.MustParsePrefix(address)},
		},
		Type: kind,
	}
}

// layerOutbound is the member: it records the candidate it was asked for, then dials through the production
// dialer with the interface policy its tag implies.
type layerOutbound struct {
	tag     string
	counter *layerCounter
	attempt func(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error)
}

func (o *layerOutbound) Type() string                 { return "stub" }
func (o *layerOutbound) Tag() string                  { return o.tag }
func (o *layerOutbound) Network() []string            { return []string{N.NetworkTCP} }
func (o *layerOutbound) Dependencies() []string       { return nil }
func (o *layerOutbound) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }

func (o *layerOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	o.counter.add(o.tag, destination.Addr)
	return o.attempt(ctx, network, destination)
}

func (o *layerOutbound) ListenPacket(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	return nil, nil
}
