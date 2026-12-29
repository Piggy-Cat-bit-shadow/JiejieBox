//go:build with_tailscale

package derp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxService "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	boxScale "github.com/sagernet/sing-box/protocol/tailscale"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
	"github.com/sagernet/tailscale/client/local"
	"github.com/sagernet/tailscale/derp"
	"github.com/sagernet/tailscale/derp/derphttp"
	"github.com/sagernet/tailscale/derp/derpserver"
	"github.com/sagernet/tailscale/net/netmon"
	"github.com/sagernet/tailscale/net/stun"
	"github.com/sagernet/tailscale/net/wsconn"
	"github.com/sagernet/tailscale/tsweb"
	"github.com/sagernet/tailscale/types/key"

	"github.com/coder/websocket"
	"github.com/go-chi/render"
	"go4.org/mem"
)

func Register(registry *boxService.Registry) {
	boxService.Register[option.DERPServiceOptions](registry, C.TypeDERP, NewService)
}

type Service struct {
	boxService.Adapter
	ctx                  context.Context
	logger               logger.ContextLogger
	listener             *listener.Listener
	stunListener         *listener.Listener
	tlsConfig            tls.ServerConfig
	server               *derpserver.Server
	configPath           string
	verifyClientEndpoint []string
	verifyClientURL      []*option.DERPVerifyClientURLOptions
	verifyClientInbound  []string
	verifyClientKeys     []key.NodePublic
	home                 string
	meshKey              string
	meshKeyPath          string
	meshWith             []*option.DERPMeshOptions

	// Lifecycle ownership for the pieces Start creates. They are locals in Start by nature, and
	// nothing else in this package held them, so a close released the listener and TLS config only:
	// the HTTP server that was actually serving (with every accepted connection), the derpserver
	// that owns the DERP sessions, and the mesh watchers that run for the process's life all
	// outlived the service.
	//
	// Start and Close can overlap (box.go allows Close while Start is in flight), so each piece is
	// taken and cleared under access - a scope cleanup and Service.Close therefore never close the
	// same object twice.
	access      sync.Mutex
	httpServer  *http.Server
	meshCancel  context.CancelFunc
	meshClients []*derphttp.Client
}

func NewService(ctx context.Context, logger log.ContextLogger, tag string, options option.DERPServiceOptions) (adapter.Service, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, E.New("TLS is required for DERP server")
	}
	tlsConfig, err := tls.NewServer(ctx, logger, common.PtrValueOrDefault(options.TLS))
	if err != nil {
		return nil, err
	}

	var configPath string
	if options.ConfigPath != "" {
		configPath = filemanager.BasePath(ctx, os.ExpandEnv(options.ConfigPath))
	} else {
		return nil, E.New("missing config_path")
	}

	if options.MeshPSK != "" {
		err = checkMeshKey(options.MeshPSK)
		if err != nil {
			return nil, E.Cause(err, "invalid mesh_psk")
		}
	}

	verifyClientKeys := make([]key.NodePublic, 0, len(options.VerifyClientKey))
	for index, encodedKey := range options.VerifyClientKey {
		publicKey, err := boxScale.DecodeTailcatKey(encodedKey)
		if err != nil {
			return nil, E.Cause(err, "parse verify_client_key[", index, "]")
		}
		verifyClientKeys = append(verifyClientKeys, key.NodePublicFromRaw32(mem.B(publicKey[:])))
	}

	var stunListener *listener.Listener
	if options.STUN != nil && options.STUN.Enabled {
		if options.STUN.Listen == nil {
			options.STUN.Listen = (*badoption.Addr)(new(netip.IPv6Unspecified()))
		}
		if options.STUN.ListenPort == 0 {
			options.STUN.ListenPort = 3478
		}
		stunListener = listener.New(listener.Options{
			Context: ctx,
			Logger:  logger,
			Network: []string{N.NetworkUDP},
			Listen:  options.STUN.ListenOptions,
		})
	}

	return &Service{
		Adapter: boxService.NewAdapter(C.TypeDERP, tag),
		ctx:     ctx,
		logger:  logger,
		listener: listener.New(listener.Options{
			Context: ctx,
			Logger:  logger,
			Network: []string{N.NetworkTCP},
			Listen:  options.ListenOptions,
		}),
		stunListener:         stunListener,
		tlsConfig:            tlsConfig,
		configPath:           configPath,
		verifyClientEndpoint: options.VerifyClientEndpoint,
		verifyClientURL:      options.VerifyClientURL,
		verifyClientInbound:  options.VerifyClientInbound,
		verifyClientKeys:     verifyClientKeys,
		home:                 options.Home,
		meshKey:              options.MeshPSK,
		meshKeyPath:          options.MeshPSKFile,
		meshWith:             options.MeshWith,
	}, nil
}

