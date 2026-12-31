package v2rayxhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// packetUpPostTimeout bounds one packet-up upload POST (lx: SPEC 072). Posts
// ride the conn-scoped context (see dialPacketUp), not the dial context, so
// without an own bound a wedged pooled connection would block a Write — and
// the WG send path behind it — forever. One post is one HTTP exchange; the
// probe budget C.TCPTimeout is the same ceiling the WG bind dial uses.
// Variable, not const: tests shrink it.
var packetUpPostTimeout = C.TCPTimeout

// transportContext is the transport-lifetime context conn-scoped request
// contexts derive from (lx: SPEC 072). NewClient always sets c.ctx; the
// Background fallback keeps literal-constructed clients (tests) valid.
func (c *Client) transportContext() context.Context {
	if c.ctx != nil {
		return c.ctx
	}
	return context.Background()
}

// applyGRPCHeader sets the streamed-body Content-Type that Xray sends on
// stream-one/stream-up requests (FillStreamRequest in
// transport/internet/splithttp/config.go). Reverse proxies and CDNs in front of
// an XHTTP server key response streaming on a gRPC content type; without it the
// download side is buffered and the dial hangs until timeout. Opt out with
// no_grpc_header, matching Xray's NoGRPCHeader.
func (c *Client) applyGRPCHeader(request *http.Request) {
	if c.noGRPCHeader || request.Body == nil {
		return
	}
	request.Header.Set("Content-Type", "application/grpc")
}

// lx: SPEC 077 — the dial-context contract of the streamed modes.
//
// DialContext hands a stream-one/stream-up conn up only once the upload stream
// is RAISED: the HTTP layer has adopted the request body — called Read on the
// upload pipe, which means the pooled connection is up, the stream is open and
// writes will be drained. The download response is NOT awaited: an Xray server
// withholds it until the first uplink bytes (SPEC 061), so waiting for it here
// would deadlock the dial. Until the raise the dial context bounds everything
// (the pooled connection's TCP/TLS dial, the stream slot, the header write);
// after DialContext returns the dial context has no effect on the conn — the
// net.Dialer contract every other transport keeps. Field case: the DNS
// transport pool (dns/transport/conn_pool.go, upstream) cancels its dial
// context the moment dial returns, and the former SPEC 050 guard — armed on
// that context until the download response, which stream-one only sends after
// the first write — tore every such conn down with "context canceled" before
// the first query left the pipe.
//
// adoptedBody is the request body handed to the HTTP layer: the first Read CALL
// closes `adopted`. The call, not its return — x/net http2 issues that Read
// right after the request headers and it blocks on the pipe until the caller's
// first Write, so waiting for it to return would revive the 061 deadlock in a
// new form.
type adoptedBody struct {
	*io.PipeReader
	once    sync.Once
	adopted chan struct{}
}

func newAdoptedBody(reader *io.PipeReader) *adoptedBody {
	return &adoptedBody{PipeReader: reader, adopted: make(chan struct{})}
}

func (b *adoptedBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.adopted) })
	return b.PipeReader.Read(p)
}

// awaitRaise parks the dial until the upload body is adopted, a download body
// is usable (early raise; a peer 200 does not prove upload acceptance),
// `created` records a failed raise (raiseErr tells which), an upload-side
// failure is reported, or the dial context ends. An explicit HTTP upload
// refusal beats every success edge deterministically; a raise that lands
// together with the caller's cancel still wins unless it is such a refusal.
func awaitRaise(ctx context.Context, adopted, created <-chan struct{}, uploadFailed, uploadRefused <-chan error, raiseErr func() error) error {
	select {
	case <-adopted:
		return raiseOutcome(uploadRefused, created, raiseErr)
	case <-created:
		// A refused upload can close `created` through the cancellation it
		// causes. The refusal is the specific verdict and must win that tie;
		// an ordinary upload transport error caused by the same cancellation
		// must not, which is why only refusals have their own channel.
		return raiseOutcome(uploadRefused, created, raiseErr)
	case err := <-uploadFailed:
		return err
	case err := <-uploadRefused:
		return err
	case <-ctx.Done():
		select {
		case <-adopted:
			return raiseOutcome(uploadRefused, created, raiseErr)
		case <-created:
			return raiseOutcome(uploadRefused, created, raiseErr)
		default:
			// A refusal already observed is a concrete peer verdict and beats
			// the cancellation it caused (or one arriving at the same edge).
			select {
			case err := <-uploadRefused:
				return err
			default:
			}
			return ctx.Err()
		}
	}
}

// raiseOutcome resolves the "usable raise" cases after select chose adopted or
// created. Both channels can be ready together, and Go's select would then pick
// one at random. An explicit HTTP refusal is a real peer verdict, not a local
// cancellation: it must beat adoption and a bound download body deterministically.
// A failed `created` (raiseErr != nil) likewise beats an adopted upload. A clean
// download 200 still raises early, before an upload has proved peer acceptance.
func raiseOutcome(uploadRefused <-chan error, created <-chan struct{}, raiseErr func() error) error {
	select {
	case err := <-uploadRefused:
		return err
	default:
	}
	select {
	case <-created:
		select {
		case err := <-uploadRefused:
			return err
		default:
		}
		return raiseErr()
	default:
		return nil
	}
}

// abortRaise tears down a dial that did not produce a usable conn: the upload
// pipe is broken from the READ half so the parked http2 body Read (and any
// writer) sees the cause rather than a bare ErrClosedPipe, the conn context is
// cancelled so the pending RoundTrip cannot leak, and the pooled connection is
// released. Every step is idempotent — on a failed raise, fail() has already
// run them — and `created` is deliberately not touched: the RoundTrip
// goroutine is its only owner.
//
// teardown records the conn's late-bound close intent and closes a download
// body that is already bound. After the dial has failed nobody owns the conn,
// yet the in-flight RoundTrip can still deliver a 200 body; without the mark
// setupReader would bind it to a conn no caller can ever Close (R2-08 F3).
func abortRaise(upload *io.PipeReader, cancel context.CancelFunc, release *xmuxRelease, err error, teardown func()) {
	if teardown != nil {
		teardown()
	}
	upload.CloseWithError(err)
	cancel()
	release.release()
}

// dialStreamOne opens a single bidirectional HTTP/2 stream: the request body is
// the upload direction, the response body is the download direction. With Reality
// it is also what "auto" resolves to (matching Xray).
//
// Unlike stream-up/packet-up, the request targets the BARE path with NO sessionId:
// Xray's splithttp server keys the stream-one (bidirectional) branch on an empty
// sessionId. Sending "<path>/<sessionId>" instead routes the server into the
// stream-down branch, which never pairs with a stream-up POST, so the response
// body carries non-VLESS bytes and the VLESS layer fails with "unknown version".
func (c *Client) dialStreamOne(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease) (net.Conn, error) {
	_ = sessionID // intentionally unused: stream-one sends no sessionId on the wire
	pipeReader, pipeWriter := io.Pipe()
	body := newAdoptedBody(pipeReader)
	// lx: SPEC 072 — the request rides a conn-scoped context under the TRANSPORT
	// lifetime, not the dial context. http2 binds the whole stream to the request
	// context, and a dial context is allowed to carry a deadline that outlives
	// the dial (the WG bind dials under C.TCPTimeout since SPEC 071): on the dial
	// context the deadline would abort the raised stream when it fires, cycling
	// every healthy detour conn at 15 s. The dial context bounds the raise only,
	// by parking the dial itself (lx: SPEC 077); conn teardown cancels connCtx
	// via Close/fail.
	connCtx, connCancel := context.WithCancel(c.transportContext())
	// stream-one carries a body, so it uses the configured upload method (default
	// POST); the empty sessionID keeps the request on the bare path.
	request, err := c.newRequest(connCtx, c.meta.uplinkHTTPMethod, "", "", body)
	if err != nil {
		connCancel()
		return nil, err
	}
	c.applyGRPCHeader(request)

	conn := newStreamConn(pipeReader, pipeWriter, c.serverAddr, release)
	conn.cancel = connCancel
	// The network generation this stream is being built FOR (audit Q12). The raise returns as soon as
	// the upload body is adopted, so the response can arrive after the network moved: publishing it
	// then would hand the caller a stream built on the path that just ended. The comparison is taken
	// where the response is really published, which is this goroutine.
	startGeneration := c.currentGeneration()
	go func() {
		response, err := xmuxClient.roundTrip(request)
		if err != nil {
			conn.fail(err)
			return
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			conn.fail(E.New("v2ray-xhttp: unexpected status: ", response.Status))
			return
		}
		if c.currentGeneration() != startGeneration {
			response.Body.Close()
			conn.fail(staleGenerationError{})
			return
		}
		conn.setupReader(response.Body, nil)
	}()
	// lx: SPEC 077 — the conn leaves the dial raised or not at all.
	if err := awaitRaise(ctx, body.adopted, conn.created, nil, nil, func() error { return conn.readerErr }); err != nil {
		abortRaise(pipeReader, connCancel, release, err, func() {
			conn.breaker.localClosed.Store(true)
			conn.teardown.mark()
			conn.closeBoundReader()
		})
		return nil, err
	}
	return conn, nil
}

