package oomkiller

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/route"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func waitStopOrderIdle(t *testing.T, timer *adaptiveTimer) {
	t.Helper()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
}

// TestStopBeforeTUNOwnerClaimRevokesPermitWithoutExecuting is the r3 TUN stop-order regression.
// It parks the selected TUN action at the scheduler→owner seam (the same seam as the reviewer's
// barrier), starts Service.stopTimer, and only releases the owner entry after stop's revoke has
// landed. The old code let reclaimStopped be observed first, then released the parked action gave
// it a still-valid owner permit and one directive executed. Now the TUN permit is revoked inside
// the t.access boundary before the wait, so the owner refuses and sends zero directives.
func TestStopBeforeTUNOwnerClaimRevokesPermitWithoutExecuting(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			service.stopTimer()
		}
	})
	timer.freeOSMemory = func() {}
	clock := time.Unix(1800100000, 0)
	timer.now = func() time.Time { return clock }

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	waitStopOrderIdle(t, timer)
	initial := service.authority.Snapshot()
	require.True(t, initial.Valid)
	require.Equal(t, resourceguard.LevelNormal, initial.Level)
	committed, err := service.authority.Reserve(resourceguard.BudgetRequest{
		Category: resourceguard.BudgetCategoryGrowth, Amount: 1, Epoch: initial.Generation,
	})
	require.NoError(t, err)
	_, err = committed.Commit(1)
	require.NoError(t, err)

	control := newMemoryDirectorTUNTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)

	// Establish the normal Triggered episode (45 MiB), then advance the policy clock past the
	// release cooldown so the following sustained 46 MiB poll can select the TUN candidate.
	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	waitStopOrderIdle(t, timer)
	clock = clock.Add(31 * time.Second)

	entered := make(chan struct{})
	releaseOwner := make(chan struct{})
	realTrim := timer.memoryDirectorTUNTrimPermit
	var enterOnce sync.Once
	timer.memoryDirectorTUNTrimPermit = func(actionID uint64, permit adapter.TUNMemoryExecutionPermit) adapter.TUNMemoryTrimResult {
		enterOnce.Do(func() { close(entered) })
		<-releaseOwner
		return realTrim(actionID, permit)
	}
	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the selected TUN action never reached the owner-claim seam")
	}
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, decision.Action.Kind)
	require.Empty(t, control.trimDirectives(), "no TUN directive may precede the parked claim")

	// Record that the revocation happens inside the t.access boundary and before the wait.
	revoked := make(chan struct{})
	var revokeOnce sync.Once
	var revokeInside atomic.Bool
	realRevoke := timer.memoryDirectorTUNRevokePermit
	timer.memoryDirectorTUNRevokePermit = func() {
		acquired := timer.access.TryLock()
		if acquired {
			timer.access.Unlock()
		}
		revokeInside.Store(!acquired)
		realRevoke()
		revokeOnce.Do(func() { close(revoked) })
	}
	stopDone := make(chan struct{})
	go func() {
		service.stopTimer()
		close(stopDone)
	}()

	select {
	case <-revoked:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not revoke the TUN permit before waiting for the executor")
	}
	require.True(t, revokeInside.Load(), "the TUN revoke must be applied under the timer access boundary")
	require.True(t, service.authority.Stopped(), "stop must close new Authority authorization before waiting")
	require.False(t, service.authority.Snapshot().GenerationActive)
	select {
	case <-stopDone:
		t.Fatal("stop returned while the old TUN owner entry was still parked")
	default:
	}

	// Now let the old action enter the owner. Claim must lose to the revocation; no directive.
	close(releaseOwner)
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not finish after releasing the parked old owner entry")
	}
	stopped = true
	require.Empty(t, control.recordedDirectives(), "old TUN action must send zero directives after stop")
	require.Empty(t, control.trimDirectives())
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, decision.Action.ActionID, receipts[0].ActionID)
	require.False(t, receipts[0].Executed, "the revoked TUN action must record its real not-executed receipt")

	// Old committed budget tickets remain returnable after the old Authority stopped.
	receipt, releaseErr := committed.Release()
	require.NoError(t, releaseErr)
	require.Equal(t, int64(1), receipt.Returned)
	require.False(t, service.authority.Snapshot().GenerationActive)
}

