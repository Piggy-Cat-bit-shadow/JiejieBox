package uploadbudget

// The accounting properties every consumer depends on. They are stated at the budget rather than at
// each data plane because the data planes use it for different payloads and only the invariants are
// shared.
//
// The lease is part of those invariants: the caller releases what the budget CHARGED, never what the
// caller asked for. A request above the whole capacity is clamped, so "release n" was wrong exactly
// there - it released bytes nobody held, drove Used below zero and incremented the defect counter.

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestABudgetGrantsAndReleasesBytes(t *testing.T) {
	budget := New(1000)
	lease, err := budget.Acquire(context.Background(), 600)
	if err != nil {
		t.Fatal(err)
	}
	if got := budget.Snapshot().Used; got != 600 {
		t.Fatalf("used = %d, want 600", got)
	}
	if got := lease.Granted(); got != 600 {
		t.Fatalf("granted = %d, want 600", got)
	}
	lease.Release()
	snapshot := budget.Snapshot()
	if snapshot.Used != 0 || snapshot.Peak != 600 {
		t.Fatalf("after release: used=%d peak=%d, want 0/600", snapshot.Used, snapshot.Peak)
	}
	if snapshot.OverReleases != 0 {
		t.Fatalf("overReleases = %d, want 0", snapshot.OverReleases)
	}
}

