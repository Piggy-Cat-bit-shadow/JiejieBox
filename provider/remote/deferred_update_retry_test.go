package remote

// G2 — a BuildGate deferral must not lose the scheduled provider refresh until the next
// update_interval. The scheduled loop retries the deferred attempt after a bounded, jittered
// backoff, still through BuildGate, and returns to update_interval after a successful update.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/resourceguard"

	"github.com/stretchr/testify/require"
)

type deferredProviderRetryFixture struct {
	provider  *ProviderRemote
	authority *resourceguard.BudgetAuthority
	gate      *buildgate.Gate
	hits      *atomic.Int32
}

func newDeferredProviderRetryFixture(t *testing.T, level resourceguard.Level, interval time.Duration) *deferredProviderRetryFixture {
	t.Helper()
	hits := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = writer.Write([]byte(buildDeferralDocument))
	}))
	t.Cleanup(server.Close)

	authority := resourceguard.NewBudgetAuthority()
	publishDeferredProviderLevel(t, authority, level, 1)
	gate := buildgate.NewWithAuthoritySource(
		resourceguard.Config{Limit: 4, Queue: 0, Wait: 20 * time.Millisecond},
		func() *resourceguard.BudgetAuthority { return authority },
		nil,
	)
	provider, _ := newRemoteHarness(t, server.URL)
	// The scheduled loop uses the provider's lifecycle context; that is where the production
	// Box's shared build reservation lives.
	provider.ctx = buildgate.ContextWithGate(provider.ctx, gate)
	provider.httpClient = server.Client()
	provider.updateInterval = interval

	return &deferredProviderRetryFixture{provider: provider, authority: authority, gate: gate, hits: hits}
}

func (f *deferredProviderRetryFixture) start(t *testing.T) {
	t.Helper()
	f.provider.ticker = time.NewTicker(f.provider.updateInterval)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.provider.loopUpdate()
	}()
	t.Cleanup(func() {
		_ = f.provider.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("provider update loop did not stop on Close")
		}
	})
}

func publishDeferredProviderLevel(t *testing.T, authority *resourceguard.BudgetAuthority, level resourceguard.Level, generation uint64) {
	t.Helper()
	_, err := authority.Publish(resourceguard.BudgetPublication{Level: level, Valid: true, Generation: generation})
	require.NoError(t, err)
}

// holdCriticalSlot fills the ONE build Critical admits, so every scheduled attempt is refused by
// BuildGate for real (the old version stays published and no request reaches the server).
func (f *deferredProviderRetryFixture) holdCriticalSlot(t *testing.T) func() {
	t.Helper()
	release, err := f.gate.Acquire(context.Background())
	require.NoError(t, err)
	return release
}

func TestADeferredProviderUpdateRetriesBeforeItsIntervalAndRecovers(t *testing.T) {
	for _, level := range []resourceguard.Level{resourceguard.LevelArmed, resourceguard.LevelNormal} {
		t.Run(level.String(), func(t *testing.T) {
			const interval = 2 * time.Second
			fixture := newDeferredProviderRetryFixture(t, resourceguard.LevelCritical, interval)
			release := fixture.holdCriticalSlot(t)
			defer release()
			fixture.start(t)

			require.Eventually(t, func() bool { return fixture.gate.Stats().Deferred >= 1 }, time.Second, 2*time.Millisecond,
				"the critical run must observe a legitimate BuildGate deferral")
			require.Zero(t, fixture.hits.Load(), "a deferred build must not download anything")

			publishDeferredProviderLevel(t, fixture.authority, level, 2)
			require.Eventually(t, func() bool { return fixture.hits.Load() >= 1 }, 1300*time.Millisecond, 5*time.Millisecond,
				"after pressure drops the deferred provider refresh must retry well before update_interval (2s)")

			recovered := fixture.hits.Load()
			time.Sleep(700 * time.Millisecond)
			require.Equal(t, recovered, fixture.hits.Load(),
				"a successful refresh must still wait its normal update_interval before the next attempt")
			require.Eventually(t, func() bool { return fixture.hits.Load() > recovered }, 3*time.Second, 5*time.Millisecond,
				"the next successful refresh must still occur on the normal update_interval cadence")
		})
	}
}

func TestSustainedCriticalProviderDeferralsStayBounded(t *testing.T) {
	const interval = 2 * time.Second
	fixture := newDeferredProviderRetryFixture(t, resourceguard.LevelCritical, interval)
	release := fixture.holdCriticalSlot(t)
	defer release()
	fixture.start(t)

	require.Eventually(t, func() bool { return fixture.gate.Stats().Deferred >= 3 }, 3500*time.Millisecond, 5*time.Millisecond,
		"a deferred update must keep retrying while Critical holds the slot, with backoff")
	require.Zero(t, fixture.hits.Load(), "no retry may bypass BuildGate during sustained Critical")

	before := fixture.gate.Stats().Deferred
	time.Sleep(500 * time.Millisecond)
	after := fixture.gate.Stats().Deferred
	require.LessOrEqual(t, after-before, uint64(2),
		"the retry backoff must reach its cap and not turn into a tight loop")
	require.LessOrEqual(t, after, uint64(8),
		"a short sustained-Critical window must produce only a bounded number of retries")
}

func TestAManualProviderRefreshDeferredByBuildGateArmsTheAutomaticRetry(t *testing.T) {
	const interval = 2 * time.Second
	fixture := newDeferredProviderRetryFixture(t, resourceguard.LevelCritical, interval)
	release := fixture.holdCriticalSlot(t)
	defer release()
	t.Cleanup(func() { _ = fixture.provider.Close() })
	// The explicit call resets the ticker to update_interval before its fetch; on a deferral it
	// must re-arm the short retry instead of leaving the refused refresh waiting a full interval.
	fixture.provider.ticker = time.NewTicker(time.Hour)

	_, err := fixture.provider.UpdateWithReportContext(context.Background())
	require.ErrorIs(t, err, buildgate.ErrDeferred)
	select {
	case <-fixture.provider.ticker.C:
	case <-time.After(time.Second):
		t.Fatal("a deferred manual provider refresh did not arm the bounded automatic retry")
	}
}
