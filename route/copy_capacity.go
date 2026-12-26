package route

import (
	"sort"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
)

// copyCapacityGeneration is one network generation's observed stream-copy capacity ledger.
//
// The observer callbacks run on copy goroutines at each acquired/released buffer boundary and
// update only atomics in this small bucket. There is no per-buffer map, pointer retention or
// lock: buffers retain the *BufferObserver (and therefore this bucket) only while they are
// alive. A bucket is created only when observation is enabled and a stream copy starts.
type copyCapacityGeneration struct {
	generation uint64
	manager    *ConnectionManager
	observer   *buf.BufferObserver

	activeCopies atomic.Int64
	outstanding  atomic.Int64
	acquireCount atomic.Uint64
	currentReq   atomic.Int64
	currentBack  atomic.Int64
	peakReq      atomic.Int64
	peakBack     atomic.Int64
	grantedReq   atomic.Uint64
	grantedBack  atomic.Uint64
}

func newCopyCapacityGeneration(manager *ConnectionManager, generation uint64) *copyCapacityGeneration {
	bucket := &copyCapacityGeneration{generation: generation, manager: manager}
	bucket.observer = &buf.BufferObserver{
		OnAcquire: bucket.acquired,
		OnRelease: bucket.released,
	}
	return bucket
}

func copyCapacityUpdateMax(target *atomic.Int64, value int64) {
	for {
		current := target.Load()
		if value <= current {
			return
		}
		if target.CompareAndSwap(current, value) {
			return
		}
	}
}

func (b *copyCapacityGeneration) acquired(requested, backing int) {
	b.grantedReq.Add(uint64(requested))
	b.grantedBack.Add(uint64(backing))
	b.acquireCount.Add(1)
	b.outstanding.Add(1)
	copyCapacityUpdateMax(&b.peakReq, b.currentReq.Add(int64(requested)))
	copyCapacityUpdateMax(&b.peakBack, b.currentBack.Add(int64(backing)))
}

func (b *copyCapacityGeneration) released(requested, backing int) {
	// Returned bytes/count are exactly granted minus current after every completed
	// operation. Deriving them in copyCapacityStatsFor saves three atomic RMWs on every
	// final buffer release while keeping all exported fields and their quiescent values.
	b.currentReq.Add(-int64(requested))
	b.currentBack.Add(-int64(backing))
	if b.outstanding.Add(-1) == 0 {
		b.manager.maybePruneCopyCapacity(b)
	}
}

// EnableCopyBufferObservation turns on the optional sing buffer-capacity hook for stream copies
// started by this manager from now on. It is one atomic store and does nothing to copies already
// running (they have no buffer observer attached). The active Power Report recording sample is
// the only production caller; a process without an active recorder pays no per-buffer callbacks.
func (m *ConnectionManager) EnableCopyBufferObservation() {
	m.copyCapacityObservation.Store(true)
}

// DisableCopyBufferObservation closes observation eligibility for new stream copies. Copies
// started earlier keep their observer, so already-borrowed buffers still debit their original
// generation bucket at final Release even after the report recording stopped. A later recording
// sample may enable observation again; stopping the recorder itself never does.
func (m *ConnectionManager) DisableCopyBufferObservation() {
	m.copyCapacityObservation.Store(false)
}

// CopyBufferObservationEnabled reports whether new stream copies will attach the observer.
func (m *ConnectionManager) CopyBufferObservationEnabled() bool {
	return m.copyCapacityObservation.Load()
}

func (m *ConnectionManager) copyCapacityForOwner(owner *copyOwner) *copyCapacityGeneration {
	if owner == nil {
		return nil
	}
	if owner.copyCapacity != nil {
		return owner.copyCapacity
	}
	generation := m.generation.Load()
	if owner.state != nil {
		generation = owner.state.generation
	}
	m.copyCapacityAccess.Lock()
	if m.copyCapacityGenerations == nil {
		m.copyCapacityGenerations = make(map[uint64]*copyCapacityGeneration)
	}
	bucket := m.copyCapacityGenerations[generation]
	if bucket == nil {
		bucket = newCopyCapacityGeneration(m, generation)
		m.copyCapacityGenerations[generation] = bucket
	}
	bucket.activeCopies.Add(1)
	m.copyCapacityAccess.Unlock()
	owner.copyCapacity = bucket
	return bucket
}

