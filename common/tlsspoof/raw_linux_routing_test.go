//go:build linux

package tlsspoof

import (
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing/common/control"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// TestInheritRoutingCopiesDeviceMarkAndSource pins the Linux routing inheritance.
//
// This test does NOT need a live spoofing exchange: the defect the inheritance fixes is
// that Linux routes an IP_HDRINCL packet by the RAW SOCKET's device, mark and bound source
// (raw_sendmsg), not by the addresses in the header the caller built. Those three inputs
// are exactly what inheritRouting copies, and each one is read back from the raw socket
// here, so a future change that drops one of them fails rather than silently sending the
// fake ClientHello out of the wrong interface.
//
// It requires root because SO_BINDTODEVICE and SO_MARK need CAP_NET_RAW / CAP_NET_ADMIN -
// the same privilege the production path already needs for TCP_REPAIR.
func TestInheritRoutingCopiesDeviceMarkAndSource(t *testing.T) {
	requireRoot(t)

	const routingMark = 0x51f

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	client, err := net.Dial("tcp4", listener.Addr().String())
	require.NoError(t, err)
	defer client.Close()
	tcpConn := client.(*net.TCPConn)
	src := netip.MustParseAddrPort(tcpConn.LocalAddr().String())

	require.NoError(t, control.Conn(tcpConn, func(raw uintptr) error {
		fd := int(raw)
		// The connection is pinned to loopback and carries a policy-routing mark, which
		// is the shape a real deployment uses when the tunnel's traffic is routed by
		// `ip rule fwmark ...` rather than by the main table.
		require.NoError(t, unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, "lo"))
		return unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK, routingMark)
	}))

	rawFD, err := unix.Socket(unix.AF_INET, unix.SOCK_RAW, unix.IPPROTO_TCP)
	require.NoError(t, err)
	defer unix.Close(rawFD)
	require.NoError(t, unix.SetsockoptInt(rawFD, unix.IPPROTO_IP, unix.IP_HDRINCL, 1))

	// The test's own src is the loopback address the TCP socket is bound to.
	require.True(t, src.Addr().Is4())
	require.NoError(t, inheritRouting(rawFD, int(clientFD(t, tcpConn)), src),
		"inheritRouting must copy the routing inputs, not fail on them")

	device, err := unix.GetsockoptString(rawFD, unix.SOL_SOCKET, unix.SO_BINDTODEVICE)
	require.NoError(t, err)
	require.Equal(t, "lo", device,
		"the raw socket must be bound to the TCP connection's interface, or Linux routes "+
			"the spoofed packet by a different path than the connection it impersonates")

	mark, err := unix.GetsockoptInt(rawFD, unix.SOL_SOCKET, unix.SO_MARK)
	require.NoError(t, err)
	require.Equal(t, routingMark, mark,
		"the raw socket must carry the TCP connection's SO_MARK, or a policy route that "+
			"selected the interface by mark is lost for the spoofed packet")

	bound, err := unix.Getsockname(rawFD)
	require.NoError(t, err)
	boundAddr, isInet4 := bound.(*unix.SockaddrInet4)
	require.True(t, isInet4, "an IPv4 raw socket must report an IPv4 local address")
	require.Equal(t, src.Addr().As4(), boundAddr.Addr,
		"the raw socket must be bound to the connection's source address so the kernel "+
			"performs the same source-address route selection")
}

// TestInheritRoutingWithoutRoutingInputsStillBindsTheSource covers the ordinary socket:
// no SO_BINDTODEVICE and no mark must not fail, and the source bind must still happen.
func TestInheritRoutingWithoutRoutingInputsStillBindsTheSource(t *testing.T) {
	requireRoot(t)

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	client, err := net.Dial("tcp4", listener.Addr().String())
	require.NoError(t, err)
	defer client.Close()
	tcpConn := client.(*net.TCPConn)
	src := netip.MustParseAddrPort(tcpConn.LocalAddr().String())

	rawFD, err := unix.Socket(unix.AF_INET, unix.SOCK_RAW, unix.IPPROTO_TCP)
	require.NoError(t, err)
	defer unix.Close(rawFD)
	require.NoError(t, unix.SetsockoptInt(rawFD, unix.IPPROTO_IP, unix.IP_HDRINCL, 1))

	require.NoError(t, inheritRouting(rawFD, int(clientFD(t, tcpConn)), src))

	device, err := unix.GetsockoptString(rawFD, unix.SOL_SOCKET, unix.SO_BINDTODEVICE)
	require.NoError(t, err)
	require.Empty(t, device,
		"an unbound TCP socket must leave the raw socket's interface unbound rather than "+
			"inventing one")

	mark, err := unix.GetsockoptInt(rawFD, unix.SOL_SOCKET, unix.SO_MARK)
	require.NoError(t, err)
	require.Zero(t, mark, "an unmarked TCP socket must not give the raw socket a mark")

	bound, err := unix.Getsockname(rawFD)
	require.NoError(t, err)
	boundAddr, isInet4 := bound.(*unix.SockaddrInet4)
	require.True(t, isInet4)
	require.Equal(t, src.Addr().As4(), boundAddr.Addr,
		"the source bind must still happen when no socket-level routing input is set")
}

// clientFD extracts the socket descriptor of a net.TCPConn.
func clientFD(t *testing.T, tcpConn *net.TCPConn) uintptr {
	t.Helper()
	raw, err := tcpConn.SyscallConn()
	require.NoError(t, err)
	var fd uintptr
	require.NoError(t, raw.Control(func(current uintptr) { fd = current }))
	require.NotZero(t, fd)
	return fd
}
