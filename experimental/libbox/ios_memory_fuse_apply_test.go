package libbox

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIOSMemoryFuseReporterRebindsAfterFailedApplyRetainingRunningTunnel(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, OverrideOptions{}))
	require.True(t, started.OK, started.Error)
	instance := server.Instance()
	device := &tunFailureTestDevice{}
	published := publishTunnel(server, device)
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	generation, ok := server.platformWrapper.BindIOSMemoryFuseGeneration()
	require.True(t, ok)
	require.Equal(t, published, generation)
	recorder.expect(t, "bind:0", fmt.Sprintf("bind:%d", generation))

	refused := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":`, OverrideOptions{}))
	require.False(t, refused.OK)
	require.Equal(t, "failed", refused.Status)
	require.NotNil(t, refused.Report)
	require.True(t, refused.Report.Retained)
	require.Same(t, instance, server.Instance(), "the retained old Box must still be running")
	requirePublishedDevice(t, server, device, "the retained old tunnel must still be published")

	// Apply suspended the binding (zero). The failed-retained receipt must
	// restore zero then the same still-current old generation, not adopt a
	// new number and not leave Go permanently unbound.
	recorder.expect(t, "bind:0", fmt.Sprintf("bind:0"), fmt.Sprintf("bind:%d", generation))
	require.True(t, server.platformWrapper.CanReportIOSMemoryFuse())
	require.True(t, server.platformWrapper.ReportIOSMemoryFuse(generation, iosMemoryFuseApplyTestBytes))
	recorder.expect(t, fmt.Sprintf("report:%d:%d", generation, iosMemoryFuseApplyTestBytes))
}

func TestIOSMemoryFuseReporterStaysUnboundAfterFailedApplyLeavingNoService(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, OverrideOptions{}))
	require.True(t, started.OK, started.Error)
	device := &tunFailureTestDevice{}
	published := publishTunnel(server, device)
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	generation, ok := server.platformWrapper.BindIOSMemoryFuseGeneration()
	require.True(t, ok)
	require.Equal(t, published, generation)
	recorder.expect(t, "bind:0", fmt.Sprintf("bind:%d", generation))

	failed := decodeApplyOutcome(t, server.ApplyServiceChangeReport(
		`{"log":{"level":"error"},"outbounds":[{"type":"direct","tag":"a","detour":"not-declared"}]}`, OverrideOptions{}))
	require.False(t, failed.OK)
	require.Equal(t, "failed", failed.Status)
	require.NotNil(t, failed.Report)
	require.False(t, failed.Report.Retained)
	require.Nil(t, server.Instance())
	require.Nil(t, publishedTunnel(server))

	// Only the suspension's zero is allowed. There is no running old service
	// to which the fuse may bind, and no successor timer has bound anything.
	recorder.expect(t, "bind:0")
	require.False(t, server.platformWrapper.CanReportIOSMemoryFuse())
	require.False(t, server.platformWrapper.ReportIOSMemoryFuse(generation, iosMemoryFuseApplyTestBytes))
	recorder.expect(t)
}

const iosMemoryFuseApplyTestBytes uint64 = 48 << 20

func TestIOSMemoryFusePendingTerminalSurvivesFailedRetainedApply(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, OverrideOptions{}))
	require.True(t, started.OK, started.Error)
	instance := server.Instance()
	device := &tunFailureTestDevice{}
	published := publishTunnel(server, device)
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper := server.platformWrapper
	generation, ok := wrapper.BindIOSMemoryFuseGeneration()
	require.True(t, ok)
	require.Equal(t, published, generation)
	recorder.expect(t, "bind:0", fmt.Sprintf("bind:%d", generation))

	// Go passed CanReport, but Swift had already unbound before its apply
	// attempt. The rejected callback leaves the irreversible event pending.
	recorder.rejectReport = true
	require.False(t, wrapper.ReportIOSMemoryFuse(generation, iosMemoryFuseApplyTestBytes))
	recorder.expect(t, fmt.Sprintf("report:%d:%d", generation, iosMemoryFuseApplyTestBytes))
	recorder.rejectReport = false

	refused := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":`, OverrideOptions{}))
	require.False(t, refused.OK)
	require.Equal(t, "failed", refused.Status)
	require.NotNil(t, refused.Report)
	require.True(t, refused.Report.Retained)
	require.Same(t, instance, server.Instance())
	requirePublishedDevice(t, server, device, "retained tunnel still published")

	// Suspend zeroes the host binding but keeps the event; the failed-retained
	// reannounce restores zero→same generation and finally gets host ACK.
	recorder.expect(t, "bind:0", "bind:0", fmt.Sprintf("bind:%d", generation),
		fmt.Sprintf("report:%d:%d", generation, iosMemoryFuseApplyTestBytes))
	wrapper.iosMemoryFuseAccess.Lock()
	pendingValid := wrapper.iosMemoryFusePendingValid
	wrapper.iosMemoryFuseAccess.Unlock()
	require.False(t, pendingValid, "acknowledged terminal event must be consumed")
	require.True(t, wrapper.CanReportIOSMemoryFuse())

	// Another retained reannounce must not redeliver the acknowledged event.
	require.True(t, wrapper.reannounceIOSMemoryFuseBinding())
	recorder.expect(t, "bind:0", fmt.Sprintf("bind:%d", generation))
}
