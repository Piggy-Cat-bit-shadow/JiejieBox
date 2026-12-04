package trusttunnel

// T04: TCP half-close (FIN) must be distinguishable from a reset (RST).
//
// # The defect this pins
//
// A CONNECT stream had exactly one teardown verb. When the TARGET ended only its write direction -
// the ordinary "send the answer, then wait for the rest of the request" shape - the relay had no
// way to pass FIN to the client, so it closed both directions: the client's remaining request bytes
// never reached the target, and the client saw a reset instead of a clean end of response. In the
// other direction, a client that finished its request could not say so without also ending the read
// half. The official endpoint distinguishes graceful END_STREAM/FIN from abrupt RST_STREAM/
// STOP_SENDING (PROTOCOL.md §5.4), and its TCP forwarder even carries an `eof_pending` workaround for
// the same library limitation.
//
// What is pinned here:
//   - streamConn.CloseWrite: FIN on the request side, read half still usable, slot still held;
//   - ServerConn.CloseWrite: target FIN ends the RESPONSE direction immediately, the request side
//     keeps being read, and a client that waits for the response EOF before uploading its tail
//     still gets that tail delivered;
//   - full Close is still a reset, not a FIN: the server's read fails instead of reporting EOF.
//
// Both server carriers express the response half-close: the HTTP/2 server in service_http2.go
// sends END_STREAM for the stream while ServeHTTP keeps reading, and the HTTP/3 response writer
// closes the QUIC stream's send direction (service_quic.go). The ordering is asserted below rather
// than left implicit; the first test covers the "client FIN first" order, the second the
// "response EOF first" order.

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
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// closeWriterOf is the capability the relay (route/conn.go) looks for. It is declared here so the
// test asserts against the interface the copy engine actually uses, not against a concrete method.
type closeWriterOf interface {
	CloseWrite() error
}

// stubSessionConn is the minimal sessionConn a unit-level stream test needs.
type stubSessionConn struct{}

func (s *stubSessionConn) roundTrip(context.Context, string, http.Header, bool) (*rawStream, error) {
	return nil, errors.New("not used")
}
func (s *stubSessionConn) alive() bool { return true }
func (s *stubSessionConn) close() error {
	return nil
}

// TestStreamConnCloseWriteKeepsTheReadHalf is the client half at the value level: CloseWrite must
// reach the stream's write-side close and nothing else. The read half, the session slot and the
// session itself must be untouched until the caller also closes the stream.
func TestStreamConnCloseWriteKeepsTheReadHalf(t *testing.T) {
	var writeCloses, fullCloses atomic.Int32
	session := newClientSession(context.Background(), &stubSessionConn{})
	session.streams.Store(1)
	stream := &rawStream{
		reader:         strings.NewReader("the answer body"),
		writer:         io.Discard,
		closeWriteFunc: func() { writeCloses.Add(1) },
		closeFunc:      func() { fullCloses.Add(1) },
		wrapError:      func(err error) error { return err },
	}
	conn := newStreamConn(session, stream, M.Socksaddr{}, M.Socksaddr{})

	closeWriter, hasCloseWrite := interface{}(conn).(closeWriterOf)
	require.True(t, hasCloseWrite,
		"a CONNECT stream has no CloseWrite: a target's FIN cannot be propagated without closing "+
			"both directions, so the client's remaining request bytes are lost")
	require.NoError(t, closeWriter.CloseWrite())
	require.EqualValues(t, 1, writeCloses.Load(), "CloseWrite must send FIN on the request side")
	require.EqualValues(t, 0, fullCloses.Load(), "CloseWrite must not close the read half")
	require.EqualValues(t, 1, session.streams.Load(),
		"CloseWrite must keep the stream's slot: the stream is still carrying the response")

	payload := make([]byte, len("the answer body"))
	_, err := io.ReadFull(conn, payload)
	require.NoError(t, err)
	require.Equal(t, "the answer body", string(payload),
		"the read half must stay usable after CloseWrite")

	// Idempotent, like net.TCPConn.CloseWrite.
	require.NoError(t, closeWriter.CloseWrite())
	require.EqualValues(t, 1, writeCloses.Load(), "a second CloseWrite must not send a second FIN")

	require.NoError(t, conn.Close())
	require.EqualValues(t, 1, fullCloses.Load())
	require.EqualValues(t, 0, session.streams.Load(), "full Close must still return the slot")
}

