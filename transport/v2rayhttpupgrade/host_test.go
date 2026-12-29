package v2rayhttpupgrade

import (
	"context"
	"testing"

	boxtls "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func TestNewClientHostSelection(t *testing.T) {
	const serverAddress = "192.0.2.1:443"
	for _, testCase := range []struct {
		name       string
		explicit   string
		serverName string
		useTLS     bool
		wantHost   string
	}{
		{"explicit Host wins over SNI", "explicit.example", "sni.example", true, "explicit.example"},
		{"SNI domain replaces server address", "", "sni.example", true, "sni.example"},
		{"native IPv6 SNI bracketed", "", "2001:db8::1", true, "[2001:db8::1]"},
		{"mapped IPv6 SNI unwrapped", "", "::ffff:192.0.2.1", true, "192.0.2.1"},
		{"TLS without SNI uses server address", "", "", true, serverAddress},
		{"no TLS uses server address", "", "", false, serverAddress},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var tlsConfig boxtls.Config
			if testCase.useTLS {
				var err error
				tlsConfig, err = boxtls.NewSTDClient(context.Background(), logger.NOP(), "", option.OutboundTLSOptions{
					Enabled:    true,
					ServerName: testCase.serverName,
					Insecure:   true,
				})
				require.NoError(t, err)
			}
			client, err := NewClient(context.Background(), nil, M.ParseSocksaddr(serverAddress),
				option.V2RayHTTPUpgradeOptions{Path: "/", Host: testCase.explicit}, tlsConfig)
			require.NoError(t, err)
			require.Equal(t, testCase.wantHost, client.host)
		})
	}
}
