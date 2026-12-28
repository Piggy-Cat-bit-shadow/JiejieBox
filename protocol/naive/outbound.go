//go:build with_naive_outbound

package naive

import (
	"context"
	"encoding/pem"
	"errors"
	"net"
	"strings"
	"sync"

	"github.com/sagernet/cronet-go"
	_ "github.com/sagernet/cronet-go/all"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.NaiveOutboundOptions](registry, C.TypeNaive, NewOutbound)
}

type Outbound struct {
	outbound.Adapter
	ctx    context.Context
	logger logger.ContextLogger
	// primary is the main engine slot. It is EMPTY until the first dial needs an engine and is
	// emptied again by CloseIdleConnections once no flow is using it. See engine_lifecycle.go for
	// why the engine is not started here and what the start/retire/rebuild rules are.
	primary *engineHolder
	// uotClient is a thin adapter over the dialer; it owns no engine of its own (every UoT session
	// is one CONNECT through the primary engine, tracked like any other tunnel).
	uotClient *uot.Client
	// fallbackToH2 is the opt-in H3->H2 retry (quic_fallback_to_h2). It is read
	// on the dial path only; when false the outbound behaves exactly as before.
	fallbackToH2 bool
	// h3Fallback is owned by this outbound. It is not shared with any other
	// protocol and holds no per-target state; see h3_fallback.go.
	h3Fallback h3Fallback
	// h2Fallback is the optional engine-level QUIC-disabled client used for the
	// opt-in H2 retry; nil unless the operator opted in. See h2_fallback_engine.go.
	h2Fallback *h2FallbackClient
	// nativeCreation is the admission + accounting seam at the engine's native
	// socket-creation callback. See native_creation.go.
	nativeCreation *nativeCreationDialer
	// useAccess guards inUse and closed. It is the ONE admission point for the question "may this
	// outbound release its engines": every dial enters through beginUse, and every returned
	// connection ends that use when it closes. CloseIdleConnections takes the same lock before it
	// detaches an engine, which is what makes "nothing is using it, so close it" atomic with a new
	// dial arriving - a check-then-close without this lock would be the race the old comment below
	// refused to paper over.
	useAccess sync.Mutex
	inUse     int
	closed    bool
}

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.NaiveOutboundOptions) (adapter.Outbound, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, C.ErrTLSRequired
	}
	if options.TLS.DisableSNI {
		return nil, E.New("disable_sni is not supported on naive outbound")
	}
	if options.TLS.Insecure {
		return nil, E.New("insecure is not supported on naive outbound")
	}
	if len(options.TLS.ALPN) > 0 {
		return nil, E.New("alpn is not supported on naive outbound")
	}
	if options.TLS.MinVersion != "" {
		return nil, E.New("min_version is not supported on naive outbound")
	}
	if options.TLS.MaxVersion != "" {
		return nil, E.New("max_version is not supported on naive outbound")
	}
	if len(options.TLS.CipherSuites) > 0 {
		return nil, E.New("cipher_suites is not supported on naive outbound")
	}
	if len(options.TLS.CurvePreferences) > 0 {
		return nil, E.New("curve_preferences is not supported on naive outbound")
	}
	if len(options.TLS.ClientCertificate) > 0 || options.TLS.ClientCertificatePath != "" {
		return nil, E.New("client_certificate is not supported on naive outbound")
	}
	if len(options.TLS.ClientKey) > 0 || options.TLS.ClientKeyPath != "" {
		return nil, E.New("client_key is not supported on naive outbound")
	}
	if options.TLS.Fragment != "" {
		return nil, E.New("fragment is not supported on naive outbound")
	}
	if options.TLS.KernelTx || options.TLS.KernelRx {
		return nil, E.New("kernel TLS is not supported on naive outbound")
	}
	if options.TLS.UTLS != nil && options.TLS.UTLS.Enabled {
		return nil, E.New("uTLS is not supported on naive outbound")
	}
	if options.TLS.Reality != nil && options.TLS.Reality.Enabled {
		return nil, E.New("reality is not supported on naive outbound")
	}
	// The shared OutboundTLSOptions exposes both pin fields, but the Cronet engine is only given
	// trusted roots. Accepting a pin here would silently downgrade an operator's explicit
	// certificate/public-key pin to ordinary CA verification. Reject it until the Cronet pin
	// callback is wired.
	if len(options.TLS.CertificateSHA256) > 0 || len(options.TLS.CertificatePublicKeySHA256) > 0 {
		return nil, E.New("certificate pinning is not supported on naive outbound")
	}
	// The fallback only exists for a forced-H3 attempt. Without quic: true there
	// is no H3 attempt to fall back from, so the combination is a configuration
	// error rather than a silently inert field.
	if options.QUICFallbackToH2 && !options.QUIC {
		return nil, E.New("quic_fallback_to_h2 requires quic: true: ",
			"without it there is no H3 attempt to fall back from")
	}

	// Reject a reserved-header collision at configuration time. cronet-go also
	// refuses it in NewNaiveClient, but failing here means the operator sees a
	// configuration error naming the offending header instead of a runtime failure
	// that depends on the native library loading first.
	if err := validateReservedExtraHeaders(options.ExtraHeaders.Build()); err != nil {
		return nil, err
	}

	serverAddress := options.ServerOptions.Build()

	var serverName string
	if options.TLS.ServerName != "" {
		serverName = options.TLS.ServerName
	} else {
		serverName = serverAddress.AddrString()
	}

	// A Naive outbound's Chromium DNS callback must route every query through
	// this process's policy. The pinned cronet-go constructor requires a
	// non-nil DNSResolver, so there is no working bare-construction path:
	// fail here, before any dialer or native client is built, and name the
	// prerequisite instead of exposing cronet-go's generic error later.
	dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
	if dnsRouter == nil {
		return nil, E.New("naive outbound requires the DNS router of a running Box; ",
			"adapter.DNSRouter is absent from the constructor context")
	}

	outboundDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:          ctx,
		Options:          options.DialerOptions,
		RemoteIsDomain:   true,
		ResolverOnDetour: true,
		NewDialer:        true,
	})
	if err != nil {
		return nil, err
	}

	var trustedRootCertificates string
	if len(options.TLS.Certificate) > 0 {
		trustedRootCertificates = strings.Join(options.TLS.Certificate, "\n")
	} else if options.TLS.CertificatePath != "" {
		content, err := filemanager.ReadFile(ctx, options.TLS.CertificatePath)
		if err != nil {
			return nil, E.Cause(err, "read certificate")
		}
		trustedRootCertificates = string(content)
	}

	extraHeaders := make(map[string]string)
	for key, values := range options.ExtraHeaders.Build() {
		if len(values) > 0 {
			extraHeaders[key] = values[0]
		}
	}

	// Chromium's DNS goes through this bridge rather than the system resolver, so a Naive
	// connection cannot leak a query past sing-box's DNS policy.
	//
	// # The server name is resolved once, by the dialer
	//
	// cronet-go answers the A/AAAA query for the configured server name with the synthetic
	// address 192.0.2.1 and maps that address back to the configured server address in its
	// TCP/UDP socket callbacks. The custom dialer below therefore receives a name (or the
	// literal address the operator configured) and performs the only real resolution,
	// through the policy below. Chromium's answer is a routing marker, not a DNS result, so
	// the two layers are not two authorities and the host's dual-stack scheduling is kept.
	//
	// This is also why the dialer chain must be a ResolveDialer: the policy that resolves
	// the server is the fork's, not Chromium's.
	// Checked at construction rather than inside the resolver closure below, where an unchecked assertion
	// would panic during a DNS exchange instead of failing the configuration load, and where returning an
	// error is not even possible. Same defect class as the direct outbound's, fixed there first.
	resolveDialerForQueryOptions, isResolveDialer := outboundDialer.(dialer.ResolveDialer)
	if !isResolveDialer {
		return nil, E.New("naive outbound: the dialer chain did not produce a resolve dialer, which this outbound requires for its DNS policy; this is a defect in the dialer factory rather than in the configuration")
	}
	// The engine's native socket-creation callback (Cronet_Engine_SetDialer) is the only place a
	// physical Naive connection exists, so the process admission gate and the creation counters
	// belong there - not on DialEarly, which counts CONNECTs, and not on the engine, which counts
	// outbounds. See native_creation.go for what this seam can and cannot observe.
	// The ResolveDialer capability is captured above, before the wrap: the wrapper is a plain
	// N.Dialer and would hide it.
	creationDialer := newNativeCreationDialer(outboundDialer, resourceguard.FromContext(ctx), serverAddress.String())
	dnsResolver := newCronetDNSResolver(dnsRouter, resolveDialerForQueryOptions, logger)

	var echEnabled bool
	var echConfigList []byte
	var echQueryServerName string
	if options.TLS.ECH != nil && options.TLS.ECH.Enabled {
		echEnabled = true
		echQueryServerName = options.TLS.ECH.QueryServerName
		var echConfig []byte
		if len(options.TLS.ECH.Config) > 0 {
			echConfig = []byte(strings.Join(options.TLS.ECH.Config, "\n"))
		} else if options.TLS.ECH.ConfigPath != "" {
			content, err := filemanager.ReadFile(ctx, options.TLS.ECH.ConfigPath)
			if err != nil {
				return nil, E.Cause(err, "read ECH config")
			}
			echConfig = content
		}
		if len(echConfig) > 0 {
			block, rest := pem.Decode(echConfig)
			if block == nil || block.Type != "ECH CONFIGS" || len(rest) > 0 {
				return nil, E.New("invalid ECH configs pem")
			}
			echConfigList = block.Bytes
		}
	}
	quicCongestionControl, err := resolveCronetCongestionControl(options.QUICCongestionControl)
	if err != nil {
		return nil, err
	}
	if shouldWarnUnsetCongestionControl(options.QUIC, options.QUICCongestionControl) {
		// Only a QUIC client uses this choice. Without quic: true the engine speaks
		// HTTP/2 and the field is never read, so warning there would be noise about a
		// knob that does nothing. Warn, not Info: the production level is warn, and the
		// warning is emitted at construction so `sing-box check` sees it as well.
		logger.Warn("quic_congestion_control is unset; using CUBIC. ",
			"CUBIC is loss-based: on a lossy link set \"bbr\" explicitly")
	}
	// InsecureConcurrencySingleEngine is passed through only when the operator asked
	// for it. cronet-go ORs this with `runtime.GOOS == "ios"`, so leaving it false
	// keeps the platform behaviour exactly as upstream: N engines on macOS, one
	// engine on iOS. Setting it true is what makes the single-engine + isolation-key
	// shape selectable on macOS for the A/B described in
	// docs/ENGINEERING-NOTES.md.
	clientOptions := buildCronetNaiveClientOptions(cronetNaiveClientParams{
		ctx:                     ctx,
		logger:                  logger,
		serverAddress:           serverAddress,
		serverName:              serverName,
		options:                 options,
		extraHeaders:            extraHeaders,
		trustedRootCertificates: trustedRootCertificates,
		dialer:                  creationDialer,
		dnsResolver:             dnsResolver,
		echEnabled:              echEnabled,
		echConfigList:           echConfigList,
		echQueryServerName:      echQueryServerName,
		quicCongestionControl:   quicCongestionControl,
	})
	// cronet.NewNaiveClient is called HERE, not on the first dial, on purpose: it performs the
	// validation the operator has to see at configuration load (a reserved-header collision and,
	// on a host without the pinned archive, the library check), and it does NOT start an engine.
	// What it returns is the seed for the first start. After a failed start the seed is dead
	// (cronet's Start is terminal on failure) and after an idle release it has been closed, so the
	// slot's factory builds a fresh client for every later generation; see engine_lifecycle.go.
	seedClient, err := cronet.NewNaiveClient(clientOptions)
	if err != nil {
		return nil, err
	}
	naiveOutbound := &Outbound{
		Adapter:        outbound.NewAdapterWithDialerOptions(C.TypeNaive, tag, nil, options.DialerOptions, true),
		ctx:            ctx,
		logger:         logger,
		primary:        newEngineHolder(newPrimaryEngineFactory(seedClient, clientOptions)),
		fallbackToH2:   options.QUICFallbackToH2,
		nativeCreation: creationDialer,
	}
	if options.QUICFallbackToH2 {
		// The H2 retry needs an ENGINE with QUIC disabled: the pinned Cronet has no
		// per-request switch, and the H3-first engine may still follow a cached Alt-Svc.
		// The second engine is created on the first fallback (see h2FallbackClient) and
		// is now released by the same idle walk that releases the primary engine, then
		// rebuilt on the next fallback (see h2_fallback_engine.go).
		fallbackOptions := clientOptions
		fallbackOptions.QUIC = false
		naiveOutbound.h2Fallback = newH2FallbackClient(func() (naiveH2Client, error) {
			fallbackClient, fallbackErr := cronet.NewNaiveClient(fallbackOptions)
			if fallbackErr != nil {
				return nil, fallbackErr
			}
			if startErr := startH2FallbackClient(fallbackClient, logger); startErr != nil {
				return nil, startErr
			}
			return fallbackClient, nil
		})
	}
	naiveOutbound.wireEngineCloseErrorReporting()
	uotOptions := common.PtrValueOrDefault(options.UDPOverTCP)
	if uotOptions.Enabled {
		naiveOutbound.uotClient = &uot.Client{
			Dialer:  &naiveDialer{owner: naiveOutbound},
			Version: uotOptions.Version,
		}
	}
	var networks []string
	if naiveOutbound.uotClient != nil {
		networks = []string{N.NetworkTCP, N.NetworkUDP}
	} else {
		networks = []string{N.NetworkTCP}
	}
	naiveOutbound.Adapter = outbound.NewAdapterWithDialerOptions(C.TypeNaive, tag, networks, options.DialerOptions, true)
	return naiveOutbound, nil
}

