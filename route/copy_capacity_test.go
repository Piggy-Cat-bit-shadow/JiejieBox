package route

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// TestConnectionCopyCapacityObservedWriterHeldUntilFinalRelease drives the real stream copy
// path with the opt-in sing observer. While the destination writer is blocked inside WriteBuffer
// (and after CloseAll removed the tracked flow), the actual backing capacity stays current; only
// the writer's final Return/Release moves it back to zero.
func TestConnectionCopyCapacityObservedWriterHeldUntilFinalRelease(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	require.False(t, manager.CopyBufferObservationEnabled(), "the hook must be opt-in")
	manager.EnableCopyBufferObservation()

	app, source := net.Pipe()
	defer app.Close()
	tracked := manager.TrackConn(source)
	destination := newBlockedCopyDestination()
	defer destination.unblock()
	teardown := newFlowTeardown(context.Background(), nil, tracked, destination)
	done := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), tracked, destination, false, 0, done, nil, nil, nil, teardown)
	go func() { _, _ = app.Write([]byte("capacity-payload")) }()
	destination.waitForWrite(t)

	before := manager.ConnectionMemoryDiagnostics()
	require.True(t, before.CopyBufferStats.ActualCapacityObserved)
	capacity := before.CopyBufferStats.ObservedCapacity
	require.True(t, capacity.Observed)
	require.Equal(t, manager.generation.Load(), capacity.Generation)
	require.Equal(t, uint64(1), capacity.AcquireCount)
	require.Zero(t, capacity.ReleaseCount)
	require.Equal(t, int64(buf.BufferSize), capacity.CurrentRequestedBytes)
	require.Equal(t, int64(buf.BufferSize), capacity.CurrentBackingBytes)
	require.Equal(t, int64(buf.BufferSize), capacity.PeakBackingBytes)
	require.Equal(t, uint64(buf.BufferSize), capacity.GrantedBackingBytes)
	require.Zero(t, capacity.ReturnedBackingBytes)
	require.Equal(t, int64(1), capacity.OutstandingBuffers)
	require.Equal(t, 1, capacity.ActiveCopies)
	require.Contains(t, capacity.Scope, "userspace stream read buffers")
	require.False(t, before.CopyBufferStats.KernelSpliceObserved)
	require.False(t, before.CopyBufferStats.PoolRetentionObserved)
	require.False(t, before.CopyBufferStats.WriteBuffersIncluded)
	require.False(t, before.CopyBufferStats.ProtocolQueuesObserved)

	batch := manager.CloseAllAndCaptureCopyOwners()
	require.Equal(t, 1, batch.Remaining())
	detached := manager.ConnectionMemoryDiagnostics()
	require.Zero(t, detached.CopyBufferStats.TrackedFlows)
	require.Equal(t, 1, detached.CopyBufferStats.DetachedCopies)
	require.Equal(t, int64(buf.BufferSize), detached.CopyBufferStats.ObservedCapacity.CurrentBackingBytes,
		"writer-held capacity remains visible after tracker zero")

	destination.unblock()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats
		return current.ActiveCopies == 0 && current.ObservedCapacity.ReleaseCount > 0 &&
			current.ObservedCapacity.ReleaseCount == current.ObservedCapacity.AcquireCount &&
			current.ObservedCapacity.CurrentBackingBytes == 0
	}, 5*time.Second, time.Millisecond)
	final := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Zero(t, final.ObservedCapacity.OutstandingBuffers)
	require.Equal(t, final.ObservedCapacity.AcquireCount, final.ObservedCapacity.ReleaseCount)
	require.Equal(t, final.ObservedCapacity.GrantedBackingBytes, final.ObservedCapacity.ReturnedBackingBytes)
	require.Equal(t, final.ObservedCapacity.GrantedRequestedBytes, final.ObservedCapacity.ReturnedRequestedBytes)
	require.Equal(t, int64(buf.BufferSize), final.ObservedCapacity.PeakBackingBytes,
		"peak survives release")
	require.True(t, final.ActualCapacityObserved)
	require.Empty(t, final.DrainingCapacity)
}

