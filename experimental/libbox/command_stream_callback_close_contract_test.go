package libbox

import (
	"context"
	"sync"
	"testing"
	"time"
)

// TestStreamSessionCloseDoesNotWaitForInFlightCallback pins the Close contract at the callback
// boundary: a callback that was already admitted may still be running when Close returns. Close
// only announces closure and cancellation; it must not join that callback. (Close called from
// inside a callback is covered separately by TestStreamSessionCloseInsideOnProgressReturnsImmediately.)
func TestStreamSessionCloseDoesNotWaitForInFlightCallback(t *testing.T) {
	const wait = 5 * time.Second

	ctx, cancel := context.WithCancel(context.Background())
	session := &streamSession{
		ctx:       ctx,
		cancel:    cancel,
		closeDone: make(chan struct{}),
	}

	callbackEntered := make(chan struct{})
	releaseCallback := make(chan struct{})
	callbackDone := make(chan struct{})
	deliverResult := make(chan bool, 1)
	deliverReturned := make(chan struct{})

	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(releaseCallback) })
	}

	var closeResult chan error
	var closeReturned chan struct{}
	closeStarted := false

	t.Cleanup(func() {
		// Release the callback first so a failed assertion above cannot strand the deliver
		// goroutine, and cancel in case the test failed before it reached Close.
		release()
		cancel()
		select {
		case <-deliverReturned:
		case <-time.After(wait):
			t.Error("cleanup: deliver goroutine did not return")
		}
		if closeStarted {
			select {
			case <-closeReturned:
			default:
				// This unit test has no receive goroutine, so closeDone is test-owned. Closing
				// it lets an implementation that wrongly waits there unwind after the failure
				// has been recorded instead of leaking the Close goroutine.
				close(session.closeDone)
				select {
				case <-closeReturned:
				case <-time.After(wait):
					t.Error("cleanup: Close goroutine did not return")
				}
			}
		}
	})

	go func() {
		defer close(deliverReturned)
		deliverResult <- session.deliver(func() {
			close(callbackEntered)
			<-releaseCallback
			close(callbackDone)
		})
	}()

	select {
	case <-callbackEntered:
	case <-time.After(wait):
		t.Fatal("deliver never entered the callback")
	}

	closeResult = make(chan error, 1)
	closeReturned = make(chan struct{})
	closeStarted = true
	go func() {
		defer close(closeReturned)
		closeResult <- session.Close()
	}()

	select {
	case <-closeReturned:
		if err := <-closeResult; err != nil {
			t.Fatalf("Close() = %v; want nil", err)
		}
	case <-time.After(wait):
		t.Fatal("Close blocked on an already-entered callback")
	}

	select {
	case <-ctx.Done():
	default:
		t.Fatal("Close returned without cancelling the session context")
	}
	select {
	case <-callbackDone:
		t.Fatal("callback finished before Close returned; overlap was not established")
	default:
	}

	release()
	select {
	case <-callbackDone:
	case <-time.After(wait):
		t.Fatal("already-admitted callback did not finish after Close returned")
	}
	select {
	case admitted := <-deliverResult:
		if !admitted {
			t.Fatal("deliver reported rejection after admitting the callback")
		}
	case <-time.After(wait):
		t.Fatal("deliver did not return after the callback finished")
	}
	select {
	case <-deliverReturned:
	case <-time.After(wait):
		t.Fatal("deliver goroutine did not exit after reporting its result")
	}
}
