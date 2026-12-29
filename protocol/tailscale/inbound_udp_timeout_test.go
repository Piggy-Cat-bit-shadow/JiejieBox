//go:build with_tailscale

package tailscale

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/tailscale/net/tsaddr"

	"github.com/stretchr/testify/require"
)

type b329MetadataRouter struct {
	adapter.Router
	calls    int
	conn     N.PacketConn
	metadata adapter.InboundContext
}

func (r *b329MetadataRouter) RoutePacketConnectionEx(_ context.Context, conn N.PacketConn, metadata adapter.InboundContext, _ N.CloseHandlerFunc) {
	r.calls++
	r.conn = conn
	r.metadata = metadata
}

type b329PacketConn struct {
	N.PacketConn
}

func (*b329PacketConn) Close() error                    { return nil }
func (*b329PacketConn) SetReadDeadline(time.Time) error { return nil }

func TestTailscalePacketInboundCarriesConfiguredUDPTimeout(t *testing.T) {
	timeout := 7 * time.Second
	router := &b329MetadataRouter{}
	ep := &Endpoint{
		Adapter:    endpoint.NewAdapter(C.TypeTailscale, "tailscale-in", []string{N.NetworkUDP}, nil),
		ctx:        context.Background(),
		router:     router,
		logger:     log.NewNOPFactory().NewLogger("tailscale-udp-timeout-test"),
		udpTimeout: timeout,
	}
	// A Tailscale "via" destination avoids needing a live tsnet server in this unit test.
	via, err := tsaddr.MapVia(1, netip.MustParsePrefix("203.0.113.10/32"))
	require.NoError(t, err)
	source := M.SocksaddrFrom(netip.MustParseAddr("100.64.0.2"), 40000)
	destination := M.SocksaddrFrom(via.Addr(), 5353)
	ep.NewPacketConnectionEx(context.Background(), &b329PacketConn{}, source, destination, nil)
	require.Equal(t, 1, router.calls)
	require.Equal(t, timeout, router.metadata.InboundUDPTimeout)
	require.Equal(t, "tailscale-in", router.metadata.Inbound)
	require.Equal(t, C.TypeTailscale, router.metadata.InboundType)
	timedConn, ok := router.conn.(interface{ Timeout() time.Duration })
	require.True(t, ok, "packet connection must retain its inbound timeout")
	require.Equal(t, timeout, timedConn.Timeout())
}

func TestTailcatPacketInboundCarriesDefaultUDPTimeout(t *testing.T) {
	router := &b329MetadataRouter{}
	tailcat := &TailcatInbound{
		Adapter: inbound.NewAdapter(C.TypeTailcat, "tailcat-in"),
		ctx:     context.Background(),
		router:  router,
		logger:  log.NewNOPFactory().NewLogger("tailcat-udp-timeout-test"),
	}
	tailcat.node.Store(&tailcatNode{})
	source := M.SocksaddrFrom(netip.MustParseAddr("100.64.0.3"), 40001)
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.20"), 5353)
	tailcat.NewPacketConnectionEx(context.Background(), &b329PacketConn{}, source, destination, nil)
	require.Equal(t, 1, router.calls)
	require.Equal(t, C.UDPTimeout, router.metadata.InboundUDPTimeout)
	require.Equal(t, "tailcat-in", router.metadata.Inbound)
	require.Equal(t, C.TypeTailcat, router.metadata.InboundType)
}
