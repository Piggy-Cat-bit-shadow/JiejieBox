package daemon

// The production witness above asserts DELIVERY: PostCloseReclaimRequests counts requests that
// reached the Box's real oom-killer service, before the policy decides. This file asserts the
// other half on a non-NetworkExtension host: the policy refuses, the power-report traversal row
// records reclaimAccepted=false, and no completed reclaim action is delivered to a sink. The two
// facts must never be conflated in evidence.

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

type acceptanceWitnessSink struct {
	actions chan struct{}
}

func (s *acceptanceWitnessSink) RecordReclaim(string, string, time.Time, uint64, uint64, uint64, bool, time.Time, string) {
	select {
	case s.actions <- struct{}{}:
	default:
	}
}

// A real Box plus the product service registry, a real power-report recorder, and a real CloseAll.
// Non-iOS hosts use the non-NetworkExtension policy and must record the refusal separately from
// the delivery count; on iOS the NetworkExtension gate is exercised by the platform run.
func TestCloseAllRecordsPolicyRefusalSeparatelyFromDelivery(t *testing.T) {
	if runtime.GOOS == "ios" {
		t.Skip("iOS may accept the NetworkExtension path; this witness pins the non-NE refusal")
	}
	ctx := crossSystemContext(t, t.TempDir(), nil)
	basePath := t.TempDir()
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath:         basePath,
		Logger:           log.NewNOPFactory().Logger(),
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	}))
	service.MustRegister[*powerreport.Manager](ctx, manager)

	registry, isConcrete := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	require.True(t, isConcrete)
	oomkiller.RegisterService(registry)
	started := NewStartedService(ServiceOptions{
		Context:          ctx,
		OOMKillerEnabled: true,
		OOMMemoryLimit:   4 << 30,
	})
	t.Cleanup(func() {
		_ = started.CloseService()
		started.Close()
	})
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	reclaim := service.FromContext[*oomkiller.Service](instance.ctx)
	require.NotNil(t, reclaim)
	sink := &acceptanceWitnessSink{actions: make(chan struct{}, 1)}
	reclaim.SetReclaimSink(sink)

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaim.PostCloseReclaimRequests(),
		"the request reached the real Box's policy")

	require.NoError(t, manager.Close())
	events := readPowerEvents(t, newestPowerEventsPath(t, basePath))
	var traversal map[string]any
	for _, event := range events {
		if event["t"] == "close-all-traversal" {
			traversal = event
		}
	}
	require.NotNil(t, traversal, "CloseAll must write a close-all-traversal event: %v", events)
	accepted, present := traversal["reclaimAccepted"]
	require.True(t, present, "the traversal must record the policy answer separately: %v", traversal)
	require.Equal(t, false, accepted,
		"a non-NetworkExtension host must record the policy refusal, not just the delivery count")
	select {
	case <-sink.actions:
		t.Fatal("refused post-close reclaim must not execute a reclaim action")
	case <-time.After(150 * time.Millisecond):
	}
}
