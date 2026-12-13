package http

// A dial that reserved a pooled HTTP/2 connection and THEN learns the peer retired it must spend one
// attempt on a fresh connection instead of failing the flow.
//
// The window is narrow and real: `ReserveNewRequest` only takes a slot, so a GOAWAY that arrives
// after the reservation and before the request is written reaches `ClientConn.RoundTrip` directly -
// the transport's own re-pooling logic is not on this path, because the client drives the
// ClientConn itself. The product's answer is one re-dial on a connection it can prove never
// accepted the CONNECT, and this test forces that exact interleaving through the dispatch hook
// instead of racing two goroutines: a race that happens "sometimes" cannot show that the path was
// taken, and without the retry this test fails every time.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// TestAReceiverGoAwayWithDiagnosticTextIsNotARetryVerdict is the negative control for the classifier:
// a peer chooses the debug data it puts in its GOAWAY, so text that happens to match a transport
// sentinel must not turn a possibly-accepted request into a retryable one. Only the two sentinels,
// matched exactly and before any diagnostic prefix is added, may authorise the single re-dial.
func TestAReceiverGoAwayWithDiagnosticTextIsNotARetryVerdict(t *testing.T) {
	peerGoAway := http2.GoAwayError{
		LastStreamID: 1,
		ErrCode:      http2.ErrCodeNo,
		DebugData:    "http2: client conn not usable",
	}
	require.False(t, isHTTP2DispatchRejection(classifyHTTP2RoundTripError(peerGoAway)),
		"a peer GOAWAY with diagnostic text is not proof that the request was not accepted")

	require.True(t, isHTTP2DispatchRejection(classifyHTTP2RoundTripError(errors.New("http2: client conn not usable"))))
	require.True(t, isHTTP2DispatchRejection(classifyHTTP2RoundTripError(errors.New("http2: Transport received Server's graceful shutdown GOAWAY"))))

	for _, message := range []string{
		"http2: client conn not usable (retry later)",
		"HTTP/2 CONNECT: http2: client conn not usable",
		"some other failure mentioning server's graceful shutdown GOAWAY",
	} {
		require.False(t, isHTTP2DispatchRejection(classifyHTTP2RoundTripError(errors.New(message))),
			"%q must not be read as a retry verdict", message)
	}
}

func TestADialWhoseConnectionIsRetiredAfterReservationRedialsOnce(t *testing.T) {
	config := testTLSConfig(t)
	server, address := startXnetTunnelServer(t, "127.0.0.1:0", config, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.Header().Set("capsule-protocol", "?1")
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("old"))
		writer.(http.Flusher).Flush()
	})
	client := newConnectClientTo(t, address, http.Header{":protocol": []string{"connect-udp"}})

	tunnel, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.NoError(t, err)
	buffer := make([]byte, 3)
	_, err = io.ReadFull(tunnel, buffer)
	require.NoError(t, err)
	require.Equal(t, "old", string(buffer))
	oldConnection := server.first(t)

	// Retire the pooled connection at the exact point where the next dial has reserved it and has
	// not dispatched the request yet.
	var injected atomic.Bool
	testHookHTTP2BeforeDispatch = func(clientConn *http2ClientConn) {
		if injected.Swap(true) {
			return
		}
		var goAway bytes.Buffer
		require.NoError(t, http2.NewFramer(&goAway, nil).WriteGoAway(1, http2.ErrCodeNo, nil))
		require.NoError(t, oldConnection.writeFrame(goAway.Bytes()))
		require.Eventually(t, clientConn.draining, 5*time.Second, time.Millisecond,
			"the injected GOAWAY must be observed before the request is dispatched, or this test measures nothing")
	}
	t.Cleanup(func() { testHookHTTP2BeforeDispatch = nil })

	require.NoError(t, server.listener.Close())
	_, replacementAddress := startXnetTunnelServer(t, address, config, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.Header().Set("capsule-protocol", "?1")
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("new"))
		writer.(http.Flusher).Flush()
	})
	_ = replacementAddress

	fresh, err := client.DialContext(context.Background(), "tcp", testDestination())
	require.True(t, injected.Load(), "the forced interleaving must have run")
	require.NoError(t, err,
		"a CONNECT the peer never accepted must be re-sent once on a fresh connection, not reported as a failure")
	buffer = make([]byte, 3)
	_, err = io.ReadFull(fresh, buffer)
	require.NoError(t, err)
	require.Equal(t, "new", string(buffer), "the re-sent CONNECT must be carried by the replacement listener")
	_ = fresh.Close()
	_ = tunnel.Close()
}
