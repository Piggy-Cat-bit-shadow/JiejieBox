package main

import (
	"os"
	"os/exec"
	"sync"
	"time"
)

const (
	stateStopped = "stopped"
	stateRunning = "running"
	stateFailed  = "failed"

	// coreReadiness is how long Start watches a fresh child before reporting it
	// healthy. It is not a readiness handshake: the real readiness evidence is the
	// utun interface and the first packet, which only a privileged host can
	// produce; this window only catches a child that exits immediately (missing
	// root, bad config).
	coreReadiness = 300 * time.Millisecond

	// stopGrace is how long Stop waits for the core to leave after the
	// terminating signal before escalating to a kill.
	stopGrace = 10 * time.Second
)

// Request is one control line. The protocol is newline-delimited JSON so a human
// with `nc -U` can speak it and a test can read a response without a client
// library; it is deliberately not gRPC, because the prototype's point is the
// authorization boundary, not a second RPC framework.
type Request struct {
	Command string `json:"command"`
}

// Response is one answer.
type Response struct {
	OK      bool   `json:"ok"`
	State   string `json:"state,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Message string `json:"message,omitempty"`
	// UID is the peer uid the service authorized, echoed for the client's own
	// logs. It is not an identity the client should trust for anything.
	UID uint32 `json:"uid,omitempty"`
}

// Supervisor owns the child process and serializes start/stop.
//
// # Why the lifecycle lock covers the wait, not just the field updates
//
// Stop must wait for a child to exit after signalling it (up to stopGrace, then
// a kill). If it released the state lock during that wait, a concurrent Start
// could establish a replacement child in the window, and Stop's final cleanup -
// which exists to forget the child Stop itself waited for - would then forget the
// replacement too: it kept running, untracked, and a later Stop could no longer
// terminate it. `lifecycle` is held for the complete Start or Stop transition,
// including the wait, so the only linearizations are Start-then-Stop or
// Stop-then-Start. The final cleanup is additionally conditional on the command
// identity it waited for, so even a future change that shortens the lock cannot
// make this Stop clear a child it never signalled.
type Supervisor struct {
	binary string
	config string

	// Process operations are fields so the cross-platform regression test can
	// inject a deterministic "child is still alive" window instead of depending
	// on Unix signal timing (Windows has no SIGTERM and no process groups).
	startProcess func(*exec.Cmd) error
	terminate    func(*exec.Cmd) error
	kill         func(*exec.Cmd) error
	awaitExit    func(*exec.Cmd, <-chan struct{}, time.Duration) bool

	lifecycle sync.Mutex
	access    sync.Mutex
	command   *exec.Cmd
	done      chan struct{}
	state     string
	detail    string
}

func NewSupervisor(binary, config string) *Supervisor {
	return &Supervisor{
		binary:       binary,
		config:       config,
		startProcess: func(command *exec.Cmd) error { return command.Start() },
		terminate:    terminateChild,
		kill:         killChild,
		awaitExit:    awaitChildExit,
		state:        stateStopped,
	}
}

func (s *Supervisor) Status() Response {
	s.access.Lock()
	defer s.access.Unlock()
	return s.statusLocked()
}

func (s *Supervisor) statusLocked() Response {
	response := Response{OK: true, State: s.state, Message: s.detail}
	if s.command != nil && s.command.Process != nil {
		response.PID = s.command.Process.Pid
	}
	return response
}

// Start launches the core. A child that exits immediately is reported as failed
// with its exit status: on a non-root host that is exactly the TUN capability
// error, and hiding it would make the control channel look healthier than the
// tunnel.
func (s *Supervisor) Start() Response {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()

	if running := s.runningResponse(); running != nil {
		return *running
	}

	command := exec.Command(s.binary, "run", "-c", s.config)
	command.Stdout = os.Stderr
	command.Stderr = os.Stderr
	configureChildProcess(command)
	if err := s.startProcess(command); err != nil {
		s.access.Lock()
		s.state = stateFailed
		s.detail = err.Error()
		s.access.Unlock()
		return Response{OK: false, State: stateFailed, Message: err.Error()}
	}

	done := make(chan struct{})
	var waitErr error
	s.access.Lock()
	s.command = command
	s.done = done
	s.state = stateRunning
	s.detail = ""
	s.access.Unlock()

	go func() {
		waitErr = command.Wait()
		close(done)
	}()
	go func() {
		<-done
		s.access.Lock()
		defer s.access.Unlock()
		if s.command != command {
			return
		}
		s.command = nil
		s.done = nil
		if waitErr != nil {
			s.state = stateFailed
			s.detail = waitErr.Error()
		} else {
			s.state = stateStopped
			s.detail = "core exited"
		}
	}()

	timer := time.NewTimer(coreReadiness)
	defer timer.Stop()
	select {
	case <-done:
		s.access.Lock()
		if s.command == command {
			s.command = nil
			s.done = nil
			s.state = stateFailed
			if waitErr != nil {
				s.detail = waitErr.Error()
			} else {
				s.detail = "core exited immediately"
			}
		}
		response := s.statusLocked()
		s.access.Unlock()
		return Response{OK: false, State: response.State, Message: response.Message}
	case <-timer.C:
	}

	s.access.Lock()
	response := Response{OK: true, State: s.state, PID: command.Process.Pid}
	s.access.Unlock()
	return response
}

// runningResponse returns the unchanged "already running" answer, or nil when a
// new child may be started.
func (s *Supervisor) runningResponse() *Response {
	s.access.Lock()
	defer s.access.Unlock()
	if s.state != stateRunning || s.command == nil || s.command.Process == nil {
		return nil
	}
	return &Response{OK: true, State: s.state, PID: s.command.Process.Pid, Message: "already running"}
}

// Stop terminates the core's process group: the core may have helpers, and
// signalling only the leader can leave a member holding the utun descriptor.
func (s *Supervisor) Stop() Response {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()

	s.access.Lock()
	command := s.command
	var done <-chan struct{}
	if command != nil && command.Process != nil {
		done = s.done
	}
	if done == nil {
		s.command = nil
		s.done = nil
		s.state = stateStopped
		s.detail = ""
		response := s.statusLocked()
		s.access.Unlock()
		return response
	}
	s.access.Unlock()

	_ = s.terminate(command)
	if !s.awaitExit(command, done, stopGrace) {
		_ = s.kill(command)
		_ = s.awaitExit(command, done, stopGrace)
	}

	s.access.Lock()
	// The lifecycle lock already excludes a concurrent Start, so the only writer
	// that can have cleared this command is its own waiter. Keep the clear
	// conditional anyway: Stop must never forget a child it did not signal.
	if s.command == command {
		s.command = nil
		s.done = nil
	}
	if s.command == nil {
		s.state = stateStopped
		s.detail = ""
	}
	response := s.statusLocked()
	s.access.Unlock()
	return response
}

// awaitChildExit waits for the child's own waiter to observe the exit, bounded by
// timeout. It is a function so tests can hold Stop in its wait deterministically.
func awaitChildExit(command *exec.Cmd, done <-chan struct{}, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

func (s *Supervisor) Handle(peerUID uint32, request Request) Response {
	var response Response
	switch request.Command {
	case "status":
		response = s.Status()
	case "start":
		response = s.Start()
	case "stop":
		response = s.Stop()
	default:
		s.access.Lock()
		state := s.state
		s.access.Unlock()
		response = Response{OK: false, State: state, Message: "unknown command"}
	}
	response.UID = peerUID
	return response
}
