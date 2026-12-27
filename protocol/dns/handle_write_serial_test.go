package dns

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	mDNS "github.com/miekg/dns"
)

// These tests replay the server half of LX SPEC-157 against deterministic
// local fakes. A stream DNS connection may be a proxy stream whose first Write
// also emits a protocol header (sing-mux / sing-vmess). The response writes of
// one connection therefore must never overlap.

// r215Router answers synchronously, so each accepted query immediately starts
// its own writeStreamResponse goroutine, as the async DNS router does.
type r215Router struct {
	adapter.DNSRouter
}

func (r *r215Router) ExchangeAsync(_ context.Context, message *mDNS.Msg, _ adapter.DNSQueryOptions, callback func(response *mDNS.Msg, err error)) {
	response := new(mDNS.Msg)
	response.SetReply(message)
	response.RecursionAvailable = true
	if len(message.Question) > 0 {
		response.Answer = append(response.Answer, &mDNS.A{
			Hdr: mDNS.RR_Header{
				Name:   message.Question[0].Name,
				Rrtype: mDNS.TypeA,
				Class:  mDNS.ClassINET,
				Ttl:    60,
			},
			A: net.IPv4(192, 0, 2, 1),
		})
	}
	callback(response, nil)
}

func r215QueryFrames(t *testing.T, names ...string) []byte {
	t.Helper()
	var frames []byte
	for _, name := range names {
		message := new(mDNS.Msg)
		message.SetQuestion(name, mDNS.TypeA)
		raw, err := message.Pack()
		if err != nil {
			t.Fatal(err)
		}
		frame := make([]byte, 2+len(raw))
		binary.BigEndian.PutUint16(frame[:2], uint16(len(raw)))
		copy(frame[2:], raw)
		frames = append(frames, frame...)
	}
	return frames
}

// r215RawConn is the bottom connection. Its Write deliberately blocks the
// first writer until a second writer enters, so overlap is observed
// deterministically instead of depending on scheduler timing. A serialized
// caller simply waits out the bounded hold window.
type r215RawConn struct {
	net.Conn

	mu         sync.Mutex
	readBytes  []byte
	readOffset int
	writeBytes bytes.Buffer

	active          int32
	maxActive       int32
	writesCompleted int32

	secondSeen chan struct{}
	secondOnce sync.Once
	hold       time.Duration
	closed     atomic.Bool
}

func newR215RawConn(frames []byte) *r215RawConn {
	return &r215RawConn{
		readBytes:  frames,
		secondSeen: make(chan struct{}),
		hold:       200 * time.Millisecond,
	}
}

func (c *r215RawConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.readOffset >= len(c.readBytes) {
		return 0, io.EOF
	}
	n := copy(p, c.readBytes[c.readOffset:])
	c.readOffset += n
	return n, nil
}

func (c *r215RawConn) Write(p []byte) (int, error) {
	active := atomic.AddInt32(&c.active, 1)
	for {
		max := atomic.LoadInt32(&c.maxActive)
		if active <= max || atomic.CompareAndSwapInt32(&c.maxActive, max, active) {
			break
		}
	}
	if active == 1 {
		timer := time.NewTimer(c.hold)
		select {
		case <-c.secondSeen:
		case <-timer.C:
		}
		timer.Stop()
	} else {
		c.secondOnce.Do(func() { close(c.secondSeen) })
	}
	c.mu.Lock()
	c.writeBytes.Write(p)
	c.mu.Unlock()
	atomic.AddInt32(&c.active, -1)
	atomic.AddInt32(&c.writesCompleted, 1)
	return len(p), nil
}

func (c *r215RawConn) Close() error {
	c.closed.Store(true)
	return nil
}

func (c *r215RawConn) SetDeadline(time.Time) error      { return nil }
func (c *r215RawConn) SetReadDeadline(time.Time) error  { return nil }
func (c *r215RawConn) SetWriteDeadline(time.Time) error { return nil }

func (c *r215RawConn) written() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.writeBytes.Bytes()...)
}

