package route

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

func publishCandidatePermit(manager *ConnectionManager, observation adapter.FlowObservation, version uint64, allowActive bool) adapter.FlowRetirePermit {
	permit := adapter.FlowRetirePermit{
		Instance:          41,
		PermissionVersion: version,
		Level:             uint8(resourceguard.LevelCritical),
		AuthorityVersion:  9,
		OwnerID:           observation.OwnerID,
		FlowID:            observation.ID,
		Generation:        observation.Generation,
		AllowActive:       allowActive,
	}
	manager.PublishFlowRetirePermit(permit)
	return permit
}

func candidateObservation(t *testing.T, manager *ConnectionManager, id uint64) adapter.FlowObservation {
	t.Helper()
	observation, ok := findCandidateFlow(manager.FlowObservations(), id)
	require.True(t, ok, "flow %d should still be tracked", id)
	return observation
}

// TestRetireFlowWithPermitClosesActiveTargetAndKeepsOther is the core M05 active-flow proof.
// Both flows are recently active (Busy=true; the idle grace is deliberately one hour), so the
// idle-only entry refuses. The explicit Critical permit naming only flow A is the authorization
// that detaches flow A, captures its two in-flight copy owners and lets the existing disposal
// worker close its sockets. Flow B keeps carrying data on the same real manager.
func TestRetireFlowWithPermitClosesActiveTargetAndKeepsOther(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = time.Hour
	flowA := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	aID := observations[0].ID
	flowB := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 2, 2)
	var bID uint64
	for _, observation := range observations {
		if observation.ID != aID {
			bID = observation.ID
		}
	}
	require.NotZero(t, bID)
	candidateRoundTrip(t, flowA.app, flowA.peer, "active-a-upload")
	candidateRoundTrip(t, flowA.peer, flowA.app, "active-a-download")
	candidateRoundTrip(t, flowB.app, flowB.peer, "active-b-upload")
	candidateRoundTrip(t, flowB.peer, flowB.app, "active-b-download")
	waitForCandidate(t, 2*time.Second, func() bool {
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
	}, "both flows must be in their active window before the authorized action")
	observations = manager.FlowObservations()
	a, found := findCandidateFlow(observations, aID)
	require.True(t, found)
	b, found := findCandidateFlow(observations, bID)
	require.True(t, found)
	require.True(t, a.Busy)
	require.False(t, a.Reclaimable)
	require.True(t, b.Busy)

	// The old idle-only entry point still refuses a busy flow; no permit means no authorization.
	idleOnly := manager.RetireFlow(a.ID, a.Generation)
	require.Equal(t, adapter.FlowRetireNotIdle, idleOnly.Status)
	noPermit := manager.RetireFlowWithPermit(a.ID, a.Generation, adapter.FlowRetirePermit{})
	require.Equal(t, adapter.FlowRetireNotPermitted, noPermit.Status)
	require.Equal(t, 2, manager.Count())

	// The same owner lock must verify the permit names THIS flow; a permit for A cannot close B.
	withoutActive := publishCandidatePermit(manager, a, 1, false)
	require.Equal(t, adapter.FlowRetireNotIdle, manager.RetireFlowWithPermit(a.ID, a.Generation, withoutActive).Status)
	require.Equal(t, adapter.FlowRetireNotPermitted, manager.RetireFlowWithPermit(b.ID, b.Generation, withoutActive).Status)
	require.Equal(t, 2, manager.Count())

	permit := publishCandidatePermit(manager, a, 2, true)
	before := manager.CopyDrainStats()
	receipt := manager.RetireFlowWithPermit(a.ID, a.Generation, permit)
	require.Equal(t, adapter.FlowRetireAccepted, receipt.Status)
	require.True(t, receipt.Accepted())
	require.NotNil(t, receipt.CopyOwners, "the accepted receipt must own the in-flight copy owner credential")
	require.Equal(t, 2, receipt.CopyOwners.Total(), "both directions were attached when the active flow was detached")
	require.NotNil(t, receipt.DisposalDone)
	require.Equal(t, 1, manager.Count(), "only the selected active flow leaves the tracked set")
	_, found = findCandidateFlow(manager.FlowObservations(), aID)
	require.False(t, found)
	remaining, found := findCandidateFlow(manager.FlowObservations(), bID)
	require.True(t, found)
	require.Equal(t, b.ID, remaining.ID)
	require.Equal(t, adapter.FlowRetireStale, manager.RetireFlowWithPermit(a.ID, a.Generation, permit).Status,
		"a completed authorized retire is idempotent stale")
	require.Equal(t, 1, manager.Count())

	// Flow B is still a real working flow while flow A is closing and after it has closed.
	candidateRoundTrip(t, flowB.app, flowB.peer, "flow-b-survives-targeted-active-close")
	candidateRoundTrip(t, flowB.peer, flowB.app, "flow-b-download-survives")

	waitForCandidate(t, 3*time.Second, func() bool {
		return receipt.CopyOwners.Remaining() == 0
	}, "the captured in-flight copy owners must be cancelled and return to zero")
	select {
	case <-receipt.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("the owner disposal did not finish")
	}
	require.Eventually(t, func() bool {
		stats := manager.CopyDrainStats()
		return stats.ActiveCopies == before.ActiveCopies-2 && stats.CompletedCopies >= before.CompletedCopies+2
	}, 2*time.Second, time.Millisecond, "the target's two copy goroutines must really return")
	require.Equal(t, 1, manager.Count())
}

