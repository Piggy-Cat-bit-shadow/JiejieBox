//go:build with_quic

package masque

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/v2rayhttp"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// This file drives the production MASQUE client and session against a real loopback peer whose
// outer QUIC packet size is deliberately constrained. The peer runs both HTTP/3 (UDP) and HTTP/2
// (TCP) on the same port from the production masque.Server, so the only way a full-size inner
// packet can be delivered after an H3 DATAGRAM ceiling failure is a carrier change.
//
// The geometry being exercised (all sizes include the MASQUE framing where noted):
//
//	inner IP packet           1280 bytes (the IPv6 minimum link MTU, masque.DefaultMTU)
//	HTTP/3 datagram payload   1 context ID + 1 quarter-stream-ID (currently used stream) + 1280
//	QUIC DATAGRAM frame       1 type + 2 length + HTTP/3 datagram payload
//	outer QUIC packet         1200 bytes when the client's InitialPacketSize/Ceiling are 1200
//
// quic-go's conservative payload estimate is InitialPacketSize - 37 (short-header type byte + the
// maximum 20-byte connection ID + 16-byte AEAD tag), and validateDatagramSize caps the QUIC
// DATAGRAM payload by that estimate. For an outer size of 1200 that is 1163. The HTTP/3 layer then
// subtracts the quarter-stream-ID length (1 for the first request stream) and the MASQUE session
// subtracts the 1-byte Context ID, so the maximum inner IP packet is 1161 bytes: a 512-byte packet
// works, a 1280-byte packet must fail with DatagramTooLargeError and its reported inner ceiling is
// below minimumLinkMTU.

type geometryDualServer struct {
	address   string
	server    *Server
	handler   *e2eServerHandler
	h3Request atomic.Int64
	h2Request atomic.Int64
	h3        *http3.Server
	h2        *http.Server
}

// geometryTunnelRequest is the TunnelRequest implementation for both HTTP versions. For H3 it
// returns the same DatagramStream the production H3 server would; for H2 it wraps the request
// body and response writer exactly like transport/http's own httpTunnelRequest.
type geometryTunnelRequest struct {
	request   *http.Request
	writer    http.ResponseWriter
	responded bool
}

func (r *geometryTunnelRequest) Request() *http.Request { return r.request }

func (r *geometryTunnelRequest) Source() M.Socksaddr { return M.Socksaddr{} }

func (r *geometryTunnelRequest) Accept() (io.ReadWriteCloser, error) {
	r.responded = true
	r.writer.Header().Set("Capsule-Protocol", "?1")
	r.writer.WriteHeader(http.StatusOK)
	if flusher, ok := r.writer.(http.Flusher); ok {
		flusher.Flush()
	}
	if r.request.ProtoMajor == 3 {
		stream, isStream := transportHTTP.HTTP3StreamFunc(r.request.Context(), r.writer)
		if !isStream {
			return nil, errors.New("the HTTP/3 response did not produce a datagram stream")
		}
		return stream, nil
	}
	return v2rayhttp.NewHTTP2Wrapper(&v2rayhttp.ServerHTTPConn{
		HTTP2Conn:  v2rayhttp.NewHTTPConn(r.request.Body, r.writer),
		Controller: http.NewResponseController(r.writer),
	}), nil
}

func (r *geometryTunnelRequest) Reject(statusCode int, header http.Header) {
	r.responded = true
	r.writer.WriteHeader(statusCode)
}

func (s *geometryDualServer) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.ProtoMajor == 3 {
		s.h3Request.Add(1)
	} else {
		s.h2Request.Add(1)
	}
	s.server.NewTunnelRequest(request.Context(), &geometryTunnelRequest{request: request, writer: writer})
}

