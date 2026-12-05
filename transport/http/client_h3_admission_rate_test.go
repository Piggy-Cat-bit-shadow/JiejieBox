//go:build with_quic

// C-M06 (rate): a REAL rate-policy wait, not a queue wait, at the HTTP/3 creation seam.
//
// # Why the queue cases were not enough
//
// client_h3_admission_window_test.go pins the GATE's queue wait: the permit is held elsewhere, the
// creation queues, and the attempt window expires while it waits. The fast-fail RATE policy is a
// second, independent dimension in front of that gate (resourceguard.rateGate, called from
// AcquireFor BEFORE a permit exists). It answers a different question - "is starting another
// creation useful at all" - and it has its own two outcomes:
//
//	armed window longer than the caller's remaining budget  -> ErrRateLimited, refused up front
//	armed window shorter than that budget                   -> a real, cancellable wait
//
// Both have to be shown not to become an HTTP/3 verdict, and the second one has to be shown to
// start NO physical creation while the attempt window it was charged to expires.
//
// # The crossing case, and why it needs the gate
//
// The rate policy never lets its own wait outlive the caller's budget: when the window would
// outlast the deadline it refuses instead of waiting (so the attempt can never be silently
// extended past its window). A wait that is allowed is therefore bounded by the remaining window,
// and for the attempt window to be CROSSED by local waiting, the remaining budget has to be spent
// by the rest of admission - the queue in front of the very same gate. That is what
// TestH3RateWaitThatCrossesTheAttemptWindow* drives: a real rate wait (Stats().Rate.Delayed
// proves it), then the queue wait, then the attempt window expires with no socket ever opened.
//
// # What every case asserts
//
//	window timing   the attempt stays bounded by its own window; a refusal is strictly shorter
//	                than the armed window (it is not waited out)
//	physical dials  countingH3Dialer stands where the UDP socket is opened and must stay at zero
//	H3 verdict      http3Broken == 0 and http3Available() == true; no TCP fallback either
//	permit          the gate is back at its baseline (Inflight 0, Admitted == Released) and, for
//	                the refusal case, was never consulted at all
//
// Attribution note: these are the ADMISSION paths. The pre-existing race inside
// TestConnectUDPH3SuccessIsOK (flushingRecorder.status, test-helper only) is a different root
// cause and is deliberately out of scope here; see the M06 report.

package http

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// h3RateAdmissionKey is the key createConn admits under: "http/h3/" + the server's address. It is
// read from the built client so the test cannot arm a window the seam never consults.
func h3RateAdmissionKey(t *testing.T, client *Client) string {
	t.Helper()
	impl, isImpl := client.http3.(*http3ClientImpl)
	require.True(t, isImpl, "the client must be carrying the production HTTP/3 implementation")
	return "http/h3/" + impl.server.String()
}

// armH3RateWindow arms the fast-fail window for key with `windows` consecutive windows.
//
// ObserveOutcomeFor is the exported producer the seams themselves call after a creation returns,
// so this is the same fact a real failing creation reports - not a back door into the policy. Four
// fast failures arm one window (rateConfig.RateLimitAfter); each further window doubles the delay,
// up to the 2s cap, and the jitter keeps the exact value in a band. The returned delay is read back
// from the guard so an assertion can use the real number instead of the nominal one.
func armH3RateWindow(t *testing.T, guard *resourceguard.Guard, key string, windows int) time.Duration {
	t.Helper()
	fastFailure := errors.New("the far side refused during the fast-fail window")
	for window := 0; window < windows; window++ {
		for failure := 0; failure < 4; failure++ {
			guard.ObserveOutcomeFor(key, time.Now(), fastFailure)
		}
	}
	stats := guard.Stats().Rate
	require.EqualValues(t, windows, stats.Windows, "the rate policy must have armed %d window(s)", windows)
	require.Positive(t, stats.ArmedBuckets, "the window must still be armed right now")
	require.Positive(t, stats.Delay, "the armed window must have a positive delay")
	return stats.Delay
}

