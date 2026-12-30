package trusttunnel

// The HTTP/2 server half of the tunnel.
//
// # Why this is a small HTTP/2 implementation instead of net/http
//
// A CONNECT stream has two independent directions, and the protocol allows the response direction
// to end (END_STREAM) while the client is still uploading. A target that only half-closes its write
// direction - "send the answer, then read the rest of the request" - needs exactly that: the client
// must see the response EOF, and only then does it send the request tail.
//
// net/http cannot express it. Its HTTP/2 server sends the response END_STREAM when ServeHTTP
// returns, and returning also closes the request body; a handler that keeps reading to deliver the
// tail cannot end the response, and a handler that returns has already lost the tail. The previous
// workaround recorded the target's FIN and waited for the client's FIN before returning, which
// turns the two directions into a mutual wait when the client waits for the response EOF first.
//
// The frame handling below is CONNECT-only by design: it decodes request headers, hands the request
// to the same ServeHTTP the HTTP/3 path uses, and owns exactly the pieces of HTTP/2 that a tunnel
// stream needs - SETTINGS, HEADERS, DATA, WINDOW_UPDATE, RST_STREAM, PING and GOAWAY. It is not a
// general-purpose HTTP/2 server and does not claim to be: no server push, no PRIORITY handling
// beyond ignoring it, no trailers, no extended CONNECT.
//
// The HTTP/3 path gets the same response half-close through quic-go's stream hijack (a QUIC stream
// has a native FIN per direction), so both carriers now end the response independently of the
// request.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

const (
	h2DefaultWindowSize = 65535
	h2MaxWindowSize     = (1 << 31) - 1
	h2MaxFrameSize      = (1 << 24) - 1

	// h2WindowUpdateThreshold batches the flow-control credit the handler returns. Sending one
	// WINDOW_UPDATE per Read would put two frames on the wire for every 16 KiB of upload.
	h2WindowUpdateThreshold = 16 << 10

	// h2MaxHeaderListSize bounds a request header block. Match the official endpoint's 64 KiB
	// limit (header_table_size) rather than net/http's 1 MiB default.
	h2MaxHeaderListSize = serverMaxHeaderListSize
)

// h2ServerConn serves CONNECT streams on one TLS connection that negotiated h2.
type h2ServerConn struct {
	service *Service
	conn    net.Conn

	ctx    context.Context
	cancel context.CancelFunc

	// writeMu serialises every frame write. The HPACK encoder is connection-wide and its output
	// order must match the wire order, so header encoding happens under this lock too.
	writeMu   sync.Mutex
	writeCond *sync.Cond
	writer    *bufio.Writer
	framer    *http2.Framer
	encoder   *hpack.Encoder
	headerBuf []byte

	connSendWindow    int64
	peerInitialWindow int64
	maxFrameSize      uint32
	closeErr          error

	// stateMu protects the stream table. It is never held while taking writeMu, so the only lock
	// order is writeMu -> stateMu.
	stateMu    sync.Mutex
	streams    map[uint32]*h2ServerStream
	maxPeerID  uint32
	goAway     bool
	active     atomic.Int32
	closed     atomic.Bool
	connWindow atomic.Int64
}

// testHookH2ServerConn runs with each accepted HTTP/2 server connection, before it serves. Tests
// use it to read the connection's stream table - the same table the stream-limit check reads - so
// "the server released the slot" is an observed fact instead of a wall-clock guess. Production
// leaves it empty. It is atomic because a test swaps it while service goroutines may still be
// finishing their connections.
var testHookH2ServerConn atomic.Pointer[h2ServerConnHook]

type h2ServerConnHook struct {
	run func(*h2ServerConn)
}

