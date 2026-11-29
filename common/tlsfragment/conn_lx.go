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
// replace it to model "the peer never acknowledges" deterministically. The
// real kernel wait, with the peer's ACKs actually withheld, is exercised on
// Linux sockets in conn_ackwait_hold_linux_test.go.
var ackWaitFn = writeAndWaitAck

// errAckWaitBudget marks the ONE outcome that may be reported as success: the fragment was written and
// only the ACK wait was abandoned because the budget (or Close) ended it. It is produced after the
// write returns, so a write error can never be mistaken for "we gave up waiting" - which is exactly the
// confusion the round-08 review found in the wrapper below.
var errAckWaitBudget = errors.New("tlsfragment: fragment written, ACK wait abandoned")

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
	wrote, err := ackWaitFn(ctx, c.tcpConn, payload, c.fallbackDelay)
	if err == nil {
		return nil
	}
	if !wrote {
		// The write itself failed. It is never masked by a deadline: the caller has to know the fragment
		// did not go out.
		return err
	}
	if !errors.Is(err, errAckWaitBudget) {
		// The write completed and the wait failed for a real reason (a socket query error). Not success.
		return err
	}
	// The write completed and a context ended the wait. WHICH context decides what that means, so the
	// sentinel - which only proves "the write happened" - cannot be mapped to success on its own:
	switch {
	case c.lx.closed.Err() != nil:
		// Close ended the wait after the fragment went out; the caller is tearing the connection down.
		return net.ErrClosed
	case c.ctx.Err() != nil:
		// The handshake's own context ended. That is the caller's answer, not ours to swallow.
		return c.ctx.Err()
	default:
		// Only our per-write budget expired: the remaining fragments go out without waiting.
		return nil
	}
}

// sleepFragmentDelayLx is the per-fragment pacing delay on the branch that cannot ask the kernel
// for acknowledgements (tcpConn is nil: a detoured or otherwise wrapped connection).
//
// It is a wait on the handshake path, so it obeys the same rule as the ACK wait: Close ends it. The
// handshake deadline reaches this package only through Close (the TLS layer closes the connection
// when the context ends), which is why the bare time.Sleep here was a hole - a cancelled handshake
// still paid every remaining delay while the socket was already closed.
func (c *Conn) sleepFragmentDelayLx() error {
	c.lx.init()
	if sleepAckFallback(c.lx.closed, c.fallbackDelay) {
		return nil
	}
	return net.ErrClosed
}

// Close ends a pending ACK wait before closing the connection: the close of the
// socket would otherwise wait for the polling loop to release it.
func (c *Conn) Close() error {
	c.lx.init()
	c.lx.closeOnce.Do(c.lx.close)
	return c.Conn.Close()
}
