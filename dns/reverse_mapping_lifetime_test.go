package dns

// The reverse-mapping cache maps one destination address to the name a DNS answer gave it. route
// policy reads it as a diagnostic hint (ReverseMappingDomain), and it is the only DNS cache that is
// not namespaced by the live environment, so what it stores has to be as short-lived as the answer
// that produced it.
//
// freelru's AddWithLifetime(0) means "never expire", not "expire immediately", so an answer whose
// records carry TTL 0 - a resolver explicitly saying "do not cache this" - must never be passed to
// it. Otherwise one zero-TTL answer leaves a permanent address-to-name mapping.
//
// The two answers are separate on purpose: this test pins the shape a resolver actually uses for
// "do not cache" - an answer whose records are all zero-TTL. The mixed shape (a zero-TTL record
// sharing a message with a positive one) is covered separately by
// TestAMixedZeroTTLAnswerCreatesNoReverseMapping in client_ttl_zero_test.go: computeTimeToLive used
// to normalise the zero away, so that record reached this mapping as the positive value.

import (
	"context"
	"net/netip"
	"testing"

	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// answerTransport answers every A question with one address carrying the test's TTL.
type answerTransport struct {
	address netip.Addr
	ttl     uint32
}

func (t *answerTransport) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (t *answerTransport) Close() error                                   { return nil }
func (t *answerTransport) Type() string                                   { return "answer" }
func (t *answerTransport) Tag() string {
	return "answer-" + t.address.String()
}
func (t *answerTransport) Dependencies() []string { return nil }
func (t *answerTransport) Reset()                 {}

func (t *answerTransport) Exchange(_ context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	response := new(mDNS.Msg)
	response.SetReply(message)
	response.Answer = []mDNS.RR{&mDNS.A{
		Hdr: mDNS.RR_Header{
			Name:   message.Question[0].Name,
			Rrtype: mDNS.TypeA,
			Class:  mDNS.ClassINET,
			Ttl:    t.ttl,
		},
		A: t.address.AsSlice(),
	}}
	return response, nil
}

func (t *answerTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(*mDNS.Msg, error)) {
	go func() {
		callback(t.Exchange(ctx, message))
	}()
}

// TestReverseMappingSkipsAZeroLifetimeAnswer pins the boundary: a record the resolver refused to make
// cacheable must not become a permanent mapping.
//
// The positive answer in the same test is the control: the entry is dropped because of its TTL, not
// because nothing is recorded at all.
func TestReverseMappingSkipsAZeroLifetimeAnswer(t *testing.T) {
	uncacheable := netip.MustParseAddr("203.0.113.71")
	cacheable := netip.MustParseAddr("203.0.113.72")
	zeroTransport := &answerTransport{address: uncacheable, ttl: 0}
	positiveTransport := &answerTransport{address: cacheable, ttl: 60}
	router := newRouterForEnvironmentTest(t, zeroTransport, positiveTransport)

	quantize := func(transport adapter.DNSTransport, name string) {
		message := new(mDNS.Msg)
		message.SetQuestion(mDNS.Fqdn(name), mDNS.TypeA)
		_, err := router.Exchange(context.Background(), message, adapter.DNSQueryOptions{Transport: transport})
		require.NoError(t, err)
	}
	quantize(zeroTransport, "zero.example.")
	quantize(positiveTransport, "positive.example.")

	_, loaded := router.LookupReverseMapping(uncacheable)
	require.False(t, loaded,
		"a zero-TTL answer must not create a reverse mapping: freelru's lifetime 0 means NEVER expire, "+
			"so this record would be a permanent name for the address")

	domain, loaded := router.LookupReverseMapping(cacheable)
	require.True(t, loaded, "a positive TTL must still be recorded")
	require.Equal(t, "positive.example", domain)

	// An expiry pass must find nothing to remove for the zero-TTL record: there must be no entry at
	// all, not an entry that merely looks expired.
	router.dnsReverseMapping.PurgeExpired()
	_, loaded = router.LookupReverseMapping(uncacheable)
	require.False(t, loaded)
}
