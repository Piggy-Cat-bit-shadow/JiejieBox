//go:build with_tailscale

package tailscale

// Regression coverage for upstream 9ceabd283 ("Fix symlink escape in Taildrop
// receive directory").
//
// The receive directory is attacker-influenced: a sender chooses the file name,
// and the manager then opens, stats, renames and removes paths built from it. A
// symlink planted in the directory used to be followed, so a name could read or
// write outside the directory. Every one of these tests would pass against the
// raw os.* path the pre-fix code used and fails against a handle that is
// confined to the directory.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func newTestTaildropManager(t *testing.T, directory string) *taildropManager {
	t.Helper()
	return newTaildropManager(context.Background(), logger.NOP(), "test", directory, nil)
}

// symlinkOrSkip creates a symlink and skips the test where the platform or the
// runner does not allow it. The escape tests are about what happens after the
// link exists, not about the privilege to create one.
func symlinkOrSkip(t *testing.T, target string, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("this environment cannot create symlinks: %v", err)
	}
}

// escapeFixture builds the shape of the attack: a file outside the receive
// directory and a symlink to it inside.
func escapeFixture(t *testing.T) (received string, outside string, secret string) {
	t.Helper()
	received = t.TempDir()
	outside = t.TempDir()
	secret = filepath.Join(outside, "secret.txt")
	require.NoError(t, os.WriteFile(secret, []byte("outside the receive directory"), 0o600))
	symlinkOrSkip(t, secret, filepath.Join(received, "escape.txt"))
	return
}

func TestTaildropReceiveRootRejectsSymlinkEscape(t *testing.T) {
	received, outside, secret := escapeFixture(t)

	// The fixture must be a real escape, or the assertion below proves nothing.
	// The raw path is what the pre-fix code used.
	raw, err := os.ReadFile(filepath.Join(received, "escape.txt"))
	require.NoError(t, err)
	require.Equal(t, "outside the receive directory", string(raw))
	require.Equal(t, secret, filepath.Join(outside, "secret.txt"))

	manager := newTestTaildropManager(t, received)
	file, _, err := manager.openFile("escape.txt")
	if file != nil {
		file.Close()
	}
	require.Error(t, err, "openFile must refuse a name that resolves outside the receive directory")
	if err != nil {
		// The failure has to be the escape check, not a missing file: the link
		// exists and points at a real readable file.
		require.NotContains(t, err.Error(), "no such file")
	}

	require.True(t, fileExists(secret), "the outside file must be untouched")
}

func TestTaildropPutFileDoesNotWriteThroughSymlink(t *testing.T) {
	received := t.TempDir()
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	require.NoError(t, os.WriteFile(victim, []byte("original"), 0o600))

	senderID := "sender1"
	baseName := "payload.txt"
	partialName := baseName + "." + senderID + taildropPartialSuffix
	symlinkOrSkip(t, victim, filepath.Join(received, partialName))

	manager := newTestTaildropManager(t, received)
	err := manager.putFile(senderID, "sender", baseName, strings.NewReader("attacker bytes"), 0, -1, nil)
	require.Error(t, err, "putFile must not create the partial file through a symlink")

	content, readErr := os.ReadFile(victim)
	require.NoError(t, readErr)
	require.Equal(t, "original", string(content), "the outside file must not be written through the link")
}

func TestTaildropDeleteFileRemovesLinkOnly(t *testing.T) {
	received, _, secret := escapeFixture(t)

	manager := newTestTaildropManager(t, received)
	require.NoError(t, manager.deleteFile("escape.txt"))

	_, err := os.Lstat(filepath.Join(received, "escape.txt"))
	require.True(t, os.IsNotExist(err), "the link itself must be removed")
	require.True(t, fileExists(secret), "deleting a name must never delete what it points at")
}

func TestTaildropReadDirectoryListsThroughOneHandle(t *testing.T) {
	received := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(received, "plain.txt"), []byte("x"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(received, "subdirectory"), 0o700))
	// A symlink is part of the listing too, but creating one is platform
	// privileged; add it only where this runner allows it.
	symlinkErr := os.Symlink(filepath.Join(received, "plain.txt"), filepath.Join(received, "link.txt"))

	manager := newTestTaildropManager(t, received)
	entries, err := manager.readDirectory()
	require.NoError(t, err)

	names := make([]string, 0, len(entries))
	var regular int
	for _, entry := range entries {
		names = append(names, entry.Name())
		if entry.Type().IsRegular() {
			regular++
		}
	}
	if symlinkErr == nil {
		require.Equal(t, []string{"link.txt", "plain.txt", "subdirectory"}, names, "names must stay sorted")
		require.Equal(t, 1, regular, "only plain.txt is a regular file: the symlink is listed as a link and the subdirectory as a directory")
	} else {
		require.Equal(t, []string{"plain.txt", "subdirectory"}, names, "names must stay sorted")
		require.Equal(t, 1, regular)
	}
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
