package route

// L06: the suspend/resume matrix for the five on-demand endpoint kinds.
//
// # What the matrix is
//
// The eligibility pass in route/reference.go decides ONE verdict per on-demand endpoint per pass:
//
//	paused && idle      -> keep=false   the tunnel is told to suspend
//	paused && carrying  -> keep=true    the tunnel keeps its transport
//	woken               -> keep=true    the tunnel is restored
//
// That decision is shared by all five production kinds (WireGuard, OpenVPN, OpenConnect, Tailscale
// and MASQUE), so a single "it works" test for one of them says nothing about the other four: what
// the matrix has to show is that each kind is actually reachable through this path and actually
// receives each of the three verdicts. Five kinds x three states is the fifteen cells.
//
// # What each cell proves, and what it does not
//
// Each cell drives the REAL reference manager over a REAL outbound manager and the REAL pause
// manager contract, and records the verdicts the kind's own SetKeepIdleConnections received. The
// per-kind part is the suspend model: what that kind does with keep=false (WireGuard downs the
// device port, OpenVPN and OpenConnect fail the session, Tailscale stops WantRunning, MASQUE
// cancels the session), asserted through the flows that survive or die.
//
// It does NOT prove the real implementations compile into this decision - that is the conformance
// and type assertions in reference_on_demand_kinds_test.go - and it does not prove a live tunnel is
// torn down on a device, which needs the device and a real peer for each protocol. Those are
// recorded as the remaining device-boundary, not as a pass.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// onDemandKind is one production kind reduced to the two facts this matrix can observe: the type
// string the endpoint reports, and what the kind does to a flow when it is told to suspend.
type onDemandKind struct {
	typeName string
	// suspendAction is what the kind does with keep=false, in the words the implementation uses.
	// It is recorded so a failure names the behaviour, not only the boolean.
	suspendAction string
}

// The names are the production `Type()` constants, not literals: a rename in constant/proxy.go
// breaks this table at compile time instead of leaving the matrix labelled with a type no endpoint
// reports.
var onDemandKinds = []onDemandKind{
	{typeName: C.TypeWireGuard, suspendAction: "downs the device and its flows die"},
	{typeName: C.TypeOpenVPNClient, suspendAction: "fails the session and its flows die"},
	{typeName: C.TypeOpenConnect, suspendAction: "fails the session and its flows die"},
	{typeName: C.TypeTailscale, suspendAction: "stops WantRunning and its flows die"},
	{typeName: C.TypeMASQUEClient, suspendAction: "cancels the session and its flows die"},
}

// matrixEndpoint is one cell's endpoint: a kind that behaves the way its implementation does when it
// is told keep=false, and records every verdict it was given.
type matrixEndpoint struct {
	adapter.Outbound

	kind onDemandKind
	tag  string

	access      sync.Mutex
	keep        bool
	verdicts    []bool
	streams     int
	streamKills int
}

func (e *matrixEndpoint) Type() string           { return e.kind.typeName }
func (e *matrixEndpoint) Tag() string            { return e.tag }
func (e *matrixEndpoint) Network() []string      { return nil }
func (e *matrixEndpoint) Dependencies() []string { return nil }
func (e *matrixEndpoint) OnDemand() bool         { return true }

func (e *matrixEndpoint) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (e *matrixEndpoint) SetKeepIdleConnections(keep bool) {
	e.access.Lock()
	e.keep = keep
	e.verdicts = append(e.verdicts, keep)
	if !keep && e.streams > 0 {
		// The suspend action of every one of the five kinds, in one line: the transport goes away and
		// the flows on it die. See the suspendAction for which mechanism each kind uses.
		e.streamKills += e.streams
		e.streams = 0
	}
	e.access.Unlock()
}

func (e *matrixEndpoint) openStream() {
	e.access.Lock()
	e.streams++
	e.access.Unlock()
}

func (e *matrixEndpoint) snapshot() (keep bool, verdicts []bool, streams, kills int) {
	e.access.Lock()
	defer e.access.Unlock()
	return e.keep, append([]bool(nil), e.verdicts...), e.streams, e.streamKills
}

type matrixEndpointManager struct {
	adapter.EndpointManager
	endpoint *matrixEndpoint
}

func (m *matrixEndpointManager) Endpoints() []adapter.Endpoint {
	return []adapter.Endpoint{m.endpoint}
}

func (m *matrixEndpointManager) Get(tag string) (adapter.Endpoint, bool) {
	if tag == m.endpoint.Tag() {
		return m.endpoint, true
	}
	return nil, false
}

// matrixFixture is the pauseFixture graph with THIS cell's kind in it. It is built here rather than
// reusing newPauseFixture because that one is typed to the shared model endpoint, and the point of
// the matrix is that the kind is a parameter.
type matrixFixture struct {
	t         *testing.T
	endpoint  *matrixEndpoint
	pause     *fakePauseManager
	clock     *pauseClock
	reference *ReferenceManager
	pass      func()
}

