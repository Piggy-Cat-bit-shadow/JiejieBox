package oomkiller

// Two scheduler boundaries the user identified after the first closure audit:
//
//   A. idleCooldownUntil is the LEGACY idle ladder's self-repeat cooldown. A legacy idle
//      low-yield pass used to renew it (30 s) and thereby renew the Director's own gate, even
//      though the Director candidate (DNS/TUN/flow) is independent of the legacy ladder. The
//      Director keeps its own crisis cooldown and the planner's per-candidate cooldown; the two
//      cooldowns are not the same safety property.
//   B. A pending flow return (copy owners / disposal still unwinding, <=30 s) used to suppress
//      ALL candidates. Only a retire-flow candidate depends on that old flow's completion; the
//      DNS and TUN candidates keep their own generation/permit/ledger checks.
//
// These first pin the gate-level separation and then the real host-fixture selection.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDirectorGateIgnoresLegacyIdleCooldownButKeepsCrisisCooldown(t *testing.T) {
	now := time.Unix(1800002000, 0).UTC()
	timer := &adaptiveTimer{timerConfig: timerConfig{policyMode: policyModeNetworkExtension}}
	timer.lastRelease = now.Add(-2 * defaultReleaseInterval)
	timer.idleCooldownUntil = now.Add(defaultIdleCooldown)

	require.True(t, timer.memoryDirectorCanOfferLocked(pressureStateTriggered, false, now),
		"a legacy idle low-yield cooldown protects the legacy idle ladder, not the Director gate")

	// The Director's own crisis cooldown still blocks; a measured rebound is still the exception.
	timer.memoryDirectorCrisisCompleted = true
	timer.memoryDirectorCrisisBaselineValid = true
	timer.memoryDirectorCrisisCooldownUntil = now.Add(defaultIdleCooldown)
	require.False(t, timer.memoryDirectorCanOfferLocked(pressureStateTriggered, false, now),
		"the crisis completion cooldown must still block the Director without new evidence")
	timer.memoryDirectorCrisisRebound = true
	require.True(t, timer.memoryDirectorCanOfferLocked(pressureStateTriggered, false, now),
		"a measured crisis rebound remains the existing exception to the crisis cooldown")
}

func TestDirectorOffersDNSCandidateInsideLegacyIdleCooldownAfterCrisisCooldown(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(41)
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)

	timer.access.Lock()
	idleCooldown := timer.idleCooldownUntil
	now := timer.clockNow()
	timer.access.Unlock()
	require.True(t, now.Before(idleCooldown), "the legacy idle low-yield pass set its self-repeat cooldown")

	// Only 2 s later (past the 1 s release interval, well inside the 30 s legacy cooldown) and
	// with the crisis cooldown already expired, a fresh 46 MiB sample makes the real DNS holder
	// a candidate again. The legacy idle cooldown must no longer reset this gate to 30 s.
	host.advance(2 * time.Second)
	host.setUsage(46)
	host.pollStable()
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
}

func TestDirectorOffersIndependentDNSCandidateWhileFlowReturnPending(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)

	// Install the same pending-return shape a real accepted flow retirement leaves behind:
	// copy owners still outstanding and disposal not yet observed, with the 30 s deadline.
	batch := newM16CopyOwnerBatch(2)
	disposal := make(chan struct{})
	now := timer.clockNow()
	pending := &memoryDirectorFlowReturn{
		ActionID:             "pending-flow-return",
		CandidateID:          "route-flow:1:1:1",
		AcceptedAt:           now,
		Deadline:             now.Add(memoryDirectorFlowReturnTimeout),
		State:                memoryDirectorFlowReturnStateReleasePending,
		CopyOwnersTotal:      batch.Total(),
		BeforeFootprintBytes: 45 * 1024 * 1024,
		copyOwners:           batch,
		disposalDone:         disposal,
	}
	timer.access.Lock()
	timer.memoryDirectorFlowReturns = append(timer.memoryDirectorFlowReturns, pending)
	timer.access.Unlock()

	host.pollStable()
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind,
		"an unresolved flow return must not suppress an independent DNS candidate")
	require.NotNil(t, timer.memoryDirectorPendingFlowReturnLocked(),
		"the flow return is still pending; only the flow candidate is withheld")
}
