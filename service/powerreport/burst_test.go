package powerreport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newBurstTestRecorder(t *testing.T, options Options) *Recorder {
	t.Helper()
	if options.BasePath == "" {
		options.BasePath = t.TempDir()
	}
	if options.SampleInterval == 0 {
		options.SampleInterval = time.Hour
	}
	if options.GateInterval == 0 {
		options.GateInterval = time.Hour
	}
	if options.FlushInterval == 0 {
		options.FlushInterval = time.Hour
	}
	if options.FallbackInterval == 0 {
		options.FallbackInterval = time.Hour
	}
	recorder := NewRecorder(options)
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })
	return recorder
}

func recorderBurstState(recorder *Recorder) (samples uint64, started uint64, suppressed uint64, active bool, cooling bool) {
	recorder.access.Lock()
	defer recorder.access.Unlock()
	return recorder.burstSamples, recorder.burstsStarted, recorder.burstsSuppressed, !recorder.burstUntil.IsZero(), !recorder.burstCooldownAt.IsZero()
}

// A close-all opens one high-rate window, takes several samples at the burst cadence and then
// stops on its own. The second event of the same action merges into the running window.
func TestBurstSamplesAtTheBurstCadenceAndStops(t *testing.T) {
	recorder := newBurstTestRecorder(t, Options{
		BurstInterval:   10 * time.Millisecond,
		BurstDuration:   150 * time.Millisecond,
		BurstCooldown:   time.Hour,
		BurstMaxPerHour: 12,
	})

	recorder.RecordCloseAllRequested("op", nil)
	recorder.RecordCloseAllTraversal("op", nil, 0, nil)

	require.Eventually(t, func() bool {
		samples, _, _, _, _ := recorderBurstState(recorder)
		return samples >= 3
	}, 3*time.Second, 5*time.Millisecond, "the burst never sampled")

	require.Eventually(t, func() bool {
		_, _, _, active, _ := recorderBurstState(recorder)
		return !active
	}, 3*time.Second, 5*time.Millisecond, "the burst window never closed")

	samplesAtClose, started, suppressed, _, cooling := recorderBurstState(recorder)
	require.EqualValues(t, 1, started, "one action must open one window, not one per event")
	require.Zero(t, suppressed)
	require.True(t, cooling, "closing the window must open the cooldown")

	// A window that has closed must not keep sampling.
	time.Sleep(80 * time.Millisecond)
	samplesLater, _, _, _, _ := recorderBurstState(recorder)
	require.LessOrEqual(t, samplesLater, samplesAtClose+1, "samples continued after the window closed")
}

// A trigger inside the cooldown is suppressed and counted, not merged into a new window.
func TestBurstTriggerInsideCooldownIsSuppressed(t *testing.T) {
	recorder := newBurstTestRecorder(t, Options{
		BurstInterval:   5 * time.Millisecond,
		BurstDuration:   30 * time.Millisecond,
		BurstCooldown:   time.Hour,
		BurstMaxPerHour: 12,
	})
	recorder.RecordCloseAllRequested("op", nil)
	require.Eventually(t, func() bool {
		_, _, _, active, _ := recorderBurstState(recorder)
		return !active
	}, 3*time.Second, 5*time.Millisecond)

	recorder.RecordReclaim("idle", "cache", time.Now(), 1, 1, 0, false, time.Time{}, "")

	_, started, suppressed, active, _ := recorderBurstState(recorder)
	require.EqualValues(t, 1, started)
	require.EqualValues(t, 1, suppressed)
	require.False(t, active)
}

// The hourly cap counts windows, not events: once it is reached the trigger is suppressed even
// after the cooldown has passed.
func TestBurstHourlyCapSuppressesFurtherWindows(t *testing.T) {
	recorder := newBurstTestRecorder(t, Options{
		BurstInterval:   5 * time.Millisecond,
		BurstDuration:   20 * time.Millisecond,
		BurstCooldown:   time.Millisecond,
		BurstMaxPerHour: 1,
	})
	recorder.RecordCloseAllRequested("op", nil)
	require.Eventually(t, func() bool {
		_, _, _, active, _ := recorderBurstState(recorder)
		return !active
	}, 3*time.Second, 5*time.Millisecond)
	time.Sleep(5 * time.Millisecond)

	recorder.RecordCloseAllRequested("op-2", nil)
	_, started, suppressed, active, _ := recorderBurstState(recorder)
	require.EqualValues(t, 1, started)
	require.EqualValues(t, 1, suppressed)
	require.False(t, active)
}

// A profile is never started during a burst: it would measure the burst's own sampling.
func TestBurstSuppressesProfileRequests(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.burstUntil = time.Now().Add(time.Minute)
	require.Nil(t, recorder.requestProfileLocked(time.Now(), 1.0))
}
