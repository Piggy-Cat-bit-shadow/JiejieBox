package route

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	shadowsocksProtocol "github.com/sagernet/sing-box/protocol/shadowsocks"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func open26ShadowsocksPacket(destination netip.AddrPort, payload string) *buf.Buffer {
	packet := buf.NewSize(len(payload) + 16)
	_ = M.SocksaddrSerializer.WriteAddrPort(packet, M.SocksaddrFrom(destination.Addr(), destination.Port()))
	_, _ = packet.Write([]byte(payload))
	return packet
}

func TestOpen26ShadowsocksUDPGuardsLaterDatagrams(t *testing.T) {
	outbound := &open26Outbound{tag: "open26-out"}
	router := open26Router(t, outbound, f2RejectAddresses(t))
	created, err := shadowsocksProtocol.NewInbound(
		context.Background(), router,
		log.NewNOPFactory().NewLogger("open26-shadowsocks"), "open26-shadowsocks",
		option.ShadowsocksInboundOptions{Method: "none"},
	)
	require.NoError(t, err)
	packetInbound, ok := created.(interface {
		NewPacket(*buf.Buffer, M.Socksaddr)
	})
	require.True(t, ok)
	source := M.ParseSocksaddr("198.51.100.1:40000")
	allowed := netip.MustParseAddrPort("203.0.113.10:53")
	rejected := netip.MustParseAddrPort("10.0.0.5:53")

	packetInbound.NewPacket(open26ShadowsocksPacket(allowed, "allowed"), source)
	require.Eventually(t, func() bool {
		destinations, _ := outbound.record()
		return len(destinations) >= 1
	}, 3*time.Second, 10*time.Millisecond, "the allowed first datagram must reach the outbound")
	packetInbound.NewPacket(open26ShadowsocksPacket(rejected, "rejected-internal"), source)
	time.Sleep(200 * time.Millisecond)
	destinations, payloads := outbound.record()
	require.Equal(t, []M.Socksaddr{
		M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 53),
	}, destinations, "a later datagram to a rule-rejected destination must be dropped")
	require.Equal(t, []string{"allowed"}, payloads)
}
