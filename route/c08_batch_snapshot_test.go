package route

// C-08, second pass: a decision already taken into a batch must not run after a newer one.
//
// The worker takes the whole pending list at once. If the first owner's keeper blocks, any decision for a
// second owner that came along in the same batch still runs afterwards - even if that owner has meanwhile been
// re-decided. Enqueue-time coalescing cannot see this, because the batch is already out of the queue.
//
// Two things are pinned here:
//   * a superseded decision is skipped, and the owner's newest decision is the one that lands;
//   * the waitApplied barrier still completes, because a superseded decision counts as resolved.

import (
	"sync"
	"testing"
	"time"
)

// gatedKeeper blocks inside its first call until released, and records every value it receives.
type gatedKeeper struct {
	mu      sync.Mutex
	values  []bool
	entered chan struct{}
	release chan struct{}
	once    sync.Once
	block   bool
}

func newGatedKeeper(block bool) *gatedKeeper {
	return &gatedKeeper{entered: make(chan struct{}), release: make(chan struct{}), block: block}
}

func (k *gatedKeeper) SetKeepIdleConnections(keep bool) {
	if k.block {
		k.once.Do(func() { close(k.entered) })
		<-k.release
	}
	k.mu.Lock()
	k.values = append(k.values, keep)
	k.mu.Unlock()
}

func (k *gatedKeeper) received() []bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]bool(nil), k.values...)
}

func newApplyManager() *ReferenceManager {
	return &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
}

