package dialer

// WP-DIAG-FACTS (L12) - channel 2 of 3: the dialer's power ATTRIBUTION.
//
// `dialAttribution` (common/dialer/default.go) is what carries a flow's facts into the power report:
// it copies the rule, the outbound, the chain and the DNS transport out of the inbound metadata and
// resolves the two type names from the managers. The route layer writes those facts
// (route/route.go:238/536); this is the reader, and the row's question is whether it drops anything.
//
// The test hands `dialAttribution` a metadata value populated with the SAME fact values the route-side
// test captures (a rule string, an outbound tag, a chain, an inbound, a domain, a DNS transport), then
// asserts each one comes out verbatim, plus the two resolved type names that only the managers know.
// The reversal of Chain is asserted explicitly: attribution publishes the chain outermost-last, and a
// reader that assumed the metadata order would misreport which object carried the flow.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/powerreport"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// attributeDNSTransport is a DNS transport that knows only what the attribution asks for.
type attributeDNSTransport struct {
	adapter.DNSTransport
	tag           string
	transportType string
}

func (t *attributeDNSTransport) Tag() string  { return t.tag }
func (t *attributeDNSTransport) Type() string { return t.transportType }

// attributeDNSTransportManager resolves one transport by tag.
type attributeDNSTransportManager struct {
	adapter.DNSTransportManager
	transport adapter.DNSTransport
}

func (m *attributeDNSTransportManager) Transport(string) (adapter.DNSTransport, bool) {
	return m.transport, m.transport != nil
}

// attributeOutboundManager resolves one outbound by tag.
type attributeOutboundManager struct {
	adapter.OutboundManager
	outbound adapter.Outbound
}

func (m *attributeOutboundManager) Outbound(string) (adapter.Outbound, bool) {
	return m.outbound, m.outbound != nil
}

func TestTheDialerAttributionCarriesEveryFlowFactTheRouterWrote(t *testing.T) {
	outbound := &directTestOutbound{tag: "proxy"}
	transport := &attributeDNSTransport{tag: "remote-a", transportType: "udp"}
	subject := &DefaultDialer{
		outboundManager:     &attributeOutboundManager{outbound: outbound},
		dnsTransportManager: &attributeDNSTransportManager{transport: transport},
	}

	// The values are the ones the route-side test (route/route_rule_channel_test.go) reads back out
	// of the flow metadata: same rule text, same outbound tag. They are written here instead of
	// imported because the two channels are different packages by design; the EQUIVALENCE is the
	// verbatim copy, which is what the assertions below check.
	const ruleString = "route(domain=[\"candidate.example\"],outbound=proxy)"

	ctx, metadata := adapter.ExtendContext(context.Background())
	ctx = adapter.ContextWithDNSTransportTag(ctx, "remote-a")
	metadata.Inbound = "tun-in"
	metadata.InboundType = "tun"
	metadata.Network = "tcp"
	metadata.Source = M.ParseSocksaddrHostPort("192.168.1.2", 40000)
	metadata.Domain = "candidate.example"
	metadata.Protocol = "tls"
	metadata.RouteRule = ruleString
	// Two different outbound facts, and the attribution carries the SECOND one: RouteOutbound is what
	// the route layer selected, Outbound is the object that actually carried the flow (a group's
	// chosen member sets it on the way in). The power report attributes usage to the carrier, so the
	// test states both and asserts which one the attribution publishes.
	metadata.RouteOutbound = "proxy"
	metadata.Outbound = "proxy/member-2"
	metadata.OutboundChain = []adapter.Outbound{
		&directTestOutbound{tag: "outer-proxy"},
		&directTestOutbound{tag: "proxy/member-2"},
	}
	metadata.Destination = M.ParseSocksaddrHostPort("203.0.113.9", 443)
	// The destination the caller asked for is the NAME; the metadata destination was rewritten by a
	// rule, so attribution has to carry both and label the second one "server".
	destination := M.ParseSocksaddrHostPort("candidate.example", 443)

	attribution := subject.dialAttribution(ctx, destination)
	require.NotNil(t, attribution)

	require.Equal(t, ruleString, attribution.Rule, "the matched rule must survive the copy verbatim")
	require.Equal(t, "proxy/member-2", attribution.Outbound,
		"the attribution names the object that CARRIED the flow, not the tag the route layer selected")
	require.NotEqual(t, metadata.RouteOutbound, attribution.Outbound,
		"RouteOutbound and Outbound are different facts; collapsing them would misattribute the carrier")
	require.Equal(t, []string{"proxy/member-2", "outer-proxy"}, attribution.Chain,
		"the chain is published outermost-LAST; the metadata order is the opposite")
	require.Equal(t, "direct", attribution.OutboundType,
		"the type is resolved from the manager, because the metadata carries the tag only")
	require.Equal(t, "remote-a", attribution.DNS)
	require.Equal(t, "udp", attribution.DNSType)
	require.Equal(t, "tun-in", attribution.Inbound)
	require.Equal(t, "tun", attribution.InboundType)
	require.Equal(t, "tcp", attribution.Network)
	require.Equal(t, "192.168.1.2:40000", attribution.Source)
	require.Equal(t, "candidate.example", attribution.Domain)
	require.Equal(t, "tls", attribution.Protocol)
	require.Equal(t, "203.0.113.9:443", attribution.Destination)
	require.Equal(t, "candidate.example:443", attribution.Server,
		"the caller's destination is kept as `server` once the metadata one was rewritten")
}

// TestTheDialerAttributionKeepsTheRuleForPacketFlowsToo is the packet half. The route layer writes the
// rule on both entries; an attribution that only carried it for streams would make the power report
// disagree with itself depending on the transport.
func TestTheDialerAttributionKeepsTheRuleForPacketFlowsToo(t *testing.T) {
	outbound := &directTestOutbound{tag: "proxy"}
	subject := &DefaultDialer{outboundManager: &attributeOutboundManager{outbound: outbound}}

	ctx, metadata := adapter.ExtendContext(context.Background())
	metadata.Network = "udp"
	metadata.RouteRule = "route(domain=[\"candidate.example\"],outbound=proxy)"
	metadata.RouteOutbound = "proxy"
	metadata.Outbound = "proxy"
	destination := M.ParseSocksaddrHostPort("candidate.example", 443)

	attribution := subject.dialAttribution(ctx, destination)
	require.Equal(t, metadata.RouteRule, attribution.Rule)
	require.Equal(t, "proxy", attribution.Outbound)
	require.Equal(t, "direct", attribution.OutboundType)
	require.Nil(t, attribution.Process, "no process was supplied, and none may be invented")
}

// TestTheDialerAttributionWithoutMetadataStillNamesTheDestination is the control: a flow with no
// inbound metadata (a dial the router did not route) must still produce the destination, so an empty
// attribution cannot be mistaken for "the facts were dropped".
func TestTheDialerAttributionWithoutMetadataStillNamesTheDestination(t *testing.T) {
	subject := &DefaultDialer{}
	attribution := subject.dialAttribution(context.Background(), M.ParseSocksaddrHostPort("example.com", 53))
	require.NotNil(t, attribution)
	require.Equal(t, "example.com:53", attribution.Destination)
	require.Empty(t, attribution.Rule)
}

// Compile-time pin: the attribution type is what the power report records, so a rename there must not
// silently detach this channel from the report it feeds.
var _ = func() *powerreport.Attribution {
	return (&DefaultDialer{}).dialAttribution(context.Background(), M.Socksaddr{})
}
