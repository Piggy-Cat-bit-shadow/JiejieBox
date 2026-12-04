package v2rayxhttp

// lx: P3 X03 鈥?request/config parity with the reference client.
//
// Four small deltas were found by diffing the request this transport puts on the
// wire against what Xray's splithttp dialer sends (reference:
// transport/internet/splithttp/config.go GetRequestHeader/FillPacketRequest and
// dialer.go's requestURL construction):
//
//  1. the reference masquerades as a Chrome fetch request by DEFAULT (UA plus
//     Sec-CH-UA/Sec-Fetch/Priority/DNT and the cache headers), and a `headers`
//     entry whose User-Agent is one of the special values chrome/firefox/safari/
//     edge/curl/golang selects a profile. This transport sent no such headers at
//     all unless the operator listed each one;
//  2. a packet-up POST body carries NO Content-Type in the reference. This
//     transport stamped application/octet-stream on it;
//  3. the default Host header (no `host`, no TLS SNI) is the server ADDRESS with
//     no port in the reference; this transport used host:port;
//  4. the default session id is a v4 UUID in the reference (google/uuid
//     NewString sets the version and variant bits); this transport drew 16
//     random bytes and only formatted them like a UUID.
//
// Each test below is the red/green fixture for one of the four. The expected
// header set is Xray's `fetch` variant, written out rather than imported so a
// future reference change shows up as a test change.

