package libbox

// HK-P1-03-R3-LIVE — the published TUN generation belongs to the Box that opened it.
//
// # The defect this file pins
//
// The command server used to retire the current device generation at the START of every apply,
// before the daemon had decided what the change costs. For a change the daemon applies live
// (`applied_live`, and the provider-refresh form of `unchanged`) the Box, its TUN and its
// connection stream all stay - nothing publishes a replacement - so the retirement had no
// counterpart and the FIRST failure report of a tunnel that is still running was dropped. A
// failed attempt that retains the running configuration had the same hole. The reviewer's round-5
// counterexample drove the real `applied_live` entry: same Box, same device generation, first
// report expected 1, measured 0.
//
// # What the tests drive
//
// The REAL entry (`ApplyServiceChangeReport`, through the daemon's own plan/commit), the REAL
// reporter path (the engine-failure handler `NewCommandServer` installs in the service context),
// and the REAL retirement points (a replacement publishes its own device, a stop invalidates). The
// only stand-in is the device itself: it is a generation token here, because a platform TUN is not
// available on a test host.
//
// The clash-mode form of the live apply is in `tun_generation_apply_clash_test.go`; it needs the
// `with_clash_api` tag the real Clash API constructor is built with. The provider-refresh form
// below runs in the ordinary suite, so the contract is exercised on every `go test ./...`.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	tun "github.com/sagernet/sing-tun"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
)

// newTunGenerationServer builds a CommandServer with its own container paths and the given
// platform handler. The platform interface is `refreshPlatform{}`, the honest "no platform
// capability" surface every other end-to-end test in this package uses.
func newTunGenerationServer(t *testing.T, handler CommandServerHandler) *CommandServer {
	t.Helper()
	previousWorking, previousTemp, previousBase := sWorkingPath, sTempPath, sBasePath
	previousUser, previousGroup := sUserID, sGroupID
	sWorkingPath, sTempPath, sBasePath = t.TempDir(), t.TempDir(), t.TempDir()
	sUserID, sGroupID = -1, -1
	t.Cleanup(func() {
		sWorkingPath, sTempPath, sBasePath = previousWorking, previousTemp, previousBase
		sUserID, sGroupID = previousUser, previousGroup
	})
	server, err := NewCommandServer(handler, refreshPlatform{})
	require.NoError(t, err)
	t.Cleanup(server.Close)
	return server
}

// publishTunnel is the test-side stand-in for OpenInterface's publish: it makes device the
// generation the platform is serving, exactly as the production publish does - including recording
// the Box instance that owns it.
func publishTunnel(server *CommandServer, device tun.Tun) uint64 {
	return server.platformWrapper.tunGeneration.publish(device)
}

// publishedTunnel reads the device the generation currently points at, which is the difference
// between "the device is still eligible" and "the generation was retired": the generation NUMBER
// is not lowered by invalidation, so a number-only assertion cannot see this defect.
func publishedTunnel(server *CommandServer) tun.Tun {
	server.platformWrapper.tunGeneration.access.Lock()
	defer server.platformWrapper.tunGeneration.access.Unlock()
	return server.platformWrapper.tunGeneration.device
}

// requirePublishedDevice asserts the generation still names device. The identity is an interface
// value holding the device pointer; `require.Same` only accepts pointers, so the comparison is
// spelled out.
func requirePublishedDevice(t *testing.T, server *CommandServer, device tun.Tun, message string) {
	t.Helper()
	published := publishedTunnel(server)
	require.NotNil(t, published, message)
	require.True(t, published == device, message)
}

// tunFailureHandlerOf returns the handler the product installs in the service context; reports
// delivered through it take the production claim path.
func tunFailureHandlerOf(t *testing.T, server *CommandServer) func(tun.Tun, error) {
	t.Helper()
	handler, loaded := tun.TunFailureHandlerFromContext(server.ctx)
	require.True(t, loaded, "NewCommandServer must install the T03 engine-failure handler")
	return handler
}

// attachGenerationReporter attaches the T03-R3 reporter and returns it together with the handler.
func attachGenerationReporter(t *testing.T, server *CommandServer) (*recordingGenerationReporter, func(tun.Tun, error)) {
	t.Helper()
	reporter := &recordingGenerationReporter{}
	server.SetTunFailureGenerationReporter(reporter)
	return reporter, tunFailureHandlerOf(t, server)
}