// halfCloseTarget is the destination for the server-side test: it writes its answer, half-closes
// its write direction, and keeps reading the request side. The bytes it reads AFTER its own
// CloseWrite are the evidence that the tunnel did not turn the target's FIN into a full close.
type halfCloseTarget struct {
	listener net.Listener
	access   sync.Mutex
	received []byte
	complete chan struct{}
}

func startHalfCloseTarget(t *testing.T, answer string) *halfCloseTarget {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	target := &halfCloseTarget{listener: listener, complete: make(chan struct{})}
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte(answer))
		_ = conn.(*net.TCPConn).CloseWrite()
		payload, _ := io.ReadAll(conn)
		target.access.Lock()
		target.received = payload
		target.access.Unlock()
		close(target.complete)
	}()
	return target
}

func (t *halfCloseTarget) address() M.Socksaddr {
	return M.SocksaddrFromNet(t.listener.Addr())
}

func (t *halfCloseTarget) receivedBytes() []byte {
	t.access.Lock()
	defer t.access.Unlock()
	return append([]byte(nil), t.received...)
}

// halfCloseRelayHandler is a correct relay for one tunnel CONNECT: it propagates each direction's
// FIN with CloseWrite instead of collapsing it into a full Close.
type halfCloseRelayHandler struct {
	failed atomic.Bool
}

func (h *halfCloseRelayHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	go func() {
		defer conn.Close()
		peer, err := net.Dial("tcp", metadata.Destination.String())
		if err != nil {
			conn.Fail(err)
			return
		}
		defer peer.Close()
		uploaded := make(chan struct{})
		go func() {
			_, _ = io.Copy(peer, conn)
			_ = peer.(*net.TCPConn).CloseWrite()
			close(uploaded)
		}()
		_, _ = io.Copy(conn, peer)
		closeWriter, hasCloseWrite := interface{}(conn).(closeWriterOf)
		if !hasCloseWrite {
			h.failed.Store(true)
			return
		}
		_ = closeWriter.CloseWrite()
		<-uploaded
	}()
}

func (h *halfCloseRelayHandler) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata Metadata) {
	conn.Close()
}

// TestServerHalfCloseKeepsTheRequestSideReadable is the server half end to end on a real service:
// the target sends its answer and half-closes, the client sees the answer, writes more request
// bytes, half-closes, and the target receives those bytes. Under the old one-verb teardown the
// target's FIN closed the request body, so the bytes written after it were lost.
func TestServerHalfCloseKeepsTheRequestSideReadable(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			target := startHalfCloseTarget(t, "answer-before-fin")
			relay := &halfCloseRelayHandler{}
			server := startTestService(t, protocol, relay, UDPLimits{})
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)
			ctx := testContext(t)

			conn, err := client.DialContext(ctx, target.address())
			require.NoError(t, err)
			defer conn.Close()
			answer := make([]byte, len("answer-before-fin"))
			_, err = io.ReadFull(conn, answer)
			require.NoError(t, err)
			require.Equal(t, "answer-before-fin", string(answer))

			// The target already ended its write direction. This write is the request tail it must
			// still receive.
			_, err = conn.Write([]byte("after-the-target-fin"))
			require.NoError(t, err)
			closeWriter, hasCloseWrite := interface{}(conn).(closeWriterOf)
			require.True(t, hasCloseWrite,
				"the client CONNECT stream has no CloseWrite: finishing the request must not "+
					"require closing the response half")
			require.NoError(t, closeWriter.CloseWrite())

			// The response ends cleanly (EOF), not with a reset.
			_, err = conn.Read(make([]byte, 1))
			require.True(t, errors.Is(err, io.EOF), "the response did not end with EOF after the client's FIN: %v", err)

			select {
			case <-target.complete:
			case <-time.After(5 * time.Second):
				t.Fatal("the target never finished reading the request after its own FIN")
			}
			require.False(t, relay.failed.Load())
			require.Equal(t, "after-the-target-fin", string(target.receivedBytes()),
				"the request bytes written after the target's FIN never reached it: the target's "+
					"half-close was turned into a full close")
		})
	}
}

