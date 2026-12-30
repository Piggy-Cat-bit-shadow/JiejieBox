package httpclient

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
)

// creationAdmission bounds one physical transport creation this package owns.
//
// It is the process admission hook (common/resourceguard) reduced to the one thing this package
// needs: "create, or be refused". A nil hook admits everything, which is what every platform without
// a process budget gets.
type creationAdmission func(ctx context.Context, create func(context.Context) error) error

// newDialerReferenceCollector is a seam for the ownership tests. Production always installs the
// adapter collector; a transport may return only after handing its collector to ManagedTransport.
var newDialerReferenceCollector = adapter.WithDialerReferenceCollector

// h3AdmissionFromContext returns the hook when the construction context carries a guard.
func h3AdmissionFromContext(ctx context.Context) creationAdmission {
	guard := resourceguard.FromContext(ctx)
	if guard == nil {
		return nil
	}
	return func(admitCtx context.Context, create func(context.Context) error) error {
		return guard.AdmitCreation(admitCtx, "httpclient/h3", create)
	}
}

func NewTransport(ctx context.Context, logger logger.ContextLogger, tag string, options option.HTTPClientOptions) (*ManagedTransport, error) {
	// Validate BEFORE any dialer, TLS config or transport is built, so a 65536
	// ceiling that would otherwise wrap to 0 (removing the cap) fails at
	// configuration load and leaves nothing half-constructed behind.
	if err := option.ValidateQUICOptions(options.HTTP2Options, options.HTTP3Options); err != nil {
		return nil, err
	}
	admission := h3AdmissionFromContext(ctx)
	// The Box's QUIC receive-window policy, resolved ONCE from the construction context. Every
	// HTTP/3 transport this client rebuilds gets the same policy; the factory below closes over it,
	// so a rebuild after a network change cannot silently fall back to the library defaults.
	receiveWindows, hasReceiveWindows := quicpolicy.FromContext(ctx)
	dialerCtx, dialerReferences := newDialerReferenceCollector(ctx)
	rawDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:                 dialerCtx,
		Options:                 options.DialerOptions,
		RemoteIsDomain:          true,
		DirectResolver:          options.DirectResolver,
		ResolverOnDetour:        options.ResolveOnDetour,
		NewDialer:               options.ResolveOnDetour,
		DisableEmptyDirectCheck: options.DisableEmptyDirectCheck,
		DefaultOutbound:         options.DefaultOutbound,
	})
	if err != nil {
		dialerReferences.Release()
		return nil, err
	}
	headers := options.Headers.Build()
	host := headers.Get("Host")
	headers.Del("Host")
	var domainResolver string
	if options.DialerOptions.DomainResolver != nil {
		domainResolver = options.DialerOptions.DomainResolver.Server
	}

	var cheapRebuild bool
	switch options.Engine {
	case C.TLSEngineApple:
		err = validateAppleTransport(ctx, options)
		if err != nil {
			dialerReferences.Release()
			return nil, err
		}
		return &ManagedTransport{
			headers:          headers,
			host:             host,
			tag:              tag,
			detour:           options.Detour,
			domainResolver:   domainResolver,
			defaultOutbound:  options.DefaultOutbound,
			dialerReferences: dialerReferences,
			factory: func() (innerTransport, error) {
				return newAppleTransport(ctx, logger, rawDialer, options)
			},
		}, nil
	case "", C.TLSEngineGo:
		cheapRebuild = true
	default:
		dialerReferences.Release()
		return nil, E.New("unknown HTTP engine: ", options.Engine)
	}
	tlsOptions := common.PtrValueOrDefault(options.TLS)
	tlsOptions.Enabled = true
	baseTLSConfig, err := tls.NewClientWithOptions(tls.ClientOptions{
		Context:              ctx,
		Logger:               logger,
		Options:              tlsOptions,
		AllowEmptyServerName: true,
	})
	if err != nil {
		dialerReferences.Release()
		return nil, err
	}
	inner, err := newTransport(rawDialer, baseTLSConfig, options, receiveWindows, hasReceiveWindows, admission)
	if err != nil {
		dialerReferences.Release()
		return nil, err
	}
	managedTransport := &ManagedTransport{
		cheapRebuild:     cheapRebuild,
		headers:          headers,
		host:             host,
		tag:              tag,
		detour:           options.Detour,
		domainResolver:   domainResolver,
		defaultOutbound:  options.DefaultOutbound,
		dialerReferences: dialerReferences,
		factory: func() (innerTransport, error) {
			return newTransport(rawDialer, baseTLSConfig, options, receiveWindows, hasReceiveWindows, admission)
		},
	}
	managedTransport.epoch.Store(&transportEpoch{transport: inner})
	return managedTransport, nil
}

func newTransport(rawDialer N.Dialer, baseTLSConfig tls.Config, options option.HTTPClientOptions, receiveWindows quicpolicy.ReceiveWindows, hasReceiveWindows bool, admission creationAdmission) (innerTransport, error) {
	version := options.Version
	if version == 0 {
		version = 2
	}
	fallbackDelay := time.Duration(options.DialerOptions.FallbackDelay)
	if fallbackDelay == 0 {
		fallbackDelay = 300 * time.Millisecond
	}
	var transport innerTransport
	var err error
	switch version {
	case 1:
		transport = newHTTP1Transport(rawDialer, baseTLSConfig)
	case 2:
		if options.DisableVersionFallback {
			transport, err = newHTTP2Transport(rawDialer, baseTLSConfig, options.HTTP2Options)
		} else {
			transport, err = newHTTP2FallbackTransport(rawDialer, baseTLSConfig, options.HTTP2Options)
		}
	case 3:
		if baseTLSConfig != nil {
			_, err = baseTLSConfig.STDConfig()
			if err != nil {
				return nil, err
			}
		}
		if options.DisableVersionFallback {
			transport, err = newHTTP3Transport(rawDialer, baseTLSConfig, options.HTTP3Options, receiveWindows, hasReceiveWindows, admission)
		} else {
			var h2Fallback innerTransport
			h2Fallback, err = newHTTP2FallbackTransport(rawDialer, baseTLSConfig, options.HTTP2Options)
			if err != nil {
				return nil, err
			}
			transport, err = newHTTP3FallbackTransport(rawDialer, baseTLSConfig, h2Fallback, options.HTTP3Options, receiveWindows, hasReceiveWindows, fallbackDelay, admission)
		}
	default:
		return nil, E.New("unknown HTTP version: ", version)
	}
	if err != nil {
		return nil, err
	}
	return transport, nil
}
