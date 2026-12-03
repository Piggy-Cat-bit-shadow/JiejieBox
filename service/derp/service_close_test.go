//go:build with_tailscale

package derp

// Lifecycle tests for the DERP service's own resources.
//
// Start creates three things nothing held: the http.Server that actually serves (and every
// connection it accepted), the derpserver that owns the DERP sessions, and the mesh watchers that
// reconnect forever. Close released only the listener and the TLS config, so a close left the
// serving connections and the watchers alive. These tests are the ownership proof:
//
//   - a live TLS connection is closed by Close (the http.Server is stopped);
//   - the mesh watcher context is cancelled by Close (the watchers exit);
//   - Close is safe before Start and repeatable.

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/tailscale/derp/derpserver"
	"github.com/sagernet/tailscale/types/key"

	"github.com/stretchr/testify/require"
)

func writeDERPTestKeyPair(t *testing.T, certificatePath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(certificatePath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
}

// freeTCPPort returns a port the kernel just handed out, then released. The service needs a
// concrete port: its listener is created in Start and the test has to dial it.
func freeTCPPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return uint16(port)
}

func newTestDERPService(t *testing.T, listenPort uint16) *Service {
	t.Helper()
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "server.pem")
	keyPath := filepath.Join(directory, "server.key")
	writeDERPTestKeyPair(t, certificatePath, keyPath)
	service, err := NewService(
		context.Background(),
		log.NewNOPFactory().Logger(),
		"derp-close-test",
		option.DERPServiceOptions{
			ListenOptions: option.ListenOptions{
				Listen:     (*badoption.Addr)(common.Ptr(netip.MustParseAddr("127.0.0.1"))),
				ListenPort: listenPort,
			},
			InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
				TLS: &option.InboundTLSOptions{
					Enabled:         true,
					CertificatePath: certificatePath,
					KeyPath:         keyPath,
				},
			},
			ConfigPath: filepath.Join(directory, "derp.json"),
		},
	)
	require.NoError(t, err)
	return service.(*Service)
}

// Close must stop the http.Server, which is what closes the connections it accepted. The service
// used to keep that server in a local variable, so Close closed only the listener: the listener
// stops NEW connections while every accepted one stays open, which for a DERP server is the
// long-lived session itself.
func TestCloseClosesTheServingConnections(t *testing.T) {
	port := freeTCPPort(t)
	service := newTestDERPService(t, port)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, service.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })

	// A real TLS connection that has completed the handshake and one HTTP exchange, then stays
	// open (keep-alive): the server holds an accepted connection it must close on shutdown.
	//
	// The exchange is completed rather than left mid-handshake on purpose. The pinned sing
	// LazyConn writes its embedded conn while LazyConn.Close (promoted from that same field) reads
	// it, so closing a connection whose handshake is still in flight is a DATA RACE in the
	// dependency - a separate defect, recorded in the handoff, not something this test should
	// turn into a red gate.
	rawConn, err := net.Dial("tcp", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port).String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = rawConn.Close() })
	tlsConn := tls.Client(rawConn, &tls.Config{InsecureSkipVerify: true})
	require.NoError(t, tlsConn.Handshake())
	_, err = tlsConn.Write([]byte("GET /robots.txt HTTP/1.1\r\nHost: derp.test\r\n\r\n"))
	require.NoError(t, err)
	require.NoError(t, tlsConn.SetReadDeadline(time.Now().Add(10*time.Second)))
	response, err := http.ReadResponse(bufio.NewReader(tlsConn), nil)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.NoError(t, tlsConn.SetReadDeadline(time.Time{}))

	require.NoError(t, service.Close())

	// The server's Close closed the accepted connection: the client sees EOF (or a reset), never a
	// timeout. A timeout is the pre-fix behaviour - nobody closed it.
	require.NoError(t, tlsConn.SetReadDeadline(time.Now().Add(10*time.Second)))
	_, readErr := tlsConn.Read(make([]byte, 1))
	require.Error(t, readErr)
	require.False(t, os.IsTimeout(readErr), "Close must close the accepted connection, not leave it to time out; got %v", readErr)

	// The ownership is released: a second Close has nothing left to close and must not error.
	require.NoError(t, service.Close())
	service.access.Lock()
	require.Nil(t, service.httpServer)
	require.Nil(t, service.server)
	service.access.Unlock()
}

// The mesh watchers ran on context.Background() and were never cancelled or closed, so every
// reload left one permanent reconnect loop per mesh_with entry. Close has to cancel the context the
// watchers were given and close their clients.
func TestCloseStopsTheMeshWatchers(t *testing.T) {
	service := &Service{ctx: context.Background(), logger: log.NewNOPFactory().Logger()}
	// A real derpserver only needs a private key; Close has to own it too.
	service.access.Lock()
	service.server = derpserver.New(key.NewNode(), func(string, ...any) {})
	service.access.Unlock()

	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	meshContext := service.meshWatcherContext(scope)
	require.NoError(t, meshContext.Err())

	exited := make(chan struct{})
	go func() {
		<-meshContext.Done()
		close(exited)
	}()

	require.NoError(t, service.Close())
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("Close must cancel the context the mesh watchers run under, or the reconnect loops outlive the service")
	}
	service.access.Lock()
	require.Nil(t, service.meshCancel)
	require.Empty(t, service.meshClients)
	require.Nil(t, service.server)
	service.access.Unlock()
}

// Close before Start is legal: box.go closes a failed start, and every owned piece is nil then.
func TestCloseBeforeStartIsANoOp(t *testing.T) {
	service := &Service{ctx: context.Background(), logger: log.NewNOPFactory().Logger()}
	require.NoError(t, service.Close())
	require.NoError(t, service.Close())
}
