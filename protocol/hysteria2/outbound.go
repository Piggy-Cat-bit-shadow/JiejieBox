package hysteria2

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic/hysteria"
	"github.com/sagernet/sing-quic/hysteria2"
	"github.com/sagernet/sing-quic/hysteria2/realm"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.Hysteria2OutboundOptions](registry, C.TypeHysteria2, NewOutbound)
}

var (
	_ adapter.Outbound                = (*Outbound)(nil)
	_ adapter.InterfaceUpdateListener = (*Outbound)(nil)
	_ adapter.IdleConnectionKeeper    = (*Outbound)(nil)
	_ adapter.OutboundWithMultiplex   = (*Outbound)(nil)
)

type Outbound struct {
	outbound.Adapter
	logger logger.ContextLogger
	// client is one or two family-restricted sing-quic clients (audit Q05). A single-family path
	// behaves exactly as before; a dual-stack domain races the two families on the first creation.
	client *familyCarrier
	// generation closes the publish-to-listener window: a dial that arrives after the network
	// manager advanced the epoch but before the listener closed the session closes it here first,
	// so the demand cannot attach to a session built for the previous network.
	generation *runtimecoord.GenerationGate
}

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.Hysteria2OutboundOptions) (adapter.Outbound, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, C.ErrTLSRequired
	}
	tlsServerAddress, tlsOptions, err := outboundTLSOptions(options)
	if err != nil {
		return nil, err
	}
	tlsConfig, err := tls.NewClient(ctx, logger, tlsServerAddress, tlsOptions)
	if err != nil {
		return nil, err
	}
	var salamanderPassword string
	var geckoPassword string
	var geckoMinPacketSize, geckoMaxPacketSize int
	if options.Obfs != nil {
		if options.Obfs.Password == "" {
			return nil, E.New("missing obfs password")
		}
		switch options.Obfs.Type {
		case hysteria2.ObfsTypeSalamander:
			salamanderPassword = options.Obfs.Password
		case hysteria2.ObfsTypeGecko:
			geckoPassword = options.Obfs.Password
			geckoMinPacketSize = options.Obfs.GeckoOptions.MinPacketSize
			geckoMaxPacketSize = options.Obfs.GeckoOptions.MaxPacketSize
		default:
			return nil, E.New("unknown obfs type: ", options.Obfs.Type)
		}
	}
	realmSTUNServersIsDomain := options.Realm != nil && options.Realm.STUNServersIsDomain()
	outboundDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:          ctx,
		Options:          options.DialerOptions,
		RemoteIsDomain:   options.ServerIsDomain() || realmSTUNServersIsDomain,
		ResolverOnDetour: realmSTUNServersIsDomain,
		NewDialer:        realmSTUNServersIsDomain,
	})
	if err != nil {
		return nil, err
	}
	// A dual-stack domain is the only shape where a second family can exist. A literal server has
	// one address, and realm mode takes the address from the controller, so both keep the previous
	// single-client behaviour exactly.
	var familyDialers [2]N.Dialer
	if options.ServerIsDomain() && options.Realm == nil {
		for index, strategy := range []option.DomainStrategy{
			option.DomainStrategy(C.DomainStrategyIPv4Only),
			option.DomainStrategy(C.DomainStrategyIPv6Only),
		} {
			familyOptions := options.DialerOptions
			familyOptions.DomainStrategy = strategy
			familyDialer, familyErr := dialer.NewWithOptions(dialer.Options{
				Context:        ctx,
				Options:        familyOptions,
				RemoteIsDomain: true,
			})
			if familyErr != nil {
				logger.Warn("hysteria2: cannot build the ", strategy, " family dialer, single-family carrier kept: ", familyErr)
				familyDialers = [2]N.Dialer{}
				break
			}
			familyDialers[index] = familyDialer
		}
	}
	var realmOptions *realm.Options
	if options.Realm != nil {
		var queryOptions adapter.DNSQueryOptions
		if realmSTUNServersIsDomain {
			// Checked, not assumed: `NewDialer` and `ResolverOnDetour` are set only when a realm STUN server
			// is a domain, which is the same condition this branch tests - but that coupling lives in this
			// file's option literals, not in the type system, so an unchecked assertion would turn a future
			// divergence into a panic during configuration load. Same defect class as the direct outbound's.
			resolveDialerForQueryOptions, isResolveDialer := outboundDialer.(dialer.ResolveDialer)
			if !isResolveDialer {
				return nil, E.New("hysteria2 outbound: the dialer chain did not produce a resolve dialer, which this outbound requires for its realm STUN servers; this is a defect in the dialer factory rather than in the configuration")
			}
			queryOptions = resolveDialerForQueryOptions.QueryOptions()
		}
		var httpClientTransport adapter.HTTPTransport
		httpClientTransport, err = service.FromContext[adapter.HTTPClientManager](ctx).ResolveTransport(ctx, logger, common.PtrValueOrDefault(options.Realm.HTTPClient))
		if err != nil {
			return nil, E.Cause(err, "create realm http client")
		}
		dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
		realmOptions = &realm.Options{
			ServerURL:   options.Realm.ServerURL,
			Token:       options.Realm.Token,
			RealmID:     options.Realm.RealmID,
			STUNServers: options.Realm.STUNServers,
			HTTPClient:  &http.Client{Transport: httpClientTransport},
			Resolver: func(ctx context.Context, host string, ipv4, ipv6 bool) ([]netip.Addr, error) {
				dnsOptions := queryOptions
				switch {
				case ipv4 && !ipv6:
					dnsOptions.Strategy = C.DomainStrategyIPv4Only
				case !ipv4 && ipv6:
					dnsOptions.Strategy = C.DomainStrategyIPv6Only
				}
				return dnsRouter.Lookup(ctx, host, dnsOptions)
			},
			Logger:    logger,
			IPVersion: options.Realm.IPVersion,
		}
		if options.Realm.PortMapping != nil && options.Realm.PortMapping.Enabled {
			realmOptions.PortMapping = &realm.PortMappingOptions{
				Timeout:  time.Duration(options.Realm.PortMapping.Timeout),
				Lifetime: time.Duration(options.Realm.PortMapping.Lifetime),
			}
		}
	}
	networkList := options.Network.Build()
	// One admission seam for the whole outbound, whichever family builds the connection: each REAL
	// creation asks the process policy for one permit, and a stream on an established connection
	// never reaches the hook. Both family clients share the key, so a saturated gate reports one
	// destination rather than two.
	guard := resourceguard.FromContext(ctx)
	admissionKey := "hysteria2/" + options.ServerOptions.Build().String()

	// Validate the operator options, resolve the packet sizing (operator ceiling
	// plus any proven detour capacity) and apply the receive-window policy in one
	// place. Built once, before the closure, because the policy and the
	// fingerprint decision are both properties of THIS outbound.
	quicOptions, err := buildOutboundQUICOptions(ctx, logger, options)
	if err != nil {
		return nil, err
	}

	newClient := func(clientDialer N.Dialer) (*hysteria2.Client, error) {
		return hysteria2.NewClient(hysteria2.ClientOptions{
			Context:            ctx,
			Dialer:             clientDialer,
			Logger:             logger,
			BrutalDebug:        options.BrutalDebug,
			ServerAddress:      options.ServerOptions.Build(),
			ServerPorts:        options.ServerPorts,
			HopInterval:        time.Duration(options.HopInterval),
			HopIntervalMax:     time.Duration(options.HopIntervalMax),
			SendBPS:            uint64(options.UpMbps * hysteria.MbpsToBps),
			ReceiveBPS:         uint64(options.DownMbps * hysteria.MbpsToBps),
			SalamanderPassword: salamanderPassword,
			GeckoPassword:      geckoPassword,
			GeckoMinPacketSize: geckoMinPacketSize,
			GeckoMaxPacketSize: geckoMaxPacketSize,
			Password:           options.Password,
			TLSConfig:          tlsConfig,
			QUICOptions:        quicOptions,
			UDPDisabled:        !common.Contains(networkList, N.NetworkUDP),
			BBRProfile:         options.BBRProfile,
			ChromeParrot:       !options.DisableChromeParrot,
			RealmOptions:       realmOptions,
			AdmitCreation:      admitCreation(guard, admissionKey),
		})
	}
	if familyDialers[0] != nil && familyDialers[1] != nil {
		primary, primaryErr := newClient(familyDialers[0])
		if primaryErr != nil {
			return nil, primaryErr
		}
		secondary, secondaryErr := newClient(familyDialers[1])
		if secondaryErr != nil {
			_ = primary.CloseWithError(net.ErrClosed)
			return nil, secondaryErr
		}
		carrier := newFamilyCarrier(func(family int) (*hysteria2.Client, error) {
			return newClient(familyDialers[family-1])
		})
		carrier.clients[0] = primary
		carrier.clients[1] = secondary
		carrier.families = 2

		created := &Outbound{
			Adapter: outbound.NewAdapterWithDialerOptions(C.TypeHysteria2, tag, networkList, options.DialerOptions, options.ServerIsDomain()),
			logger:  logger,
			client:  carrier,
		}
		created.generation = runtimecoord.NewGenerationGate(
			service.FromContext[*runtimecoord.Coordinator](ctx),
			"hysteria2/"+options.ServerOptions.Build().String(),
			created.resetForNetworkChange,
		)
		return created, nil
	}
	client, err := newClient(outboundDialer)
	if err != nil {
		return nil, err
	}
	carrier := newFamilyCarrier(func(int) (*hysteria2.Client, error) {
		return newClient(outboundDialer)
	})
	carrier.clients[0] = client
	carrier.families = 1
	created := &Outbound{
		Adapter: outbound.NewAdapterWithDialerOptions(C.TypeHysteria2, tag, networkList, options.DialerOptions, options.ServerIsDomain()),
		logger:  logger,
		client:  carrier,
	}
	// The gate's action is the RESET itself, never InterfaceUpdated. The gate holds its transition
	// lock across this action so a demand that starts during the transition waits instead of
	// borrowing a half-reset client; InterfaceUpdated routes back through NetworkChanged, so passing
	// it here would re-enter applyTransition on the same goroutine and deadlock on that lock - after
	// the once-per-generation guard has already let the transition through. The reset never runs, the
	// lock is never released, and every later BeforeDial blocks behind it.
	created.generation = runtimecoord.NewGenerationGate(
		service.FromContext[*runtimecoord.Coordinator](ctx),
		"hysteria2/"+options.ServerOptions.Build().String(),
		created.resetForNetworkChange,
	)
	return created, nil
}

