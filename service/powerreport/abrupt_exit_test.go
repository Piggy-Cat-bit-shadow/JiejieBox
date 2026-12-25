package powerreport

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestDCPowerReportAbruptExitHelper is the child half of the real-kill regression below. It
// records through the production Recorder, waits until an urgent diagnostic is physically in
// events.jsonl, and then blocks forever. The parent terminates this process without Close.
func TestDCPowerReportAbruptExitHelper(t *testing.T) {
	if os.Getenv("DC_POWER_REPORT_KILL_CHILD") != "1" {
		return
	}
	basePath := os.Getenv("DC_POWER_REPORT_KILL_DIR")
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	if err := recorder.Start(); err != nil {
		t.Fatalf("child recorder Start: %v", err)
	}
	if !recorder.EnqueueMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind:           "dc.abrupt.urgent",
		Source:         "abrupt_exit_test",
		Generation:     "child-generation",
		ObservationSeq: 7,
		Urgent:         true,
		Payload:        map[string]int{"afterFlushMustSurvive": 7},
	}) {
		t.Fatal("child recorder rejected its urgent diagnostic")
	}
	deadline := time.Now().Add(10 * time.Second)
	eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	for {
		content, err := os.ReadFile(eventsPath)
		if err == nil && bytes.Contains(content, []byte("dc.abrupt.urgent")) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child never observed the urgent diagnostic on disk: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(basePath, "child-ready"), []byte("ready\n"), 0o600); err != nil {
		t.Fatalf("child ready marker: %v", err)
	}
	for {
		time.Sleep(time.Hour)
	}
}

// TestDCPowerReportAbruptExitIsRecoverableButNeverComplete kills a real child process after a
// known urgent flush. This is process termination, not a simulated Close failure. The retained
// prefix must keep its flushed facts and remain quarantined because no completion marker was
// written. Power loss and bad disks are deliberately outside this experiment.
func TestDCPowerReportAbruptExitIsRecoverableButNeverComplete(t *testing.T) {
	basePath := t.TempDir()
	command := exec.Command(os.Args[0],
		"-test.run=^TestDCPowerReportAbruptExitHelper$", "-test.count=1")
	command.Env = append(os.Environ(),
		"DC_POWER_REPORT_KILL_CHILD=1",
		"DC_POWER_REPORT_KILL_DIR="+basePath)
	var childOutput bytes.Buffer
	command.Stdout = &childOutput
	command.Stderr = &childOutput
	if err := command.Start(); err != nil {
		t.Fatalf("start abrupt-exit child: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	readyPath := filepath.Join(basePath, "child-ready")
	deadline := time.Now().Add(20 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyPath); err == nil {
			ready = true
			break
		}
		select {
		case err := <-exited:
			t.Fatalf("abrupt-exit child exited before it was killed: %v\n%s", err, childOutput.String())
		default:
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !ready {
		_ = command.Process.Kill()
		<-exited
		t.Fatalf("abrupt-exit child did not reach its known-flushed point\n%s", childOutput.String())
	}
	if err := command.Process.Kill(); err != nil {
		<-exited
		t.Fatalf("kill abrupt-exit child: %v", err)
	}
	waitErr := <-exited
	if waitErr == nil {
		t.Fatal("the abrupt-exit child was expected to be terminated, not to exit successfully")
	}
	var exitError *exec.ExitError
	if !errors.As(waitErr, &exitError) {
		t.Logf("child termination error (not an ExitError): %v", waitErr)
	}

	draftPath := filepath.Join(basePath, DraftDirectoryName)
	if _, err := os.Stat(filepath.Join(draftPath, completionMarkerFileName)); !os.IsNotExist(err) {
		t.Fatalf("an abruptly terminated draft has a completion marker: %v", err)
	}
	events, err := os.ReadFile(filepath.Join(draftPath, eventsFileName))
	if err != nil {
		t.Fatalf("flushed events did not survive the kill: %v", err)
	}
	if !bytes.Contains(events, []byte("dc.abrupt.urgent")) {
		t.Fatalf("urgent diagnostic flushed before the kill is missing from the draft:\n%s", events)
	}

	if err := RecoverStaleDraft(basePath); err != nil {
		t.Fatalf("recover abruptly terminated draft: %v", err)
	}
	entries, err := os.ReadDir(basePath)
	if err != nil {
		t.Fatal(err)
	}
	quarantined := ""
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "power_draft.incomplete-") {
			quarantined = filepath.Join(basePath, entry.Name())
		}
	}
	if quarantined == "" {
		t.Fatalf("abruptly terminated draft was not quarantined after recovery: %v", entries)
	}
	recoveredEvents, err := os.ReadFile(filepath.Join(quarantined, eventsFileName))
	if err != nil || !bytes.Contains(recoveredEvents, []byte("dc.abrupt.urgent")) {
		t.Fatalf("the quarantined prefix lost the flushed urgent diagnostic: err=%v", err)
	}
	t.Logf("child was killed; known-flushed event survived in %s; no report.complete", filepath.Base(quarantined))
}
