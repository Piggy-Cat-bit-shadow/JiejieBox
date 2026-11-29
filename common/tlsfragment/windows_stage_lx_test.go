//go:build windows

package tf

// R1-03, round 3: the Windows adapter's two failure stages, driven through the API seam.
//
// winiphlpapi.WriteAndWaitAck can fail before it writes (the EStats query is not permitted) or after it writes
// (the same query fails once the payload is out). The adapter must write exactly once in the first case and
// must never write again in the second, or the peer sees duplicated fragments.

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// countReads reports how many bytes reached the peer, which is the observable "how many times did we write".
func countingPeer(t *testing.T) (*net.TCPConn, func() int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	var received atomic.Int64
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = io.Copy(countingWriter{&received}, conn)
	}()

	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client.(*net.TCPConn), func() int { return int(received.Load()) }
}

type countingWriter struct{ n *atomic.Int64 }

func (w countingWriter) Write(p []byte) (int, error) {
	w.n.Add(int64(len(p)))
	return len(p), nil
}

func withWinAckWait(t *testing.T, fn func(context.Context, net.Conn, []byte) error) {
	t.Helper()
	previous := winAckWait
	winAckWait = fn
	t.Cleanup(func() { winAckWait = previous })
}

// TestWindowsAccessDeniedWritesExactlyOnce: the API refused before writing, so the fallback is the only write.
func TestWindowsAccessDeniedWritesExactlyOnce(t *testing.T) {
	conn, received := countingPeer(t)
	withWinAckWait(t, func(context.Context, net.Conn, []byte) error {
		// Exactly what the pinned sing returns when the EStats ENABLE call is refused: wrapped, pre-write.
		return os.NewSyscallError("SetPerTcpConnectionEStatsSendBufferV0", windows.ERROR_ACCESS_DENIED)
	})

	payload := make([]byte, 256)
	if _, err := writeAndWaitAck(context.Background(), conn, payload, time.Millisecond); err != nil {
		t.Fatalf("the fallback must succeed, got %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && received() < len(payload) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := received(); got != len(payload) {
		t.Fatalf("the peer received %d bytes, want exactly %d (one write)", got, len(payload))
	}
}

// TestWindowsPostWriteFailureDoesNotWriteAgain: stage unknown, so the adapter reports the error and writes
// nothing more.
func TestWindowsPostWriteFailureDoesNotWriteAgain(t *testing.T) {
	conn, received := countingPeer(t)
	withWinAckWait(t, func(context.Context, net.Conn, []byte) error {
		return errors.New("EStats query failed after the write")
	})

	payload := make([]byte, 256)
	wrote, err := writeAndWaitAck(context.Background(), conn, payload, time.Millisecond)
	if err == nil {
		t.Fatal("a post-write failure must be reported")
	}
	if wrote {
		t.Fatal("the adapter must not claim the write succeeded when the stage is unknown")
	}

	time.Sleep(200 * time.Millisecond)
	if got := received(); got != 0 {
		t.Fatalf("the adapter wrote %d bytes after an unknown-stage failure; a duplicate fragment on the wire", got)
	}
}

// TestWindowsContextEndedMeansWritten: the API writes first, so a context error means the payload went out and
// the WAIT was ended - the sentinel, not a write failure.
func TestWindowsContextEndedMeansWritten(t *testing.T) {
	conn, _ := countingPeer(t)
	withWinAckWait(t, func(context.Context, net.Conn, []byte) error {
		return context.Canceled
	})

	wrote, err := writeAndWaitAck(context.Background(), conn, make([]byte, 32), time.Millisecond)
	if !wrote || !errors.Is(err, errAckWaitBudget) {
		t.Fatalf("a context error after the API's write is an ended wait, got wrote=%v err=%v", wrote, err)
	}
}

// TestWindowsCancelledFallbackDelayIsAnEndedWait: the delay is part of the wait, so cancelling it is not success.
func TestWindowsCancelledFallbackDelayIsAnEndedWait(t *testing.T) {
	conn, _ := countingPeer(t)
	withWinAckWait(t, func(context.Context, net.Conn, []byte) error {
		return os.NewSyscallError("SetPerTcpConnectionEStatsSendBufferV0", windows.ERROR_ACCESS_DENIED)
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	wrote, err := writeAndWaitAck(ctx, conn, make([]byte, 32), time.Second)
	if !wrote || !errors.Is(err, errAckWaitBudget) {
		t.Fatalf("a cancelled fallback delay is an ended wait, got wrote=%v err=%v", wrote, err)
	}
}

// TestWindowsPostWriteDenialIsNotRewritten is the case the review named: the SAME errno arriving from the
// post-write query must not be mistaken for "nothing was sent". The seam here writes one payload itself, then
// returns the denial unwrapped - exactly what a failed EStats query looks like.
func TestWindowsPostWriteDenialIsNotRewritten(t *testing.T) {
	conn, received := countingPeer(t)
	withWinAckWait(t, func(_ context.Context, target net.Conn, payload []byte) error {
		if _, writeErr := target.Write(payload); writeErr != nil {
			return writeErr
		}
		// Post-write query refusal: the pinned sing returns it unwrapped.
		return windows.ERROR_ACCESS_DENIED
	})

	payload := make([]byte, 256)
	wrote, err := writeAndWaitAck(context.Background(), conn, payload, time.Millisecond)
	if err == nil {
		t.Fatal("a post-write denial must be reported")
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("the original error must be preserved, got %v", err)
	}
	if wrote {
		t.Fatal("the adapter cannot claim a completed write when the stage is unknown")
	}

	time.Sleep(200 * time.Millisecond)
	if got := received(); got != len(payload) {
		t.Fatalf("the peer received %d bytes, want exactly %d: the payload must not be written twice", got, len(payload))
	}
}
