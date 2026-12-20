package dns

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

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

	lookedUp, err := client.Lookup(context.Background(), transport, "ads.example.", adapter.DNSQueryOptions{},
		func(*mDNS.Msg) bool { return false })
	require.ErrorIs(t, err, ErrResponseRejectedCached,
		"the dialer's Lookup entry must hit the same checked NXDOMAIN branch")
	require.Nil(t, lookedUp)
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

// Round 22 attack test: concurrent callers, cancellations, policy/generation invalidation and
// cache clearing in one harness. Every delivered answer must still be the response to the
// question that caller asked; cancellation must return rather than wedge, and generation/cache
// churn must not panic or race. This broadens the concurrency check beyond the author's fixed
// single-interleaving fixtures; it is expected to stay green and is not a new defect report.
func TestR22DNSConcurrentGenerationAndCancellationStorm(t *testing.T) {
	var generation atomic.Uint64
	transport := &negativeTransport{respond: func(request *mDNS.Msg) *mDNS.Msg {
		response := new(mDNS.Msg)
		response.SetReply(request)
		question := request.Question[0]
		if question.Qtype == mDNS.TypeA {
			response.Answer = []mDNS.RR{&mDNS.A{
				Hdr: mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
				A:   net.ParseIP("192.0.2.1").To4(),
			}}
		} else {
			response.Answer = []mDNS.RR{&mDNS.AAAA{
				Hdr:  mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeAAAA, Class: mDNS.ClassINET, Ttl: 60},
				AAAA: net.ParseIP("2001:db8::1").To16(),
			}}
		}
		return response
	}}
	client := NewClient(ClientOptions{
		Context:           context.Background(),
		Logger:            log.NewNOPFactory().Logger(),
		NetworkGeneration: generation.Load,
	})
	client.Start()

	failures := make(chan string, 16)
	stop := make(chan struct{})
	var waitGroup sync.WaitGroup
	for worker := range 12 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for iteration := range 150 {
				name := fmt.Sprintf("storm-%d-%d.example.", worker, iteration%19)
				qtype := mDNS.TypeA
				if iteration%2 == 1 {
					qtype = mDNS.TypeAAAA
				}
				message := &mDNS.Msg{
					MsgHdr:   mDNS.MsgHdr{Id: uint16(worker + iteration), RecursionDesired: true},
					Question: []mDNS.Question{{Name: name, Qtype: qtype, Qclass: mDNS.ClassINET}},
				}
				ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
				response, err := client.Exchange(ctx, transport, message, adapter.DNSQueryOptions{}, nil)
				ctxErr := ctx.Err()
				cancel()
				if err != nil {
					if ctxErr == nil {
						select {
						case failures <- fmt.Sprintf("worker %d iteration %d: %v", worker, iteration, err):
						default:
						}
					}
					continue
				}
				if response == nil || len(response.Question) != 1 ||
					response.Question[0].Name != name || response.Question[0].Qtype != qtype {
					select {
					case failures <- fmt.Sprintf("worker %d iteration %d: wrong question in response", worker, iteration):
					default:
					}
				}
			}
		}()
	}
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				generation.Add(1)
				client.ClearCache()
				client.TrimExpiredCaches()
				time.Sleep(time.Millisecond)
			}
		}
	}()
	waitGroup.Wait()
	close(stop)
	close(failures)
	for failure := range failures {
		require.Fail(t, failure)
	}
}

// Round 22 attack test: a malformed (zero-question) message must be answered locally with
// FORMERR and never consume upstream work or panic in any question-indexing path.
func TestR22EmptyQuestionIsAnsweredLocally(t *testing.T) {
	transport := &negativeTransport{respond: func(request *mDNS.Msg) *mDNS.Msg {
		return nxdomainResponse(request, 300, 300)
	}}
	client := newNegativeClient(t, transport)
	response, err := client.Exchange(context.Background(), transport, &mDNS.Msg{MsgHdr: mDNS.MsgHdr{Id: 9}},
		adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, mDNS.RcodeFormatError, response.Rcode)
	require.Empty(t, response.Question)
	require.EqualValues(t, 0, transport.count(), "a malformed question must not reach upstream")
}