// serveHTTP2Connection serves one already-handshaked h2 connection until it closes.
func (s *Service) serveHTTP2Connection(conn net.Conn) {
	serverConn := &h2ServerConn{
		service:           s,
		conn:              conn,
		streams:           make(map[uint32]*h2ServerStream),
		maxFrameSize:      serverMaxFrameSize,
		peerInitialWindow: h2DefaultWindowSize,
		connSendWindow:    h2DefaultWindowSize,
	}
	serverConn.connWindow.Store(serverConnectionReceiveWindow)
	serverConn.writeCond = sync.NewCond(&serverConn.writeMu)
	serverConn.ctx, serverConn.cancel = context.WithCancel(s.ctx)
	serverConn.writer = bufio.NewWriterSize(conn, 16<<10)
	serverConn.framer = http2.NewFramer(serverConn.writer, conn)
	serverConn.framer.MaxHeaderListSize = h2MaxHeaderListSize
	decoder := hpack.NewDecoder(serverHeaderTableSize, nil)
	decoder.SetMaxDynamicTableSize(serverHeaderTableSize)
	decoder.SetAllowedMaxDynamicTableSize(serverHeaderTableSize)
	decoder.SetMaxStringLength(h2MaxHeaderListSize)
	serverConn.framer.ReadMetaHeaders = decoder
	serverConn.encoder = hpack.NewEncoder(bufferWriter{&serverConn.headerBuf})
	if hook := testHookH2ServerConn.Load(); hook != nil {
		hook.run(serverConn)
	}
	defer serverConn.close(nil)
	if err := serverConn.handshake(); err != nil {
		s.logger.DebugContext(s.ctx, "trusttunnel: HTTP/2 connection from ", conn.RemoteAddr(), ": ", err)
		return
	}
	if err := serverConn.readLoop(); err != nil {
		s.logger.DebugContext(s.ctx, "trusttunnel: HTTP/2 connection from ", conn.RemoteAddr(), ": ", err)
	}
}

// bufferWriter is a tiny io.Writer over a byte slice; the HPACK encoder only needs one buffer per
// connection and reuses it for every header block.
type bufferWriter struct {
	buffer *[]byte
}

func (w bufferWriter) Write(p []byte) (int, error) {
	*w.buffer = append(*w.buffer, p...)
	return len(p), nil
}

func (c *h2ServerConn) handshake() error {
	if err := c.conn.SetReadDeadline(time.Now().Add(serverHandshakeTimeout)); err != nil {
		return err
	}
	preface := make([]byte, len(http2.ClientPreface))
	if _, err := io.ReadFull(c.conn, preface); err != nil {
		return E.Cause(err, "read HTTP/2 client preface")
	}
	if string(preface) != http2.ClientPreface {
		return E.New("unexpected HTTP/2 client preface")
	}
	if err := c.conn.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	return c.writeServerSettings()
}

// writeServerSettings sends the endpoint's pinned SETTINGS and the connection-level window. These
// are the official endpoint's values (see the constants in service.go); TestServerHTTP2SettingsArePinned
// reads them off the wire.
func (c *h2ServerConn) writeServerSettings() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	err := c.framer.WriteSettings(
		http2.Setting{ID: http2.SettingHeaderTableSize, Val: serverHeaderTableSize},
		http2.Setting{ID: http2.SettingMaxConcurrentStreams, Val: serverMaxConcurrentStreams},
		http2.Setting{ID: http2.SettingInitialWindowSize, Val: serverStreamReceiveWindow},
		http2.Setting{ID: http2.SettingMaxFrameSize, Val: serverMaxFrameSize},
		http2.Setting{ID: http2.SettingMaxHeaderListSize, Val: serverMaxHeaderListSize},
	)
	if err == nil {
		err = c.framer.WriteWindowUpdate(0, serverConnectionReceiveWindow-h2DefaultWindowSize)
	}
	if err == nil {
		err = c.writer.Flush()
	}
	return err
}

func (c *h2ServerConn) readLoop() error {
	for {
		if c.active.Load() == 0 {
			c.armIdleDeadline()
		}
		frame, err := c.framer.ReadFrame()
		if err != nil {
			if c.closed.Load() {
				return nil
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return E.New("HTTP/2 connection idle timeout")
			}
			return err
		}
		if c.closed.Load() {
			return nil
		}
		if err = c.handleFrame(frame); err != nil {
			c.writeGoAway(err)
			return err
		}
	}
}

