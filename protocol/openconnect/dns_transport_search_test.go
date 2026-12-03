package openconnect

// The search list of a pushed OpenConnect DNS configuration, on the transport that owns it.
//
// # Why these tests exist
//
// The search contract was fixed once in dns/transport (ExchangeNames, used by the DHCP transport)
// and the fix was NOT applied here: this transport writes its own candidate walk, so the same two
// defects survived in it - a SERVFAIL on a search suffix counted as an answer, and a transport that
// reported (nil, nil) panicked inside the question-restoration step before any caller-side check
// could run. Both are visible only through this transport, so the call sites are part of the fix.

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/dns"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// openConnectSearchRecorder records the order the candidates were actually EXCHANGED in.
type openConnectSearchRecorder struct {
	access sync.Mutex
	order  []string
}

func (r *openConnectSearchRecorder) record(name string) {
	r.access.Lock()
	r.order = append(r.order, name)
	r.access.Unlock()
}

func (r *openConnectSearchRecorder) exchanged() []string {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]string(nil), r.order...)
}

// openConnectSearchResolver is one pushed resolver: it answers from a function keyed on the question.
type openConnectSearchResolver struct {
	dns.TransportAdapter
	recorder *openConnectSearchRecorder
	answer   func(question mDNS.Question) (*mDNS.Msg, error)
}

func (r *openConnectSearchResolver) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (r *openConnectSearchResolver) Reset() {}

func (r *openConnectSearchResolver) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	question := message.Question[0]
	r.recorder.record(question.Name)
	return r.answer(question)
}

func (r *openConnectSearchResolver) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	response, err := r.Exchange(ctx, message)
	callback(response, err)
}

func openConnectSearchQuestion(name string) mDNS.Question {
	return mDNS.Question{Name: name, Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}
}

func openConnectSearchAnswer(question mDNS.Question, address net.IP) *mDNS.Msg {
	return &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeSuccess, Response: true},
		Question: []mDNS.Question{question},
		Answer: []mDNS.RR{&mDNS.A{
			Hdr: mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
			A:   address,
		}},
	}
}

func openConnectSearchRcode(question mDNS.Question, rcode int) *mDNS.Msg {
	return &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Rcode: rcode, Response: true},
		Question: []mDNS.Question{question},
	}
}

// newOpenConnectSearchTransport wires the two per-suffix resolvers into their routes and a default
// resolver that must never be reached while a suffix answers.
func newOpenConnectSearchTransport(recorder *openConnectSearchRecorder, first, second func(question mDNS.Question) (*mDNS.Msg, error)) *DNSTransport {
	firstResolver := &openConnectSearchResolver{recorder: recorder, answer: first}
	secondResolver := &openConnectSearchResolver{recorder: recorder, answer: second}
	fallback := &openConnectSearchResolver{
		recorder: recorder,
		answer: func(mDNS.Question) (*mDNS.Msg, error) {
			return nil, errors.New("the bare name must not be asked while a suffix still answers")
		},
	}
	return &DNSTransport{
		routes: []openConnectDNSRoute{
			{domain: "corp1.example.", resolvers: []adapter.DNSTransport{firstResolver}},
			{domain: "corp2.example.", resolvers: []adapter.DNSTransport{secondResolver}},
		},
		searchDomains:          []string{"corp1.example.", "corp2.example."},
		acceptSearchDomain:     true,
		acceptDefaultResolvers: false,
		defaultResolvers:       []adapter.DNSTransport{fallback},
	}
}