// dialStreamUp opens a streamed POST for the upload direction and a separate GET
// whose response body is the download direction.
//
// Like packet-up, the download response is awaited asynchronously: an Xray
// server holds the stream-down response until the paired stream-up request has
// delivered bytes, so blocking on it here deadlocks the dial and the fronting
// proxy answers 504. See the note on dialPacketUp. lx: SPEC 002.
func (c *Client) dialStreamUp(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease) (net.Conn, error) {
	// lx: SPEC 072 — conn-scoped request context; see dialStreamOne.
	connCtx, connCancel := context.WithCancel(c.transportContext())
	// Download: GET response body (no seq — stream mode).
	downReq, err := c.newRequest(connCtx, http.MethodGet, sessionID, "", nil)
	if err != nil {
		connCancel()
		return nil, err
	}

	// Upload: streamed body request using the configured upload method.
	pipeReader, pipeWriter := io.Pipe()
	body := newAdoptedBody(pipeReader)
	upReq, err := c.newRequest(connCtx, c.meta.uplinkHTTPMethod, sessionID, "", body)
	if err != nil {
		connCancel()
		return nil, err
	}
	c.applyGRPCHeader(upReq)
	conn := newSplitConn(pipeReader, pipeWriter, c.serverAddr, release)
	conn.cancel = connCancel
	// See dialStreamOne: the raise returns on body adoption, so the download response can arrive
	// after the network moved and must be discarded at the point it would be published (audit Q12).
	startGeneration := c.currentGeneration()
	go func() {
		downResp, err := xmuxClient.roundTrip(downReq)
		if err != nil {
			conn.fail(E.Cause(err, "open download"))
			return
		}
		if downResp.StatusCode != http.StatusOK {
			downResp.Body.Close()
			conn.fail(E.New("v2ray-xhttp: unexpected download status: ", downResp.Status))
			return
		}
		if c.currentGeneration() != startGeneration {
			downResp.Body.Close()
			conn.fail(staleGenerationError{})
			return
		}
		conn.setupReader(downResp.Body, nil)
	}()
	// lx: SPEC 077 — an upload raise that fails before adoption has no reader to
	// report to (the pipe is broken by uploadFailed, but nobody holds the conn
	// yet), so the dial listens for it directly.
	uploadFailed := make(chan error, 1)
	// uploadRefused is separate from uploadFailed on purpose: a refusal is a
	// server verdict and must outrank the cancellation it causes, while an
	// upload transport error caused by that same cancellation must not.
	uploadRefused := make(chan error, 1)
	// The upload response is the server's verdict on the stream-up POST. A
	// non-200 means the server refused the stream: the download GET may still be
	// pending, so waiting for it would park the dial until the caller's context
	// and leak that request. Break the upload pipe with the status (so a writer
	// that arrives after the raise sees it too) and let the dial fail now.
	//
	// A 200 response body, by contrast, is drained and closed: it carries no
	// protocol bytes and closing it early can reset the paired download stream
	// before the first response byte is read.
	go func() {
		upResp, err := xmuxClient.roundTrip(upReq)
		if err != nil {
			conn.uploadFailed(err)
			uploadFailed <- err
			// Breaking the upload pipe releases a blocked writer, but a Read
			// waiting for the download response has no reader yet to observe
			// that error. Cancel the conn-scoped context so the pending
			// download RoundTrip fails and publishes the error to Read too.
			if conn.cancel != nil {
				conn.cancel()
			}
			return
		}
		if upResp.StatusCode != http.StatusOK {
			if upResp.Body != nil {
				_ = upResp.Body.Close()
			}
			statusErr := E.New("v2ray-xhttp: unexpected upload status: ", upResp.Status)
			// Queue the explicit refusal before waking/tearing anything down.
			// The dial's priority check sees this concrete peer verdict before
			// a cancellation-created failure or an already-ready adoption.
			uploadRefused <- statusErr
			// A refusal arrives after the dial may already have raised on a
			// download 200. Wake both directions with the status, close a bound
			// download body, cancel pending requests, and reclaim the pool slot
			// once (xmuxRelease itself is once-guarded against abortRaise/Close).
			conn.rejectUpload(statusErr)
			return
		}
		if upResp.Body != nil {
			drainAndClose(upResp.Body)
		}
	}()
	// lx: SPEC 077 — the dial raises on upload-body adoption or a usable
	// download response. The download GET is not awaited for packet-up; for
	// stream-up an explicit upload refusal observed at any of those edges wins.
	if err := awaitRaise(ctx, body.adopted, conn.created, uploadFailed, uploadRefused, func() error { return conn.readerErr }); err != nil {
		abortRaise(pipeReader, connCancel, release, err, func() {
			conn.breaker.localClosed.Store(true)
			conn.teardown.mark()
			conn.closeBoundReader()
		})
		return nil, err
	}
	return conn, nil
}

// dialPacketUp opens a GET download stream and sends uploads as sequential POST
// packets, batched by packetUplink (lx: XHTTP_OUTPERFORM — one POST carries a
// queue of writes, not one write).
//
// The download RoundTrip runs in a goroutine and the conn is handed up
// immediately, WITHOUT waiting for the response headers. Waiting for them
// deadlocks against an Xray server: it only has downlink bytes to send once the
// session has received an uplink packet, so it withholds the response until the
// first upload arrives — while we withheld the first upload until the response
// arrived. Neither side moves and the reverse proxy in front (nginx/CDN) kills
// the request, surfacing as "504 Gateway Timeout" after its upstream timeout.
// Wire-reproduced against a VK-CDN → nginx → Xray path, where the reference
// client (sing-box-extended) works: its OpenStream likewise returns as soon as
// the connection is established (httptrace GotConn) and processes the response
// asynchronously. lx: SPEC 002.
func (c *Client) dialPacketUp(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease) (net.Conn, error) {
	// lx: SPEC 077 for packet-up — the dial context bounds CONSTRUCTION, and
	// construction here is entirely synchronous. There is no upload pipe to
	// adopt (every Write is its own bounded POST) and the download response may
	// not arrive until the first uplink (the deadlock note above), so unlike
	// stream-one/stream-up there is no network event this dial can wait for.
	// What remains of the net.Dialer contract is the part the caller can
	// observe: a dial context cancelled before the dial returns must fail the
	// dial, not hand back a connection the caller is no longer waiting for.
	// Before this check the function ignored ctx outright (`_ = ctx`), so an
	// already-reusable XMUX connection made a pre-cancelled dial return a conn
	// as if it had succeeded. The slot DialContext took is returned by its error
	// path exactly once (release.release is sync.Once-guarded), so this failure
	// leaves the pooled connection's openUsage at zero.
	//
	// The residual race is net.Dialer's own, not something this check can close:
	// a cancel landing between ctx.Err() and the return is indistinguishable
	// from one landing an instruction after it, and net.Dialer documents the
	// same ("once successfully connected, any expiration of the context will not
	// affect the connection"). A conn that wins that race is not "merely looking
	// successful": the pending download GET and every upload POST ride connCtx
	// under the TRANSPORT lifetime (lx: SPEC 072), not the dial context, so it
	// stays usable and the caller's Close releases the slot.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// lx: SPEC 072 — conn-scoped request context (see dialStreamOne); the
	// download GET and every upload POST ride it, and Close/fail cancel it.
	connCtx, connCancel := context.WithCancel(c.transportContext())
	// Download stream: GET with the session id but no seq (downlink).
	downReq, err := c.newRequest(connCtx, http.MethodGet, sessionID, "", nil)
	if err != nil {
		connCancel()
		return nil, err
	}
	conn := newPacketConn(connCtx, c, sessionID, c.serverAddr, release)
	conn.cancel = connCancel
	// See dialStreamOne: a download response that arrives after the network moved is discarded at the
	// point it would be published (audit Q12).
	startGeneration := c.currentGeneration()
	go func() {
		downResp, err := xmuxClient.roundTrip(downReq)
		if err != nil {
			conn.fail(E.Cause(err, "open download"))
			return
		}
		if downResp.StatusCode != http.StatusOK {
			downResp.Body.Close()
			conn.fail(E.New("v2ray-xhttp: unexpected download status: ", downResp.Status))
			return
		}
		if c.currentGeneration() != startGeneration {
			downResp.Body.Close()
			conn.fail(staleGenerationError{})
			return
		}
		conn.setupReader(downResp.Body, nil)
	}()
	return conn, nil
}

// lx:begin 050 deadline-support (SPECS/TASKS/050)
//
// A streamed body is an io.Pipe: a Write blocks until the HTTP layer reads it.
// Since SPEC 077 the dial does not return before that reader exists, but a node
// can stop draining after the raise (dead peer behind a live front, exhausted
// h2 flow-control window) and park a Write just the same. io.Pipe has no
// deadlines of its own, but CloseWithError releases a pending Write instantly —
// so a deadline is a timer that closes the pipe with os.ErrDeadlineExceeded.
// Without this the blocked goroutine is unkillable and outlives box shutdown;
// see the task for the field evidence.
//
// The read side is a late-bound response body, so it cannot be closed before it
// exists. Read therefore waits on `dead` alongside `created`, and an expired
// read deadline closes `dead` rather than touching the reader.
// The pipe is broken from the READ half on purpose: io.Pipe hands a writer only
// ErrClosedPipe for an error set via PipeWriter.CloseWithError (writeCloseError
// prefers rerr, and werr suppresses it), so closing the write half would lose
// os.ErrDeadlineExceeded. Closing the read half sets rerr, which the blocked
// Write does surface.
type writeDeadline struct {
	access sync.Mutex
	reader *io.PipeReader
	timer  *time.Timer
}

// set arms (or re-arms) the write deadline. A zero time clears it; a time in the
// past fires immediately, matching net.Conn semantics.
func (d *writeDeadline) set(t time.Time) error {
	d.access.Lock()
	defer d.access.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if t.IsZero() || d.reader == nil {
		return nil
	}
	if delay := time.Until(t); delay <= 0 {
		d.reader.CloseWithError(os.ErrDeadlineExceeded)
	} else {
		d.timer = time.AfterFunc(delay, func() {
			d.reader.CloseWithError(os.ErrDeadlineExceeded)
		})
	}
	return nil
}

