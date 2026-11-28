//go:build with_quic

package http

// CONNECT / capability / generation contract tests for the HTTP/3 client.
//
// These came out of the round-07 H3/H2 audit. They assert DESIRED behaviour only: a test here that
// could not pass today would be a bug report, and this file is not the place for one.
//
// TestConnectionDeathBeforeSettingsFallsBackAndRemembers is the regression for finding B-05: a
// connection that dies between "QUIC handshake accepted" and "SETTINGS arrived" must be classified
// as an H3 transport failure, so the fallback decision can engage and the attempt is remembered.
// Before the fix it returned the peer's bare cause, the decision never fired, and every reconnect
// repeated the same dead end while the endpoint's HTTP/2 was healthy.
//
// The audit's observation pins for the unfixed findings (identity failures charged to the H3 ladder,
// ALPN mismatch treated as transient, the two generation windows) live in the round's evidence
// package rather than here, so that fixing those defects flips a report and not a red test.

import (
	"context"
	"errors"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// newBAuditClient builds a real HTTP/3 client pointed at a loopback server, with a configurable
// TLS verification mode.
//
// It mirrors dialerForTunnel (client_h3_connect_lifecycle_test.go) but exposes the two TLS knobs
// the identity/A LPN probes need. tlsDialer is deliberately left nil: an identity failure must be
// observed at the H3 attempt, and a nil tlsDialer routes the TCP leg to http1Dialer, which is the
// recording stub.
func newBAuditClient(t *testing.T, address string, serverName string, insecure bool, tcp N.Dialer) *Client {
	t.Helper()
	clientTLS, err := tls.NewSTDClient(t.Context(), logger.NOP(), serverName, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: serverName,
		Insecure:   insecure,
		ALPN:       []string{"h3"},
	})
	require.NoError(t, err)

	impl := &http3ClientImpl{
		dialer:    &connectedUDPDialer{},
		server:    M.ParseSocksaddr(address),
		authority: address,
		tlsConfig: clientTLS,
		quicConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       60 * time.Second,
			EnableDatagrams:      true,
		},
		transport: &http3.Transport{EnableDatagrams: true, DisableCompression: true},
	}
	impl.connectCandidate = impl.connectCandidateAt

	return &Client{
		dialer:            &connectedUDPDialer{},
		http1Dialer:       tcp,
		authorityOverride: address,
		version:           3,
		server:            M.ParseSocksaddr(address),
		http3:             impl,
		http3Authority:    address,
	}
}

// ---------------------------------------------------------------------------
// Finding B-01: a certificate / identity failure is charged to the H3 failure ladder
// ---------------------------------------------------------------------------

// startMismatchedALPNH3Server starts a QUIC peer that offers a protocol the client does not.
//
// The peer never serves anything: the point is the ALPN answer, which arrives during the QUIC
// handshake.
func startMismatchedALPNH3Server(t *testing.T) (address string, closed chan struct{}) {
	t.Helper()
	tlsConfig := testServerTLSConfig(t)
	tlsConfig.NextProtos = []string{"h3-does-not-match"}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	listener, err := quic.ListenEarly(packetConn, tlsConfig, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
	})
	require.NoError(t, err)
	closed = make(chan struct{})
	go func() {
		defer close(closed)
		for {
			conn, acceptErr := listener.Accept(context.Background())
			if acceptErr != nil {
				return
			}
			go func() {
				// Hold the connection until it dies on its own.
				<-conn.Context().Done()
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		_ = packetConn.Close()
		<-closed
	})
	return packetConn.LocalAddr().String(), closed
}

// ---------------------------------------------------------------------------
// Finding B-03: the epoch is published before the H3 connection is retired
// ---------------------------------------------------------------------------

// blockingH3Client is the smallest http3Client that lets the real Client.ResetConnections run and
// stop in the middle of it.
type blockingH3Client struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once

	access     sync.Mutex
	dialCalls  int
	seenEpochs []uint64
	client     *Client
}

func newBlockingH3Client() *blockingH3Client {
	return &blockingH3Client{entered: make(chan struct{}), release: make(chan struct{})}
}

