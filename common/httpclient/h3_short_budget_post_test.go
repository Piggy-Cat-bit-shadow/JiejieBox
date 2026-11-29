//go:build with_quic

package httpclient

// A-06: with a usable HTTP/2 path and a caller budget shorter than the HTTP/3 establishment
// budget, the FIRST one-shot POST must be executed by HTTP/2 exactly once inside that budget.
//
// The requirement is a product-level one and the probe enters through the product factory
// (NewTransport), a real dual-protocol server and a real UDP black hole. Nothing here calls a
// helper of the code under test: the transport under measurement is the one a provider refresh or
// an API client would get from the same options.
//
// Why a one-shot POST is the hard shape: it has no Idempotency-Key, so "may this operation be
// repeated?" is NO (requestIdempotent), and it has no GetBody, so "can the body be rebuilt?" is
// also no (requestReplayable). The race path is therefore forbidden and the request takes the
// serial HTTP/3-then-HTTP/2 path, which is exactly the path that used to spend the whole caller
// budget on HTTP/3 establishment.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// countingUploadBody is a one-shot request body that records how often it was closed.
type countingUploadBody struct {
	reader io.Reader
	closes atomic.Int32
	reads  atomic.Int32
}

func (b *countingUploadBody) Read(p []byte) (int, error) {
	b.reads.Add(1)
	return b.reader.Read(p)
}

func (b *countingUploadBody) Close() error {
	b.closes.Add(1)
	return nil
}

// TestA06ShortBudgetOneShotPostIsExecutedOnceByHTTP2 is the A-06 acceptance probe.
func TestA06ShortBudgetOneShotPostIsExecutedOnceByHTTP2(t *testing.T) {
	server := startADualServer(t, true) // TCP serves HTTP/2; UDP is a socket that reads and discards
	transport := aProductionTransport(t, server.address, 300*time.Millisecond)

	body := &countingUploadBody{reader: strings.NewReader("a06-payload")}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+server.address+"/a06", body)
	require.NoError(t, err)
	request.ContentLength = int64(len("a06-payload"))
	request.Header.Set("Content-Type", "text/plain")
	request.Header.Set("X-Nonce", "a06")
	require.Nil(t, request.GetBody, "the fixture must be a genuinely one-shot body")
	require.False(t, requestIdempotent(request), "a POST without an idempotency key may not be repeated")

	start := time.Now()
	response, roundTripErr := transport.RoundTrip(request)
	elapsed := time.Since(start)

	require.NoError(t, roundTripErr,
		"a usable HTTP/2 path must serve the request inside the caller's one-second budget")
	require.NotNil(t, response)
	responseBody, readErr := io.ReadAll(response.Body)
	require.NoError(t, readErr)
	_ = response.Body.Close()
	require.Equal(t, "h2:a06", string(responseBody))

	// The recorded acceptance: H2 POST = 1, H3 POST = 0.
	require.Equal(t, "HTTP/2.0", response.Proto, "the request must be served by HTTP/2")
	require.EqualValues(t, 1, server.h2Requests.Load(), "H2 POST must be exactly 1")
	require.EqualValues(t, 0, server.h3Requests.Load(), "H3 POST must be exactly 0")
	// The H3 attempt really happened: the black hole received QUIC datagrams. "H3 POST = 0" is
	// therefore a fact about the client's progress, not an artefact of never trying.
	require.Greater(t, server.udpDatagrams.Load(), int64(0), "the HTTP/3 leg must actually have been tried")
	require.Less(t, elapsed, time.Second, "the request must finish inside the caller's budget")

	// Body ownership on this path: the request body is handed to the HTTP/2 leg, so the HTTP/2
	// transport owns its Close. It must be closed exactly once - not leaked by the abandoned H3
	// attempt and not double-closed by the fallback hand-off.
	require.EqualValues(t, 1, body.closes.Load(), "the one-shot body must be closed exactly once")

	t.Logf("A-06 one-shot POST: err=<nil> proto=%s elapsed=%s h2-post=%d h3-post=%d udp-blackholed=%d body-closes=%d body-reads=%d",
		response.Proto, elapsed,
		server.h2Requests.Load(), server.h3Requests.Load(), server.udpDatagrams.Load(),
		body.closes.Load(), body.reads.Load())
}

