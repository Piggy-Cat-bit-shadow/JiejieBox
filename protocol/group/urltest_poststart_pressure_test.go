package group

// The PostStart health round is automatic background work, so it is admitted by the same
// ResourceGuard BackgroundAllowed decision as the periodic loop. A Critical refusal must recover
// once pressure leaves Critical, without catching up every skipped window. Manual/forced rounds
// are demand and remain ungated.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func publishURLTestGuardLevel(t *testing.T, authority *resourceguard.BudgetAuthority, level resourceguard.Level, generation uint64) {
	t.Helper()
	_, err := authority.Publish(resourceguard.BudgetPublication{Level: level, Valid: true, Generation: generation})
	require.NoError(t, err)
}

func newPressureGatedURLTestGroup(t *testing.T, level resourceguard.Level, interval time.Duration, member adapter.Outbound) (*URLTestGroup, *resourceguard.BudgetAuthority) {
	t.Helper()
	authority := resourceguard.NewBudgetAuthority()
	publishURLTestGuardLevel(t, authority, level, 1)
	guard := resourceguard.NewGuardWithAuthority(resourceguard.DefaultNetworkExtensionConfig(), authority)
	ctx := resourceguard.NewContext(context.Background(), guard)
	ctx = service.ContextWithPtr(ctx, urltest.NewHistoryStorage())
	group, err := NewURLTestGroup(
		ctx,
		&stubOutboundManager{},
		log.NewNOPFactory().NewLogger("group"),
		[]adapter.Outbound{member},
		"https://probe.example/generate_204",
		interval,
		0,
		0,
		false,
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = group.Close() })
	return group, authority
}

func TestPostStartAutomaticRoundIsSuppressedUnderCriticalAndRecoversOnce(t *testing.T) {
	member := &probeMarkingOutbound{tag: "node"}
	group, authority := newPressureGatedURLTestGroup(t, resourceguard.LevelCritical, 40*time.Millisecond, member)

	group.PostStart()
	time.Sleep(200 * time.Millisecond)
	dials, _ := member.counts()
	require.Zero(t, dials,
		"Critical pressure must suppress the automatic PostStart health round, as it suppresses periodic rounds")

	publishURLTestGuardLevel(t, authority, resourceguard.LevelArmed, 2)
	require.Eventually(t, func() bool {
		current, _ := member.counts()
		return current > 0 && !group.checking.Load()
	}, 3*time.Second, 5*time.Millisecond,
		"the skipped PostStart round must retry after pressure leaves Critical instead of being starved")

	recovered, _ := member.counts()
	time.Sleep(300 * time.Millisecond)
	final, _ := member.counts()
	require.Equal(t, recovered, final,
		"recovery must run the deferred initial round once, not catch up multiple rounds")
}

func TestPostStartAutomaticRoundStillRunsAtArmedAndNormal(t *testing.T) {
	for _, level := range []resourceguard.Level{resourceguard.LevelNormal, resourceguard.LevelArmed} {
		t.Run(level.String(), func(t *testing.T) {
			member := &probeMarkingOutbound{tag: "node"}
			group, _ := newPressureGatedURLTestGroup(t, level, 40*time.Millisecond, member)
			group.PostStart()
			require.Eventually(t, func() bool {
				dials, _ := member.counts()
				return dials > 0
			}, 3*time.Second, 5*time.Millisecond,
				"Armed and Normal pressure must keep the automatic PostStart round")
		})
	}
}

func TestExplicitForcedURLTestRoundStillRunsUnderCritical(t *testing.T) {
	member := &probeMarkingOutbound{tag: "node"}
	group, _ := newPressureGatedURLTestGroup(t, resourceguard.LevelCritical, 40*time.Millisecond, member)
	group.PostStart()
	time.Sleep(150 * time.Millisecond)

	before, _ := member.counts()
	group.CheckOutbounds(context.Background(), true)
	after, _ := member.counts()
	require.Greater(t, after, before,
		"an explicit forced measurement is user demand and must not be gated by background pressure")
}

func TestPostStartRecoveryStopsWhenTheGroupCloses(t *testing.T) {
	member := &probeMarkingOutbound{tag: "node"}
	group, authority := newPressureGatedURLTestGroup(t, resourceguard.LevelCritical, 40*time.Millisecond, member)
	group.PostStart()
	time.Sleep(100 * time.Millisecond)
	require.NoError(t, group.Close())

	publishURLTestGuardLevel(t, authority, resourceguard.LevelNormal, 2)
	time.Sleep(200 * time.Millisecond)
	dials, _ := member.counts()
	require.Zero(t, dials, "a closed group must not probe when pressure recovers")
}
