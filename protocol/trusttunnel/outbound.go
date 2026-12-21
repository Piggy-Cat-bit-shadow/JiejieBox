package trusttunnel

import (
	"context"
	"net"
	"net/netip"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/common/trafficclass"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/trusttunnel"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// appName is the application string of the user agent and of every UDP frame.
const appName = "sing-box-lx"

// defaultIdleTimeout applies when neither the node nor lx.trusttunnel sets an
// idle window.
const defaultIdleTimeout = 5 * time.Minute

var _ adapter.InterfaceUpdateListener = (*Outbound)(nil)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.TrustTunnelOutboundOptions](registry, C.TypeTrustTunnel, NewOutbound)
}

type Outbound struct {
	outbound.Adapter
	logger       logger.ContextLogger
	client       *trusttunnel.Client
	dnsRouter    adapter.DNSRouter
	queryOptions adapter.DNSQueryOptions
	// generation closes the publish-to-listener window: a dial that arrives after the network
	// manager advanced the epoch but before the listener retired the session retires it here
	// first, so the demand opens a fresh session instead of borrowing the previous network's.
	generation *runtimecoord.GenerationGate
}

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TrustTunnelOutboundOptions) (adapter.Outbound, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, C.ErrTLSRequired
	}
	if options.Username == "" {
		return nil, E.New("missing username")
	}
	if options.Password == "" {
		return nil, E.New("missing password")
	}
	networkList := options.Network.Build()
	for _, network := range networkList {
		switch network {
		case N.NetworkTCP, N.NetworkUDP:
		default:
			return nil, E.New("unsupported network: ", network, ", trusttunnel carries tcp and udp only")
		}
	}
	tlsOptions := *options.TLS
	if tlsOptions.ServerName == "" && M.ParseAddr(options.Server).IsValid() {
		return nil, E.New("tls.server_name is required when server is an IP address: the server routes by SNI and drops a ClientHello without it")
	}
	if options.QUIC && tlsOptions.UTLS != nil && tlsOptions.UTLS.Enabled {
		return nil, E.New("uTLS is not supported with quic")
	}
	if options.QUICFallbackToH2 && !options.QUIC {
		return nil, E.New("quic_fallback_to_h2 requires quic: true: it selects what an HTTP/3 attempt falls back FROM")
	}
	switch options.QUICCongestionControl {
	case "", "bbr", "cubic", "reno":
	default:
		return nil, E.New("unknown quic_congestion_control: ", options.QUICCongestionControl)
	}
	protocol := trusttunnel.ProtocolHTTP2
	if options.QUIC {
		protocol = trusttunnel.ProtocolHTTP3
	}
	if len(tlsOptions.ALPN) == 0 {
		if options.QUICFallbackToH2 {
			// Both legs of the fallback are real TLS connections to the same node: HTTP/3 needs
			// h3 and the recovered HTTP/2 leg needs h2. Deriving both here keeps the default
			// consistent with the transport that may actually be used.
			tlsOptions.ALPN = badoption.Listable[string]{trusttunnel.ProtocolHTTP3, trusttunnel.ProtocolHTTP2}
		} else {
			tlsOptions.ALPN = badoption.Listable[string]{protocol}
		}
	} else if !common.Contains(tlsOptions.ALPN, protocol) {
		return nil, E.New("tls.alpn must contain ", protocol)
	} else if options.QUICFallbackToH2 && !common.Contains(tlsOptions.ALPN, trusttunnel.ProtocolHTTP2) {
		return nil, E.New("tls.alpn must contain ", trusttunnel.ProtocolHTTP2, " for quic_fallback_to_h2")
	}
	tlsConfig, err := tls.NewClientWithOptions(tls.ClientOptions{
		Context:       ctx,
		Logger:        logger,
		ServerAddress: options.Server,
		Options:       tlsOptions,
	})
	if err != nil {
		return nil, err
	}
	outboundDialer, err := dialer.New(ctx, options.DialerOptions, options.ServerIsDomain())
	if err != nil {
		return nil, err
	}
	queryOptions, err := udpQueryOptions(ctx, options.DialerOptions)
	if err != nil {
		return nil, err
	}
	// The process admission policy, or nil on every platform without one: a
	// nil guard admits everything and keeps the plain path.
	guard := resourceguard.FromContext(ctx)
	client, err := trusttunnel.NewClient(trusttunnel.ClientOptions{
		Context: ctx,
		Logger:  logger,
		// lx: SPEC 152 — the session underlay is internal to the tunnel. Without this wrapper the
		// dialer passes the first user connection's external marker to a selector in `detour`, so a
		// node switch with interrupt_exist_connections=false spares the old session and new streams
		// keep using the node the user left. Both HTTP/2 and HTTP/3 dial through this one dialer.
		Dialer:    dialer.NewSessionDialerLx(outboundDialer),
		Server:    options.ServerOptions.Build(),
		TLSConfig: tlsConfig,
		Protocol:  protocol,
		QUIC: &trusttunnel.QUICOptions{
			CongestionControl: options.QUICCongestionControl,
		},
		Username:    options.Username,
		Password:    options.Password,
		AppName:     appName,
		HealthCheck: options.HealthCheck,
		IdleTimeout: idleWindow(options.IdleTimeout, 0),
		// The fallback is decided inside one session creation, so the outbound only has to say
		// whether the operator opted in; see transport/trusttunnel/client.go connectSession.
		QUICFallback:  options.QUICFallbackToH2,
		AdmitCreation: admitSessionFor(guard, options.ServerOptions.Build().String()),
	})
	if err != nil {
		return nil, err
	}
	if guard != nil {
		// Reclaiming a session that carries no stream is safe at any pressure:
		// it is the only resource this outbound can give back without cutting a
		// flow, and it never dials.
		guard.RegisterShed(client.CloseIdleConnections)
	}
	created := &Outbound{
		Adapter:      outbound.NewAdapterWithDialerOptions(C.TypeTrustTunnel, tag, networkList, options.DialerOptions, options.ServerIsDomain()),
		logger:       logger,
		client:       client,
		dnsRouter:    service.FromContext[adapter.DNSRouter](ctx),
		queryOptions: queryOptions,
	}
	created.generation = runtimecoord.NewGenerationGate(
		service.FromContext[*runtimecoord.Coordinator](ctx),
		"trusttunnel/"+options.ServerOptions.Build().String(),
		created.resetForNetworkChange,
	)
	return created, nil
}

