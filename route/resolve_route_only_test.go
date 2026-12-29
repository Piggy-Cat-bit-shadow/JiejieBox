package route

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type routeOnlyIPCapabilityOutbound struct {
	adapter.Outbound
	needsIP bool
	calls   int
}

func (o *routeOnlyIPCapabilityOutbound) Type() string { return "route-only-ip" }
func (o *routeOnlyIPCapabilityOutbound) Tag() string  { return "route-only-ip" }
func (o *routeOnlyIPCapabilityOutbound) Network() []string {
	return []string{N.NetworkTCP, N.NetworkUDP}
}

func (o *routeOnlyIPCapabilityOutbound) IPOnly(*adapter.InboundContext) bool {
	o.calls++
	return o.needsIP
}

// routeOnlyFlowCapabilityOutbound also implements IPOnly. FlowOutbound must win without asking
// IPOnly, exactly as an outbound that owns a whole flow must receive the resolved destination.
type routeOnlyFlowCapabilityOutbound struct {
	adapter.FlowOutbound
	ipOnlyCalls int
}

func (o *routeOnlyFlowCapabilityOutbound) IPOnly(*adapter.InboundContext) bool {
	o.ipOnlyCalls++
	return false
}

func TestOutboundRequiresIPRouteOnlyCapabilities(t *testing.T) {
	t.Parallel()

	plain := &f2Outbound{tag: "plain"}
	require.False(t, outboundRequiresIP(plain, &adapter.InboundContext{}))

	ipOnly := &routeOnlyIPCapabilityOutbound{needsIP: false}
	require.False(t, outboundRequiresIP(ipOnly, &adapter.InboundContext{}))
	require.Equal(t, 1, ipOnly.calls)

	ipOnly.needsIP = true
	require.True(t, outboundRequiresIP(ipOnly, &adapter.InboundContext{}))
	require.Equal(t, 2, ipOnly.calls)

	flow := &routeOnlyFlowCapabilityOutbound{}
	require.True(t, outboundRequiresIP(flow, &adapter.InboundContext{}))
	require.Zero(t, flow.ipOnlyCalls, "the FlowOutbound branch must take precedence over IPOnly")
}

func TestApplyRouteOnlyDestinationAddressesAtHandoff(t *testing.T) {
	t.Parallel()

	addresses := []netip.Addr{netip.MustParseAddr("198.51.100.10"), netip.MustParseAddr("2001:db8::10")}
	for _, testCase := range []struct {
		name        string
		flag        bool
		outbound    func() adapter.Outbound
		wantAddress bool
	}{
		{"ordinary outbound without flag retains", false, func() adapter.Outbound { return &f2Outbound{tag: "plain"} }, true},
		{"ordinary outbound clears route-only candidates", true, func() adapter.Outbound { return &f2Outbound{tag: "plain"} }, false},
		{"IP-only outbound that does not need IP clears", true, func() adapter.Outbound {
			return &routeOnlyIPCapabilityOutbound{needsIP: false}
		}, false},
		{"IP-only outbound that needs IP retains", true, func() adapter.Outbound {
			return &routeOnlyIPCapabilityOutbound{needsIP: true}
		}, true},
		{"FlowOutbound retains without consulting IPOnly", true, func() adapter.Outbound {
			return &routeOnlyFlowCapabilityOutbound{}
		}, true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			metadata := &adapter.InboundContext{
				Destination:                   M.Socksaddr{Fqdn: "route-only.example", Port: 443},
				DestinationAddresses:          append([]netip.Addr(nil), addresses...),
				DestinationAddressesRouteOnly: testCase.flag,
			}
			outbound := testCase.outbound()
			applyRouteOnlyDestinationAddresses(outbound, metadata)
			if testCase.wantAddress {
				require.Equal(t, addresses, metadata.DestinationAddresses)
			} else {
				require.Empty(t, metadata.DestinationAddresses)
			}
			require.Equal(t, testCase.flag, metadata.DestinationAddressesRouteOnly,
				"finalization discards dial candidates but leaves the provenance flag canonical")
			if flow, ok := outbound.(*routeOnlyFlowCapabilityOutbound); ok {
				require.Zero(t, flow.ipOnlyCalls)
			}
		})
	}
}

