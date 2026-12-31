package v2rayxhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// lateReadAfterCloseBody makes the teardown/read interleaving deterministic:
// Close announces that it has started and waits, Read then returns payload with
// a nil error, and only after that may Close finish. This is the late-body
// schedule that races splitConn.uploadFailed's teardown mark in production.
type lateReadAfterCloseBody struct {
	closeStarted chan struct{}
	readDone     chan struct{}
	closeDone    chan struct{}
	closeOnce    sync.Once
	readOnce     sync.Once
	closes       atomic.Int32
	closed       atomic.Bool
}

func newLateReadAfterCloseBody() *lateReadAfterCloseBody {
	return &lateReadAfterCloseBody{
		closeStarted: make(chan struct{}),
		readDone:     make(chan struct{}),
		closeDone:    make(chan struct{}),
	}
}

func (b *lateReadAfterCloseBody) Read(p []byte) (int, error) {
	if b.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	<-b.closeStarted
	n := copy(p, "late-success-after-upload-failure")
	b.readOnce.Do(func() { close(b.readDone) })
	return n, nil
}

func (b *lateReadAfterCloseBody) Close() error {
	b.closes.Add(1)
	b.closeOnce.Do(func() {
		close(b.closeStarted)
		<-b.readDone
		b.closed.Store(true)
		close(b.closeDone)
	})
	return nil
}

type lateReadAfterCloseTransport struct {
	getEntered chan struct{}
	getRespond chan struct{}
	uploadFail chan struct{}
	body       *lateReadAfterCloseBody
	getOnce    sync.Once
}

func (t *lateReadAfterCloseTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		go func() {
			buf := make([]byte, 1)
			_, _ = request.Body.Read(buf)
		}()
		<-t.uploadFail
		return nil, errors.New("upload POST broke after the raise")
	}
	t.getOnce.Do(func() { close(t.getEntered) })
	<-t.getRespond
	return verifyOK(t.body), nil
}

// TestSplitConnLateSuccessfulReadAfterUploadFailureDoesNotResetBreaker forces
// the Read-before-Close outcome of the late-body race. The upload failure has
// already charged one failure and marked localClosed before the GET response is
// released. The late body still returns data,nil, but that success is neutral
// and must not erase the failure streak.
func TestSplitConnLateSuccessfulReadAfterUploadFailureDoesNotResetBreaker(t *testing.T) {
	transport := &lateReadAfterCloseTransport{
		getEntered: make(chan struct{}),
		getRespond: make(chan struct{}),
		uploadFail: make(chan struct{}),
		body:       newLateReadAfterCloseBody(),
	}
	client := verifyClient(t, modeStreamUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	split, ok := conn.(*splitConn)
	if !ok {
		t.Fatalf("DialContext connection = %T, want *splitConn", conn)
	}
	select {
	case <-transport.getEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("download RoundTrip never entered")
	}
	type readResult struct {
		n   int
		err error
	}
	reads := make(chan readResult, 1)
	go func() {
		buffer := make([]byte, 64)
		n, err := conn.Read(buffer)
		reads <- readResult{n: n, err: err}
	}()

	close(transport.uploadFail)
	deadline := time.After(2 * time.Second)
	for {
		if r3PoolFails(client.xmux) == 1 && split.breaker.localClosed.Load() {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("upload failure not recorded/marked: consecFails=%d localClosed=%v", r3PoolFails(client.xmux), split.breaker.localClosed.Load())
		default:
			time.Sleep(time.Millisecond)
		}
	}

	close(transport.getRespond)
	var result readResult
	select {
	case result = <-reads:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Read did not return from the late body")
	}
	if want := len("late-success-after-upload-failure"); result.n != want || !errors.Is(result.err, net.ErrClosed) {
		t.Fatalf("late body Read = (%d, %v), want (%d, net.ErrClosed after raw success)", result.n, result.err, want)
	}
	select {
	case <-transport.body.closeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("late body Close did not finish after the forced Read returned")
	}
	if got := r3PoolFails(client.xmux); got != 1 {
		t.Fatalf("late successful Read after uploadFailed reset consecFails=%d, want 1", got)
	}
	if got := transport.body.closes.Load(); got != 1 {
		t.Fatalf("late body Close count = %d, want exactly 1", got)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close after upload failure: %v", err)
	}
	if got := r3PoolUsage(client.xmux); got != 0 {
		t.Fatalf("pool usage after forced late success and Close = %d, want 0", got)
	}
	_ = client.Close()
}
