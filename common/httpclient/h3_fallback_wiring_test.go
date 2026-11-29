//go:build with_quic

package httpclient

// A-line probes for the generic HTTP fallback transport (round-07 audit).
//
// Both assert DESIRED behaviour: with both paths working the transport really uses HTTP/3 (F01),
// and a UDP path that swallows QUIC falls back to HTTP/2 (F02). The audit's other two probes - the
// hot-HTTP/2 cancellation of a cold slow HTTP/3 (F04) and the per-request fallbackDelay it costs
// (F04b) - pin defects this round did NOT fix, so they live in the round's evidence package: a test
// that goes red when someone fixes a defect is a trap, not a guard.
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
	qtls "github.com/sagernet/sing-quic"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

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
	// The UDP bind on a freshly chosen TCP port competes with every UDP socket another test left
	// behind (a QUIC listener closes asynchronously), so a single miss is not evidence of anything.
	// The retry window is generous and every miss is KEPT, because the previous version discarded
	// the bind error and reported only "could not bind", which made a transient miss and a real
	// exhaustion indistinguishable (round-07 review R2-02).
	var bindFailures []string
	for attempt := 0; attempt < 200; attempt++ {
		candidate, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		candidatePort := candidate.Addr().(*net.TCPAddr).Port
		packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: candidatePort})
		if err != nil {
			bindFailures = append(bindFailures, fmt.Sprintf("attempt %d: udp 127.0.0.1:%d: %v", attempt, candidatePort, err))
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
	t.Fatalf("could not bind TCP and UDP to the same loopback port after %d attempts; the last %d bind errors were:\n%s",
		len(bindFailures), min(5, len(bindFailures)), strings.Join(bindFailures[max(0, len(bindFailures)-5):], "\n"))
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
