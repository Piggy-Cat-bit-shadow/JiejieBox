package oomkiller

// M15 DNS execution-permit contract tests. A permit carries the scheduler instance, a globally
// ordered permission version, the pressure level/authority version and the DNS resource
// generations. The owner checks it, plus the current generations and operation level, inside the
// same cache-owner critical section as the limit/entry mutation; a revocation is a lock-free
// atomic publish, no timer/Authority lock is taken around the owner call.
//
// Covered here with the real DNS Router/Client/cache and the real adaptiveTimer/queue/executor:
//   1. restore at 33 MiB passes the timer checks, is held at the owner-call seam, pressure rises
//      to 46/Critical (new permit published), release -> owner returns permission-revoked:
//      limit/used/entries unchanged, no credit, receipt recorded as not executed;
//   2. trim at 46 is held the same way, pressure falls to 33/Armed -> trim owner returns
//      permission-revoked: no entry/limit change, no credit;
//   3. owner already accepted the permit (owner-lock seam in the real Router): a revocation
//      published afterwards is too late, the real trim result is recorded and credited, and the
//      next poll at 33 re-measures the lowered budget and restores normally.
// Existing H1/generation tests keep their old fixture path and still pass unchanged.

import (
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// newPermitAwareMemoryDirectorHostFixture wires the production optional permit capability in
// addition to the old callbacks. runDirectorReclaim/Restore prefer the permit callbacks when set.
func newPermitAwareMemoryDirectorHostFixture(t *testing.T, initialEntries int) *memoryDirectorHostFixture {
	t.Helper()
	host := newMemoryDirectorHostFixture(t, initialEntries)
	timer := host.adaptiveTimer
	timer.memoryDirectorDNSPublishPermit = host.router.PublishMemoryCachePermit
	timer.memoryDirectorDNSRevokePermit = host.router.RevokeMemoryCachePermit
	timer.memoryDirectorDNSTrimPermit = host.router.TrimMemoryCacheWithPermit
	timer.memoryDirectorDNSRestorePermit = host.router.RestoreMemoryCacheBudgetWithPermit
	return host
}

func TestMemoryDirectorWiringM15RestoreRevokedByCriticalReturn(t *testing.T) {
	host := newPermitAwareMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024))
	require.Equal(t, initial.ConfiguredLimitBytes, initial.LimitBytes)

	// ---- real Critical DNS trim first (same H1 flow), leaving a lowered limit -----------
	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, selected.LastDecision.Action.Kind)
	host.waitDirectorExecuted(t)
	afterTrim := host.router.MemoryCacheStats()
	require.Less(t, afterTrim.LimitBytes, afterTrim.ConfiguredLimitBytes)
	require.Greater(t, afterTrim.UsedBytes, int64(0))

	// ---- 33 MiB polls Armed and queues the restore; hold it at the owner-call seam -----
	realRestore := timer.memoryDirectorDNSRestorePermit
	require.NotNil(t, realRestore)
	entered := make(chan struct{})
	release := make(chan struct{})
	timer.memoryDirectorDNSRestorePermit = func(permit adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt {
		close(entered)
		<-release
		return realRestore(permit)
	}

	host.setUsage(33)
	host.pollStable()
	require.Equal(t, pressureStateArmed, timer.state)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the restore request never reached its owner-call seam")
	}
	beforeRevoke := host.router.MemoryCacheStats()
	require.Equal(t, afterTrim.LimitBytes, beforeRevoke.LimitBytes)
	require.Equal(t, afterTrim.UsedBytes, beforeRevoke.UsedBytes)
	creditedBefore := timer.memoryDirector.CreditedBytes()

	// ---- 46 MiB / Critical while the old restore is suspended --------------------------
	host.setUsage(46)
	host.pollStable()
	require.Equal(t, pressureStateTriggered, timer.state)

	// Release the suspended restore: its old Armed permit is not the current Critical permit.
	close(release)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	after := host.router.MemoryCacheStats()
	require.Equal(t, beforeRevoke.LimitBytes, after.LimitBytes,
		"the revoked restore must not raise the DNS limit")
	require.Equal(t, beforeRevoke.UsedBytes, after.UsedBytes)
	require.Equal(t, beforeRevoke.ExactEntries, after.ExactEntries)
	require.Equal(t, creditedBefore, timer.memoryDirector.CreditedBytes(),
		"a refused restore is not a release and earns no credit")

	report := host.report(t)
	var restoreReceipt *adapter.MemoryCacheTrimReceipt
	sawStarted := false
	for _, event := range memoryDirectorRestoreEvents(report) {
		switch event.Event {
		case "restore-started":
			sawStarted = true
		case "restore-completed":
			restoreReceipt = event.RestoreReceipt
		}
	}
	require.True(t, sawStarted, "the restore must have passed the timer checks before being suspended")
	require.NotNil(t, restoreReceipt, "the owner's refusal receipt must be recorded")
	require.False(t, restoreReceipt.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonPermissionRevoked, restoreReceipt.Reason)
}

