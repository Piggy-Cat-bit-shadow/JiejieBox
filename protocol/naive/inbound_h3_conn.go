//go:build with_quic

package naive

import (
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
)

func init() {
	takeOverHTTP3Conn = newHTTP3TunnelConn
}

// naiveH3Conn owns both directions of one HTTP/3 CONNECT stream.
//
// The shared naiveH2Conn adapter cannot do this job: net/http's H2
// ResponseWriter has no way to end only its response direction before the
// handler returns, while HTTP/3's HTTPStreamer exposes a stream whose Close
// sends FIN on the send half and leaves Read usable. Keeping those operations
// separate is what turns a target CloseWrite into a client-visible response
// EOF without cancelling the client's still-open upload.
type naiveH3Conn struct {
	stream        naiveH3Stream
	remoteAddress net.Addr
	paddingConn

	// http3.Stream.Close reads the DATA-frame bookkeeping that Write changes.
	// The route calls CloseWrite from the download copy and terminal Close from
	// the upload copy, so all three operations must not run concurrently.
	writeAccess sync.Mutex
	terminal    atomic.Bool
	writeClosed atomic.Bool
}

type naiveH3Stream interface {
	io.Reader
	io.Writer
	Close() error
	CancelRead(quic.StreamErrorCode)
	CancelWrite(quic.StreamErrorCode)
	SetWriteDeadline(time.Time) error
}

func newHTTP3TunnelConn(writer http.ResponseWriter, remoteAddress net.Addr, paddingEnabled bool) (net.Conn, bool) {
	streamer, isStreamer := writer.(http3.HTTPStreamer)
	if !isStreamer {
		return nil, false
	}
	return &naiveH3Conn{
		stream:        streamer.HTTPStream(),
		remoteAddress: remoteAddress,
		paddingConn:   paddingConn{enabled: paddingEnabled},
	}, true
}

func (c *naiveH3Conn) Read(p []byte) (n int, err error) {
	n, err = c.readWithPadding(c.stream, p)
	return n, wrapError(err)
}

func (c *naiveH3Conn) Write(p []byte) (n int, err error) {
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	if c.terminal.Load() || c.writeClosed.Load() {
		return 0, net.ErrClosed
	}
	n, err = c.writeChunked(c.stream, p)
	return n, wrapError(err)
}

func (c *naiveH3Conn) WriteBuffer(buffer *buf.Buffer) error {
	defer buffer.Release()
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	if c.terminal.Load() || c.writeClosed.Load() {
		return net.ErrClosed
	}
	return wrapError(c.writeBufferWithPadding(c.stream, buffer))
}

// CloseWrite ends only the server->client sending direction. No read-side
// cancellation is allowed here: the request direction is still delivering the
// client's payload to the target after the target sent its FIN.
func (c *naiveH3Conn) CloseWrite() error {
	if c.terminal.Load() {
		return net.ErrClosed
	}
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	if c.terminal.Load() {
		return net.ErrClosed
	}
	if c.writeClosed.Load() {
		return nil
	}
	err := c.stream.Close()
	// Close resets the write direction itself if a prior Write ended partway
	// through a DATA frame. Either way the send half is no longer open.
	c.writeClosed.Store(true)
	if err != nil {
		return wrapError(err)
	}
	return nil
}

// Close is terminal teardown (error, cancellation or the end of both copied
// directions). It wakes a write blocked on flow control, then cancels whichever
// half is still open. A half that already sent FIN or reached EOF is not
// turned into a reset.
func (c *naiveH3Conn) Close() error {
	if !c.terminal.CompareAndSwap(false, true) {
		return nil
	}
	_ = c.stream.SetWriteDeadline(time.Now())
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	c.stream.CancelRead(quic.StreamErrorCode(http3.ErrCodeRequestCanceled))
	if !c.writeClosed.Swap(true) {
		c.stream.CancelWrite(quic.StreamErrorCode(http3.ErrCodeRequestCanceled))
	}
	return nil
}

func (c *naiveH3Conn) LocalAddr() net.Addr                { return M.Socksaddr{} }
func (c *naiveH3Conn) RemoteAddr() net.Addr               { return c.remoteAddress }
func (c *naiveH3Conn) SetDeadline(t time.Time) error      { return os.ErrInvalid }
func (c *naiveH3Conn) SetReadDeadline(t time.Time) error  { return os.ErrInvalid }
func (c *naiveH3Conn) SetWriteDeadline(t time.Time) error { return os.ErrInvalid }
func (c *naiveH3Conn) NeedAdditionalReadDeadline() bool   { return true }
func (c *naiveH3Conn) UpstreamReader() any                { return c.stream }
func (c *naiveH3Conn) UpstreamWriter() any                { return c.stream }
func (c *naiveH3Conn) FrontHeadroom() int                 { return c.frontHeadroom() }
func (c *naiveH3Conn) RearHeadroom() int                  { return c.rearHeadroom() }
func (c *naiveH3Conn) WriterMTU() int                     { return c.writerMTU() }
func (c *naiveH3Conn) ReaderReplaceable() bool            { return c.readerReplaceable() }

// WriterReplaceable is deliberately false even after the padding window:
// N.UnwrapWriter replaces a replaceable writer by UpstreamWriter, and the raw
// http3.Stream has no CloseWrite. Reporting true would make the route's
// `N.UnwrapWriter(destination).(N.WriteCloser)` walk skip this capability and
// fall back to a full close.
func (c *naiveH3Conn) WriterReplaceable() bool { return false }
func (c *naiveH3Conn) EarlyCopyBufferGrowth() bool {
	return true
}

var (
	_ net.Conn                        = (*naiveH3Conn)(nil)
	_ io.ReadWriter                   = (*naiveH3Conn)(nil)
	_ interface{ CloseWrite() error } = (*naiveH3Conn)(nil)
)
