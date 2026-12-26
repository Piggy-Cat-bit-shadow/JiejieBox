package v2raywebsocket

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/ws"
)

func TestM07R2PartialFrameMustAbortInsteadOfAppendingClose(t *testing.T) {
	for _, mode := range []string{"Write", "WriteBuffer"} {
		t.Run(mode, func(t *testing.T) {
			client, peer := net.Pipe()
			defer client.Close()
			defer peer.Close()
			conn := NewConn(client, nil, ws.StateClientSide)
			writeDone := make(chan error, 1)
			go func() {
				if mode == "Write" {
					_, e := conn.Write([]byte("ordinary incomplete payload"))
					writeDone <- e
					return
				}
				b := buf.NewSize(128)
				b.Resize(16, 0)
				_, _ = b.WriteString("ordinary incomplete payload")
				writeDone <- conn.WriteBuffer(b)
			}()
			_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
			hdr, e := ws.ReadHeader(peer)
			if e != nil || hdr.OpCode != ws.OpBinary || hdr.Length <= 1 {
				t.Fatalf("data header %v err %v", hdr, e)
			}
			one := make([]byte, 1)
			if _, e = io.ReadFull(peer, one); e != nil {
				t.Fatal(e)
			}
			// The peer consumed the header and one byte of data, then stopped reading.
			closeDone := make(chan error, 1)
			go func() { closeDone <- conn.Close() }()
			select {
			case e := <-writeDone:
				if e == nil {
					t.Fatal("interrupted partial write returned success")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("partial Write stayed blocked")
			}
			// A frame prefix is already on the wire. Any graceful Close frame appended here
			// would be consumed as that binary frame's payload. The transport must abort.
			wire, e := io.ReadAll(peer)
			if e != nil {
				t.Fatal(e)
			}
			select {
			case <-closeDone:
			case <-time.After(time.Second):
				t.Fatal("Close stuck")
			}
			if len(wire) != 0 {
				t.Fatalf("partial outgoing frame followed by %d bytes instead of abort: opcode=%d", len(wire), wire[0]&15)
			}
		})
	}
}

type reviewM07NoDeadline struct {
	net.Conn
	entered chan struct{}
}

func (c *reviewM07NoDeadline) SetWriteDeadline(time.Time) error { return os.ErrInvalid }
func (c *reviewM07NoDeadline) Write(p []byte) (int, error) {
	select {
	case <-c.entered:
	default:
		close(c.entered)
	}
	return c.Conn.Write(p)
}
func TestM07R2CloseWithUnsupportedWriteDeadlineStillUnblocks(t *testing.T) {
	raw, peer := net.Pipe()
	defer raw.Close()
	defer peer.Close()
	base := &reviewM07NoDeadline{Conn: raw, entered: make(chan struct{})}
	conn := NewConn(base, nil, ws.StateClientSide)
	written := make(chan error, 1)
	go func() { _, e := conn.Write([]byte("ordinary payload")); written <- e }()
	<-base.entered
	closed := make(chan error, 1)
	go func() { closed <- conn.Close() }()
	select {
	case <-closed:
		select {
		case e := <-written:
			if e == nil {
				t.Fatal("write should fail")
			}
		case <-time.After(time.Second):
			t.Fatal("writer remained blocked")
		}
	case <-time.After(500 * time.Millisecond):
		// Free both goroutines before reporting the bounded-close failure.
		peer.Close()
		<-written
		<-closed
		t.Fatal("Close waited on writer because unsupported write-deadline was ignored")
	}
}

func TestM07R2PeerCloseOnlyOneReplyAndTerminalWrite(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	conn := NewConn(client, nil, ws.StateClientSide)
	// The peer sends a normal close and reads all client frames until socket close.
	out := make(chan []byte, 1)
	go func() {
		_ = ws.WriteFrame(peer, ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, "")))
		b, _ := io.ReadAll(peer)
		out <- b
	}()
	if _, e := conn.Read(make([]byte, 16)); !errors.Is(e, io.EOF) {
		t.Fatalf("Read close: %v", e)
	}
	_, e := conn.Write([]byte("after peer closed"))
	closeErr := conn.Close()
	if closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
		t.Log(closeErr)
	}
	wire := <-out
	if e == nil {
		t.Errorf("ordinary write accepted after peer Close acknowledgement")
	}
	rr := bytes.NewReader(wire)
	n := 0
	for rr.Len() > 0 {
		f, e := ws.ReadFrame(rr)
		if e != nil {
			t.Fatal(e)
		}
		if f.Header.OpCode == ws.OpClose {
			n++
		}
	}
	if n != 1 {
		t.Errorf("peer received %d Close replies, want one", n)
	}
}
