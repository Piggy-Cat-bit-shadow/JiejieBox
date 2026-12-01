package testport

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
)

// TestIPv6UnavailableClassification pins which errors may turn a fixture into a skip.
func TestIPv6UnavailableClassification(t *testing.T) {
	maySkip := []struct {
		name string
		err  error
	}{
		{"address family unsupported", syscall.EAFNOSUPPORT},
		{"protocol unsupported", syscall.EPROTONOSUPPORT},
		{"loopback address not assigned", syscall.EADDRNOTAVAIL},
		{"wrapped by net.OpError and os.SyscallError", &net.OpError{
			Op:  "listen",
			Net: "udp6",
			Err: os.NewSyscallError("socket", syscall.EAFNOSUPPORT),
		}},
	}
	for _, errno := range RealWinsockErrnos() {
		maySkip = append(maySkip, struct {
			name string
			err  error
		}{"real Winsock errno", errno})
	}
	for _, testCase := range maySkip {
		if !IPv6Unavailable(testCase.err) {
			t.Errorf("%s: %v must be treated as an unavailable stack", testCase.name, testCase.err)
		}
	}

	mustFail := []struct {
		name string
		err  error
	}{
		{"nil", nil},
		{"address occupied", syscall.EADDRINUSE},
		{"access denied", syscall.EACCES},
		{"out of memory", syscall.ENOMEM},
		{"unknown failure", errors.New("some other failure")},
		{"wrapped address occupation", &net.OpError{
			Op:  "listen",
			Net: "udp6",
			Err: os.NewSyscallError("bind", syscall.EADDRINUSE),
		}},
	}
	for _, testCase := range mustFail {
		if IPv6Unavailable(testCase.err) {
			t.Errorf("%s: %v must fail the test instead of skipping it", testCase.name, testCase.err)
		}
	}
}

// TestIPv6UnavailableRecognisesTheRealWinsockErrorOfThisHost binds an IPv6 address this host does not
// own, so the assertion runs against an error the operating system produced rather than a constant.
func TestIPv6UnavailableRecognisesTheRealWinsockErrorOfThisHost(t *testing.T) {
	listener, err := net.Listen("tcp6", "[2001:db8::1]:0")
	if err == nil {
		_ = listener.Close()
		t.Skip("this host owns 2001:db8::1, so the operating system returned no bind error")
	}
	if !IPv6Unavailable(err) {
		t.Errorf("the operating system really returned %v; the classifier must accept that errno", err)
	}
}
