package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// This drives the actual daemon entry and a real box.Box: registerPowerReport is reached from
// newInstance after box.New, then the instance is published, started and stopped. It reads the
// final archive through ordinary files only, so a missing hook cannot be hidden by in-memory
// assertions. No reclaim is expected on Windows: these are lifecycle observations, not a timer.
func TestProductionStartStopPowerDiagnosticsSurviveArchive(t *testing.T) {
	basePath := ""
	if evidenceRoot := os.Getenv("JJB_MEM_DIAG_EVIDENCE_DIR"); evidenceRoot != "" {
		// Opt-in evidence capture for lead's delivery sample. Normal tests still use TempDir.
		var err error
		basePath, err = os.MkdirTemp(evidenceRoot, "daemon-archive-")
		require.NoError(t, err)
	} else {
		basePath = t.TempDir()
	}
	ctx := libboxContext(t)
	var started *StartedService
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, Logger: log.NewNOPFactory().Logger(),
		GateInterval: 20 * time.Millisecond, SampleInterval: 20 * time.Millisecond,
		BurstInterval: 10 * time.Millisecond, FlushInterval: time.Hour, FallbackInterval: time.Hour,
		ProfileCallback: func(string) {},
		ConnectionStats: func() powerreport.ConnectionStats {
			if started == nil {
				return powerreport.ConnectionStats{}
			}
			return started.ConnectionStats()
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	service.MustRegister[*powerreport.Manager](ctx, manager)
	started = NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	first := started.Instance()
	require.NotNil(t, first)
	require.NotEmpty(t, first.instanceIdentity)
	require.Equal(t, first.instanceIdentity, started.currentInstanceID(),
		"report generation and connectionStream identity must be the same captured instance")
	stats := started.ConnectionStats()
	require.True(t, stats.Available, "real StartedService must expose its tracked-connection view")
	require.Equal(t, first.instanceIdentity, stats.Generation)

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	// The close-all observation is urgent and must reach the on-disk draft before shutdown.
	draftEventsPath := filepath.Join(basePath, powerreport.DraftDirectoryName, "events.jsonl")
	require.Eventually(t, func() bool {
		content, readErr := os.ReadFile(draftEventsPath)
		return readErr == nil && strings.Contains(string(content), `"checkpoint":"close-all-settled"`)
	}, 2*time.Second, 10*time.Millisecond)
	// Allow the real 20 ms periodic worker to run at least once; Close's final sample and
	// the urgent flush above already prove actual on-disk visibility without poking internals.
	time.Sleep(80 * time.Millisecond)
	require.NoError(t, started.CloseService())
	require.NoError(t, manager.Close())

	eventsPath := newestPowerEventsPath(t, basePath)
	events := readPowerEvents(t, eventsPath)
	wantCheckpoints := []string{"report-start", "after-box-created", "instance-start-begin", "instance-started", "service-ready", "instance-closing", "instance-closed"}
	found := make(map[string]map[string]any)
	var operationID string
	var settled map[string]any
	var lastEventID float64
	for _, event := range events {
		eventID, _ := event["eventId"].(float64)
		require.GreaterOrEqual(t, eventID, lastEventID, "event ids must be positive, monotonic and unique in the archive")
		lastEventID = eventID
	}
	for _, event := range events {
		if event["t"] == "close-all-requested" {
			operationID, _ = event["operationId"].(string)
		}
		diag, _ := event["memoryDiagnostics"].(map[string]any)
		if diag == nil {
			continue
		}
		require.EqualValues(t, powerreport.MemoryDiagnosticsVersion, diag["version"])
		require.NotEmpty(t, diag["reportId"])
		require.NotEmpty(t, diag["processEpoch"])
		require.NotEmpty(t, diag["observedAt"])
		if event["t"] == "memory-checkpoint" {
			checkpoint, _ := diag["checkpoint"].(string)
			found[checkpoint] = event
		}
		if event["t"] == "memory-observation" && diag["checkpoint"] == "close-all-settled" {
			settled = event
		}
	}
	for _, name := range wantCheckpoints {
		require.NotNil(t, found[name], "real lifecycle checkpoint %q is absent from the exported archive", name)
		memory, _ := found[name]["memoryDiagnostics"].(map[string]any)["memory"].(map[string]any)
		require.NotNil(t, memory, "checkpoint %q must contain an actual snapshot", name)
		require.NotEmpty(t, memory["sampleId"])
		require.NotEmpty(t, memory["processStatus"])
	}
	require.Equal(t, first.instanceIdentity, found["after-box-created"]["memoryDiagnostics"].(map[string]any)["generation"])
	require.Equal(t, first.instanceIdentity, found["service-ready"]["memoryDiagnostics"].(map[string]any)["generation"])
	require.Equal(t, first.instanceIdentity, found["instance-closed"]["memoryDiagnostics"].(map[string]any)["generation"])
	firstID, _ := found["report-start"]["eventId"].(float64)
	createdID, _ := found["after-box-created"]["eventId"].(float64)
	readyID, _ := found["service-ready"]["eventId"].(float64)
	closingID, _ := found["instance-closing"]["eventId"].(float64)
	require.Less(t, firstID, createdID)
	require.Less(t, createdID, readyID)
	require.Less(t, readyID, closingID)
	require.NotEmpty(t, operationID)
	require.NotNil(t, settled, "close-all must leave a real post-traversal reading with captured generation")
	settledDiag := settled["memoryDiagnostics"].(map[string]any)
	require.Equal(t, operationID, settledDiag["operationId"])
	require.Equal(t, first.instanceIdentity, settledDiag["generation"])
	require.NotNil(t, settledDiag["memory"])

	// The periodic series uses the same generation as the lifecycle events, not a fresh or
	// borrowed one. Parse only the first substantial timeline to avoid looking at raw config.
	rawTimeline, err := os.ReadFile(filepath.Join(filepath.Dir(eventsPath), "timeline.jsonl"))
	require.NoError(t, err)
	timelineLines := strings.Split(strings.TrimSpace(string(rawTimeline)), "\n")
	require.NotEmpty(t, timelineLines)
	var sawGeneration bool
	for _, line := range timelineLines {
		if strings.Contains(line, `"connectionGeneration":"`+first.instanceIdentity+`"`) {
			sawGeneration = true
		}
		require.Contains(t, line, `"memoryDiagnostics":{`)
	}
	require.True(t, sawGeneration, "periodic timeline must carry the same live instance identity as the checkpoint")
}