// TestConnectionCopyCapacityOldGenerationLateReleaseDoesNotDebitNew advances the manager
// generation, starts a new stream copy, then finishes the old one. The old release must only
// retire the old bucket: the new generation stays current and its returned total does not move.
func TestConnectionCopyCapacityOldGenerationLateReleaseDoesNotDebitNew(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	manager.EnableCopyBufferObservation()

	oldApp, oldSource := net.Pipe()
	defer oldApp.Close()
	oldTracked := manager.TrackConn(oldSource)
	oldDestination := newBlockedCopyDestination()
	defer oldDestination.unblock()
	oldTeardown := newFlowTeardown(context.Background(), nil, oldTracked, oldDestination)
	oldDone := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), oldTracked, oldDestination, false, 0, oldDone, nil, nil, nil, oldTeardown)
	go func() { _, _ = oldApp.Write([]byte("old-generation-payload")) }()
	oldDestination.waitForWrite(t)

	require.True(t, manager.ConnectionMemoryDiagnostics().CopyBufferStats.ObservedCapacity.Observed)
	manager.generation.Store(1)
	between := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.True(t, between.ActualCapacityObserved, "the old generation still holds observed capacity")
	require.False(t, between.ObservedCapacity.Observed, "the new generation has no bucket yet")
	require.Len(t, between.DrainingCapacity, 1)
	require.Equal(t, uint64(0), between.DrainingCapacity[0].Generation)
	require.Equal(t, int64(buf.BufferSize), between.DrainingCapacity[0].CurrentBackingBytes)

	newApp, newSource := net.Pipe()
	defer newApp.Close()
	newTracked := manager.TrackConn(newSource)
	newDestination := newBlockedCopyDestination()
	defer newDestination.unblock()
	newTeardown := newFlowTeardown(context.Background(), nil, newTracked, newDestination)
	newDone := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), newTracked, newDestination, false, 0, newDone, nil, nil, nil, newTeardown)
	go func() { _, _ = newApp.Write([]byte("new-generation-payload")) }()
	newDestination.waitForWrite(t)

	both := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Equal(t, uint64(1), both.Generation)
	require.Equal(t, uint64(1), both.ObservedCapacity.Generation)
	require.Equal(t, int64(buf.BufferSize), both.ObservedCapacity.CurrentBackingBytes)
	require.Equal(t, 1, both.ObservedCapacity.ActiveCopies)
	require.Len(t, both.DrainingCapacity, 1)
	require.Equal(t, uint64(0), both.DrainingCapacity[0].Generation)
	require.Equal(t, int64(buf.BufferSize), both.DrainingCapacity[0].CurrentBackingBytes)
	require.Zero(t, both.ObservedCapacity.ReturnedBackingBytes)

	oldDestination.unblock()
	_ = oldApp.Close()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats
		return len(current.DrainingCapacity) == 0
	}, 5*time.Second, time.Millisecond, "the old bucket is pruned only after its final release")
	afterOldRelease := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Equal(t, int64(buf.BufferSize), afterOldRelease.ObservedCapacity.CurrentBackingBytes,
		"the old generation's release must not touch the new generation")
	require.Zero(t, afterOldRelease.ObservedCapacity.ReturnedBackingBytes)
	require.Equal(t, uint64(1), afterOldRelease.ObservedCapacity.AcquireCount)
	require.Zero(t, afterOldRelease.ObservedCapacity.ReleaseCount)

	newDestination.unblock()
	_ = newApp.Close()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats
		return current.ActiveCopies == 0 && current.ObservedCapacity.ReleaseCount > 0 &&
			current.ObservedCapacity.ReleaseCount == current.ObservedCapacity.AcquireCount &&
			current.ObservedCapacity.CurrentBackingBytes == 0
	}, 5*time.Second, time.Millisecond)
	final := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Equal(t, final.ObservedCapacity.GrantedBackingBytes, final.ObservedCapacity.ReturnedBackingBytes)
	require.Empty(t, final.DrainingCapacity)
}

// TestConnectionCopyCapacityDisabledByDefault proves old/default callers do not acquire the
// per-buffer observer: no capacity bucket exists until the report opts in.
func TestConnectionCopyCapacityDisabledByDefault(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	require.False(t, manager.CopyBufferObservationEnabled())

	app, source := net.Pipe()
	defer app.Close()
	tracked := manager.TrackConn(source)
	destination := newBlockedCopyDestination()
	defer destination.unblock()
	teardown := newFlowTeardown(context.Background(), nil, tracked, destination)
	done := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), tracked, destination, false, 0, done, nil, nil, nil, teardown)
	go func() { _, _ = app.Write([]byte("disabled-payload")) }()
	destination.waitForWrite(t)

	stats := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.False(t, stats.ActualCapacityObserved)
	require.False(t, stats.ObservedCapacity.Observed)
	require.Empty(t, stats.DrainingCapacity)
	require.Zero(t, stats.ObservedCapacity.AcquireCount)
	require.False(t, stats.KernelSpliceObserved)
	require.False(t, stats.PoolRetentionObserved)
	require.NoError(t, tracked.Close())
	destination.unblock()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats
		return current.ActiveCopies == 0 && current.CompletedCopies == 1
	}, 5*time.Second, time.Millisecond)
}

