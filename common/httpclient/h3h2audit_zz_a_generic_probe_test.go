//go:build with_quic

package httpclient

// A-line probe: generic HTTP H3/H2 wiring, cold/hot race and time budget.
//
// These are NOT product tests. They are the reproduction harness for the
// "H3/H2 回退、恢复与连接生命周期" audit (A line: generic HTTP + external
// comparison). Everything here enters through production constructors
// (newTransport / newHTTP3DialFunc / newHTTP2FallbackTransport) and talks to a
// real dual-protocol server: TLS+HTTP/2 on TCP and HTTP/3 on UDP bound to the
// SAME 127.0.0.1:port (TCP and UDP are separate port namespaces, so one
// authority can serve both).
//
// The only injection is (a) a UDP black hole, which is a real socket that reads
// and discards, and (b) in the F04 probe, a delay in front of the REAL
// production H3 dial to stand for a path whose QUIC handshake takes longer than
// the H2 race delay. No product code is modified.

import (
	"context"
	stdTLS "crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

type aDualServer struct {
	address string
	tcp     *httptest.Server
	udp     net.PacketConn
	h3      *http3.Server

	h2Requests atomic.Int64
	h3Requests atomic.Int64
	// udpDatagrams counts datagrams the BLACK HOLE socket received: evidence
	// that the client really did try UDP and that nothing ever answered.
	udpDatagrams atomic.Int64

	mu       sync.Mutex
	h2Protos []string
}

func (s *aDualServer) h2protoSnapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.h2Protos...)
}

// startADualServer binds TCP and UDP to the same loopback port. With
// blackholeUDP the UDP side is a socket that reads and discards, which is the
// real shape of "UDP is blocked by the network": the packets leave, nothing
// answers, no ICMP is delivered to the process.
func startADualServer(t *testing.T, blackholeUDP bool) *aDualServer {
	t.Helper()
	var (
		listener net.Listener
		port     int
	)
	for attempt := 0; attempt < 20; attempt++ {
		candidate, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		candidatePort := candidate.Addr().(*net.TCPAddr).Port
		packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: candidatePort})
		if err != nil {
			_ = candidate.Close()
			continue
		}
		listener, port = candidate, candidatePort
		server := &aDualServer{udp: packetConn}
		server.address = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		qtls.SetDesiredBufferSizes(packetConn)
		if blackholeUDP {
			go func() {
				buffer := make([]byte, 4096)
				for {
					if _, _, readErr := packetConn.ReadFromUDP(buffer); readErr != nil {
						return
					}
					server.udpDatagrams.Add(1)
				}
			}()
		} else {
			h3Server := &http3.Server{
				Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					server.h3Requests.Add(1)
					writer.Header().Set("X-Proto", "h3")
					_, _ = io.WriteString(writer, "h3:"+request.Header.Get("X-Nonce"))
				}),
				TLSConfig: &stdTLS.Config{
					Certificates: []stdTLS.Certificate{aCertificate(t)},
					NextProtos:   []string{http3.NextProtoH3},
				},
				QUICConfig: &quic.Config{HandshakeIdleTimeout: 5 * time.Second},
			}
			server.h3 = h3Server
			go func() { _ = h3Server.Serve(packetConn) }()
		}
		httpServer := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			server.h2Requests.Add(1)
			server.mu.Lock()
			server.h2Protos = append(server.h2Protos, request.Proto)
			server.mu.Unlock()
			writer.Header().Set("X-Proto", request.Proto)
			_, _ = io.WriteString(writer, "h2:"+request.Header.Get("X-Nonce"))
		}))
		httpServer.EnableHTTP2 = true
		httpServer.Listener = listener
		httpServer.StartTLS()
		server.tcp = httpServer
		t.Cleanup(func() {
			httpServer.Close()
			if server.h3 != nil {
				_ = server.h3.Close()
			}
			_ = packetConn.Close()
		})
		return server
	}
	t.Fatal("could not bind TCP and UDP to the same loopback port")
	return nil
}

func aCertificate(t *testing.T) stdTLS.Certificate {
	t.Helper()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.StartTLS()
	certificate := server.TLS.Certificates[0]
	server.Close()
	return certificate
}

func aTLSConfig(t *testing.T, address string) tls.Config {
	t.Helper()
	baseTLSConfig, err := tls.NewClient(context.Background(), logger.NOP(), address, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "127.0.0.1",
		Insecure:   true,
	})
	require.NoError(t, err)
	return baseTLSConfig
}

