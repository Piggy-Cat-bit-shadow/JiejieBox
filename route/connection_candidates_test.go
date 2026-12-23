package route

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// flowCandidateDialer hands the manager one prepared connection. In production the dialer has
// already tracked the outbound socket (common/dialer.DefaultDialer); these tests hand it a
// manager.TrackConn result to reproduce exactly that ownership.
type flowCandidateDialer struct {
	pending chan net.Conn
}

func (d *flowCandidateDialer) DialContext(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
	select {
	case conn := <-d.pending:
		return conn, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (d *flowCandidateDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

type blockingCandidateDialer struct {
	entered chan struct{}
	release chan struct{}
	remote  net.Conn
	tracker *ConnectionManager
	once    sync.Once
}

func (d *blockingCandidateDialer) DialContext(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
	d.once.Do(func() { close(d.entered) })
	select {
	case <-d.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return d.tracker.TrackConn(d.remote), nil
}

func (d *blockingCandidateDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

type candidateFlow struct {
	app      net.Conn
	inbound  net.Conn
	peer     net.Conn
	onClose  chan error
	closeOne sync.Once
}

func (f *candidateFlow) close() {
	f.closeOne.Do(func() {
		if f.app != nil {
			_ = f.app.Close()
		}
		if f.peer != nil {
			_ = f.peer.Close()
		}
	})
}

func newCandidateManager(t *testing.T) *ConnectionManager {
	t.Helper()
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	return manager
}

func newCandidateFlowOn(t *testing.T, manager *ConnectionManager, tracked net.Conn, peer net.Conn) *candidateFlow {
	t.Helper()
	app, inbound := net.Pipe()
	flow := &candidateFlow{app: app, inbound: inbound, peer: peer, onClose: make(chan error, 2)}
	dialer := &flowCandidateDialer{pending: make(chan net.Conn, 1)}
	dialer.pending <- tracked
	manager.NewConnection(context.Background(), dialer, inbound, adapter.InboundContext{
		Destination: M.ParseSocksaddrHostPort("candidate.example", 443),
	}, func(err error) {
		select {
		case flow.onClose <- err:
		default:
		}
	})
	t.Cleanup(flow.close)
	return flow
}

func newCandidateFlow(t *testing.T, manager *ConnectionManager) *candidateFlow {
	t.Helper()
	remote, peer := net.Pipe()
	return newCandidateFlowOn(t, manager, manager.TrackConn(remote), peer)
}

func waitForCandidate(t *testing.T, within time.Duration, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		if condition() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s (waited %s)", message, within)
		}
		time.Sleep(time.Millisecond)
	}
}

func awaitCandidateFlowCount(t *testing.T, manager *ConnectionManager, count int) []adapter.FlowObservation {
	t.Helper()
	waitForCandidate(t, 3*time.Second, func() bool {
		return len(manager.FlowObservations()) == count
	}, "tracked flow count did not settle")
	return manager.FlowObservations()
}

func awaitCandidateCopies(t *testing.T, manager *ConnectionManager, count int, owners int) []adapter.FlowObservation {
	t.Helper()
	waitForCandidate(t, 3*time.Second, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != count {
			return false
		}
		for _, observation := range observations {
			if observation.CopyOwners != owners {
				return false
			}
		}
		return true
	}, "copy owners did not attach to every flow")
	return manager.FlowObservations()
}

func findCandidateFlow(observations []adapter.FlowObservation, id uint64) (adapter.FlowObservation, bool) {
	for _, observation := range observations {
		if observation.ID == id {
			return observation, true
		}
	}
	return adapter.FlowObservation{}, false
}

func candidateRoundTrip(t *testing.T, writer net.Conn, reader net.Conn, payload string) {
	t.Helper()
	written := make(chan error, 1)
	go func() {
		_, err := writer.Write([]byte(payload))
		written <- err
	}()
	require.NoError(t, reader.SetReadDeadline(time.Now().Add(3*time.Second)))
	got := make([]byte, len(payload))
	_, err := io.ReadFull(reader, got)
	require.NoError(t, err)
	require.Equal(t, payload, string(got))
	require.NoError(t, <-written)
	require.NoError(t, reader.SetReadDeadline(time.Time{}))
}

// TestConnectionFlowCandidatesExposePendingAndTrackedTypes covers the observation contract: while a
// dial is in flight the manager reports it as pending (no per-flow identity exists yet), and after
// establishment a stream and a packet connection each appear with a stable numeric identity, the
// current network generation, copy owners, idle state and an approximate copy-buffer footprint.
// Retiring/closing everything and opening a new flow must allocate a fresh, larger ID.
func TestConnectionFlowCandidatesExposePendingAndTrackedTypes(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = 20 * time.Millisecond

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
			Destination: M.ParseSocksaddrHostPort("pending.example", 443),
		}, nil)
	}()
	select {
	case <-dialer.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the dial did not park inside DialContext")
	}
	summary := manager.FlowReclaimSummary()
	require.Equal(t, 1, summary.PendingFlows, "the in-flight dial must be visible as an aggregate pending count")
	require.Zero(t, manager.Count())
	require.Empty(t, manager.FlowObservations(), "an in-flight dial must not be selectable as a tracked flow")
	require.True(t, manager.ConnectionActivityBusy())

	close(dialer.release)
	select {
	case <-setupDone:
	case <-time.After(2 * time.Second):
		t.Fatal("NewConnection did not return after the dial was released")
	}
	observations := awaitCandidateCopies(t, manager, 1, 2)
	first := observations[0]
	require.NotZero(t, first.ID)
	require.NotZero(t, first.OwnerID)
	require.Equal(t, manager.generation.Load(), first.Generation)
	require.False(t, first.CreatedAt.IsZero())
	require.True(t, first.ActivityObservable)
	require.False(t, first.Packet)
	require.False(t, first.Carrier.Valid(), "a plain connection has no carrier identity")
	require.True(t, first.CopyEstimateKnown)
	require.Positive(t, first.EstimatedCopyBytes)
	require.Equal(t, summary.OwnerID, first.OwnerID)
	waitForCandidate(t, 2*time.Second, func() bool {
		return manager.FlowReclaimSummary().PendingFlows == 0
	}, "the established flow must leave the pending count")

	second := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 2, 2)
	secondObservation, found := findCandidateFlow(observations, observations[1].ID)
	require.True(t, found)
	require.NotEqual(t, first.ID, secondObservation.ID)
	require.Equal(t, first.OwnerID, secondObservation.OwnerID)
	require.Equal(t, first.Generation, secondObservation.Generation)
	require.Greater(t, secondObservation.ID, first.ID)
	candidateRoundTrip(t, second.app, second.peer, "second-flows-works")

	packetSocket, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = packetSocket.Close() })
	packetTracked := manager.TrackPacketConn(packetSocket)
	observations = awaitCandidateFlowCount(t, manager, 3)
	var packetObservation adapter.FlowObservation
	for _, observation := range observations {
		if observation.Packet {
			packetObservation = observation
		}
	}
	require.NotZero(t, packetObservation.ID, "TrackPacketConn must yield a packet flow candidate")
	require.True(t, packetObservation.ActivityObservable)
	require.True(t, packetObservation.IdleKnown)
	require.Equal(t, first.OwnerID, packetObservation.OwnerID)
	maxID := packetObservation.ID
	if observations[1].ID > maxID {
		maxID = observations[1].ID
	}
	require.NotNil(t, packetTracked)
	waitForCandidate(t, 2*time.Second, func() bool {
		observation, ok := findCandidateFlow(manager.FlowObservations(), packetObservation.ID)
		return ok && observation.Reclaimable
	}, "the idle packet flow should become reclaimable")
	packetReceipt := manager.RetireFlow(packetObservation.ID, packetObservation.Generation)
	require.Equal(t, adapter.FlowRetireAccepted, packetReceipt.Status, "the idle-only path must also cover a packet flow")
	require.NotNil(t, packetReceipt.CopyOwners)
	require.Equal(t, 0, packetReceipt.CopyOwners.Total(), "a tracked packet conn without copies has an empty owner credential")
	require.NotNil(t, packetReceipt.DisposalDone)
	select {
	case <-packetReceipt.DisposalDone:
	case <-time.After(2 * time.Second):
		t.Fatal("packet flow disposal did not finish")
	}
	awaitCandidateFlowCount(t, manager, 2)

	manager.CloseAll()
	awaitCandidateFlowCount(t, manager, 0)
	third := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 1, 2)
	require.Greater(t, observations[0].ID, maxID, "flow IDs must never be reused after CloseAll")
	require.NotEqual(t, first.ID, observations[0].ID)
	require.NotEqual(t, secondObservation.ID, observations[0].ID)
	_ = third
}

