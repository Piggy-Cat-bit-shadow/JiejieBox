package oomkiller

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// newCanonicalUrgentTestTimer builds the production Apple-NetworkExtension cadence
// (minInterval 100ms for event rechecks, regular 2s -> 4s -> 8s). The caller starts and stops it.
func newCanonicalUrgentTestTimer(t *testing.T, sampleFunc func() memorySample) (*adaptiveTimer, *atomic.Uint32) {
	t.Helper()
	cfg, err := buildTimerConfig(option.OOMKillerServiceOptions{}, 50<<20, policyModeNetworkExtension, false)
	require.NoError(t, err)
	pressure := &atomic.Uint32{}
	timer := newAdaptiveTimer(log.NewNOPFactory().Logger(), nil, nil, nil, nil, pressure, cfg)
	timer.sampleFunc = sampleFunc
	return timer, pressure
}

// TestUrgentNotificationDuringSampleReadIsNotConsumedByOldPoll is the reviewer's counterexample:
// poll seq 1 reads its sample, the notification sets pending baseline / forceMinInterval /
// regularCadenceReset and arms the 100ms wake, then seq 1 takes t.access. Seq 1 must not consume
// any of that intent or overwrite the 100ms wake with its 8s regular interval. The wake must run a
// seq 2 poll, which consumes the notification and starts 2s -> 4s -> 8s.
func TestUrgentNotificationDuringSampleReadIsNotConsumedByOldPoll(t *testing.T) {
	var reads atomic.Int32
	secondRead := make(chan struct{})
	releaseSecond := make(chan struct{})
	var secondReadOnce sync.Once
	timer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		n := reads.Add(1)
		if n >= 2 {
			secondReadOnce.Do(func() { close(secondRead) })
			<-releaseSecond
		}
		return memorySample{usage: 31 << 20, availableKnown: true}
	})
	timer.start(nil)
	defer timer.stop()

	// Park the regular timer far beyond the assertion window so only the urgent wake can provide
	// the second sample. The first poll is driven manually to create the in-flight seq 1.
	timer.access.Lock()
	timer.currentInterval = 8 * time.Second
	timer.state = pressureStateArmed
	timer.timer.Reset(time.Hour)
	timer.access.Unlock()

	notified := make(chan time.Time, 1)
	var hookCalls atomic.Int32
	timer.afterSampleHook = func() {
		if hookCalls.Add(1) == 1 {
			notified <- time.Now()
			timer.notifyPressure()
		}
	}
	timer.poll()

	var notifiedAt time.Time
	select {
	case notifiedAt = <-notified:
	case <-time.After(time.Second):
		t.Fatal("the pre-notification poll never reached afterSampleHook")
	}

	// The old poll has returned, so its stale sample has reached every decision point. The second
	// poll may already be blocked in readSample, but it has not taken t.access and applied yet.
	timer.access.Lock()
	pendingBeforeUrgent := timer.pendingPressureBaseline
	baselineTimeBeforeUrgent := timer.pressureBaselineTime
	forceBeforeUrgent := timer.forceMinInterval
	cadenceBeforeUrgent := timer.regularCadenceReset.Load()
	urgentDeadlineBeforeUrgent := timer.urgentRecheckAt
	timer.access.Unlock()
	require.True(t, pendingBeforeUrgent, "the old sample consumed pendingPressureBaseline")
	require.True(t, baselineTimeBeforeUrgent.IsZero(), "the old sample became the notification baseline")
	require.True(t, forceBeforeUrgent, "the old sample cancelled forceMinInterval")
	require.True(t, cadenceBeforeUrgent, "the old sample consumed regularCadenceReset")
	require.False(t, urgentDeadlineBeforeUrgent.IsZero(), "the old poll cleared the newer urgent deadline")

	// If the old poll's 8s (or even 2s) Reset had replaced the notification's 100ms deadline, this
	// second read would not start inside this bound.
	select {
	case <-secondRead:
	case <-time.After(time.Second):
		t.Fatalf("no effective fast recheck after notification (reads=%d)", reads.Load())
	}
	if elapsed := time.Since(notifiedAt); elapsed >= time.Second {
		t.Fatalf("urgent recheck took %v; the notification's minInterval wake was overwritten", elapsed)
	}

	// The urgent poll started its sample read while blocked before t.access. It has still not
	// applied, so the old poll alone plainly did not consume the notification.
	timer.access.Lock()
	pendingBeforeUrgentLock := timer.pendingPressureBaseline
	baselineTimeBeforeUrgentLock := timer.pressureBaselineTime
	timer.access.Unlock()
	require.True(t, pendingBeforeUrgentLock)
	require.True(t, baselineTimeBeforeUrgentLock.IsZero())

	close(releaseSecond)
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return !timer.pendingPressureBaseline &&
			!timer.pressureBaselineTime.IsZero() &&
			timer.currentInterval == 2*time.Second
	}, time.Second, time.Millisecond, "the first post-event observation did not consume the notification and restart the regular ramp")

	// Freeze the real timer after the effective urgent recheck, then drive the next two regular
	// observations manually to assert the 2s -> 4s -> 8s ramp without a multi-second sleep.
	timer.access.Lock()
	timer.timer.Stop()
	timer.timer.Reset(time.Hour)
	timer.access.Unlock()

	timer.poll()
	timer.access.Lock()
	afterNext := timer.currentInterval
	timer.access.Unlock()
	require.Equal(t, 4*time.Second, afterNext)

	timer.poll()
	timer.access.Lock()
	afterSecondNext := timer.currentInterval
	timer.access.Unlock()
	require.Equal(t, 8*time.Second, afterSecondNext)
}

