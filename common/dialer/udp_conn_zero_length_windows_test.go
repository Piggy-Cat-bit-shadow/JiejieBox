//go:build windows

package dialer

import (
	"net"
	"testing"

	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// TestUDPConnReadWaiterPreservesZeroLengthDatagram uses a real connected UDP
// socket and the same read-waiter selection CopyPacket uses for a direct
// outbound. A zero-byte datagram is a delivered datagram, not EOF, and it must
// also leave the connection usable for the following datagram.
func TestUDPConnReadWaiterPreservesZeroLengthDatagram(t *testing.T) {
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer listener.Close()
	client, err := net.DialUDP("udp4", nil, listener.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	defer client.Close()

	rawConn, err := client.SyscallConn()
	require.NoError(t, err)
	conn := &udpConn{Conn: client, rawConn: rawConn}
	waiter, ok := bufio.CreateReadWaiter(conn)
	require.True(t, ok, "connected UDP must use the Unix-style read waiter")
	waiter.InitializeReadWaiter(N.ReadWaitOptions{MTU: 1500})

	clientAddress := client.LocalAddr().(*net.UDPAddr)
	_, err = listener.WriteToUDP([]byte{}, clientAddress)
	require.NoError(t, err)
	empty, err := waiter.WaitReadBuffer()
	require.NoError(t, err,
		"a zero-length UDP datagram was mistaken for end-of-file by the read waiter")
	require.NotNil(t, empty)
	require.Zero(t, empty.Len())
	empty.Release()

	_, err = listener.WriteToUDP([]byte("after-empty"), clientAddress)
	require.NoError(t, err)
	next, err := waiter.WaitReadBuffer()
	require.NoError(t, err)
	require.Equal(t, "after-empty", string(next.Bytes()))
	next.Release()
}
