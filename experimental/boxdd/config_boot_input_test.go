//go:build windows

package main

// C05 / NEW-CT-01 — the boot input must be the document that RAN, never the one that was refused.
//
// The transaction (`config-recovery/active.json`) is the authority for what a later failed start
// returns to. `config.json` is the BOOT INPUT: `restore` reads it and starts it. `configuration.json`
// is a crash/OOM report snapshot of what the last start asked for, and is read by nothing.
//
//
//	                       actually started                 boot input (derived)
//	transaction active  ──────────────────────────────▶  config.json
//	request this start  ──────────────────────────────▶  configuration.json   (report only)
//
// A recovered start used to write the REQUEST into config.json, so the next boot loaded the
// document that had just failed, failed again, recovered again - on every restart. These tests pin
// the derivation at the two product start paths and pin that a failed start still writes nothing.

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/common/configtx"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/tailscale/atomicfile"

	"github.com/stretchr/testify/require"
)

const (
	bootInputTestUserID = "recovery-user"
	// bootInputSaved starts: it is the document the transaction keeps.
	bootInputSaved = `{"log":{"level":"error"}}`
	// bootInputFailing parses and then fails while the Box is built (its rule set is undeclared).
	bootInputFailing = `{"log":{"level":"error"},"route":{"rules":[{"rule_set":"missing","action":"reject"}]}}`
	// bootInputFailingOther fails the same way with a different document, so recovery is attempted
	// instead of being skipped as "the requested profile IS the stored one".
	bootInputFailingOther = `{"log":{"level":"error"},"route":{"rules":[{"rule_set":"other-missing","action":"reject"}]}}`
)

// newBootInputTestDaemon builds the product Daemon state the start paths need without the gRPC
// server or a platform. The working directory is pointed at the per-user directory directly so the
// start path does not run libbox.Setup: that redirects this test binary's crash output to a file,
// which Windows then holds open and the temp directory can never be removed. Nothing in the
// boot-input derivation depends on it.
func newBootInputTestDaemon(t *testing.T, directory string) *Daemon {
	t.Helper()
	previousWorkingDirectory := workingDirectory
	workingDirectory = directory
	t.Cleanup(func() { workingDirectory = previousWorkingDirectory })

	userDirectory := userWorkingDirectory(bootInputTestUserID)
	require.NoError(t, os.MkdirAll(userDirectory, 0o700))
	ctx := include.Context(context.Background())
	daemonInstance := &Daemon{
		ctx:                     ctx,
		logger:                  log.StdLogger(),
		runtimeWorkingDirectory: userDirectory,
	}
	daemonInstance.startedService = daemon.NewStartedService(daemon.ServiceOptions{
		Context:     ctx,
		LogMaxLines: 64,
	})
	daemonInstance.powerManager = powerreport.NewManager()
	t.Cleanup(func() {
		_ = daemonInstance.startedService.CloseService()
		daemonInstance.startedService.Close()
		daemonInstance.powerManager.Close()
	})
	return daemonInstance
}

func writeBootInput(t *testing.T, content string) {
	t.Helper()
	require.NoError(t, atomicfile.WriteFile(
		filepath.Join(userWorkingDirectory(bootInputTestUserID), serviceConfigFileName),
		[]byte(content), 0o600))
}

func TestARecoveredStartPersistsTheRunningDocumentAsBootInput(t *testing.T) {
	daemonInstance := newBootInputTestDaemon(t, t.TempDir())
	service := &desktopService{daemon: daemonInstance}
	serviceContext := contextWithPeer(bootInputTestUserID)

	_, err := service.StartService(serviceContext, &StartServiceRequest{ConfigContent: bootInputSaved})
	require.NoError(t, err)
	stored, err := loadServiceConfig(bootInputTestUserID)
	require.NoError(t, err)
	require.Equal(t, bootInputSaved, stored)

	// The next request fails to start; the stored document is recovered and keeps running.
	_, err = service.StartService(serviceContext, &StartServiceRequest{ConfigContent: bootInputFailing})
	require.NoError(t, err, "a recovery turns the failed start into a success")
	require.NotNil(t, daemonInstance.startedService.LastConfigRecovery(),
		"the request failed and the stored document is what runs")
	require.NotNil(t, daemonInstance.startedService.Instance())

	stored, err = loadServiceConfig(bootInputTestUserID)
	require.NoError(t, err)
	// RED before the fix: this was bootInputFailing - the refused document - so the next boot
	// loaded it, failed, recovered, and wrote it again.
	require.Equal(t, bootInputSaved, stored,
		"the boot input is the document that actually started, not the rejected request")
}

func TestARecoveredBootRepairsTheBootInput(t *testing.T) {
	directory := t.TempDir()
	first := newBootInputTestDaemon(t, directory)
	firstService := &desktopService{daemon: first}
	serviceContext := contextWithPeer(bootInputTestUserID)
	_, err := firstService.StartService(serviceContext, &StartServiceRequest{ConfigContent: bootInputSaved})
	require.NoError(t, err)
	require.NoError(t, first.startedService.CloseService())

	// A boot input left behind by the pre-fix behaviour (or by a boot killed before the rewrite):
	// config.json holds the failing document while the transaction holds the saved one.
	writeBootInput(t, bootInputFailing)

	// A process-shaped restart: a NEW daemon reads the boot input and starts.
	second := newBootInputTestDaemon(t, directory)
	second.restore()
	require.NotNil(t, second.startedService.Instance(), "the boot recovers the stored document")
	require.NotNil(t, second.startedService.LastConfigRecovery())

	stored, err := loadServiceConfig(bootInputTestUserID)
	require.NoError(t, err)
	require.Equal(t, bootInputSaved, stored,
		"a boot that recovered must repair its own input, or the next boot replays the failure")
}

func TestAFailedRecoveryLeavesTheBootInputAlone(t *testing.T) {
	daemonInstance := newBootInputTestDaemon(t, t.TempDir())

	// The transaction holds a document that cannot start, so recovery has nothing usable.
	store, err := configtx.Open(
		filepath.Join(userWorkingDirectory(bootInputTestUserID), configRecoveryDirectoryName),
		configtx.Options{})
	require.NoError(t, err)
	staged, err := store.Stage([]byte(bootInputFailing))
	require.NoError(t, err)
	_, err = store.Commit(staged)
	require.NoError(t, err)

	// The boot input from an earlier successful run must survive a failed start untouched.
	writeBootInput(t, bootInputSaved)

	service := &desktopService{daemon: daemonInstance}
	_, err = service.StartService(contextWithPeer(bootInputTestUserID), &StartServiceRequest{ConfigContent: bootInputFailingOther})
	require.Error(t, err, "both the request and the stored document fail to start")

	stored, loadErr := loadServiceConfig(bootInputTestUserID)
	require.NoError(t, loadErr)
	require.Equal(t, bootInputSaved, stored, "a failed start writes no boot input")
}
