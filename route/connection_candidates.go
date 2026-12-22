package route

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/x/list"
)

// Flow and owner identities are process-wide monotonic sequences. A flow ID is allocated once,
// when the connection is tracked, and is never reused; that is what makes a stale snapshot safe
// to pass back after its connection has gone - the lookup cannot land on a newer connection that
// happened to be dialled to the same tag or address.
var (
	flowIdentitySequence    atomic.Uint64
	connectionOwnerSequence atomic.Uint64
)

var _ adapter.FlowReclaimer = (*ConnectionManager)(nil)

// ownerInstanceID is the stable numeric identity of this ConnectionManager instance. Managers
// constructed through a struct literal in a test still get one lazily; every path that publishes
// a flow calls this first.
func (m *ConnectionManager) ownerInstanceID() uint64 {
	if id := m.ownerID.Load(); id != 0 {
		return id
	}
	id := connectionOwnerSequence.Add(1)
	if m.ownerID.CompareAndSwap(0, id) {
		return id
	}
	return m.ownerID.Load()
}

// flowCarrierReferenceOf walks the connection's upstream chain for the optional identity a
// shared carrier owner attached to the connection it produced. It is a pure observation: no
// method it calls may build, dial or retire, and an owner that does not expose the capability is
// simply reported as "carrier unknown" rather than being guessed from a tag.
func flowCarrierReferenceOf(conn any) adapter.CarrierReference {
	for depth := 0; conn != nil && depth < 32; depth++ {
		if provider, isProvider := conn.(adapter.FlowCarrierReferenceProvider); isProvider {
			if reference := provider.FlowCarrierReference(); reference.Valid() {
				return reference
			}
		}
		upstream, hasUpstream := conn.(common.WithUpstream)
		if !hasUpstream {
			break
		}
		next := upstream.Upstream()
		if next == conn {
			break
		}
		conn = next
	}
	return adapter.CarrierReference{}
}

// FlowObservations implements adapter.FlowReclaimer. The snapshot is taken under the same lock
// that publishes and removes tracked connections; the per-flow copy owner count is read under
// the flow's copy-owner lock. Only copied observation values leave this method: no connection,
// callback or copy-owner pointer does.
func (m *ConnectionManager) FlowObservations() []adapter.FlowObservation {
	now := time.Now()
	grace := m.drainGrace()
	ownerID := m.ownerInstanceID()
	m.access.Lock()
	defer m.access.Unlock()
	observations := make([]adapter.FlowObservation, 0, m.connections.Len())
	for element := m.connections.Front(); element != nil; element = element.Next() {
		state := element.Value.reclaimState()
		if state == nil {
			continue
		}
		if observation, ok := m.observeFlowLocked(ownerID, state, now, grace); ok {
			observations = append(observations, observation)
		}
	}
	return observations
}

// FlowReclaimSummary implements adapter.FlowReclaimer. PendingFlows is the number of accepted
// inbound flows still inside their dial: those have no tracked flow identity yet and can only be
// cancelled by the existing aggregate close paths. The copy counters are the actual owner counts.
func (m *ConnectionManager) FlowReclaimSummary() adapter.FlowReclaimSummary {
	drain := m.CopyDrainStats()
	return adapter.FlowReclaimSummary{
		OwnerID:         m.ownerInstanceID(),
		Generation:      m.generation.Load(),
		PendingFlows:    int(m.pendingNewFlows.Load()),
		ActiveCopies:    drain.ActiveCopies,
		CompletedCopies: drain.CompletedCopies,
	}
}

func (m *ConnectionManager) observeFlowLocked(ownerID uint64, state *managedConnState, now time.Time, grace time.Duration) (adapter.FlowObservation, bool) {
	state.copyAccess.Lock()
	copyOwners := len(state.copyOwners)
	detached := state.detached
	state.copyAccess.Unlock()
	if detached {
		// An ordinary Close has already taken the copy owners and is removing the list entry.
		// It is not a live candidate any more and RetireFlow will answer stale for it.
		return adapter.FlowObservation{}, false
	}

	idle, idleKnown := state.idleFor(now)
	busy := !idleKnown || idle < grace
	copyBytes, copyEstimateKnown := estimateFlowCopyBytes(state, copyOwners)

	observation := adapter.FlowObservation{
		ID:                 state.flowID,
		OwnerID:            ownerID,
		Generation:         state.generation,
		CreatedAt:          state.createdAt,
		ActivityObservable: state.activityObservable.Load(),
		Packet:             state.packet,
		CopyOwners:         copyOwners,
		IdleKnown:          idleKnown,
		IdleFor:            idle,
		Busy:               busy,
		Reclaimable:        !busy,
		EstimatedCopyBytes: copyBytes,
		CopyEstimateKnown:  copyEstimateKnown,
		Carrier:            state.carrier,
	}
	if lastActive := state.lastActive.Load(); lastActive != 0 {
		observation.LastActive = time.Unix(lastActive, 0)
	}
	return observation, true
}

