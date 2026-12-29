package openvpn

import "testing"

func TestOpenVPNDNSURLHost(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		serverName string
		port       uint16
		want       string
	}{
		{"domain default port", "dns.example", 443, "dns.example"},
		{"domain nondefault port", "dns.example", 8443, "dns.example:8443"},
		{"domain zero port has no suffix", "dns.example", 0, "dns.example"},
		{"ipv4 default port", "192.0.2.1", 443, "192.0.2.1"},
		{"ipv4 nondefault port", "192.0.2.1", 8443, "192.0.2.1:8443"},
		{"native IPv6 default port", "2001:db8::1", 443, "[2001:db8::1]"},
		{"native IPv6 nondefault port", "2001:db8::1", 8443, "[2001:db8::1]:8443"},
		{"mapped IPv6 unwrapped at default port", "::ffff:192.0.2.1", 443, "192.0.2.1"},
		{"mapped IPv6 unwrapped at nondefault port", "::ffff:192.0.2.1", 8443, "192.0.2.1:8443"},
		{"mapped IPv6 unwrapped at zero port", "::ffff:192.0.2.1", 0, "192.0.2.1"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := openVPNDNSURLHost(testCase.serverName, testCase.port); got != testCase.want {
				t.Fatalf("openVPNDNSURLHost(%q, %d) = %q, want %q", testCase.serverName, testCase.port, got, testCase.want)
			}
		})
	}
}
