package trusttunnel

// F12 / F10: a transfer that dies in the middle must not leak its stream slot.
//
// F12 in the original matrix is "the H2 session wins and the upload is truncated"; F10 is "a large
// body / a CONNECT already sent, and the response is lost". Both are the same invariant at this layer:
// a stream whose write or read fails half-way must surface a wrapped error, must return its slot
// exactly once when the caller closes it, and must let the session drain - a slot that outlives its
// failure is a leak the caller cannot see, because the connection object looks closed.
//
// The cases use the fake session so the failure injection is exact (a writer that fails after N bytes,
// a reader that reports a truncated body); the real-wire equivalents live in the relay tests.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/baderror"

	"github.com/stretchr/testify/require"
)

// failingWriter accepts `limit` bytes and then fails every further write, like a peer that resets the
// stream mid-upload.
type failingWriter struct {
	limit   int64
	written atomic.Int64
}

var errUploadTruncated = errors.New("stream reset by peer during upload")

func (w *failingWriter) Write(p []byte) (int, error) {
	remaining := w.limit - w.written.Load()
	if remaining <= 0 {
		return 0, errUploadTruncated
	}
	if int64(len(p)) <= remaining {
		w.written.Add(int64(len(p)))
		return len(p), nil
	}
	w.written.Add(remaining)
	// A partial write WITH an error is what a reset stream looks like to callers.
	return int(remaining), errUploadTruncated
}

// truncatedReader returns `prefix` bytes and then fails, like a response whose body was cut off.
type truncatedReader struct {
	prefix *strings.Reader
	err    error
}

func (r *truncatedReader) Read(p []byte) (int, error) {
	if r.prefix.Len() > 0 {
		return r.prefix.Read(p)
	}
	return 0, r.err
}

// streamInjectingSession returns one prepared stream for every round trip.
type streamInjectingSession struct {
	mutex     sync.Mutex
	roundRows int
	stream    *rawStream
}

func (s *streamInjectingSession) roundTrip(context.Context, string, http.Header, bool) (*rawStream, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.roundRows++
	return s.stream, nil
}

func (s *streamInjectingSession) alive() bool  { return true }
func (s *streamInjectingSession) close() error { return nil }

func newInjectingClient(t *testing.T, stream *rawStream) *Client {
	t.Helper()
	session := &streamInjectingSession{stream: stream}
	return newSharedOfferClient(t, ProtocolHTTP2, func(context.Context) (sessionConn, error) {
		return session, nil
	})
}

func TestATruncatedUploadSurfacesAndReturnsItsSlot(t *testing.T) {
	stream := &rawStream{
		response:  &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
		reader:    strings.NewReader(""),
		writer:    &failingWriter{limit: 4096},
		closeFunc: func() {},
		wrapError: func(err error) error { return err },
	}
	client := newInjectingClient(t, stream)

	conn, err := client.DialContext(testContext(t), holdDestination())
	require.NoError(t, err)
	streamConnValue, ok := conn.(*streamConn)
	require.True(t, ok)
	session := streamConnValue.session

	// A large body: the first chunk fits, the second one hits the reset.
	chunk := make([]byte, 4096)
	_, err = conn.Write(chunk)
	require.NoError(t, err, "the bytes the peer accepted must be reported as written")
	_, err = conn.Write(chunk)
	require.ErrorIs(t, err, errUploadTruncated,
		"a mid-upload reset must surface to the caller instead of being swallowed")

	require.EqualValues(t, 1, session.streams.Load(), "the stream is still owned before Close")
	require.NoError(t, conn.Close())
	require.Zero(t, session.streams.Load(),
		"closing a failed stream must return its slot exactly once")
	require.NoError(t, conn.Close(), "a second close is harmless")
	require.Zero(t, session.streams.Load(), "and must not release the slot again")

	// The session is still the client's; retiring it now must drain to zero rather than hang or go
	// negative, which is what a leaked slot would do.
	client.RetireSuspect()
	require.Eventually(t, func() bool {
		ledger := client.ResidencyLedger()
		return ledger.Live() == 0 && ledger.Draining == 0
	}, 5*time.Second, 10*time.Millisecond,
		"the session must drain after its only stream failed: %+v", client.ResidencyLedger())
}

