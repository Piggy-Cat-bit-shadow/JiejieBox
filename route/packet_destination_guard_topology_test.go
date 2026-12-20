package route

import (
	"context"
	"io"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	outbound "github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type guardTopologyOutbound struct {
	adapter.Outbound
	tag string
}

func (o *guardTopologyOutbound) Tag() string            { return o.tag }
func (o *guardTopologyOutbound) Type() string           { return "guard-topology" }
func (o *guardTopologyOutbound) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (o *guardTopologyOutbound) Dependencies() []string { return nil }

type guardRevisionGroup struct {
	adapter.Outbound
	tag      string
	mu       sync.Mutex
	current  adapter.Outbound
	revision uint64
}

func (g *guardRevisionGroup) Tag() string       { return g.tag }
func (g *guardRevisionGroup) Type() string      { return "selector" }
func (g *guardRevisionGroup) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }
func (g *guardRevisionGroup) All() []string     { return []string{"A", "B"} }
func (g *guardRevisionGroup) AttachConnection(io.Closer) func() {
	return func() {}
}
func (g *guardRevisionGroup) Selected(string) adapter.Outbound {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.current
}
func (g *guardRevisionGroup) DialPathRevision() uint64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.revision
}
func (g *guardRevisionGroup) switchTo(member adapter.Outbound) {
	g.mu.Lock()
	g.current = member
	g.revision++
	g.mu.Unlock()
}

type guardTopologyRegistry struct{}

func (guardTopologyRegistry) OptionTypes() []string            { return []string{"guard-topology"} }
func (guardTopologyRegistry) CreateOptions(string) (any, bool) { return nil, true }
func (guardTopologyRegistry) CreateOutbound(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, _ string, _ any) (adapter.Outbound, error) {
	return &guardTopologyOutbound{tag: tag}, nil
}

func TestPacketDestinationGuardSelectorSwitchInvalidatesCachedAuthorization(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"selector.example": {netip.MustParseAddr("203.0.113.10")},
	}}
	memberA := &guardTopologyOutbound{tag: "A"}
	memberB := &guardTopologyOutbound{tag: "B"}
	selector := &guardRevisionGroup{tag: "sel", current: memberA}
	router := &Router{
		ctx:    ctx,
		logger: log.NewNOPFactory().Logger(),
		dns:    dns,
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{"sel": selector, "A": memberA, "B": memberB},
			def:   selector,
		},
	}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	guard.bindSessionOutbound(selector, []adapter.Outbound{selector, memberA})
	domain := M.Socksaddr{Fqdn: "selector.example", Port: 443}

	require.True(t, guard.permits(domain))
	require.True(t, guard.permits(domain), "a cache hit under the unchanged selector")

	selector.switchTo(memberB)
	require.False(t, guard.permits(domain),
		"a selector switch must not keep serving the cached authorization for its former member")
	require.Error(t, guard.rejectErr)

	selector.switchTo(memberA)
	require.True(t, guard.permits(domain),
		"switching back must re-authorize against the session's chain rather than reuse a stale rejection or the old revision")
}

func TestPacketDestinationGuardProviderSameTagGenerationInvalidatesCache(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"provider.example": {netip.MustParseAddr("203.0.113.10")},
	}}
	oldOutbound := &guardTopologyOutbound{tag: "direct"}
	newOutbound := &guardTopologyOutbound{tag: "direct"}
	manager := &stubOutboundManager{
		byTag: map[string]adapter.Outbound{"direct": oldOutbound},
		def:   oldOutbound,
	}
	router := &Router{
		ctx:            ctx,
		logger:         log.NewNOPFactory().Logger(),
		dns:            dns,
		rules:          []adapter.Rule{guardRejectCIDR(t, "198.51.100.0/24")},
		ruleNeedsPaths: []bool{false},
		outbound:       manager,
	}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	guard.bindSessionOutbound(oldOutbound, []adapter.Outbound{oldOutbound})
	domain := M.Socksaddr{Fqdn: "provider.example", Port: 443}
	require.True(t, guard.permits(domain))
	require.True(t, guard.permits(domain))

	// The DNS answer changes without advancing the DNS generation, and a
	// provider replaces the outbound under the same tag. Without the outbound
	// topology stamp the old cached allow would still hand out the old pinned
	// address (or return true without re-reading policy). The generation change
	// must force a fresh decision, which now sees the reject rule.
	dns.setAnswer("provider.example", "198.51.100.7")
	manager.byTag["direct"] = newOutbound
	manager.def = newOutbound
	require.False(t, guard.permits(domain),
		"a same-tag provider generation change must invalidate cached authorization")
	require.Error(t, guard.rejectErr)
}

// The pointer-change test above uses a map-backed manager stub. This variant
// drives the production outbound.Manager ReplaceOwned publication path: the
// provider replaces the node under the SAME tag, so only object identity (not
// a tag or selector revision) changes.
func TestPacketDestinationGuardProviderRealManagerSameTagReplacementInvalidatesCache(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"provider-real.example": {netip.MustParseAddr("203.0.113.10")},
	}}
	manager := outbound.NewManager(guardTopologyRegistry{}, nil, "")
	logger := log.NewNOPFactory().Logger()
	require.NoError(t, manager.Create(ctx, nil, logger, "direct", "guard-topology", nil))
	oldOutbound, loaded := manager.Outbound("direct")
	require.True(t, loaded)
	routeAction := option.RuleAction{
		Action:       C.RuleActionTypeRoute,
		RouteOptions: option.RouteActionOptions{Outbound: "direct"},
	}
	router := &Router{
		ctx:            ctx,
		logger:         logger,
		dns:            dns,
		rules:          []adapter.Rule{guardCIDRRule(t, "203.0.113.0/24", routeAction), guardRejectCIDR(t, "198.51.100.0/24")},
		ruleNeedsPaths: []bool{false, false},
		outbound:       manager,
	}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	guard.bindSessionOutbound(oldOutbound, []adapter.Outbound{oldOutbound})
	domain := M.Socksaddr{Fqdn: "provider-real.example", Port: 443}
	require.True(t, guard.permits(domain))
	require.True(t, guard.permits(domain))

	dns.setAnswer("provider-real.example", "198.51.100.7")
	require.NoError(t, manager.ReplaceOwned(ctx, nil, logger, "direct", "guard-topology", nil, "provider"))
	newOutbound, loaded := manager.Outbound("direct")
	require.True(t, loaded)
	require.NotSame(t, oldOutbound, newOutbound, "the provider must publish a new object under the same tag")
	require.False(t, guard.permits(domain),
		"a real provider same-tag replacement must invalidate the cached authorization")
	require.Error(t, guard.rejectErr)
}
