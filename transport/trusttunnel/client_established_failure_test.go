//go:build with_quic

package trusttunnel

// P3-T03: what an error on an ALREADY ESTABLISHED CONNECT stream says about its carrier.
//
// The establishment cases in client_runtime_failure_test.go cover a CONNECT that never gets its
// answer. This file covers the stream after it was accepted: a QUIC connection that dies (peer
// close, transport error, idle timeout, stateless reset) surfaces the connection error on the
// stream's Read or Write. Without carrying that fact back to the session owner, the next demand
// finds conn.alive()==false, silently drops the session, and dials HTTP/3 again - paying the same
// failing path a second time instead of taking the existing HTTP/2 recovery.
//
// The negative half is just as important: a stream-level reset, a target's EOF, and a caller's
// deadline say nothing about the carrier and must neither retire it nor arm the HTTP/3 cooldown.
// Nor may a late error from a retired, replaced or old-generation session arm a verdict about the
// carrier that is current now.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	qtls "github.com/sagernet/sing-quic"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// establishedFailureSession is a scripted sessionConn whose CONNECT is answered and whose single
// stream then fails in a controlled way. dieOnFailure reproduces quic-go's ordering for a dead
// connection: the connection context is finished (alive()==false) by the time the stream returns
// the connection-level error.
type establishedFailureSession struct {
	closed     atomic.Bool
	aliveOK    atomic.Bool
	roundTrips atomic.Int32

	readErr      error
	writeErr     error
	prefix       string
	dieOnFailure bool
}

func (s *establishedFailureSession) alive() bool { return s.aliveOK.Load() && !s.closed.Load() }

func (s *establishedFailureSession) close() error {
	s.closed.Store(true)
	return nil
}

func (s *establishedFailureSession) roundTrip(context.Context, string, http.Header, bool) (*rawStream, error) {
	s.roundTrips.Add(1)
	return &rawStream{
		response:  &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
		reader:    &establishedFailureReader{session: s, prefix: strings.NewReader(s.prefix)},
		writer:    &establishedFailureWriter{session: s},
		closeFunc: func() {},
		// The production HTTP/3 wrapper: it reclassifies a no-error ApplicationError into the
		// net.ErrClosed shape and must not hide the typed cause from errors.As.
		wrapError: qtls.WrapError,
	}, nil
}

type establishedFailureReader struct {
	session *establishedFailureSession
	prefix  *strings.Reader
}

func (r *establishedFailureReader) Read(p []byte) (int, error) {
	if r.prefix.Len() > 0 {
		return r.prefix.Read(p)
	}
	if r.session.readErr == nil {
		return 0, io.EOF
	}
	if r.session.dieOnFailure {
		r.session.aliveOK.Store(false)
	}
	return 0, r.session.readErr
}

type establishedFailureWriter struct {
	session *establishedFailureSession
}

func (w *establishedFailureWriter) Write(p []byte) (int, error) {
	if w.session.writeErr == nil {
		return len(p), nil
	}
	if w.session.dieOnFailure {
		w.session.aliveOK.Store(false)
	}
	return 0, w.session.writeErr
}

func newEstablishedFailureSession(readErr, writeErr error, dieOnFailure bool) *establishedFailureSession {
	session := &establishedFailureSession{
		readErr:      readErr,
		writeErr:     writeErr,
		prefix:       "prefix",
		dieOnFailure: dieOnFailure,
	}
	session.aliveOK.Store(true)
	return session
}

