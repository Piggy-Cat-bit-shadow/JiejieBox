package group

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type r103NotReadyOutbound struct {
	adapter.Outbound
	tag          string
	network      []string
	err          error
	notReady     bool
	dependencies []string
}

func (o *r103NotReadyOutbound) Type() string      { return "r103-not-ready" }
func (o *r103NotReadyOutbound) Tag() string       { return o.tag }
func (o *r103NotReadyOutbound) Network() []string { return o.network }
func (o *r103NotReadyOutbound) Dependencies() []string {
	return o.dependencies
}
func (o *r103NotReadyOutbound) EndpointNotReady() bool { return o.notReady }
func (o *r103NotReadyOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, o.err
}
func (o *r103NotReadyOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, o.err
}

type r103Manager struct {
	adapter.OutboundManager
	nodes map[string]adapter.Outbound
}

func (m *r103Manager) Outbounds() []adapter.Outbound { return nil }
func (m *r103Manager) Outbound(tag string) (adapter.Outbound, bool) {
	node, loaded := m.nodes[tag]
	return node, loaded
}

func TestURLTestNotReadyReporterIsNotMeasured(t *testing.T) {
	const link = "https://probe.example/generate_204"
	both := []string{N.NetworkTCP, N.NetworkUDP}
	for _, testCase := range []struct {
		name       string
		notReady   bool
		err        error
		wantHealth bool
	}{
		{"typed not-ready", true, errors.New("tunnel unavailable"), true},
		{"reporter false is a failure", false, errors.New("tunnel unavailable"), false},
		{"deadline is not the state", true, context.DeadlineExceeded, false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			member := &r103NotReadyOutbound{tag: "vpn", network: both, err: testCase.err, notReady: testCase.notReady}
			group, storage := newGroupFixture(t, link, member)
			scope, err := urltest.NewMeasurementScope(link, nil)
			require.NoError(t, err)
			storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})

			group.CheckOutbounds(context.Background(), true)

			after := storage.LoadURLTestHistoryFor(member.tag, scope)
			_, hasDisplay := storage.LoadDisplayResultFor(member.tag, scope)
			if testCase.wantHealth {
				require.NotNil(t, after)
				require.EqualValues(t, 42, after.Delay)
				require.False(t, hasDisplay, "not-ready must not be recorded as a display failure")
			} else {
				require.Nil(t, after)
				require.True(t, hasDisplay)
			}
		})
	}
}

func TestURLTestNotReadyDependencyReporterIsNotMeasured(t *testing.T) {
	const link = "https://probe.example/generate_204"
	both := []string{N.NetworkTCP, N.NetworkUDP}
	dep := &r103NotReadyOutbound{tag: "vpn-endpoint", network: both, notReady: true}
	member := &r103NotReadyOutbound{
		tag:          "leaf",
		network:      both,
		err:          errors.New("tunnel unavailable"),
		dependencies: []string{dep.tag},
	}
	ctx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	manager := &r103Manager{nodes: map[string]adapter.Outbound{dep.tag: dep}}
	group, err := NewURLTestGroup(ctx, manager, log.NewNOPFactory().NewLogger("group"),
		[]adapter.Outbound{member}, link, 0, 0, 0, false)
	require.NoError(t, err)
	storage := service.PtrFromContext[urltest.HistoryStorage](ctx)
	scope, err := urltest.NewMeasurementScope(link, nil)
	require.NoError(t, err)
	storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})

	group.CheckOutbounds(context.Background(), true)

	after := storage.LoadURLTestHistoryFor(member.tag, scope)
	require.NotNil(t, after)
	require.EqualValues(t, 42, after.Delay)
}
