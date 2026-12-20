package trojan

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// Read may legally return fewer bytes than requested on a stream socket.
// A Trojan password hash arriving in several TCP segments is still the same
// 56-byte key.  Do not turn transport fragmentation into a fallback request.
func TestRound26TrojanFragmentedPasswordHash(t *testing.T) {
	key := Key("round26-trojan-password")
	var request bytes.Buffer
	request.Write(key[:])
	request.WriteString("\r\n")
	request.WriteByte(CommandTCP)
	if err := M.SocksaddrSerializer.WriteAddrPort(&request, M.ParseSocksaddr("127.0.0.1:443")); err != nil {
		t.Fatal(err)
	}
	request.WriteString("\r\n")

	handler := &round26Handler{}
	fallback := &round26Handler{}
	service := NewService[int](handler, fallback, nil)
	if err := service.UpdateUsers([]int{1}, []string{"round26-trojan-password"}); err != nil {
		t.Fatal(err)
	}

	err := service.NewConnection(
		context.Background(),
		&round26FragmentedConn{Reader: bytes.NewReader(request.Bytes()), maxRead: 1},
		M.ParseSocksaddr("192.0.2.1:10000"),
		nil,
	)
	if err != nil {
		t.Fatalf("valid fragmented request rejected: %v", err)
	}
	if !handler.called {
		t.Fatalf("valid fragmented request was misclassified as fallback")
	}
	if fallback.called {
		t.Fatalf("valid fragmented request reached fallback")
	}
}

type round26Handler struct {
	called bool
}

func (h *round26Handler) NewConnectionEx(context.Context, net.Conn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc) {
	h.called = true
}

func (h *round26Handler) NewPacketConnectionEx(context.Context, N.PacketConn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc) {
	h.called = true
}

func (h *round26Handler) NewPacket(_ *buf.Buffer, _ M.Socksaddr) {
	h.called = true
}

type round26FragmentedConn struct {
	*bytes.Reader
	maxRead int
}

func (c *round26FragmentedConn) Read(p []byte) (int, error) {
	if len(p) > c.maxRead {
		p = p[:c.maxRead]
	}
	return c.Reader.Read(p)
}

func (c *round26FragmentedConn) Write(p []byte) (int, error)      { return io.Discard.Write(p) }
func (c *round26FragmentedConn) Close() error                     { return nil }
func (c *round26FragmentedConn) LocalAddr() net.Addr              { return round26Addr("local") }
func (c *round26FragmentedConn) RemoteAddr() net.Addr             { return round26Addr("remote") }
func (c *round26FragmentedConn) SetDeadline(time.Time) error      { return nil }
func (c *round26FragmentedConn) SetReadDeadline(time.Time) error  { return nil }
func (c *round26FragmentedConn) SetWriteDeadline(time.Time) error { return nil }

type round26Addr string

func (a round26Addr) Network() string { return "tcp" }
func (a round26Addr) String() string  { return string(a) }