// startGeometryDualServer starts production HTTP/3 and HTTP/2 tunnel servers on the same loopback
// host and port. Both terminate CONNECT-IP in the production masque.Server and deliver the
// decapsulated inner IP packets into the same handler.
func startGeometryDualServer(t *testing.T, enableDatagrams bool) *geometryDualServer {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)

	logger := log.NewNOPFactory().NewLogger("geometry-dual-server")
	handler := &e2eServerHandler{}
	server, err := NewServer(ServerOptions{
		Context: context.Background(),
		Logger:  logger,
		Path:    "/",
		Address: []netip.Prefix{
			netip.MustParsePrefix("10.1.0.1/24"),
			netip.MustParsePrefix("fd00:9::1/64"),
		},
		AdvertiseRoutes: []netip.Prefix{
			netip.MustParsePrefix("192.168.77.0/24"),
			netip.MustParsePrefix("fd00:2::/64"),
		},
		Handler: handler,
	})
	require.NoError(t, err)
	current := &geometryDualServer{server: server, handler: handler}

	// Bind the TCP side first and give UDP the same numeric port. Windows can reserve an
	// ephemeral range that makes one attempt fail with WSAEACCES; retry the pair, not the test.
	var tcpListener net.Listener
	var packetConn *net.UDPConn
	for attempt := range 32 {
		tcpListener, err = net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		port := tcpListener.Addr().(*net.TCPAddr).Port
		packetConn, err = net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err == nil {
			break
		}
		_ = tcpListener.Close()
		if attempt == 31 {
			require.NoError(t, err)
		}
	}
	current.address = tcpListener.Addr().String()

	current.h3 = &http3.Server{
		Handler: current,
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{certificate},
			NextProtos:   []string{http3.NextProtoH3},
		},
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       60 * time.Second,
			EnableDatagrams:      enableDatagrams,
		},
		EnableDatagrams: enableDatagrams,
	}
	go func() { _ = current.h3.Serve(packetConn) }()

	// The same numeric port is already bound on TCP. A client configured for version 3 targets one
	// address and host:port pair; the carrier fallback therefore reaches HTTP/2 on exactly the
	// same authority.
	current.h2 = &http.Server{
		Handler: current,
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{certificate},
			NextProtos:   []string{"h2", "http/1.1"},
		},
	}
	require.NoError(t, http2.ConfigureServer(current.h2, &http2.Server{}))
	tlsListener := stdTLS.NewListener(tcpListener, current.h2.TLSConfig)
	go func() {
		if serveErr := current.h2.Serve(tlsListener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			println("geometry H2 server stopped:", serveErr.Error())
		}
	}()

	t.Cleanup(func() {
		_ = current.h3.Close()
		_ = current.h2.Close()
		_ = packetConn.Close()
		_ = tcpListener.Close()
	})
	return current
}

// geometryClientHandler is the ClientHandler for the production transport/masque Client. It
// records what it was given so the test can inspect the inner ICMP response and the carrier
// transport transitions without reaching into the client's private state.
type geometryClientHandler struct {
	access     sync.Mutex
	configs    []Configuration
	inbound    [][]byte
	transports []transportHTTP.TunnelTransport
}

// geometryDualDialer is the transport dialer the production HTTP client needs for this test: it
// must be able to open both a UDP socket for HTTP/3 and a TCP socket for the HTTP/2 fallback. The
// e2eUDPDialer used by the DATAGRAM-only fixtures always calls DialUDP and would make the TLS
// handshake against the TCP fallback wait on a UDP socket forever.
type geometryDualDialer struct{}

func (geometryDualDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, network, destination.String())
}

func (geometryDualDialer) ListenPacket(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	return net.ListenUDP("udp", nil)
}

func newGeometryClientHandler() *geometryClientHandler {
	return &geometryClientHandler{}
}

func (h *geometryClientHandler) UpdateConfiguration(configuration Configuration) error {
	h.access.Lock()
	h.configs = append(h.configs, configuration)
	h.access.Unlock()
	return nil
}