func (d *Service) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateStart:
		config, err := readDERPConfig(d.ctx, filemanager.BasePath(d.ctx, d.configPath))
		if err != nil {
			return err
		}

		server := derpserver.New(config.PrivateKey, func(format string, args ...any) {
			d.logger.Debug(fmt.Sprintf(format, args...))
		})

		if len(d.verifyClientURL) > 0 {
			var httpClients []*http.Client
			var urls []string
			httpClientManager := service.FromContext[adapter.HTTPClientManager](d.ctx)
			for index, verifyOptions := range d.verifyClientURL {
				transport, createErr := httpClientManager.ResolveTransport(d.ctx, d.logger, verifyOptions.HTTPClientOptions)
				if createErr != nil {
					return E.Cause(createErr, "verify_client_url[", index, "]")
				}
				httpClients = append(httpClients, &http.Client{Transport: transport})
				urls = append(urls, verifyOptions.URL)
			}
			server.SetVerifyClientHTTPClient(httpClients)
			server.SetVerifyClientURL(urls)
		}

		verifyClientKeys := slices.Clone(d.verifyClientKeys)
		if len(d.verifyClientInbound) > 0 {
			inboundManager := service.FromContext[adapter.InboundManager](d.ctx)
			for _, inboundTag := range d.verifyClientInbound {
				inbound, loaded := inboundManager.Get(inboundTag)
				if !loaded {
					return E.New("verify_client_inbound: inbound not found: ", inboundTag)
				}
				tailcatInbound, isTailcat := inbound.(*boxScale.TailcatInbound)
				if !isTailcat {
					return E.New("verify_client_inbound: inbound is not Tailcat: ", inboundTag)
				}
				userKeys := tailcatInbound.UserPublicKeys()
				if len(userKeys) == 0 {
					return E.New("verify_client_inbound: inbound has no users: ", inboundTag)
				}
				verifyClientKeys = append(verifyClientKeys, tailcatInbound.PublicKey())
				verifyClientKeys = append(verifyClientKeys, userKeys...)
			}
		}
		if len(verifyClientKeys) > 0 {
			server.SetVerifyClientKeys(verifyClientKeys)
		}

		if d.meshKey != "" {
			server.SetMeshKey(d.meshKey)
		} else if d.meshKeyPath != "" {
			var meshKeyContent []byte
			meshKeyContent, err = filemanager.ReadFile(d.ctx, d.meshKeyPath)
			if err != nil {
				return err
			}
			err = checkMeshKey(string(meshKeyContent))
			if err != nil {
				return E.Cause(err, "invalid mesh_psk_path file")
			}
			server.SetMeshKey(string(meshKeyContent))
		}
		// The derpserver owns the DERP sessions (and the hijacked connections the HTTP server cannot
		// close), so the scope has to be able to stop it even on a failed Start.
		d.access.Lock()
		d.server = server
		d.access.Unlock()
		scope.Add(d.closeDerpServer)

		derpMux := http.NewServeMux()
		derpHandler := derpserver.Handler(server)
		derpHandler = addWebSocketSupport(server, derpHandler)
		derpMux.Handle("/derp", derpHandler)

		homeHandler, ok := getHomeHandler(d.home)
		if !ok {
			return E.New("invalid home value: ", d.home)
		}

		derpMux.HandleFunc("/derp/probe", derpserver.ProbeHandler)
		derpMux.HandleFunc("/derp/latency-check", derpserver.ProbeHandler)
		derpMux.HandleFunc("/bootstrap-dns", tsweb.BrowserHeaderHandlerFunc(handleBootstrapDNS(d.ctx)))
		derpMux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tsweb.AddBrowserHeaders(w)
			homeHandler.ServeHTTP(w, r)
		}))
		derpMux.Handle("/robots.txt", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tsweb.AddBrowserHeaders(w)
			io.WriteString(w, "User-agent: *\nDisallow: /\n")
		}))
		derpMux.Handle("/generate_204", http.HandlerFunc(derpserver.ServeNoContent))

		err = d.tlsConfig.Start()
		if err != nil {
			return err
		}
		scope.Add(d.tlsConfig.Close)

		tcpListener, err := d.listener.ListenTCP()
		if err != nil {
			return err
		}
		scope.Add(d.listener.Close)
		if len(d.tlsConfig.NextProtos()) == 0 {
			d.tlsConfig.SetNextProtos([]string{"h2", "http/1.1"})
		} else if !slices.Contains(d.tlsConfig.NextProtos(), "h2") {
			d.tlsConfig.SetNextProtos(append([]string{"h2"}, d.tlsConfig.NextProtos()...))
		}
		// The lazy TLS listener is wrapped so the service closes the accepted transport
		// instead of the dependency's swap-prone embedded conn; see tls_listener.go.
		tcpListener = newOwnedTLSListener(tcpListener, d.tlsConfig)
		httpServer := &http.Server{Handler: derpMux}
		badhttp.ConfigureHTTP2(httpServer)
		d.access.Lock()
		d.httpServer = httpServer
		d.access.Unlock()
		scope.Add(d.closeHTTPServer)
		go httpServer.Serve(tcpListener)

		if d.stunListener != nil {
			stunConn, err := d.stunListener.ListenUDP()
			if err != nil {
				return err
			}
			scope.Add(d.stunListener.Close)
			go d.loopSTUNPacket(stunConn.(*net.UDPConn))
		}
	case adapter.StartStatePostStart:
		derpServer := d.currentDerpServer()
		if len(d.verifyClientEndpoint) > 0 {
			var endpoints []*local.Client
			endpointManager := service.FromContext[adapter.EndpointManager](d.ctx)
			for _, endpointTag := range d.verifyClientEndpoint {
				endpoint, loaded := endpointManager.Get(endpointTag)
				if !loaded {
					return E.New("verify_client_endpoint: endpoint not found: ", endpointTag)
				}
				tsEndpoint, isTailscale := endpoint.(*boxScale.Endpoint)
				if !isTailscale {
					return E.New("verify_client_endpoint: endpoint is not Tailscale: ", endpointTag)
				}
				localClient, err := tsEndpoint.Server().LocalClient()
				if err != nil {
					return err
				}
				endpoints = append(endpoints, localClient)
			}
			derpServer.SetVerifyClientLocalClient(endpoints)
		}
		if len(d.meshWith) > 0 {
			if !derpServer.HasMeshKey() {
				return E.New("missing mesh psk")
			}
			// The watchers reconnect for as long as their context lives. They previously ran on
			// context.Background(), which nothing could cancel: every reload of this service left
			// one permanent reconnect loop per mesh_with entry. The context is cancelled by Close
			// (and by the scope cleanup), and the clients are closed with it, which is what makes
			// RunWatchConnectionLoop return.
			meshContext := d.meshWatcherContext(scope)
			for _, options := range d.meshWith {
				err := d.startMeshWithHost(meshContext, derpServer, options)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func checkMeshKey(meshKey string) error {
	checkRegex, err := regexp.Compile(`^[0-9a-f]{64}$`)
	if err != nil {
		return err
	}
	if !checkRegex.MatchString(meshKey) {
		return E.New("key must contain exactly 64 hex digits")
	}
	return nil
}

func (d *Service) startMeshWithHost(ctx context.Context, derpServer *derpserver.Server, server *option.DERPMeshOptions) error {
	meshDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:        d.ctx,
		Options:        server.DialerOptions,
		RemoteIsDomain: server.ServerIsDomain(),
		NewDialer:      true,
	})
	if err != nil {
		return err
	}
	hostname := derpMeshHostname(server.Host, server.Server, "")
	var stdConfig *tls.STDConfig
	if server.TLS != nil && server.TLS.Enabled {
		tlsConfig, err := tls.NewClient(d.ctx, d.logger, hostname, *server.TLS)
		if err != nil {
			return err
		}
		stdConfig, err = tlsConfig.STDConfig()
		if err != nil {
			return err
		}
		hostname = derpMeshHostname(server.Host, server.Server, tlsConfig.ServerName())
	}
	logf := func(format string, args ...any) {
		d.logger.Debug(F.ToString("mesh(", hostname, "): ", fmt.Sprintf(format, args...)))
	}
	var defaultPort uint16
	if stdConfig != nil {
		defaultPort = 443
	}
	meshHost := derpMeshHost(hostname, server.ServerPort, defaultPort)
	var serverURL string
	if stdConfig != nil {
		serverURL = "https://" + meshHost + "/derp"
	} else {
		serverURL = "http://" + meshHost + "/derp"
	}
	meshClient, err := derphttp.NewClient(derpServer.PrivateKey(), serverURL, logf, netmon.NewStatic())
	if err != nil {
		return err
	}
	meshClient.TLSConfig = stdConfig
	meshClient.MeshKey = derpServer.MeshKey()
	meshClient.WatchConnectionChanges = true
	meshClient.SetURLDialer(func(ctx context.Context, network, addr string) (net.Conn, error) {
		return meshDialer.DialContext(ctx, network, M.ParseSocksaddrHostPort(server.Server, M.ParseSocksaddr(addr).Port))
	})
	add := func(m derp.PeerPresentMessage) { derpServer.AddPacketForwarder(m.Key, meshClient) }
	remove := func(m derp.PeerGoneMessage) { derpServer.RemovePacketForwarder(m.Peer, meshClient) }
	notifyError := func(err error) { d.logger.Error(err) }
	d.trackMeshClient(meshClient)
	go meshClient.RunWatchConnectionLoop(ctx, derpServer.PublicKey(), logf, add, remove, notifyError)
	return nil
}

