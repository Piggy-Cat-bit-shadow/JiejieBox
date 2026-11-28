package tf

// The ACK wait of a fragmented ClientHello must end when the connection is
// closed, and within a fixed budget.
//
// # The defect this closes
//
// Before writing the next fragment, writeAndWaitAck asks the kernel whether the
// bytes already written have been acknowledged. It listens only to the context
// it is given; upstream passes the TLS config's context, which lives as long as
// the box. A peer that accepts the TCP connection and then stops acknowledging
// data therefore pins the handshake: its own deadline closes the socket, but
// the close cannot complete while the polling loop holds a descriptor
// reference, and the loop waits for an acknowledgement that will never come.
// The result is a dial that ends only when the box is closed.
//
// # Why the wait gets its own context
//
// The caller's context is not enough on its own: it has no deadline, and the
// handshake context never reaches this package. So the wait gets a context that
// ends on Close, on the caller's cancellation, or at a budget; the fragment is
// already written, so an expired budget means "send the rest without waiting"
// rather than a failed write. Close cancels the wait BEFORE closing the socket,
// because closing the socket is the operation that would block.

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// ackWaitBudgetLx bounds the time the first Write may spend waiting for ACKs.
// Past it the remaining fragments go out without waiting and the handshake
// fails or succeeds by its own deadline.
var ackWaitBudgetLx = 10 * time.Second

// ackWaitFn is a seam, not a policy: production is writeAndWaitAck. Tests
// replace it to model "the peer never acknowledges" deterministically, because
// a real zero-window peer needs a packet filter.
var ackWaitFn = writeAndWaitAck

type ackWaitLx struct {
	initOnce  sync.Once
	closeOnce sync.Once
	closed    context.Context
	close     context.CancelFunc
	deadline  time.Time
}

func (w *ackWaitLx) init() {
	w.initOnce.Do(func() {
		w.closed, w.close = context.WithCancel(context.Background())
	})
}

func (c *Conn) writeAndWaitAckLx(payload []byte) error {
	c.lx.init()
	if c.lx.deadline.IsZero() {
		c.lx.deadline = time.Now().Add(ackWaitBudgetLx)
	}
	ctx, cancel := context.WithDeadline(c.ctx, c.lx.deadline)
	defer cancel()
	stop := context.AfterFunc(c.lx.closed, cancel)
	defer stop()
	err := ackWaitFn(ctx, c.tcpConn, payload, c.fallbackDelay)
	if err == nil || ctx.Err() == nil {
		return err
	}
	switch {
	case c.lx.closed.Err() != nil:
		return net.ErrClosed
	case c.ctx.Err() != nil:
		return c.ctx.Err()
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		// The fragment is written; only the wait is given up.
		return nil
	default:
		return err
	}
}

// Close ends a pending ACK wait before closing the connection: the close of the
// socket would otherwise wait for the polling loop to release it.
func (c *Conn) Close() error {
	c.lx.init()
	c.lx.closeOnce.Do(c.lx.close)
	return c.Conn.Close()
}
