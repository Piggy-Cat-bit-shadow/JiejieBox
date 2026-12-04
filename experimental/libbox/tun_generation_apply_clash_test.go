//go:build with_clash_api

package libbox

// HK-P1-03-R3-LIVE — the Clash-mode form of the live apply.
//
// This is the reviewer's round-4/round-5 counterexample verbatim: two documents that differ only
// in `experimental.clash_api.default_mode`, applied through the real `ApplyServiceChangeReport`
// entry. The daemon commits the mode change in place (`applied_live`): the same Box, the same TUN
// and the same generation number. Before the fix, `applyServiceChange` invalidated the published
// device before the daemon had planned the change, so the first failure report of the still-running
// TUN was dropped: expected 1, measured 0.
//
// The file is behind `with_clash_api` because the real Clash API constructor is what gives the
// running Box a live mode owner. The provider-refresh form of the same contract runs untagged in
// `tun_generation_apply_test.go`.

import (
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// liveModeConfig is a document whose clash_api names a mode the route rules also produce, so a
// switch between Global and Direct is a live change and a real one.
func liveModeConfig(defaultMode string) string {
	return `{
  "log": {"level": "error"},
  "route": {"rules": [
    {"clash_mode": "Global", "action": "reject"},
    {"clash_mode": "Direct", "action": "reject"}
  ]},
  "experimental": {"clash_api": {"default_mode": "` + defaultMode + `"}}
}`
}

// TestRound4LiveApplyKeepsThePublishedDeviceEligible is the exact round-4 reproduction, kept under
// the name the audit asked for.
func TestRound4LiveApplyKeepsThePublishedDeviceEligible(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(liveModeConfig("Global"), &OverrideOptions{}))
	require.True(t, started.OK, started.Error)
	require.Equal(t, "started", started.Status)
	instance := server.Instance()
	require.NotNil(t, instance)

	device := &tunFailureTestDevice{}
	generation := publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)

	live := decodeApplyOutcome(t, server.ApplyServiceChangeReport(liveModeConfig("Direct"), &OverrideOptions{}))
	require.True(t, live.OK, live.Error)
	require.Equal(t, "applied_live", live.Status)
	require.Same(t, instance, server.Instance(), "a mode-only change must not replace the Box")
	require.Equal(t, generation, uint64(server.CurrentTunnelGeneration()),
		"a live apply publishes no new TUN, so the generation number must not move")

	handler(device, errors.New("go: engine read: input/output error"))
	reports := reporter.snapshot()
	require.Len(t, reports, 1,
		"the first report of the TUN a live apply kept must reach the platform (measured 0 before the fix)")
	require.Equal(t, int64(generation), reports[0].generation)
	require.Equal(t, "go: engine read: input/output error", reports[0].reason)
	requirePublishedDevice(t, server, device,
		"a live apply must keep the device generation: the TUN it names is still the running one")
}

// TestLiveAppliesKeepTheConsumedEntitlement is the other half of the reviewer's minimal
// verification: once the generation has reported, a live apply must not re-arm it.
func TestLiveAppliesKeepTheConsumedEntitlement(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(liveModeConfig("Global"), &OverrideOptions{}))
	require.Equal(t, "started", started.Status)
	device := &tunFailureTestDevice{}
	publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)

	handler(device, errors.New("the first engine exit"))
	require.Len(t, reporter.snapshot(), 1)

	for _, mode := range []string{"Direct", "Global"} {
		live := decodeApplyOutcome(t, server.ApplyServiceChangeReport(liveModeConfig(mode), &OverrideOptions{}))
		require.True(t, live.OK, live.Error)
		require.Equal(t, "applied_live", live.Status)
	}
	requirePublishedDevice(t, server, device, "the live applies kept the Box, so they must keep its device")
	handler(device, errors.New("second engine of the same stack"))
	require.Len(t, reporter.snapshot(), 1, "a consumed generation stays consumed across live applies")
}

// TestLiveAppliesAndConcurrentReportsDeliverTheFirstReportOnce runs the claim path against a stream
// of live applies: the entitlement is one report for the generation, and the applies must not
// retire it while the reports race them.
func TestLiveAppliesAndConcurrentReportsDeliverTheFirstReportOnce(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(liveModeConfig("Global"), &OverrideOptions{}))
	require.Equal(t, "started", started.Status)
	instance := server.Instance()
	device := &tunFailureTestDevice{}
	publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)
	live := decodeApplyOutcome(t, server.ApplyServiceChangeReport(liveModeConfig("Direct"), &OverrideOptions{}))
	require.Equal(t, "applied_live", live.Status)

	stop := make(chan struct{})
	flipperDone := make(chan struct{})
	var flips int
	go func() {
		defer close(flipperDone)
		modes := []string{"Global", "Direct"}
		for index := 0; index < 8; index++ {
			select {
			case <-stop:
				return
			default:
			}
			document := liveModeConfig(modes[index%2])
			_ = server.ApplyServiceChangeReport(document, &OverrideOptions{})
			flips++
		}
	}()

	var waitGroup sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			handler(device, errors.New("concurrent engine exit"))
		}()
	}
	close(start)
	waitGroup.Wait()
	close(stop)
	<-flipperDone

	require.Same(t, instance, server.Instance(), "every flip is a live mode change, so the Box stays")
	require.Len(t, reporter.snapshot(), 1, "eight concurrent reports are still one report for the generation")
	requirePublishedDevice(t, server, device, "concurrent live applies must not retire the device")
}
