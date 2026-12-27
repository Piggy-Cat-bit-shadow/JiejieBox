package v2rayxhttp

import (
	"context"
	"errors"
	"fmt"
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

type round26Call struct {
	index  int
	method string
	path   string
	body   string
}

type round26ScriptTransport struct {
	mu        sync.Mutex
	index     int
	calls     []round26Call
	onRequest func(index int, request *http.Request, body []byte) (*http.Response, error)
}

func (t *round26ScriptTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
		_ = request.Body.Close()
	}
	t.mu.Lock()
	t.calls = append(t.calls, round26Call{
		index: t.index, method: request.Method, path: request.URL.RequestURI(), body: string(body),
	})
	t.mu.Unlock()
	if t.onRequest != nil {
		return t.onRequest(t.index, request, body)
	}
	return round26OKResponse(""), nil
}

func (t *round26ScriptTransport) snapshot() []round26Call {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]round26Call(nil), t.calls...)
}

func round26OKResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

type round26ScriptFactory struct {
	mu         sync.Mutex
	transports []*round26ScriptTransport
	handler    func(index int, request *http.Request, body []byte) (*http.Response, error)
}

func (f *round26ScriptFactory) newConn() xmuxConn {
	f.mu.Lock()
	defer f.mu.Unlock()
	index := len(f.transports)
	transport := &round26ScriptTransport{index: index, onRequest: f.handler}
	f.transports = append(f.transports, transport)
	return &fixedXmuxConn{transport: transport}
}

func (f *round26ScriptFactory) snapshot() []*round26ScriptTransport {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*round26ScriptTransport(nil), f.transports...)
}

func (f *round26ScriptFactory) calls() []round26Call {
	var result []round26Call
	for _, transport := range f.snapshot() {
		result = append(result, transport.snapshot()...)
	}
	return result
}