// TestConnectionCopyCapacityDisableSettlesHeldAndReenableRestores covers the recording-state
// boundary on one manager: disabling stops new buffers from being observed, but the copy already
// holding a buffer still settles its original bucket at final Release. Re-enabling restores the
// observer for the next stream copy; the disabled copy's callback count must not move.
func TestConnectionCopyCapacityDisableSettlesHeldAndReenableRestores(t *testing.T) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	defer manager.Close()
	manager.EnableCopyBufferObservation()

	app1, source1 := net.Pipe()
	defer app1.Close()
	tracked1 := manager.TrackConn(source1)
	destination1 := newBlockedCopyDestination()
	defer destination1.unblock()
	teardown1 := newFlowTeardown(context.Background(), nil, tracked1, destination1)
	done1 := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), tracked1, destination1, false, 0, done1, nil, nil, nil, teardown1)
	go func() { _, _ = app1.Write([]byte("held-before-disable")) }()
	destination1.waitForWrite(t)

	beforeDisable := manager.ConnectionMemoryDiagnostics().CopyBufferStats.ObservedCapacity
	require.True(t, beforeDisable.Observed)
	require.Equal(t, 1, beforeDisable.ActiveCopies)
	require.Equal(t, uint64(1), beforeDisable.AcquireCount)
	require.Equal(t, int64(buf.BufferSize), beforeDisable.CurrentBackingBytes)

	manager.DisableCopyBufferObservation()
	require.False(t, manager.CopyBufferObservationEnabled())

	app2, source2 := net.Pipe()
	defer app2.Close()
	tracked2 := manager.TrackConn(source2)
	destination2 := newBlockedCopyDestination()
	defer destination2.unblock()
	teardown2 := newFlowTeardown(context.Background(), nil, tracked2, destination2)
	done2 := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), tracked2, destination2, false, 0, done2, nil, nil, nil, teardown2)
	go func() { _, _ = app2.Write([]byte("new-flow-after-disable")) }()
	destination2.waitForWrite(t)

	duringDisabled := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Equal(t, 2, duringDisabled.ActiveCopies, "two copy owners exist")
	require.Equal(t, beforeDisable.AcquireCount, duringDisabled.ObservedCapacity.AcquireCount,
		"a disabled new flow must not acquire an observed buffer")
	require.Equal(t, beforeDisable.CurrentBackingBytes, duringDisabled.ObservedCapacity.CurrentBackingBytes)
	require.Equal(t, 1, duringDisabled.ObservedCapacity.ActiveCopies,
		"the disabled flow is not counted in the observer bucket")

	destination1.unblock()
	_ = app1.Close()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats.ObservedCapacity
		return current.CurrentBackingBytes == 0 && current.ReleaseCount == current.AcquireCount &&
			current.ReleaseCount > 0 && current.ActiveCopies == 0
	}, 5*time.Second, time.Millisecond, "the held old buffer must settle despite the disable")
	afterOldSettled := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Equal(t, afterOldSettled.ObservedCapacity.GrantedBackingBytes,
		afterOldSettled.ObservedCapacity.ReturnedBackingBytes)

	destination2.unblock()
	_ = app2.Close()
	require.Eventually(t, func() bool {
		return manager.ConnectionMemoryDiagnostics().CopyBufferStats.ActiveCopies == 0
	}, 5*time.Second, time.Millisecond)
	afterDisabledFlow := manager.ConnectionMemoryDiagnostics().CopyBufferStats
	require.Equal(t, afterOldSettled.ObservedCapacity.AcquireCount, afterDisabledFlow.ObservedCapacity.AcquireCount)
	require.Equal(t, afterOldSettled.ObservedCapacity.ReleaseCount, afterDisabledFlow.ObservedCapacity.ReleaseCount)
	require.Equal(t, afterOldSettled.ObservedCapacity.ReturnedBackingBytes, afterDisabledFlow.ObservedCapacity.ReturnedBackingBytes)

	manager.EnableCopyBufferObservation()
	require.True(t, manager.CopyBufferObservationEnabled())

	app3, source3 := net.Pipe()
	defer app3.Close()
	tracked3 := manager.TrackConn(source3)
	destination3 := newBlockedCopyDestination()
	defer destination3.unblock()
	teardown3 := newFlowTeardown(context.Background(), nil, tracked3, destination3)
	done3 := new(atomic.Bool)
	manager.launchConnectionCopy(context.Background(), tracked3, destination3, false, 0, done3, nil, nil, nil, teardown3)
	go func() { _, _ = app3.Write([]byte("new-flow-after-reenable")) }()
	destination3.waitForWrite(t)
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats.ObservedCapacity
		return current.AcquireCount > afterDisabledFlow.ObservedCapacity.AcquireCount &&
			current.CurrentBackingBytes > 0 && current.ActiveCopies == 1
	}, 5*time.Second, time.Millisecond, "re-enabling must observe the next flow again")

	destination3.unblock()
	_ = app3.Close()
	require.Eventually(t, func() bool {
		current := manager.ConnectionMemoryDiagnostics().CopyBufferStats
		return current.ActiveCopies == 0 &&
			current.ObservedCapacity.CurrentBackingBytes == 0 &&
			current.ObservedCapacity.ReleaseCount == current.ObservedCapacity.AcquireCount
	}, 5*time.Second, time.Millisecond)
}