func outboundTLSOptions(options option.Hysteria2OutboundOptions) (string, option.OutboundTLSOptions, error) {
	tlsOptions := common.PtrValueOrDefault(options.TLS)
	if options.Realm == nil {
		return options.Server, tlsOptions, nil
	}
	if options.Server != "" || options.ServerPort != 0 || len(options.ServerPorts) > 0 {
		return "", tlsOptions, E.New("realm conflicts with server, server_port, and server_ports")
	}
	serverURL, err := url.Parse(options.Realm.ServerURL)
	if err != nil {
		return "", tlsOptions, E.Cause(err, "parse realm server_url")
	}
	serverName := serverURL.Hostname()
	if serverName == "" {
		return "", tlsOptions, E.New("missing host in realm server_url")
	}
	return serverName, tlsOptions, nil
}

func (h *Outbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	var gateEpoch uint64
	if h.generation != nil {
		gateEpoch = h.generation.BeforeDial(ctx)
	}
	conn, err := h.dialContext(ctx, network, destination)
	if h.generation != nil {
		h.generation.AfterDial(gateEpoch, err)
	}
	return conn, err
}

func (h *Outbound) dialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		h.logger.InfoContext(ctx, "outbound connection to ", destination)
		return h.client.DialConn(ctx, destination)
	case N.NetworkUDP:
		conn, err := h.listenPacket(ctx, destination)
		if err != nil {
			return nil, err
		}
		return bufio.NewBindPacketConn(conn, destination), nil
	default:
		return nil, E.New("unsupported network: ", network)
	}
}