// admitSession bounds one TrustTunnel session creation with the process
// admission policy. The permit covers the whole creation (dial, TLS handshake
// and HTTP/2 or QUIC setup), because that is the expensive operation; streams
// on an established session are not admitted here. The shared client creates
// at most one session at a time, so waiters that join that creation are not
// charged a second time.
//
// A nested dial carries resourceguard.HeldPermit - TrustTunnel dialled through
// another admitted outbound, or the TLS handshake inside this very creation -
// and the shared offer preserves the caller's context values, so the marker
// reaches the TLS seam and no second permit is acquired behind our own.
func admitSession(guard *resourceguard.Guard) func(context.Context) (context.Context, func(error), error) {
	return admitSessionFor(guard, "")
}

// admitSessionFor is admitSession with the TrustTunnel server as the fast-fail window key.
//
// The key names the server, not the stream target: this seam admits a SESSION creation toward one
// server, and a storm there must not delay session creations toward another outbound. The empty key
// keeps the process-global behaviour for tests and callers that do not name a server.
func admitSessionFor(guard *resourceguard.Guard, key string) func(context.Context) (context.Context, func(error), error) {
	if guard == nil {
		return nil
	}
	return func(ctx context.Context) (context.Context, func(error), error) {
		if leaseCtx, release, retained := resourceguard.RetainPermitLease(ctx); retained {
			return leaseCtx, func(error) { release() }, nil
		}
		class := resourceguard.ClassNormal
		if flowClass, loaded := trafficclass.ClassFromContext(ctx); loaded && flowClass.IsHighPriority() {
			class = resourceguard.ClassInteractive
		}
		permit, err := guard.AcquireFor(ctx, class, key)
		if err != nil {
			return nil, nil, err
		}
		leaseCtx, releaseLease := resourceguard.WithPermitLease(ctx, permit)
		// Start the creation clock after the permit: time spent queueing at the gate is this
		// process's backpressure, and charging it to the far side keeps the fast-fail rate limit
		// disarmed while the gate is saturated.
		started := time.Now()
		return leaseCtx, func(dialErr error) {
			guard.ObserveOutcomeFor(key, started, dialErr)
			releaseLease()
		}, nil
	}
}

