package v2raygrpclite

import (
	"context"
	"testing"

	boxtls "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestClientHostFormattingWithTLSServerName(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		server     string
		serverName string
		useTLS     bool
		wantHost   string
	}{
		{
			name:       "server name omits server port",
			server:     "192.0.2.1:8443",
			serverName: "sni.example",
			useTLS:     true,
			wantHost:   "sni.example",
		},
		{
			name:       "IPv6 server name bracketed without port",
			server:     "192.0.2.1:8443",
			serverName: "2001:db8::1",
			useTLS:     true,
			wantHost:   "[2001:db8::1]",
		},
		{
			name:     "no TLS keeps server address with port",
			server:   "192.0.2.1:8443",
			wantHost: "192.0.2.1:8443",
		},
		{
			name:     "TLS without server name keeps server address with port",
			server:   "192.0.2.1:8443",
			useTLS:   true,
			wantHost: "192.0.2.1:8443",
		},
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
			transport := NewClient(context.Background(), N.SystemDialer, M.ParseSocksaddr(testCase.server), option.V2RayGRPCOptions{}, tlsConfig)
			client, ok := transport.(*Client)
			require.True(t, ok)
			require.Equal(t, testCase.wantHost, client.host)
		})
	}
}
