//go:build with_tailscale

package tailscale

// Regression coverage for the receive root itself, not just the names inside it.
//
// The previous tests only exercised an already-opened receive directory. The
// restricted daemon used to check the directory through one file manager call
// (filemanager.Stat, which resolves the configured path) and then open it with
// a second, independent resolution (os.OpenRoot of the absolute path). A
// directory replaced by an external symbolic link between the two steps was
// followed by the open, even though the policy check had approved only the
// original path.
//
// The fix opens the root through filemanager.OpenRoot. In restricted mode that
// manager opens the working directory once and resolves the checked path
// beneath that handle, so the second resolution is confined even when the
// directory changes after the check. The tests below pin both halves: a
// restricted manager must reject the swap, while the default manager and the
// normal (unswapped) restricted path must keep working.

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"

	"github.com/stretchr/testify/require"
)

// restrictedManagerForTest is a local stand-in for experimental/boxdd's
// restrictedFileManager, which lives in package main. It carries the same
// policy: every operation is confined to workdir, and any part of the path
// that resolves outside it is refused. Path-based operations are implemented
// the same way the daemon implements them; OpenRoot mirrors the daemon's
// restricted mode by opening workdir once and resolving the already-checked
// path beneath that handle.
type restrictedManagerForTest struct {
	workdir string

	// afterCheck runs between the policy check and the open that follows it.
	// Tests use it to model an attacker who replaces the receive directory in
	// that window: a path-based second resolution follows the replacement, a
	// handle-based one does not.
	afterCheck func()

	openRootCalls int
}

func normalizeTestPath(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(filepath.Clean(path))
	}
	return filepath.Clean(path)
}

func (m *restrictedManagerForTest) BasePath(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(m.workdir, name)
}

func (m *restrictedManagerForTest) TempPath() string {
	return m.workdir
}

func (m *restrictedManagerForTest) checkPath(name string) (string, error) {
	path, err := filepath.Abs(m.BasePath(name))
	if err != nil {
		return "", err
	}
	normalizedRoot := normalizeTestPath(m.workdir)
	normalizedPath := normalizeTestPath(path)
	if normalizedPath != normalizedRoot && !strings.HasPrefix(normalizedPath, normalizedRoot+string(filepath.Separator)) {
		return "", os.ErrPermission
	}
	existingPath := path
	for {
		_, err = os.Lstat(existingPath)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parentPath := filepath.Dir(existingPath)
		if parentPath == existingPath {
			return "", err
		}
		existingPath = parentPath
	}
	resolvedRoot, err := filepath.EvalSymlinks(m.workdir)
	if err != nil {
		return "", err
	}
	resolvedExistingPath, err := filepath.EvalSymlinks(existingPath)
	if err != nil {
		return "", err
	}
	remainingPath, err := filepath.Rel(existingPath, path)
	if err != nil {
		return "", err
	}
	resolvedPath := filepath.Join(resolvedExistingPath, remainingPath)
	if normalizeTestPath(resolvedPath) != normalizeTestPath(resolvedRoot) &&
		!strings.HasPrefix(normalizeTestPath(resolvedPath), normalizeTestPath(resolvedRoot)+string(filepath.Separator)) {
		return "", os.ErrPermission
	}
	return path, nil
}

func (m *restrictedManagerForTest) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	checkedPath, err := m.checkPath(name)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(checkedPath, flag, perm)
	if err != nil {
		return nil, err
	}
	if m.afterCheck != nil {
		if information, statErr := file.Stat(); statErr == nil && information.IsDir() {
			m.afterCheck()
		}
	}
	return file, nil
}

func (m *restrictedManagerForTest) OpenRoot(path string) (*filemanager.Root, error) {
	m.openRootCalls++
	checkedPath, err := m.checkPath(path)
	if err != nil {
		return nil, err
	}
	if m.afterCheck != nil {
		m.afterCheck()
	}
	relativePath, err := filepath.Rel(m.workdir, checkedPath)
	if err != nil {
		return nil, err
	}
	workingDirectoryRoot, err := os.OpenRoot(m.workdir)
	if err != nil {
		return nil, err
	}
	defer workingDirectoryRoot.Close()
	root, err := workingDirectoryRoot.OpenRoot(relativePath)
	if err != nil {
		return nil, err
	}
	return &filemanager.Root{Root: root}, nil
}

func (m *restrictedManagerForTest) Create(name string) (*os.File, error) {
	return m.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o666)
}

func (m *restrictedManagerForTest) CreateTemp(pattern string) (*os.File, error) {
	return os.CreateTemp(m.workdir, pattern)
}

func (m *restrictedManagerForTest) Chown(path string) error {
	return nil
}

func (m *restrictedManagerForTest) Mkdir(path string, perm os.FileMode) error {
	checkedPath, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.Mkdir(checkedPath, perm)
}

func (m *restrictedManagerForTest) MkdirAll(path string, perm os.FileMode) error {
	checkedPath, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.MkdirAll(checkedPath, perm)
}

func (m *restrictedManagerForTest) Remove(path string) error {
	checkedPath, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.Remove(checkedPath)
}

