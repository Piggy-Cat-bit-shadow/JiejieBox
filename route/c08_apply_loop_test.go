package route

// C-08: the keep-idle keeper call must not run inside Start.
//
// The C lane measured ReferenceManager.Start -> update -> applyKeepIdle -> keeper.SetKeepIdleConnections
// blocking for 251 ms and able to block indefinitely: sing-mux closes idle connections while holding a mutex
// that its own offer path holds across a dial.
//
// What must stay synchronous is the ELIGIBILITY decision - a reference that Start reports as established has
// to be protected before Start returns. What moves is the external keeper call, into one serialised loop.

import (
	"sync"
	"testing"
	"time"
)

// blockingKeeper models an owner whose keeper is held by its own dial path.
type blockingKeeper struct {
	mu      sync.Mutex
	engaged chan struct{}
	release chan struct{}
	once    sync.Once
	calls   int
	last    bool
}

func newBlockingKeeper() *blockingKeeper {
	return &blockingKeeper{engaged: make(chan struct{}), release: make(chan struct{})}
}

func (k *blockingKeeper) SetKeepIdleConnections(keep bool) {
	k.once.Do(func() { close(k.engaged) })
	<-k.release
	k.mu.Lock()
	k.calls++
	k.last = keep
	k.mu.Unlock()
}

func (k *blockingKeeper) counts() (int, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls, k.last
}

// TestEnqueueApplyDoesNotBlockTheCaller is the regression: enqueueing is what Start does now.
func TestEnqueueApplyDoesNotBlockTheCaller(t *testing.T) {
	manager := &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
	go manager.applyLoop()
	defer manager.stopApply()

	keeper := newBlockingKeeper()
	defer close(keeper.release)

	done := make(chan struct{})
	go func() {
		manager.enqueueApply(idleTarget{value: keeper, keeper: keeper, keep: true})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("enqueueApply blocked; a keeper call must never run on the caller's goroutine")
	}

	// The loop is now inside the keeper; that is expected and is exactly why it is off the caller.
	<-keeper.engaged
}

// TestTheApplyLoopDropsStaleDecisionsPerOwner pins the coalescing contract: one decision per owner, the
// newest one. Replaying the intermediate state is what the review objected to.
func TestTheApplyLoopDropsStaleDecisionsPerOwner(t *testing.T) {
	manager := &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
	keeper := &countingKeeper{}
	// Both decisions are enqueued BEFORE the loop starts, which is what makes this a test of
	// coalescing rather than of scheduling.
	//
	// With the loop already running, the goroutine can pick the first decision up and call the
	// keeper before the second one is enqueued. That is two decisions that were never pending at
	// the same time - not a stale replay - so the call count becomes 2 and the assertion below
	// fails on a loaded machine. Measured: 0/10 in isolation, and it failed once inside the full
	// package run.
	manager.enqueueApply(idleTarget{value: keeper, keeper: keeper, keep: true})
	manager.enqueueApply(idleTarget{value: keeper, keeper: keeper, keep: false})
	go manager.applyLoop()
	defer manager.stopApply()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if calls, last := keeper.snapshot(); calls >= 1 && !last {
			time.Sleep(50 * time.Millisecond) // give a buggy replay a chance to show up
			calls, last = keeper.snapshot()
			if calls != 1 {
				t.Fatalf("the loop delivered %d calls for one owner; only the newest decision may run", calls)
			}
			if last {
				t.Fatal("the newest decision was keep=false, but the last delivered value is keep=true")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	calls, last := keeper.snapshot()
	t.Fatalf("the loop delivered %d calls (last keep=%v), want exactly 1 with keep=false", calls, last)
}

// TestTheApplyLoopDeliversEveryOwner: coalescing is per owner, not global.
func TestTheApplyLoopDeliversEveryOwner(t *testing.T) {
	manager := &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
	go manager.applyLoop()
	defer manager.stopApply()

	first := &countingKeeper{}
	second := &countingKeeper{}
	manager.enqueueApply(idleTarget{value: first, keeper: first, keep: true})
	manager.enqueueApply(idleTarget{value: second, keeper: second, keep: false})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		firstCalls, firstKeep := first.snapshot()
		secondCalls, secondKeep := second.snapshot()
		if firstCalls == 1 && firstKeep && secondCalls == 1 && !secondKeep {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	firstCalls, firstKeep := first.snapshot()
	secondCalls, secondKeep := second.snapshot()
	t.Fatalf("owners were not both delivered: first=(%d,%v) second=(%d,%v)",
		firstCalls, firstKeep, secondCalls, secondKeep)
}

// TestStopApplyIsIdempotentAndWaits pins the close barrier: stop twice is fine, and a keeper call in flight
// is waited for rather than abandoned.
func TestStopApplyIsIdempotentAndWaits(t *testing.T) {
	manager := &ReferenceManager{
		applySignal: make(chan struct{}, 1),
		applyStop:   make(chan struct{}),
		applyDone:   make(chan struct{}),
	}
	go manager.applyLoop()

	keeper := newBlockingKeeper()
	manager.enqueueApply(idleTarget{value: keeper, keeper: keeper, keep: true})
	<-keeper.engaged

	stopped := make(chan struct{})
	go func() {
		manager.stopApply()
		manager.stopApply()
		close(stopped)
	}()

	select {
	case <-stopped:
		t.Fatal("stopApply returned while a keeper call was still in flight")
	case <-time.After(100 * time.Millisecond):
	}

	close(keeper.release)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stopApply did not return after the keeper call finished")
	}
}

// TestEnqueueWithoutALoopKeepsTheOldBehaviour covers a manager that was never started (tests, embedders).
func TestEnqueueWithoutALoopKeepsTheOldBehaviour(t *testing.T) {
	manager := &ReferenceManager{}
	keeper := &countingKeeper{}

	manager.enqueueApply(idleTarget{value: keeper, keeper: keeper, keep: true})

	if calls, last := keeper.snapshot(); calls != 1 || !last {
		t.Fatalf("without a loop the keeper must be called synchronously, got %d calls (keep=%v)", calls, last)
	}
}

type countingKeeper struct {
	mu    sync.Mutex
	calls int
	last  bool
}

func (k *countingKeeper) SetKeepIdleConnections(keep bool) {
	k.mu.Lock()
	k.calls++
	k.last = keep
	k.mu.Unlock()
}

func (k *countingKeeper) snapshot() (int, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls, k.last
}
