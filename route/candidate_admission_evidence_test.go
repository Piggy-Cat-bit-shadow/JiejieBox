package route

// Round-07 review P1-3: the three ways the F-2 arbitration could still be wrong.
//
//   (a) the candidate lost the target NAME, because an explicit FQDN lives in Destination.Fqdn and
//       FakeIP recovery leaves Domain empty on purpose - so a domain rule stopped applying to its own
//       candidates and a legitimate candidate fell through to the default outbound;
//   (b) the candidate inherited the FLOW's ip_version, so an `ip_version: 4` rule could decide an
//       IPv6 candidate of a dual-stack name;
//   (c) the TUN FakeIP pre-match forward handed a candidate to a FlowOutbound without any
//       judgement, so a refused address still reached a flow through that path.
//
// Each test states one of them as a differential, and each has a negative control in
// `evidence/NEG-F2-p1-three-cases.log`: removing the fix turns exactly that test red.

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// f2IPv4RouteRule sends IPv4 destinations to the given outbound.
func f2IPv4RouteRule(t *testing.T, outbound string) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			IPVersion: 4,
		},
		RuleAction: option.RuleAction{
			Action:       "route",
			RouteOptions: option.RouteActionOptions{Outbound: outbound},
		},
	})
	require.NoError(t, err)
	return rule
}

// TestF2ACandidateKeepsTheTargetNameWhenOnlyTheDestinationCarriesIt is (a).
func TestF2ACandidateKeepsTheTargetNameWhenOnlyTheDestinationCarriesIt(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{netip.MustParseAddr(f2Permitted)}}
	outbound := &f2Outbound{tag: "proxy"}
	defaultOutbound := &f2Outbound{tag: "direct"}
	router := f2Router(t, resolver, outbound, f2ResolveRule(t, false), f2RouteRule(t, "proxy"))
	router.outbound = &stubOutboundManager{
		byTag: map[string]adapter.Outbound{"proxy": outbound, "direct": defaultOutbound},
		def:   defaultOutbound,
	}

	metadata := f2Metadata(N.NetworkTCP)
	metadata.Domain = "" // the name is ONLY in the destination, as a FakeIP recovery leaves it
	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, metadata)

	require.NoError(t, roundTripErr,
		"a candidate of a name routed to proxy must not be refused just because the name lives in "+
			"Destination.Fqdn rather than Domain")
	handed := outbound.only(t)
	require.Equal(t, []netip.Addr{netip.MustParseAddr(f2Permitted)}, handed.DestinationAddresses)
	require.Equal(t, "proxy", handed.RouteOutbound)
}

// TestF2ACandidateIsJudgedInItsOwnAddressFamily is (b).
//
// The flow is an IPv4 flow (IPVersion 4, which is what the item reads first) and its outbound is
// chosen by the ip_version:4 rule. The name is dual-stack. The IPv4 candidate must be kept - and
// the IPv6 one must NOT be, because carrying the flow's family over makes the item answer "4" for
// an IPv6 address, which then matches the very rule that routes it.
func TestF2ACandidateIsJudgedInItsOwnAddressFamily(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{
		netip.MustParseAddr("198.51.100.7"),
		netip.MustParseAddr("2001:db8::7"),
	}}
	proxy4 := &f2Outbound{tag: "proxy4"}
	defaultOutbound := &f2Outbound{tag: "v6out"}
	router := f2Router(t, resolver, defaultOutbound, f2ResolveRule(t, false), f2IPv4RouteRule(t, "proxy4"))
	router.outbound = &stubOutboundManager{
		byTag: map[string]adapter.Outbound{"proxy4": proxy4, "v6out": defaultOutbound},
		def:   defaultOutbound,
	}

	metadata := f2Metadata(N.NetworkTCP)
	metadata.IPVersion = 4 // the flow itself is an IPv4 flow
	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, metadata)

	require.NoError(t, roundTripErr, "the permitted candidate keeps the flow alive")
	handed := proxy4.only(t)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.7")}, handed.DestinationAddresses,
		"the IPv6 candidate must be judged as IPv6. Inheriting the flow's ip_version makes the "+
			"ip_version rule answer 4 for an IPv6 address, so the candidate is routed to an outbound "+
			"this flow selected for the OTHER family and is dialled as if it belonged there")
}

