package dns

// A DNS message can carry several RRsets with different TTLs, and one of them may carry TTL 0.
// RFC 2181 §8: a zero TTL means "do not cache this". The resolver caches a whole message under ONE
// lifetime, so the only safe normalisation is the minimum over every record INCLUDING zero.
//
// computeTimeToLive used the running minimum but treated a zero as "not assigned yet"
// (`timeToLive == 0` in the loop condition), so a mixed answer [0, 60] produced 60. One number then
// travelled to three consumers, all of which inherited the error:
//
//	the exact cache       storeCache received 60 and kept a non-cacheable answer for a minute;
//	the caller            normalizeTTL rewrote the zero-TTL record to 60, so the client was told
//	                      the record may be cached when the zone said it may not;
//	the reverse mapping   recordReverseMappingFrom reads the NORMALISED message, so a zero-TTL
//	                      address got a 60-second address-to-name mapping (the D01 guard sees 60,
//	                      not the zone's zero).
//
// The tests below pin the three consumers separately: the function's value, the stored/returned
// message, and the reverse mapping. The all-zero answer (the shape D01 already covered) is NOT the
// same fixture: it passes computeTimeToLive even with the bug, which is why this gap survived.

import (
	"context"
	"net/netip"
	"testing"

	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// mixedTTLTransport answers an A question with one A record per configured TTL, all for the same
// name but different addresses. queries counts upstream exchanges so "was it cached" is observable.
type mixedTTLTransport struct {
	ttls    []uint32
	queries int
}

func (t *mixedTTLTransport) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (t *mixedTTLTransport) Close() error                                   { return nil }
func (t *mixedTTLTransport) Type() string                                   { return "mixed-ttl" }
func (t *mixedTTLTransport) Tag() string                                    { return "mixed-ttl" }
func (t *mixedTTLTransport) Dependencies() []string                         { return nil }
func (t *mixedTTLTransport) Reset()                                         {}

func (t *mixedTTLTransport) Exchange(_ context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	t.queries++
	response := new(mDNS.Msg)
	response.SetReply(message)
	for index, ttl := range t.ttls {
		response.Answer = append(response.Answer, &mDNS.A{
			Hdr: mDNS.RR_Header{
				Name:   message.Question[0].Name,
				Rrtype: mDNS.TypeA,
				Class:  mDNS.ClassINET,
				Ttl:    ttl,
			},
			A: []byte{192, 0, 2, byte(10 + index)},
		})
	}
	return response, nil
}

func (t *mixedTTLTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(*mDNS.Msg, error)) {
	go func() {
		callback(t.Exchange(ctx, message))
	}()
}

func mixedTTLMessage(name string) *mDNS.Msg {
	message := new(mDNS.Msg)
	message.SetQuestion(mDNS.Fqdn(name), mDNS.TypeA)
	return message
}

// TestAZeroRecordTTLIsANumberNotAnAbsence is the function-level half: zero is the minimum, not the
// marker for "no record seen yet".
func TestAZeroRecordTTLIsANumberNotAnAbsence(t *testing.T) {
	mixed := new(mDNS.Msg)
	mixed.Answer = []mDNS.RR{
		&mDNS.A{Hdr: mDNS.RR_Header{Name: "mixed.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60}, A: []byte{192, 0, 2, 1}},
		&mDNS.A{Hdr: mDNS.RR_Header{Name: "mixed.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 0}, A: []byte{192, 0, 2, 2}},
	}
	require.Zero(t, computeTimeToLive(mixed),
		"one record saying 'do not cache' makes the whole message non-cacheable; returning the "+
			"other record's positive TTL normalises the zero away")

	// Order must not matter: a zero first must not be overwritten by a later positive.
	reversed := new(mDNS.Msg)
	reversed.Answer = []mDNS.RR{
		&mDNS.A{Hdr: mDNS.RR_Header{Name: "mixed.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 0}, A: []byte{192, 0, 2, 2}},
		&mDNS.A{Hdr: mDNS.RR_Header{Name: "mixed.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60}, A: []byte{192, 0, 2, 1}},
	}
	require.Zero(t, computeTimeToLive(reversed))

	// The ordinary minimum over positive TTLs is unchanged.
	positive := new(mDNS.Msg)
	positive.Answer = []mDNS.RR{
		&mDNS.A{Hdr: mDNS.RR_Header{Name: "positive.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 300}, A: []byte{192, 0, 2, 1}},
		&mDNS.A{Hdr: mDNS.RR_Header{Name: "positive.example.", Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 30}, A: []byte{192, 0, 2, 2}},
	}
	require.EqualValues(t, 30, computeTimeToLive(positive))

	// No records at all (and no SOA) stays zero.
	require.Zero(t, computeTimeToLive(new(mDNS.Msg)))
}

// TestAMixedZeroTTLAnswerIsNeitherCachedNorServedAsPositive is the message-level half: the exchange
// path must not store the answer for a positive lifetime and must not rewrite the zero-TTL record.
func TestAMixedZeroTTLAnswerIsNeitherCachedNorServedAsPositive(t *testing.T) {
	client := NewClient(ClientOptions{Context: context.Background(), Logger: log.NewNOPFactory().Logger()})
	client.Start()
	mixed := &mixedTTLTransport{ttls: []uint32{0, 60}}

	message := mixedTTLMessage("mixed-cache.example.")
	response, err := client.Exchange(context.Background(), mixed, message, adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Len(t, response.Answer, 2)
	for _, answer := range response.Answer {
		require.Zero(t, answer.Header().Ttl,
			"the caller must be told what the zone said: a zero-TTL record normalised to 60 is a "+
				"licence to cache an answer the zone marked uncacheable")
	}

	// The exact cache must not hold it. A second identical question therefore reaches upstream.
	require.Equal(t, 0, client.cache.Len(), "a response carrying a zero TTL must not be stored")
	_, err = client.Exchange(context.Background(), mixed, mixedTTLMessage("mixed-cache.example."), adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err)
	require.Equal(t, 2, mixed.queries,
		"the second query must reach upstream; a positive lifetime was minted from the mixed answer")

	// The control: the same harness DOES cache a positive answer, so the count above is about the
	// zero TTL and not about caching being disabled.
	positive := &mixedTTLTransport{ttls: []uint32{60, 30}}
	_, err = client.Exchange(context.Background(), positive, mixedTTLMessage("positive-cache.example."), adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err)
	_, err = client.Exchange(context.Background(), positive, mixedTTLMessage("positive-cache.example."), adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err)
	require.Equal(t, 1, positive.queries, "the positive control must be served from cache")
}

// TestAMixedZeroTTLAnswerCreatesNoReverseMapping is the third consumer: route policy reads the
// reverse mapping, and the mapping's lifetime comes from the message the caller was served. A
// zero-TTL address must not become a name for a positive duration.
func TestAMixedZeroTTLAnswerCreatesNoReverseMapping(t *testing.T) {
	zeroAddress := netip.MustParseAddr("192.0.2.10")
	positiveAddress := netip.MustParseAddr("192.0.2.11")
	transport := &mixedTTLTransport{ttls: []uint32{0, 60}}
	router := newRouterForEnvironmentTest(t, transport)

	exchangeForEnvironmentTest(t, router, transport, "mixed-reverse.example")

	_, loaded := router.LookupReverseMapping(zeroAddress)
	require.False(t, loaded,
		"a zero-TTL address must not be mapped: the D01 guard skips a zero LIFETIME, but the "+
			"normalisation had already turned the zone's zero into the other record's 60")
	// The message is one cache object with one lifetime, so the positive record in the same
	// non-cacheable message is not mapped either. That is the conservative direction: no lifetime can
	// be attributed to the message, and a mapping must never outlive the answer that produced it.
	_, loaded = router.LookupReverseMapping(positiveAddress)
	require.False(t, loaded, "a non-cacheable message has no lifetime to give a mapping")
}
