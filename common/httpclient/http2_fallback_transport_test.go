package httpclient

import (
	"testing"
	"time"
)

// TestHTTP2FallbackMarkingExpires pins the bound on the HTTP/1.1 verdict.
//
// Without it an authority that once answered ALPN without h2 is remembered as HTTP/1.1-only for the
// life of the process: a fleet rollout, a load balancer moving this client to an HTTP/2-capable
// node, or a config fix would never be noticed. The marking is a retry cadence, not a verdict.
func TestHTTP2FallbackMarkingExpires(t *testing.T) {
	transport := &http2FallbackTransport{fallbackAuthority: make(map[string]time.Time)}
	const authority = "expiring.example:443"

	transport.markH2Fallback(authority)
	if !transport.isH2Fallback(authority) {
		t.Fatal("a fresh marking must be honoured")
	}

	// Age the marking beyond the interval: the next read must both answer "probe again" and drop it.
	transport.fallbackAccess.Lock()
	transport.fallbackAuthority[authority] = time.Now().Add(-h2FallbackRetryInterval - time.Second)
	transport.fallbackAccess.Unlock()

	if transport.isH2Fallback(authority) {
		t.Fatal("an expired marking must not keep the authority on HTTP/1.1")
	}
	transport.fallbackAccess.RLock()
	remaining := len(transport.fallbackAuthority)
	transport.fallbackAccess.RUnlock()
	if remaining != 0 {
		t.Fatalf("an expired marking must be forgotten, %d entries left", remaining)
	}

	// And the authority is usable again: a new marking behaves like the first one.
	transport.markH2Fallback(authority)
	if !transport.isH2Fallback(authority) {
		t.Fatal("re-marking after expiry must work")
	}
}

func TestHTTP2FallbackAuthorityIsolation(t *testing.T) {
	transport := &http2FallbackTransport{fallbackAuthority: make(map[string]time.Time)}

	transport.markH2Fallback("a.example:443")
	if !transport.isH2Fallback("a.example:443") {
		t.Fatal("a.example:443 should be marked")
	}
	if transport.isH2Fallback("b.example:443") {
		t.Fatal("b.example:443 must remain unmarked after marking a.example")
	}

	transport.markH2Fallback("b.example:443")
	if !transport.isH2Fallback("b.example:443") {
		t.Fatal("b.example:443 should be marked after explicit mark")
	}
	if !transport.isH2Fallback("a.example:443") {
		t.Fatal("a.example:443 mark must survive marking another authority")
	}
}

func TestHTTP2FallbackEmptyAuthorityNoOp(t *testing.T) {
	transport := &http2FallbackTransport{fallbackAuthority: make(map[string]time.Time)}

	transport.markH2Fallback("")
	if len(transport.fallbackAuthority) != 0 {
		t.Fatalf("empty authority must not be stored, got %d entries", len(transport.fallbackAuthority))
	}
	if transport.isH2Fallback("") {
		t.Fatal("isH2Fallback must be false for empty authority")
	}
}
