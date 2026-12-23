package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// Regression for M16 §1: a real memory director selects a TUN trim, the real owner accepts the
// directive but the engine never supplies its terminal receipt. The receipt timeout must release
// the single executor immediately (not only after a future engine receipt), and stop must return
// without that receipt. The cancelled owner wait is not a successful trim and emits no new
// directive; a late terminal receipt also cannot credit or re-run the timed-out action.
func TestMemoryDirectorTUNNoReceiptReleasesExecutorAndStopBounded(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newMemoryDirectorTUNTestControl()
	control.autoComplete = false
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return len(control.trimDirectives()) == 1 }, time.Second, time.Millisecond)
	directive := control.trimDirectives()[0]
	actionID := directive.TrimActionID

	// Advance past the planner's 30 s receipt deadline. The real scheduler times out; its timeout
	// handoff must already have freed the executor (no engine receipt exists here).
	host.advance(31 * time.Second)
	host.poll()
	report := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorOutcomeTimedOut, report.LastDecision.Outcome)
	require.True(t, timer.executorIdle(), "a timed-out receipt wait must not keep the only executor occupied")
	require.Len(t, control.trimDirectives(), 1, "timeout only wakes the waiter; it sends no engine rollback or repeat directive")
	require.Zero(t, timer.memoryDirector.CreditedBytes(), "timeout is not a successful trim")

	// The single executor is genuinely available for another, independent urgent request while
	// the old TUN trim is still unconfirmed (the owner keeps that resource exclusively blocked).
	actionsBefore := host.actions()
	timer.notifyPressure()
	require.Eventually(t, func() bool { return host.actions() > actionsBefore }, 3*time.Second, time.Millisecond,
		"the emergency pressure reclaim must run after the timed-out TUN waiter releases the executor")
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	require.Len(t, control.trimDirectives(), 1, "the independent urgent action must not re-run the unconfirmed TUN trim")

	stopped := make(chan struct{})
	go func() {
		timer.stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stop stayed blocked on a TUN owner that supplied no terminal receipt")
	}
	require.True(t, timer.executorIdle())

	// The real engine terminal arrives late, after both timeout and stop. It is evidence that the
	// engine acted, but not success for the old scheduler action and not authority for a new call.
	control.mu.Lock()
	control.results[actionID] = tun.TUNMemoryTrimReceipt{
		ActionID: actionID, DirectiveVersion: directive.Version, Executed: true, Reason: "trimmed-late",
		ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()
	require.Len(t, control.trimDirectives(), 1, "a late receipt must never replay the action or emit a duplicate directive")
	require.Zero(t, timer.memoryDirector.CreditedBytes())
}

// Stop itself, even without a preceding timeout poll, must be able to withdraw an outstanding
// receipt wait. Revoke still only removes unclaimed authorization; the explicit wake is what
// releases a waiter whose trim already won the owner claim.
func TestMemoryDirectorTUNStopWithOutstandingReceiptWaitIsBounded(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newMemoryDirectorTUNTestControl()
	control.autoComplete = false
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return len(control.trimDirectives()) == 1 }, time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return memoryDirectorTUNAwaitActive(timer) }, time.Second, time.Millisecond,
		"the owner wait must be in flight before stop")
	directive := control.trimDirectives()[0]

	stopped := make(chan struct{})
	go func() {
		timer.stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not wake an already-claimed TUN receipt wait")
	}
	require.True(t, timer.executorIdle())
	require.Len(t, control.trimDirectives(), 1)
	require.Zero(t, timer.memoryDirector.CreditedBytes())

	control.mu.Lock()
	control.results[directive.TrimActionID] = tun.TUNMemoryTrimReceipt{
		ActionID: directive.TrimActionID, DirectiveVersion: directive.Version, Executed: true, Reason: "trimmed-late",
	}
	control.mu.Unlock()
	require.Len(t, control.trimDirectives(), 1)
	require.Zero(t, timer.memoryDirector.CreditedBytes())
}

