//go:build with_utls

package tls

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

// lx01 server: a plain crypto/tls listener that echoes, so the test can prove
// the released connection still carries data.
func startLX01EchoServer(t *testing.T, maxVersion uint16, nextProtos []string) string {
	t.Helper()
	certificate, err := GenerateKeyPair(nil, nil, time.Now, "example.com")
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	serverConfig := &tls.Config{
		Certificates: []tls.Certificate{*certificate},
		MinVersion:   tls.VersionTLS12,
		MaxVersion:   maxVersion,
		NextProtos:   nextProtos,
	}
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				tlsConn := tls.Server(conn, serverConfig)
				if tlsConn.HandshakeContext(context.Background()) != nil {
					return
				}
				_, _ = io.Copy(tlsConn, tlsConn)
			}()
		}
	}()
	return listener.Addr().String()
}

func startLX01GreetingServer(t *testing.T, nextProtos []string) string {
	t.Helper()
	certificate, err := GenerateKeyPair(nil, nil, time.Now, "example.com")
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	serverConfig := &tls.Config{
		Certificates: []tls.Certificate{*certificate},
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,
		NextProtos:   nextProtos,
	}
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				tlsConn := tls.Server(conn, serverConfig)
				if tlsConn.HandshakeContext(context.Background()) != nil {
					return
				}
				_, _ = tlsConn.Write([]byte("greeting"))
				_, _ = io.Copy(tlsConn, tlsConn)
			}()
		}
	}()
	return listener.Addr().String()
}

func lx01Client(t *testing.T, address string, maxVersion string) Conn {
	t.Helper()
	clientConfig, err := newUTLSClient(context.Background(), log.NewNOPFactory().Logger(), address, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.com",
		Insecure:   true,
		ALPN:       []string{"h2"},
		MaxVersion: maxVersion,
		UTLS: &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: "chrome",
		},
	}, false)
	require.NoError(t, err)
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	handshakeContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := ClientHandshake(handshakeContext, raw, clientConfig)
	require.NoError(t, err)
	return conn
}

func lx01UConn(t *testing.T, conn Conn) *utls.UConn {
	t.Helper()
	// ClientHandshake wraps the TLS conn (badtls read-wait), and the wrappers
	// expose their upstream. Walk it instead of assuming one layer.
	var current any = conn
	for depth := 0; depth < 5; depth++ {
		if uConn, isUConn := current.(*utls.UConn); isUConn {
			return uConn
		}
		upstream, hasUpstream := current.(interface{ Upstream() any })
		if !hasUpstream {
			break
		}
		current = upstream.Upstream()
	}
	t.Fatalf("no *utls.UConn in the wrapper chain, ended at %T", current)
	return nil
}

// TestLX01ALPNReleaseAfterHandshake is the core-side contract: after a
// successful TLS 1.3 handshake through the ALPN wrapper the greeting and the
// key-share private keys are gone, the negotiated protocol is still the one the
// caller asked for, a second HandshakeContext does not rebuild, and the
// connection still echoes.
func TestLX01ALPNReleaseAfterHandshake(t *testing.T) {
	address := startLX01EchoServer(t, tls.VersionTLS13, []string{"h2"})
	clientConfig, err := newUTLSClient(context.Background(), log.NewNOPFactory().Logger(), address, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.com",
		Insecure:   true,
		ALPN:       []string{"h2"},
		UTLS: &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: "chrome",
		},
	}, false)
	require.NoError(t, err)
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	conn, err := clientConfig.Client(raw)
	require.NoError(t, err)

	uConn := lx01UConn(t, conn)
	// Precondition, on the very connection the wrapper is about to handshake:
	// the greeting and the key shares exist. A release that does nothing cannot
	// pass the post-conditions below.
	require.NoError(t, uConn.BuildHandshakeState())
	require.NotNil(t, uConn.HandshakeState.Hello, "greeting must exist before the handshake")
	require.NotNil(t, uConn.HandshakeState.State13.KeyShareKeys, "key shares must exist before the handshake")

	handshakeContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	require.NoError(t, conn.HandshakeContext(handshakeContext))
	require.EqualValues(t, utls.VersionTLS13, conn.ConnectionState().Version)

	// The released shape.
	require.Nil(t, uConn.HandshakeState.Hello, "greeting survived the release")
	require.Nil(t, uConn.HandshakeState.ServerHello, "ServerHello survived the release")
	require.Nil(t, uConn.HandshakeState.State13.KeyShareKeys, "key-share private keys survived the release")
	require.Nil(t, uConn.Extensions, "extension objects survived the release")

	// The ALPN override still reached the wire and the connection still works.
	require.Equal(t, "h2", conn.ConnectionState().NegotiatedProtocol,
		"the one-shot ALPN override must produce the same protocol as the upstream wrapper")

	message := []byte("lx01-echo")
	_, err = conn.Write(message)
	require.NoError(t, err)
	echo := make([]byte, len(message))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, message, echo)

	require.NoError(t, conn.HandshakeContext(context.Background()),
		"a second HandshakeContext after the release must be the fast path, not a rebuild")
}

