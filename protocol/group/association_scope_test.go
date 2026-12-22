package group

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	D "github.com/sagernet/sing-box/common/dialer"
	I "github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	S "github.com/sagernet/sing/protocol/socks"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/stretchr/testify/require"
)

var chainAssocTarget = M.ParseSocksaddr("198.51.100.7:5353")

// chainAssocManager is an outbound manager that also implements the existing
// OutboundLeaseManager contract. Its retired/released state models the exact
// ownership decision the real manager makes, so a test can retire a pinned
// object between the two legs of an association.
type chainAssocManager struct {
	adapter.OutboundManager
	access   sync.Mutex
	byTag    map[string]adapter.Outbound
	users    map[adapter.Outbound]int
	acquired map[adapter.Outbound]int
	returns  map[adapter.Outbound]int
	retired  map[adapter.Outbound]bool
	released map[adapter.Outbound]bool
	closed   map[adapter.Outbound]int
}

func newChainAssocManager() *chainAssocManager {
	return &chainAssocManager{
		byTag:    make(map[string]adapter.Outbound),
		users:    make(map[adapter.Outbound]int),
		acquired: make(map[adapter.Outbound]int),
		returns:  make(map[adapter.Outbound]int),
		retired:  make(map[adapter.Outbound]bool),
		released: make(map[adapter.Outbound]bool),
		closed:   make(map[adapter.Outbound]int),
	}
}

func (m *chainAssocManager) add(outbound adapter.Outbound) {
	m.access.Lock()
	m.byTag[outbound.Tag()] = outbound
	m.access.Unlock()
}

func (m *chainAssocManager) Outbounds() []adapter.Outbound {
	m.access.Lock()
	defer m.access.Unlock()
	outbounds := make([]adapter.Outbound, 0, len(m.byTag))
	for _, outbound := range m.byTag {
		outbounds = append(outbounds, outbound)
	}
	return outbounds
}

func (m *chainAssocManager) Outbound(tag string) (adapter.Outbound, bool) {
	m.access.Lock()
	defer m.access.Unlock()
	outbound, loaded := m.byTag[tag]
	return outbound, loaded
}

func (m *chainAssocManager) AcquireOutbound(outbound adapter.Outbound) (func(), bool) {
	m.access.Lock()
	if m.released[outbound] {
		m.access.Unlock()
		return func() {}, false
	}
	m.users[outbound]++
	m.acquired[outbound]++
	m.access.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.access.Lock()
			m.users[outbound]--
			m.returns[outbound]++
			if m.users[outbound] == 0 && m.retired[outbound] && !m.released[outbound] {
				m.released[outbound] = true
				m.closed[outbound]++
			}
			m.access.Unlock()
		})
	}, true
}

func (m *chainAssocManager) retire(outbound adapter.Outbound) {
	m.access.Lock()
	defer m.access.Unlock()
	m.retired[outbound] = true
	if m.users[outbound] == 0 && !m.released[outbound] {
		m.released[outbound] = true
		m.closed[outbound]++
	}
}

func (m *chainAssocManager) leaseCounts(outbound adapter.Outbound) (acquired, returned int) {
	m.access.Lock()
	defer m.access.Unlock()
	return m.acquired[outbound], m.returns[outbound]
}

func (m *chainAssocManager) counts(outbound adapter.Outbound) (users int, closed int) {
	m.access.Lock()
	defer m.access.Unlock()
	return m.users[outbound], m.closed[outbound]
}

type chainAssocLeaf struct {
	adapter.Outbound
	tag      string
	networks []string

	access  sync.Mutex
	calls   []string
	block   <-chan struct{}
	entered chan struct{}
	dialErr error
}

func newChainAssocLeaf(tag string, networks ...string) *chainAssocLeaf {
	if len(networks) == 0 {
		networks = []string{N.NetworkTCP, N.NetworkUDP}
	}
	return &chainAssocLeaf{tag: tag, networks: networks}
}

func (l *chainAssocLeaf) Type() string      { return "chain-assoc-leaf" }
func (l *chainAssocLeaf) Tag() string       { return l.tag }
func (l *chainAssocLeaf) Network() []string { return l.networks }

func (l *chainAssocLeaf) record(operation string) {
	l.access.Lock()
	l.calls = append(l.calls, l.tag+"/"+operation)
	l.access.Unlock()
}

func (l *chainAssocLeaf) DialContext(ctx context.Context, network string, _ M.Socksaddr) (net.Conn, error) {
	l.record(N.NetworkName(network))
	supported := false
	for _, candidate := range l.networks {
		if N.NetworkName(candidate) == N.NetworkName(network) {
			supported = true
			break
		}
	}
	if !supported {
		return nil, fmt.Errorf("chain-assoc leaf %s does not support network %s", l.tag, N.NetworkName(network))
	}
	if l.entered != nil {
		select {
		case l.entered <- struct{}{}:
		default:
		}
	}
	if l.block != nil {
		select {
		case <-l.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if l.dialErr != nil {
		return nil, l.dialErr
	}
	return &stubConn{}, nil
}

func (l *chainAssocLeaf) ListenPacket(ctx context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	l.record("listen")
	supported := false
	for _, candidate := range l.networks {
		if N.NetworkName(candidate) == N.NetworkUDP {
			supported = true
			break
		}
	}
	if !supported {
		return nil, fmt.Errorf("chain-assoc leaf %s does not support network %s", l.tag, N.NetworkUDP)
	}
	if l.dialErr != nil {
		return nil, l.dialErr
	}
	return &stubPacketConn{}, nil
}

func (l *chainAssocLeaf) callLog() []string {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]string(nil), l.calls...)
}

func (l *chainAssocLeaf) resetLog() {
	l.access.Lock()
	l.calls = nil
	l.access.Unlock()
}

