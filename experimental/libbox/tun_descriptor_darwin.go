package libbox

import "golang.org/x/sys/unix"

// isPacketFlowDescriptor reports whether the descriptor the platform handed over is the
// AF_UNIX/SOCK_DGRAM socketpair of a PacketFlow bridge, rather than a utun control socket.
//
// It is only consulted after UTUN_OPT_IFNAME failed, so the remaining question is "is this a
// usable packet transport or a broken utun?". Two facts separate them:
//
//   - a packet-flow transport is a datagram socket (a utun control socket is one too, which is
//     why the peer check matters);
//   - its peer is a Unix-domain socket - the socketpair's other end - while a utun control
//     socket's peer is a SockaddrCtl. An unconnected or broken descriptor is rejected by the
//     getpeername error itself.
func isPacketFlowDescriptor(fd int32) bool {
	socketType, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_TYPE)
	if err != nil || socketType != unix.SOCK_DGRAM {
		return false
	}
	peer, err := unix.Getpeername(int(fd))
	if err != nil {
		return false
	}
	if _, isControl := peer.(*unix.SockaddrCtl); isControl {
		return false
	}
	_, isUnix := peer.(*unix.SockaddrUnix)
	return isUnix
}
