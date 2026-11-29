package route

// D06 / G-DNS-2: a name the DNS reverse cache remembers for an address is a HINT, not target
// identity.
//
// # The defect
//
// prepareMatchMetadata wrote the cached name into metadata.Domain before ANY rule was evaluated.
// That field is the identity every domain rule reads, and it is also what resolveLookupName falls
// back to for an IP destination - so the cached name could decide the outbound, and could turn a
// literal destination into a list of dial candidates. The cache is not evidence for that:
// it is filled from ordinary DNS answers this process happened to observe, it stores a CNAME's
// canonical name, it accepts a name from an unrelated owner, one address keeps only the LAST name
// written, and an entry with lifetime zero never expires. A shared CDN address or a stale entry was
// therefore enough to make one service's traffic take another service's route.
//
// # The contract these tests pin
//
//	same destination, same rules, same outbound table
//	+ the DNS layer knows a name for the address  ->  the SAME decision as without it
//	the name is recorded on ReverseMappingDomain (diagnosis only)
//	metadata.Domain stays empty, so no domain rule can match it
//	metadata.Destination is still the literal address the client chose
//	no resolve action can turn it into dial candidates
//
// The two cache WRITE ORDERS are both covered, because they are the two shapes a race can produce:
// the mapping is committed before the flow is routed, and the mapping is committed after one flow
// was already routed and a later flow sees it. The decision must not depend on which happened.

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

const (
	// d06Address is the literal destination the client actually contacted.
	d06Address = "203.0.113.10"
	// d06CachedName is the name an ordinary DNS answer left in the reverse cache for it.
	d06CachedName = "cached-service.example"
	// d06UnrelatedName is a second cached name, for the case where no rule describes it at all.
	d06UnrelatedName = "unrelated-service.example"
)

// d06ReverseCache is the DNS layer's reverse cache. It can be written WHILE the test runs, which is
// what makes the two write orders expressible.
type d06ReverseCache struct {
	adapter.DNSRouter
	mapping map[netip.Addr]string
	// lookups counts resolver questions, so "no dial candidate was produced" is checkable
	// independently of the candidate list itself.
	lookups int
	asked   []netip.Addr
}

func (r *d06ReverseCache) LookupReverseMapping(address netip.Addr) (string, bool) {
	r.asked = append(r.asked, address)
	name, loaded := r.mapping[address]
	return name, loaded
}

func (r *d06ReverseCache) Lookup(context.Context, string, adapter.DNSQueryOptions) ([]netip.Addr, error) {
	r.lookups++
	return nil, nil
}

// d06NoFakeIP is the transport manager of a configuration without FakeIP, which is what sends the
// metadata pass down the reverse-mapping branch instead of the issuance-record branch.
type d06NoFakeIP struct{ adapter.DNSTransportManager }

func (m *d06NoFakeIP) FakeIP() adapter.FakeIPTransport { return nil }

// d06DomainRule is a REAL parsed rule - the same object a configuration installs - for the cached
// name, routing to a second outbound.
func d06DomainRule(t *testing.T, name string) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			Domain: badoption.Listable[string]{name},
		},
		RuleAction: option.RuleAction{
			Action:       C.RuleActionTypeRoute,
			RouteOptions: option.RouteActionOptions{Outbound: "proxy"},
		},
	})
	require.NoError(t, err)
	return rule
}

// d06RuleName records which rule the walk selected, for a readable failure message.
func d06Router(t *testing.T, dnsRouter adapter.DNSRouter, rules ...adapter.Rule) *Router {
	t.Helper()
	return &Router{
		ctx:          context.Background(),
		logger:       log.NewNOPFactory().Logger(),
		dns:          dnsRouter,
		dnsTransport: &d06NoFakeIP{},
		rules:        rules,
		ruleNeedsPaths: func() []bool {
			needs := make([]bool, len(rules))
			return needs
		}(),
	}
}

// d06Flow is one connection from the client to the literal address.
func d06Flow() adapter.InboundContext {
	return adapter.InboundContext{
		InboundType: C.TypeTun,
		Network:     "tcp",
		Destination: M.ParseSocksaddr(d06Address + ":443"),
	}
}

