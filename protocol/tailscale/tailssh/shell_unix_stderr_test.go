//go:build with_tailscale && linux

package tailssh

import (
	"errors"
	"io"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type stderrReadResult struct {
	data []byte
	err  error
}

func readShellExact(t *testing.T, reader io.Reader, size int) []byte {
	t.Helper()
	result := make(chan stderrReadResult, 1)
	go func() {
		data := make([]byte, size)
		_, err := io.ReadFull(reader, data)
		result <- stderrReadResult{data: data, err: err}
	}()
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("read %d bytes: %v", size, got.err)
		}
		return got.data
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out reading %d bytes", size)
		return nil
	}
}

func TestOpenSocketpairShellSeparatesStderrAndOwnsDescriptors(t *testing.T) {
	shell, err := OpenSocketpairShell(
		"/bin/sh",
		[]string{"sh", "-c", "printf OUT; printf ERR >&2"},
		os.Environ(),
		"/",
		os.Getuid(),
		os.Getgid(),
		nil,
	)
	if err != nil {
		t.Fatalf("open socketpair shell: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = shell.Close()
		}
	})
	stderrFile := shell.Stderr()
	if stderrFile == nil {
		t.Fatal("non-interactive shell has no separate stderr")
	}
	masterFD := shell.MasterFD()
	stderrFD := int(stderrFile.Fd())
	if stderrFD < 0 || masterFD < 0 {
		t.Fatalf("invalid descriptors master=%d stderr=%d", masterFD, stderrFD)
	}
	if stderrFD == masterFD {
		t.Fatalf("stdout and stderr share descriptor %d", stderrFD)
	}
	if _, err = unix.FcntlInt(uintptr(stderrFD), unix.F_GETFD, 0); err != nil {
		t.Fatalf("stderr descriptor %d is not valid: %v", stderrFD, err)
	}
	dupFD, err := syscall.Dup(stderrFD)
	if err != nil {
		t.Fatalf("duplicate stderr descriptor: %v", err)
	}
	dupFile := os.NewFile(uintptr(dupFD), "stderr-dup")
	defer dupFile.Close()

	if stdout := readShellExact(t, shell, 3); string(stdout) != "OUT" {
		t.Fatalf("stdout = %q, want %q", stdout, "OUT")
	}
	if _, err = shell.Wait(); err != nil {
		t.Fatalf("wait shell: %v", err)
	}
	if err = shell.Close(); err != nil {
		t.Fatalf("close shell: %v", err)
	}
	closed = true
	if _, err = unix.FcntlInt(uintptr(stderrFD), unix.F_GETFD, 0); !errors.Is(err, syscall.EBADF) {
		t.Fatalf("owned stderr descriptor after Close: err=%v, want EBADF", err)
	}
	if _, err = unix.FcntlInt(uintptr(dupFD), unix.F_GETFD, 0); err != nil {
		t.Fatalf("duplicated stderr descriptor after original Close: %v", err)
	}
	if stderrBytes := readShellExact(t, dupFile, 3); string(stderrBytes) != "ERR" {
		t.Fatalf("stderr = %q, want %q", stderrBytes, "ERR")
	}
}

func TestOpenPtyShellHasNoSeparateStderr(t *testing.T) {
	shell, err := OpenPtyShell(
		"/bin/sh",
		[]string{"sh", "-c", "printf PTYOUT; printf PTYERR >&2"},
		os.Environ(),
		"/",
		os.Getuid(),
		os.Getgid(),
		nil,
		24,
		80,
		0,
		0,
	)
	if err != nil {
		t.Fatalf("open pty shell: %v", err)
	}
	t.Cleanup(func() { _ = shell.Close() })
	if !shell.IsPty() {
		t.Fatal("PTY shell is not marked as a PTY")
	}
	if shell.Stderr() != nil {
		t.Fatal("PTY shell unexpectedly exposes a separate stderr")
	}
	output := readPTYUntilMarker(t, shell.master, "PTYERR")
	if !containsAll(output, "PTYOUT", "PTYERR") {
		t.Fatalf("PTY output did not keep stderr merged: %q", output)
	}
}

func containsAll(output string, parts ...string) bool {
	for _, part := range parts {
		if !stringsContains(output, part) {
			return false
		}
	}
	return true
}

func stringsContains(output, part string) bool {
	for i := 0; i+len(part) <= len(output); i++ {
		if output[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
