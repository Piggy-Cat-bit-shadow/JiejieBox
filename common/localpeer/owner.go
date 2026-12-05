// Package localpeer authenticates a local UNIX-domain socket by the identity of
// the process on the other end of it, instead of by a code-signing certificate.
//
// # Why this exists
//
// The macOS privileged helper on this product line originally trusted its peer
// through `anchor apple generic and certificate leaf[subject.OU] = "..."` (an
// Apple-issued certificate chain). The certificate-free distribution has no such
// chain, so that requirement is unsatisfiable and every XPC connection is
// rejected. Deleting the check would trade a hard failure for no boundary at
// all; this package is the boundary that replaces it.
//
// # The three facts that must agree
//
// A connection is authorized only when all of these are the same identity:
//
//  1. the owner record on disk - written ONCE by the administrator at install
//     time, root-owned, mode 0600, never writable by the user it names;
//  2. the socket file's owner, which is set to that identity at bind time so the
//     kernel's own permission check admits that one user (and root) and nobody
//     else;
//  3. the peer credentials the kernel reports for the accepted connection
//     (`getpeereid`/`LOCAL_PEERCRED` uid and gid, `LOCAL_PEERPID` pid), which a
//     process cannot forge for a connection it did not open.
//
// Fact 2 alone would be a reasonable boundary; fact 3 alone would let any user
// who can reach the path try; the record alone says nothing about who is
// calling. The product requires all three, and each is asserted by its own test.
//
// # What this does NOT claim
//
// The peer's code signature (cdhash / designated requirement) is not checked
// here. In a certificate-free build there is no stable signing identity to pin
// at build time, and the pinned-cdhash form has to be refreshed on every build.
// The uid boundary is what this package establishes; a cdhash pin would be
// layered on top of it, not a replacement for it. This limitation is recorded in
// the decision document so it is not mistaken for certificate-grade isolation.
package localpeer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// OwnerRecord is the administrator's one-time statement of which login user may
// drive the privileged service. It is deliberately tiny: it is a trust anchor,
// not configuration, so every field is evidence about how it was made rather
// than an instruction the service executes.
type OwnerRecord struct {
	// UID and GID are the identity authorized to connect.
	UID uint32 `json:"uid"`
	GID uint32 `json:"gid"`
	// UserName is diagnostic only. Nothing is authorized by matching it.
	UserName string `json:"user_name,omitempty"`
	// Executable is the GUI executable the administrator installed the service
	// for, diagnostic only, for support logs.
	Executable string `json:"executable,omitempty"`
	// RecordedAt is when the administrator wrote the record (RFC 3339).
	RecordedAt string `json:"recorded_at,omitempty"`
	// Version identifies the record schema, so a future change can refuse an old
	// file instead of silently reinterpreting it.
	Version int `json:"version"`
}

// OwnerRecordVersion is the only schema this package writes or accepts.
const OwnerRecordVersion = 1

// maxOwnerRecordSize bounds a trust-anchor file. A record larger than this is
// not one this package wrote.
const maxOwnerRecordSize = 4 << 10

var (
	// ErrNoOwnerRecord means the administrator has not installed the service.
	ErrNoOwnerRecord = errors.New("localpeer: no owner record")
	// ErrInvalidOwnerRecord means the record exists but is not one this package
	// can trust (wrong mode, wrong type, symlink, malformed, wrong version).
	ErrInvalidOwnerRecord = errors.New("localpeer: invalid owner record")
	// ErrUnauthorizedPeer means the kernel-reported peer identity does not match
	// the owner record.
	ErrUnauthorizedPeer = errors.New("localpeer: unauthorized peer")
)

// NewOwnerRecord returns a record for uid/gid with the current time.
func NewOwnerRecord(uid, gid uint32) OwnerRecord {
	return OwnerRecord{
		UID:        uid,
		GID:        gid,
		RecordedAt: time.Now().UTC().Format(time.RFC3339),
		Version:    OwnerRecordVersion,
	}
}

