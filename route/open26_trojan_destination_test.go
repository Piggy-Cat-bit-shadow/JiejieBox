package route

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/trojan"
	trojantransport "github.com/sagernet/sing-box/transport/trojan"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func open26AppendSOCKS5Address(buffer *bytes.Buffer, destination netip.AddrPort) {
	buffer.WriteByte(0x01)
	address := destination.Addr().As4()
	buffer.Write(address[:])
	var port [2]byte
	binary.BigEndian.PutUint16(port[:], destination.Port())
	buffer.Write(port[:])
}

func TestOpen26TrojanUDPGuardsLaterDatagrams(t *testing.T) {
	allowed := netip.MustParseAddrPort("203.0.113.10:53")
	rejected := netip.MustParseAddrPort("10.0.0.5:53")
	outbound := &open26Outbound{tag: "open26-out"}
	router := open26Router(t, outbound, f2RejectAddresses(t))
	created, err := trojan.NewInbound(
		context.Background(), router,
		log.NewNOPFactory().NewLogger("open26-trojan"), "open26-trojan",
		option.TrojanInboundOptions{Users: []option.TrojanUser{{Name: "u", Password: "p"}}},
	)
	require.NoError(t, err)
	packetInbound, ok := created.(interface {
		NewConnection(context.Context, net.Conn, adapter.InboundContext, N.CloseHandlerFunc)
	})
	require.True(t, ok)

	var request bytes.Buffer
	key := trojantransport.Key("p")
	request.Write(key[:])
	request.WriteString("\r\n")
	request.WriteByte(3) // UDP ASSOCIATE
	open26AppendSOCKS5Address(&request, allowed)
	request.WriteString("\r\n")
	for _, packet := range []struct {
		destination netip.AddrPort
		payload     string
	}{{allowed, "allowed"}, {rejected, "rejected-internal"}} {
		open26AppendSOCKS5Address(&request, packet.destination)
		var length [2]byte
		binary.BigEndian.PutUint16(length[:], uint16(len(packet.payload)))
		request.Write(length[:])
		request.WriteString("\r\n")
		request.WriteString(packet.payload)
	}

	client, server := net.Pipe()
	go func() {
		_, _ = client.Write(request.Bytes())
		_ = client.Close()
	}()
	packetInbound.NewConnection(
		context.Background(), server,
		adapter.InboundContext{Source: M.ParseSocksaddr("198.51.100.1:40000")}, nil,
	)
	destinations, payloads := outbound.record()
	require.Equal(t, []M.Socksaddr{
		M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 53),
	}, destinations, "a later datagram to a rule-rejected destination must be dropped")
	require.Equal(t, []string{"allowed"}, payloads)
}
