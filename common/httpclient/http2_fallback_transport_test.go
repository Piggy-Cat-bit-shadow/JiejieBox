package httpclient

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

// TestHTTP2FallbackMarkingExpires pins the bound on the HTTP/1.1 verdict.
//
// Without it an authority that once answered ALPN without h2 is remembered as HTTP/1.1-only for the
// life of the process: a fleet rollout, a load balancer moving this client to an HTTP/2-capable
// node, or a config fix would never be noticed. The marking is a retry cadence, not a verdict.
func TestHTTP2FallbackMarkingExpires(t *testing.T) {
	transport := &http2FallbackTransport{fallbackAuthority: make(map[string]time.Time)}
	const authority = "expiring.example:443"

	transport.markH2Fallback(authority)
	if !transport.isH2Fallback(authority) {
		t.Fatal("a fresh marking must be honoured")
	}

	// Age the marking beyond the interval: the next read must both answer "probe again" and drop it.
	transport.fallbackAccess.Lock()
	transport.fallbackAuthority[authority] = time.Now().Add(-h2FallbackRetryInterval - time.Second)
	transport.fallbackAccess.Unlock()

	if transport.isH2Fallback(authority) {
		t.Fatal("an expired marking must not keep the authority on HTTP/1.1")
	}
	transport.fallbackAccess.RLock()
	remaining := len(transport.fallbackAuthority)
	transport.fallbackAccess.RUnlock()
	if remaining != 0 {
		t.Fatalf("an expired marking must be forgotten, %d entries left", remaining)
	}

	// And the authority is usable again: a new marking behaves like the first one.
	transport.markH2Fallback(authority)
	if !transport.isH2Fallback(authority) {
		t.Fatal("re-marking after expiry must work")
	}
}

func TestHTTP2FallbackAuthorityIsolation(t *testing.T) {
	transport := &http2FallbackTransport{fallbackAuthority: make(map[string]time.Time)}

	transport.markH2Fallback("a.example:443")
	if !transport.isH2Fallback("a.example:443") {
		t.Fatal("a.example:443 should be marked")
	}
	if transport.isH2Fallback("b.example:443") {
		t.Fatal("b.example:443 must remain unmarked after marking a.example")
	}

	transport.markH2Fallback("b.example:443")
	if !transport.isH2Fallback("b.example:443") {
		t.Fatal("b.example:443 should be marked after explicit mark")
	}
	if !transport.isH2Fallback("a.example:443") {
		t.Fatal("a.example:443 mark must survive marking another authority")
	}
}

func TestHTTP2FallbackEmptyAuthorityNoOp(t *testing.T) {
	transport := &http2FallbackTransport{fallbackAuthority: make(map[string]time.Time)}

	transport.markH2Fallback("")
	if len(transport.fallbackAuthority) != 0 {
		t.Fatalf("empty authority must not be stored, got %d entries", len(transport.fallbackAuthority))
	}
	if transport.isH2Fallback("") {
		t.Fatal("isH2Fallback must be false for empty authority")
	}
}

type fallbackCountingBody struct {
	closes atomic.Int64
}

func (b *fallbackCountingBody) Read([]byte) (int, error) { return 0, io.EOF }

func (b *fallbackCountingBody) Close() error {
	b.closes.Add(1)
	return nil
}

// A closed fallback must stop accepting requests before any transport is reached. The body has not
// been handed to a transport, so the refusal releases it exactly once.
func TestHTTP2FallbackClosedTransportDoesNotDialAndReleasesBody(t *testing.T) {
	var h2Calls, h1Calls atomic.Int64
	transport := &http2FallbackTransport{
		h2Transport: &http2.Transport{
			DialTLSContext: func(context.Context, string, string, *stdTLS.Config) (net.Conn, error) {
				h2Calls.Add(1)
				return nil, errHTTP2Fallback
			},
		},
		h1Transport: &http1Transport{transport: &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				h1Calls.Add(1)
				return nil, errors.New("h1 dial must not run")
			},
		}},
		fallbackAuthority: make(map[string]time.Time),
	}
	transport.closed.Store(true)

	body := &fallbackCountingBody{}
	request, err := http.NewRequest(http.MethodPost, "https://closed.example/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Body = body

	_, err = transport.RoundTrip(request)
	if !errors.Is(err, errTransportClosed) {
		t.Fatalf("error=%v, want errTransportClosed", err)
	}
	if h2Calls.Load() != 0 || h1Calls.Load() != 0 {
		t.Fatalf("closed transport dialed: h2=%d h1=%d", h2Calls.Load(), h1Calls.Load())
	}
	if body.closes.Load() != 1 {
		t.Fatalf("untouched body closes=%d, want 1", body.closes.Load())
	}
}

