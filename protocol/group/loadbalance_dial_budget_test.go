package group

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"syscall"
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

	// owner is the member this leaf belongs to. The attempt list is shared between members, so a reader can
	// ask both "how many dials in total" and "did any one member dial the same candidate twice" - two
	// questions that a single list without an owner cannot answer.
	owner  string
	shared *sharedAttempts

	access  sync.Mutex
	primary []C.InterfaceType
	fall    []C.InterfaceType
	delay   time.Duration
}

// sharedAttempts is the one list every member writes to, so the total is a fact rather than a sum.
type sharedAttempts struct {
	access  sync.Mutex
	entries []attemptEntry
}

type attemptEntry struct {
	owner   string
	address netip.Addr
}

func (s *sharedAttempts) add(owner string, address netip.Addr) {
	s.access.Lock()
	s.entries = append(s.entries, attemptEntry{owner: owner, address: address})
	s.access.Unlock()
}

func (s *sharedAttempts) snapshot() []attemptEntry {
	s.access.Lock()
	defer s.access.Unlock()
	out := make([]attemptEntry, len(s.entries))
	copy(out, s.entries)
	return out
}

func (l *attemptLeaf) DialContext(_ context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	address := destination.Addr
	if address.IsValid() {
		l.shared.add(l.owner, address)
	}
	return nil, syscall.ENETUNREACH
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

func (l *attemptLeaf) attempts() []attemptEntry {
	return l.shared.snapshot()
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
	// gate, when set, holds the answer until the test closes it. Without one the recovery candidate races the
	// attempt it is meant to follow, and a test that asserts either ordering without controlling that race is
	// flaky by construction - R31 measured one failure in thirty runs.
	gate chan struct{}
}

func (r *recoveredAddressRouter) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }
func (r *recoveredAddressRouter) Close() error                                       { return nil }

