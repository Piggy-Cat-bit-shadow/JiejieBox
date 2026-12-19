package route

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/observable"
	"github.com/sagernet/sing/service/pause"
	"github.com/stretchr/testify/require"
)

// TestPauseEventsAdvanceReuseGenerationWithoutAnUpdatePass pins the event-time epoch. If the level
// was observed only by the eligibility pass, Pause -> Wake -> Pause between two passes could return
// to true with the same generation shared by requests that belonged to the first pause. Each
// delivered device event must advance the epoch synchronously, before any pass can run.
func TestPauseEventsAdvanceReuseGenerationWithoutAnUpdatePass(t *testing.T) {
	manager := &ReferenceManager{subscriber: observable.NewSubscriber[struct{}](1)}
	t.Cleanup(func() { _ = manager.subscriber.Close() })
	initial := manager.pauseEpoch.Load()
	manager.handlePauseEvent(pause.EventDevicePaused)
	firstPause := manager.pauseEpoch.Load()
	require.Greater(t, firstPause, initial, "the pause event itself must advance the generation")
	require.True(t, manager.devicePaused.Load())

	manager.handlePauseEvent(pause.EventDeviceWake)
	afterWake := manager.pauseEpoch.Load()
	require.Greater(t, afterWake, firstPause)
	require.False(t, manager.devicePaused.Load())

	manager.handlePauseEvent(pause.EventDevicePaused)
	secondPause := manager.pauseEpoch.Load()
	require.Greater(t, secondPause, afterWake)
	require.Greater(t, secondPause, firstPause,
		"returning to the same paused level must not reuse the first pause generation")
	require.True(t, manager.devicePaused.Load())

	manager.handlePauseEvent(-1)
	require.Equal(t, secondPause, manager.pauseEpoch.Load(), "an unrelated pause event must not advance the generation")
}

// TestPauseEventAdvancesEpochWhileEligibilityPassIsParked makes the ordering observable without
// relying on scheduler timing: an eligibility pass is parked inside its first clock read (after
// it captured devicePaused=false), then the pause event is delivered. The epoch must already
// have advanced when the callback returns, because a following Wake+Pause could otherwise return
// to the same level before this pass resumes and reuse the first pause's generation.
func TestPauseEventAdvancesEpochWhileEligibilityPassIsParked(t *testing.T) {
	fixture := newPauseFixture(t)
	reference := fixture.reference
	originalNow := reference.now
	entered := make(chan struct{})
	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	var blockNext atomic.Bool
	blockNext.Store(true)
	reference.now = func() time.Time {
		if blockNext.Swap(false) {
			close(entered)
			<-release
		}
		return originalNow()
	}
	reference.subscriber.Emit(struct{}{})
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("eligibility pass never reached its clock read")
	}
	before := reference.pauseEpoch.Load()
	fixture.pause.DevicePause()
	after := reference.pauseEpoch.Load()
	close(release)
	released = true
	require.Greater(t, after, before,
		"the pause event must advance the epoch before a parked pass is allowed to resume")
}
