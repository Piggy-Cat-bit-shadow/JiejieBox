//go:build windows

package mieru

import (
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// Go's syscall constants on Windows are synthetic: EAFNOSUPPORT, EPROTONOSUPPORT and EADDRNOTAVAIL
// are APPLICATION_ERROR+iota, which never equals the number Winsock returns. common/dialer/
// windows_socket_errors.go already carries both spellings for the same reason, and
// docs/fork/v016-core-final-closure.md records it. These are the real WSA codes for the three errors
// that mean the IPv6 family or the loopback address is absent.
const (
	wsaEAFNOSUPPORT    = syscall.Errno(10047)
	wsaEPROTONOSUPPORT = syscall.Errno(10043)
	wsaEADDRNOTAVAIL   = syscall.Errno(10049)
)

func ipv6UnavailableErrnos() []error {
	return []error{
		syscall.EAFNOSUPPORT,
		syscall.EPROTONOSUPPORT,
		syscall.EADDRNOTAVAIL,
		wsaEAFNOSUPPORT,
		wsaEPROTONOSUPPORT,
		wsaEADDRNOTAVAIL,
	}
}

// TestIPv6UnavailableRecognisesRealWinsockErrno makes sure the classifier accepts the numbers the
// operating system really produces, not just Go's synthetic constants. Binding an IPv6 address this
// host does not own makes Winsock itself return WSAEADDRNOTAVAIL, so the last case is a genuine OS
// error rather than a hand-built one.
func TestIPv6UnavailableRecognisesRealWinsockErrno(t *testing.T) {
	for _, errno := range []syscall.Errno{wsaEAFNOSUPPORT, wsaEPROTONOSUPPORT, wsaEADDRNOTAVAIL} {
		require.True(t, ipv6LoopbackUnavailableError(errno), "WSA errno %d must count as no IPv6", errno)
		require.True(t, ipv6LoopbackUnavailableError(&net.OpError{
			Op:  "listen",
			Net: "tcp6",
			Err: os.NewSyscallError("bind", errno),
		}), "wrapped WSA errno %d must count as no IPv6", errno)
	}
	listener, err := net.Listen("tcp6", "[2001:db8::1]:0")
	if err == nil {
		require.NoError(t, listener.Close())
		t.Skip("this host owns 2001:db8::1, so the operating system returned no bind error")
	}
	require.True(t, ipv6LoopbackUnavailableError(err),
		"the operating system really returned %v; the classifier must accept the real Winsock number", err)
}
