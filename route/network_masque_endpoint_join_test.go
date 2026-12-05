package route

// The JOIN between the route listener phase and a real MASQUE endpoint.
//
// # The gap this closes (g11-dsrt/RT09)
//
// Two halves existed and each was green on its own:
//
//   - route.TestPlatformInterfaceMetadataMissStillSettlesTheTransition drives the REAL interface
//     event (notifyInterfaceUpdate -> updateInterface -> performTransitionLocked) and asserts the
//     listener phase ran once with the right epoch;
//   - protocol/masque.TestANetworkGenerationClearsTheEndpointHTTP3Verdict builds the real endpoint
//     and asserts its HTTP/3 verdict is cleared and its network epoch moves by exactly one - but it
//     calls InterfaceUpdated itself, so it would stay green on a tree where the listener phase never
//     reaches the endpoint (the DS09 early return is exactly such a tree).
//
// This file is the missing composition: the endpoint is a listener of the real route manager, the
// transition is a real platform handover, and the assertions are the endpoint's own HTTP client's
// verdict and generation plus the manager's settled state.
//
// # Why the endpoint's client is ARMED through a real failure
//
// The verdict under test is "a failed HTTP/3 attempt is remembered". Writing http3Broken directly
// would test the reset rather than the composition, so the endpoint is started exactly as the Box
// starts it (Initialize then PostStart). PostStart starts the session loop, whose first attempt
// dials the endpoint's server - 127.0.0.1:443, where nothing listens - through the production
// transport/http path. That failure arms the verdict. The verdict must be non-zero before the
// handover or the assertion would prove nothing.
//
// The loop retries with the transport's reconnect backoff (reconnectBackoffInitial = 1s), which is
// started only after the failed attempt returns. The handover and the assertions happen well inside
// that window; the test also stops the endpoint (scope close) immediately after, so a retry cannot
// re-arm the verdict behind the assertions.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/masque"
	httpTransport "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// requireJoinHTTP3Client reports the build-profile mismatch instead of a product failure: the
// endpoint's constructor only builds an HTTP/3 dialer in with_quic builds, and the arming path this
// test needs is an HTTP/3 attempt. The acceptance command runs the with_quic profile, where this
// test does not skip.
func requireJoinHTTP3Client(t *testing.T) {
	t.Helper()
	if httpTransport.HTTP3StreamFunc == nil {
		t.Skip("the HTTP/3 client is not compiled in; run with -tags with_quic")
	}
}

// masqueJoinEndpoint is the endpoint as a route listener, with a join signal.
//
// The signal is sent AFTER the endpoint's own InterfaceUpdated returns, so a receive is a join on
// "the endpoint's reset ran", not a sample of a phase that may still be in flight: the listener
// phase runs all listeners concurrently and the manager's own signal would not order this one.
type masqueJoinEndpoint struct {
	adapter.Endpoint
	endpoint *masque.ClientEndpoint
	updated  chan struct{}
}

func (e *masqueJoinEndpoint) InterfaceUpdated(ctx context.Context) {
	e.endpoint.InterfaceUpdated(ctx)
	select {
	case e.updated <- struct{}{}:
	default:
	}
}

// singleEndpointManager makes the endpoint a listener of the real manager.
type singleEndpointManager struct {
	adapter.EndpointManager
	endpoints []adapter.Endpoint
}

func (m *singleEndpointManager) Endpoints() []adapter.Endpoint { return m.endpoints }