type chainAssocWorld struct {
	t       *testing.T
	ctx     context.Context
	manager *chainAssocManager
}

func newChainAssocWorld(t *testing.T) *chainAssocWorld {
	t.Helper()
	manager := newChainAssocManager()
	ctx := pause.WithDefaultManager(service.ContextWithPtr(
		service.ContextWith[adapter.OutboundManager](context.Background(), manager),
		urltest.NewHistoryStorage(),
	))
	return &chainAssocWorld{t: t, ctx: ctx, manager: manager}
}

func (w *chainAssocWorld) leaf(tag string, networks ...string) *chainAssocLeaf {
	leaf := newChainAssocLeaf(tag, networks...)
	w.manager.add(leaf)
	return leaf
}

func (w *chainAssocWorld) selector(tag string, members ...string) *Selector {
	return w.selectorWithInterrupt(tag, false, members...)
}

func (w *chainAssocWorld) selectorWithInterrupt(tag string, interruptExistConnections bool, members ...string) *Selector {
	w.t.Helper()
	created, err := NewSelector(w.ctx, nil, log.NewNOPFactory().NewLogger(tag), tag, option.SelectorOutboundOptions{
		Outbounds:                 members,
		InterruptExistConnections: interruptExistConnections,
	})
	require.NoError(w.t, err)
	selector, ok := created.(*Selector)
	require.True(w.t, ok)
	require.NoError(w.t, selector.Start(adapter.StartStateStart, &adapter.Scope{}))
	w.manager.add(selector)
	return selector
}

func (w *chainAssocWorld) urlTest(tag string, members ...string) *URLTest {
	w.t.Helper()
	created, err := NewURLTest(w.ctx, nil, log.NewNOPFactory().NewLogger(tag), tag, option.URLTestOutboundOptions{
		Outbounds:   members,
		URL:         "https://probe.example/generate_204",
		Interval:    badoption.Duration(time.Minute),
		IdleTimeout: badoption.Duration(5 * time.Minute),
	})
	require.NoError(w.t, err)
	urlTest, ok := created.(*URLTest)
	require.True(w.t, ok)
	require.NoError(w.t, urlTest.Start(adapter.StartStateStart, &adapter.Scope{}))
	w.manager.add(urlTest)
	w.t.Cleanup(func() { _ = urlTest.Close() })
	return urlTest
}

func (w *chainAssocWorld) loadBalance(tag string, members ...string) *LoadBalance {
	w.t.Helper()
	created, err := NewLoadBalance(w.ctx, nil, log.NewNOPFactory().NewLogger(tag), tag, option.LoadBalanceOutboundOptions{
		Outbounds: members,
	})
	require.NoError(w.t, err)
	group, ok := created.(*LoadBalance)
	require.True(w.t, ok)
	require.NoError(w.t, group.Start(adapter.StartStateStart, &adapter.Scope{}))
	w.manager.add(group)
	w.t.Cleanup(func() { _ = group.Close() })
	return group
}

func chainAssocBaseContext() context.Context {
	return I.ContextWithIsExternalConnection(context.Background(), true)
}

func chainAssocContext(t *testing.T, world *chainAssocWorld) (context.Context, func()) {
	t.Helper()
	ctx, release, err := D.WithAssociation(chainAssocBaseContext(), world.manager)
	require.NoError(t, err)
	return ctx, release
}

func requireChainAssocNoUsers(t *testing.T, manager *chainAssocManager, outbounds ...adapter.Outbound) {
	t.Helper()
	for _, outbound := range outbounds {
		users, _ := manager.counts(outbound)
		require.Zero(t, users, "lease still held for %s", outbound.Tag())
	}
}

