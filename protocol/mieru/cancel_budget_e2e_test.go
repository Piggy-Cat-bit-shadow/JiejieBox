package mieru

// Real-local interop tests for the two boundaries this lane changes:
//
//   - the SDK handshake (request write + response read) must be bounded by the
//     CALLER's context, not only by its own 10 s read timeout, and the failed
//     session must be closed by its owner;
//   - a fallback attempt must have its own budget so the backup transport still
//     gets a turn inside the caller's deadline, and a caller that withdrew must
//     not spend that turn.
//
// The server side is the real Mieru inbound and the client side is the real
// SDK through this adapter; the only synthetic part is a TCP relay in front of
// the inbound that can hold the server->client direction. Nothing here is a
// protocol mock.

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// serverHoldProxy is a TCP relay in front of the Mieru inbound.
//
// hold() makes the NEXT server->client bytes wait until the hold instant; the
// client->server direction is never delayed. This is how a "slow server
// response" is produced without touching the protocol: the inbound still reads
// the request and writes its SOCKS5 response on time, the response just arrives
// late. The relay counts the TCP connections it currently carries, which is the
// test's view of how many underlays the client opened.
type serverHoldProxy struct {
	port   uint16
	server *holdServer
}

type holdServer struct {
	listener net.Listener
	backend  string

	mu        sync.Mutex
	holdUntil time.Time
	conns     map[net.Conn]struct{}
	closed    bool

	live      atomic.Int32
	done      chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup
}

func startServerHoldProxy(t *testing.T, backendPort uint16) *serverHoldProxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &holdServer{
		listener: listener,
		backend:  fmt.Sprintf("127.0.0.1:%d", backendPort),
		conns:    make(map[net.Conn]struct{}),
		done:     make(chan struct{}),
	}
	t.Cleanup(server.close)
	server.wg.Add(1)
	go func() {
		defer server.wg.Done()
		for {
			clientConn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			server.live.Add(1)
			server.mu.Lock()
			if server.closed {
				server.mu.Unlock()
				server.live.Add(-1)
				_ = clientConn.Close()
				return
			}
			server.conns[clientConn] = struct{}{}
			server.mu.Unlock()
			server.wg.Add(1)
			go func() {
				defer server.wg.Done()
				defer server.live.Add(-1)
				server.serve(clientConn)
			}()
		}
	}()
	return &serverHoldProxy{port: uint16(listener.Addr().(*net.TCPAddr).Port), server: server}
}

// hold delays server->client bytes that arrive before now+d.
func (p *serverHoldProxy) hold(d time.Duration) {
	p.server.mu.Lock()
	p.server.holdUntil = time.Now().Add(d)
	p.server.mu.Unlock()
}

// liveConnections is the number of TCP connections the relay is currently
// carrying. One established session means one connection; a second new session
// that did NOT reuse the underlay makes it two.
func (p *serverHoldProxy) liveConnections() int {
	return int(p.server.live.Load())
}

func (s *holdServer) serve(clientConn net.Conn) {
	backendConn, dialErr := net.Dial("tcp", s.backend)
	if dialErr != nil {
		_ = clientConn.Close()
		s.forget(clientConn)
		return
	}
	s.mu.Lock()
	s.conns[backendConn] = struct{}{}
	s.mu.Unlock()

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = clientConn.Close()
			_ = backendConn.Close()
		})
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(backendConn, clientConn)
		closeBoth()
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.copyServerToClient(backendConn, clientConn)
		closeBoth()
	}()
	wg.Wait()
	s.forget(clientConn)
	s.forget(backendConn)
}

func (s *holdServer) copyServerToClient(src, dst net.Conn) {
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := src.Read(buffer)
		if n > 0 {
			s.mu.Lock()
			until := s.holdUntil
			s.mu.Unlock()
			if wait := time.Until(until); wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-timer.C:
				case <-s.done:
					timer.Stop()
					return
				}
			}
			if _, writeErr := dst.Write(buffer[:n]); writeErr != nil {
				return
			}
		}
		if readErr != nil {
			return
		}
	}
}

func (s *holdServer) forget(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
}

