package tun

// R78 / da4910823 at the entry that actually decides a flow: JudgeFlow.
//
// `route_set_family_test.go` pins the split on routeSetBypass itself. This file asks the same
// question through the judgement the platform redirect and the TUN inbound call, and adds the two
// things that file cannot reach:
//
//   - a DYNAMIC update: the include list is republished by the rule-set callback
//     (updateRouteAddressSet), which is how a reload reaches the judgement;
//   - the precedence around it: DNS hijack and the FakeIP guard run BEFORE the route sets, so a
//     family mix-up must not be able to turn either of them into a bypass.
//
// The case that separates "judged by the destination's family" from "any include set exists, so
// every address must be inside one": a configuration whose only route set is IPv4. Under the flat
// list every IPv6 destination was outside the include and was Bypassed, so the platform's whole
// IPv6 routing table was dropped by a configuration that never mentioned IPv6.

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	tun "github.com/sagernet/sing-tun"

	"github.com/stretchr/testify/require"
	"go4.org/netipx"
)

// staticRuleSet is an adapter.RuleSet whose resolved address sets the test can change, which is what
// a rule-set update does in production.
type staticRuleSet struct {
	adapter.RuleSet
	sets []*netipx.IPSet
}

func (s *staticRuleSet) ExtractIPSet() []*netipx.IPSet { return s.sets }

var (
	v4Destination   = netip.MustParseAddr("198.51.100.7")
	v4Other         = netip.MustParseAddr("203.0.113.5")
	v6Destination   = netip.MustParseAddr("2001:db8::7")
	v4Include       = staticIPSet("198.51.100.0/24")
	v6Include       = staticIPSet("2001:db8:1::/48")
	v4Exclude       = staticIPSet("198.51.100.7/32")
	v4Unrelated     = staticIPSet("10.0.0.0/8")
	emptyAddressSet = staticIPSet()
)

// staticIPSet builds a set without a *testing.T, so the fixtures above can be package-level.
func staticIPSet(prefixes ...string) *netipx.IPSet {
	var builder netipx.IPSetBuilder
	for _, prefix := range prefixes {
		builder.AddPrefix(netip.MustParsePrefix(prefix))
	}
	set, _ := builder.IPSet()
	return set
}

// TestJudgeFlowJudgesRouteSetsByTheDestinationsFamily is the matrix that separates the per-family
// judgement from the flat one. Every case is decided by JudgeFlow, so it also proves the verdict is
// the one the platform redirect and the TUN inbound return.
func TestJudgeFlowJudgesRouteSetsByTheDestinationsFamily(t *testing.T) {
	const (
		protocolTCP = 6
		protocolUDP = 17
	)
	cases := []struct {
		name        string
		include     []*netipx.IPSet
		exclude     []*netipx.IPSet
		protocol    uint8
		destination netip.AddrPort
		want        tun.FlowAction
		why         string
	}{
		{
			name:        "IPv4-only include does not constrain an IPv6 flow",
			include:     []*netipx.IPSet{v4Include},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v6Destination, 443),
			want:        tun.ActionAccept,
			why: "the operator configured no IPv6 route set, so IPv6 has no include constraint; the flat " +
				"list read this as 'outside the include' and bypassed it",
		},
		{
			name:        "IPv4-only include still constrains an IPv4 flow",
			include:     []*netipx.IPSet{v4Include},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v4Other, 443),
			want:        tun.ActionBypass,
			why:         "the IPv4 family does have an include set and this address is outside it",
		},
		{
			name:        "IPv4-only include admits an IPv4 destination inside it",
			include:     []*netipx.IPSet{v4Include},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v4Destination, 443),
			want:        tun.ActionAccept,
			why:         "inside the configured include: the rules apply",
		},
		{
			name:        "IPv6-only include does not constrain an IPv4 flow",
			include:     []*netipx.IPSet{v6Include},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v4Other, 443),
			want:        tun.ActionAccept,
			why:         "the mirror image of the first case; IPv4 has no include constraint",
		},
		{
			name:        "IPv6-only include excludes an IPv6 destination outside it",
			include:     []*netipx.IPSet{v6Include},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v6Destination, 443),
			want:        tun.ActionBypass,
			why:         "the IPv6 family's own include set does not contain it",
		},
		{
			name:        "no include set at all constrains nothing",
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v4Other, 443),
			want:        tun.ActionAccept,
			why:         "an empty configuration is not a miss",
		},
		{
			name:        "a configured but empty set constrains nothing for either family",
			include:     []*netipx.IPSet{emptyAddressSet},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v6Destination, 443),
			want:        tun.ActionAccept,
			why: "a rule-set that resolved to no addresses contributes no prefixes; the family it " +
				"belonged to therefore has no include constraint (the platform's own empty-set " +
				"contract is the sentinel list, covered separately)",
		},
		{
			name:        "exclude wins inside its own family",
			include:     []*netipx.IPSet{v4Include},
			exclude:     []*netipx.IPSet{v4Exclude},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v4Destination, 443),
			want:        tun.ActionBypass,
			why:         "in the include set, but explicitly excluded: exclude wins",
		},
		{
			name:        "an IPv4 exclude does not bypass an IPv6 destination",
			exclude:     []*netipx.IPSet{v4Exclude},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v6Destination, 443),
			want:        tun.ActionAccept,
			why:         "exclude sets apply per family too",
		},
		{
			name:        "exclude of the other family does not rescue an include miss",
			include:     []*netipx.IPSet{v4Include},
			exclude:     []*netipx.IPSet{v6Include},
			protocol:    protocolTCP,
			destination: netip.AddrPortFrom(v4Other, 443),
			want:        tun.ActionBypass,
			why:         "the IPv4 address is outside the IPv4 include; an IPv6 exclude set is irrelevant to it",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			inbound := truthTableInbound(t, nil, false, testCase.include, testCase.exclude)
			verdict := inbound.JudgeFlow(testCase.protocol,
				netip.MustParseAddrPort("192.168.1.2:40000"), testCase.destination, nil)
			require.Equal(t, testCase.want, verdict.Action, testCase.why)
		})
	}
}