func newLX01ImplicitConfig(t *testing.T, address string) Config {
	t.Helper()
	clientConfig, err := newUTLSClient(context.Background(), log.NewNOPFactory().Logger(), address, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.com",
		Insecure:   true,
		ALPN:       []string{"http/1.1"},
		UTLS: &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: "chrome",
		},
	}, false)
	require.NoError(t, err)
	return clientConfig
}

// TestLX01ImplicitWriteUsesWrapper covers the net.Conn contract of the wrapper
// returned by Config.Client: a Write before HandshakeContext must still apply the
// configured ALPN list and release the handshake state. The promoted UConn.Write
// used to run the raw preset handshake (h2,http/1.1) with no release.
func TestLX01ImplicitWriteUsesWrapper(t *testing.T) {
	address := startLX01EchoServer(t, tls.VersionTLS13, []string{"h2", "http/1.1"})
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	conn, err := newLX01ImplicitConfig(t, address).Client(raw)
	require.NoError(t, err)

	message := []byte("lx01-implicit-write")
	_, err = conn.Write(message)
	require.NoError(t, err)
	require.Equal(t, "http/1.1", conn.ConnectionState().NegotiatedProtocol,
		"implicit Write bypassed the configured ALPN override")
	uConn := lx01UConn(t, conn)
	require.Nil(t, uConn.HandshakeState.Hello, "implicit Write handshake did not release the greeting")
	require.Nil(t, uConn.HandshakeState.State13.KeyShareKeys,
		"implicit Write handshake did not release the key shares")

	echo := make([]byte, len(message))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, message, echo)
}

// TestLX01ImplicitReadUsesWrapper is the Read half of the same contract.
func TestLX01ImplicitReadUsesWrapper(t *testing.T) {
	address := startLX01GreetingServer(t, []string{"h2", "http/1.1"})
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	conn, err := newLX01ImplicitConfig(t, address).Client(raw)
	require.NoError(t, err)

	greeting := make([]byte, len("greeting"))
	_, err = io.ReadFull(conn, greeting)
	require.NoError(t, err)
	require.Equal(t, "greeting", string(greeting))
	require.Equal(t, "http/1.1", conn.ConnectionState().NegotiatedProtocol,
		"implicit Read bypassed the configured ALPN override")
	uConn := lx01UConn(t, conn)
	require.Nil(t, uConn.HandshakeState.Hello, "implicit Read handshake did not release the greeting")
	require.Nil(t, uConn.HandshakeState.State13.KeyShareKeys,
		"implicit Read handshake did not release the key shares")
}