// resolveCronetCongestionControl maps quic_congestion_control onto Cronet tags.
//
// An unset value and "cubic" both select CQBC, the tag QuicSentPacketManager
// honours unconditionally. They do NOT select Cronet's build default: "unset"
// must mean the same algorithm as on the naive inbound, both trusttunnel halves
// and the HTTP/3 client, and a build default can move with a dependency bump
// without the configuration changing. "bbr" and "bbr2" select the two BBR tags
// explicitly; "reno" selects RENO.
func resolveCronetCongestionControl(name string) (cronet.QUICCongestionControl, error) {
	switch name {
	case "", "cubic":
		return cronet.QUICCongestionControlCubic, nil
	case "bbr":
		return cronet.QUICCongestionControlBBR, nil
	case "bbr2":
		return cronet.QUICCongestionControlBBRv2, nil
	case "reno":
		return cronet.QUICCongestionControlReno, nil
	default:
		return "", E.New("unknown quic congestion control: ", name)
	}
}

// newPrimaryEngineFactory returns the primary slot's create function.
//
// The first call starts the client NewOutbound already constructed, so the common path builds one
// client and the configuration validation happened at load time. Every later call constructs a new
// client: a cronet client whose Start failed is closed for good, and a released one has been closed
// too, so there is nothing to reuse. A creation error is soft - it is not cached, and the next
// demand retries - which is what makes a transient native start failure recoverable.
//
// The holder serializes calls to this function (at most one start in flight), so the `seeded` field
// needs no lock of its own.
func newPrimaryEngineFactory(seed *cronet.NaiveClient, options cronet.NaiveClientOptions) func() (naiveEngine, error) {
	seeded := seed
	return func() (naiveEngine, error) {
		client := seeded
		seeded = nil
		if client == nil {
			created, err := cronet.NewNaiveClient(options)
			if err != nil {
				return nil, err
			}
			client = created
		}
		if err := client.Start(); err != nil {
			return nil, err
		}
		return client, nil
	}
}

