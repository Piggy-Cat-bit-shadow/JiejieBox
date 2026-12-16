package transport

import (
	"context"
	"os"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"

	mDNS "github.com/miekg/dns"
)

type AsyncExchanger = func(ctx context.Context, callback func(response *mDNS.Msg, err error))

// DefinitiveAnswer is the accept predicate a SEARCH LIST uses: true when a candidate's exchange
// produced an answer about the name it was asked for.
//
// # What is not definitive
//
// NXDOMAIN is definitive ("this name does not exist"), and that is exactly why it must NOT end the
// search: the next suffix is still owed. SERVFAIL is not definitive either - it says the server
// could not answer, which is a statement about the server rather than about the name - and treating
// it as an answer denied the client the name it actually asked for. REFUSED and the other failure
// rcodes stay definitive here because they are statements about the query itself.
//
// # Why this is exported and shared
//
// The same predicate was written inline at every call site (ExchangeNames and the OpenVPN,
// OpenConnect and Tailscale transports). Fixing one of them - b92d342bd changed ExchangeNames only -
// left the other three answering SERVFAIL for a name a later suffix could resolve, so the contract
// is defined once here and every search list passes this function to ExchangeSequential.
func DefinitiveAnswer(response *mDNS.Msg, err error) bool {
	if err != nil || response == nil {
		return false
	}
	return response.Rcode != mDNS.RcodeNameError && response.Rcode != mDNS.RcodeServerFailure
}

func ExchangeSync(ctx context.Context, resolver adapter.DNSTransport, message *mDNS.Msg) (*mDNS.Msg, error) {
	done := make(chan struct{})
	var response *mDNS.Msg
	var err error
	resolver.ExchangeAsync(ctx, message, func(callbackResponse *mDNS.Msg, callbackErr error) {
		response = callbackResponse
		err = callbackErr
		close(done)
	})
	<-done
	return response, err
}

// ExchangeSequential tries exchangers in order until accept returns true
// (nil accept means err == nil); the last result is delivered as-is.
func ExchangeSequential(ctx context.Context, exchangers []AsyncExchanger, accept func(response *mDNS.Msg, err error) bool, callback func(response *mDNS.Msg, err error)) {
	if len(exchangers) == 0 {
		callback(nil, E.New("missing exchangers"))
		return
	}
	if accept == nil {
		accept = func(response *mDNS.Msg, err error) bool {
			return err == nil
		}
	}
	sequential := &sequentialExchange{
		ctx:        ctx,
		exchangers: exchangers,
		accept:     accept,
		callback:   callback,
	}
	sequential.run(0)
}

type sequentialExchange struct {
	ctx        context.Context
	exchangers []AsyncExchanger
	accept     func(response *mDNS.Msg, err error) bool
	callback   func(response *mDNS.Msg, err error)
}

func (s *sequentialExchange) run(index int) {
	for index < len(s.exchangers) {
		ctxErr := s.ctx.Err()
		if ctxErr != nil {
			s.callback(nil, ctxErr)
			return
		}
		currentIndex := index
		state := &sequentialCallState{}
		s.exchangers[currentIndex](s.ctx, func(response *mDNS.Msg, err error) {
			// A transport that reports (nil, nil) is a transport bug, not a protocol answer, and every
			// accept predicate below dereferences the message. The guard lives here, on the shared
			// path, rather than in one search implementation: ExchangeNames learned this the hard way
			// and the three protocol transports - which build their own wrappers and restore the
			// question before handing the result on - kept panicking on it.
			if err == nil && response == nil {
				err = E.New("dns: exchange returned no message and no error")
			}
			if currentIndex == len(s.exchangers)-1 || s.accept(response, err) {
				s.callback(response, err)
				return
			}
			state.access.Lock()
			if state.returned {
				state.access.Unlock()
				s.run(currentIndex + 1)
				return
			}
			state.continued = true
			state.access.Unlock()
		})
		state.access.Lock()
		state.returned = true
		continued := state.continued
		state.access.Unlock()
		if !continued {
			return
		}
		index = currentIndex + 1
	}
}

