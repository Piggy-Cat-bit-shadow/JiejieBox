package v2raywebsocket

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/debug"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/ws"
	"github.com/sagernet/ws/wsutil"
)

type WebsocketConn struct {
	net.Conn
	*Writer
	state          ws.State
	reader         *wsutil.Reader
	controlHandler wsutil.FrameHandlerFunc
	defaultControl wsutil.FrameHandlerFunc
	remoteAddr     net.Addr
	closeOnce      sync.Once
	closeErr       error
	rawCloseOnce   sync.Once
	rawCloseErr    error
}

func NewConn(conn net.Conn, remoteAddr net.Addr, state ws.State) *WebsocketConn {
	wsWriter := NewWriter(conn, state)
	websocketConn := &WebsocketConn{
		Conn:       conn,
		state:      state,
		remoteAddr: remoteAddr,
		Writer:     wsWriter,
	}
	// Control replies (pong / close acknowledgement) are writes on the same
	// connection as data frames; route them through the writer serialization.
	websocketConn.defaultControl = wsutil.ControlFrameHandler(rawFrameWriter{writer: wsWriter}, state)
	websocketConn.controlHandler = func(header ws.Header, reader io.Reader) error {
		if header.Length > ws.MaxControlFramePayloadSize {
			return ws.ErrProtocolControlPayloadOverflow
		}
		if header.OpCode == ws.OpClose {
			return websocketConn.handlePeerClose(header, reader)
		}
		return websocketConn.defaultControl(header, reader)
	}
	websocketConn.reader = &wsutil.Reader{
		Source:          conn,
		State:           state,
		SkipHeaderCheck: !debug.Enabled,
		OnIntermediate:  websocketConn.controlHandler,
	}
	return websocketConn
}

func (c *WebsocketConn) Close() error {
	c.closeOnce.Do(func() {
		// Reject new data/control writes before waiting.
		c.Writer.closed.Store(true)
		// An already-running write may be blocked on the socket: expire its
		// write deadline so it returns and releases writeAccess. If the raw
		// conn cannot set a deadline, force the raw close before waiting so
		// Close remains bounded; that path cannot risk a graceful handshake.
		if err := c.Conn.SetWriteDeadline(time.Now()); err != nil {
			c.Writer.abortClose.Store(true)
			_ = c.closeRaw()
		}
		c.Writer.writeAccess.Lock()
		defer c.Writer.writeAccess.Unlock()
		var writeErr error
		// Only append a graceful Close frame if every earlier frame reached a
		// known boundary and no other path has already emitted the single
		// allowed Close frame. After a partial/failed write, appending Close
		// bytes would be parsed as payload of the broken binary frame.
		if !c.Writer.abortClose.Load() && c.Writer.closeSent.CompareAndSwap(false, true) {
			if err := c.Conn.SetWriteDeadline(time.Now().Add(C.TCPTimeout)); err != nil {
				writeErr = err
				c.Writer.abortClose.Store(true)
			} else {
				frame := ws.NewCloseFrame(ws.NewCloseFrameBody(
					ws.StatusNormalClosure, "",
				))
				if c.state == ws.StateClientSide {
					frame = ws.MaskFrameInPlace(frame)
				}
				writeErr = ws.WriteFrame(c.Conn, frame)
				if writeErr != nil {
					c.Writer.abortClose.Store(true)
				}
			}
		}
		closeErr := c.closeRaw()
		c.closeErr = errors.Join(wrapWsError(writeErr), closeErr)
	})
	return c.closeErr
}

func (c *WebsocketConn) closeRaw() error {
	c.rawCloseOnce.Do(func() {
		c.rawCloseErr = c.Conn.Close()
	})
	return c.rawCloseErr
}

// terminalPeerClosed reports the ordinary end of a peer Close exchange. The
// ClosedError is mapped to io.EOF by wrapWsError; returning it (rather than
// io.EOF directly) also matters when wsutil invokes the handler as an
// OnIntermediate callback while reading a fragmented message.
func terminalPeerClosed() error {
	return wsutil.ClosedError{Code: ws.StatusNormalClosure}
}