// idleWindow picks the session's idle teardown: the node's own idle_timeout
// when set (an explicit "0" disables teardown), otherwise the global
// lx.trusttunnel.idle_timeout, otherwise five minutes.
func idleWindow(node *badoption.Duration, global time.Duration) time.Duration {
	if node != nil {
		return max(time.Duration(*node), 0)
	}
	if global > 0 {
		return global
	}
	return defaultIdleTimeout
}

// udpQueryOptions resolves the DNS options for UDP destination domains the
// way the dial fields resolve the server address: the node's domain_resolver,
// else route.default_domain_resolver, else the DNS router's own rules.
func udpQueryOptions(ctx context.Context, options option.DialerOptions) (adapter.DNSQueryOptions, error) {
	hasDomainResolver := options.DomainResolver != nil && options.DomainResolver.Server != ""
	if !hasDomainResolver {
		networkManager := service.FromContext[adapter.NetworkManager](ctx)
		if networkManager == nil || networkManager.DefaultOptions().DomainResolver == "" {
			return adapter.DNSQueryOptions{}, nil
		}
	}
	return dialer.NewDNSQueryOptions(ctx, options.DomainResolver, false)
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
		return h.client.DialContext(ctx, destination) // lx: SPEC 139 — session and auth stages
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

// ListenPacket opens one _udp2 stream per PacketConn. Frames carry IP addresses only, so a
// domain destination is resolved here and mapped back on the way in. Separate UDP flows therefore
// use separate HTTP streams (bounded by the session stream limit), not one global UDP stream;
// closing the PacketConn closes its _udp2 stream and its server-side associations.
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
	var resolved netip.Addr
	if destination.IsDomain() {
		address, err := h.lookup(ctx, destination.Fqdn)
		if err != nil {
			return nil, err
		}
		resolved = address
	}
	packetConn, err := h.client.ListenPacket(ctx) // lx: SPEC 139 — session and auth stages
	if err != nil {
		return nil, err
	}
	if resolved.IsValid() {
		return bufio.NewNATPacketConn(packetConn, M.SocksaddrFrom(resolved, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (h *Outbound) lookup(ctx context.Context, domain string) (netip.Addr, error) {
	if h.dnsRouter == nil {
		return netip.Addr{}, E.New("missing DNS router to resolve ", domain)
	}
	addresses, err := h.dnsRouter.Lookup(log.ContextWithOverrideLevel(ctx, log.LevelDebug), domain, h.queryOptions)
	if err != nil {
		return netip.Addr{}, err
	}
	if len(addresses) == 0 {
		return netip.Addr{}, E.New("resolve ", domain, ": empty result")
	}
	return addresses[0], nil
}

// InterfaceUpdated is the network manager's listener. It routes through the generation gate so the
// push notification and a demand that arrives in the publish-to-listener window are the SAME
// transition: one destructive Reset per generation, not one per demand. Without a coordinator the
// gate is nil, and the reset runs directly (the embedder path).
func (h *Outbound) InterfaceUpdated(ctx context.Context) {
	if h.generation != nil {
		h.generation.NetworkChanged(ctx)
		return
	}
	h.resetForNetworkChange(ctx)
}

// resetForNetworkChange drops the session: QUIC migration is off on the official endpoint, and an
// HTTP/2 session on the old network is dead anyway. It is the gate's action, so the gate owns WHEN
// it runs; this method owns WHAT it does.
func (h *Outbound) resetForNetworkChange(context.Context) {
	h.client.Reset()
}

// CloseIdleConnections drops the session only when no stream is using it. It is
// the TRIM action of the resource contract: it never dials.
func (h *Outbound) CloseIdleConnections() {
	h.client.CloseIdleConnections()
}

// RetireSuspect is the reuse boundary: new streams open a fresh session while
// the streams already on the old one finish, and the old session closes when
// the last of them returns.
func (h *Outbound) RetireSuspect() {
	h.client.RetireSuspect()
}

func (h *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(h.Close)
	}
	return nil
}

func (h *Outbound) Close() error {
	h.generation.Close()
	return h.client.Close()
}

// ResidencyLedger implements adapter.ResidencyLedgerReporter by delegating to the client, which owns
// the one session object this transport keeps (see transport/trusttunnel/residency.go).
func (h *Outbound) ResidencyLedger() adapter.ResidencyLedger {
	return h.client.ResidencyLedger()
}