// TestEstablishedHTTP3ConnectionErrorArmsRecovery drives each connection-level QUIC error shape
// through the real streamConn.Read path and checks the whole recovery: the error still reaches the
// caller, the dead session is released, the HTTP/3 cooldown is armed, and the next demand goes
// straight to HTTP/2 without another HTTP/3 attempt.
func TestEstablishedHTTP3ConnectionErrorArmsRecovery(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"remote application close", &quic.ApplicationError{Remote: true, ErrorCode: 0}},
		{"transport error", &quic.TransportError{Remote: true, ErrorCode: 0x0a}},
		{"idle timeout", &quic.IdleTimeoutError{}},
		{"stateless reset", &quic.StatelessResetError{}},
	}
	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			h3Session := newEstablishedFailureSession(testCase.err, nil, true)
			h2Session := newFakeSession()
			var h3Dials, h2Dials atomic.Int32
			client, _ := newFallbackTestClient(t,
				func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
				func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
			)

			conn, err := client.DialContext(testContext(t), fallbackDestination)
			require.NoError(t, err)
			require.Same(t, h3Session, carrierOf(t, client).conn)
			require.False(t, client.h3Cordoned())

			buf := make([]byte, len("prefix"))
			_, err = io.ReadFull(conn, buf)
			require.NoError(t, err)
			require.Equal(t, "prefix", string(buf))

			_, err = conn.Read(buf)
			require.Error(t, err, "the connection-level error must still reach the caller")
			require.ErrorIs(t, err, testCase.err)
			require.False(t, h3Session.alive(), "the fixture delivers the error only after the connection ended")

			require.True(t, client.h3Cordoned(),
				"a connection-level error on an established HTTP/3 stream did not arm the recovery verdict")
			require.Nil(t, carrierOf(t, client), "the dead HTTP/3 session stayed published for reuse")
			require.True(t, h3Session.closed.Load(), "the dead HTTP/3 session was not released")
			require.NoError(t, conn.Close())

			next, err := client.DialContext(testContext(t), fallbackDestination)
			require.NoError(t, err)
			require.NoError(t, next.Close())
			require.EqualValues(t, 1, h3Dials.Load(), "the next demand dialed HTTP/3 again although its carrier had just died")
			require.EqualValues(t, 1, h2Dials.Load(), "the recovery HTTP/2 session was not used")
			require.EqualValues(t, 1, h2Session.roundTrips.Load())
			require.True(t, fallbackSessionOf(client))
		})
	}
}

// TestEstablishedHTTP3WriteConnectionErrorArmsRecovery is the Write half: a stream that fails to
// upload because the connection died is the same carrier evidence as a failed Read.
func TestEstablishedHTTP3WriteConnectionErrorArmsRecovery(t *testing.T) {
	connectionError := &quic.TransportError{Remote: true, ErrorCode: 0x0a}
	h3Session := newEstablishedFailureSession(nil, connectionError, true)
	h2Session := newFakeSession()
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
	)

	conn, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	_, err = conn.Write([]byte("upload"))
	require.Error(t, err)
	require.ErrorIs(t, err, connectionError)
	require.True(t, client.h3Cordoned(), "a connection-level Write error did not arm the HTTP/3 recovery verdict")
	require.True(t, h3Session.closed.Load())
	require.NoError(t, conn.Close())

	next, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, next.Close())
	require.EqualValues(t, 1, h3Dials.Load())
	require.EqualValues(t, 1, h2Dials.Load())
	require.EqualValues(t, 1, h2Session.roundTrips.Load())
}

// TestEstablishedHTTP3StreamResetKeepsCarrierAndRecovery is the other side of the classifier: a
// STREAM-level reset cancels this CONNECT only. The HTTP/3 connection still carries other streams,
// so it stays published, no cooldown is armed, and the next demand reuses it without a new dial.
func TestEstablishedHTTP3StreamResetKeepsCarrierAndRecovery(t *testing.T) {
	streamError := &quic.StreamError{StreamID: 4, ErrorCode: 0x10c, Remote: true}
	h3Session := newEstablishedFailureSession(streamError, nil, false)
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return newFakeSession(), nil },
	)

	conn, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	session := carrierOf(t, client)
	require.NotNil(t, session)

	buf := make([]byte, len("prefix"))
	_, err = io.ReadFull(conn, buf)
	require.NoError(t, err)
	_, err = conn.Read(buf)
	require.Error(t, err)
	require.ErrorIs(t, err, streamError)

	require.False(t, client.h3Cordoned(), "a stream-level QUIC reset armed the HTTP/3 cooldown")
	require.False(t, session.retiring.Load(), "a stream-level reset retired the shared session")
	require.False(t, h3Session.closed.Load(), "a stream-level reset closed the shared connection")
	require.Same(t, session, carrierOf(t, client))
	require.NoError(t, conn.Close())

	next, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, next.Close())
	require.EqualValues(t, 1, h3Dials.Load(), "the healthy HTTP/3 session was not reused")
	require.Zero(t, h2Dials.Load())
	require.Same(t, session, carrierOf(t, client))
}