// r215LazyHeaderConn mirrors sing-mux's serverConn.Write at the pinned
// dependency: it checks responseWritten, writes the status byte together with
// the payload, and only sets the flag after the Write returned. Two overlapping
// first Writes therefore each prepend the status byte.
type r215LazyHeaderConn struct {
	net.Conn

	mu      sync.Mutex
	written bool
	headers int
}

func (c *r215LazyHeaderConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	written := c.written
	c.mu.Unlock()
	if written {
		return c.Conn.Write(p)
	}
	frame := make([]byte, 1+len(p))
	copy(frame[1:], p)
	n, err := c.Conn.Write(frame)
	c.mu.Lock()
	c.headers++
	if err == nil && n == len(frame) {
		c.written = true
	}
	c.mu.Unlock()
	if err != nil {
		return 0, err
	}
	if n != len(frame) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

func r215RunConnection(t *testing.T, conn net.Conn, raw *r215RawConn) {
	t.Helper()
	closed := make(chan error, 1)
	outbound := &Outbound{router: &r215Router{}}
	go func() {
		outbound.NewConnection(context.Background(), conn, adapter.InboundContext{}, func(err error) {
			closed <- err
		})
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("NewConnection did not return after the framed queries ended")
	}
	deadline := time.Now().Add(5 * time.Second)
	for atomic.LoadInt32(&raw.writesCompleted) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("only %d of 2 responses were written", atomic.LoadInt32(&raw.writesCompleted))
		}
		time.Sleep(time.Millisecond)
	}
}

// TestR215StreamDNSResponseWritesSerialized is the direct concurrent-write
// probe. Without a per-connection serialization the two response writes are
// simultaneously in flight (maxActive == 2).
func TestR215StreamDNSResponseWritesSerialized(t *testing.T) {
	raw := newR215RawConn(r215QueryFrames(t, "one.example.", "two.example."))
	r215RunConnection(t, raw, raw)
	if max := atomic.LoadInt32(&raw.maxActive); max != 1 {
		t.Fatalf("two responses wrote concurrently: max active writes = %d", max)
	}
}

// TestR215StreamDNSLazyFirstWriteSingleHeader is the observable consequence:
// on a sing-mux style first-write-header connection, two overlapping first
// writes each emit the status byte and the recorded stream is no longer two
// valid DNS frames.
func TestR215StreamDNSLazyFirstWriteSingleHeader(t *testing.T) {
	raw := newR215RawConn(r215QueryFrames(t, "one.example.", "two.example."))
	conn := &r215LazyHeaderConn{Conn: raw}
	r215RunConnection(t, conn, raw)

	conn.mu.Lock()
	headers := conn.headers
	conn.mu.Unlock()
	if headers != 1 {
		t.Fatalf("first-write header was emitted %d times, want exactly once", headers)
	}

	recorded := raw.written()
	if len(recorded) == 0 || recorded[0] != 0 {
		t.Fatalf("stream does not start with one mux success status byte: %x", recorded)
	}
	reader := bytes.NewReader(recorded[1:])
	var names []string
	for reader.Len() > 0 {
		var length uint16
		if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
			t.Fatalf("reading DNS frame length: %v", err)
		}
		if length == 0 {
			t.Fatalf("zero-length DNS frame (short read) after %d frames: %x", len(names), recorded)
		}
		body := make([]byte, int(length))
		if _, err := io.ReadFull(reader, body); err != nil {
			t.Fatalf("reading DNS frame body: %v", err)
		}
		var message mDNS.Msg
		if err := message.Unpack(body); err != nil {
			t.Fatalf("unpacking DNS frame %d: %v", len(names), err)
		}
		if len(message.Question) > 0 {
			names = append(names, message.Question[0].Name)
		}
	}
	if len(names) != 2 || ((names[0] != "one.example." || names[1] != "two.example.") &&
		(names[0] != "two.example." || names[1] != "one.example.")) {
		t.Fatalf("recorded stream frames = %v, want both questions in either order", names)
	}
}
