//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type captureUserRouter struct {
	adapter.Router
	access   sync.Mutex
	preMatch []adapter.InboundContext
	dns      []adapter.InboundContext
}

func (r *captureUserRouter) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	r.access.Lock()
	r.preMatch = append(r.preMatch, metadata)
	r.access.Unlock()
	return adapter.PreMatchResult{Action: adapter.PreMatchContinue}
}

func (r *captureUserRouter) HijackDNSPacket(ctx context.Context, payload []byte, writer N.PacketWriter, metadata adapter.InboundContext) {
	r.access.Lock()
	r.dns = append(r.dns, metadata)
	r.access.Unlock()
}

func (r *captureUserRouter) snapshot() ([]adapter.InboundContext, []adapter.InboundContext) {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]adapter.InboundContext(nil), r.preMatch...), append([]adapter.InboundContext(nil), r.dns...)
}

type recordingDevice struct {
	device.Device
	access sync.Mutex
	users  []string
}

func (d *recordingDevice) WriteInboundBuffersWithUser(_ []*buf.Buffer, user string) error {
	d.access.Lock()
	d.users = append(d.users, user)
	d.access.Unlock()
	return nil
}

func (d *recordingDevice) WaitWriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error {
	d.access.Lock()
	d.users = append(d.users, user)
	d.access.Unlock()
	return nil
}

func (d *recordingDevice) snapshot() []string {
	d.access.Lock()
	defer d.access.Unlock()
	return append([]string(nil), d.users...)
}

func newUserDimensionServerEndpoint(router adapter.Router, authenticated bool) (*ServerEndpoint, *recordingDevice) {
	recorder := &recordingDevice{}
	return &ServerEndpoint{
		endpointBase: endpointBase{
			Adapter: endpoint.NewAdapter(C.TypeMASQUEServer, "masque-user-test", []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, nil),
			router:  router,
			logger:  log.NewNOPFactory().Logger(),
			ctx:     context.Background(),
		},
		ctx:           context.Background(),
		authenticated: authenticated,
		device:        recorder,
	}, recorder
}

func TestMASQUEServerJudgeFlowWithUserPassesAuthenticatedUserToRouter(t *testing.T) {
	router := &captureUserRouter{}
	endpoint, _ := newUserDimensionServerEndpoint(router, true)
	source := netip.MustParseAddrPort("10.42.0.2:40000")
	destination := netip.MustParseAddrPort("203.0.113.10:443")

	_ = endpoint.JudgeFlowWithUser("alice", uint8(header.TCPProtocolNumber), source, destination, nil)
	_ = endpoint.JudgeFlow(uint8(header.TCPProtocolNumber), source, destination, nil)
	preMatches, _ := router.snapshot()
	require.Len(t, preMatches, 2)
	require.Equal(t, "alice", preMatches[0].User)
	require.Empty(t, preMatches[1].User, "the legacy anonymous entry must stay anonymous")
}

func TestMASQUEServerWithoutUsersNeverAttributesAContextUser(t *testing.T) {
	router := &captureUserRouter{}
	endpoint, recorder := newUserDimensionServerEndpoint(router, false)
	source := netip.MustParseAddrPort("10.42.0.2:40000")
	destination := netip.MustParseAddrPort("203.0.113.10:443")

	_ = endpoint.JudgeFlowWithUser("alice", uint8(header.TCPProtocolNumber), source, destination, nil)
	endpoint.NewDNSPacketWithUser("alice", []byte{0, 1}, M.SocksaddrFrom(source.Addr(), 53), M.SocksaddrFrom(destination.Addr(), 53), nil)
	_ = endpoint.WaitWriteInboundBuffersWithUser([]*buf.Buffer{buf.New()}, "alice")

	preMatches, dns := router.snapshot()
	require.Len(t, preMatches, 1)
	require.Empty(t, preMatches[0].User)
	require.Len(t, dns, 1)
	require.Empty(t, dns[0].User)
	require.Equal(t, []string{""}, recorder.snapshot())

	ctx := auth.ContextWithUser(context.Background(), "alice")
	require.Empty(t, endpoint.userFromContext(ctx))
	endpoint.authenticated = true
	require.Equal(t, "alice", endpoint.userFromContext(ctx))
	require.Empty(t, endpoint.userFromContext(context.Background()))
}

func TestMASQUEDNSPacketWithUserCarriesUsername(t *testing.T) {
	router := &captureUserRouter{}
	endpoint, _ := newUserDimensionServerEndpoint(router, true)
	endpoint.NewDNSPacketWithUser("alice", []byte{0, 1}, M.SocksaddrFrom(netip.MustParseAddr("10.42.0.2"), 53000), M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), 53), nil)
	_, dns := router.snapshot()
	require.Len(t, dns, 1)
	require.Equal(t, "alice", dns[0].User)
}

type userCaptureCarrierRouter struct {
	carrierRouter
	users chan string
}

func (r *userCaptureCarrierRouter) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	select {
	case r.users <- metadata.User:
	default:
	}
	r.carrierRouter.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func TestMASQUEAuthenticatedConnectIPFlowCarriesUsernameToRouter(t *testing.T) {
	requireHTTP3Client(t)
	serverPrefix := netip.MustParsePrefix(connectIPPrefix)
	echoPort := startCarrierEcho(t)
	router := &userCaptureCarrierRouter{users: make(chan string, 4)}
	_, port := startRoutedConnectIPServer(t, serverPrefix, router)
	clientEndpoint := startConnectIPClient(t, port)

	require.Eventually(t, func() bool {
		return clientEndpoint.state.Load().configured
	}, 15*time.Second, 5*time.Millisecond, "the tunnel never established")

	destination := M.SocksaddrFrom(netip.AddrFrom4([4]byte{10, 42, 0, 0}), echoPort)
	conn := carrierRoundTrip(t, clientEndpoint, destination, "alice-through-connect-ip")
	_ = conn.Close()

	select {
	case user := <-router.users:
		require.Equal(t, connectIPUser, user, "the authenticated MASQUE session user must reach the router metadata")
	case <-time.After(10 * time.Second):
		require.FailNow(t, "no CONNECT-IP flow reached the server router")
	}
}