// TestStopWaitsForClaimedTUNTrimAndRecordsRealReceipt is the other half of the stop boundary:
// the owner already CAS-claimed the permit and emitted one engine directive before stop starts.
// Stop must wait for the actual engine receipt, then record that real result (not turn it into a
// not-executed cancellation). Revoking after a successful claim is too late to cancel the action.
func TestStopWaitsForClaimedTUNTrimAndRecordsRealReceipt(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	timer.freeOSMemory = func() {}
	clock := time.Unix(1800200000, 0)
	timer.now = func() time.Time { return clock }

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	waitStopOrderIdle(t, timer)
	control := newMemoryDirectorTUNTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)

	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	waitStopOrderIdle(t, timer)
	clock = clock.Add(31 * time.Second)

	control.mu.Lock()
	control.autoComplete = false
	control.mu.Unlock()
	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()

	var directive tun.TUNMemoryDirective
	require.Eventually(t, func() bool {
		directives := control.trimDirectives()
		if len(directives) != 1 {
			return false
		}
		directive = directives[0]
		return true
	}, 5*time.Second, time.Millisecond, "the claimed TUN trim never emitted its one directive")
	require.NotZero(t, directive.TrimActionID)
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, decision.Action.Kind)

	stopDone := make(chan struct{})
	go func() {
		service.stopTimer()
		close(stopDone)
	}()
	require.Eventually(t, service.authority.Stopped, 3*time.Second, time.Millisecond,
		"stop did not close the Authority while the claimed TUN trim was still in flight")
	select {
	case <-stopDone:
		t.Fatal("stop returned before the claimed TUN owner produced its real terminal receipt")
	case <-time.After(100 * time.Millisecond):
	}

	// The owner already claimed the action; publish the real terminal receipt only now.
	control.mu.Lock()
	control.results[directive.TrimActionID] = tun.TUNMemoryTrimReceipt{
		ActionID: directive.TrimActionID, DirectiveVersion: directive.Version, Executed: true,
		Reason: "trimmed", ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()

	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not finish after the claimed TUN receipt became available")
	}
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Len(t, receipts, 1, "the claimed action's terminal result must be recorded")
	require.Equal(t, decision.Action.ActionID, receipts[0].ActionID)
	require.True(t, receipts[0].Executed)
	require.Equal(t, uint64(4096), receipts[0].ActualReleasedBytes)
	require.NotNil(t, receipts[0].TUNReceipt)
	require.True(t, receipts[0].TUNReceipt.Executed)
	require.Len(t, control.trimDirectives(), 1, "a claimed TUN trim must not be cancelled or duplicated by stop")
	require.True(t, service.authority.Stopped())
}

type stopFlowFixture struct {
	service *Service
	timer   *adaptiveTimer
	manager *route.ConnectionManager
	flowA   *m5ActiveFlow
	flowB   *m5ActiveFlow
	clock   time.Time
}

func newStopFlowFixture(t *testing.T) *stopFlowFixture {
	t.Helper()
	service, timer := newAuthorityPollService(t)
	timer.freeOSMemory = func() {}
	fixture := &stopFlowFixture{service: service, timer: timer, clock: time.Unix(1800300000, 0)}
	timer.now = func() time.Time { return fixture.clock }

	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	t.Cleanup(service.stopTimer)
	fixture.manager = manager
	timer.connections = manager
	timer.connectionActivity = manager.ConnectionActivitySequence
	timer.connectionActivityBusy = manager.ConnectionActivityBusy
	timer.memoryDirectorFlowObservations = manager.FlowObservations
	timer.memoryDirectorFlowSummary = manager.FlowReclaimSummary
	timer.memoryDirectorFlowPublishPermit = manager.PublishFlowRetirePermit
	timer.memoryDirectorFlowRevokePermit = manager.RevokeFlowRetirePermit
	timer.memoryDirectorFlowRetirePermit = manager.RetireFlowWithPermit
	timer.memoryDirectorFlowPermitGate = manager.FlowRetirePermitGate()

	fixture.flowA = newM5ActiveFlow(t, manager)
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		return len(observations) == 1 && observations[0].CopyOwners == 2
	}, 3*time.Second, time.Millisecond)
	fixture.flowB = newM5ActiveFlow(t, manager)
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if observation.CopyOwners != 2 {
				return false
			}
		}
		return true
	}, 3*time.Second, time.Millisecond)
	m5ActiveRoundTrip(t, fixture.flowA.app, fixture.flowA.peer, "stop-order-flow-a")
	m5ActiveRoundTrip(t, fixture.flowB.app, fixture.flowB.peer, "stop-order-flow-b")
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if !observation.Busy || observation.Reclaimable {
				return false
			}
		}
		return true
	}, 2*time.Second, time.Millisecond, "both real flows must be active before the pressure selection")

	// 45 triggers the ordinary crisis edge (no director action), then +31s at a sustained 46
	// makes the flow candidate eligible for the selected action.
	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	waitStopOrderIdle(t, timer)
	require.Equal(t, 2, manager.Count())
	require.Zero(t, len(timer.memoryDirectorReceipts))
	fixture.clock = fixture.clock.Add(31 * time.Second)
	return fixture
}