// currentDerpServer reads the server created in Start under the lifecycle lock: Close may run on
// another goroutine while PostStart is still starting the mesh watchers.
func (d *Service) currentDerpServer() *derpserver.Server {
	d.access.Lock()
	defer d.access.Unlock()
	return d.server
}

// meshWatcherContext returns the context the mesh watchers run under and registers its cancel with
// the scope. One context covers every mesh_with entry: they are started and stopped as one set.
func (d *Service) meshWatcherContext(scope *adapter.Scope) context.Context {
	ctx, cancel := context.WithCancel(d.ctx)
	d.access.Lock()
	d.meshCancel = cancel
	d.access.Unlock()
	scope.Add(func() error {
		d.stopMeshWatchers()
		return nil
	})
	return ctx
}

func (d *Service) trackMeshClient(client *derphttp.Client) {
	d.access.Lock()
	defer d.access.Unlock()
	d.meshClients = append(d.meshClients, client)
}

// stopMeshWatchers cancels the watchers' context and closes their clients. Both are required:
// RunWatchConnectionLoop only returns once its context is cancelled AND its client is closed.
func (d *Service) stopMeshWatchers() {
	d.access.Lock()
	cancel := d.meshCancel
	d.meshCancel = nil
	clients := d.meshClients
	d.meshClients = nil
	d.access.Unlock()
	if cancel != nil {
		cancel()
	}
	for _, client := range clients {
		_ = client.Close()
	}
}

