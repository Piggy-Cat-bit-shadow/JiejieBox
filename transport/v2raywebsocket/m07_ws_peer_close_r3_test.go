package v2raywebsocket

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/sagernet/ws"
)

func TestM07R3PeerCloseBlockedWriter(t *testing.T) {
	raw, peer := net.Pipe()
	defer peer.Close()
	defer raw.Close()
	c := NewConn(raw, nil, ws.StateClientSide)
	written := make(chan error, 1)
	go func() { _, err := c.Write([]byte("unfinished frame")); written <- err }()
	_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := ws.ReadHeader(peer); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(peer, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() { _, err := c.Read(make([]byte, 16)); read <- err }()
	if err := ws.WriteFrame(peer, ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, ""))); err != nil {
		t.Fatal(err)
	}
	select {
	case <-read:
	case <-time.After(500 * time.Millisecond):
		peer.Close()
		<-read
		<-written
		t.Fatal("peer Close stuck behind the blocked writer until the peer disconnected")
	}
	if err := <-written; err == nil {
		t.Fatal("unfinished frame reported success")
	}
}

func TestM07R3PeerCloseAfterPartialWrite(t *testing.T) {
	raw, peer := net.Pipe()
	defer peer.Close()
	defer raw.Close()
	c := NewConn(raw, nil, ws.StateClientSide)
	_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
	written := make(chan error, 1)
	go func() { _, err := c.Write([]byte("unfinished frame")); written <- err }()
	if _, err := ws.ReadHeader(peer); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(peer, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	_ = raw.SetWriteDeadline(time.Now())
	if err := <-written; !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("write returned %v", err)
	}
	_ = raw.SetWriteDeadline(time.Time{})
	wire := make(chan []byte, 1)
	go func() {
		_ = ws.WriteFrame(peer, ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, "")))
		data, _ := io.ReadAll(peer)
		wire <- data
	}()
	_, _ = c.Read(make([]byte, 16))
	if data := <-wire; len(data) != 0 {
		t.Fatalf("peer close appended %d bytes after a partial output frame: %x", len(data), data)
	}
}

func TestM07R3PeerCloseBetweenFragments(t *testing.T) {
	raw, peer := net.Pipe()
	defer peer.Close()
	defer raw.Close()
	c := NewConn(raw, nil, ws.StateClientSide)
	_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
	wire := make(chan []byte, 1)
	go func() {
		_ = ws.WriteFrame(peer, ws.NewFrame(ws.OpBinary, false, []byte("a")))
		_ = ws.WriteFrame(peer, ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, "")))
		data, _ := io.ReadAll(peer)
		wire <- data
	}()
	b := make([]byte, 16)
	if n, err := c.Read(b); n != 1 || err != nil {
		t.Fatalf("first fragment n=%d err=%v", n, err)
	}
	if _, err := c.Read(b); !errors.Is(err, io.EOF) {
		t.Fatalf("intermediate close returned %v", err)
	}
	_, writeErr := c.Write([]byte("after close"))
	_ = c.Close()
	data := <-wire
	if writeErr == nil || len(data) != 8 {
		t.Fatalf("write after intermediate Close err=%v, got %d bytes, expected one 8-byte reply", writeErr, len(data))
	}
}