func round26Wait(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(writeFreeBudget)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func round26DialPacket(t *testing.T, config xmuxConfig, factory *round26ScriptFactory, session string) (*Client, *packetConn, *xmuxClient, *xmuxManager) {
	return round26DialPacketWithSetup(t, config, factory, session, nil)
}

// round26DialPacketWithSetup runs setup after the Client is fully constructed
// and BEFORE dialPacketUp starts its download goroutine. Tests that attach a
// runtimecoord coordinator or registration must use this hook: assigning those
// fields after the dial has started races with dialPacketUp.func1's
// currentGeneration read (the production NewClient initializes them first).
func round26DialPacketWithSetup(t *testing.T, config xmuxConfig, factory *round26ScriptFactory, session string, setup func(*Client)) (*Client, *packetConn, *xmuxClient, *xmuxManager) {
	t.Helper()
	meta, err := normalizeMeta(metaOptions{ScMinPostsIntervalMs: "0"}, modePacketUp)
	if err != nil {
		t.Fatal(err)
	}
	manager := newXmuxManager(config, factory.newConn)
	client := &Client{
		ctx:        context.Background(),
		scheme:     "https",
		host:       "example.com",
		serverAddr: M.ParseSocksaddr("example.com:443"),
		path:       "/xhttp",
		mode:       modePacketUp,
		headers:    make(http.Header),
		meta:       meta,
		xmux:       manager,
	}
	if setup != nil {
		setup(client)
	}
	first, _ := manager.getUnreserved()
	if first == nil || !first.acquireUsage() {
		t.Fatal("could not acquire the initial pooled client")
	}
	connValue, err := client.dialPacketUp(context.Background(), session, first, newXmuxRelease(first))
	if err != nil {
		t.Fatal(err)
	}
	conn := connValue.(*packetConn)
	t.Cleanup(func() {
		_ = conn.Close()
		_ = client.Close()
	})
	return client, conn, first, manager
}

func round26PooledClients(manager *xmuxManager) []*xmuxClient {
	manager.access.Lock()
	defer manager.access.Unlock()
	return append([]*xmuxClient(nil), manager.clients...)
}

// Two upload POSTs must be allowed to spend the last two request slots on the
// original client exactly, without opening a replacement early or charging the
// request budget below zero.
func TestRound26PacketUpLastQuotaAllowsTwoPostsThenStopsAtZero(t *testing.T) {
	factory := &round26ScriptFactory{}
	_, conn, first, manager := round26DialPacket(t, xmuxConfig{hMaxRequestTimes: intRange{3, 3}}, factory, "last-quota")
	round26Wait(t, "the download GET", func() bool { return len(factory.calls()) == 1 })

	for index, payload := range []string{"post-zero", "post-one"} {
		before := len(factory.calls())
		if _, err := conn.Write([]byte(payload)); err != nil {
			t.Fatalf("write %d: %v", index, err)
		}
		round26Wait(t, fmt.Sprintf("upload POST %d", index), func() bool { return len(factory.calls()) == before+1 })
	}
	if left := atomic.LoadInt32(&first.leftRequests); left != 0 {
		t.Fatalf("leftRequests after GET + two POSTs = %d, want exactly 0", left)
	}
	if opens := len(factory.snapshot()); opens != 1 {
		t.Fatalf("opened %d pooled clients before the budget was exceeded, want 1", opens)
	}
	calls := factory.calls()
	for index, call := range calls[1:] {
		if call.index != 0 {
			t.Fatalf("upload POST %d used client %d, want original client 0", index, call.index)
		}
		if !strings.HasSuffix(call.path, fmt.Sprint("/", index)) {
			t.Fatalf("upload POST %d path = %q, want seq %d", index, call.path, index)
		}
	}
	if got := first.getOpenUsage(); got != 1 {
		t.Fatalf("original client openUsage = %d while the stream is alive, want 1", got)
	}
	_ = manager
}

type round26ReleaseBody struct {
	release <-chan struct{}
	closed  atomic.Int32
}

func (b *round26ReleaseBody) Read([]byte) (int, error) {
	<-b.release
	return 0, io.EOF
}

func (b *round26ReleaseBody) Close() error {
	b.closed.Add(1)
	return nil
}

// A replacement's successful POST resets the breaker of THAT client, not the
// original dial client. Its response body keeps the replacement leased until
// the body is drained: retiring the upload state while the body is blocked must
// not release its xmux usage early.
func TestRound26RotatedUploadSuccessAttributionAndBodyLease(t *testing.T) {
	bodyRelease := make(chan struct{})
	postReached := make(chan struct{})
	var reached sync.Once
	factory := &round26ScriptFactory{handler: func(index int, request *http.Request, _ []byte) (*http.Response, error) {
		if request.Method == http.MethodPost && index == 1 {
			reached.Do(func() { close(postReached) })
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     make(http.Header),
				Body:       &round26ReleaseBody{release: bodyRelease},
			}, nil
		}
		return round26OKResponse(""), nil
	}}
	_, conn, first, manager := round26DialPacket(t, xmuxConfig{hMaxRequestTimes: intRange{1, 1}}, factory, "lease-session")
	round26Wait(t, "the download GET", func() bool { return len(factory.calls()) == 1 })
	first.consecFails.Store(2)

	if _, err := conn.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-postReached:
	case <-time.After(writeFreeBudget):
		t.Fatal("replacement POST never reached its handler")
	}
	var replacement *xmuxClient
	round26Wait(t, "replacement pooled client", func() bool {
		for _, pooled := range round26PooledClients(manager) {
			if pooled != first {
				replacement = pooled
				return true
			}
		}
		return false
	})
	if got := replacement.getOpenUsage(); got != 1 {
		t.Fatalf("replacement openUsage while body blocked = %d, want 1", got)
	}
	replacement.consecFails.Store(2)

	// Retire the upload state while the POST response body is still held. Its
	// lease must follow the exchange, not the retirement flag.
	conn.uplink.stopUploadRotation()
	if got := replacement.getOpenUsage(); got != 1 {
		t.Fatalf("retiring during a blocked 200 body released replacement usage early: openUsage=%d", got)
	}
	if got := first.consecFails.Load(); got != 2 {
		t.Fatalf("seeded original failure streak unexpectedly changed to %d", got)
	}

	close(bodyRelease)
	round26Wait(t, "replacement slot release after drain", func() bool { return replacement.getOpenUsage() == 0 })
	round26Wait(t, "replacement breaker success attribution", func() bool { return replacement.consecFails.Load() == 0 })
	if got := first.consecFails.Load(); got != 2 {
		t.Fatalf("success on the replacement reset the original client's streak to %d; want 2", got)
	}
	round26Wait(t, "the posted byte accounting", func() bool { return conn.uplink.stats().PostedBytes == 7 })
}

