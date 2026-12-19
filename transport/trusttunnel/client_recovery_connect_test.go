//go:build with_quic

package trusttunnel

// P3-T02: the H2 -> H3 recovery candidate boundary.
//
// QUIC handshake + HTTP/3 SETTINGS prove that the candidate speaks HTTP/3. They do not prove it
// can carry a CONNECT. These cases pin the boundary between those layers:
//
//   - the healthy fallback HTTP/2 session keeps serving new demands and existing streams while
//     the candidate is established, claimed and probed with the initiator's real CONNECT;
//   - a candidate CONNECT that stalls, hits a connection-level QUIC error or a stream-level error
//     never retires the healthy HTTP/2 session; only a corroborated carrier failure arms the
//     HTTP/3 cooldown and closes the candidate;
//   - a 200/_check 200, or a CONNECT answer positively attributable to the target (the proven
//     X-Warning 301/310/311 rows), promotes the candidate; bare/unclassified statuses do not.
//     The superseded HTTP/2 session then drains its streams;
//   - authentication refusal keeps the existing session-dropping semantics without arming the
//     HTTP/3 cooldown, and a transport/stream failure never does the opposite;
//   - a late candidate result after Reset is closed, never published or promoted;
//   - a real QUIC peer that completes the handshake and SETTINGS but stalls CONNECT is never
//     announced as a published session, and the real HTTP/2 fallback keeps carrying payload.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing/common/auth"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// scriptedSession is a deterministic sessionConn for candidate-outcome cases. respond decides each
// CONNECT from the call number; a nil responder answers every CONNECT with 200 OK.
type scriptedSession struct {
	roundTrips atomic.Int32
	closed     atomic.Bool
	respond    func(ctx context.Context, call int32, authority string) (*rawStream, error)
}

func (s *scriptedSession) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	call := s.roundTrips.Add(1)
	if s.respond != nil {
		return s.respond(ctx, call, authority)
	}
	return okRawStream(), nil
}

func (s *scriptedSession) alive() bool { return !s.closed.Load() }

func (s *scriptedSession) close() error {
	s.closed.Store(true)
	return nil
}

func statusConnectStream(status int, header http.Header) *rawStream {
	return &rawStream{
		response:  &http.Response{StatusCode: status, Header: header},
		reader:    strings.NewReader(""),
		writer:    io.Discard,
		closeFunc: func() {},
		wrapError: func(err error) error { return err },
	}
}

func carrierOf(t *testing.T, client *Client) *clientSession {
	t.Helper()
	client.access.Lock()
	defer client.access.Unlock()
	return client.session
}

// openFallbackCarrier runs the initial H3 failure -> H2 fallback and expires the cooldown clock,
// leaving the healthy HTTP/2 session as the carrier and the next demand able to open one candidate.
func openFallbackCarrier(t *testing.T, client *Client, clock *atomic.Int64) (*clientSession, net.Conn) {
	t.Helper()
	conn, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	carrier := carrierOf(t, client)
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2, "the initial recovery must have published the HTTP/2 fallback")
	clock.Add(int64(2 * time.Second))
	return carrier, conn
}

// TestRecoveryCandidateStalledCONNECTKeepsHealthyHTTP2 pins the P3-T02 boundary: a QUIC handshake
// and the peer's HTTP/3 SETTINGS prove that the candidate speaks HTTP/3, not that it can carry a
// real CONNECT. A candidate whose CONNECT never answers must not retire the healthy HTTP/2 session
// the fallback produced, and the waiting demand must continue on that same HTTP/2 session without
// paying for another session creation.
func TestRecoveryCandidateStalledCONNECTKeepsHealthyHTTP2(t *testing.T) {
	stalled := &stalledSession{}
	recovered := newFakeSession()
	h2First := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			switch h3Calls.Add(1) {
			case 1:
				return nil, errors.New("quic handshake: udp unreachable")
			case 2:
				return stalled, nil
			default:
				// The stalled session was still alive() while its target was slow; after the short
				// cooldown a later candidate must be able to prove HTTP/3 again.
				return recovered, nil
			}
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 40 * time.Millisecond
	client.creationBudget = 2 * time.Second
	ctx := testContext(t)

	carrier, first := openFallbackCarrier(t, client, clock)
	require.EqualValues(t, 1, h2Calls.Load())

	second, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err, "a candidate that only completes its handshake and SETTINGS must not replace healthy HTTP/2")

	client.access.Lock()
	after := client.session
	trial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, after, "the healthy HTTP/2 session was replaced after the candidate CONNECT stalled")
	require.False(t, carrier.retiring.Load(), "the healthy HTTP/2 session was retired by a candidate CONNECT timeout")
	require.Nil(t, trial, "the failed candidate remained installed as the recovery candidate")
	require.EqualValues(t, 1, h2Calls.Load(), "the stalled candidate paid for a second HTTP/2 creation")
	require.EqualValues(t, 2, h3Calls.Load(), "exactly one HTTP/3 recovery candidate was created after the cooldown")
	require.True(t, stalled.closed.Load(), "the failed HTTP/3 candidate was not released")
	require.True(t, client.h3Cordoned(), "the failed candidate did not arm the HTTP/3 cooldown")
	require.EqualValues(t, 2, h2First.roundTrips.Load(), "the demand did not continue over the kept HTTP/2 session")
	require.EqualValues(t, 2, carrier.streams.Load(), "both streams must be owned by the kept HTTP/2 session")

	_, err = first.Write([]byte("still-alive-after-candidate"))
	require.NoError(t, err, "the stream that was already open on HTTP/2 was cut by the failed candidate")
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())

	// Inside the re-armed cooldown the same healthy carrier serves without another candidate or dial.
	require.NoError(t, dialFallback(t, ctx, client))
	require.EqualValues(t, 2, h3Calls.Load(), "a demand inside the re-armed window opened another candidate")
	require.EqualValues(t, 1, h2Calls.Load(), "a demand inside the re-armed window opened another HTTP/2 session")
	require.GreaterOrEqual(t, h2First.roundTrips.Load(), int32(3))

	// Once the short cooldown expires again, HTTP/3 really usable must be able to take over. The
	// previously stalled candidate was alive() before its discard, so this is the positive contrast
	// to "H3 still alive, only the target slow": a later trial may promote and the kept H2 drains,
	// with still only one H2 creation and one extra H3 candidate.
	clock.Add(int64(2 * time.Second))
	recoveredConn, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	afterPromotion := carrierOf(t, client)
	require.NotSame(t, carrier, afterPromotion)
	require.Equal(t, ProtocolHTTP3, afterPromotion.carrier)
	require.True(t, carrier.retiring.Load(), "the kept HTTP/2 session did not retire after the later H3 promotion")
	require.EqualValues(t, 3, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load(), "the later H3 promotion paid for another HTTP/2 creation")
	require.EqualValues(t, 1, recovered.roundTrips.Load())
	require.False(t, client.h3Cordoned(), "the succeeded later candidate left the HTTP/3 cooldown armed")
	require.NoError(t, recoveredConn.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond,
		"the superseded HTTP/2 session did not drain after the later H3 promotion")
}

// TestRecoveryCandidateConnectionErrorKeepsHealthyHTTP2 is the same boundary for an explicit
// connection-level QUIC failure: corroborated carrier evidence closes the candidate and arms the
// cooldown, but the kept HTTP/2 carrier is not retired and the demand is retried over it.
func TestRecoveryCandidateConnectionErrorKeepsHealthyHTTP2(t *testing.T) {
	connectionError := &quic.TransportError{Remote: true, ErrorCode: 0x0a}
	candidate := &scriptedSession{respond: func(context.Context, int32, string) (*rawStream, error) {
		return nil, connectionError
	}}
	h2First := newFakeSession()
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
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err, "an explicit QUIC connection error on the candidate must fall back to the kept HTTP/2")

	client.access.Lock()
	after := client.session
	trial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, after)
	require.False(t, carrier.retiring.Load())
	require.Nil(t, trial)
	require.True(t, candidate.closed.Load(), "the failed connection candidate was not released")
	require.True(t, client.h3Cordoned(), "a connection-level QUIC failure is carrier evidence and must arm the cooldown")
	require.EqualValues(t, 1, h2Calls.Load(), "the candidate failure paid for a second HTTP/2 session")
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, candidate.roundTrips.Load())
	require.EqualValues(t, 2, carrier.streams.Load())
	require.EqualValues(t, 2, h2First.roundTrips.Load())

	_, err = first.Write([]byte("connection-error-fallback"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
}

// refusingTargetHandler is a real node handler whose target refusal for one destination is the
// official wire shape: ServerConn.Fail(syscall.EHOSTUNREACH) answers 502 with X-Warning 301. Other
// destinations keep the normal echo behavior.
type refusingTargetHandler struct {
	*testHandler
	target string
	refuse atomic.Bool
}

func (h *refusingTargetHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	if h.refuse.Load() && metadata.Destination.String() == h.target {
		_ = conn.Fail(syscall.EHOSTUNREACH)
		return
	}
	h.testHandler.NewConnection(ctx, conn, metadata)
}

// startStatusHTTP3Peer starts a real HTTP/3 peer with the node's certificate and its own handler.
// It is used where the real TrustTunnel Service cannot emit the exact negative wire answer this
// test needs (a bare status with no X-Warning).
func startStatusHTTP3Peer(t *testing.T, serverTLS *testTLSConfig, handler http.Handler) *quic.Listener {
	t.Helper()
	config := serverTLS.config.Clone()
	config.NextProtos = []string{http3.NextProtoH3}
	listener, err := quic.ListenAddr("127.0.0.1:0", config, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
		MaxIdleTimeout:       10 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept(context.Background())
			if acceptErr != nil {
				return
			}
			go func() {
				server := &http3.Server{Handler: handler}
				_ = server.ServeQUICConn(conn)
			}()
		}
	}()
	return listener
}

