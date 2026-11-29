//go:build with_quic

package httpclient

// A-03: with the HTTP/3 verdict live - so every business request is being served by HTTP/2 - the
// authority must still get a BOUNDED opportunity to prove HTTP/3 works again, and the recovery must
// actually carry business. A probe the CALLER cancels proves nothing and must leave the verdict
// exactly as it found it.
//
// # How the state is entered without a helper
//
// The verdict is armed by a real protocol failure, not by calling markH3Broken: the UDP side of the
// test server offers only the "h2" ALPN, so the client's "h3" handshake is refused with a real ALPN
// error (0x178). That is a transport-level failure and NOT an identity verdict (h3_identity.go), so
// it is exactly the shape that arms the ladder - and it is the same shape the round-02 review
// listed ("ALPN 120 is not in the identity set, so a path that allows fallback can still write
// broken").
//
// # Why a relay
//
// Recovery has to be observable on the SAME transport and the same authority. The UDP side is
// therefore a small relay in front of two backends: one that refuses the ALPN, and one that serves
// HTTP/3. Switching the route is the network coming back; the client is not rebuilt, restarted or
// re-dialled, and the only thing that changes is where its datagrams end up.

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
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

type aRelayServer struct {
	address string
	tcp     *httptest.Server
	front   *net.UDPConn
	uplink  *net.UDPConn
	alpn    *net.UDPConn
	healthy *net.UDPConn
	h3      *http3.Server

	h2Requests   atomic.Int64
	h3Requests   atomic.Int64
	udpDatagrams atomic.Int64
	// h3DelayNS delays the HEALTHY backend's response, which is how "a real HTTP/3 that is slower
	// than hot HTTP/2 but well inside the probe budget" is expressed without touching the client.
	h3DelayNS atomic.Int64

	mu          sync.Mutex
	target      *net.UDPAddr
	clientAddr  *net.UDPAddr
	clientPorts map[string]struct{}
}

// routeTo sends every datagram the client produces to target, or drops it when target is nil.
func (s *aRelayServer) routeTo(target *net.UDPAddr) {
	s.mu.Lock()
	s.target = target
	s.mu.Unlock()
}

func (s *aRelayServer) routeToALPNMismatch() { s.routeTo(s.alpn.LocalAddr().(*net.UDPAddr)) }

func (s *aRelayServer) routeToHealthy() { s.routeTo(s.healthy.LocalAddr().(*net.UDPAddr)) }

func (s *aRelayServer) blackholeUDP() { s.routeTo(nil) }

// distinctClientPorts is how many separate UDP sockets the client has sent from. The production
// dialer opens one socket per QUIC dial, so this is the number of HTTP/3 attempts the client made -
// the quantity A-03 bounds.
func (s *aRelayServer) distinctClientPorts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clientPorts)
}

func startARelayServer(t *testing.T) *aRelayServer {
	t.Helper()
	var (
		listener net.Listener
		port     int
		front    *net.UDPConn
	)
	for attempt := 0; attempt < 20; attempt++ {
		candidate, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		candidatePort := candidate.Addr().(*net.TCPAddr).Port
		frontConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: candidatePort})
		if err != nil {
			_ = candidate.Close()
			continue
		}
		listener, port, front = candidate, candidatePort, frontConn
		break
	}
	require.NotNil(t, listener, "could not bind TCP and UDP to the same loopback port")
	uplink, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	alpnConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	healthyConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	qtls.SetDesiredBufferSizes(healthyConn)

	server := &aRelayServer{
		front:       front,
		uplink:      uplink,
		alpn:        alpnConn,
		healthy:     healthyConn,
		clientPorts: make(map[string]struct{}),
	}
	server.address = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	// The refusing backend: a QUIC listener that offers only "h2".
	alpnListener, err := quic.ListenEarly(alpnConn, &stdTLS.Config{
		Certificates: []stdTLS.Certificate{aCertificate(t)},
		NextProtos:   []string{"h2"},
	}, &quic.Config{HandshakeIdleTimeout: 5 * time.Second})
	require.NoError(t, err)
	alpnCtx, cancelALPN := context.WithCancel(context.Background())
	go func() {
		for {
			conn, acceptErr := alpnListener.Accept(alpnCtx)
			if acceptErr != nil {
				return
			}
			_ = conn.CloseWithError(0, "")
		}
	}()

	// The healthy backend: a counting HTTP/3 server.
	h3Server := &http3.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			server.h3Requests.Add(1)
			if wait := time.Duration(server.h3DelayNS.Load()); wait > 0 {
				time.Sleep(wait)
			}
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
	go func() { _ = h3Server.Serve(healthyConn) }()

	httpServer := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		server.h2Requests.Add(1)
		writer.Header().Set("X-Proto", request.Proto)
		_, _ = io.WriteString(writer, "h2:"+request.Header.Get("X-Nonce"))
	}))
	httpServer.EnableHTTP2 = true
	httpServer.Listener = listener
	httpServer.StartTLS()
	server.tcp = httpServer

	server.routeToALPNMismatch()
	go server.frontLoop()
	go server.uplinkLoop()
	t.Cleanup(func() {
		cancelALPN()
		_ = alpnListener.Close()
		httpServer.Close()
		_ = h3Server.Close()
		_ = front.Close()
		_ = uplink.Close()
		_ = alpnConn.Close()
		_ = healthyConn.Close()
	})
	return server
}

