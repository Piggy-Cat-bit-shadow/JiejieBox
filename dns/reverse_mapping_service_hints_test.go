package dns

// HTTPS/SVCB address hints belong in the reverse-mapping cache.
//
// # The gap these pin
//
// reverseMappingAnswersFrom used to read only *mDNS.A and *mDNS.AAAA and `continue` on everything
// else, so an HTTPS answer whose ipv4hint/ipv6hint names the addresses of the service produced no
// mapping at all. The records carry the same address evidence an A/AAAA answer carries - an address
// the resolver said belongs to the owner name - and this repository already parses them for route
// matching (adapter.DNSResponseAddresses, adapter/inbound.go:269-300), so the extraction path exists
// and only the reverse-mapping switch was missing it.
//
// # Why HTTPS and SVCB are both handled
//
// In github.com/miekg/dns an HTTPS record is a distinct type that embeds SVCB (svcb.go:218-229,
// dns@v1.1.72), and both carry SVCBIPv4Hint/SVCBIPv6Hint in the same Value list. RFC 9460 says
// everything valid for SVCB applies to HTTPS; there is no protocol reason to drop the SVCB half, so
// the expansion is shared rather than duplicated for one type.
//
// # What must NOT change
//
// The existing prefix rules stay in force exactly where they were: a non-positive TTL adds nothing
// (freelru's lifetime zero means "never expire", so caching a do-not-cache answer would make it
// permanent), and a FakeIP transport adds nothing (a fake address is a stand-in for a name, not
// something the resolver said the name means). The A/AAAA paths keep their behaviour byte for byte.

