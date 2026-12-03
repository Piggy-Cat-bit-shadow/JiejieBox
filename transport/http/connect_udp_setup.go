package http

import (
	"context"
	"net"
	"sync"

	N "github.com/sagernet/sing/common/network"
)

// CONNECT-UDP target establishment is decided BEFORE the success status is
// written, for every carrier.
//
// RFC 9298 §3.1 requires the proxy to complete the target DNS lookup and open
// the UDP socket before sending a successful response. The HTTP/3 path has
// enforced that since the deferred packet connection was introduced; HTTP/1 and
// HTTP/2 used to send 101/200 first and dial afterwards, so the same DNS or dial
// failure reached the client as a tunnel that was "up" and then silently dead.
//
// These types are the carrier-neutral half of the ordering:
//
//   - connectUDPWriteGate blocks every byte the target side would send until the
//     handler has written 101/200, so a target that answers instantly cannot put
//     tunnel payload on the wire before the response that authorises it.
//   - connectUDPSetupConn reports the router's setup outcome to the handler
//     (AwaitReady) and refuses to close the HTTP connection while the handler
//     still has to write an error response.

// connectUDPWriteGate gates writes with one of two outcomes: activated (the
// success status was written) or aborted (setup failed and an error response is
// being written).
type connectUDPWriteGate struct {
	open    chan struct{}
	aborted chan struct{}
	once    sync.Once
}

func newConnectUDPWriteGate() *connectUDPWriteGate {
	return &connectUDPWriteGate{
		open:    make(chan struct{}),
		aborted: make(chan struct{}),
	}
}

func (g *connectUDPWriteGate) activate() {
	g.once.Do(func() { close(g.open) })
}

func (g *connectUDPWriteGate) abort() {
	g.once.Do(func() { close(g.aborted) })
}

func (g *connectUDPWriteGate) wait() error {
	select {
	case <-g.open:
		return nil
	case <-g.aborted:
		return net.ErrClosed
	}
}

// connectUDPGatedConn delays writes until the tunnel's success status is sent.
type connectUDPGatedConn struct {
	net.Conn
	gate *connectUDPWriteGate
}

func (c *connectUDPGatedConn) Write(p []byte) (int, error) {
	if err := c.gate.wait(); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

// connectUDPSetupConn is the packet connection handed to the router. It settles
// exactly once from the handshake report and forwards Close only after a
// successful setup, so the router's failure teardown cannot take the HTTP
// response away from the handler.
type connectUDPSetupConn struct {
	*capsuleConn
	settled    chan struct{}
	settleOnce sync.Once
	ready      bool
	setupErr   error
}

func newConnectUDPSetupConn(conn *capsuleConn) *connectUDPSetupConn {
	return &connectUDPSetupConn{
		capsuleConn: conn,
		settled:     make(chan struct{}),
	}
}

func (c *connectUDPSetupConn) settle(ready bool, err error) {
	c.settleOnce.Do(func() {
		c.ready = ready
		c.setupErr = err
		close(c.settled)
	})
}

// PacketConnHandshakeSuccess is called by the router once the target socket is
// ready. The handler is what writes 101/200, so this only records the outcome.
func (c *connectUDPSetupConn) PacketConnHandshakeSuccess(net.PacketConn) error {
	c.settle(true, nil)
	return nil
}

// HandshakeFailure is called by the router when the target could not be set up.
func (c *connectUDPSetupConn) HandshakeFailure(err error) error {
	c.settle(false, err)
	return nil
}

// Close is called by the router during setup failure teardown. Before a
// successful setup it must NOT close the HTTP connection: the handler still has
// to write the error response over it.
func (c *connectUDPSetupConn) Close() error {
	select {
	case <-c.settled:
		if c.ready {
			return c.capsuleConn.Close()
		}
		return nil
	default:
		c.settle(false, net.ErrClosed)
		return nil
	}
}

// AwaitReady blocks until the target setup has been decided.
func (c *connectUDPSetupConn) AwaitReady(ctx context.Context) error {
	select {
	case <-c.settled:
		return c.setupErr
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

var _ N.PacketConn = (*connectUDPSetupConn)(nil)