// TestALiveApplyKeepsThePublishedDeviceEligible is HK-P1-03-R3-LIVE in its provider-refresh form,
// through the real entry, without a build tag: the document is unchanged, the daemon satisfies the
// reload by refreshing the running Box's remote provider, and reports `applied_live`. The Box, the
// published device and its one-report entitlement must all survive.
func TestALiveApplyKeepsThePublishedDeviceEligible(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	documentServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{"outbounds":[{"type":"socks","tag":"n1","server":"127.0.0.1","server_port":1080}]}`))
	}))
	t.Cleanup(documentServer.Close)
	profile := fmt.Sprintf(`{"log":{"level":"error"},"providers":[{"type":"remote","tag":"p","url":%q,"update_interval":"1h"}]}`, documentServer.URL)

	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(profile, &OverrideOptions{}))
	require.True(t, started.OK, started.Error)
	require.Equal(t, "started", started.Status)
	instance := server.Instance()
	require.NotNil(t, instance)
	device := &tunFailureTestDevice{}
	generation := publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)

	live := decodeApplyOutcome(t, server.ApplyServiceChangeReport(profile, &OverrideOptions{}))
	require.True(t, live.OK, live.Error)
	require.Equal(t, "applied_live", live.Status, "an unchanged document with only remote providers must be refreshed live")
	require.Same(t, instance, server.Instance(), "a live apply must not replace the Box")
	require.Equal(t, generation, uint64(server.CurrentTunnelGeneration()), "a live apply publishes no new TUN")

	handler(device, errors.New("go: engine read: input/output error"))
	reports := reporter.snapshot()
	require.Len(t, reports, 1, "the first report of a TUN kept alive by a live apply must reach the platform")
	require.Equal(t, int64(generation), reports[0].generation)
	require.Equal(t, "go: engine read: input/output error", reports[0].reason)
	requirePublishedDevice(t, server, device,
		"a live apply must keep the device generation: the TUN it names is still the running one")

	// A second live apply must not turn the consumed entitlement into a fresh one.
	again := decodeApplyOutcome(t, server.ApplyServiceChangeReport(profile, &OverrideOptions{}))
	require.True(t, again.OK, again.Error)
	require.Equal(t, "applied_live", again.Status)
	handler(device, errors.New("second engine of the same stack"))
	require.Len(t, reporter.snapshot(), 1, "the generation reported once; a later live apply must not re-arm it")
}

// TestAFailedApplyThatKeepsTheRunningBoxKeepsThePublishedDeviceEligible covers the refusal path:
// an unparseable candidate never touches the Box, and the device it published must stay eligible.
func TestAFailedApplyThatKeepsTheRunningBoxKeepsThePublishedDeviceEligible(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, &OverrideOptions{}))
	require.True(t, started.OK, started.Error)
	instance := server.Instance()
	device := &tunFailureTestDevice{}
	generation := publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)

	refused := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":`, &OverrideOptions{}))
	require.False(t, refused.OK)
	require.Equal(t, "failed", refused.Status)
	require.NotNil(t, refused.Report)
	require.True(t, refused.Report.Retained, "the running configuration was retained")
	require.Same(t, instance, server.Instance(), "a refused candidate must not close the Box")

	handler(device, errors.New("go: engine wait: bad file descriptor"))
	reports := reporter.snapshot()
	require.Len(t, reports, 1, "the retained Box's first report must still reach the platform")
	require.Equal(t, int64(generation), reports[0].generation)
	requirePublishedDevice(t, server, device,
		"a failure that retained the Box must keep the device generation")
}

