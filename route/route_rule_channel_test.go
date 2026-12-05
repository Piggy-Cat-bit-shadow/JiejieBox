package route

// WP-DIAG-FACTS (L12) - channel 1 of 3: the RULE that decided a flow.
//
// The row exists because the same facts are reachable through three different surfaces - the flow
// metadata the router writes (route/route.go:238 for streams, :536 for packet sessions), the dialer's
// power attribution (common/dialer/default.go:1005 reads them back), and the DNS history
// (dns/history_access.go) - and nothing proved that the first one carries the values intact.
//
// This test drives the PRODUCTION entries (`RouteConnectionEx` / `RoutePacketConnectionEx`) with the
// harness the F-2 admission tests use: a recording outbound that takes ownership of the flow, so
// "what the outbound was handed" is a direct observation of the metadata the route layer published.
// The rule string is compared with the rule's own `String()`, not with a literal, so a change to the
// rendering cannot silently make the assertion vacuous.
//
// Channel 2 (the dialer attribution) is pinned in common/dialer; channel 3 (the DNS history) in dns.
// The three tests deliberately use the same fact values, so a reader can compare them.

import (
	"testing"

	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestTheMatchedRuleAndOutboundReachTheStreamFlowMetadata(t *testing.T) {
	outbound := &f2Outbound{tag: "proxy"}
	rule := f2RouteRule(t, "proxy")
	router := f2Router(t, &f2Resolver{}, outbound, rule)

	require.NoError(t, f2RouteConnection(router, &f2CountingConn{}, f2Metadata(N.NetworkTCP)))
	handed := outbound.only(t)

	require.Equal(t, rule.String(), handed.RouteRule,
		"the rule that decided the flow must be recoverable from the flow metadata, verbatim")
	require.Equal(t, "proxy", handed.RouteOutbound,
		"and the outbound it selected, which is the second half of the same decision")
}

func TestTheMatchedRuleAndOutboundReachThePacketFlowMetadata(t *testing.T) {
	outbound := &f2Outbound{tag: "proxy"}
	rule := f2RouteRule(t, "proxy")
	router := f2Router(t, &f2Resolver{}, outbound, rule)

	require.NoError(t, f2RoutePacketConnection(router, &guardScriptedSource{}, f2Metadata(N.NetworkUDP)))
	handed := outbound.only(t)

	// The packet path has its own write site (route/route.go:536). Asserting only the stream path
	// would let the two entries drift, which is exactly how diagnosis came to disagree with
	// behaviour on one of them.
	require.Equal(t, rule.String(), handed.RouteRule,
		"the packet entry must publish the same rule fact as the stream entry")
	require.Equal(t, "proxy", handed.RouteOutbound)
}

// TestTheRuleFactIsTheRuleThatActuallyMatched is the control that keeps the assertion above
// meaningful: a flow that no rule decided must carry no rule, so "RouteRule is always set" cannot be
// mistaken for the fact being published.
func TestAMatchedOnlyFlowCarriesNoRuleFact(t *testing.T) {
	outbound := &f2Outbound{tag: "proxy"}
	// A rule for a DIFFERENT name: the outbound is still the default one and is entered, but no rule
	// selected it.
	router := f2Router(t, &f2Resolver{}, outbound, f2RouteRule(t, "proxy"))
	metadata := f2Metadata(N.NetworkTCP)
	metadata.Destination.Fqdn = "other.example"
	metadata.Domain = "other.example"

	require.NoError(t, f2RouteConnection(router, &f2CountingConn{}, metadata))
	handed := outbound.only(t)
	require.Empty(t, handed.RouteRule,
		"no rule matched, so no rule may be reported; otherwise every flow looks explained")
	// RouteOutbound is NOT "the outbound a rule selected": it names the object that will carry the
	// flow, and with no match that is the default outbound. The rule fact is empty above; the two are
	// separate fields for exactly this case.
	require.Equal(t, "proxy", handed.RouteOutbound)
	require.Empty(t, handed.Outbound,
		"the execution-time carrier is recorded by the outbound itself, not by the router at hand-off")
}
