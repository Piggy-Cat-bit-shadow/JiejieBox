package httpclient

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type redirectCapture struct {
	mu      sync.Mutex
	headers []http.Header
	hosts   []string
}

func (c *redirectCapture) record(r *http.Request) {
	c.mu.Lock()
	c.headers = append(c.headers, r.Header.Clone())
	c.hosts = append(c.hosts, r.Host)
	c.mu.Unlock()
}

func (c *redirectCapture) last(t *testing.T) (http.Header, string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.headers) == 0 {
		t.Fatal("the redirect target received no request")
	}
	return c.headers[len(c.headers)-1], c.hosts[len(c.hosts)-1]
}

// A static Authorization/Cookie configured on an HTTP client is for the
// configured endpoint. net/http strips those headers when a redirect crosses
// a host boundary; a ManagedTransport must not put them back on the redirected
// request. Non-sensitive custom headers still follow the standard copy rule.
func TestManagedTransportRedirectDoesNotLeakSensitiveHeaders(t *testing.T) {
	var initialCapture, targetCapture redirectCapture
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetCapture.record(r)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	_, targetPort, err := net.SplitHostPort(strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	redirectURL := "http://other.example:" + targetPort + "/final"
	initial := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		initialCapture.record(r)
		http.Redirect(w, r, redirectURL, http.StatusFound)
	}))
	defer initial.Close()

	dialer := &net.Dialer{}
	h1 := &http1Transport{transport: &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, splitErr := net.SplitHostPort(address)
			if splitErr == nil && host == "other.example" {
				address = net.JoinHostPort("127.0.0.1", port)
			}
			return dialer.DialContext(ctx, network, address)
		},
	}}
	transport := &ManagedTransport{
		headers: http.Header{
			"Authorization": {"Bearer top-secret"},
			"Cookie":        {"session=secret"},
			"X-Custom":      {"kept"},
		},
		host: "virtual.example",
		tag:  "redirect-test",
	}
	transport.epoch.Store(&transportEpoch{transport: h1})
	client := &http.Client{Transport: transport}
	response, err := client.Get(initial.URL + "/start")
	if err != nil {
		t.Fatalf("redirected GET: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("final status=%d, want 204", response.StatusCode)
	}

	initialHeaders, _ := initialCapture.last(t)
	if initialHeaders.Get("Authorization") != "Bearer top-secret" ||
		initialHeaders.Get("Cookie") != "session=secret" ||
		initialHeaders.Get("X-Custom") != "kept" {
		t.Fatalf("configured headers were not applied to the initial request: %v", initialHeaders)
	}
	targetHeaders, targetHost := targetCapture.last(t)
	if got := targetHeaders.Get("Authorization"); got != "" {
		t.Fatalf("cross-host redirect leaked Authorization=%q", got)
	}
	if got := targetHeaders.Get("Cookie"); got != "" {
		t.Fatalf("cross-host redirect leaked Cookie=%q", got)
	}
	if got := targetHeaders.Get("X-Custom"); got != "kept" {
		t.Fatalf("non-sensitive configured header was lost on redirect: %q", got)
	}
	if targetHost == "virtual.example" {
		t.Fatalf("the original Host override followed a cross-host redirect")
	}
	if !strings.HasPrefix(targetHost, "other.example:") {
		t.Fatalf("redirect Host=%q, want other.example host", targetHost)
	}
}

// The same-host control: preserving Authorization on a relative redirect is
// the standard library's redirect policy and must not regress.
func TestManagedTransportSameHostRedirectPreservesAuthorization(t *testing.T) {
	var capture redirectCapture
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		capture.record(r)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	transport := &ManagedTransport{
		headers: http.Header{"Authorization": {"Bearer top-secret"}, "X-Custom": {"kept"}},
		tag:     "same-host-redirect-test",
	}
	transport.epoch.Store(&transportEpoch{transport: &http1Transport{transport: &http.Transport{}}})
	client := &http.Client{Transport: transport}
	response, err := client.Get(server.URL + "/start")
	if err != nil {
		t.Fatalf("redirected GET: %v", err)
	}
	_ = response.Body.Close()
	headers, _ := capture.last(t)
	if got := headers.Get("Authorization"); got != "Bearer top-secret" {
		t.Fatalf("same-host redirect lost Authorization=%q", got)
	}
	if got := headers.Get("X-Custom"); got != "kept" {
		t.Fatalf("same-host redirect lost X-Custom=%q", got)
	}
}
