//go:build with_utls

package tls

import (
	"context"
	stdTLS "crypto/tls"
	"encoding/pem"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

// TestECHUTLSSuccessIsVisibleThroughWrapperAndReleasesState completes a real ECH
// handshake through the main uTLS ClientHandshake path (UTLSClientConfig.Client ->
// lxUTLSConn.HandshakeContext -> UConn.HandshakeContext).
//
// Two regressions are guarded here:
//   - utlsConnWrapper.ConnectionState returned a hand-built subset of the state and
//     omitted ECHAccepted (and CurveID / HelloRetryRequest). The underlying uTLS
//     connection had ECHAccepted=true after a successful ECH handshake, while the
//     value returned to every main caller was false.
//   - a successful ECH handshake must still go through the lx wrapper and release
//     the greeting/key-share state after the handshake.
func TestECHUTLSSuccessIsVisibleThroughWrapperAndReleasesState(t *testing.T) {
	configPEM, keyPEM, err := ECHKeygenDefault("public.example")
	if err != nil {
		t.Fatal(err)
	}
	if block, _ := pem.Decode([]byte(configPEM)); block == nil || block.Type != "ECH CONFIGS" {
		t.Fatal("ECHKeygenDefault did not produce an ECH CONFIGS PEM")
	}
	serverKeys, err := parseECHKeys([]byte(keyPEM))
	if err != nil {
		t.Fatal(err)
	}
	serverTLSConfig := &stdTLS.Config{
		Certificates:             []stdTLS.Certificate{newSelfSignedCertificate(t)},
		EncryptedClientHelloKeys: serverKeys,
		MinVersion:               stdTLS.VersionTLS13,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverStates := make(chan stdTLS.ConnectionState, 1)
	serverErrors := make(chan error, 1)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				tlsConn := stdTLS.Server(conn, serverTLSConfig)
				if handshakeErr := tlsConn.Handshake(); handshakeErr != nil {
					serverErrors <- handshakeErr
					return
				}
				serverStates <- tlsConn.ConnectionState()
			}()
		}
	}()
	clientConfig, err := NewUTLSClient(context.Background(), log.NewNOPFactory().Logger(), "public.example", option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "public.example",
		Insecure:   true,
		UTLS: &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: "chrome",
		},
		ECH: &option.OutboundECHOptions{
			Enabled: true,
			Config:  []string{configPEM},
		},
	})
	if err != nil {
		t.Fatalf("NewUTLSClient: %v", err)
	}
	raw, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := ClientHandshake(ctx, raw, clientConfig)
	if err != nil {
		t.Fatalf("ClientHandshake: %v", err)
	}
	select {
	case serverErr := <-serverErrors:
		t.Fatalf("ECH server handshake: %v", serverErr)
	case serverState := <-serverStates:
		if !serverState.ECHAccepted {
			t.Fatal("the server did not accept ECH; this is not a successful ECH path")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ECH server did not finish its handshake")
	}
	uConn := lx01UConn(t, conn)
	if !uConn.ConnectionState().ECHAccepted {
		t.Fatal("underlying uTLS connection did not report ECHAccepted")
	}
	if !conn.ConnectionState().ECHAccepted {
		t.Fatal("wrapper ConnectionState dropped ECHAccepted from a successful ECH handshake")
	}
	if conn.ConnectionState().CurveID != stdTLS.CurveID(uConn.ConnectionState().CurveID) ||
		conn.ConnectionState().HelloRetryRequest != uConn.ConnectionState().HelloRetryRequest {
		t.Fatal("wrapper ConnectionState dropped CurveID or HelloRetryRequest")
	}
	if uConn.HandshakeState.Hello != nil || uConn.HandshakeState.State13.KeyShareKeys != nil {
		t.Fatal("successful ECH handshake through the lx wrapper did not release the greeting/key shares")
	}
}
