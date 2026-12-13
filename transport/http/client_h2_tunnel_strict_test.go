package http

// Strict mode still has to re-dial the protocol the caller asked for.
//
// `disable_version_fallback` means "do not silently change protocol", not "do not retry". The
// CONNECT-IP tunnel had its dispatch retry behind the same flag, so a strict caller whose pooled
// HTTP/2 connection was retired between the reservation and the request failed even though another
// HTTP/2 connection was available - the exact window the CONNECT dial already handles. This forces
// that interleaving and asserts the tunnel still comes up over HTTP/2.

import (
	"bytes"
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

func TestAStrictTunnelRedialsOneH2ConnectionWhenThePeerRetiresTheReservedOne(t *testing.T) {
	config := testTLSConfig(t)
	var served atomic.Int32
	handler := func(writer http.ResponseWriter, request *http.Request) {
		served.Add(1)
		writer.WriteHeader(http.StatusOK)
		writer.Header().Set("capsule-protocol", "?1")
		writer.(http.Flusher).Flush()
	}
	server, address := startXnetTunnelServer(t, "127.0.0.1:0", config, handler)
	client := newConnectClientTo(t, address, http.Header{":protocol": []string{"connect-ip"}})
	client.disableVersionFallback = true

	first, transport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	require.NoError(t, err)
	require.Equal(t, TunnelTransportHTTP2, transport)
	oldConnection := server.first(t)

	require.NoError(t, server.listener.Close())
	_, replacementAddress := startXnetTunnelServer(t, address, config, handler)
	_ = replacementAddress

	var injected atomic.Bool
	testHookHTTP2BeforeDispatch = func(clientConn *http2ClientConn) {
		if injected.Swap(true) {
			return
		}
		var goAway bytes.Buffer
		require.NoError(t, http2.NewFramer(&goAway, nil).WriteGoAway(1, http2.ErrCodeNo, nil))
		require.NoError(t, oldConnection.writeFrame(goAway.Bytes()))
		require.Eventually(t, clientConn.draining, 5*time.Second, time.Millisecond,
			"the injected GOAWAY must be observed before dispatch, or this test measures nothing")
	}
	t.Cleanup(func() { testHookHTTP2BeforeDispatch = nil })

	second, transport, err := client.OpenTunnelWithInfo(context.Background(), "connect-ip", "/")
	require.True(t, injected.Load(), "the forced interleaving must have run")
	require.NoError(t, err,
		"strict mode forbids a protocol fallback, not a re-dial on another HTTP/2 connection")
	require.Equal(t, TunnelTransportHTTP2, transport)
	require.GreaterOrEqual(t, served.Load(), int32(2), "the replacement server must have served the re-sent tunnel")

	_ = second.Close()
	_ = first.Close()
}
