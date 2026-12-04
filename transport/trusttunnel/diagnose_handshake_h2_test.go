package trusttunnel

// Evidence for TP-P1-04 (C02) at the TrustTunnel HTTP/2 entry.
//
// The entry used to call sing's aTLS handshake directly, so a diagnostic could
// see that the dial failed but not that TLS succeeded, that the certificate was
// refused, or that the handshake timed out. These cases drive connectHTTP2, the
// real entry, against local servers: a successful TLS+HTTP/2 session, a
// self-signed certificate this device rejects, and a peer that never answers.

import (
	"context"
	stdTLS "crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"

	"golang.org/x/net/http2"
)

// startHTTP2TLSServer accepts TLS connections and serves HTTP/2 on each. The
// caller owns listener.Addr().
func startHTTP2TLSServer(t *testing.T, serverTLS *testTLSConfig) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	serveHTTP2TLS(t, listener, serverTLS)
	return listener
}

// serveHTTP2TLS serves TLS+HTTP/2 on an existing listener until the test ends.
func serveHTTP2TLS(t *testing.T, listener net.Listener, serverTLS *testTLSConfig) {
	t.Helper()
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				tlsConn := stdTLS.Server(conn, serverTLS.config)
				if handshakeErr := tlsConn.Handshake(); handshakeErr != nil {
					return
				}
				server := &http2.Server{}
				server.ServeConn(tlsConn, &http2.ServeConnOpts{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})})
			}(conn)
		}
	}()
}

// startSilentTCPServer accepts connections and reads without ever answering, so a
// TLS handshake parks until its context expires.
func startSilentTCPServer(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}(conn)
		}
	}()
	return listener
}

func newDiagnosingClient(t *testing.T, server net.Addr, clientTLS *testTLSConfig) *Client {
	t.Helper()
	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    M.SocksaddrFromNet(server),
		TLSConfig: clientTLS,
		Username:  testUsername,
		Password:  testPassword,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func requireSingleStage(t *testing.T, stages *adapter.DiagnoseStages, transport, status, code string) adapter.DiagnoseStage {
	t.Helper()
	result := stages.Result()
	if len(result.Stages) != 1 {
		t.Fatalf("recorded %d stages, want 1: %+v", len(result.Stages), result.Stages)
	}
	stage := result.Stages[0]
	if stage.Stage != adapter.DiagnoseStageTLS {
		t.Fatalf("stage = %q, want %q", stage.Stage, adapter.DiagnoseStageTLS)
	}
	if stage.Status != status || stage.Code != code {
		t.Fatalf("stage = %s/%s (%q), want %s/%s", stage.Status, stage.Code, stage.Detail, status, code)
	}
	if !strings.HasPrefix(stage.Detail, transport+": ") {
		t.Fatalf("detail = %q, want the %q leg named", stage.Detail, transport)
	}
	return stage
}

func TestHTTP2HandshakeDiagnostics(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		serverTLS, clientTLS := newTestTLS(t)
		serverTLS.config.NextProtos = []string{http2.NextProtoTLS}
		clientTLS.config.NextProtos = []string{http2.NextProtoTLS}
		listener := startHTTP2TLSServer(t, serverTLS)
		client := newDiagnosingClient(t, listener.Addr(), clientTLS)

		stages := adapter.NewDiagnoseStages()
		ctx := adapter.WithDiagnoseStages(testContext(t), stages)
		session, err := client.connectHTTP2(ctx)
		if err != nil {
			t.Fatalf("connectHTTP2: %v", err)
		}
		defer session.close()
		requireSingleStage(t, stages, "trusttunnel HTTP/2", adapter.DiagnoseStageStatusOK, adapter.DiagnoseCodeTLSOK)
	})

	t.Run("certificate", func(t *testing.T) {
		serverTLS, clientTLS := newTestTLS(t)
		serverTLS.config.NextProtos = []string{http2.NextProtoTLS}
		clientTLS.config.NextProtos = []string{http2.NextProtoTLS}
		// A different trust store: this device does not trust the server's cert.
		clientTLS.config.RootCAs = x509.NewCertPool()
		listener := startHTTP2TLSServer(t, serverTLS)
		client := newDiagnosingClient(t, listener.Addr(), clientTLS)

		stages := adapter.NewDiagnoseStages()
		ctx := adapter.WithDiagnoseStages(testContext(t), stages)
		_, err := client.connectHTTP2(ctx)
		if err == nil {
			t.Fatal("connectHTTP2 accepted an untrusted certificate")
		}
		requireSingleStage(t, stages, "trusttunnel HTTP/2", adapter.DiagnoseStageStatusFailed, adapter.DiagnoseCodeTLSCertificate)
	})

	t.Run("timeout", func(t *testing.T) {
		_, clientTLS := newTestTLS(t)
		clientTLS.config.NextProtos = []string{http2.NextProtoTLS}
		listener := startSilentTCPServer(t)
		client := newDiagnosingClient(t, listener.Addr(), clientTLS)

		stages := adapter.NewDiagnoseStages()
		ctx, cancel := context.WithTimeout(adapter.WithDiagnoseStages(context.Background(), stages), 250*time.Millisecond)
		defer cancel()
		_, err := client.connectHTTP2(ctx)
		if err == nil {
			t.Fatal("connectHTTP2 completed against a peer that never answered")
		}
		requireSingleStage(t, stages, "trusttunnel HTTP/2", adapter.DiagnoseStageStatusFailed, adapter.DiagnoseCodeTLSTimeout)
	})
}
