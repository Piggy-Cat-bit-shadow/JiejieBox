package v2raywebsocket

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	boxtls "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

type hostFallbackTLSConfig struct {
	serverName string
	nextProtos []string
}

func (c *hostFallbackTLSConfig) ServerName() string              { return c.serverName }
func (c *hostFallbackTLSConfig) SetServerName(serverName string) { c.serverName = serverName }
func (c *hostFallbackTLSConfig) NextProtos() []string            { return c.nextProtos }
func (c *hostFallbackTLSConfig) SetNextProtos(nextProto []string) {
	c.nextProtos = nextProto
}
func (c *hostFallbackTLSConfig) HandshakeTimeout() time.Duration   { return 0 }
func (c *hostFallbackTLSConfig) SetHandshakeTimeout(time.Duration) {}
func (c *hostFallbackTLSConfig) STDConfig() (*boxtls.STDConfig, error) {
	return &boxtls.STDConfig{}, nil
}
func (c *hostFallbackTLSConfig) Client(net.Conn) (boxtls.Conn, error) {
	return nil, errors.New("not used by NewClient")
}
func (c *hostFallbackTLSConfig) Clone() boxtls.Config { return c }

func TestNewClientHostUsesTLSServerNameFallback(t *testing.T) {
	const serverAddress = "192.0.2.1:443"

	testCases := []struct {
		name       string
		headers    badoption.HTTPHeader
		tlsConfig  boxtls.Config
		wantHost   string
		wantScheme string
	}{
		{
			name:       "explicit Host header wins over TLS server name",
			headers:    badoption.HTTPHeader{"Host": {"explicit.example"}},
			tlsConfig:  &hostFallbackTLSConfig{serverName: "sni.example"},
			wantHost:   "explicit.example",
			wantScheme: "wss",
		},
		{
			name:       "TLS server name domain replaces the server address",
			tlsConfig:  &hostFallbackTLSConfig{serverName: "sni.example"},
			wantHost:   "sni.example",
			wantScheme: "wss",
		},
		{
			name:       "TLS server name IPv4 replaces the server address",
			tlsConfig:  &hostFallbackTLSConfig{serverName: "203.0.113.10"},
			wantHost:   "203.0.113.10",
			wantScheme: "wss",
		},
		{
			name:       "TLS server name IPv6 is bracketed",
			tlsConfig:  &hostFallbackTLSConfig{serverName: "2001:db8::1"},
			wantHost:   "[2001:db8::1]",
			wantScheme: "wss",
		},
		{
			name:       "empty TLS server name keeps the server address",
			tlsConfig:  &hostFallbackTLSConfig{},
			wantHost:   serverAddress,
			wantScheme: "wss",
		},
		{
			name:       "no TLS config keeps the server address and ws scheme",
			tlsConfig:  nil,
			wantHost:   serverAddress,
			wantScheme: "ws",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			transport, err := NewClient(
				context.Background(),
				nil,
				M.ParseSocksaddr(serverAddress),
				option.V2RayWebsocketOptions{Path: "/ws", Headers: testCase.headers},
				testCase.tlsConfig,
			)
			require.NoError(t, err)
			client, isClient := transport.(*Client)
			require.True(t, isClient)
			require.Equal(t, testCase.wantHost, client.requestURL.Host)
			require.Equal(t, testCase.wantScheme, client.requestURL.Scheme)
			require.Empty(t, client.headers.Get("Host"), "Host belongs in requestURL.Host, not the header map")
		})
	}
}
