package redirect

// B2-08: the TProxy inbound owns one tun.UDPNat, and that NAT is the whole per-flow state of the
// UDP data path: every UDP associate is one entry, one session context and one handler goroutine.
// Closing the inbound has to release all of them, or a restart leaves NAT entries and the
// goroutine graph pinned for connections nothing will ever use again.
//
// The test drives the real TProxy wiring (its own udpNat options, its own Prepare/Handler, the
// real packet-entry path) and counts the NAT's own live-entry counter before and after Close.

import (
	"context"
	"net/netip"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type tproxyTestNetworkManager struct {
	adapter.NetworkManager
}

func (tproxyTestNetworkManager) InterfaceFinder() control.InterfaceFinder { return nil }

type tproxyTestRouter struct {
	adapter.Router
	access sync.Mutex
	conns  []N.PacketConn
}

func (r *tproxyTestRouter) RoutePacketConnectionEx(_ context.Context, conn N.PacketConn, _ adapter.InboundContext, _ N.CloseHandlerFunc) {
	r.access.Lock()
	r.conns = append(r.conns, conn)
	r.access.Unlock()
}

func (r *tproxyTestRouter) connCount() int {
	r.access.Lock()
	defer r.access.Unlock()
	return len(r.conns)
}

func newTProxyTestInbound(t *testing.T) (*TProxy, *tproxyTestRouter) {
	t.Helper()
	ctx := service.ContextWithDefaultRegistry(context.Background())
	service.MustRegister[adapter.NetworkManager](ctx, tproxyTestNetworkManager{})
	router := &tproxyTestRouter{}
	inbound, err := NewTProxy(ctx, router, logger.NOP(), "tproxy-close-test", option.TProxyInboundOptions{
		ListenOptions: option.ListenOptions{UDPTimeout: option.UDPTimeoutCompat(time.Minute)},
	})
	require.NoError(t, err)
	tproxy, isTProxy := inbound.(*TProxy)
	require.True(t, isTProxy, "NewTProxy returned %T", inbound)
	return tproxy, router
}

func TestTProxyUDPNatReleasesEveryFlowOnClose(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()
	tproxy, router := newTProxyTestInbound(t)
	require.NoError(t, tproxy.udpNat.Start())

	const flows = 16
	sourceAddress := netip.MustParseAddr("10.0.0.2")
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.9"), 443)
	for index := 0; index < flows; index++ {
		source := M.SocksaddrFrom(sourceAddress, uint16(40000+index))
		tproxy.udpNat.NewPacket([][]byte{[]byte("payload")}, source, destination, nil)
	}
	require.Eventually(t, func() bool {
		return router.connCount() == flows && tproxy.udpNat.Stats().Entries == flows
	}, 3*time.Second, 5*time.Millisecond,
		"the NAT did not create one entry per source: %d entries, %d handler calls",
		tproxy.udpNat.Stats().Entries, router.connCount())
	require.Equal(t, flows, tproxy.udpNat.Stats().Entries)

	require.NoError(t, tproxy.udpNat.Close())
	stats := tproxy.udpNat.Stats()
	require.Zero(t, stats.Entries, "Close left %d UDP NAT entries behind", stats.Entries)
	require.Zero(t, stats.QueuedBytes, "Close left %d bytes queued in the NAT", stats.QueuedBytes)
	require.Zero(t, common.Close(tproxy.listener))

	// The sessions' contexts are cancelled and their handler goroutines exit; the packet-entry
	// path adds no goroutine that outlives Close.
	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+1
	}, 3*time.Second, 10*time.Millisecond,
		"goroutines did not return to the baseline after Close: %d > %d",
		runtime.NumGoroutine(), baselineGoroutines+1)
}
