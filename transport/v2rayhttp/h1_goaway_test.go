package v2rayhttp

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

// newGenerationServerWithListener is newGenerationServer with a caller-supplied listener, so a
// fixture can take a specific port back after a shutdown.
func newGenerationServerWithListener(t *testing.T, handler http.Handler, listener net.Listener) (*httptest.Server, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	accepted := new(atomic.Int32)
	closed := new(atomic.Int32)
	server.Listener = &generationListener{Listener: listener, accepted: accepted, closed: closed}
	server.StartTLS()
	return server, accepted, closed
}

func TestTheH2RealGoAwayDrainsTheStreamAndTheNextOneGetsANewConnection(t *testing.T) {
	ctx, _ := generationTestContext(t)

	var served atomic.Int32
	releaseOld := make(chan struct{})
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		if served.Add(1) == 1 {
			_, _ = writer.Write([]byte("old"))
			writer.(http.Flusher).Flush()
			<-releaseOld
			_, _ = writer.Write([]byte("end"))
			writer.(http.Flusher).Flush()
			return
		}
		_, _ = writer.Write([]byte("new"))
		writer.(http.Flusher).Flush()
	})

	first, acceptedFirst, _ := newGenerationServer(t, handler)
	address := first.Listener.Addr().String()
	client := newGenerationClient(t, ctx, address)

	draining, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "old", readExactly(t, draining, 3))
	require.Equal(t, int32(1), acceptedFirst.Load())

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
	// The replacement answers with a payload the first listener never sends, so the new stream's
	// content - not the connection count - is what proves which listener served it.
	replacementHandler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("rep"))
		writer.(http.Flusher).Flush()
	})
	second, acceptedSecond, _ := newGenerationServerWithListener(t, replacementHandler, listener)
	t.Cleanup(second.Close)

	fresh, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "rep", readExactly(t, fresh, 3),
		"the new stream must be served by the REPLACEMENT listener while the accepted one is still draining")
	require.Eventually(t, func() bool {
		return acceptedSecond.Load() >= 1
	}, 5*time.Second, 10*time.Millisecond,
		"the post-GOAWAY stream must reach the replacement listener")
	require.Equal(t, int32(1), acceptedFirst.Load(),
		"the retired connection must not accept anything after the GOAWAY")
	require.NoError(t, fresh.Close())

	close(releaseOld)
	require.Equal(t, "end", readExactly(t, draining, 3),
		"a stream the peer had already accepted must drain after the GOAWAY")
	require.NoError(t, draining.Close())

	select {
	case <-shutdownDone:
	case <-time.After(30 * time.Second):
		t.Fatal("the first server never finished shutting down")
	}
}
