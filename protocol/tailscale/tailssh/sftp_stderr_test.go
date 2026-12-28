//go:build with_tailscale && linux

package tailssh

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

var _ func(string, []string, []string, string, int, int, []int) (*os.File, *os.Process, error) = StartSocketpairProcess
var _ func(string, []string, []string, string, int, int, []int) (*os.File, *os.File, *os.Process, error) = StartSocketpairProcessWithStderr

type b312AllReadResult struct {
	data []byte
	err  error
}

func readShellAll(t *testing.T, reader io.Reader) ([]byte, error) {
	t.Helper()
	result := make(chan b312AllReadResult, 1)
	go func() {
		data, err := io.ReadAll(reader)
		result <- b312AllReadResult{data: data, err: err}
	}()
	select {
	case got := <-result:
		return got.data, got.err
	case <-time.After(10 * time.Second):
		t.Fatal("timed out reading shell stream")
		return nil, nil
	}
}

func writeB312SFTPServer(t *testing.T) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "sftp-server")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'diagnostic\\n' >&2\nprintf '\\000\\000\\000\\005\\002\\000\\000\\000\\003'\n"), 0o700); err != nil {
		t.Fatalf("write SFTP probe server: %v", err)
	}
	return script
}

func TestSFTPCommandSuppressesMergedStreamAndForwardsSeparatedDiagnostics(t *testing.T) {
	script := writeB312SFTPServer(t)
	frame := []byte{0, 0, 0, 5, 2, 0, 0, 0, 3}

	t.Run("default suppresses merged legacy stream", func(t *testing.T) {
		command := sftpCommand(script, "/bin/sh")
		if !strings.Contains(command, "2>/dev/null") {
			t.Fatalf("default SFTP command lacks suppression: %q", command)
		}
		shell, err := OpenSocketpairShellWithMergedStderr(
			"/bin/sh", []string{"sh", "-c", command}, os.Environ(), "/",
			os.Getuid(), os.Getgid(), nil,
		)
		if err != nil {
			t.Fatalf("open merged shell: %v", err)
		}
		defer shell.Close()
		if shell.Stderr() != nil {
			t.Fatal("merged legacy shell unexpectedly has separate stderr")
		}
		payload, err := readShellAll(t, shell)
		if err != nil {
			t.Fatalf("read merged shell: %v", err)
		}
		if status, err := shell.Wait(); err != nil || status != 0 {
			t.Fatalf("wait merged shell: status=%d err=%v", status, err)
		}
		if !bytes.Equal(payload, frame) {
			t.Fatalf("SFTP frame corrupted by legacy merged stream: %x", payload)
		}
	})

	t.Run("explicit separated stream forwards diagnostic", func(t *testing.T) {
		command := sftpCommand(script, "/bin/sh", true)
		if strings.Contains(command, "2>/dev/null") {
			t.Fatalf("separate SFTP command unexpectedly suppresses stderr: %q", command)
		}
		shell, err := OpenSocketpairShell(
			"/bin/sh", []string{"sh", "-c", command}, os.Environ(), "/",
			os.Getuid(), os.Getgid(), nil,
		)
		if err != nil {
			t.Fatalf("open separated shell: %v", err)
		}
		defer shell.Close()
		stderrFile := shell.Stderr()
		if stderrFile == nil {
			t.Fatal("separated shell has no stderr stream")
		}
		payload, err := readShellAll(t, shell)
		if err != nil {
			t.Fatalf("read separated shell: %v", err)
		}
		diagnostic, err := readShellAll(t, stderrFile)
		if err != nil {
			t.Fatalf("read separated stderr: %v", err)
		}
		if status, err := shell.Wait(); err != nil || status != 0 {
			t.Fatalf("wait separated shell: status=%d err=%v", status, err)
		}
		if !bytes.Equal(payload, frame) {
			t.Fatalf("SFTP frame corrupted on separated stream: %x", payload)
		}
		if string(diagnostic) != "diagnostic\n" {
			t.Fatalf("separated diagnostic = %q, want %q", diagnostic, "diagnostic\n")
		}
	})
}

type b312SFTPPlatform struct {
	adapter.PlatformInterface
	separate bool
}

func (p *b312SFTPPlatform) UsePlatformShellStderr() bool {
	return p.separate
}

func TestSFTPBackendStderrCapability(t *testing.T) {
	if !(&directShellBackend{}).separatesStderr(shellRequest{}) {
		t.Fatal("direct non-PTY shell is not marked as separated")
	}
	if (&directShellBackend{}).separatesStderr(shellRequest{Term: "xterm"}) {
		t.Fatal("direct PTY shell must not be marked as separated")
	}

	platformBackend := &platformShellBackend{platform: &b312SFTPPlatform{separate: true}}
	if !platformBackend.separatesStderr(shellRequest{}) {
		t.Fatal("explicit platform WithStderr provider was not marked as separated")
	}
	if platformBackend.separatesStderr(shellRequest{Term: "xterm"}) {
		t.Fatal("platform PTY session must not be marked as separated")
	}

	legacyBackend := &platformShellBackend{platform: &b312SFTPPlatform{separate: false}}
	if legacyBackend.separatesStderr(shellRequest{}) {
		t.Fatal("legacy platform session must not be marked as separated")
	}
	unknownBackend := &platformShellBackend{platform: &b312SFTPUnknownPlatform{}}
	if unknownBackend.separatesStderr(shellRequest{}) {
		t.Fatal("platform without a stderr capability must keep merged-stream suppression")
	}
}

type b312SFTPUnknownPlatform struct {
	adapter.PlatformInterface
}
