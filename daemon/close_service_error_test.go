package daemon

// The CloseService result contract.
//
// # The defect this covers
//
// `CloseService` discarded `instance.Close()`'s error and returned a literal nil on every path.
// The two callers that are written to report a failure - boxdd's stop handler and libbox's
// CloseService RPC, which is what the Dart and Swift clients see - could therefore never reach
// their own error branch, so a client was told the tunnel stopped cleanly even when a component
// refused to close. Every `require.NoError(t, CloseService())` in this package was structurally
// unable to fail.
//
// # Why the failure is driven through a seam
//
// Nothing in this package can build a Box whose teardown fails: the teardown scope belongs to
// `box` and its cleanups are unexported, and every component a profile can configure either
// succeeds on close or fails at start. `StartedService.closeInstance` is the one place the Box is
// torn down, so driving it is what makes this contract falsifiable - with `return closeErr`
// changed back to `return nil`, the failing test below goes red. Production leaves the field nil
// and the default is the real method.

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func closeServiceProfile(cachePath string) string {
	return `{
  "log": {"disabled": true},
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"},
  "experimental": {"cache_file": {"enabled": true, "path": "` + cachePath + `"}}
}`
}

// A service that never started has nothing to tear down, and must not invent a failure.
func TestCloseServiceStaysSilentWithNothingToTearDown(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)

	require.NoError(t, service.CloseService())
}

// The propagating half: the teardown's error reaches the caller.
func TestCloseServiceReportsTheTeardownFailure(t *testing.T) {
	teardownErr := errors.New("tun: close adapter: the device is gone")

	ctx := crossSystemContext(t, t.TempDir(), nil)
	service := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)
	service.closeInstance = func(*Instance) error { return teardownErr }
	service.setInstanceLocked(&Instance{})

	err := service.CloseService()
	require.ErrorIs(t, err, teardownErr,
		"the teardown's error must reach the caller: the RPC above it is the client's only signal")
	require.Nil(t, service.Instance(), "the instance must be released whatever the teardown said")
}

// A successful teardown returns nil, and runs exactly once.
func TestCloseServiceReportsSuccessThroughTheSameSeam(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)
	var calls atomic.Int32
	service.closeInstance = func(*Instance) error {
		calls.Add(1)
		return nil
	}
	service.setInstanceLocked(&Instance{})

	require.NoError(t, service.CloseService())
	require.EqualValues(t, 1, calls.Load(), "teardown runs exactly once")
	require.NoError(t, service.CloseService(), "a second stop has nothing to tear down")
	require.EqualValues(t, 1, calls.Load(), "and must not close twice")
}

// A clean teardown through the real path stays silent: start a real Box, stop it, and stop again.
func TestCloseServiceStaysSilentOnACleanTeardown(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)

	require.NoError(t, service.StartOrReloadService(context.Background(),
		closeServiceProfile(filepath.ToSlash(filepath.Join(t.TempDir(), "cache.db"))), nil))

	require.NoError(t, service.CloseService())
	require.NoError(t, service.CloseService())
}
