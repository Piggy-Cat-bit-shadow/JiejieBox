//go:build with_tailscale

package derp

// Close during the TLS handshake is a distinct boundary from "close an established session".
//
// The listening socket accepts a connection and hands it to the HTTP server as a LAZY TLS
// conn: the TLS handshake runs on the first Read, which is the request read inside net/http's
// per-connection goroutine. The pinned sing wrapper (common/tls.LazyConn) swaps its embedded
// net.Conn for the TLS conn at the end of that handshake, under its own mutex. Its promoted
// Close - the only Close net/http knows - reads that same embedded field WITHOUT the mutex.
// So when the service closes while a handshake is finishing, `http.Server.Close` reads the
// field the handshake goroutine is writing: a data race in the dependency, which this repo
// cannot fix by moving the pin.
//
// These tests are the black-box proof at the service boundary:
//
//   - an idle connection whose handshake has completed has done the dangerous publication,
//     but has never read a request, so net/http has not yet established the lock edge that
//     would order that publication before Close; closing it is the reproduction.
//   - a connection whose handshake is genuinely still in flight must not block Close, must
//     not panic, and must be abandoned with its client seeing a closed transport.
//
// Both are run under -race by the acceptance command; the first one is the one that reports
// the dependency race on the unfixed code.

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// dialDERPTestServer opens a TCP connection to the service under test.
func dialDERPTestServer(t *testing.T, port uint16) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port).String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// requireTransportClosedByServer asserts the client observes the server's close, not a
// read timeout: a timeout would mean Close left the accepted connection open.
func requireTransportClosedByServer(t *testing.T, conn net.Conn) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
	_, err := conn.Read(make([]byte, 1))
	require.Error(t, err)
	require.False(t, os.IsTimeout(err),
		"Close must close the accepted connection instead of leaving it to time out; got %v", err)
}

// TestCloseDuringTheTLSHandshake is the PB-P1-03 regression gate.
func TestCloseDuringTheTLSHandshake(t *testing.T) {
	port := freeTCPPort(t)
	service := newTestDERPService(t, port)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, service.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })

	// Connection A: the handshake is complete, but no request byte has arrived. At this
	// point the lazy conn has published its TLS conn, and net/http has not moved the
	// connection out of StateNew, so nothing in net/http has synchronized with that
	// publication. This is the exact interleaving the dependency race needs, and waiting
	// for the server goroutine to finish its handshake makes it deterministic.
	established := tls.Client(dialDERPTestServer(t, port), &tls.Config{InsecureSkipVerify: true})
	require.NoError(t, established.Handshake())
	time.Sleep(100 * time.Millisecond)

	// Connection B: a handshake that is genuinely still in flight. A TLS record header
	// promising 200 bytes followed by only the first bytes of the ClientHello leaves the
	// server blocked reading the record body; it cannot complete until Close unblocks it.
	handshaking := dialDERPTestServer(t, port)
	_, err := handshaking.Write([]byte{0x16, 0x03, 0x01, 0x00, 0xc8, 0x01, 0x00, 0x00, 0x64, 0x03, 0x03})
	require.NoError(t, err)
	time.Sleep(100 * time.Millisecond)

	// Close is called from another goroutine so a blocked handshake cannot turn the whole
	// test into a timeout: the assertion is that it RETURNS.
	closeResult := make(chan error, 1)
	go func() {
		closeResult <- service.Close()
	}()
	select {
	case closeErr := <-closeResult:
		require.NoError(t, closeErr)
	case <-time.After(10 * time.Second):
		t.Fatal("Close blocked while a TLS handshake was in flight")
	}

	// The in-flight handshake was abandoned by closing the transport: the client sees the
	// close promptly rather than waiting for the server's handshake to finish or time out.
	requireTransportClosedByServer(t, handshaking)
	// And the connection whose handshake had completed was closed as well.
	requireTransportClosedByServer(t, established)

	// The ownership was released: a second Close has nothing left to close and must not
	// error, and the owned pieces are gone.
	require.NoError(t, service.Close())
	service.access.Lock()
	require.Nil(t, service.httpServer)
	require.Nil(t, service.server)
	service.access.Unlock()
}

// TestCloseWhileTheHandshakeIsInFlightOnly checks the other interleaving on its own: the
// service may be closed before the handshake has published anything at all. That path must
// not block, panic, or leave the accepted connection open either.
func TestCloseWhileTheHandshakeIsInFlightOnly(t *testing.T) {
	port := freeTCPPort(t)
	service := newTestDERPService(t, port)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	require.NoError(t, service.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })

	handshaking := dialDERPTestServer(t, port)
	_, err := handshaking.Write([]byte{0x16, 0x03, 0x01, 0x00, 0xc8, 0x01, 0x00, 0x00, 0x64, 0x03, 0x03})
	require.NoError(t, err)
	time.Sleep(100 * time.Millisecond)

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- service.Close()
	}()
	select {
	case closeErr := <-closeResult:
		require.NoError(t, closeErr)
	case <-time.After(10 * time.Second):
		t.Fatal("Close blocked while the handshake had not completed")
	}

	requireTransportClosedByServer(t, handshaking)
}