// TestLX01SteadyStateReadWriteSkipsHandshakeLock proves the steady-state path
// no longer calls HandshakeContext: holding the wrapper's handshake mutex must
// not block Read, Write, or the fast-path HandshakeContext.
func TestLX01SteadyStateReadWriteSkipsHandshakeLock(t *testing.T) {
	address := startLX01EchoServer(t, tls.VersionTLS13, []string{"h2"})
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	require.NoError(t, raw.SetDeadline(time.Now().Add(10*time.Second)))
	conn, err := newLX01ImplicitConfig(t, address).Client(raw)
	require.NoError(t, err)
	lx, ok := conn.(*lxUTLSConn)
	require.True(t, ok, "Config.Client must return *lxUTLSConn, got %T", conn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, lx.HandshakeContext(ctx))
	require.True(t, lx.handshakeDone.Load(), "successful handshake did not arm the steady-state fast path")

	lx.access.Lock()
	defer lx.access.Unlock()
	require.NoError(t, lx.HandshakeContext(context.Background()),
		"completed HandshakeContext fast path must not wait for the handshake lock")

	message := []byte("lx01-steady-state")
	done := make(chan error, 1)
	go func() {
		if _, writeErr := lx.Write(message); writeErr != nil {
			done <- writeErr
			return
		}
		echo := make([]byte, len(message))
		if _, readErr := io.ReadFull(lx, echo); readErr != nil {
			done <- readErr
			return
		}
		if string(echo) != string(message) {
			done <- errors.New("steady-state echo mismatch")
			return
		}
		done <- nil
	}()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("steady-state Read/Write still waits for the handshake lock")
	}
}

// TestLX01ConcurrentFirstImplicitReadWrite races several first Write calls
// before any handshake. The handshake lock must serialize the ALPN override and
// release, and every caller must then use the completed connection.
func TestLX01ConcurrentFirstImplicitReadWrite(t *testing.T) {
	address := startLX01EchoServer(t, tls.VersionTLS13, []string{"h2", "http/1.1"})
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	require.NoError(t, raw.SetDeadline(time.Now().Add(10*time.Second)))
	conn, err := newLX01ImplicitConfig(t, address).Client(raw)
	require.NoError(t, err)
	lx, ok := conn.(*lxUTLSConn)
	require.True(t, ok, "Config.Client must return *lxUTLSConn, got %T", conn)

	const writers = 4
	writeErrors := make(chan error, writers)
	for index := 0; index < writers; index++ {
		go func(b byte) {
			_, writeErr := lx.Write([]byte{b})
			writeErrors <- writeErr
		}(byte('a' + index))
	}
	for index := 0; index < writers; index++ {
		select {
		case err := <-writeErrors:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent first Write did not complete")
		}
	}
	echo := make([]byte, writers)
	_, err = io.ReadFull(lx, echo)
	require.NoError(t, err)
	seen := make(map[byte]bool, writers)
	for _, value := range echo {
		seen[value] = true
	}
	require.Len(t, seen, writers, "echoed bytes = %q", echo)
	require.Equal(t, "http/1.1", lx.ConnectionState().NegotiatedProtocol,
		"concurrent first Write bypassed the configured ALPN override")
	require.True(t, lx.handshakeDone.Load())
	uConn := lx01UConn(t, lx)
	require.Nil(t, uConn.HandshakeState.Hello)
	require.Nil(t, uConn.HandshakeState.State13.KeyShareKeys)
}

// TestLX01ImplicitHandshakeFailureKeepsRetryState pins the failure half of the
// fast path: a failed handshake must not mark the connection done, and a retry
// must still return an error rather than treating it as completed.
func TestLX01ImplicitHandshakeFailureKeepsRetryState(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		_ = conn.Close()
	}()
	address := listener.Addr().String()
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	require.NoError(t, raw.SetDeadline(time.Now().Add(5*time.Second)))
	conn, err := newLX01ImplicitConfig(t, address).Client(raw)
	require.NoError(t, err)
	lx, ok := conn.(*lxUTLSConn)
	require.True(t, ok, "Config.Client must return *lxUTLSConn, got %T", conn)

	_, err = lx.Write([]byte("first"))
	require.Error(t, err)
	require.False(t, lx.handshakeDone.Load(), "a failed handshake armed the steady-state fast path")
	_, err = lx.Write([]byte("retry"))
	require.Error(t, err, "retry after a failed handshake must keep returning the failure")
	require.False(t, lx.handshakeDone.Load())
	require.Error(t, lx.HandshakeContext(context.Background()))
	require.False(t, lx.handshakeDone.Load())
}