// TestH3RateWindowPastTheAttemptWindowIsRefusedNotWaited is the plain HTTP CONNECT entry with a
// rate window that OUTLASTS the attempt window.
//
// The policy must refuse up front (ErrRateLimited) instead of parking the creation until its
// attempt window expires: nothing is dialled, the H3 verdict is untouched, no TCP fallback is
// started, and the elapsed time is strictly shorter than the armed window - the attempt was not
// silently extended by the rate policy.
func TestH3RateWindowPastTheAttemptWindowIsRefusedNotWaited(t *testing.T) {
	freezeH3EstablishWindows(t, 120*time.Millisecond)

	guardCtx, guard, held := holdAdmissionGate(t)
	baseline := guard.Stats().Gate
	udp := &countingH3Dialer{}
	client := newNonStrictH3Client(t, guardCtx, udp, option.ServerOptions{Server: "127.0.0.1", ServerPort: 44011})
	defer client.Close()
	tcp := isolateTCPFallback(client)

	armed := armH3RateWindow(t, guard, h3RateAdmissionKey(t, client), 6)
	require.Greater(t, armed, time.Second, "this case needs a window far longer than the attempt window")

	start := time.Now()
	_, err := client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	elapsed := time.Since(start)
	held.Release()

	t.Logf("observed: armed=%s elapsed=%s err=%v udp_dials=%d tcp_fallback_dials=%d h3_broken=%d h3_available=%v rate=%+v gate=%+v",
		armed, elapsed, err, udp.callCount(), tcp.calls, client.http3Broken.Load(), client.http3Available(),
		guard.Stats().Rate, guard.Stats().Gate)

	require.Error(t, err)
	require.ErrorIs(t, err, resourceguard.ErrRateLimited,
		"a rate refusal is the guard's own outcome and must reach the caller: %v", err)
	require.True(t, resourceguard.IsLocalRejection(err))
	require.NotErrorIs(t, err, ErrHTTP3Unavailable,
		"a creation this process withheld must not be reported as an unavailable transport")
	require.Less(t, elapsed, armed,
		"the refusal must not wait out the armed window: the attempt window owns the attempt")
	require.Less(t, elapsed, 2*time.Second)

	require.Zero(t, udp.callCount(), "the physical creation must not run for a rate-refused creation")
	require.Zero(t, tcp.calls, "a locally refused creation must not start the TCP fallback")
	require.Zero(t, client.http3Broken.Load(), "our own rate policy is not evidence about the peer")
	require.True(t, client.http3Available(), "the next dial must still be allowed to try HTTP/3")

	gate := guard.Stats().Gate
	require.EqualValues(t, baseline.Requested, gate.Requested,
		"the rate policy runs before the gate, so a refusal must not consult it at all")
	require.EqualValues(t, baseline.Queued, gate.Queued, "and must not queue anywhere")
	require.Zero(t, gate.Inflight, "no permit may be held after a rate refusal")
	require.EqualValues(t, gate.Admitted, gate.Released)
	rate := guard.Stats().Rate
	require.Zero(t, rate.Delayed, "the policy refused; it must not have waited")
	require.Positive(t, rate.Refused)
}

// TestH3RateWindowPastTheAttemptWindowIsRefusedNotWaitedTunnel is the same case at the MASQUE
// CONNECT-IP entry, which classifies through tunnel_client.go instead of client.go.
func TestH3RateWindowPastTheAttemptWindowIsRefusedNotWaitedTunnel(t *testing.T) {
	freezeH3EstablishWindows(t, 120*time.Millisecond)

	guardCtx, guard, held := holdAdmissionGate(t)
	baseline := guard.Stats().Gate
	udp := &countingH3Dialer{}
	client := newNonStrictH3Client(t, guardCtx, udp, option.ServerOptions{Server: "127.0.0.1", ServerPort: 44012})
	defer client.Close()
	tcp := isolateTCPFallback(client)

	armed := armH3RateWindow(t, guard, h3RateAdmissionKey(t, client), 6)
	require.Greater(t, armed, time.Second)

	start := time.Now()
	_, transport, err := client.OpenTunnelWithInfo(guardCtx, "connect-ip", "/.well-known/masque/ip/*/*/")
	elapsed := time.Since(start)
	held.Release()

	t.Logf("observed: armed=%s elapsed=%s err=%v transport=%s udp_dials=%d tcp_fallback_dials=%d h3_broken=%d h3_available=%v rate=%+v",
		armed, elapsed, err, transport, udp.callCount(), tcp.calls, client.http3Broken.Load(), client.http3Available(),
		guard.Stats().Rate)

	require.Error(t, err)
	require.Equal(t, TunnelTransportUnknown, transport)
	require.ErrorIs(t, err, resourceguard.ErrRateLimited)
	require.True(t, resourceguard.IsLocalRejection(err))
	require.NotErrorIs(t, err, ErrHTTP3Unavailable)
	require.Less(t, elapsed, armed, "the refusal must not wait out the armed window")

	require.Zero(t, udp.callCount(), "the physical creation must not run for a rate-refused tunnel setup")
	require.Zero(t, tcp.calls, "a locally refused CONNECT-IP setup must not start the TCP fallback")
	require.Zero(t, client.http3Broken.Load())
	require.True(t, client.http3Available(), "arming the verdict here would skip HTTP/3 for every later tunnel")

	gate := guard.Stats().Gate
	require.EqualValues(t, baseline.Requested, gate.Requested,
		"a rate refusal must not consult the gate")
	require.Zero(t, gate.Inflight, "no permit may be held after a rate refusal")
	require.EqualValues(t, gate.Admitted, gate.Released)
}

