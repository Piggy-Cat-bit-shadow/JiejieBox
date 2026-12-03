package transport

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	mDNS "github.com/miekg/dns"
)

// These tests pin the search-list contract ExchangeNames implements for the
// DHCP DNS transport: the candidate order, which answers end the search, how an
// NXDOMAIN is attributed back to the question the client actually asked, and -
// the one case this file was written for - that a FAILED lookup is not reported
// as a definitive negative answer.
//
// The contract had no test at all before this file. Every function under test
// is reachable only through a DHCP-derived DNS server that also supplies search
// domains, which is exactly the configuration where a wrong NXDOMAIN is
// invisible: the client caches "this name does not exist" and the failure it
// would have retried never happens again.

// searchFixture answers each candidate from a canned table and records the
// order the candidates were actually EXCHANGED in.
//
// The order has to be recorded at exchange time and not where the exchanger is
// built: ExchangeNames builds one exchanger per candidate up front, so a record
// kept in exchangerFor would list every candidate whether or not it was reached.
type searchFixture struct {
	answers map[string]func() (*mDNS.Msg, error)
	access  sync.Mutex
	order   []string
	async   bool
}

func (f *searchFixture) record(fqdn string) {
	f.access.Lock()
	f.order = append(f.order, fqdn)
	f.access.Unlock()
}

func (f *searchFixture) exchanged() []string {
	f.access.Lock()
	defer f.access.Unlock()
	return append([]string(nil), f.order...)
}

func (f *searchFixture) exchangerFor(fqdn string) AsyncExchanger {
	answer := f.answers[fqdn]
	return func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
		f.record(fqdn)
		deliver := func() {
			if answer == nil {
				callback(nil, errors.New("no fixture answer for "+fqdn))
				return
			}
			response, err := answer()
			callback(response, err)
		}
		if f.async {
			go deliver()
			return
		}
		deliver()
	}
}

func nameErrorResponse(question mDNS.Question) *mDNS.Msg {
	response := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeNameError, Response: true},
		Question: []mDNS.Question{question},
	}
	return response
}

func addressResponse(question mDNS.Question, owner string) *mDNS.Msg {
	response := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeSuccess, Response: true},
		Question: []mDNS.Question{question},
		Answer: []mDNS.RR{&mDNS.A{
			Hdr: mDNS.RR_Header{Name: owner, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
			A:   net.IPv4(192, 0, 2, 10),
		}},
	}
	return response
}

func searchQuestion(name string) mDNS.Question {
	return mDNS.Question{Name: name, Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}
}

// exchangeNames is the blocking form of ExchangeNames for a test. It waits for
// the asynchronous delivery path too, because ExchangeNames may deliver from the
// exchanger's own goroutine.
func exchangeNames(t *testing.T, names []string, question mDNS.Question, fixture *searchFixture) (*mDNS.Msg, error) {
	t.Helper()
	type result struct {
		response *mDNS.Msg
		err      error
	}
	delivered := make(chan result, 1)
	ExchangeNames(context.Background(), names, question, fixture.exchangerFor, func(response *mDNS.Msg, err error) {
		delivered <- result{response: response, err: err}
	})
	select {
	case got := <-delivered:
		return got.response, got.err
	case <-time.After(5 * time.Second):
		t.Fatal("ExchangeNames must always call back exactly once")
		return nil, nil
	}
}

// The candidates are tried in the order the transport's name list produced (nameList in
// dns/transport/dhcp), and the first answer that is not NXDOMAIN ends the search. A search suffix
// that resolves must answer the client, not be probed past.
func TestExchangeNamesStopsAtTheFirstNonNXDOMAINAnswer(t *testing.T) {
	for _, async := range []bool{false, true} {
		fixture := &searchFixture{async: async, answers: map[string]func() (*mDNS.Msg, error){}}
		resolved := "host.corp.example."
		fixture.answers[resolved] = func() (*mDNS.Msg, error) {
			return addressResponse(searchQuestion(resolved), resolved), nil
		}
		// The bare name has an answer too; reaching it would be a bug, so its
		// fixture is a distinctive failure rather than an answer.
		fixture.answers["host."] = func() (*mDNS.Msg, error) {
			return nil, errors.New("the search must have stopped at the first answer")
		}
		question := searchQuestion("host.")
		response, err := exchangeNames(t, []string{resolved, "host."}, question, fixture)
		require.NoError(t, err)
		require.NotNil(t, response)
		require.Equal(t, []string{resolved}, fixture.exchanged(), "the second candidate must not be probed")
		require.Len(t, response.Answer, 1)
		require.Equal(t, "host.", response.Answer[0].Header().Name,
			"the answer's owner must be restored to the name the client asked")
		require.Equal(t, []mDNS.Question{question}, response.Question,
			"the question section must carry the client's own question, not the probed FQDN")
	}
}

