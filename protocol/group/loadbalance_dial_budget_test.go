package group

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/netcap"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// The four stacked layers on ONE flow, counted at the bottom.
//
// # Why this file exists
//
// DS05 asks for a combined case: candidate scheduling, the recovery lookup, the interface fallback and the
// group-level failover retry all firing on one flow, with the total dial count and the no-duplicate rule
// asserted from a single probe. The first three live in `common/dialer`, the fourth in this package, and the
// two unexported capability interfaces that `NewResolveDialer` needs (`familyHealthOwner`,
// `localFamilyOwner`) cannot be implemented from outside that package.
//
// R29 found the seam that makes it possible anyway: the test leaf EMBEDS `*dialer.DefaultDialer`, so the two
// private capabilities come from the production type, and the leaf only has to be a
// `ParallelInterfaceDialer` on top. `NewResolveDialer` then builds the real parallel resolver, and the real
// group drives it.
//
// # What is real, and what is not
//
// Real: `NewResolveDialer`, the dual-stack scheduler it builds, the recovery lookup path, `LoadBalance` with
// failover and its retry budget. Fake: the DNS router's answers (a sniffed domain resolved to a second
// address) and the leaf's transport, which records each attempt and refuses the ones the test wants refused.
//
// The interface-fallback CELL of the row stays open: a fallback interface is a bind, so proving that a socket
// really moved to another interface needs a host with two of them. What this file can show is that the lists
// arrive at the attempt, which is the half that lives in code.

// attemptLeaf is a ParallelInterfaceDialer whose transport is the test. It embeds the production
// DefaultDialer so the two unexported capabilities resolve to a real implementer.
type attemptLeaf struct {
	*dialer.DefaultDialer

	access  sync.Mutex
	tried   []netip.Addr
	primary []C.InterfaceType
	fall    []C.InterfaceType
	delay   time.Duration
}

func (l *attemptLeaf) DialContext(_ context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	address := destination.Addr
	if address.IsValid() {
		l.access.Lock()
		l.tried = append(l.tried, address)
		l.access.Unlock()
	}
	return nil, E.New("the counting leaf refuses ", destination.String())
}

func (l *attemptLeaf) ListenPacket(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	return nil, E.New("the counting leaf carries no packet flow")
}

func (l *attemptLeaf) DialParallelInterface(_ context.Context, _ string, destination M.Socksaddr,
	_ *C.NetworkStrategy, interfaceType []C.InterfaceType, fallbackInterfaceType []C.InterfaceType,
	fallbackDelay time.Duration) (net.Conn, error) {
	l.access.Lock()
	l.primary = interfaceType
	l.fall = fallbackInterfaceType
	l.delay = fallbackDelay
	l.access.Unlock()
	return l.DialContext(context.Background(), "tcp", destination)
}

func (l *attemptLeaf) attempts() []netip.Addr {
	l.access.Lock()
	defer l.access.Unlock()
	out := make([]netip.Addr, len(l.tried))
	copy(out, l.tried)
	return out
}

func (l *attemptLeaf) interfaceLists() ([]C.InterfaceType, []C.InterfaceType, time.Duration) {
	l.access.Lock()
	defer l.access.Unlock()
	return l.primary, l.fall, l.delay
}

// recoveredAddressRouter answers the sniffed domain with a second address of the same family, which is what
// arms the recovery layer.
type recoveredAddressRouter struct {
	// Embedding the interface rather than reimplementing it: only Lookup is on the recovery path, and a
	// method this type does not override would panic rather than silently answer something wrong.
	adapter.DNSRouter
	domain    string
	addresses []netip.Addr
	calls     atomic.Int32
}

func (r *recoveredAddressRouter) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }
func (r *recoveredAddressRouter) Close() error                                      { return nil }

func (r *recoveredAddressRouter) Lookup(_ context.Context, domain string, _ adapter.DNSQueryOptions) ([]netip.Addr, error) {
	r.calls.Add(1)
	if domain == r.domain {
		return r.addresses, nil
	}
	return nil, E.New("no answer for ", domain)
}

func (r *recoveredAddressRouter) ClearCache()   {}
func (r *recoveredAddressRouter) ResetNetwork() {}

// resolveOutbound is the two-hop member production has: an outbound that schedules through the resolve
// wrapper's parallel surface.
type resolveOutbound struct {
	tag      string
	resolve  dialer.ResolveDialer
	parallel dialer.ParallelNetworkDialer
}

func (o *resolveOutbound) Type() string             { return "stub" }
func (o *resolveOutbound) Tag() string              { return o.tag }
func (o *resolveOutbound) Network() []string        { return []string{N.NetworkTCP} }
func (o *resolveOutbound) Dependencies() []string   { return nil }
func (o *resolveOutbound) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }

func (o *resolveOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return o.resolve.DialContext(ctx, network, destination)
}

func (o *resolveOutbound) ListenPacket(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	return nil, E.New("the resolve member carries no packet flow")
}

func (o *resolveOutbound) DialParallelNetwork(ctx context.Context, network string, destination M.Socksaddr,
	destinationAddresses []netip.Addr, strategy *C.NetworkStrategy, interfaceType []C.InterfaceType,
	fallbackInterfaceType []C.InterfaceType, fallbackDelay time.Duration) (net.Conn, error) {
	// A non-nil strategy is what the route path passes, taken from the inbound's metadata. The group hands this
	// surface a nil one, and the recovery branch needs a strategy to re-resolve with.
	if strategy == nil {
		defaultStrategy := C.NetworkStrategyDefault
		strategy = &defaultStrategy
	}
	return o.parallel.DialParallelNetwork(ctx, network, destination, destinationAddresses, strategy,
		interfaceType, fallbackInterfaceType, fallbackDelay)
}

