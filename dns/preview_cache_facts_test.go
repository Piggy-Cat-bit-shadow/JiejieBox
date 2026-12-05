package dns

// WP-DIAG-CACHE-FACTS (OB03) - the preview's cache half.
//
// The row: `dns/preview.go` answered "which rule decides this query and which server would answer"
// and nothing about what the resolver ALREADY knows, so the diagnostic could describe a query that
// would be served from cache as if it were going upstream. The acceptance names three facts - hit,
// age, TTL - and asks that they are connected to the DNS history.
//
// # What each case is for
//
//	hit          a live entry for the exact question the preview names, with its age and remaining TTL
//	miss         no entry: measured, not "unknown"
//	expired      an entry past its lifetime is a miss, not a stale hit
//	history      what answered the most recent REAL query, which outlives the entry
//	no client    nothing to ask: CacheObserved=false, never "miss"
//
// The probe reads the same key the exchange builds (question, transport, client subnet, environment
// fingerprint), so a preview cannot report a hit the exchange would not get.

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	mDNS "github.com/miekg/dns"

	"github.com/stretchr/testify/require"
)

// newPreviewCacheTestRouter builds the smallest router that has a real client with a real in-memory
// cache and a default transport: the two things the cache half needs.
func newPreviewCacheTestRouter(t *testing.T) (*Router, *Client, adapter.DNSTransport) {
	t.Helper()
	transport := &fakeDNSTransport{tag: "final"}
	transportMap := map[string]adapter.DNSTransport{"final": transport}
	client := NewClient(ClientOptions{
		Context: context.Background(),
		Logger:  log.NewNOPFactory().Logger(),
	})
	router := &Router{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		transport:      &fakeDNSTransportManager{transports: transportMap, defaultTransport: transport},
		client:         client,
		concreteClient: client,
		// The history subscription needs a bus to attach to; a manually built router has none.
		events: NewEventBus(0),
	}
	return router, client, transport
}

// storePreviewCacheEntry stores one answer under the key the PREVIEW will build, with the given
// lifetime and answer TTL. Using the client's own key builder is the point: a test that built the key
// itself could agree with a preview that had drifted from the exchange.
func storePreviewCacheEntry(t *testing.T, client *Client, transport adapter.DNSTransport, name string, ttl uint32) {
	t.Helper()
	question := mDNS.Question{Name: name, Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}
	message := new(mDNS.Msg)
	message.Question = []mDNS.Question{question}
	key := client.newCacheKey(transport, question, message, adapter.DNSQueryOptions{})

	response := new(mDNS.Msg)
	response.Response = true
	response.Question = []mDNS.Question{question}
	response.Answer = []mDNS.RR{&mDNS.A{
		Hdr: mDNS.RR_Header{Name: mDNS.Fqdn(name), Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: ttl},
		A:   net.IPv4(203, 0, 113, 9),
	}}
	client.storeCache(key, response, ttl)
}

func TestTheDNSPreviewReportsTheCacheEntryItWouldHit(t *testing.T) {
	router, client, transport := newPreviewCacheTestRouter(t)
	storePreviewCacheEntry(t, client, transport, "cache.example", 2)

	// Ageing the entry is what makes "age" a measurement instead of a constant: the stored message
	// keeps the original TTL and the cache keeps the remaining lifetime, so a preview taken one second
	// later must report an entry that is about one second old with about one second left.
	time.Sleep(1200 * time.Millisecond)

	preview := router.PreviewLookup(context.Background(), PreviewQuery{Name: "cache.example", QType: mDNS.TypeA})

	require.True(t, preview.CacheObserved, "a router with a live client and a cache can measure this")
	require.True(t, preview.CacheHit, "the entry is live, so a query now would be served from cache")
	require.Greater(t, preview.CacheAge, 900*time.Millisecond, "the entry is about as old as the sleep")
	require.Less(t, preview.CacheAge, 1600*time.Millisecond)
	require.Greater(t, preview.CacheTTL, 300*time.Millisecond, "and it has most of a second left")
	require.Less(t, preview.CacheTTL, 1200*time.Millisecond)
	require.InDelta(t, float64(2*time.Second), float64(preview.CacheAge+preview.CacheTTL),
		float64(200*time.Millisecond), "age + remaining must reconstruct the lifetime it was stored with")
	require.Equal(t, "final", preview.Server, "the rule half is unchanged by the cache half")
}

func TestTheDNSPreviewReportsAMissWhenNoEntryExists(t *testing.T) {
	router, _, _ := newPreviewCacheTestRouter(t)

	preview := router.PreviewLookup(context.Background(), PreviewQuery{Name: "absent.example", QType: mDNS.TypeA})

	require.True(t, preview.CacheObserved, "an empty cache is a measurement, not an absence of one")
	require.False(t, preview.CacheHit)
	require.Zero(t, preview.CacheAge, "no entry means no age; it must not be a negative sentinel")
	require.Zero(t, preview.CacheTTL)
}

