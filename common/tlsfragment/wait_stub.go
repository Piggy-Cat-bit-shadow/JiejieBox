//go:build !(linux || darwin || windows)

package tf

import (
	"context"
	"net"
	"time"
)

func writeAndWaitAck(ctx context.Context, conn *net.TCPConn, payload []byte, fallbackDelay time.Duration) (bool, error) {
	_, err := conn.Write(payload)
	if err != nil {
		return false, err
	}
	if !sleepAckFallback(ctx, fallbackDelay) {
		return true, errAckWaitBudget
	}
	return true, nil
}
