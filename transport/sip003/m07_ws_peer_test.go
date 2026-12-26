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

type reviewM07PipeGate struct {
	net.Conn
	header chan struct{}
	allow  chan struct{}
	once   sync.Once
}

func (r *reviewM07PipeGate) Write(p []byte) (int, error) {
	n, e := r.Conn.Write(p)
	if e == nil && len(p) > 0 && p[0] == 0x88 {
		r.once.Do(func() { close(r.header) })
		<-r.allow
	}
	return n, e
}

func TestM07WebsocketPeerSeesMalformedClose(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	gate := &reviewM07PipeGate{Conn: client, header: make(chan struct{}), allow: make(chan struct{})}
	plugin := &v2rayMuxWrapper{V2RayClientTransport: reviewM07Transport{c: v2raywebsocket.NewConn(gate, nil, ws.StateClientSide)}}
	conn, err := plugin.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		wire []byte
		err  error
	}
	peerOutcome := make(chan outcome, 1)
	go func() {
		if _, e := ws.ReadFrame(peer); e != nil {
			peerOutcome <- outcome{err: e}
			return
		}
		if e := ws.WriteFrame(peer, ws.NewBinaryFrame([]byte{0, 4, 0, 0, 3, 0})); e != nil {
			peerOutcome <- outcome{err: e}
			return
		}
		wire, e := io.ReadAll(peer)
		peerOutcome <- outcome{wire: wire, err: e}
	}()
	if _, e := conn.Write([]byte("first")); e != nil {
		t.Fatal(e)
	}
	ended := make(chan error, 1)
	go func() { _, e := conn.Read(make([]byte, 16)); ended <- e }()
	select {
	case <-gate.header:
	case <-time.After(time.Second):
		t.Fatal("close header not written")
	}
	sent := make(chan error, 1)
	go func() { _, e := conn.Write([]byte("ordinary data")); sent <- e }()
	select {
	case <-sent:
		// let the close payload be written; peer has already consumed the intervening bytes
	case <-time.After(time.Second):
		// A correct serialized implementation may wait until close finishes.
	}
	close(gate.allow)
	if e := <-ended; e != io.EOF {
		t.Fatal(e)
	}
	o := <-peerOutcome
	if o.err != nil {
		t.Fatal(o.err)
	}
	f, e := ws.ReadFrame(bytes.NewReader(o.wire))
	if e != nil {
		t.Fatal(e)
	}
	if f.Header.OpCode != ws.OpClose {
		t.Fatal("expected close frame")
	}
	f = ws.UnmaskFrameInPlace(f)
	code, _ := ws.ParseCloseFrameData(f.Payload)
	if code != ws.StatusNormalClosure {
		t.Fatal("WebSocket peer did not receive a valid normal close frame")
	}
}
