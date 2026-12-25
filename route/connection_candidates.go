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
var _ adapter.FlowPermitReclaimer = (*ConnectionManager)(nil)
var _ adapter.FlowRetirePermitGateProvider = (*ConnectionManager)(nil)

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
// cancelled by the existing aggregate close paths. PendingAdmissions/AdmissionLimit report the
// dialer admission ticket ledger: AcquireConnection admits a ticket only while the disposal
// backlog is below the same budget the disposal worker uses; every ticket settles once. The copy
// counters are the actual owner counts.
func (m *ConnectionManager) FlowReclaimSummary() adapter.FlowReclaimSummary {
	drain := m.CopyDrainStats()
	m.disposal.mu.Lock()
	pendingAdmissions := m.disposal.admitted
	m.disposal.mu.Unlock()
	return adapter.FlowReclaimSummary{
		OwnerID:           m.ownerInstanceID(),
		Generation:        m.generation.Load(),
		PendingFlows:      int(m.pendingNewFlows.Load()),
		PendingAdmissions: pendingAdmissions,
		AdmissionLimit:    m.disposalBudget(),
		ActiveCopies:      drain.ActiveCopies,
		CompletedCopies:   drain.CompletedCopies,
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

// RetireFlow implements adapter.FlowReclaimer. It is the idle-only path: the lookup and every
// condition check happen while holding m.access, the same lock CloseAll and Reclaim use to remove
// a tracked connection. A flow that was closed, or was replaced by a newer flow, therefore cannot
// be hit by an old snapshot: both its ID and its stamped generation must still match a currently
// tracked entry. The idle-only check is the same proof the owner's ReclaimIdle policy uses.
//
// On acceptance the connection is removed under m.access, its copy owners are captured into a
// batch that is NOT published as CloseAll's batch, and the physical close is handed to the
// existing bounded disposal worker. The returned DisposalDone channel closes after that worker's
// Close call returned.
func (m *ConnectionManager) RetireFlow(id, generation uint64) adapter.FlowRetireReceipt {
	return m.retireFlow(id, generation, nil)
}

// FlowRetirePermitGate implements adapter.FlowRetirePermitGateProvider. The scheduler writes this
// lock-free gate directly at its own decision boundary (before releasing timer t.access); the
// owner claims it inside m.access. It never takes an owner lock.
func (m *ConnectionManager) FlowRetirePermitGate() *adapter.FlowRetirePermitGate {
	return &m.flowRetirePermitGate
}

// PublishFlowRetirePermit implements adapter.FlowPermitReclaimer by delegating to the shared
// gate. It replaces the current grant only with a strictly newer PermissionVersion; stale or
// delayed publications (including after a revoke/claim tombstone) are ignored. It takes no
// m.access or other owner lock and is safe to call at a scheduler decision boundary.
func (m *ConnectionManager) PublishFlowRetirePermit(permit adapter.FlowRetirePermit) {
	m.flowRetirePermitGate.Publish(permit)
}

// RevokeFlowRetirePermit implements adapter.FlowPermitReclaimer. A subsequent RetireFlowWithPermit
// whose Claim loses to this revoke returns FlowRetireNotPermitted and changes nothing. An active
// retirement that already won its owner-lock Claim has started and keeps its real receipt.
func (m *ConnectionManager) RevokeFlowRetirePermit() {
	m.flowRetirePermitGate.Revoke()
}

// RetireFlowWithPermit is the explicitly authorized flow-retirement entry. It is the only path
// that can retire a currently busy flow; it still requires the exact (ID, Generation) of a
// currently tracked, not-yet-detached flow. Everything is checked under m.access:
//
//  1. the carried permit names this owner and target, has a non-zero permission version and
//     Instance, and is at Critical;
//  2. the exact (ID, Generation) is still live;
//  3. with AllowActive=false the idle-only proof still applies; with AllowActive=true the explicit
//     Critical authorization covers a busy flow;
//  4. the shared FlowRetirePermitGate.Claim in the same copy-owner/detach critical section is the
//     execution boundary: a revoke/newer publish that wins the atomic CAS first makes it fail
//     (NotPermitted, no change); a successful claim consumes the permit and commits this action.
//
// The copy-owner claim, detachment, disposal worker and receipt are the same as RetireFlow.
func (m *ConnectionManager) RetireFlowWithPermit(id, generation uint64, permit adapter.FlowRetirePermit) adapter.FlowRetireReceipt {
	if m.flowRetirePermitBeforeClaimTestHook != nil {
		m.flowRetirePermitBeforeClaimTestHook()
	}
	return m.retireFlow(id, generation, &permit)
}

// SetFlowRetirePermitBeforeClaimTestHook installs (or, with nil, removes) a test-only hook called
// at the entry of RetireFlowWithPermit, before the owner takes m.access. It reproduces the
// "old active-flow action parked at the owner entrance" timing for the scheduler revocation test.
// Production never sets it.
func (m *ConnectionManager) SetFlowRetirePermitBeforeClaimTestHook(hook func()) {
	m.flowRetirePermitBeforeClaimTestHook = hook
}

// SetFlowRetirePermitAcceptedTestHook installs (or, with nil, removes) a test-only hook that runs
// after RetireFlowWithPermit won its shared FlowRetirePermitGate.Claim and before it marks the
// flow detached. Production never sets it. It is the counterpart of the DNS owner's
// SetMemoryCachePermitAcceptedTestHook and exists to prove that a permit claimed first commits
// the action even if a later revoke/store arrives before the remaining owner-side mutation.
func (m *ConnectionManager) SetFlowRetirePermitAcceptedTestHook(hook func()) {
	m.flowRetirePermitAcceptedTestHook = hook
}

func (m *ConnectionManager) retireFlow(id, generation uint64, permit *adapter.FlowRetirePermit) adapter.FlowRetireReceipt {
	receipt := adapter.FlowRetireReceipt{FlowID: id, Generation: generation, Status: adapter.FlowRetireStale}
	now := time.Now()
	grace := m.drainGrace()

	m.access.Lock()
	if permit != nil {
		if permit.Instance == 0 || permit.PermissionVersion == 0 ||
			permit.Level != uint8(resourceguard.LevelCritical) ||
			permit.OwnerID != m.ownerInstanceID() ||
			permit.FlowID != id || permit.Generation != generation {
			m.access.Unlock()
			receipt.Status = adapter.FlowRetireNotPermitted
			return receipt
		}
	}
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
	if permit == nil || !permit.AllowActive {
		idle, idleKnown := state.idleFor(now)
		if !idleKnown || idle < grace {
			m.access.Unlock()
			receipt.Status = adapter.FlowRetireNotIdle
			return receipt
		}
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
	if permit != nil && !m.flowRetirePermitGate.Claim(*permit) {
		// Revocation/newer grant won the atomic boundary before this action claimed it: nothing
		// changed. If Claim won instead, we proceed to detach under the same held locks; a later
		// revoke cannot undo an action already claimed.
		state.copyAccess.Unlock()
		m.access.Unlock()
		receipt.Status = adapter.FlowRetireNotPermitted
		return receipt
	}
	if permit != nil && m.flowRetirePermitAcceptedTestHook != nil {
		m.flowRetirePermitAcceptedTestHook()
	}
	state.detached = true
	m.captureCopyOwnersLocked(state, batch)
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
	manager *ConnectionManager
	owner   *copyOwner
	state   *managedConnState
	granted bool
	buffers int64
}

// copyGrownBufferEstimateBytes is the same ~64 KiB unit the growth budget and
// estimateFlowCopyBytes document. It is an estimate unit, not a measured allocation.
const copyGrownBufferEstimateBytes = 64 * 1024

// observeFlowGrowth attributes the enlarged-buffer units a copy direction was granted to its flow
// AND to the manager's bounded copy ledger. The state.copyAccess lock is the same one capture and
// detach use: a detach either transfers the pre-growth estimate before this grant adds the delta
// to the detached bucket, or it transfers the grown estimate after. No delta can be counted twice
// or lost between the two ledgers.
func (m *ConnectionManager) observeFlowGrowth(owner *copyOwner, state *managedConnState, budget *resourceguard.GrowthBudget, plan growthPlan, weight func() int) (bufio.IncreaseBufferPermit, *flowGrowthObservation) {
	observation := &flowGrowthObservation{manager: m, owner: owner, state: state}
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
			state.copyAccess.Lock()
			var oldEstimate int64
			if owner != nil {
				oldEstimate = owner.estimateBytes
				owner.estimateBytes = observation.buffers * copyGrownBufferEstimateBytes
			}
			state.copyGrownDirections.Add(1)
			state.copyGrownBuffers.Add(observation.buffers)
			m.copyDiagnosticsAccess.Lock()
			diagnostics := &m.copyDiagnostics
			diagnostics.growthGrants++
			diagnostics.growthBuffers += uint64(observation.buffers)
			diagnostics.growthCurrentDirections++
			diagnostics.growthCurrentBuffers += observation.buffers
			if owner != nil {
				delta := owner.estimateBytes - oldEstimate
				switch {
				case owner.state == nil:
					diagnostics.unattributedEstimate += delta
				case owner.detached:
					diagnostics.detachedEstimate += delta
				default:
					diagnostics.attachedEstimate += delta
				}
			}
			diagnostics.recordPeaksLocked()
			m.copyDiagnosticsAccess.Unlock()
			state.copyAccess.Unlock()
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
	o.state.copyAccess.Lock()
	if o.manager != nil {
		o.manager.copyDiagnosticsAccess.Lock()
		diagnostics := &o.manager.copyDiagnostics
		diagnostics.growthCurrentDirections--
		diagnostics.growthCurrentBuffers -= o.buffers
		if o.owner != nil {
			oldEstimate := o.owner.estimateBytes
			o.owner.estimateBytes = o.owner.baseEstimateBytes
			delta := o.owner.estimateBytes - oldEstimate
			switch {
			case o.owner.state == nil:
				diagnostics.unattributedEstimate += delta
			case o.owner.detached:
				diagnostics.detachedEstimate += delta
			default:
				diagnostics.attachedEstimate += delta
			}
		}
		o.manager.copyDiagnosticsAccess.Unlock()
	}
	o.state.copyGrownDirections.Add(-1)
	o.state.copyGrownBuffers.Add(-o.buffers)
	o.state.copyAccess.Unlock()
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
