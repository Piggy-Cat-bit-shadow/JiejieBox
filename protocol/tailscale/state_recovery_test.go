//go:build with_tailscale

package tailscale

// R3-B39 / R2-32 saved-state discriminators.
//
// The pinned ipn/store rejects corrupt JSON, an empty file and a TPM-sealed
// file on this build, and accepts a JSON null into a nil map that panics on
// the first write. Before the recovery, Initialize left all of these at
// Dir/tailscaled.state, so the real tsnet backend failed Start (or panicked).
// These tests drive the same Initialize stage and then open the state with the
// same ipn/store.New that tsnet calls. They use only synthetic temp files.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	tsStore "github.com/sagernet/tailscale/ipn/store"
	"github.com/sagernet/tailscale/tsnet"
	"github.com/stretchr/testify/require"
)

func newR232TestEndpoint(dir string) *Endpoint {
	return &Endpoint{
		ctx:      context.Background(),
		logger:   log.NewNOPFactory().NewLogger("r232-test"),
		server:   &tsnet.Server{Dir: dir, Hostname: "r232-test"},
		taildrop: &taildropManager{directory: filepath.Join(dir, "Taildrop")},
	}
}

func initializeR232(t *testing.T, endpoint *Endpoint) {
	t.Helper()
	scope := adapter.NewScope(endpoint.ctx, log.NewNOPFactory().NewLogger("r232-test-scope"))
	t.Cleanup(func() { _ = scope.Close() })
	require.NoError(t, endpoint.Start(adapter.StartStateInitialize, scope))
}

func corruptStateCopies(t *testing.T, statePath string) []string {
	t.Helper()
	matches, err := filepath.Glob(statePath + ".corrupt-*")
	require.NoError(t, err)
	regular := matches[:0]
	for _, match := range matches {
		info, statErr := os.Stat(match)
		require.NoError(t, statErr)
		if info.Mode().IsRegular() {
			regular = append(regular, match)
		}
	}
	return regular
}

func TestR3B39UnusableSavedStateIsSetAsideAndStoreOpens(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content []byte
	}{
		{"truncated_json", []byte(`{"_machinekey":"AAAA","_profiles":`)},
		{"empty_file", []byte{}},
		{"json_null", []byte("null")},
		{"tpm_sealed", []byte(`{"key":"AQID","nonce":"BAUG","data":"BwgJ"}`)},
		{"bad_value", []byte(`{"_machinekey":123}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			statePath := filepath.Join(dir, "tailscaled.state")
			require.NoError(t, os.WriteFile(statePath, tc.content, 0o600))

			endpoint := newR232TestEndpoint(dir)
			initializeR232(t, endpoint)

			_, err := os.Stat(statePath)
			require.ErrorIs(t, err, fs.ErrNotExist,
				"the unusable state must not stay where tsnet would read it")

			copies := corruptStateCopies(t, statePath)
			require.Len(t, copies, 1, "the original bytes are kept in one set-aside copy")
			got, err := os.ReadFile(copies[0])
			require.NoError(t, err)
			require.Equal(t, tc.content, got, "set-aside copy must hold the original bytes")

			store, err := tsStore.New(func(string, ...any) {}, statePath)
			require.NoError(t, err, "pinned ipn/store must open the state after recovery")
			require.NotNil(t, store)
		})
	}
}

func TestR3B39UsableSavedStateIsNotTouched(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content []byte
	}{
		{"empty_object", []byte(`{}`)},
		{"plaintext_state", []byte(`{"_machinekey":"AQID"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			statePath := filepath.Join(dir, "tailscaled.state")
			require.NoError(t, os.WriteFile(statePath, tc.content, 0o600))

			initializeR232(t, newR232TestEndpoint(dir))

			got, err := os.ReadFile(statePath)
			require.NoError(t, err, "a usable state must remain in place")
			require.Equal(t, tc.content, got)
			require.Empty(t, corruptStateCopies(t, statePath))

			store, err := tsStore.New(func(string, ...any) {}, statePath)
			require.NoError(t, err)
			require.NotNil(t, store)
		})
	}
}

func TestR3B39UnreadableStateIsLeftForTheBackendError(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "tailscaled.state")
	require.NoError(t, os.Mkdir(statePath, 0o700))

	initializeR232(t, newR232TestEndpoint(dir))

	info, err := os.Stat(statePath)
	require.NoError(t, err, "a state that cannot be read must not be moved")
	require.True(t, info.IsDir())
	require.Empty(t, corruptStateCopies(t, statePath))

	_, err = tsStore.New(func(string, ...any) {}, statePath)
	require.Error(t, err, "the read error stays the backend's to report")
}