// TestARebuiltBoxRetiresThePublishedDevice is the other side of the contract: a real rebuild closes
// the old Box, so the old device is silent, the replacement publishes a new generation, and that
// generation owns its own one report.
func TestARebuiltBoxRetiresThePublishedDevice(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, &OverrideOptions{}))
	require.Equal(t, "started", started.Status)
	firstInstance := server.Instance()
	firstDevice := &tunFailureTestDevice{}
	firstGeneration := publishTunnel(server, firstDevice)
	reporter, handler := attachGenerationReporter(t, server)

	restarted := decodeApplyOutcome(t, server.ApplyServiceChangeReport(
		`{"log":{"level":"error"},"route":{"rules":[{"domain":["reload.example"],"action":"reject"}]}}`, &OverrideOptions{}))
	require.True(t, restarted.OK, restarted.Error)
	require.Equal(t, "restarted", restarted.Status)
	require.NotSame(t, firstInstance, server.Instance(), "a routing-rule change needs a new Box")

	handler(firstDevice, errors.New("late report from the closed Box"))
	require.Empty(t, reporter.snapshot(), "the closed Box's device must be silent after a rebuild")

	secondDevice := &tunFailureTestDevice{}
	secondGeneration := publishTunnel(server, secondDevice)
	require.Greater(t, secondGeneration, firstGeneration, "the replacement's TUN allocates the next generation")
	handler(secondDevice, errors.New("go: engine read: device detached"))
	reports := reporter.snapshot()
	require.Len(t, reports, 1, "the replacement generation owns exactly one report")
	require.Equal(t, int64(secondGeneration), reports[0].generation)
	handler(firstDevice, errors.New("still late"))
	require.Len(t, reporter.snapshot(), 1, "the replaced device never reports")
}

// TestAFailedRebuildRetiresThePublishedDevice is the stop that comes from a failed rebuild: the
// running Box is closed before the candidate is built, the candidate then fails to start and no
// recovery store is configured, so nothing is running afterwards. That is a real close, and the
// device it published must be retired and silent.
func TestAFailedRebuildRetiresThePublishedDevice(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, &OverrideOptions{}))
	require.Equal(t, "started", started.Status)
	device := &tunFailureTestDevice{}
	publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)

	// A dangling detour parses, and fails when the new Box initializes its outbounds - after the
	// old Box has been closed. No last-good store is configured on this server, so there is no
	// recovery and nothing is left running.
	failed := decodeApplyOutcome(t, server.ApplyServiceChangeReport(
		`{"log":{"level":"error"},"outbounds":[{"type":"direct","tag":"a","detour":"not-declared"}]}`, &OverrideOptions{}))
	require.False(t, failed.OK)
	require.Equal(t, "failed", failed.Status)
	require.Nil(t, server.Instance(), "a failed rebuild leaves nothing running on this server")
	require.Nil(t, publishedTunnel(server), "the old Box was really closed, so the device is retired")

	handler(device, errors.New("report from the closed Box"))
	require.Empty(t, reporter.snapshot(), "a device whose Box was closed must be silent")
}

// TestARealStopRetiresThePublishedDevice pins the stop boundary: CloseService invalidates before
// the Box is closed, so a report racing the shutdown is a late report.
func TestARealStopRetiresThePublishedDevice(t *testing.T) {
	server := newTunGenerationServer(t, nil)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, &OverrideOptions{}))
	require.Equal(t, "started", started.Status)
	device := &tunFailureTestDevice{}
	publishTunnel(server, device)
	reporter, handler := attachGenerationReporter(t, server)

	require.NoError(t, server.CloseService())
	require.Nil(t, publishedTunnel(server), "a stop retires the device generation")
	handler(device, errors.New("report after the stop"))
	require.Empty(t, reporter.snapshot(), "a report after a real stop must be dropped")
}

// keepReloadHandler is the platform half of the reload/stop entries: its ServiceReload answers
// "nothing to restart" and leaves whatever runs in place. That is the case the libbox entry must
// not turn into a retirement.
type keepReloadHandler struct {
	CommandServerHandler
	reloads int
	stops   int
}

func (h *keepReloadHandler) ServiceReload() error {
	h.reloads++
	return nil
}

func (h *keepReloadHandler) ServiceStop() error {
	h.stops++
	return nil
}

