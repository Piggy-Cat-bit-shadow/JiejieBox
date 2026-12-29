package badhttp

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

func TestConfigureHTTP2PreservesProtocols(t *testing.T) {
	server := &http.Server{}
	ConfigureHTTP2(server)
	require.NotNil(t, server.Protocols)
	require.True(t, server.Protocols.HTTP1(), "HTTP/1.1 must stay enabled")
	require.True(t, server.Protocols.HTTP2(), "HTTP/2 over TLS must stay enabled")
	require.True(t, server.Protocols.UnencryptedHTTP2(), "unencrypted HTTP/2 prior knowledge must stay enabled")
}

func startConfiguredHTTP2TestServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Served-Proto", request.Proto)
		writer.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(writer, "ok")
	})}
	ConfigureHTTP2(server)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Close()
		_ = listener.Close()
	})
	return listener.Addr().String()
}

func TestConfigureHTTP2DoesNotHandleH2CUpgrade(t *testing.T) {
	address := startConfiguredHTTP2TestServer(t)
	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade, HTTP2-Settings\r\nUpgrade: h2c\r\nHTTP2-Settings: AAMAAABkAAQAAP__\r\n\r\n", address)
	require.NoError(t, err)

	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodGet})
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode, "the request must be served normally as HTTP/1.1, not switched")
	require.NotEqual(t, http.StatusSwitchingProtocols, response.StatusCode, "ConfigureHTTP2 must not install an h2c upgrade handler")
	require.Equal(t, 1, response.ProtoMajor)
	require.Equal(t, "HTTP/1.1", response.Header.Get("X-Served-Proto"))
	require.Equal(t, "ok", string(body))
}

func TestConfigureHTTP2KeepsUnencryptedHTTP2PriorKnowledge(t *testing.T) {
	address := startConfiguredHTTP2TestServer(t)
	transport := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network string, addr string, _ *tls.Config) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	response, err := client.Get("http://" + address + "/")
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, 2, response.ProtoMajor)
	require.Equal(t, "HTTP/2.0", response.Header.Get("X-Served-Proto"))
	require.Equal(t, "ok", string(body))
}
