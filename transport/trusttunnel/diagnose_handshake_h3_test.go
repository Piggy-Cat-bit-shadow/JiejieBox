//go:build with_quic

package trusttunnel

// Evidence for TP-P1-04 (C02) at the TrustTunnel HTTP/3 entry, plus the
// HTTP/3 -> HTTP/2 recovery record.
//
// The entry hands the TLS config to sing-quic's qtls.Dial, so the shared TLS
// client never sees the handshake and recorded nothing. These cases drive
// connectQUIC against a real local QUIC server: a successful handshake, a
// certificate this device rejects, and a UDP peer that never answers. The last
// case also exercises the real fallback: the failed HTTP/3 attempt and the
// successful HTTP/2 attempt must BOTH survive in the record.

import (
	"context"
	stdTLS "crypto/tls"
	"crypto/x509"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
)

// startQUICServer serves a real QUIC handshake on 127.0.0.1 and holds every
// accepted connection open until the test ends.
func startQUICServer(t *testing.T, serverTLS *testTLSConfig) *quic.Listener {
	t.Helper()
	holdCtx, holdCancel := context.WithCancel(context.Background())
	t.Cleanup(holdCancel)
	listener, err := quic.ListenAddr("127.0.0.1:0", &stdTLS.Config{
		Certificates: []stdTLS.Certificate{serverTLS.config.Certificates[0]},
		NextProtos:   []string{http3.NextProtoH3},
		MinVersion:   stdTLS.VersionTLS13,
	}, &quic.Config{HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("listen QUIC: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept(holdCtx)
			if acceptErr != nil {
				return
			}
			go func(conn *quic.Conn) {
				// A handshake alone is not an HTTP/3 session: this server also opens the control
				// stream and sends an empty SETTINGS frame, which is what makes the peer usable and
				// what the client now waits for before publishing a candidate. Without it the client
				// is right to call the session undeliverable, and this mock would no longer model a
				// working HTTP/3 peer.
				if str, openErr := conn.OpenUniStreamSync(holdCtx); openErr == nil {
					// stream type 0x00 = control stream, then frame type 0x04 (SETTINGS), length 0.
					str.Write([]byte{0x00, 0x04, 0x00})
					str.Close()
				}
				<-holdCtx.Done()
				conn.CloseWithError(0, "")
			}(conn)
		}
	}()
	return listener
}

// startBlackholeUDP opens a UDP socket that never answers, so a QUIC handshake
// sends its Initials and waits until the context expires.
func startBlackholeUDP(t *testing.T) net.PacketConn {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen UDP: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func newQUICDiagnosingClient(t *testing.T, server net.Addr, clientTLS *testTLSConfig) *Client {
	t.Helper()
	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    M.SocksaddrFromNet(server),
		TLSConfig: clientTLS,
		Protocol:  ProtocolHTTP3,
		Username:  testUsername,
		Password:  testPassword,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func quicDiagnoseTLS(t *testing.T) (*testTLSConfig, *testTLSConfig) {
	t.Helper()
	serverTLS, clientTLS := newTestTLS(t)
	serverTLS.config.NextProtos = []string{http3.NextProtoH3}
	clientTLS.config.NextProtos = []string{http3.NextProtoH3}
	clientTLS.config.MinVersion = stdTLS.VersionTLS13
	return serverTLS, clientTLS
}

func TestHTTP3HandshakeDiagnostics(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		serverTLS, clientTLS := quicDiagnoseTLS(t)
		listener := startQUICServer(t, serverTLS)
		client := newQUICDiagnosingClient(t, listener.Addr(), clientTLS)

		stages := adapter.NewDiagnoseStages()
		ctx := adapter.WithDiagnoseStages(testContext(t), stages)
		session, err := client.connectQUIC(ctx)
		if err != nil {
			t.Fatalf("connectQUIC: %v", err)
		}
		defer session.close()
		requireSingleStage(t, stages, "trusttunnel HTTP/3", adapter.DiagnoseStageStatusOK, adapter.DiagnoseCodeTLSOK)
	})

	t.Run("certificate", func(t *testing.T) {
		serverTLS, clientTLS := quicDiagnoseTLS(t)
		clientTLS.config.RootCAs = x509.NewCertPool()
		listener := startQUICServer(t, serverTLS)
		client := newQUICDiagnosingClient(t, listener.Addr(), clientTLS)

		stages := adapter.NewDiagnoseStages()
		ctx := adapter.WithDiagnoseStages(testContext(t), stages)
		_, err := client.connectQUIC(ctx)
		if err == nil {
			t.Fatal("connectQUIC accepted an untrusted certificate")
		}
		requireSingleStage(t, stages, "trusttunnel HTTP/3", adapter.DiagnoseStageStatusFailed, adapter.DiagnoseCodeTLSCertificate)
	})

	t.Run("timeout", func(t *testing.T) {
		_, clientTLS := quicDiagnoseTLS(t)
		blackhole := startBlackholeUDP(t)
		client := newQUICDiagnosingClient(t, blackhole.LocalAddr(), clientTLS)

		stages := adapter.NewDiagnoseStages()
		ctx, cancel := context.WithTimeout(adapter.WithDiagnoseStages(context.Background(), stages), 250*time.Millisecond)
		defer cancel()
		_, err := client.connectQUIC(ctx)
		if err == nil {
			t.Fatal("connectQUIC completed against a peer that never answered")
		}
		requireSingleStage(t, stages, "trusttunnel HTTP/3", adapter.DiagnoseStageStatusFailed, adapter.DiagnoseCodeTLSTimeout)
	})
}

// TestHTTP3FallbackKeepsBothHandshakeStages drives the real connectSession
// fallback: the HTTP/3 attempt times out on a blackholed UDP path and the HTTP/2
// session succeeds on TCP. Both attempts must appear, in order, so a report can
// say "H3 timed out, H2 worked" instead of only showing the last handshake.
//
// The two legs use their own local addresses (the production client uses one
// address for both, but Windows does not reliably let a test bind TCP and UDP to
// one ephemeral loopback port, and the property under test is the shared fallback
// path, not address sharing).
func TestHTTP3FallbackKeepsBothHandshakeStages(t *testing.T) {
	serverTLS, clientTLS := newTestTLS(t)
	serverTLS.config.NextProtos = []string{"h2"}
	clientTLS.config.NextProtos = []string{http3.NextProtoH3, "h2"}
	clientTLS.config.MinVersion = stdTLS.VersionTLS13

	http2Listener := startHTTP2TLSServer(t, serverTLS)
	blackhole := startBlackholeUDP(t)

	client, err := NewClient(ClientOptions{
		Dialer:       &testDialer{},
		Server:       M.SocksaddrFromNet(blackhole.LocalAddr()),
		TLSConfig:    clientTLS,
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	// Keep the failing attempt short; the production budget is seconds.
	client.h3Budget = 250 * time.Millisecond
	// Both legs run their real entry; only the destination differs so one test can
	// own a UDP blackhole and a TCP HTTP/2 server.
	client.connectH3 = func(ctx context.Context) (sessionConn, error) {
		original := client.server
		client.server = M.SocksaddrFromNet(blackhole.LocalAddr())
		defer func() { client.server = original }()
		return client.connectQUIC(ctx)
	}
	client.connectH2 = func(ctx context.Context) (sessionConn, error) {
		original := client.server
		client.server = M.SocksaddrFromNet(http2Listener.Addr())
		defer func() { client.server = original }()
		return client.connectHTTP2(ctx)
	}

	stages := adapter.NewDiagnoseStages()
	ctx := adapter.WithDiagnoseStages(testContext(t), stages)
	session, err := client.connectSession(ctx)
	if err != nil {
		t.Fatalf("connectSession: %v; the HTTP/3 attempt cannot answer on blackholed UDP, so HTTP/2 must be tried", err)
	}
	defer session.close()

	result := stages.Result().Stages
	if len(result) != 2 {
		t.Fatalf("recorded %d stages, want 2 (HTTP/3 attempt + HTTP/2 attempt): %+v", len(result), result)
	}
	if result[0].Stage != adapter.DiagnoseStageTLS || result[0].Status != adapter.DiagnoseStageStatusFailed || result[0].Code != adapter.DiagnoseCodeTLSTimeout {
		t.Fatalf("first stage = %+v, want the failed HTTP/3 timeout", result[0])
	}
	if !strings.HasPrefix(result[0].Detail, "trusttunnel HTTP/3: ") {
		t.Fatalf("first stage detail = %q, want the HTTP/3 leg named", result[0].Detail)
	}
	if result[1].Stage != adapter.DiagnoseStageTLS || result[1].Status != adapter.DiagnoseStageStatusOK || result[1].Code != adapter.DiagnoseCodeTLSOK {
		t.Fatalf("second stage = %+v, want the successful HTTP/2 handshake", result[1])
	}
	if !strings.HasPrefix(result[1].Detail, "trusttunnel HTTP/2: ") {
		t.Fatalf("second stage detail = %q, want the HTTP/2 leg named", result[1].Detail)
	}
}
