package v2rayhttp

// H1: the two entry-level cases the shared generation mechanism has to survive, for this entry.
//
// The package already pins the pool's behaviour (a busy generation drains, a late dial is
// discarded, `Reset` does not cut a running stream). What it did not pin is the case a user cares
// about: two streams on ONE connection, one of them cancelled, and the other still delivering -
// and what happens to both when the peer sends a real HTTP/2 GOAWAY.
//
// Both cases run the real client against a real TLS HTTP/2 server and count accepted connections
// in the listener wrapper, so "they shared a connection" is measured rather than assumed.

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestTheH2TwoStreamsShareOneConnectionAndSurviveACancel is the isolation case.
func TestTheH2TwoStreamsShareOneConnectionAndSurviveACancel(t *testing.T) {
	ctx, _ := generationTestContext(t)

	var served atomic.Int32
	releaseFirst := make(chan struct{})
	releaseSecond := make(chan struct{})
	firstCancelled := make(chan struct{})
	server, accepted, _ := newGenerationServer(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		if served.Add(1) == 1 {
			_, _ = writer.Write([]byte("one"))
			writer.(http.Flusher).Flush()
			<-releaseFirst
			close(firstCancelled)
			return
		}
		_, _ = writer.Write([]byte("two"))
		writer.(http.Flusher).Flush()
		<-releaseSecond
		_, _ = writer.Write([]byte("end"))
		writer.(http.Flusher).Flush()
	}))
	client := newGenerationClient(t, ctx, server.Listener.Addr().String())

	first, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "one", readExactly(t, first, 3))

	second, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "two", readExactly(t, second, 3),
		"the second stream must be served while the first one is still open")

	require.Equal(t, int32(1), accepted.Load(),
		"both streams must share ONE connection: the generation is per connection, not per stream")

	// Cancel the first stream the way a caller does: close the stream, not the client.
	require.NoError(t, first.Close())
	close(releaseFirst)
	<-firstCancelled

	close(releaseSecond)
	require.Equal(t, "end", readExactly(t, second, 3),
		"cancelling one stream must not disturb the stream sharing its connection")
	require.NoError(t, second.Close())

	require.Equal(t, int32(1), accepted.Load(),
		"the surviving stream must not have triggered a second connection")
	require.Eventually(t, func() bool {
		return client.ResidencyLedger().Draining == 0
	}, 5*time.Second, 10*time.Millisecond, "the generation must be released once its last stream closes")
}
