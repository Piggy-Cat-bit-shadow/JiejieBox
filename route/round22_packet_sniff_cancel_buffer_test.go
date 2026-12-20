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
}

func newCancelBlockedPacketConn() *cancelBlockedPacketConn {
	return &cancelBlockedPacketConn{
		readStarted: make(chan struct{}),
		readDone:    make(chan struct{}),
		closed:      make(chan struct{}),
	}
}

func (c *cancelBlockedPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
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

// countingBufAllocator observes a buffer genuinely returned to the pool without
// reading the released Buffer's fields from another goroutine (which would be a
// test-side race).
type countingBufAllocator struct {
	base buf.Allocator
	puts atomic.Int32
}

func (a *countingBufAllocator) Get(size int) []byte { return a.base.Get(size) }
func (a *countingBufAllocator) Put(data []byte) error {
	a.puts.Add(1)
	return a.base.Put(data)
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

	allocator := &countingBufAllocator{base: buf.DefaultAllocator}
	before := allocator.puts.Load()
	buf.DefaultAllocator = allocator
	defer func() { buf.DefaultAllocator = allocator.base }()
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
	deadline := time.Now().Add(2 * time.Second)
	for allocator.puts.Load() == before {
		if time.Now().After(deadline) {
			t.Fatal("the cancelled sniff's read buffer was not returned to the buffer allocator")
		}
		time.Sleep(time.Millisecond)
	}
}