func TestMemoryDirectorWiringM15TrimRevokedByFallingLevel(t *testing.T) {
	host := newPermitAwareMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024))
	require.Equal(t, initial.ConfiguredLimitBytes, initial.LimitBytes)

	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	// Park at the owner-call seam AFTER the timer checks (so only the owner permit gate can
	// prevent the old-generation eviction when pressure falls while this call is suspended).
	realTrim := timer.memoryDirectorDNSTrimPermit
	require.NotNil(t, realTrim)
	entered := make(chan struct{})
	release := make(chan struct{})
	timer.memoryDirectorDNSTrimPermit = func(targetBytes int64, permit adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt {
		close(entered)
		<-release
		return realTrim(targetBytes, permit)
	}

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	firstActionID := selected.LastDecision.ActionID
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the director trim never reached its owner-call seam")
	}

	// ---- 46 -> 33: Triggered -> Armed; real poll publishes the new Armed permit and cancels
	// the planner pending action while the old owner call is still suspended.
	host.setUsage(33)
	host.pollStable()
	require.Equal(t, pressureStateArmed, timer.state)
	falling := host.report(t)
	require.Equal(t, MemoryDirectorOutcomeCancelled, falling.LastDecision.Outcome)
	require.Equal(t, firstActionID, falling.LastDecision.ActionID)

	close(release)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)

	after := host.router.MemoryCacheStats()
	require.Equal(t, initial.UsedBytes, after.UsedBytes, "the revoked trim must not evict")
	require.Equal(t, initial.ExactEntries, after.ExactEntries)
	require.Equal(t, initial.LimitBytes, after.LimitBytes, "the revoked trim must not lower the limit")
	require.Zero(t, timer.memoryDirector.CreditedBytes())

	report := host.report(t)
	completed := false
	for _, event := range memoryDirectorEventsFor(report, firstActionID) {
		if event.Event == "completed" {
			completed = true
			require.Equal(t, MemoryDirectorOutcomeNotExecuted, event.Outcome)
			require.Contains(t, event.Reason, "reason="+adapter.MemoryCacheTrimReasonPermissionRevoked)
		}
	}
	require.True(t, completed, "the owner's permission-revoked receipt must be recorded as completed/not-executed")
}

