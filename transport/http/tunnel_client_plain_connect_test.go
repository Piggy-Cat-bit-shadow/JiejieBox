package http

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestNewClientTunnelRequestValidation(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"", "extended", "plain"} {
		request, err := NewClientTunnelRequest("connect-ip", "/.well-known/masque/ip/*/*/", mode)
		require.NoError(t, err, "mode %q must be accepted", mode)
		require.Equal(t, mode == "plain", request.http2PlainConnect)
		require.Equal(t, "connect-ip", request.protocol)
		require.True(t, request.originAuthorization)
		require.Equal(t, "/.well-known/masque/ip/*/*/", request.url.Path)
	}

	_, err := NewClientTunnelRequest("connect ip", "/", "")
	require.ErrorContains(t, err, "invalid tunnel protocol")
	_, err = NewClientTunnelRequest("connect-ip", "/", "unknown")
	require.ErrorContains(t, err, "unknown HTTP/2 CONNECT mode")
	_, err = NewClientTunnelRequest("connect-ip", "://bad", "")
	require.ErrorContains(t, err, "parse tunnel path")
}

type plainConnectObservation struct {
	protoMajor      int
	method          string
	host            string
	path            string
	protocol        string
	capsuleProtocol string
	extraHeader     string
}

func newPlainConnectTestClient(t *testing.T, address string) *Client {
	t.Helper()
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	client, err := NewClientWithTLS(context.Background(), log.NewNOPFactory().Logger(), N.SystemDialer,
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, Insecure: true},
		ClientOptions{
			Version:   2,
			Authority: "example.org",
			Headers: http.Header{
				"X-Connect-Proto": {"example-ip"},
			},
		})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// TestTunnelHTTP2PlainConnectMode drives the real HTTP/2 tunnel path against a real
// HTTP/2 server. In plain mode the wire request must be a regular CONNECT to the
// authority (host:port) with no :protocol, no path and no Capsule-Protocol header; in
// extended mode it must carry :protocol and the path and declare Capsule-Protocol. Plain
// mode must also ignore a remembered "extended CONNECT unsupported" capability, since
// that verdict is about a request format plain mode does not use.
func TestTunnelHTTP2PlainConnectMode(t *testing.T) {
	for _, mode := range []string{"plain", "extended"} {
		t.Run(mode, func(t *testing.T) {
			observation := make(chan plainConnectObservation, 1)
			handler := func(writer http.ResponseWriter, request *http.Request) {
				observation <- plainConnectObservation{
					protoMajor:      request.ProtoMajor,
					method:          request.Method,
					host:            request.Host,
					path:            request.URL.Path,
					protocol:        request.Header.Get(":protocol"),
					capsuleProtocol: request.Header.Get("Capsule-Protocol"),
					extraHeader:     request.Header.Get("X-Connect-Proto"),
				}
				if mode == "extended" {
					writer.Header().Set("Capsule-Protocol", "?1")
				}
				writer.WriteHeader(http.StatusOK)
				writer.(http.Flusher).Flush()
				<-request.Context().Done()
			}
			_, address := startXnetTunnelServer(t, "127.0.0.1:0", testTLSConfig(t), handler)

			client := newPlainConnectTestClient(t, address)
			if mode == "plain" {
				client.http2ExtendedConnectUnsupported.Store(true)
			}

			request, err := NewClientTunnelRequest("example-ip", "/vpn", mode)
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			stream, transport, err := client.OpenTunnelWithInfoRequest(ctx, request)
			require.NoError(t, err)
			require.Equal(t, TunnelTransportHTTP2, transport)

			var observed plainConnectObservation
			select {
			case observed = <-observation:
			case <-time.After(5 * time.Second):
				t.Fatal("the HTTP/2 server never received the tunnel request")
			}
			require.Equal(t, 2, observed.protoMajor)
			require.Equal(t, http.MethodConnect, observed.method)
			require.Equal(t, "example-ip", observed.extraHeader)
			if mode == "plain" {
				require.Equal(t, "example.org:443", observed.host)
				require.Empty(t, observed.path)
				require.Empty(t, observed.protocol)
				require.Empty(t, observed.capsuleProtocol)
			} else {
				require.Equal(t, "example.org", observed.host)
				require.Equal(t, "/vpn", observed.path)
				require.Equal(t, "example-ip", observed.protocol)
				require.Equal(t, "?1", observed.capsuleProtocol)
			}
			require.NoError(t, stream.Close())
		})
	}
}