// TestRepeatedPressureNotificationsKeepEarliestUrgentDeadline verifies that repeated callbacks
// while the first 100ms recheck is still pending coalesce onto the original deadline, not the last
// notification's later deadline, and do not create a second urgent poll in that window.
func TestRepeatedPressureNotificationsKeepEarliestUrgentDeadline(t *testing.T) {
	var reads atomic.Int32
	timer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		reads.Add(1)
		return memorySample{usage: 31 << 20, availableKnown: true}
	})
	timer.start(nil)
	defer timer.stop()

	timer.access.Lock()
	timer.currentInterval = 8 * time.Second
	timer.state = pressureStateArmed
	timer.timer.Reset(time.Hour)
	timer.access.Unlock()

	notifiedAt := time.Now()
	timer.notifyPressure()
	timer.access.Lock()
	firstDeadline := timer.urgentRecheckAt
	firstSeq := timer.urgentPollSeq
	timer.access.Unlock()
	require.False(t, firstDeadline.IsZero())

	// A later callback must leave the earlier future deadline untouched.
	time.Sleep(30 * time.Millisecond)
	timer.notifyPressure()
	timer.access.Lock()
	secondDeadline := timer.urgentRecheckAt
	secondSeq := timer.urgentPollSeq
	timer.access.Unlock()
	require.True(t, secondDeadline.Equal(firstDeadline),
		"repeated notification postponed the earliest urgent deadline: first=%v second=%v", firstDeadline, secondDeadline)
	require.Equal(t, firstSeq, secondSeq, "no poll started between the two notifications")

	require.Eventually(t, func() bool { return reads.Load() >= 1 }, time.Second, time.Millisecond,
		"the coalesced urgent recheck never ran")
	require.Less(t, time.Since(notifiedAt), time.Second)

	// The coalesced wake is one poll. Its next regular poll is 2s away, not a second urgent poll
	// at the later notification's deadline.
	time.Sleep(150 * time.Millisecond)
	require.EqualValues(t, 1, reads.Load(), "repeated notifications created an extra urgent poll")

	timer.access.Lock()
	pending := timer.pendingPressureBaseline
	force := timer.forceMinInterval
	cadenceReset := timer.regularCadenceReset.Load()
	urgentDeadline := timer.urgentRecheckAt
	interval := timer.currentInterval
	timer.access.Unlock()
	require.False(t, pending)
	require.False(t, force)
	require.False(t, cadenceReset)
	require.True(t, urgentDeadline.IsZero())
	require.Equal(t, 2*time.Second, interval)
}