// RetireFlow implements adapter.FlowReclaimer. The lookup and every condition check happen while
// holding m.access, the same lock CloseAll and Reclaim use to remove a tracked connection. A flow
// that was closed, or was replaced by a newer flow, therefore cannot be hit by an old snapshot:
// both its ID and its stamped generation must still match a currently tracked entry. The
// idle-only check is the same proof the owner's ReclaimIdle policy uses.
//
// On acceptance the connection is removed under m.access, its copy owners are captured into a
// batch that is NOT published as CloseAll's batch, and the physical close is handed to the
// existing bounded disposal worker. The returned DisposalDone channel closes after that worker's
// Close call returned.
func (m *ConnectionManager) RetireFlow(id, generation uint64) adapter.FlowRetireReceipt {
	receipt := adapter.FlowRetireReceipt{FlowID: id, Generation: generation, Status: adapter.FlowRetireStale}
	now := time.Now()
	grace := m.drainGrace()

	m.access.Lock()
	var target *list.Element[managedConn]
	for element := m.connections.Front(); element != nil; element = element.Next() {
		state := element.Value.reclaimState()
		if state != nil && state.flowID == id && state.generation == generation {
			target = element
			break
		}
	}
	if target == nil {
		m.access.Unlock()
		return receipt
	}
	conn := target.Value
	state := conn.reclaimState()
	state.copyAccess.Lock()
	detached := state.detached
	state.copyAccess.Unlock()
	if detached {
		// An ordinary Close already detached the copy owners and is about to remove the entry.
		// Report stale rather than racing it into a second detach.
		m.access.Unlock()
		return receipt
	}
	idle, idleKnown := state.idleFor(now)
	if !idleKnown || idle < grace {
		m.access.Unlock()
		receipt.Status = adapter.FlowRetireNotIdle
		return receipt
	}

	// Claim the copy owners and mark the state detached in the same critical section. An
	// ordinary Close or a concurrent copy start racing us takes this lock too: either it has
	// already detached the flow (we return stale) or we capture every owner it attached and a
	// later copy cannot attach to this state any more.
	batch := &copyOwnerBatch{}
	state.copyAccess.Lock()
	if state.detached {
		state.copyAccess.Unlock()
		m.access.Unlock()
		return receipt
	}
	state.detached = true
	captureCopyOwnersLocked(state, batch)
	state.copyAccess.Unlock()

	m.connections.Remove(target)
	if m.disposalStageHook != nil {
		m.disposalStageHook()
	}
	done := make(chan struct{})
	m.stageDisposals([]managedConn{&flowDisposal{managedConn: conn, done: done}})
	m.access.Unlock()

	receipt.Status = adapter.FlowRetireAccepted
	receipt.CopyOwners = batch
	receipt.DisposalDone = done
	return receipt
}

// flowDisposal is the existing disposal ledger's closer with one extra observation: the channel
// closes after the tracked connection's physical Close returned. It forwards the same lifecycle
// state the worker already expects and adds no goroutine of its own.
type flowDisposal struct {
	managedConn
	done chan struct{}
	once sync.Once
}

func (d *flowDisposal) Close() error {
	err := d.managedConn.Close()
	d.once.Do(func() { close(d.done) })
	return err
}

// flowGrowthObservation attributes the enlarged-buffer units a copy direction was granted to its
// flow. It observes the same growth-boundary seam the budget already returns; it does not reserve,
// refuse or release anything itself. The budget owns correctness, this owns attribution only.
type flowGrowthObservation struct {
	state   *managedConnState
	granted bool
	buffers int64
}

func observeFlowGrowth(state *managedConnState, budget *resourceguard.GrowthBudget, plan growthPlan, weight func() int) (bufio.IncreaseBufferPermit, *flowGrowthObservation) {
	observation := &flowGrowthObservation{state: state}
	permit := func() (func(), bool) {
		var buffers int
		seam := budget.GrowthBoundaryFor(plan.class, plan.geometry, func() int {
			buffers = weight()
			return buffers
		})
		release, granted := seam()
		if granted && !observation.granted {
			if buffers < 1 {
				buffers = 1
			}
			observation.granted = true
			observation.buffers = int64(buffers)
			state.copyGrownDirections.Add(1)
			state.copyGrownBuffers.Add(observation.buffers)
		}
		return release, granted
	}
	return permit, observation
}

func (o *flowGrowthObservation) finish() {
	if o == nil || !o.granted {
		return
	}
	o.granted = false
	o.state.copyGrownDirections.Add(-1)
	o.state.copyGrownBuffers.Add(-o.buffers)
}

// estimateFlowCopyBytes turns the flow's current copy owners and the growth grants attributed to
// it into an explicit approximate read-buffer footprint. It is never an RSS measurement. The
// constants are sing's own buffer sizes; the grown-buffer unit is the ~64 KiB unit the growth
// budget documents. Packet flows can hold more than one buffer per direction in a batch, so their
// value is a lower-bound-ish estimate, not a bound.
func estimateFlowCopyBytes(state *managedConnState, copyOwners int) (int64, bool) {
	grownDirections := int(state.copyGrownDirections.Load())
	grownBuffers := state.copyGrownBuffers.Load()
	if copyOwners == 0 && grownDirections == 0 && grownBuffers == 0 {
		return 0, false
	}
	if state.packet {
		if copyOwners == 0 {
			return 0, false
		}
		return int64(copyOwners) * int64(buf.UDPBufferSize), true
	}
	plain := copyOwners - grownDirections
	if plain < 0 {
		plain = 0
	}
	return int64(plain)*int64(buf.BufferSize) + grownBuffers*64*1024, true
}