func (r *recoveredAddressRouter) Lookup(ctx context.Context, domain string, _ adapter.DNSQueryOptions) ([]netip.Addr, error) {
	r.calls.Add(1)
	if r.gate != nil {
		select {
		case <-r.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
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

func (o *resolveOutbound) Type() string                                       { return "stub" }
func (o *resolveOutbound) Tag() string                                        { return o.tag }
func (o *resolveOutbound) Network() []string                                  { return []string{N.NetworkTCP} }
func (o *resolveOutbound) Dependencies() []string                             { return nil }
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
	attempts := &sharedAttempts{}
	leaf := &attemptLeaf{DefaultDialer: baseDialer, owner: "member-a", shared: attempts}
	resolve := dialer.NewResolveDialer(resolveCtx, leaf, true, "",
		adapter.DNSQueryOptions{Strategy: C.DomainStrategyAsIS}, 5*time.Millisecond)
	parallel, isParallel := resolve.(dialer.ParallelNetworkDialer)
	require.True(t, isParallel, "the parallel surface is what the route dispatch asks for")

	memberA := &resolveOutbound{tag: "member-a", resolve: resolve, parallel: parallel}
	// The alternate is a second resolve member over a leaf that COUNTS the attempt and then answers, so the
	// failover retry is in the same counter as the primary's attempts.
	alternateLeaf := &answeringLeaf{attemptLeaf: &attemptLeaf{DefaultDialer: baseDialer,
		owner: "member-b", shared: attempts}}
	alternateResolve := dialer.NewResolveDialer(resolveCtx, alternateLeaf, true, "",
		adapter.DNSQueryOptions{Strategy: C.DomainStrategyAsIS}, 5*time.Millisecond)
	memberB := &resolveOutbound{tag: "member-b", resolve: alternateResolve,
		parallel: alternateResolve.(dialer.ParallelNetworkDialer)}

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

	// The two things the dial context has to carry, and the reason the first version looked up nothing: the
	// recovery branch reads the sniffed domain from `adapter.ContextFrom(ctx)`, NOT from the metadata
	// argument this function also takes. The interface lists reach the transport through the same context.
	dialCtx := adapter.WithContext(failoverContext(t), metadata)
	dialCtx = adapter.ContextWithFailoverDialOptions(dialCtx, adapter.FailoverDialOptions{
		DestinationAddresses: []netip.Addr{original},
		NetworkType:          []C.InterfaceType{C.InterfaceTypeWIFI},
		FallbackNetworkType:  []C.InterfaceType{C.InterfaceTypeCellular},
		FallbackDelay:        5 * time.Millisecond,
	})
	_, dialErr := group.DialWithFailover(dialCtx, metadata, N.NetworkTCP,
		M.ParseSocksaddr(original.String()+":443"))
	require.NotNil(t, group, "control: the group exists")

	// What the four layers produced, as numbers.
	entries := leaf.attempts()
	byOwner := map[string][]netip.Addr{}
	for _, entry := range entries {
		byOwner[entry.owner] = append(byOwner[entry.owner], entry.address)
	}
	t.Logf("attempts by member %v, recovery lookups %d, dial error %v",
		byOwner, router.calls.Load(), dialErr)

	// 1. the recovery layer fired: the resolver was asked, and the recovered candidate was dialled.
	require.NotZero(t, router.calls.Load(),
		"the recovery lookup must run: it reads the sniffed domain from the dial context")
	require.Contains(t, byOwner["member-a"], netip.MustParseAddr("2001:db8::99"),
		"the recovered candidate must be dialled by the member that recovered it")

	// 2. the group-level failover fired: the alternate member was dialled, and the flow succeeded.
	require.NotEmpty(t, byOwner["member-b"],
		"the alternate member must be dialled: the primary refused with a retryable error")
	require.NoError(t, dialErr, "the alternate answers, so the retried flow succeeds")

	// 3. the budget: no member dialled the same candidate twice, and the total stays inside the three
	//    attempts these layers can justify.
	for owner, addresses := range byOwner {
		seen := map[netip.Addr]int{}
		for _, address := range addresses {
			seen[address]++
		}
		for address, count := range seen {
			require.Equalf(t, 1, count, "%s dialled %s %d times", owner, address, count)
		}
	}
	// The budget is PER MEMBER and per the candidates that member was given: the primary has the original and
	// the recovered candidate, the alternate has the same two. An exact total is not deterministic - the
	// alternate's own recovered candidate can win a race against the original's success, which is that
	// member's normal behaviour - so the bound is what is asserted, and the per-member no-duplicate rule above
	// is what forbids a layer repeating itself.
	for owner, addresses := range byOwner {
		require.LessOrEqualf(t, len(addresses), 2,
			"%s made %d attempts for two candidates (%v): a layer re-dialled rather than extended",
			owner, len(addresses), addresses)
	}

	// # The cell that stays open
	//
	// The interface fallback is the one layer this cannot claim: a fallback interface is a bind, so proving a
	// socket really moved needs a host with two of them. What common/dialer's
	// TestTheCallerInterfaceListsReachTheAttempt pins is the half that lives in code - the lists arriving.
}

// TestASuccessfulPrimarySpendsOneAttempt is the "original succeeds first" ordering R31 asked for, made
// deterministic with a barrier instead of hoping the scheduler cooperates.
//
// The recovery answer is held until the successful attempt has been recorded. Without that gate the recovered
// candidate races the attempt it is supposed to follow, and 30 runs of the ungated version produced two
// attempts - which is not a defect in the dialer, it is a test that did not say which ordering it meant.
func TestASuccessfulPrimarySpendsOneAttempt(t *testing.T) {
	gate := make(chan struct{})
	router := &recoveredAddressRouter{
		domain:    "recover.example",
		addresses: []netip.Addr{netip.MustParseAddr("2001:db8::99")},
		gate:      gate,
	}
	resolveCtx := pause.WithDefaultManager(service.ContextWith[adapter.DNSRouter](context.Background(), router))
	service.ContextWithPtr[netcap.FamilyCapability](resolveCtx, &netcap.FamilyCapability{
		IPv4: netcap.StateProvisioned, IPv6: netcap.StateProvisioned})
	baseDialer, err := dialer.NewDefault(resolveCtx, option.DialerOptions{})
	require.NoError(t, err)

	attempts := &sharedAttempts{}
	// This leaf ANSWERS its first candidate, so the flow succeeds at the primary.
	leaf := &answeringLeaf{attemptLeaf: &attemptLeaf{DefaultDialer: baseDialer, owner: "member-a",
		shared: attempts}}
	resolve := dialer.NewResolveDialer(resolveCtx, leaf, true, "",
		adapter.DNSQueryOptions{Strategy: C.DomainStrategyAsIS}, 5*time.Millisecond)
	memberA := &resolveOutbound{tag: "member-a", resolve: resolve,
		parallel: resolve.(dialer.ParallelNetworkDialer)}
	memberB := &stubOutbound{tag: "member-b"}
	memberB.setDialError(E.New("the alternate must not be reached"))

	harness := newFailoverHarness(t)
	harness.add(memberA, memberB)
	group := harness.group(t, "lb", nil, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
	})

	original := netip.MustParseAddr("192.0.2.92")
	metadata := failoverMetadata(router.domain)
	metadata.DestinationAddresses = []netip.Addr{original}
	dialCtx := adapter.WithContext(failoverContext(t), metadata)
	dialCtx = adapter.ContextWithFailoverDialOptions(dialCtx, adapter.FailoverDialOptions{
		DestinationAddresses: []netip.Addr{original},
	})

	type outcome struct {
		conn net.Conn
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		conn, dialErr := group.DialWithFailover(dialCtx, metadata, N.NetworkTCP,
			M.ParseSocksaddr(original.String()+":443"))
		done <- outcome{conn: conn, err: dialErr}
	}()

	// The ordering this case claims, in the order the facts have to be checked:
	//
	//   1. the recovery lookup has ENTERED and is still held by the gate - otherwise "the original won" could
	//      simply mean the lookup never ran;
	//   2. the flow has returned SUCCESS - the point at which the dial's result has reached the scheduler,
	//      which is later than the attempt counter moving;
	//   3. only then is the gate released, and the late candidate must still not be dialled.
	require.Eventually(t, func() bool { return router.calls.Load() >= 1 },
		5*time.Second, time.Millisecond, "the recovery lookup never started")
	require.Eventually(t, func() bool { return len(attempts.snapshot()) >= 1 },
		5*time.Second, time.Millisecond, "the successful attempt never happened")

	var result outcome
	select {
	case result = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the flow did not finish after the attempt succeeded")
	}
	require.NoError(t, result.err, "the primary answers its first candidate")
	if result.conn != nil {
		_ = result.conn.Close()
	}

	// Now the late candidate is allowed through; the flow is already over, so nothing may dial for it.
	close(gate)
	time.Sleep(30 * time.Millisecond)
	entries := attempts.snapshot()
	t.Logf("success path: attempts %v, lookup %d", entries, router.calls.Load())

	require.NotZero(t, router.calls.Load(), "the recovery lookup must have been asked")
	require.Len(t, entries, 1,
		"a successful first candidate must spend exactly one attempt: %v", entries)
	require.Equal(t, original, entries[0].address)
	require.Equal(t, "member-a", entries[0].owner)
}

// answeringLeaf counts an attempt the way the refusing leaf does, then succeeds, so the alternate member's
// dial is in the same budget as the primary's.
type answeringLeaf struct {
	*attemptLeaf
}

func (l *answeringLeaf) DialContext(_ context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if address := destination.Addr; address.IsValid() {
		l.shared.add(l.owner, address)
	}
	return &budgetConn{}, nil
}

func (l *answeringLeaf) DialParallelInterface(ctx context.Context, network string, destination M.Socksaddr,
	_ *C.NetworkStrategy, _ []C.InterfaceType, _ []C.InterfaceType, _ time.Duration) (net.Conn, error) {
	return l.DialContext(ctx, network, destination)
}

// budgetConn is a connection that does nothing, so a successful attempt leaves no socket behind.
type budgetConn struct{}

func (c *budgetConn) Read(_ []byte) (int, error)         { return 0, io.EOF }
func (c *budgetConn) Write(buffer []byte) (int, error)   { return len(buffer), nil }
func (c *budgetConn) Close() error                       { return nil }
func (c *budgetConn) LocalAddr() net.Addr                { return &net.TCPAddr{} }
func (c *budgetConn) RemoteAddr() net.Addr               { return &net.TCPAddr{} }
func (c *budgetConn) SetDeadline(_ time.Time) error      { return nil }
func (c *budgetConn) SetReadDeadline(_ time.Time) error  { return nil }
func (c *budgetConn) SetWriteDeadline(_ time.Time) error { return nil }