// TestRetireFlowClosesOnlyTheExactIdleFlow demonstrates the three separate receipts and the stale
// snapshot guarantees. Retiring flow A must leave flow B working. A stale (ID, Generation) pair -
// including the old ID after a new flow replaced the same logical destination, and an overview of
// the wrong generation - must change nothing. Repeated retire is an idempotent stale answer.
func TestRetireFlowClosesOnlyTheExactIdleFlow(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = 20 * time.Millisecond

	newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	flowAID := observations[0].ID
	flowB := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 2, 2)
	var flowBID uint64
	for _, observation := range observations {
		if observation.ID != flowAID {
			flowBID = observation.ID
		}
	}
	require.NotZero(t, flowBID)
	waitForCandidate(t, 2*time.Second, func() bool {
		for _, observation := range manager.FlowObservations() {
			if !observation.Reclaimable || observation.Busy {
				return false
			}
		}
		return true
	}, "both flows should become idle under the test grace")
	observations = manager.FlowObservations()
	a, found := findCandidateFlow(observations, flowAID)
	require.True(t, found)
	b, found := findCandidateFlow(observations, flowBID)
	require.True(t, found)
	require.False(t, a.Busy)
	require.True(t, a.Reclaimable)
	require.True(t, a.IdleKnown)
	require.True(t, a.LastActive.IsZero(), "a flow with no successful transfer must not invent an activity timestamp")
	require.Positive(t, a.IdleFor)

	before := manager.CopyDrainStats()
	receipt := manager.RetireFlow(a.ID, a.Generation)
	require.Equal(t, adapter.FlowRetireAccepted, receipt.Status, "the exact idle flow must be accepted")
	require.True(t, receipt.Accepted())
	require.NotNil(t, receipt.CopyOwners)
	require.Equal(t, 2, receipt.CopyOwners.Total())
	require.NotNil(t, receipt.DisposalDone)
	require.Equal(t, 1, manager.Count(), "only the selected flow leaves the tracked set")
	require.Nil(t, manager.LastCloseAllCopyBatch(), "a per-flow retire must not publish itself as CloseAll's batch")
	observations = manager.FlowObservations()
	require.Len(t, observations, 1)
	require.Equal(t, b.ID, observations[0].ID)

	candidateRoundTrip(t, flowB.app, flowB.peer, "flow-b-is-still-alive")
	candidateRoundTrip(t, flowB.peer, flowB.app, "flow-b-download-still-alive")

	waitForCandidate(t, 3*time.Second, func() bool {
		return receipt.CopyOwners.Remaining() == 0
	}, "the captured copy owners must finish after their real goroutines return")
	select {
	case <-receipt.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("the owner's physical Close call did not return")
	}
	stats := manager.CopyDrainStats()
	require.Equal(t, before.ActiveCopies-2, stats.ActiveCopies)
	require.GreaterOrEqual(t, stats.CompletedCopies, before.CompletedCopies+2)
	require.Nil(t, manager.LastCloseAllCopyBatch())

	duplicate := manager.RetireFlow(a.ID, a.Generation)
	require.Equal(t, adapter.FlowRetireStale, duplicate.Status, "repeating a completed retire must be idempotent")
	require.Nil(t, duplicate.CopyOwners)
	require.Nil(t, duplicate.DisposalDone)
	require.Equal(t, 1, manager.Count())

	wrongGeneration := manager.RetireFlow(b.ID, b.Generation+1)
	require.Equal(t, adapter.FlowRetireStale, wrongGeneration.Status,
		"a receipt whose generation does not match the live flow must not detach it")
	require.Equal(t, 1, manager.Count())

	flowC := newCandidateFlow(t, manager)
	observations = awaitCandidateCopies(t, manager, 2, 2)
	var flowCID uint64
	for _, observation := range observations {
		if observation.ID != b.ID {
			flowCID = observation.ID
		}
	}
	require.NotZero(t, flowCID)
	require.Greater(t, flowCID, a.ID, "a new flow must receive a new numeric identity")
	waitForCandidate(t, 2*time.Second, func() bool {
		for _, observation := range manager.FlowObservations() {
			if !observation.Reclaimable {
				return false
			}
		}
		return true
	}, "the new flow and flow B should settle idle")

	staleSnapshot := manager.RetireFlow(a.ID, a.Generation)
	require.Equal(t, adapter.FlowRetireStale, staleSnapshot.Status,
		"an old snapshot must not close the newer flow at the same logical destination")
	require.Equal(t, 2, manager.Count())
	observations = manager.FlowObservations()
	_, found = findCandidateFlow(observations, flowCID)
	require.True(t, found, "the new flow must survive the stale snapshot")
	candidateRoundTrip(t, flowC.app, flowC.peer, "flow-c-new-connection-works")

	// Retire the remaining two as well, so their captured copy batches are also really drained.
	waitForCandidate(t, 2*time.Second, func() bool {
		observation, ok := findCandidateFlow(manager.FlowObservations(), b.ID)
		return ok && observation.Reclaimable
	}, "flow B should become idle again after its round trip")
	rb := manager.RetireFlow(b.ID, b.Generation)
	require.True(t, rb.Accepted())
	require.NotNil(t, flowB)
	waitForCandidate(t, 3*time.Second, func() bool { return rb.CopyOwners.Remaining() == 0 }, "flow B copies must drain")
	select {
	case <-rb.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("flow B disposal did not finish")
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		observation, ok := findCandidateFlow(manager.FlowObservations(), flowCID)
		return ok && observation.Reclaimable
	}, "flow C should become idle again after its round trip")
	rc := manager.RetireFlow(flowCID, observationsGeneration(observations, flowCID))
	require.True(t, rc.Accepted())
	waitForCandidate(t, 3*time.Second, func() bool { return rc.CopyOwners.Remaining() == 0 }, "flow C copies must drain")
	select {
	case <-rc.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("flow C disposal did not finish")
	}
	require.Zero(t, manager.Count())
}

