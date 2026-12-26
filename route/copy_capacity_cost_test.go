package route

import (
	"bytes"
	"io"
	"testing"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
)

// BenchmarkCopyCapacityObserverPair isolates the work the optional Power Report observer
// adds at one observed buffer's acquire and final release. The disabled path installs no
// observer at all; nilObserverPair is a same-loop reference for that branch-free baseline.
func BenchmarkCopyCapacityObserverPair(b *testing.B) {
	manager := &ConnectionManager{}
	bucket := newCopyCapacityGeneration(manager, 0)
	observer := bucket.observer
	acquire, release := observer.OnAcquire, observer.OnRelease
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		acquire(buf.BufferSize, buf.BufferSize)
		release(buf.BufferSize, buf.BufferSize)
	}
	if bucket.outstanding.Load() != 0 || bucket.acquireCount.Load() != bucket.releaseCount.Load() {
		b.Fatal("copy observer ledger did not settle")
	}
}

func BenchmarkCopyCapacityObserverPairParallel(b *testing.B) {
	manager := &ConnectionManager{}
	bucket := newCopyCapacityGeneration(manager, 0)
	observer := bucket.observer
	acquire, release := observer.OnAcquire, observer.OnRelease
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			acquire(buf.BufferSize, buf.BufferSize)
			release(buf.BufferSize, buf.BufferSize)
		}
	})
	if bucket.outstanding.Load() != 0 || bucket.acquireCount.Load() != bucket.releaseCount.Load() {
		b.Fatal("copy observer ledger did not settle")
	}
}

// BenchmarkObservedStreamCopy measures the whole sing copy path with the default nil
// observer vs our optional observer doing the real ledger updates. 32 KiB per iteration
// keeps the buffer-management and callback cost visible above scheduler noise.
func BenchmarkObservedStreamCopy(b *testing.B) {
	payload := bytes.Repeat([]byte("b"), 32*1024)
	b.Run("disabled_nil_observer", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload)))
		for range b.N {
			if _, err := bufio.CopyWithIncreateBufferPermitObserved(io.Discard, bytes.NewReader(payload), 0, bufio.DefaultBatchSize, nil, nil); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("enabled_capacity_observer", func(b *testing.B) {
		manager := &ConnectionManager{}
		bucket := newCopyCapacityGeneration(manager, 0)
		b.ReportAllocs()
		b.SetBytes(int64(len(payload)))
		for range b.N {
			if _, err := bufio.CopyWithIncreateBufferPermitObserved(io.Discard, bytes.NewReader(payload), 0, bufio.DefaultBatchSize, nil, bucket.observer); err != nil {
				b.Fatal(err)
			}
		}
		if bucket.outstanding.Load() != 0 || bucket.acquireCount.Load() != bucket.releaseCount.Load() {
			b.Fatal("copy observer ledger did not settle")
		}
	})
}