// TestServerHalfCloseEndsTheResponseBeforeTheRequestFin is the ordering the first half-close test
// did not cover: the client keeps its write direction OPEN, waits for the response to end, and only
// then sends the rest of the request.
//
// # The defect this pins
//
// ServerConn.CloseWrite used to end the response only once the request side reached EOF too. That
// made the two directions depend on each other: a client that waits for the response EOF before
// sending its request tail (the ordinary "read the answer, then upload the rest" shape) waits for a
// FIN the server will not send until that same client stops writing - a mutual wait that only the
// connection timeout resolves. The target's half-close must end the RESPONSE direction on its own;
// the request direction is a separate half of the stream and must stay readable.
//
// The order asserted here is therefore: target FIN -> client reads response EOF while its write
// direction is still open -> client sends the tail -> target receives the tail.
func TestServerHalfCloseEndsTheResponseBeforeTheRequestFin(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			target := startHalfCloseTarget(t, "answer-before-fin")
			relay := &halfCloseRelayHandler{}
			server := startTestService(t, protocol, relay, UDPLimits{})
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)
			ctx := testContext(t)

			conn, err := client.DialContext(ctx, target.address())
			require.NoError(t, err)
			defer conn.Close()
			answer := make([]byte, len("answer-before-fin"))
			_, err = io.ReadFull(conn, answer)
			require.NoError(t, err)
			require.Equal(t, "answer-before-fin", string(answer))

			// The write direction is deliberately NOT half-closed here. The response must still
			// reach EOF, within a bound: without it the client cannot know the target finished.
			type readResult struct {
				n   int
				err error
			}
			responseEnd := make(chan readResult, 1)
			go func() {
				n, readErr := conn.Read(make([]byte, 1))
				responseEnd <- readResult{n: n, err: readErr}
			}()
			select {
			case result := <-responseEnd:
				require.Equal(t, 0, result.n,
					"the response carried bytes after the target's answer: %q", result.n)
				require.True(t, errors.Is(result.err, io.EOF),
					"the response did not end with EOF while the client was still writing: %v",
					result.err)
			case <-time.After(5 * time.Second):
				t.Fatal("the response never reached EOF: the server binds the response end to the " +
					"client's request EOF, so a client that waits for the response before sending " +
					"its tail waits forever")
			}

			// Only now does the request tail arrive. The target must still receive it.
			_, err = conn.Write([]byte("after-the-target-fin"))
			require.NoError(t, err)
			closeWriter, hasCloseWrite := interface{}(conn).(closeWriterOf)
			require.True(t, hasCloseWrite,
				"the client CONNECT stream has no CloseWrite: finishing the request must not "+
					"require closing the response half")
			require.NoError(t, closeWriter.CloseWrite())

			select {
			case <-target.complete:
			case <-time.After(5 * time.Second):
				t.Fatal("the tail written after the response EOF never reached the target")
			}
			require.False(t, relay.failed.Load())
			require.Equal(t, "after-the-target-fin", string(target.receivedBytes()),
				"the request tail written after the response EOF was lost: the early response end "+
					"must not close the request direction")
		})
	}
}

