package group

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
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

func TestURLTestNotReadyTypedRefusalIsNotMeasured(t *testing.T) {
	const link = "https://probe.example/generate_204"
	both := []string{N.NetworkTCP, N.NetworkUDP}
	for _, testCase := range []struct {
		name       string
		notReady   bool
		err        error
		wantHealth bool
	}{
		{"typed not-ready", false, adapter.ErrEndpointNotReady, true},
		{"wrapped typed not-ready", false, E.Cause(adapter.ErrEndpointNotReady, "via upstream"), true},
		{"untyped same text is a failure", true, errors.New("endpoint is not ready yet"), false},
		{"endpoint terminal error is a failure", true, errors.New("authentication rejected"), false},
		{"terminal proxy failure ignores not-ready state", true, adapter.WrapFailure(errors.New("remote authentication rejected"), adapter.FailureFacts{Stage: adapter.FailureStageHandshake, Origin: adapter.FailureOriginProxy}), false},
		{"deadline with marker is a failure", true, errors.Join(adapter.ErrEndpointNotReady, context.DeadlineExceeded), false},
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

func TestURLTestNotReadyCauseFromDependencyIsNotMeasured(t *testing.T) {
	const link = "https://probe.example/generate_204"
	both := []string{N.NetworkTCP, N.NetworkUDP}
	dep := &r103NotReadyOutbound{tag: "vpn-endpoint", network: both, notReady: false}
	member := &r103NotReadyOutbound{
		tag:          "leaf",
		network:      both,
		err:          E.Cause(adapter.ErrEndpointNotReady, "upstream tunnel unavailable"),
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

// Exact batch36 review probe 1: an explicit proxy authentication failure must
// invalidate old health and record the display failure even when a dependency's
// mutable state says not-ready.
func TestReviewR254TerminalFailureMustNotBeHiddenByDependencyState(t *testing.T) {
	const link = "https://probe.example/generate_204"
	dep := &r103NotReadyOutbound{tag: "upstream", network: []string{N.NetworkTCP}, notReady: true}
	member := &r103NotReadyOutbound{tag: "terminal", network: []string{N.NetworkTCP}, notReady: false, dependencies: []string{dep.tag},
		err: adapter.WrapFailure(errors.New("remote authentication rejected"), adapter.FailureFacts{Stage: adapter.FailureStageHandshake, Origin: adapter.FailureOriginProxy})}
	ctx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	manager := &r103Manager{nodes: map[string]adapter.Outbound{dep.tag: dep}}
	group, err := NewURLTestGroup(ctx, manager, log.NewNOPFactory().NewLogger("review"), []adapter.Outbound{member}, link, 0, 0, 0, false)
	require.NoError(t, err)
	storage := service.PtrFromContext[urltest.HistoryStorage](ctx)
	scope, err := urltest.NewMeasurementScope(link, nil)
	require.NoError(t, err)
	storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})
	group.CheckOutbounds(context.Background(), true)
	health := storage.LoadURLTestHistoryFor(member.tag, scope)
	_, display := storage.LoadDisplayResultFor(member.tag, scope)
	t.Logf("terminal reporter=%t dependency reporter=%t health=%v display=%t", member.EndpointNotReady(), dep.EndpointNotReady(), health, display)
	require.Nil(t, health, "explicit remote proxy failure must invalidate the old health evidence")
	require.True(t, display, "genuine failure must be displayed")
}

type reviewR254Transition struct {
	r103NotReadyOutbound
	ready   atomic.Bool
	refused chan struct{}
	finish  chan struct{}
}

func (o *reviewR254Transition) EndpointNotReady() bool { return !o.ready.Load() }
func (o *reviewR254Transition) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	if o.ready.Load() {
		return nil, errors.New("unexpected live dial")
	}
	close(o.refused)
	<-o.finish
	return nil, adapter.ErrEndpointNotReady
}

// Exact batch36 review probe 2 with the refusal carrying its typed cause:
// the endpoint becomes ready only after the refusal was produced.
func TestReviewR254ReadyTransitionMustNotRetroactivelyFailRefusedProbe(t *testing.T) {
	const link = "https://probe.example/generate_204"
	member := &reviewR254Transition{r103NotReadyOutbound: r103NotReadyOutbound{tag: "transition", network: []string{N.NetworkTCP}}, refused: make(chan struct{}), finish: make(chan struct{})}
	group, storage := newGroupFixture(t, link, member)
	scope, err := urltest.NewMeasurementScope(link, nil)
	require.NoError(t, err)
	storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})
	done := make(chan struct{})
	go func() { group.CheckOutbounds(context.Background(), true); close(done) }()
	select {
	case <-member.refused:
	case <-time.After(time.Second):
		close(member.finish)
		t.Fatal("probe did not reach refusal")
	}
	member.ready.Store(true)
	close(member.finish)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("probe did not finish")
	}
	health := storage.LoadURLTestHistoryFor(member.tag, scope)
	_, display := storage.LoadDisplayResultFor(member.tag, scope)
	t.Logf("ready at classification=%t health=%v display=%t", member.ready.Load(), health, display)
	require.NotNil(t, health, "refusal was produced before ready, so must preserve health")
	require.False(t, display)
}