import (
	"context"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// uaHeader is the one-entry `headers` map a special-value test needs.
func uaHeader(value string) badoption.HTTPHeader {
	return badoption.HTTPHeader{"User-Agent": badoption.Listable[string]{value}}
}

// newParityClient builds a production-shaped Client without a live transport:
// nil TLS selects the HTTP/1.1 branch, and no request is issued here.
func newParityClient(t *testing.T, serverAddr string, options option.V2RayXHTTPOptions) *Client {
	t.Helper()
	transport, err := NewClient(context.Background(), N.SystemDialer, M.ParseSocksaddr(serverAddr), options, nil)
	if err != nil {
		t.Fatalf("NewClient(%s): %v", serverAddr, err)
	}
	client, isClient := transport.(*Client)
	if !isClient {
		t.Fatalf("NewClient returned %T", transport)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func requestFor(t *testing.T, client *Client) *http.Request {
	t.Helper()
	request, err := client.newRequest(context.Background(), http.MethodPost, "session", "1", nil)
	if err != nil {
		t.Fatalf("newRequest: %v", err)
	}
	return request
}

// rawHeader reads a header by its LITERAL map key. The reference writes the
// client hints and DNT with `header["Sec-CH-UA"] = ...` / `header["DNT"] = ...`
// (browser.go uses map assignment, not Set), so the stored key is not the MIME
// canonical form and http.Header.Get 鈥?which canonicalizes the lookup 鈥?would
// report an empty value for a header that IS on the wire (HTTP/2 lowercases
// every name, so the exact casing never reaches the peer either way).
func rawHeader(header http.Header, name string) string {
	if values := header[name]; len(values) > 0 {
		return values[0]
	}
	return ""
}

// TestDefaultRequestHeadersMasqueradeAsChrome pins the reference's default
// header set for the `fetch` variant (common/utils/browser.go
// applyMasqueradedHeaders + TryDefaultHeadersWith).
func TestDefaultRequestHeadersMasqueradeAsChrome(t *testing.T) {
	client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{Mode: modePacketUp})
	request := requestFor(t, client)

	userAgent := request.Header.Get("User-Agent")
	if !strings.HasPrefix(userAgent, "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/") ||
		!strings.HasSuffix(userAgent, " Safari/537.36") {
		t.Fatalf("default User-Agent = %q, want the reference's Windows Chrome string", userAgent)
	}
	clientHints := rawHeader(request.Header, "Sec-CH-UA")
	if !strings.Contains(clientHints, `"Chromium";v="`) || !strings.Contains(clientHints, `"Google Chrome";v="`) {
		t.Fatalf("Sec-CH-UA = %q, want the greased Chromium/Google Chrome brand list", clientHints)
	}
	if got := rawHeader(request.Header, "Sec-CH-UA-Mobile"); got != "?0" {
		t.Fatalf("Sec-CH-UA-Mobile = %q, want ?0", got)
	}
	if got := rawHeader(request.Header, "Sec-CH-UA-Platform"); got != `"Windows"` {
		t.Fatalf("Sec-CH-UA-Platform = %q, want %q", got, `"Windows"`)
	}
	if got := rawHeader(request.Header, "DNT"); got != "1" {
		t.Fatalf("DNT = %q, want 1", got)
	}
	if got := request.Header.Get("Accept-Language"); got != "en-US,en;q=0.9" {
		t.Fatalf("Accept-Language = %q, want en-US,en;q=0.9", got)
	}
	// The `fetch` variant of the masquerade.
	for header, want := range map[string]string{
		"Sec-Fetch-Mode": "cors",
		"Sec-Fetch-Dest": "empty",
		"Sec-Fetch-Site": "same-origin",
		"Priority":       "u=1, i",
		"Cache-Control":  "no-cache",
		"Pragma":         "no-cache",
		"Accept":         "*/*",
	} {
		if got := request.Header.Get(header); got != want {
			t.Fatalf("%s = %q, want %q", header, got, want)
		}
	}
}

// TestRequestHeaderUASpecialValues pins the special-value profile selection: the
// value of a configured User-Agent is a browser name, and the transport replaces
// it with that browser's coherent header set. "golang" is the escape hatch that
// removes the header so net/http's own default is used (browser.go Del).
func TestRequestHeaderUASpecialValues(t *testing.T) {
	t.Run("chrome", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("chrome"),
		})
		request := requestFor(t, client)
		if got := request.Header.Get("User-Agent"); !strings.Contains(got, "Chrome/") {
			t.Fatalf("User-Agent = %q, want the generated Chrome UA", got)
		}
		if got := rawHeader(request.Header, "Sec-CH-UA-Mobile"); got != "?0" {
			t.Fatalf("Sec-CH-UA-Mobile = %q, want ?0", got)
		}
	})
	t.Run("firefox", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("firefox"),
		})
		request := requestFor(t, client)
		userAgent := request.Header.Get("User-Agent")
		if !strings.Contains(userAgent, "Gecko/20100101 Firefox/") {
			t.Fatalf("User-Agent = %q, want the generated Firefox UA", userAgent)
		}
		if got := rawHeader(request.Header, "DNT"); got != "1" {
			t.Fatalf("DNT = %q, want 1", got)
		}
		if got := request.Header.Get("Accept-Language"); got != "en-US,en;q=0.5" {
			t.Fatalf("Accept-Language = %q, want en-US,en;q=0.5", got)
		}
		// Firefox has no client hints in the reference's masquerade.
		if got := rawHeader(request.Header, "Sec-CH-UA"); got != "" {
			t.Fatalf("Sec-CH-UA = %q, want none for Firefox", got)
		}
	})
	t.Run("safari", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("safari"),
		})
		request := requestFor(t, client)
		if got := request.Header.Get("User-Agent"); !strings.Contains(got, "Version/") || !strings.Contains(got, "Safari/605.1.15") {
			t.Fatalf("User-Agent = %q, want the generated Safari UA", got)
		}
		if got := request.Header.Get("Accept-Language"); got != "en-US,en;q=0.9" {
			t.Fatalf("Accept-Language = %q, want en-US,en;q=0.9", got)
		}
	})
	t.Run("edge", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("edge"),
		})
		request := requestFor(t, client)
		userAgent := request.Header.Get("User-Agent")
		if !strings.Contains(userAgent, "Edg/") || !strings.Contains(userAgent, "Chrome/") {
			t.Fatalf("User-Agent = %q, want the generated Edge UA", userAgent)
		}
		if got := rawHeader(request.Header, "Sec-CH-UA"); !strings.Contains(got, `"Microsoft Edge";v="`) {
			t.Fatalf("Sec-CH-UA = %q, want the Edge brand", got)
		}
	})
	t.Run("curl", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("curl"),
		})
		request := requestFor(t, client)
		if got := request.Header.Get("User-Agent"); !strings.HasPrefix(got, "curl/") {
			t.Fatalf("User-Agent = %q, want the generated curl UA", got)
		}
		// curl returns early in the reference: no Accept-Language, no fetch headers.
		if got := request.Header.Get("Accept-Language"); got != "" {
			t.Fatalf("Accept-Language = %q, want none for curl", got)
		}
	})
	t.Run("golang", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("golang"),
		})
		request := requestFor(t, client)
		if values := request.Header.Values("User-Agent"); len(values) != 0 {
			t.Fatalf("User-Agent = %v, want the header removed for the golang special value", values)
		}
	})
	t.Run("explicit value passes through", func(t *testing.T) {
		client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{
			Mode:    modePacketUp,
			Headers: uaHeader("custom-agent/1.0"),
		})
		request := requestFor(t, client)
		if got := request.Header.Get("User-Agent"); got != "custom-agent/1.0" {
			t.Fatalf("User-Agent = %q, want the operator's literal value", got)
		}
		if got := rawHeader(request.Header, "Sec-CH-UA"); got != "" {
			t.Fatalf("Sec-CH-UA = %q, want none for a literal User-Agent", got)
		}
	})
}

