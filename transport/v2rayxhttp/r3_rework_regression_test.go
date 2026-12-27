package v2rayxhttp

// R3-B01 rework regressions after the independent FAIL on 98057d12.
//
// F1/F2: packet-up Close drains accepted uploads before it tears the session
// down; a download body bound while the tail POST is still in flight must stay
// readable, be closed exactly once at finishClose, and a local close must not
// be charged to the breaker.
// F3: when stream-one/stream-up DialContext aborts before the raise and later
// returns the dial error, a 200 response body arriving afterwards has no conn
// owner; the abort must record the same late-body intent and close it once.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// r3MidDrainTransport withholds the download GET response and keeps the first
// upload POST in flight until the test releases it.
type r3MidDrainTransport struct {
	getEntered  chan struct{}
	getRespond  chan struct{}
	postStarted chan struct{}
	postRelease chan struct{}
	body        *r3CountingBody
	getOnce     sync.Once
	postOnce    sync.Once
}

func newR3MidDrainTransport() *r3MidDrainTransport {
	return &r3MidDrainTransport{
		getEntered:  make(chan struct{}),
		getRespond:  make(chan struct{}),
		postStarted: make(chan struct{}),
		postRelease: make(chan struct{}),
		body:        newR3CountingBody("during-drain"),
	}
}

func (t *r3MidDrainTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		_, _ = io.ReadAll(request.Body)
		t.postOnce.Do(func() { close(t.postStarted) })
		<-t.postRelease
		return r3OK(io.NopCloser(strings.NewReader(""))), nil
	}
	t.getOnce.Do(func() { close(t.getEntered) })
	<-t.getRespond
	return r3OK(t.body), nil
}

