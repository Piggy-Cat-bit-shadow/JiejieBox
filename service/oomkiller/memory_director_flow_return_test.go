package oomkiller

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// m16CopyOwnerBatch is a controllable CopyOwnerBatch. It keeps the same Total/Remaining contract
// as the real route batch; the test changes Remaining at the exact moment the real owner would.
type m16CopyOwnerBatch struct {
	total     int
	remaining atomic.Int32
}

func newM16CopyOwnerBatch(total int) *m16CopyOwnerBatch {
	batch := &m16CopyOwnerBatch{total: total}
	batch.remaining.Store(int32(total))
	return batch
}

func (b *m16CopyOwnerBatch) Total() int     { return b.total }
func (b *m16CopyOwnerBatch) Remaining() int { return int(b.remaining.Load()) }

// m16FlowReturnOwner is a single-flow owner that returns a real FlowRetireReceipt carrying the
// test's copy-owner batch and disposal channel. The timer/planner/executor and permit gate around
// it are the production ones; only the owner storage is controlled by the test.
type m16FlowReturnOwner struct {
	mu           sync.Mutex
	observations []adapter.FlowObservation
	receipt      adapter.FlowRetireReceipt
	retireCalls  int
}

func (o *m16FlowReturnOwner) observationsFunc() []adapter.FlowObservation {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]adapter.FlowObservation(nil), o.observations...)
}

func (o *m16FlowReturnOwner) summaryFunc() adapter.FlowReclaimSummary {
	return adapter.FlowReclaimSummary{OwnerID: 9001, Generation: 0}
}

func (o *m16FlowReturnOwner) retire(id, generation uint64, permit adapter.FlowRetirePermit) adapter.FlowRetireReceipt {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.retireCalls++
	o.observations = nil
	return o.receipt
}

func (o *m16FlowReturnOwner) calls() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.retireCalls
}

func newM16FlowReturnOwner(total int, disposal <-chan struct{}) (*m16FlowReturnOwner, *m16CopyOwnerBatch) {
	batch := newM16CopyOwnerBatch(total)
	owner := &m16FlowReturnOwner{
		observations: []adapter.FlowObservation{{
			ID:                 11,
			OwnerID:            9001,
			Generation:         0,
			CopyOwners:         total,
			Busy:               true,
			Reclaimable:        false,
			CopyEstimateKnown:  true,
			EstimatedCopyBytes: 4096,
		}},
		receipt: adapter.FlowRetireReceipt{
			FlowID:       11,
			Generation:   0,
			Status:       adapter.FlowRetireAccepted,
			CopyOwners:   batch,
			DisposalDone: disposal,
		},
	}
	return owner, batch
}

func wireM16FlowReturnOwner(timer *adaptiveTimer, owner *m16FlowReturnOwner) *adapter.FlowRetirePermitGate {
	gate := &adapter.FlowRetirePermitGate{}
	timer.memoryDirectorFlowObservations = owner.observationsFunc
	timer.memoryDirectorFlowSummary = owner.summaryFunc
	timer.memoryDirectorFlowRetirePermit = owner.retire
	timer.memoryDirectorFlowPermitGate = gate
	return gate
}

// m16AdvanceClock takes the timer lock because a flow-return watcher reads clockNow under that
// lock while the old instance's terminal completion is being observed.
func m16AdvanceClock(host *zeroIdleFixture, delta time.Duration) {
	host.adaptiveTimer.access.Lock()
	*host.clock = host.clock.Add(delta)
	host.adaptiveTimer.access.Unlock()
}

func m16DriveFlowReturnAction(t *testing.T, host *zeroIdleFixture, owner *m16FlowReturnOwner) MemoryDirectorDecision {
	t.Helper()
	timer := host.adaptiveTimer
	host.setUsage(45)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	m16AdvanceClock(host, 31*time.Second)
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return owner.calls() == 1 }, 5*time.Second, time.Millisecond,
		"the selected active-flow action never reached its owner")
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond,
		"the flow owner result must finish on the single reclaim executor")
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindRetireFlow, decision.Action.Kind)
	return decision
}

func m16FlowReturnFromReport(t *testing.T, report memoryDirectorReport, actionID string) memoryDirectorFlowReturn {
	t.Helper()
	for _, record := range report.FlowReturns {
		if record.ActionID == actionID {
			return record
		}
	}
	t.Fatalf("flow return record %q not found in report (have %d)", actionID, len(report.FlowReturns))
	return memoryDirectorFlowReturn{}
}