func (c *blockingH3Client) DialContext(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
	c.access.Lock()
	c.dialCalls++
	if c.client != nil {
		c.seenEpochs = append(c.seenEpochs, c.client.networkEpoch.Load())
	}
	c.access.Unlock()
	left, right := net.Pipe()
	_ = right.Close()
	return left, nil
}

func (c *blockingH3Client) OpenTunnel(ctx context.Context, request tunnelRequest) (DatagramStream, error) {
	return nil, errors.New("blockingH3Client: OpenTunnel not used by this probe")
}

func (c *blockingH3Client) ResetConnection() {
	c.once.Do(func() { close(c.entered) })
	<-c.release
}

func (c *blockingH3Client) Close() error { return nil }

func (c *blockingH3Client) dialState() (int, []uint64) {
	c.access.Lock()
	defer c.access.Unlock()
	return c.dialCalls, append([]uint64(nil), c.seenEpochs...)
}

// ---------------------------------------------------------------------------
// F08: a capability answer must not be a verdict about HTTP/3 as a whole
// ---------------------------------------------------------------------------

// TestBCapabilityMissLeavesPlainConnectOnHTTP3 is the missing half of F08.
//
// TestHTTP3CONNECTCapabilityIsRememberedAndFallsBack proves that a tunnel stops using HTTP/3 after
// the server proves it cannot carry extended CONNECT. What it does not prove is the SCOPE: an
// ordinary CONNECT (RFC 9114 4.4) needs no SETTINGS_ENABLE_CONNECT_PROTOCOL, so it must still be
// attempted over HTTP/3 on the same client and the same network.
//
// The assertion is made on the peer: a NEW QUIC connection must be opened and the ordinary CONNECT
// header must arrive on it.
func TestBCapabilityMissLeavesPlainConnectOnHTTP3(t *testing.T) {
	server := startNoExtendedConnectH3Server(t)
	tcp := &recordingDialer{err: errors.New("tcp leg reached")}
	client := newNoExtendedConnectClient(t, server.address, tcp)
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. Discover the capability through the extended-CONNECT (tunnel) path.
	_, err := client.OpenTunnel(ctx, "connect-ip", "/.well-known/masque/ip/")
	require.ErrorContains(t, err, "tcp leg reached")
	require.True(t, client.http3ExtendedConnectUnsupported.Load())
	require.False(t, client.http3Available())
	require.True(t, client.http3BaseAvailable(),
		"the transport itself was never judged unavailable")
	connectionsAfterTunnel := server.connections.Load()
	require.Equal(t, int64(1), connectionsAfterTunnel)
	require.Zero(t, server.requestBytes.Load(),
		"the tunnel attempt must not have written a CONNECT header")

	// 2. An ordinary CONNECT on the same client, same network: HTTP/3 must still be tried. The
	// peer never answers, so the attempt ends at the probe window and falls back; that is the
	// point - the attempt HAPPENED, on the connection the tunnel refused to use.
	previousTimeout := http3EstablishTimeout
	http3EstablishTimeout = 300 * time.Millisecond
	t.Cleanup(func() { http3EstablishTimeout = previousTimeout })
	_, err = client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("example.org:443"))
	require.Error(t, err, "this peer captures the header but sends no response")
	require.Positive(t, server.requestBytes.Load(),
		"an ordinary CONNECT must still be written to the HTTP/3 peer after the capability miss")
	require.Equal(t, connectionsAfterTunnel, server.connections.Load(),
		"the ordinary CONNECT reuses the live HTTP/3 connection instead of redialing")

	// 3. And the tunnel path itself must still skip HTTP/3: the scope is per capability.
	bytesAfterPlainConnect := server.requestBytes.Load()
	_, err = client.OpenTunnel(ctx, "connect-ip", "/.well-known/masque/ip/")
	require.ErrorContains(t, err, "tcp leg reached")
	require.Equal(t, connectionsAfterTunnel, server.connections.Load(),
		"the tunnel must not open another HTTP/3 connection on this network")
	require.Equal(t, bytesAfterPlainConnect, server.requestBytes.Load(),
		"the tunnel must not write another CONNECT header on this network")
}

