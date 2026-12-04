//go:build go1.24

package tls

// Contract tests for the dynamic ECH config cache.
//
// The cache exists so that one TLS dial does not cost one HTTPS-RR lookup. The
// product clones a client TLS config per dial (common/httpclient helpers.go
// dialTLS, transport/v2raygrpc tls_credentials.go), so the contract is stated on
// a clone:
//
//   - a clone of a config that already resolved its list must not ask DNS again
//     (DC-01 in 证据-P1: the clone used to drop lastTTL and query twice);
//   - a clone aimed at another name must ask for THAT name and must not reuse the
//     first name's answer (the cache is keyed by query name, not by config
//     instance);
//   - the answer must expire with the HTTPS RR's TTL and be asked again;
//   - concurrent per-dial clones for one name must share one lookup.
//
// The tests use a connection that fails every read. The ECH lookup happens before
// the ClientHello and the handshake then fails on its first read, which is all the
// cache needs to be exercised; no TLS peer is involved.

import (
	"bytes"
	"context"
	"encoding/pem"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

// echTestRouter answers one HTTPS RR per query name and counts lookups per name.
// The embedded nil router satisfies the methods the code under test never calls.
type echTestRouter struct {
	adapter.DNSRouter

	access sync.Mutex
	lists  map[string][]byte
	ttl    uint32
	delay  time.Duration
	calls  map[string]int
	total  atomic.Int32
}

func newECHTestRouter(lists map[string][]byte, ttl uint32) *echTestRouter {
	router := &echTestRouter{
		lists: make(map[string][]byte, len(lists)),
		ttl:   ttl,
		calls: make(map[string]int),
	}
	for name, list := range lists {
		router.lists[mDNS.Fqdn(name)] = list
	}
	return router
}

func (r *echTestRouter) Exchange(ctx context.Context, message *mDNS.Msg, options adapter.DNSQueryOptions) (*mDNS.Msg, error) {
	r.total.Add(1)
	name := message.Question[0].Name
	r.access.Lock()
	r.calls[name]++
	list, loaded := r.lists[name]
	delay := r.delay
	r.access.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	response := &mDNS.Msg{MsgHdr: mDNS.MsgHdr{Response: true, Rcode: mDNS.RcodeSuccess}}
	if !loaded {
		return response, nil
	}
	response.Answer = []mDNS.RR{&mDNS.HTTPS{
		SVCB: mDNS.SVCB{
			Hdr: mDNS.RR_Header{
				Name:   name,
				Rrtype: mDNS.TypeHTTPS,
				Class:  mDNS.ClassINET,
				Ttl:    r.ttl,
			},
			Priority: 1,
			Target:   ".",
			Value:    []mDNS.SVCBKeyValue{&mDNS.SVCBECHConfig{ECH: list}},
		},
	}}
	return response, nil
}

func (r *echTestRouter) callCount(name string) int {
	r.access.Lock()
	defer r.access.Unlock()
	return r.calls[mDNS.Fqdn(name)]
}

func (r *echTestRouter) setDelay(delay time.Duration) {
	r.access.Lock()
	defer r.access.Unlock()
	r.delay = delay
}

type echTestAddr struct{}

func (echTestAddr) Network() string { return "tcp" }
func (echTestAddr) String() string  { return "127.0.0.1:1" }

// echTestConn fails every read, so a handshake stops right after the ECH lookup
// and the ClientHello write. The lookup is what these tests measure.
type echTestConn struct{}

func (echTestConn) Read([]byte) (int, error)         { return 0, net.ErrClosed }
func (echTestConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (echTestConn) Close() error                     { return nil }
func (echTestConn) LocalAddr() net.Addr              { return echTestAddr{} }
func (echTestConn) RemoteAddr() net.Addr             { return echTestAddr{} }
func (echTestConn) SetDeadline(time.Time) error      { return nil }
func (echTestConn) SetReadDeadline(time.Time) error  { return nil }
func (echTestConn) SetWriteDeadline(time.Time) error { return nil }

func newECHTestList(t *testing.T, publicName string) []byte {
	t.Helper()
	configPEM, _, err := ECHKeygenDefault(publicName)
	if err != nil {
		t.Fatalf("ECHKeygenDefault: %v", err)
	}
	block, _ := pem.Decode([]byte(configPEM))
	if block == nil || block.Type != "ECH CONFIGS" {
		t.Fatalf("generated ECH config is not an ECH CONFIGS PEM")
	}
	return block.Bytes
}

func newECHTestConfig(t *testing.T, router *echTestRouter, serverName string, echOptions *option.OutboundECHOptions) *ECHClientConfig {
	t.Helper()
	ctx := service.ContextWith(context.Background(), adapter.DNSRouter(router))
	config, err := NewSTDClient(ctx, logger.NOP(), serverName, option.OutboundTLSOptions{
		Enabled: true,
		ECH:     echOptions,
	})
	if err != nil {
		t.Fatalf("NewSTDClient: %v", err)
	}
	ech, isECH := config.(*ECHClientConfig)
	if !isECH {
		t.Fatalf("expected *ECHClientConfig for dynamic ECH, got %T", config)
	}
	return ech
}

// echTestHandshake runs one handshake attempt whose only observable effect is the
// ECH lookup. The connection is dead, so the error is expected.
func echTestHandshake(config *ECHClientConfig) {
	_, _ = config.ClientHandshake(context.Background(), echTestConn{})
}

func TestECHConfigCacheCloneReusesTTL(t *testing.T) {
	list := newECHTestList(t, "public.example")
	router := newECHTestRouter(map[string][]byte{"ech.example.com": list}, 300)
	config := newECHTestConfig(t, router, "ech.example.com", &option.OutboundECHOptions{Enabled: true})

	echTestHandshake(config)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("first handshake: got %d HTTPS-RR lookups, want 1", got)
	}
	echTestHandshake(config)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("second handshake on the same config: got %d HTTPS-RR lookups, want 1 (TTL cache not used)", got)
	}
	cloned, isECH := config.Clone().(*ECHClientConfig)
	if !isECH {
		t.Fatalf("Clone returned %T, want *ECHClientConfig", config.Clone())
	}
	echTestHandshake(cloned)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("handshake on a CLONE: got %d HTTPS-RR lookups, want 1; the clone dropped the TTL", got)
	}
	if cloned.lastTTL != config.lastTTL {
		t.Fatalf("Clone dropped lastTTL: original %s, clone %s", config.lastTTL, cloned.lastTTL)
	}
}

