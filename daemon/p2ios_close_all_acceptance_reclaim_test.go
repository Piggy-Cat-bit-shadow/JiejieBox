//go:build p2ios

package daemon

// Host probe for the iOS NetworkExtension post-close reclaim path. It is built only with the
// p2ios tag plus the documented goos overlay (C.IsIos=1 on Windows), exactly like the libbox
// device-axis tests. It links the real Box, real oomkiller policy, real CloseAll traversal and a
// real power-report archive: accepted must be true and the completed action must carry the same
// operationID as the traversal event. This is the accepted/executed witness the non-NE test
// deliberately separates from delivery.

import (
	"context"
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

type neReclaimPlatform struct {
	*handoffTestPlatform
}

func (p *neReclaimPlatform) UnderNetworkExtension() bool { return true }

type neReclaimAction struct {
	kind      string
	stage     string
	gainBytes uint64
	operation string
}

type neReclaimSink struct {
	actions chan neReclaimAction
}

func (s *neReclaimSink) RecordReclaim(kind string, stage string, _ time.Time, _ uint64, _ uint64, gain uint64, _ bool, _ time.Time, operationID string) {
	select {
	case s.actions <- neReclaimAction{kind: kind, stage: stage, gainBytes: gain, operation: operationID}:
	default:
	}
}

func TestCloseAllOnNetworkExtensionAcceptsAndExecutesPostCloseReclaim(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	platform := &neReclaimPlatform{handoffTestPlatform: &handoffTestPlatform{}}
	service.MustRegister[adapter.PlatformInterface](ctx, platform)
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
	started := NewStartedService(ServiceOptions{Context: ctx, OOMKillerEnabled: true, OOMMemoryLimit: 4 << 30})
	t.Cleanup(func() {
		_ = started.CloseService()
		started.Close()
	})
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	reclaim := service.FromContext[*oomkiller.Service](instance.ctx)
	require.NotNil(t, reclaim)
	sink := &neReclaimSink{actions: make(chan neReclaimAction, 32)}
	reclaim.SetReclaimSink(sink)

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaim.PostCloseReclaimRequests())

	require.NoError(t, manager.Close())
	events := readPowerEvents(t, newestPowerEventsPath(t, basePath))
	var traversal map[string]any
	for _, event := range events {
		if event["t"] == "close-all-traversal" {
			traversal = event
		}
	}
	require.NotNil(t, traversal)
	require.Equal(t, true, traversal["reclaimAccepted"], "NetworkExtension policy must accept the request: %v", traversal)
	operationID, _ := traversal["operationId"].(string)
	require.NotEmpty(t, operationID)

	// The accepted pass is asynchronous (100ms grace then executor). Wait for its real completed
	// action and require the operation identity from the CloseAll traversal, not just an action.
	deadline := time.After(5 * time.Second)
	for {
		select {
		case action := <-sink.actions:
			if action.kind == "post-close" && action.operation == operationID {
				require.Equal(t, operationID, action.operation, "post-close action must carry the CloseAll operationID")
				t.Logf("accepted/%s executed kind=%s stage=%s gain=%d", operationID, action.kind, action.stage, action.gainBytes)
				return
			}
		case <-deadline:
			t.Fatal("accepted CloseAll request produced no completed post-close reclaim action")
		}
	}
}
