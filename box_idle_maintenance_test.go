package box_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/route"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// These are the M02/M06 real-Box proofs for the generic automatic idle-maintenance trigger:
//
//   - a real non-NE Box (no oom-killer service, no pressure source, no device pause) runs its own
//     conservative trigger while one real loopback flow is still active;
//   - the idle LazyOutbound expansion is really evicted (owner state returns to NeverBuilt), an
//     unexpanded sibling stays unbuilt, the active flow still round-trips, and the network reset
//     generation does not move;
//   - a held expansion is preserved until the last manager lease is returned and is then retired
//     by the next evidence-backed pass; a reconnect rebuilds it exactly once;
//   - without new flow evidence a tick does not walk anyone, and a zero-yield pass cannot re-arm
//     itself on the same counters.

type idleObservedExpansion interface {
	outbound.DeferredExpansion
	Builds() int
}

func serviceReporter(t *testing.T, ctx context.Context) adapter.ResidencyReporter {
	t.Helper()
	reporter := service.FromContext[adapter.ResidencyReporter](ctx)
	require.NotNil(t, reporter, "a started Box must publish its residency reporter on its context")
	return reporter
}

type idleEchoServer struct {
	address string
	accepts atomic.Int32
}

func startIdleEchoServer(t *testing.T) *idleEchoServer {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	server := &idleEchoServer{address: listener.Addr().String()}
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

func idleDialSOCKS5(t *testing.T, proxyAddress string, destinationAddress string) net.Conn {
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
	fail("write the SOCKS greeting", err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(conn, greeting)
	fail("read the SOCKS greeting", err)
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
	fail("write the SOCKS connect", err)
	header := make([]byte, 4)
	_, err = io.ReadFull(conn, header)
	fail("read the SOCKS reply header", err)
	require.Equal(t, []byte{5, 0, 0, 1}, header)
	bound := make([]byte, 4+2)
	_, err = io.ReadFull(conn, bound)
	fail("read the SOCKS reply address", err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func idleEchoRoundTrip(t *testing.T, conn net.Conn, payload string) {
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

func idleLazyTrojanConfig(tag string, serverPort int) string {
	return fmt.Sprintf(`{"type":"trojan","tag":%q,"server":"127.0.0.1","server_port":%d,`+
		`"password":"p","tls":{"enabled":true,"insecure":true}}`, tag, serverPort)
}

func newIdleMaintenanceTestBox(t *testing.T, socksPort int, lazyOutbounds ...string) *box.Box {
	t.Helper()
	outbounds := `{"type":"direct","tag":"direct"}`
	if len(lazyOutbounds) > 0 {
		outbounds += "," + strings.Join(lazyOutbounds, ",")
	}
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [%s],
  "route": {"final":"direct"}
}`, socksPort, outbounds)
	ctx, options := decodeBoxOptions(t, config)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { _ = instance.Close() })
	return instance
}

func idleExpandLazy(t *testing.T, manager *outbound.Manager, tag string, closedPort int) idleObservedExpansion {
	t.Helper()
	object, loaded := manager.Outbound(tag)
	require.True(t, loaded, "outbound %s is missing", tag)
	expansion, isExpansion := object.(idleObservedExpansion)
	require.True(t, isExpansion, "outbound %s is not a deferred expansion: %T", tag, object)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := expansion.DialContext(ctx, "tcp", M.ParseSocksaddrHostPort("127.0.0.1", uint16(closedPort)))
	if conn != nil {
		_ = conn.Close()
	}
	require.Error(t, err, "the closed loopback target must fail even though the expansion was built")
	require.True(t, expansion.ExpansionObservation().Expanded, "the failed dial must still expand the node")
	require.Zero(t, expansion.ExpansionObservation().Dialing)
	return expansion
}

func idleSetDefaultExpansionCapZero(t *testing.T, manager *outbound.Manager) {
	t.Helper()
	policy, armed := manager.DeferredReclaimPolicy()
	require.True(t, armed, "the production deferred-reclaim policy must be armed")
	if policy.MaxExpandedPerUnit == nil {
		policy.MaxExpandedPerUnit = make(map[outbound.ResidencyUnit]int)
	}
	policy.MaxExpandedPerUnit[outbound.ResidencyUnitDefault] = 0
	// The deferred owner debounces IdleWalk sweeps for 30 s by default. This test wants the second
	// evidence-backed attempt to reach the owner immediately, so its policy clock is disabled; the
	// production debounce itself is covered by the existing reclaim tests.
	policy.MinInterval = 0
	manager.SetDeferredReclaimPolicy(policy)
}

func idleWaitForCompletedAttempts(t *testing.T, instance *box.Box, count uint64) {
	t.Helper()
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().CompletedAttempts >= count
	}, 5*time.Second, 2*time.Millisecond,
		"the real Box automatic idle-maintenance trigger did not complete attempt %d: %+v",
		count, instance.IdleMaintenanceStats())
}

func TestRealBoxAutomaticIdleMaintenanceReleasesIdleExpansionWithActiveSibling(t *testing.T) {
	echo := startIdleEchoServer(t)
	ports := freeTCPPorts(t, 3)
	socksPort, closedPort, neverPort := int(ports[0]), int(ports[1]), int(ports[2])
	instance := newIdleMaintenanceTestBox(t, socksPort,
		idleLazyTrojanConfig("idle-lazy", closedPort),
		idleLazyTrojanConfig("never-lazy", neverPort),
	)
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())

	initial := instance.IdleMaintenanceStats()
	require.True(t, initial.Installed, "a plain desktop/server Box with no oom-killer service must install the trigger")
	require.Zero(t, initial.Attempts)
	require.Zero(t, initial.CompletedAttempts)
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().SkippedNoEvidence >= 3
	}, 5*time.Second, 5*time.Millisecond)
	require.Zero(t, instance.IdleMaintenanceStats().Attempts,
		"a tick without new flow evidence must not walk any owner")

	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)
	idle := idleExpandLazy(t, manager, "idle-lazy", closedPort)
	never, loaded := manager.Outbound("never-lazy")
	require.True(t, loaded)
	neverExpansion := never.(idleObservedExpansion)
	require.Equal(t, 1, instance.DeferredExpansionCount())
	require.Equal(t, 1, idle.Builds())
	require.Zero(t, neverExpansion.Builds())
	// The expansion alone is not the trigger: only the ConnectionManager's existing flow evidence
	// is. Wait several evidence ticks before any business flow exists and require Attempts==0.
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, instance.IdleMaintenanceStats().Attempts,
		"an outbound-side expansion alone must not substitute for the flow evidence")

	idleSetDefaultExpansionCapZero(t, manager)

	resetCounter, hasResetCounter := instance.Network().(adapter.NetworkResetCounter)
	require.True(t, hasResetCounter)
	resetBefore := resetCounter.NetworkResetGeneration()

	// One ACTIVE sibling flow, through a real SOCKS inbound, real ConnectionManager and direct
	// outbound, to a real loopback echo peer. It stays open and must keep round-tripping.
	active := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	idleEchoRoundTrip(t, active, "active-sibling-before")
	// The new inbound flow's sequence advance is the local evidence. The walk is allowed while
	// this flow is still active and no pressure/zero-connection condition exists.
	idleWaitForCompletedAttempts(t, instance, 1)
	require.Eventually(t, func() bool {
		return instance.DeferredExpansionCount() == 0 &&
			idle.ExpansionObservation().State == outbound.LazyStateNeverBuilt
	}, 5*time.Second, 2*time.Millisecond,
		"the automatic pass must reach the real LazyOutbound owner and really retire the idle expansion")
	require.Eventually(t, func() bool {
		stats := instance.IdleMaintenanceStats()
		return stats.LowYieldStreak == 0 && stats.DeferredEvictionsSeen >= 1
	}, 5*time.Second, 2*time.Millisecond,
		"the real deferred eviction must be observed as a provable yield and clear low-yield suppression")

	idleEchoRoundTrip(t, active, "active-sibling-after")
	require.Equal(t, resetBefore, resetCounter.NetworkResetGeneration(),
		"the idle pass must not reset the network")
	require.Zero(t, neverExpansion.Builds(), "the idle pass must not build a never-demanded node")
	require.Equal(t, 1, idle.Builds(), "the idle expansion must not be rebuilt by the pass")
	statsAfterFirst := instance.IdleMaintenanceStats()
	require.Equal(t, statsAfterFirst.Attempts, statsAfterFirst.CompletedAttempts,
		"a completed automatic attempt must report both its entry and completion before an owner is read")
	attemptsWhileActive := statsAfterFirst.CompletedAttempts
	require.GreaterOrEqual(t, attemptsWhileActive, uint64(1))

	// End the active flow: the tracked-connection count falls, which is new evidence for one more
	// (now zero-yield) pass. After it consumes that evidence the same counters must not re-arm it.
	require.NoError(t, active.Close())
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().CompletedAttempts > attemptsWhileActive
	}, 5*time.Second, 2*time.Millisecond,
		"the falling tracked-connection count after the last flow ends must reach one more pass")
	stats := instance.IdleMaintenanceStats()
	require.Greater(t, stats.Attempts, attemptsWhileActive)
	require.Equal(t, stats.Attempts, stats.CompletedAttempts,
		"waiting for CompletedAttempts must mean the whole automatic attempt has returned and recorded its state")
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().SkippedNoEvidence > stats.SkippedNoEvidence+3
	}, 5*time.Second, 5*time.Millisecond,
		"ticks after a consumed zero-yield pass must only observe and skip")
	require.Equal(t, stats.Attempts, instance.IdleMaintenanceStats().Attempts,
		"the same zero-yield evidence must not be re-swept")
	require.Equal(t, resetBefore, resetCounter.NetworkResetGeneration(),
		"the zero-yield pass must not reset the network either")

	require.NoError(t, instance.Close())
	closedAttempts := instance.IdleMaintenanceStats().Attempts
	time.Sleep(60 * time.Millisecond)
	require.Equal(t, closedAttempts, instance.IdleMaintenanceStats().Attempts,
		"the stopped trigger must not run after Close")
}

func TestRealBoxAutomaticIdleMaintenanceRespectsLeaseThenRebuildsOnce(t *testing.T) {
	echo := startIdleEchoServer(t)
	ports := freeTCPPorts(t, 3)
	socksPort, heldPort, idlePort := int(ports[0]), int(ports[1]), int(ports[2])
	instance := newIdleMaintenanceTestBox(t, socksPort,
		idleLazyTrojanConfig("held-lazy", heldPort),
		idleLazyTrojanConfig("idle-lazy", idlePort),
	)
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())
	require.True(t, instance.IdleMaintenanceStats().Installed)
	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)

	held := idleExpandLazy(t, manager, "held-lazy", heldPort)
	idle := idleExpandLazy(t, manager, "idle-lazy", idlePort)
	require.Equal(t, 2, instance.DeferredExpansionCount())
	idleSetDefaultExpansionCapZero(t, manager)
	releaseLease, acquired := manager.AcquireOutbound(held)
	require.True(t, acquired)
	require.EqualValues(t, 1, held.ExpansionObservation().Leased)

	// Real business flow supplies the evidence while both expansions are idle from the policy's
	// point of view. The shared lease, not a global pause, is what protects "held".
	active := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	idleEchoRoundTrip(t, active, "lease-sibling-before")
	idleWaitForCompletedAttempts(t, instance, 1)
	require.Eventually(t, func() bool {
		return idle.ExpansionObservation().State == outbound.LazyStateNeverBuilt
	}, 5*time.Second, 2*time.Millisecond, "the unleased idle expansion must be retired")
	require.True(t, held.ExpansionObservation().Expanded, "a leased expansion must survive the automatic pass")
	require.EqualValues(t, 1, held.ExpansionObservation().Leased)
	require.Equal(t, 1, instance.DeferredExpansionCount())
	require.Equal(t, 1, held.Builds())
	idleEchoRoundTrip(t, active, "lease-sibling-after")

	// Last holder leaves. The next evidence-backed pass retires the now-idle expansion.
	releaseLease()
	require.NoError(t, active.Close())
	idleWaitForCompletedAttempts(t, instance, 2)
	require.Eventually(t, func() bool {
		return instance.DeferredExpansionCount() == 0 &&
			held.ExpansionObservation().State == outbound.LazyStateNeverBuilt
	}, 5*time.Second, 2*time.Millisecond,
		"the last lease holder leaving must let a later evidence-backed pass retire the expansion")

	// Reconnect after retirement: a fresh demand rebuilds exactly once, and the automatic pass
	// itself has not dialled or rebuilt anything.
	rebuilt := idleExpandLazy(t, manager, "held-lazy", heldPort)
	require.Equal(t, 2, rebuilt.Builds())
	require.Equal(t, 1, instance.DeferredExpansionCount())
}

// A desktop/server Box that already carries the oom-killer service has an automatic memory owner.
// The generic trigger must not add a second scheduling flow behind it. This is the real-context
// half of the eligibility matrix: the decision is read from the context's *oomkiller.Service, not
// supplied by the test.
func TestRealBoxIdleMaintenanceStandsDownWhenOOMKillerServiceExists(t *testing.T) {
	socksPort := int(freeTCPPorts(t, 1)[0])
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "services": [{"type":"oom-killer","tag":"oom"}],
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [{"type":"direct","tag":"direct"}],
  "route": {"final":"direct"}
}`, socksPort)
	ctx, options := decodeBoxOptions(t, config)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { _ = instance.Close() })
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())
	require.False(t, instance.IdleMaintenanceStats().Installed,
		"a Box with the existing oom-killer automatic owner must not install the generic trigger")
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, instance.IdleMaintenanceStats().Attempts)
}

