package shadowsocks

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	inboundadapter "github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/auth"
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

func (r *open26CaptureRouter) RoutePacketConnection(_ context.Context, conn N.PacketConn, metadata adapter.InboundContext) error {
	r.captured <- metadata
	_ = conn.Close()
	return nil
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

func open26TestListener(ctx context.Context, logger log.ContextLogger) *listener.Listener {
	return listener.New(listener.Options{Context: ctx, Logger: logger})
}

func TestOpen26ShadowsocksPacketConnectionsDeclarePerDatagramDestinations(t *testing.T) {
	ctx := context.Background()
	logger := log.NewNOPFactory().NewLogger("open26-shadowsocks")
	destination := adapter.InboundContext{Destination: M.ParseSocksaddr("203.0.113.10:53")}

	t.Run("base", func(t *testing.T) {
		router := &open26CaptureRouter{captured: make(chan adapter.InboundContext, 1)}
		handler := &Inbound{
			Adapter:  inboundadapter.NewAdapter("shadowsocks", "open26-ss"),
			ctx:      ctx,
			router:   router,
			logger:   logger,
			listener: open26TestListener(ctx, logger),
		}
		require.NoError(t, handler.newPacketConnection(ctx, open26StubPacketConn{}, destination))
		require.True(t, (<-router.captured).UoTDatagramDestinations)
	})

	t.Run("multi", func(t *testing.T) {
		router := &open26CaptureRouter{captured: make(chan adapter.InboundContext, 1)}
		handler := &MultiInbound{
			Adapter:  inboundadapter.NewAdapter("shadowsocks", "open26-ss-multi"),
			ctx:      ctx,
			router:   router,
			logger:   logger,
			listener: open26TestListener(ctx, logger),
			users:    []option.ShadowsocksUser{{Name: "u", Password: "p"}},
		}
		require.NoError(t, handler.newPacketConnection(
			auth.ContextWithUser(ctx, 0), open26StubPacketConn{}, destination,
		))
		require.True(t, (<-router.captured).UoTDatagramDestinations)
	})

	t.Run("relay", func(t *testing.T) {
		router := &open26CaptureRouter{captured: make(chan adapter.InboundContext, 1)}
		handler := &RelayInbound{
			Adapter:      inboundadapter.NewAdapter("shadowsocks", "open26-ss-relay"),
			ctx:          ctx,
			router:       router,
			logger:       logger,
			listener:     open26TestListener(ctx, logger),
			destinations: []option.ShadowsocksDestination{{Name: "relay"}},
		}
		require.NoError(t, handler.newPacketConnection(
			auth.ContextWithUser(ctx, 0), open26StubPacketConn{}, destination,
		))
		require.True(t, (<-router.captured).UoTDatagramDestinations)
	})
}
