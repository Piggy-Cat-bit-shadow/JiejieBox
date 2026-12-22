package route

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/trafficclass"
	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// TestConnectionManagerStartUsesAuthorityGrowthBudget pins the production wiring: when the
// context's Guard carries a BudgetAuthority, ConnectionManager.Start installs the ticket-backed
// GrowthBudget for the SAME authority (not the legacy NewGrowthBudget(..., guard.Level) path).
// The real growthThreshold -> seamFor -> seam path then reserves/commits a Growth ticket; the
// size comes from DefaultGrowthConfig via GrowthBudgetLimits. A level publication to Critical
// makes the same seam refuse and a return to Normal admits again.
func TestConnectionManagerStartUsesAuthorityGrowthBudget(t *testing.T) {
	authority := resourceguard.NewBudgetAuthority()
	limits, shared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), resourceguard.LevelNormal)
	_, err := authority.Publish(resourceguard.BudgetPublication{
		Level:  resourceguard.LevelNormal,
		Valid:  true,
		Limits: limits,
		Shared: shared,
	})
	require.NoError(t, err)
	guard := resourceguard.NewGuardWithAuthority(resourceguard.DefaultNetworkExtensionConfig(), authority)
	ctx := resourceguard.NewContext(context.Background(), guard)

	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	t.Cleanup(func() { _ = scope.Close() })
	require.NotNil(t, manager.growth)

	stats := manager.growth.Stats()
	require.True(t, stats.TicketMode, "Start must install the authority-backed GrowthBudget")
	require.Equal(t, resourceguard.DefaultGrowthConfig().Flows, stats.Flows)
	require.Equal(t, resourceguard.DefaultGrowthConfig().InteractiveReserve, stats.Reserve)
	require.Equal(t, resourceguard.LevelNormal, stats.Level)

	threshold, plan := manager.growthThreshold(trafficclass.ClassDefault, nil, untunedConn{}, untunedConn{})
	require.Equal(t, resourceguard.CopyGrowthDefault, threshold)
	seam := plan.seamFor(manager.growth, untunedConn{}, untunedConn{})
	require.NotNil(t, seam)
	release, granted := seam()
	require.True(t, granted)
	require.NotNil(t, release)
	require.Equal(t, 1, manager.growth.Stats().InUse)
	require.Equal(t, int64(1), authority.Stats().Categories[resourceguard.BudgetCategoryGrowth].Used)
	release()
	require.Zero(t, manager.growth.Stats().InUse)

	criticalLimits, criticalShared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), resourceguard.LevelCritical)
	_, err = authority.Publish(resourceguard.BudgetPublication{
		Level:  resourceguard.LevelCritical,
		Valid:  true,
		Limits: criticalLimits,
		Shared: criticalShared,
	})
	require.NoError(t, err)
	guard.Advance()
	require.Equal(t, resourceguard.LevelCritical, manager.growth.Stats().Level)
	require.Equal(t, 0, manager.growth.Stats().Flows, "Critical plans zero ordinary growth units")
	_, granted = seam()
	require.False(t, granted, "the real ConnectionManager growth seam must refuse under Critical")
	require.Zero(t, manager.growth.Stats().InUse)

	normalLimits, normalShared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), resourceguard.LevelNormal)
	_, err = authority.Publish(resourceguard.BudgetPublication{
		Level:  resourceguard.LevelNormal,
		Valid:  true,
		Limits: normalLimits,
		Shared: normalShared,
	})
	require.NoError(t, err)
	guard.Advance()
	release, granted = seam()
	require.True(t, granted, "a Normal publication restores the ordinary growth cap")
	require.NotNil(t, release)
	release()
	require.Zero(t, manager.growth.Stats().InUse)
}

