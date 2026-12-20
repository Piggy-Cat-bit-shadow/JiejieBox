//go:build with_quic

package trusttunnel

// A normal request FIN must not look like a reset merely because the response direction is busy.
// quic-go's SendStream.TryWriteAll(nil) returns quic.ErrWouldBlock when another Write holds the
// stream's writeOnce lock. This test holds that lock with a real streaming response blocked on the
// client's 2 MiB flow-control window, sends a normal request FIN, and requires the handler context
// to stay alive. Treating ErrWouldBlock as a reset would cancel a healthy tunnel.

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type streamingResponseHandler struct {
	canceled       chan struct{}
	release        chan struct{}
	writeErr       chan error
	allowStreaming chan struct{}
}

func newStreamingResponseHandler() *streamingResponseHandler {
	return &streamingResponseHandler{
		canceled:       make(chan struct{}),
		release:        make(chan struct{}),
		writeErr:       make(chan error, 1),
		allowStreaming: make(chan struct{}),
	}
}

func (h *streamingResponseHandler) NewConnection(ctx context.Context, conn *ServerConn, _ Metadata) {
	go func() {
		if _, err := conn.Write(make([]byte, 1024)); err != nil {
			h.writeErr <- err
			return
		}
		<-h.allowStreaming
		_, err := conn.Write(make([]byte, 8<<20))
		h.writeErr <- err
	}()
	go func() {
		select {
		case <-ctx.Done():
			close(h.canceled)
		case <-h.release:
		}
	}()
}

func (h *streamingResponseHandler) NewPacketConnection(context.Context, N.PacketConn, Metadata) {}

func TestNormalRequestFinDuringBlockedStreamingWriteDoesNotReset(t *testing.T) {
	handler := newStreamingResponseHandler()
	t.Cleanup(func() { close(handler.release) })

	enteredProbe := make(chan *http3HalfCloseWriter, 1)
	releaseProbe := make(chan struct{})
	var releaseProbeOnce sync.Once
	releaseProbeNow := func() { releaseProbeOnce.Do(func() { close(releaseProbe) }) }
	var allowStreamingOnce sync.Once
	allowStreamingNow := func() { allowStreamingOnce.Do(func() { close(handler.allowStreaming) }) }
	var once sync.Once
	hook := func(w *http3HalfCloseWriter) {
		once.Do(func() {
			enteredProbe <- w
			<-releaseProbe
		})
	}
	if previous := testHookH3ReceiveTerminalBeforeProbe.Swap(&hook); previous != nil {
		t.Cleanup(func() { testHookH3ReceiveTerminalBeforeProbe.Store(previous) })
	} else {
		t.Cleanup(func() { testHookH3ReceiveTerminalBeforeProbe.Store(nil) })
	}
	t.Cleanup(releaseProbeNow)
	t.Cleanup(allowStreamingNow)

	server := startTestService(t, ProtocolHTTP3, handler, UDPLimits{})
	client := server.newClient(t, ProtocolHTTP3, testPassword, &testDialer{}, nil)

	conn, err := client.DialContext(testContext(t), M.ParseSocksaddr("streaming-write.test:443"))
	require.NoError(t, err)
	defer conn.Close()

	prefix := make([]byte, 1024)
	_, err = io.ReadFull(conn, prefix)
	require.NoError(t, err, "the server streaming Write never delivered its first bytes")

	closeWriter, hasCloseWrite := conn.(interface{ CloseWrite() error })
	require.True(t, hasCloseWrite)
	require.NoError(t, closeWriter.CloseWrite())

	var writer *http3HalfCloseWriter
	select {
	case writer = <-enteredProbe:
	case <-time.After(2 * time.Second):
		t.Fatal("the receive-final-size callback never reached its state probe")
	}
	quicStream := writer.stream.QUICStream()
	require.NotNil(t, quicStream)

	// Let the handler start its blocked streaming Write while the receive probe is paused after
	// dropping w.access. The Write holds quic-go's writeOnce until the client drains 2 MiB; then a
	// direct TryWriteAll(nil) returns ErrWouldBlock. With the old classification this became a
	// false peer reset. The write lock is never released while releaseProbe is closed below.
	allowStreamingNow()
	require.Eventually(t, func() bool {
		return errors.Is(quicStream.TryWriteAll(nil), quic.ErrWouldBlock)
	}, 2*time.Second, time.Millisecond, "the streaming Write did not take writeOnce")
	releaseProbeNow()

	select {
	case <-handler.canceled:
		t.Fatal("normal request FIN during a streaming response Write canceled the handler context")
	case <-time.After(250 * time.Millisecond):
	}
	select {
	case err = <-handler.writeErr:
		t.Fatalf("the server Write completed before the client drained the flow-control window: %v", err)
	default:
	}

	// Drain the rest of the response: the blocked Write returns successfully, the handler context
	// must still be alive (the request only half-closed and no reset occurred).
	_, err = io.CopyN(io.Discard, conn, int64((8<<20)-len(prefix)))
	require.NoError(t, err)
	select {
	case err = <-handler.writeErr:
		require.NoError(t, err, "the streaming response Write failed after a normal request FIN")
	case <-time.After(2 * time.Second):
		t.Fatal("the streaming response Write did not complete after the client drained it")
	}
	select {
	case <-handler.canceled:
		t.Fatal("a false peer reset was reported after the normal streaming Write completed")
	default:
	}
}
