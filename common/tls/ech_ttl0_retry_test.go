//go:build go1.24

package tls

// Evidence for TP-P1-02 (C01①②): the peer's ECH retry config list is bound to
// the redial that follows the rejection, not to the lifetime of the DNS answer.
//
// The defect: a TTL=0 HTTPS-RR answer is never fresh, so the retry handshake
// re-read the cache, missed (TTL=0), asked DNS again and received the very list
// the peer had just rejected. The dial therefore failed after one useless retry.
//
// The contract proved here with a TTL=0 fixture and a real local ECH server:
//
//   - the retry (second) handshake uses the peer's list, no matter what DNS says;
//   - the failing dial retries exactly once;
//   - a LATER, independent dial still obeys DNS: TTL=0 means ask DNS again, so the
//     retry list must not be turned into an unbounded cache entry.

import (
	"context"
	stdTLS "crypto/tls"
	"encoding/pem"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

// setList replaces the HTTPS-RR answer served for name. The TTL stays as it is,
// so a TTL=0 fixture keeps requiring a lookup on every resolution.
func (r *echTestRouter) setList(name string, list []byte) {
	r.access.Lock()
	defer r.access.Unlock()
	r.lists[mDNS.Fqdn(name)] = append([]byte(nil), list...)
}

func TestECHDynamicHandshakeTTLZeroRetryUsesPeerList(t *testing.T) {
	// The stale answer DNS keeps returning: a real config for the same public
	// name, made with a key the server does not hold.
	staleConfigPEM, _, err := ECHKeygenDefault("public.example")
	if err != nil {
		t.Fatalf("generate stale ECH config: %v", err)
	}
	staleConfig, _ := pem.Decode([]byte(staleConfigPEM))
	if staleConfig == nil || staleConfig.Type != "ECH CONFIGS" {
		t.Fatal("generated stale ECH config is not an ECH CONFIGS PEM")
	}
	// The key the server currently holds, marked for retry so its rejection
	// carries the list it accepts.
	serverConfigPEM, serverKeyPEM, err := ECHKeygenDefault("public.example")
	if err != nil {
		t.Fatalf("generate server ECH keys: %v", err)
	}
	serverConfig, _ := pem.Decode([]byte(serverConfigPEM))
	if serverConfig == nil || serverConfig.Type != "ECH CONFIGS" {
		t.Fatal("generated server ECH config is not an ECH CONFIGS PEM")
	}
	serverECHKeys, err := parseECHKeys([]byte(serverKeyPEM))
	if err != nil {
		t.Fatalf("parse server ECH keys: %v", err)
	}
	for index := range serverECHKeys {
		serverECHKeys[index].SendAsRetry = true
	}
	serverTLSConfig := &stdTLS.Config{
		Certificates:             []stdTLS.Certificate{newSelfSignedCertificate(t)},
		EncryptedClientHelloKeys: serverECHKeys,
		MinVersion:               stdTLS.VersionTLS13,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	var accepted atomic.Int32
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			accepted.Add(1)
			go func(conn net.Conn) {
				defer conn.Close()
				_ = stdTLS.Server(conn, serverTLSConfig).Handshake()
			}(conn)
		}
	}()

	// TTL=0: the answer is a valid lookup result but is never cacheable.
	router := newECHTestRouter(map[string][]byte{"ech.example.com": staleConfig.Bytes}, 0)
	ctx := service.ContextWith(context.Background(), adapter.DNSRouter(router))
	config, err := NewSTDClient(ctx, logger.NOP(), "ech.example.com", option.OutboundTLSOptions{
		Enabled:  true,
		Insecure: true,
		ECH:      &option.OutboundECHOptions{Enabled: true},
	})
	if err != nil {
		t.Fatalf("NewSTDClient: %v", err)
	}
	echConfig, isECH := config.(*ECHClientConfig)
	if !isECH {
		t.Fatalf("expected *ECHClientConfig for dynamic ECH, got %T", config)
	}
	stdConfig, err := echConfig.STDConfig()
	if err != nil {
		t.Fatalf("STDConfig: %v", err)
	}
	// Go ignores InsecureSkipVerify for the ECH provider's outer certificate when
	// ECH is rejected; this is a loopback test server, so accept it explicitly.
	stdConfig.EncryptedClientHelloRejectionVerify = func(stdTLS.ConnectionState) error { return nil }
	destination := M.ParseSocksaddr(listener.Addr().String())
	dialer := NewDialer(N.SystemDialer, config)
	dialCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := dialer.DialTLSContext(dialCtx, destination)
	if err != nil {
		t.Fatalf("first dial: %v; the TTL=0 answer must not override the peer's retry list", err)
	}
	conn.Close()
	if got := accepted.Load(); got != 2 {
		t.Fatalf("server saw %d connections, want 2: the rejected connection and exactly one retry", got)
	}
	// THE REGRESSION: the retry must not ask DNS again. A TTL=0 answer is never
	// fresh, so before the fix this count was 2 and the retry carried the list the
	// server had already rejected.
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("first dial performed %d HTTPS-RR lookups, want 1: the retry must use the peer's list, not DNS", got)
	}

	// A later, independent dial still obeys the DNS TTL. Publish the list the
	// server accepts and dial again: TTL=0 requires a new lookup, and using its
	// answer costs one connection.
	router.setList("ech.example.com", serverConfig.Bytes)
	conn, err = dialer.DialTLSContext(dialCtx, destination)
	if err != nil {
		t.Fatalf("second dial: %v; a later dial must reread DNS under TTL=0", err)
	}
	conn.Close()
	if got := accepted.Load(); got != 3 {
		t.Fatalf("server saw %d connections after the second dial, want 3: the refreshed list needs one connection", got)
	}
	if got := router.callCount("ech.example.com"); got != 2 {
		t.Fatalf("second independent dial performed %d HTTPS-RR lookups in total, want 2: TTL=0 must be honoured", got)
	}
}
