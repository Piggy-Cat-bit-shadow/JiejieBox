package openvpn

import (
	"context"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	ovpn "github.com/sagernet/sing-openvpn"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/auth"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type openVPNCaptureRouter struct {
	adapter.Router
	access   sync.Mutex
	preMatch []adapter.InboundContext
	dns      []adapter.InboundContext
}

func (r *openVPNCaptureRouter) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	r.access.Lock()
	r.preMatch = append(r.preMatch, metadata)
	r.access.Unlock()
	return adapter.PreMatchResult{Action: adapter.PreMatchContinue}
}

func (r *openVPNCaptureRouter) HijackDNSPacket(ctx context.Context, payload []byte, writer N.PacketWriter, metadata adapter.InboundContext) {
	r.access.Lock()
	r.dns = append(r.dns, metadata)
	r.access.Unlock()
}

func (r *openVPNCaptureRouter) snapshot() ([]adapter.InboundContext, []adapter.InboundContext) {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]adapter.InboundContext(nil), r.preMatch...), append([]adapter.InboundContext(nil), r.dns...)
}

func newOpenVPNUserDimensionEndpoint(router adapter.Router) *ServerEndpoint {
	return &ServerEndpoint{
		endpointBase: endpointBase{
			Adapter: endpoint.NewAdapter(C.TypeOpenVPNServer, "openvpn-user-test", []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, nil),
			router:  router,
			logger:  log.NewNOPFactory().Logger(),
		},
		ctx:           context.Background(),
		deviceOptions: &device.Options{},
		serverOptions: ovpn.ServerOptions{
			Authentication: ovpn.ServerAuthenticationOptions{
				Authenticator: authenticatorFromUsers([]option.VPNServerUser{{Username: "alice", Password: "secret"}}),
			},
		},
	}
}

func TestOpenVPNServerJudgeFlowWithUserPassesAuthenticatedUserToRouter(t *testing.T) {
	router := &openVPNCaptureRouter{}
	endpoint := newOpenVPNUserDimensionEndpoint(router)
	source := netip.MustParseAddrPort("10.8.0.2:40000")
	destination := netip.MustParseAddrPort("203.0.113.10:443")

	_ = endpoint.JudgeFlowWithUser("alice", uint8(header.TCPProtocolNumber), source, destination, nil)
	_ = endpoint.JudgeFlow(uint8(header.TCPProtocolNumber), source, destination, nil)
	preMatches, _ := router.snapshot()
	require.Len(t, preMatches, 2)
	require.Equal(t, "alice", preMatches[0].User)
	require.Empty(t, preMatches[1].User)

	endpoint.serverOptions.Authentication.Authenticator = nil
	_ = endpoint.JudgeFlowWithUser("alice", uint8(header.TCPProtocolNumber), source, destination, nil)
	preMatches, _ = router.snapshot()
	require.Len(t, preMatches, 3)
	require.Empty(t, preMatches[2].User, "an unauthenticated OpenVPN server must not attribute a user")
}

func TestOpenVPNServerWithoutAuthenticatorNeverAttributesAContextUser(t *testing.T) {
	router := &openVPNCaptureRouter{}
	endpoint := newOpenVPNUserDimensionEndpoint(router)
	ctx := auth.ContextWithUser(context.Background(), "alice")
	require.Equal(t, "alice", endpoint.userFromContext(ctx))
	require.Empty(t, endpoint.userFromContext(context.Background()))

	endpoint.serverOptions.Authentication.Authenticator = nil
	require.Empty(t, endpoint.userFromContext(ctx))

	endpoint.NewDNSPacketWithUser("alice", []byte{0, 1}, M.SocksaddrFrom(netip.MustParseAddr("10.8.0.2"), 53000), M.SocksaddrFrom(netip.MustParseAddr("10.8.0.1"), 53), nil)
	endpoint.serverOptions.Authentication.Authenticator = authenticatorFromUsers([]option.VPNServerUser{{Username: "alice", Password: "secret"}})
	endpoint.NewDNSPacketWithUser("alice", []byte{0, 1}, M.SocksaddrFrom(netip.MustParseAddr("10.8.0.2"), 53000), M.SocksaddrFrom(netip.MustParseAddr("10.8.0.1"), 53), nil)
	_, dns := router.snapshot()
	require.Len(t, dns, 2)
	require.Empty(t, dns[0].User)
	require.Equal(t, "alice", dns[1].User)
}
