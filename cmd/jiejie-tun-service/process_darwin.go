//go:build darwin

package main

import (
	"os/exec"
	"syscall"
)

// configureChildProcess puts the core in its own process group, so Stop can
// signal helpers too.
func configureChildProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// terminateChild signals the core's whole process group: the core may have
// helpers, and signalling only the leader can leave a member holding the utun
// descriptor.
func terminateChild(command *exec.Cmd) error {
	return syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
}

// killChild escalates to the whole group, then the leader directly in case the
// group has already gone away.
func killChild(command *exec.Cmd) error {
	err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	_ = command.Process.Kill()
	return err
}