func (s *aRelayServer) frontLoop() {
	buffer := make([]byte, 4096)
	for {
		n, addr, err := s.front.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		s.udpDatagrams.Add(1)
		s.mu.Lock()
		s.clientPorts[addr.String()] = struct{}{}
		s.clientAddr = addr
		target := s.target
		s.mu.Unlock()
		if target == nil {
			continue
		}
		_, _ = s.uplink.WriteToUDP(buffer[:n], target)
	}
}

func (s *aRelayServer) uplinkLoop() {
	buffer := make([]byte, 4096)
	for {
		n, _, err := s.uplink.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		s.mu.Lock()
		client := s.clientAddr
		s.mu.Unlock()
		if client == nil {
			continue
		}
		_, _ = s.front.WriteToUDP(buffer[:n], client)
	}
}

// innerH3Fallback walks the product's own object graph down to the transport under test.
func innerH3Fallback(t *testing.T, transport *ManagedTransport) *http3FallbackTransport {
	t.Helper()
	epoch := transport.epoch.Load()
	require.NotNil(t, epoch, "the product transport must have built its inner transport")
	fallback, isFallback := epoch.transport.(*http3FallbackTransport)
	require.True(t, isFallback, "version 3 with the version fallback enabled is the HTTP/3 fallback transport")
	return fallback
}

func (t *http3FallbackTransport) brokenEntryOf(authority string) http3BrokenEntry {
	t.verdictAccess.Lock()
	defer t.verdictAccess.Unlock()
	return t.broken[authority]
}

func aRelayGet(t *testing.T, transport *ManagedTransport, address, path string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, "https://"+address+path, nil)
	require.NoError(t, err)
	request.Header.Set("X-Nonce", path)
	response, err := transport.RoundTrip(request)
	require.NoError(t, err)
	body, readErr := io.ReadAll(response.Body)
	require.NoError(t, readErr)
	require.NoError(t, response.Body.Close())
	return response, string(body)
}

// withProbeTimings shrinks the probe cadence and budgets so the assertions are about behaviour
// rather than about wall-clock minutes.
func withProbeTimings(t *testing.T, interval, probeBudget, establishBudget time.Duration) {
	t.Helper()
	previousInterval := h3ProbeInterval
	previousProbeBudget := h3ProbeBudget
	previousEstablishBudget := h3EstablishBudget
	h3ProbeInterval = interval
	h3ProbeBudget = probeBudget
	h3EstablishBudget = establishBudget
	t.Cleanup(func() {
		h3ProbeInterval = previousInterval
		h3ProbeBudget = previousProbeBudget
		h3EstablishBudget = previousEstablishBudget
	})
}

