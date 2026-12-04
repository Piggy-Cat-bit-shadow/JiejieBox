//go:build with_quic

// M06: an admission wait that outlives the HTTP/3 attempt window is NOT evidence that HTTP/3 is
// unavailable.
//
// # The defect this pins
//
// createConn() admits every physical HTTP/3 creation through resourceguard. When the gate is
// saturated the creation does not run: it queues, or the rate window delays it, and the dial's own
// probe window (http3EstablishTimeout / http3TunnelEstablishTimeout) can expire while it waits.
// The gate then returns the context's error - a plain context.DeadlineExceeded - and nothing was
// ever dialled.
//
// That deadline cannot be told apart from a QUIC handshake that timed out, and both upper-level
// classifiers treat "the probe window expired" as a failure of the H3 path:
//
//	transport/http/client.go:754      (plain HTTP CONNECT)
//	transport/http/tunnel_client.go:264 (MASQUE CONNECT-IP)
//
// So one episode of local memory pressure was recorded as a verdict about the peer: the H3-broken
// memory was armed (pinning every dial during the backoff to the fallback transport) and the flow
// was pushed onto the TCP path, which the process had just refused to start on the H3 side. The
// permit itself was already released correctly; the misclassification, not a leak, is the defect.
//
// # What the tests require
//
// The two TestH3AdmissionWait* cases drive the REAL client with a controllable guard that is held
// for the whole attempt, so the H3 creation queues until its window expires. They require:
//
//	the UDP dial was never reached (0 physical creations),
//	the H3 verdict is untouched and H3 remains available,
//	no TCP fallback was started for a creation the process itself refused,
//	the error is the guard's local wait outcome, and
//	the gate is back at its baseline (the wait did not leak a permit).
//
// The two TestH3HandshakeSilence* controls prove the fix did not swallow the fallback that matters:
// a REAL QUIC handshake that is started and then times out must still fall back and still be
// remembered. The server socket is bound and silent, so the handshake can be attempted and can
// never complete - which is the "blackholed UDP path" case the window was introduced for.

package http

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// freezeH3EstablishWindows shrinks both attempt windows to one value for the duration of a test.
// The tunnel and stream windows are separate tunables on purpose (see http3TunnelEstablishTimeout),
// and the tests below need both because they drive one entry each.
func freezeH3EstablishWindows(t *testing.T, window time.Duration) {
	t.Helper()
	if raceDetectorEnabled {
		// A window this short is a real-time budget; instrumentation makes the same timeout take
		// an order of magnitude longer, which would turn the assertions below into a failure
		// about the race detector instead of the code under test.
		window *= 10
	}
	previousStream := http3EstablishTimeout
	previousTunnel := http3TunnelEstablishTimeout
	http3EstablishTimeout = window
	http3TunnelEstablishTimeout = window
	t.Cleanup(func() {
		http3EstablishTimeout = previousStream
		http3TunnelEstablishTimeout = previousTunnel
	})
}

// countingH3Dialer is the physical-creation counter: it stands where the UDP socket is opened and
// counts every attempt. inner == nil means "a creation reaching this point is the failure" (the
// admission cases), while a real dialer lets the handshake-silence controls prove the creation DID
// run.
type countingH3Dialer struct {
	access sync.Mutex
	calls  int
	inner  N.Dialer
}

func (d *countingH3Dialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.access.Lock()
	d.calls++
	d.access.Unlock()
	if d.inner == nil {
		return nil, errors.New("the physical H3 creation must not start while admission is waiting")
	}
	return d.inner.DialContext(ctx, network, destination)
}

func (d *countingH3Dialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if d.inner == nil {
		return nil, errors.New("the physical H3 creation must not start while admission is waiting")
	}
	return d.inner.ListenPacket(ctx, destination)
}

func (d *countingH3Dialer) callCount() int {
	d.access.Lock()
	defer d.access.Unlock()
	return d.calls
}

// newNonStrictH3Client builds the production client with the version fallback ENABLED: the defect
// only exists on that configuration, because strict mode returns before the classification.
func newNonStrictH3Client(t *testing.T, ctx context.Context, dialer N.Dialer, server option.ServerOptions) *Client {
	t.Helper()
	client, err := NewClientWithTLS(ctx, logger.NOP(), dialer, server,
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		ClientOptions{Version: 3})
	require.NoError(t, err)
	return client
}