// TestD06ReverseCacheNameIsNotTargetIdentity is the acceptance probe, in both write orders.
func TestD06ReverseCacheNameIsNotTargetIdentity(t *testing.T) {
	// The control that keeps every assertion below from being vacuous: the same rule DOES decide a
	// flow that really names the domain, so an empty match is attributable to the identity rule and
	// not to a rule that cannot match anything.
	t.Run("control: the same rule decides a flow that names the domain", func(t *testing.T) {
		cache := &d06ReverseCache{}
		router := d06Router(t, cache, d06DomainRule(t, d06CachedName))

		named := adapter.InboundContext{
			InboundType: C.TypeTun,
			Network:     "tcp",
			Destination: M.Socksaddr{Fqdn: d06CachedName, Port: 443},
			Domain:      d06CachedName,
		}
		selected, _, _, _, err := router.matchRule(context.Background(), &named, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, selected, "the fixture's rule must be able to decide this flow")
		require.Equal(t, C.RuleActionTypeRoute, selected.Action().Type())
		require.Equal(t, "proxy", selected.Action().(*R.RuleActionRoute).Outbound)
	})

	// Write order 1: the mapping is already in the cache when the flow arrives. This is the order
	// the defect was reported in.
	t.Run("order 1: mapping committed before the flow", func(t *testing.T) {
		cache := &d06ReverseCache{mapping: map[netip.Addr]string{
			netip.MustParseAddr(d06Address): d06UnrelatedName,
		}}
		router := d06Router(t, cache, d06DomainRule(t, d06UnrelatedName))

		metadata := d06Flow()
		selected, _, _, _, err := router.matchRule(context.Background(), &metadata, nil, nil)
		require.NoError(t, err)

		// The lookup really happened: the hint is what the cache had to offer, and the test would
		// otherwise pass for a fixture whose DNS layer was never consulted.
		require.NotEmpty(t, cache.asked, "the router must have asked the reverse cache about the destination")
		require.Equal(t, netip.MustParseAddr(d06Address), cache.asked[0])
		require.Equal(t, d06UnrelatedName, metadata.ReverseMappingDomain,
			"the cached name is kept as a diagnostic hint")

		// The contract.
		require.Empty(t, metadata.Domain,
			"the cached name must not become the flow's target identity: every domain rule reads this field")
		require.Nil(t, selected,
			"a name the DNS layer merely remembers must not grant this flow a route decision")
		require.Equal(t, netip.MustParseAddr(d06Address), metadata.Destination.Addr,
			"the destination must stay the literal address the client actually chose")
		require.Empty(t, metadata.Destination.Fqdn,
			"the destination must not be rewritten into the cached name")
		require.Empty(t, metadata.DestinationAddresses,
			"the cached name must not expand the flow's dial candidates")
		require.Zero(t, cache.lookups,
			"no resolve action may be driven from a name that is only a hint")
		require.Empty(t, resolveLookupName(&metadata),
			"the value the resolve action would use must be empty for this flow")
	})

	// Write order 2: the mapping is committed AFTER a flow was routed, and a later flow sees it.
	// The decision must still be the same - that is the point of covering both orders.
	t.Run("order 2: mapping committed after the flow", func(t *testing.T) {
		cache := &d06ReverseCache{}
		router := d06Router(t, cache, d06DomainRule(t, d06UnrelatedName))
		address := netip.MustParseAddr(d06Address)

		before := d06Flow()
		selectedBefore, _, _, _, err := router.matchRule(context.Background(), &before, nil, nil)
		require.NoError(t, err)
		require.Nil(t, selectedBefore, "an empty cache has nothing to decide with")
		require.Empty(t, before.ReverseMappingDomain)

		// The DNS answer is committed now: the write happens between the two flows.
		cache.mapping = map[netip.Addr]string{address: d06UnrelatedName}

		after := d06Flow()
		selectedAfter, _, _, _, err := router.matchRule(context.Background(), &after, nil, nil)
		require.NoError(t, err)

		require.Equal(t, d06UnrelatedName, after.ReverseMappingDomain,
			"the later flow must see the committed hint")
		require.Empty(t, after.Domain, "and must still not treat it as identity")
		require.Nil(t, selectedAfter,
			"the decision must not depend on whether the cache was written before or after the flow")
		require.Equal(t, before.Destination, after.Destination,
			"the destination of both flows must be identical")
		require.Empty(t, after.DestinationAddresses)
		require.Zero(t, cache.lookups)
	})
}

// TestD06ReverseCacheNameCannotAuthoriseADeveloperFlow is the "zero cross-service" half stated as a
// differential: two flows to the SAME address, one with a cached name for it and one without, must
// be decided identically - including the fields a caller reads afterwards.
func TestD06ReverseCacheNameCannotAuthoriseADeveloperFlow(t *testing.T) {
	address := netip.MustParseAddr(d06Address)

	withName := &d06ReverseCache{mapping: map[netip.Addr]string{address: d06CachedName}}
	withoutName := &d06ReverseCache{}
	rules := []adapter.Rule{d06DomainRule(t, d06CachedName)}

	first := d06Flow()
	firstRouter := d06Router(t, withName, rules...)
	selectedFirst, indexFirst, _, _, err := firstRouter.matchRule(context.Background(), &first, nil, nil)
	require.NoError(t, err)

	second := d06Flow()
	secondRouter := d06Router(t, withoutName, rules...)
	selectedSecond, indexSecond, _, _, err := secondRouter.matchRule(context.Background(), &second, nil, nil)
	require.NoError(t, err)

	require.Equal(t, indexSecond, indexFirst, "the rule INDEX the walk stopped at must be identical")
	require.Equal(t, selectedSecond, selectedFirst, "the selected rule must be identical")
	require.Equal(t, second.Domain, first.Domain)
	require.Equal(t, second.Destination, first.Destination)
	require.Equal(t, second.DestinationAddresses, first.DestinationAddresses)
	require.Equal(t, second.ReverseMappingDomain, "", "the control flow has no hint at all")
	require.Equal(t, first.ReverseMappingDomain, d06CachedName,
		"and the only difference between the two runs is the hint, which nothing decides on")
}
