package powerreport

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D21-R3: a budget seal that fails the ordinary completeness checks must not call the archive
// retention callback (and R2 already proves it neither continues nor writes a marker).
func TestDraftBudgetSealFailureDoesNotInvokeRetention(t *testing.T) {
	basePath := t.TempDir()
	var retentionCalls atomic.Int64
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: 2 * time.Millisecond,
		FlushInterval: 3 * time.Millisecond, FallbackInterval: 2 * time.Millisecond,
		DraftBudgetBytes: 8 << 10,
		OnDraftBudgetSealed: func(string) {
			retentionCalls.Add(1)
		},
	}))
	recorder := manager.Recorder()
	require.NotNil(t, recorder)
	recorder.access.Lock()
	recorder.storageBroken = true
	recorder.access.Unlock()
	require.Eventually(t, func() bool { return manager.Recorder() == nil }, 15*time.Second, 5*time.Millisecond)
	require.Zero(t, retentionCalls.Load(), "a failed seal must not invoke retention")
	archives, err := os.ReadDir(basePath + "/" + ReportsDirectoryName)
	if err == nil {
		require.Empty(t, archives)
	}
	require.NoError(t, manager.Close())
	time.Sleep(20 * time.Millisecond)
	require.Zero(t, retentionCalls.Load())
}

// D21-R3: the retention callback belongs to the Manager continuation path only. An explicit
// Manager.Close is not a continuation and must neither call retention nor create another archive.
func TestExplicitManagerCloseDoesNotInvokeRetentionOrContinue(t *testing.T) {
	basePath := t.TempDir()
	var retentionCalls atomic.Int64
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
		OnDraftBudgetSealed: func(string) {
			retentionCalls.Add(1)
		},
	}))
	require.NoError(t, manager.Close())
	require.Nil(t, manager.Recorder())
	time.Sleep(30 * time.Millisecond)
	require.Nil(t, manager.Recorder(), "explicit Close must not start a continuation")
	require.Zero(t, retentionCalls.Load(), "explicit Close must not invoke the budget-seal retention callback")
	archives, err := os.ReadDir(basePath + "/" + ReportsDirectoryName)
	require.NoError(t, err)
	require.Len(t, archives, 1)
}

// D21-R3: the callback runs after Manager locks are released (and on the seal goroutine, not on
// the recording worker). If the lock were still held, calling Manager.Close from the callback
// would block forever; this completes and reaches Recorder()==nil.
func TestDraftBudgetRetentionCallbackRunsWithoutManagerLock(t *testing.T) {
	basePath := t.TempDir()
	manager := NewManager()
	var calls atomic.Int64
	callbackResult := make(chan error, 1)
	options := Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: 2 * time.Millisecond,
		FlushInterval: 3 * time.Millisecond, FallbackInterval: 2 * time.Millisecond,
		DraftBudgetBytes: 8 << 10,
	}
	options.OnDraftBudgetSealed = func(reportPath string) {
		calls.Add(1)
		if _, err := os.Stat(reportPath + "/" + completionMarkerFileName); err != nil {
			callbackResult <- err
			return
		}
		callbackResult <- manager.Close()
	}
	require.NoError(t, manager.Start(options))
	select {
	case err := <-callbackResult:
		require.NoError(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("retention callback did not run or Manager.Close deadlocked inside it")
	}
	require.EqualValues(t, 1, calls.Load())
	require.Nil(t, manager.Recorder(), "Close called from the callback must observe the started continuation and stop it")
}

// D21-R3: a retention callback is best-effort and cannot stop recording. A panic is recovered on
// the seal goroutine; the Manager has already started the next segment and keeps sealing it.
func TestRetentionCallbackPanicDoesNotStopContinuation(t *testing.T) {
	basePath := t.TempDir()
	var calls atomic.Int64
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Millisecond,
		FlushInterval: 5 * time.Millisecond, FallbackInterval: time.Millisecond,
		DraftBudgetBytes: 8 << 10,
		OnDraftBudgetSealed: func(string) {
			calls.Add(1)
			panic("retention callback failure")
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	require.Eventually(t, func() bool { return calls.Load() >= 3 }, 20*time.Second, 5*time.Millisecond,
		"a panicking retention callback must not stop the Manager continuation")
	require.NotNil(t, manager.Recorder())
	require.NoError(t, manager.Close())
	require.Nil(t, manager.Recorder())
}