func m16Report(t *testing.T, host *zeroIdleFixture) memoryDirectorReport {
	t.Helper()
	produced := host.adaptiveTimer.memoryDirectorMetadata()
	require.NotNil(t, produced)
	report, ok := produced.(memoryDirectorReport)
	require.True(t, ok)
	return report
}

func m16FlowReturnEventCount(report memoryDirectorReport, actionID, event string) int {
	count := 0
	for _, item := range report.Events {
		if item.ActionID == actionID && item.Event == event {
			count++
		}
	}
	return count
}

func m16HasString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// TestMemoryDirectorFlowReturnTracksDelayedCopyAndDisposal proves that the real copy-owner batch
// and disposal handle are followed beyond the old 2 s settle window. Copy owners complete only
// after that window, then disposal completes later; the scheduler keeps reporting the
// flow-return wait, records each completion timestamp, and only then links footprint retest and
// the next decision. Repeated observations of the terminal record are idempotent.
func TestMemoryDirectorFlowReturnTracksDelayedCopyAndDisposal(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	wireM16FlowReturnOwner(timer, owner)

	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID

	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, memoryDirectorFlowReturnStateReleasePending, record.State)
	require.Equal(t, 2, record.CopyOwnersTotal)
	require.Equal(t, 2, record.CopyOwnersRemaining)
	require.False(t, record.CopyOwnersDone)
	require.False(t, record.DisposalDone)
	require.NotNil(t, record.Missing)

	// The next poll consumes the immediate owner receipt and opens the old 2 s settlement window.
	host.poll()
	timer.access.Lock()
	afterReceipt := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.True(t, afterReceipt.ReceiptApplied, afterReceipt.Reason)
	require.Equal(t, MemoryDirectorOutcomeReleaseWait, afterReceipt.Outcome)

	// Go past that 2 s window without completing either real handle: the next decision must be a
	// flow-return wait for the SAME action, not a new action and not a false settlement.
	m16AdvanceClock(host, 2*time.Second+100*time.Millisecond)
	host.poll()
	timer.access.Lock()
	waiting := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionWait, waiting.Kind, waiting.Reason)
	require.Equal(t, MemoryDirectorSignalFlowReturn, waiting.DeadlineSignal)
	require.Equal(t, actionID, waiting.ActionID)
	require.Equal(t, 1, owner.calls(), "no next action may be offered while the return is pending")

	report = m16Report(t, host)
	record = m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, memoryDirectorFlowReturnStateReleasePending, record.State)
	require.Equal(t, 2, record.CopyOwnersRemaining)
	require.True(t, m16HasString(record.Missing, "copy-owners"))
	require.True(t, m16HasString(record.Missing, "disposal"))
	foundPendingGap := false
	for _, gap := range report.MissingReceipts {
		if gap.ActionID == actionID && gap.State == memoryDirectorFlowReturnStateReleasePending {
			foundPendingGap = true
			require.True(t, m16HasString(gap.Missing, "copy-owners"))
			require.True(t, m16HasString(gap.Missing, "disposal"))
		}
	}
	require.True(t, foundPendingGap, "the pending copy/disposal handles must be visible in missing receipts")

	// Copy owners really return first; disposal is still outstanding.
	batch.remaining.Store(0)
	host.poll()
	report = m16Report(t, host)
	record = m16FlowReturnFromReport(t, report, actionID)
	require.True(t, record.CopyOwnersDone)
	require.NotNil(t, record.CopyOwnersDoneAt)
	require.False(t, record.DisposalDone)
	require.Nil(t, record.DisposalDoneAt)
	require.Equal(t, []string{"disposal"}, record.Missing)
	timer.access.Lock()
	partialDecision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionWait, partialDecision.Kind)
	require.Equal(t, MemoryDirectorSignalFlowReturn, partialDecision.DeadlineSignal)

	// Disposal completes later, still beyond the settle window. The watcher records the terminal
	// completion even before the next poll (the poll then links retest + next decision).
	m16AdvanceClock(host, 150*time.Millisecond)
	close(disposal)
	require.Eventually(t, func() bool {
		report := m16Report(t, host)
		record := m16FlowReturnFromReport(t, report, actionID)
		return record.State == memoryDirectorFlowReturnStateCompleted && record.CompletedAt != nil
	}, 2*time.Second, time.Millisecond)
	host.poll()
	report = m16Report(t, host)
	record = m16FlowReturnFromReport(t, report, actionID)
	require.True(t, record.DisposalDone)
	require.NotNil(t, record.DisposalDoneAt)
	require.NotNil(t, record.CompletedAt)
	require.NotNil(t, record.Retest)
	require.NotNil(t, record.NextDecision)
	require.Equal(t, actionID, record.Retest.ActionID)
	require.NotZero(t, record.NextDecision.Sequence)
	require.GreaterOrEqual(t, record.CompletedAt.Sub(record.AcceptedAt), 2*time.Second)
	require.Equal(t, 1, m16FlowReturnEventCount(report, actionID, "flow-return-completed"))

	timer.access.Lock()
	finalDecision := timer.memoryDirectorLastDecision
	recordPtr := timer.memoryDirectorFlowReturnByIDLocked(actionID)
	require.NotNil(t, recordPtr)
	require.NotNil(t, recordPtr.CompletedAt)
	require.NotNil(t, recordPtr.Retest)
	require.NotNil(t, recordPtr.NextDecision)
	completedAt := *recordPtr.CompletedAt
	completedAtCopy := completedAt
	retestBefore := *recordPtr.Retest
	nextBefore := *recordPtr.NextDecision
	require.Equal(t, finalDecision.Sequence, recordPtr.NextDecision.Sequence)
	require.Equal(t, finalDecision.Kind.String(), recordPtr.NextDecision.Kind)
	// Deliver the same terminal observation twice: no state change, no duplicate event, no
	// replacement of the first retest/next-decision link.
	timer.memoryDirectorUpdateFlowReturnLocked(recordPtr, completedAt.Add(time.Second))
	timer.memoryDirectorUpdateFlowReturnLocked(recordPtr, completedAt.Add(2*time.Second))
	timer.access.Unlock()
	report = m16Report(t, host)
	record = m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, completedAtCopy, *record.CompletedAt)
	require.Equal(t, retestBefore, *record.Retest)
	require.Equal(t, nextBefore, *record.NextDecision)
	require.Equal(t, 1, m16FlowReturnEventCount(m16Report(t, host), actionID, "flow-return-completed"))
	require.Equal(t, 1, owner.calls(), "a completed flow return must not trigger another owner action")
}

