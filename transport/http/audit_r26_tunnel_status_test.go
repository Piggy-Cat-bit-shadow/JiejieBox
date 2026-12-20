//go:build with_quic

package http

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func auditR26H3Client(t *testing.T, address string) *Client {
	t.Helper()
	clientTLS, err := tls.NewSTDClient(t.Context(), logger.NOP(), "example.test",
		option.OutboundTLSOptions{
			Enabled:    true,
			ServerName: "example.test",
			Insecure:   true,
			ALPN:       []string{"h3"},
		})
	require.NoError(t, err)

	impl := &http3ClientImpl{
		dialer:     &connectedUDPDialer{},
		server:     M.ParseSocksaddr(address),
		authority:  address,
		tlsConfig:  clientTLS,
		transport:  &http3.Transport{EnableDatagrams: true, DisableCompression: true},
		quicConfig: &quic.Config{HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 60 * time.Second, EnableDatagrams: true},
	}
	impl.connectCandidate = impl.connectCandidateAt

	client := &Client{
		dialer:            &connectedUDPDialer{},
		http1Dialer:       &connectedUDPDialer{},
		authorityOverride: address,
		version:           3,
		server:            M.ParseSocksaddr(address),
		http3:             impl,
		http3Authority:    address,
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// startAuditR26H3StatusServer is a real HTTP/3 endpoint that answers a CONNECT-IP
// request with the chosen final status. It keeps the request stream alive briefly
// so the client's returned tunnel is not closed by the handler racing the assertion.
func startAuditR26H3StatusServer(t *testing.T, status int) string {
	t.Helper()
	tlsConfig := testServerTLSConfig(t)
	tlsConfig.NextProtos = []string{http3.NextProtoH3}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)

	var once sync.Once
	release := make(chan struct{})
	server := &http3.Server{
		TLSConfig: tlsConfig,
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       30 * time.Second,
			EnableDatagrams:      true,
		},
		EnableDatagrams: true,
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Capsule-Protocol", "?1")
			writer.WriteHeader(status)
			if flusher, ok := writer.(http.Flusher); ok {
				flusher.Flush()
			}
			select {
			case <-request.Context().Done():
			case <-release:
			}
		}),
	}
	go func() { _ = server.Serve(packetConn) }()
	t.Cleanup(func() {
		once.Do(func() { close(release) })
		_ = server.Close()
	})
	return packetConn.LocalAddr().String()
}

func TestAuditR26HTTP3TunnelAcceptsAnyValid2xxStatus(t *testing.T) {
	address := startAuditR26H3StatusServer(t, http.StatusCreated)
	client := auditR26H3Client(t, address)

	tunnel, transport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	require.NoError(t, err,
		"RFC 9484 section 4.5 and RFC 9298 section 3.5 accept every 2xx except the capsule-forbidden 204/205/206")
	require.Equal(t, TunnelTransportHTTP3, transport)
	require.NotNil(t, tunnel)
	_ = tunnel.Close()
}

func TestAuditR26HTTP3TunnelStillRejectsCapsuleForbidden204(t *testing.T) {
	address := startAuditR26H3StatusServer(t, http.StatusNoContent)
	client := auditR26H3Client(t, address)

	tunnel, _, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	if tunnel != nil {
		_ = tunnel.Close()
	}
	require.Error(t, err, "RFC 9297 section 3.2 forbids 204 on a Capsule Protocol response")
}

func TestAuditR26HTTP2TunnelAcceptsNon200SuccessfulStatus(t *testing.T) {
	config := testTLSConfig(t)
	server, address := startXnetTunnelServer(t, "127.0.0.1:0", config,
		func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Capsule-Protocol", "?1")
			writer.WriteHeader(http.StatusAccepted)
			if flusher, ok := writer.(http.Flusher); ok {
				flusher.Flush()
			}
			<-request.Context().Done()
		})
	_ = server
	client := newConnectClientTo(t, address, http.Header{":protocol": []string{"connect-ip"}})

	tunnel, transport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	require.NoError(t, err,
		"HTTP/2 uses the same RFC 9484 section 4.5 / RFC 9298 section 3.5 2xx success range")
	require.Equal(t, TunnelTransportHTTP2, transport)
	require.NotNil(t, tunnel)
	_ = tunnel.Close()
}
