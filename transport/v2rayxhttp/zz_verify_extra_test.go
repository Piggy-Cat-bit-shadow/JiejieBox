package v2rayxhttp

// Independent verification probes for R3-B01, adapted verbatim from the
// r3-xhttp-verify scratch probe after the frozen 98057d12 FAIL. Kept in the
// candidate as the F1/F2/F3 regression: they are red on 98057d12 and must be
// green on the reworked candidate.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

type verifyCountingBody struct {
	data   string
	mu     sync.Mutex
	off    int
	closes atomic.Int32
	closed chan struct{}
	once   sync.Once
}

func newVerifyCountingBody(data string) *verifyCountingBody {
	return &verifyCountingBody{data: data, closed: make(chan struct{})}
}

func (b *verifyCountingBody) Read(p []byte) (int, error) {
	if b.closes.Load() > 0 {
		return 0, io.ErrClosedPipe
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.off >= len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.off:])
	b.off += n
	return n, nil
}

func (b *verifyCountingBody) Close() error {
	b.closes.Add(1)
	b.once.Do(func() { close(b.closed) })
	return nil
}

func verifyClient(t *testing.T, mode string, transport http.RoundTripper) *Client {
	t.Helper()
	meta, err := normalizeMeta(metaOptions{ScMinPostsIntervalMs: "0"}, mode)
	if err != nil {
		t.Fatalf("normalizeMeta: %v", err)
	}
	return &Client{
		ctx:        context.Background(),
		scheme:     "https",
		host:       "example.com",
		serverAddr: M.ParseSocksaddr("example.com:443"),
		path:       "/xhttp",
		mode:       mode,
		meta:       meta,
		xmux:       singleTransportXmux(transport),
	}
}

func verifyOK(body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: make(http.Header), Body: body}
}

// verifyDrainTransport withholds the download response until getRespond is
// closed, and keeps a POST in flight until postRelease is closed.
type verifyDrainTransport struct {
	getEntered  chan struct{}
	getRespond  chan struct{}
	postStarted chan struct{}
	postRelease chan struct{}
	body        *verifyCountingBody
	getOnce     sync.Once
	postOnce    sync.Once
}

func (t *verifyDrainTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		_, _ = io.ReadAll(request.Body)
		t.postOnce.Do(func() { close(t.postStarted) })
		<-t.postRelease
		return verifyOK(io.NopCloser(strings.NewReader(""))), nil
	}
	t.getOnce.Do(func() { close(t.getEntered) })
	<-t.getRespond
	return verifyOK(t.body), nil
}

func verifyPoolUsage(manager *xmuxManager) int {
	manager.access.Lock()
	defer manager.access.Unlock()
	total := 0
	for _, client := range manager.clients {
		total += client.getOpenUsage()
	}
	for _, client := range manager.detached {
		total += client.getOpenUsage()
	}
	return total
}

