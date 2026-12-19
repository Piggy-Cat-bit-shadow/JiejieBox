package box_test

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

type phase2ObservedExpansion interface {
	outbound.DeferredExpansion
	Builds() int
}

func TestRealBoxTrimAndIdleWalkRespectExpansionLease(t *testing.T) {
	// Loopback-only, known closed port. The failed connect still exercises real deferred Trojan
	// construction and releases its dialing handoff.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	cfg := func(tag string) string {
		return fmt.Sprintf(`{"type":"trojan","tag":%q,"server":"127.0.0.1","server_port":%d,"password":"p","tls":{"enabled":true,"insecure":true}}`, tag, port)
	}
	instance := newBoxWithOutbounds(t, `{"type":"direct","tag":"direct"}`, cfg("held"), cfg("idle"), cfg("never"))
	require.NoError(t, instance.Start())
	manager := instance.Outbound().(*outbound.Manager)
	policy := outbound.DefaultDeferredReclaimPolicy()
	policy.MinInterval = 0
	manager.SetDeferredReclaimPolicy(policy)
	lookup := func(tag string) phase2ObservedExpansion {
		v, ok := manager.Outbound(tag)
		require.True(t, ok)
		return v.(phase2ObservedExpansion)
	}
	held, idle, never := lookup("held"), lookup("idle"), lookup("never")
	demand := func(node phase2ObservedExpansion) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		conn, dialErr := node.DialContext(ctx, "tcp", M.ParseSocksaddrHostPort("example.com", 443))
		if conn != nil {
			_ = conn.Close()
		}
		require.Error(t, dialErr)
		require.True(t, node.ExpansionObservation().Expanded)
		require.Zero(t, node.ExpansionObservation().Dialing)
	}
	demand(held)
	demand(idle)
	require.Equal(t, 2, instance.DeferredExpansionCount())
	release, ok := manager.AcquireOutbound(held)
	require.True(t, ok)
	defer release()
	require.Equal(t, 1, held.ExpansionObservation().Leased)
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitDefault: 0}
	manager.SetDeferredReclaimPolicy(policy)

	instance.Network().TrimMemory(context.Background())
	require.Eventually(t, func() bool { return idle.ExpansionObservation().State == outbound.LazyStateNeverBuilt },
		3*time.Second, time.Millisecond, "real pool trim must reach the deferred sweep")
	require.True(t, held.ExpansionObservation().Expanded)
	require.Equal(t, 1, held.ExpansionObservation().Leased)
	require.Equal(t, 0, never.Builds())

	release()
	instance.CloseIdleConnections()
	require.Eventually(t, func() bool {
		return held.ExpansionObservation().State == outbound.LazyStateNeverBuilt && instance.DeferredExpansionCount() == 0
	},
		3*time.Second, time.Millisecond, "real Box idle walk must retire the newly idle expansion")
	require.Equal(t, 1, held.Builds())
	require.Equal(t, 1, idle.Builds())
	require.Equal(t, 0, never.Builds())
	// Relax the cap for the next intentional demand.
	policy.MaxExpandedPerUnit = nil
	manager.SetDeferredReclaimPolicy(policy)
	demand(held)
	require.Equal(t, 2, held.Builds())
}

var _ adapter.Outbound = (phase2ObservedExpansion)(nil)