func TestResolveOutboundPreservesRouteOnlyUntilLeasedHandoff(t *testing.T) {
	t.Parallel()

	addresses := []netip.Addr{netip.MustParseAddr("198.51.100.10")}
	makeMetadata := func() *adapter.InboundContext {
		return &adapter.InboundContext{
			Network:                       N.NetworkTCP,
			Destination:                   M.Socksaddr{Fqdn: "route-only.example", Port: 443},
			DestinationAddresses:          append([]netip.Addr(nil), addresses...),
			DestinationAddressesRouteOnly: true,
		}
	}

	previewMetadata := makeMetadata()
	_, err := resolveOutbound(&f2Outbound{tag: "plain"}, previewMetadata, N.NetworkTCP, false)
	require.NoError(t, err)
	require.Equal(t, addresses, previewMetadata.DestinationAddresses,
		"a preview walk must not consume the published candidates")
	require.True(t, previewMetadata.DestinationAddressesRouteOnly)

	committedMetadata := makeMetadata()
	_, err = resolveOutbound(&f2Outbound{tag: "plain"}, committedMetadata, N.NetworkTCP, true)
	require.NoError(t, err)
	require.Equal(t, addresses, committedMetadata.DestinationAddresses,
		"selection commit alone must not finalize evidence before the actual leased outbound is known")
	require.True(t, committedMetadata.DestinationAddressesRouteOnly)
	plain := &f2Outbound{tag: "plain"}
	finalizeRouteOnlyHandoff(nil, plain, committedMetadata)
	require.Empty(t, committedMetadata.DestinationAddresses,
		"the leased ordinary outbound discards route-only candidates at handoff")
	require.True(t, committedMetadata.DestinationAddressesRouteOnly)

	ipOnly := &routeOnlyIPCapabilityOutbound{needsIP: true}
	ipOnlyMetadata := makeMetadata()
	_, err = resolveOutbound(ipOnly, ipOnlyMetadata, N.NetworkTCP, true)
	require.NoError(t, err)
	require.Equal(t, addresses, ipOnlyMetadata.DestinationAddresses)
	require.Zero(t, ipOnly.calls, "selection resolution must not ask the capability before the lease")
	finalizeRouteOnlyHandoff(nil, ipOnly, ipOnlyMetadata)
	require.Equal(t, addresses, ipOnlyMetadata.DestinationAddresses)
	require.Equal(t, 1, ipOnly.calls)

	ipOnly.needsIP = false
	clearedMetadata := makeMetadata()
	_, err = resolveOutbound(ipOnly, clearedMetadata, N.NetworkTCP, true)
	require.NoError(t, err)
	finalizeRouteOnlyHandoff(nil, ipOnly, clearedMetadata)
	require.Empty(t, clearedMetadata.DestinationAddresses)
	require.Equal(t, 2, ipOnly.calls)
}

func TestPublishResolvedAddressesRouteOnlyAndMatchOnly(t *testing.T) {
	t.Parallel()

	addresses := []netip.Addr{netip.MustParseAddr("198.51.100.10")}
	metadata := &adapter.InboundContext{Destination: M.Socksaddr{Fqdn: "route-only.example", Port: 443}}
	publishResolvedAddresses(metadata, &R.RuleActionResolve{RouteOnly: true}, addresses, C.DomainStrategyAsIS)
	require.Equal(t, addresses, metadata.DestinationAddresses)
	require.True(t, metadata.DestinationAddressesRouteOnly)

	publishResolvedAddresses(metadata, &R.RuleActionResolve{RouteOnly: false}, addresses, C.DomainStrategyAsIS)
	require.False(t, metadata.DestinationAddressesRouteOnly,
		"a later plain resolve replaces the publication provenance")

	oldCandidates := []netip.Addr{netip.MustParseAddr("192.0.2.10")}
	matchAddresses := []netip.Addr{netip.MustParseAddr("203.0.113.10")}
	matchMetadata := &adapter.InboundContext{
		Destination:                   M.Socksaddr{Fqdn: "route-only.example", Port: 443},
		DestinationAddresses:          append([]netip.Addr(nil), oldCandidates...),
		DestinationAddressesRouteOnly: true,
	}
	publishResolvedAddresses(matchMetadata, &R.RuleActionResolve{MatchOnly: true, RouteOnly: true}, matchAddresses, C.DomainStrategyAsIS)
	require.Equal(t, matchAddresses, matchMetadata.MatchAddresses)
	require.Equal(t, oldCandidates, matchMetadata.DestinationAddresses,
		"match_only must not erase candidates published by an earlier dialing resolve")
	require.True(t, matchMetadata.DestinationAddressesRouteOnly)

	matchOnlyFresh := &adapter.InboundContext{Destination: M.Socksaddr{Fqdn: "route-only.example", Port: 443}}
	publishResolvedAddresses(matchOnlyFresh, &R.RuleActionResolve{MatchOnly: true, RouteOnly: true}, matchAddresses, C.DomainStrategyAsIS)
	require.Equal(t, matchAddresses, matchOnlyFresh.MatchAddresses)
	require.Empty(t, matchOnlyFresh.DestinationAddresses)
	require.False(t, matchOnlyFresh.DestinationAddressesRouteOnly,
		"match_only evidence is not a dial candidate even when route_only is also set")
}