func TestECHConfigCacheKeyedByQueryName(t *testing.T) {
	listA := newECHTestList(t, "public-a.example")
	listB := newECHTestList(t, "public-b.example")
	router := newECHTestRouter(map[string][]byte{
		"a.example": listA,
		"b.example": listB,
	}, 300)
	base := newECHTestConfig(t, router, "a.example", &option.OutboundECHOptions{Enabled: true})
	echTestHandshake(base)
	if got := router.callCount("a.example"); got != 1 {
		t.Fatalf("a.example first handshake: got %d HTTPS-RR lookups, want 1", got)
	}

	// A per-dial clone is retargeted at another destination, exactly as
	// common/httpclient dialTLS does. It must resolve b.example, not reuse a.example.
	aimedAtB, isECH := base.Clone().(*ECHClientConfig)
	if !isECH {
		t.Fatalf("Clone returned %T, want *ECHClientConfig", base.Clone())
	}
	aimedAtB.SetServerName("b.example")
	echTestHandshake(aimedAtB)
	if got := router.callCount("b.example"); got != 1 {
		t.Fatalf("clone aimed at b.example: got %d b.example HTTPS-RR lookups, want 1", got)
	}
	if !bytes.Equal(aimedAtB.ECHConfigList(), listB) {
		t.Fatalf("clone aimed at b.example kept the a.example ECH config list")
	}

	// Both names are cached now. Another per-dial clone for either name must not
	// ask DNS again; only the first lookup per name is a cache miss.
	anotherB, _ := base.Clone().(*ECHClientConfig)
	anotherB.SetServerName("b.example")
	echTestHandshake(anotherB)
	if got := router.callCount("b.example"); got != 1 {
		t.Fatalf("second clone aimed at b.example: got %d HTTPS-RR lookups, want 1", got)
	}
	anotherA, _ := base.Clone().(*ECHClientConfig)
	echTestHandshake(anotherA)
	if got := router.callCount("a.example"); got != 1 {
		t.Fatalf("clone aimed at a.example after b.example was cached: got %d a.example lookups, want 1", got)
	}
}