func (s *holdServer) close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.done)
		_ = s.listener.Close()
		s.mu.Lock()
		conns := make([]net.Conn, 0, len(s.conns))
		for conn := range s.conns {
			conns = append(conns, conn)
		}
		s.mu.Unlock()
		for _, conn := range conns {
			_ = conn.Close()
		}
		s.wg.Wait()
	})
}

// The slow-response case the directive names: the server answers late while the
// caller has a short budget. The old SDK started its 10 s clock only after the
// request write completed, so this dial returned at ~10 s and ignored the 2 s
// cancellation entirely. The new SDK pushes the session deadline to "now" when
// the caller's context is done, so the dial leaves with the caller's budget.
func TestCallerDeadlineBoundsASilentServerResponse(t *testing.T) {
	serverPort := freePortForBothTransports(t)
	startTestInbound(t, inboundOptionsForPort(serverPort, "tcp"))
	proxy := startServerHoldProxy(t, serverPort)
	outboundInstance, _ := startTestOutbound(t, outboundOptionsForPort(proxy.port, "tcp", "alice", "alice-password"))

	// Hold the response far beyond both the caller's budget and the SDK's own
	// handshake limit, so neither can be satisfied by the server answering.
	proxy.hold(30 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	conn, err := outboundInstance.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("192.0.2.70:443"))
	elapsed := time.Since(start)
	t.Logf("caller-budget dial returned in %s with err=%v", elapsed, err)

	require.Nil(t, conn, "a failed handshake must not hand a connection to the caller")
	require.Error(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded,
		"the caller's deadline must survive as the recognised reason")
	require.Less(t, elapsed, 3*time.Second,
		"the caller gave up at 2 s; the dial must not wait for the SDK's 10 s handshake limit")
	facts, ok := adapter.FailureFactsOf(err)
	require.True(t, ok, "the result must be attributable")
	require.Equal(t, adapter.FailureOriginCaller, facts.Origin)
}

// A silent TCP primary must not eat the caller's whole budget: the backup
// attempt needs time of its own. 8 s is chosen above the primary's 5 s budget
// and below the SDK's old 10 s limit, so the old adapter cannot pass this test
// (it spends 10 s on the primary and never dials UDP) while the new one
// succeeds with time to spare.
func TestFallbackAttemptBudgetLeavesTimeForTheBackup(t *testing.T) {
	primaryPort := freePortForBothTransports(t)
	secondaryPort := differentFreePort(t, primaryPort)
	startBlackholeTCP(t, primaryPort)
	startTestInbound(t, inboundOptionsForPort(secondaryPort, "udp"))
	outboundInstance, _ := startTestOutbound(t, fallbackOutboundOptions(primaryPort, "tcp", secondaryPort, "udp"))

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	start := time.Now()
	conn, err := outboundInstance.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("192.0.2.71:443"))
	elapsed := time.Since(start)
	t.Logf("blackholed-primary fallback dial returned in %s with err=%v", elapsed, err)

	require.NoError(t, err, "the healthy UDP backup must be tried inside the caller's budget")
	require.Less(t, elapsed, 8*time.Second)
	readAndWriteEcho(t, conn, "backup-within-budget")
	require.Equal(t, fallbackSecondary, outboundInstance.fallback.snapshot().Preferred)
	require.NoError(t, conn.Close())
}

func TestFallbackDoesNotTryTheBackupAfterCallerCancellation(t *testing.T) {
	primaryPort := freePortForBothTransports(t)
	secondaryPort := differentFreePort(t, primaryPort)
	startBlackholeTCP(t, primaryPort)
	startTestInbound(t, inboundOptionsForPort(secondaryPort, "udp"))
	outboundInstance, _ := startTestOutbound(t, fallbackOutboundOptions(primaryPort, "tcp", secondaryPort, "udp"))

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(700 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	conn, err := outboundInstance.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("192.0.2.72:443"))
	elapsed := time.Since(start)
	t.Logf("cancelled fallback dial returned in %s with err=%v", elapsed, err)

	require.Nil(t, conn)
	require.Error(t, err)
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, elapsed, 2*time.Second,
		"a cancelled caller must not wait for the primary transport's own timeout")
	require.Zero(t, outboundInstance.secondary.packetDialer.packetConnCount(),
		"a cancelled caller must not create the backup transport's socket")
	snapshot := outboundInstance.fallback.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred,
		"a caller cancellation must not demote the primary transport")
	require.Zero(t, snapshot.PrimaryFailure)
	require.Zero(t, snapshot.SecondaryWins)
}

