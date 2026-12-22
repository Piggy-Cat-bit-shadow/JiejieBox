package oomkiller

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// authorityShedArbitrationFixture is the real Service/timer/BudgetAuthority/GuardWithAuthority path
// (newAuthorityPollService) with one registered shed hook and a controllable crisis reset seam.
// Production's releaseNetwork -> NetworkManager.ReleaseMemory -> trimIdleOwners calls the same
// CloseIdleConnections methods the production shed hooks use (anytls/trusttunnel; naive registers
// an empty hook). The counter therefore proves the crisis executed its covering reset; route's
// TestReleaseMemoryClosesIdleOwnersOnce pins that ReleaseMemory calls CloseIdleConnections.
type authorityShedArbitrationFixture struct {
	service *Service
	timer   *adaptiveTimer
	sheds   atomic.Int32
	resets  atomic.Int32
}

func newAuthorityShedArbitrationFixture(t *testing.T) *authorityShedArbitrationFixture {
	t.Helper()
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	timer.freeOSMemory = func() {}
	fixture := &authorityShedArbitrationFixture{service: service, timer: timer}
	timer.releaseNetwork = func(context.Context) { fixture.resets.Add(1) }
	service.guard.RegisterShed(func() { fixture.sheds.Add(1) })
	return fixture
}