type sequentialCallState struct {
	access    sync.Mutex
	returned  bool
	continued bool
}

func ExchangeParallel(ctx context.Context, exchangers []AsyncExchanger, accept func(response *mDNS.Msg, err error) bool, callback func(response *mDNS.Msg, err error)) {
	if len(exchangers) == 0 {
		callback(nil, E.New("missing exchangers"))
		return
	}
	exchangeCtx, cancel := context.WithCancel(ctx)
	parallel := &parallelExchange{
		accept:    accept,
		callback:  callback,
		cancel:    cancel,
		responses: make([]*mDNS.Msg, len(exchangers)),
		errors:    make([]error, len(exchangers)),
		pending:   len(exchangers),
	}
	for i, exchanger := range exchangers {
		exchanger(exchangeCtx, func(response *mDNS.Msg, err error) {
			parallel.complete(i, response, err)
		})
	}
}

type parallelExchange struct {
	access    sync.Mutex
	accept    func(response *mDNS.Msg, err error) bool
	callback  func(response *mDNS.Msg, err error)
	cancel    context.CancelFunc
	responses []*mDNS.Msg
	errors    []error
	pending   int
	completed bool
}

func (p *parallelExchange) complete(index int, response *mDNS.Msg, err error) {
	p.access.Lock()
	if p.completed {
		p.access.Unlock()
		return
	}
	accepted := p.accept(response, err)
	if !accepted {
		p.responses[index] = response
		p.errors[index] = err
		p.pending--
		if p.pending > 0 {
			p.access.Unlock()
			return
		}
	}
	p.completed = true
	p.access.Unlock()
	p.cancel()
	if accepted {
		p.callback(response, err)
		return
	}
	for i, finalResponse := range p.responses {
		if p.errors[i] == nil {
			p.callback(finalResponse, nil)
			return
		}
	}
	p.callback(nil, E.Errors(p.errors...))
}

func ExchangeWithSearchDomains(ctx context.Context, message *mDNS.Msg, searchDomains []string, selectResolvers func(name string, expanded bool) []adapter.DNSTransport, callback func(response *mDNS.Msg, err error)) {
	if len(message.Question) != 1 {
		callback(nil, os.ErrInvalid)
		return
	}
	original := message.Question[0]
	if len(searchDomains) == 0 || mDNS.CountLabel(original.Name) != 1 {
		exchangeResolvers(ctx, message, selectResolvers(original.Name, false), callback)
		return
	}
	label := strings.TrimSuffix(original.Name, ".")
	exchangers := make([]AsyncExchanger, 0, len(searchDomains)+1)
	for _, domain := range searchDomains {
		exchangers = append(exchangers, func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
			question := original
			question.Name = label + "." + domain
			request := *message
			request.Question = []mDNS.Question{question}
			exchangeResolvers(ctx, &request, selectResolvers(question.Name, true), func(response *mDNS.Msg, err error) {
				if err == nil {
					restoreOriginalQuestion(response, question.Name, original)
				}
				callback(response, err)
			})
		})
	}
	exchangers = append(exchangers, func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
		exchangeResolvers(ctx, message, selectResolvers(original.Name, false), callback)
	})
	ExchangeSequential(ctx, exchangers, func(response *mDNS.Msg, err error) bool {
		return err == nil && response.Rcode != mDNS.RcodeNameError
	}, callback)
}

func exchangeResolvers(ctx context.Context, message *mDNS.Msg, resolvers []adapter.DNSTransport, callback func(response *mDNS.Msg, err error)) {
	if len(resolvers) == 0 {
		callback(nil, dns.RcodeNameError)
		return
	}
	ExchangeSequential(ctx, common.Map(resolvers, func(resolver adapter.DNSTransport) AsyncExchanger {
		return func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
			resolver.ExchangeAsync(ctx, message, callback)
		}
	}), nil, callback)
}

