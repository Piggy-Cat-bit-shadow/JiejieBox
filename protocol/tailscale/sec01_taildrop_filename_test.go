//go:build with_tailscale

package tailscale

// SEC-01: the file-reception boundary, at its first and cheapest gate.
//
// The receive directory is attacker-influenced: a Taildrop sender chooses the file name, and the
// manager then opens, stats, renames, truncates and removes paths built from it. The symlink half of
// that boundary is already covered (taildrop_root_test.go, upstream 9ceabd283). This file covers
// the NAME half - the gate every entry point calls before building a path:
//
//	putFile, openFile, deleteFile, cancelReceiving, the inbox HTTP handler, and the sender id.
//
// The contract asserted here: a name that could address anything other than one file directly
// inside the receive directory is refused with the explicit `taildrop: invalid filename` error, and
// a refused receive creates NOTHING on disk. A positive control runs through the same fixture, so
// the refusals cannot be passing because the manager is broken.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSEC01TaildropFileNameBoundary(t *testing.T) {
	accepted := []string{
		"photo.jpg",
		".hidden",
		"a file with spaces.txt",
		"名字.txt",
		"archive.tar.gz",
		"photo (1).jpg",
	}
	for _, name := range accepted {
		require.NoError(t, validateTaildropFileName(name), "a plain file name must be accepted: %q", name)
	}

	rejected := map[string]string{
		"empty":              "",
		"current directory":  ".",
		"parent directory":   "..",
		"parent traversal":   "../escape.txt",
		"windows traversal":  `..\escape.txt`,
		"subdirectory":       "sub/escape.txt",
		"windows subdir":     `sub\escape.txt`,
		"absolute unix":      "/etc/passwd",
		"absolute windows":   `C:\Windows\System32\evil.dll`,
		"drive relative":     `C:escape.txt`,
		"UNC":                `\\server\share\evil.dll`,
		"nul byte":           "name\x00.txt",
		"overlong":           strings.Repeat("a", 256),
		"partial suffix":     "report.txt" + taildropPartialSuffix,
		"deleted suffix":     "report.txt" + taildropDeletedSuffix,
		"invalid utf8":       string([]byte{0xff, 0xfe, 0xfd}),
		"trailing separator": "dir/",
	}
	for label, name := range rejected {
		err := validateTaildropFileName(name)
		require.Error(t, err, "the boundary accepted %s: %q", label, name)
		require.ErrorIs(t, err, errTaildropInvalidFileName,
			"the %s case was refused for a different reason than the boundary check: %v", label, err)
	}
}

// TestSEC01ARefusedReceiveCreatesNothing is the "clear refusal without residue" half: the rejection
// happens before the partial file is opened, so no partial file, marker or directory appears.
func TestSEC01ARefusedReceiveCreatesNothing(t *testing.T) {
	received := t.TempDir()
	manager := newTestTaildropManager(t, received)

	for _, name := range []string{"../escape.txt", `..\escape.txt`, "/abs/escape.txt", `C:\escaped.txt`} {
		err := manager.putFile("sender-id", "Sender", name, strings.NewReader("payload"), 0, int64(len("payload")), func() {})
		require.Error(t, err, "putFile accepted %q", name)
		require.ErrorIs(t, err, errTaildropInvalidFileName)
		entries, readErr := os.ReadDir(received)
		require.NoError(t, readErr)
		require.Empty(t, entries, "a refused receive for %q left %v behind", name, entries)
	}
	// Nothing may have escaped to the parent of the receive directory either.
	parent := filepath.Dir(received)
	require.NoFileExists(t, filepath.Join(parent, "escape.txt"))
	require.NoFileExists(t, filepath.Join(parent, "escaped.txt"))

	// Positive control through the SAME manager: the fixture can write, so the empty directory
	// above is the boundary's doing rather than a broken receiver.
	require.NoError(t, manager.putFile("sender-id", "Sender", "accepted.txt", strings.NewReader("payload"), 0, int64(len("payload")), func() {}))
	content, err := os.ReadFile(filepath.Join(received, "accepted.txt"))
	require.NoError(t, err)
	require.Equal(t, "payload", string(content))
	require.NoError(t, manager.deleteFile("accepted.txt"))
}

// TestSEC01TaildropSenderIDIsAlsoAName keeps the second attacker-influenced string in the boundary:
// the sender id is interpolated into the partial file name, so it must be a plain name too.
func TestSEC01TaildropSenderIDIsAlsoAName(t *testing.T) {
	received := t.TempDir()
	manager := newTestTaildropManager(t, received)
	err := manager.putFile("../sender", "Sender", "file.txt", strings.NewReader("x"), 0, 1, func() {})
	require.Error(t, err, "a sender id containing a path separator must be refused")
	require.Empty(t, readDirectory(t, received))
}

func readDirectory(t *testing.T, directory string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(directory)
	require.NoError(t, err)
	return entries
}