func TestECHConfigCacheKeyedByQueryServerName(t *testing.T) {
	list := newECHTestList(t, "public.example")
	router := newECHTestRouter(map[string][]byte{"ech-config.example": list}, 300)
	config := newECHTestConfig(t, router, "edge.example", &option.OutboundECHOptions{
		Enabled:         true,
		QueryServerName: "ech-config.example",
	})
	echTestHandshake(config)
	if got := router.callCount("ech-config.example"); got != 1 {
		t.Fatalf("query_server_name lookup: got %d, want 1", got)
	}
	// query_server_name pins the query name: retargeting the clone at another SNI
	// must still be served from the same cache entry.
	cloned, _ := config.Clone().(*ECHClientConfig)
	cloned.SetServerName("other.example")
	echTestHandshake(cloned)
	if got := router.callCount("ech-config.example"); got != 1 {
		t.Fatalf("clone with query_server_name: got %d lookups, want 1", got)
	}
}

func TestECHConfigCacheRefreshesAfterTTL(t *testing.T) {
	list := newECHTestList(t, "public.example")
	router := newECHTestRouter(map[string][]byte{"ech.example.com": list}, 1)
	config := newECHTestConfig(t, router, "ech.example.com", &option.OutboundECHOptions{Enabled: true})
	echTestHandshake(config)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("first handshake: got %d HTTPS-RR lookups, want 1", got)
	}
	// Inside the TTL the shared entry serves a per-dial clone.
	insideTTL, _ := config.Clone().(*ECHClientConfig)
	echTestHandshake(insideTTL)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("clone inside the TTL: got %d HTTPS-RR lookups, want 1", got)
	}
	time.Sleep(1100 * time.Millisecond)
	afterTTL, _ := config.Clone().(*ECHClientConfig)
	echTestHandshake(afterTTL)
	if got := router.callCount("ech.example.com"); got != 2 {
		t.Fatalf("clone after the HTTPS RR TTL expired: got %d HTTPS-RR lookups, want 2 (the entry must expire)", got)
	}
	again, _ := config.Clone().(*ECHClientConfig)
	echTestHandshake(again)
	if got := router.callCount("ech.example.com"); got != 2 {
		t.Fatalf("clone after the refresh: got %d HTTPS-RR lookups, want 2", got)
	}
}

func TestECHConfigCacheConcurrentClonesShareOneLookup(t *testing.T) {
	list := newECHTestList(t, "public.example")
	router := newECHTestRouter(map[string][]byte{"ech.example.com": list}, 300)
	router.setDelay(20 * time.Millisecond)
	config := newECHTestConfig(t, router, "ech.example.com", &option.OutboundECHOptions{Enabled: true})

	const workers = 8
	var waitGroup sync.WaitGroup
	start := make(chan struct{})
	for range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			cloned, _ := config.Clone().(*ECHClientConfig)
			echTestHandshake(cloned)
		}()
	}
	close(start)
	waitGroup.Wait()
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("%d concurrent per-dial clones performed %d HTTPS-RR lookups, want 1", workers, got)
	}
}

// TestECHRetryConfigListReachesLaterClones pins the interaction between the ECH
// retry seam and the cache. When the peer rejects the config list and carries a
// replacement (crypto/tls.ECHRejectionError.RetryConfigList), the dialer installs
// it through ECHCapableConfig.SetECHConfigList. That list must become the cached
// answer: the next per-dial clone must not resurrect the list the server just
// rejected by re-reading the still-fresh DNS answer.
func TestECHRetryConfigListReachesLaterClones(t *testing.T) {
	listA := newECHTestList(t, "public-a.example")
	listB := newECHTestList(t, "public-b.example")
	router := newECHTestRouter(map[string][]byte{"ech.example.com": listA}, 300)
	config := newECHTestConfig(t, router, "ech.example.com", &option.OutboundECHOptions{Enabled: true})
	echTestHandshake(config)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("first handshake: got %d HTTPS-RR lookups, want 1", got)
	}

	// This is what common/tls client.go does on an ECH rejection.
	config.SetECHConfigList(listB)

	cloned, _ := config.Clone().(*ECHClientConfig)
	echTestHandshake(cloned)
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("clone after an ECH retry re-read DNS: got %d HTTPS-RR lookups, want 1", got)
	}
	if !bytes.Equal(cloned.ECHConfigList(), listB) {
		t.Fatalf("clone after an ECH retry used the config list the server rejected")
	}
}
