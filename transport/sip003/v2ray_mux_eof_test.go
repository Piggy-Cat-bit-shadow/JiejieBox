package sip003

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-vmess"
)

// M-07 consumer proof: v2ray-plugin's mux mode wraps each DialContext result
// with vmess.NewMuxConnWrapper. A StatusEnd on one stream must release only
// that per-dial transport conn; the sibling stream and the shared transport
// object must stay alive.

func m07RootDataFrame(payload string) []byte {
	frame := []byte{0, 4, 0, 0, 2, 1}
	var length [2]byte
	binary.BigEndian.PutUint16(length[:], uint16(len(payload)))
	frame = append(frame, length[:]...)
	return append(frame, payload...)
}

func m07RootEndFrame() []byte {
	return []byte{0, 4, 0, 0, 3, 0}
}

type m07RootConn struct {
	reader     *bytes.Reader
	closeCalls atomic.Int32
	shared     *m07RootFakeTransport
}

func newM07RootConn(shared *m07RootFakeTransport, wire []byte) *m07RootConn {
	return &m07RootConn{reader: bytes.NewReader(wire), shared: shared}
}

func (c *m07RootConn) Read(p []byte) (int, error) {
	if c.closeCalls.Load() != 0 {
		return 0, net.ErrClosed
	}
	return c.reader.Read(p)
}

func (c *m07RootConn) Write(p []byte) (int, error) {
	if c.closeCalls.Load() != 0 {
		return 0, net.ErrClosed
	}
	return len(p), nil
}

func (c *m07RootConn) Close() error {
	c.closeCalls.Add(1)
	return nil
}

func (c *m07RootConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *m07RootConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *m07RootConn) SetDeadline(time.Time) error      { return nil }
func (c *m07RootConn) SetReadDeadline(time.Time) error  { return nil }
func (c *m07RootConn) SetWriteDeadline(time.Time) error { return nil }

type m07RootFakeTransport struct {
	conns      []*m07RootConn
	next       atomic.Int32
	closeCalls atomic.Int32
	dialCalls  atomic.Int32
}

func (f *m07RootFakeTransport) DialContext(context.Context) (net.Conn, error) {
	f.dialCalls.Add(1)
	i := int(f.next.Add(1)) - 1
	if i >= len(f.conns) {
		return nil, errors.New("unexpected extra dial")
	}
	return f.conns[i], nil
}

func (f *m07RootFakeTransport) Close() error {
	f.closeCalls.Add(1)
	return nil
}

func TestM07V2RayPluginMuxEOFOwnsOnlyThePerDialTransportConn(t *testing.T) {
	shared := &m07RootFakeTransport{}
	firstConn := newM07RootConn(shared, m07RootEndFrame())
	secondConn := newM07RootConn(shared, append(m07RootDataFrame("sibling"), m07RootEndFrame()...))
	shared.conns = []*m07RootConn{firstConn, secondConn}
	plugin := &v2rayMuxWrapper{V2RayClientTransport: shared}

	first, err := plugin.DialContext(context.Background())
	if err != nil {
		t.Fatalf("first DialContext: %v", err)
	}
	if _, ok := first.(*vmess.MuxConnWrapper); !ok {
		t.Fatalf("first DialContext returned %T, want *vmess.MuxConnWrapper", first)
	}
	second, err := plugin.DialContext(context.Background())
	if err != nil {
		t.Fatalf("second DialContext: %v", err)
	}

	buf := make([]byte, 8)
	if n, err := first.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("first stream EOF: n=%d err=%v", n, err)
	}
	if got := firstConn.closeCalls.Load(); got != 1 {
		t.Fatalf("first per-dial conn Close calls=%d, want 1", got)
	}
	if got := shared.closeCalls.Load(); got != 0 {
		t.Fatalf("shared V2RayClientTransport.Close called %d times; sibling would be killed", got)
	}
	if got := secondConn.closeCalls.Load(); got != 0 {
		t.Fatalf("sibling per-dial conn closed %d times", got)
	}

	n, err := second.Read(buf)
	if err != nil || string(buf[:n]) != "sibling" {
		t.Fatalf("sibling positive control: n=%d data=%q err=%v", n, buf[:n], err)
	}
	if n, err = second.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("sibling EOF: n=%d err=%v", n, err)
	}
	if got := secondConn.closeCalls.Load(); got != 1 {
		t.Fatalf("sibling per-dial conn Close calls=%d, want 1", got)
	}
	if got := shared.closeCalls.Load(); got != 0 {
		t.Fatalf("shared transport Close called %d times; only per-stream conns may close", got)
	}
}
