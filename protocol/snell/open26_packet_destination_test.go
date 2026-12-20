package snell

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type open26CaptureRouter struct {
	adapter.ConnectionRouterEx
	captured chan adapter.InboundContext
}

func (r *open26CaptureRouter) RoutePacketConnectionEx(_ context.Context, conn N.PacketConn, metadata adapter.InboundContext, _ N.CloseHandlerFunc) {
	r.captured <- metadata
	_ = conn.Close()
}

type open26StubPacketConn struct{}

func (open26StubPacketConn) ReadPacket(*buf.Buffer) (M.Socksaddr, error) {
	return M.Socksaddr{}, net.ErrClosed
}
func (open26StubPacketConn) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	buffer.Release()
	return nil
}
func (open26StubPacketConn) Close() error                     { return nil }
func (open26StubPacketConn) LocalAddr() net.Addr              { return &net.UDPAddr{} }
func (open26StubPacketConn) SetDeadline(time.Time) error      { return nil }
func (open26StubPacketConn) SetReadDeadline(time.Time) error  { return nil }
func (open26StubPacketConn) SetWriteDeadline(time.Time) error { return nil }

func TestOpen26SnellPacketConnectionDeclaresPerDatagramDestinations(t *testing.T) {
	router := &open26CaptureRouter{captured: make(chan adapter.InboundContext, 1)}
	handler := &Inbound{
		Adapter: inbound.NewAdapter(C.TypeSnell, "open26-snell"),
		router:  router,
		logger:  log.NewNOPFactory().NewLogger("open26-snell"),
	}
	handler.newPacketConnection(
		context.Background(), open26StubPacketConn{},
		adapter.InboundContext{Destination: M.ParseSocksaddr("203.0.113.10:53")}, nil,
	)
	metadata := <-router.captured
	require.True(t, metadata.UoTDatagramDestinations)
}
