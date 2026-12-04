package libbox

import (
	E "github.com/sagernet/sing/common/exceptions"
	"golang.org/x/sys/unix"
)

const (
	// #define SYSPROTO_CONTROL 2 - the kernel-control protocol family a utun socket is created on.
	sysprotoControl = 2
	// #define UTUN_OPT_IFNAME 2 - the interface name, understood by the utun control handler.
	utunOptionIfName = 2
)

// getTunnelName returns the interface name of a handed-over utun control socket.
//
// The identity check is not decoration. XNU dispatches a getsockopt whose level is not SOL_SOCKET
// to the socket's own protocol handler, so option 2 means UTUN_OPT_IFNAME on a utun control socket
// and LOCAL_PEERPID on a connected UNIX-domain socket. Asking an AF_UNIX datagram socketpair for
// "the interface name" therefore SUCCEEDS and returns the peer's pid, which is exactly how a
// packet-flow descriptor was classified as a direct utun on a real Mac (the CI finding). Only a
// control socket may be asked: anything else is reported as not-a-tun so classifyHandover can keep
// its packet-flow branch.
func getTunnelName(fd int32) (string, error) {
	peer, err := unix.Getpeername(int(fd))
	if err != nil {
		return "", E.Cause(err, "descriptor is not a connected socket")
	}
	if _, isControl := peer.(*unix.SockaddrCtl); !isControl {
		return "", E.New("descriptor is not a utun control socket")
	}
	name, err := unix.GetsockoptString(int(fd), sysprotoControl, utunOptionIfName)
	if err != nil {
		return "", E.Cause(err, "query utun interface name")
	}
	if name == "" {
		return "", E.New("utun control socket returned an empty interface name")
	}
	return name, nil
}
