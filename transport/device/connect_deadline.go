package device

import (
	"context"

	C "github.com/sagernet/sing-box/constant"
)

// connectTimeout is the connect budget for TCP dials through a userspace stack.
// It is a var so package tests can exercise the budget in milliseconds.
var connectTimeout = C.TCPTimeout

// ConnectContext bounds the connect phase of a TCP dial through a userspace
// network stack. The stack's SYN retransmission schedule is otherwise the only
// bound when the caller supplied no deadline.
//
// The returned context is for the connect only; the caller cancels it when the
// dial returns, so it cannot outlive the connect into the returned connection.
// An earlier caller deadline is never extended: context.WithTimeout only
// tightens the parent's deadline.
func ConnectContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, connectTimeout)
}