// finObservingHandler reads the request until the wire says the client stopped sending, then writes
// the gathered bytes back. The distinction it observes is exactly FIN vs RST.
type finObservingHandler struct {
	readAccess sync.Mutex
	readBytes  []byte
	readErr    error
	responded  chan struct{}
}

func (h *finObservingHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	go func() {
		defer conn.Close()
		_, _ = conn.Write([]byte("welcome"))
		payload, err := io.ReadAll(conn)
		h.readAccess.Lock()
		h.readBytes = payload
		h.readErr = err
		h.readAccess.Unlock()
		_, _ = fmt.Fprintf(conn, "answer:%s", payload)
		close(h.responded)
	}()
}

func (h *finObservingHandler) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata Metadata) {
	conn.Close()
}

// TestClientHalfCloseDeliversFinNotReset is the client half end to end: after CloseWrite the server
// observes EOF on the request (and can answer), while a full Close is observed as a reset.
func TestClientHalfCloseDeliversFinNotReset(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			handler := &finObservingHandler{responded: make(chan struct{})}
			server := startTestService(t, protocol, handler, UDPLimits{})
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)
			ctx := testContext(t)

			conn, err := client.DialContext(ctx, M.ParseSocksaddr("fin.test:443"))
			require.NoError(t, err)
			welcome := make([]byte, len("welcome"))
			_, err = io.ReadFull(conn, welcome)
			require.NoError(t, err)
			_, err = conn.Write([]byte("request-body"))
			require.NoError(t, err)
			closeWriter, hasCloseWrite := interface{}(conn).(closeWriterOf)
			require.True(t, hasCloseWrite, "the client CONNECT stream has no CloseWrite")
			require.NoError(t, closeWriter.CloseWrite())

			select {
			case <-handler.responded:
			case <-time.After(5 * time.Second):
				t.Fatal("the server never saw the client's FIN: CloseWrite did not send END_STREAM")
			}
			handler.readAccess.Lock()
			readErr := handler.readErr
			readBytes := handler.readBytes
			handler.readAccess.Unlock()
			require.NoError(t, readErr, "the server read the request with an error instead of a clean EOF")
			require.Equal(t, "request-body", string(readBytes))

			// The answer arrives and the response ends cleanly.
			answer := make([]byte, len("answer:request-body"))
			_, err = io.ReadFull(conn, answer)
			require.NoError(t, err)
			require.Equal(t, "answer:request-body", string(answer))
			_, err = conn.Read(make([]byte, 1))
			require.True(t, errors.Is(err, io.EOF), "the response did not end with EOF: %v", err)
			require.NoError(t, conn.Close())
		})
	}
}

// TestFullCloseIsAResetNotAFin keeps the other side of the contract: the abrupt close must remain a
// reset. A full Close is what a caller aborting a flow does; the server must see that as a failed
// read, not as a cleanly finished request it can answer.
func TestFullCloseIsAResetNotAFin(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			handler := &finObservingHandler{responded: make(chan struct{})}
			server := startTestService(t, protocol, handler, UDPLimits{})
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)
			ctx := testContext(t)

			conn, err := client.DialContext(ctx, M.ParseSocksaddr("reset.test:443"))
			require.NoError(t, err)
			welcome := make([]byte, len("welcome"))
			_, err = io.ReadFull(conn, welcome)
			require.NoError(t, err)
			_, err = conn.Write([]byte("partial"))
			require.NoError(t, err)
			require.NoError(t, conn.Close())

			select {
			case <-handler.responded:
			case <-time.After(5 * time.Second):
				t.Fatal("the server never observed the abrupt close")
			}
			handler.readAccess.Lock()
			readErr := handler.readErr
			handler.readAccess.Unlock()
			require.Error(t, readErr,
				"an abrupt Close was reported to the server as a clean EOF: FIN and RST are not distinct")
			require.False(t, errors.Is(readErr, io.EOF))
		})
	}
}