// TestAuthorityCriticalEdgeGuardFirstRunsCrisisNotShed places a deterministic pause before the
// real crisis executor claims the shared claim, so the poll's afterPressurePublished -> guard.Advance
// critical transition gets the first chance to act. Before M1, the guard took the claim and ran its
// shed hook; the crisis then waited for the claim and still ran its reset: two passes for one edge.
// With the armed one-edge cover the guard leaves the edge to that crisis: shed=0, reset=1.
func TestAuthorityCriticalEdgeGuardFirstRunsCrisisNotShed(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	fixture.timer.sampleFunc = func() memorySample { return idleSample(45) }

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	fixture.timer.beforeCrisisClaimHook = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	var releaseOnce sync.Once
	releaseWorker := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseWorker)

	fixture.timer.poll()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("the crisis executor never reached the pre-claim pause")
	}
	require.Equal(t, uint64(1), fixture.service.guard.Stats().Transitions)
	require.Zero(t, fixture.sheds.Load(), "guard shed ran before the crisis executor: same edge would be cleaned twice")
	require.Zero(t, fixture.resets.Load(), "the crisis reset ran while its pre-claim pause was held")

	releaseWorker()
	require.Eventually(t, func() bool {
		return fixture.timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the crisis executor did not run once after the guard yielded the edge")
	require.Zero(t, fixture.sheds.Load())
	require.EqualValues(t, 1, fixture.resets.Load())
}

// TestAuthorityCriticalEdgeCrisisFinishesBeforeGuardAdvance forces the other interleaving: the real
// crisis executor completes its reset and releases the shared claim before the guard's Critical
// transition is allowed to apply (afterPressurePublished is held nil, then Advance is invoked).
// Before M1 the claim was already free by then, so the delayed guard transition ran its shed hook
// as a second pass. The armed finished-covered outcome must still suppress the hook exactly once.
func TestAuthorityCriticalEdgeCrisisFinishesBeforeGuardAdvance(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	fixture.timer.sampleFunc = func() memorySample { return idleSample(45) }

	delayedAdvance := fixture.timer.afterPressurePublished
	fixture.timer.afterPressurePublished = nil
	defer func() { fixture.timer.afterPressurePublished = delayedAdvance }()

	fixture.timer.poll()
	require.Eventually(t, func() bool {
		return fixture.timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the crisis executor did not finish before the delayed guard advance")
	require.Zero(t, fixture.sheds.Load())
	require.Zero(t, fixture.service.guard.Stats().Transitions, "the guard transition was deliberately delayed")

	require.Equal(t, resourceguard.LevelCritical, fixture.service.guard.Advance())
	require.Equal(t, uint64(1), fixture.service.guard.Stats().Transitions)
	require.Zero(t, fixture.sheds.Load(), "the delayed guard transition shed again after the crisis had already reset")
	require.EqualValues(t, 1, fixture.resets.Load())
}

// TestAuthorityCriticalEdgeCrisisOwnsWhileSharedClaimBusy holds the shared ReclaimClaim before the
// Critical poll. Poll's immediate guard.Advance must still consume the crisis cover and not touch
// the hooks; the crisis must remain a mandatory (waiting) obligation, run once after the claim is
// released, and the shed hook must stay at zero.
func TestAuthorityCriticalEdgeCrisisOwnsWhileSharedClaimBusy(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	fixture.timer.sampleFunc = func() memorySample { return idleSample(45) }
	claim := fixture.service.guard.ReclaimClaim()
	releaseClaim, claimed := claim.TryClaim()
	require.True(t, claimed)
	var releaseOnce sync.Once
	letGo := func() { releaseOnce.Do(releaseClaim) }
	t.Cleanup(letGo)

	fixture.timer.poll()
	require.Equal(t, uint64(1), fixture.service.guard.Stats().Transitions)
	require.Zero(t, fixture.sheds.Load())
	require.Zero(t, fixture.resets.Load(), "crisis must wait for the busy shared claim, not enter the pools")
	require.Eventually(t, func() bool { return !fixture.timer.executorIdle() }, 3*time.Second, time.Millisecond,
		"the accepted crisis is no longer a pending obligation while the claim is busy")

	letGo()
	require.Eventually(t, func() bool {
		return fixture.timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the mandatory crisis did not run when the shared claim became free")
	require.Zero(t, fixture.sheds.Load())
	require.EqualValues(t, 1, fixture.resets.Load())
}

// TestAuthorityCriticalCrisisRevokedStillRunsShedHooks: the crisis is revoked at its entry recheck
// (the controlled footprint drops below the crisis exit line before the executor runs), so it never
// reaches releaseNetworkMemory. The guard already yielded the edge's hooks to that crisis; the
// Finish(false) path must run them after the claim is released rather than losing idle cleanup.
func TestAuthorityCriticalCrisisRevokedStillRunsShedHooks(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	var reads atomic.Int32
	fixture.timer.sampleFunc = func() memorySample {
		if reads.Add(1) == 1 {
			return idleSample(45) // the poll's measured Critical trigger
		}
		return idleSample(20) // crisis entry recheck: below the 35 MiB crisis exit line, revoke
	}

	fixture.timer.poll()
	require.Eventually(t, func() bool {
		return fixture.timer.executorIdle() && fixture.sheds.Load() == 1
	}, 5*time.Second, time.Millisecond, "a revoked crisis lost the guard's deferred shed hooks")
	require.Zero(t, fixture.resets.Load(), "the revoked crisis must not call the network reset")
	require.Equal(t, resourceguard.LevelCritical, fixture.service.guard.Stats().Level)
	require.Equal(t, uint64(1), fixture.service.guard.Stats().Transitions)
}

// TestAuthorityCriticalReportOnlyLeavesShedHooksToGuard: report-only mode has no network reset, so
// it must not arm the crisis shed cover. The guard remains responsible for idle-owner hooks; the
// report-only executor still performs its cheap non-destructive pass.
func TestAuthorityCriticalReportOnlyLeavesShedHooksToGuard(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	fixture.timer.killerDisabled = true
	fixture.timer.sampleFunc = func() memorySample { return idleSample(45) }

	fixture.timer.poll()
	require.Eventually(t, func() bool {
		return fixture.timer.executorIdle() && fixture.sheds.Load() == 1
	}, 5*time.Second, time.Millisecond, "report-only mode did not leave idle-owner shed hooks to the Guard")
	require.Zero(t, fixture.resets.Load(), "report-only crisis must not perform the destructive network reset")
}