func (c *h2ServerConn) handleFrame(frame http2.Frame) error {
	switch typed := frame.(type) {
	case *http2.SettingsFrame:
		if typed.IsAck() {
			return nil
		}
		return c.applySettings(typed)
	case *http2.WindowUpdateFrame:
		return c.handleWindowUpdate(typed)
	case *http2.PingFrame:
		return c.handlePing(typed)
	case *http2.GoAwayFrame:
		// The peer will not open new streams. Existing streams finish; the connection is closed
		// by its owner once the read side ends.
		c.stateMu.Lock()
		c.goAway = true
		c.stateMu.Unlock()
		return nil
	case *http2.RSTStreamFrame:
		c.handleReset(typed)
		return nil
	case *http2.DataFrame:
		return c.handleData(typed)
	case *http2.MetaHeadersFrame:
		return c.handleRequestHeaders(typed)
	case *http2.PriorityFrame:
		// PRIORITY is advisory; this server does not maintain a priority tree.
		return nil
	default:
		// Unknown frame types must be ignored (RFC 9113 §4.1).
		return nil
	}
}

func (c *h2ServerConn) applySettings(frame *http2.SettingsFrame) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	var applyErr error
	frame.ForeachSetting(func(setting http2.Setting) error {
		switch setting.ID {
		case http2.SettingInitialWindowSize:
			if setting.Val > h2MaxWindowSize {
				applyErr = http2.ConnectionError(http2.ErrCodeFlowControl)
				return applyErr
			}
			delta := int64(setting.Val) - c.peerInitialWindow
			c.peerInitialWindow = int64(setting.Val)
			c.stateMu.Lock()
			for _, stream := range c.streams {
				stream.sendWindow += delta
			}
			c.stateMu.Unlock()
		case http2.SettingMaxFrameSize:
			if setting.Val < 16384 || setting.Val > h2MaxFrameSize {
				applyErr = http2.ConnectionError(http2.ErrCodeProtocol)
				return applyErr
			}
			c.maxFrameSize = setting.Val
		case http2.SettingHeaderTableSize:
			limit := setting.Val
			if limit > serverHeaderTableSize {
				limit = serverHeaderTableSize
			}
			c.encoder.SetMaxDynamicTableSizeLimit(limit)
			if limit < c.encoder.MaxDynamicTableSize() {
				c.encoder.SetMaxDynamicTableSize(limit)
			}
		}
		return nil
	})
	if applyErr != nil {
		return applyErr
	}
	if err := c.framer.WriteSettingsAck(); err != nil {
		return err
	}
	c.writeCond.Broadcast()
	return c.writer.Flush()
}

