package v2rayxhttp

import (
	"context"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

// TestRound26ReadDeadlineGenerationRejectsFiredTimerAfterReschedule covers the
// Stop race directly: time.Timer.Stop does not join a callback that already
// started. The old generation's expireGeneration must no-op after extend and
// after clear, and only the current generation may expire.
func TestRound26ReadDeadlineGenerationRejectsFiredTimerAfterReschedule(t *testing.T) {
	var fired atomic.Int32
	d := newReadDeadline(func() { fired.Add(1) })
	defer d.stop()
	if err := d.set(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	d.access.Lock()
	first := d.generation
	d.access.Unlock()

	// Extend/re-arm while the old timer callback is already runnable.
	if err := d.set(time.Now().Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	d.access.Lock()
	second := d.generation
	d.access.Unlock()
	d.expireGeneration(first) // late old callback
	if d.isExpired() {
		t.Fatal("late callback from the previous generation expired the replacement deadline")
	}
	if fired.Load() != 0 {
		t.Fatal("late callback ran onExpire after the deadline was replaced")
	}

	// Clear while the second timer is already firing.
	if err := d.set(time.Time{}); err != nil {
		t.Fatal(err)
	}
	d.expireGeneration(second)
	if d.isExpired() {
		t.Fatal("late callback expired a cleared deadline")
	}
	if fired.Load() != 0 {
		t.Fatal("onExpire ran after the deadline was cleared")
	}

	// The current generation still works.
	if err := d.set(time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if !d.isExpired() || fired.Load() != 1 {
		t.Fatalf("current deadline did not expire exactly once: expired=%v fired=%d", d.isExpired(), fired.Load())
	}
}

type round26CountingBody struct {
	data   string
	offset int
	closed atomic.Int32
}

func (b *round26CountingBody) Read(p []byte) (int, error) {
	if b.offset >= len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.offset:])
	b.offset += n
	return n, nil
}

func (b *round26CountingBody) Close() error {
	b.closed.Add(1)
	return nil
}

type round26DeadlineConn struct {
	name    string
	setup   func(io.ReadCloser)
	setPast func() error
	read    func([]byte) (int, error)
	close   func() error
}

func round26NewDeadlineConn(t *testing.T, mode string, client *xmuxManager, release *xmuxRelease, packetClient *Client) round26DeadlineConn {
	t.Helper()
	switch mode {
	case modeStreamOne:
		pr, pw := io.Pipe()
		c := newStreamConn(pr, pw, M.Socksaddr{}, release)
		return round26DeadlineConn{
			name:    mode,
			setup:   func(body io.ReadCloser) { c.setupReader(body, nil) },
			setPast: func() error { return c.SetReadDeadline(time.Now().Add(-time.Second)) },
			read:    c.Read,
			close:   c.Close,
		}
	case modeStreamUp:
		pr, pw := io.Pipe()
		c := newSplitConn(pr, pw, M.Socksaddr{}, release)
		return round26DeadlineConn{
			name:    mode,
			setup:   func(body io.ReadCloser) { c.setupReader(body, nil) },
			setPast: func() error { return c.SetReadDeadline(time.Now().Add(-time.Second)) },
			read:    c.Read,
			close:   c.Close,
		}
	case modePacketUp:
		c := newPacketConn(context.Background(), packetClient, "deadline-session", M.Socksaddr{}, release)
		return round26DeadlineConn{
			name:    mode,
			setup:   func(body io.ReadCloser) { c.setupReader(body, nil) },
			setPast: func() error { return c.SetReadDeadline(time.Now().Add(-time.Second)) },
			read:    c.Read,
			close:   c.Close,
		}
	default:
		t.Fatalf("unknown mode %q", mode)
		return round26DeadlineConn{}
	}
}

func round26DeadlineFixture(t *testing.T) (*xmuxManager, *xmuxClient, *xmuxRelease, *Client) {
	t.Helper()
	manager := newXmuxManager(xmuxConfig{}, func() xmuxConn {
		return &fixedXmuxConn{transport: &countingTransport{}}
	})
	xc, _ := manager.getUnreserved()
	if xc == nil || !xc.acquireUsage() {
		t.Fatal("could not acquire the fixture pooled client")
	}
	meta, err := normalizeMeta(metaOptions{ScMinPostsIntervalMs: "0"}, modePacketUp)
	if err != nil {
		t.Fatal(err)
	}
	client := &Client{
		ctx:        context.Background(),
		scheme:     "https",
		host:       "example.com",
		serverAddr: M.ParseSocksaddr("example.com:443"),
		path:       "/xhttp",
		mode:       modePacketUp,
		meta:       meta,
		xmux:       manager,
	}
	return manager, xc, newXmuxRelease(xc), client
}

// A body bound after the read deadline already expired belongs to the conn and
// must be closed exactly once at that binding edge, with the xmux usage
// reclaimed even if the caller never calls Close. This loop covers all three
// convoy types (stream-one, stream-up, packet-up).
func TestRound26LateBodyAfterExpiredDeadlineReleasesOnce(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			manager, xc, release, packetClient := round26DeadlineFixture(t)
			conn := round26NewDeadlineConn(t, mode, manager, release, packetClient)
			if err := conn.setPast(); err != nil {
				t.Fatal(err)
			}
			if got := xc.getOpenUsage(); got != 0 {
				t.Fatalf("deadline expiry left openUsage=%d before the body arrived, want 0", got)
			}
			body := &round26CountingBody{data: "late"}
			conn.setup(body)
			if got := body.closed.Load(); got != 1 {
				t.Fatalf("late body Close count = %d, want exactly 1 at binding", got)
			}
			if got := xc.getOpenUsage(); got != 0 {
				t.Fatalf("openUsage after late binding = %d, want 0", got)
			}
			if got := xc.consecFails.Load(); got != 0 {
				t.Fatalf("deadline teardown counted as remote failure: consecFails=%d", got)
			}
			buffer := make([]byte, 4)
			if n, err := conn.read(buffer); n != 0 || err != os.ErrDeadlineExceeded {
				t.Fatalf("Read = (%d, %v), want (0, os.ErrDeadlineExceeded)", n, err)
			}
			if err := conn.close(); err != nil {
				t.Fatalf("close: %v", err)
			}
			if got := body.closed.Load(); got != 1 {
				t.Fatalf("Close after late binding closed the body %d times, want 1", got)
			}
			if got := xc.getOpenUsage(); got != 0 {
				t.Fatalf("openUsage after final Close = %d, want 0", got)
			}
			manager.Close()
		})
	}
}

