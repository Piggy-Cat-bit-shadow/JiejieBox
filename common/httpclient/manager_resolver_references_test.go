package httpclient

import (
	"context"
	"testing"

	"github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

type resolverReferenceDNSTransport struct {
	tag string
}

func (t *resolverReferenceDNSTransport) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (t *resolverReferenceDNSTransport) Type() string                                   { return "test-dns" }
func (t *resolverReferenceDNSTransport) Tag() string                                    { return t.tag }
func (t *resolverReferenceDNSTransport) Dependencies() []string                         { return nil }
func (t *resolverReferenceDNSTransport) Reset()                                         {}
func (t *resolverReferenceDNSTransport) Exchange(context.Context, *dns.Msg) (*dns.Msg, error) {
	return nil, nil
}
func (t *resolverReferenceDNSTransport) ExchangeAsync(context.Context, *dns.Msg, func(*dns.Msg, error)) {
}

type resolverReferenceDNSManager struct {
	adapter.DNSTransportManager
	transport adapter.DNSTransport
}

func (m *resolverReferenceDNSManager) Transports() []adapter.DNSTransport {
	return []adapter.DNSTransport{m.transport}
}
func (m *resolverReferenceDNSManager) Transport(tag string) (adapter.DNSTransport, bool) {
	if tag == m.transport.Tag() {
		return m.transport, true
	}
	return nil, false
}
func (m *resolverReferenceDNSManager) Default() adapter.DNSTransport { return m.transport }

type resolverReferenceOutboundManager struct {
	adapter.OutboundManager
}

func TestManagerDNSResolverReferencesFollowManagedTransports(t *testing.T) {
	dnsManager := &resolverReferenceDNSManager{transport: &resolverReferenceDNSTransport{tag: "client-dns"}}
	ctx := service.ContextWith[adapter.DNSTransportManager](context.Background(), dnsManager)
	ctx = service.ContextWith[adapter.OutboundManager](ctx, &resolverReferenceOutboundManager{})

	transport, err := NewTransport(ctx, logger.NOP(), "client-a", option.HTTPClientOptions{
		Version:         2,
		DefaultOutbound: true,
		DialerOptions: option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{
			DomainResolver: &option.DomainResolveOptions{Server: "client-dns"},
		}},
	})
	require.NoError(t, err)

	manager := NewManager(ctx, logger.NOP(), nil, "")
	require.Empty(t, manager.DNSResolverReferences(), "no managed transport means no DNS reference")
	manager.trackTransport(transport)
	require.Equal(t, []string{"client-dns"}, manager.DNSResolverReferences(),
		"the managed transport must publish the resolver it actually passed to its dialer")
	require.NoError(t, manager.close())
	require.Empty(t, manager.DNSResolverReferences(), "closing the manager must drop the resolver edge")
}
