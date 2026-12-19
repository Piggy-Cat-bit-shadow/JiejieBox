package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

type reviewGraphOutbound struct {
	adapter.Outbound
	tag string
	dns []string
}

func (o *reviewGraphOutbound) Tag() string                      { return o.tag }
func (o *reviewGraphOutbound) Type() string                     { return "review" }
func (o *reviewGraphOutbound) References() ([]string, []string) { return nil, o.dns }
func (o *reviewGraphOutbound) SetKeepIdleConnections(bool)      {}
func (o *reviewGraphOutbound) CloseIdleConnections()            {}

type reviewGraphDNS struct {
	adapter.DNSTransport
	tag      string
	outbound string
}

func (d *reviewGraphDNS) Tag() string                      { return d.tag }
func (d *reviewGraphDNS) Type() string                     { return "review" }
func (d *reviewGraphDNS) Dependencies() []string           { return nil }
func (d *reviewGraphDNS) References() ([]string, []string) { return []string{d.outbound}, nil }
func (d *reviewGraphDNS) SetKeepIdleConnections(bool)      {}
func (d *reviewGraphDNS) CloseIdleConnections()            {}

type reviewGraphOutbounds struct{ reuseTestOutboundManager }

func (m *reviewGraphOutbounds) Outbound(tag string) (adapter.Outbound, bool) {
	for _, o := range m.outbounds {
		if o.Tag() == tag {
			return o, true
		}
	}
	return nil, false
}
func (m *reviewGraphOutbounds) Default() adapter.Outbound { return m.outbounds[0] }

type reviewGraphDNSs struct{ reuseTestDNSTransportManager }

func (m *reviewGraphDNSs) Transport(tag string) (adapter.DNSTransport, bool) {
	for _, d := range m.transports {
		if d.Tag() == tag {
			return d, true
		}
	}
	return nil, false
}
func (m *reviewGraphDNSs) Default() adapter.DNSTransport { return m.transports[0] }

func TestReviewReferenceWalkDrainsBothQueues(t *testing.T) {
	selected := &reviewGraphOutbound{tag: "selected"}
	tail := &reviewGraphOutbound{tag: "tail", dns: []string{"tail-dns"}}
	orphan := &reviewGraphOutbound{tag: "orphan"}
	defaultDNS := &reviewGraphDNS{tag: "default"}
	associated := &reviewGraphDNS{tag: "associated", outbound: "tail"}
	tailDNS := &reviewGraphDNS{tag: "tail-dns"}
	unused := &reviewGraphDNS{tag: "unused"}
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), &reviewGraphOutbounds{reuseTestOutboundManager{outbounds: []adapter.Outbound{selected, tail, orphan}}})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &reviewGraphDNSs{reuseTestDNSTransportManager{transports: []adapter.DNSTransport{defaultDNS, associated, tailDNS, unused}}})
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &reuseTestEndpointManager{})
	ctx = service.ContextWith[adapter.InboundManager](ctx, &reuseTestInboundManager{})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})
	opts := option.Options{}
	opts.Outbounds = []option.Outbound{
		{Tag: "selected", Options: &option.HTTPOutboundOptions{DialerOptions: option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{DomainResolver: &option.DomainResolveOptions{Server: "associated"}}}}},
		{Tag: "orphan", Options: &option.HTTPOutboundOptions{DialerOptions: option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{DomainResolver: &option.DomainResolveOptions{Server: "unused"}}}}},
	}
	m := NewReferenceManager(ctx, log.NewNOPFactory().Logger(), opts)
	m.update()
	for _, node := range []interface{ Tag() string }{selected, defaultDNS, associated, tail, tailDNS} {
		if !m.keepIdle[node] {
			t.Errorf("reachable %q got keep=false", node.Tag())
		}
	}
	if m.keepIdle[orphan] || m.keepIdle[unused] {
		t.Error("unreachable owner or its resolver got keep=true")
	}
}
