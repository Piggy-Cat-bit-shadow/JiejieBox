package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	adapteroutbound "github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// runtimeResolverOutbound is shaped like a provider-created protocol outbound: its
// DomainResolverReference comes from the real outbound.Adapter captured at construction, while its
// tag is not in the static option.Options.Outbounds that seeded ReferenceManager.domainResolvers.
type runtimeResolverOutbound struct {
	adapter.Outbound
	ownerAdapter adapteroutbound.Adapter
	keep         bool
}

func (o *runtimeResolverOutbound) Type() string           { return o.ownerAdapter.Type() }
func (o *runtimeResolverOutbound) Tag() string            { return o.ownerAdapter.Tag() }
func (o *runtimeResolverOutbound) Network() []string      { return o.ownerAdapter.Network() }
func (o *runtimeResolverOutbound) Dependencies() []string { return o.ownerAdapter.Dependencies() }
func (o *runtimeResolverOutbound) DomainResolverReference() string {
	return o.ownerAdapter.DomainResolverReference()
}
func (o *runtimeResolverOutbound) SetKeepIdleConnections(keep bool) { o.keep = keep }
func (o *runtimeResolverOutbound) CloseIdleConnections()            {}

// A provider-created outbound is not declared in option.Options.Outbounds. Its own resolver is
// still a live DNS edge: without it the pass marks the transport unreferenced and turns its
// keep-idle pool off (or resets a transport that cannot express keep-idle).
func TestProviderPublishedOutboundKeepsItsRuntimeDomainResolverReferenced(t *testing.T) {
	ownerAdapter := adapteroutbound.NewAdapterWithDialerOptions(
		"runtime-resolver-test", "provider/node", []string{"tcp"},
		option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{
			DomainResolver: &option.DomainResolveOptions{Server: "provider-dns"},
		}},
	)
	dynamic := &runtimeResolverOutbound{ownerAdapter: ownerAdapter}
	defaultDNS := &reviewGraphDNS{tag: "default-dns"}
	resolver := &reviewGraphDNS{tag: "provider-dns"}
	unused := &reviewGraphDNS{tag: "unused-dns"}

	ctx := service.ContextWith[adapter.OutboundManager](context.Background(),
		&reviewGraphOutbounds{reuseTestOutboundManager{outbounds: []adapter.Outbound{dynamic}}})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx,
		&reviewGraphDNSs{reuseTestDNSTransportManager{transports: []adapter.DNSTransport{defaultDNS, resolver, unused}}})
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &reuseTestEndpointManager{})
	ctx = service.ContextWith[adapter.InboundManager](ctx, &reuseTestInboundManager{})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})

	reference := NewReferenceManager(ctx, log.NewNOPFactory().Logger(), option.Options{})
	reference.update()

	require.True(t, reference.keepIdle[dynamic], "the default provider outbound is referenced")
	require.True(t, reference.keepIdle[resolver],
		"the runtime DomainResolverReference of a provider outbound must keep its DNS transport referenced")
	require.False(t, reference.keepIdle[unused], "an unrelated DNS transport stays unreferenced")
}

// A runtime replacement can carry a different resolver under the same tag. The pass must follow
// the resolver the live object publishes, not keep the resolver captured at ReferenceManager
// construction.
func TestRuntimeDomainResolverReplacesStaleConstructionTableEntry(t *testing.T) {
	ownerAdapter := adapteroutbound.NewAdapterWithDialerOptions(
		"runtime-resolver-test", "provider/node", []string{"tcp"},
		option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{
			DomainResolver: &option.DomainResolveOptions{Server: "current-dns"},
		}},
	)
	dynamic := &runtimeResolverOutbound{ownerAdapter: ownerAdapter}
	defaultDNS := &reviewGraphDNS{tag: "default-dns"}
	current := &reviewGraphDNS{tag: "current-dns"}
	stale := &reviewGraphDNS{tag: "stale-dns"}

	ctx := service.ContextWith[adapter.OutboundManager](context.Background(),
		&reviewGraphOutbounds{reuseTestOutboundManager{outbounds: []adapter.Outbound{dynamic}}})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx,
		&reviewGraphDNSs{reuseTestDNSTransportManager{transports: []adapter.DNSTransport{defaultDNS, current, stale}}})
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &reuseTestEndpointManager{})
	ctx = service.ContextWith[adapter.InboundManager](ctx, &reuseTestInboundManager{})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})

	options := option.Options{Outbounds: []option.Outbound{{
		Tag: "provider/node",
		Options: &option.HTTPOutboundOptions{DialerOptions: option.DialerOptions{
			AbstractDialerOptions: option.AbstractDialerOptions{
				DomainResolver: &option.DomainResolveOptions{Server: "stale-dns"},
			},
		}},
	}}}
	reference := NewReferenceManager(ctx, log.NewNOPFactory().Logger(), options)
	reference.update()

	require.True(t, reference.keepIdle[current],
		"the resolver published by the live object must be the referenced edge")
	require.False(t, reference.keepIdle[stale],
		"a resolver named only by the stale construction-time table must not be retained")
}
