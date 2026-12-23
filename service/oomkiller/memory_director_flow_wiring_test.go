package oomkiller

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route"
	M "github.com/sagernet/sing/common/metadata"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// m5ActiveDialer is the smallest real route flow driver: it hands NewConnection one
// manager.TrackConn result, exactly as common/dialer's admission track does in production.
type m5ActiveDialer struct {
	pending chan net.Conn
}

func (d *m5ActiveDialer) DialContext(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
	select {
	case conn := <-d.pending:
		return conn, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (d *m5ActiveDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

type m5ActiveFlow struct {
	app      net.Conn
	inbound  net.Conn
	peer     net.Conn
	closeOne sync.Once
}

func (f *m5ActiveFlow) close() {
	f.closeOne.Do(func() {
		_ = f.app.Close()
		_ = f.inbound.Close()
		_ = f.peer.Close()
	})
}

func newM5ActiveFlow(t *testing.T, manager *route.ConnectionManager) *m5ActiveFlow {
	t.Helper()
	app, inbound := net.Pipe()
	remote, peer := net.Pipe()
	tracked := manager.TrackConn(remote)
	dialer := &m5ActiveDialer{pending: make(chan net.Conn, 1)}
	dialer.pending <- tracked
	flow := &m5ActiveFlow{app: app, inbound: inbound, peer: peer}
	manager.NewConnection(context.Background(), dialer, inbound, adapter.InboundContext{
		Destination: M.ParseSocksaddrHostPort("m5-director.example", 443),
	}, nil)
	t.Cleanup(flow.close)
	return flow
}

func m5ActiveRoundTrip(t *testing.T, writer net.Conn, reader net.Conn, payload string) {
	t.Helper()
	errCh := make(chan error, 1)
	go func() {
		_, err := writer.Write([]byte(payload))
		errCh <- err
	}()
	require.NoError(t, reader.SetReadDeadline(time.Now().Add(3*time.Second)))
	buffer := make([]byte, len(payload))
	_, err := reader.Read(buffer)
	require.NoError(t, err)
	require.Equal(t, payload, string(buffer))
	require.NoError(t, <-errCh)
	require.NoError(t, reader.SetReadDeadline(time.Time{}))
}

// TestMemoryDirectorSelectsActiveFlowAtCriticalWithExplicitPermit is a host-level dynamic proof
// of the M15 M05 requirement. The footprint samples and clock are controlled, but the route
// ConnectionManager, both TCP flows, their copy goroutines, the MemoryDirector planner, the
// single reclaim queue/executor and the owner-lock permit check are real.
//
// Sequence:
//   - two active flows are running (recent transfer; idle grace 20s, both Busy=true);
//   - 45 MiB is the existing crisis edge (no director action, flows survive because this fixture
//     has no network reset);
//   - +31s at 46 MiB is sustained Triggered: the real director selects exactly one RetireFlow
//     candidate, queues a reclaimDirector request through the ordinary executor, the scheduler
//     publishes a Critical FlowRetirePermit naming that (owner, ID, generation), and the owner
//     closes only that flow under its lock;
//   - the other active flow is still tracked and passes a real round trip. The next poll applies
//     the owner receipt (release-pages pending settlement) and revokes the now-unused permit;
//   - a stale permit can no longer close the survivor.
func TestMemoryDirectorSelectsActiveFlowAtCriticalWithExplicitPermit(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	// Production startTimer wires these same five capabilities; the fixture installs the real
	// route manager in place of the zero-idle count stub.
	timer.connections = manager
	timer.connectionActivity = manager.ConnectionActivitySequence
	timer.connectionActivityBusy = manager.ConnectionActivityBusy
	timer.memoryDirectorFlowObservations = manager.FlowObservations
	timer.memoryDirectorFlowSummary = manager.FlowReclaimSummary
	timer.memoryDirectorFlowPublishPermit = manager.PublishFlowRetirePermit
	timer.memoryDirectorFlowRevokePermit = manager.RevokeFlowRetirePermit
	timer.memoryDirectorFlowRetirePermit = manager.RetireFlowWithPermit
	timer.memoryDirectorFlowPermitGate = manager.FlowRetirePermitGate()
	timer.memoryDirectorBudgetVersion = 7

	flowA := newM5ActiveFlow(t, manager)
	var aID uint64
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 1 || observations[0].CopyOwners != 2 {
			return false
		}
		aID = observations[0].ID
		return aID != 0
	}, 3*time.Second, time.Millisecond)
	flowB := newM5ActiveFlow(t, manager)
	var bID uint64
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if observation.ID != aID {
				bID = observation.ID
			}
			if observation.CopyOwners != 2 {
				return false
			}
		}
		return bID != 0
	}, 3*time.Second, time.Millisecond)
	m5ActiveRoundTrip(t, flowA.app, flowA.peer, "director-active-a")
	m5ActiveRoundTrip(t, flowB.app, flowB.peer, "director-active-b")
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
	}, 2*time.Second, time.Millisecond, "both flows must be active before the pressure selection")

	// ---- 45 MiB: existing crisis edge; no director action and no flow closed ----------------
	host.setUsage(45)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, 2, manager.Count(), "the existing crisis edge must not bypass the flow path")
	require.Zero(t, len(timer.memoryDirectorReceipts))

	// The poll below only queues the director request and wakes the single executor; it does
	// not wait for the owner call. Park the worker at the existing pre-effect hook (after the
	// scheduler recorded "started", before its final pending/state re-check and before the
	// owner's RetireFlowWithPermit) so the target observation asserted below is the state at
	// decision time. Without this barrier the worker can retire/remove the target between
	// poll() returning and manager.FlowObservations() being read, which is a test race rather
	// than a scheduler contract failure (the flow really was present and Busy at selection).
	flowEffectReached := make(chan struct{})
	flowEffectRelease := make(chan struct{})
	var flowEffectReachedOnce sync.Once
	var flowEffectReleaseOnce sync.Once
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		flowEffectReachedOnce.Do(func() { close(flowEffectReached) })
		<-flowEffectRelease
	}
	timer.access.Unlock()
	releaseFlowEffect := func() {
		flowEffectReleaseOnce.Do(func() { close(flowEffectRelease) })
	}
	defer releaseFlowEffect()

	// ---- +31s at 46 MiB: sustained Triggered; director selects one active flow --------------
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	select {
	case <-flowEffectReached:
	case <-time.After(5 * time.Second):
		t.Fatal("the selected flow retirement never reached its pre-effect hook")
	}
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindRetireFlow, decision.Action.Kind)
	require.Equal(t, memoryDirectorFlowOwner, decision.Action.Owner)
	ownerID, targetID, targetGeneration, parsed := memoryDirectorParseFlowCandidateID(decision.Action.CandidateID)
	require.True(t, parsed)
	require.NotZero(t, ownerID)
	require.NotZero(t, targetID)
	require.True(t, targetID == aID || targetID == bID, "the candidate must be one of the two real flows")
	observations := manager.FlowObservations()
	targetBefore, ok := findM5ActiveFlow(observations, targetID)
	require.True(t, ok)
	require.Equal(t, targetGeneration, targetBefore.Generation)
	require.True(t, targetBefore.Busy)
	require.NotZero(t, targetBefore.OwnerID)
	require.Equal(t, targetBefore.OwnerID, ownerID)

	// The decision-time state is established; now let the parked worker run the owner call.
	releaseFlowEffect()
	require.Eventually(t, func() bool {
		return manager.Count() == 1 && timer.executorIdle()
	}, 5*time.Second, time.Millisecond,
		"the director's single reclaim executor must actually close the selected active flow")
	observations = manager.FlowObservations()
	require.Len(t, observations, 1)
	survivorID := observations[0].ID
	require.NotEqual(t, targetID, survivorID)
	require.True(t, survivorID == aID || survivorID == bID)

	timer.access.Lock()
	permit := timer.memoryDirectorFlowPermit
	permitValid := timer.memoryDirectorFlowPermitValid
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.True(t, permitValid, "the scheduler must publish an explicit permit before the owner call")
	require.Equal(t, targetID, permit.FlowID)
	require.Equal(t, targetGeneration, permit.Generation)
	require.Equal(t, ownerID, permit.OwnerID)
	require.True(t, permit.AllowActive, "the active-flow disposition must be explicitly authorized")
	require.Equal(t, uint8(2), permit.Level, "active flow retirement requires Critical")
	require.NotZero(t, permit.PermissionVersion)
	require.Len(t, receipts, 1)
	require.Equal(t, decision.Action.ActionID, receipts[0].ActionID)
	require.True(t, receipts[0].Executed)
	require.True(t, receipts[0].ObjectRetired)
	require.False(t, receipts[0].PagesReturnedKnown)
	require.Zero(t, receipts[0].ActualReleasedBytes, "a flow exit is not credited as measured released bytes")

	// The survivor is the other real flow and still carries bytes after the forced target exit.
	if survivorID == aID {
		m5ActiveRoundTrip(t, flowA.app, flowA.peer, "survivor-a-works-after-target-retire")
	} else {
		m5ActiveRoundTrip(t, flowB.app, flowB.peer, "survivor-b-works-after-target-retire")
	}

	// Next poll consumes the owner receipt and turns the flow permit off. Both possible
	// outcomes are a bounded settlement window (release-pending if copy owners still return,
	// otherwise pages-pending because the retired flow's pages are unmeasured).
	host.poll()
	timer.access.Lock()
	afterReceipt := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.True(t, afterReceipt.ReceiptApplied, afterReceipt.Reason)
	require.Contains(t, []MemoryDirectorOutcome{MemoryDirectorOutcomeReleaseWait, MemoryDirectorOutcomePagesPending}, afterReceipt.Outcome)
	require.NotEqual(t, MemoryDirectorDecisionAction, afterReceipt.Kind)
	require.Equal(t, 1, manager.Count(), "the surviving active flow must not be selected in the settlement poll")
	stale := manager.RetireFlowWithPermit(targetID, targetGeneration, permit)
	require.NotEqual(t, adapter.FlowRetireAccepted, stale.Status,
		"the consumed/revoked permit must not authorize another close after its receipt")
	require.Contains(t, []adapter.FlowRetireStatus{adapter.FlowRetireStale, adapter.FlowRetireNotPermitted}, stale.Status)
	require.Equal(t, 1, manager.Count())
}

