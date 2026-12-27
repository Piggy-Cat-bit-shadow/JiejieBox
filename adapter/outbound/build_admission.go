package outbound

// Admission for heavy builds against the SAME residency budget the C-06 sweep enforces.
//
// A deferred expansion is counted after it publishes. A heavy endpoint that is still building is
// invisible to that inventory: its Device is nil until publish, so a burst of concurrent first
// builds or rebuilds can create any number of devices before the next sweep. This file closes that
// gap without a second budget: the outbound Manager remains the single owner of policy, inventory
// and eviction, and a build holds a reservation in the same per-unit/global/byte arithmetic until
// it publishes, fails, is cancelled or is closed.

import (
	"context"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
)

var _ adapter.HeavyExpansionBuildAdmission = (*Manager)(nil)

// buildAdmissionPoll bounds how long an admission waiter can take to notice a resident becoming
// idle after its last use ended. A use release is transport-local and has no manager callback; the
// event-driven wake channel still carries reservation ends and sweep evictions immediately.
const buildAdmissionPoll = 20 * time.Millisecond

// signalBuildWaitersLocked wakes every admission waiter. Caller holds state.access.
func (state *deferredReclaimState) signalBuildWaitersLocked() {
	if state.buildWake != nil {
		close(state.buildWake)
		state.buildWake = nil
	}
}

func (m *Manager) buildWakeChannel() <-chan struct{} {
	state := &m.deferredReclaim
	state.access.Lock()
	defer state.access.Unlock()
	if state.buildWake == nil {
		state.buildWake = make(chan struct{})
	}
	return state.buildWake
}

// heavyBuildPolicy returns the SAME pressure-shrunk policy the sweep would apply to a build made
// now. It is the owner's policy, not a parallel setting.
func (m *Manager) heavyBuildPolicy(ctx context.Context) (DeferredReclaimPolicy, bool) {
	state := &m.deferredReclaim
	state.access.Lock()
	enabled := state.enabled
	policy := state.policy
	pressure := state.pressure
	state.access.Unlock()
	if !enabled {
		return policy, false
	}
	level := resourceguard.LevelNormal
	if pressure != nil {
		level = pressure(ctx)
	} else {
		level = deferredReclaimPressureLevel(ctx)
	}
	return policy.pressurized(level), true
}

func expansionEstimateForAdmission(policy DeferredReclaimPolicy, observation ExpansionObservation) int64 {
	estimated := observation.EstimatedBytes
	if estimated <= 0 {
		estimated = policy.AssumedExpansionBytes
	}
	if estimated < 0 {
		return 0
	}
	return estimated
}

func (m *Manager) expansionInventory(ctx context.Context, policy DeferredReclaimPolicy) (perUnit map[ResidencyUnit]int, total int, totalBytes int64) {
	perUnit = make(map[ResidencyUnit]int, 2)
	for _, object := range m.deferredExpansionCandidates(ctx) {
		deferred, isDeferred := object.(DeferredExpansion)
		if !isDeferred {
			continue
		}
		observation := deferred.ExpansionObservation()
		if !observation.Expanded {
			continue
		}
		perUnit[observation.Unit]++
		total++
		totalBytes += expansionEstimateForAdmission(policy, observation)
	}
	return perUnit, total, totalBytes
}

func expansionAdmissionBounded(policy DeferredReclaimPolicy, unit ResidencyUnit) bool {
	if cap, hasCap := policy.unitCap(unit); hasCap && cap >= 0 {
		return true
	}
	return policy.MaxExpanded > 0 || policy.MaxBytes > 0
}

// tryReserveHeavyBuild adds one reservation only when the inventory plus the currently reserved
// builds has room. buildDecision excludes a concurrent reservation from the same snapshot; a
// successful publisher cannot drop its reservation during the snapshot because Release takes this
// same lock, so a publish is either still represented by its reservation or already counted as a
// published expansion. A stale inventory can only over-count (an idle resident just evicted), never
// admit past the cap.
func (m *Manager) tryReserveHeavyBuild(ctx context.Context, policy DeferredReclaimPolicy) (granted bool, held bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	if !expansionAdmissionBounded(policy, ResidencyUnitHeavy) {
		return true, false, nil
	}
	state := &m.deferredReclaim
	state.buildDecision.Lock()
	defer state.buildDecision.Unlock()
	perUnit, total, totalBytes := m.expansionInventory(ctx, policy)
	state.access.Lock()
	defer state.access.Unlock()
	// The inventory snapshot can run for a while (it asks every published object). Cancellation
	// while it was running must not turn into a reservation: recheck under the same lock that
	// guards the increment, before any counter moves.
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	reserved := state.buildReserved
	reservedTotal := 0
	for _, count := range reserved {
		reservedTotal += count
	}
	if cap, hasCap := policy.unitCap(ResidencyUnitHeavy); hasCap && cap >= 0 {
		if perUnit[ResidencyUnitHeavy]+reserved[ResidencyUnitHeavy] >= cap {
			return false, false, nil
		}
	}
	if policy.MaxExpanded > 0 && total+reservedTotal >= policy.MaxExpanded {
		return false, false, nil
	}
	if policy.MaxBytes > 0 {
		reservedBytes := int64(reservedTotal) * policy.AssumedExpansionBytes
		buildBytes := policy.AssumedExpansionBytes
		if buildBytes < 0 {
			buildBytes = 0
		}
		if totalBytes+reservedBytes+buildBytes > policy.MaxBytes {
			return false, false, nil
		}
	}
	if state.buildReserved == nil {
		state.buildReserved = make(map[ResidencyUnit]int, 2)
	}
	state.buildReserved[ResidencyUnitHeavy]++
	return true, true, nil
}

func (m *Manager) releaseHeavyBuildReservation() {
	state := &m.deferredReclaim
	state.buildDecision.Lock()
	state.access.Lock()
	if state.buildReserved[ResidencyUnitHeavy] > 0 {
		state.buildReserved[ResidencyUnitHeavy]--
		if state.buildReserved[ResidencyUnitHeavy] == 0 {
			delete(state.buildReserved, ResidencyUnitHeavy)
		}
	}
	state.signalBuildWaitersLocked()
	state.access.Unlock()
	state.buildDecision.Unlock()
}

// AcquireHeavyExpansionBuild admits one heavy build against the owner's existing policy. It
// returns an idempotent release that the caller MUST call when the build publishes or stops for
// any reason. With reclamation disabled or no count/byte bound for the unit it is a no-op.
//
// When the inventory is full the waiter asks the EXISTING sweep for one pending reservation-free
// demand (so idle Published residents can be evicted in LRU/per-unit order), then waits for a
// reservation end, sweep eviction or the bounded poll that notices a use ending. Nothing is built
// and no lock is held while waiting; cancellation is the caller's ctx.
func (m *Manager) AcquireHeavyExpansionBuild(ctx context.Context) (func(), error) {
	if m == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		policy, enabled := m.heavyBuildPolicy(ctx)
		if !enabled {
			return func() {}, nil
		}
		granted, held, reserveErr := m.tryReserveHeavyBuild(ctx, policy)
		if reserveErr != nil {
			return nil, reserveErr
		}
		if granted {
			if !held {
				return func() {}, nil
			}
			var once sync.Once
			return func() {
				once.Do(func() { m.releaseHeavyBuildReservation() })
			}, nil
		}
		wake := m.buildWakeChannel()
		result := m.reclaimDeferredExpansions(ctx, ReclaimCauseBudget, 1)
		if result.Evicted > 0 {
			continue
		}
		timer := time.NewTimer(buildAdmissionPoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}