// TestRealHTTP3CandidateTargetRefusalPromotesWithoutCordoning is the real-peer positive half of
// the narrowed promotion criterion: the candidate carries a CONNECT and the real node answers with
// 502 + X-Warning 301 for the destination. That answer is positively target-attributable, so the
// candidate is promoted, the error is returned unchanged, HTTP/3 is not cordoned, the old HTTP/2
// stream continues, and subsequent real payload moves over the promoted HTTP/3 session.
func TestRealHTTP3CandidateTargetRefusalPromotesWithoutCordoning(t *testing.T) {
	echo := startEchoServer(t)
	refuse := &refusingTargetHandler{testHandler: &testHandler{}, target: echo.String()}
	server := startDualProtocolTestServerWithHandler(t, refuse)

	logger := newRecordingContextLogger()
	client, err := NewClient(ClientOptions{
		Context:      context.Background(),
		Logger:       logger,
		Dialer:       &testDialer{},
		Server:       server.address,
		TLSConfig:    server.client.Clone(),
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "real-target-refusal",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	realConnectH3 := client.connectH3
	realConnectH2 := client.connectH2
	var h3Calls, h2Calls atomic.Int32
	client.connectH3 = func(ctx context.Context) (sessionConn, error) {
		if h3Calls.Add(1) == 1 {
			return nil, errors.New("quic handshake: udp unreachable (test)")
		}
		return realConnectH3(ctx)
	}
	client.connectH2 = func(ctx context.Context) (sessionConn, error) {
		h2Calls.Add(1)
		return realConnectH2(ctx)
	}
	client.connectBudget = 2 * time.Second
	client.creationBudget = 5 * time.Second
	client.h3Budget = 3 * time.Second
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	first, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoRoundTrip(t, first, 48*1024)
	carrier := carrierOf(t, client)
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2)
	require.EqualValues(t, 1, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.True(t, client.h3Cordoned())

	client.h3CordonUntil.Store(0)
	refuse.refuse.Store(true)
	_, err = client.DialContext(ctx, echo)
	var statusError *StatusError
	require.ErrorAs(t, err, &statusError)
	require.Equal(t, http.StatusBadGateway, statusError.StatusCode)
	require.Equal(t, WarningHostUnreachable, statusError.Warning)
	require.Contains(t, err.Error(), "Remote host is unreachable", "the target error must reach the caller unchanged")
	require.True(t, isTargetSideStatus(err))
	require.False(t, client.h3Cordoned(), "a positively target-attributable refusal must not cordon HTTP/3")

	after := carrierOf(t, client)
	require.NotSame(t, carrier, after, "the real target refusal did not promote the candidate")
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.True(t, carrier.retiring.Load(), "the superseded real HTTP/2 session was not retired")
	require.NoError(t, carrier.ctx.Err(), "promotion cut the stream the real HTTP/2 session still carried")
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load(), "the real target refusal paid for a second HTTP/2 session")
	h3Published, h2Published := publishedCarriers(logger)
	require.EqualValues(t, 1, h3Published, "the promoted real candidate was not logged as opened: %v", logger.debugMessages())
	require.GreaterOrEqual(t, h2Published, 1)
	require.EqualValues(t, 1, client.ResidencyLedger().Draining)

	echoRoundTrip(t, first, 16*1024)
	refuse.refuse.Store(false)
	second, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoRoundTrip(t, second, 32*1024)
	require.Same(t, after, carrierOf(t, client))
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load(), "a new demand after promotion re-dialled HTTP/2")
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestRealHTTP3CandidateBareUnknownStatusDoesNotPromoteOrKillHTTP2 is the real-peer negative half:
// the TCP leg is the real node (HTTP/2 fallback), the UDP leg is a real HTTP/3 peer with the node's
// certificate that answers a bare 503 with no X-Warning. The candidate is established (real QUIC +
// SETTINGS) and carries the CONNECT at the wire level, but the status is not attributable, so it
// must not be promoted: the same healthy HTTP/2 session remains current/not retiring, its existing
// stream keeps echoing, the trial stays alive/unclaimed for a later demand, and HTTP/3 is not
// cordoned.
func TestRealHTTP3CandidateBareUnknownStatusDoesNotPromoteOrKillHTTP2(t *testing.T) {
	node := startDualProtocolTestServer(t)
	echo := startEchoServer(t)
	bare := startStatusHTTP3Peer(t, node.serverTLS, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	relay := startTestRelayWith(t, node.address, M.SocksaddrFromNet(bare.Addr()))

	logger := newRecordingContextLogger()
	client, err := NewClient(ClientOptions{
		Context:      context.Background(),
		Logger:       logger,
		Dialer:       relay,
		Server:       relay.addr,
		TLSConfig:    node.client.Clone(),
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "real-bare-unknown-status",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	realConnectH3 := client.connectH3
	realConnectH2 := client.connectH2
	var h3Calls, h2Calls atomic.Int32
	client.connectH3 = func(ctx context.Context) (sessionConn, error) {
		if h3Calls.Add(1) == 1 {
			return nil, errors.New("quic handshake: udp unreachable (test)")
		}
		return realConnectH3(ctx)
	}
	client.connectH2 = func(ctx context.Context) (sessionConn, error) {
		h2Calls.Add(1)
		return realConnectH2(ctx)
	}
	client.connectBudget = 2 * time.Second
	client.creationBudget = 5 * time.Second
	client.h3Budget = 3 * time.Second
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	first, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoRoundTrip(t, first, 48*1024)
	carrier := carrierOf(t, client)
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2)
	require.EqualValues(t, 1, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.True(t, client.h3Cordoned())

	client.h3CordonUntil.Store(0)
	_, err = client.DialContext(ctx, echo)
	var statusError *StatusError
	require.ErrorAs(t, err, &statusError)
	require.Equal(t, http.StatusServiceUnavailable, statusError.StatusCode)
	require.Zero(t, statusError.Warning)
	require.False(t, isTargetSideStatus(err))
	require.False(t, client.h3Cordoned(), "a bare real HTTP/3 status was treated as a carrier failure")

	after := carrierOf(t, client)
	require.Same(t, carrier, after, "a bare 503 from the real HTTP/3 peer promoted the candidate")
	require.False(t, carrier.retiring.Load(), "a bare 503 retired the healthy real HTTP/2 session")
	require.NoError(t, carrier.ctx.Err())
	require.EqualValues(t, 1, h2Calls.Load(), "the unknown status paid for a second HTTP/2 session")
	require.EqualValues(t, 2, h3Calls.Load())
	client.access.Lock()
	trial := client.trial
	client.access.Unlock()
	require.NotNil(t, trial, "the real candidate that answered a bare status was discarded")
	require.False(t, trial.claimed)
	require.True(t, trial.session.conn.alive(), "the real HTTP/3 candidate connection was closed after a bare status")
	h3Published, _ := publishedCarriers(logger)
	require.Zero(t, h3Published, "a bare-status candidate was announced as a published HTTP/3 session")

	echoRoundTrip(t, first, 16*1024)
	require.NoError(t, first.Close())
}

// TestRecoveryCandidateStreamErrorKeepsBothCarriers pins the stream-level boundary: one failed
// CONNECT stream is not evidence about the connection. Neither the kept HTTP/2 nor HTTP/3 is
// retired or cordoned; the still-live candidate is kept unclaimed and the next demand proves it
// without another handshake.
func TestRecoveryCandidateStreamErrorKeepsBothCarriers(t *testing.T) {
	streamError := &quic.StreamError{StreamID: 0, ErrorCode: 0, Remote: true}
	candidate := &scriptedSession{}
	candidate.respond = func(_ context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			return nil, streamError
		}
		return okRawStream(), nil
	}
	h2First := newFakeSession()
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
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	_, err := client.DialContext(testContext(t), fallbackDestination)
	require.ErrorIs(t, err, streamError, "the stream-level failure must reach the caller unchanged")

	client.access.Lock()
	still := client.session
	trial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, still, "a stream-level error on the candidate retired the healthy HTTP/2 session")
	require.False(t, carrier.retiring.Load())
	require.NotNil(t, trial, "a stream-level error discarded the still-live candidate")
	require.False(t, trial.claimed, "the stream-level failure left the candidate claimed")
	require.False(t, candidate.closed.Load(), "a stream-level error closed the candidate connection")
	require.False(t, client.h3Cordoned(), "a stream-level error cordoned the whole node's HTTP/3")
	require.EqualValues(t, 1, h2Calls.Load())
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, candidate.roundTrips.Load())

	// The next demand proves the same candidate (no second handshake) and promotes it on success.
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	after := client.session
	trialAfter := client.trial
	client.access.Unlock()
	require.NotSame(t, carrier, after)
	require.Same(t, trial.session, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.True(t, carrier.retiring.Load(), "the HTTP/2 session must retire once the candidate carried a CONNECT")
	require.Nil(t, trialAfter)
	require.EqualValues(t, 2, candidate.roundTrips.Load(), "the candidate was not reused for the next demand")
	require.EqualValues(t, 2, h3Calls.Load(), "the next demand opened another HTTP/3 candidate")
	require.EqualValues(t, 1, h2Calls.Load(), "a second HTTP/2 session was created")
	require.False(t, client.h3Cordoned())

	_, err = first.Write([]byte("old-h2-stream-across-promotion"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond,
		"the superseded HTTP/2 session did not drain after its last stream")
}

// TestRecoveryCandidatePartialResponseKeepsHealthyHTTP2 pins the cut-off response case: a reply
// that stops before it is a complete CONNECT answer is not a carrier for business work. It closes
// the candidate and arms the bounded HTTP/3 verdict so the next independent demand is served by
// the healthy HTTP/2 carrier without another H3 handshake; only after the cooldown expires may a
// new candidate be tried again.
func TestRecoveryCandidatePartialResponseKeepsHealthyHTTP2(t *testing.T) {
	candidate := &scriptedSession{respond: func(context.Context, int32, string) (*rawStream, error) {
		return nil, io.ErrUnexpectedEOF
	}}
	freshH3 := newFakeSession()
	h2First := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			switch h3Calls.Add(1) {
			case 1:
				return nil, errors.New("quic handshake: udp unreachable")
			case 2:
				return candidate, nil
			default:
				return freshH3, nil
			}
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	_, err := client.DialContext(testContext(t), fallbackDestination)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	client.access.Lock()
	after := client.session
	trial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, after, "a partial CONNECT response retired the healthy HTTP/2 session")
	require.False(t, carrier.retiring.Load())
	require.Nil(t, trial)
	require.True(t, candidate.closed.Load(), "the partial-response candidate was not released")
	require.EqualValues(t, 1, h2Calls.Load(), "the partial response paid for a second HTTP/2 session")
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, candidate.roundTrips.Load())
	require.True(t, client.h3Cordoned(),
		"an unclassified trial CONNECT failure left no bounded verdict; every new demand would handshake again")

	// Four independent demands inside the window must all ride the same healthy HTTP/2 session,
	// not open another H3 handshake for the same unexplained failure.
	for demand := int32(0); demand < 4; demand++ {
		served, dialErr := client.DialContext(testContext(t), fallbackDestination)
		require.NoError(t, dialErr, "independent demand %d failed after the bounded trial verdict", demand+1)
		require.EqualValues(t, 2, h3Calls.Load(),
			"independent demand %d repeated the failed H3 handshake instead of using H2", demand+1)
		require.EqualValues(t, 1, h2Calls.Load(), "independent demand %d paid for a second HTTP/2 session", demand+1)
		require.EqualValues(t, demand+2, h2First.roundTrips.Load(),
			"independent demand %d was not carried by the kept HTTP/2 session", demand+1)
		require.Same(t, carrier, carrierOf(t, client))
		require.False(t, carrier.retiring.Load())
		require.Equal(t, ProtocolHTTP2, carrier.carrier)
		require.NoError(t, served.Close())
	}

	// After the short cooldown a fresh candidate may try again (bounded retry, not a permanent
	// verdict) and, when it actually works, promotes and drains the old H2.
	clock.Add(int64(2 * time.Second))
	recovered, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	afterPromotion := carrierOf(t, client)
	require.NotSame(t, carrier, afterPromotion)
	require.Equal(t, ProtocolHTTP3, afterPromotion.carrier)
	require.True(t, carrier.retiring.Load())
	require.EqualValues(t, 3, h3Calls.Load(), "the expired cooldown did not allow one bounded new HTTP/3 attempt")
	require.EqualValues(t, 1, h2Calls.Load())
	require.EqualValues(t, 1, freshH3.roundTrips.Load())
	require.False(t, client.h3Cordoned())
	_, err = first.Write([]byte("old-h2-after-partial-response"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, recovered.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestEstablishedHTTP3UnclassifiedFailureDoesNotCordon guards the other side of the new bounded
// trial verdict: once HTTP/3 was positively proven and is the current carrier, an unclassified
// CONNECT failure follows the existing ordinary-session rules (retire that session) and must not
// arm the HTTP/3 cooldown or divert the retry to HTTP/2. Only an unproven trial arms the verdict.
func TestEstablishedHTTP3UnclassifiedFailureDoesNotCordon(t *testing.T) {
	carrierConn := &scriptedSession{}
	carrierConn.respond = func(_ context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			return okRawStream(), nil
		}
		return nil, io.ErrUnexpectedEOF
	}
	freshH3 := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			if h3Calls.Add(1) == 1 {
				return carrierConn, nil
			}
			return freshH3, nil
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return newFakeSession(), nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	carrier := carrierOf(t, client)
	require.NotNil(t, carrier)
	require.Equal(t, ProtocolHTTP3, carrier.carrier)
	require.False(t, carrier.fallbackH2)
	require.EqualValues(t, 1, h3Calls.Load())
	require.Zero(t, h2Calls.Load())

	second, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err, "an established HTTP/3 carrier must recover on a fresh HTTP/3 session, not be cordoned")
	require.False(t, client.h3Cordoned(), "an unclassified failure on proven HTTP/3 armed the cooldown")
	require.EqualValues(t, 2, h3Calls.Load(), "the retry was diverted to HTTP/2 by a wrong cooldown")
	require.Zero(t, h2Calls.Load(), "proven HTTP/3 was treated as an unproven trial")
	after := carrierOf(t, client)
	require.NotSame(t, carrier, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.True(t, carrier.retiring.Load())
	require.EqualValues(t, 1, freshH3.roundTrips.Load())
	_, err = first.Write([]byte("old-h3-stream-after-generic-failure"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestRecoveryCandidatePartialBusinessResponseDoesNotRetireCarrier pins the layer after a 200:
// the candidate carried a complete CONNECT and is promoted, then its response body is truncated.
// That is a stream-level failure, not evidence against the carrier: HTTP/3 stays current, is not
// cordoned, and subsequent demands keep using it while the superseded HTTP/2 session drains.
func TestRecoveryCandidatePartialBusinessResponseDoesNotRetireCarrier(t *testing.T) {
	candidate := &scriptedSession{}
	candidate.respond = func(_ context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			return &rawStream{
				response:  &http.Response{StatusCode: http.StatusOK, Header: http.Header{}},
				reader:    &truncatedReader{prefix: strings.NewReader("partial"), err: io.ErrUnexpectedEOF},
				writer:    io.Discard,
				closeFunc: func() {},
				wrapError: func(err error) error { return err },
			}, nil
		}
		return okRawStream(), nil
	}
	h2First := newFakeSession()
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
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	conn, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	received, err := io.ReadAll(conn)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.Equal(t, "partial", string(received), "the bytes a truncated response did deliver must reach the caller")
	require.NoError(t, conn.Close())

	after := carrierOf(t, client)
	require.NotSame(t, carrier, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.False(t, after.retiring.Load(), "a truncated business response retired the HTTP/3 carrier")
	require.NoError(t, after.ctx.Err(), "a truncated business response closed the HTTP/3 carrier")
	require.False(t, client.h3Cordoned(), "a truncated business response cordoned HTTP/3")
	require.True(t, carrier.retiring.Load(), "the HTTP/2 session should have retired when the CONNECT was answered")
	require.False(t, candidate.closed.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.EqualValues(t, 2, h3Calls.Load())

	third, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.Same(t, after, carrierOf(t, client))
	require.EqualValues(t, 2, candidate.roundTrips.Load())
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())

	_, err = first.Write([]byte("old-h2-between-partial-and-new-demand"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, third.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestRecoveryCandidateQuickFailureAfterPromotionFallsBackAgain pins "it recovered and then failed
// immediately": the candidate is promoted by a real successful CONNECT, its next demand stalls on
// the establishment budget, and the client must arm the HTTP/3 cooldown and recover on a fresh
// HTTP/2 session instead of staying stuck on a carrier that just proved silent.
func TestRecoveryCandidateQuickFailureAfterPromotionFallsBackAgain(t *testing.T) {
	candidate := &scriptedSession{}
	candidate.respond = func(ctx context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			return okRawStream(), nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	h2First := newFakeSession()
	h2Second := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			if h3Calls.Add(1) == 1 {
				return nil, errors.New("quic handshake: udp unreachable")
			}
			return candidate, nil
		},
		func(context.Context) (sessionConn, error) {
			if h2Calls.Add(1) == 1 {
				return h2First, nil
			}
			return h2Second, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 40 * time.Millisecond
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	require.NoError(t, first.Close())
	recovered, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, recovered.Close())
	promoted := carrierOf(t, client)
	require.NotSame(t, carrier, promoted)
	require.Equal(t, ProtocolHTTP3, promoted.carrier)
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond,
		"the superseded HTTP/2 session did not drain before the recovery was re-tested")
	require.EqualValues(t, 1, candidate.roundTrips.Load())

	next, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err, "a carrier that fails immediately after recovery did not fall back to a fresh HTTP/2 session")
	require.EqualValues(t, 2, candidate.roundTrips.Load())
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 2, h2Calls.Load())
	require.True(t, client.h3Cordoned(), "the immediate failure did not arm the HTTP/3 cooldown")
	require.True(t, candidate.closed.Load(), "the silent recovered HTTP/3 session was not released")
	after := carrierOf(t, client)
	require.NotSame(t, promoted, after)
	require.True(t, after.fallbackH2, "the session after the immediate failure is not the HTTP/2 fallback")
	require.Equal(t, ProtocolHTTP2, after.carrier)
	require.False(t, after.retiring.Load())
	require.EqualValues(t, 1, h2Second.roundTrips.Load())
	require.NoError(t, next.Close())
}

// TestRecoveryCandidateTargetRefusalPromotesWithoutCordoning pins the target-vs-carrier split: a
// 502 + X-Warning is the server's statement about the destination, delivered by the candidate.
// The candidate did carry a real CONNECT, so it replaces HTTP/2 normally; the target verdict is
// returned unchanged and HTTP/3 is not cordoned.
func TestRecoveryCandidateTargetRefusalPromotesWithoutCordoning(t *testing.T) {
	candidate := &scriptedSession{}
	candidate.respond = func(_ context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			return statusConnectStream(http.StatusBadGateway, http.Header{
				headerWarning: []string{"301 - Remote host is unreachable"},
			}), nil
		}
		return okRawStream(), nil
	}
	h2First := newFakeSession()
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
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	_, err := client.DialContext(testContext(t), fallbackDestination)
	var statusError *StatusError
	require.ErrorAs(t, err, &statusError)
	require.Equal(t, http.StatusBadGateway, statusError.StatusCode)
	require.Equal(t, WarningHostUnreachable, statusError.Warning)

	client.access.Lock()
	after := client.session
	trial := client.trial
	client.access.Unlock()
	require.NotSame(t, carrier, after, "the answered CONNECT did not promote the candidate")
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.True(t, carrier.retiring.Load(), "the superseded HTTP/2 session was not retired after promotion")
	require.NoError(t, carrier.ctx.Err(), "promotion cut a stream already carried by HTTP/2")
	require.Nil(t, trial)
	require.False(t, client.h3Cordoned(), "a target-side status must not be treated as an HTTP/3 failure")
	require.False(t, candidate.closed.Load())
	require.EqualValues(t, 1, h2Calls.Load(), "promotion created a second HTTP/2 session")
	require.EqualValues(t, 2, h3Calls.Load())

	ledger := client.ResidencyLedger()
	require.EqualValues(t, 1, ledger.Draining, "the superseded HTTP/2 session must be draining while its stream runs")
	require.EqualValues(t, 1, ledger.Active+ledger.Idle)

	// The promoted HTTP/3 candidate carries the next demand; the old HTTP/2 stream keeps working.
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.EqualValues(t, 2, candidate.roundTrips.Load())
	_, err = first.Write([]byte("old-h2-across-target-refusal"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestRecoveryCandidateAuthRefusalPreservesSemantics pins the authentication branch: 407 still
// drops the session(s) and returns ErrAuthenticationRequired, but it is not a UDP-path verdict and
// therefore does not arm the HTTP/3 cooldown. The next demand is free to try HTTP/3 again.
func TestRecoveryCandidateAuthRefusalPreservesSemantics(t *testing.T) {
	candidate := &scriptedSession{respond: func(context.Context, int32, string) (*rawStream, error) {
		return statusConnectStream(http.StatusProxyAuthRequired, http.Header{}), nil
	}}
	h3Fresh := newFakeSession()
	h2First := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			switch h3Calls.Add(1) {
			case 1:
				return nil, errors.New("quic handshake: udp unreachable")
			case 2:
				return candidate, nil
			default:
				return h3Fresh, nil
			}
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	_, err := client.DialContext(testContext(t), fallbackDestination)
	require.ErrorIs(t, err, ErrAuthenticationRequired)
	var statusError *StatusError
	require.ErrorAs(t, err, &statusError)
	require.Equal(t, http.StatusProxyAuthRequired, statusError.StatusCode)

	client.access.Lock()
	sessionAfter := client.session
	trialAfter := client.trial
	client.access.Unlock()
	require.Nil(t, sessionAfter, "a 407 must still drop the carrier session")
	require.Nil(t, trialAfter)
	require.True(t, candidate.closed.Load(), "the refused candidate was not released")
	require.True(t, carrier.ctx.Err() != nil, "a 407 must still drop the fallback session it refused")
	require.False(t, client.h3Cordoned(), "a credential refusal is not an HTTP/3 path failure")
	require.EqualValues(t, 1, h2Calls.Load())
	require.EqualValues(t, 2, h3Calls.Load())

	// Without a cooldown the next demand opens HTTP/3 immediately and succeeds on it.
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	after := client.session
	client.access.Unlock()
	require.NotNil(t, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.EqualValues(t, 3, h3Calls.Load(), "the refused credentials kept HTTP/3 off the node")
	require.EqualValues(t, 1, h2Calls.Load())
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
}

// TestRecoveryCandidateOneAtATimeAndCancellationReleasesClaim covers concurrency and cancellation:
// while one demand proves the candidate with a blocked CONNECT, other demands are served by the
// healthy HTTP/2 session immediately; cancelling the proving demand closes nothing and returns the
// claim, so the next demand proves the SAME candidate (no extra handshake) and promotes it.
func TestRecoveryCandidateOneAtATimeAndCancellationReleasesClaim(t *testing.T) {
	entered := make(chan struct{})
	var enterOnce sync.Once
	candidate := &scriptedSession{}
	candidate.respond = func(ctx context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			enterOnce.Do(func() { close(entered) })
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return okRawStream(), nil
	}
	h2First := newFakeSession()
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
			return h2First, nil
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
	ctxA, cancelA := context.WithCancel(testContext(t))
	defer cancelA()
	resultA := make(chan dialResult, 1)
	go func() {
		conn, err := client.DialContext(ctxA, fallbackDestination)
		resultA <- dialResult{conn: conn, err: err}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the recovery candidate never sent its trial CONNECT")
	}

	client.access.Lock()
	require.Same(t, carrier, client.session, "the healthy HTTP/2 session was replaced while the candidate CONNECT was pending")
	require.False(t, carrier.retiring.Load())
	trial := client.trial
	client.access.Unlock()
	require.NotNil(t, trial)
	require.True(t, trial.claimed)

	// Another demand must not queue behind the candidate: the healthy HTTP/2 session serves it.
	resultB := make(chan dialResult, 1)
	go func() {
		conn, err := client.DialContext(testContext(t), fallbackDestination)
		resultB <- dialResult{conn: conn, err: err}
	}()
	var servedB net.Conn
	select {
	case result := <-resultB:
		require.NoError(t, result.err)
		servedB = result.conn
	case <-time.After(2 * time.Second):
		t.Fatal("a demand queued behind the candidate although healthy HTTP/2 was serving")
	}
	require.EqualValues(t, 1, candidate.roundTrips.Load(), "the concurrent demand touched the trial candidate")
	require.EqualValues(t, 2, h2First.roundTrips.Load(), "the concurrent demand did not ride the kept HTTP/2 session")
	require.EqualValues(t, 1, h2Calls.Load())

	// Cancel the demand proving the candidate: this is not carrier evidence. The candidate stays
	// alive and its claim is released for a later demand to prove.
	cancelA()
	select {
	case result := <-resultA:
		require.ErrorIs(t, result.err, context.Canceled)
		require.Nil(t, result.conn)
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled candidate demand did not return")
	}
	require.False(t, candidate.closed.Load(), "a caller cancellation closed the candidate")
	client.access.Lock()
	require.Same(t, carrier, client.session, "a caller cancellation retired the healthy HTTP/2 session")
	require.False(t, carrier.retiring.Load())
	require.NotNil(t, client.trial)
	require.False(t, client.trial.claimed, "the cancelled demand left the candidate claimed forever")
	client.access.Unlock()
	require.False(t, client.h3Cordoned(), "a caller cancellation armed the HTTP/3 cooldown")

	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	after := client.session
	trialAfter := client.trial
	client.access.Unlock()
	require.NotSame(t, carrier, after)
	require.Same(t, trial.session, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.True(t, carrier.retiring.Load())
	require.Nil(t, trialAfter)
	require.EqualValues(t, 2, candidate.roundTrips.Load(), "the next demand did not reuse the established candidate")
	require.EqualValues(t, 2, h3Calls.Load(), "cancellation caused another HTTP/3 handshake")
	require.EqualValues(t, 1, h2Calls.Load())

	_, err = first.Write([]byte("old-h2-across-cancel-and-promotion"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, servedB.Close())
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestRecoveryCandidateIsAdoptedWhenFallbackCarrierRetiresDuringTrial pins the case where the old
// carrier is gone while the candidate is still unproven: there is nothing healthy left to protect,
// so the candidate becomes the current session instead of being dropped or spawning a second
// handshake. Its trial claimant keeps its own stream and the adopted session serves other demands.
func TestRecoveryCandidateIsAdoptedWhenFallbackCarrierRetiresDuringTrial(t *testing.T) {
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
	h2First := newFakeSession()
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
			return h2First, nil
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
	resultA := make(chan dialResult, 1)
	go func() {
		conn, err := client.DialContext(testContext(t), fallbackDestination)
		resultA <- dialResult{conn: conn, err: err}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the recovery candidate never started its trial CONNECT")
	}

	// The reuse boundary retires the fallback HTTP/2 session while its stream is still open and the
	// candidate trial is still in flight. With no current carrier left, the next demand adopts the
	// candidate instead of opening another session.
	client.RetireSuspect()
	require.True(t, carrier.retiring.Load())
	client.access.Lock()
	during := client.session
	client.access.Unlock()
	require.Nil(t, during, "RetireSuspect did not detach the fallback HTTP/2 carrier")

	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err, "the candidate was not adopted when the fallback HTTP/2 retired")
	client.access.Lock()
	after := client.session
	trial := client.trial
	client.access.Unlock()
	require.NotSame(t, carrier, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.Nil(t, trial, "the adopted candidate was still tracked as a trial")
	require.EqualValues(t, 2, candidate.roundTrips.Load(), "the adopted candidate did not serve the new demand")
	require.EqualValues(t, 2, h3Calls.Load(), "adoption opened another HTTP/3 session")
	require.EqualValues(t, 1, h2Calls.Load(), "adoption opened another HTTP/2 session")

	close(release)
	var firstCandidateConn net.Conn
	select {
	case result := <-resultA:
		require.NoError(t, result.err)
		firstCandidateConn = result.conn
	case <-time.After(5 * time.Second):
		t.Fatal("the candidate trial did not finish after its held CONNECT was released")
	}
	require.Same(t, after, carrierOf(t, client))
	require.EqualValues(t, 2, candidate.roundTrips.Load())
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())

	// The superseded HTTP/2 stream still works and drains after its close; both candidate streams
	// are serviced by the adopted carrier.
	_, err = first.Write([]byte("old-h2-after-adoption"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	require.NoError(t, firstCandidateConn.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond,
		"the retired HTTP/2 session did not close after its last stream")
}

// TestRecoveryCandidateIdleTimeoutReleasesUnclaimedCandidate pins the resource bound for a
// candidate nobody proved: IdleTimeout applies to the trial session just like any other session, so
// an unclaimed candidate cannot hold a QUIC socket forever after its demand was cancelled. The
// healthy HTTP/2 carrier stays.
func TestRecoveryCandidateIdleTimeoutReleasesUnclaimedCandidate(t *testing.T) {
	entered := make(chan struct{})
	var enterOnce sync.Once
	candidate := &scriptedSession{}
	candidate.respond = func(ctx context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			enterOnce.Do(func() { close(entered) })
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return okRawStream(), nil
	}
	h2First := newFakeSession()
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
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 10 * time.Second
	client.creationBudget = 5 * time.Second
	client.idleTimeout = 50 * time.Millisecond

	carrier, first := openFallbackCarrier(t, client, clock)
	ctxA, cancelA := context.WithCancel(testContext(t))
	result := make(chan error, 1)
	go func() {
		conn, err := client.DialContext(ctxA, fallbackDestination)
		if conn != nil {
			_ = conn.Close()
		}
		result <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the recovery candidate never started its trial CONNECT")
	}
	cancelA()
	require.ErrorIs(t, <-result, context.Canceled)
	require.False(t, candidate.closed.Load(), "the idle watcher closed the candidate before it was idle")
	client.access.Lock()
	unclaimed := client.trial
	client.access.Unlock()
	require.NotNil(t, unclaimed, "the cancelled demand lost the candidate immediately")
	require.False(t, unclaimed.claimed)

	require.Eventually(t, func() bool {
		client.access.Lock()
		defer client.access.Unlock()
		return client.trial == nil && candidate.closed.Load()
	}, 4*time.Second, 20*time.Millisecond,
		"an unclaimed candidate outlived IdleTimeout (%+v)", client.ResidencyLedger())
	client.access.Lock()
	after := client.session
	client.access.Unlock()
	require.Same(t, carrier, after, "the unclaimed candidate's idle close retired the healthy HTTP/2 session")
	require.False(t, carrier.retiring.Load())
	_, err := first.Write([]byte("old-h2-after-unclaimed-candidate-idle"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
}

// TestRecoveryCandidateLateResultAfterResetIsClosed pins the network epoch boundary: a candidate
// creation that completes after Reset belongs to the old generation and is closed, not published
// or promoted. The next demand creates a fresh HTTP/3 session on the new generation.
func TestRecoveryCandidateLateResultAfterResetIsClosed(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	lateCandidate := newFakeSession()
	freshH3 := newFakeSession()
	h2First := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			switch h3Calls.Add(1) {
			case 1:
				return nil, errors.New("quic handshake: udp unreachable")
			case 2:
				close(started)
				<-release
				return lateCandidate, nil
			default:
				return freshH3, nil
			}
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.creationBudget = 5 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	require.NoError(t, first.Close())

	result := make(chan error, 1)
	go func() {
		conn, err := client.DialContext(testContext(t), fallbackDestination)
		if conn != nil {
			_ = conn.Close()
		}
		result <- err
	}()
	<-started
	client.Reset() // the network changes while the candidate's HTTP/3 creation is in flight
	close(release)
	require.Error(t, <-result, "a creation discarded by Reset must not serve its waiting demand")

	require.True(t, lateCandidate.closed.Load(), "a late candidate from the old generation was not closed")
	require.True(t, h2First.closed.Load(), "Reset did not close the old carrier")
	require.True(t, carrier.ctx.Err() != nil)
	client.access.Lock()
	sessionAfter := client.session
	trialAfter := client.trial
	pendingAfter := client.pending
	client.access.Unlock()
	require.Nil(t, sessionAfter, "the late candidate from the old generation was published")
	require.Nil(t, trialAfter)
	require.Nil(t, pendingAfter)
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())

	// The new generation prefers HTTP/3 again and creates a healthy session.
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	after := carrierOf(t, client)
	require.NotNil(t, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.EqualValues(t, 3, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.NoError(t, second.Close())
}

// TestRecoveryCandidateCheckPromotesThroughProtocolProbe pins the explicit control-plane path:
// _check on the candidate is a real protocol answer and may promote it without waiting for a
// business CONNECT. A failed _check discards only the candidate, arms the cooldown and leaves the
// healthy HTTP/2 carrier serving.
func TestRecoveryCandidateCheckPromotesThroughProtocolProbe(t *testing.T) {
	t.Run("success promotes", func(t *testing.T) {
		candidate := newFakeSession()
		h2First := newFakeSession()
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
				return h2First, nil
			},
		)
		client.h3Budget = 10 * time.Second
		client.connectBudget = 2 * time.Second
		client.creationBudget = 2 * time.Second

		carrier, first := openFallbackCarrier(t, client, clock)
		require.NoError(t, client.Check(testContext(t)))
		after := carrierOf(t, client)
		require.NotSame(t, carrier, after)
		require.Equal(t, ProtocolHTTP3, after.carrier)
		require.True(t, carrier.retiring.Load())
		require.NoError(t, carrier.ctx.Err(), "the _check promotion cut the stream already on HTTP/2")
		require.EqualValues(t, 1, candidate.roundTrips.Load(), "the candidate did not receive the _check probe")
		require.EqualValues(t, 2, h3Calls.Load())
		require.EqualValues(t, 1, h2Calls.Load())
		_, err := first.Write([]byte("old-h2-across-check-promotion"))
		require.NoError(t, err)
		require.NoError(t, first.Close())
		require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
	})

	t.Run("failure keeps HTTP2", func(t *testing.T) {
		candidate := &scriptedSession{respond: func(context.Context, int32, string) (*rawStream, error) {
			return nil, errors.New("probe failed")
		}}
		h2First := newFakeSession()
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
				return h2First, nil
			},
		)
		client.h3Budget = 10 * time.Second
		client.connectBudget = 2 * time.Second
		client.creationBudget = 2 * time.Second

		carrier, first := openFallbackCarrier(t, client, clock)
		err := client.Check(testContext(t))
		require.ErrorContains(t, err, "probe failed")
		client.access.Lock()
		after := client.session
		trial := client.trial
		client.access.Unlock()
		require.Same(t, carrier, after, "a failed _check probe retired the healthy HTTP/2 session")
		require.False(t, carrier.retiring.Load())
		require.Nil(t, trial)
		require.True(t, candidate.closed.Load(), "the failed candidate was not released")
		require.True(t, client.h3Cordoned(), "a failed _check probe did not arm the HTTP/3 cooldown")
		require.EqualValues(t, 1, h2Calls.Load(), "a failed candidate probe paid for a second HTTP/2 session")
		require.EqualValues(t, 2, h3Calls.Load())

		// The next demand inside the cooldown rides the same HTTP/2 session.
		second, err := client.DialContext(testContext(t), fallbackDestination)
		require.NoError(t, err)
		require.Same(t, carrier, carrierOf(t, client))
		require.EqualValues(t, 2, h3Calls.Load())
		require.EqualValues(t, 1, h2Calls.Load())
		require.NoError(t, first.Close())
		require.NoError(t, second.Close())
	})
}

// TestRecoveryCandidateUnknownStatusDoesNotPromoteOrKillHTTP2 pins the narrowed promotion
// criterion: a bare 502/503, or a 502 carrying only an unproven advisory warning (302), proves
// only that something answered. It must not retire the healthy HTTP/2 carrier, must not cordon
// HTTP/3, and must leave the one trial available for a later answer that is actually positive. A
// later 200 on the same candidate promotes it without another handshake.
func TestRecoveryCandidateUnknownStatusDoesNotPromoteOrKillHTTP2(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		header      http.Header
		wantWarning int
	}{
		{name: "bare 502", status: http.StatusBadGateway},
		{name: "bare 503", status: http.StatusServiceUnavailable},
		{name: "502 unproven warning 302", status: http.StatusBadGateway,
			header: http.Header{headerWarning: []string{"302 - Connection timed out"}}, wantWarning: WarningTimeout},
	}
	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			candidate := &scriptedSession{}
			candidate.respond = func(_ context.Context, call int32, _ string) (*rawStream, error) {
				if call == 1 {
					return statusConnectStream(testCase.status, testCase.header), nil
				}
				return okRawStream(), nil
			}
			h2First := newFakeSession()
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
					return h2First, nil
				},
			)
			client.h3Budget = 10 * time.Second
			client.connectBudget = 2 * time.Second
			client.creationBudget = 2 * time.Second

			carrier, first := openFallbackCarrier(t, client, clock)
			_, err := client.DialContext(testContext(t), fallbackDestination)
			var statusError *StatusError
			require.ErrorAs(t, err, &statusError)
			require.Equal(t, testCase.status, statusError.StatusCode)
			require.Equal(t, testCase.wantWarning, statusError.Warning)
			require.False(t, isTargetSideStatus(err), "an unproven status must not be classified as target-attributable")

			client.access.Lock()
			after := client.session
			trial := client.trial
			client.access.Unlock()
			require.Same(t, carrier, after, "an unknown status promoted the candidate / retired the healthy HTTP/2")
			require.False(t, carrier.retiring.Load())
			require.NotNil(t, trial, "an unknown status discarded the one still-valid trial")
			require.False(t, trial.claimed)
			require.False(t, candidate.closed.Load(), "an unknown status closed the candidate connection")
			require.False(t, client.h3Cordoned(), "an unknown status was treated as an HTTP/3 carrier failure")
			require.EqualValues(t, 1, h2Calls.Load())
			require.EqualValues(t, 2, h3Calls.Load())
			require.EqualValues(t, 1, candidate.roundTrips.Load())
			require.EqualValues(t, 1, h2First.roundTrips.Load(), "the StatusError was retried on HTTP/2")

			// The same candidate is still usable: a later clear 200 proves it and promotes normally.
			second, err := client.DialContext(testContext(t), fallbackDestination)
			require.NoError(t, err)
			afterPromotion := carrierOf(t, client)
			require.NotSame(t, carrier, afterPromotion)
			require.Equal(t, ProtocolHTTP3, afterPromotion.carrier)
			require.True(t, carrier.retiring.Load())
			require.EqualValues(t, 2, candidate.roundTrips.Load(), "the later demand opened another candidate")
			require.EqualValues(t, 2, h3Calls.Load())
			require.EqualValues(t, 1, h2Calls.Load())
			require.False(t, client.h3Cordoned())
			_, err = first.Write([]byte("old-h2-after-unknown-status"))
			require.NoError(t, err)
			require.NoError(t, first.Close())
			require.NoError(t, second.Close())
			require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
		})
	}
}

// TestRecoveryCandidateCheck503KeepsHealthyHTTP2 pins the refusal-receipt ownership rule for the
// controlled _check path: a bare 503 answer is not a credential/session refusal. check drops the
// candidate it probed (check's own teardown), finishCheckTrial must clear the trial and MUST NOT
// close the healthy fallback HTTP/2 session. A following demand still gets served by that same H2.
func TestRecoveryCandidateCheck503KeepsHealthyHTTP2(t *testing.T) {
	candidate := &scriptedSession{respond: func(context.Context, int32, string) (*rawStream, error) {
		return statusConnectStream(http.StatusServiceUnavailable, http.Header{}), nil
	}}
	h2First := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			switch h3Calls.Add(1) {
			case 1:
				return nil, errors.New("quic handshake: udp unreachable")
			case 2:
				return candidate, nil
			default:
				return nil, errors.New("quic handshake: udp unreachable again")
			}
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 2 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	err := client.Check(testContext(t))
	var statusError *StatusError
	require.ErrorAs(t, err, &statusError)
	require.Equal(t, http.StatusServiceUnavailable, statusError.StatusCode)

	client.access.Lock()
	after := client.session
	trial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, after, "a candidate _check=503 closed the healthy HTTP/2 carrier")
	require.False(t, carrier.retiring.Load())
	require.NoError(t, carrier.ctx.Err())
	require.Nil(t, trial)
	require.True(t, candidate.closed.Load(), "the candidate that answered 503 was not released")
	require.False(t, client.h3Cordoned(), "a bare _check status was treated as an HTTP/3 carrier failure")
	require.EqualValues(t, 1, h2Calls.Load())
	require.EqualValues(t, 2, h3Calls.Load())
	_, err = first.Write([]byte("old-h2-after-check-503"))
	require.NoError(t, err)

	// A subsequent demand still ends up on the same healthy HTTP/2 session after the next H3
	// attempt fails at the transport layer.
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	require.Same(t, carrier, carrierOf(t, client))
	require.False(t, carrier.retiring.Load())
	require.EqualValues(t, 3, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load(), "the healthy HTTP/2 carrier was re-dialled")
	require.EqualValues(t, 2, h2First.roundTrips.Load())
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
}

// TestRecoveryCandidateLateRefusalAfterResetDoesNotCloseNewGeneration pins the interleaving where
// a 407 refusal reaches the cleanup after Reset already replaced the world: the refusal receipt
// belongs to the old trial/candidate/fallback sessions only. Reset + a new-generation H3 session
// are interleaved before refuseTrial takes access; the new session must survive and keep serving.
func TestRecoveryCandidateLateRefusalAfterResetDoesNotCloseNewGeneration(t *testing.T) {
	candidate := &scriptedSession{respond: func(context.Context, int32, string) (*rawStream, error) {
		return statusConnectStream(http.StatusProxyAuthRequired, http.Header{}), nil
	}}
	freshH3 := newFakeSession()
	h2First := newFakeSession()
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			switch h3Calls.Add(1) {
			case 1:
				return nil, errors.New("quic handshake: udp unreachable")
			case 2:
				return candidate, nil
			default:
				return freshH3, nil
			}
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 2 * time.Second
	client.creationBudget = 5 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	var hookConn net.Conn
	var hookErr error
	client.trialRefuseHook = func() {
		client.trialRefuseHook = nil
		client.Reset()
		hookConn, hookErr = client.DialContext(testContext(t), fallbackDestination)
	}
	defer func() { client.trialRefuseHook = nil }()
	err := client.Check(testContext(t))
	require.ErrorIs(t, err, ErrAuthenticationRequired)
	require.NoError(t, hookErr)
	require.NotNil(t, hookConn)

	after := carrierOf(t, client)
	require.NotNil(t, after)
	require.NotSame(t, carrier, after)
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.False(t, after.retiring.Load(), "the late old-generation refusal closed the new-generation session")
	require.NoError(t, after.ctx.Err(), "the late old-generation refusal closed the new-generation session")
	require.True(t, carrier.ctx.Err() != nil, "Reset did not close the old HTTP/2 carrier")
	require.True(t, candidate.closed.Load())
	require.False(t, client.h3Cordoned())
	require.EqualValues(t, 3, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())

	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err, "the new-generation session was closed by the old refusal")
	require.Same(t, after, carrierOf(t, client))
	require.Equal(t, ProtocolHTTP3, carrierOf(t, client).carrier)
	require.EqualValues(t, 2, freshH3.roundTrips.Load())
	require.EqualValues(t, 3, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.NoError(t, hookConn.Close())
	require.NoError(t, second.Close())
	require.NoError(t, first.Close())
}

// TestRecoveryCandidateSlowTargetWhileCarrierReceivesKeepsTrial pins the uncorroborated-timeout
// branch for a trial: the candidate connection is still live and keeps receiving while this
// target's CONNECT expires. That is a slow target, not carrier silence: HTTP/2 stays, H3 is not
// cordoned, the candidate stays alive/unclaimed, and the next demand reuses it and promotes.
func TestRecoveryCandidateSlowTargetWhileCarrierReceivesKeepsTrial(t *testing.T) {
	entered := make(chan struct{})
	var enterOnce sync.Once
	candidate := &scriptedSession{}
	candidate.respond = func(ctx context.Context, call int32, _ string) (*rawStream, error) {
		if call == 1 {
			enterOnce.Do(func() { close(entered) })
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return okRawStream(), nil
	}
	h2First := newFakeSession()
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
			return h2First, nil
		},
	)
	client.h3Budget = 10 * time.Second
	client.connectBudget = 80 * time.Millisecond
	client.creationBudget = 5 * time.Second

	carrier, first := openFallbackCarrier(t, client, clock)
	result := make(chan error, 1)
	go func() {
		conn, err := client.DialContext(testContext(t), fallbackDestination)
		if conn != nil {
			_ = conn.Close()
		}
		result <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the trial candidate never sent its CONNECT")
	}
	client.access.Lock()
	trial := client.trial
	client.access.Unlock()
	require.NotNil(t, trial)
	require.True(t, trial.claimed)
	require.True(t, trial.session.conn.alive())

	// The carrier keeps receiving while this target is slow (the shape of another stream
	// delivering on the same session).
	stopHeartbeat := make(chan struct{})
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(2 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				trial.session.markReceived()
			}
		}
	}()
	err := <-result
	close(stopHeartbeat)
	<-heartbeatDone
	require.ErrorIs(t, err, errConnectEstablishTimeout)
	require.NotErrorIs(t, err, errCarrierRetired, "a receiving candidate was misclassified as carrier silence")

	client.access.Lock()
	after := client.session
	stillTrial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, after)
	require.False(t, carrier.retiring.Load())
	require.NotNil(t, stillTrial)
	require.False(t, stillTrial.claimed)
	require.False(t, candidate.closed.Load(), "a slow-target timeout closed the still-receiving candidate")
	require.False(t, client.h3Cordoned(), "a slow-target timeout cordoned HTTP/3")
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.EqualValues(t, 1, candidate.roundTrips.Load())
	require.EqualValues(t, 1, h2First.roundTrips.Load(), "the slow-target timeout was retried on HTTP/2")

	// The next demand reuses the same live candidate and promotes it on a clear 200.
	second, err := client.DialContext(testContext(t), fallbackDestination)
	require.NoError(t, err)
	afterPromotion := carrierOf(t, client)
	require.NotSame(t, carrier, afterPromotion)
	require.Equal(t, ProtocolHTTP3, afterPromotion.carrier)
	require.True(t, carrier.retiring.Load())
	require.EqualValues(t, 2, candidate.roundTrips.Load())
	require.EqualValues(t, 2, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	_, err = first.Write([]byte("old-h2-after-slow-target"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond)
}

// TestRecoveryCandidateIdleTimeoutZeroTrimResetCloseReclaims pins the explicit IdleTimeout=0
// resource contract: no time-based watcher runs, but the explicit lifecycle actions must still
// reclaim an unclaimed trial. Trim closes only the idle trial while the HTTP/2 carrier keeps its
// stream; Reset and Close close the trial, old carrier and pending state; new generation/closed
// behavior remains intact.
func TestRecoveryCandidateIdleTimeoutZeroTrimResetCloseReclaims(t *testing.T) {
	for _, action := range []string{"trim", "reset", "close"} {
		action := action
		t.Run(action, func(t *testing.T) {
			entered := make(chan struct{})
			var enterOnce sync.Once
			candidate := &scriptedSession{}
			candidate.respond = func(ctx context.Context, call int32, _ string) (*rawStream, error) {
				if call == 1 {
					enterOnce.Do(func() { close(entered) })
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return okRawStream(), nil
			}
			h2First := newFakeSession()
			freshH3 := newFakeSession()
			var h3Calls, h2Calls atomic.Int32
			client, clock := newFallbackTestClient(t,
				func(context.Context) (sessionConn, error) {
					switch h3Calls.Add(1) {
					case 1:
						return nil, errors.New("quic handshake: udp unreachable")
					case 2:
						return candidate, nil
					default:
						return freshH3, nil
					}
				},
				func(context.Context) (sessionConn, error) {
					h2Calls.Add(1)
					return h2First, nil
				},
			)
			client.h3Budget = 10 * time.Second
			client.connectBudget = 10 * time.Second
			client.creationBudget = 5 * time.Second
			client.idleTimeout = 0

			carrier, first := openFallbackCarrier(t, client, clock)
			ctxA, cancelA := context.WithCancel(testContext(t))
			result := make(chan error, 1)
			go func() {
				conn, err := client.DialContext(ctxA, fallbackDestination)
				if conn != nil {
					_ = conn.Close()
				}
				result <- err
			}()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("the trial candidate never sent its CONNECT")
			}
			cancelA()
			require.ErrorIs(t, <-result, context.Canceled)
			client.access.Lock()
			trial := client.trial
			client.access.Unlock()
			require.NotNil(t, trial)
			require.False(t, trial.claimed)
			require.False(t, candidate.closed.Load())

			switch action {
			case "trim":
				client.CloseIdleConnections()
				require.True(t, candidate.closed.Load(), "Trim did not reclaim the unclaimed trial with IdleTimeout=0")
				client.access.Lock()
				require.Nil(t, client.trial)
				after := client.session
				client.access.Unlock()
				require.Same(t, carrier, after, "Trim closed the healthy HTTP/2 carrier with an open stream")
				require.False(t, carrier.retiring.Load())
				_, err := first.Write([]byte("old-h2-after-trial-trim"))
				require.NoError(t, err)
			case "reset":
				client.Reset()
				require.True(t, candidate.closed.Load(), "Reset did not reclaim the trial with IdleTimeout=0")
				require.True(t, carrier.ctx.Err() != nil)
				client.access.Lock()
				require.Nil(t, client.trial)
				require.Nil(t, client.session)
				client.access.Unlock()
				next, err := client.DialContext(testContext(t), fallbackDestination)
				require.NoError(t, err, "the client did not recover after Reset reclaimed the trial")
				after := carrierOf(t, client)
				require.NotNil(t, after)
				require.Equal(t, ProtocolHTTP3, after.carrier)
				require.EqualValues(t, 3, h3Calls.Load())
				require.EqualValues(t, 1, h2Calls.Load())
				require.NoError(t, next.Close())
			case "close":
				require.NoError(t, client.Close())
				require.True(t, candidate.closed.Load(), "Close did not reclaim the trial with IdleTimeout=0")
				require.True(t, carrier.ctx.Err() != nil)
				client.access.Lock()
				require.Nil(t, client.trial)
				require.Nil(t, client.session)
				client.access.Unlock()
				_, err := client.DialContext(testContext(t), fallbackDestination)
				require.ErrorIs(t, err, net.ErrClosed)
			}
			require.NoError(t, first.Close())
		})
	}
}

// stallFirstConnectHandler wraps testHandler: while stallEnabled is set, the first CONNECT to the
// target completes at the HTTP/3 layer (handshake + SETTINGS + request stream) but is never
// answered. Later CONNECTs to the same target are delegated to testHandler and echo normally.
type stallFirstConnectHandler struct {
	*testHandler
	target       string
	stallEnabled atomic.Bool
	attempts     atomic.Int32
	stalled      atomic.Int32
	release      chan struct{}
}

func (h *stallFirstConnectHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	if h.stallEnabled.Load() && metadata.Destination.String() == h.target && h.attempts.Add(1) == 1 {
		h.stalled.Add(1)
		select {
		case <-h.release:
		case <-ctx.Done():
		}
		conn.Close()
		return
	}
	h.testHandler.NewConnection(ctx, conn, metadata)
}

// startDualProtocolTestServerWithHandler is startDualProtocolTestServer with a caller-owned
// handler, for a real node whose two carriers can answer CONNECT differently.
func startDualProtocolTestServerWithHandler(t *testing.T, handler Handler) *dualTestServer {
	t.Helper()
	service, err := NewService(ServiceOptions{
		Handler: handler,
		Users:   []auth.User{{Username: testUsername, Password: testPassword}},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Close() })

	serverTLS, clientTLS := newTestTLS(t)
	var (
		tcpListener net.Listener
		udpConn     net.PacketConn
	)
	seed := uint64(time.Now().UnixNano())
	for attempt := 0; attempt < 512; attempt++ {
		port := 20000 + int((seed+uint64(attempt)*2654435761)%30000)
		address := fmt.Sprintf("127.0.0.1:%d", port)
		tcpListener, err = net.Listen("tcp", address)
		if err != nil {
			tcpListener = nil
			continue
		}
		udpConn, err = net.ListenPacket("udp", address)
		if err == nil {
			break
		}
		_ = tcpListener.Close()
		tcpListener = nil
	}
	require.NotNil(t, tcpListener, "no port was free for both TCP and UDP")
	require.NotNil(t, udpConn)
	t.Cleanup(func() {
		_ = tcpListener.Close()
		_ = udpConn.Close()
	})
	tcpTLS := &testTLSConfig{serverTLS.config.Clone()}
	quicTLS := &testTLSConfig{serverTLS.config.Clone()}
	go func() { _ = service.ServeTCP(tcpListener, tcpTLS) }()
	go func() { _ = service.ServeQUIC(udpConn, quicTLS) }()
	return &dualTestServer{
		service:   service,
		address:   M.SocksaddrFromNet(tcpListener.Addr()),
		client:    clientTLS,
		serverTLS: serverTLS,
	}
}

// TestRealHTTP3CandidateThatStallsCONNECTKeepsHTTP2Serving drives the boundary through a real
// loopback node: the first H3 attempt fails, the fallback HTTP/2 session carries payload, then a
// REAL HTTP/3 candidate completes its QUIC handshake and receives the node's HTTP/3 SETTINGS.
// Its CONNECT is silently held. The candidate must never be announced as a published session,
// must time out and be released, and the SAME HTTP/2 session must carry the retried demand,
// further payload and the stream that was already open.
func TestRealHTTP3CandidateThatStallsCONNECTKeepsHTTP2Serving(t *testing.T) {
	echo := startEchoServer(t)
	stall := &stallFirstConnectHandler{
		testHandler: &testHandler{},
		target:      echo.String(),
		release:     make(chan struct{}),
	}
	t.Cleanup(func() { close(stall.release) })
	server := startDualProtocolTestServerWithHandler(t, stall)

	logger := newRecordingContextLogger()
	client, err := NewClient(ClientOptions{
		Context:      context.Background(),
		Logger:       logger,
		Dialer:       &testDialer{},
		Server:       server.address,
		TLSConfig:    server.client.Clone(),
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "real-stalled-connect",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	realConnectH3 := client.connectH3
	realConnectH2 := client.connectH2
	var h3Calls, h2Calls atomic.Int32
	client.connectH3 = func(ctx context.Context) (sessionConn, error) {
		if h3Calls.Add(1) == 1 {
			return nil, errors.New("quic handshake: udp unreachable (test)")
		}
		return realConnectH3(ctx)
	}
	client.connectH2 = func(ctx context.Context) (sessionConn, error) {
		h2Calls.Add(1)
		return realConnectH2(ctx)
	}
	client.connectBudget = 300 * time.Millisecond
	client.creationBudget = 5 * time.Second
	client.h3Budget = 3 * time.Second
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	// 1. A real HTTP/2 fallback session carries payload.
	first, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoRoundTrip(t, first, 48*1024)
	carrier := carrierOf(t, client)
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2)
	require.EqualValues(t, 1, h3Calls.Load())
	require.EqualValues(t, 1, h2Calls.Load())
	require.True(t, client.h3Cordoned())

	// 2. The cooldown expires (clear the virtual timestamp directly: the verdict is per clock).
	client.h3CordonUntil.Store(0)
	stall.stallEnabled.Store(true)
	second, err := client.DialContext(ctx, echo)
	require.NoError(t, err, "a real H3 candidate that stalled CONNECT must leave the healthy HTTP/2 session to carry the demand")
	echoRoundTrip(t, second, 48*1024)

	require.EqualValues(t, 2, h3Calls.Load(), "the second demand did not dial a real HTTP/3 candidate")
	require.EqualValues(t, 1, h2Calls.Load(), "the stalled candidate paid for a second HTTP/2 session")
	require.EqualValues(t, 1, stall.stalled.Load(), "the candidate's real CONNECT was not the one that stalled")
	require.True(t, client.h3Cordoned(), "the stalled candidate did not arm the HTTP/3 cooldown")

	h3Published, h2Published := publishedCarriers(logger)
	require.GreaterOrEqual(t, h2Published, 1, "the HTTP/2 fallback was not logged as published: %v", logger.debugMessages())
	require.Zero(t, h3Published, "a candidate whose CONNECT stalled was announced as a published HTTP/3 session: %v",
		logger.debugMessages())
	debugs := strings.Join(logger.debugMessages(), "\n")
	require.Contains(t, debugs, "recovery candidate to", "the real candidate never reached the trial publication")
	require.Contains(t, debugs, "established", "the real candidate never completed its HTTP/3 establishment")

	after := carrierOf(t, client)
	client.access.Lock()
	trial := client.trial
	client.access.Unlock()
	require.Same(t, carrier, after, "the real stalled candidate replaced the healthy HTTP/2 session")
	require.False(t, carrier.retiring.Load(), "the real stalled candidate retired the healthy HTTP/2 session")
	require.Nil(t, trial)

	// 3. Existing and new traffic really works over the same HTTP/2 carrier; the failed candidate
	//    returned its one session exactly once.
	echoRoundTrip(t, first, 16*1024)
	echoRoundTrip(t, second, 16*1024)
	ledger := client.ResidencyLedger()
	require.Zero(t, ledger.Draining)
	require.EqualValues(t, 1, ledger.Active+ledger.Idle, "the failed candidate was left counted as a live session: %+v", ledger)
	require.EqualValues(t, 1, ledger.Terminated, "the failed real candidate was not released exactly once: %+v", ledger)

	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
}