// A response body that dies after its 200 headers is a failure of the client
// that actually carried the rotated POST, not of the original dial client.
func TestRound26RotatedUploadDrainFailureIsChargedToReplacement(t *testing.T) {
	gate := make(chan struct{})
	postReached := make(chan struct{})
	var reached sync.Once
	drainErr := errors.New("replacement upload response body reset")
	factory := &round26ScriptFactory{handler: func(index int, request *http.Request, _ []byte) (*http.Response, error) {
		if request.Method == http.MethodPost && index == 1 {
			reached.Do(func() { close(postReached) })
			<-gate
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     make(http.Header),
				Body:       &failingBodyReader{remaining: 1, err: drainErr},
			}, nil
		}
		return round26OKResponse(""), nil
	}}
	_, conn, first, manager := round26DialPacket(t, xmuxConfig{hMaxRequestTimes: intRange{1, 1}}, factory, "drain-session")
	round26Wait(t, "the download GET", func() bool { return len(factory.calls()) == 1 })
	first.consecFails.Store(2)
	if _, err := conn.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-postReached:
	case <-time.After(writeFreeBudget):
		t.Fatal("replacement POST never reached its handler")
	}
	var replacement *xmuxClient
	round26Wait(t, "replacement pooled client", func() bool {
		for _, pooled := range round26PooledClients(manager) {
			if pooled != first {
				replacement = pooled
				return true
			}
		}
		return false
	})
	replacement.consecFails.Store(1)
	close(gate)
	round26Wait(t, "replacement failure attribution", func() bool { return replacement.consecFails.Load() == 2 })
	round26Wait(t, "replacement slot release after failure", func() bool { return replacement.getOpenUsage() == 0 })
	if got := first.consecFails.Load(); got != 2 {
		t.Fatalf("original client's streak changed to %d for a replacement POST failure; want 2", got)
	}
	deadline := time.Now().Add(writeFreeBudget)
	for {
		if _, err := conn.Write([]byte("after")); err != nil {
			if !strings.Contains(err.Error(), "upload response body") && !errors.Is(err, drainErr) {
				t.Fatalf("post-failure Write error = %v, want the drain failure", err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("post-failure Write never surfaced the drain error")
		}
		time.Sleep(time.Millisecond)
	}
}

// Rotation waiting out an empty-pool backoff must not own a lease if its
// context is cancelled before a client is acquired. Closing the stream then
// reclaims only the original lease and opens no replacement transport.
func TestRound26RotationWaitCancelLeavesNoLease(t *testing.T) {
	factory := &round26ScriptFactory{}
	_, conn, first, manager := round26DialPacket(t, xmuxConfig{hMaxRequestTimes: intRange{1, 1}}, factory, "cancel-wait-session")
	round26Wait(t, "the download GET", func() bool { return len(factory.calls()) == 1 })
	manager.access.Lock()
	manager.backoffArmed.Store(true)
	manager.backoffDelay = time.Hour
	manager.blockedUntil = time.Now().Add(time.Hour)
	manager.access.Unlock()

	if _, err := conn.Write([]byte("waiting-for-a-replacement")); err != nil {
		t.Fatalf("queue write: %v", err)
	}
	round26Wait(t, "rotation to enter the empty-pool backoff wait", func() bool {
		return len(round26PooledClients(manager)) == 0 && len(factory.snapshot()) == 1
	})
	conn.cancel() // same connCtx cancellation used by Close, without its 3s drain first
	select {
	case <-conn.uplink.done:
	case <-time.After(writeFreeBudget):
		t.Fatal("canceled rotation wait did not end the uplink flusher")
	}
	if opens := len(factory.snapshot()); opens != 1 {
		t.Fatalf("a new transport was opened after the wait was canceled: %d", opens)
	}
	if got := first.getOpenUsage(); got != 1 {
		t.Fatalf("original lease after canceled wait = %d, want 1 until conn.Close", got)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if got := first.getOpenUsage(); got != 0 {
		t.Fatalf("original lease after Close = %d, want 0", got)
	}
	if opens := len(factory.snapshot()); opens != 1 {
		t.Fatalf("replacement count after Close = %d, want 1 original only", opens)
	}
}

// A rotated upload keeps the same logical session and the global sequence
// numbers stay contiguous across different pooled clients.
func TestRound26PacketUpRotationPreservesSessionAndSequence(t *testing.T) {
	factory := &round26ScriptFactory{}
	_, conn, _, _ := round26DialPacket(t, xmuxConfig{hMaxRequestTimes: intRange{1, 1}}, factory, "rotate-session")
	round26Wait(t, "the download GET", func() bool { return len(factory.calls()) == 1 })
	if _, err := conn.Write([]byte("one")); err != nil {
		t.Fatal(err)
	}
	round26Wait(t, "first rotated POST", func() bool { return len(factory.calls()) == 2 })
	if _, err := conn.Write([]byte("two")); err != nil {
		t.Fatal(err)
	}
	round26Wait(t, "second rotated POST", func() bool { return len(factory.calls()) == 3 })
	calls := factory.calls()
	want := []struct {
		index, method, path, body string
	}{
		{"0", http.MethodGet, "/xhttp/rotate-session", ""},
		{"1", http.MethodPost, "/xhttp/rotate-session/0", "one"},
		{"2", http.MethodPost, "/xhttp/rotate-session/1", "two"},
	}
	for i, w := range want {
		call := calls[i]
		if fmt.Sprint(call.index) != w.index || call.method != w.method || call.path != w.path || call.body != w.body {
			t.Fatalf("call[%d] = %+v, want index=%s method=%s path=%s body=%q", i, call, w.index, w.method, w.path, w.body)
		}
	}
	if opened := len(factory.snapshot()); opened != 3 {
		t.Fatalf("opened %d pooled clients, want 3 (original + two rotated uploads)", opened)
	}
}

// A replacement client is not evidence that the new network generation works:
// acknowledging it at acquire made a stale pool look current before any POST
// was answered. The token must stay pending until a POST receives an HTTP
// response; an Advance while that POST is in flight makes its acknowledgement
// fail, retires its state, and forces the next POST onto a new client whose
// response can acknowledge generation 2.
func TestRound26UploadGenerationIsConfirmedOnlyByReplacementPOST(t *testing.T) {
	coordinator := runtimecoord.New()
	t.Cleanup(func() { _ = coordinator.Close() })
	firstPostStarted := make(chan struct{})
	firstPostGate := make(chan struct{})
	var firstPostOnce sync.Once
	factory := &round26ScriptFactory{handler: func(index int, request *http.Request, _ []byte) (*http.Response, error) {
		if index == 1 && request.Method == http.MethodPost {
			firstPostOnce.Do(func() { close(firstPostStarted) })
			<-firstPostGate
		}
		return round26OKResponse(""), nil
	}}
	client, conn, _, _ := round26DialPacketWithSetup(t, xmuxConfig{hMaxRequestTimes: intRange{1, 1}}, factory, "generation-session", func(client *Client) {
		client.coordinator = coordinator
		client.registration, client.removeRegistration = generationRegistration(coordinator, "v2rayxhttp/round26-upload-test")
		if !client.acknowledgeGenerationIfCurrent(0) {
			t.Fatal("could not acknowledge the initial generation")
		}
	})
	round26Wait(t, "the original download GET", func() bool { return len(factory.calls()) == 1 })
	select {
	case <-conn.created:
	case <-time.After(writeFreeBudget):
		t.Fatal("original download GET was not bound before generation changed")
	}
	if conn.readerErr != nil {
		t.Fatalf("original download bind failed before generation changed: %v", conn.readerErr)
	}

	coordinator.Advance(1)
	if !client.generationStale() {
		t.Fatal("coordinator Advance did not make the client stale")
	}
	if _, err := conn.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstPostStarted:
	case <-time.After(writeFreeBudget):
		t.Fatal("first replacement POST never started")
	}
	// The replacement client has been acquired, but its POST is blocked waiting
	// for the server response. Acquisition must not acknowledge generation 1.
	if !client.generationStale() {
		t.Fatal("acquiring a replacement upload client falsely acknowledged the new generation before any POST was answered")
	}
	coordinator.Advance(2)
	close(firstPostGate)

	if _, err := conn.Write([]byte("second")); err != nil {
		t.Fatal(err)
	}
	round26Wait(t, "second replacement POST", func() bool { return len(factory.calls()) >= 3 })
	round26Wait(t, "generation 2 acknowledgement by the replacement POST", func() bool { return !client.generationStale() })
	calls := factory.calls()
	if calls[1].index != 1 || !strings.HasSuffix(calls[1].path, "/0") {
		t.Fatalf("first POST = %+v, want replacement client 1 seq 0", calls[1])
	}
	if calls[2].index != 2 || !strings.HasSuffix(calls[2].path, "/1") {
		t.Fatalf("second POST = %+v, want replacement client 2 seq 1 (not the unconfirmed generation-1 client)", calls[2])
	}
}

// A POST whose response/ack is lost after reaching the server is ambiguous. No
// layer above the HTTP transport may blindly replay the same payload or seq:
// the upload stops, books the bytes abandoned, and surfaces the error.
func TestRound26AcceptedPOSTWithLostResponseIsNotBlindlyReplayed(t *testing.T) {
	ackLost := errors.New("connection reset after server accepted the upload")
	accepted := make(chan struct{})
	var acceptedOnce sync.Once
	factory := &round26ScriptFactory{handler: func(index int, request *http.Request, _ []byte) (*http.Response, error) {
		if request.Method == http.MethodPost {
			acceptedOnce.Do(func() { close(accepted) })
			return nil, ackLost
		}
		return round26OKResponse(""), nil
	}}
	_, conn, _, _ := round26DialPacket(t, xmuxConfig{}, factory, "ack-lost-session")
	round26Wait(t, "the download GET", func() bool { return len(factory.calls()) == 1 })
	if _, err := conn.Write([]byte("ambiguous")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-accepted:
	case <-time.After(writeFreeBudget):
		t.Fatal("first POST never reached the transport")
	}
	deadline := time.Now().Add(writeFreeBudget)
	for {
		if _, err := conn.Write([]byte("after-ambiguous")); err != nil {
			if !strings.Contains(err.Error(), ackLost.Error()) {
				t.Fatalf("Write error = %v, want lost-response error", err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lost response never surfaced to later Writes")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	calls := factory.calls()
	posts := 0
	for _, call := range calls {
		if call.method == http.MethodPost {
			posts++
			if call.body != "ambiguous" {
				t.Fatalf("unexpected POST body %q after the ambiguous exchange", call.body)
			}
			if !strings.HasSuffix(call.path, "/0") {
				t.Fatalf("POST path = %q, want seq 0 only", call.path)
			}
		}
	}
	if posts != 1 {
		t.Fatalf("saw %d POSTs after an accepted-but-unacknowledged upload, want exactly 1 (no blind replay)", posts)
	}
	stats := conn.uplink.stats()
	if stats.PostedBytes != 0 || stats.AbandonedBytes < uint64(len("ambiguous")) {
		t.Fatalf("ambiguous payload accounting = %+v, want zero posted and abandoned bytes", stats)
	}
}