// The endpoint class is reachable by the shared retirement enumeration but exposes no
// IdleConnectionReleaser: no production endpoint type implements CloseIdleConnections. This is a
// live snapshot from a started Box that publishes the real masque-client endpoint (the no-tag
// registry), not just a comment: the class is visited, the L2 walk cannot act on it, and its
// deferred heavy object is reclaimed only by the completed-walk boundary request (see the separate
// with_wireguard real-Box test).
func TestRealBoxResidencySnapshotShowsEndpointClassIsReachableButNotIdleReleasable(t *testing.T) {
	ctx, options := decodeBoxOptions(t, masqueEndpointBoxConfig)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	require.NoError(t, instance.Start())
	snapshot := serviceReporter(t, ctx).ResidencySnapshot()
	require.GreaterOrEqual(t, snapshot.Endpoints.Reachable, 1,
		"the real masque-client endpoint must be enumerated by the shared owner walk")
	require.Zero(t, snapshot.Endpoints.Releasable,
		"the endpoint class has no IdleConnectionReleaser implementation; a releasable count here would be a false claim")
	endpoints := instance.Endpoint().Endpoints()
	require.NotEmpty(t, endpoints)
	for _, endpoint := range endpoints {
		_, isIdleReleaser := endpoint.(adapter.IdleConnectionReleaser)
		require.False(t, isIdleReleaser, "endpoint %T unexpectedly implements IdleConnectionReleaser", endpoint)
	}
}