// TestARuleSetUpdateRepublishesThePerFamilySplit drives the DYNAMIC half through the callback a
// reload uses, not through the storage helper: the split must follow the rule-sets' current
// resolving sets, in both directions, and must not lag behind them.
func TestARuleSetUpdateRepublishesThePerFamilySplit(t *testing.T) {
	includeRuleSet := &staticRuleSet{sets: []*netipx.IPSet{v4Include}}
	excludeRuleSet := &staticRuleSet{}
	inbound := &Inbound{
		tag:                 "tun-reload",
		ctx:                 context.Background(),
		router:              &neverBypassRouter{},
		logger:              log.NewNOPFactory().Logger(),
		routeRuleSet:        []adapter.RuleSet{includeRuleSet},
		routeExcludeRuleSet: []adapter.RuleSet{excludeRuleSet},
	}
	judge := func(destination netip.Addr) tun.FlowAction {
		return inbound.JudgeFlow(6, netip.MustParseAddrPort("192.168.1.2:40000"),
			netip.AddrPortFrom(destination, 443), nil).Action
	}

	// The state Start publishes from the configured rule-sets.
	inbound.updateRouteAddressSet(includeRuleSet)
	require.Equal(t, tun.ActionAccept, judge(v6Destination),
		"an IPv4-only configuration must not bypass the IPv6 family")
	require.Equal(t, tun.ActionBypass, judge(v4Other))
	require.Equal(t, tun.ActionAccept, judge(v4Destination))

	// The rule-set now resolves to an IPv6 set: the callback republishes, and the judgement must
	// follow immediately - IPv6 is now the constrained family and IPv4 is not.
	includeRuleSet.sets = []*netipx.IPSet{v6Include}
	inbound.updateRouteAddressSet(includeRuleSet)
	require.Equal(t, tun.ActionBypass, judge(v6Destination),
		"the IPv6 include did not take effect after the rule-set update")
	require.Equal(t, tun.ActionAccept, judge(v4Other),
		"the previous IPv4 include is still in force after the rule-set moved to IPv6")

	// A rule-set that resolves to nothing removes its constraint, for the family it used to cover.
	includeRuleSet.sets = []*netipx.IPSet{emptyAddressSet}
	inbound.updateRouteAddressSet(includeRuleSet)
	require.Equal(t, tun.ActionAccept, judge(v6Destination))
	require.Equal(t, tun.ActionAccept, judge(v4Other))

	// And the exclude family is republished by the same callback.
	excludeRuleSet.sets = []*netipx.IPSet{v4Exclude}
	includeRuleSet.sets = []*netipx.IPSet{v4Include}
	inbound.updateRouteAddressSet(excludeRuleSet)
	require.Equal(t, tun.ActionBypass, judge(v4Destination),
		"the exclude set did not take effect for its own family after the update")
	require.Equal(t, tun.ActionAccept, judge(v6Destination),
		"an IPv4 exclude must not bypass an IPv6 destination after a reload")
}