func (h *Outbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	var gateEpoch uint64
	if h.generation != nil {
		gateEpoch = h.generation.BeforeDial(ctx)
	}
	conn, err := h.listenPacket(ctx, destination)
	if h.generation != nil {
		h.generation.AfterDial(gateEpoch, err)
	}
	return conn, err
}

func (h *Outbound) listenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	h.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	return h.client.ListenPacket(ctx)
}

// InterfaceUpdated is the listener entry. It is routed THROUGH the generation gate so the push
// notification and a demand that arrived inside the same transition are one action instead of two
// destructive passes - and for this outbound the second pass is the one that calls CloseWithError and
// cuts the session the first pass's demand just built. See runtimecoord.GenerationGate.NetworkChanged.
// With no gate the action runs directly.
func (h *Outbound) InterfaceUpdated(ctx context.Context) {
	if h.generation != nil {
		h.generation.NetworkChanged(ctx)
		return
	}
	h.resetForNetworkChange(ctx)
}

// resetForNetworkChange is the action itself: what the gate runs, and what the listener runs when this
// build has no coordinator.
func (h *Outbound) resetForNetworkChange(ctx context.Context) {
	h.client.CloseWithError(E.New("network changed"))
}

func (h *Outbound) MultiplexEnabled() bool {
	return true
}

func (h *Outbound) SetKeepIdleConnections(keep bool) {
	h.client.SetKeepIdleConnections(keep)
}

func (h *Outbound) CloseIdleConnections() {
	h.client.CloseIdleConnections()
}

func (h *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	scope.Add(func() error {
		h.generation.Close()
		return h.client.CloseWithError(os.ErrClosed)
	})
	return nil
}

// ResidencyLedger implements adapter.ResidencyLedgerReporter honestly: the pinned sing-quic client
// owns the session objects and exposes no observation interface, so this owner cannot answer. It is
// reported as unknown rather than as a precise zero.
func (h *Outbound) ResidencyLedger() adapter.ResidencyLedger {
	if h.client != nil {
		return h.client.ResidencyLedger()
	}
	return adapter.ResidencyLedger{
		Answered: false,
		Note:     "the Hysteria2 carrier was not constructed; this outbound cannot answer",
	}
}
