package dhcp

// The MAIN in-kernel search path: a DHCP-derived DNS server that also supplies search domains.
//
// # What this file is really pinning
//
// dns/transport/dhcp is the only transport in this tree that still expands a search list on the
// main resolution path (the local transport's expansion was removed upstream in 3f2a908d7, before
// this tree's base). Its candidate order comes from nameList and its exchange policy comes from
// transport.ExchangeNames, so the two halves have to be tested together: nameList alone can be
// right while the walk stops at the wrong rcode, and the walk alone can be right while the candidate
// list is empty or misordered.
//
// The acceptance shape is the one the audit named: two search domains, the first answering NXDOMAIN
// immediately and the second holding the A record. The client must receive the second suffix's
// answer, attributed to the name it asked, and the first suffix's NXDOMAIN must neither cancel the
// second branch nor be written into the answer.

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxDNS "github.com/sagernet/sing-box/dns"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// dhcpSearchServer is one DHCP-derived server: it records the names it was actually asked and
// answers from a function keyed on the question.
type dhcpSearchServer struct {
	boxDNS.TransportAdapter
	recorder *dhcpSearchRecorder
	answer   func(question mDNS.Question) (*mDNS.Msg, error)
}

type dhcpSearchRecorder struct {
	access sync.Mutex
	order  []string
}

func (r *dhcpSearchRecorder) record(name string) {
	r.access.Lock()
	r.order = append(r.order, name)
	r.access.Unlock()
}

func (r *dhcpSearchRecorder) exchanged() []string {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]string(nil), r.order...)
}

func (s *dhcpSearchServer) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (s *dhcpSearchServer) Reset() {}

func (s *dhcpSearchServer) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	question := message.Question[0]
	s.recorder.record(question.Name)
	return s.answer(question)
}

func (s *dhcpSearchServer) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	response, err := s.Exchange(ctx, message)
	callback(response, err)
}

func exchangeDHCPSearch(t *testing.T, transport *Transport, state *transportState, message *mDNS.Msg) (*mDNS.Msg, error) {
	t.Helper()
	type result struct {
		response *mDNS.Msg
		err      error
	}
	delivered := make(chan result, 1)
	transport.exchangeWithTransports(context.Background(), message, state, func(response *mDNS.Msg, err error) {
		delivered <- result{response: response, err: err}
	})
	select {
	case got := <-delivered:
		return got.response, got.err
	case <-time.After(5 * time.Second):
		t.Fatal("the search must always call back exactly once")
		return nil, nil
	}
}

// TestTwoSearchDomainsAnswerTheSuffixThatResolves is the acceptance case on the main path.
func TestTwoSearchDomainsAnswerTheSuffixThatResolves(t *testing.T) {
	recorder := new(dhcpSearchRecorder)
	servers := []adapter.DNSTransport{&dhcpSearchServer{
		recorder: recorder,
		answer: func(question mDNS.Question) (*mDNS.Msg, error) {
			switch question.Name {
			case "host.corp1.example.":
				return &mDNS.Msg{
					MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeNameError, Response: true},
					Question: []mDNS.Question{question},
				}, nil
			case "host.corp2.example.":
				return &mDNS.Msg{
					MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeSuccess, Response: true},
					Question: []mDNS.Question{question},
					Answer: []mDNS.RR{&mDNS.A{
						Hdr: mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
						A:   net.IPv4(192, 0, 2, 64),
					}},
				}, nil
			default:
				return nil, errors.New("the bare name must not be asked while a search suffix answers")
			}
		},
	}}
	state := &transportState{
		search:           []string{"corp1.example.", "corp2.example."},
		serverTransports: servers,
	}
	transport := &Transport{attempts: 1}
	question := mDNS.Question{Name: "host.", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}

	response, err := exchangeDHCPSearch(t, transport, state, &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 31, RecursionDesired: true},
		Question: []mDNS.Question{question},
	})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{"host.corp1.example.", "host.corp2.example."}, recorder.exchanged(),
		"the NXDOMAIN on the first suffix must not cancel the second suffix")
	require.Equal(t, mDNS.RcodeSuccess, response.Rcode)
	require.Len(t, response.Answer, 1)
	require.Equal(t, []mDNS.Question{question}, response.Question,
		"the question section must carry the client's question, not the probed FQDN")
	require.Equal(t, "host.", response.Answer[0].Header().Name,
		"the answer's owner must be restored to the name the client asked")
	require.Equal(t, net.IPv4(192, 0, 2, 64), response.Answer[0].(*mDNS.A).A)
}

// A SERVFAIL on a search suffix is not an answer about the name: the second suffix and then the
// bare name are still owed. This is the same contract the helper enforces for every search list.
func TestSERVFAILOnASuffixDoesNotEndTheDHCPSearch(t *testing.T) {
	recorder := new(dhcpSearchRecorder)
	servers := []adapter.DNSTransport{&dhcpSearchServer{
		recorder: recorder,
		answer: func(question mDNS.Question) (*mDNS.Msg, error) {
			if question.Name == "host.corp1.example." {
				return &mDNS.Msg{
					MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeServerFailure, Response: true},
					Question: []mDNS.Question{question},
				}, nil
			}
			return &mDNS.Msg{
				MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeSuccess, Response: true},
				Question: []mDNS.Question{question},
				Answer: []mDNS.RR{&mDNS.A{
					Hdr: mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
					A:   net.IPv4(192, 0, 2, 65),
				}},
			}, nil
		},
	}}
	state := &transportState{
		search:           []string{"corp1.example."},
		serverTransports: servers,
	}
	transport := &Transport{attempts: 1}
	question := mDNS.Question{Name: "host.", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}

	response, err := exchangeDHCPSearch(t, transport, state, &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 32, RecursionDesired: true},
		Question: []mDNS.Question{question},
	})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{"host.corp1.example.", "host."}, recorder.exchanged(),
		"a SERVFAIL on the suffix must fall through to the bare name")
	require.Equal(t, mDNS.RcodeSuccess, response.Rcode)
	require.Len(t, response.Answer, 1)
}
