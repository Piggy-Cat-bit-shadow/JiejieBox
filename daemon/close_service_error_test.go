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
// # Evidence boundaries
//
// The propagating half is pinned one level down, in `box_close_test.go`
// (`TestBoxCloseRepeatsTheFirstResult`: a scope cleanup's error is exactly what `Box.Close`
// returns). This package cannot build a Box whose teardown fails - the teardown scope belongs to
// `box`, its cleanups are unexported, and every component a profile can configure either succeeds
// on close or fails at start - so what is pinned here is the set of inputs this function owns:
// nothing to tear down and an already-stopped service both stay silent.
//
// The round report classifies the failing half as "code closed, runtime negative control blocked
// by the daemon/box package boundary" rather than claiming a red/green pair that does not exist.

import (
	"context"
	"path/filepath"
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

// A clean teardown returns nil, and a second stop - which has no instance left - stays silent
// too. Both are paths the old literal-nil return also satisfied; keeping them pins that the
// propagation change did not turn an ordinary stop into a reported fault.
func TestCloseServiceStaysSilentOnACleanTeardown(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	service := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)

	require.NoError(t, service.StartOrReloadService(context.Background(),
		closeServiceProfile(filepath.ToSlash(filepath.Join(t.TempDir(), "cache.db"))), nil))

	require.NoError(t, service.CloseService())
	require.NoError(t, service.CloseService())
}