func aProductionTransport(t *testing.T, address string, fallbackDelay time.Duration) *ManagedTransport {
	t.Helper()
	options := option.HTTPClientOptions{
		Version: 3,
		DialerOptions: option.DialerOptions{
			AbstractDialerOptions: option.AbstractDialerOptions{
				FallbackDelay: badoption.Duration(fallbackDelay),
			},
		},
	}
	options.OutboundTLSOptionsContainer.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "127.0.0.1",
		Insecure:   true,
	}
	transport, err := NewTransport(context.Background(), logger.NOP(), "", options)
	require.NoError(t, err)
	t.Cleanup(func() { _ = transport.close() })
	return transport
}

// F01: UDP and TCP both healthy, cold pool. The request must be served by
// HTTP/3, and neither server may see the request on the other protocol.
func TestA_F01_ColdH3IsUsedWhenBothPathsWork(t *testing.T) {
	server := startADualServer(t, false)
	transport := aProductionTransport(t, server.address, 300*time.Millisecond)

	request, err := http.NewRequest(http.MethodGet, "https://"+server.address+"/f01", nil)
	require.NoError(t, err)
	request.Header.Set("X-Nonce", "f01")

	start := time.Now()
	response, err := transport.RoundTrip(request)
	elapsed := time.Since(start)
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	require.Equal(t, "HTTP/3.0", response.Proto, "a healthy UDP path must be used")
	require.Equal(t, "h3:f01", string(body))
	require.EqualValues(t, 1, server.h3Requests.Load())
	require.Zero(t, server.h2Requests.Load(), "HTTP/2 must not have been used for this request")
	require.Less(t, elapsed, 2*time.Second)
	t.Logf("F01 proto=%s elapsed=%s h3req=%d h2req=%d", response.Proto, elapsed, server.h3Requests.Load(), server.h2Requests.Load())
}

// F02: UDP black-holed, TCP healthy, through the production factory at the
// product's own 3 s establishment budget.
//
// Two request classes are measured on purpose. A replayable GET is raced, so
// HTTP/2 starts at fallbackDelay and wins. A POST with no GetBody is NOT
// replayable and takes the serial path: HTTP/3 first, HTTP/2 only after the
// HTTP/3 attempt has been abandoned. The second number is the interesting one
// for the time budget ("总 deadline 比建立预算短时").
func TestA_F02_BlackholedUDPFallsBackToH2(t *testing.T) {
	server := startADualServer(t, true)

	// Each class gets its own transport so a leftover cancelled pool entry from
	// the other class cannot decide its result (that interaction is F05).
	postTransport := aProductionTransport(t, server.address, 300*time.Millisecond)
	postRequest, err := http.NewRequest(http.MethodPost, "https://"+server.address+"/f02-post", strings.NewReader("payload"))
	require.NoError(t, err)
	postRequest.Header.Set("Content-Type", "text/plain")
	postRequest.Header.Set("X-Nonce", "post")
	start := time.Now()
	postResponse, postErr := postTransport.RoundTrip(postRequest)
	postElapsed := time.Since(start)
	require.NoError(t, postErr, "a non-replayable POST must still reach HTTP/2 exactly once")
	_, _ = io.ReadAll(postResponse.Body)
	_ = postResponse.Body.Close()
	require.Equal(t, "HTTP/2.0", postResponse.Proto)

	getTransport := aProductionTransport(t, server.address, 300*time.Millisecond)
	getRequest, err := http.NewRequest(http.MethodGet, "https://"+server.address+"/f02-get", nil)
	require.NoError(t, err)
	getRequest.Header.Set("X-Nonce", "get")
	start = time.Now()
	getResponse, err := getTransport.RoundTrip(getRequest)
	getElapsed := time.Since(start)
	require.NoError(t, err, "a replayable GET must fall back to HTTP/2")
	_, _ = io.ReadAll(getResponse.Body)
	_ = getResponse.Body.Close()
	require.Equal(t, "HTTP/2.0", getResponse.Proto)
	require.Equal(t, []string{"HTTP/2.0", "HTTP/2.0"}, server.h2protoSnapshot(), "the fallback must have negotiated h2, not h1")

	require.EqualValues(t, 2, server.h2Requests.Load(), "each business request must be executed exactly once")
	// The UDP side is a socket that only reads: it proves the client tried UDP
	// (datagrams arrived) and that nothing ever answered. There is no H3 server
	// on this port by construction.
	require.Greater(t, server.udpDatagrams.Load(), int64(0),
		"the client must actually have tried the black-holed UDP path")
	t.Logf("F02 POST(split-first) elapsed=%s GET(raced) elapsed=%s h2req=%d udp-datagrams-into-blackhole=%d",
		postElapsed, getElapsed, server.h2Requests.Load(), server.udpDatagrams.Load())
	require.Less(t, getElapsed, time.Second, "a raced GET pays the fallback delay, not the H3 budget")
	// The serial POST pays the package's own establishment budget (3 s by
	// default). Recorded, not asserted as a product requirement.
	require.Greater(t, postElapsed, 2*time.Second, "a non-replayable request waits out the H3 budget before HTTP/2")
	require.Less(t, postElapsed, 5*time.Second)
}