// A definitive "this name does not exist" for one suffix is not an answer: the
// next candidate is still owed.
func TestExchangeNamesContinuesPastNXDOMAIN(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		return nameErrorResponse(searchQuestion(firstName)), nil
	}
	fixture.answers["host."] = func() (*mDNS.Msg, error) {
		return addressResponse(searchQuestion("host."), "host."), nil
	}
	response, err := exchangeNames(t, []string{firstName, "host."}, searchQuestion("host."), fixture)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{firstName, "host."}, fixture.exchanged())
	require.Len(t, response.Answer, 1, "the bare name's answer must be the one delivered")
}

// When every candidate says NXDOMAIN, the answer the client receives must be
// attributed to the ORIGINAL name, not to the first search suffix. A stub
// resolver discards an answer whose owner it did not ask about, and a negative
// cache keyed on the wrong name keeps serving that verdict for the wrong
// question.
func TestExchangeNamesReportsTheOriginalNamesNXDOMAIN(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		response := nameErrorResponse(searchQuestion(firstName))
		response.Question = []mDNS.Question{searchQuestion(firstName)}
		return response, nil
	}
	fixture.answers["host."] = func() (*mDNS.Msg, error) {
		response := nameErrorResponse(searchQuestion("host."))
		response.Question = []mDNS.Question{searchQuestion("host.")}
		return response, nil
	}
	question := searchQuestion("host.")
	response, err := exchangeNames(t, []string{firstName, "host."}, question, fixture)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, mDNS.RcodeNameError, response.Rcode)
	require.Equal(t, []string{firstName, "host."}, fixture.exchanged())
	require.Equal(t, []mDNS.Question{question}, response.Question,
		"an NXDOMAIN must be attributed to the original name")
}

// The regression this test exists for: the last candidate - the name the client
// actually asked - FAILED. A search suffix had said NXDOMAIN earlier. Reporting
// that earlier NXDOMAIN as the result turns a transient failure into a
// definitive "this name does not exist", which the client (and our own answer
// cache) then holds on to. A failed lookup must come back as a failure.
func TestExchangeNamesDoesNotMaskAFailureWithAnNXDOMAIN(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		return nameErrorResponse(searchQuestion(firstName)), nil
	}
	fixture.answers["host."] = func() (*mDNS.Msg, error) {
		return nil, errors.New("upstream timeout")
	}
	response, err := exchangeNames(t, []string{firstName, "host."}, searchQuestion("host."), fixture)
	require.Error(t, err, "a failed lookup must not be reported as a name error")
	require.Nil(t, response)
}

// The mirror case: the failure happens on a search suffix and the client's own
// name answers. The answer wins, because the search should never have stopped.
func TestExchangeNamesKeepsGoingAfterAFailedSuffix(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		return nil, errors.New("suffix server unreachable")
	}
	fixture.answers["host."] = func() (*mDNS.Msg, error) {
		return addressResponse(searchQuestion("host."), "host."), nil
	}
	response, err := exchangeNames(t, []string{firstName, "host."}, searchQuestion("host."), fixture)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Len(t, response.Answer, 1)
}

// A SERVFAIL is not a definitive answer about a name: it says the server could not answer. The
// search must continue, or a broken suffix server hides the name the client actually asked for.
//
// This used to stop the walk: the accept predicate only excluded NXDOMAIN, so rcode 2 counted as
// "answered" and the client got SERVFAIL for a name the bare candidate could resolve.
func TestExchangeNamesContinuesPastSERVFAIL(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		return &mDNS.Msg{
			MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeServerFailure, Response: true},
			Question: []mDNS.Question{searchQuestion(firstName)},
		}, nil
	}
	fixture.answers["host."] = func() (*mDNS.Msg, error) {
		return addressResponse(searchQuestion("host."), "host."), nil
	}

	response, err := exchangeNames(t, []string{firstName, "host."}, searchQuestion("host."), fixture)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{firstName, "host."}, fixture.exchanged(),
		"a SERVFAIL on a search suffix must not end the walk")
	require.Len(t, response.Answer, 1)
}

// A SERVFAIL on the last candidate is still delivered: nothing better was found, and inventing an
// answer or an NXDOMAIN would be worse than reporting what the server said.
func TestExchangeNamesReturnsALastCandidateSERVFAIL(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		return nameErrorResponse(searchQuestion(firstName)), nil
	}
	servfail := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Rcode: mDNS.RcodeServerFailure, Response: true},
		Question: []mDNS.Question{searchQuestion("host.")},
	}
	fixture.answers["host."] = func() (*mDNS.Msg, error) { return servfail, nil }

	response, err := exchangeNames(t, []string{firstName, "host."}, searchQuestion("host."), fixture)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, mDNS.RcodeServerFailure, response.Rcode,
		"the earlier NXDOMAIN must not be substituted for a SERVFAIL the client's own name received")
}

