package v2raywebsocket

import (
	"bytes"
	"errors"
	"github.com/sagernet/ws"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

type reviewRaw struct {
	net.Conn
	closes       atomic.Int32
	failDeadline bool
}

func (c *reviewRaw) Close() error { c.closes.Add(1); return c.Conn.Close() }
func (c *reviewRaw) SetWriteDeadline(d time.Time) error {
	if c.failDeadline {
		return os.ErrInvalid
	}
	return c.Conn.SetWriteDeadline(d)
}

func TestM07FreshPeerTerminal(t *testing.T) {
	for _, side := range []ws.State{ws.StateClientSide, ws.StateServerSide} {
		for _, mode := range []string{"normal", "fragment", "partial", "deadline", "compete"} {
			name := "client"
			if side == ws.StateServerSide {
				name = "server"
			}
			t.Run(name+"/"+mode, func(t *testing.T) {
				raw, peer := net.Pipe()
				defer peer.Close()
				_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
				base := &reviewRaw{Conn: raw, failDeadline: mode == "deadline"}
				c := NewConn(base, nil, side)
				defer c.Close()
				send := func(f ws.Frame) error {
					if side == ws.StateServerSide {
						f = ws.MaskFrameInPlace(f)
					}
					return ws.WriteFrame(peer, f)
				}
				var w chan error
				if mode == "partial" || mode == "deadline" {
					w = make(chan error, 1)
					go func() { _, e := c.Write([]byte("partial data")); w <- e }()
					if _, e := ws.ReadHeader(peer); e != nil {
						t.Fatal(e)
					}
					if _, e := io.ReadFull(peer, make([]byte, 1)); e != nil {
						t.Fatal(e)
					}
				}
				wire := make(chan []byte, 1)
				go func() {
					if mode == "fragment" {
						_ = send(ws.NewFrame(ws.OpBinary, false, []byte("x")))
					}
					_ = send(ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, "")))
					b, _ := io.ReadAll(peer)
					wire <- b
				}()
				b := make([]byte, 16)
				if mode == "fragment" {
					if n, e := c.Read(b); n != 1 || e != nil || b[0] != 'x' {
						t.Fatalf("fragment %d %v", n, e)
					}
				}
				if mode == "compete" {
					go c.Close()
				}
				n, err := c.Read(b)
				if n != 0 || err == nil || mode != "compete" && !errors.Is(err, io.EOF) {
					t.Fatalf("terminal %d %v", n, err)
				}
				if w != nil && <-w == nil {
					t.Fatal("blocked write succeeded")
				}
				if _, e := c.Write(b); !errors.Is(e, net.ErrClosed) {
					t.Fatalf("write after close %v", e)
				}
				if n, e := c.Read(b); n != 0 || e == nil {
					t.Fatalf("read after close %d %v", n, e)
				}
				_ = c.Close()
				_ = c.Close()
				if base.closes.Load() != 1 {
					t.Fatalf("raw closes %d", base.closes.Load())
				}
				data := <-wire
				if w != nil || mode == "compete" {
					if w != nil && len(data) != 0 {
						t.Fatalf("bytes after partial write: %x", data)
					}
					if len(data) == 0 {
						return
					}
				}
				r := bytes.NewReader(data)
				f, e := ws.ReadFrame(r)
				if e != nil || r.Len() != 0 || f.Header.OpCode != ws.OpClose || f.Header.Masked != (side == ws.StateClientSide) {
					t.Fatalf("wire %x err %v", data, e)
				}
				if f.Header.Masked {
					f = ws.UnmaskFrameInPlace(f)
				}
				if code, _ := ws.ParseCloseFrameData(f.Payload); code != ws.StatusNormalClosure {
					t.Fatalf("code %d", code)
				}
			})
		}
	}
}

// A peer that sends only the Close frame header and stalls must not keep a
// concurrent local Close waiting forever. Local Close expires the owner's
// payload read and both operations finish with one raw close.
func TestM07R4PeerCloseHeaderStallBoundedByLocalClose(t *testing.T) {
	raw, peer := net.Pipe()
	defer peer.Close()
	base := &reviewRaw{Conn: raw}
	c := NewConn(base, nil, ws.StateClientSide)
	defer c.Close()
	_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
	readDone := make(chan error, 1)
	go func() {
		_, err := c.Read(make([]byte, 16))
		readDone <- err
	}()
	frame := ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, ""))
	// Only the header reaches the wrapper; the two payload bytes are withheld.
	if err := ws.WriteHeader(peer, frame.Header); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	closeDone := make(chan error, 1)
	go func() { closeDone <- c.Close() }()
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		t.Fatal("local Close stayed blocked behind stalled peer Close payload")
	}
	select {
	case <-readDone:
	case <-time.After(time.Second):
		t.Fatal("Read stayed blocked behind stalled peer Close payload")
	}
	if got := base.closes.Load(); got != 1 {
		t.Fatalf("raw closes=%d, want 1", got)
	}
}