func observationsGeneration(observations []adapter.FlowObservation, id uint64) uint64 {
	observation, _ := findCandidateFlow(observations, id)
	return observation.Generation
}

// TestRetireFlowRefusesBusyAndConcurrentRetireDetachesOnce covers the two remaining refusal
// reasons and the competition between identical retirements: a busy flow is untouched, and when
// many callers race with the same current receipt exactly one detaches it.
func TestRetireFlowRefusesBusyAndConcurrentRetireDetachesOnce(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = 5 * time.Second
	flow := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	observation := observations[0]
	require.True(t, observation.Busy)
	require.False(t, observation.Reclaimable)
	refused := manager.RetireFlow(observation.ID, observation.Generation)
	require.Equal(t, adapter.FlowRetireNotIdle, refused.Status)
	require.Nil(t, refused.CopyOwners)
	require.Equal(t, 1, manager.Count())
	candidateRoundTrip(t, flow.app, flow.peer, "busy-flow-still-works")

	manager.drainIdleGraceOverride = 20 * time.Millisecond
	waitForCandidate(t, 2*time.Second, func() bool {
		current := manager.FlowObservations()
		return len(current) == 1 && current[0].Reclaimable
	}, "the untouched flow should become reclaimable after the grace")
	observation = manager.FlowObservations()[0]

	const racers = 16
	start := make(chan struct{})
	receipts := make(chan adapter.FlowRetireReceipt, racers)
	var group sync.WaitGroup
	for range racers {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			receipts <- manager.RetireFlow(observation.ID, observation.Generation)
		}()
	}
	close(start)
	group.Wait()
	close(receipts)
	accepted := 0
	var winner adapter.FlowRetireReceipt
	for receipt := range receipts {
		if receipt.Accepted() {
			accepted++
			winner = receipt
		} else {
			require.Equal(t, adapter.FlowRetireStale, receipt.Status,
				"only the caller that actually detached the flow may be accepted")
			require.Nil(t, receipt.CopyOwners)
		}
	}
	require.Equal(t, 1, accepted, "exactly one racing call may win")
	require.Zero(t, manager.Count())
	waitForCandidate(t, 3*time.Second, func() bool { return winner.CopyOwners.Remaining() == 0 }, "winning copies must drain")
	select {
	case <-winner.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("winning disposal did not finish")
	}
	waitForCandidate(t, 2*time.Second, func() bool { return manager.CopyDrainStats().ActiveCopies == 0 }, "all copies must be gone")
	require.Equal(t, adapter.FlowRetireStale, manager.RetireFlow(observation.ID, observation.Generation).Status)
}

