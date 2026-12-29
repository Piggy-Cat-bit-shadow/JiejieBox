package v2rayhttp

import (
	"testing"

	M "github.com/sagernet/sing/common/metadata"
)

func TestDefaultHTTP1HostUsesSharedFormatHost(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		serverAddr string
		want       string
	}{
		{"domain", "proxy.example:443", "proxy.example"},
		{"IPv4", "192.0.2.1:443", "192.0.2.1"},
		{"native IPv6 bracketed", "[2001:db8::1]:443", "[2001:db8::1]"},
		{"mapped IPv6 unwrapped", "[::ffff:192.0.2.1]:8443", "192.0.2.1"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := defaultHTTP1Host(M.ParseSocksaddr(testCase.serverAddr)); got != testCase.want {
				t.Fatalf("defaultHTTP1Host(%q) = %q, want %q", testCase.serverAddr, got, testCase.want)
			}
		})
	}
}
