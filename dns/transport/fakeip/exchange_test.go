package fakeip

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/dns"

	"github.com/stretchr/testify/require"

	mDNS "github.com/miekg/dns"
)

// exchangeStoreSpy satisfies adapter.FakeIPStore without a backing store. Any
// allocation attempt is counted so a regression cannot silently claim an address.
type exchangeStoreSpy struct {
	adapter.FakeIPStore
	createCalls int
}

func (s *exchangeStoreSpy) Create(string, bool) (netip.Addr, error) {
	s.createCalls++
	return netip.Addr{}, nil
}

func TestExchangeServiceQueriesReturnEmptySuccessWithoutAllocation(t *testing.T) {
	for _, qtype := range []uint16{mDNS.TypeHTTPS, mDNS.TypeSVCB} {
		t.Run(mDNS.TypeToString[qtype], func(t *testing.T) {
			store := &exchangeStoreSpy{}
			transport := &Transport{store: store, inet4Enabled: true, inet6Enabled: true}
			message := &mDNS.Msg{
				MsgHdr:   mDNS.MsgHdr{Id: 0x7631, RecursionDesired: true},
				Question: []mDNS.Question{{Name: "www.example.com.", Qtype: qtype, Qclass: mDNS.ClassINET}},
			}

			response, err := transport.Exchange(context.Background(), message)

			require.NoError(t, err)
			require.NotNil(t, response)
			require.Equal(t, dns.FixedResponseStatus(message, mDNS.RcodeSuccess), response)
			require.Equal(t, uint16(0x7631), response.Id)
			require.True(t, response.Response)
			require.Equal(t, mDNS.RcodeSuccess, response.Rcode)
			require.Equal(t, message.Question, response.Question)
			require.Empty(t, response.Answer)
			require.Empty(t, response.Ns)
			require.Empty(t, response.Extra)
			require.Zero(t, store.createCalls, "service queries must not allocate a FakeIP address")
		})
	}
}

func TestExchangeUnsupportedQueryTypeStillFailsWithoutAllocation(t *testing.T) {
	store := &exchangeStoreSpy{}
	transport := &Transport{store: store, inet4Enabled: true, inet6Enabled: true}
	message := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 0x7632, RecursionDesired: true},
		Question: []mDNS.Question{{Name: "www.example.com.", Qtype: mDNS.TypeTXT, Qclass: mDNS.ClassINET}},
	}

	response, err := transport.Exchange(context.Background(), message)

	require.Nil(t, response)
	require.EqualError(t, err, "only IP queries are supported by fakeip")
	require.Zero(t, store.createCalls, "unsupported queries must not allocate a FakeIP address")
}