// handlePeerClose is the single terminal path for a peer Close, whether it is
// discovered by Read's NextFrame loop or by wsutil while a fragmented data
// message is being read. It owns at most one reply frame, interrupts an
// in-flight data writer before waiting for the shared write gate, and never
// appends a reply after a previously interrupted/partial frame.
func (c *WebsocketConn) handlePeerClose(header ws.Header, reader io.Reader) error {
	c.Writer.closed.Store(true)
	// Consume the complete peer Close payload before any raw close. With a
	// synchronous transport the peer's frame write is not finished until the
	// payload is read; closing first would make that peer write fail and lose
	// the terminal handshake. The bounded payload is replayed to the standard
	// control handler below when a reply is permitted.
	payload := make([]byte, int(header.Length))
	if len(payload) > 0 {
		if _, err := io.ReadFull(reader, payload); err != nil {
			c.Writer.abortClose.Store(true)
			_ = c.closeRaw()
			return err
		}
	}
	if c.Writer.abortClose.Load() || !c.Writer.closeSent.CompareAndSwap(false, true) {
		// A partial frame has an unknown boundary, or a concurrent local Close
		// already owns the single frame. Finish the raw transport without
		// writing another Close on top of it.
		_ = c.closeRaw()
		return terminalPeerClosed()
	}
	// Make a blocked data writer return its writeAccess lease. Acquiring the
	// gate here proves that it has left before we set a fresh deadline and
	// release the gate for the rawFrameWriter used by the control handler.
	if err := c.Conn.SetWriteDeadline(time.Now()); err != nil {
		c.Writer.abortClose.Store(true)
		_ = c.closeRaw()
		return terminalPeerClosed()
	}
	c.Writer.writeAccess.Lock()
	if c.Writer.abortClose.Load() {
		c.Writer.writeAccess.Unlock()
		_ = c.closeRaw()
		return terminalPeerClosed()
	}
	if err := c.Conn.SetWriteDeadline(time.Now().Add(C.TCPTimeout)); err != nil {
		c.Writer.abortClose.Store(true)
		c.Writer.writeAccess.Unlock()
		_ = c.closeRaw()
		return terminalPeerClosed()
	}
	c.Writer.allowCloseReply.Store(true)
	c.Writer.writeAccess.Unlock()
	err := c.defaultControl(header, bytes.NewReader(payload))
	c.Writer.allowCloseReply.Store(false)
	if err != nil {
		var closedErr wsutil.ClosedError
		if !errors.As(err, &closedErr) {
			c.Writer.abortClose.Store(true)
		}
	}
	_ = c.closeRaw()
	return err
}

func (c *WebsocketConn) Read(b []byte) (n int, err error) {
	var header ws.Header
	for {
		n, err = c.reader.Read(b)
		if n > 0 {
			err = nil
			return
		}
		if !E.IsMulti(err, io.EOF, wsutil.ErrNoFrameAdvance) {
			err = wrapWsError(err)
			return
		}
		header, err = wrapWsError0(c.reader.NextFrame())
		if err != nil {
			return
		}
		if header.OpCode.IsControl() {
			if header.OpCode == ws.OpClose {
				err = wrapWsError(c.controlHandler(header, c.reader))
				if err != nil {
					return 0, err
				}
				return 0, io.EOF
			}
			err = wrapWsError(c.controlHandler(header, c.reader))
			if err != nil {
				return
			}
			continue
		}
		if header.OpCode&ws.OpBinary == 0 {
			err = wrapWsError(c.reader.Discard())
			if err != nil {
				return
			}
			continue
		}
	}
}

func (c *WebsocketConn) Write(p []byte) (n int, err error) {
	return c.Writer.WriteMessage(p)
}

func (c *WebsocketConn) RemoteAddr() net.Addr {
	if c.remoteAddr != nil {
		return c.remoteAddr
	}
	return c.Conn.RemoteAddr()
}

func (c *WebsocketConn) SetDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *WebsocketConn) SetReadDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *WebsocketConn) SetWriteDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *WebsocketConn) NeedAdditionalReadDeadline() bool {
	return true
}

func (c *WebsocketConn) Upstream() any {
	return c.Conn
}

type EarlyWebsocketConn struct {
	*Client
	rawConn net.Conn
	conn    atomic.Pointer[WebsocketConn]
	access  sync.Mutex
	create  chan struct{}
	err     error
}

