//go:build go1.24

package tls

// End-to-end evidence for the dynamic ECH path: a real crypto/tls ECH server, a
// real HTTPS-RR answer, and the shared dialer.
//
// The scenario is the one DC-01/DC-02 could not exercise: the DNS answer the client
// holds is stale (a valid config for the same public name, but a key the server no
// longer accepts). The server rejects ECH and, because its keys are marked
// SendAsRetry, the rejection carries the config list it currently accepts. The
// dialer must install that list and complete the handshake on a fresh connection,
// and the replacement must become the cached answer so the next dial is clean.

import (
	"bytes"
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
)

func TestECHDynamicHandshakeRetriesRejectedConfigList(t *testing.T) {
	// The stale answer served by DNS: a real config for the same public name, made
	// with a key the server does not hold.
	staleConfigPEM, _, err := ECHKeygenDefault("public.example")
	if err != nil {
		t.Fatalf("generate stale ECH config: %v", err)
	}
	staleConfig, _ := pem.Decode([]byte(staleConfigPEM))
	if staleConfig == nil || staleConfig.Type != "ECH CONFIGS" {
		t.Fatal("generated stale ECH config is not an ECH CONFIGS PEM")
	}
	// The key the server currently holds, marked for retry so a rejection carries it.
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

	router := newECHTestRouter(map[string][]byte{"ech.example.com": staleConfig.Bytes}, 300)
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
		t.Fatalf("first dial: %v; the stale ECH config was rejected and the retry list was not used", err)
	}
	conn.Close()
	if got := accepted.Load(); got != 2 {
		t.Fatalf("server saw %d connections, want 2: the rejected connection and the retry", got)
	}
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("got %d HTTPS-RR lookups, want 1", got)
	}
	if got, want := echConfig.ECHConfigList(), serverConfig.Bytes; !bytes.Equal(got, want) {
		t.Fatalf("the server's retry list did not become the config's list")
	}

	// The replacement must be cached: the next dial completes on ONE connection, with
	// no rejection and no new lookup.
	conn, err = dialer.DialTLSContext(dialCtx, destination)
	if err != nil {
		t.Fatalf("second dial: %v; the retry list was not kept", err)
	}
	conn.Close()
	if got := accepted.Load(); got != 3 {
		t.Fatalf("server saw %d connections after the second dial, want 3 (no second retry)", got)
	}
	if got := router.callCount("ech.example.com"); got != 1 {
		t.Fatalf("got %d HTTPS-RR lookups after the second dial, want 1", got)
	}
}

func equalBytes(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