func findM5ActiveFlow(observations []adapter.FlowObservation, id uint64) (adapter.FlowObservation, bool) {
	for _, observation := range observations {
		if observation.ID == id {
			return observation, true
		}
	}
	return adapter.FlowObservation{}, false
}

// TestServiceStartTimerWiresFlowReclaimerAndPermit is the production-wiring half: the real
// Service.startTimer must install the connection manager's FlowReclaimer+FlowPermitReclaimer
// snapshot/permit callbacks on the NetworkExtension adaptive timer (the same place DNS is wired).
func TestServiceStartTimerWiresFlowReclaimerAndPermit(t *testing.T) {
	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	ctx := singservice.ContextWithRegistry(context.Background(), singservice.NewRegistry())
	ctx = singservice.ContextWith[adapter.ConnectionManager](ctx, manager)
	created, err := newServiceWithMode(ctx, log.NewNOPFactory().Logger(), "m5-flow-service", option.OOMKillerServiceOptions{}, 0, policyModeNetworkExtension)
	require.NoError(t, err)
	service, ok := created.(*Service)
	require.True(t, ok)
	service.timerConfig.minInterval = time.Hour
	service.timerConfig.maxInterval = 2 * time.Hour
	require.NoError(t, service.startTimer())
	t.Cleanup(service.stopTimer)
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	require.NotNil(t, timer.memoryDirectorFlowObservations)
	require.NotNil(t, timer.memoryDirectorFlowSummary)
	require.NotNil(t, timer.memoryDirectorFlowPublishPermit)
	require.NotNil(t, timer.memoryDirectorFlowRevokePermit)
	require.NotNil(t, timer.memoryDirectorFlowRetirePermit)
	require.NotNil(t, timer.memoryDirectorFlowPermitGate)
}