func verifyPoolFails(manager *xmuxManager) int32 {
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

// TestVerifyPacketUpDownloadKeepsOpenDuringCloseDrain checks the ordering the
// base design relies on: Close drains accepted uploads while the download GET
// stays open, and only then tears the body down. The candidate marks teardown
// at the very start of Close, so a body bound during the drain is closed at
// once. This test is expected to PASS on base and FAIL on the candidate.
func TestVerifyPacketUpDownloadKeepsOpenDuringCloseDrain(t *testing.T) {
	transport := &verifyDrainTransport{
		getEntered:  make(chan struct{}),
		getRespond:  make(chan struct{}),
		postStarted: make(chan struct{}),
		postRelease: make(chan struct{}),
		body:        newVerifyCountingBody("late-during-drain"),
	}
	client := verifyClient(t, modePacketUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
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
	pc := conn.(*packetConn)
	drainWaiting := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pc.uplink.access.Lock()
		drainWaiting = pc.uplink.closed
		pc.uplink.access.Unlock()
		if drainWaiting {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !drainWaiting {
		t.Fatal("Close never put the uplink into its drain state")
	}

	// The download response now binds while the accepted tail POST is still in
	// flight (the drain is blocked until postRelease).
	close(transport.getRespond)
	closedDuringDrain := false
	select {
	case <-transport.body.closed:
		closedDuringDrain = true
	case <-time.After(250 * time.Millisecond):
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
	if closedDuringDrain {
		t.Fatalf("download body was closed while the accepted upload drain was still in flight; body closes=%d", transport.body.closes.Load())
	}
	if got := transport.body.closes.Load(); got != 1 {
		t.Fatalf("download body closes after drain = %d, want 1", got)
	}
	if got := verifyPoolUsage(client.xmux); got != 0 {
		t.Fatalf("openUsage after Close = %d, want 0", got)
	}
	_ = client.Close()
}

// TestVerifyPacketUpMidDrainBindCountsLocalCloseAsFailure starts a blocked Read
// before Close; when the download body binds during the drain on the candidate
// it is closed while breaker.localClosed is still false, so the woken Read is
// recorded as a remote failure of the pooled connection.
func TestVerifyPacketUpMidDrainBindCountsLocalCloseAsFailure(t *testing.T) {
	transport := &verifyDrainTransport{
		getEntered:  make(chan struct{}),
		getRespond:  make(chan struct{}),
		postStarted: make(chan struct{}),
		postRelease: make(chan struct{}),
		body:        newVerifyCountingBody("late-during-drain"),
	}
	client := verifyClient(t, modePacketUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	select {
	case <-transport.getEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("download RoundTrip never entered")
	}
	readResult := make(chan error, 1)
	go func() {
		buf := make([]byte, 16)
		_, err := conn.Read(buf)
		readResult <- err
	}()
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
	<-time.After(50 * time.Millisecond)

	close(transport.getRespond)
	var readErr error
	select {
	case readErr = <-readResult:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Read did not wake after the download body bound during Close drain")
	}
	fails := verifyPoolFails(client.xmux)
	close(transport.postRelease)
	select {
	case <-closeReturned:
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not return")
	}
	if fails != 0 {
		t.Fatalf("mid-drain bind: Read err=%v, pooled consecFails=%d; want 0 (local teardown must not be a remote failure)", readErr, fails)
	}
	_ = client.Close()
}

// verifyAbortTransport never reads the request body; it blocks until respond.
type verifyAbortTransport struct {
	entered   chan struct{}
	respond   chan struct{}
	body      *verifyCountingBody
	otherBody io.ReadCloser // response body for POST when set (stream-up upload reply)
	once      sync.Once
}

func (t *verifyAbortTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	t.once.Do(func() { close(t.entered) })
	<-t.respond
	if request.Method == http.MethodPost && t.otherBody != nil {
		return verifyOK(t.otherBody), nil
	}
	return verifyOK(t.body), nil
}

// TestVerifyDialAbortLateBodyLeak: DialContext fails on its context while the
// download RoundTrip is still in flight; a response body that arrives AFTER
// that abort is bound by setupReader but the abort path never marks teardown,
// so the body is never closed. Expected to fail on both base and candidate.
func TestVerifyDialAbortLateBodyLeak(t *testing.T) {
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
			type result struct {
				conn interface{ Close() error }
				err  error
			}
			resultCh := make(chan error, 1)
			go func() {
				conn, err := client.DialContext(ctx)
				if err != nil {
					resultCh <- err
					return
				}
				_ = conn.Close()
				resultCh <- nil
			}()
			select {
			case <-transport.entered:
			case <-time.After(2 * time.Second):
				t.Fatal("download RoundTrip never entered")
			}
			cancel()
			select {
			case err := <-resultCh:
				if err == nil {
					t.Fatal("dial unexpectedly succeeded after cancellation before any response")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("dial did not return the context error")
			}
			// The response arrives after the dial has already aborted.
			close(transport.respond)
			time.Sleep(250 * time.Millisecond)
			closes := transport.body.closes.Load()
			usage := verifyPoolUsage(client.xmux)
			_ = client.Close()
			if closes != 1 {
				t.Fatalf("late body after dial abort: Close=%d openUsage=%d, want Close=1 and usage=0 (leaked body)", closes, usage)
			}
		})
	}
}

// TestVerifyDialErrorAfterHandoutReleasesSlot: every DialContext error path
// after the handout must return the slot the counted getContext reserved.
func TestVerifyDialErrorAfterHandoutReleasesSlot(t *testing.T) {
	t.Run("unknown-mode", func(t *testing.T) {
		transport := &verifyAbortTransport{entered: make(chan struct{}), respond: make(chan struct{}), body: newVerifyCountingBody("x")}
		client := verifyClient(t, modeStreamOne, transport)
		client.mode = "bogus-verify-mode"
		if _, err := client.DialContext(context.Background()); err == nil {
			t.Fatal("unknown mode dial unexpectedly succeeded")
		}
		if got := verifyPoolUsage(client.xmux); got != 0 {
			t.Fatalf("unknown-mode slot leak: openUsage=%d, want 0", got)
		}
		_ = client.Close()
	})
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run("cancelled-"+mode, func(t *testing.T) {
			transport := &verifyAbortTransport{entered: make(chan struct{}), respond: make(chan struct{}), body: newVerifyCountingBody("x")}
			client := verifyClient(t, mode, transport)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := client.DialContext(ctx); err == nil {
				t.Fatal("cancelled dial unexpectedly succeeded")
			}
			if got := verifyPoolUsage(client.xmux); got != 0 {
				t.Fatalf("cancelled dial slot leak: openUsage=%d, want 0", got)
			}
			_ = client.Close()
		})
	}
}

// TestVerifyXMUXHandoutRetireStress: concurrent counted handouts, releases,
// reuse boundaries and idle trims must never let a pooled connection's
// openUsage exceed the configured limit, drive it negative, or leak a slot.
func TestVerifyXMUXHandoutRetireStress(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{2, 2}, maxConnections: intRange{3, 3}})
	stop := make(chan struct{})
	var violations atomic.Int32
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		for {
			select {
			case <-stop:
				return
			default:
			}
			manager.access.Lock()
			for _, client := range manager.clients {
				u := client.getOpenUsage()
				if u < 0 || u > 2 {
					violations.Add(1)
				}
			}
			for _, client := range manager.detached {
				u := client.getOpenUsage()
				if u < 0 || u > 2 {
					violations.Add(1)
				}
			}
			manager.access.Unlock()
			time.Sleep(100 * time.Microsecond)
		}
	}()
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				client, wait := manager.get()
				if client == nil {
					if wait != 0 {
						time.Sleep(wait)
					}
					continue
				}
				release := newXmuxRelease(client)
				release.release()
				release.release() // idempotent duplicate release of the SAME handle
			}
		}(worker)
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 150; i++ {
			manager.RetireSuspect()
			time.Sleep(150 * time.Microsecond)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 150; i++ {
			manager.CloseIdleConnections()
			time.Sleep(170 * time.Microsecond)
		}
	}()
	wg.Wait()
	close(stop)
	<-monitorDone
	if got := violations.Load(); got != 0 {
		t.Fatalf("openUsage outside [0,max_concurrency=2] observed %d times", got)
	}
	if got := verifyPoolUsage(manager); got != 0 {
		t.Fatalf("openUsage after every handout was released = %d, want 0", got)
	}
	manager.Close()
	opened := len(conns())
	if manager.opened.Load() != uint64(opened) {
		t.Fatalf("opened counter=%d, want %d", manager.opened.Load(), opened)
	}
	if !allFakeXmuxConnsClosedOnce(conns()) {
		t.Fatal("some pooled connection was not closed exactly once")
	}
}

