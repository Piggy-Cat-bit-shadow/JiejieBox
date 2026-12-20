package trojan

import (
	"context"
	"net"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/mux"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/trojan"
	"github.com/sagernet/sing-box/transport/v2ray"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.TrojanOutboundOptions](registry, C.TypeTrojan, NewOutbound)
}

var (
	_ adapter.OutboundWithMultiplex   = (*Outbound)(nil)
	_ adapter.InterfaceUpdateListener = (*Outbound)(nil)
	_ adapter.IdleConnectionKeeper    = (*Outbound)(nil)
)

type Outbound struct {
	outbound.Adapter
	logger          logger.ContextLogger
	dialer          N.Dialer
	serverAddr      M.Socksaddr
	key             [56]byte
	multiplexDialer *mux.Client
	tlsConfig       tls.Config
	tlsDialer       tls.Dialer
	transport       adapter.V2RayClientTransport
	// generation closes the publish-to-listener window: a dial that arrives after the network
	// manager advanced the epoch but before the listener reset the transport runs the same reset
	// here, before the transport can lend a connection built for the previous network.
	generation *runtimecoord.GenerationGate
}

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TrojanOutboundOptions) (adapter.Outbound, error) {
	outboundDialer, err := dialer.New(ctx, options.DialerOptions, options.ServerIsDomain())
	if err != nil {
		return nil, err
	}
	outbound := &Outbound{
		Adapter:    outbound.NewAdapterWithDialerOptions(C.TypeTrojan, tag, options.Network.Build(), options.DialerOptions, options.ServerIsDomain()),
		logger:     logger,
		dialer:     outboundDialer,
		serverAddr: options.ServerOptions.Build(),
		key:        trojan.Key(options.Password),
	}
	if options.TLS != nil {
		outbound.tlsConfig, err = tls.NewClientWithOptions(tls.ClientOptions{
			Context:       ctx,
			Logger:        logger,
			ServerAddress: options.Server,
			Options:       common.PtrValueOrDefault(options.TLS),
			KTLSCompatible: common.PtrValueOrDefault(options.Transport).Type == "" &&
				!common.PtrValueOrDefault(options.Multiplex).Enabled,
		})
		if err != nil {
			return nil, err
		}
		// A nil config means "no TLS", and tls.NewClientWithOptions returns (nil, nil) for
		// tls.enabled=false - by contract, not as an error. Wrapping that nil config in a live
		// dialer makes the first dial call ClientHandshake with a nil config and take the whole
		// process down with a SIGSEGV, so the dialer is only built when there is a config to
		// handshake with. Plain TCP is the correct behaviour for a trojan node without TLS.
		if outbound.tlsConfig != nil {
			outbound.tlsDialer = tls.NewDialer(outboundDialer, outbound.tlsConfig)
		}
	}
	if options.Transport != nil {
		outbound.transport, err = v2ray.NewClientTransport(ctx, outbound.dialer, outbound.serverAddr, common.PtrValueOrDefault(options.Transport), outbound.tlsConfig)
		if err != nil {
			return nil, E.Cause(err, "create client transport: ", options.Transport.Type)
		}
	}
	outbound.multiplexDialer, err = mux.NewClientWithOptions((*trojanDialer)(outbound), logger, common.PtrValueOrDefault(options.Multiplex))
	if err != nil {
		return nil, err
	}
	outbound.generation = runtimecoord.NewGenerationGate(
		service.FromContext[*runtimecoord.Coordinator](ctx),
		"trojan/"+outbound.serverAddr.String(),
		outbound.resetForNetworkChange,
	)
	return outbound, nil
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
	if h.multiplexDialer == nil {
		switch N.NetworkName(network) {
		case N.NetworkTCP:
			h.logger.InfoContext(ctx, "outbound connection to ", destination)
		case N.NetworkUDP:
			h.logger.InfoContext(ctx, "outbound packet connection to ", destination)
		}
		return (*trojanDialer)(h).DialContext(ctx, network, destination)
	} else {
		switch N.NetworkName(network) {
		case N.NetworkTCP:
			h.logger.InfoContext(ctx, "outbound multiplex connection to ", destination)
		case N.NetworkUDP:
			h.logger.InfoContext(ctx, "outbound multiplex packet connection to ", destination)
		}
		return h.multiplexDialer.DialContext(ctx, network, destination)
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
	if h.multiplexDialer == nil {
		h.logger.InfoContext(ctx, "outbound packet connection to ", destination)
		return (*trojanDialer)(h).ListenPacket(ctx, destination)
	} else {
		h.logger.InfoContext(ctx, "outbound multiplex packet connection to ", destination)
		return h.multiplexDialer.ListenPacket(ctx, destination)
	}
}

func (h *Outbound) MultiplexEnabled() bool {
	if h.multiplexDialer != nil {
		return true
	}
	multiplexTransport, isMultiplexTransport := h.transport.(adapter.V2RayMultiplexClientTransport)
	return isMultiplexTransport && multiplexTransport.MultiplexEnabled()
}

// InterfaceUpdated is the listener entry. It is routed THROUGH the generation gate so the push
// notification and a demand that arrived inside the same transition are one action instead of two
// destructive passes; see runtimecoord.GenerationGate.NetworkChanged and vless's copy of this
// comment. With no gate the action runs directly.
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
	if h.transport != nil {
		// A physical network change is not the transport's final close: Close cancels the
		// transport's lifetime context, so a later dial would fail forever. Reset aborts the
		// current connection/pending creation and leaves the client able to create a new one.
		//
		// ResetContext is preferred when the transport has it: the network manager runs its
		// listener phase under one deadline, and a migration candidate that is still being
		// validated when that expires must be abandoned rather than hold the transition open.
		if resetter, isResetter := h.transport.(interface{ ResetContext(context.Context) error }); isResetter {
			_ = resetter.ResetContext(ctx)
		} else if resetter, isResetter := h.transport.(interface{ Reset() error }); isResetter {
			_ = resetter.Reset()
		} else {
			h.transport.Close()
		}
	}
	if h.multiplexDialer != nil {
		h.multiplexDialer.Reset()
	}
}

