package outbound

// C-06: the residency budget must VISIT endpoint expansions, not merely be able to name them.
//
// Round-08 audit measurement: one sweep evicted two deferred outbounds while a heavy endpoint that
// implements DeferredExpansion was never visited - endpoint evictions=0 - although the endpoint manager
// could still find it afterwards.
//
// The fixture is deliberately small: a fake endpoint manager registered in the context and an endpoint
// that satisfies adapter.Endpoint plus ExpansionObservation and Evict. What is asserted is the sweep's
// reach, not the eviction arithmetic (reclaim_test.go owns that).

import (
	"context"
	"net"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// countingEndpoint is a heavy endpoint in the only respect this test needs: it reports itself expanded,
// idle, and records an Evict.
type countingEndpoint struct {
	tag      string
	evicted  int
	observed int
	unit     ResidencyUnit
	// keepBusy makes the observation report itself in use, which is how an expansion under load looks.
	keepBusy bool
}

func (e *countingEndpoint) Type() string                                   { return "test-endpoint" }
func (e *countingEndpoint) Tag() string                                    { return e.tag }
func (e *countingEndpoint) Network() []string                              { return []string{N.NetworkTCP} }
func (e *countingEndpoint) Dependencies() []string                         { return nil }
func (e *countingEndpoint) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (e *countingEndpoint) Close() error                                   { return nil }
func (e *countingEndpoint) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}

func (e *countingEndpoint) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func (e *countingEndpoint) ExpansionObservation() ExpansionObservation {
	e.observed++
	observation := ExpansionObservation{Expanded: true, EstimatedBytes: 1 << 20}
	// Idle is a method on the observation (it keys on the last dial), so the endpoint reports itself
	// idle by never having been dialled rather than by a field.
	if e.keepBusy {
		observation.Leased = 1
	}
	observation.Unit = e.unit
	return observation
}

func (e *countingEndpoint) Evict() bool {
	e.evicted++
	return true
}

// fakeEndpointManager is the slice of adapter.EndpointManager the sweep reads.
type fakeEndpointManager struct {
	endpoints []adapter.Endpoint
}

func (m *fakeEndpointManager) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (m *fakeEndpointManager) Close() error                                   { return nil }
func (m *fakeEndpointManager) StartEndpoint(adapter.Endpoint) error           { return nil }
func (m *fakeEndpointManager) Endpoints() []adapter.Endpoint                  { return m.endpoints }
func (m *fakeEndpointManager) Get(tag string) (adapter.Endpoint, bool) {
	for _, endpoint := range m.endpoints {
		if endpoint.Tag() == tag {
			return endpoint, true
		}
	}
	return nil, false
}

func (m *fakeEndpointManager) Create(context.Context, adapter.Router, log.ContextLogger, string, string, any) error {
	return nil
}

var _ adapter.EndpointManager = (*fakeEndpointManager)(nil)

// TestTheSweepVisitsEndpointExpansions is the C-06 regression.
func TestTheSweepVisitsEndpointExpansions(t *testing.T) {
	endpoint := &countingEndpoint{tag: "heavy"}
	manager := &fakeEndpointManager{endpoints: []adapter.Endpoint{endpoint}}

	fixture := newDeferredFixture(t)
	fixture.manager.SetDeferredReclaimPolicy(budgetPolicy(0))
	ctx := service.ContextWith[adapter.EndpointManager](context.Background(), manager)
	swept := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)

	if endpoint.observed == 0 {
		t.Fatalf("the sweep never asked the endpoint for its residency; result=%+v", swept)
	}
	if endpoint.evicted == 0 {
		t.Fatalf("the sweep did not evict an idle expanded endpoint; result=%+v", swept)
	}
}

// TestTheSweepWithoutAnEndpointManagerKeepsTheOldList pins the degradation: no endpoint manager in the
// context means exactly the outbounds-only list the budget used before.
func TestTheSweepWithoutAnEndpointManagerKeepsTheOldList(t *testing.T) {
	fixture := newDeferredFixture(t)

	before := len(fixture.manager.deferredExpansionCandidates(context.Background()))
	other := &fakeEndpointManager{endpoints: []adapter.Endpoint{&countingEndpoint{tag: "x"}}}
	withEndpoints := len(fixture.manager.deferredExpansionCandidates(
		service.ContextWith[adapter.EndpointManager](context.Background(), other)))

	if withEndpoints != before+1 {
		t.Fatalf("an endpoint manager with one endpoint must widen the list by one: before=%d after=%d", before, withEndpoints)
	}
}
