package v2rayxhttp

// R3 R2-08 / DBG-R2-08: an ordinary Close must own a download response body
// that is bound after the Close. The read deadline path already did this; the
// ordinary teardown path did not. These tests drive the real streamed conn
// types (stream-one, stream-up, packet-up) and the production DialContext.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/runtimecoord"

	M "github.com/sagernet/sing/common/metadata"
)

// r3CountingBody is a late download body whose Close count is the assertion.
type r3CountingBody struct {
	data   string
	access sync.Mutex
	off    int
	closes atomic.Int32
	closed chan struct{}
	once   sync.Once
}

func newR3CountingBody(data string) *r3CountingBody {
	return &r3CountingBody{data: data, closed: make(chan struct{})}
}

func (b *r3CountingBody) Read(p []byte) (int, error) {
	if b.closes.Load() > 0 {
		return 0, io.ErrClosedPipe
	}
	b.access.Lock()
	defer b.access.Unlock()
	if b.off >= len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.off:])
	b.off += n
	return n, nil
}

func (b *r3CountingBody) Close() error {
	b.closes.Add(1)
	b.once.Do(func() { close(b.closed) })
	return nil
}

// waitClosed reports whether the body was closed within budget, without
// failing the test from a helper goroutine.
func (b *r3CountingBody) waitClosed(budget time.Duration) bool {
	select {
	case <-b.closed:
		return true
	case <-time.After(budget):
		return false
	}
}

// TestR3LateBodyAfterNormalCloseAllModes is the R2-08 original counterexample
// adapted to the current fork: normal Close first, response body later. Every
// mode must close the late body exactly once, return the xmux usage, not count
// the local teardown as a remote failure, and keep repeated Close idempotent.
func TestR3LateBodyAfterNormalCloseAllModes(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			manager, xc, release, packetClient := round26DeadlineFixture(t)
			conn := round26NewDeadlineConn(t, mode, manager, release, packetClient)

			if err := conn.close(); err != nil {
				t.Fatalf("Close before the body arrived: %v", err)
			}
			if got := xc.getOpenUsage(); got != 0 {
				t.Fatalf("openUsage after Close = %d, want 0", got)
			}
			if got := xc.consecFails.Load(); got != 0 {
				t.Fatalf("local Close counted as remote failure: consecFails=%d", got)
			}

			body := newR3CountingBody("late")
			conn.setup(body)
			if got := body.closes.Load(); got != 1 {
				t.Fatalf("late body Close=%d, openUsage=%d, want 1 and 0", got, xc.getOpenUsage())
			}
			if got := xc.getOpenUsage(); got != 0 {
				t.Fatalf("openUsage after the late body was bound = %d, want 0", got)
			}
			if got := xc.consecFails.Load(); got != 0 {
				t.Fatalf("late binding counted as remote failure: consecFails=%d", got)
			}

			buffer := make([]byte, 8)
			if n, err := conn.read(buffer); err == nil {
				t.Fatalf("Read after Close = (%d, %v), want a terminal error", n, err)
			}

			// Repeated Close must neither re-close the body nor double-release the
			// pool slot (the second release would drive openUsage negative).
			if err := conn.close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if err := conn.close(); err != nil {
				t.Fatalf("third Close: %v", err)
			}
			if got := body.closes.Load(); got != 1 {
				t.Fatalf("repeated Close changed the body Close count to %d, want 1", got)
			}
			if got := xc.getOpenUsage(); got != 0 {
				t.Fatalf("repeated Close changed openUsage to %d, want 0", got)
			}

			manager.Close()
			if !xc.isReleased() {
				t.Fatal("pooled connection was not released after the pool closed")
			}
			if got := manager.released.Load(); got != 1 {
				t.Fatalf("pooled connection released %d time(s), want exactly 1", got)
			}
			if got := body.closes.Load(); got != 1 {
				t.Fatalf("pool close changed the body Close count to %d, want 1", got)
			}
		})
	}
}