// TestEstablishedHTTP3DeadlineEOFAndLocalCancelAreNotCarrierEvidence pins the "caller, not the
// carrier" side of the stream boundary: a read deadline, a target's clean EOF and a cancelled
// request context leave both the session and the HTTP/3 verdict untouched.
func TestEstablishedHTTP3DeadlineEOFAndLocalCancelAreNotCarrierEvidence(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"read deadline", os.ErrDeadlineExceeded},
		{"caller cancellation", context.Canceled},
		{"target EOF", io.EOF},
	}
	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			h3Session := newEstablishedFailureSession(testCase.err, nil, false)
			var h3Dials, h2Dials atomic.Int32
			client, _ := newFallbackTestClient(t,
				func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
				func(context.Context) (sessionConn, error) { h2Dials.Add(1); return newFakeSession(), nil },
			)

			conn, err := client.DialContext(testContext(t), fallbackDestination)
			require.NoError(t, err)
			session := carrierOf(t, client)
			require.NotNil(t, session)

			buf := make([]byte, len("prefix"))
			_, err = io.ReadFull(conn, buf)
			require.NoError(t, err)
			_, err = conn.Read(buf)
			require.Error(t, err)
			require.ErrorIs(t, err, testCase.err)

			require.False(t, client.h3Cordoned(), "%s armed the HTTP/3 cooldown", testCase.name)
			require.False(t, session.retiring.Load())
			require.False(t, h3Session.closed.Load())
			require.Same(t, session, carrierOf(t, client))
			require.NoError(t, conn.Close())

			next, err := client.DialContext(testContext(t), fallbackDestination)
			require.NoError(t, err)
			require.NoError(t, next.Close())
			require.EqualValues(t, 1, h3Dials.Load())
			require.Zero(t, h2Dials.Load())
		})
	}
}

// TestDeadHTTP3SessionObservedByNextDemandArmsRecovery is the boundary the task names explicitly:
// getSession sees conn.alive()==false and must not immediately try HTTP/3 again. The connection
// ended on its own (its session was never closed locally), which is evidence about the carrier for
// the generation it belongs to; the next creation must go straight to HTTP/2.
func TestDeadHTTP3SessionObservedByNextDemandArmsRecovery(t *testing.T) {
	h3Session := newEstablishedFailureSession(nil, nil, false)
	h2Session := newFakeSession()
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
	)

	first, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.False(t, client.h3Cordoned())

	// The QUIC connection context ends outside this client (the peer closed it, or it timed out).
	// No stream surfaced the error first.
	h3Session.aliveOK.Store(false)

	next, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, next.Close())
	require.True(t, client.h3Cordoned(),
		"a connection that ended on its own armed no HTTP/3 recovery verdict")
	require.EqualValues(t, 1, h3Dials.Load(), "getSession re-tried HTTP/3 immediately after the connection ended")
	require.EqualValues(t, 1, h2Dials.Load())
	require.EqualValues(t, 1, h2Session.roundTrips.Load())
}