func TestAPlatformHandoverSettlesTheSameMASQUEEndpoint(t *testing.T) {
	requireJoinHTTP3Client(t)

	coordinator := runtimecoord.New()
	t.Cleanup(func() { _ = coordinator.Close() })

	// The production fixture for the interface phase: a started NetworkManager, a platform type, an
	// in-memory default-interface monitor and an injected route observation.
	harness, _, _ := newPlatformSettleHarness(t, true)
	harness.manager.runtimeCoordinator = coordinator
	harness.manager.interfaceFinder = newTestInterfaceFinder(nil)
	// The endpoint is the only listener; the harness's signalling outbound is replaced, because this
	// test joins on the endpoint's own reset rather than on a stub's delivery.
	harness.manager.outbound = &emptyOutboundManager{}

	// A real MASQUE endpoint, built by the production constructor on the SAME coordinator the
	// manager publishes to. service.FromContext is the mechanism production uses, so the endpoint
	// takes its normal path rather than a test-only one.
	endpointContext := service.ContextWithDefaultRegistry(context.Background())
	endpointContext = service.ContextWith[adapter.NetworkManager](endpointContext, harness.manager)
	endpointContext = service.ContextWith[*runtimecoord.Coordinator](endpointContext, coordinator)
	endpointOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{
			Server:     "127.0.0.1",
			ServerPort: 443,
		},
		Version: 3,
		Path:    "/",
	}
	tlsOptions := option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "masque.example",
		Insecure:   true,
	}
	endpointOptions.TLS = &tlsOptions
	builtEndpoint, err := masque.NewClientEndpoint(endpointContext, nil, log.NewNOPFactory().Logger(), "masque-join", endpointOptions)
	require.NoError(t, err)
	endpoint := builtEndpoint.(*masque.ClientEndpoint)

	scope := adapter.NewScope(context.Background(), logger.NOP())
	t.Cleanup(func() { _ = scope.Close() })
	t.Cleanup(func() { _ = endpoint.Close() })
	require.NoError(t, endpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))

	// Arm the verdict through the real failure path: the session loop's first attempt reaches the
	// closed loopback port and the HTTP/3 attempt is remembered as broken.
	require.Eventually(t, func() bool {
		return !endpoint.HTTP3Verdict().BrokenUntil.IsZero()
	}, 10*time.Second, 5*time.Millisecond,
		"the endpoint never attempted its tunnel, so there is no HTTP/3 verdict to outlive a network")
	armed := endpoint.HTTP3Verdict()
	require.NotZero(t, armed.Backoff,
		"the failed attempt left no backoff step, so the ladder half of the verdict cannot be observed")
	startEpoch := armed.NetworkEpoch

	signal := make(chan struct{}, 4)
	joined := &masqueJoinEndpoint{Endpoint: endpoint, endpoint: endpoint, updated: signal}
	harness.manager.endpoint = &singleEndpointManager{endpoints: []adapter.Endpoint{joined}}

	// A real handover on the platform path, in the shape the reviewed defect takes: the monitor
	// reports the interface the device moved to, while the platform list still describes the one it
	// left. That is the DS09 path - the transition is already claimed when the metadata miss is
	// discovered, and the phase that reaches listeners is the thing that used to be skipped.
	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 4242, Name: "rmnet0"}

	resetsBefore := harness.resetCount()
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 4242, Name: "rmnet0"}, 0)

	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatal("the platform handover never reached the MASQUE endpoint: the listener phase did not " +
			"run, so a QUIC/H2/MASQUE session built for the network being left would keep serving")
	}

	// The route half: the event settled, ran the reset body once, and the manager is stable again.
	require.True(t, harness.manager.NetworkTransitionStable(),
		"the transition did not settle, so every later dial is refused as 'network changed while dialling'")
	require.EqualValues(t, 1, harness.manager.NetworkResetGeneration(),
		"one platform event must cost exactly one era")
	require.Equal(t, resetsBefore+1, harness.resetCount(),
		"the DNS transports were never re-pinned to the new environment")

	// The endpoint half, on the SAME object the listener phase called: the verdict is gone and the
	// generation moved by exactly one.
	after := endpoint.HTTP3Verdict()
	require.True(t, after.BrokenUntil.IsZero(),
		"the endpoint's HTTP/3 verdict outlived the network it described: the first attempt on the "+
			"new network would skip a version that may well work there")
	require.Zero(t, after.Backoff,
		"the endpoint's fallback ladder outlived the network it was built on")
	require.Equal(t, startEpoch+1, after.NetworkEpoch,
		"the route listener phase must restart the endpoint's session exactly once: the session "+
			"rebuild is the reset that clears the verdict, and two would tear down the session the "+
			"first pass built")

	// A duplicate notification for the SAME published generation must not run a second destructive
	// pass. This is the gate's contract on the generation the route settle just published; route
	// itself delivers one notification per transition, so this is the second delivery of one.
	joined.InterfaceUpdated(context.Background())
	require.Equal(t, startEpoch+1, endpoint.HTTP3Verdict().NetworkEpoch,
		"a second destructive pass for one generation closed the session the first pass built")
}
