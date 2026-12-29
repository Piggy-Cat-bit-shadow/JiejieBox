package rule

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func TestRuleActionResolveRouteOnlyPropagationAndString(t *testing.T) {
	t.Parallel()

	built, err := NewRuleAction(logger.NOP(), option.RuleAction{
		Action: "resolve",
		ResolveOptions: option.RouteActionResolve{
			RouteOnly: true,
		},
	})
	require.NoError(t, err)
	resolveAction, ok := built.(*RuleActionResolve)
	require.True(t, ok)
	require.True(t, resolveAction.RouteOnly)
	require.Equal(t, "resolve(route_only)", resolveAction.String())

	both := &RuleActionResolve{RouteOnly: true, MatchOnly: true}
	require.Equal(t, "resolve(route_only,match_only)", both.String())
}

func TestIPCIDRReadsRouteOnlyDialCandidates(t *testing.T) {
	t.Parallel()

	metadata := &adapter.InboundContext{
		Destination:                   domainDestination("route-only.example"),
		DestinationAddresses:          []netip.Addr{netip.MustParseAddr("198.51.100.10")},
		DestinationAddressesRouteOnly: true,
	}
	require.True(t, mustCIDRItem(t, "198.51.100.0/24").Match(metadata),
		"route-only candidates must remain visible to destination-IP rule matching")
	require.False(t, mustCIDRItem(t, "203.0.113.0/24").Match(metadata))
}
