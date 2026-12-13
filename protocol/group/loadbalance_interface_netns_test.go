//go:build linux

package group

import (
	"context"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	badoption "github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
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
	// The recovered candidate: the primary peer's address. The primary interface can reach it and nothing is
	// listening there, so the resolver's second candidate is dialled and fails - visible, not theoretical.
	recovered := netip.MustParseAddr("10.233.10.2")
	router := &layerRouter{domain: "ds05.example", answer: recovered}

	counter := &layerCounter{}
	interfaces := []adapter.NetworkInterface{
		layerInterface(t, "ds05p", "10.233.10.1/30", C.InterfaceTypeWIFI),
		layerInterface(t, "ds05f", "10.233.20.1/30", C.InterfaceTypeCellular),
	}
	// One manager per member, tagged, over ONE shared counter: the socket hook fires for every dial including
	// the ones the resolver starts on its own, so the record is (member, destination address) per socket.
	managerA := &layerManager{interfaces: interfaces, counter: counter, member: "member-a"}
	managerB := &layerManager{interfaces: interfaces, counter: counter, member: "member-b"}
	baseCtxA := service.ContextWith[adapter.NetworkManager](context.Background(), managerA)
	service.MustRegister[adapter.DNSRouter](baseCtxA, router)
	baseCtx := service.ContextWith[adapter.NetworkManager](context.Background(), managerB)
	service.MustRegister[adapter.DNSRouter](baseCtx, router)
	resolveStrategy := C.NetworkStrategyDefault
	parallelStrategy := C.NetworkStrategyFallback
	layerPrimary := []C.InterfaceType{C.InterfaceTypeWIFI}
	layerFallback := []C.InterfaceType{C.InterfaceTypeCellular}
	optionFallbackStrategy := option.NetworkStrategy(C.NetworkStrategyFallback)
	// Two dialers over ONE manager, each carrying the interface policy its member means:
	// member-a may use the primary type only, member-b has the fallback list. A single dialer with no policy
	// reaches the fallback interface itself, which is how the first version of this case "succeeded".
	primaryDialer, err := dialer.NewDefault(baseCtxA, option.DialerOptions{
		AbstractDialerOptions: option.AbstractDialerOptions{
			NetworkType: badoption.Listable[option.InterfaceType]{option.InterfaceType(C.InterfaceTypeWIFI)},
		},
	})
	require.NoError(t, err)
	fallbackDialer, err := dialer.NewDefault(baseCtx, option.DialerOptions{
		AbstractDialerOptions: option.AbstractDialerOptions{
			NetworkStrategy:     &optionFallbackStrategy,
			NetworkType:         badoption.Listable[option.InterfaceType]{option.InterfaceType(C.InterfaceTypeWIFI)},
			FallbackNetworkType: badoption.Listable[option.InterfaceType]{option.InterfaceType(C.InterfaceTypeCellular)},
			FallbackDelay:       badoption.Duration(75 * time.Millisecond),
		},
	})
	require.NoError(t, err)
	// member-a goes through the REAL resolver, so the recovery candidate enters the same schedule the primary
	// attempt uses. Without it this case measures a plain dialler twice.
	resolveCtx := pause.WithDefaultManager(baseCtxA)
	resolve := dialer.NewResolveDialer(resolveCtx, primaryDialer, true, "",
		adapter.DNSQueryOptions{Strategy: C.DomainStrategyAsIS}, 5*time.Millisecond)
	resolveParallel, isParallel := resolve.(dialer.ParallelNetworkDialer)
	require.True(t, isParallel, "the resolver exposes the parallel surface the route dispatch uses")

	// member-a: primary interface only, so its real dial cannot reach the fallback peer.
	memberA := &layerOutbound{
		tag: "member-a", counter: counter,
		attempt: func(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
			// A bounded per-attempt timeout: this member has to FAIL in time for the group to spend its
			// retry on the alternate. Without the bound the attempt consumes the flow's own deadline and
			// there is nothing left to retry with.
			attemptCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
			defer cancel()
			return resolveParallel.DialParallelNetwork(attemptCtx, network, destination,
				[]netip.Addr{destination.Addr}, &resolveStrategy, layerPrimary, nil, time.Second)
		},
	}
	memberB := &layerOutbound{
		tag: "member-b", counter: counter,
		attempt: func(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
			conn, dialErr := fallbackDialer.DialParallelInterface(ctx, network, destination,
				&parallelStrategy, layerPrimary, layerFallback, 75*time.Millisecond)
			if dialErr != nil {
				return nil, dialErr
			}
			// Read the device on the connection that is about to be handed back to the group: this is the
			// interface fallback as a fact about THIS flow, not about a separate case.
			if raw, isRaw := conn.(syscall.Conn); isRaw {
				if syscallConn, syscallErr := raw.SyscallConn(); syscallErr == nil {
					_ = syscallConn.Control(func(fd uintptr) {
						device, _ := unix.GetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE)
						counter.setInterface(device)
					})
				}
			}
			return conn, nil
		},
	}

	harness := newFailoverHarness(t)
	harness.add(memberA, memberB)
	group := harness.group(t, "lb", nil, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
	})

	metadata := failoverMetadata(router.domain)
	dialCtx := adapter.WithContext(failoverContext(t), metadata)
	// The candidate list travels with the flow through the failover options; without them the resolver treats
	// the destination as a bare literal and never asks the router (measured: the earlier four-layer case needed
	// exactly this to make the recovery lookup run).
	dialCtx = adapter.ContextWithFailoverDialOptions(dialCtx, adapter.FailoverDialOptions{
		DestinationAddresses: []netip.Addr{destination.Addr},
	})
	conn, dialErr := group.DialWithFailover(dialCtx, metadata, N.NetworkTCP, destination)
	t.Logf("attempts by member %v, sockets %d, lookups %d, domain %q, error %v", counter.byMember(), counter.sockets(), router.calls.Load(), adapter.ContextFrom(dialCtx).Domain, dialErr)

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
	require.GreaterOrEqual(t, router.calls.Load(), int32(1),
		"the recovery lookup must have run: it reads the sniffed domain from the dial context")

	// The table R36 measured, now the assertion. The socket hook sees every dial, including the ones the
	// resolver starts on its own, which is why the per-member record lives there.
	byMember := counter.byMember()
	t.Logf("sockets by member %v, total %d, interface %q, lookups %d",
		byMember, counter.sockets(), counter.interfaceName(), router.calls.Load())

	require.Contains(t, byMember["member-a"], destination.Addr,
		"member-a must dial the application's own address")
	require.Contains(t, byMember["member-a"], recovered,
		"member-a must also dial the RECOVERED candidate: it is started by the resolver, so only the socket "+
			"hook can see it")
	require.Len(t, byMember["member-a"], 2,
		"member-a's two candidates are the original and the recovered one, nothing else: %v", byMember["member-a"])

	require.Equal(t, []netip.Addr{destination.Addr, destination.Addr}, byMember["member-b"],
		"member-b dials the endpoint twice: its primary interface attempt and the fallback that connects")
	require.Equal(t, "ds05f", counter.interfaceName(),
		"the connection this flow returned is bound to the FALLBACK device")
	require.Equal(t, 4, counter.sockets(),
		"the four layers spend four sockets on one flow: two for the primary member's two candidates, two for "+
			"the alternate member's interface fallback")
}