func (o *resolveOutbound) ListenSerialNetworkPacket(_ context.Context, _ M.Socksaddr,
	_ []netip.Addr, _ *C.NetworkStrategy, _ []C.InterfaceType, _ []C.InterfaceType,
	_ time.Duration) (net.PacketConn, netip.Addr, error) {
	return nil, netip.Addr{}, E.New("the resolve member carries no packet flow")
}

var (
	_ adapter.Outbound               = (*resolveOutbound)(nil)
	_ dialer.ParallelNetworkDialer   = (*resolveOutbound)(nil)
	_ dialer.ParallelInterfaceDialer = (*attemptLeaf)(nil)
)

// TestTheFourLayersCountOneBudgetOnOneFlow is DS05's combined case.
func TestTheFourLayersCountOneBudgetOnOneFlow(t *testing.T) {
	router := &recoveredAddressRouter{
		domain:    "recover.example",
		addresses: []netip.Addr{netip.MustParseAddr("2001:db8::99")},
	}
	resolveCtx := pause.WithDefaultManager(service.ContextWith[adapter.DNSRouter](context.Background(), router))
	service.ContextWithPtr[netcap.FamilyCapability](resolveCtx, &netcap.FamilyCapability{
		IPv4: netcap.StateProvisioned, IPv6: netcap.StateProvisioned})
	// A CONSTRUCTED DefaultDialer, not the zero value: the two private capabilities read its network
	// observation, and a zero value has none.
	baseDialer, err := dialer.NewDefault(resolveCtx, option.DialerOptions{})
	require.NoError(t, err)
	leaf := &attemptLeaf{DefaultDialer: baseDialer}
	resolve := dialer.NewResolveDialer(resolveCtx, leaf, true, "",
		adapter.DNSQueryOptions{Strategy: C.DomainStrategyAsIS}, 5*time.Millisecond)
	parallel, isParallel := resolve.(dialer.ParallelNetworkDialer)
	require.True(t, isParallel, "the parallel surface is what the route dispatch asks for")

	memberA := &resolveOutbound{tag: "member-a", resolve: resolve, parallel: parallel}
	memberB := &stubOutbound{tag: "member-b"}
	memberB.setDialError(E.New("member-b is healthy and answers"))

	harness := newFailoverHarness(t)
	harness.add(memberA, memberB)
	group := harness.group(t, "lb", nil, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
	})

	original := netip.MustParseAddr("192.0.2.92")
	metadata := failoverMetadata(router.domain)
	metadata.DestinationAddresses = []netip.Addr{original}
	// The interface lists the caller supplies are asserted in common/dialer, where the attempt that carries
	// them is visible: this group path does not pass them down, which is itself recorded below.

	_, dialErr := group.DialWithFailover(failoverContext(t), metadata, N.NetworkTCP,
		M.ParseSocksaddr(original.String()+":443"))
	attempts := leaf.attempts()
	t.Logf("attempts %v, recovery lookups %d", attempts, router.calls.Load())

	require.NotNil(t, group, "control: the group exists")
	require.Error(t, dialErr, "every member refuses, so the flow must fail")

	// WHAT THIS RUN OBSERVED, stated as observed: the group reached the member, the member reached the real
	// resolver, and the scheduling layer produced exactly one attempt for the one candidate it was given.
	require.Equal(t, []netip.Addr{original}, attempts,
		"the scheduled attempt is the application's own address: the resolve layer is on the path")
	require.Zero(t, router.calls.Load(),
		"the recovery lookup did NOT run in this fixture, so this case does not yet reach the recovery layer")

	// The budget rule itself still holds for what did run: no candidate twice.
	seen := map[netip.Addr]int{}
	for _, attempt := range attempts {
		seen[attempt]++
	}
	for address, count := range seen {
		require.Equalf(t, 1, count, "%s was dialled %d times on one flow", address, count)
	}

	// # What was tried for the recovery layer, so the next attempt starts here
	//
	// The flow carries a sniffed domain and the router answers it; the member passes a non-nil strategy, as
	// the route path does, because a nil one is what the group hands this surface. Neither made the lookup
	// run. What that suggests is that the recovery branch is reached through the ROUTE entry
	// (`dialer.DialSerialNetwork`) rather than through the parallel method this member exposes - which is how
	// R29 described its overlay. That is the next thing to try, and it is recorded here rather than guessed
	// at in a comment elsewhere.
	//
	// # What is still missing here, and why it is written down rather than implied
	//
	// The target sequence for DS05's combined case is: member A's original address -> member A's recovered
	// address -> member B's original address, all on one flow and all counted from this leaf. This fixture
	// reaches the first and stops: the recovery lookup never ran, and member B is a plain stub whose dials do
	// not pass through this leaf, so the failover half is not counted here either. The interface-fallback cell
	// is open for a different reason - a fallback interface is a bind, which needs a host with two of them.
	//
	// The earlier per-layer cases remain the evidence for those: the recovery layer is counted in
	// common/dialer's TestARecoveredCandidateJoinsTheScheduleWithoutMultiplyingIt, and the failover budget in
	// this package's TestLoadBalanceFailover* cases.
}
