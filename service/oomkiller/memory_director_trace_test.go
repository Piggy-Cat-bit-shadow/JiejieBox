package oomkiller

// M12/M14 additive trace identity for the memory director: timer/Service instance identity,
// instance-scoped ActionID, structured candidate rejections and receipt->retest links. Also
// covers reload isolation and the independent DNS stop-before-claim barrier with a real Service,
// real authority/timer/queue and the real DNS Router permission gate.

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// TestMemoryDirectorTraceRetestAndStructuredRejections is the pure planner trace contract.
func TestMemoryDirectorTraceRetestAndStructuredRejections(t *testing.T) {
	base := time.Unix(1800200000, 0).UTC()
	planner := MemoryDirectorPlanner{}
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)
	obs.InstanceID = 77
	obs.LifecycleGeneration = 88
	obs.Source = MemoryDirectorSourceManual

	chosen := mdTestCandidate("pool-a", MemoryDirectorKindPoolTrim, 1, 6)
	other := mdTestCandidate("pool-b", MemoryDirectorKindPoolTrim, 1, 4)
	other.Confidence = 60
	first := planner.Next(obs, []MemoryDirectorCandidate{chosen, other}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, uint64(77), first.InstanceID)
	require.Equal(t, uint64(88), first.LifecycleGeneration)
	require.Equal(t, obs.Generation, first.Generation)
	require.Equal(t, MemoryDirectorSourceManual, first.Source)
	require.Equal(t, uint64(77), first.Action.InstanceID)
	require.Equal(t, uint64(88), first.Action.LifecycleGeneration)
	require.Equal(t, "memory-director-i000077-000001", first.Action.ActionID,
		"timer/planner instance identity is part of ActionID")
	require.Len(t, first.Rejected, 1)
	require.Equal(t, "pool-b", first.Rejected[0].CandidateID)
	require.Equal(t, "eligible-not-selected", first.Rejected[0].Reason)

	// A stale-generation candidate is rejected with a structured reason (not only a Reason
	// string / aggregate counter).
	staleObs := mdTestObs(base, 46, resourceguard.LevelCritical, 2, 1)
	stale := mdTestCandidate("stale-pool", MemoryDirectorKindPoolTrim, 1, 3)
	stalePlanner := MemoryDirectorPlanner{}
	staleDecision := stalePlanner.Next(staleObs, []MemoryDirectorCandidate{stale}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, staleDecision.Kind)
	require.Len(t, staleDecision.Rejected, 1)
	require.Equal(t, "stale-generation", staleDecision.Rejected[0].Reason)
	require.Equal(t, uint64(1), staleDecision.Rejected[0].Generation)

	// Consuming the receipt yields an explicit retest link to the same action.
	afterObs := obs.Later(time.Second)
	afterObs.FootprintBytes = obs.FootprintBytes - 1<<20
	after := planner.Next(afterObs, []MemoryDirectorCandidate{chosen, other},
		[]MemoryDirectorReceipt{mdTestReceipt(first.Action, true, 4, MemoryDirectorWaitNone)})
	require.True(t, after.ReceiptApplied)
	require.NotNil(t, after.Retest)
	require.Equal(t, first.Action.ActionID, after.Retest.ActionID)
	require.Equal(t, afterObs.At, after.Retest.ObservedAt)
	require.Equal(t, afterObs.FootprintBytes, after.Retest.FootprintBytes)
	require.Equal(t, first.Action.FootprintBytes, after.Retest.BeforeFootprintBytes)
	require.True(t, after.Retest.Known)
	require.Equal(t, int64(-1<<20), after.Retest.DeltaBytes)
	require.Equal(t, uint64(77), after.InstanceID)
	require.Equal(t, uint64(88), after.LifecycleGeneration)
	require.Equal(t, MemoryDirectorSourceManual, after.Source)
	encoded, err := json.Marshal(after)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"Retest"`)
	require.Contains(t, string(encoded), `"InstanceID":77`)
}

// traceDNSHostService connects a real Service.startTimer (real lifecycleGeneration, Authority,
// timer and executor) to the real DNS Router fixture. host.adaptiveTimer is unused; its Router
// and connection counter are shared solely as input owners.
type traceDNSHostService struct {
	svc   *Service
	timer *adaptiveTimer
	host  *memoryDirectorHostFixture
}

func newTraceDNSHostService(t *testing.T, tag string) *traceDNSHostService {
	t.Helper()
	host := newMemoryDirectorHostFixture(t, 120)
	service := newNetworkExtensionLifecycleService(t, tag)
	service.ctx = singservice.ContextWith[adapter.DNSRouter](service.ctx, host.router)
	service.connections = host.conns
	require.NoError(t, service.startTimer())
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	timer.sampleFunc = func() memorySample { return memorySample{usage: host.usage.Load()} }
	timer.now = func() time.Time { return *host.clock }
	timer.freeOSMemory = func() {}
	return &traceDNSHostService{svc: service, timer: timer, host: host}
}

func (h *traceDNSHostService) pollStable() {
	h.timer.access.Lock()
	h.timer.lastGoroutines = runtime.NumGoroutine()
	h.timer.access.Unlock()
	h.timer.poll()
}

func (h *traceDNSHostService) report(t *testing.T) memoryDirectorReport {
	t.Helper()
	produced := h.timer.memoryDirectorMetadata()
	require.NotNil(t, produced)
	report, ok := produced.(memoryDirectorReport)
	require.True(t, ok)
	return report
}

// driveToAction follows the existing host sequence: 45 MiB crisis, then +31s sustained 46 MiB
// selects the real DNS memory-cache candidate through the production Service wiring.
func (h *traceDNSHostService) driveToAction(t *testing.T) MemoryDirectorDecision {
	t.Helper()
	h.host.setUsage(45)
	h.pollStable()
	require.Eventually(t, h.timer.executorIdle, 5*time.Second, time.Millisecond,
		"the 45 MiB crisis pass must finish before the sustained sample")
	h.host.advance(31 * time.Second)
	h.host.setUsage(46)
	h.pollStable()
	decision := h.timer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	return decision
}

// TestMemoryDirectorTraceServiceReloadIdentityAndLateReceipt uses two real Service instances
// (newServiceWithMode -> Authority/Guard/timer -> stop -> new Service) and the real DNS owner:
//
//   - the old Service's decisions/events carry the old timer InstanceID and old Service
//     lifecycleGeneration;
//   - the reloaded Service gets a different InstanceID/lifecycleGeneration and a different
//     ActionID (instance-scoped prefix), even though both planners start at actionSequence 1;
//   - an old receipt injected into the new timer cannot match/credit the new pending action
//     (same numeric sequence, different instance-scoped ActionID) and does not advance it;
//   - the old DNS stop barrier is independent of the scheduler's final timer check: an old action
//     parked at the owner-call seam after its timer check is refused once stop revoked the gate.
func TestMemoryDirectorTraceServiceReloadIdentityAndLateReceipt(t *testing.T) {
	old := newTraceDNSHostService(t, "trace-old")
	oldStopped := false
	t.Cleanup(func() {
		if !oldStopped {
			old.svc.stopTimer()
		}
	})

	oldActionDecision := old.driveToAction(t)
	require.Eventually(t, old.timer.executorIdle, 5*time.Second, time.Millisecond)
	oldReport := old.report(t)
	oldInstance := old.timer.memoryDirectorInstanceID
	require.NotZero(t, oldInstance)
	require.Equal(t, oldInstance, oldReport.InstanceID)
	require.Equal(t, old.svc.lifecycleGeneration, oldReport.LifecycleGeneration)
	require.NotZero(t, oldReport.LifecycleGeneration)
	require.Equal(t, oldInstance, oldReport.LastDecision.InstanceID)
	require.Equal(t, old.svc.lifecycleGeneration, oldReport.LastDecision.LifecycleGeneration)
	require.Equal(t, MemoryDirectorSourceOrdinary, oldReport.LastDecision.Source)
	require.NotZero(t, oldReport.LastDecision.Generation)
	require.Equal(t, oldReport.LastDecision.Obs.Generation, oldReport.LastDecision.Generation)
	require.NotEmpty(t, oldReport.Decisions)
	require.NotEmpty(t, oldReport.Events)
	for _, decision := range oldReport.Decisions {
		require.Equal(t, oldInstance, decision.InstanceID)
		require.Equal(t, old.svc.lifecycleGeneration, decision.LifecycleGeneration)
		require.Equal(t, MemoryDirectorSourceOrdinary, decision.Source)
		require.NotZero(t, decision.Generation)
		require.NotZero(t, decision.BudgetVersion)
	}
	for _, event := range oldReport.Events {
		require.Equal(t, oldInstance, event.InstanceID)
		require.Equal(t, old.svc.lifecycleGeneration, event.LifecycleGeneration)
		require.Equal(t, MemoryDirectorSourceOrdinary, event.Source)
		require.NotZero(t, event.ObservationGeneration)
		require.NotZero(t, event.BudgetVersion)
	}
	oldQueuedOrCompleted := 0
	for _, event := range oldReport.Events {
		if event.ActionID == oldActionDecision.Action.ActionID &&
			(event.Event == "queued" || event.Event == "started" || event.Event == "completed") {
			oldQueuedOrCompleted++
			require.Equal(t, oldActionDecision.Action.Generation, event.Generation)
		}
	}
	require.GreaterOrEqual(t, oldQueuedOrCompleted, 2,
		"queued/started/completed events must carry the old ActionID and generation")
	oldActionID := oldActionDecision.Action.ActionID
	require.Contains(t, oldActionID, "memory-director-i")
	require.Contains(t, oldActionID, fmt.Sprintf("i%06d-", oldInstance))
	old.svc.stopTimer()
	oldStopped = true

	newHost := newTraceDNSHostService(t, "trace-new")
	newStopped := false
	t.Cleanup(func() {
		if !newStopped {
			newHost.svc.stopTimer()
		}
	})
	// Park the new selected action at its post-timer-check owner seam so the new timer has a
	// pending action while no new receipt exists yet.
	entered, release := make(chan struct{}), make(chan struct{})
	var enteredOnce bool
	newHost.timer.memoryDirectorBeforeEffectHook = func() {
		if !enteredOnce {
			enteredOnce = true
			close(entered)
		}
		<-release
	}
	newActionDecision := newHost.driveToAction(t)
	newInstance := newHost.timer.memoryDirectorInstanceID
	require.NotZero(t, newInstance)
	require.NotEqual(t, oldInstance, newInstance)
	require.NotEqual(t, old.svc.lifecycleGeneration, newHost.svc.lifecycleGeneration)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the new selected DNS action never reached its post-check owner seam")
	}
	newActionID := newActionDecision.Action.ActionID
	require.NotEqual(t, oldActionID, newActionID,
		"a reloaded Service must not reuse the old action ID")
	require.Contains(t, newActionID, "memory-director-i")
	require.True(t, strings.HasPrefix(newActionID, "memory-director-i"),
		"instance-scoped ActionID prefix: %q", newActionID)

	// Late old receipt: same numeric planner sequence (1) as the new pending action, but the
	// old instance-scoped ActionID cannot match. Inject it into the NEW timer's owed receipts.
	oldReceipt := MemoryDirectorReceipt{
		ActionID:            oldActionID,
		CandidateID:         oldActionDecision.Action.CandidateID,
		Generation:          oldActionDecision.Action.Generation,
		Executed:            true,
		ActualReleasedBytes: 3 << 20,
		WaitKind:            MemoryDirectorWaitNone,
	}
	newHost.timer.access.Lock()
	newHost.timer.memoryDirectorReceipts = append(newHost.timer.memoryDirectorReceipts, oldReceipt)
	beforeCredited := newHost.timer.memoryDirector.CreditedBytes()
	newHost.timer.access.Unlock()
	newHost.pollStable()

	lateDecision := newHost.timer.memoryDirectorLastDecision
	require.False(t, lateDecision.ReceiptApplied)
	require.GreaterOrEqual(t, lateDecision.IgnoredReceipts, 1)
	require.Equal(t, newActionID, lateDecision.PendingActionID)
	require.Equal(t, newInstance, lateDecision.InstanceID)
	require.Equal(t, newHost.svc.lifecycleGeneration, lateDecision.LifecycleGeneration)
	require.Equal(t, beforeCredited, newHost.timer.memoryDirector.CreditedBytes(),
		"an old-instance receipt must not credit the new Service")
	pending, hasPending := newHost.timer.memoryDirector.PendingAction()
	require.True(t, hasPending)
	require.Equal(t, newActionID, pending.ActionID)

	// Release the new owner action and let the Service stop cleanly.
	close(release)
	newHost.timer.memoryDirectorBeforeEffectHook = nil
	require.Eventually(t, newHost.timer.executorIdle, 5*time.Second, time.Millisecond)
	newReport := newHost.report(t)
	require.Equal(t, newInstance, newReport.InstanceID)
	require.Equal(t, newHost.svc.lifecycleGeneration, newReport.LifecycleGeneration)
	for _, decision := range newReport.Decisions {
		require.Equal(t, newInstance, decision.InstanceID)
		require.Equal(t, newHost.svc.lifecycleGeneration, decision.LifecycleGeneration)
	}
	for _, event := range newReport.Events {
		require.Equal(t, newInstance, event.InstanceID)
		require.Equal(t, newHost.svc.lifecycleGeneration, event.LifecycleGeneration)
	}
	newIDs := make([]string, 0, len(newReport.Decisions))
	for _, decision := range newReport.Decisions {
		if decision.Action.ActionID != "" {
			newIDs = append(newIDs, decision.Action.ActionID)
		}
	}
	require.False(t, slices.Contains(newIDs, oldActionID),
		"old ActionID must not appear in the new Service's decisions")
	require.Contains(t, newActionID, fmt.Sprintf("i%06d-", newInstance))
	newHost.svc.stopTimer()
	newStopped = true
}

// TestMemoryDirectorTraceDNSStopRevokesBeforeUnclaimedAction parks the real DNS owner call at
// its post-timer-check seam, starts Service.stopTimer, waits until the shared gate is revoked
// and stop is blocked on the parked executor, then releases the old owner entry. The real DNS
// Router must refuse it (no real eviction/limit change) and record a not-executed receipt.
func TestMemoryDirectorTraceDNSStopRevokesBeforeUnclaimedAction(t *testing.T) {
	h := newTraceDNSHostService(t, "trace-dns-stop")
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			h.svc.stopTimer()
		}
	})
	initial := h.host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024))

	entered, releaseOwner := make(chan struct{}), make(chan struct{})
	realTrim := h.timer.memoryDirectorDNSTrimPermit
	require.NotNil(t, realTrim)
	h.timer.memoryDirectorDNSTrimPermit = func(target int64, permit adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt {
		close(entered)
		<-releaseOwner
		return realTrim(target, permit)
	}
	actionDecision := h.driveToAction(t)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the selected DNS action never reached its owner-call seam")
	}
	require.Empty(t, h.timer.memoryDirectorReceipts, "the parked owner call has not returned a receipt yet")

	stopDone := make(chan struct{})
	go func() {
		h.svc.stopTimer()
		close(stopDone)
	}()
	h.timer.access.Lock()
	gate := h.timer.memoryDirectorDNSGate
	h.timer.access.Unlock()
	require.NotNil(t, gate)
	require.Eventually(t, func() bool {
		_, published := gate.Current()
		return !published && h.svc.authority.Stopped()
	}, 5*time.Second, time.Millisecond,
		"stop must revoke the DNS gate and close the Authority before waiting")
	require.False(t, h.svc.authority.Snapshot().GenerationActive)
	select {
	case <-stopDone:
		t.Fatal("stop returned while the old DNS owner entry was still parked")
	default:
	}

	close(releaseOwner)
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not finish after releasing the parked old DNS owner entry")
	}
	stopped = true
	after := h.host.router.MemoryCacheStats()
	require.Equal(t, initial.UsedBytes, after.UsedBytes,
		"the old DNS action must not evict after stop revoked the shared gate")
	require.Equal(t, initial.ExactEntries, after.ExactEntries)
	require.Equal(t, initial.LimitBytes, after.LimitBytes)

	h.timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), h.timer.memoryDirectorReceipts...)
	h.timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, actionDecision.Action.ActionID, receipts[0].ActionID)
	require.False(t, receipts[0].Executed)
	require.Zero(t, receipts[0].ActualReleasedBytes)
}
