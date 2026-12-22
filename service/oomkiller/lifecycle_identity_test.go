package oomkiller

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// newNetworkExtensionLifecycleService uses the exact NewService body (newServiceWithMode) with the
// NetworkExtension policy supplied explicitly. Host builds cannot make resolvePolicyMode return
// NetworkExtension (C.IsIos is false); tests that need the production Authority/Guard creation
// path use this same helper, with a long sampling interval so only explicit polls run.
func newNetworkExtensionLifecycleService(t *testing.T, tag string) *Service {
	t.Helper()
	ctx := singservice.ContextWithRegistry(context.Background(), singservice.NewRegistry())
	created, err := newServiceWithMode(ctx, log.NewNOPFactory().Logger(), tag, option.OOMKillerServiceOptions{}, 0, policyModeNetworkExtension)
	require.NoError(t, err)
	service, ok := created.(*Service)
	require.True(t, ok)
	service.timerConfig.minInterval = time.Hour
	service.timerConfig.maxInterval = 2 * time.Hour
	return service
}

// TestServiceLifecycleAuthorityIsolation checks the production identity boundary: every
// NewService body invocation gets a new Authority object and a different non-zero lifecycle
// generation (stamped into the initial snapshot and every publication). After the first Service
// stops, its queued guard waiter, still-reserved ticket and late committed-ticket Release cannot
// grant or charge the successor; the old Release settles only the old ledger.
func TestServiceLifecycleAuthorityIsolation(t *testing.T) {
	first := newNetworkExtensionLifecycleService(t, "oomkiller-first")
	second := newNetworkExtensionLifecycleService(t, "oomkiller-second")

	require.NotSame(t, first.authority, second.authority)
	require.NotSame(t, first.guard, second.guard)
	require.NotZero(t, first.lifecycleGeneration)
	require.NotZero(t, second.lifecycleGeneration)
	require.NotEqual(t, first.lifecycleGeneration, second.lifecycleGeneration)
	require.Equal(t, first.lifecycleGeneration, first.authority.Snapshot().Generation)
	require.Equal(t, second.lifecycleGeneration, second.authority.Snapshot().Generation)
	require.Same(t, first.authority, first.guard.BudgetAuthority())
	require.Same(t, second.authority, second.guard.BudgetAuthority())

	firstRunning := true
	t.Cleanup(func() {
		if firstRunning {
			first.stopTimer()
		}
	})
	require.NoError(t, first.startTimer())
	firstTimer := first.adaptiveTimer.Load()
	require.NotNil(t, firstTimer)
	firstTimer.sampleFunc = func() memorySample { return idleSample(20) }
	firstTimer.poll()
	require.Eventually(t, firstTimer.executorIdle, 3*time.Second, time.Millisecond)

	firstSnapshot := first.authority.Snapshot()
	require.True(t, firstSnapshot.Valid)
	require.True(t, firstSnapshot.GenerationActive)
	require.Equal(t, resourceguard.LevelNormal, firstSnapshot.Level)
	require.Equal(t, first.lifecycleGeneration, firstSnapshot.Generation)

	committed, err := first.authority.Reserve(resourceguard.BudgetRequest{
		Category: resourceguard.BudgetCategoryGrowth, Amount: 2, Epoch: first.lifecycleGeneration,
	})
	require.NoError(t, err)
	_, err = committed.Commit(2)
	require.NoError(t, err)
	reserved, err := first.authority.Reserve(resourceguard.BudgetRequest{
		Category: resourceguard.BudgetCategoryGrowth, Amount: 3, Epoch: first.lifecycleGeneration,
	})
	require.NoError(t, err)

	// Fill the old Guard's Normal gate and queue one old waiter behind it.
	limit := resourceguard.DefaultNetworkExtensionConfig().Limit
	held := make([]*resourceguard.Permit, 0, limit)
	defer func() {
		for _, permit := range held {
			if permit != nil {
				permit.Release()
			}
		}
	}()
	for index := 0; index < limit; index++ {
		permit, acquireErr := first.guard.AcquireFor(context.Background(), resourceguard.ClassNormal, "")
		require.NoError(t, acquireErr)
		held = append(held, permit)
	}
	waiterContext, cancelWaiter := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWaiter()
	waiterResult := make(chan error, 1)
	go func() {
		permit, acquireErr := first.guard.AcquireFor(waiterContext, resourceguard.ClassNormal, "")
		if permit != nil {
			permit.Release()
		}
		waiterResult <- acquireErr
	}()
	require.Eventually(t, func() bool { return first.guard.Stats().Gate.Waiters >= 1 }, 3*time.Second, time.Millisecond)

	first.stopTimer()
	firstRunning = false
	require.True(t, first.authority.Stopped())
	require.False(t, first.authority.Snapshot().GenerationActive)

	// The successor is a distinct Service object / Authority / generation. Its fresh normal
	// publication has full capacity: no old ticket or queued caller is charged to it.
	secondRunning := true
	t.Cleanup(func() {
		if secondRunning {
			second.stopTimer()
		}
	})
	require.NoError(t, second.startTimer())
	secondTimer := second.adaptiveTimer.Load()
	require.NotNil(t, secondTimer)
	secondTimer.sampleFunc = func() memorySample { return idleSample(20) }
	secondTimer.poll()
	require.Eventually(t, secondTimer.executorIdle, 3*time.Second, time.Millisecond)
	secondSnapshot := second.authority.Snapshot()
	require.True(t, secondSnapshot.Valid)
	require.True(t, secondSnapshot.GenerationActive)
	require.Equal(t, second.lifecycleGeneration, secondSnapshot.Generation)
	require.NotEqual(t, firstSnapshot.Generation, secondSnapshot.Generation)

	// Free one old slot while the successor is live. The old queued caller wakes at the old gate
	// but post-grant revalidation sees the old Authority inactive/generation boundary and refuses.
	held[0].Release()
	held[0] = nil
	select {
	case waiterErr := <-waiterResult:
		require.ErrorIs(t, waiterErr, resourceguard.ErrBudgetGeneration)
	case <-time.After(3 * time.Second):
		t.Fatal("the old queued caller was not rejected after the old Service stopped")
	}

	// Old uncommitted ticket cannot commit now that its successor is live; it refunds once to the
	// old ledger only. An old committed ticket can still Release and settle the old ledger.
	receipt, commitErr := reserved.Commit(3)
	require.ErrorIs(t, commitErr, resourceguard.ErrBudgetGeneration)
	require.Equal(t, int64(3), receipt.Returned)
	require.Equal(t, resourceguard.BudgetTicketClosed, receipt.State)
	oldStats := first.authority.Stats().Categories[resourceguard.BudgetCategoryGrowth]
	require.Equal(t, int64(2), oldStats.Used)
	require.Zero(t, oldStats.Reserved)

	receipt, releaseErr := committed.Release()
	require.NoError(t, releaseErr)
	require.Equal(t, int64(2), receipt.Returned)
	oldStats = first.authority.Stats().Categories[resourceguard.BudgetCategoryGrowth]
	require.Zero(t, oldStats.Used)
	require.Zero(t, oldStats.Reserved)
	newStats := second.authority.Stats().Categories[resourceguard.BudgetCategoryGrowth]
	require.Zero(t, newStats.Used, "an old Release must not settle the successor's ledger")
	require.Zero(t, newStats.Reserved)

	if _, reserveErr := first.authority.Reserve(resourceguard.BudgetRequest{
		Category: resourceguard.BudgetCategoryGrowth, Amount: 1, Epoch: first.lifecycleGeneration,
	}); !errors.Is(reserveErr, resourceguard.ErrBudgetGeneration) {
		t.Fatalf("old Authority Reserve after Stop error=%v, want ErrBudgetGeneration", reserveErr)
	}
	// A new caller through the successor's own guard is admitted independently.
	newPermit, err := second.guard.AcquireFor(context.Background(), resourceguard.ClassNormal, "")
	require.NoError(t, err)
	require.NotNil(t, newPermit)
	newPermit.Release()
	require.False(t, first.authority.Snapshot().GenerationActive)
	require.False(t, second.authority.Stopped())
	second.stopTimer()
	secondRunning = false
}

