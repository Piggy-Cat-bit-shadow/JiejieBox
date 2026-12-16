package tf

// P16 cross-check: a handshake that finished inside the ACK budget must not be closed later by the
// mechanism that bounded it.
//
// The fixing change gives the ACK wait its own deadline (ackWaitBudgetLx) and a Close-owned context.
// Both are per-WRITE: the deadline is a context that is cancelled by its own defer, and the closed
// context is only cancelled by Close. So after a successful fragmented handshake nothing should be
// holding a timer that could close the connection. That is an invariant worth a test of its own,
// because the other natural implementation - a watchdog that closes the conn when the budget expires
// - would pass every "the wait returns" test and then break the connection minutes later.
//
// The witnesses are external: the peer reports the negotiated ALPN and receives the echo, and the
// client proves it is past the budget before using the connection again.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// lxP16SelfSigned builds a certificate for the loopback server. Runtime generation keeps the test
// independent of a PEM fixture that would silently expire.
func lxP16SelfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "lx-p16"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"a.b.example.com", "example.com"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	certificate := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	certificate.Leaf, err = x509.ParseCertificate(der)
	require.NoError(t, err)
	return certificate
}

// TestP16ASuccessfulFragmentedHandshakeOutlivesTheACKBudget is the invariant: budget 150 ms,
// handshake completes well inside it, then the connection is used 400 ms later.
func TestP16ASuccessfulFragmentedHandshakeOutlivesTheACKBudget(t *testing.T) {
	previous := ackWaitBudgetLx
	ackWaitBudgetLx = 150 * time.Millisecond
	t.Cleanup(func() { ackWaitBudgetLx = previous })

	certificate := lxP16SelfSigned(t)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate},
		NextProtos:   []string{"h2"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	serverDone := make(chan string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		tlsConn := conn.(*tls.Conn)
		if tlsConn.Handshake() != nil {
			serverDone <- ""
			return
		}
		// The peer's view of the negotiation is the external witness.
		negotiated := tlsConn.ConnectionState().NegotiatedProtocol
		buffer := make([]byte, 8)
		if _, readErr := io.ReadFull(tlsConn, buffer); readErr != nil {
			serverDone <- negotiated
			return
		}
		_, _ = tlsConn.Write([]byte("pong:" + string(buffer)))
		serverDone <- negotiated
	}()

	raw, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	fragmented, err := NewConn(raw, context.Background(), legacyCombinedFragmentMethod, time.Millisecond)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fragmented.Close() })

	client := tls.Client(fragmented, &tls.Config{
		ServerName:         "a.b.example.com",
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	})
	handshakeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	started := time.Now()
	require.NoError(t, client.HandshakeContext(handshakeCtx))
	handshakeFor := time.Since(started)
	require.Less(t, handshakeFor, 150*time.Millisecond+2*time.Second,
		"the fragmented handshake should finish inside its budget, took %s", handshakeFor)

	// Past the budget that bounded the handshake write. A watchdog left behind by the ACK wait
	// would close the connection here.
	time.Sleep(4 * ackWaitBudgetLx)

	_, err = client.Write([]byte("ping1234"))
	require.NoError(t, err, "the established connection was closed after the ACK budget")
	echo := make([]byte, len("pong:ping1234"))
	_, err = io.ReadFull(client, echo)
	require.NoError(t, err, "the established connection could not carry data after the ACK budget")
	require.Equal(t, "pong:ping1234", string(echo))
	require.Equal(t, "h2", client.ConnectionState().NegotiatedProtocol)
	select {
	case negotiated := <-serverDone:
		require.Equal(t, "h2", negotiated, "the peer must have negotiated the ALPN the client asked for")
	case <-time.After(10 * time.Second):
		t.Fatal("server never reported")
	}
}

// TestP16AClosedFragmentWrapperReportsClosed proves the Close-owned context is wired: once the
// wrapper is closed, its Write does not silently claim a fragment went out.
func TestP16AClosedFragmentWrapperReportsClosed(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()
	raw, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	fragmented, err := NewConn(raw, context.Background(), legacyCombinedFragmentMethod, time.Millisecond)
	require.NoError(t, err)
	require.NoError(t, fragmented.Close())
	<-accepted
	_, writeErr := fragmented.Write([]byte("after-close"))
	require.Error(t, writeErr)
}
