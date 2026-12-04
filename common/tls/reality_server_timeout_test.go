//go:build with_utls

package tls

// R05: `handshake_timeout` on a REALITY inbound must bound the handshake it names.
//
// # The defect
//
// NewRealityServer accepted `handshake_timeout` and passed it to ServerHandshake, and the pinned
// uTLS REALITY server used the context only for the camouflage target dial: the ClientHello read
// and the target's flight read ran on `context.Background()`. A client that connected and sent
// nothing therefore held the server goroutine, its buffers and the camouflage connection forever,
// and the configured budget was invisible.
//
// # Why both sockets have to be closed
//
// The pinned server's two goroutines block on DIFFERENT sockets: the greeting is read from the
// client, and the camouflage target's flight is read from the target. Ending the handshake means
// closing both, or one goroutine keeps the other's completion waiting. The test therefore asserts
// three things: ServerHandshake returns inside its budget, the client's socket is closed, and the
// goroutines are gone.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"runtime"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

// newSilentCamouflageTarget listens without accepting, so the REALITY server's target connection
// is established by the kernel backlog and then stays silent: exactly the shape of a camouflage
// site that never answers.
func newSilentCamouflageTarget(t *testing.T) (string, uint16) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = listener.Close()
	})
	host, portString, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	var port uint16
	_, err = fmt.Sscan(portString, &port)
	require.NoError(t, err)
	return host, port
}

// newRealityServerConfig builds the inbound configuration the way an inbound does.
func newRealityServerConfig(t *testing.T, serverPrivateKey []byte, targetHost string, targetPort uint16, serverName string, handshakeTimeout time.Duration) ServerConfig {
	t.Helper()
	serverConfig, err := NewRealityServer(context.Background(), log.NewNOPFactory().NewLogger("tls"), option.InboundTLSOptions{
		Enabled:          true,
		ServerName:       serverName,
		HandshakeTimeout: badoption.Duration(handshakeTimeout),
		Reality: &option.InboundRealityOptions{
			Enabled:    true,
			PrivateKey: base64.RawURLEncoding.EncodeToString(serverPrivateKey),
			Handshake: option.InboundRealityHandshakeOptions{
				ServerOptions: option.ServerOptions{Server: targetHost, ServerPort: targetPort},
			},
			ShortID: badoption.Listable[string]{realityTestShortID},
		},
	})
	require.NoError(t, err)
	return serverConfig
}

// TestRealityServerHandshakeTimeoutDisconnectsASilentClient is the regression guard for a client
// that completes the TCP connection and then sends nothing.
func TestRealityServerHandshakeTimeoutDisconnectsASilentClient(t *testing.T) {
	// Not parallel: the leak assertion compares the process goroutine count.
	serverPrivateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	targetHost, targetPort := newSilentCamouflageTarget(t)

	const handshakeTimeout = 300 * time.Millisecond
	serverConfig := newRealityServerConfig(t, serverPrivateKey.Bytes(), targetHost, targetPort, realityTestServerName, handshakeTimeout)

	baselineGoroutines := runtime.NumGoroutine()
	clientConn, serverConn := net.Pipe()
	finished := make(chan error, 1)
	started := time.Now()
	go func() {
		_, handshakeErr := ServerHandshake(context.Background(), serverConn, serverConfig)
		finished <- handshakeErr
	}()

	select {
	case handshakeErr := <-finished:
		require.Error(t, handshakeErr, "a client that never sent a ClientHello cannot be accepted")
		require.Less(t, time.Since(started), 10*handshakeTimeout,
			"the handshake must end inside its configured budget")
	case <-time.After(10 * handshakeTimeout):
		_ = clientConn.Close()
		_ = serverConn.Close()
		t.Fatal("ServerHandshake ignored handshake_timeout and kept blocking on a silent client")
	}

	// The server side of the connection must be closed, not merely abandoned.
	_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
	_, readErr := clientConn.Read(make([]byte, 1))
	require.Error(t, readErr, "the silent client's connection must be closed, not left open")
	_ = clientConn.Close()

	// Both handshake goroutines block on different sockets; the target one leaks unless the
	// camouflage connection is closed too.
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > baselineGoroutines && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	require.LessOrEqual(t, runtime.NumGoroutine(), baselineGoroutines,
		"the aborted handshake leaked goroutines; captured stacks: %s", dumpGoroutines())
}

// TestRealityServerHandshakeCompletesInsideItsBudget is the other direction: an ordinary REALITY
// handshake must still complete through the same wrapper, with a budget present.
func TestRealityServerHandshakeCompletesInsideItsBudget(t *testing.T) {
	t.Parallel()

	client, serverPrivateKey := newRealityClientWithServerKey(t, C.RealityKeyShareClassical)
	camouflageAddress := startCamouflageTLSServer(t, realityTestServerName)
	camouflageHost, camouflagePortString, err := net.SplitHostPort(camouflageAddress)
	require.NoError(t, err)
	var camouflagePort uint16
	_, err = fmt.Sscan(camouflagePortString, &camouflagePort)
	require.NoError(t, err)

	serverConfig := newRealityServerConfig(t, serverPrivateKey, camouflageHost, camouflagePort, realityTestServerName, 30*time.Second)

	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	go func() {
		_, _ = ServerHandshake(context.Background(), serverConn, serverConfig)
	}()

	handshakeContext, cancelHandshake := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelHandshake()
	conn, err := client.ClientHandshake(handshakeContext, clientConn)
	require.NoError(t, err,
		"a handshake inside the budget must not be disturbed by the timeout machinery")
	require.NotNil(t, conn)
}

// dumpGoroutines is only rendered on failure.
func dumpGoroutines() string {
	buffer := make([]byte, 1<<16)
	return string(buffer[:runtime.Stack(buffer, true)])
}