// TestCrisisCompletionWakeIsNotConsumedByPreCompletionPoll completes a crisis while an observation
// whose sequence was allocated before completion is still between readSample and t.access. That old
// sample must not consume the completion's cadence reset or its wake; a strictly newer observation
// must run promptly and be allowed to become post-completion rebound evidence.
func TestCrisisCompletionWakeIsNotConsumedByPreCompletionPoll(t *testing.T) {
	var reads atomic.Int32
	secondRead := make(chan struct{})
	releaseSecond := make(chan struct{})
	var secondReadOnce sync.Once
	timer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		n := reads.Add(1)
		if n >= 2 {
			secondReadOnce.Do(func() { close(secondRead) })
			<-releaseSecond
		}
		return memorySample{usage: 46 << 20, availableKnown: true}
	})
	timer.start(nil)
	defer timer.stop()

	timer.access.Lock()
	timer.currentInterval = 8 * time.Second
	// Stay in Triggered across the completion so the old sample's state transition does not
	// legitimately reset the per-episode completion ledger; this test isolates the wake race.
	timer.state = pressureStateTriggered
	timer.timer.Reset(time.Hour)
	timer.inFlightReclaim = reclaimCrisis
	timer.crisisInFlight = true
	timer.memoryDirectorCrisisBaselineValid = true
	timer.memoryDirectorCrisisBaselineUsage = 46 << 20
	timer.memoryDirectorCrisisLastUsage = 46 << 20
	timer.access.Unlock()

	var hookCalls atomic.Int32
	timer.afterSampleHook = func() {
		if hookCalls.Add(1) == 1 {
			timer.access.Lock()
			timer.finishReclaimLocked(reclaimCrisis)
			timer.access.Unlock()
		}
	}
	timer.poll()

	timer.access.Lock()
	completed := timer.memoryDirectorCrisisCompleted
	completedSeq := timer.memoryDirectorCrisisCompletedSeq
	cadenceReset := timer.regularCadenceReset.Load()
	urgentDeadline := timer.urgentRecheckAt
	intervalBeforeWake := timer.currentInterval
	timer.access.Unlock()
	require.True(t, completed)
	require.True(t, cadenceReset, "the old poll consumed the crisis completion's cadence reset")
	require.False(t, urgentDeadline.IsZero(), "crisis completion armed no urgent deadline")
	require.Equal(t, 8*time.Second, intervalBeforeWake, "the pre-completion poll advanced/replaced the post-completion recheck")

	// The completion wake must actually run, and the second poll is deliberately held before its
	// t.access so the completion watermark is still observable here.
	select {
	case <-secondRead:
	case <-time.After(time.Second):
		t.Fatalf("crisis completion scheduled no effective fast recheck (reads=%d)", reads.Load())
	}
	timer.access.Lock()
	completedBeforePostWake := timer.memoryDirectorCrisisCompleted
	completedSeqBeforePostWake := timer.memoryDirectorCrisisCompletedSeq
	timer.access.Unlock()
	require.True(t, completedBeforePostWake)
	require.Equal(t, completedSeq, completedSeqBeforePostWake)

	close(releaseSecond)
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		// The post-completion observation must be strictly newer than the completion watermark and
		// must restart the regular ramp at 2s after consuming the one-shot urgent recheck.
		return timer.lastAppliedObservation > completedSeq && timer.currentInterval == 2*time.Second
	}, time.Second, time.Millisecond, "the first post-completion observation did not run and restart the regular ramp")
}

