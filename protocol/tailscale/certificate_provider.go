//go:build with_tailscale

package tailscale

import (
	"context"
	"crypto/tls"
	"net"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/tailscale/client/local"
)

func RegisterCertificateProvider(registry *certificate.Registry) {
	certificate.Register[option.TailscaleCertificateProviderOptions](registry, C.TypeTailscale, NewCertificateProvider)
}

var _ adapter.CertificateProviderService = (*CertificateProvider)(nil)

type CertificateProvider struct {
	certificate.Adapter
	endpointTag     string
	endpointManager adapter.EndpointManager
	endpoint        *Endpoint
	dialer          N.Dialer
	localClient     *local.Client
}

func NewCertificateProvider(ctx context.Context, _ log.ContextLogger, tag string, options option.TailscaleCertificateProviderOptions) (adapter.CertificateProviderService, error) {
	if options.Endpoint == "" {
		return nil, E.New("missing tailscale endpoint tag")
	}
	providerDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:        ctx,
		Options:        option.DialerOptions{},
		RemoteIsDomain: true,
	})
	if err != nil {
		return nil, E.Cause(err, "create tailscale certificate provider dialer")
	}
	return &CertificateProvider{
		Adapter:         certificate.NewAdapter(C.TypeTailscale, tag),
		endpointTag:     options.Endpoint,
		endpointManager: service.FromContext[adapter.EndpointManager](ctx),
		dialer:          providerDialer,
	}, nil
}

// References publishes the Tailscale endpoint this certificate provider depends on. The endpoint
// manager walk reads the newer two-valued shape; without this method the provider never got the
// endpoint's keep/reset decision because no edge existed from the certificate provider.
func (p *CertificateProvider) References() ([]string, []string) {
	return []string{p.endpointTag}, nil
}

func (p *CertificateProvider) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		if p.endpointManager == nil {
			return E.New("missing endpoint manager in context")
		}
		rawEndpoint, loaded := p.endpointManager.Get(p.endpointTag)
		if !loaded {
			return E.New("endpoint not found: ", p.endpointTag)
		}
		endpoint, isTailscale := rawEndpoint.(*Endpoint)
		if !isTailscale {
			return E.New("endpoint is not Tailscale: ", p.endpointTag)
		}
		p.endpoint = endpoint
	case adapter.StartStateStart:
		if p.endpoint == nil {
			return E.New("endpoint not initialized: ", p.endpointTag)
		}
		localClient, err := p.endpoint.Server().LocalClient()
		if err != nil {
			return E.Cause(err, "initialize tailscale local client for endpoint ", p.endpointTag)
		}
		originalDial := localClient.Dial
		localClient.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if originalDial != nil && addr == "local-tailscaled.sock:80" {
				return originalDial(ctx, network, addr)
			}
			return p.dialer.DialContext(ctx, network, M.ParseSocksaddr(addr))
		}
		p.localClient = localClient
	}
	return nil
}

func (p *CertificateProvider) GetCertificate(clientHello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	localClient := p.localClient
	if localClient == nil {
		return nil, E.New("Tailscale is not ready yet")
	}
	return localClient.GetCertificate(clientHello)
}
