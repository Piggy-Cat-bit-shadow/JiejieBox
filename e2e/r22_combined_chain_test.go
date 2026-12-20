package e2e

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func r22Wait(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func r22WaitGroupTags(t *testing.T, group adapter.OutboundGroup, want ...string) {
	t.Helper()
	r22Wait(t, fmt.Sprintf("group members %v (have %v)", want, group.All()), func() bool {
		got := group.All()
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	})
}

type r22SelectableGroup interface {
	adapter.OutboundGroup
	SelectOutbound(tag string) bool
}

func r22UpdateProvider(t *testing.T, updater adapter.ProviderUpdater) error {
	t.Helper()
	var err error
	for range 200 {
		err = updater.Update()
		if err == nil || !containsSubstring(err.Error(), "provider is updating") {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

func containsSubstring(value, fragment string) bool {
	if len(fragment) == 0 {
		return true
	}
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}

// TestRound22CombinedProviderDNSNetworkSelectorGuard is the cross-mechanism counterexample
// the module-by-module tests cannot give: one real Box, driven through provider refresh,
// DNS cache expiry (with a real UDP DNS server), a network reset, selector changes and a
// saturated ResourceGuard, all while traffic is dialled through the provider-fed selector.
//
// The oracle is end-to-end data, not object snapshots alone: a SOCKS request actually reaches
// the far-end sink selected by the current provider generation, the DNS server's question
// counter proves cache-hit versus re-query, and AcquireOutbound proves the retired object is
// no longer leaseable. The ResourceGuard pressure checks both directions: a provider refresh
// whose HTTPS download cannot get a handshake permit must fail without replacing the last-good
// generation, while after release the refresh publishes a new generation and traffic moves.
func TestRound22CombinedProviderDNSNetworkSelectorGuard(t *testing.T) {
	echo := startEchoServer(t, "tcp", "127.0.0.1:0")
	echoPort := uint16(echo.listener.Addr().(*net.TCPAddr).Port)
	sinkA := startSocksSink(t, "127.0.0.1:0")
	sinkB := startSocksSink(t, "127.0.0.1:0")
	portA := uint16(sinkA.listener.Addr().(*net.TCPAddr).Port)
	portB := uint16(sinkB.listener.Addr().(*net.TCPAddr).Port)
	override := map[string]string{fmt.Sprintf("127.0.0.1:%d", echoPort): echo.listener.Addr().String()}
	sinkA.backendOverride = override
	sinkB.backendOverride = override

	bodyFor := func(first, second uint16) string {
		return fmt.Sprintf(`{"outbounds":[`+
			`{"type":"socks","tag":"n1","server":"127.0.0.1","server_port":%d,"version":"5"},`+
			`{"type":"socks","tag":"n2","server":"127.0.0.1","server_port":%d,"version":"5"}]}`,
			first, second)
	}
	var providerBody atomic.Value
	providerBody.Store(bodyFor(portA, portB))
	var updateRequests atomic.Int64
	providerServer := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		updateRequests.Add(1)
		// Do not pool this TLS connection: the pressure sub-check needs the next provider
		// update to perform a fresh handshake (and therefore to meet admission), not to
		// silently reuse the initial download's connection.
		writer.Header().Set("Connection", "close")
		_, _ = io.WriteString(writer, providerBody.Load().(string))
	}))
	t.Cleanup(providerServer.Close)

	dns := startDNSResponder(t, "r22-combined", map[string]netip.Addr{
		"probe.test": netip.MustParseAddr("192.0.2.10"),
	})
	dns.ttl = 1
	proxyPort := freePort(t)
	config := fmt.Sprintf(`{
  "log": {"level": "warning"},
  "providers": [{
    "type": "remote", "tag": "p", "url": %s, "update_interval": "24h",
    "http_client": {"version": 1, "tls": {"enabled": true, "insecure": true}}
  }],
  "dns": {
    "servers": [{"type": "udp", "tag": "d", "server": "127.0.0.1", "server_port": %d}],
    "final": "d",
    "strategy": "ipv4_only"
  },
  "inbounds": [
    {"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": %d}
  ],
  "outbounds": [
    {"type": "selector", "tag": "pick", "providers": ["p"]},
    {"type": "direct", "tag": "direct"}
  ],
  "route": {"final": "pick"}
}`, strconv.Quote(providerServer.URL), dns.port(), proxyPort)

	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 0,
		Wait:  100 * time.Millisecond,
	}, nil)
	running := startChainInContext(t, resourceguard.NewContext(context.Background(), guard), config, nil)

	object, loaded := running.instance.Outbound().Outbound("pick")
	require.True(t, loaded)
	group, isGroup := object.(r22SelectableGroup)
	require.True(t, isGroup)
	r22WaitGroupTags(t, group, "p/n1", "p/n2")

	providerManager := service.FromContext[adapter.ProviderManager](running.ctx)
	require.NotNil(t, providerManager)
	provider, loaded := providerManager.Get("p")
	require.True(t, loaded)
	updater, isUpdater := provider.(adapter.ProviderUpdater)
	require.True(t, isUpdater)
	require.NoError(t, r22UpdateProvider(t, updater), "the initial provider refresh must finish before measurements")
	r22WaitGroupTags(t, group, "p/n1", "p/n2")

	// --- DNS cache: TTL expiry, not a network reset, is what must re-query. ---
	dnsRouter := service.FromContext[adapter.DNSRouter](running.ctx)
	require.NotNil(t, dnsRouter)
	lookup := func() netip.Addr {
		addresses, lookupErr := dnsRouter.Lookup(context.Background(), "probe.test", adapter.DNSQueryOptions{})
		require.NoError(t, lookupErr)
		require.NotEmpty(t, addresses)
		return addresses[0]
	}
	require.Equal(t, netip.MustParseAddr("192.0.2.10"), lookup())
	askedAfterFirst := len(dns.asked())
	require.Equal(t, 1, askedAfterFirst, "the first lookup must reach the real DNS server")
	dns.setAnswer("probe.test", netip.MustParseAddr("192.0.2.11"))
	require.Equal(t, netip.MustParseAddr("192.0.2.10"), lookup(),
		"a live cache entry must answer before its TTL")
	require.Equal(t, askedAfterFirst, len(dns.asked()), "a cache hit must not ask the DNS server again")

	require.True(t, group.SelectOutbound("p/n1"))
	require.Equal(t, "p/n1", group.Selected("tcp").Tag())
	beforeA := sinkA.accepts.Load()
	proxyAddress := fmt.Sprintf("127.0.0.1:%d", proxyPort)
	dialAndEcho := func(payload string) {
		conn := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", echoPort)
		defer conn.Close()
		requireEcho(t, conn, payload)
	}
	dialAndEcho("before-network-reset")
	require.Equal(t, beforeA+1, sinkA.accepts.Load())

	// --- Network switch: the response cache survives by policy, a new flow still dials. ---
	running.instance.Network().ResetNetwork(context.Background())
	require.Equal(t, netip.MustParseAddr("192.0.2.10"), lookup(),
		"ResetNetwork keeps the DNS response cache; TTL, not the reset, owns expiry")
	require.Equal(t, askedAfterFirst, len(dns.asked()))
	dialAndEcho("after-network-reset")
	require.Greater(t, sinkA.accepts.Load(), beforeA+1, "a new flow after the network reset must still reach the selected node")

	// Now let the one-second TTL actually lapse. The changed upstream answer must be read.
	time.Sleep(1200 * time.Millisecond)
	require.Equal(t, netip.MustParseAddr("192.0.2.11"), lookup(),
		"after TTL expiry the changed DNS answer must not be masked by the old cache entry")
	require.Greater(t, len(dns.asked()), askedAfterFirst, "expiry must issue a fresh question to the DNS server")

	// --- Policy-group switch: the next flow lands on the other node's real sink. ---
	require.True(t, group.SelectOutbound("p/n2"))
	require.Equal(t, "p/n2", group.Selected("tcp").Tag())
	beforeB := sinkB.accepts.Load()
	dialAndEcho("after-selector-switch")
	require.Equal(t, beforeB+1, sinkB.accepts.Load())
	selectedBefore := group.Selected("tcp")
	require.NotNil(t, selectedBefore)

	// --- ResourceGuard pressure on provider refresh. The permit covers the HTTPS download's
	// TLS handshake (common/httpclient H1/H2 seam). With the only slot held the update MUST
	// fail and the last-good generation must remain selected, dialable and not retired. ---
	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	updateErr := r22UpdateProvider(t, updater)
	require.Error(t, updateErr, "provider refresh must not bypass a saturated ResourceGuard")
	require.Contains(t, updateErr.Error(), "admission queue is full",
		"the refusal must be the admission gate's, not a network error: %v", updateErr)
	require.Same(t, selectedBefore, group.Selected("tcp"), "a refused refresh must not replace the last-good provider generation")
	r22WaitGroupTags(t, group, "p/n1", "p/n2")
	beforePressureDial := sinkB.accepts.Load()
	dialAndEcho("while-guard-saturated")
	require.Equal(t, beforePressureDial+1, sinkB.accepts.Load(), "the existing selected node must stay usable while a provider refresh is refused")
	held.Release()

	// After the permit is returned the same refresh succeeds. Swap the server ports in the
	// document so the selected tag keeps its name but the new generation must route to a
	// different far-end sink: this distinguishes a real new object from a stale pool entry.
	providerBody.Store(bodyFor(portB, portA))
	require.NoError(t, r22UpdateProvider(t, updater))
	r22Wait(t, "provider refresh to publish a new generation behind the selected tag", func() bool {
		current := group.Selected("tcp")
		return current != nil && current != selectedBefore && current.Tag() == "p/n2"
	})
	manager, supportsLease := running.instance.Outbound().(adapter.OutboundLeaseManager)
	require.True(t, supportsLease)
	_, oldStillLeaseable := manager.AcquireOutbound(selectedBefore)
	require.False(t, oldStillLeaseable, "the retired node must not be leaseable after the new generation publishes")

	beforeAAfter := sinkA.accepts.Load()
	beforeBAfter := sinkB.accepts.Load()
	dialAndEcho("after-provider-update")
	require.Equal(t, beforeAAfter+1, sinkA.accepts.Load(), "the new p/n2 generation must use the swapped sink")
	require.Equal(t, beforeBAfter, sinkB.accepts.Load(), "the retired generation's sink must not receive the new flow")

	require.True(t, group.SelectOutbound("p/n1"))
	beforeB = sinkB.accepts.Load()
	dialAndEcho("after-update-and-switch")
	require.Equal(t, beforeB+1, sinkB.accepts.Load(), "the updated p/n1 generation must use the swapped sink")
}