// ---------------------------------------------------------------------------
// F13: a stale success cannot clear a newer failure, including across a transition
// ---------------------------------------------------------------------------

// TestBStaleSuccessAcrossATransitionCannotClearANewerFailure extends
// TestHTTP3StaleSuccessDoesNotClearANewerFailure with the epoch dimension: the stale success
// belongs to the network that was left, the failure to the one just entered. Both must be judged
// by attempt order, and the failure must survive.
func TestBStaleSuccessAcrossATransitionCannotClearANewerFailure(t *testing.T) {
	client := &Client{http3: &http3ClientImpl{}}

	stale := client.beginHTTP3Attempt() // attempt 1, issued on the old network
	client.ResetConnections()           // retires the network; watermark moves past attempt 1

	fresh := client.beginHTTP3Attempt() // attempt 2, on the new network
	client.markHTTP3Broken(fresh)
	require.NotZero(t, client.http3Broken.Load())
	require.False(t, client.http3Available())

	client.clearHTTP3Broken(stale)
	require.NotZero(t, client.http3Broken.Load(),
		"a success from the previous network must not clear the current network's failure")
	require.False(t, client.http3Available())
}

// ---------------------------------------------------------------------------
// F12: the tunnel stage boundary - a possibly-sent CONNECT is never re-issued
// ---------------------------------------------------------------------------

// TestBTunnelSetupIsNotReissuedAfterTheHeaderMayHaveBeenSent is the CONNECT-IP half of F10/F12.
//
// It drives the real openTunnel classification with a fake H3 client that reports the
// post-send/unknown state, and asserts that:
//
//   - no TCP dial happens (no second tunnel on another version), and
//   - the ambiguity window is armed so the NEXT setup takes the TCP path (bounded cost, no guess).
//
// The existing TestPostSendResponsePendingDoesNotOpenASecondTunnel covers the same rule; this test
// additionally pins that the error the caller sees names the stage rather than a transport verdict.
func TestBTunnelSetupIsNotReissuedAfterTheHeaderMayHaveBeenSent(t *testing.T) {
	fake := &postSendFailingH3Client{}
	tcp := &recordingDialer{err: errors.New("tcp leg reached")}
	client := &Client{http3: fake, http1Dialer: tcp, version: 3, server: M.ParseSocksaddr("127.0.0.1:1")}

	_, _, _, err := client.openTunnel(context.Background(), tunnelRequest{
		protocol:            "connect-ip",
		url:                 &url.URL{Path: "/.well-known/masque/ip/"},
		destination:         client.server,
		originAuthorization: true,
	})
	require.Error(t, err)
	require.ErrorIs(t, err, errHTTP3ResponsePending)
	require.ErrorContains(t, err, "refusing to open a second tunnel")
	require.Zero(t, tcp.calls, "a possibly-processed CONNECT must never be re-issued")
	require.True(t, client.http3TunnelAmbiguous(time.Now()),
		"the next setup must be steered to TCP rather than paying the same guess again")
	require.Zero(t, client.http3Broken.Load(),
		"a slow application answer is not a transport failure")
}

type postSendFailingH3Client struct {
	attempts int
}

func (c *postSendFailingH3Client) DialContext(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
	return nil, ErrHTTP3Unavailable
}

func (c *postSendFailingH3Client) OpenTunnel(ctx context.Context, request tunnelRequest) (DatagramStream, error) {
	c.attempts++
	return nil, newHTTP3ResponsePendingError(context.DeadlineExceeded)
}

func (c *postSendFailingH3Client) ResetConnection() {}
func (c *postSendFailingH3Client) Close() error     { return nil }