func (h *geometryClientHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.access.Lock()
	for _, packetBuffer := range packetBuffers {
		h.inbound = append(h.inbound, append([]byte(nil), packetBuffer.Bytes()...))
	}
	h.access.Unlock()
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *geometryClientHandler) FrontHeadroom() int { return PacketHeadroom }

func (h *geometryClientHandler) UpdateTunnelTransport(_ context.Context, tunnelTransport transportHTTP.TunnelTransport) {
	h.access.Lock()
	h.transports = append(h.transports, tunnelTransport)
	h.access.Unlock()
}

func (h *geometryClientHandler) transportSequence() []transportHTTP.TunnelTransport {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]transportHTTP.TunnelTransport(nil), h.transports...)
}

func (h *geometryClientHandler) inboundPackets() [][]byte {
	h.access.Lock()
	defer h.access.Unlock()
	packets := make([][]byte, len(h.inbound))
	copy(packets, h.inbound)
	return packets
}

func (h *geometryClientHandler) latestAddresses() []netip.Prefix {
	h.access.Lock()
	defer h.access.Unlock()
	if len(h.configs) == 0 {
		return nil
	}
	return append([]netip.Prefix(nil), h.configs[len(h.configs)-1].Address...)
}

func firstIPv4Address(prefixes []netip.Prefix) netip.Addr {
	for _, prefix := range prefixes {
		if prefix.Addr().Is4() {
			return prefix.Addr()
		}
	}
	return netip.Addr{}
}

func waitForGeometryReady(t *testing.T, client *Client) {
	t.Helper()
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
}

func startGeometryClient(t *testing.T, address string, quicOptions option.QUICOptions) (*Client, *geometryClientHandler, *transportHTTP.Client) {
	t.Helper()
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	logger := log.NewNOPFactory().NewLogger("geometry-client")
	httpClient, err := transportHTTP.NewClientWithTLS(context.Background(), logger, geometryDualDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3, HTTP3Options: quicOptions})
	require.NoError(t, err)
	handler := newGeometryClientHandler()
	client, err := NewClient(ClientOptions{
		Context:    context.Background(),
		Logger:     logger,
		HTTPClient: httpClient,
		Path:       "/",
		Handler:    handler,
	})
	require.NoError(t, err)
	client.Start()
	t.Cleanup(func() { _ = client.Close() })
	waitForGeometryReady(t, client)
	return client, handler, httpClient
}

