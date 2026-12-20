package trojan

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

// A short prefix whose bytes are all legal lowercase hex must be treated the same
// whether or not it happens to match a configured hash. The original round26 patch
// waited for the rest of the 56-byte hash only on a prefix match, giving an attacker
// a connection-level oracle to recover the credential hash one hex nibble at a time.
// A prefix containing a non-hex byte cannot begin any Trojan key and may fall back
// immediately.
func TestRound26TrojanShortPrefixDoesNotRevealTheKey(t *testing.T) {
	const password = "round26-trojan-password"
	key := Key(password)

	service := NewService[int](&round26Handler{}, &round26Handler{}, nil)
	if err := service.UpdateUsers([]int{1}, []string{password}); err != nil {
		t.Fatal(err)
	}

	newProbe := func(prefix []byte) *round26ProbeConn {
		return &round26ProbeConn{prefix: prefix}
	}

	matching := newProbe(key[:1])
	if err := service.NewConnection(context.Background(), matching, M.ParseSocksaddr("192.0.2.1:10000"), nil); err != nil {
		t.Fatal(err)
	}
	if matching.reads < 2 {
		t.Fatalf("a matching hex prefix did not wait for the full hash: reads=%d", matching.reads)
	}

	otherHex := byte('0')
	if otherHex == key[0] {
		otherHex = '1'
	}
	nonMatchingHex := newProbe([]byte{otherHex})
	if err := service.NewConnection(context.Background(), nonMatchingHex, M.ParseSocksaddr("192.0.2.1:10000"), nil); err != nil {
		t.Fatal(err)
	}
	if nonMatchingHex.reads < 2 {
		t.Fatalf("a non-matching hex prefix fell back without waiting (prefix oracle): reads=%d", nonMatchingHex.reads)
	}

	nonHex := newProbe([]byte("G"))
	if err := service.NewConnection(context.Background(), nonHex, M.ParseSocksaddr("192.0.2.1:10000"), nil); err != nil {
		t.Fatal(err)
	}
	if nonHex.reads != 1 {
		t.Fatalf("a non-hex prefix cannot be a Trojan key and must fall back immediately: reads=%d", nonHex.reads)
	}
}

type round26ProbeConn struct {
	prefix    []byte
	delivered bool
	reads     int
}

func (c *round26ProbeConn) Read(p []byte) (int, error) {
	c.reads++
	if !c.delivered {
		c.delivered = true
		return copy(p, c.prefix), nil
	}
	return 0, io.EOF
}
func (c *round26ProbeConn) Write(p []byte) (int, error)      { return io.Discard.Write(p) }
func (c *round26ProbeConn) Close() error                     { return nil }
func (c *round26ProbeConn) LocalAddr() net.Addr              { return round26Addr("local") }
func (c *round26ProbeConn) RemoteAddr() net.Addr             { return round26Addr("remote") }
func (c *round26ProbeConn) SetDeadline(time.Time) error      { return nil }
func (c *round26ProbeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *round26ProbeConn) SetWriteDeadline(time.Time) error { return nil }