// TestEstablishedHTTP3ErrorFromRetiredSessionDoesNotCordon covers the stale-owner boundary: a
// session that RetireSuspect removed (and that still carries its old stream) dies later, after a
// new HTTP/3 session is already the carrier. That late error must not arm a verdict against the
// healthy replacement, and must not touch it.
func TestEstablishedHTTP3ErrorFromRetiredSessionDoesNotCordon(t *testing.T) {
	var h3Dials, h2Dials atomic.Int32
	firstSession := newEstablishedFailureSession(nil, nil, false)
	firstSession.prefix = ""
	secondSession := newEstablishedFailureSession(nil, nil, false)
	sessions := []*establishedFailureSession{firstSession, secondSession}
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			return sessions[h3Dials.Add(1)-1], nil
		},
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return newFakeSession(), nil },
	)

	first, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.Same(t, firstSession, carrierOf(t, client).conn)

	// Retire the first HTTP/3 session while its stream is still attached, then make the next
	// demand open the replacement on the same generation.
	client.RetireSuspect()
	require.True(t, firstSession.alive(), "RetireSuspect must not cut the established session")

	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.EqualValues(t, 2, h3Dials.Load())
	replacement := carrierOf(t, client)
	require.Same(t, secondSession, replacement.conn)
	require.False(t, replacement.retiring.Load())

	// The OLD session's connection now dies with a connection-level error on its established stream.
	firstSession.readErr = &quic.TransportError{Remote: true, ErrorCode: 0x0a}
	firstSession.dieOnFailure = true
	buf := make([]byte, 16)
	_, err = first.Read(buf)
	require.Error(t, err)

	require.False(t, client.h3Cordoned(), "a late error from a retired session armed a verdict against its replacement")
	require.Same(t, replacement, carrierOf(t, client))
	require.False(t, replacement.retiring.Load())
	require.False(t, secondSession.closed.Load())
	require.NoError(t, second.Close())

	next, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, next.Close())
	require.EqualValues(t, 2, h3Dials.Load(), "the healthy replacement session was not reused")
	require.Zero(t, h2Dials.Load())

	require.NoError(t, first.Close())
	require.Eventually(t, func() bool { return firstSession.closed.Load() }, 2*time.Second, 5*time.Millisecond,
		"the retired session did not close when its last stream returned")
}

// TestEstablishedHTTP3ErrorFromOldGenerationDoesNotCordon covers the network generation boundary:
// the connection is still the client's current session but the generation has moved on (Reset's
// late observation). Its error must not write a verdict into the new generation.
func TestEstablishedHTTP3ErrorFromOldGenerationDoesNotCordon(t *testing.T) {
	oldSession := newEstablishedFailureSession(nil, nil, false)
	oldSession.prefix = ""
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { return oldSession, nil },
		func(context.Context) (sessionConn, error) { return newFakeSession(), nil },
	)

	conn, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	client.generation++
	client.access.Unlock()

	oldSession.readErr = &quic.TransportError{Remote: true, ErrorCode: 0x0a}
	oldSession.dieOnFailure = true
	buf := make([]byte, 16)
	_, err = conn.Read(buf)
	require.Error(t, err)

	require.False(t, client.h3Cordoned(), "an error from the previous network generation armed the new generation's verdict")
	require.False(t, oldSession.closed.Load(), "an error from the previous generation closed a session it must not own")
	require.NoError(t, conn.Close())
}

// TestEstablishedHTTP3PacketConnConnectionErrorArmsRecovery checks the _udp2 surface: PacketConn
// reads and writes go through the same streamConn, so a connection that dies under a UDP
// association must reach the same recovery decision.
func TestEstablishedHTTP3PacketConnConnectionErrorArmsRecovery(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		h3Session := newEstablishedFailureSession(&quic.TransportError{Remote: true, ErrorCode: 0x0a}, nil, true)
		h3Session.prefix = ""
		h2Session := newFakeSession()
		var h3Dials, h2Dials atomic.Int32
		client, _ := newFallbackTestClient(t,
			func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
			func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
		)

		packetConn, err := client.ListenPacket(testContext(t))
		require.NoError(t, err)
		require.EqualValues(t, 1, h3Dials.Load())

		buf := make([]byte, 512)
		_, _, err = packetConn.ReadFrom(buf)
		require.Error(t, err)
		require.True(t, client.h3Cordoned(), "a connection-level error on a UDP association did not arm recovery")
		require.True(t, h3Session.closed.Load())
		require.NoError(t, packetConn.Close())

		next, err := client.ListenPacket(testContext(t))
		require.NoError(t, err)
		require.NoError(t, next.Close())
		require.EqualValues(t, 1, h3Dials.Load())
		require.EqualValues(t, 1, h2Dials.Load())
	})
	t.Run("write", func(t *testing.T) {
		h3Session := newEstablishedFailureSession(nil, &quic.TransportError{Remote: true, ErrorCode: 0x0a}, true)
		var h3Dials, h2Dials atomic.Int32
		client, _ := newFallbackTestClient(t,
			func(context.Context) (sessionConn, error) { h3Dials.Add(1); return h3Session, nil },
			func(context.Context) (sessionConn, error) { h2Dials.Add(1); return newFakeSession(), nil },
		)

		packetConn, err := client.ListenPacket(testContext(t))
		require.NoError(t, err)
		destination := M.ParseSocksaddr("127.0.0.1:53")

		_, err = packetConn.WriteTo([]byte("datagram"), destination.UDPAddr())
		require.Error(t, err)
		require.True(t, client.h3Cordoned(), "a connection-level Write error on a UDP association did not arm recovery")
		require.NoError(t, packetConn.Close())

		next, err := client.ListenPacket(testContext(t))
		require.NoError(t, err)
		require.NoError(t, next.Close())
		require.EqualValues(t, 1, h3Dials.Load())
		require.EqualValues(t, 1, h2Dials.Load())
	})
}

