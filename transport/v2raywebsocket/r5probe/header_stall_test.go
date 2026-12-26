package probe

import (
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	websocket "github.com/sagernet/sing-box/transport/v2raywebsocket"
	"github.com/sagernet/ws"
)

type observedConn struct {
	net.Conn
	beforeRead, interrupt, armed chan struct{}
	mode                         string
	closes                       atomic.Int32
}

func (c *observedConn) Close() error {
	c.closes.Add(1)
	return c.Conn.Close()
}

func (c *observedConn) SetWriteDeadline(d time.Time) error {
	err := c.Conn.SetWriteDeadline(d)
	if c.mode == "early" && !d.After(time.Now()) {
		close(c.beforeRead)
		<-c.interrupt
	}
	return err
}

func (c *observedConn) SetReadDeadline(d time.Time) error {
	if d.After(time.Now()) {
		if c.mode == "armFailure" {
			return os.ErrInvalid
		}
		err := c.Conn.SetReadDeadline(d)
		close(c.armed)
		return err
	}
	if c.mode == "interruptFailure" {
		return os.ErrInvalid
	}
	err := c.Conn.SetReadDeadline(d)
	close(c.interrupt)
	return err
}

func TestHeaderStall(t *testing.T) {
	for _, side := range []ws.State{ws.StateClientSide, ws.StateServerSide} {
		name := "client"
		if side == ws.StateServerSide {
			name = "server"
		}
		for _, mode := range []string{"late", "armFailure", "early", "interruptFailure"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				raw, peer := net.Pipe()
				defer peer.Close()
				defer raw.Close()
				base := &observedConn{Conn: raw, mode: mode, beforeRead: make(chan struct{}), interrupt: make(chan struct{}), armed: make(chan struct{})}
				c := websocket.NewConn(base, nil, side)
				readDone := make(chan error, 1)
				closeDone := make(chan error, 1)
				go func() { _, err := c.Read(make([]byte, 16)); readDone <- err }()
				frame := ws.NewCloseFrame(ws.NewCloseFrameBody(ws.StatusNormalClosure, ""))
				if side == ws.StateServerSide {
					frame = ws.MaskFrameInPlace(frame)
				}
				if err := ws.WriteHeader(peer, frame.Header); err != nil {
					t.Fatal(err)
				}
				switch mode {
				case "early":
					<-base.beforeRead
				case "armFailure":
					<-readDone
					_ = c.Close()
					if base.closes.Load() != 1 {
						t.Fatalf("raw closes=%d, want 1", base.closes.Load())
					}
					return
				default:
					<-base.armed
				}
				go func() { closeDone <- c.Close() }()
				timer := time.NewTimer(time.Second)
				defer timer.Stop()
				for readDone != nil || closeDone != nil {
					select {
					case <-readDone:
						readDone = nil
					case <-closeDone:
						closeDone = nil
					case <-timer.C:
						t.Fatalf("want Read and Close finished within 1s, raw closes=1; got Read pending=%v Close pending=%v raw closes=%d", readDone != nil, closeDone != nil, base.closes.Load())
					}
				}
				if base.closes.Load() != 1 {
					t.Fatalf("raw closes=%d, want 1", base.closes.Load())
				}
			})
		}
	}
}
