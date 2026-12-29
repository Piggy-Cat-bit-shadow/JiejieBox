package http

import (
	"context"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing/common/baderror"
	"github.com/sagernet/sing/common/bufio/deadline"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
)

type clientStreamConn struct {
	reader     io.ReadCloser
	writer     net.Conn
	cancel     context.CancelFunc
	localAddr  net.Addr
	remoteAddr net.Addr
	closed     atomic.Bool
}

func (c *clientStreamConn) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	return n, c.wrapError(err)
}

func (c *clientStreamConn) Write(p []byte) (int, error) {
	n, err := c.writer.Write(p)
	return n, c.wrapError(err)
}

func (c *clientStreamConn) wrapError(err error) error {
	if err == nil {
		return nil
	}
	if c.closed.Load() || strings.Contains(err.Error(), "client connection force closed") {
		return net.ErrClosed
	}
	return baderror.WrapH2(err)
}

func (c *clientStreamConn) CloseWrite() error {
	return c.writer.Close()
}

// Close tears the tunnel down, and the order below is the difference between a teardown that is
// bounded and one that waits for a peer that may never speak again.
//
// # Why the stream context is released BEFORE the response body is closed
//
// reader is golang.org/x/net/http2's transportResponseBody. Its Close aborts the stream and then
// WAITS for the stream to reach its closed state; that transition is performed by the transport's
// own request-writing goroutine in cleanupWriteRequest, which sends the stream reset while holding
// the connection's write mutex. A peer that has stopped reading -- a closed TCP receive window --
// leaves that goroutine parked inside a flush with the mutex held, so the reset cannot be sent and
// the transition never happens. Waiting for it is waiting for the peer to start reading again.
//
// The body close's wait is a select that also watches the stream's context, so cancelling that
// context is the escape hatch, and it has to happen FIRST. The reset is still attempted by the
// transport on its own goroutine; a graceful RST_STREAM is a courtesy to a peer that can still
// hear it, and is optional. Bounded teardown is not optional: Close runs on the failure path of a
// live tunnel, and a Close that never returns leaks the tunnel, its stream and its goroutine for
// the life of the process.
//
// Deliberately NOT "fixed" by closing the socket or the shared ClientConn to unblock the flush:
// those carry every other stream on the connection, so trading one blocked tunnel for all of them
// is worse than the bug. See TestH2TunnelCloseIsBoundedBehindABlockedWriter.
//
// # Unread-body flow-control return
//
// Older x/net/http2 response-body Close acquired cc.wmu to return connection-level credit for
// buffered-but-unread body bytes before reaching its context-aware select. A peer that stopped
// reading could therefore park Close behind the surviving request writer. This tree now consumes
// the reviewed M15 owner-fork backport of real golang.org/x/net v0.63.0: unread credit is queued
// on ClientConn and returned by one per-connection worker outside the stream's Close path.
// clientStreamConn.Close can therefore return while that writer is stalled. A fatal worker write
// error keeps the upstream ClientConn fatal semantics and may close sibling streams; the shared
// connection is not closed merely to unblock a healthy Close.
//
// TestH2TunnelCloseWithUnreadBodyIsBoundedBehindABlockedWriter (client_h2_unread_close_test.go)
// keeps the prior stall precondition and now asserts the bounded-close behavior and preserved
// shared socket until the peer is released.
func (c *clientStreamConn) Close() error {
	c.closed.Store(true)
	c.cancel()
	c.writer.Close()
	c.reader.Close()
	return nil
}

func (c *clientStreamConn) LocalAddr() net.Addr {
	return c.localAddr
}

func (c *clientStreamConn) RemoteAddr() net.Addr {
	return c.remoteAddr
}

func (c *clientStreamConn) SetDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *clientStreamConn) SetReadDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *clientStreamConn) SetWriteDeadline(t time.Time) error {
	return c.writer.SetWriteDeadline(t)
}

func (c *clientStreamConn) NeedAdditionalReadDeadline() bool {
	return true
}

type clientTunnelConn struct {
	N.ExtendedConn
	streamConn *clientStreamConn
}

func newClientTunnelConn(streamConn *clientStreamConn) *clientTunnelConn {
	return &clientTunnelConn{ExtendedConn: deadline.NewConn(streamConn), streamConn: streamConn}
}

func (c *clientTunnelConn) CloseWrite() error {
	return c.streamConn.CloseWrite()
}

func (c *clientTunnelConn) SetDeadline(t time.Time) error {
	return E.Errors(c.SetReadDeadline(t), c.SetWriteDeadline(t))
}

func (c *clientTunnelConn) Upstream() any {
	return c.ExtendedConn
}

var (
	_ net.Conn      = (*clientStreamConn)(nil)
	_ N.WriteCloser = (*clientStreamConn)(nil)
	_ N.WriteCloser = (*clientTunnelConn)(nil)
)