// SaveOwnerRecord writes record to path atomically, root-visible only.
//
// # Mode 0600, and no group/other bits ever
//
// The record names the one user allowed to drive a root service. If any other
// user can modify it, they can name themselves. The write goes to a temporary
// file in the same directory, is fsynced, chmodded 0600, and renamed over the
// target, so a crash cannot leave a half-written trust anchor and a reader can
// never observe a partially written one.
//
// # Why it fails when the file exists
//
// "Written once by the administrator" is the security property, not an
// implementation detail: a second write is either an upgrade (which must go
// through the same explicit administrator action and is therefore a new
// install) or an attempt to change the owner. Both must be visible, so the
// default is to refuse and let the caller pass replace explicitly.
func SaveOwnerRecord(path string, record OwnerRecord, replace bool) error {
	if record.Version == 0 {
		record.Version = OwnerRecordVersion
	}
	if record.Version != OwnerRecordVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidOwnerRecord, record.Version)
	}
	if record.RecordedAt == "" {
		record.RecordedAt = time.Now().UTC().Format(time.RFC3339)
	}
	body, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')

	dir := filepath.Dir(path)
	if info, statErr := os.Lstat(dir); statErr != nil {
		return fmt.Errorf("localpeer: owner record directory: %w", statErr)
	} else if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrInvalidOwnerRecord, dir)
	}

	if !replace {
		if _, statErr := os.Lstat(path); statErr == nil {
			return fmt.Errorf("%w: %s already exists", ErrInvalidOwnerRecord, path)
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("localpeer: stat owner record: %w", statErr)
		}
	}

	temporary, err := os.CreateTemp(dir, ".owner-*.tmp")
	if err != nil {
		return fmt.Errorf("localpeer: create owner record: %w", err)
	}
	temporaryPath := temporary.Name()
	cleanup := func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}
	if err = temporary.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("localpeer: chmod owner record: %w", err)
	}
	if _, err = temporary.Write(body); err != nil {
		cleanup()
		return fmt.Errorf("localpeer: write owner record: %w", err)
	}
	if err = temporary.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("localpeer: sync owner record: %w", err)
	}
	if err = temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)
		return fmt.Errorf("localpeer: close owner record: %w", err)
	}
	if err = os.Rename(temporaryPath, path); err != nil {
		_ = os.Remove(temporaryPath)
		return fmt.Errorf("localpeer: install owner record: %w", err)
	}
	return nil
}

// LoadOwnerRecord reads and validates the trust anchor at path.
//
// expectRoot is true when the caller runs as root: a root service must refuse a
// record that a non-root process could have written, so the file's on-disk owner
// must be root and no group/other bit may be set. A test or an unprivileged
// prototype passes false and only the "nobody else may write it" half is
// enforced, which is the half that still matters there.
func LoadOwnerRecord(path string, expectRoot bool) (OwnerRecord, error) {
	var record OwnerRecord
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return record, ErrNoOwnerRecord
		}
		return record, fmt.Errorf("localpeer: stat owner record: %w", err)
	}
	if !info.Mode().IsRegular() {
		return record, fmt.Errorf("%w: %s is not a regular file", ErrInvalidOwnerRecord, path)
	}
	if !recordPermissionsSafe(info.Mode()) {
		return record, fmt.Errorf("%w: %s has mode %04o; group/other must be clear", ErrInvalidOwnerRecord, path, info.Mode().Perm())
	}
	if info.Size() > maxOwnerRecordSize {
		return record, fmt.Errorf("%w: %s is %d bytes", ErrInvalidOwnerRecord, path, info.Size())
	}
	if ownerID, ok := fileOwner(info); ok && expectRoot && ownerID != 0 {
		return record, fmt.Errorf("%w: %s is owned by uid %d, not root", ErrInvalidOwnerRecord, path, ownerID)
	}

	file, err := os.Open(path)
	if err != nil {
		return record, fmt.Errorf("localpeer: open owner record: %w", err)
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxOwnerRecordSize+1))
	if err != nil {
		return record, fmt.Errorf("localpeer: read owner record: %w", err)
	}
	if len(body) > maxOwnerRecordSize {
		return record, fmt.Errorf("%w: %s is too large", ErrInvalidOwnerRecord, path)
	}
	if err = json.Unmarshal(body, &record); err != nil {
		return record, fmt.Errorf("%w: %v", ErrInvalidOwnerRecord, err)
	}
	if record.Version != OwnerRecordVersion {
		return record, fmt.Errorf("%w: unsupported version %d", ErrInvalidOwnerRecord, record.Version)
	}
	return record, nil
}
