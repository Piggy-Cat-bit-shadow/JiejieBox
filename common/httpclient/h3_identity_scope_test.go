//go:build with_quic

package httpclient

// B-01 scope: the control-plane HTTP/3 transport must apply the identity predicate too.
//
// The predicate started life in transport/http's CONNECT client, and the audit's second pass found
// this package has its own HTTP/3 dial that never consulted it: a certificate failure here was still
// recorded as a transport failure and still started the HTTP/2 leg. It is shared now
// (common/httpclient.IsH3IdentityFailure), and this test pins the scope, not just the dial path.

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"

	"github.com/stretchr/testify/require"
)

type vvCountingFallback struct {
	calls atomic.Int64
	err   error
}

func (f *vvCountingFallback) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return nil, f.err
}

func (f *vvCountingFallback) CloseIdleConnections() {}
func (f *vvCountingFallback) Close() error          { return nil }

// TestColdIdentityFailureDoesNotDispatchHTTP2 is R1-03a.
//
// A GET is idempotent, so the cold path races both legs. When the HTTP/3 leg is refused on identity
// grounds BEFORE the fallback delay has elapsed, dispatching HTTP/2 afterwards can only produce a
// second, more confusing error: the same peer would refuse that leg for the same reason. The identity
// verdict has to end the attempt.
// countingBody is a one-shot body that records how many times it is closed.
type countingBody struct {
	reads  int
	closes atomic.Int64
}

func (b *countingBody) Read(p []byte) (int, error) {
	b.reads++
	return 0, io.EOF
}

func (b *countingBody) Close() error {
	b.closes.Add(1)
	return nil
}

// TestIdentityFailureReleasesTheRequestBody is R2-01.
//
// A one-shot body (no GetBody) that never reached a transport has nobody else to close it. Before
// the fix the identity short-circuit returned without closing it, so every such failure leaked a
// file handle and could leave a producer blocked in Read forever.
func TestIdentityFailureReleasesTheRequestBody(t *testing.T) {
	server := startRetrySafetyH3Server(t, okHandler)
	h2 := &vvCountingFallback{err: errors.New("h2 fallback reached")}

	transport := &http3FallbackTransport{
		h3Transport: &http3.Transport{
			TLSClientConfig: &stdTLS.Config{ServerName: "example.test"},
			QUICConfig:      &quic.Config{HandshakeIdleTimeout: 2 * time.Second},
			Dial: func(ctx context.Context, _ string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
				return dialRetrySafetyH3(server.address)(ctx, tlsConfig, quicConfig)
			},
		},
		h2Fallback:    h2,
		fallbackDelay: 5 * time.Second,
		broken:        make(map[string]http3BrokenEntry),
	}
	t.Cleanup(func() { _ = transport.Close() })

	body := &countingBody{}
	request, err := http.NewRequest(http.MethodPut, "https://"+server.address+"/body-ownership", body)
	require.NoError(t, err)
	// A one-shot upload: nothing can rebuild it, which is exactly the shape that used to be dropped.
	request.GetBody = nil

	_, roundTripErr := transport.RoundTrip(request)
	t.Logf("identity body ownership: err=%v closes=%d reads=%d h2FallbackCalls=%d",
		roundTripErr, body.closes.Load(), body.reads, h2.calls.Load())

	require.Error(t, roundTripErr)
	require.True(t, IsH3IdentityFailure(roundTripErr),
		"the caller must see the identity verdict")
	require.Zero(t, h2.calls.Load(),
		"an identity verdict must not dispatch HTTP/2")
	require.EqualValues(t, 1, body.closes.Load(),
		"the body that never reached a transport must be closed exactly once")
}

func TestColdIdentityFailureDoesNotDispatchHTTP2(t *testing.T) {
	server := startRetrySafetyH3Server(t, okHandler)
	h2 := &vvCountingFallback{err: errors.New("h2 fallback reached")}

	transport := &http3FallbackTransport{
		h3Transport: &http3.Transport{
			TLSClientConfig: &stdTLS.Config{ServerName: "example.test"},
			QUICConfig:      &quic.Config{HandshakeIdleTimeout: 2 * time.Second},
			Dial: func(ctx context.Context, _ string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
				return dialRetrySafetyH3(server.address)(ctx, tlsConfig, quicConfig)
			},
		},
		h2Fallback: h2,
		// Long enough that the identity answer always arrives first.
		fallbackDelay: 5 * time.Second,
		broken:        make(map[string]http3BrokenEntry),
	}
	t.Cleanup(func() { _ = transport.Close() })

	request, err := http.NewRequest(http.MethodGet, "https://"+server.address+"/identity-race", nil)
	require.NoError(t, err)
	response, roundTripErr := transport.RoundTrip(request)
	if response != nil {
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
	}
	t.Logf("cold identity race: err=%v h3Broken=%v h2FallbackCalls=%d",
		roundTripErr, transport.h3Broken(server.address), h2.calls.Load())

	require.Error(t, roundTripErr)
	require.True(t, IsH3IdentityFailure(roundTripErr),
		"the caller must see the identity verdict, not a fallback leg's error")
	require.False(t, transport.h3Broken(server.address),
		"an identity verdict must not arm the ladder")
	require.Zero(t, h2.calls.Load(),
		"HTTP/2 must not be dispatched: the peer would refuse it for the same reason")
}

func TestIdentityFailureDoesNotChargeTheControlPlaneLadder(t *testing.T) {
	server := startRetrySafetyH3Server(t, okHandler)
	h2 := &vvCountingFallback{err: errors.New("h2 fallback reached")}

	transport := &http3FallbackTransport{
		h3Transport: &http3.Transport{
			// Verify the peer: the fixture's certificate is self-signed, so verification fails.
			TLSClientConfig: &stdTLS.Config{ServerName: "example.test"},
			QUICConfig:      &quic.Config{HandshakeIdleTimeout: 2 * time.Second},
			Dial: func(ctx context.Context, _ string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
				return dialRetrySafetyH3(server.address)(ctx, tlsConfig, quicConfig)
			},
		},
		h2Fallback:    h2,
		fallbackDelay: 20 * time.Millisecond,
		broken:        make(map[string]http3BrokenEntry),
	}
	t.Cleanup(func() { _ = transport.Close() })

	// A POST is not idempotent, so the transport must not race both legs: an identity verdict has
	// to end the attempt rather than start a downgrade.
	request, err := http.NewRequest(http.MethodPost, "https://"+server.address+"/identity",
		strings.NewReader("payload"))
	require.NoError(t, err)
	response, roundTripErr := transport.RoundTrip(request)
	if response != nil {
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
	}
	broken := transport.h3Broken(server.address)
	t.Logf("generic HTTP identity failure: err=%v h3Broken=%v h2FallbackCalls=%d",
		roundTripErr, broken, h2.calls.Load())
	require.Error(t, roundTripErr, "the request must fail: the certificate is not trusted")
	require.True(t, IsH3IdentityFailure(roundTripErr),
		"the failure must still be recognisable as an identity verdict")
	require.False(t, broken,
		"an identity failure must not arm the HTTP/3 broken ladder: that would postpone the next "+
			"legitimate attempt for 5s..5min")
	require.Zero(t, h2.calls.Load(),
		"an identity failure must not start the HTTP/2 leg: the same peer would refuse it too")
}
