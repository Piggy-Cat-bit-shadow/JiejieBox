package v2rayhttpupgrade

// LX14, round 2: the buffered-bytes handoff has to be exercised DETERMINISTICALLY.
//
// The socket-based test could not guarantee that the 101 and the first payload landed in the same read, so
// removing the buffered handoff would not necessarily fail it. This fixture controls reads exactly: a scripted
// connection hands the client one chunk containing the switch response AND the first payload, which is the
// only shape that puts bytes in bufio.Reader's buffer at hand-off time.
//
// With the handoff removed, the first payload is lost - and this test says so.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"net/http"
)

// scriptConn serves one scripted chunk on the first Read and then echoes writes back on subsequent reads.
type scriptConn struct {
	mu       sync.Mutex
	chunk    []byte
	read     bool
	echoed   []byte
	writeBuf []byte
	request  []byte
	// headersDone marks the point where the Upgrade request ended and the tunnel began.
	headersDone bool
}

func (c *scriptConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	if !c.read {
		c.read = true
		n := copy(p, c.chunk)
		c.chunk = c.chunk[n:]
		c.mu.Unlock()
		return n, nil
	}
	if len(c.writeBuf) > 0 {
		n := copy(p, c.writeBuf)
		c.writeBuf = c.writeBuf[n:]
		c.mu.Unlock()
		return n, nil
	}
	c.mu.Unlock()
	// EOF rather than (0, nil): a read loop must fail fast when the scripted data is exhausted, or a lost
	// payload would look like a hang instead of an assertion.
	return 0, io.EOF
}

func (c *scriptConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// The first write is the Upgrade request; only what comes after the header terminator belongs to the
	// tunnel and is echoed back.
	c.request = append(c.request, p...)
	if !c.headersDone {
		if index := bytesIndex(c.request, []byte("\r\n\r\n")); index >= 0 {
			c.headersDone = true
			remainder := c.request[index+4:]
			c.request = nil
			if len(remainder) > 0 {
				c.writeBuf = append(c.writeBuf, remainder...)
				c.echoed = append(c.echoed, remainder...)
			}
		}
		return len(p), nil
	}
	c.writeBuf = append(c.writeBuf, p...)
	c.echoed = append(c.echoed, p...)
	return len(p), nil
}

func bytesIndex(haystack, needle []byte) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func (c *scriptConn) Close() error                     { return nil }
func (c *scriptConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *scriptConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *scriptConn) SetDeadline(time.Time) error      { return nil }
func (c *scriptConn) SetReadDeadline(time.Time) error  { return nil }
func (c *scriptConn) SetWriteDeadline(time.Time) error { return nil }

type scriptedDialer struct{ conn net.Conn }

func (d *scriptedDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.conn, nil
}

func (d *scriptedDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("not used")
}

// TestTheFirstPayloadInTheSameReadAsThe101IsDelivered is the deterministic buffered-path test.
func TestTheFirstPayloadInTheSameReadAsThe101IsDelivered(t *testing.T) {
	early := []byte("EARLY")
	response := "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"
	conn := &scriptConn{chunk: append([]byte(response), early...)}

	requestURL, err := url.Parse("http://example.test/upgrade")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	client := &Client{
		dialer:     &scriptedDialer{conn: conn},
		serverAddr: M.ParseSocksaddr("127.0.0.1:443"),
		requestURL: *requestURL,
		headers:    http.Header{},
		host:       "example.test",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tunnel, err := client.DialContext(ctx)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer tunnel.Close()

	if !conn.read {
		t.Fatal("the scripted chunk was never read")
	}

	// A deadline turns "the first payload was dropped" into a fast assertion instead of a hang.
	_ = tunnel.SetReadDeadline(time.Now().Add(2 * time.Second))
	got := make([]byte, len(early))
	if _, err = io.ReadFull(tunnel, got); err != nil {
		t.Fatalf("the payload sent in the same read as the 101 was lost: %v", err)
	}
	if string(got) != string(early) {
		t.Fatalf("first payload %q, want %q", got, early)
	}

	// And the tunnel is still bidirectional.
	if _, err = tunnel.Write([]byte("PING")); err != nil {
		t.Fatalf("write: %v", err)
	}
	echo := make([]byte, 4)
	_ = tunnel.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err = io.ReadFull(tunnel, echo); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(echo) != "PING" {
		t.Fatalf("echo %q", echo)
	}
}
