package powerreport

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A connection/WireGuard callback retains its Recorder pointer after the user switches
// recording off. Touch must become a single atomic admission check so those existing hooks
// stop reading clocks and updating activity state.
func TestTouchBecomesInactiveWhenRecordingCloses(t *testing.T) {
	manager := NewManager()
	basePath := t.TempDir()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	}))
	recorder := manager.Recorder()
	require.NotNil(t, recorder)
	attribution := &Attribution{Outbound: "proxy"}
	require.True(t, recorder.Touch(DirectionInbound, 4096, attribution))
	notifyWakes, timerWakes := recorder.workerNotifyWakes.Load(), recorder.workerTimerWakes.Load()

	require.NoError(t, manager.Close())
	require.Nil(t, manager.Recorder())
	before := recorder.lastActivity.Load()
	require.False(t, recorder.Touch(DirectionInbound, 4096, attribution),
		"a live connection's captured Recorder must reject I/O after recording stops")
	require.Equal(t, before, recorder.lastActivity.Load(), "inactive Touch must not update activity")
	require.Equal(t, notifyWakes, recorder.workerNotifyWakes.Load())
	require.Equal(t, timerWakes, recorder.workerTimerWakes.Load())
}

// In push mode the daemon reports real band transitions through RecordMemoryPressure.
// The worker must use the ordinary 60s/30s recapture deadlines without waking every 30s
// merely to poll the same OOM callback; pull-only callers keep that watchdog.
func TestPushPressureSkipsRedundantPeriodicPolling(t *testing.T) {
	base := time.Now()
	push := NewRecorder(Options{
		MemoryPressure:     func() MemoryPressure { return MemoryPressureNormal },
		MemoryPressurePush: true,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			return AuxiliaryMemorySnapshot{Provider: "push-test"}
		},
	})
	require.False(t, push.RecordMemoryPressure(MemoryPressureNormal), "not started: no request")
	push.started = true
	push.baseTime = base
	push.auxiliaryPressure = MemoryPressureNormal
	push.auxiliaryPressureKnown = true
	push.auxiliaryLastAttemptAt = base
	push.access.Lock()
	require.Equal(t, 59*time.Second, push.workerWakeDelayLocked(base.Add(time.Second)),
		"push-driven Normal mode wakes at the 60s capture deadline, not every 30s")
	push.access.Unlock()
	require.True(t, push.RecordMemoryPressure(MemoryPressureWarning))
	push.access.Lock()
	require.Equal(t, MemoryPressureWarning, push.auxiliaryPressure)
	require.True(t, push.auxiliaryRequested)
	require.Equal(t, time.Duration(0), push.workerWakeDelayLocked(base.Add(2*time.Second)),
		"the pushed transition requests its immediate recapture")
	push.auxiliaryRequested = false
	push.auxiliaryRequest = auxiliarySnapshotRequest{}
	push.auxiliaryLastAttemptAt = base.Add(2 * time.Second)
	require.Equal(t, 29*time.Second, push.workerWakeDelayLocked(base.Add(3*time.Second)),
		"pushed Armed mode keeps the 30s recapture bound")
	push.access.Unlock()
}

// A fast auxiliary provider answers an actively waiting worker directly. It must not also
// send notifyWorker and queue a second, empty process() pass. Startup has one zero-delay
// timer for its coalesced request, so a healthy first capture is exactly one worker wake.
func TestFastAuxiliaryReplyDoesNotQueueAnotherWake(t *testing.T) {
	var calls atomic.Int64
	recorder := NewRecorder(Options{
		BasePath:       t.TempDir(),
		GateInterval:   time.Hour,
		SampleInterval: time.Hour,
		FlushInterval:  time.Hour, FallbackInterval: time.Hour,
		AuxiliarySnapshot: func() AuxiliaryMemorySnapshot {
			calls.Add(1)
			return AuxiliaryMemorySnapshot{
				Provider: "fast.fake", Generation: "g", ObservedAt: time.Now(),
				Data: map[string]any{"ok": true},
			}
		},
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return recorder.auxiliaryLatest != nil &&
			recorder.workerNotifyWakes.Load()+recorder.workerTimerWakes.Load() == 1
	}, 2*time.Second, time.Millisecond, "startup capture did not complete in one wake")
	require.GreaterOrEqual(t, calls.Load(), int64(1))
	// Any delayed duplicate notification would show up on this same worker promptly.
	time.Sleep(30 * time.Millisecond)
	require.Equal(t, uint64(0), recorder.workerNotifyWakes.Load(),
		"fast startup reply must not notify a second time")
	require.Equal(t, uint64(1), recorder.workerTimerWakes.Load(),
		"startup's single zero-delay timer is the one worker wake")
}