func TestLoadBalanceAssociationPinsOneMemberAndContinuesBalancingLater(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	lb := world.loadBalance("lb", "a", "b")

	ctx1, release1 := chainAssocContext(t, world)
	conn, err := lb.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	packet, err := lb.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)

	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Empty(t, b.callLog())
	require.Equal(t, uint64(1), lb.CommittedSelections(), "both legs belong to one flow and commit once")
	users, _ := world.manager.counts(a)
	require.Equal(t, 1, users, "the scope is the only lease holder after both hand-offs returned")

	release1()
	release1()
	requireChainAssocNoUsers(t, world.manager, a, b)
	_ = conn.Close()
	_ = packet.Close()

	ctx2, release2 := chainAssocContext(t, world)
	_, err = lb.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = lb.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	require.Equal(t, uint64(2), lb.CommittedSelections())
	release2()
	requireChainAssocNoUsers(t, world.manager, a, b)
	a.resetLog()
	b.resetLog()

	ctx3, release3 := chainAssocContext(t, world)
	_, err = lb.DialContext(ctx3, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = lb.DialContext(ctx3, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Equal(t, uint64(3), lb.CommittedSelections())
	release3()
	requireChainAssocNoUsers(t, world.manager, a, b)
}

func TestAssociationScopeCoordinatesParallelDialsOfOneGroup(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	lb := world.loadBalance("lb", "a", "b")
	ctx, release := chainAssocContext(t, world)

	const workers = 16
	start := make(chan struct{})
	results := make(chan error, workers)
	var waitGroup sync.WaitGroup
	for index := 0; index < workers; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			conn, err := lb.DialContext(ctx, N.NetworkTCP, chainAssocTarget)
			if conn != nil {
				_ = conn.Close()
			}
			results <- err
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	require.Equal(t, uint64(1), lb.CommittedSelections(), "parallel callers in one scope must commit the group choice once")
	require.Len(t, a.callLog(), workers, "every parallel caller must dial the one pinned member")
	require.Empty(t, b.callLog())
	release()
	requireChainAssocNoUsers(t, world.manager, a, b)

	next, nextRelease := chainAssocContext(t, world)
	conn, err := lb.DialContext(next, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_ = conn.Close()
	require.Equal(t, []string{"b/tcp"}, b.callLog())
	nextRelease()
}

func TestIndependentAssociationScopesBalanceConcurrentlyWithoutCrossTalk(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	lb := world.loadBalance("lb", "a", "b")

	const sessions = 20
	start := make(chan struct{})
	results := make(chan error, sessions)
	var waitGroup sync.WaitGroup
	for index := 0; index < sessions; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			ctx, release, err := D.WithAssociation(chainAssocBaseContext(), world.manager)
			if err != nil {
				results <- err
				return
			}
			defer release()
			tcpConn, err := lb.DialContext(ctx, N.NetworkTCP, chainAssocTarget)
			if err != nil {
				results <- err
				return
			}
			udpConn, err := lb.DialContext(ctx, N.NetworkUDP, chainAssocTarget)
			if err != nil {
				_ = tcpConn.Close()
				results <- err
				return
			}
			_ = tcpConn.Close()
			_ = udpConn.Close()
			results <- nil
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	require.Equal(t, uint64(sessions), lb.CommittedSelections(), "each independent association commits exactly one group selection")
	for _, leaf := range []*chainAssocLeaf{a, b} {
		tcpCount, udpCount := 0, 0
		for _, call := range leaf.callLog() {
			switch call[len(leaf.tag)+1:] {
			case "tcp":
				tcpCount++
			case "udp":
				udpCount++
			}
		}
		require.Equal(t, sessions/2, tcpCount, "%s TCP legs", leaf.tag)
		require.Equal(t, sessions/2, udpCount, "%s UDP legs", leaf.tag)
	}
	requireChainAssocNoUsers(t, world.manager, a, b)
}

func TestLoadBalanceAssociationListenEntryDoesNotCommitAgain(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	lb := world.loadBalance("lb", "a", "b")

	ctx, release := chainAssocContext(t, world)
	_, err := lb.DialContext(ctx, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	packet, err := lb.ListenPacket(ctx, chainAssocTarget)
	require.NoError(t, err)
	require.NoError(t, packet.Close())
	require.Equal(t, []string{"a/tcp", "a/listen"}, a.callLog())
	require.Equal(t, uint64(1), lb.CommittedSelections())
	release()

	next, nextRelease := chainAssocContext(t, world)
	packet, err = lb.ListenPacket(next, chainAssocTarget)
	require.NoError(t, err)
	require.NoError(t, packet.Close())
	require.Equal(t, []string{"b/listen"}, b.callLog())
	require.Equal(t, uint64(2), lb.CommittedSelections())
	nextRelease()
}

func TestSelectorAssociationKeepsPinnedObjectAcrossSwitch(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	selector := world.selector("selector", "a", "b")

	ctx1, release1 := chainAssocContext(t, world)
	conn, err := selector.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp"}, a.callLog())
	require.True(t, selector.SelectOutbound("b"))
	require.Same(t, b, selector.Selected(N.NetworkUDP))

	packet, err := selector.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Empty(t, b.callLog())
	require.Same(t, b, selector.Selected(N.NetworkUDP), "the association must not rewrite the live selection")
	release1()
	requireChainAssocNoUsers(t, world.manager, a, b)
	_ = conn.Close()
	_ = packet.Close()

	ctx2, release2 := chainAssocContext(t, world)
	_, err = selector.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = selector.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	release2()
	requireChainAssocNoUsers(t, world.manager, a, b)
}

func TestSelectorAssociationInFlightSwitchCancelsAndNextSessionUsesNewMember(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	entered := make(chan struct{}, 1)
	never := make(chan struct{})
	defer close(never)
	a.entered = entered
	a.block = never
	selector := world.selector("selector", "a", "b")

	base, cancel := context.WithCancel(chainAssocBaseContext())
	defer cancel()
	ctx1, release1, err := D.WithAssociation(base, world.manager)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		_, dialErr := selector.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
		done <- dialErr
	}()
	<-entered
	require.True(t, selector.SelectOutbound("b"))
	select {
	case err = <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the selector switch did not cancel the pending association")
	}
	release1()
	requireChainAssocNoUsers(t, world.manager, a, b)

	next, nextRelease := chainAssocContext(t, world)
	_, err = selector.DialContext(next, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = selector.DialContext(next, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	nextRelease()
	requireChainAssocNoUsers(t, world.manager, a, b)
}

func TestURLTestAssociationReusesTCPChoiceForUDPWithoutChangingState(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	urlTest := world.urlTest("url-test", "a", "b")
	group := urlTest.currentGroup()
	require.NotNil(t, group)
	group.selected.Store(&selectedState{tcp: a, udp: b})

	// Existing per-network behavior: without an association the two legs can split.
	connA, err := urlTest.DialContext(chainAssocBaseContext(), N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	connB, err := urlTest.DialContext(chainAssocBaseContext(), N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp"}, a.callLog())
	require.Equal(t, []string{"b/udp"}, b.callLog())
	a.resetLog()
	b.resetLog()
	_ = connA.Close()
	_ = connB.Close()

	ctx1, release1 := chainAssocContext(t, world)
	conn, err := urlTest.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	packet, err := urlTest.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Empty(t, b.callLog())
	state := group.selected.Load()
	require.Same(t, a, state.tcp)
	require.Same(t, b, state.udp, "the association must not rewrite URLTest's per-network state")
	release1()
	requireChainAssocNoUsers(t, world.manager, a, b)
	_ = conn.Close()
	_ = packet.Close()

	group.selected.Store(&selectedState{tcp: b, udp: a})
	ctx2, release2 := chainAssocContext(t, world)
	_, err = urlTest.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = urlTest.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog(), "a later association starts from the new selection")
	release2()
	requireChainAssocNoUsers(t, world.manager, a, b)
}

func TestURLTestAssociationRefusesATCPOnlyTCPChoice(t *testing.T) {
	world := newChainAssocWorld(t)
	tcpOnly := world.leaf("tcp-only", N.NetworkTCP)
	dual := world.leaf("dual")
	urlTest := world.urlTest("url-test", "tcp-only", "dual")
	group := urlTest.currentGroup()
	require.NotNil(t, group)
	group.selected.Store(&selectedState{tcp: tcpOnly, udp: dual})

	ctx, release := chainAssocContext(t, world)
	conn, err := urlTest.DialContext(ctx, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = urlTest.DialContext(ctx, N.NetworkUDP, chainAssocTarget)
	require.ErrorContains(t, err, "does not support network udp")
	require.Equal(t, []string{"tcp-only/tcp", "tcp-only/udp"}, tcpOnly.callLog(), "the pinned member receives the actual UDP attempt")
	require.Empty(t, dual.callLog(), "the association must not silently switch to the UDP member")
	_ = conn.Close()
	release()
	requireChainAssocNoUsers(t, world.manager, tcpOnly, dual)
}

func TestLoadBalanceAssociationReportsPinnedMemberUnableToCarryUDP(t *testing.T) {
	world := newChainAssocWorld(t)
	tcpOnly := world.leaf("tcp-only", N.NetworkTCP)
	dual := world.leaf("dual")
	lb := world.loadBalance("lb", "tcp-only", "dual")

	ctx1, release1 := chainAssocContext(t, world)
	conn, err := lb.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = lb.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.ErrorContains(t, err, "does not support network udp")
	require.Equal(t, []string{"tcp-only/tcp", "tcp-only/udp"}, tcpOnly.callLog())
	require.Empty(t, dual.callLog())
	require.Equal(t, uint64(1), lb.CommittedSelections())
	_ = conn.Close()
	release1()
	requireChainAssocNoUsers(t, world.manager, tcpOnly, dual)

	ctx2, release2 := chainAssocContext(t, world)
	_, err = lb.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = lb.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"dual/tcp", "dual/udp"}, dual.callLog())
	release2()
	requireChainAssocNoUsers(t, world.manager, tcpOnly, dual)
}

func TestAssociationPinsEveryNestedLevelAndRotatesNextSession(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	c := world.leaf("c")
	inner := world.loadBalance("inner", "a", "b")
	middle := world.selector("middle", "inner")
	outer := world.loadBalance("outer", "middle", "c")

	ctx1, release1 := chainAssocContext(t, world)
	_, err := outer.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = outer.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Equal(t, uint64(1), outer.CommittedSelections())
	require.Equal(t, uint64(1), inner.CommittedSelections())
	require.Same(t, inner, middle.Selected(N.NetworkUDP))
	release1()
	requireChainAssocNoUsers(t, world.manager, a, b, c, inner, middle)

	ctx2, release2 := chainAssocContext(t, world)
	_, err = outer.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = outer.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"c/tcp", "c/udp"}, c.callLog())
	require.Equal(t, uint64(2), outer.CommittedSelections())
	require.Equal(t, uint64(1), inner.CommittedSelections())
	release2()
	requireChainAssocNoUsers(t, world.manager, a, b, c, inner, middle)

	ctx3, release3 := chainAssocContext(t, world)
	_, err = outer.DialContext(ctx3, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = outer.DialContext(ctx3, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	require.Equal(t, uint64(3), outer.CommittedSelections())
	require.Equal(t, uint64(2), inner.CommittedSelections())
	release3()
	requireChainAssocNoUsers(t, world.manager, a, b, c, inner, middle)
}

func TestAssociationLeaseKeepsPinnedMemberAliveUntilScopeRelease(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	selector := world.selector("selector", "a", "b")

	ctx1, release1 := chainAssocContext(t, world)
	conn, err := selector.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	users, closed := world.manager.counts(a)
	require.Equal(t, 1, users)
	require.Zero(t, closed)

	// Model the old object being retired after the control leg has completed.
	world.manager.retire(a)
	users, closed = world.manager.counts(a)
	require.Equal(t, 1, users)
	require.Zero(t, closed, "a retired object must stay usable while the association lease is held")
	require.True(t, selector.SelectOutbound("b"))
	require.Same(t, b, selector.Selected(N.NetworkUDP))

	packet, err := selector.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Same(t, b, selector.Selected(N.NetworkUDP))
	users, closed = world.manager.counts(a)
	require.Equal(t, 1, users)
	require.Zero(t, closed)

	release1()
	users, closed = world.manager.counts(a)
	require.Zero(t, users)
	require.Equal(t, 1, closed, "the retired object closes exactly once when the scope releases its last lease")
	_ = conn.Close()
	_ = packet.Close()

	ctx2, release2 := chainAssocContext(t, world)
	_, err = selector.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = selector.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	release2()
	users, closed = world.manager.counts(a)
	require.Zero(t, users)
	require.Equal(t, 1, closed)
}

func TestURLTestAssociationSurvivesGenerationReplacementUntilScopeRelease(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	urlTest := world.urlTest("url-test", "a", "b")
	oldGroup := urlTest.currentGroup()
	require.NotNil(t, oldGroup)
	oldGroup.selected.Store(&selectedState{tcp: a, udp: a})

	ctx1, release1 := chainAssocContext(t, world)
	_, err := urlTest.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	users, _ := world.manager.counts(a)
	require.Equal(t, 1, users)

	world.manager.retire(a)
	replacement, err := urlTest.buildGroup([]adapter.Outbound{a, b})
	require.NoError(t, err)
	require.NotNil(t, replacement)
	replacement.selected.Store(&selectedState{tcp: b, udp: b})
	urlTest.group.Store(replacement)
	require.NoError(t, oldGroup.Close())

	_, err = urlTest.DialContext(ctx1, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err, "the pinned object must remain usable across a URLTest generation replacement")
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	users, closed := world.manager.counts(a)
	require.Equal(t, 1, users)
	require.Zero(t, closed)
	release1()
	users, closed = world.manager.counts(a)
	require.Zero(t, users)
	require.Equal(t, 1, closed)

	ctx2, release2 := chainAssocContext(t, world)
	_, err = urlTest.DialContext(ctx2, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = urlTest.DialContext(ctx2, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	release2()
}

func TestAssociationCancellationReleasesLeaseAndNextSessionEstablishes(t *testing.T) {
	world := newChainAssocWorld(t)
	a := world.leaf("a")
	b := world.leaf("b")
	entered := make(chan struct{}, 1)
	never := make(chan struct{})
	defer close(never)
	a.entered = entered
	a.block = never
	lb := world.loadBalance("lb", "a", "b")

	base, cancel := context.WithCancel(chainAssocBaseContext())
	defer cancel()
	ctx1, release1, err := D.WithAssociation(base, world.manager)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		_, dialErr := lb.DialContext(ctx1, N.NetworkTCP, chainAssocTarget)
		done <- dialErr
	}()
	<-entered
	users, _ := world.manager.counts(a)
	require.Equal(t, 1, users)
	cancel()
	select {
	case err = <-done:
		require.Error(t, err)
		require.True(t, errors.Is(err, context.Canceled))
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled association dial did not return")
	}
	release1()
	requireChainAssocNoUsers(t, world.manager, a, b)

	next, nextRelease := chainAssocContext(t, world)
	_, err = lb.DialContext(next, N.NetworkTCP, chainAssocTarget)
	require.NoError(t, err)
	_, err = lb.DialContext(next, N.NetworkUDP, chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	nextRelease()
	requireChainAssocNoUsers(t, world.manager, a, b)
}

func TestSelectorAssociationScopeWorksAsADirectSocksClientDialer(t *testing.T) {
	world := newChainAssocWorld(t)
	healthy := newSocksAssociationLeaf("healthy")
	world.manager.add(healthy)
	selector := world.selector("selector", "healthy")
	client := newSocksAssociationClient(selector)

	packet, err := client.ListenPacket(context.Background(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"healthy/tcp", "healthy/udp"}, healthy.callLog())
	users, _ := world.manager.counts(healthy)
	require.Equal(t, 1, users, "a group used directly as the SOCKS client dialer still owns the scope lease")
	require.NoError(t, packet.Close())
	requireChainAssocNoUsers(t, world.manager, healthy)
}

// socksAssociationLeaf speaks just enough SOCKS5 for the real sing Client to complete
// its handshake using a net.Pipe, and records every client-side socket Close.
type socksAssociationLeaf struct {
	adapter.Outbound
	tag          string
	networks     []string
	handshakeRep byte
	udpErr       error
	echoUDP      bool
	access       sync.Mutex
	calls        []string
	created      []*socksAssociationConn
}

func newSocksAssociationLeaf(tag string) *socksAssociationLeaf {
	return &socksAssociationLeaf{tag: tag, networks: []string{N.NetworkTCP, N.NetworkUDP}}
}

func (l *socksAssociationLeaf) Type() string      { return "socks-association-leaf" }
func (l *socksAssociationLeaf) Tag() string       { return l.tag }
func (l *socksAssociationLeaf) Network() []string { return l.networks }

func (l *socksAssociationLeaf) record(operation string, conn *socksAssociationConn) {
	l.access.Lock()
	l.calls = append(l.calls, l.tag+"/"+operation)
	if conn != nil {
		l.created = append(l.created, conn)
	}
	l.access.Unlock()
}

func (l *socksAssociationLeaf) DialContext(ctx context.Context, network string, _ M.Socksaddr) (net.Conn, error) {
	network = N.NetworkName(network)
	if network == N.NetworkUDP {
		if l.udpErr != nil {
			l.record(network, nil)
			return nil, l.udpErr
		}
		client, server := net.Pipe()
		conn := &socksAssociationConn{Conn: client}
		l.record(network, conn)
		go func() {
			defer server.Close()
			if l.echoUDP {
				_, _ = io.Copy(server, server)
				return
			}
			_, _ = io.Copy(io.Discard, server)
		}()
		return conn, nil
	}
	if network != N.NetworkTCP {
		return nil, N.ErrUnknownNetwork
	}
	client, server := net.Pipe()
	conn := &socksAssociationConn{Conn: client}
	l.record(network, conn)
	go func() {
		defer server.Close()
		var greeting [3]byte
		if _, err := io.ReadFull(server, greeting[:]); err != nil {
			return
		}
		if _, err := server.Write([]byte{5, 0}); err != nil {
			return
		}
		var request [10]byte
		if _, err := io.ReadFull(server, request[:]); err != nil {
			return
		}
		reply := l.handshakeRep
		if _, err := server.Write([]byte{5, reply, 0, 1, 192, 0, 2, 8, 7, 208}); err != nil {
			return
		}
		if reply != 0 {
			return
		}
		_, _ = io.Copy(io.Discard, server)
	}()
	return conn, nil
}

func (l *socksAssociationLeaf) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("unexpected ListenPacket")
}

func (l *socksAssociationLeaf) callLog() []string {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]string(nil), l.calls...)
}

func (l *socksAssociationLeaf) conns() []*socksAssociationConn {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]*socksAssociationConn(nil), l.created...)
}

type socksAssociationConn struct {
	net.Conn
	closes atomic.Int32
}

func (c *socksAssociationConn) Close() error {
	c.closes.Add(1)
	if c.Conn == nil {
		return nil
	}
	return c.Conn.Close()
}

func newSocksAssociationClient(detour N.Dialer) *S.Client {
	client := S.NewClient(detour, M.ParseSocksaddr("192.0.2.7:1080"), S.Version5, "", "")
	client.SetHandshakeTimeout(time.Second)
	return client
}

func TestSocksAssociationHandshakeFailureReleasesScopeAndNextSessionUsesNextMember(t *testing.T) {
	world := newChainAssocWorld(t)
	failing := newSocksAssociationLeaf("failing")
	failing.handshakeRep = 2
	world.manager.add(failing)
	healthy := newSocksAssociationLeaf("healthy")
	world.manager.add(healthy)
	lb := world.loadBalance("lb", "failing", "healthy")
	client := newSocksAssociationClient(D.NewDetour(world.manager, "lb", true))

	_, err := client.ListenPacket(context.Background(), chainAssocTarget)
	require.Error(t, err)
	require.Equal(t, []string{"failing/tcp"}, failing.callLog(), "the handshake failure happens before the relay leg")
	require.Empty(t, healthy.callLog())
	require.Equal(t, uint64(1), lb.CommittedSelections())
	requireChainAssocNoUsers(t, world.manager, failing, healthy)
	for _, conn := range failing.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1), "a failed handshake must close its control socket")
	}

	packet, err := client.ListenPacket(context.Background(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"healthy/tcp", "healthy/udp"}, healthy.callLog())
	require.Equal(t, uint64(2), lb.CommittedSelections(), "the complete failed association consumed exactly one choice")
	users, _ := world.manager.counts(healthy)
	require.Equal(t, 1, users, "the successful association keeps its scope lease until its returned connection is closed")
	failingUsers, _ := world.manager.counts(failing)
	require.Zero(t, failingUsers)
	for _, conn := range healthy.conns() {
		require.Zero(t, conn.closes.Load(), "both successful sockets remain owned by the returned packet connection")
	}
	require.Len(t, healthy.conns(), 2)
	require.NoError(t, packet.Close())
	requireChainAssocNoUsers(t, world.manager, failing, healthy)
	for _, conn := range healthy.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1), "closing the association must close both sockets")
	}
}

