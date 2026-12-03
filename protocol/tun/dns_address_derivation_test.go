package tun

// The DNS hijack address must be derivable before it is asked for.
//
// # The crash this covers
//
// With an explicit hijack mode and no operator-supplied dns_address, this package asks sing-tun to
// derive one: the address after the first IPv4 prefix, or the first IPv6 address as a fallback. An
// IPv4-only TUN whose prefix is a /31 or /32 has neither - and the pinned derivation dereferences
// the empty IPv6 slice while building its own error message, so the GETTER panics. That took the
// whole process down during tunnel startup, and a configuration mistake was reported as a crash.
//
// # What is pinned here
//
// The shape is rejected as a startup error that names the three ways out, every derivable shape
// keeps working, and a disabled hijack mode is not rejected for a derivation it never performs.

import (
	"net/netip"
	"testing"

	tun "github.com/sagernet/sing-tun"

	"github.com/stretchr/testify/require"
)

// The exact shape that used to panic: IPv4-only, a /32, no dns_address, hijack requested.
//
// The assertion is on the returned error rather than on a recovered panic: a panic here is the
// defect, not the contract, and this test would fail by taking the test binary down.
func TestConfigureDNSHijackReportsAnUnderivableAddress(t *testing.T) {
	inbound := &Inbound{
		tunOptions: tun.Options{
			Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/32")},
			DNSMode:      tun.DNSModeHijack,
		},
	}

	err := inbound.configureDNSHijack()
	require.Error(t, err, "an underivable hijack address must be a startup error, not a panic")
	require.Contains(t, err.Error(), "172.19.0.1/32")
	require.Contains(t, err.Error(), "dns_address",
		"the error must name the configuration that resolves it")
	require.Empty(t, inbound.dnsHijackAddress)
}

// A /31 is the other prefix with no successor, and it fails the same way.
func TestConfigureDNSHijackReportsAnUnderivableSlash31(t *testing.T) {
	inbound := &Inbound{
		tunOptions: tun.Options{
			Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/31")},
			DNSMode:      tun.DNSModeHijack,
		},
	}

	require.Error(t, inbound.configureDNSHijack())
}

// Every shape with a derivable answer keeps working: a /30 has a successor, an explicit dns_address
// is used as given, and an IPv6 address is the documented fallback.
func TestConfigureDNSHijackKeepsEveryDerivableShape(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		options   tun.Options
		wantAddrs []netip.Addr
	}{
		{
			name: "slash30 successor",
			options: tun.Options{
				Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")},
				DNSMode:      tun.DNSModeHijack,
			},
			wantAddrs: []netip.Addr{netip.MustParseAddr("172.19.0.2")},
		},
		{
			name: "explicit dns_address at slash32",
			options: tun.Options{
				Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/32")},
				DNSAddress:   []netip.Addr{netip.MustParseAddr("172.19.0.53")},
				DNSMode:      tun.DNSModeHijack,
			},
			wantAddrs: []netip.Addr{netip.MustParseAddr("172.19.0.53")},
		},
		{
			name: "inet6 fallback at slash32",
			options: tun.Options{
				Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/32")},
				Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")},
				DNSMode:      tun.DNSModeHijack,
			},
			wantAddrs: []netip.Addr{netip.MustParseAddr("fdfe:dcba:9876::2")},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			inbound := &Inbound{tunOptions: testCase.options}
			require.NoError(t, inbound.configureDNSHijack())
			require.Equal(t, testCase.wantAddrs, inbound.dnsHijackAddress)
		})
	}
}

// A TUN that does not hijack DNS never derives the address, so the undeliverable shape is not a
// configuration error there - rejecting it would break profiles that legitimately run a /32 with
// their own resolver.
func TestConfigureDNSHijackDoesNotValidateADisabledMode(t *testing.T) {
	inbound := &Inbound{
		tunOptions: tun.Options{
			Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/32")},
			DNSMode:      tun.DNSModeDisabled,
		},
	}

	require.NoError(t, inbound.configureDNSHijack())
	require.Empty(t, inbound.dnsHijackAddress)
}

// A shape whose derivation names nothing is still a WORKING tunnel and must not be refused.
//
// The derived address is only an extra destination that is hijacked on every port. Every query to
// port 53 is hijacked by rule regardless (dnsHijackByPort), and that rule is what carries DNS on
// darwin - the stack there never asks for the derived address, and the Network Extension treats
// getDNSServerAddress' error as "no DNS servers to set" - and on Linux without resolvectl. These
// shapes used to start; a round that tightened the validation into a startup error was reverted,
// and this pins the acceptance so the tightening cannot return unnoticed.
func TestConfigureDNSHijackAcceptsAnUnderivableAddress(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		options tun.Options
	}{
		{"v6 only /128", tun.Options{
			Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/128")},
			DNSMode:      tun.DNSModeHijack,
		}},
		{"v6 only /127", tun.Options{
			Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/127")},
			DNSMode:      tun.DNSModeHijack,
		}},
		{"v4 /32 plus v6 /128, both without a successor", tun.Options{
			Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/32")},
			Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/128")},
			DNSMode:      tun.DNSModeHijack,
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			inbound := &Inbound{tunOptions: testCase.options}
			require.NoError(t, inbound.configureDNSHijack(),
				"an underivable address must not refuse a tunnel whose port rule still hijacks DNS")
			require.Empty(t, inbound.dnsHijackAddress)
			require.True(t, inbound.dnsHijackByPort,
				"the by-port rule is what carries DNS when the derived address is missing")
		})
	}
}

// An IPv6 prefix WITH a successor is a valid fallback and keeps working.
func TestConfigureDNSHijackAcceptsAnIPv6Successor(t *testing.T) {
	inbound := &Inbound{
		tunOptions: tun.Options{
			Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")},
			DNSMode:      tun.DNSModeHijack,
		},
	}

	require.NoError(t, inbound.configureDNSHijack())
	require.Equal(t, []netip.Addr{netip.MustParseAddr("fdfe:dcba:9876::2")}, inbound.dnsHijackAddress)
}