// M16 reply2 §1: before the Director's 30 s receipt deadline, a system pressure notification
// must not remain queued behind the TUN owner's receipt wait. The executor dispatches the TUN
// action and hands its still-unconfirmed wait off; the same executor then runs the urgent
// pressure reclaim while the owner keeps the old TUN action exclusively outstanding. When the
// real terminal receipt finally arrives it settles only that old action, never emits another
// directive, and earns the old action's real credit.
func TestMemoryDirectorTUNUrgentPressureRunsBeforeReceiptAndLateReceiptSettlesOldAction(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newMemoryDirectorTUNTestControl()
	control.autoComplete = false
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return len(control.trimDirectives()) == 1 }, time.Second, time.Millisecond)
	directive := control.trimDirectives()[0]
	actionID := directive.TrimActionID
	report := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorDecisionAction, report.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, report.LastDecision.Action.Kind)
	oldActionID := report.LastDecision.ActionID
	beforeUrgent := host.actions()

	// The clock has not passed the receipt deadline; there is no TUN terminal receipt yet.
	// Let the system pressure callback arm the independent urgent reclaim.
	timer.notifyPressure()
	require.Eventually(t, func() bool { return host.actions() > beforeUrgent }, 600*time.Millisecond, time.Millisecond,
		"urgent pressure reclaim stayed queued behind an unexpired TUN receipt wait")
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond,
		"the executor did not return to idle after the urgent action")
	require.Len(t, control.trimDirectives(), 1, "the urgent action must not issue a second directive for the unconfirmed TUN")

	timer.access.Lock()
	pending, hasPending := timer.memoryDirector.PendingAction()
	timer.access.Unlock()
	require.True(t, hasPending, "the old TUN action remains the Director's single pending account")
	require.Equal(t, oldActionID, pending.ActionID)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, pending.Kind)

	// The real terminal receipt arrives before the Director deadline and only settles the old
	// TUN action. The detached waiter has not been cancelled and must deliver its true result.
	control.mu.Lock()
	control.results[actionID] = tun.TUNMemoryTrimReceipt{
		ActionID: actionID, DirectiveVersion: directive.Version, Executed: true,
		Reason: "trimmed-after-urgent-pressure", ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()
	waitMemoryDirectorTUNAwaitSettled(t, timer)
	require.Len(t, control.trimDirectives(), 1)
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	stillPending, stillHasPending := timer.memoryDirector.PendingAction()
	timer.access.Unlock()
	require.Len(t, receipts, 1, "only the old TUN action's real completion is recorded")
	require.Equal(t, oldActionID, receipts[0].ActionID)
	require.True(t, receipts[0].Executed)
	require.Equal(t, uint64(4096), receipts[0].ActualReleasedBytes)
	require.True(t, stillHasPending)
	require.Equal(t, oldActionID, stillPending.ActionID)

	// The next real timer observation consumes that old receipt as its pending completion and
	// credits its actual release. No new TUN action/directive is generated for the same account.
	host.poll()
	require.Len(t, control.trimDirectives(), 1)
	require.Greater(t, timer.memoryDirector.CreditedBytes(), uint64(0))
	finished := tunMemoryDirectorReport(t, timer)
	require.NotEqual(t, MemoryDirectorOutcomeTimedOut, finished.LastDecision.Outcome)
	require.NotEqual(t, MemoryDirectorOutcomeNotExecuted, finished.LastDecision.Outcome)

	stopped := make(chan struct{})
	go func() {
		timer.stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stop was not bounded after the urgent action and old TUN receipt")
	}
}

// armMemoryDirectorTUNReceiptTest selects one real TUN action and leaves its owner receipt
// outstanding, returning the captured selection clock's pending deadline. The caller decides
// whether the fake engine terminal arrives before or at/after that deadline.
func armMemoryDirectorTUNReceiptTest(t *testing.T) (*zeroIdleFixture, *adaptiveTimer, *memoryDirectorTUNTestControl, tun.TUNMemoryDirective, time.Time) {
	t.Helper()
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newMemoryDirectorTUNTestControl()
	control.autoComplete = false
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return len(control.trimDirectives()) == 1 }, time.Second, time.Millisecond)
	timer.access.Lock()
	deadline, hasDeadline := timer.memoryDirector.PendingDeadline()
	timer.access.Unlock()
	require.True(t, hasDeadline)
	directive := control.trimDirectives()[0]
	return host, timer, control, directive, deadline
}