func (c *h2ServerConn) handleWindowUpdate(frame *http2.WindowUpdateFrame) error {
	if frame.Increment == 0 {
		return http2.ConnectionError(http2.ErrCodeProtocol)
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if frame.StreamID == 0 {
		if c.connSendWindow+int64(frame.Increment) > h2MaxWindowSize {
			return http2.ConnectionError(http2.ErrCodeFlowControl)
		}
		c.connSendWindow += int64(frame.Increment)
	} else {
		c.stateMu.Lock()
		stream := c.streams[frame.StreamID]
		c.stateMu.Unlock()
		if stream != nil {
			if stream.sendWindow+int64(frame.Increment) > h2MaxWindowSize {
				return http2.ConnectionError(http2.ErrCodeFlowControl)
			}
			stream.sendWindow += int64(frame.Increment)
		}
	}
	c.writeCond.Broadcast()
	return nil
}

func (c *h2ServerConn) handlePing(frame *http2.PingFrame) error {
	if frame.IsAck() {
		return nil
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.framer.WritePing(true, frame.Data); err != nil {
		return err
	}
	return c.writer.Flush()
}

func (c *h2ServerConn) handleRequestHeaders(frame *http2.MetaHeadersFrame) error {
	if frame.StreamID%2 == 0 {
		return http2.ConnectionError(http2.ErrCodeProtocol)
	}
	if frame.Truncated {
		// The header list exceeded our limit. Answering 431 would need a stream; refusing the
		// stream is the bounded response and the client can retry with smaller credentials.
		return c.refuseStream(frame.StreamID, http2.ErrCodeRefusedStream)
	}
	method := frame.PseudoValue("method")
	if method == "" {
		return http2.ConnectionError(http2.ErrCodeProtocol)
	}
	authority := frame.PseudoValue("authority")
	path := frame.PseudoValue("path")
	scheme := frame.PseudoValue("scheme")

	c.stateMu.Lock()
	if c.goAway {
		c.stateMu.Unlock()
		return c.refuseStream(frame.StreamID, http2.ErrCodeRefusedStream)
	}
	if frame.StreamID <= c.maxPeerID {
		c.stateMu.Unlock()
		return http2.ConnectionError(http2.ErrCodeProtocol)
	}
	c.maxPeerID = frame.StreamID
	active := len(c.streams)
	c.stateMu.Unlock()
	if active >= int(serverMaxConcurrentStreams) {
		return c.refuseStream(frame.StreamID, http2.ErrCodeRefusedStream)
	}

	header := make(http.Header, len(frame.RegularFields()))
	for _, field := range frame.RegularFields() {
		name := http.CanonicalHeaderKey(field.Name)
		if name == "" {
			continue
		}
		header[name] = append(header[name], field.Value)
	}

	c.writeMu.Lock()
	sendWindow := c.peerInitialWindow
	c.writeMu.Unlock()

	stream := &h2ServerStream{
		conn:       c,
		id:         frame.StreamID,
		sendWindow: sendWindow,
	}
	stream.recvWindow.Store(int64(serverStreamReceiveWindow))
	stream.ctx, stream.cancel = context.WithCancel(context.WithValue(c.ctx, http.LocalAddrContextKey, c.conn.LocalAddr()))
	stream.body = newH2RequestBody(stream)
	stream.writer = &h2ResponseWriter{stream: stream, header: make(http.Header)}
	if frame.StreamEnded() {
		stream.requestComplete.Store(true)
		stream.body.finish()
	}

	c.stateMu.Lock()
	if c.goAway {
		c.stateMu.Unlock()
		stream.cancel()
		return c.refuseStream(frame.StreamID, http2.ErrCodeRefusedStream)
	}
	c.streams[stream.id] = stream
	c.stateMu.Unlock()
	c.active.Add(1)
	c.clearIdleDeadline()

	request := &http.Request{
		Method:        method,
		Proto:         "HTTP/2.0",
		ProtoMajor:    2,
		ProtoMinor:    0,
		Header:        header,
		Host:          authority,
		URL:           &url.URL{Scheme: scheme, Host: authority, Path: path},
		RequestURI:    path,
		RemoteAddr:    c.conn.RemoteAddr().String(),
		ContentLength: -1,
		Body:          stream.body,
	}
	request = request.WithContext(stream.ctx)
	go c.runHandler(stream, request)
	return nil
}

// runHandler invokes the same ServeHTTP as the HTTP/3 path. The response half-close lives in the
// response writer, so the handler does not need to know which carrier it is on.
func (c *h2ServerConn) runHandler(stream *h2ServerStream, request *http.Request) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if recovered != http.ErrAbortHandler {
				c.service.logger.ErrorContext(stream.ctx, "trusttunnel: HTTP/2 handler panic: ", fmt.Sprint(recovered))
			}
		}
		stream.finish()
	}()
	c.service.ServeHTTP(stream.writer, request)
}