// F04: HTTP/2 is HOT and HTTP/3 is COLD and slower than the race delay. Every
// request starts a fresh HTTP/3 attempt, the hot HTTP/2 leg wins at
// fallbackDelay, and the race cancels the H3 leg. Measured: the H3 handshake
// never even starts, the broken ladder stays empty (so nothing suppresses the
// next attempt), and every request pays the fallback delay again.
//
// Then the same transport is given a fast path: the H3 leg wins immediately, so
// the starvation is a budget/race property, not a permanent lock.
func TestA_F04_HotH2AlwaysCancelsColdSlowH3(t *testing.T) {
	server := startADualServer(t, false)
	baseTLSConfig := aTLSConfig(t, server.address)
	realDial := newHTTP3DialFunc(N.SystemDialer, baseTLSConfig, 0, nil)

	var (
		dialEntries    atomic.Int64
		dialStarted    atomic.Int64
		handshakeEnded atomic.Int64
		delay          atomic.Int64 // nanoseconds
	)
	delay.Store(int64(400 * time.Millisecond))
	delayedDial := func(ctx context.Context, address string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
		dialEntries.Add(1)
		wait := time.Duration(delay.Load())
		if wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				// The race cancelled this leg before the handshake could even
				// begin. This is the measured starvation edge.
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		dialStarted.Add(1)
		conn, err := realDial(ctx, address, tlsConfig, quicConfig)
		handshakeEnded.Add(1)
		return conn, err
	}

	h2Fallback, err := newHTTP2FallbackTransport(N.SystemDialer, baseTLSConfig, option.HTTP2Options{})
	require.NoError(t, err)
	transport := &http3FallbackTransport{
		h3Transport: &http3.Transport{
			TLSClientConfig: &stdTLS.Config{InsecureSkipVerify: true},
			QUICConfig:      &quic.Config{HandshakeIdleTimeout: 2 * time.Second},
			Dial:            delayedDial,
		},
		h2Fallback:    h2Fallback,
		fallbackDelay: 100 * time.Millisecond,
		broken:        make(map[string]http3BrokenEntry),
	}
	t.Cleanup(func() { _ = transport.Close() })

	do := func(nonce string) (string, time.Duration) {
		request, requestErr := http.NewRequest(http.MethodGet, "https://"+server.address+"/f04", nil)
		require.NoError(t, requestErr)
		request.Header.Set("X-Nonce", nonce)
		start := time.Now()
		response, roundTripErr := transport.RoundTrip(request)
		elapsed := time.Since(start)
		require.NoError(t, roundTripErr)
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		return response.Proto, elapsed
	}

	// Request 1 also warms the HTTP/2 pool: from request 2 on, HTTP/2 is hot.
	var elapsedList []time.Duration
	total := time.Duration(0)
	for index := 0; index < 4; index++ {
		proto, elapsed := do(fmt.Sprintf("f04-%d", index))
		require.Equal(t, "HTTP/2.0", proto, "hot HTTP/2 wins while H3 needs longer than the race delay")
		elapsedList = append(elapsedList, elapsed)
		total += elapsed
	}

	authority := server.address
	require.False(t, transport.h3Broken(authority), "a race-cancelled H3 leg must not arm the broken ladder")
	transport.verdictAccess.Lock()
	brokenEntries := len(transport.broken)
	transport.verdictAccess.Unlock()
	require.Zero(t, brokenEntries, "nothing was recorded, so nothing suppresses the next attempt")
	// Measured shape, not a requirement: a request that creates the dial pays
	// the race delay, and the NEXT request consumes the cancelled entry the
	// previous one left behind, so it never starts a dial of its own. The
	// authority therefore gets an H3 opportunity on every OTHER request at
	// most, and none of those opportunities can finish inside the delay.
	require.Less(t, dialEntries.Load(), int64(4), "the cancelled pool entry absorbs alternate requests")
	require.GreaterOrEqual(t, dialEntries.Load(), int64(1))
	require.Zero(t, handshakeEnded.Load(), "not one attempt reached a completed QUIC handshake")
	t.Logf("F04 entries=%d started=%d ended=%d h3req=%d h2req=%d total=%s latencies=%v",
		dialEntries.Load(), dialStarted.Load(), handshakeEnded.Load(),
		server.h3Requests.Load(), server.h2Requests.Load(), total, elapsedList)
	require.Greater(t, total, 80*time.Millisecond, "at least one request paid the race delay")
	for _, elapsed := range elapsedList {
		require.Less(t, elapsed, 300*time.Millisecond, "no request waits for the slow H3 handshake")
	}

	// Control: with a fast H3 path the very same transport recovers HTTP/3 on
	// a later real request, without a reset, a restart or a pool flush. It may
	// take more than one request because a stale cancelled entry can absorb the
	// first one.
	delay.Store(0)
	recovered := false
	for attempt := 0; attempt < 4 && !recovered; attempt++ {
		proto, elapsed := do(fmt.Sprintf("f04-recovered-%d", attempt))
		t.Logf("F04 control attempt=%d proto=%s elapsed=%s", attempt, proto, elapsed)
		recovered = proto == "HTTP/3.0"
	}
	require.True(t, recovered, "the recovery opportunity is a function of the race budget, not a lock")
	require.GreaterOrEqual(t, server.h3Requests.Load(), int64(1))
	t.Logf("F04 control recovered h3req=%d", server.h3Requests.Load())
}

