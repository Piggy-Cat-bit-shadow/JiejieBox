package daemon

// The DISPLAY contract of the closed-connection projection.
//
// The closed window is read by two formatters: the daemon's buildConnectionProto (the gRPC client
// list) and libbox's buildOOMConnection (the OOM report). Both read only the diagnostic fields the
// projection keeps. This test pins that by formatting the SAME connection twice - once while it is
// live and once from the closed history - and requiring the two messages to be identical. A
// projection that dropped a displayed field would make the closed entry differ from the live one
// here, without needing a device or a client.

import (
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// projectionConn is an inert net.Conn: the tracker only wraps and closes it.
type projectionConn struct{}

func (projectionConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (projectionConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (projectionConn) Close() error                     { return nil }
func (projectionConn) LocalAddr() net.Addr              { return projectionAddr{} }
func (projectionConn) RemoteAddr() net.Addr             { return projectionAddr{} }
func (projectionConn) SetDeadline(time.Time) error      { return nil }
func (projectionConn) SetReadDeadline(time.Time) error  { return nil }
func (projectionConn) SetWriteDeadline(time.Time) error { return nil }

type projectionAddr struct{}

func (projectionAddr) Network() string { return "test" }
func (projectionAddr) String() string  { return "test" }

// projectionOutbound is only a chain identity; nothing dials through it.
type projectionOutbound struct{}

func (projectionOutbound) Type() string           { return C.TypeDirect }
func (projectionOutbound) Tag() string            { return C.TypeDirect }
func (projectionOutbound) Network() []string      { return []string{"tcp", "udp"} }
func (projectionOutbound) Dependencies() []string { return nil }
func (projectionOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}
func (projectionOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

// projectionRule is only the display identity buildConnectionProto formats.
type projectionRule struct {
	adapter.Rule
}

func (r *projectionRule) String() string { return "rule => route(proxy)" }

func TestBuildConnectionProtoIgnoresTheClosedProjection(t *testing.T) {
	manager := trafficcontrol.NewManager()
	outbound := projectionOutbound{}
	rule := &projectionRule{}
	processInfo := &adapter.ConnectionOwner{
		ProcessID:    4242,
		UserId:       1000,
		UserName:     "owner",
		ProcessPaths: []string{"/system/bin/app"},
		PackageNames: []string{"com.example.app"},
	}
	metadata := adapter.InboundContext{
		Inbound:       "mixed-in",
		InboundType:   "mixed",
		IPVersion:     4,
		Network:       "tcp",
		Source:        M.SocksaddrFrom(netip.MustParseAddr("192.0.2.20"), 12345),
		Destination:   M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443),
		User:          "alice",
		Outbound:      "proxy",
		Protocol:      "tls",
		Domain:        "example.com",
		ProcessInfo:   processInfo,
		OutboundChain: []adapter.Outbound{outbound},
		DestinationAddresses: []netip.Addr{
			netip.MustParseAddr("203.0.113.10"),
		},
		DNSResponse:  &dns.Msg{},
		SniffContext: make([]byte, 4096),
		SnifferNames: []string{"tls"},
	}

	tracked := manager.RoutedConnection(context.Background(), projectionConn{}, metadata, rule, outbound)
	live := manager.Connections()
	require.Len(t, live, 1, "the connection must be live before it is closed")
	live[0].Upload.Add(11)
	live[0].Download.Add(13)
	liveProto := buildConnectionProto(live[0])

	require.NoError(t, tracked.Close())
	closed := manager.ClosedConnections()
	require.Len(t, closed, 1)
	closedProto := buildConnectionProto(closed[0])

	require.Equal(t, liveProto, closedProto,
		"the closed projection must not change a single field the daemon displays")
	require.Equal(t, "rule => route(proxy)", closedProto.Rule)
	require.Equal(t, int64(11), closedProto.UplinkTotal)
	require.Equal(t, int64(13), closedProto.DownlinkTotal)
	require.Equal(t, "com.example.app", closedProto.ProcessInfo.PackageNames[0])
	require.Equal(t, "/system/bin/app", closedProto.ProcessInfo.ProcessPath)

	// The live entry keeps the whole flow state; only the closed copy is projected.
	require.Len(t, live[0].Metadata.OutboundChain, 1)
	require.NotNil(t, live[0].Metadata.DNSResponse)
}
