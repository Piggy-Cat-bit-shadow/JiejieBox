//go:build with_quic

package httpclient

// F06: a caller's own cancellation while a cold HTTP/3 dial is running leaves
// the same stale pool entry as a race cancellation. The next non-idempotent
// request inherits that cancellation and is never sent anywhere.
//
// This variant matters because it needs no H2 race at all: only a caller
// deadline (a provider refresh timeout, an API request with a budget) that
// expires during the QUIC handshake.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCallerCancelledH3DialDoesNotPoisonTheNextRequest(t *testing.T) {
	server := startADualServer(t, false)
	// fallbackDelay long enough that the HTTP/3 leg is the only thing running:
	// the first request's own deadline ends the dial, not the race.
	transport := newStaleDialTransport(t, server.address, 400*time.Millisecond)
	transport.fallbackDelay = 5 * time.Second

	firstCtx, cancelFirst := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelFirst()
	firstRequest, err := http.NewRequestWithContext(firstCtx, http.MethodGet, "https://"+server.address+"/f06-first", nil)
	require.NoError(t, err)
	_, firstErr := transport.RoundTrip(firstRequest)
	t.Logf("F06 first(GET, 100ms deadline) err=%v", firstErr)
	require.Error(t, firstErr, "the caller's own deadline must end its request")

	postRequest, err := http.NewRequest(http.MethodPost, "https://"+server.address+"/f06-post", strings.NewReader("payload"))
	require.NoError(t, err)
	executedBefore := server.h2Requests.Load()
	h3Before := server.h3Requests.Load()
	start := time.Now()
	response, postErr := transport.RoundTrip(postRequest)
	elapsed := time.Since(start)
	executed := server.h2Requests.Load() - executedBefore
	served := executed + (server.h3Requests.Load() - h3Before)
	t.Logf("F06 second(POST, no key) err=%v elapsed=%s executed=%d served_by_either_leg=%d h3req=%d",
		postErr, elapsed, executed, served, server.h3Requests.Load())
	if postErr == nil {
		_, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
	}
	// A-05 flipped: the FIRST request's deadline must not become the second request's failure.
	// The second request's own context has no deadline, and the stale pool entry only proves that
	// a dial was cancelled - not that this request was ever sent - so it must be SERVED.
	//
	// The contract is "served exactly once", not "served over the HTTP/2 fallback leg": that leg was
	// what Linux happens to choose, while Windows and macOS re-dial HTTP/3 and serve it there. The
	// earlier form demanded the fallback leg and failed on both those platforms for a non-regression.
	require.NoError(t, postRequest.Context().Err(), "the second request's own context is healthy")
	require.NoError(t, postErr,
		"the second request must not inherit the first request's deadline; got %v", postErr)
	require.EqualValues(t, 1, served,
		"the second request must be served exactly once, on exactly one leg")
}