// F04b: quantify the per-request cost of a slow-but-not-failing H3 path against
// an already-hot HTTP/2 connection, plus the number of QUIC dials a burst
// produces. This is the "attempts are bounded?" half of F04: they are bounded
// per request, but unbounded over requests.
func TestA_F04b_ColdSlowH3CostsTheFallbackDelayPerRequest(t *testing.T) {
	server := startADualServer(t, false)
	baseTLSConfig := aTLSConfig(t, server.address)
	realDial := newHTTP3DialFunc(N.SystemDialer, baseTLSConfig, 0, nil)
	var dialEntries atomic.Int64
	slowDial := func(ctx context.Context, address string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
		dialEntries.Add(1)
		timer := time.NewTimer(400 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
		return realDial(ctx, address, tlsConfig, quicConfig)
	}
	h2Fallback, err := newHTTP2FallbackTransport(N.SystemDialer, baseTLSConfig, option.HTTP2Options{})
	require.NoError(t, err)
	transport := &http3FallbackTransport{
		h3Transport: &http3.Transport{
			TLSClientConfig: &stdTLS.Config{InsecureSkipVerify: true},
			QUICConfig:      &quic.Config{HandshakeIdleTimeout: 2 * time.Second},
			Dial:            slowDial,
		},
		h2Fallback:    h2Fallback,
		fallbackDelay: 100 * time.Millisecond,
		broken:        make(map[string]http3BrokenEntry),
	}
	t.Cleanup(func() { _ = transport.Close() })

	const requests = 8
	start := time.Now()
	for index := 0; index < requests; index++ {
		request, requestErr := http.NewRequest(http.MethodGet, "https://"+server.address+"/f04b", nil)
		require.NoError(t, requestErr)
		response, roundTripErr := transport.RoundTrip(request)
		require.NoError(t, roundTripErr)
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		require.Equal(t, "HTTP/2.0", response.Proto)
	}
	total := time.Since(start)
	perRequest := total / requests
	t.Logf("F04b requests=%d total=%s per-request=%s quic-dial-attempts=%d h2req=%d",
		requests, total, perRequest, dialEntries.Load(), server.h2Requests.Load())
	require.Less(t, dialEntries.Load(), int64(requests), "a cancelled entry absorbs the next request's attempt")
	require.Greater(t, dialEntries.Load(), int64(0))
	require.Greater(t, perRequest, 20*time.Millisecond, "the race delay is paid again and again")
}
