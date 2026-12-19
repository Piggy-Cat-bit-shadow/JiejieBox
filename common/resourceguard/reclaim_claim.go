package resourceguard

import (
	"sync"
	"sync/atomic"
)

// ReclaimClaim is the process's single serialisation point for destructive reclamation.
//
// # Why a claim, and why it lives here
//
// Two executors can reclaim the same pools for one pressure event:
//
//   - the guard's shed hooks, run synchronously by apply() on the goroutine that observed the
//     transition into LevelCritical (CloseIdle/CloseAll on protocol pools);
//   - the OOM killer's idle/crisis ladder, which runs on its own timer goroutine and is the other
//     owner of the same pools.
//
// Nothing kept one pass out of a pool the other was resetting. The two can overlap whenever a
// pressure sample and an admission observe the crisis at nearly the same moment, and then the
// second pass closes objects the first pass is already closing - it reports its own (smaller)
// benefit for the same event, and the report cannot say whether the pressure was answered once or
// twice (g3-dm/M11).
//
// A CLAIM rather than a mutex: a reclaim that arrives while one is in flight is REDUNDANT, not
// queued. Waiting would run a second pass over pools the first just emptied, and the whole point of
// the level hysteresis is that one transition produces one reclaim. So TryClaim fails fast and its
// caller treats "not claimed" as "already reclaimed".
//
// The guard owns one instance and both of its executors reach it through Guard.ReclaimClaim(), so
// the two paths cannot grow separate gates. The zero value is usable.
type ReclaimClaim struct {
	running  atomic.Bool
	attempts atomic.Uint64
	wins     atomic.Uint64
	skipped  atomic.Uint64
	// waitMu guards a lazily created broadcast channel so a mandatory pass (pressure/post-close/
	// crisis) can wait for the current holder to return the claim without polling or burning CPU.
	// Automatic redundant passes still use the fail-fast TryClaim.
	waitMu sync.Mutex
	waitCh chan struct{}
}

// TryClaim takes ownership of one reclaim pass.
//
// On success the returned release MUST be called when the pass is finished; it is idempotent. On
// failure both return values are nil/false and the caller must do nothing: another executor owns
// this event.
//
// A nil receiver is a no-op claim (release is a no-op function, claimed is true), so a Guard that
// was never configured - or a caller that reached a nil Guard - keeps the previous behaviour of
// running the pass it was about to run.
func (c *ReclaimClaim) TryClaim() (release func(), claimed bool) {
	if c == nil {
		return func() {}, true
	}
	c.attempts.Add(1)
	if !c.running.CompareAndSwap(false, true) {
		c.skipped.Add(1)
		return nil, false
	}
	c.wins.Add(1)
	var once sync.Once
	return func() {
		once.Do(func() {
			c.running.Store(false)
			c.notifyWaiters()
		})
	}, true
}

// TryClaimWait is the cancellable blocking form for mandatory reclaim obligations that are not
// redundant with the current holder (pressure's cache flush + GC after a guard shed, an explicit
// close-all, or a crisis reset). It first tries the claim and returns immediately when free;
// otherwise it sleeps on the holder's release notification until the claim is won or stop closes.
// Automatic redundant passes keep using fail-fast TryClaim and do not call this.
func (c *ReclaimClaim) TryClaimWait(stop <-chan struct{}) (func(), bool) {
	if c == nil {
		return func() {}, true
	}
	for {
		if claimStopped(stop) {
			return nil, false
		}
		release, claimed := c.TryClaim()
		if claimed {
			if claimStopped(stop) {
				// Cancellation won the race while we were parked fetching/checking the notification
				// channel. Taking ownership after stop would let a dead instance touch the owners;
				// hand the claim straight back instead.
				release()
				return nil, false
			}
			return release, true
		}
		signal := c.waitSignal()
		// Close the release-before-wait race: recheck after obtaining the notification channel.
		release, claimed = c.TryClaim()
		if claimed {
			if claimStopped(stop) {
				release()
				return nil, false
			}
			return release, true
		}
		select {
		case <-signal:
		case <-stop:
			return nil, false
		}
	}
}

func claimStopped(stop <-chan struct{}) bool {
	if stop == nil {
		return false
	}
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

func (c *ReclaimClaim) waitSignal() <-chan struct{} {
	c.waitMu.Lock()
	if c.waitCh == nil {
		c.waitCh = make(chan struct{})
	}
	ch := c.waitCh
	c.waitMu.Unlock()
	return ch
}

func (c *ReclaimClaim) notifyWaiters() {
	c.waitMu.Lock()
	if c.waitCh != nil {
		close(c.waitCh)
		c.waitCh = nil
	}
	c.waitMu.Unlock()
}

// Running reports whether a reclaim pass currently owns the claim. Diagnostics and tests only; no
// decision reads it, because the decision is the CAS inside TryClaim.
func (c *ReclaimClaim) Running() bool {
	if c == nil {
		return false
	}
	return c.running.Load()
}

// ClaimStats is the claim's counters: attempts, passes that won, and passes that were collapsed
// into an in-flight one.
type ClaimStats struct {
	Attempts uint64
	Wins     uint64
	Skipped  uint64
}

// Stats reads the claim counters. They are separately atomic rather than one snapshot: the claim
// only needs them for diagnostics, and a torn read cannot change a decision.
func (c *ReclaimClaim) Stats() ClaimStats {
	if c == nil {
		return ClaimStats{}
	}
	return ClaimStats{
		Attempts: c.attempts.Load(),
		Wins:     c.wins.Load(),
		Skipped:  c.skipped.Load(),
	}
}
