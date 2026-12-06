package daemon

// C05 — discarding a dead candidate is not a startup repair.
//
// `discardPendingCandidate` used to run the full Recover(), which is the STARTUP repair: it can
// roll the active document back to last-good, converge it to the commit record, or clear it when
// nothing validates. A failed start that has already given up on recovery is not repairing the
// store; it is only throwing away a candidate. Running Recover there silently changed what would
// start next. This test pins the difference with an active document that does NOT validate: before
// the fix the discard rolled it back to last-good (the red state), after the fix it is untouched.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/common/configtx"

	"github.com/stretchr/testify/require"
)

func TestDiscardingACandidateDoesNotTouchTheActiveDocument(t *testing.T) {
	directory := t.TempDir()
	// The service is constructed on the EMPTY directory, before the crash state exists. Construction
	// is the startup repair (see config_recovery_startup_test.go) and would legitimately roll this
	// damaged active document back; this test is about discardPendingCandidate only, so the service
	// must already exist when the damage is laid down.
	service := recoveryService(t, directory, true)
	store, err := configtx.Open(directory, configtx.Options{Validator: validConfigDocument})
	require.NoError(t, err)
	commitDocument := func(content string) {
		t.Helper()
		staged, stageErr := store.Stage([]byte(content))
		require.NoError(t, stageErr)
		_, commitErr := store.Commit(staged)
		require.NoError(t, commitErr)
	}
	// Two commits: the second one leaves the first as last-good, which is what Recover would roll
	// back to.
	commitDocument(minimalConfig)
	commitDocument(ruleConfig)

	// An active document that no longer validates. Recover() would repair it (roll back to
	// last-good); discarding a candidate must not.
	const unvalidatableActive = `{not json`
	require.NoError(t, os.WriteFile(filepath.Join(directory, "active.json"), []byte(unvalidatableActive), 0o644))

	// The candidate a failed start would leave behind.
	_, err = store.Stage([]byte(`{"log":{"level":"warn"}}`))
	require.NoError(t, err)
	require.True(t, store.Pending())

	service.discardPendingCandidate()

	require.False(t, store.Pending(), "the dead candidate is discarded")
	active, err := os.ReadFile(filepath.Join(directory, "active.json"))
	require.NoError(t, err)
	require.Equal(t, unvalidatableActive, string(active),
		"discarding a candidate must not roll back or clear the active document")
}