// A request already inside HTTP/2 may fail with the ALPN sentinel while Close lands. The downgrade
// entry must observe the close instead of starting an HTTP/1 leg, and Close must not wait for the
// blocked dial.
func TestHTTP2FallbackDoesNotDowngradeAfterClose(t *testing.T) {
	dialStarted := make(chan struct{})
	releaseDial := make(chan struct{})
	var h1Calls atomic.Int64
	transport := &http2FallbackTransport{
		h2Transport: &http2.Transport{
			DialTLSContext: func(context.Context, string, string, *stdTLS.Config) (net.Conn, error) {
				close(dialStarted)
				<-releaseDial
				return nil, errHTTP2Fallback
			},
		},
		h1Transport: &http1Transport{transport: &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				h1Calls.Add(1)
				return nil, errors.New("h1 dial must not run")
			},
		}},
		fallbackAuthority: make(map[string]time.Time),
	}

	body := &fallbackCountingBody{}
	request, err := http.NewRequest(http.MethodPost, "https://fallback.example/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Body = body
	type result struct {
		response *http.Response
		err      error
	}
	done := make(chan result, 1)
	go func() {
		response, roundTripErr := transport.RoundTrip(request)
		done <- result{response: response, err: roundTripErr}
	}()

	select {
	case <-dialStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the HTTP/2 dial never started")
	}
	closeStarted := time.Now()
	if err := transport.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(closeStarted); elapsed > time.Second {
		t.Fatalf("Close waited for the in-flight dial: %s", elapsed)
	}
	close(releaseDial)

	select {
	case outcome := <-done:
		if outcome.response != nil {
			_ = outcome.response.Body.Close()
		}
		if !errors.Is(outcome.err, errHTTP2Fallback) || !errors.Is(outcome.err, errTransportClosed) {
			t.Fatalf("error=%v, want ALPN failure carrying errTransportClosed", outcome.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not return after Close")
	}
	if h1Calls.Load() != 0 {
		t.Fatalf("HTTP/1 downgrade dialed after Close: %d", h1Calls.Load())
	}
	if body.closes.Load() != 1 {
		t.Fatalf("untouched body closes=%d, want 1", body.closes.Load())
	}
}

// If the ALPN downgrade cannot rebuild the request body, RoundTrip returns the
// GetBody error without giving that body to either transport. RoundTripper owns
// the body on every error path, so the original must still be closed exactly
// once instead of leaking a one-shot pipe or file.
func TestHTTP2FallbackReplayFailureClosesOriginalBody(t *testing.T) {
	var h2Calls, h1Calls atomic.Int64
	transport := &http2FallbackTransport{
		h2Transport: &http2.Transport{
			DialTLSContext: func(context.Context, string, string, *stdTLS.Config) (net.Conn, error) {
				h2Calls.Add(1)
				return nil, errHTTP2Fallback
			},
		},
		h1Transport: &http1Transport{transport: &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				h1Calls.Add(1)
				return nil, errors.New("h1 dial must not run")
			},
		}},
		fallbackAuthority: make(map[string]time.Time),
	}

	body := &fallbackCountingBody{}
	request, err := http.NewRequest(http.MethodPost, "https://fallback.example/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Body = body
	replayErr := errors.New("body replay unavailable")
	request.GetBody = func() (io.ReadCloser, error) { return nil, replayErr }

	_, err = transport.RoundTrip(request)
	if !errors.Is(err, errHTTP2Fallback) || !errors.Is(err, replayErr) {
		t.Fatalf("error=%v, want ALPN fallback carrying the GetBody error", err)
	}
	if h2Calls.Load() != 1 || h1Calls.Load() != 0 {
		t.Fatalf("dial calls h2=%d h1=%d, want h2=1 h1=0", h2Calls.Load(), h1Calls.Load())
	}
	if body.closes.Load() != 1 {
		t.Fatalf("unreplayed body closes=%d, want 1", body.closes.Load())
	}
}
