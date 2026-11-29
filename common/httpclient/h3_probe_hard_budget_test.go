//go:build with_quic

package httpclient

// Round-07 review, second pass on A-03: the probe's bound must cover the WHOLE attempt.
//
// The establishment timer deliberately stops at httptrace.GotConn, because a normal request runs
// under the caller's own deadline from then on. A recovery probe has no such deadline of its own:
// its budget IS its authority. So a peer that completes the handshake, accepts the request and then
// withholds the response headers left the probe running until the CALLER's deadline - and the hot
// HTTP/2 path it was supposed to fall back to was reached with nothing left to spend.
//
// This is the same class as the first A-03 counterexample, one phase later.

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestA03AProbeThatConnectsButNeverAnswersStillFallsBack drives that phase with production code:
// the healthy backend completes the handshake and then withholds the headers for 3 s, the caller
// allows 2 s, and the probe budget is 400 ms.
func TestA03AProbeThatConnectsButNeverAnswersStillFallsBack(t *testing.T) {
	withProbeTimings(t, 300*time.Millisecond, 400*time.Millisecond, 200*time.Millisecond)

	server := startARelayServer(t)
	transport := aProductionTransport(t, server.address, 200*time.Millisecond)
	inner := innerH3Fallback(t, transport)

	prime, _ := aRelayGet(t, transport, server.address, "/a03-late-prime")
	require.Equal(t, "HTTP/2.0", prime.Proto)
	require.True(t, inner.h3Broken(server.address))

	// The path comes back, and the peer completes the handshake - but the response headers are
	// withheld for longer than both the probe budget and the caller's deadline.
	server.h3DelayNS.Store(int64(3 * time.Second))
	server.routeToHealthy()
	time.Sleep(h3ProbeInterval + 150*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+server.address+"/a03-late-probe", nil)
	require.NoError(t, err)
	start := time.Now()
	response, roundTripErr := transport.RoundTrip(request)
	elapsed := time.Since(start)
	require.NoError(t, roundTripErr,
		"a probe whose handshake succeeded but whose answer never came must not consume the caller's "+
			"whole budget: the hot HTTP/2 path is still there and must serve the request")
	_, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()

	t.Logf("A-03 probe connected but unanswered: proto=%s elapsed=%s h3requests=%d",
		response.Proto, elapsed, server.h3Requests.Load())
	require.Equal(t, "HTTP/2.0", response.Proto,
		"the idempotent probe may be re-sent over HTTP/2 once the probe budget is spent")
	require.Less(t, elapsed, h3ProbeBudget+500*time.Millisecond,
		"and it must be bounded by the PROBE budget, not by the caller's 2 s deadline")
	require.GreaterOrEqual(t, elapsed, h3ProbeBudget-100*time.Millisecond,
		"the probe must really have spent its budget before giving up")
	require.True(t, inner.h3Broken(server.address),
		"a probe that never got an answer proves nothing, so the verdict stays live")
}
