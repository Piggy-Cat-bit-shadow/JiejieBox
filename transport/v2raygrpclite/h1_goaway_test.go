package v2raygrpclite

// A real GOAWAY, with the server still able to accept afterwards.
//
// `http.Server.Shutdown` sends GOAWAY and closes the LISTENER, so the "new stream must travel on a
// different connection" half of the scenario cannot be asserted with one httptest server. The trick
// here is to bind the SAME address again after the shutdown: the first server sends the GOAWAY and
// drains its stream, then a second server takes the port back, so a new stream has somewhere to go
// and we can prove it did not ride the retired connection.

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// newGRPCServerWithListener is newGRPCServer with the listener supplied by the caller, so a fixture
// can take a specific port back after a shutdown.
func newGRPCServerWithListener(t *testing.T, handler http.Handler, listener net.Listener) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.Listener = listener
	server.StartTLS()
	return server
}
func TestTheGRPCRealGoAwayDrainsTheStreamAndTheNextOneGetsANewConnection(t *testing.T) {
	ctx, _ := newGRPCGenerationContext(t)

	var served atomic.Int32
	releaseOld := make(chan struct{})
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if served.Add(1) == 1 {
			writeGRPCMessage(writer, "old")
			<-releaseOld
			writeGRPCMessage(writer, "end")
			return
		}
		writeGRPCMessage(writer, "new")
	})

	first, acceptedFirst := newGRPCServer(t, handler)
	address := first.Listener.Addr().String()
	client := newGRPCGenerationClient(t, ctx, address)

	draining, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "old", readGRPCExactly(t, draining, 3))
	require.Equal(t, int32(1), acceptedFirst.Load())

	// A real graceful shutdown: net/http sends GOAWAY on the active HTTP/2 connection and waits for
	// the handler that is already running.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelShutdown()
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- first.Config.Shutdown(shutdownCtx) }()
	time.Sleep(300 * time.Millisecond)

	close(releaseOld)
	require.Equal(t, "end", readGRPCExactly(t, draining, 3),
		"a stream the peer had already accepted must drain after the GOAWAY")
	require.NoError(t, draining.Close())

	select {
	case <-shutdownDone:
	case <-time.After(25 * time.Second):
		t.Fatal("the first server never finished shutting down")
	}

	// Take the same address back so a new stream has somewhere to go.
	listener, listenErr := net.Listen("tcp", address)
	require.NoError(t, listenErr, "the fixture must be able to bind the address again after shutdown")
	acceptedSecond := new(atomic.Int32)
	second := newGRPCServerWithListener(t, handler, &countingListener{Listener: listener, accepted: acceptedSecond})
	t.Cleanup(second.Close)

	fresh, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "new", readGRPCExactly(t, fresh, 3),
		"the new stream must be served on a NEW connection, not the one that received the GOAWAY")
	require.NoError(t, fresh.Close())

	require.Eventually(t, func() bool {
		return acceptedSecond.Load() >= 1
	}, 5*time.Second, 10*time.Millisecond,
		"the post-GOAWAY stream must reach the replacement listener")
	require.Equal(t, int32(1), acceptedFirst.Load(),
		"the retired connection must not have accepted anything else")
}