// TestAReloadThePlatformKeptDoesNotRetireThePublishedDevice drives both reload entries with a
// platform that keeps the running Box. Their old pre-emptive invalidation retired the device
// before the platform had done anything, which is the same class of defect as the apply entry.
func TestAReloadThePlatformKeptDoesNotRetireThePublishedDevice(t *testing.T) {
	platform := &keepReloadHandler{}
	server := newTunGenerationServer(t, platform)
	started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, &OverrideOptions{}))
	require.Equal(t, "started", started.Status)
	instance := server.Instance()
	reporter, handler := attachGenerationReporter(t, server)

	legacyDevice := &tunFailureTestDevice{}
	legacyGeneration := publishTunnel(server, legacyDevice)
	require.NoError(t, (*platformHandler)(server).ServiceReload(context.Background()))
	require.Equal(t, 1, platform.reloads)
	handler(legacyDevice, errors.New("go: engine read: input/output error"))
	reports := reporter.snapshot()
	require.Len(t, reports, 1, "the reload left the tunnel running; its first report must reach the platform")
	require.Equal(t, int64(legacyGeneration), reports[0].generation)
	requirePublishedDevice(t, server, legacyDevice,
		"a reload the platform resolved without stopping the Box must keep its device")

	requestedDevice := &tunFailureTestDevice{}
	requestedGeneration := publishTunnel(server, requestedDevice)
	outcome, err := (*platformHandler)(server).ServiceReloadWithRequest(context.Background(), "reload-kept", "")
	require.NoError(t, err)
	require.NotNil(t, outcome)
	require.Equal(t, "reload-kept", outcome.RequestID)
	require.Equal(t, instance, server.Instance(), "the kept Box is still the one serving")
	handler(requestedDevice, errors.New("go: engine wait: bad file descriptor"))
	reports = reporter.snapshot()
	require.Len(t, reports, 2)
	require.Equal(t, int64(requestedGeneration), reports[1].generation)
	requirePublishedDevice(t, server, requestedDevice,
		"the request-identified reload must keep the device too")

	// The stop entry is the real stop: it retires the device before the platform is asked.
	stopDevice := &tunFailureTestDevice{}
	publishTunnel(server, stopDevice)
	require.NoError(t, (*platformHandler)(server).ServiceStop())
	require.Equal(t, 1, platform.stops)
	require.Nil(t, publishedTunnel(server), "a real stop retires the device")
	handler(stopDevice, errors.New("report after the stop"))
	require.Len(t, reporter.snapshot(), 2, "a report after a real stop must be dropped")
}

// TestTheTunnelGenerationRetirementCoversEveryApplyOutcome pins the rule the apply entry applies to
// the daemon's receipt.
//
// The daemon's status is the receipt, not the authority: whether the device survives is decided by
// the lifecycle (a replacement publishes its own device, a stop invalidates). What the receipt
// adds is the difference between the two ways an attempt can end WITHOUT a replacement:
//
//   - a Box was built and started (`started`, `restarted`, `recovered`): its own OpenInterface
//     published the replacement. Retiring anything here would retire the NEW generation, which is
//     how a fix for this defect can introduce the opposite one.
//   - the running Box was kept (`applied_live`, `unchanged`, and a `failed` attempt that retained
//     it): the device is still the platform's tunnel, and its consumed entitlement stays consumed.
//   - nothing is running (`failed` without retention, `interrupted`): the device has no owner; it
//     is a real close and is retired.
//
// `unchanged` is listed even though the current daemon entry never emits it: an identical document
// is still rebuilt (a reload is also how local files are picked up), so the status can only arrive
// from a future entry - and it must arrive with the same "keep the device" contract.
func TestTheTunnelGenerationRetirementCoversEveryApplyOutcome(t *testing.T) {
	testCases := []struct {
		name    string
		status  daemon.ServiceChangeStatus
		running bool
		retire  bool
	}{
		{"unchanged keeps the Box", daemon.ServiceChangeStatusUnchanged, true, false},
		{"applied_live keeps the Box", daemon.ServiceChangeStatusAppliedLive, true, false},
		{"started publishes for the new Box", daemon.ServiceChangeStatusStarted, true, false},
		{"restarted publishes for the new Box", daemon.ServiceChangeStatusRestarted, true, false},
		{"recovered publishes for the recovered Box", daemon.ServiceChangeStatusRecovered, true, false},
		{"failed with the old configuration retained", daemon.ServiceChangeStatusFailed, true, false},
		{"failed with nothing running", daemon.ServiceChangeStatusFailed, false, true},
		{"interrupted with nothing running", daemon.ServiceChangeStatusInterrupted, false, true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			server := newTunGenerationServer(t, nil)
			if testCase.running {
				started := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":{"level":"error"}}`, &OverrideOptions{}))
				require.Equal(t, "started", started.Status)
			}
			device := &tunFailureTestDevice{}
			publishTunnel(server, device)
			server.retireTunnelGenerationAfterApply(&daemon.ServiceChangeReport{Status: testCase.status}, device)
			if testCase.retire {
				require.Nil(t, publishedTunnel(server), "an attempt that left nothing running retires the device")
			} else {
				requirePublishedDevice(t, server, device, "the device must survive this outcome")
			}
		})
	}
}