// TestH3DatagramMTUFailureFeedsBackToTheCarrierAndTheNextSessionCarriesFullPackets is the red/green
// geometry loop proof.
//
// The peer is the production server, reachable over both HTTP/3 and HTTP/2 on one port. The client
// is configured with a 1200-byte outer QUIC packet preference/ceiling (the value the detour clamp
// uses when a lower tunnel leaves exactly the QUIC minimum). Handshake and CONNECT-IP succeed, and
// a small packet crosses. A 1280-byte inner packet then reaches the real quic-go DATAGRAM size
// check, which rejects it because the remaining payload budget is below the tunnel's minimum link
// MTU. The desired carrier feedback is:
//
//  1. the failing H3 session is cancelled (its resource is released);
//  2. the HTTP/3 verdict is armed, so the next setup skips the same geometry-incapable H3 path;
//  3. the replacement session is established over HTTP/2 on the same authority and carries the
//     exact 1280-byte packet in capsules;
//  4. no second H3 session is opened in place of that fallback.
func TestH3DatagramMTUFailureFeedsBackToTheCarrierAndTheNextSessionCarriesFullPackets(t *testing.T) {
	if !geometryH2ExtendedConnectTestable {
		// This build profile cannot carry HTTP/2 extended CONNECT: Go 1.27 without badlinkname
		// compiles transport/http's extended_connect_disabled.go, and a badlinkname-only build
		// without http2legacy rejects the `:protocol` pseudo-header before any frame exists.
		// Asserting an HTTP/2 replacement here tests a carrier this build does not have. The
		// with_quic step in verify.yml runs the shipped profile tags (which include
		// http2legacy) and executes this assertion.
		t.Skip("HTTP/2 extended CONNECT is unavailable in this build profile (Go 1.27 without http2legacy or the http2stdlibwrap opt-in); run with the shipped profile tags, e.g. -tags with_quic,http2legacy")
	}
	if !geometryH2ExtendedConnectReady() {
		// The http2stdlibwrap opt-in is compiled in, but Go 1.27's stdlib net/http server only
		// advertises extended CONNECT when the http2xconnect GODEBUG is enabled at process
		// start. Without it the production client correctly falls back to HTTP/1.1 and this
		// HTTP/2 assertion is inapplicable.
		t.Skip("this http2stdlibwrap opt-in build needs GODEBUG=http2xconnect=1 for the test's net/http server to enable extended CONNECT")
	}
	server := startGeometryDualServer(t, true)
	client, handler, httpClient := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1200,
		InitialPacketSizeCeiling: 1200,
		DisablePathMTUDiscovery:  true,
	})

	require.Equal(t, []transportHTTP.TunnelTransport{transportHTTP.TunnelTransportHTTP3},
		handler.transportSequence(), "the initial session must be the H3 DATAGRAM path under test")
	require.Zero(t, httpClient.HTTP3Verdict().BrokenUntil, "a successful CONNECT must leave no H3 verdict")

	initialSource := firstIPv4Address(handler.latestAddresses())
	require.True(t, initialSource.Is4(), "the initial session must have an assigned IPv4 address")
	small := buildBenchIPv4Packet(512, 17,
		initialSource, netip.MustParseAddr("192.168.77.10"))
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, small), false))
	require.Eventually(t, func() bool {
		return len(server.handler.delivered()) == 1
	}, 5*time.Second, 10*time.Millisecond, "the 512-byte packet must cross the constrained H3 path")
	require.Equal(t, small, server.handler.delivered()[0])
	require.Equal(t, int64(1), server.h3Request.Load())
	require.Zero(t, server.h2Request.Load())
	require.Empty(t, handler.inboundPackets(), "a small packet that fits must not produce any feedback error")

	full := buildBenchIPv4Packet(1280, 17, initialSource, netip.MustParseAddr("192.168.77.10"))
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, full), false),
		"WritePacketBuffers reports the accepted batch; the geometry failure travels through the session loop")

	// Wait for the carrier to select HTTP/2 for the replacement session. Before the fix the Client
	// loop only saw a generic session error, cleared H3's verdict on the successful CONNECT, and
	// dialled the same geometry-incapable H3 path again, so this never becomes HTTP/2.
	fallbackDeadline := time.Now().Add(12 * time.Second)
	for {
		sequence := handler.transportSequence()
		if len(sequence) > 0 && sequence[len(sequence)-1] == transportHTTP.TunnelTransportHTTP2 {
			break
		}
		if time.Now().After(fallbackDeadline) {
			t.Logf("no HTTP/2 fallback: transports=%v h3Requests=%d h2Requests=%d verdict=%+v ledger=%+v ready=%v",
				sequence, server.h3Request.Load(), server.h2Request.Load(),
				httpClient.HTTP3Verdict(), client.ResidencyLedger(), client.Ready())
			t.FailNow()
		}
		time.Sleep(10 * time.Millisecond)
	}

	// The failing generation ended and the replacement is a genuinely new session.
	require.Eventually(t, func() bool { return client.Ready() }, 5*time.Second, 10*time.Millisecond)
	ledger := client.ResidencyLedger()
	require.GreaterOrEqual(t, ledger.Terminated, uint64(1), "the failing H3 generation must be terminated")
	require.GreaterOrEqual(t, server.h2Request.Load(), int64(1), "the replacement must be an HTTP/2 CONNECT-IP session")
	require.Equal(t, int64(1), server.h3Request.Load(),
		"the next setup must not open another H3 session before the fallback has carried traffic")

	verdict := httpClient.HTTP3Verdict()
	require.False(t, verdict.BrokenUntil.IsZero(),
		"the H3 data-plane geometry failure must be remembered as an H3 carrier verdict")
	require.Positive(t, verdict.Backoff,
		"the remembered failure must use the existing H3 backoff ladder rather than an immediate redial")

	// The replacement HTTP/2 session carries a full-size packet through the capsule framing on the
	// same host:port authority. Its address pool assignment is a fresh resource for this generation
	// (the first H3 session's address is not assumed to carry over), so build the packet for the
	// address the replacement actually assigned. The payload must be byte-identical.
	fallbackSource := firstIPv4Address(handler.latestAddresses())
	require.True(t, fallbackSource.Is4(), "the HTTP/2 replacement must have its own assigned IPv4 address")
	t.Logf("geometry generations: h3 source=%s, h2 source=%s", initialSource, fallbackSource)
	fallbackFull := buildBenchIPv4Packet(1280, 17, fallbackSource, netip.MustParseAddr("192.168.77.10"))
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, fallbackFull), false))
	deliveryDeadline := time.Now().Add(5 * time.Second)
	for len(server.handler.delivered()) != 2 {
		if time.Now().After(deliveryDeadline) {
			inbound := handler.inboundPackets()
			t.Logf("HTTP/2 capsule did not carry full packet: delivered=%d inbound=%d transports=%v ready=%v",
				len(server.handler.delivered()), len(inbound), handler.transportSequence(), client.Ready())
			if len(inbound) > 0 {
				t.Logf("inbound first=%x", inbound[0][:min(len(inbound[0]), 72)])
			}
			client.access.Lock()
			stateCurrent := client.current
			client.access.Unlock()
			if stateCurrent != nil {
				state := stateCurrent.loadState()
				t.Logf("client state: ready=%v addresses=%v routesAdvertised=%v routes=%v datagramsNil=%v ownedNil=%v",
					state.ready, state.configuration.Address, state.configuration.RoutesAdvertised,
					state.configuration.Routes, stateCurrent.session.datagrams == nil, stateCurrent.session.ownedDatagrams == nil)
			}
			t.FailNow()
		}
		time.Sleep(10 * time.Millisecond)
	}
	delivered := server.handler.delivered()
	require.Equal(t, fallbackFull, delivered[1], "the fallback must preserve the inner IP bytes exactly")

	// No silent loss: the H3 session ended and its only full-size packet was never delivered there.
	require.Equal(t, small, delivered[0])
	require.NotEqual(t, full, delivered[0])

	ledger = client.ResidencyLedger()
	require.Zero(t, ledger.Creating, "the replacement session is ready, not still connecting")
	require.Equal(t, uint64(1), ledger.Active, "the replacement session owns the traffic just delivered")
	require.GreaterOrEqual(t, ledger.Terminated, uint64(1))
}

