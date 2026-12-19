package oomkiller

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// TestCrisisExecutorOwnsSharedGuardClaimDuringReset is the production-path half: the real
// adaptiveTimer crisis executor must take the SAME ReclaimClaim as Guard.runShed. When the reset
// publishes Critical and an admission advances the guard there, the shed hook must see the claim
// already held and stay out of the pools.
func TestCrisisExecutorOwnsSharedGuardClaimDuringReset(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	timer := fixture.adaptiveTimer
	owner := &Service{}
	owner.guard = resourceguard.NewGuard(resourceguard.DefaultNetworkExtensionConfig(), owner.guardLevel)
	timer.pressure = &owner.pressure
	owner.adaptiveTimer.Store(timer)
	var shed, reset atomic.Int32
	var claimAtReset atomic.Bool
	owner.guard.RegisterShed(func() { shed.Add(1) })
	timer.releaseNetwork = func(context.Context) {
		reset.Add(1)
		claimAtReset.Store(owner.guard.ReclaimClaim().Running())
		owner.guard.Advance()
	}
	require.True(t, owner.RequestPostCloseReclaimForOperation("close-all-guard-crisis"))
	acknowledgeGrace(t, timer, clock)
	snapshot := waitForReclaimActions(t, timer, observer, clock, 1)
	require.EqualValues(t, 1, reset.Load(), "the measured crisis actually ran the reset")
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[0].Kind)
	require.Equal(t, resourceguard.LevelCritical, owner.guard.Stats().Level)
	require.True(t, claimAtReset.Load(), "the production crisis reset must own the same claim as guard.runShed")
	require.Zero(t, shed.Load(), "the guard must not execute its shed hooks while the crisis resets the pools")
	require.False(t, owner.guard.ReclaimClaim().Running(), "the executor must return the shared claim")
}

type blockedGuardClaim struct {
	timer   *layeredTimer
	guard   *resourceguard.Guard
	entered chan struct{}
	release chan struct{}
	done    chan resourceguard.Level
}

func startBlockedGuardClaim(t *testing.T, timer *layeredTimer) *blockedGuardClaim {
	t.Helper()
	owner := &Service{}
	owner.guard = resourceguard.NewGuard(resourceguard.DefaultNetworkExtensionConfig(), owner.guardLevel)
	timer.pressure = &owner.pressure
	owner.adaptiveTimer.Store(timer.adaptiveTimer)
	timer.adaptiveTimer.reclaimClaim.Store(owner.guard.ReclaimClaim())
	owner.pressure.Store(uint32(tun.MemoryPressureCritical))
	guard := owner.guard
	blocked := &blockedGuardClaim{timer: timer, guard: guard, entered: make(chan struct{}), release: make(chan struct{}), done: make(chan resourceguard.Level, 1)}
	var once sync.Once
	guard.RegisterShed(func() {
		once.Do(func() { close(blocked.entered) })
		<-blocked.release
	})
	go func() { blocked.done <- guard.Advance() }()
	select {
	case <-blocked.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("guard never entered its blocking shed hook")
	}
	require.True(t, guard.ReclaimClaim().Running())
	return blocked
}

func (b *blockedGuardClaim) letGo(t *testing.T) {
	t.Helper()
	close(b.release)
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
		t.Fatal("guard shed never returned")
	}
	// Do not assert !Running here: a waiting explicit/crisis executor may legitimately acquire the
	// claim the instant the guard releases it. The individual tests check final release after the
	// executor is idle.
}

// TestGuardShedClaimFirstDefersExplicitCloseAllUntilClaimReturns covers the opposite order. A
// real Guard transition holds the shared claim inside a blocking shed hook; a CloseAll request
// arrives meanwhile. The explicit request must NOT be dropped and the executor must NOT enter the
// pools concurrently. Once the guard returns, the same request runs exactly once, finishes, and
// hands the claim back.
func TestGuardShedClaimFirstDefersExplicitCloseAllUntilClaimReturn(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	timer := fixture.adaptiveTimer
	blocked := startBlockedGuardClaim(t, fixture)
	require.True(t, timer.requestPostCloseReclaimForOperation("close-all-while-guard-holds"))
	acknowledgeGrace(t, timer, clock)
	require.Eventually(t, func() bool { return blocked.guard.ReclaimClaim().Stats().Skipped >= 1 }, 5*time.Second, time.Millisecond,
		"the executor never attempted the shared claim")
	require.False(t, timer.executorIdle(), "the explicit request must be waiting for the shared claim, not dropped")
	require.Zero(t, observer.snapshot(*clock).Actions, "pools were touched while the guard held the claim")
	blocked.letGo(t)
	snapshot := waitForReclaimActions(t, timer, observer, clock, 1)
	require.EqualValues(t, 1, snapshot.Actions, "the explicit request must run exactly once after the claim returns")
	require.Equal(t, reclaimActionKindPostClose, snapshot.Recent[0].Kind)
	require.Equal(t, "runtime", snapshot.Recent[0].Stage)
	require.False(t, blocked.guard.ReclaimClaim().Running(), "the OOM executor leaked the shared claim")
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
}