// TestRetireFlowAndCloseAllCompeteForOneDetach runs the two real detach paths concurrently. Only
// one may capture the copy owner: either RetireFlow's receipt owns it or CloseAll's batch does.
// The owner must never land in both, and the tracked count must go to zero once.
func TestRetireFlowAndCloseAllCompeteForOneDetach(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = time.Nanosecond
	for range 40 {
		peer, raw := net.Pipe()
		tracked := manager.TrackConn(raw)
		state := managedConnStateOf(tracked)
		require.NotNil(t, state)
		owner, attached := manager.copyStartedFor(state)
		require.True(t, attached)
		waitForCandidate(t, time.Second, func() bool {
			observations := manager.FlowObservations()
			return len(observations) == 1 && observations[0].Reclaimable
		}, "the tracked connection did not become reclaimable")
		observation := manager.FlowObservations()[0]

		var (
			group    sync.WaitGroup
			receipt  adapter.FlowRetireReceipt
			closeAll adapter.CopyOwnerBatch
		)
		group.Add(2)
		go func() {
			defer group.Done()
			receipt = manager.RetireFlow(observation.ID, observation.Generation)
		}()
		go func() {
			defer group.Done()
			closeAll = manager.CloseAllAndCaptureCopyOwners()
		}()
		group.Wait()
		require.Zero(t, manager.Count())
		if receipt.Accepted() {
			require.Equal(t, 0, closeAll.Total(), "CloseAll must not capture an owner RetireFlow already detached")
			require.Equal(t, 1, receipt.CopyOwners.Total())
			require.Equal(t, 1, receipt.CopyOwners.Remaining())
			manager.copyFinished(owner)
			waitForCandidate(t, 2*time.Second, func() bool { return receipt.CopyOwners.Remaining() == 0 }, "receipt copies must drain")
			select {
			case <-receipt.DisposalDone:
			case <-time.After(2 * time.Second):
				t.Fatal("winning retire disposal did not finish")
			}
		} else {
			require.Equal(t, adapter.FlowRetireStale, receipt.Status)
			require.Equal(t, 1, closeAll.Total(), "CloseAll must capture the owner when it wins the detach")
			require.Equal(t, 1, closeAll.Remaining())
			manager.copyFinished(owner)
			waitForCandidate(t, 2*time.Second, func() bool { return closeAll.Remaining() == 0 }, "CloseAll copies must drain")
		}
		waitForCandidate(t, 2*time.Second, func() bool { return manager.CopyDrainStats().ActiveCopies == 0 }, "no copy may remain")
		manager.waitForTrackedCloses()
		_ = peer.Close()
	}
}