func (m *ConnectionManager) copyCapacityFinished(owner *copyOwner) {
	if owner == nil || owner.copyCapacity == nil {
		return
	}
	bucket := owner.copyCapacity
	m.copyCapacityAccess.Lock()
	if bucket.activeCopies.Load() > 0 {
		bucket.activeCopies.Add(-1)
	}
	if bucket.activeCopies.Load() == 0 && bucket.outstanding.Load() == 0 &&
		bucket.generation != m.generation.Load() {
		if m.copyCapacityGenerations[bucket.generation] == bucket {
			delete(m.copyCapacityGenerations, bucket.generation)
		}
	}
	m.copyCapacityAccess.Unlock()
}

func (m *ConnectionManager) maybePruneCopyCapacity(bucket *copyCapacityGeneration) {
	if bucket == nil || bucket.generation == m.generation.Load() {
		return
	}
	m.copyCapacityAccess.Lock()
	if bucket.activeCopies.Load() == 0 && bucket.outstanding.Load() == 0 &&
		bucket.generation != m.generation.Load() {
		if m.copyCapacityGenerations[bucket.generation] == bucket {
			delete(m.copyCapacityGenerations, bucket.generation)
		}
	}
	m.copyCapacityAccess.Unlock()
}

func copyCapacityStatsFor(bucket *copyCapacityGeneration) adapter.CopyBufferCapacityStats {
	currentReq := bucket.currentReq.Load()
	currentBack := bucket.currentBack.Load()
	grantedReq := bucket.grantedReq.Load()
	grantedBack := bucket.grantedBack.Load()
	acquireCount := bucket.acquireCount.Load()
	outstanding := bucket.outstanding.Load()
	var returnedReq, returnedBack, releaseCount uint64
	if currentReq >= 0 && uint64(currentReq) <= grantedReq {
		returnedReq = grantedReq - uint64(currentReq)
	}
	if currentBack >= 0 && uint64(currentBack) <= grantedBack {
		returnedBack = grantedBack - uint64(currentBack)
	}
	if outstanding >= 0 && uint64(outstanding) <= acquireCount {
		releaseCount = acquireCount - uint64(outstanding)
	}
	return adapter.CopyBufferCapacityStats{
		Generation:             bucket.generation,
		Observed:               true,
		Scope:                  adapter.CopyBufferCapacityScope,
		ActiveCopies:           int(bucket.activeCopies.Load()),
		CurrentRequestedBytes:  currentReq,
		CurrentBackingBytes:    currentBack,
		PeakRequestedBytes:     bucket.peakReq.Load(),
		PeakBackingBytes:       bucket.peakBack.Load(),
		GrantedRequestedBytes:  grantedReq,
		GrantedBackingBytes:    grantedBack,
		ReturnedRequestedBytes: returnedReq,
		ReturnedBackingBytes:   returnedBack,
		AcquireCount:           acquireCount,
		ReleaseCount:           releaseCount,
		OutstandingBuffers:     outstanding,
	}
}

// copyCapacitySnapshot returns the current generation's ledger and any older generations that
// still hold observed buffers. It never folds an older generation into the current one. An empty
// old bucket is pruned; a current-generation bucket is kept for the lifetime of the manager so
// its cumulative returned totals remain readable after a copy finishes.
func (m *ConnectionManager) copyCapacitySnapshot(currentGeneration uint64) (adapter.CopyBufferCapacityStats, []adapter.CopyBufferCapacityStats) {
	current := adapter.CopyBufferCapacityStats{Generation: currentGeneration}
	var draining []adapter.CopyBufferCapacityStats
	m.copyCapacityAccess.Lock()
	for generation, bucket := range m.copyCapacityGenerations {
		stats := copyCapacityStatsFor(bucket)
		if generation == currentGeneration {
			current = stats
			continue
		}
		if bucket.activeCopies.Load() == 0 && bucket.outstanding.Load() == 0 {
			delete(m.copyCapacityGenerations, generation)
			continue
		}
		draining = append(draining, stats)
	}
	m.copyCapacityAccess.Unlock()
	sort.Slice(draining, func(left, right int) bool {
		return draining[left].Generation < draining[right].Generation
	})
	return current, draining
}