// The generic pass' L1 call is TrimExpiredCaches. This is a real DNS round trip through a real Box
// and its real dns.Router: the answer is cached, a first low-activity pass while it is still valid
// must keep it (no upstream query), and after its TTL has lapsed the automatic pass must remove it
// so the next lookup asks the server again. Nothing here calls the DNS shrink/restore path: that
// path stays owned by the iOS MemoryDirector permit and is not part of the ordinary idle trigger.
func TestRealBoxAutomaticIdleMaintenanceTrimsExpiredDNSCacheOnly(t *testing.T) {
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
			record, recordErr := dns.NewRR("expire.test. 2 IN A 127.0.0.1")
			if recordErr == nil {
				response.Answer = append(response.Answer, record)
			}
		}
		_ = writer.WriteMsg(response)
	})
	dnsServer := &dns.Server{PacketConn: packetConn, Handler: serveMux}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })

	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [{"type":"direct","tag":"direct"}],
  "route": {"final":"direct"},
  "dns": {
    "servers": [{"type":"udp","tag":"local","server":"127.0.0.1","server_port":%d}],
    "final": "local"
  }
}`, socksPort, dnsPort)
	ctx, options := decodeBoxOptions(t, config)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())
	require.True(t, instance.IdleMaintenanceStats().Installed)

	lookup := func() {
		router, isRouter := instance.Router().(*route.Router)
		require.True(t, isRouter)
		addresses, lookupErr := router.LookupDomain(context.Background(), "expire.test", adapter.DNSQueryOptions{})
		require.NoError(t, lookupErr)
		require.NotEmpty(t, addresses)
	}
	shortFlow := func() {
		conn := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
		idleEchoRoundTrip(t, conn, "dns-cache-flow")
		require.NoError(t, conn.Close())
	}

	lookup()
	require.EqualValues(t, 1, aQueries.Load())
	shortFlow()
	idleWaitForCompletedAttempts(t, instance, 1)
	lookup()
	require.EqualValues(t, 1, aQueries.Load(),
		"a valid cached answer must survive the ordinary idle pass (only expired entries are dropped)")

	// Let the 2-second answer lifetime lapse without reading the cache: the removal must be the
	// automatic TrimExpiredCaches pass, not a read-path refresh or a capacity shrink.
	time.Sleep(2200 * time.Millisecond)
	cacheTrimmedBefore := instance.IdleMaintenanceStats().CacheEntriesTrimmed
	shortFlow()
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().CacheEntriesTrimmed > cacheTrimmedBefore
	}, 5*time.Second, 2*time.Millisecond,
		"the automatic pass must actually remove the lapsed DNS answer (cumulative entry count must grow)")
	require.EqualValues(t, 1, aQueries.Load(),
		"trimming an expired entry must not itself issue an upstream query")
	lookup()
	require.EqualValues(t, 2, aQueries.Load(),
		"after the automatic expiry trim the next lookup must reach the server again")
}

// A zero-yield walk must not be re-armed by every new inbound flow. This is the independent
// counterexample the X01 review asked for: with only the direct outbound (no deferred expansion,
// empty DNS cache) each attempt is provably fruitless. New flows inside the cooldown are consumed
// without a walk; waiting out the cooldown with no new flow does not produce a delayed retry; one
// fresh flow after the cooldown tries once more and doubles the next cooldown. The first flow's
// normal low-activity trigger still happens before any suppression exists.
func TestRealBoxIdleMaintenanceLowYieldCooldownDoesNotRearmPerFlow(t *testing.T) {
	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	instance := newIdleMaintenanceTestBox(t, socksPort)
	instance.SetIdleMaintenanceIntervalForTest(50 * time.Millisecond)
	require.NoError(t, instance.Start())
	require.True(t, instance.IdleMaintenanceStats().Installed)

	sendFlow := func() {
		conn := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
		idleEchoRoundTrip(t, conn, "low-yield-flow")
		require.NoError(t, conn.Close())
	}
	waitForLowYield := func(streak uint64) {
		t.Helper()
		require.Eventually(t, func() bool {
			stats := instance.IdleMaintenanceStats()
			return stats.CompletedAttempts >= streak && stats.LowYieldStreak >= streak
		}, 5*time.Second, 2*time.Millisecond,
			"the zero-yield attempt %d did not complete before the next phase", streak)
	}

	// First low-activity flow: the ordinary attempt is allowed and proves zero yield (no lazy
	// expansion exists, no DNS entry is expired).
	sendFlow()
	waitForLowYield(1)
	stats := instance.IdleMaintenanceStats()
	require.EqualValues(t, 1, stats.Attempts)
	require.EqualValues(t, 1, stats.CompletedAttempts)
	require.EqualValues(t, 0, stats.CacheEntriesTrimmed)
	require.EqualValues(t, 1, stats.LowYieldStreak)

	// Many new flows inside the cooldown: each is NEW evidence but the walk was just proven
	// fruitless, so none may start a sweep. The ticks are counted as suppressed, not as attempts.
	for range 5 {
		sendFlow()
	}
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().SuppressedTicks >= 1
	}, 5*time.Second, 2*time.Millisecond,
		"new flows inside the low-yield cooldown must be observed and suppressed")
	require.EqualValues(t, 1, instance.IdleMaintenanceStats().Attempts,
		"new flows inside the low-yield cooldown must not re-arm the scan")

	// Evidence inside the cooldown was consumed: expiry alone must not produce a delayed retry.
	time.Sleep(700 * time.Millisecond) // interval*10 = 500 ms for the first zero-yield attempt
	require.EqualValues(t, 1, instance.IdleMaintenanceStats().Attempts,
		"a suppressed flow must not remain pending and fire when the cooldown expires")

	// A fresh flow after the cooldown is allowed exactly one new attempt, whose continuation
	// doubles the suppression (50 ms * 20 = 1 s) because it is zero-yield again.
	sendFlow()
	waitForLowYield(2)
	require.EqualValues(t, 2, instance.IdleMaintenanceStats().Attempts)
	require.EqualValues(t, 2, instance.IdleMaintenanceStats().CompletedAttempts)
	suppressedBeforeSecond := instance.IdleMaintenanceStats().SuppressedTicks
	for range 5 {
		sendFlow()
	}
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().SuppressedTicks > suppressedBeforeSecond
	}, 5*time.Second, 2*time.Millisecond)
	require.EqualValues(t, 2, instance.IdleMaintenanceStats().Attempts)
	time.Sleep(1200 * time.Millisecond) // interval*20 = 1 s
	require.EqualValues(t, 2, instance.IdleMaintenanceStats().Attempts,
		"the doubled cooldown must also consume flows without any delayed re-arm")

	sendFlow()
	waitForLowYield(3)
	require.EqualValues(t, 3, instance.IdleMaintenanceStats().Attempts)
	require.EqualValues(t, 3, instance.IdleMaintenanceStats().CompletedAttempts)
}

// This is the real production cadence check, opt-in because it waits two real one-minute ticks.
// Run with SING_BOX_IDLE_MAINTENANCE_WALLCLOCK=1 go test -run TestRealBoxIdleMaintenanceDefaultIntervalWallClock -v .
// It uses no test interval override: the first attempt must follow the real 60s timer after a flow;
// the next tick (another real ~60s later) must observe new flows and suppress them because the
// first attempt was zero-yield. It is host wall-clock evidence, not a device measurement.
func TestRealBoxIdleMaintenanceDefaultIntervalWallClock(t *testing.T) {
	if os.Getenv("SING_BOX_IDLE_MAINTENANCE_WALLCLOCK") != "1" {
		t.Skip("set SING_BOX_IDLE_MAINTENANCE_WALLCLOCK=1 to wait two real 60s timer ticks")
	}
	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	instance := newIdleMaintenanceTestBox(t, socksPort)
	require.NoError(t, instance.Start())
	require.True(t, instance.IdleMaintenanceStats().Installed)
	started := time.Now()
	sendFlow := func() {
		conn := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
		idleEchoRoundTrip(t, conn, "default-interval-wallclock")
		require.NoError(t, conn.Close())
	}
	sendFlow()
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().CompletedAttempts >= 1
	}, 80*time.Second, 50*time.Millisecond, "the real default 60s timer did not complete the first attempt")
	firstElapsed := time.Since(started)
	require.GreaterOrEqual(t, firstElapsed, 55*time.Second)
	require.Less(t, firstElapsed, 80*time.Second)
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().LowYieldStreak >= 1
	}, time.Second, 5*time.Millisecond)
	t.Logf("default interval wall-clock: first automatic attempt after %s, attempts=1, zero-yield suppression armed",
		firstElapsed.Round(time.Millisecond))

	secondStarted := time.Now()
	for range 3 {
		sendFlow()
	}
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().SuppressedTicks >= 1
	}, 80*time.Second, 50*time.Millisecond,
		"the next real 60s tick did not observe and suppress the new flows inside the cooldown")
	secondElapsed := time.Since(secondStarted)
	require.GreaterOrEqual(t, secondElapsed, 50*time.Second)
	stats := instance.IdleMaintenanceStats()
	require.EqualValues(t, 1, stats.Attempts,
		"new flows observed by the default 60s timer inside the zero-yield cooldown must not re-arm")
	require.GreaterOrEqual(t, stats.SuppressedTicks, uint64(1))
	t.Logf("default interval wall-clock: next tick after %s saw new flows, did not sweep; attempts=1 suppressedTicks=%d lowYieldStreak=%d",
		secondElapsed.Round(time.Millisecond), stats.SuppressedTicks, stats.LowYieldStreak)
}

// Real DNS transport class: a started Box owns a real UDP DNS transport and a real serial pool.
// With caching disabled on each lookup, two lookups before the automatic pass come from the SAME
// UDP source port (the pooled idle connection is reused). A new inbound flow then triggers the
// automatic walk; its L2 owner enumeration calls the transport's real CloseIdleConnections, the
// old UDP socket is closed, and the next lookup must come from a different source port (a fresh
// dial). This observes the real socket release, not a fake counter.
func TestRealBoxAutomaticIdleMaintenanceReachesRealDNSTransportPool(t *testing.T) {
	packetConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	dnsPort := packetConn.LocalAddr().(*net.UDPAddr).Port
	var aQueries atomic.Int32
	var lastSourcePort atomic.Int32
	serveMux := dns.NewServeMux()
	serveMux.HandleFunc(".", func(writer dns.ResponseWriter, request *dns.Msg) {
		response := new(dns.Msg)
		response.SetReply(request)
		if len(request.Question) == 1 && request.Question[0].Qtype == dns.TypeA {
			aQueries.Add(1)
			if remote, isUDP := writer.RemoteAddr().(*net.UDPAddr); isUDP {
				lastSourcePort.Store(int32(remote.Port))
			}
			record, recordErr := dns.NewRR("transport-pool.test. 60 IN A 127.0.0.1")
			if recordErr == nil {
				response.Answer = append(response.Answer, record)
			}
		}
		_ = writer.WriteMsg(response)
	})
	dnsServer := &dns.Server{PacketConn: packetConn, Handler: serveMux}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })

	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [{"type":"direct","tag":"direct"}],
  "route": {"final":"direct"},
  "dns": {
    "servers": [{"type":"udp","tag":"local","server":"127.0.0.1","server_port":%d}],
    "final": "local"
  }
}`, socksPort, dnsPort)
	ctx, options := decodeBoxOptions(t, config)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())

	snapshot := serviceReporter(t, ctx).ResidencySnapshot()
	require.GreaterOrEqual(t, snapshot.DNSTransports.Reachable, 1,
		"the real UDP DNS transport must be enumerated by the shared owner walk")
	require.Equal(t, snapshot.DNSTransports.Reachable, snapshot.DNSTransports.Releasable,
		"the real UDP DNS transport implements the releaser capability the walk asserts")

	router, isRouter := instance.Router().(*route.Router)
	require.True(t, isRouter)
	lookupAndPort := func() int {
		before := aQueries.Load()
		addresses, lookupErr := router.LookupDomain(context.Background(), "transport-pool.test",
			adapter.DNSQueryOptions{DisableCache: true, LookupStrategy: C.DomainStrategyIPv4Only})
		require.NoError(t, lookupErr)
		require.NotEmpty(t, addresses)
		require.Equal(t, before+1, aQueries.Load(), "each uncached lookup must reach the local DNS server once")
		return int(lastSourcePort.Load())
	}
	firstPort := lookupAndPort()
	require.NotZero(t, firstPort)
	secondPort := lookupAndPort()
	require.Equal(t, firstPort, secondPort,
		"before any idle pass the real DNS transport serial pool must reuse its pooled UDP socket")

	active := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	idleEchoRoundTrip(t, active, "dns-transport-sibling-before")
	idleWaitForCompletedAttempts(t, instance, 1)
	var thirdPort int
	require.Eventually(t, func() bool {
		thirdPort = lookupAndPort()
		return thirdPort != firstPort
	}, 5*time.Second, 20*time.Millisecond,
		"the automatic walk must actually close the idle DNS transport socket; a lookup after the pass must dial a new source port")
	require.NotZero(t, thirdPort)
	idleEchoRoundTrip(t, active, "dns-transport-sibling-after")
}

