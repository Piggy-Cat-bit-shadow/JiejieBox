package box_test

// Portable old-vs-new probes for M05/M06. This file deliberately uses only APIs that exist in the
// a900 baseline as well as in the current candidate, so the identical file can be copied into a
// detached a900 worktree and run there. Probe helpers are prefixed mem03Probe to avoid collisions.

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"sort"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route"
	singjson "github.com/sagernet/sing/common/json"
	"github.com/stretchr/testify/require"
)

func mem03ProbeLabel() string {
	label := os.Getenv("MEM03_PROBE_LABEL")
	if label == "" {
		label = "unlabeled"
	}
	return label
}

func mem03ProbeFreeTCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return port
}

type mem03ProbeEcho struct {
	address string
	accepts atomic.Int32
}

func mem03ProbeStartEcho(t *testing.T) *mem03ProbeEcho {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	server := &mem03ProbeEcho{address: listener.Addr().String()}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			server.accepts.Add(1)
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return server
}

func mem03ProbeDialSOCKS5(t *testing.T, proxyAddress, destinationAddress string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", proxyAddress, 5*time.Second)
	require.NoError(t, err)
	fail := func(message string, failure error) {
		if failure != nil {
			_ = conn.Close()
			require.NoError(t, failure, message)
		}
	}
	_, err = conn.Write([]byte{5, 1, 0})
	fail("write SOCKS greeting", err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(conn, greeting)
	fail("read SOCKS greeting", err)
	require.Equal(t, []byte{5, 0}, greeting)
	host, portText, err := net.SplitHostPort(destinationAddress)
	require.NoError(t, err)
	ipv4 := net.ParseIP(host).To4()
	require.NotNil(t, ipv4)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	request := []byte{5, 1, 0, 1}
	request = append(request, ipv4...)
	request = binary.BigEndian.AppendUint16(request, uint16(port))
	_, err = conn.Write(request)
	fail("write SOCKS connect", err)
	header := make([]byte, 4)
	_, err = io.ReadFull(conn, header)
	fail("read SOCKS reply header", err)
	require.Equal(t, []byte{5, 0, 0, 1}, header)
	bound := make([]byte, 4+2)
	_, err = io.ReadFull(conn, bound)
	fail("read SOCKS reply address", err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func mem03ProbeRoundTrip(t *testing.T, conn net.Conn, payload string) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err := conn.Write([]byte(payload))
	require.NoError(t, err)
	buffer := make([]byte, len(payload))
	_, err = io.ReadFull(conn, buffer)
	require.NoError(t, err)
	require.Equal(t, payload, string(buffer))
	require.NoError(t, conn.SetDeadline(time.Time{}))
}

func mem03ProbeSummary(durations []time.Duration) (p50, p95, p99, max, mean time.Duration) {
	if len(durations) == 0 {
		return
	}
	sorted := append([]time.Duration(nil), durations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var total time.Duration
	for _, duration := range sorted {
		total += duration
	}
	p50 = sorted[(len(sorted)-1)*50/100]
	p95 = sorted[(len(sorted)-1)*95/100]
	p99 = sorted[(len(sorted)-1)*99/100]
	max = sorted[len(sorted)-1]
	mean = total / time.Duration(len(sorted))
	return
}

// TestMem03ProbeDNSLookupCostAndHitRate measures, on the host and against a local UDP DNS server:
//
//   - the number of upstream A queries for one warm miss, H cached hits, N unique cold lookups;
//   - cached-hit latency/allocation per lookup (the hit-rate side: H hits with zero upstream delta);
//   - cold-lookup latency (local UDP upstream);
//   - direct TrimCaches cleanup cost (entry count removed, wall time, ns per removed entry) after
//     the TTL has lapsed, and whether trimming itself sends an upstream query;
//   - the cost of re-obtaining data (cold lookup latency/upstream count) after the cleanup.
//
// The same test file is run against the a900 baseline ("old") and the candidate ("new") with
// MEM03_PROBE_LABEL; only the label differs. Numbers are host measurements, not device savings.
// It is opt-in (MEM03_PROBE_DNS=1) so ordinary and -race suites do not spend seconds populating
// TTL-bound entries; a race-instrumented run is slower and must not carry a fixed 3s budget.
func TestMem03ProbeDNSLookupCostAndHitRate(t *testing.T) {
	if os.Getenv("MEM03_PROBE_DNS") != "1" {
		t.Skip("set MEM03_PROBE_DNS=1 to run the ~4s DNS lookup-cost TTL probe")
	}
	const (
		ttlSeconds = 3
		hitCount   = 500
		nameCount  = 3000
		postCount  = 10
	)
	packetConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	dnsPort := packetConn.LocalAddr().(*net.UDPAddr).Port
	var aQueries atomic.Int32
	serveMux := dns.NewServeMux()
	serveMux.HandleFunc(".", func(writer dns.ResponseWriter, request *dns.Msg) {
		response := new(dns.Msg)
		response.SetReply(request)
		if len(request.Question) == 1 && request.Question[0].Qtype == dns.TypeA {
			aQueries.Add(1)
			response.Answer = append(response.Answer, &dns.A{
				Hdr: dns.RR_Header{
					Name:   request.Question[0].Name,
					Rrtype: dns.TypeA,
					Class:  dns.ClassINET,
					Ttl:    ttlSeconds,
				},
				A: net.ParseIP("127.0.0.1"),
			})
		}
		_ = writer.WriteMsg(response)
	})
	dnsServer := &dns.Server{PacketConn: packetConn, Handler: serveMux}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })

	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "outbounds": [{"type":"direct","tag":"direct"}],
  "route": {"final":"direct"},
  "dns": {
    "servers": [{"type":"udp","tag":"local","server":"127.0.0.1","server_port":%d}],
    "final": "local",
    "cache_capacity": 4096
  }
}`, dnsPort)
	ctx := include.Context(context.Background())
	options, decodeErr := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, decodeErr)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	require.NoError(t, instance.Start())
	router, isRouter := instance.Router().(*route.Router)
	require.True(t, isRouter)
	queryOptions := adapter.DNSQueryOptions{LookupStrategy: C.DomainStrategyIPv4Only}
	lookup := func(name string) (time.Duration, error) {
		started := time.Now()
		_, lookupErr := router.LookupDomain(context.Background(), name, queryOptions)
		return time.Since(started), lookupErr
	}

	_, warmErr := router.LookupDomain(context.Background(), "probe-warm.test", queryOptions)
	require.NoError(t, warmErr)
	require.EqualValues(t, 1, aQueries.Load(), "one cold lookup must produce exactly one upstream A query")

	var memBefore, memAfter runtime.MemStats
	runtime.ReadMemStats(&memBefore)
	hitBatchStart := time.Now()
	hitDurations := make([]time.Duration, 0, hitCount)
	for i := 0; i < hitCount; i++ {
		duration, hitErr := lookup("probe-warm.test")
		require.NoError(t, hitErr)
		hitDurations = append(hitDurations, duration)
	}
	hitBatchElapsed := time.Since(hitBatchStart)
	runtime.ReadMemStats(&memAfter)
	hitUpstreamDelta := aQueries.Load() - 1
	require.Zero(t, hitUpstreamDelta, "cached hits must not query the upstream")
	_, _, _, hitMax, _ := mem03ProbeSummary(hitDurations)
	hitBytesPerLookup := (memAfter.TotalAlloc - memBefore.TotalAlloc) / hitCount
	hitAllocsPerLookup := (memAfter.Mallocs - memBefore.Mallocs) / hitCount
	hitNsPerLookup := hitBatchElapsed.Nanoseconds() / hitCount

	names := make([]string, 0, nameCount)
	for i := 0; i < nameCount; i++ {
		names = append(names, fmt.Sprintf("probe-%03d.test", i))
	}
	populateBatchStart := time.Now()
	populateDurations := make([]time.Duration, 0, nameCount)
	for _, name := range names {
		duration, lookupErr := lookup(name)
		require.NoError(t, lookupErr)
		populateDurations = append(populateDurations, duration)
	}
	populateElapsed := time.Since(populateBatchStart)
	lastPopulate := time.Now()
	require.EqualValues(t, 1+nameCount, aQueries.Load(), "each unique cold name must query upstream once")
	_, _, _, _, _ = mem03ProbeSummary(populateDurations)
	populateNsPerLookup := populateElapsed.Nanoseconds() / nameCount

	// Let every populated entry lapse, measured from the LAST write rather than the first: a
	// race-instrumented or loaded host can take longer than the TTL to populate all 3000 names.
	// No lookup is made during this wait: the removal below must be TrimCaches' own work, not
	// read-path expiry.
	if remaining := time.Until(lastPopulate.Add((ttlSeconds + 1) * time.Second)); remaining > 0 {
		time.Sleep(remaining)
	}
	releaser, hasReleaser := instance.Network().(adapter.CacheMemoryReleaser)
	require.True(t, hasReleaser)
	upstreamBeforeTrim := aQueries.Load()
	trimStarted := time.Now()
	trimmed := releaser.TrimCaches(context.Background())
	trimDuration := time.Since(trimStarted)
	require.GreaterOrEqual(t, trimmed, nameCount*3/4,
		"the cache may evict some entries at its budget, but the bulk of the lapsed entries must be actually removed")
	require.Equal(t, upstreamBeforeTrim, aQueries.Load(), "TrimCaches itself must not issue an upstream query")

	postDurations := make([]time.Duration, 0, postCount)
	postBatchStart := time.Now()
	for _, name := range names[:postCount] {
		duration, postErr := lookup(name)
		require.NoError(t, postErr)
		postDurations = append(postDurations, duration)
	}
	postElapsed := time.Since(postBatchStart)
	postUpstreamDelta := aQueries.Load() - upstreamBeforeTrim
	require.EqualValues(t, postCount, postUpstreamDelta,
		"after the cleanup each re-obtained name must query upstream exactly once")
	_, _, _, _, _ = mem03ProbeSummary(postDurations)
	postNsPerLookup := postElapsed.Nanoseconds() / postCount

	t.Logf("MEM03-DNS label=%s ttl_s=%d hit_count=%d hit_upstream_delta=%d hit_rate=1.000 hit_ns_per_lookup=%d hit_max_sample_ns=%d hit_bytes_per_lookup=%d hit_allocs_per_lookup=%d "+
		"populate_count=%d populate_ns_per_lookup=%d "+
		"trim_removed=%d trim_ns=%d trim_ns_per_entry=%.1f upstream_before_trim=%d "+
		"post_trim_count=%d post_trim_upstream_delta=%d post_trim_ns_per_lookup=%d",
		mem03ProbeLabel(), ttlSeconds, hitCount, hitUpstreamDelta,
		hitNsPerLookup, hitMax.Nanoseconds(), hitBytesPerLookup, hitAllocsPerLookup,
		nameCount, populateNsPerLookup,
		trimmed, trimDuration.Nanoseconds(), float64(trimDuration.Nanoseconds())/float64(trimmed), upstreamBeforeTrim,
		postCount, postUpstreamDelta, postNsPerLookup)
}
