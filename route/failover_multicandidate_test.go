package route

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	dialer "github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// The multi-candidate flow and the failover capability, after the exemption was removed.
//
// # What the exemption claimed, and why it was wrong
//
// routeDialDecision used to strip the capability from any flow with more than one candidate address:
// "the connection manager dials each candidate through the SAME dialer, so a group that owned the
// dial would make a fresh choice per address, and one flow would have taken two". The first half was
// true, the conclusion was not - because the group never makes one selection per candidate:
//
//   - a member WITH the parallel surface receives the complete list and races/serialises the
//     addresses itself (LoadBalance.DialParallelNetwork; the route shim's context carrier reaches the
//     same call through dialMember);
//   - a member WITHOUT it is driven through the same dialer.DialSerialNetwork the connection manager
//     used to run, so the serial order and the error aggregation are unchanged.
//
// The selections a flow spends are therefore the primary attempt's and - only on a retryable
// failure - the single failover alternate's, independent of how many addresses the flow resolved to.
// Keeping the exemption meant a dual-stack flow silently lost the retry its configuration asked for.
//
// # Why these tests dial through dialer.DialSerialNetwork
//
// That is the line route's connection manager executes for a connected flow
// (route/conn.go:541), and it is what dispatches into the shim's parallel surface. Calling
// shim.DialContext instead would skip the dispatch the exemption used to prevent.

// routeParallelMember is a member with the richer parallel surface: it records the candidate list
// and the strategy the group forwards, so "the list survived the group" is an assertion rather than
// a comment.
type routeParallelMember struct {
	*routeRecordingOutbound

	access      sync.Mutex
	parallel    int
	lists       [][]netip.Addr
	strategies  []*C.NetworkStrategy
	parallelErr error
}

func newRouteParallelMember(tag string) *routeParallelMember {
	return &routeParallelMember{routeRecordingOutbound: newRouteRecordingOutbound(tag)}
}

func (o *routeParallelMember) DialParallelNetwork(_ context.Context, _ string, _ M.Socksaddr, addresses []netip.Addr, strategy *C.NetworkStrategy, _ []C.InterfaceType, _ []C.InterfaceType, _ time.Duration) (net.Conn, error) {
	o.access.Lock()
	o.parallel++
	o.lists = append(o.lists, append([]netip.Addr(nil), addresses...))
	o.strategies = append(o.strategies, strategy)
	err := o.parallelErr
	o.access.Unlock()
	if err != nil {
		return nil, err
	}
	return &routeStubConn{}, nil
}

// ListenSerialNetworkPacket is the other half of dialer.ParallelNetworkDialer. The interface is a
// PAIR: a member that forwards the connected candidate list but not the packet one does not satisfy
// it at all, which is why this double must declare both.
func (o *routeParallelMember) ListenSerialNetworkPacket(_ context.Context, destination M.Socksaddr, addresses []netip.Addr, _ *C.NetworkStrategy, _ []C.InterfaceType, _ []C.InterfaceType, _ time.Duration) (net.PacketConn, netip.Addr, error) {
	o.access.Lock()
	o.parallel++
	o.lists = append(o.lists, append([]netip.Addr(nil), addresses...))
	err := o.parallelErr
	o.access.Unlock()
	if err != nil {
		return nil, netip.Addr{}, err
	}
	return &routeRecordingPacketConn{}, destination.Addr, nil
}

func (o *routeParallelMember) parallelCalls() (int, [][]netip.Addr, []*C.NetworkStrategy) {
	o.access.Lock()
	defer o.access.Unlock()
	lists := make([][]netip.Addr, len(o.lists))
	copy(lists, o.lists)
	strategies := make([]*C.NetworkStrategy, len(o.strategies))
	copy(strategies, o.strategies)
	return o.parallel, lists, strategies
}

// routeSerialMember is a member WITHOUT the parallel surface - the shape of every proxy outbound.
// It records each destination it is asked to dial, in order, so a dropped candidate list is
// observable.
type routeSerialMember struct {
	*routeRecordingOutbound

	access       sync.Mutex
	destinations []netip.Addr
	dialErr      error
}

func newRouteSerialMember(tag string, dialErr error) *routeSerialMember {
	return &routeSerialMember{routeRecordingOutbound: newRouteRecordingOutbound(tag), dialErr: dialErr}
}

func (o *routeSerialMember) DialContext(_ context.Context, _ string, destination M.Socksaddr) (net.Conn, error) {
	o.access.Lock()
	o.destinations = append(o.destinations, destination.Addr)
	err := o.dialErr
	o.access.Unlock()
	if err != nil {
		return nil, err
	}
	return &routeStubConn{}, nil
}

func (o *routeSerialMember) dialedAddresses() []netip.Addr {
	o.access.Lock()
	defer o.access.Unlock()
	return append([]netip.Addr(nil), o.destinations...)
}

func multiCandidateMetadata() *adapter.InboundContext {
	metadata := routeFailoverMetadata()
	metadata.Destination = M.ParseSocksaddrHostPort("example.com", 443)
	metadata.DestinationAddresses = []netip.Addr{
		netip.MustParseAddr("93.184.216.34"),
		netip.MustParseAddr("2606:4700::1"),
	}
	return metadata
}

