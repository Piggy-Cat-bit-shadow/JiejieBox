package uploadbudget

// The accounting properties every consumer depends on. They are stated at the budget rather than at
// each data plane because the data planes use it for different payloads and only the invariants are
// shared.

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestABudgetGrantsAndReleasesBytes(t *testing.T) {
	budget := New(1000)
	if err := budget.Acquire(context.Background(), 600); err != nil {
		t.Fatal(err)
	}
	if got := budget.Snapshot().Used; got != 600 {
		t.Fatalf("used = %d, want 600", got)
	}
	budget.Release(600)
	snapshot := budget.Snapshot()
	if snapshot.Used != 0 || snapshot.Peak != 600 {
		t.Fatalf("after release: used=%d peak=%d, want 0/600", snapshot.Used, snapshot.Peak)
	}
}

func TestTheHeadWaiterIsAdmittedFirstAndTheSumIsBounded(t *testing.T) {
	budget := New(1000)
	admitted := make(chan string, 2)
	if err := budget.Acquire(context.Background(), 900); err != nil {
		t.Fatal(err)
	}

	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	go func() {
		defer waitGroup.Done()
		_ = budget.Acquire(context.Background(), 600)
		admitted <- "large"
	}()
	// Wait for the head to be ENQUEUED before starting the second waiter, so the FIFO order this
	// test asserts is the order the list really saw rather than a scheduling coincidence.
	waitForWaiting(t, budget, 1)
	go func() {
		defer waitGroup.Done()
		_ = budget.Acquire(context.Background(), 600)
		admitted <- "small"
	}()
	waitForWaiting(t, budget, 2)

	// 600 held; releasing 600 leaves room for the head (600) and nothing else, so the second
	// waiter must not overtake it.
	budget.Release(900)
	if first := <-admitted; first != "large" {
		t.Fatalf("first admitted = %q, want the FIFO head", first)
	}
	// The head now holds 600; releasing it admits the second 600.
	budget.Release(600)
	if second := <-admitted; second != "small" {
		t.Fatalf("second admitted = %q", second)
	}
	budget.Release(600)
	waitGroup.Wait()
	if used := budget.Snapshot().Used; used != 0 {
		t.Fatalf("used = %d after everything was released", used)
	}
}

func TestACancelledWaitLeavesNoCharge(t *testing.T) {
	budget := New(1000)
	if err := budget.Acquire(context.Background(), 900); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- budget.Acquire(ctx, 400) }()
	time.Sleep(20 * time.Millisecond)
	if waiting := budget.Snapshot().Waiting; waiting != 1 {
		t.Fatalf("waiting = %d, want 1", waiting)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled wait must return the context's error")
	}
	snapshot := budget.Snapshot()
	if snapshot.Waiting != 0 || snapshot.Used != 900 {
		t.Fatalf("after cancel: waiting=%d used=%d, want 0/900", snapshot.Waiting, snapshot.Used)
	}
}

func TestAnOverReleaseIsCountedAndClamped(t *testing.T) {
	budget := New(1000)
	if err := budget.Acquire(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
	budget.Release(400)
	snapshot := budget.Snapshot()
	if snapshot.Used != 0 {
		t.Fatalf("used = %d, want 0", snapshot.Used)
	}
	if snapshot.OverReleases != 300 {
		t.Fatalf("overReleases = %d, want 300", snapshot.OverReleases)
	}
}

// waitForWaiting blocks until the budget reports exactly this many sleeping acquisitions.
//
// Polling rather than sleeping: under -race the goroutine that is supposed to enqueue can take an
// order of magnitude longer to be scheduled, and a fixed sleep turned that into a flaky assertion
// (measured once, at 20 ms, in the WSL race run).
func waitForWaiting(t *testing.T, budget *Budget, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if budget.Snapshot().Waiting == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("budget never reached %d waiting acquisitions (last: %+v)", want, budget.Snapshot())
}

func TestANilBudgetAdmitsEverything(t *testing.T) {
	var budget *Budget
	if err := budget.Acquire(context.Background(), 1<<30); err != nil {
		t.Fatalf("a nil budget must admit: %v", err)
	}
	budget.Release(1 << 30)
	if snapshot := budget.Snapshot(); snapshot != (Snapshot{}) {
		t.Fatalf("nil snapshot = %+v", snapshot)
	}
	if capacity := budget.Capacity(); capacity != 0 {
		t.Fatalf("nil capacity = %d", capacity)
	}
}