// TestGracefulHTTP2GoawayDuringTrialDrainsInsteadOfCuttingStream covers the T02 trial boundary
// when the kept HTTP/2 carrier receives a graceful GOAWAY: the candidate is adopted (there is no
// longer a carrier that can accept new streams) but the old HTTP/2 session still carries an
// established stream. Adopting the candidate must retire that session, not close the connection
// underneath its live stream.
func TestGracefulHTTP2GoawayDuringTrialDrainsInsteadOfCuttingStream(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var enterOnce sync.Once
	candidate := &scriptedSession{}
	candidate.respond = func(_ context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			enterOnce.Do(func() { close(entered) })
			<-release
			return okRawStream(), nil
		}
		return okRawStream(), nil
	}
	h2Session := &gracefullyClosingFakeSession{fakeSession: newFakeSession()}
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			if h3Calls.Add(1) == 1 {
				return nil, errors.New("quic handshake: udp unreachable")
			}
			return candidate, nil
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2Session, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 10 * time.Second
	client.creationBudget = 5 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	type dialResult struct {
		conn net.Conn
		err  error
	}
	result := make(chan dialResult, 1)
	go func() {
		conn, dialErr := client.DialContext(testContext(t), fallbackDestination)
		result <- dialResult{conn: conn, err: dialErr}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the recovery candidate never started its trial CONNECT")
	}

	// The kept HTTP/2 carrier receives GOAWAY: it refuses new streams (alive false) but the stream
	// already attached to it is still running (gracefullyClosing true).
	h2Session.goAway.Store(true)
	h2Session.aliveOK.Store(false)

	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err, "the demand was not served after the kept carrier received GOAWAY")
	require.True(t, carrier.retiring.Load(), "the GOAWAY carrier was not retired while the candidate was adopted")
	require.False(t, h2Session.closed.Load(), "adopting the candidate closed the GOAWAY carrier underneath its live stream")
	require.NoError(t, carrier.ctx.Err())
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())

	close(release)
	select {
	case firstResult := <-result:
		require.NoError(t, firstResult.err)
		require.NoError(t, firstResult.conn.Close())
	case <-time.After(5 * time.Second):
		t.Fatal("the trial CONNECT did not finish after it was released")
	}
	require.NoError(t, second.Close())

	// The old carrier closes only after its own established stream is closed.
	require.False(t, h2Session.closed.Load(), "the GOAWAY carrier was closed while its established stream was still attached")
	require.NoError(t, first.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond,
		"the retired HTTP/2 carrier did not drain after its stream closed")
	require.Eventually(t, func() bool { return h2Session.closed.Load() }, 2*time.Second, 5*time.Millisecond)
}

// countingNetworkDialer counts the physical transport attempts separately: a UDP dial is an
// HTTP/3 creation attempt, a TCP dial is an HTTP/2 one.
type countingNetworkDialer struct {
	*testDialer
	udp atomic.Int32
	tcp atomic.Int32
}

