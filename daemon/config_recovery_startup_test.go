package daemon

// CT04 — the store's startup repair is a BOOT action, not a side effect of a later successful start.
//
// configtx.Store.Recover() discards the candidate an interrupted attempt left pending, rolls a
// damaged active document back to last-good, or clears it when nothing usable remains, and reports
// DiscardedPending/RolledBack/ActiveCleared/Warning. Before this test the daemon only called it from
// a FAILED start's fallback, so a crash-damaged store was merely overwritten by the next successful
// start's Stage+Commit: the pending file disappeared without the repair ever running, and none of
// the four facts reached a consumer.
//
// The fixture is the disk such a crash leaves: a valid last-good, a corrupted active document and a
// pending candidate. A new service on that directory must repair the store before anything starts,
// report the repair, and still start from the caller's document (config.json on the product path),
// never from the recovered store.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/common/configtx"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The transaction file names the fixture has to write directly: corruption is a disk state the
// store API cannot express, and the legacy layout (no combined commit record) is what Recover()
// repairs from active/last-good.
const (
	startupTestActiveName   = "active.json"
	startupTestCommitRecord = "commit.json"
)

// seedCrashedStore lays out the transaction as an interrupted process left it:
// last-good = minimalConfig, active = ruleConfig but corrupted, and a pending candidate that was
// staged and never committed.
func seedCrashedStore(t *testing.T, directory string) {
	t.Helper()
	store, err := configtx.Open(directory, configtx.Options{})
	require.NoError(t, err)
	// The document that ran before the crash becomes last-good when the next one commits.
	before, err := store.Stage([]byte(minimalConfig))
	require.NoError(t, err)
	_, err = store.Commit(before)
	require.NoError(t, err)
	// A reference-free commit on a store with no combined record uses the legacy layout, which is
	// the layout Recover() repairs from active.json/last-good.json.
	after, err := store.Stage([]byte(ruleConfig))
	require.NoError(t, err)
	_, err = store.Commit(after)
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(directory, startupTestCommitRecord))
	require.True(t, os.IsNotExist(err),
		"the fixture must not carry a combined commit record: that record, not active.json, would be authoritative")
	// Corruption after the fact: the active document is not even JSON.
	require.NoError(t, os.WriteFile(filepath.Join(directory, startupTestActiveName), []byte("{not json"), 0o644))
	// The candidate the interrupted attempt staged and never committed.
	_, err = store.Stage([]byte(ruleConfig))
	require.NoError(t, err)
	require.True(t, store.Pending(), "the fixture must leave a pending candidate behind")
}

func TestTheBootRepairSettlesACrashedStoreBeforeTheStart(t *testing.T) {
	directory := t.TempDir()
	seedCrashedStore(t, directory)

	// A process-shaped boot: a NEW service on that directory, before any start. This is the moment
	// the store's Recover() belongs to; nothing else has run yet, so a successful start cannot be
	// what settles the crash.
	service := recoveryService(t, directory, true)
	info := service.LastConfigRecovery()
	require.NotNil(t, info, "the boot repair must be a recovery event the caller can see")
	require.NotNil(t, info.StoreRepair, "the repair must be reported as storeRepair")
	require.True(t, info.StoreRepair.DiscardedPending, "the crashed candidate is discarded by the boot repair")
	require.True(t, info.StoreRepair.RolledBack, "the corrupt active document is rolled back to last-good")
	require.False(t, info.StoreRepair.ActiveCleared)
	require.Empty(t, info.StoreRepair.Warning)
	require.Empty(t, info.FailedRevision, "a store repair is not a failed start")
	require.Empty(t, info.ActiveRevision, "a store repair has no running document yet")

	// The repair reached the DISK, not just the report.
	reopened, err := configtx.Open(directory, configtx.Options{Validator: validConfigDocument})
	require.NoError(t, err)
	require.False(t, reopened.Pending(), "the boot must not leave the crashed candidate pending")
	active, err := reopened.Active()
	require.NoError(t, err)
	require.Equal(t, minimalConfig, string(active), "the corrupt active document is repaired to last-good")

	// The report reaches a consumer through the document RPC, not only through the Go field.
	document, err := service.GetLastConfigRecovery(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	var decoded struct {
		StoreRepair *ConfigStoreRepair `json:"storeRepair"`
	}
	require.NoError(t, json.Unmarshal([]byte(document.Json), &decoded))
	require.NotNil(t, decoded.StoreRepair, "storeRepair must be in the document: %s", document.Json)
	require.True(t, decoded.StoreRepair.DiscardedPending)
	require.True(t, decoded.StoreRepair.RolledBack)

	// The boot input is still the source of the start. The request differs from the repaired store,
	// so the running document proves the start did not bypass config.json and start the recovered
	// document instead.
	require.NoError(t, service.StartOrReloadService(context.Background(), ruleConfig, nil))
	running := service.RunningProfile()
	require.True(t, running.Available)
	require.Equal(t, ruleConfig, running.Content, "the start reads config.json, not the recovered store")
	require.NotEqual(t, string(active), running.Content)

	// A successful start does not erase the repair that made the store usable in the first place.
	afterStart := service.LastConfigRecovery()
	require.NotNil(t, afterStart)
	require.NotNil(t, afterStart.StoreRepair, "the start must not hide the repair that preceded it")
}
