package oomkiller

import "github.com/sagernet/sing/common/byteformats"

// notifyPressure handles a memory-pressure event from the platform's dispatch source.
//
// # Why this lives outside the darwin-only file
//
// The logic is not Darwin-specific: it is the callback lifecycle the one Darwin dispatch source in
// this tree drives. Keeping it behind `darwin && cgo` made it testable only on a machine that could
// build the C half, which is exactly where the lifecycle races are hardest to reproduce. The
// platform-neutral file compiles and is exercised everywhere; service_darwin.go remains the only
// caller, so no non-Darwin build acquires a new entry point.
//
// # The two-part guarantee
//
// A callback must not do destructive work on a stopped timer, AND Close must not return while a
// callback that legitimately started can still write MemoryPressureCritical. Those are different
// requirements and the first does not imply the second:
//
//	active check    -> bounds WHEN the work may start
//	in-flight group -> bounds when it has FINISHED, so Close can wait for it
//
// An earlier version had only the first. It released the lock and did the cleanup itself, so this
// sequence was possible:
//
//	notifyPressure: active check passes, unlock
//	Close:          timer = nil, pressure.Store(None), Close RETURNS
//	notifyPressure: releaseMemory() -> Store(Critical), cache flush, badCleanup, FreeOSMemory
//
// A torn-down service was left reporting Critical with cleanup still running.
//
// # Why the work is queued instead of executed here
//
// The cleanup is destructive: it flushes the cache, forces a GC, and publishes Critical. A
// threshold poll can be doing the same thing at the same moment - the dispatch source runs on its
// own queue - and two forced GCs for one pressure episode is the cost this executor exists to
// remove. Queueing joins the same single authority the timer uses, and the barrier then covers
// both the callback's state change and the queued action.
//
// The callback does NOT call poll(). It accelerates the next observation instead, by resetting the
// timer to the minimum interval. Calling poll synchronously here would make the callback a second
// observer whose sample and state transition overlap the timer's, and it is what produced the
// "periodic GC from a callback" shape the old code had.
func (t *adaptiveTimer) notifyPressure() {
	t.notifyPressureInternal(nil)
}

// notifyPressureWithDiagnostics is the Darwin callback path: the urgent reclaim is submitted
// first, then the pressure fact and its diagnostic snapshot are handed to the recorder's
// bounded worker. Enqueueing under the same timer lock makes the ordering with stop()
// deterministic - a callback that lost to stop() records nothing, while one that submitted a
// reclaim has its diagnostic job accepted before stop can flush and join the executor.
func (t *adaptiveTimer) notifyPressureWithDiagnostics(sample memorySample) {
	t.notifyPressureInternal(&sample)
}

func (t *adaptiveTimer) notifyPressureInternal(sample *memorySample) {
	if sample != nil && t.claimIOSMemoryFuse(*sample) {
		return
	}
	t.access.Lock()

	// Read the active state and decide under the same lock, so Close cannot stop the timer
	// between the check and the queue.
	if t.timer == nil || t.reclaimStopped {
		t.access.Unlock()
		return
	}

	// Record the pressure intent while still holding the lock, so the state Close observes is
	// consistent and the next poll measures growth from the event rather than from an arbitrary
	// earlier sample.
	t.forceMinInterval = true
	t.pendingPressureBaseline = true

	// Joining the executor happens under the lock. stop() sets the stopped flag under this same
	// lock before it waits, so a callback either enqueued before that (and its barrier token is
	// observed) or sees the flag and never enqueues.
	t.submitPressureLocked()
	if sample != nil && t.recorder != nil {
		// Nonblocking handoff: this only updates the recorder's preallocated ring. All file
		// writes, metadata providers and snapshots run on its single worker.
		t.recorder.enqueuePressureDiagnostics(*sample)
	}

	// Accelerate the observation without calling poll() from the callback. If a poll is already in
	// flight this Reset only schedules another; the observation sequence guard keeps their state
	// transitions ordered.
	if t.timer != nil {
		t.resetPollAfterEvent()
		// Use the same event watermark for the baseline as for the urgent recheck: a poll that
		// allocated its sequence before this notification must not consume either intent.
		t.pendingPressureBaselineSeq = t.urgentPollSeq
	}

	t.access.Unlock()
}

// handleMemoryPressure is the platform-neutral body of the Darwin callback, kept here so its
// ordering can be tested without a Darwin build. The urgent notification is submitted first;
// pressure evidence and its snapshot are then handed to the recorder's bounded worker.
func (s *Service) handleMemoryPressure(sample memorySample) {
	if timer := s.adaptiveTimer.Load(); timer != nil && timer.claimIOSMemoryFuse(sample) {
		return
	}
	s.logger.Warn("memory pressure: critical, usage: ", byteformats.FormatMemoryBytes(sample.usage))
	if timer := s.adaptiveTimer.Load(); timer != nil {
		timer.notifyPressureWithDiagnostics(sample)
		return
	}
	if s.recorder != nil {
		s.recorder.enqueuePressureDiagnostics(sample)
	}
}