// TestStopBeforeFlowOwnerClaimRevokesGateWithoutRetiring proves the same stop boundary for the
// real route ConnectionManager: the selected active-flow action is parked at the owner entrance
// (before m.access). Stop revokes the shared FlowRetirePermitGate while it still holds t.access
// and before its wait; releasing the parked action afterwards must fail Claim, retire neither
// real flow, and still record a not-permitted receipt for the accepted request.
func TestStopBeforeFlowOwnerClaimRevokesGateWithoutRetiring(t *testing.T) {
	fixture := newStopFlowFixture(t)
	service, timer, manager := fixture.service, fixture.timer, fixture.manager

	entered := make(chan struct{})
	releaseClaim := make(chan struct{})
	var enterOnce sync.Once
	manager.SetFlowRetirePermitBeforeClaimTestHook(func() {
		enterOnce.Do(func() { close(entered) })
		<-releaseClaim
	})
	defer manager.SetFlowRetirePermitBeforeClaimTestHook(nil)
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseClaim) }) }
	defer release()

	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the selected active-flow action never reached the owner-claim entrance")
	}
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindRetireFlow, decision.Action.Kind)
	gate := manager.FlowRetirePermitGate()
	if permit, published := gate.Published(); !published {
		t.Fatalf("the selected flow action has no published permit: %+v", permit)
	}

	stopDone := make(chan struct{})
	go func() {
		service.stopTimer()
		close(stopDone)
	}()
	require.Eventually(t, func() bool {
		_, published := gate.Published()
		return !published && service.authority.Stopped()
	}, 5*time.Second, time.Millisecond, "stop did not revoke the flow gate and close the Authority before waiting")
	select {
	case <-stopDone:
		t.Fatal("stop returned while the old flow owner entrance was still parked")
	default:
	}

	// Let the old action enter the owner with its withdrawn permit. Claim must lose; no flow closes.
	release()
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not finish after releasing the parked old flow owner entrance")
	}
	require.Equal(t, 2, manager.Count(), "the revoked old active-flow action must not retire a real flow")
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, decision.Action.ActionID, receipts[0].ActionID)
	require.False(t, receipts[0].Executed)
	require.False(t, receipts[0].ObjectRetired)
	m5ActiveRoundTrip(t, fixture.flowA.app, fixture.flowA.peer, "stop-order-revoked-flow-a")
	m5ActiveRoundTrip(t, fixture.flowB.app, fixture.flowB.peer, "stop-order-revoked-flow-b")
}

// TestStopWaitsForClaimedFlowRetirementAndRecordsReceipt parks the claimed active-flow action
// after its owner-lock gate Claim (and before detach). Stop sees a granted/claimed permit and must
// wait for the real retirement result; the target closes, the survivor remains, and the actual
// receipt is recorded in the timer's receipt ledger after stop returns.
func TestStopWaitsForClaimedFlowRetirementAndRecordsReceipt(t *testing.T) {
	fixture := newStopFlowFixture(t)
	service, timer, manager := fixture.service, fixture.timer, fixture.manager

	claimed := make(chan struct{})
	releaseResult := make(chan struct{})
	var claimOnce sync.Once
	manager.SetFlowRetirePermitAcceptedTestHook(func() {
		claimOnce.Do(func() { close(claimed) })
		<-releaseResult
	})
	defer manager.SetFlowRetirePermitAcceptedTestHook(nil)
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseResult) }) }
	defer release()

	timer.sampleFunc = func() memorySample { return idleSample(46) }
	timer.poll()
	select {
	case <-claimed:
	case <-time.After(5 * time.Second):
		t.Fatal("the selected active-flow action never claimed its owner permit")
	}
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindRetireFlow, decision.Action.Kind)

	stopDone := make(chan struct{})
	go func() {
		service.stopTimer()
		close(stopDone)
	}()
	require.Eventually(t, service.authority.Stopped, 3*time.Second, time.Millisecond,
		"stop did not close the Authority while the claimed flow action was still in flight")
	select {
	case <-stopDone:
		t.Fatal("stop returned before the claimed flow owner produced its real retirement receipt")
	case <-time.After(100 * time.Millisecond):
	}

	release()
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not finish after the claimed flow retirement completed")
	}
	require.Equal(t, 1, manager.Count(), "the already-claimed active-flow action must finish despite stop")
	require.Len(t, manager.FlowObservations(), 1)
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, decision.Action.ActionID, receipts[0].ActionID)
	require.True(t, receipts[0].Executed)
	require.True(t, receipts[0].ObjectRetired)
	require.False(t, receipts[0].PagesReturnedKnown)
}