// stop releases the timer; called from Close so an armed deadline cannot outlive
// the conn.
func (d *writeDeadline) stop() {
	d.access.Lock()
	defer d.access.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

// readDeadline unblocks a pending Read by closing `dead`. Read observes it both
// while waiting for the late-bound reader and while blocked in reader.Read —
// the latter needs the reader closed too, which the owner does via onExpire.
type readDeadline struct {
	access  sync.Mutex
	dead    chan struct{}
	expired bool
	timer   *time.Timer
	// generation identifies the currently armed deadline. set/stop advance it
	// before stopping the old timer, because Stop does not wait for a callback
	// that has already begun: such a callback must observe the mismatch and
	// leave a replacement or a cleared deadline alone.
	generation uint64
	onExpire   func()
}

func newReadDeadline(onExpire func()) *readDeadline {
	return &readDeadline{dead: make(chan struct{}), onExpire: onExpire}
}

func (d *readDeadline) set(t time.Time) error {
	d.access.Lock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.generation++
	if t.IsZero() || d.expired {
		d.access.Unlock()
		return nil
	}
	var fire bool
	if delay := time.Until(t); delay <= 0 {
		fire = d.expireLocked()
	} else {
		generation := d.generation
		d.timer = time.AfterFunc(delay, func() { d.expireGeneration(generation) })
	}
	d.access.Unlock()
	// lx: SPEC 074 — onExpire runs OUTSIDE the lock. It closes the HTTP/2 response
	// body, which can block (h2 waits on its own machinery); holding `access`
	// across that call deadlocks every other user of this deadline — including
	// quic-go, which calls SetReadDeadline from Transport.Close on the very path
	// that is trying to expire. Observed live: a QUIC handshake over an xhttp hop
	// hung ~20-90 s with three goroutines stacked on this mutex.
	if fire {
		d.runOnExpire()
	}
	return nil
}

func (d *readDeadline) expireGeneration(generation uint64) {
	d.access.Lock()
	if generation != d.generation {
		d.access.Unlock()
		return
	}
	fire := d.expireLocked()
	d.access.Unlock()
	if fire {
		d.runOnExpire()
	}
}

// expireLocked marks the deadline expired and reports whether the caller now owns
// running onExpire (exactly once). The callback itself must run unlocked.
func (d *readDeadline) expireLocked() bool {
	if d.expired {
		return false
	}
	d.expired = true
	close(d.dead)
	return d.onExpire != nil
}

func (d *readDeadline) runOnExpire() {
	if d.onExpire != nil {
		d.onExpire()
	}
}

// isExpired reports whether the deadline has fired; dead is closed only by
// expireLocked, never by stop, so a stopped deadline reads as not expired.
func (d *readDeadline) isExpired() bool {
	select {
	case <-d.dead:
		return true
	default:
		return false
	}
}

func (d *readDeadline) stop() {
	d.access.Lock()
	defer d.access.Unlock()
	// Invalidate a callback that Stop cannot wait for (time.Timer.Stop only
	// reports that it lost the race; it does not join the callback). Clearing
	// a deadline advances the generation just like replacing it.
	d.generation++
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

// lx:end 050 deadline-support

// lateBoundClose is the termination intent shared by the three streamed conn
// types (stream-one, stream-up, packet-up).
//
// A download body can be bound after the caller closed the conn (or after a
// read deadline fired). Teardown marks this intent BEFORE it looks at
// `created`; binding closes `created` BEFORE it checks the intent. Those
// opposite orders leave no gap: either teardown sees the bound body, or the
// binding sees the intent and closes the body it just stored. The owner's
// closeBoundReader is sync.Once-guarded, so the body is closed exactly once.
type lateBoundClose struct {
	marked atomic.Bool
}

func (l *lateBoundClose) mark() {
	l.marked.Store(true)
}

func (l *lateBoundClose) isMarked() bool {
	return l.marked.Load()
}

// lx: SPEC 076 — per-conn breaker bookkeeping shared by the three conn kinds.
//
// localClosed marks teardown WE initiated (Close, expired read deadline): our
// own body-close wakes a blocked Read with an http2 "response body closed"
// error, and counting that as a remote failure would trip the breaker on
// perfectly healthy usage. It must be set BEFORE the reader is closed, so the
// woken Read already observes it.
type connBreaker struct {
	xmux        *xmuxRelease
	localClosed atomic.Bool
	readOK      atomic.Bool
}

// noteRead classifies one download-body read result for the pooled
// connection's breaker: the first successful read is the stream's proof of
// life (headers alone prove nothing — the field case behind SPEC 076 had
// 200-raises whose bodies died seconds later), a remote error counts against
// the connection. io.EOF (clean server finish) and local teardown are neutral.
func (b *connBreaker) noteRead(err error) {
	// localClosed is irreversible local teardown (upload failure, Close, or an
	// expired read deadline). Bytes returned by a body racing that teardown do
	// not prove the pooled connection healthy and must not clear a failure
	// streak already charged by the same connection's upload side.
	if b.localClosed.Load() {
		return
	}
	if err == nil {
		if !b.readOK.Swap(true) {
			b.xmux.noteSuccess()
		}
		return
	}
	if err != io.EOF && !b.localClosed.Load() {
		b.xmux.noteFailure()
	}
}

// outboundErr maps a read error for the caller. lx: SPEC 094 — our own
// Body.Close() (Close, expired read deadline) wakes a blocked Read with x/net's
// "http2: response body closed" (or net/http's "read on closed response
// body"); sing's IsClosedOrCanceled does not know those unexported sentinels,
// so the relay logged every normal teardown at ERROR. Under the localClosed
// gate the error becomes net.ErrClosed, or os.ErrDeadlineExceeded when it was
// the read deadline that closed the body (a timeout must stay a net.Error with
// Timeout() true for the callers that distinguish it, SPEC 050). io.EOF is
// left alone even under the gate: a clean server finish racing our Close is
// still a clean finish. Remote errors (StreamError) never see the gate armed
// and pass through untouched.
func (b *connBreaker) outboundErr(err error, deadline *readDeadline) error {
	if err == nil || err == io.EOF || !b.localClosed.Load() {
		return err
	}
	return b.localTeardownErr(deadline)
}

func (b *connBreaker) localTeardownErr(deadline *readDeadline) error {
	if deadline != nil && deadline.isExpired() {
		return os.ErrDeadlineExceeded
	}
	return net.ErrClosed
}

// streamConn is a net.Conn whose write side is the upload pipe and whose read
// side is a late-bound response body (download). It mirrors the late-binding
// pattern of v2rayhttp.HTTP2Conn but is self-contained here.
type streamConn struct {
	// xmux releases this stream's pooled connection when the conn closes.
	xmux *xmuxRelease
	// breaker classifies read results and local teardown (lx: SPEC 076).
	breaker connBreaker
	// teardown is the termination intent a late-bound response body must see.
	teardown    lateBoundClose
	writer      *io.PipeWriter
	reader      io.ReadCloser
	created     chan struct{}
	readerErr   error
	serverAddr  M.Socksaddr
	closeOnce   sync.Once
	readerClose sync.Once
	// lx: 050 — deadlines; without them a blocked Write/Read is unkillable.
	writeDeadline writeDeadline
	readDeadline  *readDeadline
	// cancel kills the conn-scoped request context (lx: SPEC 072); set by the
	// dial, invoked by Close and fail.
	cancel context.CancelFunc
}

func newStreamConn(reader *io.PipeReader, writer *io.PipeWriter, serverAddr M.Socksaddr, xmux *xmuxRelease) *streamConn {
	conn := &streamConn{
		xmux:       xmux,
		breaker:    connBreaker{xmux: xmux},
		writer:     writer,
		created:    make(chan struct{}),
		serverAddr: serverAddr,
	}
	conn.writeDeadline.reader = reader
	// lx: 050 — an expired read deadline must also close an already-bound reader,
	// otherwise Read stays blocked inside reader.Read.
	conn.readDeadline = newReadDeadline(conn.expireReadDeadline)
	return conn
}

func (c *streamConn) setupReader(reader io.ReadCloser, err error) {
	c.reader = reader
	c.readerErr = hideTransportError(err) // lx: SPEC 082, 104
	close(c.created)
	// Ordinary Close may have happened while there was no body to close yet.
	// It set the intent before looking at `created`; binding closed `created`
	// before checking the intent, so at least one side always finds the other.
	if c.teardown.isMarked() {
		c.closeBoundReader()
	}
	// A response body that arrives after the read deadline was declared expired
	// still belongs to this conn. Close it (and reclaim the pooled slot) at the
	// binding edge; otherwise Read keeps returning the timeout while the body
	// and its xmux usage have no owner left to release them.
	if c.readDeadline != nil && c.readDeadline.isExpired() {
		c.closeBoundReader()
		c.expireReadDeadline()
	}
}

// closeBoundReader closes the bound download body at most once. Callers have
// observed c.created closed, which is the happens-before edge for c.reader.
func (c *streamConn) closeBoundReader() {
	select {
	case <-c.created:
		c.readerClose.Do(func() {
			if c.reader != nil {
				_ = c.reader.Close()
			}
		})
	default:
	}
}

// expireReadDeadline is irreversible, one-shot teardown: the deadline has
// expired, so the receive side cannot become usable again by extending it. It
// closes any already-bound body and releases the xmux usage exactly once even
// when a late body is bound afterwards (setupReader repeats this call).
func (c *streamConn) expireReadDeadline() {
	c.breaker.localClosed.Store(true) // our teardown, not a remote failure
	_ = c.Close()
}

// fail marks the raise failed (lx: SPEC 072): it binds the error for readers
// AND breaks the upload pipe from the read half, so a Write blocked on (or
// arriving at) a pipe nobody will ever read surfaces the failure instead of
// hanging forever. Closing `created` alone is not enough: nothing wakes a
// parked pipe Write, and the field dump behind SPEC 072 is a VLESS handshake
// Write that hung 38 minutes exactly that way. Since SPEC 077 a raise that
// fails before adoption also fails the dial itself (awaitRaise reads the error
// bound here), but a raise can still fail after the conn was handed up — a
// pooled connection answering the upload late, a non-200 that arrives after
// the first write. The conn context and the pooled connection are released
// here too, because the error path has no guaranteed Close: sing-vmess early
// dials return the conn together with the write error and callers drop it.
func (c *streamConn) fail(err error) {
	c.breaker.localClosed.Store(true)
	c.teardown.mark()
	c.setupReader(nil, err)
	c.writeDeadline.reader.CloseWithError(err)
	if c.cancel != nil {
		c.cancel()
	}
	c.xmux.release()
}

func (c *streamConn) Read(b []byte) (int, error) {
	// Always synchronise on created before touching reader/readerErr: the RoundTrip
	// goroutine writes them before close(created), so the receive is the happens-
	// before edge. The old `if c.reader == nil` fast path read reader unsynchronised
	// (a data race, -race flagged it) for no gain — a receive on an already-closed
	// channel is effectively free (SPEC 022 #7).
	//
	// lx: 050 — also wait on the read deadline: until RoundTrip binds the reader
	// there is nothing to close, so an expired deadline can only be observed here.
	select {
	case <-c.created:
	case <-c.readDeadline.dead:
		return 0, os.ErrDeadlineExceeded
	}
	// When both channels are already closed, select chooses either case at
	// random. A body that arrived after the deadline was declared expired must
	// not turn that coin flip into a successful (or blocking) read past it.
	if c.readDeadline.isExpired() {
		return 0, os.ErrDeadlineExceeded
	}
	if c.readerErr != nil {
		return 0, c.readerErr
	}
	n, err := c.reader.Read(b)
	c.breaker.noteRead(err)                                                  // lx: SPEC 076
	return n, c.breaker.outboundErr(hideTransportError(err), c.readDeadline) // lx: SPEC 082, 094, 104 — after noteRead: the breaker classifies the raw error
}

func (c *streamConn) Write(b []byte) (int, error) {
	return c.writer.Write(b)
}

// CloseWrite ends the upload half (the request body reaches EOF) while the
// response body remains readable. Closing the whole conn here would drop the
// server's answer that the peer is still entitled to send after our FIN.
func (c *streamConn) CloseWrite() error {
	c.writeDeadline.stop()
	return c.writer.Close()
}

func (c *streamConn) Close() error {
	c.closeOnce.Do(func() {
		c.breaker.localClosed.Store(true) // lx: SPEC 076 — before closing the reader
		c.teardown.mark()
		// lx: 050 — drop armed timers first so neither can fire on a closed conn.
		c.writeDeadline.stop()
		c.readDeadline.stop()
		c.writer.Close()
		c.closeBoundReader()
		// lx: SPEC 072 — kill the conn-scoped request context so a pending or
		// live RoundTrip cannot outlive the conn.
		if c.cancel != nil {
			c.cancel()
		}
		// lx: 059 — release the pooled connection last, once nothing reads it.
		c.xmux.release()
	})
	return nil
}

func (c *streamConn) LocalAddr() net.Addr  { return M.Socksaddr{} }
func (c *streamConn) RemoteAddr() net.Addr { return c.serverAddr }

// lx: 050 — real deadlines (were os.ErrInvalid): a Write into an unread upload
// pipe is otherwise unkillable and survives box shutdown.
func (c *streamConn) SetDeadline(t time.Time) error {
	if err := c.readDeadline.set(t); err != nil {
		return err
	}
	return c.writeDeadline.set(t)
}

func (c *streamConn) SetReadDeadline(t time.Time) error  { return c.readDeadline.set(t) }
func (c *streamConn) SetWriteDeadline(t time.Time) error { return c.writeDeadline.set(t) }

// NeedAdditionalReadDeadline stays true even though SetReadDeadline now works:
// the read deadline here is one-shot (it closes the late-bound body to break a
// pending Read) and does not restore the conn for a later read, which is what
// net.Conn semantics and deadline.NewConn provide. The escape this task needs is
// on the write side, so keep the wrapper rather than claim semantics we lack.
func (c *streamConn) NeedAdditionalReadDeadline() bool { return true }

// splitConn pairs an already-open download reader with an upload pipe (stream-up
// mode). The download body is ready immediately; the upload POST is driven by
// the caller in a goroutine.
type splitConn struct {
	// xmux releases this stream's pooled connection when the conn closes.
	xmux *xmuxRelease
	// breaker classifies read results and local teardown (lx: SPEC 076).
	breaker connBreaker
	// teardown is the termination intent a late-bound response body must see.
	teardown    lateBoundClose
	reader      io.ReadCloser
	created     chan struct{}
	readerErr   error
	writer      *io.PipeWriter
	serverAddr  M.Socksaddr
	closeOnce   sync.Once
	readerClose sync.Once
	// uploadRefusal is the explicit HTTP status verdict on the stream-up upload
	// POST (e.g. 403/400). It outranks the "download 200 raised the dial" state
	// for both directions: once observed, Read and Write return this cause.
	uploadRefusal atomic.Pointer[error]
	// lx: 050 — same unkillable-Write exposure as streamConn. The reader is
	// late-bound (see dialStreamUp), so an expired read deadline must handle
	// both the bound and the not-yet-bound case.
	writeDeadline writeDeadline
	readDeadline  *readDeadline
	// cancel kills the conn-scoped request context (lx: SPEC 072).
	cancel context.CancelFunc
}

func newSplitConn(uploadReader *io.PipeReader, writer *io.PipeWriter, serverAddr M.Socksaddr, xmux *xmuxRelease) *splitConn {
	conn := &splitConn{
		xmux:       xmux,
		breaker:    connBreaker{xmux: xmux},
		created:    make(chan struct{}),
		writer:     writer,
		serverAddr: serverAddr,
	}
	conn.writeDeadline.reader = uploadReader
	conn.readDeadline = newReadDeadline(conn.expireReadDeadline)
	return conn
}

// setupReader binds the download body (or its error) and releases blocked Reads.
func (c *splitConn) setupReader(reader io.ReadCloser, err error) {
	c.reader = reader
	c.readerErr = hideTransportError(err) // lx: SPEC 082, 104
	close(c.created)
	if c.uploadRefusalErr() != nil || c.teardown.isMarked() {
		c.closeBoundReader()
	}
	if c.readDeadline != nil && c.readDeadline.isExpired() {
		c.closeBoundReader()
		c.expireReadDeadline()
	}
}

func (c *splitConn) closeBoundReader() {
	select {
	case <-c.created:
		c.readerClose.Do(func() {
			if c.reader != nil {
				_ = c.reader.Close()
			}
		})
	default:
	}
}

func (c *splitConn) expireReadDeadline() {
	c.breaker.localClosed.Store(true)
	_ = c.Close()
}

func (c *splitConn) uploadRefusalErr() error {
	if value := c.uploadRefusal.Load(); value != nil {
		return *value
	}
	return nil
}

// rejectUpload handles an explicit server verdict on the upload POST. It wakes
// both directions, records the verdict before cancelling (so Read's context
// error cannot mask it), and releases the pooled slot without waiting for a
// caller Close. The refusal already fed the breaker through the actual xmux
// client's non-200 RoundTrip path.
func (c *splitConn) rejectUpload(err error) {
	if err == nil {
		return
	}
	c.breaker.localClosed.Store(true)
	c.uploadRefusal.CompareAndSwap(nil, &err)
	c.teardown.mark()
	c.uploadFailed(err)
	c.closeBoundReader()
	if c.cancel != nil {
		c.cancel()
	}
	c.xmux.release()
}

// fail marks the raise failed; see streamConn.fail (lx: SPEC 072). A dead
// download side kills the conn as a whole — VLESS can never read a response —
// so the upload pipe is broken too, freeing any writer parked on it.
func (c *splitConn) fail(err error) {
	c.breaker.localClosed.Store(true)
	c.teardown.mark()
	c.setupReader(nil, err)
	c.writeDeadline.reader.CloseWithError(err)
	if c.cancel != nil {
		c.cancel()
	}
	c.xmux.release()
}

// uploadFailed breaks the upload pipe from the READ half, so the blocked
// writer surfaces the actual upload error — a write-half CloseWithError hands
// the writer a bare ErrClosedPipe (io.Pipe's writeCloseError prefers rerr and
// suppresses werr; see the writeDeadline note). lx: SPEC 072.
func (c *splitConn) uploadFailed(err error) {
	c.breaker.localClosed.Store(true)
	c.teardown.mark()
	// A download body may already be bound here: setupReader's mark check ran
	// before this upload failure and will not run again. Close that bound
	// reader now (readerClose sync.Once makes it exactly once); a body that
	// binds later is closed by setupReader seeing the mark. Both binding orders
	// are therefore covered by the same teardown intent.
	c.closeBoundReader()
	c.writeDeadline.reader.CloseWithError(err)
}

func (c *splitConn) Read(b []byte) (int, error) {
	// Late-bound reader: synchronise on created, exactly as streamConn.Read does.
	select {
	case <-c.created:
	case <-c.readDeadline.dead:
		return 0, os.ErrDeadlineExceeded
	}
	if c.readDeadline.isExpired() {
		return 0, os.ErrDeadlineExceeded
	}
	if err := c.uploadRefusalErr(); err != nil {
		return 0, err
	}
	if c.readerErr != nil {
		return 0, c.readerErr
	}
	n, err := c.reader.Read(b)
	if refusal := c.uploadRefusalErr(); refusal != nil {
		return n, refusal
	}
	// A late body may return payload with a nil error after uploadFailed (or
	// another local teardown) already won. noteRead treats that success as
	// neutral, and the caller sees the same local teardown error as a Read
	// woken by our own body Close. Reads that finish before local teardown
	// still take the normal noteRead/outboundErr path.
	lateLocalTeardown := err == nil && c.breaker.localClosed.Load()
	c.breaker.noteRead(err) // lx: SPEC 076
	if lateLocalTeardown {
		return n, c.breaker.localTeardownErr(c.readDeadline)
	}
	return n, c.breaker.outboundErr(hideTransportError(err), c.readDeadline) // lx: SPEC 082, 094, 104 — after noteRead: the breaker classifies the raw error
}
func (c *splitConn) Write(b []byte) (int, error) {
	if err := c.uploadRefusalErr(); err != nil {
		return 0, err
	}
	n, err := c.writer.Write(b)
	if err != nil || n != len(b) {
		if refusal := c.uploadRefusalErr(); refusal != nil {
			return n, refusal
		}
	}
	return n, err
}

// CloseWrite ends the streamed upload POST body so the server sees upload EOF,
// without cancelling the separate download GET or closing its response body.
func (c *splitConn) CloseWrite() error {
	c.writeDeadline.stop()
	return c.writer.Close()
}

func (c *splitConn) Close() error {
	c.closeOnce.Do(func() {
		c.breaker.localClosed.Store(true) // lx: SPEC 076 — before closing the reader
		c.teardown.mark()
		// lx: 050 — drop armed timers before closing, as in streamConn.
		c.writeDeadline.stop()
		c.readDeadline.stop()
		c.writer.Close()
		// The reader may not be bound yet (see dialStreamUp); a pending
		// RoundTrip is torn down by the conn-context cancel below.
		c.closeBoundReader()
		// lx: SPEC 072 — kill the conn-scoped request context (aborts pending
		// download/upload RoundTrips).
		if c.cancel != nil {
			c.cancel()
		}
		// lx: 059 — release the pooled connection last, once nothing reads it.
		c.xmux.release()
	})
	return nil
}

func (c *splitConn) LocalAddr() net.Addr  { return M.Socksaddr{} }
func (c *splitConn) RemoteAddr() net.Addr { return c.serverAddr }

// lx: 050 — real deadlines (were os.ErrInvalid); see streamConn.
func (c *splitConn) SetDeadline(t time.Time) error {
	if err := c.readDeadline.set(t); err != nil {
		return err
	}
	return c.writeDeadline.set(t)
}

func (c *splitConn) SetReadDeadline(t time.Time) error  { return c.readDeadline.set(t) }
func (c *splitConn) SetWriteDeadline(t time.Time) error { return c.writeDeadline.set(t) }

// NeedAdditionalReadDeadline: see streamConn — the read deadline is one-shot.
func (c *splitConn) NeedAdditionalReadDeadline() bool { return true }

// packetConn implements packet-up: download is a GET response body, each Write
// is delivered as a sequential POST to "<path>/<sessionId>/<seq>".
//
// The reader is late-bound: dialPacketUp hands the conn up before the download
// response exists (see the deadlock note there), so Read waits on `created`
// until the RoundTrip goroutine binds either a body or an error.
type packetConn struct {
	ctx    context.Context
	client *Client
	// xmux is the pooled connection carrying every upload POST of this stream;
	// released when the conn closes.
	xmux *xmuxRelease
	// breaker classifies read results and local teardown (lx: SPEC 076).
	breaker connBreaker
	// teardown is the termination intent a late-bound response body must see.
	teardown       lateBoundClose
	sessionID      string
	reader         io.ReadCloser
	created        chan struct{}
	readerErr      error
	serverAddr     M.Socksaddr
	closeOnce      sync.Once
	readerClose    sync.Once
	readerCloseErr error
	closeErr       error
	// lx: XHTTP_OUTPERFORM — the uplink queue and its flusher. Writes are
	// buffered there and leave as POSTs that carry a full batch instead of one
	// write each.
	uplink *packetUplink
	// lx: 050 — a late-bound reader makes a read deadline mandatory: until the
	// response arrives there is no reader to close, so a stalled Read could only
	// be released here.
	readDeadline *readDeadline
	// cancel kills the conn-scoped request context (lx: SPEC 072): the pending
	// download RoundTrip and any in-flight upload POST die with the conn.
	cancel context.CancelFunc
}

func newPacketConn(ctx context.Context, client *Client, sessionID string, serverAddr M.Socksaddr, xmux *xmuxRelease) *packetConn {
	conn := &packetConn{
		ctx:        ctx,
		client:     client,
		xmux:       xmux,
		breaker:    connBreaker{xmux: xmux},
		sessionID:  sessionID,
		created:    make(chan struct{}),
		serverAddr: serverAddr,
	}
	conn.readDeadline = newReadDeadline(conn.expireReadDeadline)
	conn.uplink = newPacketUplink(conn)
	go conn.uplink.run()
	return conn
}

// setupReader binds the download body (or the error that replaces it) and
// releases readers blocked in Read. Mirrors streamConn.setupReader.
func (c *packetConn) setupReader(reader io.ReadCloser, err error) {
	c.reader = reader
	c.readerErr = hideTransportError(err) // lx: SPEC 082, 104
	close(c.created)
	if c.teardown.isMarked() {
		_ = c.closeBoundReader()
	}
	if c.readDeadline != nil && c.readDeadline.isExpired() {
		_ = c.closeBoundReader()
		c.expireReadDeadline()
	}
}

func (c *packetConn) closeBoundReader() error {
	select {
	case <-c.created:
		c.readerClose.Do(func() {
			if c.reader != nil {
				c.readerCloseErr = c.reader.Close()
			}
		})
		return c.readerCloseErr
	default:
		return nil
	}
}

func (c *packetConn) expireReadDeadline() {
	c.breaker.localClosed.Store(true) // our teardown, not a remote failure
	c.teardown.mark()
	if c.uplink != nil {
		// A read timeout is terminal here. Do not spend the normal Close drain
		// budget on an upload whose download side can no longer deliver.
		c.uplink.abort(os.ErrDeadlineExceeded)
	}
	_ = c.finishClose()
}

// fail marks the download raise failed; see streamConn.fail (lx: SPEC 072).
// Posts are still individual bounded requests rather than one long upload body,
// but the uplink queue is a pipe-shaped thing all the same: a writer parked on a
// full queue has to be released, and cancel makes any in-flight post fail now,
// so a dead session cannot keep posting into the void.
func (c *packetConn) fail(err error) {
	c.breaker.localClosed.Store(true)
	c.teardown.mark()
	c.setupReader(nil, err)
	// lx: XHTTP_OUTPERFORM — the session is dead: release writers parked on a full
	// queue instead of leaving them to the post timeout, then cancel so anything
	// in flight fails now.
	c.uplink.abort(err)
	if c.cancel != nil {
		c.cancel()
	}
	c.xmux.release()
}

func (c *packetConn) Read(b []byte) (int, error) {
	// Synchronise on created before touching reader/readerErr — the RoundTrip
	// goroutine writes them before close(created), which is the happens-before
	// edge (same contract as streamConn.Read).
	select {
	case <-c.created:
	case <-c.readDeadline.dead:
		return 0, os.ErrDeadlineExceeded
	}
	if c.readDeadline.isExpired() {
		return 0, os.ErrDeadlineExceeded
	}
	if c.readerErr != nil {
		return 0, c.readerErr
	}
	n, err := c.reader.Read(b)
	c.breaker.noteRead(err)                                                  // lx: SPEC 076
	return n, c.breaker.outboundErr(hideTransportError(err), c.readDeadline) // lx: SPEC 082, 094, 104 — after noteRead: the breaker classifies the raw error
}

// Write queues b for delivery on the uplink and returns once it is buffered.
//
// lx: XHTTP_OUTPERFORM — this used to be one HTTP POST per write, synchronously:
// Write returned only after its POST's response headers arrived. That made every
// write cost a round trip plus sc_min_posts_interval_ms (default 30 ms) and
// capped a stream at (bytes per write)/30 ms. See packetUplink for the measured
// before/after and for why the reference client does not behave this way.
//
// The buffer is bounded: a writer whose bytes would exceed the bound waits for
// the flusher to drain, so a stalled path still becomes backpressure here rather
// than unbounded memory. Close drains what is queued before it tears the session
// down, so a buffered tail is not lost by a caller that writes and immediately
// closes — which is exactly what a relay does with the last bytes of a request.
func (c *packetConn) Write(b []byte) (int, error) {
	return c.uplink.write(b)
}

// lx: XHTTP_OUTPERFORM — packet-up upload batching.
//
// packet-up turned every Write into its own HTTP POST: build the request, round
// trip, drain the response, repeat. The reference client does not. It hands the
// bytes to an in-process pipe and drains that pipe into posts, so one POST
// carries every byte that has queued up, up to sc_max_each_post_bytes. The
// difference is not cosmetic:
//
//   - sc_min_posts_interval_ms (default 30) is a floor between POST STARTS. At
//     one post per write, that floor caps a stream at (bytes per write)/30 ms.
//   - Every write also paid a full round trip of its own, because Write returned
//     only once the POST had been answered.
//   - A protocol handshake is two writes (header, then first payload), so
//     opening a proxied connection cost two posts, the second one behind the
//     interval.
//
// MEASURED on this repository's host, Xray v26.9.30 as the server, TLS over
// HTTP/2, packet-up, one stream, three repetitions, medians:
//
//	                      before        reference
//	upload                2.12 MB/s     22.86 MB/s
//	connection setup      31.3 /s       586 /s
//	download (unaffected) 137 MB/s      136 MB/s
//
// Download is listed because it is the control: packet-up's downlink is a single
// GET response body and never had this problem, so a change that moved download
// would be measuring something else.
//
// Wire compatibility is unaffected: posts are still sequential, still carry a
// monotonic seq, and the server's reorder buffer is what reassembles them. What
// changes is how many bytes ride in one post.
//
// Failure semantics, stated because buffering changes where they are observed:
// a failed post stops the flusher and is reported by every later Write (the
// bytes it carried are lost with it — a stream cannot pretend otherwise, and
// the reference behaves the same way, interrupting its upload pipe and stopping
// the posts). Those bytes, and the queue behind them, are booked as
// AbandonedBytes and released in the same step, so the ledger zeroes to
// "delivered + lost" rather than holding a queue nothing will post. It does NOT
// close the session by itself: the download half may be perfectly healthy, so
// teardown stays with the caller, whose Close releases the pooled slot exactly
// once. A post failure is therefore never silent, and never leaves a sequence
// that continues past the hole.
type packetUplink struct {
	conn *packetConn
	// budget is the transport-wide shared pool this stream draws from (see
	// uplink_budget.go). It is nil for a Client that was assembled without one,
	// which keeps the per-stream bound as the only limit — the same convention
	// the resource guard uses for "no guard, old path".
	budget *sharedUplinkBudget

	access sync.Mutex
	// work wakes the flusher: a writer appended bytes, a POST settled, the queue
	// failed, or Close ran. It replaces the old notEmpty cond because the flusher
	// now also has to wake on COMPLETIONS, not only on writes — one cond for every
	// state change the flusher inspects is what keeps the loop's wait simple.
	work *sync.Cond
	// wakeCh is the write path's wait primitive: broadcastWake closes it and
	// installs a fresh one, so every writer waiting on the previous channel wakes
	// at once. It exists instead of a sync.Cond on access because the pool must be
	// able to wake readers without taking access from a writer that already holds
	// a different uplink's lock (see the lock-order note in uplink_budget.go).
	wakeMu sync.Mutex
	wakeCh chan struct{}
	// pending holds the bytes accepted from Write and not yet handed to a POST.
	// It is a byte queue rather than a list of write-sized slices so that a
	// batch is a subslice of it: no copy is made on the way to the wire.
	pending []byte
	// pendingAlloc is the allocation ledger's ownership record for the array
	// behind pending (see packetup_alloc.go). Every live POST holds its own
	// reference to the array it reads, so the array cannot be released while a
	// POST is still building a request over it.
	pendingAlloc *packetUpAllocation
	// maxPending bounds the queue. A writer that would exceed it waits, so a
	// stalled path applies backpressure instead of growing memory without limit.
	// The shared budget bounds the SUM across streams; this bounds one.
	maxPending int
	// inflightLimit is how many POSTs may overlap (lx: P3 X04). 1 — the default
	// and the fallback — is the sequential flusher: one POST's complete response
	// is awaited before the next batch is taken.
	inflightLimit int
	closed        bool
	err           error
	done          chan struct{}
	// postCtx is the parent of every in-flight POST's own timeout context. Failing
	// or aborting the uplink cancels it, so overlapping POSTs stop at once instead
	// of each running out its 15 s bound.
	postCtx     context.Context
	cancelPosts context.CancelFunc

	// Packet-up uploads can outlive the pooled client chosen for the dial by
	// its request budget or reusable window. uploadCurrent is the client whose
	// request slot the next POST will try to reserve; old non-original clients
	// stay alive until their last in-flight POST settles. Guarded by uploadMu,
	// never by access (reserveUploadRequest can wait in the pool while holding
	// only uploadMu).
	uploadMu      sync.Mutex
	uploadCurrent *packetUploadClient
	uploadClients map[*packetUploadClient]struct{}
	uploadStopped bool

	// seq and lastPost are properties of the POST stream, not of one write.
	seq      uint64
	lastPost time.Time
	// lastAppend is when bytes last entered the queue; the flusher uses it to
	// tell "the burst is over" from "more is coming".
	lastAppend time.Time

	// Accounting for the byte budget. These are read only under access, so a
	// snapshot is one consistent moment rather than a set of separately current
	// reads. PendingBytes is the LOGICAL queued count; RetainedCapacity is the
	// capacity of the array the queue holds, which can be larger than the payload and
	// is reported separately rather than presented as footprint. InFlightBytes is
	// the sum of the slices the live POSTs own: they have left the queue but their
	// arrays are still alive, so a reader must look at AllocatedCapacity (which
	// counts both) to know what the stream retains.
	inFlightBytes int
	// inFlight is how many POSTs currently own a slice. inFlightBytes is their
	// total payload; together they are the window the bound limits.
	inFlight int
	// High-water marks are for tests and diagnosis: they answer "what was the
	// worst moment", which a snapshot after the burst cannot.
	pendingHighWater  int
	inFlightHighWater int
	acceptedBytes     uint64
	postedBytes       uint64
	// abandonedBytes is the third bucket of the ledger: accepted bytes that a
	// POST will never deliver — the slice a failed post carried, plus whatever
	// was still queued when the uplink failed or was aborted. Without it
	// accepted > posted + pending + in-flight is an unexplained remainder: the
	// bytes the failure destroyed would be invisible to diagnosis, and the
	// queue the failure stranded would still be reported as pending although
	// nothing will ever post it.
	abandonedBytes uint64
}

// packetUplinkStats is a consistent snapshot of the uplink's byte accounting.
//
// Every snapshot satisfies
//
//	AcceptedBytes == PostedBytes + AbandonedBytes + PendingBytes + InFlightBytes
//
// That identity is the whole point of the struct: a bucket missing from it is a
// place where bytes can be silently lost (abandoned) or double counted, and
// only the sum can tell "this stream delivered its bytes" from "this stream
// accepted bytes nothing will ever deliver".
type packetUplinkStats struct {
	MaxPending        int
	PendingBytes      int
	InFlightBytes     int
	InFlightPosts     int
	RetainedCapacity  int
	PendingHighWater  int
	InFlightHighWater int
	AcceptedBytes     uint64
	PostedBytes       uint64
	AbandonedBytes    uint64
	// SharedHeldBytes is what this stream holds in the transport-wide shared
	// pool, and it must equal PendingBytes+InFlightBytes while a pool is in use:
	// the two numbers are one charge seen from two owners. Zero means the uplink
	// was built without a shared pool, so the per-stream bound is the only one.
	SharedHeldBytes int
	// AllocatedCapacity is what this stream's queue ARRAYS hold in the allocation
	// ledger: the capacity the stream retains, which can exceed
	// PendingBytes+InFlightBytes when a batch's suffix still references the array the
	// POST is reading, and can exceed RetainedCapacity when the POST holds an array
	// the queue has already stopped using. Zero means no shared pool.
	AllocatedCapacity int
}

// stats reads the accounting under the queue lock.
func (u *packetUplink) stats() packetUplinkStats {
	u.access.Lock()
	defer u.access.Unlock()
	// The array's capacity, not cap(pending): cap() of a re-sliced queue shrinks as
	// batches leave the front, which would under-report exactly the retention this
	// field exists to expose (the audit's P1-B).
	retained := 0
	if u.pendingAlloc != nil {
		retained = u.pendingAlloc.capacity
	}
	// held() and allocatedFor() take the pool's own lock, which is always ordered
	// AFTER this one (see uplink_budget.go), so snapshotting both here is safe and
	// gives one consistent pair.
	held := u.budget.held(u)
	allocated := u.budget.allocatedFor(u)
	return packetUplinkStats{
		MaxPending:        u.maxPending,
		PendingBytes:      len(u.pending),
		InFlightBytes:     u.inFlightBytes,
		InFlightPosts:     u.inFlight,
		RetainedCapacity:  retained,
		PendingHighWater:  u.pendingHighWater,
		InFlightHighWater: u.inFlightHighWater,
		AcceptedBytes:     u.acceptedBytes,
		PostedBytes:       u.postedBytes,
		AbandonedBytes:    u.abandonedBytes,
		SharedHeldBytes:   held,
		AllocatedCapacity: allocated,
	}
}

const (
	// packetUpGatherQuiet is how long the queue must go untouched before the
	// flusher stops waiting and posts what it has.
	//
	// It exists because a post's size sets the stream's rate: the anti-burst
	// interval is a floor between post STARTS, so throughput is
	// (bytes per post)/interval. A flusher that posts the instant it wakes sends
	// whatever happened to be queued at that moment, and MEASURED, that costs
	// real throughput: with the window, upload runs 26.1-27.8 MB/s; with the
	// window removed and everything else identical, 23.3 MB/s. The window is
	// what lets a post fill toward sc_max_each_post_bytes before it leaves.
	//
	// The wait ends when the writer stops, so a burst of any length is captured
	// whole, and packetUpGatherCap bounds it so a producer that never pauses
	// cannot starve the post.
	//
	// It is NOT what fixes connection setup — see the seq<=1 exemption in
	// nextPostDelay. A window cannot do that job on this host: the monotonic
	// clock ticks at roughly 500 us, so "idle for 250 us" comes down to which
	// side of a tick the write landed on (measured: a two-write handshake
	// coalesced at gaps of 0/250us/1ms and did not at 100us/500us/2ms).
	packetUpGatherQuiet = 250 * time.Microsecond
	// packetUpGatherCap bounds the wait, so a producer that never pauses cannot
	// starve the post: after this, whatever is queued goes.
	packetUpGatherCap = 2 * time.Millisecond
	// packetUpGatherTick is the polling step of the quiet wait. Polling rather
	// than arming a timer per write keeps the write path free of timers.
	packetUpGatherTick = 50 * time.Microsecond
	// packetUpGatherBypass is the queue depth at which the flusher stops
	// gathering: bulk data is already flowing, and waiting would only delay it.
	packetUpGatherBypass = 64 * 1024
	// packetUpDrainTimeout bounds how long Close waits for queued bytes to leave.
	// A healthy post drains in one round trip; a wedged one is already bounded by
	// packetUpPostTimeout (15 s), which is far too long to hold a relay's Close.
	packetUpDrainTimeout = 3 * time.Second
	// packetUpPendingFloor and packetUpPendingCeiling bound the queue when the
	// configured sc_max_each_post_bytes is unusually small or large.
	packetUpPendingFloor   = 64 * 1024
	packetUpPendingCeiling = 8 * 1024 * 1024
	// packetUpMaxInflightPosts bounds sc_max_inflight_posts. Overlapping POSTs are
	// a throughput knob, not a queue: each live POST costs one HTTP stream and one
	// response, and the server's reorder buffer is what absorbs the completion
	// order, so the window stays small and the default stays serial. The window is
	// only meaningful on multiplexed carriers; HTTP/1.1 forces it to 1 in
	// newPacketUplink (TP-P1-03).
	packetUpMaxInflightPosts = 8
)

// packetUpPendingBound returns the per-stream queue bound for the configured
// sc_max_each_post_bytes.
//
// Two posts' worth of bytes: one batch can be in flight while the next
// accumulates, and a producer faster than the path still blocks instead of
// buffering without bound. The floor and ceiling keep an unusually small or large
// configured post size from turning the queue into a trickle or a reservoir.
//
// This is the PER-STREAM bound. The transport-wide bound is the shared pool in
// uplink_budget.go, which charges the same logical bytes and keeps the sum across
// streams bounded; both apply at once.
func packetUpPendingBound(meta metaConfig) int {
	bound := meta.scMaxEachPostBytes.max * 2
	if bound < packetUpPendingFloor {
		bound = packetUpPendingFloor
	}
	if bound > packetUpPendingCeiling {
		bound = packetUpPendingCeiling
	}
	return bound
}

func newPacketUplink(conn *packetConn) *packetUplink {
	uplink := &packetUplink{
		conn:   conn,
		budget: conn.client.budget,
		done:   make(chan struct{}),
		wakeCh: make(chan struct{}),
	}
	uplink.work = sync.NewCond(&uplink.access)
	uplink.maxPending = packetUpPendingBound(conn.client.meta)
	uplink.inflightLimit = conn.client.meta.scMaxInflightPosts
	uplink.uploadCurrent = &packetUploadClient{release: conn.xmux, original: true}
	uplink.uploadClients = map[*packetUploadClient]struct{}{uplink.uploadCurrent: {}}
	// TP-P1-03 (X04): sc_max_inflight_posts is a window over MULTIPLEXED streams. HTTP/1.1 has
	// no multiplexing: http.Transport opens a separate TCP connection for every concurrent
	// exchange, so a window above 1 would not overlap POSTs on one connection - it would open
	// several, which is a different (and unconfigured) resource shape. The reference keeps the
	// packet-up upload serial on H1, so the window is forced to 1 there.
	if conn.client.httpVersion == httpVersion11 {
		uplink.inflightLimit = 1
	}
	if uplink.inflightLimit < 1 {
		uplink.inflightLimit = 1
	}
	uplink.postCtx, uplink.cancelPosts = context.WithCancel(conn.ctx)
	// Register before the flusher starts and before any writer can charge: the
	// pool's per-stream totals are keyed by this pointer.
	uplink.budget.register(uplink)
	return uplink
}

// broadcastWake wakes every writer parked on this uplink. The channel is closed
// and replaced, so all waiters wake together; a waiter that captured the previous
// channel cannot miss an event that happened after it captured it.
func (u *packetUplink) broadcastWake() {
	u.wakeMu.Lock()
	close(u.wakeCh)
	u.wakeCh = make(chan struct{})
	u.wakeMu.Unlock()
}

// currentWake returns the channel the next wait should park on. It must be called
// BEFORE the state that would make the writer wait is read, so an event landing in
// between closes the captured channel instead of being lost.
func (u *packetUplink) currentWake() <-chan struct{} {
	u.wakeMu.Lock()
	defer u.wakeMu.Unlock()
	return u.wakeCh
}

// takeBudget takes a logical admission from the shared pool, or admits the whole
// request when the uplink has no pool (per-stream bound only). The grant says which
// pool paid for it, so it can be handed back exactly (releaseGrant) if the matching
// array capacity cannot be reserved.
func (u *packetUplink) takeBudget(want int, small bool, openLeft int) uplinkGrant {
	if u.budget == nil {
		return uplinkGrant{main: want}
	}
	return u.budget.take(u, want, small, openLeft)
}

// releaseBudgetLocked returns n charged bytes to the pools. Caller holds u.access;
// the pool's lock is always taken after it.
func (u *packetUplink) releaseBudgetLocked(n int) {
	if u.budget != nil && n > 0 {
		u.budget.release(u, n)
	}
}

// finishBudget detaches the stream from the pool: the flusher has exited, so
// nothing it held can still be posted. Any charge still held is a defect and the
// pool counts it as leftover rather than silently dropping it.
func (u *packetUplink) finishBudget() {
	if u.budget == nil {
		return
	}
	u.budget.unregister(u)
}

// write appends b to the queue, waiting while the queue is full or while the
// transport's shared byte pool has nothing left to charge.
//
// # Why the bound is inside ONE write, not only between writes
//
// The queue is a byte budget, not a slice of caller-sized writes. A Write larger
// than the whole budget is appended IN CHUNKS: the loop accepts what fits, signals
// the flusher, and waits for room before taking the next chunk. The queue
// therefore never holds more than maxPending, and the call still returns the full
// length once every byte has been accepted - so callers that treat a short write
// as an error keep working.
//
// The old shape accepted a whole oversized write whenever the queue happened to be
// empty, which meant a single large Write could sit in memory regardless of
// maxPending: the bound was real for many small writes and fictional for one
// large one.
//
// # Three bounds, one admission
//
// A chunk is admitted by the logical pool FIRST (takeBudget), then its array capacity is
// reserved, then the bytes are appended - all in one critical section. If the capacity
// reservation fails, the admission is handed back exactly (releaseGrant) before the
// writer parks. That order is deliberate: the earlier shape reserved the array first,
// so a writer waiting for the main pool could park on an empty 64 KiB array, and a dozen
// of those filled the allocation ledger and starved a new stream's opening of the 4 KiB
// it needed. A grant now never survives a wait, so a waiting writer holds no memory.
//
// The pool is the transport-wide bound; maxPending stays the per-stream one, and the
// stream still stops at whichever binds first.
//
// Which of the pool's three ledgers a chunk draws on is decided here, from the
// flow's state at the grant: the main pool for bulk, the control pool while the
// flow is still opening (the only writes that can make a server answer), and the
// short-flow reserve for a small write body. The split matters because the control
// headroom is a guarantee for the NEXT stream's first packet, so no single flow may
// spend all of it — see uplink_budget.go. A control grant also lets its array use the
// allocation reserve, so the guarantee survives a data-saturated capacity ledger.
func (u *packetUplink) write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	// Opening eligibility is decided from the FLOW's state, not only the write size: a
	// stream that has already written past its opening is a bulk flow even when the
	// caller hands it 8 KiB at a time. See packetUpReserveOpeningBytes.
	written := 0
	for {
		u.access.Lock()
		wake := u.currentWake()
		if u.err != nil {
			err := u.err
			u.access.Unlock()
			// Leaving without a charge: do not keep a dead stream at the head of
			// the pool's queue.
			u.budget.withdraw(u)
			return written, err
		}
		if u.closed {
			u.access.Unlock()
			u.budget.withdraw(u)
			return written, net.ErrClosed
		}
		small := len(b) <= packetUpSmallWrite && u.acceptedBytes < packetUpReserveOpeningBytes
		// openLeft bounds what this grant may draw from the opening guarantee (the
		// control pool). It is read from the flow's CURRENT accepted bytes, so a
		// single oversized write and a run of chunks obey the opening budget alike:
		// neither can draw more control than the opening it belongs to. See the
		// P1-A note in uplink_budget.go.
		openLeft := 0
		if small {
			if left := packetUpReserveOpeningBytes - int(u.acceptedBytes); left > 0 {
				openLeft = left
			}
		}
		available := u.maxPending - len(u.pending)
		if available == 0 {
			// The stream's OWN queue is the limit right now, not the pool. Leave
			// the pool's line while parked: a stream whose POST is wedged must not
			// hold the pool's head against streams that could use the capacity it
			// is not asking for.
			u.access.Unlock()
			u.budget.withdraw(u)
			select {
			case <-wake:
			case <-u.done:
			}
			continue
		}
		want := len(b) - written
		if want > available {
			want = available
		}
		// No single array needs to be larger than everything the logical pools can
		// charge: a stream whose append is bigger than that queues the rest in later
		// chunks, and this cap is what keeps one stream's array inside the allocation
		// ledger's bound (see packetup_alloc.go).
		if maxArray := u.budget.maxArrayBytes(); maxArray > 0 && want > maxArray {
			want = maxArray
		}
		// Logical admission FIRST, capacity reservation second: see the note above the
		// loop. A grant that cannot get its array is handed straight back (releaseGrant)
		// before this writer parks, so a bulk writer waiting for the main pool holds no
		// array at all - the dual-budget defect where 12 bulk waiters parked on 768 KiB
		// of empty arrays and starved the next stream's opening.
		grant := u.takeBudget(want, small, openLeft)
		granted := grant.total()
		// The array's capacity class comes from the WRITE's eligibility, not from which
		// logical pool happened to grant the bytes: an opening write admitted by the main
		// pool is still an opening and may use the control allocation reserve. Classifying
		// it by `grant.control > 0` is what made a 1 KiB opening fail the last data
		// granule while 126 KiB of control reserve sat unused.
		if granted > 0 && !u.ensureQueueCapacityLocked(granted, small) {
			u.budget.releaseGrant(u, grant)
			// reserveAllocation registered this stream as an allocation waiter. It
			// must STAY registered: that list is how a capacity release reaches this
			// writer's wake channel.
			//
			// It must, however, give up the MAIN pool's head: only the head may draw
			// on the main pool, and this writer has just returned what it drew.
			// Holding the head while waiting for an array would stall the writers
			// behind it, whose progress is what frees the arrays it waits for.
			u.budget.yieldMainWaiter(u)
			granted = 0
			u.access.Unlock()
			select {
			case <-wake:
			case <-u.done:
			}
			continue
		}
		if granted > 0 {
			u.pending = append(u.pending, b[written:written+granted]...)
			written += granted
			u.acceptedBytes += uint64(granted)
			if len(u.pending) > u.pendingHighWater {
				u.pendingHighWater = len(u.pending)
			}
			u.lastAppend = timeNow()
			u.work.Signal()
		}
		complete := written == len(b)
		u.access.Unlock()
		if granted > 0 {
			// A grant may have moved the pool's head (the granted stream left the
			// waiters list), so the next waiter has to be told to look again.
			u.budget.wakeWaiters()
		}
		if complete {
			return written, nil
		}
		if granted > 0 {
			// Progress was made: look again before parking. A grant only takes
			// what was available at that instant, and a partial grant leaves this
			// writer OUT of the pool's waiters list — parking here would make the
			// rest of this write depend on a wake-up addressed to the other
			// waiters, which may never come.
			continue
		}
		// Wait for one of: a release/head change in the pool, room in this
		// stream's queue, or this stream's flusher exiting. The channel was
		// captured before any of those states was read, so an event that lands
		// between the read and the wait closes the channel instead of being lost.
		select {
		case <-wake:
		case <-u.done:
		}
	}
}

// gather waits for the writer to pause before the batch is taken: the burst is
// over once the queue has gone untouched for packetUpGatherQuiet, and
// packetUpGatherCap bounds the wait so a producer that never pauses cannot
// starve the post.
func (u *packetUplink) gather() {
	deadline := time.Now().Add(packetUpGatherCap)
	for {
		u.access.Lock()
		idle := time.Since(u.lastAppend)
		size := len(u.pending)
		stalled := u.closed || u.err != nil
		u.access.Unlock()
		if stalled || size == 0 || size >= packetUpGatherBypass {
			return
		}
		if idle >= packetUpGatherQuiet || time.Now().After(deadline) {
			return
		}
		time.Sleep(packetUpGatherTick)
	}
}

// shouldGatherUpload decides whether the flusher should wait for the writer to
// pause before posting the batch it is looking at.
//
// The window exists to fill a post toward sc_max_each_post_bytes, because the
// anti-burst interval makes a post's size the stream's rate: for a queue in the
// middle band, a short wait usually buys a fuller post. Two bands skip it — a
// queue already deep enough that bulk is flowing, and the session's opening pair,
// where the two writes are a protocol handshake whose latency IS connection setup
// (see the call site for the measurements).
//
// It is a plain function so the rule can be pinned without timing: a test that
// measured the actual wait would depend on this host's ~500 us clock.
func shouldGatherUpload(nextSeq uint64, pendingBytes int) bool {
	if nextSeq <= 1 {
		return false
	}
	return pendingBytes < packetUpGatherBypass
}

// run is the flusher: take a batch, post it, repeat until closed and drained.
//
// With the default inflightLimit of 1 this is the sequential loop it has always
// been: one POST's complete response is awaited before the next batch is taken.
// With a higher limit up to that many POSTs overlap; each batch owns its own
// slice, its own allocation reference and its own response, and every outcome is
// settled per POST (lx: P3 X04).
//
// # Why overlap is safe
//
// The packet-up server reassembles posts by seq, so they may COMPLETE out of
// order; seq is still allocated in dispatch order, so the sequence has no holes
// and no duplicates. Each POST is handed to the HTTP layer exactly once — there
// is no retry at this layer — and a failure stops the stream instead of
// re-posting: the bytes a failed (or cancelled) POST carried are booked
// abandoned, and the queue behind them is abandoned with them, because a seq the
// server never saw cannot be followed by higher seqs.
func (u *packetUplink) run() {
	defer close(u.done)
	// Every POST launched below has settled when the loop returns. Retire the
	// upload-side pooled clients here so a rotation's old client is not kept
	// open by this stream forever. The original client is shared with the
	// download half and is released by packetConn.Close/fail instead.
	defer u.stopUploadRotation()
	// The flusher's exit is when this stream stops existing for the pool: every
	// charge is now either settled (posted/abandoned) or a defect the pool counts.
	defer u.finishBudget()
	// No POST may outlive the flusher: cancelling the shared parent stops every
	// overlapping exchange, and makes a throttle wait give up.
	defer u.cancelPosts()
	for {
		u.access.Lock()
		// Wait until one more POST may start, or the flusher must exit.
		for {
			if u.err != nil {
				// A failed POST is a hole in the seq: nothing new may start.
				// Overlapping POSTs are cancelled; wait for them to settle so every
				// accepted byte is in exactly one bucket when this returns.
				if u.inFlight == 0 {
					u.access.Unlock()
					return
				}
				u.work.Wait()
				continue
			}
			if u.closed && len(u.pending) == 0 && u.inFlight == 0 {
				u.access.Unlock()
				return
			}
			if len(u.pending) > 0 && u.inFlight < u.inflightLimit {
				break
			}
			// Nothing may start right now: either the queue is empty (wait for a
			// writer) or the window is full / Close is draining (wait for a POST to
			// settle). One cond serves both because both are state changes here.
			u.work.Wait()
		}
		// lx: XHTTP finalization — the OPENING PAIR does not gather.
		//
		// A session's first two writes are the VLESS request header and the first
		// payload: a protocol handshake, not a burst, and the server withholds its
		// download response until that first uplink arrives, so their latency is
		// connection setup. MEASURED in-process with production defaults: the pair
		// merges only when the payload lands within ~300 us; at 600 us and beyond
		// the header waits out the window and is posted alone anyway, and the
		// payload costs a second post. Either way the window only adds setup
		// latency, and the harness showed it: setup p50 0.79x the reference with
		// the window, 1.00x-1.11x without it for the opening pair, with the upload
		// win intact (1.19x -> 1.21x).
		//
		// From the third post on the window keeps doing its real job — filling a
		// post toward sc_max_each_post_bytes before the throttle makes that size
		// the stream's rate. Skipping it for EVERY small queue instead of just the
		// opening pair was measured and rejected: batching leaves small leftovers
		// (a 1 MiB cap out of a 1 MiB + 50 B queue leaves 50 B), and each leftover
		// would become its own throttled post, costing 13% of upload throughput
		// (23.3 MB/s against 26.8).
		gather := shouldGatherUpload(u.seq, len(u.pending))
		u.access.Unlock()

		if gather {
			u.gather()
		}

		maxEach := u.conn.client.meta.scMaxEachPostBytes.rand()
		u.access.Lock()
		if u.err != nil {
			u.access.Unlock()
			continue
		}
		if len(u.pending) == 0 {
			u.access.Unlock()
			continue
		}
		size := len(u.pending)
		if maxEach > 0 && size > maxEach {
			size = maxEach
		}
		payload := u.pending[:size]
		u.pending = u.pending[size:]
		// The payload has left the queue but still owns its bytes: a POST is
		// building the request over this slice, so the ARRAY is alive until that
		// POST returns. Ownership moves to the POST when the queue is now empty, or
		// is shared with it otherwise (one reference per live POST); either way the
		// allocation stays charged until the last reference leaves (see
		// packetup_alloc.go).
		remaining := len(u.pending)
		allocation := u.takePostAllocationLocked(remaining)
		if remaining == 0 {
			// Drop the consumed prefix so the next burst starts a fresh array
			// instead of carrying a growing offset.
			u.pending = nil
		}
		seq := u.seq
		u.seq++
		// Throttle: a floor between POST STARTS. It is computed in dispatch order,
		// so the seq order is also the order the starts leave this loop.
		wait := u.nextPostDelay(seq)
		u.inFlight++
		u.inFlightBytes += len(payload)
		if u.inFlightBytes > u.inFlightHighWater {
			u.inFlightHighWater = u.inFlightBytes
		}
		u.access.Unlock()
		// Queue room is available now: a writer that was parked on it (not on the
		// pool) has to be told to look again.
		u.broadcastWake()

		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-u.postCtx.Done():
				timer.Stop()
				// The uplink failed while this batch waited for its start slot: it
				// must not be posted, and its bytes are lost with the failure.
				u.settlePost(payload, allocation, u.postCtx.Err())
				continue
			case <-timer.C:
			}
		}
		if u.inflightLimit == 1 {
			// The default: post and await the complete response inline, which is
			// exactly the previous sequential behaviour.
			u.settlePost(payload, allocation, u.post(seq, payload))
			continue
		}
		go func(seq uint64, payload []byte, allocation *packetUpAllocation) {
			u.settlePost(payload, allocation, u.post(seq, payload))
		}(seq, payload, allocation)
	}
}