func TestTheDNSPreviewReportsAnExpiredEntryAsAMiss(t *testing.T) {
	router, client, transport := newPreviewCacheTestRouter(t)
	storePreviewCacheEntry(t, client, transport, "expired.example", 1)
	time.Sleep(1200 * time.Millisecond)

	preview := router.PreviewLookup(context.Background(), PreviewQuery{Name: "expired.example", QType: mDNS.TypeA})

	require.True(t, preview.CacheObserved)
	require.False(t, preview.CacheHit, "an entry past its lifetime is not a hit; reporting one would be a stale answer")
}

func TestTheDNSPreviewReportsWhatTheHistorySaysAnsweredLast(t *testing.T) {
	router, _, _ := newPreviewCacheTestRouter(t)
	require.NotNil(t, router.EnableHistory(HistoryOptions{MaxEntries: 8}))
	router.events.emit(QueryEvent{
		Time:         time.Now(),
		TransportTag: "final",
		Name:         "cache.example.",
		QType:        mDNS.TypeA,
		Source:       QuerySourceCache,
		RCode:        0,
	})
	require.Eventually(t, func() bool {
		stats, _, err := router.HistoryStats()
		return err == nil && stats.Entries == 1
	}, time.Second, time.Millisecond, "the emitted query must be in the history")

	preview := router.PreviewLookup(context.Background(), PreviewQuery{Name: "cache.example", QType: mDNS.TypeA})
	require.Equal(t, QuerySourceCache, preview.CacheLastSource,
		"the history half must report how the most recent real query for this name was answered")

	// The control: another TYPE for the same name is a different question, and must not reuse the
	// answer above.
	other := router.PreviewLookup(context.Background(), PreviewQuery{Name: "cache.example", QType: mDNS.TypeAAAA})
	require.Empty(t, other.CacheLastSource, "the history match is per question, not per name")
}

func TestTheDNSPreviewDoesNotClaimCacheFactsWhenHistoryIsOff(t *testing.T) {
	router, _, _ := newPreviewCacheTestRouter(t)
	require.Nil(t, router.DNSHistory(), "this router never enabled history")

	preview := router.PreviewLookup(context.Background(), PreviewQuery{Name: "cache.example", QType: mDNS.TypeA})
	require.Empty(t, preview.CacheLastSource,
		"with history off there is no last-answer fact, and empty says exactly that")
	require.True(t, preview.CacheObserved, "the cache half is independent of the history and was measured")
}

func TestTheDNSPreviewDoesNotClaimCacheFactsWithoutAClient(t *testing.T) {
	transport := &fakeDNSTransport{tag: "final"}
	router := &Router{
		ctx:       context.Background(),
		logger:    log.NewNOPFactory().Logger(),
		transport: &fakeDNSTransportManager{transports: map[string]adapter.DNSTransport{"final": transport}, defaultTransport: transport},
	}

	preview := router.PreviewLookup(context.Background(), PreviewQuery{Name: "cache.example", QType: mDNS.TypeA})
	require.False(t, preview.CacheObserved,
		"a router without a DNS client cannot measure the cache; the zeros must not be read as a miss")
	require.False(t, preview.CacheHit)
	require.Zero(t, preview.CacheTTL)
}

// TestThePreviewCacheProbeDoesNotWriteToTheCache guards the read-only promise: a diagnostic that
// changed the cache would change the thing it is explaining.
func TestThePreviewCacheProbeDoesNotWriteToTheCache(t *testing.T) {
	router, client, _ := newPreviewCacheTestRouter(t)
	empty := router.PreviewLookup(context.Background(), PreviewQuery{Name: "untouched.example", QType: mDNS.TypeA})
	require.False(t, empty.CacheHit)

	// The probe for a name that is not cached must not have created anything.
	question := mDNS.Question{Name: "untouched.example", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}
	message := new(mDNS.Msg)
	message.Question = []mDNS.Question{question}
	key := client.newCacheKey(&fakeDNSTransport{tag: "final"}, question, message, adapter.DNSQueryOptions{})
	_, _, loaded := client.cache.GetWithLifetimeNoExpire(key)
	require.False(t, loaded, "the preview must not populate the cache it reads")

	// And asking twice still answers the same thing (no state carried between probes).
	again := router.PreviewLookup(context.Background(), PreviewQuery{Name: "untouched.example", QType: mDNS.TypeA})
	require.Equal(t, empty.CacheHit, again.CacheHit)
	require.Equal(t, empty.CacheObserved, again.CacheObserved)
}
