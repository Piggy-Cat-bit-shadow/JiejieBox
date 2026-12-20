package rule

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// Round 22 audit: Start released gate before startWatcher assigned u.watcher. A concurrent Close
// could therefore observe started=true with a nil watcher, cancel, and return after the loop's
// done channel closed - while Start was still about to create and start the shared watcher. The
// watcher then stayed live after Close had returned. The hook holds Start in that exact window.
func TestR22UpdaterStartCloseRaceDoesNotLeakTheSharedWatcher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.srs")
	require.NoError(t, os.WriteFile(path, newRemoteRuleSetPayload(t), 0o600))
	ruleSet, err := NewLocalRuleSet(context.Background(), log.NewNOPFactory().Logger(), "r22-updater-race", option.RuleSet{
		Type:         C.RuleSetTypeLocal,
		Format:       C.RuleSetFormatBinary,
		LocalOptions: option.LocalRuleSet{Path: path},
	})
	require.NoError(t, err)
	ruleSet.IncRef()
	t.Cleanup(func() {
		ruleSet.DecRef()
		_ = ruleSet.Close()
	})

	updater := NewRuleSetUpdater(context.Background(), []adapter.RuleSet{ruleSet})
	require.NotNil(t, updater)

	entered := make(chan struct{})
	release := make(chan struct{})
	previousHook := ruleSetUpdaterStartWatcherHook
	ruleSetUpdaterStartWatcherHook = func() {
		close(entered)
		<-release
	}
	t.Cleanup(func() { ruleSetUpdaterStartWatcherHook = previousHook })

	startDone := make(chan struct{})
	go func() {
		updater.Start()
		close(startDone)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("Start never reached the watcher window")
	}

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- updater.Close()
	}()
	// Let Close run as far as it can. With the defect it passes the gate and waits for done, with
	// the fix it waits on gate until Start finishes the watcher installation.
	time.Sleep(100 * time.Millisecond)
	close(release)
	select {
	case <-startDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return")
	}
	select {
	case err := <-closeDone:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return")
	}

	updater.gate.Lock()
	watcher := updater.watcher
	updater.gate.Unlock()
	require.NotNil(t, watcher)
	t.Cleanup(func() { _ = watcher.Close() })
	require.ErrorIs(t, watcher.Start(), os.ErrClosed,
		"Close returned while the watcher created by the racing Start was still open")
}
