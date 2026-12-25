package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

func powerReportToggleTestOptions(t *testing.T) powerreport.Options {
	t.Helper()
	return powerreport.Options{
		BasePath:         t.TempDir(),
		Logger:           log.NewNOPFactory().Logger(),
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	}
}

// The Windows settings toggle calls Manager.Close/Start without rebuilding the Box. The
// oomkiller observer and reclaim sink are wired per instance, so they must follow those
// transitions. Leaving the observer installed after Close keeps every poll building the
// per-poll diagnostic offer snapshot, ring entry and pending copy for a recorder that is gone.
func TestPowerReportSwitchDetachesAndReattachesOOMDiagnostics(t *testing.T) {
	ctx, reclaim, _ := newReclaimTestOOMService(t)
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)

	instance := &Instance{ctx: ctx, instanceIdentity: "power-report-toggle"}
	instance.registerPowerReport(ctx, false)
	require.Nil(t, reclaim.MemoryDiagnostics(), "off at construction: no observer may be installed")

	require.NoError(t, manager.Start(powerReportToggleTestOptions(t)))
	observer := reclaim.MemoryDiagnostics()
	require.NotNil(t, observer, "starting to record must attach the oomkiller diagnostics observer")

	require.NoError(t, manager.Close())
	require.Nil(t, reclaim.MemoryDiagnostics(), "stopping recording must detach the observer")

	require.NoError(t, manager.Start(powerReportToggleTestOptions(t)))
	replacement := reclaim.MemoryDiagnostics()
	require.NotNil(t, replacement, "starting again must re-attach the observer without a rebuild")
	require.NotSame(t, observer, replacement, "the reopened recording gets a fresh observer")

	require.NoError(t, manager.Close())
	require.Nil(t, reclaim.MemoryDiagnostics())
}

func powerReportOffService(t *testing.T) *StartedService {
	t.Helper()
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	service.MustRegister[*powerreport.Manager](ctx, powerreport.NewManager())
	started := &StartedService{ctx: ctx}
	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{
		ctx: ctx, instanceIdentity: "power-report-off", trafficManager: trafficcontrol.NewManager(),
	})
	started.serviceAccess.Unlock()
	return started
}

// The details map is an argument: checking only inside recordPowerCheckpoint runs after the
// caller has already allocated it. With recording off, neither teardown checkpoint may build one.
func TestPowerReportOffTeardownBuildsNoCheckpointDetails(t *testing.T) {
	started := powerReportOffService(t)
	started.closeInstance = func(*Instance) error { return nil }
	instance := &Instance{instanceIdentity: "power-report-off", revision: "rev"}
	allocs := testing.AllocsPerRun(200, func() {
		if err := started.closeInstanceForTeardown(instance); err != nil {
			t.Fatal(err)
		}
	})
	require.Zero(t, allocs, "recording off must not allocate the two checkpoint details maps")
}

// CloseAllConnections still mints the operation ID (the reclaim request and its late-return
// follow-up share it), but with recording off it must not read the tracker twice or build the
// close-all-settled observation payload map. After the fix only the operation ID and the two
// context registry lookups remain allocated (3 allocations measured on go1.27/windows-amd64).
func TestPowerReportOffCloseAllSkipsReportOnlyInputs(t *testing.T) {
	started := powerReportOffService(t)
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{}); err != nil {
			t.Fatal(err)
		}
	})
	require.LessOrEqual(t, allocs, float64(4),
		"recording off must not allocate the connection counts or the observation payload map; got %v allocs per close-all", allocs)
}

// The recorder gate added above must not hide the checkpoint when recording IS on.
func TestPowerReportOnStillRecordsLifecycleCheckpoint(t *testing.T) {
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	options := powerReportToggleTestOptions(t)
	basePath := options.BasePath
	require.NoError(t, manager.Start(options))

	started := &StartedService{ctx: ctx}
	started.recordPowerCheckpoint("perf-off-probe-checkpoint", "gen", "daemon.test", map[string]any{"ok": true}, true)
	require.NoError(t, manager.Close())

	found := false
	for _, event := range readPowerEvents(t, newestPowerEventsPath(t, basePath)) {
		diagnostic, _ := event["memoryDiagnostics"].(map[string]any)
		if diagnostic != nil && diagnostic["checkpoint"] == "perf-off-probe-checkpoint" {
			found = true
			break
		}
	}
	require.True(t, found, "recording on must still persist the lifecycle checkpoint")
}

// A draft-budget seal moves recording to a fresh recorder without stopping. The oomkiller sink
// and diagnostics observer must follow the new recorder pointer as well: before the listener
// notified on a continuation, the reclaim sink stayed bound to the sealed (closed) recorder for
// the rest of the session and every later reclaim event was lost.
func TestPowerReportContinuationRewiresOOMConsumers(t *testing.T) {
	ctx, reclaim, _ := newReclaimTestOOMService(t)
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	instance := &Instance{ctx: ctx, instanceIdentity: "power-report-continuation"}
	instance.registerPowerReport(ctx, false)

	options := powerReportToggleTestOptions(t)
	options.DraftBudgetBytes = 16 << 10
	require.NoError(t, manager.Start(options))
	first := manager.Recorder()
	require.NotNil(t, first)

	deadline := time.Now().Add(5 * time.Second)
	for manager.Recorder() == first && time.Now().Before(deadline) {
		first.RecordMemoryCheckpoint(powerreport.MemoryCheckpoint{
			Name: "fill-draft", Source: "perf-off-test", Generation: "power-report-continuation",
			Urgent: true, Details: map[string]any{"pad": "power report draft budget fill"},
		})
		time.Sleep(10 * time.Millisecond)
	}
	continued := manager.Recorder()
	require.NotNil(t, continued)
	require.NotSame(t, first, continued, "the draft budget seal must continue with a fresh recorder")
	require.Eventually(t, func() bool {
		instance.powerReportAccess.Lock()
		defer instance.powerReportAccess.Unlock()
		return instance.powerReportWiredRecorder == manager.Recorder()
	}, 5*time.Second, 10*time.Millisecond, "the oomkiller consumers must follow the continuation recorder")
	require.NotNil(t, reclaim.MemoryDiagnostics())
	require.NoError(t, manager.Close())
}