// settlePost returns one POST's ownership and books its outcome.
//
// Posted and abandoned are two outcomes of ONE ownership release, not two code
// paths that each have to remember the pool: whether the response completed or
// the exchange failed, the bytes stop being retained here and stop being charged
// here, and the array's capacity is released by the same step when this was its
// last reference.
//
// A failure also ends the queue. The POST may have reached the server (a cancel
// cannot know), it is never retried here, and its seq hole means no later POST
// may be sent: the bytes still queued are booked abandoned rather than left for
// a flush that cannot happen. Overlapping POSTs are then cancelled so they do
// not keep a dead session busy for their whole timeout.
func (u *packetUplink) settlePost(payload []byte, allocation *packetUpAllocation, postErr error) {
	delivered := postErr == nil
	u.access.Lock()
	u.inFlight--
	u.inFlightBytes -= len(payload)
	if delivered {
		u.postedBytes += uint64(len(payload))
	} else {
		u.abandonedBytes += uint64(len(payload))
	}
	// Settlement: whether the post was delivered or lost, the bytes it owned stop
	// being retained here, so they stop being charged here.
	u.releaseBudgetLocked(len(payload))
	u.dropAllocationRefLocked(allocation)
	failed := false
	if !delivered && u.err == nil {
		u.err = postErr
		u.abandonPendingLocked()
		failed = true
	}
	// A POST settling frees a window slot, may end a Close drain, or may be the
	// last thing a failure waits for.
	u.work.Broadcast()
	u.access.Unlock()
	u.budget.wakeWaiters()
	if failed {
		u.cancelPosts()
		u.broadcastWake()
	}
}