func (h *Outbound) SetKeepIdleConnections(keep bool) {
	transportKeeper, isTransportKeeper := h.transport.(adapter.IdleConnectionKeeper)
	if isTransportKeeper {
		transportKeeper.SetKeepIdleConnections(keep)
	}
	if h.multiplexDialer != nil {
		h.multiplexDialer.SetKeepIdleConnections(keep)
	}
}

func (h *Outbound) CloseIdleConnections() {
	transportKeeper, isTransportKeeper := h.transport.(adapter.IdleConnectionKeeper)
	if isTransportKeeper {
		transportKeeper.CloseIdleConnections()
	}
	if h.multiplexDialer != nil {
		h.multiplexDialer.CloseIdleConnections()
	}
}

func (h *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	if h.transport != nil {
		scope.Add(h.transport.Close)
	}
	if h.multiplexDialer != nil {
		scope.Add(h.multiplexDialer.Close)
	}
	if h.generation != nil {
		scope.Add(func() error {
			h.generation.Close()
			return nil
		})
	}
	return nil
}

type trojanDialer Outbound

func (h *trojanDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Outbound = h.Tag()
	metadata.Destination = destination
	var conn net.Conn
	var err error
	if h.transport != nil {
		conn, err = h.transport.DialContext(ctx)
	} else if h.tlsDialer != nil {
		conn, err = h.tlsDialer.DialTLSContext(ctx, h.serverAddr)
	} else {
		conn, err = h.dialer.DialContext(ctx, N.NetworkTCP, h.serverAddr)
	}
	if err != nil {
		common.Close(conn)
		return nil, err
	}
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		return trojan.NewClientConn(conn, h.key, destination), nil
	case N.NetworkUDP:
		return bufio.NewBindPacketConn(trojan.NewClientPacketConn(conn, h.key), destination), nil
	default:
		common.Close(conn)
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
}

func (h *trojanDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	conn, err := h.DialContext(ctx, N.NetworkUDP, destination)
	if err != nil {
		return nil, err
	}
	return conn.(net.PacketConn), nil
}

// ResidencyLedger implements adapter.ResidencyLedgerReporter (audit Q15) by delegating to the
// transport that owns the pooled objects. The transport is the only layer that can count its
// connections; when it cannot answer, this owner reports Answered=false (unknown) rather than a
// precise zero. A transport-less outbound has no pooled objects here: its per-stream connections
// are owned by the caller and are not residency units of this owner.
func (h *Outbound) ResidencyLedger() adapter.ResidencyLedger {
	if reporter, isReporter := h.transport.(adapter.ResidencyLedgerReporter); isReporter {
		return reporter.ResidencyLedger()
	}
	if h.transport == nil {
		return adapter.ResidencyLedger{
			Answered: false,
			Note:     "direct outbound: per-stream connections are not pooled objects of this owner",
		}
	}
	return adapter.ResidencyLedger{
		Answered: false,
		Note:     "the configured transport owns its pooled objects and exposes no object ledger",
	}
}
