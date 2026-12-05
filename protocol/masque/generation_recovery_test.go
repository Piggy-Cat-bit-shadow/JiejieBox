package masque

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// MASQUE generation recovery, at the endpoint.
//
// # The gap this closes
//
// The generation gate's routing is pinned with a FAKE action (gate_routing_test.go), and the HTTP
// client's verdict reset is pinned INSIDE transport/http
// (TestHTTP3MemoryIsPerClientAndFullyReset). Nothing joined the two: no test drove the ENDPOINT
// through a real coordinator generation and asserted that the real action - the session restart -
// ran exactly once, and that the endpoint's own HTTP client's remembered HTTP/3 verdict did not
// survive the generation that produced it. The ledger row g11-dsrt/RT09 is that missing join.
//
// # Why it must be built on the settle path
//
// The listener phase that calls InterfaceUpdated is only reached when route SETTLES a transition. The
// DS09 defect (route/network.go's early return, fixed by 3189bddd3) skipped the phase entirely, so a
// test that called resetForNetworkChange directly, or that drove InterfaceUpdated without a
// coordinator, would stay green on a build where the recovery never happens. The composition is:
//
//	route.TestPlatformInterfaceMetadataMissStillSettlesTheTransition   the phase runs, once per generation
//	+ this test                                                        the phase's real action works
//
// Both calls below are exactly what that phase performs: the coordinator publishes the generation
// first, then the listener is invoked with a WithoutCancel deadline context
// (route/network.go:1821-1830).

// notifyAsRouteDoes invokes the endpoint the way route's listener phase does: one call, on a
// context whose lifetime is bounded by the phase budget and which a superseding event cannot cancel.
func notifyAsRouteDoes(t *testing.T, endpoint *ClientEndpoint, base context.Context) {
	t.Helper()
	phaseContext, cancelPhase := context.WithTimeout(context.WithoutCancel(base), 5*time.Second)
	defer cancelPhase()
	endpoint.InterfaceUpdated(phaseContext)
}

// TestANetworkGenerationClearsTheEndpointHTTP3Verdict is the generation-level assertion.
func TestANetworkGenerationClearsTheEndpointHTTP3Verdict(t *testing.T) {
	requireHTTP3Client(t)

	coordinator := runtimecoord.New()
	t.Cleanup(func() { _ = coordinator.Close() })

	// A real endpoint, with the coordinator installed the way the Box installs it
	// (service.FromContext[*runtimecoord.Coordinator]). The server is loopback with nothing
	// listening, so the HTTP/3 attempt fails locally and fast: no internet, no timeout.
	baseContext := newTestRegistryContext(&fakeBootstrapRouter{
		answer: []netip.Addr{netip.MustParseAddr("127.0.0.1")},
	})
	baseContext = service.ContextWith[*runtimecoord.Coordinator](baseContext, coordinator)
	built, err := buildTestEndpointIn(t, baseContext, "127.0.0.1", newBootstrapTLSOptions())
	require.NoError(t, err)
	endpoint := built.(*ClientEndpoint)
	t.Cleanup(func() { _ = endpoint.Close() })
	require.NotNil(t, endpoint.generation,
		"a coordinator must install the generation gate; without it the listener runs the destructive "+
			"action on every notification instead of once per generation")

	httpClient := endpoint.httpClient
	require.NotNil(t, httpClient)
	startEpoch := httpClient.HTTP3Verdict().NetworkEpoch

	// Arm the verdict through the PRODUCTION failure path: one tunnel setup against a closed loopback
	// port makes the HTTP/3 attempt fail and remembers it (transport/http openTunnel ->
	// markHTTP3Broken). Writing the fields directly would test the reset rather than the composition.
	setupContext, cancelSetup := context.WithTimeout(baseContext, 10*time.Second)
	_, setupErr := httpClient.OpenTunnel(setupContext, "connect-ip", "/")
	cancelSetup()
	require.Error(t, setupErr, "nothing listens on 127.0.0.1:443, so the tunnel setup must fail")
	armed := httpClient.HTTP3Verdict()
	require.False(t, armed.BrokenUntil.IsZero(),
		"the failed HTTP/3 attempt left no verdict, so the clearing asserted below would prove nothing")
	require.NotZero(t, armed.Backoff)
	require.Equal(t, startEpoch, armed.NetworkEpoch,
		"arming a verdict must not move the network generation")

	// The transition, as route performs it: publish the generation, then notify the listener.
	coordinator.Advance(1)
	notifyAsRouteDoes(t, endpoint, baseContext)

	afterFirst := httpClient.HTTP3Verdict()
	require.True(t, afterFirst.BrokenUntil.IsZero(),
		"the HTTP/3 verdict outlived the network it described; the next network would skip a version "+
			"that may work there")
	require.Zero(t, afterFirst.Backoff,
		"the fallback ladder outlived the network it was built on; the first attempt on the new "+
			"network would pay the old network's failures")
	require.Equal(t, startEpoch+1, afterFirst.NetworkEpoch,
		"one generation must restart the session exactly once: the session rebuild is the reset that "+
			"clears the verdict, and two would tear down the session the first one built")

	// A duplicate notification for the SAME generation must not restart it again. The push
	// notification and a demand that already applied the transition are one action.
	notifyAsRouteDoes(t, endpoint, baseContext)
	require.Equal(t, startEpoch+1, httpClient.HTTP3Verdict().NetworkEpoch,
		"a second destructive pass for one generation closes the session the first pass built")

	// A genuinely newer generation must do it again, or the transport would never rebind after the
	// second network change.
	coordinator.Advance(2)
	notifyAsRouteDoes(t, endpoint, baseContext)
	require.Equal(t, startEpoch+2, httpClient.HTTP3Verdict().NetworkEpoch,
		"recovery must not be a one-shot: every new generation rebuilds the session")
}