// A failed session that shares an underlay with an established session must
// leave that underlay and its healthy session intact, and must not publish a
// fallback verdict for a withdrawal that was the caller's.
//
// The SDK reuses an existing underlay only part of the time when multiplexing is
// on, and a failed session's underlay is kept for minutes before the SDK
// considers it idle. So each attempt is made against a FRESH outbound (exactly
// one underlay, the healthy session's) and the test stops at the first attempt
// whose failing dial reused it: the relay's connection count stays at 1. The
// retry is bounded and the assertion is on the shared-underlay outcome, not on
// the SDK's random choice.
func TestFailedSessionOnASharedUnderlayLeavesTheHealthyFlowAlive(t *testing.T) {
	serverPort := freePortForBothTransports(t)
	secondaryPort := differentFreePort(t, serverPort)
	inboundInstance, _, _ := startTestInbound(t, inboundOptionsForPort(serverPort, "tcp"))
	proxy := startServerHoldProxy(t, serverPort)
	destination := M.ParseSocksaddr("192.0.2.73:443")

	const scenarios = 20
	shared := false
	for scenario := 0; scenario < scenarios && !shared; scenario++ {
		require.Eventually(t, func() bool { return inboundInstance.active.count() == 0 },
			5*time.Second, 20*time.Millisecond,
			"scenario %d started with %d inbound sessions left over", scenario, inboundInstance.active.count())

		options := outboundOptionsForPort(proxy.port, "tcp", "alice", "alice-password")
		options.Multiplexing = "high"
		options.Fallback = &option.MieruFallbackOptions{
			Enabled:    true,
			Transport:  "udp",
			ServerPort: secondaryPort,
		}
		created, err := NewOutbound(context.Background(), nil, nopLogger(), "mieru-out", options)
		require.NoError(t, err)
		outboundInstance := created.(*Outbound)
		scope := adapter.NewScope(context.Background(), nopLogger())
		require.NoError(t, outboundInstance.Start(adapter.StartStateStart, scope))

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		healthy, dialErr := outboundInstance.DialContext(ctx, N.NetworkTCP, destination)
		require.NoError(t, dialErr)
		readAndWriteEcho(t, healthy, "healthy-before")
		require.Equal(t, 1, proxy.liveConnections(),
			"scenario %d: the healthy session should be carried by exactly one connection", scenario)

		proxy.hold(400 * time.Millisecond)
		attemptCtx, attemptCancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		start := time.Now()
		conn, dialErr := outboundInstance.DialContext(attemptCtx, N.NetworkTCP, destination)
		elapsed := time.Since(start)
		attemptCancel()
		require.Error(t, dialErr)
		require.Nil(t, conn)
		require.Less(t, elapsed, time.Second,
			"scenario %d: the caller's budget must bound the failed attempt", scenario)
		shared = proxy.liveConnections() == 1
		t.Logf("shared-underlay scenario %d: elapsed=%s live TCP connections=%d shared=%v",
			scenario, elapsed, proxy.liveConnections(), shared)

		if shared {
			// Let the held response flush before the healthy session is used
			// again; it was never the failing session's to delay.
			time.Sleep(300 * time.Millisecond)
			readAndWriteEcho(t, healthy, "healthy-after")

			// The failed session must be gone from the inbound's registry; only
			// the healthy one remains.
			require.Eventually(t, func() bool {
				return inboundInstance.active.count() == 1
			}, 5*time.Second, 20*time.Millisecond,
				"the inbound still tracks the failed session: %d sessions", inboundInstance.active.count())

			snapshot := outboundInstance.fallback.snapshot()
			require.Equal(t, fallbackPrimary, snapshot.Preferred)
			require.Zero(t, snapshot.PrimaryFailure)
			require.Zero(t, snapshot.SecondaryWins)
			require.Zero(t, outboundInstance.secondary.packetDialer.packetConnCount(),
				"the backup transport must not have been used")
		}
		cancel()
		_ = healthy.Close()
		require.NoError(t, scope.Close())
		// The budget below is for a race-instrumented, shared CI runner, not for the steady
		// state: this machine drains in well under a second under -race, yet the same
		// assertion hit the old 5 s budget on two different hosted runners (Verify run
		// 46561866414 attempt 1 and Kernel release run 46574744474 attempt 2). The
		// assertion itself is unchanged - the relay must reach zero connections, and there
		// is no tolerated remainder.
		require.Eventually(t, func() bool { return proxy.liveConnections() == 0 },
			20*time.Second, 20*time.Millisecond,
			"scenario %d left a relay connection open", scenario)
	}
	require.True(t, shared, "no attempt in %d scenarios reused the healthy session's underlay", scenarios)
}