// Start prepares the outbound; it deliberately starts no native engine.
//
// # Why Start no longer calls client.Start
//
// adapter.StartStateStart runs for every configured outbound, selected or not. cronet's Start is
// the expensive half (one Chromium engine per session, with its network-service threads and
// session state - see engine_lifecycle.go), so starting it here made a profile's whole Naive node
// list resident before anything was dialled. The engine now starts inside the first dial that needs
// it. What is still done here is everything that is cheap and has to exist for the lifetime of the
// outbound: the scope owns the terminal close, the (empty) pressure seam is wired, and the build
// identity is recorded.
//
// # The engine version is not known here, and that is reported rather than faked
//
// Reading Engine().Version() before the engine started would call into an uninitialised handle. The
// contract therefore reports the build-derived half now and leaves the runtime half empty until the
// first start publishes an engine; NativeContract.EngineResident says which state a reader is in,
// so "not started yet" and "released while idle" cannot be mistaken for "engine version is unknown
// or broken".
func (h *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(h.shutdown)
	// The process admission guard owns one reclaim hook slot per outbound. See
	// registerNaiveShedHook for why this outbound contributes none, and what it cost when it did.
	registerNaiveShedHook(resourceguard.FromContext(h.ctx), h.primary)
	contract := h.NativeContract()
	h.logger.Info("NaiveProxy outbound prepared, cronet-go=", contract.ModuleVersion,
		" (fork=", contract.ModuleReplaced, "), native creation callback=", contract.CreationCallback,
		"; the native engine starts on the first connection")
	return nil
}

