package route

// P22 / X06: the keep-idle apply queue under backpressure, and its close.
//
// C-08 moved the keeper call off Start into one serialised loop (c08_apply_loop_test.go). That file
// pins the reason it moved. What it does not pin is the pair this file is about: what the queue owes
// the CALLER while a keeper is stuck (backpressure must not reach the eligibility pass), and what it
// owes an OWNER when Close arrives mid-backpressure (nothing may be delivered after teardown began,
// the close must be bounded, and the completion barrier must not hang on the decisions it abandoned).
//
// Everything here is barrier-driven: the keeper blocks on a channel, so "the loop is inside a call"
// and "the queue holds N undelivered decisions" are observed states, not sleeps.

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// d10bStuckKeeper blocks inside its first call until released, and counts calls per owner value.
type d10bStuckKeeper struct {
	name    string
	engaged chan struct{}
	release chan struct{}
	once    sync.Once

	access sync.Mutex
	calls  int
	last   bool
}

func newD10bStuckKeeper(name string) *d10bStuckKeeper {
	return &d10bStuckKeeper{name: name, engaged: make(chan struct{}), release: make(chan struct{})}
}

func (k *d10bStuckKeeper) SetKeepIdleConnections(keep bool) {
	k.once.Do(func() { close(k.engaged) })
	<-k.release
	k.access.Lock()
	k.calls++
	k.last = keep
	k.access.Unlock()
}

func (k *d10bStuckKeeper) snapshot() (int, bool) {
	k.access.Lock()
	defer k.access.Unlock()
	return k.calls, k.last
}

// TestTheApplyQueueAbsorbsBackpressureWithoutBlockingItsCaller is the P22 property at the enqueue
// edge: the eligibility pass may be holding no lock at all, but it must also never wait on an owner
// whose keeper is stuck. 500 decisions against a stuck keeper must all be recorded before the keeper
// returns a single call.
func TestTheApplyQueueAbsorbsBackpressureWithoutBlockingItsCaller(t *testing.T) {
	manager := &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
	go manager.applyLoop()
	t.Cleanup(manager.stopApply)

	stuck := newD10bStuckKeeper("stuck")
	manager.enqueueApply(idleTarget{value: stuck, keeper: stuck, keep: true})
	select {
	case <-stuck.engaged:
	case <-time.After(2 * time.Second):
		t.Fatal("the apply loop never entered the stuck keeper")
	}

	// While the loop is inside that call, every further decision must be absorbed.
	others := make([]*d10bCountingKeeper, 200)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for index := 0; index < 500; index++ {
			if index < len(others) {
				others[index] = &d10bCountingKeeper{}
				manager.enqueueApply(idleTarget{value: others[index], keeper: others[index], keep: false})
				continue
			}
			manager.enqueueApply(idleTarget{value: stuck, keeper: stuck, keep: false})
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("enqueueApply blocked while a keeper was stuck: backpressure reached the eligibility pass")
	}
	require.Equal(t, uint64(501), manager.applyEnqueued.Load(),
		"the queue did not record every decision; the coalescing accounting lost %d",
		501-manager.applyEnqueued.Load())

	// Coalescing is per owner: the 300 repeats for the stuck owner must not become 300 calls. The
	// replaced decisions are counted as resolved even though they are never delivered, so applied is
	// already non-zero - what matters is that it cannot have caught up with the decisions the stuck
	// keeper is still holding back.
	require.Less(t, manager.applyApplied.Load(), manager.applyEnqueued.Load(),
		"a decision was reported resolved before the keeper call it waits behind ran")

	close(stuck.release)
	require.True(t, manager.waitApplied(5*time.Second),
		"the completion barrier never converged after the keeper was released")

	// Two deliveries for the stuck owner: the call already in flight when the repeats arrived, then
	// the newest decision once the loop reached it. Its last value must be the newest one.
	totalCalls := 0
	for index, other := range others {
		calls, keep := other.snapshot()
		if calls != 1 {
			t.Fatalf("owner %d received %d calls; every distinct owner must receive exactly one", index, calls)
		}
		if keep {
			t.Fatalf("owner %d received keep=true, but its newest decision was keep=false", index)
		}
		totalCalls += calls
	}
	stuckCalls, stuckLast := stuck.snapshot()
	require.Equal(t, 2, stuckCalls,
		"the stuck owner received %d calls, want 2: the one already in flight plus its newest "+
			"coalesced decision, and nothing for the 300 repeats", stuckCalls)
	require.False(t, stuckLast, "the stuck owner's last delivered value is not its newest decision")
	require.Equal(t, 200, totalCalls, "every distinct owner must receive exactly one call")
}