// TestDefaultOuterGeometryBoundarySendsPTBFor1400AndKeepsTheSession is the non-fatal boundary proof.
//
// With the product's default 1331-byte outer packet (inner 1280 + masque.QUICPacketOverhead 51),
// the accounted ceiling is 1331 - 51 = 1280 bytes. quic-go's own estimate subtracts only the
// 37-byte short header type, connection ID and AEAD tag: it would admit an inner 1292 bytes
// (1331 - 37 - 1 quarter-stream-ID - 1 Context ID) which can be dropped silently when the
// server uses a long connection ID, so the session now refuses it with the accurate ceiling.
// A 1280-byte packet fits, while a 1400-byte packet receives a Packet Too Big advertising 1280
// and the session survives unchanged.
func TestDefaultOuterGeometryBoundarySendsPTBFor1400AndKeepsTheSession(t *testing.T) {
	server := startGeometryDualServer(t, true)
	client, handler, httpClient := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1280 + QUICPacketOverhead,
		InitialPacketSizeCeiling: 1280 + QUICPacketOverhead,
		DisablePathMTUDiscovery:  true,
	})
	require.Equal(t, []transportHTTP.TunnelTransport{transportHTTP.TunnelTransportHTTP3}, handler.transportSequence())

	assignSource := netip.MustParseAddr("10.1.0.2")
	destination := netip.MustParseAddr("192.168.77.10")
	p1280 := buildBenchIPv4Packet(1280, 17, assignSource, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, p1280), false))
	require.Eventually(t, func() bool { return len(server.handler.delivered()) == 1 },
		5*time.Second, 10*time.Millisecond, "the 1280-byte inner packet must fit the default outer geometry")
	require.Equal(t, p1280, server.handler.delivered()[0])

	p1400 := buildBenchIPv4Packet(1400, 17, assignSource, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, p1400), false))
	require.Eventually(t, func() bool { return len(handler.inboundPackets()) == 1 },
		5*time.Second, 10*time.Millisecond, "an oversized DATAGRAM above the minimum link MTU must yield a PTB")
	ptb := handler.inboundPackets()[0]
	require.GreaterOrEqual(t, len(ptb), 28, "the ICMPv4 Packet Too Big must carry its full header")
	require.Equal(t, uint8(4), ptb[0]>>4)
	require.Equal(t, uint8(3), ptb[20], "ICMP Destination Unreachable")
	require.Equal(t, uint8(4), ptb[21], "Fragmentation Needed (DF set)")
	require.Equal(t, uint16(1280), uint16(ptb[26])<<8|uint16(ptb[27]),
		"the advertised MTU is the accounted inner ceiling: 1331-51 = 1280")

	require.Len(t, server.handler.delivered(), 1, "the oversized datagram itself must not be delivered")
	require.Len(t, handler.transportSequence(), 1,
		"a PTB-eligible DATAGRAM size failure must not cancel or replace the session")
	require.True(t, client.Ready())
	require.Zero(t, httpClient.HTTP3Verdict().BrokenUntil,
		"a PTB handled inside a live session must not arm the H3 failure verdict")
	require.Equal(t, int64(1), server.h3Request.Load())
	require.Zero(t, server.h2Request.Load())

	// The next boundary-sized packet still succeeds on the same session after the PTB.
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, p1280), false))
	require.Eventually(t, func() bool { return len(server.handler.delivered()) == 2 },
		5*time.Second, 10*time.Millisecond, "the session must keep carrying boundary packets after the PTB")
	require.Equal(t, p1280, server.handler.delivered()[1])
	require.Equal(t, []transportHTTP.TunnelTransport{transportHTTP.TunnelTransportHTTP3}, handler.transportSequence())
}