// poolCloser is the engine's connection-pool surface, as the pressure wiring sees it.
//
// It is an interface rather than *cronet.NaiveClient so the shed contract below can be exercised
// without a native engine; the production value is the client the outbound already owns, and no
// wrapper is added to the data path.
type poolCloser interface {
	CloseAllConnections()
}

// registerNaiveShedHook is where this outbound would hand a reclaim action to the process
// admission guard. It hands over none, and that is the fix rather than a missing line.
//
// # What the guard's hook contract allows
//
// resourceguard.RegisterShed is for CHEAP reclamation of resources that are not carrying traffic.
// Its contract names the forbidden action directly: a hook "must not close a connection that is
// serving a flow: the guard exists so that a working connection survives pressure" (guard.go §
// RegisterShed). The hook runs on the goroutine that observed the transition into LevelCritical,
// which on this path is a dial.
//
// # What the only close primitive at this pin actually does
//
// The pinned engine exposes Engine.CloseAllConnections and nothing narrower — there is no idle-only
// close in the cronet API. What it closes is every connection in the engine's network session,
// including CONNECT streams that are actively carrying data; the dependency pins that behaviour in
// its own test, which writes and reads through an established tunnel, calls CloseAllConnections, and
// then requires the connection to die: cronet-go `test/integration_test.go`
// TestCloseAllConnectionsThenClientClose, "connection should auto-close after CloseAllConnections()".
//
// # What that cost, and why it was worse than a redundant trim
//
// Registering this as a shed hook therefore terminated every live Naive tunnel on the transition
// into Critical. The transition happens on a dial, and one of the two things that publishes Critical
// is the Darwin system-pressure pass (service/oomkiller timer.go runPressureReclaim), which
// deliberately does NOT reset the network because a system-wide memory notification says nothing
// about whether this process's paths broke. So the paths that pass decided to keep were closed by
// the guard anyway; every closed flow redialled, and every redial is a creation that the gate admits
// at a quarter of the normal limit — a creation storm, on the pressure path, at the worst moment.
//
// The aggressive action a real crisis earns already belongs to the OOMKiller, which decides it from
// its own thresholds with hysteresis and runs it as a serialised pass. This outbound must not hold a
// second one that fires on a different event.
//
// # Where idle pool release stays
//
// The outbound DOES implement adapter.IdleConnectionReleaser now, but that action is safe for the
// opposite reason a shed hook is not: it refuses while any flow or dial is using the engines (see
// CloseIdleConnections and Outbound.useAccess), so it can never cut a live tunnel. The trim walk is
// an explicit idle pass, not a dial-time transition, so the two are not interchangeable. A shed hook
// would run on the dial goroutine at the moment the guard turns Critical, with the very flows the
// guard exists to protect still open - which is exactly the action this empty function refuses.
func registerNaiveShedHook(guard *resourceguard.Guard, client poolCloser) {
	if guard == nil || client == nil {
		return
	}
}

