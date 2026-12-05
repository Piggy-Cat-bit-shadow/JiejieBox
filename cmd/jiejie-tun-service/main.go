//go:build darwin

// Command jiejie-tun-service is the privileged macOS half of the certificate-free
// native-TUN prototype.
//
// # What it is
//
// A supervisor, not a kernel: it owns one UNIX-domain socket that only the
// administrator-recorded login user may talk to, and it starts/stops the real
// product core (`sing-box run -c <config>`) as a child process. The core creates
// the utun interface through `tun.New` (the native path; the Libbox platform
// wrapper is not involved), installs routes and serves traffic. This process
// needs no certificate: its authority comes from launchd running it as root and
// from the three-way identity check in common/localpeer.
//
// # Why a supervisor and not the kernel's own daemon
//
// The kernel already has a command server (daemon.StartedService, spoken by the
// Apple GUI through Libbox). Wiring that server into a root daemon is the right
// long-term shape, but it needs a native PlatformInterface implementation and it
// is not reachable from a certificate-free GUI today. The supervisor keeps the
// prototype small and honest: the only new privileged surface is "start the
// binary that is already installed, with the config that is already installed",
// and the process lifetime is the tunnel's lifetime.
//
// # Modes
//
//	jiejie-tun-service run -socket ... -owner-record ... -config ... -binary ...
//	    Serve the control socket. This is what launchd runs.
//	jiejie-tun-service install-owner -owner-record ... -uid ... [-gid ...] [-executable ...]
//	    Write the one-time owner record. Run as root (the administrator action).
//	jiejie-tun-service status -socket ...
//	    One-shot client, useful for a human or a test to prove the boundary.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/common/localpeer"
)

const (
	stateStopped = "stopped"
	stateRunning = "running"
	stateFailed  = "failed"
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
type Supervisor struct {
	binary string
	config string

	access  sync.Mutex
	command *exec.Cmd
	state   string
	detail  string
}

func NewSupervisor(binary, config string) *Supervisor {
	return &Supervisor{binary: binary, config: config, state: stateStopped}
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
	s.access.Lock()
	defer s.access.Unlock()
	if s.state == stateRunning {
		return Response{OK: true, State: s.state, PID: s.command.Process.Pid, Message: "already running"}
	}
	command := exec.Command(s.binary, "run", "-c", s.config)
	command.Stdout = os.Stderr
	command.Stderr = os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		s.state = stateFailed
		s.detail = err.Error()
		return Response{OK: false, State: s.state, Message: s.detail}
	}
	s.command = command
	s.state = stateRunning
	s.detail = ""
	done := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = command.Wait()
		close(done)
	}()
	// Give the child a moment to fail on its own (missing root, bad config). This
	// is not a readiness handshake: the real readiness evidence is the utun
	// interface and the first packet, which only a privileged host can produce.
	select {
	case <-done:
		s.command = nil
		s.state = stateFailed
		if waitErr != nil {
			s.detail = waitErr.Error()
		} else {
			s.detail = "core exited immediately"
		}
		return Response{OK: false, State: s.state, Message: s.detail}
	case <-time.After(300 * time.Millisecond):
	}
	go func() {
		<-done
		s.access.Lock()
		defer s.access.Unlock()
		if s.command != command {
			return
		}
		s.command = nil
		if waitErr != nil {
			s.state = stateFailed
			s.detail = waitErr.Error()
		} else {
			s.state = stateStopped
			s.detail = "core exited"
		}
	}()
	return Response{OK: true, State: s.state, PID: command.Process.Pid}
}

// Stop terminates the core's process group: the core may have helpers, and
// signalling only the leader can leave a member holding the utun descriptor.
func (s *Supervisor) Stop() Response {
	s.access.Lock()
	command := s.command
	if command == nil || command.Process == nil {
		s.state = stateStopped
		s.detail = ""
		response := s.statusLocked()
		s.access.Unlock()
		return response
	}
	process := command.Process
	s.access.Unlock()

	_ = syscall.Kill(-process.Pid, syscall.SIGTERM)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		s.access.Lock()
		running := s.command == command
		s.access.Unlock()
		if !running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.access.Lock()
	if s.command == command {
		_ = syscall.Kill(-process.Pid, syscall.SIGKILL)
		_ = process.Kill()
	}
	s.command = nil
	s.state = stateStopped
	s.detail = ""
	response := s.statusLocked()
	s.access.Unlock()
	return response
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
		response = Response{OK: false, State: s.state, Message: "unknown command"}
	}
	response.UID = peerUID
	return response
}