// TestMemoryDirectorFlowReturnTimeoutAndLateCompletion verifies explicit timeout reporting and
// that a completion arriving after the timeout is recorded as late old-action evidence, without
// erasing the missing-at-timeout fields or changing the already-linked next decision.
func TestMemoryDirectorFlowReturnTimeoutAndLateCompletion(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(1, disposal)
	wireM16FlowReturnOwner(timer, owner)

	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID
	host.poll() // consume the immediate receipt

	m16AdvanceClock(host, memoryDirectorFlowReturnTimeout+time.Second)
	require.Eventually(t, func() bool {
		report := m16Report(t, host)
		record := m16FlowReturnFromReport(t, report, actionID)
		return record.State == memoryDirectorFlowReturnStateTimedOut && record.TimedOutAt != nil
	}, 2*time.Second, time.Millisecond)

	// Sampling can also be missing after a terminal timeout. The timeout status and its missing
	// copy/disposal snapshot stay, the retest stays unlinked/awaiting, and footprint-retest is an
	// explicit gap until the FIRST valid post-terminal sample arrives.
	originalSampleFunc := timer.sampleFunc
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 46 * 1024 * 1024, footprintUnavailable: true}
	}
	host.poll()
	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, memoryDirectorFlowReturnStateTimedOut, record.State)
	require.NotNil(t, record.TimedOutAt)
	require.Nil(t, record.Retest)
	require.Nil(t, record.NextDecision)
	require.Equal(t, memoryDirectorFlowRetestStateAwaiting, record.RetestState)
	require.EqualValues(t, 1, record.RetestInvalidSamples)
	require.True(t, m16HasString(record.MissingAtTimeout, "copy-owners"))
	require.True(t, m16HasString(record.MissingAtTimeout, "disposal"))
	sawMissingRetest := false
	for _, gap := range report.MissingReceipts {
		if gap.ActionID == actionID && m16HasString(gap.Missing, "footprint-retest") {
			sawMissingRetest = true
		}
	}
	require.True(t, sawMissingRetest, "an unavailable post-timeout sample must leave footprint-retest missing/awaiting")

	timer.sampleFunc = originalSampleFunc
	host.poll()
	report = m16Report(t, host)
	record = m16FlowReturnFromReport(t, report, actionID)
	require.NotNil(t, record.TimedOutAt)
	require.NotNil(t, record.Retest)
	require.NotNil(t, record.NextDecision)
	require.Equal(t, memoryDirectorFlowRetestStateLinked, record.RetestState)
	require.Greater(t, record.RetestObservationSequence, record.TerminalObservationSequence)
	require.EqualValues(t, 1, record.RetestInvalidSamples)
	require.True(t, m16HasString(record.MissingAtTimeout, "copy-owners"))
	require.True(t, m16HasString(record.MissingAtTimeout, "disposal"))
	require.NotEmpty(t, report.MissingReceipts)
	foundTimeoutGap := false
	for _, gap := range report.MissingReceipts {
		if gap.ActionID == actionID && gap.State == memoryDirectorFlowReturnStateTimedOut {
			foundTimeoutGap = true
			require.True(t, m16HasString(gap.Missing, "copy-owners"))
			require.True(t, m16HasString(gap.Missing, "disposal"))
		}
	}
	require.True(t, foundTimeoutGap, "timed-out flow return must stay visible in missed receipts")
	retestAtTimeout := *record.Retest
	nextAtTimeout := *record.NextDecision

	// Completion after the timeout is recorded as late; it cannot retroactively become success,
	// clear the missing-at-timeout snapshot, or replace retest/next decision.
	m16AdvanceClock(host, time.Second)
	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool {
		report := m16Report(t, host)
		record := m16FlowReturnFromReport(t, report, actionID)
		return record.LateCompletedAt != nil && record.CopyOwnersDone && record.DisposalDone
	}, 2*time.Second, time.Millisecond)
	report = m16Report(t, host)
	record = m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, memoryDirectorFlowReturnStateTimedOut, record.State)
	require.GreaterOrEqual(t, record.LateCompletedAt.Sub(*record.TimedOutAt), time.Second)
	require.True(t, m16HasString(record.MissingAtTimeout, "copy-owners"))
	require.True(t, m16HasString(record.MissingAtTimeout, "disposal"))
	require.Equal(t, retestAtTimeout, *record.Retest)
	require.Equal(t, nextAtTimeout, *record.NextDecision)
	require.Equal(t, 1, m16FlowReturnEventCount(report, actionID, "flow-return-timeout"))
	require.Equal(t, 1, m16FlowReturnEventCount(report, actionID, "flow-return-late"))
}

