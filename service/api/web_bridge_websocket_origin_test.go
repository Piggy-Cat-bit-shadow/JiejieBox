package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

const apiOriginTestAllowed = "https://allowed.example"

func newOriginTestAPIServer(t *testing.T, allowedOrigins []string) *httptest.Server {
	t.Helper()
	grpcServer := grpc.NewServer()
	t.Cleanup(grpcServer.Stop)
	handler := newHTTPHandler(
		log.NewNOPFactory().NewLogger("api-origin-test"),
		grpcServer,
		option.APIServiceOptions{AccessControlAllowOrigin: allowedOrigins},
		nil,
	)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func dialOriginTestWebSocket(t *testing.T, serverURL, origin string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	header := http.Header{}
	if origin != "" {
		header.Set("Origin", origin)
	}
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(serverURL, "http"), &websocket.DialOptions{
		HTTPHeader:   header,
		Subprotocols: []string{webSocketSubprotocol},
	})
}

func TestAPIWebSocketOrigin(t *testing.T) {
	allowedOrigins := []string{apiOriginTestAllowed}
	tests := []struct {
		name       string
		allowed    []string
		origin     func(serverURL string) string
		wantStatus int
		wantConn   bool
		wantACAO   string
	}{
		{
			name:       "explicit allowlist rejects disallowed origin",
			allowed:    allowedOrigins,
			origin:     func(string) string { return "https://evil.example" },
			wantStatus: http.StatusForbidden,
			wantConn:   false,
			wantACAO:   "",
		},
		{
			name:       "explicit allowlist rejects lookalike origin",
			allowed:    allowedOrigins,
			origin:     func(string) string { return "https://allowed.example.evil.example" },
			wantStatus: http.StatusForbidden,
			wantConn:   false,
			wantACAO:   "",
		},
		{
			name:       "explicit allowlist accepts configured origin",
			allowed:    allowedOrigins,
			origin:     func(string) string { return apiOriginTestAllowed },
			wantStatus: http.StatusSwitchingProtocols,
			wantConn:   true,
			wantACAO:   apiOriginTestAllowed,
		},
		{
			name:       "explicit allowlist accepts same-host origin without ACAO",
			allowed:    allowedOrigins,
			origin:     func(serverURL string) string { return serverURL },
			wantStatus: http.StatusSwitchingProtocols,
			wantConn:   true,
			wantACAO:   "",
		},
		{
			name:       "explicit allowlist rejects same-host name on another port",
			allowed:    allowedOrigins,
			origin:     func(string) string { return "http://127.0.0.1:1" },
			wantStatus: http.StatusForbidden,
			wantConn:   false,
			wantACAO:   "",
		},
		{
			name:       "explicit allowlist rejects opaque origin",
			allowed:    allowedOrigins,
			origin:     func(string) string { return "null" },
			wantStatus: http.StatusForbidden,
			wantConn:   false,
			wantACAO:   "",
		},
		{
			name:       "explicit allowlist accepts absent origin",
			allowed:    allowedOrigins,
			origin:     func(string) string { return "" },
			wantStatus: http.StatusSwitchingProtocols,
			wantConn:   true,
			wantACAO:   "",
		},
		{
			name:       "default wildcard keeps existing cross-origin behavior",
			allowed:    nil,
			origin:     func(string) string { return "https://evil.example" },
			wantStatus: http.StatusSwitchingProtocols,
			wantConn:   true,
			wantACAO:   "*",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newOriginTestAPIServer(t, test.allowed)
			conn, response, err := dialOriginTestWebSocket(t, server.URL, test.origin(server.URL))
			if conn != nil {
				conn.CloseNow()
			}
			require.Equal(t, test.wantConn, conn != nil)
			if test.wantConn {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			require.NotNil(t, response)
			require.Equal(t, test.wantStatus, response.StatusCode)
			require.Equal(t, test.wantACAO, response.Header.Get("Access-Control-Allow-Origin"))
			require.Empty(t, response.Header.Get("Access-Control-Allow-Credentials"))
			if test.wantStatus == http.StatusForbidden {
				require.Contains(t, err.Error(), "403")
			}
		})
	}
}

func TestAPIWebSocketOriginDoesNotBlockPlainHTTP(t *testing.T) {
	server := newOriginTestAPIServer(t, []string{apiOriginTestAllowed})
	request, err := http.NewRequest(http.MethodGet, server.URL+"/", nil)
	require.NoError(t, err)
	request.Header.Set("Origin", "https://evil.example")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusNotFound, response.StatusCode)
	require.Empty(t, response.Header.Get("Access-Control-Allow-Origin"))
}
