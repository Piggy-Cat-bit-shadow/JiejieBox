package mieru

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// The Windows per-transport port exclusions are what make "one number free for both TCP and UDP"
// non-trivial. On the reference host BOTH address families exclude 51042-51941 for TCP and
// 51659-52558 for UDP, so 51942-52558 binds for TCP and never for UDP while 51042-51658 is the
// mirror image. Both tests below measure the contiguous UDP-refused run starting at
// excludedMixedFamilyFirst on the host actually running them, so a moved or porous table narrows
// the band instead of asserting a host fact that no longer holds.
const (
	excludedMixedFamilyFirst = 51942
	excludedMixedFamilyLast  = 52558
)

// requireExclusionBandSkipIfAbsent measures the contiguous run that starts at
// excludedMixedFamilyFirst and refuses UDP while accepting TCP, and returns its last port.
//
// The tables move when Hyper-V/winnat reservations change, and they are not guaranteed to stay
// contiguous. The original guard sampled only the band's first port, so a host whose first hole sat
// INSIDE the documented band (this one: TCP and UDP both bind 52004) failed the assertion for a host
// fact rather than for a probe defect. Measuring the run keeps the regression meaningful: the probe
// must still step over every UDP-refused candidate and return a number past the run it actually had
// to skip, and the same run feeds the exhaustion half below.
func requireExclusionBandSkipIfAbsent(t *testing.T, host, udpNetwork, tcpNetwork string) int {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("per-transport port exclusions this exercises are a Windows feature")
	}
	bandEnd := excludedMixedFamilyFirst - 1
	for port := excludedMixedFamilyFirst; port <= excludedMixedFamilyLast; port++ {
		address := net.JoinHostPort(host, strconv.Itoa(port))
		packetConn, udpErr := net.ListenPacket(udpNetwork, address)
		if udpErr == nil {
			require.NoError(t, packetConn.Close())
			break
		}
		bandEnd = port
	}
	if bandEnd < excludedMixedFamilyFirst {
		address := net.JoinHostPort(host, strconv.Itoa(excludedMixedFamilyFirst))
		t.Skipf("this host no longer refuses %s on %s; the exclusion band moved", udpNetwork, address)
	}
	// The shape that makes the walk non-trivial is "UDP refused, TCP available": a number refused
	// for both transports would be skipped by any probe and prove nothing about the two-transport
	// scan. Check both ends of the measured run.
	for _, port := range []int{excludedMixedFamilyFirst, bandEnd} {
		address := net.JoinHostPort(host, strconv.Itoa(port))
		listener, tcpErr := net.Listen(tcpNetwork, address)
		if tcpErr != nil {
			t.Skipf("this host refuses %s on %s too; the band shape changed", tcpNetwork, address)
		}
		require.NoError(t, listener.Close())
	}
	return bandEnd
}

// TestPortProbeWalksPastAnExcludedBand is the C5-P2-01 regression: the probe must step over numbers
// that only one transport can bind and return one that both can. Before the candidate scan existed,
// the IPv6 helper drew from the ephemeral allocator, so an allocator inside this band exhausted its
// retries and the caller skipped - which silently removed two business cases while `go test` still
// exited 0.
func TestPortProbeWalksPastAnExcludedBand(t *testing.T) {
	families := []struct {
		name       string
		host       string
		udpNetwork string
		tcpNetwork string
	}{
		{"ipv4", "127.0.0.1", "udp", "tcp"},
		{"ipv6", "::1", "udp6", "tcp6"},
	}
	for _, family := range families {
		t.Run(family.name, func(t *testing.T) {
			bandEnd := requireExclusionBandSkipIfAbsent(t, family.host, family.udpNetwork, family.tcpNetwork)
			// Start inside the measured run and allow enough candidates to reach the far side of it.
			port, err := probeLoopbackPort(t, family.host, family.udpNetwork, family.tcpNetwork,
				excludedMixedFamilyFirst, bandEnd-excludedMixedFamilyFirst+64, 0)
			require.NoError(t, err)
			require.Greater(t, int(port), bandEnd,
				"the probe must return a number past the run instead of reusing a refused one")
			// The returned number really is usable for both transports.
			packetConn, packetErr := net.ListenPacket(family.udpNetwork, net.JoinHostPort(family.host, fmt.Sprint(port)))
			require.NoError(t, packetErr)
			require.NoError(t, packetConn.Close())
			listener, listenErr := net.Listen(family.tcpNetwork, net.JoinHostPort(family.host, fmt.Sprint(port)))
			require.NoError(t, listenErr)
			require.NoError(t, listener.Close())
		})
	}
}