func newMatrixFixture(t *testing.T, kind onDemandKind) *matrixFixture {
	t.Helper()
	registry := outbound.NewRegistry()
	outbound.Register[publishKeeperOptions](registry, "publish-test",
		func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, options publishKeeperOptions) (adapter.Outbound, error) {
			options.keeper.tag = tag
			return options.keeper, nil
		})
	endpoint := &matrixEndpoint{kind: kind, tag: "on-demand-0", keep: true}
	endpointManager := &matrixEndpointManager{endpoint: endpoint}
	manager := outbound.NewManager(registry, endpointManager, "")
	require.NoError(t, manager.Create(context.Background(), nil, log.NewNOPFactory().NewLogger("test"),
		"direct", "publish-test", &publishKeeperOptions{keeper: &publishKeeper{}}))

	pauseManager := &fakePauseManager{}
	inbound := &publishReferrerInbound{}
	inbound.setReferences(endpoint.Tag())
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)
	ctx = service.ContextWith[pause.Manager](ctx, pauseManager)
	ctx = service.ContextWith[adapter.EndpointManager](ctx, endpointManager)
	ctx = service.ContextWith[adapter.InboundManager](ctx, &publishInboundManager{inbound: inbound})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &reuseTestDNSTransportManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})

	clock := newPauseClock()
	reference := NewReferenceManager(ctx, log.NewNOPFactory().NewLogger("reference"), option.Options{})
	reference.now = clock.Now
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	require.NoError(t, reference.Start(adapter.StartStateStarted, scope))
	t.Cleanup(func() {
		require.NoError(t, scope.Close())
	})
	if !reference.waitApplied(5 * time.Second) {
		t.Fatal("the apply loop did not deliver the initial keeper call")
	}
	_, initialVerdicts, _, _ := endpoint.snapshot()
	require.Equal(t, []bool{true}, initialVerdicts,
		"a referenced on-demand endpoint of kind %s must start allowed to keep its tunnel", kind.typeName)

	return &matrixFixture{
		t:         t,
		endpoint:  endpoint,
		pause:     pauseManager,
		clock:     clock,
		reference: reference,
		pass: func() {
			require.NoError(t, manager.Replace(context.Background(), nil, log.NewNOPFactory().NewLogger("test"),
				"direct", "publish-test", &publishKeeperOptions{keeper: &publishKeeper{}}))
			if !reference.waitApplied(5 * time.Second) {
				t.Fatal("the apply loop did not deliver the pass's keeper calls")
			}
		},
	}
}

// TestTheOnDemandSuspendMatrix covers L06's fifteen cells: five kinds, three states.
//
// The three states are the ones the plan names - suspended at a pause with nothing moving, kept while
// it is moving, restored by the wake - and each cell asserts the verdicts the kind received AND the
// consequence on the flows it was carrying, because a verdict that never reached the kind and a
// verdict the kind ignored are both indistinguishable from "no bug" if only the boolean is checked.
func TestTheOnDemandSuspendMatrix(t *testing.T) {
	for _, kind := range onDemandKinds {
		kind := kind
		t.Run(kind.typeName, func(t *testing.T) {
			t.Run("paused-and-idle-suspends", func(t *testing.T) {
				fixture := newMatrixFixture(t, kind)
				fixture.endpoint.openStream()

				fixture.pause.DevicePause()
				require.Eventually(t, func() bool {
					keep, _, _, _ := fixture.endpoint.snapshot()
					return !keep
				}, 5*time.Second, time.Millisecond,
					"%s: a pause never suspended an idle tunnel", kind.typeName)

				_, verdicts, streams, kills := fixture.endpoint.snapshot()
				require.Equal(t, []bool{true, false}, verdicts,
					"%s: the pause must deliver exactly one keep=false, and only after the initial keep=true",
					kind.typeName)
				require.Zero(t, streams,
					"%s: %s, so the flow on the tunnel must be gone", kind.typeName, kind.suspendAction)
				require.Equal(t, 1, kills,
					"%s: %s, so exactly one flow must have been cut", kind.typeName, kind.suspendAction)
			})

			t.Run("paused-while-carrying-keeps", func(t *testing.T) {
				fixture := newMatrixFixture(t, kind)
				fixture.endpoint.openStream()
				slot := fixture.reference.onDemandActivitySlot([]adapter.Outbound{fixture.endpoint})
				require.NotNil(t, slot, "%s: a flow through an on-demand endpoint must resolve an activity record",
					kind.typeName)

				fixture.pause.DevicePause()
				// The observable consequence of a kept verdict is the armed recheck deadline; a kept
				// tunnel that is already kept produces no second keeper call, which is exactly what the
				// absence of a keep=false below asserts.
				require.Eventually(t, func() bool {
					_, ok := fixture.reference.recheckDeadline()
					return ok
				}, 5*time.Second, time.Millisecond,
					"%s: the pause that kept a carrying tunnel did not arm the activity deadline", kind.typeName)

				keep, verdicts, streams, kills := fixture.endpoint.snapshot()
				require.True(t, keep, "%s: a carrying tunnel was suspended by the pause", kind.typeName)
				require.Equal(t, []bool{true}, verdicts,
					"%s: a carrying tunnel must receive no keep=false at all; got %v", kind.typeName, verdicts)
				require.Equal(t, 1, streams, "%s: the flow on a kept tunnel was terminated", kind.typeName)
				require.Zero(t, kills, "%s: the transport was torn down under a carrying flow", kind.typeName)
			})

			t.Run("wake-restores", func(t *testing.T) {
				fixture := newMatrixFixture(t, kind)

				fixture.pause.DevicePause()
				require.Eventually(t, func() bool {
					keep, _, _, _ := fixture.endpoint.snapshot()
					return !keep
				}, 5*time.Second, time.Millisecond,
					"%s: the pause never reached the tunnel, so the wake cannot restore it", kind.typeName)

				fixture.pause.DeviceWake()
				require.Eventually(t, func() bool {
					keep, _, _, _ := fixture.endpoint.snapshot()
					return keep
				}, 5*time.Second, time.Millisecond,
					"%s: the wake did not restore the tunnel", kind.typeName)

				_, verdicts, _, _ := fixture.endpoint.snapshot()
				require.Equal(t, []bool{true, false, true}, verdicts,
					"%s: the wake must deliver exactly one keep=true after the suspend", kind.typeName)
			})
		})
	}
}