// TestMemoryDirectorFlowReturnSurvivesOldInstanceStop pins both halves of the old-instance path:
// the completion notification still lands on the old timer's ActionID/InstanceID after stop
// (because the watcher only holds the old instance), and it never writes into a fresh timer.
func TestMemoryDirectorFlowReturnSurvivesOldInstanceStop(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(1, disposal)
	wireM16FlowReturnOwner(timer, owner)

	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID
	host.poll() // immediate receipt consumed; the flow return is still release-pending
	timer.access.Lock()
	oldInstance := timer.memoryDirectorInstanceID
	timer.access.Unlock()
	require.NotZero(t, oldInstance)
	timer.stop()

	// The old timer is stopped (Service.exit path). The real copy owner now returns.
	m16AdvanceClock(host, time.Second)
	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool {
		report := m16Report(t, host)
		record := m16FlowReturnFromReport(t, report, actionID)
		return record.CompletedAt != nil && record.State == memoryDirectorFlowReturnStateCompleted
	}, 2*time.Second, time.Millisecond,
		"a completion after old instance exit must still be recorded on the old instance")
	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, oldInstance, record.InstanceID)
	require.Equal(t, actionID, record.ActionID)
	require.Nil(t, record.TimedOutAt)

	fresh := newZeroIdleFixture(t, 45)
	freshTimer := fresh.adaptiveTimer
	require.Empty(t, freshTimer.memoryDirectorFlowReturns,
		"the old instance's late completion must never enter a reloaded instance's ledger")
	require.NotEqual(t, oldInstance, freshTimer.memoryDirectorInstanceID,
		"a fresh timer must not reuse the old instance identity")
}

