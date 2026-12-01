package oomkiller

// The lifecycle half of the explicit post-close pass: what a stop does to work that is already on the
// executor.
//
// The pass must yield at a LAYER boundary, never mid-layer, because the layer itself is a call into
// an owner that cannot be interrupted safely. So stop() joins the running layer, the layer finishes,
// the next boundary observes the stopped lifecycle and the pass ends there: L2/L3 must not run for a
// service that is closing, and the record must name the layer that really executed.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestStopInsideAPostCloseLayerYieldsAtTheNextBoundary pins the exit guarantee for the explicit pass:
// stop waits for the layer that is already running and nothing after it.
func TestStopInsideAPostCloseLayerYieldsAtTheNextBoundary(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	entered := make(chan struct{})
	releaseLayer := make(chan struct{})
	var once sync.Once
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.note("cache")
		once.Do(func() { close(entered) })
		<-releaseLayer
		return 0
	}

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the explicit pass never entered its cache layer")
	}

	stopDone := make(chan struct{})
	go func() {
		fixture.adaptiveTimer.stop()
		close(stopDone)
	}()
	// The layer is still running: stop must not return while an owner is being touched.
	select {
	case <-stopDone:
		t.Fatal("stop returned while the explicit pass was still inside a layer")
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseLayer)
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not return after the interrupted layer finished")
	}

	require.Equal(t, []string{"cache"}, fixture.recordedOrder(),
		"the stopped pass must record the layer it ran and must not start L2/L3 afterwards")
	action := observer.snapshot(*clock).Recent[0]
	require.Equal(t, "cache (stopped)", action.Stage,
		"the record must name the layer that ran and the reason the pass ended")
	require.False(t, fixture.adaptiveTimer.requestPostCloseReclaim(),
		"a stopped lifecycle must refuse a late request")
}
