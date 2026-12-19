package daemon

// One traffic manager feeds many independent subscriptions. Each one owns its snapshot map,
// envelope sequence and drop counter; a blocked or late subscriber must not change what another
// subscriber is told.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"

	"github.com/stretchr/testify/require"
)

func TestConcurrentConnectionSubscriptionsKeepIndependentEnvelopes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	manager := trafficcontrol.NewManager()
	service := newSilentTailService(t, manager, ctx)

	const subscribers = 6
	streams := make([]*collectingStream, subscribers)
	errCh := make(chan error, subscribers)
	for index := range streams {
		stream := newCollectingStream(ctx)
		streams[index] = stream
		go func() {
			errCh <- service.SubscribeConnections(&SubscribeConnectionsRequest{Interval: 100}, stream)
		}()
	}
	for _, stream := range streams {
		require.Eventually(t, func() bool { return len(stream.snapshot()) >= 1 }, 5*time.Second, time.Millisecond,
			"every concurrent subscriber must receive its baseline")
	}

	outbound := testOutbound{}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}
	trackAndCloseTestConnection(t, manager, outbound, metadata)
	closed := manager.ClosedConnections()
	require.Len(t, closed, 1)
	closedID := closed[0].ID.String()

	for index, stream := range streams {
		require.Eventually(t, func() bool {
			for _, batch := range stream.snapshot() {
				for _, event := range batch.Events {
					if event.Id == closedID {
						return true
					}
				}
			}
			return false
		}, 5*time.Second, time.Millisecond, "subscriber %d never received the flow", index)

		batches := stream.snapshot()
		require.NotEmpty(t, batches)
		require.True(t, batches[0].Reset_, "subscriber %d's first batch must be its own baseline", index)
		require.NotEmpty(t, batches[0].InstanceId)
		var lastSequence uint64
		var maxDropped uint64
		for _, batch := range batches {
			require.Equal(t, batches[0].InstanceId, batch.InstanceId)
			require.Less(t, lastSequence, batch.Sequence, "each subscription's own sequence advances strictly")
			lastSequence = batch.Sequence
			if batch.Dropped > maxDropped {
				maxDropped = batch.Dropped
			}
		}
		require.Zero(t, maxDropped, "no subscriber was slow, so nobody may be told there was a loss")
	}

	// A subscription opened after the close gets the full retained snapshot without disturbing the
	// envelopes of the streams that were already running.
	late := newCollectingStream(ctx)
	go func() {
		errCh <- service.SubscribeConnections(&SubscribeConnectionsRequest{Interval: 100}, late)
	}()
	require.Eventually(t, func() bool {
		batches := late.snapshot()
		return len(batches) > 0 && len(batches[0].Events) == 1 && batches[0].Events[0].Id == closedID
	}, 5*time.Second, time.Millisecond, "a late subscriber starts from the retained closed snapshot")

	for index, stream := range streams {
		before := stream.snapshot()
		require.NotEmpty(t, before)
		require.Equal(t, before[0].InstanceId, late.snapshot()[0].InstanceId)
		for _, batch := range stream.snapshot() {
			if batch.Dropped != 0 {
				t.Fatalf("subscriber %d was told about a loss after an independent late subscriber joined", index)
			}
		}
	}

	cancel()
	for range streams {
		select {
		case <-errCh:
		case <-time.After(5 * time.Second):
			t.Fatal("a subscription did not stop after cancellation")
		}
	}
	select {
	case <-errCh:
	case <-time.After(5 * time.Second):
		t.Fatal("the late subscription did not stop after cancellation")
	}
}