func (h *Outbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		h.logger.InfoContext(ctx, "outbound connection to ", destination)
		// dialNaiveTunnel completes the CONNECT handshake, so a 407 or a failed
		// first hop is a DialContext error with adapter.FailureFacts attached,
		// not a connection that closes on its first read. See failure.go.
		return h.dialTunnelObserved(func() (net.Conn, error) {
			if h.fallbackToH2 {
				return h.dialWithH3Fallback(ctx, destination)
			}
			return h.dialPrimaryTunnel(ctx, destination)
		})
	case N.NetworkUDP:
		if h.uotClient == nil {
			return nil, E.New("UDP is not supported unless UDP over TCP is enabled")
		}
		h.logger.InfoContext(ctx, "outbound UoT packet connection to ", destination)
		// The UoT client wraps the tunnel into a session, but every session is still one CONNECT
		// through the primary engine: naiveDialer.DialContext goes through the same admission and
		// tracking as the TCP path, so an active UoT session keeps the engine alive exactly like a
		// TCP flow and a closed one releases it.
		return h.uotClient.DialContext(ctx, network, destination)
	default:
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
}

// dialTunnelObserved is the one entry every Naive tunnel takes: TCP flows and UoT sessions alike.
//
// # What one "use" means
//
// beginUse admits the dial (or refuses it with net.ErrClosed after teardown) and the corresponding
// endUse runs when the returned connection is closed - not when DialContext returns. A CONNECT can
// outlive the dial for hours, so the connection's lifetime is the only window in which its engine
// must not be released. A dial that fails ends its use immediately.
//
// The reuse accounting from native_creation.go runs inside the same window, unchanged.
func (h *Outbound) dialTunnelObserved(dial func() (net.Conn, error)) (net.Conn, error) {
	if !h.beginUse() {
		return nil, net.ErrClosed
	}
	conn, err := h.observeTunnel(dial)
	if err != nil {
		h.endUse()
		return nil, err
	}
	return &trackedTunnelConn{Conn: conn, release: h.endUse}, nil
}

// beginUse admits one tunnel, or reports that the outbound has been torn down.
func (h *Outbound) beginUse() bool {
	h.useAccess.Lock()
	defer h.useAccess.Unlock()
	if h.closed {
		return false
	}
	h.inUse++
	return true
}

// endUse ends one tunnel's use. The guard against a negative count is not defensive noise: the
// tracked connection is closed by the caller, and a double Close must not steal another flow's use.
func (h *Outbound) endUse() {
	h.useAccess.Lock()
	if h.inUse > 0 {
		h.inUse--
	}
	h.useAccess.Unlock()
}

// dialPrimaryTunnel starts the engine on first demand and opens one CONNECT through it.
func (h *Outbound) dialPrimaryTunnel(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
	client, err := h.acquirePrimary(ctx)
	if err != nil {
		return nil, err
	}
	return dialNaiveTunnel(ctx, client, destination)
}

// acquirePrimary returns the resident primary engine, starting it once if there is none.
//
// The start log is emitted here rather than in the holder so the line can name the generation: the
// first demand logs generation 1, and a rebuild after an idle release logs the next one. A reused
// engine logs nothing, which is what keeps a noisy dial loop from turning into a log loop.
func (h *Outbound) acquirePrimary(ctx context.Context) (naiveDialerClient, error) {
	client, generation, version, err := h.primary.acquireWithVersion(ctx)
	if err != nil {
		return nil, err
	}
	if generation > 0 {
		// The version comes from the snapshot acquire took inside its publish section; querying the
		// engine again here would be a native call on a handle a teardown may already have destroyed.
		h.logger.Info("NaiveProxy engine started on demand, generation=", generation,
			", engine=", version)
	}
	return client, nil
}

// shutdown is the terminal close registered on the scope at Start. It marks the outbound closed
// before touching any engine, so a dial racing teardown is refused instead of acquiring an engine
// that is being destroyed, and then closes the primary and fallback slots. Both closes are
// idempotent, and a start that was still in flight is released by its own holder (see
// engineHolder.acquire).
func (h *Outbound) shutdown() error {
	h.useAccess.Lock()
	h.closed = true
	h.useAccess.Unlock()
	err := h.primary.close()
	if h.h2Fallback != nil {
		if h2Err := h.h2Fallback.Close(); h2Err != nil {
			if err == nil {
				err = h2Err
			} else {
				err = errors.Join(err, h2Err)
			}
		}
	}
	return err
}

// reportEngineCloseError puts a close failure on the outbound's normal log path. Slot and
// operation identify which lifecycle close failed without changing the close control flow.
func reportEngineCloseError(log logger.ContextLogger, slot, operation string, err error) {
	if err == nil || log == nil {
		return
	}
	log.Warn(E.Cause(err, "naive ", slot, " engine close failed during ", operation))
}

