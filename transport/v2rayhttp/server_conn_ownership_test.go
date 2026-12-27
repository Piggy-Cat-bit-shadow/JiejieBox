package v2rayhttp

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
)

// ownershipTestWriter is a pure-Go http.ResponseWriter whose Write and Flush
// paths can be parked until ServerHTTPConn.Close sets a write deadline through
// http.ResponseController. That is the same mechanism net/http uses to unblock
// a handler write on a streaming response.
type ownershipTestWriter struct {
	header http.Header

	blockWrite bool
	blockFlush bool
	writeErr   error

	writeStarted chan struct{}
	flushStarted chan struct{}
	unblock      chan struct{}

	startOnce   sync.Once
	flushOnce   sync.Once
	unblockOnce sync.Once

	writeCalls    atomic.Int32
	flushCalls    atomic.Int32
	closeCalls    atomic.Int32
	deadlineCalls atomic.Int32

	deadlineMu   sync.Mutex
	lastDeadline time.Time
}

func newOwnershipTestWriter() *ownershipTestWriter {
	return &ownershipTestWriter{
		header:       make(http.Header),
		writeErr:     os.ErrDeadlineExceeded,
		writeStarted: make(chan struct{}),
		flushStarted: make(chan struct{}),
		unblock:      make(chan struct{}),
	}
}

func (w *ownershipTestWriter) Header() http.Header {
	return w.header
}

func (w *ownershipTestWriter) WriteHeader(int) {}

func (w *ownershipTestWriter) Write(p []byte) (int, error) {
	w.writeCalls.Add(1)
	if w.blockWrite {
		w.startOnce.Do(func() { close(w.writeStarted) })
		<-w.unblock
		return 0, w.writeErr
	}
	return len(p), nil
}

// FlushError is probed by http.ResponseController before http.Flusher. Returning
// an error lets the test observe the error net/http records when a flush is cut
// short by the write deadline.
func (w *ownershipTestWriter) FlushError() error {
	w.flushCalls.Add(1)
	if w.blockFlush {
		w.flushOnce.Do(func() { close(w.flushStarted) })
		<-w.unblock
		return w.writeErr
	}
	return nil
}

func (w *ownershipTestWriter) SetWriteDeadline(t time.Time) error {
	w.deadlineCalls.Add(1)
	w.deadlineMu.Lock()
	w.lastDeadline = t
	w.deadlineMu.Unlock()
	w.unblockOnce.Do(func() { close(w.unblock) })
	return nil
}

// Close is also called through HTTP2Conn.Close. It releases a parked writer so
// a failing test cannot leave a goroutine behind; the test still asserts that
// Close used SetWriteDeadline before reaching this point.
func (w *ownershipTestWriter) Close() error {
	w.closeCalls.Add(1)
	w.unblockOnce.Do(func() { close(w.unblock) })
	return nil
}

func (w *ownershipTestWriter) lastSetDeadline() time.Time {
	w.deadlineMu.Lock()
	defer w.deadlineMu.Unlock()
	return w.lastDeadline
}

func newOwnershipServerConn(w *ownershipTestWriter) *ServerHTTPConn {
	return &ServerHTTPConn{
		HTTP2Conn:  NewHTTPConn(strings.NewReader(""), w),
		Controller: http.NewResponseController(w),
	}
}

type ownershipWriteResult struct {
	n   int
	err error
}