// Real HTTP client manager class, through its actual production consumer: a remote provider
// downloads its subscription through the Box's shared default HTTP transport. The test observes
// the real TCP connection at the local httptest server (ConnState): after the initial fetch the
// keep-alive connection is idle; while there is no flow evidence the automatic trigger leaves it
// idle; a real inbound flow triggers the walk, whose owner enumeration calls the HTTP client
// manager's CloseIdleConnections and the server sees that connection close; a manual provider
// update then opens a NEW connection (real reconnect) and fetches again.
// Real HTTP client manager pool, through the API every shared consumer uses: DefaultTransport().
// (Provider and rule-set fetches close their own shared-ref idle connections at the end of each
// update, so they do not leave an idle connection for the walk to close. This test therefore drives
// the manager's actual shared transport with an http.Client and observes the real TCP socket at the
// local httptest server through ConnState.)
func TestRealBoxAutomaticIdleMaintenanceReachesRealHTTPClientPool(t *testing.T) {
	var requests, newConns, idleConns, closedConns atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		_, _ = writer.Write([]byte("ok"))
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			newConns.Add(1)
		case http.StateIdle:
			idleConns.Add(1)
		case http.StateClosed:
			closedConns.Add(1)
		}
	}
	server.Start()
	t.Cleanup(server.Close)

	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [{"type":"direct","tag":"direct"}],
  "route": {"final":"direct"}
}`, socksPort)
	ctx, options := decodeBoxOptions(t, config)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())

	httpClientManager := service.FromContext[adapter.HTTPClientManager](ctx)
	require.NotNil(t, httpClientManager)
	httpTransport := httpClientManager.DefaultTransport()
	require.NotNil(t, httpTransport, "the real Box must construct its shared default HTTP transport")
	client := &http.Client{Transport: httpTransport, Timeout: 5 * time.Second}
	doRequest := func() {
		response, requestErr := client.Get(server.URL)
		require.NoError(t, requestErr)
		_, _ = io.Copy(io.Discard, response.Body)
		require.NoError(t, response.Body.Close())
	}
	doRequest()
	require.Eventually(t, func() bool {
		return requests.Load() >= 1 && idleConns.Load() >= 1
	}, 10*time.Second, 5*time.Millisecond,
		"the real shared HTTP transport must fetch and leave its keep-alive connection idle")

	snapshot := serviceReporter(t, ctx).ResidencySnapshot()
	require.GreaterOrEqual(t, snapshot.HTTPClients.Reachable, 1)
	require.GreaterOrEqual(t, snapshot.HTTPClients.Releasable, 1,
		"the real HTTP client manager must expose the idle-releaser capability the walk asserts")

	requestsBefore := requests.Load()
	newConnsBefore := newConns.Load()
	closedBefore := closedConns.Load()
	// No flow evidence: the idle connection must stay (the automatic trigger does not walk).
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, closedBefore, closedConns.Load(),
		"without flow evidence the keep-alive connection must remain idle rather than being closed")
	require.Equal(t, newConnsBefore, newConns.Load())

	active := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	idleEchoRoundTrip(t, active, "http-pool-sibling-before")
	idleWaitForCompletedAttempts(t, instance, 1)
	require.Eventually(t, func() bool {
		return closedConns.Load() > closedBefore
	}, 5*time.Second, 5*time.Millisecond,
		"the automatic walk must reach the real HTTP client manager and close its idle keep-alive connection")
	require.Equal(t, requestsBefore, requests.Load(),
		"closing the idle HTTP connection must not itself issue a new request")

	// A real consumer demand on the same shared transport must reconnect once and fetch again.
	doRequest()
	require.Eventually(t, func() bool {
		return requests.Load() > requestsBefore && newConns.Load() > newConnsBefore
	}, 5*time.Second, 5*time.Millisecond,
		"after the idle connection was closed the shared transport must open a new connection and fetch again")
	idleEchoRoundTrip(t, active, "http-pool-sibling-after")
}

// Independent boundary, real Box / real outbound.Manager: an explicit sweep is parked inside its
// pressure read (the sweep is already in flight). A new inbound flow then drives the automatic
// attempt. Its TrimIdlePools runs BeginIdleWalk/EndIdleWalk and sends the completed-walk boundary
// request after EndIdleWalk; because a sweep is in flight, that independent request must set the
// coalesced rerun rather than be swallowed by the open batch. Releasing the parked sweep must
// therefore produce one follow-up sweep that sees the now-eligible idle expansion and evicts it.
func TestRealBoxAutomaticIdleMaintenanceBoundaryDuringInFlightSweepReruns(t *testing.T) {
	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	closedPort := int(freeTCPPorts(t, 1)[0])
	instance := newIdleMaintenanceTestBox(t, socksPort, idleLazyTrojanConfig("boundary-lazy", closedPort))
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())
	require.True(t, instance.IdleMaintenanceStats().Installed)
	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)
	lazy := idleExpandLazy(t, manager, "boundary-lazy", closedPort)
	require.Equal(t, 1, instance.DeferredExpansionCount())
	idleSetDefaultExpansionCapZero(t, manager)

	sweepEntered := make(chan struct{})
	releaseSweep := make(chan struct{})
	var pressureReads atomic.Int32
	var enterOnce sync.Once
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseSweep) }) }
	t.Cleanup(release)
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		if pressureReads.Add(1) == 1 {
			enterOnce.Do(func() { close(sweepEntered) })
			<-releaseSweep
		}
		return resourceguard.LevelNormal
	})
	// Start an independent explicit sweep and park it in its first pressure read.
	manager.RequestDeferredReclaim(context.Background(), outbound.ReclaimCauseExplicit)
	select {
	case <-sweepEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the parked explicit sweep never started")
	}

	skippedBefore := instance.IdleMaintenanceStats().SkippedNoEvidence
	active := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	idleEchoRoundTrip(t, active, "boundary-sibling-before")
	idleWaitForCompletedAttempts(t, instance, 1)
	// CompletedAttempts already proves TrimIdlePools returned and its completed-walk boundary
	// request was delivered. This extra wait only confirms an evidence-free timer tick ran while
	// the explicit sweep stayed parked.
	require.EqualValues(t, 1, pressureReads.Load(), "the parked sweep is still the only sweep so far")
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().SkippedNoEvidence > skippedBefore
	}, 5*time.Second, 2*time.Millisecond,
		"an evidence-free tick did not run after the completed automatic attempt while the explicit sweep was parked")

	release()
	require.Eventually(t, func() bool {
		return pressureReads.Load() >= 2
	}, 5*time.Second, 2*time.Millisecond,
		"the completed-walk boundary request during the in-flight sweep was swallowed instead of scheduling a rerun")
	require.Eventually(t, func() bool {
		return instance.DeferredExpansionCount() == 0 &&
			lazy.ExpansionObservation().State == outbound.LazyStateNeverBuilt
	}, 5*time.Second, 2*time.Millisecond,
		"the rerun/coordinated sweep must actually retire the idle expansion")
	require.Eventually(t, func() bool {
		return instance.IdleMaintenanceStats().DeferredEvictionsSeen >= 1
	}, 5*time.Second, 2*time.Millisecond)
	idleEchoRoundTrip(t, active, "boundary-sibling-after")
}