// TestMemoryDirectorMissingExecutionReceiptIsExplicit parks the real executor after the started
// event and before the owner receipt. The metadata report must say execution-receipt is missing
// for that ActionID, rather than leaving the reader to infer it from an empty receipt list.
func TestMemoryDirectorMissingExecutionReceiptIsExplicit(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	close(disposal)
	owner, batch := newM16FlowReturnOwner(0, disposal)
	batch.remaining.Store(0)
	wireM16FlowReturnOwner(timer, owner)

	entered := make(chan struct{})
	release := make(chan struct{})
	var enterOnce sync.Once
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		enterOnce.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()
	released := false
	t.Cleanup(func() {
		if !released {
			close(release)
		}
	})

	host.setUsage(45)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	m16AdvanceClock(host, 31*time.Second)
	host.setUsage(46)
	host.poll()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the executor never paused after the started event")
	}
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	report := m16Report(t, host)
	require.Empty(t, report.FlowReturns, "no owner receipt exists yet")
	found := false
	for _, gap := range report.MissingReceipts {
		if gap.ActionID == decision.Action.ActionID && gap.State == "started-awaiting-owner-receipt" {
			found = true
			require.Equal(t, []string{"execution-receipt"}, gap.Missing)
		}
	}
	require.True(t, found, "the report must make the missing execution receipt explicit")
	exported := m16WriteHostReport(t, "host-report-missing-receipt.json", report, decision.Action.ActionID, nil)
	require.False(t, exported.Chain.Complete)
	require.True(t, m16HasString(exported.Chain.Missing, "execution-receipt"))
	require.True(t, m16HasString(exported.Chain.Missing, "flow-return"))

	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = nil
	timer.access.Unlock()
	close(release)
	released = true
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
}

// TestMemoryDirectorFlowReturnRetestUsesFirstValidSampleAfterCompletion is the M16#2 probe:
// a poll first reads 46 MiB, then completes copy owners + disposal inside readSample so the
// same round ends with 41 MiB. The 46 MiB sample was taken before the terminal state and must
// NOT become the terminal Retest or be linked to the next decision. Only the next (41 MiB)
// valid observation, strictly after the terminal observation sequence, becomes the retest.
func TestMemoryDirectorFlowReturnRetestUsesFirstValidSampleAfterCompletion(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	wireM16FlowReturnOwner(timer, owner)
	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID
	host.poll() // consume immediate receipt
	m16AdvanceClock(host, 3*time.Second)
	oldReader := timer.sampleFunc
	sampled := false
	timer.sampleFunc = func() memorySample {
		sample := oldReader()
		if !sampled {
			sampled = true
			host.setUsage(41)
			batch.remaining.Store(0)
			close(disposal)
		}
		return sample
	}
	host.poll()
	oldLinked := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.NotNil(t, oldLinked.CompletedAt)
	require.Nil(t, oldLinked.Retest, "the 46 MiB sample was taken before the return completed and cannot be the retest")
	require.Nil(t, oldLinked.NextDecision, "no next-decision link without a post-terminal valid sample")
	require.Equal(t, memoryDirectorFlowRetestStateAwaiting, oldLinked.RetestState)
	require.Zero(t, oldLinked.RetestInvalidSamples)
	require.Greater(t, oldLinked.TerminalObservationSequence, uint64(0))

	host.poll()
	linked := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.NotNil(t, linked.Retest)
	require.EqualValues(t, 41*1024*1024, linked.Retest.FootprintBytes)
	require.True(t, linked.Retest.Known)
	require.NotNil(t, linked.NextDecision, "the first valid post-terminal sample links the following decision")
	require.Equal(t, memoryDirectorFlowRetestStateLinked, linked.RetestState)
	require.Greater(t, linked.RetestObservationSequence, linked.TerminalObservationSequence)
	require.Zero(t, linked.RetestInvalidSamples)
	require.Equal(t, actionID, linked.Retest.ActionID)
}

