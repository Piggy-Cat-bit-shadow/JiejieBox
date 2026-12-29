package transport

import (
	"net/http"
	"testing"
)

func TestHTTPSDestinationHost(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		hostHeader    string
		tlsServerName string
		server        string
		port          uint16
		want          string
	}{
		// Explicit Host is already an authority: preserve it verbatim, including a port.
		{"explicit host preserved with nondefault transport port", "dns.example", "sni.example", "192.0.2.1", 8443, "dns.example"},
		{"explicit host with port is not double appended", "dns.example:8443", "", "192.0.2.1", 8443, "dns.example:8443"},
		{"explicit bracketed IPv6 host preserved verbatim", "[2001:db8::1]:8443", "", "192.0.2.1", 8443, "[2001:db8::1]:8443"},
		{"explicit host wins over SNI and server", "explicit.example", "sni.example", "server.example", 443, "explicit.example"},
		{"explicit mapped IPv6 host preserved verbatim", "::ffff:192.0.2.1", "", "192.0.2.1", 8443, "::ffff:192.0.2.1"},

		// No explicit Host: SNI fallback is formatted by the shared helper.
		{"SNI domain default port", "", "sni.example", "192.0.2.1", 443, "sni.example"},
		{"SNI domain nondefault port", "", "sni.example", "192.0.2.1", 8443, "sni.example:8443"},
		{"SNI native IPv6 default port", "", "2001:db8::1", "192.0.2.1", 443, "[2001:db8::1]"},
		{"SNI native IPv6 nondefault port", "", "2001:db8::1", "192.0.2.1", 8443, "[2001:db8::1]:8443"},
		{"SNI mapped IPv6 is unwrapped", "", "::ffff:192.0.2.1", "2001:db8::1", 443, "192.0.2.1"},
		{"SNI mapped IPv6 nondefault port", "", "::ffff:192.0.2.1", "2001:db8::1", 8443, "192.0.2.1:8443"},

		// No Host or SNI: server fallback uses the same shared formatting.
		{"server domain default port", "", "", "dns.example", 443, "dns.example"},
		{"server domain nondefault port", "", "", "dns.example", 8443, "dns.example:8443"},
		{"server domain zero port", "", "", "dns.example", 0, "dns.example"},
		{"server IPv4 default port", "", "", "192.0.2.1", 443, "192.0.2.1"},
		{"server IPv4 nondefault port", "", "", "192.0.2.1", 8443, "192.0.2.1:8443"},
		{"server native IPv6 default port", "", "", "2001:db8::1", 443, "[2001:db8::1]"},
		{"server native IPv6 zero port", "", "", "2001:db8::1", 0, "[2001:db8::1]"},
		{"server native IPv6 nondefault port", "", "", "2001:db8::1", 8443, "[2001:db8::1]:8443"},
		{"server mapped IPv6 is unwrapped", "", "", "::ffff:192.0.2.1", 8443, "192.0.2.1:8443"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			headers := make(http.Header)
			if testCase.hostHeader != "" {
				headers.Set("Host", testCase.hostHeader)
			}
			if got := httpsDestinationHost(headers, testCase.tlsServerName, testCase.server, testCase.port); got != testCase.want {
				t.Fatalf("httpsDestinationHost(%q, %q, %q, %d) = %q, want %q",
					testCase.hostHeader, testCase.tlsServerName, testCase.server, testCase.port, got, testCase.want)
			}
			if testCase.hostHeader != "" && headers.Get("Host") != "" {
				t.Fatalf("explicit Host header was not removed from request headers")
			}
		})
	}
}
