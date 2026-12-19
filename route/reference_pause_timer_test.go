package route

import (
	"testing"
	"time"

	"github.com/sagernet/sing/common/observable"
	"github.com/sagernet/sing/service/pause"
	"github.com/stretchr/testify/require"
)

func TestAcceptedIdleEndpointKeepsBusyPeerRetry(t *testing.T) {
	m, busy := armOwnedRetryProbe(t)
	idle := &ownedSuspendRetryEndpoint{onDemandTestEndpoint: onDemandTestEndpoint{tag: "idle-endpoint"}, results: make(chan bool, 1)}
	m.keepIdle[idle] = true
	paused, epoch := m.pauseState()
	keepIdle := make(map[any]bool)
	for _, endpoint := range []*ownedSuspendRetryEndpoint{busy, idle} {
		m.applyKeepIdle(keepIdle, idleTarget{
			value: endpoint, keeper: endpoint, tag: endpoint.Tag(), devicePaused: paused, pauseEpoch: epoch,
		})
	}
	m.drainApply()
	require.False(t, <-busy.results, "endpoint A still has detach-only traffic")
	require.True(t, <-idle.results, "endpoint B can suspend independently")
	_, armed := m.recheckDeadline()
	require.True(t, armed, "B's successful suspend cannot erase A's outstanding retry")
}

func TestTimerFromOldPauseDoesNotEmitWhileWakePassIsPending(t *testing.T) {
	m, _ := armOwnedRetryProbe(t)
	m.subscriber = observable.NewSubscriber[struct{}](1)
	t.Cleanup(func() { _ = m.subscriber.Close() })
	subscription, _ := m.subscriber.Subscription()
	now := time.Now()
	epoch := m.pauseEpoch.Load()
	m.pauseStateAccess.Lock()
	m.armSuspendRetry(epoch, now.Add(time.Minute), now)
	m.pauseStateAccess.Unlock()
	generation := m.recheckGeneration
	m.recheckTimer.Stop()
	m.handlePauseEvent(pause.EventDeviceWake)
	select {
	case <-subscription:
	default:
		t.Fatal("the wake must emit the pending new pass")
	}
	m.onRecheck(generation)
	select {
	case <-subscription:
		t.Fatal("the old pause's already-running timer emitted after wake")
	default:
	}
}

func TestReplacedPhysicalTimerCannotConsumeNewDeadline(t *testing.T) {
	m, _ := armOwnedRetryProbe(t)
	now := time.Now()
	m.armRecheck(now.Add(time.Hour))
	older := m.recheckGeneration
	m.armRecheck(now.Add(time.Minute))
	m.onRecheck(older)
	deadline, armed := m.recheckDeadline()
	require.True(t, armed)
	require.Equal(t, now.Add(time.Minute), deadline)
}

func TestMatchingPhysicalTimerConsumesBothEqualDeadlines(t *testing.T) {
	m, _ := armOwnedRetryProbe(t)
	now := time.Now()
	deadline := now.Add(time.Hour)
	m.armRecheck(deadline)
	m.pauseStateAccess.Lock()
	m.armSuspendRetry(m.pauseEpoch.Load(), deadline, now)
	m.pauseStateAccess.Unlock()
	m.recheckTimer.Stop()
	m.onRecheck(m.recheckGeneration)
	_, armed := m.recheckDeadline()
	require.False(t, armed)
	require.True(t, m.routeRecheckAt.IsZero())
	require.True(t, m.suspendRetryAt.IsZero())
}

type connectingOwnedSuspendEndpoint struct {
	ownedSuspendRetryEndpoint
	published bool
}

func (e *connectingOwnedSuspendEndpoint) OnDemandSuspendSnapshot() any {
	if !e.published {
		return nil
	}
	return &e.ownedSuspendRetryEndpoint
}
func TestPauseBeforeSessionPublicationRetainsEligibility(t *testing.T) {
	m, _ := armOwnedRetryProbe(t)
	endpoint := &connectingOwnedSuspendEndpoint{ownedSuspendRetryEndpoint: ownedSuspendRetryEndpoint{
		onDemandTestEndpoint: onDemandTestEndpoint{tag: "connecting-endpoint"},
		results:              make(chan bool, 1),
	}}
	m.keepIdle[endpoint] = true
	paused, epoch := m.pauseState()
	m.applyKeepIdle(make(map[any]bool), idleTarget{
		value: endpoint, keeper: endpoint, tag: endpoint.Tag(), devicePaused: paused, pauseEpoch: epoch,
	})
	m.drainApply()
	endpoint.published = true
	_, armed := m.recheckDeadline()
	select {
	case <-endpoint.results:
		return
	default:
	}
	require.True(t, armed, "a session published after the pause pass must still become eligible without unrelated route activity")
}

func TestPreviouslySuspendedEndpointCanRearmWhileReconnecting(t *testing.T) {
	for _, rePause := range []bool{false, true} {
		name := "same-pause"
		if rePause {
			name = "wake-then-pause"
		}
		t.Run(name, func(t *testing.T) {
			m, _ := armOwnedRetryProbe(t)
			endpoint := &connectingOwnedSuspendEndpoint{ownedSuspendRetryEndpoint: ownedSuspendRetryEndpoint{
				onDemandTestEndpoint: onDemandTestEndpoint{tag: "reconnecting-endpoint"},
				results:              make(chan bool, 2),
			}, published: true}
			m.keepIdle[endpoint] = true
			pass := func() {
				level, epoch := m.pauseState()
				keepIdle := make(map[any]bool)
				m.applyKeepIdle(keepIdle, idleTarget{value: endpoint, keeper: endpoint, tag: endpoint.Tag(), devicePaused: level, pauseEpoch: epoch})
				m.keepIdle = keepIdle
				m.drainApply()
			}
			pass()
			require.True(t, <-endpoint.results)
			// A new detour demand wakes the client outside the route activity ledger. Its
			// replacement session is not published when the next ordinary pass observes it.
			endpoint.published = false
			if rePause {
				m.handlePauseEvent(pause.EventDeviceWake)
				m.handlePauseEvent(pause.EventDevicePaused)
			}
			pass()
			endpoint.published = true
			_, armed := m.recheckDeadline()
			require.True(t, armed, "previous success cannot retire the obligation to recheck a later connection attempt")
		})
	}
}
