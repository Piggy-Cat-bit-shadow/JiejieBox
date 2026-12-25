// Package uploadbudget carries a Box-scoped BYTE budget for an upload whose backlog lives outside
// any per-stream queue.
//
// # Why a separate budget exists
//
// transport/v2rayxhttp bounds packet-up uploads with a pool that is deeply tied to its own queue
// (logical payload bytes, control/reserve pools, an allocation ledger). That pool cannot cover a
// different data plane, and for MASQUE DATAGRAM there was no aggregate bound at all: each stream's
// send is synchronous into the QUIC DATAGRAM queue, so a slow path leaves one goroutine per stream
// holding a whole TUN read burst (up to 64 packets, ~90 KiB) with nothing bounding the sum. The
// per-device TUN queue bounds the bytes BEFORE the stack dequeues them; the budget bounds the bytes
// that have been dequeued and are waiting behind the QUIC queue.
//
// # What it is not
//
// It is not a queue and it allocates nothing: it is a weighted semaphore over bytes. A caller
// Acquires the payload it is about to hand to a transport, releases the LEASE it received when the
// send returned (or failed), and the budget therefore bounds concurrent in-flight payloads across
// every stream and endpoint sharing it. It does not replace any protocol's own limits; it only makes
// the SUM bounded.
//
// # Why Acquire returns a lease
//
// Only the approved bytes may be released. A single request larger than the whole capacity is
// clamped to it rather than waiting forever - a caller that large is above the budget's resolution,
// and the real bound for one packet is the protocol MTU, not this pool - so "the caller releases the
// n it asked for" is wrong for exactly that case: it would release bytes it never held, drive Used
// below zero and increment the defect counter. The lease records what was actually charged, and
// Release takes the lease, so the request and the charge cannot disagree.
//
// # Fairness and cancellation
//
// Only the head of the waiter list may take capacity, so a stream that churns cannot take every
// release before the others see it. Acquisitions are cancellable: a cancelled wait removes itself
// from the list and never leaves a charge behind; a grant that wins the race with cancellation is
// returned through the same lease path rather than leaked.
package uploadbudget

import (
	"context"
	"sync"
)

// Budget is a byte budget shared by every consumer of one Box.
//
// It is safe for concurrent use. Create it with New; the zero value is not usable and nil is a
// valid "no budget" receiver for every method, which is what an embedder with no platform budget
// gets.
type Budget struct {
	access   sync.Mutex
	capacity int

	used         int
	peak         int
	grantedTotal uint64
	// overReleases counts bytes released by a caller that did not hold them. It must stay zero:
	// a non-zero value means a release path is double-counting, which a total alone would hide.
	overReleases uint64
	waiters      waitList
	// waiting/waitingBytes mirror the wait list so Snapshot is O(1). The previous Snapshot walked
	// the whole list, which made a diagnostic read linear in the number of blocked writers.
	waiting      int
	waitingBytes int
}

// Snapshot is a consistent view of one budget, for diagnostics and for the wiring tests.
type Snapshot struct {
	Capacity int
	Used     int
	Peak     int
	// Waiting is how many acquisitions are asleep, and WaitingBytes is what they are asking for.
	// Together they are the answer to "is the budget actually the thing holding this upload back".
	Waiting      int
	WaitingBytes int
	GrantedBytes uint64
	// OverReleases is a defect counter, not policy: it must be zero.
	OverReleases uint64
}

// New builds a budget with the given capacity in bytes. A non-positive capacity yields a nil
// budget, which charges nothing - the honest representation of "this Box has no budget".
func New(capacity int) *Budget {
	if capacity <= 0 {
		return nil
	}
	return &Budget{capacity: capacity}
}

// Capacity reports the budget's bound, or zero for a nil budget.
func (b *Budget) Capacity() int {
	if b == nil {
		return 0
	}
	return b.capacity
}

// Lease is one granted acquisition.
//
// It records the bytes ACTUALLY charged, which is not always the bytes requested: a request larger
// than the whole capacity is clamped (see Acquire). Release takes the lease rather than a byte count,
// so a caller cannot release more than it holds and the clamp cannot become an over-release.
//
// The zero Lease is "nothing was granted": a nil budget, a non-positive request and a cancelled wait
// all produce it, and releasing it is a no-op. A lease is a value; releasing the same lease twice is
// the caller defect that Snapshot.OverReleases exists to expose.
type Lease struct {
	budget *Budget
	bytes  int
}

// Granted reports how many bytes this lease charged.
func (l Lease) Granted() int {
	return l.bytes
}

// Release returns this lease's bytes to the budget and wakes the head waiter while it fits.
func (l Lease) Release() {
	if l.budget == nil || l.bytes <= 0 {
		return
	}
	l.budget.release(l.bytes)
}