func TestSocksAssociationRelayDialFailureReleasesScopeAndNextSessionSucceeds(t *testing.T) {
	world := newChainAssocWorld(t)
	failing := newSocksAssociationLeaf("failing")
	failing.udpErr = errors.New("relay dial refused")
	world.manager.add(failing)
	healthy := newSocksAssociationLeaf("healthy")
	world.manager.add(healthy)
	lb := world.loadBalance("lb", "failing", "healthy")
	client := newSocksAssociationClient(D.NewDetour(world.manager, "lb", true))

	_, err := client.ListenPacket(context.Background(), chainAssocTarget)
	require.ErrorContains(t, err, "relay dial refused")
	require.Equal(t, []string{"failing/tcp", "failing/udp"}, failing.callLog())
	require.Equal(t, uint64(1), lb.CommittedSelections())
	requireChainAssocNoUsers(t, world.manager, failing, healthy)
	for _, conn := range failing.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1), "a failed relay dial must close the control socket")
	}

	packet, err := client.ListenPacket(context.Background(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"healthy/tcp", "healthy/udp"}, healthy.callLog())
	require.Equal(t, uint64(2), lb.CommittedSelections())
	users, _ := world.manager.counts(healthy)
	require.Equal(t, 1, users, "the successful association keeps its scope lease until Close")
	require.NoError(t, packet.Close())
	requireChainAssocNoUsers(t, world.manager, failing, healthy)
}

