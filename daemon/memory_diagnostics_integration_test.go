package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// The real daemon registration path must enable the optional observer on the actual Box-owned
// oomkiller.Service. A sink-only unit check would miss a forgotten EnableMemoryDiagnostics call.
func TestRealOOMServiceGetsDiagnosticsObserverWhenRecorderActive(t *testing.T) {
	basePath := t.TempDir()
	ctx := libboxContext(t)
	registry, ok := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	require.True(t, ok)
	oomkiller.RegisterService(registry)
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, Logger: log.NewNOPFactory().Logger(),
		SampleInterval: time.Hour, FlushInterval: time.Hour,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	service.MustRegister[*powerreport.Manager](ctx, manager)
	started := NewStartedService(ServiceOptions{Context: ctx, OOMKillerDisabled: true})
	t.Cleanup(func() { started.Close() })
	require.NoError(t, started.StartOrReloadService(context.Background(), profileWithOOMService, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	reclaim := service.FromContext[*oomkiller.Service](instance.ctx)
	require.NotNil(t, reclaim)
	observer := reclaim.MemoryDiagnostics()
	require.NotNil(t, observer, "registerPowerReport must install the optional diagnostics observer on the real OOM service")
	require.True(t, observer.Snapshot().Enabled)
	require.NoError(t, started.CloseService())
	require.NoError(t, manager.Close())
}

// The adapter is the exact seam used by Instance.registerPowerReport when an oomkiller.Service
// is present. This proves the frozen producer event enters the real recursive envelope, queue
// worker and archive without turning the numeric oomkiller generation into the Box UUID.
func TestOOMDiagnosticSinkReachesPowerReportEnvelope(t *testing.T) {
	basePath := t.TempDir()
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, Logger: log.NewNOPFactory().Logger(),
		SampleInterval: time.Hour, FlushInterval: time.Hour,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	sink := oomMemoryDiagnosticSink{manager: manager, generation: "box-fixed-generation"}
	at := time.Now().Add(-80 * time.Millisecond)
	sink.RecordMemoryDiagnostic(oomkiller.MemoryDiagnosticEvent{
		Kind: oomkiller.MemoryDiagnosticEventReclaim, EventSequence: 9, At: at,
		InstanceID: 17, LifecycleGeneration: 3, Generation: 42, GenerationKnown: true,
		ObservationSequence: 88, ObservationSequenceKnown: true, ActionID: "action-a1",
		Reclaim: &oomkiller.MemoryDiagnosticReclaim{
			At: at, Kind: "idle", Stage: "pools", Measured: true, Mode: "network_extension",
			Steps: []oomkiller.MemoryDiagnosticReclaimStep{{Name: "cache", Executed: true}, {Name: "runtime", Reason: "gate-denied"}},
		},
	})
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(filepath.Join(basePath, powerreport.DraftDirectoryName, "events.jsonl"))
		return err == nil && strings.Contains(string(content), `"kind":"oom.reclaim"`)
	}, 2*time.Second, 10*time.Millisecond)
	require.NoError(t, manager.Close())
	events := readPowerEvents(t, newestPowerEventsPath(t, basePath))
	var matched map[string]any
	for _, event := range events {
		if event["t"] != "memory-diagnostic" {
			continue
		}
		diag, _ := event["memoryDiagnostics"].(map[string]any)
		if diag != nil && diag["kind"] == "oom.reclaim" {
			matched = event
		}
	}
	require.NotNil(t, matched, "oomkiller event missing from exported archive")
	diag := matched["memoryDiagnostics"].(map[string]any)
	require.Equal(t, "action-a1", diag["actionId"])
	require.Equal(t, "box-fixed-generation", diag["generation"], "the outer identity is the sink's fixed captured Box UUID")
	require.NotEmpty(t, diag["observedAt"])
	require.GreaterOrEqual(t, diag["freshnessMs"].(float64), float64(60))
	payload := diag["payload"].(map[string]any)
	require.Equal(t, "reclaim", payload["kind"])
	require.EqualValues(t, 42, payload["generation"])
	require.Equal(t, true, payload["generationKnown"])
	steps := payload["reclaim"].(map[string]any)["steps"].([]any)
	require.Len(t, steps, 2)
	require.Equal(t, "cache", steps[0].(map[string]any)["name"])
	require.Equal(t, "runtime", steps[1].(map[string]any)["name"])
}