// TestGuardShedClaimFirstDoesNotDropCrisis covers the mandatory reset obligation. The guard's
// shed owns the claim first; a measured crisis is queued meanwhile. It must wait for that claim
// and still perform its one network reset, not be collapsed as an automatic redundant pass.
func TestGuardShedClaimFirstDoesNotDropCrisis(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	timer := fixture.adaptiveTimer
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }
	blocked := startBlockedGuardClaim(t, fixture)
	timer.poll()
	require.Eventually(t, func() bool { return blocked.guard.ReclaimClaim().Stats().Skipped >= 1 }, 5*time.Second, time.Millisecond,
		"the crisis executor never attempted the shared claim")
	require.Zero(t, resets.Load(), "the crisis reset ran while the guard shed held the shared claim")
	blocked.letGo(t)
	snapshot := waitForReclaimActions(t, timer, observer, clock, 1)
	require.EqualValues(t, 1, resets.Load(), "a crisis that waited for guard shed must still perform its reset")
	require.Equal(t, reclaimActionKindCrisis, snapshot.Recent[len(snapshot.Recent)-1].Kind)
	require.False(t, blocked.guard.ReclaimClaim().Running(), "the crisis executor leaked the shared claim")
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
}

// TestGuardShedClaimFirstDoesNotConsumePressureCollection: guard's real shed hooks only close idle
// pools; they cannot replace the pressure executor's cache flush + forced GC. A pressure callback
// accepted while the guard holds the shared claim must remain owed and run after the claim returns.
func TestGuardShedClaimFirstDoesNotConsumePressureCollection(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	timer := fixture.adaptiveTimer
	blocked := startBlockedGuardClaim(t, fixture)
	released := false
	defer func() {
		if !released {
			blocked.letGo(t)
		}
	}()
	timer.notifyPressure()
	require.Eventually(t, func() bool { return blocked.guard.ReclaimClaim().Stats().Skipped >= 1 },
		time.Second, time.Millisecond)
	require.Zero(t, observer.snapshot(*clock).Actions)
	blocked.letGo(t)
	released = true
	require.Eventually(t, func() bool {
		return timer.executorIdle() && observer.snapshot(*clock).Actions == 1
	}, time.Second, time.Millisecond, "the accepted pressure notification still owes its forced collection")
	snapshot := observer.snapshot(*clock)
	require.Equal(t, reclaimActionKindPressure, snapshot.Recent[0].Kind)
	require.Equal(t, []string{"runtime"}, fixture.recordedOrder())
}

// TestStopWhileGuardHoldsClaimDiscardsWaitingCloseAll: the cancellable claim wait must not make
// timer.stop wait for an unrelated guard hook. Stopping cancels the wait and leaves no action.
func TestStopWhileGuardHoldsClaimDiscardsWaitingCloseAll(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 33)
	timer := fixture.adaptiveTimer
	blocked := startBlockedGuardClaim(t, fixture)
	defer blocked.letGo(t)
	require.True(t, timer.requestPostCloseReclaimForOperation("stop-while-waiting"))
	acknowledgeGrace(t, timer, clock)
	require.Eventually(t, func() bool { return blocked.guard.ReclaimClaim().Stats().Skipped >= 1 },
		time.Second, time.Millisecond)
	stopped := make(chan struct{})
	go func() { timer.stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stop waited for the unrelated guard hook")
	}
	require.Zero(t, observer.snapshot(*clock).Actions)
	require.True(t, timer.executorIdle())
}

// TestStartTimerAttachesSharedGuardClaim exercises the real Service.startTimer path: the timer
// that becomes visible through adaptiveTimer must already reference the guard's one claim.
func TestStartTimerAttachesSharedGuardClaim(t *testing.T) {
	service := &Service{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		timerConfig: timerConfig{
			policyMode:      policyModeMemoryLimit,
			memoryLimit:     50 * 1024 * 1024,
			minInterval:     time.Hour,
			maxInterval:     2 * time.Hour,
			safetyMargin:    5 * 1024 * 1024,
			hasSafetyMargin: true,
		},
		reclaim: newReclaimObserver(),
	}
	service.guard = resourceguard.NewGuard(resourceguard.DefaultNetworkExtensionConfig(), service.guardLevel)
	require.NoError(t, service.startTimer())
	t.Cleanup(service.stopTimer)
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	require.Same(t, service.guard.ReclaimClaim(), timer.reclaimClaim.Load(),
		"startTimer must publish the timer with the guard's shared reclaim claim already attached")
}