// TestA03H3GetsABoundedVerificationOpportunityWhileHotH2Serves is the A-03 acceptance probe.
func TestA03H3GetsABoundedVerificationOpportunityWhileHotH2Serves(t *testing.T) {
	withProbeTimings(t, 300*time.Millisecond, 200*time.Millisecond, 250*time.Millisecond)

	server := startARelayServer(t)
	transport := aProductionTransport(t, server.address, 200*time.Millisecond)
	inner := innerH3Fallback(t, transport)

	prime, _ := aRelayGet(t, transport, server.address, "/a03-prime")
	require.Equal(t, "HTTP/2.0", prime.Proto, "the refused HTTP/3 attempt must fall back for the business")
	require.True(t, inner.h3Broken(server.address), "a real ALPN refusal is a transport verdict")
	require.EqualValues(t, 1, server.distinctClientPorts(),
		"the first request made exactly one HTTP/3 attempt")

	// Hot HTTP/2 phase: business keeps flowing, and each interval costs exactly ONE HTTP/3 attempt
	// for the whole burst - that is what "bounded" means. An unbounded implementation would spend
	// one attempt per request (here: eight per round).
	const (
		requestsPerRound = 8
		rounds           = 3
	)
	for round := 0; round < rounds; round++ {
		time.Sleep(h3ProbeInterval + 150*time.Millisecond)
		before := server.distinctClientPorts()
		var (
			wait   sync.WaitGroup
			errs   = make([]error, requestsPerRound)
			protos = make([]string, requestsPerRound)
		)
		for index := 0; index < requestsPerRound; index++ {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				request, requestErr := http.NewRequest(http.MethodGet,
					"https://"+server.address+fmt.Sprintf("/a03-hot-%d-%d", round, index), nil)
				if requestErr != nil {
					errs[index] = requestErr
					return
				}
				response, roundTripErr := transport.RoundTrip(request)
				if roundTripErr != nil {
					errs[index] = roundTripErr
					return
				}
				_, _ = io.ReadAll(response.Body)
				_ = response.Body.Close()
				protos[index] = response.Proto
			}(index)
		}
		wait.Wait()
		for index := 0; index < requestsPerRound; index++ {
			require.NoError(t, errs[index], "business must keep flowing while the verdict is live")
			require.Equal(t, "HTTP/2.0", protos[index],
				"the live verdict must serve every non-probe request from HTTP/2")
		}
		probes := server.distinctClientPorts() - before
		t.Logf("A-03 hot-H2 round %d: %d requests served by HTTP/2, %d HTTP/3 verification attempt(s)",
			round, requestsPerRound, probes)
		require.Equal(t, 1, probes,
			"one interval must buy exactly one bounded verification opportunity, not one per request")
		require.True(t, inner.h3Broken(server.address),
			"a still-failing probe must leave the verdict live")
	}

	// Recovery: the network comes back. The SAME transport must notice and carry business on HTTP/3.
	server.routeToHealthy()
	time.Sleep(h3ProbeInterval + 150*time.Millisecond)
	recovered, _ := aRelayGet(t, transport, server.address, "/a03-recovered")
	require.Equal(t, "HTTP/3.0", recovered.Proto, "the verification opportunity must find the path back")
	require.False(t, inner.h3Broken(server.address), "a successful probe clears the verdict")
	require.EqualValues(t, 1, server.h3Requests.Load(), "the probe itself carried one HTTP/3 request")
	for index := 0; index < 3; index++ {
		after, _ := aRelayGet(t, transport, server.address, fmt.Sprintf("/a03-after-%d", index))
		require.Equal(t, "HTTP/3.0", after.Proto,
			"HTTP/3 must actually carry the business after the recovery")
	}
	require.EqualValues(t, 4, server.h3Requests.Load(),
		"the probe and the three following requests must all be HTTP/3")
	t.Logf("A-03 recovery: h3requests=%d h2requests=%d attempts=%d",
		server.h3Requests.Load(), server.h2Requests.Load(), server.distinctClientPorts())
}

