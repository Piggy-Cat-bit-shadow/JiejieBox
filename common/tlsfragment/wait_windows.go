package tf

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/sagernet/sing/common/winiphlpapi"

	"golang.org/x/sys/windows"
)

func writeAndWaitAck(ctx context.Context, conn *net.TCPConn, payload []byte, fallbackDelay time.Duration) (bool, error) {
	start := time.Now()
	err := winiphlpapi.WriteAndWaitAck(ctx, conn, payload)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			// The API is unavailable for this socket; write here and fall back to the fixed delay.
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
		return false, err
	}
	if time.Since(start) <= 20*time.Millisecond {
		if !sleepAckFallback(ctx, fallbackDelay) {
			return true, errAckWaitBudget
		}
	}
	return true, nil
}