// beforeRelayDialBarrier stops the first relay-network dial immediately before
// it reaches the group. The SOCKS handshake has completed at this point and the
// control connection is already registered as established, exactly the window
// the review reproduced.
type beforeRelayDialBarrier struct {
	N.Dialer
	blockNextUDP atomic.Bool
	udpReached   chan struct{}
	proceed      chan struct{}
	releaseOnce  sync.Once
}

func newBeforeRelayDialBarrier(next N.Dialer) *beforeRelayDialBarrier {
	barrier := &beforeRelayDialBarrier{
		Dialer:     next,
		udpReached: make(chan struct{}),
		proceed:    make(chan struct{}),
	}
	barrier.blockNextUDP.Store(true)
	return barrier
}

func (d *beforeRelayDialBarrier) release() {
	d.releaseOnce.Do(func() { close(d.proceed) })
}

func (d *beforeRelayDialBarrier) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) == N.NetworkUDP && d.blockNextUDP.CompareAndSwap(true, false) {
		close(d.udpReached)
		<-d.proceed
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

func (d *beforeRelayDialBarrier) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return d.Dialer.ListenPacket(ctx, destination)
}

func (d *beforeRelayDialBarrier) Upstream() any { return d.Dialer }

// afterRelayDialBarrier lets the relay dial complete through the group and
// blocks its result on the way back to the SOCKS client. Both the TCP control
// and UDP relay sockets exist and are registered with the group's interrupt
// list while the barrier is held.
type afterRelayDialBarrier struct {
	N.Dialer
	blockNextUDP atomic.Bool
	relayDialed  chan struct{}
	proceed      chan struct{}
	releaseOnce  sync.Once
}

