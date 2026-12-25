package powerreport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A runtime Power Report switch changes recording state without rebuilding the Box. The
// manager must tell the per-instance oomkiller wiring after an actual transition, and only for
// an actual transition: Start on an already-recording manager and Close on a stopped one are
// no-ops and must not re-run the callback.
func TestManagerRecordingStateListenerFollowsStartAndClose(t *testing.T) {
	manager := NewManager()
	var snapshots []bool
	remove := manager.AddRecordingStateListener(func() {
		snapshots = append(snapshots, manager.Recorder() != nil)
	})
	options := func() Options {
		return Options{BasePath: t.TempDir(), SampleInterval: time.Hour, FlushInterval: time.Hour, FallbackInterval: time.Hour, GateInterval: time.Hour}
	}
	require.NoError(t, manager.Start(options()))
	require.Equal(t, []bool{true}, snapshots, "Start must notify exactly once, with Recorder() already visible")

	require.NoError(t, manager.Start(options()))
	require.Len(t, snapshots, 1, "Start while already recording is not a state transition")

	require.NoError(t, manager.Close())
	require.Equal(t, []bool{true, false}, snapshots, "Close must notify once, with Recorder() already nil")

	require.NoError(t, manager.Close())
	require.Len(t, snapshots, 2, "Close while stopped is not a state transition")

	require.NoError(t, manager.Start(options()))
	require.Equal(t, []bool{true, false, true}, snapshots, "a reopened recorder is a fresh transition")

	remove()
	require.NoError(t, manager.Close())
	require.Len(t, snapshots, 3, "a removed listener must not be called again")
	require.Nil(t, manager.Recorder())
}