// TestH3RateWaitThatCrossesTheAttemptWindowIsNotAnH3Verdict is the crossing case: a REAL rate wait
// (short enough to be allowed) followed by the queue in front of the same gate, so that local
// waiting - not the peer - consumes the whole attempt window.
//
// The permit is held for the duration, so after the rate wait the creation queues and the window
// expires there. The assertion set is the one an operator cares about: no socket was opened, the
// attempt was reported as the guard's local wait outcome, nothing was charged to HTTP/3, the TCP
// path was not started for a creation that never ran, and the gate is back at its baseline.
func TestH3RateWaitThatCrossesTheAttemptWindowIsNotAnH3Verdict(t *testing.T) {
	freezeH3EstablishWindows(t, 150*time.Millisecond)

	guardCtx, guard, held := holdAdmissionGate(t)
	udp := &countingH3Dialer{}
	client := newNonStrictH3Client(t, guardCtx, udp, option.ServerOptions{Server: "127.0.0.1", ServerPort: 44013})
	defer client.Close()
	tcp := isolateTCPFallback(client)

	// One window: base delay with jitter, comfortably inside the 150ms attempt window, so this is a
	// real wait rather than an up-front refusal.
	armed := armH3RateWindow(t, guard, h3RateAdmissionKey(t, client), 1)

	start := time.Now()
	_, err := client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	elapsed := time.Since(start)
	held.Release()

	t.Logf("observed: armed=%s elapsed=%s err=%v udp_dials=%d tcp_fallback_dials=%d h3_broken=%d h3_available=%v rate=%+v gate=%+v",
		armed, elapsed, err, udp.callCount(), tcp.calls, client.http3Broken.Load(), client.http3Available(),
		guard.Stats().Rate, guard.Stats().Gate)

	require.Error(t, err)
	require.ErrorIs(t, err, resourceguard.ErrWaitTimeout,
		"the local wait that crossed the window must be reported as the guard's own outcome: %v", err)
	require.True(t, resourceguard.IsLocalRejection(err))
	require.NotErrorIs(t, err, ErrHTTP3Unavailable)

	require.Zero(t, udp.callCount(), "the physical creation must never start while admission is waiting")
	require.Zero(t, tcp.calls, "a locally deferred creation must not start the TCP fallback")
	require.Zero(t, client.http3Broken.Load(), "a wait is not an H3 failure")
	require.True(t, client.http3Available())
	require.Less(t, elapsed, 3*time.Second, "the attempt must stay bounded by its own window")

	rate := guard.Stats().Rate
	require.Positive(t, rate.Delayed, "this case requires a real rate wait, not only a queue wait")
	gate := guard.Stats().Gate
	require.EqualValues(t, 1, gate.Queued, "the creation reached the gate after the rate wait")
	require.Zero(t, gate.Inflight, "the admission wait leaked a permit")
	require.EqualValues(t, gate.Admitted, gate.Released, "the gate must be back at its baseline")
}

