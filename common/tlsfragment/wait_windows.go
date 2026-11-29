package tf

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/sagernet/sing/common/winiphlpapi"

	"golang.org/x/sys/windows"
)

// winAckWait is the platform API behind a seam: the two failure stages it can produce (before the write and
// after it) are indistinguishable from a real socket on this host, so they are tested through this variable.
var winAckWait = winiphlpapi.WriteAndWaitAck

func writeAndWaitAck(ctx context.Context, conn *net.TCPConn, payload []byte, fallbackDelay time.Duration) (bool, error) {
	start := time.Now()
	err := winAckWait(ctx, conn, payload)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			// ACCESS_DENIED is reported when the EStats query is not permitted, which happens BEFORE any
			// payload is written. Writing here is therefore the only write; if the API had written first this
			// branch would put the payload on the wire twice.
			if _, writeErr := conn.Write(payload); writeErr != nil {
				return false, writeErr
			}
			if !sleepAckFallback(ctx, fallbackDelay) {
				return true, errAckWaitBudget
			}
			return true, nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			// WriteAndWaitAck writes first: a context error means the write went out and the wait was ended.
			return true, errAckWaitBudget
		}
		// Any other error leaves the stage unknown. Report the failure and do NOT write again: a duplicate
		// fragment is worse than a fragment that may not have gone out, because the peer would see two.
		return false, err
	}
	if time.Since(start) <= 20*time.Millisecond {
		if !sleepAckFallback(ctx, fallbackDelay) {
			return true, errAckWaitBudget
		}
	}
	return true, nil
}