func TestR3B39OnlyLatestCorruptCopyIsKept(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "tailscaled.state")
	require.NoError(t, os.WriteFile(statePath+".corrupt-1700000000", []byte("older-1"), 0o600))
	require.NoError(t, os.WriteFile(statePath+".corrupt-1700000001-2", []byte("older-2"), 0o600))
	require.NoError(t, os.WriteFile(statePath+".corrupt", []byte("not-a-copy"), 0o600))
	require.NoError(t, os.WriteFile(statePath+".backup", []byte("backup"), 0o600))
	require.NoError(t, os.Mkdir(statePath+".corrupt-keep-dir", 0o700))
	require.NoError(t, os.WriteFile(statePath, []byte("broken-now"), 0o600))

	initializeR232(t, newR232TestEndpoint(dir))

	copies := corruptStateCopies(t, statePath)
	require.Len(t, copies, 1)
	got, err := os.ReadFile(copies[0])
	require.NoError(t, err)
	require.Equal(t, []byte("broken-now"), got)
	for _, gone := range []string{statePath + ".corrupt-1700000000", statePath + ".corrupt-1700000001-2"} {
		_, statErr := os.Stat(gone)
		require.ErrorIs(t, statErr, fs.ErrNotExist, "an earlier corrupt copy must be pruned")
	}
	for _, kept := range []string{statePath + ".corrupt", statePath + ".backup", statePath + ".corrupt-keep-dir"} {
		_, statErr := os.Stat(kept)
		require.NoError(t, statErr, "unrelated entries must be untouched")
	}
}

func TestR3B39ManualCorruptPrefixBackupsSurvivePruning(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "tailscaled.state")
	unrelated := map[string]string{
		statePath + ".corrupt-manual-raw":     "manual-raw",
		statePath + ".corrupt-100":            "short-number",
		statePath + ".corrupt-20261227":       "manual-date",
		statePath + ".corrupt-1700000000-1":   "attempt-one",
		statePath + ".corrupt-1700000000-100": "attempt-hundred",
		statePath + ".corrupt-1700000000-raw": "epoch-with-text",
		statePath + ".corrupt-17000000000":    "eleven-digit",
		statePath + ".corrupt-":               "empty-suffix",
		statePath + ".corrupt":                "no-hyphen",
		statePath + ".backup":                 "backup",
	}
	for name, content := range unrelated {
		require.NoError(t, os.WriteFile(name, []byte(content), 0o600))
	}
	require.NoError(t, os.Mkdir(statePath+".corrupt-keep-dir", 0o700))
	for _, old := range []string{
		statePath + ".corrupt-1700000000",
		statePath + ".corrupt-1700000001-2",
		statePath + ".corrupt-1700000002-42",
	} {
		require.NoError(t, os.WriteFile(old, []byte("generated-old"), 0o600))
	}
	require.NoError(t, os.WriteFile(statePath, []byte("broken-now"), 0o600))

	initializeR232(t, newR232TestEndpoint(dir))

	for name, content := range unrelated {
		got, err := os.ReadFile(name)
		require.NoError(t, err, "unrelated prefix entry must not be deleted: ", filepath.Base(name))
		require.Equal(t, content, string(got), "unrelated prefix entry content must be intact: ", filepath.Base(name))
	}
	_, statErr := os.Stat(statePath + ".corrupt-keep-dir")
	require.NoError(t, statErr, "a directory with the prefix must not be deleted")
	for _, old := range []string{
		statePath + ".corrupt-1700000000",
		statePath + ".corrupt-1700000001-2",
		statePath + ".corrupt-1700000002-42",
	} {
		_, statErr = os.Stat(old)
		require.ErrorIs(t, statErr, fs.ErrNotExist, "an old generated timestamp copy must be pruned")
	}
	// Exactly the newly generated copy carries the current broken state.
	newest := 0
	for _, name := range corruptStateCopies(t, statePath) {
		if content, readErr := os.ReadFile(name); readErr == nil && string(content) == "broken-now" {
			newest++
		}
	}
	require.Equal(t, 1, newest, "the newest generated copy must be kept")
}

func TestR3B39RepeatedInitializeKeepsTheNewestCorruptState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "tailscaled.state")
	endpoint := newR232TestEndpoint(dir)

	require.NoError(t, os.WriteFile(statePath, []byte("first-broken"), 0o600))
	initializeR232(t, endpoint)
	copies := corruptStateCopies(t, statePath)
	require.Len(t, copies, 1)
	got, err := os.ReadFile(copies[0])
	require.NoError(t, err)
	require.Equal(t, []byte("first-broken"), got)

	// A second damaged state before the next lookup: the copy name collides
	// when it falls in the same Unix second, and the older copy is pruned.
	require.NoError(t, os.WriteFile(statePath, []byte("second-broken"), 0o600))
	initializeR232(t, endpoint)
	copies = corruptStateCopies(t, statePath)
	require.Len(t, copies, 1)
	got, err = os.ReadFile(copies[0])
	require.NoError(t, err)
	require.Equal(t, []byte("second-broken"), got)

	// A fresh usable state survives the next Initialize (restart).
	fresh := []byte(`{"_machinekey":"AQID"}`)
	require.NoError(t, os.WriteFile(statePath, fresh, 0o600))
	initializeR232(t, endpoint)
	got, err = os.ReadFile(statePath)
	require.NoError(t, err)
	require.Equal(t, fresh, got)
	require.Len(t, corruptStateCopies(t, statePath), 1)
}