// TestRetireFlowWithPermitRefusesStaleOldSnapshotAndRevokedPermission covers the negative
// controls for the authorized path: an old (ID, generation) never selects the newer flow that
// succeeded it, a revoked permit has no effect, and a stale permit for a retired target cannot
// remove a new connection.
func TestRetireFlowWithPermitRefusesStaleOldSnapshotAndRevokedPermission(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = time.Hour
	flowA := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	a := observations[0]
	flowB := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 2, 2)
	var b adapter.FlowObservation
	for _, observation := range observations {
		if observation.ID != a.ID {
			b = observation
		}
	}
	require.NotZero(t, b.ID)
	candidateRoundTrip(t, flowA.app, flowA.peer, "old-flow-a-traffic")
	candidateRoundTrip(t, flowB.app, flowB.peer, "flow-b-traffic")

	// A permit for A carries the wrong generation / flow: refused before any detach, even when
	// the current permit is otherwise published and Critical.
	permit := publishCandidatePermit(manager, a, 1, true)
	wrongTarget := permit
	wrongTarget.FlowID = b.ID
	wrongTarget.Generation = b.Generation
	manager.PublishFlowRetirePermit(wrongTarget) // replaces A's permit with a B-targeted one
	require.Equal(t, adapter.FlowRetireNotPermitted, manager.RetireFlowWithPermit(b.ID, b.Generation+1, wrongTarget).Status,
		"the called generation must equal both the permit and the live flow")
	require.Equal(t, adapter.FlowRetireNotPermitted, manager.RetireFlowWithPermit(a.ID, a.Generation, wrongTarget).Status)
	require.Equal(t, 2, manager.Count())
	// Restore an A permit at a higher version and actually retire A.
	permitA := publishCandidatePermit(manager, a, 2, true)
	first := manager.RetireFlowWithPermit(a.ID, a.Generation, permitA)
	require.True(t, first.Accepted())
	waitForCandidate(t, 3*time.Second, func() bool { return first.CopyOwners.Remaining() == 0 }, "A copy owners must drain")
	select {
	case <-first.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("A disposal did not finish")
	}
	require.Equal(t, 1, manager.Count())

	// A new flow at the SAME logical destination gets a fresh ID. Reusing the old receipt and a
	// newly published permit that still names the old target must return stale and leave it alone.
	flowC := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 2, 2)
	var c adapter.FlowObservation
	for _, observation := range observations {
		if observation.ID != b.ID {
			c = observation
		}
	}
	require.Greater(t, c.ID, a.ID)
	oldTargetPermit := publishCandidatePermit(manager, a, 3, true)
	stale := manager.RetireFlowWithPermit(a.ID, a.Generation, oldTargetPermit)
	require.Equal(t, adapter.FlowRetireStale, stale.Status,
		"an old (ID,generation) must never select the newer connection")
	require.Nil(t, stale.CopyOwners)
	require.Equal(t, 2, manager.Count())
	candidateRoundTrip(t, flowC.app, flowC.peer, "new-flow-c-is-not-the-old-flow")
	candidateRoundTrip(t, flowB.app, flowB.peer, "flow-b-remains-after-stale-permit")

	// Revocation before the owner-lock permit comparison refuses even a correctly targeted permit.
	manager.RevokeFlowRetirePermit()
	revoked := manager.RetireFlowWithPermit(b.ID, b.Generation, wrongTarget)
	require.Equal(t, adapter.FlowRetireNotPermitted, revoked.Status)
	require.Equal(t, 2, manager.Count())
	permitB := publishCandidatePermit(manager, b, 4, true)
	accepted := manager.RetireFlowWithPermit(b.ID, b.Generation, permitB)
	require.True(t, accepted.Accepted(), "a fresh permit after revocation can still retire the exact live flow")
	waitForCandidate(t, 3*time.Second, func() bool { return accepted.CopyOwners.Remaining() == 0 }, "B copy owners must drain")
	select {
	case <-accepted.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("B disposal did not finish")
	}
	require.Equal(t, 1, manager.Count())
}