// post runs one POST exchange for an already-allocated seq and payload.
//
// The payload is a subslice of the queue, so it must not be written to after the
// hand-off; writers only ever append past the region this post owns. A write that
// needs a bigger queue copies to a NEW array (see ensureQueueCapacityLocked), so the
// array this slice belongs to is never overwritten while the post reads it. The
// POST's allocation reference is held for the whole exchange — including an HTTP
// replay — and released once by settlePost.
func (u *packetUplink) post(seq uint64, payload []byte) error {
	u.access.Lock()
	// Only a failed or aborted queue stops a post. `closed` deliberately does
	// NOT: Close stops accepting new writes and then waits for the queue to
	// drain, and a flusher that refused to post a closed queue would drop the
	// tail it was asked to deliver.
	err := u.err
	u.access.Unlock()
	if err != nil {
		return err
	}
	// lx: SPEC 072 — one post is one bounded HTTP exchange: posts ride the
	// conn-scoped context (they must not die with the dial context), so the
	// bound has to be their own. It starts here, when the POST starts, so a
	// batch that waited in the queue does not spend its budget there —
	// postCtx is the per-session parent that a failure cancels for all of them.
	postCtx, postCancel := context.WithTimeout(u.postCtx, packetUpPostTimeout)
	defer postCancel()
	request, err := u.conn.client.newRequest(postCtx, u.conn.client.meta.uplinkHTTPMethod, u.conn.sessionID, strconv.FormatUint(seq, 10), nil)
	if err != nil {
		return err
	}
	u.conn.client.applyUplinkData(request, payload)

	// lx: 059 — every upload POST counts against its pooled client's
	// h_max_request_times. Reserve the slot before selecting the exchange so an
	// exhausted client is replaced instead of being charged below zero.
	uploadClient, release, err := u.reserveUploadRequest(request)
	if err != nil {
		return err
	}
	defer u.finishUploadRequest(uploadClient)
	response, err := release.roundTripUpload(request)
	if err != nil {
		return err
	}
	// A response proves this replacement client reached an HTTP peer. Only now
	// may the epoch it was acquired for be acknowledged; if the network moved
	// between acquire and this first POST, the token no longer matches and the
	// state is retired so the next POST chooses again from the current pool.
	u.confirmUploadGeneration(uploadClient)
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return E.New("v2ray-xhttp: unexpected upload status: ", response.Status)
	}
	if err = drainPacketUpResponse(response.Body); err != nil {
		// The body did not finish. A 200 whose body stalls until postCtx expires is NOT a
		// successful post, and reporting it as one is worse than reporting nothing: the caller
		// below disarms the pooled connection's failure streak and the manager backoff, so a
		// wedged upload path would be recorded as genuine data flow and stop being backed off.
		//
		// The read error was discarded here before this change (`, _ = io.Copy(...)`). It is the
		// one signal that distinguishes "the server answered 200 and completed the exchange" from
		// "the server answered 200 and then went silent", and only the first is evidence the path
		// works.
		// The failure belongs to the client that actually carried this POST. A
		// local Close/cancel is neutral, matching roundTripReserved's treatment
		// of context.Canceled; a real stalled/read error is counted there.
		if !errors.Is(err, context.Canceled) {
			release.noteFailure()
		}
		return E.Cause(err, "v2ray-xhttp: upload response body")
	}
	// lx: SPEC 076 — a drained 200 upload POST is genuine data flow: reset the
	// failure streak of the client that carried it (the upload side may have
	// rotated away from the original dial client) and disarm the manager backoff.
	release.noteSuccess()
	return nil
}