func (c *h2ServerConn) handleData(frame *http2.DataFrame) error {
	// RFC 9113 §6.1 defines a DATA frame's payload as Pad Length + Data + Padding, and §6.9.1 puts
	// the entire payload under flow control. len(frame.Data()) is only the application data, so a
	// padded frame would be under-counted by the Pad Length field and the padding.
	size := int64(frame.Header().Length)
	data := frame.Data()
	padding := int(size) - len(data)
	// Charge the connection window before the frame is classified: a discard path may only return
	// credit that was actually taken, and a frame over the connection window is an error on every
	// path.
	if c.connWindow.Add(-size) < 0 {
		return http2.ConnectionError(http2.ErrCodeFlowControl)
	}
	stream := c.streamByID(frame.StreamID)
	if stream == nil {
		// Data for a stream the handler already released: return the whole frame's credit and tell
		// the peer the stream is gone.
		c.restoreConnectionCredit(int(size))
		return c.writeResetFrame(frame.StreamID, http2.ErrCodeStreamClosed)
	}
	if stream.reset.Load() {
		c.restoreConnectionCredit(int(size))
		if frame.StreamEnded() {
			stream.requestComplete.Store(true)
			stream.maybeRelease()
		}
		return nil
	}
	if stream.handlerDone.Load() {
		// The handler returned while the request direction was still open. net/http leaves such a
		// stream half-closed locally and resets it when the client keeps sending; this server does
		// the same, so a client uploading after the target's full close gets a reset rather than a
		// silent discard.
		c.restoreConnectionCredit(int(size))
		if frame.StreamEnded() {
			stream.requestComplete.Store(true)
			stream.maybeRelease()
			return nil
		}
		if stream.reset.CompareAndSwap(false, true) {
			stream.cancel()
			err := c.writeResetFrame(stream.id, http2.ErrCodeStreamClosed)
			stream.maybeRelease()
			return err
		}
		return nil
	}
	if stream.recvWindow.Add(-size) < 0 {
		// The peer overran the stream window: refuse this stream, and keep the connection
		// accounting whole by returning the connection credit charged above exactly once. The
		// stream window is dead with the stream, so it is not granted back.
		c.restoreConnectionCredit(int(size))
		stream.reset.Store(true)
		stream.body.fail(http2.StreamError{StreamID: stream.id, Code: http2.ErrCodeFlowControl})
		stream.cancel()
		stream.maybeRelease()
		return c.writeResetFrame(stream.id, http2.ErrCodeFlowControl)
	}
	accepted := stream.body.append(data)
	if !accepted {
		// The stream already ended its request side (or was reset): return the credit for the whole
		// frame the tunnel will never consume.
		c.restoreConnectionCredit(int(size))
	}
	if frame.StreamEnded() {
		stream.requestComplete.Store(true)
		stream.body.finish()
		stream.maybeRelease()
	}
	if accepted && padding > 0 {
		// Padding carries no application data and is consumed as the frame is parsed, so its credit
		// returns now. This runs after END_STREAM is recorded: once the request direction has
		// ended, only the connection-level window update is useful, and restoreReceiveCredit sends
		// that one either way.
		c.restoreReceiveCredit(stream, padding)
	}
	return nil
}

func (c *h2ServerConn) handleReset(frame *http2.RSTStreamFrame) {
	stream := c.streamByID(frame.StreamID)
	if stream == nil {
		return
	}
	stream.reset.Store(true)
	stream.body.fail(http2.StreamError{StreamID: frame.StreamID, Code: frame.ErrCode})
	stream.cancel()
	c.writeMu.Lock()
	c.writeCond.Broadcast()
	c.writeMu.Unlock()
	stream.maybeRelease()
}

func (c *h2ServerConn) streamByID(id uint32) *h2ServerStream {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.streams[id]
}

func (c *h2ServerConn) removeStream(stream *h2ServerStream) {
	c.stateMu.Lock()
	removed := false
	if current, loaded := c.streams[stream.id]; loaded && current == stream {
		delete(c.streams, stream.id)
		removed = true
	}
	c.stateMu.Unlock()
	if !removed {
		return
	}
	stream.cancel()
	stream.body.Close()
	if c.active.Add(-1) == 0 && !c.closed.Load() {
		c.armIdleDeadline()
	}
}

// writeResponseHeaders encodes and writes the response HEADERS block.
func (c *h2ServerConn) writeResponseHeaders(stream *h2ServerStream, status int, header http.Header) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed.Load() {
		return net.ErrClosed
	}
	c.headerBuf = c.headerBuf[:0]
	if err := c.encoder.WriteField(hpack.HeaderField{Name: ":status", Value: strconv.Itoa(status)}); err != nil {
		return err
	}
	for name, values := range header {
		lower := strings.ToLower(name)
		if !h2AllowedResponseHeader(lower) {
			continue
		}
		for _, value := range values {
			if err := c.encoder.WriteField(hpack.HeaderField{Name: lower, Value: value}); err != nil {
				return err
			}
		}
	}
	if err := c.framer.WriteHeaders(http2.HeadersFrameParam{
		StreamID:      stream.id,
		BlockFragment: c.headerBuf,
		EndHeaders:    true,
	}); err != nil {
		return err
	}
	return c.writer.Flush()
}

