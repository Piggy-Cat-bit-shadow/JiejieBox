package route

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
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

var _ adapter.OnDemandIdleSuspender = (*pauseEpochKeeper)(nil)

type pauseEpochKeeper struct {
	adapter.Endpoint
	capture func()
	commits int
	forced  int
}

func (e *pauseEpochKeeper) OnDemand() bool { return true }

func (e *pauseEpochKeeper) SetKeepIdleConnections(keep bool) {
	if !keep {
		e.forced++
	}
}

func (e *pauseEpochKeeper) OnDemandSuspendSnapshot() any {
	if e.capture != nil {
		e.capture()
	}
	return e
}

func (e *pauseEpochKeeper) TrySuspendOnDemandIdle(snapshot any, window time.Duration, valid func() bool) bool {
	if snapshot != e || !valid() {
		return false
	}
	e.commits++
	return true
}

// TestOldPausePassCannotBorrowNewPauseEpoch: the pass captured pause A's epoch before its snapshot
// callback. During that snapshot capture the device wakes and pauses again (B). The old decision
// must fail because it still carries epoch A instead of re-reading the current epoch after capture.
func TestOldPausePassCannotBorrowNewPauseEpoch(t *testing.T) {
	keeper := &pauseEpochKeeper{}
	m := &ReferenceManager{
		keepIdle: map[any]bool{keeper: false}, applySignal: make(chan struct{}, 1),
		activity: newTunnelActivity(time.Minute, time.Now),
	}
	m.handlePauseEvent(pause.EventDevicePaused)
	_, passEpoch := m.pauseState()
	keeper.capture = func() {
		m.handlePauseEvent(pause.EventDeviceWake)
		m.handlePauseEvent(pause.EventDevicePaused)
	}
	m.applyKeepIdle(make(map[any]bool), idleTarget{value: keeper, keeper: keeper, tag: "tunnel", devicePaused: true, pauseEpoch: passEpoch})
	m.drainApply()
	require.Zero(t, keeper.commits, "a pass belonging to pause A must not act under epoch B")
}

// TestQueuedFirstPauseDecisionDoesNotSuspendAfterWake: a first keep=true -> false decision queued
// while paused must not fall through to the generic SetKeepIdleConnections(false) after a wake.
func TestQueuedFirstPauseDecisionDoesNotSuspendAfterWake(t *testing.T) {
	keeper := &pauseEpochKeeper{}
	m := &ReferenceManager{
		keepIdle: map[any]bool{keeper: true}, applySignal: make(chan struct{}, 1),
		activity: newTunnelActivity(time.Minute, time.Now), logger: log.NewNOPFactory().Logger(),
	}
	m.handlePauseEvent(pause.EventDevicePaused)
	_, passEpoch := m.pauseState()
	m.applyKeepIdle(make(map[any]bool), idleTarget{value: keeper, keeper: keeper, tag: "tunnel", devicePaused: true, pauseEpoch: passEpoch})
	m.handlePauseEvent(pause.EventDeviceWake)
	m.drainApply()
	require.Zero(t, keeper.forced, "a false queued while paused must not force suspend after wake")
	require.Zero(t, keeper.commits, "the endpoint must not accept a paused proposal after wake")
}

// TestQueuedFirstPauseUsesOwnedSuspensionWhenStillValid is the positive control for the first
// keep=true -> false path: a capable endpoint is asked through its session-bound commit, never
// through the generic SetKeepIdleConnections(false) keeper.
func TestQueuedFirstPauseUsesOwnedSuspensionWhenStillValid(t *testing.T) {
	keeper := &pauseEpochKeeper{}
	m := &ReferenceManager{
		keepIdle: map[any]bool{keeper: true}, applySignal: make(chan struct{}, 1),
		activity: newTunnelActivity(time.Minute, time.Now), logger: log.NewNOPFactory().Logger(),
	}
	m.handlePauseEvent(pause.EventDevicePaused)
	_, passEpoch := m.pauseState()
	m.applyKeepIdle(make(map[any]bool), idleTarget{value: keeper, keeper: keeper, tag: "tunnel", devicePaused: true, pauseEpoch: passEpoch})
	m.drainApply()
	require.Equal(t, 1, keeper.commits)
	require.Zero(t, keeper.forced, "the generic keeper must never force-suspend a capable endpoint")
}
