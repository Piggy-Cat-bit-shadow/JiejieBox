package tls

// The TLS server no longer owns a certificate provider wrapper: it resolves the provider through
// CertificateProviderManager.Resolve and leaves start/close to the manager's lifecycle. These tests
// pin the three observable consequences of that ownership change: resolution happens at
// construction, the TLS config's Start/Close never drives the provider lifecycle, and an ACME
// provider's challenge ALPN is still merged into the server ALPN list.

import (
	"context"
	"crypto/tls"
	"errors"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type resolvedTestProvider struct {
	providerType string
	providerTag  string
	started      int
	closed       int
	certificates int
}

func (p *resolvedTestProvider) Type() string { return p.providerType }
func (p *resolvedTestProvider) Tag() string  { return p.providerTag }

func (p *resolvedTestProvider) Start(_ adapter.StartStage, scope *adapter.Scope) error {
	p.started++
	if scope != nil {
		scope.Add(func() error {
			p.closed++
			return nil
		})
	}
	return nil
}

func (p *resolvedTestProvider) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	p.certificates++
	return nil, errors.New("test provider has no certificate")
}

type resolvedACMETestProvider struct {
	*resolvedTestProvider
	nextProtos []string
}

func (p *resolvedACMETestProvider) GetACMENextProtos() []string {
	return p.nextProtos
}

type resolvedTestManager struct {
	resolveCalls int
	options      *option.CertificateProviderOptions
	provider     adapter.CertificateProviderService
	resolveErr   error
}

func (m *resolvedTestManager) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (m *resolvedTestManager) CertificateProviders() []adapter.CertificateProviderService {
	return nil
}

func (m *resolvedTestManager) Get(string) (adapter.CertificateProviderService, bool) {
	return nil, false
}

func (m *resolvedTestManager) Create(context.Context, log.ContextLogger, string, string, any) error {
	return nil
}

func (m *resolvedTestManager) Resolve(_ context.Context, _ log.ContextLogger, options *option.CertificateProviderOptions) (adapter.CertificateProviderService, error) {
	m.resolveCalls++
	m.options = options
	if m.resolveErr != nil {
		return nil, m.resolveErr
	}
	return m.provider, nil
}

func newResolvedTestContext(manager adapter.CertificateProviderManager) context.Context {
	ctx := service.ContextWithDefaultRegistry(context.Background())
	return service.ContextWith[adapter.CertificateProviderManager](ctx, manager)
}

// TestSTDServerResolvesTheCertificateProviderAtConstruction pins eager resolution for a shared
// reference, the GetCertificate wiring, and that the TLS config does not own provider lifecycle.
func TestSTDServerResolvesTheCertificateProviderAtConstruction(t *testing.T) {
	provider := &resolvedTestProvider{providerType: "fake", providerTag: "edge"}
	manager := &resolvedTestManager{provider: provider}
	ctx := newResolvedTestContext(manager)

	serverConfig, err := NewSTDServer(ctx, log.NewNOPFactory().NewLogger("certificate-provider"),
		option.InboundTLSOptions{
			Enabled:             true,
			CertificateProvider: &option.CertificateProviderOptions{Tag: "edge"},
		})
	require.NoError(t, err)
	require.Equal(t, 1, manager.resolveCalls, "the provider must resolve while the TLS config is built")
	require.Equal(t, "edge", manager.options.Tag)
	require.True(t, manager.options.IsShared())

	stdConfig, err := serverConfig.STDConfig()
	require.NoError(t, err)
	require.NotNil(t, stdConfig.GetCertificate)
	_, certErr := stdConfig.GetCertificate(&tls.ClientHelloInfo{ServerName: "example.test"})
	require.ErrorContains(t, certErr, "test provider has no certificate")
	require.Equal(t, 1, provider.certificates)

	require.NoError(t, serverConfig.Start())
	require.Equal(t, 0, provider.started, "the manager owns provider start, not the TLS config")
	require.NoError(t, serverConfig.Close())
	require.Equal(t, 0, provider.closed, "the provider's shared lifecycle is not closed by one TLS config")
}

// TestSTDServerResolvesAnInlineCertificateProvider pins that inline options also go through
// Resolve instead of a TLS-local wrapper, including the constructor error propagation.
func TestSTDServerResolvesAnInlineCertificateProvider(t *testing.T) {
	provider := &resolvedTestProvider{providerType: "fake"}
	manager := &resolvedTestManager{provider: provider}
	ctx := newResolvedTestContext(manager)

	serverConfig, err := NewSTDServer(ctx, log.NewNOPFactory().NewLogger("certificate-provider"),
		option.InboundTLSOptions{
			Enabled: true,
			CertificateProvider: &option.CertificateProviderOptions{
				Type:    "fake",
				Options: struct{}{},
			},
		})
	require.NoError(t, err)
	require.Equal(t, 1, manager.resolveCalls)
	require.Equal(t, "fake", manager.options.Type)
	require.False(t, manager.options.IsShared())
	require.NoError(t, serverConfig.Start())
	require.Equal(t, 0, provider.started)
	require.NoError(t, serverConfig.Close())
	require.Equal(t, 0, provider.closed)

	missingManager, err := NewSTDServer(context.Background(), log.NewNOPFactory().NewLogger("certificate-provider"),
		option.InboundTLSOptions{
			Enabled:             true,
			CertificateProvider: &option.CertificateProviderOptions{Tag: "edge"},
		})
	require.Nil(t, missingManager)
	require.ErrorContains(t, err, "missing certificate provider manager in context")
}

// TestSTDServerMergesACMENextProtosWithoutStartingProvider pins the fork's ACME ALPN handling: an
// ACME provider's challenge protocol is prepended and hidden from NextProtos while the provider
// itself is still started by the manager, not by STDServerConfig.Start.
func TestSTDServerMergesACMENextProtosWithoutStartingProvider(t *testing.T) {
	provider := &resolvedACMETestProvider{
		resolvedTestProvider: &resolvedTestProvider{providerType: "acme", providerTag: "edge"},
		nextProtos:           []string{"acme-tls/1"},
	}
	manager := &resolvedTestManager{provider: provider}
	ctx := newResolvedTestContext(manager)

	serverConfig, err := NewSTDServer(ctx, log.NewNOPFactory().NewLogger("certificate-provider"),
		option.InboundTLSOptions{
			Enabled:             true,
			CertificateProvider: &option.CertificateProviderOptions{Tag: "edge"},
			ALPN:                []string{"h2"},
		})
	require.NoError(t, err)
	typed, isTyped := serverConfig.(*STDServerConfig)
	require.True(t, isTyped)
	require.NoError(t, typed.Start())
	require.Equal(t, 0, provider.started)
	require.Equal(t, []string{"h2"}, typed.NextProtos())
	stdConfig, err := typed.STDConfig()
	require.NoError(t, err)
	require.Equal(t, []string{"acme-tls/1", "h2"}, stdConfig.NextProtos)
	require.NoError(t, typed.Close())
}
