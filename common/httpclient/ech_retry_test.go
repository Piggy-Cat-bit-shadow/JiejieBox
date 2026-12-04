package httpclient

// Evidence for C01-2: a handshake seam that owns its dial must read the ECH retry
// config list, like the shared tls.Dialer does.
//
// dialTLS is that seam for every HTTP transport built on this package (H1/H2
// transports and the H3 fallback). Before this test the dialer performed exactly
// one handshake and returned the ECHRejectionError, so a server that rotated its
// ECH keys locked the transport out even though the rejection carried the list it
// accepts. The contract is the same as common/tls defaultDialer: one retry, on a
// fresh connection, with the server's list installed.

import (
	"bytes"
	"context"
	stdTLS "crypto/tls"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type echRetrySeamState struct {
	access    sync.Mutex
	retryList []byte
	attempts  int
	lists     [][]byte
}

type echRetrySeamConfig struct {
	state *echRetrySeamState
	list  []byte
}

func (c *echRetrySeamConfig) ServerName() string                 { return "" }
func (c *echRetrySeamConfig) SetServerName(string)               {}
func (c *echRetrySeamConfig) NextProtos() []string               { return nil }
func (c *echRetrySeamConfig) SetNextProtos([]string)             {}
func (c *echRetrySeamConfig) HandshakeTimeout() time.Duration    { return 0 }
func (c *echRetrySeamConfig) SetHandshakeTimeout(time.Duration)  {}
func (c *echRetrySeamConfig) STDConfig() (*tls.STDConfig, error) { return &tls.STDConfig{}, nil }
func (c *echRetrySeamConfig) Client(net.Conn) (tls.Conn, error)  { return nil, os.ErrInvalid }
func (c *echRetrySeamConfig) Clone() tls.Config {
	return &echRetrySeamConfig{state: c.state, list: c.list}
}
func (c *echRetrySeamConfig) ECHConfigList() []byte        { return c.list }
func (c *echRetrySeamConfig) SetECHConfigList(list []byte) { c.list = append([]byte(nil), list...) }

func (c *echRetrySeamConfig) ClientHandshake(ctx context.Context, conn net.Conn) (tls.Conn, error) {
	c.state.access.Lock()
	c.state.attempts++
	c.state.lists = append(c.state.lists, append([]byte(nil), c.list...))
	reject := c.state.attempts == 1
	retryList := append([]byte(nil), c.state.retryList...)
	c.state.access.Unlock()
	if reject {
		return nil, &stdTLS.ECHRejectionError{RetryConfigList: retryList}
	}
	return &echRetrySeamConn{}, nil
}

type echRetrySeamAddr struct{}

func (echRetrySeamAddr) Network() string { return "tcp" }
func (echRetrySeamAddr) String() string  { return "127.0.0.1:1" }

type echRetrySeamConn struct{}

func (echRetrySeamConn) Read([]byte) (int, error)         { return 0, net.ErrClosed }
func (echRetrySeamConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (echRetrySeamConn) Close() error                     { return nil }
func (echRetrySeamConn) LocalAddr() net.Addr              { return echRetrySeamAddr{} }
func (echRetrySeamConn) RemoteAddr() net.Addr             { return echRetrySeamAddr{} }
func (echRetrySeamConn) SetDeadline(time.Time) error      { return nil }
func (echRetrySeamConn) SetReadDeadline(time.Time) error  { return nil }
func (echRetrySeamConn) SetWriteDeadline(time.Time) error { return nil }
func (echRetrySeamConn) NetConn() net.Conn                { return echRetrySeamConn{} }
func (echRetrySeamConn) HandshakeContext(context.Context) error {
	return nil
}
func (echRetrySeamConn) ConnectionState() tls.ConnectionState {
	return tls.ConnectionState{NegotiatedProtocol: "h2"}
}

type echRetrySeamDialer struct {
	access sync.Mutex
	dials  int
}

func (d *echRetrySeamDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.access.Lock()
	d.dials++
	d.access.Unlock()
	return echRetrySeamConn{}, nil
}

func (d *echRetrySeamDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

func (d *echRetrySeamDialer) dialCount() int {
	d.access.Lock()
	defer d.access.Unlock()
	return d.dials
}

func TestDialTLSRetriesECHRejection(t *testing.T) {
	retryList := []byte{0x01, 0x02, 0x03}
	state := &echRetrySeamState{retryList: retryList}
	dialer := &echRetrySeamDialer{}

	config := &echRetrySeamConfig{state: state}
	conn, err := dialTLS(context.Background(), dialer, config, M.ParseSocksaddr("ech.example:443"), []string{"h2"}, "h2")
	if err != nil {
		t.Fatalf("dialTLS: %v; an ECH rejection with a retry list must be retried on a fresh connection", err)
	}
	if conn == nil {
		t.Fatal("dialTLS returned a nil connection")
	}
	if got := dialer.dialCount(); got != 2 {
		t.Fatalf("got %d dials, want 2: the rejected connection cannot carry the retry", got)
	}
	state.access.Lock()
	attempts := state.attempts
	lists := append([][]byte(nil), state.lists...)
	state.access.Unlock()
	if attempts != 2 {
		t.Fatalf("got %d handshake attempts, want 2", attempts)
	}
	if !bytes.Equal(lists[1], retryList) {
		t.Fatalf("retry handshake ran with %x, want the server's retry list %x", lists[1], retryList)
	}
}

var _ N.Dialer = (*echRetrySeamDialer)(nil)
