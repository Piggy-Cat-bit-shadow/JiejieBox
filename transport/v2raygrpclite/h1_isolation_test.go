package v2raygrpclite

// H1: the entry-level cases the shared generation mechanism has to survive.
//
// The package already pins the POOL's behaviour (a busy generation drains, a late stream is
// discarded, the registration is owned and released). What was missing is the case a user cares
// about: two streams on ONE connection, one of them cancelled, and the other one still delivering.
// Both cases use the real client against a real TLS HTTP/2 server and count accepted connections in
// the listener wrapper, so "they shared a connection" is measured rather than assumed.

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestTheGRPCTwoStreamsShareOneConnectionAndSurviveACancel is the isolation case: the connection is
// per generation, not per stream, so cancelling one stream must leave the other one running.
func TestTheGRPCTwoStreamsShareOneConnectionAndSurviveACancel(t *testing.T) {
	t.Parallel()
	ctx, _ := newGRPCGenerationContext(t)

	var served atomic.Int32
	releaseFirst := make(chan struct{})
	releaseSecond := make(chan struct{})
	firstCancelled := make(chan struct{})
	server, accepted := newGRPCServer(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch served.Add(1) {
		case 1:
			writeGRPCMessage(writer, "one")
			<-releaseFirst
			close(firstCancelled)
		default:
			writeGRPCMessage(writer, "two")
			<-releaseSecond
			writeGRPCMessage(writer, "end")
		}
	}))
	client := newGRPCGenerationClient(t, ctx, server.Listener.Addr().String())

	first, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "one", readGRPCExactly(t, first, 3))

	second, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "two", readGRPCExactly(t, second, 3),
		"the second stream must be served while the first one is still open")

	require.Equal(t, int32(1), accepted.Load(),
		"both streams must share ONE connection: the generation is per connection, not per stream")

	// Cancel the first stream the way a caller does: close the stream, not the client.
	require.NoError(t, first.Close())
	close(releaseFirst)
	<-firstCancelled

	// The other stream must still deliver after that cancel.
	close(releaseSecond)
	require.Equal(t, "end", readGRPCExactly(t, second, 3),
		"cancelling one stream must not disturb the stream sharing its connection")
	require.NoError(t, second.Close())

	require.Equal(t, int32(1), accepted.Load(),
		"the surviving stream must not have triggered a second connection")
	require.Eventually(t, func() bool {
		return client.ResidencyLedger().Draining == 0
	}, 5*time.Second, 10*time.Millisecond, "the generation must be released once its last stream closes")
}

// TestTheGRPCResetDrainsTheOldStreamAndServesTheNextOnANewGeneration is the reset case: `Reset` is
// the public network-change entry, so it must retire the current generation without cutting the
// stream already running on it, and the next stream must arrive on a NEW connection.
func TestTheGRPCResetDrainsTheOldStreamAndServesTheNextOnANewGeneration(t *testing.T) {
	t.Parallel()
	ctx, _ := newGRPCGenerationContext(t)

	var served atomic.Int32
	releaseOld := make(chan struct{})
	server, accepted := newGRPCServer(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if served.Add(1) == 1 {
			writeGRPCMessage(writer, "old")
			<-releaseOld
			writeGRPCMessage(writer, "end")
			return
		}
		writeGRPCMessage(writer, "new")
	}))
	client := newGRPCGenerationClient(t, ctx, server.Listener.Addr().String())

	draining, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "old", readGRPCExactly(t, draining, 3))
	require.Equal(t, int32(1), accepted.Load())

	require.NotNil(t, client.registration, "the pool must still own its registration")
	require.NoError(t, client.Reset(),
		"Reset is the network-change entry and must not fail while a stream is running")
	require.True(t, client.ResidencyLedger().Draining > 0,
		"the generation carrying the running stream must be draining, not gone")
	require.NotNil(t, client.registration, "Reset must keep the registration, not release it")

	fresh, err := client.DialContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "new", readGRPCExactly(t, fresh, 3),
		"the next stream must be served on the new generation")
	require.Equal(t, int32(2), accepted.Load(),
		"the new stream must not reuse the retired connection")

	close(releaseOld)
	require.Equal(t, "end", readGRPCExactly(t, draining, 3),
		"the stream already running must drain on the generation it started on")
	require.NoError(t, draining.Close())
	require.NoError(t, fresh.Close())

	require.Eventually(t, func() bool {
		return client.ResidencyLedger().Draining == 0
	}, 5*time.Second, 10*time.Millisecond,
		"the retired generation must be released once its last stream ends")
	require.False(t, client.generationStale(), "Reset must leave the client on the current generation")
}