// h2AllowedResponseHeader drops the connection-specific fields HTTP/2 forbids.
func h2AllowedResponseHeader(name string) bool {
	switch name {
	case "connection", "proxy-connection", "keep-alive", "transfer-encoding", "upgrade", "trailer":
		return false
	default:
		return name != "" && name[0] != ':'
	}
}

// writeStreamData writes the response body. A nil body slice with endStream sends the END_STREAM
// frame that ends the response direction without ending the request direction.
func (c *h2ServerConn) writeStreamData(stream *h2ServerStream, payload []byte, endStream bool) error {
	for {
		c.writeMu.Lock()
		if c.closed.Load() {
			err := c.closeErr
			c.writeMu.Unlock()
			if err == nil {
				err = net.ErrClosed
			}
			return err
		}
		if stream.reset.Load() {
			c.writeMu.Unlock()
			return net.ErrClosed
		}
		if stream.responseEnded.Load() {
			c.writeMu.Unlock()
			return net.ErrClosed
		}
		if len(payload) == 0 {
			if !endStream {
				c.writeMu.Unlock()
				return nil
			}
			err := c.framer.WriteData(stream.id, true, nil)
			if err == nil {
				err = c.writer.Flush()
			}
			if err == nil {
				stream.responseEnded.Store(true)
			}
			c.writeMu.Unlock()
			return err
		}
		allowed := int64(len(payload))
		if allowed > int64(c.maxFrameSize) {
			allowed = int64(c.maxFrameSize)
		}
		if allowed > stream.sendWindow {
			allowed = stream.sendWindow
		}
		if allowed > c.connSendWindow {
			allowed = c.connSendWindow
		}
		if allowed <= 0 {
			c.writeCond.Wait()
			c.writeMu.Unlock()
			continue
		}
		final := endStream && int64(len(payload)) == allowed
		err := c.framer.WriteData(stream.id, final, payload[:allowed])
		if err == nil {
			err = c.writer.Flush()
		}
		if err == nil {
			stream.sendWindow -= allowed
			c.connSendWindow -= allowed
			if final {
				stream.responseEnded.Store(true)
			}
		}
		c.writeMu.Unlock()
		if err != nil {
			return err
		}
		payload = payload[allowed:]
		if len(payload) == 0 {
			return nil
		}
	}
}

func (c *h2ServerConn) writeResetFrame(streamID uint32, code http2.ErrCode) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed.Load() {
		return nil
	}
	if err := c.framer.WriteRSTStream(streamID, code); err != nil {
		return err
	}
	return c.writer.Flush()
}

func (c *h2ServerConn) refuseStream(streamID uint32, code http2.ErrCode) error {
	return c.writeResetFrame(streamID, code)
}

// restoreConnectionCredit returns connection-level flow-control credit for bytes the tunnel body
// never consumed.
func (c *h2ServerConn) restoreConnectionCredit(size int) {
	if size <= 0 {
		return
	}
	c.connWindow.Add(int64(size))
	c.writeMu.Lock()
	if c.closed.Load() {
		c.writeMu.Unlock()
		return
	}
	err := c.framer.WriteWindowUpdate(0, uint32(size))
	if err == nil {
		err = c.writer.Flush()
	}
	c.writeMu.Unlock()
	if err != nil {
		c.close(err)
	}
}

// restoreReceiveCredit returns the stream and connection credit for bytes the handler consumed.
func (c *h2ServerConn) restoreReceiveCredit(stream *h2ServerStream, size int) {
	if size <= 0 {
		return
	}
	c.connWindow.Add(int64(size))
	stream.recvWindow.Add(int64(size))
	c.writeMu.Lock()
	if c.closed.Load() {
		c.writeMu.Unlock()
		return
	}
	err := c.framer.WriteWindowUpdate(0, uint32(size))
	if err == nil && !stream.requestComplete.Load() && !stream.reset.Load() {
		err = c.framer.WriteWindowUpdate(stream.id, uint32(size))
	}
	if err == nil {
		err = c.writer.Flush()
	}
	c.writeMu.Unlock()
	if err != nil {
		c.close(err)
	}
}

