//go:build with_utls

package tls

// R03: a cancelled parent must close the socket the REALITY fallback owns.
//
// The fallback runs on a connection whose only owner, after a REALITY verification failure, is the
// camouflage exchange goroutine. The request context cancels the HTTP/2 exchange, but the transport
// does not own the socket: it can be blocked in a write (or in the connection's own setup) when the
// parent context ends, and the deferred close then waits for work that cannot finish because the
// peer is the prober's stalled socket. `context.AfterFunc` closes the socket on cancellation
// instead, which is the same guarantee the standard library's TLS handshake gives.

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

// blockingFallbackConn is a net.Conn the camouflage exchange can block on: reads and writes park
// until the connection is closed, and the close is observable.
type blockingFallbackConn struct {
	closed    chan struct{}
	closeOnce sync.Once
	reads     atomic.Int64
	writes    atomic.Int64
}

func newBlockingFallbackConn() *blockingFallbackConn {
	return &blockingFallbackConn{closed: make(chan struct{})}
}

func (c *blockingFallbackConn) Read([]byte) (int, error) {
	c.reads.Add(1)
	<-c.closed
	return 0, net.ErrClosed
}

func (c *blockingFallbackConn) Write(buffer []byte) (int, error) {
	c.writes.Add(1)
	<-c.closed
	return 0, net.ErrClosed
}

func (c *blockingFallbackConn) Close() error {
	c.closeOnce.Do(func() {
		close(c.closed)
	})
	return nil
}

func (c *blockingFallbackConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *blockingFallbackConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *blockingFallbackConn) SetDeadline(time.Time) error      { return nil }
func (c *blockingFallbackConn) SetReadDeadline(time.Time) error  { return nil }
func (c *blockingFallbackConn) SetWriteDeadline(time.Time) error { return nil }

func (c *blockingFallbackConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

// TestRealityFallbackCancelClosesTheOwnedConnection asserts that cancelling the parent context
// closes the handoff socket promptly even while the camouflage exchange is blocked on it.
func TestRealityFallbackCancelClosesTheOwnedConnection(t *testing.T) {
	t.Parallel()

	parent, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()
	conn := newBlockingFallbackConn()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		realityClientFallback(parent, 0, conn, realityTestServerName, utls.HelloChrome_Auto)
	}()

	// Wait until the exchange is actually parked on the socket; cancelling before it starts would
	// make the test pass without exercising the cancellation path at all.
	require.Eventually(t, func() bool {
		return conn.writes.Load() > 0 || conn.reads.Load() > 0
	}, 5*time.Second, 5*time.Millisecond, "the camouflage exchange never touched the connection")

	cancelParent()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the REALITY fallback kept the handoff connection open after its parent was cancelled")
	}
	require.True(t, conn.isClosed(), "the fallback must close the connection it owns when the parent is cancelled")
}