// TestA06ShortBudgetOneShotPostStaysInsideBudgetWithALiveH3Server is the same acceptance measured
// against a REAL HTTP/3 server whose requests are counted.
//
// The black-hole variant can only prove "H3 POST = 0" for a port where no H3 server exists, which
// is a structural zero. Here the H3 server is live and counting, and the HTTP/3 attempt is made
// slow by the only injection in the file: a delay in front of the production dial. The zero is then
// a measurement - the peer never saw the request - and the HTTP/2 count is the business fact.
func TestA06ShortBudgetOneShotPostStaysInsideBudgetWithALiveH3Server(t *testing.T) {
	server := startADualServer(t, false)
	transport := newStaleDialTransport(t, server.address, 2*time.Second)

	body := &countingUploadBody{reader: strings.NewReader("a06-live")}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+server.address+"/a06-live", body)
	require.NoError(t, err)
	request.ContentLength = int64(len("a06-live"))
	require.Nil(t, request.GetBody)

	start := time.Now()
	response, roundTripErr := transport.RoundTrip(request)
	elapsed := time.Since(start)

	require.NoError(t, roundTripErr, "the live HTTP/2 path must serve the request inside the budget")
	_, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	require.Equal(t, "HTTP/2.0", response.Proto)
	require.EqualValues(t, 1, server.h2Requests.Load(), "H2 POST must be exactly 1")
	require.EqualValues(t, 0, server.h3Requests.Load(),
		"the HTTP/3 peer must never see the request: H3 POST must be exactly 0")
	require.Less(t, elapsed, time.Second, "the request must finish inside the caller's budget")
	require.EqualValues(t, 1, body.closes.Load(), "the one-shot body must be closed exactly once")

	t.Logf("A-06 live-H3 one-shot POST: err=<nil> proto=%s elapsed=%s h2-post=%d h3-post=%d body-closes=%d",
		response.Proto, elapsed, server.h2Requests.Load(), server.h3Requests.Load(), body.closes.Load())
}

// TestA06OneShotPostIsNotStuckBehindAnotherRequestsDial is round-07 review P1-2.
//
// A one-shot POST joins an existing pool entry before it decides anything, and the window it was
// allowed to wait was the CONFIGURED FALLBACK DELAY - not its own budget. With an entry that belongs
// to another request's in-flight QUIC dial, a one-second budget and a longer fallback delay, the
// POST spent the whole budget waiting for somebody else's handshake and the healthy HTTP/2 path was
// never used. The cold path had already been given a per-request budget; this is the branch that
// waits instead of dialling.
func TestA06OneShotPostIsNotStuckBehindAnotherRequestsDial(t *testing.T) {
	server := startADualServer(t, true) // UDP black hole, TCP healthy
	// Deliberately longer than the caller's budget: this is the old cache-probe window.
	transport := aProductionTransport(t, server.address, 2*time.Second)

	// A peer request opens the QUIC dial and stays alive, so the pool holds an IN-FLIGHT entry.
	getCtx, cancelGet := context.WithCancel(context.Background())
	defer cancelGet()
	getRequest, err := http.NewRequestWithContext(getCtx, http.MethodGet, "https://"+server.address+"/a06-peer", nil)
	require.NoError(t, err)
	getDone := make(chan struct{})
	go func() {
		defer close(getDone)
		response, _ := transport.RoundTrip(getRequest)
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	require.Eventually(t, func() bool { return server.udpDatagrams.Load() > 0 }, 3*time.Second, 5*time.Millisecond,
		"the peer request's QUIC dial must be in flight before the POST is sent")

	// The first one-shot POST of this transport, one second of budget.
	body := &countingUploadBody{reader: strings.NewReader("a06-inflight")}
	postCtx, cancelPost := context.WithTimeout(context.Background(), time.Second)
	defer cancelPost()
	postRequest, err := http.NewRequestWithContext(postCtx, http.MethodPost, "https://"+server.address+"/a06-inflight", body)
	require.NoError(t, err)
	postRequest.ContentLength = int64(len("a06-inflight"))
	require.Nil(t, postRequest.GetBody, "the fixture must be a genuinely one-shot body")

	start := time.Now()
	response, postErr := transport.RoundTrip(postRequest)
	elapsed := time.Since(start)

	require.NoError(t, postErr,
		"waiting for ANOTHER request's dial must not consume this request's whole budget")
	_, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	require.Equal(t, "HTTP/2.0", response.Proto)
	require.EqualValues(t, 1, server.h2Requests.Load(), "H2 POST must be exactly 1")
	require.EqualValues(t, 0, server.h3Requests.Load(), "H3 POST must be exactly 0")
	require.Less(t, elapsed, time.Second, "the POST must finish inside the caller's budget")
	require.EqualValues(t, 1, body.closes.Load(), "the one-shot body must be closed exactly once")

	cancelGet()
	select {
	case <-getDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the peer request never returned after its context was cancelled")
	}
	t.Logf("A-06 POST behind an in-flight dial: elapsed=%s h2-post=%d h3-post=%d body-closes=%d",
		elapsed, server.h2Requests.Load(), server.h3Requests.Load(), body.closes.Load())
}