// TestDefaultOuterGeometryIPv6PTBAnd1280Delivery is the IPv6 half of the same boundary.
func TestDefaultOuterGeometryIPv6PTBAnd1280Delivery(t *testing.T) {
	server := startGeometryDualServer(t, true)
	client, handler, httpClient := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1280 + QUICPacketOverhead,
		InitialPacketSizeCeiling: 1280 + QUICPacketOverhead,
		DisablePathMTUDiscovery:  true,
	})
	source := netip.MustParseAddr("fd00:9::2")
	destination := netip.MustParseAddr("fd00:2::10")
	p1280 := buildBenchIPv6Packet(1280, 17, source, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, p1280), false))
	require.Eventually(t, func() bool { return len(server.handler.delivered()) == 1 },
		5*time.Second, 10*time.Millisecond, "the 1280-byte IPv6 packet must fit the default outer geometry")
	require.Equal(t, p1280, server.handler.delivered()[0])

	p1400 := buildBenchIPv6Packet(1400, 17, source, destination)
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, p1400), false))
	require.Eventually(t, func() bool { return len(handler.inboundPackets()) == 1 },
		5*time.Second, 10*time.Millisecond, "an oversized IPv6 DATAGRAM must yield ICMPv6 Packet Too Big")
	ptb := handler.inboundPackets()[0]
	require.GreaterOrEqual(t, len(ptb), 48)
	require.Equal(t, uint8(6), ptb[0]>>4)
	require.Equal(t, uint8(58), ptb[6], "ICMPv6")
	require.Equal(t, uint8(2), ptb[40], "Packet Too Big")
	require.Equal(t, uint32(1280), uint32(ptb[44])<<24|uint32(ptb[45])<<16|uint32(ptb[46])<<8|uint32(ptb[47]))
	require.True(t, client.Ready(), "IPv6 PTB above the minimum link MTU must keep the session alive")
	require.Zero(t, httpClient.HTTP3Verdict().BrokenUntil)
	require.Equal(t, []transportHTTP.TunnelTransport{transportHTTP.TunnelTransportHTTP3}, handler.transportSequence())
}

