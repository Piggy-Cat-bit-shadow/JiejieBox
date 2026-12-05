package localpeer

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "localpeer-owner-")
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestOwnerRecordRoundTrip(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "owner.json")
	record := NewOwnerRecord(uint32(os.Getuid()), uint32(os.Getgid()))
	record.UserName = "tester"
	record.Executable = "/Applications/JiejieBox.app"

	if err := SaveOwnerRecord(path, record, false); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := LoadOwnerRecord(path, false)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.UID != record.UID || loaded.GID != record.GID {
		t.Fatalf("identity changed: got %d:%d want %d:%d", loaded.UID, loaded.GID, record.UID, record.GID)
	}
	if loaded.UserName != record.UserName || loaded.Executable != record.Executable {
		t.Fatalf("diagnostics changed: %+v", loaded)
	}
	if loaded.RecordedAt != record.RecordedAt {
		t.Fatalf("recorded_at changed: %q vs %q", loaded.RecordedAt, record.RecordedAt)
	}
	if loaded.Version != OwnerRecordVersion {
		t.Fatalf("version = %d", loaded.Version)
	}
}

func TestOwnerRecordIsOwnerVisibleOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not the boundary on Windows")
	}
	dir := tempDir(t)
	path := filepath.Join(dir, "owner.json")
	if err := SaveOwnerRecord(path, NewOwnerRecord(uint32(os.Getuid()), uint32(os.Getgid())), false); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("owner record mode = %04o, want 0600", info.Mode().Perm())
	}
	// The record is the trust anchor: a group/other-readable copy is a leak, and a
	// group/other-writable copy is a way to change who the root service trusts.
	for _, mode := range []os.FileMode{0o644, 0o664, 0o666, 0o604, 0o640} {
		if err = os.Chmod(path, mode); err != nil {
			t.Fatalf("chmod %04o: %v", mode, err)
		}
		if _, loadErr := LoadOwnerRecord(path, false); !errors.Is(loadErr, ErrInvalidOwnerRecord) {
			t.Fatalf("mode %04o was accepted: %v", mode, loadErr)
		}
	}
}

func TestOwnerRecordRefusesOverwriteWithoutReplace(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "owner.json")
	first := NewOwnerRecord(501, 20)
	if err := SaveOwnerRecord(path, first, false); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := SaveOwnerRecord(path, NewOwnerRecord(502, 20), false); !errors.Is(err, ErrInvalidOwnerRecord) {
		t.Fatalf("second save = %v, want ErrInvalidOwnerRecord", err)
	}
	loaded, err := LoadOwnerRecord(path, false)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.UID != 501 {
		t.Fatalf("record was overwritten: uid %d", loaded.UID)
	}
	// An explicit replace is the upgrade/repair path and must work.
	if err = SaveOwnerRecord(path, NewOwnerRecord(502, 20), true); err != nil {
		t.Fatalf("replace: %v", err)
	}
	loaded, err = LoadOwnerRecord(path, false)
	if err != nil {
		t.Fatalf("load after replace: %v", err)
	}
	if loaded.UID != 502 {
		t.Fatalf("replace kept uid %d", loaded.UID)
	}
}

func TestOwnerRecordMissingIsNotAnInvalidRecord(t *testing.T) {
	dir := tempDir(t)
	if _, err := LoadOwnerRecord(filepath.Join(dir, "absent.json"), false); !errors.Is(err, ErrNoOwnerRecord) {
		t.Fatalf("missing record = %v, want ErrNoOwnerRecord", err)
	}
}

func TestOwnerRecordSymlinkIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs a privilege on Windows CI")
	}
	dir := tempDir(t)
	target := filepath.Join(dir, "real.json")
	if err := SaveOwnerRecord(target, NewOwnerRecord(uint32(os.Getuid()), uint32(os.Getgid())), false); err != nil {
		t.Fatalf("save: %v", err)
	}
	link := filepath.Join(dir, "owner.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := LoadOwnerRecord(link, false); !errors.Is(err, ErrInvalidOwnerRecord) {
		t.Fatalf("symlink record = %v, want ErrInvalidOwnerRecord", err)
	}
}

// A root service must not trust a record that a non-root process could have
// written. The check is on the file's owner, so it is testable without root: this
// process owns the file it just wrote, and that is exactly what must fail.
func TestOwnerRecordRefusedWhenRootExpectedButFileIsNotRootOwned(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a non-root POSIX process")
	}
	dir := tempDir(t)
	path := filepath.Join(dir, "owner.json")
	if err := SaveOwnerRecord(path, NewOwnerRecord(uint32(os.Getuid()), uint32(os.Getgid())), false); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := LoadOwnerRecord(path, true); !errors.Is(err, ErrInvalidOwnerRecord) {
		t.Fatalf("root expectation accepted a user-owned record: %v", err)
	}
}

func TestOwnerRecordRejectsUnknownVersion(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "owner.json")
	record := NewOwnerRecord(501, 20)
	record.Version = 99
	if err := SaveOwnerRecord(path, record, false); !errors.Is(err, ErrInvalidOwnerRecord) {
		t.Fatalf("save unknown version = %v", err)
	}
}