// TestA03CancelledProbeLeavesTheVerdictAndTheNextProbeIntact covers the third A-03 clause: a probe
// the CALLER ends must not pollute the authority's verdict, and must not consume the recovery the
// next interval is supposed to bring.
func TestA03CancelledProbeLeavesTheVerdictAndTheNextProbeIntact(t *testing.T) {
	withProbeTimings(t, 300*time.Millisecond, 200*time.Millisecond, 250*time.Millisecond)

	server := startARelayServer(t)
	transport := aProductionTransport(t, server.address, 200*time.Millisecond)
	inner := innerH3Fallback(t, transport)

	prime, _ := aRelayGet(t, transport, server.address, "/a03-cancel-prime")
	require.Equal(t, "HTTP/2.0", prime.Proto)
	require.True(t, inner.h3Broken(server.address))
	before := inner.brokenEntryOf(server.address)
	require.False(t, before.until.IsZero())

	// The probe is made SLOW (UDP black-holed) so the caller's cancellation lands inside its
	// establishment window rather than after it.
	server.blackholeUDP()
	time.Sleep(h3ProbeInterval + 150*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+server.address+"/a03-cancelled", nil)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		_, roundTripErr := transport.RoundTrip(request)
		done <- roundTripErr
	}()
	time.Sleep(60 * time.Millisecond)
	cancel()
	select {
	case roundTripErr := <-done:
		require.Error(t, roundTripErr, "a cancelled request must not be reported as served")
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled probe never returned")
	}

	after := inner.brokenEntryOf(server.address)
	t.Logf("A-03 cancelled probe: before{until=%s backoff=%s} after{until=%s backoff=%s probing=%v}",
		before.until, before.backoff, after.until, after.backoff, after.probing)
	require.True(t, after.until.Equal(before.until),
		"a caller cancellation must not re-arm or extend the broken window")
	require.Equal(t, before.backoff, after.backoff,
		"a caller cancellation must not advance the backoff ladder")
	require.False(t, after.probing, "the probe slot must be released when the probe ends")
	require.True(t, inner.h3Broken(server.address),
		"a cancelled probe proves nothing, so the verdict must still be live")

	// The cancelled probe must not have spent the recovery. It may cost one interval: the HTTP/3
	// pool still holds the DIAL the cancellation abandoned, and the first probe to look for it
	// consumes that stale entry instead of establishing anything (the entry is deleted when its
	// error is observed, so the interval after that one dials for real). What must hold is that the
	// recovery is BOUNDED - it arrives, on the same transport, within a handful of intervals.
	server.routeToHealthy()
	var (
		recoveredProto  string
		intervalsToHeal int
	)
	for attempt := 1; attempt <= 4; attempt++ {
		time.Sleep(h3ProbeInterval + 150*time.Millisecond)
		response, _ := aRelayGet(t, transport, server.address, fmt.Sprintf("/a03-after-cancel-%d", attempt))
		t.Logf("A-03 after cancellation, interval %d: proto=%s attempts=%d", attempt, response.Proto, server.distinctClientPorts())
		if response.Proto == "HTTP/3.0" {
			recoveredProto = response.Proto
			intervalsToHeal = attempt
			break
		}
		require.Equal(t, "HTTP/2.0", response.Proto, "only the two versions exist")
	}
	require.Equal(t, "HTTP/3.0", recoveredProto,
		"the cancelled probe must not have consumed the recovery: HTTP/3 must come back on its own")
	require.LessOrEqual(t, intervalsToHeal, 3,
		"the recovery must stay bounded even when it has to step over the abandoned dial")
	require.False(t, inner.h3Broken(server.address))
	t.Logf("A-03 after cancellation: recovered in %d interval(s), h3requests=%d attempts=%d",
		intervalsToHeal, server.h3Requests.Load(), server.distinctClientPorts())
}

// TestA03ASlowButHealthyH3StillWinsTheProbe is round-07 review P1-1 (first half).
//
// The probe used to be dispatched as an ordinary RACE. That answers "which version is faster now",
// and it is the wrong question for a verification: a real HTTP/3 that needs longer to answer than
// hot HTTP/2 would lose the race, be cancelled, and the authority would never recover - the same
// loss repeated on every interval, although HTTP/3 was healthy the whole time and well inside the
// probe budget.
//
// The fixture expresses exactly that shape with production code: the healthy backend answers 250 ms
// after the request (the TCP side answers at once), the fallback delay is 200 ms, and the probe
// budget is 500 ms. So HTTP/2 is faster and HTTP/3 is still comfortably within budget.
func TestA03ASlowButHealthyH3StillWinsTheProbe(t *testing.T) {
	withProbeTimings(t, 300*time.Millisecond, 500*time.Millisecond, 250*time.Millisecond)

	server := startARelayServer(t)
	transport := aProductionTransport(t, server.address, 200*time.Millisecond)
	inner := innerH3Fallback(t, transport)

	prime, _ := aRelayGet(t, transport, server.address, "/a03-slow-prime")
	require.Equal(t, "HTTP/2.0", prime.Proto)
	require.True(t, inner.h3Broken(server.address))

	// The path comes back, but the HTTP/3 peer is slower than the HTTP/2 one.
	server.h3DelayNS.Store(int64(250 * time.Millisecond))
	server.routeToHealthy()
	time.Sleep(h3ProbeInterval + 150*time.Millisecond)

	probe, _ := aRelayGet(t, transport, server.address, "/a03-slow-probe")
	t.Logf("A-03 slow-but-healthy probe: proto=%s h3requests=%d", probe.Proto, server.h3Requests.Load())
	require.Equal(t, "HTTP/3.0", probe.Proto,
		"a healthy HTTP/3 inside the probe budget must complete the verification, even when HTTP/2 "+
			"would answer sooner: the probe asks whether the path works, not which version is faster")
	require.False(t, inner.h3Broken(server.address), "and it must clear the verdict")

	for index := 0; index < 2; index++ {
		after, _ := aRelayGet(t, transport, server.address, fmt.Sprintf("/a03-slow-after-%d", index))
		require.Equal(t, "HTTP/3.0", after.Proto, "business must then be carried by HTTP/3")
	}
}