func candidateCarrierPeer(t *testing.T, runtime *candidateCarrierRuntime) net.Conn {
	t.Helper()
	runtime.access.Lock()
	defer runtime.access.Unlock()
	require.NotEmpty(t, runtime.peers)
	return runtime.peers[len(runtime.peers)-1]
}

// TestActiveRetireOnSharedCarrierOnlyDropsTargetLease uses the real LazyOutbound as the shared
// carrier of two active route flows. The explicit Critical action closes only the target flow:
// the other flow still carries data and the carrier's OpenConns goes 2->1, not to zero. When the
// last flow exits, an outstanding hand-off lease still keeps the carrier non-idle until it is
// released; only then is the shared resource settled as idle.
func TestActiveRetireOnSharedCarrierOnlyDropsTargetLease(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = time.Hour
	logger := log.NewNOPFactory().Logger()
	var builds atomic.Int32
	var runtimeAccess sync.Mutex
	var runtimes []*candidateCarrierRuntime
	lazy := outbound.NewLazyOutbound[string](
		outbound.NewAdapter("candidate-carrier", "active-shared-carrier", []string{"tcp"}, nil),
		logger,
		context.Background(),
		"recipe",
		func(context.Context, string) (adapter.Outbound, error) {
			builds.Add(1)
			runtime := &candidateCarrierRuntime{Adapter: outbound.NewAdapter("candidate-carrier", "active-shared-carrier", []string{"tcp"}, nil)}
			runtimeAccess.Lock()
			runtimes = append(runtimes, runtime)
			runtimeAccess.Unlock()
			return runtime, nil
		},
	)
	t.Cleanup(func() { _ = lazy.Close() })

	connA, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("active-carrier.example", 443))
	require.NoError(t, err)
	runtimeAccess.Lock()
	runtime := runtimes[0]
	runtimeAccess.Unlock()
	flowA := newCandidateFlowOn(t, manager, manager.TrackConn(connA), candidateCarrierPeer(t, runtime))
	observations := awaitCandidateCopies(t, manager, 1, 2)
	aID := observations[0].ID
	connB, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("active-carrier.example", 443))
	require.NoError(t, err)
	flowB := newCandidateFlowOn(t, manager, manager.TrackConn(connB), candidateCarrierPeer(t, runtime))
	observations = awaitCandidateCopies(t, manager, 2, 2)
	var bID uint64
	for _, observation := range observations {
		if observation.ID != aID {
			bID = observation.ID
		}
	}
	require.NotZero(t, bID)
	candidateRoundTrip(t, flowA.app, flowA.peer, "active-carrier-a")
	candidateRoundTrip(t, flowB.app, flowB.peer, "active-carrier-b")
	observations = manager.FlowObservations()
	a, found := findCandidateFlow(observations, aID)
	require.True(t, found)
	b, found := findCandidateFlow(observations, bID)
	require.True(t, found)
	require.True(t, a.Busy)
	require.True(t, b.Busy)
	require.True(t, a.Carrier.Valid())
	require.Equal(t, a.Carrier, b.Carrier)
	carrier := lazy.CarrierObservations()
	require.Len(t, carrier, 1)
	require.Equal(t, a.Carrier, carrier[0].Reference)
	require.Equal(t, 2, carrier[0].OpenConns)
	require.False(t, carrier[0].Idle)

	permitA := publishCandidatePermit(manager, a, 1, true)
	receiptA := manager.RetireFlowWithPermit(a.ID, a.Generation, permitA)
	require.True(t, receiptA.Accepted())
	waitForCandidate(t, 3*time.Second, func() bool { return receiptA.CopyOwners.Remaining() == 0 }, "carrier target copies must drain")
	select {
	case <-receiptA.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("carrier target disposal did not finish")
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		carrier := lazy.CarrierObservations()
		return len(carrier) == 1 && carrier[0].OpenConns == 1
	}, "closing one flow must only drop its own connection from the carrier")
	carrierAfterOne := lazy.CarrierObservations()[0]
	require.Equal(t, 1, carrierAfterOne.OpenConns)
	require.False(t, carrierAfterOne.Idle, "one active sibling flow must keep the carrier shared and non-idle")
	require.Equal(t, 1, manager.Count())
	require.Equal(t, int32(1), builds.Load())

	// The other active flow still uses the same carrier after the target was forced out.
	candidateRoundTrip(t, flowB.app, flowB.peer, "sibling-flow-still-uses-shared-carrier")

	leaseRelease, ok := lazy.AcquireExpansionLease()
	require.True(t, ok)
	carrierWithLease := lazy.CarrierObservations()[0]
	require.Equal(t, 1, carrierWithLease.Leased)
	require.Equal(t, 1, carrierWithLease.OpenConns)
	require.False(t, carrierWithLease.Idle)

	permitB := publishCandidatePermit(manager, b, 2, true)
	receiptB := manager.RetireFlowWithPermit(b.ID, b.Generation, permitB)
	require.True(t, receiptB.Accepted())
	waitForCandidate(t, 3*time.Second, func() bool { return receiptB.CopyOwners.Remaining() == 0 }, "sibling copies must drain")
	select {
	case <-receiptB.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("sibling disposal did not finish")
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		carrier := lazy.CarrierObservations()
		return len(carrier) == 1 && carrier[0].OpenConns == 0
	}, "the last flow's own lease must return")
	carrierStillLeased := lazy.CarrierObservations()[0]
	require.Equal(t, 0, carrierStillLeased.OpenConns)
	require.Equal(t, 1, carrierStillLeased.Leased)
	require.False(t, carrierStillLeased.Idle, "the final hand-off lease keeps the shared resource unsettled")
	require.Zero(t, manager.Count())
	require.Equal(t, int32(1), builds.Load(), "targeted active disposal must not build or reset the carrier")

	leaseRelease()
	waitForCandidate(t, 2*time.Second, func() bool {
		carrier := lazy.CarrierObservations()
		return len(carrier) == 1 && carrier[0].Idle
	}, "the last lease exit must finally settle the carrier as idle")
	settled := lazy.CarrierObservations()[0]
	require.Equal(t, 0, settled.OpenConns)
	require.Equal(t, 0, settled.Leased)
	require.True(t, settled.Idle)
	require.True(t, settled.Expanded)
	require.Equal(t, a.Carrier, settled.Reference)
	require.Equal(t, int32(1), builds.Load())
}