// TestH3CapsulePathCarriesTheBoundaryPacketWhenDatagramsAreNotNegotiated is the control that keeps
// the DATAGRAM geometry separate from the stream/capsule geometry: the same real H3 peer with
// EnableDatagrams=false gets the 1280-byte packet through HTTP/3 capsules, with no PTB and no
// carrier fallback.
func TestH3CapsulePathCarriesTheBoundaryPacketWhenDatagramsAreNotNegotiated(t *testing.T) {
	server := startGeometryDualServer(t, false)
	client, handler, httpClient := startGeometryClient(t, server.address, option.QUICOptions{
		InitialPacketSize:        1200,
		InitialPacketSizeCeiling: 1200,
		DisablePathMTUDiscovery:  true,
	})
	require.Equal(t, []transportHTTP.TunnelTransport{transportHTTP.TunnelTransportHTTP3}, handler.transportSequence())
	packet := buildBenchIPv4Packet(1280, 17,
		netip.MustParseAddr("10.1.0.2"), netip.MustParseAddr("192.168.77.10"))
	require.NoError(t, client.WritePacketBuffers(newBenchPacketBuffers(1, packet), false))
	require.Eventually(t, func() bool { return len(server.handler.delivered()) == 1 },
		5*time.Second, 10*time.Millisecond, "H3 capsules must carry the 1280-byte packet when DATAGRAM is absent")
	require.Equal(t, packet, server.handler.delivered()[0])
	require.Empty(t, handler.inboundPackets())
	require.True(t, client.Ready())
	require.Equal(t, int64(1), server.h3Request.Load())
	require.Zero(t, server.h2Request.Load())
	require.Zero(t, httpClient.HTTP3Verdict().BrokenUntil)
}

// TestDatagramTooLargeBelowMinimumLinkMTUIsTypedForTheCarrierFeedback pins the typed error that
// carries the geometry fact out of the session loop. The fake owned stream returns the real
// transport error type for a payload ceiling whose derived inner MTU (1200-1=1199) is below 1280.
// The session must not emit a PTB (it cannot advertise below the minimum link MTU), must release the
// packet exactly once, and must return a typed failure the carrier owner can recognise.
func TestDatagramTooLargeBelowMinimumLinkMTUIsTypedForTheCarrierFeedback(t *testing.T) {
	recorder := &ownedRecorder{failWith: &transportHTTP.DatagramTooLargeError{MaxPayloadSize: 1200}}
	current := ownedTestSession(t, recorder)
	handler := current.handler.(*ownedTestHandler)

	packet := newOwnedTestBuffer(buildBenchIPv4Packet(1280, 17,
		netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("93.184.216.34")))
	err := current.writePackets([]*buf.Buffer{packet})
	require.Error(t, err)
	var mtuFailure *datagramMTUFailure
	require.ErrorAs(t, err, &mtuFailure,
		"the fatal geometry failure must be a typed condition for the carrier owner, got %T: %v", err, err)
	require.Equal(t, 1200, mtuFailure.maxPayloadSize)
	require.Equal(t, 1199, mtuFailure.maxInnerMTU)
	require.Zero(t, handler.ptb, "an MTU below minimumLinkMTU is not advertised as a PTB")
	_, releases, ownedCalls := recorder.snapshot()
	require.Equal(t, 1, ownedCalls)
	require.Zero(t, releases, "the rejected owned datagram never transferred ownership; the session releases it")
}