// TestMemoryDirectorFlowReturnRetestMissingSampleStaysAwaiting: after a completed return, an
// unavailable sample must not become a retest. It leaves Retest nil, RetestState awaiting and a
// counted invalid sample; the next valid 41 MiB observation corrects the retest.
func TestMemoryDirectorFlowReturnRetestMissingSampleStaysAwaiting(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(1, disposal)
	wireM16FlowReturnOwner(timer, owner)
	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID
	host.poll() // consume receipt
	m16AdvanceClock(host, 3*time.Second)
	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool {
		record := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
		return record.State == memoryDirectorFlowReturnStateCompleted && record.RetestState == memoryDirectorFlowRetestStateAwaiting
	}, 2*time.Second, time.Millisecond)

	originalSampleFunc := timer.sampleFunc
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 41 * 1024 * 1024, footprintUnavailable: true}
	}
	host.poll()
	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, memoryDirectorFlowReturnStateCompleted, record.State)
	require.Nil(t, record.Retest)
	require.Nil(t, record.NextDecision)
	require.Equal(t, memoryDirectorFlowRetestStateAwaiting, record.RetestState)
	require.EqualValues(t, 1, record.RetestInvalidSamples)
	foundFootprintGap := false
	for _, gap := range report.MissingReceipts {
		if gap.ActionID == actionID && m16HasString(gap.Missing, "footprint-retest") {
			foundFootprintGap = true
		}
	}
	require.True(t, foundFootprintGap, "an unavailable sample must leave footprint-retest visible as missing/awaiting")
	awaitingReport := m16WriteHostReport(t, "host-report-awaiting-retest.json", report, actionID, nil)
	require.False(t, awaitingReport.Chain.Complete)
	require.True(t, m16HasString(awaitingReport.Chain.Missing, "footprint-retest"))
	require.True(t, m16HasString(awaitingReport.Chain.Missing, "next-decision"))

	timer.sampleFunc = originalSampleFunc
	host.setUsage(41)
	host.poll()
	linked := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.NotNil(t, linked.Retest)
	require.EqualValues(t, 41*1024*1024, linked.Retest.FootprintBytes)
	require.Equal(t, memoryDirectorFlowRetestStateLinked, linked.RetestState)
	require.EqualValues(t, 1, linked.RetestInvalidSamples)
	require.Greater(t, linked.RetestObservationSequence, linked.TerminalObservationSequence)
	require.NotNil(t, linked.NextDecision)
	require.Empty(t, m16Report(t, host).MissingReceipts)
}

// TestMemoryDirectorFlowRetestConcurrentPollOwnSequence is the M16#3 concurrent probe: the old
// poll read 46 MiB before the return, blocks before its t.access step, then a newer poll bumps
// observationSeq. The old poll must use its own sequence (not the current global) and must not
// link the pre-return 46 MiB sample. Only the newer poll's 41 MiB post-terminal sample may link.
func TestMemoryDirectorFlowRetestConcurrentPollOwnSequence(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	wireM16FlowReturnOwner(timer, owner)
	firstAction := m16DriveFlowReturnAction(t, host, owner)
	actionID := firstAction.Action.ActionID
	host.poll()
	m16AdvanceClock(host, 3*time.Second)
	oldSample := timer.sampleFunc
	oldHook := timer.afterSampleHook
	olderSampled := make(chan struct{})
	resumeOlder := make(chan struct{})
	newerStarted := make(chan struct{})
	resumeNewer := make(chan struct{})
	var reads atomic.Int32
	timer.sampleFunc = func() memorySample {
		if reads.Add(1) == 2 {
			close(newerStarted)
			<-resumeNewer
		}
		return oldSample()
	}
	var hookCalls atomic.Int32
	timer.afterSampleHook = func() {
		if hookCalls.Add(1) == 1 {
			close(olderSampled)
			<-resumeOlder
		}
		if oldHook != nil {
			oldHook()
		}
	}
	oldDone := make(chan struct{})
	go func() {
		timer.poll()
		close(oldDone)
	}()
	<-olderSampled
	oldSeq := timer.observationSeq.Load()
	host.setUsage(41)
	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool {
		record := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
		return record.CompletedAt != nil
	}, time.Second, time.Millisecond)
	terminal := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.Equal(t, oldSeq, terminal.TerminalObservationSequence)
	newDone := make(chan struct{})
	go func() {
		timer.poll()
		close(newDone)
	}()
	<-newerStarted
	close(resumeOlder)
	<-oldDone
	afterOld := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	close(resumeNewer)
	<-newDone
	final := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.NotNil(t, final.Retest)
	require.Nil(t, afterOld.Retest, "the old poll must not borrow the newer poll's sequence")
	require.EqualValues(t, 41*1024*1024, final.Retest.FootprintBytes)
	require.Greater(t, final.RetestObservationSequence, final.TerminalObservationSequence)
}

