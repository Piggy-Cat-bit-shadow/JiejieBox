package mieru

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// The Windows per-transport port exclusions are what make "one number free for both TCP and UDP"
// non-trivial. On the reference host BOTH address families exclude 51042-51941 for TCP and
// 51659-52558 for UDP, so 51942-52558 binds for TCP and never for UDP while 51042-51658 is the
// mirror image. Both of the tests below drive the real probe over that band, so they are only
// meaningful where those tables exist.
const (
	excludedMixedFamilyFirst = 51942
	excludedMixedFamilyLast  = 52558
)

// requireExclusionBandSkipIfAbsent reports whether this host still refuses UDP inside the band the
// tests below depend on. The tables move when Hyper-V/winnat reservations change, so the tests skip
// with a diagnostic instead of asserting a host fact that no longer holds.
func requireExclusionBandSkipIfAbsent(t *testing.T, host, udpNetwork, tcpNetwork string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("per-transport port exclusions this exercises are a Windows feature")
	}
	address := net.JoinHostPort(host, fmt.Sprint(excludedMixedFamilyFirst))
	packetConn, udpErr := net.ListenPacket(udpNetwork, address)
	if udpErr == nil {
		require.NoError(t, packetConn.Close())
		t.Skipf("this host no longer refuses %s on %s; the exclusion band moved", udpNetwork, address)
	}
	listener, tcpErr := net.Listen(tcpNetwork, address)
	if tcpErr != nil {
		t.Skipf("this host refuses %s on %s too; the band shape changed", tcpNetwork, address)
	}
	require.NoError(t, listener.Close())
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
			requireExclusionBandSkipIfAbsent(t, family.host, family.udpNetwork, family.tcpNetwork)
			// Start inside the band and allow enough candidates to reach the far side of it.
			port, err := probeLoopbackPort(t, family.host, family.udpNetwork, family.tcpNetwork,
				excludedMixedFamilyFirst, excludedMixedFamilyLast-excludedMixedFamilyFirst+64, 0)
			require.NoError(t, err)
			require.Greater(t, int(port), excludedMixedFamilyLast,
				"the probe must return a number past the band instead of reusing a refused one")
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
			requireExclusionBandSkipIfAbsent(t, family.host, family.udpNetwork, family.tcpNetwork)
			port, err := probeLoopbackPort(t, family.host, family.udpNetwork, family.tcpNetwork,
				excludedMixedFamilyFirst, 32, 0)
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