// TestPacketUpUploadPostHasNoContentType pins the reference's FillPacketRequest:
// the body placement sets Content-Length and GetBody and NOTHING else. The old
// application/octet-stream was this transport's own invention and a CDN-visible
// difference from every other XHTTP client.
func TestPacketUpUploadPostHasNoContentType(t *testing.T) {
	client := newParityClient(t, "example.com:443", option.V2RayXHTTPOptions{Mode: modePacketUp})
	request := requestFor(t, client)

	payload := []byte("upload payload")
	client.applyUplinkData(request, payload)

	if got := request.Header.Get("Content-Type"); got != "" {
		t.Fatalf("packet-up Content-Type = %q, want no Content-Type header", got)
	}
	if request.ContentLength != int64(len(payload)) {
		t.Fatalf("ContentLength = %d, want %d", request.ContentLength, len(payload))
	}
	if request.GetBody == nil {
		t.Fatal("GetBody is nil: a GOAWAY replay needs the bounded payload")
	}
}

// TestDefaultHostHeaderOmitsPort pins the reference's requestURL.Host fallback:
// the configured host, else the TLS SNI, else the server ADDRESS (no port). The
// port is appended only by the browser dialer, which is not built here.
func TestDefaultHostHeaderOmitsPort(t *testing.T) {
	cases := []struct {
		name       string
		serverAddr string
		options    option.V2RayXHTTPOptions
		want       string
	}{
		{
			name:       "ipv4 address with a non-standard port",
			serverAddr: "127.0.0.1:8443",
			want:       "127.0.0.1",
		},
		{
			name:       "domain address",
			serverAddr: "example.com:8443",
			want:       "example.com",
		},
		{
			name:       "ipv6 literal keeps its brackets",
			serverAddr: "[2001:db8::1]:8443",
			want:       "[2001:db8::1]",
		},
		{
			name:       "explicit host is verbatim, port included",
			serverAddr: "example.com:8443",
			options:    option.V2RayXHTTPOptions{Host: "front.example:9443"},
			want:       "front.example:9443",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			testCase.options.Mode = modePacketUp
			client := newParityClient(t, testCase.serverAddr, testCase.options)
			request := requestFor(t, client)
			if request.Host != testCase.want {
				t.Fatalf("Host = %q, want %q", request.Host, testCase.want)
			}
		})
	}
}

// TestSessionIDIsUUIDv4 pins the version and variant nibbles the reference's
// uuid.New() sets. A merely UUID-SHAPED string is not a v4 UUID, and a server
// that validates the session id would reject it.
func TestSessionIDIsUUIDv4(t *testing.T) {
	seen := make(map[string]struct{}, 256)
	for i := 0; i < 256; i++ {
		id := newUUIDSessionID()
		if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
			t.Fatalf("session id %q is not in the dashed 8-4-4-4-12 form", id)
		}
		raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
		if err != nil {
			t.Fatalf("session id %q is not hex: %v", id, err)
		}
		if version := raw[6] >> 4; version != 4 {
			t.Fatalf("session id %q has UUID version %d, want 4", id, version)
		}
		if variant := raw[8] >> 6; variant != 2 {
			t.Fatalf("session id %q has UUID variant %d, want 2 (RFC 4122)", id, variant)
		}
		seen[id] = struct{}{}
	}
	if len(seen) < 250 {
		t.Fatalf("only %d distinct ids in 256 draws: the generator is not random", len(seen))
	}
}
