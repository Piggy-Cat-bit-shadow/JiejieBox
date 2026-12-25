package rule

// G2 — the remote rule-set refresh loop shares the provider's deferred-build recovery: a
// BuildGate refusal is retried after bounded, jittered backoff through the same gate, and a
// successful refresh returns to update_interval.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/resourceguard"

	"github.com/stretchr/testify/require"
)

func publishDeferredRuleSetLevel(t *testing.T, authority *resourceguard.BudgetAuthority, level resourceguard.Level, generation uint64) {
	t.Helper()
	_, err := authority.Publish(resourceguard.BudgetPublication{Level: level, Valid: true, Generation: generation})
	require.NoError(t, err)
}

func newDeferredRuleSetRetryFixture(t *testing.T, level resourceguard.Level, interval time.Duration) (*updaterFixture, *resourceguard.BudgetAuthority, *buildgate.Gate) {
	t.Helper()
	authority := resourceguard.NewBudgetAuthority()
	publishDeferredRuleSetLevel(t, authority, level, 1)
	gate := buildgate.NewWithAuthoritySource(
		resourceguard.Config{Limit: 4, Queue: 0, Wait: 20 * time.Millisecond},
		func() *resourceguard.BudgetAuthority { return authority },
		nil,
	)
	ctx := buildgate.ContextWithGate(context.Background(), gate)
	fixture := newUpdaterFixture(t, ctx, interval)
	return fixture, authority, gate
}

func TestADeferredRuleSetRefreshRetriesBeforeItsIntervalAndRecovers(t *testing.T) {
	const interval = 2 * time.Second
	fixture, authority, gate := newDeferredRuleSetRetryFixture(t, resourceguard.LevelCritical, interval)
	release, err := gate.Acquire(context.Background())
	require.NoError(t, err, "Critical admits one build; the holder fills that slot")
	t.Cleanup(release)
	fixture.updater.Start()
	t.Cleanup(func() { _ = fixture.updater.Close() })

	require.Eventually(t, func() bool { return gate.Stats().Deferred >= 1 }, time.Second, 2*time.Millisecond,
		"the initial automatic rule-set load must observe a legitimate BuildGate deferral")
	require.Zero(t, fixture.hits.Load(), "a deferred rule-set build must not download anything")

	publishDeferredRuleSetLevel(t, authority, resourceguard.LevelNormal, 2)
	require.Eventually(t, func() bool { return fixture.hits.Load() >= 1 }, 1300*time.Millisecond, 5*time.Millisecond,
		"after pressure drops the deferred rule-set refresh must retry well before update_interval (2s)")

	recovered := fixture.hits.Load()
	time.Sleep(700 * time.Millisecond)
	require.Equal(t, recovered, fixture.hits.Load(),
		"a successful rule-set refresh must still wait its normal update_interval")
	require.Eventually(t, func() bool { return fixture.hits.Load() > recovered }, 3*time.Second, 5*time.Millisecond,
		"the next rule-set refresh must still occur on the normal update_interval cadence")
}

func TestSustainedCriticalRuleSetDeferralsStayBoundedAndRecover(t *testing.T) {
	const interval = 2 * time.Second
	fixture, authority, gate := newDeferredRuleSetRetryFixture(t, resourceguard.LevelCritical, interval)
	release, err := gate.Acquire(context.Background())
	require.NoError(t, err)
	t.Cleanup(release)
	fixture.updater.Start()
	t.Cleanup(func() { _ = fixture.updater.Close() })

	require.Eventually(t, func() bool { return gate.Stats().Deferred >= 3 }, 3500*time.Millisecond, 5*time.Millisecond,
		"a deferred rule-set refresh must keep retrying while Critical holds the slot, with backoff")
	require.Zero(t, fixture.hits.Load(), "no rule-set retry may bypass BuildGate during sustained Critical")

	before := gate.Stats().Deferred
	time.Sleep(500 * time.Millisecond)
	after := gate.Stats().Deferred
	require.LessOrEqual(t, after-before, uint64(2),
		"the rule-set retry backoff must reach its cap and not turn into a tight loop")
	require.LessOrEqual(t, after, uint64(8),
		"a short sustained-Critical window must produce only a bounded number of retries")

	publishDeferredRuleSetLevel(t, authority, resourceguard.LevelArmed, 2)
	require.Eventually(t, func() bool { return fixture.hits.Load() >= 1 }, 1300*time.Millisecond, 5*time.Millisecond,
		"the deferred rule-set refresh must recover once pressure drops to Armed")
}
