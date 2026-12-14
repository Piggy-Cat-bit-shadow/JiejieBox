package ikev2

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type ikev2CaptureRouter struct {
	adapter.Router
	access      sync.Mutex
	preMatch    []adapter.InboundContext
	dns         []adapter.InboundContext
	connections []adapter.InboundContext
	packets     []adapter.InboundContext
}

func (r *ikev2CaptureRouter) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	r.access.Lock()
	r.preMatch = append(r.preMatch, metadata)
	r.access.Unlock()
	return adapter.PreMatchResult{Action: adapter.PreMatchContinue}
}

func (r *ikev2CaptureRouter) HijackDNSPacket(ctx context.Context, payload []byte, writer N.PacketWriter, metadata adapter.InboundContext) {
	r.access.Lock()
	r.dns = append(r.dns, metadata)
	r.access.Unlock()
}

func (r *ikev2CaptureRouter) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	r.access.Lock()
	r.connections = append(r.connections, metadata)
	r.access.Unlock()
}

func (r *ikev2CaptureRouter) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	r.access.Lock()
	r.packets = append(r.packets, metadata)
	r.access.Unlock()
}

func newUserDimensionServerEndpoint(router adapter.Router) *ServerEndpoint {
	return &ServerEndpoint{
		endpointBase: endpointBase{
			Adapter: endpoint.NewAdapter(C.TypeIKEv2Server, "ikev2-user-test", []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, nil),
			router:  router,
			logger:  log.NewNOPFactory().Logger(),
		},
		ctx: context.Background(),
	}
}

func TestIKEv2ServerJudgeFlowWithUserPassesAuthenticatedUserToRouter(t *testing.T) {
	router := &ikev2CaptureRouter{}
	endpoint := newUserDimensionServerEndpoint(router)
	source := netip.MustParseAddrPort("10.0.0.2:40000")
	destination := netip.MustParseAddrPort("203.0.113.10:443")

	_ = endpoint.JudgeFlowWithUser("alice", uint8(header.TCPProtocolNumber), source, destination, nil)
	_ = endpoint.JudgeFlow(uint8(header.TCPProtocolNumber), source, destination, nil)

	router.access.Lock()
	defer router.access.Unlock()
	require.Len(t, router.preMatch, 2)
	require.Equal(t, "alice", router.preMatch[0].User)
	require.Empty(t, router.preMatch[1].User)
}

func TestIKEv2ServerContextUserReachesConnectionAndDNSMetadata(t *testing.T) {
	router := &ikev2CaptureRouter{}
	endpoint := newUserDimensionServerEndpoint(router)
	source := M.SocksaddrFrom(netip.MustParseAddr("10.0.0.2"), 40000)
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443)
	ctx := auth.ContextWithUser(context.Background(), "alice")

	endpoint.NewConnectionEx(ctx, nil, source, destination, nil)
	endpoint.NewPacketConnectionEx(ctx, nil, source, destination, nil)
	endpoint.NewConnectionEx(context.Background(), nil, source, destination, nil)
	endpoint.NewDNSPacketWithUser("alice", []byte{0, 1}, source, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 53), nil)
	endpoint.NewDNSPacket([]byte{0, 1}, source, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 53), nil)

	router.access.Lock()
	defer router.access.Unlock()
	require.Len(t, router.connections, 2)
	require.Equal(t, "alice", router.connections[0].User)
	require.Empty(t, router.connections[1].User)
	require.Len(t, router.packets, 1)
	require.Equal(t, "alice", router.packets[0].User)
	require.Len(t, router.dns, 2)
	require.Equal(t, "alice", router.dns[0].User)
	require.Empty(t, router.dns[1].User)
}

func TestIKEv2ServerBuildsUserAddressPools(t *testing.T) {
	alicePrefix := netip.MustParsePrefix("10.0.0.64/26")
	server := &ServerEndpoint{
		endpointBase: endpointBase{
			logger: log.NewNOPFactory().Logger(),
		},
	}
	options := option.IKEv2ServerEndpointOptions{
		Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.0.0.1/24")},
		Users: []option.VPNServerUser{
			{Username: "alice", Password: "secret", Address: badoption.Listable[netip.Prefix]{alicePrefix}},
			{Username: "bob", Password: "secret"},
		},
	}
	serverOptions, err := server.buildServerOptions(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, map[string][]netip.Prefix{"alice": {alicePrefix}}, serverOptions.UserAddressPools)
	require.Len(t, serverOptions.Authentication.Users, 2)
	require.Equal(t, "alice", serverOptions.Authentication.Users[0].Username)
	require.Equal(t, "secret", serverOptions.Authentication.Users[1].Password)
}

func TestIKEv2ServerBuildServerOptionsRejectsInvalidUserAddressPool(t *testing.T) {
	server := &ServerEndpoint{
		endpointBase: endpointBase{
			logger: log.NewNOPFactory().Logger(),
		},
	}
	options := option.IKEv2ServerEndpointOptions{
		Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.0.0.1/24")},
		Users: []option.VPNServerUser{
			{Username: "alice", Password: "secret", Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.9.0.0/26")}},
		},
	}
	_, err := server.buildServerOptions(context.Background(), options)
	require.ErrorContains(t, err, "outside the server address pools")
}
