//go:build with_wireguard

package box_test

// Old-vs-new same-host, same-config, same-load workload probe (M06 Debug §5).
//
// It is intentionally written against APIs that exist in the a900 baseline as well as the current
// candidate, so the identical file can be copied to a detached a900 worktree and run there with
// only MEM03_PROBE_LABEL differing.
//
// One Box config has:
//   - five real, built, idle WireGuard heavy endpoints (default production policy permits four);
//   - one idle pooled HTTP connection from the real HTTP client manager DefaultTransport;
//   - one idle pooled UDP DNS transport socket;
//   - a real SOCKS inbound -> direct -> loopback echo peer with one long-lived active sibling flow;
//   - a paced table of short SOCKS+echo flows: 330 flows at 200 ms intervals (about 66 s), so the
//     production default 60 s idle timer fires during the load.
//
// The a900 baseline has no generic idle maintenance trigger, so it serves as the old version; the
// candidate f9e is the new version. The probe reports actual cleanup observed at the server/socket
// level (HTTP ConnState, DNS source port, expanded endpoint count), normal-path latency/allocation
// per flow, and the reconnect counts after the cleanup. It never reports footprint or device data.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route"
	singjson "github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

func mem03ProbeCountExpandedEndpoints(instance *box.Box) int {
	expanded := 0
	for _, endpoint := range instance.Endpoint().Endpoints() {
		if deferred, isDeferred := endpoint.(outbound.DeferredExpansion); isDeferred {
			if deferred.ExpansionObservation().Expanded {
				expanded++
			}
		}
	}
	return expanded
}

