package trafficcontrol

// The closed window keeps up to 1000 Trackers for the life of the process. Its entries are only ever
// FORMATTED - the daemon's connection RPC and libbox's OOM report - so they must not keep the flow's
// routing state alive. These tests pin that boundary:
//
//   - TestClosedSnapshotProjectsOnlyDiagnosticFields drives the real entry point (RoutedConnection)
//     and checks both the closed list and the closed event: the diagnostic scalars survive, every
//     per-flow reference (outbound chain, resolve candidates, DNS graph, sniff scratch) is dropped,
//     and the live metadata, timestamps, sequence, chain and traffic totals are untouched.
//   - TestClosedHistoryDoesNotRetainResolvedAddresses quantifies the retained heap after 1000
//     synthetic closes, each carrying 1024 resolve candidates (~24 KiB), i.e. ~24 MiB of per-flow
//     address slices. With the projection the closed window keeps ~1 MiB of small scalars; without
//     it the whole ~24 MiB stays reachable, so the assertion is a real regression gate.
//
// The synthetic payload is shaped like the resolve candidate list the router publishes
// (route/route.go: mergeOriginalDestination), not like a DNS response graph, which the tracker never
// sees: the DNS router sets DNSResponse/NamedDNSResponses outside this path.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// closedSnapshotConn is an inert net.Conn: the tracker only wraps and closes it.
type closedSnapshotConn struct{}