func TestMemoryDirectorWiringM15StartedThenRevokedRecordsRealResultAndRemeasures(t *testing.T) {
	host := newPermitAwareMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024))
	require.Equal(t, initial.ConfiguredLimitBytes, initial.LimitBytes)

	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	host.router.SetMemoryCachePermitAcceptedTestHook(func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	})
	defer host.router.SetMemoryCachePermitAcceptedTestHook(nil)

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the director trim never passed the owner's permit gates")
	}

	// The owner has already started (it holds its locks and is past the permit check). Revoke
	// with the same lock-free atomic Publish the scheduler uses; this must not undo the action.
	timer.access.Lock()
	currentPermit := timer.memoryDirectorPermit
	timer.access.Unlock()
	require.NotZero(t, currentPermit.Instance, "the production timer must assign its instance identity")
	require.NotZero(t, currentPermit.PermissionVersion)
	require.Equal(t, uint8(resourceguard.LevelCritical), currentPermit.Level)
	require.Equal(t, uint64(7), currentPermit.AuthorityVersion)
	require.Equal(t, initial.PolicyGeneration, currentPermit.PolicyGeneration)
	require.Equal(t, initial.NetworkGeneration, currentPermit.NetworkGeneration)
	revokedPermit := currentPermit
	revokedPermit.PermissionVersion = memoryDirectorPermitSequence.Add(1)
	revokedPermit.Level = uint8(resourceguard.LevelArmed)
	host.router.PublishMemoryCachePermit(revokedPermit)

	close(release)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	host.router.SetMemoryCachePermitAcceptedTestHook(nil)

	// The real result stands: real entries evicted, limit lowered, no ledger drift.
	afterTrim := host.router.MemoryCacheStats()
	require.Less(t, afterTrim.UsedBytes, initial.UsedBytes)
	require.Less(t, afterTrim.LimitBytes, afterTrim.ConfiguredLimitBytes)
	require.Greater(t, afterTrim.UsedBytes, int64(0))
	require.Zero(t, afterTrim.ExcessReleases)

	// Next poll at 33: the real trim receipt is applied/credited, the budget is re-measured and
	// the ordinary restore path is re-authorized by a fresh Armed permit and succeeds.
	host.setUsage(33)
	host.pollStable()
	applied := host.report(t)
	require.True(t, applied.LastDecision.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, applied.LastDecision.Outcome)
	expectedCredit := uint64(initial.UsedBytes - afterTrim.UsedBytes)
	require.Equal(t, expectedCredit, applied.LastDecision.CreditedBytes)
	require.Equal(t, expectedCredit, timer.memoryDirector.CreditedBytes())
	timer.access.Lock()
	refreshedPermit := timer.memoryDirectorPermit
	timer.access.Unlock()
	require.Equal(t, currentPermit.Instance, refreshedPermit.Instance)
	require.Equal(t, uint8(resourceguard.LevelArmed), refreshedPermit.Level)
	require.Greater(t, refreshedPermit.PermissionVersion, currentPermit.PermissionVersion,
		"the falling poll must publish a new permission version")

	restoredReport := memoryDirectorWaitRestore(t, host)
	var restoreReceipt *adapter.MemoryCacheTrimReceipt
	for _, event := range memoryDirectorRestoreEvents(restoredReport) {
		if event.Event == "restore-completed" {
			restoreReceipt = event.RestoreReceipt
		}
	}
	require.NotNil(t, restoreReceipt)
	require.True(t, restoreReceipt.Executed)
	require.Equal(t, adapter.MemoryCacheTrimReasonRestored, restoreReceipt.Reason)
	require.Equal(t, afterTrim.LimitBytes, restoreReceipt.LimitBefore)
	require.Equal(t, afterTrim.ConfiguredLimitBytes, restoreReceipt.LimitAfter)
	afterRestore := host.router.MemoryCacheStats()
	require.Equal(t, afterTrim.ConfiguredLimitBytes, afterRestore.LimitBytes)
	require.Equal(t, afterTrim.UsedBytes, afterRestore.UsedBytes)
	require.Equal(t, afterTrim.ExactEntries, afterRestore.ExactEntries)

	// Refill after the permit-aware restore still accepts and charges real new entries.
	require.NoError(t, host.fillCache(t, 24))
	filled := host.router.MemoryCacheStats()
	require.Greater(t, filled.UsedBytes, afterRestore.UsedBytes)
	require.Greater(t, filled.ExactEntries, afterRestore.ExactEntries)
	require.Equal(t, afterRestore.ConfiguredLimitBytes, filled.LimitBytes)
	host.pollStable()
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind,
		"the Armed band must not trim a refilled cache after the permit-aware restore")
}