// The recorder worker validates stale auxiliary snapshots through a lock-free generation
// pointer. It must not wait behind a reload writing serviceAccess; the checker also distinguishes
// the replaced generation and the stopped service without trusting processing time.
func TestAuxiliarySnapshotValidatorDoesNotWaitForServiceWriteLock(t *testing.T) {
	started := &StartedService{}
	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{instanceIdentity: "box-generation-A"})
	released := make(chan struct{})
	go func() {
		time.Sleep(300 * time.Millisecond)
		started.serviceAccess.Unlock()
		close(released)
	}()
	begin := time.Now()
	valid := started.AuxiliarySnapshotStillCurrent(powerreport.AuxiliaryMemorySnapshot{Generation: "box-generation-A"})
	elapsed := time.Since(begin)
	require.True(t, valid)
	require.Less(t, elapsed, 100*time.Millisecond, "validation must not synchronously acquire the service lock")
	<-released
	require.False(t, started.AuxiliarySnapshotStillCurrent(powerreport.AuxiliaryMemorySnapshot{Generation: "box-generation-old"}))
	started.serviceAccess.Lock()
	started.setInstanceLocked(nil)
	started.serviceAccess.Unlock()
	require.False(t, started.AuxiliarySnapshotStillCurrent(powerreport.AuxiliaryMemorySnapshot{Generation: "box-generation-A"}),
		"a stopped service cannot validate an old auxiliary result")
}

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
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, Logger: log.NewNOPFactory().Logger(),
		GateInterval: 20 * time.Millisecond, SampleInterval: 20 * time.Millisecond,
		BurstInterval: 10 * time.Millisecond, FlushInterval: time.Hour, FallbackInterval: time.Hour,
		ProfileCallback:           func(string) {},
		StartClassification:       powerreport.StartClassificationColdServiceStart,
		ConnectionStats:           started.ConnectionStats,
		AuxiliarySnapshot:         started.MemoryResourceSnapshot,
		ValidateAuxiliarySnapshot: started.AuxiliarySnapshotStillCurrent,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	service.MustRegister[*powerreport.Manager](ctx, manager)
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
	var sawResourceSnapshot bool
	var sawBoxResources bool
	for _, line := range timelineLines {
		if strings.Contains(line, `"connectionGeneration":"`+first.instanceIdentity+`"`) {
			sawGeneration = true
		}
		require.Contains(t, line, `"memoryDiagnostics":{`)
		if strings.Contains(line, `"resourceSnapshot":{`) &&
			strings.Contains(line, `"capabilityNotPresent"`) &&
			strings.Contains(line, `"instanceGeneration"`) {
			sawResourceSnapshot = true
			// This Windows fixture has no Apple PacketFlow capability. Absence must be explicit
			// and must not present a zero pending queue as measured.
		}
		var decoded struct {
			ResourceSnapshot *struct {
				Data map[string]json.RawMessage `json:"data"`
			} `json:"resourceSnapshot"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &decoded))
		if decoded.ResourceSnapshot != nil {
			var boxData map[string]json.RawMessage
			if json.Unmarshal(decoded.ResourceSnapshot.Data["box"], &boxData) == nil && boxData != nil {
				for _, key := range []string{"Connection", "CarrierLeases", "DNS", "TUN", "XHTTPUpload", "DatagramUpload", "Catalog", "ResidencyOwners", "ResidencyObjects"} {
					require.Contains(t, boxData, key)
				}
				require.Contains(t, string(boxData["DatagramUpload"]), `"Capacity":2097152`)
				require.Contains(t, string(boxData["Connection"]), `"EstimateBasis":"read-buffer estimate only`,
					"copy bytes must stay labelled estimates")
				require.Contains(t, string(boxData["Connection"]), `"ObservedCapacity":{`)
				require.Contains(t, string(boxData["Connection"]), `"KernelSpliceObserved":false`)
				require.Contains(t, string(boxData["CarrierLeases"]), `"Available":true`,
					"the real Box report must walk its outbound owner set for carrier leases")
				require.Contains(t, string(boxData["DNS"]), `"ReverseMapping"`)
				require.Contains(t, string(boxData["DNS"]), `"CacheBytesAreEstimated"`)
				require.Contains(t, string(boxData["XHTTPUpload"]), `"Queue"`)
				sawBoxResources = true
			}
		}
	}
	require.True(t, sawGeneration, "periodic timeline must carry the same live instance identity as the checkpoint")
	require.True(t, sawResourceSnapshot, "recorder worker must attach the daemon resource snapshot to a real sample")
	require.True(t, sawBoxResources, "the real Box owner aggregate must be read and archived")
}

// D03: production report start classification comes from the live lifecycle state observed at
// that exact moment. With no instance yet (service startup) it is cold-service-start; enabling a
// report from settings while an instance is already running is mid-session-existing-instance.
func TestPowerReportStartClassificationUsesLiveInstanceState(t *testing.T) {
	started := &StartedService{}
	require.Equal(t, powerreport.StartClassificationColdServiceStart, started.PowerReportStartClassification())
	started.serviceAccess.Lock()
	started.instance = &Instance{instanceIdentity: "already-running"}
	started.serviceAccess.Unlock()
	require.Equal(t, powerreport.StartClassificationMidSession, started.PowerReportStartClassification())
	started.serviceAccess.Lock()
	started.instance = nil
	started.serviceAccess.Unlock()
	require.Equal(t, powerreport.StartClassificationColdServiceStart, started.PowerReportStartClassification())
	var nilService *StartedService
	require.Equal(t, powerreport.StartClassificationUnspecified, nilService.PowerReportStartClassification())
}
