package socks

import (
	"context"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"
	"github.com/stretchr/testify/require"
	"net"
	"net/netip"
	"testing"
	"time"
)

type chainAuditPipeDialer struct {
	N.Dialer
	conn net.Conn
}

func (d chainAuditPipeDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.conn, nil
}
func TestChainAuditOwnedUOTPacketWire(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, true, netip.MustParseAddr("203.0.113.50"))
	dst := M.ParseSocksaddr("owned.example:53")
	client, peer := net.Pipe()
	defer peer.Close()
	defer client.Close()
	_ = peer.SetDeadline(time.Now().Add(time.Second))
	_ = client.SetDeadline(time.Now().Add(time.Second))
	h.outbound.uotClient.Dialer = chainAuditPipeDialer{conn: client}
	conn, err := h.outbound.ListenPacket(context.Background(), dst)
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, []string{"owned.example"}, h.lookups)
	sent := make(chan error, 1)
	go func() { _, err := conn.WriteTo([]byte("probe"), dst.NetAddr()); sent <- err }()
	req, err := uot.ReadRequest(peer)
	require.NoError(t, err)
	require.False(t, req.IsConnect)
	require.Equal(t, "203.0.113.50:53", req.Destination.String())
	buf := make([]byte, 128)
	_, addr, err := uot.NewConn(peer, *req).ReadFrom(buf)
	require.NoError(t, err)
	require.NoError(t, <-sent)
	require.Equal(t, "203.0.113.50:53", addr.String(), "actual datagram must also use the owned address")
}
