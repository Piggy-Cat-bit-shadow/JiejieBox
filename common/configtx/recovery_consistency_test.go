package configtx

// C1 — startup recovery must keep the commit-candidate marker until the rollback it describes
// has actually happened.
//
// The marker is the only evidence that a legacy active document may have been replaced by a
// combination that never reached its commit point. Deleting it after a FAILED rollback turns the
// uncommitted active document into what looks like a normal one, so the next Recover promotes it.
// These tests inject the two recovery failures the store can hit (restoring last-good, and
// removing the active document on a first commit), then retry with a fresh Store.
//
// The two commit cases pin the other half of the same boundary: rolling a failed commit back must
// restore the previous combination's exact references even when the revision is unchanged, and a
// successful commit without references must supersede an older authoritative record instead of
// being reverted by it on the next start.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	injectedRecoveryWrite  = "injected: the recovery rollback write failed"
	injectedRecoveryRemove = "injected: the recovery removal failed"
)

// writeReferenceEntries writes the reference sidecar directly, so a test can build an
// old-store state (no commit record) with an exact reference set for each document.
func writeReferenceEntries(t *testing.T, directory string, entries map[string]map[string]string) {
	t.Helper()
	encoded, err := json.Marshal(entries)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, referencesName), encoded, 0o600))
}

// writeCandidateMarker writes the commit-candidate marker of an interrupted legacy commit.
func writeCandidateMarker(t *testing.T, directory string, revision string) {
	t.Helper()
	encoded, err := json.Marshal(commitCandidate{Revision: revision})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, commitCandidateName), encoded, 0o600))
}

// legacyInterruptedUpdate is the disk state of a legacy store whose next commit was killed after
// it replaced the active document: old last-good, new active and the matching candidate marker.
func legacyInterruptedUpdate(t *testing.T) (directory string, previous, candidate []byte, previousReferences, candidateReferences map[string]string) {
	t.Helper()
	directory = t.TempDir()
	previous = []byte(`{"config":"previous"}`)
	candidate = []byte(`{"config":"candidate"}`)
	previousReferences = map[string]string{"gate": "digest-previous"}
	candidateReferences = map[string]string{"gate": "digest-candidate"}
	require.NoError(t, os.WriteFile(filepath.Join(directory, lastGoodName), previous, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(directory, activeName), candidate, 0o600))
	writeReferenceEntries(t, directory, map[string]map[string]string{
		digestOf(previous)[:16]:  previousReferences,
		digestOf(candidate)[:16]: candidateReferences,
	})
	writeCandidateMarker(t, directory, digestOf(candidate)[:16])
	return
}

func TestFailedRecoveryKeepsTheCandidateMarker(t *testing.T) {
	t.Run("rollback write fails", func(t *testing.T) {
		directory, previous, candidate, previousReferences, _ := legacyInterruptedUpdate(t)
		failing, err := Open(directory, Options{
			Validator: jsonValidator,
			WriteFile: func(path string, content []byte) error {
				if filepath.Base(path) == activeName+tempSuffix {
					return errors.New(injectedRecoveryWrite)
				}
				return os.WriteFile(path, content, 0o600)
			},
		})
		require.NoError(t, err)
		recovery, err := failing.Recover()
		require.NoError(t, err)
		require.False(t, recovery.RolledBack, "the rollback did not happen")
		require.Empty(t, recovery.Active, "a document that could not be rolled back is not started")
		require.Contains(t, recovery.Warning, injectedRecoveryWrite)

		// RED before the fix: the marker was removed even though the rollback failed, so the
		// next start had no evidence that the active document was an uncommitted candidate.
		_, statErr := os.Stat(filepath.Join(directory, commitCandidateName))
		require.NoError(t, statErr, "the candidate marker survives a failed rollback")
		active, err := os.ReadFile(filepath.Join(directory, activeName))
		require.NoError(t, err)
		require.Equal(t, candidate, active, "the failed rollback leaves the disk as it found it")
		lastGood, err := os.ReadFile(filepath.Join(directory, lastGoodName))
		require.NoError(t, err)
		require.Equal(t, previous, lastGood, "the fallback document is untouched")
		stored, err := failing.References(digestOf(previous)[:16])
		require.NoError(t, err)
		require.Equal(t, previousReferences, stored)
	})

	t.Run("first commit active removal fails", func(t *testing.T) {
		directory := t.TempDir()
		candidate := []byte(`{"config":"first"}`)
		candidateReferences := map[string]string{"gate": "digest-candidate"}
		require.NoError(t, os.WriteFile(filepath.Join(directory, activeName), candidate, 0o600))
		writeReferenceEntries(t, directory, map[string]map[string]string{
			digestOf(candidate)[:16]: candidateReferences,
		})
		writeCandidateMarker(t, directory, digestOf(candidate)[:16])

		failing, err := Open(directory, Options{
			Validator: jsonValidator,
			RemoveFile: func(path string) error {
				if filepath.Base(path) == activeName {
					return errors.New(injectedRecoveryRemove)
				}
				return os.Remove(path)
			},
		})
		require.NoError(t, err)
		recovery, err := failing.Recover()
		require.NoError(t, err)
		require.False(t, recovery.ActiveCleared, "the active document was not cleared")
		require.Empty(t, recovery.Active)
		require.Contains(t, recovery.Warning, injectedRecoveryRemove)

		// RED before the fix: the marker was removed although there is no last-good document
		// and the uncommitted first document is still on disk.
		_, statErr := os.Stat(filepath.Join(directory, commitCandidateName))
		require.NoError(t, statErr, "the candidate marker survives a failed removal")
		active, err := os.ReadFile(filepath.Join(directory, activeName))
		require.NoError(t, err)
		require.Equal(t, candidate, active)
	})
}

