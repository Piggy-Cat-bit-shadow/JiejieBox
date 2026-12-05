package trusttunnel

// REFUSED_STREAM is the one CONNECT failure the server guarantees was never processed (RFC 9113
// §8.7). It is also the shape a stream-limit race takes: the client closes a stream and opens the
// next one before the peer's SETTINGS_MAX_CONCURRENT_STREAMS accounting has seen the close, so the
// peer refuses a CONNECT the client was entitled to send. The session is healthy; treating the
// refusal as a carrier failure retired it and paid a second session for a demand that had to stay
// on the one connection.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"

	"golang.org/x/net/http2"
)

func okRawStream() *rawStream {
	return &rawStream{
		response: &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
		reader:   strings.NewReader(""),
		writer:   io.Discard,
		closeFunc: func() {
		},
		wrapError: func(err error) error { return err },
	}
}

// refusedSecondSession refuses the second CONNECT with REFUSED_STREAM and answers every other one.
// The first CONNECT establishes the session, so the refusal is answered by a REUSED session - the
// case the retry rule applies to.
type refusedSecondSession struct {
	roundTrips atomic.Int32
	closed     atomic.Bool
}

func (s *refusedSecondSession) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	if s.roundTrips.Add(1) == 2 {
		return nil, http2.StreamError{StreamID: 3, Code: http2.ErrCodeRefusedStream}
	}
	return okRawStream(), nil
}

func (s *refusedSecondSession) alive() bool { return !s.closed.Load() }

func (s *refusedSecondSession) close() error {
	s.closed.Store(true)
	return nil
}

// TestRefusedStreamReusesTheSession pins the one-connection rule at the stream limit: a CONNECT
// refused before processing is retried on the session that is already open. The old behaviour
// retired that session and dialled another one, which is "2 sessions opened, want 1" at the claim
// level; the assertion here is the session count, not the retry count.
func TestRefusedStreamReusesTheSession(t *testing.T) {
	var dials atomic.Int32
	session := &refusedSecondSession{}
	client := newSharedOfferClient(t, ProtocolHTTP2, func(context.Context) (sessionConn, error) {
		if dials.Add(1) == 1 {
			return session, nil
		}
		return newFakeSession(), nil
	})
	ctx := testContext(t)
	destination := M.ParseSocksaddrHostPort(testHoldHost, 1)
	first, err := client.DialContext(ctx, destination)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second, err := client.DialContext(ctx, destination)
	require.NoError(t, err, "the retry after REFUSED_STREAM must reach the target")
	require.NoError(t, second.Close())

	require.EqualValues(t, 1, dials.Load(), "REFUSED_STREAM opened a second session")
	require.EqualValues(t, 3, session.roundTrips.Load(), "the refused CONNECT must be retried")
	require.False(t, session.closed.Load(), "REFUSED_STREAM is not a reason to close the session")
}

// TestOtherStreamErrorsStillRetireTheSession keeps the boundary honest: the refusal is the
// exception, not the rule. A stream error the peer does not describe as "not processed" (here
// INTERNAL_ERROR) stays a carrier failure and the retry gets a fresh session.
func TestOtherStreamErrorsStillRetireTheSession(t *testing.T) {
	var dials atomic.Int32
	failing := &internalErrorSession{err: http2.StreamError{StreamID: 3, Code: http2.ErrCodeInternal}}
	client := newSharedOfferClient(t, ProtocolHTTP2, func(context.Context) (sessionConn, error) {
		if dials.Add(1) == 1 {
			return failing, nil
		}
		return newFakeSession(), nil
	})
	ctx := testContext(t)
	destination := M.ParseSocksaddrHostPort(testHoldHost, 1)
	first, err := client.DialContext(ctx, destination)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second, err := client.DialContext(ctx, destination)
	require.NoError(t, err, "a retryable CONNECT failure must recover on a fresh session")
	require.NoError(t, second.Close())

	require.EqualValues(t, 2, dials.Load(), "a non-refusal stream error must still retire the session")
}

type internalErrorSession struct {
	err    error
	calls  atomic.Int32
	closed atomic.Bool
}

func (s *internalErrorSession) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	if s.calls.Add(1) == 2 {
		return nil, s.err
	}
	return okRawStream(), nil
}

func (s *internalErrorSession) alive() bool { return !s.closed.Load() }

func (s *internalErrorSession) close() error {
	s.closed.Store(true)
	return nil
}