// wireEngineCloseErrorReporting supplies the logger to teardown paths that cannot return their
// error directly: late-start retirement, retired native calls, and idle releases by the holders.
func (h *Outbound) wireEngineCloseErrorReporting() {
	if h.primary != nil {
		h.primary.reportCloseError = func(operation string, err error) {
			reportEngineCloseError(h.logger, "primary", operation, err)
		}
	}
	if h.h2Fallback != nil {
		h.h2Fallback.reportCloseError = func(operation string, err error) {
			reportEngineCloseError(h.logger, "h2 fallback", operation, err)
		}
	}
}

// CloseIdleConnections is this outbound's adapter.IdleConnectionReleaser action: the existing idle
// walk (DEEP_IDLE, the memory trim, the reuse boundary and teardown all reach it) asks the outbound
// to drop what nobody is using. For a multiplexed engine "nobody is using" means no dial is in
// flight and no tunnel is open, and the resource to drop then is the engine itself: the network
// context, socket pool and session cache of a node that is merely quiet.
//
// # What it releases, measured
//
// The engine OBJECT goes to zero (Client() nil, NativeContract.EngineResident false) and the next
// demand rebuilds it. The native thread pool is process-global in the pinned Cronet and survives
// Engine.Destroy: on this host the first real start took the process from 8 to 21 threads, and the
// idle release returned 2 of them, not 13. So this is an engine/session-memory release, not a thread
// release; the startup saving (a never-dialled profile never creates the pool at all) is the part
// that removes threads. Stating that here is deliberate - a "released" claim that implied the thread
// count returns to its cold value would be false at this pin.
//
// # Why this is not the forbidden shed hook
//
// The decision and the detach are one critical section with dial admission (useAccess), so there is
// no interval in which a dial can acquire the engine this pass is about to close. If the check
// happened outside that lock, a dial could pass "inUse == 0" in the instant before the detach and
// then create a CONNECT on a client that is being destroyed - the "reclaimed the engine that was
// being used" race. The test for this is a concurrent dial loop against a release loop, not a
// single-threaded count.
//
// # What it does not do
//
// It never starts an engine and never dials: on a node that was never used it is a no-op. It does
// not reset the network or the h3 fallback window - those describe the path, not a quiet process -
// and it does not touch the UoT client, which owns no engine.
func (h *Outbound) CloseIdleConnections() {
	h.useAccess.Lock()
	if h.closed || h.inUse > 0 {
		h.useAccess.Unlock()
		return
	}
	primary := h.primary.detachIdle()
	var secondary naiveH2Client
	if h.h2Fallback != nil {
		secondary = h.h2Fallback.detachIdle()
	}
	h.useAccess.Unlock()
	if primary != nil {
		reportEngineCloseError(h.logger, "primary", "idle release", primary.Close())
	}
	if secondary != nil {
		reportEngineCloseError(h.logger, "h2 fallback", "idle release", secondary.Close())
	}
}

func (h *Outbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if h.uotClient == nil {
		return nil, E.New("UDP is not supported unless UDP over TCP is enabled")
	}
	return h.uotClient.ListenPacket(ctx, destination)
}

func (h *Outbound) InterfaceUpdated(ctx context.Context) {
	// The fallback window describes the network being left, so it is cleared
	// with the connections it describes: a failure observed on the old network
	// must not send the first CONNECT on the new one straight to HTTP/2.
	h.h3Fallback.reset()
	// Closing the pools is a network fact, not a memory decision: every socket on the old interface
	// is stranded and the connections riding it are expected to fail and be redialled. This must not
	// START an engine on a node that was cold, which is why it goes through the holders (no-op when
	// empty) rather than through acquire.
	h.primary.CloseAllConnections()
	if h.h2Fallback != nil {
		h.h2Fallback.CloseAllConnections()
	}
}

// Client returns the primary engine's client while one is resident, and nil otherwise.
//
// It never starts an engine: an accessor that started one would make a diagnostics call as
// expensive as a dial and would defeat the point of the lazy lifecycle. "Nil" is a real answer - the
// node has not been used, or its idle engine was released - and NativeContract.EngineResident says
// the same thing in the reported contract.
//
// # The returned pointer is a snapshot, not a lease
//
// It can become invalid the moment this call returns, for two separate reasons that a caller must not
// conflate:
//
//   - the IDLE walk may detach that engine on its next pass. A live tunnel's admission holds that off
//     (an engine with a counted use is never released as idle), so a caller holding a tunnel is safe
//     from this one;
//   - a TERMINAL close (config reload, stop, teardown) destroys the engine regardless of any
//     admission still counted. No dial admission holds Close off - only an EngineLease does, by
//     retiring that close to Release.
//
// Do not call into the native client through this pointer when a terminal close can run; use
// EnsureClientLease when the pointer has to stay usable across several caller steps.
func (h *Outbound) Client() *cronet.NaiveClient {
	engine := h.primary.current()
	if engine == nil {
		return nil
	}
	client, _ := engine.(*cronet.NaiveClient)
	return client
}