func (c *h2ServerConn) clearIdleDeadline() {
	if c.active.Load() == 1 {
		_ = c.conn.SetReadDeadline(time.Time{})
	}
}

func (c *h2ServerConn) armIdleDeadline() {
	if c.closed.Load() {
		return
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(time.Duration(serverIdleTimeout.Load())))
}

func (c *h2ServerConn) writeGoAway(err error) {
	code := http2.ErrCodeProtocol
	var connectionError http2.ConnectionError
	if errors.As(err, &connectionError) {
		code = http2.ErrCode(connectionError)
	}
	c.stateMu.Lock()
	lastStreamID := c.maxPeerID
	c.stateMu.Unlock()
	c.writeMu.Lock()
	if !c.closed.Load() {
		_ = c.framer.WriteGoAway(lastStreamID, code, []byte(err.Error()))
		_ = c.writer.Flush()
	}
	c.writeMu.Unlock()
}

func (c *h2ServerConn) close(err error) {
	c.writeMu.Lock()
	if c.closed.Load() {
		c.writeMu.Unlock()
		return
	}
	if err != nil {
		c.closeErr = err
	}
	c.closed.Store(true)
	c.writeCond.Broadcast()
	c.writeMu.Unlock()

	c.cancel()
	_ = c.conn.Close()

	c.stateMu.Lock()
	streams := make([]*h2ServerStream, 0, len(c.streams))
	for _, stream := range c.streams {
		streams = append(streams, stream)
	}
	c.streams = make(map[uint32]*h2ServerStream)
	c.stateMu.Unlock()
	for _, stream := range streams {
		stream.reset.Store(true)
		stream.body.fail(net.ErrClosed)
		stream.cancel()
	}
}

// h2ServerStream is one CONNECT (or UDP association) stream: a request direction and a response
// direction that end independently.
type h2ServerStream struct {
	conn *h2ServerConn
	id   uint32

	ctx    context.Context
	cancel context.CancelFunc

	body   *h2RequestBody
	writer *h2ResponseWriter

	// sendWindow is guarded by h2ServerConn.writeMu; recvWindow by its own atomic because only the
	// reader goroutine consumes and only the handler returns credit.
	sendWindow int64
	recvWindow atomic.Int64

	requestComplete atomic.Bool
	responseEnded   atomic.Bool
	handlerDone     atomic.Bool
	reset           atomic.Bool
	released        atomic.Bool
}

// finish is called when ServeHTTP returns. It ends the response direction (if the handler did not
// already) and releases the stream once the request direction is known to be over.
func (s *h2ServerStream) finish() {
	s.handlerDone.Store(true)
	if err := s.writer.CloseWrite(); err != nil {
		// The connection is gone; the stream table cleanup below still runs.
		_ = err
	}
	if s.requestComplete.Load() || s.reset.Load() {
		s.maybeRelease()
	}
}

func (s *h2ServerStream) maybeRelease() {
	if !s.handlerDone.Load() {
		return
	}
	if !s.requestComplete.Load() && !s.reset.Load() {
		return
	}
	if !s.released.CompareAndSwap(false, true) {
		return
	}
	s.conn.removeStream(s)
}

// h2ResponseWriter is the http.ResponseWriter handed to ServeHTTP. CloseWrite is the capability the
// tunnel relay looks for: it ends the response direction while the request body stays readable.
type h2ResponseWriter struct {
	stream *h2ServerStream

	access      sync.Mutex
	header      http.Header
	status      int
	wroteHeader bool
	ended       bool
}

func (w *h2ResponseWriter) Header() http.Header {
	return w.header
}

func (w *h2ResponseWriter) WriteHeader(status int) {
	w.access.Lock()
	defer w.access.Unlock()
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = status
	_ = w.stream.conn.writeResponseHeaders(w.stream, status, w.header)
}

