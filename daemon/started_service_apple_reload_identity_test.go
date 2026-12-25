package daemon

// A3 follow-up (Apple PacketFlow snapshot generation on reload): the expected bridge generation
// reported by Service.PacketFlowBridgeGeneration is the bridge generation named by the LAST Apple
// policy receipt of THAT oomkiller Service's timer. This test pins the lifecycle fact the stale
// snapshot hypothesis depends on: a routing-rule reload rebuilds the Box and therefore builds a
// fresh oomkiller Service/timer with its own (empty) Apple receipt state, rather than keeping the
// old timer's LastOutcome while Swift replaces its PacketFlow bridge.
//
// It is a host test of the daemon's real reload entry and context lookup, not an Apple runtime
// test: no platform interface (hence no Apple receiver) is registered here. What it proves is
// identity/replacement; the absence of a same-Service bridge swap follows from the single
// platform OpenInterface call site and the Box-rebuild path.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// appleReloadContext is libboxContext plus the one service registration the production include
// graph adds: the test profile asks for the oom-killer service explicitly (OOMKillerEnabled), and
// without the registration box.New refuses it as an unknown service type.
func appleReloadContext(t *testing.T) context.Context {
	t.Helper()
	ctx := libboxContext(t)
	registry, isRegistry := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	require.True(t, isRegistry, "libboxContext must carry the concrete service registry box.Context installed")
	oomkiller.RegisterService(registry)
	return ctx
}

func TestReloadBuildsAFreshOomKillerServiceWithNoAppleReceiptState(t *testing.T) {
	started := NewStartedService(ServiceOptions{
		Context:           appleReloadContext(t),
		OOMKillerEnabled:  true,
		OOMMemoryLimit:    1 << 30,
		OOMKillerDisabled: true,
	})
	t.Cleanup(started.Close)

	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	before := started.Instance()
	require.NotNil(t, before)
	oldPolicy := service.FromContext[*oomkiller.Service](before.ctx)
	require.NotNil(t, oldPolicy, "the monitoring policy service must be built into the first Box's context")

	require.NoError(t, started.StartOrReloadService(context.Background(), ruleConfig, nil))
	after := started.Instance()
	require.NotNil(t, after)
	require.NotSame(t, before, after, "a routing-rule change rebuilds the Box")

	newPolicy := service.FromContext[*oomkiller.Service](after.ctx)
	require.NotNil(t, newPolicy)
	require.NotSame(t, oldPolicy, newPolicy,
		"the rebuilt Box gets its own oomkiller Service/timer; the retired timer's LastOutcome is not carried")
	require.Zero(t, newPolicy.PacketFlowBridgeGeneration(),
		"a fresh Service has no Apple policy receipt, so its expected bridge generation is zero (wildcard) until its own first apply")

	// Both expectations are the wildcard here because this host has no platform interface and so
	// no Apple link; the test's subject is the distinct Service identity, not the value 41.
	require.Zero(t, oldPolicy.PacketFlowBridgeGeneration())
}
