//go:build with_tailscale

package tailscale

// The Tailscale endpoint as a residence-budget candidate.
//
// # What these pin
//
//   - the endpoint implements outbound.DeferredExpansion and classifies itself as ResidencyUnitHeavy;
//   - "expanded" tracks the on-demand state (started, backend present, not suspended) and "in use" is
//     a dial inside the endpoint, including one waiting for a resume;
//   - the production policy's pressure scaling performs the eviction through the endpoint's OWN
//     suspension path (Normal: nothing over the heavy cap; Armed: one suspension), and the suspended
//     endpoint stops being an expanded candidate;
//   - after the Scope's teardown the endpoint leaves no budget residue.

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/tailscale/ipn"

	"github.com/stretchr/testify/require"
)

// fakeTailscaleBackend is the slice of the control plane the on-demand machine drives: a state, a
// prefs edit, and a notification watch. It records every WantRunning=false, which is the observable
// form of the suspension this endpoint's Evict performs.
type fakeTailscaleBackend struct {
	access    sync.Mutex
	state     ipn.State
	suspends  int
	resumes   int
	lastError error
}

var _ tailscaleBackend = (*fakeTailscaleBackend)(nil)

func newRunningBackend() *fakeTailscaleBackend {
	return &fakeTailscaleBackend{state: ipn.Running}
}

func (f *fakeTailscaleBackend) State() ipn.State {
	f.access.Lock()
	defer f.access.Unlock()
	return f.state
}

func (f *fakeTailscaleBackend) EditPrefs(prefs *ipn.MaskedPrefs) (ipn.PrefsView, error) {
	f.access.Lock()
	defer f.access.Unlock()
	if prefs.WantRunningSet {
		if prefs.Prefs.WantRunning {
			f.state = ipn.Running
			f.resumes++
		} else {
			f.state = ipn.Stopped
			f.suspends++
		}
	}
	return ipn.PrefsView{}, nil
}

func (f *fakeTailscaleBackend) WatchNotifications(ctx context.Context, mask ipn.NotifyWatchOpt, onWatchAdded func(), fn func(*ipn.Notify) bool) {
	running := ipn.Running
	fn(&ipn.Notify{State: &running})
}

func (f *fakeTailscaleBackend) suspensionCount() int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.suspends
}

// budgetTailscaleEndpoint builds the real *Endpoint with the production fields a started endpoint
// would have, minus the tsnet server: the budget reads started, the backend presence and the
// suspension machine, and all three are reachable from here.
func budgetTailscaleEndpoint(t *testing.T, tag string, backend *fakeTailscaleBackend) *Endpoint {
	t.Helper()
	tailscaleEndpoint := &Endpoint{
		Adapter: endpoint.NewAdapter(C.TypeTailscale, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
		logger:  log.NewNOPFactory().Logger(),
	}
	tailscaleEndpoint.started.Store(true)
	tailscaleEndpoint.setLocalBackend(backend)
	return tailscaleEndpoint
}

// tailscaleBudgetEndpointManager is the slice of adapter.EndpointManager the sweep reads.
type tailscaleBudgetEndpointManager struct {
	endpoints []adapter.Endpoint
}

var _ adapter.EndpointManager = (*tailscaleBudgetEndpointManager)(nil)

func (m *tailscaleBudgetEndpointManager) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (m *tailscaleBudgetEndpointManager) Close() error                                   { return nil }
func (m *tailscaleBudgetEndpointManager) StartEndpoint(adapter.Endpoint) error           { return nil }
func (m *tailscaleBudgetEndpointManager) Endpoints() []adapter.Endpoint                  { return m.endpoints }

func (m *tailscaleBudgetEndpointManager) Get(tag string) (adapter.Endpoint, bool) {
	for _, endpoint := range m.endpoints {
		if endpoint.Tag() == tag {
			return endpoint, true
		}
	}
	return nil, false
}

func (m *tailscaleBudgetEndpointManager) Create(context.Context, adapter.Router, log.ContextLogger, string, string, any) error {
	return nil
}

func sweepTailscaleBudget(t *testing.T, endpoints []adapter.Endpoint, level resourceguard.Level) outbound.ReclaimResult {
	t.Helper()
	manager := outbound.NewManager(nil, nil, "")
	manager.SetDeferredReclaimPolicy(outbound.ProductionDeferredReclaimPolicy())
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level { return level })
	ctx := service.ContextWith[adapter.EndpointManager](context.Background(),
		&tailscaleBudgetEndpointManager{endpoints: endpoints})
	return manager.ReclaimDeferredExpansions(ctx, outbound.ReclaimCauseExplicit)
}

// TestTheTailscaleEndpointIsAHeavyResidencyCandidate pins the capability and the classification.
func TestTheTailscaleEndpointIsAHeavyResidencyCandidate(t *testing.T) {
	var tailscaleEndpoint *Endpoint
	require.Implements(t, (*outbound.DeferredExpansion)(nil), tailscaleEndpoint,
		"the endpoint manager's objects are visited by the sweep only through this interface")
	observation := tailscaleEndpoint.ExpansionObservation()
	require.Equal(t, outbound.ResidencyUnitHeavy, observation.Unit,
		"the unit is a property of the KIND, not of a started server")
	require.False(t, observation.Expanded)
	require.False(t, tailscaleEndpoint.Evict())
}