func exchangeOpenConnectSearch(t *testing.T, transport *DNSTransport, message *mDNS.Msg) (*mDNS.Msg, error) {
	t.Helper()
	type result struct {
		response *mDNS.Msg
		err      error
	}
	delivered := make(chan result, 1)
	transport.ExchangeAsync(context.Background(), message, func(response *mDNS.Msg, err error) {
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

// The acceptance case: two pushed search domains, the first says NXDOMAIN immediately, the second
// resolves. The second suffix's answer must be the client's answer, attributed to the name the
// client asked - not to the probed FQDN, and not an NXDOMAIN from the first suffix.
func TestSearchDomainsAnswerTheSuffixThatResolves(t *testing.T) {
	recorder := new(openConnectSearchRecorder)
	answerAddress := net.IPv4(192, 0, 2, 54)
	transport := newOpenConnectSearchTransport(recorder,
		func(question mDNS.Question) (*mDNS.Msg, error) {
			return openConnectSearchRcode(question, mDNS.RcodeNameError), nil
		},
		func(question mDNS.Question) (*mDNS.Msg, error) {
			return openConnectSearchAnswer(question, answerAddress), nil
		},
	)
	question := openConnectSearchQuestion("host.")

	response, err := exchangeOpenConnectSearch(t, transport, &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 17, RecursionDesired: true},
		Question: []mDNS.Question{question},
	})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{"host.corp1.example.", "host.corp2.example."}, recorder.exchanged(),
		"the NXDOMAIN on the first suffix must not cancel the second suffix, and the bare name is "+
			"not owed while a suffix answers")
	require.Equal(t, mDNS.RcodeSuccess, response.Rcode)
	require.Len(t, response.Answer, 1, "the answer must be the one the resolving suffix returned")
	require.Equal(t, []mDNS.Question{question}, response.Question,
		"the question section must carry the client's question, not the probed FQDN")
	require.Equal(t, "host.", response.Answer[0].Header().Name,
		"the answer's owner must be restored to the name the client asked; a record left under the "+
			"probed FQDN is in the wrong namespace and a stub resolver discards it")
	require.Equal(t, answerAddress, response.Answer[0].(*mDNS.A).A)
}

// A SERVFAIL is a statement about the server, not about the name: the search must continue. This
// transport used to stop here and hand the client SERVFAIL for a name its second suffix resolved.
func TestSearchDomainsContinuePastSERVFAIL(t *testing.T) {
	recorder := new(openConnectSearchRecorder)
	answerAddress := net.IPv4(192, 0, 2, 55)
	transport := newOpenConnectSearchTransport(recorder,
		func(question mDNS.Question) (*mDNS.Msg, error) {
			return openConnectSearchRcode(question, mDNS.RcodeServerFailure), nil
		},
		func(question mDNS.Question) (*mDNS.Msg, error) {
			return openConnectSearchAnswer(question, answerAddress), nil
		},
	)
	question := openConnectSearchQuestion("host.")

	response, err := exchangeOpenConnectSearch(t, transport, &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 18, RecursionDesired: true},
		Question: []mDNS.Question{question},
	})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{"host.corp1.example.", "host.corp2.example."}, recorder.exchanged(),
		"a SERVFAIL on a search suffix must not end the walk")
	require.Equal(t, mDNS.RcodeSuccess, response.Rcode)
	require.Len(t, response.Answer, 1)
	require.Equal(t, answerAddress, response.Answer[0].(*mDNS.A).A)
}

// A transport that reports (nil, nil) is a bug, not an answer; the walk must continue and no step
// may dereference the missing message. The restoration step used to panic on it.
func TestSearchDomainsReportATransportThatAnswersNothing(t *testing.T) {
	recorder := new(openConnectSearchRecorder)
	transport := newOpenConnectSearchTransport(recorder,
		func(mDNS.Question) (*mDNS.Msg, error) {
			return nil, nil
		},
		func(question mDNS.Question) (*mDNS.Msg, error) {
			return openConnectSearchAnswer(question, net.IPv4(192, 0, 2, 56)), nil
		},
	)
	question := openConnectSearchQuestion("host.")

	response, err := exchangeOpenConnectSearch(t, transport, &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 19, RecursionDesired: true},
		Question: []mDNS.Question{question},
	})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, mDNS.RcodeSuccess, response.Rcode,
		"a transport that answers nothing must not end the search")
	require.Len(t, response.Answer, 1)
}
