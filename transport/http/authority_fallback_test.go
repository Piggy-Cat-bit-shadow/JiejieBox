package http

import (
	"context"
	stdhttp "net/http"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

func TestNewClientWithTLSCentralAuthorityFallback(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		server      option.ServerOptions
		tlsOptions  option.OutboundTLSOptions
		options     ClientOptions
		wantAuth    string
		wantRequest string
	}{
		{
			name:       "TLS server name overrides default port server address",
			server:     option.ServerOptions{Server: "192.0.2.1", ServerPort: 443},
			tlsOptions: option.OutboundTLSOptions{Enabled: true, Insecure: true, ServerName: "sni.example"},
			wantAuth:   "sni.example",
		},
		{
			name:       "TLS server name keeps nondefault port",
			server:     option.ServerOptions{Server: "192.0.2.1", ServerPort: 8443},
			tlsOptions: option.OutboundTLSOptions{Enabled: true, Insecure: true, ServerName: "sni.example"},
			wantAuth:   "sni.example:8443",
		},
		{
			name:       "TLS IPv6 server name is bracketed",
			server:     option.ServerOptions{Server: "192.0.2.1", ServerPort: 443},
			tlsOptions: option.OutboundTLSOptions{Enabled: true, Insecure: true, ServerName: "2001:db8::1"},
			wantAuth:   "[2001:db8::1]",
		},
		{
			name:       "TLS without server name uses server address default port omitted",
			server:     option.ServerOptions{Server: "192.0.2.1", ServerPort: 443},
			tlsOptions: option.OutboundTLSOptions{Enabled: true, Insecure: true},
			wantAuth:   "192.0.2.1",
		},
		{
			name:     "plaintext default port omitted",
			server:   option.ServerOptions{Server: "192.0.2.1", ServerPort: 80},
			wantAuth: "192.0.2.1",
		},
		{
			name:     "plaintext 443 is nondefault",
			server:   option.ServerOptions{Server: "192.0.2.1", ServerPort: 443},
			wantAuth: "192.0.2.1:443",
		},
		{
			name:       "explicit authority wins over TLS server name",
			server:     option.ServerOptions{Server: "192.0.2.1", ServerPort: 443},
			tlsOptions: option.OutboundTLSOptions{Enabled: true, Insecure: true, ServerName: "sni.example"},
			options:    ClientOptions{Authority: "explicit.example:9443"},
			wantAuth:   "explicit.example:9443",
		},
		{
			name:        "explicit Host header wins at request authority",
			server:      option.ServerOptions{Server: "192.0.2.1", ServerPort: 443},
			tlsOptions:  option.OutboundTLSOptions{Enabled: true, Insecure: true, ServerName: "sni.example"},
			options:     ClientOptions{Headers: stdhttp.Header{"Host": {"host.example"}}},
			wantAuth:    "sni.example",
			wantRequest: "host.example",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			options := testCase.options
			options.Version = 1
			client, err := NewClientWithTLS(context.Background(), logger.NOP(), N.SystemDialer, testCase.server, testCase.tlsOptions, options)
			require.NoError(t, err)
			t.Cleanup(func() { _ = client.Close() })
			require.Equal(t, testCase.wantAuth, client.authorityOverride)
			wantRequest := testCase.wantRequest
			if wantRequest == "" {
				wantRequest = testCase.wantAuth
			}
			require.Equal(t, wantRequest, client.authority())
		})
	}
}
