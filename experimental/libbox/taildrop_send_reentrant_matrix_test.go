package libbox

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/stretchr/testify/require"
)

type taildropSendCanceledStream struct {
	daemon.StartedService_SendTaildropFilesClient
	called chan struct{}
}

func (s *taildropSendCanceledStream) Send(*daemon.TaildropSendClientMessage) error {
	close(s.called)
	return context.Canceled
}

type taildropSendEOFStream struct {
	daemon.StartedService_SendTaildropFilesClient
	called chan struct{}
}

func (s *taildropSendEOFStream) Send(*daemon.TaildropSendClientMessage) error {
	close(s.called)
	return io.EOF
}

func TestTaildropSendProgressWriteDoesNotWaitForOwnReceiveLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := &taildropSendEOFStream{called: make(chan struct{})}
	session := &TaildropSendSession{streamSession: streamSession{ctx: ctx, cancel: cancel, closeDone: make(chan struct{})}, stream: stream}
	client := &CommandClient{standalone: true, standaloneCalls: 1, connectionEpoch: 5}
	lease := commandCallLease{epoch: 5}
	done := make(chan error, 1)
	terminal := make(chan struct{}, 1)
	client.receiveStream(&session.streamSession, lease, func() func() {
		session.deliver(func() { done <- session.WriteChunk([]byte("next chunk")) })
		return func() { terminal <- struct{}{} }
	})
	select {
	case <-stream.called:
	case <-time.After(time.Second):
		t.Fatal("the progress callback never entered Send")
	}
	select {
	case err := <-done:
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected a send termination error, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("progress callback waits for closeDone after Send EOF; only return from that same callback can let receiveStream close it")
	}
	select {
	case <-session.closeDone:
	case <-time.After(time.Second):
		t.Fatal("receive loop did not settle")
	}
	select {
	case <-terminal:
	case <-time.After(time.Second):
		t.Fatal("the receive loop did not publish its terminal callback")
	}
	select {
	case <-terminal:
		t.Fatal("the receive loop published its terminal callback more than once")
	default:
	}
	client.clientAccess.Lock()
	remaining := client.standaloneCalls
	client.clientAccess.Unlock()
	if remaining != 0 {
		t.Fatalf("standalone lease was not released exactly once, remaining=%d", remaining)
	}
	require.NoError(t, session.Close()) // explicit Close after settlement stays silent and must not add another terminal
}

func TestTaildropSendFinishFileDoesNotWaitForOwnReceiveLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := &taildropSendEOFStream{called: make(chan struct{})}
	session := &TaildropSendSession{streamSession: streamSession{ctx: ctx, cancel: cancel, closeDone: make(chan struct{})}, stream: stream}
	client := new(CommandClient)
	done := make(chan error, 1)
	client.receiveStream(&session.streamSession, commandCallLease{}, func() func() {
		session.deliver(func() { done <- session.FinishFile() })
		return nil
	})
	select {
	case <-stream.called:
	case <-time.After(time.Second):
		t.Fatal("the progress callback never entered Send")
	}
	select {
	case err := <-done:
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected a send termination error, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("progress callback waits for closeDone after Send EOF; only return from that same callback can let receiveStream close it")
	}
	select {
	case <-session.closeDone:
	case <-time.After(time.Second):
		t.Fatal("receive loop did not settle")
	}
}

func TestTaildropSendCanceledWriteDoesNotWaitForOwnReceiveLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := &taildropSendCanceledStream{called: make(chan struct{})}
	session := &TaildropSendSession{streamSession: streamSession{ctx: ctx, cancel: cancel, closeDone: make(chan struct{})}, stream: stream}
	client := new(CommandClient)
	done := make(chan error, 1)
	client.receiveStream(&session.streamSession, commandCallLease{}, func() func() {
		session.deliver(func() { done <- session.WriteChunk([]byte("next chunk")) })
		return nil
	})
	select {
	case <-stream.called:
	case <-time.After(time.Second):
		t.Fatal("the progress callback never entered Send")
	}
	select {
	case err := <-done:
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected a send termination error, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("progress callback waits for closeDone after Send EOF; only return from that same callback can let receiveStream close it")
	}
	select {
	case <-session.closeDone:
	case <-time.After(time.Second):
		t.Fatal("receive loop did not settle")
	}
}

func TestTaildropSendExternalFailureDoesNotWaitForBlockedCallbackOrCloseDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := &taildropSendEOFStream{called: make(chan struct{})}
	session := &TaildropSendSession{streamSession: streamSession{ctx: ctx, cancel: cancel, closeDone: make(chan struct{})}, stream: stream}
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	terminal := make(chan int, 2)
	client := new(CommandClient)
	client.receiveStream(&session.streamSession, commandCallLease{}, func() func() {
		session.deliver(func() { close(entered); <-release })
		return func() { terminal <- 1 }
	})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("receive loop failed to enter callback")
	}
	done := make(chan error, 1)
	go func() { done <- session.WriteChunk([]byte("outside the callback")) }()
	select {
	case <-stream.called:
	case <-time.After(time.Second):
		t.Fatal("sender never hit failing Send")
	}
	select {
	case err := <-done:
		require.ErrorIs(t, err, os.ErrClosed, "a failed Send/Yield closes only this write, not the session terminal")
	case <-time.After(time.Second):
		t.Fatal("external sender waited for the receive callback or closeDone instead of returning its local failure")
	}
	select {
	case <-session.closeDone:
		t.Fatal("closeDone settled before callback release")
	default:
	}
	select {
	case <-terminal:
		t.Fatal("terminal callback ran before callback release")
	default:
	}
	close(release)
	select {
	case <-session.closeDone:
	case <-time.After(time.Second):
		t.Fatal("receive loop did not settle after callback release")
	}
	select {
	case <-terminal:
	case <-time.After(time.Second):
		t.Fatal("receive loop did not publish terminal callback")
	}
	select {
	case <-terminal:
		t.Fatal("terminal callback published more than once")
	case <-time.After(50 * time.Millisecond):
	}
}
