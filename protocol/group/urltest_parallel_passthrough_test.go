package group

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	dialer "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// The URL-test group's half of the parallel-dial contract.
//
// # Why this file exists
//
// parallel_passthrough_test.go pins the SELECTOR forwarding the candidate list; parallel_dispatch_test.go
// pins that the route-side DialSerialNetwork reaches a group's ParallelNetworkDialer surface at all.
// Neither names the URL-test group, so URLTest.DialParallelNetwork / ListenSerialNetworkPacket
// (urltest.go:781, :806) could forward the wrong arguments, or not be reached by the route dispatch,
// with the whole suite still green. The ledger row g11-dsrt/DS02 is exactly that missing case.
//
// # What these tests are not
//
// They are not the admission-timeout entry (that is the historical P1 "DS-02" in
// loadbalance_failover.go); this row is about a dual-stack candidate list reaching the member the
// group selected. The distinction matters: the two debts share a label and nothing else.

// urlTestFixture builds a URL-test group through the PRODUCTION constructor and Start, so the
// forwarding assertions run against the same wrapper the route path dispatches into rather than
// against a group assembled by hand.
func urlTestFixture(t *testing.T, manager adapter.OutboundManager, tag string, members ...string) *URLTest {
	t.Helper()
	ctx := pause.WithDefaultManager(service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage()))
	ctx = urltest.ContextWithCoordinator(ctx, urltest.NewCoordinator(10))
	ctx = service.ContextWith[adapter.OutboundManager](ctx, manager)
	created, err := NewURLTest(ctx, nil, log.NewNOPFactory().NewLogger(tag), tag,
		option.URLTestOutboundOptions{
			Outbounds: members,
			URL:       "https://probe.example/generate_204",
		})
	require.NoError(t, err)
	urlTest := created.(*URLTest)
	// Start (not PostStart): the group is built and published, and no ticker runs. A background
	// measuring round would dial the members on its own and make the call counts below ambiguous.
	require.NoError(t, urlTest.Start(adapter.StartStateStart, &adapter.Scope{}))
	return urlTest
}

// TestURLTestForwardsTheCandidateListThroughNestedGroups is the Selector test's URL-test twin: the
// outer URL-test group selects the inner one once, and the inner one forwards the complete list and
// the strategy to the real parallel leaf. A group that answered on its narrow DialContext would
// serialize the candidates, and a group that selected per candidate would call the leaf more than
// once.
func TestURLTestForwardsTheCandidateListThroughNestedGroups(t *testing.T) {
	leaf := &parallelLeaf{tag: "leaf"}
	manager := &taggedOutboundManager{byTag: map[string]adapter.Outbound{"leaf": leaf}}

	inner := urlTestFixture(t, manager, "inner", "leaf")
	manager.byTag["inner"] = inner
	outer := urlTestFixture(t, manager, "outer", "inner")

	addresses := []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("192.0.2.1")}
	strategy := constant.NetworkStrategyFallback
	conn, err := outer.DialParallelNetwork(context.Background(), N.NetworkTCP,
		M.ParseSocksaddrHostPort("example.com", 443), addresses, &strategy, nil, nil, 0)
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Equal(t, int32(1), leaf.calls.Load(),
		"one flow through two URL-test groups must make exactly one leaf call; a per-candidate "+
			"selection would make one per address")
	require.Equal(t, addresses, leaf.addresses,
		"the full candidate list must survive both group boundaries")
	require.Equal(t, &strategy, leaf.strategy,
		"the interface strategy must survive both group boundaries")

	packetConn, resolvedAddress, err := outer.ListenSerialNetworkPacket(context.Background(),
		M.ParseSocksaddrHostPort("example.com", 443), addresses, &strategy, nil, nil, 0)
	require.NoError(t, err)
	require.NotNil(t, packetConn)
	require.Equal(t, addresses[0], resolvedAddress,
		"the member's resolved address must be returned unchanged")
	require.Equal(t, int32(2), leaf.calls.Load(),
		"the UDP path must also reach the parallel leaf exactly once")
	require.Equal(t, addresses, leaf.addresses)
	require.Equal(t, &strategy, leaf.strategy)
}

// TestRouteSerialDialReachesTheURLTestGroupsParallelSurface is the dispatch half.
//
// The production call site is common/dialer.DialSerialNetwork: route hands it the outbound and the
// candidate list, and it dispatches on ParallelNetworkDialer. Testing URLTest.DialParallelNetwork
// directly would pass even if that method were unreachable from the route call - the pre-existing
// Selector test had exactly that blind spot, which parallel_dispatch_test.go was written to close.
// This is the same assertion for the URL-test group, on both the TCP and the UDP dispatch.
func TestRouteSerialDialReachesTheURLTestGroupsParallelSurface(t *testing.T) {
	leaf := &parallelLeaf{tag: "leaf"}
	manager := &taggedOutboundManager{byTag: map[string]adapter.Outbound{"leaf": leaf}}
	urlTest := urlTestFixture(t, manager, "auto", "leaf")

	addresses := []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("192.0.2.1")}
	strategy := constant.NetworkStrategyFallback
	conn, err := dialer.DialSerialNetwork(context.Background(), urlTest, N.NetworkTCP,
		M.ParseSocksaddrHostPort("example.com", 443), addresses, &strategy, nil, nil, 0)
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Equal(t, int32(1), leaf.calls.Load(),
		"the route dispatch must reach the URL-test group's parallel surface; a group that answers "+
			"on its own DialContext serializes the candidates and never calls the leaf's parallel method")
	require.Equal(t, addresses, leaf.addresses,
		"the complete candidate list must survive the route dispatch")
	require.Equal(t, &strategy, leaf.strategy, "the strategy must survive the route dispatch")

	packetConn, resolvedAddress, err := dialer.ListenSerialNetworkPacket(context.Background(), urlTest,
		M.ParseSocksaddrHostPort("example.com", 443), addresses, &strategy, nil, nil, 0)
	require.NoError(t, err)
	require.NotNil(t, packetConn)
	require.Equal(t, addresses[0], resolvedAddress)
	require.Equal(t, int32(2), leaf.calls.Load(),
		"the packet dispatch must reach the same surface exactly once")
}