// TestDatagramTooLargeAtMinimumLinkMTUStillSendsPTB is the adjacent boundary of the typed error:
// MaxPayloadSize 1281 means the inner budget after the Context ID is exactly 1280, so the same
// failure must be a PTB and writePackets must return nil.
func TestDatagramTooLargeAtMinimumLinkMTUStillSendsPTB(t *testing.T) {
	recorder := &ownedRecorder{failWith: &transportHTTP.DatagramTooLargeError{MaxPayloadSize: 1281}}
	current := ownedTestSession(t, recorder)
	handler := current.handler.(*ownedTestHandler)
	packet := newOwnedTestBuffer(buildBenchIPv4Packet(1280, 17,
		netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("93.184.216.34")))
	require.NoError(t, current.writePackets([]*buf.Buffer{packet}))
	require.Equal(t, 1, handler.ptb)
	require.False(t, current.ctx.Err() != nil, "the session must stay alive for a minimum-link-MTU PTB")
}

// TestRealH3DatagramCeilingAtOuter1200Is1162IncludingContextID measures the actual error ceiling on
// a real pinned quic-go connection instead of re-deriving it. With InitialPacketSize/Ceiling 1200,
// quic-go's conservative short-header payload estimate is 1200 - 37 = 1163 bytes. The HTTP/3 layer
// subtracts the 1-byte quarter-stream-ID prefix, leaving 1162 bytes for the HTTP datagram payload
// (Context ID + inner IP). 1162 is accepted, 1163 reports DatagramTooLargeError.MaxPayloadSize 1162,
// and after the 1-byte Context ID the largest inner IP packet is 1161, below minimumLinkMTU 1280.
func TestRealH3DatagramCeilingAtOuter1200Is1162IncludingContextID(t *testing.T) {
	server := startGeometryDualServer(t, true)
	host, portText, err := net.SplitHostPort(server.address)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	logger := log.NewNOPFactory().NewLogger("geometry-ceiling-client")
	httpClient, err := transportHTTP.NewClientWithTLS(context.Background(), logger, geometryDualDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3, HTTP3Options: option.QUICOptions{
			InitialPacketSize:        1200,
			InitialPacketSizeCeiling: 1200,
			DisablePathMTUDiscovery:  true,
		}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = httpClient.Close() })

	openCtx, cancelOpen := context.WithTimeout(context.Background(), 5*time.Second)
	tunnel, tunnelTransport, err := httpClient.OpenTunnelWithInfo(openCtx, "connect-ip", "/")
	cancelOpen()
	require.NoError(t, err)
	require.Equal(t, transportHTTP.TunnelTransportHTTP3, tunnelTransport)
	stream, isStream := tunnel.(transportHTTP.DatagramStream)
	require.True(t, isStream)
	require.True(t, stream.DatagramsEnabled())
	defer stream.Close()

	require.NoError(t, stream.SendDatagram(make([]byte, 1162)),
		"1162 bytes of HTTP datagram payload (Context ID + inner IP) must fit the 1200-byte outer packet")
	err = stream.SendDatagram(make([]byte, 1163))
	var tooLarge *transportHTTP.DatagramTooLargeError
	require.ErrorAs(t, err, &tooLarge)
	require.Equal(t, 1162, tooLarge.MaxPayloadSize,
		"the real transport error reports the budget after the quarter-stream-ID prefix: 1163-1")
	require.Equal(t, 1161, tooLarge.MaxPayloadSize-1,
		"after the one-byte Context ID the largest inner IP packet is 1161, below the 1280 minimum link MTU")
}
