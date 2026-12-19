package libbox

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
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
