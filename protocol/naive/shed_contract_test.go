//go:build with_naive_outbound

package naive

import (
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// countingPoolCloser is the engine's only close primitive with a call counter. It stands in for
// *cronet.NaiveClient at the one seam the contract is about, so the test needs no native engine.
type countingPoolCloser struct {
	calls atomic.Int64
}

func (c *countingPoolCloser) CloseAllConnections() {
	c.calls.Add(1)
}

// TestNaiveShedHookNeverCutsALiveTunnel is the pin on the contract between
// resourceguard.RegisterShed and this outbound.
//
// # What it proves
//
// A guard that is already under Critical runs every shed hook it holds, and it runs them on the
// goroutine that observed the transition — a dial. This test wires the outbound's pressure seam
// exactly as Start does, forces the guard into Critical, and requires that nothing reached the
// engine's close primitive. The tunnel is live in this scenario by construction: CloseAllConnections
// is the only close primitive the pin exposes, and it ends the CONNECT streams that carry traffic
// (cronet-go test/integration_test.go, TestCloseAllConnectionsThenClientClose).
//
// # How it fails when the mechanism comes back
//
// Re-registering `guard.RegisterShed(client.CloseAllConnections)` inside registerNaiveShedHook turns
// this test red on the first shed (calls == 1). That mutation was run as the negative control for
// this finding.
func TestNaiveShedHookNeverCutsALiveTunnel(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.DefaultNetworkExtensionConfig(), func() resourceguard.Level {
		return resourceguard.LevelCritical
	})
	pool := &countingPoolCloser{}
	registerNaiveShedHook(guard, pool)

	// Advance applies the plan and runs the shed hooks of the transition into Critical — the same
	// edge a dial observes. It is explicit because Level() became read-only with the M09 split: a
	// status read must not be what decides whether a hook runs.
	require.Equal(t, resourceguard.LevelCritical, guard.Advance())
	require.EqualValues(t, 0, pool.calls.Load(),
		"the guard's shed hook closed the engine pool; a hook must not close a connection that is "+
			"serving a flow (resourceguard.RegisterShed), and this pin's only close primitive "+
			"terminates live CONNECT streams")
}

// TestNaiveClaimsTheIdleOnlyReclaimBoundary is the successor of the pin that used to assert this
// outbound did NOT implement adapter.IdleConnectionReleaser.
//
// # Why the answer changed
//
// The old pin said the trim walk must not be told this outbound can be released, because the only
// close primitive at the pin (Engine.CloseAllConnections) terminates the CONNECT streams that carry
// traffic. That is still true, and it is still why registerNaiveShedHook stays empty: a shed hook
// runs on a DIAL, with live flows open. The idle walk is a different event with a different contract -
// it is an explicit pass for resources nobody is using - and this outbound now satisfies it by
// releasing the ENGINE only when no dial is in flight and no tunnel is open (see
// Outbound.CloseIdleConnections and engine_lifecycle.go). The two proofs that make that claim
// honest live next to the mechanism: the shed hook still closes nothing (the test above), and a live
// tunnel survives a trim and keeps carrying bytes (TestIdleReleaseSparesALiveTunnel in
// engine_lifecycle_test.go, plus its real-engine counterpart in engine_lifecycle_native_test.go).
//
// A future pin that gives the engine an idle-only pool close should wire THAT into the shed hook and
// make this outbound's release action narrower; this test would then cover the new shape.
func TestNaiveClaimsTheIdleOnlyReclaimBoundary(t *testing.T) {
	var owner any = (*Outbound)(nil)
	_, isIdleReleaser := owner.(adapter.IdleConnectionReleaser)
	require.True(t, isIdleReleaser,
		"the naive outbound no longer satisfies adapter.IdleConnectionReleaser: the lazy engine "+
			"would then have no idle release at all, and a quiet node would keep its Chromium network "+
			"stack until shutdown. The action must stay narrower than the shed hook - it may only "+
			"release an engine with no dial in flight and no open tunnel")
}
