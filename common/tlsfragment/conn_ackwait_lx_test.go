package tf

// Round-08 review, R1-03. Two halves of one contract:
//
//  1. The ACK wait may be abandoned - that is the whole point of the budget - but the caller must only
//     be told "success" when the fragment really was written. The wrapper used to infer that from the
//     deadline alone, while the function it wraps also performs the write, so a write error racing the
//     deadline was swallowed. Only errAckWaitBudget may be mapped to nil now.
//  2. The fallback delay the platforms sleep before continuing is not a place to ignore Close: a plain
//     time.Sleep kept the handshake alive for its full length after the caller had gone.

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func ackWaitTestConn(t *testing.T, wait func(ctx context.Context, conn *net.TCPConn, payload []byte, fallbackDelay time.Duration) (bool, error)) *Conn {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	go func() {
		buffer := make([]byte, 4096)
		for {
			if _, err := server.Read(buffer); err != nil {
				return
			}
		}
	}()
	previous := ackWaitFn
	ackWaitFn = wait
	t.Cleanup(func() { ackWaitFn = previous })
	conn, err := NewConn(client, context.Background(), legacyCombinedFragmentMethod, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// TestAWriteErrorIsNotSwallowedWhenTheBudgetExpires is the regression for the swallowed half.
func TestAWriteErrorIsNotSwallowedWhenTheBudgetExpires(t *testing.T) {
	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 50 * time.Millisecond
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	writeErr := errors.New("write: broken pipe")
	conn := ackWaitTestConn(t, func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		// The write fails and the WRAPPER's budget expires in the same window. wrote=false is what makes
		// this unambiguous: a budget that expires around a failed write must never be read as success.
		<-ctx.Done()
		return false, writeErr
	})

	err := conn.writeAndWaitAckLx([]byte("fragment"))
	if err == nil {
		t.Fatal("a write error must never be reported as a completed fragment, even when the budget expired")
	}
	if !errors.Is(err, writeErr) {
		t.Fatalf("the caller must see the write error itself, got %v", err)
	}
}

// TestTheAbandonedWaitAloneIsSuccess is the other half: the sentinel still means success.
func TestTheAbandonedWaitAloneIsSuccess(t *testing.T) {
	conn := ackWaitTestConn(t, func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		return true, errAckWaitBudget
	})

	if err := conn.writeAndWaitAckLx([]byte("fragment")); err != nil {
		t.Fatalf("an abandoned wait after a completed write is success, got %v", err)
	}
}

// TestAFailedControlPassIsReported pins that the platform query's own errors are not silently treated
// as an abandoned wait either.
func TestAFailedControlPassIsReported(t *testing.T) {
	controlErr := errors.New("control: bad file descriptor")
	conn := ackWaitTestConn(t, func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		return true, controlErr
	})

	err := conn.writeAndWaitAckLx([]byte("fragment"))
	if !errors.Is(err, controlErr) {
		t.Fatalf("a failed wait pass must be reported, got %v", err)
	}
}

// TestTheFallbackDelayStopsOnClose proves the delay is cancellable rather than a sleep.
func TestTheFallbackDelayStopsOnClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	cancel()
	if completed := sleepAckFallback(ctx, 5*time.Second); completed {
		t.Fatal("a cancelled fallback delay must report that it did NOT complete")
	}

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("the fallback delay must end when the context does, waited %s", elapsed)
	}
}