// TestR3LateBodyCloseAndBindingInterleave forces the two legal orders — body
// bound before Close, and Close before body bound — and the simultaneous race
// between them. Whichever side wins, the body is closed exactly once and the
// xmux usage ends at zero.
func TestR3LateBodyCloseAndBindingInterleave(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			for iteration := 0; iteration < 32; iteration++ {
				manager, xc, release, packetClient := round26DeadlineFixture(t)
				conn := round26NewDeadlineConn(t, mode, manager, release, packetClient)
				body := newR3CountingBody("late-race")
				start := make(chan struct{})
				var wait sync.WaitGroup
				wait.Add(2)
				go func() {
					defer wait.Done()
					<-start
					conn.setup(body)
				}()
				go func() {
					defer wait.Done()
					<-start
					_ = conn.close()
				}()
				close(start)
				wait.Wait()

				if got := body.closes.Load(); got != 1 {
					t.Fatalf("iteration %d: body Close count = %d, openUsage = %d, want 1 and 0", iteration, got, xc.getOpenUsage())
				}
				if got := xc.getOpenUsage(); got != 0 {
					t.Fatalf("iteration %d: openUsage = %d, want 0", iteration, got)
				}
				if got := xc.consecFails.Load(); got != 0 {
					t.Fatalf("iteration %d: local teardown counted as remote failure (%d)", iteration, got)
				}
				_ = conn.close()
				manager.Close()
				if got := body.closes.Load(); got != 1 {
					t.Fatalf("iteration %d: repeated Close changed the body Close count to %d", iteration, got)
				}
			}
		})
	}
}

// r3ModeTransport is a scripted HTTP peer for the production DialContext. It
// adopts upload bodies so stream-one/stream-up raise; every download response
// is withheld until the test releases it, so Close can be issued before the
// response body exists.
type r3ModeTransport struct {
	mode       string
	release    chan struct{}
	downloaded chan struct{}
	once       sync.Once
	body       *r3CountingBody
}

func newR3ModeTransport(mode string) *r3ModeTransport {
	return &r3ModeTransport{
		mode:       mode,
		release:    make(chan struct{}),
		downloaded: make(chan struct{}),
		body:       newR3CountingBody("late-http-body"),
	}
}

func r3OK(body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: make(http.Header), Body: body}
}

func (t *r3ModeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	hasBody := request.Body != nil && request.Body != http.NoBody
	if t.mode == modeStreamUp && hasBody {
		// The stream-up upload POST is accepted: its own 200 body carries no
		// protocol bytes and is drained by production.
		go func() { _, _ = io.Copy(io.Discard, request.Body) }()
		return r3OK(io.NopCloser(strings.NewReader(""))), nil
	}
	if hasBody {
		go func() { _, _ = io.Copy(io.Discard, request.Body) }()
	}
	t.once.Do(func() { close(t.downloaded) })
	<-t.release
	return r3OK(t.body), nil
}

func r3ClientForMode(t *testing.T, mode string, transport http.RoundTripper) *Client {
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

// r3PoolUsage sums the live-stream counters over every pooled and detached
// client under the pool lock, in the same order stats() uses.
func r3PoolUsage(manager *xmuxManager) int {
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

// TestR3DialCloseBeforeLateResponseBody covers the whole production path: a
// DialContext raises, the caller closes the conn, then the peer answers with
// the download response. All three modes must close that late body once and
// return every bit of pool accounting to zero.
func TestR3DialCloseBeforeLateResponseBody(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			transport := newR3ModeTransport(mode)
			client := r3ClientForMode(t, mode, transport)

			conn, err := client.DialContext(context.Background())
			if err != nil {
				t.Fatalf("DialContext: %v", err)
			}
			select {
			case <-transport.downloaded:
			case <-time.After(2 * time.Second):
				t.Fatal("download RoundTrip was never entered")
			}
			_ = conn.Close()
			if got := r3PoolUsage(client.xmux); got != 0 {
				t.Fatalf("openUsage after Close = %d, want 0", got)
			}

			close(transport.release)
			if !transport.body.waitClosed(2 * time.Second) {
				t.Fatalf("late response body was not closed after Close; body Close count=%d", transport.body.closes.Load())
			}
			// Give a duplicate close a chance to show up before asserting once.
			time.Sleep(10 * time.Millisecond)
			if got := transport.body.closes.Load(); got != 1 {
				t.Fatalf("late response body Close count = %d, want exactly 1", got)
			}
			if got := r3PoolUsage(client.xmux); got != 0 {
				t.Fatalf("openUsage after the late body = %d, want 0", got)
			}
			stats := client.xmux.stats()
			if stats.Active != 0 || stats.Opened != 1 {
				t.Fatalf("pool stats after late body = %+v, want Active=0 Opened=1", stats)
			}
			_ = conn.Close()
			if err := client.Close(); err != nil {
				t.Fatalf("client.Close: %v", err)
			}
			if got := transport.body.closes.Load(); got != 1 {
				t.Fatalf("client Close changed body Close count to %d, want 1", got)
			}
			if got := client.xmux.released.Load(); got != 1 {
				t.Fatalf("pool released %d connection(s), want exactly 1", got)
			}
		})
	}
}

