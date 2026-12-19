package route

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

type currentDispositionEndpoint struct {
	ownedSuspendRetryEndpoint
	disposition adapter.OnDemandSuspendDisposition
}

func (e *currentDispositionEndpoint) OnDemandSuspendState() (any, adapter.OnDemandSuspendDisposition) {
	return nil, e.disposition
}

func TestInactiveEndpointClearsOnlyItsPreexistingRetry(t *testing.T) {
	m, _ := armOwnedRetryProbe(t)
	endpoint := &currentDispositionEndpoint{ownedSuspendRetryEndpoint: ownedSuspendRetryEndpoint{
		onDemandTestEndpoint: onDemandTestEndpoint{tag: "closed-after-connecting"},
	}, disposition: adapter.OnDemandSuspendConnecting}
	paused, epoch := m.pauseState()
	target := idleTarget{value: endpoint, keeper: endpoint, tag: endpoint.Tag(), devicePaused: paused, pauseEpoch: epoch}
	m.applyKeepIdle(make(map[any]bool), target)
	_, armed := m.recheckDeadline()
	require.True(t, armed)
	endpoint.disposition = adapter.OnDemandSuspendInactive
	m.applyKeepIdle(make(map[any]bool), target)
	_, armed = m.recheckDeadline()
	require.False(t, armed, "the endpoint's Connecting retry must end when it reports Inactive")
}