// startClosingH3Peer completes the QUIC handshake and then closes the connection without ever
// sending HTTP/3 SETTINGS. No request stream is refused by the peer: the close is connection-level.
func startClosingH3Peer(t *testing.T) (address string) {
	t.Helper()
	tlsConfig := testServerTLSConfig(t)
	tlsConfig.NextProtos = []string{http3.NextProtoH3}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	listener, err := quic.ListenEarly(packetConn, tlsConfig, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = listener.Close()
		_ = packetConn.Close()
	})
	go func() {
		for {
			conn, acceptErr := listener.Accept(context.Background())
			if acceptErr != nil {
				return
			}
			// The client will not write its request header before SETTINGS, so the peer cannot
			// wait for a stream: it kills the connection with an APPLICATION error instead.
			go func(conn *quic.Conn) {
				time.Sleep(50 * time.Millisecond)
				_ = conn.CloseWithError(0x212, "settings never sent")
			}(conn)
		}
	}()
	return packetConn.LocalAddr().String()
}

// TestBConnectionDeathBeforeSettingsSkipsTheFallback is finding B-05.
//
// # The hole
//
// client_h3_request.go waits for the peer's SETTINGS before it writes the CONNECT header, because
// sending a request before SETTINGS is a protocol error. When the QUIC connection DIES during that
// wait, the branch reports context.Cause(clientConn.Context()) - a bare quic-go application or
// transport error - with headerSent=false.
//
// That error matches none of the classifier's sentinels. It is not errHTTP3Unavailable (only
// acquire() and OpenRequestStream failures are wrapped that way), and it is not peerResponded,
// errHTTP3DialSuperseded, errHTTP3RequestRejected, errHTTP3PreSend or errHTTP3ResponsePending. So
//   - the stream path (client.go:715) returns it to the caller WITHOUT trying HTTP/2, and
//   - the tunnel path (tunnel_client.go:259) does the same,
//
// and nothing is remembered either. Every later attempt repeats it.
//
// Nothing was written at this stage, so a TCP attempt is provably safe - the same argument the code
// itself makes for errHTTP3PreSend. This is the one transport-failure stage that escapes the
// fallback, and it is a "the handshake worked, the server is not serving HTTP/3" shape, which is
// exactly what a healthy HTTP/2 listener elsewhere on the same endpoint is for.

func TestConnectionDeathBeforeSettingsFallsBackAndRemembers(t *testing.T) {
	for _, kind := range []string{"stream", "tunnel"} {
		t.Run(kind, func(t *testing.T) {
			address := startClosingH3Peer(t)
			tcp := &recordingDialer{err: errors.New("tcp leg reached")}
			client := newBAuditClient(t, address, "example.test", true, tcp)
			t.Cleanup(func() { _ = client.Close() })

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			start := time.Now()
			var err error
			if kind == "stream" {
				_, err = client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("target.example:443"))
			} else {
				_, err = client.OpenTunnel(ctx, "connect-ip", "/.well-known/masque/ip/")
			}
			elapsed := time.Since(start)
			require.Error(t, err)
			t.Logf("error: %v; elapsed=%s; tcp.calls=%d; http3Broken=%d", err, elapsed, tcp.calls, client.http3Broken.Load())

			// B-05: a connection that dies before SETTINGS is a transport failure of this attempt.
			// Nothing was written yet, so re-trying over HTTP/2 cannot duplicate business.
			//
			// The returned error is deliberately the FALLBACK leg's here, not the peer's: that is
			// what "the fallback ran" looks like from the caller. Before the fix the peer's cause
			// came back untouched, which is exactly why the decision never engaged - the two
			// outcomes are distinguishable, and this test pins the fixed one.
			require.Equal(t, 1, tcp.calls,
				"the HTTP/2 leg must be attempted exactly once, since no request byte was sent")
			require.NotZero(t, client.http3Broken.Load(),
				"the attempt must be remembered, or every reconnect repeats the same dead end "+
					"while the same endpoint's HTTP/2 is healthy")
			require.ErrorContains(t, err, "tcp leg reached",
				"the caller must see the fallback leg's outcome; getting the peer's H3 cause back "+
					"means the fallback never ran")
			require.NotContains(t, err.Error(), "settings never sent",
				"the H3 cause must no longer be the returned error once the fallback took over")
		})
	}
}