// TestAuthorityGrowthPermitFollowsRealCopyLifetime drives the real ConnectionManager.NewConnection
// with the production copy engine and the authority-backed budget: both directions cross the
// growth boundary, commit Growth tickets, hold them while the grown buffers live, and return them
// exactly once when the copies end (after a close). A ticket-based budget must not report the
// legacy uncharged geometry/permit count for these normal directions.
func TestAuthorityGrowthPermitFollowsRealCopyLifetime(t *testing.T) {
	authority := resourceguard.NewBudgetAuthority()
	limits, shared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), resourceguard.LevelNormal)
	_, err := authority.Publish(resourceguard.BudgetPublication{
		Level:  resourceguard.LevelNormal,
		Valid:  true,
		Limits: limits,
		Shared: shared,
	})
	require.NoError(t, err)
	budget := resourceguard.NewGrowthBudgetWithAuthority(resourceguard.DefaultGrowthConfig(), authority)
	fixture := newQuietRelayFixture(t, budget, 0, false)
	pair := newRelayProbePair(t, false)
	fixture.start(t, pair, "bulk.example")

	const payloadSize = 2 << 20
	uploadPayload := bytes.Repeat([]byte{0xA5}, payloadSize)
	downloadPayload := bytes.Repeat([]byte{0x5A}, payloadSize)
	uploadSink := &keepingWriter{}
	downloadSink := &keepingWriter{}

	uploadWritten := make(chan struct{})
	go func() {
		defer close(uploadWritten)
		_, _ = pair.app.Write(uploadPayload)
	}()
	downloadWritten := make(chan struct{})
	go func() {
		defer close(downloadWritten)
		_, _ = pair.peer.Write(downloadPayload)
	}()
	uploadDrained := make(chan struct{})
	go func() {
		defer close(uploadDrained)
		_, _ = io.CopyN(uploadSink, pair.peer, payloadSize)
	}()
	downloadDrained := make(chan struct{})
	go func() {
		defer close(downloadDrained)
		_, _ = io.CopyN(downloadSink, pair.app, payloadSize)
	}()

	for name, done := range map[string]chan struct{}{"upload": uploadWritten, "download": downloadWritten} {
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatalf("the %s payload was never accepted by the authority-backed connection", name)
		}
	}
	require.Eventually(t, func() bool {
		return pair.inbound.grownReads() && pair.outbound.grownReads()
	}, 30*time.Second, time.Millisecond, "a direction was not allowed to grow under the Normal authority cap")

	stats := budget.Stats()
	require.True(t, stats.TicketMode)
	require.Equal(t, 2, stats.InUse, "both grown directions hold one committed Growth ticket each")
	require.Equal(t, uint64(2), stats.Granted)
	require.Equal(t, uint64(2), stats.TicketCommitted)
	require.Equal(t, 2, stats.TicketOpen, "committed tickets stay open while the enlarged buffers live")
	require.Equal(t, int64(2), authority.Stats().Categories[resourceguard.BudgetCategoryGrowth].Used)
	require.Equal(t, uint64(2), authority.Stats().Categories[resourceguard.BudgetCategoryGrowth].Granted)

	for name, done := range map[string]chan struct{}{"upload": uploadDrained, "download": downloadDrained} {
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatalf("the %s payload never reached the far application side", name)
		}
	}
	require.Equal(t, uploadPayload, uploadSink.bytes(), "the authority-backed upload lost or reordered payload bytes")
	require.Equal(t, downloadPayload, downloadSink.bytes(), "the authority-backed download lost or reordered payload bytes")

	pair.close()
	require.Eventually(t, func() bool { return budget.Stats().InUse == 0 },
		30*time.Second, time.Millisecond, "Growth tickets were not returned when the copies ended")
	final := budget.Stats()
	require.Equal(t, uint64(2), final.Released)
	require.Zero(t, final.DoubleReleases)
	require.Zero(t, authority.Stats().Categories[resourceguard.BudgetCategoryGrowth].Used)
	require.Equal(t, uint64(2), authority.Stats().Categories[resourceguard.BudgetCategoryGrowth].Released)
}
