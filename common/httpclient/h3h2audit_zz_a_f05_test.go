//go:build with_quic

package httpclient

// F05: the failure surface of a race-cancelled HTTP/3 dial.
//
// A raced GET whose HTTP/3 leg loses leaves a *cancelled* dial entry in the
// quic-go per-host client pool. The entry is owned by the request context of
// the request that created it, and it is removed only when a later request
// observes it. This probe primes that state with one GET, then sends one
// request of each replay/idempotency class and records what the product does.

import (
	"context"
	stdTLS "crypto/tls"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func newStaleDialTransport(t *testing.T, address string, delay time.Duration) *http3FallbackTransport {
	t.Helper()
	baseTLSConfig := aTLSConfig(t, address)
	realDial := newHTTP3DialFunc(N.SystemDialer, baseTLSConfig, 0, nil)
	var delayNS atomic.Int64
	delayNS.Store(int64(delay))
	delayedDial := func(ctx context.Context, dialAddress string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
		wait := time.Duration(delayNS.Load())
		if wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		return realDial(ctx, dialAddress, tlsConfig, quicConfig)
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
	return transport
}

func TestA_F07_ProbeOnStaleEntryReportsNotSent(t *testing.T) {
	server := startADualServer(t, false)
	transport := newStaleDialTransport(t, server.address, 400*time.Millisecond)

	prime, err := http.NewRequest(http.MethodGet, "https://"+server.address+"/f07-prime", nil)
	require.NoError(t, err)
	response, err := transport.RoundTrip(prime)
	require.NoError(t, err)
	_, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()

	post, err := http.NewRequest(http.MethodPost, "https://"+server.address+"/f07-post", strings.NewReader("payload"))
	require.NoError(t, err)
	probe := transport.issueH3(post, true)
	t.Logf("F07 probe err=%v sent=%v cacheProbeTimedOut=%v", probe.err, probe.sent, probe.cacheProbeTimedOut)
	require.Error(t, probe.err)
	require.False(t, probe.sent,
		"the probe never obtained a connection, so nothing could have been sent; "+
			"this is the fact the default branch of roundTripHTTP3 must use")
}

func TestStaleCancelledH3DialDoesNotBlockNonIdempotentRequests(t *testing.T) {
	server := startADualServer(t, false)
	transport := newStaleDialTransport(t, server.address, 400*time.Millisecond)

	// prime: a GET is replayable, so it races; HTTP/2 wins at 100 ms and the
	// HTTP/3 dial is cancelled by the race, leaving the stale pool entry.
	prime := func() {
		request, err := http.NewRequest(http.MethodGet, "https://"+server.address+"/prime", nil)
		require.NoError(t, err)
		response, err := transport.RoundTrip(request)
		require.NoError(t, err)
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		require.Equal(t, "HTTP/2.0", response.Proto)
	}

	type testCase struct {
		name      string
		method    string
		body      string
		oneShot   bool
		idemKey   string
		wantProto string
		wantError bool
	}
	cases := []testCase{
		{name: "GET idempotent", method: http.MethodGet, wantProto: "HTTP/2.0"},
		{name: "POST with GetBody, no key", method: http.MethodPost, body: "payload", wantError: true},
		{name: "POST one-shot body, no key", method: http.MethodPost, body: "payload", oneShot: true, wantError: true},
		{name: "POST with Idempotency-Key", method: http.MethodPost, body: "payload", idemKey: "k1", wantProto: "HTTP/2.0"},
	}

	before := server.h2Requests.Load()
	for _, testCase := range cases {
		prime()
		beforeCase := server.h2Requests.Load()
		var body io.Reader
		if testCase.body != "" {
			body = strings.NewReader(testCase.body)
		}
		request, err := http.NewRequest(testCase.method, "https://"+server.address+"/case", body)
		require.NoError(t, err)
		if testCase.oneShot {
			// Replace the rebuildable body with a one-shot reader: no GetBody,
			// which is what an upload stream looks like.
			request.Body = io.NopCloser(strings.NewReader(testCase.body))
			request.GetBody = nil
			request.ContentLength = int64(len(testCase.body))
		}
		if testCase.idemKey != "" {
			request.Header.Set("Idempotency-Key", testCase.idemKey)
		}
		start := time.Now()
		response, roundTripErr := transport.RoundTrip(request)
		elapsed := time.Since(start)
		executed := server.h2Requests.Load() - beforeCase
		t.Logf("F05 case=%-32s err=%v elapsed=%s executed_on_h2=%d", testCase.name, roundTripErr, elapsed, executed)
		if testCase.wantError {
			// A-05 flipped: a probe that hit a cancelled dial left by an earlier request proves
			// nothing was sent, so the request must be served over HTTP/2 exactly once - including
			// the non-idempotent shapes that used to be failed outright.
			require.NoError(t, roundTripErr,
				"%s must be served over HTTP/2: the stale entry is a cancelled DIAL, not evidence "+
					"that this request was ever sent", testCase.name)
			_, _ = io.ReadAll(response.Body)
			_ = response.Body.Close()
			require.EqualValues(t, 1, executed,
				"%s must be executed exactly once, on the fallback leg", testCase.name)
			continue
		}
		require.NoError(t, roundTripErr, "%s must still be served", testCase.name)
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		require.Equal(t, testCase.wantProto, response.Proto)
		require.EqualValues(t, 1, executed, "%s must be executed exactly once", testCase.name)
	}
	require.Greater(t, server.h2Requests.Load(), before, "the successful cases did reach HTTP/2")
}