// closeHTTPServer stops Serve and closes every connection it accepted. Hijacked connections - the
// DERP sessions - are not http.Server's to close; closeDerpServer stops those.
func (d *Service) closeHTTPServer() error {
	d.access.Lock()
	server := d.httpServer
	d.httpServer = nil
	d.access.Unlock()
	if server == nil {
		return nil
	}
	return server.Close()
}

func (d *Service) closeDerpServer() error {
	d.access.Lock()
	server := d.server
	d.server = nil
	d.access.Unlock()
	if server == nil {
		return nil
	}
	return server.Close()
}

func (d *Service) Close() error {
	// New work first, then the work already accepted, then the background watchers, then the
	// listeners and TLS config that backed them. Every step is a no-op when its piece was never
	// started, and each piece is cleared as it is closed, so a scope cleanup that already ran does
	// not close it a second time.
	d.stopMeshWatchers()
	listenerError := common.Close(
		common.PtrOrNil(d.listener),
		common.PtrOrNil(d.stunListener),
		d.tlsConfig,
	)
	if E.IsClosed(listenerError) {
		// The http.Server's Close closes the listener it was serving on. The listener is still this
		// service's to release, and closing an already-closed one is the expected outcome of an
		// orderly teardown rather than a fault - the same rule the lifecycle scope applies to a
		// cleanup's error.
		listenerError = nil
	}
	return E.Errors(
		d.closeHTTPServer(),
		d.closeDerpServer(),
		listenerError,
	)
}

var homePage = `
<h1>DERP</h1>
<p>
  This is a <a href="https://tailscale.com/">Tailscale</a> DERP server.
</p>

<p>
  It provides STUN, interactive connectivity establishment, and relaying of end-to-end encrypted traffic
  for Tailscale clients.
</p>

<p>
  Documentation:
</p>

<ul>

<li><a href="https://tailscale.com/kb/1232/derp-servers">About DERP</a></li>
<li><a href="https://pkg.go.dev/tailscale.com/derp">Protocol & Go docs</a></li>
<li><a href="https://github.com/tailscale/tailscale/tree/main/cmd/derper#derp">How to run a DERP server</a></li>

</body>
</html>
`

