package adapter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMemoryCacheExecutionGateMonotonicPublishAndRevoke pins the shared gate's ordering facts:
// the atomic permit is the scheduler-owner synchronization boundary, so a delayed older publish
// (for example an old poll's notification landing after a newer direct write) must not overwrite
// the current permit, and Revoke must make Current miss immediately.
func TestMemoryCacheExecutionGateMonotonicPublishAndRevoke(t *testing.T) {
	var gate MemoryCacheExecutionGate
	_, ok := gate.Current()
	require.False(t, ok, "a fresh gate has no permit")

	newer := MemoryCacheExecutionPermit{Instance: 1, PermissionVersion: 2, Level: 2, AuthorityVersion: 7}
	older := newer
	older.PermissionVersion = 1
	older.Level = 1
	gate.Publish(newer)
	gate.Publish(older) // delayed old publication: must be ignored
	current, ok := gate.Current()
	require.True(t, ok)
	require.Equal(t, newer, current)

	// Equal version with different fields is also stale: only a strictly greater version may
	// replace the current authorization.
	equalVersion := newer
	equalVersion.Level = 1
	gate.Publish(equalVersion)
	current, ok = gate.Current()
	require.True(t, ok)
	require.Equal(t, newer, current)

	gate.Revoke()
	_, ok = gate.Current()
	require.False(t, ok, "revocation must be visible before any owner action can claim it")
	gate.Publish(newer) // equal to the revoked version: a late old publish must not resurrect it
	_, ok = gate.Current()
	require.False(t, ok, "the highest permission version must survive Revoke as a floor")

	regrant := newer
	regrant.PermissionVersion = 3
	regrant.Level = 1
	gate.Publish(regrant)
	current, ok = gate.Current()
	require.True(t, ok)
	require.Equal(t, regrant, current)
}
