package powerreport

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

// maxQuarantinedDrafts bounds the evidence kept when archives fail. Six directories is enough to
// diagnose a repeated failure; beyond that the oldest are removed, so a device stuck in a failing
// archive loop cannot grow the working directory without bound.
const maxQuarantinedDrafts = 6

// IsQuarantinedDraftName reports whether name is a draft directory that recovery
// deliberately moved out of power_draft. Incomplete drafts stay quarantined because they have
// no completion proof; unarchived complete drafts stay enough evidence to export even when the
// canonical archive rename failed. Consumers that list or delete reports must use the same
// spelling rather than guess from a directory having been seen in power_reports.
func IsQuarantinedDraftName(name string) bool {
	return strings.HasPrefix(name, "power_draft.incomplete-") ||
		strings.HasPrefix(name, "power_draft.unarchived-")
}

func DiscardDraft(basePath string) {
	os.RemoveAll(filepath.Join(basePath, DraftDirectoryName))
}

// RecoverStaleDraft is the exported form of the startup recovery. The client's own startup cleanup
// calls it instead of deleting the draft: a draft is the only copy of a session that failed to
// archive, and deleting it at the next process start destroys exactly the evidence that failure
// exists.
func RecoverStaleDraft(basePath string) error {
	return recoverStaleDraft(basePath)
}

// completionMarkerFileName is written only after the final flush and the final metadata document
// both succeeded. Its presence is what makes a draft safe to archive: a draft without it may be
// missing its tail, and must be quarantined rather than published as a report.
const completionMarkerFileName = "report.complete"

// writeCompletionMarker publishes the marker atomically: it writes a temporary file and renames it
// into place. A partially written marker is worse than none, because its presence is the whole
// completeness proof the recovery trusts.
func (r *Recorder) writeCompletionMarker() error {
	path := filepath.Join(r.draftPath, completionMarkerFileName)
	temporaryPath := path + ".tmp"
	err := os.WriteFile(temporaryPath, []byte(time.Now().UTC().Format(time.RFC3339)), 0o666)
	if err != nil {
		return err
	}
	if err = os.Rename(temporaryPath, path); err != nil {
		os.Remove(temporaryPath)
		return err
	}
	return nil
}

// recoverStaleDraft makes a previous session's draft safe before a new recording starts.
//
// A draft is left behind only when an archive failed or the process died mid-recording, so it is
// the only copy of that session's data. Deleting it (the old DiscardDraft call at Start) would
// destroy evidence the previous Close deliberately preserved. The recovery therefore:
//
//   - archives a draft WITH the completion marker (it was complete, only the rename failed);
//   - quarantines a draft WITHOUT it under a unique name, because the missing marker is the
//     recorder's own statement that the tail may be absent;
//   - fails Start rather than overwriting a draft it can do neither with.
func recoverStaleDraft(basePath string) error {
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	_, err := os.Stat(draftPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return E.Cause(err, "power report: stat previous draft")
	}
	complete := false
	if _, markerErr := os.Stat(filepath.Join(draftPath, completionMarkerFileName)); markerErr == nil {
		complete = true
	}
	if complete {
		if err = finalizeDraft(draftPath); err == nil {
			return nil
		}
	}
	quarantinePath := uniqueQuarantinePath(basePath, complete)
	if renameErr := os.Rename(draftPath, quarantinePath); renameErr != nil {
		return E.New("power report: previous draft could not be archived (", err, ") or quarantined (", renameErr, ")")
	}
	// The draft that was just moved is the one piece of evidence this call produced. Pruning must
	// never remove it, even when its directory mtime is older than the six kept ones: a quarantine
	// is a rename, and a rename does not guarantee a new mtime.
	pruneQuarantinedDrafts(basePath, quarantinePath)
	return nil
}

// pruneQuarantinedDrafts keeps the newest maxQuarantinedDrafts quarantined drafts, and always keeps
// protectPath. It is best effort: failing to prune must never fail a start or lose the draft that
// was just moved.
func pruneQuarantinedDrafts(basePath string, protectPath string) {
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return
	}
	type quarantinedDraft struct {
		path    string
		modTime time.Time
	}
	drafts := make([]quarantinedDraft, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !IsQuarantinedDraftName(name) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		drafts = append(drafts, quarantinedDraft{path: filepath.Join(basePath, name), modTime: info.ModTime()})
	}
	if len(drafts) <= maxQuarantinedDrafts {
		return
	}
	// Newest first. The protected draft is inserted into the kept set even when it is the oldest,
	// which evicts the oldest kept one instead of the evidence this call just created.
	sort.Slice(drafts, func(left, right int) bool {
		return drafts[left].modTime.After(drafts[right].modTime)
	})
	kept := make([]quarantinedDraft, 0, maxQuarantinedDrafts)
	for _, draft := range drafts {
		if len(kept) < maxQuarantinedDrafts {
			kept = append(kept, draft)
			continue
		}
		if draft.path == protectPath {
			os.RemoveAll(kept[len(kept)-1].path)
			kept[len(kept)-1] = draft
			continue
		}
		os.RemoveAll(draft.path)
	}
}

// uniqueQuarantinePath finds a free name without relying on a second-resolution timestamp: two
// recoveries inside the same second must not collide.
func uniqueQuarantinePath(basePath string, complete bool) string {
	prefix := "power_draft.incomplete-"
	if complete {
		prefix = "power_draft.unarchived-"
	}
	stamp := time.Now().UTC().Format("20060102T150405")
	candidate := filepath.Join(basePath, prefix+stamp)
	for index := 1; ; index++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
		candidate = filepath.Join(basePath, prefix+stamp+"-"+strconv.Itoa(index))
	}
}

// finalizeDraft renames the draft into the reports directory.
//
// # Why a failure keeps the draft
//
// The draft is the only copy of the recording. The previous version deleted it when the rename
// failed, which turned a transient filesystem problem into a lost report while the caller still
// received success. A failed archive now returns the error and leaves the draft where it is, so the
// next start can discard it explicitly and an operator can recover it.
func finalizeDraft(draftPath string) error {
	_, err := finalizeDraftPath(draftPath)
	return err
}

// finalizeDraftPath is finalizeDraft returning the destination it chose. The recorder records
// that path so a budget seal can hand the exact just-sealed archive (not "newest by mtime") to
// the optional post-seal retention callback.
func finalizeDraftPath(draftPath string) (string, error) {
	reportsPath := filepath.Join(filepath.Dir(draftPath), ReportsDirectoryName)
	info, err := os.Stat(draftPath)
	if err != nil {
		return "", E.Cause(err, "power report: stat draft")
	}
	if !info.IsDir() {
		return "", E.New("power report: draft is not a directory")
	}
	entries, err := os.ReadDir(draftPath)
	if err != nil {
		return "", E.Cause(err, "power report: read draft")
	}
	if len(entries) == 0 {
		return "", E.New("power report: draft is empty")
	}
	err = os.MkdirAll(reportsPath, 0o777)
	if err != nil {
		return "", E.Cause(err, "power report: create reports directory")
	}
	destName := info.ModTime().UTC().Format("2006-01-02T15-04-05")
	destPath := filepath.Join(reportsPath, destName)
	for i := 1; ; i++ {
		_, err = os.Stat(destPath)
		if os.IsNotExist(err) {
			break
		}
		if i > 1000 {
			return "", E.New("power report: no free archive name for ", destName)
		}
		destPath = filepath.Join(reportsPath, destName+"-"+strconv.Itoa(i))
	}
	err = os.Rename(draftPath, destPath)
	if err != nil {
		return "", E.Cause(err, "power report: archive draft")
	}
	return destPath, nil
}
