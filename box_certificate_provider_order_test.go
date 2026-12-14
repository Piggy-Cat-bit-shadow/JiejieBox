//go:build with_tailscale && with_acme

package box_test

// The unified certificate provider resolution happens while endpoints and inbounds are
// constructed, so Box.New must create the configured certificate providers first. The tailscale
// provider resolves its endpoint at StartStateInitialize (the endpoint is constructed after the
// provider), and an inbound TLS reference resolves its shared provider while the inbound is built.

import (
	"context"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func TestBoxCreatesCertificateProvidersBeforeEndpointsAndInbounds(t *testing.T) {
	config := `{
  "log": {"disabled": true},
  "certificate_providers": [
    {"type": "tailscale", "tag": "tailscale-cert", "endpoint": "tailscale"}
  ],
  "endpoints": [
    {"type": "tailscale", "tag": "tailscale", "state_directory": "box-test-certificate-provider-state"}
  ],
  "inbounds": [
    {"type": "mixed", "tag": "mixed", "listen": "127.0.0.1", "listen_port": 0,
     "tls": {"enabled": true, "certificate_provider": "tailscale-cert"}}
  ],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`
	ctx := include.Context(context.Background())
	options, decodeErr := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, decodeErr)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })

	manager := service.FromContext[adapter.CertificateProviderManager](ctx)
	require.NotNil(t, manager)
	provider, found := manager.Get("tailscale-cert")
	require.True(t, found, "the shared provider must be addressable when the inbound resolves it")
	require.Equal(t, "tailscale", provider.Type())

	scope := adapter.NewScope(ctx, log.NewNOPFactory().NewLogger("certificate-provider"))
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope),
		"the tailscale provider must resolve its endpoint at initialize, after Box.New created it")
	require.NoError(t, scope.Close())
}

func TestBoxResolvesAnInlineCertificateProviderFromAnInbound(t *testing.T) {
	config := `{
  "log": {"disabled": true},
  "inbounds": [
    {"type": "mixed", "tag": "mixed", "listen": "127.0.0.1", "listen_port": 0,
     "tls": {"enabled": true, "certificate_provider": {
       "type": "acme", "domain": ["example.test"],
       "disable_http_challenge": true, "disable_tls_alpn_challenge": true
     }}}
  ],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`
	ctx := include.Context(context.Background())
	options, decodeErr := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, decodeErr)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })

	manager := service.FromContext[adapter.CertificateProviderManager](ctx)
	require.NotNil(t, manager)
	providers := manager.CertificateProviders()
	require.Len(t, providers, 1, "the inline provider must be registered with the manager")
	require.Equal(t, "acme", providers[0].Type())
	require.Empty(t, providers[0].Tag())
	_, found := manager.Get("")
	require.False(t, found, "an inline provider is not addressable by a shared tag")
}