func (closedSnapshotConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (closedSnapshotConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (closedSnapshotConn) Close() error                     { return nil }
func (closedSnapshotConn) LocalAddr() net.Addr              { return closedSnapshotAddr{} }
func (closedSnapshotConn) RemoteAddr() net.Addr             { return closedSnapshotAddr{} }
func (closedSnapshotConn) SetDeadline(time.Time) error      { return nil }
func (closedSnapshotConn) SetReadDeadline(time.Time) error  { return nil }
func (closedSnapshotConn) SetWriteDeadline(time.Time) error { return nil }

type closedSnapshotAddr struct{}

func (closedSnapshotAddr) Network() string { return "test" }
func (closedSnapshotAddr) String() string  { return "test" }

// closedSnapshotOutbound is only a chain identity; nothing dials through it.
type closedSnapshotOutbound struct{}

func (closedSnapshotOutbound) Type() string           { return C.TypeDirect }
func (closedSnapshotOutbound) Tag() string            { return C.TypeDirect }
func (closedSnapshotOutbound) Network() []string      { return []string{"tcp", "udp"} }
func (closedSnapshotOutbound) Dependencies() []string { return nil }
func (closedSnapshotOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}
func (closedSnapshotOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

type closedSnapshotRule struct {
	adapter.Rule
	description string
}

func (r *closedSnapshotRule) String() string { return r.description }

func TestClosedSnapshotProjectsOnlyDiagnosticFields(t *testing.T) {
	manager := NewManager()
	subscription, _, err := manager.SubscribeEvents()
	require.NoError(t, err)
	t.Cleanup(func() { manager.UnSubscribeEvents(subscription) })

	outbound := closedSnapshotOutbound{}
	rule := &closedSnapshotRule{description: "rule => route(proxy)"}
	processInfo := &adapter.ConnectionOwner{
		ProcessID:    4242,
		UserId:       1000,
		UserName:     "owner",
		ProcessPaths: []string{"/system/bin/app"},
		PackageNames: []string{"com.example.app"},
	}
	networkStrategy := C.NetworkStrategyDefault

	source := M.SocksaddrFrom(netip.MustParseAddr("192.0.2.20"), 12345)
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443)
	metadata := adapter.InboundContext{
		Inbound:     "mixed-in",
		InboundType: "mixed",
		IPVersion:   4,
		Network:     "tcp",
		Source:      source,
		Destination: destination,
		User:        "alice",
		Outbound:    "proxy",
		Protocol:    "tls",
		Domain:      "example.com",
		ProcessInfo: processInfo,

		// Flow state that must not survive the close.
		OutboundChain:            []adapter.Outbound{outbound},
		DestinationAddresses:     []netip.Addr{netip.MustParseAddr("203.0.113.10"), netip.MustParseAddr("203.0.113.11")},
		MatchAddresses:           []netip.Addr{netip.MustParseAddr("198.51.100.10")},
		NetworkStrategy:          &networkStrategy,
		NetworkType:              []C.InterfaceType{C.InterfaceTypeWIFI},
		FallbackNetworkType:      []C.InterfaceType{C.InterfaceTypeCellular},
		DNSResponse:              &dns.Msg{},
		NamedDNSResponses:        map[string]*dns.Msg{"answer": {}},
		SniffContext:             make([]byte, 4096),
		SnifferNames:             []string{"tls"},
		SniffError:               errors.New("sniff timed out"),
		SourceMACAddress:         net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x01},
		RouteRule:                "domain_suffix(example.com) => route(proxy)",
		RouteOutbound:            "proxy",
		OriginDestination:        source,
		RouteOriginalDestination: source,
	}

	tracked := manager.RoutedConnection(context.Background(), closedSnapshotConn{}, metadata, rule, outbound)
	live := manager.Connections()
	require.Len(t, live, 1, "the connection must be live before it is closed")
	liveMetadata := live[0]
	liveMetadata.Upload.Add(11)
	liveMetadata.Download.Add(13)

	newEvent := <-subscription
	require.Equal(t, ConnectionEventNew, newEvent.Type)

	require.NoError(t, tracked.Close())
	closedEvent := <-subscription
	require.Equal(t, ConnectionEventClosed, closedEvent.Type)
	require.Equal(t, newEvent.Sequence+1, closedEvent.Sequence,
		"closing a connection must emit exactly the next sequence")

	closed := manager.ClosedConnections()
	require.Len(t, closed, 1)

	for name, projected := range map[string]*TrackerMetadata{
		"closed list":  closed[0],
		"closed event": closedEvent.Metadata,
	} {
		t.Run(name, func(t *testing.T) {
			// The diagnostic fields the daemon's buildConnectionProto and libbox's
			// buildOOMConnection read.
			require.Equal(t, liveMetadata.ID, projected.ID)
			require.Equal(t, liveMetadata.CreatedAt, projected.CreatedAt)
			require.False(t, projected.ClosedAt.IsZero(), "a closed snapshot must carry its close time")
			require.Equal(t, liveMetadata.Chain, projected.Chain)
			require.Same(t, liveMetadata.Rule, projected.Rule)
			require.Equal(t, liveMetadata.Outbound, projected.Outbound)
			require.Equal(t, liveMetadata.OutboundType, projected.OutboundType)
			// Same traffic counters, so Total keeps accumulating over the closed window.
			require.Same(t, liveMetadata.Upload, projected.Upload)
			require.Same(t, liveMetadata.Download, projected.Download)

			require.Equal(t, "mixed-in", projected.Metadata.Inbound)
			require.Equal(t, "mixed", projected.Metadata.InboundType)
			require.EqualValues(t, 4, projected.Metadata.IPVersion)
			require.Equal(t, "tcp", projected.Metadata.Network)
			require.Equal(t, source, projected.Metadata.Source)
			require.Equal(t, destination, projected.Metadata.Destination)
			require.Equal(t, "alice", projected.Metadata.User)
			require.Equal(t, "proxy", projected.Metadata.Outbound)
			require.Equal(t, "tls", projected.Metadata.Protocol)
			require.Equal(t, "example.com", projected.Metadata.Domain)
			require.Same(t, processInfo, projected.Metadata.ProcessInfo)

			// Every per-flow reference that used to be retained by the shallow copy.
			require.Empty(t, projected.Metadata.OutboundChain)
			require.Empty(t, projected.Metadata.DestinationAddresses)
			require.Empty(t, projected.Metadata.MatchAddresses)
			require.Nil(t, projected.Metadata.NetworkStrategy)
			require.Empty(t, projected.Metadata.NetworkType)
			require.Empty(t, projected.Metadata.FallbackNetworkType)
			require.Nil(t, projected.Metadata.DNSResponse)
			require.Empty(t, projected.Metadata.NamedDNSResponses)
			require.Nil(t, projected.Metadata.SniffContext)
			require.Empty(t, projected.Metadata.SnifferNames)
			require.Nil(t, projected.Metadata.SniffError)
			require.Empty(t, projected.Metadata.SourceMACAddress)
			require.Empty(t, projected.Metadata.RouteRule)
			require.Empty(t, projected.Metadata.RouteOutbound)
			require.Zero(t, projected.Metadata.OriginDestination)
			require.Zero(t, projected.Metadata.RouteOriginalDestination)
		})
	}

	// The live metadata is untouched: Connections() still hands out the complete flow state, and
	// ClosedAt stays on the snapshot only.
	require.True(t, liveMetadata.ClosedAt.IsZero(), "leave must not write ClosedAt to live metadata")
	require.Len(t, liveMetadata.Metadata.OutboundChain, 1)
	require.NotNil(t, liveMetadata.Metadata.DNSResponse)
	require.Empty(t, manager.Connections())

	// Traffic, close time and ordering are unchanged.
	upload, download := manager.Total()
	require.EqualValues(t, 11, upload)
	require.EqualValues(t, 13, download)
	require.Equal(t, closedEvent.ClosedAt, closed[0].ClosedAt)
}

// closedSnapshotConnections is the closed window's capacity: every entry is retained.
const closedSnapshotConnections = closedConnectionsLimit

// closedSnapshotAddresses is the synthetic resolve candidate list size per connection.
const closedSnapshotAddresses = 1024

func TestClosedHistoryDoesNotRetainResolvedAddresses(t *testing.T) {
	if testing.Short() {
		t.Skip("the retained-heap sample is intentionally large")
	}
	manager := NewManager()
	outbound := closedSnapshotOutbound{}

	heapAlloc := func() uint64 {
		runtime.GC()
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}

	baseline := heapAlloc()
	for range closedSnapshotConnections {
		addresses := make([]netip.Addr, closedSnapshotAddresses)
		for addressIndex := range addresses {
			addresses[addressIndex] = netip.AddrFrom4([4]byte{198, 51, byte(addressIndex >> 8), byte(addressIndex)})
		}
		metadata := adapter.InboundContext{
			Inbound:              "mixed-in",
			InboundType:          "mixed",
			Network:              "tcp",
			Source:               M.SocksaddrFrom(netip.MustParseAddr("192.0.2.20"), 12345),
			Destination:          M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443),
			Domain:               "example.com",
			OutboundChain:        []adapter.Outbound{outbound},
			DestinationAddresses: addresses,
		}
		tracked := manager.RoutedConnection(context.Background(), closedSnapshotConn{}, metadata, nil, outbound)
		require.NoError(t, tracked.Close())
	}
	retained := int64(heapAlloc()) - int64(baseline)

	require.Len(t, manager.ClosedConnections(), closedSnapshotConnections)
	payloadBytes := int64(closedSnapshotConnections) * int64(closedSnapshotAddresses) * int64(unsafe.Sizeof(netip.Addr{}))
	t.Logf("synthetic per-flow payload: %d closed connections x %d addresses x %d bytes = %d MiB; "+
		"retained heap delta after GC: %.1f MiB (%.0f bytes per closed entry)",
		closedSnapshotConnections, closedSnapshotAddresses, unsafe.Sizeof(netip.Addr{}),
		payloadBytes>>20, float64(retained)/(1<<20), float64(retained)/closedSnapshotConnections)
	require.Less(t, retained, payloadBytes/2,
		"the closed window retained %d bytes of resolved-address payload; it must project the flow state away", retained)
}