// TestFlowReclaimSummaryBoundsPendingAdmissionsAndRevokesPendingDial makes the in-flight
// contract observable: dialer admission tickets are bounded by the manager's disposal budget,
// a blocked ticket wait can be cancelled, and a pending NewConnection dial is revoked and
// returns its pending count through the existing dialSetupGate advance without creating a flow.
func TestFlowReclaimSummaryBoundsPendingAdmissionsAndRevokesPendingDial(t *testing.T) {
	manager := newCandidateManager(t)
	summary := manager.FlowReclaimSummary()
	limit := summary.AdmissionLimit
	require.Positive(t, limit, "the manager must publish the admission ledger bound")
	require.Zero(t, summary.PendingAdmissions)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tickets := make([]adapter.ConnectionTicket, 0, limit)
	for range limit {
		ticket, err := manager.AcquireConnection(ctx)
		require.NoError(t, err)
		tickets = append(tickets, ticket)
	}
	require.Equal(t, limit, manager.FlowReclaimSummary().PendingAdmissions,
		"every acquired ticket is an in-flight admitted dial")
	blocked, cancelBlocked := context.WithTimeout(context.Background(), 30*time.Millisecond)
	_, err := manager.AcquireConnection(blocked)
	cancelBlocked()
	require.Error(t, err, "the next admission must wait at the published limit")
	require.Equal(t, limit, manager.FlowReclaimSummary().PendingAdmissions)

	tickets[0].Release()
	tickets = tickets[1:]
	require.Equal(t, limit-1, manager.FlowReclaimSummary().PendingAdmissions,
		"release must return exactly one admission slot")
	replacement, err := manager.AcquireConnection(ctx)
	require.NoError(t, err)
	tickets = append(tickets, replacement)
	require.Equal(t, limit, manager.FlowReclaimSummary().PendingAdmissions)
	for _, ticket := range tickets {
		ticket.Release()
	}
	require.Zero(t, manager.FlowReclaimSummary().PendingAdmissions,
		"every ticket must settle exactly once")

	remote, peer := net.Pipe()
	t.Cleanup(func() { _ = peer.Close() })
	app, inbound := net.Pipe()
	t.Cleanup(func() { _ = app.Close(); _ = inbound.Close() })
	dialer := &blockingCandidateDialer{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		remote:  remote,
		tracker: manager,
	}
	setupDone := make(chan struct{})
	go func() {
		defer close(setupDone)
		manager.NewConnection(context.Background(), dialer, inbound, adapter.InboundContext{
			Destination: M.ParseSocksaddrHostPort("pending-revoke.example", 443),
		}, nil)
	}()
	select {
	case <-dialer.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the pending dial did not start")
	}
	require.Equal(t, 1, manager.FlowReclaimSummary().PendingFlows)
	require.Empty(t, manager.FlowObservations(), "a pending dial has no tracked flow to select")
	require.Zero(t, manager.Count())

	manager.CloseAll() // existing dialSetupGate.advance: revokes the in-flight setup generation
	select {
	case <-setupDone:
	case <-time.After(3 * time.Second):
		t.Fatal("revoking the pending dial did not cause NewConnection to return")
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		return manager.FlowReclaimSummary().PendingFlows == 0
	}, "the revoked pending dial must return its pending count")
	require.Zero(t, manager.Count(), "a revoked pending dial must not install a tracked flow")

	fresh := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	require.NotZero(t, observations[0].ID)
	candidateRoundTrip(t, fresh.app, fresh.peer, "new-flow-after-pending-revoke")
}