// TestATailscaleObservationFollowsTheOnDemandState pins the read side: a started, resumed endpoint is
// expanded, a dial inside it is in use, and a suspension removes it from the candidate set.
func TestATailscaleObservationFollowsTheOnDemandState(t *testing.T) {
	backend := newRunningBackend()
	tailscaleEndpoint := budgetTailscaleEndpoint(t, "ts", backend)

	observation := tailscaleEndpoint.ExpansionObservation()
	require.True(t, observation.Expanded)
	require.True(t, observation.Idle())

	tailscaleEndpoint.activeDials.Add(1)
	require.False(t, tailscaleEndpoint.ExpansionObservation().Idle(),
		"a dial inside the endpoint must be visible as in-use")
	require.False(t, tailscaleEndpoint.Evict(), "Evict must refuse while a dial is inside")
	tailscaleEndpoint.activeDials.Add(-1)

	tailscaleEndpoint.suspended.Store(true)
	require.False(t, tailscaleEndpoint.ExpansionObservation().Expanded,
		"a suspended backend holds no live engine, so it is not an expansion")
	require.False(t, tailscaleEndpoint.Evict())
}

// TestTheTailscaleBudgetSuspendsUnderPressure drives the REAL outbound.Manager with the REAL
// production policy. Four heavy expansions fit at Normal; Armed halves that to two, so the third is
// suspended by pressure through the endpoint's own on-demand path.
func TestTheTailscaleBudgetSuspendsUnderPressure(t *testing.T) {
	var endpoints []adapter.Endpoint
	var backends []*fakeTailscaleBackend
	for index := 0; index < 3; index++ {
		backend := newRunningBackend()
		backends = append(backends, backend)
		endpoints = append(endpoints, budgetTailscaleEndpoint(t, fmt.Sprintf("ts-%d", index), backend))
	}

	normal := sweepTailscaleBudget(t, endpoints, resourceguard.LevelNormal)
	require.Equal(t, resourceguard.LevelNormal, normal.Level)
	require.Equal(t, 3, normal.Expanded)
	require.Zero(t, normal.Evicted, "the configured heavy cap is 4, so nothing is over it at Normal")

	armed := sweepTailscaleBudget(t, endpoints, resourceguard.LevelArmed)
	require.Equal(t, resourceguard.LevelArmed, armed.Level)
	require.Equal(t, 3, armed.Expanded)
	require.Equal(t, 1, armed.Evicted, "Armed halves the heavy cap from 4 to 2")
	require.Equal(t, map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}, armed.EvictedByUnit)

	suspensions := 0
	suspendedIndex := -1
	for index, backend := range backends {
		if backend.suspensionCount() > 0 {
			suspensions++
			suspendedIndex = index
		}
	}
	require.Equal(t, 1, suspensions, "exactly the evicted endpoint suspends its backend")
	require.NotEqual(t, -1, suspendedIndex)

	victim := endpoints[suspendedIndex].(*Endpoint)
	require.True(t, victim.suspended.Load())
	require.False(t, victim.ExpansionObservation().Expanded,
		"the released endpoint must drop out of the expanded set")

	// The remaining sweep counts only the two that are still resident: the release is observable in
	// the same arithmetic that caused it.
	after := sweepTailscaleBudget(t, endpoints, resourceguard.LevelArmed)
	require.Equal(t, 2, after.Expanded)
	require.Zero(t, after.Evicted)
}

// TestATailscaleEndpointWithAResumeInFlightIsNotEvicted pins the race the sweep must not win: a new
// dial has resumed the backend and is about to use it.
func TestATailscaleEndpointWithAResumeInFlightIsNotEvicted(t *testing.T) {
	backend := newRunningBackend()
	tailscaleEndpoint := budgetTailscaleEndpoint(t, "ts", backend)
	tailscaleEndpoint.resumeDone = make(chan struct{})
	t.Cleanup(func() { close(tailscaleEndpoint.resumeDone) })

	require.False(t, tailscaleEndpoint.Evict())
	require.Zero(t, backend.suspensionCount())
}

// TestAStoppedTailscaleEndpointLeavesNoBudgetResidue pins the teardown half: after the Scope's start
// cleanup (started=false, backend cleared), the endpoint is no longer a candidate.
func TestAStoppedTailscaleEndpointLeavesNoBudgetResidue(t *testing.T) {
	backend := newRunningBackend()
	tailscaleEndpoint := budgetTailscaleEndpoint(t, "ts", backend)
	require.True(t, tailscaleEndpoint.ExpansionObservation().Expanded)

	// The scope's cleanup path after postStart: the started flag drops and the backend is cleared.
	tailscaleEndpoint.started.Store(false)
	tailscaleEndpoint.setLocalBackend(nil)

	require.False(t, tailscaleEndpoint.ExpansionObservation().Expanded)
	require.False(t, tailscaleEndpoint.Evict())
	result := sweepTailscaleBudget(t, []adapter.Endpoint{tailscaleEndpoint}, resourceguard.LevelCritical)
	require.Zero(t, result.Expanded)
	require.Zero(t, result.Evicted)
}
