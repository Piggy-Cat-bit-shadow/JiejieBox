//go:build with_quic

package httpclient

// The generic HTTP/3 transport and transport/http must remember a failure for the same time.
//
// M2-06: this ladder used to start at 5m and cap at 48h while the proxy tunnel's started at 5s and
// capped at 5m. Both observe the same authority, so one server restart pinned one consumer to
// HTTP/2 for five seconds and the other for two days. The values now come from the shared policy in
// h3_backoff.go; this test pins the arithmetic that consumes them.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestH3FallbackLadderUsesTheSharedPolicy(t *testing.T) {
	transport := newVerdictTransport()
	request := httptest.NewRequest(http.MethodGet, "https://policy.example/", nil)
	const authority = "policy.example:443"

	transport.recordH3AttemptFailure(request, authority, transport.beginH3Attempt(),
		errors.New("quic: handshake failed"))
	require.Equal(t, H3BackoffInitial, transport.broken[authority].backoff,
		"the first failure must arm the shared first rung")
	require.False(t, transport.h3Broken(""), "empty authority is never broken")

	// The ladder still doubles episode by episode and stops at the shared ceiling.
	expireH3Window(transport, authority)
	transport.recordH3AttemptFailure(request, authority, transport.beginH3Attempt(),
		errors.New("quic: handshake failed"))
	require.Equal(t, 2*H3BackoffInitial, transport.broken[authority].backoff)

	transport.broken[authority] = http3BrokenEntry{backoff: H3BackoffMax, until: time.Now().Add(-time.Second)}
	transport.recordH3AttemptFailure(request, authority, transport.beginH3Attempt(),
		errors.New("quic: handshake failed"))
	require.Equal(t, H3BackoffMax, transport.broken[authority].backoff,
		"the ladder must not grow past the shared ceiling")
}
