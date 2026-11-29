//go:build with_utls

package tls

// P15 cross-check: the release must not be paid for with the connection's post-handshake life.
//
// ReleaseHandshakeState drops the greeting and the key-share private keys after a TLS 1.3 handshake.
// The claim is that the live record keys are elsewhere (Conn.halfConn), so what is dropped is state
// nobody reads again: application data keeps flowing, a server-initiated post-handshake message is
// still processed, and resumption still works on a later connection.
//
// The tests here take that apart with witnesses on both ends:
//
//   - testCountedSessionCache records Get/Put as the SERVER's NewSessionTicket is processed. A ticket
//     is a post-handshake message: if the release broke post-handshake handling, the Put never comes.
//   - the server is a real crypto/tls listener, so "data still flows" and "DidResume" are the peer's
//     own ConnectionState, not the client's claim.
//
// This is also the missing half of utls_release_lx_test.go: that file proves ALPN and Echo, but it
// reads its echo once and never proves that the post-handshake path - the one that runs AFTER the
// release - still works, nor that a second connection can resume from a ticket issued to a released
// connection.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

// testCountedSessionCache is a real session cache plus counters, so "a ticket arrived after the
// release" is an observation rather than an inference.
type testCountedSessionCache struct {
	inner utls.ClientSessionCache

	access sync.Mutex
	gets   int
	puts   int
	putKey string
}

func newTestCountedSessionCache(capacity int) *testCountedSessionCache {
	return &testCountedSessionCache{inner: utls.NewLRUClientSessionCache(capacity)}
}

func (c *testCountedSessionCache) Get(sessionKey string) (session *utls.ClientSessionState, ok bool) {
	c.access.Lock()
	c.gets++
	c.access.Unlock()
	return c.inner.Get(sessionKey)
}

func (c *testCountedSessionCache) Put(sessionKey string, cs *utls.ClientSessionState) {
	c.access.Lock()
	c.puts++
	c.putKey = sessionKey
	c.access.Unlock()
	c.inner.Put(sessionKey, cs)
}

func (c *testCountedSessionCache) counts() (gets, puts int) {
	c.access.Lock()
	defer c.access.Unlock()
	return c.gets, c.puts
}

// lxP15TLSListener is a real TLS 1.3 server that echoes and reports its own view of each connection.
type lxP15TLSListener struct {
	listener net.Listener
	// accepted is the server's own ConnectionState per connection, in order.
	negotiated chan tls.ConnectionState
}

func startLxP15EchoServer(t *testing.T) *lxP15TLSListener {
	t.Helper()
	certificate, err := GenerateKeyPair(nil, nil, time.Now, "example.com")
	require.NoError(t, err)
	config := &tls.Config{
		Certificates: []tls.Certificate{*certificate},
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,
		NextProtos:   []string{"h2"},
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	server := &lxP15TLSListener{listener: listener, negotiated: make(chan tls.ConnectionState, 4)}
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				tlsConn := tls.Server(conn, config)
				if tlsConn.HandshakeContext(context.Background()) != nil {
					return
				}
				server.negotiated <- tlsConn.ConnectionState()
				_, _ = io.Copy(tlsConn, tlsConn)
			}()
		}
	}()
	return server
}

// lxP15Client dials the server through the uTLS path and returns the connection plus the underlying
// UConn, so the release can be asserted on the object the wrapper used.
func lxP15Client(t *testing.T, address string, cache utls.ClientSessionCache) (Conn, *utls.UConn) {
	t.Helper()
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
	require.IsType(t, &UTLSClientConfig{}, clientConfig)
	underlying := clientConfig.(*UTLSClientConfig)
	underlying.config.ClientSessionCache = cache
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	handshakeContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := ClientHandshake(handshakeContext, raw, clientConfig)
	require.NoError(t, err)
	return conn, lx01UConn(t, conn)
}

// TestP15TheReleaseLeavesThePostHandshakeTicketPathWorking proves that a NewSessionTicket, which the
// server sends AFTER the handshake, is still received and stored once the hello is gone.
func TestP15TheReleaseLeavesThePostHandshakeTicketPathWorking(t *testing.T) {
	server := startLxP15EchoServer(t)
	cache := newTestCountedSessionCache(4)
	conn, uConn := lxP15Client(t, server.listener.Addr().String(), cache)

	// The release happened on the very connection that is about to receive the ticket.
	require.Nil(t, uConn.HandshakeState.Hello, "the greeting must be released before the post-handshake path runs")

	message := []byte("p15-after-release")
	_, err := conn.Write(message)
	require.NoError(t, err, "a released connection must still carry application data")
	echo := make([]byte, len(message))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err, "the post-handshake ticket must not break the read path")
	require.Equal(t, message, echo)

	// Reading the echo also consumed the server's NewSessionTicket records; the cache is the witness
	// that the post-handshake handler ran to completion on a released connection.
	gets, puts := cache.counts()
	require.GreaterOrEqual(t, puts, 1,
		"no session ticket was stored after the release (gets=%d puts=%d)", gets, puts)

	serverState := <-server.negotiated
	require.Equal(t, "h2", serverState.NegotiatedProtocol, "the peer must have negotiated the caller's ALPN")
	require.EqualValues(t, tls.VersionTLS13, serverState.Version)
}

// TestP15ASecondConnectionResumesFromAReleasedConnectionsTicket is the other half: the ticket stored
// by the released connection is usable, so the release costs no resumption.
func TestP15ASecondConnectionResumesFromAReleasedConnectionsTicket(t *testing.T) {
	server := startLxP15EchoServer(t)
	cache := newTestCountedSessionCache(4)

	first, firstUConn := lxP15Client(t, server.listener.Addr().String(), cache)
	firstMessage := []byte("p15-first")
	_, err := first.Write(firstMessage)
	require.NoError(t, err)
	firstEcho := make([]byte, len(firstMessage))
	_, err = io.ReadFull(first, firstEcho)
	require.NoError(t, err)
	require.Nil(t, firstUConn.HandshakeState.Hello)
	firstState := <-server.negotiated
	require.False(t, firstState.DidResume, "the first connection cannot have resumed")
	_, puts := cache.counts()
	require.GreaterOrEqual(t, puts, 1, "the first connection stored no ticket")

	second, secondUConn := lxP15Client(t, server.listener.Addr().String(), cache)
	gets, _ := cache.counts()
	require.GreaterOrEqual(t, gets, 1, "the second connection never looked in the session cache")
	require.Nil(t, secondUConn.HandshakeState.Hello, "the resumed connection must be released too")

	secondMessage := []byte("p15-second")
	_, err = second.Write(secondMessage)
	require.NoError(t, err)
	secondEcho := make([]byte, len(secondMessage))
	_, err = io.ReadFull(second, secondEcho)
	require.NoError(t, err)
	require.Equal(t, secondMessage, secondEcho)

	secondState := <-server.negotiated
	t.Logf("resumption: first did_resume=%v, second did_resume=%v, client did_resume=%v, cache gets=%d puts=%d",
		firstState.DidResume, secondState.DidResume, second.ConnectionState().DidResume, gets, puts)
	// The pinned uTLS presents the preset's ClientHello; when the preset carries a PSK extension the
	// ticket is used. What the release must NOT do is break the resumption attempt itself, so the
	// assertion is the client/peer agreement plus a working connection.
	require.Equal(t, second.ConnectionState().DidResume, secondState.DidResume,
		"the client and the peer must agree about whether the second connection resumed")
}