// TestASupersededDecisionInATakenBatchIsSkipped is the regression Codex asked for: A blocks, B=false is
// already in the batch, then B is re-decided to true; releasing A must not apply B=false.
func TestASupersededDecisionInATakenBatchIsSkipped(t *testing.T) {
	manager := newApplyManager()

	blocker := newGatedKeeper(true)
	owner := newGatedKeeper(false)

	// Enqueue BEFORE the loop starts: that is what makes "the batch" the exact set enqueued here, instead of
	// leaving a scheduling window where only the first decision was taken.
	manager.enqueueApply(idleTarget{value: blocker, keeper: blocker, keep: true})
	manager.enqueueApply(idleTarget{value: owner, keeper: owner, keep: false})
	go manager.applyLoop()
	defer manager.stopApply()

	// The batch is being taken and the first owner is now inside its keeper.
	select {
	case <-blocker.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the loop never reached the blocking owner")
	}

	// Re-decide the second owner while its old decision is already in the running batch.
	manager.enqueueApply(idleTarget{value: owner, keeper: owner, keep: true})

	close(blocker.release)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got := owner.received()
		if len(got) > 0 {
			if len(got) > 1 {
				t.Fatalf("the owner received %v; the superseded decision must not run", got)
			}
			if !got[0] {
				t.Fatalf("the owner received keep=%v; only the newest decision (true) may be applied", got[0])
			}
			if !manager.waitApplied(2 * time.Second) {
				t.Fatal("the barrier did not complete after a superseded decision")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the owner never received a decision")
}

// TestTheBarrierCompletesAfterCoalescing: enqueue+coalesce must leave applied == enqueued.
func TestTheBarrierCompletesAfterCoalescing(t *testing.T) {
	manager := newApplyManager()

	owner := newGatedKeeper(false)
	// All five decisions exist before the loop can take a batch, so no keeper call can happen between them.
	for i := 0; i < 5; i++ {
		manager.enqueueApply(idleTarget{value: owner, keeper: owner, keep: i%2 == 0})
	}
	go manager.applyLoop()
	defer manager.stopApply()
	if !manager.waitApplied(3 * time.Second) {
		t.Fatalf("barrier stuck: applied=%d enqueued=%d",
			manager.applyApplied.Load(), manager.applyEnqueued.Load())
	}
	if got := owner.received(); len(got) != 1 || !got[0] {
		t.Fatalf("coalesced decisions delivered %v, want exactly one keep=true", got)
	}
}

// TestShutdownIsBoundedWhenAKeeperNeverReturns: the 2s ceiling must actually be exercised.
func TestShutdownIsBoundedWhenAKeeperNeverReturns(t *testing.T) {
	manager := newApplyManager()
	go manager.applyLoop()

	stuck := newGatedKeeper(true)
	manager.enqueueApply(idleTarget{value: stuck, keeper: stuck, keep: true})
	select {
	case <-stuck.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the keeper was never entered")
	}

	start := time.Now()
	manager.stopApply()
	elapsed := time.Since(start)
	close(stuck.release)

	if elapsed > applyShutdownTimeout+time.Second {
		t.Fatalf("stopApply waited %s, past its %s ceiling", elapsed, applyShutdownTimeout)
	}
	if elapsed < applyShutdownTimeout/2 {
		t.Fatalf("stopApply returned in %s, which means it did not wait at all", elapsed)
	}
}

// TestTheSequenceTableReleasesReplacedOwners pins the lifecycle Codex asked about: a provider that replaces an
// owner repeatedly must not leave the manager holding every old object.
func TestTheSequenceTableReleasesReplacedOwners(t *testing.T) {
	manager := newApplyManager()
	go manager.applyLoop()
	defer manager.stopApply()

	holders := make([]*gatedKeeper, 0, 10)
	for i := 0; i < 10; i++ {
		// A fresh owner object each round, as a provider replace produces.
		next := newGatedKeeper(false)
		holders = append(holders, next)
		manager.enqueueApply(idleTarget{value: next, keeper: next, keep: i%2 == 0})
	}

	if !manager.waitApplied(3 * time.Second) {
		t.Fatalf("barrier stuck: applied=%d enqueued=%d",
			manager.applyApplied.Load(), manager.applyEnqueued.Load())
	}

	manager.applyPending.access.Lock()
	remaining := len(manager.applyPending.latest)
	manager.applyPending.access.Unlock()
	if remaining != 0 {
		t.Fatalf("the sequence table still holds %d owners after the queue drained", remaining)
	}
}

// TestStopDropsTheAbandonedBatchAndPendingDecisions is the shutdown scenario the review described, with the
// accounting it asked for: three decisions, A blocked, B in the same batch, C still pending.
func TestStopDropsTheAbandonedBatchAndPendingDecisions(t *testing.T) {
	manager := newApplyManager()

	blocker := newGatedKeeper(true)
	inBatch := newGatedKeeper(false)
	pending := newGatedKeeper(false)

	// A and B are enqueued before the loop starts, so the first batch is exactly {A, B}; C arrives while A
	// holds the worker and stays in the pending list.
	manager.enqueueApply(idleTarget{value: blocker, keeper: blocker, keep: true})
	manager.enqueueApply(idleTarget{value: inBatch, keeper: inBatch, keep: true})
	go manager.applyLoop()

	select {
	case <-blocker.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the loop never reached the blocking owner")
	}
	manager.enqueueApply(idleTarget{value: pending, keeper: pending, keep: true})

	stopped := make(chan struct{})
	go func() {
		manager.stopApply()
		close(stopped)
	}()

	// Deterministic ordering: wait until the stop signal is actually closed, which is what makes the worker's
	// next check see it. No sleep, no scheduling guess.
	select {
	case <-manager.applyStop:
	case <-time.After(2 * time.Second):
		t.Fatal("the stop signal was never closed")
	}

	close(blocker.release)
	<-stopped

	if got := inBatch.received(); len(got) != 0 {
		t.Fatalf("a decision in the abandoned batch reached its keeper: %v", got)
	}
	if got := pending.received(); len(got) != 0 {
		t.Fatalf("a pending decision reached its keeper after teardown: %v", got)
	}

	manager.applyPending.access.Lock()
	remainingTargets := len(manager.applyPending.targets)
	remainingOwners := len(manager.applyPending.latest)
	stoppedFlag := manager.applyPending.stopped
	manager.applyPending.access.Unlock()

	if remainingTargets != 0 || remainingOwners != 0 {
		t.Fatalf("teardown kept references: targets=%d owners=%d", remainingTargets, remainingOwners)
	}
	if !stoppedFlag {
		t.Fatal("the manager did not record that it stopped")
	}

	// The accounting the review asked for: every enqueued decision is resolved, so the barrier completes.
	if applied, enqueued := manager.applyApplied.Load(), manager.applyEnqueued.Load(); applied != enqueued {
		t.Fatalf("accounting is short: applied=%d enqueued=%d (a decision in the abandoned batch was not settled)",
			applied, enqueued)
	}
	if !manager.waitApplied(2 * time.Second) {
		t.Fatal("the barrier did not complete after teardown")
	}

	// A decision enqueued after teardown must be resolved without touching a keeper.
	late := newGatedKeeper(false)
	manager.enqueueApply(idleTarget{value: late, keeper: late, keep: true})
	if got := late.received(); len(got) != 0 {
		t.Fatalf("a decision enqueued after teardown reached its keeper: %v", got)
	}
	if applied, enqueued := manager.applyApplied.Load(), manager.applyEnqueued.Load(); applied != enqueued {
		t.Fatalf("a post-teardown decision broke the accounting: applied=%d enqueued=%d", applied, enqueued)
	}
}
