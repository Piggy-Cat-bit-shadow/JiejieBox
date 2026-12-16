//go:build with_quic

package httpclient

// R1-02, second round: the paths a closed transport could still use to spend a TCP leg.
//
// The first round guarded the attempt-failure and race dispatch points; the review named the rest:
//
//   - a LIVE verdict (the authority is cordoned) sends the request straight to HTTP/2 without an
//     HTTP/3 attempt, so nothing had been checked when it went out;
//   - retryOverH2AfterSentAttempt clones the request and dispatches again;
//   - Close() closed the HTTP/3 transport and the IDLE HTTP/2 connections only, so the fallback
//     could still dial even after the transport was shut down.
//
// The guard now sits where every HTTP/2 leg converges, and Close takes the fallback with it.

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// countingTransport fails every call and counts how often it was asked: any count above zero means a
// leg was dispatched to HTTP/2.
type countingTransport struct {
	count *int
	tr    http.RoundTripper
}

func (c countingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	*c.count++
	return nil, errTransportClosed
}

func (c countingTransport) CloseIdleConnections() {}

func (c countingTransport) Close() error { return nil }

func TestACordonedAuthorityDoesNotDialAfterClose(t *testing.T) {
	calls := 0
	transport := &http3FallbackTransport{
		broken:        make(map[string]http3BrokenEntry),
		h2Fallback:    countingTransport{count: &calls},
		fallbackDelay: time.Second,
	}
	transport.broken["cordoned.example:443"] = http3BrokenEntry{
		until:   time.Now().Add(time.Hour),
		backoff: time.Hour,
	}
	// Close() itself is exercised by the production rig; what these cases need is the state it sets.
	transport.closed.Store(true)

	request, err := http.NewRequest(http.MethodPost, "https://cordoned.example/path", nil)
	require.NoError(t, err)
	// Call the DECISION POINT, not RoundTrip: a request that arrives after Close is refused at the top
	// of RoundTrip, so calling RoundTrip here would exercise the entry check and pass with the guards
	// removed - the review caught exactly that. roundTripHTTP3 is the branch the cordoned path takes.
	_, err = transport.roundTripHTTP3(request)
	require.ErrorIs(t, err, errTransportClosed,
		"a closed transport must refuse even the branch that never attempts HTTP/3")
	require.Zero(t, calls, "no HTTP/2 leg may be dispatched after Close")
}

func TestTheFallbackChokePointRefusesAfterClose(t *testing.T) {
	// The direct choke point, without going through RoundTrip: every caller (cordoned fast path,
	// retry-after-sent, the attempt branches) ends here.
	calls := 0
	transport := &http3FallbackTransport{
		broken:     make(map[string]http3BrokenEntry),
		h2Fallback: countingTransport{count: &calls},
	}
	transport.closed.Store(true)

	request, err := http.NewRequest(http.MethodGet, "https://any.example/", nil)
	require.NoError(t, err)
	_, err = transport.h2FallbackRoundTrip(request)
	require.ErrorIs(t, err, errTransportClosed)
	require.Zero(t, calls)
}

// The recorded bounded race was the half of the choke point that had no body argument: Close could
// land after the caller's own closed check and before this check, leaving a one-shot body neither
// read nor released. The choke point now releases that body itself; no HTTP/2 leg may run.
func TestTheFallbackChokePointReleasesATouchedBodyAfterClose(t *testing.T) {
	calls := 0
	transport := &http3FallbackTransport{
		broken:     make(map[string]http3BrokenEntry),
		h2Fallback: countingTransport{count: &calls},
	}
	transport.closed.Store(true)

	request, err := http.NewRequest(http.MethodPost, "https://any.example/upload", nil)
	require.NoError(t, err)
	body := &countingBody{}
	request.Body = body

	_, err = transport.h2FallbackRoundTrip(request)
	require.ErrorIs(t, err, errTransportClosed)
	require.Zero(t, calls, "the fallback must not be dispatched after Close")
	require.EqualValues(t, 1, body.closes.Load(), "the untouched request body must be released once")
}
