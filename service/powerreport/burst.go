package powerreport

import "time"

// Burst sampling.
//
// # Why a burst exists
//
// The regular cadence is one sample a minute. A close-all or a reclaim pass changes the process
// footprint within seconds, and a one-minute series can only show that "something" moved between
// two samples. A short high-rate window around the event shows the step itself.
//
// # Why it is bounded in three ways
//
//   - one burst at a time: a trigger arriving during a burst is merged and counted, never used to
//     extend it, so an event storm cannot turn into a continuous high-rate series;
//   - a cooldown after each burst: a second event a few seconds later is suppressed and counted;
//   - an hourly cap: pruning by wall clock bounds even a long session.
//
// # What it does not do
//
// It never starts a CPU profile. Profiling changes the process it is measuring and costs far more
// than a sample; a burst that cut off an already-running profile records that it did.

// armBurstLocked opens a burst window for reason, or accounts for why it did not. Caller holds
// access, so the window decision and the counters are one critical section.
func (r *Recorder) armBurstLocked(reason string, now time.Time) {
	if !r.started || r.closed {
		return
	}
	// A window whose end time has passed but whose worker has not run the end step yet is still
	// an expired window. Finalize it here, before the cooldown check, or a trigger in that gap
	// would open a new window and bypass the cooldown entirely.
	if !r.burstUntil.IsZero() && !now.Before(r.burstUntil) {
		r.endBurstLocked(now)
	}
	if now.Before(r.burstUntil) {
		// Merged into the running burst: the window does not move.
		r.burstTriggers[reason]++
		return
	}
	if now.Before(r.burstCooldownAt) {
		r.burstsSuppressed++
		return
	}
	r.pruneBurstStartsLocked(now)
	if len(r.burstStarts) >= r.burstMaxPerHour {
		r.burstsSuppressed++
		return
	}
	r.burstStarts = append(r.burstStarts, now)
	r.burstsStarted++
	r.burstTriggers[reason]++
	r.burstUntil = now.Add(r.burstDuration)
	if r.profileFile != nil {
		// Deferred to the worker: pprof.StopCPUProfile flushes the profile, and the caller here is
		// the close-all or reclaim path, which must not wait on it.
		r.burstPendingProfileStop = true
	}
	event := r.newEvent(eventTypeBurstStart, now)
	event.Kind = reason
	r.events = append(r.events, event)
}

// endBurstLocked closes the window and opens the cooldown. Caller holds access.
func (r *Recorder) endBurstLocked(now time.Time) {
	r.burstUntil = time.Time{}
	r.burstCooldownAt = now.Add(r.burstCooldown)
	event := r.newEvent(eventTypeBurstEnd, now)
	r.events = append(r.events, event)
}

func (r *Recorder) inBurstLocked(now time.Time) bool {
	return now.Before(r.burstUntil)
}

// pruneBurstStartsLocked drops the starts older than one hour, so the cap follows wall time and
// not the process's birth.
func (r *Recorder) pruneBurstStartsLocked(now time.Time) {
	cutoff := now.Add(-time.Hour)
	kept := r.burstStarts[:0]
	for _, started := range r.burstStarts {
		if started.After(cutoff) {
			kept = append(kept, started)
		}
	}
	r.burstStarts = kept
}

// scheduleBurstTickLocked arranges one worker wake-up at the burst interval. Only one tick is
// pending at a time: the worker processes it, takes a sample and schedules the next while the
// window is still open.
func (r *Recorder) scheduleBurstTickLocked() {
	if r.burstTickPending || r.closed {
		return
	}
	r.burstTickPending = true
	interval := r.burstInterval
	time.AfterFunc(interval, func() {
		r.access.Lock()
		r.burstTickPending = false
		r.access.Unlock()
		r.notifyWorker()
	})
}
