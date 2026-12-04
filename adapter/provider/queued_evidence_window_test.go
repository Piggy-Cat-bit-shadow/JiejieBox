package provider

// The apply drops a replaced tag's evidence BEFORE it publishes the new registry: the manager
// already registers the replacement, the evidence epochs are the replacement's, and the provider's
// own list - the one a health-check round snapshots - still contains the object that was replaced.
// A stamp captured in that shared window matches the replacement, so the epoch cannot tell the two
// objects apart; only the object identity can. These tests park an apply exactly in that window.
//
// They are in package provider because the window is opened by an unexported barrier seam: it cannot
// be reached dependably by scheduling, and the alternative would be a flaky test that proves nothing.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// TestProviderRoundCannotMeasureAnObjectTheApplyAlreadyReplaced pins the identity half of the
// ownership contract. The round snapshots the previous object and captures the CURRENT stamps; the
// manager has already installed the replacement. Measuring the retired object and writing its
// failure (or delay) would publish it under the replacement's tag and generation.
func TestProviderRoundCannotMeasureAnObjectTheApplyAlreadyReplaced(t *testing.T) {
	fixture := newRecordFixture(t)
	require.NoError(t, fixture.provider.UpdateNodes(recordNodes(map[string]int{"alpha": 1}, nil, nil)))

	const tag = "subscription/alpha"
	parked := make(chan string, 1)
	release := make(chan struct{})
	fixture.provider.testAfterEvidenceDrop = func(droppedTag string) {
		select {
		case parked <- droppedTag:
		default:
		}
		<-release
	}
	updateDone := make(chan error, 1)
	go func() {
		updateDone <- fixture.provider.UpdateNodes(recordNodes(map[string]int{"alpha": 2}, nil, nil))
	}()
	select {
	case droppedTag := <-parked:
		require.Equal(t, tag, droppedTag)
	case <-time.After(10 * time.Second):
		t.Fatal("the apply never reached its evidence-drop barrier")
	}

	// The shared window: the manager registers rev2, the provider still publishes rev1, and the
	// tag's evidence has already been dropped under the new generation's stamps.
	current, found := fixture.manager.Outbound(tag)
	require.True(t, found)
	published, found := fixture.provider.Outbound(tag)
	require.True(t, found)
	require.NotSame(t, published, current,
		"the fixture must stand in the window where the provider still publishes the retired object")

	round, err := fixture.provider.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotContains(t, round, tag,
		"the round must not report a measurement of the object the apply already retired")

	close(release)
	require.NoError(t, <-updateDone)

	history := service.PtrFromContext[urltest.HistoryStorage](fixture.provider.ctx)
	require.Nil(t, history.LoadURLTestHistory(tag),
		"a round that captured the replacement's stamps must not write the retired object's result")
	_, loaded := history.LoadDisplayResult(tag)
	require.False(t, loaded,
		"a failure of the retired object must not become the replacement's display terminal state")
}