func TestFailedRecoveryIsRetriedInsteadOfPromotingTheCandidate(t *testing.T) {
	t.Run("rollback write fails", func(t *testing.T) {
		directory, previous, candidate, previousReferences, _ := legacyInterruptedUpdate(t)
		failing, err := Open(directory, Options{
			Validator: jsonValidator,
			WriteFile: func(path string, content []byte) error {
				if filepath.Base(path) == activeName+tempSuffix {
					return errors.New(injectedRecoveryWrite)
				}
				return os.WriteFile(path, content, 0o600)
			},
		})
		require.NoError(t, err)
		_, err = failing.Recover()
		require.NoError(t, err)

		// The fault is gone, but the next start must still see an unfinished combination and
		// finish the rollback rather than accept the candidate as the active document.
		reopened, err := Open(directory, Options{Validator: jsonValidator})
		require.NoError(t, err)
		recovery, err := reopened.Recover()
		require.NoError(t, err)
		require.True(t, recovery.RolledBack)
		require.Equal(t, previous, recovery.Active, "the previous document is restored, not the candidate")
		require.Equal(t, previousReferences, recovery.References)
		active, err := reopened.Active()
		require.NoError(t, err)
		require.Equal(t, previous, active)
		_, statErr := os.Stat(filepath.Join(directory, commitCandidateName))
		require.True(t, os.IsNotExist(statErr), "a successful retry consumes the marker")
		stored, err := reopened.References(digestOf(candidate)[:16])
		require.NoError(t, err)
		require.Empty(t, stored, "the candidate's references are removed with its marker")
	})

	t.Run("first commit active removal fails", func(t *testing.T) {
		directory := t.TempDir()
		candidate := []byte(`{"config":"first"}`)
		require.NoError(t, os.WriteFile(filepath.Join(directory, activeName), candidate, 0o600))
		writeCandidateMarker(t, directory, digestOf(candidate)[:16])

		failing, err := Open(directory, Options{
			Validator: jsonValidator,
			RemoveFile: func(path string) error {
				if filepath.Base(path) == activeName {
					return errors.New(injectedRecoveryRemove)
				}
				return os.Remove(path)
			},
		})
		require.NoError(t, err)
		_, err = failing.Recover()
		require.NoError(t, err)

		reopened, err := Open(directory, Options{Validator: jsonValidator})
		require.NoError(t, err)
		recovery, err := reopened.Recover()
		require.NoError(t, err)
		require.True(t, recovery.ActiveCleared)
		require.Empty(t, recovery.Active, "an uncommitted first document must never become active")
		_, statErr := os.Stat(filepath.Join(directory, activeName))
		require.True(t, os.IsNotExist(statErr))
	})
}

