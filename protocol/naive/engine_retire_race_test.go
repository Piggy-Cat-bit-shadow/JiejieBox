//go:build with_naive_outbound

package naive

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// InterfaceUpdated (a network change) and the idle walk (DEEP_IDLE / the memory trim) can reach the
// same engine from two goroutines. The pinned cronet binding does not serialize
// Engine.CloseAllConnections against Engine.Destroy - cronet-go's engine_purego.go:201 and :70 call
// straight into the loaded library - so an idle release that closed the engine while a network-change
// CloseAllConnections was inside it would free the handle under that call.
//
// These tests park a native call inside the engine and then ask the lifecycle to release it. The
// release must be refused (idle walk) or retired to the last caller (terminal close), never performed
// concurrently with the call.

func lifecycleCloseCount(engine *fakeLifecycleEngine) int {
	engine.access.Lock()
	defer engine.access.Unlock()
	return engine.closed
}

func lifecycleReleases(holder *engineHolder) uint64 {
	return holder.stats().releases
}

func h2CloseCount(client *fakeH2Client) int {
	client.access.Lock()
	defer client.access.Unlock()
	return client.closed
}

func TestNativeCallAndPrimaryEngineCloseAreNeverConcurrent(t *testing.T) {
	engine := &fakeLifecycleEngine{
		closeAllGate:    make(chan struct{}),
		closeAllEntered: make(chan struct{}),
	}
	holder := newEngineHolder(func() (naiveEngine, error) { return engine, nil })
	_, _, acquireError := holder.acquire(context.Background())
	require.NoError(t, acquireError)
	require.True(t, holder.stats().resident)

	var callDone sync.WaitGroup
	callDone.Add(1)
	go func() {
		defer callDone.Done()
		holder.CloseAllConnections()
	}()
	select {
	case <-engine.closeAllEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("the native CloseAllConnections never started")
	}

	// The idle walk must not hand the engine out for release while a native call is running on it.
	require.Nil(t, holder.detachIdle(), "the idle walk detached an engine with a native call in flight")
	require.Zero(t, lifecycleReleases(holder))
	require.Zero(t, lifecycleCloseCount(engine), "the engine was closed under the running native call")

	// The terminal close retires instead of destroying the handle.
	require.NoError(t, holder.close())
	require.Zero(t, lifecycleCloseCount(engine),
		"the teardown destroyed the engine while a native call was still running on it")
	require.False(t, holder.stats().resident, "a retired engine must not stay reported as resident")
	require.Nil(t, holder.detachIdle(), "a closed holder must never detach again")

	close(engine.closeAllGate)
	callDone.Wait()

	require.Eventually(t, func() bool { return lifecycleCloseCount(engine) == 1 },
		10*time.Second, 5*time.Millisecond,
		"the retired engine was never closed after the native call left")
	// Exactly one close: neither the teardown nor the idle walk may close it a second time.
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, lifecycleCloseCount(engine))
	// A close after retirement is a no-op, and a later dial is refused without starting anything.
	require.NoError(t, holder.close())
	require.Equal(t, 1, lifecycleCloseCount(engine))
}

func TestNativeCallAndH2FallbackEngineCloseAreNeverConcurrent(t *testing.T) {
	client := &fakeH2Client{
		closeAllGate:    make(chan struct{}),
		closeAllEntered: make(chan struct{}),
	}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) { return client, nil })
	_, getError := fallback.get()
	require.NoError(t, getError)
	require.True(t, fallback.stats().resident)

	var callDone sync.WaitGroup
	callDone.Add(1)
	go func() {
		defer callDone.Done()
		fallback.CloseAllConnections()
	}()
	select {
	case <-client.closeAllEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("the native CloseAllConnections never started")
	}

	require.Nil(t, fallback.detachIdle(), "the idle walk detached the fallback engine with a native call in flight")
	require.Zero(t, h2CloseCount(client), "the fallback engine was closed under the running native call")

	require.NoError(t, fallback.Close())
	require.Zero(t, h2CloseCount(client),
		"the teardown destroyed the fallback engine while a native call was still running on it")
	require.False(t, fallback.stats().resident)
	require.Nil(t, fallback.detachIdle())

	close(client.closeAllGate)
	callDone.Wait()

	require.Eventually(t, func() bool { return h2CloseCount(client) == 1 },
		10*time.Second, 5*time.Millisecond,
		"the retired fallback engine was never closed after the native call left")
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, h2CloseCount(client))
	require.NoError(t, fallback.Close())
	require.Equal(t, 1, h2CloseCount(client))
}

// The idle walk must still release normally once the native call has left: refusing while a call is
// in flight must not turn into refusing forever.
func TestIdleReleaseWorksAgainAfterTheNativeCallReturns(t *testing.T) {
	engine := &fakeLifecycleEngine{
		closeAllGate:    make(chan struct{}),
		closeAllEntered: make(chan struct{}),
	}
	holder := newEngineHolder(func() (naiveEngine, error) { return engine, nil })
	_, _, acquireError := holder.acquire(context.Background())
	require.NoError(t, acquireError)

	var callDone sync.WaitGroup
	callDone.Add(1)
	go func() {
		defer callDone.Done()
		holder.CloseAllConnections()
	}()
	select {
	case <-engine.closeAllEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("the native CloseAllConnections never started")
	}
	require.Nil(t, holder.detachIdle())

	close(engine.closeAllGate)
	callDone.Wait()

	require.True(t, holder.releaseIdle(), "the idle walk still refuses after the native call left")
	require.Equal(t, 1, lifecycleCloseCount(engine))
	require.False(t, holder.stats().resident)
}

// A held pin is the guarantee a multi-step diagnostic caller needs: while it is held neither the idle
// walk nor a terminal close may destroy the engine, and the close lands on the release instead.
func TestHoldResidentPinsTheEngineUntilRelease(t *testing.T) {
	engine := &fakeLifecycleEngine{}
	holder := newEngineHolder(func() (naiveEngine, error) { return engine, nil })
	_, _, acquireError := holder.acquire(context.Background())
	require.NoError(t, acquireError)

	pinned, release := holder.holdResident()
	require.NotNil(t, pinned)
	require.NotNil(t, release)
	require.Nil(t, holder.detachIdle(), "the idle walk detached a pinned engine")
	require.NoError(t, holder.close())
	require.Zero(t, lifecycleCloseCount(engine), "a pinned engine was destroyed by a terminal close")
	require.False(t, holder.stats().resident)

	release()
	require.Equal(t, 1, lifecycleCloseCount(engine), "the retired engine was not closed by its release")
	release() // the release is idempotent; a double call must not close a second time
	require.Equal(t, 1, lifecycleCloseCount(engine))

	// A holder with nothing resident has nothing to pin, and reports it instead of a broken release.
	empty := newEngineHolder(func() (naiveEngine, error) { return engine, nil })
	pinned, release = empty.holdResident()
	require.Nil(t, pinned)
	require.Nil(t, release)
}