// TestH3RateWaitThatCrossesTheAttemptWindowIsNotAnH3VerdictTunnel is the same crossing case at the
// MASQUE CONNECT-IP entry.
func TestH3RateWaitThatCrossesTheAttemptWindowIsNotAnH3VerdictTunnel(t *testing.T) {
	freezeH3EstablishWindows(t, 150*time.Millisecond)

	guardCtx, guard, held := holdAdmissionGate(t)
	udp := &countingH3Dialer{}
	client := newNonStrictH3Client(t, guardCtx, udp, option.ServerOptions{Server: "127.0.0.1", ServerPort: 44014})
	defer client.Close()
	tcp := isolateTCPFallback(client)

	armed := armH3RateWindow(t, guard, h3RateAdmissionKey(t, client), 1)

	start := time.Now()
	_, transport, err := client.OpenTunnelWithInfo(guardCtx, "connect-ip", "/.well-known/masque/ip/*/*/")
	elapsed := time.Since(start)
	held.Release()

	t.Logf("observed: armed=%s elapsed=%s err=%v transport=%s udp_dials=%d tcp_fallback_dials=%d h3_broken=%d h3_available=%v rate=%+v gate=%+v",
		armed, elapsed, err, transport, udp.callCount(), tcp.calls, client.http3Broken.Load(), client.http3Available(),
		guard.Stats().Rate, guard.Stats().Gate)

	require.Error(t, err)
	require.Equal(t, TunnelTransportUnknown, transport)
	require.ErrorIs(t, err, resourceguard.ErrWaitTimeout)
	require.True(t, resourceguard.IsLocalRejection(err))
	require.NotErrorIs(t, err, ErrHTTP3Unavailable)

	require.Zero(t, udp.callCount(), "the physical creation must never start while admission is waiting")
	require.Zero(t, tcp.calls)
	require.Zero(t, client.http3Broken.Load())
	require.True(t, client.http3Available())
	require.Less(t, elapsed, 3*time.Second)

	require.Positive(t, guard.Stats().Rate.Delayed, "this case requires a real rate wait")
	gate := guard.Stats().Gate
	require.EqualValues(t, 1, gate.Queued)
	require.Zero(t, gate.Inflight, "the admission wait leaked a permit")
	require.EqualValues(t, gate.Admitted, gate.Released)
}

// TestH3RateWaitThatFitsStillStartsExactlyOneCreation is the honest control: when the rate wait
// fits inside the attempt window and the gate is free, the creation MUST run. A fix that refused
// or skipped every creation that had waited would pass the cases above and break this one.
//
// The server socket is bound and silent, so the creation that runs can never complete: the control
// proves that a REAL handshake timeout is still a path failure (fallback + verdict) even when a
// rate wait preceded it. Only the LOCAL wait is excluded from the verdict, not the peer's silence.
func TestH3RateWaitThatFitsStillStartsExactlyOneCreation(t *testing.T) {
	freezeH3EstablishWindows(t, 800*time.Millisecond)

	server := startSilentUDPServer(t)
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 8,
		Queue: 8,
		Wait:  30 * time.Second,
	}, nil)
	guardCtx := resourceguard.NewContext(context.Background(), guard)
	udp := &countingH3Dialer{inner: N.SystemDialer}
	client := newNonStrictH3Client(t, guardCtx, udp, server)
	defer client.Close()
	tcp := isolateTCPFallback(client)

	armed := armH3RateWindow(t, guard, h3RateAdmissionKey(t, client), 1)

	start := time.Now()
	_, err := client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	elapsed := time.Since(start)

	t.Logf("observed: armed=%s elapsed=%s err=%v udp_dials=%d tcp_fallback_dials=%d h3_broken=%d rate=%+v gate=%+v",
		armed, elapsed, err, udp.callCount(), tcp.calls, client.http3Broken.Load(),
		guard.Stats().Rate, guard.Stats().Gate)

	require.Positive(t, guard.Stats().Rate.Delayed, "the creation must have waited on the rate policy")
	require.NotZero(t, udp.callCount(), "the creation must run after the wait: the gate admitted it")
	require.GreaterOrEqual(t, elapsed, armed, "the wait really happened")
	require.Equal(t, 1, tcp.calls, "a creation that ran and timed out still falls back")
	require.NotZero(t, client.http3Broken.Load(),
		"a REAL handshake timeout after the wait is still a path failure")
	require.Zero(t, guard.Stats().Gate.Inflight, "the permit is released when the creation returns")
	require.EqualValues(t, guard.Stats().Gate.Admitted, guard.Stats().Gate.Released)
}