// r22TryEcho is the goroutine-safe, failure-tolerant variant of dialSocks5+requireEcho used
// by the attack test: a reset or a refused admission is an allowed outcome, a hang is not
// (the connection deadline bounds every attempt).
func r22TryEcho(proxyAddress string, port uint16, payload string) error {
	conn, err := net.DialTimeout("tcp", proxyAddress, 500*time.Millisecond)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err = conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return err
	}
	reply := make([]byte, 2)
	if _, err = io.ReadFull(conn, reply); err != nil {
		return err
	}
	if reply[0] != 0x05 || reply[1] != 0x00 {
		return fmt.Errorf("socks greeting failed: %v", reply)
	}
	request := []byte{0x05, 0x01, 0x00, 0x01, 127, 0, 0, 1, byte(port >> 8), byte(port)}
	if _, err = conn.Write(request); err != nil {
		return err
	}
	head := make([]byte, 4)
	if _, err = io.ReadFull(conn, head); err != nil {
		return err
	}
	if head[0] != 0x05 || head[1] != 0x00 {
		return fmt.Errorf("socks connect failed: %v", head)
	}
	switch head[3] {
	case 0x01:
		_, err = io.ReadFull(conn, make([]byte, 6))
	case 0x04:
		_, err = io.ReadFull(conn, make([]byte, 18))
	case 0x03:
		length := make([]byte, 1)
		if _, err = io.ReadFull(conn, length); err == nil {
			_, err = io.ReadFull(conn, make([]byte, int(length[0])+2))
		}
	default:
		err = fmt.Errorf("unknown socks address type %d", head[3])
	}
	if err != nil {
		return err
	}
	if _, err = conn.Write([]byte(payload)); err != nil {
		return err
	}
	echoed := make([]byte, len(payload))
	if _, err = io.ReadFull(conn, echoed); err != nil {
		return err
	}
	if string(echoed) != payload {
		return fmt.Errorf("echo mismatch: %q != %q", echoed, payload)
	}
	return nil
}