// Deterministic interleaving of normal body binding with expiry. Both
// operations may win their internal races in either order; whatever the order,
// the body is closed once, the xmux slot is released once, Read observes the
// timeout, and no local deadline teardown is counted as a remote failure.
func TestRound26DeadlineAndNormalBindingInterleaveCleanly(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			for iteration := 0; iteration < 24; iteration++ {
				manager, xc, release, packetClient := round26DeadlineFixture(t)
				conn := round26NewDeadlineConn(t, mode, manager, release, packetClient)
				body := &round26CountingBody{data: "late-normal-race"}
				var wait sync.WaitGroup
				wait.Add(2)
				go func() {
					defer wait.Done()
					conn.setup(body)
				}()
				go func() {
					defer wait.Done()
					_ = conn.setPast()
				}()
				wait.Wait()
				if got := body.closed.Load(); got != 1 {
					t.Fatalf("iteration %d: body Close count = %d, want 1", iteration, got)
				}
				if got := xc.getOpenUsage(); got != 0 {
					t.Fatalf("iteration %d: openUsage = %d, want 0", iteration, got)
				}
				if got := xc.consecFails.Load(); got != 0 {
					t.Fatalf("iteration %d: deadline teardown counted as remote failure (%d)", iteration, got)
				}
				buffer := make([]byte, 4)
				if n, err := conn.read(buffer); n != 0 || err != os.ErrDeadlineExceeded {
					t.Fatalf("iteration %d: Read = (%d, %v), want deadline exceeded", iteration, n, err)
				}
				_ = conn.close()
				_ = conn.close()
				if got := body.closed.Load(); got != 1 {
					t.Fatalf("iteration %d: repeated Close changed body Close count to %d", iteration, got)
				}
				if got := xc.getOpenUsage(); got != 0 {
					t.Fatalf("iteration %d: repeated Close changed openUsage to %d", iteration, got)
				}
				manager.Close()
			}
		})
	}
}

// A live, extended deadline must survive an old timer callback; otherwise the
// next response is admitted against an expired flag that belongs to no current
// deadline. This drives it through a real streamConn rather than the raw
// readDeadline only.
func TestRound26ReadDeadlineExtensionOnLiveConnSurvivesOldGeneration(t *testing.T) {
	manager, xc, release, _ := round26DeadlineFixture(t)
	pr, pw := io.Pipe()
	stream := newStreamConn(pr, pw, M.Socksaddr{}, release)
	if err := stream.SetReadDeadline(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	stream.readDeadline.access.Lock()
	old := stream.readDeadline.generation
	stream.readDeadline.access.Unlock()
	if err := stream.SetReadDeadline(time.Now().Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	stream.readDeadline.expireGeneration(old)
	if stream.readDeadline.isExpired() {
		t.Fatal("old timer generation expired the extended live conn")
	}
	body := &round26CountingBody{data: "ok"}
	stream.setupReader(body, nil)
	buffer := make([]byte, 2)
	if n, err := stream.Read(buffer); err != nil || string(buffer[:n]) != "ok" {
		t.Fatalf("Read after old generation = %q, %v; want ok", buffer[:n], err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	_ = stream.Close()
	if got := body.closed.Load(); got != 1 {
		t.Fatalf("body Close count = %d, want 1", got)
	}
	if got := xc.getOpenUsage(); got != 0 {
		t.Fatalf("openUsage = %d, want 0", got)
	}
	manager.Close()
}
