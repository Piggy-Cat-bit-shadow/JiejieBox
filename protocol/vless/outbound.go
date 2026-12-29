package vless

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
	"github.com/sagernet/sing-box/protocol/vless/encryption"
	"github.com/sagernet/sing-box/transport/v2ray"
	"github.com/sagernet/sing-vmess/packetaddr"
	"github.com/sagernet/sing-vmess/vless"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.VLESSOutboundOptions](registry, C.TypeVLESS, NewOutbound)
}

var (
	_ adapter.IPOnlyOutbound          = (*Outbound)(nil)
	_ adapter.OutboundWithMultiplex   = (*Outbound)(nil)
	_ adapter.InterfaceUpdateListener = (*Outbound)(nil)
	_ adapter.IdleConnectionKeeper    = (*Outbound)(nil)
	_ adapter.ReuseSuspect            = (*Outbound)(nil)
)

type Outbound struct {
	outbound.Adapter
	logger          logger.ContextLogger
	dialer          N.Dialer
	client          *vless.Client
	serverAddr      M.Socksaddr
	multiplexDialer *mux.Client
	tlsConfig       tls.Config
	tlsDialer       tls.Dialer
	transport       adapter.V2RayClientTransport
	packetAddr      bool
	xudp            bool
	// encryption is the VLESS post-quantum layer, nil unless `encryption` is
	// configured. It wraps the dialed conn beneath the vless client.
	encryption *encryption.ClientInstance
	// generation closes the publish-to-listener window: a dial that arrives after the network
	// manager advanced the epoch but before the listener reset the transport runs the same reset
	// here, before the transport can lend a connection built for the previous network.
	generation *runtimecoord.GenerationGate
}

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.VLESSOutboundOptions) (adapter.Outbound, error) {
	outboundDialer, err := dialer.New(ctx, options.DialerOptions, options.ServerIsDomain())
	if err != nil {
		return nil, err
	}
	outbound := &Outbound{
		Adapter:    outbound.NewAdapterWithDialerOptions(C.TypeVLESS, tag, options.Network.Build(), options.DialerOptions, options.ServerIsDomain()),
		logger:     logger,
		dialer:     outboundDialer,
		serverAddr: options.ServerOptions.Build(),
	}
	if options.TLS != nil {
		outbound.tlsConfig, err = tls.NewClientWithOptions(tls.ClientOptions{
			Context:       ctx,
			Logger:        logger,
			ServerAddress: options.Server,
			Options:       common.PtrValueOrDefault(options.TLS),
			KTLSCompatible: common.PtrValueOrDefault(options.Transport).Type == "" &&
				!common.PtrValueOrDefault(options.Multiplex).Enabled &&
				options.Flow == "",
		})
		if err != nil {
			return nil, err
		}
		// See the trojan outbound: tls.enabled=false yields a nil config by contract, and a dialer
		// built around it turns the first dial into a nil-config ClientHandshake and a process-wide
		// SIGSEGV. No config means the node is plain TCP, so no TLS dialer is built.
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
	// Vision is not a wire-format flag: sing-vmess's Vision wraps the connection and type-asserts
	// its carrier to the raw TLS connection (vless.NewVisionConn). Neither plain TCP nor a V2Ray
	// transport stream is that connection, so the pair cannot work and must be refused while the
	// configuration is built rather than on the first dial. The check uses the BUILT config and
	// transport, not the option blocks: `"tls": {"enabled": false}` yields a nil config and is
	// plain TCP, and a future carrier change must automatically be reflected here.
	if options.Flow == vless.FlowVision {
		if outbound.tlsConfig == nil {
			return nil, E.New("`flow` ", options.Flow,
				" requires `tls`: Vision wraps the raw TLS connection, and this outbound has no enabled TLS")
		}
		if outbound.transport != nil {
			return nil, E.New("`flow` ", options.Flow,
				" cannot be carried by `transport.type` ", options.Transport.Type,
				": a V2Ray transport stream is not the TLS connection Vision needs")
		}
	}
	if options.PacketEncoding == nil {
		outbound.xudp = true
	} else {
		switch *options.PacketEncoding {
		case "":
		case "packetaddr":
			outbound.packetAddr = true
		case "xudp":
			outbound.xudp = true
		default:
			return nil, E.New("unknown packet encoding: ", *options.PacketEncoding)
		}
	}
	// Set up the post-quantum encryption layer before the vless client, which
	// is unaware of it.
	if options.Encryption != "" && options.Encryption != "none" {
		encryptionConfig, err := parseClientEncryption(options.Encryption)
		if err != nil {
			return nil, E.Cause(err, "parse encryption")
		}
		outbound.encryption = &encryption.ClientInstance{}
		if err := outbound.encryption.Init(encryptionConfig.keys, encryptionConfig.xorMode, encryptionConfig.seconds, encryptionConfig.padding); err != nil {
			return nil, E.Cause(err, "initialize encryption")
		}
	}
	outbound.client, err = vless.NewClient(options.UUID, options.Flow, logger)
	if err != nil {
		return nil, err
	}
	outbound.multiplexDialer, err = mux.NewClientWithOptions((*vlessDialer)(outbound), logger, common.PtrValueOrDefault(options.Multiplex))
	if err != nil {
		return nil, err
	}
	outbound.generation = runtimecoord.NewGenerationGate(
		service.FromContext[*runtimecoord.Coordinator](ctx),
		"vless/"+outbound.serverAddr.String(),
		outbound.resetForNetworkChange,
	)
	return outbound, nil
}

func (h *Outbound) IPOnly(metadata *adapter.InboundContext) bool {
	return metadata.Network == N.NetworkUDP && h.multiplexDialer == nil && h.packetAddr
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
		return (*vlessDialer)(h).DialContext(ctx, network, destination)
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
		return (*vlessDialer)(h).ListenPacket(ctx, destination)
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

// InterfaceUpdated is the listener entry: the network manager's phase calls it for a transition that
// has already published a new generation.
//
// It is routed THROUGH the generation gate. A demand that arrived inside the same transition may have
// already run this very action (the gate's BeforeDial applies it when the hand-out sees a stale
// generation), and running it twice destroys the session that demand just built: the push
// notification and the demand are the SAME action, so they must be one action
// (runtimecoord.GenerationGate.NetworkChanged). Without a gate there is nothing to deduplicate and the
// action runs directly, which is every build and test with no coordinator.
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

// RetireSuspect forwards the reuse boundary to a transport that can refuse new work on the
// connections it already holds, and does nothing for one that cannot.
//
// # Why the outbound carries this and the boundary walk does not reach the transport
//
// The walk sees outbounds, endpoints, DNS transports and the HTTP client service, so an outbound that
// wants its transport's pool to participate has to forward. This is the same shape CloseIdleConnections
// already has, and for the same reason: the VLESS outbound owns the transport, and which transport it
// is - XHTTP, gRPC, HTTP, WebSocket - is a configuration detail the walk must not have to know.
//
// # Why the no-op for other transports is correct rather than a silent downgrade
//
// The walk applies BOTH actions and applies the idle one unconditionally, so an outbound whose
// transport cannot drain still has its idle connections retired at the boundary - exactly the
// behaviour it had before this method existed. What it does not get is the stronger action, because
// the transport cannot express it; the transport modules that can are the ones with a session pool
// (see transport/v2rayxhttp) and the ones that cannot are the ones whose CloseIdleConnections is
// already the whole story.
//
// The multiplex dialer is deliberately not forwarded to. Its pool is `sing-mux`, an external module
// with no no-new-stream state: the only operations it offers are CloseIdleConnections (streams == 0
// only) and Close, and the second would break live streams. Forwarding a no-op would claim a
// capability that does not exist; see docs/fork/post-wake-reuse.md for the recorded limitation.
func (h *Outbound) RetireSuspect() {
	transportDrainer, isTransportDrainer := h.transport.(adapter.ReuseSuspect)
	if isTransportDrainer {
		transportDrainer.RetireSuspect()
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

type vlessDialer Outbound

func (h *vlessDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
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
		return nil, err
	}
	conn, err = h.wrapEncryption(ctx, conn)
	if err != nil {
		return nil, err
	}
	// From here on nothing but this function owns conn until a successful return hands it to the
	// caller. Every error below is a path where the carrier was dialled (and possibly wrapped) but
	// no conn is returned: close it rather than leaving an unowned socket behind.
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		h.logger.InfoContext(ctx, "outbound connection to ", destination)
		streamConn, streamErr := h.client.DialEarlyConn(conn, destination)
		if streamErr != nil {
			common.Close(conn)
			return nil, streamErr
		}
		return streamConn, nil
	case N.NetworkUDP:
		h.logger.InfoContext(ctx, "outbound packet connection to ", destination)
		if h.xudp {
			packetConn, packetErr := h.client.DialEarlyXUDPPacketConn(conn, destination)
			if packetErr != nil {
				common.Close(conn)
				return nil, packetErr
			}
			return packetConn, nil
		} else if h.packetAddr {
			if destination.IsDomain() {
				common.Close(conn)
				return nil, E.New("packetaddr: domain destination is not supported")
			}
			packetConn, err := h.client.DialEarlyPacketConn(conn, M.Socksaddr{Fqdn: packetaddr.SeqPacketMagicAddress})
			if err != nil {
				common.Close(conn)
				return nil, err
			}
			return bufio.NewBindPacketConn(packetaddr.NewConn(packetConn, destination), destination), nil
		} else {
			return h.client.DialEarlyPacketConn(conn, destination)
		}
	default:
		common.Close(conn)
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
}

func (h *vlessDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	h.logger.InfoContext(ctx, "outbound packet connection to ", destination)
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
	conn, err = h.wrapEncryption(ctx, conn)
	if err != nil {
		return nil, err
	}
	if h.xudp {
		packetConn, packetErr := h.client.DialEarlyXUDPPacketConn(conn, destination)
		if packetErr != nil {
			common.Close(conn)
			return nil, packetErr
		}
		return packetConn, nil
	} else if h.packetAddr {
		if destination.IsDomain() {
			common.Close(conn)
			return nil, E.New("packetaddr: domain destination is not supported")
		}
		packetConn, err := h.client.DialEarlyPacketConn(conn, M.Socksaddr{Fqdn: packetaddr.SeqPacketMagicAddress})
		if err != nil {
			common.Close(conn)
			return nil, err
		}
		return packetaddr.NewConn(packetConn, destination), nil
	} else {
		return h.client.DialEarlyPacketConn(conn, destination)
	}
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