// serve one authorized connection: newline-delimited requests, one response each.
func serve(conn *localpeer.PeerConn, supervisor *Supervisor) {
	defer conn.Close()
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 4096), 64<<10)
	encoder := json.NewEncoder(conn)
	for scanner.Scan() {
		var request Request
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			_ = encoder.Encode(Response{OK: false, Message: "malformed request"})
			continue
		}
		if err := encoder.Encode(supervisor.Handle(conn.Credentials.UID, request)); err != nil {
			return
		}
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("run", flag.ExitOnError)
	socketPath := flags.String("socket", "", "control socket path")
	ownerRecordPath := flags.String("owner-record", "", "administrator-written owner record")
	configPath := flags.String("config", "", "core configuration the supervisor starts")
	binaryPath := flags.String("binary", "", "sing-box binary to supervise")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *socketPath == "" || *ownerRecordPath == "" || *configPath == "" || *binaryPath == "" {
		return errors.New("run: -socket, -owner-record, -config and -binary are required")
	}
	expectRoot := os.Geteuid() == 0
	record, err := localpeer.LoadOwnerRecord(*ownerRecordPath, expectRoot)
	if err != nil {
		return err
	}
	listener, err := localpeer.Listen(*socketPath, record, localpeer.Options{
		ExpectRoot: expectRoot,
		OnReject: func(credentials localpeer.PeerCredentials, reason error) {
			fmt.Fprintf(os.Stderr, "jiejie-tun-service: refused uid=%d pid=%d: %v\n", credentials.UID, credentials.PID, reason)
		},
	})
	if err != nil {
		return err
	}
	defer listener.Close()
	fmt.Fprintf(os.Stderr, "jiejie-tun-service: listening for uid=%d at %s\n", record.UID, listener.Path())

	supervisor := NewSupervisor(*binaryPath, *configPath)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		supervisor.Stop()
		_ = listener.Close()
	}()
	for {
		conn, acceptErr := listener.AcceptOne()
		if acceptErr != nil {
			if errors.Is(acceptErr, localpeer.ErrUnauthorizedPeer) {
				continue
			}
			if errors.Is(acceptErr, syscall.EINTR) {
				continue
			}
			// A closed listener is the signal goroutine's shutdown.
			return nil
		}
		go serve(conn, supervisor)
	}
}

func installOwner(args []string) error {
	flags := flag.NewFlagSet("install-owner", flag.ExitOnError)
	recordPath := flags.String("owner-record", "", "owner record path")
	uid := flags.Int("uid", -1, "login uid allowed to control the service")
	gid := flags.Int("gid", -1, "login gid")
	userName := flags.String("user", "", "login name, diagnostics only")
	executable := flags.String("executable", "", "GUI executable, diagnostics only")
	replace := flags.Bool("replace", false, "replace an existing record (upgrade path)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *recordPath == "" || *uid < 0 {
		return errors.New("install-owner: -owner-record and -uid are required")
	}
	if os.Geteuid() != 0 {
		return errors.New("install-owner: must run as root; the record is the trust anchor")
	}
	if *gid < 0 {
		*gid = *uid
	}
	record := localpeer.NewOwnerRecord(uint32(*uid), uint32(*gid))
	record.UserName = *userName
	record.Executable = *executable
	if err := localpeer.SaveOwnerRecord(*recordPath, record, *replace); err != nil {
		return err
	}
	fmt.Printf("owner record written: %s (uid=%d gid=%d)\n", *recordPath, *uid, *gid)
	return nil
}

func statusCommand(args []string) error {
	flags := flag.NewFlagSet("status", flag.ExitOnError)
	socketPath := flags.String("socket", "", "control socket path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *socketPath == "" {
		return errors.New("status: -socket is required")
	}
	connection, err := net.Dial("unix", *socketPath)
	if err != nil {
		return err
	}
	defer connection.Close()
	if err = json.NewEncoder(connection).Encode(Request{Command: "status"}); err != nil {
		return err
	}
	var response Response
	if err = json.NewDecoder(io.LimitReader(connection, 64<<10)).Decode(&response); err != nil {
		return err
	}
	encoded, _ := json.Marshal(response)
	fmt.Println(string(encoded))
	if !response.OK {
		return errors.New(response.Message)
	}
	return nil
}

func usage() {
	fmt.Fprintf(os.Stderr, "usage: jiejie-tun-service <run|install-owner|status> [flags]\n")
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = run(os.Args[2:])
	case "install-owner":
		err = installOwner(os.Args[2:])
	case "status":
		err = statusCommand(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "jiejie-tun-service:", err)
		os.Exit(1)
	}
}