func waitOwnershipSignal(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestServerHTTPConnCloseUnblocksBlockedWrite(t *testing.T) {
	w := newOwnershipTestWriter()
	w.blockWrite = true
	conn := newOwnershipServerConn(w)

	writeDone := make(chan ownershipWriteResult, 1)
	go func() {
		n, err := conn.Write([]byte("payload"))
		writeDone <- ownershipWriteResult{n: n, err: err}
	}()
	waitOwnershipSignal(t, w.writeStarted, "blocked ServerHTTPConn.Write")

	closed := make(chan error, 1)
	go func() { closed <- conn.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("ServerHTTPConn.Close() error = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ServerHTTPConn.Close() did not return within the deadline")
	}
	select {
	case result := <-writeDone:
		if !errors.Is(result.err, net.ErrClosed) {
			t.Fatalf("blocked Write error = %v, want net.ErrClosed", result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked ServerHTTPConn.Write was not unblocked within the deadline")
	}
	if got := w.deadlineCalls.Load(); got != 1 {
		t.Fatalf("SetWriteDeadline calls = %d, want 1", got)
	}
	if got := w.lastSetDeadline(); got.IsZero() {
		t.Fatal("Close set a zero write deadline")
	}
	if got := w.closeCalls.Load(); got != 1 {
		t.Fatalf("response writer Close calls = %d, want 1", got)
	}
	// Writes arriving after close are refused before the response writer is
	// touched again.
	n, err := conn.Write([]byte("late"))
	if n != 0 || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after close = (%d, %v), want (0, net.ErrClosed)", n, err)
	}
	if got := w.writeCalls.Load(); got != 1 {
		t.Fatalf("writer Write calls after rejected write = %d, want 1", got)
	}
}

func TestHTTP2ConnWrapperCloseUnblocksBlockedWrite(t *testing.T) {
	w := newOwnershipTestWriter()
	w.blockWrite = true
	conn := NewHTTP2Wrapper(newOwnershipServerConn(w))

	writeDone := make(chan ownershipWriteResult, 1)
	go func() {
		n, err := conn.Write([]byte("payload"))
		writeDone <- ownershipWriteResult{n: n, err: err}
	}()
	waitOwnershipSignal(t, w.writeStarted, "blocked HTTP2ConnWrapper.Write")

	closed := make(chan error, 1)
	go func() { closed <- conn.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("HTTP2ConnWrapper.Close() error = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP2ConnWrapper.Close() did not return within the deadline")
	}
	select {
	case result := <-writeDone:
		if !errors.Is(result.err, net.ErrClosed) {
			t.Fatalf("blocked Write error = %v, want net.ErrClosed", result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked HTTP2ConnWrapper.Write was not unblocked within the deadline")
	}
	if got := w.deadlineCalls.Load(); got != 1 {
		t.Fatalf("SetWriteDeadline calls = %d, want 1", got)
	}
	if got := w.closeCalls.Load(); got != 1 {
		t.Fatalf("response writer Close calls = %d, want 1", got)
	}
	if n, err := conn.Write([]byte("late")); n != 0 || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after close = (%d, %v), want (0, net.ErrClosed)", n, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("second Close() error = %v, want nil", err)
	}
	if got := w.closeCalls.Load(); got != 1 {
		t.Fatalf("response writer Close calls after second Close = %d, want 1", got)
	}
}

func TestServerHTTPConnCloseUnblocksBlockedFlush(t *testing.T) {
	w := newOwnershipTestWriter()
	w.blockFlush = true
	conn := newOwnershipServerConn(w)

	writeDone := make(chan ownershipWriteResult, 1)
	go func() {
		n, err := conn.Write([]byte("payload"))
		writeDone <- ownershipWriteResult{n: n, err: err}
	}()
	waitOwnershipSignal(t, w.flushStarted, "blocked ServerHTTPConn.Write flush")

	closed := make(chan error, 1)
	go func() { closed <- conn.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("ServerHTTPConn.Close() error = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ServerHTTPConn.Close() did not return within the deadline")
	}
	select {
	case result := <-writeDone:
		if !errors.Is(result.err, net.ErrClosed) {
			t.Fatalf("Write interrupted during Flush error = %v, want net.ErrClosed", result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked flush did not release Write within the deadline")
	}
	if got := w.flushCalls.Load(); got != 1 {
		t.Fatalf("response controller Flush calls = %d, want 1", got)
	}
	if got := w.deadlineCalls.Load(); got != 1 {
		t.Fatalf("SetWriteDeadline calls = %d, want 1", got)
	}
	if _, err := conn.Write([]byte("late")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after close error = %v, want net.ErrClosed", err)
	}
}

func TestServerHTTPConnWriteFlushesViaControllerAndRefusesAfterClose(t *testing.T) {
	w := newOwnershipTestWriter()
	conn := newOwnershipServerConn(w)

	n, err := conn.Write([]byte("payload"))
	if err != nil || n != len("payload") {
		t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len("payload"))
	}
	if got := w.writeCalls.Load(); got != 1 {
		t.Fatalf("writer Write calls = %d, want 1", got)
	}
	if got := w.flushCalls.Load(); got != 1 {
		t.Fatalf("response controller Flush calls = %d, want 1", got)
	}
	if got := w.deadlineCalls.Load(); got != 0 {
		t.Fatalf("SetWriteDeadline calls before Close = %d, want 0", got)
	}

	if err = conn.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}
	if got := w.deadlineCalls.Load(); got != 0 {
		t.Fatalf("Close without an in-flight write set a deadline %d time(s)", got)
	}
	if got := w.closeCalls.Load(); got != 1 {
		t.Fatalf("response writer Close calls = %d, want 1", got)
	}
	n, err = conn.Write([]byte("late"))
	if n != 0 || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after close = (%d, %v), want (0, net.ErrClosed)", n, err)
	}
	if got := w.writeCalls.Load(); got != 1 {
		t.Fatalf("writer Write calls after close = %d, want 1", got)
	}
	if got := w.flushCalls.Load(); got != 1 {
		t.Fatalf("response controller Flush calls after close = %d, want 1", got)
	}
}

type ownershipCountingConn struct {
	closeCalls atomic.Int32
	writeCalls atomic.Int32
}

func (c *ownershipCountingConn) Read([]byte) (int, error) {
	return 0, io.EOF
}

func (c *ownershipCountingConn) Write(p []byte) (int, error) {
	c.writeCalls.Add(1)
	return len(p), nil
}

func (c *ownershipCountingConn) Close() error {
	c.closeCalls.Add(1)
	return nil
}

func (c *ownershipCountingConn) LocalAddr() net.Addr              { return nil }
func (c *ownershipCountingConn) RemoteAddr() net.Addr             { return nil }
func (c *ownershipCountingConn) SetDeadline(time.Time) error      { return nil }
func (c *ownershipCountingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *ownershipCountingConn) SetWriteDeadline(time.Time) error { return nil }

func TestHTTP2ConnWrapperConcurrentCloseClosesUnderlyingOnce(t *testing.T) {
	underlying := &ownershipCountingConn{}
	conn := NewHTTP2Wrapper(underlying)

	const goroutines = 32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			if i%2 == 0 {
				_ = conn.Close()
			} else {
				conn.CloseWrapper()
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if got := underlying.closeCalls.Load(); got != 1 {
		t.Fatalf("underlying Close calls = %d, want exactly 1", got)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close() after concurrent closes error = %v, want nil", err)
	}
	if got := underlying.closeCalls.Load(); got != 1 {
		t.Fatalf("underlying Close calls after repeated Close = %d, want 1", got)
	}
	if n, err := conn.Write([]byte("late")); n != 0 || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after close = (%d, %v), want (0, net.ErrClosed)", n, err)
	}
}

func TestHTTP2ConnWrapperCloseWrapperClosesUnderlying(t *testing.T) {
	underlying := &ownershipCountingConn{}
	conn := NewHTTP2Wrapper(underlying)
	conn.CloseWrapper()
	if got := underlying.closeCalls.Load(); got != 1 {
		t.Fatalf("underlying Close calls after CloseWrapper = %d, want 1", got)
	}
	if got := underlying.writeCalls.Load(); got != 0 {
		t.Fatalf("underlying Write calls before any write = %d, want 0", got)
	}
}

func TestHTTP2ConnWrapperWriteBufferAfterCloseReleasesBuffer(t *testing.T) {
	underlying := &ownershipCountingConn{}
	conn := NewHTTP2Wrapper(underlying)
	conn.CloseWrapper()

	var releases atomic.Int32
	observer := &buf.BufferObserver{
		OnRelease: func(requested, backing int) {
			releases.Add(1)
		},
	}
	buffer := buf.NewSizeWithObserver(64, observer)
	if got := buffer.Len(); got != 0 {
		t.Fatalf("new buffer Len = %d, want 0", got)
	}
	err := conn.WriteBuffer(buffer)
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("WriteBuffer after close error = %v, want net.ErrClosed", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("buffer final Release calls = %d, want 1", got)
	}
	if got := buffer.Len(); got != 0 {
		t.Fatalf("released buffer Len = %d, want 0", got)
	}
	if got := underlying.writeCalls.Load(); got != 0 {
		t.Fatalf("underlying Write calls for a closed wrapper = %d, want 0", got)
	}
}

// TestServerHTTPConnWithHTTPTestServerResponseWriter exercises the real
// net/http ResponseWriter and http.NewResponseController wiring rather than
// the synthetic writer above.
func TestServerHTTPConnWithHTTPTestServerResponseWriter(t *testing.T) {
	handlerDone := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		conn := &ServerHTTPConn{
			HTTP2Conn:  NewHTTPConn(request.Body, writer),
			Controller: http.NewResponseController(writer),
		}
		n, err := conn.Write([]byte("payload"))
		if err != nil || n != len("payload") {
			handlerDone <- fmt.Errorf("Write = (%d, %v), want (%d, nil)", n, err, len("payload"))
			return
		}
		if err = conn.Close(); err != nil {
			handlerDone <- fmt.Errorf("Close = %v, want nil", err)
			return
		}
		if n, err = conn.Write([]byte("late")); n != 0 || !errors.Is(err, net.ErrClosed) {
			handlerDone <- fmt.Errorf("Write after close = (%d, %v), want (0, net.ErrClosed)", n, err)
			return
		}
		handlerDone <- nil
	}))
	defer server.Close()

	response, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatalf("GET httptest server: %v", err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if string(body) != "payload" {
		t.Fatalf("response body = %q, want %q", body, "payload")
	}
	select {
	case err = <-handlerDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("httptest handler did not finish")
	}
}
