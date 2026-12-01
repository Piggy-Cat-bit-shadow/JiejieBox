package clashapi

// Regression tests for the outbound lease the Clash delay probes must hold while they dial.
//
// # The defect these pin
//
// /proxies/{name}/delay resolves a leaf and calls urltest.Measure on that OBJECT; /group/{name}/delay
// re-reads a group's members and hands the objects to the measurement batch. Neither path goes through
// a group's DialContext, so neither takes the manager's hand-off lease. A provider update that
// replaces a tag can therefore retire and close the object between the read and the dial, and the
// probe dials a closed node (observed as a 503 although a valid replacement was published).
//
// # What the fixture reproduces
//
// leaseProbeManager is the manager capability the probe now uses. It scripts the exact timing:
// the object the probe first obtained is already retired (AcquireOutbound refuses it), while the tag
// resolves to the published replacement. The tests assert the probe dials the replacement, that the
// lease is outstanding DURING DialContext (count 1), and that it is back to 0 after the handler
// returns. With the lease removed, the probe dials the retired object, so every one of those
// assertions fails - see the judgement run in the evidence log.

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// leaseProbeMember is a leaf node that records its dials and how many leases were outstanding when it
// was dialled.
type leaseProbeMember struct {
	tag     string
	manager *leaseProbeManager

	dials            atomic.Int32
	leasesDuringDial atomic.Int32
}

func (m *leaseProbeMember) Type() string           { return "direct" }
func (m *leaseProbeMember) Tag() string            { return m.tag }
func (m *leaseProbeMember) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (m *leaseProbeMember) Dependencies() []string { return nil }

func (m *leaseProbeMember) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	m.dials.Add(1)
	m.leasesDuringDial.Store(m.manager.activeLeases())
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, destination.String())
}

func (m *leaseProbeMember) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, E.New("not used")
}

// leaseProbeManager is an outbound manager implementing the OPTIONAL lease capability.
//
// published holds what the tag resolves to now. staleFirst, when set for a tag, is what the FIRST read
// of that tag returns: that is the publication which retires the object between the probe's read and
// its dial.
type leaseProbeManager struct {
	adapter.OutboundManager

	mu         sync.Mutex
	published  map[string]adapter.Outbound
	staleFirst map[string]adapter.Outbound
	served     map[string]bool

	leases    atomic.Int32
	maxLeases atomic.Int32
}

func newLeaseProbeManager(published map[string]adapter.Outbound) *leaseProbeManager {
	return &leaseProbeManager{
		published:  published,
		staleFirst: make(map[string]adapter.Outbound),
		served:     make(map[string]bool),
	}
}

func (m *leaseProbeManager) Outbounds() []adapter.Outbound {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := make([]adapter.Outbound, 0, len(m.published))
	for _, object := range m.published {
		list = append(list, object)
	}
	return list
}

func (m *leaseProbeManager) Outbound(tag string) (adapter.Outbound, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, loaded := m.published[tag]
	if !loaded {
		return nil, false
	}
	if stale, scripted := m.staleFirst[tag]; scripted && !m.served[tag] {
		m.served[tag] = true
		return stale, true
	}
	return current, true
}

func (m *leaseProbeManager) Default() adapter.Outbound { return nil }

// AcquireOutbound answers like the real manager: only an object that is still published can be
// leased, and the count is incremented/decremented around the probe's dial.
func (m *leaseProbeManager) AcquireOutbound(object adapter.Outbound) (func(), bool) {
	if object == nil {
		return func() {}, false
	}
	m.mu.Lock()
	published := false
	for _, current := range m.published {
		if current == object {
			published = true
			break
		}
	}
	m.mu.Unlock()
	if !published {
		return func() {}, false
	}
	active := m.leases.Add(1)
	for {
		max := m.maxLeases.Load()
		if active <= max || m.maxLeases.CompareAndSwap(max, active) {
			break
		}
	}
	var once sync.Once
	return func() { once.Do(func() { m.leases.Add(-1) }) }, true
}

func (m *leaseProbeManager) activeLeases() int32 { return m.leases.Load() }

