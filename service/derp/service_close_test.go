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
	"github.com/sagernet/tailscale/derp"
	"github.com/sagernet/tailscale/derp/derphttp"
	"github.com/sagernet/tailscale/derp/derpserver"
	"github.com/sagernet/tailscale/net/netmon"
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
	// The exchange is completed here because this test is about a session that was established.
	// The other boundary - Close while the handshake is still in flight - is covered by
	// TestCloseDuringTheTLSHandshake, which also owns the regression gate for the pinned sing
	// LazyConn close race (see tls_listener.go).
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

// An established DERP session is not an http.Server connection: derpserver hijacks it and
// owns its lifetime. Close must stop that session too, not only the HTTP server's accepted
// connections - a DERP server whose sessions survive Close is the long-lived leak the
// lifecycle ownership was added for.
func TestCloseStopsAnEstablishedDERPSession(t *testing.T) {
	port := freeTCPPort(t)
	service := newTestDERPService(t, port)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, service.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })

	serverURL := "https://" + netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port).String() + "/derp"
	client, err := derphttp.NewClient(key.NewNode(), serverURL, t.Logf, netmon.NewStatic())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	client.TLSConfig = &tls.Config{InsecureSkipVerify: true}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))

	// The server sends a ServerInfoMessage on a new session. Receiving it proves the
	// connection was accepted and hijacked, which is the state Close has to end.
	type recvResult struct {
		message derp.ReceivedMessage
		err     error
	}
	received := make(chan recvResult, 1)
	go func() {
		message, recvErr := client.Recv()
		received <- recvResult{message, recvErr}
	}()
	select {
	case result := <-received:
		require.NoError(t, result.err)
		require.IsType(t, derp.ServerInfoMessage{}, result.message)
	case <-ctx.Done():
		t.Fatal("the DERP session was not established")
	}

	require.NoError(t, service.Close())

	// The hijacked connection is not closed by http.Server, so the derpserver close is what
	// makes the client observe the session end instead of blocking in Recv forever.
	sessionEnded := make(chan error, 1)
	go func() {
		_, recvErr := client.Recv()
		sessionEnded <- recvErr
	}()
	select {
	case recvErr := <-sessionEnded:
		require.Error(t, recvErr, "Close must end the established DERP session")
	case <-time.After(10 * time.Second):
		t.Fatal("the established DERP session survived Close")
	}
}

// Close before Start is legal: box.go closes a failed start, and every owned piece is nil then.
func TestCloseBeforeStartIsANoOp(t *testing.T) {
	service := &Service{ctx: context.Background(), logger: log.NewNOPFactory().Logger()}
	require.NoError(t, service.Close())
	require.NoError(t, service.Close())
}