// nextPostDelay returns how long to wait before the next post to honor
// sc_min_posts_interval_ms, updating lastPost to the projected post time. Caller
// must hold u.access.
//
// lx: XHTTP_OUTPERFORM — the session's opening exchange (seq 1, the post that
// follows the VLESS header) is exempt.
//
// A session starts with two writes from two different goroutines: the VLESS
// request header, then the first payload, which the inbound can only relay after
// it has answered its own caller and read from it. Charging the anti-burst
// interval between them puts the payload 30 ms behind the header by default.
// MEASURED before the exemption: connection setup p99 31.7 ms against the
// reference's 1.6 ms, while the median was already 1.4 ms — the tail was exactly
// the handshakes whose two writes did not happen to coalesce.
//
// The reference does not pay it because its upload pipe hands the pair over as a
// single post. Two prompt posts are the wire-compatible equivalent, and unlike a
// timing window this does not depend on a sub-millisecond clock — which this
// transport cannot rely on: the host used for these measurements reports a
// monotonic clock that ticks at roughly 500 us, and a measured "gap < window"
// test then comes down to which side of a tick the write landed on (the gather
// window in this file was measured doing exactly that, which is why the fix for
// setup is here and the window is only used to fill posts).
func (u *packetUplink) nextPostDelay(seq uint64) time.Duration {
	interval := time.Duration(u.conn.client.meta.scMinPostsIntervalMs.rand()) * time.Millisecond
	now := timeNow()
	if u.lastPost.IsZero() || interval <= 0 || seq <= 1 {
		u.lastPost = now
		return 0
	}
	earliest := u.lastPost.Add(interval)
	if earliest.After(now) {
		u.lastPost = earliest
		return earliest.Sub(now)
	}
	u.lastPost = now
	return 0
}