func newAfterRelayDialBarrier(next N.Dialer) *afterRelayDialBarrier {
	barrier := &afterRelayDialBarrier{
		Dialer:      next,
		relayDialed: make(chan struct{}),
		proceed:     make(chan struct{}),
	}
	barrier.blockNextUDP.Store(true)
	return barrier
}

func (d *afterRelayDialBarrier) release() {
	d.releaseOnce.Do(func() { close(d.proceed) })
}

func (d *afterRelayDialBarrier) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if N.NetworkName(network) == N.NetworkUDP && err == nil && d.blockNextUDP.CompareAndSwap(true, false) {
		close(d.relayDialed)
		<-d.proceed
	}
	return conn, err
}

func (d *afterRelayDialBarrier) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return d.Dialer.ListenPacket(ctx, destination)
}

func (d *afterRelayDialBarrier) Upstream() any { return d.Dialer }

type relayAssociationResult struct {
	conn net.PacketConn
	err  error
}

func startRelayAssociation(client *S.Client) <-chan relayAssociationResult {
	result := make(chan relayAssociationResult, 1)
	go func() {
		conn, err := client.ListenPacket(chainAssocBaseContext(), chainAssocTarget)
		result <- relayAssociationResult{conn: conn, err: err}
	}()
	return result
}