// TestStoppedServiceTimerRestartFailsClosed: after Stop the Service's Authority is terminal.
// Calling startTimer again on that same Service must be refused at the lifecycle boundary instead
// of installing a timer that appears alive while every admission is closed. A new Service is the
// only way to get a new Authority generation.
func TestStoppedServiceTimerRestartFailsClosed(t *testing.T) {
	service := newNetworkExtensionLifecycleService(t, "oomkiller-restart")
	running := true
	t.Cleanup(func() {
		if running {
			service.stopTimer()
		}
	})
	require.NoError(t, service.startTimer())
	firstTimer := service.adaptiveTimer.Load()
	require.NotNil(t, firstTimer)
	firstTimer.sampleFunc = func() memorySample { return idleSample(20) }
	firstTimer.poll()
	require.Eventually(t, firstTimer.executorIdle, 3*time.Second, time.Millisecond)
	firstSnapshot := service.authority.Snapshot()
	require.True(t, firstSnapshot.Valid)
	require.True(t, firstSnapshot.GenerationActive)
	require.Equal(t, service.lifecycleGeneration, firstSnapshot.Generation)

	service.stopTimer()
	running = false
	require.True(t, service.authority.Stopped())
	afterStop := service.authority.Snapshot()
	require.False(t, afterStop.GenerationActive)
	require.Equal(t, service.lifecycleGeneration, afterStop.Generation)

	err := service.startTimer()
	require.Error(t, err, "a stopped Service lifecycle must not install a new timer")
	require.Same(t, firstTimer, service.adaptiveTimer.Load(), "the failed restart must not replace the stopped timer")
	require.True(t, service.authority.Stopped())
	require.False(t, service.authority.Snapshot().GenerationActive)
	require.Equal(t, afterStop.Version, service.authority.Snapshot().Version)

	permit, acquireErr := service.guard.AcquireFor(context.Background(), resourceguard.ClassNormal, "")
	require.Nil(t, permit)
	require.ErrorIs(t, acquireErr, resourceguard.ErrBudgetGeneration)
	require.False(t, service.guard.Stats().BudgetGenerationActive)

	// The next Service gets a new Authority + generation; the old generation cannot be reused.
	successor := newNetworkExtensionLifecycleService(t, "oomkiller-restart-successor")
	require.NotSame(t, service.authority, successor.authority)
	require.NotEqual(t, service.lifecycleGeneration, successor.lifecycleGeneration)
	require.NotEqual(t, service.lifecycleGeneration, successor.authority.Snapshot().Generation)
}