// TestMemoryDirectorFlowRetestContinuationWaitsForPostReturnFootprint is the M16#3
// second-retirement probe: after the first return terminal is observed with only the pre-return
// 46 MiB sample (actual usage dropped to 32 MiB), the awaiting retest must keep candidate offering
// paused. The second flow may not be retired from that stale sample.
func TestMemoryDirectorFlowRetestContinuationWaitsForPostReturnFootprint(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	secondFlow := owner.observations[0]
	secondFlow.ID++
	wireM16FlowReturnOwner(timer, owner)
	first := m16DriveFlowReturnAction(t, host, owner)
	actionID := first.Action.ActionID
	host.poll()
	m16AdvanceClock(host, 3*time.Second)
	owner.mu.Lock()
	owner.observations = []adapter.FlowObservation{secondFlow}
	owner.mu.Unlock()
	oldSample := timer.sampleFunc
	sampled := false
	timer.sampleFunc = func() memorySample {
		result := oldSample()
		if !sampled {
			sampled = true
			host.setUsage(32)
			batch.remaining.Store(0)
			close(disposal)
		}
		return result
	}
	host.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	report := m16Report(t, host)
	record := m16FlowReturnFromReport(t, report, actionID)
	require.Equal(t, 1, owner.calls(), "no second flow may be retired from the stale pre-return sample")
	require.Nil(t, record.Retest)
	require.Equal(t, memoryDirectorFlowRetestStateAwaiting, record.RetestState)
	require.Equal(t, MemoryDirectorDecisionWait, report.LastDecision.Kind, report.LastDecision.Reason)
	require.Contains(t, report.LastDecision.Reason, "retest pending")
}

// TestMemoryDirectorFlowRetestValidSampleUnblocksNextRetirement guards the other side of the
// gate: once the first VALID post-terminal sample arrives it becomes the Retest and may unlock
// the following retirement, but a poll that still only has the pre-return sample must not.
func TestMemoryDirectorFlowRetestValidSampleUnblocksNextRetirement(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	secondFlow := owner.observations[0]
	secondFlow.ID++
	wireM16FlowReturnOwner(timer, owner)
	first := m16DriveFlowReturnAction(t, host, owner)
	firstID := first.Action.ActionID
	host.poll()
	// Advance past the default Flow retirement cadence as well as the two-second global
	// settlement, so this test continues to isolate the retest-boundary condition.
	m16AdvanceClock(host, memoryDirectorDefaultFlowRetireInterval+time.Second)
	owner.mu.Lock()
	owner.observations = []adapter.FlowObservation{secondFlow}
	owner.mu.Unlock()
	oldSample := timer.sampleFunc
	sampled := false
	timer.sampleFunc = func() memorySample {
		result := oldSample()
		if !sampled {
			sampled = true
			host.setUsage(32)
			batch.remaining.Store(0)
			close(disposal)
		}
		return result
	}
	host.poll()
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	require.Equal(t, 1, owner.calls())
	firstRecord := m16FlowReturnFromReport(t, m16Report(t, host), firstID)
	require.Nil(t, firstRecord.Retest)

	// The next valid post-terminal sample (pressure is high again at 46 MiB) links the first
	// flow's retest and, with the same condition satisfied, the second retirement may proceed.
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return owner.calls() == 2 }, 5*time.Second, time.Millisecond,
		"a valid post-terminal sample should link Retest and unblock the next retirement")
	report := m16Report(t, host)
	firstRecord = m16FlowReturnFromReport(t, report, firstID)
	require.NotNil(t, firstRecord.Retest)
	require.EqualValues(t, 46*1024*1024, firstRecord.Retest.FootprintBytes)
	require.Equal(t, memoryDirectorFlowRetestStateLinked, firstRecord.RetestState)
	require.NotNil(t, firstRecord.NextDecision)
}

