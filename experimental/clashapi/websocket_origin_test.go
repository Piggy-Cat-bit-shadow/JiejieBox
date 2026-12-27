package clashapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/experimental/clashmode"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

const originTestAllowed = "https://allowed.example"

func newOriginTestRequest(method, target, origin string, upgrade, preflight bool) *http.Request {
	request := httptest.NewRequest(method, target, nil)
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if upgrade {
		request.Header.Set("Upgrade", "websocket")
		request.Header.Set("Connection", "Upgrade")
	}
	if preflight {
		request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	}
	return request
}

func newOriginTestClashHandler(t *testing.T, allowedOrigins []string) http.Handler {
	t.Helper()
	ctx := context.Background()
	ctx = service.ContextWithPtr(ctx, trafficcontrol.NewManager())
	ctx = service.ContextWithPtr(ctx, urltest.NewHistoryStorage())
	ctx = service.ContextWithPtr(ctx, clashmode.NewManager(ctx, log.NewNOPFactory().NewLogger("origin-test-clashmode"), "Rule", nil))
	created, err := NewServer(ctx, log.NewNOPFactory(), option.ClashAPIOptions{
		AccessControlAllowOrigin: allowedOrigins,
	})
	require.NoError(t, err)
	server, ok := created.(*Server)
	require.True(t, ok)
	return server.httpServer.Handler
}

func TestClashRouterWebSocketOrigin(t *testing.T) {
	allowedOrigins := []string{originTestAllowed}
	tests := []struct {
		name          string
		allowed       []string
		method        string
		target        string
		origin        string
		upgrade       bool
		preflight     bool
		wantStatus    int
		wantACAO      string
		wantVersion   bool
		wantForbidden bool
	}{
		{
			name:          "rejects disallowed websocket origin before inner handler",
			allowed:       allowedOrigins,
			origin:        "https://evil.example",
			upgrade:       true,
			wantStatus:    http.StatusForbidden,
			wantACAO:      "",
			wantVersion:   false,
			wantForbidden: true,
		},
		{
			name:        "accepts configured origin",
			allowed:     allowedOrigins,
			origin:      originTestAllowed,
			upgrade:     true,
			wantStatus:  http.StatusOK,
			wantACAO:    originTestAllowed,
			wantVersion: true,
		},
		{
			name:        "accepts same-host origin without ACAO",
			allowed:     allowedOrigins,
			origin:      "https://api.example",
			upgrade:     true,
			wantStatus:  http.StatusOK,
			wantACAO:    "",
			wantVersion: true,
		},
		{
			name:        "accepts same-host origin case-insensitively",
			allowed:     allowedOrigins,
			origin:      "https://API.EXAMPLE",
			upgrade:     true,
			wantStatus:  http.StatusOK,
			wantACAO:    "",
			wantVersion: true,
		},
		{
			name:        "accepts same-host origin with matching non-default port",
			allowed:     allowedOrigins,
			target:      "http://api.example:8443/version",
			origin:      "https://api.example:8443",
			upgrade:     true,
			wantStatus:  http.StatusOK,
			wantACAO:    "",
			wantVersion: true,
		},
		{
			name:          "rejects same-host name with another port",
			allowed:       allowedOrigins,
			target:        "http://api.example:8443/version",
			origin:        "https://api.example:9443",
			upgrade:       true,
			wantStatus:    http.StatusForbidden,
			wantACAO:      "",
			wantVersion:   false,
			wantForbidden: true,
		},
		{
			name:          "rejects opaque origin",
			allowed:       allowedOrigins,
			origin:        "null",
			upgrade:       true,
			wantStatus:    http.StatusForbidden,
			wantACAO:      "",
			wantVersion:   false,
			wantForbidden: true,
		},
		{
			name:          "rejects malformed origin",
			allowed:       allowedOrigins,
			origin:        "https://[::1",
			upgrade:       true,
			wantStatus:    http.StatusForbidden,
			wantACAO:      "",
			wantVersion:   false,
			wantForbidden: true,
		},
		{
			name:        "accepts absent origin",
			allowed:     allowedOrigins,
			origin:      "",
			upgrade:     true,
			wantStatus:  http.StatusOK,
			wantACAO:    "",
			wantVersion: true,
		},
		{
			name:        "keeps default wildcard behavior",
			allowed:     nil,
			origin:      "https://evil.example",
			upgrade:     true,
			wantStatus:  http.StatusOK,
			wantACAO:    "*",
			wantVersion: true,
		},
		{
			name:        "keeps non-WebSocket requests on existing CORS path",
			allowed:     allowedOrigins,
			origin:      "https://evil.example",
			upgrade:     false,
			wantStatus:  http.StatusOK,
			wantACAO:    "",
			wantVersion: true,
		},
		{
			name:        "keeps CORS preflight requests on existing CORS path",
			allowed:     allowedOrigins,
			method:      http.MethodOptions,
			origin:      "https://evil.example",
			preflight:   true,
			wantStatus:  http.StatusOK,
			wantACAO:    "",
			wantVersion: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newOriginTestClashHandler(t, test.allowed)
			method := test.method
			if method == "" {
				method = http.MethodGet
			}
			target := test.target
			if target == "" {
				target = "http://api.example/version"
			}
			request := newOriginTestRequest(method, target, test.origin, test.upgrade, test.preflight)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			require.Equal(t, test.wantStatus, recorder.Code, recorder.Body.String())
			require.Equal(t, test.wantACAO, recorder.Header().Get("Access-Control-Allow-Origin"))
			require.Empty(t, recorder.Header().Get("Access-Control-Allow-Credentials"))
			body := recorder.Body.String()
			if test.wantVersion {
				require.Contains(t, body, `"version"`)
				require.NotContains(t, body, "Forbidden")
			}
			if test.wantForbidden {
				require.Contains(t, body, "Forbidden")
				require.NotContains(t, body, `"version"`)
			}
			if !test.wantVersion && !test.wantForbidden {
				require.Empty(t, body)
			}
		})
	}
}
