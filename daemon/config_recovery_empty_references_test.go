package daemon

// C1a — a restart must retain exactly the reference set the authoritative record names.
//
// A successful commit of the same document with no references leaves the previous combination's
// entry in the legacy sidecar (an empty commit must not erase it before its commit point). The
// combined record supersedes that entry, so the daemon's recovery seeding - which reads the active
// document and its references on ConfigureConfigRecovery - must not resurrect it and keep artifacts
// the running configuration no longer uses alive against collection.
//
// The store side of the same boundary is in common/configtx/recovery_consistency_test.go; this file
// drives the daemon's restart initialization with the same disk state.

import (
	"testing"

	"github.com/sagernet/sing-box/common/configtx"

	"github.com/stretchr/testify/require"
)

func TestARestartRetainsOnlyTheReferencesTheRecordNames(t *testing.T) {
	directory := t.TempDir()
	document := []byte(`{"log":{"level":"error"}}`)
	oldReferences := map[string]string{"gate": "digest-old"}

	// The same document is committed twice: first with the exact artifact versions it used, then
	// with none (every artifact was released since). The revision is the document identity, so both
	// commits share it and the first entry stays in the legacy sidecar.
	store, err := configtx.Open(directory, configtx.Options{})
	require.NoError(t, err)
	staged, err := store.Stage(document)
	require.NoError(t, err)
	_, err = store.CommitWithReferences(staged, oldReferences)
	require.NoError(t, err)
	stagedAgain, err := store.Stage(document)
	require.NoError(t, err)
	require.Equal(t, staged.Revision, stagedAgain.Revision)
	result, err := store.CommitWithReferences(stagedAgain, nil)
	require.NoError(t, err)
	require.True(t, result.Persisted)

	// What a restart would recover: the record is authoritative and names no references.
	authoritative, err := configtx.Open(directory, configtx.Options{})
	require.NoError(t, err)
	recovery, err := authoritative.Recover()
	require.NoError(t, err)
	require.True(t, recovery.Combined)
	require.Equal(t, document, recovery.Active)
	require.Empty(t, recovery.References)

	// A restarted daemon seeds the set it keeps alive through the same store and the same entry the
	// product uses after construction.
	service := NewStartedService(ServiceOptions{Context: libboxContext(t)})
	t.Cleanup(service.Close)
	service.ConfigureConfigRecovery(directory, true)

	// RED before the fix: the sidecar lookup returned the old versions although the record that
	// supersedes that entry names none.
	require.Empty(t, service.persistedReferenceSnapshot(),
		"the retained reference set must equal the authoritative record's empty set")
}