// TestFlowRetirePermitGateClaimFirstThenRevokeCompletes pins the owner-side half of the explicit
// synchronization boundary: once FlowRetirePermitGate.Claim wins, the action is committed. A
// revoke carried out while the owner is parked after its successful claim cannot cancel it; the
// normal Accepted receipt is returned after the real detach/close.
func TestFlowRetirePermitGateClaimFirstThenRevokeCompletes(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = time.Hour
	flow := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	observation := observations[0]
	candidateRoundTrip(t, flow.app, flow.peer, "claim-first-active-traffic")
	observation = candidateObservation(t, manager, observation.ID)
	require.True(t, observation.Busy)
	permit := publishCandidatePermit(manager, observation, 7, true)

	entered := make(chan struct{})
	release := make(chan struct{})
	manager.SetFlowRetirePermitAcceptedTestHook(func() {
		close(entered)
		<-release
	})
	defer manager.SetFlowRetirePermitAcceptedTestHook(nil)
	results := make(chan adapter.FlowRetireReceipt, 1)
	go func() {
		results <- manager.RetireFlowWithPermit(observation.ID, observation.Generation, permit)
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("the owner did not reach the accepted-claim hook")
	}
	if _, published := manager.FlowRetirePermitGate().Published(); published {
		t.Fatal("a successful claim must consume the shared permit before the owner side effect")
	}
	// Revocation after the claim is allowed to happen, but the claimed action must complete.
	manager.RevokeFlowRetirePermit()
	if _, published := manager.FlowRetirePermitGate().Published(); published {
		t.Fatal("revoking after a claim must not recreate a permit")
	}
	close(release)
	var receipt adapter.FlowRetireReceipt
	select {
	case receipt = <-results:
	case <-time.After(3 * time.Second):
		t.Fatal("the claimed active-flow retirement did not return")
	}
	require.True(t, receipt.Accepted(), "the action claimed first must complete with its actual receipt")
	require.NotNil(t, receipt.CopyOwners)
	waitForCandidate(t, 3*time.Second, func() bool { return receipt.CopyOwners.Remaining() == 0 }, "claimed action copies must drain")
	select {
	case <-receipt.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("claimed action disposal did not finish")
	}
	require.Zero(t, manager.Count(), "the claimed flow must really be retired")
	require.Equal(t, adapter.FlowRetireStale, manager.RetireFlowWithPermit(observation.ID, observation.Generation, permit).Status,
		"the retired flow is gone, so the same permit receipt is an idempotent stale answer")
}

