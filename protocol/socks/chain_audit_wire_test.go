package socks

import (
	"context"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
	"net/netip"
	"testing"
)

func TestChainAuditOwnedPacketWire(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.50"))
	dst := M.ParseSocksaddr("owned.example:53")
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"owned.example"}, h.lookups)
	_, err = conn.WriteTo([]byte("probe"), dst.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, "203.0.113.50", got.host, "ownership must apply to the datagram wire destination")
}