// EnsureClient starts the primary engine if none is resident and returns it.
//
// # Why this exists, and why it is not the data path
//
// One piece of tooling must reach the engine BEFORE any traffic exists: a net-log capture installs a
// log on the engine and then drives the first flow. The captures in test/naive_self_test.go use
// EnsureClientLease, because they keep calling the client across the flow; this plain accessor stays
// for callers that only need "start it if it is not started" and then dial through the outbound.
//
// # What it does NOT guarantee
//
// The returned pointer is only "the engine that was resident when you asked". Neither an idle
// release nor a teardown is held off by it: the idle walk can detach it on its next pass (this call's
// admission ends when it returns) and a teardown can destroy it. A caller that must keep calling into
// the native client - installing a net-log, reading a version, driving a first flow - uses
// EnsureClientLease instead, which pins the engine until Release.
func (h *Outbound) EnsureClient(ctx context.Context) (*cronet.NaiveClient, error) {
	if !h.beginUse() {
		return nil, net.ErrClosed
	}
	defer h.endUse()
	engine, generation, version, err := h.primary.acquireWithVersion(ctx)
	if err != nil {
		return nil, err
	}
	if generation > 0 {
		h.logger.Info("NaiveProxy engine started on demand, generation=", generation,
			", engine=", version)
	}
	client, isClient := asCronetClient(engine)
	if !isClient {
		return nil, E.New("naive outbound: the primary engine is not a cronet client")
	}
	return client, nil
}

// engineLeaseState is the ONE release shared by every handle of a lease.
//
// The release does two things that must happen together and exactly once: it ends the native-call
// pin (which may perform the retired Close) and it returns the dial admission. Keeping them behind a
// pointer to this state is what makes the lease copy-safe: copying the handle copies the pointer, so
// every copy shares one sync.Once, one release, and one admission return. A second release must never
// run h.endUse() again - that would decrement a DIFFERENT live tunnel's admission (endUse only guards
// against going negative, it cannot tell whose use it is taking) and let the idle walk detach an
// engine that tunnel is still using.
type engineLeaseState struct {
	once    sync.Once
	release func()
}

// asCronetClient is the concrete-client assertion used by the diagnostic accessors. It is a variable
// so a test can drive those accessors - and the start log line they emit - without a real client; the
// production build only ever gets the pinned *cronet.NaiveClient.
var asCronetClient = func(engine naiveEngine) (*cronet.NaiveClient, bool) {
	client, isClient := engine.(*cronet.NaiveClient)
	return client, isClient
}

// EngineLease is a started primary engine that cannot be released or destroyed while the lease is
// held.
//
// It is a HANDLE: copying it does not create a second release. Calling Release on any copy performs
// the one release; calling Release on every copy is safe, from any goroutine, and after the shared
// release has run each call is a no-op. The client pointer is invalid once the shared release has
// run, which (because the retired Close runs there) can be on any Release goroutine.
type EngineLease struct {
	client *cronet.NaiveClient
	state  *engineLeaseState
}

// Client returns the leased client. It stays valid until the shared release runs.
func (l *EngineLease) Client() *cronet.NaiveClient {
	if l == nil {
		return nil
	}
	return l.client
}

// Release ends the lease. It is idempotent across copies and safe to call from several goroutines;
// the shared release runs once, and that is where a close that arrived meanwhile is performed - so a
// Release can carry a native destroy on the caller's goroutine.
func (l *EngineLease) Release() {
	if l == nil || l.state == nil {
		return
	}
	l.state.once.Do(l.state.release)
}

// EnsureClientLease starts the primary engine if none is resident and PINS it for the caller.
//
// Use it when the engine must stay usable across several caller steps (the net-log capture is
// exactly that: start the log, drive the first flow, stop the log). While the lease is held the idle
// walk cannot detach the engine and a teardown cannot destroy it under a native call - the close is
// retired and runs inside Release. The lease also holds one dial admission, so the idle walk cannot
// free the engine the caller's own tunnel is using; a terminal close is still allowed to arrive, and
// it is retired to Release rather than refused.
//
// Release is the caller's responsibility: a lease that is never released keeps the engine pinned and
// delays a retired native Close. Every failure path before the lease exists returns the admission, so
// a failed call leaves no count behind.
func (h *Outbound) EnsureClientLease(ctx context.Context) (*EngineLease, error) {
	engine, state, version, generation, err := h.ensureEngineLease(ctx)
	if err != nil {
		return nil, err
	}
	if generation > 0 {
		h.logger.Info("NaiveProxy engine started on demand, generation=", generation,
			", engine=", version)
	}
	client, isClient := asCronetClient(engine)
	if !isClient {
		// A different client implementation cannot be handed out as a lease; release the admission
		// and the pin now instead of leaking them.
		state.once.Do(state.release)
		return nil, E.New("naive outbound: the primary engine is not a cronet client")
	}
	return &EngineLease{client: client, state: state}, nil
}

