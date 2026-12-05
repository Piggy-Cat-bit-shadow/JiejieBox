package libbox

// WP-DIAG-CACHE-FACTS (OB03) - the cache facts must reach the REPORT, not only the preview struct.
//
// The connection test's DNS stage is a text detail assembled by dnsPreviewDetail, and that detail is
// what a client displays and what an evidence log quotes. A field that exists on dns.PreviewResult but
// never reaches the detail would satisfy a unit test and explain nothing to a user, so the rendering
// is pinned here.
//
// The three states are separate on purpose: a measured hit (with age and TTL), a measured miss, and an
// unmeasured cache - the last one must NOT be rendered as a miss, because a build without a DNS client
// never observed one.

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTheDNSStageDetailCarriesTheCacheFacts(t *testing.T) {
	hit := connectionTestDNSPreview{
		Matched:         true,
		RuleIndex:       2,
		Rule:            `route(domain=["cache.example"],outbound=proxy)`,
		ActionType:      "route",
		Server:          "remote-a",
		ServerType:      "udp",
		CacheObserved:   true,
		CacheHit:        true,
		CacheAgeMs:      1200,
		CacheTTLMs:      800,
		CacheLastSource: "cache",
	}
	detail := dnsPreviewDetail(hit)
	require.Contains(t, detail, "rule[2]", "the pre-existing rule facts are unchanged")
	require.Contains(t, detail, "remote-a", "and the server it names")
	require.Contains(t, detail, "cache hit", "the hit must be visible in the report")
	require.Contains(t, detail, "age 1200ms", "with its age")
	require.Contains(t, detail, "ttl 800ms", "and the lifetime it has left")
	require.Contains(t, detail, "last answered from cache",
		"and what the history says answered the most recent real query")
}

func TestTheDNSStageDetailReportsAMeasuredMiss(t *testing.T) {
	miss := dnsPreviewDetail(connectionTestDNSPreview{Matched: true, RuleIndex: 0, CacheObserved: true})
	require.Contains(t, miss, "cache miss")
	require.NotContains(t, miss, "age ", "a miss has no age to report")
	require.NotContains(t, miss, "cache hit")
}

func TestTheDNSStageDetailDoesNotInventACacheState(t *testing.T) {
	unmeasured := dnsPreviewDetail(connectionTestDNSPreview{Matched: true, RuleIndex: 0})
	require.NotContains(t, unmeasured, "cache",
		"a preview with no DNS client measured nothing, and printing 'miss' would describe an observation that never happened")
	require.Equal(t, "rule[0] [A]", unmeasured,
		"and the detail must be exactly what it was before the cache facts existed")
}