type layerCounter struct {
	access  sync.Mutex
	entries map[string][]netip.Addr
	created int
	device  string
}

func (c *layerCounter) add(member string, address netip.Addr) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.entries == nil {
		c.entries = make(map[string][]netip.Addr)
	}
	c.entries[member] = append(c.entries[member], address)
}

func (c *layerCounter) socketCreated(member, address string) {
	c.access.Lock()
	defer c.access.Unlock()
	c.created++
	host := address
	if parsed, _, err := net.SplitHostPort(address); err == nil {
		host = parsed
	}
	if address, err := netip.ParseAddr(host); err == nil {
		if c.entries == nil {
			c.entries = make(map[string][]netip.Addr)
		}
		c.entries[member] = append(c.entries[member], address)
	}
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

func (c *layerCounter) setInterface(name string) {
	c.access.Lock()
	c.device = name
	c.access.Unlock()
}

func (c *layerCounter) interfaceName() string {
	c.access.Lock()
	defer c.access.Unlock()
	return c.device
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
	member     string
}

func (m *layerManager) NetworkInterfaces() []adapter.NetworkInterface { return m.interfaces }
func (m *layerManager) InterfaceMonitor() tun.DefaultInterfaceMonitor { return layerMonitor{} }
func (m *layerManager) InterfaceFinder() control.InterfaceFinder {
	return control.NewDefaultInterfaceFinder()
}
func (m *layerManager) DefaultOptions() adapter.NetworkOptions { return adapter.NetworkOptions{} }
func (m *layerManager) AutoDetectInterface() bool              { return false }

// AutoRedirectOutputMarkFunc is installed on every socket this dialer creates, which makes it the honest place
// to count them: a counter outside the dialer would miss the sockets it creates for its own attempts.
func (m *layerManager) AutoRedirectOutputMarkFunc() control.Func {
	return func(network, address string, conn syscall.RawConn) error {
		m.counter.socketCreated(m.member, address)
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

func (o *layerOutbound) Type() string                                       { return "stub" }
func (o *layerOutbound) Tag() string                                        { return o.tag }
func (o *layerOutbound) Network() []string                                  { return []string{N.NetworkTCP} }
func (o *layerOutbound) Dependencies() []string                             { return nil }
func (o *layerOutbound) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }

func (o *layerOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	// The socket hook is the ONLY record: a member-level counter here sees just the address the group asked
	// for, and the recovery candidate is dialled inside the resolver, so counting here would miss it and
	// double-count the original.
	return o.attempt(ctx, network, destination)
}

func (o *layerOutbound) ListenPacket(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	return nil, nil
}

// layerRouter answers one sniffed domain with one address, which is what arms the recovery layer.
type layerRouter struct {
	adapter.DNSRouter
	domain string
	answer netip.Addr
	calls  atomic.Int32
}

func (r *layerRouter) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }
func (r *layerRouter) Close() error                                       { return nil }

func (r *layerRouter) Lookup(_ context.Context, domain string, _ adapter.DNSQueryOptions) ([]netip.Addr, error) {
	if domain != r.domain {
		return nil, E.New("no answer for ", domain)
	}
	r.calls.Add(1)
	return []netip.Addr{r.answer}, nil
}

func (r *layerRouter) ClearCache()   {}
func (r *layerRouter) ResetNetwork() {}

func containsAddress(addresses []netip.Addr, wanted netip.Addr) bool {
	for _, address := range addresses {
		if address == wanted {
			return true
		}
	}
	return false
}
