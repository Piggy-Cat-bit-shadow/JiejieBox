package v2rayxhttp

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"golang.org/x/net/http2/hpack"
)

// A read deadline is one-shot on these conns, but expiring it must still be
// terminal: once the deadline has closed, a response body that arrives later
// cannot turn a Read back into a blocking read (or return data past the
// deadline). Read's select has two ready cases after a late body is bound; the
// uncontracted random choice used to let "created" win half the time.
func TestRound26ExpiredReadDeadlineStaysExpiredWhenTheBodyArrivesLater(t *testing.T) {
	t.Run("stream-one", func(t *testing.T) {
		for i := 0; i < 64; i++ {
			reader, writer := io.Pipe()
			conn := newStreamConn(reader, writer, M.Socksaddr{}, nil)
			if err := conn.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
				t.Fatal(err)
			}
			conn.setupReader(io.NopCloser(strings.NewReader("late")), nil)
			buffer := make([]byte, 4)
			if n, err := conn.Read(buffer); n != 0 || err != os.ErrDeadlineExceeded {
				t.Fatalf("iteration %d: Read after deadline returned (%d, %v), want (0, os.ErrDeadlineExceeded)", i, n, err)
			}
		}
	})
	t.Run("stream-up", func(t *testing.T) {
		for i := 0; i < 64; i++ {
			reader, writer := io.Pipe()
			conn := newSplitConn(reader, writer, M.Socksaddr{}, nil)
			if err := conn.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
				t.Fatal(err)
			}
			conn.setupReader(io.NopCloser(strings.NewReader("late")), nil)
			buffer := make([]byte, 4)
			if n, err := conn.Read(buffer); n != 0 || err != os.ErrDeadlineExceeded {
				t.Fatalf("iteration %d: Read after deadline returned (%d, %v), want (0, os.ErrDeadlineExceeded)", i, n, err)
			}
		}
	})
	t.Run("packet-up", func(t *testing.T) {
		for i := 0; i < 64; i++ {
			conn := &packetConn{created: make(chan struct{})}
			conn.readDeadline = newReadDeadline(nil)
			if err := conn.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
				t.Fatal(err)
			}
			conn.setupReader(io.NopCloser(strings.NewReader("late")), nil)
			buffer := make([]byte, 4)
			if n, err := conn.Read(buffer); n != 0 || err != os.ErrDeadlineExceeded {
				t.Fatalf("iteration %d: Read after deadline returned (%d, %v), want (0, os.ErrDeadlineExceeded)", i, n, err)
			}
		}
	})
}

// The session-id entropy check promises at least 2^31 distinct identifiers.
// len(table)^min is only an upper bound when the literal alphabet contains
// duplicate characters: repeating one character 32 times still passed the
// check and produced exactly one possible session id.
func TestRound26SessionIDEntropyCountsDistinctAlphabetCharacters(t *testing.T) {
	_, err := normalizeMeta(metaOptions{
		SessionTable:  strings.Repeat("a", 32),
		SessionLength: "7",
	}, modePacketUp)
	if err == nil {
		t.Fatal("a 32-character table with one distinct character and length 7 was accepted: it has one possible session id, not 32^7")
	}
	if _, err := normalizeMeta(metaOptions{SessionTable: "number", SessionLength: "10"}, modePacketUp); err != nil {
		t.Fatalf("legal low-entropy boundary 10^10 was rejected: %v", err)
	}
	if _, err := normalizeMeta(metaOptions{SessionTable: "number", SessionLength: "9"}, modePacketUp); err == nil {
		t.Fatal("1e9 identifiers was accepted, want rejection below the 2^31 boundary")
	}
}

// The custom alphabet sampler is crypto/rand-backed and uses rejection, not a
// biased byte%len: accept 0..254 and reject 255 for alphabet length 3. A full
// 256-byte draw gives exactly 85 occurrences of each mapped symbol.
func TestRound26CustomAlphabetSamplingIsUnbiasedRejection(t *testing.T) {
	source := make([]byte, 256)
	for i := range source {
		source[i] = byte(i)
	}
	got := randomStringFromTable(bytes.NewReader(source), "abc", 255)
	if len(got) != 255 {
		t.Fatalf("sample length = %d, want 255 accepted values (255 rejected)", len(got))
	}
	counts := map[byte]int{}
	for i := range got {
		counts[got[i]]++
		if want := "abc"[i%3]; got[i] != want {
			t.Fatalf("sample[%d] = %q, want %q (modulo of accepted value %d)", i, got[i], want, i)
		}
	}
	for _, symbol := range []byte("abc") {
		if counts[symbol] != 85 {
			t.Fatalf("symbol %q count = %d, want 85", symbol, counts[symbol])
		}
	}
}

