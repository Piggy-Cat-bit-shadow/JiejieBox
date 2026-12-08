//go:build with_quic

package httpclient

// R1-02, the half that stayed open: a local Close must not end on a TCP leg.
//
// The round-1 observation measured `close at the SETTINGS wait: err=tcp leg reached tcp.calls=1
// broken=0`. Two of the three criteria were fixed then (no new broken entry, and the shutdown is
// recognised on the H3 failure path), but the request still reached HTTP/2 because the FALLBACK
// DECISION never asked whether this transport had been closed. A shutdown is not a verdict about the
// path, so it must not be converted into a leg.
//
// The case uses the production rig: a real dual-protocol server plus a UDP black hole for the QUIC
// path, a fallback delay long enough that the HTTP/2 leg would only be dispatched after Close, then
// the transport is closed while the request is in flight.

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClosingTheTransportDoesNotSpendATCPLeg(t *testing.T) {
	// startADualServer(t, true) binds TCP+HTTP/2 and a UDP black hole on the same authority, so the
	// QUIC attempt can never complete and the request is still in flight when the transport closes.
	server := startADualServer(t, true)

	transport := aProductionTransport(t, server.address, 2*time.Second)

	request, err := http.NewRequest(http.MethodGet, "https://"+server.address+"/r1-02", nil)
	require.NoError(t, err)

	type outcome struct {
		response *http.Response
		err      error
	}
	done := make(chan outcome, 1)
	go func() {
		response, requestErr := transport.RoundTrip(request)
		done <- outcome{response: response, err: requestErr}
	}()

	// Let the attempt start and block, then take the transport down while it is in flight.
	time.Sleep(150 * time.Millisecond)
	require.NoError(t, transport.close())

	select {
	case result := <-done:
		if result.response != nil {
			_ = result.response.Body.Close()
		}
		require.Error(t, result.err, "a closed transport must not answer the request")
		require.True(t,
			errors.Is(result.err, errTransportClosed) || errors.Is(result.err, context.Canceled),
			"the error must say the transport is gone, not report a path verdict: %v", result.err)
	case <-time.After(10 * time.Second):
		t.Fatal("the request never returned after Close")
	}

	require.Zero(t, server.h2Requests.Load(),
		"a request interrupted by Close must not be re-sent over HTTP/2")
}
