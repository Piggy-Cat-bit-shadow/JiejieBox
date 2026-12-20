package naive

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// Round26 protocol audit: a configured masquerade must still answer ordinary
// browser GET/HEAD traffic. The upstream fix that turns GET/HEAD into 404 was
// merged above this fork's masquerade hook; its early return bypasses
// serveWebOrReject and therefore bypasses the decoy site entirely.
func TestRound26MasqueradeStillServesGETAndHEAD(t *testing.T) {
	const decoyBody = "round26-decoy-site"
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			inbound := &Inbound{
				logger: log.NewNOPFactory().NewLogger("round26-masquerade"),
				masquerade: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					writer.Header().Set("Content-Type", "text/html")
					writer.WriteHeader(http.StatusOK)
					if request.Method != http.MethodHead {
						_, _ = writer.Write([]byte(decoyBody))
					}
				}),
			}
			request := httptest.NewRequest(method, "https://example.com/", nil)
			request.RemoteAddr = "127.0.0.1:12345"
			recorder := httptest.NewRecorder()
			inbound.ServeHTTP(recorder, request)
			require.Equal(t, http.StatusOK, recorder.Code,
				"an ordinary %s request must reach the configured masquerade, not http.NotFound", method)
			if method == http.MethodGet {
				require.Equal(t, decoyBody, recorder.Body.String())
			}
		})
	}
}

func TestRound26GETWithoutMasqueradeStaysNotFound(t *testing.T) {
	inbound := &Inbound{logger: log.NewNOPFactory().NewLogger("round26-no-masquerade")}
	request := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	recorder := httptest.NewRecorder()
	inbound.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNotFound, recorder.Code,
		"without a masquerade the upstream GET/HEAD 404 behaviour must be retained")
}

// The same regression over a real TLS + HTTP/2 connection, using the production
// inbound and a real net/http client rather than a hand-built Request.
func TestRound26MasqueradeGETOverTLSHTTP2(t *testing.T) {
	port, _ := round26StartInbound(t, true, option.HTTP2Options{}, &option.Hysteria2Masquerade{
		Type: "string",
		StringOptions: option.Hysteria2MasqueradeString{
			StatusCode: http.StatusOK,
			Content:    "round26-decoy-site",
		},
	})
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		ForceAttemptHTTP2: true,
	}}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		request, err := http.NewRequest(method, fmt.Sprintf("https://127.0.0.1:%d/", port), nil)
		require.NoError(t, err)
		response, err := client.Do(request)
		require.NoError(t, err)
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		require.Equal(t, 2, response.ProtoMajor, "the fixture must exercise HTTP/2")
		if method == http.MethodGet {
			require.Equal(t, "round26-decoy-site", string(body))
		}
	}
}
