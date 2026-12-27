package route

// R2-24 probe: reachability can shrink while the device is awake. A selector switch with the
// default interrupt_exist_connections=false removes the old member from References() but spares
// its established flows. The on-demand tunnel the flow entered must not be suspended as if it were
// idle just because the routing graph moved on: that is the same "an active flow was cut by an idle
// action" defect the pause activity ledger already protects against, now on the reference-loss path.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func TestRecentPayloadSurvivesReachabilityLossUntilTheIdleWindow(t *testing.T) {
	fixture := newPauseFixture(t)
	inbound := service.FromContext[adapter.InboundManager](fixture.reference.ctx).(*publishInboundManager).inbound

	fixture.endpoint.openStream()
	observePayload(fixture)
	require.True(t, fixture.reference.activity.active("wg0", fixture.clock.Now()))

	// Reachability shrinks without a device pause: the old selector member still carries its
	// established flow, but the routing tree no longer refers to it.
	inbound.setReferences()
	fixture.pass()

	// The pass is asynchronous: wait for either its suspension verdict or its retention deadline
	// before asserting which one it produced. (The retained verdict itself is unchanged.)
	require.Eventually(t, func() bool {
		_, verdicts, _, _ := fixture.endpoint.snapshot()
		_, armed := fixture.reference.recheckDeadline()
		return len(verdicts) > 1 || armed
	}, 5*time.Second, time.Millisecond, "the reachability pass did not run")

	keep, verdicts, streams, kills := fixture.endpoint.snapshot()
	require.True(t, keep,
		"reachability loss suspended an on-demand tunnel whose flow had just carried payload")
	require.Equal(t, []bool{true}, verdicts)
	require.Equal(t, 1, streams)
	require.Zero(t, kills)

	deadline := waitForDeadline(t, fixture)
	require.WithinDuration(t,
		fixture.clock.Now().Add(power.DefaultPolicy().OnDemandIdleAfter), deadline, time.Second,
		"the retention must expire at the end of the same payload activity window")

	// No payload moved again. The retention ends and the idle tunnel is suspended.
	fixture.clock.Advance(2 * power.DefaultPolicy().OnDemandIdleAfter)
	fixture.pass()

	require.Eventually(t, func() bool {
		keep, verdicts, streams, kills := fixture.endpoint.snapshot()
		return !keep && len(verdicts) == 2 && !verdicts[1] && streams == 0 && kills == 1
	}, 2*time.Second, time.Millisecond,
		"an idle unreferenced tunnel was not suspended after its activity window expired")
}