// close stops accepting writes and waits for the queue to drain, so the tail of
// a session is delivered rather than dropped. Bytes still queued when the budget
// expires are abandoned: the path is already wedged, and Close cannot wait out a
// post timeout while a relay is torn down.
func (u *packetUplink) close(budget time.Duration) {
	u.access.Lock()
	u.closed = true
	u.work.Broadcast()
	u.broadcastWake()
	u.access.Unlock()
	select {
	case <-u.done:
	case <-time.After(budget):
	}
}

// abort fails the queue without draining it: the session is already dead.
func (u *packetUplink) abort(err error) {
	u.access.Lock()
	if u.err == nil {
		u.err = err
	}
	u.closed = true
	u.abandonPendingLocked()
	u.work.Broadcast()
	u.broadcastWake()
	u.access.Unlock()
	// A dead session must not leave overlapping POSTs running for their timeout:
	// the download half already failed, so nothing they deliver can be used.
	u.cancelPosts()
}

// abandonPendingLocked drops the queued bytes of a dead uplink and books them as
// abandoned, in one step under the queue lock.
//
// A failed or aborted uplink will never issue another post: a failure leaves a
// hole in the seq the server's reorder buffer cannot fill, and an abort means
// the session is gone. Keeping the bytes would therefore retain up to maxPending
// of memory for a queue nothing drains, AND report them as PendingBytes — a
// snapshot claiming deliverable work that does not exist. Releasing the array
// and counting the bytes is what makes the ledger's zeroing honest instead of
// just tidy. The same step returns their charge to the shared pool, so the
// transport-wide total drops when the memory does. Caller must hold u.access.
func (u *packetUplink) abandonPendingLocked() {
	if len(u.pending) == 0 {
		u.pending = nil
		u.dropPendingAllocationLocked()
		return
	}
	abandoned := len(u.pending)
	u.abandonedBytes += uint64(abandoned)
	u.pending = nil
	u.releaseBudgetLocked(abandoned)
	u.dropPendingAllocationLocked()
}