// TestR3DialOldGenerationLateBodyClosedOnce pins the old-generation rule next
// to the ordinary Close: the dial belongs to the network generation that ended
// before the response was published. The stale body is closed once, the dial's
// slot is returned once, and the late Close intent does not close it again.
func TestR3DialOldGenerationLateBodyClosedOnce(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			transport := newR3ModeTransport(mode)
			client := r3ClientForMode(t, mode, transport)
			coordinator := runtimecoord.New()
			t.Cleanup(func() { _ = coordinator.Close() })
			client.coordinator = coordinator
			client.registration, client.removeRegistration = generationRegistration(coordinator, "v2rayxhttp/r3-old-generation-test")

			conn, err := client.DialContext(context.Background())
			if err != nil {
				t.Fatalf("DialContext: %v", err)
			}
			select {
			case <-transport.downloaded:
			case <-time.After(2 * time.Second):
				t.Fatal("download RoundTrip was never entered")
			}
			_ = conn.Close()
			// The network moved while the response was in flight: this reader is
			// the old generation now.
			coordinator.Advance(1)
			close(transport.release)
			if !transport.body.waitClosed(2 * time.Second) {
				t.Fatalf("old-generation late body was not closed; body Close count=%d", transport.body.closes.Load())
			}
			time.Sleep(10 * time.Millisecond)
			if got := transport.body.closes.Load(); got != 1 {
				t.Fatalf("old-generation late body Close count = %d, want exactly 1", got)
			}
			if got := r3PoolUsage(client.xmux); got != 0 {
				t.Fatalf("openUsage after old-generation late body = %d, want 0", got)
			}
			_ = conn.Close()
			_ = client.Close()
			if got := transport.body.closes.Load(); got != 1 {
				t.Fatalf("client Close changed old-generation body Close count to %d, want 1", got)
			}
			if got := client.xmux.released.Load(); got != 1 {
				t.Fatalf("pool released %d connection(s), want exactly 1", got)
			}
		})
	}
}

// TestR3PacketUpCloseStillDrainsAcceptedUpload: the ordinary-Close late-body
// fix must not short-circuit the packet-up upload drain. A payload accepted by
// Write before Close reaches the wire, and only then does teardown finish.
func TestR3PacketUpCloseStillDrainsAcceptedUpload(t *testing.T) {
	transport := &r3PacketDrainTransport{
		release:    make(chan struct{}),
		downloaded: make(chan struct{}),
		posted:     make(chan string, 1),
		body:       newR3CountingBody("late-after-drain"),
	}
	client := r3ClientForMode(t, modePacketUp, transport)

	connValue, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	select {
	case <-transport.downloaded:
	case <-time.After(2 * time.Second):
		t.Fatal("download RoundTrip was never entered")
	}
	if _, err := connValue.Write([]byte("tail")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := connValue.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case got := <-transport.posted:
		if got != "tail" {
			t.Fatalf("upload drained %q, want %q", got, "tail")
		}
	default:
		t.Fatal("Close returned before the accepted upload tail was posted")
	}
	close(transport.release)
	if !transport.body.waitClosed(2 * time.Second) {
		t.Fatalf("late download body after drained Close was not closed; count=%d", transport.body.closes.Load())
	}
	if got := transport.body.closes.Load(); got != 1 {
		t.Fatalf("late body Close count = %d, want exactly 1", got)
	}
	if got := r3PoolUsage(client.xmux); got != 0 {
		t.Fatalf("openUsage after drained Close = %d, want 0", got)
	}
	_ = client.Close()
}

// r3PacketDrainTransport accepts the GET download and upload POSTs. The GET
// response is withheld until release; a POST reports its body through posted.
type r3PacketDrainTransport struct {
	release      chan struct{}
	downloaded   chan struct{}
	downloadOnce sync.Once
	posted       chan string
	body         *r3CountingBody
}

func (t *r3PacketDrainTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		payload, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		t.posted <- string(payload)
		return r3OK(io.NopCloser(strings.NewReader(""))), nil
	}
	t.downloadOnce.Do(func() {
		close(t.downloaded)
	})
	<-t.release
	return r3OK(t.body), nil
}