// TestFlowRetirePermitGateRejectsRevokedDelayedAndConcurrentClaims covers the remaining atomic
// boundary cases: a revoke that wins first makes the old active-flow action NotPermitted with
// zero change; a delayed older/equal Publish after the revoke tombstones is ignored; only one of
// many concurrent Claim callers can consume a grant; a newer grant reopens the path for the
// exact live flow.
func TestFlowRetirePermitGateRejectsRevokedDelayedAndConcurrentClaims(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = time.Hour
	flow := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	observation := observations[0]
	candidateRoundTrip(t, flow.app, flow.peer, "gate-revocation-active-traffic")
	observation = candidateObservation(t, manager, observation.ID)
	require.True(t, observation.Busy)
	gate := manager.FlowRetirePermitGate()

	oldPermit := publishCandidatePermit(manager, observation, 20, true)
	gate.Revoke()
	require.Equal(t, adapter.FlowRetireNotPermitted, manager.RetireFlowWithPermit(observation.ID, observation.Generation, oldPermit).Status,
		"revocation that wins the boundary must leave the active flow untouched")
	require.Equal(t, 1, manager.Count())
	// A delayed older/equal publication after the revoke tombstone must not restore the grant.
	gate.Publish(oldPermit)
	if _, published := gate.Published(); published {
		t.Fatal("a delayed publication must not resurrect a revoked permission")
	}
	require.Equal(t, adapter.FlowRetireNotPermitted, manager.RetireFlowWithPermit(observation.ID, observation.Generation, oldPermit).Status)
	require.Equal(t, 1, manager.Count())
	candidateRoundTrip(t, flow.app, flow.peer, "flow-still-alive-after-winning-revoke")

	newPermit := publishCandidatePermit(manager, observation, 21, true)
	published, ok := gate.Published()
	require.True(t, ok)
	require.Equal(t, newPermit, published)
	// A delayed older publication cannot replace the newer grant either.
	gate.Publish(oldPermit)
	published, ok = gate.Published()
	require.True(t, ok)
	require.Equal(t, newPermit, published)
	require.False(t, gate.Claim(oldPermit), "the superseded old permit must not claim the newer grant")

	const claimers = 16
	start := make(chan struct{})
	claims := make(chan bool, claimers)
	var group sync.WaitGroup
	for range claimers {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			claims <- gate.Claim(newPermit)
		}()
	}
	close(start)
	group.Wait()
	close(claims)
	won := 0
	for claimed := range claims {
		if claimed {
			won++
		}
	}
	require.Equal(t, 1, won, "exactly one concurrent Claim may consume the shared permit")
	require.Equal(t, adapter.FlowRetireNotPermitted, manager.RetireFlowWithPermit(observation.ID, observation.Generation, newPermit).Status,
		"a permit already consumed by a concurrent claim cannot also retire the flow")
	require.Equal(t, 1, manager.Count())
	require.True(t, observation.Busy)

	// A strictly newer grant after the consumed/revoked tombstone is accepted for the exact flow.
	freshPermit := publishCandidatePermit(manager, observation, 22, true)
	receipt := manager.RetireFlowWithPermit(observation.ID, observation.Generation, freshPermit)
	require.True(t, receipt.Accepted())
	require.NotNil(t, receipt.CopyOwners)
	waitForCandidate(t, 3*time.Second, func() bool { return receipt.CopyOwners.Remaining() == 0 }, "freshly granted active flow copies must drain")
	select {
	case <-receipt.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("freshly granted active flow disposal did not finish")
	}
	require.Zero(t, manager.Count())
}
