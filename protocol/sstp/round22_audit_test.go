package sstp

// Round22 audit: SSTP had no package tests at all. The first row is the endpoint's construction
// metadata: NewClientEndpoint built its dialer with RemoteIsDomain = options.ServerIsDomain(), but
// built its adapter without the matching serverIsDomain argument. ResolvesDomainServer therefore
// stayed false for a domain server. That flag is what the cross-kind graph and the outbound
// replacement path read to decide whether this endpoint reads route.default_domain_resolver (and
// therefore whether the resolver is a dependency of this endpoint). The test constructs the real
// endpoint over a minimal NetworkManager service and checks the published answer against the
// option that the dialer was actually built from.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type round22SSTPNetworkManager struct {
	adapter.NetworkManager
}

func (round22SSTPNetworkManager) InterfaceFinder() control.InterfaceFinder {
	return control.NewDefaultInterfaceFinder()
}

func (round22SSTPNetworkManager) DefaultOptions() adapter.NetworkOptions {
	return adapter.NetworkOptions{}
}
func (round22SSTPNetworkManager) AutoDetectInterface() bool { return false }
func (round22SSTPNetworkManager) ProtectFunc() control.Func { return nil }
func (round22SSTPNetworkManager) AutoDetectInterfaceFunc() control.Func {
	return nil
}
func (round22SSTPNetworkManager) AutoRedirectOutputMark() uint32           { return 0 }
func (round22SSTPNetworkManager) AutoRedirectOutputMarkFunc() control.Func { return nil }

func TestRound22SSTPClientAdapterPublishesDomainServerMetadata(t *testing.T) {
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), round22SSTPNetworkManager{})
	logger := log.NewNOPFactory().NewLogger("sstp-round22")
	created, err := NewClientEndpoint(ctx, nil, logger, "sstp-round22", option.SSTPClientEndpointOptions{
		ServerOptions: option.ServerOptions{
			Server:     "sstp.example.com",
			ServerPort: 443,
		},
		OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
			TLS: &option.OutboundTLSOptions{
				Enabled:    true,
				ServerName: "sstp.example.com",
				Insecure:   true,
			},
		},
		Username: "round22-user",
		Password: "round22-password",
	})
	require.NoError(t, err)
	endpoint, isClient := created.(*ClientEndpoint)
	require.True(t, isClient)
	require.True(t, endpoint.ResolvesDomainServer(),
		"a domain SSTP server builds a ResolveDialer and reads default_domain_resolver; the adapter must say so")
	require.True(t, endpoint.DomainResolverReference() == "",
		"this fixture has no explicit domain_resolver, so the network default is the dependency")
}