// TestReloadDoesNotCarryOldDirectorReceiptsOrCredits: a late director receipt belongs to the old
// timer's planner/queue. Reload constructs a new Service, Authority and timer; no receipt slice,
// pending action, credited bytes or observation sequence from the stopped timer is inherited.
func TestReloadDoesNotCarryOldDirectorReceiptsOrCredits(t *testing.T) {
	oldService := newNetworkExtensionLifecycleService(t, "oomkiller-old-receipt")
	oldRunning := true
	t.Cleanup(func() {
		if oldRunning {
			oldService.stopTimer()
		}
	})
	require.NoError(t, oldService.startTimer())
	oldTimer := oldService.adaptiveTimer.Load()
	require.NotNil(t, oldTimer)
	oldService.stopTimer()
	oldRunning = false

	// Simulate a receipt for an old action arriving at the already stopped old timer only.
	oldTimer.access.Lock()
	oldTimer.memoryDirectorReceipts = append(oldTimer.memoryDirectorReceipts, MemoryDirectorReceipt{
		ActionID: "old-instance-only", CandidateID: "dns", Generation: 1, Executed: true, ActualReleasedBytes: 7 << 20,
	})
	oldTimer.memoryDirector.creditedBytes = 7 << 20
	oldTimer.memoryDirector.sequence = 41
	oldTimer.access.Unlock()

	newService := newNetworkExtensionLifecycleService(t, "oomkiller-new-receipt")
	newRunning := true
	t.Cleanup(func() {
		if newRunning {
			newService.stopTimer()
		}
	})
	require.NoError(t, newService.startTimer())
	newTimer := newService.adaptiveTimer.Load()
	require.NotNil(t, newTimer)
	require.NotSame(t, oldTimer, newTimer)
	require.NotSame(t, oldService.authority, newService.authority)
	require.NotEqual(t, oldService.lifecycleGeneration, newService.lifecycleGeneration)

	newTimer.access.Lock()
	require.Empty(t, newTimer.memoryDirectorReceipts, "a new Service timer must start without old receipts")
	require.Zero(t, newTimer.memoryDirector.CreditedBytes())
	require.Zero(t, newTimer.memoryDirector.sequence)
	_, hasPending := newTimer.memoryDirector.PendingAction()
	require.False(t, hasPending)
	newTimer.access.Unlock()

	oldTimer.access.Lock()
	require.Len(t, oldTimer.memoryDirectorReceipts, 1, "the old timer keeps its own late receipt; it is not copied")
	require.Equal(t, uint64(7<<20), oldTimer.memoryDirector.CreditedBytes())
	oldTimer.access.Unlock()
	newService.stopTimer()
	newRunning = false
}