func (m *restrictedManagerForTest) RemoveAll(path string) error {
	checkedPath, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.RemoveAll(checkedPath)
}

func (m *restrictedManagerForTest) Rename(oldPath string, newPath string) error {
	checkedOldPath, err := m.checkPath(oldPath)
	if err != nil {
		return err
	}
	checkedNewPath, err := m.checkPath(newPath)
	if err != nil {
		return err
	}
	return os.Rename(checkedOldPath, checkedNewPath)
}

func newRestrictedTaildropManager(t *testing.T, workdir string, directory string) (*taildropManager, *restrictedManagerForTest) {
	t.Helper()
	proxy := &restrictedManagerForTest{workdir: workdir}
	ctx := service.ContextWith[filemanager.Manager](context.Background(), proxy)
	return newTaildropManager(ctx, logger.NOP(), "test", directory, nil), proxy
}

// symlinkCapableOrSkip proves up front that this runner can create a symbolic
// link to a directory; the swap below is only meaningful if it can.
func symlinkCapableOrSkip(t *testing.T, workdir string) {
	t.Helper()
	probe := filepath.Join(workdir, ".symlink-probe")
	symlinkOrSkip(t, filepath.Join(workdir, "probe-target"), probe)
	require.NoError(t, os.Remove(probe))
}

// TestTaildropRestrictedRootRejectsSwappedDirectory is the regression this
// change exists for. A restricted manager accepts the receive directory, then
// the directory is replaced by a link to an external root before it is opened.
// The file must not be written outside the working directory, and the root must
// have been opened by the manager rather than through a second path resolution.
func TestTaildropRestrictedRootRejectsSwappedDirectory(t *testing.T) {
	workdir := t.TempDir()
	outside := t.TempDir()
	receive := filepath.Join(workdir, "Taildrop")
	require.NoError(t, os.Mkdir(receive, 0o700))
	symlinkCapableOrSkip(t, workdir)

	var swapped bool
	manager, proxy := newRestrictedTaildropManager(t, workdir, receive)
	proxy.afterCheck = func() {
		if swapped {
			return
		}
		swapped = true
		require.NoError(t, os.Remove(receive))
		require.NoError(t, os.Symlink(outside, receive))
	}

	content := "attacker bytes"
	err := manager.putFile("sender1", "Sender", "payload.txt", strings.NewReader(content), 0, int64(len(content)), nil)

	require.True(t, swapped, "the fixture must change the directory after the policy check and before the open")
	require.Error(t, err, "a receive directory replaced by an external link after the policy check must be refused")
	require.Equal(t, 1, proxy.openRootCalls, "the receive root must be opened through the manager, not a second path resolution")
	entries, readErr := os.ReadDir(outside)
	require.NoError(t, readErr)
	require.Empty(t, entries, "nothing may be written outside the working directory")
}

// TestTaildropRestrictedManagerReadWrite keeps the ordinary restricted case
// honest: with the directory left alone, receive, list, read and delete all
// work through the manager's handle.
func TestTaildropRestrictedManagerReadWrite(t *testing.T) {
	workdir := t.TempDir()
	receive := filepath.Join(workdir, "Taildrop")
	require.NoError(t, os.Mkdir(receive, 0o700))

	manager, _ := newRestrictedTaildropManager(t, workdir, receive)
	content := "hello taildrop"
	require.NoError(t, manager.putFile("sender1", "Sender", "hello.txt", strings.NewReader(content), 0, int64(len(content)), nil))

	inbox := manager.inbox()
	require.Len(t, inbox.Files, 1)
	require.Equal(t, "hello.txt", inbox.Files[0].Name)
	require.Equal(t, int64(len(content)), inbox.Files[0].Size)

	file, size, err := manager.openFile("hello.txt")
	require.NoError(t, err)
	require.Equal(t, int64(len(content)), size)
	read, err := io.ReadAll(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.Equal(t, content, string(read))
	require.Equal(t, int32(1), manager.waitingFileCount())

	require.NoError(t, manager.deleteFile("hello.txt"))
	require.NoFileExists(t, filepath.Join(receive, "hello.txt"))
	require.Empty(t, manager.inbox().Files)
}

// TestTaildropDefaultManagerReadWrite keeps the default manager on its previous
// behaviour: the configured base path is still opened and used, without a
// working directory policy in front of it.
func TestTaildropDefaultManagerReadWrite(t *testing.T) {
	basePath := t.TempDir()
	receive := filepath.Join(basePath, "Taildrop")
	require.NoError(t, os.Mkdir(receive, 0o700))

	ctx := filemanager.WithDefault(context.Background(), basePath, basePath, os.Getuid(), os.Getgid())
	manager := newTaildropManager(ctx, logger.NOP(), "test", receive, nil)
	content := "default manager"
	require.NoError(t, manager.putFile("sender1", "Sender", "default.txt", strings.NewReader(content), 0, int64(len(content)), nil))

	file, _, err := manager.openFile("default.txt")
	require.NoError(t, err)
	read, err := io.ReadAll(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.Equal(t, content, string(read))

	onDisk, err := os.ReadFile(filepath.Join(receive, "default.txt"))
	require.NoError(t, err)
	require.Equal(t, content, string(onDisk))
}