// TestMemoryDirectorFlowRetestTwoPreReturnSamplesBlockedByBoundary is the M16#4 concurrent
// probe: two polls both read 46 MiB before the first flow's return completed (actual usage then
// 32 MiB). The older poll confirms terminal at seq 4 while the newer poll has already been issued
// seq 5 and is blocked before its step. The terminal boundary must cover BOTH pre-return samples
// (the highest issued waterline 5), so neither seq 4 nor seq 5 can write Retest or retire the
// second flow. Only the next valid sample (seq 6) may unlock the retest and the next retirement.
func TestMemoryDirectorFlowRetestTwoPreReturnSamplesBlockedByBoundary(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	second := owner.observations[0]
	second.ID++
	wireM16FlowReturnOwner(timer, owner)
	first := m16DriveFlowReturnAction(t, host, owner)
	actionID := first.Action.ActionID
	host.poll()
	// Advance past the default Flow retirement cadence as well as the two-second global
	// settlement, so only the post-return observation boundary remains under test.
	m16AdvanceClock(host, memoryDirectorDefaultFlowRetireInterval+time.Second)
	owner.mu.Lock()
	owner.observations = []adapter.FlowObservation{second}
	owner.mu.Unlock()

	oldRead := timer.sampleFunc
	oldHook := timer.afterSampleHook
	var reads atomic.Int32
	var hookCalls atomic.Int32
	olderSampled := make(chan struct{})
	newerSampled := make(chan struct{})
	resumeOlder := make(chan struct{})
	resumeNewer := make(chan struct{})
	timer.sampleFunc = func() memorySample {
		reads.Add(1)
		return oldRead()
	}
	timer.afterSampleHook = func() {
		switch hookCalls.Add(1) {
		case 1:
			close(olderSampled)
			<-resumeOlder
		case 2:
			close(newerSampled)
			<-resumeNewer
		}
		if oldHook != nil {
			oldHook()
		}
	}
	oldDone := make(chan struct{})
	go func() {
		timer.poll()
		close(oldDone)
	}()
	<-olderSampled
	oldSeq := timer.observationSeq.Load()
	newDone := make(chan struct{})
	go func() {
		timer.poll()
		close(newDone)
	}()
	<-newerSampled
	newSeq := timer.observationSeq.Load()
	require.Equal(t, oldSeq+1, newSeq)

	// Trigger completion only after the older poll already holds t.access (it has set
	// lastAppliedObservation=oldSeq and is in its clock read). Both polls' samples are 46 MiB.
	oldClock := timer.now
	var complete sync.Once
	timer.access.Lock()
	timer.now = func() time.Time {
		if timer.lastAppliedObservation == oldSeq {
			complete.Do(func() {
				host.setUsage(32)
				batch.remaining.Store(0)
				close(disposal)
			})
		}
		return oldClock()
	}
	timer.access.Unlock()
	close(resumeOlder)
	<-oldDone
	terminal := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.GreaterOrEqual(t, terminal.TerminalObservationSequence, newSeq,
		"terminal boundary must cover every sample already issued when the return is confirmed")
	close(resumeNewer)
	<-newDone
	require.Eventually(t, timer.executorIdle, time.Second, time.Millisecond)
	after := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
	require.Equal(t, 2, int(reads.Load()))
	require.Nil(t, after.Retest, "the already-issued newer poll sampled 46 MiB before the return and cannot link it")
	require.Equal(t, 1, owner.calls(), "neither pre-return sample may retire the second flow")
	require.Equal(t, memoryDirectorFlowRetestStateAwaiting, after.RetestState)

	// The next (not yet issued at confirmation) valid sample is the only one allowed to unlock.
	timer.access.Lock()
	timer.now = oldClock
	timer.access.Unlock()
	timer.sampleFunc = oldRead
	timer.afterSampleHook = oldHook
	host.setUsage(46)
	host.poll()
	require.Eventually(t, func() bool { return owner.calls() == 2 }, 5*time.Second, time.Millisecond,
		"the next valid post-boundary sample should link Retest and unlock the next retirement")
	report := m16Report(t, host)
	final := m16FlowReturnFromReport(t, report, actionID)
	require.NotNil(t, final.Retest)
	require.Greater(t, final.RetestObservationSequence, after.TerminalObservationSequence)
	require.EqualValues(t, 46*1024*1024, final.Retest.FootprintBytes)
}
