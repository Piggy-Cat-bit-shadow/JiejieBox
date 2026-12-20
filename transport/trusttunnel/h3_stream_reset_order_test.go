//go:build with_quic

package trusttunnel

// Deterministic ordering tests for a CONNECT stream's two independent terminal events. A local
// response FIN is a SendStream.Close (quic.ErrStreamClosed). A peer reset is a StreamError, and
// after a local FIN quic-go's one-shot stream context cannot report the later reset: the next
// notification must come from the receive side. The sibling test keeps the stream-local contract:
// only A is canceled; B on the same connection still sends and receives and a new CONNECT works.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// echoSequential writes and reads on the same goroutine. The shared echoRoundTrip helper starts
// the Write in a goroutine; repeated calls there can overlap two http3.Stream.Write calls and race.
func echoSequential(t *testing.T, conn net.Conn, size int) {
	t.Helper()
	payload := bytes.Repeat([]byte{0x5a}, size)
	_, err := conn.Write(payload)
	require.NoError(t, err)
	reply := make([]byte, size)
	_, err = io.ReadFull(conn, reply)
	require.NoError(t, err)
	require.Equal(t, payload, reply)
}

type localFinThenResetHandler struct {
	allowHalfClose chan struct{}
	halfCloseDone  chan error
	canceled       chan struct{}
	release        chan struct{}
}

func newLocalFinThenResetHandler() *localFinThenResetHandler {
	return &localFinThenResetHandler{
		allowHalfClose: make(chan struct{}),
		halfCloseDone:  make(chan error, 1),
		canceled:       make(chan struct{}),
		release:        make(chan struct{}),
	}
}

func (h *localFinThenResetHandler) NewConnection(ctx context.Context, conn *ServerConn, _ Metadata) {
	go func() {
		_, _ = conn.Write([]byte("ready"))
		<-h.allowHalfClose
		h.halfCloseDone <- conn.CloseWrite()
		select {
		case <-ctx.Done():
			close(h.canceled)
		case <-h.release:
		}
	}()
}

func (h *localFinThenResetHandler) NewPacketConnection(context.Context, N.PacketConn, Metadata) {}

func TestLocalHalfCloseThenPeerResetCancelsTunnelContext(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			handler := newLocalFinThenResetHandler()
			t.Cleanup(func() { close(handler.release) })
			server := startTestService(t, protocol, handler, UDPLimits{})
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)
			ctx := testContext(t)

			conn, err := client.DialContext(ctx, M.ParseSocksaddr("fin-then-reset.test:443"))
			require.NoError(t, err)
			defer conn.Close()
			ready := make([]byte, len("ready"))
			_, err = io.ReadFull(conn, ready)
			require.NoError(t, err)
			require.Equal(t, "ready", string(ready))

			close(handler.allowHalfClose)
			select {
			case err = <-handler.halfCloseDone:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("server CloseWrite did not return")
			}

			// The response FIN reaches this side before the peer reset. The request direction is
			// still open; the handler is NOT reading the request body.
			n, err := conn.Read(make([]byte, 1))
			require.Equal(t, 0, n)
			require.True(t, errors.Is(err, io.EOF), "expected response EOF after local FIN, got %v", err)

			require.NoError(t, conn.Close())
			select {
			case <-handler.canceled:
			case <-time.After(2 * time.Second):
				t.Fatal("handler context stayed alive after the peer reset the send direction after the local FIN")
			}
		})
	}
}

type siblingResetProbeHandler struct {
	*testHandler
	started  chan struct{}
	canceled chan struct{}
	release  chan struct{}
}

func newSiblingResetProbeHandler() *siblingResetProbeHandler {
	return &siblingResetProbeHandler{
		testHandler: &testHandler{},
		started:     make(chan struct{}),
		canceled:    make(chan struct{}),
		release:     make(chan struct{}),
	}
}

func (h *siblingResetProbeHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	if metadata.Destination.Fqdn != "ctx-hold.test" {
		h.testHandler.NewConnection(ctx, conn, metadata)
		return
	}
	if _, err := conn.Write([]byte("ready")); err != nil {
		return
	}
	close(h.started)
	go func() {
		select {
		case <-ctx.Done():
			close(h.canceled)
		case <-h.release:
		}
	}()
}

func (h *siblingResetProbeHandler) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata Metadata) {
	h.testHandler.NewPacketConnection(ctx, conn, metadata)
}

func TestStreamResetKeepsSiblingTrafficAndNewConnect(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			handler := newSiblingResetProbeHandler()
			t.Cleanup(func() { close(handler.release) })
			server := startTestService(t, protocol, handler, UDPLimits{})
			echo := startEchoServer(t)
			dialer := &testDialer{}
			client := server.newClient(t, protocol, testPassword, dialer, nil)
			ctx := testContext(t)

			a, err := client.DialContext(ctx, M.ParseSocksaddr("ctx-hold.test:443"))
			require.NoError(t, err)
			ready := make([]byte, len("ready"))
			_, err = io.ReadFull(a, ready)
			require.NoError(t, err)
			<-handler.started

			b, err := client.DialContext(ctx, echo)
			require.NoError(t, err)
			echoSequential(t, b, 4096)

			require.NoError(t, a.Close())
			select {
			case <-handler.canceled:
			case <-time.After(2 * time.Second):
				t.Fatal("handler context of the reset stream was not canceled")
			}

			echoSequential(t, b, 4096)

			c, err := client.DialContext(ctx, echo)
			require.NoError(t, err)
			echoSequential(t, c, 4096)

			require.EqualValues(t, 1, dialer.dials.Load(),
				"a stream-local reset caused the shared connection to be dialed again")
			require.NoError(t, b.Close())
			require.NoError(t, c.Close())
		})
	}
}