// TestA03ABlackholeProbeStaysInsideItsBudget is round-07 review P1-1 (second half): the probe's
// bound must be the PROBE budget, not the configured fallback delay. With a fallback delay longer
// than the probe budget, a raced probe would leave the abandoned HTTP/3 leg running until the
// transport's own limit, so the request would pay far more than one interval is allowed to cost.
func TestA03ABlackholeProbeStaysInsideItsBudget(t *testing.T) {
	withProbeTimings(t, 300*time.Millisecond, 400*time.Millisecond, 200*time.Millisecond)

	server := startARelayServer(t)
	transport := aProductionTransport(t, server.address, 2*time.Second) // longer than the probe budget
	inner := innerH3Fallback(t, transport)

	prime, _ := aRelayGet(t, transport, server.address, "/a03-budget-prime")
	require.Equal(t, "HTTP/2.0", prime.Proto)
	require.True(t, inner.h3Broken(server.address))

	// The path is still dead, and now it is SILENT rather than refusing: with no answer at all the
	// only thing that can end the probe is its own budget - a raced probe would leave the abandoned
	// HTTP/3 leg running past the fallback delay instead.
	server.blackholeUDP()
	time.Sleep(h3ProbeInterval + 150*time.Millisecond)
	start := time.Now()
	probe, _ := aRelayGet(t, transport, server.address, "/a03-budget-probe")
	elapsed := time.Since(start)
	t.Logf("A-03 black-hole probe under a 2s fallback delay: proto=%s elapsed=%s", probe.Proto, elapsed)

	require.Equal(t, "HTTP/2.0", probe.Proto, "the probe must fall back when nothing was sent")
	require.Less(t, elapsed, h3ProbeBudget+300*time.Millisecond,
		"a probe must be bounded by its OWN budget, not by the fallback delay")
	require.True(t, inner.h3Broken(server.address), "a failed probe leaves the verdict live")
}

// TestA03ANonReplayableRequestNeverClaimsTheProbe is the round-3 review's second regression.
//
// A probe is BOUNDED, so it can end after the request already reached the peer. For a request whose
// operation may not be repeated and whose body cannot be rebuilt, that end is a failure the caller
// cannot recover from - and the peer may already have executed it. The broken branch used to claim
// the probe slot before asking whether the request could survive that, so a one-shot POST could be
// cancelled at the probe budget while the same POST on HTTP/2 would have completed.
//
// The contract: such a request goes straight to the fallback (it never dials HTTP/3 at all), and the
// verification opportunity stays available for a request that can be repeated.
func TestA03ANonReplayableRequestNeverClaimsTheProbe(t *testing.T) {
	withProbeTimings(t, 300*time.Millisecond, 400*time.Millisecond, 200*time.Millisecond)

	server := startARelayServer(t)
	transport := aProductionTransport(t, server.address, 200*time.Millisecond)
	inner := innerH3Fallback(t, transport)

	prime, _ := aRelayGet(t, transport, server.address, "/a03-nonreplayable-prime")
	require.Equal(t, "HTTP/2.0", prime.Proto)
	require.True(t, inner.h3Broken(server.address))

	// A probe slot is available now.
	time.Sleep(h3ProbeInterval + 150*time.Millisecond)
	before := server.distinctClientPorts()

	body := &countingUploadBody{reader: strings.NewReader("a03-nonreplayable")}
	postRequest, err := http.NewRequest(http.MethodPost,
		"https://"+server.address+"/a03-nonreplayable-post", body)
	require.NoError(t, err)
	postRequest.ContentLength = int64(len("a03-nonreplayable"))
	require.Nil(t, postRequest.GetBody, "the fixture must be a genuinely one-shot body")
	require.False(t, requestIdempotent(postRequest), "and must not be repeatable")

	start := time.Now()
	response, postErr := transport.RoundTrip(postRequest)
	elapsed := time.Since(start)
	require.NoError(t, postErr, "the POST must be served, not cancelled by a probe budget")
	_, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	t.Logf("A-03 non-replayable POST: proto=%s elapsed=%s h3-dials-before=%d after=%d",
		response.Proto, elapsed, before, server.distinctClientPorts())

	require.Equal(t, "HTTP/2.0", response.Proto)
	require.Equal(t, before, server.distinctClientPorts(),
		"the POST must not have opened a QUIC dial: it cannot survive a bounded attempt ending")
	require.EqualValues(t, 1, body.closes.Load(), "and its body must be closed exactly once")

	// The opportunity is still there for a request that CAN be repeated.
	probe, _ := aRelayGet(t, transport, server.address, "/a03-nonreplayable-probe")
	t.Logf("A-03 next replayable request: proto=%s h3-dials=%d", probe.Proto, server.distinctClientPorts())
	require.Equal(t, before+1, server.distinctClientPorts(),
		"the next replayable request must claim the probe the POST did not take")
}
