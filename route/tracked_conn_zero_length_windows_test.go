//go:build windows

package route

import (
	"fmt"
	"net"
	"testing"

	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// TestTrackedConnUsesPinnedGenericZeroDatagramWaiter keeps the exact
// trackedConn/udpConn path that previously needed a main-tree waiter override.
// The c9c5041 generic Windows waiter must now be selected and preserve a real
// zero-length UDP datagram through trackedConn's SyscallConn path.
func TestTrackedConnUsesPinnedGenericZeroDatagramWaiter(t *testing.T) {
	var conn any = (*trackedConn)(nil)
	_, hasSingleOverride := conn.(N.ReadWaitCreator)
	require.False(t, hasSingleOverride,
		"trackedConn must not retain the temporary CreateReadWaiter override")
	_, hasVectorisedOverride := conn.(N.VectorisedReadWaitCreator)
	require.False(t, hasVectorisedOverride,
		"trackedConn must not retain the temporary CreateVectorisedReadWaiter override")

	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer listener.Close()
	client, err := net.DialUDP("udp4", nil, listener.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	defer client.Close()
	tracked := &trackedConn{Conn: client}

	waiter, ok := bufio.CreateReadWaiter(tracked)
	require.True(t, ok)
	require.Contains(t, fmt.Sprintf("%T", waiter), "syscallReadWaiter",
		"trackedConn must go straight to the fixed generic waiter")
	waiter.InitializeReadWaiter(N.ReadWaitOptions{MTU: 1500})

	clientAddress := client.LocalAddr().(*net.UDPAddr)
	_, err = listener.WriteToUDP([]byte{}, clientAddress)
	require.NoError(t, err)
	empty, err := waiter.WaitReadBuffer()
	require.NoError(t, err,
		"generic trackedConn waiter misclassified a zero-length datagram as EOF")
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