func (w *h2ResponseWriter) Write(p []byte) (int, error) {
	w.access.Lock()
	defer w.access.Unlock()
	if !w.wroteHeader {
		w.wroteHeader = true
		w.status = http.StatusOK
		if err := w.stream.conn.writeResponseHeaders(w.stream, w.status, w.header); err != nil {
			return 0, err
		}
	}
	if w.ended {
		return 0, net.ErrClosed
	}
	if err := w.stream.conn.writeStreamData(w.stream, p, false); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *h2ResponseWriter) Flush() {
	w.access.Lock()
	defer w.access.Unlock()
	if !w.wroteHeader {
		w.wroteHeader = true
		w.status = http.StatusOK
		_ = w.stream.conn.writeResponseHeaders(w.stream, w.status, w.header)
	}
}

// CloseWrite ends the response direction. It is idempotent, like a TCP FIN.
func (w *h2ResponseWriter) CloseWrite() error {
	w.access.Lock()
	defer w.access.Unlock()
	if w.ended {
		return nil
	}
	if !w.wroteHeader {
		w.wroteHeader = true
		w.status = http.StatusOK
		if err := w.stream.conn.writeResponseHeaders(w.stream, w.status, w.header); err != nil {
			return err
		}
	}
	if err := w.stream.conn.writeStreamData(w.stream, nil, true); err != nil {
		return err
	}
	w.ended = true
	return nil
}

// h2RequestBody is the request direction of a stream. Reads block until DATA arrives or the stream
// ends; every consumed byte returns window credit.
type h2RequestBody struct {
	stream *h2ServerStream

	access  sync.Mutex
	cond    *sync.Cond
	buffer  []byte
	unacked int
	eof     bool
	closed  bool
	err     error
}

func newH2RequestBody(stream *h2ServerStream) *h2RequestBody {
	body := &h2RequestBody{stream: stream}
	body.cond = sync.NewCond(&body.access)
	return body
}

func (b *h2RequestBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b.access.Lock()
	for len(b.buffer) == 0 && !b.eof && b.err == nil && !b.closed {
		b.cond.Wait()
	}
	if len(b.buffer) > 0 {
		n := copy(p, b.buffer)
		b.buffer = b.buffer[n:]
		b.unacked += n
		credit := 0
		if b.unacked >= h2WindowUpdateThreshold || (len(b.buffer) == 0 && (b.eof || b.closed || b.err != nil)) {
			credit = b.unacked
			b.unacked = 0
		}
		b.access.Unlock()
		if credit > 0 {
			b.stream.conn.restoreReceiveCredit(b.stream, credit)
		}
		return n, nil
	}
	if b.err != nil {
		err := b.err
		b.access.Unlock()
		return 0, err
	}
	if b.closed {
		b.access.Unlock()
		return 0, net.ErrClosed
	}
	b.access.Unlock()
	return 0, io.EOF
}

func (b *h2RequestBody) append(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	b.access.Lock()
	accepted := !b.closed && b.err == nil && !b.eof
	if accepted {
		b.buffer = append(b.buffer, data...)
	}
	b.access.Unlock()
	b.cond.Broadcast()
	return accepted
}

func (b *h2RequestBody) finish() {
	b.access.Lock()
	b.eof = true
	b.access.Unlock()
	b.cond.Broadcast()
}

func (b *h2RequestBody) fail(err error) {
	b.access.Lock()
	discarded := len(b.buffer) + b.unacked
	b.buffer = nil
	b.unacked = 0
	if b.err == nil {
		b.err = err
	}
	b.access.Unlock()
	b.cond.Broadcast()
	if discarded > 0 {
		b.stream.conn.restoreConnectionCredit(discarded)
	}
}

func (b *h2RequestBody) Close() error {
	b.access.Lock()
	if b.closed {
		b.access.Unlock()
		return nil
	}
	b.closed = true
	discarded := len(b.buffer) + b.unacked
	b.buffer = nil
	b.unacked = 0
	b.access.Unlock()
	b.cond.Broadcast()
	if discarded > 0 {
		b.stream.conn.restoreConnectionCredit(discarded)
	}
	return nil
}
