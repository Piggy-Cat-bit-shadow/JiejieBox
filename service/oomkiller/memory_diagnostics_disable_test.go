package oomkiller

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// DisableMemoryDiagnostics is the counterpart the runtime Power Report switch needs: closing
// the recorder must also remove the feed from the Service and the timer that is already
// running, otherwise every poll keeps building the diagnostic offer snapshot, ring entry and
// pending copy for a sink that can only discard them. A timer created after the disable must
// inherit nothing, and a later enable installs a fresh observer on the current timer.
func TestDisableMemoryDiagnosticsDetachesServiceAndRunningTimer(t *testing.T) {
	running := newNetworkExtensionLifecycleService(t, "oomkiller-diag-disable-running")
	require.NoError(t, running.startTimer())
	t.Cleanup(running.stopTimer)
	timer := running.adaptiveTimer.Load()
	require.NotNil(t, timer)

	observer := running.EnableMemoryDiagnostics(nil)
	require.Same(t, observer, running.MemoryDiagnostics())
	require.Same(t, observer, timer.diagnostics.Load())

	running.DisableMemoryDiagnostics()
	require.Nil(t, running.MemoryDiagnostics())
	require.Nil(t, timer.diagnostics.Load(), "the running timer must stop seeing the disabled feed")

	replacement := running.EnableMemoryDiagnostics(nil)
	require.NotSame(t, observer, replacement)
	require.Same(t, replacement, running.MemoryDiagnostics())
	require.Same(t, replacement, timer.diagnostics.Load(), "a later enable attaches to the current timer")

	// A timer created after the disable (a Service whose feed was enabled and disabled before
	// its first start) inherits nothing. This Service was never stopped, so it may start.
	beforeStart := newNetworkExtensionLifecycleService(t, "oomkiller-diag-disable-before-start")
	beforeStart.EnableMemoryDiagnostics(nil)
	beforeStart.DisableMemoryDiagnostics()
	require.Nil(t, beforeStart.MemoryDiagnostics())
	require.NoError(t, beforeStart.startTimer())
	t.Cleanup(beforeStart.stopTimer)
	fresh := beforeStart.adaptiveTimer.Load()
	require.NotNil(t, fresh)
	require.Nil(t, fresh.diagnostics.Load(), "a restarted timer must inherit nothing")
	freshObserver := beforeStart.EnableMemoryDiagnostics(nil)
	require.Same(t, freshObserver, fresh.diagnostics.Load())
}
