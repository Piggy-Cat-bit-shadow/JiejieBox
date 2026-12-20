package httpclient

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"testing"

	"golang.org/x/net/http2"
)

// A direct HTTP/2 transport has no HTTP/1.1 downgrade. A dial that fails before
// a stream exists still owns the request body and must release it exactly once.
func TestHTTP2TransportDialFailureReleasesBody(t *testing.T) {
	dialErr := errors.New("dial failed before stream")
	var h1DialCalls atomic.Int64
	transport := &http2Transport{
		h2Transport: &http2.Transport{
			DialTLSContext: func(context.Context, string, string, *stdTLS.Config) (net.Conn, error) {
				return nil, dialErr
			},
		},
		h1Transport: &http1Transport{transport: &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				h1DialCalls.Add(1)
				return nil, errors.New("h1 must not run")
			},
		}},
	}
	body := &fallbackCountingBody{}
	request, err := http.NewRequest(http.MethodPost, "https://h2-direct.example/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Body = body
	_, err = transport.RoundTrip(request)
	if !errors.Is(err, dialErr) {
		t.Fatalf("error=%v, want %v", err, dialErr)
	}
	if h1DialCalls.Load() != 0 {
		t.Fatalf("HTTP/1 fallback attempted: %d", h1DialCalls.Load())
	}
	if body.closes.Load() != 1 {
		t.Fatalf("direct HTTP/2 failed dial body closes=%d, want 1", body.closes.Load())
	}
}

// The unrelated HTTP/1.1 transport is the baseline: the standard library's
// transport closes the body on a failed dial.
func TestHTTP1TransportDialFailureReleasesBody(t *testing.T) {
	dialErr := errors.New("dial failed before request")
	transport := &http1Transport{transport: &http.Transport{
		DialTLSContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, dialErr
		},
	}}
	body := &fallbackCountingBody{}
	request, err := http.NewRequest(http.MethodPost, "https://h1.example/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Body = body
	_, err = transport.RoundTrip(request)
	if !errors.Is(err, dialErr) {
		t.Fatalf("error=%v, want %v", err, dialErr)
	}
	if body.closes.Load() != 1 {
		t.Fatalf("HTTP/1 failed dial body closes=%d, want 1", body.closes.Load())
	}
}
