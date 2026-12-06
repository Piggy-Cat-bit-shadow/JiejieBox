//go:build windows

package main

// CT04 on the product path: boxdd's start path is where the per-user transaction directory is
// configured, so it is also where the startup repair must run. Without the hook a crash-damaged
// store was only overwritten by the successful start's own Stage+Commit - the pending candidate
// disappeared, the corrupt active document was replaced, and the repair facts were reported to
// nobody.
//
// The fixture is a real earlier product start, followed by the disk an interrupted process leaves
// behind: the transaction has a valid last-good, a corrupted active document and a pending
// candidate, while config.json names a different document that must be what actually starts.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/common/configtx"

	"github.com/stretchr/testify/require"
)

const (
	// repairBootInput is a valid document that differs from the transaction's last-good.
	repairBootInput  = `{"log":{"level":"error"},"route":{"rules":[{"domain":["boot-repair.example"],"action":"reject"}]}}`
	repairActiveName = "active.json"
)

func TestTheProductBootRepairsTheStoreBeforeItStarts(t *testing.T) {
	directory := t.TempDir()
	first := newBootInputTestDaemon(t, directory)
	firstService := &desktopService{daemon: first}
	serviceContext := contextWithPeer(bootInputTestUserID)
	_, err := firstService.StartService(serviceContext, &StartServiceRequest{ConfigContent: bootInputSaved})
	require.NoError(t, err)
	require.NoError(t, first.startedService.CloseService())

	// The transaction after an interrupted process: saved is last-good, the active document was
	// replaced by another valid profile, and that replacement is now corrupt. A candidate staged
	// and never committed is still pending.
	storeDirectory := filepath.Join(userWorkingDirectory(bootInputTestUserID), configRecoveryDirectoryName)
	store, err := configtx.Open(storeDirectory, configtx.Options{})
	require.NoError(t, err)
	next, err := store.Stage([]byte(repairBootInput))
	require.NoError(t, err)
	_, err = store.Commit(next)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(storeDirectory, repairActiveName), []byte("{not json"), 0o644))
	_, err = store.Stage([]byte(bootInputFailing))
	require.NoError(t, err)
	require.True(t, store.Pending(), "the fixture must leave a pending candidate behind")

	writeBootInput(t, repairBootInput)

	// A process-shaped boot: a NEW daemon reads config.json and starts. The start path configures
	// the store, so this is where the repair has to happen.
	second := newBootInputTestDaemon(t, directory)
	second.restore()
	require.NotNil(t, second.startedService.Instance(), "the boot starts the document config.json names")
	info := second.startedService.LastConfigRecovery()
	require.NotNil(t, info, "the product boot must report the store repair it performed")
	require.NotNil(t, info.StoreRepair, "the repair must be visible as storeRepair")
	require.True(t, info.StoreRepair.DiscardedPending, "the crashed candidate is discarded")
	require.True(t, info.StoreRepair.RolledBack, "the corrupt active document is rolled back to last-good")
	require.Empty(t, info.StoreRepair.Warning)
	require.Equal(t, repairBootInput, second.startedService.RunningProfile().Content,
		"the start still comes from config.json, not from the recovered document")

	// The successful start then commits what it ran and keeps the repaired document as last-good,
	// so the next crash has a valid fallback - the rollback is on disk, not just in the report.
	reopened, err := configtx.Open(storeDirectory, configtx.Options{})
	require.NoError(t, err)
	require.False(t, reopened.Pending())
	lastGood, err := reopened.LastGood()
	require.NoError(t, err)
	require.Equal(t, bootInputSaved, string(lastGood),
		"the rolled-back document is what the start kept as last-good")
}