// dialAsConnectionManagerDoes runs the exact dispatch route's connected path runs: the candidate
// list is handed to dialer.DialSerialNetwork together with the dialer the route decision produced.
func dialAsConnectionManagerDoes(t *testing.T, shim N.Dialer, metadata *adapter.InboundContext, strategy *C.NetworkStrategy) (net.Conn, error) {
	t.Helper()
	return dialer.DialSerialNetwork(context.Background(), shim, N.NetworkTCP, metadata.Destination,
		metadata.DestinationAddresses, strategy, nil, nil, 0)
}

// TestFailoverMultiCandidateFlowKeepsOneAlternate is the acceptance assertion for the removed
// exemption: a multi-candidate flow through a failover group owns its dial, forwards the complete
// candidate list on BOTH attempts, and spends exactly one alternate.
func TestFailoverMultiCandidateFlowKeepsOneAlternate(t *testing.T) {
	primary := newRouteParallelMember("primary")
	primary.parallelErr = syscall.ENETUNREACH
	alternate := newRouteParallelMember("alternate")

	created, _ := newLoadBalanceRouteFixtureMembers(t, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
	}, primary, alternate)
	metadata := multiCandidateMetadata()
	strategy := C.NetworkStrategyFallback

	// The route decision: with the exemption gone, the group owns the dial for this flow.
	require.NotNil(t, routeDialOwner(created))
	chain, owner, err := routeDialDecision(created, metadata, N.NetworkTCP)
	require.NoError(t, err)
	require.NotNil(t, owner,
		"a multi-candidate flow must keep the failover capability it was configured with")
	require.Equal(t, "primary", chain[len(chain)-1].Tag(),
		"the preview names the primary attempt without committing it")
	require.Equal(t, uint64(0), loadBalanceCursor(t, created),
		"the preview must not spend the decision the group's own dial commits")

	shim := routeDialer(chain[len(chain)-1], owner, metadata)
	require.IsType(t, &failoverDialer{}, shim,
		"the connection manager must be given the shim, so the group owns both attempts")

	conn, err := dialAsConnectionManagerDoes(t, shim, metadata, &strategy)
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())

	primaryCalls, primaryLists, primaryStrategies := primary.parallelCalls()
	require.Equal(t, 1, primaryCalls,
		"the primary member must be dialled once, with the whole candidate list, not once per address")
	require.Equal(t, [][]netip.Addr{metadata.DestinationAddresses}, primaryLists,
		"the complete candidate list must reach the primary member")
	require.Equal(t, []*C.NetworkStrategy{&strategy}, primaryStrategies,
		"the interface strategy must reach the primary member")

	alternateCalls, alternateLists, alternateStrategies := alternate.parallelCalls()
	require.Equal(t, 1, alternateCalls,
		"a retryable path failure must spend exactly one alternate")
	require.Equal(t, [][]netip.Addr{metadata.DestinationAddresses}, alternateLists,
		"the alternate must receive the SAME candidate list, so it can dial every address too")
	require.Equal(t, []*C.NetworkStrategy{&strategy}, alternateStrategies)

	require.Zero(t, primary.dialCount(),
		"a member with the parallel surface must not be reached through the narrow DialContext")
	require.Zero(t, alternate.dialCount())

	// Two committed selections for the whole flow - primary and alternate - no matter that the flow
	// resolved to two addresses. This is the property the exemption existed to protect, kept by the
	// carrier instead of by removing the capability.
	require.Equal(t, uint64(2), loadBalanceCursor(t, created),
		"candidate addresses must not consume group selections; only the retry may")
}

// TestFailoverMultiCandidateSerialMemberTriesEveryCandidate is the no-regression half.
//
// Every proxy outbound is a member WITHOUT the parallel surface. Before the exemption was removed,
// the connection manager's own dialer.DialSerialNetwork loop tried the candidate addresses in order;
// the group's dial path must do the same, or a dual-stack flow through such a member would silently
// dial only its first address.
func TestFailoverMultiCandidateSerialMemberTriesEveryCandidate(t *testing.T) {
	primary := newRouteSerialMember("primary", syscall.ENETUNREACH)
	alternate := newRouteSerialMember("alternate", nil)

	created, _ := newLoadBalanceRouteFixtureMembers(t, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
	}, primary, alternate)
	metadata := multiCandidateMetadata()
	strategy := C.NetworkStrategyFallback

	chain, owner, err := routeDialDecision(created, metadata, N.NetworkTCP)
	require.NoError(t, err)
	require.NotNil(t, owner)
	shim := routeDialer(chain[len(chain)-1], owner, metadata)

	conn, err := dialAsConnectionManagerDoes(t, shim, metadata, &strategy)
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())

	require.Equal(t, metadata.DestinationAddresses, primary.dialedAddresses(),
		"a serial member must be asked for EVERY candidate, in the configured order - the group "+
			"replaced the connection manager's serial loop and must run the same one")
	require.Equal(t, metadata.DestinationAddresses[:1], alternate.dialedAddresses(),
		"the alternate is a serial member too: it stops at the first address that answers, exactly "+
			"as the connection manager's loop did")
	require.Equal(t, uint64(2), loadBalanceCursor(t, created),
		"one primary decision and one alternate decision, independent of the candidate count")
}
