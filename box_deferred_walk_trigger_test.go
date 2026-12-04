package box_test

// M01's trigger, at the product level: the existing idle walk asks the deferred budget for a sweep.
//
// The 02 lane made a Heavy endpoint (WireGuard) a resident candidate the sweep can see. What it did
// not add is the trigger's ENDPOINT half: the documented walk trigger is "a deferred node reports
// the walk to its owner", and only LazyOutbound implements that report. A configuration whose
// outbounds are all eager and whose endpoints carry the heavy objects - the phone's single WireGuard
// endpoint is the canonical case - therefore never asked for a sweep, and the per-unit Heavy cap was
// never enforced no matter how many devices were resident.
//
// This test builds a real Box and observes the budget deciding to sweep: the pressure source is read
// exactly once per sweep, so a read is the sweep's own observable event. There are no deferred
// outbounds in the configuration on purpose - that is the case the per-node report cannot cover.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"

	"github.com/stretchr/testify/require"
)

func TestTheIdleWalkRequestsTheDeferredSweep(t *testing.T) {
	instance := newBoxWithOutbounds(t)
	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager, "the Box must expose its outbound manager, got %T", instance.Outbound())

	var pressureReads atomic.Int32
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		pressureReads.Add(1)
		return resourceguard.LevelNormal
	})

	instance.CloseIdleConnections()

	require.Eventually(t, func() bool {
		return pressureReads.Load() > 0
	}, 3*time.Second, 10*time.Millisecond,
		"the existing idle walk must request one deferred sweep: a Box whose configuration contains "+
			"only endpoints has no per-node reporter, so without this request the per-unit Heavy cap "+
			"is never enforced")
}