func TestMem03ProbeOldVsNewBusinessLoad(t *testing.T) {
	if os.Getenv("MEM03_PROBE_BUSINESS") != "1" {
		t.Skip("set MEM03_PROBE_BUSINESS=1 to run the ~66s real-default-interval old-vs-new workload")
	}
	label := mem03ProbeLabel()
	expectCleanup := os.Getenv("MEM03_PROBE_EXPECT_CLEANUP") == "1"

	// Local HTTP server: only ConnState/request counters, no external traffic.
	var httpRequests, httpNew, httpIdle, httpClosed atomic.Int32
	httpServer := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		httpRequests.Add(1)
		_, _ = writer.Write([]byte("ok"))
	}))
	httpServer.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			httpNew.Add(1)
		case http.StateIdle:
			httpIdle.Add(1)
		case http.StateClosed:
			httpClosed.Add(1)
		}
	}
	httpServer.Start()
	t.Cleanup(httpServer.Close)

	// Local UDP DNS server and its transport socket.
	packetConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	dnsPort := packetConn.LocalAddr().(*net.UDPAddr).Port
	var dnsQueries atomic.Int32
	var dnsLastSourcePort atomic.Int32
	serveMux := dns.NewServeMux()
	serveMux.HandleFunc(".", func(writer dns.ResponseWriter, request *dns.Msg) {
		response := new(dns.Msg)
		response.SetReply(request)
		if len(request.Question) == 1 && request.Question[0].Qtype == dns.TypeA {
			dnsQueries.Add(1)
			if remote, isUDP := writer.RemoteAddr().(*net.UDPAddr); isUDP {
				dnsLastSourcePort.Store(int32(remote.Port))
			}
			response.Answer = append(response.Answer, &dns.A{
				Hdr: dns.RR_Header{Name: request.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 3600},
				A:   net.ParseIP("127.0.0.1"),
			})
		}
		_ = writer.WriteMsg(response)
	})
	dnsServer := &dns.Server{PacketConn: packetConn, Handler: serveMux}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })

	// Five real WireGuard heavy endpoints (built at Start under the default production policy).
	clientKey, keyErr := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, keyErr)
	serverKey, keyErr := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, keyErr)
	privateKey := base64.StdEncoding.EncodeToString(clientKey.Bytes())
	serverPublic := base64.StdEncoding.EncodeToString(serverKey.PublicKey().Bytes())
	wireGuardEndpoints := make([]string, 0, 5)
	for index := 0; index < 5; index++ {
		wireGuardEndpoints = append(wireGuardEndpoints, fmt.Sprintf(`{"type":"wireguard","tag":"wg-%d","address":["172.19.9.%d/32"],"private_key":%q,"peers":[{"address":"127.0.0.1","port":%d,"public_key":%q,"allowed_ips":["0.0.0.0/0"]}]}`, index, index+2, privateKey, 51820+index, serverPublic))
	}
	echo := mem03ProbeStartEcho(t)
	socksPort := mem03ProbeFreeTCPPort(t)
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [{"type":"direct","tag":"direct"}],
  "endpoints": [%s],
  "route": {"final":"direct"},
  "dns": {
    "servers": [{"type":"udp","tag":"local","server":"127.0.0.1","server_port":%d}],
    "final": "local"
  }
}`, socksPort, strings.Join(wireGuardEndpoints, ","), dnsPort)
	ctx := include.Context(context.Background())
	options, decodeErr := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, decodeErr)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	// The production default interval (60s) is used; no test interval override.
	require.NoError(t, instance.Start())
	require.Eventually(t, func() bool { return mem03ProbeCountExpandedEndpoints(instance) == 5 },
		10*time.Second, 5*time.Millisecond, "five real WireGuard endpoints must be built at Start")
	endpointsInitial := mem03ProbeCountExpandedEndpoints(instance)

	// One real HTTP request through the shared default transport leaves one idle pooled connection.
	httpClientManager := service.FromContext[adapter.HTTPClientManager](ctx)
	require.NotNil(t, httpClientManager)
	httpTransport := httpClientManager.DefaultTransport()
	require.NotNil(t, httpTransport)
	httpClient := &http.Client{Transport: httpTransport, Timeout: 5 * time.Second}
	doHTTP := func() time.Duration {
		started := time.Now()
		response, requestErr := httpClient.Get(httpServer.URL)
		require.NoError(t, requestErr)
		_, _ = io.Copy(io.Discard, response.Body)
		require.NoError(t, response.Body.Close())
		return time.Since(started)
	}
	doHTTP()
	require.Eventually(t, func() bool { return httpRequests.Load() == 1 && httpIdle.Load() >= 1 },
		5*time.Second, 5*time.Millisecond, "the real shared HTTP transport must leave one idle connection")
	httpClosedBeforeLoop := httpClosed.Load()
	httpNewBeforeLoop := httpNew.Load()
	httpIdleBeforeLoop := httpIdle.Load()

	// One uncached real DNS lookup leaves one idle pooled UDP transport socket.
	router, isRouter := instance.Router().(*route.Router)
	require.True(t, isRouter)
	queryOptions := adapter.DNSQueryOptions{DisableCache: true, LookupStrategy: C.DomainStrategyIPv4Only}
	lookupDNS := func() (time.Duration, error) {
		started := time.Now()
		_, lookupErr := router.LookupDomain(context.Background(), "probe-workload.test", queryOptions)
		return time.Since(started), lookupErr
	}
	_, lookupErr := lookupDNS()
	require.NoError(t, lookupErr)
	require.EqualValues(t, 1, dnsQueries.Load())
	dnsPortInitial := int(dnsLastSourcePort.Load())
	require.NotZero(t, dnsPortInitial)

	// One stable active sibling for the whole run.
	active := mem03ProbeDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	mem03ProbeRoundTrip(t, active, "active-before")

	const (
		flowCount    = 330
		flowInterval = 200 * time.Millisecond
	)
	durations := make([]time.Duration, 0, flowCount)
	var allocBefore, allocAfter runtime.MemStats
	runtime.ReadMemStats(&allocBefore)
	loopStart := time.Now()
	for index := 0; index < flowCount; index++ {
		flowStart := time.Now()
		conn := mem03ProbeDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
		mem03ProbeRoundTrip(t, conn, fmt.Sprintf("p%04d", index))
		require.NoError(t, conn.Close())
		durations = append(durations, time.Since(flowStart))
		target := loopStart.Add(time.Duration(index+1) * flowInterval)
		if wait := time.Until(target); wait > 0 {
			time.Sleep(wait)
		}
	}
	loopElapsed := time.Since(loopStart)
	runtime.ReadMemStats(&allocAfter)
	flowP50, flowP95, flowP99, flowMax, flowMean := mem03ProbeSummary(durations)
	flowMaxIndex := 0
	for index, duration := range durations {
		if duration == flowMax {
			flowMaxIndex = index
			break
		}
	}
	bytesPerFlow := (allocAfter.TotalAlloc - allocBefore.TotalAlloc) / flowCount
	mallocsPerFlow := (allocAfter.Mallocs - allocBefore.Mallocs) / flowCount

	// Observe cleanup left behind by the 60s tick (new) or the untouched pools (old).
	httpClosedAfterLoop := httpClosed.Load()
	httpNewAfterLoop := httpNew.Load()
	httpRequestsAfterLoop := httpRequests.Load()
	httpIdleAfterLoop := httpIdle.Load()
	endpointsAfterLoop := mem03ProbeCountExpandedEndpoints(instance)

	dnsAfterStart := time.Now()
	_, afterLookupErr := lookupDNS()
	dnsAfterLookup := time.Since(dnsAfterStart)
	require.NoError(t, afterLookupErr)
	dnsUpstreamAfter := dnsQueries.Load()
	dnsPortAfter := int(dnsLastSourcePort.Load())

	httpNewBeforeReconnect := httpNew.Load()
	httpReconnectDuration := doHTTP()
	httpNewAfterReconnect := httpNew.Load()
	httpRequestsAfterReconnect := httpRequests.Load()

	mem03ProbeRoundTrip(t, active, "active-after")
	activeAfterOK := true
	require.NoError(t, active.Close())

	if expectCleanup {
		require.Greater(t, httpClosedAfterLoop, httpClosedBeforeLoop,
			"new: the automatic walk must close the idle HTTP connection")
		require.NotEqual(t, dnsPortInitial, dnsPortAfter,
			"new: the automatic walk must close the idle DNS transport UDP socket; the next lookup must dial a new source port")
		require.Less(t, endpointsAfterLoop, endpointsInitial,
			"new: the completed-walk boundary must evict the over-heavy-cap idle WireGuard endpoint")
		require.Greater(t, httpNewAfterReconnect, httpNewBeforeReconnect,
			"new: the next HTTP request after idle close must reconnect")
	} else {
		require.Equal(t, httpClosedBeforeLoop, httpClosedAfterLoop,
			"old baseline: without the idle trigger the pooled connection stays open")
		require.Equal(t, dnsPortInitial, dnsPortAfter,
			"old baseline: without the idle trigger the UDP DNS transport reuses the same socket")
		require.Equal(t, endpointsInitial, endpointsAfterLoop,
			"old baseline: no idle boundary request, so the heavy endpoints stay expanded")
		require.Equal(t, httpNewBeforeReconnect, httpNewAfterReconnect,
			"old baseline: the pooled HTTP connection is reused without a reconnect")
	}

	t.Logf("MEM03-WORKLOAD label=%s go=%s gomaxprocs=%d expect_cleanup=%v duration_ms=%d flows=%d "+
		"flow_p50_us=%.1f flow_p95_us=%.1f flow_p99_us=%.1f flow_max_us=%.1f flow_max_index=%d flow_mean_us=%.1f "+
		"total_alloc_bytes=%d bytes_per_flow=%d mallocs=%d mallocs_per_flow=%d "+
		"http_idle_before=%d http_closed_before_loop=%d http_closed_after_loop=%d http_idle_after_loop=%d http_requests_after_loop=%d "+
		"http_new_before_loop=%d http_new_after_loop=%d endpoints_initial=%d endpoints_after_loop=%d "+
		"dns_port_initial=%d dns_port_after=%d dns_upstream_after=%d "+
		"dns_lookup_after_tick_us=%.1f http_reconnect_new_delta=%d http_reconnect_us=%.1f http_requests_after_reconnect=%d active_after_ok=%v",
		label, runtime.Version(), runtime.GOMAXPROCS(0), expectCleanup, loopElapsed.Milliseconds(), flowCount,
		float64(flowP50.Nanoseconds())/1000, float64(flowP95.Nanoseconds())/1000, float64(flowP99.Nanoseconds())/1000,
		float64(flowMax.Nanoseconds())/1000, flowMaxIndex, float64(flowMean.Nanoseconds())/1000,
		allocAfter.TotalAlloc-allocBefore.TotalAlloc, bytesPerFlow, allocAfter.Mallocs-allocBefore.Mallocs, mallocsPerFlow,
		httpIdleBeforeLoop, httpClosedBeforeLoop, httpClosedAfterLoop, httpIdleAfterLoop, httpRequestsAfterLoop,
		httpNewBeforeLoop, httpNewAfterLoop, endpointsInitial, endpointsAfterLoop,
		dnsPortInitial, dnsPortAfter, dnsUpstreamAfter,
		float64(dnsAfterLookup.Nanoseconds())/1000, httpNewAfterReconnect-httpNewBeforeReconnect,
		float64(httpReconnectDuration.Nanoseconds())/1000, httpRequestsAfterReconnect, activeAfterOK)
}