func TestMemoryDirectorTUNReceiptBeforeDeadlineStillCredits(t *testing.T) {
	host, timer, control, directive, deadline := armMemoryDirectorTUNReceiptTest(t)
	host.advance(10 * time.Second)
	control.mu.Lock()
	control.results[directive.TrimActionID] = tun.TUNMemoryTrimReceipt{
		ActionID: directive.TrimActionID, DirectiveVersion: directive.Version, Executed: true,
		Reason: "trimmed-in-time", ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()
	waitMemoryDirectorTUNAwaitSettled(t, timer)

	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	pending, pendingNow := timer.memoryDirector.PendingAction()
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, directive.TrimActionID, receipts[0].TUNReceipt.ActionID)
	require.False(t, receipts[0].ReceivedAt.IsZero(), "timer completion must stamp actual arrival with the injected clock")
	require.True(t, receipts[0].ReceivedAt.Before(deadline))
	require.True(t, pendingNow, "callback alone does not consume pending before the next observation")
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, pending.Kind)

	host.poll()
	report := tunMemoryDirectorReport(t, timer)
	require.True(t, report.LastDecision.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomePartial, report.LastDecision.Outcome)
	require.Greater(t, report.CreditedBytes, uint64(0))
	require.Empty(t, report.LastDecision.LateReceipts)
	timer.stop()
}

// M16 reply3 §2: a real engine receipt generated after the 30 s deadline but delivered to the
// scheduler BEFORE the next poll must not win because receipt-first ordering runs before timeout.
// The arrival time on the receipt (injected timer clock) says it is late: preserve its execution
// fact once, record time-out/no benefit, and keep credit at zero. Delivering the same fact again
// cannot duplicate or retroactively credit it.
func TestMemoryDirectorTUNReceiptAfterDeadlineBeforePollIsLateFactOnly(t *testing.T) {
	host, timer, control, directive, deadline := armMemoryDirectorTUNReceiptTest(t)
	actionID := directive.TrimActionID
	host.advance(31 * time.Second) // at least one second past the scheduler deadline; no timeout poll yet
	control.mu.Lock()
	control.results[actionID] = tun.TUNMemoryTrimReceipt{
		ActionID: actionID, DirectiveVersion: directive.Version, Executed: true,
		Reason: "late-trimmed", ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()
	waitMemoryDirectorTUNAwaitSettled(t, timer)

	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.Equal(t, actionID, receipts[0].TUNReceipt.ActionID)
	require.True(t, receipts[0].Executed)
	require.Equal(t, uint64(4096), receipts[0].ActualReleasedBytes)
	require.True(t, !receipts[0].ReceivedAt.Before(deadline), "the real receipt arrived at/after the pending deadline")
	arrivedAt := receipts[0].ReceivedAt

	host.poll()
	report := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorOutcomeTimedOut, report.LastDecision.Outcome)
	require.False(t, report.LastDecision.ReceiptApplied, "a late receipt cannot consume the pending action")
	require.NotEqual(t, MemoryDirectorOutcomePartial, report.LastDecision.Outcome)
	require.Zero(t, report.CreditedBytes)
	require.Zero(t, report.LastDecision.CreditedBytes)
	require.Zero(t, report.LastDecision.RemainingEstimateBytes)
	require.Len(t, report.LastDecision.LateReceipts, 1, "the real execution fact is still preserved")
	fact := report.LastDecision.LateReceipts[0]
	require.Equal(t, actionID, fact.TUNReceipt.ActionID)
	require.True(t, fact.Executed)
	require.Equal(t, uint64(4096), fact.ActualReleasedBytes)
	require.Equal(t, arrivedAt, fact.ReceivedAt)
	require.Len(t, control.trimDirectives(), 1, "late fact must not repeat execution")

	// Re-delivering the identical late fact cannot create a second fact or credit. It is simply
	// an ignored duplicate for already-recorded deadline evidence.
	timer.access.Lock()
	timer.memoryDirectorReceipts = append(timer.memoryDirectorReceipts, fact)
	timer.access.Unlock()
	host.poll()
	afterDuplicate := tunMemoryDirectorReport(t, timer)
	require.Zero(t, afterDuplicate.CreditedBytes)
	require.Empty(t, afterDuplicate.LastDecision.LateReceipts)
	require.Equal(t, 1, afterDuplicate.LastDecision.IgnoredReceipts)
	lateFacts := 0
	for _, decision := range afterDuplicate.Decisions {
		lateFacts += len(decision.LateReceipts)
	}
	require.Equal(t, 1, lateFacts, "the same late execution fact is recorded exactly once")
	require.Len(t, control.trimDirectives(), 1)
	timer.stop()
}