func ExchangeNames(ctx context.Context, names []string, question mDNS.Question, exchangerFor func(fqdn string) AsyncExchanger, callback func(response *mDNS.Msg, err error)) {
	if len(names) == 0 {
		callback(nil, E.New("missing name candidates"))
		return
	}
	search := &nameSearchExchange{question: question}
	nameExchangers := common.Map(names, func(fqdn string) AsyncExchanger {
		return search.wrap(fqdn, exchangerFor(fqdn))
	})
	// A candidate ends the search only with a DEFINITIVE answer for its own name; the semantics live
	// in DefinitiveAnswer because every search list in this tree has to apply the same ones.
	ExchangeSequential(ctx, nameExchangers, DefinitiveAnswer, func(response *mDNS.Msg, err error) {
		// The substitution is only for a NAME ERROR, never for a failure.
		//
		// Every candidate that answered "no such name" was recorded above, and one
		// of those answers has to be the result when the search list ran out. But a
		// FAILED lookup (timeout, SERVFAIL, transport error) is not evidence that the
		// name does not exist - and the last candidate is the name the client
		// actually asked about. Substituting a search suffix's NXDOMAIN there turned
		// a transient failure into a definitive negative answer, which the caller -
		// and this process's own answer cache - then keeps. The client that would
		// have retried never does.
		if err == nil && response != nil && response.Rcode == mDNS.RcodeNameError {
			search.access.Lock()
			nameErrorResponse := search.nameErrorResponse
			search.access.Unlock()
			if nameErrorResponse != nil {
				response = nameErrorResponse
			}
		}
		callback(response, err)
	})
}

type nameSearchExchange struct {
	question          mDNS.Question
	access            sync.Mutex
	nameErrorResponse *mDNS.Msg
}

func (s *nameSearchExchange) wrap(fqdn string, exchanger AsyncExchanger) AsyncExchanger {
	return func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
		exchanger(ctx, func(response *mDNS.Msg, err error) {
			// A nil message is not a message with an empty rcode: every branch below dereferences
			// it. An exchanger that reports (nil, nil) - a transport bug rather than a protocol
			// answer - used to panic here, before any caller-side check could see it.
			if err == nil && response == nil {
				callback(nil, E.New("dns: exchange for ", fqdn, " returned no message and no error"))
				return
			}
			if err == nil {
				restoreOriginalQuestion(response, fqdn, s.question)
				if response.Rcode == mDNS.RcodeNameError {
					s.access.Lock()
					if s.nameErrorResponse == nil || fqdn == s.question.Name {
						s.nameErrorResponse = response
					}
					s.access.Unlock()
				}
			}
			callback(response, err)
		})
	}
}

// Stub resolvers discard Answer RRs whose owner name does not match the question.
func restoreOriginalQuestion(response *mDNS.Msg, fqdn string, question mDNS.Question) {
	response.Question = []mDNS.Question{question}
	for _, record := range response.Answer {
		if strings.EqualFold(record.Header().Name, fqdn) {
			record.Header().Name = question.Name
		}
	}
}

func ValidateQuestionName(name string) error {
	if len(name) > 254 || strings.HasSuffix(strings.ToLower(strings.TrimSuffix(name, ".")), ".onion") {
		return E.New("dns: invalid domain: ", name)
	}
	return nil
}

func NewFanOutRequest(message *mDNS.Msg, fqdn string, authenticatedData bool) *mDNS.Msg {
	question := message.Question[0]
	question.Name = fqdn
	request := &mDNS.Msg{
		MsgHdr: mDNS.MsgHdr{
			Id:                message.Id,
			RecursionDesired:  true,
			AuthenticatedData: authenticatedData,
		},
		Question: []mDNS.Question{question},
		Compress: true,
	}
	request.SetEdns0(buf.UDPBufferSize, false)
	return request
}