func getHomeHandler(val string) (_ http.Handler, ok bool) {
	if val == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(200)
			w.Write([]byte(homePage))
		}), true
	}
	if val == "blank" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(200)
		}), true
	}
	if strings.HasPrefix(val, "http://") || strings.HasPrefix(val, "https://") {
		return http.RedirectHandler(val, http.StatusFound), true
	}
	return nil, false
}

func addWebSocketSupport(s *derpserver.Server, base http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := strings.ToLower(r.Header.Get("Upgrade"))

		// Very early versions of Tailscale set "Upgrade: WebSocket" but didn't actually
		// speak WebSockets (they still assumed DERP's binary framing). So to distinguish
		// clients that actually want WebSockets, look for an explicit "derp" subprotocol.
		if up != "websocket" || !strings.Contains(r.Header.Get("Sec-Websocket-Protocol"), "derp") {
			base.ServeHTTP(w, r)
			return
		}

		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			Subprotocols:   []string{"derp"},
			OriginPatterns: []string{"*"},
			// Disable compression because we transmit WireGuard messages that
			// are not compressible.
			// Additionally, Safari has a broken implementation of compression
			// (see https://github.com/nhooyr/websocket/issues/218) that makes
			// enabling it actively harmful.
			CompressionMode: websocket.CompressionDisabled,
		})
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusInternalError, "closing")
		if c.Subprotocol() != "derp" {
			c.Close(websocket.StatusPolicyViolation, "client must speak the derp subprotocol")
			return
		}
		wc := wsconn.NetConn(r.Context(), c, websocket.MessageBinary, r.RemoteAddr)
		brw := bufio.NewReadWriter(bufio.NewReader(wc), bufio.NewWriter(wc))
		s.Accept(r.Context(), wc, brw, r.RemoteAddr)
	})
}

func handleBootstrapDNS(ctx context.Context) http.HandlerFunc {
	dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connection", "close")
		if queryDomain := r.URL.Query().Get("q"); queryDomain != "" {
			addresses, err := dnsRouter.Lookup(ctx, queryDomain, adapter.DNSQueryOptions{})
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			render.JSON(w, r, render.M{
				queryDomain: addresses,
			})
			return
		}
		w.Write([]byte("{}"))
	}
}

type derpConfig struct {
	PrivateKey key.NodePrivate
}

func readDERPConfig(ctx context.Context, path string) (*derpConfig, error) {
	content, err := filemanager.ReadFile(ctx, path)
	if err != nil {
		if os.IsNotExist(err) {
			return writeNewDERPConfig(ctx, path)
		}
		return nil, err
	}
	var config derpConfig
	err = json.Unmarshal(content, &config)
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func writeNewDERPConfig(ctx context.Context, path string) (*derpConfig, error) {
	newKey := key.NewNode()
	err := filemanager.MkdirAll(ctx, filepath.Dir(path), 0o777)
	if err != nil {
		return nil, err
	}
	config := derpConfig{
		PrivateKey: newKey,
	}
	content, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	err = filemanager.WriteFile(ctx, path, content, 0o644)
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (d *Service) loopSTUNPacket(packetConn *net.UDPConn) {
	buffer := make([]byte, 65535)
	oob := make([]byte, 1024)
	var (
		n        int
		oobN     int
		addrPort netip.AddrPort
		err      error
	)
	for {
		n, oobN, _, addrPort, err = packetConn.ReadMsgUDPAddrPort(buffer, oob)
		if err != nil {
			if E.IsClosedOrCanceled(err) {
				return
			}
			time.Sleep(time.Second)
			continue
		}
		if !stun.Is(buffer[:n]) {
			continue
		}
		txid, err := stun.ParseBindingRequest(buffer[:n])
		if err != nil {
			continue
		}
		packetConn.WriteMsgUDPAddrPort(stun.Response(txid, addrPort), oob[:oobN], addrPort)
	}
}

func (d *Service) References() ([]string, []string) {
	references := common.FilterNotDefault(common.Map(d.meshWith, func(it *option.DERPMeshOptions) string {
		return it.Detour
	}))
	return append(references, d.verifyClientEndpoint...), nil
}

func derpMeshHostname(serverHost, serverAddress, tlsServerName string) string {
	if serverHost != "" {
		return serverHost
	}
	if tlsServerName != "" {
		return tlsServerName
	}
	return serverAddress
}

// derpMeshHost renders the mesh peer URL host using the scheme's default port.
func derpMeshHost(hostname string, port uint16, defaultPort uint16) string {
	return badhttp.FormatHostPort(hostname, port, defaultPort)
}