// TestStopApplyDuringBackpressureIsBoundedAndDeliversNothingAfterwards is the X06 half: Close while
// the queue is backed up behind a stuck owner.
//
// Three separate promises, all of which a single "it returned" assertion would miss:
//   - the close is BOUNDED even though the in-flight keeper never returns (applyShutdownTimeout);
//   - the decisions it abandons are NEVER delivered - a keeper call after teardown began would touch
//     an owner the manager no longer owns;
//   - the barrier still converges, so nothing waits for the abandoned decisions forever.
func TestStopApplyDuringBackpressureIsBoundedAndDeliversNothingAfterwards(t *testing.T) {
	manager := &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
	go manager.applyLoop()

	stuck := newD10bStuckKeeper("stuck")
	manager.enqueueApply(idleTarget{value: stuck, keeper: stuck, keep: true})
	select {
	case <-stuck.engaged:
	case <-time.After(2 * time.Second):
		t.Fatal("the apply loop never entered the stuck keeper")
	}

	queued := make([]*d10bCountingKeeper, 200)
	for index := range queued {
		queued[index] = &d10bCountingKeeper{}
		manager.enqueueApply(idleTarget{value: queued[index], keeper: queued[index], keep: false})
	}
	require.Equal(t, uint64(201), manager.applyEnqueued.Load())

	// The barrier must not claim the queued decisions are applied while they are still waiting.
	require.False(t, manager.waitApplied(50*time.Millisecond),
		"waitApplied reported every decision applied while 200 were still queued behind a stuck keeper")

	started := time.Now()
	stopped := make(chan struct{})
	go func() {
		manager.stopApply()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(applyShutdownTimeout + 3*time.Second):
		t.Fatal("stopApply never returned with a keeper stuck in flight: teardown is unbounded")
	}
	elapsed := time.Since(started)
	require.GreaterOrEqual(t, elapsed, applyShutdownTimeout,
		"stopApply returned in %v, before its own budget: the fixture never exercised the bound", elapsed)

	// Nothing may have reached the abandoned owners.
	for index, owner := range queued {
		if calls, _ := owner.snapshot(); calls != 0 {
			t.Fatalf("owner %d received %d keeper calls after teardown began", index, calls)
		}
	}

	// The abandoned decisions are resolved for the barrier, but the call already inside the owner is
	// still running, so the barrier must stay short until that one returns. A barrier that converged
	// here would be reporting a keeper call as applied while it is still blocked inside the owner.
	require.False(t, manager.waitApplied(50*time.Millisecond),
		"waitApplied claimed the in-flight keeper call was applied while it was still blocked")

	// The owner already inside a call is allowed to finish; releasing it must deliver exactly that one
	// call and nothing else, and converge the barrier.
	close(stuck.release)
	require.Eventually(t, func() bool {
		calls, _ := stuck.snapshot()
		return calls == 1
	}, 2*time.Second, 5*time.Millisecond,
		"the in-flight keeper call did not complete after the owner was released")
	require.True(t, manager.waitApplied(2*time.Second),
		"the completion barrier never converged after the in-flight keeper call returned")
	for index, owner := range queued {
		if calls, _ := owner.snapshot(); calls != 0 {
			t.Fatalf("owner %d received a keeper call after stopApply returned", index)
		}
	}
}

// d10bCountingKeeper records deliveries without blocking, so the loop can drain a batch of owners
// after the one intentionally stuck keeper has been released.
type d10bCountingKeeper struct {
	access sync.Mutex
	calls  int
	last   bool
}

func (k *d10bCountingKeeper) SetKeepIdleConnections(keep bool) {
	k.access.Lock()
	k.calls++
	k.last = keep
	k.access.Unlock()
}

func (k *d10bCountingKeeper) snapshot() (int, bool) {
	k.access.Lock()
	defer k.access.Unlock()
	return k.calls, k.last
}