// TestFlowObservationEstimatesCopyBuffersFromActualGrowth drives the real copy engine through its
// growth boundary with a real GrowthBudget. The same budget owns the admission; the flow only
// attributes the granted units so the observation can report an estimate. The estimate must rise
// after the grant and the budget's InUse must return to zero after the real copies exit.
func TestFlowObservationEstimatesCopyBuffersFromActualGrowth(t *testing.T) {
	manager := newCandidateManager(t)
	manager.growth = resourceguard.NewGrowthBudget(resourceguard.DefaultGrowthConfig(), nil)
	flow := newCandidateFlow(t, manager)
	observations := awaitCandidateCopies(t, manager, 1, 2)
	before := observations[0]
	require.True(t, before.CopyEstimateKnown)
	require.Equal(t, int64(2*buf.BufferSize), before.EstimatedCopyBytes)

	payload := bytes.Repeat([]byte("x"), 600*1024)
	written := make(chan error, 1)
	go func() {
		_, err := flow.app.Write(payload)
		written <- err
	}()
	require.NoError(t, flow.peer.SetReadDeadline(time.Now().Add(5*time.Second)))
	n, err := io.CopyN(io.Discard, flow.peer, int64(len(payload)))
	require.NoError(t, err)
	require.Equal(t, int64(len(payload)), n)
	require.NoError(t, <-written)
	require.NoError(t, flow.peer.SetReadDeadline(time.Time{}))

	waitForCandidate(t, 2*time.Second, func() bool {
		observations := manager.FlowObservations()
		return len(observations) == 1 && observations[0].EstimatedCopyBytes > before.EstimatedCopyBytes
	}, "the granted grown buffer must be attributed to the flow estimate")
	after := manager.FlowObservations()[0]
	require.Greater(t, after.EstimatedCopyBytes, before.EstimatedCopyBytes)
	require.Equal(t, 1, manager.growth.Stats().InUse)

	manager.CloseAll()
	awaitCandidateFlowCount(t, manager, 0)
	waitForCandidate(t, 3*time.Second, func() bool { return manager.growth.Stats().InUse == 0 }, "the real copy exit must return its growth permit")
	require.Zero(t, manager.growth.Stats().DoubleReleases)
}