type delayedResetCallbackHandler struct {
	allowHalfClose chan struct{}
	halfCloseDone  chan error
	canceled       chan struct{}
	release        chan struct{}
	writeDone      chan struct{}
}

func newDelayedResetCallbackHandler() *delayedResetCallbackHandler {
	return &delayedResetCallbackHandler{
		allowHalfClose: make(chan struct{}),
		halfCloseDone:  make(chan error, 1),
		canceled:       make(chan struct{}),
		release:        make(chan struct{}),
		writeDone:      make(chan struct{}),
	}
}

func (h *delayedResetCallbackHandler) NewConnection(ctx context.Context, conn *ServerConn, _ Metadata) {
	go func() {
		_, _ = conn.Write([]byte("ready"))
		close(h.writeDone)
		<-h.allowHalfClose
		h.halfCloseDone <- conn.CloseWrite()
		select {
		case <-ctx.Done():
			close(h.canceled)
		case <-h.release:
		}
	}()
}

func (h *delayedResetCallbackHandler) NewPacketConnection(context.Context, N.PacketConn, Metadata) {}

// TestPeerResetBeforeLocalHalfCloseIsNotSwallowed holds the HTTP/3 AfterFunc after the peer reset
// already canceled the underlying stream context, then performs CloseWrite. The old boolean marked
// the stream half-closed before the delayed callback ran, so the callback skipped the reset. The
// cause is available synchronously and must be checked before claiming the local FIN.
func TestPeerResetBeforeLocalHalfCloseIsNotSwallowed(t *testing.T) {
	handler := newDelayedResetCallbackHandler()
	t.Cleanup(func() { close(handler.release) })

	entered := make(chan *http3HalfCloseWriter, 1)
	enteredRequestCancel := make(chan struct{}, 1)
	releaseCallback := make(chan struct{})
	var once sync.Once
	hook := func(w *http3HalfCloseWriter) {
		once.Do(func() {
			entered <- w
			<-releaseCallback
		})
	}
	if previous := testHookH3SendStreamDone.Swap(&hook); previous != nil {
		t.Cleanup(func() { testHookH3SendStreamDone.Store(previous) })
	} else {
		t.Cleanup(func() { testHookH3SendStreamDone.Store(nil) })
	}
	var requestCancelOnce sync.Once
	requestCancelHook := func() {
		requestCancelOnce.Do(func() { enteredRequestCancel <- struct{}{} })
		<-releaseCallback
	}
	if previous := testHookTunnelRequestContextDone.Swap(&requestCancelHook); previous != nil {
		t.Cleanup(func() { testHookTunnelRequestContextDone.Store(previous) })
	} else {
		t.Cleanup(func() { testHookTunnelRequestContextDone.Store(nil) })
	}
	// The receive-final-size observer is a third path to peerReset. If it runs before the delayed
	// request-context callback, it cancels the tunnel, ServeHTTP returns and releaseTunnelContext
	// stops that callback before this test's hook can run. Hold it as well so the callback being
	// tested has no competing reset path.
	receiveTerminalHook := func(*http3HalfCloseWriter) { <-releaseCallback }
	if previous := testHookH3ReceiveTerminalBeforeProbe.Swap(&receiveTerminalHook); previous != nil {
		t.Cleanup(func() { testHookH3ReceiveTerminalBeforeProbe.Store(previous) })
	} else {
		t.Cleanup(func() { testHookH3ReceiveTerminalBeforeProbe.Store(nil) })
	}
	t.Cleanup(func() { close(releaseCallback) })

	server := startTestService(t, ProtocolHTTP3, handler, UDPLimits{})
	client := server.newClient(t, ProtocolHTTP3, testPassword, &testDialer{}, nil)
	ctx := testContext(t)

	conn, err := client.DialContext(ctx, M.ParseSocksaddr("delayed-reset-callback.test:443"))
	require.NoError(t, err)
	defer conn.Close()
	ready := make([]byte, len("ready"))
	_, err = io.ReadFull(conn, ready)
	require.NoError(t, err)
	// The initial Write must have returned before the reset: otherwise ServerConn.Write can observe
	// the reset on its own and cancel the tunnel through onPeerReset before the held callback runs.
	select {
	case <-handler.writeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("server Write(ready) did not return")
	}

	require.NoError(t, conn.Close())

	var writer *http3HalfCloseWriter
	select {
	case writer = <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the HTTP/3 send-stream completion callback never ran")
	}
	cause := context.Cause(writer.stream.Context())
	var streamError *quic.StreamError
	require.ErrorAs(t, cause, &streamError, "the peer reset must preserve quic-go's StreamError cause")
	require.True(t, streamError.Remote, "the reset came from the peer")
	select {
	case <-enteredRequestCancel:
	case <-time.After(2 * time.Second):
		t.Fatal("the HTTP/3 request-context cancellation callback never ran")
	}

	close(handler.allowHalfClose)
	select {
	case <-handler.halfCloseDone:
	case <-time.After(2 * time.Second):
		t.Fatal("CloseWrite returned neither success nor the existing reset error")
	}
	select {
	case <-handler.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("the peer reset was swallowed because its callback ran after the local FIN")
	}
}