// TestMemoryDirectorFlowPermitRevocationIsSynchronizedBeforeParkedOwner covers the delayed-
// publication window the M15 review found for DNS, on the flow path. The old active-flow action
// is parked inside the executor after its preliminary checks and before the owner call. A later
// poll drops pressure below Critical; the director cancels the pending flow action and the
// shared FlowRetirePermitGate is revoked SYNCHRONOUSLY before that poll returns (not by a
// post-unlock owner callback). A delayed old Publish/authorized attempt after that revocation is
// rejected, the parked executor's final re-check sees no pending action, and neither real flow is
// closed. This test fails against the earlier callback-after-unlock flow wiring.
func TestMemoryDirectorFlowPermitRevocationIsSynchronizedBeforeParkedOwner(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	timer.connections = manager
	timer.connectionActivity = manager.ConnectionActivitySequence
	timer.connectionActivityBusy = manager.ConnectionActivityBusy
	timer.memoryDirectorFlowObservations = manager.FlowObservations
	timer.memoryDirectorFlowSummary = manager.FlowReclaimSummary
	timer.memoryDirectorFlowPublishPermit = manager.PublishFlowRetirePermit
	timer.memoryDirectorFlowRevokePermit = manager.RevokeFlowRetirePermit
	timer.memoryDirectorFlowRetirePermit = manager.RetireFlowWithPermit
	timer.memoryDirectorFlowPermitGate = manager.FlowRetirePermitGate()
	timer.memoryDirectorBudgetVersion = 7

	flowA := newM5ActiveFlow(t, manager)
	var aID uint64
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 1 || observations[0].CopyOwners != 2 {
			return false
		}
		aID = observations[0].ID
		return aID != 0
	}, 3*time.Second, time.Millisecond)
	flowB := newM5ActiveFlow(t, manager)
	var bID uint64
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if observation.ID != aID {
				bID = observation.ID
			}
			if observation.CopyOwners != 2 {
				return false
			}
		}
		return bID != 0
	}, 3*time.Second, time.Millisecond)
	m5ActiveRoundTrip(t, flowA.app, flowA.peer, "parked-revocation-a")
	m5ActiveRoundTrip(t, flowB.app, flowB.peer, "parked-revocation-b")
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if !observation.Busy {
				return false
			}
		}
		return true
	}, 2*time.Second, time.Millisecond)

	entered := make(chan struct{})
	claimRelease := make(chan struct{})
	var enterOnce sync.Once
	manager.SetFlowRetirePermitBeforeClaimTestHook(func() {
		enterOnce.Do(func() { close(entered) })
		<-claimRelease
	})
	defer manager.SetFlowRetirePermitBeforeClaimTestHook(nil)
	var releaseClaimOnce sync.Once
	releaseClaim := func() { releaseClaimOnce.Do(func() { close(claimRelease) }) }
	defer releaseClaim()

	// 45 MiB crisis edge, then +31s at 46 MiB selects one active flow for the director.
	host.setUsage(45)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the executor never parked the old active-flow action at the owner entrance")
	}
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	oldPermit := timer.memoryDirectorFlowPermit
	oldPermitValid := timer.memoryDirectorFlowPermitValid
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Equal(t, MemoryDirectorKindRetireFlow, decision.Action.Kind)
	require.True(t, oldPermitValid)
	_, targetID, targetGeneration, parsed := memoryDirectorParseFlowCandidateID(decision.Action.CandidateID)
	require.True(t, parsed)
	require.NotZero(t, targetID)
	require.Equal(t, targetID, oldPermit.FlowID)
	require.Equal(t, targetGeneration, oldPermit.Generation)
	require.True(t, oldPermit.AllowActive)
	require.Equal(t, uint8(2), oldPermit.Level)

	// Park the cancellation poll at the OLD post-unlock publication point. The owner action is
	// already parked at its entrance. While the poll is held here, t.access is unlocked and the
	// legacy callback has not run yet; only a synchronously updated shared gate can already
	// revoke the old grant. The pre-fix delayed-publication wiring still shows the old grant.
	pollAfterUnlock := make(chan struct{})
	pollRelease := make(chan struct{})
	var pollEnterOnce sync.Once
	timer.access.Lock()
	timer.memoryDirectorAfterUnlockBeforeFlowPermitHook = func() {
		pollEnterOnce.Do(func() { close(pollAfterUnlock) })
		<-pollRelease
	}
	timer.access.Unlock()
	defer func() {
		timer.access.Lock()
		timer.memoryDirectorAfterUnlockBeforeFlowPermitHook = nil
		timer.access.Unlock()
	}()
	var releasePollOnce sync.Once
	releasePoll := func() { releasePollOnce.Do(func() { close(pollRelease) }) }
	defer releasePoll()

	host.setUsage(20)
	pollDone := make(chan struct{})
	go func() {
		defer close(pollDone)
		host.poll()
	}()
	select {
	case <-pollAfterUnlock:
	case <-time.After(5 * time.Second):
		t.Fatal("the revocation poll did not reach the post-unlock hook")
	}
	if publishedPermit, published := manager.FlowRetirePermitGate().Published(); published {
		t.Fatalf("the flow permit gate still publishes %+v after the scheduler revoked it", publishedPermit)
	}
	// Even a delayed old Publish cannot restore the withdrawn version.
	manager.PublishFlowRetirePermit(oldPermit)
	if publishedPermit, published := manager.FlowRetirePermitGate().Published(); published {
		t.Fatalf("a delayed old publish restored the revoked flow grant: %+v", publishedPermit)
	}

	// Release the old owner action while the poll is still parked: its owner-lock Claim must lose
	// to the already-applied revocation and must not detach/close the target flow.
	releaseClaim()
	require.Eventually(t, func() bool { return timer.executorIdle() }, 3*time.Second, time.Millisecond,
		"the parked old action must finish as not permitted")
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, decision.Action.ActionID, receipts[0].ActionID)
	require.False(t, receipts[0].Executed, "the old active-flow action lost the claim and must not be credited")
	require.False(t, receipts[0].ObjectRetired)
	require.Equal(t, 2, manager.Count(), "the revoked old active-flow action must not close its target")
	require.Never(t, func() bool { return manager.Count() != 2 }, 150*time.Millisecond, 5*time.Millisecond,
		"no late close may happen while the scheduler is parked after unlock")
	releasePoll()
	select {
	case <-pollDone:
	case <-time.After(3 * time.Second):
		t.Fatal("the revocation poll did not finish after its hook was released")
	}
	require.Len(t, manager.FlowObservations(), 2)
	m5ActiveRoundTrip(t, flowA.app, flowA.peer, "both-flows-survive-revoked-active-action-a")
	m5ActiveRoundTrip(t, flowB.app, flowB.peer, "both-flows-survive-revoked-active-action-b")
	direct := manager.RetireFlowWithPermit(targetID, targetGeneration, oldPermit)
	require.Equal(t, adapter.FlowRetireNotPermitted, direct.Status,
		"the revoked old active-flow action must not be able to claim and close its target")
	require.Equal(t, 2, manager.Count(), "no flow may be closed after the revocation")
}
