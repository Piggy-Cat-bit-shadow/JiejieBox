package masque

// The MASQUE client endpoint as a residence-budget candidate.
//
// # What these pin
//
//   - the endpoint manager's object implements outbound.DeferredExpansion and classifies itself as
//     ResidencyUnitHeavy, so the production per-unit cap has a real object to hold;
//   - a CARRIED stack is never evicted (the tunnel session owns its flows);
//   - a stack whose retirement release was refused is reclaimable later through the facade's own
//     Release - the retry the session state machine explicitly does not perform;
//   - the production policy's pressure scaling is what performs the eviction (Normal: 0 evicted,
//     Armed: 1), using the real outbound.Manager and the real sweep;
//   - after the transport's teardown the endpoint is no longer an expanded candidate at all.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/device"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// fakeDeferredStack is the deferred device facade with the transport's documented preconditions. The
// rest of the Device interface is never reached by the code under test, so the nil embedded interface
// is a deliberate stand-in: a call that would reach it would panic and fail the test loudly.
type fakeDeferredStack struct {
	device.Device
	access        sync.Mutex
	built         bool
	inFlight      int
	queueHandouts int
	releases      int
	closed        bool
}

func (f *fakeDeferredStack) Built() bool {
	f.access.Lock()
	defer f.access.Unlock()
	return f.built
}

func (f *fakeDeferredStack) Generation() uint64 {
	f.access.Lock()
	defer f.access.Unlock()
	if f.built {
		return 1
	}
	return 0
}

func (f *fakeDeferredStack) InFlight() int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.inFlight
}

func (f *fakeDeferredStack) Release() error {
	f.access.Lock()
	defer f.access.Unlock()
	if f.closed {
		return fmt.Errorf("device is closed")
	}
	if !f.built {
		return nil
	}
	if f.inFlight > 0 {
		return fmt.Errorf("cannot release the inner device: %d operation(s) are still inside it", f.inFlight)
	}
	if f.queueHandouts > 0 {
		return fmt.Errorf("cannot release the inner device: caller-owned outbound queues were handed out")
	}
	f.built = false
	f.releases++
	return nil
}

func (f *fakeDeferredStack) Diagnostics() device.DeferredDiagnostics {
	f.access.Lock()
	defer f.access.Unlock()
	var generation uint64
	if f.built {
		generation = 1
	}
	return device.DeferredDiagnostics{
		Built:         f.built,
		Generation:    generation,
		InFlight:      f.inFlight,
		Releases:      f.releases,
		QueueHandouts: f.queueHandouts,
	}
}

func (f *fakeDeferredStack) Close() error {
	f.access.Lock()
	defer f.access.Unlock()
	f.closed = true
	f.built = false
	return nil
}

func (f *fakeDeferredStack) setBuilt(built bool) {
	f.access.Lock()
	f.built = built
	f.access.Unlock()
}

func (f *fakeDeferredStack) setInFlight(inFlight int) {
	f.access.Lock()
	f.inFlight = inFlight
	f.access.Unlock()
}

func (f *fakeDeferredStack) releaseCount() int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.releases
}

// budgetMasqueEndpoint builds the real *ClientEndpoint around a stand-in stack. The endpoint manager
// publishes adapter.Endpoint values, so the adapter half is what a sweep sees.
func budgetMasqueEndpoint(t *testing.T, tag string, stack device.Device) *ClientEndpoint {
	t.Helper()
	return &ClientEndpoint{
		endpointBase: endpointBase{
			Adapter: endpoint.NewAdapter(C.TypeMASQUEClient, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
			logger:  log.NewNOPFactory().Logger(),
		},
		device: stack,
	}
}

// budgetEndpointManager is the slice of adapter.EndpointManager the sweep reads.
type budgetEndpointManager struct {
	endpoints []adapter.Endpoint
}

var _ adapter.EndpointManager = (*budgetEndpointManager)(nil)

func (m *budgetEndpointManager) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (m *budgetEndpointManager) Close() error                                   { return nil }
func (m *budgetEndpointManager) StartEndpoint(adapter.Endpoint) error           { return nil }
func (m *budgetEndpointManager) Endpoints() []adapter.Endpoint                  { return m.endpoints }

func (m *budgetEndpointManager) Get(tag string) (adapter.Endpoint, bool) {
	for _, endpoint := range m.endpoints {
		if endpoint.Tag() == tag {
			return endpoint, true
		}
	}
	return nil, false
}

func (m *budgetEndpointManager) Create(context.Context, adapter.Router, log.ContextLogger, string, string, any) error {
	return nil
}

// sweepMasqueBudget runs one real sweep of the production policy at the given pressure level.
func sweepMasqueBudget(t *testing.T, endpoints []adapter.Endpoint, level resourceguard.Level) outbound.ReclaimResult {
	t.Helper()
	manager := outbound.NewManager(nil, nil, "")
	manager.SetDeferredReclaimPolicy(outbound.ProductionDeferredReclaimPolicy())
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level { return level })
	ctx := service.ContextWith[adapter.EndpointManager](context.Background(),
		&budgetEndpointManager{endpoints: endpoints})
	return manager.ReclaimDeferredExpansions(ctx, outbound.ReclaimCauseExplicit)
}

// TestTheMASQUEClientEndpointIsAHeavyResidencyCandidate pins the capability and the classification.
func TestTheMASQUEClientEndpointIsAHeavyResidencyCandidate(t *testing.T) {
	var endpoint *ClientEndpoint
	require.Implements(t, (*outbound.DeferredExpansion)(nil), endpoint,
		"the endpoint manager's objects are visited by the sweep only through this interface; "+
			"without it a device-scale stack is invisible to the budget")
	observation := endpoint.ExpansionObservation()
	require.Equal(t, outbound.ResidencyUnitHeavy, observation.Unit,
		"the unit is a property of the KIND, not of a started stack")
	require.False(t, observation.Expanded)
	require.False(t, endpoint.Evict())
}