// isolateTCPFallback replaces the TLS/HTTP2 and HTTP/1.1 legs with a recording dialer, so the test
// can say WHICH branch was reached without a TLS stack: a fallback that was started is one call,
// and a fix that refuses to start one is zero. The real H3 client under test is untouched.
func isolateTCPFallback(client *Client) *recordingDialer {
	tcp := &recordingDialer{err: errTestNoConn}
	client.tlsDialer = nil
	client.http1Dialer = tcp
	return tcp
}

// holdAdmissionGate saturates a real guard and installs it on a context, exactly as the oomkiller
// service does for a Box. Queue is large and Wait far longer than the frozen attempt window, so the
// creation is guaranteed to WAIT (not be refused) and to be cut short by the probe window rather
// than by its own wait budget or a queue bound.
func holdAdmissionGate(t *testing.T) (context.Context, *resourceguard.Guard, *resourceguard.Permit) {
	t.Helper()
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 8,
		Wait:  30 * time.Second,
	}, nil)
	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	return resourceguard.NewContext(context.Background(), guard), guard, held
}

// TestH3AdmissionWaitIsNotAnH3VerdictHTTP is the plain HTTP CONNECT entry (the path
// transport/http/client.go:754 classifies).
//
// RED: with the gate held, the creation queues until the attempt window expires, the error is a
// bare deadline, client.go records it as an H3 failure and falls back - one TCP dial and a nonzero
// http3Broken, for a creation that never opened a socket.
//
// GREEN: the error carries the guard's local wait outcome, the H3 verdict is untouched and no TCP
// dial is made.
func TestH3AdmissionWaitIsNotAnH3VerdictHTTP(t *testing.T) {
	freezeH3EstablishWindows(t, 60*time.Millisecond)

	guardCtx, guard, held := holdAdmissionGate(t)
	udp := &countingH3Dialer{}
	client := newNonStrictH3Client(t, guardCtx, udp, option.ServerOptions{Server: "127.0.0.1", ServerPort: 44001})
	defer client.Close()
	tcp := isolateTCPFallback(client)

	start := time.Now()
	_, err := client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	elapsed := time.Since(start)
	held.Release()

	// The one line a RED run needs: it shows WHAT the current classifier did with the admission
	// wait (nonzero broken + one TCP fallback) instead of only the first failed assertion.
	t.Logf("observed: err=%v udp_dials=%d tcp_fallback_dials=%d h3_broken=%d h3_available=%v",
		err, udp.callCount(), tcp.calls, client.http3Broken.Load(), client.http3Available())

	require.Error(t, err)
	require.ErrorIs(t, err, resourceguard.ErrWaitTimeout,
		"the admission wait's own outcome must survive to the caller, not a bare deadline: %v", err)
	require.True(t, resourceguard.IsLocalRejection(err),
		"the gate cut the attempt short; the peer was never involved: %v", err)
	require.NotErrorIs(t, err, ErrHTTP3Unavailable,
		"a creation that was never started must not be reported as an unavailable HTTP/3 transport")
	require.Zero(t, udp.callCount(), "the physical creation ran while admission was still waiting")
	require.Zero(t, tcp.calls, "a locally refused creation must not start the TCP fallback")
	require.Zero(t, client.http3Broken.Load(), "an admission wait is not evidence about the peer")
	require.True(t, client.http3Available(), "the next dial must still be allowed to try HTTP/3")
	require.Less(t, elapsed, 2*time.Second, "the attempt must be bounded by its own window")

	stats := guard.Stats().Gate
	require.EqualValues(t, 1, stats.Queued, "the attempt must have waited at the gate, not been refused")
	require.Zero(t, stats.Inflight, "the admission wait leaked a permit")
	require.EqualValues(t, stats.Admitted, stats.Released, "the gate must be back at its baseline")
}