func TestALostResponseSurfacesAndReturnsItsSlot(t *testing.T) {
	stream := &rawStream{
		response: &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
		reader:   &truncatedReader{prefix: strings.NewReader("partial-body"), err: io.ErrUnexpectedEOF},
		writer:   io.Discard,
		closeFunc: func() {
		},
		wrapError: func(err error) error { return err },
	}
	client := newInjectingClient(t, stream)

	conn, err := client.DialContext(testContext(t), holdDestination())
	require.NoError(t, err)
	streamConnValue, ok := conn.(*streamConn)
	require.True(t, ok)
	session := streamConnValue.session

	// The CONNECT is already sent; the answer arrives partially and then stops.
	buffer := make([]byte, 64)
	read := 0
	for {
		n, readErr := conn.Read(buffer)
		read += n
		if readErr != nil {
			require.ErrorIs(t, readErr, io.ErrUnexpectedEOF,
				"a response that stops mid-body must surface the transport error")
			break
		}
	}
	require.Equal(t, len("partial-body"), read, "the bytes that did arrive must be delivered first")

	require.NoError(t, conn.Close())
	require.Zero(t, session.streams.Load())

	client.RetireSuspect()
	require.Eventually(t, func() bool {
		ledger := client.ResidencyLedger()
		return ledger.Live() == 0 && ledger.Draining == 0
	}, 5*time.Second, 10*time.Millisecond,
		"the session must drain after its only stream failed: %+v", client.ResidencyLedger())
}

// TestTheProductionWrapperIsWhatTheCallerSees pins the half the identity fixture could not: production
// installs `baderror.WrapH2` (client_http2.go), and that wrapper is SELECTIVE, not a blanket wrap.
//
//   - an error it does not recognise (a raw stream reset) is handed back unchanged;
//   - `io.ErrUnexpectedEOF` becomes `io.EOF` - so "the response body stopped mid-way" reaches the
//     caller as EOF, which is the behaviour a relay sees and the reason the identity fixture was
//     misleading.
//
// Both cases also require the stream slot to be returned exactly once: the wrapper must not change the
// accounting.
func TestTheProductionWrapperIsWhatTheCallerSees(t *testing.T) {
	t.Run("an unrecognised error passes through", func(t *testing.T) {
		stream := &rawStream{
			response:  &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
			reader:    strings.NewReader(""),
			writer:    &failingWriter{limit: 4096},
			closeFunc: func() {},
			wrapError: baderror.WrapH2,
		}
		client := newInjectingClient(t, stream)
		conn, err := client.DialContext(testContext(t), holdDestination())
		require.NoError(t, err)
		streamConnValue, ok := conn.(*streamConn)
		require.True(t, ok)

		chunk := make([]byte, 4096)
		_, err = conn.Write(chunk)
		require.NoError(t, err)
		_, err = conn.Write(chunk)
		require.ErrorIs(t, err, errUploadTruncated,
			"a raw stream reset carries none of the wrapper's markers, so it is handed back unchanged")
		require.False(t, errors.Is(err, io.EOF), "it must NOT be reclassified as a clean end of body")

		require.NoError(t, conn.Close())
		require.Zero(t, streamConnValue.session.streams.Load())
	})

	t.Run("a truncated body becomes EOF", func(t *testing.T) {
		stream := &rawStream{
			response: &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
			reader:   &truncatedReader{prefix: strings.NewReader("partial"), err: io.ErrUnexpectedEOF},
			writer:   io.Discard,
			closeFunc: func() {
			},
			wrapError: baderror.WrapH2,
		}
		client := newInjectingClient(t, stream)
		conn, err := client.DialContext(testContext(t), holdDestination())
		require.NoError(t, err)
		streamConnValue, ok := conn.(*streamConn)
		require.True(t, ok)

		buffer := make([]byte, 32)
		var readErr error
		for {
			_, readErr = conn.Read(buffer)
			if readErr != nil {
				break
			}
		}
		require.ErrorIs(t, readErr, io.EOF,
			"the production wrapper maps a truncated body to EOF, which is what the relay layer sees")
		require.False(t, errors.Is(readErr, io.ErrUnexpectedEOF),
			"the unexpected-EOF marker does not survive the wrapper")

		require.NoError(t, conn.Close())
		require.Zero(t, streamConnValue.session.streams.Load())
	})
}
