package v2raygrpclite

// A real GOAWAY, with the peer still able to accept while the accepted stream is draining.
//
// `http.Server.Shutdown` sends GOAWAY and closes the LISTENER, so the "new stream must travel on a
// different connection" half cannot be asserted with one httptest server. The fixture therefore
// rebinds the SAME address as soon as the listener is gone and starts the next stream WHILE the old
// one is still open, which is the ordering the review asked for: the client must not wait for the
// retired connection to drain before it can make progress, and it must not reuse that connection.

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
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancelShutdown()
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- first.Config.Shutdown(shutdownCtx) }()

	// Take the address back as soon as Shutdown has released the listener - WHILE the accepted stream
	// is still open, so the next stream is started during the drain rather than after it.
	var listener net.Listener
	require.Eventually(t, func() bool {
		var listenErr error
		listener, listenErr = net.Listen("tcp", address)
		return listenErr == nil
	}, 20*time.Second, 20*time.Millisecond, "the fixture must be able to bind the address again after the GOAWAY")
	acceptedSecond := new(atomic.Int32)
	// The replacement answers with a payload the first listener never sends, so the new stream's
	// content - not the connection count - is what proves which listener served it.
	replacementHandler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writeGRPCMessage(writer, "rep")
	})
	second := newGRPCServerWithListener(t, replacementHandler, &countingListener{Listener: listener, accepted: acceptedSecond})
	t.Cleanup(second.Close)

	// The next stream must succeed while the old one is still draining: the retired connection must
	// not be offered, and the client must not wait for the drain to finish.
	fresh, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "rep", readGRPCExactly(t, fresh, 3),
		"the new stream must be served by the REPLACEMENT listener while the accepted one is still draining")
	require.Eventually(t, func() bool {
		return acceptedSecond.Load() >= 1
	}, 5*time.Second, 10*time.Millisecond,
		"the post-GOAWAY stream must reach the replacement listener")
	require.Equal(t, int32(1), acceptedFirst.Load(),
		"the retired connection must not accept anything after the GOAWAY")
	require.NoError(t, fresh.Close())

	// Only now release the accepted stream: it must still deliver its tail.
	close(releaseOld)
	require.Equal(t, "end", readGRPCExactly(t, draining, 3),
		"a stream the peer had already accepted must drain after the GOAWAY")
	require.NoError(t, draining.Close())

	select {
	case <-shutdownDone:
	case <-time.After(30 * time.Second):
		t.Fatal("the first server never finished shutting down")
	}
}