func TestFailedSameRevisionCommitRestoresThePreviousReferences(t *testing.T) {
	directory := t.TempDir()
	store, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	document := []byte(`{"config":"same"}`)
	staged, err := store.Stage(document)
	require.NoError(t, err)
	oldReferences := map[string]string{"gate": "digest-old"}
	_, err = store.CommitWithReferences(staged, oldReferences)
	require.NoError(t, err)

	// Force the commit point to fail: a directory sits where the record must be renamed onto.
	require.NoError(t, os.Remove(filepath.Join(directory, commitName)))
	require.NoError(t, os.Mkdir(filepath.Join(directory, commitName), 0o755))

	// The same document text, so the candidate revision equals the committed revision: the new
	// references overwrite the old entry before the commit point is reached.
	stagedAgain, err := store.Stage(document)
	require.NoError(t, err)
	require.Equal(t, staged.Revision, stagedAgain.Revision)
	result, err := store.CommitWithReferences(stagedAgain, map[string]string{"gate": "digest-new"})
	require.NoError(t, err)
	require.False(t, result.Persisted)
	require.Contains(t, result.Warning, "commit record was not published")

	active, err := store.Active()
	require.NoError(t, err)
	require.Equal(t, document, active)
	// RED before the fix: the rollback deleted the revision's sidecar entry, losing the old
	// combination's exact references too.
	stored, err := store.References(stagedAgain.Revision)
	require.NoError(t, err)
	require.Equal(t, oldReferences, stored,
		"a failed commit that reused the revision must restore the previous references")

	// Restart consistency: with the obstacle gone there is no record, so recovery reads the
	// legacy files and must find the old references with the old document.
	require.NoError(t, os.Remove(filepath.Join(directory, commitName)))
	reopened, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	recovery, err := reopened.Recover()
	require.NoError(t, err)
	require.Equal(t, document, recovery.Active)
	require.Equal(t, oldReferences, recovery.References)
}

func TestSameRevisionCandidateRecoveryDoesNotReportTheRejectedReferences(t *testing.T) {
	directory := t.TempDir()
	document := []byte(`{"config":"same"}`)
	revision := digestOf(document)[:16]
	rejectedReferences := map[string]string{"gate": "digest-candidate"}
	// The crashed commit reused the previous document's revision, so its reference entry
	// replaced the previous combination's before the marker was written; the previous exact
	// versions are no longer on disk.
	require.NoError(t, os.WriteFile(filepath.Join(directory, lastGoodName), document, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(directory, activeName), document, 0o600))
	writeReferenceEntries(t, directory, map[string]map[string]string{revision: rejectedReferences})
	writeCandidateMarker(t, directory, revision)

	store, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	recovery, err := store.Recover()
	require.NoError(t, err)
	require.True(t, recovery.RolledBack)
	require.Equal(t, document, recovery.Active)
	require.Empty(t, recovery.References,
		"the rejected candidate's references must not be reported as the recovered document's")
	stored, err := store.References(revision)
	require.NoError(t, err)
	require.Empty(t, stored, "the rejected combination's references are removed with its marker")
}

// TestAnEmptyReferenceCommitSupersedesTheSidecarEntryForTheSameRevision is C1a, store side. A
// successful commit of the SAME document with no references must be what the sidecar readers see:
// the combined record names that revision with no references, while the legacy sidecar still holds
// the entry the previous combination wrote. Before the fix every reader of the sidecar returned the
// old versions even though Recover (the record) said none.
func TestAnEmptyReferenceCommitSupersedesTheSidecarEntryForTheSameRevision(t *testing.T) {
	directory := t.TempDir()
	store, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	document := []byte(`{"config":"same"}`)
	oldReferences := map[string]string{"gate": "digest-old"}

	stagedFirst, err := store.Stage(document)
	require.NoError(t, err)
	_, err = store.CommitWithReferences(stagedFirst, oldReferences)
	require.NoError(t, err)

	// The same document text carries no references the second time (every artifact was released).
	stagedSecond, err := store.Stage(document)
	require.NoError(t, err)
	require.Equal(t, stagedFirst.Revision, stagedSecond.Revision,
		"the same document text reuses the revision, which is what makes the stale entry visible")
	result, err := store.CommitWithReferences(stagedSecond, nil)
	require.NoError(t, err)
	require.True(t, result.Persisted)

	// RED before the fix: the sidecar still named the old versions for this revision.
	stored, err := store.References(stagedSecond.Revision)
	require.NoError(t, err)
	require.Empty(t, stored,
		"the authoritative record names no references, so the sidecar lookup must not either")

	// A restart must agree: the same lookup is what the daemon's recovery seeding performs.
	reopened, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	recovery, err := reopened.Recover()
	require.NoError(t, err)
	require.True(t, recovery.Combined)
	require.Equal(t, document, recovery.Active)
	require.Empty(t, recovery.References)
	stored, err = reopened.References(stagedSecond.Revision)
	require.NoError(t, err)
	require.Empty(t, stored, "a fresh handle must report the same empty reference set")
}

