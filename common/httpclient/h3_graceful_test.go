//go:build with_quic

package httpclient

// A GOAWAY is a planned shutdown, not an HTTP/3 path verdict.
//
// The same server restart used to do two different things depending on which consumer saw it:
// transport/http fell back to HTTP/2 without advancing its ladder (the QP2-05 fix), while this
// package charged the identical quic-go sentinel and pinned the authority to HTTP/2 for the first
// window. These tests pin the shared classification that removes the difference.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sagernet/quic-go/http3"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

// TestGoAwayDoesNotChargeTheH3FallbackLadder is the M2-05 regression: a peer that sent GOAWAY and
// refused the request stream has not told us anything about the path.
func TestGoAwayDoesNotChargeTheH3FallbackLadder(t *testing.T) {
	transport := newVerdictTransport()
	request := httptest.NewRequest(http.MethodGet, "https://goaway.example/", nil)
	const authority = "goaway.example:443"

	attempt := transport.beginH3Attempt()
	transport.recordH3AttemptFailure(request, authority, attempt, http3.ErrNoMoreStreams)
	require.False(t, transport.h3Broken(authority),
		"GOAWAY must not charge the generic ladder: transport/http deliberately does not charge it")

	// The exclusion must be about the event, not about the ladder being broken: a real failure
	// still arms the same authority.
	attempt = transport.beginH3Attempt()
	transport.recordH3AttemptFailure(request, authority, attempt, errors.New("quic: handshake failed"))
	require.True(t, transport.h3Broken(authority),
		"a genuine transport failure must still advance the ladder")
}

// TestIsH3GracefulShutdownRecognisesWrappedGoAway proves the predicate is about the error CHAIN,
// which is what both consumers actually hold: transport/http wraps its own sentinel around the
// quic-go one, and quic-go wraps the sentinel in its own connection error.
func TestIsH3GracefulShutdownRecognisesWrappedGoAway(t *testing.T) {
	require.False(t, IsH3GracefulShutdown(nil))
	require.True(t, IsH3GracefulShutdown(http3.ErrNoMoreStreams))
	require.True(t, IsH3GracefulShutdown(E.Cause1(E.New("draining"), http3.ErrNoMoreStreams)))
	require.True(t, IsH3GracefulShutdown(E.Cause(http3.ErrNoMoreStreams, "the peer is draining")))
	require.False(t, IsH3GracefulShutdown(errors.New("quic: handshake failed")))
}
