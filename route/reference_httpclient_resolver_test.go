package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// A managed HTTP client can name its own DNS transport through DialerOptions.DomainResolver. It
// really passes that resolver to dialer.NewWithOptions (common/httpclient/client.go), so the DNS
// transport is a live reference; without it ReferenceManager marks the transport unreferenced and
// turns its idle pool off on every pass.
func TestHTTPClientManagedTransportKeepsItsDomainResolverReferenced(t *testing.T) {
	defaultDNS := &reviewGraphDNS{tag: "default-dns"}
	resolver := &reviewGraphDNS{tag: "http-client-dns"}
	unused := &reviewGraphDNS{tag: "unused-dns"}

	ctx := service.ContextWith[adapter.DNSTransportManager](context.Background(),
		&reviewGraphDNSs{reuseTestDNSTransportManager{transports: []adapter.DNSTransport{defaultDNS, resolver, unused}}})
	defaultOutbound := &reviewGraphOutbound{tag: "default-outbound"}
	ctx = service.ContextWith[adapter.OutboundManager](ctx, &reviewGraphOutbounds{
		reuseTestOutboundManager{outbounds: []adapter.Outbound{defaultOutbound}},
	})
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &reuseTestEndpointManager{})
	ctx = service.ContextWith[adapter.InboundManager](ctx, &reuseTestInboundManager{})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})
	httpClientManager := httpclient.NewManager(ctx, log.NewNOPFactory().NewLogger("http-client"), nil, "")
	ctx = service.ContextWith[adapter.HTTPClientManager](ctx, httpClientManager)
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	require.NoError(t, httpClientManager.Start(adapter.StartStateStart, scope))

	_, err := httpClientManager.ResolveTransport(ctx, log.NewNOPFactory().NewLogger("test"),
		option.HTTPClientOptions{
			Version:         2,
			DefaultOutbound: true,
			DialerOptions: option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{
				DomainResolver: &option.DomainResolveOptions{Server: "http-client-dns"},
			}},
		})
	require.NoError(t, err)

	reference := NewReferenceManager(ctx, log.NewNOPFactory().NewLogger("reference"), option.Options{})
	reference.update()

	require.True(t, reference.keepIdle[resolver],
		"the DNS transport named by a managed HTTP client's domain_resolver must be referenced")
	require.False(t, reference.keepIdle[unused], "an unrelated DNS transport stays unreferenced")

	// Destroying the manager's managed transports (scope close) drops the reference with the
	// transport list; a stale resolver must not remain pinned after the owner is gone.
	require.NoError(t, scope.Close())
	reference.update()
	require.False(t, reference.keepIdle[resolver],
		"the resolver edge must disappear when the managed HTTP client owner is destroyed")
}
