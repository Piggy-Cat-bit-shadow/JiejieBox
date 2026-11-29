package route

// D10-20 (P27): the crisis step of the reclaim ladder must run the L1 cache layer.
//
// The ladder this tree documents is L1 cache -> L2 pools -> L3 reset, cheapest first
// (adapter/network.go, common/runtimecoord/platform_events.go, docs/FAST-PATH-AND-MEMORY.md).
// TrimMemory implements only L2 by contract: a PROGRESSIVE pass has to measure what the cheap layer
// returned before it can justify the pool pass, so its caller asks for L1 separately - and
// experimental/libbox/platform_events.go does exactly that.
//
// ReleaseMemory is the other kind of pass. It takes the pool pass AND the reset unconditionally, so
// "the caller asks for the cheap layer separately" leaves it skipping the one layer that costs
// nothing to drop. These tests pin the ladder order at that entry point.
//
// The skip became material in this build: the DNS answer caches are byte-budgeted to 1-8 MiB
// (dns/cache_budget.go, this release) and a network reset does not clear them - Router.ResetNetwork
// retires transports and process caches, not stored answers. Retention of up to 8 MiB of the
// cheapest-to-drop state while every socket is torn down is the inversion these tests exist to
// prevent from coming back.

import (
	"context"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// ladderRecordingRouter is an adapter.Router that records the ladder layers it is asked for, in
// call order, so "L1 before L3" is an assertion about ORDER and not only about counts.
type ladderRecordingRouter struct {
	adapter.Router
	access  sync.Mutex
	events  []string
	resets  int
	trims   int
	removed int
}

func (r *ladderRecordingRouter) record(event string) {
	r.access.Lock()
	r.events = append(r.events, event)
	r.access.Unlock()
}

func (r *ladderRecordingRouter) sequence() []string {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]string(nil), r.events...)
}

func (r *ladderRecordingRouter) ResetNetwork() {
	r.access.Lock()
	r.resets++
	r.access.Unlock()
	r.record("reset")
}

func (r *ladderRecordingRouter) TrimIdleResources() {
	r.record("pools")
}

func (r *ladderRecordingRouter) TrimExpiredCaches() int {
	r.access.Lock()
	r.trims++
	removed := r.removed
	r.access.Unlock()
	r.record("caches")
	return removed
}

func (r *ladderRecordingRouter) counts() (trims int, resets int) {
	r.access.Lock()
	defer r.access.Unlock()
	return r.trims, r.resets
}

var _ adapter.ExpiredCacheReleaser = (*ladderRecordingRouter)(nil)

// TestTheMemoryCrisisDropsTheExpiredCacheLayerFirst is the D10-20 regression.
//
// It asserts three things a "the pass completed" assertion would miss: the cheap layer RUNS (it was
// never asked for before), it runs BEFORE the reset (the order is the ladder's whole point - the
// cheapest relief must not be gated behind the most expensive step), and the reset still runs
// exactly once (the fix must not have replaced the crisis with a cache trim).
func TestTheMemoryCrisisDropsTheExpiredCacheLayerFirst(t *testing.T) {
	manager := newPowerHarness(t)
	router := &ladderRecordingRouter{removed: 3}
	manager.router = router
	outbound := &countingIdleOutbound{}
	manager.outbound = &outboundList{outbounds: []adapter.Outbound{outbound}}

	manager.ReleaseMemory(context.Background())

	trims, resets := router.counts()
	require.Equal(t, 1, trims,
		"the crisis step ran the expired-cache layer %d times, want exactly 1: L1 is the cheapest "+
			"relief the ladder has and this pass never asked for it", trims)
	require.Equal(t, 1, resets,
		"the crisis step performed %d network resets, want exactly 1: the cache layer must be added "+
			"to the ladder, not replace it", resets)

	require.Equal(t, []string{"caches", "reset"}, router.sequence(),
		"the ladder ran out of order: %v. The cache layer owns no socket, cannot dial and cannot "+
			"fail, so it goes first; a reset that already tore every transport down has nothing left "+
			"for the cheap layer to save and the ordering claim becomes untestable", router.sequence())

	require.Equal(t, int32(1), outbound.closes.Load(),
		"the crisis step closed one owner's idle connections %d times, want exactly 1", outbound.closes.Load())
}

// TestTheProgressiveTrimStillLeavesTheCacheLayerToItsCaller is the control in the other direction.
//
// The obvious wrong fix is to move the L1 call into TrimMemory "so both passes have it". That would
// silently undo the split adapter/network.go documents: a progressive pass has to measure the cheap
// layer's return value before deciding whether the pool pass is worth its rebuild cost. The platform
// entry point does that measurement; the manager must not pre-empt it.
func TestTheProgressiveTrimStillLeavesTheCacheLayerToItsCaller(t *testing.T) {
	manager := newPowerHarness(t)
	router := &ladderRecordingRouter{removed: 3}
	manager.router = router

	manager.TrimMemory(context.Background())

	trims, resets := router.counts()
	require.Zero(t, trims,
		"TrimMemory ran the expired-cache layer %d times: the progressive pass must leave L1 to its "+
			"caller, which measures what it returned before deciding on the pool pass", trims)
	require.Zero(t, resets, "TrimMemory performed a network reset")
	require.Equal(t, []string{"pools"}, router.sequence(),
		"the progressive pass no longer delegates to the router's single walk: %v", router.sequence())
}

// TestTheMemoryCrisisWithoutTheCacheCapabilityStillResets pins the degradation: a router that does
// not implement CacheMemoryReleaser (a test double, a build with no cache) must not turn the crisis
// into a no-op or a panic. The capability is optional by construction.
func TestTheMemoryCrisisWithoutTheCacheCapabilityStillResets(t *testing.T) {
	manager := newPowerHarness(t)
	router := newCountingRouter()
	manager.router = router
	generationBefore := manager.NetworkResetGeneration()

	require.NotPanics(t, func() {
		manager.ReleaseMemory(context.Background())
	}, "an optional L1 capability must degrade, not panic")

	require.Equal(t, 1, router.count(), "the crisis step no longer reset the network")
	require.Greater(t, manager.NetworkResetGeneration(), generationBefore,
		"the crisis step did not advance the network generation")
}
