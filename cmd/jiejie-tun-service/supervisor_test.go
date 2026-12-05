package main

import (
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

// TestMain doubles as the fake core the supervisor starts. A supervisor child is
// this same test binary invoked as `<binary> run -c <config>`: it sleeps until the
// test kills it, which keeps the regression independent of Unix signal semantics
// and of any real TUN capability. `go test` itself takes the m.Run() branch.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "run" {
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func killPID(pid int) {
	if pid <= 0 {
		return
	}
	if process, err := os.FindProcess(pid); err == nil {
		_ = process.Kill()
	}
}

func startSupervisor(t *testing.T) (*Supervisor, <-chan int) {
	t.Helper()
	supervisor := NewSupervisor(os.Args[0], "unused-config.json")
	started := make(chan int, 8)
	supervisor.startProcess = func(command *exec.Cmd) error {
		if err := command.Start(); err != nil {
			return err
		}
		started <- command.Process.Pid
		return nil
	}
	t.Cleanup(func() {
		// Never leave a fixture child behind, whatever the assertion did.
		supervisor.access.Lock()
		command := supervisor.command
		supervisor.access.Unlock()
		if command != nil && command.Process != nil {
			_ = command.Process.Kill()
		}
	})
	return supervisor, started
}

func waitForStart(t *testing.T, started <-chan int) int {
	t.Helper()
	select {
	case pid := <-started:
		return pid
	case <-time.After(5 * time.Second):
		t.Fatal("the supervisor never started its child")
		return 0
	}
}

// Stop is idempotent, and Start on a running supervisor answers "already
// running" without launching a second child: both are pre-existing behaviour the
// lifecycle fix must keep.
func TestSupervisorKeepsItsExistingLifecycleAnswers(t *testing.T) {
	supervisor, started := startSupervisor(t)

	first := supervisor.Start()
	if !first.OK || first.State != stateRunning || first.PID <= 0 {
		t.Fatalf("start = %+v", first)
	}
	firstPID := waitForStart(t, started)

	second := supervisor.Start()
	if !second.OK || second.State != stateRunning || second.PID != firstPID || second.Message != "already running" {
		t.Fatalf("start while running = %+v, want pid %d and 'already running'", second, firstPID)
	}
	if status := supervisor.Status(); status.State != stateRunning || status.PID != firstPID {
		t.Fatalf("status after a repeated start = %+v", status)
	}

	stopped := supervisor.Stop()
	if stopped.State != stateStopped || stopped.PID != 0 || stopped.Message != "" {
		t.Fatalf("stop = %+v", stopped)
	}
	again := supervisor.Stop()
	if again.State != stateStopped || again.PID != 0 || again.Message != "" {
		t.Fatalf("second stop = %+v", again)
	}
	if status := supervisor.Status(); status.State != stateStopped || status.PID != 0 {
		t.Fatalf("status after stop = %+v", status)
	}
}

// The A-TUN-01 regression: Stop signals child A and waits for it to exit. Once
// A's own waiter has forgotten it, but before Stop's final cleanup, a Start
// establishes child B. The old Stop had released its state lock during the wait
// and then cleared whatever command it found, so it forgot B - B kept running
// untracked, and a later Stop could no longer reach it.
//
// The overlap is deterministic, not a sleep race: the injected awaitExit hook
// waits until A's waiter has actually cleared the command (the exact window the
// bug lives in), then holds Stop there while the test starts B. Against the old
// implementation B is established and then cleared; against a serialized (or
// identity-conditional) implementation B is either started after Stop returns or
// never cleared.
func TestStopDoesNotClearAChildStartedDuringItsWait(t *testing.T) {
	supervisor, started := startSupervisor(t)

	original := supervisor.Start()
	if !original.OK || original.PID <= 0 {
		t.Fatalf("start = %+v", original)
	}
	originalPID := waitForStart(t, started)

	// The test owns the child's exit, so Stop must not deliver a real signal and
	// the regression does not depend on Unix signal semantics.
	signalled := make(chan struct{})
	exitObserved := make(chan struct{})
	releaseStop := make(chan struct{})
	var signalOnce, waitOnce sync.Once
	supervisor.terminate = func(*exec.Cmd) error {
		signalOnce.Do(func() { close(signalled) })
		return nil
	}
	supervisor.awaitExit = func(command *exec.Cmd, done <-chan struct{}, timeout time.Duration) bool {
		// Wait for this child's own waiter to clear the command: that is the
		// window in which the old Stop's final cleanup ran.
		for {
			supervisor.access.Lock()
			cleared := supervisor.command != command
			supervisor.access.Unlock()
			if cleared {
				break
			}
			time.Sleep(time.Millisecond)
		}
		waitOnce.Do(func() { close(exitObserved) })
		<-releaseStop
		return true
	}

	stopReturned := make(chan Response, 1)
	go func() { stopReturned <- supervisor.Stop() }()

	select {
	case <-signalled:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop never reached its wait for the original child")
	}
	killPID(originalPID)
	select {
	case <-exitObserved:
	case <-time.After(5 * time.Second):
		t.Fatal("the original child was never reaped by its own waiter")
	}

	// The overlap: ask for a new child after A was forgotten but before Stop's
	// final cleanup.
	replacementReturned := make(chan Response, 1)
	go func() { replacementReturned <- supervisor.Start() }()

	var replacement Response
	haveReplacement := false
	select {
	case replacement = <-replacementReturned:
		// The old implementation established the replacement during the wait.
		haveReplacement = true
	case <-time.After(2 * time.Second):
		// A serialized implementation keeps Start behind Stop.
	}

	close(releaseStop)

	stopResponse := <-stopReturned
	if stopResponse.State != stateStopped || stopResponse.PID != 0 {
		t.Fatalf("stop = %+v", stopResponse)
	}

	if !haveReplacement {
		select {
		case replacement = <-replacementReturned:
		case <-time.After(5 * time.Second):
			t.Fatal("the overlapping Start never returned")
		}
	}
	if !replacement.OK || replacement.PID <= 0 || replacement.PID == originalPID {
		t.Fatalf("replacement start = %+v (original pid %d)", replacement, originalPID)
	}
	t.Cleanup(func() { killPID(replacement.PID) })

	status := supervisor.Status()
	if status.State != stateRunning || status.PID != replacement.PID {
		t.Fatalf("Stop cleared a child it did not wait for: original pid=%d, replacement=%+v, stop returned %+v, status=%+v",
			originalPID, replacement, stopResponse, status)
	}
}
