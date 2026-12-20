package route

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// cancelBlockedPacketConn blocks the sniff's extra ReadPacket until the caller
// cancels the sniff context. Close is what releases that read, exactly as a real
// inbound's Close does.
type cancelBlockedPacketConn struct {
	readStarted chan struct{}
	readDone    chan struct{}
	closed      chan struct{}
	closeOnce   sync.Once
	observed    atomic.Pointer[buf.Buffer]
}

func newCancelBlockedPacketConn() *cancelBlockedPacketConn {
	return &cancelBlockedPacketConn{
		readStarted: make(chan struct{}),
		readDone:    make(chan struct{}),
		closed:      make(chan struct{}),
	}
}

func (c *cancelBlockedPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	c.observed.Store(buffer)
	close(c.readStarted)
	<-c.closed
	close(c.readDone)
	return M.Socksaddr{}, net.ErrClosed
}

func (c *cancelBlockedPacketConn) WritePacket(*buf.Buffer, M.Socksaddr) error { return nil }
func (c *cancelBlockedPacketConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}
func (c *cancelBlockedPacketConn) LocalAddr() net.Addr             { return &net.UDPAddr{} }
func (c *cancelBlockedPacketConn) SetDeadline(time.Time) error     { return nil }
func (c *cancelBlockedPacketConn) SetReadDeadline(time.Time) error { return nil }
func (c *cancelBlockedPacketConn) SetWriteDeadline(time.Time) error {
	return nil
}

// A cancel arriving while the sniff's extra datagram read is blocked used to
// return without releasing the packet buffer that read was filling. The buffer
// was returned to no pool and stayed retained for as long as the read outlived
// the context. The buffer must be released once the read observes the close.
func TestPacketSniffCancellationReleasesBlockedReadBuffer(t *testing.T) {
	router := &Router{logger: newSniffLogRecorder()}
	first := buf.NewPacket()
	_, err := first.Write([]byte("first-fragment"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	staged := N.NewPacketBuffer()
	defer N.PutPacketBuffer(staged)
	*staged = N.PacketBuffer{Buffer: first, Destination: M.ParseSocksaddrHostPort("203.0.113.9", 443)}

	conn := newCancelBlockedPacketConn()
	metadata := adapter.InboundContext{Destination: M.ParseSocksaddrHostPort("203.0.113.9", 443)}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, packetBuffers, fatalErr := router.actionSniff(
			ctx, &metadata, &rule.RuleActionSniff{PacketSniffers: fragmentedSniffers()},
			nil, conn, nil, []*N.PacketBuffer{staged},
		)
		if len(packetBuffers) != 0 {
			N.ReleaseMultiPacketBuffer(packetBuffers)
		}
		result <- fatalErr
	}()
	select {
	case <-conn.readStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the sniff never started its extra datagram read")
	}
	cancel()
	select {
	case err := <-result:
		if err != context.Canceled {
			t.Fatalf("actionSniff error=%v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the cancelled sniff did not return")
	}
	select {
	case <-conn.readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the cancelled sniff did not release the blocked read")
	}
	readBuffer := conn.observed.Load()
	if readBuffer == nil {
		t.Fatal("the blocking read received no buffer")
	}
	deadline := time.Now().Add(2 * time.Second)
	for readBuffer.Cap() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the cancelled sniff's read buffer was not released: capacity=%d", readBuffer.Cap())
		}
		time.Sleep(time.Millisecond)
	}
}
