package daemon

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// TestRootRecheckFailureRetainsTheHealthyInstance is the narrow window Codex called out: the
// preparation was ready, but the Root Binder died before the close-old step. The recheck must fail
// the apply while the old instance is still running.
func TestRootRecheckFailureRetainsTheHealthyInstance(t *testing.T) {
	previousOS := platformAutoRedirectPreparationOS
	platformAutoRedirectPreparationOS = "android"
	t.Cleanup(func() {
		platformAutoRedirectPreparationOS = previousOS
	})

	// ready on the preparation, then the Binder class on the recheck.
	platformInterface := &handoffTestPlatform{prepareResults: []int32{0, 4}}
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service.MustRegister[adapter.PlatformInterface](ctx, platformInterface)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() {
		_ = started.CloseService()
		started.Close()
	})

	portA := freeLoopbackPort(t)
	reportA, err := started.ApplyServiceChangeWithRequest(context.Background(), "root-recheck-a", cfg01Profile(portA), nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusStarted, reportA.Status)
	echoAddress := cfg01EchoServer(t)
	require.Equal(t, []byte("before-recheck"), cfg01EchoThroughSocks(t, portA, echoAddress, []byte("before-recheck")))

	tunCandidate := `{
  "log": {"level": "error"},
  "inbounds": [{"type": "tun", "tag": "tun-in", "auto_route": true, "auto_redirect": true, "address": ["172.19.0.1/30"]}],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"}
}`
	reportB, applyErr := started.ApplyServiceChangeWithRequest(
		context.Background(),
		"root-recheck-b",
		tunCandidate,
		&OverrideOptions{AutoRedirect: true},
	)
	require.Error(t, applyErr)
	require.Equal(t, ServiceChangeStatusFailed, reportB.Status)
	require.True(t, reportB.Retained)
	require.Equal(t, reportA.InstanceID, started.currentInstanceID())
	require.Equal(t, 2, platformInterface.prepareCalls, "the pre-teardown recheck must actually run")
	require.Equal(t, []byte("after-recheck"), cfg01EchoThroughSocks(t, portA, echoAddress, []byte("after-recheck")))
}

// TestRootPreparationFailureRetainsTheHealthyInstance is the A-02 gate: the explicit Root
// preparation is the last step BEFORE the healthy instance is closed. A device without a Root
// service (or a denied/timed-out preparation) must leave the running Box, its listener and its
// bytes exactly where they were, and report the attempt as failed + retained.
//
// This drives the real apply entry and a real loopback SOCKS listener. The candidate is a TUN
// configuration with auto_redirect; the preparation answers "no Root service", so the TUN is never
// constructed and the old listener must still carry bytes.
func TestRootPreparationFailureRetainsTheHealthyInstance(t *testing.T) {
	previousOS := platformAutoRedirectPreparationOS
	platformAutoRedirectPreparationOS = "android"
	t.Cleanup(func() {
		platformAutoRedirectPreparationOS = previousOS
	})

	platformInterface := &handoffTestPlatform{prepareResult: 1}
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service.MustRegister[adapter.PlatformInterface](ctx, platformInterface)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() {
		_ = started.CloseService()
		started.Close()
	})

	portA := freeLoopbackPort(t)
	reportA, err := started.ApplyServiceChangeWithRequest(context.Background(), "root-retain-a", cfg01Profile(portA), nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusStarted, reportA.Status)
	require.NotEmpty(t, reportA.InstanceID)

	echoAddress := cfg01EchoServer(t)
	before := cfg01EchoThroughSocks(t, portA, echoAddress, []byte("before-root-preparation"))
	require.Equal(t, []byte("before-root-preparation"), before)

	tunCandidate := `{
  "log": {"level": "error"},
  "inbounds": [{
    "type": "tun",
    "tag": "tun-in",
    "auto_route": true,
    "auto_redirect": true,
    "address": ["172.19.0.1/30"]
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"}
}`
	reportB, applyErr := started.ApplyServiceChangeWithRequest(
		context.Background(),
		"root-retain-b",
		tunCandidate,
		&OverrideOptions{AutoRedirect: true},
	)
	require.Error(t, applyErr, "a non-ready Root preparation must fail the apply before it closes the old instance")
	require.NotNil(t, reportB)
	require.Equal(t, ServiceChangeStatusFailed, reportB.Status)
	require.True(t, reportB.Retained, "the healthy instance must be retained")
	require.Equal(t, reportA.InstanceID, reportB.InstanceID, "the same instance must still be running")
	require.Equal(t, reportA.InstanceID, started.currentInstanceID())
	require.Equal(t, 1, platformInterface.prepareCalls, "the preparation must run exactly once for this apply")

	after := cfg01EchoThroughSocks(t, portA, echoAddress, []byte("after-root-preparation"))
	require.Equal(t, []byte("after-root-preparation"), after,
		"the old listener must still carry bytes after a refused Root start")
}

// TestMultipleAutoRedirectTunsAreRejectedBeforeClose pins the Android product boundary: the client
// drives one packet tunnel, so two Root-redirect inbounds are a configuration error. The rejection
// happens before the healthy instance is closed and before the preparer is called.
func TestMultipleAutoRedirectTunsAreRejectedBeforeClose(t *testing.T) {
	previousOS := platformAutoRedirectPreparationOS
	platformAutoRedirectPreparationOS = "android"
	t.Cleanup(func() {
		platformAutoRedirectPreparationOS = previousOS
	})

	platformInterface := &handoffTestPlatform{prepareResult: 0}
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service.MustRegister[adapter.PlatformInterface](ctx, platformInterface)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() {
		_ = started.CloseService()
		started.Close()
	})

	portA := freeLoopbackPort(t)
	reportA, err := started.ApplyServiceChangeWithRequest(context.Background(), "root-dual-a", cfg01Profile(portA), nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusStarted, reportA.Status)

	dualTun := `{
  "log": {"level": "error"},
  "inbounds": [
    {"type": "tun", "tag": "tun-in-1", "auto_route": true, "auto_redirect": true, "address": ["172.19.0.1/30"]},
    {"type": "tun", "tag": "tun-in-2", "auto_route": true, "auto_redirect": true, "address": ["172.20.0.1/30"]}
  ],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"}
}`
	reportB, applyErr := started.ApplyServiceChangeWithRequest(
		context.Background(),
		"root-dual-b",
		dualTun,
		&OverrideOptions{AutoRedirect: true},
	)
	require.Error(t, applyErr)
	require.Equal(t, ServiceChangeStatusFailed, reportB.Status)
	require.True(t, reportB.Retained)
	require.Equal(t, reportA.InstanceID, started.currentInstanceID())
	require.Zero(t, platformInterface.prepareCalls, "the count check must run before the platform preparer")
}
