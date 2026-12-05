//go:build !darwin

package main

import "os/exec"

// configureChildProcess is a no-op where the product does not run: the
// supervisor is macOS-only. It exists so the cross-platform regression test can
// build the same lifecycle code on Windows and Linux.
func configureChildProcess(command *exec.Cmd) {}

func terminateChild(command *exec.Cmd) error {
	return command.Process.Kill()
}

func killChild(command *exec.Cmd) error {
	return command.Process.Kill()
}