func TestExchangeNamesRejectsAnEmptyCandidateList(t *testing.T) {
	var gotError error
	var called bool
	ExchangeNames(context.Background(), nil, searchQuestion("host."), func(fqdn string) AsyncExchanger {
		return func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {}
	}, func(response *mDNS.Msg, err error) {
		called = true
		gotError = err
	})
	require.True(t, called)
	require.Error(t, gotError)
}

// The (nil, nil) callback is a transport bug rather than an answer, and it used to panic inside
// the wrapper - before any caller-side nil check could run. It is reported as an error now.
func TestExchangeNamesReportsANilMessageFromATransport(t *testing.T) {
	response, err := exchangeNames(t, []string{"host."}, searchQuestion("host."), &searchFixture{
		answers: map[string]func() (*mDNS.Msg, error){
			"host.": func() (*mDNS.Msg, error) { return nil, nil },
		},
	})
	require.Error(t, err, "a transport that answers nothing at all must not look like success")
	require.Nil(t, response)
}

// The acceptance shape for the whole search contract: TWO search domains, the first answering
// NXDOMAIN immediately, the second holding the A record. The client must end up with the second
// suffix's answer, attributed to the name it asked - never with the first suffix's NXDOMAIN, and
// never with the bare name's result.
func TestExchangeNamesTwoSearchDomainsAnswerTheSuffixThatResolves(t *testing.T) {
	fixture := &searchFixture{answers: map[string]func() (*mDNS.Msg, error){}}
	firstName := "host.corp1.example."
	secondName := "host.corp2.example."
	fixture.answers[firstName] = func() (*mDNS.Msg, error) {
		return nameErrorResponse(searchQuestion(firstName)), nil
	}
	fixture.answers[secondName] = func() (*mDNS.Msg, error) {
		return addressResponse(searchQuestion(secondName), secondName), nil
	}
	// The bare name must never be reached: a suffix answered.
	fixture.answers["host."] = func() (*mDNS.Msg, error) {
		return nil, errors.New("the bare name must not be asked while a search suffix answers")
	}

	question := searchQuestion("host.")
	names := []string{firstName, secondName, "host."}
	response, err := exchangeNames(t, names, question, fixture)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, []string{firstName, secondName}, fixture.exchanged(),
		"the NXDOMAIN on the first suffix must not cancel the second suffix")
	require.Equal(t, mDNS.RcodeSuccess, response.Rcode)
	require.Len(t, response.Answer, 1, "the second suffix's answer is the one delivered")
	require.Equal(t, []mDNS.Question{question}, response.Question,
		"the question must be the client's own, not either probed FQDN")
	require.Equal(t, "host.", response.Answer[0].Header().Name,
		"the answer's owner must be restored to the name the client asked, or the client is handed "+
			"a record in the probed suffix's namespace")
}

// ExchangeSequential is the shared walk behind every search list, so its nil-message guard has to
// hold for callers that do not wrap their exchangers the way ExchangeNames does. Before the guard,
// only ExchangeNames converted (nil, nil) into an error and every other sequential user - the local
// transport, the resolved service, the three protocol DNS transports - could hand a nil message to
// an accept predicate that dereferences it.
func TestExchangeSequentialReportsANilMessageFromATransport(t *testing.T) {
	var callbackErr error
	var callbackCalls int
	ExchangeSequential(context.Background(), []AsyncExchanger{
		func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
			callback(nil, nil)
		},
	}, nil, func(response *mDNS.Msg, err error) {
		callbackCalls++
		callbackErr = err
		require.Nil(t, response)
	})
	require.Equal(t, 1, callbackCalls, "the walk must settle exactly once")
	require.Error(t, callbackErr, "a transport that answers nothing must not look like success")
}

// DefinitiveAnswer is the search-list predicate shared by every implementation; the two rcodes it
// does NOT accept are the two that must move on to the next candidate.
func TestDefinitiveAnswerSemantics(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		response *mDNS.Msg
		err      error
		want     bool
	}{
		{"no message and no error", nil, nil, false},
		{"transport failure", nil, errors.New("timeout"), false},
		{"servfail", &mDNS.Msg{MsgHdr: mDNS.MsgHdr{Rcode: mDNS.RcodeServerFailure}}, nil, false},
		{"nxdomain", &mDNS.Msg{MsgHdr: mDNS.MsgHdr{Rcode: mDNS.RcodeNameError}}, nil, false},
		{"refused is about the query", &mDNS.Msg{MsgHdr: mDNS.MsgHdr{Rcode: mDNS.RcodeRefused}}, nil, true},
		{"success", &mDNS.Msg{MsgHdr: mDNS.MsgHdr{Rcode: mDNS.RcodeSuccess}}, nil, true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, DefinitiveAnswer(testCase.response, testCase.err))
		})
	}
}
