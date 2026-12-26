package sip003

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/transport/v2raywebsocket"
	"github.com/sagernet/ws"
)

type reviewM07Raw struct {
	net.Conn
	input  *bytes.Reader
	mu     sync.Mutex
	writes [][]byte
	header chan struct{}
	allow  chan struct{}
}

func (r *reviewM07Raw) Read(p []byte) (int, error) { return r.input.Read(p) }
func (r *reviewM07Raw) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.writes = append(r.writes, append([]byte(nil), p...))
	r.mu.Unlock()
	if len(p) > 0 && p[0] == 0x88 {
		close(r.header)
		<-r.allow
	}
	return len(p), nil
}
func (r *reviewM07Raw) SetWriteDeadline(time.Time) error { return nil }
func (r *reviewM07Raw) Close() error                     { return nil }

type reviewM07Transport struct{ c net.Conn }

func (tr reviewM07Transport) DialContext(context.Context) (net.Conn, error) { return tr.c, nil }
func (tr reviewM07Transport) Close() error                                  { return nil }

func TestM07WebsocketCloseFrameCompetesWithWrite(t *testing.T) {
	raw := &reviewM07Raw{input: bytes.NewReader([]byte{0x82, 6, 0, 4, 0, 0, 3, 0}), header: make(chan struct{}), allow: make(chan struct{})}
	plug := &v2rayMuxWrapper{V2RayClientTransport: reviewM07Transport{c: v2raywebsocket.NewConn(raw, nil, ws.StateClientSide)}}
	conn, err := plug.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Write([]byte("initial")); err != nil {
		t.Fatal(err)
	}
	raw.mu.Lock()
	raw.writes = nil
	raw.mu.Unlock()
	ended := make(chan error, 1)
	go func() { _, e := conn.Read(make([]byte, 32)); ended <- e }()
	select {
	case <-raw.header:
	case <-time.After(2 * time.Second):
		t.Fatal("missing websocket close header")
	}
	sent := make(chan error, 1)
	go func() { _, e := conn.Write([]byte("ordinary data")); sent <- e }()
	select {
	case e := <-sent:
		close(raw.allow)
		if <-ended != io.EOF {
			t.Fatal("missing EOF")
		}
		raw.mu.Lock()
		defer raw.mu.Unlock()
		if e == nil && len(raw.writes) >= 3 {
			t.Fatalf("write accepted while close frame incomplete: websocket header/data/payload write lengths = %d/%d/%d", len(raw.writes[0]), len(raw.writes[1]), len(raw.writes[2]))
		}
	case <-time.After(2 * time.Second):
		close(raw.allow)
		<-ended
		<-sent
	}
}