func requireAssociationEcho(t *testing.T, conn net.PacketConn, payload string) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err := conn.WriteTo([]byte(payload), chainAssocTarget.NetAddr())
	require.NoError(t, err)
	buffer := make([]byte, 65535)
	read, _, err := conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, payload, string(buffer[:read]))
}

func requireAssociationLeaseReturned(t *testing.T, manager *chainAssocManager, outbound adapter.Outbound) {
	t.Helper()
	acquired, returned := manager.leaseCounts(outbound)
	require.Equal(t, 1, acquired)
	require.Equal(t, 1, returned)
	users, _ := manager.counts(outbound)
	require.Zero(t, users)
}

func TestSelectorAssociationInterruptAfterHandshakeFailsAndNextSessionUsesNewMember(t *testing.T) {
	world := newChainAssocWorld(t)
	a := newSocksAssociationLeaf("a")
	b := newSocksAssociationLeaf("b")
	world.manager.add(a)
	world.manager.add(b)
	selector := world.selectorWithInterrupt("selector", true, "a", "b")
	barrier := newBeforeRelayDialBarrier(D.NewDetour(world.manager, "selector", true))
	defer barrier.release()
	client := newSocksAssociationClient(barrier)
	client.SetHandshakeTimeout(5 * time.Second)

	result := startRelayAssociation(client)
	<-barrier.udpReached
	require.Same(t, a, selector.Selected(N.NetworkUDP), "the control leg was selected before the switch")
	require.True(t, selector.SelectOutbound("b"))
	barrier.release()
	select {
	case outcome := <-result:
		require.Nil(t, outcome.conn)
		require.ErrorIs(t, outcome.err, D.ErrAssociationInterrupted)
	case <-time.After(5 * time.Second):
		t.Fatal("interrupted association did not return")
	}

	require.Equal(t, []string{"a/tcp"}, a.callLog(), "the relay dial must not start after the control socket was cut")
	require.Empty(t, b.callLog(), "the interrupted association must not switch to B for its remaining leg")
	require.Len(t, a.conns(), 1)
	for _, conn := range a.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1), "the already-open control socket must be closed")
	}
	requireAssociationLeaseReturned(t, world.manager, a)
	requireChainAssocNoUsers(t, world.manager, a, b)
	require.Zero(t, mustLeaseCount(t, world.manager, b))

	next, err := client.ListenPacket(chainAssocBaseContext(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	require.Equal(t, []string{"a/tcp"}, a.callLog())
	require.NoError(t, next.Close())
	requireAssociationLeaseReturned(t, world.manager, b)
	requireAssociationLeaseReturned(t, world.manager, a)
}

func mustLeaseCount(t *testing.T, manager *chainAssocManager, outbound adapter.Outbound) int {
	t.Helper()
	acquired, _ := manager.leaseCounts(outbound)
	return acquired
}

func TestSelectorAssociationNonInterruptingSwitchFinishesSamePathAndCarriesUDP(t *testing.T) {
	world := newChainAssocWorld(t)
	a := newSocksAssociationLeaf("a")
	a.echoUDP = true
	b := newSocksAssociationLeaf("b")
	world.manager.add(a)
	world.manager.add(b)
	selector := world.selectorWithInterrupt("selector", false, "a", "b")
	barrier := newBeforeRelayDialBarrier(D.NewDetour(world.manager, "selector", true))
	defer barrier.release()
	client := newSocksAssociationClient(barrier)
	client.SetHandshakeTimeout(5 * time.Second)

	result := startRelayAssociation(client)
	<-barrier.udpReached
	require.True(t, selector.SelectOutbound("b"))
	require.Same(t, b, selector.Selected(N.NetworkUDP))
	barrier.release()
	var association relayAssociationResult
	select {
	case association = <-result:
	case <-time.After(5 * time.Second):
		t.Fatal("non-interrupting switch association did not return")
	}
	require.NoError(t, association.err)
	require.NotNil(t, association.conn)
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog(), "the selected association keeps its pinned path")
	require.Empty(t, b.callLog())
	require.Same(t, b, selector.Selected(N.NetworkUDP), "the live selection still moved to B for future sessions")
	require.Len(t, a.conns(), 2)
	for _, conn := range a.conns() {
		require.Zero(t, conn.closes.Load(), "the allowed old association keeps both sockets open")
	}
	acquired, returned := world.manager.leaseCounts(a)
	require.Equal(t, 1, acquired)
	require.Zero(t, returned, "the successful association keeps its lease until Close")

	requireAssociationEcho(t, association.conn, "non-interrupting-switch-echo")
	require.NoError(t, association.conn.Close())
	for _, conn := range a.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1), "closing the association releases both sockets")
	}
	requireAssociationLeaseReturned(t, world.manager, a)

	next, err := client.ListenPacket(chainAssocBaseContext(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	require.NoError(t, next.Close())
	requireAssociationLeaseReturned(t, world.manager, b)
}

func TestSelectorAssociationInterruptDuringRelayDialClosesBothSocketsAndReleasesLease(t *testing.T) {
	world := newChainAssocWorld(t)
	a := newSocksAssociationLeaf("a")
	b := newSocksAssociationLeaf("b")
	world.manager.add(a)
	world.manager.add(b)
	selector := world.selectorWithInterrupt("selector", true, "a", "b")
	barrier := newAfterRelayDialBarrier(D.NewDetour(world.manager, "selector", true))
	defer barrier.release()
	client := newSocksAssociationClient(barrier)
	client.SetHandshakeTimeout(5 * time.Second)

	result := startRelayAssociation(client)
	<-barrier.relayDialed
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Len(t, a.conns(), 2) // both exist when the switch lands
	require.True(t, selector.SelectOutbound("b"))
	barrier.release()
	select {
	case outcome := <-result:
		require.Nil(t, outcome.conn)
		require.ErrorIs(t, outcome.err, D.ErrAssociationInterrupted)
	case <-time.After(5 * time.Second):
		t.Fatal("interrupted relay dial did not return")
	}
	require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
	require.Empty(t, b.callLog())
	for _, conn := range a.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1), "both the old TCP control and UDP relay sockets must be closed")
	}
	requireAssociationLeaseReturned(t, world.manager, a)
	requireChainAssocNoUsers(t, world.manager, a, b)

	next, err := client.ListenPacket(chainAssocBaseContext(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	require.NoError(t, next.Close())
	requireAssociationLeaseReturned(t, world.manager, b)
}

func TestURLTestAssociationInterruptAfterHandshakeHonorsConnectionSetting(t *testing.T) {
	for _, interrupt := range []bool{true, false} {
		name := "allows_established_connection_and_continues_pinned_path"
		if interrupt {
			name = "closes_connection_and_fails_association"
		}
		t.Run(name, func(t *testing.T) {
			world := newChainAssocWorld(t)
			a := newSocksAssociationLeaf("a")
			a.echoUDP = true
			b := newSocksAssociationLeaf("b")
			world.manager.add(a)
			world.manager.add(b)
			urlTest := world.urlTest("url-test", "a", "b")
			group := urlTest.currentGroup()
			require.NotNil(t, group)
			group.selected.Store(&selectedState{tcp: a, udp: a})
			barrier := newBeforeRelayDialBarrier(D.NewDetour(world.manager, "url-test", true))
			defer barrier.release()
			client := newSocksAssociationClient(barrier)
			client.SetHandshakeTimeout(5 * time.Second)

			result := startRelayAssociation(client)
			<-barrier.udpReached
			group.selected.Store(&selectedState{tcp: b, udp: b})
			group.interruptGroup.InterruptSelection(interrupt)
			barrier.release()
			var outcome relayAssociationResult
			select {
			case outcome = <-result:
			case <-time.After(5 * time.Second):
				t.Fatal("URLTest association did not return")
			}
			if interrupt {
				require.Nil(t, outcome.conn)
				require.ErrorIs(t, outcome.err, D.ErrAssociationInterrupted)
				require.Equal(t, []string{"a/tcp"}, a.callLog())
				require.Len(t, a.conns(), 1)
				require.Empty(t, b.callLog())
				requireAssociationLeaseReturned(t, world.manager, a)
			} else {
				require.NoError(t, outcome.err)
				require.NotNil(t, outcome.conn)
				require.Equal(t, []string{"a/tcp", "a/udp"}, a.callLog())
				require.Empty(t, b.callLog())
				require.Len(t, a.conns(), 2)
				requireAssociationEcho(t, outcome.conn, "urltest-non-interrupting-switch-echo")
				require.NoError(t, outcome.conn.Close())
				requireAssociationLeaseReturned(t, world.manager, a)
			}
			requireChainAssocNoUsers(t, world.manager, a, b)

			next, err := client.ListenPacket(chainAssocBaseContext(), chainAssocTarget)
			require.NoError(t, err)
			require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
			require.NoError(t, next.Close())
			requireAssociationLeaseReturned(t, world.manager, b)
		})
	}
}

func TestNestedSelectorAssociationInterruptAfterHandshakeInvalidatesWholeScope(t *testing.T) {
	world := newChainAssocWorld(t)
	a := newSocksAssociationLeaf("a")
	b := newSocksAssociationLeaf("b")
	world.manager.add(a)
	world.manager.add(b)
	inner := world.selectorWithInterrupt("inner", true, "a", "b")
	outer := world.selector("outer", "inner")
	barrier := newBeforeRelayDialBarrier(D.NewDetour(world.manager, "outer", true))
	defer barrier.release()
	client := newSocksAssociationClient(barrier)
	client.SetHandshakeTimeout(5 * time.Second)

	result := startRelayAssociation(client)
	<-barrier.udpReached
	require.True(t, inner.SelectOutbound("b"))
	require.Same(t, inner, outer.Selected(N.NetworkUDP))
	barrier.release()
	select {
	case outcome := <-result:
		require.Nil(t, outcome.conn)
		require.ErrorIs(t, outcome.err, D.ErrAssociationInterrupted)
	case <-time.After(5 * time.Second):
		t.Fatal("nested interrupted association did not return")
	}
	require.Equal(t, []string{"a/tcp"}, a.callLog())
	require.Empty(t, b.callLog())
	require.Len(t, a.conns(), 1)
	for _, conn := range a.conns() {
		require.GreaterOrEqual(t, conn.closes.Load(), int32(1))
	}
	requireAssociationLeaseReturned(t, world.manager, a)
	requireAssociationLeaseReturned(t, world.manager, inner)

	next, err := client.ListenPacket(chainAssocBaseContext(), chainAssocTarget)
	require.NoError(t, err)
	require.Equal(t, []string{"b/tcp", "b/udp"}, b.callLog())
	require.NoError(t, next.Close())
	requireAssociationLeaseReturned(t, world.manager, b)
}
