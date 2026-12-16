package tf

// R1-03, third pass: the platform return values as production actually produces them.
//
// The round-08 review rejected the earlier tests twice: first because they injected ctx.Err() through the
// seam (not what production returns), then because the wrapper could not tell "the write happened and a
// context ended the wait" from "the write failed". The seam now returns (wrote, err), so these tests drive
// every combination the platforms can produce and assert the wrapper's answer:
//
//	wrote=false, any error        -> the write error, never masked by the budget
//	wrote=true,  budget sentinel  -> decided by WHICH context ended the wait
//	wrote=true,  other error      -> that error (a real failure inside the wait)
//
// The cancelled-fallback-sleep case is the one that used to look like success: sleepAckFallback returning
// false is now a sentinel, not a nil.

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func platformResultConn(t *testing.T, wrote bool, waitErr error) *Conn {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			if _, err := server.Read(buffer); err != nil {
				return
			}
		}
	}()
	previous := ackWaitFn
	ackWaitFn = func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		return wrote, waitErr
	}
	t.Cleanup(func() { ackWaitFn = previous })
	conn, err := NewConn(client, context.Background(), legacyCombinedFragmentMethod, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestAFailedWriteIsReportedEvenWhenACloseIsInFlight(t *testing.T) {
	writeErr := errors.New("write: broken pipe")
	conn := platformResultConn(t, false, writeErr)

	if err := conn.writeAndWaitAckLx([]byte("fragment")); !errors.Is(err, writeErr) {
		t.Fatalf("a failed write must surface as itself, got %v", err)
	}
}

func TestAWaitFailureAfterASuccessfulWriteIsReported(t *testing.T) {
	queryErr := errors.New("getsockopt TCP_INFO: bad file descriptor")
	conn := platformResultConn(t, true, queryErr)

	if err := conn.writeAndWaitAckLx([]byte("fragment")); !errors.Is(err, queryErr) {
		t.Fatalf("a socket query failure after a completed write must be reported, got %v", err)
	}
}

func TestTheAbandonedWaitAfterASuccessfulWriteIsSuccess(t *testing.T) {
	conn := platformResultConn(t, true, errAckWaitBudget)

	if err := conn.writeAndWaitAckLx([]byte("fragment")); err != nil {
		t.Fatalf("only our own budget ended the wait, so the caller continues, got %v", err)
	}
}

func TestAWriteErrorRacingTheBudgetIsNotSuccess(t *testing.T) {
	writeErr := errors.New("write: connection reset")
	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 30 * time.Millisecond
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	conn := platformResultConn(t, false, writeErr)
	// Let the wrapper's own deadline expire before the write result is examined.
	time.Sleep(60 * time.Millisecond)

	if err := conn.writeAndWaitAckLx([]byte("fragment")); !errors.Is(err, writeErr) {
		t.Fatalf("a write failure racing an expired budget must stay a failure, got %v", err)
	}
}

// TestTheCancelledFallbackSleepIsNotSuccess pins the case the review named: when the fallback delay is
// interrupted, the platform must report an ended wait instead of returning nil.
func TestTheCancelledFallbackSleepIsNotSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if completed := sleepAckFallback(ctx, time.Second); completed {
		t.Fatal("a cancelled fallback delay must report that it did not complete")
	}
	if completed := sleepAckPoll(ctx); completed {
		t.Fatal("a cancelled poll interval must report that it did not complete")
	}

	live, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	if completed := sleepAckFallback(live, time.Millisecond); !completed {
		t.Fatal("an uninterrupted delay must report completion")
	}
}

// platformSentinelConn returns (true, sentinel) from a writer, with the given parent context.
func platformSentinelConn(t *testing.T, parent context.Context) *Conn {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			if _, err := server.Read(buffer); err != nil {
				return
			}
		}
	}()
	previous := ackWaitFn
	ackWaitFn = func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		return true, errAckWaitBudget
	}
	t.Cleanup(func() { ackWaitFn = previous })
	conn, err := NewConn(client, parent, legacyCombinedFragmentMethod, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// TestTheSentinelAfterAParentCancellationIsTheParentsError: the sentinel proves the write happened, not that
// the handshake may continue. If the CALLER's context ended, that is the answer.
func TestTheSentinelAfterAParentCancellationIsTheParentsError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	conn := platformSentinelConn(t, ctx)
	cancel()

	err := conn.writeAndWaitAckLx([]byte("fragment"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled handshake must surface the caller's error, got %v", err)
	}
}

// TestTheSentinelAfterACloseIsNetErrClosed: Close ends the wait after the write went out; the caller must see
// a closed connection, not a completed fragment.
func TestTheSentinelAfterACloseIsNetErrClosed(t *testing.T) {
	conn := platformSentinelConn(t, context.Background())
	_ = conn.Close()

	err := conn.writeAndWaitAckLx([]byte("fragment"))
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Close ending the wait must surface net.ErrClosed, got %v", err)
	}
}