// TestProxyDelayLeasesTheLeafItMeasures: the node endpoint resolved `stale` (as a request that raced a
// publication does), while the tag now resolves to `current`.
func TestProxyDelayLeasesTheLeafItMeasures(t *testing.T) {
	target := newDelayTargetServer(t)

	stale := &leaseProbeMember{tag: "node"}
	current := &leaseProbeMember{tag: "node"}
	manager := newLeaseProbeManager(map[string]adapter.Outbound{"node": current})
	stale.manager = manager
	current.manager = manager

	server := &Server{
		ctx:            context.Background(),
		outbound:       manager,
		urlTestHistory: urltest.NewHistoryStorage(),
	}

	request := httptest.NewRequest(http.MethodGet,
		"/proxies/node/delay?timeout=5000&url="+target.server.URL+"/generate_204", nil)
	request = request.WithContext(context.WithValue(request.Context(), CtxKeyProxy, stale))
	recorder := httptest.NewRecorder()
	getProxyDelay(server)(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code,
		"the probe must succeed by measuring the published replacement")
	require.Zero(t, stale.dials.Load(),
		"the probe must not dial the retired object; the lease is what reports it as replaced")
	require.Positive(t, current.dials.Load(),
		"the published replacement must be measured after the tag was re-read")
	require.EqualValues(t, 1, current.leasesDuringDial.Load(),
		"the probe must hold exactly one lease while DialContext runs")
	require.Zero(t, manager.activeLeases(),
		"the lease must be released after DialContext, when the handler returns")
	require.EqualValues(t, 1, manager.maxLeases.Load())
}

// TestGroupDelayLeasesTheMembersItMeasures: the group member read by the handler is `stale`; the tag
// has been republished as `current` before the round dials.
func TestGroupDelayLeasesTheMembersItMeasures(t *testing.T) {
	target := newDelayTargetServer(t)

	stale := &leaseProbeMember{tag: "member-a"}
	current := &leaseProbeMember{tag: "member-a"}
	manager := newLeaseProbeManager(map[string]adapter.Outbound{"member-a": current})
	manager.staleFirst["member-a"] = stale
	stale.manager = manager
	current.manager = manager

	group := &plainGroup{tag: "grp", members: []adapter.Outbound{stale}, selected: stale}
	server := &Server{
		ctx:            context.Background(),
		outbound:       manager,
		urlTestHistory: urltest.NewHistoryStorage(),
		logger:         log.NewNOPFactory().NewLogger("clashapi-test"),
	}

	recorder := callGroupDelayHandler(t, server, group,
		"timeout=5000&url="+target.server.URL+"/generate_204")

	require.Equal(t, http.StatusOK, recorder.Code,
		"the round must succeed by measuring the published replacement")
	require.Zero(t, stale.dials.Load(),
		"the round must not dial a member the manager already refuses to lease")
	require.Positive(t, current.dials.Load(),
		"the published replacement must be measured after the tag was re-read")
	require.EqualValues(t, 1, current.leasesDuringDial.Load(),
		"the round must hold exactly one lease per member while DialContext runs")
	require.Zero(t, manager.activeLeases(),
		"every member lease must be released after the round's DialContext ends")
}

// TestProxyDelayRefusesAnUnresolvableReplacement: when neither the object nor its tag is leasable, the
// probe must report a failure instead of dialling the closed object.
func TestProxyDelayRefusesAnUnresolvableReplacement(t *testing.T) {
	stale := &leaseProbeMember{tag: "gone"}
	manager := newLeaseProbeManager(map[string]adapter.Outbound{})
	stale.manager = manager

	server := &Server{
		ctx:            context.Background(),
		outbound:       manager,
		urlTestHistory: urltest.NewHistoryStorage(),
	}
	request := httptest.NewRequest(http.MethodGet,
		"/proxies/gone/delay?timeout=5000&url=http://127.0.0.1:1/generate_204", nil)
	request = request.WithContext(context.WithValue(request.Context(), CtxKeyProxy, stale))
	recorder := httptest.NewRecorder()
	getProxyDelay(server)(recorder, request)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code,
		"an object that cannot be leased must not be dialled")
	require.Zero(t, stale.dials.Load(),
		"no dial may happen once the lease is refused and the tag does not resolve")
	require.Zero(t, manager.activeLeases())
}
