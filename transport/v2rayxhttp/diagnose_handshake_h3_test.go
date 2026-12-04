//go:build with_xhttp && with_quic

package v2rayxhttp

// Evidence for TP-P1-04 (C02) at the XHTTP HTTP/3 entry.
//
// newHTTP3DialFunc calls quic.DialEarlyConn itself, so the shared TLS client
// never observes this handshake. These cases drive the real dial function against
// a local QUIC server: a successful handshake, a certificate this device rejects,
// and a UDP peer that never answers. Each must leave one attributable TLS stage.

import (
	"context"
	stdTLS "crypto/tls"
	"crypto/x509"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

func startXHTTPQUICServer(t *testing.T) *quic.Listener {
	t.Helper()
	certificate, _ := testCertificate(t)
	holdCtx, holdCancel := context.WithCancel(context.Background())
	t.Cleanup(holdCancel)
	listener, err := quic.ListenAddr("127.0.0.1:0", &stdTLS.Config{
		Certificates: []stdTLS.Certificate{*certificate},
		NextProtos:   []string{"h3"},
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
				<-holdCtx.Done()
				conn.CloseWithError(0, "")
			}(conn)
		}
	}()
	return listener
}

func xhttpDialConfig(serverName string, roots *x509.CertPool) *stdTLS.Config {
	return &stdTLS.Config{
		ServerName: serverName,
		RootCAs:    roots,
		NextProtos: []string{"h3"},
		MinVersion: stdTLS.VersionTLS13,
	}
}

func TestXHTTPHTTP3HandshakeDiagnostics(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		listener := startXHTTPQUICServer(t)
		owner := &http3XmuxConn{}
		config := xhttpDialConfig("localhost", nil)
		config.InsecureSkipVerify = true
		dial := newHTTP3DialFunc(N.SystemDialer, M.SocksaddrFromNet(listener.Addr()), config, nil, nil, owner)
		stages := adapter.NewDiagnoseStages()
		ctx := adapter.WithDiagnoseStages(context.Background(), stages)
		conn, err := dial(ctx, "", nil, &quic.Config{HandshakeIdleTimeout: 3 * time.Second, MaxIdleTimeout: 5 * time.Second})
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		conn.CloseWithError(0, "")
		requireSingleStage(t, stages, adapter.DiagnoseStageStatusOK, adapter.DiagnoseCodeTLSOK)
	})

	t.Run("certificate", func(t *testing.T) {
		listener := startXHTTPQUICServer(t)
		owner := &http3XmuxConn{}
		dial := newHTTP3DialFunc(N.SystemDialer, M.SocksaddrFromNet(listener.Addr()), xhttpDialConfig("localhost", x509.NewCertPool()), nil, nil, owner)
		stages := adapter.NewDiagnoseStages()
		ctx := adapter.WithDiagnoseStages(context.Background(), stages)
		_, err := dial(ctx, "", nil, &quic.Config{HandshakeIdleTimeout: 3 * time.Second, MaxIdleTimeout: 5 * time.Second})
		if err == nil {
			t.Fatal("dial accepted an untrusted certificate")
		}
		requireSingleStage(t, stages, adapter.DiagnoseStageStatusFailed, adapter.DiagnoseCodeTLSCertificate)
	})

	t.Run("timeout", func(t *testing.T) {
		blackhole, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen UDP: %v", err)
		}
		defer blackhole.Close()
		owner := &http3XmuxConn{}
		dial := newHTTP3DialFunc(N.SystemDialer, M.SocksaddrFromNet(blackhole.LocalAddr()), xhttpDialConfig("localhost", nil), nil, nil, owner)
		stages := adapter.NewDiagnoseStages()
		ctx, cancel := context.WithTimeout(adapter.WithDiagnoseStages(context.Background(), stages), 250*time.Millisecond)
		defer cancel()
		_, err = dial(ctx, "", nil, &quic.Config{HandshakeIdleTimeout: 2 * time.Second, MaxIdleTimeout: 5 * time.Second})
		if err == nil {
			t.Fatal("dial completed against a peer that never answered")
		}
		requireSingleStage(t, stages, adapter.DiagnoseStageStatusFailed, adapter.DiagnoseCodeTLSTimeout)
	})
}

func requireSingleStage(t *testing.T, stages *adapter.DiagnoseStages, status, code string) {
	t.Helper()
	result := stages.Result()
	if len(result.Stages) != 1 {
		t.Fatalf("recorded %d stages, want 1: %+v", len(result.Stages), result.Stages)
	}
	stage := result.Stages[0]
	if stage.Stage != adapter.DiagnoseStageTLS || stage.Status != status || stage.Code != code {
		t.Fatalf("stage = %s/%s/%s (%q), want tls/%s/%s", stage.Stage, stage.Status, stage.Code, stage.Detail, status, code)
	}
	if !strings.HasPrefix(stage.Detail, "v2ray xhttp HTTP/3: ") {
		t.Fatalf("detail = %q, want the XHTTP HTTP/3 leg named", stage.Detail)
	}
}
