package tuic

import (
	"context"
	"net"
	"os"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic/tuic"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"
	"github.com/sagernet/sing/service"

	"github.com/gofrs/uuid/v5"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.TUICOutboundOptions](registry, C.TypeTUIC, NewOutbound)
}

var (
	_ adapter.InterfaceUpdateListener = (*Outbound)(nil)
	_ adapter.IdleConnectionKeeper    = (*Outbound)(nil)
	_ adapter.OutboundWithMultiplex   = (*Outbound)(nil)
)

type Outbound struct {
	outbound.Adapter
	logger logger.ContextLogger
	// client is one or two family-restricted sing-quic clients (audit Q05). A single-family path
	// behaves exactly as before; a dual-stack domain races the two families on the first creation.
	client    *familyCarrier
	udpStream bool
	// generation closes the publish-to-listener window: a dial that arrives after the network
	// manager advanced the epoch but before the listener closed the session closes it here first,
	// so the demand cannot attach to a session built for the previous network.
	generation *runtimecoord.GenerationGate
}

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TUICOutboundOptions) (adapter.Outbound, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, C.ErrTLSRequired
	}
	tlsConfig, err := tls.NewClient(ctx, logger, options.Server, common.PtrValueOrDefault(options.TLS))
	if err != nil {
		return nil, err
	}
	userUUID, err := uuid.FromString(options.UUID)
	if err != nil {
		return nil, E.Cause(err, "invalid uuid")
	}
	var tuicUDPStream bool
	if options.UDPOverStream && options.UDPRelayMode != "" {
		return nil, E.New("udp_over_stream is conflict with udp_relay_mode")
	}
	// The empty value is the documented default, and it must be spelled out here: a value with a
	// typo used to fall through the switch and silently mean `native`, so a user who wrote
	// "qiuc" got a working relay in the wrong mode and no signal at all - while the neighbouring
	// `congestion_control` typo does produce an error. An unrecognised value is now a
	// configuration error.
	switch options.UDPRelayMode {
	case "", "native":
	case "quic":
		tuicUDPStream = true
	default:
		return nil, E.New("unknown udp_relay_mode: ", options.UDPRelayMode, " (expected native or quic)")
	}
	outboundDialer, err := dialer.New(ctx, options.DialerOptions, options.ServerIsDomain())
	if err != nil {
		return nil, err
	}
	// A dual-stack domain is the only shape where a second family can exist; a literal server has
	// one address, so it keeps the previous single-client behaviour exactly.
	var familyDialers [2]N.Dialer
	if options.ServerIsDomain() {
		for index, strategy := range []option.DomainStrategy{
			option.DomainStrategy(C.DomainStrategyIPv4Only),
			option.DomainStrategy(C.DomainStrategyIPv6Only),
		} {
			familyOptions := options.DialerOptions
			familyOptions.DomainStrategy = strategy
			familyDialer, familyErr := dialer.New(ctx, familyOptions, true)
			if familyErr != nil {
				logger.Warn("tuic: cannot build the ", strategy, " family dialer, single-family carrier kept: ", familyErr)
				familyDialers = [2]N.Dialer{}
				break
			}
			familyDialers[index] = familyDialer
		}
	}
	// One admission seam for this outbound: a REAL session creation asks the process policy for one
	// permit whichever family wins the race; a new stream on an established session never reaches it.
	guard := resourceguard.FromContext(ctx)
	admissionKey := "tuic/" + options.ServerOptions.Build().String()

	// Validate the operator options, resolve the packet sizing (operator ceiling
	// plus any proven detour capacity) and apply the receive-window policy.
	// Built once before the closure so the policy is a property of THIS outbound.
	quicOptions, err := buildOutboundQUICOptions(ctx, logger, options)
	if err != nil {
		return nil, err
	}
	if windows, hasPolicy := quicpolicy.FromContext(ctx); hasPolicy {
		logger.Info("QUIC receive windows: policy ", windows.String(),
			", initial grants applied")
	}
	newClient := func(clientDialer N.Dialer) (*tuic.Client, error) {
		return tuic.NewClient(tuic.ClientOptions{
			Context:           ctx,
			Dialer:            clientDialer,
			ServerAddress:     options.ServerOptions.Build(),
			TLSConfig:         tlsConfig,
			QUICOptions:       quicOptions,
			UUID:              userUUID,
			Password:          options.Password,
			CongestionControl: options.CongestionControl,
			UDPStream:         tuicUDPStream,
			ZeroRTTHandshake:  options.ZeroRTTHandshake,
			Heartbeat:         time.Duration(options.Heartbeat),
			AdmitCreation:     admitCreation(guard, admissionKey),
		})
	}
	var carrier *familyCarrier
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
		carrier = newFamilyCarrier(func(family int) (*tuic.Client, error) {
			return newClient(familyDialers[family-1])
		})
		carrier.clients[0] = primary
		carrier.clients[1] = secondary
		carrier.families = 2
	} else {
		client, clientErr := newClient(outboundDialer)
		if clientErr != nil {
			return nil, clientErr
		}
		carrier = newFamilyCarrier(func(int) (*tuic.Client, error) {
			return newClient(outboundDialer)
		})
		carrier.clients[0] = client
		carrier.families = 1
	}
	created := &Outbound{
		Adapter:   outbound.NewAdapterWithDialerOptions(C.TypeTUIC, tag, options.Network.Build(), options.DialerOptions, options.ServerIsDomain()),
		logger:    logger,
		client:    carrier,
		udpStream: options.UDPOverStream,
	}
	created.generation = runtimecoord.NewGenerationGate(
		service.FromContext[*runtimecoord.Coordinator](ctx),
		"tuic/"+options.ServerOptions.Build().String(),
		created.resetForNetworkChange,
	)
	return created, nil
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
		if h.udpStream {
			h.logger.InfoContext(ctx, "outbound stream packet connection to ", destination)
			streamConn, err := h.client.DialConn(ctx, uot.RequestDestination(uot.Version))
			if err != nil {
				return nil, err
			}
			return uot.NewLazyConn(streamConn, uot.Request{
				IsConnect:   true,
				Destination: destination,
			}), nil
		} else {
			conn, err := h.listenPacket(ctx, destination)
			if err != nil {
				return nil, err
			}
			return bufio.NewBindPacketConn(conn, destination), nil
		}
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
	if h.udpStream {
		h.logger.InfoContext(ctx, "outbound stream packet connection to ", destination)
		streamConn, err := h.client.DialConn(ctx, uot.RequestDestination(uot.Version))
		if err != nil {
			return nil, err
		}
		return uot.NewLazyConn(streamConn, uot.Request{
			IsConnect:   false,
			Destination: destination,
		}), nil
	} else {
		h.logger.InfoContext(ctx, "outbound packet connection to ", destination)
		return h.client.ListenPacket(ctx)
	}
}

// InterfaceUpdated is the listener entry. It is routed THROUGH the generation gate so the push
// notification and a demand that arrived inside the same transition are one action instead of two
// destructive passes. See runtimecoord.GenerationGate.NetworkChanged; with no gate the action runs
// directly.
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
	_ = h.client.CloseWithError(E.New("network changed"))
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
		Note:     "the TUIC carrier was not constructed; this outbound cannot answer",
	}
}