// count reports how many sessions the inbound currently tracks. Test-only:
// the production type deliberately has no counter, because nothing in the
// adapter is allowed to make a policy decision from it.
func (r *connRegistry) count() int {
	r.access.Lock()
	defer r.access.Unlock()
	return len(r.conns)
}

// Both transports failing is not permission to stay on the backup: two silent
// attempts are exactly what a wrong password or a dead endpoint pair looks like,
// and our own budget timeouts are not proof about either side. The next dial must
// go back to the primary, and the aggregate must not pretend to know why.
func TestFallbackBothTransportsFailingReturnsAnUnprovenAggregate(t *testing.T) {
	primaryPort := freePortForBothTransports(t)
	secondaryPort := differentFreePort(t, primaryPort)
	startBlackholeTCP(t, primaryPort)
	startBlackholeUDP(t, secondaryPort)
	outboundInstance, _ := startTestOutbound(t, fallbackOutboundOptions(primaryPort, "tcp", secondaryPort, "udp"))

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := time.Now()
	conn, err := outboundInstance.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("192.0.2.75:443"))
	elapsed := time.Since(start)
	t.Logf("both-transports-failing dial returned in %s with err=%v", elapsed, err)

	require.Nil(t, conn)
	require.Error(t, err)
	require.Contains(t, err.Error(), "primary transport")
	require.Contains(t, err.Error(), "fallback transport")
	require.Less(t, elapsed, 15*time.Second,
		"two attempt budgets must stay inside the caller's deadline")
	facts, known := adapter.FailureFactsOf(err)
	require.False(t, known, "two self-imposed timeouts prove nothing: %+v", facts)
	snapshot := outboundInstance.fallback.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred,
		"two silent attempts must not leave the next dial on the backup")
	require.GreaterOrEqual(t, snapshot.PrimaryFailure, uint64(1))
}

// startBlackholeUDP binds a UDP socket that never answers. Unlike an unused
// port, it does not provoke ICMP port-unreachable, so the Mieru UDP handshake
// stays silent and is ended by the attempt budget rather than failing fast.
func startBlackholeUDP(t *testing.T, port uint16) {
	t.Helper()
	conn, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", port))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 64*1024)
		for {
			if _, _, readErr := conn.ReadFrom(buffer); readErr != nil {
				return
			}
		}
	}()
}

// A handshake that is merely slow (2 s, an experimental condition) is still a
// successful primary attempt; the per-attempt budget must not turn it into a
// fallback just because the backup exists.
func TestNormalButSlowHandshakeStaysOnPrimary(t *testing.T) {
	serverPort := freePortForBothTransports(t)
	secondaryPort := differentFreePort(t, serverPort)
	startTestInbound(t, inboundOptionsForPort(serverPort, "tcp"))
	proxy := startServerHoldProxy(t, serverPort)
	outboundInstance, _ := startTestOutbound(t, fallbackOutboundOptions(proxy.port, "tcp", secondaryPort, "udp"))

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	proxy.hold(2 * time.Second)
	start := time.Now()
	conn, err := outboundInstance.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("192.0.2.74:443"))
	elapsed := time.Since(start)
	t.Logf("slow-but-successful handshake returned in %s", elapsed)
	require.NoError(t, err)
	require.GreaterOrEqual(t, elapsed, 1500*time.Millisecond,
		"the test did not actually delay the response")
	require.Less(t, elapsed, 5*time.Second, "the response arrived inside the primary's budget")
	readAndWriteEcho(t, conn, "slow-primary")
	require.Equal(t, fallbackPrimary, outboundInstance.fallback.snapshot().Preferred)
	require.NoError(t, conn.Close())
}