// ensureEngineLease is the lease machinery without the concrete-client requirement: it starts the
// engine if needed, pins it, and hands back the shared release plus the version snapshot. Keeping the
// type assertion OUT of here is what lets the accounting be tested with the fake engine - and a type
// mismatch above still releases the admission instead of leaking it.
func (h *Outbound) ensureEngineLease(ctx context.Context) (naiveEngine, *engineLeaseState, string, uint64, error) {
	if !h.beginUse() {
		return nil, nil, "", 0, net.ErrClosed
	}
	engine, generation, version, err := h.primary.acquireWithVersion(ctx)
	if err != nil {
		h.endUse()
		return nil, nil, "", 0, err
	}
	pinned, releasePin := h.primary.holdResident()
	if pinned == nil {
		// The engine was released between the acquire and the pin: report it instead of handing out
		// a pointer that is already gone.
		h.endUse()
		return nil, nil, "", 0, net.ErrClosed
	}
	return engine, &engineLeaseState{release: func() {
		releasePin()
		h.endUse()
	}}, version, generation, nil
}

type naiveDialer struct {
	// NaiveClient is only for a dialer constructed without an owner (a fixture for the dial
	// helpers). Production always sets owner, and the engine then comes from the outbound's lazy
	// slot, not from this field.
	*cronet.NaiveClient
	// owner is the outbound this dialer belongs to. It is used for the opt-in
	// H3->H2 retry; a nil owner (tests) means "no fallback".
	owner *Outbound
}

// DialContext is the entry the UoT client dials through. It uses the same
// handshaking tunnel as the TCP path: a UoT session rides inside one CONNECT, so
// a rejected CONNECT must fail here rather than after the session header was
// written into a tunnel that does not exist.
func (d *naiveDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) != N.NetworkTCP {
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
	if d.owner == nil {
		return dialNaiveTunnel(ctx, d.NaiveClient, destination)
	}
	return d.owner.dialTunnelObserved(func() (net.Conn, error) {
		if d.owner.fallbackToH2 {
			return d.owner.dialWithH3Fallback(ctx, destination)
		}
		return d.owner.dialPrimaryTunnel(ctx, destination)
	})
}

// cronetNaiveClientParams carries everything buildCronetNaiveClientOptions needs.
//
// The fields are unexported and the struct is internal: it exists to make the
// configuration -> Cronet mapping a pure function that a test can call, not to
// become part of any interface.
type cronetNaiveClientParams struct {
	ctx                     context.Context
	logger                  logger.ContextLogger
	serverAddress           M.Socksaddr
	serverName              string
	options                 option.NaiveOutboundOptions
	extraHeaders            map[string]string
	trustedRootCertificates string
	dialer                  N.Dialer
	dnsResolver             cronet.DNSResolverFunc
	echEnabled              bool
	echConfigList           []byte
	echQueryServerName      string
	quicCongestionControl   cronet.QUICCongestionControl
}

// buildCronetNaiveClientOptions maps a validated sing-box configuration onto
// cronet.NaiveClientOptions.
//
// It is a pure function with no side effects, which is what makes the plumbing
// testable: previously this mapping lived inline in NewOutbound, so a test could
// only assert that the option struct held a bool - it could not show that the value
// reached the Cronet constructor at all. The mapping is deliberately kept
// mechanical (no validation, no defaults beyond the switch statements already
// performed by the caller) so that reading it is enough to see every field.
func buildCronetNaiveClientOptions(params cronetNaiveClientParams) cronet.NaiveClientOptions {
	return cronet.NaiveClientOptions{
		Context:       params.ctx,
		Logger:        params.logger,
		ServerAddress: params.serverAddress,
		ServerName:    params.serverName,
		Username:      params.options.Username,
		Password:      params.options.Password,
		// InsecureConcurrency sets how many isolated sessions/pools to use;
		// TestForceSingleEngine sets how many Cronet engines back them. They are
		// independent: cronet-go decides with
		//   singleEngine: TestForceSingleEngine || runtime.GOOS == "ios"
		//   engineCount := 1; if concurrency > 1 && !singleEngine { engineCount = concurrency }
		// so leaving the switch false preserves the upstream macOS layout of N
		// engines.
		InsecureConcurrency:      params.options.InsecureConcurrency,
		TestForceSingleEngine:    params.options.InsecureConcurrencySingleEngine,
		ExtraHeaders:             params.extraHeaders,
		ReceiveWindow:            params.options.ReceiveWindow.Value(),
		TrustedRootCertificates:  params.trustedRootCertificates,
		Dialer:                   params.dialer,
		DNSResolver:              params.dnsResolver,
		ECHEnabled:               params.echEnabled,
		ECHConfigList:            params.echConfigList,
		ECHQueryServerName:       params.echQueryServerName,
		QUIC:                     params.options.QUIC,
		QUICCongestionControl:    params.quicCongestionControl,
		QUICSessionReceiveWindow: params.options.QUICSessionReceiveWindow.Value(),
	}
}

// validateReservedExtraHeaders rejects extra_headers entries that would override a
// Naive control header.
//
// The check delegates to cronet.IsReservedNaiveHeader so the reserved set has
// exactly one definition, shared with the code that builds the CONNECT request.
// Duplicating the list here would let the two drift, which is how the original
// override bug would come back.
func validateReservedExtraHeaders(extraHeaders map[string][]string) error {
	for key := range extraHeaders {
		if cronet.IsReservedNaiveHeader(key) {
			return E.New("extra_headers must not override the reserved Naive control header ",
				key, "; it would change protocol behaviour instead of adding a request header")
		}
	}
	return nil
}
