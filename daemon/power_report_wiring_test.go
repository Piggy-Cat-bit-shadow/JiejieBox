package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	singtun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

func TestDaemonPowerReportMemoryPressureMapping(t *testing.T) {
	require.Equal(t, powerreport.MemoryPressureNormal, daemonPowerReportMemoryPressure(singtun.MemoryPressureNone))
	require.Equal(t, powerreport.MemoryPressureWarning, daemonPowerReportMemoryPressure(singtun.MemoryPressureWarning))
	require.Equal(t, powerreport.MemoryPressureCritical, daemonPowerReportMemoryPressure(singtun.MemoryPressureCritical))
	require.Equal(t, powerreport.MemoryPressureUnknown, daemonPowerReportMemoryPressure(singtun.MemoryPressure(99)))
}

// Recording on/off must install and clear the Power Report hooks alongside the existing sink and
// diagnostics observer. This uses the real OOM Service/timer start path from the daemon tests.
func TestPowerReportHooksFollowRecordingToggle(t *testing.T) {
	ctx, reclaim, _ := newReclaimTestOOMService(t)
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	instance := &Instance{ctx: ctx, instanceIdentity: "power-report-hook-toggle"}
	instance.registerPowerReport(ctx, false)
	require.False(t, reclaim.PowerReportHooksInstalled(), "off at construction: no hooks may be installed")

	require.NoError(t, manager.Start(powerReportToggleTestOptions(t)))
	require.True(t, reclaim.PowerReportHooksInstalled(), "starting recording must attach both hooks")

	require.NoError(t, manager.Close())
	require.False(t, reclaim.PowerReportHooksInstalled(), "stopping recording must detach the hooks")

	require.NoError(t, manager.Start(powerReportToggleTestOptions(t)))
	require.True(t, reclaim.PowerReportHooksInstalled(), "reopening recording must reattach the hooks")

	require.NoError(t, manager.Close())
	require.False(t, reclaim.PowerReportHooksInstalled())
}

// Instance.Close manually clears the OOM service field before the Box is closed; the hook must
// not stay installed and revive a producer for a manager that is still recording.
func TestRealInstanceCloseDetachesPowerReportHooks(t *testing.T) {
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
	oomService := service.FromContext[*oomkiller.Service](instance.ctx)
	require.NotNil(t, oomService)
	require.True(t, oomService.PowerReportHooksInstalled())
	require.NoError(t, started.CloseService())
	require.False(t, oomService.PowerReportHooksInstalled(),
		"Instance.Close must detach hooks even while the recording manager is still active")
	require.NoError(t, manager.Close())
}
