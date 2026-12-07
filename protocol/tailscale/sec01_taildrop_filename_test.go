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

// backslashSeparates is true on the platforms where `\` is a path separator. The product's boundary
// is `filepath.Base(name) == name && filepath.IsLocal(name)`, so the SET of refused names is
// deliberately platform-dependent: `sub\escape.txt` addresses a directory on Windows and one plain
// file inside the receive directory on Unix. Asserting a single cross-platform answer is what made
// the first version of this test pass here and fail on the Linux race job - the test was wrong, not
// the boundary.
var backslashSeparates = filepath.Separator == '\\'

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
		"subdirectory":       "sub/escape.txt",
		"absolute unix":      "/etc/passwd",
		"nul byte":           "name\x00.txt",
		"overlong":           strings.Repeat("a", 256),
		"partial suffix":     "report.txt" + taildropPartialSuffix,
		"deleted suffix":     "report.txt" + taildropDeletedSuffix,
		"invalid utf8":       string([]byte{0xff, 0xfe, 0xfd}),
		"trailing separator": "dir/",
	}
	if backslashSeparates {
		rejected["windows traversal"] = `..\escape.txt`
		rejected["windows subdir"] = `sub\escape.txt`
		rejected["absolute windows"] = `C:\Windows\System32\evil.dll`
		rejected["drive relative"] = `C:escape.txt`
		rejected["UNC"] = `\\server\share\evil.dll`
	}
	for label, name := range rejected {
		err := validateTaildropFileName(name)
		require.Error(t, err, "the boundary accepted %s: %q", label, name)
		require.ErrorIs(t, err, errTaildropInvalidFileName,
			"the %s case was refused for a different reason than the boundary check: %v", label, err)
	}

	// On Unix a backslash is an ordinary character, so the same strings must be ACCEPTED - not
	// ignored. Asserting the acceptance is what makes the platform split a contract instead of a
	// hole: the name resolves to exactly one entry inside the receive directory, which is the whole
	// property the boundary exists to guarantee. The stricter question - should a receiver refuse
	// backslash names everywhere so a receive directory that is later copied to Windows cannot
	// change meaning - is a product/security decision and is recorded as such, not decided here.
	if !backslashSeparates {
		for label, name := range map[string]string{
			"windows traversal": `..\escape.txt`,
			"windows subdir":    `sub\escape.txt`,
			"absolute windows":  `C:\Windows\System32\evil.dll`,
			"drive relative":    `C:escape.txt`,
			"UNC":               `\\server\share\evil.dll`,
		} {
			require.NoError(t, validateTaildropFileName(name),
				"on Unix %s is one plain file name and the boundary must accept it: %q", label, name)
			require.Equal(t, name, filepath.Base(name),
				"the accepted %s must resolve to one entry, not a path", label)
			require.True(t, filepath.IsLocal(name),
				"the accepted %s must stay inside the receive directory", label)
		}
	}
}

// TestSEC01ARefusedReceiveCreatesNothing is the "clear refusal without residue" half: the rejection
// happens before the partial file is opened, so no partial file, marker or directory appears.
func TestSEC01ARefusedReceiveCreatesNothing(t *testing.T) {
	received := t.TempDir()
	manager := newTestTaildropManager(t, received)

	// Only names refused on EVERY platform belong here. The backslash forms are a platform
	// contract, and asserting them here would make this test's verdict depend on the host rather
	// than on the receive path it claims to exercise.
	refused := []string{"../escape.txt", "/abs/escape.txt", ".", "..", "name\x00.txt"}
	for _, name := range refused {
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
