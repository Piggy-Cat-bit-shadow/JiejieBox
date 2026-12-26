package v2raywebsocket

import (
	"bytes"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/ws"
)

type m07SignalRaw struct {
	net.Conn
	entered chan struct{}
	once    sync.Once
}

func (c *m07SignalRaw) Write(p []byte) (int, error) {
	c.once.Do(func() { close(c.entered) })
	return c.Conn.Write(p)
}

// TestM07WebsocketCloseRejectsWritesAndReleasesBuffer covers the lifecycle after
// termination: new Write / WriteBuffer calls are rejected without touching the
// wire, the rejected buffer is still released, and repeated Close is harmless.
func TestM07WebsocketCloseRejectsWritesAndReleasesBuffer(t *testing.T) {
	client, peer := net.Pipe()
	defer peer.Close()
	conn := NewConn(client, nil, ws.StateClientSide)
	drainDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, peer)
		close(drainDone)
	}()
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := conn.Write([]byte("after close")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after Close: err=%v, want net.ErrClosed", err)
	}
	buffer := buf.NewSize(32)
	_, _ = buffer.WriteString("after close buffer")
	if err := conn.WriteBuffer(buffer); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("WriteBuffer after Close: err=%v, want net.ErrClosed", err)
	}
	if buffer.Cap() != 0 {
		t.Fatalf("rejected WriteBuffer buffer was not released: Cap=%d", buffer.Cap())
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	<-drainDone
}

// TestM07WebsocketCloseInterruptsBlockedWrite checks the bounded-close path: a
// data write is blocked in the socket while EOF triggers Close. Close expires
// the in-flight write deadline, waits for that frame owner to leave, then
// writes a complete close frame and closes the raw conn.
func TestM07WebsocketCloseInterruptsBlockedWrite(t *testing.T) {
	rawClient, peer := net.Pipe()
	signalRaw := &m07SignalRaw{Conn: rawClient, entered: make(chan struct{})}
	conn := NewConn(signalRaw, nil, ws.StateClientSide)
	defer peer.Close()

	writeResult := make(chan error, 1)
	go func() {
		_, err := conn.Write([]byte("blocked payload"))
		writeResult <- err
	}()
	select {
	case <-signalRaw.entered:
	case <-time.After(time.Second):
		t.Fatal("blocked Write did not enter the raw socket")
	}

	closeResult := make(chan error, 1)
	go func() { closeResult <- conn.Close() }()

	// Close must interrupt the blocked writer via its write deadline. The peer
	// starts draining only after that writer returned, so the wire can contain
	// only the close frame (no partial data frame before it).
	select {
	case err := <-writeResult:
		if err == nil {
			t.Fatal("blocked Write returned success after Close interrupted it")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not bound the already-blocked Write")
	}
	wireCh := make(chan []byte, 1)
	go func() {
		wire, _ := io.ReadAll(peer)
		wireCh <- wire
	}()
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not finish after peer drained the close frame")
	}
	wire := <-wireCh
	frame, err := ws.ReadFrame(bytes.NewReader(wire))
	if err != nil {
		t.Fatalf("wire after bounded close is not a valid WebSocket frame: %v", err)
	}
	if frame.Header.OpCode != ws.OpClose || !frame.Header.Fin {
		t.Fatalf("first frame after bounded close: opcode=%v fin=%v, want FIN CLOSE", frame.Header.OpCode, frame.Header.Fin)
	}
	frame = ws.UnmaskFrameInPlace(frame)
	code, reason := ws.ParseCloseFrameData(frame.Payload)
	if code != ws.StatusNormalClosure || reason != "" {
		t.Fatalf("close code=%v reason=%q, want normal closure", code, reason)
	}
	if _, err := conn.Write([]byte("after close")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write after bounded close: %v", err)
	}
}