func TestActionResolveRouteOnlyPublishesFlaggedCandidates(t *testing.T) {
	t.Parallel()

	resolver := &countingDNS{addresses: resolvedAddresses()}
	router := newResolveTestRouter(resolver)
	metadata := &adapter.InboundContext{Destination: M.Socksaddr{Fqdn: "route-only.example", Port: 443}}
	require.NoError(t, router.actionResolve(context.Background(), metadata, &R.RuleActionResolve{RouteOnly: true}))
	require.Equal(t, 1, resolver.calls)
	require.Equal(t, resolvedAddresses(), metadata.DestinationAddresses)
	require.True(t, metadata.DestinationAddressesRouteOnly)
	require.Empty(t, metadata.MatchAddresses)

	matchOnlyResolver := &countingDNS{addresses: []netip.Addr{netip.MustParseAddr("203.0.113.10")}}
	matchOnlyRouter := newResolveTestRouter(matchOnlyResolver)
	matchOnlyMetadata := &adapter.InboundContext{Destination: M.Socksaddr{Fqdn: "route-only.example", Port: 443}}
	require.NoError(t, matchOnlyRouter.actionResolve(context.Background(), matchOnlyMetadata,
		&R.RuleActionResolve{MatchOnly: true, RouteOnly: true}))
	require.Equal(t, matchOnlyResolver.addresses, matchOnlyMetadata.MatchAddresses)
	require.Empty(t, matchOnlyMetadata.DestinationAddresses)
	require.False(t, matchOnlyMetadata.DestinationAddressesRouteOnly)
}

func TestRouteOnlyAddressEvidenceInvalidationAndOverrideRegression(t *testing.T) {
	t.Parallel()

	addresses := []netip.Addr{netip.MustParseAddr("198.51.100.10")}
	metadata := &adapter.InboundContext{
		Destination:                   M.Socksaddr{Fqdn: "route-only.example", Port: 443},
		DestinationAddresses:          append([]netip.Addr(nil), addresses...),
		DestinationAddressesRouteOnly: true,
		MatchAddresses:                []netip.Addr{netip.MustParseAddr("203.0.113.10")},
	}
	applyRouteOptionsMetadata(metadata, &R.RuleActionRouteOptions{
		OverrideAddress: M.SocksaddrFrom(netip.MustParseAddr("192.0.2.55"), 0),
	})
	require.Equal(t, "192.0.2.55", metadata.Destination.AddrString())
	require.Empty(t, metadata.DestinationAddresses)
	require.Empty(t, metadata.MatchAddresses)
	require.False(t, metadata.DestinationAddressesRouteOnly,
		"an address rewrite invalidates the old target's route-only evidence")

	portMetadata := &adapter.InboundContext{
		Destination:                   M.Socksaddr{Fqdn: "route-only.example", Port: 443},
		DestinationAddresses:          append([]netip.Addr(nil), addresses...),
		DestinationAddressesRouteOnly: true,
	}
	applyRouteOptionsMetadata(portMetadata, &R.RuleActionRouteOptions{OverridePort: 8443})
	require.Equal(t, addresses, portMetadata.DestinationAddresses)
	require.True(t, portMetadata.DestinationAddressesRouteOnly,
		"a port-only rewrite keeps the same target and its route-only evidence")

	invalidateMetadata := &adapter.InboundContext{
		DestinationAddresses:          append([]netip.Addr(nil), addresses...),
		DestinationAddressesRouteOnly: true,
	}
	require.True(t, invalidateResolvedAddressEvidence(invalidateMetadata))
	require.Empty(t, invalidateMetadata.DestinationAddresses)
	require.False(t, invalidateMetadata.DestinationAddressesRouteOnly)
}
