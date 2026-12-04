package configtx

// 10 — the active document is REPLACED, not rewritten.
//
// The non-combined commit used to write active.json in place. Its own comment claimed that a failed
// write left "the previous active still there and still authoritative", which is only true for a
// failure before the first byte reaches the file: os.WriteFile truncates first, so a short write or
// a full disk leaves a PREFIX of the new document where the complete old one was. These tests fix
// the file in place and prove the old bytes survive a replacement that dies halfway.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// shortWritingActive is the low-level write that stops halfway through an active replacement, the
// way a full disk or a killed process does. It fails both spellings of the write - the target and
// the unpublished temporary file - so it injects the same fault before and after the atomic fix.
func shortWritingActive(errText string) func(path string, content []byte) error {
	return func(path string, content []byte) error {
		base := filepath.Base(path)
		if base == activeName || strings.HasPrefix(base, activeName+tempSuffix) {
			truncated := content[:len(content)/2]
			if err := os.WriteFile(path, truncated, 0o644); err != nil {
				return err
			}
			return errors.New(errText)
		}
		return os.WriteFile(path, content, 0o644)
	}
}

func TestAFailedActiveReplacementKeepsThePreviousDocument(t *testing.T) {
	store, dir := newStore(t, Options{})
	first, err := store.Stage([]byte(`{"config":"first"}`))
	require.NoError(t, err)
	_, err = store.Commit(first)
	require.NoError(t, err)

	failing, err := Open(dir, Options{
		Validator: jsonValidator,
		WriteFile: shortWritingActive("injected: the write stopped halfway"),
	})
	require.NoError(t, err)
	second, err := failing.Stage([]byte(`{"config":"second"}`))
	require.NoError(t, err)
	result, err := failing.Commit(second)
	require.NoError(t, err, "a persistence failure is reported in the result, not as a lost configuration")
	require.False(t, result.Persisted)
	require.NotEmpty(t, result.Warning)

	// This is the assertion that was red before the atomic replacement: the old code had already
	// truncated active.json to half of the second document.
	active, err := store.Active()
	require.NoError(t, err)
	require.Equal(t, `{"config":"first"}`, string(active),
		"a replacement that dies halfway must leave the previous complete document published")

	// A restart agrees with the store, and the failed candidate's temporary file is not state.
	reopened, err := Open(dir, Options{Validator: jsonValidator})
	require.NoError(t, err)
	recovery, err := reopened.Recover()
	require.NoError(t, err)
	require.Equal(t, `{"config":"first"}`, string(recovery.Active),
		"recovery starts the previous complete document, not a truncated candidate")
}

func TestRecoverRemovesAnUnpublishedReplacement(t *testing.T) {
	directory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(directory, activeName), []byte(`{"config":"first"}`), 0o644))
	// Exactly what a crash between the temporary write and the rename leaves behind.
	require.NoError(t, os.WriteFile(filepath.Join(directory, activeName+tempSuffix), []byte(`{"conf`), 0o644))

	store, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	require.False(t, store.Pending())
	recovery, err := store.Recover()
	require.NoError(t, err)
	require.Equal(t, `{"config":"first"}`, string(recovery.Active))

	_, statErr := os.Stat(filepath.Join(directory, activeName+tempSuffix))
	require.True(t, os.IsNotExist(statErr), "an unpublished replacement is not state and is removed")
}
