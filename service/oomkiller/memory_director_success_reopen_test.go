package oomkiller

// "Reclaim -> business rebuild -> reclaim again" check for the DNS MemoryDirector path.
//
// A positive Flow/DNS receipt may re-open the same condition when the offered declaration
// changed (reopenAfterPositiveReleaseLocked). Does that let a successful trim be undone by
// the cache rebuilding itself and then loop?
//
// Source proof: DNS TrimMemoryCache lowers the owner's EFFECTIVE byte limit to the target
// (Client.trimMemoryCacheLocked: budget.setLimit(targetBytes)); the limit is only raised by
// RestoreMemoryCacheBudget, which the director queues only after pressure leaves Triggered.
// A trim to target 0 therefore stops new entries from being admitted (budget.Reserve refuses
// over-limit charges); the cache cannot rebuild within that Triggered episode. This test
// drives that real ledger through the real director step/executor and then attempts a real
// DNS lookup fill: UsedBytes must stay 0 and the budget must report a refused admission.

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMemoryDirectorDNSTrimmedLimitStopsCacheRebuildLoop(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 1)
	observer := newMemoryDiagnosticObserver(nil)
	host.adaptiveTimer.diagnostics.Store(observer)
	timer := host.adaptiveTimer
	before := host.router.MemoryCacheStats()
	require.Greater(t, before.UsedBytes, int64(0))
	require.Less(t, before.UsedBytes, int64(memoryDirectorDNSCacheMinStepBytes))

	// Band trim: the quantum floor asks for the whole small ledger (target 0).
	decision := memoryDirectorGateOpenStep(t, timer, 39<<20, before)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	require.Zero(t, decision.Action.TargetBytes)
	host.waitDirectorExecuted(t)

	after := host.router.MemoryCacheStats()
	require.Zero(t, after.UsedBytes)
	require.Zero(t, after.LimitBytes, "the trim lowered the real owner byte limit to the requested target 0")
	require.GreaterOrEqual(t, after.Refused, before.Refused)

	// The next step consumes the receipt; the ledger is empty so no further action.
	next := memoryDirectorGateOpenStep(t, timer, 39<<20, after)
	require.True(t, next.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, next.Outcome)
	require.NotEqual(t, MemoryDirectorDecisionAction, next.Kind)

	// The business performs a real DNS lookup now. It must not be admitted to the cache:
	// the effective limit is still 0, so the charge is refused and the bytes stay zero.
	require.NoError(t, host.fillCache(t, 1))
	refilled := host.router.MemoryCacheStats()
	require.Zero(t, refilled.UsedBytes, "the trimmed effective limit stops cache rebuild during the Triggered episode")
	require.Greater(t, refilled.Refused, after.Refused,
		"the real cache budget must record the refused admission instead of silently re-growing")
	require.Zero(t, refilled.LimitBytes)

	// The same observation again: there is no candidate to re-select, so the success-reopen
	// path cannot spin a reclaim -> rebuild -> reclaim cycle.
	again := memoryDirectorGateOpenStep(t, timer, 39<<20, refilled)
	require.NotEqual(t, MemoryDirectorDecisionAction, again.Kind)
	require.Equal(t, MemoryDirectorOutcomeNone, again.Outcome)
}
