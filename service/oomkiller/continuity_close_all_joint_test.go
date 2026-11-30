package oomkiller

// ONE close-all, both continuity slices, on the same branch.
//
// P1 (trafficcontrol) decides what the closed window KEEPS: it projects the per-flow InboundContext
// so the closed entries no longer pin the routing graph. P2 (this package) decides what the process
// DOES after the close: the explicit pass walks the cache and idle pools and then forces one
// collection, which is what turns the references P1 dropped into returned heap.
//
// This test runs the real close path (Manager.CloseAllConnections over 1000 tracked connections,
// each carrying a 1024-address resolve list - the closed window's own capacity) and then one real
// explicit pass whose GC layer is runtime.GC. It records both numbers:
//
//   - P1: heap still retained by the closed history after the collection, against the 23 MiB of
//     address payload (baseline without the projection: 27.0 MiB retained, see
//     C:\codex-audit\continuity\INTEGRATION\RED-p1-retained-heap.log);
//   - P2: the bytes that one explicit pass's forced GC returned, plus the layers it executed.

import (
	"context"
	"io"
	"net"
	"net/netip"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
	"unsafe"

	"github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

const (
	jointClosedConnections = 1000 // == trafficcontrol's closed window capacity
	jointResolvedAddresses = 1024
)

type jointConn struct{}

func (jointConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (jointConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (jointConn) Close() error                     { return nil }
func (jointConn) LocalAddr() net.Addr              { return jointAddr{} }
func (jointConn) RemoteAddr() net.Addr             { return jointAddr{} }
func (jointConn) SetDeadline(time.Time) error      { return nil }
func (jointConn) SetReadDeadline(time.Time) error  { return nil }
func (jointConn) SetWriteDeadline(time.Time) error { return nil }

type jointAddr struct{}

func (jointAddr) Network() string { return "test" }
func (jointAddr) String() string  { return "test" }

type jointOutbound struct{}

func (jointOutbound) Type() string           { return C.TypeDirect }
func (jointOutbound) Tag() string            { return C.TypeDirect }
func (jointOutbound) Network() []string      { return []string{"tcp"} }
func (jointOutbound) Dependencies() []string { return nil }
func (jointOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}
func (jointOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

type jointRule struct {
	adapter.Rule
}

func (*jointRule) String() string { return "rule => route(proxy)" }

func jointHeapBytes() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}

func TestOneCloseAllProjectsTheClosedHistoryAndTheExplicitPassCollectsIt(t *testing.T) {
	// Automatic collections would blur "what the close left behind" into "whatever the pacer
	// happened to run"; the explicit pass's own GC is the only collection under test here.
	previousGCPercent := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(previousGCPercent)

	runtime.GC()
	runtime.GC()
	baseline := jointHeapBytes()

	manager := trafficcontrol.NewManager()
	outbound := jointOutbound{}
	rule := &jointRule{}
	processInfo := &adapter.ConnectionOwner{
		ProcessID:    4242,
		UserId:       1000,
		UserName:     "owner",
		ProcessPaths: []string{"/system/bin/app"},
	}
	for range jointClosedConnections {
		addresses := make([]netip.Addr, jointResolvedAddresses)
		for addressIndex := range addresses {
			addresses[addressIndex] = netip.AddrFrom4([4]byte{198, 51, byte(addressIndex >> 8), byte(addressIndex)})
		}
		metadata := adapter.InboundContext{
			Inbound:              "mixed-in",
			InboundType:          "mixed",
			IPVersion:            4,
			Network:              "tcp",
			Source:               M.SocksaddrFrom(netip.MustParseAddr("192.0.2.20"), 12345),
			Destination:          M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443),
			Outbound:             "proxy",
			Domain:               "example.com",
			ProcessInfo:          processInfo,
			OutboundChain:        []adapter.Outbound{outbound},
			DestinationAddresses: addresses,
			DNSResponse:          &dns.Msg{},
			SniffContext:         make([]byte, 4096),
		}
		manager.RoutedConnection(context.Background(), jointConn{}, metadata, rule, outbound)
	}

	manager.CloseAllConnections()
	closed := manager.ClosedConnections()
	require.Len(t, closed, jointClosedConnections)

	// P1's contract on the representative entry: the flow graph is gone, the display references stay.
	entry := closed[0]
	require.Empty(t, entry.Metadata.OutboundChain)
	require.Empty(t, entry.Metadata.DestinationAddresses)
	require.Nil(t, entry.Metadata.DNSResponse)
	require.Nil(t, entry.Metadata.SniffContext)
	require.Same(t, processInfo, entry.Metadata.ProcessInfo)
	require.Same(t, rule, entry.Rule)

	beforePass := jointHeapBytes()

	fixture, observer, clock := newPostCloseTimer(t, 27)
	var layers int
	fixture.adaptiveTimer.readUsage = jointHeapBytes
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.note("cache")
		layers++
		return 0
	}
	fixture.adaptiveTimer.trimMemory = func(context.Context) {
		fixture.note("pools")
		layers++
	}
	fixture.adaptiveTimer.freeOSMemory = func() {
		fixture.note("runtime")
		layers++
		runtime.GC()
	}

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, uint64(1), snapshot.Actions, "one close-all is one explicit pass")
	action := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindPostClose, action.Kind)
	require.Equal(t, "runtime", action.Stage)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder())
	require.Equal(t, 3, layers)

	afterPass := jointHeapBytes()
	payloadBytes := int64(jointClosedConnections) * int64(jointResolvedAddresses) * int64(unsafe.Sizeof(netip.Addr{}))
	retained := int64(afterPass) - int64(baseline)
	collected := int64(beforePass) - int64(afterPass)

	t.Logf("P1 closed history: %d entries, retained heap after the pass %.1f MiB (%d bytes per entry); "+
		"payload that used to be pinned: %.1f MiB",
		len(closed), float64(retained)/(1<<20), retained/int64(len(closed)), float64(payloadBytes)/(1<<20))
	t.Logf("P2 explicit pass: %d action(s), layers %v, one forced GC returned %.1f MiB (recorded gain %.1f MiB)",
		snapshot.Actions, fixture.recordedOrder(), float64(collected)/(1<<20), float64(action.GainBytes)/(1<<20))

	require.Less(t, retained, payloadBytes/2,
		"the closed window retained %d bytes of per-flow payload; P1 must project the flow state away", retained)
	require.Greater(t, collected, payloadBytes/2,
		"one explicit pass returned only %d bytes; P2's forced GC must collect the payload P1 released", collected)
	require.Greater(t, action.GainBytes, uint64(payloadBytes/2),
		"the recorded pass gain must describe the same collection the heap measurement saw")
}