// TestPortProbeExhaustionIsAnError pins the other half of C5-P2-01: when IPv6 is usable but no
// candidate works, the helper must fail loudly. A scan confined to the UDP-refused band cannot
// succeed, so the error path is exercised with the host's real tables and no synthetic sockets.
func TestPortProbeExhaustionIsAnError(t *testing.T) {
	for _, family := range []struct {
		name       string
		host       string
		udpNetwork string
		tcpNetwork string
	}{
		{"ipv4", "127.0.0.1", "udp", "tcp"},
		{"ipv6", "::1", "udp6", "tcp6"},
	} {
		t.Run(family.name, func(t *testing.T) {
			bandEnd := requireExclusionBandSkipIfAbsent(t, family.host, family.udpNetwork, family.tcpNetwork)
			port, err := probeLoopbackPort(t, family.host, family.udpNetwork, family.tcpNetwork,
				excludedMixedFamilyFirst, bandEnd-excludedMixedFamilyFirst+1, 0)
			require.Error(t, err, "every candidate in the band is UDP-refused, so the scan cannot succeed")
			require.Zero(t, port)
			require.Contains(t, err.Error(), family.udpNetwork,
				"the reported error must name the transport that refused the candidate")
		})
	}
}

// TestIPv6LoopbackUnavailableClassification is the C6-P2-01 regression. The two IPv6 fixtures may be
// skipped only when the error says the platform has no IPv6 family or no loopback address. Address
// occupation, access denial, resource exhaustion and unknown failures must reach the fatal path,
// otherwise `go test` exits 0 while both IPv6 business cases silently disappear.
func TestIPv6LoopbackUnavailableClassification(t *testing.T) {
	// Every errno the platform lists as "no IPv6 here" must be accepted, including the real Winsock
	// numbers that Windows adds on top of Go's synthetic constants.
	for _, errno := range ipv6UnavailableErrnos() {
		require.True(t, ipv6LoopbackUnavailableError(errno),
			"%v means the stack has no IPv6 loopback, so a skip is legitimate", errno)
	}
	maySkip := []struct {
		name string
		err  error
	}{
		{"address family unsupported", syscall.EAFNOSUPPORT},
		{"protocol unsupported", syscall.EPROTONOSUPPORT},
		{"loopback address not assigned", syscall.EADDRNOTAVAIL},
		{"wrapped by net.OpError and os.SyscallError", &net.OpError{
			Op:  "listen",
			Net: "tcp6",
			Err: os.NewSyscallError("socket", syscall.EAFNOSUPPORT),
		}},
	}
	for _, testCase := range maySkip {
		t.Run("skip/"+testCase.name, func(t *testing.T) {
			require.True(t, ipv6LoopbackUnavailableError(testCase.err),
				"%v means the stack has no IPv6 loopback, so a skip is legitimate", testCase.err)
		})
	}
	mustFail := []struct {
		name string
		err  error
	}{
		{"nil", nil},
		{"address occupied by another process", syscall.EADDRINUSE},
		{"access denied", syscall.EACCES},
		{"out of memory", syscall.ENOMEM},
		{"descriptor limit", syscall.EMFILE},
		{"unknown failure", errors.New("some other failure")},
		{"wrapped address occupation", &net.OpError{
			Op:  "listen",
			Net: "tcp6",
			Err: os.NewSyscallError("bind", syscall.EADDRINUSE),
		}},
	}
	for _, testCase := range mustFail {
		t.Run("fail/"+testCase.name, func(t *testing.T) {
			require.False(t, ipv6LoopbackUnavailableError(testCase.err),
				"%v must fail the test instead of skipping it", testCase.err)
		})
	}
}