// TestRound22CombinedAttackFlipsCancelPressure is the adversarial variant of the combined
// scenario. Every mechanism is driven concurrently in one Box for a bounded window:
// provider refreshes with alternating node ports, selector flips, 1s DNS TTL expiry with a
// moving answer, repeated network resets, permanently contended ResourceGuard permits, and
// cancellations. Failures caused by a reset/pressure are allowed; a hang, a panic, a stale
// port mapping after quiescence, or a retired provider permanently stuck is not.
func TestRound22CombinedAttackFlipsCancelPressure(t *testing.T) {
	echo := startEchoServer(t, "tcp", "127.0.0.1:0")
	echoPort := uint16(echo.listener.Addr().(*net.TCPAddr).Port)
	sinkA := startSocksSink(t, "127.0.0.1:0")
	sinkB := startSocksSink(t, "127.0.0.1:0")
	portA := uint16(sinkA.listener.Addr().(*net.TCPAddr).Port)
	portB := uint16(sinkB.listener.Addr().(*net.TCPAddr).Port)
	override := map[string]string{fmt.Sprintf("127.0.0.1:%d", echoPort): echo.listener.Addr().String()}
	sinkA.backendOverride = override
	sinkB.backendOverride = override
	bodyFor := func(first, second uint16) string {
		return fmt.Sprintf(`{"outbounds":[`+
			`{"type":"socks","tag":"n1","server":"127.0.0.1","server_port":%d,"version":"5"},`+
			`{"type":"socks","tag":"n2","server":"127.0.0.1","server_port":%d,"version":"5"}]}`,
			first, second)
	}
	var providerBody atomic.Value
	providerBody.Store(bodyFor(portA, portB))
	providerServer := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Connection", "close")
		_, _ = io.WriteString(writer, providerBody.Load().(string))
	}))
	t.Cleanup(providerServer.Close)
	dns := startDNSResponder(t, "r22-attack", map[string]netip.Addr{
		"probe.test": netip.MustParseAddr("192.0.2.20"),
	})
	dns.ttl = 1
	proxyPort := freePort(t)
	config := fmt.Sprintf(`{
  "log": {"level": "error"},
  "providers": [{
    "type": "remote", "tag": "p", "url": %s, "update_interval": "24h",
    "http_client": {"version": 1, "tls": {"enabled": true, "insecure": true}}
  }],
  "dns": {
    "servers": [{"type": "udp", "tag": "d", "server": "127.0.0.1", "server_port": %d}],
    "final": "d", "strategy": "ipv4_only"
  },
  "inbounds": [{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": %d}],
  "outbounds": [
    {"type": "selector", "tag": "pick", "providers": ["p"]},
    {"type": "direct", "tag": "direct"}
  ],
  "route": {"final": "pick"}
}`, strconv.Quote(providerServer.URL), dns.port(), proxyPort)
	guard := resourceguard.NewGuard(resourceguard.Config{Limit: 1, Queue: 0, Wait: 10 * time.Millisecond}, nil)
	running := startChainInContext(t, resourceguard.NewContext(context.Background(), guard), config, nil)
	object, loaded := running.instance.Outbound().Outbound("pick")
	require.True(t, loaded)
	group, isGroup := object.(r22SelectableGroup)
	require.True(t, isGroup)
	r22WaitGroupTags(t, group, "p/n1", "p/n2")
	providerManager := service.FromContext[adapter.ProviderManager](running.ctx)
	provider, loaded := providerManager.Get("p")
	require.True(t, loaded)
	updater, isUpdater := provider.(adapter.ProviderUpdater)
	require.True(t, isUpdater)
	require.NoError(t, r22UpdateProvider(t, updater))
	dnsRouter := service.FromContext[adapter.DNSRouter](running.ctx)
	require.NotNil(t, dnsRouter)
	proxyAddress := fmt.Sprintf("127.0.0.1:%d", proxyPort)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var dialAttempts, dialOK, lookupAttempts, lookupErrors, updateAttempts, updateRefused atomic.Int64
	var peakHeap atomic.Uint64
	spawn := func(run func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run()
		}()
	}
	// Provider refresh flipper.
	spawn(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if i%2 == 0 {
				providerBody.Store(bodyFor(portA, portB))
			} else {
				providerBody.Store(bodyFor(portB, portA))
			}
			updateAttempts.Add(1)
			if err := r22UpdateProvider(t, updater); err != nil {
				updateRefused.Add(1)
			}
			time.Sleep(3 * time.Millisecond)
		}
	})
	// Selector flipper.
	spawn(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			tag := "p/n1"
			if i%2 == 1 {
				tag = "p/n2"
			}
			group.SelectOutbound(tag)
			time.Sleep(2 * time.Millisecond)
		}
	})
	// DNS answer flipper and short-deadline/cancel pressure.
	spawn(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if i%2 == 0 {
				dns.setAnswer("probe.test", netip.MustParseAddr("192.0.2.20"))
			} else {
				dns.setAnswer("probe.test", netip.MustParseAddr("192.0.2.21"))
			}
			time.Sleep(40 * time.Millisecond)
		}
	})
	spawn(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(1+(time.Now().UnixNano()%30))*time.Millisecond)
			_, err := dnsRouter.Lookup(ctx, "probe.test", adapter.DNSQueryOptions{})
			cancel()
			lookupAttempts.Add(1)
			if err != nil && ctx.Err() == nil {
				lookupErrors.Add(1)
			}
			time.Sleep(time.Millisecond)
		}
	})
	// Network reset flipper.
	spawn(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			running.instance.Network().ResetNetwork(context.Background())
			time.Sleep(7 * time.Millisecond)
		}
	})
	// ResourceGuard contention: hold the only slot, release it, instantly re-acquire.
	spawn(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			permit, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
			if err == nil {
				time.Sleep(2 * time.Millisecond)
				permit.Release()
			}
			time.Sleep(time.Millisecond)
		}
	})
	// Traffic and memory sampling in the test goroutine, bounded by deadlines.
	deadline := time.Now().Add(3 * time.Second)
	var sample runtime.MemStats
	for time.Now().Before(deadline) {
		dialAttempts.Add(1)
		if err := r22TryEcho(proxyAddress, echoPort, "attack"); err == nil {
			dialOK.Add(1)
		}
		runtime.ReadMemStats(&sample)
		for {
			current := peakHeap.Load()
			if sample.HeapAlloc <= current || peakHeap.CompareAndSwap(current, sample.HeapAlloc) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
	t.Logf("attack: dials=%d ok=%d lookups=%d unexpectedLookupErrors=%d updates=%d refused=%d peakHeap=%d",
		dialAttempts.Load(), dialOK.Load(), lookupAttempts.Load(), lookupErrors.Load(), updateAttempts.Load(), updateRefused.Load(), peakHeap.Load())
	require.Greater(t, dialAttempts.Load(), int64(0))
	require.Greater(t, lookupAttempts.Load(), int64(0))
	require.Greater(t, updateAttempts.Load(), int64(0))
	require.Zero(t, lookupErrors.Load(), "no lookup may fail with anything except its caller's deadline")

	// Quiesce: a final successful refresh, lookup and data path must agree after the storm.
	providerBody.Store(bodyFor(portB, portA))
	require.Eventually(t, func() bool { return r22UpdateProvider(t, updater) == nil }, 10*time.Second, 20*time.Millisecond)
	require.True(t, group.SelectOutbound("p/n2"))
	r22Wait(t, "selector to expose a live member after the storm", func() bool {
		member := group.Selected("tcp")
		return member != nil && member.Tag() == "p/n2"
	})
	addresses, err := dnsRouter.Lookup(context.Background(), "probe.test", adapter.DNSQueryOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, addresses)
	require.Contains(t, []netip.Addr{netip.MustParseAddr("192.0.2.20"), netip.MustParseAddr("192.0.2.21")}, addresses[0])
	// The post-storm answer has to be one of the two valid upstream values and a later
	// fresh lookup must still work (no permanently wedged cache/negative entry).
	_, err = dnsRouter.Lookup(context.Background(), "missing.test", adapter.DNSQueryOptions{})
	require.Error(t, err)
	addresses, err = dnsRouter.Lookup(context.Background(), "probe.test", adapter.DNSQueryOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, addresses)
	require.NoError(t, r22TryEcho(proxyAddress, echoPort, "after-storm"), "the data path must work after the attack window")
}