// TestACarriedMasqueStackIsNotEvicted pins the in-use rule: a tunnel session owns the flows the stack
// carries, so the sweep must never close it underneath a live tunnel.
func TestACarriedMasqueStackIsNotEvicted(t *testing.T) {
	stack := &fakeDeferredStack{built: true}
	endpoint := budgetMasqueEndpoint(t, "masque", stack)

	endpoint.UpdateTunnelTransport(context.Background(), transportHTTP.TunnelTransportHTTP3)

	observation := endpoint.ExpansionObservation()
	require.True(t, observation.Expanded)
	require.Equal(t, 1, observation.Conns, "a current tunnel session is the connection using this stack")
	require.False(t, observation.Idle())

	require.False(t, endpoint.Evict(), "a carried stack must be refused")
	require.True(t, stack.Built())
	require.Zero(t, stack.releaseCount())
}

// TestARetirementRefusedReleaseIsReclaimedLater is the gap closure: the retirement transition tries to
// release the stack, a dial inside it makes the facade refuse, and nothing retries. The budget is the
// safe retry, and it goes through the same Release.
func TestARetirementRefusedReleaseIsReclaimedLater(t *testing.T) {
	stack := &fakeDeferredStack{built: true}
	endpoint := budgetMasqueEndpoint(t, "masque", stack)

	endpoint.UpdateTunnelTransport(context.Background(), transportHTTP.TunnelTransportHTTP2)
	require.True(t, stack.Built(), "the session begin must not touch the stack")

	// A dial is still inside the stack when the session retires: Release refuses and the stack stays.
	stack.setInFlight(1)
	endpoint.UpdateTunnelTransport(context.Background(), transportHTTP.TunnelTransportUnknown)
	require.True(t, stack.Built(), "a refused release must leave the stack built")
	require.Zero(t, stack.releaseCount())

	// The in-flight operation ends. No session is current, so the stack is idle and evictable.
	stack.setInFlight(0)
	// The observation cannot demand a NONZERO idle duration for a transition this recent: the whole
	// sequence can fit inside one wall-clock tick, and 0 then means "just retired", not "never
	// recorded". Sleeping past the platform's clock granularity is what makes the recorded timestamp
	// observable at all.
	time.Sleep(20 * time.Millisecond)
	observation := endpoint.ExpansionObservation()
	require.True(t, observation.Expanded)
	require.Zero(t, observation.Conns)
	require.True(t, observation.Idle())
	require.NotZero(t, observation.IdleFor, "the retirement transition records when the carrier ended")

	require.True(t, endpoint.Evict(), "the budget is the retry the retirement transition does not do")
	require.False(t, stack.Built())
	require.Equal(t, 1, stack.releaseCount())
}

// TestTheMasqueBudgetEscalatesUnderPressure drives the REAL outbound.Manager with the REAL production
// policy: four heavy expansions fit at Normal, two fit once the guard is Armed, so the third is
// evicted by pressure rather than by the configured (unpressurised) cap.
func TestTheMasqueBudgetEscalatesUnderPressure(t *testing.T) {
	var endpoints []adapter.Endpoint
	var stacks []*fakeDeferredStack
	for index := 0; index < 3; index++ {
		stack := &fakeDeferredStack{built: true}
		stacks = append(stacks, stack)
		endpoints = append(endpoints, budgetMasqueEndpoint(t, fmt.Sprintf("masque-%d", index), stack))
	}

	normal := sweepMasqueBudget(t, endpoints, resourceguard.LevelNormal)
	require.Equal(t, resourceguard.LevelNormal, normal.Level)
	require.Equal(t, 3, normal.Expanded)
	require.Zero(t, normal.Evicted, "the configured heavy cap is 4, so nothing is over it at Normal")
	require.Equal(t, 0, normal.InUse)

	armed := sweepMasqueBudget(t, endpoints, resourceguard.LevelArmed)
	require.Equal(t, resourceguard.LevelArmed, armed.Level)
	require.Equal(t, 3, armed.Expanded)
	require.Equal(t, 1, armed.Evicted, "Armed halves the heavy cap from 4 to 2")
	require.Equal(t, map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}, armed.EvictedByUnit)

	remaining := 0
	for _, stack := range stacks {
		if stack.Built() {
			remaining++
		}
	}
	require.Equal(t, 2, remaining, "exactly the over-cap member is released")
}

// TestAClosedMasqueStackLeavesNoBudgetResidue pins the teardown half: once the Scope closes the device
// (the product's close path), the endpoint must not remain an expanded candidate, or the budget would
// keep trying to reclaim something that no longer exists.
func TestAClosedMasqueStackLeavesNoBudgetResidue(t *testing.T) {
	stack := &fakeDeferredStack{built: true}
	endpoint := budgetMasqueEndpoint(t, "masque", stack)
	require.True(t, endpoint.ExpansionObservation().Expanded)

	require.NoError(t, stack.Close())

	observation := endpoint.ExpansionObservation()
	require.False(t, observation.Expanded)
	require.False(t, endpoint.Evict())
	result := sweepMasqueBudget(t, []adapter.Endpoint{endpoint}, resourceguard.LevelCritical)
	require.Zero(t, result.Expanded)
	require.Zero(t, result.Evicted)
}