func (c *packetConn) Close() error {
	// lx: XHTTP_OUTPERFORM — deliver the buffered tail before tearing the session
	// down. A relay writes the last bytes of a request and closes immediately,
	// and a transport that accepted those bytes must not drop them. The wait is
	// bounded (see packetUpDrainTimeout): Close cannot sit out a post timeout.
	// The teardown intent is marked in finishClose, AFTER this drain: a download
	// body that binds while the accepted upload tail is in flight still belongs
	// to a live session (it stays readable), and only the end of the drain
	// closes it, once. Marking here would close it at binding time and charge
	// that local close as a remote failure of the pooled connection.
	c.uplink.close(packetUpDrainTimeout)
	// The reader is late-bound: a conn closed before the download response
	// arrived has nothing to close — the conn-context cancel below aborts the
	// pending RoundTrip (lx: SPEC 072; it used to lean on the dial context,
	// which an unbounded dial context never fires). Guard with closeOnce so a
	// second Close cannot double-close the body.
	return c.finishClose()
}

func (c *packetConn) finishClose() error {
	c.closeOnce.Do(func() {
		c.breaker.localClosed.Store(true) // lx: SPEC 076 — before closing the reader
		c.teardown.mark()
		c.readDeadline.stop()
		c.closeErr = c.closeBoundReader()
		if c.cancel != nil {
			c.cancel()
		}
		// lx: 059 — release the pooled connection last, once nothing reads it and
		// no further upload POST can be issued (teardown is marked above and the
		// uplink drain has completed before this once body runs on the Close path).
		c.xmux.release()
	})
	return c.closeErr
}

func (c *packetConn) LocalAddr() net.Addr  { return M.Socksaddr{} }
func (c *packetConn) RemoteAddr() net.Addr { return c.serverAddr }

// lx: 050 — read deadlines are real now that the reader is late-bound (an
// unbound reader could otherwise stall Read forever). Writes are individual
// HTTP requests each bounded by packetUpPostTimeout (lx: SPEC 072), so a write
// deadline has nothing to arm against and stays unsupported, as before.
func (c *packetConn) SetDeadline(t time.Time) error      { return c.readDeadline.set(t) }
func (c *packetConn) SetReadDeadline(t time.Time) error  { return c.readDeadline.set(t) }
func (c *packetConn) SetWriteDeadline(t time.Time) error { return os.ErrInvalid }

// NeedAdditionalReadDeadline: the read deadline is one-shot, as in streamConn.
func (c *packetConn) NeedAdditionalReadDeadline() bool { return true }

// drainPacketUpResponse consumes an upload response body without pulling a
// 32 KiB pooled buffer for it, and reports whether the body actually finished.
//
// The body must still be fully consumed — HTTP/1.1 keep-alive and HTTP/2 stream
// state both depend on it — but an XHTTP upload response carries nothing, and
// drainAndClose allocates its buffer once per post (lx: XHTTP_OUTPERFORM).
// io.Copy into io.Discard reuses a small internal buffer and allocates only if
// there is something to read.
//
// # Why the copy error is returned rather than discarded
//
// It is the only signal that separates "the server answered 200 and completed the
// exchange" from "the server answered 200 and then went silent until the post's own
// deadline expired". The caller treats a nil return as evidence the path works and
// disarms the pooled connection's failure streak and the manager backoff, so a
// discarded error lets a wedged upload path be recorded as genuine data flow and
// stop being backed off — the opposite of what SPEC 076's noteSuccess is for.
//
// The body is still closed on the error path: the copy failing does not make the
// stream state any less the transport's to clean up.
func drainPacketUpResponse(body io.ReadCloser) error {
	_, copyErr := io.Copy(io.Discard, body)
	closeErr := body.Close()
	// A read failure is the interesting one and is reported first. A close failure on an
	// otherwise fully-drained body still means the exchange did not end cleanly, so it is
	// reported when there is nothing better to say — and it is never silent, because silence
	// here is what the caller reads as "the path works".
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// byteReader is a one-shot reader over a byte slice used as a fixed-length
// request body for packet-up uploads.
type byteReader struct {
	data []byte
	off  int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}