func (d *countingNetworkDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if network == N.NetworkUDP {
		d.udp.Add(1)
	} else {
		d.tcp.Add(1)
	}
	return d.testDialer.DialContext(ctx, network, destination)
}

// stopHTTP3Carrier closes only the HTTP/3 listener of a dual-protocol test node: it sends
// CONNECTION_CLOSE (H3_NO_ERROR) to the connected HTTP/3 clients while the node's TCP/HTTP/2
// listener keeps serving.
func stopHTTP3Carrier(t *testing.T, service *Service) {
	t.Helper()
	service.access.Lock()
	var closers []*http3Closer
	for closer := range service.closers {
		if typed, ok := closer.(*http3Closer); ok {
			closers = append(closers, typed)
		}
	}
	service.access.Unlock()
	require.NotEmpty(t, closers, "the test node has no HTTP/3 listener to close")
	for _, closer := range closers {
		require.NoError(t, closer.Close())
	}
}

// TestRealHTTP3EstablishedStreamCarrierDeathArmsRecovery is the protocol-level case: a real
// HTTP/3 session has carried echo bytes, the node's HTTP/3 side closes the QUIC connection while
// the HTTP/2 side keeps listening, and the established tunnel stream returns that connection-level
// error. The client must take that as carrier evidence: the HTTP/3 cooldown is armed, and the next
// demand opens a real HTTP/2 session without paying another HTTP/3 attempt (no UDP dial).
func TestRealHTTP3EstablishedStreamCarrierDeathArmsRecovery(t *testing.T) {
	node := startDualProtocolTestServer(t)
	echo := startEchoServer(t)
	dialer := &countingNetworkDialer{testDialer: &testDialer{}}
	client, err := NewClient(ClientOptions{
		Context:      context.Background(),
		Dialer:       dialer,
		Server:       node.address,
		TLSConfig:    node.client.Clone(),
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "real-established-carrier-death",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	client.connectBudget = 300 * time.Millisecond
	client.creationBudget = 5 * time.Second
	client.h3Budget = 2 * time.Second
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	conn, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoRoundTrip(t, conn, 4096)
	require.True(t, http3SessionOf(client), "the first session must be a real HTTP/3 one")
	session := carrierOf(t, client)
	require.NotNil(t, session)
	require.EqualValues(t, 1, dialer.udp.Load())
	require.EqualValues(t, 0, dialer.tcp.Load())

	// Kill only the node's HTTP/3 listener/protocol: the QUIC connection receives a CONNECTION_CLOSE
	// and every accepted stream surfaces the connection-level error.
	stopHTTP3Carrier(t, node.service)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, err = conn.Read(make([]byte, 16))
	require.Error(t, err)
	require.False(t, errors.Is(err, os.ErrDeadlineExceeded),
		"the established stream did not surface the HTTP/3 carrier's death: %v", err)
	require.True(t, client.h3Cordoned(),
		"real HTTP/3 connection death on an established stream did not arm the recovery verdict")

	started := time.Now()
	next, err := client.DialContext(ctx, echo)
	require.NoError(t, err, "the next demand did not recover over the real HTTP/2 leg")
	require.Less(t, time.Since(started), time.Second, "recovery paid another HTTP/3 timeout")
	require.EqualValues(t, 1, dialer.udp.Load(),
		"the next demand dialed HTTP/3 again although its carrier had just died")
	require.EqualValues(t, 1, dialer.tcp.Load())
	require.True(t, fallbackSessionOf(client), "the recovered session is not the HTTP/2 fallback")
	echoRoundTrip(t, next, 32*1024)
	require.NoError(t, next.Close())
	require.NoError(t, conn.Close())

	require.Eventually(t, func() bool { return session.ctx.Err() != nil }, 5*time.Second, 10*time.Millisecond,
		"the dead HTTP/3 session was not released")
	require.Eventually(t, func() bool {
		ledger := client.ResidencyLedger()
		return ledger.Draining == 0 && ledger.Live() == 1
	}, 5*time.Second, 10*time.Millisecond, "unexpected residency after recovery: %+v", client.ResidencyLedger())
}