// Generated ids stay unique and travel only through their configured carrier:
// path, query, header and cookie are all exercised against the real request
// builder with the crypto-backed hex alphabet.
func TestRound26CryptoSessionIDsStayUniqueAcrossAllPlacements(t *testing.T) {
	global := map[string]bool{}
	for _, placement := range []string{placementPath, placementQuery, placementHeader, placementCookie} {
		t.Run(placement, func(t *testing.T) {
			client := clientWith(t, modePacketUp, intRange{0, 0}, metaOptions{
				SessionPlacement: placement,
				SessionTable:     "hex",
				SessionLength:    "16",
			})
			seen := map[string]bool{}
			for iteration := 0; iteration < 128; iteration++ {
				id := client.newSessionID()
				if len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
					t.Fatalf("session id %q is not 16 lowercase hex characters", id)
				}
				if seen[id] || global[id] {
					t.Fatalf("duplicate session id %q at iteration %d", id, iteration)
				}
				seen[id] = true
				global[id] = true
				request := mustRequest(t, client, http.MethodGet, id, "")
				switch placement {
				case placementPath:
					if request.URL.Path != "/xhttp/"+id {
						t.Fatalf("path placement URL.Path = %q, want /xhttp/%s", request.URL.Path, id)
					}
				case placementQuery:
					if got := request.URL.Query().Get("x_session"); got != id {
						t.Fatalf("query placement x_session = %q, want %q", got, id)
					}
					if request.URL.Path != "/xhttp" {
						t.Fatalf("query placement leaked into path %q", request.URL.Path)
					}
				case placementHeader:
					if got := request.Header.Get("X-Session"); got != id {
						t.Fatalf("header placement X-Session = %q, want %q", got, id)
					}
					if request.URL.Path != "/xhttp" {
						t.Fatalf("header placement leaked into path %q", request.URL.Path)
					}
				case placementCookie:
					cookie, err := request.Cookie("x_session")
					if err != nil || cookie.Value != id {
						t.Fatalf("cookie placement x_session = %v, %v; want %q", cookie, err, id)
					}
					if request.URL.Path != "/xhttp" {
						t.Fatalf("cookie placement leaked into path %q", request.URL.Path)
					}
				}
			}
		})
	}
}