func (c *EarlyWebsocketConn) Read(b []byte) (n int, err error) {
	conn := c.conn.Load()
	if conn == nil {
		<-c.create
		if c.err != nil {
			return 0, c.err
		}
		conn = c.conn.Load()
	}
	return wrapWsError0(conn.Read(b))
}

func (c *EarlyWebsocketConn) writeRequest(content []byte) error {
	var (
		earlyData []byte
		lateData  []byte
		conn      *WebsocketConn
		err       error
	)
	if len(content) > int(c.maxEarlyData) {
		earlyData = content[:c.maxEarlyData]
		lateData = content[c.maxEarlyData:]
	} else {
		earlyData = content
	}
	if len(earlyData) > 0 {
		earlyDataString := base64.RawURLEncoding.EncodeToString(earlyData)
		if c.earlyDataHeaderName == "" {
			requestURL := c.requestURL
			requestURL.Path += earlyDataString
			conn, err = c.upgrade(c.rawConn, &requestURL, c.headers)
		} else {
			headers := c.headers.Clone()
			headers.Set(c.earlyDataHeaderName, earlyDataString)
			conn, err = c.upgrade(c.rawConn, &c.requestURL, headers)
		}
	} else {
		conn, err = c.upgrade(c.rawConn, &c.requestURL, c.headers)
	}
	if err != nil {
		return err
	}
	if len(lateData) > 0 {
		_, err = conn.Write(lateData)
		if err != nil {
			conn.Close()
			return err
		}
	}
	c.conn.Store(conn)
	return nil
}

func (c *EarlyWebsocketConn) Write(b []byte) (n int, err error) {
	conn := c.conn.Load()
	if conn != nil {
		return wrapWsError0(conn.Write(b))
	}
	c.access.Lock()
	defer c.access.Unlock()
	conn = c.conn.Load()
	if c.err != nil {
		return 0, c.err
	}
	if conn != nil {
		return wrapWsError0(conn.Write(b))
	}
	err = c.writeRequest(b)
	c.err = err
	close(c.create)
	if err != nil {
		return
	}
	return len(b), nil
}

func (c *EarlyWebsocketConn) WriteBuffer(buffer *buf.Buffer) error {
	conn := c.conn.Load()
	if conn != nil {
		return wrapWsError(conn.WriteBuffer(buffer))
	}
	c.access.Lock()
	defer c.access.Unlock()
	if c.err != nil {
		return c.err
	}
	conn = c.conn.Load()
	if conn != nil {
		return wrapWsError(conn.WriteBuffer(buffer))
	}
	err := c.writeRequest(buffer.Bytes())
	c.err = err
	close(c.create)
	return err
}

func (c *EarlyWebsocketConn) Close() error {
	conn := c.conn.Load()
	if conn != nil {
		return conn.Close()
	}
	c.rawConn.Close()
	c.access.Lock()
	defer c.access.Unlock()
	if c.conn.Load() != nil || c.err != nil {
		return nil
	}
	c.err = net.ErrClosed
	close(c.create)
	return nil
}

func (c *EarlyWebsocketConn) LocalAddr() net.Addr {
	return c.rawConn.LocalAddr()
}

func (c *EarlyWebsocketConn) RemoteAddr() net.Addr {
	return c.rawConn.RemoteAddr()
}

func (c *EarlyWebsocketConn) SetDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *EarlyWebsocketConn) SetReadDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *EarlyWebsocketConn) SetWriteDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *EarlyWebsocketConn) NeedAdditionalReadDeadline() bool {
	return true
}

func (c *EarlyWebsocketConn) Upstream() any {
	return common.PtrOrNil(c.conn.Load())
}

func (c *EarlyWebsocketConn) LazyHeadroom() bool {
	return c.conn.Load() == nil
}

func wrapWsError(err error) error {
	if err == nil {
		return nil
	}
	if closedErr, ok := errors.AsType[wsutil.ClosedError](err); ok {
		if closedErr.Code == ws.StatusNormalClosure || closedErr.Code == ws.StatusNoStatusRcvd {
			err = io.EOF
		}
	}
	return err
}

func wrapWsError0[T any](value T, err error) (T, error) {
	if err == nil {
		return value, nil
	}
	return value, wrapWsError(err)
}