import (
	"net"
	"net/netip"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// fakeIPReverseMappingTransport is the minimum DNSTransport the extraction needs: it asks only
// Type(), and the FakeIP exclusion is exactly the question being tested.
type fakeIPReverseMappingTransport struct {
	adapter.DNSTransport
}

func (fakeIPReverseMappingTransport) Type() string { return C.DNSTypeFakeIP }

// reverseMappingAnswersByAddress keys the extracted answers by address so the assertions are about
// the address set and its names, not about slice order.
func reverseMappingAnswersByAddress(answers []reverseMappingAnswer) map[netip.Addr]reverseMappingAnswer {
	byAddress := make(map[netip.Addr]reverseMappingAnswer, len(answers))
	for _, answer := range answers {
		byAddress[answer.address] = answer
	}
	return byAddress
}

// TestReverseMappingAnswersFromExpandsHTTPSAddressHints is the primary case: an HTTPS answer with
// both hints, under the owner name and lifetime the record itself carries.
func TestReverseMappingAnswersFromExpandsHTTPSAddressHints(t *testing.T) {
	message := new(mDNS.Msg)
	message.SetQuestion("service.example.", mDNS.TypeHTTPS)
	response := httpsHintResponse(message, 300)

	answers := reverseMappingAnswersFrom(response, nil)
	require.Len(t, answers, 2,
		"an HTTPS answer carrying an ipv4hint and an ipv6hint must produce one mapping per hint")

	byAddress := reverseMappingAnswersByAddress(answers)
	ipv4, loaded := byAddress[netip.MustParseAddr("192.0.2.7")]
	require.True(t, loaded, "the ipv4hint address must be mapped: an HTTPS hint is address evidence")
	require.Equal(t, "service.example", ipv4.domain,
		"the mapped name is the record's owner name, not the SVCB target")
	require.Equal(t, 300*time.Second, ipv4.lifetime,
		"the mapping lifetime is the record TTL")

	ipv6, loaded := byAddress[netip.MustParseAddr("2001:db8::7")]
	require.True(t, loaded, "the ipv6hint address must be mapped")
	require.Equal(t, "service.example", ipv6.domain)
	require.Equal(t, 300*time.Second, ipv6.lifetime)
}

// TestReverseMappingAnswersFromExpandsSVCBAddressHints covers the other type of the same family,
// which carries the identical key-values.
func TestReverseMappingAnswersFromExpandsSVCBAddressHints(t *testing.T) {
	response := &mDNS.Msg{Answer: []mDNS.RR{&mDNS.SVCB{
		Hdr: mDNS.RR_Header{
			Name:   "_dns.service.example.",
			Rrtype: mDNS.TypeSVCB,
			Class:  mDNS.ClassINET,
			Ttl:    120,
		},
		Priority: 1,
		Target:   ".",
		Value: []mDNS.SVCBKeyValue{
			&mDNS.SVCBIPv4Hint{Hint: []net.IP{net.IPv4(192, 0, 2, 8).To4()}},
			&mDNS.SVCBIPv6Hint{Hint: []net.IP{net.ParseIP("2001:db8::8")}},
		},
	}}}

	answers := reverseMappingAnswersFrom(response, nil)
	require.Len(t, answers, 2, "an SVCB answer carrying both hints must produce one mapping per hint")

	byAddress := reverseMappingAnswersByAddress(answers)
	ipv4, loaded := byAddress[netip.MustParseAddr("192.0.2.8")]
	require.True(t, loaded)
	require.Equal(t, "_dns.service.example", ipv4.domain)
	require.Equal(t, 120*time.Second, ipv4.lifetime)

	ipv6, loaded := byAddress[netip.MustParseAddr("2001:db8::8")]
	require.True(t, loaded)
	require.Equal(t, "_dns.service.example", ipv6.domain)
	require.Equal(t, 120*time.Second, ipv6.lifetime)
}

// TestReverseMappingHTTPSHintsRespectTheExistingPrefixRules keeps the two exclusions in force for
// the new record types: they are the reasons the extraction is guarded at all, not A/AAAA details.
func TestReverseMappingHTTPSHintsRespectTheExistingPrefixRules(t *testing.T) {
	t.Run("zero TTL adds nothing", func(t *testing.T) {
		message := new(mDNS.Msg)
		message.SetQuestion("zero.example.", mDNS.TypeHTTPS)

		answers := reverseMappingAnswersFrom(httpsHintResponse(message, 0), nil)
		require.Empty(t, answers,
			"a zero-TTL answer must not become a reverse mapping: freelru's lifetime 0 means NEVER "+
				"expire, so this would be a permanent name for the address")
	})

	t.Run("FakeIP transport adds nothing", func(t *testing.T) {
		message := new(mDNS.Msg)
		message.SetQuestion("fake.example.", mDNS.TypeHTTPS)

		answers := reverseMappingAnswersFrom(httpsHintResponse(message, 300), fakeIPReverseMappingTransport{})
		require.Empty(t, answers,
			"a FakeIP placeholder is not an answer the resolver gave about the name")
	})
}

// TestReverseMappingAnswersFromStillReadsAAndAAAA is the regression guard on the existing paths: the
// new switch arms must not have changed how A and AAAA are read, including the zero-TTL skip.
func TestReverseMappingAnswersFromStillReadsAAndAAAA(t *testing.T) {
	response := &mDNS.Msg{Answer: []mDNS.RR{
		&mDNS.A{
			Hdr: mDNS.RR_Header{Name: "v4.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 300},
			A:   net.IPv4(192, 0, 2, 10).To4(),
		},
		&mDNS.AAAA{
			Hdr:  mDNS.RR_Header{Name: "v6.example.", Rrtype: mDNS.TypeAAAA, Class: mDNS.ClassINET, Ttl: 120},
			AAAA: net.ParseIP("2001:db8::10"),
		},
		&mDNS.A{
			Hdr: mDNS.RR_Header{Name: "uncacheable.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 0},
			A:   net.IPv4(192, 0, 2, 11).To4(),
		},
	}}

	answers := reverseMappingAnswersFrom(response, nil)
	require.Len(t, answers, 2, "A and AAAA keep producing one mapping each, and zero TTL is still skipped")

	byAddress := reverseMappingAnswersByAddress(answers)
	ipv4, loaded := byAddress[netip.MustParseAddr("192.0.2.10")]
	require.True(t, loaded, "the A record must still be read")
	require.Equal(t, "v4.example", ipv4.domain)
	require.Equal(t, 300*time.Second, ipv4.lifetime)

	ipv6, loaded := byAddress[netip.MustParseAddr("2001:db8::10")]
	require.True(t, loaded, "the AAAA record must still be read")
	require.Equal(t, "v6.example", ipv6.domain)
	require.Equal(t, 120*time.Second, ipv6.lifetime)

	_, loaded = byAddress[netip.MustParseAddr("192.0.2.11")]
	require.False(t, loaded, "a zero-TTL A record must still be skipped")
}