// TestAnInterruptedEmptyReferenceCommitKeepsThePreviousReferences is C1a, recovery side. The
// authoritative record is damaged, and the next commit - the same document with NO references - is
// interrupted after its candidate marker was written but before the record was published. That
// commit never wrote the sidecar entry, so the entry still describes the previous, still valid
// combination; recovery must not delete it while rolling the uncommitted candidate back.
func TestAnInterruptedEmptyReferenceCommitKeepsThePreviousReferences(t *testing.T) {
	directory := t.TempDir()
	document := []byte(`{"config":"same"}`)
	revision := digestOf(document)[:16]
	oldReferences := map[string]string{"gate": "digest-old"}

	store, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	staged, err := store.Stage(document)
	require.NoError(t, err)
	_, err = store.CommitWithReferences(staged, oldReferences)
	require.NoError(t, err)

	// The record is no longer readable: recovery has to fall back to the legacy files.
	require.NoError(t, os.WriteFile(filepath.Join(directory, commitName), []byte("{not json"), 0o644))

	// Same document, no references, killed between the candidate marker and the commit point.
	stageAndCrash(t, directory, document, nil)

	recovery := recoverFresh(t, directory)
	require.True(t, recovery.RolledBack)
	require.Equal(t, document, recovery.Active, "the previous complete combination is what starts")
	// RED before the fix: the rollback removed the revision's sidecar entry although this commit
	// never covered it, losing the previous combination's exact versions.
	require.Equal(t, oldReferences, recovery.References,
		"the previous combination's references are still valid and must be reported")

	reopened, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	stored, err := reopened.References(revision)
	require.NoError(t, err)
	require.Equal(t, oldReferences, stored,
		"an interrupted empty-reference commit must not delete the old sidecar entry")
}

func TestCommitWithoutReferencesSupersedesTheOldRecord(t *testing.T) {
	directory := t.TempDir()
	store, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	first := []byte(`{"config":"first"}`)
	stagedFirst, err := store.Stage(first)
	require.NoError(t, err)
	firstReferences := map[string]string{"gate": "digest-first"}
	_, err = store.CommitWithReferences(stagedFirst, firstReferences)
	require.NoError(t, err)

	// A successful commit with no references (the daemon calls CommitWithReferences with a nil
	// snapshot when nothing is referenced) must move the authoritative record too.
	second := []byte(`{"config":"second"}`)
	stagedSecond, err := store.Stage(second)
	require.NoError(t, err)
	result, err := store.Commit(stagedSecond)
	require.NoError(t, err)
	require.True(t, result.Persisted)
	active, err := store.Active()
	require.NoError(t, err)
	require.Equal(t, second, active, "forward: the committed document is what is active")

	reopened, err := Open(directory, Options{Validator: jsonValidator})
	require.NoError(t, err)
	recovery, err := reopened.Recover()
	require.NoError(t, err)
	require.True(t, recovery.Combined)
	require.Equal(t, second, recovery.Active,
		"restart: the old record must not resurrect the document it was superseded by")
	require.Empty(t, recovery.References)
	active, err = reopened.Active()
	require.NoError(t, err)
	require.Equal(t, second, active)

	// The same holds for an explicitly empty reference map.
	third := []byte(`{"config":"third"}`)
	stagedThird, err := store.Stage(third)
	require.NoError(t, err)
	_, err = store.CommitWithReferences(stagedThird, map[string]string{})
	require.NoError(t, err)
	recovery, err = reopened.Recover()
	require.NoError(t, err)
	require.Equal(t, third, recovery.Active)
	require.Empty(t, recovery.References)
}
