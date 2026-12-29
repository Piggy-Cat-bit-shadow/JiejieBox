package badhttp

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormatHost(t *testing.T) {
	for _, testCase := range []struct {
		host string
		want string
	}{
		{"example.com", "example.com"},
		{"192.0.2.1", "192.0.2.1"},
		{"2001:db8::1", "[2001:db8::1]"},
		{"::ffff:192.0.2.1", "192.0.2.1"},
	} {
		require.Equal(t, testCase.want, FormatHost(testCase.host), "FormatHost(%q)", testCase.host)
	}
}

func TestFormatHostPort(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		host        string
		port        uint16
		defaultPort uint16
		want        string
	}{
		{"domain tls default", "example.com", 443, 443, "example.com"},
		{"domain tls nondefault", "example.com", 8443, 443, "example.com:8443"},
		{"ipv4 http default", "192.0.2.1", 80, 80, "192.0.2.1"},
		{"ipv4 http 443 nondefault", "192.0.2.1", 443, 80, "192.0.2.1:443"},
		{"ipv6 tls default", "2001:db8::1", 443, 443, "[2001:db8::1]"},
		{"ipv6 tls nondefault", "2001:db8::1", 8443, 443, "[2001:db8::1]:8443"},
		{"ipv6 http default", "2001:db8::1", 80, 80, "[2001:db8::1]"},
		{"zero port", "2001:db8::1", 0, 443, "[2001:db8::1]"},
		{"mapped ipv4 nondefault", "::ffff:192.0.2.1", 443, 80, "192.0.2.1:443"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, FormatHostPort(testCase.host, testCase.port, testCase.defaultPort))
		})
	}
}
