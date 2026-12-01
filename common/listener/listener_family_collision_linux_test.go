//go:build linux

package listener

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/internal/testport"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// The collision this file asserts only exists where the platform lets the v6 wildcard answer v4.
//
// # Why it is a Linux test
//
// Go creates a socket for network "udp" on "::" without setting IPV6_V6ONLY, so the kernel default
// decides. On Linux that default is 0 - `net.ipv6.bindv6only=0` - and the socket is DUAL-STACK: it
// accepts IPv4 traffic, and it makes the v4 wildcard on the same port unbindable. On Windows and the
// BSDs the default is v6-only, so the collision does not arise and a test written here would pass
// vacuously. MEASURED on this repository's Windows host: "udp" on [::]:P then "udp4" on 0.0.0.0:P
// both succeed.
//
// The build tag is not a convenience. Without it the test would run on Windows, pass because the
// platform hides the defect, and be read as evidence that the defect is fixed - which is the exact
// failure mode the explicit-family fix is about.

// TestDualStackWildcardCollidesAndExplicitFamilyDoesNot is the regression for the operator-visible
// symptom: a v4 listener and a v6 listener could not be configured side by side.
//
// It has three parts, and the first is what makes the other two meaningful: it demonstrates that this
// host really does default to dual-stack. Without that precondition the test could pass on a host where
// the collision is impossible, and prove nothing.
func TestDualStackWildcardCollidesAndExplicitFamilyDoesNot(t *testing.T) {
	ctx := context.Background()
	var listenConfig net.ListenConfig

	// --- part 1+2: the preconditions, and the explicit udp6 socket on the same number ----
	ipv6Conn, port := bindDualStackAndExplicitIPv6(t)
	defer ipv6Conn.Close()

	// --- part 3: the fixed behaviour, on the same port ------------------------------------
	ipv4Conn, err := listenConfig.ListenPacket(ctx,
		NetworkWithAddressFamily("udp", netip.IPv4Unspecified()),
		netip.AddrPortFrom(netip.IPv4Unspecified(), uint16(port)).String())
	require.NoError(t, err,
		"with the family stated explicitly the IPv4 wildcard MUST bind on the same port the IPv6 "+
			"wildcard holds. This is the regression: before the fix it failed with 'address already "+
			"in use' and a v4 listener could not coexist with a v6 listener at all")
	defer ipv4Conn.Close()

	// --- part 4: and the kernel must agree the socket is v6-only ---------------------------
	// Reading IPV6_V6ONLY back is the direct statement of the contract, and it is stronger than
	// inferring exclusivity from a successful bind.
	rawConn, err := ipv6Conn.(*net.UDPConn).SyscallConn()
	require.NoError(t, err)
	var v6Only int
	controlErr := rawConn.Control(func(fd uintptr) {
		v6Only, err = unix.GetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_V6ONLY)
	})
	require.NoError(t, controlErr)
	require.NoError(t, err)
	require.Equal(t, 1, v6Only,
		"the udp6 socket must have IPV6_V6ONLY set to 1. A 0 here means the socket is dual-stack "+
			"despite the explicit network name, and the v4 wildcard would only appear to be independent")
}

// wildcardBindAttempts bounds the retry around the number probe below.
const wildcardBindAttempts = 32

// bindDualStackAndExplicitIPv6 obtains one number that satisfies BOTH preconditions this file needs,
// and returns the explicit udp6 socket the fixed behaviour is asserted on:
//
//  1. `"udp"` on `[::]` is DUAL-STACK on this host, witnessed by `"udp4"` on `0.0.0.0:<port>` being
//     refused while the v6 wildcard holds it;
//  2. after that socket is closed, an explicit `"udp6"` socket binds the SAME number.
//
// # Why this retries, and what may still skip
//
// wildcardUDPPort releases the number it probed, so an unrelated socket - including another test on
// this shared host - can take it before either bind below. The sequence is therefore retried, and the
// budget is spent with the last error reported. A skip is reserved for testport.IPv6Unavailable, i.e.
// an errno that NAMES a missing IPv6 family (EAFNOSUPPORT / EPROTONOSUPPORT / EADDRNOTAVAIL, plus the
// real Winsock numbers on Windows). The previous form skipped on ANY bind error, so a taken port
// (EADDRINUSE) read as "this host has no IPv6 stack" and silently deleted this test from the run while
// `go test` exited 0. This is the same retry-plus-classifier shape as
// listener_family_socket_test.go's bindExplicitFamilyPair, which is the fixed sibling of this file.
func bindDualStackAndExplicitIPv6(t *testing.T) (net.PacketConn, int) {
	t.Helper()
	ctx := context.Background()
	var listenConfig net.ListenConfig
	var lastErr error
	for attempt := 0; attempt < wildcardBindAttempts; attempt++ {
		port := wildcardUDPPort(t)
		dualStack, err := listenConfig.ListenPacket(ctx, "udp",
			netip.AddrPortFrom(netip.IPv6Unspecified(), uint16(port)).String())
		if err != nil {
			if testport.IPv6Unavailable(err) {
				t.Skipf("SKIP (not a pass): this host has no IPv6 wildcard to bind - the errno names a "+
					"missing IPv6 family, which is the only cause testport.IPv6Unavailable accepts: %v", err)
			}
			lastErr = err
			continue
		}
		collision, collisionErr := listenConfig.ListenPacket(ctx, "udp4",
			netip.AddrPortFrom(netip.IPv4Unspecified(), uint16(port)).String())
		if collisionErr == nil {
			_ = collision.Close()
			_ = dualStack.Close()
			t.Fatalf("precondition: this host must default to DUAL-STACK for 'udp' on '::', otherwise " +
				"this test cannot observe the defect and must not be treated as evidence. Set " +
				"net.ipv6.bindv6only=0, or accept that the Linux default is what this asserts")
		}
		_ = dualStack.Close()
		// The explicit family comes from the production helper, exactly as part 3's v4 half does:
		// if NetworkWithAddressFamily stopped naming the family here, this bind would stay
		// dual-stack and part 4's IPV6_V6ONLY read (and part 3's v4 bind) would catch it.
		ipv6Conn, err := listenConfig.ListenPacket(ctx,
			NetworkWithAddressFamily("udp", netip.IPv6Unspecified()),
			netip.AddrPortFrom(netip.IPv6Unspecified(), uint16(port)).String())
		if err != nil {
			if testport.IPv6Unavailable(err) {
				t.Skipf("SKIP (not a pass): this host has no IPv6 stack to bind udp6 on - the errno names "+
					"a missing IPv6 family, which is the only cause testport.IPv6Unavailable accepts: %v", err)
			}
			lastErr = err
			continue
		}
		return ipv6Conn, port
	}
	t.Fatalf("could not establish a dual-stack IPv6 wildcard plus an explicit udp6 bind on one number "+
		"after %d numbers (last error: %v). A bind error that does not name a missing IPv6 family is "+
		"reported here instead of skipping the test", wildcardBindAttempts, lastErr)
	return nil, 0
}