// TestLX01ReleaseUsesTheForkMethod pins the wiring: the release has to go
// through the fork's method, because only the fork can drop clientHelloSpec and
// the ECH context. If this build used metacubex/utls the fallback would clear
// the exported fields only, and the test below would fail on the private ones.
func TestLX01ReleaseUsesTheForkMethod(t *testing.T) {
	address := startLX01EchoServer(t, tls.VersionTLS13, []string{"h2"})
	conn := lx01Client(t, address, "")
	uConn := lx01UConn(t, conn)
	_, isReleaser := any(uConn).(interface{ ReleaseHandshakeState() })
	require.True(t, isReleaser, "the pinned uTLS fork must provide ReleaseHandshakeState")
	// BuildHandshakeState after the release is the failure the old wrapper
	// would have hit as a nil dereference; the fork turns it into this error.
	err := uConn.BuildHandshakeState()
	require.ErrorIs(t, err, utls.ErrHandshakeStateReleased)
}

// TestLX01TLS12KeepsHandshakeState is the other half of the guard: a TLS 1.2
// connection can renegotiate, and uTLS rebuilds the hello for that, so the
// release must be a no-op. A plain TLS 1.2 handshake is the reachable path here;
// the renegotiation itself is not exercised (no product server sends
// HelloRequest), which is why the state is asserted instead.
func TestLX01TLS12KeepsHandshakeState(t *testing.T) {
	address := startLX01EchoServer(t, tls.VersionTLS12, []string{"h2"})
	conn := lx01Client(t, address, "1.2")
	uConn := lx01UConn(t, conn)
	require.EqualValues(t, utls.VersionTLS12, conn.ConnectionState().Version)
	require.NotNil(t, uConn.HandshakeState.Hello, "TLS 1.2 greeting must be kept for renegotiation")
}

// TestLX01RealityReleaseAfterHandshake runs the REALITY wire path and asserts the
// release happens only after the server was verified.
func TestLX01RealityReleaseAfterHandshake(t *testing.T) {
	client, serverPrivateKey := newRealityClientWithServerKey(t, C.RealityKeyShareClassical)
	var shortID [8]byte
	_, err := hex.Decode(shortID[:], []byte(realityTestShortID))
	require.NoError(t, err)

	camouflageAddress := startCamouflageTLSServer(t, realityTestServerName)
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	serverConfig := &utls.RealityConfig{
		Type: "tcp",
		Dest: camouflageAddress,
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, address)
		},
		ServerNames: map[string]bool{realityTestServerName: true},
		PrivateKey:  serverPrivateKey,
		ShortIds:    map[[8]byte]bool{shortID: true},
		Config: utls.Config{
			Time: time.Now,
		},
	}
	go func() {
		_, _ = utls.RealityServer(context.Background(), serverConn, serverConfig)
	}()

	handshakeContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := client.ClientHandshake(handshakeContext, clientConn)
	require.NoError(t, err)
	wrapper, isWrapper := conn.(*realityClientConnWrapper)
	require.True(t, isWrapper, "REALITY must return its own wrapper, got %T", conn)
	require.EqualValues(t, utls.VersionTLS13, wrapper.ConnectionState().Version)
	require.Equal(t, tls.CurveID(wrapper.UConn.ConnectionState().CurveID), wrapper.ConnectionState().CurveID,
		"the REALITY wrapper must not drop CurveID from the connection state")
	require.Equal(t, wrapper.UConn.ConnectionState().HelloRetryRequest, wrapper.ConnectionState().HelloRetryRequest,
		"the REALITY wrapper must not drop HelloRetryRequest from the connection state")
	require.Nil(t, wrapper.UConn.HandshakeState.Hello, "REALITY greeting survived the release")
	require.Nil(t, wrapper.UConn.HandshakeState.State13.KeyShareKeys,
		"REALITY key-share private keys survived the release")
}