// Acquire waits for room for n bytes and returns the lease that records what was charged.
//
// A nil budget admits immediately with the zero lease. n <= 0 is a no-op. A request above the whole
// capacity is clamped to the capacity: it can never be granted, and waiting forever would turn one
// oversized datagram into a deadlock. The error is the context's cause; the caller must NOT release
// a lease it never received.
func (b *Budget) Acquire(ctx context.Context, n int) (Lease, error) {
	if b == nil || n <= 0 {
		return Lease{}, nil
	}
	if n > b.capacity {
		// A single request above the whole bound cannot ever be granted; clamping keeps the
		// wait monotone instead of turning a large datagram into a deadlock. The LEASE records the
		// clamped number, which is what makes "release what you were charged" true.
		n = b.capacity
	}
	b.access.Lock()
	if b.waiters.Empty() && b.used+n <= b.capacity {
		b.chargeLocked(n)
		b.access.Unlock()
		return Lease{budget: b, bytes: n}, nil
	}
	waiter := &waitEntry{bytes: n, ready: make(chan struct{})}
	element := b.waiters.PushBack(waiter)
	b.waiting++
	b.waitingBytes += n
	b.access.Unlock()

	select {
	case <-waiter.ready:
		return Lease{budget: b, bytes: n}, nil
	case <-ctx.Done():
		b.access.Lock()
		granted := false
		select {
		case <-waiter.ready:
			granted = true
		default:
			b.waiters.Remove(element)
			b.waiting--
			b.waitingBytes -= n
		}
		b.access.Unlock()
		if granted {
			// The grant won the race with cancellation. The caller is not going to use it (it is
			// returning the error), so the charge is released here rather than leaked.
			Lease{budget: b, bytes: n}.Release()
		}
		return Lease{}, context.Cause(ctx)
	}
}

// release returns n bytes previously charged. Caller holds no lock.
func (b *Budget) release(n int) {
	b.access.Lock()
	defer b.access.Unlock()
	if n > b.used {
		b.overReleases += uint64(n - b.used)
		b.used = 0
	} else {
		b.used -= n
	}
	b.grantLocked()
}

func (b *Budget) chargeLocked(n int) {
	b.used += n
	b.grantedTotal += uint64(n)
	if b.used > b.peak {
		b.peak = b.used
	}
}

// grantLocked wakes the head of the wait list while the head fits. Only the HEAD is considered, so
// the ordering is FIFO and a later small request cannot overtake an earlier large one.
func (b *Budget) grantLocked() {
	for {
		front := b.waiters.Front()
		if front == nil {
			return
		}
		waiter := front.Value()
		if b.used+waiter.bytes > b.capacity {
			return
		}
		b.waiters.Remove(front)
		b.waiting--
		b.waitingBytes -= waiter.bytes
		b.chargeLocked(waiter.bytes)
		close(waiter.ready)
	}
}

// Snapshot reports the budget's accounting. A nil budget reports its zero snapshot. Waiting and
// WaitingBytes are maintained counters, so this read is O(1) and never walks the waiter list.
func (b *Budget) Snapshot() Snapshot {
	if b == nil {
		return Snapshot{}
	}
	b.access.Lock()
	defer b.access.Unlock()
	snapshot := Snapshot{
		Capacity:     b.capacity,
		Used:         b.used,
		Peak:         b.peak,
		GrantedBytes: b.grantedTotal,
		OverReleases: b.overReleases,
	}
	snapshot.Waiting = b.waiting
	snapshot.WaitingBytes = b.waitingBytes
	return snapshot
}

// FromContext returns the budget a Box installed in the construction context, or nil.
//
// It is a plain context value rather than a service because the budget is a property of the Box
// that built the object, not a process-wide service: two Boxes in one process each carry their own,
// and a Box that installs none leaves every consumer on its previous behaviour.
func FromContext(ctx context.Context) *Budget {
	if ctx == nil {
		return nil
	}
	budget, _ := ctx.Value(budgetKey{}).(*Budget)
	return budget
}

// WithContext installs the budget for the objects built from ctx.
func WithContext(ctx context.Context, budget *Budget) context.Context {
	if budget == nil {
		return ctx
	}
	return context.WithValue(ctx, budgetKey{}, budget)
}

type budgetKey struct{}

// The wait list is a tiny container type of its own so the accounting methods above read as
// accounting, not as list plumbing.
type waitList struct {
	head *waitElement
	tail *waitElement
	size int
}

func (l *waitList) PushBack(entry *waitEntry) *waitElement {
	element := &waitElement{entry: entry}
	if l.tail == nil {
		l.head = element
	} else {
		l.tail.next = element
		element.previous = l.tail
	}
	l.tail = element
	l.size++
	return element
}

func (l *waitList) Remove(element *waitElement) {
	if element == nil || l.size == 0 {
		return
	}
	if element.previous == nil {
		l.head = element.next
	} else {
		element.previous.next = element.next
	}
	if element.next == nil {
		l.tail = element.previous
	} else {
		element.next.previous = element.previous
	}
	element.previous = nil
	element.next = nil
	l.size--
}

func (l *waitList) Front() *waitElement { return l.head }
func (l *waitList) Empty() bool         { return l.size == 0 }

type waitEntry struct {
	bytes int
	ready chan struct{}
}

type waitElement struct {
	entry    *waitEntry
	previous *waitElement
	next     *waitElement
}

func (e *waitElement) Value() *waitEntry  { return e.entry }
func (e *waitElement) Next() *waitElement { return e.next }