// TestR3PacketUpDrainKeepsDownloadReadableUntilFinishClose extends the
// verifier's F1/F2 probes: the body bound mid-drain must actually deliver its
// bytes to a pending Read while the accepted tail POST is still in flight,
// then be closed exactly once by finishClose with no breaker failure counted.
func TestR3PacketUpDrainKeepsDownloadReadableUntilFinishClose(t *testing.T) {
	transport := newR3MidDrainTransport()
	client := r3ClientForMode(t, modePacketUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	pc := conn.(*packetConn)
	select {
	case <-transport.getEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("download RoundTrip never entered")
	}
	if _, err := conn.Write([]byte("tail")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	select {
	case <-transport.postStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("tail upload POST never started")
	}

	closeReturned := make(chan error, 1)
	go func() { closeReturned <- conn.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	draining := false
	for time.Now().Before(deadline) {
		pc.uplink.access.Lock()
		draining = pc.uplink.closed
		pc.uplink.access.Unlock()
		if draining {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !draining {
		t.Fatal("Close never put the packet-up uplink into its drain state")
	}

	// Bind the GET response while the accepted POST is still blocked in the
	// drain. setupReader closes `created`; the body must remain readable.
	close(transport.getRespond)
	select {
	case <-pc.created:
	case <-time.After(2 * time.Second):
		t.Fatal("download body did not bind during the drain")
	}
	buffer := make([]byte, 64)
	n, readErr := conn.Read(buffer)
	if readErr != nil || string(buffer[:n]) != "during-drain" {
		t.Fatalf("Read during accepted-upload drain = (%d, %q, %v), want the body bytes with nil error", n, buffer[:n], readErr)
	}
	if got := transport.body.closes.Load(); got != 0 {
		t.Fatalf("download body closed %d time(s) while Close was still draining the accepted upload, want 0", got)
	}

	close(transport.postRelease)
	select {
	case err := <-closeReturned:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not return after the drain was released")
	}
	if got := transport.body.closes.Load(); got != 1 {
		t.Fatalf("download body Close count after the drain = %d, want exactly 1", got)
	}
	if got := r3PoolUsage(client.xmux); got != 0 {
		t.Fatalf("openUsage after Close = %d, want 0", got)
	}
	if got := r3PoolFails(client.xmux); got != 0 {
		t.Fatalf("local Close during the drain was charged as remote failure: consecFails=%d", got)
	}
	// Repeated Close stays idempotent and does not count a failure either.
	_ = conn.Close()
	if got := transport.body.closes.Load(); got != 1 {
		t.Fatalf("repeated Close changed the body Close count to %d, want 1", got)
	}
	if got := r3PoolFails(client.xmux); got != 0 {
		t.Fatalf("repeated Close charged remote failure: consecFails=%d", got)
	}
	_ = client.Close()
}

func r3PoolFails(manager *xmuxManager) int32 {
	manager.access.Lock()
	defer manager.access.Unlock()
	total := int32(0)
	for _, client := range manager.clients {
		total += client.consecFails.Load()
	}
	for _, client := range manager.detached {
		total += client.consecFails.Load()
	}
	return total
}

// TestR3DialAbortLateBodyClosedOnce is the deterministic F3 probe: the dial
// context aborts while the download RoundTrip is still in flight; the later
// 200 body must be closed exactly once without any conn ever being returned.
func TestR3DialAbortLateBodyClosedOnce(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp} {
		t.Run(mode, func(t *testing.T) {
			transport := &verifyAbortTransport{
				entered: make(chan struct{}),
				respond: make(chan struct{}),
				body:    newVerifyCountingBody("after-dial-abort"),
			}
			if mode == modeStreamUp {
				transport.otherBody = io.NopCloser(strings.NewReader(""))
			}
			client := verifyClient(t, mode, transport)
			ctx, cancel := context.WithCancel(context.Background())
			result := make(chan error, 1)
			go func() {
				conn, err := client.DialContext(ctx)
				if err != nil {
					result <- err
					return
				}
				_ = conn.Close()
				result <- nil
			}()
			select {
			case <-transport.entered:
			case <-time.After(2 * time.Second):
				t.Fatal("download RoundTrip never entered")
			}
			cancel()
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("dial unexpectedly succeeded after cancellation before any response")
				}
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("dial error = %v, want context.Canceled", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("dial did not return the context error")
			}
			close(transport.respond)
			select {
			case <-transport.body.closed:
			case <-time.After(2 * time.Second):
				t.Fatalf("aborted dial leaked the late response body: Close=%d openUsage=%d", transport.body.closes.Load(), r3PoolUsage(client.xmux))
			}
			if got := transport.body.closes.Load(); got != 1 {
				t.Fatalf("late body after dial abort Close=%d, want exactly 1", got)
			}
			if got := r3PoolUsage(client.xmux); got != 0 {
				t.Fatalf("openUsage after aborted dial late body = %d, want 0", got)
			}
			if got := r3PoolFails(client.xmux); got != 0 {
				t.Fatalf("aborted dial counted a remote failure: consecFails=%d", got)
			}
			_ = client.Close()
		})
	}
}

// r3UploadAbortTransport fails the stream-up upload POST (transport error or
// non-200 refusal) before the download GET answers; the download body is then
// released after DialContext has already returned its error.
type r3UploadAbortTransport struct {
	uploadStatus int
	uploadErr    error
	getEntered   chan struct{}
	getRespond   chan struct{}
	body         *r3CountingBody
	getOnce      sync.Once
}

func (t *r3UploadAbortTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		if t.uploadErr != nil {
			return nil, t.uploadErr
		}
		return &http.Response{
			StatusCode: t.uploadStatus,
			Status:     http.StatusText(t.uploadStatus),
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}
	t.getOnce.Do(func() { close(t.getEntered) })
	<-t.getRespond
	return r3OK(t.body), nil
}

// TestR3DialAbortLateBodyAfterUploadFailureOrRefusal covers the other two
// stream-up abortRaise triggers: the upload POST fails or is refused before
// the raise, then the download GET still returns a 200 body afterwards.
func TestR3DialAbortLateBodyAfterUploadFailureOrRefusal(t *testing.T) {
	for _, test := range []struct {
		name         string
		uploadErr    error
		uploadStatus int
	}{
		{name: "upload-transport-error", uploadErr: errors.New("upload POST failed")},
		{name: "upload-status-refused", uploadStatus: http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			transport := &r3UploadAbortTransport{
				uploadErr:    test.uploadErr,
				uploadStatus: test.uploadStatus,
				getEntered:   make(chan struct{}),
				getRespond:   make(chan struct{}),
				body:         newR3CountingBody("after-upload-abort"),
			}
			client := r3ClientForMode(t, modeStreamUp, transport)
			if _, err := client.DialContext(context.Background()); err == nil {
				t.Fatal("DialContext unexpectedly succeeded after the upload POST failed")
			}
			select {
			case <-transport.getEntered:
			case <-time.After(2 * time.Second):
				t.Fatal("download RoundTrip never entered")
			}
			close(transport.getRespond)
			if !transport.body.waitClosed(2 * time.Second) {
				t.Fatalf("late download body after upload abort was not closed: Close=%d openUsage=%d", transport.body.closes.Load(), r3PoolUsage(client.xmux))
			}
			if got := transport.body.closes.Load(); got != 1 {
				t.Fatalf("late download body after upload abort Close=%d, want exactly 1", got)
			}
			if got := r3PoolUsage(client.xmux); got != 0 {
				t.Fatalf("openUsage after upload abort late body = %d, want 0", got)
			}
			_ = client.Close()
		})
	}
}

// TestR3StreamUpUploadFailureLateBodyBreakerCount is the deterministic F4
// regression: the stream-up dial succeeds on upload-body adoption, then the
// upload POST fails with a transport error (the one genuine failure), and a
// Read is already blocked when the download body binds late. uploadFailed must
// record localClosed BEFORE the teardown mark: closing the late body must not
// add a second breaker failure, and the Read error must map to net.ErrClosed.
func TestR3StreamUpUploadFailureLateBodyBreakerCount(t *testing.T) {
	transport := &verifyPostFailTransport{
		getEntered: make(chan struct{}),
		getRespond: make(chan struct{}),
		uploadFail: make(chan struct{}),
		body:       newVerifyCountingBody("late-after-upload-error"),
	}
	client := verifyClient(t, modeStreamUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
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
	deadline := time.Now().Add(2 * time.Second)
	failsBeforeBody := int32(0)
	for time.Now().Before(deadline) {
		failsBeforeBody = r3PoolFails(client.xmux)
		if failsBeforeBody > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if failsBeforeBody != 1 {
		t.Fatalf("after upload transport error: pooled consecFails=%d, want exactly 1 from the failed POST", failsBeforeBody)
	}

	close(transport.getRespond)
	var result readResult
	select {
	case result = <-reads:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Read did not wake after the late download body bound")
	}
	failsAfter := r3PoolFails(client.xmux)
	closes := transport.body.closes.Load()
	if failsAfter != 1 {
		t.Fatalf("late-body close after uploadFailed charged another failure: consecFails=%d (before=%d), Read=(%d,%v), want 1", failsAfter, failsBeforeBody, result.n, result.err)
	}
	if closes != 1 {
		t.Fatalf("late download body Close count after uploadFailed = %d, want exactly 1", closes)
	}
	if !errors.Is(result.err, net.ErrClosed) {
		t.Fatalf("Read after local upload-failure teardown = (%d, %v), want net.ErrClosed", result.n, result.err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close after upload failure: %v", err)
	}
	if usage := r3PoolUsage(client.xmux); usage != 0 {
		t.Fatalf("openUsage after Close following upload failure = %d, want 0", usage)
	}
	_ = client.Close()
}

// TestR3StreamUpUploadFailureAfterBodyBoundClosesReaderOnce is the F5
// regression from the Codex formal review probe: the download body binds
// BEFORE uploadFailed, so setupReader's teardown check has already run.
// uploadFailed itself must close the bound reader (readerClose sync.Once), and
// the blocked Read must wake with net.ErrClosed without adding a breaker
// failure beyond the genuine upload transport error.
func TestR3StreamUpUploadFailureAfterBodyBoundClosesReaderOnce(t *testing.T) {
	body := &reviewBoundBody{verifyCountingBody: newVerifyCountingBody(""), entered: make(chan struct{})}
	transport := &reviewBoundTransport{down: body, fail: make(chan struct{}), canceled: make(chan struct{})}
	client := verifyClient(t, modeStreamUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	reads := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		reads <- err
	}()
	select {
	case <-body.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("read not started on the bound download body")
	}

	close(transport.fail)
	select {
	case <-transport.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("upload failure never canceled the request context")
	}
	var readErr error
	select {
	case readErr = <-reads:
	case <-time.After(2 * time.Second):
		t.Fatalf("after upload error and cancellation: blocked Read, body closes=%d, failures=%d", body.closes.Load(), r3PoolFails(client.xmux))
	}
	if !errors.Is(readErr, net.ErrClosed) {
		t.Fatalf("Read after bound-body upload failure = %v, want net.ErrClosed", readErr)
	}
	if got := body.closes.Load(); got != 1 {
		t.Fatalf("bound download body Close count after upload failure = %d, want exactly 1", got)
	}
	if got := r3PoolFails(client.xmux); got != 1 {
		t.Fatalf("consecFails after bound-body upload failure = %d, want 1 (only the genuine upload transport failure)", got)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := body.closes.Load(); got != 1 {
		t.Fatalf("repeated teardown after Close changed body Close count to %d, want 1", got)
	}
	if got := r3PoolUsage(client.xmux); got != 0 {
		t.Fatalf("openUsage after Close = %d, want 0", got)
	}
	_ = client.Close()
}