// h_max_request_times is a promise about HTTP requests, including the upload
// POSTs of one packet-up stream. Xray checks the upload-side client before each
// POST and moves to a fresh xmux client once its request budget is gone. This
// local implementation counted past zero and kept the stream on the exhausted
// pooled client: leftRequests went negative and no retirement was triggered
// while the stream lived.
func TestRound26PacketUpStopsSpendingAnExhaustedPooledClient(t *testing.T) {
	meta, err := normalizeMeta(metaOptions{ScMinPostsIntervalMs: "0"}, modePacketUp)
	if err != nil {
		t.Fatal(err)
	}
	transports := &round26TransportLog{}
	manager := newXmuxManager(xmuxConfig{hMaxRequestTimes: intRange{4, 4}}, func() xmuxConn {
		return transports.newConn()
	})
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
	defer client.Close()
	first, _ := manager.getUnreserved()
	if !first.acquireUsage() {
		t.Fatal("first pooled client was already retired")
	}
	conn, err := client.dialPacketUp(context.Background(), "session", first, newXmuxRelease(first))
	if err != nil {
		t.Fatal(err)
	}

	// One download GET plus three uploads spends the budget of four.
	original := transports.snapshot()[0]
	deadline := time.Now().Add(2 * time.Second)
	for original.requests.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	for i := 0; i < 3; i++ {
		before := original.requests.Load()
		if _, err := conn.Write([]byte("payload")); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
		deadline = time.Now().Add(2 * time.Second)
		for original.requests.Load() == before && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
	}
	if got := atomic.LoadInt32(&first.leftRequests); got != 0 {
		t.Fatalf("leftRequests = %d after four requests, want 0", got)
	}
	// The fifth request belongs to a fresh pooled client, not the exhausted one.
	if _, err := conn.Write([]byte("payload")); err != nil {
		t.Fatalf("fifth write: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var total int32
		for _, transport := range transports.snapshot() {
			total += transport.requests.Load()
		}
		if total >= 5 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if got := atomic.LoadInt32(&first.leftRequests); got < 0 {
		t.Fatalf("the exhausted pooled client was charged again: leftRequests = %d, want >= 0", got)
	}
	if got := len(transports.snapshot()); got < 2 {
		t.Fatalf("no replacement pooled client was opened: %d transport(s)", got)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	// The replacement was owned only by the upload exchange. Once the stream
	// closes it must become idle, and the original (shared with download) must
	// have been really released. A leaked upload handle would show up as a
	// second active client and no released original.
	stats := manager.stats()
	if stats.Idle != 1 || stats.Active != 0 || stats.Draining != 0 || stats.Released != 1 {
		t.Fatalf("after Close stats=%+v, want Idle=1 Active=0 Draining=0 Released=1", stats)
	}
}

// h_max_reusable_secs is the second rotation trigger in the reference upload
// loop. Advancing the injectable clock past that window must move the next POST
// to a freshly opened client even though the old client still has request
// budget left.
func TestRound26PacketUpRotatesAnExpiredUploadClient(t *testing.T) {
	base := time.Unix(2000000000, 0)
	previousNow := timeNow
	timeNow = func() time.Time { return base }
	defer func() { timeNow = previousNow }()

	meta, err := normalizeMeta(metaOptions{ScMinPostsIntervalMs: "0"}, modePacketUp)
	if err != nil {
		t.Fatal(err)
	}
	transports := &round26TransportLog{}
	manager := newXmuxManager(xmuxConfig{hMaxReusableSecs: intRange{1, 1}}, func() xmuxConn {
		return transports.newConn()
	})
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
	defer client.Close()
	first, _ := manager.getUnreserved()
	if !first.acquireUsage() {
		t.Fatal("first pooled client was already retired")
	}
	conn, err := client.dialPacketUp(context.Background(), "session", first, newXmuxRelease(first))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	original := transports.snapshot()[0]
	deadline := time.Now().Add(2 * time.Second)
	for original.requests.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if original.requests.Load() != 1 {
		t.Fatal("download GET was not issued on the original client")
	}

	now := base.Add(2 * time.Second)
	timeNow = func() time.Time { return now }
	if _, err := conn.Write([]byte("after expiry")); err != nil {
		t.Fatalf("write after expiry: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var total int32
		for _, transport := range transports.snapshot() {
			total += transport.requests.Load()
		}
		if total >= 2 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	opened := transports.snapshot()
	if len(opened) < 2 {
		t.Fatalf("expired client was reused: only %d transport(s) were opened", len(opened))
	}
	if got := opened[0].requests.Load(); got != 1 {
		t.Fatalf("expired client served %d requests, want its original download GET only (1)", got)
	}
	if got := opened[1].requests.Load(); got != 1 {
		t.Fatalf("replacement client served %d request(s), want the upload POST (1)", got)
	}
}

// round26TransportLog records transports created by the xmux factory. The
// factory runs on the upload flusher goroutine when a request budget rotates,
// while the test reads the list; the mutex keeps -race meaningful.
type round26TransportLog struct {
	mu    sync.Mutex
	items []*countingTransport
}

func (l *round26TransportLog) newConn() xmuxConn {
	transport := &countingTransport{}
	l.mu.Lock()
	l.items = append(l.items, transport)
	l.mu.Unlock()
	return &fixedXmuxConn{transport: transport}
}

func (l *round26TransportLog) snapshot() []*countingTransport {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]*countingTransport(nil), l.items...)
}

// Boundary property for the configurable tokenish padding allocator: every
// positive target in the ordinary documented range must produce a token whose
// HPACK Huffman length is within the reference's +/-2 tolerance. This covers
// tiny targets (where byte rounding matters) and the upper bound above the
// default X-Padding maximum.
func TestRound26TokenishPaddingEveryBoundaryMeetsTheServerTolerance(t *testing.T) {
	for target := 1; target <= 2048; target++ {
		pad := generateTokenishPaddingBase62(target)
		if pad == "" {
			t.Fatalf("target %d produced empty padding", target)
		}
		got := int(hpack.HuffmanEncodeLength(pad))
		if got < target-2 || got > target+2 {
			t.Fatalf("target %d: Huffman length %d is outside +/-2 tolerance", target, got)
		}
	}
}

// FuzzRound26NormalizeMetaNeverPanics attacks the option-to-wire normalization
// boundary with malformed, negative, inverted, oversized and unknown values.
// normalizeMeta allocates nothing proportional to the accepted ranges; callers
// must still impose their own operator-config size limits (out of scope for
// this remote-protocol boundary).
func FuzzRound26NormalizeMetaNeverPanics(f *testing.F) {
	f.Add(modePacketUp, "path", "query", "header", "cookie", "hex", "16", "body", "auto", "POST", "100-1000", "30-30", "0-1")
	f.Add(modeStreamOne, "header", "cookie", "header", "cookie", "Base62", "32-64", "header", "get", "patch", "-1-0", "-1", "7")
	f.Add(modeAuto, "query", "path", "query", "path", "number", "7-2", "cookie", "OPTIONS", "", "2147483647-0", "0-9223372036854775807", "-10")
	f.Fuzz(func(t *testing.T,
		mode, sessionPlacement, sessionKey, seqPlacement, seqKey, sessionTable, sessionLength string,
		uplinkPlacement, uplinkKey, uplinkMethod, paddingBytes, postsInterval, inflight string,
	) {
		parsedInflight := len(inflight)
		if parsedInflight > 1<<16 {
			parsedInflight = 1 << 16
		}
		_, _ = normalizeMeta(metaOptions{
			SessionPlacement:     sessionPlacement,
			SessionKey:           sessionKey,
			SeqPlacement:         seqPlacement,
			SeqKey:               seqKey,
			SessionTable:         sessionTable,
			SessionLength:        sessionLength,
			UplinkDataPlacement:  uplinkPlacement,
			UplinkDataKey:        uplinkKey,
			UplinkHTTPMethod:     uplinkMethod,
			XPaddingObfsMode:     true,
			XPaddingPlacement:    sessionPlacement,
			XPaddingMethod:       seqPlacement,
			XPaddingKey:          sessionKey,
			XPaddingHeader:       seqKey,
			ScMaxEachPostBytes:   paddingBytes,
			ScMinPostsIntervalMs: postsInterval,
			ScMaxInflightPosts:   parsedInflight,
			UplinkChunkSize:      sessionLength,
		}, mode)
	})
}

// Xray's GetNormalizedXPaddingBytes treats a configured range whose upper
// bound is zero (e.g. the literal "0") as absent and uses 100-1000. Local
// parsing kept {0,0}, which emitted no padding at all: a default Xray server
// then rejects every request with 400 because the padding is invalid. The
// zero boundary must take the same documented default, not disable padding.
func TestRound26ZeroPaddingRangeUsesTheReferenceDefault(t *testing.T) {
	for _, raw := range []string{"0", "0-0"} {
		t.Run(raw, func(t *testing.T) {
			transport, err := NewClient(context.Background(), N.SystemDialer, M.ParseSocksaddr("127.0.0.1:443"),
				option.V2RayXHTTPOptions{Mode: modePacketUp, Path: "/xhttp", XPaddingBytes: raw}, nil)
			if err != nil {
				t.Fatal(err)
			}
			client := transport.(*Client)
			if client.paddingRange != (intRange{100, 1000}) {
				t.Fatalf("x_padding_bytes=%q produced range %+v, want the Xray default {100 1000}", raw, client.paddingRange)
			}
			request, err := client.newRequest(context.Background(), http.MethodPost, "sid", "0", nil)
			if err != nil {
				t.Fatal(err)
			}
			if referer := request.Header.Get("Referer"); !strings.Contains(referer, "x_padding=") {
				t.Fatalf("x_padding_bytes=%q produced no legacy padding: Referer=%q", raw, referer)
			}
		})
	}
}
