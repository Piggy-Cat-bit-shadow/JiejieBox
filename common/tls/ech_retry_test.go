//go:build go1.24

package tls

// Tests for the ECH retry seam.
//
// A peer that rejects the ECH config list answers with the list it currently
// accepts (crypto/tls.ECHRejectionError.RetryConfigList). Retrying means
// re-dialling: the connection that carried the rejection is past the ClientHello
// and cannot carry another one. These tests pin which seams own that retry:
//
//   - the shared dialer retries once, on a fresh connection, with the server's
//     list installed through ECHCapableConfig (the seam the config already has);
//   - a bare ClientHandshake cannot retry, because it is handed a connection and
//     has no way to establish another one.

import (
	"bytes"
	"context"
	stdTLS "crypto/tls"
	"errors"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

type echRetryTestState struct {
	access     sync.Mutex
	retryList  []byte
	rejections int
	handshakes [][]byte
	installed  [][]byte
	closed     int
}

func (s *echRetryTestState) snapshot() (handshakes, installed [][]byte, closed int) {
	s.access.Lock()
	defer s.access.Unlock()
	return append([][]byte(nil), s.handshakes...), append([][]byte(nil), s.installed...), s.closed
}

// echRetryTestConfig is an ECH-capable client config whose handshake rejects the
// first N attempts with a replacement config list. Clone shares the state, as the
// product's per-dial clones share the dynamic ECH cache.
type echRetryTestConfig struct {
	state *echRetryTestState
	list  []byte
}

func (c *echRetryTestConfig) ServerName() string                  { return "retry.example" }
func (c *echRetryTestConfig) SetServerName(string)                {}
func (c *echRetryTestConfig) NextProtos() []string                { return nil }
func (c *echRetryTestConfig) SetNextProtos([]string)              {}
func (c *echRetryTestConfig) HandshakeTimeout() time.Duration     { return 0 }
func (c *echRetryTestConfig) SetHandshakeTimeout(time.Duration)   {}
func (c *echRetryTestConfig) STDConfig() (*STDConfig, error)      { return &STDConfig{}, nil }
func (c *echRetryTestConfig) Client(net.Conn) (Conn, error)       { return nil, os.ErrInvalid }
func (c *echRetryTestConfig) Clone() Config                       { return &echRetryTestConfig{state: c.state, list: c.list} }
func (c *echRetryTestConfig) ECHConfigList() []byte               { return c.list }
func (c *echRetryTestConfig) applyECHRetryConfigList(list []byte) { c.SetECHConfigList(list) }

func (c *echRetryTestConfig) SetECHConfigList(list []byte) {
	c.list = append([]byte(nil), list...)
	c.state.access.Lock()
	c.state.installed = append(c.state.installed, append([]byte(nil), list...))
	c.state.access.Unlock()
}

func (c *echRetryTestConfig) ClientHandshake(ctx context.Context, conn net.Conn) (Conn, error) {
	c.state.access.Lock()
	c.state.handshakes = append(c.state.handshakes, append([]byte(nil), c.list...))
	reject := len(c.state.handshakes) <= c.state.rejections
	retryList := append([]byte(nil), c.state.retryList...)
	c.state.access.Unlock()
	if reject {
		return nil, &stdTLS.ECHRejectionError{RetryConfigList: retryList}
	}
	return &echRetryTestConn{}, nil
}

// echRetryPlainConfig raises the same rejection but is not ECH capable: there is
// no list it could install, so the retry must not happen.
type echRetryPlainConfig struct {
	state *echRetryTestState
}

func (c *echRetryPlainConfig) ServerName() string                { return "retry.example" }
func (c *echRetryPlainConfig) SetServerName(string)              {}
func (c *echRetryPlainConfig) NextProtos() []string              { return nil }
func (c *echRetryPlainConfig) SetNextProtos([]string)            {}
func (c *echRetryPlainConfig) HandshakeTimeout() time.Duration   { return 0 }
func (c *echRetryPlainConfig) SetHandshakeTimeout(time.Duration) {}
func (c *echRetryPlainConfig) STDConfig() (*STDConfig, error)    { return &STDConfig{}, nil }
func (c *echRetryPlainConfig) Client(net.Conn) (Conn, error)     { return nil, os.ErrInvalid }
func (c *echRetryPlainConfig) Clone() Config                     { return &echRetryPlainConfig{state: c.state} }

func (c *echRetryPlainConfig) ClientHandshake(ctx context.Context, conn net.Conn) (Conn, error) {
	c.state.access.Lock()
	c.state.handshakes = append(c.state.handshakes, nil)
	reject := len(c.state.handshakes) <= c.state.rejections
	retryList := append([]byte(nil), c.state.retryList...)
	c.state.access.Unlock()
	if reject {
		return nil, &stdTLS.ECHRejectionError{RetryConfigList: retryList}
	}
	return &echRetryTestConn{}, nil
}

type echRetryTestAddr struct{}

func (echRetryTestAddr) Network() string { return "tcp" }
func (echRetryTestAddr) String() string  { return "127.0.0.1:1" }

type echRetryTestConn struct {
	state *echRetryTestState
}

func (c *echRetryTestConn) Read([]byte) (int, error)         { return 0, net.ErrClosed }
func (c *echRetryTestConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (c *echRetryTestConn) LocalAddr() net.Addr              { return echRetryTestAddr{} }
func (c *echRetryTestConn) RemoteAddr() net.Addr             { return echRetryTestAddr{} }
func (c *echRetryTestConn) SetDeadline(time.Time) error      { return nil }
func (c *echRetryTestConn) SetReadDeadline(time.Time) error  { return nil }
func (c *echRetryTestConn) SetWriteDeadline(time.Time) error { return nil }
func (c *echRetryTestConn) NetConn() net.Conn                { return c }
func (c *echRetryTestConn) HandshakeContext(context.Context) error {
	return nil
}
func (c *echRetryTestConn) ConnectionState() ConnectionState { return ConnectionState{} }

func (c *echRetryTestConn) Close() error {
	if c.state != nil {
		c.state.access.Lock()
		c.state.closed++
		c.state.access.Unlock()
	}
	return nil
}

type echRetryTestDialer struct {
	access sync.Mutex
	dials  int
	state  *echRetryTestState
}

func (d *echRetryTestDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.access.Lock()
	d.dials++
	d.access.Unlock()
	return &echRetryTestConn{state: d.state}, nil
}

func (d *echRetryTestDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

func (d *echRetryTestDialer) dialCount() int {
	d.access.Lock()
	defer d.access.Unlock()
	return d.dials
}

func TestDefaultDialerRetriesECHRejection(t *testing.T) {
	retryList := []byte{0x01, 0x02, 0x03}
	state := &echRetryTestState{retryList: retryList, rejections: 1}
	config := &echRetryTestConfig{state: state}
	dialer := &echRetryTestDialer{state: state}

	conn, err := NewDialer(dialer, config).DialTLSContext(context.Background(), M.ParseSocksaddr("retry.example:443"))
	if err != nil {
		t.Fatalf("DialTLSContext: %v; an ECH rejection with a retry list must be retried", err)
	}
	if conn == nil {
		t.Fatal("DialTLSContext returned a nil connection")
	}
	if got := dialer.dialCount(); got != 2 {
		t.Fatalf("got %d dials, want 2: the rejected connection must be replaced, not reused", got)
	}
	handshakes, installed, closed := state.snapshot()
	if len(handshakes) != 2 {
		t.Fatalf("got %d handshakes, want 2", len(handshakes))
	}
	if len(handshakes[0]) != 0 {
		t.Fatalf("first handshake ran with %d config bytes, want none", len(handshakes[0]))
	}
	if !bytes.Equal(handshakes[1], retryList) {
		t.Fatalf("retry handshake ran with %x, want the server's retry list %x", handshakes[1], retryList)
	}
	if len(installed) != 1 || !bytes.Equal(installed[0], retryList) {
		t.Fatalf("installed retry lists = %x, want exactly %x", installed, retryList)
	}
	if closed != 1 {
		t.Fatalf("closed %d rejected connections, want 1", closed)
	}
}

func TestDefaultDialerRetriesECHRejectionOnce(t *testing.T) {
	state := &echRetryTestState{retryList: []byte{0x01}, rejections: 100}
	config := &echRetryTestConfig{state: state}
	dialer := &echRetryTestDialer{state: state}

	_, err := NewDialer(dialer, config).DialTLSContext(context.Background(), M.ParseSocksaddr("retry.example:443"))
	var rejection *stdTLS.ECHRejectionError
	if !errors.As(err, &rejection) {
		t.Fatalf("DialTLSContext error = %v, want the ECH rejection", err)
	}
	if got := dialer.dialCount(); got != 2 {
		t.Fatalf("got %d dials, want 2: a second rejection must not loop", got)
	}
}

func TestECHRetrySkipsEmptyRetryConfigList(t *testing.T) {
	state := &echRetryTestState{retryList: nil, rejections: 1}
	config := &echRetryTestConfig{state: state}
	dialer := &echRetryTestDialer{state: state}

	_, err := NewDialer(dialer, config).DialTLSContext(context.Background(), M.ParseSocksaddr("retry.example:443"))
	var rejection *stdTLS.ECHRejectionError
	if !errors.As(err, &rejection) {
		t.Fatalf("DialTLSContext error = %v, want the ECH rejection", err)
	}
	if got := dialer.dialCount(); got != 1 {
		t.Fatalf("got %d dials, want 1: a rejection without a retry list has nothing to retry with", got)
	}
}

func TestECHRetryRequiresInstallingTheList(t *testing.T) {
	state := &echRetryTestState{retryList: []byte{0x01}, rejections: 1}
	config := &echRetryPlainConfig{state: state}

	_, err := ClientHandshakeWithRetry(context.Background(), config, func(ctx context.Context) (net.Conn, error) {
		return &echRetryTestConn{}, nil
	})
	var rejection *stdTLS.ECHRejectionError
	if !errors.As(err, &rejection) {
		t.Fatalf("ClientHandshakeWithRetry error = %v, want the ECH rejection", err)
	}
	handshakes, _, _ := state.snapshot()
	if len(handshakes) != 1 {
		t.Fatalf("got %d handshakes, want 1: a config without ECHConfigList cannot take the retry list", len(handshakes))
	}
}

func TestClientHandshakeWithRetryReDials(t *testing.T) {
	retryList := []byte{0x04, 0x05}
	state := &echRetryTestState{retryList: retryList, rejections: 1}
	dials := 0

	conn, err := ClientHandshakeWithRetry(context.Background(), &echRetryTestConfig{state: state}, func(ctx context.Context) (net.Conn, error) {
		dials++
		return &echRetryTestConn{}, nil
	})
	if err != nil {
		t.Fatalf("ClientHandshakeWithRetry: %v", err)
	}
	if conn == nil {
		t.Fatal("ClientHandshakeWithRetry returned a nil connection")
	}
	if dials != 2 {
		t.Fatalf("got %d dials, want 2", dials)
	}
	handshakes, _, _ := state.snapshot()
	if len(handshakes) != 2 || !bytes.Equal(handshakes[1], retryList) {
		t.Fatalf("handshake lists = %x, want [<empty> %x]", handshakes, retryList)
	}
}

// TestClientHandshakeCannotRetryWithoutDial documents the boundary: given an
// already-established connection the retry list can only be reported, not used.
// This is why the retry lives next to the dial, and why a seam that receives a
// finished connection (gRPC credentials, TrustTunnel H2) cannot adopt it without
// owning a dial function.
func TestClientHandshakeCannotRetryWithoutDial(t *testing.T) {
	state := &echRetryTestState{retryList: []byte{0x06}, rejections: 1}
	config := &echRetryTestConfig{state: state}

	_, err := ClientHandshake(context.Background(), &echRetryTestConn{}, config)
	var rejection *stdTLS.ECHRejectionError
	if !errors.As(err, &rejection) {
		t.Fatalf("ClientHandshake error = %v, want the ECH rejection", err)
	}
	handshakes, installed, _ := state.snapshot()
	if len(handshakes) != 1 {
		t.Fatalf("got %d handshakes, want 1: there is no second connection to try", len(handshakes))
	}
	if len(installed) != 0 {
		t.Fatalf("installed %x without a retry: the list would be applied to a connection already past its ClientHello", installed)
	}
}