// TestF2TheFakeIPPreMatchForwardIsJudgedToo is (c).
func TestF2TheFakeIPPreMatchForwardIsJudgedToo(t *testing.T) {
	router := f2Router(t, &f2Resolver{}, &f2Outbound{tag: "proxy"},
		f2RejectAddresses(t),
		f2RouteRule(t, "proxy"),
	)
	metadata := f2Metadata(N.NetworkUDP)
	metadata.FakeIP = true
	metadata.Destination = M.Socksaddr{Fqdn: f2TargetName, Port: 443}
	metadata.DestinationAddresses = []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}

	kept := router.permittingFakeIPCandidates(&metadata, "proxy")
	require.Equal(t, []netip.Addr{netip.MustParseAddr(f2Permitted)}, kept,
		"the pre-match forward may only choose a candidate the policy allows this flow to use")

	metadata.DestinationAddresses = []netip.Addr{netip.MustParseAddr(f2Rejected)}
	require.Empty(t, router.permittingFakeIPCandidates(&metadata, "proxy"),
		"and it must have nothing to forward when every candidate is refused, so the caller refuses "+
			"the flow instead of using an unjudged address")

	// The control: with the address rules absent, every candidate survives - so the filter is the
	// rule's doing and not a blanket removal.
	openRouter := f2Router(t, &f2Resolver{}, &f2Outbound{tag: "proxy"}, f2RouteRule(t, "proxy"))
	metadata.DestinationAddresses = []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}
	require.Len(t, openRouter.permittingFakeIPCandidates(&metadata, "proxy"), 2,
		"with no rule describing either address, both candidates stay")
}

// TestF2ThePreMatchForwardUsesTheRuleTagNotTheLeafTag is the second pass's F-2 regression.
//
// A flow routed to an outbound GROUP is decided by the group's tag. The pre-match forward judged the
// candidate with the LEAF's tag instead (the member the chain resolved to, e.g. a WireGuard
// endpoint), so the candidate's rule answer - the group's tag - never matched, every legitimate
// candidate was refused, and a working FakeIP flow became PreMatchReject.
//
// The judge's only input for "this flow's outbound" is the tag, so the differential is stated on it:
// the same candidates with the group's tag must survive, and with the leaf's tag they must not.
func TestF2ThePreMatchForwardUsesTheRuleTagNotTheLeafTag(t *testing.T) {
	const (
		groupTag = "vpn"
		leafTag  = "wg"
	)
	router := f2Router(t, &f2Resolver{}, &f2Outbound{tag: groupTag},
		f2RejectAddresses(t),
		f2RouteRule(t, groupTag),
	)
	metadata := f2Metadata(N.NetworkUDP)
	metadata.FakeIP = true
	metadata.Destination = M.Socksaddr{Fqdn: f2TargetName, Port: 443}
	metadata.DestinationAddresses = []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}

	withRuleTag := router.permittingFakeIPCandidates(&metadata, groupTag)
	require.Equal(t, []netip.Addr{netip.MustParseAddr(f2Permitted)}, withRuleTag,
		"judged with the tag the rules named, the legitimate candidate of the group survives")

	withLeafTag := router.permittingFakeIPCandidates(&metadata, leafTag)
	require.Empty(t, withLeafTag,
		"which is exactly why the leaf tag must not be used: it does not match the rule's answer, so "+
			"every candidate is refused and a working flow becomes PreMatchReject")
}

// TestF2ACandidateWhoseRulesRewriteTheDestinationIsJudgedAfterTheRewrite is D10-70.
//
// matchRule applies each matched rule's route options (override_address / override_port) BEFORE it
// decides whether that rule ends the walk, so a NON-deciding action - here a bare `route_options`
// rule - can rewrite the destination the later rules are evaluated against. decidingAction skipped
// that step while claiming in its comment to step over rules "exactly as matchRule does", so the
// candidate walk could diverge from the flow's own walk - and the divergence was fail-OPEN: a
// candidate the policy would have rewritten into a refused range was kept and dialled.
//
// The rule matches an IP DESTINATION, which is exactly what a candidate is and what the original
// flow (a name) is not, so the rewrite happens only on the candidate side.
func TestF2ACandidateWhoseRulesRewriteTheDestinationIsJudgedAfterTheRewrite(t *testing.T) {
	rewrite := differentialRule("route_options: rewrite every IP destination into the refused range",
		func(metadata *adapter.InboundContext) bool { return metadata.Destination.IsIP() },
		&R.RuleActionRouteOptions{OverrideAddress: M.ParseSocksaddr(f2Rejected)},
	)
	resolver := &f2Resolver{addresses: []netip.Addr{netip.MustParseAddr(f2Permitted)}}
	outbound := &f2Outbound{tag: "proxy"}
	router := f2Router(t, resolver, outbound,
		rewrite,
		f2RejectAddresses(t),
		f2ResolveRule(t, false),
		f2RouteRule(t, "proxy"),
	)

	metadata := f2Metadata(N.NetworkTCP)
	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, metadata)

	require.Error(t, roundTripErr,
		"the rule rewrites every IP destination into the refused range, so after the rewrite the "+
			"candidate is refused and there is nothing this flow may dial")
	require.ErrorIs(t, roundTripErr, errDialCandidateRefused)
	require.Zero(t, outbound.receivedCount(),
		"and the outbound must never be entered: without the rewrite the candidate looked permitted")
}