// TestTheRouteSetBypassRunsAfterDNSAndTheFakeIPGuard pins the ORDER around the route sets. A family
// mix-up in the judgement must not be able to turn either earlier rule into a bypass.
func TestTheRouteSetBypassRunsAfterDNSAndTheFakeIPGuard(t *testing.T) {
	dnsAddress := netip.MustParseAddr("198.18.0.1")
	fakeIPAddress := netip.MustParseAddr("198.18.0.7")

	inbound := &Inbound{
		tag:              "tun-order",
		ctx:              context.Background(),
		router:           &neverBypassRouter{},
		logger:           log.NewNOPFactory().Logger(),
		dnsHijackAddress: []netip.Addr{dnsAddress},
		dnsHijackByPort:  true,
		fakeIPStore:      &fakeIPStoreStub{inet4: netip.MustParsePrefix("198.18.0.0/15")},
	}
	judge := func(protocol uint8, destination netip.AddrPort) tun.FlowAction {
		return inbound.JudgeFlow(protocol, netip.MustParseAddrPort("192.168.1.2:40000"), destination, nil).Action
	}

	// The route sets are an include list of the OTHER family, which under a flat list would put both
	// addresses below "outside the include" and bypass them.
	inbound.storeRouteAddressSets([]*netipx.IPSet{v6Include}, nil)

	require.Equal(t, tun.ActionHijackDNS, judge(17, netip.AddrPortFrom(dnsAddress, 53)),
		"the configured DNS address must be hijacked before any route-set judgement")
	require.Equal(t, tun.ActionAccept, judge(6, netip.AddrPortFrom(dnsAddress, 53)),
		"TCP/53 is accepted so the stream DNS path owns it, never bypassed")
	require.Equal(t, tun.ActionAccept, judge(6, netip.AddrPortFrom(fakeIPAddress, 443)),
		"a FakeIP placeholder must reach the router (to be unmapped), not be bypassed")

	// A same-family include miss that does NOT cover the placeholder: the FakeIP guard still runs
	// first. This is the shape that black-holes a placeholder when route_address_set is configured.
	inbound.storeRouteAddressSets([]*netipx.IPSet{v4Unrelated}, nil)
	require.Equal(t, tun.ActionBypass, judge(6, netip.AddrPortFrom(v4Other, 443)),
		"an ordinary IPv4 address outside the IPv4 include is still bypassed")
	require.Equal(t, tun.ActionAccept, judge(6, netip.AddrPortFrom(fakeIPAddress, 443)),
		"the FakeIP guard must precede the route sets")

	// An exclude set that happens to cover the FakeIP range (198.18.0.0/15 is inside several broad
	// sets) must not black-hole a placeholder either.
	inbound.storeRouteAddressSets(nil, []*netipx.IPSet{ipSetOf(t, "198.18.0.0/15")})
	require.Equal(t, tun.ActionAccept, judge(6, netip.AddrPortFrom(fakeIPAddress, 443)),
		"an exclude set covering the FakeIP range must not bypass a placeholder")
}

// TestThePlatformRouteSetPrefixesKeepTheEmptySetContract checks the other consumer of the same
// stored lists: the descriptor the platform uses to programme its own routing table. It is the flat
// list by necessity (the platform programmes both families), so the per-family split must not have
// changed it - including the "configured but empty" sentinels.
func TestThePlatformRouteSetPrefixesKeepTheEmptySetContract(t *testing.T) {
	inbound := &Inbound{}
	inbound.storeRouteAddressSets([]*netipx.IPSet{emptyAddressSet}, nil)
	include, exclude := inbound.routeAddressSetPrefixes()
	require.Empty(t, exclude)
	require.Contains(t, include, netip.MustParsePrefix("0.0.0.0/32"),
		"a configured but empty route set must still tell the platform 'nothing', i.e. the "+
			"match-nothing sentinel for each family")
	require.Contains(t, include, netip.MustParsePrefix("::/128"))

	inbound.storeRouteAddressSets([]*netipx.IPSet{v4Include}, nil)
	include, _ = inbound.routeAddressSetPrefixes()
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}, include,
		"the platform descriptor is the flat list, so an IPv4-only configuration programmes exactly "+
			"its IPv4 prefixes and no sentinels")
}