// TestFlowReturnWatcherTerminalCompletionSchedulesFastPoll parks the regular timer for an hour,
// then completes a real copy-owner batch and disposal channel. The watcher must arm an urgent
// observation rather than waiting for the regular timer; that poll is strictly newer than the
// terminal boundary recorded by the watcher.
func TestFlowReturnWatcherTerminalCompletionSchedulesFastPoll(t *testing.T) {
	var reads atomic.Int32
	timer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		reads.Add(1)
		return memorySample{usage: 31 << 20, availableKnown: true}
	})
	timer.start(nil)
	defer timer.stop()

	batch := newM16CopyOwnerBatch(1)
	disposal := make(chan struct{})
	now := time.Now()
	actionID := "flow-watcher-terminal-wake"
	timer.access.Lock()
	timer.currentInterval = 8 * time.Second
	timer.state = pressureStateArmed
	timer.timer.Reset(time.Hour)
	timer.memoryDirectorFlowReturns = append(timer.memoryDirectorFlowReturns, &memoryDirectorFlowReturn{
		ActionID:            actionID,
		AcceptedAt:          now,
		Deadline:            now.Add(time.Hour),
		State:               memoryDirectorFlowReturnStateReleasePending,
		CopyOwnersTotal:     1,
		CopyOwnersRemaining: 1,
		copyOwners:          batch,
		disposalDone:        disposal,
		watcherActive:       true,
	})
	timer.access.Unlock()

	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		timer.memoryDirectorWatchFlowReturn(actionID)
	}()

	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool { return reads.Load() >= 1 }, time.Second, time.Millisecond,
		"flow-return watcher completion did not wake an urgent poll")
	select {
	case <-watcherDone:
	case <-time.After(time.Second):
		t.Fatal("flow-return watcher did not finish after its terminal transition")
	}

	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		record := timer.memoryDirectorFlowReturnByIDLocked(actionID)
		return record != nil && record.CompletedAt != nil &&
			timer.lastAppliedObservation > record.TerminalObservationSequence &&
			timer.currentInterval == 2*time.Second &&
			timer.urgentRecheckAt.IsZero()
	}, time.Second, time.Millisecond,
		"the watcher wake did not produce an applied post-terminal observation at the 2s ramp floor")
	timer.access.Lock()
	record := timer.memoryDirectorFlowReturnByIDLocked(actionID)
	completedNow := record != nil && record.CompletedAt != nil
	timer.access.Unlock()
	require.True(t, completedNow)
}

// TestFlowReturnTerminalDetectedByPollSchedulesFastRecheck is the poll-observed counterpart: the
// same poll that first sees the return complete must not turn its pre-terminal sample into the
// retest; it must arm the next observation at the urgent floor so the retest can be linked promptly.
func TestFlowReturnTerminalDetectedByPollSchedulesFastRecheck(t *testing.T) {
	var reads atomic.Int32
	timer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		reads.Add(1)
		return memorySample{usage: 31 << 20, availableKnown: true}
	})
	// A non-nil flow observation reader makes the Director step (and its flow-return refresh) part
	// of this poll; returning nil is enough for the terminal ledger transition exercised here.
	timer.memoryDirectorFlowObservations = func() []adapter.FlowObservation { return nil }
	timer.start(nil)
	defer timer.stop()

	batch := newM16CopyOwnerBatch(1)
	batch.remaining.Store(0)
	disposal := make(chan struct{})
	close(disposal)
	now := time.Now()
	actionID := "flow-poll-terminal-wake"
	timer.access.Lock()
	timer.currentInterval = 8 * time.Second
	timer.state = pressureStateArmed
	timer.timer.Reset(time.Hour)
	timer.memoryDirectorFlowReturns = append(timer.memoryDirectorFlowReturns, &memoryDirectorFlowReturn{
		ActionID:            actionID,
		AcceptedAt:          now,
		Deadline:            now.Add(time.Hour),
		State:               memoryDirectorFlowReturnStateReleasePending,
		CopyOwnersTotal:     1,
		CopyOwnersRemaining: 1,
		copyOwners:          batch,
		disposalDone:        disposal,
		watcherActive:       true,
	})
	timer.access.Unlock()

	timer.poll()

	timer.access.Lock()
	record := timer.memoryDirectorFlowReturnByIDLocked(actionID)
	var pollCompletedAt *time.Time
	var pollTerminalSeq uint64
	if record != nil {
		pollCompletedAt = record.CompletedAt
		pollTerminalSeq = record.TerminalObservationSequence
	}
	timer.access.Unlock()
	require.NotNil(t, record)
	require.NotNil(t, pollCompletedAt, "the poll did not observe the already-complete handles as terminal")
	require.NotZero(t, pollTerminalSeq)

	require.Eventually(t, func() bool { return reads.Load() >= 2 }, time.Second, time.Millisecond,
		"a poll-observed terminal flow return did not schedule a fast next observation")

	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return timer.lastAppliedObservation > pollTerminalSeq && timer.currentInterval == 2*time.Second
	}, time.Second, time.Millisecond,
		"the fast post-terminal poll was not applied at the 2s ramp floor")
	timer.access.Lock()
	record = timer.memoryDirectorFlowReturnByIDLocked(actionID)
	recordStillPresent := record != nil
	applied := timer.lastAppliedObservation
	interval := timer.currentInterval
	timer.access.Unlock()
	require.True(t, recordStillPresent)
	require.Greater(t, applied, pollTerminalSeq)
	require.Equal(t, 2*time.Second, interval)
}