// TestH3AdmissionWaitIsNotAnH3VerdictTunnel is the MASQUE CONNECT-IP entry (the path
// transport/http/tunnel_client.go:264 classifies). It reaches the same creation seam through
// http3ClientImpl.OpenTunnel, which is the branch that actually carries MASQUE traffic.
func TestH3AdmissionWaitIsNotAnH3VerdictTunnel(t *testing.T) {
	freezeH3EstablishWindows(t, 60*time.Millisecond)

	guardCtx, guard, held := holdAdmissionGate(t)
	udp := &countingH3Dialer{}
	client := newNonStrictH3Client(t, guardCtx, udp, option.ServerOptions{Server: "127.0.0.1", ServerPort: 44002})
	defer client.Close()
	tcp := isolateTCPFallback(client)

	start := time.Now()
	_, transport, err := client.OpenTunnelWithInfo(guardCtx, "connect-ip", "/.well-known/masque/ip/*/*/")
	elapsed := time.Since(start)
	held.Release()

	t.Logf("observed: err=%v transport=%s udp_dials=%d tcp_fallback_dials=%d h3_broken=%d h3_available=%v",
		err, transport, udp.callCount(), tcp.calls, client.http3Broken.Load(), client.http3Available())

	require.Error(t, err)
	require.Equal(t, TunnelTransportUnknown, transport)
	require.ErrorIs(t, err, resourceguard.ErrWaitTimeout,
		"the admission wait's own outcome must survive the tunnel classifier: %v", err)
	require.True(t, resourceguard.IsLocalRejection(err))
	require.NotErrorIs(t, err, ErrHTTP3Unavailable)
	require.Zero(t, udp.callCount(), "the physical creation ran while admission was still waiting")
	require.Zero(t, tcp.calls, "a locally refused CONNECT-IP setup must not start the TCP fallback")
	require.Zero(t, client.http3Broken.Load(), "the H3 verdict must be untouched")
	require.True(t, client.http3Available(),
		"arming the memory here would make every later tunnel setup skip HTTP/3")
	require.Less(t, elapsed, 2*time.Second)

	stats := guard.Stats().Gate
	require.EqualValues(t, 1, stats.Queued)
	require.Zero(t, stats.Inflight, "the admission wait leaked a permit")
	require.EqualValues(t, stats.Admitted, stats.Released)
}

// startSilentUDPServer binds a loopback UDP socket that accepts datagrams and never answers. It is
// the blackholed path the attempt window exists for: the QUIC handshake is started for real and can
// never complete.
func startSilentUDPServer(t *testing.T) option.ServerOptions {
	t.Helper()
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = packetConn.Close() })
	addr := packetConn.LocalAddr().(*net.UDPAddr)
	return option.ServerOptions{Server: addr.IP.String(), ServerPort: uint16(addr.Port)}
}

// TestH3HandshakeSilenceStillFallsBackHTTP is the plain CONNECT control: the creation is admitted,
// the UDP socket is opened, the QUIC handshake is attempted and times out. That IS a path failure,
// so it must still fall back and still be remembered. It fails if the admission classification
// swallows real handshake timeouts.
func TestH3HandshakeSilenceStillFallsBackHTTP(t *testing.T) {
	freezeH3EstablishWindows(t, 120*time.Millisecond)

	server := startSilentUDPServer(t)
	udp := &countingH3Dialer{inner: N.SystemDialer}
	client := newNonStrictH3Client(t, context.Background(), udp, server)
	defer client.Close()
	tcp := isolateTCPFallback(client)

	start := time.Now()
	_, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	elapsed := time.Since(start)

	require.Error(t, err)
	require.NotZero(t, udp.callCount(),
		"the control requires a REAL creation: the UDP socket must have been opened")
	require.Equal(t, 1, tcp.calls,
		"a real QUIC handshake timeout must still reach the TCP fallback")
	require.NotZero(t, client.http3Broken.Load(),
		"and must still be remembered, or every dial pays the window again")
	require.False(t, client.http3Available())
	require.Less(t, elapsed, 3*time.Second)
}

// TestH3HandshakeSilenceStillFallsBackTunnel is the CONNECT-IP control for the same rule.
func TestH3HandshakeSilenceStillFallsBackTunnel(t *testing.T) {
	freezeH3EstablishWindows(t, 120*time.Millisecond)

	server := startSilentUDPServer(t)
	udp := &countingH3Dialer{inner: N.SystemDialer}
	client := newNonStrictH3Client(t, context.Background(), udp, server)
	defer client.Close()
	tcp := isolateTCPFallback(client)

	start := time.Now()
	_, transport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/.well-known/masque/ip/*/*/")
	elapsed := time.Since(start)

	require.Error(t, err)
	require.Equal(t, TunnelTransportUnknown, transport)
	require.NotZero(t, udp.callCount(),
		"the control requires a REAL creation: the UDP socket must have been opened")
	require.Equal(t, 1, tcp.calls,
		"a real QUIC handshake timeout must still reach the TCP fallback")
	require.NotZero(t, client.http3Broken.Load(),
		"and must still be remembered, or every tunnel setup pays the window again")
	require.Less(t, elapsed, 3*time.Second)
}