type candidateCarrierRuntime struct {
	outbound.Adapter
	access   sync.Mutex
	peers    []net.Conn
	cleanups atomic.Int32
}

func (r *candidateCarrierRuntime) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.AddNamed("candidate-carrier-runtime", func() error {
			r.cleanups.Add(1)
			r.access.Lock()
			peers := r.peers
			r.peers = nil
			r.access.Unlock()
			for _, peer := range peers {
				_ = peer.Close()
			}
			return nil
		})
	}
	return nil
}

func (r *candidateCarrierRuntime) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	client, peer := net.Pipe()
	r.access.Lock()
	r.peers = append(r.peers, peer)
	r.access.Unlock()
	return client, nil
}

func (r *candidateCarrierRuntime) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

// TestFlowObservationCarriesRealSharedCarrierLeasesAndLastExit uses the real LazyOutbound
// (adapter/outbound) as the shared-carrier owner of two route flows. Both flow observations name
// the same carrier. Retiring one flow only drops its own connection lease: the carrier still has
// one open connection and must not be idle; a manager hand-off lease keeps it non-idle after the
// last connection closes, until that lease is released. Evict then leaves Builds unchanged, and a
// later expansion gets a new generation so the old carrier identity cannot describe it.
func TestFlowObservationCarriesRealSharedCarrierLeasesAndLastExit(t *testing.T) {
	manager := newCandidateManager(t)
	manager.drainIdleGraceOverride = 20 * time.Millisecond
	logger := log.NewNOPFactory().Logger()
	var builds atomic.Int32
	var runtimes []*candidateCarrierRuntime
	var runtimeAccess sync.Mutex
	lazy := outbound.NewLazyOutbound[string](
		outbound.NewAdapter("candidate-carrier", "shared-carrier", []string{"tcp"}, nil),
		logger,
		context.Background(),
		"recipe",
		func(context.Context, string) (adapter.Outbound, error) {
			builds.Add(1)
			runtime := &candidateCarrierRuntime{Adapter: outbound.NewAdapter("candidate-carrier", "shared-carrier", []string{"tcp"}, nil)}
			runtimeAccess.Lock()
			runtimes = append(runtimes, runtime)
			runtimeAccess.Unlock()
			return runtime, nil
		},
	)
	t.Cleanup(func() { _ = lazy.Close() })
	lazy.SetExpansionEstimate(4096)

	conn1, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("carrier.example", 443))
	require.NoError(t, err)
	flow1 := newCandidateFlowOn(t, manager, manager.TrackConn(conn1), nil)
	_ = flow1
	observations := awaitCandidateCopies(t, manager, 1, 2)
	first := observations[0]
	require.True(t, first.Carrier.Valid(), "a connection produced by the lazy expansion must carry its carrier identity")
	require.Equal(t, "lazy-outbound", first.Carrier.Kind)
	require.Equal(t, "shared-carrier", first.Carrier.OwnerTag)
	carrier := lazy.CarrierObservations()
	require.Len(t, carrier, 1)
	reference := carrier[0].Reference
	require.Equal(t, reference, first.Carrier)
	require.True(t, carrier[0].Expanded)
	require.Equal(t, "ready", carrier[0].State)
	require.Equal(t, 1, carrier[0].OpenConns)
	require.Zero(t, carrier[0].Dialing)
	require.Zero(t, carrier[0].Leased)
	require.False(t, carrier[0].Idle)
	require.Equal(t, int64(4096), carrier[0].EstimatedBytes)

	conn2, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("carrier.example", 443))
	require.NoError(t, err)
	flow2 := newCandidateFlowOn(t, manager, manager.TrackConn(conn2), nil)
	_ = flow2
	observations = awaitCandidateCopies(t, manager, 2, 2)
	require.Len(t, lazy.CarrierObservations(), 1)
	require.Equal(t, 2, lazy.CarrierObservations()[0].OpenConns)
	for _, observation := range observations {
		require.Equal(t, reference, observation.Carrier)
	}
	var firstID, secondID uint64
	if observations[0].CreatedAt.Before(observations[1].CreatedAt) {
		firstID, secondID = observations[0].ID, observations[1].ID
	} else {
		firstID, secondID = observations[1].ID, observations[0].ID
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		return observations[0].Reclaimable && observations[1].Reclaimable
	}, "both carrier flows should become idle")
	observations = manager.FlowObservations()
	one, found := findCandidateFlow(observations, firstID)
	require.True(t, found)
	other, found := findCandidateFlow(observations, secondID)
	require.True(t, found)

	retiredOne := manager.RetireFlow(one.ID, one.Generation)
	require.True(t, retiredOne.Accepted())
	waitForCandidate(t, 3*time.Second, func() bool { return retiredOne.CopyOwners.Remaining() == 0 }, "first flow copies must drain")
	select {
	case <-retiredOne.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("first flow disposal did not finish")
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		carrier := lazy.CarrierObservations()
		return len(carrier) == 1 && carrier[0].OpenConns == 1
	}, "closing one flow must remove only its own carrier connection count")
	carrierAfterOne := lazy.CarrierObservations()[0]
	require.Equal(t, reference, carrierAfterOne.Reference)
	require.Equal(t, 1, carrierAfterOne.OpenConns)
	require.False(t, carrierAfterOne.Idle, "one live flow must keep the carrier from being counted as idle")
	require.Equal(t, int32(1), builds.Load())

	releaseLease, ok := lazy.AcquireExpansionLease()
	require.True(t, ok, "the ready expansion must grant its manager hand-off lease")
	carrierWithLease := lazy.CarrierObservations()[0]
	require.Equal(t, 1, carrierWithLease.Leased)
	require.Equal(t, 1, carrierWithLease.OpenConns)
	require.False(t, carrierWithLease.Idle)

	waitForCandidate(t, 2*time.Second, func() bool {
		observation, ok := findCandidateFlow(manager.FlowObservations(), other.ID)
		return ok && observation.Reclaimable
	}, "the second flow should become idle")
	retiredTwo := manager.RetireFlow(other.ID, other.Generation)
	require.True(t, retiredTwo.Accepted())
	waitForCandidate(t, 3*time.Second, func() bool { return retiredTwo.CopyOwners.Remaining() == 0 }, "second flow copies must drain")
	select {
	case <-retiredTwo.DisposalDone:
	case <-time.After(3 * time.Second):
		t.Fatal("second flow disposal did not finish")
	}
	waitForCandidate(t, 2*time.Second, func() bool {
		carrier := lazy.CarrierObservations()
		return len(carrier) == 1 && carrier[0].OpenConns == 0
	}, "the last flow's own connection count must return")
	carrierStillLeased := lazy.CarrierObservations()[0]
	require.Equal(t, 0, carrierStillLeased.OpenConns)
	require.Equal(t, 1, carrierStillLeased.Leased, "the outstanding hand-off lease is a separate holder")
	require.False(t, carrierStillLeased.Idle, "the last lease still keeps the carrier non-idle")
	require.Equal(t, int32(1), builds.Load())
	require.Zero(t, manager.Count())

	releaseLease()
	waitForCandidate(t, 2*time.Second, func() bool {
		carrier := lazy.CarrierObservations()
		return len(carrier) == 1 && carrier[0].Idle
	}, "releasing the last lease must make the carrier idle")
	carrierIdle := lazy.CarrierObservations()[0]
	require.Equal(t, reference, carrierIdle.Reference)
	require.Equal(t, 0, carrierIdle.OpenConns)
	require.Equal(t, 0, carrierIdle.Leased)
	require.Zero(t, carrierIdle.Dialing)
	require.True(t, lazy.Evict(), "an idle real lazy expansion must be evictable")
	require.Empty(t, lazy.CarrierObservations(), "an evicted carrier is not an expanded carrier")
	require.Equal(t, int32(1), builds.Load(), "eviction must not trigger a build")
	runtimeAccess.Lock()
	firstRuntime := runtimes[0]
	runtimeAccess.Unlock()
	require.Equal(t, int32(1), firstRuntime.cleanups.Load(), "eviction must run the expansion's real cleanup")

	conn3, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("carrier.example", 443))
	require.NoError(t, err)
	flow3 := newCandidateFlowOn(t, manager, manager.TrackConn(conn3), nil)
	_ = flow3
	observations = awaitCandidateCopies(t, manager, 1, 2)
	newReference := observations[0].Carrier
	require.True(t, newReference.Valid())
	require.Equal(t, reference.OwnerID, newReference.OwnerID)
	require.Equal(t, reference.OwnerTag, newReference.OwnerTag)
	require.Greater(t, newReference.Generation, reference.Generation,
		"a rebuilt expansion must not reuse the old carrier generation")
	require.NotEqual(t, reference, newReference)
	require.Equal(t, int32(2), builds.Load())
	require.Equal(t, newReference, lazy.CarrierObservations()[0].Reference)
}
