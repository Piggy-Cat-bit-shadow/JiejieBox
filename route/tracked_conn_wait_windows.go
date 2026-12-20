//go:build windows

package route

import (
	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"
)

// Keep the underlying connection's read-waiter choice when a tracked connection
// is used as a connected PacketReader.
//
// trackedConn exposes SyscallConn so TCP splice callers can reach the socket.
// sing's generic waiter selection checks syscall.Conn before following
// Upstream, so without this delegation a tracked UDP flow bypasses udpConn's
// corrected waiter and the Windows raw read waiter turns a legal zero-length
// datagram into io.EOF. Delegating preserves the normal TCP raw waiter and uses
// the connected UDP waiter that distinguishes empty datagrams.
func (c *trackedConn) CreateReadWaiter() (N.ReadWaiter, bool) {
	return bufio.CreateReadWaiter(c.Conn)
}

func (c *trackedConn) CreateVectorisedReadWaiter() (N.VectorisedReadWaiter, bool) {
	return bufio.CreateVectorisedReadWaiter(c.Conn)
}

var (
	_ N.ReadWaitCreator           = (*trackedConn)(nil)
	_ N.VectorisedReadWaitCreator = (*trackedConn)(nil)
)
