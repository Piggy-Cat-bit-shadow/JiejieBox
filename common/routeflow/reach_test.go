package routeflow

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	R "github.com/sagernet/sing-box/route/rule"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// TestTerminatesMatchesTheRouterBreakList pins the action set `terminates` recognises.
//
// The authority is `Router.matchRule`, which breaks out for route, reject and hijack-dns
// alone, and for a bypass ONLY when it names an outbound. The `default` arm is the one that
// consumes nothing, so its membership is asserted deliberately rather than left to a reader:
// route-options and sniff/resolve/evaluate MUTATE the flow and let the walk continue, and a
// future action added to the tree must be added here only together with a matchRule change.
func TestTerminatesMatchesTheRouterBreakList(t *testing.T) {
	testCases := []struct {
		name     string
		action   adapter.RuleAction
		terminal bool
	}{
		{"route", &R.RuleActionRoute{Outbound: "proxy"}, true},
		{"route-without-outbound", &R.RuleActionRoute{}, true},
		{"reject", &R.RuleActionReject{}, true},
		{"hijack-dns", &R.RuleActionHijackDNS{}, true},
		{"bypass-with-outbound", &R.RuleActionBypass{Outbound: "proxy"}, true},
		{"bypass-without-outbound", &R.RuleActionBypass{}, false},
		{"route-options", &R.RuleActionRouteOptions{}, false},
		{"sniff", &R.RuleActionSniff{}, false},
		{"resolve", &R.RuleActionResolve{}, false},
		{"evaluate", &R.RuleActionEvaluate{}, false},
		{"dns-route", &R.RuleActionDNSRoute{}, false},
		{"dns-route-options", &R.RuleActionDNSRouteOptions{}, false},
		{"respond", &R.RuleActionRespond{}, false},
		{"nil", nil, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.terminal, terminates(testCase.action),
				"%s: terminates must answer exactly what Router.matchRule does", testCase.name)
		})
	}
}

// TestDeliveredTagOnlyNamesRoutesAndBypasses proves attribution cannot be derived from
// termination: reject and hijack-dns terminate without naming an outbound, so an
// implementation that used one function for both answers would attribute them to a tag.
func TestDeliveredTagOnlyNamesRoutesAndBypasses(t *testing.T) {
	require.Equal(t, "proxy", deliveredTag(&R.RuleActionRoute{Outbound: "proxy"}))
	require.Empty(t, deliveredTag(&R.RuleActionRoute{}),
		"a route with no outbound names no tag; the default outbound is not known here")
	require.Equal(t, "bypass", deliveredTag(&R.RuleActionBypass{Outbound: "bypass"}))
	require.Empty(t, deliveredTag(&R.RuleActionBypass{}))
	require.Empty(t, deliveredTag(&R.RuleActionReject{}),
		"a reject terminates but delivers to no outbound")
	require.Empty(t, deliveredTag(&R.RuleActionHijackDNS{}))
	require.Empty(t, deliveredTag(&R.RuleActionRouteOptions{}))
	require.Empty(t, deliveredTag(nil))
}

// TestReachFallsThroughNonTerminalActions is the regression this package exists for: a
// route-options rule that matches every flow must not consume either network, so a later
// route is still charged with both.
func TestReachFallsThroughNonTerminalActions(t *testing.T) {
	demand := Reach([]adapter.Rule{
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionRouteOptions{}},
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionRoute{Outbound: "proxy"}},
	}, "")
	require.Equal(t, 2, demand.Reached)
	require.ElementsMatch(t, []string{N.NetworkTCP, N.NetworkUDP}, demand.Proven["proxy"],
		"route-options falls through, so the later route still receives both networks")
	require.Empty(t, demand.Unclaimed)
}

// TestReachOutboundlessBypassFallsThrough is the second non-terminal shape. The control at
// the end proves the test is not passing merely because the analyzer never charges a bypass:
// the same action WITH an outbound stops the walk and is attributed.
func TestReachOutboundlessBypassFallsThrough(t *testing.T) {
	demand := Reach([]adapter.Rule{
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionBypass{}},
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionRoute{Outbound: "proxy"}},
	}, "")
	require.ElementsMatch(t, []string{N.NetworkTCP, N.NetworkUDP}, demand.Proven["proxy"],
		"an outbound-less bypass lets a flow continue to the next rule")

	withOutbound := Reach([]adapter.Rule{
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionBypass{Outbound: "direct"}},
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionRoute{Outbound: "proxy"}},
	}, "")
	require.ElementsMatch(t, []string{N.NetworkTCP, N.NetworkUDP}, withOutbound.Proven["direct"],
		"a bypass WITH an outbound terminates and is attributed to it")
	require.Empty(t, withOutbound.Proven["proxy"],
		"the rule after a terminal bypass must be unreachable")
}

// TestReachRejectConsumesWithoutAttribution proves the other half of the pair: a reject ends
// the flow, so no later rule is charged, and it names no outbound, so it charges none.
func TestReachRejectConsumesWithoutAttribution(t *testing.T) {
	demand := Reach([]adapter.Rule{
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionReject{}},
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionRoute{Outbound: "proxy"}},
	}, "")
	require.Empty(t, demand.Proven["proxy"], "a reject consumed both networks before the route")
	require.Empty(t, demand.Unclaimed, "nothing is left unclaimed after a catch-all reject")
}

// TestReachUnknownScopeKeepsTheNetworkLive pins the UNKNOWN policy: a rule that merely MIGHT
// match consumes nothing and charges nothing.
func TestReachUnknownScopeKeepsTheNetworkLive(t *testing.T) {
	demand := Reach([]adapter.Rule{
		&stubRule{scope: adapter.ScopeUnknown(), action: &R.RuleActionRoute{Outbound: "proxy"}},
		&stubRule{scope: adapter.ScopeAlways(), action: &R.RuleActionRoute{Outbound: "fallback"}},
	}, "")
	require.Empty(t, demand.Proven["proxy"],
		"an unknown predicate must not charge its tag with a network it may never deliver")
	require.ElementsMatch(t, []string{N.NetworkTCP, N.NetworkUDP}, demand.Proven["fallback"],
		"the network stays live through the unknown rule and reaches the later route")
}

// TestReachFinalOutboundChargesTheResidual proves the final outbound receives exactly the
// networks no rule consumed.
func TestReachFinalOutboundChargesTheResidual(t *testing.T) {
	demand := Reach([]adapter.Rule{
		&stubRule{scope: adapter.ScopeOfNetworks([]string{N.NetworkUDP}), action: &R.RuleActionReject{}},
	}, "final")
	require.ElementsMatch(t, []string{N.NetworkTCP}, demand.Proven["final"],
		"udp was provably rejected, so only the tcp residual reaches route.final")
	require.Empty(t, demand.Unclaimed)
}

// stubRule is the minimum compiled rule this analysis reads: a static network scope and an
// action. Match is never called by Reach.
type stubRule struct {
	scope  adapter.RuleNetworkScope
	action adapter.RuleAction
}

func (r *stubRule) Match(*adapter.InboundContext) bool     { return false }
func (r *stubRule) String() string                         { return "stub" }
func (r *stubRule) Start() error                           { return nil }
func (r *stubRule) Close() error                           { return nil }
func (r *stubRule) Type() string                           { return "stub" }
func (r *stubRule) Action() adapter.RuleAction             { return r.action }
func (r *stubRule) NetworkScope() adapter.RuleNetworkScope { return r.scope }
