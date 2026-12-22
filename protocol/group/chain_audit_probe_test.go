package group

import (
	"context"
	"errors"
	"github.com/sagernet/sing-box/adapter"
	D "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	S "github.com/sagernet/sing/protocol/socks"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"io"
	"net"
	"testing"
	"time"
)

type chainAuditMember struct {
	adapter.Outbound
	tag   string
	calls *[]string
}

func (m *chainAuditMember) Tag() string       { return m.tag }
func (m *chainAuditMember) Type() string      { return "test" }
func (m *chainAuditMember) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }
func (m *chainAuditMember) DialContext(ctx context.Context, network string, dst M.Socksaddr) (net.Conn, error) {
	*m.calls = append(*m.calls, m.tag+"/"+network)
	if network == N.NetworkUDP {
		return nil, errors.New("recorded relay selection")
	}
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_ = server.SetDeadline(time.Now().Add(time.Second))
		var greeting [3]byte
		if _, err := io.ReadFull(server, greeting[:]); err != nil {
			return
		}
		if _, err := server.Write([]byte{5, 0}); err != nil {
			return
		}
		var req [10]byte
		if _, err := io.ReadFull(server, req[:]); err != nil {
			return
		}
		_, _ = server.Write([]byte{5, 0, 0, 1, 192, 0, 2, 8, 7, 208})
	}()
	return client, nil
}
func TestChainAuditSOCKSAssociateSelection(t *testing.T) {
	var calls []string
	a := &chainAuditMember{tag: "a", calls: &calls}
	b := &chainAuditMember{tag: "b", calls: &calls}
	manager := &loadBalanceManager{members: map[string]adapter.Outbound{"a": a, "b": b}}
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)
	created, err := NewLoadBalance(ctx, nil, log.NewNOPFactory().NewLogger("audit"), "lb", option.LoadBalanceOutboundOptions{Outbounds: []string{"a", "b"}})
	require.NoError(t, err)
	g := created.(*LoadBalance)
	require.NoError(t, g.Start(adapter.StartStateStart, &adapter.Scope{}))
	t.Cleanup(func() { _ = g.Close() })
	manager.members["lb"] = g
	detour := D.NewDetour(manager, "lb", true)
	client := S.NewClient(detour, M.ParseSocksaddr("192.0.2.7:1080"), S.Version5, "", "")
	client.SetHandshakeTimeout(time.Second)
	_, err = client.ListenPacket(ctx, M.ParseSocksaddr("1.1.1.1:53"))
	require.ErrorContains(t, err, "recorded relay selection")
	require.Equal(t, []string{"a/tcp", "a/udp"}, calls, "one UDP association must use the same upstream member")
}
