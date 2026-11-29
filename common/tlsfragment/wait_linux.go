package tf

import (
	"context"
	"net"
	"time"

	"github.com/sagernet/sing/common/control"

	"golang.org/x/sys/unix"
)

func writeAndWaitAck(ctx context.Context, conn *net.TCPConn, payload []byte, fallbackDelay time.Duration) (bool, error) {
	_, err := conn.Write(payload)
	if err != nil {
		return false, err
	}
	err = control.Conn(conn, func(fd uintptr) error {
		start := time.Now()
		for {
			select {
			case <-ctx.Done():
				// The write already succeeded; only this wait is over.
				return errAckWaitBudget
			default:
			}
			tcpInfo, err := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
			if err != nil {
				return err
			}
			if tcpInfo.Unacked == 0 {
				if time.Since(start) <= 20*time.Millisecond {
					// under transparent proxy
					if !sleepAckFallback(ctx, fallbackDelay) {
						return errAckWaitBudget
					}
				}
				return nil
			}
			if !sleepAckPoll(ctx) {
				return errAckWaitBudget
			}
		}
	})
	return true, err
}