func allFakeXmuxConnsClosedOnce(conns []*fakeXmuxConn) bool {
	for _, conn := range conns {
		if conn.closes() != 1 {
			return false
		}
	}
	return true
}

// TestVerifyDialErrorAfterHandoutReleasesSlotWarm: a warm pooled client (the
// reusable branch of getContext, which cannot observe cancellation) must still
// release its counted slot when the mode refuses the cancelled dial.
func TestVerifyDialErrorAfterHandoutReleasesSlotWarm(t *testing.T) {
	for _, mode := range []string{modePacketUp} {
		transport := &verifyAbortTransport{entered: make(chan struct{}), respond: make(chan struct{}), body: newVerifyCountingBody("x")}
		client := verifyClient(t, mode, transport)
		// Warm the pool with a successful dial/close (download stays pending).
		conn, err := client.DialContext(context.Background())
		if err != nil {
			t.Fatalf("warm DialContext: %v", err)
		}
		_ = conn.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := client.DialContext(ctx); err == nil {
			t.Fatalf("%s cancelled warm dial unexpectedly succeeded", mode)
		}
		if got := verifyPoolUsage(client.xmux); got != 0 {
			t.Fatalf("%s cancelled warm dial slot leak: openUsage=%d, want 0", mode, got)
		}
		_ = client.Close()
	}
}
