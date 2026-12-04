package configtx

// C2 — references are persisted with the configuration that used them.
//
// The active document says WHAT to run; a versioned dependency says WHICH bytes it ran. A
// recovery that only restores the document can pick a newer artifact than the document used.
// These references are written by the same Commit that promotes the document, in a sidecar file
// keyed by the document revision, so a later recovery asks for the exact versions instead of the
// newest ones.
//
// The sidecar is not the active document and never replaces it. If writing it fails, the
// configuration still runs and the commit reports a warning: exact recovery of the dependencies is
// degraded, which is a smaller and more honest failure than refusing a working configuration.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	E "github.com/sagernet/sing/common/exceptions"
)

const (
	referencesName = "references.json"
	// referencesKept bounds the sidecar: recovery only needs the active revision, and a small
	// number of previous ones keeps a manual inspection useful without growing forever.
	referencesKept = 16
)

// References returns the exact artifact versions recorded for one document revision.
//
// The combined record is authoritative for the combinations it names. A successful commit that
// carried no references writes no sidecar entry (see writeReferencesLocked), so the entry a
// previous same-revision commit left behind is still on disk. Without this lookup, every sidecar
// reader - the daemon's restart seeding included - would see those superseded versions while
// Recover, which reads the record, reports none. Revisions the record does not name (older
// combinations, and stores written before the record existed) keep the legacy sidecar lookup.
func (s *Store) References(revision string) (map[string]string, error) {
	if revision == "" {
		return nil, nil
	}
	if record, err := s.readCommitRecord(); err == nil && record != nil {
		if record.Current.Revision == revision {
			return copyReferenceMap(record.Current.References), nil
		}
		if record.LastGood != nil && record.LastGood.Revision == revision {
			return copyReferenceMap(record.LastGood.References), nil
		}
	}
	// No usable record, or a revision only the sidecar knows. A record that cannot be decoded is
	// not authoritative: the legacy files are the fallback, exactly as in Recover.
	return s.sidecarReferences(revision)
}

// sidecarReferences is the legacy on-disk lookup: what references.json holds for one revision,
// whatever supersedes it. Recovery uses it where the disk, not the record, is being inspected.
func (s *Store) sidecarReferences(revision string) (map[string]string, error) {
	if revision == "" {
		return nil, nil
	}
	encoded, err := os.ReadFile(s.path(referencesName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, E.Cause(ErrUnavailable, "read references")
	}
	var stored map[string]map[string]string
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, E.Cause(ErrUnavailable, "decode references")
	}
	return copyReferenceMap(stored[revision]), nil
}

// removeReferencesLocked drops one revision's sidecar entry after a failed commit, so a
// configuration that never reached the disk does not leave references behind. The caller holds
// s.access.
func (s *Store) removeReferencesLocked(revision string) error {
	encoded, err := os.ReadFile(s.path(referencesName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var stored map[string]map[string]string
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return err
	}
	if _, loaded := stored[revision]; !loaded {
		return nil
	}
	delete(stored, revision)
	updated, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return s.writeFile(filepath.Join(s.dir, referencesName), updated)
}

// hasReferences reports whether a commit carries any usable reference. An empty map - and one whose
// entries are all blank - is a commit with no references: it writes no sidecar entry and must not
// erase the one a previous combination left for the same revision.
func hasReferences(references map[string]string) bool {
	for key, id := range references {
		if key != "" && id != "" {
			return true
		}
	}
	return false
}

// writeReferencesLocked merges one revision's references into the sidecar and reports whether it
// wrote anything. The caller holds s.access (Commit does).
//
// A commit that carries no references writes NOTHING. The entry keyed by the same revision may
// describe the previous combination (a same-document update reuses the revision), and it must stay
// valid until the commit record - the commit point - supersedes it: erasing it here would destroy
// the old exact versions on a commit that later fails or is interrupted. The ambiguity is resolved
// on the reading side instead: References lets the record win for the revision it names.
func (s *Store) writeReferencesLocked(revision string, references map[string]string) (bool, error) {
	copied := copyReferenceMap(references)
	if revision == "" || len(copied) == 0 {
		return false, nil
	}
	stored := make(map[string]map[string]string)
	if encoded, err := os.ReadFile(s.path(referencesName)); err == nil {
		_ = json.Unmarshal(encoded, &stored)
	}
	stored[revision] = copied
	if len(stored) > referencesKept {
		revisions := make([]string, 0, len(stored))
		for key := range stored {
			if key != revision {
				revisions = append(revisions, key)
			}
		}
		sort.Strings(revisions)
		for _, old := range revisions[:len(revisions)-(referencesKept-1)] {
			delete(stored, old)
		}
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return false, err
	}
	if err := s.writeFile(filepath.Join(s.dir, referencesName), encoded); err != nil {
		return false, err
	}
	return true, nil
}