// TestAnOversizedRequestIsChargedAndReleasedAsGranted is the case the lease exists for: a request
// above the whole capacity is clamped to it, and the caller must return the clamped grant.
func TestAnOversizedRequestIsChargedAndReleasedAsGranted(t *testing.T) {
	budget := New(1000)
	lease, err := budget.Acquire(context.Background(), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if got := lease.Granted(); got != 1000 {
		t.Fatalf("granted = %d, want the whole capacity 1000, not the request", got)
	}
	snapshot := budget.Snapshot()
	if snapshot.Used != 1000 || snapshot.GrantedBytes != 1000 {
		t.Fatalf("used=%d granted=%d, want 1000/1000", snapshot.Used, snapshot.GrantedBytes)
	}
	lease.Release()
	snapshot = budget.Snapshot()
	if snapshot.Used != 0 {
		t.Fatalf("used = %d after releasing the clamped lease, want 0", snapshot.Used)
	}
	if snapshot.OverReleases != 0 {
		t.Fatalf("overReleases = %d, want 0: the clamped request must not become an over-release",
			snapshot.OverReleases)
	}
	// And the accounting is still usable by the next caller.
	next, err := budget.Acquire(context.Background(), 500)
	if err != nil {
		t.Fatal(err)
	}
	if used := budget.Snapshot().Used; used != 500 {
		t.Fatalf("used = %d, want 500", used)
	}
	next.Release()
}

func TestTheHeadWaiterIsAdmittedFirstAndTheSumIsBounded(t *testing.T) {
	budget := New(1000)
	admitted := make(chan string, 2)
	leases := make(chan Lease, 2)
	head, err := budget.Acquire(context.Background(), 900)
	if err != nil {
		t.Fatal(err)
	}

	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	go func() {
		defer waitGroup.Done()
		lease, _ := budget.Acquire(context.Background(), 600)
		leases <- lease
		admitted <- "large"
	}()
	// Wait for the head to be ENQUEUED before starting the second waiter, so the FIFO order this
	// test asserts is the order the list really saw rather than a scheduling coincidence.
	waitForWaiting(t, budget, 1)
	go func() {
		defer waitGroup.Done()
		lease, _ := budget.Acquire(context.Background(), 600)
		leases <- lease
		admitted <- "small"
	}()
	waitForWaiting(t, budget, 2)
	if waitingBytes := budget.Snapshot().WaitingBytes; waitingBytes != 1200 {
		t.Fatalf("waitingBytes = %d, want 1200", waitingBytes)
	}

	// 600 held; releasing 900 leaves room for the head (600) and nothing else, so the second
	// waiter must not overtake it.
	head.Release()
	if first := <-admitted; first != "large" {
		t.Fatalf("first admitted = %q, want the FIFO head", first)
	}
	// The head now holds 600; releasing it admits the second 600.
	firstLease := <-leases
	firstLease.Release()
	if second := <-admitted; second != "small" {
		t.Fatalf("second admitted = %q", second)
	}
	secondLease := <-leases
	secondLease.Release()
	waitGroup.Wait()
	if used := budget.Snapshot().Used; used != 0 {
		t.Fatalf("used = %d after everything was released", used)
	}
}

func TestACancelledWaitLeavesNoCharge(t *testing.T) {
	budget := New(1000)
	head, err := budget.Acquire(context.Background(), 900)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	type waitResult struct {
		lease Lease
		err   error
	}
	done := make(chan waitResult, 1)
	go func() {
		lease, waitErr := budget.Acquire(ctx, 400)
		done <- waitResult{lease: lease, err: waitErr}
	}()
	time.Sleep(20 * time.Millisecond)
	if waiting := budget.Snapshot().Waiting; waiting != 1 {
		t.Fatalf("waiting = %d, want 1", waiting)
	}
	if waitingBytes := budget.Snapshot().WaitingBytes; waitingBytes != 400 {
		t.Fatalf("waitingBytes = %d, want 400", waitingBytes)
	}
	cancel()
	result := <-done
	if result.err == nil {
		t.Fatal("a cancelled wait must return the context's error")
	}
	if result.lease.Granted() != 0 {
		t.Fatalf("a cancelled wait returned a lease for %d bytes", result.lease.Granted())
	}
	snapshot := budget.Snapshot()
	if snapshot.Waiting != 0 || snapshot.Used != 900 {
		t.Fatalf("after cancel: waiting=%d used=%d, want 0/900", snapshot.Waiting, snapshot.Used)
	}
	if snapshot.WaitingBytes != 0 {
		t.Fatalf("after cancel: waitingBytes = %d, want 0", snapshot.WaitingBytes)
	}
	head.Release()
	if used := budget.Snapshot().Used; used != 0 {
		t.Fatalf("used = %d after the head was released", used)
	}
}

// TestReleasingALeaseTwiceIsCountedAndClamped keeps the defect counter meaningful: over-release is
// still possible through a caller bug, and it must not move Used below zero.
func TestReleasingALeaseTwiceIsCountedAndClamped(t *testing.T) {
	budget := New(1000)
	lease, err := budget.Acquire(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	lease.Release()
	lease.Release() // caller defect: the same lease returned twice
	snapshot := budget.Snapshot()
	if snapshot.Used != 0 {
		t.Fatalf("used = %d, want 0", snapshot.Used)
	}
	if snapshot.OverReleases != 100 {
		t.Fatalf("overReleases = %d, want 100", snapshot.OverReleases)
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
	lease, err := budget.Acquire(context.Background(), 1<<30)
	if err != nil {
		t.Fatalf("a nil budget must admit: %v", err)
	}
	if lease.Granted() != 0 {
		t.Fatalf("a nil budget granted %d bytes", lease.Granted())
	}
	lease.Release()
	if snapshot := budget.Snapshot(); snapshot != (Snapshot{}) {
		t.Fatalf("nil snapshot = %+v", snapshot)
	}
	if capacity := budget.Capacity(); capacity != 0 {
		t.Fatalf("nil capacity = %d", capacity)
	}
}

func TestANonPositiveRequestGrantsNothing(t *testing.T) {
	budget := New(1000)
	for _, requested := range []int{0, -1} {
		lease, err := budget.Acquire(context.Background(), requested)
		if err != nil {
			t.Fatalf("Acquire(%d) = %v", requested, err)
		}
		if lease.Granted() != 0 {
			t.Fatalf("Acquire(%d) granted %d", requested, lease.Granted())
		}
		lease.Release()
	}
	if used := budget.Snapshot().Used; used != 0 {
		t.Fatalf("used = %d, want 0", used)
	}
}
