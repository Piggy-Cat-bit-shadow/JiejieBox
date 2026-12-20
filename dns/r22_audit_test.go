package dns

import (
	"context"
	"net"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// Round 22 audit: the name-wide NXDOMAIN cache is a second cache read path. An exact-cache hit
// must pass the caller's response checker (the legacy address-limit policy), and a cached
// NXDOMAIN that answers another QTYPE is still a cache hit. It used to return before the checker,
// so a rule-set/address-limit policy change could be bypassed for the negative TTL by asking a
// different record type for the same name.
func TestR22CachedNXDomainRunsTheResponseChecker(t *testing.T) {
	transport := &negativeTransport{respond: func(request *mDNS.Msg) *mDNS.Msg {
		return nxdomainResponse(request, 300, 300)
	}}
	client := newNegativeClient(t, transport)

	first, err := client.Exchange(context.Background(), transport, negativeQuery("ads.example.", mDNS.TypeA),
		adapter.DNSQueryOptions{}, func(*mDNS.Msg) bool { return true })
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Equal(t, mDNS.RcodeNameError, first.Rcode)
	require.EqualValues(t, 1, transport.count())

	checked := 0
	rejected, err := client.Exchange(context.Background(), transport, negativeQuery("ads.example.", mDNS.TypeAAAA),
		adapter.DNSQueryOptions{}, func(*mDNS.Msg) bool {
			checked++
			return false
		})
	require.ErrorIs(t, err, ErrResponseRejectedCached,
		"a name-wide NXDOMAIN hit is a cache hit and must obey the response checker")
	require.Nil(t, rejected)
	require.Equal(t, 1, checked, "the checker must actually run on the NXDOMAIN cache hit")
	require.EqualValues(t, 1, transport.count(), "a rejected cache hit must not query upstream")

	// The rejection is not an eviction: a caller whose checker accepts the same verdict still gets
	// it locally, and without a second upstream query.
	accepted, err := client.Exchange(context.Background(), transport, negativeQuery("ads.example.", mDNS.TypeAAAA),
		adapter.DNSQueryOptions{}, func(*mDNS.Msg) bool { return true })
	require.NoError(t, err)
	require.NotNil(t, accepted)
	require.Equal(t, mDNS.RcodeNameError, accepted.Rcode)
	require.Equal(t, mDNS.TypeAAAA, accepted.Question[0].Qtype)
	require.EqualValues(t, 1, transport.count())
}

// Round 22 audit: the exported FixedResponseTXT/FixedResponseMX helpers set TypeA in the RR header.
// Packing then writes a TXT/MX RDATA under an A type, so a caller that uses this public helper
// cannot send the record it asked for (and unpacking interprets it as the wrong RR). There is no
// production caller in this repository today, but the exported helper contract is still wrong.
func TestR22FixedResponseTXTAndMXCarryTheirOwnType(t *testing.T) {
	txtQuestion := mDNS.Question{Name: "txt.example.", Qtype: mDNS.TypeTXT, Qclass: mDNS.ClassINET}
	txt := FixedResponseTXT(7, txtQuestion, []string{"hello"}, 60)
	require.Len(t, txt.Answer, 1)
	require.Equal(t, mDNS.TypeTXT, txt.Answer[0].Header().Rrtype)
	packed, err := txt.Pack()
	require.NoError(t, err)
	var decodedTXT mDNS.Msg
	require.NoError(t, decodedTXT.Unpack(packed))
	require.IsType(t, &mDNS.TXT{}, decodedTXT.Answer[0], "a packed TXT helper response must unpack as TXT")

	mxQuestion := mDNS.Question{Name: "mx.example.", Qtype: mDNS.TypeMX, Qclass: mDNS.ClassINET}
	mx := FixedResponseMX(9, mxQuestion, []*net.MX{{Pref: 10, Host: "mail.example."}}, 60)
	require.Len(t, mx.Answer, 1)
	require.Equal(t, mDNS.TypeMX, mx.Answer[0].Header().Rrtype)
	packed, err = mx.Pack()
	require.NoError(t, err)
	var decodedMX mDNS.Msg
	require.NoError(t, decodedMX.Unpack(packed))
	require.IsType(t, &mDNS.MX{}, decodedMX.Answer[0], "a packed MX helper response must unpack as MX")
}
