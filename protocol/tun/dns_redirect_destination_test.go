package tun

// A DNS query from a link-local IPv6 source must be rewritten before the router sees it.
//
// # The defect this closes
//
// Auto-redirect hijacked the query (the verdict said ActionHijackDNS) and then handed it to
// `Inbound.NewDNSPacket` with its ORIGINAL destination. A host that only has a link-local address sends
// to a link-local or otherwise unroutable destination, so the reply went nowhere and the client saw no
// answer - which reads as "auto-redirect does not hijack DNS" rather than "the reply had no route back".
//
// The rewriting needs an address the host can route to, so it applies only when the operator configured
// an inet6 DNS address. With none configured there is nothing to rewrite to, and the query must be left
// exactly as it was rather than being sent somewhere arbitrary.

import (
	"net/netip"
	"testing"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func TestLinkLocalDNSIsRewrittenToTheConfiguredAddress(t *testing.T) {
	inbound := &Inbound{redirectDNSAddress: netip.MustParseAddr("fd00::53")}
	handler := (*autoRedirectHandler)(inbound)

	source := M.SocksaddrFrom(netip.MustParseAddr("fe80::1"), 44444)
	destination := M.SocksaddrFrom(netip.MustParseAddr("fe80::2"), 53)

	rewritten := handler.redirectDNSDestination(source, destination)
	require.Equal(t, "fd00::53", rewritten.Addr.String(),
		"the query must be answered from an address the link-local host can route back to")
	require.Equal(t, uint16(53), rewritten.Port)
}

func TestRedirectionOnlyAppliesToLinkLocalSources(t *testing.T) {
	inbound := &Inbound{redirectDNSAddress: netip.MustParseAddr("fd00::53")}
	handler := (*autoRedirectHandler)(inbound)
	destination := M.SocksaddrFrom(netip.MustParseAddr("fe80::2"), 53)

	globalSource := M.SocksaddrFrom(netip.MustParseAddr("2001:db8::1"), 44444)
	require.Equal(t, destination, handler.redirectDNSDestination(globalSource, destination),
		"a globally addressed source can be answered directly; rewriting it would be a surprise")

	v4Source := M.SocksaddrFrom(netip.MustParseAddr("192.0.2.1"), 44444)
	require.Equal(t, destination, handler.redirectDNSDestination(v4Source, destination),
		"the link-local problem is an IPv6 one; IPv4 sources keep their destination")

	otherPortSource := M.SocksaddrFrom(netip.MustParseAddr("fe80::1"), 44444)
	otherDestination := M.SocksaddrFrom(netip.MustParseAddr("fe80::2"), 853)
	require.Equal(t, otherDestination, handler.redirectDNSDestination(otherPortSource, otherDestination),
		"only port 53 is DNS; rewriting other ports would capture traffic we did not hijack")
}

func TestNoRedirectionWithoutAConfiguredAddress(t *testing.T) {
	// No inet6 DNS address configured: there is no routable destination to rewrite to, so the query must
	// be left alone rather than sent to the zero address.
	inbound := &Inbound{}
	handler := (*autoRedirectHandler)(inbound)

	source := M.SocksaddrFrom(netip.MustParseAddr("fe80::1"), 44444)
	destination := M.SocksaddrFrom(netip.MustParseAddr("fe80::2"), 53)

	require.Equal(t, destination, handler.redirectDNSDestination(source, destination))
}
